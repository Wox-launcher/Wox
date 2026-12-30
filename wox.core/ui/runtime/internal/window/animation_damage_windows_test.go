package window

import (
	"bytes"
	"testing"
)

// Alternate two retained WARP targets so a missed repair leaves a visible old pose.
func TestWindowsAnimationDamage(t *testing.T) {
	_, first := windowsTransformTarget(t, 240, 160)
	_, second := windowsTransformTarget(t, 240, 160)
	_, reference := windowsTransformTarget(t, 240, 160)
	var history drawingHistory
	var buffers bufferDamageHistory
	for _, scale := range []float32{1, 1.25, 1.5, 2, 1} {
		size := Size{Width: 240 / scale, Height: 160 / scale}
		for i, x := range []float32{8.3, 24.5, 47.7, 55, 32.4} {
			d := &DisplayList{compositorSize: size}
			d.TrackAnimationDamage()
			d.FillRect(Rect{Width: size.Width, Height: size.Height}, Color{G: 120, A: 150})
			d.PushTransform(TranslationTransform(x, 14.3))
			d.FillRoundedRect(Rect{Width: 16, Height: 12}, 4, Color{R: 255, A: 190})
			d.PopTransform()
			want := reference(d, scale)
			damage := history.diff(d, scale, "")
			if (damage.Width > 0) != (i > 0) {
				t.Fatalf("scale %g, frame %d: unexpected damage %+v", scale, i, damage)
			}
			d.SetNativeDamage(buffers.accumulate(damage, damage.Width == 0))
			draw := first
			if i%2 != 0 {
				draw = second
			}
			if got := draw(d, scale); !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("scale %g, frame %d: partial repaint %+v differs from full frame", scale, i, d.NativeDamage())
			}
			history.remember(d, scale, "")
		}
	}
}

// A single Windows scissor would also repaint the space between distant marks.
func TestWindowsAnimationDamageRejectsWideUnion(t *testing.T) {
	frame := func(offset float32) *DisplayList {
		d := &DisplayList{compositorSize: Size{Width: 200, Height: 100}}
		d.TrackAnimationDamage()
		for _, p := range []Point{{X: 2, Y: 2}, {X: 184, Y: 84}} {
			d.FillRect(Rect{X: p.X + offset, Y: p.Y, Width: 10, Height: 10}, Color{A: 255})
		}
		return d
	}
	var h drawingHistory
	h.remember(frame(0), 1, "")
	if damage := h.diff(frame(2), 1, ""); damage != (Rect{}) {
		t.Fatalf("expected full repaint for distant poses, got %+v", damage)
	}
}

// Exercise two real retained buffers. A full invalidation may cover an
// unchanged blur, but any motion inside its sampling margin needs a full pass.
func TestWindowsFullAnimationOutsideMaterial(t *testing.T) {
	const scale = 2.5
	_, first := windowsTransformTarget(t, 550, 400)
	_, second := windowsTransformTarget(t, 550, 400)
	_, reference := windowsTransformTarget(t, 550, 400)
	var h drawingHistory
	var buffers bufferDamageHistory
	for i, y := range []float32{8, 16, 24, 32, 76, 104, 12, 20, 28} {
		d := &DisplayList{compositorSize: Size{Width: 220, Height: 160}}
		d.TrackAnimationDamage()
		d.Clear(Color{B: 110, A: 255})
		d.FillRect(Rect{X: 25, Y: y, Width: 32, Height: 16}, Color{R: 255, A: 255})
		d.FloatingMaterial(Rect{X: 15, Y: 110, Width: 190, Height: 36}, 8, Color{}, Color{})
		want := reference(d, scale)
		changed := h.diff(d, scale, "")
		near := i == 0 || i >= 4 && i <= 6
		if (changed == (Rect{})) != near {
			t.Fatalf("frame %d at %g: unexpected movement bounds %+v", i, y, changed)
		}
		repair := buffers.accumulate(changed, changed == (Rect{}))
		d.SetNativeDamage(repair)
		if (i == 2 || i == 3 || i == 8) && (repair.Width <= 0 || repair.Width >= 40) {
			t.Fatalf("frame %d: did not narrow full repaint %+v", i, repair)
		}
		draw := first
		if i%2 != 0 {
			draw = second
		}
		if got := draw(d, scale); !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("frame %d: retained WARP pixels differ for %+v", i, repair)
		}
		h.remember(d, scale, "")
	}
}
