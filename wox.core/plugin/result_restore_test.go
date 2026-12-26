package plugin

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type dynamicSnapshotTestUI struct {
	resultSessionUI
	mu      sync.Mutex
	updated []UpdatableResult
	removed []RemoveResultOption
}

func (u *dynamicSnapshotTestUI) UpdateResult(_ context.Context, result interface{}) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if res, ok := result.(UpdatableResult); ok {
		u.updated = append(u.updated, res)
	}
	return true
}

func (u *dynamicSnapshotTestUI) RemoveResult(_ context.Context, option interface{}) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if opt, ok := option.(RemoveResultOption); ok {
		u.removed = append(u.removed, opt)
	}
	return true
}

func TestTryClaimDynamicRefreshThrottling(t *testing.T) {
	m := newManager()
	t0 := time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)

	require.True(t, m.tryClaimDynamicRefresh("h1", t0))
	require.False(t, m.tryClaimDynamicRefresh("h1", t0.Add(20*time.Second)), "in-flight refresh must block overlapping claims")
	m.finishSnapshotRefreshSuccess("h1", t0.Add(100*time.Millisecond))

	require.False(t, m.tryClaimDynamicRefresh("h1", t0.Add(5*time.Second)), "cooldown must block rapid re-open")
	require.True(t, m.tryClaimDynamicRefresh("h1", t0.Add(dynamicSnapshotRefreshCooldown+time.Second)))

	m.finishSnapshotRefreshFailure("h1", t0.Add(20*time.Second), errors.New("network"))
	require.True(t, m.tryClaimDynamicRefresh("h1", t0.Add(21*time.Second)), "failed refresh should retry on next open without waiting for cooldown")
}

func TestHomepageRestoresSavedTailsAndActionsOfflineWhenStopped(t *testing.T) {
	ctx := t.Context()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "homepage.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.HomepageRecord{}))

	homepage := setting.NewHomepageManager(db)
	item := setting.HomepageItem{Hash: "aapl", PluginID: "stock", IdentityKey: "AAPL", Title: "Apple Inc."}
	for range 3 {
		require.NoError(t, homepage.RecordHomepageItem(ctx, item))
	}
	items, err := homepage.GetHomepageItems(ctx, 10)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Empty(t, staticSnapshotPlaceholder(ctx, items[0]).Tails)

	width, height := 80.0, 20.0
	price := QueryResultTail{
		Type:        QueryResultTailTypeImage,
		Image:       common.NewWoxImageSvg(`<svg xmlns="http://www.w3.org/2000/svg"><text>347.00</text></svg>`),
		ImageWidth:  &width,
		ImageHeight: &height,
		Tooltip:     "347.00",
	}
	livePrice := price
	livePrice.Id = "row-local-id"
	livePrice.ContextData = map[string]string{"code": "AAPL"}
	gain := NewQueryResultTailTextWithCategory("+0.33%", QueryResultTailTextCategorySuccess)
	item.TailsJSON = encodeSnapshotTails(ctx, []QueryResultTail{livePrice, gain, pinnedInQueryTail(ctx)})
	item.ActionsJSON = encodeSnapshotActions(ctx, []QueryResultAction{
		{Id: "open", Name: "Open Quote", Hotkey: "enter", IsDefault: true},
		{Id: "copy", Name: "Copy Symbol", Hotkey: "ctrl+c"},
		{Id: "sys", Name: "Pinned System Action", IsSystemAction: true},
	})
	require.NoError(t, homepage.UpdateHomepageSnapshot(ctx, item))

	items, err = homepage.GetHomepageItems(ctx, 10)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, 3, items[0].UseCount)
	require.False(t, items[0].SnapshotSavedAt.IsZero())

	manager := &Manager{}
	instance := &Instance{process: newProcessLifecycle("stock")}
	instance.process.manualStop.Store(true)
	result := manager.restoreHomepageOrAliasItem(ctx, instance, items[0], QueryEnv{})
	require.NotNil(t, result)
	require.True(t, result.isSnapshotPlaceholder)
	require.Equal(t, []QueryResultTail{price, gain}, result.Tails)
	require.Len(t, result.Actions, 2)
	require.Equal(t, "Open Quote", result.Actions[0].Name)
	require.Equal(t, "Copy Symbol", result.Actions[1].Name)
	require.Equal(t, "ctrl+c", result.Actions[1].Hotkey)
	require.True(t, result.Actions[0].deferredRestore)
	require.True(t, result.Actions[1].deferredRestore)
}

func TestDynamicSnapshotRefreshUpdatesRowAndSnapshot(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	ui := &dynamicSnapshotTestUI{}
	manager.AttachUI(ui)
	t.Cleanup(func() { manager.AttachUI(nil) })

	db := database.GetDB()
	require.NoError(t, db.AutoMigrate(&database.HomepageRecord{}))
	homepageMgr := setting.NewHomepageManager(db)
	require.NoError(t, homepageMgr.RecordHomepageItem(t.Context(), setting.HomepageItem{
		Hash:        "home-dyn-1",
		PluginID:    "dyn-wasm",
		IdentityKey: "weather-sf",
		Title:       "Old Title",
		SubTitle:    "Old Sub",
		Icon:        common.NewWoxImageEmoji("🌤️"),
		IsDynamic:   true,
	}))
	// Bump use_count to 3 so GetHomepageItems returns it.
	require.NoError(t, db.Model(&database.HomepageRecord{}).Where("hash = ?", "home-dyn-1").Update("use_count", 3).Error)

	host := &lifecycleTestHost{implementation: inProcessDynamicFixture{
		res: &QueryResult{
			IdentityKey: "weather-sf",
			Title:       "Live 24°C",
			SubTitle:    "Sunny",
			Icon:        common.NewWoxImageEmoji("☀️"),
			Tails:       NewQueryResultTailTexts("24°C"),
			Restore:     &QueryResultRestore{Data: map[string]string{"city": "sf"}, Dynamic: true},
			Actions:     []QueryResultAction{{Id: "open", Name: "Open Forecast", IsDefault: true}},
		},
	}}
	inst := &Instance{
		Metadata: Metadata{
			Id:      "dyn-wasm",
			Name:    common.I18nString("Dyn"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
		},
		Host:    host,
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "dyn-wasm"), "disabled", false)},
		process: newProcessLifecycle("dyn-wasm"),
	}
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		_ = db.Where("hash = ?", "home-dyn-1").Delete(&database.HomepageRecord{}).Error
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	q := Query{Id: "q-dyn", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	manager.resultStore.startQuery(t.Context(), q)

	savedAt := time.Now().Add(-10 * time.Minute)
	item := setting.HomepageItem{
		Hash:            "home-dyn-1",
		PluginID:        "dyn-wasm",
		IdentityKey:     "weather-sf",
		Title:           "Old Title",
		IsDynamic:       true,
		SnapshotSavedAt: savedAt,
	}
	placeholder := staticSnapshotPlaceholder(t.Context(), item)
	polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, "home-dyn-1", aliasMatchNone)
	require.Empty(t, polished.TitleTags, "pending dynamic row only shows Expired when refresh fails, stops, or goes offline")

	manager.finishSnapshotRefreshFailure(item.Hash, time.Now(), errors.New("network error"))
	failedPolished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, "home-dyn-1", aliasMatchNone)
	require.Len(t, failedPolished.TitleTags, 1)
	require.Equal(t, QueryResultTitleTagKindSnapshot, failedPolished.TitleTags[0].Kind)
	require.Equal(t, "Expired", failedPolished.TitleTags[0].Text)
	require.Equal(t, savedAt, failedPolished.TitleTags[0].TooltipSavedAt)

	manager.refreshDynamicSnapshotGroup(t.Context(), inst, []pendingSnapshotRefresh{{
		resultID:       polished.Id,
		pluginInstance: inst,
		item:           item,
		query:          q,
	}})

	ui.mu.Lock()
	require.NotEmpty(t, ui.updated)
	lastUpdate := ui.updated[len(ui.updated)-1]
	require.Equal(t, "Live 24°C", *lastUpdate.Title)
	require.Equal(t, "Sunny", *lastUpdate.SubTitle)
	require.NotNil(t, lastUpdate.TitleTags)
	require.Empty(t, *lastUpdate.TitleTags)
	ui.mu.Unlock()

	var rec database.HomepageRecord
	require.NoError(t, db.Where("hash = ?", "home-dyn-1").First(&rec).Error)
	require.Equal(t, "Live 24°C", rec.Title)
	require.Equal(t, "Sunny", rec.SubTitle)
	require.Equal(t, encodeSnapshotTails(t.Context(), NewQueryResultTailTexts("24°C")), rec.TailsJSON)
	require.Contains(t, rec.ActionsJSON, "Open Forecast")
	require.True(t, rec.IsDynamic)
	require.Equal(t, 3, rec.UseCount)
}

