package view

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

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
	UnsandboxedToggleLabel        string
	OnToggleUnsandboxedExpanded   func()
}

// PrivacySettingsView builds the privacy page without depending on launcher controller state.
func PrivacySettingsView(props PrivacySettingsProps) woxwidget.Widget {
	contentWidth := SettingsPageContentWidth(props.Width)
	telemetryControls := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "privacy-view-sample", Label: props.ViewSampleLabel, FontSize: 12,
			Variant: woxcomponent.ButtonText, OnTap: props.OnViewSample, Theme: props.Theme,
		}),
		woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
			ID: "privacy-telemetry-switch", Label: props.TelemetryTitle, Value: props.TelemetryEnabled && !props.OfflineEnabled, Disabled: props.OfflineEnabled,
			OnChange: func(bool) {
				if props.OnToggleTelemetry != nil {
					props.OnToggleTelemetry()
				}
			}, Theme: props.Theme,
		}),
	}}
	telemetryDescription := props.TelemetryDescription
	if props.OfflineEnabled {
		telemetryDescription += "\n" + props.OfflineReason
	}
	children := []woxwidget.Widget{
		woxcomponent.WoxPageHeader(woxcomponent.PageHeaderProps{
			Title: props.Title, Description: props.Description, Width: contentWidth, Theme: props.Theme,
		}),
		privacySettingField(props, props.PrivateModeTitle, props.PrivateModeDescription, woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
			ID: "privacy-mode-switch", Label: props.PrivateModeTitle, Value: props.PrivateModeEnabled, Theme: props.Theme,
			OnChange: func(bool) {
				if props.OnTogglePrivateMode != nil {
					props.OnTogglePrivateMode()
				}
			},
		})),
		privacySettingField(props, props.OfflineTitle, props.OfflineDescription, woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
			ID: "privacy-offline-switch", Label: props.OfflineTitle, Value: props.OfflineEnabled, Theme: props.Theme,
			OnChange: func(bool) {
				if props.OnToggleOffline != nil {
					props.OnToggleOffline()
				}
			},
		})),
		privacySettingField(props, props.TelemetryTitle, telemetryDescription, telemetryControls),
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
	return woxwidget.Container{
		Width: props.Width, Height: props.Height, Padding: woxwidget.Insets{Left: 40, Top: 34, Right: 40, Bottom: 28},
		Child: woxwidget.ScrollView{Key: "privacy-settings-scroll", ID: "privacy-settings-scroll", Width: contentWidth, Height: max(float32(0), props.Height-62), Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children}},
	}
}

func privacyPluginPermissionsSection(props PrivacySettingsProps, width float32) woxwidget.Widget {
	theme := props.Theme
	hasGrants := len(props.NetworkGrants) > 0 || len(props.FilesystemGrants) > 0
	children := []woxwidget.Widget{
		woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{
			Label: props.PermissionsSectionTitle,
			Width: width,
			Theme: theme,
		}),
	}
	if props.PermissionsSectionDescription != "" {
		children = append(children, woxwidget.TextBlock{
			Value:         props.PermissionsSectionDescription,
			Width:         width,
			MinLineHeight: theme.Scaled(18),
			Style:         woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)},
			Color:         theme.TextSecondary,
		})
	}
	if !hasGrants {
		if props.PermissionsEmptyText != "" {
			children = append(children, woxwidget.TextBlock{
				Value:         props.PermissionsEmptyText,
				Width:         width,
				MinLineHeight: theme.Scaled(18),
				Style:         woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)},
				Color:         theme.TextSecondary,
			})
		}
	} else {
		if len(props.NetworkGrants) > 0 {
			children = append(children, privacyGrantGroup(props.NetworkGrantsTitle, props.NetworkGrants, width, theme))
		}
		if len(props.FilesystemGrants) > 0 {
			children = append(children, privacyGrantGroup(props.FilesystemGrantsTitle, props.FilesystemGrants, width, theme))
		}
	}
	return woxwidget.Container{
		Width:   width,
		Padding: woxwidget.Insets{Bottom: theme.Scaled(24)},
		Child:   woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 10, Children: children},
	}
}

