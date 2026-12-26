package plugin

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"wox/common"
	"wox/common/widget"
	"wox/database"
	"wox/setting"
	"wox/util"
)

type testDesktopWidgetProvider struct {
	getSnapshots func(context.Context, widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error)
	runAction    func(context.Context, widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error)
}

func (p *testDesktopWidgetProvider) Init(context.Context, InitParams) {}
func (p *testDesktopWidgetProvider) Query(context.Context, Query) QueryResponse {
	return QueryResponse{}
}
func (p *testDesktopWidgetProvider) GetWidgetSnapshots(ctx context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
	return p.getSnapshots(ctx, opt)
}
func (p *testDesktopWidgetProvider) RunWidgetAction(ctx context.Context, opt widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
	if p.runAction != nil {
		return p.runAction(ctx, opt)
	}
	return widget.RunWidgetActionResult{Success: true}, nil
}

func newDesktopWidgetTestHarness(t *testing.T, provider *testDesktopWidgetProvider) (*Manager, *setting.WoxSetting, *Instance) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}))

	settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
	m := newManager()
	m.Widgets.store = func() widgetLayoutStore { return settings.HomepageWidgetLayout }
	m.Widgets.desktopStore = func() desktopWidgetLayoutStore { return settings.DesktopWidgetLayout }
	inst := &Instance{
		Metadata: Metadata{
			Id: "meters",
			Widgets: []widget.Declaration{
				{Id: "ticker", Name: "Ticker", Template: widget.Stats, RefreshIntervalSeconds: 30},
			},
		},
		Plugin: provider,
	}
	inst.initCycle = &pluginInitCycle{done: make(chan struct{})}
	inst.finishInit(true, nil)
	m.lifecycle.appendPluginInstance(inst)
	return m, settings, inst
}

func TestDesktopWidgetHomepageHideDoesNotCancelDesktopRefresh(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var desktopCanceled atomic.Bool
	provider := &testDesktopWidgetProvider{
		getSnapshots: func(ctx context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
			for _, req := range opt.Instances {
				if req.InstanceId == "desk-1" {
					started <- struct{}{}
					select {
					case <-release:
					case <-ctx.Done():
						desktopCanceled.Store(true)
						return widget.GetWidgetSnapshotsResult{}, ctx.Err()
					}
					return widget.GetWidgetSnapshotsResult{
						Snapshots: []widget.Snapshot{{
							InstanceId: "desk-1",
							Stats:      []widget.Metric{{Label: "AAPL", Value: "199"}},
						}},
					}, nil
				}
			}
			return widget.GetWidgetSnapshotsResult{}, nil
		},
	}

	m, settings, _ := newDesktopWidgetTestHarness(t, provider)
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{
		Enabled:   true,
		Instances: []widget.Instance{{Id: "home-1", PluginId: "meters", WidgetId: "ticker", Width: 6}},
	}))
	require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{
		Enabled: true,
		Instances: []widget.DesktopInstance{{
			Instance:    widget.Instance{Id: "desk-1", PluginId: "meters", WidgetId: "ticker", Width: 6},
			SizePreset:  widget.DesktopSizeMedium,
			Layer:       widget.DesktopLayerDesktop,
			AutoRefresh: true,
		}},
	}))

	done := make(chan struct{}, 2)
	m.Widgets.Observe(true, nil)
	m.Widgets.ObserveDesktop(func() { done <- struct{}{} })

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("desktop refresh did not start")
	}
	// Hiding the homepage must NOT cancel the in-flight desktop widget request.
	m.Widgets.Observe(false, nil)
	close(release)

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("desktop snapshot did not commit after homepage hide")
	}
	require.False(t, desktopCanceled.Load(), "homepage hide canceled desktop request")
	saved := m.Widgets.DesktopLayout().Instances[0].Snapshot
	require.NotNil(t, saved)
	require.Equal(t, "199", saved.Stats[0].Value)
}

