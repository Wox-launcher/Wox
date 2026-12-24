package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"wox/common"
	"wox/i18n"
	"wox/network"
	"wox/util"
)

// RestoreDefaultActionID identifies the Core-owned placeholder shown before a live result restore.
const RestoreDefaultActionID = "wox.restore-default-action"

// ResolveDefaultAction restores the actual action (including its form and hide policy) for the launcher.
func (m *Manager) ResolveDefaultAction(ctx context.Context, sessionID, queryID, resultID string) (QueryResultUI, string, error) {
	cache, action, done, err := m.prepareCachedAction(ctx, sessionID, queryID, resultID, RestoreDefaultActionID)
	if err != nil {
		return QueryResultUI{}, "", err
	}
	defer done()
	return cache.Result.ToUI(), action.Id, nil
}

// prepareCachedAction dispatches ordinary actions only to the interpreter that created them.
// Only restorable placeholders carry durable input for an explicit restore.
func (m *Manager) prepareCachedAction(ctx context.Context, sessionID, queryID, resultID, actionID string) (*QueryResultCache, *QueryResultAction, func(), error) {
	cache, ok := m.resultStore.findInSession(sessionID, queryID, resultID)
	if !ok {
		return nil, nil, nil, fmt.Errorf("result cache not found for result id: %s", resultID)
	}
	i := cache.PluginInstance
	if i.IsOfflineSuspended() {
		return nil, nil, nil, network.ErrOffline
	}
	restore := actionID == RestoreDefaultActionID && cache.Result.restoreItem != nil
	var action *QueryResultAction
	if restore {
		action = defaultPluginAction(cache.Result)
	} else if index := slices.IndexFunc(cache.Result.Actions, func(a QueryResultAction) bool { return a.Id == actionID }); index >= 0 {
		action = &cache.Result.Actions[index]
	}
	if action == nil {
		return nil, nil, nil, fmt.Errorf("action not found: %s", actionID)
	}
	if !restore {
		if action.IsSystemAction || action.IsInjectedAction || (!action.deferredRestore && (i.process == nil || action.callbackOwner == nil)) {
			return cache, action, func() {}, nil
		}
		if !action.deferredRestore {
			done := i.TrackProcessActivityWithReason(ProcessPinRunningAction)
			if done != nil {
				if action.callbackOwner == i.implementationSlot() && i.Host != nil && i.Host.IsStarted(ctx) {
					return cache, action, done, nil
				}
				done()
			}
		}
		if cache.Result.restoreItem != nil {
			wakeDone := func() {}
			if i.process != nil {
				var err error
				wakeDone, err = m.lifecycle.useProcess(ctx, i)
				if err != nil {
					return nil, nil, nil, err
				}
				if !action.deferredRestore && action.callbackOwner == i.implementationSlot() && i.Host != nil && i.Host.IsStarted(ctx) {
					return cache, action, wakeDone, nil
				}
			}
			return m.reRestoreSnapshotAction(ctx, cache, i, *action, false, wakeDone)
		}
		message := i18n.GetI18nManager().TranslateWox(ctx, "ui_plugin_process_result_expired")
		if ui := m.GetUI(); ui != nil {
			ui.ShowToast(ctx, common.ToastMsg{Status: common.ToastStatusWarning, Text: message})
		}
		return nil, nil, nil, errors.New(message)
	}

	done := func() {}
	if i.process != nil {
		var err error
		done, err = m.lifecycle.useProcess(ctx, i)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	if !action.restoreDefault && action.callbackOwner == i.implementationSlot() {
		return cache, action, done, nil
	}
	return m.reRestoreSnapshotAction(ctx, cache, i, *action, true, done)
}

// reRestoreSnapshotAction wakes or reuses a process to rebuild a restorable row and resolves the requested action.
func (m *Manager) reRestoreSnapshotAction(ctx context.Context, cache *QueryResultCache, i *Instance, target QueryResultAction, pickDefault bool, done func()) (*QueryResultCache, *QueryResultAction, func(), error) {
	q := cache.Query
	restoreCtx := util.WithQueryIdContext(util.WithSessionContext(ctx, q.SessionId), q.Id)
	restoreCtx = m.resultStore.withQueryResultLifetime(restoreCtx, q.SessionId, q.Id)
	pluginEnv := m.buildPluginQueryEnv(restoreCtx, i, q).Env
	fresh := m.restoreLiveRow(restoreCtx, i, *cache.Result.restoreItem, pluginEnv, cache.Result.Id)
	if fresh != nil {
		// The launcher and the host's callback bucket must agree on the original row ID.
		fresh.Id = cache.Result.Id
		fresh.Score = cache.Result.Score
		if fresh.Restore == nil {
			fresh.Restore = &QueryResultRestore{
				Data:    maps.Clone(cache.Result.restoreItem.ContextData),
				Dynamic: cache.Result.restoreItem.IsDynamic,
			}
		}
		saveHomepageSnapshot(restoreCtx, *cache.Result.restoreItem, *fresh)
		saveResultBindingSnapshot(restoreCtx, cache.Result.restoreItem.Hash, *fresh)
		for _, a := range cache.Result.Actions {
			if a.IsSystemAction && !a.IsInjectedAction {
				fresh.Actions = append(fresh.Actions, a)
			}
		}
		polished := m.polishResultWithSource(restoreCtx, i, q, cache.Layout, *fresh, cache.SourceResultHash, cache.AliasMatchKind)
		if ui := m.GetUI(); ui != nil {
			ui.UpdateResult(restoreCtx, UpdatableResult{
				Id:        polished.Id,
				Title:     &polished.Title,
				SubTitle:  &polished.SubTitle,
				Icon:      &polished.Icon,
				Preview:   &polished.Preview,
				Tails:     &polished.Tails,
				TitleTags: &polished.TitleTags,
				Actions:   &polished.Actions,
			})
		}
		if current, ok := m.resultStore.findInSession(q.SessionId, q.Id, cache.Result.Id); ok {
			var matched *QueryResultAction
			if pickDefault {
				if a := defaultPluginAction(current.Result); a != nil && !a.restoreDefault {
					matched = a
				}
			} else {
				matched = matchRestoredSnapshotAction(current.Result, target)
			}
			if matched != nil {
				return current, matched, done, nil
			}
		}
	}
	done()
	return nil, nil, nil, fmt.Errorf("cannot restore action for %q", cache.Result.Title)
}

// matchRestoredSnapshotAction matches an explicitly selected snapshot action across restarts by ID or Name+Type.
// It never falls back to another default action; only pickDefault (RestoreDefaultActionID) selects the current default.
func matchRestoredSnapshotAction(result QueryResult, target QueryResultAction) *QueryResultAction {
	for idx := range result.Actions {
		a := &result.Actions[idx]
		if !a.restoreDefault && a.Id == target.Id {
			return a
		}
	}
	for idx := range result.Actions {
		a := &result.Actions[idx]
		if !a.restoreDefault && a.Name == target.Name && a.Type == target.Type {
			return a
		}
	}
	return nil
}
