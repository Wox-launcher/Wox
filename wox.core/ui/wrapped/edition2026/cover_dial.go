package edition2026

import (
	"fmt"
	"math"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/wrapped"
)

// Each spoke is centered on its hour, starting at midnight and advancing clockwise.
func dialHour(pos woxui.Point, size float32) int {
	x, y := pos.X-size/2, pos.Y-size/2
	distance := float32(math.Hypot(float64(x), float64(y)))
	if size <= 0 || distance < size*.22 || distance > size*.5 {
		return -1
	}
	return (int(math.Round(math.Atan2(float64(x), -float64(y))*12/math.Pi)) + 24) % 24
}

// coverDial keeps the peak visible until the pointer selects an individual hour.
func (s *session) coverDial(size, progress float32) woxwidget.Widget {
	r := &s.deps.Report
	peak := r.PeakHour
	if peak < 0 || peak >= len(r.Hours) || r.Hours[peak].Count <= 0 {
		return woxwidget.Container{Width: size, Height: size}
	}
	hour := peak
	label := s.tr("i18n:ui_wrapped_dial_peak")
	if s.hoveredHour >= 0 {
		hour = s.hoveredHour
		label = s.tr("i18n:ui_wrapped_dial_hour")
	}
	center := woxwidget.Flex{
		Axis:               woxwidget.Vertical,
		MainAxisAlignment:  woxwidget.MainAxisCenter,
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Gap:                5,
		Children: []woxwidget.Widget{
			woxwidget.Text{Value: label, Style: woxui.TextStyle{Size: 12}, Color: colorTextMuted},
			woxwidget.Text{Value: fmt.Sprintf("%02d:00–%02d:00", hour, (hour+1)%24), Style: woxui.TextStyle{Size: min(19, size*.056), Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
			woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_dial_count", "{count}", formatComma(r.Hours[hour].Count)), Style: woxui.TextStyle{Size: 14, Weight: woxui.FontWeightSemibold}, Color: colorAmber},
		},
	}
	children := []woxwidget.StackChild{{Child: woxwidget.Align{Width: size, Height: size, Horizontal: .5, Vertical: .5, Child: center}}}
	for _, tick := range []struct {
		hour int
		x, y float32
	}{{0, .5, 0}, {6, 1, .5}, {12, .5, 1}, {18, 0, .5}} {
		children = append(children, woxwidget.StackChild{
			Child: woxwidget.Align{
				Width: size, Height: size, Horizontal: tick.x, Vertical: tick.y,
				Child: woxwidget.Text{Value: fmt.Sprintf("%02d", tick.hour), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
			},
		})
	}
	update := func(h int) {
		if s.hoveredHour != h {
			s.hoveredHour = h
			s.invalidate()
		}
	}
	return woxwidget.Gesture{
		ID:               "wrapped-cover-dial",
		OnPointerObserve: func(ev woxui.PointerEvent) { update(dialHour(ev.Position, size)) },
		OnHover: func(inside bool) {
			if !inside {
				update(-1)
			}
		},
		Child: woxwidget.PaintOverlay{
			Child: woxwidget.Stack{Width: size, Height: size, Children: children},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintCoverDial(list, bounds, &r.Hours, r.Hours[peak].Count, hour, progress)
			},
		},
	}
}

// The sweep visits empty hours too, so sparse reports still show a full day.
func paintCoverDial(list *woxui.DisplayList, bounds woxui.Rect, hours *[24]wrapped.HourBucket, maximum int64, selected int, progress float32) {
	size := min(bounds.Width, bounds.Height)
	cx, cy := bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2
	inner, outer := size*.245, size*.405
	radius := size * .017
	for h, bucket := range hours {
		angle := float64(h) * math.Pi / 12
		dx, dy := float32(math.Sin(angle)), -float32(math.Cos(angle))
		point := func(r float32) woxui.Point { return woxui.Point{X: cx + dx*r, Y: cy + dy*r} }
		pill := func(length float32, col woxui.Color) {
			a, b := point(inner), point(inner+length)
			drawThickSegment(list, a, b, 2*radius, col)
			for _, p := range []woxui.Point{a, b} {
				list.FillRoundedRect(woxui.Rect{X: p.X - radius, Y: p.Y - radius, Width: 2 * radius, Height: 2 * radius}, radius, col)
			}
		}
		pill(outer-inner, lerpColor(colorCanvas, colorTextPrimary, .07))
		phase := progress*30 - float32(h)
		if phase > 0 && phase < 4 {
			p := point(outer + size*.039)
			list.FillRoundedRect(woxui.Rect{X: p.X - 2, Y: p.Y - 2, Width: 4, Height: 4}, 2, colorWithAlpha(colorAmber, uint8(255*(1-phase/4))))
		}
		if bucket.Count == 0 && h != selected {
			continue
		}
		// Leave a small initial mark for late hours even before the sweep reaches them.
		ratio := float32(bucket.Count) / float32(maximum)
		col := lerpColor(colorTextMuted, colorAmber, .55*ratio)
		if h == selected {
			col = colorAmber
		}
		pill((outer-inner)*ratio*easeOutCubic(phase/7), col)
	}
}
