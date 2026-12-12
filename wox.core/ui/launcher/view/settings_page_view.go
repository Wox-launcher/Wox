package view

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// SettingsPageProps contains prepared settings rows and scroll geometry.
type SettingsPageProps struct {
	Theme            woxcomponent.ControlTheme
	ID               string
	Width            float32
	Height           float32
	Children         []woxwidget.Widget
	Gap              float32
	ScrollController *woxwidget.ScrollController
	KeepVisible      *woxwidget.ScrollRange
	KeepVisibleKey   woxwidget.Key
	// Wide keeps the full inset width for dashboards and other multi-column pages.
	Wide bool
}

func settingsPageInsetWidth(width float32) float32 {
	return max(float32(0), width-woxcomponent.SettingsPageHorizontalInset*2)
}

// SettingsPageContentWidth fills the available page width inside the shared insets.
func SettingsPageContentWidth(width float32) float32 {
	return settingsPageInsetWidth(width)
}

// SettingsPageWideContentWidth returns the full inset width for catalogs and dashboards.
func SettingsPageWideContentWidth(width float32) float32 {
	return settingsPageInsetWidth(width)
}

// SettingsPage builds the common scrollable settings page.
func SettingsPage(props SettingsPageProps) woxwidget.Widget {
	contentWidth := SettingsPageContentWidth(props.Width)
	if props.Wide {
		contentWidth = SettingsPageWideContentWidth(props.Width)
	}
	viewportHeight := max(float32(1), props.Height-58)
	id := props.ID
	if id == "" {
		id = "settings-page-scroll"
	}
	inset := woxcomponent.SettingsPageHorizontalInset
	// Extend only the viewport into the right gutter so the scrollbar cannot cover controls.
	const scrollbarEdgeInset = float32(8)
	return woxwidget.Container{Width: props.Width, Height: props.Height, Padding: woxwidget.Insets{Left: inset, Top: 34, Right: scrollbarEdgeInset, Bottom: 24}, Child: woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
		Key: woxwidget.Key(id), AutomationID: id, Theme: props.Theme, ThumbColor: props.Theme.TextSecondary, Controller: props.ScrollController, KeepVisible: props.KeepVisible, KeepVisibleKey: props.KeepVisibleKey,
		Width: contentWidth + inset - scrollbarEdgeInset, Height: viewportHeight,
		Content: woxwidget.Container{Width: contentWidth, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: props.Gap, Children: props.Children}},
	})}
}

// SettingsMessage builds a neutral page-level loading or error message.
func SettingsMessage(value string, width, height float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	return woxwidget.Container{Width: width, Height: height, Padding: woxwidget.Insets{Top: 24}, Child: woxwidget.TextBlock{
		Value: value, Width: width, Style: woxui.TextStyle{Size: theme.Scaled(13)}, MinLineHeight: theme.Scaled(19), Color: theme.TextSecondary,
	}}
}

// SettingRowProps contains one built-in setting and its editing actions.
type SettingRowProps struct {
	ID            string
	Title         string
	Description   string
	Value         string
	ValueTrailing string
	ValueLeading  *woxui.Image
	Width         float32
	Background    woxui.Color
	Disabled      bool
	// PreserveLabelColor keeps policy-paused settings readable alongside their reason.
	PreserveLabelColor bool
	Kind               string
	ControlWidth       float32
	BrowseFile         bool
	Editing            woxui.TextEditingState
	Focused            bool
	Window             *woxui.Window
	Theme              woxcomponent.ControlTheme
	OnTap              func()
	OnChoiceTap        func(woxui.Rect)
	OnFocus            func()
	// OnBlur runs when a text field that owns the edit session loses focus.
	OnBlur    func()
	OnChanged func(string)
	OnKey     func(woxui.KeyEvent) bool
	OnBrowse  func()
	// ControlAction is an optional action immediately before a switch.
	ControlAction woxwidget.Widget
}

func SettingChoiceAnchorKey(id string) woxwidget.Key {
	return woxwidget.Key("setting-choice-anchor-" + id)
}

const settingRowHorizontalInset = 2

