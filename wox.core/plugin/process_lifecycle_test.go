package plugin

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"wox/common"
	"wox/database"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type lifecycleTestHost struct {
	fakeHost
	loads          int
	implementation Plugin
}

type lifecycleTestPlugin struct{}

func (lifecycleTestPlugin) Init(context.Context, InitParams)           {}
func (lifecycleTestPlugin) Query(context.Context, Query) QueryResponse { return QueryResponse{} }
func (h *lifecycleTestHost) LoadPlugin(context.Context, Metadata, string) (Plugin, error) {
	h.loads++
	if h.implementation != nil {
		return h.implementation, nil
	}
	return lifecycleTestPlugin{}, nil
}
func (h *lifecycleTestHost) Stop(context.Context) { h.started = false }

func openProcessPolicyTestDB(t *testing.T, filename string, models ...any) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), filename)), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(models...))
	return db
}

// Two simultaneous cold triggers must never see the same interpreter or a shared idle deadline.
func TestProcessPoolIsolatesConcurrentTriggersAndIdleLeases(t *testing.T) {
	logger = util.GetLogger()
	ctx := util.NewTraceContext()
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
	m := newManager()
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{} })
	defer pool.Stop(ctx)
	instances := make([]*Instance, 2)
	for n, id := range []string{"one", "two"} {
		i := &Instance{Metadata: Metadata{Id: id, Name: common.I18nString(id), TriggerKeywords: []string{"*", id}}, Host: &dedicatedHost{ProcessPool: pool, id: id}, process: newProcessLifecycleWithDB(id, db)}
		i.API = NewAPI(i)
		m.lifecycle.appendPluginInstance(i)
		require.Equal(t, []string{id}, i.GetTriggerKeywords())
		require.Nil(t, i.Implementation())
		instances[n] = i
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, i := range instances {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done, err := m.lifecycle.useProcess(ctx, i)
			if err == nil {
				done()
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	first, second := instances[0], instances[1]
	host1, host2 := first.Host.(*dedicatedHost).current(), second.Host.(*dedicatedHost).current()
	require.NotSame(t, host1, host2)
	require.True(t, first.OwnsProcess(host1))
	require.False(t, first.OwnsProcess(host2))
	require.False(t, first.API.AcquireKeepAlive(ctx, AcquireKeepAliveOption{Reason: "playing"}).Success)
	end := first.TrackUserTask()
	lease := first.API.AcquireKeepAlive(ctx, AcquireKeepAliveOption{Reason: "playing", Key: "playback"})
	require.True(t, lease.Success)
	require.Equal(t, lease, first.API.AcquireKeepAlive(ctx, AcquireKeepAliveOption{Reason: "playing", Key: "playback"}))
	require.Equal(t, []ProcessPinReason{ProcessPinActiveTask}, first.ProcessStatus().PinReasons)
	end()
	require.Empty(t, first.ProcessStatus().PinReasons)
	m.lifecycle.maintainProcess(ctx, first, false, time.Now().Add(pluginIdleTimeout+10*time.Second))
	require.True(t, first.Host.IsStarted(ctx))
	require.True(t, first.API.ReleaseKeepAlive(ctx, ReleaseKeepAliveOption{LeaseID: lease.LeaseID}).Success)
	m.lifecycle.maintainProcess(ctx, first, false, time.Now().Add(pluginIdleTimeout-10*time.Second))
	require.True(t, first.Host.IsStarted(ctx))
	m.lifecycle.maintainProcess(ctx, first, false, time.Now().Add(pluginIdleTimeout+10*time.Second))
	require.False(t, first.Host.IsStarted(ctx))
	require.False(t, first.OwnsProcess(host1))
	require.True(t, second.Host.IsStarted(ctx))
	done, err := m.lifecycle.useProcess(ctx, first)
	require.NoError(t, err)
	done()
	require.NotSame(t, host1, first.Host.(*dedicatedHost).current())
	require.True(t, second.OwnsProcess(host2))
	// Only a background grant permits automatic recovery, and each crash counts against its own instance.
	require.NoError(t, first.process.backgroundPermission.SetLocal(true))
	now := time.Now()
	for n := 0; n < 3; n++ {
		first.Host.(*dedicatedHost).current().Stop(ctx)
		m.lifecycle.maintainProcess(ctx, first, false, now)
		require.False(t, first.Host.IsStarted(ctx))
		require.True(t, second.OwnsProcess(host2))
		m.lifecycle.maintainProcess(ctx, first, false, now.Add(time.Second))
		require.False(t, first.Host.IsStarted(ctx))
		now = now.Add(20 * time.Second)
		m.lifecycle.maintainProcess(ctx, first, false, now)
		require.Equal(t, n < 2, first.Host.IsStarted(ctx))
	}
	require.True(t, first.process.suspended.Load())
	require.Equal(t, []string{"one"}, first.GetTriggerKeywords())
	require.Contains(t, first.ConfiguredTriggerKeywords(), "*")
	second.Host.(*dedicatedHost).current().Stop(ctx)
	m.lifecycle.maintainProcess(ctx, second, false, now)
	m.lifecycle.maintainProcess(ctx, second, false, now.Add(time.Minute))
	require.False(t, second.Host.IsStarted(ctx))
	for _, i := range instances {
		m.lifecycle.deactivatePlugin(ctx, i)
	}
}

func TestLifecycleManifestMinimumIntervalAndBackgroundReason(t *testing.T) {
	m := Metadata{Lifecycle: &LifecycleDeclaration{Mode: LifecycleScheduled, Handler: "refresh", Reason: "Refresh feeds", IntervalSeconds: 0}}
	require.Error(t, m.ValidateLifecycle())
	m.Lifecycle.IntervalSeconds = -1
	require.Error(t, m.ValidateLifecycle())
	m.Lifecycle.IntervalSeconds = 1
	require.NoError(t, m.ValidateLifecycle())
	m.Lifecycle.Handler = "_private"
	require.Error(t, m.ValidateLifecycle())
	m.Lifecycle = &LifecycleDeclaration{Mode: LifecycleBackground}
	require.Error(t, m.ValidateLifecycle())
}

// The handler can model a hung scheduled task without advancing a real one-minute clock.
type lifecycleManifestFixture struct {
	lifecycleTestPlugin
	scheduled func(context.Context) error
}

func (f lifecycleManifestFixture) RunScheduled(ctx context.Context, _ string) error {
	return f.scheduled(ctx)
}
func (f lifecycleManifestFixture) InvokeManifestAction(context.Context, string, any) error {
	return nil
}
func (f lifecycleManifestFixture) InvokeManifestTool(_ context.Context, handler string, _ InvokePluginToolHandlerOption) InvokePluginToolHandlerResult {
	return InvokePluginToolHandlerResult{Output: map[string]any{"handler": handler}}
}
func (f lifecycleManifestFixture) RestoreQueryResult(_ context.Context, req RestoreQueryResultRequest) (*QueryResult, error) {
	return &QueryResult{
		Title:   "restored:" + req.Title,
		Restore: &QueryResultRestore{Data: req.Data},
		Actions: []QueryResultAction{{Id: "restored", Name: "Restored", IsDefault: true}},
	}, nil
}

// Catalog reads stay local, one invocation wakes the target, and scheduler deadlines override leases.
func TestManifestDiscoveryAndScheduledLifetime(t *testing.T) {
	logger = util.GetLogger()
	ctx := util.NewTraceContext()
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
	m := newManager()
	block := false
	fixture := lifecycleManifestFixture{scheduled: func(ctx context.Context) error {
		if block {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: fixture} })
	defer pool.Stop(ctx)
	descriptor := PluginToolDescriptor{
		Name: "lookup", Description: "Look up a saved item",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{"n": map[string]any{"type": "integer"}}}, OutputSchema: map[string]any{"type": "object"},
	}
	action := ResultActionDescriptor{Id: "save_text", Name: "Save text", Matcher: ResultActionMatcher{SourcePluginIds: []string{"source"}}}
	i := &Instance{
		Metadata: Metadata{Id: "catalog", Name: "Catalog",
			PluginTools:   []ManifestTool{{Handler: "lookup", PluginToolDescriptor: descriptor}},
			ResultActions: []ManifestResultAction{{Handler: "saveText", ResultActionDescriptor: action}},
		},
		Host: &dedicatedHost{ProcessPool: pool, id: "catalog"}, process: newProcessLifecycleWithDB("catalog", db),
	}
	i.API = NewAPI(i)
	require.NoError(t, m.lifecycle.indexProcessManifest(ctx, i))
	m.lifecycle.appendPluginInstance(i)
	source := &Instance{Metadata: Metadata{Id: "source", Name: "Source"}}
	require.Len(t, m.ListPluginTools(ctx, nil, ListPluginToolsOption{}).Tools, 1)
	require.Len(t, m.appendInjectedActions(ctx, source, Query{}, QueryResult{Title: "item"}), 1)
	require.Nil(t, i.Implementation())
	bad := m.InvokePluginTool(ctx, nil, InvokePluginToolOption{PluginId: "catalog", Name: "lookup", Arguments: map[string]any{"n": "wrong"}})
	require.NotNil(t, bad.Error)
	require.Nil(t, i.Implementation(), "invalid arguments must not start a host")
	invoked := m.InvokePluginTool(ctx, nil, InvokePluginToolOption{PluginId: "catalog", Name: "lookup", Arguments: map[string]any{}})
	require.Nil(t, invoked.Error)
	require.Equal(t, "lookup", invoked.Output["handler"])
	require.NotNil(t, i.Implementation())
	require.NoError(t, i.process.scheduledPermission.SetLocal(true))
	d := LifecycleDeclaration{Mode: LifecycleScheduled, Handler: "refresh", IntervalSeconds: 60, Reason: "Update"}
	m.lifecycle.runScheduled(ctx, i, d)
	require.Nil(t, i.Implementation())
	require.Len(t, m.ListPluginTools(ctx, nil, ListPluginToolsOption{}).Tools, 1)
	require.Len(t, m.appendInjectedActions(ctx, source, Query{}, QueryResult{Title: "item"}), 1)
	_, err := m.lifecycle.admitProcess(ctx, i, false)
	require.Error(t, err)
	require.Nil(t, i.Implementation())
	done, err := m.lifecycle.useProcess(ctx, i)
	require.NoError(t, err)
	m.lifecycle.runScheduled(ctx, i, d)
	require.NotNil(t, i.Implementation())
	block = true
	short, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()
	m.lifecycle.runScheduled(short, i, d)
	require.Nil(t, i.Implementation())
	done()
}

// TestReplacedProcessCannotRestart covers a watchdog snapshot taken before reload.
func TestReplacedProcessCannotRestart(t *testing.T) {
	ctx := context.Background()
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
	m := newManager()
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{} })
	defer pool.Stop(ctx)
	old := &Instance{Metadata: Metadata{Id: "same"}, Host: &dedicatedHost{ProcessPool: pool, id: "same"}, process: newProcessLifecycleWithDB("stale", db)}
	require.NoError(t, old.process.backgroundPermission.SetLocal(true))
	old.API = NewAPI(old)
	m.lifecycle.appendPluginInstance(old)
	m.UnloadPlugin(ctx, old)
	replacement := &Instance{Metadata: Metadata{Id: "same"}}
	m.lifecycle.appendPluginInstance(replacement)
	m.lifecycle.maintainProcess(ctx, old, false, time.Now())
	require.Nil(t, old.Implementation())
	require.Zero(t, pool.active.Len())
	require.Same(t, replacement, m.GetPluginInstanceById("same"))
}

