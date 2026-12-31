package plugin

import (
	"context"
	"strings"
	"time"

	"wox/util"
	"wox/util/browser"
	"wox/util/gnomeshell"

	"github.com/godbus/dbus/v5"
)

// The Shell D-Bus API encodes extension states as doubles.
type gnomeExtensionState float64

const (
	gnomeExtensionInactive    gnomeExtensionState = 2
	gnomeExtensionInitialized gnomeExtensionState = 6
	gnomeExtensionUninstalled gnomeExtensionState = 99
)

const gnomeExtensionGuide = "https://github.com/Wox-launcher/Wox.Gnome.Extension#readme"

// Probe a read-only method. A socket alone may be stale, and Doctor must
// never request access to the user's clipboard to check connectivity.
func checkGnomeExtension(ctx context.Context) (DoctorCheckResult, bool) {
	if !util.IsLinuxWaylandSession() {
		return DoctorCheckResult{}, false
	}
	if gnomeshell.Present() {
		if _, _, _, _, err := gnomeshell.Monitor(false); err == nil {
			return gnomeExtensionResult("i18n:plugin_doctor_gnome_extension_connected", true), true
		}
	}

	// Ubuntu can report Unity. Ask the running Shell without starting any
	// services or recommending the extension on unsupported Shell versions.
	ctx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return DoctorCheckResult{}, false
	}
	defer conn.Close()
	const extensions = "org.gnome.Shell.Extensions"
	shell := conn.Object("org.gnome.Shell", "/org/gnome/Shell")
	var version dbus.Variant
	if err := shell.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart, extensions, "ShellVersion").Store(&version); err != nil {
		return DoctorCheckResult{}, false
	}
	value, _ := version.Value().(string)
	major, _, _ := strings.Cut(value, ".")
	if major != "50" && major != "51" {
		return DoctorCheckResult{}, false
	}

	var info map[string]dbus.Variant
	if err := shell.CallWithContext(ctx, extensions+".GetExtensionInfo", dbus.FlagNoAutoStart, "wox@woxlauncher.com").Store(&info); err != nil {
		return DoctorCheckResult{}, false
	}
	return gnomeExtensionRecommendation(info), true
}

// Shell returns an empty dictionary for an unknown UUID. An active older
// extension can still suppress animations without providing the Wox bridge.
func gnomeExtensionRecommendation(info map[string]dbus.Variant) DoctorCheckResult {
	state, _ := info["state"].Value().(float64)
	if len(info) == 0 {
		state = float64(gnomeExtensionUninstalled)
	}
	switch gnomeExtensionState(state) {
	case gnomeExtensionUninstalled:
		return gnomeExtensionResult("i18n:plugin_doctor_gnome_extension_install", false)
	case gnomeExtensionInactive, gnomeExtensionInitialized:
		return gnomeExtensionResult("i18n:plugin_doctor_gnome_extension_enable", false)
	default:
		return gnomeExtensionResult("i18n:plugin_doctor_gnome_extension_unavailable", false)
	}
}

// Optional recommendations use Doctor's star without a launcher warning.
func gnomeExtensionResult(description string, connected bool) DoctorCheckResult {
	result := DoctorCheckResult{
		Name:                   "i18n:plugin_doctor_gnome_extension",
		Type:                   DoctorCheckGnomeExtension,
		Passed:                 true,
		Description:            description,
		ActionName:             "i18n:plugin_doctor_gnome_extension_guide",
		PreventHideAfterAction: true,
		Action: func(context.Context, ActionContext) {
			_ = browser.OpenURL(gnomeExtensionGuide, "")
		},
	}
	if !connected {
		result.Severity = DoctorCheckSeverityWarning
	}
	return result
}
