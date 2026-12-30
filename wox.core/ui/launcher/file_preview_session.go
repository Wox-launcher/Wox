package launcher

import (
	"context"
	"image"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"wox/common"
	"wox/internal/rpc"
	"wox/internal/rpcprocess"
	"wox/internal/selfexec"
	"wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/screen"
)

const FilePreviewHelperTask selfexec.Task = "preview"

// Each manually requested preview owns one process and one focus handoff.
type filePreviewSession struct {
	cancel    context.CancelFunc
	blurred   atomic.Bool
	allowShow func() bool
	handoff   bool // UI thread only
}

type filePreviewRequest struct {
	Path, CloseLabel, Handler string
	Display                   screen.Display
	Bounds, Source            woxui.Rect
	Theme                     component.ControlTheme
	Icon                      *image.RGBA
}

// BoundsDisplay can succeed with an empty hint on macOS. Using it directly
// gives the helper a zero-sized window before Quick Look sees the file.
// Prefer a native hint on Windows because mixed-DPI logical bounds can overlap.
func filePreviewDisplay(owner woxui.Rect, native screen.Display, displays []screen.Display) (screen.Display, bool) {
	if !native.WorkArea.IsEmpty() || !native.Bounds.IsEmpty() {
		return native, true
	}
	return launcherDisplayAt(owner.X+owner.Width/2, owner.Y+owner.Height/2, displays)
}

// The icon and work area are logical coordinates on the same display. Preserve
// the display ID separately because Windows logical desktops can overlap.
func filePreviewBounds(owner, icon woxui.Rect, display screen.Display) (woxui.Rect, woxui.Rect) {
	area := display.WorkArea
	if area.IsEmpty() {
		area = display.Bounds
	}
	if icon.Width <= 0 || icon.Height <= 0 {
		icon = woxui.Rect{X: owner.Width/2 - 24, Y: owner.Height/2 - 24, Width: 48, Height: 48}
	}
	icon.X += owner.X
	icon.Y += owner.Y
	width, height := min(float32(960), float32(area.Width)*0.84), min(float32(720), float32(area.Height)*0.84)
	// Keep the transition inside one transparent window even near a screen edge.
	origin := func(start, extent, source, size, length float32) float32 {
		center := start + (extent-length)/2
		return max(start, min(start+extent-length, max(source+size-length, min(center, source))))
	}
	target := woxui.Rect{X: origin(float32(area.X), float32(area.Width), icon.X, icon.Width, width), Y: origin(float32(area.Y), float32(area.Height), icon.Y, icon.Height, height), Width: width, Height: height}
	icon.X = max(0, min(icon.X-target.X, width-icon.Width))
	icon.Y = max(0, min(icon.Y-target.Y, height-icon.Height))
	return target, icon
}

// Unsupported platforms must not advertise or reserve an editor shortcut.
func filePreviewWindowHotkey() string {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return primaryHotkey("y")
	}
	return ""
}

// supportsNativePreviewWindow reports whether the selected preview can open the isolated
// native helper window on demand (either as a details-only file or as a high-fidelity
// option alongside a built-in OOXML preview).
func (f filePreviewContent) supportsNativePreviewWindow() bool {
	return f.Kind == filePreviewSeparate || (f.Kind == filePreviewMarkdown && f.NativeHandler != "" && f.Size <= tooLargePreviewBytes)
}

// Only override redo when the separate preview action is actually available.
func (a *App) onFileWindowKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing {
		return false
	}
	if a.fileWindow != nil && event.Key == woxui.KeyEscape {
		a.fileWindow.cancel()
		return true
	}
	if !hotkeyMatches(filePreviewWindowHotkey(), event) || a.actions.actionPanel || a.forms.form != nil || a.resultList.refinementPicker.id != "" || a.host != nil && a.host.HasInteractiveOverlay() {
		return false
	}
	_, preview, visible := a.previews.selectedPreviewForLifecycle()
	if !visible {
		return false
	}
	preview = a.remotePreview.resolvePreview(preview)
	if preview.PreviewType != "file" {
		return false
	}
	file := a.filePreview.filePreviewFor(preview.PreviewData)
	if !file.supportsNativePreviewWindow() {
		return false
	}
	if !event.Repeat {
		a.filePreview.openWindow(file.Path)
	}
	return true
}