// SettingRow builds a text, switch, or choice setting row.
func SettingRow(props SettingRowProps) woxwidget.Widget {
	fieldTheme := props.Theme
	valueColor := props.Theme.Text
	if props.Disabled {
		if !props.PreserveLabelColor {
			fieldTheme.Text = props.Theme.TextSecondary
		}
		valueColor = props.Theme.TextSecondary
	}
	valueWidth := woxcomponent.SettingsChoiceControlWidth
	if props.Kind == "text" {
		valueWidth = min(float32(440), max(float32(280), props.Width*0.46))
		if props.ControlWidth > 0 {
			valueWidth = props.ControlWidth
		}
	}
	if props.ControlAction != nil {
		valueWidth = max(valueWidth, float32(280))
	}
	const controlGap = 28
	labelWidth := max(float32(180), props.Width-valueWidth-controlGap-2*settingRowHorizontalInset)
	var valueField woxwidget.Widget
	switch props.Kind {
	case "text":
		inputWidth := valueWidth
		if props.BrowseFile {
			inputWidth = max(float32(120), valueWidth-82)
		}
		input := woxcomponent.WoxSettingTextField(woxcomponent.TextFieldProps{
			ID: "setting-text-" + props.ID, Label: props.Title, Width: inputWidth, Value: props.Editing.Text, Focused: props.Focused,
			Window: props.Window, Theme: props.Theme, Disabled: props.Disabled, OnChanged: props.OnChanged, OnKey: props.OnKey,
			OnFocusChange: func(focused bool) {
				if focused && props.OnFocus != nil {
					props.OnFocus()
				}
				// props.Focused is this build's edit session. A later unfocus after the
				// session has already closed must not commit the field again.
				if !focused && props.Focused && props.OnBlur != nil {
					props.OnBlur()
				}
			},
		})
		valueField = input
		if props.BrowseFile {
			valueField = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: []woxwidget.Widget{input, woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID: "setting-browse-" + props.ID, Label: "Browse", Disabled: props.Disabled, Variant: woxcomponent.ButtonSurface, OnTap: props.OnBrowse, Theme: props.Theme,
			})}}
		}
	case "bool":
		valueField = woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
			ID: "setting-switch-" + props.ID, Label: props.Title, Value: props.Value == "true", Disabled: props.Disabled, Theme: props.Theme,
			OnChange: func(bool) {
				if props.OnTap != nil {
					props.OnTap()
				}
			},
		})
		if props.ControlAction != nil {
			valueField = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 12, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{props.ControlAction, valueField}}
		}
		valueField = woxwidget.Align{Width: valueWidth, Height: woxcomponent.SettingsControlHeight, Horizontal: 1, Vertical: 0.5, Child: valueField}
	case "button":
		onTap := props.OnTap
		if props.Disabled {
			onTap = nil
		}
		valueField = woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
			ID: "setting-button-" + props.ID, Label: props.Title, Value: props.Value,
			Width: valueWidth, Height: woxcomponent.SettingsControlHeight,
			Foreground: valueColor, Secondary: valueColor, Theme: props.Theme, OnTap: onTap,
		})
	default:
		onTap := props.OnTap
		onTapBounds := props.OnChoiceTap
		if onTapBounds != nil {
			onTap = nil
		}
		if props.Disabled {
			onTap = nil
			onTapBounds = nil
		}
		valueField = woxwidget.Keyed{Key: SettingChoiceAnchorKey(props.ID), Child: woxcomponent.WoxDropdown(woxcomponent.DropdownProps{
			ID: "setting-choice-" + props.ID, Label: props.Title, Value: props.Value, Trailing: props.ValueTrailing, Leading: props.ValueLeading,
			Width: valueWidth, Height: woxcomponent.SettingsControlHeight,
			Foreground: valueColor, Secondary: valueColor, Theme: props.Theme, OnTap: onTap, OnTapBounds: onTapBounds,
		})}
	}
	return woxcomponent.WoxSettingField(woxcomponent.SettingFieldProps{
		Label: props.Title, Description: props.Description, Width: props.Width, Height: woxcomponent.SettingsRowHeight, LabelWidth: labelWidth, Gap: controlGap,
		Radius: 6, Background: props.Background, Padding: woxwidget.Insets{Left: settingRowHorizontalInset, Right: settingRowHorizontalInset, Bottom: 5}, Child: valueField, Theme: fieldTheme,
	})
}
