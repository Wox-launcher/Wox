package desktopwidget

import (
	"context"
	"errors"
	"math"
	"runtime"
	"slices"
	"time"

	"github.com/google/uuid"
	widgetmodel "wox/common/widget"
	"wox/plugin"
	ui "wox/ui/runtime"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/screen"
)

const (
	linuxDragSettleDelay = 220 * time.Millisecond
	displaySyncDelay     = 50 * time.Millisecond
)

var errNoWindow = errors.New("desktop widget window not open")

type dragSession struct {
	windowID      string
	pointerDriven bool
	grabOffset    ui.Point
	cardSize      ui.Size
	bypassSnap    bool
	displays      []screen.Display
	others        []ui.Rect
	cfg           SnapConfig
	lastBounds    ui.Rect
	hasBounds     bool
	lastResult    SnapResult
	overlay       *guideOverlay
	settleTimer   *time.Timer
}

// Controller manages all pinned desktop widget windows, shared auto-page timing,
// theme/language synchronization, and the transient context menu on the UI thread.
type Controller struct {
	deps     Deps
	windows  map[string]*desktopWindow
	menu     *menuWindow
	drag     *dragSession
	started  bool
	disposed bool

	themeGen uint64
	langGen  uint64

	autoPageNext     map[string]time.Time
	autoPageModes    map[string]widgetmodel.AutoPage
	autoPageTimer    *time.Timer
	autoPageGen      uint64
	displaySyncTimer *time.Timer

	openWindowFn   func(w *desktopWindow, rect ui.Rect, display screen.Display, snap ThemeSnapshot) error
	listDisplaysFn func() ([]screen.Display, error)
}

func NewController(deps Deps) *Controller {
	c := &Controller{
		deps:          deps,
		windows:       make(map[string]*desktopWindow),
		autoPageNext:  make(map[string]time.Time),
		autoPageModes: make(map[string]widgetmodel.AutoPage),
	}
	c.menu = &menuWindow{controller: c}
	return c
}

// Start attaches to the desktop widget observer and opens all enabled desktop instances immediately,
// including when the main launcher starts hidden.
func (c *Controller) Start() {
	if c.started || c.disposed || c.deps.Widgets == nil {
		return
	}
	c.started = true
	c.deps.Widgets.ObserveDesktop(func() {
		_ = c.deps.RunOnUI("reconcile desktop widgets", func() {
			if !c.disposed {
				c.Reconcile()
			}
		})
	})
	c.Reconcile()
}

// Dispose flushes pending position saves, cancels timers, detaches observers, and closes all windows.
func (c *Controller) Dispose() {
	if c.disposed {
		return
	}
	c.disposed = true
	c.cancelDrag(nil)
	c.stopAutoPageTimer()
	if c.displaySyncTimer != nil {
		c.displaySyncTimer.Stop()
		c.displaySyncTimer = nil
	}
	if c.menu != nil {
		c.menu.close()
	}
	for id, w := range c.windows {
		w.close()
		delete(c.windows, id)
	}
	if c.started && c.deps.Widgets != nil {
		c.deps.Widgets.ObserveDesktop(nil)
	}
}

// WindowCount returns the number of currently open desktop widget windows.
func (c *Controller) WindowCount() int {
	return len(c.windows)
}

// SyncAppearance applies updated theme colors, light/dark appearance, font family, and density scale.
func (c *Controller) SyncAppearance() {
	if c.disposed || !c.started {
		return
	}
	c.themeGen++
	c.Reconcile()
}

// SyncLanguage refreshes localized labels on all open desktop widget windows.
func (c *Controller) SyncLanguage() {
	if c.disposed || !c.started {
		return
	}
	c.langGen++
	c.Reconcile()
}

// InvalidatePendingImages repaints only desktop windows that had unresolved images in their last frame.
func (c *Controller) InvalidatePendingImages() {
	if c.disposed || !c.started {
		return
	}
	for _, w := range c.windows {
		if w.pendingImages && !w.closed {
			w.invalidate()
		}
	}
}

