package setting

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"time"
	"wox/common"
	"wox/database"
	"wox/util"

	"gorm.io/gorm"
)

// HomepageMinUseCount is the minimum usage threshold for an item to appear on the homepage.
const HomepageMinUseCount = 3

// HomepageItem represents a persisted restorable result entry shown on the homepage.
type HomepageItem struct {
	Hash            string
	PluginID        string
	IdentityKey     string
	Title           string
	SubTitle        string
	Icon            common.WoxImage
	TailsJSON       string
	ActionsJSON     string
	ContextData     common.ContextData
	IsDynamic       bool
	SnapshotSavedAt time.Time
	LastUsed        int64
	UseCount        int
	Automatic       bool
	Score           int64
}

// HomepageManager manages persisted restorable homepage entries.
type HomepageManager struct {
	db *gorm.DB
}

// NewHomepageManager creates a new homepage manager.
func NewHomepageManager(db *gorm.DB) *HomepageManager {
	return &HomepageManager{db: db}
}

// RecordHomepageItem records natural execution of a restorable item, incrementing its use count.
func (m *HomepageManager) RecordHomepageItem(ctx context.Context, item HomepageItem) error {
	return m.upsertHomepageItem(ctx, item, false)
}

// AddHomepageItem explicitly adds a restorable item to the homepage by ensuring UseCount >= HomepageMinUseCount.
func (m *HomepageManager) AddHomepageItem(ctx context.Context, item HomepageItem) error {
	return m.upsertHomepageItem(ctx, item, true)
}

func (m *HomepageManager) upsertHomepageItem(ctx context.Context, item HomepageItem, ensureVisible bool) error {
	iconData, err := json.Marshal(item.Icon)
	if err != nil {
		return fmt.Errorf("failed to serialize icon: %w", err)
	}

	now := time.Now()
	timestamp := util.GetSystemTimestamp()
	contextDataStr := item.ContextData.Marshal()

	var existingRecord database.HomepageRecord
	err = m.db.Where("hash = ?", item.Hash).First(&existingRecord).Error

	if err == gorm.ErrRecordNotFound {
		initialUseCount := 1
		if ensureVisible {
			initialUseCount = HomepageMinUseCount
		}
		record := database.HomepageRecord{
			Hash:        item.Hash,
			PluginID:    item.PluginID,
			IdentityKey: item.IdentityKey,
			Title:       item.Title,
			SubTitle:    item.SubTitle,
			Icon:        string(iconData),
			TailsJSON:   item.TailsJSON,
			ActionsJSON: item.ActionsJSON,
			ContextData: contextDataStr,
			IsDynamic:   item.IsDynamic,
			LastUsed:    timestamp,
			UseCount:    initialUseCount,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		return m.db.Create(&record).Error
	} else if err != nil {
		return fmt.Errorf("failed to query homepage record: %w", err)
	}

	nextUseCount := existingRecord.UseCount + 1
	if ensureVisible {
		if existingRecord.UseCount >= HomepageMinUseCount {
			nextUseCount = existingRecord.UseCount
		} else {
			nextUseCount = HomepageMinUseCount
		}
	}
	updates := map[string]interface{}{
		"identity_key": item.IdentityKey,
		"title":        item.Title,
		"sub_title":    item.SubTitle,
		"last_used":    timestamp,
		"use_count":    nextUseCount,
		"context_data": contextDataStr,   // Update restore data in case it changed
		"icon":         string(iconData), // Update icon in case it changed
		"tails_json":   item.TailsJSON,
		"actions_json": item.ActionsJSON,
		"is_dynamic":   item.IsDynamic,
		"updated_at":   now,
	}
	// Manual additions also reach the threshold. Later use of those items must
	// not turn them into evidence that automatic recommendations have started.
	if !ensureVisible && nextUseCount == HomepageMinUseCount {
		updates["automatic"] = true
	}
	return m.db.Model(&existingRecord).Updates(updates).Error
}

// GetHomepageItems retrieves homepage items sorted by usage and recency decay.
func (m *HomepageManager) GetHomepageItems(ctx context.Context, limit int) ([]HomepageItem, error) {
	var records []database.HomepageRecord

	// Only return items meeting the visibility threshold to keep the homepage focused.
	err := m.db.Where("use_count >= ?", HomepageMinUseCount).Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("failed to query homepage records: %w", err)
	}

	type scoredRecord struct {
		record database.HomepageRecord
		score  int64
	}

	scoredRecords := make([]scoredRecord, 0, len(records))
	currentTimestamp := util.GetSystemTimestamp()

	for _, record := range records {
		score := m.calculateHomepageScore(record, currentTimestamp)
		scoredRecords = append(scoredRecords, scoredRecord{
			record: record,
			score:  score,
		})
	}

	sort.Slice(scoredRecords, func(i, j int) bool {
		return scoredRecords[i].score > scoredRecords[j].score
	})

	if limit > 0 && len(scoredRecords) > limit {
		scoredRecords = scoredRecords[:limit]
	}

	items := make([]HomepageItem, 0, len(scoredRecords))
	for _, sr := range scoredRecords {
		record := sr.record
		var icon common.WoxImage
		if err := json.Unmarshal([]byte(record.Icon), &icon); err != nil {
			util.GetLogger().Warn(ctx, fmt.Sprintf("failed to deserialize icon for homepage item %s: %s", record.Hash, err.Error()))
			icon = common.WoxImage{}
		}

		items = append(items, HomepageItem{
			Hash:            record.Hash,
			PluginID:        record.PluginID,
			IdentityKey:     record.IdentityKey,
			Title:           record.Title,
			SubTitle:        record.SubTitle,
			Icon:            icon,
			TailsJSON:       record.TailsJSON,
			ActionsJSON:     record.ActionsJSON,
			ContextData:     common.UnmarshalContextData(record.ContextData),
			IsDynamic:       record.IsDynamic,
			SnapshotSavedAt: record.UpdatedAt,
			LastUsed:        record.LastUsed,
			UseCount:        record.UseCount,
			Automatic:       record.Automatic,
			Score:           sr.score,
		})
	}

	return items, nil
}

