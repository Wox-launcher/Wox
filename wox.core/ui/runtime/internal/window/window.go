package window

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"wox/util/screen"
)

const (
	defaultWindowWidth  = 760
	defaultWindowHeight = 480
	defaultWindowTitle  = "Wox Go UI"
)

var softwareRenderingEnabled atomic.Bool

// ConfigureSoftwareRendering selects the platform rendering backend before opening any windows.
func ConfigureSoftwareRendering(enabled bool) {
	softwareRenderingEnabled.Store(enabled)
	platformConfigureSoftwareRendering(enabled)
}

// SoftwareRenderingEnabled reports whether software rendering was enabled for this process.
func SoftwareRenderingEnabled() bool { return softwareRenderingEnabled.Load() }

var errWindowClosed = errors.New("woxui: window is closed")

// windowLifecycle tracks the portable Close/OnClosed state machine for Window.
type windowLifecycle uint32

const (
	windowLifecycleOpen windowLifecycle = iota
	windowLifecycleClosing
	windowLifecycleClosed
)

// FocusEpoch identifies one show/focus lifetime of a window.
type FocusEpoch uint64

// FileDialogOptions configures a single-selection native file dialog.
type FileDialogOptions struct {
	Directory bool
	// Filter is a semicolon-separated list of extension patterns such as "*.png;*.jpg".
	// Empty accepts every file. Filtering only affects the picker, not typed paths.
	Filter string
}

// SaveFileOptions configures a platform-native save dialog with overwrite confirmation.
type SaveFileOptions struct {
	Title           string
	DefaultFileName string
	Extension       string
}

// FrameInfo describes both the logical layout space and its backing surface.
type FrameInfo struct {
	Size      Size
	PixelSize PixelSize
	Scale     float32
	// Damage is the logical region requiring redraw; the zero value means the complete frame.
	Damage Rect
	// WindowFocused is populated by the widget Host from the latest native focus event.
	WindowFocused bool
}

// FocusEvent reports whether this window's focus domain owns keyboard input.
// Moving focus between child or owned native surfaces in the same domain does not emit a blur.
type FocusEvent struct {
	Epoch  FocusEpoch
	Active bool
}

// WindowRole selects taskbar, coordinate, and focus behavior. It does not
// select window material; Open always applies the process default except for
// WindowRoleScreenshot, which shows the desktop.
type WindowRole uint8

const (
	WindowRoleUtility WindowRole = iota
	WindowRoleApplication
	WindowRoleScreenshot
	WindowRoleDesktop
)

// FileDragStatus reports how a native file drag ended.
type FileDragStatus uint8

const (
	FileDragStatusSuccess FileDragStatus = iota
	FileDragStatusCancel
	FileDragStatusCancelInSource
	FileDragStatusPending
)