func TestDesktopWidgetPresentationEditSkipsRefreshAndPresetTriggersResize(t *testing.T) {
	var mu sync.Mutex
	var reasons []widget.Reason
	var widths []int
	ch := make(chan widget.Reason, 4)
	provider := &testDesktopWidgetProvider{
		getSnapshots: func(_ context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
			mu.Lock()
			reasons = append(reasons, opt.Reason)
			widths = append(widths, opt.Instances[0].Width)
			mu.Unlock()
			ch <- opt.Reason
			return widget.GetWidgetSnapshotsResult{
				Snapshots: []widget.Snapshot{{
					InstanceId: "desk-1",
					Stats:      []widget.Metric{{Label: "CPU", Value: "42%"}},
				}},
			}, nil
		},
	}

	m, _, _ := newDesktopWidgetTestHarness(t, provider)
	snap := &widget.Snapshot{InstanceId: "desk-1", Stats: []widget.Metric{{Label: "CPU", Value: "40%"}}}
	require.NoError(t, m.Widgets.EditDesktop(func(l *widget.DesktopLayout) error {
		l.Enabled = true
		l.Instances = []widget.DesktopInstance{{
			Instance:    widget.Instance{Id: "desk-1", PluginId: "meters", WidgetId: "ticker", Snapshot: snap, UpdatedAt: time.Now()},
			SizePreset:  widget.DesktopSizeMedium,
			Layer:       widget.DesktopLayerDesktop,
			AutoRefresh: false,
		}}
		return nil
	}))
	m.Widgets.ObserveDesktop(func() {})

	// Move, layer, and lock edits are presentation-only and must not call the plugin.
	require.NoError(t, m.Widgets.EditDesktop(func(l *widget.DesktopLayout) error {
		l.Instances[0].Position = &widget.DesktopPosition{X: 120, Y: 80}
		l.Instances[0].Layer = widget.DesktopLayerTopmost
		l.Instances[0].Locked = true
		return nil
	}))
	select {
	case r := <-ch:
		t.Fatalf("presentation-only edit triggered unexpected refresh %q", r)
	case <-time.After(100 * time.Millisecond):
	}

	// Changing SizePreset from Medium (360) to Small (240) changes DesktopVirtualWidth (6 -> 4)
	// and must trigger a resize refresh while keeping the cached snapshot visible.
	require.NoError(t, m.Widgets.EditDesktop(func(l *widget.DesktopLayout) error {
		l.Instances[0].SizePreset = widget.DesktopSizeSmall
		return nil
	}))
	select {
	case r := <-ch:
		require.Equal(t, widget.Resize, r)
	case <-time.After(3 * time.Second):
		t.Fatal("preset change did not trigger resize refresh")
	}
	mu.Lock()
	require.Equal(t, []int{4}, widths)
	mu.Unlock()
}

func TestDesktopWidgetRunActionWhenHomepageDisabled(t *testing.T) {
	var actionCalls atomic.Int32
	provider := &testDesktopWidgetProvider{
		getSnapshots: func(_ context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
			return widget.GetWidgetSnapshotsResult{
				Snapshots: []widget.Snapshot{{
					InstanceId: "desk-1",
					Stats:      []widget.Metric{{Label: "CPU", Value: "50%"}},
					Actions:    []widget.Action{{Id: "ping", Title: "Ping"}},
				}},
			}, nil
		},
		runAction: func(_ context.Context, opt widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
			require.Equal(t, "desk-1", opt.InstanceId)
			require.Equal(t, "ping", opt.ActionId)
			actionCalls.Add(1)
			return widget.RunWidgetActionResult{Success: true}, nil
		},
	}

	m, settings, _ := newDesktopWidgetTestHarness(t, provider)
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: false}))
	snap := &widget.Snapshot{
		InstanceId: "desk-1",
		Stats:      []widget.Metric{{Label: "CPU", Value: "40%"}},
		Actions:    []widget.Action{{Id: "ping", Title: "Ping"}},
	}
	require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{
		Enabled: true,
		Instances: []widget.DesktopInstance{{
			Instance:    widget.Instance{Id: "desk-1", PluginId: "meters", WidgetId: "ticker", Width: 6, Snapshot: snap, UpdatedAt: time.Now()},
			SizePreset:  widget.DesktopSizeMedium,
			Layer:       widget.DesktopLayerDesktop,
			AutoRefresh: true,
		}},
	}))
	require.NoError(t, m.Widgets.RunAction(context.Background(), "desk-1", "ping"))
	require.Equal(t, int32(1), actionCalls.Load())
}