// GetHomepageVisibleHashes returns the set of hashes currently eligible to appear on the homepage.
func (m *HomepageManager) GetHomepageVisibleHashes(ctx context.Context) (*util.HashMap[string, struct{}], error) {
	var hashes []string
	if err := m.db.WithContext(ctx).Model(&database.HomepageRecord{}).Where("use_count >= ?", HomepageMinUseCount).Pluck("hash", &hashes).Error; err != nil {
		return nil, fmt.Errorf("failed to query visible homepage hashes: %w", err)
	}
	visible := util.NewHashMap[string, struct{}]()
	for _, hash := range hashes {
		if hash != "" {
			visible.Store(hash, struct{}{})
		}
	}
	return visible, nil
}

// UpdateHomepageSnapshot refreshes the cached presentation and restore metadata without altering usage stats.
func (m *HomepageManager) UpdateHomepageSnapshot(ctx context.Context, item HomepageItem) error {
	if item.Hash == "" {
		return nil
	}
	iconData, err := json.Marshal(item.Icon)
	if err != nil {
		return fmt.Errorf("failed to serialize icon: %w", err)
	}
	updates := map[string]interface{}{
		"title":        item.Title,
		"sub_title":    item.SubTitle,
		"icon":         string(iconData),
		"tails_json":   item.TailsJSON,
		"actions_json": item.ActionsJSON,
		"is_dynamic":   item.IsDynamic,
		"updated_at":   time.Now(),
	}
	if item.IdentityKey != "" {
		updates["identity_key"] = item.IdentityKey
	}
	if item.ContextData != nil {
		updates["context_data"] = item.ContextData.Marshal()
	}
	return m.db.WithContext(ctx).Model(&database.HomepageRecord{}).Where("hash = ?", item.Hash).Updates(updates).Error
}

// RemoveHomepageItem removes a homepage item by hash.
func (m *HomepageManager) RemoveHomepageItem(ctx context.Context, hash string) error {
	result := m.db.Where("hash = ?", hash).Delete(&database.HomepageRecord{})
	if result.Error != nil {
		return fmt.Errorf("failed to remove homepage item: %w", result.Error)
	}

	util.GetLogger().Debug(ctx, fmt.Sprintf("removed homepage item: %s", hash))
	return nil
}

// CleanupOldHomepageItems removes older homepage records beyond keepCount to bound database size.
func (m *HomepageManager) CleanupOldHomepageItems(ctx context.Context, keepCount int) error {
	subQuery := m.db.Model(&database.HomepageRecord{}).
		Select("hash").
		Order("last_used DESC, use_count DESC").
		Limit(keepCount)

	result := m.db.Where("hash NOT IN (?)", subQuery).Delete(&database.HomepageRecord{})
	if result.Error != nil {
		return fmt.Errorf("failed to cleanup old homepage items: %w", result.Error)
	}

	if result.RowsAffected > 0 {
		util.GetLogger().Info(ctx, fmt.Sprintf("cleaned up %d old homepage items", result.RowsAffected))
	}

	return nil
}

// GetHomepageCount returns the total number of stored homepage records.
func (m *HomepageManager) GetHomepageCount(ctx context.Context) (int64, error) {
	var count int64
	err := m.db.Model(&database.HomepageRecord{}).Count(&count).Error
	return count, err
}

// calculateHomepageScore computes ranking score from use count, recent 7-day fibonacci decay, and frequency.
func (m *HomepageManager) calculateHomepageScore(record database.HomepageRecord, currentTimestamp int64) int64 {
	var score int64 = 0

	useCountScore := int64(math.Log(float64(record.UseCount)) * 15)
	score += useCountScore

	hours := (currentTimestamp - record.LastUsed) / 1000 / 60 / 60
	if hours < 24*7 {
		fibonacciIndex := int(math.Ceil(float64(hours) / 24))
		if fibonacciIndex > 7 {
			fibonacciIndex = 7
		}
		if fibonacciIndex < 1 {
			fibonacciIndex = 1
		}
		fibonacci := []int64{5, 8, 13, 21, 34, 55, 89}
		score += fibonacci[7-fibonacciIndex]
	} else if hours < 24*30 {
		score += 3
	}

	daysSinceCreation := (currentTimestamp - record.CreatedAt.Unix()*1000) / 1000 / 60 / 60 / 24
	if daysSinceCreation > 0 {
		frequencyScore := int64(float64(record.UseCount) / float64(daysSinceCreation) * 10)
		if frequencyScore > 50 {
			frequencyScore = 50
		}
		score += frequencyScore
	}

	return score
}