// WindowOptions configures a launcher window using platform-neutral units and behavior.
// Size is the preferred initial logical client size; FrameInfo reports the actual drawable size.
type WindowOptions struct {
	Title string
	Size  Size
	Role  WindowRole
	// WaylandAppID overrides the process app ID for an independently identified toplevel.
	WaylandAppID string
	// Icon replaces the process icon on the taskbar and dock for this window.
	Icon *Image
	// Resizable enables native edge resizing for frameless windows.
	Resizable bool
	// AsyncHeightExpansion lets Windows defer downward growth until the prepared
	// surface is ready. Bounds reports the visible size until OnBoundsChanged.
	AsyncHeightExpansion bool
	// MinSize is the smallest logical size the user can drag a resizable window to.
	// A zero width or height leaves that axis unconstrained.
	MinSize Size
	// AspectRatio constrains native resizing to width/height when greater than zero.
	AspectRatio float32
	// Nonactivating keeps tooltips and recording chrome visible without stealing
	// focus. It is a focus policy only; native window materials still apply.
	Nonactivating bool
	// Popup requests a non-grabbing surface relative to a mapped parent.
	Popup *PopupPlacement
	// CanFocusWithoutActivation lets a macOS utility window take keyboard focus
	// while Secure Input prevents app activation. Other platforms ignore it.
	CanFocusWithoutActivation bool
	// Transparent removes native backdrop materials so per-pixel alpha reaches the desktop.
	Transparent bool
	// PassThroughTransparent restricts native input to painted pixels on supported platforms.
	PassThroughTransparent bool
	// Topmost raises a utility window above the launcher so preview overlays
	// cannot open behind Wox when both share the floating window band.
	Topmost bool
	// ExcludeFromCapture keeps transient overlays such as the recording countdown
	// out of desktop captures on platforms that support capture exclusion.
	ExcludeFromCapture bool
	HideOnBlur         bool
	OnFrame            func(displayList *DisplayList, frame FrameInfo)
	// OnFramePresented observes successful native presentation on the rendering thread.
	OnFramePresented func(frameID uint64, presentedAt time.Time)
	// OnBeforeFocus runs on the UI thread after app activation and before the native window
	// claims first-responder input focus (macOS uses this to prepare input state before AppKit
	// binds an IMK session; other platforms may ignore it).
	OnBeforeFocus              func()
	OnFocus                    func(event FocusEvent)
	OnKey                      func(event KeyEvent) bool
	OnTextInput                func(event TextInputEvent)
	OnPointer                  func(event PointerEvent)
	OnFileDrop                 func(paths []string)
	OnFileDragEnded            func(status FileDragStatus)
	OnWebViewMessage           func(message string)
	OnWebViewHideRequested     func()
	OnWebViewTooltip           func(event WebViewTooltipEvent)
	OnWebViewNavigationChanged func(state WebViewNavigationState)
	// OnBoundsChanged signals native moves, resizes and display transitions on the UI thread.
	// Defer dependent geometry updates until the native event has returned.
	OnBoundsChanged func()
	// OnDisplayChanged signals OS display topology, resolution, work-area, or DPI scale changes
	// on the UI thread after native window scale state has been refreshed.
	OnDisplayChanged func()
	// OnOcclusionChanged reports whether the window is completely occluded by other windows.
	// Supported platforms emit transitions so always-resident windows can pause idle timers.
	OnOcclusionChanged func(occluded bool)
	// OnEnvironmentChanged receives Windows broadcasts about user or system environment changes.
	OnEnvironmentChanged func()
	// OnStickyWindowChanged receives the Windows hook notification used by overlays
	// that follow a foreign native window. Other platforms ignore it.
	OnStickyWindowChanged func(target uintptr)
	OnCloseRequested      func()
	// OnMaximizeRequested preserves the host's maximize/restore policy for native caption buttons.
	OnMaximizeRequested func()
	// TitleBarControls opts into platform-owned caption controls where supported.
	TitleBarControls TitleBarControls
	OnClosed         func()
	frameMetrics     *frameMetricsRecorder
}

func (o *WindowOptions) notifyBoundsChanged() {
	if o.OnBoundsChanged != nil {
		o.OnBoundsChanged()
	}
}

func (o *WindowOptions) notifyDisplayChanged() {
	if o.OnDisplayChanged != nil {
		o.OnDisplayChanged()
	}
}

// PopupPlacement uses logical coordinates in the parent's content area.
type PopupPlacement struct {
	Parent *Window
	Anchor Rect
	Side   PopupSide
	Gap    float32
}

type PopupSide string

const (
	PopupTop    PopupSide = "top"
	PopupBottom PopupSide = "bottom"
	PopupLeft   PopupSide = "left"
	PopupRight  PopupSide = "right"
)

// TitleBarControls describes native caption visibility in logical units.
// Minimize also shows a disabled zoom button when Maximize is false, as in Settings.
// The zero value keeps launcher and overlay windows free of caption controls.
type TitleBarControls struct {
	Height   float32
	Close    bool
	Minimize bool
	Maximize bool
}

// Window wraps the native implementation selected for the current platform.
type Window struct {
	popupParentID WindowID
	native        *platformWindow
	metrics       *frameMetricsRecorder
	fontFamily    atomic.Value // string; last successfully applied SetFontFamily value
	lifecycle     atomic.Uint32
	// measureTextFn supplies metrics for isolated bitmaps and windowless tests.
	measureTextFn func(text string, style TextStyle, carets []float32) (TextMetrics, error)
	// closeFn overrides native close for tests so failure/rollback can be exercised without a platform window.
	closeFn func() error
	// userOnClosed is the caller-supplied OnClosed, invoked after the window reaches closed.
	userOnClosed func()
}

