package wasm

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"wox/plugin"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type wasmTestWindowDriver struct {
	mu          sync.Mutex
	emit        func(plugin.WindowEvent)
	stop        sync.Once
	shown       bool
	updates     []string
	closedCount int
}

func (d *wasmTestWindowDriver) Show(plugin.WindowShowOption) error {
	d.mu.Lock()
	d.shown = true
	d.mu.Unlock()
	return nil
}

func (d *wasmTestWindowDriver) Hide() error { return nil }

func (d *wasmTestWindowDriver) Close() error {
	d.mu.Lock()
	d.closedCount++
	d.mu.Unlock()
	d.stop.Do(func() { d.emit(plugin.WindowEvent{Type: plugin.WindowEventClosed}) })
	return nil
}

func (d *wasmTestWindowDriver) SetOptions(plugin.WindowSetOptionsOption) error { return nil }
func (d *wasmTestWindowDriver) GetBounds() (*plugin.WindowBounds, *plugin.WindowBounds, error) {
	return nil, nil, nil
}
func (d *wasmTestWindowDriver) SaveFile(plugin.WindowSaveFileOption) (string, error) {
	return "", nil
}
func (d *wasmTestWindowDriver) SetContent(plugin.WindowContent) error { return nil }
func (d *wasmTestWindowDriver) UpdateContent(o plugin.WindowContentUpdateOption) error {
	d.mu.Lock()
	d.updates = append(d.updates, o.Data)
	d.mu.Unlock()
	return nil
}
func (d *wasmTestWindowDriver) ContentCommand(plugin.WindowContentCommandOption) error { return nil }
func (d *wasmTestWindowDriver) AcceptEvent(plugin.WindowEvent) bool                    { return true }

type timerBridgeAPI struct {
	*plugin.APIImpl
	t             *testing.T
	mu            sync.Mutex
	settings      map[string]string
	alarms        map[string]plugin.PluginAlarm
	toasts        []string
	playedSounds  []string
	refreshCalls  int
	clearedAlarms []string
}

func newTimerBridgeAPI(t *testing.T, inner *plugin.APIImpl) *timerBridgeAPI {
	return &timerBridgeAPI{
		APIImpl:  inner,
		t:        t,
		settings: map[string]string{},
		alarms:   map[string]plugin.PluginAlarm{},
	}
}

func (a *timerBridgeAPI) GetTranslation(_ context.Context, key string) string { return key }
func (a *timerBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}
func (a *timerBridgeAPI) IsVisible(context.Context) bool { return true }
func (a *timerBridgeAPI) RefreshQuery(context.Context, plugin.RefreshQueryParam) {
	a.mu.Lock()
	a.refreshCalls++
	a.mu.Unlock()
}
func (a *timerBridgeAPI) GetSetting(_ context.Context, key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings[key]
}
func (a *timerBridgeAPI) SetSetting(_ context.Context, option plugin.SetSettingOption) plugin.SetSettingResult {
	a.mu.Lock()
	a.settings[option.Key] = option.Value
	a.mu.Unlock()
	return plugin.SetSettingResult{Success: true}
}
func (a *timerBridgeAPI) ShowToastMsg(_ context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	a.mu.Lock()
	a.toasts = append(a.toasts, option.Message)
	a.mu.Unlock()
	return plugin.ShowToastMsgResult{Success: true}
}
func (a *timerBridgeAPI) CreateAlarm(_ context.Context, option plugin.CreateAlarmOption) plugin.CreateAlarmResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	alarm := plugin.PluginAlarm{
		Name:        option.Name,
		ScheduledAt: option.WhenUnixMs,
		PeriodMs:    option.PeriodMs,
		Data:        option.Data,
	}
	a.alarms[option.Name] = alarm
	return plugin.CreateAlarmResult{Success: true, Alarm: alarm}
}
func (a *timerBridgeAPI) ClearAlarm(_ context.Context, option plugin.ClearAlarmOption) plugin.ClearAlarmResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, existed := a.alarms[option.Name]
	delete(a.alarms, option.Name)
	a.clearedAlarms = append(a.clearedAlarms, option.Name)
	return plugin.ClearAlarmResult{Success: true, Cleared: existed}
}
func (a *timerBridgeAPI) ListAlarms(context.Context, plugin.ListAlarmsOption) plugin.ListAlarmsResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]plugin.PluginAlarm, 0, len(a.alarms))
	for _, al := range a.alarms {
		out = append(out, al)
	}
	return plugin.ListAlarmsResult{Success: true, Alarms: out}
}
func (a *timerBridgeAPI) PlayAudio(_ context.Context, option plugin.PlayAudioOption) plugin.PlayAudioResult {
	a.mu.Lock()
	a.playedSounds = append(a.playedSounds, option.Path)
	a.mu.Unlock()
	return a.APIImpl.PlayAudio(context.Background(), option)
}

