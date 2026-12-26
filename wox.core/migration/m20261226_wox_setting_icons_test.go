package migration

import (
	"context"
	"testing"
	"wox/cloudsync"
	"wox/common"
	"wox/database"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// Multiple runs must neither duplicate oplogs nor publish an alias as a shared hotkey.
func TestPortableSettingIconsMigration(t *testing.T) {
	const icons = `[{"App":{"Identity":"app","Path":"/launch","Icon":{"ImageType":"fileicon","ImageData":"/foreign"}}}]`
	for _, hotkey := range []string{"", "ctrl+k"} {
		t.Run("binding-"+hotkey, func(t *testing.T) {
			db := openQuickJumpMigrationDB(t)
			require.NoError(t, db.AutoMigrate(&database.WoxSetting{}))
			key := setting.PlatformSettingKey("ResultBindings", util.GetCurrentPlatform())
			require.NoError(t, db.Create(&[]database.WoxSetting{
				{Key: key, Value: `[{"Alias":"editor","Hash":"h","Hotkey":"` + hotkey + `","Icon":{"ImageType":"absolute","ImageData":"/foreign"},"Extra":1}]`},
				{Key: cloudsync.CrossPlatformQueryHotkeysSetting, Value: "true"},
			}).Error)
			require.NoError(t, db.Create(&[]database.PluginSetting{
				{PluginID: common.ClipboardPluginID, Key: "ignored_applications@darwin", Value: icons, IsLocal: true},
				{PluginID: common.QuickJumpPluginID, Key: "ignoredApplications@darwin", Value: icons},
			}).Error)
			for range 2 {
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return (&portableSettingIconsMigration{}).Up(context.Background(), tx) }))
			}
			var rows []database.PluginSetting
			require.NoError(t, db.Find(&rows).Error)
			require.Len(t, rows, 2)
			for _, row := range rows {
				require.Equal(t, row.PluginID == common.ClipboardPluginID, row.IsLocal)
				require.JSONEq(t, `[{"App":{"Identity":"app","Path":"/launch"}}]`, row.Value)
			}
			var saved database.WoxSetting
			require.NoError(t, db.Where("key = ?", key).First(&saved).Error)
			require.Contains(t, saved.Value, `"Extra":1`)
			require.Contains(t, saved.Value, "editor")
			require.NotContains(t, saved.Value, "foreign")
			var ops []database.Oplog
			require.NoError(t, db.Find(&ops).Error)
			want := 2
			if hotkey != "" {
				want++
			}
			require.Len(t, ops, want)
			for _, op := range ops {
				require.NotEqual(t, common.ClipboardPluginID, op.EntityID)
				require.NotContains(t, op.Value, "foreign")
				if op.Key == cloudsync.SharedHotkeyKey("ResultBindings") {
					require.Contains(t, op.Value, "ctrl+k")
					require.NotContains(t, op.Value, "editor")
				}
			}
		})
	}
}
