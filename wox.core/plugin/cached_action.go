package plugin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"wox/common"
	"wox/i18n"
	"wox/network"
	"wox/util"
)

// RestoreDefaultActionID identifies the Core-owned placeholder shown before a live MRU restore.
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
// Only MRU placeholders carry durable input for an explicit restore.
func (m *Manager) prepareCachedAction(ctx context.Context, sessionID, queryID, resultID, actionID string) (*QueryResultCache, *QueryResultAction, func(), error) {
	cache, ok := m.resultStore.findInSession(sessionID, queryID, resultID)
	if !ok {
		return nil, nil, nil, fmt.Errorf("result cache not found for result id: %s", resultID)
	}
	i := cache.PluginInstance
	if i.Host != nil && network.IsOffline() {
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
		if action.callbackOwner == nil || i.process == nil {
			return cache, action, func() {}, nil
		}
		done := i.TrackProcessActivityWithReason(ProcessPinRunningAction)
		if done != nil {
			if action.callbackOwner == i.implementationSlot() && i.Host.IsStarted(ctx) {
				return cache, action, done, nil
			}
			done()
		}
		message := i18n.GetI18nManager().TranslateWox(ctx, "ui_plugin_process_result_expired")
		if ui := m.GetUI(); ui != nil {
			ui.ShowToast(ctx, common.ToastMsg{Text: message})
		}
		return nil, nil, nil, errors.New(message)
	}

	done, err := m.lifecycle.useProcess(ctx, i)
	if err != nil {
		return nil, nil, nil, err
	}
	if !action.restoreDefault && action.callbackOwner == i.implementationSlot() {
		return cache, action, done, nil
	}
	q := cache.Query
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, q.SessionId), q.Id)
	ctx = m.resultStore.withQueryResultLifetime(ctx, q.SessionId, q.Id)
	fresh := m.restoreLiveMRURow(ctx, i, *cache.Result.restoreItem, q.Env, resultID)
	if fresh != nil {
		// The launcher and the host's callback bucket must agree on the original row ID.
		fresh.Id = resultID
		fresh.Score = cache.Result.Score
		for _, a := range cache.Result.Actions {
			if a.IsSystemAction && !a.IsInjectedAction {
				fresh.Actions = append(fresh.Actions, a)
			}
		}
		m.polishResultWithSource(ctx, i, q, cache.Layout, *fresh, cache.SourceMRUHash, cache.AliasMatchKind)
		if current, ok := m.resultStore.findInSession(q.SessionId, q.Id, resultID); ok {
			if a := defaultPluginAction(current.Result); a != nil && !a.restoreDefault {
				return current, a, done, nil
			}
		}
	}
	done()
	return nil, nil, nil, fmt.Errorf("cannot restore action for %q", cache.Result.Title)
}
