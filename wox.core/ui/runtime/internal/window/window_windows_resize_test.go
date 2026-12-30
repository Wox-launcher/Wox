//go:build windows

package window

import (
	"fmt"
	"os"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// Simulate an already running vsync waiter so the test never needs a desktop.
func TestWindowsBackloggedPaint(t *testing.T) {
	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(event)
	q := &windowsFrameQueue{signal: event, outstanding: 2, singlePlane: true, lastPresent: time.Now()}
	w := &platformWindow{
		hwnd: 1, focus: focusRuntime{visible: true}, animationVsyncRunning: true,
		renderer: &nativeRenderer{frameQueue: q}, damageHistory: bufferDamageHistory{valid: true},
	}
	if !w.deferBackloggedPaint() || !w.animationFramePending || w.damageHistory.valid {
		t.Fatal("backlog must schedule a full repaint")
	}
	if err := windows.SetEvent(event); err != nil {
		t.Fatal(err)
	}
	w.expansionWaiting = true
	if w.deferBackloggedPaint() || q.outstanding != 2 {
		t.Fatal("paint consumed the expansion worker's signal")
	}
	w.expansionWaiting = false
	if w.deferBackloggedPaint() || q.outstanding != 1 {
		t.Fatal("a completed frame should make room for the next paint")
	}
	q.outstanding = 2
	q.lastPresent = time.Now().Add(-time.Second)
	if w.deferBackloggedPaint() {
		t.Fatal("stale signals must not starve the window")
	}
	q.lastPresent = time.Now()
	q.singlePlane = false
	if w.deferBackloggedPaint() {
		t.Fatal("the main signal cannot pace multiple planes")
	}
}

// Model the initial DXGI signal and two quick presents with an auto-reset
// event. A delayed signal for the first frame cannot release the second.
func TestWindowsExpansionSignal(t *testing.T) {
	event, err := windows.CreateEvent(nil, 0, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(event)
	q := &windowsFrameQueue{signal: event, outstanding: 1, singlePlane: true}
	q.drain()
	if q.outstanding != 0 {
		t.Fatal("initial signal was not consumed")
	}
	q.outstanding++
	q.drain()
	q.outstanding++
	if signal := q.expansionSignal(); signal != 0 {
		windows.CloseHandle(signal)
		t.Fatal("older frame still pending")
	}
	if err := windows.SetEvent(event); err != nil {
		t.Fatal(err)
	}
	q.drain()
	q.singlePlane = false
	if signal := q.expansionSignal(); signal != 0 {
		windows.CloseHandle(signal)
		t.Fatal("main signal cannot confirm an overlay")
	}
	q.singlePlane = true
	signal := q.expansionSignal()
	if signal == 0 || signal == event {
		t.Fatal("worker did not obtain an independent handle")
	}
	defer windows.CloseHandle(signal)
	if status, err := windows.WaitForSingleObject(signal, 0); err != nil || status != uint32(windows.WAIT_TIMEOUT) {
		t.Fatal("older frame released the expansion", status, err)
	}
	if err := windows.SetEvent(event); err != nil {
		t.Fatal(err)
	}
	if status, err := windows.WaitForSingleObject(signal, 0); err != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatal("missed the prepared frame", status, err)
	}
}

func TestWindowsResizeNeedsPreparedFrame(t *testing.T) {
	tests := []struct {
		name                string
		width, height       int
		preparedFrameNeeded bool
	}{
		{name: "same size", width: 640, height: 360},
		{name: "grow height", width: 640, height: 480, preparedFrameNeeded: true},
		{name: "grow width", width: 800, height: 360, preparedFrameNeeded: true},
		{name: "grow both", width: 800, height: 480, preparedFrameNeeded: true},
		{name: "shrink height", width: 640, height: 240},
		{name: "shrink width", width: 480, height: 360},
		{name: "mixed dimensions", width: 800, height: 240},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := windowsResizeNeedsPreparedFrame(640, 360, test.width, test.height); got != test.preparedFrameNeeded {
				t.Fatalf("prepared frame needed = %t, want %t", got, test.preparedFrameNeeded)
			}
		})
	}
}

