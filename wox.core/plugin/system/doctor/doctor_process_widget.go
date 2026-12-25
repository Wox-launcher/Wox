package doctor

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"wox/common"
	"wox/common/icons"
	"wox/common/widget"
	"wox/i18n"
	"wox/network"
	"wox/plugin"
	"wox/setting/definition"
	"wox/util/processmemory"
)

type doctorWidgetID string

const (
	doctorWidgetPluginProcesses      doctorWidgetID = "plugin-processes"
	doctorWidgetPluginProcessSummary doctorWidgetID = "plugin-process-summary"

	doctorProcessWidgetRefreshSeconds = 10
	doctorSettingKeyProcessFilter     = "filter"
	doctorSettingKeyProcessSort       = "sort"
)

type doctorProcessFilter string

const (
	doctorProcessFilterRunning doctorProcessFilter = "running"
	doctorProcessFilterAll     doctorProcessFilter = "all"
)

func (f doctorProcessFilter) includes(s plugin.ProcessSnapshot) bool {
	// Omit transient starting states in the default widget filter: opening the homepage
	// wakes other widget plugins alongside Doctor's 10s snapshot, which would otherwise
	// freeze a momentary "Starting" row with no memory reading and disagree with runningCount.
	return f == doctorProcessFilterAll || s.IsRunning() || s.State == plugin.ProcessSuspended
}

type doctorProcessSort string

const (
	doctorProcessSortMemory doctorProcessSort = "memory"
	doctorProcessSortCPU    doctorProcessSort = "cpu"
	doctorProcessSortName   doctorProcessSort = "name"
)

type doctorProcessActionKind string

const (
	doctorProcessActionOpenProcesses doctorProcessActionKind = "open-processes"
	doctorProcessActionOpenSettings  doctorProcessActionKind = "open-plugin-setting"
	doctorProcessActionStop          doctorProcessActionKind = "stop"
	doctorProcessActionRestart       doctorProcessActionKind = "restart"
	doctorProcessActionOnDemand      doctorProcessActionKind = "on-demand"
)

type doctorPluginProcessItem struct {
	pluginID  string
	name      string
	nameEn    string
	icon      common.WoxImage
	disabled  bool
	sandboxed bool
	snapshot  plugin.ProcessSnapshot
}

type doctorProcessSummary struct {
	runningCount int
	standbyCount int
	totalBytes   uint64
	items        []doctorPluginProcessItem
}

type doctorProcessBackend interface {
	Collect(ctx context.Context) doctorProcessSummary
	IsOffline() bool
	OpenSettingWindow(ctx context.Context, windowContext common.SettingWindowContext) bool
	ControlProcess(ctx context.Context, pluginID string, restart bool) error
	SetProcessOnDemand(ctx context.Context, pluginID string) error
}

type runtimeDoctorProcessBackend struct{}

// Collect reads cached per-plugin process samples and warm standby pool footprints without waking sleeping plugins.
func (runtimeDoctorProcessBackend) Collect(ctx context.Context) doctorProcessSummary {
	instances := plugin.GetPluginManager().GetPluginInstances()
	summary := doctorProcessSummary{items: make([]doctorPluginProcessItem, 0, len(instances))}
	defaultIcon := icons.Get(icons.ActionCPUProfile)
	for _, instance := range instances {
		status := instance.ProcessStatus()
		if status == nil {
			continue
		}
		if status.Reason != "" {
			status.Reason = instance.TranslateMetadataText(ctx, common.I18nString(status.Reason))
		}
		if status.IsRunning() {
			summary.runningCount++
			summary.totalBytes += status.MemoryBytes
		}
		disabled := instance.Setting != nil && instance.Setting.Disabled != nil && instance.Setting.Disabled.Get()
		summary.items = append(summary.items, doctorPluginProcessItem{
			pluginID:  instance.Metadata.Id,
			name:      instance.GetName(ctx),
			nameEn:    instance.Metadata.GetNameEn(ctx),
			icon:      instance.Metadata.GetIconOrDefault(instance.PluginDirectory, defaultIcon),
			disabled:  disabled,
			sandboxed: instance.IsSandboxed(),
			snapshot:  *status,
		})
	}
	for _, host := range plugin.AllHosts {
		pool, ok := host.(*plugin.ProcessPool)
		if !ok {
			continue
		}
		if pid := pool.ProcessID(); pid > 0 {
			summary.standbyCount++
			if memory, err := processmemory.GetProcessMemoryBytes(pid); err == nil {
				summary.totalBytes += memory
			}
		}
	}
	return summary
}

