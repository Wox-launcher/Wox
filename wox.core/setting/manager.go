package setting

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"wox/common"
	"wox/database"
	"wox/util"
	"wox/util/autostart"

	"github.com/samber/lo"
)

var managerInstance atomic.Pointer[Manager]
var managerOnce sync.Once
var logger *util.Log

type Manager struct {
	woxSetting        *WoxSetting
	homepageManager   *HomepageManager
	preserveAutostart atomic.Bool
	// autoBackupOnce keeps the daily backup loop from being scheduled twice.
	autoBackupOnce sync.Once
	// Serialize history edits with timer and action writes between Get and Set.
	queryHistoryMu sync.Mutex
	// backupMu guards the single in-flight backup and its watchers.
	backupMu       sync.Mutex
	backupRunning  bool
	backupWatchSeq int
	backupWatchers []backupWatch
}

const queryCompletionFeedbackLimit = 1000

func GetSettingManager() *Manager {
	managerOnce.Do(func() {
		logger = util.GetLogger()
		db := database.GetDB()
		if db == nil {
			logger.Error(context.Background(), "Database not initialized, cannot create Setting Manager")
			panic("database not initialized")
		}

		store := NewWoxSettingStore(db)
		manager := &Manager{}
		manager.woxSetting = NewWoxSetting(store)
		manager.homepageManager = NewHomepageManager(db)
		managerInstance.Store(manager)
	})
	return managerInstance.Load()
}

// CurrentWoxSetting returns live settings when the manager is already initialized.
// Callers that can run before the database exists, including tests, receive nil.
func CurrentWoxSetting() *WoxSetting {
	manager := managerInstance.Load()
	if manager == nil {
		return nil
	}
	return manager.woxSetting
}

// PeekUiDensity reads the live interface size without initializing settings.
// Overlays can appear in tests and before the database exists; those callers keep normal density.
func PeekUiDensity() UiDensity {
	manager := managerInstance.Load()
	if manager == nil || manager.woxSetting == nil || manager.woxSetting.UiDensity == nil {
		return UiDensityNormal
	}
	return NormalizeUiDensity(string(manager.woxSetting.UiDensity.Get()))
}

// CurrentUiDensityScale is the multiplier currently applied to launcher, chat, and overlay text.
func CurrentUiDensityScale() float32 {
	return UiDensityScale(PeekUiDensity())
}

// Init repairs only a recognized stale target. Missing and disabled items
// are system choices, even when the previous preference was enabled.
func (m *Manager) Init(ctx context.Context) error {
	if !util.IsProd() || util.IsTestMode() || testing.Testing() {
		return nil
	}
	if !m.preserveAutostart.Load() {
		if err := autostart.RepairStale(); err != nil {
			logger.Warn(ctx, fmt.Sprintf("failed to repair autostart: %v", err))
		}
	}
	m.AutostartStatus(ctx)
	return nil
}

func (m *Manager) GetWoxSetting(ctx context.Context) *WoxSetting {
	return m.woxSetting
}

func (m *Manager) GetLatestQueryHistory(ctx context.Context, limit int) []QueryHistory {
	histories := m.woxSetting.QueryHistories.Get()

	// Sort by timestamp descending and limit results
	var result []QueryHistory
	count := 0
	for i := len(histories) - 1; i >= 0 && count < limit; i-- {
		result = append(result, histories[i])
		count++
	}

	return result
}

func (m *Manager) LoadPluginSetting(ctx context.Context, pluginId string, defaultSettings map[string]string) (*PluginSetting, error) {
	pluginSettingStore := NewPluginSettingStore(database.GetDB(), pluginId)
	pluginSetting := NewPluginSetting(pluginSettingStore, defaultSettings)
	return pluginSetting, nil
}

func (m *Manager) AddActionedResult(ctx context.Context, pluginId string, resultTitle string, resultSubTitle string, query string) {
	resultHash := NewResultHash(pluginId, resultTitle, resultSubTitle)
	m.AddActionedResultByHash(ctx, resultHash, query)
}