type blockedLoadHost struct {
	lifecycleTestHost
	startedLoad chan struct{}
	proceed     chan struct{}
}

// LoadPlugin waits for a second query or a cancellation just as an interpreter import would.
func (h *blockedLoadHost) LoadPlugin(ctx context.Context, meta Metadata, dir string) (Plugin, error) {
	close(h.startedLoad)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-h.proceed:
		return h.lifecycleTestHost.LoadPlugin(ctx, meta, dir)
	}
}

// TestQueryCancellationDoesNotRestartImport verifies that the second keypress reuses the completed load.
func TestQueryCancellationDoesNotRestartImport(t *testing.T) {
	ctx := context.Background()
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
	m := newManager()
	ready, proceed := make(chan struct{}), make(chan struct{})
	pool := NewProcessPool(func() Host { return &blockedLoadHost{startedLoad: ready, proceed: proceed} })
	defer pool.Stop(ctx)
	i := &Instance{Metadata: Metadata{Id: "cold"}, Host: &dedicatedHost{ProcessPool: pool, id: "cold"}, process: newProcessLifecycleWithDB("cold", db)}
	i.API = NewAPI(i)
	m.lifecycle.appendPluginInstance(i)
	first, cancel := context.WithCancel(ctx)
	defer cancel()
	result := make(chan error, 1)
	go func() { _, err := m.lifecycle.useProcess(first, i); result <- err }()
	<-ready
	cancel()
	close(proceed)
	require.ErrorIs(t, <-result, context.Canceled)
	done, err := m.lifecycle.useProcess(ctx, i)
	require.NoError(t, err)
	done()
	require.Equal(t, 1, i.Host.(*dedicatedHost).current().(*blockedLoadHost).loads)
	m.lifecycle.deactivatePlugin(ctx, i)
}

