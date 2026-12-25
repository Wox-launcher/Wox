package launcher

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	woxplugin "wox/plugin"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

// runtimeBlockingSettingsService blocks one selected operation after notifying the test.
type runtimeBlockingSettingsService struct {
	entered   chan<- struct{}
	release   <-chan struct{}
	operation string
	statuses  []contract.RuntimeStatus
}

func (b *runtimeBlockingSettingsService) RuntimeStatuses(_ context.Context, _ string) ([]contract.RuntimeStatus, error) {
	if b.operation == "status" {
		close(b.entered)
		<-b.release
	}
	return append([]contract.RuntimeStatus(nil), b.statuses...), nil
}

func (b *runtimeBlockingSettingsService) RestartRuntime(_ context.Context, _ string, _ string) error {
	if b.operation == "restart" {
		close(b.entered)
		<-b.release
	}
	return nil
}

func (b *runtimeBlockingSettingsService) RefreshRuntime(_ context.Context, _ string, _ string) error {
	if b.operation == "refresh" {
		close(b.entered)
		<-b.release
	}
	return nil
}

type fakeRuntimeSettingsService struct {
	statuses   []contract.RuntimeStatus
	statusErr  error
	restartErr error
}

func runtimeSnapshotOnUI(ui *testUIRunner, c *runtimeSettingsController) runtimeSettingsSnapshot {
	var snapshot runtimeSettingsSnapshot
	ui.Do(func() {
		snapshot = c.Snapshot()
	})
	return snapshot
}

func (f *fakeRuntimeSettingsService) RuntimeStatuses(_ context.Context, _ string) ([]contract.RuntimeStatus, error) {
	return append([]contract.RuntimeStatus(nil), f.statuses...), f.statusErr
}

func (f *fakeRuntimeSettingsService) RestartRuntime(_ context.Context, _ string, _ string) error {
	return f.restartErr
}

func (f *fakeRuntimeSettingsService) RefreshRuntime(_ context.Context, _ string, _ string) error {
	return f.restartErr
}

func TestRuntimeControllerReloadSuccess(t *testing.T) {
	invalidateCalled := 0
	deps := CommonDeps{
		Invalidate: func() { invalidateCalled++ },
		Translate:  func(s string) string { return s },
	}
	c := newRuntimeSettingsController(deps)
	pluginNames := []string{"Plugin A"}
	service := &fakeRuntimeSettingsService{statuses: []contract.RuntimeStatus{
		{Runtime: "NODEJS", CanRestart: true, LoadedPluginNames: pluginNames},
		{Runtime: "PYTHON", CanRestart: false},
	}}
	c.Reload(context.Background(), service, "session")
	pluginNames[0] = "Changed"
	snap := c.Snapshot()
	if len(snap.Statuses) != 2 {
		t.Fatalf("Statuses len = %d, want 2", len(snap.Statuses))
	}
	if !snap.Loaded {
		t.Fatalf("Loaded should be true after successful reload")
	}
	if snap.Error != "" {
		t.Fatalf("Error should be empty, got %q", snap.Error)
	}
	if snap.Loading {
		t.Fatalf("Loading should be false after reload completes")
	}
	if len(snap.Statuses[0].LoadedPluginNames) != 1 || snap.Statuses[0].LoadedPluginNames[0] != "Plugin A" {
		t.Fatalf("LoadedPluginNames should be isolated from service-owned slices: %+v", snap.Statuses[0].LoadedPluginNames)
	}
	if invalidateCalled < 2 {
		t.Fatalf("Invalidate should be called at least twice, got %d", invalidateCalled)
	}
}

func TestRuntimeControllerReloadError(t *testing.T) {
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }}
	c := newRuntimeSettingsController(deps)
	service := &fakeRuntimeSettingsService{statusErr: errors.New("network down")}
	c.Reload(context.Background(), service, "session")
	snap := c.Snapshot()
	if snap.Error == "" {
		t.Fatalf("Error should be recorded, got empty")
	}
	if snap.Loaded {
		t.Fatalf("Loaded should be false after error")
	}
	if snap.Loading {
		t.Fatalf("Loading should be false after error")
	}
}

