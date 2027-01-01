//go:build windows

package window

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"wox/ui/runtime/internal/input"
	webviewruntime "wox/ui/runtime/internal/webview"
	"wox/util"
	"wox/util/browser"
	"wox/util/clipboard"
	"wox/util/ime"
	"wox/util/osvariant"
	"wox/util/screen"
	utilwindow "wox/util/window"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	windowClassName        = "WoxGoUIWindow"
	windowCommandMessage   = win.WM_APP + 1
	windowTextInputMessage = win.WM_APP + 2
	runtimeCallMessage     = win.WM_APP + 3
	// Fatal renderer failures destroy the HWND without invoking a user close policy.
	windowForceCloseMessage     = win.WM_APP + 4
	windowAnimationFrameMessage = win.WM_APP + 5
	// Must match kWoxFilePreviewBlurMessage in file_preview_windows.cpp.
	windowFilePreviewBlurMessage = win.WM_APP + 6
	windowBlurGuardDuration      = 300 * time.Millisecond
	// Keep the renderer warm for quick launcher toggles before accepting the measured cold-show penalty.
	windowsRendererTrimDelay = 30 * time.Second
	// Leave scratch storage warm for one-second widgets and caret blinks.
	windowsRendererIdleDelay = 2 * time.Second
	// A quick hide/show toggle keeps icon textures, shaped text, and D2D's glyph caches warm. Matching the
	// launcher's own 10s idle image trim keeps hidden memory unchanged once the window stays hidden.
	windowsRendererCacheClearDelay   = 10 * time.Second
	windowsForegroundRestoreDelay1   = 30 * time.Millisecond
	windowsForegroundRestoreDelay2   = 200 * time.Millisecond
	wsExNoRedirectionBitmap          = 0x00200000
	errorClassAlreadyExists          = syscall.Errno(1410)
	wmIMEStartComposition            = 0x010D
	wmIMEEndComposition              = 0x010E
	wmIMEComposition                 = 0x010F
	wmIMEChar                        = 0x0286
	wmGetObject                      = 0x003D
	gcsCompositionString             = 0x0008
	gcsResultString                  = 0x0800
	cfsCandidatePosition             = 0x0040
	unicodeNoCharacter               = 0xFFFF
	wmMouseHorizontalWheel           = 0x020E
	pointerScrollLine                = 40
	windowsMouseActivateNoActivate   = 3
	wdaExcludeFromCapture            = uintptr(0x00000011)
	dwmwaUseImmersiveDark            = 20
	dwmwaWindowCorner                = 33
	dwmwaVisibleFrameBorderThickness = 37
	dwmwaSystemBackdrop              = 38
	dwmWindowCornerRound             = 2
	// DWM_SYSTEMBACKDROP_TYPE starts with AUTO=0 and NONE=1; keep these material values aligned with the Windows SDK.
	dwmSystemBackdropNone    = 1
	dwmSystemBackdropMica    = 2
	dwmSystemBackdropAcrylic = 3
	dwmSystemBackdropMicaAlt = 4
	dwmSystemBackdropWox     = dwmSystemBackdropAcrylic
	wcaAccentPolicy          = 19
	accentBlurBehind         = 3
	accentAcrylicBlurBehind  = 4
	win10DarkAcrylicTint     = 0xCC202020
	win10LightAcrylicTint    = 0xCCF5F5F5
	windowsWSSizeBox         = uint32(0x00040000)
	windowsWMSizing          = uint32(0x0214)
	windowsWMNCActivate      = uint32(0x0086)
	windowsWMDisplayChange   = uint32(0x007E)
	windowsSPISetWorkArea    = uintptr(0x002F)
	windowsSizeMinimized     = 1
	windowsResizeGrip        = float32(10)
)

// windowsUIMessage is the Win32 message currently inside windowProcedure.
// Inline UI work does not re-enter that procedure, so a stall there still names the outer message.
var windowsUIMessage atomic.Uint32

func platformCursorPosition() (Point, bool) { return Point{}, false }

var (
	dwmFlush                             = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmFlush")
	registerWindowClassOnce              sync.Once
	registerWindowClassErr               error
	stickyChangedOnce                    sync.Once
	stickyChangedMessage                 uint32
	windowProcedureCallback              = syscall.NewCallback(windowProcedure)
	nativeWindows                        sync.Map
	setProcessDPIAwarenessContext        = syscall.NewLazyDLL("user32.dll").NewProc("SetProcessDpiAwarenessContext")
	setThreadDPIAwarenessContext         = syscall.NewLazyDLL("user32.dll").NewProc("SetThreadDpiAwarenessContext")
	setProcessDPIAware                   = syscall.NewLazyDLL("user32.dll").NewProc("SetProcessDPIAware")
	getCurrentInputMessageSource         = syscall.NewLazyDLL("user32.dll").NewProc("GetCurrentInputMessageSource")
	getUpdateRect                        = syscall.NewLazyDLL("user32.dll").NewProc("GetUpdateRect")
	getDPIForMonitor                     = syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor")
	immGetContext                        = syscall.NewLazyDLL("imm32.dll").NewProc("ImmGetContext")
	immReleaseContext                    = syscall.NewLazyDLL("imm32.dll").NewProc("ImmReleaseContext")
	immGetCompositionString              = syscall.NewLazyDLL("imm32.dll").NewProc("ImmGetCompositionStringW")
	immSetCandidateWindow                = syscall.NewLazyDLL("imm32.dll").NewProc("ImmSetCandidateWindow")
	dwmSetWindowAttribute                = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	dwmGetWindowAttribute                = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
	dwmExtendFrameIntoClientArea         = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmExtendFrameIntoClientArea")
	setWindowCompositionAttribute        = syscall.NewLazyDLL("user32.dll").NewProc("SetWindowCompositionAttribute")
	registerWindowMessageW               = syscall.NewLazyDLL("user32.dll").NewProc("RegisterWindowMessageW")
	isWindowProc                         = syscall.NewLazyDLL("user32.dll").NewProc("IsWindow")
	allowSetForegroundWindow             = syscall.NewLazyDLL("user32.dll").NewProc("AllowSetForegroundWindow")
	setWindowDisplayAffinity             = syscall.NewLazyDLL("user32.dll").NewProc("SetWindowDisplayAffinity")
	dpiAwarenessContextPerMonitorAwareV2 = ^uintptr(3)
	platformRuntime                      struct {
		sync.Mutex
		running           bool
		messageLoopActive bool
		taskOwned         bool
		uiThreadID        uint32
		callWindow        win.HWND
		windowCount       int
		runErr            error
		nextCallID        uintptr
		calls             map[uintptr]windowsRuntimeCall
	}
)

type windowsRuntimeCall struct {
	fn   func()
	done chan error
}

type windowCommandKind uint8

const (
	windowCommandShow windowCommandKind = iota
	windowCommandHide
	windowCommandSetBounds
	windowCommandSetPhysicalBounds
	windowCommandGetBounds
	windowCommandCenter
	windowCommandStartDragging
	windowCommandMinimize
	windowCommandSetHideOnBlur
	windowCommandSetTopmost
	windowCommandSetAppearance
	windowCommandSetWindowChrome
	windowCommandSetFontFamily
	windowCommandPickFile
	windowCommandSaveFile
	windowCommandSetPointerPassthrough
	windowCommandOpenExternalURL
	windowCommandWriteClipboardText
	windowCommandWriteClipboardImage
	windowCommandShowWebView
	windowCommandHideWebView
	windowCommandResetWebView
	windowCommandWebViewGoBack
	windowCommandWebViewGoForward
	windowCommandWebViewReload
	windowCommandWebViewOpenDevTools
	windowCommandWebViewOpenInBrowser
	windowCommandWebViewNavigationState
	windowCommandFocusWebView
	windowCommandShowNativeFilePreview
	windowCommandHideNativeFilePreview
	windowCommandSetNativeFilePreviewOcclusion
	windowCommandTrimRenderer
	windowCommandClearRendererCache
	windowCommandReleaseIdleResources
	windowCommandRestoreForeground
	windowCommandCheckForeground
	windowCommandCheckGuardedBlur
	windowCommandConfirmActivation
	windowCommandClose
)

type windowCommand struct {
	cornerRadius float32
	customChrome bool

	kind windowCommandKind
	// epoch ties delayed hidden-window cleanup to the hide that scheduled it.
	epoch                       FocusEpoch
	bounds                      Rect
	displayScale                float32
	size                        Size
	hideOnBlur                  bool
	topmost                     bool
	darkAppearance              bool
	fontFamily                  string
	fileDialog                  FileDialogOptions
	saveFile                    SaveFileOptions
	pointerPassthrough          bool
	externalURL                 string
	clipboardText               string
	clipboard                   *clipboard.PreparedImage
	webView                     WebViewContent
	webViewBounds               Rect
	nativeFilePath              string
	nativeFileOptions           NativeFilePreviewOptions
	nativeFileBounds            Rect
	nativeFileCornerRadius      float32
	nativeFilePreviewGeneration uint64
	foreground                  win.HWND
	reply                       chan windowCommandResult
}

type windowCommandResult struct {
	epoch      FocusEpoch
	bounds     Rect
	path       string
	navigation WebViewNavigationState
	err        error
}

type focusRuntime struct {
	epoch                 FocusEpoch
	visible               bool
	active                bool
	activationConfirmed   bool
	blurGuardUntil        time.Time
	blurGuardTimer        *time.Timer
	foregroundHook        win.HWINEVENTHOOK
	previousForeground    win.HWND
	restorePreviousOnHide bool
}

// platformWindow owns one Win32 window and its DirectComposition surface.
type platformWindow struct {
	// Only the owning message pump translates keys; native modal loops translate their own.
	queuedKey           *win.MSG
	accessoryParent     *platformWindow
	topAccessory        *platformWindow
	accessoryHeight     float32
	movingWithAccessory bool
	customCornerRadius  *float32
	customWindowChrome  bool
	cornerRegion        [3]int32
	inputMask           *SoftwareRenderer
	inputRegionHash     [32]byte
	inputRegionValid    bool

	options WindowOptions

	mu         sync.Mutex
	closedOnce sync.Once
	hwnd       win.HWND
	uiThreadID uint32
	pending    []windowCommand
	done       chan struct{}

	renderer                *nativeRenderer
	frameDisplayList        DisplayList
	rendererTrimTimer       *time.Timer
	rendererCacheClearTimer *time.Timer
	rendererIdleTimer       *time.Timer
	rendererIdleDeadline    time.Time
	// a11ySyncedHash is the content hash of the last tree pushed to the native UIA mirror. The
	// mirror is only filled while a client is attached or has asked for the root. Content is
	// compared instead of Generation because some publishers (the screenshot editor) reuse a
	// fixed Generation while the tree changes.
	a11ySyncedHash uint64
	a11ySynced     bool
	// a11yClosing is set (under mu) at the start of WM_DESTROY so UIA queries re-entering during
	// provider teardown cannot republish the snapshot and recreate native state for the dying HWND.
	a11yClosing             bool
	a11yPayloadBuf          []byte
	foregroundRestoreTimers [2]*time.Timer
	activationConfirmTimers [2]*time.Timer
	webView                 *webviewruntime.Controller
	nativeFilePreview       *windowsFilePreview
	// The preview's clip region is retained here because the overlay and the preview have
	// independent lifetimes: an overlay can be reported before any preview exists, and a preview
	// created or moved later must be able to reapply the last overlay without another call.
	// The scale is kept alongside so a display transition reapplies the same logical rectangle.
	nativeFilePreviewOcclusion      Rect
	nativeFilePreviewCornerRadius   float32
	nativeFilePreviewOcclusionScale float32
	nativeFilePreviewGeneration     uint64
	focus                           focusRuntime
	// nativeDialogActive keeps hide-on-blur from treating a Wox-owned file
	// picker as a real focus loss. IFileDialog is modal but not a child or
	// owned HWND, so isWithinFocusDomain cannot see it.
	nativeDialogActive bool
	// fileDragActive keeps hide-on-blur from dismissing the launcher while a
	// result file drag is in the OLE loop. After the drag, App decides hide
	// from PreventHideAfterDrag instead of this focus loss.
	fileDragActive bool
	darkAppearance bool
	scale          float32
	// suppressDPIBounds keeps explicit programmatic bounds from being replaced by
	// Windows' drag-oriented WM_DPICHANGED suggestion during SetWindowPos.
	suppressDPIBounds bool
	// UI-thread only. Each prepared surface has a unique request, even if a
	// cancelled expansion is followed by another one to the same pixel size.
	pendingExpansion *PixelSize
	expansionWaiting bool

	inputState         TextInputState
	pointerCursor      PointerCursor
	pointerPassthrough bool
	// webViewCursorKnown distinguishes an intentional CSS cursor:none from a cursor not reported yet.
	webViewCursor      win.HCURSOR
	webViewCursorKnown bool
	webViewPointerOver bool
	// webViewFocusPending keeps a programmatic page-focus request until Show creates the controller.
	webViewFocusPending bool
	// webViewActionHotkey is the configured Action Hotkey reserved while preview has keyboard focus.
	webViewActionHotkey   string
	inputHighSurrogate    uint16
	inputComposing        bool
	imeCompositionOpen    bool
	imeEscape             imeEscapeGuard
	pointerInside         bool
	pointerPosition       Point
	pointerScreen         Point
	pointerScreenKnown    bool
	damageHistory         bufferDamageHistory
	drawings              drawingHistory
	zeroSized             bool
	animationFramePending bool
	animationVsyncRunning bool
	animationTickPosted   bool
	// animationVsyncEpoch retires a wait loop that is still blocked inside DwmFlush when
	// stopAnimationFrames runs, so a replacement goroutine cannot coexist with it.
	animationVsyncEpoch uint64

	smallIcon win.HICON
	bigIcon   win.HICON
}

type candidateForm struct {
	Index        uint32
	Style        uint32
	CurrentPoint win.POINT
	Area         win.RECT
}

type windowsMargins struct {
	left   int32
	right  int32
	top    int32
	bottom int32
}

type windowsAccentPolicy struct {
	state         uint32
	flags         uint32
	gradientColor uint32
	animationID   uint32
}

type windowsCompositionAttributeData struct {
	attribute uint32
	data      uintptr
	size      uintptr
}

func (w *platformWindow) capturePNG(path string) error {
	w.mu.Lock()
	hwnd := w.hwnd
	w.mu.Unlock()
	if hwnd == 0 {
		return errors.New("woxui: Windows window is not initialized")
	}
	// A desktop crop at a hidden window's coordinates would capture an unrelated application.
	if !win.IsWindowVisible(hwnd) || win.IsIconic(hwnd) {
		return errors.New("woxui: cannot capture a hidden or minimized Windows window")
	}
	var nativeBounds win.RECT
	if !win.GetWindowRect(hwnd, &nativeBounds) {
		return errors.New("woxui: failed to read Windows capture bounds")
	}
	// GetWindowRect and desktop capture both use physical pixels. Copy only the
	// window region; copying every monitor makes frequent automation captures stall.
	desktop, err := CaptureWindowsDesktopRegion(image.Rect(
		int(nativeBounds.Left), int(nativeBounds.Top), int(nativeBounds.Right), int(nativeBounds.Bottom),
	))
	if err != nil {
		return err
	}
	defer desktop.Close()
	return writeWindowsCapturePNG(path, desktop.Image)
}

// platformRun owns the Win32 message pump on the caller's OS main thread.
func platformRun(start func() error) error { return runWindows(start, false) }

// RunTask keeps the dispatcher alive between selector, editor, and export.
func RunTask(task func() error) error {
	done := make(chan error, 1)
	err := runWindows(func() error {
		go func() {
			done <- task()
			_ = platformCall(func() { win.PostQuitMessage(0) })
		}()
		return nil
	}, true)
	if err != nil {
		return err
	}
	return <-done
}

func runWindows(start func() error, taskOwned bool) (runErr error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	enablePerMonitorDPIAwareness()

	platformRuntime.Lock()
	if platformRuntime.running {
		platformRuntime.Unlock()
		return errors.New("window runtime is already running")
	}
	platformRuntime.running = true
	platformRuntime.taskOwned = taskOwned
	platformRuntime.messageLoopActive = false
	platformRuntime.uiThreadID = win.GetCurrentThreadId()
	platformRuntime.callWindow = 0
	platformRuntime.windowCount = 0
	platformRuntime.runErr = nil
	platformRuntime.nextCallID = 0
	platformRuntime.calls = map[uintptr]windowsRuntimeCall{}
	platformRuntime.Unlock()
	defer func() {
		platformRuntime.Lock()
		if runErr == nil {
			runErr = platformRuntime.runErr
		}
		platformRuntime.running = false
		platformRuntime.messageLoopActive = false
		platformRuntime.uiThreadID = 0
		platformRuntime.callWindow = 0
		platformRuntime.windowCount = 0
		platformRuntime.runErr = nil
		pendingCalls := platformRuntime.calls
		platformRuntime.calls = nil
		platformRuntime.Unlock()
		for _, call := range pendingCalls {
			if call.done != nil {
				call.done <- errors.New("window runtime stopped before UI callback ran")
			}
		}
	}()

	// DoDragDrop requires OLE initialization in addition to the COM apartment.
	comResult := win.OleInitialize()
	if !win.SUCCEEDED(comResult) {
		return fmt.Errorf("initialize OLE failed with HRESULT 0x%08X", uint32(comResult))
	}
	defer win.OleUninitialize()

	if err := ensureWindowClass(); err != nil {
		return err
	}
	callWindow, err := createRuntimeCallWindow()
	if err != nil {
		return err
	}
	platformRuntime.Lock()
	platformRuntime.callWindow = callWindow
	platformRuntime.Unlock()
	defer win.DestroyWindow(callWindow)
	message := new(win.MSG)
	var messagePinner runtime.Pinner
	// DispatchMessageW can re-enter Go and grow the goroutine stack while User32 still holds MSG's address.
	// Pin the shared message so User32 never writes back through a stale stack pointer after the callback.
	messagePinner.Pin(message)
	defer messagePinner.Unpin()
	win.PeekMessage(message, 0, 0, 0, win.PM_NOREMOVE)
	if start == nil {
		return errors.New("window runtime start callback is nil")
	}
	if err := start(); err != nil {
		nativeWindows.Range(func(_, value any) bool {
			win.DestroyWindow(value.(*platformWindow).hwnd)
			return true
		})
		return err
	}

	platformRuntime.Lock()
	if platformRuntime.windowCount == 0 && !taskOwned {
		platformRuntime.Unlock()
		return nil
	}
	platformRuntime.messageLoopActive = true
	platformRuntime.Unlock()
	for {
		result := win.GetMessage(message, 0, 0, 0)
		if result == 0 {
			return nil
		}
		if result == -1 {
			return errors.New("GetMessage failed")
		}
		dispatchWindowsMessage(message)
	}
}

