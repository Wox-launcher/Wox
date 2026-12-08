package plugin

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"wox/common"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type dynamicMRUTestUI struct {
	resultSessionUI
	mu      sync.Mutex
	updated []UpdatableResult
	removed []RemoveResultOption
}

func (u *dynamicMRUTestUI) UpdateResult(_ context.Context, result interface{}) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if res, ok := result.(UpdatableResult); ok {
		u.updated = append(u.updated, res)
	}
	return true
}

func (u *dynamicMRUTestUI) RemoveResult(_ context.Context, option interface{}) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if opt, ok := option.(RemoveResultOption); ok {
		u.removed = append(u.removed, opt)
	}
	return true
}

func TestGetFeatureParamsForMRUAndEffectiveInterval(t *testing.T) {
	meta := Metadata{
		Features: []MetadataFeature{{
			Name: MetadataFeatureMRU,
			Params: map[string]any{
				"HashBy":                 "identityKey",
				"Dynamic":                "true",
				"RefreshIntervalSeconds": "1",
			},
		}},
	}
	params, err := meta.GetFeatureParamsForMRU()
	require.NoError(t, err)
	require.Equal(t, "identitykey", params.HashBy)
	require.True(t, params.Dynamic)
	require.Equal(t, 1, params.RefreshIntervalSeconds)

	interval, ok := params.EffectiveRefreshInterval(PLUGIN_RUNTIME_WASM)
	require.True(t, ok)
	require.Equal(t, 3*time.Second, interval)

	interval, ok = params.EffectiveRefreshInterval(PLUGIN_RUNTIME_NODEJS)
	require.True(t, ok)
	require.Equal(t, 30*time.Second, interval)

	meta.Features[0].Params["RefreshIntervalSeconds"] = float64(45)
	params, err = meta.GetFeatureParamsForMRU()
	require.NoError(t, err)
	interval, ok = params.EffectiveRefreshInterval(PLUGIN_RUNTIME_PYTHON)
	require.True(t, ok)
	require.Equal(t, 45*time.Second, interval)

	staticMeta := Metadata{Features: []MetadataFeature{{Name: MetadataFeatureMRU}}}
	staticParams, err := staticMeta.GetFeatureParamsForMRU()
	require.NoError(t, err)
	_, ok = staticParams.EffectiveRefreshInterval(PLUGIN_RUNTIME_WASM)
	require.False(t, ok)
}

func TestTryClaimMRURefreshThrottling(t *testing.T) {
	m := newManager()
	t0 := time.Date(2026, 12, 7, 16, 0, 0, 0, time.UTC)

	require.True(t, m.tryClaimMRURefresh("h1", 3*time.Second, t0))
	require.False(t, m.tryClaimMRURefresh("h1", 3*time.Second, t0.Add(5*time.Second)))
	m.finishMRURefresh("h1", t0.Add(100*time.Millisecond))

	require.False(t, m.tryClaimMRURefresh("h1", 3*time.Second, t0.Add(2*time.Second)))
	require.True(t, m.tryClaimMRURefresh("h1", 3*time.Second, t0.Add(4*time.Second)))
}

func TestMRURestoresSavedTailsWhenStopped(t *testing.T) {
	ctx := t.Context()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "mru.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.MRURecord{}))

	mru := setting.NewMRUManager(db)
	item := setting.MRUItem{Hash: "aapl", PluginID: "stock", Title: "Apple Inc."}
	for range 3 {
		require.NoError(t, mru.AddMRUItem(ctx, item))
	}
	items, err := mru.GetMRUItems(ctx, 10)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Empty(t, staticMRUPlaceholder(ctx, items[0]).Tails)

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
	item.TailsJSON = encodeMRUTails(ctx, []QueryResultTail{livePrice, gain, pinnedInQueryTail(ctx)})
	require.NoError(t, mru.UpdateMRUSnapshot(ctx, item))

	items, err = mru.GetMRUItems(ctx, 10)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, 3, items[0].UseCount)
	require.False(t, items[0].SnapshotSavedAt.IsZero())
	manager := &Manager{}
	instance := &Instance{process: newProcessLifecycle("stock")}
	instance.process.manualStop.Store(true)
	result := manager.restoreFromMRU(ctx, instance, items[0], QueryEnv{})
	require.NotNil(t, result)
	require.Equal(t, []QueryResultTail{price, gain}, result.Tails)
	require.True(t, isDeferredMRUPlaceholder(*result))
}

