package plugin

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"wox/common/widget"
	"wox/database"
	"wox/util"
)

type periodicFixture struct {
	lifecycleManifestFixture
	calls chan widget.Reason
}

func (f periodicFixture) GetWidgetSnapshots(_ context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
	f.calls <- opt.Reason
	var result widget.GetWidgetSnapshotsResult
	for _, req := range opt.Instances {
		result.Snapshots = append(result.Snapshots, widget.Snapshot{InstanceId: req.InstanceId, Stats: []widget.Metric{{Label: "value", Value: "1"}}})
	}
	return result, nil
}

func (periodicFixture) RunWidgetAction(context.Context, widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
	return widget.RunWidgetActionResult{}, nil
}

// The handler runs before either surface reads the refreshed data. A revoked
// schedule must not block a separately authorized widget or invoke the handler.
func TestPeriodicSharedRuntime(t *testing.T) {
	logger = util.GetLogger()
	for _, revoked := range []bool{false, true} {
		name := "combined"
		if revoked {
			name = "revoked"
		}
		t.Run(name, func(t *testing.T) {
			m, settings, inst := newDesktopWidgetTestHarness(t, nil)
			db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
			calls := make(chan widget.Reason, 4)
			fixture := periodicFixture{lifecycleManifestFixture: lifecycleManifestFixture{scheduled: func(context.Context) error {
				calls <- "scheduled"
				return nil
			}}, calls: calls}
			var starts atomic.Int32
			pool := NewProcessPoolWithoutStandby(func() Host {
				starts.Add(1)
				return &lifecycleTestHost{implementation: fixture}
			})
			defer pool.Stop(t.Context())
			starts.Store(0)
			host := &dedicatedHost{ProcessPool: pool, id: inst.Metadata.Id}
			inst.Host = host
			inst.Metadata.Lifecycle = &LifecycleDeclaration{Mode: LifecycleScheduled, Handler: "sync", IntervalSeconds: 30, Reason: "Sync"}
			inst.process = newProcessLifecycleWithDB(inst.Metadata.Id, db)
			inst.API = NewAPI(inst)
			inst.beginInitCycle()
			require.NoError(t, inst.process.scheduledPermission.SetLocal(true))
			now := time.Now()
			inst.process.nextRun = now
			home := widget.Instance{Id: "home", PluginId: "stocks", WidgetId: "ticker", Width: 6, Background: true, UpdatedAt: now.Add(-42 * time.Second)}
			desk := widget.DesktopInstance{Instance: widget.Instance{Id: "desk", PluginId: "stocks", WidgetId: "ticker", Width: 6, UpdatedAt: now.Add(-31 * time.Second)}, AutoRefresh: true}
			require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{home}}))
			require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{Enabled: true, Instances: []widget.DesktopInstance{desk}}))
			m.Widgets.desktopChanged = func() {}
			plan := m.periodicPlan(now, nil)
			require.Len(t, plan, 1)
			require.Equal(t, now, plan[0].window.Due)
			require.Empty(t, m.periodicPlan(now, map[string]bool{inst.Metadata.Id: true}))
			if revoked {
				require.NoError(t, inst.process.scheduledPermission.SetLocal(false))
			}
			m.runPeriodicBatch(inst)
			close(calls)
			if !revoked {
				require.Equal(t, widget.Reason("scheduled"), <-calls)
			}
			var reasons []widget.Reason
			for reason := range calls {
				reasons = append(reasons, reason)
			}
			require.ElementsMatch(t, []widget.Reason{widget.Interval, widget.Background}, reasons)
			require.EqualValues(t, 1, starts.Load())
			require.Nil(t, host.current())
			attempt, _ := m.Widgets.attempts.Load("home")
			desktop, _ := m.Widgets.attempts.Load("desk")
			require.True(t, attempt.periodicAt.Equal(desktop.periodicAt))
			if !revoked {
				require.Equal(t, inst.process.nextRun, attempt.periodicAt)
			} else {
				require.True(t, now.Add(29*time.Second).Equal(attempt.periodicAt))
			}
			require.False(t, inst.process.scheduled.Load())
		})
	}
}

