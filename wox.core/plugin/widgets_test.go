package plugin

import (
	"context"
	"fmt"
	"testing"
	"time"
	"wox/common/widget"
	"wox/database"
	"wox/i18n"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
)

type widgetFixture struct {
	lifecycleTestPlugin
	requests chan widget.GetWidgetSnapshotsOption
	replies  chan widget.GetWidgetSnapshotsResult
}

// Error labels can be read while the launcher revokes requests for the hidden row.
func TestWidgetLastErrorWhileVisibilityChanges(t *testing.T) {
	db := openProcessPolicyTestDB(t, "visibility.db", &database.WoxSetting{}, &database.Oplog{})
	layout := setting.NewWoxSetting(setting.NewWoxSettingStore(db)).HomepageWidgetLayout
	service := newManager().Widgets
	service.store = func() widgetLayoutStore { return layout }
	service.desktopStore = nil
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			service.Observe(true, nil)
			service.Observe(false, nil)
		}
	}()
	for range 200 {
		service.LastError("one")
	}
	<-done
}

func (p *widgetFixture) GetWidgetSnapshots(ctx context.Context, option widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
	p.requests <- option
	select {
	case result := <-p.replies:
		return result, nil
	case <-ctx.Done():
		return widget.GetWidgetSnapshotsResult{}, ctx.Err()
	}
}

func (*widgetFixture) RunWidgetAction(context.Context, widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
	return widget.RunWidgetActionResult{Success: false}, nil
}

// The catalog keeps the manifest's English names even when it displays translated labels.
func TestWidgetCatalogEnglishNames(t *testing.T) {
	ctx := context.Background()
	langs := i18n.GetI18nManager()
	previous := langs.GetCurrentLangCode()
	require.NoError(t, langs.UpdateLang(ctx, i18n.LangCodeZhCn))
	t.Cleanup(func() { require.NoError(t, langs.UpdateLang(ctx, previous)) })
	manager := newManager()
	manager.lifecycle.appendPluginInstance(&Instance{PluginDirectory: "/plugins/stock", Metadata: Metadata{
		Id: "stock", Name: "i18n:plugin_name", Icon: "relative:images/stock.png",
		I18n: map[string]map[string]string{
			"en_US": {"plugin_name": "Stock", "watchlist": "Watchlist"},
			"zh_CN": {"plugin_name": "股票", "watchlist": "自选股"},
		},
		Widgets: []widget.Declaration{{Id: "watch", Name: "i18n:watchlist", Template: widget.List,
			Icon: "relative:images/watchlist.png", Title: "i18n:watchlist", TitleIcon: "relative:images/star.png",
			PreviewMetrics: []widget.Metric{{Label: "i18n:plugin_name", Icon: "relative:images/stock.png"}}}},
	}})
	catalog := manager.Widgets.Catalog(ctx)
	require.Len(t, catalog, 1)
	require.Equal(t, "股票", catalog[0].PluginName)
	require.Equal(t, "Stock", catalog[0].PluginNameEn)
	require.Equal(t, "自选股", string(catalog[0].Name))
	require.Equal(t, "Watchlist", catalog[0].NameEn)
	require.Equal(t, "absolute:/plugins/stock/images/stock.png", catalog[0].PluginIcon.String())
	require.Equal(t, "absolute:/plugins/stock/images/watchlist.png", catalog[0].Icon)
	require.Equal(t, "自选股", string(catalog[0].Title))
	require.Equal(t, "absolute:/plugins/stock/images/star.png", catalog[0].TitleIcon)
	require.Equal(t, "股票", catalog[0].PreviewMetrics[0].Label)
	require.Equal(t, "absolute:/plugins/stock/images/stock.png", catalog[0].PreviewMetrics[0].Icon)
	require.Equal(t, "i18n:plugin_name", manager.GetPluginInstanceById("stock").Metadata.Widgets[0].PreviewMetrics[0].Label)
	prepared := manager.prepareWidgetSnapshot(ctx, manager.GetPluginInstanceById("stock"), widget.Snapshot{
		InstanceId: "watch-1",
		EmptyState: &widget.EmptyState{Title: "i18n:watchlist", Icon: "relative:images/empty.svg", IconTint: widget.Color{Value: "$textSecondary"}},
	})
	longList := widget.Snapshot{Items: make([]widget.Item, 27)}
	longList.Items[26].Title = "i18n:watchlist"
	full := manager.prepareWidgetSnapshot(ctx, manager.GetPluginInstanceById("stock"), longList)
	require.Len(t, full.Items, 27)
	require.Equal(t, "自选股", full.Items[26].Title)
	require.Equal(t, "i18n:watchlist", longList.Items[26].Title)
	require.NotNil(t, prepared.EmptyState)
	require.Equal(t, "自选股", prepared.EmptyState.Title)
	require.Equal(t, "absolute:/plugins/stock/images/empty.svg", prepared.EmptyState.Icon)
	require.Equal(t, widget.Color{Value: "$textSecondary"}, prepared.EmptyState.IconTint)
}

