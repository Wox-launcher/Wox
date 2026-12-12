package decoration

import (
	"math"
	"time"

	ui "wox/ui/runtime"
)

const (
	icicleFallInterval = 4 * time.Hour
	icicleSettleTime   = 400 * time.Millisecond
	icicleCrackTime    = 240 * time.Millisecond
	icicleDropTime     = 500 * time.Millisecond
	icicleShatterTime  = 460 * time.Millisecond
)

// The snow clock controls eligibility and regrowth. Only visible frames advance
// the brief fall, so hiding or sleeping through an impact cannot consume it.
type icicleFall struct {
	active             bool
	age, lastShattered time.Duration
}

type iceTip struct {
	image *ui.Image
	rect  ui.Rect
	angle float32
}

func (p iceTip) Draw(list *ui.DisplayList) {
	list.DrawRotatedImage(p.image, p.rect, p.angle)
}

// Include the corners of the rotated tip when clearing its previous position.
func (p iceTip) Bounds() ui.Rect {
	if p.angle == 0 {
		return p.rect
	}
	cx, cy := p.rect.X+p.rect.Width/2, p.rect.Y+p.rect.Height/2
	return ui.TranslationTransform(-cx, -cy).Then(ui.RotationTransform(p.angle)).Then(ui.TranslationTransform(cx, cy)).Bounds(p.rect)
}

// icicleDetail poses the same cut-out crystal on the edge, in flight, and as it regrows.
func (s *snowfall) icicleDetail(frame Frame, growth float32) LauncherDetail {
	f := &s.fall
	if s.tip == nil {
		return nil
	}
	tip := *s.tip
	floor := frame.LauncherHeight - 2*frame.Density
	if frame.JustOpened && !f.active && growth == 1 && floor > tip.rect.Y+tip.rect.Height &&
		(f.lastShattered == 0 || frame.Elapsed-f.lastShattered >= icicleFallInterval) {
		f.active, f.age = true, 0
	}
	if f.active {
		// A delayed presentation still has to show the fall after the display wakes.
		f.age += min(frame.VisibleDelta, 80*time.Millisecond)
		age := f.age - icicleSettleTime
		switch {
		case age < 0:
			return s.tip
		case age < icicleCrackTime:
			t := float64(age) / float64(icicleCrackTime)
			sway := float32(math.Sin(5*math.Pi*t) * t)
			tip.rect.X += sway * frame.Density
			tip.angle = sway * 0.08
			return tip
		case age < icicleCrackTime+icicleDropTime:
			t := float32(age-icicleCrackTime) / float32(icicleDropTime)
			tip.rect.X += 4 * frame.Density * t
			tip.rect.Y += max(0, floor-tip.rect.Y-tip.rect.Height) * t * t
			tip.angle = 0.18 * t
			return tip
		case age < icicleCrackTime+icicleDropTime+icicleShatterTime:
			t := float32(age-icicleCrackTime-icicleDropTime) / float32(icicleShatterTime)
			return iceShards{x: tip.rect.X + tip.rect.Width/2 + 4*frame.Density - tip.rect.Height*0.09, y: floor, density: frame.Density, progress: t}
		default:
			f.active, f.lastShattered = false, frame.Elapsed
		}
	}
	if f.lastShattered != 0 {
		// Quantize regrowth just like the rest of the edge to keep the launcher idle.
		regrowth := min(1, float32(frame.Elapsed-f.lastShattered)/float32(snowFillTime))
		if regrowth == 1 {
			return s.tip
		}
		tip.rect.Height = float32(math.Floor(float64(tip.rect.Height*regrowth*frame.Scale*4))) / (frame.Scale * 4)
		if tip.rect.Height <= 0 {
			return nil
		}
		return tip
	}
	if growth == 1 {
		return s.tip
	}
	tip.rect.Y *= growth
	tip.rect.Height *= growth
	return tip
}

type iceShards struct {
	x, y, density, progress float32
}

// The envelope covers every fragment's flight and rotation in launcher coordinates.
func (s iceShards) Bounds() ui.Rect {
	return ui.Rect{X: s.x - 39*s.density, Y: s.y - 28*s.density, Width: 78 * s.density, Height: 33 * s.density}
}

// Unequal arcs and two lit faces keep the impact legible over both light and dark themes.
func (s iceShards) Draw(list *ui.DisplayList) {
	t := s.progress
	alpha := clampByte(240 * (1 - smoothstep(0.46, 1, float64(t))))
	for i, shard := range [...]struct{ spread, rise, size, spin float32 }{
		{-34, 10, 2.4, -3}, {-23, 18, 3.3, 4}, {-9, 13, 1.8, -5},
		{3, 22, 2.6, 3}, {14, 12, 2, -4}, {24, 17, 3.1, 5}, {35, 7, 1.7, -3},
	} {
		x := s.x + shard.spread*t*s.density
		y := s.y - (4*shard.rise*t*(1-t)+shard.size)*s.density
		sin, cos := math.Sincos(float64(shard.spin*t) + float64(i))
		r := shard.size * s.density
		dx, dy := float32(cos)*r, float32(sin)*r
		tip, heel := ui.Point{X: x + dx, Y: y + dy}, ui.Point{X: x - dx, Y: y - dy}
		list.FillConvexPolygon([]ui.Point{tip, heel, {X: x - dy*0.65, Y: y + dx*0.65}}, ui.Color{R: 118, G: 178, B: 222, A: alpha})
		list.FillConvexPolygon([]ui.Point{heel, tip, {X: x + dy*0.45, Y: y - dx*0.45}}, ui.Color{R: 237, G: 250, B: 255, A: alpha})
	}
}
