package plugin

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"wox/common"
	"wox/database"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type alarmTestPlugin struct {
	lifecycleTestPlugin
	onAlarm func(context.Context, PluginAlarm) error
}

func (p alarmTestPlugin) RunAlarm(ctx context.Context, alarm PluginAlarm) error {
	if p.onAlarm != nil {
		return p.onAlarm(ctx, alarm)
	}
	return nil
}

func openAlarmTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "alarms.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}, &database.PluginAlarm{}))
	return db
}

func TestAlarmCapabilityAndValidation(t *testing.T) {
	denied := NewAPI(sandboxedInstance("no-alarm", nil))
	assert.Contains(t, denied.CreateAlarm(context.Background(), CreateAlarmOption{Name: "a", DelayMs: 1000}).ErrMsg, "permission denied")
	assert.Contains(t, denied.ListAlarms(context.Background(), ListAlarmsOption{}).ErrMsg, "permission denied")

	s := newPluginAlarmScheduler()
	_, err := s.Create("p1", CreateAlarmOption{Name: " ", DelayMs: 1000})
	assert.Error(t, err)
	_, err = s.Create("p1", CreateAlarmOption{Name: "both", WhenUnixMs: 1000, DelayMs: 1000})
	assert.Error(t, err)
	_, err = s.Create("p1", CreateAlarmOption{Name: "none"})
	assert.Error(t, err)
	_, err = s.Create("p1", CreateAlarmOption{Name: "too-fast-persist", PeriodMs: 5000})
	assert.Error(t, err)

	ephemeral := false
	alarm, err := s.Create("p1", CreateAlarmOption{Name: "ui_tick", PeriodMs: 1000, PersistAcrossSessions: &ephemeral})
	require.NoError(t, err)
	assert.Equal(t, int64(1000), alarm.PeriodMs)

	for i := 0; i < maxAlarmsPerPlugin-1; i++ {
		_, err = s.Create("p1", CreateAlarmOption{Name: fmt.Sprintf("a-%d", i), DelayMs: 60_000})
		require.NoError(t, err)
	}
	// Overwriting existing name succeeds even at quota.
	_, err = s.Create("p1", CreateAlarmOption{Name: "a-0", DelayMs: 120_000})
	require.NoError(t, err)
	// Adding one more distinct alarm exceeds quota.
	_, err = s.Create("p1", CreateAlarmOption{Name: "overflow", DelayMs: 60_000})
	assert.Error(t, err)
}

func TestAlarmPersistenceRestartWakesOnDemandPlugin(t *testing.T) {
	logger = util.GetLogger()
	ctx := util.NewTraceContext()
	db := openAlarmTestDB(t)

	now := time.Unix(1_700_000_000, 0)
	s1 := newPluginAlarmScheduler()
	s1.db = db
	s1.now = func() time.Time { return now }

	_, err := s1.Create("alarm-demo", CreateAlarmOption{
		Name:       "timer:1",
		WhenUnixMs: now.Add(5 * time.Second).UnixMilli(),
		Data:       "tea",
	})
	require.NoError(t, err)

	var persisted database.PluginAlarm
	require.NoError(t, db.Where("plugin_id = ? AND name = ?", "alarm-demo", "timer:1").First(&persisted).Error)
	assert.Equal(t, "tea", persisted.Data)

	// Simulate Wox restart: new manager + new scheduler loads persisted alarm and wakes sleeping plugin.
	m := newManager()
	fired := make(chan PluginAlarm, 1)
	implementation := alarmTestPlugin{
		onAlarm: func(_ context.Context, alarm PluginAlarm) error {
			fired <- alarm
			return nil
		},
	}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: implementation} })
	defer pool.Stop(ctx)

	inst := &Instance{
		Metadata: Metadata{
			Id:      "alarm-demo",
			Name:    common.I18nString("Alarm Demo"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
			Permissions: &MetadataPermissions{
				Capabilities: []PluginCapability{PluginCapabilityAlarm},
			},
		},
		Host:    &dedicatedHost{ProcessPool: pool, id: "alarm-demo"},
		process: newProcessLifecycleWithDB("alarm-demo", db),
	}
	inst.API = NewAPI(inst)

	// Advance clock past missed threshold so the alarm is overdue on startup.
	s2 := m.lifecycle.alarms
	inst.process.manualStop.Store(true)
	s2.now = func() time.Time { return now.Add(30 * time.Second) }
	s2.Start(ctx, db, &m.lifecycle)
	defer s2.Stop()
	// Metadata can arrive after the alarm database is loaded.
	require.True(t, m.lifecycle.appendPluginInstance(inst))

	// The stopped owner keeps its overdue one-shot until admission resumes.
	s2.fireDueAlarms(ctx)
	_, runnable := s2.nextRunnableDeadline()
	require.False(t, runnable)
	_, pending, err := s2.Get("alarm-demo", "timer:1")
	require.NoError(t, err)
	require.True(t, pending)
	require.NoError(t, db.Where("plugin_id = ? AND name = ?", "alarm-demo", "timer:1").First(&persisted).Error)
	m.lifecycle.resumeProcessWakeups(inst.process)

	select {
	case got := <-fired:
		assert.Equal(t, "timer:1", got.Name)
		assert.Equal(t, "tea", got.Data)
		assert.True(t, got.Missed)
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for persisted alarm to wake on-demand plugin")
	}

	// One-shot alarm is deleted from DB once dispatched.
	var count int64
	require.NoError(t, db.Model(&database.PluginAlarm{}).Where("plugin_id = ?", "alarm-demo").Count(&count).Error)
	assert.Equal(t, int64(0), count)
	require.Eventually(t, func() bool { return s2.dispatching.Len() == 0 }, time.Second, time.Millisecond)
}

