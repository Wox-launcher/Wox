package wrappedui

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sync"
	"wox/common"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
	"wox/wrapped"
)

const wrappedWindowID = woxui.WindowID("wox.wrapped")

// ControllerDeps supplies narrow host callbacks for opening and exporting the Wrapped window.
type ControllerDeps struct {
	Windows      *woxui.WindowManager
	FontFamily   func() string
	Translate    func(key string) string
	ResolveImage func(img common.WoxImage, size int) *woxui.Image
	SaveNote     func(year int, note string)
	ShowToast    func(message string)
}

// Controller owns the dedicated Wrapped window lifecycle, seamless Launcher handoff, and PNG export.
type Controller struct {
	mu      sync.Mutex
	deps    ControllerDeps
	managed *woxui.ManagedWindow
	host    *woxwidget.Host
	session EditionSession
	year    int
	width   float32
	height  float32
}

// NewController constructs a Wrapped window controller.
func NewController(deps ControllerDeps) *Controller {
	return &Controller{
		deps:   deps,
		width:  DefaultWindowWidth,
		height: DefaultWindowHeight,
	}
}

// ComputeTargetBounds centers the Wrapped window inside displayBounds while clamping to its work area.
func ComputeTargetBounds(display wrapped.Rect, requestedW, requestedH float32) woxui.Rect {
	w := requestedW
	h := requestedH
	if display.Width > 0 {
		w = min(w, max(float32(640), display.Width-48))
	}
	if display.Height > 0 {
		h = min(h, max(float32(480), display.Height-48))
	}
	if display.Width <= 0 || display.Height <= 0 {
		return woxui.Rect{X: 120, Y: 80, Width: w, Height: h}
	}
	x := display.X + (display.Width-w)/2
	y := display.Y + (display.Height-h)/2
	return woxui.Rect{X: x, Y: y, Width: w, Height: h}
}

// ComputeHandoffGeometry maps the real Launcher bounds into Wrapped window local coordinates,
// clamping off-window positions to the edge so the flight always enters smoothly.
func ComputeHandoffGeometry(origin wrapped.LaunchOrigin, windowBounds woxui.Rect) HandoffGeometry {
	targetW := min(float32(540), max(float32(360), windowBounds.Width*0.54))
	targetH := float32(60)
	target := wrapped.Rect{
		X:      (windowBounds.Width - targetW) / 2,
		Y:      (windowBounds.Height-FooterHeight-targetH)/2 - 12,
		Width:  targetW,
		Height: targetH,
	}

	if !origin.HasOrigin || origin.LauncherBounds.Width <= 0 {
		return HandoffGeometry{Active: false, Start: target, Target: target}
	}

	barH := origin.QueryBarHeight
	if barH <= 0 {
		barH = 56
	}
	relX := origin.LauncherBounds.X - windowBounds.X
	relY := origin.LauncherBounds.Y - windowBounds.Y
	startW := origin.LauncherBounds.Width
	if startW > windowBounds.Width-32 {
		startW = windowBounds.Width - 32
	}

	// Clamp off-screen/corner origins within +/- 80px of window edges so the flight enters cleanly.
	minX := float32(-80)
	maxX := windowBounds.Width - startW + 80
	minY := float32(-60)
	maxY := windowBounds.Height - barH + 60
	if relX < minX {
		relX = minX
	} else if relX > maxX {
		relX = maxX
	}
	if relY < minY {
		relY = minY
	} else if relY > maxY {
		relY = maxY
	}

	return HandoffGeometry{
		Active: true,
		Start: wrapped.Rect{
			X:      relX,
			Y:      relY,
			Width:  startW,
			Height: barH,
		},
		Target: target,
	}
}

