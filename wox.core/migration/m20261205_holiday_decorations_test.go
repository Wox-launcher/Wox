package migration

import (
	"testing"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// A fresh install gets the new default. Existing opt-outs and a newer synced
// preference survive the rename, including a repeated migration attempt.
func TestHolidayDecorationPreferenceMigration(t *testing.T) {
	for _, c := range []struct {
		name, legacy, current string
		want                  bool
		ops                   int64
	}{
		{"fresh", "", "", true, 0},
		{"opt-out", "false", "", false, 2},
		{"opt-in", "true", "", true, 2},
		{"already synced", "true", "false", false, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			require.NoError(t, err)
			require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}))
			for key, val := range map[string]string{"WinterSnowfall": c.legacy, "HolidayDecorations": c.current} {
				if val != "" {
					require.NoError(t, db.Create(&database.WoxSetting{Key: key, Value: val}).Error)
				}
			}
			for range 2 {
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					return (&holidayDecorationsMigration{}).Up(t.Context(), tx)
				}))
			}
			settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
			require.Equal(t, c.want, settings.HolidayDecorations.Get())
			var oldRows, operations int64
			require.NoError(t, db.Model(&database.WoxSetting{}).Where("key = ?", "WinterSnowfall").Count(&oldRows).Error)
			require.Zero(t, oldRows)
			require.NoError(t, db.Model(&database.Oplog{}).Count(&operations).Error)
			require.Equal(t, c.ops, operations)
		})
	}
}
