package migration

import (
	"context"
	"gorm.io/gorm"
	"os"
	"path/filepath"
	"wox/database"
	"wox/plugin/thirdparty/raycast/extension"
	"wox/setting"
)

func init() { Register(&raycastLocalPreferences{}) }

type raycastLocalPreferences struct{}

func (*raycastLocalPreferences) ID() string { return "20261228_raycast_local_preferences" }
func (*raycastLocalPreferences) Description() string {
	return "Keep Raycast password and path preferences local to this device."
}

func (*raycastLocalPreferences) Up(ctx context.Context, tx *gorm.DB) error {
	return localizeRaycastPreferences(ctx, tx, extension.CollectionDirectory())
}

// localizeRaycastPreferences uses only the installed manifest for classification. Never infer secrets from a key name.
func localizeRaycastPreferences(ctx context.Context, tx *gorm.DB, root string) error {
	if !tx.Migrator().HasTable(&database.PluginSetting{}) {
		return nil
	}
	var rows []database.PluginSetting
	if err := tx.WithContext(ctx).Where("plugin_id LIKE ? AND is_local = ? AND (key LIKE ? OR key LIKE ?)", "raycast.%.%", false, "preference:%", "command:%").Order("plugin_id").Find(&rows).Error; err != nil {
		return err
	}
	var id string
	var descriptor *extension.Descriptor
	for _, row := range rows {
		if row.PluginID != id {
			id = row.PluginID
			descriptor = nil
			if !filepath.IsLocal(id) || filepath.Base(id) != id {
				continue
			}
			dir := filepath.Join(root, id)
			info, err := os.Lstat(dir)
			if err != nil || !info.IsDir() {
				continue
			}
			d, err := extension.Parse(dir)
			if err != nil && len(d.Issues) == 0 || d.Metadata.Id != id {
				continue
			}
			descriptor = &d
		}
		if descriptor == nil || !descriptor.LocalSetting(row.Key) {
			continue
		}
		// SetWithSync(false) also discards pending cloud operations for the previous value.
		if err := setting.NewPluginSettingStore(tx, id).SetWithSync(row.Key, row.Value, false); err != nil {
			return err
		}
	}
	return nil
}
