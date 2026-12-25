package view

import (
	"math"
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// RuntimeSettingsLabels contains final user-facing copy for the runtime page.
type RuntimeSettingsLabels struct {
	Title             string
	Description       string
	StatusSection     string
	ExecutableSection string
	ExecutableHelp    string
	Restart           string
	Restarting        string
	Browse            string
	Clear             string
	Empty             string
}

// RuntimeStatus contains prepared runtime host presentation data.
type RuntimeStatus struct {
	Runtime      string
	DisplayName  string
	Mark         string
	Icon         *woxui.Image
	Version      string
	StatusColor  woxui.Color
	StatusLabel  string
	Detail       string
	PluginLabel  string
	Actionable   bool
	InstallLabel string
	InstallIcon  *woxui.Image
	RefreshLabel string
	RefreshIcon  *woxui.Image
	RestartLabel string
	RestartIcon  *woxui.Image
	OnInstall    func()
	OnRefresh    func()
	OnRestart    func()
}

// RuntimeSettingRow contains one executable path editor and its actions.
type RuntimeSettingRow struct {
	ID          string
	Title       string
	Description string
	Placeholder string
	State       woxui.TextEditingState
	Focused     bool
	Disabled    bool
	Highlighted bool
	Window      *woxui.Window
	OnHover     func()
	OnFocus     func()
	OnChanged   func(string)
	OnKey       func(woxui.KeyEvent) bool
	OnBrowse    func()
	OnSave      func()
	OnClear     func()
}

// RuntimeSettingsProps contains runtime inventory and executable settings.
type RuntimeSettingsProps struct {
	Width  float32
	Height float32

	Theme      woxcomponent.ControlTheme
	Labels     RuntimeSettingsLabels
	Loading    bool
	Restarting bool
	Refreshing bool
	BrowseIcon *woxui.Image
	Editing    bool
	Saving     bool
	Error      string
	Selected   int
	Statuses   []RuntimeStatus
	Settings   []RuntimeSettingRow
}

// RuntimeSettingsView places host diagnostics above the executable overrides.
func RuntimeSettingsView(props RuntimeSettingsProps) woxwidget.Widget {
	return buildRuntimeSettingsView(props)
}

// buildRuntimeSettingsView composes immutable runtime data beneath the retained SettingsPage scroll owner.
func buildRuntimeSettingsView(props RuntimeSettingsProps) woxwidget.Widget {
	contentWidth := SettingsPageContentWidth(props.Width)
	children := []woxwidget.Widget{
		woxcomponent.WoxPageHeader(woxcomponent.PageHeaderProps{Title: props.Labels.Title, Description: props.Labels.Description, Width: contentWidth, Theme: props.Theme}),
		woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: props.Labels.StatusSection, Width: contentWidth, Theme: props.Theme}),
	}
	if props.Error != "" {
		children = append(children, woxwidget.Container{Width: contentWidth, Padding: woxwidget.Insets{Bottom: props.Theme.Scaled(woxcomponent.SettingsContentGap)}, Child: woxwidget.TextBlock{
			Value: props.Error, MinLineHeight: props.Theme.Scaled(18), Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.Error,
		}})
	}
	children = append(children,
		woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
			return runtimeStatusList(props, contentWidth, measure)
		}},
		woxwidget.Container{Width: contentWidth, Height: props.Theme.Scaled(woxcomponent.SettingsSectionGap)},
		woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{Label: props.Labels.ExecutableSection, Width: contentWidth, Theme: props.Theme}),
	)
	if props.Labels.ExecutableHelp != "" {
		children = append(children, woxwidget.Container{Width: contentWidth, Padding: woxwidget.Insets{Bottom: props.Theme.Scaled(woxcomponent.SettingsBlockGap)}, Child: woxwidget.TextBlock{
			Value: props.Labels.ExecutableHelp, Width: contentWidth, MinLineHeight: props.Theme.Scaled(18),
			Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.TextSecondary,
		}})
	}
	var selectedKey woxwidget.Key
	for index, row := range props.Settings {
		key := woxwidget.Key(row.ID)
		children = append(children, woxwidget.Keyed{Key: key, Child: woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
			return runtimeExecutableSettingRow(props, row, contentWidth, measure)
		}}})
		if index == props.Selected {
			selectedKey = key
		}
	}

	return SettingsPage(SettingsPageProps{Theme: props.Theme,
		ID: "runtime-page-scroll", Width: props.Width, Height: props.Height, Children: children, KeepVisibleKey: selectedKey,
	})
}

// runtimeButtonWidth uses the same font and insets as the button, including localized busy labels.
func runtimeButtonWidth(theme woxcomponent.ControlTheme, measure woxwidget.TextMeasurer, minimum float32, icon bool, labels ...string) float32 {
	s := theme.Scaled
	width := s(minimum)
	if measure == nil {
		return width
	}
	padding := 2 * s(8)
	if icon {
		padding += s(16) + s(6)
	}
	for _, label := range labels {
		if metrics, err := measure.MeasureText(label, woxui.TextStyle{Size: s(woxcomponent.CompactButtonFontSize)}); err == nil {
			width = max(width, float32(math.Ceil(float64(metrics.Size.Width)))+padding)
		}
	}
	return width
}