func TestRuntimeControllerRestartSetsRestartingThenClears(t *testing.T) {
	ui := &testUIRunner{}
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: ui.Run}
	c := newRuntimeSettingsController(deps)

	// Seed statuses with a restartable Node.js host.
	enteredPost := make(chan struct{})
	releasePost := make(chan struct{})
	blockingService := &runtimeBlockingSettingsService{
		entered:   enteredPost,
		release:   releasePost,
		operation: "restart",
		statuses:  []contract.RuntimeStatus{{Runtime: "NODEJS", CanRestart: true}},
	}
	c.Reload(context.Background(), blockingService, "session")

	reloadCalled := make(chan struct{})
	var reloadOnce sync.Once
	reloadAfter := func() {
		reloadOnce.Do(func() { close(reloadCalled) })
	}

	c.Restart(context.Background(), blockingService, "session", "nodejs", reloadAfter)

	// Restarting must be set immediately after Restart returns.
	if got := runtimeSnapshotOnUI(ui, c).Restarting; got != "NODEJS" {
		t.Fatalf("Restarting = %q, want NODEJS", got)
	}

	// Wait for the goroutine to enter Post; then release it so it can clear restarting
	// and call reloadAfter.
	select {
	case <-enteredPost:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for restart Post to be entered")
	}
	close(releasePost)

	select {
	case <-reloadCalled:
	case <-time.After(2 * time.Second):
		t.Fatalf("reloadAfter was not invoked after restart completed")
	}

	// Give the goroutine a moment to finish clearing restarting after reloadAfter.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runtimeSnapshotOnUI(ui, c).Restarting == "" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := runtimeSnapshotOnUI(ui, c).Restarting; got != "" {
		t.Fatalf("Restarting = %q after goroutine completed, want empty", got)
	}
}

func TestRuntimeControllerRestartRejectsWhenAlreadyRestarting(t *testing.T) {
	ui := &testUIRunner{}
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: ui.Run}
	c := newRuntimeSettingsController(deps)

	enteredPost := make(chan struct{})
	releasePost := make(chan struct{})
	blockingService := &runtimeBlockingSettingsService{
		entered:   enteredPost,
		release:   releasePost,
		operation: "restart",
		statuses:  []contract.RuntimeStatus{{Runtime: "NODEJS", CanRestart: true}},
	}
	c.Reload(context.Background(), blockingService, "session")

	c.Restart(context.Background(), blockingService, "session", "nodejs", nil)
	if got := runtimeSnapshotOnUI(ui, c).Restarting; got != "NODEJS" {
		t.Fatalf("first Restart should set Restarting = NODEJS, got %q", got)
	}

	// Wait until the first restart's Post is in flight so the second call races
	// against a controller that is actively restarting.
	select {
	case <-enteredPost:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for first restart Post to be entered")
	}

	// Track reloadAfter invocations: the second Restart must not call reloadAfter
	// because it should no-op.
	secondReload := make(chan struct{}, 1)
	secondReloadAfter := func() {
		select {
		case secondReload <- struct{}{}:
		default:
		}
	}
	c.Restart(context.Background(), blockingService, "session", "nodejs", secondReloadAfter)

	// Second Restart should leave Restarting unchanged (still NODEJS from first call)
	// and not invoke secondReloadAfter. Give it a brief moment in case of scheduling.
	select {
	case <-secondReload:
		t.Fatalf("second Restart while already restarting must not call reloadAfter")
	case <-time.After(50 * time.Millisecond):
	}

	// Release the first restart so the goroutine cleans up.
	close(releasePost)
	if got := runtimeSnapshotOnUI(ui, c).Restarting; got != "" {
		// Spin briefly because the goroutine may need a moment to clear.
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) && runtimeSnapshotOnUI(ui, c).Restarting != "" {
			time.Sleep(5 * time.Millisecond)
		}
		if got = runtimeSnapshotOnUI(ui, c).Restarting; got != "" {
			t.Fatalf("Restarting = %q after release, want empty", got)
		}
	}
}

func TestRuntimeControllerRefreshSetsRefreshingThenClears(t *testing.T) {
	ui := &testUIRunner{}
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: ui.Run}
	c := newRuntimeSettingsController(deps)

	enteredPost := make(chan struct{})
	releasePost := make(chan struct{})
	blockingService := &runtimeBlockingSettingsService{
		entered:   enteredPost,
		release:   releasePost,
		operation: "refresh",
		statuses:  []contract.RuntimeStatus{{Runtime: "PYTHON", CanRestart: false}},
	}
	c.Reload(context.Background(), blockingService, "session")

	reloadCalled := make(chan struct{})
	var reloadOnce sync.Once
	reloadAfter := func() {
		reloadOnce.Do(func() { close(reloadCalled) })
	}

	c.Refresh(context.Background(), blockingService, "session", "python", reloadAfter)

	if got := runtimeSnapshotOnUI(ui, c).Refreshing; got != "PYTHON" {
		t.Fatalf("Refreshing = %q, want PYTHON", got)
	}

	select {
	case <-enteredPost:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for refresh Post to be entered")
	}
	close(releasePost)

	select {
	case <-reloadCalled:
	case <-time.After(2 * time.Second):
		t.Fatalf("reloadAfter was not invoked after refresh completed")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runtimeSnapshotOnUI(ui, c).Refreshing == "" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := runtimeSnapshotOnUI(ui, c).Refreshing; got != "" {
		t.Fatalf("Refreshing = %q after goroutine completed, want empty", got)
	}
}