func (runtimeDoctorProcessBackend) IsOffline() bool {
	return network.IsOffline()
}

func (runtimeDoctorProcessBackend) OpenSettingWindow(ctx context.Context, windowContext common.SettingWindowContext) bool {
	ui := plugin.GetPluginManager().GetUI()
	if ui == nil {
		return false
	}
	ui.OpenSettingWindow(ctx, windowContext)
	return true
}

func (runtimeDoctorProcessBackend) ControlProcess(ctx context.Context, pluginID string, restart bool) error {
	return plugin.GetPluginManager().ControlProcess(ctx, pluginID, restart)
}

func (runtimeDoctorProcessBackend) SetProcessOnDemand(ctx context.Context, pluginID string) error {
	return plugin.GetPluginManager().SetProcessPermission(ctx, pluginID, plugin.PermissionOnDemand, true)
}

func (p *DoctorPlugin) processes() doctorProcessBackend {
	if p.processBackend != nil {
		return p.processBackend
	}
	return runtimeDoctorProcessBackend{}
}

// doctorWidgets publishes both a detailed Plugin Processes list card and a compact summary stats card.
func doctorWidgets() []widget.Declaration {
	processIcon := icons.Get(icons.ActionCPUProfile).String()
	return []widget.Declaration{
		{
			Id:                     string(doctorWidgetPluginProcesses),
			Name:                   "i18n:plugin_doctor_widget_processes_name",
			Description:            "i18n:plugin_doctor_widget_processes_description",
			Icon:                   processIcon,
			Template:               widget.List,
			Title:                  "i18n:plugin_doctor_widget_processes_name",
			TitleIcon:              processIcon,
			RefreshIntervalSeconds: doctorProcessWidgetRefreshSeconds,
			SettingDefinitions: definition.PluginSettingDefinitions{
				{
					Type: definition.PluginSettingDefinitionTypeSelect,
					Value: &definition.PluginSettingValueSelect{
						Key:          doctorSettingKeyProcessFilter,
						Label:        "i18n:plugin_doctor_widget_processes_filter",
						DefaultValue: string(doctorProcessFilterRunning),
						Options: []definition.PluginSettingValueSelectOption{
							{Value: string(doctorProcessFilterRunning), Label: "i18n:ui_runtime_processes_filter_running"},
							{Value: string(doctorProcessFilterAll), Label: "i18n:ui_runtime_processes_filter_all"},
						},
					},
				},
				{
					Type: definition.PluginSettingDefinitionTypeSelect,
					Value: &definition.PluginSettingValueSelect{
						Key:          doctorSettingKeyProcessSort,
						Label:        "i18n:plugin_doctor_widget_processes_sort",
						DefaultValue: string(doctorProcessSortMemory),
						Options: []definition.PluginSettingValueSelectOption{
							{Value: string(doctorProcessSortMemory), Label: "i18n:ui_runtime_processes_sort_memory"},
							{Value: string(doctorProcessSortCPU), Label: "i18n:ui_runtime_processes_sort_cpu"},
							{Value: string(doctorProcessSortName), Label: "i18n:ui_runtime_processes_sort_name"},
						},
					},
				},
			},
		},
		{
			Id:                     string(doctorWidgetPluginProcessSummary),
			Name:                   "i18n:plugin_doctor_widget_process_summary_name",
			Description:            "i18n:plugin_doctor_widget_process_summary_description",
			Icon:                   processIcon,
			Template:               widget.Stats,
			RefreshIntervalSeconds: doctorProcessWidgetRefreshSeconds,
			PreviewMetrics: []widget.Metric{
				{Value: "2", Label: "i18n:ui_runtime_processes_filter_running"},
				{Value: "33.7", Unit: " MB", Label: "i18n:ui_runtime_processes_col_memory"},
			},
		},
	}
}

