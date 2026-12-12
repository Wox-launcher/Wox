package previewcontent

import (
	woxui "wox/ui/runtime"
	"wox/ui/widget"
)

// EmbeddedSurface reserves and reports a native child rectangle. Focus and
// pointer routing belong to the host that actually needs to handle them.
func EmbeddedSurface(width, height, radius float32, background woxui.Color, onBounds func(woxui.Rect)) widget.Widget {
	return widget.Painter{Width: width, Height: height, Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
		list.FillRoundedRect(bounds, radius, background)
		list.DeferEmbeddedSurfaceOverlay(bounds)
		if onBounds != nil && bounds.Width > 0 && bounds.Height > 0 {
			onBounds(bounds)
		}
	}}
}
