package tooltip

import (
	"testing"

	woxui "wox/ui/runtime"
)

// The compositor expects owner-local logical units even across mixed-scale outputs.
func TestPopupPlacementFollowsOwner(t *testing.T) {
	parent := &woxui.Window{}
	anchor := woxui.Rect{X: 10.25, Y: 104.5, Width: 30.5, Height: 30}
	for _, origin := range []woxui.Point{{}, {X: -1920, Y: -180}, {X: 1080.5, Y: 20.25}} {
		for side, want := range map[string]woxui.PopupSide{"top": woxui.PopupTop, "left": woxui.PopupLeft, "right": woxui.PopupRight, "bottom": woxui.PopupBottom, "": woxui.PopupBottom} {
			opts := Options{
				Side: side, OwnerX: float64(origin.X), OwnerY: float64(origin.Y),
				AnchorX: float64(origin.X + anchor.X), AnchorY: float64(origin.Y + anchor.Y),
				AnchorWidth: float64(anchor.Width), AnchorHeight: float64(anchor.Height),
			}
			got := popupPlacement(parent, opts)
			if got.Parent != parent || got.Anchor != anchor || got.Side != want || got.Gap != tooltipGapDip {
				t.Errorf("origin %+v side %q: %+v", origin, side, got)
			}
		}
	}
}
