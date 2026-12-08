package pluginwindow

import (
	"errors"
	"math"

	"wox/plugin"
	ui "wox/ui/runtime"
	"wox/util/screen"
)

func validateBounds(b plugin.WindowBounds) error {
	if math.Abs(b.X) > math.MaxInt32 || math.Abs(b.Y) > math.MaxInt32 {
		return errors.New("window origin exceeds desktop coordinates")
	}
	return validateGeometry(b.Width, b.Height, plugin.WindowAnchorCenter, b.X, b.Y)
}

// frameDisplay honors a saved monitor identity before falling back to overlap in logical units.
// A disconnected monitor with no remaining overlap falls back to the primary work area.
func frameDisplay(b plugin.WindowBounds, displays []screen.Display) screen.Display {
	var selected screen.Display
	best := -1.0
	for _, d := range displays {
		area := d.WorkArea
		if area.IsEmpty() {
			continue
		}
		if d.ID != "" && b.DisplayID == d.ID {
			return d
		}
		w := max(0., min(b.X+b.Width, float64(area.Right()))-max(b.X, float64(area.X)))
		h := max(0., min(b.Y+b.Height, float64(area.Bottom()))-max(b.Y, float64(area.Y)))
		if overlap := w * h; overlap > best || overlap == best && d.Primary {
			selected, best = d, overlap
		}
	}
	return selected
}

func (s *session) readBounds() (*plugin.WindowBounds, error) {
	r, err := s.window.Bounds()
	if err != nil {
		return nil, err
	}
	if s.restoreBounds.Width > 0 && (math.Abs(float64(r.Width-s.maximizedBounds.Width)) > 1 || math.Abs(float64(r.Height-s.maximizedBounds.Height)) > 1) {
		s.restoreBounds = ui.Rect{}
	}
	b := &plugin.WindowBounds{X: float64(r.X), Y: float64(r.Y), Width: float64(r.Width), Height: float64(r.Height)}
	if displays, err := screen.ListDisplays(); err == nil {
		d, _ := s.window.BoundsDisplay(r, true, displays)
		if d.ID == "" {
			d = frameDisplay(*b, displays)
		}
		b.DisplayID = d.ID
	}
	return b, nil
}

// restorableBounds is present only while the native frame is maximized.
func (s *session) restorableBounds() *plugin.WindowBounds {
	r := s.restoreBounds
	if r.Width <= 0 {
		return nil
	}
	return &plugin.WindowBounds{X: float64(r.X), Y: float64(r.Y), Width: float64(r.Width), Height: float64(r.Height), DisplayID: s.restoreDisplay.ID}
}

func (s *session) GetBounds() (b, restore *plugin.WindowBounds, err error) {
	err = s.call(func() error {
		var readErr error
		b, readErr = s.readBounds()
		restore = s.restorableBounds()
		return readErr
	})
	return
}

// closeNative must snapshot geometry while the platform handle still exists.
func (s *session) closeNative() error {
	s.closingBounds, _ = s.readBounds()
	return s.managed.Close()
}

func (s *session) restoreFrame(b plugin.WindowBounds, minimum ui.Size) error {
	displays, err := screen.ListDisplays()
	if err != nil {
		return err
	}
	d := frameDisplay(b, displays)
	a := d.WorkArea
	if a.IsEmpty() {
		return errors.New("no display work area available")
	}
	r := clampFrame(b, a, minimum)
	if err = s.window.SetBoundsOnDisplay(r, d); err != nil {
		return err
	}
	s.absolutePlacement = true
	s.placement.Width, s.placement.Height = float64(r.Width), float64(r.Height)
	return nil
}

// clampFrame keeps a saved frame reachable after changes to monitor layout, scale or work area.
func clampFrame(b plugin.WindowBounds, a screen.Rect, minimum ui.Size) ui.Rect {
	w := min(float64(a.Width), max(b.Width, float64(minimum.Width)))
	h := min(float64(a.Height), max(b.Height, float64(minimum.Height)))
	return ui.Rect{
		X:     float32(max(float64(a.X), min(b.X, float64(a.Right())-w))),
		Y:     float32(max(float64(a.Y), min(b.Y, float64(a.Bottom())-h))),
		Width: float32(w), Height: float32(h),
	}
}
