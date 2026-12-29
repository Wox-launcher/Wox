package desktopwidget

import (
	"math"

	widgetmodel "wox/common/widget"
	ui "wox/ui/runtime"
	"wox/util/screen"
)

// frameDisplay honors a saved monitor identity before falling back to maximum overlap
// in logical units, then the primary display.
func frameDisplay(pos widgetmodel.DesktopPosition, w, h float64, displays []screen.Display) screen.Display {
	var selected screen.Display
	best := -1.0
	for _, d := range displays {
		area := d.WorkArea
		if area.IsEmpty() {
			continue
		}
		if d.ID != "" && pos.DisplayID == d.ID {
			return d
		}
		ow := max(0., min(pos.X+w, float64(area.Right()))-max(pos.X, float64(area.X)))
		oh := max(0., min(pos.Y+h, float64(area.Bottom()))-max(pos.Y, float64(area.Y)))
		if overlap := ow * oh; overlap > best || (overlap == best && d.Primary) {
			selected, best = d, overlap
		}
	}
	return selected
}

func primaryDisplay(displays []screen.Display) screen.Display {
	for _, d := range displays {
		if d.Primary && !d.WorkArea.IsEmpty() {
			return d
		}
	}
	for _, d := range displays {
		if !d.WorkArea.IsEmpty() {
			return d
		}
	}
	return screen.Display{}
}

func rectsOverlap(a, b ui.Rect) bool {
	return a.X < b.X+b.Width && a.X+a.Width > b.X && a.Y < b.Y+b.Height && a.Y+a.Height > b.Y
}

// PresetSize returns the authoritative logical dimensions for a desktop widget preset
// at the given UI density scale.
func PresetSize(preset widgetmodel.DesktopSizePreset, densityScale float32) ui.Size {
	if densityScale <= 0 || math.IsNaN(float64(densityScale)) || math.IsInf(float64(densityScale), 0) {
		densityScale = 1
	}
	pw, ph := preset.Dimensions()
	return ui.Size{
		Width:  float32(pw * float64(densityScale)),
		Height: float32(ph * float64(densityScale)),
	}
}

// ResolveFrame computes the exact preset-sized logical frame for a desktop widget.
// Saved positions clamp safely into their matched display work area (supporting negative
// virtual desktop origins and disconnected monitors); new widgets cascade from the top-right
// corner without overlapping existing desktop cards.
func ResolveFrame(pos *widgetmodel.DesktopPosition, preset widgetmodel.DesktopSizePreset, densityScale float32, existing []ui.Rect, displays []screen.Display) (ui.Rect, screen.Display) {
	if densityScale <= 0 || math.IsNaN(float64(densityScale)) || math.IsInf(float64(densityScale), 0) {
		densityScale = 1
	}
	size := PresetSize(preset, densityScale)
	w := float64(size.Width)
	h := float64(size.Height)

	if pos != nil && !math.IsNaN(pos.X) && !math.IsNaN(pos.Y) && !math.IsInf(pos.X, 0) && !math.IsInf(pos.Y, 0) {
		d := frameDisplay(*pos, w, h, displays)
		if d.WorkArea.IsEmpty() {
			return ui.Rect{X: float32(pos.X), Y: float32(pos.Y), Width: float32(w), Height: float32(h)}, d
		}
		return clampRect(pos.X, pos.Y, w, h, d.WorkArea), d
	}

	d := primaryDisplay(displays)
	if d.WorkArea.IsEmpty() {
		return ui.Rect{X: 40, Y: 40, Width: float32(w), Height: float32(h)}, d
	}
	area := d.WorkArea
	margin := float64(SnapScreenMargin * densityScale)
	gap := float64(SnapGap * densityScale)
	baseX := float64(area.Right()) - w - margin
	baseY := float64(area.Y) + margin

	for i := 0; i < 20; i++ {
		col := i / 5
		row := i % 5
		candX := baseX - float64(col)*(w+gap)
		candY := baseY + float64(row)*(h+gap)
		candidate := clampRect(candX, candY, w, h, area)
		collides := false
		for _, other := range existing {
			if rectsOverlap(candidate, other) {
				collides = true
				break
			}
		}
		if !collides {
			return candidate, d
		}
	}
	// Fallback cascade if the work area is crowded.
	offset := float64(len(existing)%6) * (gap * 2)
	return clampRect(baseX-offset, baseY+offset, w, h, area), d
}

func clampRect(x, y, w, h float64, area screen.Rect) ui.Rect {
	clampedW := min(w, float64(area.Width))
	clampedH := min(h, float64(area.Height))
	minX := float64(area.X)
	maxX := max(minX, float64(area.Right())-clampedW)
	minY := float64(area.Y)
	maxY := max(minY, float64(area.Bottom())-clampedH)
	return ui.Rect{
		X:      float32(max(minX, min(x, maxX))),
		Y:      float32(max(minY, min(y, maxY))),
		Width:  float32(clampedW),
		Height: float32(clampedH),
	}
}

// ClampMenuRect places a transient popup menu at anchor without clipping outside its display work area.
// When displayID is provided, it takes precedence over coordinate overlap so mixed-DPI monitors with
// overlapping logical ranges always keep the menu on the card's owning screen.
func ClampMenuRect(anchor ui.Point, displayID string, size ui.Size, displays []screen.Display) (ui.Rect, screen.Display) {
	d := frameDisplay(widgetmodel.DesktopPosition{X: float64(anchor.X), Y: float64(anchor.Y), DisplayID: displayID}, 1, 1, displays)
	if d.WorkArea.IsEmpty() {
		return ui.Rect{X: anchor.X, Y: anchor.Y, Width: size.Width, Height: size.Height}, d
	}
	return clampRect(float64(anchor.X), float64(anchor.Y), float64(size.Width), float64(size.Height), d.WorkArea), d
}
