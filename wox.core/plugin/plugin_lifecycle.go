package plugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wox/i18n"
	"wox/network"
	"wox/util"

	"github.com/samber/lo"
)

// pluginLifecycle owns installed instances and their load, host and file-watch lifetimes.
// Query scheduling and UI routing remain outside this owner. Locks stay with the
// operations they protect; releasePresentation clears plugin-owned UI messages and callbacks.
type pluginLifecycle struct {
	periodicWake  chan struct{}
	periodicDone  chan struct{}
	stopCtx       context.Context
	cancelStop    context.CancelFunc
	stopping      atomic.Bool
	resultActions *util.HashMap[*Instance, []*registeredResultAction]
	instances     []*Instance
	// Offline transitions wait for in-flight loads before suspending instances.
	offlineLifecycle         sync.RWMutex
	instancesMu              sync.RWMutex
	systemPluginsReady       chan struct{}
	startupHotkeyLoads       []<-chan struct{}
	startupHotkeysIncomplete atomic.Bool
	scriptPluginWatch        *util.DirectoryWatch
	scriptReloadTimers       *util.HashMap[string, *time.Timer]
	artifactWatchIgnored     *util.HashMap[string, int64]
	singleFilePluginWatch    *util.DirectoryWatch
	singleFileReloadTimers   *util.HashMap[string, *time.Timer]
	// Manual recovery and watchdog restarts share this lock and backoff state.
	hostRestartMu       sync.Mutex
	hostWatchdogStates  map[string]*hostWatchdogState
	hostWatchdogStop    chan struct{}
	hostWatchdogDone    chan struct{}
	monitorLifecycle    sync.Mutex
	hostWatchdogStarted bool
	hostWatchdogWake    chan struct{}
	// Startup, store installs and reloads of the same ID must not publish duplicates.
	pluginLoadLocks              sync.Map
	runtimeTriggerRegistrationMu sync.Mutex
	alarms                       *pluginAlarmScheduler
	releasePresentation          func(string)
	anySessionVisible            func() bool
	pinnedOwners                 func(context.Context) map[string]bool
}

// newPluginLifecycle creates runtime state before any asynchronous load or watcher starts.
func newPluginLifecycle() pluginLifecycle {
	ctx, cancel := context.WithCancel(context.Background())
	return pluginLifecycle{
		periodicWake:           make(chan struct{}, 1),
		stopCtx:                ctx,
		cancelStop:             cancel,
		resultActions:          util.NewHashMap[*Instance, []*registeredResultAction](),
		systemPluginsReady:     make(chan struct{}),
		scriptReloadTimers:     util.NewHashMap[string, *time.Timer](),
		artifactWatchIgnored:   util.NewHashMap[string, int64](),
		singleFileReloadTimers: util.NewHashMap[string, *time.Timer](),
		hostWatchdogStates:     map[string]*hostWatchdogState{},
		hostWatchdogWake:       make(chan struct{}, 1),
		hostWatchdogStop:       make(chan struct{}),
		hostWatchdogDone:       make(chan struct{}),
		alarms:                 newPluginAlarmScheduler(),
	}
}

// Stop releases monitoring before intentionally shutting down shared runtime hosts.
func (l *pluginLifecycle) Stop(ctx context.Context) {
	// Stop host health monitoring before tearing down hosts so the watchdog
	// cannot mistake an intentional shutdown for a dead host.
	l.stopping.Store(true)
	if l.cancelStop != nil {
		l.cancelStop()
	}
	if l.alarms != nil {
		l.alarms.Stop()
	}
	l.stopHostWatchdog()
	if l.periodicDone != nil {
		<-l.periodicDone
	}
	l.offlineLifecycle.Lock()
	defer l.offlineLifecycle.Unlock()

	// Stop script plugin monitoring
	l.scriptPluginWatch.Close()
	l.singleFilePluginWatch.Close()
	l.scriptReloadTimers.Range(func(_ string, timer *time.Timer) bool {
		timer.Stop()
		return true
	})
	l.scriptReloadTimers.Clear()
	l.singleFileReloadTimers.Range(func(_ string, timer *time.Timer) bool {
		timer.Stop()
		return true
	})
	l.singleFileReloadTimers.Clear()

	for _, i := range l.pluginInstancesSnapshot() {
		if i.process != nil {
			l.deactivatePlugin(ctx, i)
		}
	}
	for _, host := range AllHosts {
		host.Stop(ctx)
	}
	if l.releasePresentation != nil {
		for _, instance := range l.pluginInstancesSnapshot() {
			l.releasePresentation(instance.Metadata.Id)
		}
	}
}