// Reconcile synchronizes open native desktop windows with DesktopWidgetLayout.
// Updating one card only invalidates that card's window.
func (c *Controller) Reconcile() {
	if c.disposed || c.deps.Widgets == nil || c.deps.Windows == nil {
		return
	}
	layout := c.deps.Widgets.DesktopLayout()
	if !layout.Enabled || len(layout.Instances) == 0 {
		c.stopAutoPageTimer()
		if c.menu != nil {
			c.menu.hide()
		}
		for id, w := range c.windows {
			w.close()
			delete(c.windows, id)
		}
		return
	}

	catalog := c.deps.Widgets.Catalog(context.Background())
	snap := c.deps.Theme()
	var displays []screen.Display
	var existingRects []ui.Rect
	geometryLoaded := false
	ensureGeometry := func() {
		if geometryLoaded {
			return
		}
		geometryLoaded = true
		displays, _ = screen.ListDisplays()
		for _, w := range c.windows {
			if w.window != nil && !w.closed {
				if b, err := w.currentBounds(); err == nil {
					existingRects = append(existingRects, b)
				}
			}
		}
	}

	keep := make(map[string]bool, len(layout.Instances))
	for _, inst := range layout.Instances {
		catIdx := slices.IndexFunc(catalog, func(d plugin.WidgetCandidate) bool {
			return d.PluginId == inst.PluginId && d.Id == inst.WidgetId
		})
		if catIdx < 0 {
			continue
		}
		cand := catalog[catIdx]
		keep[inst.Id] = true
		failed := c.deps.Widgets.Failed(inst.Id)

		if existing, ok := c.windows[inst.Id]; ok {
			existing.update(inst, cand.Declaration, cand.PluginSettingsAction, failed, c.themeGen, c.langGen, snap)
			continue
		}

		ensureGeometry()
		rect, display := ResolveFrame(inst.Position, inst.SizePreset, snap.DensityScale, existingRects, displays)
		w := &desktopWindow{
			controller: c,
			id:         inst.Id,
			instance:   inst,
			decl:       cand.Declaration,
			pluginSet:  cand.PluginSettingsAction,
			failed:     failed,
		}
		openFn := c.openWindowFn
		if openFn == nil {
			openFn = (*desktopWindow).open
		}
		if err := openFn(w, rect, display, snap); err != nil {
			util.GetLogger().Warn(util.NewTraceContext(), "failed to open desktop widget window: "+diagnostic.ErrorKind(err))
			continue
		}
		c.windows[inst.Id] = w
		existingRects = append(existingRects, rect)
	}

	for id, w := range c.windows {
		if !keep[id] {
			if c.menu != nil && c.menu.ownerID == id {
				c.menu.hide()
			}
			w.close()
			delete(c.windows, id)
		}
	}
	c.reconcileAutoPageSchedule()
}

// PinFromHomepage clones a homepage widget instance onto the desktop with a fresh ID and settings copy.
func (c *Controller) PinFromHomepage(src widgetmodel.Instance, autoRefresh bool) error {
	clone := widgetmodel.CloneForDesktop(src, uuid.NewString(), autoRefresh)
	return c.deps.Widgets.EditDesktop(func(l *widgetmodel.DesktopLayout) error {
		l.Enabled = true
		l.Instances = append(l.Instances, clone)
		return nil
	})
}

// Duplicate creates an independent copy of an existing desktop widget instance.
func (c *Controller) Duplicate(instanceID string) error {
	return c.deps.Widgets.EditDesktop(func(l *widgetmodel.DesktopLayout) error {
		idx := l.Index(instanceID)
		if idx < 0 {
			return nil
		}
		src := l.Instances[idx]
		clone := widgetmodel.CloneForDesktop(src.Instance, uuid.NewString(), src.AutoRefresh)
		clone.SizePreset = src.SizePreset.Normalized()
		clone.Layer = src.Layer.Normalized()
		w, _ := clone.SizePreset.Dimensions()
		clone.Width = widgetmodel.DesktopVirtualWidth(w)
		if src.Position != nil {
			clone.Position = &widgetmodel.DesktopPosition{
				X:         src.Position.X + 24,
				Y:         src.Position.Y + 24,
				DisplayID: src.Position.DisplayID,
			}
		}
		l.Instances = append(l.Instances, clone)
		return nil
	})
}

