//go:build windows

package window

import (
	"errors"
	"unsafe"

	"wox/util/osvariant"

	"github.com/lxn/win"
)

// An owned popup has independent screen coordinates on Windows. Keep both
// HWNDs in one USER32 positioning batch while the native move loop is active.
func (w *platformWindow) setTopAccessory(parent *platformWindow, height float32) error {
	var err error
	if callErr := platformCall(func() {
		if parent == nil {
			if w.accessoryParent != nil {
				w.accessoryParent.releaseTopAccessory()
			}
			return
		}
		if !w.options.Nonactivating || w.hwnd == 0 || parent.hwnd == 0 ||
			w.topAccessory != nil || parent.accessoryParent != nil ||
			(parent.topAccessory != nil && parent.topAccessory != w) || (w.accessoryParent != nil && w.accessoryParent != parent) {
			err = errors.New("invalid Windows top accessory")
			return
		}
		parent.topAccessory, w.accessoryParent, w.accessoryHeight = w, parent, height
		// Own the accessory HWND so USER32 always keeps it above the launcher when
		// the launcher is activated or restacked.
		win.SetWindowLongPtr(w.hwnd, win.GWLP_HWNDPARENT, uintptr(parent.hwnd))
		if !parent.positionTopAccessory() {
			parent.releaseTopAccessory()
			err = errors.New("failed to position Windows top accessory")
			return
		}
		if win.IsWindowVisible(w.hwnd) {
			insertAfter := win.GetWindow(parent.hwnd, win.GW_HWNDPREV)
			if insertAfter == 0 {
				if w.options.Topmost {
					insertAfter = windowsHWNDTopmost
				}
			}
			win.SetWindowPos(w.hwnd, insertAfter, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE)
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

func (w *platformWindow) releaseTopAccessory() {
	if w.topAccessory != nil {
		if w.topAccessory.hwnd != 0 {
			win.SetWindowLongPtr(w.topAccessory.hwnd, win.GWLP_HWNDPARENT, 0)
		}
		w.topAccessory.accessoryParent = nil
		w.topAccessory = nil
	}
}

// Windows 11 DWM draws a visible top border inside the system-backdrop window, so extending
// the transparent snow accessory down by that border thickness lets the snow bank cover the
// dark top seam while leaving the transparent rounded corners intact.
func (w *platformWindow) topAccessoryBorderOverlap(owner win.RECT, scale float32) int32 {
	if osvariant.GetCurrentPlatformVariant() != "win11" || !w.usesSystemBackdrop() {
		return 0
	}
	var border uint32
	var hr uintptr
	if dwmGetWindowAttribute.Find() == nil {
		hr, _, _ = dwmGetWindowAttribute.Call(uintptr(w.hwnd), dwmwaVisibleFrameBorderThickness, uintptr(unsafe.Pointer(&border)), unsafe.Sizeof(border))
	}
	var overlap int32
	if dwmGetWindowAttribute.Find() != nil || int32(hr) < 0 || border == 0 {
		overlap = int32(logicalToPhysical(1, scale))
	} else {
		overlap = int32(border)
	}
	return min(overlap, max(0, owner.Bottom-owner.Top))
}

// Work-area clipping and rounding happen in the same physical coordinate space
// as WINDOWPOS, including monitors to the left of or above the primary display.
func (w *platformWindow) topAccessoryRect(owner win.RECT) win.RECT {
	handle, _, _ := monitorFromRect.Call(uintptr(unsafe.Pointer(&owner)), win.MONITOR_DEFAULTTONEAREST)
	monitor := win.HMONITOR(handle)
	scale := monitorScale(monitor)
	height := int32(logicalToPhysical(w.topAccessory.accessoryHeight, scale))
	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if win.GetMonitorInfo(monitor, &info) {
		height = min(height, max(0, owner.Top-info.RcWork.Top))
	}
	if height <= 0 {
		return win.RECT{Left: owner.Left, Right: owner.Right, Top: owner.Top, Bottom: owner.Top}
	}
	overlap := w.topAccessoryBorderOverlap(owner, scale)
	return win.RECT{Left: owner.Left, Right: owner.Right, Top: owner.Top - height, Bottom: owner.Top + overlap}
}

// Reconcile explicit resizes and native moves that bypass WM_WINDOWPOSCHANGING.
func (w *platformWindow) positionTopAccessory() bool {
	var owner, current win.RECT
	if !win.GetWindowRect(w.hwnd, &owner) || !win.GetWindowRect(w.topAccessory.hwnd, &current) {
		return false
	}
	rect := w.topAccessoryRect(owner)
	return current == rect || win.SetWindowPos(w.topAccessory.hwnd, 0, rect.Left, rect.Top, rect.Right-rect.Left, rect.Bottom-rect.Top, win.SWP_NOACTIVATE|win.SWP_NOZORDER)
}

// Consume only the geometry from the outer request. Activation, visibility
// and stacking flags still go through the original window procedure.
func (w *platformWindow) moveWithTopAccessory(pos *win.WINDOWPOS) {
	var current win.RECT
	if pos.Flags&(win.SWP_NOMOVE|win.SWP_NOSIZE) == win.SWP_NOMOVE|win.SWP_NOSIZE || !win.GetWindowRect(w.hwnd, &current) {
		return
	}
	x, y := current.Left, current.Top
	width, height := current.Right-x, current.Bottom-y
	if pos.Flags&win.SWP_NOMOVE == 0 {
		x, y = pos.X, pos.Y
	}
	if pos.Flags&win.SWP_NOSIZE == 0 {
		width, height = pos.Cx, pos.Cy
	}
	target := win.RECT{Left: x, Top: y, Right: x + width, Bottom: y + height}
	if target == current {
		return
	}
	child := w.topAccessoryRect(target)
	const flags = win.SWP_NOACTIVATE | win.SWP_NOZORDER | win.SWP_NOSENDCHANGING
	batch := win.BeginDeferWindowPos(2)
	if batch != 0 {
		batch = win.DeferWindowPos(batch, w.hwnd, 0, x, y, width, height, flags)
	}
	if batch != 0 {
		batch = win.DeferWindowPos(batch, w.topAccessory.hwnd, 0, child.Left, child.Top, child.Right-child.Left, child.Bottom-child.Top, flags)
	}
	if batch != 0 {
		w.movingWithAccessory = true
		applied := win.EndDeferWindowPos(batch)
		w.movingWithAccessory = false
		if applied {
			pos.Flags |= win.SWP_NOMOVE | win.SWP_NOSIZE
		}
	}
}