func TestRuntimeControllerRefreshRejectsWhenAlreadyRefreshing(t *testing.T) {
	ui := &testUIRunner{}
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: ui.Run}
	c := newRuntimeSettingsController(deps)

	enteredPost := make(chan struct{})
	releasePost := make(chan struct{})
	blockingService := &runtimeBlockingSettingsService{
		entered:   enteredPost,
		release:   releasePost,
		operation: "refresh",
		statuses:  []contract.RuntimeStatus{{Runtime: "PYTHON"}},
	}
	c.Reload(context.Background(), blockingService, "session")

	c.Refresh(context.Background(), blockingService, "session", "python", nil)
	if got := runtimeSnapshotOnUI(ui, c).Refreshing; got != "PYTHON" {
		t.Fatalf("first Refresh should set Refreshing = PYTHON, got %q", got)
	}

	select {
	case <-enteredPost:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for first refresh Post to be entered")
	}

	secondReload := make(chan struct{}, 1)
	c.Refresh(context.Background(), blockingService, "session", "python", func() {
		select {
		case secondReload <- struct{}{}:
		default:
		}
	})

	select {
	case <-secondReload:
		t.Fatalf("second Refresh while already refreshing must not call reloadAfter")
	case <-time.After(50 * time.Millisecond):
	}

	close(releasePost)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && runtimeSnapshotOnUI(ui, c).Refreshing != "" {
		time.Sleep(5 * time.Millisecond)
	}
	if got := runtimeSnapshotOnUI(ui, c).Refreshing; got != "" {
		t.Fatalf("Refreshing = %q after release, want empty", got)
	}
}

func TestRuntimeControllerRefreshKeepsCardStatusWithoutBannerWhenReadyCheckFails(t *testing.T) {
	ui := &testUIRunner{}
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: ui.Run}
	c := newRuntimeSettingsController(deps)
	service := &fakeRuntimeSettingsService{statuses: []contract.RuntimeStatus{
		{Runtime: "PYTHON", StatusCode: "unsupported_version", CanRestart: false},
	}}
	c.Reload(context.Background(), service, "session")

	c.Refresh(context.Background(), service, "session", "python", nil)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && runtimeSnapshotOnUI(ui, c).Refreshing != "" {
		time.Sleep(5 * time.Millisecond)
	}
	snap := runtimeSnapshotOnUI(ui, c)
	if snap.Refreshing != "" {
		t.Fatalf("Refreshing = %q, want empty", snap.Refreshing)
	}
	if snap.Error != "" {
		t.Fatalf("Error = %q, want empty so unsupported Python does not flash a banner", snap.Error)
	}
	if len(snap.Statuses) != 1 || snap.Statuses[0].StatusCode != "unsupported_version" {
		t.Fatalf("Statuses = %+v, want unsupported Python card", snap.Statuses)
	}
}

type fakeRuntimeProcessService struct {
	fakeRuntimeSettingsService
	summary     contract.RuntimeProcessSummary
	summaryErr  error
	controlErr  error
	onDemandErr error
	controlled  []string
	onDemanded  []string
}

func (f *fakeRuntimeProcessService) RuntimePluginProcesses(context.Context, string) (contract.RuntimeProcessSummary, error) {
	return f.summary, f.summaryErr
}

func (f *fakeRuntimeProcessService) ControlPluginProcess(_ context.Context, _ string, pluginID string, restart bool) error {
	op := "stop:" + pluginID
	if restart {
		op = "restart:" + pluginID
	}
	f.controlled = append(f.controlled, op)
	return f.controlErr
}

func (f *fakeRuntimeProcessService) SetPluginProcessOnDemand(_ context.Context, _ string, pluginID string) error {
	f.onDemanded = append(f.onDemanded, pluginID)
	return f.onDemandErr
}

func (f *fakeRuntimeProcessService) PluginSettingsDetail(context.Context, string, string) (contract.PluginCatalogItem, error) {
	return contract.PluginCatalogItem{}, nil
}

