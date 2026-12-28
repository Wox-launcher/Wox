//go:build windows

package window

import (
	"testing"
	"time"

	"github.com/lxn/win"
)

// A detached queue can keep its local active HWND even after the desktop
// foreground changes. The launcher must receive one ordinary blur in that case.
func TestWindowsAttachedForegroundRecoversMissedBlur(t *testing.T) {
	const self, external = win.HWND(0x1001), win.HWND(0x2001)
	var events []FocusEvent
	w := &platformWindow{
		hwnd:    self,
		options: WindowOptions{OnFocus: func(e FocusEvent) { events = append(events, e) }},
		focus: focusRuntime{
			epoch: 3, visible: true, active: true, activationConfirmed: true,
			foregroundHook: 1, previousForeground: external, restorePreviousOnHide: true,
		},
	}

	w.checkAttachedForeground(3, external, external, self)
	w.checkAttachedForeground(3, external, external, self)
	w.handleBlur(external)
	if len(events) != 1 || events[0].Epoch != 3 || events[0].Active {
		t.Fatalf("expected one blur for the attached show, got %+v", events)
	}
	if w.focus.active || w.focus.restorePreviousOnHide || w.focus.previousForeground != 0 {
		t.Fatalf("missed blur left focus or restore state behind: %+v", w.focus)
	}
}

// A queued foreground check can outlive its show or race native focus handling.
func TestWindowsAttachedForegroundRejectsStaleOrProtectedChanges(t *testing.T) {
	const self, external = win.HWND(0x1001), win.HWND(0x2001)
	for _, tc := range []struct {
		name                            string
		setup                           func(*platformWindow)
		event, foreground, threadActive win.HWND
	}{
		{"direct activation", func(w *platformWindow) { w.focus.foregroundHook = 0 }, external, external, self},
		{"next show", func(w *platformWindow) { w.focus.epoch++ }, external, external, self},
		{"hidden", func(w *platformWindow) { w.focus.visible = false }, external, external, self},
		{"unconfirmed", func(w *platformWindow) { w.focus.activationConfirmed = false }, external, external, self},
		{"guard", func(w *platformWindow) { w.focus.blurGuardUntil = time.Now().Add(time.Second) }, external, external, self},
		{"dialog", func(w *platformWindow) { w.nativeDialogActive = true }, external, external, self},
		{"file drag", func(w *platformWindow) { w.fileDragActive = true }, external, external, self},
		{"focus returned", nil, external, self, self},
		{"foreground changed again", nil, external, 0x3001, self},
		{"no foreground", nil, 0, 0, self},
		{"own window", nil, self, self, self},
		{"thread already deactivated", nil, external, external, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &platformWindow{
				hwnd:  self,
				focus: focusRuntime{epoch: 3, visible: true, active: true, activationConfirmed: true, foregroundHook: 1},
			}
			if tc.setup != nil {
				tc.setup(w)
			}
			w.checkAttachedForeground(3, tc.event, tc.foreground, tc.threadActive)
			if w.focus.blurGuardTimer != nil {
				w.focus.blurGuardTimer.Stop()
			}
			if !w.focus.active {
				t.Fatal("unexpected blur from foreground check")
			}
		})
	}
}

// A single click can deliver several native messages, some without a target.
func TestWindowsGuardedBlurRechecksForegroundOnce(t *testing.T) {
	const self, external = win.HWND(0x1001), win.HWND(0x2001)
	var events []FocusEvent
	w := &platformWindow{
		hwnd:    self,
		options: WindowOptions{OnFocus: func(e FocusEvent) { events = append(events, e) }},
		focus: focusRuntime{
			epoch: 3, visible: true, active: true, activationConfirmed: true,
			blurGuardUntil: time.Now().Add(time.Minute), restorePreviousOnHide: true,
		},
	}
	t.Cleanup(w.stopBlurChecks)
	w.handleBlur(0)
	timer := w.focus.blurGuardTimer
	w.handleBlur(external)
	w.handleBlur(0)
	if timer == nil || timer != w.focus.blurGuardTimer || !w.focus.active || len(events) != 0 {
		t.Fatal("expected one pending check and no blur during the guard")
	}

	// Deliver the timer command deterministically without waiting on Win32.
	timer.Stop()
	w.focus.blurGuardUntil = time.Time{}
	w.checkGuardedBlur(2, external)
	if w.focus.blurGuardTimer != timer || !w.focus.active {
		t.Fatal("a previous show consumed the current check")
	}
	w.checkGuardedBlur(3, external)
	w.checkGuardedBlur(3, external)
	if len(events) != 1 || events[0].Epoch != 3 || events[0].Active || w.focus.restorePreviousOnHide || w.focus.blurGuardTimer != nil {
		t.Fatalf("expected one ordinary blur after the guard, got %+v, focus %+v", events, w.focus)
	}
}

