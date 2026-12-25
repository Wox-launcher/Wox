package view

import (
	"math"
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
	More            string
	OpenSettings    string
	OnDemand        string
}

// PluginProcessSetting describes a setting shown below the process table.
type PluginProcessSetting struct {
	Stepper     woxcomponent.NumberStepper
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

// PluginProcessSortOption binds a sortable column to the current process ordering.
type PluginProcessSortOption struct {
	ID         string
	Descending bool
	Selected   bool
	OnSelect   func()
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
	Width                         float32
	Height                        float32
	Theme                         woxcomponent.ControlTheme
	Labels                        PluginProcessesLabels
	Summary                       string
	Error                         string
	Empty                         string
	Filters                       []PluginProcessFilterOption
	NameSort, MemorySort, CPUSort PluginProcessSortOption
	Processes                     []PluginProcessRow
	OnTooltip                     func(bool, string, woxui.Rect)
	Settings                      []PluginProcessSetting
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
			Value: props.Error, MinLineHeight: props.Theme.Scaled(18), Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.Error,
		}})
	}
	children = append(children, pluginProcessTable(props, contentWidth))
	var keepVisible woxwidget.Key
	if len(props.Settings) > 0 {
		children = append(children,
			woxwidget.Container{Width: contentWidth, Height: props.Theme.Scaled(woxcomponent.SettingsSectionGap)},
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
	return SettingsPage(SettingsPageProps{
		Theme: props.Theme, ID: "processes-page-scroll", Width: props.Width, Height: props.Height, Children: children, KeepVisibleKey: keepVisible,
	})
}

// pluginProcessToolbar lets the summary use a full line before the filter crowds it.
func pluginProcessToolbar(props PluginProcessesProps, width float32) woxwidget.Widget {
	theme := props.Theme
	s := theme.Scaled
	summary := woxwidget.TextBlock{
		Value: props.Summary, MinLineHeight: s(20),
		Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary,
	}
	return woxwidget.Container{Width: width, Padding: woxwidget.Insets{Bottom: s(woxcomponent.SettingsContentGap)},
		Child: woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
			if len(props.Filters) == 0 {
				return summary
			}
			filter := woxwidget.Flex{Axis: woxwidget.Horizontal}
			filterWidth := 2 * s(3)
			for _, option := range props.Filters {
				buttonWidth := s(54)
				if measure != nil {
					if metrics, err := measure.MeasureText(option.Label, woxui.TextStyle{Size: s(woxcomponent.CompactButtonFontSize)}); err == nil {
						buttonWidth = max(buttonWidth, float32(math.Ceil(float64(metrics.Size.Width)))+2*s(14))
					}
				}
				filterWidth += buttonWidth
				filter.Children = append(filter.Children, woxcomponent.WoxSegmentedButton(woxcomponent.SegmentedButtonProps{
					ID: "runtime-process-filter-" + option.ID, Label: option.Label, Width: buttonWidth,
					Selected: option.Selected, Theme: theme, OnTap: option.OnSelect,
				}))
			}
			selector := woxwidget.Container{
				Radius: s(8), Color: theme.InputBackground, BorderColor: pluginProcessOutlineColor(theme), BorderWidth: 1,
				Padding: woxwidget.UniformInsets(s(3)), Child: filter,
			}
			if width-filterWidth < s(200) {
				return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(woxcomponent.SettingsContentGap), Children: []woxwidget.Widget{summary, selector}}
			}
			return woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: s(12), Children: []woxwidget.Widget{woxwidget.Expanded{Child: summary}, selector}}
		}},
	}
}

// pluginProcessHeader keeps the column label and the sort indicator in a single keyboard target.
func pluginProcessHeader(theme woxcomponent.ControlTheme, style tableSurfaceStyle, width, alignment float32, label string, option PluginProcessSortOption) woxwidget.Widget {
	font := woxui.TextStyle{Size: theme.Scaled(woxcomponent.TableHeaderFontSize), Weight: woxui.FontWeightSemibold}
	var content woxwidget.Widget = woxwidget.TextBlock{Value: label, MaxLines: 1, ShrinkWrap: true, Style: font, Color: style.headerText}
	if option.OnSelect != nil {
		if option.Selected {
			if option.Descending {
				label += " ↓"
			} else {
				label += " ↑"
			}
		}
		content = woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "runtime-process-sort-" + option.ID, Label: label, Variant: woxcomponent.ButtonText, Selected: option.Selected,
			Height: theme.Scaled(woxcomponent.SettingsCompactControlHeight), Padding: woxwidget.Insets{Left: 1, Right: 1},
			FontSize: woxcomponent.TableHeaderFontSize, FontWeight: font.Weight, Paint: &woxcomponent.ControlPaint{Foreground: &style.headerText},
			Cursor: woxui.PointerCursorHand, OnTap: option.OnSelect, Theme: theme,
		})
	}
	pad := theme.Scaled(10)
	return tableSurfaceCell(width, style.headerHeight, style, true, woxwidget.Insets{Left: pad, Right: pad},
		woxwidget.Align{Horizontal: alignment, Vertical: 0.5, Child: content})
}