func TestRepeatingAlarmFiresOnceWhenMissedAndEphemeralClearsOnDeactivate(t *testing.T) {
	logger = util.GetLogger()
	ctx := util.NewTraceContext()
	db := openAlarmTestDB(t)
	m := newManager()

	var mu sync.Mutex
	var received []PluginAlarm
	implementation := alarmTestPlugin{
		onAlarm: func(_ context.Context, alarm PluginAlarm) error {
			mu.Lock()
			received = append(received, alarm)
			mu.Unlock()
			return nil
		},
	}
	pool := NewProcessPool(func() Host { return &lifecycleTestHost{implementation: implementation} })
	defer pool.Stop(ctx)

	inst := &Instance{
		Metadata: Metadata{Id: "rep-plugin", Name: common.I18nString("Rep"), Runtime: string(PLUGIN_RUNTIME_WASM)},
		Host:     &dedicatedHost{ProcessPool: pool, id: "rep-plugin"},
		process:  newProcessLifecycleWithDB("rep-plugin", db),
	}
	inst.API = NewAPI(inst)
	m.lifecycle.appendPluginInstance(inst)

	now := time.Unix(1_700_000_000, 0)
	s := newPluginAlarmScheduler()
	s.now = func() time.Time { return now }
	s.db = db
	s.lifecycle = &m.lifecycle

	// Create repeating alarm due 5 minutes ago -> should fire at most once and reschedule to now + 60s.
	_, err := s.Create("rep-plugin", CreateAlarmOption{
		Name:       "sync",
		WhenUnixMs: now.Add(-5 * time.Minute).UnixMilli(),
		PeriodMs:   60_000,
	})
	require.NoError(t, err)

	s.fireDueAlarms(ctx)
	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(received) == 1
	}, 2*time.Second, 20*time.Millisecond)

	require.Eventually(t, func() bool { return s.dispatching.Len() == 0 }, time.Second, time.Millisecond)
	mu.Lock()
	assert.True(t, received[0].Missed)
	mu.Unlock()

	next, found, err := s.Get("rep-plugin", "sync")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, now.Add(60*time.Second).UnixMilli(), next.ScheduledAt)

	// Ephemeral alarm clears when ClearEphemeralForPlugin is called, while persisted alarm remains.
	ephemeral := false
	_, err = s.Create("rep-plugin", CreateAlarmOption{Name: "ui_tick", PeriodMs: 1000, PersistAcrossSessions: &ephemeral})
	require.NoError(t, err)
	s.ClearEphemeralForPlugin("rep-plugin")
	_, foundTick, err := s.Get("rep-plugin", "ui_tick")
	require.NoError(t, err)
	assert.False(t, foundTick)
	_, foundSync, err := s.Get("rep-plugin", "sync")
	require.NoError(t, err)
	assert.True(t, foundSync)

	// Uninstall cleanup removes all alarms for the plugin.
	s.DeleteAllForPlugin("rep-plugin")
	assert.Empty(t, s.List("rep-plugin"))
}

