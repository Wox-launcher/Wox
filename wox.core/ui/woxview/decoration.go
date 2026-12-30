package woxview

import (
	"fmt"
	"reflect"
	"time"

	"golang.org/x/image/vector"

	"wox/common/animation"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Decoration is a prevalidated paint-only tree for a host-owned time source.
// It never enters the host's focus, pointer or accessibility tree.
type Decoration struct {
	tree     *Tree
	held     bool
	playhead time.Duration
	// Sprite frames and particle fields still need a fresh widget tree.
	dynamicContent  bool
	samplesBackdrop bool
	tile            bool
	staticDrawing   bool
	drawings        []*Node
	sprites         []*Node
	composable      bool
	Duration        time.Duration
}

// ParseDecoration enables packaged images without granting the file access
// available to regular producer documents.
func ParseDecoration(data []byte) (*Decoration, error) {
	tree, err := parseDocument(data, true)
	if err != nil {
		return nil, err
	}
	return compileDecoration(tree)
}

// NewDecoration takes ownership of a fresh Go tree. Compilation packs the
// artwork in place, so only the resulting document may be reused.
func NewDecoration(root *Node) (*Decoration, error) {
	tree, err := newTree(root, true)
	if err != nil {
		return nil, err
	}
	return compileDecoration(tree)
}

// Seek holds a host-owned decoration at a precise instant without requesting
// another frame. A separate driver can advance several surfaces together.
// Replacing the tree restores normal clock-driven playback.
func (d *Decoration) Seek(elapsed time.Duration) {
	d.held = true
	d.playhead = max(0, elapsed)
	d.composable = false
}

// Replace swaps a host-owned document between paints. Compile first so a
// rejected tree cannot disturb the previous layout. Shared theme documents
// must stay immutable.
func (d *Decoration) Replace(root *Node) error {
	next, err := NewDecoration(root)
	if err != nil {
		return err
	}
	*d = *next
	return nil
}

// Wire and Go sources share the same passive-node checks and layer analysis.
func compileDecoration(tree *Tree) (*Decoration, error) {
	if tree.HasHandlers() {
		return nil, fmt.Errorf("decoration contains handlers")
	}
	d := &Decoration{tree: tree}
	hasTimeline, unsupported := false, false
	var check func(*Node) error
	check = func(n *Node) error {
		if styleOf(n).Floating {
			// The material reads earlier paint commands, including other layers.
			d.samplesBackdrop = true
			unsupported = true
		}
		switch props := n.Props.(type) {
		case *DrawingProps:
			props.packFills()
			d.drawings = append(d.drawings, n)
		case *ParticlesProps:
			d.dynamicContent = d.dynamicContent || props.fieldSource == nil
			unsupported = true
		case *SpriteProps:
			if n.Key != "" && len(props.Clips) != 0 {
				d.sprites = append(d.sprites, n)
			}
			// Unflipped in-memory atlases can sample the cell at paint time.
			d.dynamicContent = d.dynamicContent || props.FlipX || props.Source.texture == nil
			unsupported = unsupported || props.pose != nil || props.FlipX || props.Paused || props.selected == nil || len(props.selected.Frames) < 2
			hasTimeline = hasTimeline || props.selected != nil
		case *MorphPathProps:
			// A private decoration needs only the first outline's command
			// topology after compilation. Native two-pose playback reads both.
			if len(props.Keyframes) > 2 {
				for i := 1; i < len(props.Keyframes); i++ {
					props.Keyframes[i].Path = nil
				}
			}
			// More than two outlines use monotone cubic interpolation.
			unsupported = unsupported || props.timelineProgress && len(props.Keyframes) != 2
		}
		switch n.Type {
		case NodeView, NodeRow, NodeColumn, NodeStack, NodeGrid, NodeSpacer, NodeDrawing, NodePath, NodeMorphPath, NodePathDeform, NodeParticles:
		case NodeText:
			p := n.Props.(*TextProps)
			if p.label == nil || p.label.pose == nil || p.Selectable || len(n.Children) != 0 {
				return fmt.Errorf("decoration requires a passive label")
			}
			unsupported = true
		case NodeImage, NodeSprite:
			var src *ImageSource
			if p, ok := n.Props.(*ImageProps); ok {
				src = p.Source
			} else {
				src = n.Props.(*SpriteProps).Source
			}
			if src == nil || (src.texture == nil && src.ImageType != "asset") {
				return fmt.Errorf("decoration requires a packaged asset")
			}
		default:
			return fmt.Errorf("invalid decoration node %q", n.Type)
		}
		props := n.Props.(interface{ commonProps() CommonProps }).commonProps()
		// The native layer format only supports uniform scaling and absolute translation.
		s := styleOf(n)
		unsupported = unsupported || s.ScaleX != nil || s.ScaleY != nil || s.FlipX || s.FlipY || s.TranslateXPercent != 0 || s.TranslateYPercent != 0
		if t := props.Timeline; t != nil {
			hasTimeline = true
			unsupported = unsupported || t.MotionPath != nil && t.Paused
			for _, k := range t.Keyframes {
				if k.ScaleX != nil || k.ScaleY != nil || k.FlipX != nil || k.FlipY != nil || k.TranslateXPercent != nil || k.TranslateYPercent != nil {
					unsupported = true
					break
				}
			}
		}
		props.Timeline = nil
		if !reflect.ValueOf(props).IsZero() {
			return fmt.Errorf("only timelines are allowed from common decoration props")
		}
		if states, ok := n.Props.(interface{ interactionStyles() InteractionStyles }); ok && !states.interactionStyles().empty() {
			return fmt.Errorf("interaction styles cannot be used in decorations")
		}
		for _, child := range n.Children {
			if err := check(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := check(tree.Root); err != nil {
		return nil, err
	}
	if t := tree.Root.Props.(interface{ commonProps() CommonProps }).commonProps().Timeline; t != nil {
		d.Duration = time.Duration(t.Duration) * time.Millisecond
	}
	// A static drawing can occupy its own plane. Only an edge-pinned tile
	// can reuse the same placement after a viewport resize.
	if root := tree.Root; root.Type == NodeStack && len(root.Children) == 1 && reflect.ValueOf(root.Props).Elem().IsZero() {
		if drawing, ok := root.Children[0].Props.(*DrawingProps); ok && !hasTimeline && !unsupported {
			// Color is part of the raster cache key and does not affect coverage.
			s := drawing.Style
			d.tile = drawing.Repeat && fillsStack(s) && s == (Style{Top: s.Top, Bottom: s.Bottom, Left: s.Left, Right: s.Right, Color: s.Color})
			d.staticDrawing = !drawing.Repeat
		}
	}
	d.composable = d.tile || hasTimeline && !unsupported
	return d, nil
}

// SamplesBackdrop tells the host to keep earlier layers in the same render pass.
func (d *Decoration) SamplesBackdrop() bool {
	return d != nil && d.samplesBackdrop
}

// CanCompose reports whether a decoration benefits from independent playback.
// The renderer checks actual bounds, paint order and capacity at draw time.
func (d *Decoration) CanCompose() bool { return d != nil && d.composable }

// StationaryParticles uses the same initial pose as the raster builder.
func (d *Decoration) StationaryParticles() bool {
	field, ok := d.tree.Root.Props.(*ParticlesProps)
	return ok && field.fieldSource == nil && (field.Paused || field.Velocity == (ParticleVelocity{}))
}

// DecorationPainter shares rasterized content across every layer in one theme.
// Assets are immutable and already decoded by the embedding surface.
type DecorationPainter struct {
	view                    *View
	assets                  map[string]*ui.Image
	nextSweep               time.Time
	morph                   morphScratch
	layouts                 map[*Decoration]*decorationLayout
	backdrops               map[*Decoration]backdropCache
	frozenBack, frozenFront particlePose
}

// All layers and routed clocks paint serially. Only coverage storage is
// shared, since recorded images may still be in use by the renderer.
type morphScratch struct {
	raster      vector.Rasterizer
	largeRaster *vector.Rasterizer
	used        bool
}

// A layout only owns geometry and clock inputs. Its images stay charged to
// the painter's shared raster cache and must not outlive that cache's sweep.
type decorationLayout struct {
	tree    *Tree
	size    ui.Size
	scale   float32
	theme   component.ControlTheme
	sample  frameSample
	scene   widget.StatelessScene
	targets map[string]sceneTarget
}

// The layout binds callbacks to targets, never to the caller's mutable
// pose map. A routed subtree has an independent elapsed time and deadline.
type sceneTarget struct {
	clock    *frameSample
	animated bool
}

// Allocate clock slots only when installing a new set of animation targets.
func newDecorationLayout(size ui.Size, props BuildProps, animations map[string]NodeAnimation) *decorationLayout {
	l := &decorationLayout{size: size, scale: props.DisplayScale, theme: props.Theme}
	if len(animations) == 0 {
		return l
	}
	l.targets = make(map[string]sceneTarget, len(animations))
	for key, a := range animations {
		target := sceneTarget{animated: a.Timeline != nil}
		if a.Clock != nil {
			target.clock = new(frameSample)
		}
		l.targets[key] = target
	}
	return l
}

// A change of target can also split a batch of static sibling paths.
func (l *decorationLayout) matchesTargets(animations map[string]NodeAnimation) bool {
	if len(l.targets) != len(animations) {
		return false
	}
	for key, a := range animations {
		target, ok := l.targets[key]
		if !ok || (target.clock != nil) != (a.Clock != nil) || target.animated != (a.Timeline != nil) {
			return false
		}
	}
	return true
}

// StatelessScene updates every pose before painting, including descendants
// of hidden groups. The path painter reads the same sample as its transform.
func (b *builder) animateDecoration(node *Node, t *Timeline, style Style, child widget.Widget) widget.Widget {
	sample, theme := b.sampling, b.theme()
	var progress float32
	if shape := shapeProgress(node); shape != nil {
		progress = *shape
	}
	path := t.resolvePath(b.props.Width, b.props.Height)
	var eventPath *motionCurve
	return sample.layout.scene.Animate(child, style.origin(), func() (ui.AffineTransform, float32) {
		current := style
		var factors timelineFactors
		if t != nil {
			current, b.morphProgress = t.interpolateInto(style, progress, int(sample.timeline(t)/time.Millisecond), &factors, path)
		}
		if pose := sample.animations[node.Key]; pose.Timeline != nil {
			// Event timelines can change without replacing their layout target.
			if pose.Timeline.MotionPath == nil {
				eventPath = nil
			} else if eventPath == nil || eventPath.source != pose.Timeline.MotionPath {
				eventPath = pose.Timeline.resolvePath(b.props.Width, b.props.Height)
			}
			current = pose.applyInto(current, theme, &factors, eventPath)
		}
		return current.inCanvas(b.props).boxTransform(theme), unit(current.Opacity)
	})
}

func NewDecorationPainter(assets map[string]*ui.Image, budget *widget.ImageBudget) *DecorationPainter {
	v := NewView()
	v.images.budget = budget
	return &DecorationPainter{view: v, assets: assets, layouts: make(map[*Decoration]*decorationLayout)}
}

// Close returns the animation cache's reservations to the shared surface set.
func (p *DecorationPainter) Close() {
	for d := range p.backdrops {
		p.ReleaseBackdrop(d)
	}
	p.view.images.prepared.close()
	p.view.images.prepared = nil
	p.view.images.releaseAll()
	p.morph = morphScratch{}
	p.frozenBack, p.frozenFront = particlePose{}, particlePose{}
	clear(p.layouts)
	p.assets = nil
	p.view.tree = nil
}

// SubtreeClock changes the steady time of one keyed subtree. Next reports
// the next wake in that timeline, separate from the surrounding scene.
type SubtreeClock struct{ Elapsed, Next time.Duration }

// NodeAnimation is sampled independently from the persistent scene clock.
type NodeAnimation struct {
	Clock          *SubtreeClock
	SpriteFrame    int
	OverrideSprite bool
	Timeline       *Timeline
	Elapsed        int
}

type frameSample struct {
	deformBytes             int
	morph                   *morphScratch
	animations              map[string]NodeAnimation
	layers                  *ui.LayerRecorder
	tile                    bool
	vectorPaths             bool
	bitmapLayers            bool
	layout                  *decorationLayout
	assets                  map[string]*ui.Image
	elapsed, next, interval time.Duration
}

// sample computes the first useful wakeup. A slow sprite must not keep an
// otherwise stationary window repainting at the host's maximum frame rate.
func (s *frameSample) sample(duration, offset time.Duration, loop, paused bool, step time.Duration) time.Duration {
	at := offset
	if !paused {
		at += s.elapsed
	}
	if duration > 0 {
		if loop {
			at %= duration
		} else if at >= duration {
			return duration
		}
	}
	if !paused {
		next := s.interval
		if step > 0 {
			next = max(next, step-at%step)
		}
		if duration > 0 && !loop {
			next = min(next, duration-at)
		}
		if s.next == 0 || next < s.next {
			s.next = next
		}
	}
	return at
}

// Skip held poses on software playback. A one-millisecond transition
// between integral key times has no intermediate sample in this clock.
func (s *frameSample) timeline(t *Timeline) time.Duration {
	previous := s.next
	at := s.sample(time.Duration(t.Duration)*time.Millisecond, time.Duration(t.Elapsed)*time.Millisecond, t.Loop, t.Paused, 0)
	if t.Paused || s.interval <= 0 || at >= time.Duration(t.Duration)*time.Millisecond || previous > 0 && previous <= s.interval {
		return at
	}
	ms := int(at / time.Millisecond)
	for i := 1; i < len(t.Keyframes); i++ {
		a, b := t.Keyframes[i-1], t.Keyframes[i]
		if b.At <= ms {
			continue
		}
		if b.Curve != animation.Step && b.At-a.At > 1 && !holdsFrame(a, b) {
			return at
		}
		wait := time.Duration(b.At)*time.Millisecond - at
		if i+1 < len(t.Keyframes) && t.Keyframes[i+1].At == b.At+1 {
			wait += time.Millisecond
		}
		s.next = max(s.interval, wait)
		if previous > 0 {
			s.next = min(previous, s.next)
		}
		return at
	}
	return at
}

// An omitted next channel inherits its value. An omitted previous channel
// might depend on an earlier pose, so keep sampling in that case.
func holdsFrame(k, next TimelineKeyframe) bool {
	same := func(a, b *float32) bool { return b == nil || a != nil && *a == *b }
	flip := func(a, b *bool) bool { return b == nil || a != nil && *a == *b }
	return flip(k.FlipX, next.FlipX) && flip(k.FlipY, next.FlipY) && same(k.ScaleX, next.ScaleX) && same(k.ScaleY, next.ScaleY) && same(k.TranslateXPercent, next.TranslateXPercent) && same(k.TranslateYPercent, next.TranslateYPercent) && same(k.Progress, next.Progress) && same(k.PathProgress, next.PathProgress) && same(k.TranslateX, next.TranslateX) && same(k.TranslateY, next.TranslateY) && same(k.Scale, next.Scale) && same(k.Rotate, next.Rotate) && same(k.Opacity, next.Opacity)
}

// NextChange skips constant event poses without coupling the temporary
// timeline to the underlying scene clock.
func (t *Timeline) NextChange(elapsed, interval time.Duration) time.Duration {
	sample := frameSample{elapsed: elapsed, interval: interval}
	sample.timeline(t)
	return sample.next
}

// Each plane keeps one immutable set of placements. The field owns the seed
// and density, and the atlas ID changes with ink, display scale or eviction.
// Do not keep the atlas alive outside the shared image budget.
type particlePose struct {
	field   *ParticlesProps
	bounds  ui.Rect
	elapsed time.Duration
	atlasID uint64
	sprites []ui.AtlasSprite
}

// A queued frame may still read the previous slice after the pose changes.
func (pose *particlePose) sample(field *ParticlesProps, bounds ui.Rect, elapsed time.Duration, atlas *ui.Image, ink particleInk, density float64, limit int, travel ui.Point) ([]ui.AtlasSprite, bool) {
	if pose != nil && pose.field == field && pose.bounds == bounds && pose.elapsed == elapsed && pose.atlasID == atlas.ID() {
		return pose.sprites, true
	}
	sprites := make([]ui.AtlasSprite, 0, limit)
	complete := field.each(bounds, elapsed, density, limit, ink, travel, func(x, y float32, variant int) {
		sprites = append(sprites, ink.sprite(atlas, x, y, variant))
	})
	if pose != nil && complete {
		*pose = particlePose{field: field, bounds: bounds, elapsed: elapsed, atlasID: atlas.ID(), sprites: sprites}
	}
	return sprites, complete
}

// TrySpritePlane samples only standalone fields. A zero-duration segment
// holds the exact pause pose, without overscan or a renewal timer.
func (p *DecorationPainter) TrySpritePlane(d *Decoration, props BuildProps, list *ui.DisplayList, bounds ui.Rect, elapsed time.Duration, opacity float32, segment ui.SpriteTranslation) bool {
	field, ok := d.tree.Root.Props.(*ParticlesProps)
	if !ok || field.fieldSource != nil || !reflect.ValueOf(field.Styled).IsZero() || !list.SupportsSpritePlane(bounds) {
		return false
	}
	stationary := segment.Duration == 0
	if (stationary || opacity != 1) && !list.SupportsStationarySprites() {
		return false
	}
	ink, density, limit := field.field(props)
	if density == 0 || ink.color.A == 0 {
		return false
	}
	atlas := ink.texture(&p.view.images)
	if atlas == nil {
		return false
	}
	segment.Delta = ui.Point{X: float32(field.Velocity.X * segment.Duration.Seconds()), Y: float32(field.Velocity.Y * segment.Duration.Seconds())}
	var pose *particlePose
	if stationary {
		pose = &p.frozenBack
		if segment.Plane == ui.SpriteAboveContent {
			pose = &p.frozenFront
		}
	}
	sprites, complete := pose.sample(field, bounds, elapsed, atlas, ink, density, limit, segment.Delta)
	if stationary {
		return complete && list.DrawStationarySprites(bounds, atlas, sprites, segment.Plane, segment.Radius, segment.Inset, opacity)
	}
	return complete && list.DrawMovingSpritesWithOpacity(bounds, atlas, sprites, segment, opacity)
}

// Paint reuses normal layout and style builders, sampling timelines directly
// instead of installing autonomous widget clocks in the parent window.
func (p *DecorationPainter) Paint(d *Decoration, props BuildProps, list *ui.DisplayList, bounds ui.Rect, elapsed, interval time.Duration, opacity float32) time.Duration {
	return p.PaintWithAnimations(d, props, list, bounds, elapsed, interval, opacity, nil)
}

// PaintWithAnimations keeps mutable playback out of the immutable tree.
func (p *DecorationPainter) PaintWithAnimations(d *Decoration, props BuildProps, list *ui.DisplayList, bounds ui.Rect, elapsed, interval time.Duration, opacity float32, animations map[string]NodeAnimation) time.Duration {
	if p.backdrops[d].scene != nil {
		p.ReleaseBackdrop(d)
	}
	// A pass spans multiple independent layers and native windows. Sweeping
	// per tree would evict each other's textures on every frame.
	if now := time.Now(); !now.Before(p.nextSweep) {
		if !p.morph.used {
			p.morph = morphScratch{}
		}
		p.morph.used = false
		clear(p.layouts)
		p.view.images.endBuild()
		p.view.images.beginBuild()
		p.nextSweep = now.Add(time.Second)
	}
	// Retained layouts share the scratch owner, so clear oversized storage
	// here even when a routed clock was the last one to rasterize.
	defer func() { p.morph.largeRaster = nil }()
	if d.held {
		elapsed = d.playhead
		interval = 0
	}
	sample := frameSample{assets: p.assets, elapsed: elapsed, interval: interval, animations: animations, morph: &p.morph}
	if opacity < 1 {
		list.BeginOpacity(bounds, opacity)
		defer list.EndOpacity(bounds, opacity)
	}
	props.Width, props.Height = bounds.Width, bounds.Height
	p.view.tree = d.tree
	if d.dynamicContent {
		b := builder{view: p.view, props: props, sampling: &sample}
		root := b.node(d.tree.Root, "drawing")
		widget.PaintStateless(nil, root, list, bounds)
	} else {
		size := ui.Size{Width: bounds.Width, Height: bounds.Height}
		layout := p.layouts[d]
		rebuild := layout == nil || layout.tree != d.tree || layout.size != size || layout.scale != props.DisplayScale || layout.theme != props.Theme || !layout.matchesTargets(animations)
		if rebuild {
			layout = newDecorationLayout(size, props, animations)
			layout.tree = d.tree
		}
		// Refresh inputs in place so retained descendants see the current
		// clock even when a host replaces its pose map between frames.
		sample.layout = layout
		layout.sample = sample
		for key, target := range layout.targets {
			if target.clock != nil {
				*target.clock = sample
				target.clock.elapsed = animations[key].Clock.Elapsed
			}
		}
		if rebuild {
			b := builder{view: p.view, props: props, sampling: &layout.sample}
			layout.scene.Layout(b.node(d.tree.Root, "drawing"), size)
			p.layouts[d] = layout
		}
		layout.scene.Paint(list, ui.Point{X: bounds.X, Y: bounds.Y})
		// Publish independent deadlines, then drop the caller's pose map.
		for key, target := range layout.targets {
			if target.clock != nil {
				animations[key].Clock.Next = target.clock.next
				*target.clock = frameSample{}
			}
		}
		sample.next = layout.sample.next
		layout.sample = frameSample{}
	}
	if d.held {
		return 0
	}
	if sample.next > 0 || len(animations) > 0 {
		list.TrackAnimationDamage()
	}
	return sample.next
}
