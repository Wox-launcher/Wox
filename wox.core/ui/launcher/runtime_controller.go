package launcher

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	woxplugin "wox/plugin"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
	"wox/util"
)

type runtimeProcessFilter string

const (
	runtimeProcessFilterRunning runtimeProcessFilter = "running"
	runtimeProcessFilterAll     runtimeProcessFilter = "all"
)

func (f runtimeProcessFilter) includes(s woxplugin.ProcessSnapshot) bool {
	return f == runtimeProcessFilterAll || s.IsRunning() || s.State == woxplugin.ProcessStarting || s.State == woxplugin.ProcessSuspended
}

type runtimeProcessSort string

const (
	runtimeProcessSortMemory runtimeProcessSort = "memory"
	runtimeProcessSortCPU    runtimeProcessSort = "cpu"
	runtimeProcessSortName   runtimeProcessSort = "name"
)

// runtimeSettingsSnapshot is the immutable Runtime tab state consumed by the view layer.
type runtimeSettingsSnapshot struct {
	Statuses            []runtimeStatus
	Loading             bool
	Loaded              bool
	Error               string
	Restarting          string
	Refreshing          string
	Revision            uint64
	Processes           contract.RuntimeProcessSummary
	ProcessFilter       runtimeProcessFilter
	ProcessSort         runtimeProcessSort
	ProcessSortReversed bool
	ProcessAction       string
	ProcessError        string
	SettingError        processSettingError
}

type processSettingError struct {
	key     string
	message string
}

// runtimeSettingsController owns the Runtime tab (statuses, loading, restarting,
// executable paths) and its view props. Reload is revision-guarded so responses from
// superseded refreshes are discarded. Executable paths are edited with the shared
// built-in setting editor, reached through the callbacks wired by bindRuntimeSettings.
type runtimeSettingsController struct {
	deps CommonDeps

	services        contract.RuntimeSettingsServices
	processServices contract.PluginProcessSettingsServices
	sessionID       string
	lifecycleCtx    context.Context
	language        *languageCatalog
	settings        *settingsWindowController

	generalSettings         func() *generalSettingsController
	invalidatePluginCache   func()
	openPluginSettings      func(pluginID string)
	imageForTint            func(woxImage, *woxui.Color, int) *woxui.Image
	imageForSurface         func(woxImage, int, woxui.Color) *woxui.Image
	updateSettingsText      func(bool)
	setSettingChoiceTooltip func(inside bool, text string, anchor woxui.Rect)
	localizedSettingItem    func(item settingItem) settingItem
	startGeneralSettingSave func(job string, item settingItem, choice settingChoice)

	selectSettingRow           func(index int)
	startBuiltInSettingEdit    func(item settingItem, caret int)
	setBuiltInSettingEditValue func(item settingItem, value string)
	submitBuiltInSettingEdit   func()
	cancelBuiltInSettingEdit   func()
	onBuiltInSettingsEditorKey func(event woxui.KeyEvent) bool

	statuses   []runtimeStatus
	loading    bool
	loaded     bool
	errMsg     string
	restarting string
	refreshing string
	revision   uint64

	processes           contract.RuntimeProcessSummary
	processFilter       runtimeProcessFilter
	processSort         runtimeProcessSort
	processSortReversed bool
	processAction       string
	processErr          string
	settingErr          processSettingError
	pollingProcesses    bool
	processRevision     uint64
}

func newRuntimeSettingsController(deps CommonDeps) *runtimeSettingsController {
	return &runtimeSettingsController{
		deps:          deps,
		processFilter: runtimeProcessFilterRunning,
		processSort:   runtimeProcessSortMemory,
	}
}