const (
	maxActionedResultHashes   = 500
	maxActionedResultsPerHash = 50
)

// AddActionedResultByHash stores an actioned result for callers that own a stable result identity.
func (m *Manager) AddActionedResultByHash(ctx context.Context, resultHash ResultHash, query string) {
	actionedResult := ActionedResult{
		Timestamp: util.GetSystemTimestamp(),
		Query:     query,
	}

	actionedResults := m.woxSetting.ActionedResults.Get()
	if v, ok := actionedResults.Load(resultHash); ok {
		v = append(v, actionedResult)
		if len(v) > maxActionedResultsPerHash {
			v = v[len(v)-maxActionedResultsPerHash:]
		}
		actionedResults.Store(resultHash, v)
	} else {
		actionedResults.Store(resultHash, []ActionedResult{actionedResult})
	}
	pruneActionedResults(actionedResults)
	m.woxSetting.ActionedResults.Set(actionedResults)
}

// pruneActionedResults caps total tracked result hashes and trims oversized legacy slices so
// ActionedResults stays well below cloud sync record size limits.
func pruneActionedResults(actionedResults *util.HashMap[ResultHash, []ActionedResult]) {
	if actionedResults == nil || actionedResults.Len() <= maxActionedResultHashes {
		return
	}

	type actionedEntry struct {
		hash      ResultHash
		latestTs  int64
		needsTrim bool
	}

	entries := make([]actionedEntry, 0, actionedResults.Len())
	actionedResults.Range(func(hash ResultHash, items []ActionedResult) bool {
		var latestTs int64
		for _, item := range items {
			if item.Timestamp > latestTs {
				latestTs = item.Timestamp
			}
		}
		entries = append(entries, actionedEntry{
			hash:      hash,
			latestTs:  latestTs,
			needsTrim: len(items) > maxActionedResultsPerHash,
		})
		return true
	})

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].latestTs == entries[j].latestTs {
			return entries[i].hash < entries[j].hash
		}
		return entries[i].latestTs < entries[j].latestTs
	})

	excess := len(entries) - maxActionedResultHashes
	for i := 0; i < excess; i++ {
		actionedResults.Delete(entries[i].hash)
	}
	for i := excess; i < len(entries); i++ {
		if !entries[i].needsTrim {
			continue
		}
		actionedResults.Compute(entries[i].hash, func(items []ActionedResult, exists bool) ([]ActionedResult, bool) {
			if !exists {
				return nil, false
			}
			if len(items) > maxActionedResultsPerHash {
				items = items[len(items)-maxActionedResultsPerHash:]
			}
			return items, true
		})
	}
}

// HasActionedResults reports whether usage history exists for a result identity.
func (m *Manager) HasActionedResults(resultHash ResultHash) bool {
	actionedResults, ok := m.woxSetting.ActionedResults.Get().Load(resultHash)
	return ok && len(actionedResults) > 0
}

// ClearActionedResults removes usage history for a result identity.
func (m *Manager) ClearActionedResults(ctx context.Context, resultHash ResultHash) bool {
	actionedResults := m.woxSetting.ActionedResults.Get()
	if _, ok := actionedResults.Load(resultHash); !ok {
		return false
	}
	actionedResults.Delete(resultHash)
	m.woxSetting.ActionedResults.Set(actionedResults)
	util.GetLogger().Info(ctx, "cleared actioned result")
	return true
}

// PinResult pins one score identity for a query text. The same result can stay pinned under other queries.
func (m *Manager) PinResult(ctx context.Context, resultHash ResultHash, query string) {
	query = normalizePinedQuery(query)
	results := m.woxSetting.PinedResults.Get()
	current, _ := results.Load(resultHash)
	if current.hasQuery(query) {
		return
	}
	util.GetLogger().Info(ctx, "pin result")
	results.Store(resultHash, current.withQuery(query))
	m.woxSetting.PinedResults.Set(results)
}