// GetWidgetSnapshots shares one process sample across all due Doctor process widget instances in a batch.
func (p *DoctorPlugin) GetWidgetSnapshots(ctx context.Context, option widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
	needCollect := false
	for _, request := range option.Instances {
		switch doctorWidgetID(request.WidgetId) {
		case doctorWidgetPluginProcesses, doctorWidgetPluginProcessSummary:
			needCollect = true
		}
	}
	if !needCollect {
		return widget.GetWidgetSnapshotsResult{}, nil
	}

	backend := p.processes()
	summary := backend.Collect(ctx)
	offline := backend.IsOffline()

	result := widget.GetWidgetSnapshotsResult{Snapshots: make([]widget.Snapshot, 0, len(option.Instances))}
	for _, request := range option.Instances {
		switch doctorWidgetID(request.WidgetId) {
		case doctorWidgetPluginProcesses:
			result.Snapshots = append(result.Snapshots, buildDoctorPluginProcessesSnapshot(ctx, request, summary, offline))
		case doctorWidgetPluginProcessSummary:
			result.Snapshots = append(result.Snapshots, buildDoctorProcessSummarySnapshot(ctx, request, summary))
		}
	}
	return result, nil
}

// RunWidgetAction opens Plugin Processes / plugin settings or dispatches a validated process lifecycle action.
func (p *DoctorPlugin) RunWidgetAction(ctx context.Context, option widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
	widgetID := doctorWidgetID(option.WidgetId)
	if widgetID != doctorWidgetPluginProcesses && widgetID != doctorWidgetPluginProcessSummary {
		return widget.RunWidgetActionResult{}, nil
	}

	backend := p.processes()
	if option.ActionId == string(doctorProcessActionOpenProcesses) {
		return widget.RunWidgetActionResult{
			Success: backend.OpenSettingWindow(ctx, common.SettingWindowContext{Path: "/plugins/processes"}),
		}, nil
	}

	if widgetID != doctorWidgetPluginProcesses {
		return widget.RunWidgetActionResult{}, nil
	}

	kind, pluginID, ok := strings.Cut(option.ActionId, "/")
	if !ok || pluginID == "" {
		return widget.RunWidgetActionResult{}, nil
	}

	item, exists := findDoctorProcessItem(backend.Collect(ctx).items, pluginID)
	if !exists {
		return widget.RunWidgetActionResult{}, nil
	}

	switch doctorProcessActionKind(kind) {
	case doctorProcessActionOpenSettings:
		return widget.RunWidgetActionResult{
			Success: backend.OpenSettingWindow(ctx, common.SettingWindowContext{Path: "/plugin/setting", Param: pluginID}),
		}, nil
	case doctorProcessActionStop:
		if item.disabled || !item.snapshot.IsRunning() {
			return widget.RunWidgetActionResult{}, nil
		}
		if err := backend.ControlProcess(ctx, pluginID, false); err != nil {
			return widget.RunWidgetActionResult{}, err
		}
		return widget.RunWidgetActionResult{Success: true}, nil
	case doctorProcessActionRestart:
		if item.disabled || (backend.IsOffline() && !item.sandboxed) {
			return widget.RunWidgetActionResult{}, nil
		}
		if err := backend.ControlProcess(ctx, pluginID, true); err != nil {
			return widget.RunWidgetActionResult{}, err
		}
		return widget.RunWidgetActionResult{Success: true}, nil
	case doctorProcessActionOnDemand:
		if item.disabled || (!item.snapshot.Policy.Background && !item.snapshot.Policy.Scheduled) {
			return widget.RunWidgetActionResult{}, nil
		}
		if err := backend.SetProcessOnDemand(ctx, pluginID); err != nil {
			return widget.RunWidgetActionResult{}, err
		}
		return widget.RunWidgetActionResult{Success: true}, nil
	default:
		return widget.RunWidgetActionResult{}, nil
	}
}

