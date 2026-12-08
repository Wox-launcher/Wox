package plugin

import (
	"context"
	"maps"
	"time"
	"wox/network"
	"wox/setting"
	"wox/util"
	"wox/util/diagnostic"
)

const (
	dynamicSnapshotRefreshCooldown = 15 * time.Second
	wasmSnapshotRefreshTimeout     = 5 * time.Second
	externalSnapshotRefreshTimeout = 10 * time.Second
)

func (m *Manager) ensureSnapshotRefreshStates() *util.HashMap[string, snapshotRefreshState] {
	if m.snapshotRefreshStates == nil {
		m.snapshotRefreshStates = util.NewHashMap[string, snapshotRefreshState]()
	}
	return m.snapshotRefreshStates
}

// isDynamicSnapshotRefreshEligible reports whether an item qualifies for an on-open dynamic refresh without claiming a slot.
func isDynamicSnapshotRefreshEligible(pluginInstance *Instance, item setting.HomepageItem) bool {
	if (!item.IsDynamic && !isLegacyDynamicMRUPlugin(pluginInstance)) || item.Hash == "" || pluginInstance == nil || pluginInstance.process == nil || pluginInstance.process.manualStop.Load() || pluginInstance.process.suspended.Load() || network.IsOffline() {
		return false
	}
	return true
}

func (m *Manager) tryClaimDynamicRefresh(hash string, now time.Time) bool {
	if hash == "" {
		return false
	}
	claimed := false
	m.ensureSnapshotRefreshStates().Compute(hash, func(cur snapshotRefreshState, exists bool) (snapshotRefreshState, bool) {
		if cur.inFlight {
			return cur, true
		}
		if exists && cur.consecutiveFailures == 0 && !cur.lastRefreshedAt.IsZero() && now.Sub(cur.lastRefreshedAt) < dynamicSnapshotRefreshCooldown {
			return cur, true
		}
		claimed = true
		cur.inFlight = true
		cur.lastAttemptedAt = now
		return cur, true
	})
	return claimed
}

func (m *Manager) finishSnapshotRefreshSuccess(hash string, now time.Time) {
	if hash == "" {
		return
	}
	m.ensureSnapshotRefreshStates().Compute(hash, func(cur snapshotRefreshState, _ bool) (snapshotRefreshState, bool) {
		cur.inFlight = false
		cur.lastRefreshedAt = now
		cur.lastAttemptedAt = now
		cur.consecutiveFailures = 0
		cur.lastError = ""
		return cur, true
	})
}

func (m *Manager) finishSnapshotRefreshFailure(hash string, now time.Time, err error) {
	if hash == "" {
		return
	}
	errMsg := ""
	if err != nil {
		errMsg = diagnostic.ErrorKind(err)
	}
	m.ensureSnapshotRefreshStates().Compute(hash, func(cur snapshotRefreshState, _ bool) (snapshotRefreshState, bool) {
		cur.inFlight = false
		cur.lastAttemptedAt = now
		cur.consecutiveFailures++
		cur.lastError = errMsg
		return cur, true
	})
}

func (m *Manager) recordSnapshotRefreshed(hash string, now time.Time) {
	if hash == "" {
		return
	}
	m.ensureSnapshotRefreshStates().Compute(hash, func(cur snapshotRefreshState, _ bool) (snapshotRefreshState, bool) {
		cur.lastRefreshedAt = now
		cur.lastAttemptedAt = now
		cur.consecutiveFailures = 0
		cur.lastError = ""
		return cur, true
	})
}

func (m *Manager) dynamicSnapshotRefreshTimeout(inst *Instance) time.Duration {
	if inst != nil && !inst.IsSandboxed() {
		return externalSnapshotRefreshTimeout
	}
	return wasmSnapshotRefreshTimeout
}

// scheduleDynamicSnapshotRefreshes claims slots at dispatch time and groups pending dynamic items by plugin
// so opening Homepage or Alias wakes each external plugin once, updates snapshots and live rows, and retires idle processes.
func (m *Manager) scheduleDynamicSnapshotRefreshes(pending []pendingSnapshotRefresh) {
	if len(pending) == 0 {
		return
	}
	now := time.Now()
	grouped := make(map[string][]pendingSnapshotRefresh)
	order := make([]string, 0, len(pending))
	for _, entry := range pending {
		if entry.pluginInstance == nil || !m.tryClaimDynamicRefresh(entry.item.Hash, now) {
			continue
		}
		pluginID := entry.pluginInstance.Metadata.Id
		if _, seen := grouped[pluginID]; !seen {
			order = append(order, pluginID)
		}
		grouped[pluginID] = append(grouped[pluginID], entry)
	}
	for _, pluginID := range order {
		items := grouped[pluginID]
		util.Go(util.NewTraceContext(), "refresh dynamic snapshots", func() {
			m.refreshDynamicSnapshotGroup(util.NewTraceContext(), items[0].pluginInstance, items)
		})
	}
}

