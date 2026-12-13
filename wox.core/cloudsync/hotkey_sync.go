package cloudsync

import (
	"encoding/json"
	"errors"
	"strings"
)

const (
	// LegacyCrossPlatformHotkeysSetting is retained for migration and compatibility with older clients.
	LegacyCrossPlatformHotkeysSetting = "CloudSyncCrossPlatformHotkeys"

	CrossPlatformLaunchHotkeysSetting   = "CloudSyncCrossPlatformLaunchHotkeys"
	CrossPlatformQueryHotkeysSetting    = "CloudSyncCrossPlatformQueryHotkeys"
	CrossPlatformLauncherHotkeysSetting = "CloudSyncCrossPlatformLauncherHotkeys"
)

const sharedHotkeyPrefix = "SharedHotkey."

var ErrSyncedHotkeyUnavailable = errors.New("shortcut synchronized but unavailable on this device")
var errSkippedHotkeyPolicy = errors.New("shortcut record does not match the current sync policy")

// SharedHotkey carries the source platform so the receiver can map modifier semantics.
type SharedHotkey struct {
	Platform string
	Value    json.RawMessage
}

// CrossPlatformHotkeyPolicyKeys returns the three independent cross-platform shortcut policy setting keys.
func CrossPlatformHotkeyPolicyKeys() []string {
	return []string{
		CrossPlatformLaunchHotkeysSetting,
		CrossPlatformQueryHotkeysSetting,
		CrossPlatformLauncherHotkeysSetting,
	}
}

// IsCrossPlatformHotkeyPolicyKey reports whether key is one of the current cross-platform shortcut toggles.
func IsCrossPlatformHotkeyPolicyKey(key string) bool {
	switch key {
	case CrossPlatformLaunchHotkeysSetting, CrossPlatformQueryHotkeysSetting, CrossPlatformLauncherHotkeysSetting:
		return true
	default:
		return false
	}
}

// SharedHotkeyPolicySetting returns the policy setting key governing the given base shortcut setting.
func SharedHotkeyPolicySetting(base string) string {
	switch base {
	case "MainHotkey", "SelectionHotkey":
		return CrossPlatformLaunchHotkeysSetting
	case "QueryHotkeys", "ResultBindings":
		return CrossPlatformQueryHotkeysSetting
	case "ActionPanelHotkey", "RefinementHotkey", "PreviewToggleHotkey", "ClearQueryHotkey", "RecallQueryHotkey",
		"NavigationUpHotkey", "NavigationDownHotkey", "NavigationLeftHotkey", "NavigationRightHotkey":
		return CrossPlatformLauncherHotkeysSetting
	default:
		return ""
	}
}

// SharedHotkeyKey returns the common cloud identity for a supported shortcut setting.
func SharedHotkeyKey(base string) string {
	if SharedHotkeyPolicySetting(base) == "" {
		return ""
	}
	return sharedHotkeyPrefix + base
}

func SharedHotkeyBase(key string) string {
	base, ok := strings.CutPrefix(key, sharedHotkeyPrefix)
	if !ok || SharedHotkeyKey(base) == "" {
		return ""
	}
	return base
}

// CrossPlatformHotkeyPolicy exposes the account opt-in to the sync engine.
type CrossPlatformHotkeyPolicy interface {
	CrossPlatformHotkeyPolicyEnabled(settingKey string) bool
}

func isHotkeySyncRecord(record CloudSyncRecord) bool {
	if record.EntityType != EntityWoxSetting {
		return false
	}
	base, _, ok := strings.Cut(record.Key, "@")
	return SharedHotkeyBase(record.Key) != "" || (ok && SharedHotkeyKey(base) != "")
}

func isLegacyCrossPlatformHotkeyPolicy(record CloudSyncRecord) bool {
	return record.EntityType == EntityWoxSetting && record.Key == LegacyCrossPlatformHotkeysSetting
}

func isCrossPlatformHotkeyPolicy(record CloudSyncRecord) bool {
	return record.EntityType == EntityWoxSetting && IsCrossPlatformHotkeyPolicyKey(record.Key)
}

// orderHotkeyPolicy applies legacy then current policy switches before any shortcuts in the same response.
func orderHotkeyPolicy(records []CloudSyncRecord) []CloudSyncRecord {
	bucket := func(record CloudSyncRecord) int {
		if isLegacyCrossPlatformHotkeyPolicy(record) {
			return 0
		}
		if isCrossPlatformHotkeyPolicy(record) {
			return 1
		}
		return 2
	}
	inOrder := true
	maxBucket := 0
	for _, record := range records {
		b := bucket(record)
		if b < maxBucket {
			inOrder = false
			break
		}
		maxBucket = b
	}
	if inOrder {
		return records
	}

	ordered := make([]CloudSyncRecord, 0, len(records))
	for target := 0; target <= 2; target++ {
		for _, record := range records {
			if bucket(record) == target {
				ordered = append(ordered, record)
			}
		}
	}
	return ordered
}

func (m *CloudSyncManager) shouldApplyHotkeyRecord(record CloudSyncRecord) bool {
	if !isHotkeySyncRecord(record) {
		return true
	}
	base := SharedHotkeyBase(record.Key)
	isShared := base != ""
	if !isShared {
		base, _, _ = strings.Cut(record.Key, "@")
	}
	if !isShared && base == "ResultBindings" {
		// This record still carries same-platform aliases while hotkeys use the shared record.
		return true
	}
	policy, ok := m.applier.(CrossPlatformHotkeyPolicy)
	enabled := ok && policy.CrossPlatformHotkeyPolicyEnabled(SharedHotkeyPolicySetting(base))
	return enabled == isShared
}
