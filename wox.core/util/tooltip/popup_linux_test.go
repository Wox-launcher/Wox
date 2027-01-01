package tooltip

import (
	"errors"
	"os"
	"testing"
	"time"

	woxui "wox/ui/runtime"
	"wox/util/overlay"
)

// TestWaylandPopupKeepsFocus needs a real compositor that maps the owner as an xdg_toplevel.
func TestWaylandPopupKeepsFocus(t *testing.T) {
	if os.Getenv("WOX_LIVE_WAYLAND_POPUP") != "1" {
		t.Skip("requires an interactive Wayland desktop")
	}
	manager := woxui.NewWindowManager()
	defer overlay.SetWindowManager(overlay.WindowManager())
	overlay.SetWindowManager(manager)
	err := woxui.RunTask(func() error {
		const name = "popup-focus-test"
		var owner *woxui.ManagedWindow
		var openErr error
		focused := make(chan struct{}, 1)
		blurred := make(chan struct{}, 1)
		if err := woxui.Call(func() {
			owner, _, openErr = manager.Open("owner", woxui.WindowOptions{
				Size:    woxui.Size{Width: 440, Height: 140},
				OnFrame: func(*woxui.DisplayList, woxui.FrameInfo) {},
				OnFocus: func(e woxui.FocusEvent) {
					event := focused
					if !e.Active {
						event = blurred
					}
					select {
					case event <- struct{}{}:
					default:
					}
				},
			})
			if openErr == nil {
				_, openErr = owner.Show()
			}
		}); err != nil {
			return err
		}
		if openErr != nil {
			return openErr
		}
		defer woxui.Call(func() { Close(name); _ = owner.Close() })
		id := owner.Window().PopupParentID()
		if id == "" {
			return errors.New("expected a Wayland popup parent")
		}
		select {
		case <-focused:
		case <-time.After(3 * time.Second):
			return errors.New("owner never received focus")
		}
		if err := woxui.Call(func() {
			Show(t.Context(), Options{Name: name, PopupParentID: string(id), Text: "About", Side: "top", AnchorX: 10, AnchorY: 100, AnchorWidth: 32, AnchorHeight: 32})
		}); err != nil {
			return err
		}
		select {
		case <-blurred:
			return errors.New("tooltip took keyboard focus")
		case <-time.After(500 * time.Millisecond):
		}
		_, popup, _, shown := overlay.AutomationSurface(name)
		if !shown || popup.FrameSequence() == 0 {
			return errors.New("tooltip did not render")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
