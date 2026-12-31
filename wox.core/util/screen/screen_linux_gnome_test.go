//go:build linux && cgo

package screen

import "testing"

// Two differently scaled outputs share one logical stage. Moving the pointer
// must preserve the compositor's signed coordinates on each transition.
func TestGnomeLogicalMonitors(t *testing.T) {
	for _, display := range []Display{
		{Bounds: Rect{-1536, -100, 1536, 864}, Scale: 1.25},
		{Bounds: Rect{0, 0, 1920, 1080}, Scale: 2},
		{Bounds: Rect{-1536, -100, 1536, 864}, Scale: 1.25},
	} {
		b := display.Bounds
		got, err := gnomeMonitorSize(int32(b.X), int32(b.Y), int32(b.Width), int32(b.Height))
		if err != nil || got != (Size{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}) {
			t.Fatalf("monitor at %gx: %+v, %v", display.Scale, got, err)
		}
	}
	if _, err := gnomeMonitorSize(0, 0, 0, 1080); err == nil {
		t.Fatal("accepted empty monitor")
	}
}
