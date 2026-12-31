package desktopwidget

import ui "wox/ui/runtime"

// Some compositors own the desktop origin even when GTK owns the window size.
// Without a placement bridge keep the requested frame and never persist guesses.
type compositorPlacement struct {
	appID      string
	bounds     ui.Rect
	bypassSnap bool
	move       func(ui.Rect)
	beforeDrag func()
	stop       func()
}

func (w *desktopWindow) stopPlacement() {
	if p := w.placement; p != nil && p.stop != nil {
		p.stop()
		p.stop = nil
	}
}

// A move reported by the compositor has already finished. Snap and save once,
// without waiting for local motion events or starting a drag settle timer.
func (w *desktopWindow) movedByCompositor(x, y int32) {
	p := w.placement
	if p == nil || w.closed || w.controller.disposed {
		return
	}
	p.bounds.X, p.bounds.Y = float32(x), float32(y)
	w.controller.finishNativeDrag(w, p.bounds, &dragSession{
		bypassSnap: p.bypassSnap,
		others:     w.controller.otherWindowRects(w.id),
		cfg:        DefaultSnapConfig(w.controller.deps.Theme().DensityScale),
	})
	p.bypassSnap = false
}
