package window

import (
	"math"
	"slices"
	"sync"
	"time"
)

// LayerKeyframe describes an incoming animation segment. Translations are
// logical units relative to the untransformed pivot, rotation is in radians.
type LayerKeyframe struct {
	Cubic                                    bool
	ControlY1, ControlY2                     float32
	At                                       time.Duration
	X, Y, Rotation, Scale, Opacity, Progress float32
}

type LayerAnimation struct {
	Frames []LayerKeyframe
	Offset time.Duration
	Loop   bool
}

// LayerScene preserves paint order, including static siblings between
// independently animated and nested groups. Parent zero denotes the root.
type LayerScene struct {
	items   []layerItem
	mu      sync.Mutex
	pending int
	closed  bool
}

// Close retires the scene on the UI thread. A queued frame may still need
// the original items for its first upload, even after a resize or fallback.
func (s *LayerScene) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		if s.pending == 0 {
			s.releaseImages()
		}
	}
}

// Retain before handing a display list to the render worker.
func (s *LayerScene) retain() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.pending++
	return true
}

// The final reader releases a retired scene without waiting for GC.
func (s *LayerScene) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending--
	if s.pending == 0 && s.closed {
		s.releaseImages()
	}
}

// Only called after both the producer and every encoder have finished.
func (s *LayerScene) releaseImages() {
	for i := range s.items {
		if s.items[i].texture != nil {
			s.items[i].texture.close()
			s.items[i].texture = nil
		}
		s.items[i].image = nil
	}
}

type layerItem struct {
	parent         int
	rect           Rect
	radius, stroke float32
	color          Color
	image          *Image
	texture        *layerTexture
	tile           bool // Covers the entire scene and survives resizing.
	tileBounds     Rect // A measured, clipped field inside the scene.
	atlas          *LayerAtlas
	path           []LayerPathElement
	animation      LayerAnimation
}

// LayerAtlas selects equal-sized cells independently of any transform on
// the enclosing group. Frame indices start at the top left in row order.
type LayerAtlas struct {
	Columns, Rows int
	Frames        []int
	Step, Offset  time.Duration
	Loop          bool
}

// Tile fills the entire scene. Its size can change without recording again.
func (r *LayerRecorder) Tile(list *DisplayList, img *Image, period Size) {
	if len(list.commands) != 0 || len(r.scene.items) != 0 || r.parent != 0 {
		r.Reject()
		return
	}
	r.recordTile(list, img, period, Rect{})
}

// TileRegion clips repeats to one drawing inside an animated group. Keep
// fractional origins on the raster path, where each edge snaps separately.
func (r *LayerRecorder) TileRegion(list *DisplayList, img *Image, period Size, bounds Rect) {
	r.flush(list)
	x, y := float64(bounds.X*list.RasterScale), float64(bounds.Y*list.RasterScale)
	if !finiteLayerValues(bounds.X, bounds.Y, bounds.Width, bounds.Height) || bounds.Width <= 0 || bounds.Height <= 0 ||
		math.Round(x) != x || math.Round(y) != y {
		r.Reject()
		return
	}
	r.recordTile(list, img, period, bounds)
}

// Replicating a single texture is exact only for whole device-pixel periods.
func (r *LayerRecorder) recordTile(list *DisplayList, img *Image, period Size, bounds Rect) {
	if r.failed || len(r.scene.items) >= maxSceneLayers || img == nil || img.IsAnimated() || len(img.NativePixels()) == 0 || len(img.NativePixels()) > maxSceneImageBytes-r.bytes ||
		!finiteLayerValues(period.Width, period.Height, list.RasterScale) || list.RasterScale <= 0 ||
		period.Width <= 0 || period.Height <= 0 || period.Width*list.RasterScale != float32(img.Width) || period.Height*list.RasterScale != float32(img.Height) {
		r.Reject()
		return
	}
	if bounds != (Rect{}) {
		count := math.Ceil(float64(bounds.Width/period.Width)) * math.Ceil(float64(bounds.Height/period.Height))
		if count > float64(maxSceneRepeats-r.repeats) {
			r.Reject()
			return
		}
		r.repeats += int(count)
	}
	r.bytes += len(img.NativePixels())
	r.scene.items = append(r.scene.items, layerItem{parent: r.parent, image: img, tile: bounds == (Rect{}), tileBounds: bounds, rect: Rect{Width: period.Width, Height: period.Height}})
}

