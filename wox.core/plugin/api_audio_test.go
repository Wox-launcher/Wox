package plugin

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"wox/network"
	"wox/util/audio"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeAudioHandle struct {
	mu      sync.Mutex
	paused  bool
	stopped bool
	volume  float64
	cb      audio.BackendCallbacks
}

func (h *fakeAudioHandle) Pause() error {
	h.mu.Lock()
	h.paused = true
	h.mu.Unlock()
	return nil
}

func (h *fakeAudioHandle) Resume() error {
	h.mu.Lock()
	h.paused = false
	h.mu.Unlock()
	return nil
}

func (h *fakeAudioHandle) Stop() error {
	h.mu.Lock()
	h.stopped = true
	h.mu.Unlock()
	return nil
}

func (h *fakeAudioHandle) SetVolume(v float64) error {
	h.mu.Lock()
	h.volume = v
	h.mu.Unlock()
	return nil
}

func (h *fakeAudioHandle) PositionSeconds() float64 { return 12 }
func (h *fakeAudioHandle) DurationSeconds() float64 { return 120 }

type fakeAudioBackend struct {
	mu          sync.Mutex
	effects     []string
	mediaStarts []audio.MediaStartOptions
	handles     []*fakeAudioHandle
}

func (b *fakeAudioBackend) PlayEffect(_ context.Context, path string, _ float64) error {
	b.mu.Lock()
	b.effects = append(b.effects, path)
	b.mu.Unlock()
	return nil
}

func (b *fakeAudioBackend) StartMedia(_ context.Context, opts audio.MediaStartOptions, cb audio.BackendCallbacks) (audio.MediaHandle, error) {
	h := &fakeAudioHandle{volume: opts.Volume, cb: cb}
	b.mu.Lock()
	b.mediaStarts = append(b.mediaStarts, opts)
	b.handles = append(b.handles, h)
	b.mu.Unlock()
	if cb.OnState != nil {
		cb.OnState(audio.StatePlaying, "")
	}
	return h, nil
}

func TestPlayAudioCapabilityAndPathSafety(t *testing.T) {
	tmpDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "sounds"), 0o755))
	wavPath := filepath.Join(tmpDir, "sounds", "chime.wav")
	require.NoError(t, os.WriteFile(wavPath, []byte("RIFF0000WAVE"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "sounds", "note.txt"), []byte("text"), 0o644))

	backend := &fakeAudioBackend{}
	defer audio.SetBackendForTest(backend)()

	ctx := context.Background()
	denied := sandboxedInstance("no-audio", nil)
	denied.PluginDirectory = tmpDir
	assert.Contains(t, NewAPI(denied).PlayAudio(ctx, PlayAudioOption{Path: "sounds/chime.wav"}).ErrMsg, "permission denied")

	allowed := sandboxedInstance("with-audio", nil, PluginCapabilityAudio)
	allowed.PluginDirectory = tmpDir
	api := NewAPI(allowed)

	assert.Contains(t, api.PlayAudio(ctx, PlayAudioOption{}).ErrMsg, "exactly one")
	assert.Contains(t, api.PlayAudio(ctx, PlayAudioOption{Path: wavPath}).ErrMsg, "relative")
	assert.Contains(t, api.PlayAudio(ctx, PlayAudioOption{Path: "../escape.wav"}).ErrMsg, "escapes")
	assert.Contains(t, api.PlayAudio(ctx, PlayAudioOption{Path: "sounds/note.txt"}).ErrMsg, "unsupported audio file extension")

	res := api.PlayAudio(ctx, PlayAudioOption{Kind: AudioKindEffect, Path: "sounds/chime.wav"})
	require.True(t, res.Success, res.ErrMsg)
	assert.Len(t, backend.effects, 1)
}