// A pending dispatch must keep the shared host alive when another dispatch finishes.
func TestAlarmOverlappingDispatchKeepsHostAlive(t *testing.T) {
	logger = util.GetLogger()
	db := openAlarmTestDB(t)
	m := newManager()
	ctx := t.Context()
	entered := make(chan struct{})
	unblock := make(chan struct{})
	implementation := alarmTestPlugin{onAlarm: func(_ context.Context, alarm PluginAlarm) error {
		if alarm.Name == "still-running" {
			close(entered)
			<-unblock
		}
		return nil
	}}
	pool := NewProcessPoolWithoutStandby(func() Host { return &lifecycleTestHost{implementation: implementation} })
	defer pool.Stop(ctx)
	inst := &Instance{
		Metadata: Metadata{Id: "alarm-demo", Name: "Alarm Demo", Runtime: string(PLUGIN_RUNTIME_WASM)},
		Host:     &dedicatedHost{ProcessPool: pool, id: "alarm-demo"},
		process:  newProcessLifecycleWithDB("alarm-demo", db),
	}
	inst.API = NewAPI(inst)
	m.lifecycle.appendPluginInstance(inst)
	s := m.lifecycle.alarms
	s.db = db
	s.lifecycle = &m.lifecycle
	now := time.Now()
	s.now = func() time.Time { return now }
	for _, name := range []string{"still-running", "short"} {
		_, err := s.Create("alarm-demo", CreateAlarmOption{Name: name, WhenUnixMs: now.Add(time.Minute).UnixMilli()})
		require.NoError(t, err)
	}
	now = now.Add(2 * time.Minute)
	dispatch := func(name string) {
		a, _ := s.alarms.Load(alarmMapKey("alarm-demo", name))
		s.dispatchAlarm(ctx, &m.lifecycle, inst, a)
	}
	done := make(chan struct{})
	go func() { defer close(done); dispatch("still-running") }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("did not start")
	}
	dispatch("short")
	alive := inst.Implementation() != nil
	close(unblock)
	<-done
	require.True(t, alive, "host retired while another persistent alarm was still running")
	require.Nil(t, inst.Implementation())
}

// A failed wake must preserve the persisted one-shot, without spinning or replacing a newer timer.
func TestAlarmRetryAfterFailedWake(t *testing.T) {
	logger = util.GetLogger()
	ctx := t.Context()
	db := openAlarmTestDB(t)
	m := newManager()
	var implementation Plugin = &fakeLifecyclePlugin{initErr: fmt.Errorf("failed init")}
	pool := NewProcessPoolWithoutStandby(func() Host { return &lifecycleTestHost{implementation: implementation} })
	defer pool.Stop(ctx)
	inst := &Instance{
		Metadata: Metadata{Id: "alarm-demo", Name: "Alarm Demo", Runtime: string(PLUGIN_RUNTIME_WASM)},
		Host:     &dedicatedHost{ProcessPool: pool, id: "alarm-demo"},
		process:  newProcessLifecycleWithDB("alarm-demo", db),
	}
	inst.API = NewAPI(inst)
	require.True(t, m.lifecycle.appendPluginInstance(inst))
	s := m.lifecycle.alarms
	s.db, s.lifecycle = db, &m.lifecycle
	now := time.Now()
	s.now = func() time.Time { return now }
	original, err := s.Create("alarm-demo", CreateAlarmOption{Name: "tea", DelayMs: 5000})
	require.NoError(t, err)
	now = now.Add(6 * time.Second)
	key := alarmMapKey("alarm-demo", "tea")
	entry, _ := s.alarms.Load(key)
	s.dispatchAlarm(ctx, &m.lifecycle, inst, entry)
	var stored database.PluginAlarm
	require.NoError(t, db.First(&stored).Error)
	require.Equal(t, original.ScheduledAt, stored.ScheduledAt)
	retry, ok := s.nextRunnableDeadline()
	require.True(t, ok)
	require.Equal(t, now.Add(time.Minute).UnixMilli(), retry)
	wakeups := map[string][]ProcessWakeup{"alarm-demo": nil}
	s.appendProcessWakeups(wakeups)
	require.Equal(t, []ProcessWakeup{{Kind: ProcessWakeupAlarm, Name: "tea", At: time.UnixMilli(retry)}}, wakeups["alarm-demo"])

	var fired []PluginAlarm
	implementation = alarmTestPlugin{onAlarm: func(_ context.Context, a PluginAlarm) error {
		fired = append(fired, a)
		return nil
	}}
	now = now.Add(time.Minute)
	current, _ := s.alarms.Load(key)
	s.dispatchAlarm(ctx, &m.lifecycle, inst, current)
	s.dispatchAlarm(ctx, &m.lifecycle, inst, entry)
	require.Len(t, fired, 1)
	require.True(t, fired[0].Missed)
	require.Equal(t, original.ScheduledAt, fired[0].ScheduledAt)
	require.Empty(t, s.List("alarm-demo"))
}
