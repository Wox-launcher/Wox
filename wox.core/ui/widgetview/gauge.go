package widgetview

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
		fillArc := func(start, end float64, color ui.Color) {
			span := start - end
			if span <= 0 {
				return
			}
			segments := max(1, int(math.Ceil(span/math.Pi*steps)))
			vertices := make([]ui.Point, 0, (segments+1)*2)
			for i := 0; i <= segments; i++ {
				a := start - span*float64(i)/float64(segments)
				vertices = append(vertices, point(a, r))
			}
			for i := segments; i >= 0; i-- {
				a := start - span*float64(i)/float64(segments)
				vertices = append(vertices, point(a, r*.8))
			}
			dl.FillPolygon(vertices, color)
		}
		split := math.Pi * (1 - fraction)
		fillArc(math.Pi, split, t.Accent)
		fillArc(split, 0, t.Border)
		if reading == nil {
			return
		}
		angle := math.Pi * (1 - fraction)
		dl.FillConvexPolygon([]ui.Point{point(angle+math.Pi/2, r*.08), point(angle, r*.73), point(angle-math.Pi/2, r*.08)}, t.Text)
	}}
}