// Let Wox windows handle shortcuts before Windows turns queued key presses into text.
func dispatchWindowsMessage(message *win.MSG) {
	if message.Message == win.WM_KEYDOWN || message.Message == win.WM_SYSKEYDOWN {
		if value, ok := nativeWindows.Load(uintptr(message.HWnd)); ok {
			window := value.(*platformWindow)
			window.queuedKey = message
			win.DispatchMessage(message)
			window.queuedKey = nil
			return
		}
	}
	win.TranslateMessage(message)
	win.DispatchMessage(message)
}

func platformCall(fn func()) error {
	done := make(chan error, 1)
	queued, err := queuePlatformCall(fn, done)
	if err != nil || !queued {
		return err
	}
	return <-done
}

// platformPost always queues fn so COM callbacks can return before teardown starts.
func platformPost(fn func()) error {
	_, err := queuePlatformCall(fn, nil)
	return err
}

// queuePlatformCall only executes synchronous calls directly on the UI thread.
func queuePlatformCall(fn func(), done chan error) (bool, error) {
	platformRuntime.Lock()
	if !platformRuntime.running {
		platformRuntime.Unlock()
		return false, errors.New("window runtime is not running")
	}
	uiThreadID := platformRuntime.uiThreadID
	if done != nil && uiThreadID == win.GetCurrentThreadId() {
		platformRuntime.Unlock()
		fn()
		return false, nil
	}
	platformRuntime.nextCallID++
	callID := platformRuntime.nextCallID
	platformRuntime.calls[callID] = windowsRuntimeCall{fn: fn, done: done}
	callWindow := platformRuntime.callWindow
	platformRuntime.Unlock()

	// Window messages survive nested modal loops; thread messages can be removed
	// without dispatch and leave synchronous callers blocked forever.
	if callWindow == 0 || win.PostMessage(callWindow, runtimeCallMessage, callID, 0) == 0 {
		platformRuntime.Lock()
		delete(platformRuntime.calls, callID)
		platformRuntime.Unlock()
		return false, fmt.Errorf("post UI callback: %w", syscall.GetLastError())
	}
	return true, nil
}

// createRuntimeCallWindow creates a message-only window for cross-thread UI calls.
func createRuntimeCallWindow() (win.HWND, error) {
	className, err := syscall.UTF16PtrFromString(windowClassName)
	if err != nil {
		return 0, err
	}
	hwnd := win.CreateWindowEx(0, className, nil, 0, 0, 0, 0, 0, win.HWND_MESSAGE, 0, win.GetModuleHandle(nil), nil)
	if hwnd == 0 {
		return 0, fmt.Errorf("create runtime call window: %w", syscall.GetLastError())
	}
	return hwnd, nil
}

func runWindowsRuntimeCall(callID uintptr) {
	platformRuntime.Lock()
	call, ok := platformRuntime.calls[callID]
	if ok {
		delete(platformRuntime.calls, callID)
	}
	platformRuntime.Unlock()
	if !ok {
		return
	}
	call.fn()
	if call.done != nil {
		call.done <- nil
	}
}

// openPlatformWindow creates a hidden window on the runtime thread.
func openPlatformWindow(options WindowOptions) (*platformWindow, error) {
	platformRuntime.Lock()
	running := platformRuntime.running
	uiThreadID := platformRuntime.uiThreadID
	platformRuntime.Unlock()
	if !running || uiThreadID != win.GetCurrentThreadId() {
		return nil, errors.New("windows must be opened from the Run callback")
	}

	window := &platformWindow{
		options:        options,
		uiThreadID:     uiThreadID,
		done:           make(chan struct{}),
		darkAppearance: DefaultAppearanceIsDark(),
	}
	var pointerScreen win.POINT
	if win.GetCursorPos(&pointerScreen) {
		window.pointerScreen = Point{X: float32(pointerScreen.X), Y: float32(pointerScreen.Y)}
		window.pointerScreenKnown = true
	}
	if err := window.createNativeWindow(); err != nil {
		close(window.done)
		return nil, err
	}
	return window, nil
}

func (w *platformWindow) show() (FocusEpoch, error) {
	result := w.call(windowCommand{kind: windowCommandShow})
	return result.epoch, result.err
}

func (w *platformWindow) hide() error {
	return w.call(windowCommand{kind: windowCommandHide}).err
}

func (w *platformWindow) setBounds(bounds Rect) error {
	return w.call(windowCommand{kind: windowCommandSetBounds, bounds: bounds}).err
}

func (w *platformWindow) setMinSize(size Size) error {
	return platformCall(func() { w.options.MinSize = size })
}

func (w *platformWindow) setBoundsOnDisplay(bounds Rect, display screen.Display) error {
	return w.call(windowCommand{kind: windowCommandSetBounds, bounds: bounds, displayScale: float32(display.Scale)}).err
}

// boundsDisplay uses the actual native monitor for resizes instead of ambiguous logical coordinates.
func (w *platformWindow) boundsDisplay(bounds Rect, current bool, displays []screen.Display) (screen.Display, error) {
	if !current {
		return windowsDisplayForLogicalBounds(bounds, displays), nil
	}
	w.mu.Lock()
	hwnd := w.hwnd
	w.mu.Unlock()
	if hwnd == 0 {
		return screen.Display{}, errors.New("window is not initialized")
	}
	monitor := win.MonitorFromWindow(hwnd, win.MONITOR_DEFAULTTONEAREST)
	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if monitor == 0 || !win.GetMonitorInfo(monitor, &info) {
		return screen.Display{}, errors.New("failed to resolve window monitor")
	}
	pixels := screen.Rect{X: int(info.RcMonitor.Left), Y: int(info.RcMonitor.Top), Width: int(info.RcMonitor.Right - info.RcMonitor.Left), Height: int(info.RcMonitor.Bottom - info.RcMonitor.Top)}
	for _, display := range displays {
		if display.PixelBounds == pixels {
			return display, nil
		}
	}
	return screen.Display{}, errors.New("window monitor missing from display snapshot")
}

func (w *platformWindow) setPhysicalBounds(bounds Rect) error {
	return w.call(windowCommand{kind: windowCommandSetPhysicalBounds, bounds: bounds}).err
}

// SetPhysicalBounds positions a Windows-only pixel-coordinate surface such as the screenshot overlay.
func (w *Window) SetPhysicalBounds(bounds Rect) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return errors.New("window bounds must have a positive size")
	}
	return w.native.setPhysicalBounds(bounds)
}

func (w *platformWindow) bounds() (Rect, error) {
	result := w.call(windowCommand{kind: windowCommandGetBounds})
	return result.bounds, result.err
}

func (w *platformWindow) center(size Size) error {
	return w.call(windowCommand{kind: windowCommandCenter, size: size}).err
}

func (w *platformWindow) startDragging() error {
	return w.call(windowCommand{kind: windowCommandStartDragging}).err
}

func (w *platformWindow) minimize() error {
	return w.call(windowCommand{kind: windowCommandMinimize}).err
}

func (w *platformWindow) setHideOnBlur(enabled bool) error {
	return w.call(windowCommand{kind: windowCommandSetHideOnBlur, hideOnBlur: enabled}).err
}

func (w *platformWindow) setTopmost(enabled bool) error {
	return w.call(windowCommand{kind: windowCommandSetTopmost, topmost: enabled}).err
}

func (w *platformWindow) focusReadyForBlur() bool {
	return w.focus.visible && w.focus.activationConfirmed && !time.Now().Before(w.focus.blurGuardUntil)
}

func (w *platformWindow) setAppearance(isDark bool) error {
	return w.call(windowCommand{kind: windowCommandSetAppearance, darkAppearance: isDark}).err
}

func (w *platformWindow) setFontFamily(family string) error {
	return w.call(windowCommand{kind: windowCommandSetFontFamily, fontFamily: family}).err
}

func (w *platformWindow) pickFile(options FileDialogOptions) (string, error) {
	result := w.call(windowCommand{kind: windowCommandPickFile, fileDialog: options})
	return result.path, result.err
}

func (w *platformWindow) saveFile(options SaveFileOptions) (string, error) {
	result := w.call(windowCommand{kind: windowCommandSaveFile, saveFile: options})
	return result.path, result.err
}

func (w *platformWindow) setPointerPassthrough(enabled bool) error {
	return w.call(windowCommand{kind: windowCommandSetPointerPassthrough, pointerPassthrough: enabled}).err
}

func (w *platformWindow) openExternalURL(rawURL string) error {
	return w.call(windowCommand{kind: windowCommandOpenExternalURL, externalURL: rawURL}).err
}

func (w *platformWindow) showNativeFilePreview(path string, bounds Rect, cornerRadius float32, generation uint64, options NativeFilePreviewOptions) error {
	return w.call(windowCommand{kind: windowCommandShowNativeFilePreview, nativeFilePath: path, nativeFileOptions: options, nativeFileBounds: bounds, nativeFileCornerRadius: cornerRadius, nativeFilePreviewGeneration: generation}).err
}

func (w *platformWindow) hideNativeFilePreview(generation uint64) error {
	return w.call(windowCommand{kind: windowCommandHideNativeFilePreview, nativeFilePreviewGeneration: generation}).err
}

func (w *platformWindow) writeClipboardText(text string) error {
	return w.call(windowCommand{kind: windowCommandWriteClipboardText, clipboardText: text}).err
}

func (w *platformWindow) writeClipboardImage(image *clipboard.PreparedImage) error {
	return w.call(windowCommand{kind: windowCommandWriteClipboardImage, clipboard: image}).err
}

func (w *platformWindow) invalidate() error {
	w.mu.Lock()
	hwnd := w.hwnd
	w.mu.Unlock()
	if hwnd == 0 {
		return errors.New("window is closed")
	}
	if !win.InvalidateRect(hwnd, nil, false) {
		return errors.New("failed to invalidate window")
	}
	return nil
}

func (w *platformWindow) invalidateRect(rect Rect) error {
	w.mu.Lock()
	hwnd := w.hwnd
	scale := w.scale
	w.mu.Unlock()
	if hwnd == 0 {
		return errors.New("window is closed")
	}
	if scale <= 0 {
		scale = 1
	}
	damage := win.RECT{
		Left: int32(math.Floor(float64(rect.X * scale))), Top: int32(math.Floor(float64(rect.Y * scale))),
		Right: int32(math.Ceil(float64((rect.X + rect.Width) * scale))), Bottom: int32(math.Ceil(float64((rect.Y + rect.Height) * scale))),
	}
	if damage.Right <= damage.Left || damage.Bottom <= damage.Top {
		return w.invalidate()
	}
	if !win.InvalidateRect(hwnd, &damage, false) {
		return errors.New("failed to invalidate window rectangle")
	}
	return nil
}

func (w *platformWindow) displayListDamageCullingEnabled() bool {
	return w.webView == nil || !w.webView.Visible()
}

// requestAnimationFrame waits for DWM vsync instead of immediately invalidating the HWND.
func (w *platformWindow) requestAnimationFrame() error {
	w.mu.Lock()
	if w.hwnd == 0 || !w.focus.visible {
		w.mu.Unlock()
		return errors.New("window is closed")
	}
	w.animationFramePending = true
	if w.animationVsyncRunning {
		w.mu.Unlock()
		return nil
	}
	w.animationVsyncRunning = true
	hwnd := w.hwnd
	epoch := w.animationVsyncEpoch
	w.mu.Unlock()
	go w.runWindowsAnimationVsync(hwnd, epoch)
	return nil
}

// stopAnimationFrames cancels the DWM wait loop started by requestAnimationFrame.
// Bumping the epoch is what actually retires the loop: clearing the running flag alone
// would let the next requestAnimationFrame start a second waiter while the first is
// still parked in DwmFlush, and both would then keep invalidating.
func (w *platformWindow) stopAnimationFrames() error {
	w.mu.Lock()
	w.animationFramePending = false
	w.animationVsyncRunning = false
	w.animationTickPosted = false
	w.animationVsyncEpoch++
	w.mu.Unlock()
	return nil
}

// runWindowsAnimationVsync waits for DWM composition instead of invalidating immediately.
// Present1(1, 0) returns at once when DXGI reports OCCLUDED, so a bare invalidate() would spin.
func (w *platformWindow) runWindowsAnimationVsync(hwnd win.HWND, epoch uint64) {
	for {
		if dwmFlush.Find() == nil {
			result, _, _ := dwmFlush.Call()
			if int32(result) < 0 {
				time.Sleep(16 * time.Millisecond)
			}
		} else {
			time.Sleep(16 * time.Millisecond)
		}
		w.mu.Lock()
		// A stale epoch means a replacement waiter now owns the shared flags, so this
		// retired loop must exit without clearing them.
		if w.animationVsyncEpoch != epoch {
			w.mu.Unlock()
			return
		}
		if w.hwnd != hwnd {
			w.animationFramePending = false
			w.animationVsyncRunning = false
			w.animationTickPosted = false
			w.mu.Unlock()
			return
		}
		if !w.animationFramePending && !w.animationTickPosted {
			w.animationVsyncRunning = false
			w.mu.Unlock()
			return
		}
		postTick := w.animationFramePending && !w.animationTickPosted
		if postTick {
			w.animationTickPosted = true
		}
		w.mu.Unlock()
		if postTick {
			if win.PostMessage(hwnd, windowAnimationFrameMessage, uintptr(epoch), 0) == 0 {
				w.mu.Lock()
				if w.animationVsyncEpoch == epoch {
					w.animationTickPosted = false
				}
				w.mu.Unlock()
			}
		}
	}
}

// Consuming animationFramePending on the UI thread after checking visibility and non-empty
// client area prevents Win32 from silently dropping InvalidateRect during showNative (before
// ShowWindow) or while clipped to zero height.
func (w *platformWindow) handleAnimationFrameTick(hwnd win.HWND, epoch uint64) {
	w.mu.Lock()
	if w.animationVsyncEpoch != epoch {
		w.mu.Unlock()
		return
	}
	w.animationTickPosted = false
	if !w.animationFramePending || !w.focus.visible || w.hwnd != hwnd {
		w.mu.Unlock()
		return
	}
	var client win.RECT
	if !win.IsWindowVisible(hwnd) || win.IsIconic(hwnd) || !win.GetClientRect(hwnd, &client) || client.Right <= client.Left || client.Bottom <= client.Top {
		w.mu.Unlock()
		return
	}
	w.animationFramePending = false
	w.mu.Unlock()
	win.InvalidateRect(hwnd, nil, false)
}

// setTextInputState stores logical editor geometry for the next native IME interaction.
func (w *platformWindow) setTextInputState(state TextInputState) error {
	w.mu.Lock()
	if w.hwnd == 0 {
		w.mu.Unlock()
		return errors.New("window is closed")
	}
	w.inputState = state
	hwnd := w.hwnd
	w.mu.Unlock()
	if win.PostMessage(hwnd, windowTextInputMessage, 0, 0) == 0 {
		return errors.New("failed to post text input state")
	}
	return nil
}

func (w *platformWindow) setPointerCursor(cursor PointerCursor) error {
	w.mu.Lock()
	if w.hwnd == 0 {
		w.mu.Unlock()
		return errors.New("window is closed")
	}
	w.pointerCursor = cursor
	hwnd := w.hwnd
	w.mu.Unlock()
	win.SetCursor(windowsPointerCursor(hwnd, cursor))
	return nil
}

func windowsPointerCursor(hwnd win.HWND, cursor PointerCursor) win.HCURSOR {
	switch cursor {
	case PointerCursorGrab, PointerCursorZoomIn:
		return windowsCustomCursor(hwnd, cursor)
	case PointerCursorText:
		return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_IBEAM))
	case PointerCursorMove:
		return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_SIZEALL))
	case PointerCursorCrosshair:
		return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_CROSS))
	case PointerCursorResizeHorizontal:
		return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_SIZEWE))
	case PointerCursorResizeVertical:
		return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_SIZENS))
	case PointerCursorResizeNWSE:
		return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_SIZENWSE))
	case PointerCursorResizeNESW:
		return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_SIZENESW))
	case PointerCursorHand:
		return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_HAND))
	case PointerCursorHidden:
		return 0
	}
	return win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW))
}

// measureText stays on the UI thread because the renderer is destroyed with its HWND.
func (w *platformWindow) measureText(text string, style TextStyle, carets []float32) (TextMetrics, error) {
	if win.GetCurrentThreadId() != w.uiThreadID {
		// ponytail: Route this through the command queue only when background layout exists.
		return TextMetrics{}, errors.New("text measurement must run on the Windows UI thread")
	}
	if w.renderer == nil {
		return TextMetrics{}, errors.New("window is closed")
	}
	return w.renderer.measureText(text, style, carets)
}

