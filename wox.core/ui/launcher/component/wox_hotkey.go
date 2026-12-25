package component

import (
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// DefaultKeycapHeight is the normal-density height of standalone recorder and tooltip keys.
const DefaultKeycapHeight = float32(22)

// HotkeyProps describes a sequence of already formatted key labels.
type HotkeyProps struct {
	Toolbar    bool
	Primary    bool
	Selected   bool
	Theme      *Theme
	Labels     []string
	Foreground woxui.Color
	Background woxui.Color
	Border     woxui.Color
	// FontSize is the normal-density base. Zero uses TailFontSize.
	FontSize float32
	// Compact removes the extra vertical space around the keycaps.
	Compact bool
	// PlatformSymbols uses native symbols for display only. Aliases retain their original text.
	PlatformSymbols bool
	// Dense shrinks title-row chips so they sit on the result title line.
	Dense bool
	// DensityScale scales the label and its keycap together. Zero means normal.
	DensityScale float32
	Window       *woxui.Window
	// Keep per-key preview outlines attached to the measured bounds.
	decorateKey func(key woxwidget.Stack, radius float32) woxwidget.Widget
}

// WoxSettingsHotkey shares the same keycaps between editable fields and read-only cells.
func WoxSettingsHotkey(labels []string, theme ControlTheme, window *woxui.Window) (woxwidget.Widget, float32) {
	return WoxHotkey(HotkeyProps{
		Labels: labels, PlatformSymbols: true, Compact: true, DensityScale: theme.DensityScale, Window: window,
		Foreground: theme.Text, Background: theme.Hover, Border: theme.Border,
	})
}

// WoxHotkey builds shared keycaps and returns their total width.
func WoxHotkey(props HotkeyProps) (woxwidget.Widget, float32) {
	scale := ControlTheme{DensityScale: props.DensityScale}.Scaled
	fontSize := props.FontSize
	if fontSize <= 0 {
		fontSize = TailFontSize
	}
	style := woxui.TextStyle{Size: scale(fontSize), Weight: woxui.FontWeightSemibold}
	keyHeight, minWidth, horizontalInset := DefaultKeycapHeight, float32(28), float32(14)
	if props.Toolbar || props.Theme != nil {
		style.Weight = woxui.FontWeightRegular
		keyHeight, minWidth, horizontalInset = 20, 20, 10
		if props.Dense {
			keyHeight, minWidth, horizontalInset = 16, 16, 8
		}
	}
	keyHeight, minWidth, horizontalInset = scale(keyHeight), scale(minWidth), scale(horizontalInset)
	gap, radius := scale(4), scale(4)
	border := props.Border
	if border.A == 0 {
		border = props.Foreground
	}
	// Select the surface/state tokens before applying them so explicit transparency survives.
	if props.Theme != nil {
		foreground, background, outline := props.Theme.ActionItemHotkeyFontColor, props.Theme.ActionItemHotkeyBackgroundColor, props.Theme.ActionItemHotkeyBorderColor
		if props.Toolbar {
			foreground, background, outline = props.Theme.ToolbarHotkeyFontColor, props.Theme.ToolbarHotkeyBackgroundColor, props.Theme.ToolbarHotkeyBorderColor
			if props.Primary {
				if props.Theme.ToolbarPrimaryHotkeyFontColor != nil {
					foreground = props.Theme.ToolbarPrimaryHotkeyFontColor
				}
				if props.Theme.ToolbarPrimaryHotkeyBackgroundColor != nil {
					background = props.Theme.ToolbarPrimaryHotkeyBackgroundColor
				}
				if props.Theme.ToolbarPrimaryHotkeyBorderColor != nil {
					outline = props.Theme.ToolbarPrimaryHotkeyBorderColor
				}
			}
		} else if props.Selected {
			foreground, background, outline = props.Theme.ActionItemActiveHotkeyFontColor, props.Theme.ActionItemActiveHotkeyBackgroundColor, props.Theme.ActionItemActiveHotkeyBorderColor
		}
		if foreground != nil {
			props.Foreground = *foreground
		}
		if background != nil {
			props.Background = *background
		}
		if outline != nil {
			border = *outline
		}
	}
	children := make([]woxwidget.Widget, 0, len(props.Labels))
	totalWidth := float32(0)
	for _, name := range props.Labels {
		label := name
		if props.PlatformSymbols {
			label = platformKeycapLabel(name)
		}
		var metrics woxui.TextMetrics
		var err error
		if props.Window != nil {
			metrics, err = props.Window.MeasureText(label, style)
			if label != name && (err != nil || metrics.Size.Width <= 0) {
				label = name
				metrics, err = props.Window.MeasureText(label, style)
			}
		}
		if props.Window == nil || err != nil {
			// Demo surfaces can be built before a native text measurer is available.
			metrics.Size.Width = float32(len([]rune(label))) * style.Size * .6
		}
		width := max(minWidth, metrics.Size.Width+horizontalInset)
		key := woxwidget.Stack{Width: width, Height: keyHeight, Children: []woxwidget.StackChild{
			{Child: woxwidget.Container{Width: width, Height: keyHeight, Radius: radius, Color: props.Background}},
			{Child: woxwidget.Painter{Width: width, Height: keyHeight, Paint: func(displayList *woxui.DisplayList, bounds woxui.Rect) {
				displayList.StrokeRoundedRect(bounds, radius, 1, border)
			}}},
			{Child: woxwidget.Align{Width: width, Height: keyHeight, Horizontal: 0.5, Vertical: 0.5, Child: keycapText(label, style, props.Foreground)}},
		}}
		if props.decorateKey != nil {
			children = append(children, props.decorateKey(key, radius))
		} else {
			children = append(children, key)
		}
		totalWidth += width
	}
	if len(children) > 1 {
		totalWidth += float32(len(children)-1) * gap
	}
	height := scale(28)
	if props.Compact {
		height = keyHeight
	}
	return woxwidget.Container{Width: totalWidth, Height: height, Child: woxwidget.Align{
		Width: totalWidth, Height: height, Vertical: 0.5,
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, Children: children},
	}}, totalWidth
}

// Return and Control sit high in their line boxes. Center the glyph ink in live and preview keycaps.
func keycapText(label string, style woxui.TextStyle, color woxui.Color) woxwidget.Text {
	style.CenterInk = label == "↵" || label == "⌃"
	return woxwidget.Text{Value: label, Style: style, Color: color}
}
