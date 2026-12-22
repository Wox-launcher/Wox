package plugin

import (
	"context"
	"errors"
	"testing"
	"time"
	"wox/database"
	"wox/network"
	"wox/setting"
)

// TestOfflineSuspensionKeepsInstalledMetadata verifies runtime suspension and watchdog admission together.
func TestOfflineSuspensionKeepsInstalledMetadata(t *testing.T) {
	manager := newWatchdogTestManager()
	host := &fakeHost{started: true}
	instance := newInitTestInstance(&fakeLifecyclePlugin{})
	instance.Host = host
	instance.RuntimeLoaded = true
	manager.lifecycle.instances = []*Instance{instance}
	previous := AllHosts
	AllHosts = []Host{host}
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(false); AllHosts = previous })
	manager.SuspendOfflinePlugins(context.Background())
	if host.stopCount != 1 || instance.RuntimeLoaded || instance.Plugin != nil {
		t.Fatal("runtime still active")
	}
	if len(manager.GetPluginInstances()) != 1 {
		t.Fatal("installed metadata removed")
	}
	manager.lifecycle.checkHostsHealth(context.Background())
	if host.startCount != 0 {
		t.Fatal("watchdog restarted offline host")
	}
	if !errors.Is(ensureThirdPartyPluginsEnabled(context.Background()), network.ErrOffline) {
		t.Fatal("plugin loading not gated")
	}
	if manager.canOperateQuery(context.Background(), instance, Query{}) {
		t.Fatal("offline plugin can query")
	}
}

// TestOfflineSkipsQueuedPluginInit covers a toggle after loading but before Init runs.
func TestOfflineSkipsQueuedPluginInit(t *testing.T) {
	manager := newInitTestManager()
	target := &fakeLifecyclePlugin{}
	instance := newInitTestInstance(target)
	instance.Host = &fakeHost{}
	network.Default.SetOffline(true)
	defer network.Default.SetOffline(false)
	manager.lifecycle.initPlugin(context.Background(), instance)
	if target.initCalls.Load() != 0 {
		t.Fatal("third party initialization executed")
	}
	if !errors.Is(instance.WaitInit(context.Background()), network.ErrOffline) {
		t.Fatal("initialization waiter was not released")
	}
}