func privacyGrantGroup(title string, groups []PrivacyPermissionPluginGroup, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	border := privacyBorderColor(theme)
	cardChildren := make([]woxwidget.Widget, 0, len(groups)*2)
	innerWidth := max(float32(0), width-24)
	for i, group := range groups {
		if i > 0 {
			cardChildren = append(cardChildren, woxwidget.Container{Width: width, Height: 1, Color: border})
		}
		cardChildren = append(cardChildren, privacyPluginGrantBlock(group, innerWidth, theme))
	}
	card := woxwidget.Container{
		Width:       width,
		Radius:      8,
		Color:       theme.InputBackground,
		BorderColor: border,
		BorderWidth: 1,
		Child:       woxwidget.Flex{Axis: woxwidget.Vertical, Children: cardChildren},
	}
	if title == "" {
		return card
	}
	return woxwidget.Flex{
		Axis: woxwidget.Vertical,
		Gap:  6,
		Children: []woxwidget.Widget{
			woxwidget.TextBlock{
				Value:         title,
				Width:         width,
				MinLineHeight: theme.Scaled(18),
				Style:         woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize), Weight: woxui.FontWeightSemibold},
				Color:         theme.Text,
			},
			card,
		},
	}
}

func privacyPluginGrantBlock(group PrivacyPermissionPluginGroup, innerWidth float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	iconSize := theme.Scaled(20)
	pluginIdentity := woxwidget.Flex{
		Axis:               woxwidget.Horizontal,
		Gap:                8,
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: []woxwidget.Widget{
			privacyPluginIcon(group.PluginIcon, group.FallbackColor, iconSize),
			woxwidget.Text{
				Value: group.PluginName,
				Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
				Color: theme.Text,
			},
		},
	}
	var headerLead woxwidget.Widget = pluginIdentity
	if group.OnOpenPlugin != nil {
		headerLead = woxwidget.Gesture{
			ID:    group.ID + "-open",
			OnTap: group.OnOpenPlugin,
			Child: pluginIdentity,
		}
	}
	headerChildren := []woxwidget.Widget{
		woxwidget.Expanded{Child: woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children:           []woxwidget.Widget{headerLead},
		}},
	}
	if len(group.Entries) > 1 && group.RevokeAllLabel != "" && group.OnRevokeAll != nil {
		headerChildren = append(headerChildren, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID:             group.ID + "-revoke-all",
			Label:          group.RevokeAllLabel,
			Variant:        woxcomponent.ButtonText,
			IntrinsicWidth: true,
			Height:         theme.Scaled(24),
			FontSize:       woxcomponent.CompactButtonFontSize,
			Theme:          theme,
			OnTap:          group.OnRevokeAll,
		}))
	}
	entryRows := make([]woxwidget.Widget, 0, len(group.Entries))
	for _, entry := range group.Entries {
		rowChildren := []woxwidget.Widget{
			woxwidget.Expanded{Child: woxwidget.TextBlock{
				Value:         entry.Target,
				MinLineHeight: theme.Scaled(18),
				Style:         woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)},
				Color:         theme.TextSecondary,
			}},
		}
		if entry.AccessTag != "" {
			tagColor := theme.TextSecondary
			if entry.AccessWarning {
				tagColor = theme.Warning
			}
			tagTheme := theme
			tagTheme.Text = tagColor
			rowChildren = append(rowChildren, woxcomponent.WoxTag(entry.AccessTag, tagColor, tagTheme))
		}
		if entry.RevokeLabel != "" && entry.OnRevoke != nil {
			rowChildren = append(rowChildren, woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID:             entry.ID + "-revoke",
				Label:          entry.RevokeLabel,
				Variant:        woxcomponent.ButtonText,
				IntrinsicWidth: true,
				Height:         theme.Scaled(24),
				FontSize:       woxcomponent.CompactButtonFontSize,
				Theme:          theme,
				OnTap:          entry.OnRevoke,
			}))
		}
		entryRows = append(entryRows, woxwidget.Container{
			Padding: woxwidget.Insets{Top: 2, Bottom: 2},
			Child: woxwidget.Flex{
				Axis:               woxwidget.Horizontal,
				Gap:                8,
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children:           rowChildren,
			},
		})
	}
	return woxwidget.Container{
		Padding: woxwidget.Insets{Left: 12, Right: 12, Top: 10, Bottom: 10},
		Child: woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Gap:  6,
			Children: []woxwidget.Widget{
				woxwidget.Flex{
					Axis:               woxwidget.Horizontal,
					Gap:                8,
					CrossAxisAlignment: woxwidget.CrossAxisCenter,
					Children:           headerChildren,
				},
				woxwidget.Container{
					Padding: woxwidget.Insets{Left: iconSize + 8},
					Child:   woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 2, Children: entryRows},
				},
			},
		},
	}
}

