package view

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

// Image IDs change on decode. Cache the decision without retaining the raster or the plugin.
type pluginIconKey struct {
	imageID    uint64
	background woxui.Color
}

var pluginIconBackdrops = util.NewHashMap[pluginIconKey, bool]()

// pluginCatalogIcon keeps artwork stable across hover and selection, including in the detail header.
func pluginCatalogIcon(img *woxui.Image, size float32, fallback woxui.Color, theme woxcomponent.ControlTheme) woxwidget.Widget {
	if img == nil {
		return woxwidget.Container{Width: size, Height: size, Radius: 7, Color: fallback}
	}
	icon := woxwidget.Image{Source: img, Width: size, Height: size, Fit: woxwidget.ImageFitContain}
	if img.ID() == 0 || !theme.Dark {
		return icon
	}
	key := pluginIconKey{img.ID(), theme.Background}
	backdrop, ok := pluginIconBackdrops.Load(key)
	if !ok {
		backdrop = pluginIconNeedsBackdrop(img, theme.Background)
		if pluginIconBackdrops.Len() >= 512 {
			pluginIconBackdrops.Clear()
		}
		pluginIconBackdrops.LoadOrStore(key, backdrop)
	}
	if !backdrop {
		return icon
	}
	icon.Width, icon.Height = size*0.75, size*0.75
	return woxwidget.Container{Width: size, Height: size, Radius: 7, Color: theme.TextSecondary, Child: woxwidget.Align{
		Width: size, Height: size, Horizontal: 0.5, Vertical: 0.5, Child: icon,
	}}
}

// pluginIconNeedsBackdrop targets dark, nearly monochrome glyphs with a transparent surround.
// Weight by coverage so antialiased edges don't dominate small icons.
func pluginIconNeedsBackdrop(img *woxui.Image, bg woxui.Color) bool {
	background := catalogIconLuminance(bg.R, bg.G, bg.B)
	var clear, visible, lowContrast int64
	for y := 0; y < img.Height; y++ {
		for x := 0; x < img.Width; x++ {
			p := img.RGBAAt(x, y)
			if p.A < 26 {
				clear++
				continue
			}
			visible += int64(p.A)
			// RGBAAt returns premultiplied channels. Composite against the catalog, not the selected row.
			inverse := uint16(255 - p.A)
			r := p.R + uint8(uint16(bg.R)*inverse/255)
			g := p.G + uint8(uint16(bg.G)*inverse/255)
			b := p.B + uint8(uint16(bg.B)*inverse/255)
			if max(r, g, b)-min(r, g, b) >= 18 {
				continue
			}
			lum := catalogIconLuminance(r, g, b)
			if (max(lum, background)+0.05)/(min(lum, background)+0.05) < 2 {
				lowContrast += int64(p.A)
			}
		}
	}
	// Require more than 20% transparent space and over 90% low-contrast neutral coverage.
	return clear*5 > int64(img.Width)*int64(img.Height) && lowContrast*10 > visible*9
}