type cancellableStartHost struct {
	lifecycleTestHost
	entered chan struct{}
	proceed chan struct{}
}

func (h *cancellableStartHost) Start(ctx context.Context) error {
	close(h.entered)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-h.proceed:
		h.started = true
		return nil
	}
}

// Hidden reclamation discards only a standby, while a true pool stop cancels a blocked refill.
func TestStandbyReclaimDuringDedicatedStart(t *testing.T) {
	ctx := context.Background()
	newPool := func() (*ProcessPool, chan struct{}, chan struct{}) {
		entered, proceed := make(chan struct{}), make(chan struct{})
		return NewProcessPool(func() Host { return &cancellableStartHost{entered: entered, proceed: proceed} }), entered, proceed
	}
	pool, entered, proceed := newPool()
	pool.hiddenSince = time.Now().Add(-2 * pluginIdleTimeout)
	done := make(chan error, 1)
	go func() { _, err := pool.take(ctx); done <- err }()
	<-entered
	(&pluginLifecycle{}).maintainStandby(ctx, pool, false, time.Now())
	close(proceed)
	require.NoError(t, <-done)
	require.Equal(t, 1, pool.active.Len())

	warm, entered, _ := newPool()
	go func() { done <- warm.Start(ctx) }()
	<-entered
	warm.Stop(ctx)
	require.ErrorIs(t, <-done, context.Canceled)
	require.Nil(t, warm.standby)
}

