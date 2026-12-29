package launcher

import (
	"errors"
	"fmt"

	"wox/common"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/screen"
)

// Desktop geometry is logical. Horizontal strips own the four corners.
// Keeping the owner out of the drawable surfaces avoids a second swap chain
// the size of the launcher, even for a one-pixel outline.
type outerLayout struct {
	canvas ui.Rect
	strips [4]ui.Rect
}

// A lone top edge can be presented directly by the native accessory.
// Changes to result height must not invalidate its composited timelines.
func topStripOnly(i common.ThemeInsets) bool {
	return i.Top > 0 && i.Left == 0 && i.Right == 0 && i.Bottom == 0
}

// Clip each viewport to the work area without changing the authored origin.
func outerGeometry(owner ui.Rect, insets common.ThemeInsets, density float32, work screen.Rect) outerLayout {
	l, r := float32(insets.Left)*density, float32(insets.Right)*density
	t, b := float32(insets.Top)*density, float32(insets.Bottom)*density
	canvas := ui.Rect{X: owner.X - l, Y: owner.Y - t, Width: owner.Width + l + r, Height: owner.Height + t + b}
	g := outerLayout{canvas: canvas, strips: [4]ui.Rect{
		{X: canvas.X, Y: canvas.Y, Width: canvas.Width, Height: t},
		{X: canvas.X, Y: owner.Y + owner.Height, Width: canvas.Width, Height: b},
		{X: canvas.X, Y: owner.Y, Width: l, Height: owner.Height},
		{X: owner.X + owner.Width, Y: owner.Y, Width: r, Height: owner.Height},
	}}
	if topStripOnly(insets) {
		g.canvas = g.strips[0]
	}
	if !work.IsEmpty() {
		for j, v := range g.strips {
			x, y := max(v.X, float32(work.X)), max(v.Y, float32(work.Y))
			right, bottom := min(v.X+v.Width, float32(work.Right())), min(v.Y+v.Height, float32(work.Bottom()))
			g.strips[j] = ui.Rect{X: x, Y: y, Width: max(0, right-x), Height: max(0, bottom-y)}
		}
	}
	return g
}

// Record portable commands once per animation tick, without a full-size
// offscreen bitmap. Each window replays the same sample in its own viewport.
func (m *themeMotion) recordOuter(canvas ui.Rect, density, scale float32) *ui.PaintSnapshot {
	list := ui.DisplayList{RasterScale: scale}
	list.SetPaintFilter(m.outerFilter)
	list.BeginSnapshotScope(ui.Point{})
	bounds := ui.Rect{Width: canvas.Width / density, Height: canvas.Height / density}
	capture := list.BeginSnapshot(bounds)
	m.exterior.paint(&list, bounds, 0)
	snapshot := list.EndSnapshot(capture)
	list.EndSnapshotScope()
	return snapshot
}

// Fix the destination clip before translating into shared scene coordinates.
func drawOuterStrip(list *ui.DisplayList, snapshot *ui.PaintSnapshot, canvas, strip ui.Rect, density float32) {
	if snapshot == nil || strip.Width <= 0 || strip.Height <= 0 {
		return
	}
	list.PushClipRect(strip)
	list.PushTransform(ui.ScaleTransform(density, density).Then(ui.TranslationTransform(canvas.X, canvas.Y)))
	list.BeginSnapshotScope(ui.Point{})
	list.DrawSnapshotViewport(snapshot)
	list.EndSnapshotScope()
	list.PopTransform()
	list.PopClipRect()
}