func TestRuntimeControllerProcessesFilterSortAndControl(t *testing.T) {
	ui := &testUIRunner{}
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: ui.Run}
	c := newRuntimeSettingsController(deps)
	service := &fakeRuntimeProcessService{
		summary: contract.RuntimeProcessSummary{
			RunningCount: 2,
			StandbyCount: 1,
			TotalBytes:   60 << 20,
			Items: []contract.PluginProcessItem{
				{PluginID: "sleeping", Name: "Zeta", Runtime: "python", Snapshot: woxplugin.ProcessSnapshot{State: woxplugin.ProcessSleeping, PeakBytes: 5 << 20}},
				{PluginID: "low", Name: "Beta", Runtime: "nodejs", Snapshot: woxplugin.ProcessSnapshot{State: woxplugin.ProcessRunning, PID: 101, MemoryBytes: 10 << 20, CPUPercent: 8.5}},
				{PluginID: "high", Name: "Alpha", Runtime: "nodejs", Snapshot: woxplugin.ProcessSnapshot{State: woxplugin.ProcessBackground, PID: 102, MemoryBytes: 50 << 20, CPUPercent: 1.2, Policy: woxplugin.ProcessPolicy{Background: true}}},
			},
		},
	}
	invalidatedCache := 0
	c.services = service
	c.processServices = service
	c.lifecycleCtx = context.Background()
	c.invalidatePluginCache = func() { invalidatedCache++ }
	c.language = &languageCatalog{translations: map[string]string{
		"ui_runtime_processes_overview":       "%d running · %d standby · %.1f MB total",
		"ui_runtime_processes_filter_running": "Running",
		"ui_runtime_processes_filter_all":     "All",
		"ui_runtime_processes_sort_memory":    "Memory",
		"ui_runtime_processes_sort_cpu":       "CPU",
		"ui_runtime_processes_sort_name":      "Name",
		"ui_plugin_process_background":        "Background",
		"ui_plugin_process_running":           "Running",
		"ui_plugin_process_sleeping":          "Sleeping",
		"ui_plugin_process_idle":              "Idle %d s",
	}}
	opened := ""
	c.openPluginSettings = func(id string) { opened = id }
	c.ReloadProcesses(context.Background(), service, "session")

	snap := runtimeSnapshotOnUI(ui, c)
	rows := c.runtimeProcessRows(settingsSnapshot{runtime: snap}, 1)
	if len(rows) != 2 || rows[0].ID != "high" || rows[1].ID != "low" {
		t.Fatalf("running memory-sorted rows = %+v, want [high, low]", rows)
	}
	rows[0].OnOpenSettings()
	if opened != "high" {
		t.Fatalf("opened plugin = %q, want high", opened)
	}

	c.SetProcessSort(runtimeProcessSortMemory)
	snap = runtimeSnapshotOnUI(ui, c)
	rows = c.runtimeProcessRows(settingsSnapshot{runtime: snap}, 1)
	if !snap.ProcessSortReversed || len(rows) != 2 || rows[0].ID != "low" {
		t.Fatalf("second memory click should show the smallest process first: %+v", rows)
	}

	c.SetProcessSort(runtimeProcessSortCPU)
	snap = runtimeSnapshotOnUI(ui, c)
	rows = c.runtimeProcessRows(settingsSnapshot{runtime: snap}, 1)
	if len(rows) != 2 || rows[0].ID != "low" || rows[1].ID != "high" {
		t.Fatalf("running cpu-sorted rows = %+v, want [low, high]", rows)
	}

	c.SetProcessFilter(runtimeProcessFilterAll)
	c.SetProcessSort(runtimeProcessSortName)
	snap = runtimeSnapshotOnUI(ui, c)
	rows = c.runtimeProcessRows(settingsSnapshot{runtime: snap}, 1)
	if len(rows) != 3 || rows[0].ID != "high" || rows[1].ID != "low" || rows[2].ID != "sleeping" {
		t.Fatalf("all name-sorted rows = %+v, want [high, low, sleeping]", rows)
	}

	c.SetProcessSort(runtimeProcessSortName)
	snap = runtimeSnapshotOnUI(ui, c)
	rows = c.runtimeProcessRows(settingsSnapshot{runtime: snap}, 1)
	if !snap.ProcessSortReversed || len(rows) != 3 || rows[0].ID != "sleeping" {
		t.Fatalf("descending names: %+v", rows)
	}
	c.SetProcessSort(runtimeProcessSortCPU)
	c.SetProcessSort(runtimeProcessSortCPU)
	snap = runtimeSnapshotOnUI(ui, c)
	rows = c.runtimeProcessRows(settingsSnapshot{runtime: snap}, 1)
	if !snap.ProcessSortReversed || len(rows) != 3 || rows[0].ID != "high" || rows[2].ID != "sleeping" {
		t.Fatalf("ascending CPU must keep unmeasured processes last: %+v", rows)
	}

	c.SwitchProcessOnDemand("high")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (runtimeSnapshotOnUI(ui, c).ProcessAction != "" || invalidatedCache == 0) {
		time.Sleep(5 * time.Millisecond)
	}
	if invalidatedCache != 1 || len(service.onDemanded) != 1 || service.onDemanded[0] != "high" {
		t.Fatalf("on-demand switch did not run/invalidate cache: invalidated=%d calls=%v", invalidatedCache, service.onDemanded)
	}

	c.ControlProcess("low", false)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (runtimeSnapshotOnUI(ui, c).ProcessAction != "" || len(service.controlled) == 0) {
		time.Sleep(5 * time.Millisecond)
	}
	if len(service.controlled) != 1 || service.controlled[0] != "stop:low" {
		t.Fatalf("control calls = %v, want [stop:low]", service.controlled)
	}
}