type desktopWidgetActionTestUI struct {
	common.UI
	changedQueries []common.PlainQuery
	shownContexts  []common.ShowContext
}

func (u *desktopWidgetActionTestUI) ChangeQuery(_ context.Context, query common.PlainQuery) {
	u.changedQueries = append(u.changedQueries, query)
}

func (u *desktopWidgetActionTestUI) ShowApp(_ context.Context, showContext common.ShowContext) {
	u.shownContexts = append(u.shownContexts, showContext)
}

func TestDesktopWidgetActionChangeQueryAutoShowsApp(t *testing.T) {
	prevManager := GetPluginManager()
	testUI := &desktopWidgetActionTestUI{}

	var inst *Instance
	provider := &testDesktopWidgetProvider{
		getSnapshots: func(_ context.Context, _ widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
			return widget.GetWidgetSnapshotsResult{}, nil
		},
		runAction: func(ctx context.Context, opt widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
			api := &APIImpl{pluginInstance: inst}
			switch opt.ActionId {
			case "open-details":
				api.ChangeQuery(ctx, common.PlainQuery{QueryType: QueryTypeInput, QueryText: "meter AMD"})
			case "open-details-and-show":
				api.ChangeQuery(ctx, common.PlainQuery{QueryType: QueryTypeInput, QueryText: "meter NVDA"})
				api.ShowApp(ctx)
			case "in-place":
				// No ChangeQuery -> launcher stays hidden.
			}
			return widget.RunWidgetActionResult{Success: true}, nil
		},
	}

	m, settings, created := newDesktopWidgetTestHarness(t, provider)
	inst = created
	m.ui = testUI
	managerInstance = m
	t.Cleanup(func() { managerInstance = prevManager })

	snap := &widget.Snapshot{
		InstanceId: "desk-1",
		Actions: []widget.Action{
			{Id: "open-details", Title: "View details for AMD"},
			{Id: "open-details-and-show", Title: "View details for NVDA"},
			{Id: "in-place", Title: "Refresh"},
		},
	}
	require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{
		Enabled: true,
		Instances: []widget.DesktopInstance{{
			Instance:    widget.Instance{Id: "desk-1", PluginId: "meters", WidgetId: "ticker", Width: 6, Snapshot: snap, UpdatedAt: time.Now()},
			SizePreset:  widget.DesktopSizeMedium,
			Layer:       widget.DesktopLayerDesktop,
			AutoRefresh: true,
		}},
	}))

	// 1. Desktop action calling ChangeQuery auto-shows Wox with ShowSourceDesktopWidget and SelectAll: false.
	require.NoError(t, m.Widgets.RunAction(context.Background(), "desk-1", "open-details"))
	require.Len(t, testUI.changedQueries, 1)
	require.Equal(t, "meter AMD", testUI.changedQueries[0].QueryText)
	require.Len(t, testUI.shownContexts, 1)
	require.Equal(t, common.ShowSourceDesktopWidget, testUI.shownContexts[0].ShowSource)
	require.False(t, testUI.shownContexts[0].SelectAll)

	// 2. In-place desktop action without ChangeQuery must NOT reveal Wox.
	testUI.changedQueries = nil
	testUI.shownContexts = nil
	require.NoError(t, m.Widgets.RunAction(context.Background(), "desk-1", "in-place"))
	require.Empty(t, testUI.changedQueries)
	require.Empty(t, testUI.shownContexts)

	// 3. Desktop action calling both ChangeQuery and ShowApp preserves ShowSourceDesktopWidget.
	testUI.changedQueries = nil
	testUI.shownContexts = nil
	require.NoError(t, m.Widgets.RunAction(context.Background(), "desk-1", "open-details-and-show"))
	require.Len(t, testUI.changedQueries, 1)
	require.Len(t, testUI.shownContexts, 2)
	for _, sc := range testUI.shownContexts {
		require.Equal(t, common.ShowSourceDesktopWidget, sc.ShowSource)
		require.False(t, sc.SelectAll)
	}

	// 4. ChangeQuery outside a desktop widget action does NOT auto-show Wox.
	testUI.changedQueries = nil
	testUI.shownContexts = nil
	(&APIImpl{pluginInstance: inst}).ChangeQuery(context.Background(), common.PlainQuery{QueryType: QueryTypeInput, QueryText: "normal"})
	require.Len(t, testUI.changedQueries, 1)
	require.Empty(t, testUI.shownContexts)
}

