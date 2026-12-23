//go:build windows

package window

import (
	"testing"

	"github.com/lxn/win"
)

// TestApplicationWindowDiscoveryFlags preserves explicit behavior without hiding application windows from enumeration.
func TestApplicationWindowDiscoveryFlags(t *testing.T) {
	for _, topmost := range []bool{false, true} {
		for _, nonactivating := range []bool{false, true} {
			style := windowsWindowExStyle(WindowOptions{Role: WindowRoleApplication, Topmost: topmost, Nonactivating: nonactivating})
			if style&win.WS_EX_TOOLWINDOW != 0 || style&win.WS_EX_APPWINDOW == 0 {
				t.Fatalf("application window hidden from discovery: %#x", style)
			}
			if (style&win.WS_EX_TOPMOST != 0) != topmost || (style&win.WS_EX_NOACTIVATE != 0) != nonactivating {
				t.Fatalf("explicit options lost: %#x", style)
			}
		}
	}
	if style := windowsWindowExStyle(WindowOptions{Role: WindowRoleUtility}); style&win.WS_EX_TOOLWINDOW == 0 || style&win.WS_EX_APPWINDOW != 0 {
		t.Fatalf("utility window semantics changed: %#x", style)
	}
}

// TestWindowBackdropPolicyFollowsLiveCorners covers the policy shared by show and activation across theme changes.
func TestWindowBackdropPolicyFollowsLiveCorners(t *testing.T) {
	w := &platformWindow{}
	if !w.usesSystemBackdrop() {
		t.Fatal("default window lost its material")
	}
	for _, radius := range []float32{0, 18} {
		w.customCornerRadius = &radius
		for _, visible := range []bool{true, false, true} {
			w.focus.visible = visible
			if w.usesSystemBackdrop() {
				t.Fatalf("visibility %v restored Acrylic for radius %v", visible, radius)
			}
		}
	}
	w.customCornerRadius = nil
	if !w.usesSystemBackdrop() {
		t.Fatal("removing custom corners did not restore system material")
	}
	w.customWindowChrome = true
	if w.usesSystemBackdrop() {
		t.Fatal("authored app chrome kept Acrylic")
	}
	w.customWindowChrome = false
	if !w.usesSystemBackdrop() {
		t.Fatal("clearing app chrome did not restore system material")
	}
	w.options.Role = WindowRoleScreenshot
	if w.usesSystemBackdrop() {
		t.Fatal("screenshot window acquired a backdrop")
	}
}

func TestWindows11SystemBackdropValuesMatchWindowsSDK(t *testing.T) {
	if dwmSystemBackdropNone != 1 {
		t.Fatalf("disabled backdrop = %d, want DWMSBT_NONE (1)", dwmSystemBackdropNone)
	}
	if dwmSystemBackdropMica != 2 {
		t.Fatalf("Mica backdrop = %d, want DWMSBT_MAINWINDOW (2)", dwmSystemBackdropMica)
	}
	if dwmSystemBackdropAcrylic != 3 {
		t.Fatalf("Acrylic backdrop = %d, want DWMSBT_TRANSIENTWINDOW (3)", dwmSystemBackdropAcrylic)
	}
	if dwmSystemBackdropMicaAlt != 4 {
		t.Fatalf("Mica Alt backdrop = %d, want DWMSBT_TABBEDWINDOW (4)", dwmSystemBackdropMicaAlt)
	}
	if dwmSystemBackdropWox != dwmSystemBackdropAcrylic {
		t.Fatalf("Wox backdrop = %d, want Desktop Acrylic (%d)", dwmSystemBackdropWox, dwmSystemBackdropAcrylic)
	}
}

func TestWindows11WindowsShareDesktopAcrylic(t *testing.T) {
	if windowsUsesAccentBackdrop("win11") {
		t.Fatal("Windows 11 windows share Desktop Acrylic")
	}
	if !windowsUsesAccentBackdrop("win10") {
		t.Fatal("Windows 10 windows need the Accent Acrylic fallback")
	}
	for _, options := range []WindowOptions{
		{},
		{Role: WindowRoleApplication},
		{Nonactivating: true},
		{Resizable: true, Topmost: true},
	} {
		if !windowsWindowUsesSystemBackdrop(options) {
			t.Fatalf("window options %#v must keep the process Desktop Acrylic", options)
		}
	}
	if windowsWindowUsesSystemBackdrop(WindowOptions{Role: WindowRoleScreenshot, Nonactivating: true}) {
		t.Fatal("screenshot windows must keep skipping system backdrop")
	}
	if windowsWindowUsesSystemBackdrop(WindowOptions{Transparent: true}) {
		t.Fatal("transparent windows must not have a system backdrop")
	}
}

func TestWindowsNCActivateKeepsSystemBackdropActive(t *testing.T) {
	if windowsWMNCActivate != 0x0086 {
		t.Fatalf("WM_NCACTIVATE = %#x, want 0x0086", windowsWMNCActivate)
	}
	if !windowsWindowUsesSystemBackdrop(WindowOptions{Nonactivating: true}) {
		t.Fatal("notifications must keep Desktop Acrylic even though they never take focus")
	}
	if windowsWindowUsesSystemBackdrop(WindowOptions{Role: WindowRoleScreenshot}) {
		t.Fatal("screenshot windows must not force an active system backdrop")
	}
}

func TestWindowsResizableStyleSupportsSnap(t *testing.T) {
	if style := windowsWindowStyle(WindowOptions{Role: WindowRoleDesktop, Resizable: true}); style != uint32(win.WS_POPUP) {
		t.Fatalf("desktop window style = %#x, want plain WS_POPUP", style)
	}
	if exStyle := windowsWindowExStyle(WindowOptions{Role: WindowRoleDesktop}); exStyle&win.WS_EX_TOOLWINDOW == 0 || exStyle&win.WS_EX_NOACTIVATE == 0 || exStyle&win.WS_EX_TOPMOST != 0 {
		t.Fatalf("desktop window exStyle = %#x, want toolwindow+noactivate without topmost", exStyle)
	}
	if exStyle := windowsWindowExStyle(WindowOptions{Role: WindowRoleDesktop, Topmost: true}); exStyle&win.WS_EX_TOPMOST == 0 {
		t.Fatalf("topmost desktop window exStyle missing WS_EX_TOPMOST: %#x", exStyle)
	}
	if !windowsWindowUsesSystemBackdrop(WindowOptions{Role: WindowRoleDesktop}) {
		t.Fatal("desktop windows must inherit the process Desktop Acrylic")
	}
	if style := windowsWindowStyle(WindowOptions{}); style&windowsWSSizeBox != 0 {
		t.Fatal("fixed windows must not become resizable")
	}
	style := windowsWindowStyle(WindowOptions{Resizable: true})
	if style&windowsWSSizeBox == 0 || style&uint32(win.WS_MAXIMIZEBOX) == 0 || style&uint32(win.WS_SYSMENU) == 0 {
		t.Fatal("Snap requires native resize and maximize styles")
	}
}

func TestWindows10AcrylicTintMatchesFlutterRunner(t *testing.T) {
	if got := windows10AcrylicTint(true); got != win10DarkAcrylicTint {
		t.Fatalf("dark tint = %#x, want %#x", got, win10DarkAcrylicTint)
	}
	if got := windows10AcrylicTint(false); got != win10LightAcrylicTint {
		t.Fatalf("light tint = %#x, want %#x", got, win10LightAcrylicTint)
	}
}
