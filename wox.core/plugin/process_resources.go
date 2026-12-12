package plugin

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"wox/cloudsync"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/network"
	"wox/setting"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/processmemory"

	"gorm.io/gorm"
)

type ProcessState string

const (
	ProcessSleeping   ProcessState = "sleeping"
	ProcessStarting   ProcessState = "starting"
	ProcessRunning    ProcessState = "running"
	ProcessKeepAlive  ProcessState = "keep_alive"
	ProcessScheduled  ProcessState = "scheduled"
	ProcessBackground ProcessState = "background"
	ProcessWarning    ProcessState = "warning"
	ProcessSuspended  ProcessState = "suspended"
)

// Sustained-usage thresholds for ProcessWarning. A value must stay above its threshold for the whole
// duration; dropping below it once resets the timer, so short spikes never raise a warning.
const (
	ProcessHighMemoryThresholdMB = 500
	ProcessHighMemoryBytes       = uint64(ProcessHighMemoryThresholdMB) << 20
	ProcessHighMemoryDuration    = 60 * time.Second
	ProcessHighCPUThresholdPct   = 80
	ProcessHighCPUDuration       = 60 * time.Second
)

// ProcessWarningKind identifies which sustained resource threshold triggered ProcessWarning.
type ProcessWarningKind string

const (
	ProcessWarningNone          ProcessWarningKind = ""
	ProcessWarningHighCPU       ProcessWarningKind = "high_cpu"
	ProcessWarningHighMemory    ProcessWarningKind = "high_memory"
	ProcessWarningHighCPUMemory ProcessWarningKind = "high_cpu_memory"
)

// MessageKey returns the Wox i18n key that names this warning kind.
func (k ProcessWarningKind) MessageKey() string {
	switch k {
	case ProcessWarningHighCPU:
		return "ui_plugin_process_warning_high_cpu"
	case ProcessWarningHighMemory:
		return "ui_plugin_process_warning_high_memory"
	case ProcessWarningHighCPUMemory:
		return "ui_plugin_process_warning_high_cpu_memory"
	default:
		return "ui_plugin_process_warning"
	}
}

// HostActivityStats summarizes cumulative host-side work attributed to this plugin during the
// current Wox session, surviving idle exit so developers can trace host heap or SQLite growth.
type HostActivityStats struct {
	HostAllocBytes    uint64
	ABITransferBytes  uint64
	ABIPeakPayload    uint64
	SQLiteRowsWritten uint64
	SQLiteExecCalls   uint64
	SQLiteOpenDBs     int
}

type ProcessSnapshot struct {
	Mode                   LifecycleMode
	Reason                 string
	State                  ProcessState
	WarningKind            ProcessWarningKind
	PID                    int
	MemoryBytes, PeakBytes uint64
	CPUPercent             float64
	HostActivity           HostActivityStats
	Children               []processmemory.DescendantProcess
	Reasons                []string
	PinReasons             []ProcessPinReason
	IdleSeconds            int
	IntervalSeconds        int
	NextRunSeconds         *int
	Policy                 ProcessPolicy
}

// IsRunning reports whether the plugin currently has a live OS process or in-process runtime instance.
func (s ProcessSnapshot) IsRunning() bool {
	if s.PID > 0 {
		return true
	}
	switch s.State {
	case ProcessRunning, ProcessKeepAlive, ProcessScheduled, ProcessBackground, ProcessWarning:
		return true
	default:
		return false
	}
}

