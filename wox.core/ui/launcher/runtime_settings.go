package launcher

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"wox/common/icons"
	"wox/network"
	woxplugin "wox/plugin"
	woxsetting "wox/setting"
	"wox/ui/contract"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

type runtimeStatus struct {
	Runtime           string
	IsStarted         bool
	HostVersion       string
	StatusCode        woxplugin.RuntimeHostStatusCode
	StatusMessage     string
	ExecutablePath    string
	LastStartError    string
	CanRestart        bool
	InstallURL        string `json:"InstallUrl"`
	LoadedPluginCount int
	LoadedPluginNames []string
}

// buildRuntimeSettingsPage prepares runtime status and setting rows for the pure page view.
func (c *runtimeSettingsController) buildRuntimeSettingsPage(snapshot settingsSnapshot, items []settingItem, width, height, imageScale float32) woxwidget.Widget {
	labels := c.runtimeSettingsLabels()
	iconPixels := physicalImageSize(int(snapshot.palette.Scaled(24)), imageScale)
	actionPixels := physicalImageSize(int(snapshot.palette.Scaled(16)), imageScale)
	statuses := make([]launcherview.RuntimeStatus, 0, len(snapshot.runtime.Statuses))
	for _, status := range snapshot.runtime.Statuses {
		version := strings.TrimSpace(status.HostVersion)
		if version != "" && !strings.HasPrefix(strings.ToLower(version), "v") {
			version = "v" + version
		}
		displayName := c.localizedRuntimeDisplayName(status.Runtime)
		offlineSuspended := network.IsOffline() && woxplugin.IsRuntimeSuspendedOffline(woxplugin.ConvertToRuntime(status.Runtime))
		statusLabel, color := c.runtimeStatusPresentation(status.StatusCode, snapshot.palette)
		countKey := "i18n:ui_runtime_status_plugin_count"
		if status.LoadedPluginCount == 1 {
			countKey = "i18n:ui_runtime_status_plugin_count_one"
		}
		converted := launcherview.RuntimeStatus{
			Runtime: status.Runtime, DisplayName: displayName, Mark: runtimeFallbackMark(status.Runtime),
			Icon:    c.imageForSurface(runtimeIconSource(status.Runtime), iconPixels, snapshot.palette.Background),
			Version: version, StatusColor: color, StatusLabel: statusLabel,
			Detail: runtimeStatusDetail(status), Actionable: runtimeStatusActionable(status),
			PluginLabel: strings.ReplaceAll(c.language.translate(countKey), "{count}", strconv.Itoa(status.LoadedPluginCount)),
		}
		if offlineSuspended {
			// Offline suspension takes precedence over the last observed host state.
			converted.StatusLabel = c.language.translate("i18n:ui_plugin_offline_paused")
			converted.StatusColor = snapshot.palette.TextSecondary
			converted.Detail = status.ExecutablePath
			converted.Actionable = false
			statuses = append(statuses, converted)
			continue
		}
		if status.InstallURL != "" && (status.StatusCode == woxplugin.RuntimeHostStatusExecutableMissing || status.StatusCode == woxplugin.RuntimeHostStatusUnsupportedVersion) {
			labelKey := "ui_runtime_install_runtime"
			if status.StatusCode == woxplugin.RuntimeHostStatusUnsupportedVersion {
				labelKey = "ui_runtime_upgrade_runtime"
			}
			converted.InstallLabel = strings.ReplaceAll(c.language.translate("i18n:"+labelKey), "{runtime}", displayName)
			converted.InstallIcon = c.imageForTint(settingControlIconSource("external"), &snapshot.palette.Text, actionPixels)
			converted.OnInstall = func() { c.openRuntimeInstallURL(status) }
		}
		if runtimeStatusRefreshable(status) {
			converted.RefreshLabel = c.language.translate("i18n:ui_runtime_status_refresh")
			if strings.EqualFold(snapshot.runtime.Refreshing, status.Runtime) {
				converted.RefreshLabel = c.language.translate("i18n:ui_runtime_refreshing_host")
			}
			converted.RefreshIcon = c.imageForTint(settingControlIconSource("refresh"), &snapshot.palette.Text, actionPixels)
			converted.OnRefresh = func() { c.refreshRuntimeHost(status.Runtime) }
		}
		if status.CanRestart {
			converted.RestartLabel = labels.Restart
			if strings.EqualFold(snapshot.runtime.Restarting, status.Runtime) {
				converted.RestartLabel = labels.Restarting
			}
			converted.RestartIcon = c.imageForTint(settingControlIconSource("refresh"), &snapshot.palette.Text, actionPixels)
			converted.OnRestart = func() { c.restartRuntimeHost(status.Runtime) }
		}
		statuses = append(statuses, converted)
	}
	rows := make([]launcherview.RuntimeSettingRow, 0, len(items))
	for index, item := range items {
		item := c.localizedSettingItem(item)
		state := woxui.TextEditingState{Text: item.value}
		focused := snapshot.general.EditKey == item.key
		if focused {
			state = snapshot.general.Editing
		}
		rows = append(rows, launcherview.RuntimeSettingRow{
			ID: "runtime-setting-" + item.key, Title: item.title, Description: item.description, Placeholder: c.runtimeExecutablePlaceholder(item.key),
			State: state, Focused: focused, Disabled: snapshot.saving || snapshot.runtime.Restarting != "" || snapshot.runtime.Refreshing != "" || item.disabled, Highlighted: snapshot.highlight == "built-in:"+item.key, Window: c.settings.settingsNativeWindow(),
			OnHover:   func() { c.selectSettingRow(index) },
			OnFocus:   func() { c.selectSettingRow(index); c.startBuiltInSettingEdit(item, -1) },
			OnChanged: func(value string) { c.setBuiltInSettingEditValue(item, value) }, OnKey: c.onBuiltInSettingsEditorKey,
			OnBrowse: func() { c.selectSettingRow(index); c.browseRuntimeExecutable(item) },
			OnSave: func() {
				if c.generalSettings().EditKey() != item.key || c.settings.saving {
					return
				}
				// Leaving an unchanged path must not restart its runtime host.
				if c.generalSettings().Editor().State().Text == item.value {
					c.cancelBuiltInSettingEdit()
					return
				}
				c.submitBuiltInSettingEdit()
			},
			OnClear: func() { c.selectSettingRow(index); c.saveRuntimeExecutablePath(item, "") },
		})
	}
	return launcherview.RuntimeSettingsView(launcherview.RuntimeSettingsProps{
		BrowseIcon: c.imageForTint(fromCoreImage(icons.Get(icons.ControlFolderOpen)), &snapshot.palette.Text, actionPixels),
		Width:      width, Height: height, Theme: snapshot.palette, Labels: labels, Loading: snapshot.runtime.Loading,
		Restarting: snapshot.runtime.Restarting != "", Refreshing: snapshot.runtime.Refreshing != "", Error: snapshot.runtime.Error,
		Editing: snapshot.general.EditKey != "", Saving: snapshot.saving,
		Selected: snapshot.row, Statuses: statuses, Settings: rows,
	})
}

