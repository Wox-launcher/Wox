package migration

import (
	"context"
	"wox/cloudsync"
	"wox/database"
	"wox/setting"

	"gorm.io/gorm"
)

type syncPrivacyMigration struct{}

func init()                              { Register(&syncPrivacyMigration{}) }
func (*syncPrivacyMigration) ID() string { return "20261214_sync_privacy" }
func (*syncPrivacyMigration) Description() string {
	return "Remove device-only fields from queued cloud uploads."
}

// Up preserves oplog identities and ordering so a discarded row still supersedes older values.
func (*syncPrivacyMigration) Up(ctx context.Context, tx *gorm.DB) error {
	var rows []database.Oplog
	return tx.WithContext(ctx).Where("entity_type = ? AND synced_to_cloud = ? AND cloud_sync_discarded = ?", cloudsync.EntityWoxSetting, false, false).FindInBatches(&rows, 200, func(batch *gorm.DB, _ int) error {
		for _, row := range rows {
			key := row.Key
			if base, _, ok := setting.SplitPlatformSettingKey(key); ok {
				key = base
			}
			updates := map[string]any{"cloud_sync_discarded": true, "value": ""}
			switch key {
			case "CustomPythonPath", "CustomNodejsPath", "HttpProxyEnabled", "HttpProxyUrl", "AIMCPServers":
			case "AIProviders":
				if row.Operation != cloudsync.OpUpsert {
					continue
				}
				value, err := setting.SanitizeSyncedAIProvidersJSON(row.Value)
				if err == nil {
					if value == row.Value {
						continue
					}
					updates = map[string]any{"value": value}
				}
			default:
				continue
			}
			if err := batch.Model(&database.Oplog{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
		return nil
	}).Error
}
