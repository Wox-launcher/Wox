package view

import (
	"math"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// PrivacyPluginIconSize keeps the requested raster resolution in sync with the list artwork.
const PrivacyPluginIconSize = float32(24)

// PrivacyGrantPreviewLimit applies independently to each plugin and permission category.
const PrivacyGrantPreviewLimit = 3

const privacyActionInset = float32(8)

// PrivacyPermissionEntry describes one granted host or filesystem path under a plugin group.
type PrivacyPermissionEntry struct {
	ID            string
	Target        string
	AccessTag     string
	AccessWarning bool
	RevokeLabel   string
	OnRevoke      func()
}

// PrivacyPermissionPluginGroup groups runtime grants belonging to the same plugin.
type PrivacyPermissionPluginGroup struct {
	ID             string
	PluginName     string
	PluginIcon     *woxui.Image
	FallbackColor  woxui.Color
	RevokeAllLabel string
	ShowAllLabel   string
	ShowLessLabel  string
	OnRevokeAll    func()
	OnOpenPlugin   func()
	Entries        []PrivacyPermissionEntry
}

// PrivacyUnsandboxedPluginRow describes one installed third-party plugin running outside the Wox sandbox.
type PrivacyUnsandboxedPluginRow struct {
	ID               string
	PluginName       string
	PluginIcon       *woxui.Image
	FallbackColor    woxui.Color
	BackgroundTag    string
	RuntimeLabel     string
	ActionLabel      string
	OnOpenPlugin     func()
	UninstallLabel   string
	UninstallEnabled bool
	UninstallArmed   bool
	OnUninstall      func()
}

// PrivacySettingsProps contains the immutable state and actions rendered by the privacy page.
type PrivacySettingsProps struct {
	Width                  float32
	Height                 float32
	Theme                  woxcomponent.ControlTheme
	Title                  string
	Description            string
	PrivateModeTitle       string
	PrivateModeDescription string
	PrivateModeEnabled     bool
	OfflineTitle           string
	OfflineDescription     string
	OfflineEnabled         bool
	OfflineReason          string
	OnToggleOffline        func()
	TelemetryTitle         string
	TelemetryDescription   string
	TelemetryEnabled       bool
	ViewSampleLabel        string
	Error                  string
	OnTogglePrivateMode    func()
	OnToggleTelemetry      func()
	OnViewSample           func()

	PermissionsSectionTitle       string
	PermissionsSectionDescription string
	PermissionsEmptyText          string
	NetworkGrantsTitle            string
	NetworkGrants                 []PrivacyPermissionPluginGroup
	FilesystemGrantsTitle         string
	FilesystemGrants              []PrivacyPermissionPluginGroup
	UnsandboxedSectionTitle       string
	UnsandboxedSectionDescription string
	UnsandboxedEmptyText          string
	UnsandboxedPlugins            []PrivacyUnsandboxedPluginRow
	ConfirmUninstallLabel         string
	UnsandboxedToggleLabel        string
	OnToggleUnsandboxedExpanded   func()
}

// PrivacySettingsView builds the privacy page without depending on launcher controller state.
func PrivacySettingsView(props PrivacySettingsProps) woxwidget.Widget {
	contentWidth := SettingsPageContentWidth(props.Width)
	telemetryControls := woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: props.Theme.Scaled(woxcomponent.SettingsContentGap),
		MainAxisAlignment: woxwidget.MainAxisEnd, CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: []woxwidget.Widget{
			woxwidget.Flexible{Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID: "privacy-view-sample", Label: props.ViewSampleLabel, FontSize: woxcomponent.SettingsHelpFontSize, Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight),
				Variant: woxcomponent.ButtonText, OnTap: props.OnViewSample, Theme: props.Theme,
			})},
			woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
				ID: "privacy-telemetry-switch", Label: props.TelemetryTitle, Value: props.TelemetryEnabled && !props.OfflineEnabled, Disabled: props.OfflineEnabled,
				OnChange: func(bool) {
					if props.OnToggleTelemetry != nil {
						props.OnToggleTelemetry()
					}
				}, Theme: props.Theme,
			}),
		},
	}
	telemetryDescription := props.TelemetryDescription
	if props.OfflineEnabled {
		telemetryDescription += "\n" + props.OfflineReason
	}
	children := []woxwidget.Widget{
		woxcomponent.WoxPageHeader(woxcomponent.PageHeaderProps{
			Title: props.Title, Description: props.Description, Width: contentWidth, Theme: props.Theme,
		}),
		privacySettingField(props, props.PrivateModeTitle, props.PrivateModeDescription, woxcomponent.SettingsSwitchWidth, woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
			ID: "privacy-mode-switch", Label: props.PrivateModeTitle, Value: props.PrivateModeEnabled, Theme: props.Theme,
			OnChange: func(bool) {
				if props.OnTogglePrivateMode != nil {
					props.OnTogglePrivateMode()
				}
			},
		})),
		privacySettingField(props, props.OfflineTitle, props.OfflineDescription, woxcomponent.SettingsSwitchWidth, woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
			ID: "privacy-offline-switch", Label: props.OfflineTitle, Value: props.OfflineEnabled, Theme: props.Theme,
			OnChange: func(bool) {
				if props.OnToggleOffline != nil {
					props.OnToggleOffline()
				}
			},
		})),
		privacySettingField(props, props.TelemetryTitle, telemetryDescription, props.Theme.Scaled(220), telemetryControls),
	}
	if props.PermissionsSectionTitle != "" {
		children = append(children, privacyPluginPermissionsSection(props, contentWidth))
	}
	if props.UnsandboxedSectionTitle != "" {
		children = append(children, privacyUnsandboxedSection(props, contentWidth))
	}
	if props.Error != "" {
		children = append(children, woxwidget.TextBlock{
			Value: props.Error, Width: contentWidth, MaxLines: 2,
			Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, MinLineHeight: props.Theme.Scaled(16), Color: props.Theme.Error,
		})
	}
	return SettingsPage(SettingsPageProps{
		ID: "privacy-settings-scroll", Width: props.Width, Height: props.Height, Theme: props.Theme, Children: children,
	})
}

