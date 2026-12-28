//go:build linux

package window

import "testing"

func TestLinuxLayerShellStacksTopmostAboveLauncher(t *testing.T) {
	const (
		bottom  = int32(1)
		top     = int32(2)
		overlay = int32(3)
	)
	if got := testLinuxLayerShellStackLayer(false, false, false); got != top {
		t.Fatalf("launcher layer = %d, want TOP (%d) so query chrome stays below HUDs", got, top)
	}
	if got := testLinuxLayerShellStackLayer(true, false, false); got != overlay {
		t.Fatalf("topmost overlay layer = %d, want OVERLAY (%d)", got, overlay)
	}
	if got := testLinuxLayerShellStackLayer(false, true, false); got != overlay {
		t.Fatalf("screenshot layer = %d, want OVERLAY (%d) so capture chrome covers the launcher", got, overlay)
	}
	if got := testLinuxLayerShellStackLayer(false, false, true); got != bottom {
		t.Fatalf("desktop widget layer = %d, want BOTTOM (%d)", got, bottom)
	}
	if got := testLinuxLayerShellStackLayer(true, false, true); got != top {
		t.Fatalf("topmost desktop widget layer = %d, want TOP (%d)", got, top)
	}
	if testLinuxLayerShellStackLayer(true, false, false) <= testLinuxLayerShellStackLayer(false, false, false) {
		t.Fatal("topmost overlays must stack above the launcher query window")
	}
}

func TestLinuxLayerShellScreenshotCoversPanel(t *testing.T) {
	if got := testLinuxLayerShellExclusiveZone(false); got != 0 {
		t.Fatalf("launcher exclusive zone = %d, want 0 so a panel keeps its reserved strip", got)
	}
	if got := testLinuxLayerShellExclusiveZone(true); got != -1 {
		t.Fatalf("screenshot exclusive zone = %d, want -1 so the mask covers a panel", got)
	}
}

// TestLinuxLayerShellCommitBeforeSwapPolicy ensures normal show/resize commits stay
// atomic with eglSwapBuffers while retaining the occluded-overlay deadlock guard.
func TestLinuxLayerShellCommitBeforeSwapPolicy(t *testing.T) {
	if testLinuxShouldCommitLayerBeforeSwap(false, false) {
		t.Fatal("initial map frame must not commit before attaching the first buffer")
	}
	if testLinuxShouldCommitLayerBeforeSwap(false, true) {
		t.Fatal("unpresented surface has no prior frame callback to unblock")
	}
	if testLinuxShouldCommitLayerBeforeSwap(true, false) {
		t.Fatal("solo layer surface must let eglSwapBuffers commit state and buffer atomically")
	}
	if !testLinuxShouldCommitLayerBeforeSwap(true, true) {
		t.Fatal("presented surface with another visible layer window must retain the pre-swap commit guard")
	}
}

// TestLinuxOverlayPresentScheduling avoids scheduling a second GTK composite pass
// when no embedded WebView overlay is active or waiting to be cleared.
func TestLinuxOverlayPresentScheduling(t *testing.T) {
	if testLinuxShouldScheduleOverlayPresent(false, false, false) {
		t.Fatal("ordinary frames without embedded overlay content must not schedule overlay present")
	}
	if !testLinuxShouldScheduleOverlayPresent(false, true, false) {
		t.Fatal("active embedded overlay frame must schedule overlay present")
	}
	if !testLinuxShouldScheduleOverlayPresent(false, false, true) {
		t.Fatal("first frame after closing an embedded overlay must schedule one clearing pass")
	}
	if testLinuxShouldScheduleOverlayPresent(true, true, true) {
		t.Fatal("embedded top-accessory child must never schedule its unused overlay area")
	}
}

// TestLinuxOverlayPresentSchedulingPath verifies the production helper only
// queues idle work when required and sets the matching pending clear state.
func TestLinuxOverlayPresentSchedulingPath(t *testing.T) {
	if scheduled, pending := testLinuxScheduleOverlayPresent(true, false, false, true); scheduled || pending {
		t.Fatal("single-surface windows have no overlay to clear")
	}
	if scheduled, _ := testLinuxScheduleOverlayPresent(false, false, false, false); scheduled {
		t.Fatal("ordinary frame must not queue an overlay idle")
	}
	if scheduled, pending := testLinuxScheduleOverlayPresent(false, false, true, false); !scheduled || pending {
		t.Fatalf("active embedded overlay = scheduled:%v pending:%v, want scheduled and no clear", scheduled, pending)
	}
	if scheduled, pending := testLinuxScheduleOverlayPresent(false, false, false, true); !scheduled || !pending {
		t.Fatalf("closing embedded overlay = scheduled:%v pending:%v, want scheduled clearing pass", scheduled, pending)
	}
	if scheduled, _ := testLinuxScheduleOverlayPresent(false, true, true, true); scheduled {
		t.Fatal("embedded top-accessory child must not queue an overlay idle")
	}
}

// TestLinuxTopAccessorySeparateSurfacePolicy isolates layer-shell accessories on
// their own wl_surface while preserving embedded attachment for GNOME Wayland and X11.
func TestLinuxTopAccessorySeparateSurfacePolicy(t *testing.T) {
	if !testLinuxTopAccessoryUsesSeparateSurface(true, true) {
		t.Fatal("layer-shell owner and child should use a separate accessory surface")
	}
	if testLinuxTopAccessoryUsesSeparateSurface(false, true) ||
		testLinuxTopAccessoryUsesSeparateSurface(true, false) ||
		testLinuxTopAccessoryUsesSeparateSurface(false, false) {
		t.Fatal("non-layer-shell sessions must keep embedded top accessory attachment")
	}
}

// TestLinuxAnimationTickAutoIdlesWhenUnscheduled ensures idle GTK frame clocks
// stop ticking once no animation frame is pending.
func TestLinuxAnimationTickAutoIdlesWhenUnscheduled(t *testing.T) {
	if !testLinuxShouldContinueAnimationTick(false, true, true) {
		t.Fatal("visible window with a pending animation frame must keep ticking")
	}
	if testLinuxShouldContinueAnimationTick(false, true, false) {
		t.Fatal("tick callback must stop when no animation frame is pending")
	}
	if testLinuxShouldContinueAnimationTick(false, false, true) || testLinuxShouldContinueAnimationTick(true, true, true) {
		t.Fatal("hidden or closed window must stop animation ticks")
	}
}
