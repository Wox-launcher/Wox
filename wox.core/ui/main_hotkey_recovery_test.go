package ui

import (
	"context"
	"testing"

	"wox/database"
	corehotkey "wox/hotkey"
	"wox/setting"
	"wox/ui/contract"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Simulate a new recording committing while the previous shortcut was being probed.
func TestMainHotkeyRecoveryRejectsStaleOrCanceledProbe(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}))
	settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
	manager := &Manager{hotkeyService: corehotkey.NewService(corehotkey.Callbacks{})}
	const original, recorded = "alt+space", "ctrl+space"
	require.NoError(t, settings.MainHotkey.SetLocal(original))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, target := range []string{original, "ctrl+shift+space"} {
		request := contract.MainHotkeyRecovery{Expected: original, Hotkey: target}
		require.ErrorIs(t, manager.commitMainHotkeyRecovery(ctx, settings, request), context.Canceled)
	}
	require.NoError(t, settings.MainHotkey.SetLocal(recorded))
	for _, target := range []string{original, "ctrl+shift+space"} {
		request := contract.MainHotkeyRecovery{Expected: original, Hotkey: target}
		require.ErrorIs(t, manager.commitMainHotkeyRecovery(t.Context(), settings, request), context.Canceled)
	}
	require.Equal(t, recorded, setting.NewWoxSetting(setting.NewWoxSettingStore(db)).MainHotkey.Get())
	require.Empty(t, manager.hotkeyService.Snapshot())
}

// Recovery can ignore its own definition, but no other owner, including aliases.
func TestMainHotkeyRecoveryChecksOtherOwners(t *testing.T) {
	main := corehotkey.Entry{Source: corehotkey.SourceMain, CombineKey: "alt+space"}
	require.False(t, mainHotkeyRecoveryConflict("alt+space", []corehotkey.Entry{main}))
	for _, source := range []corehotkey.EntrySource{corehotkey.SourceSelection, corehotkey.SourceQuery, corehotkey.SourcePlugin, corehotkey.SourceResult} {
		entries := []corehotkey.Entry{main, {Source: source, CombineKey: "option+space"}}
		require.True(t, mainHotkeyRecoveryConflict("alt+space", entries), source)
		require.False(t, mainHotkeyRecoveryConflict("ctrl+space", entries), source)
	}
}