func privacyUnsandboxedSection(props PrivacySettingsProps, width float32) woxwidget.Widget {
	theme := props.Theme
	children := []woxwidget.Widget{
		woxcomponent.WoxSectionHeader(woxcomponent.SectionHeaderProps{
			Label: props.UnsandboxedSectionTitle,
			Width: width,
			Theme: theme,
		}),
	}
	if props.UnsandboxedSectionDescription != "" {
		children = append(children, woxwidget.TextBlock{
			Value:         props.UnsandboxedSectionDescription,
			Width:         width,
			MinLineHeight: theme.Scaled(18),
			Style:         woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)},
			Color:         theme.TextSecondary,
		})
	}
	if len(props.UnsandboxedPlugins) == 0 {
		if props.UnsandboxedEmptyText != "" {
			children = append(children, woxwidget.TextBlock{
				Value:         props.UnsandboxedEmptyText,
				Width:         width,
				MinLineHeight: theme.Scaled(18),
				Style:         woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)},
				Color:         theme.TextSecondary,
			})
		}
	} else {
		border := privacyBorderColor(theme)
		cardChildren := make([]woxwidget.Widget, 0, len(props.UnsandboxedPlugins)*2)
		for i, row := range props.UnsandboxedPlugins {
			if i > 0 {
				cardChildren = append(cardChildren, woxwidget.Container{Width: width, Height: 1, Color: border})
			}
			rowChildren := []woxwidget.Widget{
				privacyPluginIcon(row.PluginIcon, row.FallbackColor, theme.Scaled(20)),
				woxwidget.Expanded{Child: woxwidget.TextBlock{
					Value:         row.PluginName,
					MinLineHeight: theme.Scaled(20),
					Style:         woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
					Color:         theme.Text,
				}},
			}
			if row.BackgroundTag != "" {
				tagTheme := theme
				tagTheme.Text = theme.Warning
				rowChildren = append(rowChildren, woxcomponent.WoxTag(row.BackgroundTag, theme.Warning, tagTheme))
			}
			if row.RuntimeLabel != "" {
				rowChildren = append(rowChildren, woxwidget.Text{
					Value: row.RuntimeLabel,
					Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)},
					Color: theme.TextSecondary,
				})
			}
			if row.ActionLabel != "" && row.OnOpenPlugin != nil {
				rowChildren = append(rowChildren, woxcomponent.WoxButton(woxcomponent.ButtonProps{
					ID:             row.ID + "-open",
					Label:          row.ActionLabel,
					Variant:        woxcomponent.ButtonText,
					IntrinsicWidth: true,
					Height:         theme.Scaled(24),
					FontSize:       woxcomponent.CompactButtonFontSize,
					Theme:          theme,
					OnTap:          row.OnOpenPlugin,
				}))
			}
			if row.UninstallLabel != "" && row.OnUninstall != nil {
				btnTheme := theme
				if row.UninstallArmed {
					btnTheme.Text = theme.Error
					btnTheme.ControlText = theme.Error
				}
				rowChildren = append(rowChildren, woxcomponent.WoxButton(woxcomponent.ButtonProps{
					ID:             row.ID + "-uninstall",
					Label:          row.UninstallLabel,
					Variant:        woxcomponent.ButtonText,
					Disabled:       !row.UninstallEnabled,
					IntrinsicWidth: true,
					Height:         theme.Scaled(24),
					FontSize:       woxcomponent.CompactButtonFontSize,
					Theme:          btnTheme,
					OnTap:          row.OnUninstall,
				}))
			}
			cardChildren = append(cardChildren, woxwidget.Container{
				Padding: woxwidget.Insets{Left: 12, Right: 12, Top: 10, Bottom: 10},
				Child: woxwidget.Flex{
					Axis:               woxwidget.Horizontal,
					Gap:                10,
					CrossAxisAlignment: woxwidget.CrossAxisCenter,
					Children:           rowChildren,
				},
			})
		}
		children = append(children, woxwidget.Container{
			Width:       width,
			Radius:      8,
			Color:       theme.InputBackground,
			BorderColor: border,
			BorderWidth: 1,
			Child:       woxwidget.Flex{Axis: woxwidget.Vertical, Children: cardChildren},
		})
		if props.UnsandboxedToggleLabel != "" && props.OnToggleUnsandboxedExpanded != nil {
			children = append(children, woxwidget.Align{
				Width:      width,
				Height:     theme.Scaled(28),
				Horizontal: 0,
				Vertical:   0.5,
				Child: woxcomponent.WoxButton(woxcomponent.ButtonProps{
					ID:             "privacy-unsandboxed-toggle",
					Label:          props.UnsandboxedToggleLabel,
					Variant:        woxcomponent.ButtonText,
					IntrinsicWidth: true,
					Height:         theme.Scaled(28),
					FontSize:       woxcomponent.CompactButtonFontSize,
					Theme:          theme,
					OnTap:          props.OnToggleUnsandboxedExpanded,
				}),
			})
		}
	}
	return woxwidget.Container{
		Width:   width,
		Padding: woxwidget.Insets{Bottom: theme.Scaled(24)},
		Child:   woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 10, Children: children},
	}
}

