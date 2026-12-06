package migration

import (
	"testing"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestPluginStandbySwitchMigration(t *testing.T) {
	for _, tc := range []struct {
		name, nodejs, python, current string
		want                          bool
	}{
		{name: "default enabled", want: true},
		{name: "both disabled", nodejs: "0", python: "0", want: false},
		{name: "one enabled", nodejs: "0", python: "3", want: true},
		{name: "one missing", nodejs: "0", want: true},
		{name: "preserve current", nodejs: "0", python: "0", current: "true", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			require.NoError(t, err)
			require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}))
			store := setting.NewWoxSettingStore(db)
			for key, value := range map[string]string{"NodejsStandbyCount": tc.nodejs, "PythonStandbyCount": tc.python, "EnablePluginStandby": tc.current} {
				if value != "" {
					require.NoError(t, store.Set(key, value))
				}
			}
			for range 2 {
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
					return (&pluginStandbySwitchMigration{}).Up(t.Context(), tx)
				}))
			}
			require.Equal(t, tc.want, setting.NewWoxSetting(store).EnablePluginStandby.Get())
			var legacy, operations int64
			require.NoError(t, db.Model(&database.WoxSetting{}).Where("key IN ?", []string{"NodejsStandbyCount", "PythonStandbyCount"}).Count(&legacy).Error)
			require.Zero(t, legacy)
			require.NoError(t, db.Model(&database.Oplog{}).Count(&operations).Error)
			require.Zero(t, operations)
		})
	}
}
