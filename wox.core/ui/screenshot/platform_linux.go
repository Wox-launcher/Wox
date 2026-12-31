//go:build linux

package screenshot

/*
#include <stdlib.h>
#include "../runtime/internal/window/native_linux.h"
int32_t wox_screenshot_set_cursor_position(int32_t x, int32_t y);
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"time"
	"unsafe"

	"wox/util"
)

var errLinuxPortalCaptureRequired = errors.New("Wayland requires Portal desktop capture")

func captureScreenshotPlatform(options ScreenshotOptions) (ScreenshotResult, error) {
	// Give the compositor one frame to remove the launcher before copying desktop pixels.
	time.Sleep(80 * time.Millisecond)
	capturedCursor := linuxScreenshotCursorPosition(Rect{})
	var selectionWindows []linuxScreenshotWindow
	if util.IsHyprlandSession() {
		selectionWindows = captureLinuxHyprlandScreenshotWindows()
	} else {
		selectionWindows = captureLinuxScreenshotWindows()
	}
	source, bounds, err := captureLinuxX11Desktop()
	if errors.Is(err, errLinuxPortalCaptureRequired) {
		capture, openErr := newLinuxWaylandDesktopCapture()
		if openErr != nil {
			return ScreenshotResult{}, openErr
		}
		defer capture.close()
		return captureLinuxWaylandScreenshot(options, capture, capturedCursor, selectionWindows)
	}
	if err != nil {
		return ScreenshotResult{}, err
	}
	platform := linuxScreenshotEditorPlatform(options, source, bounds, capturedCursor, selectionWindows, func() (image.Image, error) {
		captured, _, captureErr := captureLinuxX11Desktop()
		return captured, captureErr
	})
	return runScreenshotEditor(options, source, platform)
}

// linuxScreenshotEditorPlatform maps one output's logical editor to its original capture pixels.
func linuxScreenshotEditorPlatform(options ScreenshotOptions, source image.Image, bounds Rect, capturedCursor *Point, selectionWindows []linuxScreenshotWindow, capture func() (image.Image, error)) screenshotEditorPlatform {
	windowCandidates, objectQuery := linuxScreenshotObjectSelection(selectionWindows, bounds, source)
	platform := screenshotEditorPlatform{
		windowCandidates:  windowCandidates,
		displayCandidates: screenshotSelectionDisplayBounds(options.capturedDisplays, bounds, false),
		objectQuery:       objectQuery,
		setWindowBounds: func(window *Window) error {
			return window.SetFullscreenBounds(bounds)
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
			captured, captureErr := capture()
			return screenshotDesktopCapture{source: captured}, captureErr
		},
		desktopPixelOrigin: screenshotEditorDesktopPixelOrigin(bounds, source),
		setPointerPosition: func(point Point) error {
			x := int32(math.Round(float64(bounds.X + point.X)))
			y := int32(math.Round(float64(bounds.Y + point.Y)))
			if C.wox_screenshot_set_cursor_position(C.int32_t(x), C.int32_t(y)) != 0 {
				return errors.New("failed to set Linux screenshot cursor position")
			}
			return nil
		},
		cursorPosition: func() *Point {
			return linuxScreenshotCursorPosition(bounds)
		},
		setRecordingBounds: func(window *Window, selection Rect, _ Size, margin float32) error {
			return window.SetBounds(Rect{
				X: bounds.X + selection.X - margin, Y: bounds.Y + selection.Y - margin,
				Width: selection.Width + margin*2, Height: selection.Height + margin*2,
			})
		},
		prepareRecordingToolbar: linuxRecordingToolbarPreparation(),
		retainRecordingBorder:   true,
		recordingFrameIsRGBA:    true,
	}
	if capturedCursor != nil {
		platform.cursorPixel = screenshotEditorCursorPixelFromDesktop(*capturedCursor, bounds, source)
	}
	return platform
}

// captureLinuxX11Desktop captures the root window or reports that Wayland needs the Portal path.
func captureLinuxX11Desktop() (image.Image, Rect, error) {
	file, err := os.CreateTemp("", "wox-screenshot-*.png")
	if err != nil {
		return nil, Rect{}, fmt.Errorf("create screenshot capture file: %w", err)
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		return nil, Rect{}, fmt.Errorf("close screenshot capture file: %w", err)
	}
	defer os.Remove(path)

	nativePath := C.CString(path)
	defer C.free(unsafe.Pointer(nativePath))
	var x, y, width, height C.float
	switch result := C.wox_linux_capture_desktop_png(nativePath, &x, &y, &width, &height); result {
	case 0:
	case -2:
		return nil, Rect{}, errLinuxPortalCaptureRequired
	default:
		return nil, Rect{}, errors.New("failed to capture the Linux desktop")
	}

	captured, err := os.Open(path)
	if err != nil {
		return nil, Rect{}, fmt.Errorf("open captured desktop image: %w", err)
	}
	defer captured.Close()
	source, err := png.Decode(captured)
	if err != nil {
		return nil, Rect{}, fmt.Errorf("decode captured desktop image: %w", err)
	}
	return source, Rect{X: float32(x), Y: float32(y), Width: float32(width), Height: float32(height)}, nil
}
