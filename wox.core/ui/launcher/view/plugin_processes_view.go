package view

import (
	"strings"
	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// PluginProcessesLabels contains translated headings, controls, and column labels.
type PluginProcessesLabels struct {
	Title           string
	Description     string
	SettingsSection string
	ColPlugin       string
	ColStatus       string
	ColMemory       string
	ColCPU          string
	ColActions      string
	Stop            string
	Restart         string
	OnDemand        string
}

// PluginProcessSetting describes a setting shown below the process table.
type PluginProcessSetting struct {
	ID          string
	Title       string
	Description string
	Unit        string
	Placeholder string
	State       woxui.TextEditingState
	Focused     bool
	Disabled    bool
	Highlighted bool
	// Error is a validation message shown under the row.
	Error     string
	Window    *woxui.Window
	OnHover   func()
	OnFocus   func()
	OnChanged func(string)
	OnKey     func(woxui.KeyEvent) bool
	OnSave    func()
	Checked   bool
	OnToggle  func(bool)
}

// PluginProcessFilterOption describes one filter chip in the Plugin Processes toolbar.
type PluginProcessFilterOption struct {
	ID       string
	Label    string
	Selected bool
	OnSelect func()
}

// PluginProcessSortOption describes one sort chip in the Plugin Processes toolbar.
type PluginProcessSortOption struct {
	ID       string
	Label    string
	Selected bool
	OnSelect func()
}

// PluginProcessTag renders one inline metadata tag next to a plugin name.
type PluginProcessTag struct {
	ID          string
	Label       string
	Tooltip     string
	WakeupCount int
	// Accent highlights tags that explain a special state, such as a pinned process.
	Accent bool
}

// PluginProcessRow contains one isolated external plugin's live process row.
type PluginProcessRow struct {
	ID               string
	Name             string
	Mark             string
	Icon             *woxui.Image
	SandboxedIcon    *woxui.Image
	SandboxedTooltip string
	StatusCode       string
	StatusLabel      string
	StatusTooltip    string
	Tags             []PluginProcessTag
	Memory           string
	MemoryTooltip    string
	CPU              string
	CanStop          bool
	CanRestart       bool
	ShowOnDemand     bool
	CanOnDemand      bool
	OnOpenSettings   func()
	OnStop           func()
	OnRestart        func()
	OnOnDemand       func()
}

// PluginProcessesProps renders the standalone Plugin Processes task-manager page.
type PluginProcessesProps struct {
	Width     float32
	Height    float32
	Theme     woxcomponent.ControlTheme
	Labels    PluginProcessesLabels
	Summary   string
	Error     string
	Empty     string
	Filters   []PluginProcessFilterOption
	Sorts     []PluginProcessSortOption
	Processes []PluginProcessRow
	OnTooltip func(bool, string, woxui.Rect)
	Settings  []PluginProcessSetting
}

// PluginProcessesView composes the Settings task manager inside SettingsPage.
func PluginProcessesView(props PluginProcessesProps) woxwidget.Widget {
	return buildPluginProcessesView(props)
}

func buildPluginProcessesView(props PluginProcessesProps) woxwidget.Widget {
	contentWidth := SettingsPageContentWidth(props.Width)
	children := []woxwidget.Widget{
		woxcomponent.WoxPageHeader(woxcomponent.PageHeaderProps{Title: props.Labels.Title, Description: props.Labels.Description, Width: contentWidth, Theme: props.Theme}),
		pluginProcessToolbar(props, contentWidth),
	}
	if props.Error != "" {
		children = append(children, woxwidget.Container{Width: contentWidth, Padding: woxwidget.Insets{Bottom: props.Theme.Scaled(6)}, Child: woxwidget.TextBlock{
			Value: props.Error, MaxLines: 1, MinLineHeight: props.Theme.Scaled(18), Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.Error,
		}})
	}
	children = append(children, pluginProcessTable(props, contentWidth))
	var keepVisible woxwidget.Key
	if len(props.Settings) > 0 {
		children = append(children,
			woxwidget.Container{Width: contentWidth, Height: props.Theme.Scaled(16)},
			woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: props.Labels.SettingsSection, Width: contentWidth, Theme: props.Theme}),
		)
		for _, row := range props.Settings {
			key := woxwidget.Key(row.ID)
			children = append(children, woxwidget.Keyed{Key: key, Child: pluginProcessSettingRow(row, props.Theme, contentWidth)})
			if row.Highlighted || row.Focused {
				keepVisible = key
			}
		}
	}
	children = append(children, woxwidget.Container{Width: contentWidth, Height: props.Theme.Scaled(16)})
	return SettingsPage(SettingsPageProps{
		Theme: props.Theme, ID: "processes-page-scroll", Width: props.Width, Height: props.Height, Children: children, KeepVisibleKey: keepVisible,
	})
}

