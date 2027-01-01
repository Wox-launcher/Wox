package desktopwidget

import (
	"math"
	"runtime"
	"strconv"
	"time"

	widgetmodel "wox/common/widget"
	"wox/plugin"
	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"
	"wox/ui/woxview"
	"wox/util/screen"
)

const positionSaveDebounce = 250 * time.Millisecond

// AppKit clips the entire background and supplies the window edge and shadow.
const nativeCardFrame = runtime.GOOS == "darwin"

// desktopWindow owns a single pinned desktop widget's native window and local render state.
type desktopWindow struct {
	controller *Controller
	id         string
	instance   widgetmodel.DesktopInstance
	decl       widgetmodel.Declaration
	pluginSet  *plugin.QueryResultAction
	failed     bool

	managed   *ui.ManagedWindow
	window    *ui.Window
	host      *widget.Host
	placement *compositorPlacement

	charts        []*woxview.View
	chartSnapshot *widgetmodel.Snapshot
	pages         widgetview.Pages
	firstItem     int

	hovered          bool
	occluded         bool
	pendingImages    bool
	dragging         bool
	pointerDragging  bool
	lastModifiers    ui.KeyModifiers
	densityScale     float32
	lastDisplayID    string
	lastDisplayScale float32
	themeGen         uint64
	langGen          uint64
	applyingBounds   bool
	pendingPosTimer  *time.Timer
	pendingPos       *widgetmodel.DesktopPosition
	closed           bool
	invalidateFn     func()
	boundsFn         func() (ui.Rect, error)
	cursorFn         func() (ui.Point, bool)
	setBoundsFn      func(ui.Rect, screen.Display)
	closeFn          func()
}

func (w *desktopWindow) cursorPosition() (ui.Point, bool) {
	if w.cursorFn != nil {
		return w.cursorFn()
	}
	return ui.CursorPosition()
}

func (w *desktopWindow) open(initialRect ui.Rect, display screen.Display, snap ThemeSnapshot) error {
	host := widget.NewHost(w.build)
	w.placement = w.preparePlacement(initialRect)
	var appID string
	if w.placement != nil {
		appID = w.placement.appID
	}
	managed, _, err := w.controller.deps.Windows.Open(ui.WindowID("desktop-widget."+w.id), ui.WindowOptions{
		Title:         string(w.decl.Name),
		WaylandAppID:  appID,
		Size:          ui.Size{Width: initialRect.Width, Height: initialRect.Height},
		Role:          ui.WindowRoleDesktop,
		Nonactivating: true,
		Transparent:   !nativeCardFrame,
		Topmost:       w.instance.Layer.Normalized() == widgetmodel.DesktopLayerTopmost,
		Resizable:     false,
		OnFrame:       host.Frame,
		OnPointer: func(event ui.PointerEvent) {
			w.lastModifiers = event.Modifiers
			if w.pointerDragging {
				switch event.Kind {
				case ui.PointerMove:
					bypass := (event.Modifiers & ui.KeyModifierAlt) != 0
					if cursor, ok := w.cursorPosition(); ok {
						w.controller.updatePointerDrag(w, cursor, bypass)
					}
					return
				case ui.PointerUp:
					if event.Button == ui.PointerButtonPrimary {
						w.controller.endDrag(w)
					}
				case ui.PointerDown:
					// Safety recovery if an OS gesture swallowed PointerUp mid-drag.
					w.controller.endDrag(w)
				}
			}
			host.Pointer(event)
		},
		OnBoundsChanged: func() {
			w.onBoundsChanged()
		},
		OnDisplayChanged: func() {
			w.onDisplayChanged()
		},
		OnOcclusionChanged: func(occluded bool) {
			w.onOcclusionChanged(occluded)
		},
		OnClosed: func() {
			w.closed = true
			w.stopPlacement()
			if w.dragging {
				w.controller.cancelDrag(w)
			}
			w.flushPendingPosition()
			host.Dispose()
		},
	})
	if err != nil {
		w.stopPlacement()
		host.Dispose()
		return err
	}
	w.managed = managed
	w.window = managed.Window()
	w.host = host
	host.Attach(w.window)

	w.applyChrome(snap)
	w.setBoundsProgrammatically(initialRect, display)
	if _, err := w.managed.Show(); err != nil {
		_ = w.managed.Close()
		return err
	}
	w.themeGen = w.controller.themeGen
	w.langGen = w.controller.langGen
	w.densityScale = snap.DensityScale
	w.prepareCharts()
	w.repaginate()
	return nil
}

