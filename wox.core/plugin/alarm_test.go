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
	"wox/setting"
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

	_, err := s1.Create("timer-plugin", CreateAlarmOption{
		Name:       "timer:1",
		WhenUnixMs: now.Add(5 * time.Second).UnixMilli(),
		Data:       "tea",
	})
	require.NoError(t, err)

	var persisted database.PluginAlarm
	require.NoError(t, db.Where("plugin_id = ? AND name = ?", "timer-plugin", "timer:1").First(&persisted).Error)
	assert.Equal(t, "tea", persisted.Data)

	// Simulate Wox restart: new manager + new scheduler loads persisted alarm and wakes sleeping plugin.
	m := newManager()
	fired := make(chan PluginAlarm, 1)
	host := &lifecycleTestHost{
		implementation: alarmTestPlugin{
			onAlarm: func(_ context.Context, alarm PluginAlarm) error {
				fired <- alarm
				return nil
			},
		},
	}
	pool := NewProcessPool(func() Host { return host })
	defer pool.Stop(ctx)

	inst := &Instance{
		Metadata: Metadata{
			Id:      "timer-plugin",
			Name:    common.I18nString("Timer"),
			Runtime: string(PLUGIN_RUNTIME_WASM),
			Permissions: &MetadataPermissions{
				Capabilities: []PluginCapability{PluginCapabilityAlarm},
			},
		},
		Host:    &dedicatedHost{ProcessPool: pool, id: "timer-plugin"},
		process: newProcessLifecycle("timer-plugin"),
	}
	inst.process.policy = setting.NewLocalWoxSettingValue(setting.NewWoxSettingStore(db), "timer-plugin", ProcessPolicy{})
	inst.API = NewAPI(inst)
	m.lifecycle.appendPluginInstance(inst)

	// Advance clock past missed threshold so the alarm is overdue on startup.
	s2 := newPluginAlarmScheduler()
	s2.now = func() time.Time { return now.Add(30 * time.Second) }
	s2.Start(ctx, db, &m.lifecycle)
	defer s2.Stop()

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
	require.NoError(t, db.Model(&database.PluginAlarm{}).Where("plugin_id = ?", "timer-plugin").Count(&count).Error)
	assert.Equal(t, int64(0), count)
}

func TestRepeatingAlarmFiresOnceWhenMissedAndEphemeralClearsOnDeactivate(t *testing.T) {
	logger = util.GetLogger()
	ctx := util.NewTraceContext()
	db := openAlarmTestDB(t)
	m := newManager()

	var mu sync.Mutex
	var received []PluginAlarm
	host := &lifecycleTestHost{
		implementation: alarmTestPlugin{
			onAlarm: func(_ context.Context, alarm PluginAlarm) error {
				mu.Lock()
				received = append(received, alarm)
				mu.Unlock()
				return nil
			},
		},
	}
	pool := NewProcessPool(func() Host { return host })
	defer pool.Stop(ctx)

	inst := &Instance{
		Metadata: Metadata{Id: "rep-plugin", Name: common.I18nString("Rep"), Runtime: string(PLUGIN_RUNTIME_WASM)},
		Host:     &dedicatedHost{ProcessPool: pool, id: "rep-plugin"},
		process:  newProcessLifecycle("rep-plugin"),
	}
	inst.process.policy = setting.NewLocalWoxSettingValue(setting.NewWoxSettingStore(db), "rep-plugin", ProcessPolicy{})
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