// Keep the query mounted while the preview temporarily takes native focus.
func (a *App) openFilePreviewWindow(path string) {
	if a.fileWindow != nil || a.window == nil || a.host == nil || !filepath.IsAbs(path) || !a.filePreview.isSelected(path) || !a.filePreview.filePreviewFor(path).supportsNativePreviewWindow() {
		return
	}
	owner, err := a.window.Bounds()
	if err != nil {
		return
	}
	displays, err := screen.ListDisplays()
	if err != nil {
		return
	}
	native, err := a.window.BoundsDisplay(owner, true, displays)
	if err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "locate file preview display: "+err.Error())
		return
	}
	display, ok := filePreviewDisplay(owner, native, displays)
	if !ok {
		util.GetLogger().Warn(a.lifecycleCtx, "no usable display for file preview")
		return
	}
	icon, _ := a.host.BoundsForKey("file-preview-icon")
	bounds, source := filePreviewBounds(owner, icon, display)
	req := filePreviewRequest{
		Path: path, Display: display, Bounds: bounds, Source: source, Theme: a.appearance.palette.componentTheme().Controls,
		CloseLabel: a.language.translate("i18n:ui_close"), Handler: a.filePreview.filePreviewFor(path).NativeHandler,
	}
	req.Theme.DensityScale = a.appearance.densityMetrics.normalized().scale
	size := physicalImageSize(int(req.Theme.Scaled(previewview.LargeFileIconSize)), float32(display.Scale))
	artwork := a.imageForSize(fromCoreImage(common.NewWoxImageFileIcon(path)), size)
	ctx, cancel := context.WithCancel(a.lifecycleCtx)
	session := &filePreviewSession{cancel: cancel}
	// A slow spawn must not steal focus after a selection change or app switch.
	session.allowShow = func() bool {
		allowed := false
		err := a.runOnUI("hand off file preview focus", func() {
			if a.fileWindow == session && !a.isDestroyed() && a.visible && a.host.WindowFocused() && a.filePreview.isSelected(path) && a.window.SetHideOnBlur(false) == nil {
				session.handoff = true
				allowed = true
			}
		})
		return err == nil && allowed
	}
	a.fileWindow = session
	util.Go(ctx, "file preview window", func() {
		defer cancel()
		// Copy the icon at its actual pixel dimensions, outside the input callback.
		if img := artwork.RasterAt(size, size); img != nil && img.Width > 0 && img.Height > 0 && img.Width <= 512 && img.Height <= 512 && len(img.NativePixels()) >= img.Width*img.Height*4 {
			req.Icon = image.NewRGBA(image.Rect(0, 0, img.Width, img.Height))
			for y := 0; y < img.Height; y++ {
				for x := 0; x < img.Width; x++ {
					req.Icon.SetRGBA(x, y, img.RGBAAt(x, y))
				}
			}
		}
		err := session.run(ctx, req)
		if err != nil && ctx.Err() == nil {
			util.GetLogger().Warn(ctx, "file preview helper: "+err.Error())
		}
		_ = a.runOnUI("restore file preview focus", func() { a.finishFilePreviewWindow(session, err != nil && ctx.Err() == nil, path) })
	})
}

// Never wait for a handler from the launcher UI thread. A hung preview can
// keep its RPC connection open, so the health check must visit its UI thread.
func (s *filePreviewSession) run(ctx context.Context, req filePreviewRequest) error {
	child, err := rpcprocess.Start(ctx, rpcprocess.Spec{Task: FilePreviewHelperTask, Init: req, Bind: func(p *rpc.Peer) {
		rpc.Bind(p, "ready", func(context.Context, bool) (any, error) { return s.allowShow(), nil })
		rpc.Bind(p, "blurred", func(context.Context, bool) (any, error) { s.blurred.Store(true); return nil, nil })
	}})
	if err != nil {
		return err
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-child.Peer.Done():
			return child.Wait()
		case <-ctx.Done():
			return child.Wait()
		case <-ticker.C:
			deadline, cancel := context.WithTimeout(ctx, 8*time.Second)
			err := child.Peer.Call(deadline, "ping", true, nil)
			cancel()
			if err != nil {
				// The UI can stop responding while the RPC stream is still live.
				// During a normal exit the stream may close just before a ping.
				if deadline.Err() == context.DeadlineExceeded {
					_ = child.Close()
					return err
				}
				return child.Close()
			}
		}
	}
}

// Ignore late exits after a hide or a new session. A user switching to another
// application must not be pulled back into Wox when the preview finishes closing.
func (a *App) finishFilePreviewWindow(s *filePreviewSession, failed bool, path string) {
	if a.fileWindow != s || a.isDestroyed() {
		return
	}
	a.fileWindow = nil
	if a.window == nil || !a.visible {
		return
	}
	if s.handoff {
		_ = a.window.SetHideOnBlur(a.show.HideOnBlur)
	}
	if s.blurred.Load() && !a.host.WindowFocused() {
		a.onFocus(woxui.FocusEvent{})
		return
	}
	// A helper failure says nothing about the file association. Keep the
	// shortcut available and clear the message after a successful retry.
	if file := a.filePreview.filePreviews[path]; file.Kind == filePreviewSeparate && a.filePreview.isSelected(path) && (failed || s.handoff && file.Text != "") {
		a.filePreview.contentRevision++
		file.revision = a.filePreview.contentRevision
		file.Text = ""
		if failed {
			file.Text = a.language.translate("i18n:ui_file_preview_unavailable")
		}
		a.filePreview.filePreviews[path] = file
		a.filePreview.invalidate()
	}
	if !s.handoff {
		return
	}
	_ = a.window.Focus()
	a.restoreQueryFocusAfterShow()
}

func (a *App) cancelFilePreviewWindow() {
	if a.fileWindow != nil {
		a.fileWindow.cancel()
		a.fileWindow = nil
	}
}