// A queued check must respect focus and window state at delivery time.
func TestWindowsGuardedBlurRejectsTransientLoss(t *testing.T) {
	const self, external = win.HWND(0x1001), win.HWND(0x2001)
	for _, tc := range []struct {
		name       string
		foreground win.HWND
		setup      func(*platformWindow)
	}{
		{"focus returned", self, nil},
		{"no foreground", 0, nil},
		{"dialog", external, func(w *platformWindow) { w.nativeDialogActive = true }},
		{"file drag", external, func(w *platformWindow) { w.fileDragActive = true }},
		{"hidden", external, func(w *platformWindow) { w.focus.visible = false }},
		{"cancelled", external, func(w *platformWindow) { w.stopBlurChecks() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &platformWindow{
				hwnd: self,
				focus: focusRuntime{
					epoch: 3, visible: true, active: true, activationConfirmed: true,
					blurGuardUntil: time.Now().Add(time.Minute),
				},
			}
			t.Cleanup(w.stopBlurChecks)
			w.handleBlur(0)
			if w.focus.blurGuardTimer == nil {
				t.Fatal("missing guard check")
			}
			w.focus.blurGuardTimer.Stop()
			w.focus.blurGuardUntil = time.Time{}
			if tc.setup != nil {
				tc.setup(w)
			}
			w.checkGuardedBlur(3, tc.foreground)
			if !w.focus.active || w.focus.blurGuardTimer != nil {
				t.Fatalf("unexpected focus state after transient blur: %+v", w.focus)
			}
		})
	}
}

func TestWindowsTopmostShowFlagsKeepNonactivatingTooltipsPassive(t *testing.T) {
	activating := windowsTopmostShowFlags(false)
	if activating&win.SWP_NOMOVE == 0 || activating&win.SWP_NOSIZE == 0 {
		t.Fatalf("activating topmost flags = %#x, want SWP_NOMOVE|SWP_NOSIZE", activating)
	}
	if activating&win.SWP_NOACTIVATE != 0 {
		t.Fatalf("activating topmost flags = %#x, must still allow focus for preview overlays", activating)
	}

	nonactivating := windowsTopmostShowFlags(true)
	if nonactivating&win.SWP_NOACTIVATE == 0 {
		t.Fatalf("nonactivating topmost flags = %#x, want SWP_NOACTIVATE so tooltips cannot steal launcher focus", nonactivating)
	}
}

func TestIsNonactivatingNativeWindowIgnoresOwnedTooltips(t *testing.T) {
	if isNonactivatingNativeWindow(0) {
		t.Fatal("a missing HWND is not a Wox tooltip")
	}

	tooltip := win.HWND(0x1001)
	nativeWindows.Store(uintptr(tooltip), &platformWindow{options: WindowOptions{Nonactivating: true}})
	t.Cleanup(func() { nativeWindows.Delete(uintptr(tooltip)) })
	if !isNonactivatingNativeWindow(tooltip) {
		t.Fatal("tooltip overlays must stay inside the hide-on-blur ignore set")
	}

	preview := win.HWND(0x1002)
	nativeWindows.Store(uintptr(preview), &platformWindow{options: WindowOptions{}})
	t.Cleanup(func() { nativeWindows.Delete(uintptr(preview)) })
	if isNonactivatingNativeWindow(preview) {
		t.Fatal("focus-taking overlays must still count as a real focus loss")
	}

	if isNonactivatingNativeWindow(win.HWND(0x1003)) {
		t.Fatal("foreign windows must still count as a real focus loss")
	}
}

func TestHandleBlurIgnoresOwnedNativeFileDialog(t *testing.T) {
	hidden := false
	window := &platformWindow{
		options: WindowOptions{
			HideOnBlur: true,
			OnFocus: func(event FocusEvent) {
				if !event.Active {
					hidden = true
				}
			},
		},
		nativeDialogActive: true,
		focus: focusRuntime{
			visible:             true,
			activationConfirmed: true,
			active:              true,
		},
	}

	window.handleBlur(win.HWND(0x2001))
	if hidden {
		t.Fatal("Wox-owned file pickers must not count as hide-on-blur focus loss")
	}
	if !window.focus.visible || !window.focus.active {
		t.Fatal("launcher must stay visible while a Wox-owned file picker is open")
	}
}

