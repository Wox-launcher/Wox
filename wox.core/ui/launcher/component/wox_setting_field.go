package component

import (
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// SettingFieldProps describes one label, description, and control row.
type SettingFieldProps struct {
	Label string
	// Value shows the current setting between the title and optional help.
	Value               string
	Description         string
	Width               float32
	LabelWidth          float32
	Radius              float32
	Background          woxui.Color
	DescriptionMaxLines int
	// LabelAccessory sits beside the title, such as a help icon. It does not replace the label.
	LabelAccessory woxwidget.Widget
	Child          woxwidget.Widget
	// ControlHelp appears directly below the control and expands the row to fit.
	ControlHelp woxwidget.Widget
	Theme       ControlTheme
}

// SettingsFieldPadding aligns custom rows with standard setting controls.
func SettingsFieldPadding(theme ControlTheme) woxwidget.Insets {
	return woxwidget.Insets{Left: SettingsFieldInset, Right: SettingsFieldInset, Bottom: theme.Scaled(SettingsBlockGap)}
}

// WoxSettingField builds the shared horizontal settings field layout.
func WoxSettingField(props SettingFieldProps) woxwidget.Widget {
	height := props.Theme.Scaled(SettingsRowHeight)
	// Wrapped help extends the row without consuming the space before the next field.
	padding := SettingsFieldPadding(props.Theme)
	labelHeight := height - padding.Bottom
	labelText := woxwidget.Text{Value: props.Label, Style: woxui.TextStyle{Size: props.Theme.Scaled(SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.Text}
	heading := woxwidget.Widget(labelText)
	if props.LabelAccessory != nil {
		heading = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 5, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			labelText, props.LabelAccessory,
		}}
	}
	var label woxwidget.Widget = woxwidget.Container{Width: props.LabelWidth, Height: labelHeight, Padding: woxwidget.Insets{Top: props.Theme.Scaled(6)}, Child: heading}
	if props.Value != "" || props.Description != "" {
		// Let the value and help wrap independently without consuming the trailing gap.
		lines := []woxwidget.Widget{woxwidget.Constrained{MinHeight: props.Theme.Scaled(16), Child: heading}}
		if props.Value != "" {
			lines = append(lines, woxwidget.TextBlock{
				Value: props.Value, Width: props.LabelWidth, MinLineHeight: props.Theme.Scaled(18),
				Style: woxui.TextStyle{Size: props.Theme.Scaled(SettingsLabelFontSize)}, Color: props.Theme.Text,
			})
		}
		if props.Description != "" {
			lines = append(lines, woxwidget.TextBlock{
				Value: props.Description, Width: props.LabelWidth, MaxLines: props.DescriptionMaxLines,
				Style: woxui.TextStyle{Size: props.Theme.Scaled(SettingsHelpFontSize)}, MinLineHeight: props.Theme.Scaled(16), Color: props.Theme.TextSecondary,
			})
		}
		label = woxwidget.Container{Width: props.LabelWidth, Child: woxwidget.Constrained{MinHeight: labelHeight, Child: woxwidget.Flex{
			Axis: woxwidget.Vertical, Gap: props.Theme.Scaled(SettingsDescriptionGap), Children: lines,
		}}}
		height = 0
	}
	if props.ControlHelp != nil {
		height = 0
		props.Child = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: props.Theme.Scaled(SettingsDescriptionGap), Children: []woxwidget.Widget{props.Child, props.ControlHelp}}
	}
	labelSlot := label
	if props.LabelWidth <= 0 {
		labelSlot = woxwidget.Expanded{Child: label}
	}
	return woxwidget.Container{Width: props.Width, Height: height, Radius: props.Radius, Color: props.Background, Padding: padding, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: SettingsLabelControlGap, Children: []woxwidget.Widget{labelSlot, props.Child},
	}}
}