func findDoctorProcessItem(items []doctorPluginProcessItem, pluginID string) (doctorPluginProcessItem, bool) {
	for _, item := range items {
		if item.pluginID == pluginID {
			return item, true
		}
	}
	return doctorPluginProcessItem{}, false
}

func buildDoctorPluginProcessesSnapshot(ctx context.Context, request widget.Request, summary doctorProcessSummary, offline bool) widget.Snapshot {
	filter := parseDoctorProcessFilter(request.Settings[doctorSettingKeyProcessFilter])
	sortBy := parseDoctorProcessSort(request.Settings[doctorSettingKeyProcessSort])

	filtered := make([]doctorPluginProcessItem, 0, len(summary.items))
	for _, item := range summary.items {
		if item.pluginID == "" || !filter.includes(item.snapshot) {
			continue
		}
		filtered = append(filtered, item)
	}
	sortDoctorProcessItems(filtered, sortBy)

	openProcessesAction := openDoctorProcessesWidgetAction()
	snapshot := widget.Snapshot{
		InstanceId:     request.InstanceId,
		TitleAccessory: buildDoctorProcessTitleAccessory(ctx, summary, request.Width),
		Items:          []widget.Item{},
		CardActionIds:  []string{openProcessesAction.Id},
		Actions:        []widget.Action{openProcessesAction},
	}

	seen := make(map[string]bool, min(len(filtered), widget.MaxPageItems))
	visible := make([]doctorPluginProcessItem, 0, min(len(filtered), widget.MaxPageItems))
	for _, entry := range filtered {
		if seen[entry.pluginID] {
			continue
		}
		seen[entry.pluginID] = true
		if strings.TrimSpace(entry.name) == "" {
			entry.name = entry.pluginID
		}
		visible = append(visible, entry)
		if len(visible) == widget.MaxPageItems {
			break
		}
	}

	itemWidth := doctorProcessItemColumnWidth(request.Width, len(visible))
	showSubtitle := itemWidth == 0 || itemWidth > 4
	showCPU := itemWidth == 0 || itemWidth >= 7

	for _, entry := range visible {
		statusLabel, statusColor := doctorProcessStatusPresentation(ctx, entry)
		item := widget.Item{
			Id:    entry.pluginID,
			Title: entry.name,
			Icon:  entry.icon.String(),
		}
		if showSubtitle {
			item.Subtitle = statusLabel
			item.SubtitleColor = statusColor
		}
		if entry.sandboxed {
			item.IconTooltip = "i18n:ui_plugin_sandboxed_tooltip"
		}
		if entry.snapshot.IsRunning() {
			item.Accessories = doctorProcessResourceAccessories(ctx, entry, statusLabel, !showSubtitle, showCPU)
		}

		itemActions := buildDoctorProcessItemActions(ctx, entry, offline)
		for _, act := range itemActions {
			item.ActionIds = append(item.ActionIds, act.Id)
			snapshot.Actions = append(snapshot.Actions, act)
		}
		snapshot.Items = append(snapshot.Items, item)
	}

	if len(snapshot.Items) == 0 {
		emptyKey := "ui_runtime_processes_empty_running"
		if filter == doctorProcessFilterAll {
			emptyKey = "ui_runtime_processes_empty_all"
		}
		snapshot.Title = translateMemory(ctx, emptyKey)
	}
	return snapshot
}

