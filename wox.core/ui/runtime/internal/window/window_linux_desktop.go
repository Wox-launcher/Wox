//go:build linux

package window

/*
#include <stdint.h>
*/
import "C"

import (
	"os"
	"strings"

	"wox/util"
	"wox/util/diagnostic"
)

// linuxWindowPolicy describes desktop policy, not protocol availability. GTK still
// verifies the actual display and layer-shell support before creating a surface.
type linuxWindowPolicy struct {
	name                string
	layerShell          bool
	desktopLayerShell   bool
	layerNamespace      string
	preserveMoveFocus   bool
	fullscreenOnMonitor bool
}

// selectLinuxWindowPolicy keeps X11 independent of Wayland environment variables.
// The native display is authoritative, including GDK_BACKEND=x11 in a Wayland session.
func selectLinuxWindowPolicy(wayland bool) linuxWindowPolicy {
	if !wayland {
		return linuxX11WindowPolicy()
	}
	desktop := linuxWindowDesktop()
	switch {
	case util.IsCosmicDesktopSession():
		return linuxCosmicWindowPolicy()
	case isLinuxKDEWindowSession(desktop):
		return linuxKDEWindowPolicy()
	case isLinuxHyprlandWindowSession(desktop):
		return linuxHyprlandWindowPolicy()
	case isLinuxWlrootsWindowSession(desktop):
		return linuxWlrootsWindowPolicy()
	case util.IsGnomeDesktopSession():
		return linuxGnomeWindowPolicy()
	default:
		return linuxWindowPolicy{name: "wayland"}
	}
}

// woxGoLinuxPreserveMoveFocus enables activation tracking for compositor moves.
//
//export woxGoLinuxPreserveMoveFocus
func woxGoLinuxPreserveMoveFocus(wayland C.int32_t) C.int32_t {
	if selectLinuxWindowPolicy(wayland != 0).preserveMoveFocus {
		return 1
	}
	return 0
}

// woxGoLinuxWindowUsesLayerShell supplies the layer-shell policy used by GTK.
// Application windows are excluded by the native caller before this decision.
//
//export woxGoLinuxWindowUsesLayerShell
func woxGoLinuxWindowUsesLayerShell(wayland C.int32_t) C.int32_t {
	if selectLinuxWindowPolicy(wayland != 0).layerShell {
		return 1
	}
	return 0
}

// woxGoLinuxDesktopWindowUsesLayerShell reports whether pinned desktop windows use layer-shell.
//
//export woxGoLinuxDesktopWindowUsesLayerShell
func woxGoLinuxDesktopWindowUsesLayerShell(wayland C.int32_t) C.int32_t {
	if selectLinuxWindowPolicy(wayland != 0).desktopLayerShell {
		return 1
	}
	return 0
}

// woxGoLinuxLayerShellLoadFailed records the cached loader failure, not a compositor without layer-shell support.
//
//export woxGoLinuxLayerShellLoadFailed
func woxGoLinuxLayerShellLoadFailed(reason *C.char) {
	diagnostic.LayerShellLoadFailed.Store(true)
	util.GetLogger().Warn(util.NewTraceContext(), "failed to load libgtk-layer-shell.so.0, falling back to a regular GTK window: "+C.GoString(reason))
}

// woxGoLinuxWindowLayerNamespace returns a desktop role override; the native caller owns the string.
// A nil override keeps the app-id namespace used by compositor-specific window rules.
//
//export woxGoLinuxWindowLayerNamespace
func woxGoLinuxWindowLayerNamespace(wayland C.int32_t) *C.char {
	namespace := selectLinuxWindowPolicy(wayland != 0).layerNamespace
	if namespace == "" {
		return nil
	}
	return C.CString(namespace)
}

// linuxWindowDesktop preserves the native backend's first-nonempty lookup order.
// Desktop adapters retain legacy aliases such as plasmawayland and sway:wlroots.
func linuxWindowDesktop() string {
	for _, name := range []string{"XDG_CURRENT_DESKTOP", "XDG_SESSION_DESKTOP", "DESKTOP_SESSION"} {
		if desktop := os.Getenv(name); desktop != "" {
			return strings.ToLower(desktop)
		}
	}
	return ""
}
