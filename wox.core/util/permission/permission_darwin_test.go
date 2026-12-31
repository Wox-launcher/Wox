package permission

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"wox/common"

	"github.com/stretchr/testify/require"
)

func TestPermissionPluginIconPNG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "icon.svg")
	icon := common.NewWoxImageAbsolutePath(path)
	require.Empty(t, permissionPluginIconPNG(common.WoxImage{}, false))
	require.Empty(t, permissionPluginIconPNG(icon, false))
	require.NoError(t, os.WriteFile(path, []byte("invalid"), 0600))
	require.Empty(t, permissionPluginIconPNG(icon, false))

	const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><rect width="16" height="16" fill="var(--wox-theme-icon-color)"/></svg>`
	require.NoError(t, os.WriteFile(path, []byte(svg), 0600))
	for _, dark := range []bool{false, true} {
		img, err := png.Decode(bytes.NewReader(permissionPluginIconPNG(icon, dark)))
		require.NoError(t, err)
		require.Equal(t, 64, img.Bounds().Dx())
		r, _, _, a := img.At(32, 32).RGBA()
		require.Equal(t, uint32(0xffff), a)
		require.Equal(t, dark, r == 0xffff)
	}
}

func TestFullDiskAccessProbePaths(t *testing.T) {
	home := "/Users/alice"
	got := fullDiskAccessProbePaths(home)
	want := []string{
		filepath.Join(home, "Library", "Application Support", "com.apple.TCC", "TCC.db"),
		"/Library/Application Support/com.apple.TCC/TCC.db",
		"/Library/Preferences/com.apple.TimeMachine.plist",
		filepath.Join(home, "Library", "Safari", "Bookmarks.plist"),
		filepath.Join(home, "Library", "Messages", "chat.db"),
	}
	require.Equal(t, want, got)

	gotWithoutHome := fullDiskAccessProbePaths("")
	require.Equal(t, []string{
		"/Library/Application Support/com.apple.TCC/TCC.db",
		"/Library/Preferences/com.apple.TimeMachine.plist",
	}, gotWithoutHome)
}

func TestProbeFullDiskAccessPaths(t *testing.T) {
	paths := fullDiskAccessProbePaths("/Users/alice")

	t.Run("grants when user TCC missing but system TCC readable", func(t *testing.T) {
		state := probeFullDiskAccessPaths(paths, func(path string) error {
			if path == "/Library/Application Support/com.apple.TCC/TCC.db" {
				return nil
			}
			return os.ErrNotExist
		})
		require.Equal(t, MacOSPermissionGranted, state)
	})

	t.Run("grants when earlier path denied but later path readable", func(t *testing.T) {
		state := probeFullDiskAccessPaths(paths, func(path string) error {
			if path == "/Library/Preferences/com.apple.TimeMachine.plist" {
				return nil
			}
			return os.ErrPermission
		})
		require.Equal(t, MacOSPermissionGranted, state)
	})

	t.Run("notGranted when missing and denied", func(t *testing.T) {
		state := probeFullDiskAccessPaths(paths, func(path string) error {
			if path == paths[0] {
				return os.ErrNotExist
			}
			return os.ErrPermission
		})
		require.Equal(t, MacOSPermissionNotGranted, state)
	})

	t.Run("unknown when all paths missing", func(t *testing.T) {
		state := probeFullDiskAccessPaths(paths, func(string) error {
			return os.ErrNotExist
		})
		require.Equal(t, MacOSPermissionUnknown, state)
	})
}

func TestGetFullDiskAccessPermissionStateLiveIsKnown(t *testing.T) {
	state := GetFullDiskAccessPermissionState(context.Background())
	require.NotEqual(t, MacOSPermissionUnknown, state)
}
