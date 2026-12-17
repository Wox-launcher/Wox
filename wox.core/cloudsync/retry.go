package cloudsync

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"wox/database"
	"wox/util"

	"gorm.io/gorm/clause"
)

// ErrPluginNotReady defers settings until local plugin permissions can be checked.
var ErrPluginNotReady = errors.New("plugin metadata unavailable")

// CloudSyncRetryReason classifies why a pulled record is waiting in cloud_sync_retries.
type CloudSyncRetryReason string

const (
	CloudSyncRetryReasonTransient      CloudSyncRetryReason = ""
	CloudSyncRetryReasonPluginNotReady CloudSyncRetryReason = "plugin_not_ready"
)

type cloudSyncRetryItem struct {
	Record CloudSyncRecord
	Reason CloudSyncRetryReason
}

const maxCloudSyncRetryAttempts = 10

func retryPluginID(record CloudSyncRecord) string {
	if record.EntityType != EntityPluginSetting {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(record.PluginID))
}

func retryRecordKey(record CloudSyncRecord) string {
	if record.EntityType != EntityPluginSetting {
		return ""
	}
	return record.Key
}

// saveRetries persists only encrypted input before advancing the cursor. A repeated page is idempotent.
func saveRetries(ctx context.Context, items []cloudSyncRetryItem) error {
	if len(items) == 0 {
		return nil
	}
	deduped := deduplicatePluginNotReadyItems(items)
	db := database.GetDB().WithContext(ctx)
	rows := make([]database.CloudSyncRetry, 0, len(deduped))
	for _, item := range deduped {
		record := item.Record
		pluginID := retryPluginID(record)
		if item.Reason == CloudSyncRetryReasonPluginNotReady && pluginID != "" {
			skipInsert, err := pruneOlderPluginRetries(ctx, pluginID, record.Key, record.ClientTs)
			if err != nil {
				return err
			}
			if skipInsert {
				continue
			}
		}
		raw, err := json.Marshal(record)
		if err != nil {
			return err
		}
		rows = append(rows, database.CloudSyncRetry{
			PluginID:  pluginID,
			RecordKey: retryRecordKey(record),
			Reason:    string(item.Reason),
			Digest:    fmt.Sprintf("%x", sha256.Sum256(raw)),
			Record:    string(raw),
		})
	}
	if len(rows) == 0 {
		return nil
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(rows, 100).Error
}

// deduplicatePluginNotReadyItems collapses multiple deferred writes for the same (plugin_id, key)
// within one batch so only the newest client_ts is persisted.
func deduplicatePluginNotReadyItems(items []cloudSyncRetryItem) []cloudSyncRetryItem {
	newestIdx := make(map[string]int, len(items))
	keep := make([]bool, len(items))
	for i, item := range items {
		pluginID := retryPluginID(item.Record)
		if item.Reason != CloudSyncRetryReasonPluginNotReady || pluginID == "" {
			keep[i] = true
			continue
		}
		idKey := pluginID + "\x00" + item.Record.Key
		if prevIdx, exists := newestIdx[idKey]; exists {
			if item.Record.ClientTs >= items[prevIdx].Record.ClientTs {
				keep[prevIdx] = false
				newestIdx[idKey] = i
				keep[i] = true
			}
			continue
		}
		newestIdx[idKey] = i
		keep[i] = true
	}
	result := make([]cloudSyncRetryItem, 0, len(items))
	for i, item := range items {
		if keep[i] {
			result = append(result, item)
		}
	}
	return result
}

// pruneOlderPluginRetries keeps at most the newest deferred record per (plugin_id, key)
// so parked settings for uninstalled plugins do not accumulate unbounded history.
func pruneOlderPluginRetries(ctx context.Context, pluginID string, key string, clientTs int64) (skipNewer bool, err error) {
	db := database.GetDB().WithContext(ctx)
	var existing []database.CloudSyncRetry
	if err := db.Where("plugin_id = ? AND record_key = ?", pluginID, key).Find(&existing).Error; err != nil {
		return false, err
	}
	var staleIDs []uint
	for _, row := range existing {
		var rec CloudSyncRecord
		if err := json.Unmarshal([]byte(row.Record), &rec); err != nil {
			continue
		}
		if rec.ClientTs > clientTs && clientTs > 0 {
			return true, nil
		}
		staleIDs = append(staleIDs, row.ID)
	}
	if len(staleIDs) > 0 {
		if err := db.Delete(&database.CloudSyncRetry{}, staleIDs).Error; err != nil {
			return false, err
		}
	}
	return false, nil
}

// clearRetriesForAppliedRecord removes obsolete parked retries when a newer record
// (such as an OpDelete or newer OpUpsert) succeeds directly during Pull/Restore.
func clearRetriesForAppliedRecord(ctx context.Context, record CloudSyncRecord) {
	pluginID := retryPluginID(record)
	if pluginID == "" {
		return
	}
	db := database.GetDB()
	if db == nil {
		return
	}
	var existing []database.CloudSyncRetry
	if err := db.WithContext(ctx).Where("plugin_id = ? AND record_key = ?", pluginID, record.Key).Find(&existing).Error; err != nil {
		return
	}
	var deleteIDs []uint
	for _, row := range existing {
		var rec CloudSyncRecord
		if err := json.Unmarshal([]byte(row.Record), &rec); err != nil {
			continue
		}
		if record.ClientTs <= 0 || rec.ClientTs <= record.ClientTs {
			deleteIDs = append(deleteIDs, row.ID)
		}
	}
	if len(deleteIDs) > 0 {
		_ = db.WithContext(ctx).Delete(&database.CloudSyncRetry{}, deleteIDs).Error
	}
}

// rearmPluginRetries marks parked retries for pluginID eligible for the next regular retryPending pass
// so an aborted page or lock timeout after install cannot leave settings permanently parked.
func rearmPluginRetries(ctx context.Context, pluginID string) error {
	target := strings.ToLower(strings.TrimSpace(pluginID))
	if target == "" {
		return nil
	}
	db := database.GetDB()
	if db == nil {
		return nil
	}
	// Use a short detached timeout so cancellation of the outer sync/install context cannot strand parked rows.
	rearmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	return db.WithContext(rearmCtx).Model(&database.CloudSyncRetry{}).
		Where("plugin_id = ? AND reason = ? AND attempts > 0", target, string(CloudSyncRetryReasonPluginNotReady)).
		Updates(map[string]interface{}{
			"attempts":    0,
			"retry_after": 0,
		}).Error
}

// retryPending runs after the pull so newly installed plugins are available. Always recheck LWW and authentication.
// Records parked with Reason == plugin_not_ready (attempts >= 1) are skipped until the plugin is installed locally.
func (m *CloudSyncManager) retryPending(ctx context.Context) error {
	db := database.GetDB().WithContext(ctx)
	var rows []database.CloudSyncRetry
	now := util.GetSystemTimestamp()
	var after uint
	for {
		if err := db.Where(
			"id > ? AND ((reason != ? AND retry_after <= ?) OR (reason = ? AND attempts = 0))",
			after, string(CloudSyncRetryReasonPluginNotReady), now, string(CloudSyncRetryReasonPluginNotReady),
		).Order("id").Limit(50).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, row := range rows {
			after = row.ID
			if err := m.processRetryRow(ctx, row, now); err != nil {
				return err
			}
		}
	}
}

// retryPendingForPlugin immediately replays all parked/deferred retries for pluginID,
// ignoring backoff timers so manual or local plugin installs apply settings right away.
func (m *CloudSyncManager) retryPendingForPlugin(ctx context.Context, pluginID string) (int, error) {
	target := strings.ToLower(strings.TrimSpace(pluginID))
	if target == "" {
		return 0, nil
	}
	db := database.GetDB()
	if db == nil {
		return 0, fmt.Errorf("database not initialized")
	}

	var rows []database.CloudSyncRetry
	if err := db.WithContext(ctx).Where("plugin_id = ?", target).Order("id").Find(&rows).Error; err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}

	now := util.GetSystemTimestamp()
	applied := 0
	for _, row := range rows {
		var record CloudSyncRecord
		if err := json.Unmarshal([]byte(row.Record), &record); err != nil {
			return applied, err
		}
		result := m.applyRecordsWithDetails(ctx, []CloudSyncRecord{record}, nil, false)
		if result.haltErr != nil {
			return applied, result.haltErr
		}
		if result.err != nil {
			if err := m.handleRetryRowFailure(ctx, row, record, result.err, now); err != nil {
				return applied, err
			}
			continue
		}
		if err := db.WithContext(ctx).Delete(&row).Error; err != nil {
			return applied, err
		}
		if result.Succeeded > 0 {
			applied++
		}
	}
	return applied, nil
}

