//go:build darwin

package window

/*
#include "native_darwin.h"
*/
import "C"

import (
	"fmt"
	"runtime"
	"unsafe"
)

func testDarwinLayerPoses() int32 {
	return int32(C.wox_layers_test_poses())
}

func testDarwinLayerSurface(surface unsafe.Pointer) int32 {
	return int32(C.wox_layers_test_surface(surface))
}

func testDarwinLayerDisplayScale() int32 {
	return int32(C.wox_layers_test_display_scale())
}

func testDarwinLayerCadence() int32 {
	return int32(C.wox_layers_test_cadence())
}

func testDarwinLayerAtlas() int32 {
	return int32(C.wox_layers_test_atlas())
}

func testDarwinStationarySprites() int32 {
	return int32(C.wox_darwin_test_stationary_sprites())
}

func testDarwinRepaintHighlights() int32 {
	return int32(C.wox_darwin_test_repaint_highlights())
}

type darwinOffscreenTarget struct {
	native        *C.WoxDarwinWindow
	width, height int
}

// newDarwinOffscreenTarget creates a retained physical bitmap without starting AppKit or showing a window.
func newDarwinOffscreenTarget(width, height int) (*darwinOffscreenTarget, error) {
	var native *C.WoxDarwinWindow
	if C.wox_darwin_test_create_target(C.int32_t(width), C.int32_t(height), &native) != 0 {
		return nil, fmt.Errorf("create macOS offscreen target")
	}
	return &darwinOffscreenTarget{native: native, width: width, height: height}, nil
}

func (r *darwinOffscreenTarget) destroy() {
	C.wox_darwin_test_destroy_target(r.native)
	r.native = nil
}

func (r *darwinOffscreenTarget) clearImageCache() {
	C.wox_darwin_window_clear_cached_images(r.native)
}

func (r *darwinOffscreenTarget) resourceStats() FrameRendererResourceMetrics {
	var stats C.WoxRendererResourceStats
	C.wox_darwin_window_take_frame_resource_stats(r.native, &stats)
	return rendererResourcesFromNative(stats)
}

// render shares the production command encoder and restores the target even when command encoding fails.
func (r *darwinOffscreenTarget) render(d *DisplayList, scale float32) ([]byte, error) {
	return r.renderDamage(d, scale, nil, nil)
}

// renderDamage can replay the same submission against a lagging surface.
func (r *darwinOffscreenTarget) renderDamage(d *DisplayList, scale float32, regions, missed *C.WoxDarwinRegions) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := C.wox_darwin_autorelease_pool_push()
	defer C.wox_darwin_autorelease_pool_pop(pool)
	damage := d.NativeDamage()
	clear, backgroundCleared := frameClear(d, Size{Width: float32(r.width) / scale, Height: float32(r.height) / scale}, scale)
	if result := C.wox_darwin_test_begin_frame(r.native, C.float(scale), C.float(damage.X), C.float(damage.Y), C.float(damage.Width), C.float(damage.Height), C.uint8_t(clear.R), C.uint8_t(clear.G), C.uint8_t(clear.B), C.uint8_t(clear.A), regions, missed); result != 0 {
		return nil, fmt.Errorf("begin macOS offscreen frame: %d", result)
	}
	encoded := encodeDarwinCommands(r.native, d, backgroundCleared, nil, nil, regions, 0)
	pixels := make([]byte, r.width*r.height*4)
	result := C.wox_darwin_test_end_frame(r.native, (*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.size_t(len(pixels)))
	if encoded.failed {
		return nil, fmt.Errorf("encode macOS command %d: %d", encoded.commandIndex, encoded.result)
	}
	if result != 0 {
		return nil, fmt.Errorf("finish macOS offscreen frame: %d", result)
	}
	return pixels, nil
}

// Use the same encoder and font metrics for bitmap and window content.
func renderBitmap(width, height int, scale float32, list *DisplayList, layout bitmapLayout) ([]byte, error) {
	pool := C.wox_darwin_autorelease_pool_push()
	defer C.wox_darwin_autorelease_pool_pop(pool)
	target, err := newDarwinOffscreenTarget(width, height)
	if err != nil {
		return nil, err
	}
	defer target.destroy()
	layout((&platformWindow{native: target.native}).measureText)
	return target.render(list, scale)
}
