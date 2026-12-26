package migration

import (
	"context"
	"testing"
	"wox/common"
	"wox/database"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestURLHistoryIconsMigration(t *testing.T) {
	const history = `[{"Url":"https://one.test","Title":"One","Extra":42,"Icon":{"ImageType":"absolute","ImageData":"/foreign/icon.png"}},{"Url":"https://two.test","Icon":{"ImageType":"base64","ImageData":"embedded"}}]`
	const cleaned = `[{"Url":"https://one.test","Title":"One","Extra":42},{"Url":"https://two.test","Icon":{"ImageType":"base64","ImageData":"embedded"}}]`
	for _, tc := range []struct {
		name        string
		local       bool
		input, want string
		ops         int
	}{
		{"synced", false, history, cleaned, 1},
		{"local", true, history, cleaned, 0},
		{"portable", false, cleaned, cleaned, 0},
		{"invalid", false, "[", "[", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openQuickJumpMigrationDB(t)
			row := database.PluginSetting{PluginID: common.URLPluginID, Key: "recentUrls", Value: tc.input, IsLocal: tc.local}
			require.NoError(t, db.Create(&row).Error)
			for range 2 {
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return (&urlHistoryIconsMigration{}).Up(context.Background(), tx) }))
			}
			var updated database.PluginSetting
			require.NoError(t, db.First(&updated).Error)
			require.Equal(t, tc.local, updated.IsLocal)
			if tc.want == tc.input {
				require.Equal(t, tc.input, updated.Value)
			} else {
				require.JSONEq(t, tc.want, updated.Value)
			}
			var ops []database.Oplog
			require.NoError(t, db.Find(&ops).Error)
			require.Len(t, ops, tc.ops)
			if tc.ops == 1 {
				require.JSONEq(t, tc.want, ops[0].Value)
			}
		})
	}
}
