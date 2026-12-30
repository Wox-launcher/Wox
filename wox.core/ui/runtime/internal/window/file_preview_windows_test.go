//go:build windows

package window

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"github.com/lxn/win"
)

// TestNativeFilePreviewOcclusionIsRetainedForLaterPreviews covers an overlay reported before the
// delayed handler exists, the clearing path, and a display-scale transition at unchanged bounds.
func TestNativeFilePreviewOcclusionIsRetainedForLaterPreviews(t *testing.T) {
	window := &platformWindow{scale: 1.25, nativeFilePreviewCornerRadius: 7}
	bounds := Rect{X: -10.2, Y: 20.2, Width: 100, Height: 50}
	command := windowCommand{kind: windowCommandSetNativeFilePreviewOcclusion, nativeFileBounds: bounds}

	window.executeCommand(command)
	if window.nativeFilePreviewOcclusion != bounds || window.nativeFilePreviewOcclusionScale != 1.25 {
		t.Fatalf("overlay was not retained before the delayed preview was created: %#v at scale %v", window.nativeFilePreviewOcclusion, window.nativeFilePreviewOcclusionScale)
	}

	window.scale = 1.5
	window.executeCommand(command)
	if window.nativeFilePreviewOcclusionScale != 1.5 {
		t.Fatalf("unchanged logical bounds ignored the display-scale transition: scale %v", window.nativeFilePreviewOcclusionScale)
	}

	command.nativeFileBounds = Rect{}
	window.executeCommand(command)
	if window.nativeFilePreviewOcclusion != (Rect{}) {
		t.Fatalf("closing the overlay did not clear occlusion: %#v", window.nativeFilePreviewOcclusion)
	}
	if window.nativeFilePreviewCornerRadius != 7 {
		t.Fatalf("closing the overlay discarded the preview's rounded corners: radius %v", window.nativeFilePreviewCornerRadius)
	}
}

// TestNativeFilePreviewOcclusionPixelsRoundOutward keeps fractional scaling from leaving a strip of
// preview visible over the overlay, including displays with a negative desktop origin.
func TestNativeFilePreviewOcclusionPixelsRoundOutward(t *testing.T) {
	bounds := Rect{X: -10.2, Y: 20.2, Width: 100, Height: 50}
	for _, tc := range []struct {
		scale float32
		want  [4]int32
	}{
		{1, [4]int32{-11, 20, 90, 71}},
		{1.25, [4]int32{-13, 25, 113, 88}},
		{1.5, [4]int32{-16, 30, 135, 106}},
		{2, [4]int32{-21, 40, 180, 141}},
	} {
		left, top, right, bottom := filePreviewOcclusionPixels(bounds, tc.scale)
		if got := [4]int32{left, top, right, bottom}; got != tc.want {
			t.Fatalf("scale %v: got %v, want %v", tc.scale, got, tc.want)
		}
	}

	left, top, right, bottom := filePreviewOcclusionPixels(Rect{}, 1.5)
	if left != 0 || top != 0 || right != 0 || bottom != 0 {
		t.Fatalf("empty overlay must restore the entire native region: got %v %v %v %v", left, top, right, bottom)
	}
}

func TestNativeFilePreviewCommandsIgnoreOlderGenerations(t *testing.T) {
	window := &platformWindow{nativeFilePreviewGeneration: 2}

	window.executeCommand(windowCommand{
		kind:                        windowCommandShowNativeFilePreview,
		nativeFilePath:              "stale.docx",
		nativeFilePreviewGeneration: 1,
	})
	if window.nativeFilePreviewGeneration != 2 || window.nativeFilePreview != nil {
		t.Fatalf("stale show changed native preview state: generation %d preview %#v", window.nativeFilePreviewGeneration, window.nativeFilePreview)
	}

	window.executeCommand(windowCommand{
		kind:                        windowCommandHideNativeFilePreview,
		nativeFilePreviewGeneration: 3,
	})
	window.executeCommand(windowCommand{
		kind:                        windowCommandShowNativeFilePreview,
		nativeFilePath:              "stale-again.docx",
		nativeFilePreviewGeneration: 2,
	})
	if window.nativeFilePreviewGeneration != 3 || window.nativeFilePreview != nil {
		t.Fatalf("older show resurrected after hide: generation %d preview %#v", window.nativeFilePreviewGeneration, window.nativeFilePreview)
	}
}