// Open creates a hidden window. It must be called from Run's start callback or a UI callback.
func Open(options WindowOptions) (*Window, error) {
	if options.Title == "" {
		options.Title = defaultWindowTitle
	}
	if options.Size.Width <= 0 {
		options.Size.Width = defaultWindowWidth
	}
	if options.Size.Height <= 0 {
		options.Size.Height = defaultWindowHeight
	}

	window := &Window{userOnClosed: options.OnClosed, metrics: newFrameMetricsRecorder()}
	window.metrics.onPresented = options.OnFramePresented
	window.lifecycle.Store(uint32(windowLifecycleOpen))
	options.frameMetrics = window.metrics
	// Bind closed state to the real native teardown callback, including external destroys.
	options.OnClosed = window.handleNativeClosed
	native, err := openPlatformWindow(options)
	if err != nil {
		return nil, err
	}
	window.native = native
	if windowUsesDefaultMaterial(options.Role) {
		if err := native.setAppearance(DefaultAppearanceIsDark()); err != nil {
			_ = native.close()
			return nil, err
		}
	}
	return window, nil
}

// PopupParentID identifies a managed owner that uses compositor-positioned popups.
// An empty ID keeps the backend's normal independent overlay positioning.
func (w *Window) PopupParentID() WindowID {
	if w == nil {
		return ""
	}
	return w.popupParentID
}

// FrameMetrics returns a detached snapshot of timings collected since the last reset.
func (w *Window) FrameMetrics() FrameMetricsSnapshot {
	if w == nil {
		return FrameMetricsSnapshot{}
	}
	return w.metrics.current()
}

// FrameSequence identifies the latest begun frame and does not reset with diagnostics.
func (w *Window) FrameSequence() uint64 {
	if w == nil || w.metrics == nil {
		return 0
	}
	w.metrics.mu.Lock()
	defer w.metrics.mu.Unlock()
	return w.metrics.nextFrameID
}

// SoftwareRendering reports the window's raster backend. Call on the UI thread.
func (w *Window) SoftwareRendering() bool {
	if w != nil && w.native != nil {
		if backend, ok := any(w.native).(interface{ softwareRendering() bool }); ok {
			return backend.softwareRendering()
		}
	}
	return SoftwareRenderingEnabled()
}

// ResetFrameMetrics starts a fresh measurement interval without disturbing in-flight rendering.
func (w *Window) ResetFrameMetrics() {
	if w == nil {
		return
	}
	w.metrics.reset()
}

// RecordFramePhase attaches a portable Host phase to the native frame that owns the display list.
func (w *Window) RecordFramePhase(frameID uint64, phase FrameMetricPhase, duration time.Duration) {
	if w == nil {
		return
	}
	w.metrics.recordPhase(frameID, phase, duration)
}

// RecordFrameCounts stores retained tree, display-list sizes, and pre-diagnostic logical damage for one frame.
func (w *Window) RecordFrameCounts(frameID uint64, nodes, commands, accessibilityNodes int, logicalDamage Rect) {
	if w == nil {
		return
	}
	w.metrics.recordCounts(frameID, nodes, commands, accessibilityNodes, logicalDamage)
}

// RecordFrameWork stores portable Host visit and reuse counts for one frame.
func (w *Window) RecordFrameWork(frameID uint64, work FrameWorkMetrics) {
	if w == nil {
		return
	}
	w.metrics.recordWork(frameID, work)
}

// RecordFrameRendererResources stores native encode-time resource counters for one frame.
func (w *Window) RecordFrameRendererResources(frameID uint64, resources FrameRendererResourceMetrics) {
	if w == nil {
		return
	}
	w.metrics.recordRendererResources(frameID, resources)
}

// Show begins a new focus lifetime and requests platform activation.
// A later FocusEvent with Active set confirms that the platform granted the request.
func (w *Window) Show() (FocusEpoch, error) {
	if w == nil || w.native == nil {
		return 0, errors.New("window is not initialized")
	}
	return w.native.show()
}

// Hide ends the current focus lifetime.
func (w *Window) Hide() error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.hide()
}

// SetMinSize updates the logical minimum used by native interactive resizing.
func (w *Window) SetMinSize(size Size) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	if size.Width < 0 || size.Height < 0 {
		return errors.New("window minimum size must not be negative")
	}
	if native, ok := any(w.native).(interface{ setMinSize(Size) error }); ok {
		return native.setMinSize(size)
	}
	return ErrPlatformUnsupported
}

// SetBounds moves and resizes the window in logical virtual-desktop coordinates.
func (w *Window) SetBounds(bounds Rect) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return errors.New("window bounds must have a positive size")
	}
	return w.native.setBounds(bounds)
}

