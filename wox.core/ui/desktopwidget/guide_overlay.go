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
	color        ui.Color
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
func (g *guideOverlay) Update(workArea screen.Rect, display screen.Display, result SnapResult, radius float32, color ui.Color, densityScale float32) {
	if nativeCardFrame {
		radius = ui.DefaultWindowCornerRadius
	}
	if densityScale <= 0 {
		densityScale = 1
	}
	if color.A == 0 {
		color = ui.Color{R: 0xf5, G: 0xf5, B: 0xf7, A: 255}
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
		g.color == color &&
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
	g.color = color
	g.densityScale = densityScale
	if err := g.ensureOpen(workArea, display); err != nil {
		return
	}
	if wasOpen && g.window != nil && !g.closed {
		_ = g.window.Invalidate()
	}
}

func guideContrastHalo(c ui.Color) ui.Color {
	luminance := 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
	if luminance >= 128 {
		return ui.Color{R: 0, G: 0, B: 0, A: 72}
	}
	return ui.Color{R: 255, G: 255, B: 255, A: 72}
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

	ghostStroke := g.color
	ghostStroke.A = 210
	lineColor := g.color
	lineColor.A = 240
	halo := guideContrastHalo(g.color)
	ghostHalo := halo
	ghostHalo.A = 56
	strokeWidth := max(float32(1.5), 1.5*scale)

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
		dl.StrokeRoundedRect(ghost, radius, strokeWidth+2, ghostHalo)
		dl.StrokeRoundedRect(ghost, radius, strokeWidth, ghostStroke)
	}

	thickness := max(float32(1.5), 1.5*scale)
	haloThickness := thickness + 2
	tickLen := 6 * scale
	for _, guide := range g.result.Guides {
		if guide.Axis == GuideAxisVertical {
			x := guide.Pos - originX
			y1 := guide.Start - originY
			y2 := guide.End - originY
			h := max(thickness, y2-y1)
			dl.FillRect(ui.Rect{X: x - haloThickness/2, Y: y1, Width: haloThickness, Height: h}, halo)
			if guide.Kind == GuideKindGap {
				dl.FillRect(ui.Rect{X: x - tickLen/2 - 1, Y: y1 - haloThickness/2, Width: tickLen + 2, Height: haloThickness}, halo)
				dl.FillRect(ui.Rect{X: x - tickLen/2 - 1, Y: y2 - haloThickness/2, Width: tickLen + 2, Height: haloThickness}, halo)
			}
			dl.FillRect(ui.Rect{X: x - thickness/2, Y: y1, Width: thickness, Height: h}, lineColor)
			if guide.Kind == GuideKindGap {
				dl.FillRect(ui.Rect{X: x - tickLen/2, Y: y1 - thickness/2, Width: tickLen, Height: thickness}, lineColor)
				dl.FillRect(ui.Rect{X: x - tickLen/2, Y: y2 - thickness/2, Width: tickLen, Height: thickness}, lineColor)
			}
		} else {
			y := guide.Pos - originY
			x1 := guide.Start - originX
			x2 := guide.End - originX
			w := max(thickness, x2-x1)
			dl.FillRect(ui.Rect{X: x1, Y: y - haloThickness/2, Width: w, Height: haloThickness}, halo)
			if guide.Kind == GuideKindGap {
				dl.FillRect(ui.Rect{X: x1 - haloThickness/2, Y: y - tickLen/2 - 1, Width: haloThickness, Height: tickLen + 2}, halo)
				dl.FillRect(ui.Rect{X: x2 - haloThickness/2, Y: y - tickLen/2 - 1, Width: haloThickness, Height: tickLen + 2}, halo)
			}
			dl.FillRect(ui.Rect{X: x1, Y: y - thickness/2, Width: w, Height: thickness}, lineColor)
			if guide.Kind == GuideKindGap {
				dl.FillRect(ui.Rect{X: x1 - thickness/2, Y: y - tickLen/2, Width: thickness, Height: tickLen}, lineColor)
				dl.FillRect(ui.Rect{X: x2 - thickness/2, Y: y - tickLen/2, Width: thickness, Height: tickLen}, lineColor)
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
