//go:build linux

package window

func NativeFilePreviewHandler(path string) string { return "" }

// setNativeFilePreviewOcclusion records the Wox-drawn floating overlay for the Linux WebView.
// Native file preview is unsupported here, but the same launcher geometry clips the embedded
// WebView child window on X11 so main-surface panels stay visible and receive pointer input.
func (w *platformWindow) setNativeFilePreviewOcclusion(bounds Rect) error {
	return w.setOverlayOcclusion(bounds)
}

func (w *platformWindow) showNativeFilePreview(path string, bounds Rect, cornerRadius float32, generation uint64, options NativeFilePreviewOptions) error {
	return ErrPlatformUnsupported
}

func (w *platformWindow) hideNativeFilePreview(generation uint64) error {
	return ErrPlatformUnsupported
}