type widgetActionFixture struct {
	lifecycleTestPlugin
	called bool
}

func (p *widgetActionFixture) RunWidgetAction(context.Context, widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
	p.called = true
	return widget.RunWidgetActionResult{Success: true}, nil
}

// A cold action survives a visibility change, while an instance edited during the same wait revokes it.
func TestWidgetActionDuringColdLoad(t *testing.T) {
	logger = util.GetLogger()
	for _, edit := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		db := openProcessPolicyTestDB(t, "actions.db", &database.WoxSetting{}, &database.Oplog{})
		m := newManager()
		layout := setting.NewWoxSetting(setting.NewWoxSettingStore(db)).HomepageWidgetLayout
		m.Widgets.store = func() widgetLayoutStore { return layout }
		m.Widgets.desktopStore = nil
		ready, proceed := make(chan struct{}), make(chan struct{})
		provider := &widgetActionFixture{}
		pool := NewProcessPool(func() Host {
			return &blockedLoadHost{lifecycleTestHost: lifecycleTestHost{implementation: provider}, startedLoad: ready, proceed: proceed}
		})
		defer pool.Stop(ctx)
		inst := &Instance{Metadata: Metadata{Id: "cold", Widgets: []widget.Declaration{{Id: "card", Template: widget.Stats, RefreshIntervalSeconds: 60}}},
			Host: &dedicatedHost{ProcessPool: pool, id: "cold"}, process: newProcessLifecycleWithDB("cold", db)}
		inst.API = NewAPI(inst)
		m.lifecycle.appendPluginInstance(inst)
		require.NoError(t, layout.Set(widget.Layout{Enabled: true, Instances: []widget.Instance{{
			Id: "one", Width: widget.RowColumns, PluginId: "cold", WidgetId: "card", UpdatedAt: time.Now(),
			Snapshot: &widget.Snapshot{InstanceId: "one", Actions: []widget.Action{{Id: "act", Title: "Act"}}},
		}}}))
		m.Widgets.Observe(true, nil)
		done := make(chan error, 1)
		go func() { done <- m.Widgets.RunAction(ctx, "one", "act") }()
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("host never reached cold load")
		}
		m.Widgets.Observe(false, nil)
		if edit {
			require.NoError(t, m.Widgets.Edit(func(l *widget.Layout) error {
				l.Instances[0].Settings = map[string]string{"sensor": "other"}
				return nil
			}))
		}
		close(proceed)
		err := <-done
		if edit {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
			attempt, _ := m.Widgets.attempts.Load("one")
			require.True(t, attempt.pendingManual)
		}
		require.Equal(t, !edit, provider.called)
	}
}

// Widget actions support the plugin's own catalog, Wox translations and dynamic labels.
func TestWidgetActionTranslations(t *testing.T) {
	ctx := t.Context()
	langs := i18n.GetI18nManager()
	previous := langs.GetCurrentLangCode()
	require.NoError(t, langs.UpdateLang(ctx, i18n.LangCodeZhCn))
	t.Cleanup(func() { require.NoError(t, langs.UpdateLang(context.Background(), previous)) })
	inst := &Instance{Metadata: Metadata{I18n: map[string]map[string]string{
		"en_US": {"resume_session": "Resume session", "resume": "Resume"},
		"zh_CN": {"resume_session": "继续会话", "resume": "继续"},
	}}}
	aliases := []string{"Continue", "reserved"}
	actions := []widget.Action{
		{Id: "a", Title: "i18n:resume_session", ToolbarTitle: "i18n:resume", SearchAliases: aliases[:1]},
		{Id: "b", Title: "i18n:plugin_mediaplayer_pause"},
		{Id: "c", Title: "播放第一首", SearchAliases: []string{"Play first track"}},
		{Id: "d", Title: "Open"},
	}
	require.Equal(t, []widget.Action{
		{Id: "a", Title: "继续会话", ToolbarTitle: "继续", SearchAliases: []string{"Continue", "Resume session"}},
		{Id: "b", Title: "暂停", SearchAliases: []string{"Pause"}},
		actions[2], actions[3],
	}, newManager().translateWidgetActions(ctx, inst, actions))
	require.Equal(t, "i18n:resume_session", actions[0].Title)
	require.Equal(t, "reserved", aliases[1])
}