func pluginProcessToolbar(props PluginProcessesProps, width float32) woxwidget.Widget {
	filterButtons := make([]woxwidget.Widget, 0, len(props.Filters))
	for _, option := range props.Filters {
		filterButtons = append(filterButtons, woxcomponent.WoxSegmentedButton(woxcomponent.SegmentedButtonProps{
			ID: "runtime-process-filter-" + option.ID, Label: option.Label, Width: pluginProcessSegmentedWidth(option.Label, props.Theme),
			Selected: option.Selected, Theme: props.Theme, OnTap: option.OnSelect,
		}))
	}
	sortButtons := make([]woxwidget.Widget, 0, len(props.Sorts))
	for _, option := range props.Sorts {
		sortButtons = append(sortButtons, woxcomponent.WoxSegmentedButton(woxcomponent.SegmentedButtonProps{
			ID: "runtime-process-sort-" + option.ID, Label: option.Label, Width: pluginProcessSegmentedWidth(option.Label, props.Theme),
			Selected: option.Selected, Theme: props.Theme, OnTap: option.OnSelect,
		}))
	}
	wrapSelector := func(buttons []woxwidget.Widget) woxwidget.Widget {
		if len(buttons) == 0 {
			return woxwidget.Container{}
		}
		return woxwidget.Container{
			Radius: props.Theme.Scaled(8), Color: props.Theme.InputBackground, BorderColor: runtimeOutlineColor(props.Theme), BorderWidth: 1,
			Padding: woxwidget.UniformInsets(props.Theme.Scaled(3)), Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Children: buttons},
		}
	}
	controls := make([]woxwidget.Widget, 0, 3)
	if len(filterButtons) > 0 {
		controls = append(controls, wrapSelector(filterButtons))
	}
	if len(filterButtons) > 0 && len(sortButtons) > 0 {
		controls = append(controls, woxwidget.Container{Width: props.Theme.Scaled(8)})
	}
	if len(sortButtons) > 0 {
		controls = append(controls, wrapSelector(sortButtons))
	}
	return woxwidget.Container{
		Width: width, Padding: woxwidget.Insets{Bottom: props.Theme.Scaled(12)},
		Child: woxwidget.Flex{
			Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: props.Theme.Scaled(12),
			Children: []woxwidget.Widget{
				woxwidget.Expanded{Child: woxwidget.TextBlock{
					Value: props.Summary, MaxLines: 1, MinLineHeight: props.Theme.Scaled(20),
					Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: props.Theme.TextSecondary,
				}},
				woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: controls},
			},
		},
	}
}

func pluginProcessSegmentedWidth(label string, theme woxcomponent.ControlTheme) float32 {
	width := float32(22)
	for _, character := range label {
		if character > 127 {
			width += 12
		} else {
			width += 7
		}
	}
	return theme.Scaled(min(110, max(54, width)))
}

