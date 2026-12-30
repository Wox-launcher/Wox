package christmas

import (
	"math"
	"strconv"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/internal/art"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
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
}

func (p iceTip) Bounds() ui.Rect { return p.rect }

// A pose changes every visible tick, but the geometry and keyframes stay
// valid until the launcher resizes or the crystal hits the floor.
type iceMotion struct {
	tip            *iceTip
	floor, density float32
	age            time.Duration
}

const impactTime = icicleCrackTime + icicleDropTime

// Repaint a narrow strip around the moving tip, then the entire spray.
// Pad the tip for rotation and interpolation between keyframes.
func (m iceMotion) Bounds() ui.Rect {
	r := m.tip.rect
	if m.age >= impactTime {
		x := r.X + r.Width/2 + 4*m.density - r.Height*.09
		return ui.Rect{X: x - 39*m.density, Y: m.floor - 28*m.density, Width: 78 * m.density, Height: 33 * m.density}
	}
	dx, dy, _ := m.offset(m.age)
	pad := 4 * m.density
	return ui.Rect{X: r.X + dx - pad, Y: r.Y + dy - pad, Width: r.Width + 2*pad, Height: r.Height + 2*pad}
}

// Translation is relative to the original socket. Rotation is in WoxView degrees.
func (m iceMotion) offset(age time.Duration) (float32, float32, float32) {
	if age < icicleCrackTime {
		t := float64(age) / float64(icicleCrackTime)
		sway := float32(math.Sin(5*math.Pi*t) * t)
		return sway * m.density, 0, sway * .08 * 180 / math.Pi
	}
	t := float32(age-icicleCrackTime) / float32(icicleDropTime)
	return 4 * m.density * t, max(0, m.floor-m.tip.rect.Y-m.tip.rect.Height) * t * t, .18 * t * 180 / math.Pi
}

// Sample the crack and free fall once when the accessory starts the event.
func (m iceMotion) flightNode() *woxview.Node {
	track := &woxview.Timeline{Duration: int(impactTime.Milliseconds())}
	for at := time.Duration(0); at <= impactTime; at += 10 * time.Millisecond {
		x, y, angle := m.offset(at)
		track.Keyframes = append(track.Keyframes, woxview.TimelineKeyframe{At: int(at.Milliseconds()), TranslateX: &x, TranslateY: &y, Rotate: &angle})
	}
	return m.tip.node(track)
}

// icicleDetail poses the same cut-out crystal on the edge, in flight, and as it regrows.
func (s *snowfall) icicleDetail(frame decoration.Frame, growth float32) decoration.LauncherDetail {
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
		case age < impactTime+icicleShatterTime:
			return iceMotion{tip: s.tip, floor: floor, density: frame.Density, age: age}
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

// The same foreground document is held at the accessory's visible time.
// Repainting the launcher cannot advance or independently schedule the fall.
func (s *snowfall) updateForeground(edge decoration.LauncherEdge) error {
	doc := s.artwork.Foreground
	motion, moving := edge.Detail.(iceMotion)
	elapsed := motion.age
	if elapsed >= impactTime {
		elapsed -= impactTime
	}
	if moving {
		previous, ok := s.edge.Detail.(iceMotion)
		samePhase := (previous.age < impactTime) == (motion.age < impactTime)
		previous.age = motion.age
		if ok && samePhase && previous == motion && s.edge.Image == edge.Image && s.edge.Size == edge.Size {
			doc.Seek(elapsed)
			return nil
		}
	}
	root := &woxview.Node{Type: woxview.NodeStack}
	if edge.Image != nil {
		root.Children = append(root.Children, imageNode("ice", edge.Image, woxview.Style{Width: woxview.Size{Value: edge.Size.Width}, Height: woxview.Size{Value: edge.Size.Height}}))
	}
	switch tip := edge.Detail.(type) {
	case *iceTip:
		root.Children = append(root.Children, tip.node(nil))
	case iceTip:
		root.Children = append(root.Children, tip.node(nil))
	case iceMotion:
		if tip.age < impactTime {
			root.Children = append(root.Children, tip.flightNode())
		} else {
			root.Children = append(root.Children, tip.shards()...)
		}
	}
	if err := doc.Replace(root); err != nil {
		return err
	}
	if moving {
		doc.Seek(elapsed)
	}
	return nil
}

// Position the image in stack coordinates so the timeline can rotate about its center.
func (p iceTip) node(track *woxview.Timeline) *woxview.Node {
	n := imageNode("tip", p.image, woxview.Style{
		Width: woxview.Size{Value: p.rect.Width}, Height: woxview.Size{Value: p.rect.Height},
		Left: &woxview.Size{Value: p.rect.X}, Top: &woxview.Size{Value: p.rect.Y},
	})
	n.Props.(*woxview.ImageProps).Timeline = track
	return n
}

// Two faces share the same local coordinates and rotate together. The engine
// caches the drawing and interpolates a short arc, spin and fade for each shard.
func (s iceMotion) shards() []*woxview.Node {
	center := s.tip.rect.X + s.tip.rect.Width/2 + 4*s.density - s.tip.rect.Height*.09
	var nodes []*woxview.Node
	for i, shard := range [...]struct{ spread, rise, size, spin float32 }{
		{-34, 10, 2.4, -3}, {-23, 18, 3.3, 4}, {-9, 13, 1.8, -5},
		{3, 22, 2.6, 3}, {14, 12, 2, -4}, {24, 17, 3.1, 5}, {35, 7, 1.7, -3},
	} {
		radius := shard.size * s.density
		track := &woxview.Timeline{Duration: int(icicleShatterTime.Milliseconds())}
		for j := 0; j <= 10; j++ {
			t := float32(j) / 10
			x := center + shard.spread*t*s.density - radius
			y := s.floor - 4*shard.rise*t*(1-t)*s.density - 2*radius
			angle := (shard.spin*t + float32(i)) * 180 / math.Pi
			opacity := float32(1 - art.Smoothstep(.46, 1, float64(t)))
			track.Keyframes = append(track.Keyframes, woxview.TimelineKeyframe{At: track.Duration * j / 10, TranslateX: &x, TranslateY: &y, Rotate: &angle, Opacity: &opacity})
		}
		size := woxview.Size{Value: 2 * radius}
		drawing := &woxview.DrawingProps{
			Styled: woxview.Styled{Style: woxview.Style{Width: size, Height: size}, CommonProps: woxview.CommonProps{Timeline: track}},
			DrawingCanvas: woxview.DrawingCanvas{Width: 40, Height: 40, Items: []woxview.DrawingItem{
				shardFace(33, "#76b2def0"), shardFace(11, "#edfafff0"),
			}},
		}
		nodes = append(nodes, &woxview.Node{Type: woxview.NodeDrawing, Key: "fragment" + strconv.Itoa(i), Props: drawing})
	}
	return nodes
}

// Each half has a different tip angle and highlight.
func shardFace(y float64, color woxview.ColorValue) woxview.DrawingItem {
	return woxview.DrawingItem{Kind: woxview.DrawingPath, Fill: woxview.Color{Value: color}, Path: []woxview.PathCommand{
		{Op: woxview.PathMove, Values: []float64{0, 20}}, {Op: woxview.PathLine, Values: []float64{40, 20}},
		{Op: woxview.PathLine, Values: []float64{20, y}}, {Op: woxview.PathClose},
	}}
}