// Idle countdowns and pin explanations render as tags beside the plugin name, not in the status tooltip.
func TestRuntimeProcessRowsShowIdleAndPinnedTags(t *testing.T) {
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: func(_ string, f func()) error { f(); return nil }}
	c := newRuntimeSettingsController(deps)
	c.language = &languageCatalog{translations: map[string]string{
		"ui_plugin_process_idle":               "Idle exit in %d s",
		"ui_plugin_process_pinned":             "Pinned",
		"ui_plugin_process_pin_retained_query": "Kept for the last query",
		"ui_plugin_process_running":            "Running",
		"ui_plugin_process_keep_alive":         "Keep alive",
	}}
	running := woxplugin.ProcessSnapshot{State: woxplugin.ProcessRunning, PID: 11, IdleSeconds: 46}
	pinned := running
	pinned.PID = 12
	pinned.PinReasons = []woxplugin.ProcessPinReason{woxplugin.ProcessPinRetainedQuery}
	keepAlive := woxplugin.ProcessSnapshot{State: woxplugin.ProcessKeepAlive, PID: 13, Reasons: []string{"Playing radio"}}
	snapshot := settingsSnapshot{runtime: runtimeSettingsSnapshot{
		ProcessFilter: runtimeProcessFilterRunning, ProcessSort: runtimeProcessSortName,
		Processes: contract.RuntimeProcessSummary{Items: []contract.PluginProcessItem{
			{PluginID: "idle", Name: "A", Snapshot: running},
			{PluginID: "pinned", Name: "B", Snapshot: pinned},
			{PluginID: "radio", Name: "C", Snapshot: keepAlive},
		}},
	}}
	rows := c.runtimeProcessRows(snapshot, 1)
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	if len(rows[0].Tags) != 1 || rows[0].Tags[0].ID != "idle" || rows[0].Tags[0].Label != "Idle exit in 46 s" || rows[0].StatusTooltip != "" {
		t.Fatalf("idle row = %+v", rows[0])
	}
	if len(rows[1].Tags) != 1 || rows[1].Tags[0].ID != "pinned" || !rows[1].Tags[0].Accent || rows[1].Tags[0].Tooltip != "Kept for the last query" {
		t.Fatalf("pinned row tags = %+v", rows[1].Tags)
	}
	if len(rows[2].Tags) != 1 || rows[2].Tags[0].Tooltip != "Playing radio" {
		t.Fatalf("keep-alive row tags = %+v", rows[2].Tags)
	}
}

func TestRuntimeProcessRowsJoinMultiplePinReasons(t *testing.T) {
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: func(_ string, f func()) error { f(); return nil }}
	c := newRuntimeSettingsController(deps)
	c.language = &languageCatalog{translations: map[string]string{
		"ui_plugin_process_pinned":            "Pinned",
		"ui_plugin_process_pin_playing_audio": "Playing audio",
		"ui_plugin_process_pin_open_window":   "Plugin window is open",
		"ui_plugin_process_running":           "Running",
	}}
	snap := woxplugin.ProcessSnapshot{
		State:      woxplugin.ProcessRunning,
		PID:        42,
		PinReasons: []woxplugin.ProcessPinReason{woxplugin.ProcessPinPlayingAudio, woxplugin.ProcessPinOpenWindow},
	}
	rows := c.runtimeProcessRows(settingsSnapshot{runtime: runtimeSettingsSnapshot{
		ProcessFilter: runtimeProcessFilterRunning,
		ProcessSort:   runtimeProcessSortName,
		Processes: contract.RuntimeProcessSummary{Items: []contract.PluginProcessItem{
			{PluginID: "radio", Name: "Radio", Snapshot: snap},
		}},
	}}, 1)
	if len(rows) != 1 || len(rows[0].Tags) != 1 || rows[0].Tags[0].Tooltip != "Playing audio · Plugin window is open" {
		t.Fatalf("multi-reason pinned row = %+v", rows)
	}
}

func TestProcessesTabExposesIdleExitAndStandbySettings(t *testing.T) {
	items := settingItems("processes", settingsData{EnablePluginStandby: true})
	if len(items) != 2 {
		t.Fatalf("process settings = %+v", items)
	}
	if idle := items[0]; idle.key != "PluginIdleExitSeconds" || idle.value != "60" || !idle.text {
		t.Errorf("idle exit setting = %+v", idle)
	}
	if standby := items[1]; standby.key != "EnablePluginStandby" || standby.value != "true" || standby.text || len(standby.choices) != 2 {
		t.Errorf("standby switch = %+v", standby)
	}
	if standby := settingItems("processes", settingsData{})[1]; standby.value != "false" {
		t.Errorf("disabled standby switch = %+v", standby)
	}
}

