//go:build windows

package window

/*
#cgo CXXFLAGS: -std=c++17 -DUNICODE -D_UNICODE
#cgo LDFLAGS: -ldwmapi -lshlwapi -lole32 -luuid -lstdc++
#include <stdint.h>
#include <stdlib.h>
#include "native_windows.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

type windowsFilePreview struct {
	handle *C.WoxWindowsFilePreview
	path   string
}

func (w *platformWindow) setNativeFilePreviewOcclusion(bounds Rect) error {
	return w.call(windowCommand{kind: windowCommandSetNativeFilePreviewOcclusion, nativeFileBounds: bounds}).err
}

// filePreviewOcclusionPixels rounds outward so fractional DPI cannot expose a strip over the overlay.
func filePreviewOcclusionPixels(bounds Rect, scale float32) (left, top, right, bottom int32) {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	if scale <= 0 {
		scale = 1
	}
	return int32(math.Floor(float64(bounds.X * scale))), int32(math.Floor(float64(bounds.Y * scale))),
		int32(math.Ceil(float64((bounds.X + bounds.Width) * scale))), int32(math.Ceil(float64((bounds.Y + bounds.Height) * scale)))
}

// setClip combines rounded corners and overlay exclusion in one native painting and hit-test region.
func (p *windowsFilePreview) setClip(bounds Rect, cornerRadius, scale float32) error {
	if scale <= 0 {
		scale = 1
	}
	left, top, right, bottom := filePreviewOcclusionPixels(bounds, scale)
	diameter := int32(math.Round(float64(max(float32(0), cornerRadius) * scale * 2)))
	result := C.wox_windows_file_preview_set_clip(p.handle, C.int32_t(left), C.int32_t(top), C.int32_t(right), C.int32_t(bottom), C.int32_t(diameter))
	if result < 0 {
		return filePreviewHRESULT("clip native file preview", result)
	}
	return nil
}

// NativeFilePreviewHandler uses the same Shell association as the preview host.
func NativeFilePreviewHandler(path string) string {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	var id [39]uint16
	if C.wox_windows_file_preview_handler(name, (*C.uint16_t)(unsafe.Pointer(&id[0])), C.int32_t(len(id))) == 0 {
		return ""
	}
	return syscall.UTF16ToString(id[:])
}

// newWindowsFilePreview creates the shell preview handler on the window UI thread.
func newWindowsFilePreview(owner uintptr, path string, options NativeFilePreviewOptions, bounds Rect, scale float32) (*windowsFilePreview, error) {
	if scale <= 0 {
		scale = 1
	}
	var interactive C.int32_t
	if options.Interactive {
		interactive = 1
	}
	expected := C.CString(options.Handler)
	defer C.free(unsafe.Pointer(expected))
	filePath := C.CString(path)
	defer C.free(unsafe.Pointer(filePath))
	var handle *C.WoxWindowsFilePreview
	result := C.wox_windows_file_preview_create(
		C.uintptr_t(owner), filePath, expected, interactive,
		C.int32_t(bounds.X*scale+0.5), C.int32_t(bounds.Y*scale+0.5),
		C.int32_t(bounds.Width*scale+0.5), C.int32_t(bounds.Height*scale+0.5), &handle,
	)
	if result < 0 {
		return nil, filePreviewHRESULT("create native file preview", result)
	}
	return &windowsFilePreview{handle: handle, path: path}, nil
}

func (p *windowsFilePreview) show(bounds Rect, scale float32) error {
	if p == nil || p.handle == nil {
		return errors.New("native file preview is unavailable")
	}
	if scale <= 0 {
		scale = 1
	}
	result := C.wox_windows_file_preview_show(
		p.handle,
		C.int32_t(bounds.X*scale+0.5), C.int32_t(bounds.Y*scale+0.5),
		C.int32_t(bounds.Width*scale+0.5), C.int32_t(bounds.Height*scale+0.5),
	)
	if result < 0 {
		return filePreviewHRESULT("show native file preview", result)
	}
	return nil
}

func (p *windowsFilePreview) hide() error {
	if p == nil || p.handle == nil {
		return nil
	}
	result := C.wox_windows_file_preview_hide(p.handle)
	if result < 0 {
		return filePreviewHRESULT("hide native file preview", result)
	}
	return nil
}

func (p *windowsFilePreview) syncPosition() error {
	if p == nil || p.handle == nil {
		return nil
	}
	result := C.wox_windows_file_preview_sync_position(p.handle)
	if result < 0 {
		return filePreviewHRESULT("sync native file preview position", result)
	}
	return nil
}

func (p *windowsFilePreview) setTopmost(enabled bool) error {
	if p == nil || p.handle == nil {
		return nil
	}
	var topmost C.int32_t
	if enabled {
		topmost = 1
	}
	result := C.wox_windows_file_preview_set_topmost(p.handle, topmost)
	if result < 0 {
		return filePreviewHRESULT("set native file preview topmost", result)
	}
	return nil
}

func (p *windowsFilePreview) hostHWND() uintptr {
	if p == nil || p.handle == nil {
		return 0
	}
	return uintptr(C.wox_windows_file_preview_host_hwnd(p.handle))
}

func (p *windowsFilePreview) destroy() {
	if p != nil && p.handle != nil {
		C.wox_windows_file_preview_destroy(p.handle)
		p.handle = nil
	}
}

func filePreviewHRESULT(operation string, result C.int32_t) error {
	return fmt.Errorf("woxui: %s failed with HRESULT 0x%08X", operation, uint32(result))
}