// buildPluginProcessesPage builds the standalone Plugin Processes task-manager page under Plugins.
func (c *runtimeSettingsController) buildPluginProcessesPage(snapshot settingsSnapshot, items []settingItem, width, height, imageScale float32) woxwidget.Widget {
	processes := c.runtimeProcessRows(snapshot, imageScale)
	filters := []launcherview.PluginProcessFilterOption{
		{ID: string(runtimeProcessFilterRunning), Label: c.language.translate("i18n:ui_runtime_processes_filter_running"), Selected: snapshot.runtime.ProcessFilter == runtimeProcessFilterRunning, OnSelect: func() { c.SetProcessFilter(runtimeProcessFilterRunning) }},
		{ID: string(runtimeProcessFilterAll), Label: c.language.translate("i18n:ui_runtime_processes_filter_all"), Selected: snapshot.runtime.ProcessFilter == runtimeProcessFilterAll, OnSelect: func() { c.SetProcessFilter(runtimeProcessFilterAll) }},
	}
	sortColumn := func(column runtimeProcessSort) launcherview.PluginProcessSortOption {
		descending := column != runtimeProcessSortName
		if snapshot.runtime.ProcessSortReversed {
			descending = !descending
		}
		return launcherview.PluginProcessSortOption{
			ID: string(column), Selected: snapshot.runtime.ProcessSort == column,
			Descending: descending,
			OnSelect:   func() { c.SetProcessSort(column) },
		}
	}
	processEmpty := c.language.translate("i18n:ui_runtime_processes_empty_running")
	if snapshot.runtime.ProcessFilter == runtimeProcessFilterAll {
		processEmpty = c.language.translate("i18n:ui_runtime_processes_empty_all")
	}
	summary := snapshot.runtime.Processes
	processSummary := fmt.Sprintf(c.language.translate("i18n:ui_runtime_processes_overview"), summary.RunningCount, summary.StandbyCount, float64(summary.TotalBytes)/(1<<20))
	settings := make([]launcherview.PluginProcessSetting, 0, len(items))
	for index, item := range items {
		item := c.localizedSettingItem(item)
		row := launcherview.PluginProcessSetting{
			ID: "runtime-setting-" + item.key, Title: item.title, Description: item.description,
			Disabled: snapshot.saving || item.disabled, Highlighted: snapshot.highlight == "built-in:"+item.key,
			OnHover: func() { c.selectSettingRow(index) },
		}
		if snapshot.runtime.SettingError.key == item.key {
			row.Error = snapshot.runtime.SettingError.message
		}
		if item.key == "EnablePluginStandby" {
			row.Checked = item.value == "true"
			row.OnToggle = func(enabled bool) {
				if c.settings.saving {
					return
				}
				c.selectSettingRow(index)
				c.startGeneralSettingSave("save plugin standby setting", item, settingChoice{value: strconv.FormatBool(enabled)})
			}
			settings = append(settings, row)
			continue
		}
		state := woxui.TextEditingState{Text: item.value}
		focused := snapshot.general.EditKey == item.key
		if focused {
			state = snapshot.general.Editing
		}
		row.Unit = c.language.translate("i18n:ui_runtime_processes_idle_exit_unit")
		row.Placeholder = strconv.Itoa(woxsetting.DefaultPluginIdleExitSeconds)
		row.Stepper = c.generalSettings().settingNumberStepper(item, state.Text, woxsetting.MinPluginIdleExitSeconds, math.MaxInt)
		row.State = state
		row.Focused = focused
		row.Window = c.settings.settingsNativeWindow()
		row.OnFocus = func() { c.selectSettingRow(index); c.startBuiltInSettingEdit(item, -1) }
		row.OnChanged = func(value string) {
			if c.settingErr.key == item.key {
				c.settingErr = processSettingError{}
			}
			c.setBuiltInSettingEditValue(item, value)
		}
		row.OnKey = c.onBuiltInSettingsEditorKey
		row.OnSave = func() { c.generalSettings().blurBuiltInSettingEdit(item) }
		settings = append(settings, row)
	}
	return launcherview.PluginProcessesView(launcherview.PluginProcessesProps{
		Settings: settings,
		Width:    width, Height: height, Theme: snapshot.palette, Labels: c.pluginProcessesLabels(),
		Summary: processSummary, Error: snapshot.runtime.ProcessError, Empty: processEmpty,
		Filters: filters, Processes: processes, OnTooltip: c.setSettingChoiceTooltip,
		NameSort: sortColumn(runtimeProcessSortName), MemorySort: sortColumn(runtimeProcessSortMemory), CPUSort: sortColumn(runtimeProcessSortCPU),
	})
}