// pluginInstancesSnapshot returns a stable slice for concurrent readers.
func (l *pluginLifecycle) pluginInstancesSnapshot() []*Instance {
	l.instancesMu.RLock()
	defer l.instancesMu.RUnlock()
	return append([]*Instance(nil), l.instances...)
}

// appendPluginInstance adds instance when its plugin ID is new.
// Empty IDs are allowed so tests can register anonymous host instances.
func (l *pluginLifecycle) appendPluginInstance(instance *Instance) bool {
	l.instancesMu.Lock()
	defer l.instancesMu.Unlock()
	if instance != nil {
		id := strings.TrimSpace(instance.Metadata.Id)
		if id != "" {
			for _, existing := range l.instances {
				if existing != nil && strings.EqualFold(existing.Metadata.Id, id) {
					return false
				}
			}
		}

		// Do not mutate the manifest shared with plugin discovery or reloads.
		meta := &instance.Metadata
		meta.DefaultQueryHint = meta.DefaultQueryHint.PrepareHighlights()
		meta.TriggerQueryHints = maps.Clone(meta.TriggerQueryHints)
		for keyword, hint := range meta.TriggerQueryHints {
			meta.TriggerQueryHints[keyword] = hint.PrepareHighlights()
		}
		meta.Commands = slices.Clone(meta.Commands)
		for i := range meta.Commands {
			meta.Commands[i].QueryHint = meta.Commands[i].QueryHint.PrepareHighlights()
		}
	}
	l.instances = append(l.instances, instance)
	l.wakePeriodic()
	if l.alarms != nil {
		l.alarms.Wake()
	}
	return true
}