func (w *platformWindow) close() error {
	return w.call(windowCommand{kind: windowCommandClose}).err
}

// windowsWindowStyle opts into the native resize and maximize styles needed for Snap.
func windowsWindowStyle(options WindowOptions) uint32 {
	if options.Role == WindowRoleDesktop {
		return uint32(win.WS_POPUP)
	}
	style := uint32(win.WS_POPUP)
	if options.Resizable {
		style |= windowsWSSizeBox | uint32(win.WS_MAXIMIZEBOX) | uint32(win.WS_SYSMENU)
	}
	return style
}

// windowsWindowExStyle keeps application discovery independent of activation and z-order options.
func windowsWindowExStyle(options WindowOptions) uint32 {
	exStyle := uint32(win.WS_EX_TOOLWINDOW | wsExNoRedirectionBitmap)
	if options.Role == WindowRoleApplication {
		exStyle = uint32(win.WS_EX_APPWINDOW | wsExNoRedirectionBitmap)
	}
	if options.Topmost || options.Role == WindowRoleScreenshot {
		exStyle |= win.WS_EX_TOPMOST
	}
	if options.Nonactivating || options.Role == WindowRoleDesktop {
		exStyle |= win.WS_EX_NOACTIVATE
	}
	return exStyle
}

// createNativeWindow publishes the HWND only after CreateWindowEx has completed its synchronous messages.
func (w *platformWindow) createNativeWindow() error {
	instance := win.GetModuleHandle(nil)
	className, err := syscall.UTF16PtrFromString(windowClassName)
	if err != nil {
		return err
	}
	title, err := syscall.UTF16PtrFromString(w.options.Title)
	if err != nil {
		return err
	}

	scale := primaryDisplayScale()
	width := logicalToPhysical(w.options.Size.Width, scale)
	height := logicalToPhysical(w.options.Size.Height, scale)
	x := (win.GetSystemMetrics(win.SM_CXSCREEN) - int32(width)) / 2
	y := (win.GetSystemMetrics(win.SM_CYSCREEN) - int32(height)) / 3
	exStyle := windowsWindowExStyle(w.options)
	style := windowsWindowStyle(w.options)
	hwnd := win.CreateWindowEx(
		exStyle,
		className,
		title,
		style,
		x,
		y,
		int32(width),
		int32(height),
		0,
		0,
		instance,
		nil,
	)
	if hwnd == 0 {
		return fmt.Errorf("create native window failed: %w", syscall.GetLastError())
	}
	win.DragAcceptFiles(hwnd, true)
	w.mu.Lock()
	w.hwnd = hwnd
	w.mu.Unlock()
	if resolved := w.currentNativeScale(hwnd); resolved > 0 {
		scale = resolved
	} else {
		dpi := win.GetDpiForWindow(hwnd)
		scale = windowsWindowScale(w.options.Role, dpi)
	}
	w.scale = scale
	var client win.RECT
	if !win.GetClientRect(hwnd, &client) {
		win.DestroyWindow(hwnd)
		w.mu.Lock()
		w.hwnd = 0
		w.mu.Unlock()
		return errors.New("get initial client size failed")
	}
	// Screenshot windows never host WebView or other embedded native surfaces, so their virtual-
	// desktop-sized renderer does not need the second double-buffered composition swap chain.
	enableEmbeddedSurfaceOverlay := windowsRendererNeedsEmbeddedSurfaceOverlay(w.options.Role) && !w.options.Nonactivating
	renderer, err := newNativeRenderer(uintptr(hwnd), int(client.Right-client.Left), int(client.Bottom-client.Top), enableEmbeddedSurfaceOverlay, w.options.AsyncHeightExpansion)
	if err != nil {
		win.DestroyWindow(hwnd)
		w.mu.Lock()
		w.hwnd = 0
		w.mu.Unlock()
		return err
	}
	w.renderer = renderer
	w.applyBackdrop()
	if w.options.Transparent {
		w.setCornerAttributes(true)
	}
	if w.options.ExcludeFromCapture {
		applyWindowsExcludeFromCapture(hwnd)
	}
	nativeWindows.Store(uintptr(hwnd), w)
	platformRuntime.Lock()
	platformRuntime.windowCount++
	platformRuntime.Unlock()
	w.applyWindowIcon()
	win.InvalidateRect(hwnd, nil, false)
	// Open returns a hidden window. Precreated plugin windows may never be shown,
	// so waiting for a Show/Hide cycle would pin the shared graphics device forever.
	w.scheduleRendererTrim()
	return nil
}

func windowsRendererNeedsEmbeddedSurfaceOverlay(role WindowRole) bool {
	return role != WindowRoleScreenshot
}

// applyWindowsExcludeFromCapture keeps transient overlays out of DXGI and GDI captures
// without falling back to WDA_MONITOR, which would render a black rectangle.
func applyWindowsExcludeFromCapture(hwnd win.HWND) bool {
	if hwnd == 0 || setWindowDisplayAffinity.Find() != nil {
		return false
	}
	result, _, _ := setWindowDisplayAffinity.Call(uintptr(hwnd), wdaExcludeFromCapture)
	return result != 0
}

// Screenshot and explicitly transparent windows do not need a system backdrop.
// More importantly, DWM can expose that backdrop for one refresh while the first swap-chain frame
// is still being composed, which appears as a full-screen gray flash when capture starts.
// Nonactivating is not part of this decision: tooltips and other overlays keep
// Desktop Acrylic the same way macOS keeps NSVisualEffectView on non-key windows.
func windowsWindowUsesSystemBackdrop(options WindowOptions) bool {
	return options.Role != WindowRoleScreenshot && !options.Transparent
}

func nativeWindowMaterialAvailable() bool {
	return true
}

// windowsPhysicalMinSize converts a logical MinSize to the physical tracking size Windows expects.
func windowsPhysicalMinSize(min Size, scale float32) (width, height int32) {
	if scale <= 0 {
		scale = 1
	}
	if min.Width > 0 {
		width = int32(logicalToPhysical(min.Width, scale))
	}
	if min.Height > 0 {
		height = int32(logicalToPhysical(min.Height, scale))
	}
	return width, height
}

// applyWindowsMinTrackSize raises the system tracking floor so live resize cannot go below MinSize.
func applyWindowsMinTrackSize(info *win.MINMAXINFO, minWidth, minHeight int32) {
	if info == nil {
		return
	}
	if minWidth > info.PtMinTrackSize.X {
		info.PtMinTrackSize.X = minWidth
	}
	if minHeight > info.PtMinTrackSize.Y {
		info.PtMinTrackSize.Y = minHeight
	}
}

// constrainWindowsMinSize keeps the dragged edge from shrinking past the physical minimum.
func constrainWindowsMinSize(edge uintptr, bounds *win.RECT, minWidth, minHeight int32) {
	if bounds == nil {
		return
	}
	width := bounds.Right - bounds.Left
	height := bounds.Bottom - bounds.Top
	if minWidth > 0 && width < minWidth {
		// WMSZ_LEFT / WMSZ_TOPLEFT / WMSZ_BOTTOMLEFT keep the right edge fixed.
		if edge == 1 || edge == 4 || edge == 7 {
			bounds.Left = bounds.Right - minWidth
		} else {
			bounds.Right = bounds.Left + minWidth
		}
	}
	if minHeight > 0 && height < minHeight {
		// WMSZ_TOP / WMSZ_TOPLEFT / WMSZ_TOPRIGHT keep the bottom edge fixed.
		if edge == 3 || edge == 4 || edge == 5 {
			bounds.Top = bounds.Bottom - minHeight
		} else {
			bounds.Bottom = bounds.Top + minHeight
		}
	}
}

// constrainWindowsAspectRatio adjusts the dragged edge while preserving the requested window ratio.
func constrainWindowsAspectRatio(edge uintptr, bounds *win.RECT, ratio float32) {
	if bounds == nil || ratio <= 0 {
		return
	}
	width := bounds.Right - bounds.Left
	height := bounds.Bottom - bounds.Top
	if width <= 0 || height <= 0 {
		return
	}
	if edge == 3 || edge == 6 {
		targetWidth := int32(math.Round(float64(float32(height) * ratio)))
		delta := targetWidth - width
		bounds.Left -= delta / 2
		bounds.Right += delta - delta/2
		return
	}
	targetHeight := int32(math.Round(float64(float32(width) / ratio)))
	if edge == 3 || edge == 4 || edge == 5 {
		bounds.Top = bounds.Bottom - targetHeight
	} else {
		bounds.Bottom = bounds.Top + targetHeight
	}
}

// windowsResizeHitTest exposes native resize edges for frameless resizable windows.
func windowsResizeHitTest(position win.POINT, bounds win.RECT, grip int32) uintptr {
	left := position.X <= grip
	right := position.X >= bounds.Right-grip
	top := position.Y <= grip
	bottom := position.Y >= bounds.Bottom-grip
	switch {
	case top && left:
		return win.HTTOPLEFT
	case top && right:
		return win.HTTOPRIGHT
	case bottom && left:
		return win.HTBOTTOMLEFT
	case bottom && right:
		return win.HTBOTTOMRIGHT
	case left:
		return win.HTLEFT
	case right:
		return win.HTRIGHT
	case top:
		return win.HTTOP
	case bottom:
		return win.HTBOTTOM
	default:
		return win.HTCLIENT
	}
}

// applyWindowsBackdrop is the Windows implementation of the process default
// material. Authored app chrome disables native blur and uses transparent composition.
func applyWindowsBackdrop(hwnd win.HWND, isDark bool) {
	dark := int32(0)
	if isDark {
		dark = 1
	}
	if dwmSetWindowAttribute.Find() == nil {
		_, _, _ = dwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaUseImmersiveDark, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
	}
	if osvariant.GetCurrentPlatformVariant() == "win11" {
		applyWindows11Backdrop(hwnd)
		return
	}
	applyWindowsAccentBackdrop(hwnd, isDark)
}

func windowsUsesAccentBackdrop(platformVariant string) bool {
	return platformVariant != "win11"
}

func applyWindows11Backdrop(hwnd win.HWND) {
	corner := int32(dwmWindowCornerRound)
	backdrop := int32(dwmSystemBackdropWox)
	// Desktop Acrylic needs the frame extended into the client; Mica is a
	// wallpaper-derived opaque material and would hide the desktop behind Wox.
	margins := windowsMargins{left: -1, right: -1, top: -1, bottom: -1}
	if dwmExtendFrameIntoClientArea.Find() == nil {
		_, _, _ = dwmExtendFrameIntoClientArea.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&margins)))
	}
	if dwmSetWindowAttribute.Find() == nil {
		_, _, _ = dwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaWindowCorner, uintptr(unsafe.Pointer(&corner)), unsafe.Sizeof(corner))
		_, _, _ = dwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaSystemBackdrop, uintptr(unsafe.Pointer(&backdrop)), unsafe.Sizeof(backdrop))
	}
	windowsForceActiveBackdrop(hwnd)
}

// windowsForceActiveBackdrop keeps Desktop Acrylic on the live material.
// Notifications never become the foreground window, and ordinary windows
// otherwise switch to an opaque inactive tint as soon as they blur.
func windowsForceActiveBackdrop(hwnd win.HWND) {
	if hwnd == 0 {
		return
	}
	win.SendMessage(hwnd, windowsWMNCActivate, 1, 0)
}

func applyWindowsAccentBackdrop(hwnd win.HWND, isDark bool) {
	if tryApplyWindowsAccent(hwnd, accentAcrylicBlurBehind, windows10AcrylicTint(isDark), 2) ||
		tryApplyWindowsAccent(hwnd, accentBlurBehind, windows10AcrylicTint(isDark), 0) {
		margins := windowsMargins{left: -1, right: -1, top: -1, bottom: -1}
		if dwmExtendFrameIntoClientArea.Find() == nil {
			_, _, _ = dwmExtendFrameIntoClientArea.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&margins)))
		}
	}
}

func windows10AcrylicTint(isDark bool) uint32 {
	if isDark {
		return win10DarkAcrylicTint
	}
	return win10LightAcrylicTint
}

func tryApplyWindowsAccent(hwnd win.HWND, state, gradientColor, flags uint32) bool {
	if setWindowCompositionAttribute.Find() != nil {
		return false
	}
	policy := windowsAccentPolicy{state: state, flags: flags, gradientColor: gradientColor}
	data := windowsCompositionAttributeData{attribute: wcaAccentPolicy, data: uintptr(unsafe.Pointer(&policy)), size: unsafe.Sizeof(policy)}
	result, _, _ := setWindowCompositionAttribute.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&data)))
	return result != 0
}

// enablePerMonitorDPIAwareness keeps native sizes in physical pixels while the public API stays logical.
func enablePerMonitorDPIAwareness() {
	processAware := false
	if setProcessDPIAwarenessContext.Find() == nil {
		result, _, _ := setProcessDPIAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2)
		processAware = result != 0
	}
	if !processAware && setProcessDPIAware.Find() == nil {
		_, _, _ = setProcessDPIAware.Call()
	}
	if setThreadDPIAwarenessContext.Find() == nil {
		_, _, _ = setThreadDPIAwarenessContext.Call(dpiAwarenessContextPerMonitorAwareV2)
	}
}

// primaryDisplayScale returns the initial scale before the window has an HWND.
func primaryDisplayScale() float32 {
	dc := win.GetDC(0)
	if dc == 0 {
		return 1
	}
	dpi := win.GetDeviceCaps(dc, win.LOGPIXELSX)
	win.ReleaseDC(0, dc)
	if dpi <= 0 {
		return 1
	}
	return float32(dpi) / 96
}

// windowsWindowScale keeps virtual-desktop screenshot coordinates pixel-exact across monitors.
func windowsWindowScale(role WindowRole, dpi uint32) float32 {
	if role == WindowRoleScreenshot {
		return 1
	}
	if dpi == 0 {
		return 1
	}
	return float32(dpi) / 96
}

func logicalToPhysical(value, scale float32) int {
	return max(1, int(value*scale+0.5))
}

func windowsResizeNeedsPreparedFrame(currentWidth, currentHeight, width, height int) bool {
	return width >= currentWidth && height >= currentHeight && (width > currentWidth || height > currentHeight)
}

// windowsSuggestedDPIBounds validates the rectangle supplied by WM_DPICHANGED.
func windowsSuggestedDPIBounds(parameter uintptr) (win.RECT, bool) {
	if parameter == 0 {
		return win.RECT{}, false
	}
	bounds := *(*win.RECT)(unsafe.Pointer(parameter))
	return bounds, bounds.Right > bounds.Left && bounds.Bottom > bounds.Top
}

// windowsScaledRectForDisplayChange rescales a window's physical rectangle when the active
// monitor's DPI changes without a usable WM_DPICHANGED suggestion (e.g. RDP reconnect).
func windowsScaledRectForDisplayChange(current win.RECT, oldScale, newScale float32) (win.RECT, bool) {
	if oldScale <= 0 || newScale <= 0 || math.Abs(float64(newScale-oldScale)) < 1e-4 {
		return current, false
	}
	width := current.Right - current.Left
	height := current.Bottom - current.Top
	if width <= 0 || height <= 0 {
		return current, false
	}
	logicalW := float32(width) / oldScale
	logicalH := float32(height) / oldScale
	newW := int32(logicalToPhysical(logicalW, newScale))
	newH := int32(logicalToPhysical(logicalH, newScale))
	return win.RECT{
		Left:   current.Left,
		Top:    current.Top,
		Right:  current.Left + newW,
		Bottom: current.Top + newH,
	}, true
}

// finishWindowResize avoids rebuilding a frame that was already prepared at the target size.
func finishWindowResize(hwnd win.HWND, prepared bool) {
	if prepared {
		win.RedrawWindow(hwnd, nil, 0, win.RDW_VALIDATE|win.RDW_NOINTERNALPAINT)
		return
	}
	win.RedrawWindow(hwnd, nil, 0, win.RDW_INVALIDATE|win.RDW_UPDATENOW)
}

// prepareWindowForResize keeps interactive sizing and moves synchronous.
func (w *platformWindow) prepareWindowForResize(width, height int) bool {
	if !w.presentResizeFrame(width, height) {
		return false
	}
	if dwmFlush.Find() == nil {
		_, _, _ = dwmFlush.Call()
	}
	return true
}

// presentResizeFrame presents the target-size frame while the old HWND still clips it.
func (w *platformWindow) presentResizeFrame(width, height int) bool {
	if !w.focus.visible || w.renderer == nil || w.renderer.handle == nil || width <= 0 || height <= 0 {
		return false
	}
	var client win.RECT
	if !win.GetClientRect(w.hwnd, &client) {
		return false
	}
	currentWidth := int(client.Right - client.Left)
	currentHeight := int(client.Bottom - client.Top)
	// Wox uses a borderless WS_POPUP, so its window and client sizes are identical.
	// Preparing a smaller dimension would expose the backdrop before the HWND catches up.
	if !windowsResizeNeedsPreparedFrame(currentWidth, currentHeight, width, height) {
		return false
	}
	w.damageHistory.reset()
	if err := w.renderer.resize(width, height); err != nil {
		if !isRecoverableRendererError(err) {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("prepare Windows window resize failed; using normal resize: %s", err.Error()))
			return false
		}
		if err = w.recoverWindowsRenderer(err); err != nil {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("prepare Windows window resize failed; using normal resize: %s", err.Error()))
			return false
		}
	}
	scale := w.scale
	if scale <= 0 {
		scale = 1
	}
	displayList := w.buildWindowsDisplayList(PixelSize{Width: width, Height: height}, scale, Rect{})
	err := w.renderWindowsDisplayList(displayList, scale, Rect{})
	if isRecoverableRendererError(err) {
		if err = w.recoverWindowsRenderer(err); err == nil {
			displayList = w.buildWindowsDisplayList(PixelSize{Width: width, Height: height}, scale, Rect{})
			err = w.renderWindowsDisplayList(displayList, scale, Rect{})
		}
	}
	if err != nil {
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("prepare Windows window resize failed; using normal resize: %s", err.Error()))
		return false
	}
	if w.options.frameMetrics != nil {
		w.options.frameMetrics.markPreparedWindowResize(displayList.frameID)
	}
	return true
}