// Block each handler so a free slot is the only way for another owner to start.
func TestPeriodicAdmission(t *testing.T) {
	logger = util.GetLogger()
	for _, tc := range []struct {
		name    string
		visible bool
		limit   int
	}{{"hidden", false, 2}, {"visible", true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			m, _, _ := newDesktopWidgetTestHarness(t, nil)
			m.lifecycle.anySessionVisible = func() bool { return tc.visible }
			db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
			started := make(chan struct{}, 3)
			release := make(chan struct{})
			fixture := lifecycleManifestFixture{scheduled: func(ctx context.Context) error {
				started <- struct{}{}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-release:
					return nil
				}
			}}
			pool := NewProcessPoolWithoutStandby(func() Host { return &lifecycleTestHost{implementation: fixture} })
			defer pool.Stop(t.Context())
			defer m.lifecycle.Stop(t.Context())
			defer close(release)
			var instances []*Instance
			for _, id := range []string{"a", "b", "c"} {
				i := &Instance{
					Metadata: Metadata{Id: id, Lifecycle: &LifecycleDeclaration{Mode: LifecycleScheduled, Handler: "sync", IntervalSeconds: 60, Reason: "Sync"}},
					Host:     &dedicatedHost{ProcessPool: pool, id: id}, process: newProcessLifecycleWithDB(id, db),
				}
				i.API = NewAPI(i)
				require.NoError(t, i.process.scheduledPermission.SetLocal(true))
				i.process.nextRun = time.Now().Add(-time.Second)
				m.lifecycle.appendPluginInstance(i)
				instances = append(instances, i)
			}
			m.startPeriodicScheduler()
			require.Eventually(t, func() bool { return len(started) == tc.limit }, time.Second, time.Millisecond)
			m.lifecycle.wakePeriodic()
			require.Never(t, func() bool { return len(started) > tc.limit }, 50*time.Millisecond, time.Millisecond)
			for n := tc.limit; n < len(instances); n++ {
				release <- struct{}{}
				require.Eventually(t, func() bool { return len(started) == n+1 }, time.Second, time.Millisecond)
			}
			for range tc.limit {
				release <- struct{}{}
			}
			require.Eventually(t, func() bool {
				for _, i := range instances {
					if i.process.scheduled.Load() || i.Host.(*dedicatedHost).current() != nil {
						return false
					}
				}
				return true
			}, time.Second, time.Millisecond)
		})
	}
}

// A change of visibility can narrow the window or revoke a background
// refresh altogether. Retry deadlines bypass the quiet period.
func TestPeriodicWidgetPolicyChanges(t *testing.T) {
	m, settings, i := newDesktopWidgetTestHarness(t, nil)
	now := time.Now().Truncate(time.Millisecond)
	card := widget.Instance{Id: "home", PluginId: i.Metadata.Id, WidgetId: "ticker", Width: 12, UpdatedAt: now.Add(-30 * time.Second)}
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{card}}))
	require.Empty(t, m.periodicPlan(now, nil))
	m.Widgets.visible = true
	m.lastInteractiveQuery.Store(now.UnixMilli())
	plan := m.periodicPlan(now, nil)
	require.Len(t, plan, 1)
	require.False(t, plan[0].window.Due.Before(now.Add(queryQuietPeriod)))
	require.True(t, plan[0].window.Latest.Equal(now.Add(time.Second)))
	m.Widgets.visible = false
	m.runPeriodicBatch(i)
	require.Zero(t, m.Widgets.attempts.Len())
	card.Background = true
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{card}}))
	plan = m.periodicPlan(now, nil)
	require.Len(t, plan, 1)
	require.True(t, plan[0].window.Latest.Equal(now.Add(5*time.Second)))
	retry := now.Add(50 * time.Millisecond)
	m.Widgets.attempts.Store(card.Id, widgetAttempt{failures: 1, next: retry})
	plan = m.periodicPlan(now, nil)
	require.Len(t, plan, 1)
	require.Equal(t, retry, plan[0].window.Due)
	require.Equal(t, retry, plan[0].window.Latest)

	// A permitted request must keep its claim across a search, even when the
	// periodic scheduler also finds the card overdue.
	h := m.Widgets
	h.attempts.Delete(card.Id)
	h.visible = true
	batches := h.claimRefreshes(true, false, widget.Open, nil, "", false, nil)
	require.Len(t, batches, 1)
	h.Observe(false, nil)
	require.NoError(t, batches[0].parent.Err())
	require.Empty(t, m.periodicPlan(time.Now(), nil))
	require.Empty(t, h.claimRefreshes(true, false, widget.Interval, nil, "", false, nil))
	require.NoError(t, h.Edit(func(l *widget.Layout) error {
		l.Instances[0].Background = false
		return nil
	}))
	require.ErrorIs(t, batches[0].parent.Err(), context.Canceled)

	// A single provider request cannot keep a foreground-only sibling alive.
	card.Width = 6
	other := card
	other.Id, other.Background = "visible", false
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{card, other}}))
	h.visible = true
	mixed := h.claimRefreshes(true, false, widget.Open, nil, "", false, nil)
	require.Len(t, mixed, 1)
	require.Len(t, mixed[0].jobs, 2)
	h.Observe(false, nil)
	require.ErrorIs(t, mixed[0].parent.Err(), context.Canceled)
	reclaimed := h.claimRefreshes(true, false, widget.Interval, nil, "", false, nil)
	require.Len(t, reclaimed, 1)
	require.Len(t, reclaimed[0].jobs, 1)
	require.Equal(t, card.Id, reclaimed[0].jobs[0].instance.Id)
}

