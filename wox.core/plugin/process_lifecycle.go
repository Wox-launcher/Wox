package plugin

import (
	"context"
	"errors"
	"fmt"
	"github.com/Masterminds/semver/v3"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/cloudsync"
	"wox/database"
	"wox/setting"
	"wox/setting/definition"
	"wox/util"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var errWildcardDisabled = errors.New("wildcard query disabled")

// pluginIdleTimeout is the default; users change it with the PluginIdleExitSeconds setting.
const pluginIdleTimeout = time.Duration(setting.DefaultPluginIdleExitSeconds) * time.Second

// pluginIdleTimeoutDuration resolves the user's idle-exit setting and falls back to the default
// when the setting manager is not available (for example in isolated tests).
func pluginIdleTimeoutDuration(ctx context.Context) (timeout time.Duration) {
	timeout = pluginIdleTimeout
	defer func() { _ = recover() }()
	if ws := setting.GetSettingManager().GetWoxSetting(ctx); ws != nil && ws.PluginIdleExitSeconds != nil {
		timeout = time.Duration(setting.NormalizePluginIdleExitSeconds(ws.PluginIdleExitSeconds.Get())) * time.Second
	}
	return timeout
}

type LifecycleMode string

const (
	LifecycleOnDemand   LifecycleMode = "on_demand"
	LifecycleScheduled  LifecycleMode = "scheduled"
	LifecycleBackground LifecycleMode = "background"
)

type LifecycleDeclaration struct {
	Mode            LifecycleMode
	Reason          string
	IntervalSeconds int
	Handler         string
}

// ProcessPolicy reports Core-owned lifecycle permissions.
type ProcessPolicy struct {
	Background bool
	Scheduled  bool
}

type activePinCounts struct {
	playingAudio  int
	openWindow    int
	downloading   int
	aiChat        int
	runningAlarm  int
	runningAction int
	activeTask    int
}

func (c *activePinCounts) add(reason ProcessPinReason, delta int) {
	switch reason {
	case ProcessPinPlayingAudio:
		c.playingAudio += delta
	case ProcessPinOpenWindow:
		c.openWindow += delta
	case ProcessPinDownloading:
		c.downloading += delta
	case ProcessPinAIChat:
		c.aiChat += delta
	case ProcessPinRunningAlarm:
		c.runningAlarm += delta
	case ProcessPinRunningAction:
		c.runningAction += delta
	default:
		c.activeTask += delta
	}
}

func (c *activePinCounts) reasons() []ProcessPinReason {
	var out []ProcessPinReason
	if c.playingAudio > 0 {
		out = append(out, ProcessPinPlayingAudio)
	}
	if c.openWindow > 0 {
		out = append(out, ProcessPinOpenWindow)
	}
	if c.downloading > 0 {
		out = append(out, ProcessPinDownloading)
	}
	if c.aiChat > 0 {
		out = append(out, ProcessPinAIChat)
	}
	if c.runningAlarm > 0 {
		out = append(out, ProcessPinRunningAlarm)
	}
	if c.runningAction > 0 {
		out = append(out, ProcessPinRunningAction)
	}
	if c.activeTask > 0 {
		out = append(out, ProcessPinActiveTask)
	}
	return out
}

type processLifecycle struct {
	implementation                 atomic.Pointer[Plugin]
	sample                         atomic.Pointer[processSample]
	starting, scheduled, suspended atomic.Bool
	policyDB                       *gorm.DB
	backgroundPermission           *setting.WoxSettingValue[bool]
	scheduledPermission            *setting.WoxSettingValue[bool]
	runtimeTriggers                *setting.WoxSettingValue[[]RegisterTriggerKeywordOption]
	transition                     sync.Mutex
	leases                         *util.HashMap[string, string]
	userTasks                      int
	generation                     uint64
	mu                             sync.Mutex
	active                         int
	activeReasons                  activePinCounts
	closing                        bool
	idleSince                      time.Time
	manualStop                     atomic.Bool
	nextRun                        time.Time
	runningSchedule                bool
	crashes                        []time.Time
	// Session-wide resource attribution counters; intentionally survive idle exit.
	peakMemoryBytes   atomic.Uint64
	hostAllocBytes    atomic.Uint64
	abiTransferBytes  atomic.Uint64
	abiPeakPayload    atomic.Uint64
	sqliteRowsWritten atomic.Uint64
	sqliteExecCalls   atomic.Uint64
	retryAt           time.Time
}

func newProcessLifecycle(id string) *processLifecycle {
	return newProcessLifecycleWithDB(id, database.GetDB())
}

// newProcessLifecycleWithDB binds process preferences to the Core settings store.
func newProcessLifecycleWithDB(id string, db *gorm.DB) *processLifecycle {
	p := &processLifecycle{policyDB: db, leases: util.NewHashMap[string, string](), idleSince: time.Now()}
	if db != nil {
		store := setting.NewWoxSettingStore(db)
		id = strings.ToLower(id)
		p.backgroundPermission = setting.NewWoxSettingValue(store, cloudsync.PluginBackgroundSettingPrefix+id, false)
		p.scheduledPermission = setting.NewWoxSettingValue(store, cloudsync.PluginScheduledSettingPrefix+id, false)
		p.runtimeTriggers = setting.NewLocalWoxSettingValue(store, setting.PluginRuntimeTriggerKeywordsPrefix+id, []RegisterTriggerKeywordOption(nil))
	}
	return p
}

func processPermissionAllowed(value *setting.WoxSettingValue[bool]) bool {
	return value != nil && value.Get()
}

func (i *Instance) backgroundAllowed() bool {
	if i.process == nil {
		return true
	}
	// Plugins without a lifecycle declaration are on-demand until the user grants background operation.
	return processPermissionAllowed(i.process.backgroundPermission)
}

// TrackProcessActivity pauses idle expiry until the last outstanding operation returns.
func (i *Instance) TrackProcessActivity() func() {
	return i.trackActivity(false, ProcessPinActiveTask)
}

// TrackProcessActivityWithReason pauses idle expiry and records the specific reason for the pin tooltip.
func (i *Instance) TrackProcessActivityWithReason(reason ProcessPinReason) func() {
	return i.trackActivity(false, reason)
}

// trackActivity closes admission atomically with idle shutdown. Releases from a stopped
// interpreter cannot decrement counters or refresh the idle clock of its replacement.
func (i *Instance) trackActivity(userTask bool, reason ProcessPinReason) func() {
	p := i.process
	if p == nil {
		return func() {}
	}
	p.mu.Lock()
	if p.closing {
		p.mu.Unlock()
		return nil
	}
	generation := p.generation
	p.active++
	p.activeReasons.add(reason, 1)
	if userTask {
		p.userTasks++
	}
	p.mu.Unlock()
	return sync.OnceFunc(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.generation == generation {
			p.active--
			p.activeReasons.add(reason, -1)
			if userTask {
				p.userTasks--
			}
			p.idleSince = time.Now()
		}
	})
}

