package migration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wox/database"
	"wox/setting"
	"wox/util"
	"wox/util/autostart"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const oldAutostartDesktop = "[Desktop Entry]\nType=Application\nName=Wox Launcher\nExec=/old/Wox\nHidden=false\nNoDisplay=false\nX-GNOME-Autostart-enabled=true\n"

// Run the real recorder over a temporary XDG tree, including a second launch
// after an external removal and a failed registration that must be retried.
func TestLinuxAutostartMigration(t *testing.T) {
	for _, tc := range []struct {
		name, pref, old, current string
		previousID, retry        bool
		want                     autostart.Status
	}{
		{"legacy", "true", oldAutostartDesktop, "", false, false, autostart.Enabled},
		{"old entry only", "", oldAutostartDesktop, "", false, false, autostart.Enabled},
		{"moved config and duplicate", "true", oldAutostartDesktop, "", true, false, autostart.Enabled},
		{"stored opt out", "false", oldAutostartDesktop, "", false, false, autostart.NotFound},
		{"removed by user", "true", "", "", false, false, autostart.NotFound},
		{"gnome disabled", "true", strings.Replace(oldAutostartDesktop, "enabled=true", "enabled=false", 1), "", false, false, autostart.Disabled},
		{"kde only", "true", oldAutostartDesktop + "OnlyShowIn=KDE;\nX-Example=keep\n[Desktop Action Extra]\nExec=/bin/false\n", "", false, false, autostart.Disabled},
		{"hidden override", "true", oldAutostartDesktop, "[Desktop Entry]\nHidden=true\n", false, false, autostart.Disabled},
		{"unrelated", "true", "[Desktop Entry]\nName=Other\n", "", false, false, autostart.NotFound},
		{"custom command", "true", strings.Replace(oldAutostartDesktop, "/old/Wox", "/custom/script", 1), "", false, false, autostart.NotFound},
		{"wrapper", "true", strings.Replace(oldAutostartDesktop, "/old/Wox", "/usr/bin/env /opt/Wox", 1), "", false, false, autostart.NotFound},
		{"broken current", "true", oldAutostartDesktop, "[Desktop Entry]\nName=Wox\n", false, false, autostart.Invalid},
		{"failure then retry", "true", oldAutostartDesktop, "", false, true, autostart.Enabled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
			t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
			exe := filepath.Join(home, "Wox.AppImage")
			t.Setenv("APPIMAGE", exe)
			db, err := gorm.Open(sqlite.Open(filepath.Join(home, "test.db")), &gorm.Config{})
			require.NoError(t, err)
			conn, err := db.DB()
			require.NoError(t, err)
			t.Cleanup(func() { _ = conn.Close() })
			require.NoError(t, db.AutoMigrate(&database.MigrationRecord{}, &database.WoxSetting{}, &database.Oplog{}))
			if tc.pref != "" {
				key := setting.PlatformSettingKey("EnableAutostart", util.PlatformLinux)
				require.NoError(t, db.Create(&database.WoxSetting{Key: key, Value: tc.pref}).Error)
			}
			registered := registeredMigrations
			registeredMigrations = []Migration{&linuxAutostartMigration{}}
			t.Cleanup(func() { registeredMigrations = registered })
			dir := filepath.Join(home, ".config", "autostart")
			require.NoError(t, os.MkdirAll(dir, 0700))
			old := filepath.Join(dir, "wox-launcher.desktop")
			if tc.old != "" {
				require.NoError(t, os.WriteFile(old, []byte(tc.old), 0600))
			}
			target, err := util.LinuxAutostartDesktopEntryPath()
			require.NoError(t, err)
			if tc.current != "" {
				require.NoError(t, os.MkdirAll(filepath.Dir(target), 0700))
				require.NoError(t, os.WriteFile(target, []byte(tc.current), 0600))
			}
			previous := filepath.Join(dir, util.LinuxDesktopFileName())
			if tc.previousID {
				data, err := util.BuildLinuxDesktopEntry(false, true)
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(previous, []byte(data+"X-Example=keep\n"), 0600))
			}
			if tc.retry {
				require.Error(t, RunWithDB(t.Context(), db))
				require.FileExists(t, old)
				require.NoFileExists(t, target)
			}
			require.NoError(t, os.WriteFile(exe, nil, 0700))
			require.NoError(t, RunWithDB(t.Context(), db))
			status, err := autostart.ReadStatus()
			require.NoError(t, err)
			require.Equal(t, tc.want, status)
			if tc.name == "kde only" || tc.name == "gnome disabled" {
				for _, key := range []string{"XDG_CURRENT_DESKTOP", "XDG_SESSION_DESKTOP", "DESKTOP_SESSION", "GDMSESSION"} {
					t.Setenv(key, "KDE")
				}
				t.Setenv("GNOME_DESKTOP_SESSION_ID", "")
				kdeStatus, err := autostart.ReadStatus()
				require.NoError(t, err)
				require.Equal(t, autostart.Enabled, kdeStatus)
				if tc.name == "kde only" {
					data, err := os.ReadFile(target)
					require.NoError(t, err)
					require.Contains(t, string(data), "OnlyShowIn=KDE;\nX-Example=keep\n[Desktop Action Extra]\nExec=/bin/false\n")
				}
			}
			if tc.name == "unrelated" || tc.name == "custom command" || tc.name == "wrapper" || tc.name == "broken current" {
				data, err := os.ReadFile(old)
				require.NoError(t, err)
				require.Equal(t, tc.old, string(data))
			} else {
				require.NoFileExists(t, old)
			}
			if tc.previousID {
				require.NoFileExists(t, previous)
				data, err := os.ReadFile(target)
				require.NoError(t, err)
				require.Contains(t, string(data), "X-Example=keep")
			}
			if status == autostart.Enabled {
				require.NoError(t, os.Remove(target))
				require.NoError(t, RunWithDB(t.Context(), db))
				require.NoFileExists(t, target)
			}
			var count int64
			require.NoError(t, db.Model(&database.Oplog{}).Count(&count).Error)
			require.Zero(t, count)
		})
	}
}
