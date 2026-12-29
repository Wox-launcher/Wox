package woxview

import (
	"bytes"
	"testing"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Compare the retained layout with the immediate renderer at the same times.
// The outer alpha must composite both overlapping children as a group.
func TestDecorationSceneReplay(t *testing.T) {
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[
 {"type":"stack","props":{"style":{"right":4,"top":6,"width":70,"height":32,"margin":{"left":5}},
 "timeline":{"duration":450,"keyframes":[{"at":0,"opacity":0.7},{"at":450,"opacity":0.25,"rotate":12}]}},
 "children":[
 {"type":"view","props":{"style":{"left":4,"top":4,"width":46,"height":18,"backgroundColor":"#ff3300"}}},
 {"type":"view","props":{"style":{"width":22,"height":20,"backgroundColor":"#0077ff"},
 "timeline":{"duration":550,"keyframes":[{"at":0,"translateX":-9,"scale":0.7},{"at":550,"translateX":47,"scale":1.1}]}}}
 ]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	immediate := *d
	immediate.dynamicContent = true
	props := BuildProps{DisplayScale: 1.25}
	bounds := ui.Rect{X: 4, Y: 12, Width: 95, Height: 68}
	const interval = time.Second / 60
	render := func(doc *Decoration, elapsed time.Duration) ([]byte, time.Duration) {
		t.Helper()
		list := &ui.DisplayList{RasterScale: props.DisplayScale}
		wait := p.Paint(doc, props, list, bounds, elapsed, interval, 0.84)
		r, err := ui.NewSoftwareRenderer(160, 112)
		if err != nil {
			t.Fatal(err)
		}
		if err = r.Render(list); err != nil {
			t.Fatal(err)
		}
		return r.RGBA().Pix, wait
	}
	p.nextSweep = time.Now().Add(time.Minute)
	for _, ms := range []int{0, 20, 215, 445, 550, 610, 15} {
		last := p.layouts[d]
		switch ms {
		case 20:
			bounds.X += 6
		case 215:
			bounds.Width += 14
		case 445:
			props.DisplayScale = 2
		case 550:
			props.Theme.DensityScale = 1.25
		}
		elapsed := time.Duration(ms) * time.Millisecond
		actual, next := render(d, elapsed)
		expected, want := render(&immediate, elapsed)
		if !bytes.Equal(actual, expected) || next != want {
			t.Fatalf("frame %dms differs, next %v want %v", ms, next, want)
		}
		if (last != p.layouts[d]) != (ms == 0 || ms == 215 || ms == 445 || ms == 550) {
			t.Fatalf("unexpected layout reuse at %dms", ms)
		}
		if (ms >= 550) != (next == 0) {
			t.Fatalf("wrong playback deadline at %dms: %v", ms, next)
		}
	}
}

// A layout retaining a path must expire with the one-second image usage pass.
func TestDecorationSceneReleasesImages(t *testing.T) {
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"path","props":{"style":{"width":23,"height":31},"path":` + morphTo + `}}}`))
	if err != nil {
		t.Fatal(err)
	}
	other, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"view"}}`))
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: 46 * 62 * 4}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	draw := func(doc *Decoration) int {
		p.nextSweep = time.Time{}
		list := &ui.DisplayList{}
		p.Paint(doc, BuildProps{}, list, ui.Rect{Width: 40, Height: 40}, 0, time.Second/60, 1)
		return list.ImageDrawCount()
	}
	if draw(d) != 1 || budget.Used() != budget.Limit {
		t.Fatal("missing raster reservation")
	}
	draw(other)
	draw(other)
	if budget.Used() != 0 || p.layouts[d] != nil {
		t.Fatal("stale layout or raster survived eviction")
	}
	if draw(d) != 1 {
		t.Fatal("evicted image was not restored")
	}
	p.Close()
	if len(p.layouts) != 0 || budget.Used() != 0 {
		t.Fatal("closed painter retained a scene")
	}
}