// Atlas retains one immutable texture for the entire clip. Use the same
// recording limits as ordinary images and transform keyframes.
func (r *LayerRecorder) Atlas(list *DisplayList, rect Rect, img *Image, atlas LayerAtlas) {
	r.flush(list)
	if r.failed || len(r.scene.items) >= maxSceneLayers || img == nil || img.IsAnimated() ||
		!finiteLayerValues(rect.X, rect.Y, rect.Width, rect.Height) || rect.Width <= 0 || rect.Height <= 0 ||
		atlas.Columns <= 0 || atlas.Rows <= 0 || atlas.Columns > img.Width || atlas.Rows > img.Height ||
		img.Width%atlas.Columns != 0 || img.Height%atlas.Rows != 0 || atlas.Step <= 0 || atlas.Offset < 0 ||
		len(atlas.Frames) < 2 || len(atlas.Frames) > maxSceneKeys-r.keys || len(img.NativePixels()) > maxSceneImageBytes-r.bytes {
		r.Reject()
		return
	}
	for _, cell := range atlas.Frames {
		if cell < 0 || cell >= atlas.Columns*atlas.Rows {
			r.Reject()
			return
		}
	}
	atlas.Frames = slices.Clone(atlas.Frames)
	r.keys += len(atlas.Frames)
	r.bytes += len(img.NativePixels())
	r.scene.items = append(r.scene.items, layerItem{parent: r.parent, rect: rect, image: img, atlas: &atlas})
}

type layerPresentation struct {
	scene      *LayerScene
	front      bool
	start      time.Time
	rect       Rect
	scale      float32
	opacity    float32
	radius     float32
	base       Rect
	fill       Color
	baseRadius float32
}

// BitmapLayersOnly asks recorders to rasterize outlines before attaching a scene.
func (d *DisplayList) BitmapLayersOnly() bool { return d.bitmapLayers }

// DrawLayerOverlay is for a reserved rectangle with no later overlapping
// content. Keep the material and its backdrop in the raster plane. Only
// the independent artwork above them moves to the compositor.
func (d *DisplayList) DrawLayerOverlay(bounds, visible Rect, opacity float32, start time.Time, build func() *LayerScene) bool {
	if !d.layerCompositor || len(d.layers) != 0 || d.overlayBegun || d.snapshotDepth != 0 ||
		d.backSprites != nil || d.frontSprites != nil || d.paintTransform() != IdentityTransform() ||
		len(d.clipStack) == 0 || start.IsZero() || opacity <= 0 || opacity > 1 ||
		!finiteLayerValues(bounds.X, bounds.Y, bounds.Width, bounds.Height, visible.X, visible.Y, visible.Width, visible.Height, opacity) ||
		visible.Width <= 0 || visible.Height <= 0 {
		return false
	}
	clip := d.clipStack[len(d.clipStack)-1]
	viewport := Rect{Width: d.compositorSize.Width, Height: d.compositorSize.Height}
	if !displayListRectsEqual(clip.rect, bounds) || !displayListRectsEqual(intersectRects(bounds, visible), visible) ||
		!displayListRectsEqual(intersectRects(visible, viewport), visible) {
		return false
	}
	depth := 0
	for i := range d.commands {
		switch d.commands[i].kind {
		case displayCommandBeginOpacity, displayCommandBeginEdgeFade:
			depth++
		case displayCommandEndOpacity, displayCommandEndEdgeFade:
			depth--
		}
	}
	if depth != 0 {
		return false
	}
	// Intersecting a rounded ancestor with a central gap often yields a
	// plain rectangle. A remaining bevel or rounded corner needs raster paint.
	if len(clip.points) > 0 {
		corners := IdentityTransform().RectPolygon(bounds)
		if len(clip.points) != len(corners) {
			return false
		}
		for i, p := range clip.points {
			if !displayListFloatsEqual(p.X, corners[i].X) || !displayListFloatsEqual(p.Y, corners[i].Y) {
				return false
			}
		}
	}
	scene := build()
	if scene == nil || len(scene.items) == 0 {
		return false
	}
	d.layers = append(d.layers, layerPresentation{scene: scene, front: true, rect: bounds, base: visible, scale: 1, opacity: opacity, start: start})
	return true
}

