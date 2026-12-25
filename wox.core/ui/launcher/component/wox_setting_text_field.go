package component

import (
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// WoxSettingTextField applies the shared Flutter-compatible appearance for settings inputs.
func WoxSettingTextField(props TextFieldProps) woxwidget.Widget {
	return WoxTextField(settingTextProps(props))
}

// WoxSettingNumberField uses the same text editor geometry inside a shared stepper.
func WoxSettingNumberField(props TextFieldProps, step NumberStepper) woxwidget.Widget {
	props = settingTextProps(props)
	props.BorderColor = props.Theme.Border
	return WoxNumberField(props, step)
}

// Preserve the height chosen by the containing settings row.
func settingTextProps(props TextFieldProps) TextFieldProps {
	if props.Height <= 0 {
		props.Height = SettingsControlHeight
	}
	props.Radius = 4
	props.Padding = woxwidget.Insets{Left: 8, Top: 6, Right: 8, Bottom: 6}
	if props.LineHeight <= 0 {
		// A compact single-line editor must not scroll vertically when the caret appears.
		props.LineHeight = props.Height - props.Padding.Top - props.Padding.Bottom
	}
	props.Background = woxui.Color{}
	props.Transparent = true
	props.BorderColor = props.Theme.TextSecondary
	props.BorderWidth = 1
	props.Style = woxui.TextStyle{Size: SettingsControlFontSize}
	props.TextColor = props.Theme.Text
	if props.Disabled {
		props.TextColor = props.Theme.TextSecondary
	}
	props.TextAlignmentY = 0.5
	props.MaxLines = 1
	return props
}