func (c *Controller) SetPreset(instanceID string, preset widgetmodel.DesktopSizePreset) error {
	return c.deps.Widgets.EditDesktop(func(l *widgetmodel.DesktopLayout) error {
		if idx := l.Index(instanceID); idx >= 0 {
			l.Instances[idx].SizePreset = preset.Normalized()
		}
		return nil
	})
}

func (c *Controller) SetLayer(instanceID string, layer widgetmodel.DesktopLayer) error {
	return c.deps.Widgets.EditDesktop(func(l *widgetmodel.DesktopLayout) error {
		if idx := l.Index(instanceID); idx >= 0 {
			l.Instances[idx].Layer = layer.Normalized()
		}
		return nil
	})
}

func (c *Controller) SetLocked(instanceID string, locked bool) error {
	return c.deps.Widgets.EditDesktop(func(l *widgetmodel.DesktopLayout) error {
		if idx := l.Index(instanceID); idx >= 0 {
			l.Instances[idx].Locked = locked
		}
		return nil
	})
}

func (c *Controller) Remove(instanceID string) error {
	return c.deps.Widgets.EditDesktop(func(l *widgetmodel.DesktopLayout) error {
		if idx := l.Index(instanceID); idx >= 0 {
			l.Remove(idx)
		}
		return nil
	})
}

func (c *Controller) listDisplays() ([]screen.Display, error) {
	if c.listDisplaysFn != nil {
		return c.listDisplaysFn()
	}
	return screen.ListDisplays()
}

