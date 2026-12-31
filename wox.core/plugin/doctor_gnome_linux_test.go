package plugin

import (
	"context"
	"testing"

	"github.com/godbus/dbus/v5"
)

// Missing or inactive optional components must not produce a toolbar warning.
func TestDoctorGnomeExtensionRecommendations(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state float64
		key   string
	}{
		{"missing", 0, "install"},
		{"removed", 99, "install"},
		{"inactive", 2, "enable"},
		{"initialized", 6, "enable"},
		{"animation only", 1, "unavailable"},
		{"error", 3, "unavailable"},
		{"outdated", 4, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := map[string]dbus.Variant{}
			if tc.state != 0 {
				info["state"] = dbus.MakeVariant(tc.state)
			}
			got := gnomeExtensionRecommendation(info)
			if got.Type != DoctorCheckGnomeExtension || got.Description != "i18n:plugin_doctor_gnome_extension_"+tc.key ||
				got.Action == nil || got.ActionName != "i18n:plugin_doctor_gnome_extension_guide" || !got.PreventHideAfterAction ||
				!got.Passed || got.Severity != DoctorCheckSeverityWarning {
				t.Fatalf("unexpected recommendation: %+v", got)
			}
			if _, ok := doctorToolbarMessage([]DoctorCheckResult{got}, "doctor"); ok {
				t.Fatal("optional extension raised a toolbar warning")
			}
		})
	}
}

func TestDoctorGnomeExtensionSkipsX11(t *testing.T) {
	t.Setenv("XDG_SESSION_TYPE", "x11")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	if _, ok := checkGnomeExtension(context.Background()); ok {
		t.Fatal("recommended the Wayland extension on X11")
	}
}