func TestDesktopWidgetDisableDoesNotCancelHomepageRefresh(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	var homeCanceled atomic.Bool
	provider := &testDesktopWidgetProvider{
		getSnapshots: func(ctx context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
			for _, req := range opt.Instances {
				if req.InstanceId == "home-1" {
					started <- struct{}{}
					select {
					case <-release:
					case <-ctx.Done():
						homeCanceled.Store(true)
						return widget.GetWidgetSnapshotsResult{}, ctx.Err()
					}
					return widget.GetWidgetSnapshotsResult{
						Snapshots: []widget.Snapshot{{
							InstanceId: "home-1",
							Stats:      []widget.Metric{{Label: "NVDA", Value: "135"}},
						}},
					}, nil
				}
			}
			return widget.GetWidgetSnapshotsResult{}, nil
		},
	}

	m, settings, _ := newDesktopWidgetTestHarness(t, provider)
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{
		Enabled:   true,
		Instances: []widget.Instance{{Id: "home-1", PluginId: "meters", WidgetId: "ticker", Width: 6}},
	}))
	require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{
		Enabled: true,
		Instances: []widget.DesktopInstance{{
			Instance:    widget.Instance{Id: "desk-1", PluginId: "meters", WidgetId: "ticker", Width: 6},
			SizePreset:  widget.DesktopSizeMedium,
			Layer:       widget.DesktopLayerDesktop,
			AutoRefresh: true,
		}},
	}))

	done := make(chan struct{}, 2)
	m.Widgets.Observe(true, func() { done <- struct{}{} })
	m.Widgets.ObserveDesktop(func() {})

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("homepage refresh did not start")
	}
	require.NoError(t, m.Widgets.EditDesktop(func(l *widget.DesktopLayout) error {
		l.Enabled = false
		return nil
	}))
	close(release)

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("homepage snapshot did not commit after disabling desktop widgets")
	}
	require.False(t, homeCanceled.Load(), "disabling desktop canceled homepage request")
	saved := m.Widgets.Layout().Instances[0].Snapshot
	require.NotNil(t, saved)
	require.Equal(t, "135", saved.Stats[0].Value)
}

func TestDesktopWidgetRefreshDoesNotPiggybackHiddenHomepageWithoutBackground(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]int{}
	ch := make(chan string, 4)
	provider := &testDesktopWidgetProvider{
		getSnapshots: func(_ context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
			var snaps []widget.Snapshot
			mu.Lock()
			for _, req := range opt.Instances {
				seen[req.InstanceId]++
				ch <- req.InstanceId
				snaps = append(snaps, widget.Snapshot{
					InstanceId: req.InstanceId,
					Stats:      []widget.Metric{{Label: "TSLA", Value: "392"}},
				})
			}
			mu.Unlock()
			return widget.GetWidgetSnapshotsResult{Snapshots: snaps}, nil
		},
	}

	m, settings, _ := newDesktopWidgetTestHarness(t, provider)
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{
		Enabled:   true,
		Instances: []widget.Instance{{Id: "home-no-bg", PluginId: "meters", WidgetId: "ticker", Width: 6, Background: false}},
	}))
	require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{
		Enabled: true,
		Instances: []widget.DesktopInstance{{
			Instance:    widget.Instance{Id: "desk-1", PluginId: "meters", WidgetId: "ticker", Width: 6},
			SizePreset:  widget.DesktopSizeMedium,
			Layer:       widget.DesktopLayerDesktop,
			AutoRefresh: true,
		}},
	}))
	m.Widgets.Observe(false, nil)
	m.Widgets.ObserveDesktop(func() {})

	select {
	case id := <-ch:
		require.Equal(t, "desk-1", id)
	case <-time.After(3 * time.Second):
		t.Fatal("desktop widget did not refresh")
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	require.Equal(t, 0, seen["home-no-bg"], "hidden homepage without Background must not refresh with desktop")
	mu.Unlock()
}

