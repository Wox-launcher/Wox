package setting

import (
	"encoding/json"
	"errors"
	"wox/cloudsync"
	"wox/database"
	"wox/util"

	"gorm.io/gorm"
)

// CrossPlatformHotkeyPolicyEnabled reports whether the given cross-platform shortcut policy setting is enabled.
func (s *WoxSetting) CrossPlatformHotkeyPolicyEnabled(settingKey string) bool {
	if s == nil {
		return false
	}
	switch settingKey {
	case cloudsync.CrossPlatformLaunchHotkeysSetting:
		return s.CloudSyncCrossPlatformLaunchHotkeys != nil && s.CloudSyncCrossPlatformLaunchHotkeys.Get()
	case cloudsync.CrossPlatformQueryHotkeysSetting:
		return s.CloudSyncCrossPlatformQueryHotkeys != nil && s.CloudSyncCrossPlatformQueryHotkeys.Get()
	case cloudsync.CrossPlatformLauncherHotkeysSetting:
		return s.CloudSyncCrossPlatformLauncherHotkeys != nil && s.CloudSyncCrossPlatformLauncherHotkeys.Get()
	default:
		return false
	}
}

// AnyCrossPlatformHotkeySyncEnabled reports whether any cross-platform shortcut sync option is enabled.
func (s *WoxSetting) AnyCrossPlatformHotkeySyncEnabled() bool {
	if s == nil {
		return false
	}
	for _, key := range cloudsync.CrossPlatformHotkeyPolicyKeys() {
		if s.CrossPlatformHotkeyPolicyEnabled(key) {
			return true
		}
	}
	return false
}

// enqueueSharedHotkeyChange writes the shared copy in the setting's oplog transaction.
func (s *WoxSettingStore) enqueueSharedHotkeyChange(key string, value any) error {
	if cloudsync.IsCrossPlatformHotkeyPolicyKey(key) {
		if value == true {
			return s.enqueueCurrentHotkeysForPolicy(key)
		}
		return nil
	}
	base, platform, ok := SplitPlatformSettingKey(key)
	if !ok || platform != util.GetCurrentPlatform() {
		return nil
	}
	policyKey := cloudsync.SharedHotkeyPolicySetting(base)
	if policyKey == "" {
		return nil
	}
	var enabled bool
	if err := s.Get(policyKey, &enabled); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if !enabled {
		return nil
	}
	return s.enqueueSharedHotkey(base, value)
}

// enqueueCurrentHotkeysForPolicy seeds the account for one policy key from the device that enables it.
func (s *WoxSettingStore) enqueueCurrentHotkeysForPolicy(policyKey string) error {
	oplogs, err := NewWoxSetting(s).SharedHotkeyOplogsForPolicy(policyKey, util.GetSystemTimestamp())
	if err != nil || len(oplogs) == 0 {
		return err
	}
	return s.db.Create(&oplogs).Error
}

// SharedHotkeyOplogs describes all supported shortcuts for an explicit cloud snapshot.
func (s *WoxSetting) SharedHotkeyOplogs(timestamp int64) ([]database.Oplog, error) {
	return s.collectSharedHotkeyOplogs(timestamp, nil)
}

// SharedHotkeyOplogsForPolicy describes the shortcuts governed by one policy setting key.
func (s *WoxSetting) SharedHotkeyOplogsForPolicy(policyKey string, timestamp int64) ([]database.Oplog, error) {
	return s.collectSharedHotkeyOplogs(timestamp, func(base string) bool {
		return cloudsync.SharedHotkeyPolicySetting(base) == policyKey
	})
}

// EnabledSharedHotkeyOplogs describes the shortcuts whose cross-platform sync policy is currently enabled.
func (s *WoxSetting) EnabledSharedHotkeyOplogs(timestamp int64) ([]database.Oplog, error) {
	return s.collectSharedHotkeyOplogs(timestamp, func(base string) bool {
		return s.CrossPlatformHotkeyPolicyEnabled(cloudsync.SharedHotkeyPolicySetting(base))
	})
}

func (s *WoxSetting) collectSharedHotkeyOplogs(timestamp int64, include func(base string) bool) ([]database.Oplog, error) {
	items := []struct {
		base  string
		value any
	}{
		{"MainHotkey", s.MainHotkey.Get()},
		{"SelectionHotkey", s.SelectionHotkey.Get()},
		{"ActionPanelHotkey", s.ActionPanelHotkey.Get()},
		{"RefinementHotkey", s.RefinementHotkey.Get()},
		{"PreviewToggleHotkey", s.PreviewToggleHotkey.Get()},
		{"ClearQueryHotkey", s.ClearQueryHotkey.Get()},
		{"RecallQueryHotkey", s.RecallQueryHotkey.Get()},
		{"NavigationUpHotkey", s.NavigationUpHotkey.Get()},
		{"NavigationDownHotkey", s.NavigationDownHotkey.Get()},
		{"NavigationLeftHotkey", s.NavigationLeftHotkey.Get()},
		{"NavigationRightHotkey", s.NavigationRightHotkey.Get()},
		{"QueryHotkeys", s.QueryHotkeys.Get()},
		{"ResultBindings", s.ResultBindings.Get()},
	}
	oplogs := make([]database.Oplog, 0, len(items))
	for _, item := range items {
		if include != nil && !include(item.base) {
			continue
		}
		oplog, err := sharedHotkeyOplog(item.base, item.value)
		if err != nil {
			return nil, err
		}
		oplog.Timestamp = timestamp
		oplogs = append(oplogs, oplog)
	}
	return oplogs, nil
}

func (s *WoxSettingStore) enqueueSharedHotkey(base string, value any) error {
	oplog, err := sharedHotkeyOplog(base, value)
	if err != nil {
		return err
	}
	return writeCloudSyncOplog(s.db, oplog)
}

// sharedHotkeyOplog serializes the shared value while excluding result aliases.
func sharedHotkeyOplog(base string, value any) (database.Oplog, error) {
	if bindings, ok := value.([]ResultBinding); ok {
		hotkeys := make([]ResultBinding, 0, len(bindings))
		for _, binding := range bindings {
			if binding.Hotkey != "" {
				binding.Alias = ""
				hotkeys = append(hotkeys, binding)
			}
		}
		value = hotkeys
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return database.Oplog{}, err
	}
	payload, err := json.Marshal(cloudsync.SharedHotkey{
		Platform: util.GetCurrentPlatform(),
		Value:    encoded,
	})
	key := cloudsync.SharedHotkeyKey(base)
	return database.Oplog{EntityType: cloudsync.EntityWoxSetting, EntityID: key, Key: key, Value: PortableSettingIcons("", key, string(payload)), Operation: cloudsync.OpUpsert}, err
}
