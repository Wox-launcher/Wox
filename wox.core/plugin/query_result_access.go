package plugin

import (
	"context"
	"fmt"
	"slices"

	"wox/common"
	"wox/setting"
	"wox/util"
)

// ClearSessionState drops query-owned caches after an independent UI session is destroyed.
func (m *Manager) ClearSessionState(ctx context.Context, sessionId string) {
	if sessionId == "" {
		return
	}
	// Closing a launcher also leaves its plugin query. Hosts use the existing
	// leave callbacks to release command processes owned by this window.
	m.presentation.latestSessionQueries.Delete(sessionId)
	m.HandleQueryLifecycle(ctx, Query{SessionId: sessionId}, nil)
	m.resultStore.clearSession(sessionId)
	m.presentation.sessionPluginQueries.Delete(sessionId)
	logger.Info(ctx, fmt.Sprintf("cleared plugin session state: %s", sessionId))
}

// HasAnyVisibleSession reports whether any primary or secondary UI session is visible.
func (m *Manager) HasAnyVisibleSession() bool {
	ui := m.GetUI()
	return ui != nil && ui.HasAnyVisibleSession()
}

// OnAllSessionsHidden registers a callback invoked when a session hides and no visible sessions remain.
func (m *Manager) OnAllSessionsHidden(callback func(ctx context.Context)) {
	if callback == nil {
		return
	}
	m.hiddenListenersMu.Lock()
	m.hiddenListeners = append(m.hiddenListeners, callback)
	m.hiddenListenersMu.Unlock()
}

// TrimHiddenSessionQueryCache retains the newest query without ending the plugin session.
func (m *Manager) TrimHiddenSessionQueryCache(ctx context.Context, sessionId string) {
	var latest string
	if m.presentation.latestSessionQueries != nil {
		latest, _ = m.presentation.latestSessionQueries.Load(sessionId)
	}
	keepQueryId, dropped := m.resultStore.trimHidden(sessionId, latest)
	if dropped > 0 {
		util.GetLogger().Info(ctx, fmt.Sprintf("trimmed hidden session query cache: session=%s kept=%s dropped=%d", sessionId, keepQueryId, dropped))
	}
	if m.HasAnyVisibleSession() {
		return
	}
	m.hiddenListenersMu.Lock()
	listeners := append([]func(ctx context.Context){}, m.hiddenListeners...)
	m.hiddenListenersMu.Unlock()
	for _, listener := range listeners {
		listener(ctx)
	}
}

func (m *Manager) GetSessionIdByQueryId(queryId string) string {
	return m.resultStore.sessionIDForQuery(queryId)
}

func (m *Manager) LoadLazyResultIcon(ctx context.Context, token string) (common.WoxImage, error) {
	return m.resultStore.loadLazyIcon(ctx, token)
}

func (m *Manager) RecordQueryResultQueryElapsed(sessionId string, queryId string, results []QueryResultUI, elapsedMs int64, batchQueueElapsedMs float64) {
	m.resultStore.recordQueryElapsed(sessionId, queryId, results, elapsedMs, batchQueueElapsedMs)
}

func (m *Manager) RecordQueryResultPluginQueryElapsed(sessionId string, queryId string, resultId string, elapsedMs int64) {
	m.resultStore.recordPluginQueryElapsed(sessionId, queryId, resultId, elapsedMs)
}

func (m *Manager) RecordQueryResultFlushBatch(sessionId string, queryId string, results []QueryResultUI, batch int) {
	m.resultStore.recordFlushBatch(sessionId, queryId, results, batch)
}

func (m *Manager) GetQueryResultDebugInfo(sessionId string, queryId string, resultId string) (batch int, queryElapsed int64, batchQueueElapsed float64, batchQueueElapsedSet bool, pluginQueryElapsed int64, pluginQueryElapsedSet bool, ok bool) {
	return m.resultStore.debugInfo(sessionId, queryId, resultId)
}

// PluginIDForCachedResult returns the plugin that produced a currently cached result.
func (m *Manager) PluginIDForCachedResult(sessionId string, queryId string, resultId string) string {
	resultCache, found := m.resultStore.findInSession(sessionId, queryId, resultId)
	if !found || resultCache == nil || resultCache.PluginInstance == nil {
		return ""
	}
	return resultCache.PluginInstance.Metadata.Id
}

