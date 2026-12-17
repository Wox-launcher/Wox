package migration

import (
	"context"
	"encoding/json"
	"strings"
	"wox/database"

	"gorm.io/gorm"
)

func init() {
	Register(&m20261217CloudSyncRetryPluginIndex{})
}

type m20261217CloudSyncRetryPluginIndex struct{}

func (m *m20261217CloudSyncRetryPluginIndex) ID() string {
	return "20261217_cloud_sync_retry_plugin_index"
}

func (m *m20261217CloudSyncRetryPluginIndex) Description() string {
	return "Backfill plugin_id index column on existing cloud_sync_retries rows"
}

func (m *m20261217CloudSyncRetryPluginIndex) IsNeeded(ctx context.Context, db *gorm.DB) (bool, error) {
	if !db.Migrator().HasTable(&database.CloudSyncRetry{}) {
		return false, nil
	}
	var count int64
	if err := db.WithContext(ctx).Model(&database.CloudSyncRetry{}).Where("plugin_id = ''").Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// Up parses encrypted retry envelopes' plaintext routing metadata to populate plugin_id for instant per-plugin replay.
func (m *m20261217CloudSyncRetryPluginIndex) Up(ctx context.Context, tx *gorm.DB) error {
	var rows []database.CloudSyncRetry
	if err := tx.WithContext(ctx).Where("plugin_id = ''").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		var envelope struct {
			EntityType string `json:"entity_type"`
			PluginID   string `json:"plugin_id"`
		}
		if err := json.Unmarshal([]byte(row.Record), &envelope); err != nil {
			continue
		}
		if envelope.EntityType != "plugin_setting" {
			continue
		}
		pluginID := strings.ToLower(strings.TrimSpace(envelope.PluginID))
		if pluginID == "" {
			continue
		}
		if err := tx.WithContext(ctx).Model(&database.CloudSyncRetry{}).
			Where("id = ?", row.ID).
			Update("plugin_id", pluginID).Error; err != nil {
			return err
		}
	}
	return nil
}