func (m *CloudSyncManager) processRetryRow(ctx context.Context, row database.CloudSyncRetry, now int64) error {
	db := database.GetDB().WithContext(ctx)
	var record CloudSyncRecord
	if err := json.Unmarshal([]byte(row.Record), &record); err != nil {
		return err
	}
	result := m.applyRecordsWithDetails(ctx, []CloudSyncRecord{record}, nil, false)
	if result.haltErr != nil {
		return result.haltErr
	}
	if result.err != nil {
		return m.handleRetryRowFailure(ctx, row, record, result.err, now)
	}
	return db.Delete(&row).Error
}

func (m *CloudSyncManager) handleRetryRowFailure(ctx context.Context, row database.CloudSyncRetry, record CloudSyncRecord, applyErr error, now int64) error {
	db := database.GetDB().WithContext(ctx)
	if errors.Is(applyErr, ErrPluginNotReady) {
		// Park uninstalled-plugin settings indefinitely instead of retiring them after max attempts.
		attempts := row.Attempts
		if attempts == 0 {
			attempts = 1
		}
		updates := map[string]any{
			"reason":      string(CloudSyncRetryReasonPluginNotReady),
			"attempts":    attempts,
			"retry_after": 0,
		}
		if row.PluginID == "" {
			if pid := retryPluginID(record); pid != "" {
				updates["plugin_id"] = pid
			}
		}
		return db.Model(&row).Updates(updates).Error
	}

	nextAttempts := row.Attempts + 1
	if nextAttempts >= maxCloudSyncRetryAttempts {
		util.GetLogger().Warn(ctx, fmt.Sprintf("retiring cloud sync retry after %d failed attempts (entity=%s, key=%s): %v", nextAttempts, record.EntityType, record.Key, applyErr))
		return db.Delete(&row).Error
	}
	// A persistent item failure must not back off unrelated outgoing changes.
	delay := time.Minute << min(row.Attempts, 6)
	return db.Model(&row).Updates(map[string]any{
		"reason":      string(CloudSyncRetryReasonTransient),
		"retry_after": now + delay.Milliseconds(),
		"attempts":    nextAttempts,
	}).Error
}
