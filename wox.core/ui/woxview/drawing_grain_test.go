package woxview

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview/grain"
)

const texturedTile = `{"version":1,"root":{"type":"stack","children":[{"type":"drawing","props":{"repeat":true,
"style":{"left":0,"right":0,"top":0,"bottom":0},"width":128,"height":128,"items":[
 {"kind":"grain","fill":"#ff00004e","grain":{"count":1500,"width":0.7,"length":3,"seed":17,"angle":-25,"spread":30}},
 {"kind":"grain","fill":"#ffffff70","grain":{"count":900,"width":1.3}}
]}}]}}`

// A deterministic field is safe to regenerate after budget or scale changes.
func TestDrawingGrain(t *testing.T) {
	for _, bad := range [][2]string{
		{`"count":1500`, `"count":0`},
		{`"count":900`, `"count":65537`},
		{`"width":0.7`, `"width":0`},
		{`"angle":-25`, `"angle":400`},
		{`"spread":30`, `"spread":181`},
		{`"kind":"grain"`, `"kind":"path"`},
		{`"kind":"grain"`, `"kind":"grain","stroke":{"width":1}`},
		{`"seed":17`, `"seed":-1`},
		{`"length":3`, `"length":33`},
		{`"count":1500,"width":0.7,"length":3`, `"count":65536,"width":0.7,"length":32`},
	} {
		if _, err := Parse([]byte(strings.Replace(texturedTile, bad[0], bad[1], 1))); err == nil {
			t.Errorf("accepted %s", bad[1])
		}
	}
	render := func(seed uint32) []byte {
		dst := image.NewRGBA(image.Rect(0, 0, 84, 84))
		paintGrain(dst, Grain{Seed: seed, Count: 350, Width: .5, Length: 3, Angle: 45, Spread: 20}, color.NRGBA{R: 255, A: 130}, 1.25, 1.25)
		return dst.Pix
	}
	a := render(9)
	if !bytes.Equal(a, render(9)) || bytes.Equal(a, render(10)) {
		t.Fatal("unstable or ignored seed")
	}
	for i := 0; i < len(a); i += 4 {
		if a[i] != a[i+3] {
			t.Fatal("unpremultiplied grain")
		}
	}
	// This seed places the first dot within half a pixel of both edges.
	dot := image.NewRGBA(image.Rect(0, 0, 16, 16))
	paintGrain(dot, Grain{Seed: 794, Count: 1, Width: 3}, color.NRGBA{A: 255}, 1, 1)
	for _, pt := range []image.Point{{0, 0}, {15, 0}, {0, 15}, {15, 15}} {
		if dot.RGBAAt(pt.X, pt.Y).A == 0 {
			t.Fatal("missing wrapped edge", pt)
		}
	}
}