// Settings uses the live canvas coordinates and clips before fitting the card.
func (m *themeMotion) outerPreview(window widget.Clip, bodyWidth, width, height float32) widget.Widget {
	i := m.outer.Insets
	x, y := float32(i.Left), float32(i.Top)
	size := ui.Size{Width: bodyWidth + x + float32(i.Right), Height: window.Height + y + float32(i.Bottom)}
	scale := min(width/size.Width, height/size.Height)
	exterior := widget.Painter{Width: size.Width, Height: size.Height, Paint: func(list *ui.DisplayList, r ui.Rect) {
		g := outerGeometry(ui.Rect{X: r.X + x, Y: r.Y + y, Width: bodyWidth, Height: window.Height}, i, 1, screen.Rect{})
		if topStripOnly(i) {
			// A single viewport needs neither a snapshot nor a replay pass.
			previous := list.SetPaintFilter(m.outerFilter)
			defer list.SetPaintFilter(previous)
			m.exterior.paint(list, g.canvas, 0)
			return
		}
		snapshot := m.recordOuter(g.canvas, 1, list.RasterScale)
		for _, strip := range g.strips {
			drawOuterStrip(list, snapshot, g.canvas, strip, 1)
		}
	}}
	scene := widget.Stack{Width: size.Width, Height: size.Height, Children: []widget.StackChild{
		{Left: x, Top: y, Child: window}, {Child: exterior},
	}}
	return widget.Align{Width: width, Height: height, Horizontal: .5, Vertical: .5, Child: widget.Clip{Width: size.Width * scale, Height: size.Height * scale, OverflowX: true, OverflowY: true, Child: widget.Transform{Matrix: ui.ScaleTransform(scale, scale), Child: scene}}}
}

type outerCanvas struct {
	motion         *themeMotion
	layout         outerLayout
	display        screen.Display
	density, scale float32
	windows        [4]*ui.ManagedWindow
	snapshot       *ui.PaintSnapshot
	sampled        bool
}

// State changes use the same path as animation ticks for exterior layers.
func (s *holidayDecorationWindow) invalidateTheme() {
	if s.outer != nil {
		s.outer.invalidate()
	} else if s.window != nil {
		_ = s.window.Window().Invalidate()
	}
}

// Sample on the shared deadline once native scale is known. Refresh both
// the old and new coverage so an object crossing a corner leaves no trail.
func (c *outerCanvas) invalidate() {
	if c.motion == nil || c.motion.stopped {
		return
	}
	if c.sampled && c.scale > 0 {
		old := c.snapshot.InkBounds()
		c.snapshot = c.motion.recordOuter(c.layout.canvas, c.density, c.scale)
		next := c.snapshot.InkBounds()
		if c.motion.exterior.hasContent() {
			for j, w := range c.windows {
				if w != nil && (c.touches(j, old) || c.touches(j, next)) {
					_ = w.Window().Invalidate()
				}
			}
			return
		}
	}
	// The first native draw determines scale. The last one closes an expired event.
	for _, w := range c.windows {
		if w != nil {
			_ = w.Window().Invalidate()
		}
	}
}

// Ink bounds are in theme units, window positions are desktop logical units.
func (c *outerCanvas) touches(index int, ink ui.Rect) bool {
	if ink.Width <= 0 || ink.Height <= 0 {
		return false
	}
	strip := c.layout.strips[index]
	x, y := c.layout.canvas.X+ink.X*c.density, c.layout.canvas.Y+ink.Y*c.density
	return x < strip.X+strip.Width && y < strip.Y+strip.Height && x+ink.Width*c.density > strip.X && y+ink.Height*c.density > strip.Y
}

// Retire the callback slot before native detachment can deliver another frame.
func (c *outerCanvas) closeStrip(index int) {
	if w := c.windows[index]; w != nil {
		c.windows[index] = nil
		_ = w.Window().SetMoveParent(nil)
		_ = w.Hide()
		_ = w.Close()
	}
}

// Discard all references to the drawing when the launcher hides or changes theme.
func (c *outerCanvas) close() {
	for j := range c.windows {
		c.closeStrip(j)
	}
	c.snapshot = nil
	c.motion = nil
}

// Use the unclipped origin so dragging past a work-area edge crops the
// artwork instead of stretching it. A late frame cannot restart old playback.
func (s *holidayDecorationWindow) drawOuter(c *outerCanvas, j int, list *ui.DisplayList, frame ui.FrameInfo) {
	list.Clear(ui.Color{})
	if s.outer != c || c.windows[j] == nil || c.motion == nil || c.motion.stopped || c.motion.waitingForWake {
		return
	}
	if !c.sampled || c.scale != frame.Scale {
		c.scale = frame.Scale
		c.snapshot = c.motion.recordOuter(c.layout.canvas, c.density, c.scale)
		c.sampled = true
	}
	if !c.motion.exterior.hasContent() {
		_ = ui.Post(func() {
			if s.outer == c && s.motion != nil && !s.motion.exterior.hasContent() {
				s.close()
			}
		})
	}
	list.TrackAnimationDamage()
	strip := c.layout.strips[j]
	origin := c.layout.canvas
	origin.X -= strip.X
	origin.Y -= strip.Y
	drawOuterStrip(list, c.snapshot, origin, ui.Rect{Width: frame.Size.Width, Height: frame.Size.Height}, c.density)
}

