package cloudsync

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"wox/database"
	"wox/util"

	"gorm.io/gorm/clause"
)

// ErrPluginNotReady defers settings until local plugin permissions can be checked.
var ErrPluginNotReady = errors.New("plugin metadata unavailable")

const maxCloudSyncRetryAttempts = 10

// saveRetries persists only encrypted input before advancing the cursor. A repeated page is idempotent.
func saveRetries(ctx context.Context, records []CloudSyncRecord) error {
	if len(records) == 0 {
		return nil
	}
	rows := make([]database.CloudSyncRetry, 0, len(records))
	for _, record := range records {
		raw, err := json.Marshal(record)
		if err != nil {
			return err
		}
		rows = append(rows, database.CloudSyncRetry{Digest: fmt.Sprintf("%x", sha256.Sum256(raw)), Record: string(raw)})
	}
	return database.GetDB().WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(rows, 100).Error
}

// retryPending runs after the pull so newly installed plugins are available. Always recheck LWW and authentication.
func (m *CloudSyncManager) retryPending(ctx context.Context) error {
	db := database.GetDB().WithContext(ctx)
	var rows []database.CloudSyncRetry
	now := util.GetSystemTimestamp()
	var after uint
	for {
		if err := db.Where("id > ? AND retry_after <= ?", after, now).Order("id").Limit(50).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, row := range rows {
			after = row.ID
			var record CloudSyncRecord
			if err := json.Unmarshal([]byte(row.Record), &record); err != nil {
				return err
			}
			result := m.applyRecordsWithDetails(ctx, []CloudSyncRecord{record}, nil, false)
			if result.haltErr != nil {
				return result.haltErr
			}
			if result.err != nil {
				nextAttempts := row.Attempts + 1
				if nextAttempts >= maxCloudSyncRetryAttempts {
					util.GetLogger().Warn(ctx, fmt.Sprintf("retiring cloud sync retry after %d failed attempts (entity=%s, key=%s): %v", nextAttempts, record.EntityType, record.Key, result.err))
					if err := db.Delete(&row).Error; err != nil {
						return err
					}
					continue
				}
				// A persistent item failure must not back off unrelated outgoing changes.
				delay := time.Minute << min(row.Attempts, 6)
				if err := db.Model(&row).Updates(map[string]any{"retry_after": now + delay.Milliseconds(), "attempts": nextAttempts}).Error; err != nil {
					return err
				}
				continue
			}
			if err := db.Delete(&row).Error; err != nil {
				return err
			}
		}
	}
}