// IsPinedResult reports whether this score identity is pinned for the given query text.
func (m *Manager) IsPinedResult(ctx context.Context, resultHash ResultHash, query string) bool {
	current, ok := m.woxSetting.PinedResults.Get().Load(resultHash)
	return ok && current.hasQuery(query)
}

// UnpinResult removes the pin for one query and keeps pins for other queries.
func (m *Manager) UnpinResult(ctx context.Context, resultHash ResultHash, query string) {
	query = normalizePinedQuery(query)
	results := m.woxSetting.PinedResults.Get()
	current, ok := results.Load(resultHash)
	if !ok || !current.hasQuery(query) {
		return
	}
	util.GetLogger().Info(ctx, "unpin result")
	updated, keep := current.withoutQuery(query)
	if keep {
		results.Store(resultHash, updated)
	} else {
		results.Delete(resultHash)
	}
	m.woxSetting.PinedResults.Set(results)
}

func (m *Manager) AddQueryHistory(ctx context.Context, query common.PlainQuery) {
	m.queryHistoryMu.Lock()
	defer m.queryHistoryMu.Unlock()

	query.QueryHint = query.QueryHint.Clone()
	histories := m.woxSetting.QueryHistories.Get()
	newHistory := QueryHistory{
		Query:     query,
		Timestamp: util.GetSystemTimestamp(),
	}

	// Remove duplicate if exists (same type/text/selection/scope identity)
	histories = lo.Filter(histories, func(item QueryHistory, index int) bool {
		if item.Query.IsEmpty() {
			return false
		}
		return !plainQueryHistoryEqual(item.Query, query)
	})

	// Add new history at the end
	histories = append(histories, newHistory)

	// Keep only the most recent 1000 entries
	if len(histories) > 1000 {
		histories = histories[len(histories)-1000:]
	}

	if err := m.woxSetting.QueryHistories.Set(histories); err != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("failed to persist query history: %s", err.Error()))
	}
}

// DeleteQueryHistory ignores a stale row if the same query has since been recorded again.
func (m *Manager) DeleteQueryHistory(target QueryHistory) error {
	m.queryHistoryMu.Lock()
	defer m.queryHistoryMu.Unlock()

	histories := m.woxSetting.QueryHistories.Get()
	for index, entry := range histories {
		if entry.Timestamp == target.Timestamp && plainQueryHistoryEqual(entry.Query, target.Query) {
			// Other readers may still be iterating the current settings snapshot.
			return m.woxSetting.QueryHistories.Set(slices.Delete(slices.Clone(histories), index, index+1))
		}
	}
	return nil
}

// ClearQueryHistory clears the full store, independent of any active search filter.
func (m *Manager) ClearQueryHistory() error {
	m.queryHistoryMu.Lock()
	defer m.queryHistoryMu.Unlock()
	return m.woxSetting.QueryHistories.Set([]QueryHistory{})
}

func plainQueryHistoryEqual(left, right common.PlainQuery) bool {
	if !reflect.DeepEqual(left.QueryHint, right.QueryHint) {
		return false
	}
	if left.QueryType != right.QueryType || left.QueryText != right.QueryText {
		return false
	}
	if left.QuerySelection.String() != right.QuerySelection.String() {
		return false
	}
	return left.QueryScope.Identity() == right.QueryScope.Identity()
}

// GetQueryCompletionFeedbacks returns accepted inline completion feedback for ranking.
func (m *Manager) GetQueryCompletionFeedbacks(ctx context.Context) []QueryCompletionFeedback {
	feedbacks := m.woxSetting.QueryCompletionFeedbacks.Get()
	return append([]QueryCompletionFeedback(nil), feedbacks...)
}