// Only allocate visible strips. Position-only changes keep the shared
// recording, while owner size and display changes resample the artwork.
func (a *App) placeOuterCanvas(owner ui.Rect, density float32) error {
	s := &a.decoration
	displays, err := screen.ListDisplays()
	if err != nil {
		return err
	}
	display, err := a.window.BoundsDisplay(owner, true, displays)
	if err != nil {
		return err
	}
	work := display.WorkArea
	if work.IsEmpty() {
		work, _ = launcherWorkAreaAt(owner.X+owner.Width/2, owner.Y+owner.Height/2, displays)
	}
	layout := outerGeometry(owner, s.motion.outer.Insets, density, work)
	if s.outer == nil {
		s.outer = &outerCanvas{motion: s.motion}
	}
	c := s.outer
	old := c.layout
	// Map clipped desktop viewports back into the logical canvas. Monitor
	// origins and display density must never leak into authored coordinates.
	var viewports [4]ui.Rect
	for j, v := range layout.strips {
		if v.Width > 0 && v.Height > 0 {
			viewports[j] = ui.Rect{X: (v.X - layout.canvas.X) / density, Y: (v.Y - layout.canvas.Y) / density, Width: v.Width / density, Height: v.Height / density}
		}
	}
	prior := s.motion.exterior.visibleStrips
	changed := prior == nil || *prior != viewports || c.display != display || c.density != density || old.canvas.Width != layout.canvas.Width || old.canvas.Height != layout.canvas.Height
	c.layout, c.display, c.density = layout, display, density
	s.motion.exterior.visibleStrips = &viewports
	if changed {
		c.sampled = false
		c.snapshot = nil
	}
	s.active = true
	s.motion.accessory.invalidate = func(ui.Rect) {
		if s.outer == c {
			c.invalidate()
		}
	}
	visible := false
	for j, strip := range layout.strips {
		if strip.Width <= 0 || strip.Height <= 0 {
			c.closeStrip(j)
			continue
		}
		visible = true
		w := c.windows[j]
		fresh := w == nil
		if fresh {
			id := a.windowID + ui.WindowID(fmt.Sprintf(".theme-outer-%d", j))
			onPointer := s.outerPointer(a.startLauncherDrag)
			w, _, err = a.windows.Open(id, ui.WindowOptions{OnPointer: onPointer, Title: "Wox Theme Decoration", Transparent: true, Nonactivating: true, Topmost: true,
				Size:    ui.Size{Width: strip.Width, Height: strip.Height},
				OnFrame: func(list *ui.DisplayList, frame ui.FrameInfo) { s.drawOuter(c, j, list, frame) },
			})
			if err != nil {
				return err
			}
			c.windows[j] = w
			if err = w.Window().SetPointerPassthrough(onPointer == nil); err != nil {
				return err
			}
			w.Window().SetMonochrome(a.appearance.palette.monochromeWindow())
		}
		if fresh || changed || strip != old.strips[j] {
			if err = w.Window().SetBoundsOnDisplay(strip, display); err != nil {
				return err
			}
		}
		if fresh {
			if _, err = w.ShowInactive(); err != nil {
				return err
			}
			if err = w.Window().SetMoveParent(a.window); err != nil && !errors.Is(err, ui.ErrPlatformUnsupported) {
				return err
			}
		} else if changed || strip.X-layout.canvas.X != old.strips[j].X-old.canvas.X || strip.Y-layout.canvas.Y != old.strips[j].Y-old.canvas.Y {
			_ = w.Window().Invalidate()
		}
	}
	if !visible {
		c.motion.accessory.stop()
		c.sampled = false
		c.snapshot = nil
	}
	return nil
}
