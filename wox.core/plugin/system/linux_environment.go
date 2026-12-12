package system

import (
	"os"
	"strings"

	"wox/util"
)

type LinuxDesktop string

const (
	LinuxDesktopOther    LinuxDesktop = "other"
	LinuxDesktopGNOME    LinuxDesktop = "GNOME"
	LinuxDesktopKDE      LinuxDesktop = "KDE"
	LinuxDesktopHyprland LinuxDesktop = "Hyprland"
	LinuxDesktopCOSMIC   LinuxDesktop = "COSMIC"
)

type LinuxDisplayProtocol string

const (
	LinuxDisplayOther   LinuxDisplayProtocol = "other"
	LinuxDisplayWayland LinuxDisplayProtocol = "wayland"
	LinuxDisplayX11     LinuxDisplayProtocol = "x11"
)

type LinuxEnvironment struct {
	Desktop         LinuxDesktop         `json:"desktop"`
	DisplayProtocol LinuxDisplayProtocol `json:"displayProtocol"`
}

// CurrentLinuxEnvironment projects session hints onto public labels for shareable diagnostics.
func CurrentLinuxEnvironment() LinuxEnvironment {
	environment := LinuxEnvironment{Desktop: LinuxDesktopOther, DisplayProtocol: LinuxDisplayOther}
	switch {
	case util.IsLinuxWaylandSession():
		environment.DisplayProtocol = LinuxDisplayWayland
	case strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "x11") || os.Getenv("DISPLAY") != "":
		environment.DisplayProtocol = LinuxDisplayX11
	}
	switch {
	case util.IsHyprlandSession():
		environment.Desktop = LinuxDesktopHyprland
	case util.IsKDEDesktopSession():
		environment.Desktop = LinuxDesktopKDE
	case util.IsCosmicDesktopSession():
		environment.Desktop = LinuxDesktopCOSMIC
	case util.IsGnomeDesktopSession():
		environment.Desktop = LinuxDesktopGNOME
	}
	return environment
}

func (protocol LinuxDisplayProtocol) Label() string {
	switch protocol {
	case LinuxDisplayWayland:
		return "Wayland"
	case LinuxDisplayX11:
		return "X11 (Xorg)"
	default:
		return string(LinuxDisplayOther)
	}
}