type inProcessDynamicFixture struct {
	lifecycleTestPlugin
	res *QueryResult
	err error
}

func (f inProcessDynamicFixture) RestoreQueryResult(_ context.Context, _ RestoreQueryResultRequest) (*QueryResult, error) {
	return f.res, f.err
}

func TestDynamicSnapshotRefreshRemovesNilItem(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	ui := &dynamicSnapshotTestUI{}
	manager.AttachUI(ui)
	t.Cleanup(func() { manager.AttachUI(nil) })

	db := database.GetDB()
	require.NoError(t, db.AutoMigrate(&database.HomepageRecord{}))
	homepageMgr := setting.NewHomepageManager(db)
	require.NoError(t, homepageMgr.RecordHomepageItem(t.Context(), setting.HomepageItem{
		Hash:      "home-nil-1",
		PluginID:  "nil-wasm",
		Title:     "Gone",
		IsDynamic: true,
	}))

	host := &lifecycleTestHost{implementation: inProcessDynamicFixture{res: nil, err: nil}}
	inst := &Instance{
		Metadata: Metadata{
			Id:      "nil-wasm",
			Name:    common.I18nString("Nil"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
		},
		Host:    host,
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "nil-wasm"), "disabled", false)},
		process: newProcessLifecycle("nil-wasm"),
	}
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		_ = db.Where("hash = ?", "home-nil-1").Delete(&database.HomepageRecord{}).Error
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	q := Query{Id: "q-nil", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	manager.resultStore.startQuery(t.Context(), q)
	item := setting.HomepageItem{Hash: "home-nil-1", PluginID: "nil-wasm", Title: "Gone", IsDynamic: true}
	placeholder := staticSnapshotPlaceholder(t.Context(), item)
	polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, "home-nil-1", aliasMatchNone)

	manager.refreshDynamicSnapshotGroup(t.Context(), inst, []pendingSnapshotRefresh{{
		resultID:       polished.Id,
		pluginInstance: inst,
		item:           item,
		query:          q,
	}})

	ui.mu.Lock()
	require.Len(t, ui.removed, 1)
	require.Equal(t, polished.Id, ui.removed[0].ResultId)
	ui.mu.Unlock()

	var count int64
	require.NoError(t, db.Model(&database.HomepageRecord{}).Where("hash = ?", "home-nil-1").Count(&count).Error)
	require.Zero(t, count)
}

func TestStaticExternalSnapshotNoExpiredTagAndWakesOnAction(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()

	db := database.GetDB()
	pluginImpl := &restartableRestorePlugin{}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: pluginImpl} })
	t.Cleanup(func() { pool.Stop(t.Context()) })

	inst := &Instance{
		Metadata: Metadata{
			Id:      "static-restore",
			Name:    common.I18nString("StaticRestore"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
		},
		Host:    &dedicatedHost{ProcessPool: pool, id: "static-restore"},
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "static-restore"), "disabled", false)},
		process: newProcessLifecycle("static-restore"),
	}
	inst.API = NewAPI(inst)
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})
	require.True(t, inst.canRestoreQueryResult())

	q := Query{Id: "q-static", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	manager.resultStore.startQuery(t.Context(), q)
	item := setting.HomepageItem{
		Hash:        "h-static",
		PluginID:    "static-restore",
		IdentityKey: "doc-1",
		Title:       "Snapshot Title",
		ActionsJSON: encodeSnapshotActions(t.Context(), []QueryResultAction{
			{Id: "act-cached", Name: "Refresh Quote", Type: QueryResultActionTypeExecute, IsDefault: true},
		}),
	}

	placeholder := manager.restoreHomepageOrAliasItem(t.Context(), inst, item, q.Env)
	require.NotNil(t, placeholder)
	require.True(t, placeholder.isSnapshotPlaceholder)
	require.Equal(t, 0, pluginImpl.restoreCount, "static snapshot must not wake plugin process on open")

	polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, item.Hash, aliasMatchNone)
	require.Empty(t, polished.TitleTags, "non-dynamic external result must not show Expired badge")
	require.Equal(t, "Refresh Quote", polished.Actions[0].Name)

	// Executing the cached action wakes the sleeping process and invokes RestoreQueryResult.
	require.NoError(t, manager.ExecuteAction(t.Context(), q.SessionId, q.Id, polished.Id, polished.Actions[0].Id))
	require.Equal(t, 1, pluginImpl.restoreCount)
	require.Equal(t, []string{"proxy:act-gen-1"}, pluginImpl.executed)
}

type restartableRestorePlugin struct {
	lifecycleManifestFixture
	restoreCount int
	executed     []string
}

func (p *restartableRestorePlugin) CreateActionProxy(actionId string) func(context.Context, ActionContext) {
	return func(_ context.Context, _ ActionContext) {
		p.executed = append(p.executed, fmt.Sprintf("proxy:%s", actionId))
	}
}

func (p *restartableRestorePlugin) RestoreQueryResult(_ context.Context, req RestoreQueryResultRequest) (*QueryResult, error) {
	p.restoreCount++
	gen := p.restoreCount
	return &QueryResult{
		IdentityKey: req.IdentityKey,
		Title:       req.Title,
		Restore:     &QueryResultRestore{Data: req.Data},
		Actions: []QueryResultAction{
			{
				Id:        fmt.Sprintf("act-gen-%d", gen),
				Name:      "Refresh Quote",
				Type:      QueryResultActionTypeExecute,
				IsDefault: true,
			},
			{
				Id:   fmt.Sprintf("sec-gen-%d", gen),
				Name: "Copy Quote",
				Type: QueryResultActionTypeExecute,
			},
		},
	}, nil
}

func TestPrepareCachedActionReRestoresOfflineSnapshotAction(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	db := database.GetDB()
	pluginImpl := &restartableRestorePlugin{}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: pluginImpl} })
	t.Cleanup(func() { pool.Stop(t.Context()) })

	inst := &Instance{
		Metadata: Metadata{
			Id:      "re-restore-home",
			Name:    common.I18nString("ReRestore"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
		},
		Host:    &dedicatedHost{ProcessPool: pool, id: "re-restore-home"},
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "re-restore-home"), "disabled", false)},
		process: newProcessLifecycle("re-restore-home"),
	}
	inst.API = NewAPI(inst)
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	q := Query{Id: "q-rerestore", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	manager.resultStore.startQuery(t.Context(), q)
	item := setting.HomepageItem{Hash: "h-aapl", PluginID: "re-restore-home", IdentityKey: "AAPL", Title: "Apple Inc."}
	placeholder := manager.restoreHomepageOrAliasItem(t.Context(), inst, item, q.Env)
	polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, item.Hash, aliasMatchNone)

	// Expand the row once (simulating dynamic refresh or Action Panel open).
	expanded, _, err := manager.ResolveDefaultAction(t.Context(), q.SessionId, q.Id, polished.Id)
	require.NoError(t, err)
	var oldSecondaryID string
	for _, act := range expanded.Actions {
		if act.Name == "Copy Quote" {
			oldSecondaryID = act.Id
			break
		}
	}
	require.NotEmpty(t, oldSecondaryID)

	// Simulate idle exit of the plugin process while the row remains displayed.
	manager.lifecycle.deactivatePlugin(t.Context(), inst)
	require.False(t, inst.Host.IsStarted(t.Context()))

	// Executing the previously expanded secondary action transparently wakes, re-restores by Name+Type, and runs it.
	require.NoError(t, manager.ExecuteAction(t.Context(), q.SessionId, q.Id, polished.Id, oldSecondaryID))
	require.Equal(t, 2, pluginImpl.restoreCount)
	require.Equal(t, []string{"proxy:sec-gen-2"}, pluginImpl.executed)
}