func TestRuntimeProcessRowsIncludeRunningWasmWithoutPID(t *testing.T) {
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: func(_ string, f func()) error { f(); return nil }}
	c := newRuntimeSettingsController(deps)
	c.language = &languageCatalog{translations: map[string]string{
		"ui_plugin_process_idle":     "Idle exit in %d s",
		"ui_plugin_process_running":  "Running",
		"ui_plugin_process_sleeping": "Sleeping",
	}}
	wasmRunning := woxplugin.ProcessSnapshot{
		State:       woxplugin.ProcessRunning,
		PID:         0,
		MemoryBytes: 3<<20 + 512<<10,
		CPUPercent:  1.4,
		IdleSeconds: 42,
	}
	wasmSleeping := woxplugin.ProcessSnapshot{State: woxplugin.ProcessSleeping, PID: 0}
	snapshot := settingsSnapshot{runtime: runtimeSettingsSnapshot{
		ProcessFilter: runtimeProcessFilterRunning, ProcessSort: runtimeProcessSortMemory,
		Processes: contract.RuntimeProcessSummary{Items: []contract.PluginProcessItem{
			{PluginID: "unsplash", Name: "Unsplash", Runtime: "WASM", Snapshot: wasmRunning},
			{PluginID: "offline", Name: "Offline", Runtime: "WASM", Snapshot: wasmSleeping},
		}},
	}}
	rows := c.runtimeProcessRows(snapshot, 1)
	if len(rows) != 1 {
		t.Fatalf("running filter rows = %d, want 1", len(rows))
	}
	row := rows[0]
	if row.ID != "unsplash" || row.Memory != "3.5 MB" || row.CPU != "1.4%" || !row.CanStop {
		t.Fatalf("wasm running row = %+v", row)
	}
	if len(row.Tags) != 1 || row.Tags[0].ID != "idle" || row.Tags[0].Label != "Idle exit in 42 s" {
		t.Fatalf("wasm running tags = %+v", row.Tags)
	}

	snapshot.runtime.ProcessFilter = runtimeProcessFilterAll
	allRows := c.runtimeProcessRows(snapshot, 1)
	if len(allRows) != 2 || allRows[0].ID != "unsplash" || allRows[1].CanStop {
		t.Fatalf("all filter rows = %+v", allRows)
	}
}

func TestRuntimeProcessRowsShowScheduledNextRunCountdown(t *testing.T) {
	deps := CommonDeps{Invalidate: func() {}, Translate: func(s string) string { return s }, RunOnUI: func(_ string, f func()) error { f(); return nil }}
	c := newRuntimeSettingsController(deps)
	c.language = &languageCatalog{translations: map[string]string{
		"ui_plugin_process_next_run":    "Next run in %s",
		"ui_plugin_process_sleeping":    "Sleeping",
		"ui_plugin_process_scheduled":   "Scheduled",
		"ui_plugin_process_wake_widget": "Refresh widget “%s”",
		"ui_plugin_process_wake_alarm":  "Alarm “%s”",
	}}
	now := time.Now()
	schedule := woxplugin.ProcessWakeup{Kind: woxplugin.ProcessWakeupScheduled, At: now.Add(42 * time.Second), Name: "Refresh watchlist"}
	widget := woxplugin.ProcessWakeup{Kind: woxplugin.ProcessWakeupWidget, At: now.Add(90 * time.Second), Name: "Headlines"}
	alarm := woxplugin.ProcessWakeup{Kind: woxplugin.ProcessWakeupAlarm, At: now.Add(2 * time.Minute), Name: "Daily reminder"}
	snapshot := settingsSnapshot{runtime: runtimeSettingsSnapshot{
		ProcessFilter: runtimeProcessFilterAll, ProcessSort: runtimeProcessSortName,
		Processes: contract.RuntimeProcessSummary{Items: []contract.PluginProcessItem{
			{
				PluginID: "stock",
				Name:     "Stock",
				Runtime:  "WASM",
				Snapshot: woxplugin.ProcessSnapshot{
					Mode:   woxplugin.LifecycleScheduled,
					State:  woxplugin.ProcessSleeping,
					Reason: "Refresh watchlist",
				},
				Wakeups: []woxplugin.ProcessWakeup{schedule},
			},
			{
				PluginID: "feed",
				Name:     "Feed",
				Runtime:  "WASM",
				Snapshot: woxplugin.ProcessSnapshot{
					Mode:  woxplugin.LifecycleOnDemand,
					State: woxplugin.ProcessSleeping,
				},
				Wakeups: []woxplugin.ProcessWakeup{widget, alarm},
			},
			{
				PluginID: "active",
				Name:     "Active",
				Runtime:  "WASM",
				Snapshot: woxplugin.ProcessSnapshot{
					Mode:  woxplugin.LifecycleScheduled,
					State: woxplugin.ProcessScheduled,
				},
				Wakeups: []woxplugin.ProcessWakeup{alarm},
			},
			{
				PluginID: "disabled",
				Name:     "Disabled",
				Runtime:  "WASM",
				Disabled: true,
				Snapshot: woxplugin.ProcessSnapshot{
					Mode:  woxplugin.LifecycleScheduled,
					State: woxplugin.ProcessSleeping,
				},
				Wakeups: []woxplugin.ProcessWakeup{schedule},
			},
		}},
	}}
	rows := c.runtimeProcessRows(snapshot, 1)
	if len(rows) != 4 {
		t.Fatalf("rows = %d, want 4", len(rows))
	}
	// Sorted by name: Active, Disabled, Feed, Stock
	if len(rows[0].Tags) != 1 || rows[0].Tags[0].Tooltip != "Alarm “Daily reminder”" {
		t.Fatalf("active scheduled task should still show its independent alarm: %+v", rows[0].Tags)
	}
	if len(rows[1].Tags) != 0 {
		t.Fatalf("disabled row should omit next-run tag: %+v", rows[1].Tags)
	}
	if len(rows[2].Tags) != 1 || rows[2].Tags[0].ID != "next-run" || rows[2].Tags[0].Label != "Next run in 1m 30s" ||
		rows[2].Tags[0].Tooltip != "1m 30s · Refresh widget “Headlines”\n2m · Alarm “Daily reminder”" {
		t.Fatalf("feed tags = %+v", rows[2].Tags)
	}
	if len(rows[3].Tags) != 1 || rows[3].Tags[0].ID != "next-run" || rows[3].Tags[0].Label != "Next run in 42s" || rows[3].Tags[0].Tooltip != "Refresh watchlist" {
		t.Fatalf("stock tags = %+v", rows[3].Tags)
	}
	if rows[2].Tags[0].WakeupCount != 2 || rows[3].Tags[0].WakeupCount != 1 {
		t.Fatal("the countdown tag should carry the number of pending tasks")
	}
}