// bindRuntimeSettings wires the Runtime page to Core, the Settings window and the
// shared built-in setting editor.
func (a *App) bindRuntimeSettings() {
	c := a.runtimeSettings
	if c == nil {
		return
	}
	c.services = a.services
	if processServices, ok := a.services.(contract.PluginProcessSettingsServices); ok {
		c.processServices = processServices
	}
	c.sessionID = a.sessionID
	c.lifecycleCtx = a.lifecycleCtx
	c.language = &a.language
	c.settings = &a.settingsWindow
	c.openPluginSettings = a.openInstalledPluginSettings
	c.invalidatePluginCache = func() {
		if a.pluginSettings != nil {
			a.pluginSettings.invalidateCachedPlugins(false)
		}
	}

	c.generalSettings = func() *generalSettingsController { return a.generalSettings }
	c.imageForTint = a.imageForTint
	c.imageForSurface = a.imageForSurface
	c.updateSettingsText = a.updateSettingsTextInput
	c.setSettingChoiceTooltip = a.settingsWindow.setSettingChoiceTooltip
	c.localizedSettingItem = func(item settingItem) settingItem { return a.generalSettings.localizedSettingItem(item) }
	c.startGeneralSettingSave = func(job string, item settingItem, choice settingChoice) {
		a.generalSettings.startGeneralSettingSave(job, item, choice)
	}
	c.selectSettingRow = func(index int) { a.generalSettings.selectSettingRow(index) }
	c.startBuiltInSettingEdit = func(item settingItem, caret int) { a.generalSettings.startBuiltInSettingEdit(item, caret) }
	c.setBuiltInSettingEditValue = func(item settingItem, value string) { a.generalSettings.setBuiltInSettingEditValue(item, value) }
	c.submitBuiltInSettingEdit = func() { a.generalSettings.submitBuiltInSettingEdit() }
	c.cancelBuiltInSettingEdit = func() { a.generalSettings.cancelBuiltInSettingEdit() }
	c.onBuiltInSettingsEditorKey = func(event woxui.KeyEvent) bool { return a.generalSettings.onBuiltInSettingsEditorKey(event) }
}

