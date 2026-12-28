package window

import (
	"image"
	"math"
	"testing"
	"time"
)

// A local repeat can have siblings and a moving parent. The final partial
// cell must share its parent's clip without making the whole scene a tile.
func TestLayerLocalTile(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		size := int(32 * scale)
		img, err := NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, size, size)))
		if err != nil {
			t.Fatal(err)
		}
		animation := LayerAnimation{Frames: []LayerKeyframe{{Opacity: 1, Scale: 1}, {At: time.Second, X: -32, Opacity: 1, Scale: 1}}}
		var r LayerRecorder
		build := func(rect Rect) *LayerScene {
			return r.Paint(scale, func(list *DisplayList) {
				list.FillRect(rect, Color{A: 255})
				r.Group(list, Point{}, animation, func() {
					r.TileRegion(list, img, Size{Width: 32, Height: 32}, rect)
				})
				list.FillRect(rect, Color{A: 255})
			})
		}
		rect := Rect{X: 4, Y: 12, Width: 73, Height: 25}
		scene := build(rect)
		if scene == nil || len(scene.items) != 4 || scene.items[2].tile || scene.items[2].parent != 2 || scene.items[2].tileBounds != rect || scene.items[3].parent != 0 {
			t.Fatalf("lost field or paint order at scale %g", scale)
		}
		if r.bytes != size*size*4 || r.repeats != 3 {
			t.Fatal("incorrect texture or repeat budget", r.bytes, r.repeats)
		}
		rect.X += .25
		if build(rect) != nil || build(Rect{Width: 4097, Height: 4097}) != nil || build(Rect{}) != nil {
			t.Fatal("expected raster fallback for fractional, excessive or empty repeats")
		}
		scene = r.Paint(scale, func(list *DisplayList) {
			r.Group(list, Point{}, animation, func() {
				for range 2 {
					r.TileRegion(list, img, Size{Width: 32, Height: 32}, Rect{Width: 2048, Height: 1088})
				}
			})
		})
		if scene != nil {
			t.Fatal("sibling drawings bypassed the shared repeat budget")
		}
	}
}

// A clip shares its atlas with the producer but owns its sequence of cells.
func TestLayerAtlasBoundsAndOwnership(t *testing.T) {
	img, err := NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, 16, 8)))
	if err != nil {
		t.Fatal(err)
	}
	clip := LayerAtlas{Columns: 4, Rows: 2, Frames: []int{7, 2, 0}, Step: 100 * time.Millisecond, Offset: 15 * time.Millisecond, Loop: true}
	var recorder LayerRecorder
	build := func() *LayerScene {
		return recorder.Paint(1.5, func(list *DisplayList) { recorder.Atlas(list, Rect{Width: 20, Height: 10}, img, clip) })
	}
	scene := build()
	clip.Frames[0] = 8
	if scene == nil || len(scene.items) != 1 || scene.items[0].image != img || scene.items[0].atlas.Frames[0] != 7 || build() != nil {
		t.Fatal("invalid atlas accepted or sequence shared")
	}
	clip.Frames = []int{1, 2}
	clip.Rows = 3
	if build() != nil {
		t.Fatal("fractional source cells must keep raster sampling")
	}
	clip.Rows = 2
	clip.Frames = make([]int, maxSceneKeys+1)
	if build() != nil {
		t.Fatal("atlas bypassed keyframe budget")
	}
}

// The reserved area can move above a material only if it remains fully
// visible. Rounded corners, transforms and captures need ordinary paint.
func TestLayerOverlayReservedGap(t *testing.T) {
	scene := &LayerScene{items: []layerItem{{}}}
	start := time.Now()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		r := Rect{X: 50, Y: 160, Width: 100, Height: 40}
		visible := Rect{X: 50, Y: 161, Width: 100, Height: 38}
		list := &DisplayList{layerCompositor: true, compositorSize: Size{Width: 200, Height: 200}, RasterScale: scale}
		list.PushClipRoundedRect(Rect{Width: 200, Height: 200}, 14)
		list.PushClipRect(r)
		try := func() bool { return list.DrawLayerOverlay(r, visible, 1, start, func() *LayerScene { return scene }) }
		list.snapshotDepth = 1
		if try() {
			t.Fatal("promoted a snapshot")
		}
		list.snapshotDepth = 0
		list.BeginOpacity(r, .8)
		if try() {
			t.Fatal("promoted outside a translucent group")
		}
		list.EndOpacity(r, .8)
		list.PushTransform(TranslationTransform(0, 2))
		if try() {
			t.Fatal("promoted a transformed gap")
		}
		list.PopTransform()
		if !try() || try() || list.layers[0].base != visible || list.layers[0].rect != r || list.spritePlanes() != layerOverlay {
			t.Fatalf("scale %g: overlay did not preserve the gap", scale)
		}
		list.layers = nil
		list.PopClipRect()
		r.X, visible.X = 0, 0
		list.PushClipRect(r)
		if try() {
			t.Fatal("promoted across rounded corner")
		}
	}
}

