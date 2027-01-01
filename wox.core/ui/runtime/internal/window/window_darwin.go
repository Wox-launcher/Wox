//go:build darwin

package window

/*
#cgo CFLAGS: -fblocks -Wno-deprecated-declarations
#cgo LDFLAGS: -framework Cocoa -framework CoreImage -framework Carbon -framework QuartzCore -framework CoreText -framework CoreGraphics -framework CoreVideo -framework IOSurface -framework WebKit -framework Accelerate
#include <stdlib.h>
#include "native_darwin.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"runtime/cgo"
	"strings"
	"sync"
	"time"
	"unsafe"

	webviewruntime "wox/ui/runtime/internal/webview"
	"wox/util"
	"wox/util/browser"
	"wox/util/clipboard"
)

const (
	darwinSurfaceAcquireRetries        = 3
	darwinSurfaceBusyRetryBaseDelay    = 16 * time.Millisecond
	darwinSurfaceBusyFastRetryMaxDelay = 64 * time.Millisecond
	darwinSurfaceBusyFastRetryCount    = 4
	darwinSurfaceBusySlowRetryDelay    = 250 * time.Millisecond
)

type darwinRunState struct {
	start     func() error
	err       error
	mu        sync.Mutex
	accepting bool
	windows   []*platformWindow
}

var darwinRuntime struct {
	sync.Mutex
	current *darwinRunState
}

type platformWindow struct {
	mu                    sync.Mutex
	renderMu              sync.Mutex
	mainOwnsRenderer      bool // AppKit thread only, including nested window delegate callbacks.
	run                   *darwinRunState
	native                *C.WoxDarwinWindow
	options               WindowOptions
	handle                cgo.Handle
	closing               bool
	closed                bool
	renderErr             error
	fontFamily            string
	renderWake            chan struct{}
	renderStop            chan struct{}
	renderDone            chan struct{}
	renderStopped         bool
	renderErrLogged       bool
	pendingFrame          *darwinRenderFrame
	layerCache            darwinLayerCache   // Guarded by renderMu.
	backCache, frontCache darwinSpriteSlot   // Guarded by renderMu.
	spritePlanes          SpritePlane        // Last submitted IOSurface, guarded by renderMu.
	animationFrame        *darwinRenderFrame // Also guarded by renderMu.
	spareDisplayList      *DisplayList
	acceptDisplayList     bool
	pendingDamage         Rect
	damagePending         bool
	fullDamage            bool
	surfaceBusyRetryTimer *time.Timer
	surfaceBusyRetryCount int
	surfaceBusyRetryFn    func()
	webView               *webviewruntime.Controller
	webViewActionHotkey   string

	nativeFilePreviewGeneration uint64
	nativeFilePreviewOcclusion  Rect
}

type darwinRenderFrame struct {
	frame                 FrameInfo
	displayList           *DisplayList
	fontFamily            string
	buildCost             time.Duration
	surfaceRetriesLeft    int
	retainedScenes        int
	imageLayerEnd         int
	coalescedFrameCount   uint64
	firstCoalescedFrameID uint64
	lastCoalescedFrameID  uint64
}

// A busy surface can put the same frame back in the queue. Keep its
// references across retries, but never pin scenes for damage history.
func (f *darwinRenderFrame) retainScenes() bool {
	for _, layer := range f.displayList.layers {
		if layer.scene == nil || !layer.scene.retain() {
			f.releaseScenes()
			return false
		}
		f.retainedScenes++
	}
	return true
}

// Drop frame ownership before recycling the list or forgetting a queued frame.
func (f *darwinRenderFrame) releaseScenes() {
	for f != nil && f.retainedScenes > 0 {
		f.retainedScenes--
		f.displayList.layers[f.retainedScenes].scene.release()
	}
}

// AppKit requires the package's main goroutine to remain on the process main thread.
func init() {
	runtime.LockOSThread()
}

func platformRun(start func() error) error {
	return runDarwin(start, 0)
}

// RunTask services AppKit on the main thread while a worker owns the lifetime of the loop.
func RunTask(task func() error) error {
	done := make(chan error, 1)
	err := runDarwin(func() error {
		go func() {
			done <- task()
			C.wox_darwin_stop_run_loop()
		}()
		return nil
	}, 1)
	if err != nil {
		return err
	}
	return <-done
}

// Both loop lifetimes use the same AppKit application and main-thread dispatcher.
func runDarwin(start func() error, taskOwned C.int32_t) error {
	state := &darwinRunState{start: start, accepting: true}
	darwinRuntime.Lock()
	if darwinRuntime.current != nil {
		darwinRuntime.Unlock()
		return errors.New("woxui: Run is already active on macOS")
	}
	darwinRuntime.current = state
	darwinRuntime.Unlock()
	defer func() {
		darwinRuntime.Lock()
		darwinRuntime.current = nil
		darwinRuntime.Unlock()
	}()

	handle := cgo.NewHandle(state)
	result := C.wox_darwin_run(C.uintptr_t(handle), taskOwned)
	handle.Delete()

	if state.err != nil {
		return state.err
	}
	if result == -2 {
		return errors.New("woxui: Run must be called from the process main goroutine on macOS")
	}
	if result != 0 {
		return fmt.Errorf("woxui: AppKit event loop failed with status %d", int32(result))
	}
	return nil
}

func platformCall(fn func()) error {
	darwinRuntime.Lock()
	running := darwinRuntime.current != nil
	darwinRuntime.Unlock()
	if !running {
		// dispatch_sync waits on the AppKit main queue. Without Run, that queue
		// never drains because the process main thread stays in the Go runtime.
		return errors.New("woxui: AppKit runtime is not running")
	}
	handle := cgo.NewHandle(fn)
	defer handle.Delete()
	if C.wox_darwin_call(C.uintptr_t(handle)) != 0 {
		return errors.New("woxui: AppKit runtime is not running")
	}
	return nil
}

// platformPost keeps the callback handle alive until the main queue consumes it.
func platformPost(fn func()) error {
	darwinRuntime.Lock()
	running := darwinRuntime.current != nil
	darwinRuntime.Unlock()
	if !running {
		return errors.New("woxui: AppKit runtime is not running")
	}
	var handle cgo.Handle
	handle = cgo.NewHandle(func() {
		defer handle.Delete()
		fn()
	})
	if C.wox_darwin_post(C.uintptr_t(handle)) != 0 {
		handle.Delete()
		return errors.New("woxui: AppKit runtime is not running")
	}
	return nil
}

func platformCursorPosition() (Point, bool) {
	darwinRuntime.Lock()
	running := darwinRuntime.current != nil
	darwinRuntime.Unlock()
	if !running {
		return Point{}, false
	}
	var x, y C.float
	if C.wox_darwin_cursor_position(&x, &y) != 0 {
		return Point{}, false
	}
	return Point{X: float32(x), Y: float32(y)}, true
}

func (r *darwinRunState) removeWindow(target *platformWindow) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, w := range r.windows {
		if w != target {
			continue
		}
		last := len(r.windows) - 1
		r.windows[i] = r.windows[last]
		r.windows[last] = nil
		r.windows = r.windows[:last]
		return
	}
}

func openPlatformWindow(options WindowOptions) (*platformWindow, error) {
	darwinRuntime.Lock()
	run := darwinRuntime.current
	darwinRuntime.Unlock()
	if run != nil {
		run.mu.Lock()
		accepting := run.accepting
		run.mu.Unlock()
		if !accepting {
			run = nil
		}
	}
	if run == nil {
		return nil, errors.New("woxui: Open must be called from Run's start callback or a UI callback on macOS")
	}

	window := &platformWindow{options: options}
	window.handle = cgo.NewHandle(window)
	title := C.CString(options.Title)
	defer C.free(unsafe.Pointer(title))

	hideOnBlur := C.int32_t(0)
	if options.HideOnBlur {
		hideOnBlur = 1
	}
	nonactivating := C.int32_t(0)
	if options.Nonactivating {
		nonactivating = 1
	}
	focusWithoutActivation := C.int32_t(0)
	if options.CanFocusWithoutActivation {
		focusWithoutActivation = 1
	}
	resizable := C.int32_t(0)
	if options.Resizable {
		resizable = 1
	}
	transparent := C.int32_t(0)
	if options.Transparent {
		transparent = 1
	}
	window.native = C.wox_darwin_window_create(
		title,
		C.float(options.Size.Width),
		C.float(options.Size.Height),
		hideOnBlur,
		C.int32_t(options.Role),
		nonactivating,
		focusWithoutActivation,
		resizable,
		transparent,
		C.float(options.AspectRatio),
		C.uintptr_t(window.handle),
	)
	if window.native == nil {
		window.handle.Delete()
		return nil, errors.New("woxui: failed to create AppKit window or native renderer")
	}
	if options.MinSize.Width > 0 || options.MinSize.Height > 0 {
		_ = C.wox_darwin_window_set_min_size(window.native, C.float(options.MinSize.Width), C.float(options.MinSize.Height))
	}
	if options.TitleBarControls != (TitleBarControls{}) {
		_ = window.setTitleBarControls(options.TitleBarControls)
	}
	if options.Topmost {
		_ = C.wox_darwin_window_set_topmost(window.native, 1)
	}
	window.webView = webviewruntime.New(&darwinWebViewDriver{window: window}, Call)
	window.startRenderWorker()
	window.run = run
	run.mu.Lock()
	run.windows = append(run.windows, window)
	run.mu.Unlock()
	return window, nil
}

func (w *platformWindow) show() (FocusEpoch, error) {
	native, err := w.openNative()
	if err != nil {
		return 0, err
	}
	epoch := C.wox_darwin_window_show(native)
	if epoch == 0 {
		return 0, errors.New("woxui: failed to show macOS window")
	}
	return FocusEpoch(epoch), nil
}

// setTitleBarControls leaves appearance and backing-pixel sizing to AppKit.
func (w *platformWindow) setTitleBarControls(controls TitleBarControls) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	var mask C.uint8_t
	if controls.Close {
		mask |= C.WOX_TITLE_BAR_CLOSE
	}
	if controls.Minimize {
		mask |= C.WOX_TITLE_BAR_MINIMIZE
	}
	if controls.Maximize {
		mask |= C.WOX_TITLE_BAR_MAXIMIZE
	}
	if C.wox_darwin_window_set_title_bar_controls(native, C.float(controls.Height), mask) != 0 {
		return errors.New("woxui: failed to update macOS caption controls")
	}
	return nil
}

// runLockedOnMain runs op with renderMu held on the AppKit main thread.
// Deadlock fix: these operations dispatch to the main thread synchronously
// inside their native calls while holding renderMu. Acquiring the lock off the
// main thread could deadlock against a main-thread UI callback that also takes
// renderMu (for example a query response applying window bounds while a hide
// that owns the lock waits for the main queue). Hopping to the main thread
// before locking keeps one lock order: renderMu is only held by the main
// thread or by the render worker, which never blocks on the main queue.
func (w *platformWindow) runLockedOnMain(op func() error) error {
	var err error
	if callErr := platformCall(func() {
		w.renderMu.Lock()
		defer w.renderMu.Unlock()
		w.mainOwnsRenderer = true
		defer func() { w.mainOwnsRenderer = false }()
		err = op()
	}); callErr != nil {
		return callErr
	}
	return err
}

func (w *platformWindow) hide() error {
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil {
			return err
		}
		if C.wox_darwin_window_hide(native) != 0 {
			return errors.New("woxui: failed to hide macOS window")
		}
		w.discardHiddenFrames()
		return nil
	})
}

// Both explicit hide and AppKit focus loss retire queued and reusable Go storage
// while the main thread owns the renderer.
func (w *platformWindow) discardHiddenFrames() {
	w.spritePlanes = 0
	w.animationFrame = nil
	w.layerCache.clear()
	w.backCache.clear()
	w.frontCache.clear()
	w.mu.Lock()
	dropped := w.pendingFrame
	w.pendingFrame = nil
	w.spareDisplayList = nil
	w.acceptDisplayList = false
	w.cancelSurfaceBusyRetryLocked(true)
	w.mu.Unlock()
	if dropped != nil {
		dropped.releaseScenes()
		w.logRenderDiagnostic(fmt.Sprintf("event=frame_dropped reason=window_hidden frameId=%d", dropped.displayList.frameID))
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.dropFrame(dropped.displayList.frameID)
		}
	}
}

func (w *platformWindow) setBounds(bounds Rect) error {
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil {
			return err
		}
		if C.wox_darwin_window_set_bounds(native, C.float(bounds.X), C.float(bounds.Y), C.float(bounds.Width), C.float(bounds.Height)) != 0 {
			return errors.New("woxui: failed to set macOS window bounds")
		}
		return nil
	})
}

// setMinSize updates AppKit's logical content resize limits.
func (w *platformWindow) setMinSize(size Size) error {
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil {
			return err
		}
		if C.wox_darwin_window_set_min_size(native, C.float(size.Width), C.float(size.Height)) != 0 {
			return errors.New("woxui: failed to set macOS minimum window size")
		}
		return nil
	})
}

func (w *platformWindow) bounds() (Rect, error) {
	native, err := w.openNative()
	if err != nil {
		return Rect{}, err
	}
	var x, y, width, height C.float
	if C.wox_darwin_window_get_bounds(native, &x, &y, &width, &height) != 0 {
		return Rect{}, errors.New("woxui: failed to read macOS window bounds")
	}
	return Rect{X: float32(x), Y: float32(y), Width: float32(width), Height: float32(height)}, nil
}

// Resolve both native handles on the main thread so neither can close while
// AppKit is changing the child relationship.
func (w *platformWindow) setMoveParent(parent *platformWindow) error {
	var err error
	if callErr := platformCall(func() {
		child, openErr := w.openNative()
		if openErr != nil {
			err = openErr
			return
		}
		var owner *C.WoxDarwinWindow
		if parent != nil {
			owner, err = parent.openNative()
			if err != nil {
				return
			}
		}
		if C.wox_darwin_window_set_move_parent(child, owner) != 0 {
			err = errors.New("woxui: failed to set macOS window move parent")
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

func (w *platformWindow) capturePNG(path string) error {
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil {
			return err
		}
		nativePath := C.CString(path)
		defer C.free(unsafe.Pointer(nativePath))
		if C.wox_darwin_window_capture_png(native, nativePath) != 0 {
			return errors.New("woxui: failed to capture macOS window")
		}
		return nil
	})
}

func (w *platformWindow) center(size Size) error {
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil {
			return err
		}
		if C.wox_darwin_window_center(native, C.float(size.Width), C.float(size.Height)) != 0 {
			return errors.New("woxui: failed to center macOS window")
		}
		return nil
	})
}

func (w *platformWindow) startDragging() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_darwin_window_start_dragging(native) != 0 {
		return errors.New("woxui: failed to start macOS window drag")
	}
	return nil
}

func (w *platformWindow) startFileDrag(paths []string) (FileDragStatus, error) {
	if len(paths) == 0 {
		return FileDragStatusCancel, errors.New("file drag has no paths")
	}
	native, err := w.openNative()
	if err != nil {
		return FileDragStatusCancel, err
	}
	payload := C.CString(strings.Join(paths, "\n"))
	defer C.free(unsafe.Pointer(payload))
	result := C.wox_darwin_window_start_file_drag(native, payload)
	if result < 0 {
		return FileDragStatusCancel, errors.New("native macOS file drag failed")
	}
	if result == 3 {
		return FileDragStatusPending, nil
	}
	return FileDragStatus(result), nil
}

func (w *platformWindow) minimize() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_darwin_window_minimize(native) != 0 {
		return errors.New("woxui: failed to minimize macOS window")
	}
	return nil
}

func (w *platformWindow) setTopmost(enabled bool) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	nativeEnabled := C.int32_t(0)
	if enabled {
		nativeEnabled = 1
	}
	if C.wox_darwin_window_set_topmost(native, nativeEnabled) != 0 {
		return errors.New("woxui: failed to update macOS topmost behavior")
	}
	w.options.Topmost = enabled
	return nil
}

func (w *platformWindow) setHideOnBlur(enabled bool) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	nativeEnabled := C.int32_t(0)
	if enabled {
		nativeEnabled = 1
	}
	if C.wox_darwin_window_set_hide_on_blur(native, nativeEnabled) != 0 {
		return errors.New("woxui: failed to update macOS hide-on-blur behavior")
	}
	return nil
}

func nativeWindowMaterialAvailable() bool {
	return true
}

func (w *platformWindow) focusReadyForBlur() bool {
	return true
}

func (w *platformWindow) setMonochrome(enabled bool) {
	native, err := w.openNative()
	if err != nil {
		return
	}
	var value C.int32_t
	if enabled {
		value = 1
	}
	C.wox_darwin_window_monochrome(native, value)
}

func (w *platformWindow) setAppearance(isDark bool) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	nativeDark := C.int32_t(0)
	if isDark {
		nativeDark = 1
	}
	if C.wox_darwin_window_set_appearance(native, nativeDark) != 0 {
		return errors.New("woxui: failed to update macOS window appearance")
	}
	return nil
}

func (w *platformWindow) setFontFamily(family string) error {
	w.mu.Lock()
	w.fontFamily = family
	w.mu.Unlock()
	return w.invalidate()
}

func (w *platformWindow) pickFile(options FileDialogOptions) (string, error) {
	native, err := w.openNative()
	if err != nil {
		return "", err
	}
	directory := C.int32_t(0)
	if options.Directory {
		directory = 1
	}
	filter := C.CString(options.Filter)
	defer C.free(unsafe.Pointer(filter))
	var path *C.char
	result := C.wox_darwin_window_pick_file(native, directory, filter, &path)
	if result == 1 {
		return "", nil
	}
	if result != 0 {
		return "", errors.New("woxui: failed to open macOS file dialog")
	}
	if path == nil {
		return "", errors.New("woxui: macOS file dialog returned no path")
	}
	defer C.free(unsafe.Pointer(path))
	return C.GoString(path), nil
}

func (w *platformWindow) saveFile(options SaveFileOptions) (string, error) {
	native, err := w.openNative()
	if err != nil {
		return "", err
	}
	title := C.CString(options.Title)
	defaultName := C.CString(options.DefaultFileName)
	extension := C.CString(options.Extension)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(defaultName))
	defer C.free(unsafe.Pointer(extension))
	var path *C.char
	result := C.wox_darwin_window_save_file(native, title, defaultName, extension, &path)
	if result == 1 {
		return "", nil
	}
	if result != 0 || path == nil {
		return "", errors.New("woxui: failed to open macOS save dialog")
	}
	defer C.free(unsafe.Pointer(path))
	return C.GoString(path), nil
}

func (w *platformWindow) setPointerPassthrough(enabled bool) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	nativeEnabled := C.int32_t(0)
	if enabled {
		nativeEnabled = 1
	}
	if C.wox_darwin_window_set_pointer_passthrough(native, nativeEnabled) != 0 {
		return errors.New("woxui: failed to update macOS pointer passthrough")
	}
	return nil
}

func (w *platformWindow) openExternalURL(rawURL string) error {
	var openErr error
	if err := platformCall(func() {
		if _, err := w.openNative(); err != nil {
			openErr = err
			return
		}
		openErr = browser.OpenExternalURL(rawURL, 0)
	}); err != nil {
		return err
	}
	return openErr
}

func (w *platformWindow) writeClipboardText(text string) error {
	var publishErr error
	if err := platformCall(func() {
		_, err := w.openNative()
		if err != nil {
			publishErr = err
			return
		}
		publishErr = clipboard.PublishText(0, text)
	}); err != nil {
		return err
	}
	return publishErr
}

func (w *platformWindow) writeClipboardImage(image *clipboard.PreparedImage) error {
	var publishErr error
	if err := platformCall(func() {
		_, err := w.openNative()
		if err != nil {
			publishErr = err
			return
		}
		publishErr = image.Publish(0)
	}); err != nil {
		return err
	}
	return publishErr
}

func (w *platformWindow) invalidate() error {
	w.mu.Lock()
	if w.renderErr != nil {
		err := w.renderErr
		shouldLog := !w.renderErrLogged
		w.renderErrLogged = true
		w.mu.Unlock()
		if shouldLog {
			w.logRenderDiagnostic(fmt.Sprintf("event=invalidation_rejected reason=sticky_render_error error=%q", err.Error()))
		}
		return err
	}
	w.fullDamage = true
	w.pendingDamage = Rect{}
	w.damagePending = true
	w.mu.Unlock()

	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_darwin_window_invalidate(native) != 0 {
		return errors.New("woxui: failed to invalidate macOS window")
	}
	return nil
}

func (w *platformWindow) invalidateRect(rect Rect) error {
	w.mu.Lock()
	if w.renderErr != nil {
		err := w.renderErr
		shouldLog := !w.renderErrLogged
		w.renderErrLogged = true
		w.mu.Unlock()
		if shouldLog {
			w.logRenderDiagnostic(fmt.Sprintf("event=invalidation_rejected reason=sticky_render_error error=%q", err.Error()))
		}
		return err
	}
	if !w.fullDamage {
		w.pendingDamage = unionRects(w.pendingDamage, rect)
	}
	w.damagePending = true
	w.mu.Unlock()
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_darwin_window_invalidate(native) != 0 {
		return errors.New("woxui: failed to invalidate macOS window rectangle")
	}
	return nil
}

func (*platformWindow) displayListDamageCullingEnabled() bool { return false }

func (w *platformWindow) requestAnimationFrame() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_darwin_window_request_animation_frame(native) != 0 {
		return errors.New("woxui: failed to request a macOS animation frame")
	}
	return nil
}

func (w *platformWindow) stopAnimationFrames() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_darwin_window_stop_animation_frames(native) != 0 {
		return errors.New("woxui: failed to stop macOS animation frames")
	}
	return nil
}

// setTextInputState updates NSTextInputClient activation and candidate geometry on the AppKit thread.
func (w *platformWindow) setTextInputState(state TextInputState) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	enabled := C.int32_t(0)
	if state.Enabled {
		enabled = 1
	}
	if C.wox_darwin_window_set_text_input_state(
		native,
		enabled,
		C.float(state.CursorRect.X),
		C.float(state.CursorRect.Y),
		C.float(state.CursorRect.Width),
		C.float(state.CursorRect.Height),
	) != 0 {
		return errors.New("woxui: failed to update macOS text input state")
	}
	return nil
}

func (w *platformWindow) setPointerCursor(cursor PointerCursor) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_darwin_window_set_pointer_cursor(native, C.uint8_t(cursor)) != 0 {
		return errors.New("woxui: failed to update macOS pointer cursor")
	}
	return nil
}

// measureText uses CoreText on the AppKit thread so it matches the native renderer.
func (w *platformWindow) measureText(text string, style TextStyle, carets []float32) (TextMetrics, error) {
	native, err := w.openNative()
	if err != nil {
		return TextMetrics{}, err
	}
	nativeText := C.CString(text)
	defer C.free(unsafe.Pointer(nativeText))
	w.mu.Lock()
	fontFamily := w.fontFamily
	w.mu.Unlock()
	if style.Family == FontFamilyMonospace {
		fontFamily = "Menlo"
	}
	nativeFontFamily := C.CString(fontFamily)
	defer C.free(unsafe.Pointer(nativeFontFamily))
	var width C.float
	var height C.float
	var baseline C.float
	result := C.wox_darwin_window_measure_text(native, nativeText, nativeFontFamily, C.float(style.Size), C.uint8_t(style.Weight), C.uint8_t(boolByte(style.Italic)), &width, &height, &baseline, (*C.float)(unsafe.Pointer(unsafe.SliceData(carets))), C.int32_t(len(carets)))
	if result != 0 {
		return TextMetrics{}, errors.New("woxui: failed to measure macOS text")
	}
	return TextMetrics{Size: Size{Width: float32(width), Height: float32(height)}, Baseline: float32(baseline)}, nil
}

func (w *platformWindow) close() error {
	w.mu.Lock()
	if w.closed || w.closing {
		w.mu.Unlock()
		return nil
	}
	w.closing = true
	native := w.native
	w.stopRenderWorkerLocked()
	renderDone := w.renderDone
	w.mu.Unlock()
	if renderDone != nil {
		<-renderDone
	}

	if native == nil || C.wox_darwin_window_close(native) != 0 {
		w.mu.Lock()
		w.closing = false
		w.mu.Unlock()
		return errors.New("woxui: failed to close macOS window")
	}

	// Wait briefly off the main thread for AppKit's Regular -> Accessory deactivation
	// notification so an immediately following launcher Show cannot lose key focus.
	if C.wox_darwin_should_wait_accessory_deactivation() != 0 {
		deadline := time.Now().Add(100 * time.Millisecond)
		for C.wox_darwin_should_wait_accessory_deactivation() != 0 && time.Now().Before(deadline) {
			time.Sleep(2 * time.Millisecond)
		}
	}

	// Native close drains onto the AppKit thread and clears its callback context before the handle is deleted.
	w.renderMu.Lock()
	w.animationFrame = nil
	w.layerCache.clear()
	w.backCache.clear()
	w.frontCache.clear()
	w.renderMu.Unlock()
	w.markClosed()
	return nil
}

// clearImageCache drops retained native CGImages while keeping the window live.
func (w *platformWindow) clearImageCache() {
	w.renderMu.Lock()
	defer w.renderMu.Unlock()
	native, err := w.openNative()
	if err != nil {
		return
	}
	C.wox_darwin_window_clear_cached_images(native)
}

func (w *platformWindow) markClosed() {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	run := w.run
	w.run = nil
	w.native = nil
	webView := w.webView
	w.webView = nil
	w.closing = false
	w.closed = true
	w.pendingFrame.releaseScenes()
	w.pendingFrame = nil
	w.spareDisplayList = nil
	w.animationFrame = nil
	handle := w.handle
	w.handle = 0
	onClosed := w.options.OnClosed
	w.options = WindowOptions{}
	w.mu.Unlock()
	if run != nil {
		run.removeWindow(w)
	}
	if webView != nil {
		webView.Close()
	}
	if handle != 0 {
		handle.Delete()
	}
	if onClosed != nil {
		onClosed()
	}
}

func (w *platformWindow) openNative() (*C.WoxDarwinWindow, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.closing || w.native == nil {
		return nil, errors.New("woxui: window is closed")
	}
	return w.native, nil
}

func (w *platformWindow) recordRenderError(operation string, result C.int32_t) {
	// Positive frame statuses are recoverable skips or compositor backpressure. Latching
	// them would reject every later invalidation even after the IOSurface pool recovers.
	if result >= 0 {
		return
	}
	var firstError error
	w.mu.Lock()
	if w.renderErr == nil {
		w.renderErr = fmt.Errorf("woxui: %s failed with status %d", operation, int32(result))
		firstError = w.renderErr
	}
	w.mu.Unlock()
	if firstError != nil {
		w.logRenderDiagnostic(fmt.Sprintf("event=renderer_error_latched operation=%q status=%d futureInvalidationsRejected=true error=%q", operation, int32(result), firstError.Error()))
	}
}

// logRenderDiagnostic routes macOS renderer diagnostics through Wox's configured debug logger.
func (w *platformWindow) logRenderDiagnostic(message string) {
	util.GetLogger().Debug(context.Background(), fmt.Sprintf("darwin_render window=%p title=%q %s", w, w.options.Title, message))
}

// darwinFrameStatusName keeps native skip and backpressure statuses readable in diagnostic logs.
func darwinFrameStatusName(result int32) string {
	switch result {
	case int32(C.WOX_DARWIN_FRAME_SKIPPED):
		return "native_skipped"
	case int32(C.WOX_DARWIN_FRAME_SURFACE_BUSY):
		return "surface_busy"
	default:
		return "native_error"
	}
}

// startRenderWorker owns ordinary frame encoding so AppKit callbacks can return after building the display list.
func (w *platformWindow) startRenderWorker() {
	w.mu.Lock()
	w.renderWake = make(chan struct{}, 1)
	w.renderStop = make(chan struct{})
	w.renderDone = make(chan struct{})
	w.mu.Unlock()
	go w.renderLoop()
}

// stopRenderWorkerLocked discards queued ordinary frames before native renderer destruction.
func (w *platformWindow) stopRenderWorkerLocked() {
	w.cancelSurfaceBusyRetryLocked(true)
	if w.renderStopped || w.renderStop == nil {
		return
	}
	w.renderStopped = true
	w.spareDisplayList = nil
	w.acceptDisplayList = false
	dropped := w.pendingFrame
	w.pendingFrame = nil
	if dropped != nil {
		dropped.releaseScenes()
		w.logRenderDiagnostic(fmt.Sprintf("event=frame_dropped reason=renderer_stopped frameId=%d", dropped.displayList.frameID))
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.dropFrame(dropped.displayList.frameID)
		}
	}
	close(w.renderStop)
}

// renderLoop serializes renderer access and consumes only the newest frame queued while encoding.
func (w *platformWindow) renderLoop() {
	// Objective-C autorelease pools are thread-affine across the frame's cgo calls.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(w.renderDone)
	trimTimer := time.NewTimer(time.Hour)
	if !trimTimer.Stop() {
		<-trimTimer.C
	}
	defer trimTimer.Stop()
	var trimTimerC <-chan time.Time
	trimRetryDelay := 100 * time.Millisecond
	trimRetryCount := 0
	trimTarget := 2
	resetTrimTimer := func(delay time.Duration) {
		if !trimTimer.Stop() {
			select {
			case <-trimTimer.C:
			default:
			}
		}
		trimTimer.Reset(delay)
		trimTimerC = trimTimer.C
	}
	for {
		select {
		case <-w.renderStop:
			return
		case <-w.renderWake:
			w.encodePendingFrame()
			// Tracked result refreshes can produce a frame every second, so trim before that cadence.
			trimRetryDelay = 100 * time.Millisecond
			trimRetryCount = 0
			trimTarget = 2
			resetTrimTimer(250 * time.Millisecond)
		case <-trimTimerC:
			trimTimerC = nil
			remaining := w.trimRenderSurfaces(trimTarget)
			if w.options.Role == WindowRoleDesktop && trimTarget == 2 && remaining > 1 {
				// Keep a spare across 1 Hz updates. Only quiet desktop windows can
				// trade the next allocation for a single resident front buffer.
				trimTarget = 1
				resetTrimTimer(1750 * time.Millisecond)
			} else if remaining > trimTarget && trimRetryCount < 4 {
				resetTrimTimer(trimRetryDelay)
				trimRetryDelay = min(trimRetryDelay*2, time.Second)
				trimRetryCount++
			}
		}
	}
}

// queueFrame replaces an obsolete unencoded frame instead of letting rendering fall behind input.
func (w *platformWindow) queueFrame(frame *darwinRenderFrame) {
	w.mu.Lock()
	if w.closed || w.closing || w.renderStopped {
		closed := w.closed
		closing := w.closing
		stopped := w.renderStopped
		w.mu.Unlock()
		w.logRenderDiagnostic(fmt.Sprintf("event=frame_dropped reason=renderer_unavailable frameId=%d closed=%t closing=%t stopped=%t", frame.displayList.frameID, closed, closing, stopped))
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.dropFrame(frame.displayList.frameID)
		}
		return
	}
	if !frame.retainScenes() {
		w.mu.Unlock()
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.dropFrame(frame.displayList.frameID)
		}
		return
	}
	replaced := w.pendingFrame
	if replaced != nil {
		frame.displayList.SetNativeDamage(mergeFrameDamage(frame.displayList.NativeDamage(), replaced.displayList.NativeDamage()))
		frame.coalescedFrameCount = replaced.coalescedFrameCount + 1
		frame.firstCoalescedFrameID = replaced.firstCoalescedFrameID
		if frame.firstCoalescedFrameID == 0 {
			frame.firstCoalescedFrameID = replaced.displayList.frameID
		}
		frame.lastCoalescedFrameID = replaced.displayList.frameID
	}
	w.pendingFrame = frame
	wake := w.renderWake
	w.mu.Unlock()
	replaced.releaseScenes()
	if replaced != nil && w.options.frameMetrics != nil {
		w.options.frameMetrics.coalesceFrame(replaced.displayList.frameID)
	}
	signalRenderWake(wake)
}

// logCoalescedFrames records one summary for a burst instead of logging every replaced frame.
func (w *platformWindow) logCoalescedFrames(frame *darwinRenderFrame) {
	if frame == nil || frame.coalescedFrameCount == 0 {
		return
	}
	damage := frame.displayList.NativeDamage()
	w.logRenderDiagnostic(fmt.Sprintf(
		"event=frames_coalesced frameId=%d replacedCount=%d firstReplacedFrameId=%d lastReplacedFrameId=%d damage=%.1f,%.1f %.1fx%.1f",
		frame.displayList.frameID,
		frame.coalescedFrameCount,
		frame.firstCoalescedFrameID,
		frame.lastCoalescedFrameID,
		damage.X,
		damage.Y,
		damage.Width,
		damage.Height,
	))
	// A busy surface may put this same frame back in the queue.
	frame.coalescedFrameCount = 0
	frame.firstCoalescedFrameID = 0
	frame.lastCoalescedFrameID = 0
}

// signalRenderWake coalesces renderer activity notifications.
func signalRenderWake(wake chan struct{}) {
	select {
	case wake <- struct{}{}:
	default:
	}
}

// The worker may still be encoding the previous list while AppKit builds a new one.
// Only a completed list can leave this single spare slot.
func (w *platformWindow) acquireDisplayList() *DisplayList {
	w.mu.Lock()
	list := w.spareDisplayList
	w.spareDisplayList = nil
	w.acceptDisplayList = !w.renderStopped
	w.mu.Unlock()
	if list == nil {
		return &DisplayList{}
	}
	return list
}

// Drop command references before parking a list. A hide during encoding disables
// the slot until the next draw, so a late frame cannot refill a hidden window.
func (w *platformWindow) recycleDisplayList(list *DisplayList) {
	list.reset()
	w.mu.Lock()
	if w.acceptDisplayList {
		w.spareDisplayList = list
	}
	w.mu.Unlock()
}

func (w *platformWindow) drawFrame(frame FrameInfo) {
	frame.Damage = w.consumePendingDamage()
	frameStart := time.Now()
	displayList := w.acquireDisplayList()
	displayList.compositorSize = frame.Size
	displayList.layerCompositor = true
	if w.options.frameMetrics != nil {
		displayList.frameID = w.options.frameMetrics.beginFrame(frame.Size)
	}
	if w.options.OnFrame != nil {
		w.options.OnFrame(displayList, frame)
	}
	buildCost := time.Since(frameStart)
	w.mu.Lock()
	fontFamily := w.fontFamily
	w.mu.Unlock()
	w.queueFrame(&darwinRenderFrame{frame: frame, displayList: displayList, fontFamily: fontFamily, buildCost: buildCost, surfaceRetriesLeft: darwinSurfaceAcquireRetries})
}

// drawFrameSync keeps resize and capture frames ordered with their native window operation.
func (w *platformWindow) drawFrameSync(frame FrameInfo, transactional bool) {
	frame.Damage = w.consumePendingDamage()
	frameStart := time.Now()
	displayList := w.acquireDisplayList()
	displayList.compositorSize = frame.Size
	displayList.layerCompositor = true
	if w.options.frameMetrics != nil {
		displayList.frameID = w.options.frameMetrics.beginFrame(frame.Size)
	}
	if w.options.OnFrame != nil {
		w.options.OnFrame(displayList, frame)
	}
	buildCost := time.Since(frameStart)
	w.mu.Lock()
	fontFamily := w.fontFamily
	// The synchronous frame is newer than every ordinary frame still waiting to encode.
	replaced := w.pendingFrame
	w.pendingFrame = nil
	wake := w.renderWake
	w.mu.Unlock()
	if replaced != nil {
		replaced.releaseScenes()
		displayList.SetNativeDamage(mergeFrameDamage(displayList.NativeDamage(), replaced.displayList.NativeDamage()))
		w.logRenderDiagnostic(fmt.Sprintf("event=frame_dropped reason=synchronous_frame_replaced frameId=%d replacementFrameId=%d", replaced.displayList.frameID, displayList.frameID))
	}
	if replaced != nil && w.options.frameMetrics != nil {
		w.options.frameMetrics.coalesceFrame(replaced.displayList.frameID)
	}
	w.encodeFrameLocked(&darwinRenderFrame{frame: frame, displayList: displayList, fontFamily: fontFamily, buildCost: buildCost}, transactional)
	signalRenderWake(wake)
}

func (w *platformWindow) consumePendingDamage() Rect {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cancelSurfaceBusyRetryLocked(false)
	if !w.damagePending || w.fullDamage {
		w.pendingDamage = Rect{}
		w.damagePending = false
		w.fullDamage = false
		return Rect{}
	}
	damage := w.pendingDamage
	w.pendingDamage = Rect{}
	w.damagePending = false
	return damage
}

// restoreFrameDamage preserves the skipped region for the next draw, whether triggered by input or a retry.
func (w *platformWindow) restoreFrameDamage(damage Rect) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if damage.Width <= 0 || damage.Height <= 0 {
		w.fullDamage = true
		w.pendingDamage = Rect{}
	} else if !w.fullDamage {
		w.pendingDamage = unionRects(w.pendingDamage, damage)
	}
	w.damagePending = true
}

func (w *platformWindow) cancelSurfaceBusyRetryLocked(resetCount bool) {
	if w.surfaceBusyRetryTimer != nil {
		w.surfaceBusyRetryTimer.Stop()
		w.surfaceBusyRetryTimer = nil
	}
	if resetCount {
		w.surfaceBusyRetryCount = 0
	}
}

// scheduleSurfaceBusyRetry schedules one coalesced invalidation after WindowServer
// holds all IOSurface buffers so restored partial damage is presented without waiting
// for an unrelated timer (such as caret blink).
func (w *platformWindow) scheduleSurfaceBusyRetry() {
	w.mu.Lock()
	if w.closed || w.closing || w.renderStopped || !w.damagePending || w.surfaceBusyRetryTimer != nil {
		w.mu.Unlock()
		return
	}
	// WindowServer can release a busy surface without a presentation recovery notification.
	// Keep retrying outstanding damage at a low rate after the initial burst.
	delay := darwinSurfaceBusySlowRetryDelay
	if w.surfaceBusyRetryCount < darwinSurfaceBusyFastRetryCount {
		delay = min(darwinSurfaceBusyRetryBaseDelay<<w.surfaceBusyRetryCount, darwinSurfaceBusyFastRetryMaxDelay)
		w.surfaceBusyRetryCount++
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		w.mu.Lock()
		if w.surfaceBusyRetryTimer != timer {
			w.mu.Unlock()
			return
		}
		w.surfaceBusyRetryTimer = nil
		if w.closed || w.closing || w.renderStopped {
			w.mu.Unlock()
			return
		}
		retryFn := w.surfaceBusyRetryFn
		w.mu.Unlock()
		if retryFn != nil {
			retryFn()
			return
		}
		_ = platformPost(func() {
			native, err := w.openNative()
			if err == nil {
				_ = C.wox_darwin_window_invalidate(native)
			}
		})
	})
	w.surfaceBusyRetryTimer = timer
	w.mu.Unlock()
}

// onPresentationRecovered dispatches a single repaint when Core Animation unblocks after
// a run of surface_busy drops, without waiting for a scheduled retry.
func (w *platformWindow) onPresentationRecovered() {
	w.mu.Lock()
	if w.closed || w.closing || w.renderStopped || w.surfaceBusyRetryCount == 0 {
		w.mu.Unlock()
		return
	}
	w.cancelSurfaceBusyRetryLocked(true)
	retryFn := w.surfaceBusyRetryFn
	w.mu.Unlock()
	if retryFn != nil {
		retryFn()
		return
	}
	_ = platformPost(func() {
		native, err := w.openNative()
		if err == nil {
			_ = C.wox_darwin_window_invalidate(native)
		}
	})
}

func mergeFrameDamage(current, replaced Rect) Rect {
	if current.Width <= 0 || current.Height <= 0 || replaced.Width <= 0 || replaced.Height <= 0 {
		return Rect{}
	}
	return unionRects(current, replaced)
}

// darwinCommandEncoding preserves metrics and the precise failure location for both native and offscreen frames.
type darwinCommandEncoding struct {
	textCost, imageCost                 time.Duration
	textCount, imageCount, commandIndex int
	failed                              bool
	failedCommandKind                   displayCommandKind
	result                              C.int32_t
}

// A stationary batch owns one native copy per plane. Keeping the immutable
// Go slice alive also makes backing-array identity safe across queued frames.
type darwinSpriteSlot struct {
	current *movingSprites
	batch   unsafe.Pointer
}

func (s *darwinSpriteSlot) clear() {
	if s.batch != nil {
		C.wox_darwin_release_sprites(s.batch)
		*s = darwinSpriteSlot{}
	}
}

// Placements alone do not identify a plane: opacity, inset and the base
// color can all change independently during a theme transition.
func (s *darwinSpriteSlot) matches(group *movingSprites) bool {
	prev := s.current
	return prev != nil && group.Duration == 0 && prev.SpriteTranslation == group.SpriteTranslation &&
		prev.atlas == group.atlas && prev.fill == group.fill && prev.opacity == group.opacity &&
		len(prev.sprites) == len(group.sprites) && unsafe.SliceData(prev.sprites) == unsafe.SliceData(group.sprites)
}

// Encode one shared image and a compact array of placements across the bridge.
func (s *darwinSpriteSlot) encode(native *C.WoxDarwinWindow, group *movingSprites) {
	if group == nil {
		s.clear()
		return
	}
	front := C.int32_t(boolByte(group.Plane == SpriteAboveContent))
	if s.matches(group) {
		C.wox_darwin_window_set_sprites(native, front, s.batch)
		return
	}
	s.clear()
	items := make([]C.WoxAtlasSprite, len(group.sprites))
	for i, sprite := range group.sprites {
		s, r := sprite.Source, sprite.Destination
		items[i] = C.WoxAtlasSprite{sx: C.float(s.X), sy: C.float(s.Y), sw: C.float(s.Width), sh: C.float(s.Height), x: C.float(r.X), y: C.float(r.Y), w: C.float(r.Width), h: C.float(r.Height)}
	}
	atlas, fill := group.atlas, group.fill
	var age time.Duration
	if group.Duration > 0 {
		age = time.Since(group.SampledAt)
	}
	s.batch = C.wox_darwin_window_move_sprites(native, front,
		C.uint64_t(atlas.ID()), (*C.uint8_t)(unsafe.Pointer(&atlas.NativePixels()[0])), C.int32_t(atlas.Width), C.int32_t(atlas.Height),
		unsafe.SliceData(items), C.int32_t(len(items)), C.float(group.Radius), C.float(group.Inset), C.float(group.Delta.X), C.float(group.Delta.Y),
		C.double(age.Seconds()), C.double(group.Duration.Seconds()), C.float(group.opacity),
		C.uint8_t(fill.R), C.uint8_t(fill.G), C.uint8_t(fill.B), C.uint8_t(fill.A))
	if s.batch != nil {
		s.current = group
	}
}

// Skip only leaf paints. Clip, transform and group state still have to be
// replayed for subsequent commands, even when the current region is empty.
func outsideDarwinDamage(command *displayCommand, regions *C.WoxDarwinRegions) bool {
	switch command.kind {
	case displayCommandFillRoundedRect, displayCommandStrokeRoundedRect, displayCommandFillPolygon, displayCommandFillConvexPolygon, displayCommandDrawText, displayCommandDrawImage:
	default:
		return false
	}
	bounds := command.paintBounds()
	for _, r := range regions.rects[:regions.count] {
		if rectsOverlap(bounds, Rect{X: float32(r.x), Y: float32(r.y), Width: float32(r.width), Height: float32(r.height)}) {
			return false
		}
	}
	return true
}

// encodeDarwinCommands is the single production path shared by IOSurface frames and bitmap fixtures.
func encodeDarwinCommands(native *C.WoxDarwinWindow, displayList *DisplayList, backgroundCleared bool, nativeFontFamily, nativeMonospaceFontFamily *C.char, regions *C.WoxDarwinRegions, imageLayerEnd int) darwinCommandEncoding {
	if imageLayerEnd == 0 && regions != nil && regions.unchanged != 0 {
		return darwinCommandEncoding{commandIndex: -1}
	}
	var result C.int32_t
	var textCost time.Duration
	var imageCost time.Duration
	var textCount int
	var imageCount int
	commandIndex := -1
	encodeFailed := false
	var failedCommandKind displayCommandKind
	transform := IdentityTransform()
	backdropGroups := displayBackdropGroups(displayList)
	displayList.forEachCommand(func(command displayCommand) bool {
		commandIndex++
		if commandIndex == 0 && backgroundCleared {
			return true
		}
		// Native layers need a complete pose even if this surface needs no raster repairs.
		if commandIndex >= imageLayerEnd && regions != nil && (regions.unchanged != 0 || regions.count > 0 && outsideDarwinDamage(&command, regions)) {
			return true
		}
		nextTransform := IdentityTransform()
		if command.transformed {
			nextTransform = command.transform
		}
		if nextTransform != transform {
			result = C.wox_darwin_window_set_transform(native, C.float(nextTransform.A), C.float(nextTransform.B), C.float(nextTransform.C), C.float(nextTransform.D), C.float(nextTransform.TX), C.float(nextTransform.TY))
			if result != 0 {
				encodeFailed, failedCommandKind = true, command.kind
				return false
			}
			transform = nextTransform
		}
		switch command.kind {
		case displayCommandFloatingMaterial:
			result = C.wox_darwin_window_floating_material(native,
				C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height), C.float(command.radius),
				C.float(command.material.Sigma), C.float(3*command.material.Sigma), C.float(command.material.Brightness), C.float(command.material.Saturation),
				C.uint8_t(command.color.R), C.uint8_t(command.color.G), C.uint8_t(command.color.B), C.uint8_t(command.color.A),
				C.uint8_t(command.edge.R), C.uint8_t(command.edge.G), C.uint8_t(command.edge.B), C.uint8_t(command.edge.A))
		case displayCommandClearRect:
			result = C.wox_darwin_window_clear_rect(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height))
		case displayCommandFillRoundedRect:
			result = C.wox_darwin_window_fill_rounded_rect(
				native,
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
			result = C.wox_darwin_window_fill_convex_polygon(
				native,
				(*C.float)(unsafe.Pointer(&command.points[0])),
				C.int32_t(len(command.points)),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
		case displayCommandFillPolygon:
			result = C.wox_darwin_window_fill_polygon(
				native,
				(*C.float)(unsafe.Pointer(&command.points[0])),
				C.int32_t(len(command.points)),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
		case displayCommandStrokeRoundedRect:
			result = C.wox_darwin_window_stroke_rounded_rect(
				native,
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
			commandStart := time.Now()
			text := C.CString(command.text)
			drawFontFamily := nativeFontFamily
			if command.style.Family == FontFamilyMonospace {
				drawFontFamily = nativeMonospaceFontFamily
			}
			result = C.wox_darwin_window_draw_text(
				native,
				text,
				drawFontFamily,
				C.float(command.rect.X),
				C.float(command.rect.Y),
				C.float(command.rect.Width),
				C.float(command.rect.Height),
				C.float(command.style.Size),
				C.uint8_t(command.style.Weight),
				C.uint8_t(boolByte(command.style.Italic)),
				C.uint8_t(boolByte(command.style.CenterInk)),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
			C.free(unsafe.Pointer(text))
			textCost += time.Since(commandStart)
			textCount++
		case displayCommandDrawImage:
			region := command.sourceRect()
			commandStart := time.Now()
			result = C.wox_darwin_window_draw_image(
				native,
				C.uint64_t(command.image.ID()),
				C.uint8_t(boolByte(command.image.IsTransient())),
				C.uint8_t(boolByte(commandIndex < imageLayerEnd)),
				(*C.uint8_t)(unsafe.Pointer(&command.image.NativePixels()[0])),
				C.int32_t(command.image.Width),
				C.int32_t(command.image.Height),
				C.int32_t(command.image.Width*4),
				C.float(command.rect.X),
				C.float(command.rect.Y),
				C.float(command.rect.Width),
				C.float(command.rect.Height),
				C.float(command.rotation),
				C.float(command.radius),
				C.float(region.X), C.float(region.Y), C.float(region.Width), C.float(region.Height),
			)
			imageCost += time.Since(commandStart)
			imageCount++
		case displayCommandBeginEmbeddedSurfaceOverlay:
			if overlayHasContent(displayList.commands[commandIndex+1:]) {
				result = C.wox_darwin_window_begin_embedded_surface_overlay(native)
			}
		case displayCommandBeginOpacity:
			result = C.wox_darwin_window_begin_opacity(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height), C.float(command.opacity), C.int32_t(boolByte(backdropGroups[commandIndex])))
		case displayCommandEndOpacity:
			result = C.wox_darwin_window_end_opacity(native)
		case displayCommandBeginEdgeFade:
			result = C.wox_darwin_window_begin_edge_fade(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height), C.int32_t(boolByte(backdropGroups[commandIndex])))
		case displayCommandEndEdgeFade:
			result = C.wox_darwin_window_end_edge_fade(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height), C.float(command.radius), C.float(command.stroke))
		case displayCommandSetClipRect:
			if len(command.points) > 0 {
				result = C.wox_darwin_window_set_clip_polygon(native, (*C.float)(unsafe.Pointer(&command.points[0])), C.int32_t(len(command.points)))
			} else {
				result = C.wox_darwin_window_set_clip_rect(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height))
			}
		case displayCommandClearClip:
			result = C.wox_darwin_window_clear_clip(native)
		}
		if result != 0 {
			encodeFailed = true
			failedCommandKind = command.kind
			return false
		}
		return true
	})
	return darwinCommandEncoding{textCost, imageCost, textCount, imageCount, commandIndex, encodeFailed, failedCommandKind, result}
}

// Keep the edit queued until we own the renderer. A synchronous resize that
// wins the lock must be able to absorb its damage and replace the old-size frame.
func (w *platformWindow) encodePendingFrame() {
	w.renderMu.Lock()
	defer w.renderMu.Unlock()

	w.mu.Lock()
	frame := w.pendingFrame
	w.pendingFrame = nil
	w.mu.Unlock()
	if frame == nil {
		return
	}
	w.logCoalescedFrames(frame)
	w.encodeFrameLocked(frame, false)
}

// A focus repaint and a small status update can occupy all three surfaces just
// as the first edit arrives. Keep the unencoded list in the ordinary queue so
// a newer edit or synchronous resize can replace it without waiting on AppKit.
func (w *platformWindow) requeueBusyFrame(frame *darwinRenderFrame) bool {
	if frame.surfaceRetriesLeft == 0 {
		return false
	}
	w.mu.Lock()
	if w.closed || w.closing || w.renderStopped {
		w.mu.Unlock()
		return false
	}
	if newer := w.pendingFrame; newer != nil {
		newer.displayList.SetNativeDamage(mergeFrameDamage(newer.displayList.NativeDamage(), frame.displayList.NativeDamage()))
		w.mu.Unlock()
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.coalesceFrame(frame.displayList.frameID)
		}
		frame.releaseScenes()
		w.recycleDisplayList(frame.displayList)
		return true
	}
	// Retry at 2, 4 and 8 ms intervals, then fall back to the normal redraw
	// backoff. Synchronous frames never enter this path.
	delay := darwinSurfaceBusyRetryBaseDelay >> frame.surfaceRetriesLeft
	frame.surfaceRetriesLeft--
	w.pendingFrame = frame
	w.mu.Unlock()
	if frame.surfaceRetriesLeft == darwinSurfaceAcquireRetries-1 {
		w.logRenderDiagnostic(fmt.Sprintf("event=frame_deferred reason=surface_busy frameId=%d", frame.displayList.frameID))
	}
	time.AfterFunc(delay, func() {
		w.mu.Lock()
		if w.pendingFrame == frame {
			signalRenderWake(w.renderWake)
		}
		w.mu.Unlock()
	})
	return true
}

// Only a leading run can sit below the raster plane without changing paint
// order. Bound the layer count and retained pixels, and keep ordinary UI
// images, cropped sources and changing path rasters on the CPU.
func darwinImageLayerEnd(d *DisplayList) int {
	if !d.layerCompositor || !d.canTrackAnimation() || d.clearColor.A != 0 || d.spritePlanes() != 0 {
		return 0
	}
	viewport := Rect{Width: d.compositorSize.Width, Height: d.compositorSize.Height}
	end, count, bytes := 0, 0, 0
	rotated := false
scan:
	for i := range d.commands {
		c := &d.commands[i]
		switch c.kind {
		case displayCommandSetClipRect:
			if len(c.points) != 0 || c.rect != viewport {
				break scan
			}
		case displayCommandClearClip:
		case displayCommandDrawImage:
			if c.radius != 0 || c.rotation != 0 || c.imageSource != (Rect{}) || !c.image.IsSupersampled() || c.image.IsTransient() ||
				!finiteLayerValues(c.rect.X, c.rect.Y, c.rect.Width, c.rect.Height) || !c.transform.Finite() {
				break scan
			}
			bytes += c.image.Width * c.image.Height * 4
			if count >= 12 || bytes > 1<<20 {
				break scan
			}
			rotated = rotated || c.transformed && (c.transform.B != 0 || c.transform.C != 0)
			end = i + 1
			count++
		default:
			break scan
		}
	}
	if !rotated {
		return 0
	}
	// A later clear must also erase the artwork underneath it.
	for i := end; i < len(d.commands); i++ {
		if d.commands[i].kind == displayCommandClearRect || d.commands[i].kind == displayCommandFloatingMaterial {
			return 0
		}
	}
	return end
}

// Compare only frames that reached the surface pool, after queue coalescing.
func (f *darwinRenderFrame) damageRegions(previous *darwinRenderFrame) *C.WoxDarwinRegions {
	if previous == nil || f.imageLayerEnd != previous.imageLayerEnd || f.frame.Size != previous.frame.Size || f.frame.Scale != previous.frame.Scale || f.fontFamily != previous.fontFamily {
		return nil
	}
	var rects [C.WOX_DARWIN_MAX_REGIONS]Rect
	var damage []Rect
	if f.imageLayerEnd > 0 {
		// Full-window clips in the prefix leave the remaining commands unrestricted.
		current, old := *f.displayList, *previous.displayList
		current.commands, old.commands = current.commands[f.imageLayerEnd:], old.commands[previous.imageLayerEnd:]
		damage = current.animationDamage(&old, f.frame.Scale, rects[:0])
	} else {
		damage = f.displayList.animationDamage(previous.displayList, f.frame.Scale, rects[:0])
	}
	// A stationary blur only depends on the pixels inside its sampling halo.
	// Keep the host's expanded damage if either pose touches that area. The
	// positional comparison already rejects changes to the material itself.
	for _, r := range damage {
		if f.displayList.overlapsMaterial(r, f.frame.Scale) {
			return nil
		}
	}
	if len(damage) == 0 {
		// A successful empty diff can still require repairs on a lagging
		// surface. Let the pool decide before skipping the raster pass.
		if damage != nil && (f.imageLayerEnd > 0 || f.displayList.trackDrawing && previous.displayList.trackDrawing && f.displayList.spritePlanes()&layerBackdrop != 0) {
			return &C.WoxDarwinRegions{unchanged: 1}
		}
		return nil
	}
	regions := &C.WoxDarwinRegions{count: C.int32_t(len(damage))}
	for i, r := range damage {
		regions.rects[i] = C.WoxDarwinRegion{x: C.float(r.X), y: C.float(r.Y), width: C.float(r.Width), height: C.float(r.Height)}
	}
	return regions
}

// encodeFrameLocked records a frame for callers that already own the renderer transaction.
func (w *platformWindow) encodeFrameLocked(renderFrame *darwinRenderFrame, transactional bool) {
	handedOff := false
	defer func() {
		if !handedOff {
			renderFrame.releaseScenes()
			w.recycleDisplayList(renderFrame.displayList)
		}
	}()
	nativeStart := time.Now()
	native, err := w.openNative()
	if err != nil {
		w.logRenderDiagnostic(fmt.Sprintf("event=frame_dropped reason=native_window_unavailable frameId=%d error=%q", renderFrame.displayList.frameID, err.Error()))
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.dropFrame(renderFrame.displayList.frameID)
		}
		return
	}
	pool := C.wox_darwin_autorelease_pool_push()
	defer C.wox_darwin_autorelease_pool_pop(pool)
	frameStart := time.Now()
	frame := renderFrame.frame
	displayList := renderFrame.displayList
	// Compare after queue coalescing. A replaced frame never reached the
	// IOSurface pool and must not advance its damage history.
	planes := displayList.resolveSpriteDamage(w.spritePlanes)
	renderFrame.imageLayerEnd = darwinImageLayerEnd(displayList)
	previousLayerEnd := 0
	if w.animationFrame != nil {
		previousLayerEnd = w.animationFrame.imageLayerEnd
	}
	if previousLayerEnd != renderFrame.imageLayerEnd {
		displayList.SetNativeDamage(Rect{})
	}
	// Two frames can both have a backdrop while a local surface changes
	// planes. Invalidate the old raster fill even on a caret-only repaint.
	if w.layerCache.changed(displayList.layers) {
		displayList.SetNativeDamage(Rect{})
	}
	nativeDamage := displayList.NativeDamage()
	transactionalFrame := C.int32_t(0)
	if transactional {
		transactionalFrame = 1
	}
	nativeFontFamily := C.CString(renderFrame.fontFamily)
	defer C.free(unsafe.Pointer(nativeFontFamily))
	nativeMonospaceFontFamily := C.CString("Menlo")
	defer C.free(unsafe.Pointer(nativeMonospaceFontFamily))
	beginStart := time.Now()
	clear, backgroundCleared := frameClear(displayList, frame.Size, frame.Scale)
	track := displayList.hasAnimationCommands()
	var regions *C.WoxDarwinRegions
	if track {
		regions = renderFrame.damageRegions(w.animationFrame)
	}
	// The native pool can add repairs or require a full frame. Ask for
	// those bounds without enabling encoder culling on a fallback frame.
	presentation := regions
	tracing := w.options.frameMetrics != nil && w.options.frameMetrics.trace.Load() != nil
	if color := displayList.repaintHighlight; color.A != 0 || tracing {
		if presentation == nil {
			presentation = &C.WoxDarwinRegions{}
		}
		presentation.highlight_red, presentation.highlight_green = C.uint8_t(color.R), C.uint8_t(color.G)
		presentation.highlight_blue, presentation.highlight_alpha = C.uint8_t(color.B), C.uint8_t(color.A)
	}
	result := C.wox_darwin_window_begin_frame(
		native,
		C.uint64_t(displayList.frameID),
		C.float(frame.Size.Width),
		C.float(frame.Size.Height),
		C.float(frame.Scale),
		C.float(nativeDamage.X),
		C.float(nativeDamage.Y),
		C.float(nativeDamage.Width),
		C.float(nativeDamage.Height),
		C.uint8_t(clear.R),
		C.uint8_t(clear.G),
		C.uint8_t(clear.B),
		C.uint8_t(clear.A),
		presentation,
	)
	beginCost := time.Since(beginStart)
	if result > 0 {
		reason := darwinFrameStatusName(int32(result))
		if result == C.WOX_DARWIN_FRAME_SURFACE_BUSY {
			if w.requeueBusyFrame(renderFrame) {
				handedOff = true
				return
			}
			w.restoreFrameDamage(nativeDamage)
			w.scheduleSurfaceBusyRetry()
		}
		w.logRenderDiagnostic(fmt.Sprintf(
			"event=frame_dropped reason=%s frameId=%d status=%d damage=%.1f,%.1f %.1fx%.1f size=%.1fx%.1f scale=%.2f",
			reason,
			displayList.frameID,
			int32(result),
			nativeDamage.X,
			nativeDamage.Y,
			nativeDamage.Width,
			nativeDamage.Height,
			frame.Size.Width,
			frame.Size.Height,
			frame.Scale,
		))
		if w.options.frameMetrics != nil {
			if result == C.WOX_DARWIN_FRAME_SURFACE_BUSY {
				w.options.frameMetrics.backpressureFrame(displayList.frameID)
			} else {
				w.options.frameMetrics.dropFrame(displayList.frameID)
			}
		}
		return
	}
	if result < 0 {
		if w.options.frameMetrics != nil {
			w.recordNativeResourceMetrics(native, displayList)
			w.options.frameMetrics.finishNativeFrame(displayList.frameID, time.Since(nativeStart), -1, false)
		}
		w.recordRenderError("begin macOS frame", result)
		return
	}

	encodeStart := time.Now()
	w.layerCache.encode(native, displayList.layers)
	renderFrame.releaseScenes()
	w.backCache.encode(native, displayList.backSprites)
	w.frontCache.encode(native, displayList.frontSprites)
	encoded := encodeDarwinCommands(native, displayList, backgroundCleared, nativeFontFamily, nativeMonospaceFontFamily, regions, renderFrame.imageLayerEnd)
	textCost, imageCost := encoded.textCost, encoded.imageCost
	textCount, imageCount := encoded.textCount, encoded.imageCount
	commandIndex, encodeFailed, failedCommandKind := encoded.commandIndex, encoded.failed, encoded.failedCommandKind
	result = encoded.result
	encodeCost := time.Since(encodeStart)

	endStart := time.Now()
	endResult := C.wox_darwin_window_end_frame(native, transactionalFrame)
	endCost := time.Since(endStart)
	previous := w.animationFrame
	w.animationFrame = nil
	if track && !encodeFailed && endResult == 0 {
		w.animationFrame = renderFrame
		handedOff = true
	}
	if previous != nil {
		w.recycleDisplayList(previous.displayList)
	}
	if encodeFailed {
		reason := darwinFrameStatusName(int32(result))
		if w.options.frameMetrics != nil {
			w.recordNativeResourceMetrics(native, displayList)
			if result == C.WOX_DARWIN_FRAME_SURFACE_BUSY {
				w.options.frameMetrics.finishBackpressuredFrame(displayList.frameID, time.Since(nativeStart), -1)
			} else {
				w.options.frameMetrics.finishNativeFrame(displayList.frameID, time.Since(nativeStart), -1, false)
			}
		}
		if result > 0 {
			if result == C.WOX_DARWIN_FRAME_SURFACE_BUSY {
				w.restoreFrameDamage(nativeDamage)
				w.scheduleSurfaceBusyRetry()
			}
			w.logRenderDiagnostic(fmt.Sprintf("event=frame_dropped reason=%s stage=encode frameId=%d commandIndex=%d commandKind=%d status=%d", reason, displayList.frameID, commandIndex, failedCommandKind, int32(result)))
			return
		}
		w.logRenderDiagnostic(fmt.Sprintf("event=frame_encode_failed reason=%s frameId=%d commandIndex=%d commandKind=%d status=%d", reason, displayList.frameID, commandIndex, failedCommandKind, int32(result)))
		w.recordRenderError("encode macOS frame", result)
		return
	}
	result = endResult
	if result == 0 {
		w.spritePlanes = planes
	}
	if result > 0 {
		if result == C.WOX_DARWIN_FRAME_SURFACE_BUSY {
			w.restoreFrameDamage(nativeDamage)
			w.scheduleSurfaceBusyRetry()
		}
		w.logRenderDiagnostic(fmt.Sprintf("event=frame_dropped reason=%s stage=end frameId=%d status=%d", darwinFrameStatusName(int32(result)), displayList.frameID, int32(result)))
	} else if result < 0 {
		w.logRenderDiagnostic(fmt.Sprintf("event=frame_end_failed reason=%s frameId=%d status=%d", darwinFrameStatusName(int32(result)), displayList.frameID, int32(result)))
		w.recordRenderError("present macOS frame", result)
	} else {
		w.mu.Lock()
		w.cancelSurfaceBusyRetryLocked(true)
		w.mu.Unlock()
	}
	if w.options.frameMetrics != nil {
		if tracing && result == 0 {
			var clips [C.WOX_DARWIN_MAX_REGIONS]Rect
			for i, r := range presentation.rects[:presentation.count] {
				clips[i] = Rect{X: float32(r.x), Y: float32(r.y), Width: float32(r.width), Height: float32(r.height)}
			}
			w.options.frameMetrics.traceRaster(displayList.frameID, clips[:presentation.count], presentation.unchanged != 0)
		}
		w.recordNativeResourceMetrics(native, displayList)
		if result == C.WOX_DARWIN_FRAME_SURFACE_BUSY {
			w.options.frameMetrics.finishBackpressuredFrame(displayList.frameID, time.Since(nativeStart)-endCost, endCost)
		} else {
			w.options.frameMetrics.finishNativeFrame(displayList.frameID, time.Since(nativeStart)-endCost, endCost, result == 0)
		}
	}
	totalCost := renderFrame.buildCost + time.Since(frameStart)
	if totalCost >= 16*time.Millisecond {
		log.Printf("darwin frame timing: totalUs=%d buildUs=%d beginUs=%d encodeUs=%d textUs=%d imageUs=%d endUs=%d commands=%d text=%d image=%d size=%.0fx%.0f scale=%.2f transactional=%t",
			totalCost.Microseconds(), renderFrame.buildCost.Microseconds(), beginCost.Microseconds(), encodeCost.Microseconds(), textCost.Microseconds(), imageCost.Microseconds(), endCost.Microseconds(), len(displayList.commands), textCount, imageCount, frame.Size.Width, frame.Size.Height, frame.Scale, transactional)
	}
}

// rendererResourcesFromNative copies one native encode-stat snapshot into portable metrics.
func rendererResourcesFromNative(stats C.WoxRendererResourceStats) FrameRendererResourceMetrics {
	return FrameRendererResourceMetrics{
		TextRasterizations: int(stats.text_rasterizations),
		ImageCreates:       int(stats.image_creates),
		ImageUploads:       int(stats.image_uploads),
		CacheHits:          int(stats.cache_hits),
		CacheEvictions:     int(stats.cache_evictions),
		ResidentBytes:      int64(stats.resident_bytes),
	}
}

// recordNativeResourceMetrics stores actual native cache hits instead of the uncached baseline.
func (w *platformWindow) recordNativeResourceMetrics(native *C.WoxDarwinWindow, displayList *DisplayList) {
	if w.options.frameMetrics == nil || displayList == nil {
		return
	}
	var stats C.WoxRendererResourceStats
	if native != nil && C.wox_darwin_window_take_frame_resource_stats(native, &stats) == 0 {
		w.options.frameMetrics.recordRendererResources(displayList.frameID, rendererResourcesFromNative(stats))
		return
	}
	w.options.frameMetrics.recordEncodedResources(displayList)
}

// testCachedCGImageOwnsNativePixels wraps the native lifetime check for Go tests.
func testCachedCGImageOwnsNativePixels() int32 {
	return int32(C.wox_darwin_test_cached_image_owns_pixels())
}

func testDarwinPreviewRetirement() int32 {
	return int32(C.wox_darwin_test_preview_retirement())
}

// testLargeImageAdmission wraps the native large-image admission policy check for Go tests.
func testLargeImageAdmission() int32 {
	return int32(C.wox_darwin_test_large_image_admission())
}

// testDarwinRenderLayerDropsTransitions wraps the backing-layer transition guard check for Go tests.
func testDarwinRenderLayerDropsTransitions() int32 {
	return int32(C.wox_darwin_test_render_layer_drops_transitions())
}

func testDarwinOverlayClear() int32 {
	return int32(C.wox_darwin_test_overlay_clear())
}

func testDarwinIdleSurfaceTrim() int32 {
	return int32(C.wox_darwin_test_idle_surface_trim())
}

// trimRenderSurfaces releases idle back buffers without changing active triple-buffer behavior.
func (w *platformWindow) trimRenderSurfaces(target int) int {
	w.renderMu.Lock()
	defer w.renderMu.Unlock()
	native, err := w.openNative()
	if err != nil {
		return 0
	}
	pool := C.wox_darwin_autorelease_pool_push()
	defer C.wox_darwin_autorelease_pool_pop(pool)
	return int(C.wox_darwin_window_trim_render_surfaces(native, C.int32_t(target)))
}

//export woxGoDarwinStart
func woxGoDarwinStart(context C.uintptr_t) C.int32_t {
	state := cgo.Handle(context).Value().(*darwinRunState)
	state.err = state.start()
	if state.err != nil {
		state.mu.Lock()
		state.accepting = false
		windows := append([]*platformWindow(nil), state.windows...)
		state.mu.Unlock()
		for _, window := range windows {
			_ = window.close()
		}
		return -1
	}
	return 0
}

//export woxGoDarwinProtocolURL
func woxGoDarwinProtocolURL(_ C.uintptr_t, rawURL *C.char) {
	if rawURL == nil {
		return
	}
	dispatchProtocolURL(C.GoString(rawURL))
}

//export woxGoDarwinOpenFile
func woxGoDarwinOpenFile(_ C.uintptr_t, rawPath *C.char) {
	if rawPath == nil {
		return
	}
	filePath, ok := util.PluginPackagePathFromArg(C.GoString(rawPath))
	if !ok {
		return
	}
	dispatchProtocolURL(util.PluginPackageInstallDeepLink(filePath))
}

//export woxGoDarwinCall
func woxGoDarwinCall(context C.uintptr_t) {
	cgo.Handle(context).Value().(func())()
}

//export woxGoDarwinCloseRequested
func woxGoDarwinCloseRequested(context C.uintptr_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnCloseRequested != nil {
		window.options.OnCloseRequested()
		return
	}
	go func() {
		if err := window.close(); err != nil {
			window.recordRenderError("close requested window", -1)
		}
	}()
}

//export woxGoDarwinMaximizeRequested
func woxGoDarwinMaximizeRequested(context C.uintptr_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnMaximizeRequested != nil {
		window.options.OnMaximizeRequested()
	}
}

//export woxGoDarwinDisplayChanged
func woxGoDarwinDisplayChanged(runHandle C.uintptr_t) {
	if runHandle == 0 {
		return
	}
	state := cgo.Handle(runHandle).Value().(*darwinRunState)
	state.mu.Lock()
	windows := append([]*platformWindow(nil), state.windows...)
	state.mu.Unlock()
	for _, w := range windows {
		w.mu.Lock()
		closed := w.closed
		w.mu.Unlock()
		if !closed {
			w.options.notifyDisplayChanged()
		}
	}
}

//export woxGoDarwinBoundsChanged
func woxGoDarwinBoundsChanged(context C.uintptr_t) {
	// AppKit may deliver geometry events while the delegate is being attached.
	if context == 0 {
		return
	}
	window := cgo.Handle(context).Value().(*platformWindow)
	window.options.notifyBoundsChanged()
}

//export woxGoDarwinOcclusionChanged
func woxGoDarwinOcclusionChanged(context C.uintptr_t, occluded C.int32_t) {
	if context == 0 {
		return
	}
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnOcclusionChanged != nil {
		window.options.OnOcclusionChanged(occluded != 0)
	}
}

//export woxGoDarwinFrame
func woxGoDarwinFrame(context C.uintptr_t, width C.float, height C.float, pixelWidth C.int32_t, pixelHeight C.int32_t, scale C.float) {
	window := cgo.Handle(context).Value().(*platformWindow)
	window.drawFrame(FrameInfo{
		Size:      Size{Width: float32(width), Height: float32(height)},
		PixelSize: PixelSize{Width: int(pixelWidth), Height: int(pixelHeight)},
		Scale:     float32(scale),
	})
}

//export woxGoDarwinFrameSync
func woxGoDarwinFrameSync(context C.uintptr_t, width C.float, height C.float, pixelWidth C.int32_t, pixelHeight C.int32_t, scale C.float, transactional C.int32_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	window.drawFrameSync(FrameInfo{
		Size:      Size{Width: float32(width), Height: float32(height)},
		PixelSize: PixelSize{Width: int(pixelWidth), Height: int(pixelHeight)},
		Scale:     float32(scale),
	}, transactional != 0)
}

const (
	darwinRenderDiagnosticWindowUnavailable  = 1
	darwinRenderDiagnosticRendererReplaced   = 2
	darwinRenderDiagnosticGenerationMismatch = 3
	darwinRenderDiagnosticStaleSequence      = 4
	darwinRenderDiagnosticRecovered          = 5
)

// darwinRenderDiagnosticName keeps asynchronous native presentation outcomes searchable.
func darwinRenderDiagnosticName(event uint8) string {
	switch event {
	case darwinRenderDiagnosticWindowUnavailable:
		return "presentation_window_unavailable"
	case darwinRenderDiagnosticRendererReplaced:
		return "presentation_renderer_replaced"
	case darwinRenderDiagnosticGenerationMismatch:
		return "presentation_generation_mismatch"
	case darwinRenderDiagnosticStaleSequence:
		return "presentation_stale_sequence"
	case darwinRenderDiagnosticRecovered:
		return "presentation_recovered"
	default:
		return "presentation_unknown"
	}
}

// woxGoDarwinPresentationDiagnostic records asynchronous Core Animation presentation rejections and recovery.
//
//export woxGoDarwinPresentationDiagnostic
func woxGoDarwinPresentationDiagnostic(context C.uintptr_t, frameID C.uint64_t, event C.uint8_t, rendererKind C.uint8_t, sequence C.uint64_t, generation C.uint64_t, currentGeneration C.uint64_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	renderer := "background"
	if rendererKind != 0 {
		renderer = "overlay"
	}
	window.logRenderDiagnostic(fmt.Sprintf(
		"event=%s frameId=%d renderer=%s sequence=%d generation=%d currentGeneration=%d",
		darwinRenderDiagnosticName(uint8(event)),
		uint64(frameID),
		renderer,
		uint64(sequence),
		uint64(generation),
		uint64(currentGeneration),
	))
	if uint8(event) == darwinRenderDiagnosticRecovered {
		window.onPresentationRecovered()
	}
}

// woxGoDarwinWindowDiagnostic routes native window and Space snapshots through Wox's logger.
//
//export woxGoDarwinWindowDiagnostic
func woxGoDarwinWindowDiagnostic(detail *C.char) {
	util.GetLogger().Debug(context.Background(), "darwin_window "+C.GoString(detail))
}

//export woxGoDarwinBeforeFocus
func woxGoDarwinBeforeFocus(context C.uintptr_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnBeforeFocus != nil {
		window.options.OnBeforeFocus()
	}
}

// AppKit can resign key status during a locked window operation or independently
// while the worker is reading cached pixels. Never unmap those pixels mid-frame.
//
//export woxGoDarwinHideOnBlur
func woxGoDarwinHideOnBlur(context C.uintptr_t, native *C.WoxDarwinWindow) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if !window.mainOwnsRenderer {
		window.renderMu.Lock()
		defer window.renderMu.Unlock()
	}
	C.wox_darwin_window_hide_and_release_surfaces(native)
	window.discardHiddenFrames()
}

//export woxGoDarwinFocus
func woxGoDarwinFocus(context C.uintptr_t, epoch C.uint64_t, active C.int32_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnFocus != nil {
		window.options.OnFocus(FocusEvent{Epoch: FocusEpoch(epoch), Active: active != 0})
	}
}

// woxGoDarwinKey forwards a normalized AppKit key event into the window callback.
//
//export woxGoDarwinKey
func woxGoDarwinKey(context C.uintptr_t, key *C.char, modifiers C.uint8_t, down C.int32_t, repeat C.int32_t, composing C.int32_t) C.int32_t {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnKey == nil {
		return 0
	}
	handled := window.options.OnKey(KeyEvent{
		Key:       Key(C.GoString(key)),
		Modifiers: KeyModifiers(modifiers),
		Down:      down != 0,
		Repeat:    repeat != 0,
		Composing: composing != 0,
	})
	if handled {
		return 1
	}
	return 0
}

// woxGoDarwinTextInput forwards NSTextInputClient commit and marked-text changes.
//
//export woxGoDarwinTextInput
func woxGoDarwinTextInput(context C.uintptr_t, kind C.uint8_t, text *C.char) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnTextInput != nil {
		window.options.OnTextInput(TextInputEvent{Kind: TextInputEventKind(kind), Text: C.GoString(text)})
	}
}

// woxGoDarwinPointer forwards AppKit mouse and trackpad events in logical coordinates.
//
//export woxGoDarwinPointer
func woxGoDarwinPointer(context C.uintptr_t, kind C.uint8_t, x C.float, y C.float, button C.uint8_t, scrollX C.float, scrollY C.float, wheelTicks C.double, phase C.uint8_t, magnification C.float, modifiers C.uint8_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnPointer != nil {
		window.options.OnPointer(PointerEvent{
			Kind:          PointerEventKind(kind),
			Position:      Point{X: float32(x), Y: float32(y)},
			Button:        PointerButton(button),
			Scroll:        Point{X: float32(scrollX), Y: float32(scrollY)},
			WheelTicks:    float64(wheelTicks),
			ScrollPhase:   ScrollPhase(phase),
			Magnification: float32(magnification),
			Modifiers:     KeyModifiers(modifiers),
		})
	}
}

//export woxGoDarwinFileDrop
func woxGoDarwinFileDrop(context C.uintptr_t, paths *C.char) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnFileDrop == nil || paths == nil {
		return
	}
	values := splitFileDropPayload(C.GoString(paths))
	if len(values) > 0 {
		window.options.OnFileDrop(values)
	}
}

//export woxGoDarwinFileDragEnded
func woxGoDarwinFileDragEnded(context C.uintptr_t, status C.int32_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnFileDragEnded != nil {
		window.options.OnFileDragEnded(FileDragStatus(status))
	}
}

// setWindowChrome removes Liquid Glass when a theme authors its own outline.
func (w *platformWindow) setWindowChrome(custom bool, radius float32, backgroundBlur ...bool) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	enabled := C.int32_t(0)
	if custom {
		enabled = 1
	}
	if C.wox_darwin_window_set_window_chrome(native, enabled, C.float(radius)) != 0 {
		return errors.New("woxui: failed to update macOS window chrome")
	}
	return nil
}

func testDarwinFractionalDamage(scale float32, origin Point) int32 {
	return int32(C.wox_darwin_test_fractional_damage(C.float(scale), C.float(origin.X), C.float(origin.Y)))
}

func testDarwinAccessoryDeactivationGuard() int32 {
	return int32(C.wox_darwin_test_accessory_deactivation_guard())
}

func testDarwinScreenshotFocusReclaimGuard() int32 {
	return int32(C.wox_darwin_test_screenshot_focus_reclaim_guard())
}

// testRenderDarwinMaterial exercises the native renderer without opening a window.
func testRenderDarwinMaterial(scale float32, alpha uint8, mode int) ([]byte, int) {
	size := int(96 * scale)
	pixels := make([]byte, size*size*4)
	status := C.wox_darwin_test_render_material((*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.int32_t(size), C.float(scale), C.uint8_t(alpha), C.int32_t(mode))
	if status != 0 {
		return nil, int(status)
	}
	return pixels, size
}

// testDarwinEdgeFade reads native compositing pixels at the supplied backing scale.
func testDarwinEdgeFade(scale, top, bottom float32) ([]byte, int) {
	size := int(96 * scale)
	pixels := make([]byte, size*size*4)
	status := C.wox_darwin_test_edge_fade((*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.int32_t(size), C.float(scale), C.float(top), C.float(bottom))
	return pixels, int(status)
}

// macOS already rasterizes IOSurfaces through CPU bitmap contexts.
func platformConfigureSoftwareRendering(bool) {}

// softwareRendering reflects the CPU bitmap rasterizer used for launcher IOSurfaces.
func (w *platformWindow) softwareRendering() bool { return true }

// showInactive displays a focusable window without activating it.
func (w *platformWindow) showInactive() (FocusEpoch, error) {
	native, err := w.openNative()
	if err != nil {
		return 0, err
	}
	epoch := C.wox_darwin_window_show_inactive(native)
	if epoch == 0 {
		return 0, errors.New("could not show inactive window")
	}
	return FocusEpoch(epoch), nil
}

// focusWindow asserts keyboard focus on an already-visible window without re-rendering it.
func (w *platformWindow) focusWindow() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_darwin_window_focus(native) != 0 {
		return errors.New("could not focus window")
	}
	return nil
}

// testDarwinOpacity reads the native group's offscreen premultiplied RGBA result.
func testDarwinOpacity(scale, opacity float32) ([]byte, int) {
	size := int(96 * scale)
	pixels := make([]byte, size*size*4)
	status := C.wox_darwin_test_opacity((*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.int32_t(size), C.float(scale), C.float(opacity))
	return pixels, int(status)
}
