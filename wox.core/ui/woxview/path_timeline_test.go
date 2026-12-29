package woxview

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	d, err := ParseDecoration([]byte(meterDocument()))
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