func (m *Manager) refreshDynamicSnapshotGroup(ctx context.Context, inst *Instance, pending []pendingSnapshotRefresh) {
	if len(pending) == 0 || inst == nil {
		return
	}
	if !inst.IsSandboxed() && m.externalSnapshotRefreshSem != nil {
		select {
		case m.externalSnapshotRefreshSem <- struct{}{}:
			defer func() { <-m.externalSnapshotRefreshSem }()
		case <-ctx.Done():
			for _, entry := range pending {
				m.finishSnapshotRefreshFailure(entry.item.Hash, time.Now(), ctx.Err())
				m.refreshDynamicTitleTags(ctx, entry)
			}
			return
		}
	}

	refreshCtx, cancel := context.WithTimeout(ctx, m.dynamicSnapshotRefreshTimeout(inst))
	defer cancel()

	done, err := m.lifecycle.useProcess(refreshCtx, inst)
	if err != nil {
		for _, entry := range pending {
			m.finishSnapshotRefreshFailure(entry.item.Hash, time.Now(), err)
			m.refreshDynamicTitleTags(refreshCtx, entry)
		}
		return
	}

	for _, entry := range pending {
		if refreshCtx.Err() != nil {
			m.finishSnapshotRefreshFailure(entry.item.Hash, time.Now(), refreshCtx.Err())
			m.refreshDynamicTitleTags(refreshCtx, entry)
			continue
		}
		restoreCtx := util.WithQueryIdContext(util.WithSessionContext(refreshCtx, entry.query.SessionId), entry.query.Id)
		restoreCtx = m.resultStore.withQueryResultLifetime(restoreCtx, entry.query.SessionId, entry.query.Id)
		fresh, restoreErr := m.restoreLiveRowWithError(restoreCtx, inst, entry.item, entry.env, entry.resultID)
		if restoreErr != nil {
			m.finishSnapshotRefreshFailure(entry.item.Hash, time.Now(), restoreErr)
			m.refreshDynamicTitleTags(restoreCtx, entry)
			continue
		}
		if fresh == nil {
			_ = setting.GetSettingManager().RemoveHomepageItem(refreshCtx, entry.item.Hash)
			m.ensureSnapshotRefreshStates().Delete(entry.item.Hash)
			m.removeStaleDynamicRow(restoreCtx, entry)
			continue
		}

		now := time.Now()
		saveHomepageSnapshot(refreshCtx, entry.item, *fresh)
		saveResultBindingSnapshot(refreshCtx, entry.item.Hash, *fresh)
		m.finishSnapshotRefreshSuccess(entry.item.Hash, now)
		entry.item.SnapshotSavedAt = now
		m.applyRefreshedDynamicRow(restoreCtx, inst, entry.query, entry.resultID, entry.item, *fresh)
	}

	done()
	m.retireIdleSnapshotPlugin(context.WithoutCancel(ctx), inst)
}

func (m *Manager) refreshDynamicTitleTags(ctx context.Context, entry pendingSnapshotRefresh) {
	set, ok := m.resultStore.getQuery(entry.query.SessionId, entry.query.Id)
	if !ok {
		return
	}
	set.storeMu.Lock()
	cache, found := set.Results.Load(entry.resultID)
	if !found || cache == nil {
		set.storeMu.Unlock()
		return
	}
	res := cache.Result
	m.applyResultTitleTags(ctx, cache.PluginInstance, entry.query, &res, cache.SourceResultHash)
	next := &QueryResultCache{
		Result:                res,
		PluginInstance:        cache.PluginInstance,
		Query:                 cache.Query,
		Layout:                cache.Layout,
		FlushBatch:            cache.FlushBatch,
		BatchQueueElapsed:     cache.BatchQueueElapsed,
		BatchQueueElapsedSet:  cache.BatchQueueElapsedSet,
		QueryElapsed:          cache.QueryElapsed,
		QueryElapsedSet:       cache.QueryElapsedSet,
		PluginQueryElapsed:    cache.PluginQueryElapsed,
		PluginQueryElapsedSet: cache.PluginQueryElapsedSet,
		SourceResultHash:      cache.SourceResultHash,
		AliasMatchKind:        cache.AliasMatchKind,
	}
	next.previewSnapshot.Store(cache.previewSnapshot.Load())
	set.Results.Store(entry.resultID, next)
	set.storeMu.Unlock()

	tags := append([]QueryResultTitleTag(nil), res.TitleTags...)
	updatable := UpdatableResult{
		Id:        entry.resultID,
		TitleTags: &tags,
	}
	m.applyDynamicSnapshotUpdateWithRetry(ctx, entry, updatable)
}

