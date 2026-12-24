//go:build windows

package window

import (
	"wox/util"
	woxsvg "wox/util/svg"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

type windowsCursorKey struct {
	kind PointerCursor
	size int
}

var windowsCustomCursors = util.NewHashMap[windowsCursorKey, win.HCURSOR]()
var destroyWindowsCursor = windows.NewLazySystemDLL("user32.dll").NewProc("DestroyCursor")

// Windows has no stock grab or zoom cursor. Share rasters across windows at the same DPI.
func windowsCustomCursor(hwnd win.HWND, kind PointerCursor) win.HCURSOR {
	dpi := int(win.GetDpiForWindow(hwnd))
	if dpi <= 0 {
		dpi = 96
	}
	size := min(256, max(16, (20*dpi+48)/96))
	key := windowsCursorKey{kind: kind, size: size}
	if cursor, ok := windowsCustomCursors.Load(key); ok {
		return cursor
	}
	const hand = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><path fill="#ffffff" stroke="#000000" stroke-width="1.6" stroke-linejoin="round" d="M10 15V6a2 2 0 0 1 4 0v6-9a2 2 0 0 1 4 0v9-7a2 2 0 0 1 4 0v9-5a2 2 0 0 1 4 0v10c0 4-2 6-4 8v2H12v-2l-5-6-3-5a2 2 0 0 1 3-2z"/></svg>`
	// Center the lens on the same (1/2, 1/3) hotspot as the hand.
	const zoomIn = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 30 30"><path stroke="#000000" stroke-width="6" stroke-linecap="round" d="M20 17l7 9"/><path stroke="#ffffff" stroke-width="3" stroke-linecap="round" d="M20 17l7 9"/><circle cx="15" cy="10" r="9" stroke="#000000" stroke-width="2" fill="#ffffff"/><path d="M10 10h10M15 5v10" stroke="#000000" stroke-width="2"/></svg>`
	source := hand
	if kind == PointerCursorZoomIn {
		source = zoomIn
	}
	raster, err := woxsvg.Render(source, size, size)
	if err == nil {
		var image *Image
		image, err = NewImage(raster)
		if err == nil {
			var handle win.HICON
			handle, err = windowsIconOrCursorFromImage(image, size, false)
			if err == nil {
				cursor := win.HCURSOR(handle)
				actual, loaded := windowsCustomCursors.LoadOrStore(key, cursor)
				if loaded {
					destroyWindowsCursor.Call(uintptr(cursor))
				}
				return actual
			}
		}
	}
	return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_HAND))
}