func TestDesktopWidgetSequentialAddRetainsFirstCardInitialFetch(t *testing.T) {
	firstStarted := make(chan struct{}, 2)
	release := make(chan struct{})
	var firstCalls atomic.Int32
	provider := &testDesktopWidgetProvider{
		getSnapshots: func(ctx context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
			var snaps []widget.Snapshot
			for _, req := range opt.Instances {
				if req.InstanceId == "desk-a" && firstCalls.Add(1) == 1 {
					firstStarted <- struct{}{}
					select {
					case <-release:
					case <-ctx.Done():
						return widget.GetWidgetSnapshotsResult{}, ctx.Err()
					}
				}
				snaps = append(snaps, widget.Snapshot{
					InstanceId: req.InstanceId,
					Stats:      []widget.Metric{{Label: req.InstanceId, Value: "ok"}},
				})
			}
			return widget.GetWidgetSnapshotsResult{Snapshots: snaps}, nil
		},
	}

	m, _, _ := newDesktopWidgetTestHarness(t, provider)
	m.Widgets.ObserveDesktop(func() {})

	require.NoError(t, m.Widgets.EditDesktop(func(l *widget.DesktopLayout) error {
		l.Enabled = true
		l.Instances = []widget.DesktopInstance{{
			Instance:    widget.Instance{Id: "desk-a", PluginId: "meters", WidgetId: "ticker"},
			SizePreset:  widget.DesktopSizeMedium,
			Layer:       widget.DesktopLayerDesktop,
			AutoRefresh: false,
		}}
		return nil
	}))
	select {
	case <-firstStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("first desktop card initial fetch did not start")
	}

	// Adding card B while card A is still in flight cancels A's first attempt; A must be re-scheduled.
	require.NoError(t, m.Widgets.EditDesktop(func(l *widget.DesktopLayout) error {
		l.Instances = append(l.Instances, widget.DesktopInstance{
			Instance:    widget.Instance{Id: "desk-b", PluginId: "meters", WidgetId: "ticker"},
			SizePreset:  widget.DesktopSizeMedium,
			Layer:       widget.DesktopLayerDesktop,
			AutoRefresh: false,
		})
		return nil
	}))
	close(release)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		insts := m.Widgets.DesktopLayout().Instances
		if len(insts) == 2 && insts[0].Snapshot != nil && insts[1].Snapshot != nil {
			require.Equal(t, "ok", insts[0].Snapshot.Stats[0].Value)
			require.Equal(t, "ok", insts[1].Snapshot.Stats[0].Value)
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("expected both desktop cards to receive snapshots, got: %+v", m.Widgets.DesktopLayout().Instances)
}

func TestHomepageOpenDoesNotWakeDesktopWidgets(t *testing.T) {
	calls := make(chan string, 4)
	provider := &testDesktopWidgetProvider{
		getSnapshots: func(_ context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
			for _, req := range opt.Instances {
				calls <- req.InstanceId
			}
			return widget.GetWidgetSnapshotsResult{}, nil
		},
	}

	m, settings, _ := newDesktopWidgetTestHarness(t, provider)
	require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true}))
	snap := &widget.Snapshot{InstanceId: "desk-1", Stats: []widget.Metric{{Label: "AAPL", Value: "199"}}}
	require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{
		Enabled: true,
		Instances: []widget.DesktopInstance{{
			Instance:    widget.Instance{Id: "desk-1", PluginId: "meters", WidgetId: "ticker", Width: 6, Snapshot: snap, UpdatedAt: time.Now()},
			SizePreset:  widget.DesktopSizeMedium,
			Layer:       widget.DesktopLayerDesktop,
			AutoRefresh: false,
		}},
	}))

	m.Widgets.ObserveDesktop(func() {})
	m.Widgets.Observe(true, nil)
	m.Widgets.ObservePreview(func() {})

	select {
	case id := <-calls:
		t.Fatalf("opening homepage or preview woke desktop widget %q", id)
	case <-time.After(150 * time.Millisecond):
	}
}

