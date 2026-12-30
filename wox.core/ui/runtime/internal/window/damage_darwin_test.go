//go:build darwin

package window

import (
	"bytes"
	"testing"
	"time"
)

// An outline belongs to presentation and must never enter the animation diff.
func TestDarwinRepaintHighlights(t *testing.T) {
	list := &DisplayList{layerCompositor: true, compositorSize: Size{Width: 200, Height: 100}}
	list.TrackAnimationDamage()
	list.FillRect(Rect{Width: 20, Height: 20}, Color{A: 255})
	before := *list
	if !list.SetRepaintHighlight(Color{R: 255, A: 255}) || list.repaintHighlight.A == 0 {
		t.Fatal("missing presentation highlight")
	}
	if changes := list.animationDamage(&before, 2, make([]Rect, 0, 4)); changes == nil || len(changes) != 0 {
		t.Fatal("highlight changed raster damage")
	}
	list.reset()
	if list.repaintHighlight != (Color{}) || list.SetRepaintHighlight(Color{A: 255}) {
		t.Fatal("recycled or offscreen list retained a native highlight")
	}
	if step := testDarwinRepaintHighlights(); step != 0 {
		t.Fatalf("unexpected native repaint outlines at step %d", step)
	}
}

// Moving a selection between distant rows changes two independent raster
// footprints. A subsequent restart only needs to repair lagging surfaces.
func TestDarwinUnderlayRowDamage(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		size := Size{Width: 320, Height: 400}
		target, err := newDarwinOffscreenTarget(int(size.Width*scale), int(size.Height*scale))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(target.destroy)
		layer := &LayerScene{}
		frame := func(row int, start time.Time) *darwinRenderFrame {
			d := &DisplayList{compositorSize: size, RasterScale: scale}
			d.TrackDrawingDamage()
			for i := range 11 {
				r := Rect{X: 8, Y: float32(6 + 35*i), Width: 300, Height: 32}
				if i == row {
					d.layers = append(d.layers, layerPresentation{scene: layer, rect: r, start: start})
					d.commands = append(d.commands, displayCommand{kind: displayCommandFillRoundedRect})
					d.FillRoundedRect(r, 4, Color{R: 190, A: 150})
				}
				d.PushClipRect(r)
				d.FillRect(Rect{X: 12, Y: r.Y + 8, Width: 58, Height: 8}, Color{B: 255, A: 220})
				d.PopClipRect()
			}
			return &darwinRenderFrame{frame: FrameInfo{Size: size, Scale: scale}, displayList: d}
		}
		now := time.Now()
		first, next, restart := frame(0, now), frame(10, now), frame(10, now.Add(time.Second))
		missed, same := next.damageRegions(first), restart.damageRegions(next)
		if missed == nil || missed.count != 2 || same == nil || same.unchanged == 0 {
			t.Fatal("expected two row updates and a layer-only restart")
		}
		if _, err := target.render(first.displayList, scale); err != nil {
			t.Fatal(err)
		}
		got, err := target.renderDamage(restart.displayList, scale, same, missed)
		if err != nil || same.count != 2 || same.unchanged != 0 {
			t.Fatalf("missed rows were not repaired: %v", err)
		}
		same = restart.damageRegions(next)
		stable, err := target.renderDamage(restart.displayList, scale, same, nil)
		if err != nil || same.unchanged == 0 {
			t.Fatalf("unexpected raster repaint: %v", err)
		}
		want, err := target.render(restart.displayList, scale)
		if err != nil || !bytes.Equal(got, want) || !bytes.Equal(stable, want) {
			t.Fatalf("partial row repaint differs from full render at %g: %v", scale, err)
		}
		reverse := first.damageRegions(restart)
		if _, err := target.renderDamage(first.displayList, scale, reverse, same); err != nil || reverse.count != 2 {
			t.Fatalf("missed layer-only update forced a full raster repaint: %v", err)
		}
		restart.displayList.layers = nil
		if restart.damageRegions(next) != nil {
			t.Fatal("plane change must invalidate the raster")
		}
	}
}

// TestDarwinFractionalDamagePreservesPixels catches dark outlines left by subpixel cleanup clips.
func TestDarwinFractionalDamagePreservesPixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5} {
		for _, origin := range []Point{{X: 8.3, Y: 10.2}, {X: -1.3, Y: -2.7}, {X: 62.2, Y: 61.8}} {
			if result := testDarwinFractionalDamage(scale, origin); result != 0 {
				t.Errorf("scale %v, origin %+v: repainting an unchanged scene altered %d pixels (negative values indicate native errors)", scale, origin, result)
			}
		}

		// A damage clip uses the unsplit Quartz path. Repainting across the
		// corners and straight sections must reproduce the entire first frame.
		_, draw := nativeTransformTarget(t, int(384*scale), int(192*scale))
		for _, stroke := range []float32{0.5, 1, 2} {
			var scene DisplayList
			scene.Clear(Color{G: 77, A: 184})
			bounds := Rect{X: 8, Y: 4, Width: 368, Height: 184}
			scene.FillRoundedRect(bounds, 24, Color{R: 36, G: 51, B: 98, A: 255})
			scene.StrokeRoundedRect(bounds, 24, stroke, Color{R: 214, G: 98, A: 141})
			full := draw(&scene, scale)
			scene.SetNativeDamage(Rect{X: 3.2, Y: 1.6, Width: 377.1, Height: 189.2})
			if !bytes.Equal(full.Pix, draw(&scene, scale).Pix) {
				t.Fatalf("rounded background changed on partial repaint at scale %g, stroke %g", scale, stroke)
			}
		}
	}
}