// TestOfflineRegistrationAndResumeKeepPreferences covers a cold offline launch and repeated toggles.
func TestOfflineRegistrationAndResumeKeepPreferences(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := newWatchdogTestManager()
	host := &countingLoadHost{}
	previous := AllHosts
	AllHosts = []Host{host}
	t.Cleanup(func() { network.Default.SetOffline(false); AllHosts = previous })
	network.Default.SetOffline(true)
	for _, id := range []string{"enabled-offline-plugin", "disabled-offline-plugin"} {
		if err := manager.lifecycle.registerOfflinePlugin(context.Background(), host, Metadata{Id: id, Name: "Offline test plugin", Runtime: string(PLUGIN_RUNTIME_PYTHON)}); err != nil {
			t.Fatal(err)
		}
	}
	enabled := manager.GetPluginInstanceById("enabled-offline-plugin")
	disabled := manager.GetPluginInstanceById("disabled-offline-plugin")
	if err := disabled.Setting.Disabled.SetLocal(true); err != nil {
		t.Fatal(err)
	}
	if host.loadCalls.Load() != 0 {
		t.Fatal("offline metadata registration loaded plugin code")
	}
	for cycle := int32(1); cycle <= 2; cycle++ {
		network.Default.SetOffline(false)
		if err := manager.ResumeOfflinePlugins(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !enabled.RuntimeLoaded || disabled.RuntimeLoaded || host.loadCalls.Load() != cycle {
			t.Fatal("resume ignored saved plugin preferences")
		}
		network.Default.SetOffline(true)
		manager.SuspendOfflinePlugins(context.Background())
		if enabled.Setting.Disabled.Get() || !disabled.Setting.Disabled.Get() {
			t.Fatal("suspension rewrote saved preferences")
		}
	}
}

// TestOfflineResumeContinuesAfterInitFailure keeps broken plugins from blocking healthy ones.
func TestOfflineResumeContinuesAfterInitFailure(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := newWatchdogTestManager()
	host := &countingLoadHost{}
	previousHosts := AllHosts
	previousOffline := network.IsOffline()
	AllHosts = nil
	network.Default.SetOffline(false)
	t.Cleanup(func() { AllHosts = previousHosts; network.Default.SetOffline(previousOffline) })
	broken := errors.New("broken plugin init")
	healthy := &fakeLifecyclePlugin{}
	for index, target := range []*fakeLifecyclePlugin{{initErr: broken}, healthy} {
		id := []string{"broken-resume", "healthy-resume"}[index]
		if err := manager.lifecycle.registerOfflinePlugin(context.Background(), host, Metadata{Id: id, Name: "Resume test"}); err != nil {
			t.Fatal(err)
		}
		instance := manager.GetPluginInstanceById(id)
		instance.Plugin = target
		instance.RuntimeLoaded = true
	}
	if err := manager.ResumeOfflinePlugins(context.Background()); !errors.Is(err, broken) {
		t.Fatalf("missing plugin error: %v", err)
	}
	if healthy.initCalls.Load() != 1 {
		t.Fatal("healthy plugin was not resumed")
	}
	if network.IsOffline() {
		t.Fatal("plugin failure changed network policy")
	}
}

type runtimeFakeHost struct {
	fakeHost
	runtime Runtime
}

func (h *runtimeFakeHost) GetRuntime(context.Context) Runtime { return h.runtime }
func (h *runtimeFakeHost) LoadPlugin(context.Context, Metadata, string) (Plugin, error) {
	return &fakeLifecyclePlugin{}, nil
}

// TestOfflineKeepsSandboxedWasmActiveAndSuspendsUnsandboxed verifies that offline mode keeps
// WASM plugins runnable while suspending unsandboxed third-party runtimes.
func TestOfflineKeepsSandboxedWasmActiveAndSuspendsUnsandboxed(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := newWatchdogTestManager()

	wasmHost := &runtimeFakeHost{fakeHost: fakeHost{started: true}, runtime: PLUGIN_RUNTIME_WASM}
	pyHost := &runtimeFakeHost{fakeHost: fakeHost{started: true}, runtime: PLUGIN_RUNTIME_PYTHON}

	wasmTarget := &fakeLifecyclePlugin{}
	wasmInst := newInitTestInstance(wasmTarget)
	wasmInst.Metadata.Id = "wasm-offline-ok"
	wasmInst.Metadata.Runtime = string(PLUGIN_RUNTIME_WASM)
	wasmInst.Metadata.TriggerKeywords = []string{"w"}
	wasmInst.Host = wasmHost
	wasmInst.RuntimeLoaded = true
	wasmInst.process = newProcessLifecycle(wasmInst.Metadata.Id)
	wasmInst.API = NewAPI(wasmInst)

	pyTarget := &fakeLifecyclePlugin{}
	pyInst := newInitTestInstance(pyTarget)
	pyInst.Metadata.Id = "py-offline-paused"
	pyInst.Metadata.Runtime = string(PLUGIN_RUNTIME_PYTHON)
	pyInst.Metadata.TriggerKeywords = []string{"p"}
	pyInst.Host = pyHost
	pyInst.RuntimeLoaded = true
	pyInst.API = NewAPI(pyInst)

	manager.lifecycle.instances = []*Instance{wasmInst, pyInst}
	previous := AllHosts
	AllHosts = []Host{wasmHost, pyHost}
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(false); AllHosts = previous })

	manager.SuspendOfflinePlugins(context.Background())

	if wasmHost.stopCount != 0 || !wasmInst.RuntimeLoaded || wasmInst.Plugin == nil {
		t.Fatal("sandboxed WASM plugin was stopped by offline mode")
	}
	if pyHost.stopCount != 1 || pyInst.RuntimeLoaded || pyInst.Plugin != nil {
		t.Fatal("unsandboxed Python plugin was not suspended by offline mode")
	}
	if wasmInst.IsOfflineSuspended() || !pyInst.IsOfflineSuspended() {
		t.Fatal("IsOfflineSuspended did not distinguish WASM from Python")
	}
	if !manager.canOperateQuery(context.Background(), wasmInst, Query{Type: QueryTypeInput, TriggerKeyword: "w"}) {
		t.Fatal("sandboxed WASM plugin cannot query offline")
	}
	if manager.canOperateQuery(context.Background(), pyInst, Query{Type: QueryTypeInput, TriggerKeyword: "p"}) {
		t.Fatal("unsandboxed Python plugin can query offline")
	}
	if !manager.GetLoadedPluginInfo(context.Background(), wasmInst.Metadata.Id).Ready {
		t.Fatal("sandboxed WASM plugin info should remain ready offline")
	}
	if manager.GetLoadedPluginInfo(context.Background(), pyInst.Metadata.Id).Ready {
		t.Fatal("unsandboxed Python plugin info should not be ready offline")
	}
	if !widgetAvailable(wasmInst) || widgetAvailable(pyInst) {
		t.Fatal("widgetAvailable did not distinguish WASM from Python offline")
	}
	if !actionInjectionAllowed(wasmInst) || actionInjectionAllowed(pyInst) {
		t.Fatal("actionInjectionAllowed did not distinguish WASM from Python offline")
	}
	if !isDynamicSnapshotRefreshEligible(wasmInst, setting.HomepageItem{Hash: "h1", IsDynamic: true}) {
		t.Fatal("sandboxed WASM dynamic snapshot refresh should remain eligible offline")
	}
	if isDynamicSnapshotRefreshEligible(pyInst, setting.HomepageItem{Hash: "h2", IsDynamic: true}) {
		t.Fatal("unsandboxed plugin dynamic snapshot refresh should be blocked offline")
	}

	wasmInitTarget := &fakeLifecyclePlugin{}
	wasmQueued := newInitTestInstance(wasmInitTarget)
	wasmQueued.Metadata.Id = "wasm-queued-init"
	wasmQueued.Metadata.Runtime = string(PLUGIN_RUNTIME_WASM)
	wasmQueued.Host = wasmHost
	manager.lifecycle.initPlugin(context.Background(), wasmQueued)
	if wasmInitTarget.initCalls.Load() != 1 {
		t.Fatal("sandboxed WASM initialization did not run offline")
	}
}