// Groups and their interleaved siblings need the same z-order in native
// playback. Exercise an off-center pivot, nested transforms and a texture.
func TestLayerSceneOrdering(t *testing.T) {
	img, err := NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, 4, 8)))
	if err != nil {
		t.Fatal(err)
	}
	var record LayerRecorder
	a := LayerAnimation{Loop: true, Offset: time.Millisecond * 300, Frames: []LayerKeyframe{
		{Scale: 1, Opacity: 1}, {At: time.Second, X: -3, Y: 1, Rotation: 2 * math.Pi, Scale: 2, Opacity: .5},
	}}
	rect := Rect{X: 4, Y: 5, Width: 8, Height: 12}
	scene := record.Paint(2, func(list *DisplayList) {
		fill := func() { list.FillRoundedRect(rect, 2, Color{G: 33, A: 255}) }
		fill()
		record.Group(list, Point{X: 7, Y: 12}, a, func() {
			fill()
			record.Group(list, Point{X: 15, Y: 9}, a, func() { list.DrawImage(img, rect) })
			fill()
		})
		fill()
	})
	if scene == nil || len(scene.items) != 7 {
		t.Fatal("missing recorded layers")
	}
	for i, parent := range []int{0, 0, 2, 2, 4, 2, 0} {
		if scene.items[i].parent != parent {
			t.Fatalf("item %d has parent %d", i, scene.items[i].parent)
		}
	}
	a.Frames[1].X = 12
	record.Paint(1, func(*DisplayList) {})
	if scene.items[1].rect.X != 7 || scene.items[3].animation.Frames[1].X != -3 || scene.items[4].image != img || scene.items[6].radius != 2 {
		t.Fatal("layer data changed after recording")
	}

	start := time.Now()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		list := &DisplayList{compositorSize: Size{Width: 500 * scale, Height: 96 * scale}, layerCompositor: true, RasterScale: 2}
		bounds := Rect{Width: 500, Height: 136}
		list.PushClipRect(Rect{Width: 500 * scale, Height: 96 * scale})
		list.PushTransform(ScaleTransform(scale, scale).Then(TranslationTransform(0, -40*scale)))
		list.PushClipRect(bounds)
		if !list.DrawLayerScene(bounds, scene, start) || list.layers[0].rect != (Rect{Y: -40 * scale, Width: 500 * scale, Height: 136 * scale}) || list.layers[0].scale != scale || list.layers[0].start != start {
			t.Fatalf("clipped scene at density %g lost logical geometry", scale)
		}
		if list.SupportsSpritePlane(bounds) {
			t.Fatal("stacked competing planes")
		}
		for i := 1; i < maxLayerScenes; i++ {
			at := start.Add(time.Duration(i) * time.Second)
			if !list.DrawLayerScene(bounds, scene, at) || list.layers[i].start != at || list.layers[0].start != start {
				t.Fatal("stacking a transient scene changed the backdrop clock")
			}
		}
		if list.DrawLayerScene(bounds, scene, start) {
			t.Fatal("exceeded the native scene limit")
		}
		list.SetNativeDamage(rect)
		previous := list.resolveSpriteDamage(0)
		if previous == 0 || list.NativeDamage() != (Rect{}) {
			t.Fatal("promotion retained raster pixels")
		}
		list.reset()
		list.SetNativeDamage(rect)
		if len(list.layers) != 0 || list.resolveSpriteDamage(previous) != 0 || list.NativeDamage() != (Rect{}) {
			t.Fatal("stale layer ownership after fallback")
		}
	}
}

// Reject a complete pass when any subtree cannot be represented, even
// when a valid animated sibling was already recorded.
func TestLayerSceneFallback(t *testing.T) {
	r := Rect{Width: 32, Height: 16}
	a := LayerAnimation{Frames: []LayerKeyframe{{Opacity: 1, Scale: 1}, {At: time.Second, Scale: 1}}}
	var recorder LayerRecorder
	for name, paint := range map[string]func(*DisplayList){
		"clip": func(d *DisplayList) { d.PushClipRect(r); d.PopClipRect() },
		"transform": func(d *DisplayList) {
			d.PushTransform(RotationTransform(.2))
			d.FillRoundedRect(r, 0, Color{A: 255})
			d.PopTransform()
		},
		"opacity": func(d *DisplayList) { d.BeginOpacity(r, .5); d.EndOpacity(r, .5) },
		"layer limit": func(d *DisplayList) {
			for range maxSceneLayers {
				d.FillRoundedRect(r, 0, Color{A: 255})
			}
		},
		"invalid pivot": func(d *DisplayList) { recorder.Group(d, Point{Y: float32(math.NaN())}, a, func() {}) },
		"invalid time": func(d *DisplayList) {
			recorder.Group(d, Point{}, LayerAnimation{Frames: []LayerKeyframe{{}, {}}}, func() {})
		},
		"key limit": func(d *DisplayList) {
			recorder.Group(d, Point{}, LayerAnimation{Frames: make([]LayerKeyframe, maxSceneKeys)}, func() {})
		},
	} {
		scene := recorder.Paint(1, func(d *DisplayList) {
			recorder.Group(d, Point{}, a, func() { d.FillRoundedRect(r, 0, Color{A: 255}) })
			paint(d)
		})
		if scene != nil {
			t.Errorf("%s partially promoted", name)
		}
	}
	d := &DisplayList{compositorSize: Size{Width: 32, Height: 16}}
	if d.SupportsLayerScene(r) {
		t.Fatal("unsupported renderer promoted")
	}
	d.layerCompositor = true
	for _, preceding := range []layerPresentation{{front: true}, {base: r}} {
		d.layers = []layerPresentation{preceding}
		if d.SupportsLayerScene(r) {
			t.Fatal("inserted a scene behind a foreground or a material surface")
		}
	}
	d.layers = nil
	d.PushClipRoundedRect(r, 3)
	if d.SupportsLayerScene(r) {
		t.Fatal("rounded clip lost")
	}
	d.PopClipRect()
	d.FillRoundedRect(r, 0, Color{A: 255})
	if d.SupportsLayerScene(r) {
		t.Fatal("existing paint reordered")
	}
}
