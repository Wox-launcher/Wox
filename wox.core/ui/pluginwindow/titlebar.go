package pluginwindow

import (
	"errors"
	"runtime"
	"wox/plugin"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
	"wox/util/overlay"
	"wox/util/screen"
)

// syncTitleBar replaces the default strip for a docked header in an application window or focusable overlay.
func (s *session) syncTitleBar(tree *woxview.Tree) error {
	docked := (s.options.Presentation == plugin.WindowPresentationWindow || boolValue(s.options.Focusable, false)) && tree.TitleBar() != nil && !boolValue(s.options.HideChrome, false)
	if s.dockedTitle == docked {
		return nil
	}
	controls := ui.TitleBarControls{}
	if docked && boolValue(s.options.Closable, true) {
		controls = ui.TitleBarControls{Height: component.TitleBarHeight, Close: true, Minimize: s.options.Presentation == plugin.WindowPresentationWindow, Maximize: boolValue(s.options.Resizable, false)}
	}
	if runtime.GOOS == "darwin" {
		if err := s.window.SetTitleBarControls(controls); err != nil {
			return err
		}
	}
	s.dockedTitle = docked
	return nil
}

// caption gives the declarative header the current platform's caption insets and actions.
func (s *session) caption(width float32, theme component.ControlTheme) *woxview.WindowCaption {
	if !s.dockedTitle {
		return nil
	}
	frame := &woxview.WindowCaption{AlignLeading: runtime.GOOS != "darwin"}
	if boolValue(s.options.Movable, false) {
		frame.OnDrag = func() { _ = s.window.StartDragging() }
	}
	if boolValue(s.options.Resizable, false) {
		frame.OnZoom = s.toggleZoom
	}
	if !boolValue(s.options.Closable, true) {
		return frame
	}
	if runtime.GOOS == "darwin" {
		frame.LeadingInset = component.MacTitleBarControlsInset
	} else {
		frame.TrailingInset = component.TitleBarChromeWidth(runtime.GOOS, true, frame.OnZoom != nil)
		frame.Controls = component.WindowCloseChrome(component.WindowCloseChromeProps{ID: "plugin-window-close", Platform: runtime.GOOS, Width: width, Theme: theme, Active: true, Maximized: s.restoreBounds.Width > 0, OnMaximize: frame.OnZoom, OnMinimize: func() { _ = s.window.Minimize() }, OnClose: func() { _ = s.closeNative() }})
	}
	return frame
}

// toggleZoom resolves the current native display before applying logical work-area bounds.
func (s *session) toggleZoom() {
	if !s.dockedTitle || !boolValue(s.options.Resizable, false) {
		return
	}
	if s.restoreBounds.Width > 0 {
		// A manual resize can leave maximize mode before a plugin asks for its frame.
		_, _ = s.readBounds()
	}
	if s.restoreBounds.Width > 0 {
		if err := s.window.SetBoundsOnDisplay(s.restoreBounds, s.restoreDisplay); err == nil {
			s.restoreBounds = ui.Rect{}
		}
		return
	}
	_ = s.maximize()
}

// maximize remembers the normal frame on its original display before filling the work area.
func (s *session) maximize() error {
	current, err := s.window.Bounds()
	if err != nil {
		return err
	}
	displays, err := screen.ListDisplays()
	if err != nil {
		return err
	}
	if len(displays) == 0 {
		return errors.New("no display work area available")
	}
	display, err := s.window.BoundsDisplay(current, true, displays)
	if err != nil {
		return err
	}
	target := ui.Rect{}
	if display.ID != "" {
		r := display.WorkArea
		target = ui.Rect{X: float32(r.X), Y: float32(r.Y), Width: float32(r.Width), Height: float32(r.Height)}
	} else {
		target = overlay.WorkArea(overlay.WindowOptions{PreservePosition: true}, current)
	}
	if err := s.window.SetBoundsOnDisplay(target, display); err != nil {
		return err
	}
	s.restoreBounds, s.maximizedBounds, s.restoreDisplay = current, target, display
	s.absolutePlacement = true
	return nil
}
