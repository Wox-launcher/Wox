package settingadapter

import (
	"encoding/json"
	"testing"
	"wox/cloudsync"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
)

func TestMapSharedQueryHotkeysInBothDirections(t *testing.T) {
	windows := setting.QueryHotkey{Hotkey: "ctrl+shift+k", Query: "run C:\\work\\ctrl.txt", Name: "Run", IsSilentExecution: true}
	raw, err := json.Marshal([]setting.QueryHotkey{windows})
	require.NoError(t, err)
	mac, err := mapSharedHotkey("QueryHotkeys", cloudsync.SharedHotkey{Platform: "windows", Value: raw}, "darwin")
	require.NoError(t, err)
	expected := windows
	expected.Hotkey = "cmd+shift+k"
	require.Equal(t, []setting.QueryHotkey{expected}, mac)

	expected.Hotkey = "cmd+shift+j"
	raw, err = json.Marshal([]setting.QueryHotkey{expected})
	require.NoError(t, err)
	back, err := mapSharedHotkey("QueryHotkeys", cloudsync.SharedHotkey{Platform: "darwin", Value: raw}, "windows")
	require.NoError(t, err)
	windows.Hotkey = "ctrl+shift+j"
	require.Equal(t, []setting.QueryHotkey{windows}, back)
}

// In-app bindings must round-trip keys that native global registration cannot accept.
func TestMapSharedClearQueryHotkeyWithBackspace(t *testing.T) {
	shared := cloudsync.SharedHotkey{Platform: "windows", Value: json.RawMessage(`"ctrl+shift+backspace"`)}
	key, err := mapSharedHotkey("ClearQueryHotkey", shared, "windows")
	require.NoError(t, err)
	require.Equal(t, "ctrl+shift+backspace", key)

	key, err = mapSharedHotkey("ClearQueryHotkey", shared, "darwin")
	require.NoError(t, err)
	require.Equal(t, "cmd+shift+backspace", key)

	_, err = mapSharedHotkey("MainHotkey", shared, "darwin")
	require.Error(t, err)

	shared.Value = json.RawMessage(`""`)
	key, err = mapSharedHotkey("ClearQueryHotkey", shared, "darwin")
	require.NoError(t, err)
	require.Equal(t, "", key)
}

func TestApplyLegacyCrossPlatformHotkeys(t *testing.T) {
	initSnapshotterTestDatabase(t)
	db := database.GetDB()

	woxSetting := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
	require.NoError(t, applyLegacyCrossPlatformHotkeys(woxSetting, cloudsync.OpUpsert, "true"))
	require.True(t, woxSetting.CloudSyncCrossPlatformLaunchHotkeys.Get())
	require.True(t, woxSetting.CloudSyncCrossPlatformQueryHotkeys.Get())
	require.True(t, woxSetting.CloudSyncCrossPlatformLauncherHotkeys.Get())

	var ops int64
	require.NoError(t, db.Model(&database.Oplog{}).Count(&ops).Error)
	require.Zero(t, ops)

	// Once any split key exists locally, a subsequent legacy record must not overwrite it.
	require.NoError(t, woxSetting.CloudSyncCrossPlatformLaunchHotkeys.SetLocal(false))
	require.NoError(t, applyLegacyCrossPlatformHotkeys(woxSetting, cloudsync.OpUpsert, "true"))
	require.False(t, woxSetting.CloudSyncCrossPlatformLaunchHotkeys.Get())
}