// LayerRecorder accepts a bounded subset of a passive display list. A single
// unsupported operation rejects the whole scene, never part of a subtree.
type LayerRecorder struct {
	scene                                            LayerScene
	parent, next, keys, bytes, pathElements, repeats int
	failed                                           bool
}

const (
	maxLayerScenes     = 4
	maxSceneLayers     = 256
	maxSceneKeys       = 2048
	maxSceneImageBytes = 16 << 20
	maxSceneRepeats    = 4096
)

// Paint records a separate, neutral pose. The caller retains the ordinary
// drawing path for captures, renderer changes and unsupported commands.
func (r *LayerRecorder) Paint(scale float32, draw func(*DisplayList)) *LayerScene {
	*r = LayerRecorder{}
	list := &DisplayList{RasterScale: scale}
	draw(list)
	r.flush(list)
	if r.failed || r.parent != 0 || len(r.scene.items) == 0 {
		return nil
	}
	// A single static texture can carry the window fill below a second,
	// animated surface. It does not need a synthetic animation clock.
	first := r.scene.items[0]
	if r.keys == 0 && (len(r.scene.items) != 1 || first.image == nil) {
		return nil
	}
	if first.tile && len(r.scene.items) != 1 {
		return nil
	}
	scene := &LayerScene{items: r.scene.items}
	scene.prepareTextures()
	return scene
}

// Reject cancels the entire recording when a producer cannot encode a
// node faithfully. Paint returns nil so the caller can sample it normally.
func (r *LayerRecorder) Reject() { r.failed = true }

// Group does not flatten children. In particular, opacity must affect
// overlapping children together and every child keeps its own pivot.
func (r *LayerRecorder) Group(list *DisplayList, pivot Point, animation LayerAnimation, draw func()) {
	r.flush(list)
	r.keys += len(animation.Frames)
	if r.failed || len(r.scene.items) >= maxSceneLayers || r.keys > maxSceneKeys || !finiteLayerValues(pivot.X, pivot.Y) || !animation.valid() {
		r.failed = true
		return
	}
	parent := r.parent
	animation.Frames = slices.Clone(animation.Frames)
	r.scene.items = append(r.scene.items, layerItem{parent: parent, rect: Rect{X: pivot.X, Y: pivot.Y}, animation: animation})
	r.parent = len(r.scene.items)
	draw()
	r.flush(list)
	r.parent = parent
}

// Key times must normalize to an increasing sequence in [0,1].
func (a LayerAnimation) valid() bool {
	if len(a.Frames) < 2 || a.Frames[0].At != 0 || a.Offset < 0 {
		return false
	}
	for i, k := range a.Frames {
		// Let the bounded software sampler clamp overshoot if a native
		// curve could invert scale or extrapolate a path outside its atlas.
		if i > 0 && k.Cubic && k.ControlY1 > 1 {
			prev := a.Frames[i-1]
			peak := func(a, b float32) float32 { return a + (b-a)*k.ControlY1 }
			if peak(prev.Scale, k.Scale) < 0 || peak(prev.Progress, k.Progress) < 0 || peak(prev.Progress, k.Progress) > 1 || peak(prev.Opacity, k.Opacity) < 0 || peak(prev.Opacity, k.Opacity) > 1 {
				return false
			}
		}
		if i > 0 && k.At <= a.Frames[i-1].At || k.Opacity < 0 || k.Opacity > 1 || k.Scale < 0 || k.Progress < 0 || k.Progress > 1 {
			return false
		}
		if !finiteLayerValues(k.ControlY1, k.ControlY2, k.X, k.Y, k.Scale, k.Rotation, k.Opacity, k.Progress) {
			return false
		}
	}
	return true
}