// A repeated band inside a moving scene must keep its own measured
// extent. A viewport change invalidates the local clip, but not a root tile.
func TestDrawingLocalRepeat(t *testing.T) {
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[
		{"type":"drawing","props":{"width":64,"height":36,"repeat":true,"items":[{"kind":"circle","x":9,"y":7,"radius":4,"fill":"#ec9874"}],
		"style":{"left":0,"right":0,"top":12,"height":33},
		"timeline":{"duration":1400,"loop":true,"keyframes":[{"at":0},{"at":1400,"translateX":-64}]}}},
		{"type":"view","props":{"style":{"width":12,"height":14,"backgroundColor":"#454345"}}}
	]}}`))
	if err != nil || d.tile || !d.composable {
		t.Fatal("expected a composable mixed scene", err)
	}
	budget := &widget.ImageBudget{Limit: 2 << 20}
	p := NewDecorationPainter(nil, budget)
	cfg := BuildProps{DisplayScale: 1.25}
	rect := ui.Rect{Width: 743, Height: 96}
	first := p.backdropFor(d, cfg, rect)
	used := budget.Used()
	if first == nil || used == 0 || p.backdropFor(d, cfg, rect) != first {
		t.Fatal("the local repeat forced per-frame painting")
	}
	rect.Width += 100
	if second := p.backdropFor(d, cfg, rect); second == nil || first == second || budget.Used() != used {
		t.Fatal("viewport change lost or accumulated the scene")
	}
	p.Close()
	if budget.Used() != 0 {
		t.Fatal("texture left charged after close")
	}
}

// Ink changes pixel values, never the extent of an edge-pinned tile.
func TestDrawingTileCoverage(t *testing.T) {
	const drawing = `{"type":"drawing","props":{"repeat":true,"width":16,"height":16,"items":[{"kind":"rects","rects":[0,0,16,16]}]}}`
	text := color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}
	ink := color.RGBA{R: 0x23, G: 0x45, B: 0x67, A: 255}
	for _, tc := range []struct {
		style string
		full  bool
		want  color.RGBA
	}{
		{"", false, color.RGBA{}},
		{`"left":0,"right":0,"top":0,"bottom":0,"color":"$text"`, true, text},
		{`"left":0,"right":0,"top":0,"bottom":0,"color":"#234567"`, true, ink},
		{`"left":0,"right":0,"top":1,"bottom":0,"color":"#234567"`, false, ink},
		{`"left":0,"right":0,"top":0,"bottom":0,"opacity":0.5`, false, color.RGBA{R: 9, G: 26, B: 43, A: 127}},
	} {
		root := drawing
		if tc.style != "" {
			child := strings.Replace(drawing, `"repeat":true`, `"repeat":true,"style":{`+tc.style+`}`, 1)
			root = `{"type":"stack","children":[` + child + `]}`
		}
		d, err := ParseDecoration([]byte(`{"version":1,"root":` + root + `}`))
		if err != nil {
			t.Fatal(err)
		}
		if d.tile != tc.full || d.composable != tc.full {
			t.Fatalf("style %q: full tile=%v, composable=%v", tc.style, d.tile, d.composable)
		}
		p := NewDecorationPainter(nil, nil)
		props := BuildProps{DisplayScale: 1.25}
		props.Theme.Text = ui.Color(text)
		r := ui.Rect{Width: 120, Height: 80}
		if tc.full {
			first := p.backdropFor(d, props, r)
			if first == nil || first != p.backdropFor(d, props, ui.Rect{Width: 200, Height: 100}) {
				t.Fatal("resize discarded a full-surface tile")
			}
		}
		list := &ui.DisplayList{RasterScale: 1.25}
		p.Paint(d, props, list, r, 0, time.Second/60, 1)
		list.TransformScene(1.25, ui.Point{})
		renderer, err := ui.NewSoftwareRenderer(150, 100)
		if err != nil {
			t.Fatal(err)
		}
		if err := renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		last := renderer.RGBA().RGBAAt(145, 95)
		if last != tc.want {
			t.Fatalf("style %q: wrong coverage or ink %v", tc.style, last)
		}
		p.Close()
	}
}

// Verify precompiled texture adoption, budget transfer and resize independence.
func TestDrawingPreparedTile(t *testing.T) {
	d, err := ParseDecoration([]byte(texturedTile))
	if err != nil || !d.tile {
		t.Fatal("tile detection", err)
	}
	b := &widget.ImageBudget{Limit: 8 << 20}
	p := NewDecorationPainter(nil, b)
	cfg := BuildProps{DisplayScale: 1.5}
	p.PrepareDrawings(DrawingSource{d, cfg})
	defer p.Close()
	q := p.view.images.prepared
	if q == nil || q.pending.Len() != 1 {
		t.Fatal("missing worker")
	}
	for _, e := range q.pending.ToMap() {
		select {
		case img := <-e.ready:
			if img.Width != 192 || img.Height != 192 {
				t.Fatal("wrong physical resolution")
			}
			e.ready <- img
		case <-time.After(2 * time.Second):
			t.Fatal("worker timed out")
		}
	}
	r := ui.Rect{Width: 540, Height: 200}
	scene := p.backdropFor(d, cfg, r)
	if scene == nil || q.pending.Len() != 0 || b.Used() != 192*192*4 {
		t.Fatal("tile not adopted", b.Used())
	}
	r.Height += 250
	if p.backdropFor(d, cfg, r) != scene {
		t.Fatal("resize regenerated tile")
	}
	next := p.DetachBatchedArtwork(nil)
	p.Close()
	if q.ctx.Err() == nil || next == nil || next.backdropFor(d, cfg, r) != scene {
		t.Fatal("tile lifecycle")
	}
	cfg.DisplayScale = 1.25
	if next.backdropFor(d, cfg, r) == scene || b.Used() != 160*160*4 {
		t.Fatal("old DPI retained")
	}
	next.Close()
	if b.Used() != 0 {
		t.Fatal("texture leaked")
	}
}

// A visible but idle window may never consume its speculative row texture.
func TestDrawingPreparationExpiry(t *testing.T) {
	d, err := ParseDecoration([]byte(texturedTile))
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		p := NewDecorationPainter(nil, nil)
		defer p.Close()
		p.PrepareDrawings(DrawingSource{d, BuildProps{DisplayScale: 2}})
		q := p.view.images.prepared
		synctest.Wait()
		if q == nil || q.pending.Len() != 1 {
			t.Fatal("missing speculative tile")
		}
		time.Sleep(3 * time.Second)
		synctest.Wait()
		if q.pending.Len() != 0 {
			t.Fatal("unclaimed texture survived deadline")
		}
	})
}

// Keep the fallback usable when a worker is cancelled immediately on hide.
func TestDrawingCancelledPreparation(t *testing.T) {
	d, _ := ParseDecoration([]byte(texturedTile))
	p := NewDecorationPainter(nil, nil)
	props := BuildProps{DisplayScale: 2}
	p.PrepareDrawings(DrawingSource{d, props})
	p.Close()
	p.Paint(d, props, &ui.DisplayList{}, ui.Rect{Width: 220, Height: 50}, 0, 0, 1)
	if p.view.images.bytes != 256*256*4 {
		t.Fatal("missing synchronous fallback")
	}
	p.Close()
}

// Compare the native helper against the same seeded software field.
// Driver blend precision can differ by a byte at antialiased edges.
func TestDrawingGrainGPU(t *testing.T) {
	if os.Getenv("WOX_EXPERIMENTAL_GPU_GRAIN") != "1" {
		t.Skip("requires an OpenGL 3.2 device")
	}
	layers := []grain.Layer{{Seed: 794, Count: 12000, RGBA: [4]byte{163, 79, 49, 43}, Width: .55, Length: 3, Angle: -25, Spread: 27}, {Seed: 7, Count: 3600, RGBA: [4]byte{255, 255, 255, 103}, Width: 1.25}}
	for _, size := range []int{128, 160, 192, 256} {
		req := grain.Tile{Width: size, Height: size, LogicalWidth: 128, LogicalHeight: 128, Layers: layers}
		payload, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if code := grain.Run(bytes.NewReader(payload), &out); code != 0 {
			t.Fatalf("helper status %d", code)
		}
		ref := image.NewRGBA(image.Rect(0, 0, size, size))
		scale := float64(size) / 128
		for _, l := range layers {
			c := l.RGBA
			paintGrain(ref, Grain{Seed: l.Seed, Count: l.Count, Width: float64(l.Width), Length: float64(l.Length), Angle: float64(l.Angle), Spread: float64(l.Spread)}, color.NRGBA{R: c[0], G: c[1], B: c[2], A: c[3]}, scale, scale)
		}
		if len(ref.Pix) != out.Len() {
			t.Fatal("readback size mismatch")
		}
		sum := 0
		for i, v := range out.Bytes() {
			diff := int(v) - int(ref.Pix[i])
			sum += max(diff, -diff)
		}
		mean := float64(sum) / float64(out.Len())
		t.Logf("%d pixels per side, mean absolute byte difference %.3f", size, mean)
		if mean > 1 {
			t.Fatal("GPU diverges from reference")
		}
	}
}
