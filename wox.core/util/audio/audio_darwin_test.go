//go:build darwin

package audio

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDarwinErrorClassificationAndFormatting(t *testing.T) {
	rec, msg := classifyDarwinTestError("CoreMediaErrorDomain", -66681, "", 0, true)
	assert.True(t, rec)
	assert.Contains(t, msg, "-66681")
	assert.Contains(t, msg, "kAudioQueueErr_CannotStart")

	recNested, msgNested := classifyDarwinTestError("AVFoundationErrorDomain", -11800, "CoreMediaErrorDomain", -66681, false)
	assert.True(t, recNested)
	assert.Contains(t, msgNested, "-66681")

	recReset, msgReset := classifyDarwinTestError("AVFoundationErrorDomain", -11819, "", 0, false)
	assert.True(t, recReset)
	assert.Contains(t, msgReset, "media services were reset")

	recHTTP, _ := classifyDarwinTestError("NSURLErrorDomain", -1005, "", 0, true)
	assert.True(t, recHTTP)
	recLocal, _ := classifyDarwinTestError("NSURLErrorDomain", -1005, "", 0, false)
	assert.False(t, recLocal)

	recTimeout, _ := classifyDarwinTestError("NSURLErrorDomain", -1001, "", 0, true)
	assert.True(t, recTimeout)
	recBadResp, _ := classifyDarwinTestError("NSURLErrorDomain", -1011, "", 0, true)
	assert.True(t, recBadResp)
	recCMStall, _ := classifyDarwinTestError("CoreMediaErrorDomain", -16830, "", 0, true)
	assert.True(t, recCMStall)
	recCMStallLocal, _ := classifyDarwinTestError("CoreMediaErrorDomain", -16830, "", 0, false)
	assert.False(t, recCMStallLocal)
	recNestedCMStall, _ := classifyDarwinTestError("AVFoundationErrorDomain", -11800, "CoreMediaErrorDomain", -16830, true)
	assert.True(t, recNestedCMStall)

	recOther, msgOther := classifyDarwinTestError("AVFoundationErrorDomain", -11828, "", 0, true)
	assert.False(t, recOther)
	assert.Equal(t, "top failure", msgOther)
}

func TestDarwinLiveRebufferTargetProgression(t *testing.T) {
	assert.Equal(t, 2.5, darwinLiveRebufferTargetSeconds(0))
	assert.Equal(t, 5.0, darwinLiveRebufferTargetSeconds(1))
	assert.Equal(t, 8.0, darwinLiveRebufferTargetSeconds(2))
	assert.Equal(t, 12.0, darwinLiveRebufferTargetSeconds(3))
	assert.Equal(t, 12.0, darwinLiveRebufferTargetSeconds(7))
}

func writeMinimalWAVDuration(t *testing.T, path string, durationSec float64) {
	t.Helper()
	const sampleRate = 8000
	samples := int(durationSec * sampleRate)
	if samples < 800 {
		samples = 800
	}
	dataBytes := samples * 2
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataBytes))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 1)
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], sampleRate*2)
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataBytes))
	require.NoError(t, os.WriteFile(path, buf, 0o600))
}

func writeMinimalWAV(t *testing.T, path string) {
	writeMinimalWAVDuration(t, path, 0.1)
}

func TestDarwinMediaLifecycleNoRaceOrDeadlock(t *testing.T) {
	wavPath := filepath.Join(t.TempDir(), "silence.wav")
	writeMinimalWAV(t, wavPath)

	backend := newPlatformBackend()
	handle, err := backend.StartMedia(context.Background(), MediaStartOptions{
		Source:        wavPath,
		Volume:        0.5,
		Loop:          true,
		SpectrumBands: 8,
	}, BackendCallbacks{
		OnState:    func(State, string) {},
		OnSpectrum: func([]float64) {},
	})
	require.NoError(t, err)
	require.NotNil(t, handle)

	require.NoError(t, handle.SetVolume(0.8))
	require.NoError(t, handle.Pause())
	require.NoError(t, handle.Resume())
	_ = handle.PositionSeconds()
	_ = handle.DurationSeconds()
	require.NoError(t, handle.Stop())
	require.NoError(t, handle.Stop())
}

func TestDarwinAmbientCrossfadeLoopLifecycle(t *testing.T) {
	wavPath := filepath.Join(t.TempDir(), "ambient.wav")
	writeMinimalWAVDuration(t, wavPath, 1.2)

	backend := newPlatformBackend()
	handle, err := backend.StartMedia(context.Background(), MediaStartOptions{
		Source:           wavPath,
		Volume:           0.6,
		Loop:             true,
		CrossfadeSeconds: 0.3,
		SpectrumBands:    0,
	}, BackendCallbacks{
		OnState: func(State, string) {},
	})
	require.NoError(t, err)
	require.NotNil(t, handle)

	assert.GreaterOrEqual(t, handle.DurationSeconds(), 1.1)
	require.NoError(t, handle.SetVolume(0.4))
	require.NoError(t, handle.Pause())
	require.NoError(t, handle.Resume())

	// Wait past the 0.9s lead-in + 0.3s crossfade so the handoff executes under -race.
	time.Sleep(1300 * time.Millisecond)
	assert.GreaterOrEqual(t, handle.PositionSeconds(), 0.0)

	require.NoError(t, handle.Stop())
	require.NoError(t, handle.Stop())
}

func TestDarwinGaplessLocalMediaLoop(t *testing.T) {
	wavPath := filepath.Join(t.TempDir(), "track.wav")
	writeMinimalWAVDuration(t, wavPath, 0.2)

	backend := newPlatformBackend()
	handle, err := backend.StartMedia(context.Background(), MediaStartOptions{
		Source:           wavPath,
		Volume:           0.5,
		Loop:             true,
		CrossfadeSeconds: 0,
		SpectrumBands:    0,
	}, BackendCallbacks{
		OnState: func(State, string) {},
	})
	require.NoError(t, err)
	require.NotNil(t, handle)

	require.NoError(t, handle.SetVolume(0.8))
	require.NoError(t, handle.Pause())
	require.NoError(t, handle.Resume())
	require.NoError(t, handle.Stop())
	require.NoError(t, handle.Stop())
}