// Shutdown cancels a cold import before waiting for offline admission to drain.
func TestShutdownInterruptsColdImport(t *testing.T) {
	ctx := context.Background()
	m := newManager()
	ready := make(chan struct{})
	pool := NewProcessPool(func() Host { return &blockedLoadHost{startedLoad: ready, proceed: make(chan struct{})} })
	defer pool.Stop(ctx)
	i := &Instance{Metadata: Metadata{Id: "closing"}, Host: &dedicatedHost{ProcessPool: pool, id: "closing"}, process: newProcessLifecycle("closing")}
	i.API = NewAPI(i)
	m.lifecycle.appendPluginInstance(i)
	result := make(chan error, 1)
	go func() { _, err := m.lifecycle.useProcess(ctx, i); result <- err }()
	<-ready
	stopped := make(chan struct{})
	go func() { m.lifecycle.Stop(ctx); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown waited for the query-independent startup deadline")
	}
	require.ErrorIs(t, <-result, context.Canceled)
	require.Zero(t, pool.active.Len())
}

// Undeclared plugins start on demand until the background switch is enabled.
func TestUndeclaredPluginDefaultsToOnDemand(t *testing.T) {
	logger = util.GetLogger()
	ctx := context.Background()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "policy.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}))
	m := newManager()
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{} })
	defer pool.Stop(ctx)
	i := &Instance{Metadata: Metadata{Id: "legacy"}, Host: &dedicatedHost{ProcessPool: pool, id: "legacy"}, process: newProcessLifecycleWithDB("legacy", db)}
	i.API = NewAPI(i)
	m.lifecycle.appendPluginInstance(i)

	require.False(t, i.backgroundAllowed())
	require.Equal(t, LifecycleOnDemand, i.ProcessStatus().Mode)
	require.NoError(t, m.SetProcessPermission(ctx, "legacy", PermissionBackground, true))
	require.True(t, i.backgroundAllowed())
	require.NoError(t, m.SetProcessPermission(ctx, "legacy", PermissionBackground, false))
	require.False(t, i.backgroundAllowed())
}