func TestAudioMediaLifecycleExclusiveAndControl(t *testing.T) {
	initSingleFileTestLocation(t)
	tmpDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "sounds"), 0o755))
	trackPath := filepath.Join(tmpDir, "sounds", "track.mp3")
	require.NoError(t, os.WriteFile(trackPath, []byte("ID3"), 0o644))

	backend := &fakeAudioBackend{}
	defer audio.SetBackendForTest(backend)()

	ctx := context.Background()
	inst1 := sandboxedInstance("radio-1", nil, PluginCapabilityAudio)
	inst1.PluginDirectory = tmpDir
	api1 := NewAPI(inst1)

	inst2 := sandboxedInstance("radio-2", nil, PluginCapabilityAudio)
	inst2.PluginDirectory = tmpDir
	api2 := NewAPI(inst2)

	var evMu sync.Mutex
	var events1 []AudioEvent
	res1 := api1.PlayAudio(ctx, PlayAudioOption{
		Kind: AudioKindMedia,
		Path: "sounds/track.mp3",
		Metadata: &AudioMetadata{
			Title:   "Radio One",
			Artist:  "FM 101",
			CanNext: true,
		},
		OnEvent: func(_ context.Context, ev AudioEvent) {
			evMu.Lock()
			events1 = append(events1, ev)
			evMu.Unlock()
		},
	})
	require.True(t, res1.Success, res1.ErrMsg)
	require.NotEmpty(t, res1.SessionID)

	active := GetActiveMediaAudio(ctx)
	require.NotNil(t, active)
	assert.Equal(t, "Radio One", active.Metadata.Title)
	assert.Equal(t, audio.StatePlaying, active.State)

	// External pause + next command via mediaplayer bridge
	handled, err := ControlActiveMediaAudio(ctx, "pause")
	require.True(t, handled)
	require.NoError(t, err)
	assert.Equal(t, audio.StatePaused, GetActiveMediaAudio(ctx).State)

	handled, err = ControlActiveMediaAudio(ctx, "next")
	require.True(t, handled)
	require.NoError(t, err)

	// Starting a second media session stops the first one
	res2 := api2.PlayAudio(ctx, PlayAudioOption{
		Kind: AudioKindMedia,
		Path: "sounds/track.mp3",
		Metadata: &AudioMetadata{
			Title: "Radio Two",
		},
	})
	require.True(t, res2.Success, res2.ErrMsg)
	assert.Equal(t, "Radio Two", GetActiveMediaAudio(ctx).Metadata.Title)
	assert.True(t, backend.handles[0].stopped)

	// Unloading plugin stops its active media session
	stopPluginAudio(inst2.Metadata.Id)
	assert.Nil(t, GetActiveMediaAudio(ctx))

	require.Eventually(t, func() bool {
		evMu.Lock()
		defer evMu.Unlock()
		var hasNext, hasStopped bool
		for _, ev := range events1 {
			if ev.Type == AudioEventControl && ev.Control == AudioControlCommandNext {
				hasNext = true
			}
			if ev.Type == AudioEventStopped {
				hasStopped = true
			}
		}
		return hasNext && hasStopped
	}, time.Second, 10*time.Millisecond)
}

