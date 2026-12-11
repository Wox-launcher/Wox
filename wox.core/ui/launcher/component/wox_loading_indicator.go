package component

import (
	"fmt"
	"math"
	"time"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// WoxProgressIndicator renders Flutter's compact toolbar progress ring.
func WoxProgressIndicator(size float32, progress int, indeterminate bool, color woxui.Color) woxwidget.Widget {
	if indeterminate {
		return WoxLoadingIndicator(size, color)
	}
	if size <= 0 {
		size = 14
	}
	progress = min(max(progress, 0), 100)
	source := toolbarProgressSVG(progress)
	return woxwidget.Image{Source: svgSourceImage(fmt.Sprintf("toolbar-progress-%d", progress), source, size, color), Width: size, Height: size}
}

func toolbarProgressSVG(progress int) string {
	// Some native SVG renderers ignore pathLength on circles. Draw the actual
	// clockwise arc so the painted fraction always agrees with the numeric value.
	const circle = `<circle cx="12" cy="12" r="9"/>`
	var arc string
	if progress >= 100 {
		arc = circle
	} else if progress > 0 {
		angle := float64(progress) * 2 * math.Pi / 100
		largeArc := 0
		if progress > 50 {
			largeArc = 1
		}
		arc = fmt.Sprintf(`<path d="M12 3 A9 9 0 %d 1 %.5f %.5f"/>`, largeArc, 12+9*math.Sin(angle), 12-9*math.Cos(angle))
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="3.43"><circle cx="12" cy="12" r="9" opacity=".2"/>` + arc + `</svg>`
}

// WoxLoadingIndicator renders Flutter's rotating query loading ring.
func WoxLoadingIndicator(size float32, color woxui.Color) woxwidget.Widget {
	if size <= 0 {
		size = 16
	}
	image := svgIconImage("control.loading", size, color)
	return woxwidget.LoopAnimation{Key: "wox-loading-indicator", Duration: 900 * time.Millisecond, Builder: func(progress float32) woxwidget.Widget {
		return woxwidget.Painter{Width: size, Height: size, Paint: func(displayList *woxui.DisplayList, bounds woxui.Rect) {
			displayList.DrawRotatedImage(image, bounds, progress*2*math.Pi)
		}}
	}}
}
