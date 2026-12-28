package window

import (
	"image"
	"testing"
)

// An inserted highlight changes command count, and a changed clip changes
// already-recorded text. Both old and new paint must be covered.
func TestDrawingDamageRows(t *testing.T) {
	makeList := func(selected int, clipWidth float32) *DisplayList {
		d := &DisplayList{compositorSize: Size{Width: 650, Height: 480}}
		d.TrackDrawingDamage()
		for row := 0; row < 6; row++ {
			box := Rect{X: 10, Y: float32(row*64 + 10), Width: 480, Height: 32}
			clip := box
			if row == 4 {
				clip.Width = clipWidth
			}
			d.PushClipRect(clip)
			if row == selected {
				d.FillRect(box, Color{A: 255})
			}
			d.DrawText("Sample", box, TextStyle{Size: 15}, Color{A: 255})
			d.PopClipRect()
		}
		return d
	}
	before, after := makeList(1, 480), makeList(2, 320)
	parts := after.animationDamage(before, 1.25, make([]Rect, 0, 16))
	if len(parts) != 3 {
		t.Fatal("expected isolated old and new rows plus clip change", parts)
	}
	for _, row := range []int{1, 2, 4} {
		covered := false
		for _, r := range parts {
			covered = covered || rectsOverlap(r, Rect{X: 460, Y: float32(row*64 + 12), Width: 1, Height: 1})
		}
		if !covered {
			t.Fatal("missed", row)
		}
	}
	after.BeginOpacity(Rect{Width: 20, Height: 20}, .5)
	after.EndOpacity(Rect{Width: 20, Height: 20}, .5)
	if len(after.animationDamage(before, 1, parts[:0])) != 0 {
		t.Fatal("unmatched opacity")
	}
}

// Retained native scissor comparisons must abandon stale frame state.
func TestDrawingHistory(t *testing.T) {
	frame := func(text string) *DisplayList {
		d := &DisplayList{compositorSize: Size{Width: 500, Height: 300}}
		d.TrackDrawingDamage()
		d.DrawText(text, Rect{X: 10, Y: 20, Width: 100, Height: 30}, TextStyle{Size: 14}, Color{A: 255})
		return d
	}
	var h drawingHistory
	d := frame("before")
	h.remember(d, 1.5, "sans")
	d.reset()
	next := frame("after")
	if h.diff(next, 1.5, "sans").Width <= 100 {
		t.Fatal("text damage lost")
	}
	if h.diff(next, 2, "sans") != (Rect{}) || h.diff(next, 1.5, "serif") != (Rect{}) {
		t.Fatal("reused previous metrics")
	}
	next.SetDamage(Rect{Width: 50, Height: 40})
	h.remember(next, 1.5, "sans")
	if h.last.trackDrawing {
		t.Fatal("retained partial frame")
	}
}

// Only a standalone texture with a whole device-pixel period is promotable.
func TestDrawingTileRejectsFractionalPeriod(t *testing.T) {
	img, _ := NewImage(image.NewRGBA(image.Rect(0, 0, 96, 96)))
	var recorder LayerRecorder
	for _, scale := range []float32{1.5, 1.25} {
		scene := recorder.Paint(scale, func(d *DisplayList) { recorder.Tile(d, img, Size{Width: 64, Height: 64}) })
		if (scene != nil) != (scale == 1.5) {
			t.Fatal(scale)
		}
	}
}
