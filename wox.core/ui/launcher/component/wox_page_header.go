package component

import (
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// PageHeaderProps describes the standard title and description block for a Wox page.
type PageHeaderProps struct {
	Title       string
	Description string
	Width       float32
	Theme       ControlTheme
}

// WoxPageHeader builds the shared title and description block used by settings pages.
func WoxPageHeader(props PageHeaderProps) woxwidget.Widget {
	t := props.Theme
	children := []woxwidget.Widget{woxwidget.TextBlock{
		Value: props.Title, Width: props.Width, MinLineHeight: t.Scaled(26),
		Style: woxui.TextStyle{Size: t.Scaled(SettingsPageTitleFontSize), Weight: woxui.FontWeightSemibold}, Color: t.InputText,
	}}
	if props.Description != "" {
		children = append(children, woxwidget.TextBlock{
			Value: props.Description, Width: props.Width, MinLineHeight: t.Scaled(18),
			Style: woxui.TextStyle{Size: t.Scaled(SettingsPageDescriptionFontSize)}, Color: t.TextSecondary,
		})
	}
	// Wrapped translations grow the heading without consuming the gap before the first group.
	return woxwidget.Container{Width: props.Width, Padding: woxwidget.Insets{Bottom: t.Scaled(SettingsSectionGap)}, Child: woxwidget.Flex{
		Axis: woxwidget.Vertical, Gap: t.Scaled(SettingsDescriptionGap), Children: children,
	}}
}
