package launcher

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"wox/internal/rpc"
	"wox/internal/rpcprocess"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util"
)

// Each preview gets a fresh helper. Reusing it would accumulate native objects
// that survive closing the view. Process exit reclaims the helper's allocations,
// while the OS controls the lifetime of any external provider processes.
type filePreviewHelper struct {
	request                              filePreviewRequest
	peer                                 *rpc.Peer
	window                               *woxui.Window
	host                                 *widget.Host
	icon                                 *woxui.Image
	started                              time.Time
	closing, releasing, blurred, focused bool
	reduced, failed                      bool
	progress, closeFrom                  float32
	surface                              woxui.Rect
}

// RunFilePreviewHelper enters before database, plugin and launcher startup.
func RunFilePreviewHelper() int {
	h := &filePreviewHelper{}
	peer, err := rpcprocess.Connect(&h.request)
	if err != nil {
		return 1
	}
	defer peer.Close()
	h.peer = peer
	if !filepath.IsAbs(h.request.Path) {
		util.GetLogger().Warn(context.Background(), "file preview helper requires an absolute path")
		return 1
	}
	info, err := os.Stat(h.request.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > tooLargePreviewBytes {
		util.GetLogger().Warn(context.Background(), "file preview helper rejected a missing, non-regular or oversized file")
		return 1
	}
	rpc.Bind(peer, "ping", func(context.Context, bool) (any, error) {
		return nil, woxui.Call(func() {})
	})
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		serveErr := peer.Serve()
		select {
		case <-finished:
		default:
			// Even a blocked COM call must not orphan a child after the parent exits.
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("file preview parent disconnected: %v", serveErr))
			os.Exit(1)
		}
	}()
	woxui.ConfigureSoftwareRendering(util.IsWindows())
	err = woxui.Run(h.open)
	if h.blurred {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = peer.Call(ctx, "blurred", true, nil)
	}
	if err != nil {
		util.GetLogger().Warn(context.Background(), "file preview window: "+err.Error())
	}
	if err != nil || h.failed {
		return 1
	}
	return 0
}

// Use one transparent window throughout. Moving its painted card avoids repeated
// reallocations of native surfaces and window-sized swap chains during the zoom.
func (h *filePreviewHelper) open() error {
	r := h.request
	h.reduced = woxui.PrefersReducedMotion()
	if r.Icon != nil {
		h.icon, _ = woxui.NewImageFromPackedRGBA(r.Icon)
	}
	h.host = widget.NewHost(func(frame woxui.FrameInfo) widget.Widget {
		return previewview.FileWindowHeader(filepath.Base(r.Path), r.CloseLabel, r.Theme, h.dismiss)
	})
	w, err := woxui.Open(woxui.WindowOptions{
		Title: filepath.Base(r.Path), Size: woxui.Size{Width: r.Bounds.Width, Height: r.Bounds.Height},
		Transparent: true, Topmost: true, OnFrame: h.frame, OnPointer: h.host.Pointer, OnCloseRequested: h.dismiss,
		OnClosed: h.host.Dispose,
		OnFocus: func(event woxui.FocusEvent) {
			h.host.SetWindowFocused(event.Active)
			if event.Active {
				h.focused = true
				return
			}
			if h.focused && !h.releasing {
				h.blurred = true
				h.dismiss()
			}
		},
		OnKey: func(event woxui.KeyEvent) bool {
			if event.Down && (event.Key == woxui.KeyEscape || hotkeyMatches(filePreviewWindowHotkey(), event) || hotkeyMatches(primaryHotkey("w"), event)) {
				if !event.Repeat {
					h.dismiss()
				}
				return true
			}
			return h.host.Key(event)
		},
	})
	if err != nil {
		return fmt.Errorf("create: %w", err)
	}
	h.window = w
	h.host.Attach(w)
	if err = w.SetBoundsOnDisplay(r.Bounds, r.Display); err != nil {
		return fmt.Errorf("position: %w", err)
	}
	_ = w.SetAppearance(r.Theme.Dark)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var allowed bool
	if err = h.peer.Call(ctx, "ready", true, &allowed); err != nil || !allowed {
		_ = w.Close()
		if err != nil {
			return fmt.Errorf("focus handoff: %w", err)
		}
		return nil
	}
	h.started = time.Now()
	_, err = w.Show()
	return err
}