func buildDoctorProcessSummarySnapshot(ctx context.Context, request widget.Request, summary doctorProcessSummary) widget.Snapshot {
	summaryText := formatDoctorProcessSummaryText(ctx, summary)
	memValue, memUnit := formatDoctorProcessMemoryStat(summary.totalBytes)
	openProcessesAction := openDoctorProcessesWidgetAction()
	return widget.Snapshot{
		InstanceId: request.InstanceId,
		Stats: []widget.Metric{
			{
				Id:      "running",
				Label:   "i18n:ui_runtime_processes_filter_running",
				Value:   strconv.Itoa(summary.runningCount),
				Tooltip: summaryText,
			},
			{
				Id:      "memory",
				Label:   "i18n:ui_runtime_processes_col_memory",
				Value:   memValue,
				Unit:    memUnit,
				Tooltip: summaryText,
			},
			{
				Id:      "standby",
				Label:   "i18n:ui_plugin_process_standby",
				Value:   strconv.Itoa(summary.standbyCount),
				Tooltip: summaryText,
			},
		},
		CardActionIds: []string{openProcessesAction.Id},
		Actions:       []widget.Action{openProcessesAction},
	}
}

func openDoctorProcessesWidgetAction() widget.Action {
	return widget.Action{
		Id:            string(doctorProcessActionOpenProcesses),
		PanelIconName: icons.ActionOpen,
		Title:         "i18n:plugin_doctor_widget_action_open_processes",
		ToolbarTitle:  "i18n:ui_runtime_processes_section",
	}
}

// buildDoctorProcessItemActions keeps opening plugin settings as the row click target and exposes
// process controls (stop, restart, switch to on-demand) in the card's Actions panel.
func buildDoctorProcessItemActions(ctx context.Context, item doctorPluginProcessItem, offline bool) []widget.Action {
	i18nMgr := i18n.GetI18nManager()
	nameEn := item.nameEn
	if nameEn == "" {
		nameEn = item.name
	}
	makeAction := func(kind doctorProcessActionKind, iconName, titleKey, toolbarKey string) widget.Action {
		return widget.Action{
			Id:            string(kind) + "/" + item.pluginID,
			PanelIconName: iconName,
			Title:         fmt.Sprintf(i18nMgr.TranslateWox(ctx, titleKey), item.name),
			ToolbarTitle:  "i18n:" + toolbarKey,
			SearchAliases: []string{fmt.Sprintf(i18nMgr.TranslateWoxEnUs(ctx, titleKey), nameEn)},
		}
	}

	actions := []widget.Action{
		makeAction(doctorProcessActionOpenSettings, icons.ActionSettings, "plugin_sys_open_plugin_settings", "plugin_doctor_widget_action_open_plugin_settings"),
	}
	if item.disabled {
		return actions
	}
	if item.snapshot.IsRunning() {
		actions = append(actions, makeAction(doctorProcessActionStop, icons.ActionTerminate, "plugin_doctor_widget_action_stop_plugin", "ui_plugin_process_stop"))
	}
	if !offline || item.sandboxed {
		actions = append(actions, makeAction(doctorProcessActionRestart, icons.ActionUpdate, "plugin_doctor_widget_action_restart_plugin", "ui_plugin_process_restart"))
	}
	if item.snapshot.Policy.Background || item.snapshot.Policy.Scheduled {
		actions = append(actions, makeAction(doctorProcessActionOnDemand, icons.ActionExecute, "plugin_doctor_widget_action_on_demand_plugin", "ui_plugin_process_on_demand"))
	}
	return actions
}

func parseDoctorProcessFilter(raw string) doctorProcessFilter {
	if doctorProcessFilter(raw) == doctorProcessFilterAll {
		return doctorProcessFilterAll
	}
	return doctorProcessFilterRunning
}

func parseDoctorProcessSort(raw string) doctorProcessSort {
	switch doctorProcessSort(raw) {
	case doctorProcessSortCPU:
		return doctorProcessSortCPU
	case doctorProcessSortName:
		return doctorProcessSortName
	default:
		return doctorProcessSortMemory
	}
}

