package woxview

import (
	"math"
	"time"
	"wox/common/animation"

	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// A fixed pose inside a moving parent needs its own pivot and group
// opacity. Identical endpoints stay on the model without a running clock.
func (b *builder) recordLayer(node *Node, t *Timeline, content widget.Widget, recorder *ui.LayerRecorder) widget.Widget {
	s, theme := styleOf(node), b.theme()
	if t == nil {
		if s.Opacity == nil && s.transformMatrix(theme) == ui.IdentityTransform() {
			return content
		}
		t = &Timeline{Keyframes: []TimelineKeyframe{{}, {At: 1}}}
	}
	s.TranslateX = Offset{Value: s.TranslateX.resolve(theme)}
	s.TranslateY = Offset{Value: s.TranslateY.resolve(theme)}
	var progress float32
	if shape := shapeProgress(node); shape != nil {
		progress = *shape
	}
	if t.MotionPath != nil {
		frames := t.motionFrames(s, progress, b.props)
		if len(frames) == 0 {
			recorder.Reject()
			return content
		}
		a := ui.LayerAnimation{Frames: frames, Offset: time.Duration(t.Elapsed) * time.Millisecond, Loop: t.Loop}
		return widget.KeyframeLayer{Recorder: recorder, Animation: a, Child: content, Origin: s.origin(), PivotOffset: s.pivotOffset(theme)}
	}
	return t.layer(content, recorder, s, theme, progress)
}

// Resolve sparse keyframes once, preserving style defaults, authored turns
// past 360 degrees and the same border-box pivot as Style.boxTransform.
func (t *Timeline) layer(child widget.Widget, recorder *ui.LayerRecorder, style Style, theme component.ControlTheme, progress float32) widget.Widget {
	a := ui.LayerAnimation{Offset: time.Duration(t.Elapsed) * time.Millisecond, Loop: t.Loop}
	if !t.Paused {
		a.Frames = make([]ui.LayerKeyframe, 0, len(t.Keyframes))
		for _, k := range t.Keyframes {
			style = applyFrame(k, style)
			if k.Progress != nil {
				progress = *k.Progress
			}
			frame := ui.LayerKeyframe{Progress: progress, At: time.Duration(k.At) * time.Millisecond, X: style.TranslateX.Value, Y: style.TranslateY.Value,
				Rotation: style.Rotate * (math.Pi / 180), Scale: 1, Opacity: 1}
			if style.Opacity != nil {
				frame.Opacity = *style.Opacity
			}
			if style.Scale != nil {
				frame.Scale = *style.Scale
			}
			if k.Curve == animation.Step && len(a.Frames) > 0 {
				// Keep the previous value up to the last representable instant.
				hold := a.Frames[len(a.Frames)-1]
				hold.At = frame.At - time.Nanosecond
				hold.Cubic = false
				a.Frames = append(a.Frames, hold)
			}
			frame.ControlY1, frame.ControlY2, frame.Cubic = k.Curve.Controls()
			a.Frames = append(a.Frames, frame)
		}
	}
	return widget.KeyframeLayer{Recorder: recorder, Animation: a, Child: child, Origin: style.origin(), PivotOffset: style.pivotOffset(theme)}
}

// Independent native backdrops can outlive many sweeps of the foreground
// painter. Charge their rasters to the same theme budget until replaced.
type backdropKey struct {
	tree   *Tree
	size   ui.Size
	scale  float32
	theme  component.ControlTheme
	bitmap bool
}

type backdropCache struct {
	key     backdropKey
	scene   *ui.LayerScene
	bytes   int
	batched bool
}

// DetachBatchedArtwork transfers immutable textures to a fresh playback,
// keeping their existing budget charge. Retain at most the equivalent of
// one 1024-square RGBA texture across hides, prioritizing the scene retry.
func (p *DecorationPainter) DetachBatchedArtwork(d *Decoration) *DecorationPainter {
	const limit = 4 << 20
	var next *DecorationPainter
	remaining := limit
	// Leave room for foreground images when a theme is near its cache limit.
	// Small icons already charged to the budget can stay warm up to 64 KiB.
	if b := p.view.images.budget; b != nil {
		remaining = min(limit, max(64<<10, (b.Limit-b.Used())/2))
	}
	cached := p.backdrops[d]
	if cached.batched && cached.bytes > 0 && cached.bytes <= remaining {
		delete(p.backdrops, d)
		next = NewDecorationPainter(p.assets, p.view.images.budget)
		next.backdrops = map[*Decoration]backdropCache{d: cached}
		remaining -= cached.bytes
	}
	for doc, entry := range p.backdrops {
		if !doc.tile || entry.bytes == 0 || entry.bytes > remaining {
			continue
		}
		if next == nil {
			next = NewDecorationPainter(p.assets, p.view.images.budget)
			next.backdrops = make(map[*Decoration]backdropCache)
		}
		next.backdrops[doc] = entry
		delete(p.backdrops, doc)
		remaining -= entry.bytes
	}
	for key, e := range p.view.images.entries {
		if e.drawing == nil && (e.stack == nil || !e.stack.stretch) || !e.used || e.bytes > remaining {
			continue
		}
		if next == nil {
			next = NewDecorationPainter(p.assets, p.view.images.budget)
		}
		delete(p.view.images.entries, key)
		p.view.images.bytes -= e.bytes
		p.view.images.frameBytes -= e.bytes
		next.view.images.entries[key] = e
		next.view.images.bytes += e.bytes
		next.view.images.frameBytes += e.bytes
		remaining -= e.bytes
	}
	return next
}

// ReleaseBackdrop returns a finished scene's reservation without disturbing
// other timelines sharing the same painter.
func (p *DecorationPainter) ReleaseBackdrop(d *Decoration) {
	entry, ok := p.backdrops[d]
	if !ok {
		return
	}
	p.view.images.budget.Resize(entry.bytes, 0)
	delete(p.backdrops, d)
	entry.scene.Close()
}

// An isolated window can stack scenes with independent playback clocks.
func (p *DecorationPainter) TryCompose(d *Decoration, props BuildProps, list *ui.DisplayList, bounds ui.Rect, start time.Time) bool {
	if !d.composable || !list.SupportsLayerScene(bounds) {
		return false
	}
	return list.DrawLayerScene(bounds, p.recordBackdrop(d, props, bounds, list.BitmapLayersOnly()), start)
}

// The display list decides whether the surface can move below raster content.
func (p *DecorationPainter) TryComposeUnderlay(d *Decoration, props BuildProps, list *ui.DisplayList, bounds ui.Rect, radius, opacity float32, start time.Time) bool {
	// Keeping a static full-window background in the raster plane would
	// force translucent animated rows above it to repaint on every tick.
	if !d.composable && !(d.staticDrawing && list.SupportsSpritePlane(bounds)) {
		return false
	}
	return list.DrawLayerUnderlay(bounds, radius, opacity, start, func() *ui.LayerScene {
		return p.recordBackdrop(d, props, bounds, list.BitmapLayersOnly())
	})
}

// TryComposeOverlay preserves the local layout while clipping out borders
// that the host paints above a reserved gap.
func (p *DecorationPainter) TryComposeOverlay(d *Decoration, props BuildProps, list *ui.DisplayList, bounds, visible ui.Rect, opacity float32, start time.Time) bool {
	return d.composable && list.DrawLayerOverlay(bounds, visible, opacity, start, func() *ui.LayerScene {
		return p.recordBackdrop(d, props, bounds, list.BitmapLayersOnly())
	})
}

// Remember unsupported layouts too. Otherwise a single unsupported clip
// would trigger two full layout passes on every tick.
func (p *DecorationPainter) recordBackdrop(d *Decoration, props BuildProps, bounds ui.Rect, bitmap bool) *ui.LayerScene {
	key := backdropKey{d.tree, ui.Size{Width: bounds.Width, Height: bounds.Height}, props.DisplayScale, props.Theme, bitmap}
	if d.tile {
		key.size = ui.Size{}
	}
	if cached, ok := p.backdrops[d]; ok && cached.key == key {
		return cached.scene
	}
	if p.backdrops == nil {
		p.backdrops = make(map[*Decoration]backdropCache)
	}
	if _, ok := p.backdrops[d]; ok {
		p.ReleaseBackdrop(d)
	}
	p.backdrops[d] = backdropCache{key: key}
	if bitmap {
		for _, n := range d.drawings {
			if n.Props.(*DrawingProps).Repeat {
				return nil
			}
		}
	}
	view := NewView()
	view.tree = d.tree
	view.images.budget = p.view.images.budget
	view.images.prepared = p.view.images.prepared
	props.Width, props.Height = bounds.Width, bounds.Height
	var recorder ui.LayerRecorder
	b := builder{view: view, props: props, sampling: &frameSample{layers: &recorder, tile: d.tile, vectorPaths: !bitmap, bitmapLayers: bitmap, assets: p.assets}}
	draw := func(neutral *ui.DisplayList) {
		widget.PaintStateless(nil, b.node(d.tree.Root, "drawing"), neutral, ui.Rect{Width: bounds.Width, Height: bounds.Height})
	}
	scene := recorder.Paint(props.DisplayScale, draw)
	if scene == nil && !view.images.limited && recorder.PathCapacityReached() {
		// Dense stacks can still fit as batched textures. Give the retry
		// the full budget and retain only rasters from the accepted pass.
		view.images.releaseAll()
		b.sampling.vectorPaths = false
		b.sampling.deformBytes = 0
		scene = recorder.Paint(props.DisplayScale, draw)
	}
	if scene == nil || view.images.limited {
		view.images.releaseAll()
		return nil
	}
	// A drawing already batches its items on the first recording pass.
	batched := !b.sampling.vectorPaths
	for _, e := range view.images.entries {
		if e.drawing != nil {
			batched = true
			break
		}
	}
	p.backdrops[d] = backdropCache{key: key, scene: scene, bytes: view.images.bytes, batched: batched}
	return scene
}