func TestDynamicMRUAsyncRefreshUpdatesRowAndSnapshot(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	ui := &dynamicMRUTestUI{}
	manager.AttachUI(ui)

	db := database.GetDB()
	require.NoError(t, db.AutoMigrate(&database.MRURecord{}))
	mruMgr := setting.NewMRUManager(db)
	require.NoError(t, mruMgr.AddMRUItem(t.Context(), setting.MRUItem{
		Hash:     "mru-dyn-1",
		PluginID: "dyn-wasm",
		Title:    "Old Title",
		SubTitle: "Old Sub",
		Icon:     common.NewWoxImageEmoji("🌤️"),
	}))
	// Bump use_count to 3 so GetMRUItems returns it.
	require.NoError(t, db.Model(&database.MRURecord{}).Where("hash = ?", "mru-dyn-1").Update("use_count", 3).Error)

	host := &lifecycleTestHost{implementation: lifecycleTestPlugin{}}
	inst := &Instance{
		Metadata: Metadata{
			Id:      "dyn-wasm",
			Name:    common.I18nString("Dyn"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
			Features: []MetadataFeature{{
				Name:   MetadataFeatureMRU,
				Params: map[string]any{"Dynamic": true, "RefreshIntervalSeconds": 3},
			}},
		},
		Host:    host,
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "dyn-wasm"), "disabled", false)},
		process: newProcessLifecycle("dyn-wasm"),
	}
	inst.MRURestoreCallbacks = []func(context.Context, MRUData) (*QueryResult, error){
		func(_ context.Context, data MRUData) (*QueryResult, error) {
			return &QueryResult{
				Title:    "Live 24°C",
				SubTitle: "Sunny",
				Icon:     common.NewWoxImageEmoji("☀️"),
				Tails:    NewQueryResultTailTexts("24°C"),
				Actions:  []QueryResultAction{{Id: "open", Name: "Open", IsDefault: true}},
			}, nil
		},
	}
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		_ = db.Where("hash = ?", "mru-dyn-1").Delete(&database.MRURecord{}).Error
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	q := Query{Id: "q-dyn", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsMRU = true
	manager.resultStore.startQuery(t.Context(), q)
	savedAt := time.Date(2026, time.December, 8, 10, 15, 0, 0, time.Local)
	placeholder := staticMRUPlaceholder(t.Context(), setting.MRUItem{
		Hash: "mru-dyn-1", PluginID: "dyn-wasm", Title: "Old Title",
		SnapshotSavedAt: savedAt,
	})
	polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, "mru-dyn-1", aliasMatchNone)
	require.Len(t, polished.TitleTags, 1)
	require.Equal(t, QueryResultTitleTagKindMRUCache, polished.TitleTags[0].Kind)
	require.Contains(t, polished.TitleTags[0].Tooltip, "isn’t running")
	require.Equal(t, savedAt, polished.TitleTags[0].TooltipSavedAt)

	// Run refresh synchronously in test to verify DB write-back + UI update + preserved use_count.
	require.True(t, manager.canScheduleDynamicMRURefresh(inst, "mru-dyn-1"))
	manager.refreshDynamicMRUItem(t.Context(), pendingMRURefresh{
		resultID:       polished.Id,
		pluginInstance: inst,
		item:           setting.MRUItem{Hash: "mru-dyn-1", PluginID: "dyn-wasm", Title: "Old Title"},
		query:          q,
	})

	ui.mu.Lock()
	require.Len(t, ui.updated, 1)
	require.Equal(t, "Live 24°C", *ui.updated[0].Title)
	require.Equal(t, "Sunny", *ui.updated[0].SubTitle)
	require.NotNil(t, ui.updated[0].TitleTags)
	require.Empty(t, *ui.updated[0].TitleTags)
	ui.mu.Unlock()

	var rec database.MRURecord
	require.NoError(t, db.Where("hash = ?", "mru-dyn-1").First(&rec).Error)
	require.Equal(t, "Live 24°C", rec.Title)
	require.Equal(t, "Sunny", rec.SubTitle)
	require.Equal(t, encodeMRUTails(t.Context(), NewQueryResultTailTexts("24°C")), rec.TailsJSON)
	require.Equal(t, 3, rec.UseCount)
}