// FormatScheduleInterval formats a scheduled wake-up interval in seconds into a localized human-readable string.
func FormatScheduleInterval(seconds int, translate func(key string) string) string {
	if seconds <= 0 {
		return ""
	}
	resolvePattern := func(key, fallback, placeholder string) string {
		if translate != nil {
			if translated := translate(key); strings.Contains(translated, placeholder) {
				return translated
			}
		}
		return fallback
	}
	switch {
	case seconds >= 86400 && seconds%86400 == 0:
		return fmt.Sprintf(resolvePattern("ui_plugin_process_schedule_every_days", "Every %d d", "%d"), seconds/86400)
	case seconds >= 3600 && seconds < 86400 && seconds%3600 == 0:
		return fmt.Sprintf(resolvePattern("ui_plugin_process_schedule_every_hours", "Every %d h", "%d"), seconds/3600)
	case seconds >= 60 && seconds < 3600 && seconds%60 == 0:
		return fmt.Sprintf(resolvePattern("ui_plugin_process_schedule_every_minutes", "Every %d min", "%d"), seconds/60)
	case seconds < 60:
		return fmt.Sprintf(resolvePattern("ui_plugin_process_schedule_every_seconds", "Every %d s", "%d"), seconds)
	default:
		var parts []string
		if d := seconds / 86400; d > 0 {
			parts = append(parts, fmt.Sprintf("%dd", d))
			seconds %= 86400
		}
		if h := seconds / 3600; h > 0 {
			parts = append(parts, fmt.Sprintf("%dh", h))
			seconds %= 3600
		}
		if m := seconds / 60; m > 0 {
			parts = append(parts, fmt.Sprintf("%dm", m))
			seconds %= 60
		}
		if seconds > 0 {
			parts = append(parts, fmt.Sprintf("%ds", seconds))
		}
		return fmt.Sprintf(resolvePattern("ui_plugin_process_schedule_every", "Every %s", "%s"), strings.Join(parts, " "))
	}
}

type processSample struct {
	snapshot ProcessSnapshot
	sampled  time.Time
	cpu      map[int]time.Duration
	// Each dimension tracks when it first went (and stayed) above its threshold.
	highCPUSince    time.Time
	highMemorySince time.Time
	// inProcess samples have no PID, so generation and host identity tell instances apart.
	inProcess bool
	host      Host
	cpuTotal  time.Duration
}

// sampleResources measures only members of the host group/job, including surviving orphan helpers.
func (i *Instance) sampleResources(ctx context.Context, now time.Time) {
	p := i.process
	host := i.Host.(*dedicatedHost).current()
	if embedded, ok := host.(InProcessResourceHost); ok {
		i.sampleInProcessResources(ctx, now, host, embedded)
		return
	}
	source, ok := host.(interface {
		ProcessMembers() ([]processmemory.DescendantProcess, error)
	})
	if !ok {
		return
	}
	members, err := source.ProcessMembers()
	if err != nil {
		return
	}
	pid := hostPID(host)
	prev := p.sample.Load()
	sample := &processSample{sampled: now, cpu: make(map[int]time.Duration, len(members))}
	s := &sample.snapshot
	s.PID = pid
	var elapsedCPU time.Duration
	for _, member := range members {
		if member.ProcessID != pid {
			s.Children = append(s.Children, member)
		}
		memory, _ := processmemory.GetProcessMemoryBytes(member.ProcessID)
		s.MemoryBytes += memory
		cpu, err := processmemory.ProcessCPUTime(member.ProcessID)
		if err != nil {
			continue
		}
		sample.cpu[member.ProcessID] = cpu
		if prev != nil && prev.snapshot.PID == pid {
			if last, ok := prev.cpu[member.ProcessID]; ok && cpu >= last {
				elapsedCPU += cpu - last
			}
		}
	}
	s.PeakBytes = s.MemoryBytes
	i.RecordPeakMemory(s.MemoryBytes)
	if prev != nil {
		s.PeakBytes = max(s.PeakBytes, prev.snapshot.PeakBytes)
		if prev.snapshot.PID == pid && now.After(prev.sampled) {
			s.CPUPercent = float64(elapsedCPU) * 100 / float64(now.Sub(prev.sampled))
		}
	}
	alertKey := evaluateResourceWarning(prev, prev != nil && prev.snapshot.PID == pid, now, sample)
	p.sample.Store(sample)
	if alertKey != "" {
		i.processAlert(ctx, alertKey)
	}
}