// runtimeButton shares the label geometry used to reserve the action columns.
func runtimeButton(theme woxcomponent.ControlTheme, id, label string, icon *woxui.Image, width float32, disabled bool, onTap func()) woxwidget.Widget {
	s := theme.Scaled
	return woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: id, Label: label, Icon: icon, IconSize: s(16), IconGap: s(6), Width: width, Height: s(woxcomponent.SettingsControlHeight),
		Padding: woxwidget.Insets{Left: s(8), Right: s(8)}, Variant: woxcomponent.ButtonSecondary, Disabled: disabled, OnTap: onTap, Theme: theme,
	})
}

// runtimeStatusList keeps the restart column stable while the host is restarting.
func runtimeStatusList(props RuntimeSettingsProps, width float32, measure woxwidget.TextMeasurer) woxwidget.Widget {
	theme := props.Theme
	if len(props.Statuses) == 0 {
		message := props.Labels.Empty
		if props.Loading {
			message = ""
		}
		return woxwidget.TextBlock{Value: message, Width: width, MinLineHeight: theme.Scaled(28), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: theme.TextSecondary}
	}
	restartWidth := runtimeButtonWidth(theme, measure, 96, true, props.Labels.Restart, props.Labels.Restarting)
	rows := make([]woxwidget.Widget, 0, 2*len(props.Statuses)-1)
	for i, status := range props.Statuses {
		if i > 0 {
			rows = append(rows, woxwidget.Container{Width: width, Height: 1, Color: settingsColorAlpha(theme.ChromeText, 12)})
		}
		rows = append(rows, woxwidget.Keyed{Key: woxwidget.Key("runtime-row-" + status.Runtime), Child: runtimeStatusRow(props, status, width, restartWidth)})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows}
}

// runtimeStatusRow moves metadata below the path before a narrow pane crowds out the host name.
func runtimeStatusRow(props RuntimeSettingsProps, status RuntimeStatus, width, restartWidth float32) woxwidget.Widget {
	theme := props.Theme
	s := theme.Scaled
	gap := s(12)
	iconSize := s(24)
	small := woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}
	titleStyle := woxui.TextStyle{Size: s(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}
	var icon woxwidget.Widget = woxwidget.Text{Value: status.Mark, Style: small, Color: theme.Text}
	if status.Icon != nil {
		icon = woxwidget.Image{Source: status.Icon, Width: iconSize, Height: iconSize}
	}
	title := woxwidget.Wrap{Gap: s(8), RunGap: s(4), Children: []woxwidget.Widget{
		woxwidget.TextBlock{Value: status.DisplayName, ShrinkWrap: true, MinLineHeight: s(16), Style: titleStyle, Color: theme.Text},
	}}
	if status.Version != "" {
		title.Children = append(title.Children, woxwidget.TextBlock{Value: status.Version, ShrinkWrap: true, MinLineHeight: s(16), Style: small, Color: theme.TextSecondary})
	}
	identity := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(woxcomponent.SettingsDescriptionGap), Children: []woxwidget.Widget{title}}
	if status.Detail != "" && !status.Actionable {
		identity.Children = append(identity.Children, woxwidget.TextBlock{Value: status.Detail, MinLineHeight: s(16), Style: small, Color: theme.TextSecondary})
	}

	indicator := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: s(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Container{Width: s(8), Height: s(8), Radius: s(4), Color: status.StatusColor},
		woxwidget.Expanded{Child: woxwidget.TextBlock{Value: status.StatusLabel, MinLineHeight: s(16), Style: small, Color: theme.Text}},
	}}
	count := woxwidget.TextBlock{Value: status.PluginLabel, MinLineHeight: s(16), Style: small, Color: theme.TextSecondary}
	busy := props.Restarting || props.Refreshing || props.Editing || props.Saving
	var restart woxwidget.Widget = woxwidget.Container{Width: restartWidth}
	if status.OnRestart != nil {
		restart = runtimeButton(theme, "runtime-restart-"+status.Runtime, status.RestartLabel, status.RestartIcon, restartWidth, busy, status.OnRestart)
	}
	narrow := width < restartWidth+s(560)
	stackActions := width < restartWidth+s(280)
	if narrow {
		identity.Children = append(identity.Children, indicator, count)
	}
	line := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Align{Width: iconSize, Height: s(36), Horizontal: 0.5, Vertical: 0.5, Child: icon},
		woxwidget.Expanded{Child: identity},
	}}
	if !narrow {
		line.Children = append(line.Children,
			woxwidget.Container{Width: s(150), Child: indicator},
			woxwidget.Container{Width: s(124), Child: count})
	}
	if !stackActions && (!narrow || status.OnRestart != nil) {
		line.Children = append(line.Children, restart)
	}

	body := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(woxcomponent.SettingsContentGap), Children: []woxwidget.Widget{line}}
	if status.Actionable && status.Detail != "" {
		body.Children = append(body.Children, woxwidget.Container{Padding: woxwidget.Insets{Left: iconSize + gap}, Child: woxwidget.TextBlock{
			Value: status.Detail, MinLineHeight: s(18), Style: small, Color: theme.TextSecondary,
		}})
	}
	actions := woxwidget.Wrap{Gap: s(8), RunGap: s(8)}
	if stackActions && status.OnRestart != nil {
		actions.Children = append(actions.Children, restart)
	}
	if status.OnInstall != nil {
		actions.Children = append(actions.Children, runtimeButton(theme, "runtime-install-"+status.Runtime, status.InstallLabel, status.InstallIcon, 0, busy, status.OnInstall))
	}
	if status.OnRefresh != nil {
		actions.Children = append(actions.Children, runtimeButton(theme, "runtime-refresh-"+status.Runtime, status.RefreshLabel, status.RefreshIcon, 0, busy, status.OnRefresh))
	}
	if len(actions.Children) > 0 {
		body.Children = append(body.Children, woxwidget.Container{Padding: woxwidget.Insets{Left: iconSize + gap}, Child: actions})
	}
	return woxwidget.Container{Width: width, Padding: woxwidget.Insets{Top: s(14), Bottom: s(14), Left: woxcomponent.SettingsFieldInset, Right: woxcomponent.SettingsFieldInset}, Child: body}
}