func TestSnapshotExpiredReasonTooltips(t *testing.T) {
	ctx := t.Context()
	m := newManager()
	inst := &Instance{
		Metadata: Metadata{Id: "exp-wasm", Runtime: string(PLUGIN_RUNTIME_WASM)},
		process:  newProcessLifecycle("exp-wasm"),
	}
	savedAt := time.Now().Add(-time.Minute)
	dynamicItem := setting.HomepageItem{Hash: "h-exp", PluginID: "exp-wasm", Title: "Quote", IsDynamic: true, SnapshotSavedAt: savedAt}
	staticItem := setting.HomepageItem{Hash: "h-static-only", PluginID: "exp-wasm", Title: "Static", IsDynamic: false, SnapshotSavedAt: savedAt}

	q := Query{Id: "q-exp", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	m.resultStore.startQuery(ctx, q)

	// Static items never show Expired badge even if stopped or after failure state on another item.
	staticPolished := m.polishResultWithSource(ctx, inst, q, QueryLayout{}, *staticSnapshotPlaceholder(ctx, staticItem), staticItem.Hash, aliasMatchNone)
	require.Empty(t, staticPolished.TitleTags)

	// 1. Dynamic item without failure / stop / offline starts without Expired while async refresh runs.
	polished := m.polishResultWithSource(ctx, inst, q, QueryLayout{}, *staticSnapshotPlaceholder(ctx, dynamicItem), dynamicItem.Hash, aliasMatchNone)
	require.Empty(t, polished.TitleTags)

	// 2. Refresh failure reason.
	m.finishSnapshotRefreshFailure(dynamicItem.Hash, time.Now(), errors.New("network error"))
	polished = m.polishResultWithSource(ctx, inst, q, QueryLayout{}, *staticSnapshotPlaceholder(ctx, dynamicItem), dynamicItem.Hash, aliasMatchNone)
	require.Len(t, polished.TitleTags, 1)
	require.Equal(t, "Expired", polished.TitleTags[0].Text)

	// 3. Manual stop takes precedence over failure.
	inst.process.manualStop.Store(true)
	polished = m.polishResultWithSource(ctx, inst, q, QueryLayout{}, *staticSnapshotPlaceholder(ctx, dynamicItem), dynamicItem.Hash, aliasMatchNone)
	require.Len(t, polished.TitleTags, 1)
	require.Contains(t, polished.TitleTags[0].Tooltip, "stopped manually")

	// 4. Crash-loop suspension takes precedence over manual stop.
	inst.process.suspended.Store(true)
	polished = m.polishResultWithSource(ctx, inst, q, QueryLayout{}, *staticSnapshotPlaceholder(ctx, dynamicItem), dynamicItem.Hash, aliasMatchNone)
	require.Len(t, polished.TitleTags, 1)
	require.Contains(t, polished.TitleTags[0].Tooltip, "suspended after repeated crashes")

	// Static items stay untagged even when plugin is suspended.
	staticPolished = m.polishResultWithSource(ctx, inst, q, QueryLayout{}, *staticSnapshotPlaceholder(ctx, staticItem), staticItem.Hash, aliasMatchNone)
	require.Empty(t, staticPolished.TitleTags)
}

func TestSaveHomepageSnapshotUpdatesTimestampActionsAndDynamic(t *testing.T) {
	initPluginManagerLoadTest(t)
	ctx := t.Context()
	db := database.GetDB()
	require.NoError(t, db.AutoMigrate(&database.HomepageRecord{}))

	oldTime := time.Now().Add(-15 * time.Minute)
	require.NoError(t, db.Create(&database.HomepageRecord{
		Hash:      "home-unchanged-1",
		PluginID:  "stock",
		Title:     "Apple Inc.",
		SubTitle:  "AAPL",
		Icon:      `{"ImageType":"emoji","ImageData":"🍎"}`,
		UseCount:  3,
		CreatedAt: oldTime,
		UpdatedAt: oldTime,
	}).Error)
	t.Cleanup(func() {
		_ = db.Where("hash = ?", "home-unchanged-1").Delete(&database.HomepageRecord{}).Error
	})

	item := setting.HomepageItem{
		Hash:     "home-unchanged-1",
		PluginID: "stock",
		Title:    "Apple Inc.",
		SubTitle: "AAPL",
		Icon:     common.NewWoxImageEmoji("🍎"),
	}
	saveHomepageSnapshot(ctx, item, QueryResult{
		IdentityKey: "stock-aapl",
		Title:       item.Title,
		SubTitle:    item.SubTitle,
		Icon:        item.Icon,
		Restore:     &QueryResultRestore{Data: map[string]string{"code": "AAPL"}, Dynamic: true},
		Actions:     []QueryResultAction{{Id: "open", Name: "Open Quote", IsDefault: true}},
	})

	var rec database.HomepageRecord
	require.NoError(t, db.Where("hash = ?", "home-unchanged-1").First(&rec).Error)
	require.True(t, rec.UpdatedAt.After(oldTime.Add(10*time.Minute)), "expected UpdatedAt to advance even when presentation fields are unchanged")
	require.Equal(t, "stock-aapl", rec.IdentityKey)
	require.True(t, rec.IsDynamic)
	require.Contains(t, rec.ActionsJSON, "Open Quote")
}

type backgroundSnapshotTestPlugin struct {
	lifecycleManifestFixture
	mu        sync.Mutex
	calls     []string
	fail      bool
	initCount atomic.Int32
}

func (p *backgroundSnapshotTestPlugin) Init(_ context.Context, _ InitParams) {
	p.initCount.Add(1)
}

func (p *backgroundSnapshotTestPlugin) RestoreQueryResult(_ context.Context, req RestoreQueryResultRequest) (*QueryResult, error) {
	p.mu.Lock()
	p.calls = append(p.calls, req.Data["code"])
	fail := p.fail
	p.mu.Unlock()
	if fail {
		return nil, errors.New("upstream error")
	}
	if req.Data["code"] == "DEL" {
		return nil, nil
	}
	return &QueryResult{
		IdentityKey: req.IdentityKey,
		Title:       req.Title + " Live",
		SubTitle:    req.SubTitle,
		Icon:        req.Icon,
		Restore:     &QueryResultRestore{Data: req.Data, Dynamic: true},
		Actions:     []QueryResultAction{{Id: "open", Name: "Open", IsDefault: true}},
	}, nil
}

func TestOnOpenDynamicRefreshGroupsRetiresPluginAndRetainsOnError(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	ui := &dynamicSnapshotTestUI{}
	manager.AttachUI(ui)
	t.Cleanup(func() { manager.AttachUI(nil) })

	db := database.GetDB()
	require.NoError(t, db.AutoMigrate(&database.HomepageRecord{}))
	staleAt := time.Now().Add(-5 * time.Minute)
	records := []database.HomepageRecord{
		{Hash: "bg-aapl", PluginID: "bg-stock", IdentityKey: "AAPL", Title: "Apple", SubTitle: "AAPL", Icon: `{"ImageType":"emoji","ImageData":"🍎"}`, ContextData: `{"code":"AAPL"}`, IsDynamic: true, UseCount: 5, LastUsed: 100, CreatedAt: staleAt, UpdatedAt: staleAt},
		{Hash: "bg-msft", PluginID: "bg-stock", IdentityKey: "MSFT", Title: "Microsoft", SubTitle: "MSFT", Icon: `{"ImageType":"emoji","ImageData":"🪟"}`, ContextData: `{"code":"MSFT"}`, IsDynamic: true, UseCount: 4, LastUsed: 90, CreatedAt: staleAt, UpdatedAt: staleAt},
		{Hash: "bg-del", PluginID: "bg-stock", IdentityKey: "DEL", Title: "Delisted", SubTitle: "DEL", Icon: `{"ImageType":"emoji","ImageData":"❌"}`, ContextData: `{"code":"DEL"}`, IsDynamic: true, UseCount: 3, LastUsed: 80, CreatedAt: staleAt, UpdatedAt: staleAt},
	}
	for _, r := range records {
		require.NoError(t, db.Create(&r).Error)
	}
	t.Cleanup(func() {
		for _, r := range records {
			_ = db.Where("hash = ?", r.Hash).Delete(&database.HomepageRecord{}).Error
			manager.ensureSnapshotRefreshStates().Delete(r.Hash)
		}
	})

	pluginImpl := &backgroundSnapshotTestPlugin{}
	pool := NewProcessPool(func() Host {
		return &lifecycleTestHost{implementation: pluginImpl}
	})
	pool.disableStandby = true
	t.Cleanup(func() { pool.Stop(t.Context()) })

	inst := &Instance{
		Metadata: Metadata{
			Id:      "bg-stock",
			Name:    common.I18nString("BGStock"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
		},
		Host:    &dedicatedHost{ProcessPool: pool, id: "bg-stock"},
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "bg-stock"), "disabled", false)},
		process: newProcessLifecycle("bg-stock"),
	}
	inst.API = NewAPI(inst)
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	q := Query{Id: "q-group", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	manager.resultStore.startQuery(t.Context(), q)

	var pending []pendingSnapshotRefresh
	items, err := setting.GetSettingManager().GetHomepageItems(t.Context(), 10)
	require.NoError(t, err)
	for _, item := range items {
		if item.PluginID != "bg-stock" {
			continue
		}
		placeholder := staticSnapshotPlaceholder(t.Context(), item)
		polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, item.Hash, aliasMatchNone)
		require.True(t, isDynamicSnapshotRefreshEligible(inst, item))
		pending = append(pending, pendingSnapshotRefresh{
			resultID:       polished.Id,
			pluginInstance: inst,
			item:           item,
			query:          q,
		})
	}
	require.Len(t, pending, 3)

	t.Cleanup(manager.waitDynamicSnapshotRefreshes)
	manager.scheduleDynamicSnapshotRefreshes(pending)

	require.Eventually(t, func() bool {
		var aapl database.HomepageRecord
		if err := db.Where("hash = ?", "bg-aapl").First(&aapl).Error; err != nil {
			return false
		}
		var delCount int64
		_ = db.Model(&database.HomepageRecord{}).Where("hash = ?", "bg-del").Count(&delCount).Error
		return aapl.Title == "Apple Live" && delCount == 0 && !inst.Host.IsStarted(t.Context())
	}, 5*time.Second, 20*time.Millisecond)
	manager.waitDynamicSnapshotRefreshes()

	require.Equal(t, int32(1), pluginImpl.initCount.Load(), "multiple dynamic items for one plugin should share a single process wake")
	pluginImpl.mu.Lock()
	require.ElementsMatch(t, []string{"AAPL", "MSFT", "DEL"}, pluginImpl.calls)
	pluginImpl.mu.Unlock()

	var msft database.HomepageRecord
	require.NoError(t, db.Where("hash = ?", "bg-msft").First(&msft).Error)
	require.Equal(t, "Microsoft Live", msft.Title)

	// Restore failure must retain the homepage item and record failure state without deleting.
	pluginImpl.mu.Lock()
	pluginImpl.fail = true
	pluginImpl.mu.Unlock()
	manager.ensureSnapshotRefreshStates().Delete("bg-aapl")
	manager.refreshDynamicSnapshotGroup(t.Context(), inst, []pendingSnapshotRefresh{{
		resultID:       pending[0].resultID,
		pluginInstance: inst,
		query:          q,
		item: setting.HomepageItem{
			Hash: "bg-aapl", PluginID: "bg-stock", IdentityKey: "AAPL", Title: "Apple Live", IsDynamic: true,
			ContextData: common.ContextData{"code": "AAPL"},
		},
	}})
	state, ok := manager.ensureSnapshotRefreshStates().Load("bg-aapl")
	require.True(t, ok)
	require.Equal(t, 1, state.consecutiveFailures)
	require.NotEmpty(t, state.lastError)
	var aaplCount int64
	require.NoError(t, db.Model(&database.HomepageRecord{}).Where("hash = ?", "bg-aapl").Count(&aaplCount).Error)
	require.Equal(t, int64(1), aaplCount)
}

