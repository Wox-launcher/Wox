//go:build linux

package launcher

import (
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/gnomeshell"
)

// Hand the final clamped logical origin to Shell before mapping. Resizing a
// visible launcher must not pull a manually dragged window back to this point.
func (a *App) prepareLauncherPlacement() {
	if !util.IsLinuxWaylandSession() || !gnomeshell.Present() {
		return
	}
	bounds := a.requestedWindowBounds
	if bounds.Width <= 0 {
		return
	}
	// Shell moves the entire frame, including any embedded strip above the
	// launcher. Both coordinates are already in logical desktop units.
	frameY := roundLogicalCoordinate(bounds.Y) - a.window.ContentTopInset()
	if err := gnomeshell.Place(int32(roundLogicalCoordinate(bounds.X)), int32(frameY)); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "GNOME launcher placement failed: "+diagnostic.ErrorKind(err))
	}
}

// Save the content origin so changing decorations cannot shift the next show.
func (a *App) launcherDesktopOrigin() (int, int, bool) {
	if !util.IsLinuxWaylandSession() || !gnomeshell.Present() {
		return 0, 0, false
	}
	x, y, err := gnomeshell.Origin()
	if err != nil {
		return 0, 0, false
	}
	return int(x), int(y) + a.window.ContentTopInset(), true
}