// Layouts saved with a one-row preference can already contain cards in the second row.
func TestWidgetAutoRowsPersistence(t *testing.T) {
	db := openProcessPolicyTestDB(t, "rows.db", &database.WoxSetting{}, &database.Oplog{})
	store := setting.NewWoxSettingStore(db)
	saved := widget.Layout{Enabled: true}
	for _, id := range []string{"a", "b", "c", "d", "e", "f"} {
		saved.Instances = append(saved.Instances, widget.Instance{Id: id, Settings: map[string]string{"sensor": id}})
	}
	saved.BalanceWidths()
	saved.SetWidth(4, 8)
	require.NoError(t, store.Set("HomepageWidgetLayout", struct {
		widget.Layout
		MaxRows int
	}{saved, 1}))
	layout := setting.NewWoxSetting(store).HomepageWidgetLayout
	service := newManager().Widgets
	service.store = func() widgetLayoutStore { return layout }
	service.desktopStore = nil
	require.Equal(t, saved, service.Layout())

	require.Error(t, service.Edit(func(l *widget.Layout) error {
		// The total is still 24, but neither row has twelve columns.
		l.Instances[0].Width++
		l.Instances[4].Width--
		return nil
	}))
	require.Equal(t, saved, service.Layout())
	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.Instances = append(l.Instances, widget.Instance{Id: "g"}, widget.Instance{Id: "h"})
		l.BalanceWidths()
		return nil
	}))
	full := service.Layout()
	require.Len(t, full.Instances, 8)
	require.Error(t, service.Edit(func(l *widget.Layout) error {
		for _, id := range []string{"i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t", "u"} {
			l.Instances = append(l.Instances, widget.Instance{Id: id})
		}
		l.BalanceWidths()
		return nil
	}))
	require.Equal(t, full, setting.NewWoxSetting(store).HomepageWidgetLayout.Get())
	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.Remove(l.Index("h"))
		l.Place("c", "f", false)
		return nil
	}))
	reopened := setting.NewWoxSetting(store).HomepageWidgetLayout.Get()
	require.Equal(t, []int{3}, reopened.RowBreaks)
	var ids []string
	for _, c := range reopened.Instances {
		ids = append(ids, c.Id)
	}
	require.Equal(t, []string{"a", "b", "d", "e", "c", "f", "g"}, ids)
	require.Equal(t, "c", reopened.Instances[4].Settings["sensor"])
}