// lockPluginLoad serializes load and reload for one plugin ID.
func (l *pluginLifecycle) lockPluginLoad(pluginID string) func() {
	key := strings.ToLower(strings.TrimSpace(pluginID))
	if key == "" {
		return func() {}
	}
	actual, _ := l.pluginLoadLocks.LoadOrStore(key, &sync.Mutex{})
	mu := actual.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// removePluginInstances updates the shared instance list without racing readers.
func (l *pluginLifecycle) removePluginInstances(shouldRemove func(*Instance) bool) {
	l.instancesMu.Lock()
	defer l.instancesMu.Unlock()

	remaining := l.instances[:0]
	for _, instance := range l.instances {
		if !shouldRemove(instance) {
			remaining = append(remaining, instance)
		}
	}
	l.instances = remaining
	l.wakePeriodic()
}

func (l *pluginLifecycle) ReloadPlugin(ctx context.Context, metadata Metadata) error {
	if err := ensureThirdPartyPluginRuntimeAllowed(ctx, ConvertToRuntime(metadata.Runtime)); err != nil {
		return err
	}
	logger.Info(ctx, "reloading development plugin")
	unlock := l.lockPluginLoad(metadata.Id)
	defer unlock()

	if IsSingleFilePlugin(metadata) {
		if err := l.ensureSingleFilePluginIDAvailable(metadata); err != nil {
			return err
		}
	}

	pluginHost, exist := lo.Find(AllHosts, func(item Host) bool {
		return strings.EqualFold(string(item.GetRuntime(ctx)), metadata.Runtime)
	})
	if !exist {
		return fmt.Errorf("unsupported runtime: %s", metadata.Runtime)
	}
	if IsSingleFilePlugin(metadata) {
		filePath, pathErr := singleFilePluginPath(metadata)
		if pathErr != nil {
			return pathErr
		}
		l.unloadSingleFilePluginByPath(ctx, filePath)
	}

	pluginInstance, pluginInstanceExist := lo.Find(l.pluginInstancesSnapshot(), func(item *Instance) bool {
		return strings.EqualFold(item.Metadata.Id, metadata.Id)
	})
	if pluginInstanceExist {
		logger.Info(ctx, "unloading plugin before reload")
		l.UnloadPlugin(ctx, pluginInstance)
	} else {
		logger.Info(ctx, "skipped unload of inactive plugin")
	}

	return l.loadHostPluginLocked(ctx, pluginHost, metadata)
}

func (l *pluginLifecycle) LoadPlugin(ctx context.Context, pluginDirectory string) error {
	if err := ensureThirdPartyPluginsNotDisabled(ctx); err != nil {
		return err
	}
	metadata, parseErr := l.ParseMetadata(ctx, pluginDirectory)
	if parseErr != nil {
		return parseErr
	}
	if err := ensureThirdPartyPluginRuntimeAllowed(ctx, ConvertToRuntime(metadata.Runtime)); err != nil {
		return err
	}

	pluginHost, exist := lo.Find(AllHosts, func(item Host) bool {
		return strings.EqualFold(string(item.GetRuntime(ctx)), metadata.Runtime)
	})
	if !exist {
		return fmt.Errorf("unsupported runtime: %s", metadata.Runtime)
	}

	// A pooled runtime registers metadata even if the interpreter is unavailable.
	if _, pooled := pluginHost.(*ProcessPool); !pooled && !pluginHost.IsStarted(ctx) {
		if err := pluginHost.Start(ctx); err != nil {
			return fmt.Errorf("failed to start host for runtime %s: %w", metadata.Runtime, err)
		}
	}

	loadErr := l.loadHostPlugin(ctx, pluginHost, metadata)
	if loadErr != nil {
		return loadErr
	}

	return nil
}

// LoadRuntimePlugin loads metadata that did not come from ParseMetadata.
// Compatibility layers use it because their plugin manifest is not a Wox plugin.json.
func (l *pluginLifecycle) LoadRuntimePlugin(ctx context.Context, metadata Metadata) error {
	if err := ensureThirdPartyPluginRuntimeAllowed(ctx, ConvertToRuntime(metadata.Runtime)); err != nil {
		return err
	}
	pluginHost, exist := lo.Find(AllHosts, func(item Host) bool {
		return strings.EqualFold(string(item.GetRuntime(ctx)), metadata.Runtime)
	})
	if !exist {
		return fmt.Errorf("unsupported runtime: %s", metadata.Runtime)
	}
	if _, pooled := pluginHost.(*ProcessPool); !pooled && !pluginHost.IsStarted(ctx) {
		if err := pluginHost.Start(ctx); err != nil {
			return fmt.Errorf("failed to start host for runtime %s: %w", metadata.Runtime, err)
		}
	}
	return l.loadHostPlugin(ctx, pluginHost, metadata)
}

// ensureThirdPartyPluginsNotDisabled enforces startup-only troubleshooting mode before parsing plugin files.
func ensureThirdPartyPluginsNotDisabled(ctx context.Context) error {
	if util.IsThirdPartyPluginsDisabled() {
		return errors.New(i18n.GetI18nManager().TranslateWox(ctx, "plugin_feedback_third_party_plugins_disabled"))
	}
	return nil
}

// ensureThirdPartyPluginRuntimeAllowed keeps sandboxed WASM plugins runnable offline while gating unsandboxed runtimes.
func ensureThirdPartyPluginRuntimeAllowed(ctx context.Context, runtime Runtime) error {
	if network.IsOffline() && IsRuntimeSuspendedOffline(runtime) {
		return network.ErrOffline
	}
	return ensureThirdPartyPluginsNotDisabled(ctx)
}

// ensureThirdPartyPluginsEnabled also stops installers before they replace files that cannot be loaded in this session.
func ensureThirdPartyPluginsEnabled(ctx context.Context) error {
	if network.IsOffline() {
		return network.ErrOffline
	}
	return ensureThirdPartyPluginsNotDisabled(ctx)
}

func (l *pluginLifecycle) UnloadPlugin(ctx context.Context, pluginInstance *Instance) {
	if pluginInstance.process != nil {
		pluginInstance.process.transition.Lock()
		defer pluginInstance.process.transition.Unlock()
	}
	l.deactivatePluginLocked(ctx, pluginInstance)
	pluginInstance.setRuntimeTriggerKeywords(nil)
	if l.resultActions != nil {
		l.resultActions.Delete(pluginInstance)
	}
	pluginInstance.closeImageCache(ctx)

	l.removePluginInstances(func(instance *Instance) bool {
		return instance == pluginInstance
	})
}

// DisablePlugin marks a plugin disabled and releases its runtime resources
// while keeping the instance visible to settings and store views.
func (l *pluginLifecycle) DisablePlugin(ctx context.Context, pluginId string) error {
	pluginInstance := l.GetPluginInstanceById(pluginId)
	if pluginInstance == nil {
		return fmt.Errorf("can't find plugin")
	}
	if p := pluginInstance.process; p != nil {
		p.transition.Lock()
		defer p.transition.Unlock()
		if l.GetPluginInstanceById(pluginId) != pluginInstance {
			return fmt.Errorf("plugin replaced: %s", pluginId)
		}
	}
	if err := pluginInstance.Setting.Disabled.Set(true); err != nil {
		return err
	}
	defer l.wakePeriodic()
	l.deactivatePluginLocked(ctx, pluginInstance)
	pluginInstance.setRuntimeTriggerKeywords(nil)
	return nil
}

// EnablePlugin marks a plugin enabled and initializes its runtime if it was
// previously deactivated by DisablePlugin.
func (l *pluginLifecycle) EnablePlugin(ctx context.Context, pluginId string) error {
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	pluginInstance := l.GetPluginInstanceById(pluginId)
	if pluginInstance == nil {
		return fmt.Errorf("can't find plugin")
	}
	if p := pluginInstance.process; p != nil {
		p.transition.Lock()
		defer p.transition.Unlock()
		if l.GetPluginInstanceById(pluginId) != pluginInstance {
			return fmt.Errorf("plugin replaced: %s", pluginId)
		}
	}
	if pluginInstance.Host != nil {
		if err := ensureThirdPartyPluginRuntimeAllowed(ctx, ConvertToRuntime(pluginInstance.Metadata.Runtime)); err != nil {
			return err
		}
	}
	if err := pluginInstance.Setting.Disabled.Set(false); err != nil {
		return err
	}
	defer l.wakePeriodic()
	if pluginInstance.process != nil {
		pluginInstance.process.manualStop.Store(false)
		pluginInstance.process.suspended.Store(false)
		l.restoreRuntimeTriggerKeywords(ctx, pluginInstance)
	}
	if pluginInstance.process != nil && !pluginInstance.backgroundAllowed() {
		pluginInstance.armProcessHotkeys(ctx)
		if l.alarms != nil {
			l.alarms.Wake()
		}
		return nil
	}
	if err := l.activatePluginOnline(ctx, pluginInstance); err != nil {
		_ = pluginInstance.Setting.Disabled.Set(true)
		return err
	}
	if l.alarms != nil {
		l.alarms.Wake()
	}
	return nil
}

// deactivatePlugin runs plugin unload callbacks and releases host runtime state
// without removing the instance from the installed plugin list.
func (l *pluginLifecycle) deactivatePlugin(ctx context.Context, pluginInstance *Instance) {
	if pluginInstance == nil {
		return
	}
	if pluginInstance.process != nil {
		pluginInstance.process.transition.Lock()
		defer pluginInstance.process.transition.Unlock()
	}
	l.deactivatePluginLocked(ctx, pluginInstance)
}

func (l *pluginLifecycle) deactivatePluginLocked(ctx context.Context, pluginInstance *Instance) {
	l.deactivatePluginWithError(ctx, pluginInstance, nil)
}

// deactivatePluginWithError preserves activation errors for concurrent initialization waiters.
func (l *pluginLifecycle) deactivatePluginWithError(ctx context.Context, pluginInstance *Instance, initErr error) {
	pluginInstance.initLifecycleMu.Lock()
	defer pluginInstance.initLifecycleMu.Unlock()
	if pluginInstance.process != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		p := pluginInstance.process
		p.mu.Lock()
		p.closing = true
		p.generation++
		p.active = 0
		p.activeReasons = activePinCounts{}
		p.userTasks = 0
		p.leases.Clear()
		p.mu.Unlock()
		defer func() { pluginInstance.Host.Stop(ctx); p.mu.Lock(); p.closing = false; p.mu.Unlock() }()
	}
	pluginInstance.stopPluginTools(ctx)
	initialized, _ := pluginInstance.initStatus()
	if initialized && !pluginInstance.IsOfflineSuspended() {
		for _, callback := range pluginInstance.Callbacks().UnloadCallbacks {
			callback(ctx)
		}
	}
	// Drain in-process guest calls before sweeping their Core-owned resources.
	// Otherwise a call already inside a host API can publish a handle after the sweep.
	if pluginInstance.IsSandboxed() && pluginInstance.Host != nil && pluginInstance.RuntimeLoaded {
		pluginInstance.Host.Stop(ctx)
	}
	l.clearRuntimeCallbacks(pluginInstance)
	if l.alarms != nil {
		l.alarms.ClearEphemeralForPlugin(pluginInstance.Metadata.Id)
	}
	// Downloads, HTTP streams, open archives and database handles belong to the loaded runtime and must not outlive it.
	CancelPluginDownloads(pluginInstance.Metadata.Id)
	CancelPluginHttpRequests(pluginInstance.Metadata.Id)
	ClosePluginArchives(pluginInstance.Metadata.Id)
	ClosePluginDBs(pluginInstance.Metadata.Id)
	if initErr != nil {
		pluginInstance.finishInit(false, initErr)
	} else {
		pluginInstance.resetInitState()
	}

	if pluginInstance.Host != nil && pluginInstance.RuntimeLoaded {
		if !pluginInstance.IsOfflineSuspended() {
			pluginInstance.Host.UnloadPlugin(ctx, pluginInstance.Metadata)
		}
		pluginInstance.RuntimeLoaded = false
		pluginInstance.setImplementation(nil)
	}
}