// SetBoundsOnDisplay preserves a resolved monitor when per-monitor logical desktops overlap.
// Platforms with a unified logical desktop use the normal bounds path.
func (w *Window) SetBoundsOnDisplay(bounds Rect, display screen.Display) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return errors.New("window bounds must have a positive size")
	}
	if native, ok := any(w.native).(interface {
		setBoundsOnDisplay(Rect, screen.Display) error
	}); ok && display.Scale > 0 {
		return native.setBoundsOnDisplay(bounds, display)
	}
	return w.SetBounds(bounds)
}

// BoundsDisplay resolves Windows' per-monitor coordinate ambiguity before layout clips a window.
// current selects the actual native monitor after dragging; other platforms retain logical lookup.
func (w *Window) BoundsDisplay(bounds Rect, current bool, displays []screen.Display) (screen.Display, error) {
	if w == nil || w.native == nil {
		return screen.Display{}, errors.New("window is not initialized")
	}
	if native, ok := any(w.native).(interface {
		boundsDisplay(Rect, bool, []screen.Display) (screen.Display, error)
	}); ok {
		return native.boundsDisplay(bounds, current, displays)
	}
	return screen.Display{}, nil
}

// Bounds returns the current window rectangle in logical virtual-desktop coordinates.
func (w *Window) Bounds() (Rect, error) {
	if w == nil || w.native == nil {
		return Rect{}, errors.New("window is not initialized")
	}
	return w.native.bounds()
}

// SetTopAccessory attaches a nonactivating window above the parent's content.
// It can receive presses to start a parent drag or use SetPointerPassthrough.
// The backend owns its width and position during moves. Height is in logical units.
// Passing nil releases the attachment after hiding the accessory.
func (w *Window) SetTopAccessory(parent *Window, height float32) error {
	if w == nil || w.native == nil || (parent != nil && parent.native == nil) {
		return errors.New("window is not initialized")
	}
	setter, ok := any(w.native).(interface {
		setTopAccessory(*platformWindow, float32) error
	})
	if !ok {
		return ErrPlatformUnsupported
	}
	if parent == nil {
		return setter.setTopAccessory(nil, 0)
	}
	if parent == w || !(height > 0) {
		return errors.New("invalid top accessory attachment")
	}
	return setter.setTopAccessory(parent.native, height)
}

// SetMoveParent lets the window server translate this window together with its
// parent during an interactive drag. Nil detaches it at its current position.
// Backends without native grouped movement return ErrPlatformUnsupported.
func (w *Window) SetMoveParent(parent *Window) error {
	if w == nil || w.native == nil || (parent != nil && parent.native == nil) {
		return errors.New("window is not initialized")
	}
	if parent == w {
		return errors.New("window cannot be its own move parent")
	}
	setter, ok := any(w.native).(interface{ setMoveParent(*platformWindow) error })
	if !ok {
		return ErrPlatformUnsupported
	}
	if parent == nil {
		return setter.setMoveParent(nil)
	}
	return setter.setMoveParent(parent.native)
}

// CapturePNG writes the current native window pixels for visual automation.
func (w *Window) CapturePNG(path string) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	path = strings.TrimSpace(path)
	if path == "" || !filepath.IsAbs(path) {
		return errors.New("window capture path must be absolute")
	}
	return w.native.capturePNG(path)
}

// Center resizes the window and centers it in the current display work area.
// Native backends clamp oversized requests so management windows remain reachable.
func (w *Window) Center(size Size) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	if size.Width <= 0 || size.Height <= 0 {
		return errors.New("window size must be positive")
	}
	return w.native.center(size)
}

// CenterOnMouseScreen resizes and centers the window in the work area under the pointer.
func (w *Window) CenterOnMouseScreen(size Size) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	if size.Width <= 0 || size.Height <= 0 {
		return errors.New("window size must be positive")
	}

	mouseScreen := screen.GetMouseScreen()
	if mouseScreen.Width <= 0 || mouseScreen.Height <= 0 {
		return w.Center(size)
	}

	width := min(size.Width, float32(mouseScreen.Width))
	height := min(size.Height, float32(mouseScreen.Height))
	return w.SetBounds(Rect{
		X:      float32(mouseScreen.X) + (float32(mouseScreen.Width)-width)/2,
		Y:      float32(mouseScreen.Y) + (float32(mouseScreen.Height)-height)/2,
		Width:  width,
		Height: height,
	})
}