type inProcessQueryResultRestorerPlugin struct {
	lifecycleTestPlugin
	restoredTitles []string
}

func (p *inProcessQueryResultRestorerPlugin) RestoreQueryResult(_ context.Context, req RestoreQueryResultRequest) (*QueryResult, error) {
	p.restoredTitles = append(p.restoredTitles, req.Title)
	return &QueryResult{
		Title:       "restored:" + req.Title,
		IdentityKey: req.IdentityKey,
		Restore:     &QueryResultRestore{Data: req.Data},
		Actions: []QueryResultAction{{
			Id:        "run",
			Name:      "Run",
			IsDefault: true,
			Action:    func(context.Context, ActionContext) {},
		}},
	}, nil
}

func TestResultRestorePolicyHomepageVsResultBindingsAndAliases(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()

	sysImpl := &inProcessQueryResultRestorerPlugin{}
	sysInst := &Instance{
		Metadata: Metadata{Id: "inproc-sys", Runtime: string(PLUGIN_RUNTIME_GO)},
		Setting:  &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), "inproc-sys"), "disabled", false)},
	}
	sysInst.setImplementation(sysImpl)
	require.True(t, manager.lifecycle.appendPluginInstance(sysInst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == sysInst })
	})

	require.True(t, sysInst.canRestoreQueryResult())
	require.True(t, isResultRestorable(sysInst, QueryResult{Title: "Item", Restore: &QueryResultRestore{}}))
	require.False(t, isResultRestorable(sysInst, QueryResult{Title: "Ephemeral"}))

	var savedBindings []setting.ResultBinding
	prevCurrentBindings := currentResultBindingsForTest
	prevApplyBindings := manager.applyResultBindings
	currentResultBindingsForTest = func() []setting.ResultBinding { return setting.CloneResultBindings(savedBindings) }
	manager.applyResultBindings = func(_ context.Context, bindings []setting.ResultBinding) error {
		savedBindings = setting.CloneResultBindings(bindings)
		return nil
	}
	t.Cleanup(func() {
		currentResultBindingsForTest = prevCurrentBindings
		manager.applyResultBindings = prevApplyBindings
	})

	// ExcludeFromHomepage still supports Result Bindings (hotkey/alias) while skipping Homepage.
	excludedRes := QueryResult{
		IdentityKey: "transient-action",
		Title:       "Paste Here",
		Restore:     &QueryResultRestore{Data: map[string]string{"v": "1"}, ExcludeFromHomepage: true},
		Actions:     []QueryResultAction{{Id: "paste", Name: "Paste", IsDefault: true, Action: func(context.Context, ActionContext) {}}},
	}
	require.True(t, isResultRestorable(sysInst, excludedRes))
	require.False(t, canShowOnHomepage(sysInst, excludedRes))
	require.True(t, canBindResultHotkey(sysInst, excludedRes))
	excludedHash := resolveResultSourceHash(sysInst, Query{}, excludedRes, "")
	manager.submitResultBindingField(t.Context(), sysInst, excludedRes, excludedHash, resultBindingFormAliasKey, "pastehere", "")
	require.Len(t, savedBindings, 1)
	require.Equal(t, "transient-action", savedBindings[0].IdentityKey)
	require.Contains(t, savedBindings[0].ActionsJSON, "Paste")

	// External alias restores completely offline from ActionsJSON without waking the sleeping plugin.
	extPlugin := &restartableRestorePlugin{}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: extPlugin} })
	t.Cleanup(func() { pool.Stop(t.Context()) })
	extInst := &Instance{
		Metadata: Metadata{Id: "ext-alias", Name: common.I18nString("ExtAlias"), Runtime: string(PLUGIN_RUNTIME_NODEJS)},
		Host:     &dedicatedHost{ProcessPool: pool, id: "ext-alias"},
		Setting:  &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), "ext-alias"), "disabled", false)},
		process:  newProcessLifecycle("ext-alias"),
	}
	extInst.API = NewAPI(extInst)
	require.True(t, manager.lifecycle.appendPluginInstance(extInst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == extInst })
	})

	extResult := QueryResult{
		IdentityKey: "ext-doc-1",
		Title:       "Design Doc",
		SubTitle:    "Offline Alias",
		Restore:     &QueryResultRestore{Data: map[string]string{"doc": "1"}},
		Actions:     []QueryResultAction{{Id: "open", Name: "Open Design Doc", IsDefault: true}},
	}
	extHash := resolveResultSourceHash(extInst, Query{}, extResult, "")
	manager.submitResultBindingField(t.Context(), extInst, extResult, extHash, resultBindingFormAliasKey, "designdoc", "")
	require.Len(t, savedBindings, 2)
	require.Equal(t, "ext-doc-1", savedBindings[1].IdentityKey)
	require.Contains(t, savedBindings[1].ActionsJSON, "Open Design Doc")

	aliasQuery := Query{Id: "q-alias", SessionId: "main", Type: QueryTypeInput, Search: "designdoc", RawQuery: "designdoc"}
	manager.resultStore.startQuery(t.Context(), aliasQuery)
	aliases := manager.restoreResultAliases(t.Context(), aliasQuery)
	require.Len(t, aliases.Results, 1)
	require.Equal(t, 0, extPlugin.restoreCount, "static result alias must restore offline without waking plugin")
	require.Equal(t, "Design Doc", aliases.Results[0].Title)
	require.Equal(t, "Open Design Doc", aliases.Results[0].Actions[0].Name)
	require.True(t, aliases.Results[0].Actions[0].deferredRestore)

	// Legacy MetadataFeatureMRU + OnMRURestore remains supported as backward compatibility.
	legacyInst := &Instance{
		Metadata: Metadata{Id: "legacy-mru", Features: []MetadataFeature{{Name: MetadataFeatureMRU}}},
		Setting:  &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), "legacy-mru"), "disabled", false)},
	}
	legacyInst.MRURestoreCallbacks = []func(context.Context, MRUData) (*QueryResult, error){
		func(_ context.Context, mruData MRUData) (*QueryResult, error) {
			return &QueryResult{
				Title:   "legacy:" + mruData.Title,
				Actions: []QueryResultAction{{Name: "Run", IsDefault: true}},
			}, nil
		},
	}
	require.True(t, isResultRestorable(legacyInst, QueryResult{Title: "Legacy Row"}))
	restored := manager.restoreHomepageOrAliasItem(t.Context(), legacyInst, setting.HomepageItem{PluginID: "legacy-mru", Title: "Item"}, QueryEnv{})
	require.NotNil(t, restored)
	require.Equal(t, "legacy:Item", restored.Title)
}