// A hidden refresh may wait for a sibling, but cannot start it early, lose an
// explicit refresh or keep waiting once the first card is a full tick overdue.
func TestHiddenWasmWidgetWakeups(t *testing.T) {
	logger = util.GetLogger()
	for _, tc := range []struct {
		name   string
		age    time.Duration
		auto   bool
		reason widget.Reason
		want   []string
	}{
		{"adjacent", 31 * time.Second, true, widget.Interval, nil},
		{"within alignment limit", 36 * time.Second, true, widget.Interval, nil},
		{"overdue beyond alignment limit", 48 * time.Second, true, widget.Interval, []string{"home"}},
		{"disabled peer", 31 * time.Second, false, widget.Interval, []string{"home"}},
		{"manual", 31 * time.Second, true, widget.Manual, []string{"home", "desk"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := make(chan string, 4)
			release := make(chan struct{})
			unblock := sync.OnceFunc(func() { close(release) })
			defer unblock()
			provider := &testDesktopWidgetProvider{getSnapshots: func(_ context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
				for _, req := range opt.Instances {
					calls <- req.InstanceId
				}
				<-release
				return widget.GetWidgetSnapshotsResult{}, nil
			}}
			m, settings, inst := newDesktopWidgetTestHarness(t, provider)
			inst.Metadata.Runtime = "wasm"
			var starts atomic.Int32
			pool := NewProcessPoolWithoutStandby(func() Host {
				starts.Add(1)
				return &lifecycleTestHost{implementation: provider}
			})
			defer pool.Stop(t.Context())
			starts.Store(0) // Ignore the pool's prototype host.
			host := &dedicatedHost{ProcessPool: pool, id: inst.Metadata.Id}
			inst.Host = host
			inst.process = newProcessLifecycleWithDB(inst.Metadata.Id, nil)
			inst.API = NewAPI(inst)
			inst.beginInitCycle()
			now := time.Now()
			home := widget.Instance{Id: "home", PluginId: "meters", WidgetId: "ticker", Width: 6, Background: true, UpdatedAt: now.Add(-tc.age)}
			desk := widget.DesktopInstance{Instance: widget.Instance{Id: "desk", PluginId: "meters", WidgetId: "ticker", Width: 6, UpdatedAt: now.Add(-28 * time.Second)}, AutoRefresh: tc.auto}
			require.NoError(t, settings.HomepageWidgetLayout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{home}}))
			require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{Enabled: true, Instances: []widget.DesktopInstance{desk}}))
			m.Widgets.desktopChanged = func() {}
			if tc.reason == widget.Manual {
				m.Widgets.Refresh(tc.reason, "")
			} else {
				batches := m.periodicPlan(now, nil)
				require.Len(t, batches, 1)
				if len(tc.want) == 0 {
					require.False(t, batches[0].window.Due.Before(desk.UpdatedAt.Add(30*time.Second)))
				} else {
					go m.runPeriodicBatch(inst)
				}
			}
			if len(tc.want) == 0 {
				for _, id := range []string{"home", "desk"} {
					_, claimed := m.Widgets.attempts.Load(id)
					require.False(t, claimed)
				}
				desk.UpdatedAt = home.UpdatedAt
				require.NoError(t, settings.DesktopWidgetLayout.Set(widget.DesktopLayout{Enabled: true, Instances: []widget.DesktopInstance{desk}}))
				go m.runPeriodicBatch(inst)
				tc.want = []string{"home", "desk"}
			}
			var got []string
			for range tc.want {
				select {
				case id := <-calls:
					got = append(got, id)
				case <-time.After(time.Second):
					t.Fatal("expected refresh")
				}
			}
			require.ElementsMatch(t, tc.want, got)
			require.EqualValues(t, 1, starts.Load())
			unblock()
			require.Eventually(t, func() bool { return host.current() == nil }, time.Second, time.Millisecond)
		})
	}
}
