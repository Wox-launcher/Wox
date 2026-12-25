//go:build darwin

package window

import (
	"bytes"
	"testing"
)

// Compare the folded clear with the original source-over operation, including
// partial updates that must preserve the previous frame outside the damage.
func TestDarwinBackgroundClearPixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5} {
		_, draw := nativeTransformTarget(t, int(96*scale), int(64*scale))
		size := Size{Width: 96, Height: 64}
		bounds := Rect{Width: size.Width, Height: size.Height}
		var seed DisplayList
		seed.Clear(Color{R: 181, G: 21, A: 255})
		for _, alpha := range []uint8{1, 64, 127, 148, 203, 254, 255} {
			background := Color{R: 22, G: 91, B: 26, A: alpha}
			for _, damage := range []Rect{{}, {X: 12.2, Y: 5.4, Width: 34.7, Height: 25.1}} {
				var actual, reference DisplayList
				// A harmless earlier draw keeps the reference on the normal path.
				reference.FillRect(Rect{Width: 1, Height: 1}, Color{})
				for _, d := range []*DisplayList{&actual, &reference} {
					d.SetNativeDamage(damage)
					d.FillRect(bounds, background)
					d.FillRoundedRect(Rect{X: 7, Y: 9, Width: 45, Height: 22}, 6, Color{G: 113, A: 164})
				}
				if clear, ok := darwinFrameClear(&actual, size, scale); !ok || clear != background {
					t.Fatalf("background not folded at scale %g", scale)
				}
				draw(&seed, scale)
				want := draw(&reference, scale)
				draw(&seed, scale)
				got := draw(&actual, scale)
				if !bytes.Equal(got.Pix, want.Pix) {
					t.Fatalf("background mismatch at scale %g, alpha %d, damage %+v: got %v, want %v", scale, alpha, damage, got.RGBAAt(20, 10), want.RGBAAt(20, 10))
				}
			}
		}
	}
}

// Only an unconditional, untransformed first fill may replace the clear.
func TestDarwinBackgroundClearFallback(t *testing.T) {
	size := Size{Width: 75, Height: 60}
	bounds := Rect{Width: size.Width, Height: size.Height}
	color := Color{B: 42, A: 148}
	for name, record := range map[string]func(*DisplayList){
		"rounded":      func(d *DisplayList) { d.FillRoundedRect(bounds, 2, color) },
		"caret":        func(d *DisplayList) { d.DrawCaret(bounds, color, false) },
		"partial":      func(d *DisplayList) { d.FillRect(Rect{Width: 74, Height: 60}, color) },
		"opaque clear": func(d *DisplayList) { d.Clear(Color{A: 255}); d.FillRect(bounds, color) },
		"clipped":      func(d *DisplayList) { d.PushClipRect(bounds); d.FillRect(bounds, color) },
		"translated":   func(d *DisplayList) { d.PushTransform(TranslationTransform(1, 2)); d.FillRect(bounds, color) },
	} {
		var d DisplayList
		record(&d)
		if got, ok := darwinFrameClear(&d, size, 2); ok || got != d.clearColor {
			t.Errorf("%s changed clear to %+v", name, got)
		}
	}
	var d DisplayList
	d.FillRect(bounds, color)
	if _, ok := darwinFrameClear(&d, size, 1.25); ok {
		t.Error("fractional device edge was folded")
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
	}
}

// Unused overlay layers must stay unallocated without leaving stale embedded content visible.
func TestDarwinOverlayClear(t *testing.T) {
	if result := testDarwinOverlayClear(); result != 0 {
		t.Fatalf("overlay clearing failed at native checkpoint %d", result)
	}
}

// A clip restored after a WebView boundary does not itself paint a floating panel.
func TestDarwinOverlayNeedsPaint(t *testing.T) {
	clips := []displayCommand{{kind: displayCommandSetClipRect}, {kind: displayCommandClearClip}}
	if darwinOverlayHasContent(nil) || darwinOverlayHasContent(clips) {
		t.Fatal("empty boundary would allocate an overlay")
	}
	for _, kind := range []displayCommandKind{displayCommandFillRoundedRect, displayCommandDrawImage, displayCommandDrawText, displayCommandFloatingMaterial} {
		if !darwinOverlayHasContent(append(clips, displayCommand{kind: kind})) {
			t.Fatalf("skipped overlay drawing command %v", kind)
		}
	}
}

// Idle trimming must preserve pending presentations and allow partial updates to resume.
func TestDarwinIdleSurfaceTrim(t *testing.T) {
	if result := testDarwinIdleSurfaceTrim(); result != 0 {
		t.Fatalf("idle surface trim failed at native checkpoint %d", result)
	}
}
