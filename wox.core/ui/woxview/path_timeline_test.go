package woxview

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// A standalone level meter uses a changing outline with a hold and a return.
func meterDocument() string {
	return fmt.Sprintf(`{"version":1,"root":{"type":"morph-path","props":{"style":{"width":100,"height":100,"color":"#ff0000"},"keyframes":[{"at":0,"path":%s},{"at":1,"path":%s}],"timeline":{"duration":1000,"loop":true,"keyframes":[{"at":0,"progress":0},{"at":400,"progress":1},{"at":600,"opacity":1},{"at":1000,"progress":0}]}}}}`, morphFrom, morphTo)
}

// Both the retained plugin and passive renderer must sample the same outline,
// without a second interpolation from the default 200 ms transition.
func TestPathTimelineParity(t *testing.T) {
	wire := meterDocument()
	v := NewView()
	// A plugin root fills its host. Give the meter the same local bounds as the theme.
	root := strings.TrimSuffix(strings.TrimPrefix(wire, `{"version":1,"root":`), "}")
	v.SetTree(mustParse(t, `{"version":1,"root":{"type":"column","children":[`+root+`]}}`))
	var events []recordedEvent
	host := layoutHost(v, &events)
	defer host.Dispose()
	start := time.Unix(123, 0)
	now := start
	host.SetAnimationClock(func() time.Time { return now })
	shape, err := ParseDecoration([]byte(wire))
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: 200 * 200 * 4}
	painter := NewDecorationPainter(nil, budget)
	defer painter.Close()
	for _, tc := range []struct {
		ms    int
		width int
	}{{0, 20}, {200, 50}, {400, 80}, {550, 80}, {800, 50}, {1000, 20}} {
		elapsed := time.Duration(tc.ms) * time.Millisecond
		now = start.Add(elapsed)
		list := &ui.DisplayList{RasterScale: 1}
		painter.Paint(shape, BuildProps{DisplayScale: 1}, list, ui.Rect{Width: 100, Height: 100}, elapsed, time.Second/60, 1)
		renderer, err := ui.NewSoftwareRenderer(100, 100)
		if err != nil {
			t.Fatal(err)
		}
		if err = renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		for _, x := range []int{tc.width - 3, tc.width + 3} {
			a := statePixel(t, host, 1.5, float32(x), 50)
			b := renderer.RGBA().RGBAAt(x, 50)
			if (a.R > 200) != (x < tc.width) || (b.R > 200) != (x < tc.width) {
				t.Fatalf("at %dms x=%d plugin=%v theme=%v", tc.ms, x, a, b)
			}
		}
		if budget.Used() != budget.Limit {
			t.Fatal("expected one cached frame per path")
		}
	}
	if shape.tree.Root.Props.(*MorphPathProps).Progress != 0 {
		t.Fatal("mutated source document")
	}
}