// StartDragging hands the active primary-pointer gesture to the native window manager.
func (w *Window) StartDragging() error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.startDragging()
}

// StartFileDrag exports existing files through the platform's native drag session.
func (w *Window) StartFileDrag(paths []string) (FileDragStatus, error) {
	if w == nil || w.native == nil {
		return FileDragStatusCancel, errors.New("window is not initialized")
	}
	paths = existingFileDragPaths(paths)
	if len(paths) == 0 {
		return FileDragStatusCancel, errors.New("file drag has no existing absolute paths")
	}
	return w.native.startFileDrag(paths)
}

// existingFileDragPaths validates at use time, including files deleted since query.
func existingFileDragPaths(paths []string) []string {
	files := make([]string, 0, len(paths))
	for _, path := range paths {
		path = filepath.Clean(strings.TrimSpace(path))
		if !filepath.IsAbs(path) {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			files = append(files, path)
		}
	}
	return files
}

// Minimize sends the window to the platform taskbar or dock.
func (w *Window) Minimize() error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.minimize()
}

// SetTopmost keeps the window above other applications, or returns it to normal stacking.
func (w *Window) SetTopmost(enabled bool) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.setTopmost(enabled)
}

// SetHideOnBlur changes whether the current window hides after leaving its focus domain.
func (w *Window) SetHideOnBlur(enabled bool) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.setHideOnBlur(enabled)
}

// FocusReadyForBlur reports whether a newly shown window can accept an external focus transition.
func (w *Window) FocusReadyForBlur() bool {
	return w != nil && w.native != nil && w.native.focusReadyForBlur()
}

// SetAppearance updates native window materials to match the active light or dark theme.
func (w *Window) SetAppearance(isDark bool) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.setAppearance(isDark)
}

// SetFontFamily changes the window-wide UI font while preserving platform fallback when family is empty or unavailable.
func (w *Window) SetFontFamily(family string) error {
	if w == nil || (w.native == nil && w.measureTextFn == nil) {
		return errors.New("window is not initialized")
	}
	if !w.isOpen() {
		return errWindowClosed
	}
	family = strings.TrimSpace(family)
	if w.native != nil {
		if err := w.native.setFontFamily(family); err != nil {
			return err
		}
	}
	w.fontFamily.Store(family)
	return nil
}

// Invalidate requests another frame without starting a continuous render loop.
func (w *Window) Invalidate() error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	w.metrics.traceRequest()
	return w.native.invalidate()
}

// InvalidateInteractive requests a prompt frame for an edit or its results.
// Backends without a separate interactive path use normal invalidation.
func (w *Window) InvalidateInteractive() error {
	if w != nil && w.native != nil {
		if backend, ok := any(w.native).(interface{ invalidateInteractive() error }); ok {
			w.metrics.traceRequest()
			return backend.invalidateInteractive()
		}
	}
	return w.Invalidate()
}

// InvalidateRect requests another frame for one logical client region.
func (w *Window) InvalidateRect(rect Rect) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	w.metrics.traceRequest()
	if rect.Width <= 0 || rect.Height <= 0 {
		return w.native.invalidate()
	}
	return w.native.invalidateRect(rect)
}

// DisplayListDamageCullingEnabled reports whether the native renderer can preserve every pixel outside Damage.
func (w *Window) DisplayListDamageCullingEnabled() bool {
	return w != nil && w.native != nil && w.native.displayListDamageCullingEnabled()
}

// RequestAnimationFrame coalesces one vsync-backed invalidation for the next display refresh.
func (w *Window) RequestAnimationFrame() error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	w.metrics.traceRequest()
	return w.native.requestAnimationFrame()
}

// StopAnimationFrames releases the platform vsync callback while no animation is active.
func (w *Window) StopAnimationFrames() error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.stopAnimationFrames()
}

// DispatchPointer sends portable input directly to an independently managed raw window.
func (w *Window) DispatchPointer(event PointerEvent) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return Call(func() {
		if w.native.options.OnPointer != nil {
			w.native.options.OnPointer(event)
		}
	})
}

// DispatchKey sends portable keyboard input directly to an independently managed raw window.
func (w *Window) DispatchKey(event KeyEvent) (bool, error) {
	if w == nil || w.native == nil {
		return false, errors.New("window is not initialized")
	}
	handled := false
	err := Call(func() {
		if w.native.options.OnKey != nil {
			handled = w.native.options.OnKey(event)
		}
	})
	return handled, err
}