func TestAddToAndRemoveFromHomepageSystemActions(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	ui := &dynamicSnapshotTestUI{}
	manager.AttachUI(ui)
	t.Cleanup(func() { manager.AttachUI(nil) })

	db := database.GetDB()
	require.NoError(t, db.AutoMigrate(&database.HomepageRecord{}))

	sysImpl := &inProcessQueryResultRestorerPlugin{}
	inst := &Instance{
		Metadata: Metadata{Id: "homepage-toggle-sys", Name: common.I18nString("HomeToggle"), Runtime: string(PLUGIN_RUNTIME_GO)},
		Setting:  &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "homepage-toggle-sys"), "disabled", false)},
	}
	inst.setImplementation(sysImpl)
	inst.API = NewAPI(inst)
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		_ = db.Where("plugin_id = ?", inst.Metadata.Id).Delete(&database.HomepageRecord{}).Error
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	q := Query{Id: "q-home-toggle", SessionId: "main", Type: QueryTypeInput, Search: "item", RawQuery: "item"}
	manager.resultStore.startQuery(t.Context(), q)

	restorable := QueryResult{
		Id:          "res-home",
		IdentityKey: "item-1",
		Title:       "Rain + Frog",
		Restore:     &QueryResultRestore{Data: map[string]string{"id": "1"}},
		Actions:     []QueryResultAction{{Id: "play", Name: "Play", IsDefault: true, Action: func(context.Context, ActionContext) {}}},
	}
	excluded := QueryResult{
		Id:          "res-excluded",
		IdentityKey: "item-excl",
		Title:       "Excluded Row",
		Restore:     &QueryResultRestore{Data: map[string]string{"id": "2"}, ExcludeFromHomepage: true},
		Actions:     []QueryResultAction{{Id: "play", Name: "Play", IsDefault: true, Action: func(context.Context, ActionContext) {}}},
	}
	nonRestorable := QueryResult{
		Id:      "res-plain",
		Title:   "Plain Prompt",
		Actions: []QueryResultAction{{Id: "ok", Name: "OK", IsDefault: true, Action: func(context.Context, ActionContext) {}}},
	}

	homepage := &queryHomepageSnapshot{}
	prepare := func(res QueryResult) QueryResult {
		response := QueryResponse{Results: []QueryResult{res}}
		return manager.finalizePluginQueryResponse(t.Context(), inst, q, response, QueryLayout{}, QueryContext{}, 1, homepage).Results[0]
	}

	polishedRestorable := prepare(restorable)
	require.True(t, slices.ContainsFunc(polishedRestorable.Actions, func(a QueryResultAction) bool {
		return a.Id == systemActionAddToHomepageID && a.Icon == icons.Get(icons.ActionAddToHomepage)
	}))
	require.False(t, slices.ContainsFunc(polishedRestorable.Actions, func(a QueryResultAction) bool {
		return a.Id == systemActionRemoveFromHomepageID
	}))

	polishedExcluded := prepare(excluded)
	require.False(t, slices.ContainsFunc(polishedExcluded.Actions, func(a QueryResultAction) bool {
		return a.Id == systemActionAddToHomepageID || a.Id == systemActionRemoveFromHomepageID
	}))

	polishedPlain := prepare(nonRestorable)
	require.False(t, slices.ContainsFunc(polishedPlain.Actions, func(a QueryResultAction) bool {
		return a.Id == systemActionAddToHomepageID || a.Id == systemActionRemoveFromHomepageID
	}))

	// Executing Add to homepage promotes use_count to 3 without adding ActionedResults ranking history.
	require.NoError(t, manager.ExecuteAction(t.Context(), q.SessionId, q.Id, polishedRestorable.Id, systemActionAddToHomepageID))

	items, err := setting.GetSettingManager().GetHomepageItems(t.Context(), 10)
	require.NoError(t, err)
	expectedHash := resolveResultSourceHash(inst, q, polishedRestorable, "")
	var found *setting.HomepageItem
	for i := range items {
		if items[i].Hash == expectedHash {
			found = &items[i]
			break
		}
	}
	require.NotNil(t, found)
	require.Equal(t, setting.HomepageMinUseCount, found.UseCount)
	// Initial batches agree even when a later action changes membership mid-search.
	require.False(t, homepage.contains(t.Context(), expectedHash))
	nextSearch := &queryHomepageSnapshot{}
	require.True(t, nextSearch.contains(t.Context(), expectedHash))

	scoreHash := resultIdentityHash(inst.Metadata.Id, polishedRestorable)
	_, hasActioned := setting.GetSettingManager().GetWoxSetting(t.Context()).ActionedResults.Get().Load(scoreHash)
	require.False(t, hasActioned, "Add to homepage must not record ranking usage history")

	cache, ok := manager.resultStore.findInSession(q.SessionId, q.Id, polishedRestorable.Id)
	require.True(t, ok)
	require.True(t, slices.ContainsFunc(cache.Result.Actions, func(a QueryResultAction) bool {
		return a.Id == systemActionRemoveFromHomepageID && a.Icon == icons.Get(icons.ActionRemoveFromHomepage)
	}), "in-place update should toggle action to Remove from homepage")
	require.False(t, slices.ContainsFunc(cache.Result.Actions, func(a QueryResultAction) bool {
		return a.Id == systemActionAddToHomepageID
	}))

	// Removing from homepage during regular search deletes the record and toggles back to Add to homepage.
	require.NoError(t, manager.ExecuteAction(t.Context(), q.SessionId, q.Id, polishedRestorable.Id, systemActionRemoveFromHomepageID))
	var count int64
	require.NoError(t, db.Model(&database.HomepageRecord{}).Where("hash = ?", expectedHash).Count(&count).Error)
	require.Zero(t, count)

	cache, ok = manager.resultStore.findInSession(q.SessionId, q.Id, polishedRestorable.Id)
	require.True(t, ok)
	require.True(t, slices.ContainsFunc(cache.Result.Actions, func(a QueryResultAction) bool {
		return a.Id == systemActionAddToHomepageID
	}))
}

