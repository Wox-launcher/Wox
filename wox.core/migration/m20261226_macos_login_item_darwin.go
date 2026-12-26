package migration

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wox/setting"
	"wox/util"
	"wox/util/autostart"

	"gorm.io/gorm"
	"howett.net/plist"
)

func init() {
	// A checkout can share the installed app's database. Leave its migration
	// pending until the actual .app can request a login item for itself.
	if !util.IsTestMode() && !testing.Testing() && autostart.IsAppBundle() {
		Register(&macLoginItemMigration{
			home: os.UserHomeDir, status: autostart.CurrentStatus,
			legacyStatus: autostart.LegacyStatus,
			register:     func() error { return autostart.Update(true, nil) },
		})
	}
}

// Remember the inspected agent until the transaction commits.
type macLoginItemMigration struct {
	home         func() (string, error)
	status       func() autostart.Status
	legacyStatus func(string) autostart.Status
	register     func() error
	legacyPath   string
	legacyData   []byte
}

func (*macLoginItemMigration) ID() string { return "20261226_macos_login_item" }

func (*macLoginItemMigration) Description() string {
	return "Replace the Wox LaunchAgent with the main application login item."
}

// Up is the only automatic registration. Future launches follow System Settings,
// including when the user has removed Wox from Open at Login.
func (m *macLoginItemMigration) Up(ctx context.Context, tx *gorm.DB) error {
	m.legacyData = nil
	home, err := m.home()
	if err != nil {
		return err
	}
	m.legacyPath = filepath.Join(home, "Library", "LaunchAgents", "com.github.wox.plist")
	info, err := os.Lstat(m.legacyPath)
	if os.IsNotExist(err) {
		// The old writer never created LaunchAgents. Only recover a failed
		// opt-in when that directory is absent and the app was never registered.
		if _, dirErr := os.Stat(filepath.Dir(m.legacyPath)); !os.IsNotExist(dirErr) {
			return dirErr
		}
		if m.status() != autostart.NotFound {
			return nil
		}
	} else if err != nil {
		return err
	} else {
		if !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(m.legacyPath)
		if err != nil {
			return err
		}
		var agent map[string]any
		if _, err := plist.Unmarshal(data, &agent); err != nil {
			return nil
		}
		args, _ := agent["ProgramArguments"].([]any)
		if len(args) != 1 {
			return nil
		}
		target, _ := args[0].(string)
		// A custom launchd job can reuse our label, add KeepAlive, or run
		// another application. Only retire the exact keys the old app wrote.
		if !filepath.IsAbs(target) || !strings.EqualFold(filepath.Base(target), "Wox.app") ||
			agent["Label"] != "com.github.wox" || agent["RunAtLoad"] != true || agent["LSUIElement"] != true ||
			agent["ProcessType"] != "Interactive" || agent["CFBundleIconFile"] != "app.icns" {
			return nil
		}
		disabled, ok := agent["Disabled"].(bool)
		if len(agent) != 6 && !(len(agent) == 7 && ok) {
			return nil
		}
		m.legacyData = data
		if disabled || m.legacyStatus(m.legacyPath) == autostart.RequiresApproval {
			return nil
		}
	}

	var enabled bool
	err = setting.NewWoxSettingStore(tx).Get(setting.PlatformSettingKey("EnableAutostart", util.PlatformMacOS), &enabled)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		enabled = m.legacyData != nil
	} else if err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	switch m.status() {
	case autostart.Enabled, autostart.RequiresApproval:
		return nil
	}
	// Registration is idempotent across transaction retries. A denied request
	// is a user decision, while a transient failure must leave the agent intact.
	err = m.register()
	if errors.Is(err, autostart.ErrRequiresApproval) {
		return nil
	}
	return err
}

// Do not remove a file that changed between inspection and the database commit.
func (m *macLoginItemMigration) AfterCommit(ctx context.Context) error {
	if m.legacyData == nil {
		return nil
	}
	info, err := os.Lstat(m.legacyPath)
	if os.IsNotExist(err) || err == nil && !info.Mode().IsRegular() {
		return nil
	}
	if err != nil {
		return err
	}
	data, err := os.ReadFile(m.legacyPath)
	if err != nil {
		return err
	}
	if bytes.Equal(data, m.legacyData) {
		return os.Remove(m.legacyPath)
	}
	return nil
}