// SetTextInputState enables or disables IME delivery and positions native candidate UI.
func (w *Window) SetTextInputState(state TextInputState) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.setTextInputState(state)
}

// SetPointerCursor updates the native cursor for the current pointer target.
func (w *Window) SetPointerCursor(cursor PointerCursor) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.setPointerCursor(cursor)
}

// MeasureText measures one line using the same system font as DrawText.
// It must be called from Run's start callback or a UI callback.
// Results are cached by (text, style, font family) so layout hot paths avoid repeated CGO.
func (w *Window) MeasureText(text string, style TextStyle) (TextMetrics, error) {
	if w == nil || (w.native == nil && w.measureTextFn == nil) {
		return TextMetrics{}, errors.New("window is not initialized")
	}
	// Only an open window may answer from cache or native; closing matches platform measure failures.
	if !w.isOpen() {
		return TextMetrics{}, errWindowClosed
	}
	if text == "" {
		return TextMetrics{}, nil
	}
	if style.Size <= 0 {
		return TextMetrics{}, errors.New("text size must be positive")
	}
	style.normalizeFont()
	key := textMetricsCacheKey{text: text, size: style.Size, weight: style.Weight, family: w.currentFontFamily(), kind: style.Family, italic: style.Italic}
	if metrics, ok := globalTextMetricsCache.get(key); ok {
		return metrics, nil
	}
	metrics, err := w.measureText(text, style, nil)
	if err != nil {
		return metrics, err
	}
	globalTextMetricsCache.put(key, metrics)
	return metrics, nil
}

// MeasureTextCarets returns the leading X of each rune in the fully shaped line,
// in logical units from its left edge. Ligatures can share a position. Keep these
// per-layout arrays out of the global cache used for ordinary width queries.
func (w *Window) MeasureTextCarets(text string, style TextStyle) (TextMetrics, []float32, error) {
	if w == nil || (w.native == nil && w.measureTextFn == nil) || !w.isOpen() {
		return TextMetrics{}, nil, errWindowClosed
	}
	if text == "" {
		return TextMetrics{}, nil, nil
	}
	if style.Size <= 0 {
		return TextMetrics{}, nil, errors.New("text size must be positive")
	}
	style.normalizeFont()
	carets := make([]float32, utf8.RuneCountInString(text))
	metrics, err := w.measureText(text, style, carets)
	return metrics, carets, err
}

// measureText calls the injectable test backend or the native platform measurer.
func (w *Window) measureText(text string, style TextStyle, carets []float32) (TextMetrics, error) {
	if w.measureTextFn != nil {
		return w.measureTextFn(text, style, carets)
	}
	return w.native.measureText(text, style, carets)
}

// FontFamily returns the last font family applied via SetFontFamily.
func (w *Window) FontFamily() string {
	return w.currentFontFamily()
}

// currentFontFamily returns the last font family applied via SetFontFamily.
func (w *Window) currentFontFamily() string {
	if w == nil {
		return ""
	}
	if value := w.fontFamily.Load(); value != nil {
		return value.(string)
	}
	return ""
}

// PickFile opens the platform file picker owned by this window.
// An empty path with no error means the user cancelled the dialog.
func (w *Window) PickFile(options FileDialogOptions) (string, error) {
	if w == nil || w.native == nil {
		return "", errors.New("window is not initialized")
	}
	return w.native.pickFile(options)
}

// SaveFile opens the platform save picker. An empty path means the user cancelled.
func (w *Window) SaveFile(options SaveFileOptions) (string, error) {
	if w == nil || w.native == nil {
		return "", errors.New("window is not initialized")
	}
	options.Title = strings.TrimSpace(options.Title)
	options.DefaultFileName = strings.TrimSpace(options.DefaultFileName)
	if options.DefaultFileName != "" {
		options.DefaultFileName = filepath.Base(options.DefaultFileName)
	}
	options.Extension = strings.TrimPrefix(strings.TrimSpace(options.Extension), ".")
	return w.native.saveFile(options)
}

// SetPointerPassthrough controls whether pointer input reaches windows below this surface.
func (w *Window) SetPointerPassthrough(enabled bool) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.setPointerPassthrough(enabled)
}

// OpenExternalURL asks the desktop to open a web URL or email draft in the user's default application.
func (w *Window) OpenExternalURL(rawURL string) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	return w.native.openExternalURL(rawURL)
}