// RecordQueryCompletionFeedback upserts one accepted inline completion hint.
func (m *Manager) RecordQueryCompletionFeedback(ctx context.Context, inputPrefix string, completionText string, source string) bool {
	if inputPrefix == "" || completionText == "" || completionText == inputPrefix || !strings.HasPrefix(completionText, inputPrefix) {
		return false
	}

	feedbacks := m.woxSetting.QueryCompletionFeedbacks.Get()
	now := util.GetSystemTimestamp()
	updated := false
	var acceptedFeedback QueryCompletionFeedback
	nextFeedbacks := make([]QueryCompletionFeedback, 0, len(feedbacks)+1)
	for _, feedback := range feedbacks {
		if feedback.CompletionText != completionText {
			nextFeedbacks = append(nextFeedbacks, feedback)
			continue
		}

		feedback.LastInputPrefix = inputPrefix
		feedback.Source = source
		feedback.AcceptCount++
		feedback.LastAcceptedTimestamp = now
		acceptedFeedback = feedback
		updated = true
	}

	if !updated {
		acceptedFeedback = QueryCompletionFeedback{
			CompletionText:        completionText,
			LastInputPrefix:       inputPrefix,
			Source:                source,
			AcceptCount:           1,
			LastAcceptedTimestamp: now,
		}
	}

	feedbacks = append(nextFeedbacks, acceptedFeedback)
	if len(feedbacks) > queryCompletionFeedbackLimit {
		feedbacks = feedbacks[len(feedbacks)-queryCompletionFeedbackLimit:]
	}

	m.woxSetting.QueryCompletionFeedbacks.Set(feedbacks)
	return true
}

// Homepage related methods

func (m *Manager) activeHomepageManager() *HomepageManager {
	if db := database.GetDB(); db != nil {
		if m.homepageManager == nil || m.homepageManager.db != db {
			return NewHomepageManager(db)
		}
	}
	return m.homepageManager
}

func (m *Manager) RecordHomepageItem(ctx context.Context, item HomepageItem) error {
	homepage := m.activeHomepageManager()
	if homepage == nil {
		return nil
	}
	return homepage.RecordHomepageItem(ctx, item)
}

func (m *Manager) AddHomepageItem(ctx context.Context, item HomepageItem) error {
	homepage := m.activeHomepageManager()
	if homepage == nil {
		return nil
	}
	return homepage.AddHomepageItem(ctx, item)
}

func (m *Manager) GetHomepageItems(ctx context.Context, limit int) ([]HomepageItem, error) {
	homepage := m.activeHomepageManager()
	if homepage == nil {
		return nil, nil
	}
	return homepage.GetHomepageItems(ctx, limit)
}

func (m *Manager) GetHomepageVisibleHashes(ctx context.Context) (*util.HashMap[string, struct{}], error) {
	homepage := m.activeHomepageManager()
	if homepage == nil {
		return nil, nil
	}
	return homepage.GetHomepageVisibleHashes(ctx)
}

func (m *Manager) RemoveHomepageItem(ctx context.Context, hash string) error {
	homepage := m.activeHomepageManager()
	if homepage == nil {
		return nil
	}
	return homepage.RemoveHomepageItem(ctx, hash)
}

// UpdateHomepageSnapshot refreshes stored homepage display fields without affecting usage counts.
func (m *Manager) UpdateHomepageSnapshot(ctx context.Context, item HomepageItem) error {
	homepage := m.activeHomepageManager()
	if homepage == nil {
		return nil
	}
	return homepage.UpdateHomepageSnapshot(ctx, item)
}

func (m *Manager) CleanupOldHomepageItems(ctx context.Context, keepCount int) error {
	homepage := m.activeHomepageManager()
	if homepage == nil {
		return nil
	}
	return homepage.CleanupOldHomepageItems(ctx, keepCount)
}

// StartHomepageCleanup starts a background goroutine to periodically clean up old homepage records.
func (m *Manager) StartHomepageCleanup(ctx context.Context) {
	util.Go(ctx, "Homepage cleanup", func() {
		ticker := time.NewTicker(24 * time.Hour) // Clean up once per day
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				// Keep only the most recent 100 homepage records
				if err := m.CleanupOldHomepageItems(ctx, 100); err != nil {
					util.GetLogger().Error(ctx, fmt.Sprintf("failed to cleanup old homepage items: %s", err.Error()))
				}
			case <-ctx.Done():
				return
			}
		}
	})
}