// Countdown frames use the saved deadline between samples and stop when the process page closes.
func TestRuntimeProcessCountdownTicksBetweenSamples(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		frames := 0
		c := newRuntimeSettingsController(CommonDeps{Invalidate: func() { frames++ }})
		c.settings = &settingsWindowController{open: true, tab: "processes"}
		c.lifecycleCtx, c.processFilter = ctx, runtimeProcessFilterAll
		c.language = &languageCatalog{translations: map[string]string{
			"ui_plugin_process_next_run": "Next run in %s", "ui_plugin_process_due_now": "Due now",
		}}
		start := time.Now()
		item := contract.PluginProcessItem{PluginID: "stock", Wakeups: []woxplugin.ProcessWakeup{
			{Kind: woxplugin.ProcessWakeupScheduled, Name: "Quotes", At: start.Add(3 * time.Second)},
			{Kind: woxplugin.ProcessWakeupScheduled, Name: "History", At: start.Add(time.Hour + 3*time.Second)},
		}}
		c.processes.Items = []contract.PluginProcessItem{item}
		// The next resource sample reports that the one-shot task has finished.
		item.Wakeups = item.Wakeups[1:]
		c.processServices = &fakeRuntimeProcessService{summary: contract.RuntimeProcessSummary{Items: []contract.PluginProcessItem{item}}}
		c.pollPluginProcesses()
		synctest.Wait()
		for i, want := range []string{"Next run in 2s", "Next run in 1s", "Due now", "Due now", "Next run in 59m 58s"} {
			time.Sleep(time.Second)
			synctest.Wait()
			tag := c.processWakeupTag(c.processes.Items[0].Wakeups, time.Now())
			if frames < i+1 || tag.Label != want {
				t.Fatalf("second %d: frames=%d label=%q, want %q", i+1, frames, tag.Label, want)
			}
			if i == 2 && tag.Tooltip != "Due now · Quotes\n1h 0m 0s · History" {
				t.Fatalf("due task details = %q", tag.Tooltip)
			}
		}
		c.settings.open = false
		before := frames
		time.Sleep(6 * time.Second)
		synctest.Wait()
		if c.pollingProcesses || frames != before {
			t.Fatalf("closed page still ticking: polling=%v frames=%d", c.pollingProcesses, frames)
		}
	})
}

func TestRuntimeProcessRowsSetSandboxedShieldOnlyForWasm(t *testing.T) {
	shield := &woxui.Image{Width: 16, Height: 16}
	c := newRuntimeSettingsController(CommonDeps{})
	c.language = &languageCatalog{translations: map[string]string{
		"ui_plugin_sandboxed_tooltip": "Runs in WASM sandbox",
		"ui_plugin_process_sleeping":  "Sleeping",
	}}
	c.imageForSurface = func(_ woxImage, size int, _ woxui.Color) *woxui.Image {
		if size == 16 {
			return shield
		}
		return nil
	}
	snapshot := settingsSnapshot{runtime: runtimeSettingsSnapshot{
		ProcessFilter: runtimeProcessFilterAll, ProcessSort: runtimeProcessSortName,
		Processes: contract.RuntimeProcessSummary{Items: []contract.PluginProcessItem{
			{PluginID: "calc", Name: "Calc", Runtime: "PYTHON", Snapshot: woxplugin.ProcessSnapshot{State: woxplugin.ProcessSleeping}},
			{PluginID: "stock", Name: "Stock", Runtime: "WASM", Snapshot: woxplugin.ProcessSnapshot{State: woxplugin.ProcessSleeping}},
		}},
	}}
	rows := c.runtimeProcessRows(snapshot, 1)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if rows[0].ID != "calc" || rows[0].SandboxedIcon != nil || rows[0].SandboxedTooltip != "" {
		t.Fatalf("non-wasm row should not have sandboxed shield: %+v", rows[0])
	}
	if rows[1].ID != "stock" || rows[1].SandboxedIcon != shield || rows[1].SandboxedTooltip != "Runs in WASM sandbox" {
		t.Fatalf("wasm row missing sandboxed shield or tooltip: %+v", rows[1])
	}
}