// Reload fetches runtime statuses; ignores responses superseded by a newer refresh.
func (c *runtimeSettingsController) Reload(ctx context.Context, service contract.RuntimeSettingsServices, sessionID string) {
	var revision uint64
	if !c.deps.OnUI("start loading runtime statuses", func() {
		c.revision++
		revision = c.revision
		c.loading = true
		c.errMsg = ""
		c.deps.Invalidate()
	}) {
		return
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	loaded, err := service.RuntimeStatuses(timeoutCtx, sessionID)
	statuses := make([]runtimeStatus, len(loaded))
	for index, status := range loaded {
		statuses[index] = runtimeStatusFromContract(status)
	}

	c.deps.OnUI("apply runtime statuses", func() {
		if revision != c.revision {
			return
		}
		c.loading = false
		if err != nil {
			c.errMsg = err.Error()
		} else {
			c.statuses = statuses
			c.loaded = true
		}
		c.deps.Invalidate()
	})
}

// Restart restarts a runtime host, then invokes reloadAfter to refresh statuses.
// reloadAfter runs after restarting is cleared so the view reflects the in-flight
// restart correctly.
func (c *runtimeSettingsController) Restart(ctx context.Context, service contract.RuntimeSettingsServices, sessionID string, runtime string, reloadAfter func()) {
	runtime = strings.ToUpper(strings.TrimSpace(runtime))
	shouldRestart := false
	if !c.deps.OnUI("start restarting plugin runtime", func() {
		if runtime == "" || c.restarting != "" || c.refreshing != "" {
			return
		}
		for _, status := range c.statuses {
			if strings.EqualFold(status.Runtime, runtime) && status.CanRestart {
				shouldRestart = true
				break
			}
		}
		if !shouldRestart {
			return
		}
		c.restarting = runtime
		c.errMsg = ""
		c.deps.Invalidate()
	}) || !shouldRestart {
		return
	}

	util.Go(ctx, "restart plugin runtime", func() {
		timeoutCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := service.RestartRuntime(timeoutCtx, sessionID, runtime)
		cancel()
		c.deps.OnUI("finish restarting plugin runtime", func() {
			c.restarting = ""
			if err != nil {
				c.errMsg = fmt.Sprintf("Could not restart %s: %v", runtimeDisplayName(runtime), err)
			}
			c.deps.Invalidate()
		})
		if reloadAfter != nil {
			reloadAfter()
		}
	})
}

// Refresh re-detects a runtime interpreter, then invokes reloadAfter to refresh statuses.
func (c *runtimeSettingsController) Refresh(ctx context.Context, service contract.RuntimeSettingsServices, sessionID string, runtime string, reloadAfter func()) {
	runtime = strings.ToUpper(strings.TrimSpace(runtime))
	shouldRefresh := false
	if !c.deps.OnUI("start refreshing plugin runtime", func() {
		if runtime == "" || c.restarting != "" || c.refreshing != "" {
			return
		}
		for _, status := range c.statuses {
			if strings.EqualFold(status.Runtime, runtime) {
				shouldRefresh = true
				break
			}
		}
		if !shouldRefresh {
			return
		}
		c.refreshing = runtime
		c.errMsg = ""
		c.deps.Invalidate()
	}) || !shouldRefresh {
		return
	}

	util.Go(ctx, "refresh plugin runtime", func() {
		timeoutCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := service.RefreshRuntime(timeoutCtx, sessionID, runtime)
		loaded, statusErr := service.RuntimeStatuses(timeoutCtx, sessionID)
		cancel()
		statuses := make([]runtimeStatus, len(loaded))
		for index, status := range loaded {
			statuses[index] = runtimeStatusFromContract(status)
		}

		// Apply the refresh result and the new inventory together so a still-
		// unsupported interpreter cannot paint a red banner for one frame and
		// then have Reload immediately clear it.
		c.deps.OnUI("finish refreshing plugin runtime", func() {
			c.refreshing = ""
			c.loading = false
			if statusErr != nil {
				c.errMsg = statusErr.Error()
			} else {
				c.statuses = statuses
				c.loaded = true
				c.errMsg = ""
			}
			if err != nil {
				c.errMsg = fmt.Sprintf("Could not refresh %s: %v", runtimeDisplayName(runtime), err)
			}
			c.deps.Invalidate()
		})
		if reloadAfter != nil {
			reloadAfter()
		}
	})
}

// runtimeStatusFromContract isolates controller state from core-owned runtime slices.
func runtimeStatusFromContract(status contract.RuntimeStatus) runtimeStatus {
	return runtimeStatus{
		Runtime:           status.Runtime,
		IsStarted:         status.IsStarted,
		HostVersion:       status.HostVersion,
		StatusCode:        woxplugin.RuntimeHostStatusCode(status.StatusCode),
		StatusMessage:     status.StatusMessage,
		ExecutablePath:    status.ExecutablePath,
		LastStartError:    status.LastStartError,
		CanRestart:        status.CanRestart,
		InstallURL:        status.InstallURL,
		LoadedPluginCount: status.LoadedPluginCount,
		LoadedPluginNames: append([]string(nil), status.LoadedPluginNames...),
	}
}

// SetError records an error from outside the reload/restart paths (e.g. install URL open failure).
func (c *runtimeSettingsController) SetError(msg string) {
	c.deps.OnUI("set runtime settings error", func() {
		c.errMsg = msg
		c.deps.Invalidate()
	})
}

// SetProcessSettingError shows a validation failure directly below the affected field.
func (c *runtimeSettingsController) SetProcessSettingError(key, msg string) {
	c.deps.OnUI("set plugin process setting error", func() {
		if msg != "" || c.settingErr.key == key {
			c.settingErr = processSettingError{key: key, message: msg}
		}
		c.deps.Invalidate()
	})
}

// SetProcessError shows a validation or save failure above the Plugin Processes table.
func (c *runtimeSettingsController) SetProcessError(msg string) {
	c.deps.OnUI("set plugin processes error", func() {
		c.processErr = msg
		c.deps.Invalidate()
	})
}

// Snapshot returns a copy of the Runtime state for the view layer.
func (c *runtimeSettingsController) Snapshot() runtimeSettingsSnapshot {
	filter := c.processFilter
	if filter == "" {
		filter = runtimeProcessFilterRunning
	}
	sortBy := c.processSort
	if sortBy == "" {
		sortBy = runtimeProcessSortMemory
	}
	return runtimeSettingsSnapshot{
		Statuses:            cloneRuntimeStatuses(c.statuses),
		Loading:             c.loading,
		Loaded:              c.loaded,
		Error:               c.errMsg,
		Restarting:          c.restarting,
		Refreshing:          c.refreshing,
		Revision:            c.revision,
		Processes:           cloneRuntimeProcessSummary(c.processes),
		ProcessFilter:       filter,
		ProcessSort:         sortBy,
		ProcessSortReversed: c.processSortReversed,
		ProcessAction:       c.processAction,
		ProcessError:        c.processErr,
		SettingError:        c.settingErr,
	}
}

// ReloadProcesses refreshes per-plugin process snapshots; ignores superseded responses.
func (c *runtimeSettingsController) ReloadProcesses(ctx context.Context, service contract.PluginProcessSettingsServices, sessionID string) {
	if service == nil {
		return
	}
	var revision uint64
	if !c.deps.OnUI("start loading runtime plugin processes", func() {
		c.processRevision++
		revision = c.processRevision
	}) {
		return
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	loaded, err := service.RuntimePluginProcesses(timeoutCtx, sessionID)
	c.deps.OnUI("apply runtime plugin processes", func() {
		if revision != c.processRevision {
			return
		}
		if err != nil {
			c.processErr = err.Error()
		} else {
			c.processes = cloneRuntimeProcessSummary(loaded)
		}
		c.deps.Invalidate()
	})
}

func (c *runtimeSettingsController) reloadPluginProcesses() {
	if c.processServices == nil {
		return
	}
	ctx := c.lifecycleCtx
	if ctx == nil {
		ctx = context.Background()
	}
	c.ReloadProcesses(ctx, c.processServices, c.sessionID)
}

func (c *runtimeSettingsController) pollPluginProcesses() {
	if c.processServices == nil || c.pollingProcesses || c.lifecycleCtx == nil || c.settings == nil {
		return
	}
	c.pollingProcesses = true
	util.Go(c.lifecycleCtx, "poll runtime plugin processes", func() {
		const sampleInterval = 5 * time.Second
		nextSample := time.Now().Add(sampleInterval)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var sampleDone <-chan struct{}
		for {
			select {
			case <-c.lifecycleCtx.Done():
				return
			case <-sampleDone:
				sampleDone = nil
			case now := <-ticker.C:
				visible := false
				if !c.deps.OnUI("update plugin process countdowns", func() {
					visible = c.settings.open && c.settings.tab == "processes"
					if !visible {
						c.pollingProcesses = false
						return
					}
					if slices.ContainsFunc(c.processes.Items, func(item contract.PluginProcessItem) bool {
						return len(item.Wakeups) > 0 && c.processFilter.includes(item.Snapshot)
					}) {
						c.deps.Invalidate()
					}
				}) || !visible {
					return
				}
				// Resource samples may block. The countdown only needs cached deadlines and the local clock.
				if sampleDone == nil && !now.Before(nextSample) {
					nextSample = now.Add(sampleInterval)
					done := make(chan struct{})
					sampleDone = done
					util.Go(c.lifecycleCtx, "sample plugin processes", func() {
						defer close(done)
						c.reloadPluginProcesses()
					})
				}
			}
		}
	})
}

func (c *runtimeSettingsController) SetProcessFilter(filter runtimeProcessFilter) {
	c.deps.OnUI("set runtime process filter", func() {
		if c.processFilter == filter {
			return
		}
		c.processFilter = filter
		c.deps.Invalidate()
	})
}

// Selecting a new column restores its natural order. Repeated clicks reverse it.
func (c *runtimeSettingsController) SetProcessSort(sortBy runtimeProcessSort) {
	c.deps.OnUI("set runtime process sort", func() {
		c.processSortReversed = c.processSort == sortBy && !c.processSortReversed
		c.processSort = sortBy
		c.deps.Invalidate()
	})
}

func (c *runtimeSettingsController) ControlProcess(pluginID string, restart bool) {
	action := "stop:" + pluginID
	if restart {
		action = "restart:" + pluginID
	}
	c.runProcessAction(action, func(ctx context.Context, service contract.PluginProcessSettingsServices) error {
		return service.ControlPluginProcess(ctx, c.sessionID, pluginID, restart)
	}, nil)
}

func (c *runtimeSettingsController) SwitchProcessOnDemand(pluginID string) {
	c.runProcessAction("on_demand:"+pluginID, func(ctx context.Context, service contract.PluginProcessSettingsServices) error {
		return service.SetPluginProcessOnDemand(ctx, c.sessionID, pluginID)
	}, c.invalidatePluginCache)
}

func (c *runtimeSettingsController) runProcessAction(actionKey string, run func(context.Context, contract.PluginProcessSettingsServices) error, afterSuccess func()) {
	service := c.processServices
	if service == nil || actionKey == "" {
		return
	}
	accepted := false
	if !c.deps.OnUI("start plugin process control", func() {
		if c.processAction != "" {
			return
		}
		c.processAction = actionKey
		c.processErr = ""
		accepted = true
		c.deps.Invalidate()
	}) || !accepted {
		return
	}
	baseCtx := c.lifecycleCtx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	util.Go(baseCtx, "control plugin process", func() {
		timeoutCtx, cancel := context.WithTimeout(baseCtx, 20*time.Second)
		err := run(timeoutCtx, service)
		cancel()
		c.deps.OnUI("finish plugin process control", func() {
			c.processAction = ""
			if err != nil {
				c.processErr = err.Error()
			} else if afterSuccess != nil {
				afterSuccess()
			}
			c.deps.Invalidate()
		})
		c.reloadPluginProcesses()
		if c.services != nil {
			c.Reload(baseCtx, c.services, c.sessionID)
		}
	})
}

func cloneRuntimeProcessSummary(summary contract.RuntimeProcessSummary) contract.RuntimeProcessSummary {
	cloned := summary
	if len(summary.Items) > 0 {
		cloned.Items = make([]contract.PluginProcessItem, len(summary.Items))
		for i, item := range summary.Items {
			item.Snapshot.Children = slices.Clone(item.Snapshot.Children)
			item.Snapshot.Reasons = slices.Clone(item.Snapshot.Reasons)
			item.Wakeups = slices.Clone(item.Wakeups)
			cloned.Items[i] = item
		}
	}
	return cloned
}