func sortDoctorProcessItems(items []doctorPluginProcessItem, sortBy doctorProcessSort) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch sortBy {
		case doctorProcessSortCPU:
			if a.snapshot.IsRunning() != b.snapshot.IsRunning() {
				return a.snapshot.IsRunning()
			}
			if a.snapshot.CPUPercent != b.snapshot.CPUPercent {
				return a.snapshot.CPUPercent > b.snapshot.CPUPercent
			}
			if a.snapshot.MemoryBytes != b.snapshot.MemoryBytes {
				return a.snapshot.MemoryBytes > b.snapshot.MemoryBytes
			}
		case doctorProcessSortName:
			// Fall through to case-insensitive name ordering.
		default:
			if a.snapshot.IsRunning() != b.snapshot.IsRunning() {
				return a.snapshot.IsRunning()
			}
			if a.snapshot.MemoryBytes != b.snapshot.MemoryBytes {
				return a.snapshot.MemoryBytes > b.snapshot.MemoryBytes
			}
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
}

func doctorProcessStatusPresentation(ctx context.Context, item doctorPluginProcessItem) (string, widget.Color) {
	if item.disabled {
		return translateMemory(ctx, "ui_disabled"), widget.Color{Value: "$textSecondary"}
	}
	s := item.snapshot
	labelKey := "ui_plugin_process_" + string(s.State)
	if s.State == plugin.ProcessWarning && s.WarningKind != plugin.ProcessWarningNone {
		labelKey = s.WarningKind.MessageKey()
	}
	var color widget.Color
	switch s.State {
	case plugin.ProcessRunning, plugin.ProcessBackground, plugin.ProcessKeepAlive, plugin.ProcessScheduled:
		color = widget.Color{Value: "$success"}
	case plugin.ProcessStarting:
		color = widget.Color{Value: "$warning"}
	case plugin.ProcessWarning, plugin.ProcessSuspended:
		color = widget.Color{Value: "$error"}
	default:
		color = widget.Color{Value: "$textSecondary"}
	}
	return translateMemory(ctx, labelKey), color
}

// doctorProcessItemColumnWidth mirrors ListRows pagination (1–3 columns) so a wide card
// split into narrow sub-columns simplifies rows the same way as a narrow single-column card.
func doctorProcessItemColumnWidth(cardWidth, itemCount int) int {
	if cardWidth <= 0 {
		return 0
	}
	maxCols := min(3, max(1, cardWidth/3))
	usedCols := min(maxCols, max(1, (itemCount+2)/3))
	return cardWidth / usedCols
}

func doctorProcessResourceAccessories(ctx context.Context, item doctorPluginProcessItem, statusLabel string, includeStatusInTooltip, showCPU bool) []widget.TextSpan {
	s := item.snapshot
	detailTooltip := doctorProcessResourceTooltip(ctx, s, statusLabel, includeStatusInTooltip)
	memorySpan := widget.TextSpan{
		Text:    fmt.Sprintf("%.1f MB", float64(s.MemoryBytes)/(1<<20)),
		Tooltip: detailTooltip,
	}
	if s.State == plugin.ProcessWarning && (s.WarningKind == plugin.ProcessWarningHighMemory || s.WarningKind == plugin.ProcessWarningHighCPUMemory) {
		memorySpan.Tone = widget.Negative
	}
	if !showCPU {
		return []widget.TextSpan{memorySpan}
	}
	cpuSpan := widget.TextSpan{
		Text:    fmt.Sprintf("%.1f%%", s.CPUPercent),
		Tooltip: detailTooltip,
	}
	if s.State == plugin.ProcessWarning && (s.WarningKind == plugin.ProcessWarningHighCPU || s.WarningKind == plugin.ProcessWarningHighCPUMemory) {
		cpuSpan.Tone = widget.Negative
	}
	return []widget.TextSpan{memorySpan, cpuSpan}
}

