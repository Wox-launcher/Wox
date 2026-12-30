package window

import (
	"bytes"
	"testing"
)

// Exercise edits, moving text and opacity groups on alternating WARP buffers.
// A stale glyph or caret can survive a frame before its buffer returns.
func TestWindowsAnimatedTextDamage(t *testing.T) {
	_, first := windowsTransformTarget(t, 600, 450)
	_, second := windowsTransformTarget(t, 600, 450)
	_, reference := windowsTransformTarget(t, 600, 450)
	var history drawingHistory
	var buffers bufferDamageHistory
	for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5, 1} {
		for i, text := range []string{"a", "ab", "abc", "sample", "b", "new", "text", "a"} {
			d := &DisplayList{compositorSize: Size{Width: 600 / scale, Height: 450 / scale}}
			d.TrackAnimationDamage()
			d.Clear(Color{B: 80, A: 180})
			x := float32(i) * 3.25
			ink := Rect{X: 15 + x, Y: 4, Width: 16, Height: 8}
			d.BeginOpacity(ink, .5)
			d.FillRoundedRect(ink, 3, Color{R: 120, A: 230})
			d.EndOpacity(ink, .5)
			box := Rect{X: 12.25 + x, Y: 16, Width: 122, Height: 24}
			d.PushClipRect(Rect{X: 13, Y: 16, Width: 98, Height: 24})
			d.DrawText(text, box, TextStyle{Size: 16}, Color{A: 255})
			d.DrawCaret(Rect{X: 20 + x, Y: 18, Width: 1, Height: 18}, Color{R: 255, A: 255}, i%2 == 0)
			d.PopClipRect()
			d.DrawText("row "+text, Rect{X: 30, Y: 54, Width: 120, Height: 24}, TextStyle{Size: 14}, Color{G: 255, A: 255})
			d.FloatingMaterial(Rect{X: 10, Y: 138, Width: 220, Height: 32}, 8, Color{}, Color{})
			want := reference(d, scale)
			changed := history.diff(d, scale, "")
			repair := buffers.accumulate(changed, changed == (Rect{}))
			// Each scale starts with two full paints, one per buffer.
			if (repair == (Rect{})) != (i < 2) || d.overlapsMaterial(repair, scale) {
				t.Fatalf("scale %g frame %d: unexpected repair %+v", scale, i, repair)
			}
			d.SetNativeDamage(repair)
			draw := first
			if i%2 != 0 {
				draw = second
			}
			if got := draw(d, scale); !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("scale %g frame %d: retained edit differs from full repaint", scale, i)
			}
			history.remember(d, scale, "")
		}
	}
}

// A text replacement must not hide changes outside its own footprint.
func TestWindowsAnimatedTextFallback(t *testing.T) {
	frame := func(label string, y float32) *DisplayList {
		d := &DisplayList{compositorSize: Size{Width: 240, Height: 180}}
		d.TrackAnimationDamage()
		d.DrawText(label, Rect{X: 12, Y: y, Width: 85, Height: 20}, TextStyle{Size: 14}, Color{A: 255})
		d.FloatingMaterial(Rect{X: 10, Y: 138, Width: 220, Height: 32}, 8, Color{}, Color{})
		return d
	}
	var history drawingHistory
	history.remember(frame("old", 15), 1.5, "")
	for name, change := range map[string]func(*DisplayList){
		"clear":     func(d *DisplayList) { d.Clear(Color{A: 255}) },
		"material":  func(d *DisplayList) { d.commands[1].radius++ },
		"halo":      func(d *DisplayList) { d.commands[0].rect.Y = 116 },
		"partial":   func(d *DisplayList) { d.SetDamage(Rect{Width: 10, Height: 10}) },
		"selection": func(d *DisplayList) { d.FillRect(Rect{Width: 32, Height: 20}, Color{A: 180}) },
		"group": func(d *DisplayList) {
			d.BeginOpacity(Rect{Width: 100, Height: 40}, .5)
			d.EndOpacity(Rect{Width: 100, Height: 40}, .5)
		},
	} {
		next := frame("new", 15)
		change(next)
		if r := history.diff(next, 1.5, ""); r != (Rect{}) {
			t.Errorf("%s unexpectedly narrowed to %+v", name, r)
		}
	}
}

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

// Alternate two WARP targets to catch stale edges, double blending and
// accidental clears of the stationary pixels between animated ends.
func TestWindowsAccessoryDamagePair(t *testing.T) {
	const width, height = 600, 120
	first, _ := windowsTransformTarget(t, width, height)
	second, _ := windowsTransformTarget(t, width, height)
	_, reference := windowsTransformTarget(t, width, height)
	var history drawingHistory
	var buffers bufferDamageHistory
	for _, scale := range []float32{1, 1.25, 1.5, 2, 2.5, 1} {
		size := Size{Width: width / scale, Height: height / scale}
		for i, offset := range []float32{1, 6.5, 12, 9, 1.25, 8, 11} {
			d := &DisplayList{compositorSize: size}
			d.TrackAnimationDamage()
			d.Clear(Color{B: 80, A: 40})
			d.FillRect(Rect{X: size.Width/2 - 4, Width: 8, Height: size.Height}, Color{G: 255, A: 170})
			d.PushClipRect(Rect{Width: size.Width, Height: size.Height})
			for _, x := range []float32{size.Width - 34 - offset, offset} {
				d.PushTransform(TranslationTransform(x, 0))
				d.FillRoundedRect(Rect{Width: 34, Height: size.Height}, 6, Color{R: 200, A: 180})
				d.PopTransform()
			}
			d.PopClipRect()
			want := reference(d, scale)
			var parts [16]Rect
			changes := history.changes(d, scale, "", parts[:0])
			var left, right Rect
			if len(changes) == 2 {
				left, right = buffers.accumulatePair(changes[0], changes[1], size, scale)
			} else {
				buffers.accumulate(Rect{}, true)
			}
			if (left.Width > 0 && right.Width > 0) != (i >= 2) {
				t.Fatalf("scale %g frame %d: unexpected damage %+v %+v", scale, i, left, right)
			}
			d.SetNativeDamage(left)
			target := first
			if i%2 != 0 {
				target = second
			}
			if err := target.renderFrame(d, scale, false, right); err != nil {
				t.Fatal(err)
			}
			got, err := readWindowsOffscreenPixels(target, width, height)
			if err != nil || !bytes.Equal(got, want.Pix) {
				t.Fatalf("scale %g frame %d: retained pair differs from full repaint, err=%v", scale, i, err)
			}
			history.remember(d, scale, "")
		}
	}
}