// Reverse the current progress if Escape arrives before the opening animation completes.
func (h *filePreviewHelper) dismiss() {
	if h.closing {
		return
	}
	h.closing = true
	h.started = time.Now()
	h.closeFrom = h.progress
	_ = woxui.Post(func() {
		if h.surface.Width > 0 {
			_ = h.window.HideNativeFilePreview(2)
		}
		_ = h.window.Invalidate()
	})
	// Occluded windows can stop receiving vsync callbacks entirely.
	time.AfterFunc(240*time.Millisecond, func() { _ = woxui.Post(h.closeWindow) })
	// Unload may itself block the UI thread. No other session lives here.
	time.AfterFunc(time.Second, func() { os.Exit(0) })
}

// Native close itself emits a final blur. A blur before this point, even
// during the reverse animation, means the user switched to another window.
func (h *filePreviewHelper) closeWindow() {
	if h.releasing {
		return
	}
	h.releasing = true
	_ = h.window.Close()
}

// Animate logical coordinates; the renderer maps them to the current backing scale.
func (h *filePreviewHelper) frame(list *woxui.DisplayList, frame woxui.FrameInfo) {
	if h.window == nil || h.started.IsZero() {
		return
	}
	elapsed := time.Since(h.started)
	if h.closing {
		t := min(1, float32(elapsed)/float32(160*time.Millisecond))
		h.progress = h.closeFrom * (1 - t*t)
		if h.reduced || h.blurred || h.progress <= 0 {
			_ = woxui.Post(h.closeWindow)
			return
		}
	} else {
		t := min(1, float32(elapsed)/float32(200*time.Millisecond))
		h.progress = 1 - (1-t)*(1-t)*(1-t)
		if h.reduced {
			h.progress = 1
		}
	}
	p := h.progress
	src := h.request.Source
	bounds := woxui.Rect{X: src.X * (1 - p), Y: src.Y * (1 - p), Width: src.Width + (frame.Size.Width-src.Width)*p, Height: src.Height + (frame.Size.Height-src.Height)*p}
	theme := h.request.Theme
	bg := theme.Background
	bg.A = uint8(255 * p)
	list.FillRoundedRect(bounds, 14, bg)
	edge := theme.Border
	edge.A = uint8(float32(edge.A) * p)
	list.StrokeRoundedRect(bounds, 14, 1, edge)
	// Fade in the real header as the card reaches its final width. The
	// native surface attaches only after the geometry has settled.
	if p > 0.94 && p < 1 {
		opacity := (p - 0.94) / 0.06
		list.PushClipRoundedRect(bounds, 14)
		header := woxui.Rect{Width: frame.Size.Width, Height: theme.Scaled(48)}
		list.BeginOpacity(header, opacity)
		h.host.Frame(list, frame)
		list.EndOpacity(header, opacity)
		list.PopClipRect()
	}
	if p < 1 || h.closing {
		if h.icon != nil {
			size := min(src.Width, src.Height)
			rect := woxui.Rect{X: bounds.X + (bounds.Width-size)/2, Y: bounds.Y + (bounds.Height-size)/2, Width: size, Height: size}
			opacity := min(1, (1-p)*10)
			list.BeginOpacity(rect, opacity)
			list.DrawImage(h.icon, rect)
			list.EndOpacity(rect, opacity)
		}
		_ = h.window.RequestAnimationFrame()
		return
	}
	h.host.Frame(list, frame)
	inset, top := theme.Scaled(8), theme.Scaled(48)
	surface := woxui.Rect{X: inset, Y: top, Width: frame.Size.Width - 2*inset, Height: frame.Size.Height - top - inset}
	if h.surface == surface {
		return
	}
	h.surface = surface
	// Creating the child view can pump native events. Leave the paint callback first.
	_ = woxui.Post(func() {
		if h.closing || h.surface != surface {
			return
		}
		if err := h.window.ShowNativeFilePreview(h.request.Path, surface, previewview.NativeSurfaceRadius, 1, woxui.NativeFilePreviewOptions{Handler: h.request.Handler, Interactive: true}); err != nil {
			util.GetLogger().Warn(context.Background(), "attach native file preview: "+err.Error())
			h.failed = true
			h.dismiss()
		}
	})
}
