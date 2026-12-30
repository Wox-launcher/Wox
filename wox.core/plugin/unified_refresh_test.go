package plugin

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"wox/common/widget"
	"wox/database"
	"wox/util"
)

type refreshFixture struct {
	lifecycleManifestFixture
	refresh func(context.Context, RefreshOption) (RefreshResult, error)
}

func (f refreshFixture) Refresh(ctx context.Context, option RefreshOption) (RefreshResult, error) {
	return f.refresh(ctx, option)
}

func refreshMetric(id string) widget.Snapshot {
	return widget.Snapshot{InstanceId: id, Stats: []widget.Metric{{Label: "value", Value: "1"}}}
}

func TestUnifiedRefreshManifest(t *testing.T) {
	m := Metadata{Lifecycle: &LifecycleDeclaration{Mode: LifecycleScheduled, Reason: "Refresh", IntervalSeconds: 60}}
	require.Error(t, m.ValidateLifecycle())
	m.Lifecycle.Handler = "refresh"
	require.NoError(t, m.ValidateLifecycle())
	require.False(t, m.IsSupportFeature(MetadataFeatureUnifiedRefresh))
	m.Lifecycle.Handler = ""
	m.Features = []MetadataFeature{{Name: MetadataFeatureUnifiedRefresh}}
	m.MinWoxVersion = "2.5.4"
	require.Error(t, m.ValidateLifecycle())
	m.MinWoxVersion = UnifiedRefreshMinWoxVersion
	require.NoError(t, m.ValidateLifecycle())
	m.Lifecycle.Handler = "invalid name"
	require.Error(t, m.ValidateLifecycle())
	m.Lifecycle.Handler = ""
	m.Lifecycle.IntervalSeconds = 0
	require.Error(t, m.ValidateLifecycle())
	m.Lifecycle = nil
	require.NoError(t, m.ValidateLifecycle())
}

// Reuse the real process admission and retirement path. A revoked Scheduled
// grant cannot suppress either independently authorized surface.
func TestUnifiedRefreshPeriodic(t *testing.T) {
	logger = util.GetLogger()
	for _, tc := range []struct {
		name        string
		grant, fail bool
	}{
		{"both", true, false}, {"widgets", false, false}, {"failed", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, settings, i := newDesktopWidgetTestHarness(t, nil)
			db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
			var calls []RefreshOption
			fixture := refreshFixture{refresh: func(ctx context.Context, o RefreshOption) (RefreshResult, error) {
				require.Equal(t, tc.grant, isBackgroundSchedule(ctx))
				calls = append(calls, o)
				if tc.fail {
					return RefreshResult{}, errors.New("provider failed")
				}
				return RefreshResult{Snapshots: []widget.Snapshot{refreshMetric("home"), refreshMetric("desk"), refreshMetric("early"), refreshMetric("blocked")}}, nil
			}}
			fixture.scheduled = func(context.Context) error { t.Fatal("unexpected legacy callback"); return nil }
			pool := NewProcessPoolWithoutStandby(func() Host { return &lifecycleTestHost{implementation: fixture} })
			defer pool.Stop(t.Context())
			host := &dedicatedHost{ProcessPool: pool, id: i.Metadata.Id}
			i.Host = host
			i.Metadata.Features = []MetadataFeature{{Name: MetadataFeatureUnifiedRefresh}}
			i.Metadata.MinWoxVersion = UnifiedRefreshMinWoxVersion
			i.Metadata.Lifecycle = &LifecycleDeclaration{Mode: LifecycleScheduled, IntervalSeconds: 60, Reason: "Sync"}
			i.process = newProcessLifecycleWithDB(i.Metadata.Id, db)
			i.API = NewAPI(i)
			i.beginInitCycle()
			require.NoError(t, i.process.scheduledPermission.SetLocal(tc.grant))
			now := time.Now()
			i.process.nextRun = now
			card := func(id string, age time.Duration, bg bool) widget.Instance {
				return widget.Instance{Id: id, PluginId: i.Metadata.Id, WidgetId: "ticker", Width: 6, Background: bg, UpdatedAt: now.Add(-age)}
			}
			home := []widget.Instance{card("home", time.Minute, true), card("early", 10*time.Second, true), card("omitted", 10*time.Second, true), card("blocked", 10*time.Second, false)}
			previous := refreshMetric("early")
			home[1].Snapshot = &previous
			require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: home}))
			require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{Enabled: true, Instances: []widget.DesktopInstance{
				{Instance: card("desk", time.Minute, false), AutoRefresh: true},
				{Instance: card("off", 10*time.Second, false)},
			}}))
			m.Widgets.desktopChanged = func() {}
			m.runPeriodicBatch(i)
			require.Len(t, calls, 1)
			require.Equal(t, tc.grant, calls[0].Scheduled)
			require.Len(t, calls[0].Widgets, 2)
			require.Len(t, calls[0].Candidates, 2)
			for _, c := range calls[0].Widgets {
				if c.InstanceId == "desk" {
					require.Equal(t, RefreshDesktop, c.Surface)
					require.Equal(t, widget.Interval, c.Reason)
				} else {
					require.Equal(t, "home", c.InstanceId)
					require.Equal(t, RefreshHomepage, c.Surface)
					require.Equal(t, widget.Background, c.Reason)
				}
			}
			layout := m.Widgets.Layout().Instances
			require.Equal(t, tc.fail, m.Widgets.Failed("home"))
			require.Equal(t, tc.fail, m.Widgets.Failed("desk"))
			require.Equal(t, !tc.fail, layout[1].UpdatedAt.After(now))
			require.Equal(t, !tc.fail, m.Widgets.DesktopLayout().Instances[0].Snapshot != nil)
			require.True(t, layout[2].UpdatedAt.Equal(now.Add(-10*time.Second)))
			require.Nil(t, layout[3].Snapshot)
			for _, id := range []string{"early", "omitted"} {
				a, _ := m.Widgets.attempts.Load(id)
				require.Zero(t, a.failures)
				require.Nil(t, a.inFlight)
			}
			require.Nil(t, host.current())
			require.False(t, i.process.scheduled.Load())
			m.runPeriodicBatch(i)
			require.Len(t, calls, 1, "optional cards cannot wake the plugin")
		})
	}
}

