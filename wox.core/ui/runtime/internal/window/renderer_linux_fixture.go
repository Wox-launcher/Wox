//go:build linux

package window

/*
#include <stdlib.h>
#include "native_linux.h"
*/
import "C"

import (
	"fmt"
	"runtime"
	"time"
	"unsafe"
)

// linuxOffscreenTarget retains a framebuffer and releases the current GL context between calls.
type linuxOffscreenTarget struct {
	native        *C.WoxLinuxWindow
	width, height int
}

// newLinuxOffscreenTarget reports a missing display separately from rendering failures.
func newLinuxOffscreenTarget(width, height int) (*linuxOffscreenTarget, bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var native *C.WoxLinuxWindow
	result := C.wox_linux_test_create_target(C.int32_t(width), C.int32_t(height), &native)
	if result == 1 {
		return nil, true, nil
	}
	if result != 0 {
		return nil, false, fmt.Errorf("create Linux offscreen target: %d", result)
	}
	return &linuxOffscreenTarget{native: native, width: width, height: height}, false, nil
}

func (r *linuxOffscreenTarget) destroy() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	C.wox_linux_test_destroy_target(r.native)
	r.native = nil
}

func (r *linuxOffscreenTarget) trimStorage(hide bool) {
	C.wox_linux_test_trim_target(r.native, C.int32_t(boolByte(hide)))
}

func (r *linuxOffscreenTarget) storageBytes() (cache, frame int64) {
	var stats C.WoxRendererResourceStats
	C.wox_linux_window_take_frame_resource_stats(r.native, &stats)
	return int64(stats.resident_bytes), int64(C.wox_linux_test_frame_bytes(r.native))
}

// Stage fresh samples once, then read multiple independent compositor frames.
func (r *linuxOffscreenTarget) sampleSprites(d *DisplayList, elapsed time.Duration) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if d != nil {
		for index, group := range []*movingSprites{d.backSprites, d.frontSprites} {
			segment, pixels, items := nativeSpriteBatch(group)
			if C.wox_linux_window_move_sprites(r.native, C.int32_t(index), segment, pixels, items) != 0 {
				return nil, fmt.Errorf("upload plane %d", index)
			}
		}
	}
	pixels := make([]byte, r.width*r.height*4)
	if C.wox_linux_test_composite_sprites(r.native, C.int64_t(elapsed.Microseconds()), (*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.size_t(len(pixels))) != 0 {
		return nil, fmt.Errorf("sample sprite scene")
	}
	return pixels, nil
}

// render reuses the production frame setup and encoder, including failure cleanup.
func (r *linuxOffscreenTarget) render(d *DisplayList, scale float32) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	damage := d.NativeDamage()
	clear, folded := frameClear(d, Size{Width: float32(r.width) / scale, Height: float32(r.height) / scale}, scale)
	if result := C.wox_linux_test_begin_frame(r.native, C.float(scale), C.float(damage.X), C.float(damage.Y), C.float(damage.Width), C.float(damage.Height), C.uint8_t(clear.R), C.uint8_t(clear.G), C.uint8_t(clear.B), C.uint8_t(clear.A)); result != 0 {
		return nil, fmt.Errorf("begin Linux offscreen frame: %d", result)
	}
	family, monospace := C.CString("sans"), C.CString("monospace")
	defer C.free(unsafe.Pointer(family))
	defer C.free(unsafe.Pointer(monospace))
	encoded := encodeLinuxCommands(r.native, d, folded, family, monospace)
	pixels := make([]byte, r.width*r.height*4)
	result := C.wox_linux_test_end_frame(r.native, (*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.size_t(len(pixels)))
	if encoded != 0 {
		return nil, fmt.Errorf("encode Linux offscreen frame: %d", encoded)
	}
	if result != 0 {
		return nil, fmt.Errorf("finish Linux offscreen frame: %d", result)
	}
	return pixels, nil
}

// Use the same encoder and font metrics for bitmap and window content.
func renderBitmap(width, height int, scale float32, list *DisplayList, layout bitmapLayout) ([]byte, error) {
	var pixels []byte
	var renderErr error
	err := Call(func() { pixels, renderErr = renderGTKBitmap(width, height, scale, list, layout) })
	if err != nil {
		return nil, err
	}
	return pixels, renderErr
}

// GTK owns creation and teardown, even when the target is never shown.
func renderGTKBitmap(width, height int, scale float32, list *DisplayList, layout bitmapLayout) ([]byte, error) {
	target, missing, err := newLinuxOffscreenTarget(width, height)
	if missing {
		return nil, fmt.Errorf("offscreen rendering requires a display")
	}
	if err != nil {
		return nil, err
	}
	defer target.destroy()
	layout((&platformWindow{native: target.native, fontFamily: "sans"}).measureText)
	return target.render(list, scale)
}