// Home and desktop timers can be many seconds apart on restart. Inspection
// must agree with dispatch as new clocks become available or disappear.
func TestPeriodicStaggeredCards(t *testing.T) {
	m, settings, inst := newDesktopWidgetTestHarness(t, nil)
	inst.Metadata.Widgets[0].RefreshIntervalSeconds = 60
	now := time.Now()
	home := widget.Instance{Id: "a", WidgetId: "ticker", PluginId: inst.Metadata.Id, Background: true, UpdatedAt: now.Add(-60 * time.Second)}
	desktop := widget.DesktopInstance{Instance: widget.Instance{Id: "b", WidgetId: "ticker", PluginId: inst.Metadata.Id, UpdatedAt: now.Add(-43 * time.Second)}, AutoRefresh: true}
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{home}}))
	require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{Enabled: true, Instances: []widget.DesktopInstance{desktop}}))
	m.Widgets.desktopChanged = func() {}
	plan := m.periodicPlan(now, nil)
	require.Len(t, plan, 1)
	require.False(t, plan[0].window.Due.Before(now.Add(17*time.Second)))
	require.Empty(t, m.Widgets.claimRefreshes(true, true, widget.Interval, nil, inst.Metadata.Id, false, inst))
	require.Zero(t, m.Widgets.attempts.Len())
	runs := map[string][]ProcessWakeup{inst.Metadata.Id: nil}
	m.Widgets.appendProcessWakeups(t.Context(), runs)
	require.Len(t, runs[inst.Metadata.Id], 2)
	for _, w := range runs[inst.Metadata.Id] {
		require.True(t, w.At.Equal(now.Add(17*time.Second)))
	}
	// An incompatible 43-second handler cannot split two 60-second widgets.
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
	inst.process = newProcessLifecycleWithDB(inst.Metadata.Id, db)
	inst.Metadata.Lifecycle = &LifecycleDeclaration{Mode: LifecycleScheduled, Handler: "sync", IntervalSeconds: 43, Reason: "Sync"}
	require.NoError(t, inst.process.scheduledPermission.SetLocal(true))
	inst.process.nextRun = now.Add(23 * time.Second)
	plan = m.periodicPlan(now, nil)
	require.Len(t, plan, 1)
	require.False(t, plan[0].window.Due.Before(now.Add(17*time.Second)))
	require.True(t, plan[0].window.Latest.Equal(now.Add(19*time.Second)))

	// A compatible handler aligns both surfaces to its own deadline.
	inst.Metadata.Lifecycle.IntervalSeconds = 300
	plan = m.periodicPlan(now, nil)
	require.Len(t, plan, 1)
	require.True(t, plan[0].window.Due.Equal(inst.process.nextRun))
	require.Empty(t, m.Widgets.claimRefreshes(true, true, widget.Interval, nil, inst.Metadata.Id, false, inst))
	require.NoError(t, inst.process.scheduledPermission.SetLocal(false))
	m.Widgets.desktopChanged = nil
	plan = m.periodicPlan(now, nil)
	require.Len(t, plan, 1)
	require.True(t, plan[0].window.Latest.Equal(now.Add(5*time.Second)))
}