func TestAudioChecksNetworkAndOwnsArtwork(t *testing.T) {
	initSingleFileTestLocation(t)
	defer audio.SetBackendForTest(&fakeAudioBackend{})()
	inst := sandboxedInstance("artwork-test", nil, PluginCapabilityAudio)
	inst.PluginDirectory = t.TempDir()
	api := NewAPI(inst)
	ctx := t.Context()
	denied := api.PlayAudio(ctx, PlayAudioOption{URL: "https://radio.example/stream"})
	require.Contains(t, denied.ErrMsg, "permission denied")
	network.Default.SetOffline(true)
	offline := api.PlayAudio(ctx, PlayAudioOption{URL: "https://radio.example/stream"})
	network.Default.SetOffline(false)
	require.Contains(t, offline.ErrMsg, network.ErrOffline.Error())

	require.NoError(t, os.WriteFile(filepath.Join(inst.PluginDirectory, "track.mp3"), []byte("ID3"), 0600))
	var pngBytes bytes.Buffer
	require.NoError(t, png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	cover := filepath.Join(inst.PluginDirectory, "cover.png")
	require.NoError(t, os.WriteFile(cover, pngBytes.Bytes(), 0600))
	res := api.PlayAudio(ctx, PlayAudioOption{Kind: AudioKindMedia, Path: "track.mp3", Metadata: &AudioMetadata{ArtworkPath: "cover.png"}})
	require.True(t, res.Success, res.ErrMsg)
	defer stopPluginAudio(inst.Metadata.Id)
	require.NoError(t, os.Remove(cover))
	require.Equal(t, pngBytes.Bytes(), GetActiveMediaAudio(ctx).Artwork)
	external := filepath.Join(t.TempDir(), "cover.png")
	require.NoError(t, os.WriteFile(external, pngBytes.Bytes(), 0600))
	update := func(path string) ControlAudioResult {
		return api.ControlAudio(ctx, ControlAudioOption{Action: AudioControlUpdateMetadata, SessionID: res.SessionID, Metadata: &AudioMetadata{ArtworkPath: path}})
	}
	require.False(t, update(external).Success)
	require.NoError(t, os.WriteFile(cover, make([]byte, maxAudioArtworkBytes+1), 0600))
	require.False(t, update(cover).Success)
	var large bytes.Buffer
	require.NoError(t, png.Encode(&large, image.NewGray(image.Rect(0, 0, 2049, 2049))))
	require.NoError(t, os.WriteFile(cover, large.Bytes(), 0600))
	require.False(t, update(cover).Success)
	require.Equal(t, pngBytes.Bytes(), GetActiveMediaAudio(ctx).Artwork)

	// Remote ArtworkURL failure (e.g. unpermitted host) degrades gracefully without blocking playback.
	resURL := api.PlayAudio(ctx, PlayAudioOption{Kind: AudioKindMedia, Path: "track.mp3", Metadata: &AudioMetadata{ArtworkURL: "https://unpermitted.example/cover.png"}})
	require.True(t, resURL.Success, resURL.ErrMsg)
	require.Empty(t, GetActiveMediaAudio(ctx).Artwork)
}

func TestAudioAmbientConcurrentLifecycleAndIsolation(t *testing.T) {
	initSingleFileTestLocation(t)
	tmpDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "sounds"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "sounds", "rain.mp3"), []byte("ID3"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "sounds", "fire.mp3"), []byte("ID3"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "sounds", "radio.mp3"), []byte("ID3"), 0o644))

	backend := &fakeAudioBackend{}
	defer audio.SetBackendForTest(backend)()

	inst := sandboxedInstance("ambient-test", nil, PluginCapabilityAudio)
	inst.PluginDirectory = tmpDir
	api := NewAPI(inst)
	defer stopPluginAudio(inst.Metadata.Id)

	ctx := context.Background()

	// 1. Start two concurrent ambient loops: both stay alive and neither sets activeMedia.
	amb1 := api.PlayAudio(ctx, PlayAudioOption{Kind: AudioKindAmbient, Path: "sounds/rain.mp3", Loop: true})
	require.True(t, amb1.Success, amb1.ErrMsg)
	amb2 := api.PlayAudio(ctx, PlayAudioOption{Kind: AudioKindAmbient, Path: "sounds/fire.mp3", Loop: true})
	require.True(t, amb2.Success, amb2.ErrMsg)
	assert.Nil(t, GetActiveMediaAudio(ctx))
	require.Len(t, backend.handles, 2)
	assert.False(t, backend.handles[0].stopped)
	assert.False(t, backend.handles[1].stopped)
	assert.True(t, backend.mediaStarts[0].Loop)
	assert.True(t, backend.mediaStarts[1].Loop)
	assert.Greater(t, backend.mediaStarts[0].CrossfadeSeconds, 0.0)
	assert.Greater(t, backend.mediaStarts[1].CrossfadeSeconds, 0.0)

	// 2. Starting an exclusive media session does not stop ambient sessions, and vice versa.
	mediaInst := sandboxedInstance("media-other", nil, PluginCapabilityAudio)
	mediaInst.PluginDirectory = tmpDir
	mediaAPI := NewAPI(mediaInst)
	defer stopPluginAudio(mediaInst.Metadata.Id)

	med := mediaAPI.PlayAudio(ctx, PlayAudioOption{Kind: AudioKindMedia, Path: "sounds/radio.mp3", Metadata: &AudioMetadata{Title: "Radio"}})
	require.True(t, med.Success, med.ErrMsg)
	assert.Equal(t, 0.0, backend.mediaStarts[2].CrossfadeSeconds)
	assert.False(t, backend.handles[0].stopped)
	assert.False(t, backend.handles[1].stopped)
	require.NotNil(t, GetActiveMediaAudio(ctx))
	assert.Equal(t, "Radio", GetActiveMediaAudio(ctx).Metadata.Title)

	amb3 := api.PlayAudio(ctx, PlayAudioOption{Kind: AudioKindAmbient, Path: "sounds/rain.mp3", Loop: true})
	require.True(t, amb3.Success, amb3.ErrMsg)
	assert.False(t, backend.handles[2].stopped)
	require.NotNil(t, GetActiveMediaAudio(ctx))

	// 3. ControlAudio targets only the requested ambient SessionID.
	vol := 60
	require.True(t, api.ControlAudio(ctx, ControlAudioOption{SessionID: amb1.SessionID, Action: AudioControlSetVolume, Volume: &vol}).Success)
	assert.InDelta(t, 0.6, backend.handles[0].volume, 0.001)
	assert.InDelta(t, 1.0, backend.handles[1].volume, 0.001)

	require.True(t, api.ControlAudio(ctx, ControlAudioOption{SessionID: amb1.SessionID, Action: AudioControlPause}).Success)
	assert.True(t, backend.handles[0].paused)
	assert.False(t, backend.handles[1].paused)

	require.True(t, api.ControlAudio(ctx, ControlAudioOption{SessionID: amb1.SessionID, Action: AudioControlResume}).Success)
	assert.False(t, backend.handles[0].paused)

	require.True(t, api.ControlAudio(ctx, ControlAudioOption{SessionID: amb1.SessionID, Action: AudioControlStop}).Success)
	assert.True(t, backend.handles[0].stopped)
	assert.False(t, backend.handles[1].stopped)

	// 4. Enforce maxPluginAmbientSessions (16) limit.
	for i := 0; i < maxPluginAmbientSessions-2; i++ {
		res := api.PlayAudio(ctx, PlayAudioOption{Kind: AudioKindAmbient, Path: "sounds/rain.mp3", Loop: true})
		require.True(t, res.Success, res.ErrMsg)
	}
	overflow := api.PlayAudio(ctx, PlayAudioOption{Kind: AudioKindAmbient, Path: "sounds/rain.mp3", Loop: true})
	assert.False(t, overflow.Success)
	assert.Contains(t, overflow.ErrMsg, "ambient audio limit reached")

	// 5. stopPluginAudio stops all ambient sessions for this plugin without affecting mediaInst.
	stopPluginAudio(inst.Metadata.Id)
	assert.True(t, backend.handles[1].stopped)
	assert.False(t, backend.handles[2].stopped)
}