// Unused overlay layers must stay unallocated without leaving stale embedded content visible.
func TestDarwinOverlayClear(t *testing.T) {
	if result := testDarwinOverlayClear(); result != 0 {
		t.Fatalf("overlay clearing failed at native checkpoint %d", result)
	}
}

// Idle trimming must preserve pending presentations and allow partial updates to resume.
func TestDarwinIdleSurfaceTrim(t *testing.T) {
	if result := testDarwinIdleSurfaceTrim(); result != 0 {
		t.Fatalf("idle surface trim failed at native checkpoint %d", result)
	}
}

// A stale buffer must erase a moved marker, replay stationary content under it,
// and catch up a separate pulsing group without redrawing the gap.
func TestDarwinAnimationDamageMatchesFull(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5} {
		size := Size{Width: 240, Height: 160}
		target, err := newDarwinOffscreenTarget(int(size.Width*scale), int(size.Height*scale))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(target.destroy)
		scene := func(x, alpha float32) *darwinRenderFrame {
			d := &DisplayList{compositorSize: size, RasterScale: scale}
			d.TrackAnimationDamage()
			d.Clear(Color{B: 34, A: 172})
			d.FillRoundedRect(Rect{X: 2, Y: 2, Width: 236, Height: 156}, 8, Color{B: 60, G: 65, A: 222})
			d.PushClipRect(Rect{X: 1, Y: 10, Width: 112, Height: 32})
			d.PushTransform(TranslationTransform(x, 15.5))
			d.StrokeRoundedRect(Rect{Width: 21, Height: 18}, 7, 2, Color{R: 255, A: 221})
			d.PopTransform()
			d.PopClipRect()
			d.FillRect(Rect{X: 101, Y: 75, Width: 34, Height: 5}, Color{R: 200, A: 220})
			r := Rect{X: 173.3, Y: 119.4, Width: 30, Height: 21}
			d.BeginOpacity(r, alpha)
			d.FillRoundedRect(r, 4, Color{R: 192, G: 140, A: 255})
			d.EndOpacity(r, alpha)
			return &darwinRenderFrame{frame: FrameInfo{Size: size, Scale: scale}, displayList: d}
		}
		first, middle, last := scene(3.2, 0.2), scene(67.6, 0.2), scene(69.2, 0.8)
		missed, regions := middle.damageRegions(first), last.damageRegions(middle)
		if missed == nil || missed.count != 2 || regions == nil || regions.count != 2 {
			t.Fatal("expected two isolated updates per submission")
		}
		if _, err := target.render(first.displayList, scale); err != nil {
			t.Fatal(err)
		}
		got, err := target.renderDamage(last.displayList, scale, regions, missed)
		if err != nil {
			t.Fatal(err)
		}
		if regions.count != 3 {
			t.Fatalf("expected old location, new location and opacity group, got %d", regions.count)
		}
		want, err := target.render(last.displayList, scale)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("partial replay differs from full at scale %v", scale)
		}
		last.frame.Scale += 0.5
		if last.damageRegions(middle) != nil {
			t.Fatal("reused history across displays")
		}
	}
}

// A fixed translucent footer should not force distant animation to repaint the
// whole list. Both the old and new marks must clear the blur's sampling halo.
func TestDarwinAnimationBesideMaterial(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		size := Size{Width: 240, Height: 160}
		target, err := newDarwinOffscreenTarget(int(size.Width*scale), int(size.Height*scale))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(target.destroy)
		scene := func(x, y float32, alpha uint8) *darwinRenderFrame {
			d := &DisplayList{compositorSize: size, RasterScale: scale}
			d.TrackAnimationDamage()
			d.Clear(Color{B: 150, A: 255})
			d.FillRect(Rect{X: x, Y: y, Width: 12, Height: 8}, Color{R: 210, A: 255})
			d.FillRect(Rect{X: 45, Y: 125, Width: 60, Height: 15}, Color{G: 180, A: 255})
			d.FloatingMaterial(Rect{Y: 120, Width: 240, Height: 40}, 0, Color{A: alpha}, Color{})
			return &darwinRenderFrame{frame: FrameInfo{Size: size, Scale: scale}, displayList: d}
		}
		first, middle, last := scene(10, 18, 90), scene(68, 18, 90), scene(71, 18, 90)
		missed, damage := middle.damageRegions(first), last.damageRegions(middle)
		if missed == nil || damage == nil || damage.count != 1 {
			t.Fatalf("distant animation lost partial damage at scale %g", scale)
		}
		if _, err := target.render(first.displayList, scale); err != nil {
			t.Fatal(err)
		}
		got, err := target.renderDamage(last.displayList, scale, damage, missed)
		if err != nil {
			t.Fatal(err)
		}
		want, err := target.render(last.displayList, scale)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("material or moving mark changed at scale %g: %v", scale, err)
		}
		near := scene(10, 85, 90)
		if near.damageRegions(last) != nil || last.damageRegions(near) != nil || scene(70, 18, 110).damageRegions(last) != nil {
			t.Fatalf("narrowed damage across a blur dependency at scale %g", scale)
		}
	}
}