// A routed meter and a second independently timed shape share one layout.
// Replacing or editing poses must never freeze the path or the parent's alpha.
func TestDecorationSceneRoutedMorph(t *testing.T) {
	meter := strings.TrimSuffix(strings.TrimPrefix(meterDocument(), `{"version":1,"root":`), "}")
	meter = strings.Replace(meter, `{"at":1,"path":`, `{"at":0.5,"path":`+morphTo+`},{"at":1,"path":`, 1)
	wire := `{"version":1,"root":{"type":"stack","children":[
		{"type":"stack","key":"panel","props":{"style":{"width":100,"height":100}},"children":[` + meter + `]},
		{"type":"view","key":"mark","props":{"style":{"top":42,"width":10,"height":10,"backgroundColor":"#0000ff"},
		"timeline":{"duration":300,"keyframes":[{"at":0},{"at":300,"translateX":70}]}}}]}}`
	d, err := ParseDecoration([]byte(wire))
	if err != nil {
		t.Fatal(err)
	}
	var fade Timeline
	if err := json.Unmarshal([]byte(`{"duration":500,"keyframes":[{"at":0,"opacity":0},{"at":500,"opacity":1,"translateX":4}]}`), &fade); err != nil {
		t.Fatal(err)
	}
	p, reference := NewDecorationPainter(nil, nil), NewDecorationPainter(nil, nil)
	defer p.Close()
	defer reference.Close()
	p.nextSweep = time.Now().Add(time.Minute)
	immediate := *d
	immediate.dynamicContent = true
	poses := make(map[string]NodeAnimation)
	for i, ms := range []int{0, 75, 140, 450, 550, 720, 840, 900} {
		if i == 2 {
			poses = make(map[string]NodeAnimation)
		}
		clear(poses)
		clock := &SubtreeClock{Elapsed: time.Duration(ms) * time.Millisecond}
		if i < 6 {
			poses["panel"] = NodeAnimation{Clock: clock, Timeline: &fade, Elapsed: min(ms, 500)}
		} else if i == 6 {
			poses["mark"] = NodeAnimation{Clock: clock, Timeline: &fade, Elapsed: 250}
		}
		draw := func(painter *DecorationPainter, doc *Decoration) ([]byte, time.Duration, time.Duration) {
			t.Helper()
			clock.Next = 0
			list := &ui.DisplayList{RasterScale: 1.5}
			next := painter.PaintWithAnimations(doc, BuildProps{DisplayScale: 1.5}, list, ui.Rect{X: 3, Y: 1, Width: 110, Height: 100}, time.Duration(ms)*time.Millisecond/2, time.Second/60, 1, poses)
			list.TransformScene(1.5, ui.Point{})
			r, err := ui.NewSoftwareRenderer(180, 160)
			if err != nil {
				t.Fatal(err)
			}
			if err := r.Render(list); err != nil {
				t.Fatal(err)
			}
			return r.RGBA().Pix, next, clock.Next
		}
		prior := p.layouts[d]
		got, next, routed := draw(p, d)
		want, wantNext, wantRouted := draw(reference, &immediate)
		if !bytes.Equal(got, want) || next != wantNext || routed != wantRouted {
			t.Fatalf("at %dms pixels equal %t, deadlines %v/%v want %v/%v", ms, bytes.Equal(got, want), next, routed, wantNext, wantRouted)
		}
		if (p.layouts[d] != prior) != (i == 0 || i >= 6) {
			t.Fatalf("unexpected layout reuse at %dms", ms)
		}
	}
}

// Sweeps run on paint, so simulate idle passes without waiting on a wall clock.
func TestMorphScratchLifetime(t *testing.T) {
	// Keep the meter within the cross-frame coverage budget.
	wire := strings.Replace(meterDocument(), `"width":100,"height":100`, `"width":60,"height":60`, 1)
	d, err := ParseDecoration([]byte(wire))
	if err != nil {
		t.Fatal(err)
	}
	p := NewDecorationPainter(nil, nil)
	draw := func(ms int) {
		p.Paint(d, BuildProps{}, &ui.DisplayList{}, ui.Rect{Width: 100, Height: 100}, time.Duration(ms)*time.Millisecond, time.Second/60, 1)
	}
	draw(100)
	size := p.morph.raster.Size()
	if !p.morph.used || size.X == 0 {
		t.Fatal("missing coverage buffer")
	}
	p.nextSweep = time.Time{}
	draw(100)
	if p.morph.used || p.morph.raster.Size() != size {
		t.Fatal("image cache hit should leave the previous buffer idle")
	}
	p.nextSweep = time.Time{}
	draw(100)
	if p.morph.raster.Size().X != 0 {
		t.Fatal("idle coverage buffer survived a sweep")
	}
	draw(200)
	p.Close()
	if p.morph.used || p.morph.raster.Size().X != 0 {
		t.Fatal("coverage buffer survived close")
	}
}

// Change the outline on every frame so the image cache cannot hide raster costs.
func BenchmarkDecorationChangingMorph(b *testing.B) {
	d, err := ParseDecoration([]byte(meterDocument()))
	if err != nil {
		b.Fatal(err)
	}
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	interval := time.Second / 60
	var elapsed time.Duration
	b.ReportAllocs()
	for b.Loop() {
		p.Paint(d, BuildProps{DisplayScale: 1.5}, &ui.DisplayList{RasterScale: 1.5}, ui.Rect{Width: 100, Height: 100}, elapsed, interval, 1)
		elapsed = (elapsed + interval) % (400 * time.Millisecond)
	}
}

