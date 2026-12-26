package plugin

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"wox/common/widget"
	"wox/plugin/scheduler"
	"wox/util"
)

const (
	hiddenPeriodicLimit  = 2
	visiblePeriodicLimit = 1
	queryQuietPeriod     = 250 * time.Millisecond
)

// Notifications carry no work. The planner always consults the latest grants and layouts.
func (l *pluginLifecycle) wakePeriodic() {
	select {
	case l.periodicWake <- struct{}{}:
	default:
	}
}

type periodicBatch struct {
	owner  *Instance
	window scheduler.Window
}

// periodicPlan reads deadlines without reserving cards or starting runtimes.
func (m *Manager) periodicPlan(now time.Time, busy map[string]bool) []periodicBatch {
	windows := make(map[*Instance][]scheduler.Window)
	for _, i := range m.lifecycle.pluginInstancesSnapshot() {
		p := i.process
		if p == nil || busy[i.Metadata.Id] || p.scheduled.Load() || pluginInstanceDisabled(i) || !widgetAvailable(i) {
			continue
		}
		at := i.scheduledDeadline(now, true)
		if at.IsZero() {
			continue
		}
		windows[i] = append(windows[i], scheduler.Window{Due: at, Latest: at})
	}
	m.Widgets.visitPeriodic(func(i *Instance, _ widget.Declaration, w scheduler.Window) {
		if !busy[i.Metadata.Id] {
			windows[i] = append(windows[i], w)
		}
	})
	quietUntil := time.UnixMilli(m.lastInteractiveQuery.Load()).Add(queryQuietPeriod)
	batches := make([]periodicBatch, 0, len(windows))
	for i, slots := range windows {
		batches = append(batches, periodicBatch{owner: i, window: scheduler.Plan(i.Metadata.Id, slots, quietUntil)})
	}
	slices.SortFunc(batches, func(a, b periodicBatch) int {
		// When slots free up, prioritize the tightest deadline among ready owners.
		if !a.window.Due.After(now) && !b.window.Due.After(now) {
			if c := a.window.Latest.Compare(b.window.Latest); c != 0 {
				return c
			}
		}
		if c := a.window.Due.Compare(b.window.Due); c != 0 {
			return c
		}
		return strings.Compare(a.owner.Metadata.Id, b.owner.Metadata.Id)
	})
	return batches
}

// Only the loop owns busy. Queued work is recomputed on completion instead
// of retaining stale snapshots or spawning a goroutine for every waiting plugin.
func (m *Manager) startPeriodicScheduler() {
	l := &m.lifecycle
	l.monitorLifecycle.Lock()
	defer l.monitorLifecycle.Unlock()
	if l.periodicDone != nil || l.stopping.Load() {
		return
	}
	l.periodicDone = make(chan struct{})
	util.Go(l.stopCtx, "periodic plugin scheduler", func() {
		defer close(l.periodicDone)
		busy := make(map[string]bool)
		finished := make(chan string, hiddenPeriodicLimit)
		timer := time.NewTimer(0)
		timer.Stop()
		defer timer.Stop()
		for !l.stopping.Load() {
			limit := hiddenPeriodicLimit
			if l.anySessionVisible != nil && l.anySessionVisible() {
				limit = visiblePeriodicLimit
			}
			var tick <-chan time.Time
			if len(busy) < limit {
				now := time.Now()
				for _, batch := range m.periodicPlan(now, busy) {
					if len(busy) >= limit {
						break
					}
					if batch.window.Due.After(now) {
						timer.Reset(time.Until(batch.window.Due))
						tick = timer.C
						break
					}
					owner := batch.owner
					busy[owner.Metadata.Id] = true
					util.Go(l.stopCtx, "periodic plugin batch", func() {
						defer func() { finished <- owner.Metadata.Id }()
						m.runPeriodicBatch(owner)
					})
				}
			}
			select {
			case <-l.stopCtx.Done():
				return
			case <-tick:
			case <-l.periodicWake:
			case id := <-finished:
				delete(busy, id)
			}
		}
	})
}

// Claim under the same transition lock as permission changes and manual stops.
func (i *Instance) claimSchedule(now time.Time) bool {
	p, d := i.process, i.Metadata.Lifecycle
	if d == nil || d.Mode != LifecycleScheduled || p.runningSchedule || !processPermissionAllowed(p.scheduledPermission) {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.nextRun.IsZero() || now.Before(p.nextRun) {
		return false
	}
	p.nextRun = scheduler.Next(p.nextRun, time.Duration(d.IntervalSeconds)*time.Second, now)
	p.runningSchedule = true
	p.scheduled.Store(true)
	return true
}

// One activity pin spans scheduled work and both surface requests. Individual
// calls retain their own permissions, deadlines, cancellation and generation checks.
func (m *Manager) runPeriodicBatch(i *Instance) {
	l, p := &m.lifecycle, i.process
	ctx := util.NewTraceContext()
	var groups []widgetRefresh
	unified := i.Metadata.IsSupportFeature(MetadataFeatureUnifiedRefresh)
	if p != nil {
		p.transition.Lock()
		if l.stopping.Load() || l.GetPluginInstanceById(i.Metadata.Id) != i || pluginInstanceDisabled(i) || !widgetAvailable(i) {
			p.transition.Unlock()
			return
		}
		release := i.TrackProcessActivity()
		if release == nil {
			p.transition.Unlock()
			return
		}
		generation := p.generation
		scheduled := i.claimSchedule(time.Now())
		p.transition.Unlock()
		defer func() {
			// Slow handlers and surface requests consume missed slots.
			if scheduled {
				p.mu.Lock()
				if p.generation == generation && !p.nextRun.IsZero() {
					p.nextRun = scheduler.Next(p.nextRun, time.Duration(i.Metadata.Lifecycle.IntervalSeconds)*time.Second, time.Now())
				}
				p.mu.Unlock()
			}
			release()
			if scheduled || len(groups) > 0 {
				m.retireIdleGeneration(ctx, i, &generation)
			}
		}()
		if unified && scheduled {
			groups = m.Widgets.claimRefreshes(true, true, widget.Interval, nil, i.Metadata.Id, false, i)
			m.Widgets.refreshUnified(i, groups, true)
			return
		}
		if scheduled {
			runCtx, cancel := context.WithTimeout(l.stopCtx, time.Minute)
			defer cancel()
			l.runScheduled(runCtx, i, *i.Metadata.Lifecycle)
			p.mu.Lock()
			replaced := p.generation != generation
			p.mu.Unlock()
			if replaced {
				return
			}
		}
	}
	if l.stopping.Load() {
		return
	}
	var calls sync.WaitGroup
	groups = m.Widgets.claimRefreshes(true, true, widget.Interval, nil, i.Metadata.Id, false, i)
	if unified {
		if len(groups) > 0 {
			m.Widgets.refreshUnified(i, groups, false)
		}
		return
	}
	for _, group := range groups {
		calls.Add(1)
		util.Go(ctx, "periodic widget snapshots", func() {
			defer calls.Done()
			m.Widgets.refreshGroup(group.parent, i, group.key.surface, group.jobs, group.key.reason)
		})
	}
	calls.Wait()
}