// TestWindowsInteractiveResizeFrame exercises native sizing without the programmatic resize helper.
func TestWindowsInteractiveResizeFrame(t *testing.T) {
	if os.Getenv("WOX_WINDOWS_RESIZE_INTEGRATION") != "1" {
		t.Skip("set WOX_WINDOWS_RESIZE_INTEGRATION=1 to run the native resize test")
	}
	err := Run(func() error {
		var lastFrame FrameInfo
		window, err := Open(WindowOptions{
			Title: "Wox resize test", Size: Size{Width: 320, Height: 240}, Resizable: true,
			OnFrame: func(list *DisplayList, frame FrameInfo) {
				lastFrame = frame
				list.FillRect(Rect{Width: frame.Size.Width, Height: frame.Size.Height}, Color{A: 255})
			},
		})
		if err != nil {
			return err
		}
		defer window.Close()
		if _, err := window.Show(); err != nil {
			return err
		}
		for _, scale := range []float32{1, 1.5, 2} {
			window.native.scale = scale
			var client win.RECT
			win.GetClientRect(window.native.hwnd, &client)
			width, height := client.Right+120, client.Bottom+90
			// Negative origins must not affect the physical dimensions passed to rendering.
			target := win.RECT{Left: -1000, Top: -800, Right: -1000 + width, Bottom: -800 + height}
			win.SendMessage(window.native.hwnd, windowsWMSizing, 8, uintptr(unsafe.Pointer(&target)))
			if lastFrame.PixelSize != (PixelSize{Width: int(width), Height: int(height)}) || lastFrame.Size.Width != float32(width)/scale {
				return fmt.Errorf("resize was not prepared at scale %v: %+v", scale, lastFrame)
			}
			// Commit growth, then shrink through native messages rather than SetBounds.
			for _, size := range []PixelSize{{Width: int(width), Height: int(height)}, {Width: int(width - 60), Height: int(height - 40)}} {
				if !win.SetWindowPos(window.native.hwnd, 0, 0, 0, int32(size.Width), int32(size.Height), win.SWP_NOMOVE|win.SWP_NOZORDER|win.SWP_NOACTIVATE) {
					return fmt.Errorf("native resize failed")
				}
				if lastFrame.PixelSize != size {
					return fmt.Errorf("native resize returned before painting %v: %+v", size, lastFrame)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Exercise cancellation on the UI thread before a queued DWM completion can run.
func TestWindowsPreparedHeightExpansion(t *testing.T) {
	if os.Getenv("WOX_WINDOWS_RESIZE_INTEGRATION") != "1" {
		t.Skip("set WOX_WINDOWS_RESIZE_INTEGRATION=1 to run the native resize test")
	}
	err := Run(func() error {
		var lastFrame FrameInfo
		var frames int
		window, err := Open(WindowOptions{
			Title: "Wox expansion test", Size: Size{Width: 320, Height: 120}, AsyncHeightExpansion: true,
			OnFrame: func(list *DisplayList, frame FrameInfo) {
				frames++
				lastFrame = frame
				list.FillRect(Rect{Width: frame.Size.Width, Height: frame.Size.Height}, Color{A: 255})
			},
		})
		if err != nil {
			return err
		}
		defer window.Close()
		if _, err = window.Show(); err != nil {
			return err
		}
		w := window.native
		small, err := window.Bounds()
		if err != nil {
			return err
		}
		large := small
		large.Height += 100
		start := lastFrame.PixelSize
		if err = window.SetBounds(large); err != nil {
			return err
		}
		first := w.pendingExpansion
		if first == nil || first.Height != logicalToPhysical(large.Height, w.scale) {
			return fmt.Errorf("expected deferred growth at scale %v, got %v", w.scale, first)
		}
		preparedAt := frames
		if err = window.SetBounds(large); err != nil {
			return err
		}
		finishWindowResize(w.hwnd, false)
		if frames != preparedAt {
			return fmt.Errorf("paint replaced the prepared frame before the DWM wait completed")
		}
		if visible, err := window.Bounds(); err != nil || visible != small || w.pendingExpansion != first || lastFrame.PixelSize != *first {
			return fmt.Errorf("old clip or prepared surface changed: visible=%v frame=%v pending=%v", visible, lastFrame.PixelSize, w.pendingExpansion)
		}
		if err = window.SetBounds(small); err != nil {
			return err
		}
		if w.pendingExpansion != nil || lastFrame.PixelSize != start || w.renderer.height != start.Height {
			return fmt.Errorf("cancel did not restore %v: frame=%v renderer=%d", start, lastFrame.PixelSize, w.renderer.height)
		}
		if err = window.SetBounds(large); err != nil {
			return err
		}
		if w.pendingExpansion == nil || w.pendingExpansion == first {
			return fmt.Errorf("same-sized replacement reused an earlier wait")
		}
		w.handleDisplayChange(w.hwnd)
		if w.pendingExpansion != nil {
			return fmt.Errorf("display change retained an expansion")
		}
		if err = window.SetBounds(large); err != nil {
			return err
		}
		if err = window.Hide(); err != nil {
			return err
		}
		if w.pendingExpansion != nil {
			return fmt.Errorf("hide retained an expansion")
		}
		if _, err = window.Show(); err != nil {
			return err
		}
		if err = window.SetBounds(large); err != nil {
			return err
		}
		if w.pendingExpansion == nil {
			return fmt.Errorf("show did not allow a new expansion")
		}
		if err = window.Close(); err != nil {
			return err
		}
		if w.pendingExpansion != nil {
			return fmt.Errorf("destroy retained an expansion")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
