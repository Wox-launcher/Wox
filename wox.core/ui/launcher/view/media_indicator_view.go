package view

import (
	"math"
	"time"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const MediaIndicatorSize = 30

type mediaWaveformProps struct {
	Size  float32
	Color woxui.Color
}

func (p mediaWaveformProps) Equal(other mediaWaveformProps) bool { return p == other }

// MediaIndicatorView keeps the waveform's animation damage inside the glyph, leaving its hit target fixed.
func MediaIndicatorView(theme woxcomponent.Theme, density float32, label string, open func(), hover func(bool, woxui.Rect)) woxwidget.Widget {
	size := scaledLauncherSize(MediaIndicatorSize, density)
	_, idle := theme.GlanceColors(false)
	_, hovered := theme.GlanceColors(true)
	return woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: "launcher.query.media", Label: label, Width: size, Height: size, Radius: scaledLauncherSize(5, density),
		Background: idle, HoverBackground: hovered, FocusRingColor: theme.Cursor, OnTap: open, OnHoverAt: hover,
		Icon: woxwidget.Boundary[mediaWaveformProps]{Key: "query-media-waveform", Label: "header:media-waveform",
			Props: mediaWaveformProps{Size: scaledLauncherSize(20, density), Color: theme.GlanceIconTint()},
			Build: func(p mediaWaveformProps) woxwidget.Widget {
				glyph := woxcomponent.WaveformGlyph(p.Size, p.Color)
				return woxwidget.LoopAnimation{Key: "query-media-pulse", Duration: 1100 * time.Millisecond, Builder: func(phase float32) woxwidget.Widget {
					height := float32(0.78 + 0.22*math.Cos(2*math.Pi*float64(phase)))
					return woxwidget.Transform{OriginY: 0.5, Matrix: woxui.ScaleTransform(1, height), Child: glyph}
				}}
			},
		},
	})
}
