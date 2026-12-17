package migration

import (
	"context"
	"encoding/json"
	"strings"
	"wox/database"

	"gorm.io/gorm"
)

func init() {
	Register(&m20261218CloudSyncRetryRecordKey{})
}

type m20261218CloudSyncRetryRecordKey struct{}

func (m *m20261218CloudSyncRetryRecordKey) ID() string {
	return "20261218_cloud_sync_retry_record_key"
}

func (m *m20261218CloudSyncRetryRecordKey) Description() string {
	return "Backfill record_key index column on existing cloud_sync_retries rows"
}

func (m *m20261218CloudSyncRetryRecordKey) IsNeeded(ctx context.Context, db *gorm.DB) (bool, error) {
	if !db.Migrator().HasTable(&database.CloudSyncRetry{}) {
		return false, nil
	}
	var count int64
	if err := db.WithContext(ctx).Model(&database.CloudSyncRetry{}).Where("record_key = ''").Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// Up parses encrypted retry envelopes' plaintext routing metadata to populate record_key for O(1) per-key deduplication.
func (m *m20261218CloudSyncRetryRecordKey) Up(ctx context.Context, tx *gorm.DB) error {
	var rows []database.CloudSyncRetry
	if err := tx.WithContext(ctx).Where("record_key = ''").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		var envelope struct {
			EntityType string `json:"entity_type"`
			PluginID   string `json:"plugin_id"`
			Key        string `json:"key"`
		}
		if err := json.Unmarshal([]byte(row.Record), &envelope); err != nil {
			continue
		}
		if envelope.EntityType != "plugin_setting" || envelope.Key == "" {
			continue
		}
		updates := map[string]interface{}{
			"record_key": envelope.Key,
		}
		if row.PluginID == "" {
			if pluginID := strings.ToLower(strings.TrimSpace(envelope.PluginID)); pluginID != "" {
				updates["plugin_id"] = pluginID
			}
		}
		if err := tx.WithContext(ctx).Model(&database.CloudSyncRetry{}).
			Where("id = ?", row.ID).
			Updates(updates).Error; err != nil {
			return err
		}
	}
	return nil
}