// A slot just before the fallback must still include both surfaces. Otherwise
// the time taken to return a snapshot creates a separate wakeup every cycle.
func TestUnifiedRefreshScheduleAlignment(t *testing.T) {
	m, settings, i := newDesktopWidgetTestHarness(t, nil)
	i.Metadata.Features = []MetadataFeature{{Name: MetadataFeatureUnifiedRefresh}}
	i.Metadata.Lifecycle = &LifecycleDeclaration{Mode: LifecycleScheduled, IntervalSeconds: 60, Reason: "Sync"}
	i.Metadata.Widgets[0].RefreshIntervalSeconds = 60
	i.Metadata.Widgets = append(i.Metadata.Widgets, widget.Declaration{Id: "slow", Name: "Slow", Template: widget.Stats, RefreshIntervalSeconds: 120})
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
	i.process = newProcessLifecycleWithDB(i.Metadata.Id, db)
	require.NoError(t, i.process.scheduledPermission.SetLocal(true))
	now := time.Now()
	i.process.nextRun = now.Add(5 * time.Second)
	card := func(id string, age time.Duration) widget.Instance {
		return widget.Instance{Id: id, PluginId: i.Metadata.Id, WidgetId: "ticker", Width: 6, Background: true, UpdatedAt: now.Add(-age)}
	}
	slow := card("slow", 65*time.Second)
	slow.WidgetId = "slow"
	hidden := card("hidden", time.Minute)
	hidden.Background = false
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{
		card("home", 30*time.Second), card("retry", time.Minute), slow, hidden,
	}}))
	require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{Enabled: true, Instances: []widget.DesktopInstance{
		{Instance: card("desk", 54*time.Second), AutoRefresh: true},
		{Instance: card("disabled", time.Minute)},
	}}))
	m.Widgets.desktopChanged = func() {}
	m.Widgets.attempts.Store("retry", widgetAttempt{failures: 1, next: now.Add(15 * time.Second)})
	deadlines := func() map[string]time.Time {
		m.Widgets.mu.Lock()
		defer m.Widgets.mu.Unlock()
		out := map[string]time.Time{}
		for _, c := range m.Widgets.periodicCardsLocked(nil)[i] {
			out[c.id] = c.window.Due
		}
		return out
	}
	require.Equal(t, map[string]time.Time{
		"home": i.process.nextRun, "desk": i.process.nextRun,
		"retry": now.Add(15 * time.Second), "slow": now.Add(55 * time.Second),
	}, deadlines())

	// No fallback can be postponed to wait for Scheduled. Revocation also
	// restores the original deadlines without changing persisted timestamps.
	i.process.nextRun = now.Add(45 * time.Second)
	require.Equal(t, now.Add(30*time.Second), deadlines()["home"])
	i.process.nextRun = now
	require.NoError(t, i.process.scheduledPermission.SetLocal(false))
	require.Equal(t, now.Add(6*time.Second), deadlines()["desk"])
	require.Empty(t, m.Widgets.claimRefreshes(true, true, widget.Interval, nil, i.Metadata.Id, false, i))
	require.NoError(t, i.process.scheduledPermission.SetLocal(true))
	require.Empty(t, m.Widgets.claimRefreshes(true, true, widget.Interval, nil, i.Metadata.Id, false, i))

	require.True(t, i.claimSchedule(now))
	require.Equal(t, now.Add(time.Minute), i.process.nextRun)
	groups := m.Widgets.claimRefreshes(true, true, widget.Interval, nil, i.Metadata.Id, false, i)
	var required, candidates []string
	for _, g := range groups {
		for _, job := range g.jobs {
			if job.candidate {
				candidates = append(candidates, job.instance.Id)
			} else {
				required = append(required, job.instance.Id)
			}
		}
	}
	require.ElementsMatch(t, []string{"home", "desk"}, required)
	require.Equal(t, []string{"slow"}, candidates)
}