func TestRuntimeProcessRowsShowSpecificResourceWarnings(t *testing.T) {
	c := newRuntimeSettingsController(CommonDeps{})
	c.language = &languageCatalog{translations: map[string]string{
		"ui_plugin_process_warning_high_cpu":               "High CPU",
		"ui_plugin_process_warning_high_memory":            "High memory",
		"ui_plugin_process_warning_high_cpu_memory":        "High CPU & memory",
		"ui_plugin_process_warning_high_cpu_detail":        "CPU usage stayed above %d%% for %d s",
		"ui_plugin_process_warning_high_memory_detail":     "Memory usage stayed above %d MB for %d s",
		"ui_plugin_process_warning_high_cpu_memory_detail": "CPU (>%d%%) and memory (>%d MB) stayed high for %d s",
	}}
	snapshot := settingsSnapshot{runtime: runtimeSettingsSnapshot{
		ProcessFilter: runtimeProcessFilterAll, ProcessSort: runtimeProcessSortName,
		Processes: contract.RuntimeProcessSummary{Items: []contract.PluginProcessItem{
			{PluginID: "a", Name: "Alpha", Runtime: "WASM", Snapshot: woxplugin.ProcessSnapshot{
				State: woxplugin.ProcessWarning, WarningKind: woxplugin.ProcessWarningHighCPU, PID: 1,
			}},
			{PluginID: "b", Name: "Beta", Runtime: "WASM", Snapshot: woxplugin.ProcessSnapshot{
				State: woxplugin.ProcessWarning, WarningKind: woxplugin.ProcessWarningHighMemory, PID: 2,
			}},
			{PluginID: "c", Name: "Gamma", Runtime: "WASM", Snapshot: woxplugin.ProcessSnapshot{
				State: woxplugin.ProcessWarning, WarningKind: woxplugin.ProcessWarningHighCPUMemory, PID: 3,
			}},
		}},
	}}
	rows := c.runtimeProcessRows(snapshot, 1)
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	want := []struct {
		label   string
		tooltip string
	}{
		{"High CPU", "CPU usage stayed above 80% for 60 s"},
		{"High memory", "Memory usage stayed above 500 MB for 60 s"},
		{"High CPU & memory", "CPU (>80%) and memory (>500 MB) stayed high for 60 s"},
	}
	for idx, row := range rows {
		if row.StatusCode != "warning" {
			t.Fatalf("row[%d] StatusCode = %q, want warning", idx, row.StatusCode)
		}
		if row.StatusLabel != want[idx].label || row.StatusTooltip != want[idx].tooltip {
			t.Fatalf("row[%d] = (%q, %q), want (%q, %q)", idx, row.StatusLabel, row.StatusTooltip, want[idx].label, want[idx].tooltip)
		}
	}
}

func TestRuntimeProcessRowsPopulateMemoryTooltipForRunningAndSleeping(t *testing.T) {
	c := newRuntimeSettingsController(CommonDeps{})
	c.language = &languageCatalog{translations: map[string]string{
		"ui_plugin_process_running":            "Running",
		"ui_plugin_process_sleeping":           "Sleeping",
		"ui_plugin_process_memory_peak":        "Peak %s",
		"ui_plugin_process_memory_host_alloc":  "Host alloc %s",
		"ui_plugin_process_memory_sqlite_rows": "SQLite %d rows",
	}}
	snapshot := settingsSnapshot{runtime: runtimeSettingsSnapshot{
		ProcessFilter: runtimeProcessFilterAll, ProcessSort: runtimeProcessSortName,
		Processes: contract.RuntimeProcessSummary{Items: []contract.PluginProcessItem{
			{
				PluginID: "iconify", Name: "Iconify", Runtime: "WASM",
				Snapshot: woxplugin.ProcessSnapshot{
					State:     woxplugin.ProcessSleeping,
					PeakBytes: 57 << 20,
					HostActivity: woxplugin.HostActivityStats{
						HostAllocBytes:    1536 << 20,
						SQLiteRowsWritten: 590805,
					},
				},
			},
			{
				PluginID: "projects", Name: "Projects", Runtime: "WASM",
				Snapshot: woxplugin.ProcessSnapshot{
					State:       woxplugin.ProcessRunning,
					MemoryBytes: 5 << 20,
					PeakBytes:   7 << 20,
				},
			},
		}},
	}}
	rows := c.runtimeProcessRows(snapshot, 1)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if rows[0].Memory != "—" || rows[0].MemoryTooltip != "Peak 57.0 MB · Host alloc 1.5 GB · SQLite 590805 rows" {
		t.Fatalf("sleeping row memory = (%q, %q)", rows[0].Memory, rows[0].MemoryTooltip)
	}
	if rows[1].Memory != "5.0 MB" || rows[1].MemoryTooltip != "Peak 7.0 MB" {
		t.Fatalf("running row memory = (%q, %q)", rows[1].Memory, rows[1].MemoryTooltip)
	}
}
