package view

import (
	"math"
	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// widgetDial draws a semicircular meter in logical units so the renderer owns display scaling.
func widgetDial(size float32, reading *float64, t component.ControlTheme) widget.Widget {
	return widget.Painter{Width: size, Height: size * .6, Paint: func(dl *ui.DisplayList, b ui.Rect) {
		x, y := b.X+b.Width/2, b.Y+b.Height*.9
		r := min(b.Width/2, b.Height*.9)
		point := func(a float64, radius float32) ui.Point {
			return ui.Point{X: x + float32(math.Cos(a))*radius, Y: y - float32(math.Sin(a))*radius}
		}
		fraction := float64(0)
		if reading != nil {
			fraction = min(1, max(0, *reading))
		}
		const steps = 36
		for i := 0; i < steps; i++ {
			left := math.Pi * (1 - float64(i)/steps)
			right := left - math.Pi/steps
			color := t.Border
			if (float64(i)+.5)/steps <= fraction {
				color = t.Accent
			}
			dl.FillConvexPolygon([]ui.Point{point(left, r), point(right, r), point(right, r*.8), point(left, r*.8)}, color)
		}
		if reading == nil {
			return
		}
		angle := math.Pi * (1 - fraction)
		dl.FillConvexPolygon([]ui.Point{point(angle+math.Pi/2, r*.08), point(angle, r*.73), point(angle-math.Pi/2, r*.08)}, t.Text)
	}}
}
