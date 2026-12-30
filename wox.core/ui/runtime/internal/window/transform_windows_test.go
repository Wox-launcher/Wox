package window

import (
	"bytes"
	"image"
	"testing"
)

// windowsTransformTarget keeps the production native encoder alive across frame and DPI changes.
func windowsTransformTarget(t testing.TB, width, height int) (*nativeRenderer, func(*DisplayList, float32) *image.RGBA) {
	t.Helper()
	r, err := newWindowsOffscreenRenderer(width, height)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.destroy)
	return r, func(d *DisplayList, scale float32) *image.RGBA {
		t.Helper()
		if err := r.render(d, scale); err != nil {
			t.Fatal(err)
		}
		pixels, err := readWindowsOffscreenPixels(r, width, height)
		if err != nil {
			t.Fatal(err)
		}
		return &image.RGBA{Pix: pixels, Stride: width * 4, Rect: image.Rect(0, 0, width, height)}
	}
}

// A draw outside the target forces Direct2D to install each intermediate
// clip. Skipping unused masks must preserve the clips around actual ink.
func TestWindowsClipRestorationAcrossGroups(t *testing.T) {
	_, draw := windowsTransformTarget(t, 240, 160)
	for _, scale := range []float32{1, 1.25, 1.5, 2.5, 1} {
		frame := func(force bool) *DisplayList {
			d := &DisplayList{RasterScale: scale}
			d.Clear(Color{B: 160, A: 200})
			bounds := Rect{X: 4.5, Y: 6, Width: 80, Height: 50}
			d.PushClipRoundedRect(bounds, 14)
			d.BeginOpacity(bounds, 0.7)
			d.BeginEdgeFade(bounds, 5, 4)
			d.FillRect(bounds, Color{R: 255, A: 220})
			d.EndEdgeFade(bounds, 5, 4)
			d.EndOpacity(bounds, 0.7)
			d.PushClipRect(Rect{Width: 28, Height: 64})
			d.FillRect(bounds, Color{G: 255, A: 255})
			d.PopClipRect()
			d.PopClipRect()
			d.FillRect(Rect{X: 87, Y: 4, Width: 6, Height: 6}, Color{R: 255, A: 255})
			if force {
				original := d.commands
				d.commands = nil
				for _, c := range original {
					d.appendRecordedCommand(c)
					if c.kind == displayCommandSetClipRect {
						d.FillRect(Rect{X: -12, Y: -12, Width: 1, Height: 1}, Color{A: 255})
					}
				}
			}
			return d
		}
		want := draw(frame(true), scale)
		if got := draw(frame(false), scale); !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("changed clip coverage across opacity or fade at scale %g", scale)
		}
	}
}

// TestWindowsBackdropResourcesBounded verifies retained targets survive reuse, obey the cap, and release while hidden.
func TestWindowsBackdropResourcesBounded(t *testing.T) {
	for _, size := range []int{128, 1024} {
		r, draw := windowsTransformTarget(t, size, size)
		d := &DisplayList{}
		d.Clear(Color{B: 255, A: 128})
		bounds := Rect{Width: 64, Height: 64}
		for i := 0; i < 3; i++ {
			d.BeginOpacity(bounds, 0.5)
		}
		d.FillRect(bounds, Color{R: 255, A: 255})
		d.commands = append(d.commands, displayCommand{kind: displayCommandFloatingMaterial, rect: bounds, material: FloatingMaterialStyle{Brightness: 1, Saturation: 1}})
		for i := 0; i < 3; i++ {
			d.EndOpacity(bounds, 0.5)
		}
		want := draw(d, 1)
		for i := 0; i < 2; i++ {
			if got := draw(d, 1); !bytes.Equal(got.Pix, want.Pix) {
				t.Fatal("reused composite targets contain stale drawing")
			}
			if used := r.residentBytes(); used <= 0 || used > 16*1024*1024 {
				t.Fatalf("unexpected retained composite bytes: %d", used)
			}
		}
		if err := r.clearImageCache(); err != nil {
			t.Fatal(err)
		}
		if used := r.residentBytes(); used != 0 {
			t.Fatalf("hidden renderer retained %d bytes", used)
		}
		if got := draw(d, 1); !bytes.Equal(got.Pix, want.Pix) {
			t.Fatal("cleared composite pool changed rendering")
		}
	}
}

// nativeTransformTarget supplies the shared native pixel suite with the Windows production encoder.
func nativeTransformTarget(t testing.TB, width, height int) (transformTestRenderer, func(*DisplayList, float32) *image.RGBA) {
	return windowsTransformTarget(t, width, height)
}

