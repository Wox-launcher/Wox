package woxview

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"golang.org/x/image/vector"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Compare the compact representation with independently expanded cubics.
// Include partially clipped, overlapping, fractional and offscreen fills.
func TestDrawingCircleFills(t *testing.T) {
	const doc = `{"version":1,"root":{"type":"drawing","props":{"width":16,"height":12,
		"clipPath":[{"op":"M","values":[0,0]},{"op":"L","values":[16,0]},{"op":"L","values":[0,12]},{"op":"Z"}],
		"items":[{"kind":"circle","x":-1,"y":2,"radius":4.25,"fill":"#ee557785"},
			{"kind":"circle","x":4.3,"y":4.5,"radius":3.89,"fill":"#66ccff8a"},
			{"kind":"circle","x":8,"y":4,"radius":3,"fill":"#ffaa3355"},
			{"kind":"circle","x":31,"y":4,"radius":2}]}}}`
	dec, err := ParseDecoration([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	packed := dec.tree.Root.Props.(*DrawingProps)
	full := mustParse(t, doc).Root.Props.(*DrawingProps)
	if len(packed.circles) != 4 || packed.Items != nil || full.Items[0].outline != nil || packed.digest != full.digest {
		t.Fatal("circle representation or image identity changed")
	}
	ref := mustParse(t, doc).Root.Props.(*DrawingProps)
	for i := range ref.Items {
		a := &ref.Items[i]
		a.Kind = DrawingEllipse
		a.RadiusX, a.RadiusY, a.Radius = a.Radius, a.Radius, 0
	}
	if err := ref.prepare(); err != nil {
		t.Fatal(err)
	}
	if packed.work != ref.work || packed.cost != ref.cost {
		t.Fatal("circle fills bypassed the work budget")
	}
	for _, density := range []float64{1, 1.25, 1.5, 2, 2.625} {
		d := drawingPainter{density: density}
		want := d.render(ref)
		for _, p := range []*DrawingProps{packed, full} {
			if !bytes.Equal(d.render(p).Pix, want.Pix) {
				t.Fatalf("circle pixels changed at %g", density)
			}
		}
	}
	stroked, err := ParseDecoration([]byte(strings.Replace(doc, `"radius":2`, `"radius":2,"stroke":{"width":1}`, 1)))
	if err != nil || len(stroked.tree.Root.Props.(*DrawingProps).Items) != 4 {
		t.Fatal("stroked circle lost its outline", err)
	}
}

// A static header follows its window width. Resizing and moving between
// displays must each replace the scene and release its previous reservation.
func TestDrawingStaticBackground(t *testing.T) {
	const doc = `{"version":1,"root":{"type":"stack","children":[{"type":"drawing","props":{
		"width":80,"height":20,"style":{"left":0,"right":0,"top":0,"height":20},
		"items":[{"kind":"circle","x":32,"y":10,"radius":5}]}}]}}`
	d, err := ParseDecoration([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if !d.staticDrawing || d.tile || d.CanCompose() {
		t.Fatal("static header should only compose as a window background")
	}
	budget := &widget.ImageBudget{Limit: 80 * 20 * 4 * 4}
	p := NewDecorationPainter(nil, budget)
	r := ui.Rect{Width: 100, Height: 80}
	props := BuildProps{DisplayScale: 1.25}
	first := p.backdropFor(d, props, r)
	charge := budget.Used()
	if first == nil || charge == 0 || p.backdropFor(d, props, r) != first {
		t.Fatal("static recording not reused")
	}
	r.Width += 40
	second := p.backdropFor(d, props, r)
	if second == nil || second == first || budget.Used() != charge {
		t.Fatal("static scene did not follow the resized window")
	}
	props.DisplayScale = 2
	if next := p.backdropFor(d, props, r); next == nil || next == second || budget.Used() != budget.Limit {
		t.Fatal("static scene retained a previous display's pixels")
	}
	p.Close()
	if budget.Used() != 0 {
		t.Fatal("closed background retained its reservation")
	}
}

const drawingExample = `{"version":1,"root":{"type":"drawing","props":{
 "width":64,"height":32,
 "symbols":[{"name":"dot","width":8,"height":8,"items":[{"kind":"circle","x":4,"y":4,"radius":3,"fill":"#ff0000"}]}],
 "items":[
 {"kind":"ellipse","x":17,"y":16,"radiusX":15,"radiusY":13,"fill":"#0000ff","pattern":"dot"},
 {"kind":"use","symbol":"dot","x":32,"y":8},
 {"kind":"use","symbol":"dot","x":40,"y":4,"rotate":90,"scale":2,"tint":"#00ff00"},
 {"kind":"arc","x":48,"y":16,"radius":12,"sweep":90,"stroke":{"width":3,"color":"#ffffff","cap":"round"}},
 {"kind":"path","path":[{"op":"M","values":[35,22]},{"op":"L","values":[35,28]},{"op":"L","values":[41,28]}],"stroke":{"width":2,"color":"#ffff00","join":"bevel"}}
 ]}}}`

// Exercise the public contract and the final premultiplied image together.
func TestDrawingPaint(t *testing.T) {
	tree := mustParse(t, drawingExample)
	p := tree.Root.Props.(*DrawingProps)
	for _, density := range []float64{1, 1.25, 1.5, 2, 3} {
		d := drawingPainter{density: density}
		dst := d.render(p)
		check := func(x, y int, want color.RGBA) {
			t.Helper()
			if got := dst.RGBAAt(int(float64(x)*density), int(float64(y)*density)); got != want {
				t.Errorf("scale %g at (%d,%d) got %v want %v", density, x, y, got, want)
			}
		}
		red := color.RGBA{R: 255, A: 255}
		check(12, 12, red)
		check(28, 20, red)
		check(16, 16, color.RGBA{B: 255, A: 255})
		check(4, 4, color.RGBA{})
		check(36, 12, red)
		check(48, 12, color.RGBA{G: 255, A: 255})
		check(60, 16, color.RGBA{255, 255, 255, 255})
		check(48, 4, color.RGBA{})
		check(38, 28, color.RGBA{255, 255, 0, 255})
		check(38, 25, color.RGBA{})
	}
}

// Only antialiased canvases at authored density or above can use the
// cheaper software sampling path. Tiled edges retain their usual filter.
func TestDrawingSampling(t *testing.T) {
	p := mustParse(t, drawingExample).Root.Props.(*DrawingProps)
	for _, tc := range []struct {
		density      float64
		repeat, fast bool
	}{{0.75, false, false}, {1, false, true}, {2.5, false, true}, {2.5, true, false}} {
		p.Repeat = tc.repeat
		plan := drawingPlan{props: p, density: tc.density}
		if img := plan.render(); img == nil || img.IsSupersampled() != tc.fast {
			t.Errorf("unexpected sampling for density %g repeat %v", tc.density, tc.repeat)
		}
	}
}

// The group mask clips the composed result including tinted copies and strokes.
func TestDrawingClip(t *testing.T) {
	doc := strings.Replace(drawingExample, `"width":64`, `"clipPath":[{"op":"M","values":[0,0]},{"op":"L","values":[64,0]},{"op":"L","values":[0,32]}],"width":64`, 1)
	p := mustParse(t, doc).Root.Props.(*DrawingProps)
	d := drawingPainter{density: 2}
	dst := d.render(p)
	if dst.RGBAAt(24, 24).R != 255 || dst.RGBAAt(96, 24).A != 0 || dst.RGBAAt(76, 56).A != 0 {
		t.Fatal("clip did not apply to all items")
	}
}

// Offscreen definitions must be finite and must never recursively expand.
func TestDrawingValidation(t *testing.T) {
	for _, pair := range [][2]string{
		{`"width":64`, `"width":0`},
		{`"kind":"circle"`, `"kind":"circle","pattern":"dot"`},
		{`"kind":"circle"`, `"kind":"use","symbol":"dot"`},
		{`"radius":3`, `"radius":-1`},
		{`"sweep":90`, `"sweep":450`},
		{`"symbol":"dot"`, `"symbol":"missing"`},
		{`"pattern":"dot"`, `"pattern":"missing"`},
		{`"cap":"round"`, `"cap":"bad"`},
		{`"join":"bevel"`, `"join":"bad"`},
		{`"scale":2`, `"scale":-1`},
		{`"kind":"ellipse"`, `"kind":"ellipse","rotate":10`},
		{`"op":"M"`, `"op":"Q"`},
		{`"width":64`, `"clipPath":[],"width":64`},
		{`"width":64`, `"extra":0,"width":64`},
	} {
		if _, err := Parse([]byte(strings.Replace(drawingExample, pair[0], pair[1], 1))); err == nil {
			t.Errorf("accepted %s", pair[1])
		}
	}
	a := DrawingItem{Kind: DrawingCircle, X: 1024, Y: 1024, Radius: 1024}
	p := DrawingProps{DrawingCanvas: DrawingCanvas{Width: 2048, Height: 2048, Items: []DrawingItem{a, a, a, a}}}
	if p.prepare() == nil {
		t.Fatal("unbounded overdraw")
	}
	a = DrawingItem{Kind: DrawingArc, Radius: 1, Sweep: math.NaN()}
	if a.prepare(nil) == nil {
		t.Fatal("non-finite geometry")
	}
}

// Track actual image identity, budget and theme invalidation across displays.
func TestDrawingCache(t *testing.T) {
	d, err := ParseDecoration([]byte(strings.Replace(drawingExample, "#ff0000", "$accent", 1)))
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: 64 * 32 * 4 * 4}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	b := builder{view: p.view, props: BuildProps{DisplayScale: 2}}
	b.props.Theme.Accent = ui.Color{R: 255, A: 255}
	get := func() *ui.Image {
		t.Helper()
		p.view.images.beginBuild()
		result := buildDrawing(&b, d.tree.Root, "")
		p.view.images.endBuild()
		im, ok := result.(widget.Image)
		if !ok {
			t.Fatalf("drawing not rendered: %T", result)
		}
		return im.Source
	}
	first := get()
	if first.Width != 128 || first.Height != 64 || first != get() || budget.Used() != budget.Limit {
		t.Fatal("failed to reuse raster")
	}
	b.props.Theme.Accent = ui.Color{G: 255, A: 255}
	second := get()
	if second == first || second.NativePixels()[(24*128+24)*4+1] != 255 {
		t.Fatal("stale palette")
	}
	budget.Limit *= 2
	b.props.DisplayScale = 1.25
	if third := get(); third.Width != 80 || third.Height != 40 || budget.Used() != 80*40*4 {
		t.Fatal("incorrect display scale")
	}
	p.Close()
	if budget.Used() != 0 {
		t.Fatal("leaked drawing reservation")
	}
}

// Measure both phases so reducing retained paths cannot hide a new
// per-circle allocation when a display change forces a fresh raster.
func BenchmarkDrawingCircleFills(b *testing.B) {
	items := make([]string, 512)
	for i := range items {
		items[i] = fmt.Sprintf(`{"kind":"circle","x":%d,"y":%d,"radius":1.75,"fill":"#94b1ee88"}`, i%32*8+4, i/32*8+4)
	}
	data := []byte(`{"version":1,"root":{"type":"drawing","props":{"width":256,"height":128,"items":[` + strings.Join(items, ",") + `]}}}`)
	b.Run("parse", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParseDecoration(data); err != nil {
				b.Fatal(err)
			}
		}
	})
	d, err := ParseDecoration(data)
	if err != nil {
		b.Fatal(err)
	}
	p := d.tree.Root.Props.(*DrawingProps)
	b.Run("raster", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			painter := drawingPainter{density: 2}
			painter.render(p)
		}
	})
}