// TestWidgetsRefreshAndPersist exercises the provider through synced layout edits and local-only snapshot writes.
func TestWidgetsRefreshAndPersist(t *testing.T) {
	db := openProcessPolicyTestDB(t, "layout.db", &database.WoxSetting{}, &database.Oplog{})
	store := setting.NewWoxSettingStore(db)
	manager := newManager()
	service := manager.Widgets
	layout := setting.NewWoxSetting(store).HomepageWidgetLayout
	require.Equal(t, "HomepageWidgetLayout", layout.Key())
	service.store = func() widgetLayoutStore { return layout }
	service.desktopStore = nil
	p := &widgetFixture{requests: make(chan widget.GetWidgetSnapshotsOption, 8), replies: make(chan widget.GetWidgetSnapshotsResult, 8)}
	inst := &Instance{Plugin: p, IsSystemPlugin: true, Metadata: Metadata{Id: "metrics", Name: "Metrics", Widgets: []widget.Declaration{{Id: "memory", Name: "Usage", Template: widget.Stats, RefreshIntervalSeconds: 10}}}}
	inst.beginInitCycle()
	inst.finishInit(true, nil)
	manager.lifecycle.appendPluginInstance(inst)
	require.Len(t, service.Catalog(context.Background()), 1)
	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		for _, id := range []string{"one", "two"} {
			l.Instances = append(l.Instances, widget.Instance{Id: id, PluginId: "metrics", WidgetId: "memory", Width: 6, Settings: map[string]string{"sensor": id}})
		}
		return nil
	}))
	require.Empty(t, p.requests)
	receive := func() widget.GetWidgetSnapshotsOption {
		t.Helper()
		select {
		case o := <-p.requests:
			return o
		case <-time.After(2 * time.Second):
			t.Fatal("no widget request")
			return widget.GetWidgetSnapshotsOption{}
		}
	}
	// A transient clear must not claim either foreground card. A stable
	// reopen still needs to refresh both without another observer event.
	manager.lastInteractiveQuery.Store(time.Now().UnixMilli())
	service.Observe(true, nil)
	require.Zero(t, service.attempts.Len())
	require.Empty(t, manager.periodicPlan(time.Now(), nil))
	service.Observe(false, nil)
	service.Observe(true, nil)
	o := receive()
	manager.lastInteractiveQuery.Store(0)
	require.Equal(t, widget.Open, o.Reason)
	require.Len(t, o.Instances, 2)
	require.Equal(t, "two", o.Instances[1].Settings["sensor"])
	// A preview or divider edit during a request must keep the same provider batch alive.
	previewChanged := make(chan struct{}, 8)
	service.ObservePreview(func() { previewChanged <- struct{}{} })
	require.NoError(t, service.Edit(func(l *widget.Layout) error { l.MoveDivider(0, 1); return nil }))
	require.Equal(t, 7, service.Layout().Instances[0].Width)
	service.ObservePreview(nil)
	result := widget.GetWidgetSnapshotsResult{}
	for _, r := range o.Instances {
		result.Snapshots = append(result.Snapshots, widget.Snapshot{InstanceId: r.InstanceId, Stats: []widget.Metric{{Value: r.InstanceId}}})
	}
	// A manual update arriving during the first batch must run after that batch.
	service.Refresh(widget.Manual, "one")
	p.replies <- result
	next := receive()
	require.Equal(t, "one", next.Instances[0].InstanceId)
	require.Equal(t, widget.Manual, next.Reason)
	require.Equal(t, "one", layout.Get().Instances[0].Snapshot.Stats[0].Value)
	// The first batch already populated both snapshots. Hiding before the manual
	// refresh finishes would requeue it alongside the next manual request.
	waitForRefresh := func(id string) {
		t.Helper()
		require.Eventually(t, func() bool {
			service.mu.Lock()
			defer service.mu.Unlock()
			a, ok := service.attempts.Load(id)
			return ok && a.inFlight == nil
		}, time.Second, time.Millisecond)
	}
	p.replies <- result
	waitForRefresh("one")
	require.NotNil(t, layout.Get().Instances[0].Snapshot)
	require.NotNil(t, layout.Get().Instances[1].Snapshot)
	service.Refresh(widget.Interval, "")
	require.Empty(t, p.requests)
	require.Equal(t, "two", setting.NewWoxSetting(store).HomepageWidgetLayout.Get().Instances[1].Snapshot.Stats[0].Value)
	var count int64
	require.NoError(t, db.Model(&database.Oplog{}).Where("key = ?", layout.Key()).Count(&count).Error)
	require.EqualValues(t, 2, count, "only add and resize should produce oplogs")
	service.Observe(false, nil)
	service.Refresh(widget.Manual, "two")
	require.Empty(t, p.requests)
	service.Observe(true, nil)
	o = receive()
	require.Len(t, o.Instances, 1)
	require.Equal(t, "two", o.Instances[0].InstanceId)
	p.replies <- result
	waitForRefresh("two")
	service.Observe(false, nil)
	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.Instances[0].Background = true
		l.Instances[0].UpdatedAt = time.Time{}
		return nil
	}))
	o = receive()
	require.Equal(t, widget.Background, o.Reason)
	require.Len(t, o.Instances, 1)
	require.Equal(t, "one", o.Instances[0].InstanceId)
	service.Observe(true, nil)
	service.Observe(false, nil)
	service.Refresh(widget.Interval, "one")
	require.Empty(t, p.requests)
	p.replies <- widget.GetWidgetSnapshotsResult{}
	require.Eventually(t, func() bool { return service.Failed("one") }, 2*time.Second, time.Millisecond)
	require.Equal(t, "one", service.Layout().Instances[0].Snapshot.Stats[0].Value)
	service.Refresh(widget.Manual, "one")
	receive()
	idle := widget.Snapshot{InstanceId: "one", EmptyState: &widget.EmptyState{Title: "No sensors", Icon: "svg:<svg/>", IconTint: widget.Color{Value: "$textSecondary"}}, Actions: []widget.Action{{Id: "connect", Title: "Connect"}}}
	p.replies <- widget.GetWidgetSnapshotsResult{Snapshots: []widget.Snapshot{idle}}
	require.Eventually(t, func() bool { return !service.Failed("one") && service.Layout().Instances[0].Snapshot.EmptyState != nil }, 2*time.Second, time.Millisecond)
	restored := setting.NewWoxSetting(store).HomepageWidgetLayout.Get().Instances[0].Snapshot
	require.Equal(t, "No sensors", restored.EmptyState.Title)
	require.Equal(t, "svg:<svg/>", restored.EmptyState.Icon)
	require.Equal(t, widget.Color{Value: "$textSecondary"}, restored.EmptyState.IconTint)
	service.Refresh(widget.Manual, "one")
	receive()
	p.replies <- widget.GetWidgetSnapshotsResult{Snapshots: []widget.Snapshot{{InstanceId: "one", Error: "Sensor unavailable"}}}
	require.Eventually(t, func() bool { return service.Failed("one") }, 2*time.Second, time.Millisecond)
	require.Equal(t, "Sensor unavailable", service.LastError("one"))
	require.Equal(t, "connect", service.Layout().Instances[0].Snapshot.Actions[0].Id)
	// A rejected cached action should replace the obsolete control before the next interval.
	service.Observe(true, nil)
	require.Error(t, service.RunAction(t.Context(), "one", "connect"))
	require.Equal(t, widget.Manual, receive().Reason)
	p.replies <- result
	require.Eventually(t, func() bool { return len(service.Layout().Instances[0].Snapshot.Actions) == 0 }, time.Second, time.Millisecond)
	service.Observe(false, nil)
	service.Refresh(widget.Manual, "one")
	receive()
	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.Enabled = false
		l.Instances[0].Settings["sensor"] = "changed"
		return nil
	}))
	p.replies <- result
	service.Refresh(widget.Manual, "one")
	require.Empty(t, p.requests)
	require.Nil(t, service.Layout().Instances[0].Snapshot)
	require.Equal(t, "two", service.Layout().Instances[1].Snapshot.Stats[0].Value)
	// Previewing a disabled strip fetches actual data without turning it back on.
	service.ObservePreview(func() {})
	o = receive()
	require.Equal(t, widget.Open, o.Reason)
	require.False(t, service.Layout().Enabled)
	service.ObservePreview(nil)
	service.Refresh(widget.Interval, "")
	require.Empty(t, p.requests)
}