func (w *desktopWindow) invalidate() {
	if w.invalidateFn != nil {
		w.invalidateFn()
		return
	}
	if w.window != nil && !w.closed {
		_ = w.window.Invalidate()
	}
}

func (w *desktopWindow) applyChrome(snap ThemeSnapshot) {
	if w.window == nil || w.closed {
		return
	}
	_ = w.window.SetAppearance(snap.Dark)
	if snap.FontFamily != "" {
		_ = w.window.SetFontFamily(snap.FontFamily)
	}
}

func (w *desktopWindow) setBoundsProgrammatically(r ui.Rect, display screen.Display) {
	if w.closed {
		return
	}
	if display.ID != "" {
		w.lastDisplayID = display.ID
	}
	if display.Scale > 0 {
		w.lastDisplayScale = float32(display.Scale)
	}
	w.applyingBounds = true
	defer func() { w.applyingBounds = false }()
	if w.setBoundsFn != nil {
		w.setBoundsFn(r, display)
		return
	}
	if w.window == nil {
		return
	}
	if display.ID != "" || !display.WorkArea.IsEmpty() {
		_ = w.window.SetBoundsOnDisplay(r, display)
	} else {
		_ = w.window.SetBounds(r)
	}
	if p := w.placement; p != nil {
		if p.move != nil && (p.bounds.X != r.X || p.bounds.Y != r.Y) {
			p.move(r)
		}
		p.bounds = r
	}
}

func (w *desktopWindow) prepareCharts() {
	if w.decl.Template != widgetmodel.Charts || w.instance.Snapshot == nil {
		w.charts = nil
		w.chartSnapshot = nil
		return
	}
	if w.chartSnapshot == w.instance.Snapshot {
		return
	}
	charts := w.instance.Snapshot.ChartItems()
	next := make([]*woxview.View, 0, len(charts))
	for _, ch := range charts {
		var view *woxview.View
		if ch.Series == nil {
			if tree, err := widgetview.ParseChart(&ch); err == nil {
				view = woxview.NewView()
				view.SetTree(tree)
			}
		}
		next = append(next, view)
	}
	w.charts = next
	w.chartSnapshot = w.instance.Snapshot
}

func (w *desktopWindow) repaginate() {
	w.pages = widgetview.PaginatePreset(
		w.decl.Template,
		w.instance.Snapshot,
		w.instance.SizePreset,
		w.decl.HasListHeader(),
		w.firstItem,
	)
}

func (w *desktopWindow) update(inst widgetmodel.DesktopInstance, decl widgetmodel.Declaration, pluginSet *plugin.QueryResultAction, failed bool, themeGen, langGen uint64, snap ThemeSnapshot) bool {
	if w.closed {
		return false
	}
	prev := w.instance
	prevFailed := w.failed
	prevTheme := w.themeGen
	prevLang := w.langGen
	prevDensity := w.densityScale

	w.instance = inst
	w.decl = decl
	w.pluginSet = pluginSet
	w.failed = failed
	w.themeGen = themeGen
	w.langGen = langGen
	w.densityScale = snap.DensityScale

	dirty := prev.Snapshot != inst.Snapshot ||
		prevFailed != failed ||
		prevTheme != themeGen ||
		prevLang != langGen ||
		prevDensity != snap.DensityScale ||
		prev.SizePreset != inst.SizePreset ||
		prev.Locked != inst.Locked ||
		prev.AutoPage != inst.AutoPage

	if prevTheme != themeGen {
		w.applyChrome(snap)
	}
	if prev.Layer.Normalized() != inst.Layer.Normalized() && w.window != nil {
		_ = w.window.SetTopmost(inst.Layer.Normalized() == widgetmodel.DesktopLayerTopmost)
	}
	positionReset := prev.Position != nil && inst.Position == nil
	if positionReset {
		w.cancelPendingPosition()
	}
	sizeChanged := prev.SizePreset.Normalized() != inst.SizePreset.Normalized() || (prevDensity > 0 && prevDensity != snap.DensityScale)
	if (positionReset || sizeChanged) && (w.window != nil || w.setBoundsFn != nil) {
		displays, _ := screen.ListDisplays()
		var pos *widgetmodel.DesktopPosition
		var existing []ui.Rect
		if positionReset {
			existing = w.controller.otherWindowRects(w.id)
		} else if w.window != nil {
			if current, err := w.currentBounds(); err == nil {
				pos = &widgetmodel.DesktopPosition{X: float64(current.X), Y: float64(current.Y)}
				if d, err := w.window.BoundsDisplay(current, true, displays); err == nil {
					pos.DisplayID = d.ID
				}
			} else {
				pos = inst.Position
			}
		} else {
			pos = inst.Position
		}
		target, display := ResolveFrame(pos, inst.SizePreset, snap.DensityScale, existing, displays)
		w.setBoundsProgrammatically(target, display)
		w.repaginate()
		dirty = true
	} else if prev.Snapshot != inst.Snapshot {
		w.prepareCharts()
		w.repaginate()
	}

	if dirty {
		w.invalidate()
	}
	return dirty
}