// Measure a dense field of reused symbols separately from warm playback.
func BenchmarkDrawing(b *testing.B) {
	tree, err := Parse([]byte(drawingExample))
	if err != nil {
		b.Fatal(err)
	}
	p := tree.Root.Props.(*DrawingProps)
	p.Width, p.Height = 384, 128
	p.Items = nil
	for i := range 512 {
		p.Items = append(p.Items, DrawingItem{Kind: DrawingUse, Symbol: "dot", X: float64(i % 32 * 12), Y: float64(i / 32 * 8)})
	}
	if err := p.prepare(); err != nil {
		b.Fatal(err)
	}
	for _, cold := range []bool{true, false} {
		b.Run(fmt.Sprintf("cold=%t", cold), func(b *testing.B) {
			v := builder{view: NewView(), props: BuildProps{DisplayScale: 2}}
			buildDrawing(&v, tree.Root, "")
			b.ReportAllocs()
			for b.Loop() {
				if cold {
					v.view.images.releaseAll()
				}
				buildDrawing(&v, tree.Root, "")
			}
		})
	}
}

// A repeatable drawing keeps the same physical texture through a window
// resize, even when the last tile must be cropped on both axes.
func TestDrawingRepeat(t *testing.T) {
	doc := strings.Replace(drawingExample, `"width":64`, `"repeat":true,"width":64`, 1)
	tree := mustParse(t, doc)
	b := builder{view: NewView(), props: BuildProps{DisplayScale: 1}}
	painter := buildDrawing(&b, tree.Root, "").(widget.Painter)
	for _, r := range []ui.Rect{{X: 2, Y: 3, Width: 81, Height: 48}, {X: 2, Y: 3, Width: 16, Height: 16}} {
		list := &ui.DisplayList{RasterScale: 1}
		painter.Paint(list, r)
		renderer, _ := ui.NewSoftwareRenderer(100, 70)
		if err := renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		frame := renderer.RGBA()
		if frame.RGBAAt(14, 15).R != 255 || frame.RGBAAt(int(r.X+r.Width), 15).A != 0 || frame.RGBAAt(14, int(r.Y+r.Height)).A != 0 {
			t.Fatal("wrong partial tile", r)
		}
		if r.Width > 64 && frame.RGBAAt(78, 47).R != 255 {
			t.Fatal("missing repeated tile")
		}
	}
	large := &ui.DisplayList{RasterScale: 1}
	painter.Paint(large, ui.Rect{Width: 800, Height: 734})
	if large.ImageDrawCount() != 42 {
		t.Fatal("unexpected repeated draws", large.ImageDrawCount())
	}
	if b.view.images.bytes != 128*128*4 {
		t.Fatal("repeat allocated a window-sized surface")
	}
}

