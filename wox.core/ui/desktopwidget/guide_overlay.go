package desktopwidget

import (
	"runtime"
	"slices"

	ui "wox/ui/runtime"
	"wox/util/screen"
)

const guideOverlayWindowID = ui.WindowID("desktop-widget-guides")

// guideOverlay manages a transient, click-through, nonactivating transparent window that
// renders live snap guide lines and the ghost landing rectangle only while dragging a card.
type guideOverlay struct {
	windows *ui.WindowManager
	managed *ui.ManagedWindow
	window  *ui.Window

	workArea     screen.Rect
	displayID    string
	result       SnapResult
	radius       float32
	accent       ui.Color
	densityScale float32
	closed       bool
}

func newGuideOverlay(windows *ui.WindowManager) *guideOverlay {
	return &guideOverlay{windows: windows}
}

func (g *guideOverlay) ensureOpen(workArea screen.Rect, display screen.Display) error {
	if g.windows == nil || workArea.IsEmpty() {
		return nil
	}
	if g.window != nil && !g.closed {
		if g.workArea != workArea || g.displayID != display.ID {
			g.workArea = workArea
			g.displayID = display.ID
			_ = g.window.SetBoundsOnDisplay(ui.Rect{
				X:      float32(workArea.X),
				Y:      float32(workArea.Y),
				Width:  float32(workArea.Width),
				Height: float32(workArea.Height),
			}, display)
		}
		return nil
	}

	g.closed = false
	g.workArea = workArea
	g.displayID = display.ID
	role := ui.WindowRoleUtility
	if runtime.GOOS == "darwin" {
		// Borderless WoxOverlayPanel avoids AppKit title-bar frame clamping and presents the first
		// synchronous IOSurface cleanly above all desktop and topmost cards.
		role = ui.WindowRoleScreenshot
	}
	managed, _, err := g.windows.Open(guideOverlayWindowID, ui.WindowOptions{
		Title:         "Wox Desktop Widget Guides",
		Size:          ui.Size{Width: float32(workArea.Width), Height: float32(workArea.Height)},
		Role:          role,
		Transparent:   true,
		Nonactivating: true,
		Topmost:       true,
		Resizable:     false,
		OnFrame:       g.draw,
		OnClosed: func() {
			g.closed = true
			g.managed = nil
			g.window = nil
		},
	})
	if err != nil {
		return err
	}
	g.managed = managed
	g.window = managed.Window()
	_ = g.window.SetPointerPassthrough(true)
	_ = g.window.SetBoundsOnDisplay(ui.Rect{
		X:      float32(workArea.X),
		Y:      float32(workArea.Y),
		Width:  float32(workArea.Width),
		Height: float32(workArea.Height),
	}, display)
	if _, err := g.managed.Show(); err != nil {
		_ = g.managed.Close()
		g.managed = nil
		g.window = nil
		return err
	}
	return nil
}

// Update refreshes the overlay only when the active snap geometry or styling changes.
func (g *guideOverlay) Update(workArea screen.Rect, display screen.Display, result SnapResult, radius float32, accent ui.Color, densityScale float32) {
	if nativeCardFrame {
		radius = ui.DefaultWindowCornerRadius
	}
	if densityScale <= 0 {
		densityScale = 1
	}
	if accent.A == 0 {
		accent = ui.Color{R: 0x0a, G: 0x84, B: 0xff, A: 255}
	}
	hasVisual := result.SnappedX || result.SnappedY || len(result.Guides) > 0
	wasOpen := g.window != nil && !g.closed
	if !hasVisual && !wasOpen {
		return
	}

	unchanged := g.workArea == workArea &&
		g.displayID == display.ID &&
		g.result.Rect == result.Rect &&
		g.result.SnappedX == result.SnappedX &&
		g.result.SnappedY == result.SnappedY &&
		g.radius == radius &&
		g.accent == accent &&
		g.densityScale == densityScale &&
		slices.Equal(g.result.Guides, result.Guides)
	if wasOpen && unchanged {
		return
	}

	// Assign state before ensureOpen so the initial synchronous Show frame paints active guides.
	g.result = SnapResult{
		Rect:     result.Rect,
		SnappedX: result.SnappedX,
		SnappedY: result.SnappedY,
		Guides:   slices.Clone(result.Guides),
	}
	g.radius = radius
	g.accent = accent
	g.densityScale = densityScale
	if err := g.ensureOpen(workArea, display); err != nil {
		return
	}
	if wasOpen && g.window != nil && !g.closed {
		_ = g.window.Invalidate()
	}
}

func (g *guideOverlay) draw(dl *ui.DisplayList, _ ui.FrameInfo) {
	dl.Clear(ui.Color{})
	if !g.result.SnappedX && !g.result.SnappedY && len(g.result.Guides) == 0 {
		return
	}

	originX := float32(g.workArea.X)
	originY := float32(g.workArea.Y)
	scale := g.densityScale
	if scale <= 0 {
		scale = 1
	}

	accentStroke := g.accent
	accentStroke.A = 135
	accentLine := g.accent
	accentLine.A = 195

	if g.result.SnappedX || g.result.SnappedY {
		ghost := ui.Rect{
			X:      g.result.Rect.X - originX,
			Y:      g.result.Rect.Y - originY,
			Width:  g.result.Rect.Width,
			Height: g.result.Rect.Height,
		}
		radius := g.radius
		if radius < 0 {
			radius = 0
		}
		dl.StrokeRoundedRect(ghost, radius, max(1, 1.5*scale), accentStroke)
	}

	thickness := float32(1)
	tickLen := 6 * scale
	for _, guide := range g.result.Guides {
		if guide.Axis == GuideAxisVertical {
			x := guide.Pos - originX
			y1 := guide.Start - originY
			y2 := guide.End - originY
			dl.FillRect(ui.Rect{X: x - thickness/2, Y: y1, Width: thickness, Height: max(thickness, y2-y1)}, accentLine)
			if guide.Kind == GuideKindGap {
				dl.FillRect(ui.Rect{X: x - tickLen/2, Y: y1 - thickness/2, Width: tickLen, Height: thickness}, accentLine)
				dl.FillRect(ui.Rect{X: x - tickLen/2, Y: y2 - thickness/2, Width: tickLen, Height: thickness}, accentLine)
			}
		} else {
			y := guide.Pos - originY
			x1 := guide.Start - originX
			x2 := guide.End - originX
			dl.FillRect(ui.Rect{X: x1, Y: y - thickness/2, Width: max(thickness, x2-x1), Height: thickness}, accentLine)
			if guide.Kind == GuideKindGap {
				dl.FillRect(ui.Rect{X: x1 - thickness/2, Y: y - tickLen/2, Width: thickness, Height: tickLen}, accentLine)
				dl.FillRect(ui.Rect{X: x2 - thickness/2, Y: y - tickLen/2, Width: thickness, Height: tickLen}, accentLine)
			}
		}
	}
}

// Close releases the transient overlay window immediately when dragging finishes or disposes.
func (g *guideOverlay) Close() {
	if g == nil || g.closed {
		return
	}
	g.closed = true
	g.result = SnapResult{}
	if g.managed != nil {
		managed := g.managed
		g.managed = nil
		g.window = nil
		_ = managed.Close()
		return
	}
	g.window = nil
}
