package migration

import (
	"context"
	"errors"
	"wox/cloudsync"
	"wox/common/widget"
	"wox/database"

	"gorm.io/gorm"
)

func init() { Register(&homepageWidgetSyncMigration{}) }

type homepageWidgetSyncMigration struct{}

func (*homepageWidgetSyncMigration) ID() string { return "20261223_homepage_widget_sync" }
func (*homepageWidgetSyncMigration) Description() string {
	return "Queue existing homepage widget configuration for Cloud Sync."
}

// Up leaves the original local row (including snapshots) untouched. An upgrade
// is not a user edit: any dated change from another device should win over it.
func (*homepageWidgetSyncMigration) Up(ctx context.Context, tx *gorm.DB) error {
	const key = "HomepageWidgetLayout"
	var saved database.WoxSetting
	err := tx.WithContext(ctx).Where("key = ?", key).First(&saved).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	layout, err := widget.DecodeHomepageConfig(saved.Value)
	if err != nil || len(layout.Instances) == 0 && layout.Enabled {
		// Do not publish corrupt legacy rows or a default empty homepage.
		return nil
	}
	var count int64
	if err := tx.Model(&database.Oplog{}).Where("entity_type = ? AND key = ?", cloudsync.EntityWoxSetting, key).Count(&count).Error; err != nil || count > 0 {
		return err
	}
	value, err := widget.HomepageConfigJSON(saved.Value, nil)
	if err != nil {
		return err
	}
	return tx.Create(&database.Oplog{
		EntityType: cloudsync.EntityWoxSetting, EntityID: key, Key: key, Operation: cloudsync.OpUpsert, Value: value,
		Timestamp: 1, // The oldest positive client timestamp accepted by authenticated sync.
	}).Error
}