// privacyPluginPermissionsSection keeps the short explanation inline and separates independent grant lists.
func privacyPluginPermissionsSection(props PrivacySettingsProps, width float32) woxwidget.Widget {
	theme := props.Theme
	children := []woxwidget.Widget{
		woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{
			Label: props.PermissionsSectionTitle, Description: props.PermissionsSectionDescription, Width: width, Theme: theme,
		}),
	}
	lists := []woxwidget.Widget{}
	if len(props.NetworkGrants) > 0 {
		lists = append(lists, privacyGrantGroup(props.NetworkGrantsTitle, props.NetworkGrants, width, theme))
	}
	if len(props.FilesystemGrants) > 0 {
		lists = append(lists, privacyGrantGroup(props.FilesystemGrantsTitle, props.FilesystemGrants, width, theme))
	}
	if len(lists) > 0 {
		children = append(children, woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(woxcomponent.SettingsBlockGap), Children: lists})
	} else if props.PermissionsEmptyText != "" {
		children = append(children, privacyHelp(props.PermissionsEmptyText, theme))
	}
	return woxwidget.Container{
		Width: width, Padding: woxwidget.Insets{Bottom: theme.Scaled(woxcomponent.SettingsSectionGap)},
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children},
	}
}

func privacyHelp(text string, theme woxcomponent.ControlTheme) woxwidget.TextBlock {
	return woxwidget.TextBlock{Value: text, MinLineHeight: theme.Scaled(18),
		Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: theme.TextSecondary}
}

// privacyPluginList draws one frame and a single divider between adjacent plugin rows.
func privacyPluginList(rows []woxwidget.Widget, width float32, theme woxcomponent.ControlTheme) woxwidget.Container {
	border := privacyBorderColor(theme)
	children := make([]woxwidget.Widget, 0, 2*len(rows))
	for i, row := range rows {
		if i > 0 {
			children = append(children, woxwidget.Container{Width: width, Height: 1, Color: border})
		}
		children = append(children, row)
	}
	return woxwidget.Container{
		Width: width, Radius: theme.Scaled(8), Color: theme.InputBackground, BorderColor: border, BorderWidth: 1,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children},
	}
}

// privacyGrantGroup keeps the category title closer to its list than to the previous category.
func privacyGrantGroup(title string, groups []PrivacyPermissionPluginGroup, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	rows := make([]woxwidget.Widget, 0, len(groups))
	for _, group := range groups {
		rows = append(rows, privacyPluginGrantBlock(group, width, theme))
	}
	card := privacyPluginList(rows, width, theme)
	if title == "" {
		return card
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(woxcomponent.SettingsContentGap), Children: []woxwidget.Widget{
		privacyLabel(title, theme), card,
	}}
}

