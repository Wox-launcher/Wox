package edition2026

import (
	"math"
	woxui "wox/ui/runtime"
)

// Both scenes use a 100-unit-wide illustration space in logical window coordinates.
func paintMorningSun(list *woxui.DisplayList, b woxui.Rect, x, y, r, progress float32) {
	scale := b.Width / 100
	center := woxui.Point{X: b.X + x*scale, Y: b.Y + y*scale}
	circle := func(radius float32, color woxui.Color) {
		radius *= scale
		list.FillRoundedRect(woxui.Rect{X: center.X - radius, Y: center.Y - radius, Width: radius * 2, Height: radius * 2}, radius, color)
	}
	circle(r+8, colorWithAlpha(colorAmber, 16))
	circle(r+4, colorWithAlpha(colorAmber, 24))
	circle(r, colorAmber)
	for i := 0; i < 12; i++ {
		t := smoothstep(.22+float32(i)*.022, .75+float32(i)*.022, progress)
		angle := float64(i)*math.Pi/6 + float64(progress)*.22
		point := func(distance float32) woxui.Point {
			return woxui.Point{X: center.X + scale*distance*float32(math.Cos(angle)), Y: center.Y + scale*distance*float32(math.Sin(angle))}
		}
		drawThickSegment(list, point(r+5), point(r+5+5*t), 1.25*scale, colorWithAlpha(colorAmber, uint8(220*t)))
	}
}

// The sun clears the rooftops as the office windows light up in sequence.
func paintCityMorning(list *woxui.DisplayList, b woxui.Rect, progress float32) {
	u := b.Width / 100
	list.PushClipRect(woxui.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: 65 * u})
	paintMorningSun(list, b, 49, 62-30*smoothstep(.04, .72, progress), 16, progress)
	for i, tower := range []struct{ x, w, h float32 }{{5, 12, 17}, {18, 14, 31}, {33, 11, 21}, {45, 15, 12}, {61, 13, 26}, {75, 10, 36}, {86, 9, 16}} {
		x, y := b.X+tower.x*u, b.Y+(65-tower.h)*u
		list.FillRoundedRect(woxui.Rect{X: x, Y: y, Width: tower.w * u, Height: (tower.h + 2) * u}, 1.4*u, lerpColor(colorCanvas, colorTextMuted, .26+.08*float32(i%3)))
		for row := 0; float32(row*5+6) < tower.h; row++ {
			for col := 0; col < 2; col++ {
				shade := colorWithAlpha(colorTextPrimary, 48)
				if (i+row*2+col)%3 == 0 {
					start := .32 + float32((i*3+row+col)%10)*.055
					shade = lerpColor(shade, colorAmber, smoothstep(start, start+.16, progress))
				}
				list.FillRoundedRect(woxui.Rect{X: x + tower.w*u*(.25+.38*float32(col)), Y: y + float32(4+row*5)*u, Width: 1.6 * u, Height: 2.2 * u}, .3*u, shade)
			}
		}
	}
	list.PopClipRect()
	list.FillRoundedRect(woxui.Rect{X: b.X + 2*u, Y: b.Y + 65*u, Width: 96 * u, Height: u}, .5*u, colorTextMuted)
}

// Clouds drift apart over two hills, leaving the weekend sun fully visible.
func paintWeekendMorning(list *woxui.DisplayList, b woxui.Rect, progress float32) {
	u := b.Width / 100
	t := smoothstep(0, 1, progress)
	list.PushClipRect(woxui.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: 65 * u})
	paintMorningSun(list, b, 57, 58-30*smoothstep(.12, .87, progress), 13, progress)
	cloud := func(x, y, w float32) {
		list.FillRoundedRect(woxui.Rect{X: b.X + x*u, Y: b.Y + y*u, Width: w * u, Height: 4 * u}, 2*u, colorTextPrimary)
		list.FillRoundedRect(woxui.Rect{X: b.X + (x+w*.28)*u, Y: b.Y + (y-5)*u, Width: 10 * u, Height: 9 * u}, 4.5*u, colorTextPrimary)
	}
	cloud(28-20*t, 29, 24)
	cloud(58+18*t, 39, 20)
	for _, hill := range []struct{ x, y, r, shade float32 }{{66, 46, 39, .25}, {32, 50, 33, .48}} {
		list.FillRoundedRect(woxui.Rect{X: b.X + (hill.x-hill.r)*u, Y: b.Y + hill.y*u, Width: 2 * hill.r * u, Height: 2 * hill.r * u}, hill.r*u, lerpColor(colorCanvas, colorTextMuted, hill.shade))
	}
	list.PopClipRect()
	list.FillRoundedRect(woxui.Rect{X: b.X + 2*u, Y: b.Y + 65*u, Width: 96 * u, Height: u}, .5*u, colorTextMuted)
}
