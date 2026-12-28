package window

import (
	"image"
	"math"
	"testing"
	"time"
)

// A scrolling selection must coexist with the backdrop, header, footer
// and independent foreground particles without moving its text below them.
func TestLayerUnderlayPaintOrder(t *testing.T) {
	bounds := Rect{Width: 400, Height: 200}
	scene := &LayerScene{items: []layerItem{{rect: bounds}}}
	start := time.Now()
	d := &DisplayList{layerCompositor: true, compositorSize: Size{Width: 400, Height: 200}, RasterScale: 1.5}
	add := func(fill, clip Rect, radius float32, alpha uint8) {
		t.Helper()
		d.FillRoundedRect(fill, radius, Color{G: 33, A: alpha})
		d.PushClipRect(fill)
		corner := float32(0)
		if fill == clip {
			corner = radius
		}
		d.PushClipRoundedRect(clip, corner)
		if !d.DrawLayerUnderlay(clip, corner, .55, start, func() *LayerScene { return scene }) {
			t.Fatalf("rejected %v", clip)
		}
		d.PopClipRect()
		d.PopClipRect()
	}
	add(bounds, bounds, 14, 255)
	header := Rect{X: 10, Y: 10, Width: 380, Height: 40}
	gap := Rect{X: 102.5, Y: 10, Width: 270.5, Height: 40}
	add(header, gap, 10, 112)
	row := Rect{X: 10, Y: 56, Width: 380, Height: 40}
	d.PushClipRect(Rect{X: 10, Y: 52, Width: 380, Height: 108})
	add(row, row, 8, 180)
	label := Rect{X: 30, Y: 64, Width: 120, Height: 20}
	textIndex := len(d.commands)
	d.FillRect(label, Color{A: 255})
	d.PopClipRect()
	d.FillRect(Rect{X: 13, Y: 140, Width: 80, Height: 50}, Color{A: 255})
	index := len(d.commands)
	footer := Rect{Y: 160, Width: 400, Height: 40}
	add(footer, Rect{X: 100, Y: 160, Width: 200, Height: 40}, 0, 255)
	if len(d.layers) != 4 || d.layers[0].radius != 14 || d.layers[1].base != header || d.layers[1].rect != gap || d.layers[1].opacity != .55 || d.layers[1].fill.A != 112 || d.layers[1].baseRadius != 10 {
		t.Fatal("surface fill, clipping or opacity lost")
	}
	if d.layers[2].base != row || d.layers[2].radius != 8 || d.layers[2].start != start || d.layers[3].base != footer ||
		d.commands[textIndex].rect != label || d.commands[textIndex].color.A != 255 {
		t.Fatal("row, label or footer changed planes")
	}
	if d.commands[0].color.A != 0 || d.commands[index].kind != displayCommandClearRect || d.commands[index].rect != footer || d.commands[index-1].color.A != 255 {
		t.Fatal("opaque footer failed to mask the row at the original draw position")
	}
	atlas, err := NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, 2, 2)))
	if err != nil {
		t.Fatal(err)
	}
	segment := SpriteTranslation{Plane: SpriteBehindContent, Duration: time.Second, SampledAt: start}
	if d.DrawMovingSprites(bounds, atlas, nil, segment) {
		t.Fatal("conflicting background plane accepted")
	}
	segment.Plane = SpriteAboveContent
	if !d.DrawMovingSprites(bounds, atlas, nil, segment) {
		t.Fatal("foreground sprites blocked by the underlay")
	}
	d.reset()
	if len(d.layers) != 0 || d.frontSprites != nil {
		t.Fatal("reset retained a surface")
	}
}

// A static image near the header can share the base plane with an animated
// translucent row while retaining the original placement at fractional DPI.
func TestLayerStaticBackground(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		img, err := NewImageFromPackedRGBA(image.NewRGBA(image.Rect(0, 0, int(128*scale), int(32*scale))))
		if err != nil {
			t.Fatal(err)
		}
		var recorder LayerRecorder
		header := Rect{X: 5, Width: 310, Height: 32}
		scene := recorder.Paint(scale, func(d *DisplayList) { d.DrawImage(img, header) })
		if scene == nil || scene.items[0].rect != header || recorder.keys != 0 {
			t.Fatalf("static drawing lost at %g", scale)
		}
		defer scene.Close()
		list := &DisplayList{compositorSize: Size{Width: 320, Height: 160}, layerCompositor: true, RasterScale: scale}
		base := Rect{Width: 320, Height: 160}
		list.FillRoundedRect(base, 10, Color{A: 255})
		list.PushClipRoundedRect(base, 10)
		if !list.DrawLayerUnderlay(base, 10, 1, time.Now(), func() *LayerScene { return scene }) || !list.trackDrawing {
			t.Fatal("static drawing blocked retained updates")
		}
		list.PopClipRect()
		row := Rect{X: 8, Y: 40, Width: 304, Height: 44}
		list.FillRoundedRect(row, 6, Color{A: 128})
		list.PushClipRoundedRect(row, 6)
		if !list.DrawLayerUnderlay(row, 6, 1, time.Now(), func() *LayerScene { return scene }) || list.layers[1].fill.A != 128 {
			t.Fatal("translucent row could not move with its fill")
		}
		if recorder.Paint(scale, func(d *DisplayList) { d.DrawImage(img, header); d.DrawImage(img, row) }) != nil {
			t.Fatal("promoted multiple static images")
		}
	}
}