// scheduleDisplaySync cancels any pending OS-move coordinate saves and coalesces rapid
// display/DPI notifications before reconciling all open desktop widget frames.
func (c *Controller) scheduleDisplaySync() {
	if c.disposed || !c.started {
		return
	}
	for _, w := range c.windows {
		w.cancelPendingPosition()
	}
	if c.displaySyncTimer != nil {
		c.displaySyncTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(displaySyncDelay, func() {
		_ = c.deps.RunOnUI("sync desktop widget displays", func() {
			if c.displaySyncTimer == timer {
				c.displaySyncTimer = nil
				c.SyncDisplays()
			}
		})
	})
	c.displaySyncTimer = timer
}

// SyncDisplays reconciles open desktop widget window sizes, backing scales, and clamped
// work-area positions against the current display snapshot without overwriting saved positions.
func (c *Controller) SyncDisplays() {
	if c.disposed || len(c.windows) == 0 {
		return
	}
	if c.menu != nil && c.menu.open {
		c.menu.hide()
	}
	displays, err := c.listDisplays()
	if err != nil || len(displays) == 0 {
		return
	}
	snap := c.deps.Theme()

	ordered := make([]*desktopWindow, 0, len(c.windows))
	seen := make(map[string]bool, len(c.windows))
	if c.deps.Widgets != nil {
		for _, inst := range c.deps.Widgets.DesktopLayout().Instances {
			if w, ok := c.windows[inst.Id]; ok && !w.closed {
				ordered = append(ordered, w)
				seen[inst.Id] = true
			}
		}
	}
	var remaining []string
	for id, w := range c.windows {
		if !seen[id] && !w.closed {
			remaining = append(remaining, id)
		}
	}
	slices.Sort(remaining)
	for _, id := range remaining {
		ordered = append(ordered, c.windows[id])
	}

	var placed []ui.Rect
	var unpositioned []*desktopWindow
	for _, w := range ordered {
		if w.dragging {
			if b, err := w.currentBounds(); err == nil {
				placed = append(placed, b)
			}
			continue
		}
		if w.instance.Position == nil {
			unpositioned = append(unpositioned, w)
			continue
		}
		w.cancelPendingPosition()
		target, display := ResolveFrame(w.instance.Position, w.instance.SizePreset, snap.DensityScale, nil, displays)
		placed = append(placed, target)
		if w.needsDisplayResync(target, display) {
			w.setBoundsProgrammatically(target, display)
			w.invalidate()
		}
	}
	for _, w := range unpositioned {
		w.cancelPendingPosition()
		target, display := ResolveFrame(nil, w.instance.SizePreset, snap.DensityScale, placed, displays)
		placed = append(placed, target)
		if w.needsDisplayResync(target, display) {
			w.setBoundsProgrammatically(target, display)
			w.invalidate()
		}
	}
}

func (c *Controller) otherWindowRects(excludeID string) []ui.Rect {
	snap := c.deps.Theme()
	var rects []ui.Rect
	for id, w := range c.windows {
		if id == excludeID || w.closed {
			continue
		}
		if b, err := w.currentBounds(); err == nil {
			expected := PresetSize(w.instance.SizePreset, snap.DensityScale)
			b.Width = expected.Width
			b.Height = expected.Height
			rects = append(rects, b)
		}
	}
	return rects
}

func (c *Controller) dragDisplay(w *desktopWindow, bounds ui.Rect, displays []screen.Display) screen.Display {
	if w.window != nil {
		if d, err := w.window.BoundsDisplay(bounds, true, displays); err == nil && !d.WorkArea.IsEmpty() {
			return d
		}
	}
	return frameDisplay(widgetmodel.DesktopPosition{X: float64(bounds.X), Y: float64(bounds.Y)}, float64(bounds.Width), float64(bounds.Height), displays)
}

func (c *Controller) beginDrag(w *desktopWindow, bypassSnap bool) {
	if c.drag != nil {
		c.cancelDrag(nil)
	}
	snap := c.deps.Theme()
	displays, _ := screen.ListDisplays()
	sess := &dragSession{
		windowID:   w.id,
		bypassSnap: bypassSnap,
		displays:   displays,
		others:     c.otherWindowRects(w.id),
		cfg:        DefaultSnapConfig(snap.DensityScale),
	}
	if !bypassSnap && c.openWindowFn == nil && c.deps.Windows != nil {
		sess.overlay = newGuideOverlay(c.deps.Windows)
	}
	if b, err := w.currentBounds(); err == nil {
		sess.lastBounds = b
		sess.hasBounds = true
	}
	c.drag = sess
	w.dragging = true
}

func (c *Controller) updateDrag(w *desktopWindow, bounds ui.Rect) {
	sess := c.drag
	if sess == nil || sess.windowID != w.id {
		return
	}
	snap := c.deps.Theme()
	expected := PresetSize(w.instance.SizePreset, snap.DensityScale)
	bounds.Width = expected.Width
	bounds.Height = expected.Height
	sess.lastBounds = bounds
	sess.hasBounds = true

	if !sess.bypassSnap && sess.overlay != nil {
		display := c.dragDisplay(w, bounds, sess.displays)
		result := SnapFrame(bounds, sess.others, display.WorkArea, sess.cfg)
		guideColor, _, _ := desktopCardSurface(snap.Theme, snap.Dark)
		sess.overlay.Update(display.WorkArea, display, result, snap.CornerRadius, guideColor, snap.DensityScale)
	}

	if runtime.GOOS == "linux" {
		if sess.settleTimer != nil {
			sess.settleTimer.Stop()
		}
		var timer *time.Timer
		timer = time.AfterFunc(linuxDragSettleDelay, func() {
			_ = c.deps.RunOnUI("finish desktop widget drag", func() {
				if c.drag == sess && sess.settleTimer == timer {
					c.endDrag(w)
				}
			})
		})
		sess.settleTimer = timer
	}
}

func (c *Controller) beginPointerDrag(w *desktopWindow, cursor ui.Point, bypassSnap bool) {
	if c.drag != nil {
		c.cancelDrag(nil)
	}
	bounds, err := w.currentBounds()
	if err != nil {
		w.dragging = false
		w.pointerDragging = false
		return
	}
	snap := c.deps.Theme()
	displays, _ := c.listDisplays()
	cardSize := PresetSize(w.instance.SizePreset, snap.DensityScale)
	sess := &dragSession{
		windowID:      w.id,
		pointerDriven: true,
		grabOffset:    ui.Point{X: cursor.X - bounds.X, Y: cursor.Y - bounds.Y},
		cardSize:      cardSize,
		bypassSnap:    bypassSnap,
		displays:      displays,
		others:        c.otherWindowRects(w.id),
		cfg:           DefaultSnapConfig(snap.DensityScale),
		lastBounds:    bounds,
		hasBounds:     true,
		lastResult:    SnapResult{Rect: bounds},
	}
	// guideOverlay opens lazily only when a snap activates, so create it even when Option
	// is initially held in case the user releases Option mid-drag.
	if c.openWindowFn == nil && c.deps.Windows != nil {
		sess.overlay = newGuideOverlay(c.deps.Windows)
	}
	c.drag = sess
	w.dragging = true
	w.pointerDragging = true
}

func (c *Controller) updatePointerDrag(w *desktopWindow, cursor ui.Point, bypassSnap bool) {
	sess := c.drag
	if sess == nil || sess.windowID != w.id || !sess.pointerDriven {
		return
	}
	sess.bypassSnap = bypassSnap
	raw := ui.Rect{
		X:      cursor.X - sess.grabOffset.X,
		Y:      cursor.Y - sess.grabOffset.Y,
		Width:  sess.cardSize.Width,
		Height: sess.cardSize.Height,
	}
	display := c.dragDisplay(w, raw, sess.displays)
	snap := c.deps.Theme()

	if !bypassSnap {
		result := SnapFrame(raw, sess.others, display.WorkArea, sess.cfg)
		target := result.Rect
		if !sess.hasBounds || target != sess.lastBounds {
			w.setBoundsProgrammatically(target, display)
		}
		sess.lastBounds = target
		sess.hasBounds = true
		sess.lastResult = result
		if sess.overlay != nil {
			guideColor, _, _ := desktopCardSurface(snap.Theme, snap.Dark)
			sess.overlay.Update(display.WorkArea, display, result, snap.CornerRadius, guideColor, snap.DensityScale)
		}
		return
	}

	target := raw
	if !display.WorkArea.IsEmpty() {
		target = clampRect(float64(raw.X), float64(raw.Y), float64(raw.Width), float64(raw.Height), display.WorkArea)
	}
	if !sess.hasBounds || target != sess.lastBounds {
		w.setBoundsProgrammatically(target, display)
	}
	sess.lastBounds = target
	sess.hasBounds = true
	sess.lastResult = SnapResult{Rect: target}
	if sess.overlay != nil {
		guideColor, _, _ := desktopCardSurface(snap.Theme, snap.Dark)
		sess.overlay.Update(display.WorkArea, display, SnapResult{}, snap.CornerRadius, guideColor, snap.DensityScale)
	}
}

func (c *Controller) endDrag(w *desktopWindow) {
	sess := c.drag
	if sess == nil || sess.windowID != w.id {
		w.dragging = false
		w.pointerDragging = false
		return
	}
	c.drag = nil
	w.dragging = false
	w.pointerDragging = false
	if sess.settleTimer != nil {
		sess.settleTimer.Stop()
		sess.settleTimer = nil
	}
	if sess.overlay != nil {
		sess.overlay.Close()
		sess.overlay = nil
	}

	if sess.pointerDriven {
		finalRect := sess.lastBounds
		display := c.dragDisplay(w, finalRect, sess.displays)
		w.cancelPendingPosition()
		c.savePosition(w.id, widgetmodel.DesktopPosition{
			X:         float64(finalRect.X),
			Y:         float64(finalRect.Y),
			DisplayID: display.ID,
		})
		return
	}

	bounds, err := w.currentBounds()
	if err != nil {
		if !sess.hasBounds {
			return
		}
		bounds = sess.lastBounds
	}
	c.finishNativeDrag(w, bounds, sess)
}

// Native moves can finish through a bounds callback or a compositor grab release.
func (c *Controller) finishNativeDrag(w *desktopWindow, bounds ui.Rect, sess *dragSession) {
	displays, err := c.listDisplays()
	if err != nil || len(displays) == 0 {
		displays = sess.displays
	}
	expected := PresetSize(w.instance.SizePreset, c.deps.Theme().DensityScale)
	sizeDrifted := math.Abs(float64(bounds.Width-expected.Width)) > 1 || math.Abs(float64(bounds.Height-expected.Height)) > 1
	normalized := ui.Rect{
		X:      bounds.X,
		Y:      bounds.Y,
		Width:  expected.Width,
		Height: expected.Height,
	}
	display := c.dragDisplay(w, normalized, displays)
	finalRect := normalized
	snapped := false
	if !sess.bypassSnap {
		result := SnapFrame(normalized, sess.others, display.WorkArea, sess.cfg)
		finalRect = result.Rect
		snapped = result.SnappedX || result.SnappedY
	}
	if snapped || sizeDrifted {
		w.setBoundsProgrammatically(finalRect, display)
		if sizeDrifted {
			w.invalidate()
		}
	}

	w.cancelPendingPosition()
	pos := widgetmodel.DesktopPosition{
		X:         float64(finalRect.X),
		Y:         float64(finalRect.Y),
		DisplayID: display.ID,
	}
	c.savePosition(w.id, pos)
}

func (c *Controller) cancelDrag(w *desktopWindow) {
	sess := c.drag
	if sess == nil || (w != nil && sess.windowID != w.id) {
		if w != nil {
			w.dragging = false
			w.pointerDragging = false
		}
		return
	}
	c.drag = nil
	if sess.settleTimer != nil {
		sess.settleTimer.Stop()
		sess.settleTimer = nil
	}
	if sess.overlay != nil {
		sess.overlay.Close()
		sess.overlay = nil
	}
	if w != nil {
		w.dragging = false
		w.pointerDragging = false
	} else if owner, ok := c.windows[sess.windowID]; ok {
		owner.dragging = false
		owner.pointerDragging = false
	}
}

// ResetPosition cancels any pending debounced drag save, clears the persisted position,
// and immediately repositions an open desktop window back onto the primary display.
func (c *Controller) ResetPosition(instanceID string) error {
	if w, ok := c.windows[instanceID]; ok {
		w.cancelPendingPosition()
	}
	err := c.deps.Widgets.EditDesktop(func(l *widgetmodel.DesktopLayout) error {
		if idx := l.Index(instanceID); idx >= 0 {
			l.Instances[idx].Position = nil
		}
		return nil
	})
	if err != nil {
		return err
	}
	if w, ok := c.windows[instanceID]; ok && !w.closed {
		w.cancelPendingPosition()
		snap := c.deps.Theme()
		displays, _ := screen.ListDisplays()
		rect, display := ResolveFrame(nil, w.instance.SizePreset, snap.DensityScale, c.otherWindowRects(instanceID), displays)
		w.setBoundsProgrammatically(rect, display)
		w.invalidate()
	}
	return nil
}

func (c *Controller) savePosition(instanceID string, pos widgetmodel.DesktopPosition) {
	err := c.deps.Widgets.EditDesktop(func(l *widgetmodel.DesktopLayout) error {
		if idx := l.Index(instanceID); idx >= 0 {
			p := pos
			l.Instances[idx].Position = &p
		}
		return nil
	})
	if err != nil {
		util.GetLogger().Warn(util.NewTraceContext(), "failed to save desktop widget position: "+diagnostic.ErrorKind(err))
	}
}

func (c *Controller) runAction(instanceID, actionID string) {
	if actionID == "" || c.deps.Widgets == nil {
		return
	}
	util.Go(util.NewTraceContext(), "run desktop widget action", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := c.deps.Widgets.RunAction(ctx, instanceID, actionID); err != nil {
			util.GetLogger().Warn(ctx, "desktop widget action failed: "+diagnostic.ErrorKind(err))
		}
	})
}

