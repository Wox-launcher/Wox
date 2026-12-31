//go:build linux && cgo

package screen

import (
	"fmt"
	"wox/util"
	"wox/util/gnomeshell"
)

// getWaylandScreen selects compositor-owned geometry before the stable GTK fallback.
func getWaylandScreen(active bool) (Size, string, error) {
	switch {
	case util.IsKDEDesktopSession():
		return getKDEMouseScreen()
	case isHyprlandSession():
		return getHyprlandMouseScreen()
	case util.IsGnomeDesktopSession() || gnomeshell.Present():
		return getGnomeScreen(active)
	default:
		return Size{}, "", fmt.Errorf("wayland-no-global-pointer")
	}
}