// evaluateResourceWarning updates the sustained-usage timers and warning kind of sample from the
// previous sample of the same process. It returns the alert i18n key only when a dimension newly
// enters warning, so steady state and de-escalation never repeat the alert.
func evaluateResourceWarning(prev *processSample, same bool, now time.Time, sample *processSample) string {
	s := &sample.snapshot
	if same && s.CPUPercent > ProcessHighCPUThresholdPct {
		sample.highCPUSince = prev.sampled
		if !prev.highCPUSince.IsZero() {
			sample.highCPUSince = prev.highCPUSince
		}
	}
	if s.MemoryBytes > ProcessHighMemoryBytes {
		sample.highMemorySince = now
		if same && !prev.highMemorySince.IsZero() {
			sample.highMemorySince = prev.highMemorySince
		}
	}
	highCPU := !sample.highCPUSince.IsZero() && now.Sub(sample.highCPUSince) >= ProcessHighCPUDuration
	highMemory := !sample.highMemorySince.IsZero() && now.Sub(sample.highMemorySince) >= ProcessHighMemoryDuration
	switch {
	case highCPU && highMemory:
		s.State, s.WarningKind = ProcessWarning, ProcessWarningHighCPUMemory
	case highCPU:
		s.State, s.WarningKind = ProcessWarning, ProcessWarningHighCPU
	case highMemory:
		s.State, s.WarningKind = ProcessWarning, ProcessWarningHighMemory
	default:
		return ""
	}
	prevCPU := same && (prev.snapshot.WarningKind == ProcessWarningHighCPU || prev.snapshot.WarningKind == ProcessWarningHighCPUMemory)
	prevMemory := same && (prev.snapshot.WarningKind == ProcessWarningHighMemory || prev.snapshot.WarningKind == ProcessWarningHighCPUMemory)
	if (highCPU && !prevCPU) || (highMemory && !prevMemory) {
		return s.WarningKind.MessageKey()
	}
	return ""
}

// sampleInProcessResources applies the same memory and sustained-CPU warnings to embedded
// runtimes, using the runtime's own counters because there is no OS process to measure.
func (i *Instance) sampleInProcessResources(ctx context.Context, now time.Time, host Host, embedded InProcessResourceHost) {
	p := i.process
	prev := p.sample.Load()
	sample := &processSample{sampled: now, inProcess: true, host: host, cpuTotal: embedded.InProcessCPUTime()}
	s := &sample.snapshot
	s.MemoryBytes = embedded.InProcessMemoryBytes()
	s.PeakBytes = s.MemoryBytes
	i.RecordPeakMemory(s.MemoryBytes)
	same := prev != nil && prev.inProcess && prev.host == host
	if same {
		s.PeakBytes = max(s.PeakBytes, prev.snapshot.PeakBytes)
		if now.After(prev.sampled) && sample.cpuTotal >= prev.cpuTotal {
			s.CPUPercent = float64(sample.cpuTotal-prev.cpuTotal) * 100 / float64(now.Sub(prev.sampled))
		}
	}
	alertKey := evaluateResourceWarning(prev, same, now, sample)
	p.sample.Store(sample)
	if alertKey != "" {
		i.processAlert(ctx, alertKey)
	}
}

func recordAtomicMax(target *atomic.Uint64, value uint64) {
	for {
		current := target.Load()
		if value <= current || target.CompareAndSwap(current, value) {
			return
		}
	}
}

// RecordPeakMemory updates the session-wide high-water mark for this plugin's reported memory.
func (i *Instance) RecordPeakMemory(bytes uint64) {
	if i == nil || i.process == nil || bytes == 0 {
		return
	}
	recordAtomicMax(&i.process.peakMemoryBytes, bytes)
}

// RecordHostAlloc attributes Go heap allocations observed during a host-managed plugin call.
func (i *Instance) RecordHostAlloc(bytes uint64) {
	if i == nil || i.process == nil || bytes == 0 {
		return
	}
	i.process.hostAllocBytes.Add(bytes)
}

// RecordABITransfer records bytes marshaled across the plugin ABI and tracks the largest payload.
func (i *Instance) RecordABITransfer(bytes uint64) {
	if i == nil || i.process == nil || bytes == 0 {
		return
	}
	i.process.abiTransferBytes.Add(bytes)
	recordAtomicMax(&i.process.abiPeakPayload, bytes)
}

// RecordSQLiteWrite records committed SQLite write operations and total rows written by this plugin.
func (i *Instance) RecordSQLiteWrite(rows uint64) {
	if i == nil || i.process == nil {
		return
	}
	i.process.sqliteExecCalls.Add(1)
	if rows > 0 {
		i.process.sqliteRowsWritten.Add(rows)
	}
}

