package migration

import (
	"encoding/json"
	"testing"

	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Both legacy formats preserve opaque plugin data on repeated upgrades.
func TestHomepageWidgetRowsMigration(t *testing.T) {
	for _, test := range []struct {
		name, marker string
		want         int
	}{{"packed", "", 4}, {"custom", `"RowBreak":2,`, 2}} {
		t.Run(test.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			require.NoError(t, err)
			require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}))
			store := setting.NewWoxSettingStore(db)
			const cards = `[{"Id":"a","Width":7,"Snapshot":{"Unknown":9007199254740993}},{"Id":"b","Width":5,"Settings":{"name":"me"}},{},{},{}]`
			require.NoError(t, store.Set("HomepageWidgetLayout", `{`+test.marker+`"Enabled":false,"Future":true,"Instances":`+cards+`}`))
			for range 2 {
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return (&homepageWidgetRowsMigration{}).Up(t.Context(), tx) }))
			}
			var raw map[string]json.RawMessage
			require.NoError(t, store.Get("HomepageWidgetLayout", &raw))
			require.NotContains(t, raw, "RowBreak")
			require.Equal(t, cards, string(raw["Instances"]))
			require.Equal(t, "true", string(raw["Future"]))
			settings := setting.NewWoxSetting(store)
			require.Equal(t, []int{test.want}, settings.HomepageWidgetLayout.Get().RowBreaks)
			require.False(t, settings.HomepageWidgetLayout.Get().Enabled)
			require.True(t, settings.ShowHomepageResults.Get())
			var count int64
			require.NoError(t, db.Model(&database.Oplog{}).Count(&count).Error)
			require.Zero(t, count)
		})
	}
}
