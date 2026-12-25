package component

import (
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// NumberStepper resolves the next valid value. The field owner supplies range,
// precision and the meaning of a blank value, including inherited defaults.
type NumberStepper struct {
	ID   string
	Next func(delta int) (string, bool)
	// OnStep overrides ordinary editing when a button must commit immediately.
	OnStep func(string)
}

// WoxNumberField keeps ordinary text editing, focus and validation inside a stepper.
func WoxNumberField(field TextFieldProps, step NumberStepper) woxwidget.Widget {
	t, width, height := field.Theme, field.Width, field.Height
	if step.ID == "" {
		step.ID = field.ID + "-step-"
	}
	change := step.OnStep
	if change == nil {
		change = field.OnChanged
	}
	if height == 0 {
		height = t.Scaled(SettingsControlHeight)
		field.Height = height
	}
	// On narrow rows keep direct entry usable rather than clipping digits between buttons.
	if step.Next == nil || width < 2*height+t.Scaled(48) {
		return WoxTextField(field)
	}
	border := field.BorderColor
	if border.A == 0 {
		border = t.Border
	}
	field.Width, field.Height = width-2*height-2, height
	field.BorderWidth, field.Transparent, field.Centered = 0, true, true
	field.FocusRingColor = t.Focus
	field.Padding.Left, field.Padding.Right = t.Scaled(4), t.Scaled(4)
	button := func(delta int, label string) woxwidget.Widget {
		next, ok := step.Next(delta)
		return WoxButton(ButtonProps{ID: step.ID + label, Label: label, Variant: ButtonText, Theme: t,
			Width: height, Height: height, FontSize: SettingsControlFontSize, Padding: woxwidget.Insets{Left: 2, Right: 2},
			Disabled: field.Disabled || field.ReadOnly || !ok || change == nil,
			OnTap: func() {
				if ok && change != nil {
					change(next)
				}
			},
		})
	}
	divider := woxwidget.Container{Width: 1, Height: t.Scaled(18), Color: t.Border}
	return woxwidget.Container{Width: width, Height: height, Radius: 5, Color: t.InputBackground, BorderWidth: 1, BorderColor: border,
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children: []woxwidget.Widget{button(-1, "−"), divider, WoxTextField(field), divider, button(1, "+")}}}
}

// WoxColorSwatch shows the actual alpha over a neutral checkerboard in either appearance.
func WoxColorSwatch(color woxui.Color, size float32, theme ControlTheme) woxwidget.Widget {
	return woxwidget.Painter{Width: size, Height: size, Paint: func(dl *woxui.DisplayList, b woxui.Rect) {
		if color.A < 255 {
			dl.FillRect(b, withAlpha(theme.Background, 255))
			dl.FillRect(b, withAlpha(theme.Text, 32))
			cell := b.Width / 6
			for y := 0; y < 6; y++ {
				for x := y % 2; x < 6; x += 2 {
					dl.FillRect(woxui.Rect{X: b.X + float32(x)*cell, Y: b.Y + float32(y)*cell, Width: cell, Height: cell}, withAlpha(theme.Text, 40))
				}
			}
		}
		dl.FillRect(b, color)
		dl.StrokeRoundedRect(b, 0, 1, theme.Border)
	}}
}

// WoxColorField combines the swatch and color string into one focusable picker trigger.
func WoxColorField(id, label, value string, color woxui.Color, width float32, theme ControlTheme, disabled bool, onTap func()) woxwidget.Widget {
	h := theme.Scaled(SettingsControlHeight)
	inset, gap := theme.Scaled(4), theme.Scaled(8)
	size := h - 2*inset
	text := theme.ControlText
	if disabled {
		text = theme.TextSecondary
	}
	body := woxwidget.Container{Width: width, Height: h, Radius: 5, BorderColor: theme.Border, BorderWidth: 1, Padding: woxwidget.UniformInsets(inset),
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			WoxColorSwatch(color, size, theme),
			woxwidget.TextBlock{Value: value, Width: max(0, width-h-gap), MaxLines: 1, Color: text, Style: woxui.TextStyle{Size: theme.Scaled(SettingsControlFontSize)}},
		}}}
	return WoxIconButton(IconButtonProps{ID: id, Label: label + " " + value, Width: width, Height: h, Radius: 5, Icon: body, Disabled: disabled, Background: theme.InputBackground,
		HoverBackground: controlHoverColor(theme.InputBackground, theme.Text), FocusRingColor: theme.Focus, OnTap: onTap})
}