func TestProcessPermissionsSyncIndependently(t *testing.T) {
	logger = util.GetLogger()
	ctx := t.Context()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "process-sync.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.Oplog{}))
	m := newManager()
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{} })
	defer pool.Stop(ctx)
	const id = "process-sync"
	p := newProcessLifecycleWithDB(id, db)
	i := &Instance{
		Metadata: Metadata{Id: id, TriggerKeywords: []string{"*"}, Lifecycle: &LifecycleDeclaration{Mode: LifecycleScheduled, IntervalSeconds: 60, Handler: "refresh"}},
		Host:     &dedicatedHost{ProcessPool: pool, id: id},
		process:  p,
	}
	i.API = NewAPI(i)
	require.True(t, m.lifecycle.appendPluginInstance(i))
	require.Equal(t, ProcessPolicy{}, i.ProcessStatus().Policy)

	// Receive scheduling permission while the plugin still runs on demand.
	require.NoError(t, setting.NewWoxSettingStore(db).Set(p.scheduledPermission.Key(), true))
	m.RefreshSyncedProcessPermissions(ctx, id)
	require.Equal(t, ProcessPolicy{Scheduled: true}, i.ProcessStatus().Policy)
	require.False(t, p.nextRun.IsZero())
	require.False(t, i.Host.IsStarted(ctx))

	require.NoError(t, m.SetProcessPermission(ctx, id, PermissionBackground, true))
	require.True(t, i.Host.IsStarted(ctx))
	require.Equal(t, ProcessPolicy{Background: true, Scheduled: true}, i.ProcessStatus().Policy)
	var oplogs []database.Oplog
	require.NoError(t, db.Find(&oplogs).Error)
	require.Len(t, oplogs, 1)
	require.Equal(t, p.backgroundPermission.Key(), oplogs[0].Key)
	require.Equal(t, "true", oplogs[0].Value)

	require.NoError(t, setting.NewWoxSettingStore(db).Set(p.backgroundPermission.Key(), false))
	m.RefreshSyncedProcessPermissions(ctx, id)
	require.Equal(t, ProcessPolicy{Scheduled: true}, i.ProcessStatus().Policy)
	require.False(t, i.Host.IsStarted(ctx))
	require.Empty(t, i.GetTriggerKeywords())

	require.NoError(t, m.SetProcessPermission(ctx, id, PermissionOnDemand, true))
	require.Equal(t, ProcessPolicy{}, i.ProcessStatus().Policy)
	require.NoError(t, db.Order("id").Find(&oplogs).Error)
	require.Len(t, oplogs, 3)
	require.Equal(t, p.backgroundPermission.Key(), oplogs[1].Key)
	require.Equal(t, p.scheduledPermission.Key(), oplogs[2].Key)
	require.Equal(t, "false", oplogs[1].Value)
	require.Equal(t, "false", oplogs[2].Value)
}