// TestNativeFilePreviewUsesOwnedPopupHost verifies that a real Windows preview handler is hosted
// in an owned WS_POPUP without WS_EX_NOREDIRECTIONBITMAP so GDI-based handlers remain visible
// when the owner uses DirectComposition.
func TestNativeFilePreviewUsesOwnedPopupHost(t *testing.T) {
	fontsDir := filepath.Join(os.Getenv("WINDIR"), "Fonts")
	entries, err := os.ReadDir(fontsDir)
	if err != nil {
		t.Skipf("cannot read Fonts directory: %v", err)
	}
	var fontPath, handler string
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".ttf") {
			continue
		}
		candidate := filepath.Join(fontsDir, entry.Name())
		if id := NativeFilePreviewHandler(candidate); id != "" {
			fontPath, handler = candidate, id
			break
		}
	}
	if fontPath == "" {
		t.Skip("no .ttf file with a registered Windows preview handler found")
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	comResult := win.OleInitialize()
	if comResult < 0 {
		t.Fatalf("OleInitialize failed: 0x%08X", uint32(comResult))
	}
	defer win.OleUninitialize()

	className, err := syscall.UTF16PtrFromString("STATIC")
	if err != nil {
		t.Fatalf("UTF16PtrFromString: %v", err)
	}
	owner := win.CreateWindowEx(
		uint32(win.WS_EX_TOOLWINDOW|wsExNoRedirectionBitmap),
		className,
		nil,
		uint32(win.WS_POPUP),
		100, 100, 500, 400,
		0, 0, win.GetModuleHandle(nil), nil,
	)
	if owner == 0 {
		t.Fatalf("CreateWindowEx owner failed: %v", syscall.GetLastError())
	}
	defer win.DestroyWindow(owner)

	bounds := Rect{X: 16, Y: 48, Width: 320, Height: 240}
	preview, err := newWindowsFilePreview(uintptr(owner), fontPath, NativeFilePreviewOptions{Handler: handler, Interactive: true}, bounds, 1)
	if err != nil {
		t.Skipf("registered preview handler %s for %s could not be created: %v", handler, fontPath, err)
	}
	defer preview.destroy()

	host := win.HWND(preview.hostHWND())
	if host == 0 {
		t.Fatal("expected non-zero preview host HWND")
	}

	style := uint32(win.GetWindowLong(host, win.GWL_STYLE))
	if style&uint32(win.WS_POPUP) == 0 || style&uint32(win.WS_CHILD) != 0 {
		t.Fatalf("expected WS_POPUP without WS_CHILD, got style=0x%08X", style)
	}
	exStyle := uint32(win.GetWindowLong(host, win.GWL_EXSTYLE))
	if exStyle&uint32(win.WS_EX_TOOLWINDOW) == 0 || exStyle&uint32(wsExNoRedirectionBitmap) != 0 {
		t.Fatalf("expected WS_EX_TOOLWINDOW without WS_EX_NOREDIRECTIONBITMAP, got exStyle=0x%08X", exStyle)
	}
	if gotOwner := win.GetWindow(host, win.GW_OWNER); gotOwner != owner {
		t.Fatalf("expected host owner %#x, got %#x", owner, gotOwner)
	}

	ownerWindow := &platformWindow{hwnd: owner}
	if !ownerWindow.isWithinFocusDomain(host) {
		t.Fatal("expected preview host popup to belong to the owner focus domain")
	}

	if err := preview.setClip(Rect{X: 20, Y: 50, Width: 100, Height: 40}, 8, 1); err != nil {
		t.Fatalf("setClip failed on owned popup host: %v", err)
	}

	var beforeOwner, beforeHost win.RECT
	if !win.GetWindowRect(owner, &beforeOwner) || !win.GetWindowRect(host, &beforeHost) {
		t.Fatal("GetWindowRect failed before move")
	}
	const dx, dy = int32(45), int32(30)
	if !win.SetWindowPos(owner, 0, beforeOwner.Left+dx, beforeOwner.Top+dy, 0, 0, win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE) {
		t.Fatal("SetWindowPos owner move failed")
	}
	if err := preview.syncPosition(); err != nil {
		t.Fatalf("syncPosition failed: %v", err)
	}
	var afterHost win.RECT
	if !win.GetWindowRect(host, &afterHost) {
		t.Fatal("GetWindowRect failed after move")
	}
	if afterHost.Left-beforeHost.Left != dx || afterHost.Top-beforeHost.Top != dy {
		t.Fatalf("host did not follow owner move: before=%+v after=%+v wantDelta=(%d,%d)", beforeHost, afterHost, dx, dy)
	}

	if err := preview.hide(); err != nil {
		t.Fatalf("hide failed: %v", err)
	}
	if win.IsWindowVisible(host) {
		t.Fatal("expected preview host to be hidden after hide()")
	}
}