// A dropped flip, competing single-region repaint or a closing gap must
// invalidate the split before the old back buffer is used again.
func TestWindowsAccessoryDamageTransitions(t *testing.T) {
	size := Size{Width: 200, Height: 40}
	left := Rect{Width: 20, Height: 40}
	right := Rect{X: 180, Width: 20, Height: 40}
	var h bufferDamageHistory
	checkFull := func(a, b Rect) {
		t.Helper()
		if a != (Rect{}) || b != (Rect{}) {
			t.Fatalf("expected full repair, got %+v %+v", a, b)
		}
	}
	checkFull(h.accumulatePair(right, left, size, 1.25))
	if a, b := h.accumulatePair(left, right, size, 1.25); a != left || b != right {
		t.Fatalf("unexpected pair after reordering: %+v %+v", a, b)
	}
	if got := h.accumulate(Rect{X: 60, Width: 8, Height: 20}, false); got != unionRects(left, right) {
		t.Fatalf("single repair missed one end: %+v", got)
	}
	checkFull(h.accumulatePair(left, right, size, 1.25))
	h.reset()
	checkFull(h.accumulatePair(left, right, size, 1.25))
	checkFull(h.accumulatePair(Rect{Width: 120, Height: 40}, right, size, 1.25))
	h.reset()
	near := Rect{X: 20.1, Width: 20, Height: 40}
	checkFull(h.accumulatePair(left, near, size, 1.25))
	checkFull(h.accumulatePair(left, near, size, 1.25))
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

// Verify that top accessories using TrackDrawingDamage (whose command counts can
// vary frame-to-frame, such as procedural holiday effects) still narrow single
// edits, split two distant ends, and satisfy nonblocking present eligibility.
func TestWindowsAccessoryTrackDrawingDamagePair(t *testing.T) {
	const width, height = 600, 120
	first, _ := windowsTransformTarget(t, width, height)
	second, _ := windowsTransformTarget(t, width, height)
	_, reference := windowsTransformTarget(t, width, height)
	var history drawingHistory
	var buffers bufferDamageHistory
	scale := float32(2)
	size := Size{Width: width / scale, Height: height / scale}
	win := &platformWindow{accessoryParent: &platformWindow{}}
	win.focus.visible = true

	for i, offset := range []float32{2, 6, 10, 14, 8} {
		previous := buffers
		buffers.accumulate(Rect{}, !previous.valid)
		d := &DisplayList{compositorSize: size}
		d.TrackDrawingDamage()
		d.Clear(Color{B: 60, A: 40})
		// Stationary center band plus two distant moving sprites; alternate an extra
		// transient sprite on the left end so command count changes across frames.
		d.FillRect(Rect{X: size.Width/2 - 12, Width: 24, Height: size.Height}, Color{G: 180, A: 160})
		d.FillRoundedRect(Rect{X: offset, Y: 4, Width: 24, Height: size.Height - 8}, 4, Color{R: 220, A: 200})
		if i%2 == 1 {
			d.FillRoundedRect(Rect{X: offset + 4, Y: 12, Width: 10, Height: 10}, 2, Color{R: 255, G: 220, A: 220})
		}
		d.FillRoundedRect(Rect{X: size.Width - 28 - offset, Y: 4, Width: 24, Height: size.Height - 8}, 4, Color{B: 220, A: 200})

		want := reference(d, scale)
		var right Rect
		if previous.valid && buffers.valid {
			right = resolveWindowsAnimationDamage(d, &history, previous, &buffers, scale, true)
		}
		win.damageHistory = buffers
		if (d.NativeDamage().Width > 0 && right.Width > 0) != (i >= 2) {
			t.Fatalf("frame %d: unexpected split damage left=%+v right=%+v", i, d.NativeDamage(), right)
		}
		if i >= 2 && !win.canDeferAccessoryPresent(d) {
			t.Fatalf("frame %d: expected split TrackDrawingDamage frame to allow nonblocking present", i)
		}
		target := first
		if i%2 != 0 {
			target = second
		}
		if err := target.renderFrame(d, scale, false, right); err != nil {
			t.Fatal(err)
		}
		got, err := readWindowsOffscreenPixels(target, width, height)
		if err != nil || !bytes.Equal(got, want.Pix) {
			t.Fatalf("frame %d: retained split TrackDrawingDamage differs from full repaint, err=%v", i, err)
		}
		history.remember(d, scale, "")
	}
}