// activatePlugin rechecks the snapshot under offline and instance admission before restoring bindings or code.
func (l *pluginLifecycle) activatePlugin(ctx context.Context, pluginInstance *Instance) error {
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	if pluginInstance != nil && pluginInstance.process != nil {
		pluginInstance.process.transition.Lock()
		defer pluginInstance.process.transition.Unlock()
		if l.GetPluginInstanceById(pluginInstance.Metadata.Id) != pluginInstance || pluginInstance.process.manualStop.Load() || pluginInstanceDisabled(pluginInstance) {
			return nil
		}
		if pluginInstance.IsOfflineSuspended() {
			return network.ErrOffline
		}
		if !pluginInstance.backgroundAllowed() {
			pluginInstance.armProcessHotkeys(ctx)
			return nil
		}
	}
	return l.activatePluginOnline(ctx, pluginInstance)
}

// activatePluginOnline runs under offlineLifecycle read admission.
func (l *pluginLifecycle) activatePluginOnline(ctx context.Context, pluginInstance *Instance) (err error) {
	if pluginInstance != nil && pluginInstance.Host != nil {
		if err := ensureThirdPartyPluginRuntimeAllowed(ctx, ConvertToRuntime(pluginInstance.Metadata.Runtime)); err != nil {
			return err
		}
	}
	if pluginInstance == nil {
		return fmt.Errorf("can't find plugin")
	}
	if p := pluginInstance.process; p != nil {
		if l.GetPluginInstanceById(pluginInstance.Metadata.Id) != pluginInstance {
			return fmt.Errorf("obsolete plugin instance")
		}
		// Roll back the dedicated host after releasing the init lock; every activation path uses this boundary.
		defer func() {
			if err != nil {
				l.deactivatePluginWithError(ctx, pluginInstance, err)
			}
		}()
	}
	pluginInstance.initLifecycleMu.Lock()
	defer pluginInstance.initLifecycleMu.Unlock()
	initialized, _ := pluginInstance.initStatus()
	if initialized {
		return nil
	}
	if pluginInstance.Host != nil && !pluginInstance.RuntimeLoaded {
		if p := pluginInstance.process; p != nil {
			p.starting.Store(true)
			defer p.starting.Store(false)
		}
		if !pluginInstance.Host.IsStarted(ctx) {
			if err := pluginInstance.Host.Start(ctx); err != nil {
				return fmt.Errorf("failed to start host for runtime %s: %w", pluginInstance.Metadata.Runtime, err)
			}
		}
		loadedPlugin, err := pluginInstance.Host.LoadPlugin(ctx, pluginInstance.Metadata, pluginInstance.PluginDirectory)
		if err != nil {
			return err
		}
		pluginInstance.setImplementation(loadedPlugin)
		pluginInstance.RuntimeLoaded = true
	}
	if pluginInstance.Implementation() == nil {
		return fmt.Errorf("plugin runtime is not loaded: %s", pluginInstance.Metadata.GetName(ctx))
	}
	if pluginInstance.initCycleFinished() {
		pluginInstance.beginInitCycle()
	}
	if pluginInstance.process != nil {
		pluginInstance.armProcessHotkeys(ctx)
	}
	l.initPluginLocked(ctx, pluginInstance)
	initialized, initErr := pluginInstance.initStatus()
	if initErr != nil {
		return initErr
	}
	if !initialized {
		return fmt.Errorf("plugin did not initialize: %s", pluginInstance.Metadata.GetName(ctx))
	}
	if p := pluginInstance.process; p != nil {
		p.mu.Lock()
		p.idleSince = time.Now()
		p.mu.Unlock()
	}
	return nil
}