// HostActivityStats returns session-wide host resource attribution for this plugin.
func (i *Instance) HostActivityStats() HostActivityStats {
	if i == nil || i.process == nil {
		return HostActivityStats{}
	}
	p := i.process
	return HostActivityStats{
		HostAllocBytes:    p.hostAllocBytes.Load(),
		ABITransferBytes:  p.abiTransferBytes.Load(),
		ABIPeakPayload:    p.abiPeakPayload.Load(),
		SQLiteRowsWritten: p.sqliteRowsWritten.Load(),
		SQLiteExecCalls:   p.sqliteExecCalls.Load(),
		SQLiteOpenDBs:     CountPluginDBs(i.Metadata.Id),
	}
}

// ProcessStatus returns a detached snapshot for settings without waking the process.
func (i *Instance) ProcessStatus() *ProcessSnapshot {
	if i == nil || i.process == nil {
		return nil
	}
	p := i.process
	s := ProcessSnapshot{
		State: ProcessSleeping,
		Policy: ProcessPolicy{
			Background: i.backgroundAllowed(),
			Scheduled:  processPermissionAllowed(p.scheduledPermission),
		},
		PID:          hostPID(i.Host),
		PeakBytes:    p.peakMemoryBytes.Load(),
		HostActivity: i.HostActivityStats(),
	}
	s.Mode = LifecycleOnDemand
	if d := i.Metadata.Lifecycle; d != nil {
		s.Mode = d.Mode
		s.Reason = d.Reason
		if d.Mode == LifecycleScheduled && d.IntervalSeconds > 0 {
			s.IntervalSeconds = d.IntervalSeconds
		}
	}
	embeddedRunning := false
	var embeddedHost InProcessResourceHost
	if dh, ok := i.Host.(*dedicatedHost); ok && dh.isInProcess() {
		embeddedRunning = dh.IsStarted(context.Background())
		if embeddedRunning {
			embeddedHost, _ = dh.current().(InProcessResourceHost)
		}
	}
	if sample := p.sample.Load(); sample != nil {
		s.PeakBytes = max(s.PeakBytes, sample.snapshot.PeakBytes)
		if embeddedRunning && sample.inProcess && sample.host == i.Host.(*dedicatedHost).current() {
			s.MemoryBytes = sample.snapshot.MemoryBytes
			s.CPUPercent = sample.snapshot.CPUPercent
			s.State = sample.snapshot.State
			s.WarningKind = sample.snapshot.WarningKind
		} else if s.PID > 0 && s.PID == sample.snapshot.PID {
			s.MemoryBytes = sample.snapshot.MemoryBytes
			s.CPUPercent = sample.snapshot.CPUPercent
			s.Children = slices.Clone(sample.snapshot.Children)
			s.State = sample.snapshot.State
			s.WarningKind = sample.snapshot.WarningKind
		}
	}
	// Populate live footprint immediately after an embedded runtime wakes, before the 5s watchdog sample tick.
	if embeddedRunning && embeddedHost != nil && s.MemoryBytes == 0 {
		s.MemoryBytes = embeddedHost.InProcessMemoryBytes()
		s.PeakBytes = max(s.PeakBytes, s.MemoryBytes)
	}
	p.mu.Lock()
	s.IdleSeconds = max(0, int((pluginIdleTimeoutDuration(context.Background()) - time.Since(p.idleSince)).Seconds()))
	if reasons := p.activeReasons.reasons(); len(reasons) > 0 {
		s.PinReasons = append(s.PinReasons, reasons...)
	} else if p.active > 0 {
		s.PinReasons = append(s.PinReasons, ProcessPinActiveTask)
	}
	if d := i.Metadata.Lifecycle; d != nil && d.Mode == LifecycleScheduled && s.Policy.Scheduled && !pluginInstanceDisabled(i) {
		remaining := d.IntervalSeconds
		if !p.nextRun.IsZero() {
			remaining = max(0, int(math.Ceil(time.Until(p.nextRun).Seconds())))
		}
		s.NextRunSeconds = &remaining
	}
	p.mu.Unlock()
	s.Reasons = p.leases.FilterList(func(string, string) bool { return true })
	slices.Sort(s.Reasons)
	if s.State == ProcessWarning {
		return &s
	}
	switch {
	case p.suspended.Load():
		s.State = ProcessSuspended
	case p.starting.Load():
		s.State = ProcessStarting
	case s.PID == 0 && !embeddedRunning:
		s.State = ProcessSleeping
	case len(s.Reasons) > 0:
		s.State = ProcessKeepAlive
	case p.scheduled.Load():
		s.State = ProcessScheduled
	case i.backgroundAllowed():
		s.State = ProcessBackground
	default:
		s.State = ProcessRunning
	}
	return &s
}

