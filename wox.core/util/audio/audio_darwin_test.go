//go:build darwin

package audio

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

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

	recOther, msgOther := classifyDarwinTestError("AVFoundationErrorDomain", -11828, "", 0, true)
	assert.False(t, recOther)
	assert.Equal(t, "top failure", msgOther)
}

func writeMinimalWAV(t *testing.T, path string) {
	t.Helper()
	// 0.1s mono 16-bit PCM silence at 8000 Hz (800 samples = 1600 bytes).
	const dataBytes = 1600
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataBytes))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 1)
	binary.LittleEndian.PutUint32(buf[24:28], 8000)
	binary.LittleEndian.PutUint32(buf[28:32], 16000)
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataBytes)
	require.NoError(t, os.WriteFile(path, buf, 0o600))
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
