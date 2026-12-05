//go:build windows

package window

import (
	"fmt"
	"testing"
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
			if !win.GetWindowRect(owner.native.hwnd, &body) || !win.GetWindowRect(child.native.hwnd, &strip) ||
				body.Left != x || body.Top != y || body.Right-body.Left != width ||
				strip.Left != body.Left || strip.Right != body.Right || strip.Bottom != body.Top ||
				strip.Top < info.RcWork.Top || strip.Top >= strip.Bottom {
				return fmt.Errorf("move %d: owner %+v strip %+v", i, body, strip)
			}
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
