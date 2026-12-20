//go:build darwin

package screenshot

/*
#cgo CFLAGS: -fblocks -Wno-deprecated-declarations
#cgo LDFLAGS: -framework Cocoa -framework QuartzCore -framework CoreText -framework CoreGraphics -framework CoreVideo -framework IOSurface -framework WebKit
#include <stdlib.h>
#include "../runtime/internal/window/native_darwin.h"
#include "selection_darwin.h"
int32_t wox_screenshot_cursor_position(float *x, float *y);
int32_t wox_screenshot_set_cursor_position(float x, float y);
int32_t wox_screenshot_cursor_png(const char *path, float *hotspot_x, float *hotspot_y);
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"sync"
	"time"
	"unsafe"
	"wox/util/diagnostic"

	"wox/util"
	"wox/util/clipboard"
)

func captureScreenshotPlatform(options ScreenshotOptions) (ScreenshotResult, error) {
	var wallpaper *screenshotWallpaperLoad
	if options.inHelper && !options.AutoConfirm && !options.HideAnnotationToolbar {
		// Decode while the user selects a window or region. The selector can also exit before opening the editor.
		wallpaper = preloadScreenshotWallpaper(loadScreenshotWallpaper)
		defer func() {
			wallpaper.close()
			// AppKit is still running here. Let a cancelled HEIC converter clean up before the helper exits.
			<-wallpaper.done
		}()
	}
	// Give WindowServer one frame to remove the launcher before the native selector caches display pixels.
	time.Sleep(80 * time.Millisecond)
	var cursorX, cursorY C.float
	hasCapturedCursor := C.wox_screenshot_cursor_position(&cursorX, &cursorY) == 0
	capturedCursor := captureDarwinCursor()
	source, sessionHandle, displayID, bounds, selection, copiedColor, cancelled, err := selectDarwinScreenshotRegion()
	if err != nil {
		return ScreenshotResult{}, err
	}
	if copiedColor != "" {
		if err := clipboard.WriteText(copiedColor); err != nil {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("failed to copy screenshot color: %s", diagnostic.ErrorKind(err)))
		}
		return ScreenshotResult{CopiedColor: copiedColor}, nil
	}
	if cancelled {
		return ScreenshotResult{Cancelled: true}, nil
	}
	editorStartedAt := time.Now()
	var dismissOnce sync.Once
	dismissSelection := func() {
		dismissOnce.Do(func() {
			C.wox_darwin_dismiss_screenshot_selection(C.uintptr_t(sessionHandle))
		})
	}
	defer dismissSelection()
	var windowSource *image.RGBA
	var windowWidth, windowHeight C.int32_t
	if C.wox_darwin_copy_screenshot_window_rgba(C.uintptr_t(sessionHandle), &windowWidth, &windowHeight, nil) == 0 {
		windowSource = image.NewRGBA(image.Rect(0, 0, int(windowWidth), int(windowHeight)))
		if C.wox_darwin_copy_screenshot_window_rgba(C.uintptr_t(sessionHandle), &windowWidth, &windowHeight, unsafe.Pointer(&windowSource.Pix[0])) != 0 {
			windowSource = nil
		}
	}
	platform := screenshotEditorPlatform{
		displayCandidates: []Rect{{Width: bounds.Width, Height: bounds.Height}},
		setWindowBounds: func(window *Window) error {
			return window.SetBounds(bounds)
		},
		logicalSelection: func(selection Rect, _ Size) Rect {
			return Rect{
				X:      bounds.X + selection.X,
				Y:      bounds.Y + selection.Y,
				Width:  selection.Width,
				Height: selection.Height,
			}
		},
		captureDesktop: func() (screenshotDesktopCapture, error) {
			captured, captureErr := captureDarwinDisplay(displayID)
			return screenshotDesktopCapture{source: captured}, captureErr
		},
		// Native capture already supplies BGR0; PNG-decoded RGBA would swap red and blue in the encoder.
		captureDesktopRect: func(rect image.Rectangle) (*image.RGBA, error) {
			frame := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
			if rect.Empty() || C.wox_darwin_capture_display_bgra(C.uint32_t(displayID), C.int32_t(rect.Min.X), C.int32_t(rect.Min.Y), C.int32_t(rect.Dx()), C.int32_t(rect.Dy()), unsafe.Pointer(&frame.Pix[0])) != 0 {
				return nil, errors.New("failed to capture macOS recording pixels")
			}
			return frame, nil
		},
		desktopPixelOrigin: screenshotEditorDesktopPixelOrigin(bounds, source),
		setPointerPosition: func(point Point) error {
			if C.wox_screenshot_set_cursor_position(C.float(bounds.X+point.X), C.float(bounds.Y+point.Y)) != 0 {
				return errors.New("failed to set macOS screenshot cursor position")
			}
			return nil
		},
		cursorPosition: func() *Point {
			var x, y C.float
			if C.wox_screenshot_cursor_position(&x, &y) != 0 {
				return nil
			}
			return &Point{X: float32(x) - bounds.X, Y: float32(y) - bounds.Y}
		},
		setRecordingBounds: func(window *Window, selection Rect, _ Size, margin float32) error {
			return window.SetBounds(Rect{
				X: bounds.X + selection.X - margin, Y: bounds.Y + selection.Y - margin,
				Width: selection.Width + margin*2, Height: selection.Height + margin*2,
			})
		},
		showScrollBorder: func(selection Rect, _ Size) (func(), error) {
			handle := C.wox_darwin_show_screenshot_border(
				C.float(bounds.X+selection.X),
				C.float(bounds.Y+selection.Y),
				C.float(selection.Width),
				C.float(selection.Height),
				C.float(2),
			)
			if handle == 0 {
				return nil, errors.New("failed to show macOS screenshot border")
			}
			var closeOnce sync.Once
			return func() {
				closeOnce.Do(func() {
					C.wox_darwin_dismiss_screenshot_border(C.uintptr_t(handle))
				})
			}, nil
		},
		frameSize:           Size{Width: bounds.Width, Height: bounds.Height},
		initialSelection:    &selection,
		initialWindowSource: windowSource,
		preloadedWallpaper:  wallpaper,
		showWindow: func(managed *ManagedWindow) error {
			// Paint and order the editor on screen before removing the native selector panels,
			// then claim keyboard focus only after the selector closes so macOS does not bounce
			// non-activating key focus back to the underlying app during handoff.
			if _, err := managed.ShowInactive(); err != nil {
				return err
			}
			dismissSelection()
			if err := managed.Window().Focus(); err != nil {
				return err
			}
			util.GetLogger().Debug(context.Background(), fmt.Sprintf("screenshot_toolbar stage=editor_shown editorUs=%d", time.Since(editorStartedAt).Microseconds()))
			return nil
		},
	}
	if hasCapturedCursor {
		platform.cursorPixel = screenshotEditorCursorPixelFromDesktop(Point{X: float32(cursorX), Y: float32(cursorY)}, bounds, source)
		platform.capturedCursor = capturedCursor
	}
	return runScreenshotEditor(options, source, platform)
}

// captureDarwinCursor snapshots the current AppKit cursor at its native representation scale.
func captureDarwinCursor() *screenshotEditorCapturedCursor {
	file, err := os.CreateTemp("", "wox-screenshot-cursor-*.png")
	if err != nil {
		return nil
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return nil
	}
	defer os.Remove(path)
	nativePath := C.CString(path)
	defer C.free(unsafe.Pointer(nativePath))
	var hotspotX, hotspotY C.float
	if C.wox_screenshot_cursor_png(nativePath, &hotspotX, &hotspotY) != 0 {
		return nil
	}
	cursorFile, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer cursorFile.Close()
	decoded, err := png.Decode(cursorFile)
	if err != nil {
		return nil
	}
	raster := image.NewRGBA(image.Rect(0, 0, decoded.Bounds().Dx(), decoded.Bounds().Dy()))
	draw.Draw(raster, raster.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	preview, err := NewImage(raster)
	if err != nil {
		return nil
	}
	return &screenshotEditorCapturedCursor{
		raster: raster, preview: preview, hotspot: Point{X: float32(hotspotX), Y: float32(hotspotY)},
	}
}

// selectDarwinScreenshotRegion keeps one cached native image and overlay window per display until
// the user finishes selecting or copies a color from the pre-selection inspector.
func selectDarwinScreenshotRegion() (image.Image, uintptr, uint32, Rect, Rect, string, bool, error) {
	var pixelWidth, pixelHeight C.int32_t
	var sessionHandle C.uintptr_t
	var displayID C.uint32_t
	var displayX, displayY, displayWidth, displayHeight C.float
	var selectionX, selectionY, selectionWidth, selectionHeight C.float
	var copiedColor *C.char
	selectionStartedAt := time.Now()
	result := C.wox_darwin_select_screenshot_region(
		&pixelWidth,
		&pixelHeight,
		&sessionHandle,
		&displayID,
		&displayX,
		&displayY,
		&displayWidth,
		&displayHeight,
		&selectionX,
		&selectionY,
		&selectionWidth,
		&selectionHeight,
		&copiedColor,
	)
	util.GetLogger().Debug(context.Background(), fmt.Sprintf("darwin_screenshot stage=selector_returned status=%d elapsedMs=%d", int32(result), time.Since(selectionStartedAt).Milliseconds()))
	switch result {
	case 0:
	case 1:
		return nil, 0, 0, Rect{}, Rect{}, "", true, nil
	case 2:
		value := C.GoString(copiedColor)
		if copiedColor != nil {
			C.free(unsafe.Pointer(copiedColor))
		}
		return nil, 0, 0, Rect{}, Rect{}, value, false, nil
	case -2:
		return nil, 0, 0, Rect{}, Rect{}, "", false, errors.New("screen recording permission is required to capture screenshots")
	default:
		return nil, 0, 0, Rect{}, Rect{}, "", false, errors.New("failed to start the macOS screenshot selector")
	}

	copyStartedAt := time.Now()
	// Own the pixels in Go so dismissing the native selector cannot invalidate the editor image.
	source := image.NewRGBA(image.Rect(0, 0, int(pixelWidth), int(pixelHeight)))
	if C.wox_darwin_copy_screenshot_selection_rgba(sessionHandle, pixelWidth, pixelHeight, unsafe.Pointer(&source.Pix[0])) != 0 {
		C.wox_darwin_dismiss_screenshot_selection(sessionHandle)
		return nil, 0, 0, Rect{}, Rect{}, "", false, errors.New("copy cached macOS screenshot pixels")
	}
	util.GetLogger().Debug(context.Background(), fmt.Sprintf("screenshot_toolbar stage=pixels_copied copyUs=%d width=%d height=%d", time.Since(copyStartedAt).Microseconds(), pixelWidth, pixelHeight))
	return source,
		uintptr(sessionHandle),
		uint32(displayID),
		Rect{X: float32(displayX), Y: float32(displayY), Width: float32(displayWidth), Height: float32(displayHeight)},
		Rect{X: float32(selectionX), Y: float32(selectionY), Width: float32(selectionWidth), Height: float32(selectionHeight)},
		"",
		false,
		nil
}

// captureDarwinDisplay captures only the display that owns the active annotation editor.
func captureDarwinDisplay(displayID uint32) (image.Image, error) {
	file, err := os.CreateTemp("", "wox-screenshot-display-*.png")
	if err != nil {
		return nil, fmt.Errorf("create screenshot capture file: %w", err)
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close screenshot capture file: %w", err)
	}
	defer os.Remove(path)

	nativePath := C.CString(path)
	defer C.free(unsafe.Pointer(nativePath))
	if C.wox_darwin_capture_display_png(C.uint32_t(displayID), nativePath) != 0 {
		return nil, errors.New("failed to capture the selected macOS display")
	}
	return decodeDarwinScreenshot(path)
}

func decodeDarwinScreenshot(path string) (image.Image, error) {
	captured, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open captured desktop image: %w", err)
	}
	defer captured.Close()
	source, err := png.Decode(captured)
	if err != nil {
		return nil, fmt.Errorf("decode captured desktop image: %w", err)
	}
	return source, nil
}

// darwinScreenshotPixelAtPoint exposes the native selector's capture mapping for tests.
func darwinScreenshotPixelAtPoint(imageWidth, imageHeight int, frame Size, point Point) (int, int, bool) {
	var pixelX, pixelY C.int32_t
	if C.wox_darwin_test_screenshot_pixel_at_point(
		C.int32_t(imageWidth),
		C.int32_t(imageHeight),
		C.float(frame.Width),
		C.float(frame.Height),
		C.float(point.X),
		C.float(point.Y),
		&pixelX,
		&pixelY,
	) != 0 {
		return 0, 0, false
	}
	return int(pixelX), int(pixelY), true
}

// darwinScreenshotInspectorRect exposes the native selector's inspector placement for tests.
func darwinScreenshotInspectorRect(frame Size, pointer Point, panel Size, uiScale float32) Rect {
	var x, y, width, height C.float
	if C.wox_darwin_test_screenshot_inspector_rect(
		C.float(frame.Width),
		C.float(frame.Height),
		C.float(pointer.X),
		C.float(pointer.Y),
		C.float(panel.Width),
		C.float(panel.Height),
		C.float(uiScale),
		&x,
		&y,
		&width,
		&height,
	) != 0 {
		return Rect{}
	}
	return Rect{X: float32(x), Y: float32(y), Width: float32(width), Height: float32(height)}
}

// darwinScreenshotColorShortcut reports whether a macOS key code copies RGB or HEX like Windows.
func darwinScreenshotColorShortcut(keyCode uint16) (asHex bool, ok bool) {
	var hex C.int32_t
	if C.wox_darwin_test_screenshot_color_shortcut(C.uint16_t(keyCode), &hex) != 0 {
		return false, false
	}
	return hex != 0, true
}

// darwinScreenshotTestPixels exercises the same native conversion as the selector handoff.
func darwinScreenshotTestPixels() (*image.RGBA, error) {
	pixels := image.NewRGBA(image.Rect(0, 0, 2, 2))
	if C.wox_darwin_test_screenshot_rgba(unsafe.Pointer(&pixels.Pix[0])) != 0 {
		return nil, errors.New("convert native screenshot fixture")
	}
	return pixels, nil
}

// woxGoDarwinScreenshotDiagnostic routes native selector diagnostics through Wox's logger.
//
//export woxGoDarwinScreenshotDiagnostic
func woxGoDarwinScreenshotDiagnostic(detail *C.char) {
	util.GetLogger().Debug(context.Background(), "darwin_screenshot "+C.GoString(detail))
}

// testDarwinScreenshotWindowSelection exercises native stacking and coordinate mapping without opening a window.
func testDarwinScreenshotWindowSelection() int32 {
	return int32(C.wox_darwin_test_screenshot_window_selection())
}
