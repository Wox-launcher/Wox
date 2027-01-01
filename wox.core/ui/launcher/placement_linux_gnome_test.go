//go:build linux

package launcher

import (
	"fmt"
	"os"
	"testing"
	"time"

	ui "wox/ui/runtime"
	"wox/util/gnomeshell"
)

// Run in a GNOME Wayland session with the Wox extension enabled. Check the
// compositor's frame independently so two wrong conversions cannot cancel out.
func TestGNOMELiveLauncherContentOrigin(t *testing.T) {
	if os.Getenv("WOX_LIVE_GNOME_PLACEMENT") != "1" {
		t.Skip("requires a GNOME Shell session with the Wox extension")
	}
	err := ui.RunTask(func() error {
		openWindow := func(options ui.WindowOptions) (*ui.Window, error) {
			var window *ui.Window
			var openErr error
			if err := ui.Call(func() { window, openErr = ui.Open(options) }); err != nil {
				return nil, err
			}
			return window, openErr
		}
		owner, err := openWindow(ui.WindowOptions{Title: "Wox"})
		if err != nil {
			return err
		}
		defer owner.Close()
		strip, err := openWindow(ui.WindowOptions{Title: "Test strip", Nonactivating: true, Transparent: true})
		if err != nil {
			return err
		}
		defer strip.Close()
		bounds := ui.Rect{X: 200, Y: 250, Width: 400, Height: 180}
		if err := owner.SetBounds(bounds); err != nil {
			return err
		}
		if err := strip.SetTopAccessory(owner, 83.5); err != nil {
			return err
		}
		if _, err := strip.ShowInactive(); err != nil {
			return err
		}
		app := &App{window: owner, requestedWindowBounds: bounds, lifecycleCtx: t.Context()}
		app.prepareLauncherPlacement()
		if _, err := owner.Show(); err != nil {
			return err
		}
		// Mapping is asynchronous. GTK rounds the strip up to 84 logical units.
		deadline := time.Now().Add(2 * time.Second)
		for {
			x, y, err := gnomeshell.Origin()
			if err == nil && x == 200 && y == 166 {
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("expected frame at (200,166), got (%d,%d), err=%v", x, y, err)
			}
			time.Sleep(20 * time.Millisecond)
		}
		if x, y, ok := app.launcherDesktopOrigin(); !ok || x != 200 || y != 250 {
			return fmt.Errorf("expected content at (200,250), got (%d,%d), ok=%t", x, y, ok)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