// deferHeightExpansion only handles a stationary, same-DPI window. Moves and
// upward growth need position and content to change together.
func (w *platformWindow) deferHeightExpansion(x, y, width, height int32) bool {
	var current win.RECT
	if !w.focus.visible || win.IsIconic(w.hwnd) || !win.GetWindowRect(w.hwnd, &current) ||
		current.Left != x || current.Top != y || current.Right-x != width || current.Bottom-y >= height || dwmFlush.Find() != nil {
		return false
	}
	size := PixelSize{Width: int(width), Height: int(height)}
	if w.pendingExpansion != nil && *w.pendingExpansion == size {
		return true
	}
	if !w.presentResizeFrame(size.Width, size.Height) {
		return false
	}
	w.pendingExpansion = &size
	if !w.expansionWaiting {
		w.waitForExpansion()
	}
	return true
}

// waitForExpansion keeps at most one presentation wait in flight. A replacement frame
// submitted during that wait needs its own fence before exposing more pixels.
func (w *platformWindow) waitForExpansion() {
	request := w.pendingExpansion
	queue := w.renderer.frameQueue
	signal := queue.expansionSignal()
	w.expansionWaiting = true
	go func() {
		var signaled bool
		if signal != 0 {
			status, err := windows.WaitForSingleObject(signal, 32)
			windows.CloseHandle(signal)
			signaled = err == nil && status == windows.WAIT_OBJECT_0
		}
		ready := signaled
		if !ready {
			// A timeout is never permission to expose an unconfirmed frame.
			result, _, _ := dwmFlush.Call()
			ready = int32(result) >= 0
		}
		finish := func() {
			if signaled {
				// Even a cancelled request consumed a signal on its original
				// chain. Device recovery may already have installed another.
				queue.outstanding--
			}
			w.finishExpansion(request, ready)
		}
		// A full message queue must not leave WM_PAINT suspended indefinitely.
		for platformPost(finish) != nil {
			select {
			case <-w.done:
				return
			case <-time.After(16 * time.Millisecond):
			}
		}
	}()
}

// finishExpansion runs on the window thread. A stale wait must never reveal
// a new surface, even if the replacement has identical dimensions.
func (w *platformWindow) finishExpansion(request *PixelSize, ready bool) {
	w.expansionWaiting = false
	if w.pendingExpansion == nil {
		return
	}
	if w.pendingExpansion != request {
		w.waitForExpansion()
		return
	}
	if !ready {
		// Retry on the owning thread. Keep the old clip if both barriers fail.
		result, _, _ := dwmFlush.Call()
		if int32(result) < 0 {
			w.cancelExpansion()
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("Windows expansion flush failed: %#x", result))
			return
		}
	}
	w.pendingExpansion = nil
	if !win.SetWindowPos(w.hwnd, 0, 0, 0, int32(request.Width), int32(request.Height), win.SWP_NOMOVE|win.SWP_NOACTIVATE|win.SWP_NOZORDER) {
		util.GetLogger().Warn(context.Background(), "failed to expand Windows window")
	}
	win.InvalidateRect(w.hwnd, nil, false)
}

// cancelExpansion also covers a return to the current HWND size, which won't
// produce WM_SIZE. The next paint restores the swap chain to the client area.
func (w *platformWindow) cancelExpansion() {
	if w.pendingExpansion != nil {
		w.pendingExpansion = nil
		win.InvalidateRect(w.hwnd, nil, false)
	}
}

// WindowsHandle returns the HWND used by Windows-only native integrations.
func (w *Window) WindowsHandle() uintptr {
	if w == nil || w.native == nil {
		return 0
	}
	return uintptr(w.native.hwnd)
}

// windowsStickyChangedMessage registers the notification shared with WoxWindowHook64.dll.
func windowsStickyChangedMessage() uint32 {
	stickyChangedOnce.Do(func() {
		name, err := syscall.UTF16PtrFromString("Wox.WindowHook.StickyChanged.v1")
		if err != nil {
			return
		}
		result, _, _ := registerWindowMessageW.Call(uintptr(unsafe.Pointer(name)))
		stickyChangedMessage = uint32(result)
	})
	return stickyChangedMessage
}

// ensureWindowClass registers the shared process-wide class exactly once.
func ensureWindowClass() error {
	registerWindowClassOnce.Do(func() {
		className, err := syscall.UTF16PtrFromString(windowClassName)
		if err != nil {
			registerWindowClassErr = err
			return
		}

		windowClass := win.WNDCLASSEX{
			CbSize:        uint32(unsafe.Sizeof(win.WNDCLASSEX{})),
			Style:         win.CS_HREDRAW | win.CS_VREDRAW,
			LpfnWndProc:   windowProcedureCallback,
			HInstance:     win.GetModuleHandle(nil),
			HCursor:       win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
			LpszClassName: className,
		}
		if win.RegisterClassEx(&windowClass) == 0 {
			lastError := syscall.GetLastError()
			if !errors.Is(lastError, errorClassAlreadyExists) {
				registerWindowClassErr = fmt.Errorf("register window class failed: %w", lastError)
			}
		}
	})
	return registerWindowClassErr
}

// windowProcedure serializes window, renderer, and focus transitions on the UI thread.
func windowProcedure(hwnd win.HWND, message uint32, wParam, lParam uintptr) uintptr {
	previousMessage := windowsUIMessage.Swap(message)
	defer windowsUIMessage.Store(previousMessage)
	if message == runtimeCallMessage {
		runWindowsRuntimeCall(wParam)
		return 0
	}
	value, ok := nativeWindows.Load(uintptr(hwnd))
	if !ok {
		return win.DefWindowProc(hwnd, message, wParam, lParam)
	}
	window := value.(*platformWindow)
	if stickyMessage := windowsStickyChangedMessage(); stickyMessage != 0 && message == stickyMessage {
		if window.options.OnStickyWindowChanged != nil {
			window.options.OnStickyWindowChanged(wParam)
		}
		return 0
	}

	switch message {
	case win.WM_WINDOWPOSCHANGING:
		if window.options.Role == WindowRoleDesktop && !window.options.Topmost && lParam != 0 {
			wp := (*win.WINDOWPOS)(unsafe.Pointer(lParam))
			wp.HwndInsertAfter = windowsHWNDBottom
			wp.Flags &^= win.SWP_NOZORDER
		}
		if window.topAccessory != nil && !window.movingWithAccessory && lParam != 0 {
			// Let USER32 constrain the proposed rectangle before grouping it.
			result := win.DefWindowProc(hwnd, message, wParam, lParam)
			window.moveWithTopAccessory((*win.WINDOWPOS)(unsafe.Pointer(lParam)))
			return result
		}
	case win.WM_WINDOWPOSCHANGED:
		if window.topAccessory != nil && !window.movingWithAccessory {
			window.positionTopAccessory()
		}
		if window.nativeFilePreview != nil {
			_ = window.nativeFilePreview.syncPosition()
		}
	case windowsWMDisplayChange:
		window.handleDisplayChange(hwnd)
		return 0
	case win.WM_SETTINGCHANGE:
		if wParam == windowsSPISetWorkArea {
			window.options.notifyDisplayChanged()
		}
		if handler := window.options.OnEnvironmentChanged; handler != nil && lParam != 0 {
			setting := windows.UTF16PtrToString((*uint16)(unsafe.Pointer(lParam)))
			if strings.EqualFold(setting, "Environment") {
				handler()
				return 0
			}
		}
	case 0x0218: // WM_POWERBROADCAST
		const resumeSuspend, resumeAutomatic = 0x0007, 0x0012
		if wParam == resumeSuspend || wParam == resumeAutomatic {
			if handler := systemWakeHandler.Load(); handler != nil && *handler != nil {
				(*handler)()
			}
			window.handleDisplayChange(hwnd)
		}
	case wmGetObject:
		if result := windowsAccessibilityObject(uintptr(hwnd), wParam, lParam); result != 0 {
			return result
		}
	case windowCommandMessage:
		window.drainCommands()
		return 0
	case windowAnimationFrameMessage:
		window.handleAnimationFrameTick(hwnd, uint64(wParam))
		return 0
	case windowTextInputMessage:
		if window.inputComposing {
			window.updateIMECandidatePosition(hwnd)
		}
		return 0
	case win.WM_DROPFILES:
		window.handleFileDrop(win.HDROP(wParam))
		return 0
	case win.WM_MOVE:
		window.cancelExpansion()
		window.options.notifyBoundsChanged()
	case win.WM_SIZE:
		window.pendingExpansion = nil
		window.options.notifyBoundsChanged()
		if wParam == windowsSizeMinimized {
			// Clear active state immediately on minimize even during the post-show blur guard
			// so restoring later always emits a fresh OnFocus(Active: true) transition.
			// Minimizing also reports Windows' tiny iconic bounds, so skip swap-chain resize
			// and synchronous frame paint until the window restores.
			window.setActive(false)
			return 0
		}
		if err := window.applyCornerRadius(); err != nil {
			window.setRunError(err)
		}
		if window.renderer != nil {
			width := int(win.LOWORD(uint32(lParam)))
			height := int(win.HIWORD(uint32(lParam)))
			wasZeroSized := window.zeroSized
			window.zeroSized = width == 0 || height == 0
			prepared := !wasZeroSized && window.renderer.width == width && window.renderer.height == height
			if window.resizeClientSurface(width, height) && window.focus.visible && width > 0 && height > 0 && !prepared {
				// Shrinks and mixed-axis resizes cannot be prepared while the old HWND
				// still clips the surface. Paint them now instead of waiting for WM_PAINT.
				finishWindowResize(hwnd, false)
			}
		}
		return 0
	case win.WM_DPICHANGED:
		window.cancelExpansion()
		dpi := uint32(win.LOWORD(uint32(wParam)))
		if dpi == 0 {
			dpi = 96
		}
		newScale := windowsWindowScale(window.options.Role, dpi)
		window.mu.Lock()
		oldScale := window.scale
		window.scale = newScale
		suppressDPIBounds := window.suppressDPIBounds || window.accessoryParent != nil || window.options.Role == WindowRoleScreenshot
		window.mu.Unlock()
		scaleChanged := math.Abs(float64(newScale-oldScale)) >= 1e-4
		if scaleChanged {
			window.damageHistory.reset()
			window.drawings.reset()
		}
		// Windows supplies a DPI-correct rectangle for the in-progress move. Using
		// it avoids deriving a second size from GetWindowRect while the drag is crossing monitors.
		// Skip if scale already matches (e.g. a trailing WM_DPICHANGED after WM_DISPLAYCHANGE).
		if !suppressDPIBounds && scaleChanged {
			if bounds, ok := windowsSuggestedDPIBounds(lParam); ok {
				win.SetWindowPos(
					hwnd,
					0,
					bounds.Left, bounds.Top,
					bounds.Right-bounds.Left, bounds.Bottom-bounds.Top,
					win.SWP_NOACTIVATE|win.SWP_NOZORDER,
				)
			}
		}
		if err := window.applyCornerRadius(); err != nil {
			window.setRunError(err)
		}
		win.InvalidateRect(hwnd, nil, false)
		window.options.notifyBoundsChanged()
		if !suppressDPIBounds {
			window.options.notifyDisplayChanged()
		}
		return 0
	case win.WM_PAINT:
		updateRect, hasUpdate := windowsUpdateRect(hwnd)
		var paint win.PAINTSTRUCT
		win.BeginPaint(hwnd, &paint)
		// Keep the prepared frame intact until DWM consumes it. Painting
		// the old client can clear the lower rows or stall behind Present.
		// Completion or cancellation invalidates the full client again.
		if hasUpdate && window.pendingExpansion == nil && !window.deferBackloggedPaint() {
			window.drawFrame(hwnd, updateRect)
		}
		win.EndPaint(hwnd, &paint)
		return 0
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_NCCALCSIZE:
		if window.options.Resizable {
			return 0
		}
	case win.WM_NCHITTEST:
		if window.pointerPassthrough {
			return ^uintptr(0)
		}
		if window.options.Resizable {
			position := win.POINT{X: win.GET_X_LPARAM(lParam), Y: win.GET_Y_LPARAM(lParam)}
			var bounds win.RECT
			if win.ScreenToClient(hwnd, &position) && win.GetClientRect(hwnd, &bounds) {
				grip := int32(math.Ceil(float64(windowsResizeGrip * max(window.scale, 1))))
				if hit := windowsResizeHitTest(position, bounds, grip); hit != win.HTCLIENT {
					return hit
				}
			}
		}
	case win.WM_GETMINMAXINFO:
		if lParam != 0 {
			minWidth, minHeight := windowsPhysicalMinSize(window.options.MinSize, window.scale)
			applyWindowsMinTrackSize((*win.MINMAXINFO)(unsafe.Pointer(lParam)), minWidth, minHeight)
			return 0
		}
	case windowsWMSizing:
		window.cancelExpansion()
		if lParam != 0 {
			rect := (*win.RECT)(unsafe.Pointer(lParam))
			if window.options.AspectRatio > 0 {
				constrainWindowsAspectRatio(wParam, rect, window.options.AspectRatio)
			}
			minWidth, minHeight := windowsPhysicalMinSize(window.options.MinSize, window.scale)
			if minWidth > 0 || minHeight > 0 {
				constrainWindowsMinSize(wParam, rect, minWidth, minHeight)
			}
			// Interactive sizing bypasses setBoundsNative. Present the constrained
			// physical size before Windows exposes the newly enlarged client area.
			window.prepareWindowForResize(int(rect.Right-rect.Left), int(rect.Bottom-rect.Top))
			if window.options.AspectRatio > 0 || minWidth > 0 || minHeight > 0 {
				return 1
			}
		}
	case win.WM_MOUSEACTIVATE:
		if window.options.Nonactivating {
			return windowsMouseActivateNoActivate
		}
	case win.WM_SETCURSOR:
		switch win.LOWORD(uint32(lParam)) {
		case win.HTTOPLEFT, win.HTBOTTOMRIGHT:
			win.SetCursor(windowsPointerCursor(hwnd, PointerCursorResizeNWSE))
			return 1
		case win.HTTOPRIGHT, win.HTBOTTOMLEFT:
			win.SetCursor(windowsPointerCursor(hwnd, PointerCursorResizeNESW))
			return 1
		case win.HTLEFT, win.HTRIGHT:
			win.SetCursor(windowsPointerCursor(hwnd, PointerCursorResizeHorizontal))
			return 1
		case win.HTTOP, win.HTBOTTOM:
			win.SetCursor(windowsPointerCursor(hwnd, PointerCursorResizeVertical))
			return 1
		}
		win.SetCursor(window.resolvedPointerCursor())
		return 1
	case win.WM_MOUSEMOVE:
		var screenPosition win.POINT
		screenPositionKnown := win.GetCursorPos(&screenPosition)
		screenPoint := Point{X: float32(screenPosition.X), Y: float32(screenPosition.Y)}
		pointerMoved := !screenPositionKnown || pointerPositionChanged(window.pointerScreen, screenPoint, window.pointerScreenKnown)
		if screenPositionKnown {
			window.pointerScreen = screenPoint
			window.pointerScreenKnown = true
		}
		position := window.logicalPointerPosition(lParam)
		if !window.pointerInside {
			window.pointerInside = true
			win.TrackMouseEvent(&win.TRACKMOUSEEVENT{CbSize: uint32(unsafe.Sizeof(win.TRACKMOUSEEVENT{})), DwFlags: win.TME_LEAVE, HwndTrack: hwnd})
			window.emitPointer(PointerEvent{Kind: PointerEnter, Position: position, Modifiers: windowsKeyModifiers()})
		}
		if pointerMoved {
			window.emitPointer(PointerEvent{Kind: PointerMove, Position: position, Modifiers: windowsKeyModifiers()})
		}
		return 0
	case win.WM_MOUSELEAVE:
		window.pointerInside = false
		window.emitPointer(PointerEvent{Kind: PointerLeave, Position: window.pointerPosition, Modifiers: windowsKeyModifiers()})
		return 0
	case win.WM_LBUTTONDOWN, win.WM_RBUTTONDOWN, win.WM_MBUTTONDOWN:
		// Reclaim native focus before Host routing; embedded surfaces transfer it back when they handle the press.
		if !window.options.Nonactivating {
			win.SetFocus(hwnd)
		}
		win.SetCapture(hwnd)
		window.emitPointer(PointerEvent{Kind: PointerDown, Position: window.logicalPointerPosition(lParam), Button: windowsPointerButton(message), Modifiers: windowsKeyModifiers()})
		return 0
	case win.WM_LBUTTONUP, win.WM_RBUTTONUP, win.WM_MBUTTONUP:
		win.ReleaseCapture()
		window.emitPointer(PointerEvent{Kind: PointerUp, Position: window.logicalPointerPosition(lParam), Button: windowsPointerButton(message), Modifiers: windowsKeyModifiers()})
		return 0
	case win.WM_XBUTTONDOWN, win.WM_XBUTTONUP:
		if window.handleWebViewXButton(win.HIWORD(uint32(wParam)), message == win.WM_XBUTTONDOWN) {
			return 1
		}
	case win.WM_MOUSEWHEEL, wmMouseHorizontalWheel:
		position := win.POINT{X: win.GET_X_LPARAM(lParam), Y: win.GET_Y_LPARAM(lParam)}
		win.ScreenToClient(hwnd, &position)
		delta := float32(int16(win.HIWORD(uint32(wParam)))) / 120 * pointerScrollLine
		scroll := Point{Y: delta}
		if message == wmMouseHorizontalWheel {
			scroll = Point{X: delta}
		}
		event := PointerEvent{Kind: PointerScroll, Position: window.logicalPoint(position), Scroll: scroll, Modifiers: windowsKeyModifiers()}
		if getCurrentInputMessageSource.Find() == nil {
			var source struct{ deviceType, originID uint32 }
			if ok, _, _ := getCurrentInputMessageSource.Call(uintptr(unsafe.Pointer(&source))); ok != 0 {
				const imdtMouse, imdtTouchpad = 2, 16
				switch source.deviceType {
				case imdtMouse:
					event.WheelTicks = float64(int16(win.HIWORD(uint32(wParam)))) / 120
				case imdtTouchpad:
					event.ScrollPhase = input.ScrollPhaseDirect
				}
			}
		}
		window.emitPointer(event)
		return 0
	case win.WM_KEYDOWN, win.WM_SYSKEYDOWN:
		queued := window.queuedKey
		window.queuedKey = nil
		repeat := lParam&(1<<30) != 0
		imeOwnsKey := wParam == win.VK_ESCAPE && window.imeEscape.consume(true, repeat, window.imeCompositionOpen, time.Now())
		if wParam != win.VK_ESCAPE {
			window.imeEscape.compositionEnded = time.Time{}
		}
		if !imeOwnsKey && window.emitKey(wParam, true, repeat) {
			return 0
		}
		// Translate only unhandled queued keys. A consumed printable shortcut must
		// never enqueue a second WM_CHAR for the focused text editor.
		if queued != nil {
			win.TranslateMessage(queued)
		}
	case win.WM_KEYUP, win.WM_SYSKEYUP:
		if wParam == win.VK_ESCAPE && window.imeEscape.consume(false, false, false, time.Now()) {
			break
		}
		if window.emitKey(wParam, false, false) {
			return 0
		}
	case win.WM_CHAR:
		if window.handleUTF16Character(uint16(wParam)) {
			return 0
		}
	case win.WM_UNICHAR:
		if wParam == unicodeNoCharacter {
			return 1
		}
		if window.emitCommittedText(string(rune(wParam))) {
			return 0
		}
	case wmIMEStartComposition:
		if window.textInputEnabled() {
			window.imeCompositionOpen = true
			window.imeEscape.compositionEnded = time.Time{}
			window.inputComposing = true
			window.updateIMECandidatePosition(hwnd)
			return 0
		}
	case wmIMEComposition:
		if window.textInputEnabled() {
			window.handleIMEComposition(hwnd, lParam)
			return 0
		}
	case wmIMEEndComposition:
		if window.textInputEnabled() {
			if window.imeCompositionOpen && !window.imeEscape.held {
				window.imeEscape.compositionEnded = time.Now()
			}
			window.imeCompositionOpen = false
			window.endIMEComposition()
			return 0
		}
	case wmIMEChar:
		if window.textInputEnabled() {
			return 0
		}
	case windowsWMNCActivate:
		if window.usesSystemBackdrop() {
			return win.DefWindowProc(hwnd, message, 1, lParam)
		}
	case win.WM_ACTIVATE:
		lo := win.LOWORD(uint32(wParam))
		hi := win.HIWORD(uint32(wParam))
		if lo == win.WA_INACTIVE {
			window.handleBlur(win.HWND(lParam))
		} else if hi == 0 {
			// Returning 0 skips DefWindowProc's SetFocus(hwnd), so OS-driven activations
			// such as taskbar restore or Alt+Tab would leave Win32 keyboard focus empty
			// while the window is foreground and painting a live caret.
			if !window.options.Nonactivating && !window.isWithinFocusDomain(win.GetFocus()) {
				win.SetFocus(hwnd)
			}
			window.confirmActivation()
		}
		return 0
	case win.WM_ACTIVATEAPP:
		if wParam == 0 {
			window.handleBlur(0)
		} else {
			window.confirmActivation()
		}
		return 0
	case windowFilePreviewBlurMessage:
		window.handleBlur(win.HWND(lParam))
		return 0
	case win.WM_SETFOCUS:
		window.confirmActivation()
		return 0
	case win.WM_KILLFOCUS:
		window.imeEscape = imeEscapeGuard{}
		window.imeCompositionOpen = false
		window.endIMEComposition()
		window.handleBlur(win.HWND(wParam))
		return 0
	case win.WM_CLOSE:
		if window.options.OnCloseRequested != nil {
			window.options.OnCloseRequested()
			return 0
		}
		fallthrough
	case windowForceCloseMessage:
		window.hideNative()
		win.DestroyWindow(hwnd)
		return 0
	case win.WM_DESTROY:
		window.pendingExpansion = nil
		window.releaseTopAccessory()
		if window.accessoryParent != nil {
			window.accessoryParent.releaseTopAccessory()
		}
		// UI Automation requires its provider map to be disconnected while the
		// HWND is still in WM_DESTROY. Waiting until WM_NCDESTROY can block the
		// only message-pump thread after native teardown has already started.
		// Mark closing first: removal can re-enter WM_GETOBJECT while Go state still exists.
		window.markAccessibilityClosing()
		removeWindowsAccessibility(uintptr(hwnd))
		return win.DefWindowProc(hwnd, message, wParam, lParam)
	case win.WM_NCDESTROY:
		result := win.DefWindowProc(hwnd, message, wParam, lParam)
		window.destroyNativeResources()
		nativeWindows.Delete(uintptr(hwnd))
		platformRuntime.Lock()
		if platformRuntime.windowCount > 0 {
			platformRuntime.windowCount--
		}
		shouldQuit := platformRuntime.windowCount == 0 && !platformRuntime.taskOwned && platformRuntime.messageLoopActive
		platformRuntime.Unlock()
		if shouldQuit {
			win.PostQuitMessage(0)
		}
		return result
	}

	return win.DefWindowProc(hwnd, message, wParam, lParam)
}

