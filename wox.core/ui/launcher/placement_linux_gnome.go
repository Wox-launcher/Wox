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
	if err := gnomeshell.Place(int32(roundLogicalCoordinate(bounds.X)), int32(roundLogicalCoordinate(bounds.Y))); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "GNOME launcher placement failed: "+diagnostic.ErrorKind(err))
	}
}

func launcherDesktopOrigin() (int, int, bool) {
	if !util.IsLinuxWaylandSession() || !gnomeshell.Present() {
		return 0, 0, false
	}
	x, y, err := gnomeshell.Origin()
	return int(x), int(y), err == nil
}
