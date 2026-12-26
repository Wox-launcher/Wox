package migration

import (
	"errors"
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

const legacyLoginAgent = `<plist version="1.0"><dict>
<key>Label</key><string>com.github.wox</string>
<key>ProgramArguments</key><array><string>/Applications/Wox.app</string></array>
<key>RunAtLoad</key><true/>
<key>LSUIElement</key><true/>
<key>ProcessType</key><string>Interactive</string>
<key>CFBundleIconFile</key><string>app.icns</string>
</dict></plist>`

// Run the real migration recorder twice. Removing a migrated login item in
// System Settings must not cause a second registration on the next launch.
func TestMacLoginItemMigration(t *testing.T) {
	for _, tc := range []struct {
		name          string
		stored, agent string
		main, legacy  autostart.Status
		wantCalls     int
	}{
		{"enabled", "true", legacyLoginAgent, autostart.NotFound, autostart.Enabled, 1},
		{"missing folder", "true", "", autostart.NotFound, autostart.NotFound, 1},
		{"removed by user", "true", "", autostart.NotFound, autostart.NotFound, 0},
		{"previously unregistered", "true", "", autostart.Disabled, autostart.NotFound, 0},
		{"different app", "true", strings.Replace(legacyLoginAgent, "Wox.app", "Other.app", 1), autostart.NotFound, autostart.Enabled, 0},
		{"custom behavior", "true", strings.Replace(legacyLoginAgent, "</dict>", "<key>KeepAlive</key><true/></dict>", 1), autostart.NotFound, autostart.Enabled, 0},
		{"clean install", "", "", autostart.NotFound, autostart.NotFound, 0},
		{"old agent only", "", legacyLoginAgent, autostart.Disabled, autostart.NotFound, 1},
		{"disabled", "false", legacyLoginAgent, autostart.Disabled, autostart.Enabled, 0},
		{"legacy veto", "true", legacyLoginAgent, autostart.Disabled, autostart.RequiresApproval, 0},
		{"native veto", "true", legacyLoginAgent, autostart.RequiresApproval, autostart.Enabled, 0},
		{"already native", "true", legacyLoginAgent, autostart.Enabled, autostart.Enabled, 0},
		{"external item", "false", "", autostart.Enabled, autostart.NotFound, 0},
		{"custom agent", "true", "<plist><dict/></plist>", autostart.Disabled, autostart.Enabled, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, m, path := loginItemFixture(t, tc.stored, tc.agent)
			if tc.name == "removed by user" {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
			}
			m.status = func() autostart.Status { return tc.main }
			m.legacyStatus = func(string) autostart.Status { return tc.legacy }
			calls := 0
			m.register = func() error {
				if tc.agent != "" {
					require.FileExists(t, path)
				}
				calls++
				return nil
			}
			require.NoError(t, RunWithDB(t.Context(), db))
			m.status = func() autostart.Status { return autostart.Disabled }
			require.NoError(t, RunWithDB(t.Context(), db))
			require.Equal(t, tc.wantCalls, calls)
			if tc.agent != "" && tc.agent != legacyLoginAgent {
				require.FileExists(t, path)
			} else {
				require.NoFileExists(t, path)
			}
			var oplogs int64
			require.NoError(t, db.Model(&database.Oplog{}).Count(&oplogs).Error)
			require.Zero(t, oplogs)
		})
	}
}

// A transient registration failure must preserve the old item and allow a retry.
func TestMacLoginItemMigrationRetry(t *testing.T) {
	db, m, path := loginItemFixture(t, "true", legacyLoginAgent)
	m.status = func() autostart.Status { return autostart.Disabled }
	m.legacyStatus = func(string) autostart.Status { return autostart.Enabled }
	failure := errors.New("temporary service error")
	m.register = func() error { return failure }
	require.ErrorIs(t, RunWithDB(t.Context(), db), failure)
	require.FileExists(t, path)
	m.register = func() error { return nil }
	require.NoError(t, RunWithDB(t.Context(), db))
	require.NoFileExists(t, path)
}

// Isolate the migration list and the LaunchAgents directory from the host.
func loginItemFixture(t *testing.T, stored, agent string) (*gorm.DB, *macLoginItemMigration, string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "login.db")), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, db.AutoMigrate(&database.MigrationRecord{}, &database.WoxSetting{}, &database.Oplog{}))
	if stored != "" {
		key := setting.PlatformSettingKey("EnableAutostart", util.PlatformMacOS)
		require.NoError(t, db.Create(&database.WoxSetting{Key: key, Value: stored}).Error)
	}
	home := t.TempDir()
	path := filepath.Join(home, "Library", "LaunchAgents", "com.github.wox.plist")
	if agent != "" {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
		require.NoError(t, os.WriteFile(path, []byte(agent), 0600))
	}
	m := &macLoginItemMigration{home: func() (string, error) { return home, nil }}
	before := registeredMigrations
	registeredMigrations = []Migration{m}
	t.Cleanup(func() { registeredMigrations = before })
	return db, m, path
}