func (w *platformWindow) resolvedPointerCursor() win.HCURSOR {
	if w.webViewPointerOver && w.webViewCursorKnown {
		return w.webViewCursor
	}
	return windowsPointerCursor(w.hwnd, w.pointerCursor)
}

// handleFileDrop converts the Windows HDROP payload before handing it to the portable window contract.
func (w *platformWindow) handleFileDrop(drop win.HDROP) {
	if drop == 0 {
		return
	}
	defer win.DragFinish(drop)
	count := win.DragQueryFile(drop, ^uint(0), nil, 0)
	if count == 0 || w.options.OnFileDrop == nil {
		return
	}
	paths := make([]string, 0, count)
	for index := uint(0); index < count; index++ {
		length := win.DragQueryFile(drop, index, nil, 0)
		if length == 0 {
			continue
		}
		buffer := make([]uint16, length+1)
		if win.DragQueryFile(drop, index, &buffer[0], length+1) == 0 {
			continue
		}
		paths = append(paths, syscall.UTF16ToString(buffer))
	}
	if len(paths) > 0 {
		w.options.OnFileDrop(paths)
	}
}

func (w *platformWindow) textInputEnabled() bool {
	w.mu.Lock()
	enabled := w.inputState.Enabled
	w.mu.Unlock()
	return enabled && w.options.OnTextInput != nil
}

func (w *platformWindow) emitKey(virtualKey uintptr, down bool, repeat bool) bool {
	if w.options.OnKey == nil {
		return false
	}
	return w.options.OnKey(KeyEvent{
		Key:       windowsKey(virtualKey),
		Modifiers: windowsKeyModifiers(),
		Down:      down,
		Repeat:    repeat,
		Composing: w.inputComposing,
	})
}

func (w *platformWindow) emitTextInput(kind TextInputEventKind, text string) bool {
	if !w.textInputEnabled() {
		return false
	}
	w.options.OnTextInput(TextInputEvent{Kind: kind, Text: text})
	return true
}

func (w *platformWindow) emitCommittedText(text string) bool {
	if text == "" {
		return false
	}
	w.inputComposing = false
	w.imeCompositionOpen = false
	return w.emitTextInput(TextInputCommit, text)
}

// handleUTF16Character combines WM_CHAR surrogate pairs before exposing UTF-8 text.
func (w *platformWindow) handleUTF16Character(value uint16) bool {
	if !w.textInputEnabled() {
		return false
	}
	if value >= 0xD800 && value <= 0xDBFF {
		w.inputHighSurrogate = value
		return true
	}
	var character rune
	if value >= 0xDC00 && value <= 0xDFFF && w.inputHighSurrogate != 0 {
		character = utf16.DecodeRune(rune(w.inputHighSurrogate), rune(value))
	} else {
		character = rune(value)
	}
	w.inputHighSurrogate = 0
	if character < 0x20 || character == 0x7F {
		return true
	}
	return w.emitCommittedText(string(character))
}

// handleIMEComposition translates IMM composition and result strings into the shared event model.
func (w *platformWindow) handleIMEComposition(hwnd win.HWND, flags uintptr) bool {
	if !w.textInputEnabled() {
		return false
	}
	handled := false
	if flags&gcsResultString != 0 {
		if text, ok := readIMEString(hwnd, gcsResultString); ok {
			handled = w.emitCommittedText(text) || handled
		}
	}
	if flags&gcsCompositionString != 0 {
		if text, ok := readIMEString(hwnd, gcsCompositionString); ok {
			w.inputComposing = text != ""
			w.imeCompositionOpen = w.imeCompositionOpen || w.inputComposing
			handled = w.emitTextInput(TextInputCompose, text) || handled
		}
	}
	return handled
}

func (w *platformWindow) endIMEComposition() bool {
	if !w.inputComposing {
		return false
	}
	w.inputComposing = false
	return w.emitTextInput(TextInputCompose, "")
}

// updateIMECandidatePosition converts the logical caret rectangle to Win32 client pixels.
func (w *platformWindow) updateIMECandidatePosition(hwnd win.HWND) {
	w.mu.Lock()
	state := w.inputState
	scale := w.scale
	w.mu.Unlock()
	if !state.Enabled {
		return
	}
	context, _, _ := immGetContext.Call(uintptr(hwnd))
	if context == 0 {
		return
	}
	defer immReleaseContext.Call(uintptr(hwnd), context)
	form := candidateForm{
		Style: cfsCandidatePosition,
		CurrentPoint: win.POINT{
			X: int32(state.CursorRect.X * scale),
			Y: int32((state.CursorRect.Y + state.CursorRect.Height) * scale),
		},
	}
	immSetCandidateWindow.Call(context, uintptr(unsafe.Pointer(&form)))
}

// readIMEString copies one UTF-16 IMM payload while its input context is held.
func readIMEString(hwnd win.HWND, kind uintptr) (string, bool) {
	context, _, _ := immGetContext.Call(uintptr(hwnd))
	if context == 0 {
		return "", false
	}
	defer immReleaseContext.Call(uintptr(hwnd), context)
	byteCount, _, _ := immGetCompositionString.Call(context, kind, 0, 0)
	if int32(byteCount) < 0 {
		return "", false
	}
	if byteCount == 0 {
		return "", true
	}
	buffer := make([]uint16, int(byteCount)/2+1)
	written, _, _ := immGetCompositionString.Call(context, kind, uintptr(unsafe.Pointer(&buffer[0])), byteCount)
	if int32(written) < 0 {
		return "", false
	}
	return syscall.UTF16ToString(buffer[:int(written)/2]), true
}

func windowsKey(virtualKey uintptr) Key {
	if virtualKey >= 'A' && virtualKey <= 'Z' {
		return Key(string(rune(virtualKey - 'A' + 'a')))
	}
	if virtualKey >= '0' && virtualKey <= '9' {
		return Key(string(rune(virtualKey)))
	}
	if virtualKey >= win.VK_NUMPAD0 && virtualKey <= win.VK_NUMPAD9 {
		return Key(fmt.Sprintf("numpad%d", virtualKey-win.VK_NUMPAD0))
	}
	if virtualKey >= 0x70 && virtualKey <= 0x87 {
		return Key(fmt.Sprintf("f%d", virtualKey-0x70+1))
	}
	switch virtualKey {
	case win.VK_BACK:
		return KeyBackspace
	case win.VK_TAB:
		return KeyTab
	case win.VK_RETURN:
		return KeyEnter
	case win.VK_ESCAPE:
		return KeyEscape
	case win.VK_SPACE:
		return KeySpace
	case win.VK_PRIOR:
		return KeyPageUp
	case win.VK_NEXT:
		return KeyPageDown
	case win.VK_END:
		return KeyEnd
	case win.VK_HOME:
		return KeyHome
	case win.VK_LEFT:
		return KeyArrowLeft
	case win.VK_UP:
		return KeyArrowUp
	case win.VK_RIGHT:
		return KeyArrowRight
	case win.VK_DOWN:
		return KeyArrowDown
	case win.VK_DELETE:
		return KeyDelete
	case 0x2D: // VK_INSERT
		return KeyInsert
	case 0xBD: // VK_OEM_MINUS, '-' on US keyboards
		return Key("-")
	case 0xBB: // VK_OEM_PLUS, '=' on US keyboards
		return Key("=")
	case 0xDB: // VK_OEM_4, '[' on US keyboards
		return Key("[")
	case 0xDD: // VK_OEM_6, ']' on US keyboards
		return Key("]")
	case 0xDC: // VK_OEM_5, '\' on US keyboards
		return Key("\\")
	case 0xBA: // VK_OEM_1, ';' on US keyboards
		return Key(";")
	case 0xDE: // VK_OEM_7, '\'' on US keyboards
		return Key("'")
	case 0xBC: // VK_OEM_COMMA, ',' on US keyboards
		return Key(",")
	case 0xBE: // VK_OEM_PERIOD, '.' on US keyboards
		return Key(".")
	case 0xBF: // VK_OEM_2, '/' on US keyboards
		return Key("/")
	case 0xC0: // VK_OEM_3, '`' on US keyboards
		return Key("`")
	case win.VK_MENU, win.VK_LMENU, win.VK_RMENU:
		return KeyAlt
	case win.VK_LWIN, win.VK_RWIN:
		return KeyMeta
	default:
		return KeyUnknown
	}
}

func windowsKeyModifiers() KeyModifiers {
	var modifiers KeyModifiers
	if win.GetKeyState(win.VK_SHIFT) < 0 {
		modifiers |= KeyModifierShift
	}
	if win.GetKeyState(win.VK_CONTROL) < 0 {
		modifiers |= KeyModifierControl
	}
	if win.GetKeyState(win.VK_MENU) < 0 {
		modifiers |= KeyModifierAlt
	}
	if win.GetKeyState(win.VK_LWIN) < 0 || win.GetKeyState(win.VK_RWIN) < 0 {
		modifiers |= KeyModifierMeta
	}
	return modifiers
}

func (w *platformWindow) logicalPointerPosition(lParam uintptr) Point {
	return w.logicalPoint(win.POINT{X: win.GET_X_LPARAM(lParam), Y: win.GET_Y_LPARAM(lParam)})
}

func (w *platformWindow) logicalPoint(point win.POINT) Point {
	scale := w.scale
	if scale <= 0 {
		scale = 1
	}
	position := Point{X: float32(point.X) / scale, Y: float32(point.Y) / scale}
	w.pointerPosition = position
	return position
}

func (w *platformWindow) emitPointer(event PointerEvent) {
	if w.options.OnPointer != nil {
		w.options.OnPointer(event)
	}
}

func windowsPointerButton(message uint32) PointerButton {
	switch message {
	case win.WM_LBUTTONDOWN, win.WM_LBUTTONUP:
		return PointerButtonPrimary
	case win.WM_RBUTTONDOWN, win.WM_RBUTTONUP:
		return PointerButtonSecondary
	case win.WM_MBUTTONDOWN, win.WM_MBUTTONUP:
		return PointerButtonMiddle
	default:
		return PointerButtonNone
	}
}

// call posts work to the UI thread while still allowing callbacks already on that thread to act directly.
func (w *platformWindow) call(command windowCommand) windowCommandResult {
	w.mu.Lock()
	if w.hwnd == 0 {
		w.mu.Unlock()
		return windowCommandResult{err: errors.New("window is closed")}
	}
	if w.uiThreadID == win.GetCurrentThreadId() {
		w.mu.Unlock()
		return w.executeCommand(command)
	}

	reply := make(chan windowCommandResult, 1)
	command.reply = reply
	w.pending = append(w.pending, command)
	if win.PostMessage(w.hwnd, windowCommandMessage, 0, 0) == 0 {
		w.pending = w.pending[:len(w.pending)-1]
		w.mu.Unlock()
		return windowCommandResult{err: errors.New("failed to post window command")}
	}
	w.mu.Unlock()

	select {
	case result := <-reply:
		return result
	case <-w.done:
		select {
		case result := <-reply:
			return result
		default:
		}
		return windowCommandResult{err: errors.New("window closed before command completed")}
	}
}