// ControlProcess serializes user controls with watchdog recovery and idle exit.
func (m *Manager) ControlProcess(ctx context.Context, id string, restart bool) error {
	i := m.GetPluginInstanceById(id)
	if i == nil || i.process == nil {
		return fmt.Errorf("no external process for %s", id)
	}
	l := &m.lifecycle
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	p := i.process
	p.transition.Lock()
	defer p.transition.Unlock()
	if l.GetPluginInstanceById(id) != i {
		return fmt.Errorf("plugin replaced: %s", id)
	}
	if restart && network.IsOffline() {
		return network.ErrOffline
	}
	if restart {
		l.resumeProcessWakeups(p)
	} else {
		p.manualStop.Store(true)
		p.suspended.Store(false)
	}
	p.crashes = nil
	p.retryAt = time.Time{}
	l.deactivatePluginLocked(ctx, i)
	if restart && !pluginInstanceDisabled(i) {
		if err := l.activatePluginOnline(ctx, i); err != nil {
			if !l.stopping.Load() && !network.IsOffline() {
				i.armProcessHotkeys(ctx)
			}
			return err
		}
	}
	return nil
}

type ProcessPermission string

const (
	PermissionBackground ProcessPermission = "background"
	PermissionScheduled  ProcessPermission = "scheduled"
	PermissionOnDemand   ProcessPermission = "on_demand"
)

// SetProcessPermission saves the user preference before changing the runtime.
func (m *Manager) SetProcessPermission(ctx context.Context, id string, key ProcessPermission, allow bool) error {
	i := m.GetPluginInstanceById(id)
	if i == nil || i.process == nil {
		return fmt.Errorf("unknown external plugin %q", id)
	}
	l := &m.lifecycle
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	p := i.process
	p.transition.Lock()
	defer p.transition.Unlock()
	if l.GetPluginInstanceById(id) != i {
		return fmt.Errorf("plugin replaced: %s", id)
	}
	if p.policyDB == nil {
		return fmt.Errorf("plugin process settings are unavailable")
	}
	wasBackground := i.backgroundAllowed()
	var err error
	switch key {
	case PermissionBackground:
		err = p.backgroundPermission.Set(allow)
	case PermissionScheduled:
		err = p.scheduledPermission.Set(allow)
	case PermissionOnDemand:
		err = p.clearProcessPermissions(false)
	default:
		return fmt.Errorf("unknown process permission")
	}
	if err != nil {
		return err
	}
	return l.applyProcessPermission(ctx, i, key, allow, wasBackground)
}