func privacyLabel(text string, theme woxcomponent.ControlTheme) woxwidget.TextBlock {
	return woxwidget.TextBlock{Value: text, MinLineHeight: theme.Scaled(18),
		Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: theme.Text}
}

// privacyListAction keeps the compact hit area independent of the row's surrounding whitespace.
func privacyListAction(props woxcomponent.ButtonProps) woxwidget.Widget {
	props.Height = props.Theme.Scaled(woxcomponent.SettingsCompactControlHeight)
	props.Variant = woxcomponent.ButtonText
	props.FontSize = woxcomponent.CompactButtonFontSize
	props.Padding = woxwidget.Insets{Left: props.Theme.Scaled(privacyActionInset), Right: props.Theme.Scaled(privacyActionInset)}
	return woxcomponent.WoxButton(props)
}

// privacyGrantIdentity limits the link to the artwork and wrapping name, leaving empty header space inert.
func privacyGrantIdentity(group PrivacyPermissionPluginGroup, theme woxcomponent.ControlTheme) woxwidget.Widget {
	s := theme.Scaled
	gap := s(woxcomponent.SettingsContentGap)
	iconSize := s(PrivacyPluginIconSize)
	name := privacyLabel(group.PluginName, theme)
	name.ShrinkWrap = true
	var identity woxwidget.Widget = woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: []woxwidget.Widget{
			pluginCatalogIcon(group.PluginIcon, iconSize, group.FallbackColor, theme),
			woxwidget.LayoutBuilder{Build: func(size woxui.Size) woxwidget.Widget {
				return woxwidget.Constrained{MaxWidth: max(1, size.Width-iconSize-gap), Child: name}
			}},
		},
	}
	if group.OnOpenPlugin == nil {
		return identity
	}
	id := group.ID + "-open"
	key := woxwidget.Key(id)
	return woxwidget.Semantics{
		Key: key, AutomationID: id, Label: group.PluginName, Role: woxui.AccessibilityRoleLink,
		Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
		Child: woxwidget.Focusable{
			Key: key, FocusRingColor: theme.Focus, FocusRingRadius: s(4),
			OnKey: func(event woxui.KeyEvent) bool {
				if event.Key != woxui.KeyEnter && event.Key != woxui.KeySpace {
					return false
				}
				if event.Down {
					group.OnOpenPlugin()
				}
				return true
			},
			Child: woxwidget.Gesture{ID: id, Cursor: woxui.PointerCursorHand, OnTap: group.OnOpenPlugin, Child: identity},
		},
	}
}

// privacyPluginGrantBlock aligns each target with the plugin name and keeps the entire path readable.
func privacyPluginGrantBlock(group PrivacyPermissionPluginGroup, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	s := theme.Scaled
	gap := s(woxcomponent.SettingsContentGap)
	iconSize := s(PrivacyPluginIconSize)
	identity := privacyGrantIdentity(group, theme)
	header := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Children: []woxwidget.Widget{identity}}},
	}}
	if len(group.Entries) > 1 && group.RevokeAllLabel != "" && group.OnRevokeAll != nil {
		header.Children = append(header.Children, privacyListAction(woxcomponent.ButtonProps{
			ID: group.ID + "-revoke-all", Label: group.RevokeAllLabel, Theme: theme, OnTap: group.OnRevokeAll,
		}))
	}
	inset := s(12)
	indent := iconSize + gap
	entryWidth := max(0, width-2*inset-indent)
	var entries woxwidget.Widget
	if len(group.Entries) > PrivacyGrantPreviewLimit && group.ShowAllLabel != "" && group.ShowLessLabel != "" {
		entries = woxwidget.Stateful{
			Key: woxwidget.Key(group.ID + "-entries"), Type: (*privacyGrantListState)(nil),
			Widget:      privacyGrantListProps{group: group, width: entryWidth, theme: theme},
			CreateState: func() woxwidget.State { return &privacyGrantListState{} },
		}
	} else {
		entries = privacyGrantRows(group.Entries, entryWidth, theme)
	}
	return woxwidget.Container{
		Padding: woxwidget.Insets{Left: inset, Right: inset, Top: gap, Bottom: gap},
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(woxcomponent.SettingsDescriptionGap), Children: []woxwidget.Widget{
			header, woxwidget.Container{Padding: woxwidget.Insets{Left: indent}, Child: entries},
		}},
	}
}