func (c *runtimeSettingsController) runtimeProcessRows(snapshot settingsSnapshot, imageScale float32) []launcherview.PluginProcessRow {
	items := make([]contract.PluginProcessItem, 0, len(snapshot.runtime.Processes.Items))
	for _, item := range snapshot.runtime.Processes.Items {
		if snapshot.runtime.ProcessFilter.includes(item.Snapshot) {
			items = append(items, item)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		// Keep rows without measurements below live processes in either resource order.
		column := snapshot.runtime.ProcessSort
		if column != runtimeProcessSortName && a.Snapshot.IsRunning() != b.Snapshot.IsRunning() {
			return a.Snapshot.IsRunning()
		}
		if snapshot.runtime.ProcessSortReversed {
			a, b = b, a
		}
		if column == runtimeProcessSortCPU && a.Snapshot.CPUPercent != b.Snapshot.CPUPercent {
			return a.Snapshot.CPUPercent > b.Snapshot.CPUPercent
		}
		if column != runtimeProcessSortName && a.Snapshot.MemoryBytes != b.Snapshot.MemoryBytes {
			return a.Snapshot.MemoryBytes > b.Snapshot.MemoryBytes
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	busy := snapshot.runtime.ProcessAction != "" || snapshot.runtime.Restarting != "" || snapshot.runtime.Refreshing != ""
	offline := network.IsOffline()
	now := time.Now()
	rows := make([]launcherview.PluginProcessRow, 0, len(items))
	for _, item := range items {
		pluginID := item.PluginID
		s := item.Snapshot
		running := s.IsRunning()
		offlineSuspended := offline && woxplugin.IsRuntimeSuspendedOffline(woxplugin.ConvertToRuntime(item.Runtime))
		// Idle countdown and pin explanations sit beside the plugin name; the status tooltip keeps secondary details.
		var tags []launcherview.PluginProcessTag
		pinParts := []string{}
		if running {
			for _, reason := range s.PinReasons {
				pinParts = append(pinParts, c.language.translate("i18n:ui_plugin_process_pin_"+string(reason)))
			}
			pinParts = append(pinParts, s.Reasons...)
		}
		if len(pinParts) > 0 {
			tags = append(tags, launcherview.PluginProcessTag{ID: "pinned", Label: c.language.translate("i18n:ui_plugin_process_pinned"), Tooltip: strings.Join(pinParts, " · "), Accent: true})
		} else if running && s.State == woxplugin.ProcessRunning {
			tags = append(tags, launcherview.PluginProcessTag{ID: "idle", Label: fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_idle"), s.IdleSeconds)})
		}
		if !offlineSuspended && !item.Disabled && s.State != woxplugin.ProcessSuspended && len(item.Wakeups) > 0 {
			tags = append(tags, c.processWakeupTag(item.Wakeups, now))
		}
		details := []string{}
		if len(s.Children) > 0 {
			details = append(details, fmt.Sprintf(c.language.translate("i18n:ui_runtime_processes_children"), len(s.Children)))
		}
		if s.Reason != "" {
			details = append(details, s.Reason)
		}
		statusCode := string(s.State)
		statusLabel := c.language.translate("i18n:ui_plugin_process_" + statusCode)
		// Name the exact sustained resource instead of a generic "high usage" label.
		if s.State == woxplugin.ProcessWarning && s.WarningKind != woxplugin.ProcessWarningNone {
			statusLabel = c.language.translate("i18n:" + s.WarningKind.MessageKey())
			cpuSeconds := int(woxplugin.ProcessHighCPUDuration.Seconds())
			memorySeconds := int(woxplugin.ProcessHighMemoryDuration.Seconds())
			var warningDetail string
			switch s.WarningKind {
			case woxplugin.ProcessWarningHighCPU:
				warningDetail = fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_warning_high_cpu_detail"), woxplugin.ProcessHighCPUThresholdPct, cpuSeconds)
			case woxplugin.ProcessWarningHighMemory:
				warningDetail = fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_warning_high_memory_detail"), woxplugin.ProcessHighMemoryThresholdMB, memorySeconds)
			case woxplugin.ProcessWarningHighCPUMemory:
				warningDetail = fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_warning_high_cpu_memory_detail"), woxplugin.ProcessHighCPUThresholdPct, woxplugin.ProcessHighMemoryThresholdMB, cpuSeconds)
			}
			details = append([]string{warningDetail}, details...)
		}
		if item.Disabled {
			statusCode = "disabled"
			statusLabel = c.language.translate("i18n:ui_disabled")
		}
		memory, cpu := "—", "—"
		if running {
			memory = fmt.Sprintf("%.1f MB", float64(s.MemoryBytes)/(1<<20))
			cpu = fmt.Sprintf("%.1f%%", s.CPUPercent)
		}
		var memoryTooltipParts []string
		if s.PeakBytes > 0 {
			memoryTooltipParts = append(memoryTooltipParts, fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_memory_peak"), formatCompactBytes(s.PeakBytes)))
		}
		if s.HostActivity.HostAllocBytes > 0 {
			memoryTooltipParts = append(memoryTooltipParts, fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_memory_host_alloc"), formatCompactBytes(s.HostActivity.HostAllocBytes)))
		}
		if s.HostActivity.SQLiteRowsWritten > 0 {
			memoryTooltipParts = append(memoryTooltipParts, fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_memory_sqlite_rows"), s.HostActivity.SQLiteRowsWritten))
		}
		memoryTooltip := strings.Join(memoryTooltipParts, " · ")
		showOnDemand := s.Policy.Background || s.Policy.Scheduled
		var icon *woxui.Image
		var sandboxedIcon *woxui.Image
		var sandboxedTooltip string
		if c.imageForSurface != nil {
			icon = c.imageForSurface(fromCoreImage(item.Icon), physicalImageSize(20, imageScale), settingsPalette().Background)
		}
		if strings.EqualFold(item.Runtime, string(woxplugin.PLUGIN_RUNTIME_WASM)) {
			sandboxedTooltip = c.language.translate("i18n:ui_plugin_sandboxed_tooltip")
			if c.imageForSurface != nil {
				sandboxedIcon = c.imageForSurface(fromCoreImage(icons.Get(icons.PluginSandboxed)), physicalImageSize(16, imageScale), settingsPalette().Background)
			}
		}
		rows = append(rows, launcherview.PluginProcessRow{
			ID:               pluginID,
			Name:             item.Name,
			Mark:             runtimeFallbackMark(item.Runtime),
			Icon:             icon,
			SandboxedIcon:    sandboxedIcon,
			SandboxedTooltip: sandboxedTooltip,
			StatusCode:       statusCode,
			StatusLabel:      statusLabel,
			StatusTooltip:    strings.Join(details, " · "),
			Tags:             tags,
			Memory:           memory,
			MemoryTooltip:    memoryTooltip,
			CPU:              cpu,
			CanStop:          !busy && !item.Disabled && running,
			CanRestart:       !busy && !item.Disabled && !offlineSuspended,
			ShowOnDemand:     showOnDemand,
			CanOnDemand:      !busy && !item.Disabled && showOnDemand,
			OnOpenSettings: func() {
				if c.openPluginSettings != nil {
					c.openPluginSettings(pluginID)
				}
			},
			OnStop:     func() { c.ControlProcess(pluginID, false) },
			OnRestart:  func() { c.ControlProcess(pluginID, true) },
			OnOnDemand: func() { c.SwitchProcessOnDemand(pluginID) },
		})
	}
	return rows
}

// The badge follows the earliest deadline. Hovering explains all pending wakes in deadline order.
func (c *runtimeSettingsController) processWakeupTag(runs []woxplugin.ProcessWakeup, now time.Time) launcherview.PluginProcessTag {
	tag := launcherview.PluginProcessTag{ID: "next-run", WakeupCount: len(runs)}
	details := make([]string, 0, len(runs))
	for index, run := range runs {
		var remaining string
		if run.At.After(now) {
			remaining = formatProcessCountdown(int(math.Ceil(run.At.Sub(now).Seconds())))
			if index == 0 {
				tag.Label = fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_next_run"), remaining)
			}
		} else {
			// The deadline can pass before the scheduler dispatches or the next sample arrives.
			remaining = c.language.translate("i18n:ui_plugin_process_due_now")
			if index == 0 {
				tag.Label = remaining
			}
		}
		name := run.Name
		switch run.Kind {
		case woxplugin.ProcessWakeupWidget:
			name = fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_wake_widget"), name)
		case woxplugin.ProcessWakeupAlarm:
			name = fmt.Sprintf(c.language.translate("i18n:ui_plugin_process_wake_alarm"), name)
		case woxplugin.ProcessWakeupRestart:
			name = c.language.translate("i18n:ui_plugin_process_wake_restart")
		}
		if len(runs) > 1 {
			name = remaining + " · " + name
		}
		details = append(details, name)
	}
	tag.Tooltip = strings.Join(details, "\n")
	return tag
}

func formatCompactBytes(bytes uint64) string {
	switch {
	case bytes >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(bytes)/(1<<30))
	case bytes >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
	default:
		return fmt.Sprintf("%.1f KB", float64(bytes)/(1<<10))
	}
}

func formatProcessCountdown(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	if seconds < 3600 {
		m, s := seconds/60, seconds%60
		if s == 0 {
			return fmt.Sprintf("%dm", m)
		}
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%dh %dm %ds", seconds/3600, (seconds%3600)/60, seconds%60)
}

func (c *runtimeSettingsController) pluginProcessesLabels() launcherview.PluginProcessesLabels {
	return launcherview.PluginProcessesLabels{
		Title:           c.language.translate("i18n:ui_runtime_processes_section"),
		SettingsSection: c.language.translate("i18n:ui_runtime_processes_behavior"),
		More:            c.language.translate("i18n:ui_runtime_processes_more"),
		OpenSettings:    c.language.translate("i18n:ui_plugin_native_settings_open"),
		Description:     c.language.translate("i18n:ui_runtime_processes_description"),
		ColPlugin:       c.language.translate("i18n:ui_runtime_processes_col_plugin"),
		ColStatus:       c.language.translate("i18n:ui_runtime_processes_col_status"),
		ColMemory:       c.language.translate("i18n:ui_runtime_processes_col_memory"),
		ColCPU:          c.language.translate("i18n:ui_runtime_processes_col_cpu"),
		ColActions:      c.language.translate("i18n:ui_runtime_processes_col_actions"),
		Stop:            c.language.translate("i18n:ui_plugin_process_stop"),
		Restart:         c.language.translate("i18n:ui_plugin_process_restart"),
		OnDemand:        c.language.translate("i18n:ui_plugin_process_on_demand"),
	}
}

// runtimeSettingsLabels resolves the page and action labels before building the view.
func (c *runtimeSettingsController) runtimeSettingsLabels() launcherview.RuntimeSettingsLabels {
	return launcherview.RuntimeSettingsLabels{
		Title:             c.language.translate("i18n:ui_runtime_settings"),
		Description:       c.language.translate("i18n:ui_runtime_settings_description"),
		StatusSection:     c.language.translate("i18n:ui_runtime_status"),
		ExecutableSection: c.language.translate("i18n:ui_runtime_executable_paths"),
		ExecutableHelp:    c.language.translate("i18n:ui_runtime_executable_help"),
		Browse:            c.language.translate("i18n:ui_runtime_browse"),
		Clear:             c.language.translate("i18n:ui_runtime_clear"),
		Empty:             c.language.translate("i18n:ui_runtime_status_empty"),
		Restart:           c.language.translate("i18n:ui_runtime_restart_host"),
		Restarting:        c.language.translate("i18n:ui_runtime_restarting_host"),
	}
}

// localizedRuntimeDisplayName falls back to the host identifier for unknown runtimes.
func (c *runtimeSettingsController) localizedRuntimeDisplayName(runtime string) string {
	key := ""
	switch strings.ToUpper(runtime) {
	case "NODEJS":
		key = "ui_runtime_name_nodejs"
	case "PYTHON":
		key = "ui_runtime_name_python"
	case "SCRIPT":
		key = "ui_runtime_name_script"
	case "WASM":
		key = "ui_runtime_name_wasm"
	case "GO":
		key = "ui_runtime_name_go"
	case "FLOWJSONRPC":
		key = "ui_runtime_name_flowjsonrpc"
	case "FLOWDOTNET":
		key = "ui_runtime_name_flowdotnet"
	}
	if key == "" {
		return runtime
	}
	return c.language.translate("i18n:" + key)
}

// runtimeStatusPresentation keeps inactive hosts neutral and reserves warning colors for recoverable problems.
func (c *runtimeSettingsController) runtimeStatusPresentation(code woxplugin.RuntimeHostStatusCode, theme woxcomponent.ControlTheme) (string, woxui.Color) {
	switch code {
	case woxplugin.RuntimeHostStatusRunning:
		return c.language.translate("i18n:ui_runtime_status_running"), theme.Success
	case woxplugin.RuntimeHostStatusExecutableMissing:
		return c.language.translate("i18n:ui_runtime_status_executable_missing"), theme.Warning
	case woxplugin.RuntimeHostStatusUnsupportedVersion:
		return c.language.translate("i18n:ui_runtime_status_unsupported_version"), theme.Warning
	case woxplugin.RuntimeHostStatusStartFailed:
		return c.language.translate("i18n:ui_runtime_status_start_failed"), theme.Error
	default:
		return c.language.translate("i18n:ui_runtime_status_stopped"), theme.TextSecondary
	}
}

func (c *runtimeSettingsController) runtimeExecutablePlaceholder(key string) string {
	if key == "CustomPythonPath" {
		return c.language.translate("i18n:ui_runtime_python_path_placeholder")
	}
	return c.language.translate("i18n:ui_runtime_nodejs_path_placeholder")
}

// browseRuntimeExecutable persists a selected executable immediately, matching Flutter's picker flow.
func (c *runtimeSettingsController) browseRuntimeExecutable(item settingItem) {
	window := c.settings.settingsNativeWindow()
	if window == nil {
		return
	}
	path, err := window.PickFile(woxui.FileDialogOptions{})
	if err != nil {
		c.SetError("Could not select " + item.title + ": " + err.Error())
		return
	}
	if path != "" {
		c.saveRuntimeExecutablePath(item, path)
	}
}

// saveRuntimeExecutablePath uses the backend validator as the final authority for picker and clear actions.
func (c *runtimeSettingsController) saveRuntimeExecutablePath(item settingItem, value string) {
	if c.settings.saving {
		return
	}
	c.generalSettings().EndEdit()
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
	label := value
	if label == "" {
		label = c.language.translate("i18n:ui_runtime_clear")
	}
	c.startGeneralSettingSave("save runtime executable path", item, settingChoice{value: value, label: label})
}

// runtimeFallbackMark remains visible during the first asynchronous SVG decode.
func runtimeFallbackMark(runtime string) string {
	switch strings.ToUpper(runtime) {
	case "NODEJS":
		return "JS"
	case "PYTHON":
		return "PY"
	case "SCRIPT":
		return "SC"
	case "FLOWJSONRPC", "FLOWDOTNET":
		return "FL"
	default:
		return "RT"
	}
}

// cloneRuntimeStatuses isolates snapshot rendering from plugin-name slice updates.
func cloneRuntimeStatuses(statuses []runtimeStatus) []runtimeStatus {
	cloned := make([]runtimeStatus, len(statuses))
	for index, status := range statuses {
		cloned[index] = status
		cloned[index].LoadedPluginNames = append([]string(nil), status.LoadedPluginNames...)
	}
	return cloned
}

// reloadRuntimeStatuses refreshes the runtime inventory via the runtime controller.
func (c *runtimeSettingsController) reloadRuntimeStatuses() {
	c.Reload(context.Background(), c.services, c.sessionID)
}

// restartRuntimeHost restarts a recoverable Node.js or Python host and then reloads the authoritative status.
func (c *runtimeSettingsController) restartRuntimeHost(runtime string) {
	c.Restart(context.Background(), c.services, c.sessionID, runtime, func() {
		c.reloadRuntimeStatuses()
		c.reloadPluginProcesses()
	})
}

// refreshRuntimeHost re-detects a Node.js or Python interpreter after the user installs it.
func (c *runtimeSettingsController) refreshRuntimeHost(runtime string) {
	c.Refresh(context.Background(), c.services, c.sessionID, runtime, c.reloadPluginProcesses)
}

// openRuntimeInstallURL delegates installation guidance to the platform browser without owning platform code in the page.
func (c *runtimeSettingsController) openRuntimeInstallURL(status runtimeStatus) {
	if strings.TrimSpace(status.InstallURL) == "" {
		return
	}
	if err := c.settings.settingsNativeWindow().OpenExternalURL(status.InstallURL); err != nil {
		c.SetError("Could not open runtime website: " + err.Error())
	}
}

// runtimeDisplayName converts protocol identifiers into compact product labels.
func runtimeDisplayName(runtime string) string {
	switch strings.ToUpper(runtime) {
	case "NODEJS":
		return "Node.js"
	case "PYTHON":
		return "Python"
	case "SCRIPT":
		return "Script"
	case "GO":
		return "Go"
	default:
		return runtime
	}
}

// runtimeStatusDetail prioritizes diagnostic details over the resolved executable path.
func runtimeStatusDetail(status runtimeStatus) string {
	if status.StatusCode == woxplugin.RuntimeHostStatusStartFailed && strings.TrimSpace(status.LastStartError) != "" {
		return status.LastStartError
	}
	if runtimeStatusActionable(status) {
		return status.StatusMessage
	}
	return status.ExecutablePath
}

func runtimeStatusActionable(status runtimeStatus) bool {
	return status.StatusCode == woxplugin.RuntimeHostStatusExecutableMissing || status.StatusCode == woxplugin.RuntimeHostStatusUnsupportedVersion || status.StatusCode == woxplugin.RuntimeHostStatusStartFailed
}

// runtimeStatusRefreshable shows Refresh next to Install so users can re-detect
// a newly installed Python or Node.js interpreter without restarting Wox.
func runtimeStatusRefreshable(status runtimeStatus) bool {
	if !strings.EqualFold(status.Runtime, "PYTHON") && !strings.EqualFold(status.Runtime, "NODEJS") {
		return false
	}
	return runtimeStatusActionable(status)
}