// useProcess wakes only the addressed instance. Admission and idle exit share the transition lock.
func (l *pluginLifecycle) useProcess(ctx context.Context, i *Instance) (func(), error) {
	return l.admitProcess(ctx, i, true)
}

// admitProcess rechecks permission under the transition lock for queued wildcard queries.
func (l *pluginLifecycle) admitProcess(ctx context.Context, i *Instance, explicit bool) (func(), error) {
	if explicit {
		return l.acquireProcess(ctx, i, processExplicit)
	}
	return l.acquireProcess(ctx, i, processWildcard)
}

// User-selected widgets and Glances may wake idle plugins but must respect manual stops.
func (l *pluginLifecycle) useSelectedSurfaceProcess(ctx context.Context, i *Instance) (func(), error) {
	return l.acquireProcess(ctx, i, processSelectedSurface)
}

type processAdmission uint8

const (
	processExplicit processAdmission = iota
	processWildcard
	processSelectedSurface
)

// acquireProcess validates the caller's admission policy while holding the transition lock.
func (l *pluginLifecycle) acquireProcess(ctx context.Context, i *Instance, admission processAdmission) (func(), error) {
	if i.process == nil {
		return func() {}, nil
	}
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	p := i.process
	p.transition.Lock()
	defer p.transition.Unlock()
	if l.stopping.Load() || pluginInstanceDisabled(i) || l.GetPluginInstanceById(i.Metadata.Id) != i {
		return nil, fmt.Errorf("plugin is unavailable")
	}
	if err := ensureThirdPartyPluginRuntimeAllowed(ctx, ConvertToRuntime(i.Metadata.Runtime)); err != nil {
		return nil, err
	}
	if admission == processSelectedSurface && (p.manualStop.Load() || p.suspended.Load() || i.IsOfflineSuspended()) {
		return nil, fmt.Errorf("plugin is suspended")
	}
	if admission == processWildcard && (p.manualStop.Load() || !i.backgroundAllowed()) {
		return nil, errWildcardDisabled
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if i.RuntimeLoaded && !i.Host.IsStarted(ctx) {
		l.deactivatePluginLocked(ctx, i)
		if !i.backgroundAllowed() {
			i.armProcessHotkeys(ctx)
		}
	}
	l.resumeProcessWakeups(p)
	// A new keystroke may cancel this query while the next one needs the same interpreter.
	parent := context.WithoutCancel(ctx)
	if admission == processSelectedSurface {
		parent = ctx
	}
	startCtx, cancel := context.WithTimeout(parent, time.Minute)
	defer cancel()
	if l.stopCtx != nil {
		detach := context.AfterFunc(l.stopCtx, cancel)
		defer detach()
	}
	if err := l.activatePluginOnline(startCtx, i); err != nil {
		if !l.stopping.Load() && !pluginInstanceDisabled(i) && !i.IsOfflineSuspended() {
			i.armProcessHotkeys(startCtx)
		}
		return nil, err
	}
	// Surface callers must receive the lease to release it,
	// including when cancellation raced with successful activation.
	if admission != processSelectedSurface {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	done := i.TrackProcessActivity()
	if done == nil {
		return nil, fmt.Errorf("plugin is stopping")
	}
	return done, nil
}

func (m *Manager) UsePluginProcess(ctx context.Context, i *Instance) (func(), error) {
	return m.lifecycle.useProcess(ctx, i)
}

// A paused process has no runnable alarm deadline. Resuming must rearm the scheduler.
func (l *pluginLifecycle) resumeProcessWakeups(p *processLifecycle) {
	stopped := p.manualStop.Swap(false)
	suspended := p.suspended.Swap(false)
	if stopped || suspended {
		l.wakePeriodic()
	}
	if (stopped || suspended) && l.alarms != nil {
		l.alarms.Wake()
	}
}

func (m *Metadata) ValidateLifecycle() error {
	for _, item := range m.SettingDefinitions {
		if item.Type == definition.PluginSettingDefinitionTypeWoxView {
			required, err := semver.NewVersion(m.MinWoxVersion)
			if err != nil || required.LessThan(semver.MustParse(SettingPageMinWoxVersion)) {
				return fmt.Errorf("woxview settings require MinWoxVersion >= %s", SettingPageMinWoxVersion)
			}
			break
		}
	}
	if m.IsSupportFeature(MetadataFeatureUnifiedRefresh) {
		if err := validateRefreshVersion(m.MinWoxVersion); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	for _, t := range m.PluginTools {
		if !manifestHandlerName.MatchString(t.Handler) || seen[t.Name] {
			return fmt.Errorf("invalid or duplicate manifest tool %s", t.Name)
		}
		seen[t.Name] = true
		if e := validatePluginToolName(t.Name); e != nil {
			return fmt.Errorf("%s", e.Message)
		}
		if e := validatePluginToolDescription(t.Description); e != nil {
			return fmt.Errorf("%s", e.Message)
		}
		if _, e := compilePluginToolSchema(t.InputSchema, true); e != nil {
			return fmt.Errorf("%s", e.Message)
		}
		if _, e := compilePluginToolSchema(t.OutputSchema, false); e != nil {
			return fmt.Errorf("%s", e.Message)
		}
	}
	clear(seen)
	for _, a := range m.ResultActions {
		if !manifestHandlerName.MatchString(a.Handler) || seen[a.Id] {
			return fmt.Errorf("invalid or duplicate manifest action %s", a.Id)
		}
		seen[a.Id] = true
		if e := ValidateResultActionDescriptor(a.ResultActionDescriptor); e != nil {
			return e
		}
	}
	if m.Lifecycle == nil {
		return nil
	}
	d := m.Lifecycle
	switch d.Mode {
	case LifecycleOnDemand:
		return nil
	case LifecycleBackground:
		if strings.TrimSpace(d.Reason) == "" {
			return fmt.Errorf("background lifecycle requires Reason")
		}
	case LifecycleScheduled:
		if d.IntervalSeconds < 1 || int64(d.IntervalSeconds) > (1<<63-1)/int64(time.Second) || strings.TrimSpace(d.Reason) == "" {
			return fmt.Errorf("scheduled lifecycle requires Reason and IntervalSeconds >= 1")
		}
		if (d.Handler != "" || !m.IsSupportFeature(MetadataFeatureUnifiedRefresh)) && !manifestHandlerName.MatchString(d.Handler) {
			return fmt.Errorf("scheduled lifecycle requires a valid Handler")
		}
	default:
		return fmt.Errorf("unknown lifecycle mode %q", d.Mode)
	}
	return nil
}

type AcquireKeepAliveOption struct{ Reason, LeaseID, Key string }
type AcquireKeepAliveResult struct {
	Success         bool
	LeaseID, ErrMsg string
}
type ReleaseKeepAliveOption struct{ LeaseID string }
type ReleaseKeepAliveResult struct {
	Success bool
	ErrMsg  string
}

// TrackUserTask admits leases only from the context of an interactive host callback.
func (i *Instance) TrackUserTask() func() {
	return i.trackActivity(true, ProcessPinActiveTask)
}

// TrackGuestUserTask gives an embedded runtime the same lease eligibility as an IPC callback.
func (a *APIImpl) TrackGuestUserTask() func() {
	return a.pluginInstance.TrackUserTask()
}

func (p *processLifecycle) hasActiveUserTask() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.userTasks > 0 && p.implementation.Load() != nil && !p.closing
}

// ReleaseGuestResources runs under the host call gate, before a replacement module can acquire handles.
func (a *APIImpl) ReleaseGuestResources() {
	for _, key := range pluginArchives.Keys() {
		detachArchive(key, a.pluginInstance)
	}
	if p := a.pluginInstance.process; p != nil {
		p.mu.Lock()
		p.leases.Clear()
		p.idleSince = time.Now()
		p.mu.Unlock()
	}
}

// AcquireKeepAlive binds an idempotent task lease to the current plugin process.
func (a *APIImpl) AcquireKeepAlive(ctx context.Context, option AcquireKeepAliveOption) AcquireKeepAliveResult {
	p := a.pluginInstance.process
	if p == nil || strings.TrimSpace(option.Reason) == "" {
		return AcquireKeepAliveResult{ErrMsg: "a running external plugin and a reason are required"}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.userTasks == 0 || p.implementation.Load() == nil || p.closing {
		return AcquireKeepAliveResult{ErrMsg: "keep-alive requires an active user task"}
	}
	id := strings.TrimSpace(option.LeaseID)
	if id == "" {
		id = strings.TrimSpace(option.Key)
	}
	if id == "" {
		id = uuid.NewString()
	}
	p.leases.Store(id, strings.TrimSpace(option.Reason))
	return AcquireKeepAliveResult{Success: true, LeaseID: id}
}

// ReleaseKeepAlive restarts the idle countdown when the last lease is released.
func (a *APIImpl) ReleaseKeepAlive(ctx context.Context, option ReleaseKeepAliveOption) ReleaseKeepAliveResult {
	option.LeaseID = strings.TrimSpace(option.LeaseID)
	p := a.pluginInstance.process
	if p == nil || option.LeaseID == "" {
		return ReleaseKeepAliveResult{ErrMsg: "a lease ID is required"}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.leases.Delete(option.LeaseID)
	p.idleSince = time.Now()
	return ReleaseKeepAliveResult{Success: true}
}

// recordBackgroundFailure counts failed initializations and unexpected exits against the same retry budget.
func (i *Instance) recordBackgroundFailure(ctx context.Context, now time.Time) {
	p := i.process
	p.crashes = slices.DeleteFunc(p.crashes, func(t time.Time) bool { return now.Sub(t) > 5*time.Minute })
	p.crashes = append(p.crashes, now)
	p.mu.Lock()
	p.retryAt = now.Add(time.Second << min(len(p.crashes), 6))
	p.mu.Unlock()
	if len(p.crashes) >= 3 {
		p.manualStop.Store(true)
		p.suspended.Store(true)
		i.processAlert(ctx, "ui_plugin_process_crash_loop")
		i.API.Log(ctx, LogLevelWarning, "plugin suspended after repeated crashes")
	}
}

func (p *processLifecycle) backgroundRetryAt() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.retryAt
}

// maintainProcess handles health and idle expiry independently of periodic work.
func (l *pluginLifecycle) maintainProcess(ctx context.Context, i *Instance, visible bool, now time.Time) {
	p := i.process
	if !p.transition.TryLock() {
		return
	}
	defer p.transition.Unlock()
	if l.stopping.Load() || l.GetPluginInstanceById(i.Metadata.Id) != i || pluginInstanceDisabled(i) || p.manualStop.Load() {
		return
	}
	if i.RuntimeLoaded && !i.Host.IsStarted(ctx) {
		l.deactivatePluginLocked(ctx, i)
		if i.backgroundAllowed() {
			i.recordBackgroundFailure(ctx, now)
		} else {
			i.armProcessHotkeys(ctx)
		}
		return
	}
	if i.RuntimeLoaded {
		i.sampleResources(ctx, now)
	}
	if p.runningSchedule {
		return
	}
	if i.backgroundAllowed() {
		if !i.RuntimeLoaded && !now.Before(p.backgroundRetryAt()) {
			if err := l.activatePluginOnline(ctx, i); err != nil {
				i.recordBackgroundFailure(ctx, now)
			}
		}
		return
	}
	if !i.RuntimeLoaded {
		return
	}
	p.mu.Lock()
	if visible || p.active > 0 || p.leases.Len() > 0 {
		p.idleSince = now
	}
	idle := !visible && p.active == 0 && p.leases.Len() == 0 && now.Sub(p.idleSince) >= pluginIdleTimeoutDuration(ctx)
	if idle {
		p.closing = true
	}
	p.mu.Unlock()
	if idle {
		l.deactivatePluginLocked(ctx, i)
		i.armProcessHotkeys(ctx)
	}
}

// registerProcessPlugin publishes metadata and settings before any plugin RPC can arrive.
func (l *pluginLifecycle) registerProcessPlugin(ctx context.Context, pool *ProcessPool, m Metadata, offline bool) error {
	settings, err := setting.GetSettingManager().LoadPluginSetting(ctx, m.Id, m.SettingDefinitions.ToMap())
	if err != nil {
		return err
	}
	i := &Instance{Metadata: m, PluginDirectory: m.Directory, Setting: settings, process: newProcessLifecycle(m.Id), Host: &dedicatedHost{ProcessPool: pool, id: m.Id}}
	i.API = NewAPI(i)
	i.process.transition.Lock()
	defer i.process.transition.Unlock()
	i.beginInitCycle()
	if err := l.indexProcessManifest(ctx, i); err != nil {
		l.resultActions.Delete(i)
		return err
	}
	if !l.appendPluginInstance(i) {
		l.resultActions.Delete(i)
		return nil
	}
	if !settings.Disabled.Get() {
		l.restoreRuntimeTriggerKeywords(ctx, i)
	}
	if offline || settings.Disabled.Get() || !i.backgroundAllowed() {
		if !offline && !settings.Disabled.Get() {
			// Keep the plugin editable after a binding error, but exclude this
			// incomplete startup from persistent shortcut cleanup.
			if err := i.armProcessHotkeys(ctx); err != nil {
				l.startupHotkeysIncomplete.Store(true)
			}
		}
		i.finishInit(false, nil)
		return nil
	}
	if err := l.activatePluginOnline(ctx, i); err != nil {
		i.finishInit(false, err)
		i.recordBackgroundFailure(ctx, time.Now())
		return err
	}
	return nil
}

// maintainStandby avoids keeping unused interpreters resident while the launcher is hidden.
func (l *pluginLifecycle) maintainStandby(ctx context.Context, pool *ProcessPool, visible bool, now time.Time) {
	if pool.disableStandby {
		return
	}
	var enabled bool
	if visible {
		enabled = slices.ContainsFunc(l.pluginInstancesSnapshot(), func(i *Instance) bool {
			h, ok := i.Host.(*dedicatedHost)
			return ok && h.ProcessPool == pool && !pluginInstanceDisabled(i)
		})
	}
	pool.mu.Lock()
	if visible {
		pool.hiddenSince = time.Time{}
	} else if pool.hiddenSince.IsZero() {
		pool.hiddenSince = now
	}
	if (visible && !enabled) || (!visible && now.Sub(pool.hiddenSince) >= pluginIdleTimeoutDuration(ctx)) {
		if pool.reclaimed {
			pool.mu.Unlock()
			return
		}
		pool.reclaimed = true
		host, _ := pool.releaseStandbyLocked(false)
		pool.mu.Unlock()
		if host != nil {
			host.Stop(ctx)
		}
		return
	}
	if visible {
		pool.reclaimed = false
	}
	standbyEnabled := pool.standbyEnabled()
	var removed Host
	if pool.standby != nil && (!standbyEnabled || !pool.standby.IsStarted(ctx)) {
		removed = pool.standby
		pool.standby = nil
	}
	refill := visible && standbyEnabled && pool.standby == nil
	generation := pool.generation
	pool.mu.Unlock()
	if removed != nil {
		removed.Stop(ctx)
	}
	if refill {
		_ = pool.warm(ctx, generation, false)
	}
}

// runScheduled enforces the scheduler deadline and rechecks the process generation before cleanup.
func (l *pluginLifecycle) runScheduled(ctx context.Context, i *Instance, d LifecycleDeclaration) {
	err := l.runScheduleTask(ctx, i, func(ctx context.Context, implementation Plugin) error {
		if dispatcher, ok := implementation.(manifestDispatcher); ok {
			return dispatcher.RunScheduled(ctx, d.Handler)
		}
		return fmt.Errorf("missing scheduled handler")
	})
	if err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("scheduled plugin run failed: %v", err))
	}
}

// Both scheduled entry points run under the same permission, timeout and generation guards.
func (l *pluginLifecycle) runScheduleTask(ctx context.Context, i *Instance, invoke func(context.Context, Plugin) error) error {
	p := i.process
	l.offlineLifecycle.RLock()
	p.transition.Lock()
	if i.IsOfflineSuspended() || l.stopping.Load() || !processPermissionAllowed(p.scheduledPermission) || p.manualStop.Load() || p.suspended.Load() || pluginInstanceDisabled(i) || l.GetPluginInstanceById(i.Metadata.Id) != i {
		p.runningSchedule = false
		p.scheduled.Store(false)
		p.transition.Unlock()
		l.offlineLifecycle.RUnlock()
		return context.Canceled
	}
	err := l.activatePluginOnline(ctx, i)
	host := i.Host.(*dedicatedHost)
	generation := host.current()
	// Capture the implementation under the transition lock. Never send a
	// scheduled task to a replacement that was loaded after admission.
	implementation := i.Implementation()
	_, legacy := implementation.(manifestDispatcher)
	missing := !legacy && !i.Metadata.IsSupportFeature(MetadataFeatureUnifiedRefresh)
	p.transition.Unlock()
	l.offlineLifecycle.RUnlock()
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		l.offlineLifecycle.RLock()
		defer l.offlineLifecycle.RUnlock()
		p.transition.Lock()
		defer p.transition.Unlock()
		p.runningSchedule = false
		p.scheduled.Store(false)
		if generation != nil && host.current() == generation && l.GetPluginInstanceById(i.Metadata.Id) == i {
			if ctx.Err() != nil {
				host.Stop(cleanupCtx)
			}
			p.mu.Lock()
			pinned := p.active > 0 || p.leases.Len() > 0
			retire := !pinned && !i.backgroundAllowed() && (l.pinnedOwners == nil || !l.pinnedOwners(cleanupCtx)[i.Metadata.Id])
			if retire {
				p.closing = true
			}
			p.mu.Unlock()
			if ctx.Err() != nil || missing || retire {
				l.deactivatePluginLocked(cleanupCtx, i)
				if !i.IsOfflineSuspended() && !p.manualStop.Load() && !pluginInstanceDisabled(i) && !l.stopping.Load() {
					i.armProcessHotkeys(cleanupCtx)
				}
			}
		}
	}()
	if err != nil {
		return err
	}
	if ctx.Err() != nil || !processPermissionAllowed(p.scheduledPermission) {
		return context.Canceled
	}
	return invoke(WithBackgroundSchedule(ctx), implementation)
}