func pluginProcessTable(props PluginProcessesProps, width float32) woxwidget.Widget {
	theme := props.Theme
	style := newTableSurfaceStyle(theme)
	headerHeight, rowHeight := style.headerHeight, style.rowHeight
	actionSize := theme.Scaled(woxcomponent.SettingsCompactControlHeight)
	actionGap := theme.Scaled(4)
	padX := theme.Scaled(10)

	statusWidth := theme.Scaled(160)
	memoryWidth := theme.Scaled(112)
	cpuWidth := theme.Scaled(88)
	actionsWidth := actionSize*3 + actionGap*2 + padX*2
	fixedWidth := statusWidth + memoryWidth + cpuWidth + actionsWidth
	pluginWidth := max(theme.Scaled(220), width-fixedWidth)
	tableWidth := pluginWidth + fixedWidth

	header := woxwidget.Flex{Axis: woxwidget.Horizontal, Children: []woxwidget.Widget{
		pluginProcessHeader(theme, style, pluginWidth, 0, props.Labels.ColPlugin, props.NameSort),
		pluginProcessHeader(theme, style, statusWidth, 0, props.Labels.ColStatus, PluginProcessSortOption{}),
		pluginProcessHeader(theme, style, memoryWidth, 1, props.Labels.ColMemory, props.MemorySort),
		pluginProcessHeader(theme, style, cpuWidth, 1, props.Labels.ColCPU, props.CPUSort),
		pluginProcessHeader(theme, style, actionsWidth, 0.5, props.Labels.ColActions, PluginProcessSortOption{}),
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

	dot := theme.Scaled(8)
	var status woxwidget.Widget = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Container{Width: dot, Height: dot, Radius: dot / 2, Color: pluginProcessStatusColor(row.StatusCode, theme)},
		woxwidget.Expanded{Child: woxwidget.TextBlock{
			Value: row.StatusLabel, MaxLines: 1, MinLineHeight: theme.Scaled(18),
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.TableBodyFontSize)}, Color: theme.Text,
		}},
	}}
	if row.StatusTooltip != "" && props.OnTooltip != nil {
		status = woxwidget.Gesture{ID: "runtime-process-status-" + row.ID, OnHoverAt: func(inside bool, bounds woxui.Rect) {
			props.OnTooltip(inside, row.StatusTooltip, bounds)
		}, Child: status}
	}
	statusCell := tableSurfaceCell(statusWidth, rowHeight, style, bottom, woxwidget.Insets{Left: padX, Right: padX}, woxwidget.Align{Vertical: 0.5, Child: status})

	textCell := func(w float32, value string) woxwidget.Widget {
		color := theme.Text
		if value == "—" || value == "" {
			color = theme.TextSecondary
		}
		return woxcomponent.WoxTableGridCell(woxcomponent.TableGridCellProps{
			Width: w, Height: rowHeight, Border: style.rowDivider, Bottom: bottom,
			Padding: woxwidget.Insets{Left: padX, Right: padX},
			Child: woxwidget.Align{Horizontal: 1, Vertical: 0.5, Child: woxwidget.TextBlock{
				Value: value, MaxLines: 1, ShrinkWrap: true, MinLineHeight: theme.Scaled(18),
				Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.TableBodyFontSize)}, Color: color,
			}},
		})
	}

	actions := pluginProcessActions{row: row, labels: props.Labels, theme: theme, size: actionSize, onTooltip: props.OnTooltip}
	actionButtons := []woxwidget.Widget{
		actions.button("runtime-process-stop-"+row.ID, props.Labels.Stop, icons.ControlStop, row.CanStop, row.OnStop),
		actions.button("runtime-process-restart-"+row.ID, props.Labels.Restart, icons.ControlRefresh, row.CanRestart, row.OnRestart),
		woxwidget.Stateful{
			Key: woxwidget.Key("runtime-process-menu-" + row.ID), Type: (*pluginProcessMenuState)(nil),
			Widget:      actions,
			CreateState: func() woxwidget.State { return &pluginProcessMenuState{} },
		},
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

type pluginProcessActions struct {
	row       PluginProcessRow
	labels    PluginProcessesLabels
	theme     woxcomponent.ControlTheme
	size      float32
	onTooltip func(bool, string, woxui.Rect)
}

// button shares hover, focus and tooltip behavior across all three row actions.
func (p pluginProcessActions) button(id, label, iconName string, enabled bool, onTap func()) woxwidget.Widget {
	theme := p.theme
	foreground := theme.Text
	if !enabled {
		foreground = settingsColorAlpha(theme.TextSecondary, 120)
	}
	return woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: id, Label: label, Icon: woxcomponent.IconGlyph(iconName, theme.Scaled(15), foreground),
		Width: p.size, Height: p.size, Radius: theme.Scaled(4),
		HoverBackground: settingsColorAlpha(theme.Text, 20), FocusRingColor: theme.Focus,
		Disabled: !enabled,
		OnTap: func() {
			if p.onTooltip != nil {
				p.onTooltip(false, "", woxui.Rect{})
			}
			if onTap != nil {
				onTap()
			}
		},
		OnHoverAt: func(inside bool, bounds woxui.Rect) {
			if p.onTooltip != nil {
				p.onTooltip(inside, label, bounds)
			}
		},
	})
}