func pluginProcessTable(props PluginProcessesProps, width float32) woxwidget.Widget {
	theme := props.Theme
	style := newTableSurfaceStyle(theme)
	headerHeight := theme.Scaled(tableSurfaceHeaderHeight)
	rowHeight := theme.Scaled(tableSurfaceRowHeight)
	actionSize := theme.Scaled(28)
	actionGap := theme.Scaled(4)
	padX := theme.Scaled(10)

	statusWidth := theme.Scaled(140)
	memoryWidth := theme.Scaled(96)
	cpuWidth := theme.Scaled(64)
	actionsWidth := actionSize*3 + actionGap*2 + padX*2
	fixedWidth := statusWidth + memoryWidth + cpuWidth + actionsWidth
	pluginWidth := max(theme.Scaled(220), width-fixedWidth)
	tableWidth := pluginWidth + fixedWidth

	headerCell := func(w float32, label string) woxwidget.Widget {
		return woxcomponent.WoxTableGridCell(woxcomponent.TableGridCellProps{
			Width: w, Height: headerHeight, Border: style.border, Bottom: true,
			Padding: woxwidget.Insets{Left: padX, Right: padX},
			Child: woxwidget.Align{Vertical: 0.5, Child: woxwidget.TextBlock{
				Value: label, MaxLines: 1, ShrinkWrap: true,
				Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.TableHeaderFontSize), Weight: woxui.FontWeightSemibold},
				Color: style.headerText,
			}},
		})
	}
	header := woxwidget.Flex{Axis: woxwidget.Horizontal, Children: []woxwidget.Widget{
		headerCell(pluginWidth, props.Labels.ColPlugin),
		headerCell(statusWidth, props.Labels.ColStatus),
		headerCell(memoryWidth, props.Labels.ColMemory),
		headerCell(cpuWidth, props.Labels.ColCPU),
		headerCell(actionsWidth, props.Labels.ColActions),
	}}

	var bodyRows []woxwidget.Widget
	bodyHeight := rowHeight
	if len(props.Processes) == 0 {
		bodyRows = []woxwidget.Widget{
			woxwidget.Container{
				Width: tableWidth, Height: rowHeight, Padding: woxwidget.Insets{Left: padX, Right: padX},
				Child: woxwidget.Align{Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.TextBlock{
					Value: props.Empty, MaxLines: 1, ShrinkWrap: true,
					Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.TableEmptyFontSize)}, Color: theme.TextSecondary,
				}},
			},
		}
	} else {
		bodyHeight = rowHeight * float32(len(props.Processes))
		bodyRows = make([]woxwidget.Widget, 0, len(props.Processes))
		for index, row := range props.Processes {
			bottom := index < len(props.Processes)-1
			bodyRows = append(bodyRows, pluginProcessTableRow(props, row, style, pluginWidth, statusWidth, memoryWidth, cpuWidth, actionsWidth, rowHeight, actionSize, actionGap, padX, bottom))
		}
	}
	table := woxcomponent.WoxSettingsTableFrame(tableWidth, headerHeight+bodyHeight, headerHeight, style.border, style.headerBackground, style.bodyBackground,
		woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{header, woxwidget.Flex{Axis: woxwidget.Vertical, Children: bodyRows}}},
	)
	if tableWidth > width {
		return woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: woxwidget.Key("runtime-processes-horizontal-scroll"), Width: width, Height: headerHeight + bodyHeight,
			ContentWidth: tableWidth, Horizontal: true, RetainState: true, Theme: theme, Content: table,
		})
	}
	return table
}