func privacyPluginIcon(icon *woxui.Image, fallback woxui.Color, size float32) woxwidget.Widget {
	if icon != nil {
		return woxwidget.Image{Source: icon, Width: size, Height: size, Fit: woxwidget.ImageFitContain}
	}
	return woxwidget.Container{Width: size, Height: size, Radius: 5, Color: fallback}
}

func privacyBorderColor(theme woxcomponent.ControlTheme) woxui.Color {
	border := theme.Border
	border.A /= 2
	return border
}

// privacySettingField stacks controls on narrow pages and lets translated help determine row height.
func privacySettingField(props PrivacySettingsProps, title, description string, control woxwidget.Widget) woxwidget.Widget {
	width := SettingsPageContentWidth(props.Width)
	if width < props.Theme.Scaled(600) {
		return woxwidget.Container{Width: width, Padding: woxwidget.Insets{Bottom: props.Theme.Scaled(24)}, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 8, Children: []woxwidget.Widget{
			woxwidget.TextBlock{Value: title, Width: width, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, MinLineHeight: props.Theme.Scaled(18), Color: props.Theme.Text},
			woxwidget.TextBlock{Value: description, Width: width, Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsHelpFontSize)}, MinLineHeight: props.Theme.Scaled(16), Color: props.Theme.TextSecondary},
			woxwidget.Align{Width: width, Height: props.Theme.Scaled(32), Horizontal: 1, Vertical: 0.5, Child: control},
		}}}
	}
	controlWidth := props.Theme.Scaled(220)
	labelWidth := min(props.Theme.Scaled(550), width-controlWidth-32)
	// Keep separation outside the content minimum so wrapped help cannot consume it.
	spacing := props.Theme.Scaled(24)
	height := props.Theme.Scaled(woxcomponent.SettingsControlHeight) + spacing
	return woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
		Label: title, Description: description, Width: width, Height: height, LabelWidth: labelWidth, Gap: 32, Padding: woxwidget.Insets{Bottom: spacing}, Theme: props.Theme,
		Child: woxwidget.Align{Width: width - labelWidth - 32, Height: props.Theme.Scaled(woxcomponent.SettingsControlHeight), Horizontal: 1, Vertical: 0.5, Child: control},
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