func splitFileDropPayload(payload string) []string {
	parts := strings.Split(payload, "\n")
	paths := make([]string, 0, len(parts))
	for _, path := range parts {
		if path = strings.TrimSpace(path); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

// Close releases the native window. Run returns after the final window closes.
func (w *Window) Close() error {
	if w == nil || (w.native == nil && w.measureTextFn == nil && w.closeFn == nil) {
		return errors.New("window is not initialized")
	}
	if !w.beginClose() {
		return nil
	}
	if w.native != nil {
		clearAccessibility(w.native)
	}

	var err error
	switch {
	case w.closeFn != nil:
		err = w.closeFn()
	case w.native != nil:
		err = w.native.close()
	default:
		// Test windows without a native backend treat Close as a successful teardown.
		w.handleNativeClosed()
		return nil
	}
	if err != nil {
		// Native close failed and the window remains usable.
		w.abortClose()
		return err
	}
	// Successful native close invokes OnClosed; finishClosed is idempotent if it already ran.
	w.finishClosed()
	return nil
}

// beginClose transitions open → closing. Returns false when already closing or closed.
func (w *Window) beginClose() bool {
	return w.lifecycle.CompareAndSwap(uint32(windowLifecycleOpen), uint32(windowLifecycleClosing))
}

// abortClose rolls closing → open after a failed native close.
func (w *Window) abortClose() {
	w.lifecycle.CompareAndSwap(uint32(windowLifecycleClosing), uint32(windowLifecycleOpen))
}

// finishClosed transitions open/closing → closed once the native window is gone.
func (w *Window) finishClosed() {
	for {
		current := w.lifecycle.Load()
		if windowLifecycle(current) == windowLifecycleClosed {
			return
		}
		if w.lifecycle.CompareAndSwap(current, uint32(windowLifecycleClosed)) {
			return
		}
	}
}

// handleNativeClosed is installed as WindowOptions.OnClosed so external native destroys
// mark the wrapper closed even when Close() was never called.
func (w *Window) handleNativeClosed() {
	w.finishClosed()
	onClosed := w.userOnClosed
	w.userOnClosed = nil
	if onClosed != nil {
		onClosed()
	}
}

// ClearImageCache releases retained native raster entries on platforms that cache them.
func (w *Window) ClearImageCache() {
	if w == nil || w.native == nil || !w.isOpen() {
		return
	}
	if native, ok := any(w.native).(interface{ clearImageCache() }); ok {
		native.clearImageCache()
	}
}

func (w *Window) isClosed() bool {
	return windowLifecycle(w.lifecycle.Load()) == windowLifecycleClosed
}

func (w *Window) isOpen() bool {
	return windowLifecycle(w.lifecycle.Load()) == windowLifecycleOpen
}

// DefaultWindowCornerRadius is the platform clip used when custom chrome does not author a radius.
const DefaultWindowCornerRadius float32 = 14

// SetTitleBarControls updates native captions without changing portable title-bar layout.
// Platforms with Go-rendered captions keep using their existing widgets.
func (w *Window) SetTitleBarControls(controls TitleBarControls) error {
	if w == nil || w.native == nil {
		return errWindowClosed
	}
	if native, ok := any(w.native).(interface{ setTitleBarControls(TitleBarControls) error }); ok {
		return native.setTitleBarControls(controls)
	}
	return nil
}

// SetWindowChrome clips the authored outline; nil radius keeps the default shape.
// Linux can retain blur inside that outline. Passing false for backgroundBlur
// keeps transparent image-theme margins clear. Other platforms retain their native policy.
func (w *Window) SetWindowChrome(custom bool, radius *int, backgroundBlur ...bool) error {
	if w == nil || w.native == nil {
		return errors.New("window is not initialized")
	}
	value := float32(-1)
	if radius != nil {
		if *radius < 0 {
			return errors.New("window corner radius must be non-negative")
		}
		value = float32(*radius)
	}
	return w.native.setWindowChrome(custom, value, backgroundBlur...)
}

// ShowInactive displays the native window without stealing the foreground focus.
func (w *Window) ShowInactive() (FocusEpoch, error) {
	if w == nil || w.native == nil {
		return 0, errWindowClosed
	}
	return w.native.showInactive()
}

// Focus asserts keyboard focus on an already-visible window without re-rendering it.
func (w *Window) Focus() error {
	if w == nil || w.native == nil || !w.isOpen() {
		return errWindowClosed
	}
	return w.native.focusWindow()
}