// drainCommands swaps the queue before execution so callbacks can enqueue more work safely.
func (w *platformWindow) drainCommands() {
	w.mu.Lock()
	commands := w.pending
	w.pending = nil
	w.mu.Unlock()

	for index, command := range commands {
		if command.kind == windowCommandClose {
			command.reply <- windowCommandResult{}
			for _, remaining := range commands[index+1:] {
				remaining.reply <- windowCommandResult{err: errors.New("window closed before command completed")}
			}
			w.hideNative()
			win.DestroyWindow(w.hwnd)
			return
		}
		command.reply <- w.executeCommand(command)
	}
}

func (w *platformWindow) executeCommand(command windowCommand) windowCommandResult {
	if result, handled := w.executeWebViewCommand(command); handled {
		return result
	}
	switch command.kind {
	case windowCommandShow:
		epoch, err := w.showNative()
		return windowCommandResult{epoch: epoch, err: err}
	case windowCommandHide:
		w.hideNative()
		return windowCommandResult{epoch: w.focus.epoch}
	case windowCommandSetBounds:
		return windowCommandResult{err: w.setBoundsNative(command.bounds, command.displayScale)}
	case windowCommandSetPhysicalBounds:
		return windowCommandResult{err: w.setPhysicalBoundsNative(command.bounds)}
	case windowCommandGetBounds:
		bounds, err := w.boundsNative()
		return windowCommandResult{bounds: bounds, err: err}
	case windowCommandCenter:
		return windowCommandResult{err: w.centerNative(command.size)}
	case windowCommandStartDragging:
		win.ReleaseCapture()
		win.SendMessage(w.hwnd, win.WM_NCLBUTTONDOWN, win.HTCAPTION, 0)
		return windowCommandResult{}
	case windowCommandMinimize:
		win.ShowWindow(w.hwnd, win.SW_MINIMIZE)
		return windowCommandResult{}
	case windowCommandSetHideOnBlur:
		w.options.HideOnBlur = command.hideOnBlur
		return windowCommandResult{}
	case windowCommandSetTopmost:
		return windowCommandResult{err: w.setTopmostNative(command.topmost)}
	case windowCommandSetWindowChrome:
		return windowCommandResult{err: w.setWindowChromeNative(command.customChrome, command.cornerRadius)}
	case windowCommandSetAppearance:
		w.darkAppearance = command.darkAppearance
		w.applyBackdrop()
		return windowCommandResult{}
	case windowCommandSetFontFamily:
		if w.renderer == nil {
			return windowCommandResult{err: errors.New("window is closed")}
		}
		w.drawings.reset()
		err := w.renderer.setFontFamily(command.fontFamily)
		if err == nil {
			win.InvalidateRect(w.hwnd, nil, false)
		}
		return windowCommandResult{err: err}
	case windowCommandPickFile:
		return w.withOwnedNativeDialog(func() windowCommandResult {
			path, err := pickFileNative(uintptr(w.hwnd), command.fileDialog)
			return windowCommandResult{path: path, err: err}
		})
	case windowCommandSaveFile:
		return w.withOwnedNativeDialog(func() windowCommandResult {
			path, err := saveFileNative(uintptr(w.hwnd), command.saveFile)
			return windowCommandResult{path: path, err: err}
		})
	case windowCommandSetPointerPassthrough:
		w.pointerPassthrough = command.pointerPassthrough
		exStyle := win.GetWindowLong(w.hwnd, win.GWL_EXSTYLE)
		if command.pointerPassthrough {
			exStyle |= win.WS_EX_LAYERED | win.WS_EX_TRANSPARENT
		} else {
			exStyle &^= win.WS_EX_TRANSPARENT
		}
		win.SetWindowLong(w.hwnd, win.GWL_EXSTYLE, exStyle)
		win.SetWindowPos(w.hwnd, 0, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
		return windowCommandResult{}
	case windowCommandOpenExternalURL:
		return windowCommandResult{err: browser.OpenExternalURL(command.externalURL, uintptr(w.hwnd))}
	case windowCommandWriteClipboardText:
		return windowCommandResult{err: clipboard.PublishText(uintptr(w.hwnd), command.clipboardText)}
	case windowCommandWriteClipboardImage:
		return windowCommandResult{err: command.clipboard.Publish(uintptr(w.hwnd))}
	case windowCommandShowNativeFilePreview:
		if command.nativeFilePreviewGeneration < w.nativeFilePreviewGeneration {
			return windowCommandResult{}
		}
		w.nativeFilePreviewGeneration = command.nativeFilePreviewGeneration
		if w.nativeFilePreview == nil || w.nativeFilePreview.path != command.nativeFilePath {
			if w.nativeFilePreview != nil {
				w.nativeFilePreview.destroy()
			}
			preview, err := newWindowsFilePreview(uintptr(w.hwnd), command.nativeFilePath, command.nativeFileOptions, command.nativeFileBounds, w.scale)
			if err != nil {
				w.nativeFilePreview = nil
				return windowCommandResult{err: err}
			}
			w.nativeFilePreview = preview
		}
		w.nativeFilePreviewCornerRadius = command.nativeFileCornerRadius
		if err := w.nativeFilePreview.show(command.nativeFileBounds, w.scale); err != nil {
			return windowCommandResult{err: err}
		}
		// The region is window-relative, so any move or resize invalidates both the corner rounding
		// and the overlay cut-out. Reapply after every placement, including delayed creation.
		w.nativeFilePreviewOcclusionScale = w.scale
		return windowCommandResult{err: w.nativeFilePreview.setClip(w.nativeFilePreviewOcclusion, w.nativeFilePreviewCornerRadius, w.scale)}
	case windowCommandSetNativeFilePreviewOcclusion:
		if w.nativeFilePreviewOcclusion == command.nativeFileBounds && w.nativeFilePreviewOcclusionScale == w.scale {
			return windowCommandResult{}
		}
		if w.nativeFilePreview != nil {
			if err := w.nativeFilePreview.setClip(command.nativeFileBounds, w.nativeFilePreviewCornerRadius, w.scale); err != nil {
				return windowCommandResult{err: err}
			}
		}
		w.nativeFilePreviewOcclusion = command.nativeFileBounds
		w.nativeFilePreviewOcclusionScale = w.scale
		return windowCommandResult{}
	case windowCommandHideNativeFilePreview:
		if command.nativeFilePreviewGeneration < w.nativeFilePreviewGeneration {
			return windowCommandResult{}
		}
		w.nativeFilePreviewGeneration = command.nativeFilePreviewGeneration
		if w.nativeFilePreview == nil {
			return windowCommandResult{}
		}
		err := w.nativeFilePreview.hide()
		w.nativeFilePreview.destroy()
		w.nativeFilePreview = nil
		return windowCommandResult{err: err}
	case windowCommandTrimRenderer:
		if w.focus.visible || w.renderer == nil {
			return windowCommandResult{}
		}
		// The native WebView holds a raw pointer to this renderer's composition visuals, so the
		// renderer can only go after the WebView. Pages kept in background must survive the hide,
		// which pins the renderer. Any other page was already discarded on Hide, yet the idle
		// controller used to pin the renderer and shared D3D device (about 35 MB) for the whole
		// hidden period; close it so the next paint's ShowWebView creates a fresh one.
		if w.webView != nil {
			if w.webView.RetainsBackgroundSessions() {
				return windowCommandResult{}
			}
			w.clearWebViewPointerState()
			w.webView.Close()
			w.webView = nil
		}
		w.frameDisplayList.release()
		w.drawings.reset()
		return windowCommandResult{err: w.renderer.trim()}
	case windowCommandReleaseIdleResources:
		// A timer already posted to the UI thread may predate the latest frame.
		if w.rendererIdleTimer == nil || time.Now().Before(w.rendererIdleDeadline) {
			return windowCommandResult{}
		}
		w.rendererIdleTimer = nil
		if w.focus.visible && w.renderer.hasIdleResources() {
			return windowCommandResult{err: w.renderer.releaseIdleResources()}
		}
		return windowCommandResult{}
	case windowCommandClearRendererCache:
		// Timer.Stop cannot revoke a callback that already fired, so a clear from an earlier hide
		// may arrive after a show/hide cycle; only the hide that scheduled it may clear.
		if w.focus.visible || w.focus.epoch != command.epoch || w.renderer == nil || w.renderer.handle == nil {
			return windowCommandResult{}
		}
		return windowCommandResult{err: w.renderer.clearImageCache()}
	case windowCommandRestoreForeground:
		if w.focus.visible || !isRestorableForegroundWindow(command.foreground) {
			return windowCommandResult{}
		}
		foreground := win.GetForegroundWindow()
		// A different Wox window may have taken focus during the hide transition. Do not
		// let a stale retry pull focus away from that window or from a user's new app.
		if foreground != 0 && !w.isWithinFocusDomain(foreground) {
			return windowCommandResult{}
		}
		if normalizeRootWindow(foreground) == normalizeRootWindow(command.foreground) {
			return windowCommandResult{}
		}
		w.activateWindow(command.foreground)
		return windowCommandResult{}
	case windowCommandCheckForeground:
		w.checkAttachedForeground(command.epoch, command.foreground, win.GetForegroundWindow(), win.GetActiveWindow())
		return windowCommandResult{}
	case windowCommandCheckGuardedBlur:
		w.checkGuardedBlur(command.epoch, win.GetForegroundWindow())
		return windowCommandResult{}
	case windowCommandConfirmActivation:
		w.confirmActivation()
		return windowCommandResult{}
	case windowCommandClose:
		w.hideNative()
		win.DestroyWindow(w.hwnd)
		return windowCommandResult{}
	default:
		return windowCommandResult{err: errors.New("unknown window command")}
	}
}

// setBoundsNative converts the core's per-monitor logical coordinate space back to Win32 pixels.
func (w *platformWindow) setBoundsNative(bounds Rect, scale float32) error {
	if scale <= 0 {
		displays, err := screen.ListDisplays()
		if err != nil {
			return err
		}
		scale = float32(windowsDisplayForLogicalBounds(bounds, displays).Scale)
	}
	if scale <= 0 {
		scale = primaryDisplayScale()
	}
	// Keep w.scale in sync with the target monitor before SetWindowPos. Windows
	// sends WM_DPICHANGED synchronously while the window lands on a differently
	// scaled monitor; preserve the explicit bounds while that message is handled.
	w.mu.Lock()
	oldScale := w.scale
	w.scale = scale
	w.suppressDPIBounds = true
	w.mu.Unlock()
	if math.Abs(float64(scale-oldScale)) >= 1e-4 {
		w.damageHistory.reset()
		w.drawings.reset()
	}
	defer func() {
		w.mu.Lock()
		w.suppressDPIBounds = false
		w.mu.Unlock()
	}()
	x := int32(math.Round(float64(bounds.X * scale)))
	y := int32(math.Round(float64(bounds.Y * scale)))
	width := int32(logicalToPhysical(bounds.Width, scale))
	height := int32(logicalToPhysical(bounds.Height, scale))
	if w.options.AsyncHeightExpansion && oldScale == scale && w.deferHeightExpansion(x, y, width, height) {
		return nil
	}
	w.cancelExpansion()
	prepared := w.prepareWindowForResize(int(width), int(height))
	if !win.SetWindowPos(w.hwnd, 0, x, y, width, height, win.SWP_NOACTIVATE|win.SWP_NOZORDER) {
		return errors.New("failed to set Windows window bounds")
	}
	w.syncScaleFromNativeWindow()
	finishWindowResize(w.hwnd, prepared)
	return nil
}

func (w *platformWindow) setPhysicalBoundsNative(bounds Rect) error {
	w.cancelExpansion()
	w.mu.Lock()
	w.suppressDPIBounds = true
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.suppressDPIBounds = false
		w.mu.Unlock()
	}()
	width := int32(math.Round(float64(bounds.Width)))
	height := int32(math.Round(float64(bounds.Height)))
	prepared := w.prepareWindowForResize(int(width), int(height))
	if !win.SetWindowPos(w.hwnd, 0, int32(math.Round(float64(bounds.X))), int32(math.Round(float64(bounds.Y))), width, height, win.SWP_NOACTIVATE|win.SWP_NOZORDER) {
		return errors.New("failed to set physical Windows window bounds")
	}
	w.syncScaleFromNativeWindow()
	finishWindowResize(w.hwnd, prepared)
	return nil
}

func (w *platformWindow) boundsNative() (Rect, error) {
	var bounds win.RECT
	if !win.GetWindowRect(w.hwnd, &bounds) {
		return Rect{}, errors.New("failed to read Windows window bounds")
	}
	monitor := win.MonitorFromWindow(w.hwnd, win.MONITOR_DEFAULTTONEAREST)
	scale := monitorScale(monitor)
	if scale <= 0 {
		scale = 1
	}
	return Rect{
		X:      float32(bounds.Left) / scale,
		Y:      float32(bounds.Top) / scale,
		Width:  float32(bounds.Right-bounds.Left) / scale,
		Height: float32(bounds.Bottom-bounds.Top) / scale,
	}, nil
}

// centerNative centers a logical client size in the nearest monitor work area.
func (w *platformWindow) centerNative(size Size) error {
	w.cancelExpansion()
	monitor := win.MonitorFromWindow(w.hwnd, win.MONITOR_DEFAULTTONEAREST)
	if monitor == 0 {
		return errors.New("failed to resolve Windows monitor")
	}
	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if !win.GetMonitorInfo(monitor, &info) {
		return errors.New("failed to read Windows monitor work area")
	}
	scale := monitorScale(monitor)
	// Keep w.scale consistent with the monitor the window is centered on, so a
	// later move to a differently scaled monitor (or a synchronous WM_DPICHANGED)
	// does not back-compute the logical size from the previous monitor's scale.
	w.mu.Lock()
	w.scale = scale
	w.suppressDPIBounds = true
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.suppressDPIBounds = false
		w.mu.Unlock()
	}()
	width := int32(logicalToPhysical(size.Width, scale))
	height := int32(logicalToPhysical(size.Height, scale))
	width = min(width, info.RcWork.Right-info.RcWork.Left)
	height = min(height, info.RcWork.Bottom-info.RcWork.Top)
	x := info.RcWork.Left + (info.RcWork.Right-info.RcWork.Left-width)/2
	y := info.RcWork.Top + (info.RcWork.Bottom-info.RcWork.Top-height)/2
	prepared := w.prepareWindowForResize(int(width), int(height))
	if !win.SetWindowPos(w.hwnd, 0, x, y, width, height, win.SWP_NOACTIVATE|win.SWP_NOZORDER) {
		return errors.New("failed to center Windows window")
	}
	w.syncScaleFromNativeWindow()
	finishWindowResize(w.hwnd, prepared)
	return nil
}