// Open creates or focuses the Wrapped window on the UI thread and calls onVisible on the same tick.
func (c *Controller) Open(year int, report wrapped.YearReport, origin wrapped.LaunchOrigin, onVisible func()) error {
	edition, ok := GetUIEdition(year)
	if !ok {
		return fmt.Errorf("wrapped edition %d is not registered", year)
	}
	if c.deps.Windows == nil {
		return fmt.Errorf("window manager is not initialized")
	}

	var openErr error
	if err := woxui.Call(func() {
		c.closeExistingLocked()

		targetBounds := ComputeTargetBounds(origin.DisplayBounds, DefaultWindowWidth, DefaultWindowHeight)
		handoff := ComputeHandoffGeometry(origin, targetBounds)
		c.year = year
		c.width = targetBounds.Width
		c.height = targetBounds.Height

		var host *woxwidget.Host
		session := edition.NewSession(SessionDeps{
			Report:        report,
			Origin:        origin,
			Handoff:       handoff,
			ReducedMotion: woxui.PrefersReducedMotion(),
			WindowWidth:   targetBounds.Width,
			WindowHeight:  targetBounds.Height,
			Invalidate: func() {
				c.mu.Lock()
				m := c.managed
				c.mu.Unlock()
				if m != nil && m.Lifecycle() != woxui.WindowLifecycleClosed {
					_ = m.Window().Invalidate()
				}
			},
			CloseWindow:  c.Close,
			SaveNote:     c.deps.SaveNote,
			CopyImage:    c.CopyPostcardPNG,
			SaveImage:    c.SavePostcardPNG,
			Translate:    c.translate,
			ResolveImage: c.deps.ResolveImage,
			Window: func() *woxui.Window {
				win, _, _, _ := c.activeWindowSnapshot()
				return win
			},
		})

		host = woxwidget.NewHost(func(info woxui.FrameInfo) woxwidget.Widget {
			w := info.Size.Width
			h := info.Size.Height
			if w <= 0 {
				w = targetBounds.Width
			}
			if h <= 0 {
				h = targetBounds.Height
			}
			c.mu.Lock()
			c.width = w
			c.height = h
			c.mu.Unlock()
			return session.Build(w, h)
		})

		managed, _, err := c.deps.Windows.Open(wrappedWindowID, woxui.WindowOptions{
			Title:     fmt.Sprintf("Wox %d", year),
			Size:      woxui.Size{Width: targetBounds.Width, Height: targetBounds.Height},
			Role:      woxui.WindowRoleApplication,
			OnFrame:   host.Frame,
			OnPointer: host.Pointer,
			OnFocus: func(event woxui.FocusEvent) {
				host.SetWindowFocused(event.Active)
			},
			OnKey: func(event woxui.KeyEvent) bool {
				if event.Key == woxui.KeyEscape {
					// If a text field is focused, let host clear/consume Escape first.
					if host.Key(event) {
						return true
					}
					c.Close()
					return true
				}
				if host.Key(event) {
					return true
				}
				return session.HandleKey(event)
			},
			OnTextInput: func(event woxui.TextInputEvent) {
				host.TextInput(event)
				session.OnTextInput(event)
			},
			OnCloseRequested: func() {
				c.Close()
			},
			OnClosed: func() {
				host.Dispose()
				session.Dispose()
				c.mu.Lock()
				c.managed = nil
				c.host = nil
				c.session = nil
				c.mu.Unlock()
			},
		})
		if err != nil {
			session.Dispose()
			openErr = err
			return
		}

		host.Attach(managed.Window())
		_ = managed.Window().SetAppearance(true)
		_ = managed.Window().SetWindowChrome(false, nil)
		_ = managed.Window().SetTitleBarControls(woxui.TitleBarControls{Close: true, Minimize: true})
		if c.deps.FontFamily != nil {
			if ff := c.deps.FontFamily(); ff != "" {
				_ = managed.Window().SetFontFamily(ff)
			}
		}
		_ = managed.Window().SetBounds(targetBounds)

		c.mu.Lock()
		c.managed = managed
		c.host = host
		c.session = session
		c.mu.Unlock()

		_, openErr = managed.Show()
		if openErr == nil {
			host.SetWindowFocused(true)
			if onVisible != nil {
				onVisible()
			}
		}
	}); err != nil {
		return err
	}
	return openErr
}

// Close closes the active Wrapped window if open.
func (c *Controller) Close() {
	_ = woxui.Call(func() {
		c.closeExistingLocked()
	})
}

func (c *Controller) closeExistingLocked() {
	c.mu.Lock()
	managed := c.managed
	c.mu.Unlock()
	if managed != nil && managed.Lifecycle() != woxui.WindowLifecycleClosed {
		_ = managed.Close()
	}
}

// CopyPostcardPNG captures the current Wrapped export region, writes it to clipboard, and returns whether it succeeded.
func (c *Controller) CopyPostcardPNG() bool {
	win, year, logicalW, logicalH := c.activeWindowSnapshot()
	if win == nil {
		return false
	}
	crop := c.exportCropRect(logicalW, logicalH)
	exportPath := filepath.Join(os.TempDir(), fmt.Sprintf("wox-wrapped-%d.png", year))
	if err := captureCroppedWrappedPNG(win, exportPath, logicalW, logicalH, crop); err != nil {
		util.GetLogger().Warn(util.NewTraceContext(), "capture wrapped image failed: "+diagnostic.ErrorKind(err))
		c.toast(c.translate("i18n:ui_wrapped_export_failed"))
		return false
	}
	if err := win.WriteClipboardImageFile(exportPath); err != nil {
		util.GetLogger().Warn(util.NewTraceContext(), "copy wrapped image failed: "+diagnostic.ErrorKind(err))
		c.toast(c.translate("i18n:ui_wrapped_export_failed"))
		return false
	}
	c.toast(c.translate("i18n:ui_wrapped_copied"))
	return true
}