func pluginProcessTableRow(props PluginProcessesProps, row PluginProcessRow, style tableSurfaceStyle, pluginWidth, statusWidth, memoryWidth, cpuWidth, actionsWidth, rowHeight, actionSize, actionGap, padX float32, bottom bool) woxwidget.Widget {
	theme := props.Theme
	iconSize := theme.Scaled(20)
	var icon woxwidget.Widget = woxwidget.Align{
		Width: iconSize, Height: iconSize, Horizontal: 0.5, Vertical: 0.5,
		Child: woxwidget.Text{Value: row.Mark, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.TagFontSize), Weight: woxui.FontWeightSemibold}, Color: theme.TextSecondary},
	}
	if row.Icon != nil {
		icon = woxwidget.Image{Source: row.Icon, Width: iconSize, Height: iconSize}
	}
	// Only the name itself is clickable: the link hugs its text and paints no hover fill.
	noHoverBackground := woxui.Color{}
	nameGap := theme.Scaled(8)
	nameChildren := []woxwidget.Widget{
		icon,
		woxwidget.Flexible{Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "runtime-process-open-" + row.ID, Label: row.Name, Role: woxui.AccessibilityRoleLink,
			Variant: woxcomponent.ButtonText, IntrinsicWidth: true, HardEllipsis: true, Height: theme.Scaled(28),
			Padding:  woxwidget.Insets{Left: 1, Right: 1},
			FontSize: woxcomponent.TableBodyFontSize, FontWeight: woxui.FontWeightSemibold,
			HoverBackground: &noHoverBackground,
			Cursor:          woxui.PointerCursorHand, Disabled: row.OnOpenSettings == nil, OnTap: row.OnOpenSettings, Theme: theme,
		})},
	}
	if row.SandboxedIcon != nil {
		shieldSize := theme.Scaled(16)
		var shieldWidget woxwidget.Widget = woxwidget.Image{Source: row.SandboxedIcon, Width: shieldSize, Height: shieldSize, Fit: woxwidget.ImageFitContain}
		if row.SandboxedTooltip != "" && props.OnTooltip != nil {
			tooltip := row.SandboxedTooltip
			shieldWidget = woxwidget.Gesture{
				ID: "runtime-process-sandboxed-" + row.ID,
				OnHoverAt: func(inside bool, bounds woxui.Rect) {
					props.OnTooltip(inside, tooltip, bounds)
				},
				Child: shieldWidget,
			}
		} else {
			shieldWidget = woxwidget.Gesture{
				ID:    "runtime-process-sandboxed-" + row.ID,
				Child: shieldWidget,
			}
		}
		nameChildren = append(nameChildren, shieldWidget)
	}
	for _, tag := range row.Tags {
		tagColor := theme.TextSecondary
		if tag.Accent {
			tagColor = theme.Info
		}
		id := "runtime-process-tag-" + row.ID + "-" + tag.ID
		var tagWidget woxwidget.Widget
		if tag.WakeupCount > 1 {
			chevron := woxcomponent.DisclosureChevronGlyph(theme.Scaled(12), tagColor, false)
			tagWidget = woxcomponent.WoxTagWithLeading(tag.Label, tagColor, theme, chevron)
		} else {
			tagWidget = woxcomponent.WoxTag(tag.Label, tagColor, theme)
		}
		if tag.WakeupCount > 0 {
			// A retained tooltip picks up each countdown tick while the pointer stays still.
			tagWidget = woxcomponent.WoxTooltip(woxcomponent.TooltipProps{Key: woxwidget.Key(id), Message: tag.Tooltip, Theme: theme, Child: tagWidget})
		} else if tag.Tooltip != "" && props.OnTooltip != nil {
			tagWidget = woxwidget.Gesture{ID: id, OnHoverAt: func(inside bool, bounds woxui.Rect) {
				props.OnTooltip(inside, tag.Tooltip, bounds)
			}, Child: tagWidget}
		}
		nameChildren = append(nameChildren, tagWidget)
	}
	pluginCell := woxcomponent.WoxTableGridCell(woxcomponent.TableGridCellProps{
		Width: pluginWidth, Height: rowHeight, Border: style.rowDivider, Bottom: bottom,
		Padding: woxwidget.Insets{Left: padX, Right: padX},
		Child: woxwidget.Align{Vertical: 0.5, Child: woxwidget.Flex{
			Axis: woxwidget.Horizontal, Gap: nameGap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: nameChildren,
		}},
	})

	pillColor := pluginProcessStatusColor(row.StatusCode, theme)
	var statusPill woxwidget.Widget = woxwidget.Container{
		Radius: 11, Color: runtimeWithAlpha(pillColor, 34), Padding: woxwidget.Insets{Left: theme.Scaled(8), Right: theme.Scaled(8)},
		Child: woxwidget.TextBlock{
			Value: row.StatusLabel, MaxLines: 1, ShrinkWrap: true, MinLineHeight: theme.Scaled(20), AlignmentY: 0.5,
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.TagFontSize), Weight: woxui.FontWeightSemibold}, Color: pillColor,
		},
	}
	if row.StatusTooltip != "" && props.OnTooltip != nil {
		tooltip := row.StatusTooltip
		statusPill = woxwidget.Gesture{ID: "runtime-process-status-" + row.ID, OnHoverAt: func(inside bool, bounds woxui.Rect) {
			props.OnTooltip(inside, tooltip, bounds)
		}, Child: statusPill}
	}
	statusCell := woxcomponent.WoxTableGridCell(woxcomponent.TableGridCellProps{
		Width: statusWidth, Height: rowHeight, Border: style.rowDivider, Bottom: bottom,
		Padding: woxwidget.Insets{Left: padX, Right: padX},
		Child:   woxwidget.Align{Vertical: 0.5, Child: statusPill},
	})

	textCell := func(w float32, value string) woxwidget.Widget {
		color := theme.Text
		if value == "—" || value == "" {
			color = theme.TextSecondary
		}
		return woxcomponent.WoxTableGridCell(woxcomponent.TableGridCellProps{
			Width: w, Height: rowHeight, Border: style.rowDivider, Bottom: bottom,
			Padding: woxwidget.Insets{Left: padX, Right: padX},
			Child: woxwidget.Align{Vertical: 0.5, Child: woxwidget.TextBlock{
				Value: value, MaxLines: 1, MinLineHeight: theme.Scaled(18),
				Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.TableBodyFontSize)}, Color: color,
			}},
		})
	}

	actionButtons := []woxwidget.Widget{
		pluginProcessActionButton(props, "runtime-process-stop-"+row.ID, props.Labels.Stop, icons.ControlStop, actionSize, row.CanStop, row.OnStop),
		pluginProcessActionButton(props, "runtime-process-restart-"+row.ID, props.Labels.Restart, icons.ControlRefresh, actionSize, row.CanRestart, row.OnRestart),
	}
	if row.ShowOnDemand {
		actionButtons = append(actionButtons, pluginProcessActionButton(props, "runtime-process-on-demand-"+row.ID, props.Labels.OnDemand, icons.ActionExecute, actionSize, row.CanOnDemand, row.OnOnDemand))
	}
	actionsCell := woxcomponent.WoxTableGridCell(woxcomponent.TableGridCellProps{
		Width: actionsWidth, Height: rowHeight, Border: style.rowDivider, Bottom: bottom,
		Padding: woxwidget.Insets{Left: padX, Right: padX},
		Child: woxwidget.Align{Vertical: 0.5, Child: woxwidget.Flex{
			Axis: woxwidget.Horizontal, Gap: actionGap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: actionButtons,
		}},
	})

	memoryCell := textCell(memoryWidth, row.Memory)
	if row.MemoryTooltip != "" && props.OnTooltip != nil {
		tooltip := row.MemoryTooltip
		memoryCell = woxwidget.Gesture{ID: "runtime-process-memory-" + row.ID, OnHoverAt: func(inside bool, bounds woxui.Rect) {
			props.OnTooltip(inside, tooltip, bounds)
		}, Child: memoryCell}
	}

	return woxwidget.Flex{Axis: woxwidget.Horizontal, Children: []woxwidget.Widget{
		pluginCell, statusCell, memoryCell, textCell(cpuWidth, row.CPU), actionsCell,
	}}
}

