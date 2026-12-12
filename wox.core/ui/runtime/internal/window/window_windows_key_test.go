//go:build windows

package window

import (
	"runtime"
	"syscall"
	"testing"

	"github.com/lxn/win"
)

func TestWindowsShortcutConsumesSpaceBeforeTextTranslation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ensureWindowClass(); err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(windowClassName)
	if err != nil {
		t.Fatal(err)
	}
	hwnd := win.CreateWindowEx(0, name, nil, win.WS_POPUP, 0, 0, 16, 16, 0, 0, win.GetModuleHandle(nil), nil)
	if hwnd == 0 {
		t.Fatal("failed to create hidden test window")
	}
	defer win.DestroyWindow(hwnd)
	w := &platformWindow{hwnd: hwnd}
	nativeWindows.Store(uintptr(hwnd), w)
	defer nativeWindows.Delete(uintptr(hwnd))
	for _, consumed := range []bool{true, false} {
		w.options.OnKey = func(KeyEvent) bool { return consumed }
		dispatchWindowsMessage(&win.MSG{HWnd: hwnd, Message: win.WM_KEYDOWN, WParam: win.VK_SPACE, LParam: 1})
		var character win.MSG
		gotText := win.PeekMessage(&character, hwnd, win.WM_CHAR, win.WM_CHAR, win.PM_REMOVE)
		if gotText == consumed || gotText && character.WParam != ' ' {
			t.Fatalf("consumed=%v, WM_CHAR present=%v, value=%d", consumed, gotText, character.WParam)
		}
	}
}

func TestWindowsKeyMapsPunctuationVirtualKeys(t *testing.T) {
	for _, expected := range []struct {
		vk  uintptr
		key Key
	}{
		{0x30, "0"},
		{0x60, "numpad0"},
		{0x69, "numpad9"},
		{vk: 0xBD, key: "-"},
		{vk: 0xBB, key: "="},
		{vk: 0xDB, key: "["},
		{vk: 0xDD, key: "]"},
		{vk: 0xDC, key: "\\"},
		{vk: 0xBA, key: ";"},
		{vk: 0xDE, key: "'"},
		{vk: 0xBC, key: ","},
		{vk: 0xBE, key: "."},
		{vk: 0xBF, key: "/"},
		{vk: 0xC0, key: "`"},
	} {
		if got := windowsKey(expected.vk); got != expected.key {
			t.Fatalf("windowsKey(%#x) = %q, want %q", expected.vk, got, expected.key)
		}
	}
}
