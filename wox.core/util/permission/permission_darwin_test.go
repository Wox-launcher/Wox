package permission

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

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