// No layer, fill or clip can move across a conflicting command. Rejection
// before recording is important for frames rendered on the ordinary path.
func TestLayerUnderlayFallback(t *testing.T) {
	for _, problem := range []string{"translucent", "rounded", "fractional", "material", "clip", "transform", "opacity", "snapshot", "partial", "disabled", "invalid", "recording"} {
		t.Run(problem, func(t *testing.T) {
			d := &DisplayList{layerCompositor: true, compositorSize: Size{Width: 400, Height: 200}, RasterScale: 1.25}
			rect := Rect{X: 16, Y: 120, Width: 360, Height: 40}
			color := Color{A: 255}
			radius := float32(0)
			switch problem {
			case "translucent":
				color.A = 48
			case "rounded":
				radius = 4
			case "fractional":
				rect.Y++
			case "material":
				d.appendCommand(displayCommand{kind: displayCommandFloatingMaterial, rect: rect})
			case "clip":
				d.PushClipRect(Rect{X: 20, Y: 120, Width: 40, Height: 40})
			case "transform":
				d.PushTransform(RotationTransform(.1))
			case "opacity":
				d.BeginOpacity(rect, .6)
			case "snapshot":
				d.snapshotDepth = 1
			case "partial":
				d.SetDamage(rect)
			case "disabled":
				d.layerCompositor = false
			}
			d.FillRect(rect, Color{R: 80, A: 255})
			index := len(d.commands)
			d.FillRoundedRect(rect, radius, color)
			d.PushClipRoundedRect(rect, radius)
			opacity := float32(1)
			if problem == "invalid" {
				opacity = float32(math.NaN())
			}
			called := false
			ok := d.DrawLayerUnderlay(rect, radius, opacity, time.Now(), func() *LayerScene { called = true; return nil })
			if ok || called != (problem == "recording") || len(d.layers) != 0 || d.commands[index].color != color || d.commands[index].kind != displayCommandFillRoundedRect {
				t.Fatal("unsafe underlay changed the frame")
			}
		})
	}
}

// A path shares the original group's clock, while the outline and stroke
// retain their own measured boxes. Reject an over-budget expansion atomically.
func TestLayerSceneMorphAndStroke(t *testing.T) {
	var recorder LayerRecorder
	rect := Rect{X: 2, Y: 4, Width: 16, Height: 20}
	color := Color{A: 159}
	path := []LayerPathElement{{Op: LayerMove}, {Op: LayerQuad, From: [6]float32{0, 0, 1, 1}, To: [6]float32{.5, 0, 1, 1}}, {Op: LayerClose}}
	record := func(n int) *LayerScene {
		a := LayerAnimation{Loop: true, Offset: time.Second, Frames: []LayerKeyframe{{Scale: 1, Opacity: 1}, {At: time.Second, Scale: 1, Opacity: 1, Progress: .8}}}
		return recorder.Paint(2, func(d *DisplayList) {
			recorder.Group(d, Point{}, a, func() {
				d.StrokeRoundedRect(rect, 2, .625, color)
				for range n {
					recorder.Morph(d, rect, color, path)
				}
			})
		})
	}
	s := record(1)
	if s == nil || len(s.items) != 3 || s.items[1].stroke != .625 || s.items[2].animation.Frames[1].Progress != .8 || s.items[2].animation.Offset != time.Second || s.items[2].parent != 1 {
		t.Fatal("path or stroke lost")
	}
	path[1].To[0] = .9
	if s.items[2].path[1].To[0] != .5 {
		t.Fatal("path geometry aliased")
	}
	path = make([]LayerPathElement, 128)
	for i := range path {
		path[i].Op = LayerMove
	}
	if record(33) != nil {
		t.Fatal("expanded paths exceeded the scene budget")
	}
}

