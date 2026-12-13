package migration

import (
	"context"
	"errors"
	"wox/cloudsync"
	"wox/database"
	"wox/setting"
	"wox/util"

	"gorm.io/gorm"
)

func init() { Register(&splitCrossPlatformHotkeySyncMigration{}) }

type splitCrossPlatformHotkeySyncMigration struct{}

func (*splitCrossPlatformHotkeySyncMigration) ID() string {
	return "20261213_split_cross_platform_hotkey_sync"
}

func (*splitCrossPlatformHotkeySyncMigration) Description() string {
	return "Split legacy cross-platform hotkey sync toggle into independent launch, query, and launcher toggles."
}

// Up preserves legacy opt-in across all three new toggles without re-seeding SharedHotkey.* oplogs,
// so upgrading devices do not overwrite newer remote shortcuts.
func (*splitCrossPlatformHotkeySyncMigration) Up(_ context.Context, tx *gorm.DB) error {
	store := setting.NewWoxSettingStore(tx)
	var enabled bool
	err := store.Get(cloudsync.LegacyCrossPlatformHotkeysSetting, &enabled)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	if enabled {
		timestamp := util.GetSystemTimestamp()
		for _, key := range cloudsync.CrossPlatformHotkeyPolicyKeys() {
			var existing int64
			if err := tx.Model(&database.WoxSetting{}).Where("key = ?", key).Count(&existing).Error; err != nil {
				return err
			}
			if existing > 0 {
				continue
			}
			if err := tx.Save(&database.WoxSetting{Key: key, Value: "true"}).Error; err != nil {
				return err
			}
			if err := tx.Create(&database.Oplog{
				EntityType: cloudsync.EntityWoxSetting,
				EntityID:   key,
				Operation:  cloudsync.OpUpsert,
				Key:        key,
				Value:      "true",
				Timestamp:  timestamp,
			}).Error; err != nil {
				return err
			}
		}
	}

	if err := tx.Where("key = ?", cloudsync.LegacyCrossPlatformHotkeysSetting).Delete(&database.WoxSetting{}).Error; err != nil {
		return err
	}
	return tx.Where("entity_type = ? AND key = ? AND synced_to_cloud = ?", cloudsync.EntityWoxSetting, cloudsync.LegacyCrossPlatformHotkeysSetting, false).
		Delete(&database.Oplog{}).Error
}