type activeWindowSnapshotTestUI struct {
	dynamicSnapshotTestUI
	snapshot common.ActiveWindowSnapshot
}

func (u *activeWindowSnapshotTestUI) GetActiveWindowSnapshot(context.Context) common.ActiveWindowSnapshot {
	return u.snapshot
}

type deferredRestoreActionTestPlugin struct {
	lifecycleManifestFixture
	mu          sync.Mutex
	restoreEnvs []QueryEnv
	executed    []string
	omitRemoved bool
	restoreGen  int
}

func (p *deferredRestoreActionTestPlugin) CreateActionProxy(actionId string) func(context.Context, ActionContext) {
	return func(_ context.Context, _ ActionContext) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.executed = append(p.executed, actionId)
	}
}

func (p *deferredRestoreActionTestPlugin) RestoreQueryResult(_ context.Context, req RestoreQueryResultRequest) (*QueryResult, error) {
	p.mu.Lock()
	p.restoreEnvs = append(p.restoreEnvs, req.Env)
	p.restoreGen++
	gen := p.restoreGen
	omitRemoved := p.omitRemoved
	p.mu.Unlock()

	actions := []QueryResultAction{
		{
			Id:                     fmt.Sprintf("primary-v%d", gen),
			Name:                   "Primary Action",
			Type:                   QueryResultActionTypeExecute,
			PreventHideAfterAction: true,
		},
		{
			Id:        "fallback-default",
			Name:      "Fallback Default",
			Type:      QueryResultActionTypeExecute,
			IsDefault: true,
		},
	}
	if !omitRemoved {
		actions = append(actions, QueryResultAction{
			Id:   "removed-action",
			Name: "Removed Action",
			Type: QueryResultActionTypeExecute,
		})
	}
	return &QueryResult{
		IdentityKey: req.IdentityKey,
		Title:       req.Title,
		Restore:     &QueryResultRestore{Data: req.Data},
		Actions:     actions,
	}, nil
}

func TestDeferredRestoreFiltersQueryEnvAndUpdatesActionsOnRepeatAndRemoval(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	db := database.GetDB()
	ui := &activeWindowSnapshotTestUI{
		snapshot: common.ActiveWindowSnapshot{
			Name: "Secret Window",
		},
	}
	manager.AttachUI(ui)
	t.Cleanup(func() { manager.AttachUI(nil) })

	impl := &deferredRestoreActionTestPlugin{}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: impl} })
	t.Cleanup(func() { pool.Stop(t.Context()) })

	// Explicitly omit MetadataFeatureQueryEnv so reRestoreSnapshotAction must strip active window/browser context.
	inst := &Instance{
		Metadata: Metadata{
			Id:      "deferred-env-check",
			Name:    common.I18nString("DeferredEnvCheck"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
		},
		Host:    &dedicatedHost{ProcessPool: pool, id: "deferred-env-check"},
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "deferred-env-check"), "disabled", false)},
		process: newProcessLifecycle("deferred-env-check"),
	}
	inst.API = NewAPI(inst)
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	q := Query{Id: "q-deferred-env", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	q.Env.ActiveWindowTitle = "Secret Window"
	q.Env.ActiveBrowserUrl = "https://secret.example/private"
	manager.resultStore.startQuery(t.Context(), q)

	item := setting.HomepageItem{
		Hash:        "h-deferred-env",
		PluginID:    "deferred-env-check",
		IdentityKey: "doc-1",
		Title:       "Doc 1",
		ActionsJSON: encodeSnapshotActions(t.Context(), []QueryResultAction{
			{Id: "stale-primary", Name: "Primary Action", Type: QueryResultActionTypeExecute, PreventHideAfterAction: true},
			{Id: "stale-removed", Name: "Removed Action", Type: QueryResultActionTypeExecute, IsDefault: true},
		}),
	}
	placeholder := staticSnapshotPlaceholder(t.Context(), item)
	polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, item.Hash, aliasMatchNone)

	var stalePrimaryID, staleRemovedID string
	for _, a := range polished.Actions {
		switch a.Name {
		case "Primary Action":
			stalePrimaryID = a.Id
		case "Removed Action":
			staleRemovedID = a.Id
		}
	}
	require.NotEmpty(t, stalePrimaryID)
	require.NotEmpty(t, staleRemovedID)

	// 1) First execution wakes and re-restores with filtered QueryEnv and pushes refreshed action IDs to UI.
	require.NoError(t, manager.ExecuteAction(t.Context(), q.SessionId, q.Id, polished.Id, stalePrimaryID))
	impl.mu.Lock()
	require.Len(t, impl.restoreEnvs, 1)
	require.Empty(t, impl.restoreEnvs[0].ActiveWindowTitle)
	require.Empty(t, impl.restoreEnvs[0].ActiveBrowserUrl)
	require.Equal(t, []string{"primary-v1"}, impl.executed)
	impl.mu.Unlock()

	ui.mu.Lock()
	require.NotEmpty(t, ui.updated)
	lastUpdated := ui.updated[len(ui.updated)-1]
	ui.mu.Unlock()
	require.NotNil(t, lastUpdated.Actions)
	require.True(t, slices.ContainsFunc(*lastUpdated.Actions, func(a QueryResultAction) bool {
		return a.Id == "primary-v1"
	}))

	// 2) Repeat execution (PreventHideAfterAction flow) uses the synced primary-v1 ID cleanly.
	require.NoError(t, manager.ExecuteAction(t.Context(), q.SessionId, q.Id, polished.Id, "primary-v1"))
	impl.mu.Lock()
	require.Equal(t, []string{"primary-v1", "primary-v1"}, impl.executed)
	impl.mu.Unlock()

	// 3) Re-seed a stale snapshot containing an action that no longer exists on the restored row
	// (even with IsDefault: true) and verify ExecuteAction fails instead of falling back to fallback-default.
	impl.mu.Lock()
	impl.omitRemoved = true
	impl.mu.Unlock()
	manager.lifecycle.deactivatePlugin(t.Context(), inst)

	placeholder2 := staticSnapshotPlaceholder(t.Context(), item)
	polished2 := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder2, item.Hash, aliasMatchNone)
	var staleRemovedID2 string
	for _, a := range polished2.Actions {
		if a.Name == "Removed Action" {
			staleRemovedID2 = a.Id
			break
		}
	}
	require.NotEmpty(t, staleRemovedID2)

	prevUpdatedCount := func() int {
		ui.mu.Lock()
		defer ui.mu.Unlock()
		return len(ui.updated)
	}()
	err := manager.ExecuteAction(t.Context(), q.SessionId, q.Id, polished2.Id, staleRemovedID2)
	require.Error(t, err)
	impl.mu.Lock()
	require.Equal(t, []string{"primary-v1", "primary-v1"}, impl.executed, "must not silently fall back to another default action")
	impl.mu.Unlock()
	ui.mu.Lock()
	require.Greater(t, len(ui.updated), prevUpdatedCount, "stale Action Panel must still receive refreshed actions on missing-action error")
	ui.mu.Unlock()
}

type builtinTimeoutActionPlugin struct {
	Plugin
	mu           sync.Mutex
	executed     []string
	submittedVal map[string]string
}

func (p *builtinTimeoutActionPlugin) RestoreQueryResult(_ context.Context, req RestoreQueryResultRequest) (*QueryResult, error) {
	return &QueryResult{
		IdentityKey: req.IdentityKey,
		Title:       req.Title,
		Restore:     &QueryResultRestore{Data: req.Data},
		Actions: []QueryResultAction{
			{
				Id:        "exec-live",
				Name:      "Execute Live",
				Type:      QueryResultActionTypeExecute,
				IsDefault: true,
				Action: func(_ context.Context, _ ActionContext) {
					p.mu.Lock()
					p.executed = append(p.executed, "exec-live")
					p.mu.Unlock()
				},
			},
			{
				Id:   "form-live",
				Name: "Submit Form",
				Type: QueryResultActionTypeForm,
				OnSubmit: func(_ context.Context, fc FormActionContext) {
					p.mu.Lock()
					p.submittedVal = fc.Values
					p.mu.Unlock()
				},
			},
		},
	}, nil
}

