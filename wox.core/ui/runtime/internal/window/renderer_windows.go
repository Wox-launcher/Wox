//go:build windows

package window

/*
#cgo CXXFLAGS: -std=c++17 -DUNICODE -D_UNICODE
#cgo LDFLAGS: -static -static-libgcc -static-libstdc++ -ld3d11 -ldxgi -ldcomp -ld2d1 -ldwrite -lole32 -luuid -lstdc++
#include <stdlib.h>
#include "renderer_windows.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"wox/util"
	"wox/util/diagnostic"
)

type nativeRenderer struct {
	cornerRadius   *float32
	cornerClipSize [2]int

	handle                       *C.WoxRenderer
	windowHandle                 uintptr
	width                        int
	height                       int
	enableEmbeddedSurfaceOverlay bool
	asyncHeightExpansion         bool
	frameQueue                   *windowsFrameQueue
	fontFamily                   string
	traceFrameCount              uint64
	lastPresentCost              time.Duration
	spritePlanes                 SpritePlane
	spritesDisabled              bool
	layers                       []layerPresentation
	layerScale                   float32
}

const (
	windowsRenderTraceEnvironment = "WOX_WINDOWS_RENDER_TRACE"
	windowsRenderTraceFrameLimit  = 5
	d2dErrRecreateTarget          = uint32(0x8899000C)
	dxgiErrDeviceRemoved          = uint32(0x887A0005)
	dxgiErrDeviceHung             = uint32(0x887A0006)
	dxgiErrDeviceReset            = uint32(0x887A0007)
	dxgiErrDriverInternalError    = uint32(0x887A0020)
)

type windowsRendererError struct {
	operation string
	code      uint32
}

func (e *windowsRendererError) Error() string {
	return fmt.Sprintf("%s failed with HRESULT 0x%08X", e.operation, e.code)
}

func traceNativeCall(format string, args ...any) {
	if util.IsDev() && windowsRenderTraceEnabled() {
		util.GetLogger().Debug(context.Background(), fmt.Sprintf("native crash trace: "+format, args...))
	}
}

func windowsRenderTraceEnabled() bool {
	return os.Getenv(windowsRenderTraceEnvironment) == "1"
}

func logWindowsRenderTrace(format string, args ...any) {
	if windowsRenderTraceEnabled() {
		util.GetLogger().Info(context.Background(), fmt.Sprintf("windows render trace: "+format, args...))
	}
}

// newNativeRenderer attaches a DirectComposition swap chain to windowHandle.
func newNativeRenderer(windowHandle uintptr, width, height int, enableEmbeddedSurfaceOverlay, asyncHeightExpansion bool) (*nativeRenderer, error) {
	var handle *C.WoxRenderer
	traceNativeCall("renderer create enter hwnd=%#x size=%dx%d", windowHandle, width, height)
	enableOverlay := C.int32_t(0)
	if enableEmbeddedSurfaceOverlay {
		enableOverlay = 1
	}
	forceWARP := C.int32_t(0)
	if softwareRenderingEnabled.Load() {
		forceWARP = 1
	}
	result := C.wox_renderer_create(C.uintptr_t(windowHandle), C.uint32_t(width), C.uint32_t(height), enableOverlay, forceWARP, C.uint8_t(boolByte(asyncHeightExpansion)), &handle)
	traceNativeCall("renderer create exit hwnd=%#x handle=%p result=%d", windowHandle, handle, result)
	if result < 0 {
		return nil, hresultError("create renderer", result)
	}
	renderer := &nativeRenderer{
		handle:                       handle,
		windowHandle:                 windowHandle,
		width:                        width,
		height:                       height,
		enableEmbeddedSurfaceOverlay: enableEmbeddedSurfaceOverlay,
		asyncHeightExpansion:         asyncHeightExpansion,
	}
	if signal := windows.Handle(C.wox_renderer_frame_latency_handle(handle)); signal != 0 {
		// The initial signal precedes the first Present.
		renderer.frameQueue = &windowsFrameQueue{signal: signal, outstanding: 1}
	}
	util.GetLogger().Info(context.Background(), fmt.Sprintf("windows renderer initialized: forceWARP=%t software=%t", softwareRenderingEnabled.Load(), C.wox_renderer_uses_software_rendering(handle) != 0))
	if diagnostics, err := renderer.diagnostics(); err == nil {
		util.GetLogger().Debug(context.Background(), fmt.Sprintf("windows renderer diagnostics: hwnd=%#x %s", windowHandle, diagnostics))
	} else {
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("windows renderer diagnostics failed: hwnd=%#x err=%s", windowHandle, diagnostic.ErrorKind(err)))
	}
	return renderer, nil
}

// diagnostics reads the native device and presentation state without changing the renderer.
func (r *nativeRenderer) diagnostics() (string, error) {
	buffer := make([]byte, 1024)
	result := C.wox_renderer_get_diagnostics(r.handle, (*C.char)(unsafe.Pointer(&buffer[0])), C.uint32_t(len(buffer)))
	if result < 0 {
		return "", hresultError("get renderer diagnostics", result)
	}
	return C.GoString((*C.char)(unsafe.Pointer(&buffer[0]))), nil
}

// softwareRendering reports WARP even when device creation fell back automatically.
func (w *platformWindow) softwareRendering() bool {
	if w.renderer == nil || w.renderer.handle == nil {
		return SoftwareRenderingEnabled()
	}
	return C.wox_renderer_uses_software_rendering(w.renderer.handle) != 0
}

func (r *nativeRenderer) resize(width, height int) error {
	if width > 0 && height > 0 {
		// Preserve the requested size when ResizeBuffers reports device loss so recreation uses the new bounds.
		r.width = width
		r.height = height
	}
	if r.handle == nil {
		return nil
	}
	traceNativeCall("renderer resize enter handle=%p size=%dx%d", r.handle, width, height)
	result := C.wox_renderer_resize(r.handle, C.uint32_t(width), C.uint32_t(height))
	traceNativeCall("renderer resize exit handle=%p result=%d", r.handle, result)
	if result < 0 {
		return hresultError("resize renderer", result)
	}
	return r.setCornerRadius(r.cornerRadius)
}

func (r *nativeRenderer) setFontFamily(family string) error {
	if r.handle == nil {
		r.fontFamily = family
		return nil
	}
	nativeFamily := C.CString(family)
	defer C.free(unsafe.Pointer(nativeFamily))
	traceNativeCall("renderer font enter handle=%p family=%q", r.handle, family)
	result := C.wox_renderer_set_font_family(r.handle, nativeFamily)
	traceNativeCall("renderer font exit handle=%p result=%d", r.handle, result)
	if result < 0 {
		return hresultError("set font family", result)
	}
	r.fontFamily = family
	return nil
}

// recreate replaces all resources tied to a lost Direct3D device while keeping the Go renderer identity stable.
func (r *nativeRenderer) recreate() error {
	fontFamily := r.fontFamily
	cornerRadius := r.cornerRadius
	r.destroy()
	replacement, err := newNativeRenderer(r.windowHandle, r.width, r.height, r.enableEmbeddedSurfaceOverlay, r.asyncHeightExpansion)
	if err != nil {
		return err
	}
	if fontFamily != "" {
		if err := replacement.setFontFamily(fontFamily); err != nil {
			replacement.destroy()
			return err
		}
	}
	if err := replacement.setCornerRadius(cornerRadius); err != nil {
		replacement.destroy()
		return err
	}
	*r = *replacement
	return nil
}

// trim releases the hidden renderer and its shared Direct3D device reference. When no renderer
// users remain, the native reference count also destroys the shared device. Keeping a device warm
// retained about 55 MiB in hardware measurements; releasing it reduced the hidden process by roughly
// 60 MiB. Recreation adds cold-show latency, so callers delay this until the window
// has remained hidden long enough to favor memory over latency.
func (r *nativeRenderer) trim() error {
	r.destroy()
	return nil
}

// clearImageCache releases transient icon textures and Direct2D's idle resource cache while hidden.
func (r *nativeRenderer) clearImageCache() error {
	traceNativeCall("renderer clear image cache enter handle=%p", r.handle)
	result := C.wox_renderer_clear_image_cache(r.handle)
	traceNativeCall("renderer clear image cache exit handle=%p result=%d", r.handle, result)
	if result < 0 {
		return hresultError("clear renderer image cache", result)
	}
	return nil
}

func (r *nativeRenderer) hasIdleResources() bool {
	return r != nil && r.handle != nil && C.wox_renderer_has_idle_resources(r.handle) != 0
}

// releaseIdleResources runs between frames on the renderer's owning thread.
func (r *nativeRenderer) releaseIdleResources() error {
	if result := C.wox_renderer_release_idle_resources(r.handle); result < 0 {
		return hresultError("release idle renderer resources", result)
	}
	return nil
}

func (r *nativeRenderer) residentBytes() int64 {
	if r == nil || r.handle == nil {
		return 0
	}
	return int64(C.wox_renderer_resident_bytes(r.handle))
}

// measureText uses DirectWrite without opening a draw transaction.
func (r *nativeRenderer) measureText(text string, style TextStyle, carets []float32) (TextMetrics, error) {
	if text == "" {
		return TextMetrics{}, nil
	}
	// The native side takes an explicit length, so the Go string bytes are read in place.
	nativeText := (*C.char)(unsafe.Pointer(unsafe.StringData(text)))
	var width C.float
	var height C.float
	var baseline C.float
	traceNativeCall("renderer measure enter handle=%p textLen=%d size=%.2f weight=%d", r.handle, len(text), style.Size, style.Weight)
	result := C.wox_renderer_measure_text_utf8(r.handle, nativeText, C.int32_t(len(text)), C.float(style.Size), C.uint8_t(style.Weight), C.uint8_t(style.Family), C.uint8_t(boolByte(style.Italic)), &width, &height, &baseline, (*C.float)(unsafe.Pointer(unsafe.SliceData(carets))), C.int32_t(len(carets)))
	traceNativeCall("renderer measure exit handle=%p result=%d", r.handle, result)
	if result < 0 {
		return TextMetrics{}, hresultError("measure text", result)
	}
	return TextMetrics{Size: Size{Width: float32(width), Height: float32(height)}, Baseline: float32(baseline)}, nil
}

// measureDefaultUITextForTest measures one string with the default UI font and YaHei fallback.
func measureDefaultUITextForTest(text string, size float32, weight uint8) (TextMetrics, int32) {
	nativeText := C.CString(text)
	defer C.free(unsafe.Pointer(nativeText))
	var width C.float
	var height C.float
	var baseline C.float
	result := C.wox_renderer_measure_default_text_for_test(nativeText, C.float(size), C.uint8_t(weight), &width, &height, &baseline)
	return TextMetrics{Size: Size{Width: float32(width), Height: float32(height)}, Baseline: float32(baseline)}, int32(result)
}

// render replays one logical display list into the physical DirectComposition surface.
// Commit a new segment even when the only ordinary draw is a caret patch.
func (r *nativeRenderer) render(displayList *DisplayList, scale float32) error {
	return r.renderFrame(displayList, scale, false, Rect{})
}

// Plane updates must commit together with the raster they accompany.
func (r *nativeRenderer) renderFrame(displayList *DisplayList, scale float32, allowDefer bool, second Rect) error {
	active := displayList.spritePlanes()
	if q := r.frameQueue; q != nil {
		q.singlePlane = !q.overlay && !displayList.overlayBegun && active == 0 && r.spritePlanes == 0
		q.overlay = displayList.overlayBegun
	}
	if active == 0 && r.spritePlanes == 0 {
		return r.renderContent(displayList, scale, allowDefer, second)
	}
	if result := r.updateLayers(displayList.layers, scale); result < 0 {
		return r.spriteFailure(result)
	}
	for _, plane := range []SpritePlane{SpriteBehindContent, SpriteAboveContent} {
		if (active|r.spritePlanes)&plane == 0 {
			continue
		}
		group := displayList.backSprites
		if plane == SpriteAboveContent {
			group = displayList.frontSprites
		}
		segment, pixels, items := nativeSpriteBatch(group)
		if result := C.wox_renderer_move_sprites(r.handle, C.int32_t(boolByte(plane == SpriteAboveContent)), C.float(scale), segment, pixels, items); result < 0 {
			return r.spriteFailure(result)
		}
	}
	if err := r.renderContent(displayList, scale, false, Rect{}); err != nil {
		return err
	}
	if result := C.wox_renderer_commit_sprites(r.handle); result < 0 {
		return r.spriteFailure(result)
	}
	r.spritePlanes = active
	return nil
}

var errWindowsSpriteFallback = errors.New("moving sprites unavailable")

// Optional composition failures must not close the launcher. Device loss still
// goes through normal recovery with a fresh DirectComposition device.
func (r *nativeRenderer) spriteFailure(result C.int32_t) error {
	err := hresultError("compose animation layers", result)
	if isRecoverableRendererError(err) {
		return err
	}
	C.wox_renderer_clear_sprites(r.handle)
	r.layers = nil
	r.spritePlanes = 0
	r.spritesDisabled = true
	util.GetLogger().Warn(context.Background(), "falling back to raster animation: "+err.Error())
	return errWindowsSpriteFallback
}

func (r *nativeRenderer) clearSprites() {
	if r != nil && r.handle != nil && r.spritePlanes != 0 {
		C.wox_renderer_clear_sprites(r.handle)
		r.layers = nil
		r.spritePlanes = 0
	}
}

// Encode the retained swap-chain content independently of compositor planes.
func (r *nativeRenderer) renderContent(displayList *DisplayList, scale float32, allowDefer bool, second Rect) error {
	r.traceFrameCount++
	r.lastPresentCost = -1
	damage := displayList.NativeDamage()
	if displayList.caretPatch.Width > 0 && damage.Width > 0 {
		caret := displayList.commands[displayList.caretCapture-1]
		alpha := caret.color.A
		if !caret.caretVisible {
			alpha = 0
		}
		result := C.wox_renderer_repaint_caret(r.handle, C.float(scale), C.float(caret.rect.X), C.float(caret.rect.Y), C.float(caret.rect.Width), C.float(caret.rect.Height), C.uint8_t(caret.color.R), C.uint8_t(caret.color.G), C.uint8_t(caret.color.B), C.uint8_t(alpha))
		if result < 0 {
			return hresultError("repaint caret", result)
		}
		if result == 0 {
			displayList.caretRestored = true
			return r.endFrame(false)
		}
		// Cache loss (resize, hide, device recovery) needs a full background replay.
		damage = Rect{}
		displayList.SetNativeDamage(damage)
	}
	C.wox_renderer_invalidate_caret(r.handle)
	if r.traceFrameCount <= windowsRenderTraceFrameLimit {
		logWindowsRenderTrace("event=frame_begin frame=%d frameId=%d commands=%d scale=%.2f damage=%+v clear=%+v", r.traceFrameCount, displayList.FrameMetricsID(), len(displayList.commands), scale, damage, displayList.clearColor)
	}
	traceNativeCall("renderer frame begin frameId=%d handle=%p commands=%d scale=%.2f damage=%+v", displayList.FrameMetricsID(), r.handle, len(displayList.commands), scale, damage)
	clear, folded := frameClear(displayList, Size{Width: float32(r.width) / scale, Height: float32(r.height) / scale}, scale)
	// Keep the original blend order for partial updates.
	if damage.Width > 0 && damage.Height > 0 {
		clear, folded = displayList.clearColor, false
	}
	result := C.wox_renderer_begin_frame(r.handle, C.float(scale), C.float(damage.X), C.float(damage.Y), C.float(damage.Width), C.float(damage.Height), C.uint8_t(clear.R), C.uint8_t(clear.G), C.uint8_t(clear.B), C.uint8_t(clear.A))
	traceNativeCall("renderer begin_frame exit frameId=%d handle=%p result=%d", displayList.FrameMetricsID(), r.handle, result)
	if result < 0 {
		return hresultError("begin frame", result)
	}

	// Split replays exclude materials, so neither clip needs a backdrop scan.
	var backdropGroups map[int]bool
	if second.Width == 0 {
		backdropGroups = displayBackdropGroups(displayList)
	}
	if err := r.encodeRegion(displayList, scale, damage, folded, backdropGroups); err != nil {
		C.wox_renderer_end_frame(r.handle, 0, 1)
		return err
	}
	if second.Width > 0 {
		result = C.wox_renderer_begin_region(r.handle, C.float(second.X), C.float(second.Y), C.float(second.Width), C.float(second.Height), C.uint8_t(clear.R), C.uint8_t(clear.G), C.uint8_t(clear.B), C.uint8_t(clear.A))
		if result < 0 {
			C.wox_renderer_end_frame(r.handle, 0, 1)
			return hresultError("begin second damage region", result)
		}
		if err := r.encodeRegion(displayList, scale, second, false, nil); err != nil {
			C.wox_renderer_end_frame(r.handle, 0, 1)
			return err
		}
	}

	traceNativeCall("renderer end_frame enter frameId=%d handle=%p", displayList.FrameMetricsID(), r.handle)
	err := r.endFrame(allowDefer)
	traceNativeCall("renderer frame exit frameId=%d handle=%p err=%v", displayList.FrameMetricsID(), r.handle, err)
	if r.traceFrameCount <= windowsRenderTraceFrameLimit || (err != nil && err != errWindowsPresentBusy) {
		if diagnostics, diagnosticsErr := r.diagnostics(); diagnosticsErr == nil {
			logWindowsRenderTrace("event=frame_finish frame=%d frameId=%d error=%v %s", r.traceFrameCount, displayList.FrameMetricsID(), err, diagnostics)
		}
	}
	return err
}

// Replay in paint order under the current native clip.
func (r *nativeRenderer) encodeRegion(displayList *DisplayList, scale float32, damage Rect, folded bool, backdropGroups map[int]bool) error {
	index := -1
	var encodeErr error
	transform := IdentityTransform()
	// Resolve the trace flag once per replay instead of per command.
	traceEnabled := util.IsDev() && windowsRenderTraceEnabled()
	damageCulling := damage.Width > 0 && damage.Height > 0
	if damageCulling {
		// The native clip rounds out to whole pixels. Include adjacent ink
		// that can touch those pixels even if it misses the logical rect.
		pad := 1 / scale
		damage = Rect{X: damage.X - pad, Y: damage.Y - pad, Width: damage.Width + 2*pad, Height: damage.Height + 2*pad}
	}
	compositeDepth := 0
	displayList.forEachCommand(func(command displayCommand) bool {
		index++
		if index == 0 && folded {
			return true
		}
		// Retained back buffers only need the damaged region, so commands wholly outside it never
		// cross cgo. Group, clip, transform and caret commands keep their ordering role.
		switch command.kind {
		case displayCommandFloatingMaterial:
			// A backdrop reads a halo but writes only inside the panel and
			// its hairline. Avoid copying and blurring an untouched panel.
			if damageCulling && compositeDepth == 0 && !command.transformed {
				r := command.rect
				if !rectsOverlap(Rect{X: r.X - 1, Y: r.Y - 1, Width: r.Width + 2, Height: r.Height + 2}, damage) {
					return true
				}
			}
		case displayCommandBeginOpacity, displayCommandBeginEdgeFade:
			compositeDepth++
		case displayCommandEndOpacity, displayCommandEndEdgeFade:
			compositeDepth--
		case displayCommandDrawText, displayCommandFillRoundedRect, displayCommandStrokeRoundedRect, displayCommandDrawImage:
			if damageCulling && compositeDepth == 0 && !command.caret && index+1 != displayList.caretCapture {
				if !rectsOverlap(command.paintBounds(), damage) {
					return true
				}
			}
		}
		nextTransform := IdentityTransform()
		if command.transformed {
			nextTransform = command.transform
		}
		if nextTransform != transform {
			result := C.wox_renderer_set_transform(r.handle, C.float(nextTransform.A), C.float(nextTransform.B), C.float(nextTransform.C), C.float(nextTransform.D), C.float(nextTransform.TX), C.float(nextTransform.TY))
			if result < 0 {
				encodeErr = hresultError("set drawing transform", result)
				return false
			}
			transform = nextTransform
		}
		if index+1 == displayList.caretCapture {
			C.wox_renderer_capture_caret(r.handle, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height))
		}
		if traceEnabled {
			traceNativeCall("renderer command enter frameId=%d handle=%p index=%d kind=%d", displayList.FrameMetricsID(), r.handle, index, command.kind)
		}
		var commandResult C.int32_t
		switch command.kind {
		case displayCommandClearRect:
			rect := command.rect
			commandResult = C.wox_renderer_clear_rect(r.handle, C.float(rect.X), C.float(rect.Y), C.float(rect.Width), C.float(rect.Height))
		case displayCommandFillRoundedRect:
			commandResult = C.wox_renderer_fill_rounded_rect(
				r.handle,
				C.float(command.rect.X),
				C.float(command.rect.Y),
				C.float(command.rect.Width),
				C.float(command.rect.Height),
				C.float(command.radius),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
		case displayCommandFillConvexPolygon:
			commandResult = C.wox_renderer_fill_convex_polygon(
				r.handle,
				(*C.float)(unsafe.Pointer(&command.points[0])),
				C.int32_t(len(command.points)),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
		case displayCommandFillPolygon:
			commandResult = C.wox_renderer_fill_polygon(
				r.handle,
				(*C.float)(unsafe.Pointer(&command.points[0])),
				C.int32_t(len(command.points)),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
		case displayCommandStrokeRoundedRect:
			commandResult = C.wox_renderer_stroke_rounded_rect(
				r.handle,
				C.float(command.rect.X),
				C.float(command.rect.Y),
				C.float(command.rect.Width),
				C.float(command.rect.Height),
				C.float(command.radius),
				C.float(command.stroke),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
		case displayCommandDrawText:
			if command.text == "" {
				break
			}
			commandResult = C.wox_renderer_draw_text_utf8(
				r.handle,
				(*C.char)(unsafe.Pointer(unsafe.StringData(command.text))),
				C.int32_t(len(command.text)),
				C.float(command.rect.X),
				C.float(command.rect.Y),
				C.float(command.rect.Width),
				C.float(command.rect.Height),
				C.float(command.style.Size),
				C.uint8_t(command.style.Weight),
				C.uint8_t(command.style.Family),
				C.uint8_t(boolByte(command.style.Italic)),
				C.float(command.style.CellWidth),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
		case displayCommandDrawImage:
			region := command.sourceRect()
			commandResult = C.wox_renderer_draw_image(
				r.handle,
				C.uint64_t(command.image.ID()),
				(*C.uint8_t)(unsafe.Pointer(&command.image.NativePixels()[0])),
				C.uint32_t(command.image.Width),
				C.uint32_t(command.image.Height),
				C.uint32_t(command.image.Width*4),
				C.uint8_t(command.image.NativeFormat()),
				C.uint8_t(boolByte(command.image.IsSupersampled())),
				C.uint8_t(boolByte(command.image.IsTransient())),
				C.float(command.rect.X),
				C.float(command.rect.Y),
				C.float(command.rect.Width),
				C.float(command.rect.Height),
				C.float(command.rotation),
				C.float(command.radius),
				C.float(region.X), C.float(region.Y), C.float(region.Width), C.float(region.Height),
			)
		case displayCommandBeginEmbeddedSurfaceOverlay:
			if overlayHasContent(displayList.commands[index+1:]) {
				commandResult = C.wox_renderer_begin_embedded_surface_overlay(r.handle)
			}
		case displayCommandFloatingMaterial:
			commandResult = C.wox_renderer_floating_material(
				r.handle,
				C.float(command.rect.X),
				C.float(command.rect.Y),
				C.float(command.rect.Width),
				C.float(command.rect.Height),
				C.float(command.radius),
				C.float(command.material.Sigma),
				C.float(3*command.material.Sigma), C.float(command.material.Brightness), C.float(command.material.Saturation),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
				C.uint8_t(command.edge.R),
				C.uint8_t(command.edge.G),
				C.uint8_t(command.edge.B),
				C.uint8_t(command.edge.A),
			)
		case displayCommandBeginOpacity:
			commandResult = C.wox_renderer_begin_opacity(r.handle, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height), C.float(command.opacity), C.int32_t(boolByte(backdropGroups[index])))
		case displayCommandEndOpacity:
			commandResult = C.wox_renderer_end_edge_fade(r.handle)
		case displayCommandBeginEdgeFade:
			commandResult = C.wox_renderer_begin_edge_fade(r.handle, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height), C.float(command.radius), C.float(command.stroke), C.int32_t(boolByte(backdropGroups[index])))
		case displayCommandEndEdgeFade:
			commandResult = C.wox_renderer_end_edge_fade(r.handle)
		case displayCommandSetClipRect:
			// Entering and leaving a group clears the native clip. A restored
			// clip immediately replaced there would copy the backdrop into a
			// Direct2D mask layer without drawing anything into it.
			if index+1 == len(displayList.commands) {
				return true
			}
			switch displayList.commands[index+1].kind {
			case displayCommandSetClipRect, displayCommandClearClip, displayCommandBeginOpacity, displayCommandEndOpacity, displayCommandBeginEdgeFade, displayCommandEndEdgeFade:
				return true
			}
			if len(command.points) > 0 {
				// The native sink copies each Point into its geometry during this call.
				commandResult = C.wox_renderer_set_clip_polygon(r.handle, (*C.float)(unsafe.Pointer(&command.points[0])), C.int32_t(len(command.points)))
			} else {
				commandResult = C.wox_renderer_set_clip_rect(r.handle, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height))
			}
		case displayCommandClearClip:
			commandResult = C.wox_renderer_clear_clip(r.handle)
		}
		if commandResult < 0 {
			encodeErr = hresultError("draw frame command", commandResult)
			return false
		}
		return true
	})
	return encodeErr
}

var errWindowsPresentBusy = errors.New("Windows swap chain busy")

// UI-thread state for one swap chain. A readiness signal can belong to an
// earlier Present, particularly during rapid typing or a cancelled resize.
type windowsFrameQueue struct {
	signal               windows.Handle
	outstanding          int
	overlay, singlePlane bool
	lastPresent          time.Time
}

// Never wait on the UI thread. Only a frame with no
// older signals outstanding can use the next signal to reveal a larger HWND.
func (q *windowsFrameQueue) drain() {
	for q.outstanding > 0 {
		if status, err := windows.WaitForSingleObject(q.signal, 0); err != nil || status != windows.WAIT_OBJECT_0 {
			break
		}
		q.outstanding--
	}
}

// WARP can accept dozens of presents before blocking on a texture update.
// Leave room for one frame behind the current one. An ambiguous or lost
// completion signal must never prevent a repaint or device recovery.
func (q *windowsFrameQueue) paintBacklogged() bool {
	if q == nil || !q.singlePlane || q.outstanding < 2 {
		return false
	}
	q.drain()
	return q.outstanding >= 2 && time.Since(q.lastPresent) < 50*time.Millisecond
}

// The renderer can be destroyed while the worker waits. Give it a separate
// handle so it never waits on a closed or recycled handle value.
func (q *windowsFrameQueue) expansionSignal() windows.Handle {
	if q == nil || !q.singlePlane || q.outstanding != 1 {
		return 0
	}
	var signal windows.Handle
	process := windows.CurrentProcess()
	if windows.DuplicateHandle(process, q.signal, process, &signal, 0, false, windows.DUPLICATE_SAME_ACCESS) != nil {
		return 0
	}
	return signal
}

// S_FALSE is reserved for a busy, unflipped partial frame.
func (r *nativeRenderer) endFrame(allowDefer bool) error {
	if r.frameQueue != nil {
		r.frameQueue.drain()
	}
	start := time.Now()
	result := C.wox_renderer_end_frame(r.handle, C.uint8_t(boolByte(allowDefer)), 0)
	r.lastPresentCost = time.Since(start)
	if q := r.frameQueue; q != nil {
		q.outstanding++
		q.lastPresent = start.Add(r.lastPresentCost)
		if result != 0 {
			q.singlePlane = false
		}
	}
	if allowDefer && result == C.int32_t(windows.S_FALSE) {
		return errWindowsPresentBusy
	}
	if result < 0 {
		return hresultError("present frame", result)
	}
	return nil
}

func (r *nativeRenderer) destroy() {
	r.layers = nil
	if r.frameQueue != nil {
		windows.CloseHandle(r.frameQueue.signal)
		r.frameQueue = nil
	}
	if r.handle != nil {
		traceNativeCall("renderer destroy enter handle=%p", r.handle)
		C.wox_renderer_destroy(r.handle)
		traceNativeCall("renderer destroy exit handle=%p", r.handle)
		r.handle = nil
	}
}

func hresultError(operation string, result C.int32_t) error {
	return &windowsRendererError{operation: operation, code: uint32(result)}
}

func isRecoverableRendererError(err error) bool {
	var rendererErr *windowsRendererError
	if !errors.As(err, &rendererErr) {
		return false
	}
	switch rendererErr.code {
	case d2dErrRecreateTarget, dxgiErrDeviceRemoved, dxgiErrDeviceHung, dxgiErrDeviceReset, dxgiErrDriverInternalError:
		return true
	default:
		return false
	}
}

// setCornerRadius caches physical clip geometry and survives hidden-renderer recreation.
func (r *nativeRenderer) setCornerRadius(radius *float32) error {
	size := [2]int{r.width, r.height}
	if radius == nil && r.cornerRadius == nil {
		return nil
	}
	if radius != nil && r.cornerRadius != nil && *radius == *r.cornerRadius && r.cornerClipSize == size {
		return nil
	}
	value := float32(-1)
	if radius != nil {
		value = *radius
	}
	if r.handle != nil {
		result := C.wox_renderer_set_corner_radius(r.handle, C.float(value))
		if result < 0 {
			return hresultError("set window visual clip", result)
		}
	}
	r.cornerRadius = nil
	if radius != nil {
		copied := *radius
		r.cornerRadius = &copied
	}
	r.cornerClipSize = size
	return nil
}

func (r *nativeRenderer) testOverlayPresents() int {
	return int(C.wox_renderer_test_overlay_presents(r.handle))
}

// newWindowsOffscreenRenderer uses the production encoder on a retained WARP bitmap.
func newWindowsOffscreenRenderer(width, height int) (*nativeRenderer, error) {
	var handle *C.WoxRenderer
	result := C.wox_renderer_test_create_offscreen(C.uint32_t(width), C.uint32_t(height), &handle)
	if result < 0 {
		return nil, hresultError("create offscreen renderer", result)
	}
	return &nativeRenderer{handle: handle, width: width, height: height, traceFrameCount: windowsRenderTraceFrameLimit}, nil
}

// readWindowsOffscreenPixels snapshots a completed production frame in RGBA order.
func readWindowsOffscreenPixels(r *nativeRenderer, width, height int) ([]byte, error) {
	pixels := make([]byte, width*height*4)
	result := C.wox_renderer_test_read_pixels(r.handle, (*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.uint32_t(len(pixels)))
	if result < 0 {
		return nil, hresultError("read offscreen pixels", result)
	}
	return pixels, nil
}

// testWindowsEdgeFade reads native mask pixels without a visible window.
func testWindowsEdgeFade(scale, top, bottom float32) ([]byte, int) {
	size := int(96 * scale)
	pixels := make([]byte, size*size*4)
	status := C.wox_renderer_test_edge_fade((*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.int32_t(size), C.float(scale), C.float(top), C.float(bottom))
	return pixels, int(status)
}

// testWindowsFloatingMaterial reads actual WARP blur pixels without a visible window.
func testWindowsFloatingMaterial(scale float32) ([]byte, int) {
	size := int(96 * scale)
	pixels := make([]byte, size*size*4)
	status := C.wox_renderer_test_floating_material((*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.int32_t(size), C.float(scale))
	return pixels, int(status)
}

// testWindowsOpacity reads the production composition path through an offscreen WARP target.
func testWindowsOpacity(scale, opacity float32) ([]byte, int) {
	size := int(96 * scale)
	pixels := make([]byte, size*size*4)
	status := C.wox_renderer_test_opacity((*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.int32_t(size), C.float(scale), C.float(opacity))
	return pixels, int(status)
}

// resourceStats reports work performed by Direct2D, including warm-cache frames with no uploads.
func (r *nativeRenderer) resourceStats() FrameRendererResourceMetrics {
	var stats C.WoxRendererResourceStats
	C.wox_renderer_resource_stats(r.handle, &stats)
	return FrameRendererResourceMetrics{TextRasterizations: int(stats.text_rasterizations), ImageCreates: int(stats.image_creates), ImageUploads: int(stats.image_uploads), CacheHits: int(stats.cache_hits), CacheEvictions: int(stats.cache_evictions), ResidentBytes: int64(stats.resident_bytes)}
}

// Use the same encoder and font metrics for bitmap and window content.
func renderBitmap(width, height int, scale float32, list *DisplayList, layout bitmapLayout) ([]byte, error) {
	target, err := newWindowsOffscreenRenderer(width, height)
	if err != nil {
		return nil, err
	}
	defer target.destroy()
	layout(target.measureText)
	if err = target.render(list, scale); err != nil {
		return nil, err
	}
	return readWindowsOffscreenPixels(target, width, height)
}
