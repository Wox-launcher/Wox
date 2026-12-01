package window

import (
	"fmt"
	"runtime"
	"testing"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// TestHiddenWindowEnvironmentChange exercises notifications without mutating registry settings.
func TestHiddenWindowEnvironmentChange(t *testing.T) {
	err := Run(func() error {
		calls := 0
		w, err := Open(WindowOptions{Title: "Wox environment test", OnEnvironmentChanged: func() { calls++ }})
		if err != nil {
			return err
		}
		defer w.Close()
		win.SendMessage(w.native.hwnd, win.WM_SETTINGCHANGE, 0, 0)
		for _, setting := range []string{"intl", "Environment"} {
			name, err := windows.UTF16PtrFromString(setting)
			if err != nil {
				return err
			}
			win.SendMessage(w.native.hwnd, win.WM_SETTINGCHANGE, 0, uintptr(unsafe.Pointer(name)))
			runtime.KeepAlive(name)
			want := 0
			if setting == "Environment" {
				want = 1
			}
			if calls != want {
				return fmt.Errorf("after %s: got %d environment callbacks, want %d", setting, calls, want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
