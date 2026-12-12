package system

import (
	"runtime"
	"testing"
)

func TestLinuxDiagnosticEnvironmentUsesKnownLabels(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux desktop session detection")
	}
	for _, key := range []string{"XDG_SESSION_DESKTOP", "DESKTOP_SESSION", "GDMSESSION", "GNOME_DESKTOP_SESSION_ID", "DISPLAY", "WAYLAND_DISPLAY"} {
		t.Setenv(key, "")
	}
	t.Setenv("XDG_SESSION_TYPE", "x11")
	t.Setenv("XDG_CURRENT_DESKTOP", "/home/alice/private-session")
	if got := CurrentLinuxEnvironment(); got != (LinuxEnvironment{LinuxDesktopOther, LinuxDisplayX11}) {
		t.Fatalf("unknown desktop must collapse to other: %+v", got)
	}
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	t.Setenv("WAYLAND_DISPLAY", "/home/alice/private-socket")
	t.Setenv("XDG_CURRENT_DESKTOP", "Hyprland:/home/alice/private-session")
	if got := CurrentLinuxEnvironment(); got != (LinuxEnvironment{LinuxDesktopHyprland, LinuxDisplayWayland}) {
		t.Fatalf("expected only known labels for Hyprland: %+v", got)
	}
}