func (w *desktopWindow) currentBounds() (ui.Rect, error) {
	if w.placement != nil {
		return w.placement.bounds, nil
	}
	if w.boundsFn != nil {
		return w.boundsFn()
	}
	if w.window == nil {
		return ui.Rect{}, errNoWindow
	}
	return w.window.Bounds()
}

func (w *desktopWindow) onDisplayChanged() {
	if w.closed {
		return
	}
	w.cancelPendingPosition()
	if w.controller != nil {
		w.controller.scheduleDisplaySync()
	}
}

func (w *desktopWindow) needsDisplayResync(target ui.Rect, display screen.Display) bool {
	if display.ID != "" && w.lastDisplayID != display.ID {
		return true
	}
	if display.Scale > 0 && math.Abs(display.Scale-float64(w.lastDisplayScale)) >= 1e-4 {
		return true
	}
	current, err := w.currentBounds()
	if err != nil {
		return true
	}
	const tol = 1.0
	return math.Abs(float64(current.X-target.X)) > tol ||
		math.Abs(float64(current.Y-target.Y)) > tol ||
		math.Abs(float64(current.Width-target.Width)) > tol ||
		math.Abs(float64(current.Height-target.Height)) > tol
}

func (w *desktopWindow) onBoundsChanged() {
	// On a compositor-managed desktop GTK reports synthetic (0,0) origins,
	// including configure events delivered after restoring the saved position.
	if w.placement != nil {
		return
	}
	if w.applyingBounds || w.closed || (w.window == nil && w.boundsFn == nil) {
		return
	}
	bounds, err := w.currentBounds()
	if err != nil {
		return
	}
	if w.dragging {
		w.controller.updateDrag(w, bounds)
		return
	}
	if w.controller != nil {
		expected := PresetSize(w.instance.SizePreset, w.controller.deps.Theme().DensityScale)
		if math.Abs(float64(bounds.Width-expected.Width)) > 1 || math.Abs(float64(bounds.Height-expected.Height)) > 1 {
			w.cancelPendingPosition()
			w.controller.scheduleDisplaySync()
			return
		}
	}
	pos := &widgetmodel.DesktopPosition{X: float64(bounds.X), Y: float64(bounds.Y)}
	if displays, err := screen.ListDisplays(); err == nil && w.window != nil {
		if d, err := w.window.BoundsDisplay(bounds, true, displays); err == nil && d.ID != "" {
			pos.DisplayID = d.ID
		}
	}
	w.pendingPos = pos
	if w.pendingPosTimer != nil {
		w.pendingPosTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(positionSaveDebounce, func() {
		_ = w.controller.deps.RunOnUI("save desktop widget position", func() {
			if w.pendingPosTimer == timer {
				w.flushPendingPosition()
			}
		})
	})
	w.pendingPosTimer = timer
}

// cancelPendingPosition drops any queued drag coordinates without writing them to storage.
func (w *desktopWindow) cancelPendingPosition() {
	if w.pendingPosTimer != nil {
		w.pendingPosTimer.Stop()
		w.pendingPosTimer = nil
	}
	w.pendingPos = nil
}

// flushPendingPosition persists any debounced drag coordinate immediately (used on timer fire, close, and shutdown).
func (w *desktopWindow) flushPendingPosition() {
	if w.pendingPosTimer != nil {
		w.pendingPosTimer.Stop()
		w.pendingPosTimer = nil
	}
	pos := w.pendingPos
	if pos == nil {
		return
	}
	w.pendingPos = nil
	w.controller.savePosition(w.id, *pos)
}

func (w *desktopWindow) onOcclusionChanged(occluded bool) {
	if w.closed || w.occluded == occluded {
		return
	}
	w.occluded = occluded
	w.controller.onCardAutoPagePauseChanged(w.id)
	if w.window != nil {
		_ = w.window.Invalidate()
	}
}

func (w *desktopWindow) selectPage(index int) {
	old := w.pages.Index
	w.pages.Select(index)
	if w.pages.Index == old {
		return
	}
	w.firstItem, _ = w.pages.Range()
	w.controller.resetAutoPage(w.id)
	if w.window != nil && !w.closed {
		_ = w.window.Invalidate()
	}
}

func (w *desktopWindow) setHovered(hovered bool) {
	if w.hovered == hovered {
		return
	}
	w.hovered = hovered
	w.controller.onCardAutoPagePauseChanged(w.id)
	if w.window != nil && !w.closed {
		_ = w.window.Invalidate()
	}
}

func (w *desktopWindow) openMenu(itemID string, localPos ui.Point) {
	anchor := localPos
	displayID := ""
	if w.instance.Position != nil {
		displayID = w.instance.Position.DisplayID
	}
	if w.window != nil && !w.closed {
		if bounds, err := w.currentBounds(); err == nil {
			anchor.X += bounds.X
			anchor.Y += bounds.Y
			if displays, err := screen.ListDisplays(); err == nil {
				if d, err := w.window.BoundsDisplay(bounds, true, displays); err == nil && d.ID != "" {
					displayID = d.ID
				}
			}
		}
	}
	w.controller.openMenu(w, itemID, anchor, displayID)
}

func compositeOver(fg, bg ui.Color) ui.Color {
	if fg.A == 0 {
		return bg
	}
	if fg.A == 255 || bg.A == 0 {
		return fg
	}
	fa := float64(fg.A) / 255
	ba := float64(bg.A) / 255
	outA := fa + ba*(1-fa)
	return ui.Color{
		R: uint8((float64(fg.R)*fa + float64(bg.R)*ba*(1-fa)) / outA),
		G: uint8((float64(fg.G)*fa + float64(bg.G)*ba*(1-fa)) / outA),
		B: uint8((float64(fg.B)*fa + float64(bg.B)*ba*(1-fa)) / outA),
		A: uint8(outA*255 + 0.5),
	}
}

// desktopCardSurface lifts translucent launcher widget washes onto an opaque
// theme-tinted backing with a soft hairline border so busy wallpapers cannot bleed through.
func desktopCardSurface(theme component.Theme, dark bool) (bg, hoverBg, border ui.Color) {
	base := compositeOver(theme.AppContentBackground, theme.Background)
	if base.A == 0 {
		if dark {
			base = ui.Color{R: 0x1c, G: 0x1c, B: 0x1e, A: 255}
		} else {
			base = ui.Color{R: 0xf5, G: 0xf5, B: 0xf7, A: 255}
		}
	}
	base.A = 255
	bg = compositeOver(theme.WidgetBackground, base)
	bg.A = 255
	hoverTint := ui.Color{R: 0, G: 0, B: 0, A: 12}
	if dark {
		hoverTint = ui.Color{R: 255, G: 255, B: 255, A: 12}
	}
	hoverBg = compositeOver(hoverTint, bg)
	hoverBg.A = 255
	if dark {
		border = ui.Color{R: 255, G: 255, B: 255, A: 28}
	} else {
		border = ui.Color{R: 0, G: 0, B: 0, A: 24}
	}
	return bg, hoverBg, border
}

func (w *desktopWindow) build(frame ui.FrameInfo) widget.Widget {
	w.pendingImages = false
	snap := w.controller.deps.Theme()
	theme := snap.Theme
	backingScale := frame.Scale
	if backingScale <= 0 {
		backingScale = 1
	}
	bg, hoverBg, border := desktopCardSurface(theme, snap.Dark)
	surfaceColor := bg
	surfaceColor.A = 255
	tr := w.controller.deps.Translate
	var onDragStart func()
	if !w.instance.Locked && w.window != nil {
		onDragStart = func() {
			if w.window == nil || w.closed {
				return
			}
			bypass := (w.lastModifiers & ui.KeyModifierAlt) != 0
			if p := w.placement; p != nil {
				p.bypassSnap = bypass
				if p.beforeDrag != nil {
					p.beforeDrag()
				}
				_ = w.window.StartDragging()
				return
			}
			if runtime.GOOS == "darwin" {
				if cursor, ok := w.cursorPosition(); ok {
					w.dragging = true
					w.pointerDragging = true
					w.controller.beginPointerDrag(w, cursor, bypass)
					return
				}
			}
			w.dragging = true
			w.controller.beginDrag(w, bypass)
			_ = w.window.StartDragging()
			// Windows WM_NCLBUTTONDOWN blocks until mouse-up; Linux drag begins asynchronously
			// and is finalized by a short settle timer in updateDrag.
			if runtime.GOOS != "linux" {
				w.controller.endDrag(w)
			}
		}
	}
	props := widgetview.WidgetCardProps{
		Instance:         w.instance.Instance,
		Declaration:      w.decl,
		Width:            frame.Size.Width,
		Height:           frame.Size.Height,
		Theme:            theme.Controls,
		Background:       bg,
		Border:           border,
		HoverBackground:  hoverBg,
		SelectedSubtitle: theme.Controls.TextSecondary,
		Failed:           w.failed,
		Hovered:          w.hovered,
		Surface:          widgetview.CardSurfaceDesktop,
		Frameless:        nativeCardFrame,
		CardRadius:       snap.CornerRadius,
		Occluded:         w.occluded,
		NoData:           tr("i18n:ui_no_data"),
		Unavailable:      tr("i18n:ui_widget_unavailable"),
		PageLabel:        tr("i18n:ui_widget_page"),
		Pages:            w.pages,
		OnHover:          w.setHovered,
		OnPage:           w.selectPage,
		OnScrollPage:     func(delta int) { w.selectPage(w.pages.Index + delta) },
		OnAction:         func(actionID string) { w.controller.runAction(w.id, actionID) },
		OnActivateItem:   func(_, actionID string) { w.controller.runAction(w.id, actionID) },
		OnMenu:           func(pos ui.Point) { w.openMenu("", pos) },
		OnItemMenu:       func(itemID string, pos ui.Point) { w.openMenu(itemID, pos) },
		OnDragStart:      onDragStart,
		TintedImage: func(src string, size float32, tint ui.Color) *ui.Image {
			if w.controller.deps.TintedImage == nil || src == "" {
				return nil
			}
			img := w.controller.deps.TintedImage(src, max(1, int(size*backingScale+.5)), &tint)
			if img == nil {
				w.pendingImages = true
			}
			return img
		},
		Image: func(src string, size float32) *ui.Image {
			if w.controller.deps.Image == nil || src == "" {
				return nil
			}
			img := w.controller.deps.Image(src, max(1, int(size*backingScale+.5)), surfaceColor)
			if img == nil {
				w.pendingImages = true
			}
			return img
		},
	}
	if len(w.charts) > 0 {
		props.Chart = func(index int, width, height float32, onHover func(*woxview.ChartHover)) widget.Widget {
			if index < 0 || index >= len(w.charts) || w.charts[index] == nil {
				return widget.Container{Width: width, Height: height}
			}
			return w.charts[index].Build(woxview.BuildProps{
				DisplayScale: backingScale,
				Width:        width, Height: height, Theme: theme.Controls, Window: w.window,
				IDPrefix:     "desktop-widget-" + w.id + "-chart-" + strconv.Itoa(index),
				OnChartHover: onHover, SuppressChartTooltip: true,
			})
		}
	}
	return widgetview.WidgetCard(props)
}

func (w *desktopWindow) close() {
	if w.closed {
		return
	}
	w.closed = true
	w.stopPlacement()
	if w.dragging {
		w.controller.cancelDrag(w)
	}
	w.flushPendingPosition()
	if w.closeFn != nil {
		w.closeFn()
		return
	}
	if w.managed != nil {
		_ = w.managed.Close()
	}
}