type privacyGrantListProps struct {
	group PrivacyPermissionPluginGroup
	width float32
	theme woxcomponent.ControlTheme
}

// Expansion belongs to the mounted plugin group and resets when its list no longer needs a toggle.
type privacyGrantListState struct{ expanded bool }

func (*privacyGrantListState) InitState(woxwidget.StateContext, any)            {}
func (*privacyGrantListState) DidUpdateWidget(woxwidget.StateContext, any, any) {}
func (*privacyGrantListState) Dispose()                                         {}

// Build only creates actionable rows for visible grants so keyboard traversal skips hidden entries.
func (s *privacyGrantListState) Build(ctx woxwidget.StateContext, value any) woxwidget.Widget {
	p := value.(privacyGrantListProps)
	items, label := p.group.Entries, p.group.ShowLessLabel
	if !s.expanded {
		items, label = items[:PrivacyGrantPreviewLimit], p.group.ShowAllLabel
	}
	rows := privacyGrantRows(items, p.width, p.theme)
	toggle := woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: p.group.ID + "-toggle", Label: label, Theme: p.theme, Variant: woxcomponent.ButtonText,
		Height: p.theme.Scaled(woxcomponent.SettingsCompactControlHeight), FontSize: woxcomponent.SettingsSecondaryFontSize,
		Padding: woxwidget.Insets{Right: p.theme.Scaled(privacyActionInset)},
		OnTap:   func() { ctx.SetState(func() { s.expanded = !s.expanded }) },
	})
	rows.Children = append(rows.Children, toggle)
	return rows
}

// privacyGrantRows keeps domains and paths secondary to the plugin identity.
func privacyGrantRows(items []PrivacyPermissionEntry, width float32, theme woxcomponent.ControlTheme) woxwidget.Flex {
	s := theme.Scaled
	entries := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(woxcomponent.SettingsDescriptionGap)}
	for _, entry := range items {
		var actions []woxwidget.Widget
		if entry.AccessTag != "" {
			tagTheme := theme
			tagTheme.Text = theme.TextSecondary
			if entry.AccessWarning {
				tagTheme.Text = theme.Warning
			}
			actions = append(actions, woxcomponent.WoxTag(entry.AccessTag, tagTheme.Text, tagTheme))
		}
		if entry.RevokeLabel != "" && entry.OnRevoke != nil {
			quiet := theme
			quiet.Text = theme.TextSecondary
			actions = append(actions, privacyListAction(woxcomponent.ButtonProps{
				ID: entry.ID + "-revoke", Label: entry.RevokeLabel, Theme: quiet, OnTap: entry.OnRevoke,
			}))
		}
		stack := entry.AccessTag != "" && width < s(360)
		entries.Children = append(entries.Children, privacyActionRow(privacyHelp(entry.Target, theme), actions, stack, theme))
	}
	return entries
}

// privacyActionRow lets long translations wrap below the content instead of displacing it offscreen.
func privacyActionRow(lead woxwidget.Widget, actions []woxwidget.Widget, stack bool, theme woxcomponent.ControlTheme) woxwidget.Flex {
	gap := theme.Scaled(woxcomponent.SettingsContentGap)
	if stack && len(actions) > 0 {
		return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(woxcomponent.SettingsDescriptionGap), Children: []woxwidget.Widget{
			lead,
			woxwidget.Flex{Axis: woxwidget.Horizontal, MainAxisAlignment: woxwidget.MainAxisEnd, Children: []woxwidget.Widget{
				woxwidget.Wrap{Gap: gap, RunGap: gap, Children: actions},
			}},
		}}
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: append([]woxwidget.Widget{woxwidget.Expanded{Child: lead}}, actions...)}
}

