package setting

import (
	"encoding/json"
	"testing"
	"wox/cloudsync"
	"wox/common"
	"wox/database"

	"github.com/stretchr/testify/require"
)

// Verify only application icon references change, including nested window assignments.
func TestPortableAppPickerIcons(t *testing.T) {
	const app = `{"Identity":"editor","Path":"/app","Icon":{"ImageType":"absolute","ImageData":"/foreign"},"Extra":9007199254740993}`
	for _, tc := range []struct{ id, key, raw string }{
		{"", "IgnoredHotkeyApps@windows", "[" + app + "]"},
		{common.WindowManagerPluginID, "windowGroups", `[{"Screens":[{"Assignments":[{"Slot":"left","App":` + app + `}]}]}]`},
		{common.QuickJumpPluginID, "ignoredApplications", `[{"App":` + app + `}]`},
		{common.ClipboardPluginID, "ignored_applications", `[{"App":` + app + `}]`},
		{common.AppPluginID, "IgnoreRules", `[{"Apps":[` + app + `]}]`},
	} {
		t.Run(tc.key, func(t *testing.T) {
			clean := PortableSettingIcons(tc.id, tc.key, tc.raw)
			require.NotContains(t, clean, "/foreign")
			require.Contains(t, clean, "9007199254740993")
			require.Contains(t, clean, `"Path":"/app"`)
			require.Equal(t, clean, PortableSettingIcons(tc.id, tc.key, clean))
			require.Equal(t, tc.raw, PortableSettingIcons("third-party", tc.key, tc.raw))
			if tc.id == "" {
				return
			}
			display := ResolveAppPickerIcons(tc.id, tc.key, clean, func(identity, path string) common.WoxImage {
				require.Equal(t, "editor", identity)
				require.Equal(t, "/app", path)
				return common.NewWoxImageAbsolutePath("/current")
			})
			require.Contains(t, display, "/current")
			require.JSONEq(t, clean, PortableSettingIcons(tc.id, tc.key, display))
		})
	}
}

func TestPortableIconsPreserveContent(t *testing.T) {
	const raw = `[{"content":"absolute:/text","iconData":"absolute:/cache"},{"iconData":"base64:embedded"}]`
	require.JSONEq(t, `[{"content":"absolute:/text"},{"iconData":"base64:embedded"}]`, PortableSettingIcons(common.ClipboardPluginID, "favorites", raw))
	require.Equal(t, raw, PortableSettingIcons(common.ClipboardPluginID, "unrelated", raw))
	require.Equal(t, "[", PortableSettingIcons(common.URLPluginID, "recentUrls", "["))
}

// Check both copies of result bindings, including the JSON stored inside action and tail fields.
func TestPortableResultBindingWrites(t *testing.T) {
	db := openSettingSyncDB(t)
	settings := NewWoxSetting(NewWoxSettingStore(db))
	require.NoError(t, db.Create(&database.WoxSetting{Key: cloudsync.CrossPlatformQueryHotkeysSetting, Value: "true"}).Error)
	binding := ResultBinding{Hash: "app", Alias: "alias", Hotkey: "ctrl+k", Icon: common.NewWoxImageAbsolutePath("/foreign/main"),
		ActionsJSON: `[{"Name":"Launch","Icon":{"ImageType":"fileicon","ImageData":"C:\\foreign"}}]`,
		TailsJSON:   `[{"Image":{"ImageType":"lazyloadimage","ImageData":"foreign"}},{"Image":{"ImageType":"base64","ImageData":"keep"}}]`,
		ContextData: common.ContextData{"Icon": "absolute:/restore"}}
	require.NoError(t, settings.ResultBindings.Set([]ResultBinding{binding}))
	var ops []database.Oplog
	require.NoError(t, db.Find(&ops).Error)
	require.Len(t, ops, 2)
	var row database.WoxSetting
	require.NoError(t, db.Where("key = ?", settings.ResultBindings.Key()).First(&row).Error)
	require.NotContains(t, row.Value, "foreign")
	for _, op := range ops {
		require.NotContains(t, op.Value, "foreign")
		require.Contains(t, op.Value, "keep")
		require.Contains(t, op.Value, "absolute:/restore")
		if op.Key == cloudsync.SharedHotkeyKey("ResultBindings") {
			var shared cloudsync.SharedHotkey
			require.NoError(t, json.Unmarshal([]byte(op.Value), &shared))
			require.NotContains(t, string(shared.Value), "alias")
			require.Contains(t, string(shared.Value), "ctrl+k")
		} else {
			require.JSONEq(t, row.Value, op.Value)
			require.Contains(t, op.Value, "alias")
		}
	}
}