func doctorProcessResourceTooltip(ctx context.Context, s plugin.ProcessSnapshot, statusLabel string, includeStatus bool) string {
	var parts []string
	if includeStatus && statusLabel != "" {
		parts = append(parts, statusLabel)
	}
	parts = append(parts, fmt.Sprintf("%s %.1f%%", translateMemory(ctx, "ui_runtime_processes_col_cpu"), s.CPUPercent))
	if s.State == plugin.ProcessWarning && s.WarningKind != plugin.ProcessWarningNone {
		cpuSeconds := int(plugin.ProcessHighCPUDuration.Seconds())
		memorySeconds := int(plugin.ProcessHighMemoryDuration.Seconds())
		switch s.WarningKind {
		case plugin.ProcessWarningHighCPU:
			parts = append(parts, fmt.Sprintf(translateMemory(ctx, "ui_plugin_process_warning_high_cpu_detail"), plugin.ProcessHighCPUThresholdPct, cpuSeconds))
		case plugin.ProcessWarningHighMemory:
			parts = append(parts, fmt.Sprintf(translateMemory(ctx, "ui_plugin_process_warning_high_memory_detail"), plugin.ProcessHighMemoryThresholdMB, memorySeconds))
		case plugin.ProcessWarningHighCPUMemory:
			parts = append(parts, fmt.Sprintf(translateMemory(ctx, "ui_plugin_process_warning_high_cpu_memory_detail"), plugin.ProcessHighCPUThresholdPct, plugin.ProcessHighMemoryThresholdMB, cpuSeconds))
		}
	}
	if s.PeakBytes > 0 {
		parts = append(parts, fmt.Sprintf(translateMemory(ctx, "ui_plugin_process_memory_peak"), formatMemoryBytes(s.PeakBytes)))
	}
	if s.HostActivity.HostAllocBytes > 0 {
		parts = append(parts, fmt.Sprintf(translateMemory(ctx, "ui_plugin_process_memory_host_alloc"), formatMemoryBytes(s.HostActivity.HostAllocBytes)))
	}
	if s.HostActivity.SQLiteRowsWritten > 0 {
		parts = append(parts, fmt.Sprintf(translateMemory(ctx, "ui_plugin_process_memory_sqlite_rows"), s.HostActivity.SQLiteRowsWritten))
	}
	if len(s.Children) > 0 {
		parts = append(parts, fmt.Sprintf(translateMemory(ctx, "ui_runtime_processes_children"), len(s.Children)))
	}
	if s.Reason != "" {
		parts = append(parts, s.Reason)
	}
	return strings.Join(parts, " · ")
}

// buildDoctorProcessTitleAccessory adapts the header summary to the card's column share
// while keeping the full summary in the hover tooltip.
func buildDoctorProcessTitleAccessory(ctx context.Context, summary doctorProcessSummary, cardWidth int) []widget.TextSpan {
	fullSummary := formatDoctorProcessSummaryText(ctx, summary)
	text := fullSummary
	switch {
	case cardWidth > 0 && cardWidth <= 4:
		text = fmt.Sprintf(translateMemory(ctx, "plugin_doctor_widget_processes_summary_compact"), summary.runningCount)
	case cardWidth > 0 && cardWidth <= 6:
		text = fmt.Sprintf(translateMemory(ctx, "plugin_doctor_widget_processes_summary_medium"), summary.runningCount, float64(summary.totalBytes)/(1<<20))
	}
	return []widget.TextSpan{{Text: text, Tooltip: fullSummary}}
}

func formatDoctorProcessSummaryText(ctx context.Context, summary doctorProcessSummary) string {
	return fmt.Sprintf(translateMemory(ctx, "ui_runtime_processes_summary"), summary.runningCount, summary.standbyCount, float64(summary.totalBytes)/(1<<20))
}

func formatDoctorProcessMemoryStat(bytes uint64) (string, string) {
	if bytes >= 1<<30 {
		return fmt.Sprintf("%.2f", float64(bytes)/(1<<30)), " GB"
	}
	return fmt.Sprintf("%.1f", float64(bytes)/(1<<20)), " MB"
}
