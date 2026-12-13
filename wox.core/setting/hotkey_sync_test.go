package setting

import (
	"encoding/json"
	"testing"
	"wox/cloudsync"
	"wox/database"
	"wox/util"

	"github.com/stretchr/testify/require"
)

func TestSharedHotkeyOplogsRequireOptIn(t *testing.T) {
	db := openSettingSyncDB(t)
	settings := NewWoxSetting(NewWoxSettingStore(db))
	sharedQueryKey := cloudsync.SharedHotkeyKey("QueryHotkeys")
	sharedMainKey := cloudsync.SharedHotkeyKey("MainHotkey")
	sharedActionKey := cloudsync.SharedHotkeyKey("ActionPanelHotkey")
	query := QueryHotkey{Hotkey: "ctrl+k", Query: "find project"}
	load := func(key string) []database.Oplog {
		var rows []database.Oplog
		require.NoError(t, db.Where("key = ?", key).Order("id").Find(&rows).Error)
		return rows
	}

	require.False(t, settings.CloudSyncCrossPlatformLaunchHotkeys.Get())
	require.False(t, settings.CloudSyncCrossPlatformQueryHotkeys.Get())
	require.False(t, settings.CloudSyncCrossPlatformLauncherHotkeys.Get())
	require.False(t, settings.AnyCrossPlatformHotkeySyncEnabled())

	require.NoError(t, settings.QueryHotkeys.Set([]QueryHotkey{query}))
	require.NoError(t, settings.MainHotkey.Set("alt+space"))
	require.Len(t, load(settings.QueryHotkeys.Key()), 1)
	require.Empty(t, load(sharedQueryKey))
	require.Empty(t, load(sharedMainKey))

	// Enabling only QueryHotkeys seeds query/result shared hotkeys without touching launch or launcher hotkeys.
	require.NoError(t, settings.CloudSyncCrossPlatformQueryHotkeys.Set(true))
	require.True(t, settings.AnyCrossPlatformHotkeySyncEnabled())
	require.Empty(t, load(sharedMainKey))
	require.Empty(t, load(sharedActionKey))
	require.Len(t, load(cloudsync.SharedHotkeyKey("ResultBindings")), 1)
	rows := load(sharedQueryKey)
	require.Len(t, rows, 1)
	require.Less(t, load(cloudsync.CrossPlatformQueryHotkeysSetting)[0].ID, rows[0].ID)

	var shared cloudsync.SharedHotkey
	require.NoError(t, json.Unmarshal([]byte(rows[0].Value), &shared))
	require.Equal(t, util.GetCurrentPlatform(), shared.Platform)
	encoded, err := json.Marshal([]QueryHotkey{query})
	require.NoError(t, err)
	require.JSONEq(t, string(encoded), string(shared.Value))

	query.Hotkey = "ctrl+j"
	require.NoError(t, settings.QueryHotkeys.Set([]QueryHotkey{query}))
	require.Len(t, load(sharedQueryKey), 2)

	// MainHotkey remains platform-only while LaunchHotkeys is off.
	require.NoError(t, settings.MainHotkey.Set("ctrl+space"))
	require.Empty(t, load(sharedMainKey))
	require.Len(t, load(settings.MainHotkey.Key()), 2)

	enabledOplogs, err := settings.EnabledSharedHotkeyOplogs(456)
	require.NoError(t, err)
	require.Len(t, enabledOplogs, 2) // QueryHotkeys + ResultBindings

	require.NoError(t, settings.CloudSyncCrossPlatformQueryHotkeys.Set(false))
	require.NoError(t, settings.QueryHotkeys.Set(nil))
	require.Len(t, load(sharedQueryKey), 2)
	require.Len(t, load(settings.QueryHotkeys.Key()), 3)
}