func TestPeriodicScheduleAndDueExecution(t *testing.T) {
	logger = util.GetLogger()
	ctx := context.Background()
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
	m := newManager()
	settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
	m.Widgets.store = func() widgetLayoutStore { return settings.HomepageWidgetLayout }
	m.Widgets.desktopStore = nil
	ran := make(chan time.Time, 2)
	pool := NewProcessPool(func() Host {
		return &lifecycleTestHost{implementation: lifecycleManifestFixture{scheduled: func(context.Context) error {
			ran <- time.Now()
			return nil
		}}}
	})
	defer pool.Stop(ctx)

	slow := &Instance{
		Metadata: Metadata{Id: "slow", Lifecycle: &LifecycleDeclaration{Mode: LifecycleScheduled, Handler: "refresh", IntervalSeconds: 5, Reason: "Slow"}},
		Host:     &dedicatedHost{ProcessPool: pool, id: "slow"},
		process:  newProcessLifecycleWithDB("slow", db),
	}
	require.NoError(t, slow.process.scheduledPermission.SetLocal(true))
	slow.API = NewAPI(slow)
	m.lifecycle.appendPluginInstance(slow)
	require.Len(t, m.periodicPlan(time.Now(), nil), 1)

	fast := &Instance{
		Metadata: Metadata{Id: "fast", Lifecycle: &LifecycleDeclaration{Mode: LifecycleScheduled, Handler: "refresh", IntervalSeconds: 1, Reason: "Fast"}},
		Host:     &dedicatedHost{ProcessPool: pool, id: "fast"},
		process:  newProcessLifecycleWithDB("fast", db),
	}
	fast.API = NewAPI(fast)
	m.lifecycle.appendPluginInstance(fast)
	require.Len(t, m.periodicPlan(time.Now(), nil), 1)
	require.Nil(t, fast.ProcessStatus().NextRunSeconds)

	require.NoError(t, fast.process.scheduledPermission.SetLocal(true))
	now := time.Now()
	plan := m.periodicPlan(now, nil)
	require.Len(t, plan, 2)
	require.Same(t, fast, plan[0].owner)
	require.Equal(t, now.Add(time.Second), plan[0].window.Due)
	require.NotNil(t, fast.ProcessStatus().NextRunSeconds)
	require.Equal(t, 1, *fast.ProcessStatus().NextRunSeconds)

	// The same timer serves both long and sub-five-second periods.
	fast.process.mu.Lock()
	deadline := time.Now().Add(100 * time.Millisecond)
	fast.process.nextRun = deadline
	fast.process.mu.Unlock()
	m.startPeriodicScheduler()
	defer m.lifecycle.Stop(ctx)
	select {
	case started := <-ran:
		require.False(t, started.Before(deadline))
	case <-time.After(2 * time.Second):
		t.Fatal("fast scheduled plugin did not execute")
	}
	require.Eventually(t, func() bool { return fast.Host.(*dedicatedHost).current() == nil }, time.Second, time.Millisecond)
}

// The wildcard prompt names the plugin's explicit keywords so declining still leaves a way to use it.
func TestWildcardPermissionReasonMentionsExplicitKeywords(t *testing.T) {
	ctx := context.Background()
	withKeywords := &Instance{Metadata: Metadata{Id: "p", TriggerKeywords: []string{"proj", "*", " proj ", "git"}}}
	reason := wildcardPermissionReason(ctx, withKeywords)
	require.Contains(t, reason, "proj, git")
	require.NotContains(t, reason, "*, ")

	onlyGlobal := &Instance{Metadata: Metadata{Id: "q", TriggerKeywords: []string{"*"}}}
	require.NotContains(t, wildcardPermissionReason(ctx, onlyGlobal), "%s")
}

func TestProcessStatusIntervalSeconds(t *testing.T) {
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
	scheduled := &Instance{
		Metadata: Metadata{Id: "sched", Lifecycle: &LifecycleDeclaration{Mode: LifecycleScheduled, Handler: "refresh", IntervalSeconds: 60, Reason: "Sync"}},
		process:  newProcessLifecycleWithDB("sched", db),
	}
	require.Equal(t, 60, scheduled.ProcessStatus().IntervalSeconds)

	bg := &Instance{
		Metadata: Metadata{Id: "bg", Lifecycle: &LifecycleDeclaration{Mode: LifecycleBackground, Reason: "Listen"}},
		process:  newProcessLifecycleWithDB("bg", db),
	}
	require.Equal(t, 0, bg.ProcessStatus().IntervalSeconds)

	onDemand := &Instance{
		Metadata: Metadata{Id: "od"},
		process:  newProcessLifecycleWithDB("od", db),
	}
	require.Equal(t, 0, onDemand.ProcessStatus().IntervalSeconds)
}

