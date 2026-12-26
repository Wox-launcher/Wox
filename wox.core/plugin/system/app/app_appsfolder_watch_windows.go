package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"
	"wox/util"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	appsFolderChanged = win.WM_APP + 1
	appsFolderStop    = win.WM_APP + 2

	shcnrfShellLevel  = 0x0002
	shcnrfNewDelivery = 0x8000
	shcneRenameItem   = 0x00000001
	shcneCreate       = 0x00000002
	shcneDelete       = 0x00000004
	shcneMkdir        = 0x00000008
	shcneRmdir        = 0x00000010
	shcneUpdateDir    = 0x00001000
	shcneUpdateItem   = 0x00002000
	shcneRenameFolder = 0x00020000
)

var (
	appsFolderShell          = windows.NewLazySystemDLL("shell32.dll")
	shChangeNotifyRegister   = appsFolderShell.NewProc("SHChangeNotifyRegister")
	shChangeNotifyDeregister = appsFolderShell.NewProc("SHChangeNotifyDeregister")
	appsFolderListeners      = util.NewHashMap[win.HWND, chan<- struct{}]()
	appsFolderClass          = sync.OnceValue(func() *uint16 {
		name, _ := windows.UTF16PtrFromString("WoxAppsFolderWatcher")
		class := win.WNDCLASSEX{
			CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
			HInstance:     win.GetModuleHandle(nil),
			LpszClassName: name,
			LpfnWndProc:   windows.NewCallback(appsFolderWindowProc),
		}
		if win.RegisterClassEx(&class) == 0 {
			return nil
		}
		return name
	})
)

// Only invalidate the snapshot. Shell may combine events into one directory
// update, so individual notification payloads are neither needed nor retained.
func appsFolderWindowProc(hwnd win.HWND, message uint32, wParam, lParam uintptr) uintptr {
	if message != appsFolderChanged {
		return win.DefWindowProc(hwnd, message, wParam, lParam)
	}
	if changed, ok := appsFolderListeners.Load(hwnd); ok {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	return 0
}

// WatchExtraApps owns the Shell registration and its message-only window on
// one OS thread. Indexing stays off the message pump and the launcher UI.
func (a *WindowsRetriever) WatchExtraApps(ctx context.Context, changed chan<- struct{}) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// A reused Go thread may already belong to another COM apartment. Keep
	// that apartment intact and balance only our own successful initialization.
	if hr := win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED); hr >= 0 {
		defer win.CoUninitialize()
	} else if uint32(hr) != rpcEChangedMode {
		return fmt.Errorf("initialize AppsFolder watcher COM: %#x", uint32(hr))
	}

	name, _ := windows.UTF16PtrFromString("shell:AppsFolder")
	var pidl uintptr
	if hr := win.SHParseDisplayName(name, 0, &pidl, 0, nil); hr < 0 || pidl == 0 {
		return fmt.Errorf("resolve AppsFolder for notifications: %#x", uint32(hr))
	}
	defer win.CoTaskMemFree(pidl)

	class := appsFolderClass()
	if class == nil {
		return errors.New("register AppsFolder window class")
	}
	hwnd := win.CreateWindowEx(0, class, nil, 0, 0, 0, 0, 0, win.HWND_MESSAGE, 0, win.GetModuleHandle(nil), nil)
	if hwnd == 0 {
		return errors.New("create AppsFolder message window")
	}
	defer win.DestroyWindow(hwnd)
	appsFolderListeners.Store(hwnd, changed)
	defer appsFolderListeners.Delete(hwnd)

	// SHChangeNotifyEntry is scoped to the virtual AppsFolder namespace.
	entry := struct {
		pidl      uintptr
		recursive win.BOOL
	}{pidl, 1}
	const events = shcneRenameItem | shcneCreate | shcneDelete | shcneMkdir | shcneRmdir | shcneUpdateDir | shcneUpdateItem | shcneRenameFolder
	id, _, _ := shChangeNotifyRegister.Call(uintptr(hwnd), shcnrfShellLevel|shcnrfNewDelivery, events, appsFolderChanged, 1, uintptr(unsafe.Pointer(&entry)))
	if id == 0 {
		return errors.New("register AppsFolder Shell notifications")
	}
	defer shChangeNotifyDeregister.Call(id)

	stop := context.AfterFunc(ctx, func() { win.PostMessage(hwnd, appsFolderStop, 0, 0) })
	defer stop()
	var msg win.MSG
	for ctx.Err() == nil {
		result := win.GetMessage(&msg, 0, 0, 0)
		if result < 0 {
			return errors.New("read AppsFolder window message")
		}
		if result == 0 || (msg.HWnd == hwnd && msg.Message == appsFolderStop) {
			break
		}
		win.DispatchMessage(&msg)
	}
	return nil
}
