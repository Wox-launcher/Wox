package settingadapter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"wox/cloudsync"
	"wox/database"
	"wox/setting"
	"wox/ui"
	"wox/util"
	"wox/util/hotkey"
)

func (a *LocalSettingApplier) CrossPlatformHotkeyPolicyEnabled(settingKey string) bool {
	settings := setting.GetSettingManager().GetWoxSetting(context.Background())
	return settings != nil && settings.CrossPlatformHotkeyPolicyEnabled(settingKey)
}

// applyLegacyCrossPlatformHotkeys migrates a remote legacy toggle locally only when no split policy key exists yet.
func applyLegacyCrossPlatformHotkeys(woxSetting *setting.WoxSetting, op, raw string) error {
	db := database.GetDB()
	if db != nil {
		var existing int64
		if err := db.Model(&database.WoxSetting{}).Where("key IN ?", cloudsync.CrossPlatformHotkeyPolicyKeys()).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return nil
		}
	}
	if op != cloudsync.OpUpsert || strings.TrimSpace(raw) != "true" {
		return nil
	}
	for _, value := range []*setting.WoxSettingValue[bool]{
		woxSetting.CloudSyncCrossPlatformLaunchHotkeys,
		woxSetting.CloudSyncCrossPlatformQueryHotkeys,
		woxSetting.CloudSyncCrossPlatformLauncherHotkeys,
	} {
		if value == nil {
			continue
		}
		if err := value.SetLocal(true); err != nil {
			return err
		}
	}
	return nil
}

// applySyncedResultAliases leaves shared hotkeys intact when applying same-platform aliases.
func applySyncedResultAliases(settings *setting.WoxSetting, op, raw string) error {
	var aliases []setting.ResultBinding
	switch op {
	case cloudsync.OpUpsert:
		if err := json.Unmarshal([]byte(raw), &aliases); err != nil {
			return err
		}
	case cloudsync.OpDelete:
	default:
		return fmt.Errorf("unexpected result alias operation %q", op)
	}
	return settings.ResultBindings.SetLocal(setting.MergeResultHotkeysAndAliases(settings.ResultBindings.Get(), aliases))
}

// applySharedHotkey maps an account shortcut to the receiving device before registration.
func (a *LocalSettingApplier) applySharedHotkey(ctx context.Context, base, op, raw string) error {
	if op != cloudsync.OpUpsert {
		return fmt.Errorf("unexpected shared shortcut operation %q", op)
	}
	var shared cloudsync.SharedHotkey
	if err := json.Unmarshal([]byte(raw), &shared); err != nil {
		return err
	}
	value, err := mapSharedHotkey(base, shared, util.GetCurrentPlatform())
	if err != nil {
		return fmt.Errorf("map shared shortcut %s: %w", base, err)
	}
	return ui.GetUIManager().ApplySyncedHotkeySetting(ctx, base, value)
}

// mapSharedHotkey converts only the key combinations within each typed setting.
func mapSharedHotkey(base string, shared cloudsync.SharedHotkey, target string) (any, error) {
	mapKey := func(key string) (string, error) {
		return hotkey.MapHotkeyBetweenPlatforms(key, shared.Platform, target)
	}
	switch base {
	case "QueryHotkeys":
		var entries []setting.QueryHotkey
		if err := json.Unmarshal(shared.Value, &entries); err != nil {
			return nil, err
		}
		for i := range entries {
			key, err := mapKey(entries[i].Hotkey)
			if err != nil {
				return nil, err
			}
			entries[i].Hotkey = key
		}
		return entries, nil
	case "ResultBindings":
		var entries []setting.ResultBinding
		if err := json.Unmarshal(shared.Value, &entries); err != nil {
			return nil, err
		}
		for i := range entries {
			key, err := mapKey(entries[i].Hotkey)
			if err != nil {
				return nil, err
			}
			entries[i].Hotkey = key
		}
		return entries, nil
	default:
		var key string
		if err := json.Unmarshal(shared.Value, &key); err != nil {
			return nil, err
		}
		if base == "MainHotkey" || base == "SelectionHotkey" {
			return mapKey(key)
		}
		return hotkey.MapComboBetweenPlatforms(key, shared.Platform, target)
	}
}