// Dense paths can share pixels without flattening a moving sibling. A
// constrained stack must resize the raster and release the previous charge.
func TestDecorationPathStack(t *testing.T) {
	path := func(color string) string {
		return `{"type":"path","props":{"style":{"width":60,"height":40,"color":"` + color + `"},"path":` + morphTo + `}}`
	}
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[` +
		path("#990000") + "," + path("#00cc0080") + "," + path("$accent") + `,
 {"type":"view","props":{"style":{"width":5,"height":5,"backgroundColor":"#ffffff"},"timeline":{"duration":200,"keyframes":[{"at":0},{"at":200,"translateX":24}]}}}
 ]}}`))
	if err != nil {
		t.Fatal(err)
	}
	budget := &widget.ImageBudget{Limit: 60 * 40 * 16}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	props := BuildProps{DisplayScale: 2}
	props.Theme.Accent = ui.Color{B: 255, A: 255}
	draw := func(w int, elapsed time.Duration) *ui.DisplayList {
		t.Helper()
		list := &ui.DisplayList{RasterScale: 2}
		wait := p.Paint(d, props, list, ui.Rect{Width: float32(w), Height: 40}, elapsed, time.Second/60, 1)
		if wait == 0 || list.ImageDrawCount() != 1 || budget.Used() != w*40*16 {
			t.Fatalf("width %d: next %v images %d budget %d", w, wait, list.ImageDrawCount(), budget.Used())
		}
		return list
	}
	first := draw(60, 0)
	entry := p.view.images.entries[imageCacheKey{stack: d.tree.Root.Children[0]}]
	if entry == nil || !entry.image.IsSupersampled() || entry.image.IsTransient() {
		t.Fatal("expected a persistent supersampled combined raster")
	}
	draw(60, 50*time.Millisecond)
	if p.view.images.entries[imageCacheKey{stack: d.tree.Root.Children[0]}] != entry {
		t.Fatal("rerasterized a stable group")
	}
	props.Theme.Accent = ui.Color{R: 255, A: 255}
	second := draw(36, 100*time.Millisecond)
	for i, list := range []*ui.DisplayList{first, second} {
		r, err := ui.NewSoftwareRenderer(60, 40)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Render(list); err != nil {
			t.Fatal(err)
		}
		pixels := r.RGBA()
		c := pixels.RGBAAt(10, 10)
		if i == 0 && c.B != 255 || i == 1 && c.R != 255 || pixels.RGBAAt(2+i*12, 2).G != 255 {
			t.Fatalf("frame %d lost color or animation: %v", i, c)
		}
	}
}

// A resize changes the destination, never the shared source sampling grid.
func TestStretchedDecorationPaths(t *testing.T) {
	path := func(position, color string) string {
		return `{"type":"path","props":{"style":{"width":30,"height":20,"color":"` + color + `",` + position + `},"path":` + morphTo + `}}`
	}
	const full = `"top":0,"left":0,"right":0,"bottom":0`
	for _, tc := range []struct {
		position string
		draws    int
	}{
		{full, 1}, {`"top":0,"left":0,"right":1,"bottom":0`, 2}, {`"left":0,"right":0`, 2}, {`"left":0`, 2},
	} {
		d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[` + path(full, "#ff0000") + "," + path(tc.position, "#00ff0080") + `]}}`))
		if err != nil {
			t.Fatal(err)
		}
		budget := &widget.ImageBudget{Limit: 2 * 60 * 40 * 4}
		p := NewDecorationPainter(nil, budget)
		var previous *imageCacheEntry
		for _, w := range []float32{120, 18, 90} {
			var list ui.DisplayList
			p.Paint(d, BuildProps{DisplayScale: 1.5}, &list, ui.Rect{Width: w, Height: 40}, 0, time.Second/60, 1)
			if list.ImageDrawCount() != tc.draws || budget.Used() != tc.draws*60*40*4 {
				t.Fatalf("%s: draws %d bytes %d", tc.position, list.ImageDrawCount(), budget.Used())
			}
			if tc.draws == 1 {
				entry := p.view.images.entries[imageCacheKey{stack: d.tree.Root.Children[0]}]
				if entry == nil || previous != nil && previous != entry {
					t.Fatal("resize rebuilt the shared texture")
				}
				previous = entry
				renderer, _ := ui.NewSoftwareRenderer(int(w), 40)
				if err := renderer.Render(&list); err != nil {
					t.Fatal(err)
				}
				c := renderer.RGBA().RGBAAt(int(w)/2, 21)
				if c.R < 120 || c.G < 120 || c.A != 255 {
					t.Fatalf("stretch or paint order lost at width %v: %v", w, c)
				}
				next := p.DetachBatchedArtwork(nil)
				p.Close()
				if next == nil || budget.Used() != 60*40*4 {
					t.Fatal("warm playback lost the stretched texture or charged it twice")
				}
				p = next
			}
		}
		p.Close()
		if budget.Used() != 0 {
			t.Fatal("stretched texture outlived the last painter")
		}
	}
}

