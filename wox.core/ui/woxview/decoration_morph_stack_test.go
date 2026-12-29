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

// Compare a layered shape with independent rendering at multiple poses.
// The old display list must keep its original palette and progress.
func TestSynchronizedMorphStack(t *testing.T) {
	base := morphArtwork("#0000ff")
	detail := strings.NewReplacer("[0,0]", "[0.1,0.2]", "[0,1]", "[0.1,0.8]", "[0.8,", "[0.4,").Replace(morphArtwork("$accent"))
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","children":[` + base + "," + detail + `]}}`))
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
		r, err := ui.NewSoftwareRenderer(60, 40)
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
		want = append(want, draw(q, &ref, ms, 2))
		if budget.Used() != size || len(p.view.images.entries) != 1 {
			t.Fatalf("used %d entries %d", budget.Used(), len(p.view.images.entries))
		}
		if ms == 500 {
			props.Theme.Accent = ui.Color{G: 255, A: 128}
		}
	}
	for i, l := range got {
		a, b := render(l), render(want[i])
		for j, v := range a {
			if delta := int(v) - int(b[j]); delta < -2 || delta > 2 {
				t.Fatalf("pose %d pixel (%d,%d) channel %d: %d vs %d", i, j/4%60, j/4/60, j%4, v, b[j])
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
	for name, other := range map[string]string{
		"timing":    strings.ReplaceAll(a, "1000", "900"),
		"offset":    strings.Replace(a, `"width":60`, `"left":2,"width":60`, 1),
		"key":       strings.Replace(a, `"props"`, `"key":"target","props"`, 1),
		"transform": strings.Replace(a, `"progress":1`, `"rotate":30,"progress":1`, 1),
		"sparse":    strings.NewReplacer("[0,", "[0.9,", "[0.2,", "[1,", "[0.8,", "[1,").Replace(a),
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
		})
	}
}

// A hidden group advances its routed clock without allocating an image.
// A replacement clock must still reach the retained paint callback.
func TestMorphStackRoutedClock(t *testing.T) {
	d, err := ParseDecoration([]byte(`{"version":1,"root":{"type":"stack","key":"signal","children":[` + morphArtwork("#ffffff") + "," + morphArtwork("#4477cc") + `]}}`))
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
			if entry.progress != float32(ms)/1000 {
				t.Fatalf("wrong routed progress %g", entry.progress)
			}
		}
	}
}
