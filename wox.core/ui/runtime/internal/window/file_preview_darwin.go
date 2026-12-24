//go:build darwin

package window

/*
#cgo LDFLAGS: -framework Quartz
#include <stdlib.h>
#include "file_preview_darwin.h"
*/
import "C"

import (
	"errors"
	"path/filepath"
	"unsafe"
)

// AppKit consumes logical client points, including on Retina displays.
func applyFilePreviewOcclusion(native *C.WoxDarwinWindow, bounds Rect) {
	C.wox_file_preview_occlude(native, C.float(bounds.X), C.float(bounds.Y), C.float(bounds.Width), C.float(bounds.Height))
}

// An overlay may open before the delayed Quick Look surface is attached.
func (w *platformWindow) setNativeFilePreviewOcclusion(bounds Rect) error {
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil {
			return err
		}
		w.nativeFilePreviewOcclusion = bounds
		applyFilePreviewOcclusion(native, bounds)
		return nil
	})
}

// Show and hide are ordered by selection generation, independently of deferred layout updates.
func (w *platformWindow) showNativeFilePreview(path string, bounds Rect, cornerRadius float32, generation uint64) error {
	if !filepath.IsAbs(path) {
		return errors.New("Quick Look requires a local file path")
	}
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil || generation < w.nativeFilePreviewGeneration {
			return err
		}
		w.nativeFilePreviewGeneration = generation
		name := C.CString(path)
		defer C.free(unsafe.Pointer(name))
		if C.wox_file_preview_show(native, name, C.float(bounds.X), C.float(bounds.Y), C.float(bounds.Width), C.float(bounds.Height), C.float(cornerRadius)) == 0 {
			return errors.New("unable to create Quick Look preview")
		}
		applyFilePreviewOcclusion(native, w.nativeFilePreviewOcclusion)
		return nil
	})
}

// Closing the view releases the previous document even if the launcher stays open.
func (w *platformWindow) hideNativeFilePreview(generation uint64) error {
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil || generation < w.nativeFilePreviewGeneration {
			return err
		}
		w.nativeFilePreviewGeneration = generation
		C.wox_file_preview_hide(native)
		return nil
	})
}

// ScrollNativeFilePreview moves the active document one viewport without changing keyboard focus.
func (w *Window) ScrollNativeFilePreview(generation uint64, forward bool) bool {
	if w == nil || w.native == nil {
		return false
	}
	var handled bool
	err := w.native.runLockedOnMain(func() error {
		native, err := w.native.openNative()
		if err != nil || generation != w.native.nativeFilePreviewGeneration {
			return err
		}
		handled = C.wox_file_preview_scroll_page(native, C.int32_t(boolByte(forward))) != 0
		return nil
	})
	return err == nil && handled
}
