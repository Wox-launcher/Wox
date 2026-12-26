//go:build darwin

package window

import (
	"bytes"
	"testing"
)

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
