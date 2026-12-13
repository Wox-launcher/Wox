package widget

import (
	"testing"

	ui "wox/ui/runtime"
)

// TestInvalidateKeyRectOffsetsAndClips repaints one row of a keyed surface in window coordinates.
func TestInvalidateKeyRectOffsetsAndClips(t *testing.T) {
	host := NewHost(func(ui.FrameInfo) Widget {
		return Stack{Width: 200, Height: 160, Children: []StackChild{{Left: 40, Top: 40, Child: Gesture{ID: "grid", Child: Container{Width: 100, Height: 60}}}}}
	})
	services := &fakeHostServices{}
	host.AttachServices(services)
	defer host.Dispose()
	host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 200, Height: 160}, Scale: 1})

	// A very wide local rectangle is clipped to the surface and offset by its window origin.
	if !host.InvalidateKeyRect("grid", ui.Rect{Y: 20, Width: 1 << 20, Height: 10}) {
		t.Fatal("key not found")
	}
	if want := (ui.Rect{X: 40, Y: 60, Width: 100, Height: 10}); services.invalidatedRect != want {
		t.Fatalf("invalidated %+v, want %+v", services.invalidatedRect, want)
	}
	before := services.invalidations
	if host.InvalidateKeyRect("grid", ui.Rect{Y: 500, Width: 10, Height: 10}) || services.invalidations != before {
		t.Fatal("a rectangle outside the surface must not invalidate anything")
	}
	if host.InvalidateKeyRect("missing", ui.Rect{Width: 10, Height: 10}) {
		t.Fatal("unknown key reported as invalidated")
	}
}
