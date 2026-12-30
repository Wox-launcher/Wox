//go:build windows

package window

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
)

// Read both HWNDs before returning to the message pump. A posted follow-up
// move would leave the strip at the preceding sample on every reversal.
func TestWindowsTopAccessoryMovesInSameTurn(t *testing.T) {
	err := Run(func() error {
		owner, err := Open(WindowOptions{Title: "Accessory owner", Size: Size{Width: 400, Height: 80}})
		if err != nil {
			return err
		}
		defer owner.Close()
		child, err := Open(WindowOptions{Title: "Top accessory", Nonactivating: true, Transparent: true})
		if err != nil {
			return err
		}
		defer child.Close()
		if err = child.SetTopAccessory(owner, 90); err != nil {
			return err
		}
		if _, err = owner.Show(); err != nil {
			return err
		}
		if _, err = child.ShowInactive(); err != nil {
			return err
		}
		var info win.MONITORINFO
		info.CbSize = uint32(unsafe.Sizeof(info))
		if !win.GetMonitorInfo(win.MonitorFromWindow(owner.native.hwnd, win.MONITOR_DEFAULTTONEAREST), &info) {
			return fmt.Errorf("could not read owner work area")
		}
		for i := int32(0); i < 48; i++ {
			x := info.RcWork.Left + 20 + 200*(i%2)
			y := info.RcWork.Top + 17 + 140*(i%2)
			width := 360 + 75*(i%3)
			if !win.SetWindowPos(owner.native.hwnd, 0, x, y, width, 75, win.SWP_NOACTIVATE|win.SWP_NOZORDER) {
				return fmt.Errorf("move %d failed", i)
			}
			var body, strip win.RECT
			if !win.GetWindowRect(owner.native.hwnd, &body) || !win.GetWindowRect(child.native.hwnd, &strip) {
				return fmt.Errorf("move %d: failed to read window bounds", i)
			}
			monitor := win.MonitorFromWindow(owner.native.hwnd, win.MONITOR_DEFAULTTONEAREST)
			overlap := owner.native.topAccessoryBorderOverlap(body, monitorScale(monitor))
			if body.Left != x || body.Top != y || body.Right-body.Left != width ||
				strip.Left != body.Left || strip.Right != body.Right || strip.Bottom != body.Top+overlap ||
				strip.Top < info.RcWork.Top || strip.Top >= body.Top {
				return fmt.Errorf("move %d: owner %+v strip %+v overlap=%d", i, body, strip, overlap)
			}
		}
		if !win.SetWindowPos(owner.native.hwnd, 0, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE) {
			return fmt.Errorf("restack owner failed")
		}
		aboveOwner := false
		for cur := win.GetWindow(child.native.hwnd, win.GW_HWNDNEXT); cur != 0; cur = win.GetWindow(cur, win.GW_HWNDNEXT) {
			if cur == owner.native.hwnd {
				aboveOwner = true
				break
			}
		}
		if !aboveOwner {
			return fmt.Errorf("top accessory fell below owner after owner restack")
		}
		if !win.SetWindowPos(owner.native.hwnd, 0, info.RcWork.Left+20, info.RcWork.Top, 400, 75, win.SWP_NOACTIVATE|win.SWP_NOZORDER) {
			return fmt.Errorf("move owner to top edge failed")
		}
		var body, strip win.RECT
		if !win.GetWindowRect(owner.native.hwnd, &body) || !win.GetWindowRect(child.native.hwnd, &strip) {
			return fmt.Errorf("read bounds at top edge failed")
		}
		if strip.Top != body.Top || strip.Bottom != body.Top {
			return fmt.Errorf("clipped accessory must have 0 height without overlap: owner %+v strip %+v", body, strip)
		}
		if !win.SetWindowPos(owner.native.hwnd, 0, info.RcWork.Left+20, info.RcWork.Top+100, 400, 75, win.SWP_NOACTIVATE|win.SWP_NOZORDER) {
			return fmt.Errorf("move owner below top edge failed")
		}
		radius := 12
		if err = owner.SetWindowChrome(true, &radius); err != nil {
			return err
		}
		if !win.GetWindowRect(owner.native.hwnd, &body) || !win.GetWindowRect(child.native.hwnd, &strip) {
			return fmt.Errorf("read bounds with custom chrome failed")
		}
		if strip.Bottom != body.Top {
			return fmt.Errorf("custom chrome must have 0 border overlap: owner %+v strip %+v", body, strip)
		}
		if err = owner.SetWindowChrome(false, nil); err != nil {
			return err
		}
		if !win.GetWindowRect(owner.native.hwnd, &body) || !win.GetWindowRect(child.native.hwnd, &strip) {
			return fmt.Errorf("read bounds after restoring backdrop failed")
		}
		monitor := win.MonitorFromWindow(owner.native.hwnd, win.MONITOR_DEFAULTTONEAREST)
		if overlap := owner.native.topAccessoryBorderOverlap(body, monitorScale(monitor)); strip.Bottom != body.Top+overlap {
			return fmt.Errorf("restoring backdrop did not restore overlap=%d: owner %+v strip %+v", overlap, body, strip)
		}
		if err = child.Close(); err != nil || owner.native.topAccessory != nil {
			return fmt.Errorf("accessory teardown: %v, still attached=%v", err, owner.native.topAccessory != nil)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestWindowsAnimationFramesSurviveShowAndZeroHeightClip verifies that animation
// frames keep advancing across rapid Hide/Show cycles and after being clipped to
// zero height and restored to the same size.
func TestWindowsAnimationFramesSurviveShowAndZeroHeightClip(t *testing.T) {
	var frames atomic.Int32
	var testErr error
	err := Run(func() error {
		var winPtr *Window
		var err error
		winPtr, err = Open(WindowOptions{
			Title:         "Animation frame resilience",
			Size:          Size{Width: 400, Height: 90},
			Transparent:   true,
			Nonactivating: true,
			Topmost:       true,
			OnFrame: func(list *DisplayList, _ FrameInfo) {
				list.Clear(Color{})
				frames.Add(1)
				if winPtr != nil {
					_ = winPtr.RequestAnimationFrame()
				}
			},
		})
		if err != nil {
			return err
		}
		if err := winPtr.SetPointerPassthrough(true); err != nil {
			_ = winPtr.Close()
			return err
		}
		go func() {
			defer func() { _ = winPtr.Close() }()
			waitFrames := func(target int32, label string) error {
				deadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					if frames.Load() >= target {
						return nil
					}
					time.Sleep(10 * time.Millisecond)
				}
				return fmt.Errorf("%s: frames=%d, want >=%d", label, frames.Load(), target)
			}
			for i := 0; i < 5; i++ {
				base := frames.Load()
				if _, err := winPtr.ShowInactive(); err != nil {
					testErr = err
					return
				}
				if err := waitFrames(base+3, fmt.Sprintf("show cycle %d", i)); err != nil {
					testErr = err
					return
				}
				if err := winPtr.Hide(); err != nil {
					testErr = err
					return
				}
			}
			base := frames.Load()
			if _, err := winPtr.ShowInactive(); err != nil {
				testErr = err
				return
			}
			if err := waitFrames(base+2, "before zero-height clip"); err != nil {
				testErr = err
				return
			}
			var orig win.RECT
			if err := platformCall(func() {
				if !win.GetWindowRect(winPtr.native.hwnd, &orig) {
					testErr = fmt.Errorf("read original bounds failed")
					return
				}
				if !win.SetWindowPos(winPtr.native.hwnd, 0, orig.Left, orig.Top, orig.Right-orig.Left, 0, win.SWP_NOACTIVATE|win.SWP_NOZORDER) {
					testErr = fmt.Errorf("clip to zero height failed")
				}
			}); err != nil {
				testErr = err
				return
			}
			if testErr != nil {
				return
			}
			time.Sleep(60 * time.Millisecond)
			base = frames.Load()
			if err := platformCall(func() {
				if !win.SetWindowPos(winPtr.native.hwnd, 0, orig.Left, orig.Top, orig.Right-orig.Left, orig.Bottom-orig.Top, win.SWP_NOACTIVATE|win.SWP_NOZORDER) {
					testErr = fmt.Errorf("restore height failed")
				}
			}); err != nil {
				testErr = err
				return
			}
			if testErr != nil {
				return
			}
			if err := waitFrames(base+3, "after restoring from zero-height clip"); err != nil {
				testErr = err
				return
			}
		}()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if testErr != nil {
		t.Fatal(testErr)
	}
}

// The retry policy relies on repainting a complete frame after a busy flip.
func TestWindowsAccessoryPresentEligibility(t *testing.T) {
	frame := func() (*platformWindow, *DisplayList) {
		w := &platformWindow{accessoryParent: &platformWindow{}}
		w.focus.visible = true
		w.damageHistory.valid = true
		d := &DisplayList{}
		d.TrackAnimationDamage()
		d.SetNativeDamage(Rect{Width: 48, Height: 20})
		return w, d
	}
	w, d := frame()
	if !w.canDeferAccessoryPresent(d) {
		t.Fatal("partial accessory animation cannot yield")
	}
	for name, disable := range map[string]func(*platformWindow, *DisplayList){
		"owner":       func(w *platformWindow, _ *DisplayList) { w.accessoryParent = nil },
		"hidden":      func(w *platformWindow, _ *DisplayList) { w.focus.visible = false },
		"hit testing": func(w *platformWindow, _ *DisplayList) { w.options.PassThroughTransparent = true },
		"resize":      func(w *platformWindow, _ *DisplayList) { w.damageHistory.reset() },
		"static":      func(_ *platformWindow, d *DisplayList) { d.trackAnimation = false },
		"full":        func(_ *platformWindow, d *DisplayList) { d.SetNativeDamage(Rect{}) },
	} {
		window, list := frame()
		disable(window, list)
		if window.canDeferAccessoryPresent(list) {
			t.Errorf("%s should present synchronously", name)
		}
	}
}
