package migration

import (
	"context"
	"strconv"
	"wox/database"
	"wox/setting"

	"gorm.io/gorm"
)

func init() { Register(&pluginStandbySwitchMigration{}) }

type pluginStandbySwitchMigration struct{}

func (*pluginStandbySwitchMigration) ID() string { return "20261206_plugin_standby_switch" }

func (*pluginStandbySwitchMigration) Description() string {
	return "Replace separate runtime standby counts with one device preference."
}

// Up preserves the opt-out when both runtimes had standby disabled.
func (*pluginStandbySwitchMigration) Up(_ context.Context, tx *gorm.DB) error {
	keys := []string{"NodejsStandbyCount", "PythonStandbyCount"}
	var legacy []database.WoxSetting
	if err := tx.Where("key IN ?", keys).Find(&legacy).Error; err != nil || len(legacy) == 0 {
		return err
	}
	disabled := 0
	for _, row := range legacy {
		if count, err := strconv.Atoi(row.Value); err == nil && count <= 0 {
			disabled++
		}
	}
	if disabled == len(keys) {
		var current int64
		if err := tx.Model(&database.WoxSetting{}).Where("key = ?", "EnablePluginStandby").Count(&current).Error; err != nil {
			return err
		}
		if current == 0 {
			if err := setting.NewWoxSettingStore(tx).SetWithSync("EnablePluginStandby", false, false); err != nil {
				return err
			}
		}
	}
	// Remove obsolete local rows so Cloud Sync cannot pick them up as unknown settings.
	return tx.Where("key IN ?", keys).Delete(&database.WoxSetting{}).Error
}
