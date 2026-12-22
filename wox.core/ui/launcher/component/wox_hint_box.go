package component

import (
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// HintBoxProps describes the shared informational banner used by settings surfaces.
type HintBoxProps struct {
	Title    string
	Text     string
	Width    float32
	MaxLines int
	Icon     *woxui.Image
	Accent   woxui.Color
	Theme    ControlTheme
}

// WoxHintBox builds Flutter's compact blue-accent informational banner.
func WoxHintBox(props HintBoxProps) woxwidget.Widget {
	background := props.Theme.InputBackground
	border := props.Theme.Border
	if props.Accent.A != 0 {
		backgroundAlpha := uint8(26)
		borderAlpha := uint8(77)
		if int(props.Theme.Background.R)*299+int(props.Theme.Background.G)*587+int(props.Theme.Background.B)*114 < 128000 {
			backgroundAlpha = 36
			borderAlpha = 89
		}
		background = withAlpha(props.Accent, backgroundAlpha)
		border = withAlpha(props.Accent, borderAlpha)
	}
	var icon woxwidget.Widget = woxwidget.Painter{Width: 16, Height: 16}
	if props.Icon != nil {
		icon = woxwidget.Image{Source: props.Icon, Width: 16, Height: 16}
	}
	var content woxwidget.Widget
	if props.Title != "" {
		icon = woxwidget.Align{
			Width:      16,
			Height:     props.Theme.Scaled(20),
			Horizontal: 0.5,
			Vertical:   0.5,
			Child:      icon,
		}
		textChildren := []woxwidget.Widget{
			woxwidget.TextBlock{
				Value:         props.Title,
				MinLineHeight: props.Theme.Scaled(20),
				Style:         woxui.TextStyle{Size: props.Theme.Scaled(SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
				Color:         props.Theme.Text,
			},
		}
		if props.Text != "" {
			textChildren = append(textChildren, woxwidget.TextBlock{
				Value:         props.Text,
				MaxLines:      max(0, props.MaxLines),
				MinLineHeight: props.Theme.Scaled(18),
				Style:         woxui.TextStyle{Size: props.Theme.Scaled(SettingsHelpFontSize)},
				Color:         props.Theme.TextSecondary,
			})
		}
		content = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, Children: textChildren}
	} else {
		maxLines := max(1, props.MaxLines)
		content = woxwidget.TextBlock{
			Value:         props.Text,
			MaxLines:      maxLines,
			MinLineHeight: props.Theme.Scaled(18),
			Style:         woxui.TextStyle{Size: props.Theme.Scaled(SettingsLabelFontSize)},
			Color:         props.Theme.Text,
		}
	}
	return woxwidget.Container{
		Width: props.Width, Radius: 10, Color: background,
		BorderColor: border, BorderWidth: 1, Padding: woxwidget.UniformInsets(12),
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisStart, Children: []woxwidget.Widget{
			icon,
			woxwidget.Expanded{Child: content},
		}},
	}
}