func TestFormatScheduleInterval(t *testing.T) {
	require.Equal(t, "", FormatScheduleInterval(0, nil))
	require.Equal(t, "", FormatScheduleInterval(-5, nil))
	require.Equal(t, "Every 30 s", FormatScheduleInterval(30, nil))
	require.Equal(t, "Every 1 min", FormatScheduleInterval(60, nil))
	require.Equal(t, "Every 5 min", FormatScheduleInterval(300, nil))
	require.Equal(t, "Every 1 h", FormatScheduleInterval(3600, nil))
	require.Equal(t, "Every 1 d", FormatScheduleInterval(86400, nil))
	require.Equal(t, "Every 1m 30s", FormatScheduleInterval(90, nil))
	require.Equal(t, "Every 1h 1m", FormatScheduleInterval(3660, nil))
	require.Equal(t, "Every 1h 5s", FormatScheduleInterval(3605, nil))
	require.Equal(t, "Every 1d 1h", FormatScheduleInterval(90000, nil))

	zh := map[string]string{
		"ui_plugin_process_schedule_every_minutes": "每 %d 分钟",
		"ui_plugin_process_schedule_every":         "每 %s",
	}
	require.Equal(t, "每 1 分钟", FormatScheduleInterval(60, func(key string) string { return zh[key] }))
	require.Equal(t, "每 1m 30s", FormatScheduleInterval(90, func(key string) string { return zh[key] }))

	// Missing translation keys (like languageCatalog's underscore fallback) must not panic or produce %!(EXTRA).
	require.Equal(t, "Every 1 min", FormatScheduleInterval(60, func(key string) string { return strings.ReplaceAll(key, "_", " ") }))
	require.Equal(t, "Every 1m 30s", FormatScheduleInterval(90, func(key string) string { return strings.ReplaceAll(key, "_", " ") }))
}

func TestTrackProcessActivityWithReasonPinReasons(t *testing.T) {
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})

	inst := &Instance{
		Metadata: Metadata{Id: "sound"},
		process:  newProcessLifecycleWithDB("sound", db),
	}

	releaseAudio := inst.TrackProcessActivityWithReason(ProcessPinPlayingAudio)
	releaseWin := inst.TrackProcessActivityWithReason(ProcessPinOpenWindow)
	require.Equal(t, []ProcessPinReason{ProcessPinPlayingAudio, ProcessPinOpenWindow}, inst.ProcessStatus().PinReasons)

	releaseWin()
	require.Equal(t, []ProcessPinReason{ProcessPinPlayingAudio}, inst.ProcessStatus().PinReasons)

	releaseAudio()
	require.Empty(t, inst.ProcessStatus().PinReasons)

	releaseGeneric := inst.TrackProcessActivity()
	require.Equal(t, []ProcessPinReason{ProcessPinActiveTask}, inst.ProcessStatus().PinReasons)
	releaseGeneric()
	require.Empty(t, inst.ProcessStatus().PinReasons)
}

func TestReviewInstalledProcessDefaultChoices(t *testing.T) {
	db := openProcessPolicyTestDB(t, "policy.db", &database.WoxSetting{})
	m := newManager()
	scheduled := &Instance{
		Metadata: Metadata{
			Id:        "sched-review",
			Name:      "Scheduled Plugin",
			Lifecycle: &LifecycleDeclaration{Mode: LifecycleScheduled, Handler: "refresh", IntervalSeconds: 600, Reason: "Refresh cache"},
		},
		process: newProcessLifecycleWithDB("sched-review", db),
	}
	background := &Instance{
		Metadata: Metadata{
			Id:        "bg-review",
			Name:      "Background Plugin",
			Lifecycle: &LifecycleDeclaration{Mode: LifecycleBackground, Reason: "Stay resident"},
		},
		process: newProcessLifecycleWithDB("bg-review", db),
	}
	m.lifecycle.appendPluginInstance(scheduled)
	m.lifecycle.appendPluginInstance(background)

	var seen []ProcessReviewItem
	SetProcessReviewPresenter(func(_ context.Context, items []ProcessReviewItem) ([]bool, error) {
		seen = append(seen, items...)
		return nil, nil
	})
	t.Cleanup(func() { SetProcessReviewPresenter(nil) })

	m.reviewInstalledProcess(t.Context(), scheduled.Metadata.Id)
	m.reviewInstalledProcess(t.Context(), background.Metadata.Id)

	require.Len(t, seen, 2)
	require.Equal(t, PermissionScheduled, seen[0].Permission)
	require.True(t, seen[0].Allowed)
	require.Equal(t, PermissionBackground, seen[1].Permission)
	require.False(t, seen[1].Allowed)
}