func (m *Manager) applyRefreshedDynamicRow(ctx context.Context, inst *Instance, query Query, resultID string, item setting.HomepageItem, fresh QueryResult) {
	cache, ok := m.resultStore.findInSession(query.SessionId, query.Id, resultID)
	if !ok {
		return
	}

	fresh.Id = resultID
	fresh.Score = cache.Result.Score
	if fresh.Restore == nil {
		fresh.Restore = &QueryResultRestore{
			Data:    maps.Clone(item.ContextData),
			Dynamic: item.IsDynamic,
		}
	}
	for _, a := range cache.Result.Actions {
		if a.IsSystemAction && !a.IsInjectedAction {
			fresh.Actions = append(fresh.Actions, a)
		}
	}
	fresh.restoreItem = &item
	polished := m.polishResultWithSource(ctx, inst, query, cache.Layout, fresh, cache.SourceResultHash, cache.AliasMatchKind)
	updatable := UpdatableResult{
		Id:        polished.Id,
		Title:     &polished.Title,
		SubTitle:  &polished.SubTitle,
		Icon:      &polished.Icon,
		Preview:   &polished.Preview,
		Tails:     &polished.Tails,
		TitleTags: &polished.TitleTags,
		Actions:   &polished.Actions,
	}
	m.applyDynamicSnapshotUpdateWithRetry(ctx, pendingSnapshotRefresh{
		resultID: resultID,
		query:    query,
	}, updatable)
}

// retireIdleSnapshotPlugin stops an on-demand plugin immediately after a dynamic refresh unless pinned.
func (m *Manager) retireIdleSnapshotPlugin(ctx context.Context, inst *Instance) {
	if inst == nil || inst.process == nil || inst.backgroundAllowed() {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	l := &m.lifecycle
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	p := inst.process
	p.transition.Lock()
	defer p.transition.Unlock()
	if l.stopping.Load() || l.GetPluginInstanceById(inst.Metadata.Id) != inst || !inst.RuntimeLoaded {
		return
	}
	p.mu.Lock()
	pinned := p.active > 0 || p.leases.Len() > 0
	retire := !pinned && !inst.backgroundAllowed() && (l.pinnedOwners == nil || !l.pinnedOwners(cleanupCtx)[inst.Metadata.Id])
	if retire {
		p.closing = true
	}
	p.mu.Unlock()
	if retire {
		l.deactivatePluginLocked(cleanupCtx, inst)
		if !network.IsOffline() && !p.manualStop.Load() && !pluginInstanceDisabled(inst) && !l.stopping.Load() {
			inst.armProcessHotkeys(cleanupCtx)
		}
	}
}

func (m *Manager) applyDynamicSnapshotUpdateWithRetry(ctx context.Context, pending pendingSnapshotRefresh, updatable UpdatableResult) {
	ui := m.GetUI()
	if ui == nil {
		return
	}
	for _, delay := range []time.Duration{0, 20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond} {
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		if _, ok := m.resultStore.findInSession(pending.query.SessionId, pending.query.Id, pending.resultID); !ok {
			return
		}
		if ui.UpdateResult(ctx, updatable) {
			return
		}
	}
}

func (m *Manager) removeStaleDynamicRow(ctx context.Context, pending pendingSnapshotRefresh) {
	ui := m.GetUI()
	if ui == nil {
		return
	}
	opt := RemoveResultOption{ResultId: pending.resultID}
	for _, delay := range []time.Duration{0, 20 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond} {
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		if _, ok := m.resultStore.findInSession(pending.query.SessionId, pending.query.Id, pending.resultID); !ok {
			return
		}
		if ui.RemoveResult(ctx, opt) {
			if set, ok := m.resultStore.getQuery(pending.query.SessionId, pending.query.Id); ok {
				set.Results.Compute(pending.resultID, func(current *QueryResultCache, exists bool) (*QueryResultCache, bool) {
					return current, false
				})
			}
			return
		}
	}
}