func (c *Controller) openMenu(w *desktopWindow, itemID string, anchor ui.Point, displayID string) {
	if c.menu != nil {
		c.menu.show(w, itemID, anchor, displayID)
	}
}

func (c *Controller) onMenuClosed() {
	c.syncAutoPageTimer()
}

func (c *Controller) isCardAutoPagePaused(w *desktopWindow) bool {
	return w.hovered || w.occluded || (c.menu != nil && c.menu.open && c.menu.ownerID == w.id)
}

func (c *Controller) onCardAutoPagePauseChanged(id string) {
	c.resetAutoPage(id)
	c.syncAutoPageTimer()
}

func (c *Controller) resetAutoPage(id string) {
	w, ok := c.windows[id]
	if !ok {
		return
	}
	if interval := w.instance.AutoPage.Interval(); interval > 0 && w.pages.Count() > 1 {
		c.autoPageNext[id] = time.Now().Add(interval)
	}
}

func (c *Controller) stopAutoPageTimer() {
	if c.autoPageTimer != nil {
		c.autoPageTimer.Stop()
		c.autoPageTimer = nil
	}
	c.autoPageGen++
	clear(c.autoPageNext)
	clear(c.autoPageModes)
}

func (c *Controller) reconcileAutoPageSchedule() {
	if len(c.windows) == 0 {
		c.stopAutoPageTimer()
		return
	}
	now := time.Now()
	active := make(map[string]bool, len(c.windows))
	for id, w := range c.windows {
		interval := w.instance.AutoPage.Interval()
		if interval <= 0 || w.pages.Count() <= 1 {
			continue
		}
		active[id] = true
		if c.autoPageModes[id] != w.instance.AutoPage || c.autoPageNext[id].IsZero() {
			c.autoPageNext[id] = now.Add(interval)
		}
		c.autoPageModes[id] = w.instance.AutoPage
	}
	for id := range c.autoPageNext {
		if !active[id] {
			delete(c.autoPageNext, id)
		}
	}
	for id := range c.autoPageModes {
		if !active[id] {
			delete(c.autoPageModes, id)
		}
	}
	c.syncAutoPageTimer()
}

