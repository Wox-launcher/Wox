package migration

import (
	"context"
	"encoding/json"
	"wox/cloudsync"
	"wox/common"
	"wox/database"
	"wox/setting"
	"wox/util"

	"gorm.io/gorm"
)

func init() { Register(&portableSettingIconsMigration{}) }

type portableSettingIconsMigration struct{}

func (*portableSettingIconsMigration) ID() string { return "20261226_wox_setting_icons" }
func (*portableSettingIconsMigration) Description() string {
	return "Remove device-specific icons from synchronized settings and result bindings."
}

// Up runs after the original URL migration. Restrict reads to the relevant settings
// so upgrading never loads large chat, clipboard history or note databases.
func (*portableSettingIconsMigration) Up(_ context.Context, tx *gorm.DB) error {
	var plugins []database.PluginSetting
	ids := []string{common.WindowManagerPluginID, common.AppPluginID, common.ClipboardPluginID, common.QuickJumpPluginID, common.URLPluginID, common.WebSearchPluginID}
	if err := tx.Where("plugin_id IN ?", ids).Find(&plugins).Error; err != nil {
		return err
	}
	for _, row := range plugins {
		clean := setting.PortableSettingIcons(row.PluginID, row.Key, row.Value)
		if clean == row.Value {
			continue
		}
		if err := setting.NewPluginSettingStore(tx, row.PluginID).SetWithSync(row.Key, clean, !row.IsLocal); err != nil {
			return err
		}
	}

	var settings []database.WoxSetting
	if err := tx.Where("key LIKE ? OR key LIKE ? OR key = ?", "ResultBindings%", "IgnoredHotkeyApps%", "TrayQueries").Find(&settings).Error; err != nil {
		return err
	}
	for _, row := range settings {
		clean := setting.PortableSettingIcons("", row.Key, row.Value)
		if clean == row.Value {
			continue
		}
		// Keep unknown binding fields intact. A raw JSON string must not be passed
		// to the typed shared-hotkey writer, which would encode it a second time.
		previous := row.Value
		if err := tx.Model(&row).Update("value", clean).Error; err != nil {
			return err
		}
		op := database.Oplog{EntityType: cloudsync.EntityWoxSetting, EntityID: row.Key, Key: row.Key, Value: clean, Operation: cloudsync.OpUpsert, Timestamp: util.GetSystemTimestamp()}
		if err := tx.Create(&op).Error; err != nil {
			return err
		}
		if row.Key == setting.PlatformSettingKey("ResultBindings", util.GetCurrentPlatform()) {
			if err := queuePortableResultHotkeys(tx, previous); err != nil {
				return err
			}
		}
	}
	return nil
}

// Avoid publishing unchanged shared hotkeys when the migration only cleaned aliases.
func queuePortableResultHotkeys(tx *gorm.DB, previous string) error {
	var entries []json.RawMessage
	if json.Unmarshal([]byte(previous), &entries) != nil {
		return nil
	}
	for _, entry := range entries {
		var binding struct{ Hotkey string }
		if json.Unmarshal(entry, &binding) != nil || binding.Hotkey == "" || setting.PortableSettingIcons("", "ResultBindings", string(entry)) == string(entry) {
			continue
		}
		settings := setting.NewWoxSetting(setting.NewWoxSettingStore(tx))
		if !settings.CloudSyncCrossPlatformQueryHotkeys.Get() {
			return nil
		}
		ops, err := settings.SharedHotkeyOplogsForPolicy(cloudsync.CrossPlatformQueryHotkeysSetting, util.GetSystemTimestamp())
		if err != nil {
			return err
		}
		for _, op := range ops {
			if op.Key == cloudsync.SharedHotkeyKey("ResultBindings") {
				return tx.Create(&op).Error
			}
		}
		break
	}
	return nil
}
