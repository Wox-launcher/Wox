package setting

import (
	"runtime"
	"testing"

	"wox/cloudsync"
	"wox/database"
)

func TestNavigationBindingsDefaultAndSync(t *testing.T) {
	db := openSettingSyncDB(t)
	settings := NewWoxSetting(NewWoxSettingStore(db))
	if got := settings.NavigationBindings.Get(); got != NavigationBindingModeOff {
		t.Fatalf("default = %q, want off", got)
	}
	if err := settings.NavigationBindings.Set(NavigationBindingModeVim); err != nil {
		t.Fatal(err)
	}
	reloaded := NewWoxSetting(NewWoxSettingStore(db))
	if got := reloaded.NavigationBindings.Get(); got != NavigationBindingModeVim {
		t.Fatalf("reloaded = %q, want vim", got)
	}
	if err := settings.NavigationBindings.Set(NavigationBindingModeCustom); err != nil {
		t.Fatal(err)
	}
	if got := NewWoxSetting(NewWoxSettingStore(db)).NavigationBindings.Get(); got != NavigationBindingModeCustom {
		t.Fatalf("reloaded custom = %q, want custom", got)
	}
	var count int64
	if err := db.Model(&database.Oplog{}).Where("key = ?", "NavigationBindings").Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("sync oplogs = %d, error = %v", count, err)
	}
	var stored database.WoxSetting
	if err := db.Where("key = ?", "NavigationBindings").First(&stored).Error; err != nil || stored.Value != "custom" {
		t.Fatalf("stored value = %q, error = %v", stored.Value, err)
	}
}

func TestPreviewToggleAndCustomNavigationHotkeys(t *testing.T) {
	db := openSettingSyncDB(t)
	settings := NewWoxSetting(NewWoxSettingStore(db))
	wantPreview := "ctrl+p"
	if runtime.GOOS == "darwin" {
		wantPreview = "command+p"
	}
	if got := settings.PreviewToggleHotkey.Get(); got != wantPreview {
		t.Fatalf("preview toggle default = %q, want %q", got, wantPreview)
	}
	if settings.NavigationUpHotkey.Get() != "" || settings.NavigationDownHotkey.Get() != "" ||
		settings.NavigationLeftHotkey.Get() != "" || settings.NavigationRightHotkey.Get() != "" {
		t.Fatal("custom navigation hotkeys should default to empty")
	}
	if err := settings.PreviewToggleHotkey.Set(""); err != nil {
		t.Fatal(err)
	}
	if got := NewWoxSetting(NewWoxSettingStore(db)).PreviewToggleHotkey.Get(); got != "" {
		t.Fatalf("cleared preview toggle = %q, want empty", got)
	}
	if err := settings.NavigationUpHotkey.Set("ctrl+p"); err != nil {
		t.Fatal(err)
	}
	if err := settings.NavigationDownHotkey.Set("ctrl+n"); err != nil {
		t.Fatal(err)
	}
	reloaded := NewWoxSetting(NewWoxSettingStore(db))
	if reloaded.NavigationUpHotkey.Get() != "ctrl+p" || reloaded.NavigationDownHotkey.Get() != "ctrl+n" {
		t.Fatalf("reloaded custom nav = up:%q down:%q", reloaded.NavigationUpHotkey.Get(), reloaded.NavigationDownHotkey.Get())
	}
	oplogs, err := reloaded.SharedHotkeyOplogs(123)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, entry := range oplogs {
		seen[entry.Key] = true
	}
	for _, base := range []string{"PreviewToggleHotkey", "NavigationUpHotkey", "NavigationDownHotkey", "NavigationLeftHotkey", "NavigationRightHotkey"} {
		if !seen[cloudsync.SharedHotkeyKey(base)] {
			t.Fatalf("SharedHotkeyOplogs missing %s", base)
		}
	}
}