func TestWidgetRefreshPluginVisibleAndSiblingActions(t *testing.T) {
	db := openProcessPolicyTestDB(t, "visible_refresh.db", &database.WoxSetting{}, &database.Oplog{})
	store := setting.NewWoxSettingStore(db)
	manager := newManager()
	service := manager.Widgets
	layout := setting.NewWoxSetting(store).HomepageWidgetLayout
	service.store = func() widgetLayoutStore { return layout }
	service.desktopStore = nil

	p := &widgetFixture{requests: make(chan widget.GetWidgetSnapshotsOption, 8), replies: make(chan widget.GetWidgetSnapshotsResult, 8)}
	inst := &Instance{
		Plugin:         p,
		IsSystemPlugin: true,
		Metadata: Metadata{
			Id:   "radio",
			Name: "Radio",
			Widgets: []widget.Declaration{
				{Id: "now-playing", Name: "Player", Template: widget.Media},
				{Id: "favorites", Name: "Favorites", Template: widget.List},
			},
		},
	}
	inst.beginInitCycle()
	inst.finishInit(true, nil)
	manager.lifecycle.appendPluginInstance(inst)

	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.Instances = []widget.Instance{
			{Id: "player-card", PluginId: "radio", WidgetId: "now-playing", Width: 6},
			{Id: "fav-card", PluginId: "radio", WidgetId: "favorites", Width: 6},
		}
		return nil
	}))

	// Hidden homepage must ignore RefreshPluginVisible so async audio events never wake hidden plugins.
	service.RefreshPluginVisible("radio")
	require.Empty(t, p.requests)

	receive := func() widget.GetWidgetSnapshotsOption {
		t.Helper()
		select {
		case o := <-p.requests:
			return o
		case <-time.After(2 * time.Second):
			t.Fatal("no widget request")
			return widget.GetWidgetSnapshotsOption{}
		}
	}
	waitIdle := func(id string) {
		t.Helper()
		require.Eventually(t, func() bool {
			service.mu.Lock()
			defer service.mu.Unlock()
			a, ok := service.attempts.Load(id)
			return ok && a.inFlight == nil
		}, time.Second, time.Millisecond)
	}
	reply := widget.GetWidgetSnapshotsResult{
		Snapshots: []widget.Snapshot{
			{InstanceId: "player-card", EmptyState: &widget.EmptyState{Title: "Stopped"}},
			{
				InstanceId: "fav-card",
				Items:      []widget.Item{{Id: "s1", Title: "Jazz FM", ActionId: "play/s1"}},
				Actions:    []widget.Action{{Id: "play/s1", Title: "Play"}},
			},
		},
	}

	service.Observe(true, nil)
	o := receive()
	require.Equal(t, widget.Open, o.Reason)
	require.Len(t, o.Instances, 2)
	p.replies <- reply
	waitIdle("player-card")
	waitIdle("fav-card")

	// While visible, RefreshPluginVisible refreshes every pinned card of that plugin immediately.
	service.RefreshPluginVisible("radio")
	o = receive()
	require.Equal(t, widget.Manual, o.Reason)
	require.Len(t, o.Instances, 2)
	p.replies <- reply
	waitIdle("player-card")
	waitIdle("fav-card")

	// Running an action on one card refreshes sibling cards of the same plugin too.
	_ = service.RunAction(t.Context(), "fav-card", "play/s1")
	o = receive()
	require.Equal(t, widget.Manual, o.Reason)
	require.Len(t, o.Instances, 2)
	p.replies <- reply
	waitIdle("player-card")
	waitIdle("fav-card")
	service.Observe(false, nil)
}

