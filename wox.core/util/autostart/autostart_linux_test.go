package autostart

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wox/util"

	"github.com/stretchr/testify/require"
)

// Redirect all desktop and executable lookups to an isolated AppImage fixture.
func desktopFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "Custom Config"))
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	exe := filepath.Join(home, "Wox $test 100%.AppImage")
	t.Setenv("APPIMAGE", exe)
	require.NoError(t, os.WriteFile(exe, nil, 0700))
	path, err := util.LinuxAutostartDesktopEntryPath()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "Custom Config", "autostart", util.LinuxDesktopFileName()), path)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	entry, err := util.BuildLinuxDesktopEntry(false, true)
	require.NoError(t, err)
	require.Contains(t, entry, `Wox \\$test 100%%.AppImage"`)
	return path, entry
}

// Passive reads and startup repairs must leave desktop opt-outs untouched.
func TestLinuxAutostartStatus(t *testing.T) {
	path, original := desktopFixture(t)
	other := filepath.Join(t.TempDir(), "Wox.AppImage")
	require.NoError(t, os.WriteFile(other, nil, 0700))
	fields, _ := desktopFields([]byte(original))
	for _, tc := range []struct {
		name, data string
		want       Status
	}{
		{"enabled", original, Enabled},
		{"other installation", strings.Replace(original, fields["Exec"], `"`+other+`"`, 1), Invalid},
		{"hidden", strings.Replace(original, "Hidden=false", "Hidden=true", 1), Disabled},
		{"minimal override", "[Desktop Entry]\nHidden=true\n", Disabled},
		{"gnome", strings.Replace(original, "enabled=true", "enabled=false", 1), Disabled},
		{"wrong session", original + "OnlyShowIn=KDE;\n", Disabled},
		{"excluded", original + "NotShowIn=GNOME;\n", Disabled},
		{"missing prerequisite", original + "TryExec=/nonexistent/wox-test\n", Invalid},
		{"action only", "[Desktop Entry]\nType=Application\nName=Wox\n[Desktop Action New]\nExec=/bin/false\n", Invalid},
		{"empty", "", Invalid},
		{"custom command", original + "Exec=\"/custom/script\"\n", Invalid},
		{"foreign", strings.Replace(original, "Name=Wox", "Name=Other", 1), Unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(path, []byte(tc.data), 0600))
			status, err := ReadStatus()
			require.Equal(t, tc.want, status)
			if status == Unavailable {
				require.Error(t, err)
				require.Error(t, Update(true, nil))
			} else {
				require.NoError(t, err)
				require.NoError(t, RepairStale())
			}
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, tc.data, string(data))
		})
	}
}

// Exercise real file replacement, preservation of desktop extensions and rollback.
func TestLinuxAutostartRepair(t *testing.T) {
	path, template := desktopFixture(t)
	require.NoError(t, RepairStale())
	require.NoFileExists(t, path)
	before := "# Exec=\"/old/Wox\"\n" + template + "X-Example=keep\n[Desktop Action Extra]\nExec=/bin/false\n"
	lines := strings.Split(before, "\n")
	_, positions := desktopFields([]byte(before))
	lines[positions["Exec"]] = `Exec="/old/Wox"`
	require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0600))
	status, err := ReadStatus()
	require.NoError(t, err)
	require.Equal(t, Stale, status)
	require.NoError(t, RepairStale())
	failure := errors.New("database unavailable")
	require.ErrorIs(t, Update(false, func() error { return failure }), failure)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, before, string(data))
	require.NoError(t, Update(false, nil))
	require.NoFileExists(t, path)
	require.NoError(t, Update(true, nil))
	status, err = ReadStatus()
	require.NoError(t, err)
	require.Equal(t, Enabled, status)
	entry, err := inspect()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte(template+"X-External=true\n"), 0600))
	require.Error(t, entry.update(false, ReadStatus, nil))
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.Symlink(os.Getenv("APPIMAGE"), path))
	require.Error(t, Update(true, nil))
}
