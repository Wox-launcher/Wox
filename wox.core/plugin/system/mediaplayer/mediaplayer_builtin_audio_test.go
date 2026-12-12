package mediaplayer

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"wox/plugin"
	"wox/util/audio"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubSystemMediaRetriever struct {
	info *MediaInfo
}

func (s *stubSystemMediaRetriever) UpdateAPI(plugin.API) {}
func (s *stubSystemMediaRetriever) GetCurrentMedia(context.Context) (*MediaInfo, error) {
	return s.info, nil
}
func (s *stubSystemMediaRetriever) ControlMedia(context.Context, string) error { return nil }
func (s *stubSystemMediaRetriever) TogglePlayPause(context.Context) error      { return nil }

type mpFakeAudioHandle struct{}

func (h *mpFakeAudioHandle) Pause() error             { return nil }
func (h *mpFakeAudioHandle) Resume() error            { return nil }
func (h *mpFakeAudioHandle) Stop() error              { return nil }
func (h *mpFakeAudioHandle) SetVolume(float64) error  { return nil }
func (h *mpFakeAudioHandle) PositionSeconds() float64 { return 5 }
func (h *mpFakeAudioHandle) DurationSeconds() float64 { return 60 }

type mpFakeAudioBackend struct{}

func (b *mpFakeAudioBackend) PlayEffect(context.Context, string, float64) error { return nil }
func (b *mpFakeAudioBackend) StartMedia(_ context.Context, _ audio.MediaStartOptions, cb audio.BackendCallbacks) (audio.MediaHandle, error) {
	if cb.OnState != nil {
		cb.OnState(audio.StatePlaying, "")
	}
	return &mpFakeAudioHandle{}, nil
}

func TestCompositeMediaRetrieverPrefersBuiltinAudio(t *testing.T) {
	defer audio.SetBackendForTest(&mpFakeAudioBackend{})()

	tmpDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "sounds"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "sounds", "stream.mp3"), []byte("ID3"), 0o644))

	inst := &plugin.Instance{
		PluginDirectory: tmpDir,
		Metadata: plugin.Metadata{
			Id:      "radio-test",
			Name:    "Radio",
			Runtime: string(plugin.PLUGIN_RUNTIME_WASM),
			Permissions: &plugin.MetadataPermissions{
				Capabilities: []plugin.PluginCapability{plugin.PluginCapabilityAudio},
			},
		},
	}
	api := plugin.NewAPI(inst)
	ctx := context.Background()

	comp := &compositeMediaRetriever{
		system: &stubSystemMediaRetriever{info: &MediaInfo{Title: "System Track", State: PlaybackStatePlaying}},
	}

	// Falls back to system retriever when no Wox media session is active
	cur, err := comp.GetCurrentMedia(ctx)
	require.NoError(t, err)
	assert.Equal(t, "System Track", cur.Title)

	var nextCalled bool
	var mu sync.Mutex
	res := api.PlayAudio(ctx, plugin.PlayAudioOption{
		Kind: plugin.AudioKindMedia,
		Path: "sounds/stream.mp3",
		Metadata: &plugin.AudioMetadata{
			Title:   "SomaFM Groove Salad",
			Artist:  "Ambient",
			CanNext: true,
		},
		OnEvent: func(_ context.Context, ev plugin.AudioEvent) {
			if ev.Type == plugin.AudioEventControl && ev.Control == plugin.AudioControlCommandNext {
				mu.Lock()
				nextCalled = true
				mu.Unlock()
			}
		},
	})
	require.True(t, res.Success, res.ErrMsg)
	defer func() {
		_ = api.ControlAudio(ctx, plugin.ControlAudioOption{SessionID: res.SessionID, Action: plugin.AudioControlStop})
	}()

	// Now composite retriever prioritizes built-in audio
	cur, err = comp.GetCurrentMedia(ctx)
	require.NoError(t, err)
	require.NotNil(t, cur)
	assert.Equal(t, "SomaFM Groove Salad", cur.Title)
	assert.Equal(t, PlaybackStatePlaying, cur.State)
	assert.Equal(t, "Radio", cur.AppName)

	require.NoError(t, comp.ControlMedia(ctx, mediaControlPause))
	cur, _ = comp.GetCurrentMedia(ctx)
	assert.Equal(t, PlaybackStatePaused, cur.State)

	require.NoError(t, comp.ControlMedia(ctx, mediaControlNext))
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return nextCalled
	}, time.Second, 10*time.Millisecond)
}