// Sparse layouts, narrow accents and a transformed path retain separate images.
func TestDecorationPathFallback(t *testing.T) {
	for _, style := range []string{`"left":42`, `"rotate":15`, `"opacity":0.6`, `"top":0.125`} {
		d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[
  {"type":"path","props":{"style":{"width":30,"height":20},"path":` + morphTo + `}},
  {"type":"path","props":{"style":{"width":30,"height":20,` + style + `},"path":` + morphTo + `}},
  {"type":"path","props":{"style":{"width":30,"height":4},"path":` + morphTo + `}}
  ]}}`))
		if err != nil {
			t.Fatal(err)
		}
		p := NewDecorationPainter(nil, nil)
		list := &ui.DisplayList{}
		p.Paint(d, BuildProps{}, list, ui.Rect{Width: 90, Height: 40}, 0, time.Second/60, 1)
		for _, entry := range p.view.images.entries {
			if !entry.image.IsSupersampled() {
				t.Fatal("unbatched path lost its sampling hint")
			}
		}
		p.Close()
		if list.ImageDrawCount() != 3 {
			t.Fatalf("grouped incompatible paths with %s", style)
		}
	}
}

// A moving indicator separates two dense groups. Preserve the indicator's
// z-order and charge only the two small painted areas, excluding their offsets.
func TestDecorationOffsetRunsAcrossTimeline(t *testing.T) {
	path := func(left, color string) string {
		return `{"type":"path","props":{"style":{"left":` + left + `,"top":12,"width":24,"height":24,"color":"` + color + `"},"path":` + morphTo + `}}`
	}
	doc, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[` +
		path("12", "#990000") + "," + path("12", "#ff0000") + `,
	{"type":"view","props":{"style":{"top":18,"left":14,"width":6,"height":6,"backgroundColor":"#00ff00"},"timeline":{"duration":200,"keyframes":[{"at":0},{"at":200,"translateX":52}]}}},
	` + path("64", "#000099") + "," + path("64", "#0000ff") + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	const limit = 2 * 24 * 24 * 16
	budget := &widget.ImageBudget{Limit: limit}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	for _, elapsed := range []time.Duration{0, 200 * time.Millisecond} {
		d := &ui.DisplayList{RasterScale: 2}
		p.Paint(doc, BuildProps{DisplayScale: 2}, d, ui.Rect{Width: 110, Height: 48}, elapsed, time.Second/60, 1)
		if d.ImageDrawCount() != 2 || budget.Used() != limit {
			t.Fatalf("draws %d, bytes %d", d.ImageDrawCount(), budget.Used())
		}
		renderer, err := ui.NewSoftwareRenderer(110, 48)
		if err != nil {
			t.Fatal(err)
		}
		if err := renderer.Render(d); err != nil {
			t.Fatal(err)
		}
		pixels := renderer.RGBA()
		if pixels.RGBAAt(10, 20).A != 0 || pixels.RGBAAt(24, 20).R != 255 || pixels.RGBAAt(68, 20).B != 255 || (pixels.RGBAAt(16, 20).G == 255) != (elapsed == 0) {
			t.Fatalf("misplaced or reordered layers at %s", elapsed)
		}
	}
}

// Opaque paths with different source grids retain their own edge filtering
// even when their combined area would otherwise qualify for batching.
func TestDecorationSolidEdgesPreserveSampling(t *testing.T) {
	path := func(left string) string {
		return `{"type":"path","props":{"style":{"left":` + left + `,"width":40,"height":24,"color":"#ffffff"},"path":` + morphTo + `}}`
	}
	doc, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[` + path("0") + "," + path("1") + "," + path("2") + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	d := &ui.DisplayList{}
	p.Paint(doc, BuildProps{DisplayScale: 1.25}, d, ui.Rect{Width: 60, Height: 32}, 0, time.Second/60, 1)
	if d.ImageDrawCount() != 3 {
		t.Fatal("merged different opaque sampling grids")
	}
}

// A discrete pose must not delay another layer or a continuous channel.
func TestDecorationHeldPose(t *testing.T) {
	a, b := float32(0), float32(1)
	tl := Timeline{Duration: 300, Loop: true, Keyframes: []TimelineKeyframe{{At: 0, Opacity: &a}, {At: 99, Opacity: &a}, {At: 100, Opacity: &b}, {At: 300, Opacity: &b}}}
	for _, tc := range []struct{ elapsed, prior, want int }{{20, 0, 80}, {20, 45, 45}, {20, 5, 5}, {100, 0, 200}, {320, 0, 80}} {
		s := frameSample{elapsed: time.Duration(tc.elapsed) * time.Millisecond, next: time.Duration(tc.prior) * time.Millisecond, interval: 16 * time.Millisecond}
		at := s.timeline(&tl)
		if at != time.Duration(tc.elapsed%300)*time.Millisecond || s.next != time.Duration(tc.want)*time.Millisecond {
			t.Errorf("%+v at %v next %v", tc, at, s.next)
		}
	}
	tl.Keyframes[1].TranslateX = &b
	s := frameSample{interval: 16 * time.Millisecond}
	s.timeline(&tl)
	if s.next != s.interval {
		t.Fatal("skipped interpolation from inherited position")
	}
}