// clearProcessPermissions commits both switches and their oplogs before publishing either change.
func (p *processLifecycle) clearProcessPermissions(uninstalling bool) error {
	return cloudsync.WithLocalSyncMutation(func() error {
		err := p.policyDB.Transaction(func(tx *gorm.DB) error {
			store := setting.NewWoxSettingStore(tx)
			for _, key := range []string{p.backgroundPermission.Key(), p.scheduledPermission.Key()} {
				if uninstalling {
					if err := store.DeleteWithSync(key, true); err != nil {
						return err
					}
				} else if err := store.SetWithSync(key, false, true); err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			p.backgroundPermission.Invalidate()
			p.scheduledPermission.Invalidate()
		}
		return err
	})
}

// RefreshSyncedProcessPermissions reads the committed settings after Cloud Sync releases its lock.
func (m *Manager) RefreshSyncedProcessPermissions(ctx context.Context, id string) {
	i := m.GetPluginInstanceById(id)
	if i == nil || i.process == nil || i.process.policyDB == nil {
		return
	}
	l := &m.lifecycle
	l.offlineLifecycle.RLock()
	defer l.offlineLifecycle.RUnlock()
	p := i.process
	p.transition.Lock()
	defer p.transition.Unlock()
	if l.GetPluginInstanceById(id) != i {
		return
	}
	wasBackground := i.backgroundAllowed()
	wasScheduled := processPermissionAllowed(p.scheduledPermission)
	p.backgroundPermission.Invalidate()
	p.scheduledPermission.Invalidate()
	background := i.backgroundAllowed()
	scheduled := processPermissionAllowed(p.scheduledPermission)
	var err error
	if scheduled != wasScheduled {
		err = l.applyProcessPermission(ctx, i, PermissionScheduled, scheduled, wasBackground)
	} else if background != wasBackground {
		err = l.applyProcessPermission(ctx, i, PermissionBackground, background, wasBackground)
	}
	if err != nil {
		util.GetLogger().Warn(ctx, "failed to apply synced plugin process permission: "+diagnostic.ErrorKind(err))
	}
}

// applyProcessPermission resets the process or schedule after a saved permission changes.
func (l *pluginLifecycle) applyProcessPermission(ctx context.Context, i *Instance, key ProcessPermission, allow bool, wasBackground bool) error {
	p := i.process
	l.resumeProcessWakeups(p)
	p.mu.Lock()
	if key == PermissionScheduled && allow && i.Metadata.Lifecycle != nil && i.Metadata.Lifecycle.Mode == LifecycleScheduled && i.Metadata.Lifecycle.IntervalSeconds > 0 {
		p.nextRun = time.Now().Add(time.Duration(i.Metadata.Lifecycle.IntervalSeconds) * time.Second)
	} else {
		p.nextRun = time.Time{}
	}
	p.mu.Unlock()
	if key == PermissionScheduled {
		select {
		case l.hostWatchdogWake <- struct{}{}:
		default:
		}
	}
	if network.IsOffline() {
		return nil
	}
	if !allow || key == PermissionOnDemand || (i.RuntimeLoaded && wasBackground != i.backgroundAllowed()) {
		l.deactivatePluginLocked(ctx, i)
	}
	if i.backgroundAllowed() && !pluginInstanceDisabled(i) {
		return l.activatePluginOnline(ctx, i)
	}
	if !pluginInstanceDisabled(i) && !i.RuntimeLoaded {
		i.armProcessHotkeys(ctx)
	}
	return nil
}

// processAlert delivers Core-owned controls outside the lifecycle transition.
func (i *Instance) processAlert(ctx context.Context, message string) {
	m := GetPluginManager()
	ui := m.GetUI()
	if ui == nil {
		return
	}
	id := i.Metadata.Id
	util.Go(ctx, "show plugin resource alert", func() {
		if m.GetPluginInstanceById(id) != i {
			return
		}
		tr := func(key string) string { return i18n.GetI18nManager().TranslateWox(ctx, key) }
		title := i.GetName(ctx) + " · " + tr(message)
		toolbar := common.SystemToolbarMsg{Priority: common.SystemToolbarPriorityWarning, DisplaySeconds: 30, Icon: icons.Get(icons.StatusWarning), Id: "wox-process-" + id, Title: title}
		primary := "stop"
		if message == "ui_plugin_process_crash_loop" {
			primary = "restart"
		}
		for _, option := range []struct{ key, icon string }{{"stop", icons.ControlStop}, {"restart", icons.ControlRefresh}, {"on_demand", icons.ActionExecute}} {
			action := common.SystemToolbarAction{ShowInToolbar: option.key == primary, Id: option.key, Name: tr("ui_plugin_process_" + option.key), Icon: icons.Get(option.icon), Execute: func(c context.Context) {
				if m.GetPluginInstanceById(id) != i {
					return
				}
				var err error
				if option.key == "on_demand" {
					err = m.SetProcessPermission(c, id, PermissionOnDemand, true)
				} else {
					err = m.ControlProcess(c, id, option.key == "restart")
				}
				if err != nil {
					util.GetLogger().Warn(c, err.Error())
					return
				}
				ui.ClearSystemToolbarMsg(c, toolbar.Id)
			}}
			toolbar.Actions = append(toolbar.Actions, action)
			if option.key == primary {
				ui.ShowToast(ctx, common.ToastMsg{Text: title, Action: &common.ToastAction{Name: action.Name, Action: action.Execute}})
			}
		}
		ui.ShowSystemToolbarMsg(ctx, toolbar)
	})
}