func (c *Controller) syncAutoPageTimer() {
	if c.autoPageTimer != nil {
		c.autoPageTimer.Stop()
		c.autoPageTimer = nil
	}
	c.autoPageGen++
	if c.disposed {
		return
	}
	var earliest time.Time
	for id, w := range c.windows {
		if w.instance.AutoPage.Interval() <= 0 || w.pages.Count() <= 1 || c.isCardAutoPagePaused(w) {
			continue
		}
		due := c.autoPageNext[id]
		if due.IsZero() {
			continue
		}
		if earliest.IsZero() || due.Before(earliest) {
			earliest = due
		}
	}
	if earliest.IsZero() {
		return
	}
	delay := max(time.Duration(0), time.Until(earliest))
	gen := c.autoPageGen
	c.autoPageTimer = time.AfterFunc(delay, func() {
		_ = c.deps.RunOnUI("auto-page desktop widgets", func() {
			c.fireAutoPage(gen)
		})
	})
}

func (c *Controller) fireAutoPage(gen uint64) {
	if gen != c.autoPageGen || c.disposed {
		return
	}
	now := time.Now()
	for id, w := range c.windows {
		interval := w.instance.AutoPage.Interval()
		if interval <= 0 || w.pages.Count() <= 1 {
			continue
		}
		if c.isCardAutoPagePaused(w) {
			c.autoPageNext[id] = now.Add(interval)
			continue
		}
		due := c.autoPageNext[id]
		if due.IsZero() {
			c.autoPageNext[id] = now.Add(interval)
			continue
		}
		if !now.Before(due) {
			w.selectPage((w.pages.Index + 1) % w.pages.Count())
			c.autoPageNext[id] = now.Add(interval)
		}
	}
	c.syncAutoPageTimer()
}
