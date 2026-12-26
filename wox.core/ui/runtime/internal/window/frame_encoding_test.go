//go:build windows || darwin || linux

package window

import (
	"bytes"
	"testing"
)

// Compare the folded clear with the original source-over operation, including
// partial updates that must preserve the previous frame outside the damage.
func TestNativeBackgroundClearPixels(t *testing.T) {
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
				if clear, ok := frameClear(&actual, size, scale); !ok || clear != background {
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
func TestNativeBackgroundClearFallback(t *testing.T) {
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
		if got, ok := frameClear(&d, size, 2); ok || got != d.clearColor {
			t.Errorf("%s changed clear to %+v", name, got)
		}
	}
	var d DisplayList
	d.FillRect(bounds, color)
	if _, ok := frameClear(&d, size, 1.25); ok {
		t.Error("fractional device edge was folded")
	}
}

// Offscreen targets have no overlay surface. A page with only launcher chrome
// must finish on the main target even when the parent stack restores its clip.
func TestNativeEmptyOverlayFrame(t *testing.T) {
	_, draw := nativeTransformTarget(t, 96, 64)
	var d DisplayList
	bounds := Rect{Width: 96, Height: 64}
	d.PushClipRect(bounds)
	d.DeferEmbeddedSurfaceOverlay(Rect{Width: 96, Height: 52})
	d.FillRect(Rect{Y: 52, Width: 96, Height: 12}, Color{G: 198, A: 255})
	d.FlushEmbeddedSurfaceOverlay()
	d.PopClipRect()
	if got := draw(&d, 1).RGBAAt(40, 56); got.G != 198 || got.A != 255 {
		t.Fatalf("missing toolbar after empty overlay: %v", got)
	}
}

// A clip restored after a WebView boundary does not itself paint a floating panel.
func TestNativeOverlayNeedsPaint(t *testing.T) {
	clips := []displayCommand{{kind: displayCommandSetClipRect}, {kind: displayCommandClearClip}}
	if overlayHasContent(nil) || overlayHasContent(clips) {
		t.Fatal("empty boundary would allocate an overlay")
	}
	for _, kind := range []displayCommandKind{displayCommandFillRoundedRect, displayCommandDrawImage, displayCommandDrawText, displayCommandFloatingMaterial} {
		if !overlayHasContent(append(clips, displayCommand{kind: kind})) {
			t.Fatalf("skipped overlay drawing command %v", kind)
		}
	}
}