// Hold the routed shape while its container moves, isolating the cost of
// recreating layout from the cost of rasterizing a new outline.
func BenchmarkDecorationRoutedMorph(b *testing.B) {
	meter := strings.TrimSuffix(strings.TrimPrefix(meterDocument(), `{"version":1,"root":`), "}")
	wire := `{"version":1,"root":{"type":"stack","key":"panel","children":[` + meter + `]}}`
	d, err := ParseDecoration([]byte(wire))
	if err != nil {
		b.Fatal(err)
	}
	offset := float32(24)
	timeline := &Timeline{Duration: 1000, Keyframes: []TimelineKeyframe{{}, {At: 1000, TranslateX: &offset}}}
	for _, name := range []string{"immediate", "retained"} {
		b.Run(name, func(b *testing.B) {
			doc := *d
			doc.dynamicContent = name == "immediate"
			p := NewDecorationPainter(nil, nil)
			defer p.Close()
			clock := &SubtreeClock{Elapsed: 500 * time.Millisecond}
			poses := make(map[string]NodeAnimation)
			elapsed := 0
			b.ReportAllocs()
			for b.Loop() {
				poses["panel"] = NodeAnimation{Timeline: timeline, Clock: clock, Elapsed: elapsed}
				list := &ui.DisplayList{RasterScale: 1.5}
				p.PaintWithAnimations(&doc, BuildProps{DisplayScale: 1.5}, list, ui.Rect{Width: 128, Height: 100}, 0, time.Second/60, 1, poses)
				elapsed = (elapsed + 16) % 1000
			}
		})
	}
}

// Ancestor visibility can change without restarting the path's clock.
func TestDecorationMorphVisibility(t *testing.T) {
	wire := meterDocument()
	shape, err := ParseDecoration([]byte(wire))
	if err != nil {
		t.Fatal(err)
	}
	child := strings.TrimSuffix(strings.TrimPrefix(wire, `{"version":1,"root":`), "}")
	hidden, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","props":{"style":{"opacity":0}},"children":[` + child + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: 200 * 200 * 4}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	list := &ui.DisplayList{RasterScale: 1.5}
	draw := func(d *Decoration) {
		t.Helper()
		if p.Paint(d, BuildProps{DisplayScale: 1.5}, list, ui.Rect{Width: 100, Height: 100}, 200*time.Millisecond, time.Second/60, 1) <= 0 {
			t.Fatal("timeline stopped")
		}
	}
	draw(hidden)
	list.PushClipRect(ui.Rect{X: 120, Width: 100, Height: 100})
	draw(shape)
	if budget.Used() != 0 || list.ImageDrawCount() != 0 {
		t.Fatal("hidden or clipped path consumed a raster")
	}
	list.PushTransform(ui.TranslationTransform(120, 0))
	draw(shape)
	list.PopTransform()
	list.PopClipRect()
	if budget.Used() != budget.Limit || list.ImageDrawCount() != 1 {
		t.Fatal("path translated into the clip was culled")
	}
}

// A narrow indicator expands from a line. Its backing must include the
// collapsed key and map back to the same authored positions on every frame.
func TestDecorationMorphCrop(t *testing.T) {
	const start = `[{"op":"M","values":[0.2,0.25]},{"op":"L","values":[0.2,0.25]},{"op":"L","values":[0.2,0.75]},{"op":"L","values":[0.2,0.75]},{"op":"Z"}]`
	const end = `[{"op":"M","values":[0.4,0.25]},{"op":"L","values":[0.6,0.25]},{"op":"L","values":[0.6,0.75]},{"op":"L","values":[0.4,0.75]},{"op":"Z"}]`
	d, err := ParseDecoration([]byte(strings.NewReplacer(morphFrom, start, morphTo, end).Replace(meterDocument())))
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: 200 * 200 * 4 / 3}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	for _, tc := range []struct{ ms, left, right int }{{100, 25, 30}, {200, 30, 40}, {400, 40, 60}, {900, 25, 30}} {
		list := &ui.DisplayList{RasterScale: 1}
		p.Paint(d, BuildProps{DisplayScale: 1}, list, ui.Rect{Width: 100, Height: 100}, time.Duration(tc.ms)*time.Millisecond, time.Second/60, 1)
		if list.ImageDrawCount() != 1 || budget.Used() == 0 || len(p.view.images.entries) != 1 {
			t.Fatalf("at %dms expected a single cropped raster, used %d bytes", tc.ms, budget.Used())
		}
		renderer, err := ui.NewSoftwareRenderer(100, 100)
		if err != nil {
			t.Fatal(err)
		}
		if err := renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		for _, x := range []int{tc.left - 2, tc.left + 2, tc.right - 2, tc.right + 2} {
			for _, y := range []int{23, 27, 73, 77} {
				pixel := renderer.RGBA().RGBAAt(x, y)
				if (pixel.R > 200) != (x >= tc.left && x < tc.right && y >= 25 && y < 75) {
					t.Fatalf("at %dms (%d,%d) unexpected pixel %v", tc.ms, x, y, pixel)
				}
			}
		}
	}
}