// Core Animation rejects invalid positions with an Objective-C exception.
func finiteLayerValues(values ...float32) bool {
	for _, v := range values {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return true
}

// A cropped atlas, transformed image or nested clip cannot be treated as
// an ordinary texture. Reject the whole scene rather than lose its mask.
func (r *LayerRecorder) flush(list *DisplayList) {
	if r.failed || list.paintTransform() != IdentityTransform() {
		r.failed = true
		return
	}
	for ; r.next < len(list.commands); r.next++ {
		c := &list.commands[r.next]
		if len(r.scene.items) >= maxSceneLayers || c.transformed || !finiteLayerValues(c.rect.X, c.rect.Y, c.rect.Width, c.rect.Height, c.radius, c.stroke) {
			r.failed = true
			return
		}
		switch c.kind {
		case displayCommandDrawImage:
			if c.image == nil || c.imageSource != (Rect{}) || c.rotation != 0 || c.radius != 0 {
				r.failed = true
				return
			}
			r.bytes += len(c.image.NativePixels())
			if r.bytes > maxSceneImageBytes {
				r.failed = true
				return
			}
		case displayCommandFillRoundedRect, displayCommandStrokeRoundedRect:
		default:
			r.failed = true
			return
		}
		r.scene.items = append(r.scene.items, layerItem{parent: r.parent, rect: c.rect, radius: c.radius, stroke: c.stroke, color: c.color, image: c.image})
	}
}

// Independent scenes can share a transparent window until raster painting
// begins. Never insert a new scene beneath an existing foreground plane.
func (d *DisplayList) SupportsLayerScene(bounds Rect) bool {
	if !d.layerCompositor || len(d.layers) >= maxLayerScenes || d.clearColor.A != 0 || d.overlayBegun || d.snapshotDepth != 0 || d.backSprites != nil || d.frontSprites != nil {
		return false
	}
	if n := len(d.layers); n > 0 && (d.layers[n-1].front || d.layers[n-1].base != (Rect{})) {
		return false
	}
	m := d.paintTransform()
	if m.A <= 0 || m.A != m.D || m.B != 0 || m.C != 0 || !m.Finite() || bounds.Width <= 0 || bounds.Height <= 0 {
		return false
	}
	for _, c := range d.commands {
		if c.kind != displayCommandSetClipRect && c.kind != displayCommandClearClip {
			return false
		}
	}
	viewport := Rect{Width: d.compositorSize.Width, Height: d.compositorSize.Height}
	if viewport.Width <= 0 || viewport.Height <= 0 {
		return false
	}
	target := m.Bounds(bounds)
	if !finiteLayerValues(target.X, target.Y, target.Width, target.Height) || target.Width <= 0 || target.Height <= 0 {
		return false
	}
	if len(d.clipStack) > 0 {
		clip := d.clipStack[len(d.clipStack)-1]
		if len(clip.points) != 0 || clip.rect != intersectRects(target, viewport) {
			return false
		}
	}
	return true
}

// The start time survives foreground repaints and reconstruction on a new display.
func (d *DisplayList) DrawLayerScene(bounds Rect, scene *LayerScene, start time.Time) bool {
	if scene == nil || len(scene.items) == 0 || start.IsZero() || !d.SupportsLayerScene(bounds) {
		return false
	}
	d.layers = append(d.layers, layerPresentation{scene: scene, start: start, rect: d.paintTransform().Bounds(bounds), scale: d.paintTransform().A, opacity: 1})
	return true
}