// currentNativeScale resolves the monitor-aligned DPI scale for hwnd, matching boundsNative and screen.ListDisplays.
func (w *platformWindow) currentNativeScale(hwnd win.HWND) float32 {
	if w.options.Role == WindowRoleScreenshot {
		return 1
	}
	if hwnd != 0 {
		if monitor := win.MonitorFromWindow(hwnd, win.MONITOR_DEFAULTTONEAREST); monitor != 0 && getDPIForMonitor.Find() == nil {
			var dpiX uint32
			var dpiY uint32
			result, _, _ := getDPIForMonitor.Call(uintptr(monitor), 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
			if int32(result) == 0 && dpiX > 0 {
				return float32(dpiX) / 96
			}
		}
		if dpi := win.GetDpiForWindow(hwnd); dpi > 0 {
			return windowsWindowScale(w.options.Role, dpi)
		}
	}
	return 0
}

// syncScaleFromNativeWindow refreshes the render scale before a programmatic frame.
func (w *platformWindow) syncScaleFromNativeWindow() {
	scale := w.currentNativeScale(w.hwnd)
	if scale <= 0 {
		return
	}
	w.mu.Lock()
	w.scale = scale
	w.mu.Unlock()
}

// handleDisplayChange refreshes scale and physical bounds on WM_DISPLAYCHANGE / wake when Windows
// does not emit WM_DPICHANGED (such as RDP reconnects or resolution changes at a different DPI).
func (w *platformWindow) handleDisplayChange(hwnd win.HWND) {
	w.cancelExpansion()
	newScale := w.currentNativeScale(hwnd)
	w.mu.Lock()
	oldScale := w.scale
	if newScale > 0 {
		w.scale = newScale
	}
	suppress := w.suppressDPIBounds || w.accessoryParent != nil || w.options.Role == WindowRoleScreenshot
	w.mu.Unlock()

	if !suppress && oldScale > 0 && newScale > 0 && math.Abs(float64(newScale-oldScale)) >= 1e-4 {
		w.damageHistory.reset()
		w.drawings.reset()
		if !win.IsIconic(hwnd) {
			var rect win.RECT
			if win.GetWindowRect(hwnd, &rect) {
				if scaled, ok := windowsScaledRectForDisplayChange(rect, oldScale, newScale); ok {
					w.mu.Lock()
					w.suppressDPIBounds = true
					w.mu.Unlock()
					win.SetWindowPos(
						hwnd,
						0,
						scaled.Left, scaled.Top,
						scaled.Right-scaled.Left, scaled.Bottom-scaled.Top,
						win.SWP_NOACTIVATE|win.SWP_NOZORDER,
					)
					w.mu.Lock()
					w.suppressDPIBounds = false
					w.mu.Unlock()
				}
			}
		}
		if err := w.applyCornerRadius(); err != nil {
			w.setRunError(err)
		}
		win.InvalidateRect(hwnd, nil, false)
	}
	w.options.notifyDisplayChanged()
}

// windowsDisplayForLogicalBounds shares native placement's physical-overlap rule with layout.
// Comparing logical anchor points alone can incorrectly favor the primary display at mixed DPI.
func windowsDisplayForLogicalBounds(bounds Rect, displays []screen.Display) screen.Display {
	var best screen.Display
	var bestArea float64
	for _, display := range displays {
		if display.Scale <= 0 || display.PixelBounds.IsEmpty() {
			continue
		}
		scale := float32(display.Scale)
		left, top := float64(bounds.X*scale), float64(bounds.Y*scale)
		right, bottom := float64((bounds.X+bounds.Width)*scale), float64((bounds.Y+bounds.Height)*scale)
		pixels := display.PixelBounds
		overlapWidth := math.Max(0, math.Min(right, float64(pixels.Right()))-math.Max(left, float64(pixels.X)))
		overlapHeight := math.Max(0, math.Min(bottom, float64(pixels.Bottom()))-math.Max(top, float64(pixels.Y)))
		if area := overlapWidth * overlapHeight; area > bestArea {
			bestArea, best = area, display
		}
	}
	return best
}

// monitorScale returns the effective DPI scale for one monitor.
func monitorScale(monitor win.HMONITOR) float32 {
	if getDPIForMonitor.Find() == nil {
		var dpiX uint32
		var dpiY uint32
		result, _, _ := getDPIForMonitor.Call(uintptr(monitor), 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
		if int32(result) == 0 && dpiX > 0 {
			return float32(dpiX) / 96
		}
	}
	return 1
}

// showNative combines renderer restoration, show, foreground activation, and keyboard focus into one epoch.
func (w *platformWindow) showNative() (FocusEpoch, error) {
	w.cancelExpansion()
	w.stopForegroundRestoreTimers()
	w.stopActivationConfirmTimers()
	if w.rendererTrimTimer != nil {
		w.rendererTrimTimer.Stop()
		w.rendererTrimTimer = nil
	}
	w.stopRendererCacheClearTimer()
	if w.renderer == nil {
		return w.focus.epoch, errors.New("window is closed")
	}
	warmUtilityShow := !w.focus.visible && w.focus.epoch != 0 && w.options.Role == WindowRoleUtility &&
		!w.options.Nonactivating && w.renderer.handle != nil
	if w.renderer.handle == nil {
		if err := w.renderer.recreate(); err != nil {
			return w.focus.epoch, fmt.Errorf("restore renderer: %w", err)
		}
	}
	if w.focus.active {
		// Starting a new focus epoch is not a real focus loss.
		w.focus.active = false
	}
	w.stopBlurChecks()
	w.focus.epoch++
	w.mu.Lock()
	w.focus.visible = true
	w.mu.Unlock()
	w.focus.activationConfirmed = false
	w.focus.blurGuardUntil = time.Now().Add(windowBlurGuardDuration)

	foreground := win.GetForegroundWindow()
	if foreground != 0 && !w.isWithinFocusDomain(foreground) {
		ime.CaptureInputMethodBeforeActivation()
		w.focus.previousForeground = normalizeRootWindow(foreground)
		w.focus.restorePreviousOnHide = true
	}

	showCommand := int32(win.SW_SHOW)
	if win.IsIconic(w.hwnd) {
		showCommand = win.SW_RESTORE
	}
	w.syncScaleFromNativeWindow()
	var client win.RECT
	var frameID uint64
	if win.GetClientRect(w.hwnd, &client) {
		// A monitor move can recreate the swap chain before this call. Render every
		// window before DWM exposes it so the launcher does not reveal an empty frame.
		frameID = w.drawFrame(w.hwnd, client)
	}
	if (warmUtilityShow || w.options.Role == WindowRoleScreenshot) && dwmFlush.Find() == nil {
		// Present1 only queues the first frame. Waiting for DWM prevents the hidden
		// composition surface from becoming visible one refresh before its content.
		result, _, _ := dwmFlush.Call()
		if warmUtilityShow && int32(result) >= 0 {
			w.options.frameMetrics.markPreparedWindowShow(frameID)
		}
	}
	if w.options.Nonactivating {
		win.ShowWindow(w.hwnd, win.SW_SHOWNOACTIVATE)
	} else {
		win.ShowWindow(w.hwnd, showCommand)
		if w.activateWindow(w.hwnd) {
			w.confirmActivation()
		}
	}
	if w.options.Topmost || w.options.Role == WindowRoleScreenshot {
		win.SetWindowPos(w.hwnd, windowsHWNDTopmost, 0, 0, 0, 0, windowsTopmostShowFlags(w.options.Nonactivating))
	} else if w.options.Role == WindowRoleDesktop {
		win.SetWindowPos(w.hwnd, windowsHWNDBottom, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE)
		if dwmSetWindowAttribute.Find() == nil {
			excluded := int32(1)
			const dwmwaExcludedFromPeek = 12
			_, _, _ = dwmSetWindowAttribute.Call(uintptr(w.hwnd), dwmwaExcludedFromPeek, uintptr(unsafe.Pointer(&excluded)), unsafe.Sizeof(excluded))
		}
	}
	if w.isWithinFocusDomain(win.GetForegroundWindow()) {
		if !w.options.Nonactivating && !w.isWithinFocusDomain(win.GetFocus()) {
			win.SetFocus(w.hwnd)
		}
		w.confirmActivation()
	} else if !w.options.Nonactivating {
		// Re-Show of an already visible launcher after Settings close often skips
		// WM_ACTIVATE, and GetForegroundWindow can still name the dying HWND.
		w.scheduleActivationConfirm()
	}
	w.synchronizeBackdropAfterShow()
	// The frame drawn before ShowWindow already presented this content; only a window that could
	// not draw it (no renderer client area yet) still needs a paint request.
	if frameID == 0 {
		win.InvalidateRect(w.hwnd, nil, false)
	}
	return w.focus.epoch, nil
}

// usesSystemBackdrop includes live theme state; authored app chrome disables Acrylic.
func (w *platformWindow) usesSystemBackdrop() bool {
	return windowsWindowUsesSystemBackdrop(w.options) && w.customCornerRadius == nil && !w.customWindowChrome
}

// synchronizeBackdropAfterShow replaces the backdrop policy cached while the HWND was hidden.
func (w *platformWindow) synchronizeBackdropAfterShow() {
	if !windowsWindowUsesSystemBackdrop(w.options) {
		return
	}
	if w.usesSystemBackdrop() && osvariant.GetCurrentPlatformVariant() == "win11" && dwmSetWindowAttribute.Find() == nil {
		backdrop := int32(dwmSystemBackdropNone)
		_, _, _ = dwmSetWindowAttribute.Call(uintptr(w.hwnd), dwmwaSystemBackdrop, uintptr(unsafe.Pointer(&backdrop)), unsafe.Sizeof(backdrop))
	}
	w.applyBackdrop()
	// DWM composes this policy with the already submitted window content. Waiting
	// for a refresh here stalls the UI thread after ShowWindow, delaying query focus
	// and input handling without preparing any additional pixels for the first frame.
}

// hideNative ends the current epoch and only restores a foreground window Wox still owns.
func (w *platformWindow) hideNative() {
	w.cancelExpansion()
	if !w.focus.visible {
		return
	}

	w.stopBlurChecks()
	shouldRestore := w.focus.restorePreviousOnHide && w.isWithinFocusDomain(win.GetForegroundWindow())
	previous := w.focus.previousForeground
	w.stopForegroundRestoreTimers()
	w.stopActivationConfirmTimers()
	w.mu.Lock()
	w.focus.visible = false
	w.mu.Unlock()
	w.focus.activationConfirmed = false
	w.focus.restorePreviousOnHide = false
	w.focus.previousForeground = 0
	w.setActive(false)
	_ = w.stopAnimationFrames()
	if w.nativeFilePreview != nil {
		// SW_HIDE on an owner does not hide owned WS_POPUP windows automatically.
		_ = w.nativeFilePreview.hide()
	}
	win.ShowWindow(w.hwnd, win.SW_HIDE)
	w.renderer.clearSprites()
	w.scheduleRendererCacheClear()
	w.scheduleRendererTrim()

	if shouldRestore && isRestorableForegroundWindow(previous) {
		w.activateWindow(previous)
		w.scheduleForegroundRestore(previous)
	}
}

// scheduleRendererCacheClear releases transient GPU and text caches once the window stays hidden.
// Clearing on every hide made the next show re-upload icons and re-shape every label.
func (w *platformWindow) scheduleRendererCacheClear() {
	w.stopRendererCacheClearTimer()
	epoch := w.focus.epoch
	w.rendererCacheClearTimer = time.AfterFunc(windowsRendererCacheClearDelay, func() {
		_ = w.call(windowCommand{kind: windowCommandClearRendererCache, epoch: epoch})
	})
}

func (w *platformWindow) stopRendererCacheClearTimer() {
	if w.rendererCacheClearTimer != nil {
		w.rendererCacheClearTimer.Stop()
		w.rendererCacheClearTimer = nil
	}
}

// scheduleRendererTrim gives every hidden native lifetime the same delayed GPU cleanup.
func (w *platformWindow) scheduleRendererTrim() {
	if w.rendererTrimTimer != nil {
		w.rendererTrimTimer.Stop()
	}
	w.rendererTrimTimer = time.AfterFunc(windowsRendererTrimDelay, func() {
		_ = w.call(windowCommand{kind: windowCommandTrimRenderer})
	})
}

// stopForegroundRestoreTimers cancels retries from an earlier hide before a new focus epoch starts.
func (w *platformWindow) stopForegroundRestoreTimers() {
	for index, timer := range w.foregroundRestoreTimers {
		if timer != nil {
			timer.Stop()
			w.foregroundRestoreTimers[index] = nil
		}
	}
}

// stopActivationConfirmTimers cancels a previous show's deferred focus confirmation.
func (w *platformWindow) stopActivationConfirmTimers() {
	for index, timer := range w.activationConfirmTimers {
		if timer != nil {
			timer.Stop()
			w.activationConfirmTimers[index] = nil
		}
	}
}

// scheduleActivationConfirm retries native focus confirmation after a show that skipped WM_ACTIVATE.
func (w *platformWindow) scheduleActivationConfirm() {
	w.stopActivationConfirmTimers()
	delays := [...]time.Duration{windowsForegroundRestoreDelay1, windowsForegroundRestoreDelay2}
	for index, delay := range delays {
		w.activationConfirmTimers[index] = time.AfterFunc(delay, func() {
			_ = w.call(windowCommand{kind: windowCommandConfirmActivation})
		})
	}
}

// scheduleForegroundRestore retries activation after Windows finishes processing the hide transition.
func (w *platformWindow) scheduleForegroundRestore(hwnd win.HWND) {
	delays := [...]time.Duration{windowsForegroundRestoreDelay1, windowsForegroundRestoreDelay2}
	for index, delay := range delays {
		w.foregroundRestoreTimers[index] = time.AfterFunc(delay, func() {
			_ = w.call(windowCommand{kind: windowCommandRestoreForeground, foreground: hwnd})
		})
	}
}

// Detaching input queues can leave the UI thread active without a subsequent
// WM_ACTIVATE or WM_KILLFOCUS. Watch only the show that needed the attachment.
func (w *platformWindow) watchAttachedForeground() {
	hook, err := win.SetWinEventHook(win.EVENT_SYSTEM_FOREGROUND, win.EVENT_SYSTEM_FOREGROUND, 0, onWindowsForegroundEvent, 0, 0, win.WINEVENT_OUTOFCONTEXT)
	if err != nil {
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("windows focus: cannot watch foreground changes: %v", err))
		return
	}
	w.focus.foregroundHook = hook
}

// Each show owns its foreground hook and any deferred native blur.
func (w *platformWindow) stopBlurChecks() {
	if w.focus.blurGuardTimer != nil {
		w.focus.blurGuardTimer.Stop()
		w.focus.blurGuardTimer = nil
	}
	if w.focus.foregroundHook != 0 {
		win.UnhookWinEvent(w.focus.foregroundHook)
		w.focus.foregroundHook = 0
	}
}

// An out-of-context hook runs on our UI thread. Let ordinary focus messages and
// the show guard settle before checking whether Windows missed the deactivation.
func onWindowsForegroundEvent(hook win.HWINEVENTHOOK, _ uint32, hwnd win.HWND, _, _ int32, _, _ uint32) uintptr {
	if hwnd == 0 {
		return 0
	}
	nativeWindows.Range(func(_, value any) bool {
		w := value.(*platformWindow)
		if w.focus.foregroundHook != hook {
			return true
		}
		if w.focus.active && !w.isWithinFocusDomain(hwnd) && !w.nativeDialogActive && !w.fileDragActive {
			epoch := w.focus.epoch
			time.AfterFunc(time.Until(w.focus.blurGuardUntil), func() {
				_ = w.call(windowCommand{kind: windowCommandCheckForeground, epoch: epoch, foreground: hwnd})
			})
		}
		return false
	})
	return 0
}

// Ignore delayed events after a re-show, a focus return, or a normal deactivation.
func (w *platformWindow) checkAttachedForeground(epoch FocusEpoch, event, foreground, threadActive win.HWND) {
	if w.focus.foregroundHook == 0 || w.focus.epoch != epoch || !w.focus.active {
		return
	}
	if foreground == 0 || event != foreground || !w.isWithinFocusDomain(threadActive) {
		return
	}
	w.handleBlur(foreground)
}

// confirmActivation only accepts focus after Windows reports this focus domain as foreground.
func (w *platformWindow) confirmActivation() {
	if !w.focus.visible || (w.hwnd != 0 && win.IsIconic(w.hwnd)) || !w.isWithinFocusDomain(win.GetForegroundWindow()) {
		return
	}
	w.focus.activationConfirmed = true
	w.setActive(true)
}

// The original target may be unknown or focus may have returned during the guard.
// Use the current foreground and leave a newer show's timer untouched.
func (w *platformWindow) checkGuardedBlur(epoch FocusEpoch, foreground win.HWND) {
	if w.focus.epoch != epoch || w.focus.blurGuardTimer == nil {
		return
	}
	w.focus.blurGuardTimer = nil
	if w.focus.active && foreground != 0 {
		w.handleBlur(foreground)
	}
}

// handleBlur filters internal focus transfers and transient activation changes.
func (w *platformWindow) handleBlur(nextWindow win.HWND) {
	if !w.focus.visible || w.nativeDialogActive || w.fileDragActive || w.isWithinFocusDomain(nextWindow) || isNonactivatingNativeWindow(nextWindow) {
		return
	}
	if !w.focus.activationConfirmed {
		return
	}
	if time.Now().Before(w.focus.blurGuardUntil) {
		// Windows can send several deactivation messages for one click and
		// none after the guard expires. Recheck once on the UI thread.
		if w.focus.active && w.focus.blurGuardTimer == nil {
			epoch := w.focus.epoch
			w.focus.blurGuardTimer = time.AfterFunc(time.Until(w.focus.blurGuardUntil), func() {
				_ = w.call(windowCommand{kind: windowCommandCheckGuardedBlur, epoch: epoch})
			})
		}
		return
	}

	if w.focus.active {
		foreground := win.GetForegroundWindow()
		var nextPID, foregroundPID uint32
		if nextWindow != 0 {
			win.GetWindowThreadProcessId(nextWindow, &nextPID)
		}
		if foreground != 0 {
			win.GetWindowThreadProcessId(foreground, &foregroundPID)
		}
		util.GetLogger().Debug(context.Background(), fmt.Sprintf("windows focus lost: hwnd=%#x epoch=%d next=%#x nextPID=%d foreground=%#x foregroundPID=%d hideOnBlur=%t",
			w.hwnd, w.focus.epoch, nextWindow, nextPID, foreground, foregroundPID, w.options.HideOnBlur))
	}
	w.focus.restorePreviousOnHide = false
	w.focus.previousForeground = 0
	w.setActive(false)
	if w.options.HideOnBlur {
		w.hideNative()
	}
}

// withOwnedNativeDialog marks a Wox-owned modal picker so nested WM_KILLFOCUS
// and WM_ACTIVATE messages do not hide the launcher.
func (w *platformWindow) withOwnedNativeDialog(fn func() windowCommandResult) windowCommandResult {
	w.nativeDialogActive = true
	defer func() { w.nativeDialogActive = false }()
	return fn()
}

func (w *platformWindow) setActive(active bool) {
	if w.focus.active == active {
		return
	}
	w.focus.active = active
	if w.options.OnFocus != nil {
		w.options.OnFocus(FocusEvent{Epoch: w.focus.epoch, Active: active})
	}
}

// isWithinFocusDomain treats child and owned native windows as internal focus transfers.
func (w *platformWindow) isWithinFocusDomain(candidate win.HWND) bool {
	if candidate == 0 || w.hwnd == 0 {
		return false
	}
	selfRoot := normalizeRootWindow(w.hwnd)
	candidateRoot := normalizeRootWindow(candidate)
	return selfRoot == candidateRoot || win.IsChild(selfRoot, candidate) || win.IsChild(selfRoot, candidateRoot)
}

const (
	windowsHWNDTopmost   = win.HWND(^uintptr(0))
	windowsHWNDNoTopmost = win.HWND(^uintptr(0) - 1)
	windowsHWNDBottom    = win.HWND(1)
)

// setTopmostNative toggles WS_EX_TOPMOST and restacks the HWND without activating it.
func (w *platformWindow) setTopmostNative(enabled bool) error {
	if w.hwnd == 0 {
		return errors.New("window is closed")
	}
	w.options.Topmost = enabled
	exStyle := win.GetWindowLong(w.hwnd, win.GWL_EXSTYLE)
	if enabled {
		exStyle |= win.WS_EX_TOPMOST
	} else {
		exStyle &^= win.WS_EX_TOPMOST
	}
	win.SetWindowLong(w.hwnd, win.GWL_EXSTYLE, exStyle)
	insertAfter := windowsHWNDNoTopmost
	if enabled {
		insertAfter = windowsHWNDTopmost
	} else if w.options.Role == WindowRoleDesktop {
		insertAfter = windowsHWNDBottom
	}
	win.SetWindowPos(w.hwnd, insertAfter, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
	if w.nativeFilePreview != nil {
		_ = w.nativeFilePreview.setTopmost(enabled)
	}
	return nil
}

// windowsTopmostShowFlags raises a just-shown topmost window. Nonactivating
// overlays keep SWP_NOACTIVATE so tooltips cannot steal launcher focus and
// trigger hide-on-lost-focus.
func windowsTopmostShowFlags(nonactivating bool) uint32 {
	flags := uint32(win.SWP_NOMOVE | win.SWP_NOSIZE)
	if nonactivating {
		flags |= win.SWP_NOACTIVATE
	}
	return flags
}

// isNonactivatingNativeWindow reports Wox tooltip and recording chrome that must
// not count as a real focus loss. Those HWNDs are not owned by the launcher, so
// isWithinFocusDomain cannot see them.
func isNonactivatingNativeWindow(hwnd win.HWND) bool {
	if hwnd == 0 {
		return false
	}
	value, ok := nativeWindows.Load(uintptr(hwnd))
	if !ok {
		return false
	}
	window, ok := value.(*platformWindow)
	return ok && window != nil && window.options.Nonactivating
}

func normalizeRootWindow(hwnd win.HWND) win.HWND {
	if hwnd == 0 {
		return 0
	}
	root := win.GetAncestor(hwnd, win.GA_ROOTOWNER)
	if root == 0 {
		return hwnd
	}
	return root
}

// isRestorableForegroundWindow rejects stale or minimized targets captured before Wox was shown.
func isRestorableForegroundWindow(hwnd win.HWND) bool {
	if hwnd == 0 {
		return false
	}
	result, _, _ := isWindowProc.Call(uintptr(hwnd))
	return result != 0 && !win.IsIconic(hwnd)
}

// activateWindow mirrors the old Flutter focus handoff with direct, thread-input, and permission fallbacks.
func (w *platformWindow) activateWindow(hwnd win.HWND) bool {
	if hwnd == 0 {
		return false
	}
	if win.SetForegroundWindow(hwnd) {
		// External apps own their child-editor focus; only focus Wox's own surface.
		if _, owned := nativeWindows.Load(uintptr(hwnd)); owned {
			win.SetFocus(hwnd)
		}
		win.BringWindowToTop(hwnd)
		return true
	}

	// Preserve the owned-window fallback's foreground-to-current attachment order.
	// The target already belongs to this UI thread after Settings close or a smoke Show.
	attachment := utilwindow.AttachThreadInput(0, utilwindow.QueuesToCurrentThread)
	attached := attachment.ForegroundAttached()
	win.SetForegroundWindow(hwnd)
	if _, owned := nativeWindows.Load(uintptr(hwnd)); owned {
		win.SetFocus(hwnd)
	}
	win.BringWindowToTop(hwnd)
	attachment.Close()
	if attached && hwnd == w.hwnd && w.options.Role == WindowRoleUtility {
		w.watchAttachedForeground()
	}
	if normalizeRootWindow(win.GetForegroundWindow()) == normalizeRootWindow(hwnd) {
		return true
	}

	// Windows can still reject the request while the hide/show activation transition is settling.
	_, _, _ = allowSetForegroundWindow.Call(uintptr(^uint32(0)))
	win.SetForegroundWindow(hwnd)
	win.BringWindowToTop(hwnd)
	return normalizeRootWindow(win.GetForegroundWindow()) == normalizeRootWindow(hwnd)
}

// resizeClientSurface reconciles the swap chain with the visible client after
// WM_SIZE or cancellation of a prepared expansion.
func (w *platformWindow) resizeClientSurface(width, height int) bool {
	w.damageHistory.reset()
	err := w.renderer.resize(width, height)
	if isRecoverableRendererError(err) {
		err = w.recoverWindowsRenderer(err)
		if err == nil {
			win.InvalidateRect(w.hwnd, nil, false)
		}
	}
	if err != nil {
		w.setRunError(err)
		win.PostMessage(w.hwnd, windowForceCloseMessage, 0, 0)
		return false
	}
	return true
}

// Coalesce ordinary WM_PAINTs before building a frame. Show and resize
// submissions bypass this path and the expansion worker owns its signal.
func (w *platformWindow) deferBackloggedPaint() bool {
	if w.renderer == nil || w.expansionWaiting || w.options.PassThroughTransparent || !w.renderer.frameQueue.paintBacklogged() {
		return false
	}
	if w.requestAnimationFrame() != nil {
		return false
	}
	// BeginPaint consumed this update. Even if a partial invalidation beats
	// the scheduled full repaint, both buffers must recover the missed area.
	w.damageHistory.reset()
	return true
}

// drawFrame rebuilds the minimal display list only when Windows requests a paint.
func (w *platformWindow) drawFrame(hwnd win.HWND, paint win.RECT) uint64 {
	if w.renderer == nil || w.renderer.handle == nil || win.IsIconic(hwnd) {
		return 0
	}

	var client win.RECT
	if !win.GetClientRect(hwnd, &client) {
		return 0
	}
	pixelSize := PixelSize{
		Width:  int(client.Right - client.Left),
		Height: int(client.Bottom - client.Top),
	}
	if w.options.AsyncHeightExpansion && (w.renderer.width != pixelSize.Width || w.renderer.height != pixelSize.Height) {
		if !w.resizeClientSurface(pixelSize.Width, pixelSize.Height) {
			return 0
		}
	}
	scale := w.scale
	if scale <= 0 {
		scale = 1
	}
	currentDamage, currentFull := windowsPaintDamage(paint, client, scale)
	previous := w.damageHistory
	// After a discarded flip the old front buffer needs a complete repair
	// as well, even if a smaller WM_PAINT overtakes the requested redraw.
	damage := w.damageHistory.accumulate(currentDamage, currentFull || !previous.valid)
	if w.options.PassThroughTransparent {
		// A changing native region can reduce the paint rectangle; keep the alpha mask complete.
		damage = Rect{}
	}
	displayList := w.buildWindowsDisplayList(pixelSize, scale, damage)
	// Diff the current submission before accumulating the previous buffer's
	// missed damage. A history reset invalidates both retained back buffers.
	var second Rect
	if previous.valid && w.damageHistory.valid && !w.options.PassThroughTransparent {
		second = resolveWindowsAnimationDamage(displayList, &w.drawings, previous, &w.damageHistory, scale, w.accessoryParent != nil)
	}
	err := w.renderWindowsDisplayList(displayList, scale, second)
	if err == errWindowsPresentBusy {
		// The flip did not happen. Both the next paint and its buffer repair
		// must cover the whole surface, even if a newer pose arrives first.
		w.damageHistory.reset()
		w.drawings.reset()
		_ = w.requestAnimationFrame()
		return 0
	}
	if isRecoverableRendererError(err) {
		if err = w.recoverWindowsRenderer(err); err == nil {
			displayList = w.buildWindowsDisplayList(pixelSize, scale, Rect{})
			err = w.renderWindowsDisplayList(displayList, scale, Rect{})
		}
	}
	if err != nil {
		w.setRunError(err)
		win.PostMessage(hwnd, windowForceCloseMessage, 0, 0)
		return 0
	} else if w.options.PassThroughTransparent {
		if err := w.updateTransparentInputRegion(displayList, pixelSize, scale); err != nil {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("update transparent input region: %v", err))
		}
	}
	if !w.options.PassThroughTransparent && w.damageHistory.valid {
		w.drawings.remember(displayList, scale, "")
	} else {
		w.drawings.reset()
	}
	return displayList.frameID
}

// recoverWindowsRenderer replaces device-bound resources after a recoverable GPU failure.
func (w *platformWindow) recoverWindowsRenderer(cause error) error {
	util.GetLogger().Warn(context.Background(), fmt.Sprintf("recovering Windows renderer after device loss: %s", cause.Error()))
	if w.webView != nil {
		w.clearWebViewPointerState()
		w.webView.Close()
		w.webView = nil
	}
	if err := w.renderer.recreate(); err != nil {
		return fmt.Errorf("%v; recreate renderer: %w", cause, err)
	}
	w.damageHistory.reset()
	return nil
}

// buildWindowsDisplayList rebuilds a frame so device recovery can retry with full damage.
func (w *platformWindow) buildWindowsDisplayList(pixelSize PixelSize, scale float32, damage Rect) *DisplayList {
	displayList := &w.frameDisplayList
	displayList.reset()
	size := Size{Width: float32(pixelSize.Width) / scale, Height: float32(pixelSize.Height) / scale}
	if w.renderer != nil && !w.renderer.spritesDisabled && !w.options.PassThroughTransparent {
		displayList.compositorSize = size
		displayList.layerCompositor = true
		displayList.bitmapLayers = true
	}
	if w.options.frameMetrics != nil {
		displayList.frameID = w.options.frameMetrics.beginFrame(size)
	}
	if w.options.OnFrame != nil {
		w.options.OnFrame(displayList, FrameInfo{
			Size:      size,
			PixelSize: pixelSize,
			Scale:     scale,
			Damage:    damage,
		})
	}
	// A partial command stream may have culled the rest of the old field.
	if w.renderer != nil && displayList.spritePlanes() != w.renderer.spritePlanes && damage.Width > 0 && damage.Height > 0 {
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.dropFrame(displayList.frameID)
		}
		w.damageHistory.reset()
		return w.buildWindowsDisplayList(pixelSize, scale, Rect{})
	}
	return displayList
}