func (m *Manager) GetResultSessionId(resultId string) string {
	resultCache, found := m.resultStore.findByID(resultId)
	if !found {
		return ""
	}
	return resultCache.Query.SessionId
}

func (m *Manager) GetQueryInfoByResultId(resultId string) (string, string) {
	resultCache, found := m.resultStore.findByID(resultId)
	if !found {
		return "", ""
	}
	return resultCache.Query.SessionId, resultCache.Query.Id
}

// ProcessPinReason explains why an external plugin process is held open past its idle timeout.
type ProcessPinReason string

const (
	ProcessPinVisibleQuery  ProcessPinReason = "visible_query"
	ProcessPinRetainedQuery ProcessPinReason = "retained_query"
	ProcessPinPlayingAudio  ProcessPinReason = "playing_audio"
	ProcessPinOpenWindow    ProcessPinReason = "open_window"
	ProcessPinDownloading   ProcessPinReason = "downloading"
	ProcessPinAIChat        ProcessPinReason = "ai_chat"
	ProcessPinRunningAlarm  ProcessPinReason = "running_alarm"
	ProcessPinRunningAction ProcessPinReason = "running_action"
	ProcessPinActiveTask    ProcessPinReason = "active_task"
)

// pinnedProcessOwners keeps live callbacks for visible sessions and the latest retained continue query.
func (m *Manager) pinnedProcessOwners(ctx context.Context, mode setting.LaunchMode) map[string]bool {
	owners := map[string]bool{}
	for id := range m.pinnedProcessReasons(ctx, mode) {
		owners[id] = true
	}
	return owners
}

// PinnedProcessReasons reports why query sessions currently pin each plugin, for the process manager page.
func (m *Manager) PinnedProcessReasons(ctx context.Context) map[string][]ProcessPinReason {
	if m.GetUI() == nil {
		return nil
	}
	return m.pinnedProcessReasons(ctx, setting.GetSettingManager().GetWoxSetting(ctx).LaunchMode.Get())
}

// pinnedProcessReasons applies the pin rules and records whether a plugin is pinned by a visible
// window or only by a retained continue-mode query.
func (m *Manager) pinnedProcessReasons(ctx context.Context, mode setting.LaunchMode) map[string][]ProcessPinReason {
	owners := map[string][]ProcessPinReason{}
	ui := m.GetUI()
	if ui == nil || m.presentation.latestSessionQueries == nil {
		return owners
	}
	add := func(id string, reason ProcessPinReason) {
		if slices.Contains(owners[id], reason) {
			return
		}
		// Visible pins lead so tooltips list what the user currently sees first.
		if reason == ProcessPinVisibleQuery {
			owners[id] = append([]ProcessPinReason{reason}, owners[id]...)
			return
		}
		owners[id] = append(owners[id], reason)
	}
	continueMode := mode == setting.LaunchModeContinue
	for session, query := range m.presentation.latestSessionQueries.ToMap() {
		visible := ui.IsVisible(util.WithSessionContext(ctx, session))
		if !visible && !continueMode {
			continue
		}
		reason := ProcessPinRetainedQuery
		if visible {
			reason = ProcessPinVisibleQuery
		}
		if active, ok := m.presentation.sessionPluginQueries.Load(session); ok && visible && active.QueryId == query {
			add(active.PluginId, reason)
		}
		if sets, ok := m.resultStore.sessions.Load(session); ok {
			if set, ok := sets.Load(query); ok {
				// Homepage rows are re-restorable from durable snapshots and never pin plugin processes.
				if set.Query.Env.IsHomepage {
					continue
				}
				// The main hotkey resets the primary launcher's selection before showing it.
				if !visible && set.Query.Type == QueryTypeSelection && ui.IsPrimarySession(session) {
					continue
				}
				set.Results.Range(func(_ string, c *QueryResultCache) bool {
					if c.Result.restoreItem != nil {
						return true
					}
					if c.Result.producer != nil && c.PluginInstance.process != nil && c.Result.producer == c.PluginInstance.implementationSlot() {
						add(c.PluginInstance.Metadata.Id, reason)
					}
					return true
				})
			}
		}
	}
	return owners
}