// Static paths need no duplicate keyframes or animation deadline.
func TestStaticPathAndSchema(t *testing.T) {
	wire := `{"version":1,"root":{"type":"path","props":{"path":` + morphTo + `,"style":{"width":100,"height":100,"color":"#ff0000"}}}}`
	d, err := ParseDecoration([]byte(wire))
	if err != nil {
		t.Fatal(err)
	}
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	list := &ui.DisplayList{RasterScale: 1}
	if next := p.Paint(d, BuildProps{}, list, ui.Rect{Width: 100, Height: 100}, 0, time.Second/60, 1); next != 0 || list.ImageDrawCount() != 1 {
		t.Fatalf("static path %v %d", next, list.ImageDrawCount())
	}
	v := NewView()
	v.SetTree(mustParse(t, wire))
	var events []recordedEvent
	host := layoutHost(v, &events)
	defer host.Dispose()
	if c := statePixel(t, host, 1, 50, 50); c.R != 255 {
		t.Fatal(c)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(JSONSchema(), &schema); err != nil {
		t.Fatal(err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range []string{
		wire, meterDocument(), ribbonJSON,
		strings.Replace(ribbonJSON, `"layers"`, `"unexpected"`, 1),
		strings.Replace(ribbonJSON, `"x":0.9`, `"x":5`, 1),
		strings.Replace(wire, morphTo, "[]", 1),
		strings.Replace(meterDocument(), `"progress":1`, `"progress":2`, 1),
		`{"version":1,"root":{"type":"view","props":{"timeline":{"duration":10,"keyframes":[{"at":0,"progress":0},{"at":10}]}}}}`,
		`{"version":1,"root":{"type":"path"}}`,
	} {
		var raw any
		if err := json.Unmarshal([]byte(s), &raw); err != nil {
			t.Fatal(err)
		}
		_, parseErr := Parse([]byte(s))
		schemaErr := resolved.Validate(raw)
		if (parseErr == nil) != (i < 3) || (schemaErr == nil) != (i < 3) {
			t.Errorf("case %d: parser=%v schema=%v", i, parseErr, schemaErr)
		}
	}
	for _, bad := range []string{`[{"op":"L","values":[0,0]}]`, `[{"op":"M","values":[5,0]}]`, `[{"op":"M","values":[1]}]`} {
		if _, err := Parse([]byte(strings.Replace(wire, morphTo, bad, 1))); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// A thin moving stripe reaches its widest point at an intermediate key.
// Compare the compact texture with an uncropped reference on the same grid.
func TestDecorationMorphCropMemory(t *testing.T) {
	path := func(x float64) string {
		return fmt.Sprintf(`[{"op":"M","values":[0.25,0.25]},{"op":"L","values":[%g,0.25]},{"op":"L","values":[%g,0.375]},{"op":"L","values":[0.25,0.375]},{"op":"Z"}]`, x, x)
	}
	wire := fmt.Sprintf(`{"version":1,"root":{"type":"morph-path","props":{
		"style":{"width":128,"height":64,"color":"#ff8030"},
		"keyframes":[{"at":0,"path":%s},{"at":0.25,"path":%s},{"at":1,"path":%s}],
		"timeline":{"duration":1000,"keyframes":[{"at":0,"progress":0},{"at":1000,"progress":1}]}
	}}}`, path(.375), path(.75), path(.5))
	parse := func() *Decoration {
		d, err := ParseDecoration([]byte(wire))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d, reference := parse(), parse()
	shape := d.tree.Root.Props.(*MorphPathProps)
	if shape.Keyframes[1].Path != nil || shape.Keyframes[2].Path != nil {
		t.Fatal("compiled decoration retained redundant outlines")
	}
	crop := shape.rasterBounds(pathGrid(128, 64))
	if (crop.Min.X|crop.Min.Y|crop.Max.X|crop.Max.Y)&3 != 0 {
		t.Fatal("crop lost sampling alignment", crop)
	}
	reference.tree.Root.Props.(*MorphPathProps).inkBounds = image.Rect(0, 0, morphBoundsScale, morphBoundsScale)
	budget := &widget.ImageBudget{Limit: 256 * 128 * 4 / 4}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	full := NewDecorationPainter(nil, nil)
	defer full.Close()
	bounds := ui.Rect{X: 4, Y: 2, Width: 128, Height: 64}
	render := func(painter *DecorationPainter, doc *Decoration, scale float32, ms int) []byte {
		t.Helper()
		list := &ui.DisplayList{RasterScale: scale}
		list.PushTransform(ui.ScaleTransform(scale, scale))
		painter.Paint(doc, BuildProps{DisplayScale: scale}, list, bounds, time.Duration(ms)*time.Millisecond, time.Second/60, 1)
		list.PopTransform()
		renderer, err := ui.NewSoftwareRenderer(400, 210)
		if err != nil {
			t.Fatal(err)
		}
		if err := renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		return renderer.RGBA().Pix
	}
	for _, scale := range []float32{1, 1.5, 2} {
		for _, ms := range []int{0, 125, 250, 625, 1000, 0} {
			got := render(p, d, scale, ms)
			if !bytes.Equal(got, render(full, reference, scale, ms)) {
				t.Fatalf("crop changed pixels at %d ms, scale %v", ms, scale)
			}
			if len(p.view.images.entries) != 1 || budget.Used() == 0 || budget.Used() > budget.Limit {
				t.Fatalf("expected one compact texture, used %d bytes", budget.Used())
			}
		}
	}
	for _, entry := range p.view.images.entries {
		if !entry.image.IsTransient() {
			t.Fatal("moving pose should not occupy a persistent native cache slot")
		}
	}
	render(p, d, 2, 0)
	for _, entry := range p.view.images.entries {
		if entry.image.IsTransient() {
			t.Fatal("held pose was still bypassing the native cache")
		}
	}
	if p.morph.raster.Size() == (image.Point{}) || full.morph.raster.Size() != (image.Point{}) || full.morph.largeRaster != nil {
		t.Fatal("only small outlines should retain rasterizer storage")
	}
	// Opposite anchors stretch the logical box without changing the raster grid.
	leaf := strings.TrimSuffix(strings.TrimPrefix(wire, `{"version":1,"root":`), "}")
	leaf = strings.Replace(leaf, `"width":128`, `"left":0,"right":0,"top":0,"bottom":0,"width":128`, 1)
	wire = `{"version":1,"root":{"type":"stack","children":[` + leaf + `]}}`
	bounds.Width, bounds.Height = 192, 96
	d, reference = parse(), parse()
	reference.tree.Root.Children[0].Props.(*MorphPathProps).inkBounds = image.Rect(0, 0, morphBoundsScale, morphBoundsScale)
	got := render(p, d, 1, 250)
	if !bytes.Equal(got, render(full, reference, 1, 250)) || got[(34*400+136)*4] == 0 {
		t.Fatal("stretched crop did not match the full outline")
	}
	p.Close()
	if budget.Used() != 0 || p.morph.raster.Size() != (image.Point{}) {
		t.Fatal("closed painter retained crop")
	}
}

// Exercise several independently animated details sharing one logical box.
func BenchmarkDecorationMorphStack(b *testing.B) {
	const leaf = `{"type":"morph-path","props":{"style":{"width":80,"height":44,"color":"#ff6040"},
		"timeline":{"duration":1000,"loop":true,"keyframes":[{"at":0,"progress":0},{"at":1000,"progress":1}]},
		"keyframes":[{"at":0,"path":[{"op":"M","values":[0.25,0.25]},{"op":"Q","values":[0.5,0,0.75,0.25]}]},
		{"at":1,"path":[{"op":"M","values":[0.25,0.25]},{"op":"Q","values":[0.5,0.4,0.75,0.25]}]}]}}`
	wire := `{"version":1,"root":{"type":"stack","children":[` + strings.Repeat(leaf+",", 15) + leaf + "]}}"
	d, err := ParseDecoration([]byte(wire))
	if err != nil {
		b.Fatal(err)
	}
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	elapsed := time.Duration(0)
	b.ReportAllocs()
	for b.Loop() {
		p.Paint(d, BuildProps{DisplayScale: 2}, &ui.DisplayList{RasterScale: 2}, ui.Rect{Width: 80, Height: 44}, elapsed, time.Second/60, 1)
		elapsed += time.Second / 60
	}
}

// Keep geometry-based reuse for static poses and producer-owned views.
func TestMorphGeometryIdentity(t *testing.T) {
	wire := meterDocument()
	producer := mustParse(t, wire).Root.Props.(*MorphPathProps)
	d, err := ParseDecoration([]byte(wire))
	if err != nil {
		t.Fatal(err)
	}
	if producer.digest == ([32]byte{}) || d.tree.Root.Props.(*MorphPathProps).digest != ([32]byte{}) {
		t.Fatal("only passive animation should skip hashing geometry")
	}
	static := strings.Split(wire, `,"timeline":`)[0] + "}}}"
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	for range 2 {
		doc, err := ParseDecoration([]byte(static))
		if err != nil {
			t.Fatal(err)
		}
		if doc.tree.Root.Props.(*MorphPathProps).digest != producer.digest {
			t.Fatal("static pose lost its geometry")
		}
		p.Paint(doc, BuildProps{}, &ui.DisplayList{}, ui.Rect{Width: 100, Height: 100}, 0, time.Second/60, 1)
	}
	if len(p.view.images.entries) != 1 {
		t.Fatal("identical static poses should share an image")
	}
	for _, entry := range p.view.images.entries {
		if entry.image.IsTransient() {
			t.Fatal("a static pose should remain cacheable")
		}
	}
}

// A routed leaf uses the general builder. It must match the direct sampler
// when both clocks coincide, including the independent trigger transform.
func TestMorphTriggerClockParity(t *testing.T) {
	wire := strings.Replace(meterDocument(), `"type":"morph-path"`, `"type":"morph-path","key":"meter"`, 1)
	wire = strings.Replace(wire, `"at":400`, `"at":400,"translateX":8,"opacity":0.5`, 1)
	doc, err := ParseDecoration([]byte(wire))
	if err != nil {
		t.Fatal(err)
	}
	angle := float32(30)
	trigger := &Timeline{Duration: 400, Keyframes: []TimelineKeyframe{{At: 0}, {At: 400, Rotate: &angle}}}
	elapsed := 200 * time.Millisecond
	render := func(clock *SubtreeClock) ([]byte, time.Duration) {
		t.Helper()
		p := NewDecorationPainter(nil, nil)
		defer p.Close()
		list := &ui.DisplayList{RasterScale: 1}
		anim := map[string]NodeAnimation{"meter": {Clock: clock, Timeline: trigger, Elapsed: 200}}
		next := p.PaintWithAnimations(doc, BuildProps{DisplayScale: 1}, list, ui.Rect{Width: 100, Height: 100}, elapsed, time.Second/60, 1, anim)
		r, err := ui.NewSoftwareRenderer(100, 100)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Render(list); err != nil {
			t.Fatal(err)
		}
		return r.RGBA().Pix, next
	}
	clock := &SubtreeClock{Elapsed: elapsed}
	retained, next := render(nil)
	// Particle and sprite siblings require a fresh builder on each frame.
	doc.dynamicContent = true
	direct, directNext := render(nil)
	routed, _ := render(clock)
	if next == 0 || next != directNext || next != clock.Next || !bytes.Equal(retained, direct) || !bytes.Equal(direct, routed) || direct[(50*100+30)*4+3] == 0 {
		t.Fatal("retained, direct and routed samples differ in paint or next tick")
	}
}

// An out-of-bounds animated outline must not allocate even a minimum-size texture.
func TestMorphOutsideBox(t *testing.T) {
	wire := strings.ReplaceAll(meterDocument(), `"values":[0`, `"values":[2`)
	d, err := ParseDecoration([]byte(wire))
	if err != nil {
		t.Fatal(err)
	}

	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	list := &ui.DisplayList{RasterScale: 1}
	p.Paint(d, BuildProps{}, list, ui.Rect{Width: 100, Height: 100}, 0, time.Second/60, 1)
	if list.ImageDrawCount() != 0 || len(p.view.images.entries) != 0 || p.morph.raster.Size() != (image.Point{}) {
		t.Fatal("invisible crop used raster storage")
	}
}
