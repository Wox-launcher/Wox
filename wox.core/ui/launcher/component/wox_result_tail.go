package component

import (
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// ResultTailMetrics keeps measurement and painting in the same density-scaled logical units.
type ResultTailMetrics struct {
	Height, HorizontalPadding, Radius float32
}

// The original 22-unit tag has a 14-unit line box with four units above and below.
const (
	DefaultTailPaddingHorizontal = 7
	DefaultTailPaddingVertical   = 4
	DefaultTailRadius            = 4
)

// ResultTailMetrics scales the whole height once to retain legacy density rounding.
func (t *Theme) ResultTailMetrics(scale float32) ResultTailMetrics {
	density := ControlTheme{DensityScale: scale}
	padding, vertical, radius := DefaultTailPaddingHorizontal, DefaultTailPaddingVertical, DefaultTailRadius
	if t.ResultItemTailPaddingHorizontal != nil {
		padding = *t.ResultItemTailPaddingHorizontal
	}
	if t.ResultItemTailPaddingVertical != nil {
		// Keep even extreme theme values inside the 50-unit result content row.
		vertical = min(*t.ResultItemTailPaddingVertical, 18)
	}
	if t.ResultItemTailBorderRadius != nil {
		radius = *t.ResultItemTailBorderRadius
	}
	return ResultTailMetrics{
		Height:            density.Scaled(float32(14 + 2*vertical)),
		HorizontalPadding: density.Scaled(float32(padding)),
		Radius:            density.Scaled(float32(radius)),
	}
}

// PaddingWithin reserves room for text even when the authored padding exceeds the slot.
func (m ResultTailMetrics) PaddingWithin(width float32) float32 {
	return min(m.HorizontalPadding, width/3)
}

// ResultTailBackground inherits the current text hue only for an omitted background.
func (t *Theme) ResultTailBackground(foreground woxui.Color, selected bool) woxui.Color {
	background := t.ResultItemTailBackgroundColor
	foreground.A = 13
	if selected {
		background = t.ResultItemActiveTailBackgroundColor
		foreground.A = 24
	}
	if background != nil {
		return *background
	}
	return foreground
}

// TextTag draws the same centered label in the live list and the theme preview.
func (m ResultTailMetrics) TextTag(text string, width, height, fontSize float32, foreground, background woxui.Color) woxwidget.Container {
	padding := m.PaddingWithin(width)
	return woxwidget.Container{
		Width: width, Height: height, Radius: min(m.Radius, width/2, height/2), Color: background,
		Padding: woxwidget.Insets{Left: padding, Right: padding},
		Child: woxwidget.Align{Width: width - 2*padding, Height: height, Horizontal: .5, Vertical: .5, Child: woxwidget.Text{
			Value: text, Style: woxui.TextStyle{Size: fontSize}, Color: foreground,
		}},
	}
}