// SavePostcardPNG captures the current Wrapped export region and opens the native save dialog.
// It runs directly on the caller's UI thread so calling from woxui.Post cannot deadlock.
func (c *Controller) SavePostcardPNG() {
	win, year, logicalW, logicalH := c.activeWindowSnapshot()
	if win == nil {
		return
	}
	crop := c.exportCropRect(logicalW, logicalH)
	tempPath := filepath.Join(os.TempDir(), fmt.Sprintf("wox-wrapped-%d-save.png", year))
	if err := captureCroppedWrappedPNG(win, tempPath, logicalW, logicalH, crop); err != nil {
		util.GetLogger().Warn(util.NewTraceContext(), "capture wrapped image failed: "+diagnostic.ErrorKind(err))
		c.toast(c.translate("i18n:ui_wrapped_export_failed"))
		return
	}
	destPath, err := win.SaveFile(woxui.SaveFileOptions{
		Title:           c.translate("i18n:ui_wrapped_save_dialog_title"),
		DefaultFileName: fmt.Sprintf("Wox-%d.png", year),
		Extension:       "png",
	})
	if err != nil || destPath == "" {
		return
	}
	if copyErr := copyFile(tempPath, destPath); copyErr != nil {
		c.toast(c.translate("i18n:ui_wrapped_export_failed"))
		return
	}
	c.toast(c.translate("i18n:ui_wrapped_saved"))
}

func (c *Controller) exportCropRect(logicalW, logicalH float32) woxui.Rect {
	c.mu.Lock()
	sess := c.session
	c.mu.Unlock()
	if provider, ok := sess.(ExportCropProvider); ok {
		return provider.ExportCropRect(logicalW, logicalH)
	}
	return woxui.Rect{}
}

func (c *Controller) activeWindowSnapshot() (*woxui.Window, int, float32, float32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.managed == nil || c.managed.Lifecycle() == woxui.WindowLifecycleClosed {
		return nil, c.year, c.width, c.height
	}
	return c.managed.Window(), c.year, c.width, c.height
}

func (c *Controller) translate(key string) string {
	if c.deps.Translate != nil {
		return c.deps.Translate(key)
	}
	return key
}

func (c *Controller) toast(msg string) {
	if c.deps.ShowToast != nil {
		c.deps.ShowToast(msg)
	}
}

func computePixelCropRect(pixelBounds image.Rectangle, logicalW, logicalH float32, logicalCrop woxui.Rect) image.Rectangle {
	if logicalW <= 0 || logicalH <= FooterHeight {
		return pixelBounds
	}
	crop := logicalCrop
	if crop.Width <= 0 || crop.Height <= 0 {
		crop = woxui.Rect{X: 0, Y: 0, Width: logicalW, Height: logicalH - FooterHeight}
	}
	scaleX := float32(pixelBounds.Dx()) / logicalW
	scaleY := float32(pixelBounds.Dy()) / logicalH
	x0 := pixelBounds.Min.X + int(crop.X*scaleX+0.5)
	y0 := pixelBounds.Min.Y + int(crop.Y*scaleY+0.5)
	x1 := pixelBounds.Min.X + int((crop.X+crop.Width)*scaleX+0.5)
	y1 := pixelBounds.Min.Y + int((crop.Y+crop.Height)*scaleY+0.5)
	rect := image.Rect(x0, y0, x1, y1).Intersect(pixelBounds)
	if rect.Empty() {
		return pixelBounds
	}
	return rect
}

func captureCroppedWrappedPNG(win *woxui.Window, targetPath string, logicalW, logicalH float32, logicalCrop woxui.Rect) error {
	rawPath := filepath.Join(os.TempDir(), "wox-wrapped-raw.png")
	if err := win.CapturePNG(rawPath); err != nil {
		return err
	}
	bounds, err := win.Bounds()
	if err == nil && bounds.Width > 0 && bounds.Height > 0 {
		logicalW = bounds.Width
		logicalH = bounds.Height
	}
	if logicalW <= 0 || logicalH <= FooterHeight {
		return fmt.Errorf("invalid wrapped window bounds")
	}

	f, err := os.Open(rawPath)
	if err != nil {
		return err
	}
	src, _, decErr := image.Decode(f)
	_ = f.Close()
	if decErr != nil {
		return decErr
	}

	px := src.Bounds()
	cropRect := computePixelCropRect(px, logicalW, logicalH, logicalCrop)
	dst := image.NewNRGBA(image.Rect(0, 0, cropRect.Dx(), cropRect.Dy()))
	draw.Draw(dst, dst.Bounds(), src, cropRect.Min, draw.Src)

	out, err := os.Create(targetPath)
	if err != nil {
		return err
	}
	encErr := png.Encode(out, dst)
	closeErr := out.Close()
	if encErr != nil {
		return encErr
	}
	return closeErr
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// Invalidate schedules a repaint of the Wrapped window if it is currently open.
func (c *Controller) Invalidate() {
	if c == nil {
		return
	}
	c.mu.Lock()
	managed := c.managed
	c.mu.Unlock()
	if managed != nil && managed.Window() != nil {
		_ = managed.Window().Invalidate()
	}
}