func TestDynamicMRUAsyncRefreshRemovesNilItem(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := GetPluginManager()
	ui := &dynamicMRUTestUI{}
	manager.AttachUI(ui)

	db := database.GetDB()
	require.NoError(t, db.AutoMigrate(&database.MRURecord{}))
	mruMgr := setting.NewMRUManager(db)
	require.NoError(t, mruMgr.AddMRUItem(t.Context(), setting.MRUItem{
		Hash:     "mru-nil-1",
		PluginID: "nil-wasm",
		Title:    "Gone",
	}))

	host := &lifecycleTestHost{implementation: lifecycleTestPlugin{}}
	inst := &Instance{
		Metadata: Metadata{
			Id:       "nil-wasm",
			Name:     common.I18nString("Nil"),
			Runtime:  string(PLUGIN_RUNTIME_WASM),
			Features: []MetadataFeature{{Name: MetadataFeatureMRU, Params: map[string]any{"Dynamic": true}}},
		},
		Host:    host,
		Setting: &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(db, "nil-wasm"), "disabled", false)},
		process: newProcessLifecycle("nil-wasm"),
	}
	inst.MRURestoreCallbacks = []func(context.Context, MRUData) (*QueryResult, error){
		func(_ context.Context, _ MRUData) (*QueryResult, error) { return nil, nil },
	}
	require.True(t, manager.lifecycle.appendPluginInstance(inst))
	t.Cleanup(func() {
		_ = db.Where("hash = ?", "mru-nil-1").Delete(&database.MRURecord{}).Error
		manager.lifecycle.removePluginInstances(func(i *Instance) bool { return i == inst })
	})

	q := Query{Id: "q-nil", SessionId: "main", Type: QueryTypeInput}
	q.Env.IsMRU = true
	manager.resultStore.startQuery(t.Context(), q)
	placeholder := staticMRUPlaceholder(t.Context(), setting.MRUItem{Hash: "mru-nil-1", PluginID: "nil-wasm", Title: "Gone"})
	polished := manager.polishResultWithSource(t.Context(), inst, q, QueryLayout{}, *placeholder, "mru-nil-1", aliasMatchNone)

	manager.refreshDynamicMRUItem(t.Context(), pendingMRURefresh{
		resultID:       polished.Id,
		pluginInstance: inst,
		item:           setting.MRUItem{Hash: "mru-nil-1", PluginID: "nil-wasm", Title: "Gone"},
		query:          q,
	})

	ui.mu.Lock()
	require.Len(t, ui.removed, 1)
	require.Equal(t, polished.Id, ui.removed[0].ResultId)
	ui.mu.Unlock()

	var count int64
	require.NoError(t, db.Model(&database.MRURecord{}).Where("hash = ?", "mru-nil-1").Count(&count).Error)
	// Confirm RemoveMRUItem deletes from the active database directly as well.
	require.NoError(t, mruMgr.RemoveMRUItem(t.Context(), "mru-nil-1"))
	require.NoError(t, db.Model(&database.MRURecord{}).Where("hash = ?", "mru-nil-1").Count(&count).Error)
	require.Zero(t, count)
}