// Auto-page is a presentation setting: changing it persists cleanly without discarding cached snapshots.
func TestWidgetAutoPageEditPreservesSnapshotAndValidates(t *testing.T) {
	db := openProcessPolicyTestDB(t, "autopage.db", &database.WoxSetting{}, &database.Oplog{})
	store := setting.NewWoxSettingStore(db)
	layoutStore := setting.NewWoxSetting(store).HomepageWidgetLayout
	service := newManager().Widgets
	service.store = func() widgetLayoutStore { return layoutStore }
	service.desktopStore = nil

	updatedAt := time.Now().Truncate(time.Second)
	cached := &widget.Snapshot{InstanceId: "news", Items: []widget.Item{{Id: "1", Title: "Headline"}}}
	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.Enabled = true
		l.Instances = []widget.Instance{{
			Id: "news", PluginId: "feed", WidgetId: "news", Width: widget.RowColumns,
			Snapshot: cached, UpdatedAt: updatedAt,
		}}
		return nil
	}))

	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.Instances[0].AutoPage = widget.AutoPage10s
		return nil
	}))
	saved := setting.NewWoxSetting(store).HomepageWidgetLayout.Get()
	require.Len(t, saved.Instances, 1)
	require.Equal(t, widget.AutoPage10s, saved.Instances[0].AutoPage)
	require.NotNil(t, saved.Instances[0].Snapshot)
	require.Equal(t, cached.Items, saved.Instances[0].Snapshot.Items)
	require.True(t, updatedAt.Equal(saved.Instances[0].UpdatedAt))

	require.Error(t, service.Edit(func(l *widget.Layout) error {
		l.Instances[0].AutoPage = widget.AutoPage("99s")
		return nil
	}))
	require.Equal(t, widget.AutoPage10s, service.Layout().Instances[0].AutoPage)
}