// The popup belongs to a plugin ID, even while live metrics reorder the table.
type pluginProcessMenuState struct {
	token  uint64
	anchor woxui.Rect
}

func (*pluginProcessMenuState) InitState(woxwidget.StateContext, any) {}
func (*pluginProcessMenuState) Dispose()                              {}

// Discard a stale command if the plugin's permissions change while the popup is open.
func (s *pluginProcessMenuState) DidUpdateWidget(ctx woxwidget.StateContext, old, next any) {
	if s.token == 0 {
		return
	}
	a, b := old.(pluginProcessActions), next.(pluginProcessActions)
	if a.row.ShowOnDemand != b.row.ShowOnDemand || a.row.CanOnDemand != b.row.CanOnDemand || a.labels != b.labels {
		ctx.ClearHostOverlay(woxwidget.Key("runtime-process-more-"+a.row.ID), s.token)
		s.token = 0
	}
}

// Build anchors the same menu to mouse, keyboard and accessibility activation.
func (s *pluginProcessMenuState) Build(ctx woxwidget.StateContext, value any) woxwidget.Widget {
	p := value.(pluginProcessActions)
	row := p.row
	id := "runtime-process-more-" + row.ID
	owner := woxwidget.Key(id)
	if s.token != 0 {
		ctx.PostFrame(func() {
			if !ctx.Mounted() || s.token == 0 {
				return
			}
			bounds, ok := ctx.HostBoundsForKey(owner)
			if !ok || bounds != s.anchor || ctx.HostOverlayOwner() != owner {
				ctx.ClearHostOverlay(owner, s.token)
				s.token = 0
			}
		})
	}
	open := func() {
		anchor, ok := ctx.HostBoundsForKey(owner)
		if !ok {
			return
		}
		s.anchor = anchor
		dismiss := func() {
			ctx.ClearHostOverlay(owner, s.token)
			s.token = 0
		}
		items := []woxcomponent.MenuItem{{
			ID: "runtime-process-settings-" + row.ID, Label: p.labels.OpenSettings, Disabled: row.OnOpenSettings == nil,
			OnSelect: func() { dismiss(); row.OnOpenSettings() },
		}}
		if row.ShowOnDemand {
			items = append(items, woxcomponent.MenuItem{
				ID: "runtime-process-on-demand-" + row.ID, Label: p.labels.OnDemand, Disabled: !row.CanOnDemand || row.OnOnDemand == nil,
				OnSelect: func() { dismiss(); row.OnOnDemand() },
			})
		}
		s.token = ctx.SetHostOverlay(owner, woxcomponent.WoxPopupMenu(woxcomponent.PopupMenuProps{
			MenuListProps: woxcomponent.MenuListProps{ID: id + "/menu", Items: items, Theme: p.theme}, Anchor: anchor, OnDismiss: dismiss,
		}))
	}
	enabled := row.OnOpenSettings != nil || (row.ShowOnDemand && row.CanOnDemand && row.OnOnDemand != nil)
	return p.button(id, p.labels.More, icons.ControlMoreHorizontal, enabled, open)
}

func pluginProcessStatusColor(statusCode string, theme woxcomponent.ControlTheme) woxui.Color {
	switch statusCode {
	case "running", "background", "keep_alive", "scheduled":
		return theme.Success
	case "starting", "warning":
		return theme.Warning
	case "suspended":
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
		input := woxcomponent.WoxSettingNumberField(woxcomponent.TextFieldProps{
			ID: row.ID + "-input", Label: row.Title, Hint: row.Placeholder, Width: theme.Scaled(144), Height: theme.Scaled(woxcomponent.SettingsControlHeight),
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
		}, row.Stepper)
		control = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(woxcomponent.SettingsContentGap), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			input,
			woxwidget.Text{Value: row.Unit, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary},
		}}
	}
	// Keep the search highlight as tall as the field when translated help wraps.
	field := woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
		Label: row.Title, Description: row.Description, Width: width, Child: control, Theme: theme,
	})
	target := woxcomponent.WoxSettingTarget(woxcomponent.SettingTargetProps{Width: width, Highlighted: row.Highlighted, Child: field, Theme: theme})
	var content woxwidget.Widget = target
	if strings.TrimSpace(row.Error) != "" {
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

// pluginProcessOutlineColor keeps process panels visible when a theme omits its border.
func pluginProcessOutlineColor(theme woxcomponent.ControlTheme) woxui.Color {
	color := theme.Border
	if color.A == 0 {
		color = theme.TextSecondary
	}
	return settingsColorAlpha(color, 34)
}