// Hiding a composited scene must transfer its charge exactly once.
func TestDrawingBackdrop(t *testing.T) {
	doc := strings.Replace(drawingExample, `"width":64`, `"timeline":{"duration":500,"loop":true,"keyframes":[{"at":0},{"at":500,"translateX":3}]},"width":64`, 1)
	d, err := ParseDecoration([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: 64 * 32 * 4 * 4}
	p := NewDecorationPainter(nil, budget)
	props := BuildProps{DisplayScale: 2}
	r := ui.Rect{Width: 64, Height: 32}
	scene := p.backdropFor(d, props, r)
	if scene == nil || budget.Used() != budget.Limit {
		t.Fatal("drawing not recorded")
	}
	next := p.DetachBatchedArtwork(d)
	p.Close()
	if next == nil || next.backdropFor(d, props, r) != scene || budget.Used() != budget.Limit {
		t.Fatal("cache lost on hide")
	}
	props.DisplayScale = 1
	if changed := next.backdropFor(d, props, r); changed == nil || changed == scene || budget.Used() != 64*32*4 {
		t.Fatal("wrong scale after display switch")
	}
	next.Close()
	if budget.Used() != 0 {
		t.Fatal("leaked backdrop cache")
	}
}

// A control point may lie outside the original viewport. Cropping a path
// inside a larger atlas must retain its phase and never paint a neighbor.
func TestDrawingCroppedOutline(t *testing.T) {
	path := []PathCommand{
		{Op: PathMove, Values: []float64{.625, .125}},
		{Op: PathQuad, Values: []float64{.5, -.125, .875, .25}},
		{Op: PathCubic, Values: []float64{.875, .5, .75, .5, .625, .25}},
	}
	dst := image.Rect(17, 23, 273, 151)
	img := image.NewRGBA(image.Rect(0, 0, 300, 200))
	ref := image.NewRGBA(img.Rect)
	var raster vector.Rasterizer
	rasterizeOutline(&raster, img, dst, ui.Color{R: 255, A: 255}, path, nil, 0)
	traceOutline(&raster, image.Rectangle{Max: dst.Size()}, 256, 128, path, nil, 0)
	raster.Draw(ref, dst, image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{})
	// Translating the control polygon changes float subdivision rounding by
	// one channel level at a few antialiased edge pixels only.
	for i, v := range img.Pix {
		delta := int(v) - int(ref.Pix[i])
		if delta == 0 {
			continue
		}
		pos := image.Pt(i/4%300, i/4/300)
		if !pos.In(dst) || delta < -1 || delta > 1 || ref.Pix[i] == 0 || ref.Pix[i] == 255 {
			t.Fatalf("unexpected coverage at %v: %d want %d", pos, v, ref.Pix[i])
		}
	}
}

// A non-square mark distinguishes the rotation pivot from its top-left.
// The symbol clip is local and must follow both rotated and tinted copies.
func TestDrawingInstanceTransform(t *testing.T) {
	doc := `{"version":1,"root":{"type":"drawing","props":{"width":48,"height":32,
 "symbols":[{"name":"flag","width":12,"height":8,
 "clipPath":[{"op":"M","values":[0,0]},{"op":"L","values":[6,0]},{"op":"L","values":[6,8]},{"op":"L","values":[0,8]}],
 "items":[{"kind":"path","fill":"#ff0000","path":[{"op":"M","values":[0,0]},{"op":"L","values":[12,0]},{"op":"L","values":[12,8]},{"op":"L","values":[0,8]}]}]}],
 "items":[{"kind":"use","symbol":"flag","x":2,"y":4},{"kind":"use","symbol":"flag","x":16,"y":8,"scale":2,"rotate":90,"tint":"#00ff0080"}]}}}`
	p := mustParse(t, doc).Root.Props.(*DrawingProps)
	d := drawingPainter{density: 2}
	img := d.render(p)
	if img.RGBAAt(10, 16).R != 255 || img.RGBAAt(22, 16).A != 0 || img.RGBAAt(56, 44).A != 0 {
		t.Fatal("symbol clip did not follow the local transform")
	}
	if c := img.RGBAAt(56, 20); c.G != 128 || c.A != 128 || c.R != 0 {
		t.Fatal("rotation or tint", c)
	}
}

// A cache refusal must leave the shared budget and the next build usable.
func TestDrawingBudgetFallback(t *testing.T) {
	tree := mustParse(t, drawingExample)
	b := builder{view: NewView()}
	b.view.images.budget = &widget.ImageBudget{Limit: 64*32*4 - 1}
	if _, ok := buildDrawing(&b, tree.Root, "").(widget.Container); !ok || b.view.images.budget.Used() != 0 || len(b.view.images.entries) > 0 {
		t.Fatal("partially cached an over-budget drawing")
	}
	b.view.images.budget.Limit++
	b.view.images.beginBuild()
	if _, ok := buildDrawing(&b, tree.Root, "").(widget.Image); !ok {
		t.Fatal("failed to retry drawing")
	}
	b.view.images.releaseAll()
	if b.view.images.budget.Used() != 0 {
		t.Fatal("budget leak")
	}
}

// Positioned drawings can be moved and resized many times between sweeps.
func TestDrawingFittedCache(t *testing.T) {
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[{"type":"drawing","props":{
	"width":256,"height":48,"style":{"top":0,"left":0,"right":0,"bottom":0},
	"items":[{"kind":"ellipse","x":128,"y":24,"radiusX":120,"radiusY":20,"fill":"#33669980"}]}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: 350 * 60 * 4}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	cache := &p.view.images
	paint := func(width float32, pixels int) *ui.Image {
		t.Helper()
		p.Paint(d, BuildProps{DisplayScale: 1.25}, &ui.DisplayList{}, ui.Rect{X: -500, Width: width, Height: 48}, 0, 0, 1)
		want := pixels * 60 * 4
		if len(cache.entries) != 1 || budget.Used() != want || cache.frameBytes != want || cache.limited {
			t.Fatalf("width=%g entries=%d used=%d frame=%d limited=%v want=%d", width, len(cache.entries), budget.Used(), cache.frameBytes, cache.limited, want)
		}
		for _, entry := range cache.entries {
			if entry.image.Width != pixels || entry.image.Height != 60 {
				t.Fatal("incorrect physical size")
			}
			return entry.image
		}
		return nil
	}
	for _, width := range []int{260, 268, 276} {
		if paint(float32(width), width*5/4) != paint(float32(width), width*5/4) {
			t.Fatal("identical layout rebuilt")
		}
	}
	paint(292, 320) // Over budget.
	paint(267, 320) // Fractional pixel extent.
	paint(260, 325)
	// Opening with ample headroom should still reuse the fitted image.
	budget.Limit = 1 << 20
	p.PrepareDrawings(DrawingSource{d, BuildProps{DisplayScale: 1.25}})
	if cache.prepared != nil {
		t.Fatal("duplicate preparation of retained artwork")
	}
}
