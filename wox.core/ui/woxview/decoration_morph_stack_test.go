package woxview

import (
	"fmt"
	"strings"
	"testing"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// A broad base and a detail at a nonzero offset exercise both destination
// placement and small coverage buffers on the same sampling grid.
func morphArtwork(ink string) string {
	return `{"type":"morph-path","props":{"style":{"width":60,"height":40,"color":"` + ink + `"},"timeline":{"duration":1000,"keyframes":[{"at":0,"progress":0},{"at":1000,"progress":1}]},"keyframes":[{"at":0,"path":` + morphFrom + `},{"at":1,"path":` + morphTo + `}]}}`
}

// Use the same box and clock as the morph fixtures. The first fill
// inherits its color, while the second resolves its own palette token.
func deformArtwork() string {
	root := strings.TrimSuffix(strings.TrimPrefix(ribbonJSON, `{"version":1,"root":`), "}")
	return strings.NewReplacer(`"width":100,"height":50`, `"width":60,"height":40,"color":"#22cc6690"`, `"color":"#0044ff",`, "").Replace(root)
}

// Compare a layered shape with independent rendering at multiple poses.
// The old display list must keep its original palette and progress.
func TestSynchronizedMorphStack(t *testing.T) {
	base := morphArtwork("#0000ff")
	detail := strings.NewReplacer("[0,0]", "[0.1,0.2]", "[0,1]", "[0.1,0.8]", "[0.8,", "[0.4,").Replace(morphArtwork("$accent"))
	ribbon := deformArtwork()
	for name, nodes := range map[string][]string{
		"morphs":       {base, detail},
		"deform last":  {base, detail, ribbon},
		"deform first": {ribbon, detail, base},
		"interleaved":  {detail, ribbon, detail, ribbon},
		"two spines":   {ribbon, ribbon},
	} {
		t.Run(name, func(t *testing.T) { compareSynchronizedStack(t, nodes) })
	}
}

// Paint the independent reference at the authored sampling grid so that
// differences in native texture filtering do not mask compositing errors.
func compareSynchronizedStack(t *testing.T, nodes []string) {
	t.Helper()
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[` + strings.Join(nodes, ",") + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	ref := *d
	ref.dynamicContent = true
	const size = 120 * 80 * 4
	budget := &widget.ImageBudget{Limit: size}
	p := NewDecorationPainter(nil, budget)
	defer p.Close()
	q := NewDecorationPainter(nil, nil)
	defer q.Close()
	props := BuildProps{DisplayScale: 2}
	props.Theme.Accent = ui.Color{R: 255, A: 128}
	draw := func(p *DecorationPainter, d *Decoration, ms int, images int) *ui.DisplayList {
		t.Helper()
		list := &ui.DisplayList{RasterScale: 2}
		next := p.Paint(d, props, list, ui.Rect{Width: 60, Height: 40}, time.Duration(ms)*time.Millisecond, time.Second/60, 1)
		if next != time.Second/60 || list.ImageDrawCount() != images {
			t.Fatalf("time=%d wait=%v draws=%d", ms, next, list.ImageDrawCount())
		}
		return list
	}
	render := func(list *ui.DisplayList) []byte {
		t.Helper()
		list.TransformScene(2, ui.Point{})
		r, err := ui.NewSoftwareRenderer(120, 80)
		if err != nil {
			t.Fatal(err)
		}
		if err = r.Render(list); err != nil {
			t.Fatal(err)
		}
		return r.RGBA().Pix
	}
	var got, want []*ui.DisplayList
	for _, ms := range []int{0, 500, 500, 750, 0} {
		got = append(got, draw(p, d, ms, 1))
		want = append(want, draw(q, &ref, ms, len(nodes)))
		if budget.Used() != size || len(p.view.images.entries) != 1 {
			t.Fatalf("used %d entries %d", budget.Used(), len(p.view.images.entries))
		}
		if ms == 500 {
			props.Theme.Accent = ui.Color{G: 255, A: 128}
		}
	}
	// The reference rounds to 8-bit before each image blend. A shared
	// raster blends 16-bit coverage directly, so rounding can accumulate
	// across overlapping translucent images.
	// Allow one level per image, but require at least 99.9% of
	// channels to stay within the original two-level tolerance.
	for i, l := range got {
		a, b := render(l), render(want[i])
		outliers := 0
		for j, v := range a {
			delta := int(v) - int(b[j])
			if delta < -2 || delta > 2 {
				outliers++
			}
			if delta < -len(nodes) || delta > len(nodes) || outliers*1000 > len(a) {
				t.Fatalf("pose %d pixel (%d,%d) channel %d: %d vs %d", i, j/4%120, j/4/120, j%4, v, b[j])
			}
		}
	}
	p.Close()
	if budget.Used() != 0 {
		t.Fatal("leaked image budget")
	}
}

// Boundaries with different timing, transforms, a target key or disjoint
// crops preserve the independent paint callbacks.
func TestMorphStackFallback(t *testing.T) {
	a := morphArtwork("#ffffff")
	ribbon := deformArtwork()
	for name, other := range map[string]string{
		"different progress": strings.Replace(ribbon, `"layers":`, `"progress":0.2,"layers":`, 1),
		"different size":     strings.Replace(ribbon, `"width":60`, `"width":57`, 1),
		"keyed deform":       strings.Replace(ribbon, `"props"`, `"key":"other","props"`, 1),
		"translated deform":  strings.Replace(ribbon, `"width":60`, `"translateX":2,"width":60`, 1),
		"different easing":   strings.Replace(ribbon, `"progress":1`, `"progress":1,"curve":"easeOut"`, 1),
		"different playback": strings.Replace(ribbon, `"duration":1000`, `"duration":1000,"playbackId":"other"`, 1),
		"timing":             strings.ReplaceAll(a, "1000", "900"),
		"offset":             strings.Replace(a, `"width":60`, `"left":2,"width":60`, 1),
		"key":                strings.Replace(a, `"props"`, `"key":"target","props"`, 1),
		"transform":          strings.Replace(a, `"progress":1`, `"rotate":30,"progress":1`, 1),
		"sparse":             strings.NewReplacer("[0,", "[0.9,", "[0.2,", "[1,", "[0.8,", "[1,").Replace(a),
	} {
		first := a
		if name == "sparse" {
			first = strings.ReplaceAll(a, "[0.8,", "[0.2,")
		}
		d, err := ParseDecoration([]byte(fmt.Sprintf(`{"version":1,"root":{"type":"stack","children":[%s,%s]}}`, first, other)))
		if err != nil {
			t.Fatal(name, err)
		}
		p := NewDecorationPainter(nil, nil)
		list := &ui.DisplayList{}
		p.Paint(d, BuildProps{}, list, ui.Rect{Width: 60, Height: 40}, 500*time.Millisecond, time.Second/60, 1)
		p.Close()
		if list.ImageDrawCount() != 2 {
			t.Errorf("%s: %d draws", name, list.ImageDrawCount())
		}
	}
}

// An independent target splits a run without disabling either neighbor.
func TestMixedPathStackBoundary(t *testing.T) {
	outline := morphArtwork("#44aaee")
	ribbon := deformArtwork()
	target := strings.Replace(outline, `"props"`, `"key":"target","props"`, 1)
	children := []string{outline, ribbon, target, ribbon, outline}
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[` + strings.Join(children, ",") + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	list := &ui.DisplayList{RasterScale: 1.5}
	p.Paint(d, BuildProps{DisplayScale: 1.5}, list, ui.Rect{Width: 60, Height: 40}, 500*time.Millisecond, time.Second/60, 1)
	if list.ImageDrawCount() != 3 || len(p.view.images.entries) != 3 {
		t.Fatalf("expected two batches and one target, got %d draws and %d images", list.ImageDrawCount(), len(p.view.images.entries))
	}
}

// Compare the same six-layer animation with and without independent targets.
// Both arms use retained layout, the same geometry and the same frame rate.
func BenchmarkMorphStack(b *testing.B) {
	for _, name := range []string{"separate", "combined"} {
		b.Run(name, func(b *testing.B) {
			var nodes []string
			for i, ink := range []string{"#283144", "#dae8ff", "#b494f8", "#ccc8ff80", "#31528480", "#435900"} {
				layer := morphArtwork(ink)
				if name == "separate" {
					layer = strings.Replace(layer, `"props"`, fmt.Sprintf(`"key":"layer%d","props"`, i), 1)
				}
				nodes = append(nodes, layer)
			}
			benchmarkPathStack(b, nodes)
		})
	}
}

// With a separate spine, the two outlines still batch together.
func BenchmarkMixedPathStack(b *testing.B) {
	for _, name := range []string{"separate", "combined"} {
		b.Run(name, func(b *testing.B) {
			ribbon := deformArtwork()
			if name == "separate" {
				ribbon = strings.Replace(ribbon, `"props"`, `"key":"ribbon","props"`, 1)
			}
			benchmarkPathStack(b, []string{morphArtwork("#283144"), morphArtwork("#ccc8ff80"), ribbon})
		})
	}
}

// Advance progress on every paint to measure image replacement, not cache hits.
func benchmarkPathStack(b *testing.B, nodes []string) {
	doc, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[` + strings.Join(nodes, ",") + `]}}`))
	if err != nil {
		b.Fatal(err)
	}
	p := NewDecorationPainter(nil, nil)
	defer p.Close()
	elapsed := 0
	b.ReportAllocs()
	for b.Loop() {
		list := &ui.DisplayList{RasterScale: 1.5}
		p.Paint(doc, BuildProps{DisplayScale: 1.5}, list, ui.Rect{Width: 60, Height: 40}, time.Duration(elapsed)*time.Millisecond, time.Second/60, 1)
		elapsed = (elapsed + 16) % 1000
	}
}

// A hidden group advances its routed clock without allocating an image.
// A replacement clock must still reach the retained paint callback.
func TestMorphStackRoutedClock(t *testing.T) {
	for name, first := range map[string]string{"morph": morphArtwork("#ffffff"), "deform": deformArtwork()} {
		t.Run(name, func(t *testing.T) {
			d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","key":"signal","children":[` + first + "," + morphArtwork("#4477cc") + `]}}`))
			if err != nil {
				t.Fatal(err)
			}
			p := NewDecorationPainter(nil, nil)
			defer p.Close()
			zero, one := float32(0), float32(1)
			fade := &Timeline{Duration: 100, Keyframes: []TimelineKeyframe{{Opacity: &zero}, {At: 100, Opacity: &one}}}
			const interval = time.Second / 60
			for _, ms := range []int{0, 750, 250} {
				clock := &SubtreeClock{Elapsed: time.Duration(ms) * time.Millisecond}
				poses := map[string]NodeAnimation{"signal": {Clock: clock, Timeline: fade, Elapsed: min(ms, 100)}}
				list := &ui.DisplayList{RasterScale: 2.5}
				next := p.PaintWithAnimations(d, BuildProps{DisplayScale: 2.5}, list, ui.Rect{Width: 60, Height: 40}, 0, interval, 1, poses)
				if next != 0 || clock.Next != interval {
					t.Fatalf("unexpected deadlines %v/%v", next, clock.Next)
				}
				if ms == 0 {
					if list.ImageDrawCount() != 0 || p.view.images.bytes != 0 {
						t.Fatal("hidden group produced pixels")
					}
					continue
				}
				if list.ImageDrawCount() != 1 || len(p.view.images.entries) != 1 {
					t.Fatal("expected one retained image")
				}
				for _, entry := range p.view.images.entries {
					if !entry.image.IsTransient() || !entry.image.IsSupersampled() {
						t.Fatal("an animated pose should allow native texture reuse")
					}
					if entry.progress != float32(ms)/1000 {
						t.Fatalf("wrong routed progress %g", entry.progress)
					}
				}
			}
		})
	}
}