func pluginProcessActionButton(props PluginProcessesProps, id, label, iconName string, size float32, enabled bool, onTap func()) woxwidget.Widget {
	theme := props.Theme
	foreground := theme.Text
	if !enabled {
		foreground = runtimeWithAlpha(theme.TextSecondary, 120)
	}
	return woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: id, Label: label, Icon: woxcomponent.IconGlyph(iconName, theme.Scaled(15), foreground),
		Width: size, Height: size, Radius: theme.Scaled(4),
		HoverBackground: runtimeWithAlpha(theme.Text, 20), FocusRingColor: theme.Focus,
		Disabled: !enabled,
		OnTap: func() {
			if props.OnTooltip != nil {
				props.OnTooltip(false, "", woxui.Rect{})
			}
			if onTap != nil {
				onTap()
			}
		},
		OnHoverAt: func(inside bool, bounds woxui.Rect) {
			if props.OnTooltip != nil {
				props.OnTooltip(inside, label, bounds)
			}
		},
	})
}

func pluginProcessStatusColor(statusCode string, theme woxcomponent.ControlTheme) woxui.Color {
	switch statusCode {
	case "running", "background", "keep_alive", "scheduled":
		return theme.Success
	case "starting":
		return theme.Warning
	case "warning", "suspended":
		return theme.Error
	default:
		return theme.TextSecondary
	}
}