// Multiple clicks while a periodic request is in flight produce one independent manual call.
func TestUnifiedRefreshManual(t *testing.T) {
	m, settings, i := newDesktopWidgetTestHarness(t, nil)
	i.Metadata.Features = []MetadataFeature{{Name: MetadataFeatureUnifiedRefresh}}
	m.Widgets.visible = true
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{{Id: "one", WidgetId: "ticker", PluginId: i.Metadata.Id, Width: 6}}}))
	calls := make(chan RefreshOption, 4)
	i.Plugin = refreshFixture{refresh: func(_ context.Context, o RefreshOption) (RefreshResult, error) {
		calls <- o
		return RefreshResult{Snapshots: []widget.Snapshot{refreshMetric("one")}}, nil
	}}
	groups := m.Widgets.claimRefreshes(true, true, widget.Interval, nil, "", false, i)
	require.Len(t, groups, 1)
	m.Widgets.Refresh(widget.Manual, "one")
	m.Widgets.Refresh(widget.Manual, "one")
	m.Widgets.refreshUnified(i, groups, false)
	for _, reason := range []widget.Reason{widget.Interval, widget.Manual} {
		select {
		case o := <-calls:
			require.False(t, o.Scheduled)
			require.Len(t, o.Widgets, 1)
			require.Equal(t, reason, o.Widgets[0].Reason)
		case <-time.After(time.Second):
			t.Fatal("missing refresh")
		}
	}
	require.Eventually(t, func() bool { a, _ := m.Widgets.attempts.Load("one"); return a.inFlight == nil }, time.Second, time.Millisecond)
	require.Empty(t, calls)
}