// A shape under a moving group must not inherit the group's progress.
func TestLayerSceneFilledPath(t *testing.T) {
	var r LayerRecorder
	box := Rect{X: -4.5, Y: 2, Width: 20, Height: 12}
	ink := Color{G: 192, A: 126}
	a := LayerAnimation{Frames: []LayerKeyframe{{Scale: 1, Opacity: 1}, {At: time.Second, Scale: 1, Opacity: 1, Progress: 1}}}
	path := []LayerPathElement{{Op: LayerMove}, {Op: LayerLine, From: [6]float32{1, .75}}, {Op: LayerClose}}
	record := func(n int) *LayerScene {
		return r.Paint(1.5, func(d *DisplayList) {
			r.FillPath(d, box, ink, path)
			r.Group(d, Point{}, a, func() {
				d.FillRect(box, ink)
				r.FillPath(d, Rect{Width: 20}, ink, path)
				for range n {
					r.FillPath(d, box, ink, path)
				}
			})
		})
	}
	scene := record(1)
	if scene == nil || len(scene.items) != 4 || scene.items[0].parent != 0 || scene.items[2].color != ink || r.pathElements != 6 {
		t.Fatal("static and moving shapes lost their ordering or accounting")
	}
	last := scene.items[3]
	path[1].From[1] = float32(math.NaN())
	if last.parent != 2 || last.rect != box || last.color != ink || len(last.animation.Frames) != 0 || last.path[1].From[1] != .75 {
		t.Fatal("static path changed geometry, clock or parent")
	}
	if record(1) != nil {
		t.Fatal("accepted a non-finite outline")
	}
	path = make([]LayerPathElement, 128)
	for i := range path {
		path[i].Op = LayerMove
	}
	if record(63) == nil || record(64) != nil || !r.PathCapacityReached() {
		t.Fatal("static paths must count once against the expanded segment limit")
	}
}

// Collapsed children consume neither a path slot nor the parent's keys.
func TestLayerSceneCollapsedMorph(t *testing.T) {
	var r LayerRecorder
	a := LayerAnimation{Frames: []LayerKeyframe{{Scale: 1, Opacity: 1}, {At: time.Second, Scale: 1, Opacity: 1, Progress: 1}}}
	path := []LayerPathElement{{Op: LayerMove}, {Op: LayerLine}, {Op: LayerClose}}
	box := Rect{Width: 40, Height: 16}
	ink := Color{A: 255}
	scene := r.Paint(1.5, func(d *DisplayList) {
		r.Group(d, Point{}, a, func() {
			d.FillRect(box, ink)
			for range maxSceneLayers {
				r.Morph(d, Rect{Width: 40}, ink, path)
				r.Morph(d, Rect{Height: 16}, ink, path)
			}
			r.Morph(d, box, ink, path)
		})
	})
	if scene == nil || len(scene.items) != 3 || scene.items[1].color != ink || len(scene.items[2].animation.Frames) != 2 || r.pathElements != 6 {
		t.Fatal("collapsed morph rejected the scene or consumed path capacity")
	}
}

// A moving gap can change the raster coverage without changing either the
// number of scenes or the bit that tracks the presence of a backdrop.
func TestLayerUnderlayDamage(t *testing.T) {
	size := Size{Width: 600, Height: 240}
	p := layerPresentation{scene: &LayerScene{}, rect: Rect{X: 40, Y: 12, Width: 300, Height: 36}, scale: 1, opacity: 1}
	makeFrame := func(x float32) *DisplayList {
		d := &DisplayList{compositorSize: size, layers: []layerPresentation{p}}
		d.FillRect(Rect{X: x, Y: 100, Width: 4, Height: 4}, Color{A: 255})
		return d
	}
	previous, next := makeFrame(30), makeFrame(31)
	var regions [4]Rect
	if len(next.animationDamage(previous, 1.5, regions[:0])) != 1 {
		t.Fatal("stable underlay disabled sparse foreground updates")
	}
	// A different selection can restart the same animation at exactly
	// the same position, without changing the scene pointer.
	next.layers[0].start = p.start.Add(time.Millisecond)
	if len(next.animationDamage(previous, 1.5, regions[:0])) != 0 {
		t.Fatal("restarted animation reused the old raster coverage")
	}
	next.layers[0].start = p.start
	next.layers[0].rect.X += 12
	if len(next.animationDamage(previous, 1.5, regions[:0])) != 0 {
		t.Fatal("moving a surface reused the old raster coverage")
	}
}