func TestWasmTimerAlarmWindowAndSoundIntegration(t *testing.T) {
	timerWasmPath, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Timer", "target", "wasm32-wasip1", "release", "wox_plugin_timer.wasm"))
	require.NoError(t, err)
	if _, statErr := os.Stat(timerWasmPath); statErr != nil {
		t.Skipf("wox_plugin_timer.wasm not built at %s: %v", timerWasmPath, statErr)
	}

	initTestWoxDirs(t)
	ctx := context.Background()
	dir := stageWasmPluginDir(t, timerWasmPath, "wox_plugin_timer.wasm")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "sounds"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sounds", "chime.wav"), []byte("RIFF0000WAVE"), 0o644))

	meta := plugin.Metadata{
		Id:      "b18d674a-0ae0-4d20-bd11-c5268b069306",
		Name:    "Timer",
		Runtime: string(plugin.PLUGIN_RUNTIME_WASM),
		Entry:   "wox_plugin_timer.wasm",
		Permissions: &plugin.MetadataPermissions{
			Capabilities: []plugin.PluginCapability{
				plugin.PluginCapabilityWindow,
				plugin.PluginCapabilityAlarm,
				plugin.PluginCapabilityAudio,
			},
		},
	}
	instance := &plugin.Instance{Metadata: meta, PluginDirectory: dir}
	baseAPI := plugin.NewAPI(instance).(*plugin.APIImpl)
	bridge := newTimerBridgeAPI(t, baseAPI)
	instance.API = bridge

	host := &WasmHost{maxMemoryPages: 1024}
	require.NoError(t, host.Start(ctx))
	t.Cleanup(func() { host.Stop(context.Background()) })

	loaded, err := host.LoadPlugin(ctx, meta, dir)
	require.NoError(t, err)
	wp := loaded.(*WasmPlugin)
	require.NoError(t, wp.InitWithError(ctx, plugin.InitParams{
		API:             bridge,
		PluginDirectory: dir,
	}))

	// 1. CreateWindow failure path must not deadlock callGate when Release runs synchronously.
	plugin.SetWindowFactory(func(string, plugin.CreateWindowOption, func(plugin.WindowEvent), func(string) string) (plugin.WindowDriver, error) {
		return nil, errors.New("window factory disabled")
	})
	t.Cleanup(func() { plugin.SetWindowFactory(nil) })

	resp, err := wp.QueryWithError(ctx, plugin.Query{Id: "q1", SessionId: "s1", Search: "5m tea"})
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	require.NotEmpty(t, resp.Results[0].Actions)
	startPinnedID := resp.Results[0].Actions[0].Id

	doneCh := make(chan struct{})
	go func() {
		wp.CreateActionProxy(startPinnedID)(ctx, plugin.ActionContext{ResultId: resp.Results[0].Id})
		close(doneCh)
	}()
	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		t.Fatal("CreateWindow error path deadlocked callGate")
	}

	// Clean up that timer and test the live window lifecycle.
	resp, err = wp.QueryWithError(ctx, plugin.Query{Id: "q2", SessionId: "s1", Search: ""})
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	deleteActionID := resp.Results[0].Actions[3].Id
	wp.CreateActionProxy(deleteActionID)(ctx, plugin.ActionContext{ResultId: resp.Results[0].Id})

	// 2. Live PluginWindow create -> show -> update -> hover -> close.
	var driver *wasmTestWindowDriver
	var winID string
	plugin.SetWindowFactory(func(id string, _ plugin.CreateWindowOption, emit func(plugin.WindowEvent), _ func(string) string) (plugin.WindowDriver, error) {
		winID = id
		driver = &wasmTestWindowDriver{emit: emit}
		return driver, nil
	})

	resp, err = wp.QueryWithError(ctx, plugin.Query{Id: "q3", SessionId: "s1", Search: "1m coffee"})
	require.NoError(t, err)
	startPinnedID = resp.Results[0].Actions[0].Id
	wp.CreateActionProxy(startPinnedID)(ctx, plugin.ActionContext{ResultId: resp.Results[0].Id})

	require.NotNil(t, driver)
	driver.mu.Lock()
	assert.True(t, driver.shown)
	assert.NotEmpty(t, driver.updates)
	var tree map[string]any
	require.NoError(t, json.Unmarshal([]byte(driver.updates[len(driver.updates)-1]), &tree))
	driver.mu.Unlock()

	// Verify persistent alarm was scheduled.
	bridge.mu.Lock()
	var timerAlarmName string
	for name := range bridge.alarms {
		if name != "ui_tick" {
			timerAlarmName = name
		}
	}
	bridge.mu.Unlock()
	require.NotEmpty(t, timerAlarmName)

	// Simulate hover -> WindowContentUpdate adds close button, then close via woxview_event.
	require.NotEmpty(t, winID)
	driver.emit(plugin.WindowEvent{
		Type:     plugin.WindowEventWoxView,
		WindowID: winID,
		Data:     json.RawMessage(`{"Handler":"hover","Args":[true]}`),
	})
	require.Eventually(t, func() bool {
		driver.mu.Lock()
		defer driver.mu.Unlock()
		return len(driver.updates) >= 2
	}, 2*time.Second, 20*time.Millisecond)

	// 3. Fire alarm -> closes window, plays configured sound, shows finish toast, clears activeTimers.
	bridge.mu.Lock()
	bridge.settings["completionSound"] = "chime"
	bridge.mu.Unlock()
	require.NoError(t, wp.RunAlarm(ctx, plugin.PluginAlarm{Name: timerAlarmName}))

	bridge.mu.Lock()
	assert.Equal(t, []string{"sounds/chime.wav"}, bridge.playedSounds)
	assert.NotEmpty(t, bridge.toasts)
	assert.Equal(t, "[]", bridge.settings["activeTimers"])
	bridge.mu.Unlock()
	driver.mu.Lock()
	assert.GreaterOrEqual(t, driver.closedCount, 1)
	driver.mu.Unlock()

	// 4. Invoke manifest tool start_timer.
	toolRes := wp.InvokeManifestTool(ctx, "tool_start_timer", plugin.InvokePluginToolHandlerOption{
		Arguments: map[string]any{"duration_seconds": 15, "note": "standup"},
	})
	require.Nil(t, toolRes.Error)
	require.NotEmpty(t, toolRes.Output["timer_id"])
}
