package woxview

import (
	"math"
	ui "wox/ui/runtime"
)

// ChartAppearance is an optional host override, separate from plugin wire props.
type ChartAppearance struct {
	Color, Fill *ui.Color
	Width       float32
	Dash, Gap   float32
}

func (a ChartAppearance) fillColor(fallback ui.Color) ui.Color {
	if a.Fill != nil {
		return *a.Fill
	}
	return fallback
}

// PaintChartStroke keeps dash phase across vertices, even in dense plots.
func PaintChartStroke(list *ui.DisplayList, pts []ui.Point, width float32, color ui.Color, style ChartAppearance) {
	if style.Width > 0 {
		width = style.Width
	}
	if style.Color != nil {
		color = *style.Color
	}
	period := style.Dash + style.Gap
	phase := float32(0)
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		dx, dy := b.X-a.X, b.Y-a.Y
		length := float32(math.Hypot(float64(dx), float64(dy)))
		if length <= 0 {
			continue
		}
		dx /= length
		dy /= length
		nx, ny := -dy*width/2, dx*width/2
		for start := float32(0); start < length; {
			end := length
			if period > 0 {
				remaining := period - phase
				if phase < style.Dash {
					remaining = style.Dash - phase
				}
				end = min(length, start+remaining)
				if end <= start {
					break
				}
			}
			if period <= 0 || phase < style.Dash {
				x, y := a.X+dx*start, a.Y+dy*start
				u, v := a.X+dx*end, a.Y+dy*end
				list.FillConvexPolygon([]ui.Point{{X: x + nx, Y: y + ny}, {X: u + nx, Y: v + ny}, {X: u - nx, Y: v - ny}, {X: x - nx, Y: y - ny}}, color)
			}
			if period > 0 {
				phase += end - start
				if phase >= period-.0001 {
					phase = 0
				} else if math.Abs(float64(phase-style.Dash)) < .0001 {
					phase = style.Dash
				}
			}
			start = end
		}
	}
}
