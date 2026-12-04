package plugin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlaySoundCapabilityAndPathSafety(t *testing.T) {
	dir := t.TempDir()
	soundsDir := filepath.Join(dir, "sounds")
	require.NoError(t, os.MkdirAll(soundsDir, 0o755))
	wavPath := filepath.Join(soundsDir, "chime.wav")
	require.NoError(t, os.WriteFile(wavPath, []byte("RIFF0000WAVE"), 0o644))
	txtPath := filepath.Join(soundsDir, "note.txt")
	require.NoError(t, os.WriteFile(txtPath, []byte("hello"), 0o644))

	denied := sandboxedInstance("no-sound", nil)
	denied.PluginDirectory = dir
	assert.Contains(t, NewAPI(denied).PlaySound(context.Background(), PlaySoundOption{Path: "sounds/chime.wav"}).ErrMsg, "permission denied")

	allowed := sandboxedInstance("with-sound", nil, PluginCapabilitySound)
	allowed.PluginDirectory = dir
	api := NewAPI(allowed)

	assert.Contains(t, api.PlaySound(context.Background(), PlaySoundOption{Path: ""}).ErrMsg, "required")
	assert.Contains(t, api.PlaySound(context.Background(), PlaySoundOption{Path: wavPath}).ErrMsg, "relative")
	assert.Contains(t, api.PlaySound(context.Background(), PlaySoundOption{Path: "../escape.wav"}).ErrMsg, "escapes")
	assert.Contains(t, api.PlaySound(context.Background(), PlaySoundOption{Path: "sounds/note.txt"}).ErrMsg, "unsupported sound file extension")

	outsideDir := t.TempDir()
	outsideWav := filepath.Join(outsideDir, "outside.wav")
	require.NoError(t, os.WriteFile(outsideWav, []byte("RIFF0000WAVE"), 0o644))
	symlinkPath := filepath.Join(soundsDir, "link.wav")
	if err := os.Symlink(outsideWav, symlinkPath); err == nil {
		assert.Contains(t, api.PlaySound(context.Background(), PlaySoundOption{Path: "sounds/link.wav"}).ErrMsg, "symlink escapes")
	}

	resolved, err := resolvePluginSoundPath(dir, "relative:sounds/chime.wav")
	require.NoError(t, err)
	realExpected, err := filepath.EvalSymlinks(wavPath)
	require.NoError(t, err)
	assert.Equal(t, realExpected, resolved)
}
