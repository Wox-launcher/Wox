//go:build !windows && !darwin && !linux

package window

import "wox/util/clipboard"

type platformWindow struct{}

func nativeWindowMaterialAvailable() bool {
	return false
}

func RunTask(func() error) error { return ErrPlatformUnsupported }

func platformRun(start func() error) error {
	return ErrPlatformUnsupported
}

func platformCall(fn func()) error {
	return ErrPlatformUnsupported
}

func platformPost(fn func()) error {
	return ErrPlatformUnsupported
}

func platformCursorPosition() (Point, bool) {
	return Point{}, false
}

func openPlatformWindow(options WindowOptions) (*platformWindow, error) {
	return nil, ErrPlatformUnsupported
}

func (w *platformWindow) show() (FocusEpoch, error) {
	return 0, ErrPlatformUnsupported
}

func (w *platformWindow) hide() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) setBounds(bounds Rect) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) bounds() (Rect, error) {
	return Rect{}, ErrPlatformUnsupported
}

func (w *platformWindow) capturePNG(path string) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) center(size Size) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) startDragging() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) startFileDrag(paths []string) (FileDragStatus, error) {
	return FileDragStatusCancel, ErrPlatformUnsupported
}

func (w *platformWindow) minimize() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) setHideOnBlur(enabled bool) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) setTopmost(enabled bool) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) focusReadyForBlur() bool {
	return true
}

func (w *platformWindow) setAppearance(isDark bool) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) setFontFamily(family string) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) pickFile(options FileDialogOptions) (string, error) {
	return "", ErrPlatformUnsupported
}

func (w *platformWindow) saveFile(options SaveFileOptions) (string, error) {
	return "", ErrPlatformUnsupported
}

func (w *platformWindow) setPointerPassthrough(enabled bool) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) openExternalURL(rawURL string) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) showWebView(content WebViewContent, bounds Rect) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) forwardEmbeddedSurfacePointer(event PointerEvent) bool {
	return false
}

func (w *platformWindow) hideWebView() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) resetWebView() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) webViewGoBack() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) webViewGoForward() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) webViewReload() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) webViewOpenDevTools() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) webViewOpenInBrowser() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) webViewNavigationState() (WebViewNavigationState, error) {
	return WebViewNavigationState{}, ErrPlatformUnsupported
}

func (w *platformWindow) focusWebView() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) setWebViewActionHotkey(hotkey string) error {
	return nil
}

func (w *platformWindow) writeClipboardText(text string) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) writeClipboardImage(image *clipboard.PreparedImage) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) invalidate() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) requestAnimationFrame() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) stopAnimationFrames() error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) setTextInputState(state TextInputState) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) setPointerCursor(cursor PointerCursor) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) measureText(text string, style TextStyle, carets []float32) (TextMetrics, error) {
	return TextMetrics{}, ErrPlatformUnsupported
}

func (w *platformWindow) close() error {
	return ErrPlatformUnsupported
}

// Unsupported platforms have no native renderer to configure.
func platformConfigureSoftwareRendering(bool) {}

func (w *platformWindow) showInactive() (FocusEpoch, error) { return 0, ErrPlatformUnsupported }

func (w *platformWindow) focusWindow() error { return ErrPlatformUnsupported }

// Use the same encoder and font metrics for bitmap and window content.
func renderBitmap(width, height int, scale float32, list *DisplayList, layout bitmapLayout) ([]byte, error) {
	return nil, ErrPlatformUnsupported
}