// runtimeExecutableSettingRow gives the editor a full line when the translated actions would crowd it.
func runtimeExecutableSettingRow(props RuntimeSettingsProps, row RuntimeSettingRow, width float32, measure woxwidget.TextMeasurer) woxwidget.Widget {
	theme := props.Theme
	s := theme.Scaled
	labelWidth := s(272)
	browseWidth := runtimeButtonWidth(theme, measure, 96, true, props.Labels.Browse)
	clearWidth := runtimeButtonWidth(theme, measure, 68, false, props.Labels.Clear)
	gap := s(woxcomponent.SettingsContentGap)
	buttonWidth := browseWidth + clearWidth + gap
	controlWidth := woxcomponent.SettingsFieldColumnsWidth(width) - labelWidth
	stacked := controlWidth < buttonWidth+gap+s(160)
	if stacked {
		controlWidth = width - 2*woxcomponent.SettingsFieldInset
	}
	inputWidth := controlWidth - buttonWidth - gap
	wrapButtons := inputWidth < s(120)
	if wrapButtons {
		inputWidth = controlWidth
	}
	input := woxcomponent.WoxSettingTextField(woxcomponent.TextFieldProps{
		ID: row.ID + "-input", Label: row.Title, Hint: row.Placeholder, Width: inputWidth, Height: s(woxcomponent.SettingsControlHeight),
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
	browse := runtimeButton(theme, row.ID+"-browse", props.Labels.Browse, props.BrowseIcon, browseWidth, row.Disabled, row.OnBrowse)
	clear := runtimeButton(theme, row.ID+"-clear", props.Labels.Clear, nil, clearWidth, row.Disabled || strings.TrimSpace(row.State.Text) == "", row.OnClear)
	controls := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{input, browse, clear}}
	if wrapButtons {
		controls = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: gap, Children: []woxwidget.Widget{input, woxwidget.Wrap{Gap: gap, RunGap: gap, Children: []woxwidget.Widget{browse, clear}}}}
	}
	var field woxwidget.Widget
	if stacked {
		labels := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(woxcomponent.SettingsDescriptionGap), Children: []woxwidget.Widget{
			woxwidget.TextBlock{Value: row.Title, MinLineHeight: s(16), Style: woxui.TextStyle{Size: s(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: theme.Text},
			woxwidget.TextBlock{Value: row.Description, MinLineHeight: s(16), Style: woxui.TextStyle{Size: s(woxcomponent.SettingsHelpFontSize)}, Color: theme.TextSecondary},
		}}
		field = woxwidget.Container{Width: width, Padding: woxcomponent.SettingsFieldPadding(theme), Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: gap, Children: []woxwidget.Widget{labels, controls}}}
	} else {
		field = woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{Label: row.Title, Description: row.Description, Width: width, LabelWidth: labelWidth, Child: controls, Theme: theme})
	}
	target := woxcomponent.WoxSettingTarget(woxcomponent.SettingTargetProps{Width: width, Highlighted: row.Highlighted, Child: field, Theme: theme})
	return woxwidget.Gesture{ID: row.ID, OnHover: func(inside bool) {
		if inside && row.OnHover != nil {
			row.OnHover()
		}
	}, Child: target}
}