// clearRuntimeCallbacks drops callbacks registered during Init so a later
// enable starts from a clean plugin lifecycle.
func (l *pluginLifecycle) clearRuntimeCallbacks(pluginInstance *Instance) {
	if api, ok := pluginInstance.API.(*APIImpl); ok {
		api.stopHotkeys()
	}
	pluginInstance.toastEpoch.Add(1)
	stopPluginAudio(pluginInstance.Metadata.Id)
	stopPluginSpeech(pluginInstance.Metadata.Id)
	if l.releasePresentation != nil {
		l.releasePresentation(pluginInstance.Metadata.Id)
	}
	l.clearGuestRegistrations(pluginInstance)
}

// clearGuestRegistrations removes registrations whose handlers were allocated by the old guest.
func (l *pluginLifecycle) clearGuestRegistrations(pluginInstance *Instance) {
	if l.resultActions != nil {
		l.resultActions.Compute(pluginInstance, func(old []*registeredResultAction, _ bool) ([]*registeredResultAction, bool) {
			kept := slices.DeleteFunc(slices.Clone(old), func(r *registeredResultAction) bool { return !r.manifest })
			return kept, len(kept) > 0
		})
	}
	pluginInstance.clearEventSubscriptions()
	pluginInstance.clearPluginTools()
	pluginInstance.setRuntimeQueryCommands(nil)
	// Managed (process != nil) plugins keep runtime trigger keywords across idle exit,
	// process retirement, stop/restart, and guest recovery so those keywords can wake
	// the plugin on demand; DisablePlugin and UnloadPlugin clear them explicitly.
	if pluginInstance.process == nil {
		pluginInstance.setRuntimeTriggerKeywords(nil)
	}
}

// WaitForSystemPlugins blocks until all system plugins have finished loading and initializing.
// This is useful for tests or callers that need to ensure all plugins are ready before querying.
func (l *pluginLifecycle) WaitForSystemPlugins() {
	<-l.systemPluginsReady
}

func (l *pluginLifecycle) GetPluginInstances() []*Instance {
	return l.pluginInstancesSnapshot()
}

func (l *pluginLifecycle) GetPluginInstanceById(pluginId string) *Instance {
	for _, instance := range l.pluginInstancesSnapshot() {
		if strings.EqualFold(instance.Metadata.Id, pluginId) {
			return instance
		}
	}
	return nil
}

// GetSystemPlugin returns the SystemPlugin implementation for the given plugin ID,
// or nil if the plugin is not found or not a system plugin.
func (l *pluginLifecycle) GetSystemPlugin(pluginId string) SystemPlugin {
	instance := l.GetPluginInstanceById(pluginId)
	if instance == nil || !instance.IsSystemPlugin {
		return nil
	}
	return instance.Implementation().(SystemPlugin)
}