func TestHandleBlurIgnoresResultFileDrag(t *testing.T) {
	hidden := false
	window := &platformWindow{
		options: WindowOptions{
			HideOnBlur: true,
			OnFocus: func(event FocusEvent) {
				if !event.Active {
					hidden = true
				}
			},
		},
		fileDragActive: true,
		focus: focusRuntime{
			visible:             true,
			activationConfirmed: true,
			active:              true,
		},
	}

	window.handleBlur(win.HWND(0x2001))
	if hidden {
		t.Fatal("result file drag must not count as hide-on-blur focus loss")
	}
	if !window.focus.visible || !window.focus.active {
		t.Fatal("launcher must stay visible while a result file drag is active")
	}
}

func TestWindowsRestoreFromMinimizeReclaimsKeyboardFocus(t *testing.T) {
	err := Run(func() error {
		var committed string
		window, err := Open(WindowOptions{
			Title:     "Wox minimize restore focus test",
			Size:      Size{Width: 320, Height: 240},
			Role:      WindowRoleApplication,
			Resizable: true,
			OnTextInput: func(event TextInputEvent) {
				if event.Kind == TextInputCommit {
					committed += event.Text
				}
			},
		})
		if err != nil {
			return err
		}
		defer window.Close()
		if err := window.SetTextInputState(TextInputState{
			Enabled:    true,
			CursorRect: Rect{X: 20, Y: 20, Width: 2, Height: 18},
		}); err != nil {
			return err
		}
		if _, err := window.Show(); err != nil {
			return err
		}
		if err := window.Minimize(); err != nil {
			return err
		}
		if !win.IsIconic(window.native.hwnd) {
			t.Fatal("window was not minimized")
		}

		// Taskbar restore dispatches WM_SYSCOMMAND SC_RESTORE without a client click.
		win.SendMessage(window.native.hwnd, win.WM_SYSCOMMAND, 0xF120, 0)
		if win.IsIconic(window.native.hwnd) {
			t.Fatal("window stayed minimized after SC_RESTORE")
		}
		if got := win.GetFocus(); got != window.native.hwnd {
			t.Fatalf("GetFocus() = %#x after restore, want %#x", got, window.native.hwnd)
		}
		win.SendMessage(window.native.hwnd, win.WM_CHAR, 'a', 0)
		if committed != "a" {
			t.Fatalf("committed text = %q after restore, want %q", committed, "a")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWindowsMinimizeSkipsIconicFramePaint(t *testing.T) {
	err := Run(func() error {
		var iconicFrameHeight float32
		window, err := Open(WindowOptions{
			Title:     "Wox minimize iconic paint test",
			Size:      Size{Width: 320, Height: 240},
			Role:      WindowRoleApplication,
			Resizable: true,
			OnFrame: func(_ *DisplayList, frame FrameInfo) {
				if frame.Size.Height < 100 {
					iconicFrameHeight = frame.Size.Height
				}
			},
		})
		if err != nil {
			return err
		}
		defer window.Close()
		if _, err := window.Show(); err != nil {
			return err
		}
		if err := window.Minimize(); err != nil {
			return err
		}
		win.RedrawWindow(window.native.hwnd, nil, 0, win.RDW_INVALIDATE|win.RDW_UPDATENOW)
		if iconicFrameHeight != 0 {
			t.Fatalf("minimized window rendered frame with iconic height %.1f", iconicFrameHeight)
		}
		win.SendMessage(window.native.hwnd, win.WM_SYSCOMMAND, 0xF120, 0)
		if win.IsIconic(window.native.hwnd) {
			t.Fatal("window stayed minimized after SC_RESTORE")
		}
		if iconicFrameHeight != 0 {
			t.Fatalf("restore triggered iconic frame height %.1f", iconicFrameHeight)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWindowsActivateWhileMinimizedDoesNotTakeFocus(t *testing.T) {
	err := Run(func() error {
		window, err := Open(WindowOptions{
			Title:     "Wox minimized activate test",
			Size:      Size{Width: 320, Height: 240},
			Role:      WindowRoleApplication,
			Resizable: true,
		})
		if err != nil {
			return err
		}
		defer window.Close()
		if _, err := window.Show(); err != nil {
			return err
		}
		if err := window.Minimize(); err != nil {
			return err
		}
		if !win.IsIconic(window.native.hwnd) {
			t.Fatal("window was not minimized")
		}
		if window.native.focus.active {
			t.Fatal("window stayed active after minimizing")
		}

		// HIWORD(wParam) != 0 indicates activation while minimized.
		win.SendMessage(window.native.hwnd, win.WM_ACTIVATE, uintptr(win.WA_ACTIVE)|(1<<16), 0)
		if got := win.GetFocus(); got == window.native.hwnd {
			t.Fatalf("minimized window unexpectedly claimed GetFocus() = %#x", got)
		}
		if window.native.focus.active {
			t.Fatal("minimized window must not mark itself active")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