// validateReplacement respects the install deadline and never overrides a manual stop.
func (l *pluginLifecycle) validateReplacement(ctx context.Context, inst *Instance) error {
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	p := inst.process
	p.transition.Lock()
	defer p.transition.Unlock()
	if l.stopping.Load() || p.manualStop.Load() || p.suspended.Load() || pluginInstanceDisabled(inst) {
		return fmt.Errorf("plugin %s is unavailable for upgrade validation", inst.Metadata.Id)
	}
	return l.activatePluginOnline(ctx, inst)
}

// retireIdleOnDemandPlugin stops an on-demand plugin immediately after temporary use unless pinned.
func (m *Manager) retireIdleOnDemandPlugin(ctx context.Context, inst *Instance) {
	m.retireIdleGeneration(ctx, inst, nil)
}

// An old batch cannot retire a replacement that loaded after a timeout or manual restart.
func (m *Manager) retireIdleGeneration(ctx context.Context, inst *Instance, generation *uint64) {
	if inst == nil || inst.process == nil || inst.backgroundAllowed() {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	l := &m.lifecycle
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	p := inst.process
	p.transition.Lock()
	defer p.transition.Unlock()
	if l.stopping.Load() || l.GetPluginInstanceById(inst.Metadata.Id) != inst || !inst.RuntimeLoaded || (generation != nil && *generation != p.generation) {
		return
	}
	p.mu.Lock()
	pinned := p.runningSchedule || p.active > 0 || p.leases.Len() > 0
	retire := !pinned && !inst.backgroundAllowed() && (l.pinnedOwners == nil || !l.pinnedOwners(cleanupCtx)[inst.Metadata.Id])
	if retire {
		p.closing = true
	}
	p.mu.Unlock()
	if retire {
		l.deactivatePluginLocked(cleanupCtx, inst)
		if !inst.IsOfflineSuspended() && !p.manualStop.Load() && !pluginInstanceDisabled(inst) && !l.stopping.Load() {
			inst.armProcessHotkeys(cleanupCtx)
		}
	}
}
