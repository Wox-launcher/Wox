package migration

import (
	"context"
	"errors"
	"wox/database"
	"wox/setting"

	"gorm.io/gorm"
)

func init() { Register(&holidayDecorationsMigration{}) }

type holidayDecorationsMigration struct{}

func (*holidayDecorationsMigration) ID() string { return "20261205_holiday_decorations" }

func (*holidayDecorationsMigration) Description() string {
	return "Preserve the snowfall preference for holiday decorations."
}

// Only an explicitly saved preference overrides the new enabled default.
func (*holidayDecorationsMigration) Up(_ context.Context, tx *gorm.DB) error {
	store := setting.NewWoxSettingStore(tx)
	var enabled bool
	err := store.Get("WinterSnowfall", &enabled)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var existing int64
	if err := tx.Model(&database.WoxSetting{}).Where("key = ?", "HolidayDecorations").Count(&existing).Error; err != nil {
		return err
	}
	if existing == 0 {
		if err := store.SetWithSync("HolidayDecorations", enabled, true); err != nil {
			return err
		}
	}
	return store.DeleteWithSync("WinterSnowfall", true)
}
