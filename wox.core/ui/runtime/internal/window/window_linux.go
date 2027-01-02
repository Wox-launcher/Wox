//go:build linux

package window

/*
#cgo CFLAGS: -std=c11 -Wall -Wextra -Werror
#cgo pkg-config: gtk+-3.0 epoxy x11 wayland-client
#cgo LDFLAGS: -ldl -lm
#include <stdlib.h>
#include "native_linux.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"runtime/cgo"
	"sync"
	"time"
	"unsafe"

	"wox/ui/runtime/internal/input"
	webviewruntime "wox/ui/runtime/internal/webview"
	"wox/util"
	"wox/util/browser"
	"wox/util/clipboard"
	"wox/util/mouse"
)

const linuxRenderTraceEnvironment = "WOX_LINUX_RENDER_TRACE"

// applyLinuxAppIdentity publishes Wox's desktop id to GTK before gtk_init.
func applyLinuxAppIdentity() {
	appID := C.CString(util.LinuxDesktopAppID)
	wmClass := C.CString(util.LinuxDesktopWMClass)
	defer C.free(unsafe.Pointer(appID))
	defer C.free(unsafe.Pointer(wmClass))
	var iconPath *C.char
	if path, err := util.LinuxDesktopIconPath(); err == nil && path != "" {
		iconPath = C.CString(path)
		defer C.free(unsafe.Pointer(iconPath))
	}
	C.wox_linux_set_app_identity(appID, wmClass, iconPath)
}

type linuxRunState struct {
	start     func() error
	err       error
	mu        sync.Mutex
	accepting bool
	windows   []*platformWindow
}

var linuxRuntime struct {
	sync.Mutex
	current *linuxRunState
}

type platformWindow struct {
	mu                  sync.Mutex
	run                 *linuxRunState
	native              *C.WoxLinuxWindow
	options             WindowOptions
	handle              cgo.Handle
	closing             bool
	closed              bool
	renderErr           error
	fontFamily          string
	pendingDamage       Rect
	damagePending       bool
	fullDamage          bool
	frameDisplayList    DisplayList
	drawings            drawingHistory
	webView             *webviewruntime.Controller
	webViewActionHotkey string
}

// GTK and its OpenGL context stay on the process main thread for the runtime lifetime.
func init() {
	runtime.LockOSThread()
}

func platformRun(start func() error) error { return runLinux(start, 0) }

func platformCursorPosition() (Point, bool) { return Point{}, false }

// RunTask owns the GTK loop until all work, including export after window close, completes.
func RunTask(task func() error) error {
	done := make(chan error, 1)
	err := runLinux(func() error {
		go func() {
			done <- task()
			_ = platformCall(func() { C.wox_linux_finish_task() })
		}()
		return nil
	}, 1)
	if err != nil {
		return err
	}
	return <-done
}

func runLinux(start func() error, taskOwned C.int32_t) error {
	state := &linuxRunState{start: start, accepting: true}
	linuxRuntime.Lock()
	if linuxRuntime.current != nil {
		linuxRuntime.Unlock()
		return errors.New("woxui: Run is already active on Linux")
	}
	linuxRuntime.current = state
	linuxRuntime.Unlock()
	defer func() {
		linuxRuntime.Lock()
		linuxRuntime.current = nil
		linuxRuntime.Unlock()
	}()

	renderTraceEnabled := os.Getenv(linuxRenderTraceEnvironment) == "1"
	renderTrace := C.int32_t(0)
	if renderTraceEnabled {
		renderTrace = 1
	}
	C.wox_linux_set_render_trace(renderTrace)
	applyLinuxAppIdentity()
	stopLinuxUIWatch := make(chan struct{})
	util.Go(context.Background(), "linux UI stage watchdog", func() {
		watchLinuxUIStage(stopLinuxUIWatch)
	})
	defer close(stopLinuxUIWatch)
	handle := cgo.NewHandle(state)
	result := C.wox_linux_run(C.uintptr_t(handle), taskOwned)
	handle.Delete()
	if state.err != nil {
		return state.err
	}
	if result == -2 {
		return errors.New("woxui: GTK could not connect to a Linux display")
	}
	if result == -3 {
		return errors.New("woxui: failed to initialize Xlib thread support")
	}
	if result != 0 {
		return fmt.Errorf("woxui: GTK event loop failed with status %d", int32(result))
	}
	return nil
}

// watchLinuxUIStage reports persistent UI-call backlog even if rendering keeps
// changing native stages. Completion counts distinguish slow progress from starvation.
func watchLinuxUIStage(stop <-chan struct{}) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var previousCompleted uint64
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
		var stage [160]C.char
		var ageUS C.int64_t
		var backlogAgeUS C.int64_t
		var waiters C.int32_t
		var completed C.uint64_t
		C.wox_linux_ui_stage_snapshot(&stage[0], C.int32_t(len(stage)), &ageUS, &waiters, &backlogAgeUS, &completed)
		completedSinceSample := uint64(completed) - previousCompleted
		previousCompleted = uint64(completed)
		if waiters <= 0 || backlogAgeUS < 2_000_000 {
			continue
		}
		util.GetLogger().Warn(context.Background(), fmt.Sprintf(
			"linux UI call backlog: duration=%s waiters=%d completedSinceSample=%d stage=%q stageAge=%s",
			time.Duration(backlogAgeUS)*time.Microsecond, int32(waiters), completedSinceSample,
			C.GoString(&stage[0]), time.Duration(ageUS)*time.Microsecond,
		))
	}
}

func platformCall(fn func()) error {
	linuxRuntime.Lock()
	running := linuxRuntime.current != nil
	linuxRuntime.Unlock()
	if !running {
		return errors.New("woxui: GTK runtime is not running")
	}
	handle := cgo.NewHandle(fn)
	defer handle.Delete()
	if C.wox_linux_call(C.uintptr_t(handle)) != 0 {
		return errors.New("woxui: GTK runtime is not running")
	}
	return nil
}

// platformPost keeps the callback handle alive until the GTK loop consumes it.
func platformPost(fn func()) error {
	linuxRuntime.Lock()
	running := linuxRuntime.current != nil
	linuxRuntime.Unlock()
	if !running {
		return errors.New("woxui: GTK runtime is not running")
	}
	var handle cgo.Handle
	handle = cgo.NewHandle(func() {
		defer handle.Delete()
		fn()
	})
	if C.wox_linux_post(C.uintptr_t(handle)) != 0 {
		handle.Delete()
		return errors.New("woxui: GTK runtime is not running")
	}
	return nil
}

func (r *linuxRunState) removeWindow(target *platformWindow) {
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
	linuxRuntime.Lock()
	run := linuxRuntime.current
	linuxRuntime.Unlock()
	if run != nil {
		run.mu.Lock()
		accepting := run.accepting
		run.mu.Unlock()
		if !accepting {
			run = nil
		}
	}
	if run == nil {
		return nil, errors.New("woxui: Open must be called from Run's start callback or a UI callback on Linux")
	}
	// Install before the surface is mapped so the first result resize is instant.
	ensureHyprlandLayerNoAnim()

	window := &platformWindow{options: options}
	window.handle = cgo.NewHandle(window)
	title := C.CString(options.Title)
	defer C.free(unsafe.Pointer(title))
	var appID *C.char
	if options.WaylandAppID != "" {
		appID = C.CString(options.WaylandAppID)
		defer C.free(unsafe.Pointer(appID))
	}
	hideOnBlur := C.int32_t(0)
	if options.HideOnBlur {
		hideOnBlur = 1
	}
	nonactivating := C.int32_t(0)
	if options.Nonactivating {
		nonactivating = 1
	}
	resizable := C.int32_t(0)
	if options.Resizable {
		resizable = 1
	}
	transparent := C.int32_t(0)
	if options.Transparent {
		transparent = 1
	}
	popup, err := linuxPopupPlacement(options)
	if err != nil {
		window.handle.Delete()
		return nil, err
	}
	window.native = C.wox_linux_window_create(
		title,
		appID,
		C.float(options.Size.Width),
		C.float(options.Size.Height),
		hideOnBlur,
		C.int32_t(options.Role),
		nonactivating,
		resizable,
		transparent,
		C.float(options.AspectRatio),
		popup,
		C.uintptr_t(window.handle),
	)
	if window.native == nil {
		window.handle.Delete()
		return nil, errors.New("woxui: failed to create GTK window or OpenGL renderer")
	}
	if options.MinSize.Width > 0 || options.MinSize.Height > 0 {
		_ = C.wox_linux_window_set_min_size(window.native, C.float(options.MinSize.Width), C.float(options.MinSize.Height))
	}
	// GTK utility windows start keep-above; honor an explicit unpinned utility window.
	if options.Role != WindowRoleApplication {
		_ = window.setTopmost(options.Topmost)
	}
	window.applyWindowIcon()
	window.webView = webviewruntime.New(&linuxWebViewDriver{window: window}, Call)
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
	epoch := C.wox_linux_window_show(native)
	if epoch == 0 {
		return 0, errors.New("woxui: failed to show Linux window")
	}
	return FocusEpoch(epoch), nil
}

func (w *platformWindow) hide() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_linux_window_hide(native) != 0 {
		return errors.New("woxui: failed to hide Linux window")
	}
	return nil
}

// softwareRendering uses the preference until the GL rasterizer is initialized.
func (w *platformWindow) softwareRendering() bool {
	if native, err := w.openNative(); err == nil {
		if software := C.wox_linux_window_software_rendering(native); software >= 0 {
			return software != 0
		}
	}
	return SoftwareRenderingEnabled()
}

// SetFullscreenBounds covers one logical output, including its panel. Desktops
// with explicit surface placement already handle this through SetBounds.
func (w *Window) SetFullscreenBounds(bounds Rect) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return errors.New("window bounds must have a positive size")
	}
	// GTK verifies the actual display before applying the Wayland policy.
	return w.native.setLinuxBounds(bounds, selectLinuxWindowPolicy(util.IsLinuxWaylandSession()).fullscreenOnMonitor)
}

func (w *platformWindow) setBounds(bounds Rect) error {
	return w.setLinuxBounds(bounds, false)
}

// An ordinary bounds request also releases a previous fullscreen request.
func (w *platformWindow) setLinuxBounds(bounds Rect, fullscreen bool) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	var requestFullscreen C.int32_t
	if fullscreen {
		requestFullscreen = 1
	}
	if C.wox_linux_window_set_bounds(native, C.float(bounds.X), C.float(bounds.Y), C.float(bounds.Width), C.float(bounds.Height), requestFullscreen) != 0 {
		return errors.New("woxui: failed to set Linux window bounds")
	}
	return nil
}

// Embedding before Show avoids mapping a second GTK toplevel or taking focus.
func (w *platformWindow) setTopAccessory(parent *platformWindow, height float32) error {
	var err error
	if callErr := platformCall(func() {
		child, openErr := w.openNative()
		if openErr != nil {
			err = openErr
			return
		}
		var owner *C.WoxLinuxWindow
		if parent != nil {
			owner, err = parent.openNative()
			if err != nil {
				return
			}
		}
		if C.wox_linux_window_set_top_accessory(child, owner, C.float(height)) != 0 {
			err = errors.New("failed to attach Linux top accessory")
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

// setMinSize updates the native window's logical geometry hints.
func (w *platformWindow) setMinSize(size Size) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_linux_window_set_min_size(native, C.float(size.Width), C.float(size.Height)) != 0 {
		return errors.New("woxui: failed to set Linux minimum window size")
	}
	return nil
}

// ContentTopInset returns the logical distance from the native frame to the
// content reported by Bounds. A separate accessory surface adds no inset.
func (w *Window) ContentTopInset() int {
	if w == nil || w.native == nil {
		return 0
	}
	native, err := w.native.openNative()
	if err != nil {
		return 0
	}
	return int(C.wox_linux_window_content_top_inset(native))
}

func (w *platformWindow) bounds() (Rect, error) {
	native, err := w.openNative()
	if err != nil {
		return Rect{}, err
	}
	var x, y, width, height C.float
	if C.wox_linux_window_get_bounds(native, &x, &y, &width, &height) != 0 {
		return Rect{}, errors.New("woxui: failed to read Linux window bounds")
	}
	return Rect{X: float32(x), Y: float32(y), Width: float32(width), Height: float32(height)}, nil
}

func (w *platformWindow) capturePNG(path string) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	nativePath := C.CString(path)
	defer C.free(unsafe.Pointer(nativePath))
	if C.wox_linux_window_capture_png(native, nativePath) != 0 {
		return errors.New("woxui: failed to capture Linux window")
	}
	return nil
}

func (w *platformWindow) center(size Size) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_linux_window_center(native, C.float(size.Width), C.float(size.Height)) != 0 {
		return errors.New("woxui: failed to center Linux window")
	}
	return nil
}

func (w *platformWindow) startDragging() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_linux_window_start_dragging(native) != 0 {
		return errors.New("woxui: failed to start Linux window drag")
	}
	return nil
}

func (w *platformWindow) startFileDrag(paths []string) (FileDragStatus, error) {
	return FileDragStatusCancel, ErrPlatformUnsupported
}

func (w *platformWindow) minimize() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_linux_window_minimize(native) != 0 {
		return errors.New("woxui: failed to minimize Linux window")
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
	if C.wox_linux_window_set_topmost(native, nativeEnabled) != 0 {
		return errors.New("woxui: failed to update Linux topmost behavior")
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
	if C.wox_linux_window_set_hide_on_blur(native, nativeEnabled) != 0 {
		return errors.New("woxui: failed to update Linux hide-on-blur behavior")
	}
	return nil
}

func (w *platformWindow) focusReadyForBlur() bool {
	return true
}

func (w *platformWindow) setAppearance(isDark bool) error {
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
	result := C.wox_linux_window_pick_file(native, directory, filter, &path)
	if result == 1 {
		return "", nil
	}
	if result != 0 {
		return "", errors.New("woxui: failed to open Linux file dialog")
	}
	if path == nil {
		return "", errors.New("woxui: Linux file dialog returned no path")
	}
	defer C.wox_linux_free_string(path)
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
	result := C.wox_linux_window_save_file(native, title, defaultName, extension, &path)
	if result == 1 {
		return "", nil
	}
	if result != 0 || path == nil {
		return "", errors.New("woxui: failed to open Linux save dialog")
	}
	defer C.wox_linux_free_string(path)
	return C.GoString(path), nil
}

// setOverlayOcclusion clips the native WebView under Wox floating panels on X11.
func (w *platformWindow) setOverlayOcclusion(bounds Rect) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_linux_window_set_overlay_occlusion(native, C.float(bounds.X), C.float(bounds.Y), C.float(bounds.Width), C.float(bounds.Height)) != 0 {
		return errors.New("woxui: failed to update Linux overlay occlusion")
	}
	return nil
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
	if C.wox_linux_window_set_pointer_passthrough(native, nativeEnabled) != 0 {
		return errors.New("woxui: failed to update Linux pointer passthrough")
	}
	return nil
}

func (w *platformWindow) openExternalURL(rawURL string) error {
	var openErr error
	if err := platformCall(func() {
		native, err := w.openNative()
		if err != nil {
			openErr = err
			return
		}
		openErr = browser.OpenExternalURL(rawURL, uintptr(C.wox_linux_window_handle(native)))
	}); err != nil {
		return err
	}
	return openErr
}

func (w *platformWindow) writeClipboardText(text string) error {
	var publishErr error
	if err := platformCall(func() {
		native, err := w.openNative()
		if err != nil {
			publishErr = err
			return
		}
		owner := uintptr(C.wox_linux_window_display(native))
		publishErr = clipboard.PublishText(owner, text)
	}); err != nil {
		return err
	}
	return publishErr
}

// ReadFocusedClipboardText reads UTF-8 text from the active Wayland GTK display when a
// Wox window holds focus, avoiding a separate portal session for in-window paste.
func ReadFocusedClipboardText() (string, bool, error) {
	var (
		text    string
		handled bool
		readErr error
	)
	if err := platformCall(func() {
		display := uintptr(C.wox_linux_focused_wayland_display())
		if display == 0 {
			return
		}
		handled = true
		text, _, readErr = clipboard.ReadNativeText(display)
	}); err != nil {
		return "", false, nil
	}
	return text, handled, readErr
}

// WriteFocusedClipboardText publishes UTF-8 text through the active Wayland GTK display
// when a Wox window holds focus, avoiding a separate portal session for in-window copy.
func WriteFocusedClipboardText(text string) (bool, error) {
	var (
		handled  bool
		writeErr error
	)
	if err := platformCall(func() {
		display := uintptr(C.wox_linux_focused_wayland_display())
		if display == 0 {
			return
		}
		handled = true
		writeErr = clipboard.PublishText(display, text)
	}); err != nil {
		return false, nil
	}
	return handled, writeErr
}

// applyWindowIcon replaces the desktop-shell icon so minimized notes are not the Wox app glyph.
func (w *platformWindow) applyWindowIcon() {
	if w == nil || w.native == nil || w.options.Icon == nil || len(w.options.Icon.NativePixels()) == 0 {
		return
	}
	icon := w.options.Icon
	if C.wox_linux_window_set_icon(
		w.native,
		(*C.uint8_t)(unsafe.Pointer(&icon.NativePixels()[0])),
		C.int32_t(icon.Width),
		C.int32_t(icon.Height),
		C.int32_t(icon.Width*4),
	) != 0 {
		util.GetLogger().Warn(context.Background(), "failed to set Linux window icon")
	}
}

func (w *platformWindow) writeClipboardImage(image *clipboard.PreparedImage) error {
	var publishErr error
	if err := platformCall(func() {
		native, err := w.openNative()
		if err != nil {
			publishErr = err
			return
		}
		owner := uintptr(C.wox_linux_window_display(native))
		publishErr = image.Publish(owner)
	}); err != nil {
		return err
	}
	return publishErr
}

func (w *platformWindow) invalidate() error {
	return w.invalidateFrame(false)
}

func (w *platformWindow) invalidateInteractive() error {
	return w.invalidateFrame(true)
}

// invalidateFrame records full damage before scheduling either kind of GTK redraw.
func (w *platformWindow) invalidateFrame(interactive bool) error {
	w.mu.Lock()
	if w.renderErr != nil {
		err := w.renderErr
		w.mu.Unlock()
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
	if C.wox_linux_window_invalidate(native, C.uint8_t(boolByte(interactive))) != 0 {
		return errors.New("woxui: failed to invalidate Linux window")
	}
	return nil
}

func (w *platformWindow) invalidateRect(rect Rect) error {
	w.mu.Lock()
	if w.renderErr != nil {
		err := w.renderErr
		w.mu.Unlock()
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
	if C.wox_linux_window_invalidate(native, 0) != 0 {
		return errors.New("woxui: failed to invalidate Linux window rectangle")
	}
	return nil
}

// Linux records the full command stream because a GL context recreation can invalidate the FBO before Go observes it.
func (*platformWindow) displayListDamageCullingEnabled() bool { return false }

func (w *platformWindow) requestAnimationFrame() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_linux_window_request_animation_frame(native) != 0 {
		return errors.New("woxui: failed to request a Linux animation frame")
	}
	return nil
}

func (w *platformWindow) stopAnimationFrames() error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_linux_window_stop_animation_frames(native) != 0 {
		return errors.New("woxui: failed to stop Linux animation frames")
	}
	return nil
}

// setTextInputState updates GtkIMContext activation and candidate geometry on the GTK thread.
func (w *platformWindow) setTextInputState(state TextInputState) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	enabled := C.int32_t(0)
	if state.Enabled {
		enabled = 1
	}
	if C.wox_linux_window_set_text_input_state(
		native,
		enabled,
		C.float(state.CursorRect.X),
		C.float(state.CursorRect.Y),
		C.float(state.CursorRect.Width),
		C.float(state.CursorRect.Height),
	) != 0 {
		return errors.New("woxui: failed to update Linux text input state")
	}
	return nil
}

func (w *platformWindow) setPointerCursor(cursor PointerCursor) error {
	native, err := w.openNative()
	if err != nil {
		return err
	}
	if C.wox_linux_window_set_pointer_cursor(native, C.uint8_t(cursor)) != 0 {
		return errors.New("woxui: failed to update Linux pointer cursor")
	}
	return nil
}

// measureText uses Pango on the GTK thread so it matches the native renderer.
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
		fontFamily = "monospace"
	}
	nativeFontFamily := C.CString(fontFamily)
	defer C.free(unsafe.Pointer(nativeFontFamily))
	var width C.float
	var height C.float
	var baseline C.float
	result := C.wox_linux_window_measure_text(native, nativeText, nativeFontFamily, C.float(style.Size), C.uint8_t(style.Weight), C.uint8_t(boolByte(style.Italic)), &width, &height, &baseline, (*C.float)(unsafe.Pointer(unsafe.SliceData(carets))), C.int32_t(len(carets)))
	if result != 0 {
		return TextMetrics{}, errors.New("woxui: failed to measure Linux text")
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
	w.mu.Unlock()

	if native == nil || C.wox_linux_window_close(native) != 0 {
		w.mu.Lock()
		w.closing = false
		w.mu.Unlock()
		return errors.New("woxui: failed to close Linux window")
	}
	w.markClosed()
	return nil
}

func (w *platformWindow) openNative() (*C.WoxLinuxWindow, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.closing || w.native == nil {
		return nil, errors.New("woxui: window is closed")
	}
	return w.native, nil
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
	w.frameDisplayList.release()
	w.drawings.reset()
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

func (w *platformWindow) recordRenderError(operation string, result C.int32_t) {
	w.mu.Lock()
	firstError := w.renderErr == nil
	if w.renderErr == nil {
		w.renderErr = fmt.Errorf("woxui: %s failed with status %d", operation, int32(result))
	}
	renderErr := w.renderErr
	w.mu.Unlock()
	if firstError {
		util.GetLogger().Error(context.Background(), fmt.Sprintf("linux renderer error: operation=%q status=%d error=%q", operation, int32(result), renderErr.Error()))
	}
}

func (w *platformWindow) drawFrame(frame FrameInfo, supportsSprites bool) {
	// Failed or dropped submissions must not become the next comparison base.
	accepted := false
	defer func() {
		if !accepted {
			w.drawings.reset()
		}
	}()
	frame.Damage = w.consumePendingDamage()
	displayList := &w.frameDisplayList
	previous := displayList.spritePlanes()
	displayList.reset()
	if supportsSprites {
		displayList.compositorSize = frame.Size
	}
	if w.options.frameMetrics != nil {
		displayList.frameID = w.options.frameMetrics.beginFrame(frame.Size)
	}
	if w.options.OnFrame != nil {
		w.options.OnFrame(displayList, frame)
	}

	nativeStart := time.Now()
	native, err := w.openNative()
	if err != nil {
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.dropFrame(displayList.frameID)
		}
		return
	}
	// Linux records the entire scene even with partial presentation damage.
	// Changing planes must also erase all previous raster positions.
	active := displayList.resolveSpriteDamage(previous)
	for _, plane := range []SpritePlane{SpriteBehindContent, SpriteAboveContent} {
		if (previous|active)&plane == 0 {
			continue
		}
		group := displayList.backSprites
		if plane == SpriteAboveContent {
			group = displayList.frontSprites
		}
		segment, pixels, items := nativeSpriteBatch(group)
		if C.wox_linux_window_move_sprites(native, C.int32_t(boolByte(plane == SpriteAboveContent)), segment, pixels, items) != 0 {
			// A failed shader or upload disables promotion until GL context recreation.
			// Regenerate the base fill and both planes with normal paint commands.
			displayList.backSprites, displayList.frontSprites = nil, nil
			if w.options.frameMetrics != nil {
				w.options.frameMetrics.dropFrame(displayList.frameID)
			}
			util.GetLogger().Warn(context.Background(), "OpenGL sprite upload unavailable, using raster playback")
			_ = w.invalidate()
			return
		}
	}
	w.mu.Lock()
	fontFamily := w.fontFamily
	w.mu.Unlock()
	nativeFontFamily := C.CString(fontFamily)
	defer C.free(unsafe.Pointer(nativeFontFamily))
	nativeMonospaceFontFamily := C.CString("monospace")
	defer C.free(unsafe.Pointer(nativeMonospaceFontFamily))
	if damage := w.drawings.diff(displayList, frame.Scale, fontFamily); damage.Width > 0 {
		displayList.SetNativeDamage(damage)
	}
	nativeDamage := displayList.NativeDamage()
	clear, folded := frameClear(displayList, frame.Size, frame.Scale)
	// An opaque native clear changes how a translucent first fill blends.
	if folded && clear.A != 255 && C.wox_linux_window_per_pixel_alpha(native) == 0 {
		clear, folded = displayList.clearColor, false
	}
	result := C.wox_linux_window_begin_frame(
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
	)
	if result > 0 {
		if w.options.frameMetrics != nil {
			w.options.frameMetrics.dropFrame(displayList.frameID)
		}
		return
	}
	if result < 0 {
		if w.options.frameMetrics != nil {
			w.recordNativeResourceMetrics(native, displayList)
			w.options.frameMetrics.finishNativeFrame(displayList.frameID, time.Since(nativeStart), -1, false)
		}
		w.recordRenderError("begin OpenGL frame", result)
		return
	}

	result = encodeLinuxCommands(native, displayList, folded, nativeFontFamily, nativeMonospaceFontFamily)

	C.wox_linux_window_trace_encode(native)
	presentStart := time.Now()
	endResult := C.wox_linux_window_end_frame(native)
	presentCost := time.Since(presentStart)
	if result != 0 {
		if w.options.frameMetrics != nil {
			w.recordNativeResourceMetrics(native, displayList)
			w.options.frameMetrics.finishNativeFrame(displayList.frameID, time.Since(nativeStart), -1, false)
		}
		w.recordRenderError("encode OpenGL frame", result)
		return
	}
	result = endResult
	if w.options.frameMetrics != nil {
		if result == 0 && w.options.frameMetrics.trace.Load() != nil {
			var clips []Rect
			if nativeDamage.Width > 0 && nativeDamage.Height > 0 {
				clips = []Rect{nativeDamage}
			}
			w.options.frameMetrics.traceRaster(displayList.frameID, clips, false)
		}
		w.recordNativeResourceMetrics(native, displayList)
		w.options.frameMetrics.finishNativeFrame(displayList.frameID, time.Since(nativeStart)-presentCost, presentCost, result == 0)
	}
	if result != 0 {
		w.recordRenderError("finish OpenGL frame", result)
		return
	}
	w.drawings.remember(displayList, frame.Scale, fontFamily)
	accepted = true
}

// encodeLinuxCommands shares production drawing, transform and clip handling with offscreen fixtures.
func encodeLinuxCommands(native *C.WoxLinuxWindow, displayList *DisplayList, folded bool, nativeFontFamily, nativeMonospaceFontFamily *C.char) C.int32_t {
	var result C.int32_t
	transform := IdentityTransform()
	index := -1
	displayList.forEachCommand(func(command displayCommand) bool {
		index++
		if index == 0 && folded {
			return true
		}
		next := IdentityTransform()
		if command.transformed {
			next = command.transform
		}
		if next != transform {
			result = C.wox_linux_window_set_transform(native, C.float(next.A), C.float(next.B), C.float(next.C), C.float(next.D), C.float(next.TX), C.float(next.TY))
			if result != 0 {
				return false
			}
			transform = next
		}
		switch command.kind {
		case displayCommandFillRoundedRect:
			result = C.wox_linux_window_fill_rounded_rect(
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
			result = C.wox_linux_window_fill_convex_polygon(
				native,
				(*C.float)(unsafe.Pointer(&command.points[0])),
				C.int32_t(len(command.points)),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
		case displayCommandFillPolygon:
			result = C.wox_linux_window_fill_polygon(
				native,
				(*C.float)(unsafe.Pointer(&command.points[0])),
				C.int32_t(len(command.points)),
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
		case displayCommandStrokeRoundedRect:
			result = C.wox_linux_window_stroke_rounded_rect(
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
			text := C.CString(command.text)
			drawFontFamily := nativeFontFamily
			if command.style.Family == FontFamilyMonospace {
				drawFontFamily = nativeMonospaceFontFamily
			}
			result = C.wox_linux_window_draw_text(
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
				C.uint8_t(command.color.R),
				C.uint8_t(command.color.G),
				C.uint8_t(command.color.B),
				C.uint8_t(command.color.A),
			)
			C.free(unsafe.Pointer(text))
		case displayCommandDrawImage:
			region := command.sourceRect()
			result = C.wox_linux_window_draw_image(
				native,
				C.uint64_t(command.image.ID()),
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
		case displayCommandBeginEmbeddedSurfaceOverlay:
			if overlayHasContent(displayList.commands[index+1:]) {
				result = C.wox_linux_window_begin_embedded_surface_overlay(native)
			}
		case displayCommandFloatingMaterial:
			result = C.wox_linux_window_floating_material(
				native,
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
			result = C.wox_linux_window_begin_edge_fade(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height))
		case displayCommandEndOpacity:
			result = C.wox_linux_window_end_opacity(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height), C.float(command.opacity))
		case displayCommandBeginEdgeFade:
			result = C.wox_linux_window_begin_edge_fade(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height))
		case displayCommandEndEdgeFade:
			result = C.wox_linux_window_end_edge_fade(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height), C.float(command.radius), C.float(command.stroke))
		case displayCommandSetClipRect:
			if len(command.points) > 0 {
				result = C.wox_linux_window_set_clip_polygon(native, (*C.float)(unsafe.Pointer(&command.points[0])), C.int32_t(len(command.points)))
			} else {
				result = C.wox_linux_window_set_clip_rect(native, C.float(command.rect.X), C.float(command.rect.Y), C.float(command.rect.Width), C.float(command.rect.Height))
			}
		case displayCommandClearClip:
			result = C.wox_linux_window_clear_clip(native)
		}
		if result != 0 {
			return false
		}
		return true
	})

	return result
}

// woxGoLinuxRenderTrace routes native GTK/OpenGL diagnostics through Wox logging.
//
//export woxGoLinuxRenderTrace
func woxGoLinuxRenderTrace(message *C.char) {
	if message == nil {
		return
	}
	util.GetLogger().Info(context.Background(), "linux render trace: "+C.GoString(message))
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
func (w *platformWindow) recordNativeResourceMetrics(native *C.WoxLinuxWindow, displayList *DisplayList) {
	if w.options.frameMetrics == nil || displayList == nil {
		return
	}
	var stats C.WoxRendererResourceStats
	if native != nil && C.wox_linux_window_take_frame_resource_stats(native, &stats) == 0 {
		w.options.frameMetrics.recordRendererResources(displayList.frameID, rendererResourcesFromNative(stats))
		return
	}
	w.options.frameMetrics.recordEncodedResources(displayList)
}

// testLinuxResourceCacheGeneration wraps the native generation/release check for Go tests.
func testLinuxResourceCacheGeneration() int32 {
	return int32(C.wox_linux_test_resource_cache_generation())
}

// testLinuxDrawnTextFit wraps the native single-slot text layout for Go tests.
// It returns the drawn overflow in device pixels, the drawn line count, and the
// number of missing-font hexbox glyphs.
func testLinuxDrawnTextFit(text, fontFamily string, fontSize, scale float32) (int32, int32, int32) {
	nativeText := C.CString(text)
	defer C.free(unsafe.Pointer(nativeText))
	nativeFontFamily := C.CString(fontFamily)
	defer C.free(unsafe.Pointer(nativeFontFamily))
	var lines C.int32_t
	var unknownGlyphs C.int32_t
	overflow := int32(C.wox_linux_test_drawn_text_fit(nativeText, nativeFontFamily, C.float(fontSize), C.float(scale), &lines, &unknownGlyphs))
	return overflow, int32(lines), int32(unknownGlyphs)
}

func testLinuxResizeHit(x, y float32, width, height, grip int32) int32 {
	return int32(C.wox_linux_test_resize_hit(C.float(x), C.float(y), C.int32_t(width), C.int32_t(height), C.int32_t(grip)))
}

func nativeWindowMaterialAvailable() bool {
	return C.wox_linux_background_blur_available() != 0
}

func testLinuxWindowRequestsBackgroundBlur(screenshot, blurAvailable bool) bool {
	nativeScreenshot := C.int32_t(0)
	if screenshot {
		nativeScreenshot = 1
	}
	nativeBlur := C.int32_t(0)
	if blurAvailable {
		nativeBlur = 1
	}
	return C.wox_linux_test_window_requests_background_blur(nativeScreenshot, nativeBlur) != 0
}

func testLinuxCustomChromeCornerRadius(custom bool, requested float32) float32 {
	nativeCustom := C.int32_t(0)
	if custom {
		nativeCustom = 1
	}
	return float32(C.wox_linux_test_custom_chrome_corner_radius(nativeCustom, C.float(requested)))
}

func testLinuxWindowUsesPerPixelAlpha(application, nonactivating, screenshot, blurAvailable bool) bool {
	nativeApplication := C.int32_t(0)
	if application {
		nativeApplication = 1
	}
	nativeNonactivating := C.int32_t(0)
	if nonactivating {
		nativeNonactivating = 1
	}
	nativeScreenshot := C.int32_t(0)
	if screenshot {
		nativeScreenshot = 1
	}
	nativeBlur := C.int32_t(0)
	if blurAvailable {
		nativeBlur = 1
	}
	return C.wox_linux_test_window_uses_per_pixel_alpha(nativeApplication, nativeNonactivating, nativeScreenshot, nativeBlur) != 0
}

// Observe the production shape transitions on the active GTK backend.
func testLinuxCornerShape() (x11, rounded, accessory, square bool, status int) {
	var backend, body, strip, reset C.int32_t
	result := C.wox_linux_test_corner_shape(&backend, &body, &strip, &reset)
	return backend != 0, body != 0, strip != 0, reset != 0, int(result)
}

func testLinuxLayerShellStackLayer(topmost, screenshot, desktop bool) int32 {
	nativeTopmost := C.int32_t(0)
	if topmost {
		nativeTopmost = 1
	}
	nativeScreenshot := C.int32_t(0)
	if screenshot {
		nativeScreenshot = 1
	}
	nativeDesktop := C.int32_t(0)
	if desktop {
		nativeDesktop = 1
	}
	return int32(C.wox_linux_test_layer_shell_stack_layer(nativeTopmost, nativeScreenshot, nativeDesktop))
}

func testLinuxLayerShellExclusiveZone(screenshot bool) int32 {
	nativeScreenshot := C.int32_t(0)
	if screenshot {
		nativeScreenshot = 1
	}
	return int32(C.wox_linux_test_layer_shell_exclusive_zone(nativeScreenshot))
}

func testLinuxShouldCommitLayerBeforeSwap(presented, otherVisibleLayer bool) bool {
	nativePresented := C.int32_t(0)
	if presented {
		nativePresented = 1
	}
	nativeOther := C.int32_t(0)
	if otherVisibleLayer {
		nativeOther = 1
	}
	return C.wox_linux_test_should_commit_layer_before_swap(nativePresented, nativeOther) != 0
}

func testLinuxShouldScheduleOverlayPresent(accessoryChild, embeddedOverlayActive, overlayHasContent bool) bool {
	boolInt := func(v bool) C.int32_t {
		if v {
			return 1
		}
		return 0
	}
	return C.wox_linux_test_should_schedule_overlay_present(boolInt(accessoryChild), boolInt(embeddedOverlayActive), boolInt(overlayHasContent)) != 0
}

func testLinuxScheduleOverlayPresent(singleSurface, accessoryChild, embeddedOverlayActive, overlayHasContent bool) (scheduled, pending bool) {
	boolInt := func(v bool) C.int32_t {
		if v {
			return 1
		}
		return 0
	}
	var pendingOut C.int32_t
	scheduled = C.wox_linux_test_schedule_overlay_present(boolInt(singleSurface), boolInt(accessoryChild), boolInt(embeddedOverlayActive), boolInt(overlayHasContent), &pendingOut) != 0
	return scheduled, pendingOut != 0
}

func testLinuxAccessibilityStatusEnabled(busOwned, isEnabled, screenReaderEnabled, envForceEnabled, envForceDisabled bool) bool {
	boolInt := func(v bool) C.int32_t {
		if v {
			return 1
		}
		return 0
	}
	return C.wox_linux_test_accessibility_status_enabled(boolInt(busOwned), boolInt(isEnabled), boolInt(screenReaderEnabled), boolInt(envForceEnabled), boolInt(envForceDisabled)) != 0
}

func testLinuxTopAccessoryUsesSeparateSurface(ownerLayerShell, childLayerShell bool) bool {
	boolInt := func(v bool) C.int32_t {
		if v {
			return 1
		}
		return 0
	}
	return C.wox_linux_test_top_accessory_uses_separate_surface(boolInt(ownerLayerShell), boolInt(childLayerShell)) != 0
}

func testLinuxShouldContinueAnimationTick(closed, visible, pending bool) bool {
	boolInt := func(v bool) C.int32_t {
		if v {
			return 1
		}
		return 0
	}
	return C.wox_linux_test_should_continue_animation_tick(boolInt(closed), boolInt(visible), boolInt(pending)) != 0
}

func (w *platformWindow) consumePendingDamage() Rect {
	w.mu.Lock()
	defer w.mu.Unlock()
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

//export woxGoLinuxInfo
func woxGoLinuxInfo(message *C.char) {
	if message == nil {
		return
	}
	util.GetLogger().Info(context.Background(), C.GoString(message))
}

//export woxGoLinuxStart
func woxGoLinuxStart(runHandle C.uintptr_t) C.int32_t {
	state := cgo.Handle(runHandle).Value().(*linuxRunState)
	state.err = state.start()
	if C.wox_linux_background_blur_available() != 0 {
		util.GetLogger().Info(context.Background(), "linux window material: ext-background-effect-v1 blur")
	} else {
		util.GetLogger().Info(context.Background(), "linux window material: opaque theme wash")
	}
	if state.err == nil && os.Getenv(linuxRenderTraceEnvironment) == "1" {
		util.GetLogger().Info(context.Background(), fmt.Sprintf(
			"linux render trace enabled: %s=1 XDG_CURRENT_DESKTOP=%q XDG_SESSION_DESKTOP=%q DESKTOP_SESSION=%q XDG_SESSION_TYPE=%q GDK_BACKEND=%q DISPLAY=%q WAYLAND_DISPLAY=%q",
			linuxRenderTraceEnvironment,
			os.Getenv("XDG_CURRENT_DESKTOP"),
			os.Getenv("XDG_SESSION_DESKTOP"),
			os.Getenv("DESKTOP_SESSION"),
			os.Getenv("XDG_SESSION_TYPE"),
			os.Getenv("GDK_BACKEND"),
			os.Getenv("DISPLAY"),
			os.Getenv("WAYLAND_DISPLAY"),
		))
	}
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

//export woxGoLinuxCall
func woxGoLinuxCall(context C.uintptr_t) {
	cgo.Handle(context).Value().(func())()
}

//export woxGoLinuxDisplayChanged
func woxGoLinuxDisplayChanged(runHandle C.uintptr_t) {
	if runHandle == 0 {
		return
	}
	state := cgo.Handle(runHandle).Value().(*linuxRunState)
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

//export woxGoLinuxWindowDisplayChanged
func woxGoLinuxWindowDisplayChanged(context C.uintptr_t) {
	if context == 0 {
		return
	}
	window := cgo.Handle(context).Value().(*platformWindow)
	window.options.notifyDisplayChanged()
}

//export woxGoLinuxBoundsChanged
func woxGoLinuxBoundsChanged(context C.uintptr_t) {
	// GTK can configure the surface before its Go handle is bound or during teardown.
	if context == 0 {
		return
	}
	window := cgo.Handle(context).Value().(*platformWindow)
	window.options.notifyBoundsChanged()
}

//export woxGoLinuxFrame
func woxGoLinuxFrame(context C.uintptr_t, width C.float, height C.float, pixelWidth C.int32_t, pixelHeight C.int32_t, scale C.float, supportsSprites C.int32_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	window.drawFrame(FrameInfo{
		Size:      Size{Width: float32(width), Height: float32(height)},
		PixelSize: PixelSize{Width: int(pixelWidth), Height: int(pixelHeight)},
		Scale:     float32(scale),
	}, supportsSprites != 0)
}

//export woxGoLinuxFocus
func woxGoLinuxFocus(context C.uintptr_t, epoch C.uint64_t, active C.int32_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnFocus != nil {
		window.options.OnFocus(FocusEvent{Epoch: FocusEpoch(epoch), Active: active != 0})
	}
}

// woxGoLinuxCloseRequested lets application windows save or hide before GTK destroys them.
//
//export woxGoLinuxCloseRequested
func woxGoLinuxCloseRequested(context C.uintptr_t) C.int32_t {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnCloseRequested == nil {
		return 0
	}
	window.options.OnCloseRequested()
	return 1
}

//export woxGoLinuxDestroyed
func woxGoLinuxDestroyed(context C.uintptr_t, epoch C.uint64_t, active C.int32_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if active != 0 && window.options.OnFocus != nil {
		window.options.OnFocus(FocusEvent{Epoch: FocusEpoch(epoch), Active: false})
	}
	window.markClosed()
}

// woxGoLinuxKey forwards a normalized GDK key event into the window callback.
//
//export woxGoLinuxKey
func woxGoLinuxKey(context C.uintptr_t, key *C.char, modifiers C.uint8_t, down C.int32_t, repeat C.int32_t, composing C.int32_t) C.int32_t {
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

// woxGoLinuxTextInput forwards GtkIMContext commit and preedit changes.
//
//export woxGoLinuxTextInput
func woxGoLinuxTextInput(context C.uintptr_t, kind C.uint8_t, text *C.char) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnTextInput != nil {
		window.options.OnTextInput(TextInputEvent{Kind: TextInputEventKind(kind), Text: C.GoString(text)})
	}
}

// woxGoLinuxObservePointer records desktop pointer coordinates for tooltip tracking.
//
//export woxGoLinuxObservePointer
func woxGoLinuxObservePointer(context C.uintptr_t, desktopX C.float, desktopY C.float, inside C.int32_t) {
	mouse.ObserveWindowPointer(uintptr(context), mouse.Point{X: float64(desktopX), Y: float64(desktopY)}, inside != 0)
}

// woxGoLinuxPointer forwards GDK mouse and trackpad events in logical coordinates.
//
//export woxGoLinuxPointer
func woxGoLinuxPointer(context C.uintptr_t, kind C.uint8_t, x C.float, y C.float, button C.uint8_t, scrollX C.float, scrollY C.float, wheelTicks C.double, smooth C.uint8_t, modifiers C.uint8_t) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnPointer != nil {
		var phase ScrollPhase
		if smooth != 0 {
			phase = input.ScrollPhaseDirect
		}
		window.options.OnPointer(PointerEvent{
			Kind:       PointerEventKind(kind),
			Position:   Point{X: float32(x), Y: float32(y)},
			Button:     PointerButton(button),
			Scroll:     Point{X: float32(scrollX), Y: float32(scrollY)},
			WheelTicks: float64(wheelTicks), ScrollPhase: phase,
			Modifiers: KeyModifiers(modifiers),
		})
	}
}

//export woxGoLinuxFileDrop
func woxGoLinuxFileDrop(context C.uintptr_t, paths *C.char) {
	window := cgo.Handle(context).Value().(*platformWindow)
	if window.options.OnFileDrop == nil || paths == nil {
		return
	}
	values := splitFileDropPayload(C.GoString(paths))
	if len(values) > 0 {
		window.options.OnFileDrop(values)
	}
}

// testLinuxEdgeFade reads native mask pixels from an offscreen GL target.
func testLinuxEdgeFade(scale, top, bottom float32) ([]byte, int) {
	size := int(96 * scale)
	pixels := make([]byte, size*size*4)
	status := C.wox_linux_test_edge_fade((*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.int32_t(size), C.float(scale), C.float(top), C.float(bottom))
	return pixels, int(status)
}

// platformConfigureSoftwareRendering configures Mesa before any GLArea is realized.
// Set only the native environment so Go-launched children (including a restart)
// do not inherit a forced backend after the persisted preference is turned off.
func platformConfigureSoftwareRendering(enabled bool) {
	if enabled {
		if C.wox_linux_enable_software_rendering() == 0 {
			util.GetLogger().Error(context.Background(), "failed to configure Linux software rendering")
		} else {
			util.GetLogger().Info(context.Background(), "Linux software rendering requested: Mesa software OpenGL")
		}
	}
}

// showInactive displays a focusable window without activating it.
func (w *platformWindow) showInactive() (FocusEpoch, error) {
	native, err := w.openNative()
	if err != nil {
		return 0, err
	}
	epoch := C.wox_linux_window_show_inactive(native)
	if epoch == 0 {
		return 0, errors.New("could not show inactive window")
	}
	return FocusEpoch(epoch), nil
}

// focusWindow asserts keyboard focus on an already-visible window.
func (w *platformWindow) focusWindow() error {
	_, err := w.show()
	return err
}

// testLinuxOpacity reads the native group's offscreen premultiplied RGBA result.
func testLinuxOpacity(scale, opacity float32) ([]byte, int) {
	size := int(96 * scale)
	pixels := make([]byte, size*size*4)
	status := C.wox_linux_test_opacity((*C.uint8_t)(unsafe.Pointer(&pixels[0])), C.int32_t(size), C.float(scale), C.float(opacity))
	return pixels, int(status)
}
