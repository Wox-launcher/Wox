package migration

import (
	"context"
	"encoding/json"
	"errors"
	"wox/common"
	"wox/database"
	"wox/setting"

	"gorm.io/gorm"
)

func init() { Register(&urlHistoryIconsMigration{}) }

type urlHistoryIconsMigration struct{}

func (*urlHistoryIconsMigration) ID() string { return "20261226_url_history_icons" }

func (*urlHistoryIconsMigration) Description() string {
	return "Remove device-specific icon paths from URL history."
}

// Up removes only file references. Preserve embedded icons and unknown history fields.
func (*urlHistoryIconsMigration) Up(_ context.Context, tx *gorm.DB) error {
	var row database.PluginSetting
	err := tx.Where("plugin_id = ? AND key = ?", common.URLPluginID, "recentUrls").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	var history []map[string]json.RawMessage
	if json.Unmarshal([]byte(row.Value), &history) != nil {
		// An unreadable plugin setting must not block application startup.
		return nil
	}
	changed := false
	for _, item := range history {
		var icon common.WoxImage
		if json.Unmarshal(item["Icon"], &icon) != nil {
			continue
		}
		if icon.ImageType == common.WoxImageTypeAbsolutePath || icon.ImageType == common.WoxImageTypeFileIcon {
			delete(item, "Icon")
			changed = true
		}
	}
	if !changed {
		return nil
	}
	encoded, err := json.Marshal(history)
	if err != nil {
		return err
	}
	return setting.NewPluginSettingStore(tx, row.PluginID).SetWithSync(row.Key, string(encoded), !row.IsLocal)
}