// pluginProcessSettingRow aligns the control and displays errors under the row.
func pluginProcessSettingRow(row PluginProcessSetting, theme woxcomponent.ControlTheme, width float32) woxwidget.Widget {
	var control woxwidget.Widget
	if row.OnToggle != nil {
		control = woxwidget.Align{Width: woxcomponent.SettingsSwitchWidth, Height: theme.Scaled(woxcomponent.SettingsControlHeight), Vertical: 0.5, Child: woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
			ID: row.ID + "-switch", Label: row.Title, Value: row.Checked,
			Theme: theme, Disabled: row.Disabled, OnChange: row.OnToggle,
		})}
	} else {
		input := woxcomponent.WoxSettingTextField(woxcomponent.TextFieldProps{
			ID: row.ID + "-input", Label: row.Title, Hint: row.Placeholder, Width: theme.Scaled(96),
			Value: row.State.Text, Focused: row.Focused, Window: row.Window,
			Theme: theme, Disabled: row.Disabled, OnChanged: row.OnChanged, OnKey: row.OnKey,
			OnFocusChange: func(focused bool) {
				if focused && row.OnFocus != nil {
					row.OnFocus()
				}
				if !focused && row.Focused && row.OnSave != nil {
					row.OnSave()
				}
			},
		})
		control = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			input,
			woxwidget.Text{Value: row.Unit, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary},
		}}
	}
	height := woxcomponent.SettingsRowHeight
	hasError := strings.TrimSpace(row.Error) != ""
	if hasError {
		// Let the row grow so the message under the control is never clipped.
		height = 0
	}
	field := woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
		Label: row.Title, Description: row.Description, Width: width, Height: height, Gap: 28,
		Padding: woxwidget.Insets{Top: 5}, DescriptionMaxLines: 2, Child: control, Theme: theme,
	})
	target := woxcomponent.WoxSettingTarget(woxcomponent.SettingTargetProps{Width: width, Height: height, Highlighted: row.Highlighted, Child: field, Theme: theme})
	var content woxwidget.Widget = target
	if hasError {
		content = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: []woxwidget.Widget{target, woxwidget.Semantics{
			AutomationID: row.ID + "-error", Role: woxui.AccessibilityRoleText, Label: row.Error, Value: row.Error, LiveRegion: woxui.AccessibilityLiveRegionPolite,
			Child: woxwidget.TextBlock{Value: row.Error, Width: width, MinLineHeight: theme.Scaled(16), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: theme.Error},
		}}}
	}
	return woxwidget.Gesture{ID: row.ID, OnHover: func(inside bool) {
		if inside && row.OnHover != nil {
			row.OnHover()
		}
	}, Child: content}
}