// Width changes preserve cached snapshots and trigger a batched resize refresh with updated column widths while visible.
func TestWidgetResizeRefreshesWithUpdatedWidth(t *testing.T) {
	db := openProcessPolicyTestDB(t, "widget-resize.db", &database.WoxSetting{}, &database.Oplog{})
	store := setting.NewWoxSettingStore(db)
	manager := newManager()
	service := manager.Widgets
	layoutStore := setting.NewWoxSetting(store).HomepageWidgetLayout
	service.store = func() widgetLayoutStore { return layoutStore }
	service.desktopStore = nil

	p := &widgetFixture{requests: make(chan widget.GetWidgetSnapshotsOption, 8), replies: make(chan widget.GetWidgetSnapshotsResult, 8)}
	inst := &Instance{
		Plugin:         p,
		IsSystemPlugin: true,
		Metadata: Metadata{
			Id:      "metrics",
			Name:    "Metrics",
			Widgets: []widget.Declaration{{Id: "memory", Name: "Usage", Template: widget.Stats, RefreshIntervalSeconds: 60}},
		},
	}
	inst.beginInitCycle()
	inst.finishInit(true, nil)
	manager.lifecycle.appendPluginInstance(inst)

	receive := func() widget.GetWidgetSnapshotsOption {
		t.Helper()
		select {
		case o := <-p.requests:
			return o
		case <-time.After(2 * time.Second):
			t.Fatal("expected widget request")
			return widget.GetWidgetSnapshotsOption{}
		}
	}
	waitIdle := func(ids ...string) {
		t.Helper()
		require.Eventually(t, func() bool {
			service.mu.Lock()
			defer service.mu.Unlock()
			for _, id := range ids {
				if a, ok := service.attempts.Load(id); ok && a.inFlight != nil {
					return false
				}
			}
			return true
		}, time.Second, time.Millisecond)
	}
	replyAll := func(o widget.GetWidgetSnapshotsOption) {
		res := widget.GetWidgetSnapshotsResult{}
		for _, r := range o.Instances {
			res.Snapshots = append(res.Snapshots, widget.Snapshot{InstanceId: r.InstanceId, Stats: []widget.Metric{{Value: fmt.Sprintf("w=%d", r.Width)}}})
		}
		p.replies <- res
	}

	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.Enabled = true
		l.Instances = []widget.Instance{
			{Id: "left", PluginId: "metrics", WidgetId: "memory", Width: 6},
			{Id: "right", PluginId: "metrics", WidgetId: "memory", Width: 6},
		}
		return nil
	}))
	service.Observe(true, nil)

	openReq := receive()
	require.Equal(t, widget.Open, openReq.Reason)
	require.Len(t, openReq.Instances, 2)
	require.Equal(t, 6, openReq.Instances[0].Width)
	require.Equal(t, 6, openReq.Instances[1].Width)
	replyAll(openReq)
	waitIdle("left", "right")

	// Pure same-row reorder with unchanged widths does not request a refresh.
	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.Place("right", "left", false)
		return nil
	}))
	require.Empty(t, p.requests)

	// Moving a divider preserves existing snapshots and batches one Resize refresh with updated widths.
	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.MoveDivider(0, 2)
		return nil
	}))
	require.NotNil(t, service.Layout().Instances[0].Snapshot)
	require.NotNil(t, service.Layout().Instances[1].Snapshot)
	resizeReq := receive()
	require.Equal(t, widget.Resize, resizeReq.Reason)
	require.Len(t, resizeReq.Instances, 2)
	require.Equal(t, 8, resizeReq.Instances[0].Width)
	require.Equal(t, 4, resizeReq.Instances[1].Width)
	replyAll(resizeReq)
	waitIdle("left", "right")
	require.Equal(t, "w=8", service.Layout().Instances[0].Snapshot.Stats[0].Value)
	require.Equal(t, "w=4", service.Layout().Instances[1].Snapshot.Stats[0].Value)

	// Resizing while hidden does not wake providers.
	service.Observe(false, nil)
	require.NoError(t, service.Edit(func(l *widget.Layout) error {
		l.MoveDivider(0, -2)
		return nil
	}))
	require.Empty(t, p.requests)
}