// Losing one surface while the guest is running must not revoke a desktop
// claim or accept the stale home snapshot when the guest eventually replies.
func TestUnifiedRefreshSurfaceRevocation(t *testing.T) {
	m, settings, i := newDesktopWidgetTestHarness(t, nil)
	i.Metadata.Features = []MetadataFeature{{Name: MetadataFeatureUnifiedRefresh}}
	home := widget.Instance{Id: "home", WidgetId: "ticker", PluginId: i.Metadata.Id, Width: 6}
	desk := widget.DesktopInstance{Instance: widget.Instance{Id: "desk", WidgetId: "ticker", PluginId: i.Metadata.Id, Width: 6}, AutoRefresh: true}
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{home}}))
	require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{Enabled: true, Instances: []widget.DesktopInstance{desk}}))
	m.Widgets.visible = true
	m.Widgets.desktopChanged = func() {}
	i.Plugin = refreshFixture{refresh: func(ctx context.Context, o RefreshOption) (RefreshResult, error) {
		require.Len(t, o.Widgets, 2)
		m.Widgets.Observe(false, nil)
		require.NoError(t, ctx.Err())
		return RefreshResult{Snapshots: []widget.Snapshot{refreshMetric("home"), refreshMetric("desk")}}, nil
	}}
	m.runPeriodicBatch(i)
	require.Nil(t, m.Widgets.Layout().Instances[0].Snapshot)
	require.NotNil(t, m.Widgets.DesktopLayout().Instances[0].Snapshot)
	a, _ := m.Widgets.attempts.Load("home")
	require.Nil(t, a.inFlight)
}

// A required card can fail while a sibling succeeds. An omitted candidate
// must retain its previous accepted time and avoid entering failure backoff.
func TestUnifiedRefreshPartial(t *testing.T) {
	m, settings, i := newDesktopWidgetTestHarness(t, nil)
	i.Metadata.Features = []MetadataFeature{{Name: MetadataFeatureUnifiedRefresh}}
	m.Widgets.visible = true
	now := time.Now()
	var cards []widget.Instance
	for _, id := range []string{"ok", "missing", "invalid", "early"} {
		snapshot := refreshMetric(id)
		c := widget.Instance{Id: id, WidgetId: "ticker", PluginId: i.Metadata.Id, Width: 6, Snapshot: &snapshot, UpdatedAt: now.Add(-time.Minute)}
		if id == "early" {
			c.UpdatedAt = now
		}
		cards = append(cards, c)
	}
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: cards}))
	i.Plugin = refreshFixture{refresh: func(ctx context.Context, o RefreshOption) (RefreshResult, error) {
		require.Len(t, o.Widgets, 3)
		require.Len(t, o.Candidates, 1)
		return RefreshResult{Snapshots: []widget.Snapshot{refreshMetric("ok"), {InstanceId: "invalid", GaugeStyle: "bad-style"}}}, nil
	}}
	m.runPeriodicBatch(i)
	saved := m.Widgets.Layout().Instances
	// A refresh can finish in the same clock tick as the fixture setup.
	require.False(t, saved[0].UpdatedAt.Before(now))
	for _, n := range []int{1, 2} {
		require.True(t, m.Widgets.Failed(saved[n].Id))
		require.Equal(t, "1", saved[n].Snapshot.Stats[0].Value)
	}
	require.False(t, m.Widgets.Failed("early"))
	require.True(t, saved[3].UpdatedAt.Equal(now))
}

// Both interpreters share the package manifest rules for single-file plugins.
func TestUnifiedRefreshInline(t *testing.T) {
	initSingleFileTestLocation(t)
	for _, tc := range []struct{ name, header string }{
		{"feed.py", `# {"Id":"feed","Name":"Feeds","Version":"1.0.0","MinWoxVersion":"2.5.5","Runtime":"PYTHON","TriggerKeywords":["feed"],"Features":[{"Name":"unifiedRefresh"}],"Lifecycle":{"Mode":"scheduled","Reason":"Sync feeds","IntervalSeconds":60}}`},
		{"feed.js", `// {"Id":"feed","Name":"Feeds","Version":"1.0.0","MinWoxVersion":"2.5.5","Runtime":"NODEJS","TriggerKeywords":["feed"],"Features":[{"Name":"unifiedRefresh"}],"Lifecycle":{"Mode":"scheduled","Reason":"Sync feeds","IntervalSeconds":60}}`},
	} {
		path := writeTempPluginFile(t, tc.name, tc.header+"\n")
		meta, err := ParseSingleFilePluginMetadata(t.Context(), path)
		require.NoError(t, err)
		require.True(t, meta.IsSupportFeature(MetadataFeatureUnifiedRefresh))
		require.Empty(t, meta.Lifecycle.Handler)
	}
}