// TestOfflineBlocksSandboxedNetworkAPIsAndCancelsInFlightWork verifies that offline mode blocks
// all Core-mediated network calls for sandboxed WASM plugins and stops active streams/transfers.
func TestOfflineBlocksSandboxedNetworkAPIsAndCancelsInFlightWork(t *testing.T) {
	manager := newWatchdogTestManager()
	wasmInst := newInitTestInstance(&fakeLifecyclePlugin{})
	wasmInst.Metadata.Id = "wasm-net-blocked"
	wasmInst.Metadata.Runtime = string(PLUGIN_RUNTIME_WASM)
	wasmInst.Metadata.Permissions = &MetadataPermissions{Network: []string{"example.com"}}
	wasmInst.Host = &runtimeFakeHost{fakeHost: fakeHost{started: true}, runtime: PLUGIN_RUNTIME_WASM}
	wasmInst.RuntimeLoaded = true
	api := NewAPI(wasmInst).(*APIImpl)
	manager.lifecycle.instances = []*Instance{wasmInst}

	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(false) })

	fetchRes := api.HttpFetch(context.Background(), HttpFetchOption{URL: "https://example.com/data"})
	if fetchRes.Success || fetchRes.ErrCode != HttpFetchErrorOffline {
		t.Fatalf("expected offline HttpFetch error, got %+v", fetchRes)
	}
	batchRes := api.HttpFetchBatch(context.Background(), HttpFetchBatchOption{
		Requests: []HttpFetchOption{{URL: "https://example.com/a"}},
	})
	if len(batchRes.Results) != 1 || batchRes.Results[0].ErrCode != HttpFetchErrorOffline {
		t.Fatalf("expected offline HttpFetchBatch error, got %+v", batchRes)
	}
	startRes := api.StartHttpRequest(context.Background(), StartHttpRequestOption{URL: "https://example.com/stream"})
	if startRes.Success || startRes.ErrCode != HttpFetchErrorOffline {
		t.Fatalf("expected offline StartHttpRequest error, got %+v", startRes)
	}
	dlRes := api.StartDownload(context.Background(), StartDownloadOption{ID: "dl1", URL: "https://example.com/file", CacheKey: "file.bin"})
	if dlRes.Success || dlRes.ErrMsg != network.ErrOffline.Error() {
		t.Fatalf("expected offline StartDownload error, got %+v", dlRes)
	}
	if isRetryableDownloadError(network.ErrOffline) {
		t.Fatal("offline download error must not be retryable")
	}

	// Register an active download, async HTTP request, URL audio stream, and local audio session.
	dlCanceled := make(chan struct{})
	dlKey := pluginDownloadKey(wasmInst.Metadata.Id, "active-dl")
	pluginDownloads.Store(dlKey, &pluginDownloadJob{
		cancel: func() { close(dlCanceled) },
		status: DownloadStatus{ID: "active-dl", State: DownloadStateDownloading},
	})
	t.Cleanup(func() { pluginDownloads.Delete(dlKey) })

	httpCanceled := make(chan struct{})
	httpKey := pluginHttpRequestKey(wasmInst.Metadata.Id, "active-http")
	pluginHttpRequests.Store(httpKey, &pluginHttpJob{
		cancel: func() { close(httpCanceled) },
		status: HttpRequestStatus{ID: "active-http", State: HttpRequestStateStreaming},
	})
	t.Cleanup(func() { pluginHttpRequests.Delete(httpKey) })

	streamClosed := make(chan struct{})
	streamSess := &managedAudioSession{
		id:          "stream-sess",
		pluginID:    wasmInst.Metadata.Id,
		closeStream: func() { close(streamClosed) },
	}
	localSess := &managedAudioSession{
		id:       "local-sess",
		pluginID: wasmInst.Metadata.Id,
	}
	audioManager.sessions.Store(streamSess.id, streamSess)
	audioManager.sessions.Store(localSess.id, localSess)
	t.Cleanup(func() {
		audioManager.sessions.Delete(streamSess.id)
		audioManager.sessions.Delete(localSess.id)
	})

	manager.SuspendOfflinePlugins(context.Background())

	select {
	case <-dlCanceled:
	case <-time.After(time.Second):
		t.Fatal("in-flight download was not canceled")
	}
	select {
	case <-httpCanceled:
	case <-time.After(time.Second):
		t.Fatal("in-flight HTTP request was not canceled")
	}
	select {
	case <-streamClosed:
	case <-time.After(time.Second):
		t.Fatal("in-flight URL audio stream was not closed")
	}
	localSess.mu.Lock()
	localClosed := localSess.closed
	localSess.mu.Unlock()
	if localClosed {
		t.Fatal("local audio session should remain open when entering offline mode")
	}
}

