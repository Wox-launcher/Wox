package mediaplayer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveWoxMRLibraryPath(t *testing.T) {
	t.Run("packaged app bundle Frameworks", func(t *testing.T) {
		root := t.TempDir()
		exe := filepath.Join(root, "Wox.app", "Contents", "MacOS", "wox")
		dylib := filepath.Join(root, "Wox.app", "Contents", "Frameworks", woxMRLibraryName)
		require.NoError(t, os.MkdirAll(filepath.Dir(exe), 0755))
		require.NoError(t, os.MkdirAll(filepath.Dir(dylib), 0755))
		require.NoError(t, os.WriteFile(exe, []byte{}, 0755))
		require.NoError(t, os.WriteFile(dylib, []byte("dylib"), 0755))

		got, err := resolveWoxMRLibraryPath(exe, "")
		require.NoError(t, err)
		want, err := filepath.EvalSymlinks(dylib)
		require.NoError(t, err)
		require.Equal(t, want, got)
	})

	t.Run("dev binary in wox.core", func(t *testing.T) {
		root := t.TempDir()
		exe := filepath.Join(root, "wox.core", "__debug_bin_wox")
		dylib := filepath.Join(root, "wox.core", ".build", "woxmr", woxMRLibraryName)
		require.NoError(t, os.MkdirAll(filepath.Dir(exe), 0755))
		require.NoError(t, os.MkdirAll(filepath.Dir(dylib), 0755))
		require.NoError(t, os.WriteFile(exe, []byte{}, 0755))
		require.NoError(t, os.WriteFile(dylib, []byte("dylib"), 0755))

		got, err := resolveWoxMRLibraryPath(exe, "")
		require.NoError(t, err)
		want, err := filepath.EvalSymlinks(dylib)
		require.NoError(t, err)
		require.Equal(t, want, got)
	})

	t.Run("smoke binary in wox.core/.tmp", func(t *testing.T) {
		root := t.TempDir()
		exe := filepath.Join(root, "wox.core", ".tmp", "wox-go-ui-smoke")
		dylib := filepath.Join(root, "wox.core", ".build", "woxmr", woxMRLibraryName)
		require.NoError(t, os.MkdirAll(filepath.Dir(exe), 0755))
		require.NoError(t, os.MkdirAll(filepath.Dir(dylib), 0755))
		require.NoError(t, os.WriteFile(exe, []byte{}, 0755))
		require.NoError(t, os.WriteFile(dylib, []byte("dylib"), 0755))

		got, err := resolveWoxMRLibraryPath(exe, "")
		require.NoError(t, err)
		want, err := filepath.EvalSymlinks(dylib)
		require.NoError(t, err)
		require.Equal(t, want, got)
	})

	t.Run("nested working directory walk-up", func(t *testing.T) {
		root := t.TempDir()
		wd := filepath.Join(root, "wox.core", "plugin", "system", "mediaplayer")
		dylib := filepath.Join(root, "wox.core", ".build", "woxmr", woxMRLibraryName)
		require.NoError(t, os.MkdirAll(wd, 0755))
		require.NoError(t, os.MkdirAll(filepath.Dir(dylib), 0755))
		require.NoError(t, os.WriteFile(dylib, []byte("dylib"), 0755))

		got, err := resolveWoxMRLibraryPath(filepath.Join(t.TempDir(), "test.bin"), wd)
		require.NoError(t, err)
		require.Equal(t, dylib, got)
	})

	t.Run("missing dylib returns error", func(t *testing.T) {
		root := t.TempDir()
		_, err := resolveWoxMRLibraryPath(filepath.Join(root, "wox"), root)
		require.Error(t, err)
	})
}

func TestWoxMREntrySymbolForCommand(t *testing.T) {
	cases := map[string]string{
		mediaControlPlay:     "wox_mr_cli_play",
		mediaControlPause:    "wox_mr_cli_pause",
		mediaControlToggle:   "wox_mr_cli_toggle",
		mediaControlNext:     "wox_mr_cli_next",
		mediaControlPrevious: "wox_mr_cli_previous",
	}
	for cmd, want := range cases {
		got, err := woxMREntrySymbolForCommand(cmd)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}

	_, err := woxMREntrySymbolForCommand("unknown")
	require.Error(t, err)
}