// A wide accessory can animate both ends while leaving its center untouched.
// Preserve the union for transitions back to one clip. Only split when both
// buffers have known footprints and rounding out to pixels leaves a gap.
func (h *bufferDamageHistory) accumulatePair(left, right Rect, size Size, scale float32) (Rect, Rect) {
	if left.X > right.X {
		left, right = right, left
	}
	old := h.previousPair
	h.accumulate(unionRects(left, right), false)
	h.previousPair = [2]Rect{left, right}
	if old[0].Width == 0 {
		return Rect{}, Rect{}
	}
	left, right = unionRects(left, old[0]), unionRects(right, old[1])
	if right.X-left.X-left.Width < 2/scale || left.Width*left.Height+right.Width*right.Height > size.Width*size.Height*.65 {
		return Rect{}, Rect{}
	}
	return left, right
}

// resolveWindowsAnimationDamage narrows a retained frame to one clip or, for a top
// accessory whose two separated animated ends would merge past 65% of the strip,
// splits the repaint into two horizontal regions (including TrackDrawingDamage frames).
func resolveWindowsAnimationDamage(displayList *DisplayList, history *drawingHistory, previous bufferDamageHistory, current *bufferDamageHistory, scale float32, isTopAccessory bool) Rect {
	var parts [16]Rect
	changes := history.changes(displayList, scale, "", parts[:0])
	changed := displayList.drawingBounds(changes, scale)
	viewportArea := displayList.compositorSize.Width * displayList.compositorSize.Height
	if isTopAccessory && len(changes) == 2 && displayList.NativeDamage() == (Rect{}) &&
		len(displayList.floatingMaterials) == 0 && displayList.caretCapture == 0 &&
		(changed.Width == 0 || changed.Width*changed.Height > viewportArea*.65) {
		first, second := previous.accumulatePair(changes[0], changes[1], displayList.compositorSize, scale)
		displayList.SetNativeDamage(first)
		*current = previous
		return second
	}
	if changed.Width > 0 {
		repair := previous.accumulate(changed, false)
		// Two disjoint movements can span a blur when merged into one scissor.
		if !displayList.overlapsMaterial(repair, scale) {
			displayList.SetNativeDamage(repair)
			*current = previous
		}
	}
	return Rect{}
}

// A prepared resize resets damage history and must finish synchronously.
// A visible accessory can replace a partial animation with a newer pose.
func (w *platformWindow) canDeferAccessoryPresent(list *DisplayList) bool {
	return w.accessoryParent != nil && w.focus.visible && !w.options.PassThroughTransparent &&
		w.damageHistory.valid && list.trackAnimation && list.NativeDamage() != (Rect{})
}

// Retry the same frame without promotion if the system rejects a plane.
func (w *platformWindow) renderWindowsDisplayList(displayList *DisplayList, scale float32, second Rect) error {
	nativeStart := time.Now()
	err := w.renderer.renderFrame(displayList, scale, w.canDeferAccessoryPresent(displayList), second)
	if errors.Is(err, errWindowsSpriteFallback) {
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.dropFrame(displayList.frameID)
		}
		w.damageHistory.reset()
		second = Rect{}
		displayList = w.buildWindowsDisplayList(PixelSize{Width: w.renderer.width, Height: w.renderer.height}, scale, Rect{})
		err = w.renderer.render(displayList, scale)
	}
	presentCost := w.renderer.lastPresentCost
	encodeCost := time.Since(nativeStart)
	if presentCost >= 0 {
		encodeCost = max(0, encodeCost-presentCost)
	}
	if w.options.frameMetrics != nil {
		if err == nil && w.options.frameMetrics.trace.Load() != nil {
			var clips []Rect
			if damage := displayList.NativeDamage(); damage.Width > 0 && damage.Height > 0 {
				clips = []Rect{damage}
				if second.Width > 0 {
					clips = append(clips, second)
				}
			}
			w.options.frameMetrics.traceRaster(displayList.frameID, clips, false)
		}
		resources := w.renderer.resourceStats()
		w.options.frameMetrics.recordRendererResources(displayList.frameID, resources)
		if err == errWindowsPresentBusy {
			w.options.frameMetrics.finishBackpressuredFrame(displayList.frameID, encodeCost, presentCost)
		} else {
			w.options.frameMetrics.finishNativeFrame(displayList.frameID, encodeCost, presentCost, err == nil)
		}
	}
	if err == nil && w.renderer.hasIdleResources() {
		w.rendererIdleDeadline = time.Now().Add(windowsRendererIdleDelay)
		if w.rendererIdleTimer == nil {
			w.rendererIdleTimer = time.AfterFunc(windowsRendererIdleDelay, func() {
				if result := w.call(windowCommand{kind: windowCommandReleaseIdleResources}); result.err != nil {
					util.GetLogger().Warn(context.Background(), result.err.Error())
				}
			})
		} else {
			w.rendererIdleTimer.Reset(windowsRendererIdleDelay)
		}
	}
	return err
}

func windowsPaintDamage(paint, client win.RECT, scale float32) (Rect, bool) {
	if scale <= 0 || paint.Right <= paint.Left || paint.Bottom <= paint.Top || (paint.Left <= client.Left && paint.Top <= client.Top && paint.Right >= client.Right && paint.Bottom >= client.Bottom) {
		return Rect{}, true
	}
	return Rect{X: float32(paint.Left) / scale, Y: float32(paint.Top) / scale, Width: float32(paint.Right-paint.Left) / scale, Height: float32(paint.Bottom-paint.Top) / scale}, false
}

// windowsUpdateRect reads the update region before BeginPaint validates it.
func windowsUpdateRect(hwnd win.HWND) (win.RECT, bool) {
	var rect win.RECT
	result, _, _ := getUpdateRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rect)), 0)
	return rect, result != 0
}

// destroyNativeResources releases GPU state before invalidating the HWND-backed command queue.
func (w *platformWindow) destroyNativeResources() {
	w.stopBlurChecks()
	w.stopForegroundRestoreTimers()
	w.stopRendererCacheClearTimer()
	if w.rendererIdleTimer != nil {
		w.rendererIdleTimer.Stop()
		w.rendererIdleTimer = nil
	}
	w.a11yPayloadBuf = nil
	w.a11ySynced = false
	w.frameDisplayList.release()
	w.drawings.reset()
	if w.rendererTrimTimer != nil {
		w.rendererTrimTimer.Stop()
		w.rendererTrimTimer = nil
	}
	if w.nativeFilePreview != nil {
		w.nativeFilePreview.destroy()
		w.nativeFilePreview = nil
	}
	if w.webView != nil {
		w.clearWebViewPointerState()
		w.webView.Close()
		w.webView = nil
	}
	if w.renderer != nil {
		w.renderer.destroy()
		w.renderer = nil
	}
	w.destroyWindowIcons()
	_ = w.stopAnimationFrames()

	w.mu.Lock()
	w.hwnd = 0
	pending := w.pending
	w.pending = nil
	w.mu.Unlock()
	close(w.done)
	for _, command := range pending {
		command.reply <- windowCommandResult{err: errors.New("window closed before command completed")}
	}
	w.closedOnce.Do(func() {
		if w.options.OnClosed != nil {
			w.options.OnClosed()
		}
	})
}

func (w *platformWindow) setRunError(err error) {
	if err == nil {
		return
	}
	platformRuntime.Lock()
	if platformRuntime.runErr == nil {
		platformRuntime.runErr = err
	}
	platformRuntime.Unlock()
}

// Windows reads the preference when creating D3D devices.
func platformConfigureSoftwareRendering(bool) {}

// showInactive suppresses activation only during the UI-thread show operation.
func (w *platformWindow) showInactive() (epoch FocusEpoch, err error) {
	dispatchErr := platformCall(func() {
		previous := w.options.Nonactivating
		w.options.Nonactivating = true
		defer func() { w.options.Nonactivating = previous }()
		epoch, err = w.showNative()
	})
	if dispatchErr != nil {
		return 0, dispatchErr
	}
	return
}

// focusWindow asserts keyboard focus on an already-visible window.
func (w *platformWindow) focusWindow() error {
	_, err := w.show()
	return err
}
