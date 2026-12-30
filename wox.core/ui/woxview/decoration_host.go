package woxview

import (
	"math"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// SpritePose locates one atlas cell in logical coordinates. An empty bounds
// hides it. An optional clip reveals a subregion without stretching the cell.
type SpritePose struct {
	Frame        int
	Bounds, Clip ui.Rect
}

// SampledSprite binds one Go actor to a decoration clock. A selected SpriteClip
// drives the cell independently of the pose (for example a walking character).
func SampledSprite(props SpriteProps, pose func(time.Duration) SpritePose) *Node {
	props.pose = pose
	return &Node{Type: NodeSprite, Props: &props}
}

// Resolve clipping against the original cell so a reveal cannot bleed into
// the next atlas column, even at a fractional backing scale.
func (p *SpriteProps) poseWidget(b *builder, image *ui.Image, key string) widget.Widget {
	clock := b.sampling
	return widget.Painter{Width: b.props.Width, Height: b.props.Height, Paint: func(list *ui.DisplayList, r ui.Rect) {
		if image == nil || image.IsAnimated() {
			return
		}
		at := clock.sample(0, time.Duration(p.Elapsed)*time.Millisecond, false, p.Paused, 0)
		pose := p.pose(at)
		cell := pose.Frame
		if override := clock.animations[key]; override.OverrideSprite {
			cell = override.SpriteFrame
		} else if p.selected != nil {
			cell, _ = p.selected.FrameAt(at)
		}
		dst := pose.Bounds
		if cell < 0 || cell >= p.Rows*p.Columns || dst.Width <= 0 || dst.Height <= 0 {
			return
		}
		src := p.cell(image, cell)
		w, h := src.Width, src.Height
		if clip := pose.Clip; clip != (ui.Rect{}) && clip != dst {
			x, y := max(dst.X, clip.X), max(dst.Y, clip.Y)
			// Subtract offsets before adding the origin. For narrow reveals,
			// (origin + length) - origin can lose a visible fraction of a texel.
			width := min(dst.Width-(x-dst.X), clip.Width-(x-clip.X))
			height := min(dst.Height-(y-dst.Y), clip.Height-(y-clip.Y))
			if width <= 0 || height <= 0 {
				return
			}
			endX, endY := src.X+w, src.Y+h
			src.X += float32(float64(x-dst.X) * float64(w) / float64(dst.Width))
			src.Y += float32(float64(y-dst.Y) * float64(h) / float64(dst.Height))
			dst = ui.Rect{X: x, Y: y, Width: width, Height: height}
			src.Width = min(endX-src.X, w*dst.Width/pose.Bounds.Width)
			src.Height = min(endY-src.Y, h*dst.Height/pose.Bounds.Height)
			if src.X+src.Width > endX {
				src.Width = math.Nextafter32(src.Width, 0)
			}
			if src.Y+src.Height > endY {
				src.Height = math.Nextafter32(src.Height, 0)
			}
		}
		dst.X += r.X
		dst.Y += r.Y
		list.DrawImageRegion(image, src, dst)
	}}
}

// LabelPose places a premeasured single line, optionally clipped to a reveal.
type LabelPose struct {
	Bounds, Clip ui.Rect
	Color        ui.Color
}

type decorationLabel struct {
	style ui.TextStyle
	pose  func(time.Duration) LabelPose
}

// SampledLabel uses the host's translated text and matching measurement style.
func SampledLabel(text string, style ui.TextStyle, pose func(time.Duration) LabelPose) *Node {
	return &Node{Type: NodeText, Props: &TextProps{Text: text, label: &decorationLabel{style, pose}}}
}

// A moving label retains its full advance even when only a few glyphs are visible.
func (l *decorationLabel) widget(b *builder, text string) widget.Widget {
	clock := b.sampling
	return widget.Painter{Width: b.props.Width, Height: b.props.Height, Paint: func(list *ui.DisplayList, r ui.Rect) {
		pose := l.pose(clock.sample(0, 0, false, false, 0))
		if text == "" || pose.Bounds.Width <= 0 || pose.Bounds.Height <= 0 || pose.Color.A == 0 {
			return
		}
		if clip := pose.Clip; clip != (ui.Rect{}) {
			clip.X += r.X
			clip.Y += r.Y
			list.PushClipRect(clip)
			defer list.PopClipRect()
		}
		pose.Bounds.X += r.X
		pose.Bounds.Y += r.Y
		list.DrawText(text, pose.Bounds, l.style, pose.Color)
	}}
}

// ParticleAtlas contains one row per variant and increasing opacity across columns.
type ParticleAtlas struct {
	Image            *ui.Image
	Levels, Variants int
}

type particleSource struct {
	atlas  ParticleAtlas
	sample func(time.Duration, *ParticleEmitter)
}

// SampledParticles supplies a procedural field on the same clock as sprite clips.
// The emitter is valid only during sample. It exposes no drawing surface.
func SampledParticles(atlas ParticleAtlas, sample func(time.Duration, *ParticleEmitter)) *Node {
	return &Node{Type: NodeParticles, Props: &ParticlesProps{fieldSource: &particleSource{atlas, sample}}}
}

// ParticleEmitter converts local particle centers and opacity to atlas samples.
type ParticleEmitter struct {
	atlas         ParticleAtlas
	list          *ui.DisplayList
	origin        ui.Point
	width, height float32
}

// Retain only the immutable atlas between paints.
func (s *particleSource) widget(b *builder) widget.Widget {
	clock := b.sampling
	a := s.atlas
	emitter := ParticleEmitter{atlas: a, width: float32(a.Image.Width) / float32(a.Levels), height: float32(a.Image.Height) / float32(a.Variants)}
	return widget.Painter{Width: b.props.Width, Height: b.props.Height, Paint: func(list *ui.DisplayList, r ui.Rect) {
		emitter.list = list
		emitter.origin = ui.Point{X: r.X, Y: r.Y}
		s.sample(clock.sample(0, 0, false, false, 0), &emitter)
		emitter.list = nil
	}}
}

// Emit samples the nearest opacity level. Radii are logical units.
func (e *ParticleEmitter) Emit(variant int, x, y, radius float32, opacity float64) {
	if opacity <= 0 || radius <= 0 || variant < 0 || variant >= e.atlas.Variants {
		return
	}
	level := float32(math.Round(min(1, opacity) * float64(e.atlas.Levels-1)))
	if level == 0 && e.atlas.Levels > 1 {
		return
	}
	e.list.DrawImageRegion(e.atlas.Image, ui.Rect{X: level * e.width, Y: float32(variant) * e.height, Width: e.width, Height: e.height},
		ui.Rect{X: e.origin.X + x - radius, Y: e.origin.Y + y - radius, Width: radius * 2, Height: radius * 2})
}
