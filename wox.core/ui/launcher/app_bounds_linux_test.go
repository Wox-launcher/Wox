//go:build linux

package launcher

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	woxui "wox/ui/runtime"
)

// TestLauncherToolbarResizeSupersedesPendingShrink keeps a restored footer from
// being lost when GTK still reports the size preceding a queued shrink.
func TestLauncherToolbarResizeSupersedesPendingShrink(t *testing.T) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		t.Skip("native Linux display is unavailable")
	}
	app := New(false, nil)
	defer app.cancel()
	app.uiCall = nil
	app.show.WindowWidth = 750
	app.querySession.editor = woxui.NewTextEditor("wpm uninstall fixture")
	app.appearance.palette = defaultPalette()
	result := make(chan error, 1)
	var resizeErr error
	resized := false
	err := woxui.Run(func() error {
		window, err := woxui.Open(woxui.WindowOptions{
			Title: "Wox toolbar resize regression",
			Size:  woxui.Size{Width: 750, Height: 115},
			OnFrame: func(_ *woxui.DisplayList, _ woxui.FrameInfo) {
				if resized {
					return
				}
				resized = true
				// Resize during rendering, before GTK delivers ConfigureNotify.
				for _, visible := range []bool{true, false, true} {
					wantHeight := float32(75)
					app.toolbar.toolbarMsg = nil
					if visible {
						app.toolbar.toolbarMsg = &toolbarMessage{ID: "uninstall", Title: "Plugin uninstalled"}
						wantHeight = 115
					}
					if err := app.applyWindowBounds(); err != nil {
						resizeErr = err
						return
					}
					if app.requestedWindowBounds.Height != wantHeight {
						resizeErr = fmt.Errorf("requested height = %v, want %v", app.requestedWindowBounds.Height, wantHeight)
						return
					}
				}
			},
		})
		if err != nil {
			return err
		}
		app.window = window
		if _, err := window.Show(); err != nil {
			return err
		}
		go func() {
			defer woxui.Call(func() { window.Close() })
			var bounds woxui.Rect
			var stableSince time.Time
			// GTK may still report the old size, or briefly report the initial 115
			// before delivering the queued shrink. Require a stable restored size.
			for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(25 * time.Millisecond) {
				var sampleErr error
				callErr := woxui.Call(func() {
					sampleErr = resizeErr
					if resized && sampleErr == nil {
						bounds, sampleErr = window.Bounds()
					}
				})
				if callErr != nil || sampleErr != nil {
					result <- errors.Join(callErr, sampleErr)
					return
				}
				if bounds.Width != 750 || bounds.Height != 115 {
					stableSince = time.Time{}
					continue
				}
				if stableSince.IsZero() {
					stableSince = time.Now()
				} else if time.Since(stableSince) >= 200*time.Millisecond {
					result <- nil
					return
				}
			}
			result <- fmt.Errorf("last toolbar bounds = %+v, want stable 750x115 logical units", bounds)
		}()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