// privacyUnsandboxedSection keeps the full sandbox warning above the plugin list.
func privacyUnsandboxedSection(props PrivacySettingsProps, width float32) woxwidget.Widget {
	theme := props.Theme
	children := []woxwidget.Widget{
		woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{
			Label: props.UnsandboxedSectionTitle, Width: width, Theme: theme,
		}),
	}
	content := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(woxcomponent.SettingsContentGap)}
	if props.UnsandboxedSectionDescription != "" {
		content.Children = append(content.Children, privacyHelp(props.UnsandboxedSectionDescription, theme))
	}
	if len(props.UnsandboxedPlugins) == 0 {
		if props.UnsandboxedEmptyText != "" {
			content.Children = append(content.Children, privacyHelp(props.UnsandboxedEmptyText, theme))
		}
	} else {
		content.Children = append(content.Children, woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
			return privacyUnsandboxedList(props, width, measure)
		}})
		if props.UnsandboxedToggleLabel != "" && props.OnToggleUnsandboxedExpanded != nil {
			content.Children = append(content.Children, privacyListAction(woxcomponent.ButtonProps{
				ID: "privacy-unsandboxed-toggle", Label: props.UnsandboxedToggleLabel, Theme: theme, OnTap: props.OnToggleUnsandboxedExpanded,
			}))
		}
	}
	return woxwidget.Container{Width: width, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: append(children, content)}}
}

// privacyUnsandboxedList reserves the widest localized uninstall state before laying out any row.
func privacyUnsandboxedList(props PrivacySettingsProps, width float32, measure woxwidget.TextMeasurer) woxwidget.Widget {
	theme := props.Theme
	s := theme.Scaled
	gap := s(woxcomponent.SettingsContentGap)
	inset := s(12)
	innerWidth := max(0, width-2*inset)
	actionWidth := func(label string) float32 {
		size := s(woxcomponent.CompactButtonFontSize)
		if measure != nil {
			if metrics, err := measure.MeasureText(label, woxui.TextStyle{Size: size}); err == nil {
				return float32(math.Ceil(float64(metrics.Size.Width))) + 2*s(privacyActionInset)
			}
		}
		return settingsChoiceEstimateTextWidth(label, size) + 2*s(privacyActionInset)
	}
	uninstallWidth := actionWidth(props.ConfirmUninstallLabel)
	for _, row := range props.UnsandboxedPlugins {
		uninstallWidth = max(uninstallWidth, actionWidth(row.UninstallLabel))
	}
	rows := make([]woxwidget.Widget, 0, len(props.UnsandboxedPlugins))
	for _, row := range props.UnsandboxedPlugins {
		labels := woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{privacyLabel(row.PluginName, theme)}}
		if row.RuntimeLabel != "" {
			labels.Children = append(labels.Children, privacyHelp(row.RuntimeLabel, theme))
		}
		identity := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			pluginCatalogIcon(row.PluginIcon, s(PrivacyPluginIconSize), row.FallbackColor, theme),
			woxwidget.Expanded{Child: labels},
		}}
		var actions []woxwidget.Widget
		var actionsWidth float32
		if row.BackgroundTag != "" {
			tagTheme := theme
			tagTheme.Text = theme.Warning
			tag := woxcomponent.WoxTag(row.BackgroundTag, theme.Warning, tagTheme)
			actions = append(actions, tag)
			if measure != nil {
				actionsWidth += woxwidget.MeasureStateless(measure, tag, innerWidth).Width + gap
			} else {
				actionsWidth += actionWidth(row.BackgroundTag) + gap
			}
		}
		if row.ActionLabel != "" && row.OnOpenPlugin != nil {
			actions = append(actions, privacyListAction(woxcomponent.ButtonProps{
				ID: row.ID + "-open", Label: row.ActionLabel, Theme: theme, OnTap: row.OnOpenPlugin,
			}))
			actionsWidth += actionWidth(row.ActionLabel) + gap
		}
		if row.UninstallLabel != "" && row.OnUninstall != nil {
			btnTheme := theme
			if row.UninstallArmed {
				btnTheme.Text = theme.Error
			}
			actions = append(actions, privacyListAction(woxcomponent.ButtonProps{
				ID: row.ID + "-uninstall", Label: row.UninstallLabel, Width: uninstallWidth, Disabled: !row.UninstallEnabled,
				Theme: btnTheme, OnTap: row.OnUninstall,
			}))
			actionsWidth += uninstallWidth + gap
		}
		rows = append(rows, woxwidget.Container{
			Padding: woxwidget.Insets{Left: inset, Right: inset, Top: gap, Bottom: gap},
			Child:   privacyActionRow(identity, actions, innerWidth-actionsWidth < s(160), theme),
		})
	}
	return privacyPluginList(rows, width, theme)
}

func privacyBorderColor(theme woxcomponent.ControlTheme) woxui.Color {
	border := theme.Border
	border.A /= 2
	return border
}