// TestOfflineControlAndEnableAllowWasmRejectUnsandboxed verifies restart and enablement rules offline.
func TestOfflineControlAndEnableAllowWasmRejectUnsandboxed(t *testing.T) {
	initPluginManagerLoadTest(t)
	manager := newWatchdogTestManager()
	wasmHost := &runtimeFakeHost{fakeHost: fakeHost{started: true}, runtime: PLUGIN_RUNTIME_WASM}
	pyHost := &runtimeFakeHost{fakeHost: fakeHost{started: true}, runtime: PLUGIN_RUNTIME_PYTHON}

	wasmInst := newInitTestInstance(&fakeLifecyclePlugin{})
	wasmInst.Metadata.Id = "wasm-ctrl"
	wasmInst.Metadata.Runtime = string(PLUGIN_RUNTIME_WASM)
	wasmInst.Host = wasmHost
	wasmInst.process = newProcessLifecycle(wasmInst.Metadata.Id)
	wasmInst.Setting = &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), "wasm-ctrl"), "disabled", false)}
	wasmInst.RuntimeLoaded = true

	pyInst := newInitTestInstance(&fakeLifecyclePlugin{})
	pyInst.Metadata.Id = "py-ctrl"
	pyInst.Metadata.Runtime = string(PLUGIN_RUNTIME_PYTHON)
	pyInst.Host = pyHost
	pyInst.process = newProcessLifecycle(pyInst.Metadata.Id)
	pyInst.Setting = &setting.PluginSetting{Disabled: setting.NewPluginSettingValue(setting.NewPluginSettingStore(database.GetDB(), "py-ctrl"), "disabled", false)}
	pyInst.RuntimeLoaded = true

	manager.lifecycle.instances = []*Instance{wasmInst, pyInst}
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(false) })

	if err := manager.ControlProcess(context.Background(), wasmInst.Metadata.Id, true); err != nil {
		t.Fatalf("expected WASM restart to succeed offline, got: %v", err)
	}
	if err := manager.ControlProcess(context.Background(), pyInst.Metadata.Id, true); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("expected Python restart to fail offline with ErrOffline, got: %v", err)
	}
	if err := manager.lifecycle.EnablePlugin(context.Background(), pyInst.Metadata.Id); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("expected Python EnablePlugin to fail offline with ErrOffline, got: %v", err)
	}
	if err := manager.lifecycle.EnsureHostStarted(context.Background(), PLUGIN_RUNTIME_PYTHON); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("expected Python EnsureHostStarted to fail offline with ErrOffline, got: %v", err)
	}
	if err := manager.lifecycle.EnsureHostStarted(context.Background(), PLUGIN_RUNTIME_NODEJS); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("expected NodeJS EnsureHostStarted to fail offline with ErrOffline, got: %v", err)
	}
	if err := manager.lifecycle.EnsureHostStarted(context.Background(), Runtime("RAYCAST")); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("expected Raycast EnsureHostStarted to fail offline with ErrOffline, got: %v", err)
	}
	if err := manager.lifecycle.EnsureHostStarted(context.Background(), PLUGIN_RUNTIME_WASM); err != nil {
		t.Fatalf("expected WASM EnsureHostStarted to succeed offline, got: %v", err)
	}
}