func TestBuiltinTimeoutSnapshotActionsExecuteAndSubmitForms(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	db := database.GetDB()

	impl := &builtinTimeoutActionPlugin{}
	inst := &Instance{
		Metadata: Metadata{
			Id:      "builtin-timeout-actions",
			Name:    common.I18nString("BuiltinTimeoutActions"),
			Runtime: string(PLUGIN_RUNTIME_GO),
		},
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "builtin-timeout-actions"), "disabled", false)},
	}
	inst.setImplementation(impl)
	require.Nil(t, inst.process)
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	q := Query{Id: "q-builtin-timeout", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	manager.resultStore.startQuery(t.Context(), q)

	item := setting.HomepageItem{
		Hash:        "h-builtin-timeout",
		PluginID:    "builtin-timeout-actions",
		IdentityKey: "item-1",
		Title:       "Builtin Row",
		ActionsJSON: encodeSnapshotActions(t.Context(), []QueryResultAction{
			{Id: "snap-exec", Name: "Execute Live", Type: QueryResultActionTypeExecute, IsDefault: true},
			{Id: "snap-form", Name: "Submit Form", Type: QueryResultActionTypeForm},
		}),
	}
	placeholder := staticSnapshotPlaceholder(t.Context(), item)
	polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, item.Hash, aliasMatchNone)

	var execID, formID string
	for _, a := range polished.Actions {
		switch a.Name {
		case "Execute Live":
			execID = a.Id
		case "Submit Form":
			formID = a.Id
		}
	}
	require.NotEmpty(t, execID)
	require.NotEmpty(t, formID)

	require.NoError(t, manager.ExecuteAction(t.Context(), q.SessionId, q.Id, polished.Id, execID))

	// Submit the deferred form action from a fresh timeout snapshot row (deferredRestore: true, process == nil).
	placeholder2 := staticSnapshotPlaceholder(t.Context(), item)
	polished2 := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder2, item.Hash, aliasMatchNone)
	var freshFormID string
	for _, a := range polished2.Actions {
		if a.Name == "Submit Form" {
			freshFormID = a.Id
			break
		}
	}
	require.NotEmpty(t, freshFormID)
	require.NoError(t, manager.SubmitFormAction(t.Context(), q.SessionId, q.Id, polished2.Id, freshFormID, map[string]string{"field": "value"}))

	impl.mu.Lock()
	require.Equal(t, []string{"exec-live"}, impl.executed)
	require.Equal(t, map[string]string{"field": "value"}, impl.submittedVal)
	impl.mu.Unlock()
}

func TestStageResultBindingPreservesRestoreSnapshotAndLocalDynamicRefresh(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	db := database.GetDB()
	woxSetting := setting.GetSettingManager().GetWoxSetting(t.Context())
	require.NotNil(t, woxSetting)

	// Rebind ResultBindings onto this test's active DB so SetLocal writes do not hit an earlier closed test DB.
	prevResultBindings := woxSetting.ResultBindings
	woxSetting.ResultBindings = setting.NewWoxSetting(setting.NewWoxSettingStore(db)).ResultBindings
	t.Cleanup(func() {
		woxSetting.ResultBindings = prevResultBindings
	})

	impl := &backgroundSnapshotTestPlugin{}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: impl} })
	pool.disableStandby = true
	t.Cleanup(func() { pool.Stop(t.Context()) })

	inst := &Instance{
		Metadata: Metadata{
			Id:      "staged-binding-dyn",
			Name:    common.I18nString("StagedBindingDyn"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
		},
		Host:    &dedicatedHost{ProcessPool: pool, id: "staged-binding-dyn"},
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "staged-binding-dyn"), "disabled", false)},
		process: newProcessLifecycle("staged-binding-dyn"),
	}
	inst.API = NewAPI(inst)
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	srcResult := QueryResult{
		IdentityKey: "stock-nvda",
		Title:       "NVDA",
		SubTitle:    "Quote",
		Icon:        common.NewWoxImageEmoji("📈"),
		Restore:     &QueryResultRestore{Data: map[string]string{"code": "NVDA"}, Dynamic: true},
		Tails:       []QueryResultTail{NewQueryResultTailText("100.00")},
		Actions:     []QueryResultAction{{Id: "open", Name: "Open Quote", IsDefault: true, Action: func(context.Context, ActionContext) {}}},
	}
	status, staged, err := manager.stageResultBinding(t.Context(), inst.Metadata.Id, Query{}, srcResult, "nvda", "alt+n")
	require.NoError(t, err)
	require.Equal(t, "ready", status)
	idx := slices.IndexFunc(staged, func(b setting.ResultBinding) bool { return b.Alias == "nvda" && b.PluginID == inst.Metadata.Id })
	require.GreaterOrEqual(t, idx, 0)
	require.Equal(t, "stock-nvda", staged[idx].IdentityKey)
	require.Equal(t, "NVDA", staged[idx].ContextData["code"])
	require.True(t, staged[idx].IsDynamic)
	require.Contains(t, staged[idx].ActionsJSON, "Open Quote")
	require.Contains(t, staged[idx].TailsJSON, "100.00")

	require.NoError(t, woxSetting.ResultBindings.SetLocal(staged))
	t.Cleanup(func() {
		manager.ensureSnapshotRefreshStates().Delete(staged[idx].Hash)
	})
	t.Cleanup(manager.waitDynamicSnapshotRefreshes)
	require.NoError(t, db.Exec("DELETE FROM oplogs").Error)

	aliasQuery := Query{Id: "q-alias-local", SessionId: "main", Type: QueryTypeInput, Search: "nvda", RawQuery: "nvda"}
	manager.resultStore.startQuery(t.Context(), aliasQuery)
	resp := manager.restoreResultAliases(t.Context(), aliasQuery)
	require.Len(t, resp.Results, 1)

	require.Eventually(t, func() bool {
		updatedBindings := woxSetting.ResultBindings.Get()
		bIdx := slices.IndexFunc(updatedBindings, func(b setting.ResultBinding) bool { return b.Hash == staged[idx].Hash })
		return bIdx >= 0 && updatedBindings[bIdx].Title == "NVDA Live"
	}, 3*time.Second, 20*time.Millisecond)
	manager.waitDynamicSnapshotRefreshes()

	updatedBindings := woxSetting.ResultBindings.Get()
	bIdx := slices.IndexFunc(updatedBindings, func(b setting.ResultBinding) bool { return b.Hash == staged[idx].Hash })
	require.GreaterOrEqual(t, bIdx, 0)
	require.Equal(t, "nvda", updatedBindings[bIdx].Alias)
	require.Equal(t, "alt+n", updatedBindings[bIdx].Hotkey)

	var oplogCount int64
	require.NoError(t, db.Model(&database.Oplog{}).Count(&oplogCount).Error)
	require.Zero(t, oplogCount, "background snapshot refresh must update ResultBindings locally without Cloud Sync oplogs")

	// Deactivate the plugin and open the alias again; offline snapshot must reflect the refreshed title.
	manager.lifecycle.deactivatePlugin(t.Context(), inst)
	aliasQuery2 := Query{Id: "q-alias-local-2", SessionId: "main", Type: QueryTypeInput, Search: "nvda", RawQuery: "nvda"}
	manager.resultStore.startQuery(t.Context(), aliasQuery2)
	resp2 := manager.restoreResultAliases(t.Context(), aliasQuery2)
	require.Len(t, resp2.Results, 1)
	require.Equal(t, "NVDA Live", resp2.Results[0].Title)
}