// privacySettingField stacks controls on narrow pages and lets translated help determine row height.
func privacySettingField(props PrivacySettingsProps, title, description string, controlWidth float32, control woxwidget.Widget) woxwidget.Widget {
	width := SettingsPageContentWidth(props.Width)
	if width < props.Theme.Scaled(600) {
		return woxwidget.Container{
			Width: width, Padding: woxcomponent.SettingsFieldPadding(props.Theme),
			Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: props.Theme.Scaled(woxcomponent.SettingsDescriptionGap), Children: []woxwidget.Widget{
				privacyLabel(title, props.Theme), privacyHelp(description, props.Theme),
				woxwidget.Align{Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Horizontal: 1, Vertical: 0.5, Child: control},
			}},
		}
	}
	availableWidth := woxcomponent.SettingsFieldColumnsWidth(width)
	labelWidth := min(props.Theme.Scaled(woxcomponent.SettingsPageFormMaxWidth), availableWidth-controlWidth)
	return woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
		Label: title, Description: description, Width: width, LabelWidth: labelWidth, Theme: props.Theme,
		Child: woxwidget.Align{Width: availableWidth - labelWidth, Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Horizontal: 1, Vertical: .5, Child: control},
	})
}

// PrivacySampleDialogProps contains the translated copy and actions for the telemetry sample dialog.
type PrivacySampleDialogProps struct {
	Width        float32
	Height       float32
	Theme        woxcomponent.ControlTheme
	Title        string
	Sample       string
	CopyLabel    string
	ConfirmLabel string
	Error        string
	OnCopy       func()
	OnClose      func()
}

// PrivacySampleDialog builds the modal payload preview used by the privacy page.
func PrivacySampleDialog(props PrivacySampleDialogProps) woxwidget.Widget {
	dialogWidth := max(float32(0), min(float32(500), props.Width-40))
	dialogHeight := max(float32(0), min(float32(370), props.Height-40))
	innerWidth := max(float32(0), dialogWidth-40)
	innerHeight := max(float32(0), dialogHeight-40)
	fixedHeight := float32(96)
	if props.Error != "" {
		fixedHeight = 128
	}
	sampleHeight := max(float32(100), innerHeight-fixedHeight)
	children := []woxwidget.Widget{
		woxwidget.Container{Width: innerWidth, Height: 28, Child: woxwidget.Text{
			Value: props.Title, Style: woxui.TextStyle{Size: props.Theme.Scaled(16), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text,
		}},
		woxwidget.Container{Width: innerWidth, Height: sampleHeight, Radius: 8, Color: privacyColorAlpha(props.Theme.Text, 13), BorderColor: props.Theme.Border, BorderWidth: 1, Padding: woxwidget.UniformInsets(12), Child: woxwidget.TextBlock{
			Value: props.Sample, Width: max(float32(0), innerWidth-24), Height: max(float32(0), sampleHeight-24),
			Style: woxui.TextStyle{Size: props.Theme.Scaled(12)}, MinLineHeight: props.Theme.Scaled(18), Color: props.Theme.Text,
		}},
	}
	if props.Error != "" {
		children = append(children, woxwidget.TextBlock{
			Value: props.Error, Width: innerWidth, MinLineHeight: props.Theme.Scaled(20), MaxLines: 1,
			Style: woxui.TextStyle{Size: props.Theme.Scaled(11)}, Color: props.Theme.Error,
		})
	}
	children = append(children, settingsDialogActions(innerWidth, props.Theme,
		settingsDialogAction{ID: "privacy-sample-copy", Label: props.CopyLabel, OnTap: props.OnCopy},
		settingsDialogAction{ID: "privacy-sample-close", Label: props.ConfirmLabel, OnTap: props.OnClose},
	))
	return woxcomponent.WoxDialog(woxcomponent.DialogProps{
		ID: "privacy-sample-dialog", Label: props.Title, Width: dialogWidth, Height: dialogHeight,
		OverlayWidth: props.Width, OverlayHeight: props.Height, BackdropID: "privacy-sample-backdrop", BackdropColor: woxui.Color{R: 0, G: 0, B: 0, A: 112},
		Padding: woxwidget.UniformInsets(20), OnEscape: props.OnClose, Theme: props.Theme,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 12, Children: children},
	})
}

func privacyColorAlpha(color woxui.Color, alpha uint8) woxui.Color {
	color.A = alpha
	return color
}
