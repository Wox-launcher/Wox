package migration

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"wox/setting"
	"wox/util"
	"wox/util/autostart"

	"gorm.io/gorm"
)

func init() {
	if util.IsProd() && !util.IsTestMode() && !testing.Testing() {
		Register(&linuxAutostartMigration{})
	}
}

// Only retire files whose contents still match the inspected Wox templates.
type linuxAutostartMigration struct {
	legacy map[string][]byte
}

func (*linuxAutostartMigration) ID() string { return "20261227_autostart_linux" }

func (*linuxAutostartMigration) Description() string {
	return "Consolidate Wox login entries in the active XDG configuration directory."
}

// The current XDG file takes precedence, even if disabled. Older versions
// always wrote to ~/.config and used two different desktop file names.
func (m *linuxAutostartMigration) Up(ctx context.Context, tx *gorm.DB) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	target, err := util.LinuxAutostartDesktopEntryPath()
	if err != nil {
		return err
	}
	const oldName = "wox-launcher.desktop"
	oldDir := filepath.Join(home, ".config", "autostart")
	oldDesktop := filepath.Join(oldDir, util.LinuxDesktopFileName())
	targetInfo, err := os.Stat(target)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	m.legacy = make(map[string][]byte)
	var source []byte
	for _, path := range []string{
		oldDesktop,
		filepath.Join(filepath.Dir(target), oldName),
		filepath.Join(oldDir, oldName),
	} {
		if path == target || m.legacy[path] != nil {
			continue
		}
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		// XDG_CONFIG_HOME may itself be a symlink to ~/.config.
		if !info.Mode().IsRegular() || targetInfo != nil && os.SameFile(info, targetInfo) {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if autostart.LegacyDesktop(data, filepath.Base(path) == oldName) {
			m.legacy[path] = data
			if source == nil {
				source = data
			}
		}
	}
	if source == nil {
		return nil
	}
	if targetInfo != nil {
		// Do not retire a working fallback if the current file is malformed
		// or belongs to another program. Leave both files for manual review.
		status, err := autostart.ReadStatus()
		if err != nil || status == autostart.Invalid {
			m.legacy = nil
			return nil
		}
		if status == autostart.Stale {
			return autostart.RepairStale()
		}
		return nil
	}
	// An old-name file was sometimes left behind when autostart was turned off.
	var enabled bool
	err = setting.NewWoxSettingStore(tx).Get(setting.PlatformSettingKey("EnableAutostart", util.PlatformLinux), &enabled)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err == nil && !enabled {
		return nil
	}
	return autostart.MigrateDesktop(source)
}

// A desktop settings editor can change a file during migration.
func (m *linuxAutostartMigration) AfterCommit(ctx context.Context) error {
	var result error
	for path, before := range m.legacy {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err == nil && info.Mode().IsRegular() {
			var current []byte
			current, err = os.ReadFile(path)
			if err == nil && bytes.Equal(current, before) {
				err = os.Remove(path)
			}
		}
		result = errors.Join(result, err)
	}
	return result
}
