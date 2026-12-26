package plugin

import (
	"testing"
	"time"

	"wox/common/widget"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
)

// Inspecting a sleeping plugin reflects its live schedules without claiming or dispatching them.
func TestProcessWakeupsFollowSchedulerState(t *testing.T) {
	ctx := t.Context()
	m := newManager()
	db := openProcessPolicyTestDB(t, "wakeups.db", &database.WoxSetting{}, &database.Oplog{})
	p := newProcessLifecycleWithDB("stocks", db)
	inst := &Instance{process: p, Metadata: Metadata{Id: "stocks",
		Lifecycle: &LifecycleDeclaration{Mode: LifecycleScheduled, IntervalSeconds: 60, Reason: "Update quotes"},
		Widgets: []widget.Declaration{
			{Id: "ticker", Name: "Ticker", RefreshIntervalSeconds: 30},
			{Id: "manual", Name: "Manual"},
		},
	}}
	m.lifecycle.appendPluginInstance(inst)
	base := time.Now().Truncate(time.Millisecond)
	require.NoError(t, p.scheduledPermission.SetLocal(true))
	p.nextRun = base.Add(time.Minute)
	settings := setting.NewWoxSetting(setting.NewWoxSettingStore(db))
	layout := settings.HomepageWidgetLayout
	m.Widgets.store = func() widgetLayoutStore { return layout }
	m.Widgets.desktopStore = func() desktopWidgetLayoutStore { return settings.DesktopWidgetLayout }
	cards := widget.Layout{Enabled: true, Instances: []widget.Instance{
		{Id: "watch", PluginId: "stocks", WidgetId: "ticker", UpdatedAt: base, Background: true},
		{Id: "home", PluginId: "stocks", WidgetId: "ticker", UpdatedAt: base},
		{Id: "manual", PluginId: "stocks", WidgetId: "manual", Background: true},
	}}
	require.NoError(t, layout.Set(cards))
	scheduler := m.lifecycle.alarms
	alarmAt := base.Add(10 * time.Second)
	_, err := scheduler.Create("stocks", CreateAlarmOption{Name: "Market opens", WhenUnixMs: alarmAt.UnixMilli()})
	require.NoError(t, err)
	ephemeral := false
	_, err = scheduler.Create("stocks", CreateAlarmOption{Name: "Only while running", DelayMs: 200, PersistAcrossSessions: &ephemeral})
	require.NoError(t, err)

	wakeups := func() []ProcessWakeup { return m.ProcessWakeups(ctx, m.GetPluginInstances())["stocks"] }
	alarm := ProcessWakeup{Kind: ProcessWakeupAlarm, Name: "Market opens", At: alarmAt}
	refresh := ProcessWakeup{Kind: ProcessWakeupWidget, Name: "Ticker", At: base.Add(30 * time.Second)}
	schedule := ProcessWakeup{Kind: ProcessWakeupScheduled, Name: "Update quotes", At: p.nextRun}
	require.Equal(t, []ProcessWakeup{alarm, refresh, schedule}, wakeups())
	require.Nil(t, inst.Implementation())
	require.Zero(t, m.Widgets.attempts.Len())

	cleared, err := scheduler.Clear("stocks", "Market opens")
	require.NoError(t, err)
	require.True(t, cleared)
	m.Widgets.attempts.Store("watch", widgetAttempt{next: base.Add(2 * time.Minute)})
	refresh.At = base.Add(2 * time.Minute)
	require.Equal(t, []ProcessWakeup{schedule, refresh}, wakeups())
	p.scheduled.Store(true)
	require.Equal(t, []ProcessWakeup{refresh}, wakeups())
	m.Widgets.attempts.Store("watch", widgetAttempt{inFlight: ctx})
	require.Empty(t, wakeups())

	// The Settings preview also refreshes foreground-only widgets while the homepage strip is disabled.
	cards.Enabled = false
	require.NoError(t, layout.Set(cards))
	m.Widgets.previewChanged = func() {}
	refresh.At = base.Add(30 * time.Second)
	require.Equal(t, []ProcessWakeup{refresh}, wakeups())
	m.Widgets.previewChanged = nil
	require.Empty(t, wakeups())
	cards.Enabled = true
	require.NoError(t, layout.Set(cards))
	m.Widgets.visible = true
	require.Equal(t, []ProcessWakeup{refresh}, wakeups())
	p.manualStop.Store(true)
	require.Empty(t, wakeups())
	p.manualStop.Store(false)
	p.suspended.Store(true)
	require.Empty(t, wakeups())

	p.suspended.Store(false)
	p.scheduled.Store(false)
	m.Widgets.visible = false
	require.NoError(t, p.scheduledPermission.SetLocal(false))
	require.NoError(t, p.backgroundPermission.SetLocal(true))
	inst.recordBackgroundFailure(ctx, base)
	require.Equal(t, []ProcessWakeup{{Kind: ProcessWakeupRestart, At: base.Add(2 * time.Second)}}, wakeups())
	inst.setImplementation(&widgetFixture{})
	require.Empty(t, wakeups())
}
