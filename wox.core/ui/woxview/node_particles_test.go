package woxview

import (
	"bytes"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Compare retained fields with the stateless path used by mixed sprite
// scenes. The host may replace a routed clock without replacing the layout.
func TestRetainedParticleClocks(t *testing.T) {
	for _, shape := range []ParticleShape{ParticlePoint, ParticleLine} {
		t.Run(string(shape), func(t *testing.T) {
			field := &ParticlesProps{
				Shape: shape, Seed: 9, Density: new(8.0), Thickness: new(3.0),
				Velocity: ParticleVelocity{X: -18, Y: 42}, Color: Color{Value: "#548be0"},
			}
			doc, err := NewDecoration(&Node{Type: NodeStack, Children: []*Node{{Key: "field", Type: NodeParticles, Props: field}}})
			if err != nil {
				t.Fatal(err)
			}
			reference := *doc
			reference.dynamicContent = true
			p := NewDecorationPainter(nil, nil)
			defer p.Close()
			const interval = time.Second / 60
			paint := func(d *Decoration, at time.Duration, scale float32) []byte {
				t.Helper()
				var list ui.DisplayList
				clock := &SubtreeClock{Elapsed: at}
				next := p.PaintWithAnimations(d, BuildProps{DisplayScale: scale}, &list, ui.Rect{Width: 160, Height: 90}, time.Hour, interval, 1, map[string]NodeAnimation{"field": {Clock: clock}})
				if next != 0 || clock.Next != interval || list.ImageDrawCount() == 0 {
					t.Fatalf("scene deadline %v, field deadline %v, draws %d", next, clock.Next, list.ImageDrawCount())
				}
				r, err := ui.NewSoftwareRenderer(160, 90)
				if err != nil {
					t.Fatal(err)
				}
				if err := r.Render(&list); err != nil {
					t.Fatal(err)
				}
				return r.RGBA().Pix
			}
			first := paint(doc, 0, 1.5)
			layout := p.layouts[doc]
			second := paint(doc, time.Second, 1.5)
			if layout == nil || p.layouts[doc] != layout || bytes.Equal(first, second) {
				t.Fatal("moving particles must reuse layout and advance with the routed clock")
			}
			if !bytes.Equal(second, paint(&reference, time.Second, 1.5)) {
				t.Fatal("retained field differs from stateless paint")
			}
			if !bytes.Equal(paint(doc, time.Second, 2.5), paint(&reference, time.Second, 2.5)) || p.layouts[doc] == layout {
				t.Fatal("display transition did not refresh the particle atlas")
			}
		})
	}
}

// Reduced motion, stationary fields and held playheads must stay asleep.
func TestRetainedParticleStillFrames(t *testing.T) {
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	for _, props := range []*ParticlesProps{
		{Velocity: ParticleVelocity{Y: 30}, Paused: true},
		{},
		{Velocity: ParticleVelocity{Y: 30}},
	} {
		props.Color = Color{Value: "#ffaa33"}
		doc, err := NewDecoration(&Node{Type: NodeParticles, Props: props})
		if err != nil {
			t.Fatal(err)
		}
		if !props.Paused && props.Velocity.Y != 0 {
			doc.Seek(time.Second)
		}
		for _, at := range []time.Duration{0, 2 * time.Second} {
			var list ui.DisplayList
			wait := p.Paint(doc, BuildProps{DisplayScale: 2}, &list, ui.Rect{Width: 400, Height: 200}, at, time.Second/60, 1)
			if wait != 0 || list.ImageDrawCount() == 0 {
				t.Fatalf("still field has wait %v and %d draws", wait, list.ImageDrawCount())
			}
		}
	}
}

// Reuse frozen placements only while their sampling inputs are identical.
// Advancing the field must leave an older, queued slice untouched.
func TestParticlePoseReuse(t *testing.T) {
	painter := NewDecorationPainter(nil, nil)
	field := &ParticlesProps{Seed: 5, Velocity: ParticleVelocity{X: 12, Y: -40}}
	r := ui.Rect{Width: 420, Height: 250}
	ink := particleInk{color: ui.Color{A: 255}, radius: 1, scale: 2}
	atlas := ink.texture(&painter.view.images)
	sample := func(p *particlePose, at time.Duration) []ui.AtlasSprite {
		items, ok := p.sample(field, r, at, atlas, ink, 4, 128, ui.Point{})
		if !ok || len(items) == 0 {
			t.Fatal("incomplete particle field")
		}
		return items
	}
	first := sample(&painter.frozenBack, 0)
	want := slices.Clone(first)
	if &sample(&painter.frozenBack, 0)[0] != &first[0] || &sample(&painter.frozenFront, 0)[0] == &first[0] {
		t.Fatal("expected independent front and back slots")
	}
	prev := first
	checkChange := func() {
		t.Helper()
		next := sample(&painter.frozenBack, time.Second)
		if &prev[0] == &next[0] || !slices.Equal(next, sample(nil, time.Second)) || !slices.Equal(first, want) {
			t.Fatal("stale or mutated placements")
		}
		prev = next
	}
	checkChange()
	r.Width += 20
	checkChange()
	ink.scale = 1.5
	atlas = ink.texture(&painter.view.images)
	checkChange()
	field = &ParticlesProps{Seed: 17, Velocity: field.Velocity}
	checkChange()
	painter.Close()
	if painter.frozenBack.sprites != nil || painter.frozenFront.sprites != nil {
		t.Fatal("painter retained placements after close")
	}
}

// Compare generation with an unchanged, fully populated stationary plane.
func BenchmarkParticlePose(b *testing.B) {
	for _, cached := range []bool{false, true} {
		var pose *particlePose
		label := "resample"
		if cached {
			pose = &particlePose{}
			label = "reuse"
		}
		b.Run(label, func(b *testing.B) {
			p := NewDecorationPainter(nil, nil)
			defer p.Close()
			field := &ParticlesProps{Seed: 5, Velocity: ParticleVelocity{X: 8, Y: 15}}
			ink := particleInk{color: ui.Color{A: 255}, radius: 1, scale: 2}
			atlas := ink.texture(&p.view.images)
			b.ReportAllocs()
			for b.Loop() {
				items, ok := pose.sample(field, ui.Rect{Width: 800, Height: 640}, time.Second, atlas, ink, 5, 128, ui.Point{})
				if !ok || len(items) != 128 {
					b.Fatal("unexpected sample")
				}
			}
		})
	}
}

// TestParticleFieldResize covers moving back through negative world cells.
func TestParticleFieldResize(t *testing.T) {
	p := ParticlesProps{Velocity: ParticleVelocity{X: 111, Y: 211}, Seed: 42}
	sample := func(width float32, at time.Duration, limit int) map[ui.Point]int {
		points := map[ui.Point]int{}
		p.each(ui.Rect{Width: width, Height: 150}, at, 8, limit, particleInk{}, ui.Point{}, func(x, y float32, variant int) { points[ui.Point{X: x, Y: y}] = variant + 1 })
		return points
	}
	first, expanded := sample(300, time.Second, 256), sample(500, time.Second, 256)
	if len(first) < 10 || len(first) >= len(expanded) {
		t.Fatalf("field sizes %d -> %d", len(first), len(expanded))
	}
	for point, v := range first {
		if expanded[point] != v {
			t.Fatalf("resize moved %v", point)
		}
	}
	if len(sample(500, time.Second, 5)) > 5 {
		t.Fatal("particle cap exceeded")
	}
}

// Entering particles retain their exact seed and phase across a segment
// boundary, for either sign of velocity and for horizontal movement.
func TestParticleTranslationCoverage(t *testing.T) {
	for _, velocity := range []ParticleVelocity{{X: -18, Y: 165}, {X: 120, Y: -87}, {X: -64}} {
		p := ParticlesProps{Velocity: velocity, Seed: 7}
		bounds := ui.Rect{Width: 342, Height: 274}
		delta := ui.Point{X: float32(velocity.X * .75), Y: float32(velocity.Y * .75)}
		type sprite struct {
			x, y    float32
			variant int
		}
		var all []sprite
		ink := particleInk{radius: .5, dy: 4}
		if !p.each(bounds, 0, 3, 144, ink, delta, func(x, y float32, v int) { all = append(all, sprite{x, y, v}) }) {
			t.Fatal("unexpected overflow")
		}
		count := 0
		p.each(bounds, 750*time.Millisecond, 3, 144, ink, ui.Point{}, func(x, y float32, v int) {
			count++
			for _, s := range all {
				dx, dy := s.x+delta.X-x, s.y+delta.Y-y
				if v == s.variant && dx*dx+dy*dy < 1e-6 {
					return
				}
			}
			t.Fatalf("missing entering sprite (%v,%v), velocity %v", x, y, velocity)
		})
		if count == 0 || len(all) <= count {
			t.Fatal("expected both visible and entering particles")
		}
		if p.each(bounds, 0, 64, ui.MaxAtlasSprites, ink, ui.Point{X: 1200, Y: 1200}, func(float32, float32, int) {}) {
			t.Fatal("clipped field reported complete coverage")
		}
	}
}

// The surface budget includes shared images before allocating a particle atlas.
func TestParticleCacheBudget(t *testing.T) {
	budget := &widget.ImageBudget{Limit: 1024}
	cache := imageCache{budget: budget, entries: map[imageCacheKey]*imageCacheEntry{}}
	ink := particleInk{color: ui.Color{R: 255, A: 255}, radius: 1, scale: 1}
	if !budget.Resize(0, 1024) || ink.texture(&cache) != nil {
		t.Fatal("exceeded source budget")
	}
	budget.Resize(1024, 0)
	first := ink.texture(&cache)
	if first == nil || ink.texture(&cache) != first || budget.Used() != first.Width*first.Height*4 {
		t.Fatal("atlas reuse")
	}
	cache.beginBuild()
	cache.endBuild()
	if budget.Used() != 0 {
		t.Fatal("cache retained stale atlas")
	}
}

func TestDecorationPassiveContract(t *testing.T) {
	for _, prop := range []string{`"inputRegion":true`, `"tooltip":"text"`, `"hoverStyle":{"opacity":0.2}`} {
		_, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"view","props":{` + prop + `}}}`))
		if err == nil {
			t.Fatalf("accepted %s", prop)
		}
	}
	_, err := Parse([]byte(`{"version":1,"root":{"type":"image","props":{"source":{"imageType":"asset","imageData":"images/rain.png"}}}}`))
	if err == nil {
		t.Fatal("plugin received access to a theme asset")
	}
}

// A plugin can animate floating points without a theme host or launcher state.
func TestParticlePluginField(t *testing.T) {
	const doc = `{"version":1,"root":{"type":"particles","props":{"shape":"point","seed":3,"density":6,"maxCount":32,"thickness":3,"velocity":{"x":5,"y":-12},"color":{"light":"#405060","dark":"$accent"}}}}`
	v := NewView()
	v.SetTree(mustParse(t, doc))
	var events []recordedEvent
	host := layoutHost(v, &events)
	defer host.Dispose()
	now := time.Unix(1, 0)
	host.SetAnimationClock(func() time.Time { return now })
	render := func() int {
		list := &ui.DisplayList{}
		host.Frame(list, ui.FrameInfo{Size: ui.Size{Width: 200, Height: 120}, Scale: 1.25})
		return list.ImageDrawCount()
	}
	if count := render(); count == 0 || count > 32 {
		t.Fatalf("point draws %d", count)
	}
	now = now.Add(time.Second)
	v.SetTree(mustParse(t, strings.Replace(doc, `"seed":3`, `"seed":3,"paused":true`, 1)))
	if render() == 0 || len(v.images.entries) != 1 || len(events) > 0 {
		t.Fatal("paused field lost texture or emitted events")
	}
	for _, pair := range [][2]string{{"point", "rain"}, {`"density":6`, `"density":-1`}, {`"thickness":3`, `"thickness":0`}, {`"maxCount":32`, `"maxCount":257`}, {`"x":5`, `"x":3000`}} {
		if _, err := Parse([]byte(strings.Replace(doc, pair[0], pair[1], 1))); err == nil {
			t.Errorf("accepted %s", pair[1])
		}
	}
	if _, err := Parse([]byte(`{"version":1,"root":{"type":"image","props":{"source":{"imageType":"asset","imageData":"cloud.png"}}}}`)); err == nil {
		t.Fatal("regular plugin gained access to host assets")
	}
}

// A batch can contain more sprites than are visible at any one time.
// Check both the first sample and the entire translation, in both directions.
func TestParticleArrivalBudget(t *testing.T) {
	const limit = 144
	bounds := ui.Rect{Width: 1200, Height: 900}
	type point struct{ x, y float32 }
	for _, delta := range []ui.Point{{X: -13.5, Y: 123.75}, {X: 75, Y: -140}, {X: -220}} {
		p := ParticlesProps{Seed: 7, Velocity: ParticleVelocity{X: float64(delta.X) / .75, Y: float64(delta.Y) / .75}}
		advanced, saturated := false, false
		for i := range 40 {
			now := time.Duration(i) * 550 * time.Millisecond
			var sprites []point
			if !p.each(bounds, now, 2, limit, particleInk{}, delta, func(x, y float32, _ int) { sprites = append(sprites, point{x, y}) }) || len(sprites) > ui.MaxAtlasSprites {
				t.Fatalf("unexpected fallback for %v at %v", delta, now)
			}
			advanced = advanced || len(sprites) > limit
			visible := 0
			var bottom float32
			p.each(bounds, now, 2, limit, particleInk{}, ui.Point{}, func(x, y float32, _ int) {
				if visible >= len(sprites) || sprites[visible] != (point{x, y}) {
					t.Fatal("promotion moved a visible particle")
				}
				visible++
				bottom = max(bottom, y)
			})
			saturated = saturated || visible == limit
			if bottom < bounds.Height*.9 {
				t.Fatalf("missing lower rows at %v: %v", now, bottom)
			}
			for step := range 61 {
				f := float32(step) / 60
				n := 0
				for _, s := range sprites {
					x, y := s.x+f*delta.X, s.y+f*delta.Y
					if x >= 0 && y >= 0 && x <= bounds.Width && y <= bounds.Height {
						n++
					}
				}
				if n > limit || step == 0 && n != visible {
					t.Fatalf("step %d: %d visible, initially %d", step, n, visible)
				}
			}
		}
		if !advanced || !saturated {
			t.Fatal("did not exercise both budgets")
		}
	}
}

// An exact fit must succeed even at the hard native batch limit.
func TestParticleExactBatch(t *testing.T) {
	p := ParticlesProps{Seed: 17}
	count := 0
	if !p.each(ui.Rect{Width: 1600, Height: 1600}, 0, 1, 256, particleInk{}, ui.Point{}, func(float32, float32, int) { count++ }) || count != 256 {
		t.Fatalf("expected exactly 256, got %d", count)
	}
}

// State opacity also applies to paint outside the particle atlas.
func TestParticleLayerOpacity(t *testing.T) {
	node := `{"type":"particles","props":{"color":"#FFFFFF","density":1,"style":{"width":80,"height":40,"borderTopWidth":4,"borderColor":"#FF0000"}}}`
	for _, n := range []string{node, `{"type":"stack","props":{"style":{"width":80,"height":40}},"children":[` + node + `]}`} {
		d, e := ParseDecoration([]byte(`{"version":1,"root":` + n + `}`))
		if e != nil {
			t.Fatal(e)
		}
		p := NewDecorationPainter(nil, nil)
		defer p.Close()
		list := &ui.DisplayList{RasterScale: 1}
		p.Paint(d, BuildProps{DisplayScale: 1}, list, ui.Rect{Width: 80, Height: 40}, 0, time.Second/60, 0.25)
		renderer, e := ui.NewSoftwareRenderer(80, 40)
		if e != nil {
			t.Fatal(e)
		}
		if e = renderer.Render(list); e != nil {
			t.Fatal(e)
		}
		if a := renderer.RGBA().RGBAAt(40, 1).A; a < 63 || a > 64 {
			t.Fatalf("root %s: border alpha %d", d.tree.Root.Type, a)
		}
	}
}

// Render through the same layer entry point for atlas and budget-limited paint.
func renderParticleLayer(t *testing.T, root string, opacity float32, budget *widget.ImageBudget) *image.RGBA {
	t.Helper()
	d, err := ParseDecoration([]byte(`{"version":1,"root":` + root + `}`))
	if err != nil {
		t.Fatal(err)
	}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	list := &ui.DisplayList{RasterScale: 1}
	p.Paint(d, BuildProps{DisplayScale: 1}, list, ui.Rect{Width: 160, Height: 120}, 0, time.Second/60, opacity)
	if (list.ImageDrawCount() == 0) != (budget != nil && budget.Limit == 0) {
		t.Fatal("unexpected particle rendering path")
	}
	renderer, err := ui.NewSoftwareRenderer(160, 120)
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(list); err != nil {
		t.Fatal(err)
	}
	return renderer.RGBA()
}

// The layer fades once, even when many opaque particles overlap.
func TestParticleGroupOpacity(t *testing.T) {
	const field = `{"type":"particles","props":{"seed":2,"density":44,"maxCount":100,"color":"#ffffff","thickness":22}}`
	for _, opacity := range []float32{1, .5} {
		direct := renderParticleLayer(t, field, opacity, nil)
		wrapped := renderParticleLayer(t, `{"type":"stack","children":[`+field+`]}`, opacity, nil)
		var peak uint8
		for i := 3; i < len(direct.Pix); i += 4 {
			peak = max(peak, direct.Pix[i])
		}
		if !bytes.Equal(direct.Pix, wrapped.Pix) || peak < uint8(255*opacity) || peak > uint8(255*opacity+.5) {
			t.Fatalf("opacity %v: peak alpha %d, group and standalone pixels must agree", opacity, peak)
		}
	}
}

// Losing the atlas must preserve both size and alpha variation for every shape.
func TestParticleFallbackVariation(t *testing.T) {
	for _, shape := range []ParticleShape{ParticlePoint, ParticleLine} {
		root := `{"type":"particles","props":{"shape":"` + string(shape) + `","velocity":{"x":11,"y":-8},"length":18,"seed":42,"density":10,"thickness":8,"color":"#ffffff","variation":0.8}}`
		for _, budget := range []*widget.ImageBudget{nil, {}} {
			plain := renderParticleLayer(t, strings.Replace(root, "0.8", "0", 1), 1, budget)
			varied := renderParticleLayer(t, root, 1, budget)
			var removed, faded int
			for i := 3; i < len(plain.Pix); i += 4 {
				if plain.Pix[i] == 255 {
					if varied.Pix[i] == 0 {
						removed++
					} else if varied.Pix[i] < 220 {
						faded++
					}
				}
			}
			if removed == 0 || faded == 0 {
				t.Fatalf("%s fallback=%v: %d pixels shrank away, %d faded", shape, budget != nil, removed, faded)
			}
		}
	}
}

// Compare positions between renewals, including a single saturated slot.
func TestParticleIntermediateFrames(t *testing.T) {
	for _, limit := range []int{1, 13, 144} {
		p := ParticlesProps{Seed: 926, Velocity: ParticleVelocity{X: 100}}
		r := ui.Rect{Width: 600, Height: 180}
		ink := particleInk{radius: 3}
		type point struct {
			x, y    float32
			variant int
		}
		var batch []point
		if !p.each(r, 0, 1, limit, ink, ui.Point{X: 75}, func(x, y float32, v int) { batch = append(batch, point{x, y, v}) }) {
			t.Fatalf("fallback for %d", limit)
		}
		for ms := 0; ms <= 750; ms += 25 {
			var want []point
			p.each(r, time.Duration(ms)*time.Millisecond, 1, limit, ink, ui.Point{}, func(x, y float32, v int) { want = append(want, point{x, y, v}) })
			seen := 0
			for _, s := range batch {
				s.x += float32(ms) / 10
				if s.x < -3 || s.x >= 603 {
					continue
				}
				seen++
				match := false
				for _, w := range want {
					if s.variant == w.variant && s.y == w.y && (s.x-w.x)*(s.x-w.x) < 1e-6 {
						match = true
						break
					}
				}
				if !match {
					t.Fatalf("extra particle at %d ms for %d", ms, limit)
				}
			}
			if seen != len(want) {
				t.Fatalf("at %d ms for %d: %d vs %d", ms, limit, seen, len(want))
			}
		}
	}
}

// Derived rasters and regular images must charge the same frame on hits and misses.
func TestParticleMixedCache(t *testing.T) {
	v := NewView()
	ink := particleInk{radius: 2, scale: 2, color: ui.Color{A: 255}}
	for range 2 {
		v.images.beginBuild()
		if ink.texture(&v.images) == nil || ink.texture(&v.images) == nil {
			t.Fatal("missing atlas")
		}
		image := &ImageProps{Source: &ImageSource{ImageType: "svg", ImageData: `<svg viewBox="0 0 1 1"><rect width="1" height="1"/></svg>`}}
		if err := image.prepare(); err != nil {
			t.Fatal(err)
		}
		if v.images.get(image, false, 16, 16) == nil {
			t.Fatal("missing ordinary image")
		}
		if v.images.frameBytes != v.images.bytes || v.images.bytes == 0 {
			t.Fatalf("frame %d retained %d", v.images.frameBytes, v.images.bytes)
		}
		v.images.endBuild()
	}
}