func TestLegacyDynamicMRUPluginRefreshesWithoutIsDynamicColumn(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	db := database.GetDB()

	impl := &backgroundSnapshotTestPlugin{}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: impl} })
	t.Cleanup(func() { pool.Stop(t.Context()) })

	// Pre-upgrade plugin using MetadataFeatureMRU Params without HomepageRecord.IsDynamic set.
	inst := &Instance{
		Metadata: Metadata{
			Id:       "legacy-dyn-mru",
			Name:     common.I18nString("LegacyDynMRU"),
			Runtime:  string(PLUGIN_RUNTIME_NODEJS),
			Features: []MetadataFeature{{Name: MetadataFeatureMRU, Params: map[string]any{"RefreshIntervalSeconds": 5}}},
		},
		Host:    &dedicatedHost{ProcessPool: pool, id: "legacy-dyn-mru"},
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "legacy-dyn-mru"), "disabled", false)},
		process: newProcessLifecycle("legacy-dyn-mru"),
	}
	inst.API = NewAPI(inst)
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	preUpgradeItem := setting.HomepageItem{
		Hash:        "h-legacy-dyn",
		PluginID:    "legacy-dyn-mru",
		IdentityKey: "TSLA",
		Title:       "Tesla",
		ContextData: map[string]string{"code": "TSLA"},
		IsDynamic:   false,
	}
	require.True(t, isDynamicSnapshotRefreshEligible(inst, preUpgradeItem))

	inst.process.manualStop.Store(true)
	q := Query{Id: "q-legacy-dyn", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	res := staticSnapshotPlaceholder(t.Context(), preUpgradeItem)
	res.restoreItem = &preUpgradeItem
	manager.applyResultTitleTags(t.Context(), inst, q, res, preUpgradeItem.Hash)
	require.True(t, slices.ContainsFunc(res.TitleTags, func(tag QueryResultTitleTag) bool {
		return tag.Kind == QueryResultTitleTagKindSnapshot
	}), "stopped legacy dynamic MRU plugin row should still display snapshot expired tag")

	dynParams, err := inst.Metadata.GetFeatureParamsForMRU()
	require.NoError(t, err)
	require.True(t, dynParams.Dynamic)
}

func TestQueryHomepageIdentityKeyDedupeAndCanceledAliasClaim(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	db := database.GetDB()
	require.NoError(t, db.AutoMigrate(&database.HomepageRecord{}))

	inst := &Instance{
		Metadata: Metadata{
			Id:      "dedupe-id-plugin",
			Name:    common.I18nString("DedupeID"),
			Runtime: string(PLUGIN_RUNTIME_GO),
		},
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "dedupe-id-plugin"), "disabled", false)},
	}
	inst.setImplementation(&inProcessQueryResultRestorerPlugin{})
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	manager.AttachUI(&activeWindowSnapshotTestUI{})
	t.Cleanup(func() { manager.AttachUI(nil) })

	hp := setting.GetSettingManager()
	for _, r := range []setting.HomepageItem{
		{Hash: "dedupe-h1", PluginID: "dedupe-id-plugin", IdentityKey: "acc-1", Title: "Account", SubTitle: "Workspace", ActionsJSON: encodeSnapshotActions(t.Context(), []QueryResultAction{{Id: "open", Name: "Open", IsDefault: true}})},
		{Hash: "dedupe-h2", PluginID: "dedupe-id-plugin", IdentityKey: "acc-2", Title: "Account", SubTitle: "Workspace", ActionsJSON: encodeSnapshotActions(t.Context(), []QueryResultAction{{Id: "open", Name: "Open", IsDefault: true}})},
	} {
		require.NoError(t, hp.AddHomepageItem(t.Context(), r))
		hash := r.Hash
		t.Cleanup(func() { _ = db.Where("hash = ?", hash).Delete(&database.HomepageRecord{}).Error })
	}

	uiResults := manager.QueryHomepage(t.Context(), "main", "q-dedupe-hp")
	var matched int
	for _, r := range uiResults {
		if r.Title == "restored:Account" {
			matched++
		}
	}
	require.Equal(t, 2, matched, "same-title Homepage items with empty ContextData and distinct IdentityKey must not collapse")

	// Verify a pre-canceled restoreResultAliases call does not strand inFlight = true for dynamic aliases.
	dynImpl := &backgroundSnapshotTestPlugin{}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: dynImpl} })
	pool.disableStandby = true
	t.Cleanup(func() { pool.Stop(t.Context()) })

	dynInst := &Instance{
		Metadata: Metadata{Id: "canceled-alias-dyn", Name: common.I18nString("CanceledAliasDyn"), Runtime: string(PLUGIN_RUNTIME_WASM)},
		Host:     &dedicatedHost{ProcessPool: pool, id: "canceled-alias-dyn"},
		Setting:  &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "canceled-alias-dyn"), "disabled", false)},
		process:  newProcessLifecycle("canceled-alias-dyn"),
	}
	dynInst.API = NewAPI(dynInst)
	require.True(t, manager.lifecycle.appendPluginInstance(dynInst))
	t.Cleanup(func() {
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == dynInst })
	})

	aliasHash := "h-canceled-alias-dyn"
	prevCurrent := currentResultBindingsForTest
	currentResultBindingsForTest = func() []setting.ResultBinding {
		return []setting.ResultBinding{{
			Hash:        aliasHash,
			PluginID:    "canceled-alias-dyn",
			IdentityKey: "IBM",
			Title:       "IBM",
			ContextData: map[string]string{"code": "IBM"},
			ActionsJSON: encodeSnapshotActions(t.Context(), []QueryResultAction{{Id: "open", Name: "Open", IsDefault: true}}),
			IsDynamic:   true,
			Alias:       "ibm",
		}}
	}
	t.Cleanup(func() {
		currentResultBindingsForTest = prevCurrent
		manager.ensureSnapshotRefreshStates().Delete(aliasHash)
	})

	ui := &dynamicSnapshotTestUI{}
	manager.AttachUI(ui)
	t.Cleanup(func() { manager.AttachUI(nil) })
	t.Cleanup(manager.waitDynamicSnapshotRefreshes)

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	canceledQ := Query{Id: "q-cancel-1", SessionId: "main", Type: QueryTypeInput, Search: "ibm", RawQuery: "ibm"}
	manager.resultStore.startQuery(t.Context(), canceledQ)
	_ = manager.restoreResultAliases(canceledCtx, canceledQ)

	if state, ok := manager.ensureSnapshotRefreshStates().Load(aliasHash); ok {
		require.False(t, state.inFlight, "canceled query must not leave inFlight claim stuck")
	}

	liveQ := Query{Id: "q-cancel-2", SessionId: "main", Type: QueryTypeInput, Search: "ibm", RawQuery: "ibm"}
	manager.resultStore.startQuery(t.Context(), liveQ)
	liveResp := manager.restoreResultAliases(t.Context(), liveQ)
	require.Len(t, liveResp.Results, 1)
	require.Eventually(t, func() bool {
		ui.mu.Lock()
		updated := len(ui.updated) > 0
		ui.mu.Unlock()
		state, ok := manager.ensureSnapshotRefreshStates().Load(aliasHash)
		return updated && ok && !state.inFlight && !state.lastRefreshedAt.IsZero() && !dynInst.Host.IsStarted(t.Context())
	}, 3*time.Second, 20*time.Millisecond)
	manager.waitDynamicSnapshotRefreshes()
}

func TestRefreshDynamicTitleTagsNoDataRace(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	ui := &dynamicSnapshotTestUI{}
	manager.AttachUI(ui)
	t.Cleanup(func() { manager.AttachUI(nil) })

	q := Query{Id: "q-race-tags", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsHomepage = true
	manager.resultStore.startQuery(t.Context(), q)

	inst := &Instance{Metadata: Metadata{Id: "race-tag-plugin", Name: common.I18nString("RaceTag")}}
	item := setting.HomepageItem{Hash: "h-race", PluginID: "race-tag-plugin", Title: "Ticker", IsDynamic: true}
	t.Cleanup(func() { manager.ensureSnapshotRefreshStates().Delete(item.Hash) })
	initial := QueryResult{
		Id:          "race-row-1",
		Title:       "Ticker",
		restoreItem: &item,
		TitleTags: []QueryResultTitleTag{
			{Text: "Expired", Kind: QueryResultTitleTagKindSnapshot},
		},
	}
	polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, initial, item.Hash, aliasMatchNone)

	entry := pendingSnapshotRefresh{
		resultID:       polished.Id,
		pluginInstance: inst,
		query:          q,
		item:           item,
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 30 {
			if i%2 == 0 {
				manager.finishSnapshotRefreshFailure(item.Hash, time.Now(), errors.New("upstream"))
			} else {
				manager.finishSnapshotRefreshSuccess(item.Hash, time.Now())
			}
			manager.refreshDynamicTitleTags(t.Context(), entry)
		}
	}()
	go func() {
		defer wg.Done()
		for range 60 {
			snap := manager.BuildQueryResultsSnapshot(q.SessionId, q.Id)
			for _, res := range snap {
				_ = len(res.TitleTags)
			}
		}
	}()
	wg.Wait()
}