// A complete recording lets a row animate above a blurred panel. Both buffers
// must each repair both the previous and the current movement.
func TestWindowsPartialAnimationDamage(t *testing.T) {
	row := Rect{X: 5, Y: 20, Width: 200, Height: 40}
	scene := func(x float32) *DisplayList {
		d := &DisplayList{compositorSize: Size{Width: 220, Height: 160}}
		d.FloatingMaterial(Rect{Y: 110, Width: 220, Height: 36}, 4, Color{}, Color{})
		d.SetNativeDamage(row)
		d.TrackAnimationDamage()
		d.FillRect(Rect{X: x, Y: 18, Width: 12, Height: 14}, Color{R: 255, A: 255})
		return d
	}
	for _, scale := range []float32{1, 1.25, 1.5, 2.5} {
		var h drawingHistory
		var buffers bufferDamageHistory
		buffers.accumulate(row, false)
		h.remember(scene(10), scale, "")
		for i, x := range []float32{20, 30, 40} {
			d := scene(x)
			changed := h.diff(d, scale, "")
			if changed.X > x-10 || changed.X+changed.Width < x+12 || changed.Width > 27 ||
				changed.Y != row.Y || changed.Y+changed.Height < 32 {
				t.Fatalf("scale %g missed movement at %g: %+v", scale, x, changed)
			}
			repair := buffers.accumulate(changed, false)
			if i == 0 && repair != row || i > 0 && (repair.X > x-20 || repair.Width > 37) {
				t.Fatalf("scale %g incorrect repair at %g: %+v", scale, x, repair)
			}
			d.SetNativeDamage(repair)
			h.remember(d, scale, "")
		}
		for name, change := range map[string]func(*DisplayList){
			"culled recording": func(d *DisplayList) { d.SetDamage(row) },
			"sample halo":      func(d *DisplayList) { d.SetNativeDamage(Rect{X: 5, Y: 20, Width: 200, Height: 88}) },
			"full near blur":   func(d *DisplayList) { d.SetNativeDamage(Rect{}); d.commands[1].rect.Y = 85 },
			"material changed": func(d *DisplayList) { d.commands[0].radius++ },
			"resize":           func(d *DisplayList) { d.compositorSize.Width++ },
			"caret":            func(d *DisplayList) { d.caretPatch = row },
			"clip":             func(d *DisplayList) { d.PushClipRect(row) },
			"drawing":          func(d *DisplayList) { d.TrackDrawingDamage() },
		} {
			d := scene(50)
			change(d)
			if got := h.diff(d, scale, ""); got != (Rect{}) {
				t.Fatalf("%s: unsafe damage %+v", name, got)
			}
		}
		if got := h.diff(scene(50), scale+.25, ""); got != (Rect{}) {
			t.Fatalf("reused history after scale change: %+v", got)
		}
	}
}

// Unrelated animations should not allocate a blur surface. Compare a real
// retained WARP redraw with a fresh full replay at fractional display scale.
func TestWindowsAnimationOutsideMaterial(t *testing.T) {
	r, draw := windowsTransformTarget(t, 550, 400)
	_, reference := windowsTransformTarget(t, 550, 400)
	scene := func(x float32) *DisplayList {
		d := &DisplayList{compositorSize: Size{Width: 220, Height: 160}}
		d.TrackAnimationDamage()
		d.Clear(Color{B: 110, A: 255})
		d.FillRect(Rect{X: x, Y: 10, Width: 16, Height: 18}, Color{G: 255, A: 255})
		d.FillRect(Rect{X: 25, Y: 104, Width: 60, Height: 18}, Color{R: 255, A: 255})
		d.FloatingMaterial(Rect{X: 15, Y: 110, Width: 190, Height: 36}, 8, Color{}, Color{})
		return d
	}
	const scale = 2.5
	var h drawingHistory
	first := scene(12)
	draw(first, scale)
	h.remember(first, scale, "")
	if !r.hasIdleResources() {
		t.Fatal("full replay skipped the blurred panel")
	}
	if err := r.releaseIdleResources(); err != nil {
		t.Fatal(err)
	}
	next := scene(45)
	next.SetNativeDamage(Rect{Width: 220, Height: 36})
	changed := h.diff(next, scale, "")
	if changed.Width == 0 || changed.Width >= 60 {
		t.Fatal("animation damage was not narrowed", changed)
	}
	next.SetNativeDamage(changed)
	got, want := draw(next, scale), reference(scene(45), scale)
	if r.hasIdleResources() || !bytes.Equal(got.Pix, want.Pix) {
		t.Fatalf("blur allocated=%t, partial pixels equal=%t", r.hasIdleResources(), bytes.Equal(got.Pix, want.Pix))
	}
}
