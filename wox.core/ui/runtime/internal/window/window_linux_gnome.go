//go:build linux

package window

// linuxGnomeWindowPolicy preserves ordinary GTK windows on Mutter rather than
// assuming that another compositor's layer-shell policy applies to GNOME.
func linuxGnomeWindowPolicy() linuxWindowPolicy {
	// Mutter removes keyboard focus during an interactive move while the
	// xdg_toplevel stays activated. The keyboard returns on release.
	return linuxWindowPolicy{name: "gnome", preserveMoveFocus: true, fullscreenOnMonitor: true}
}
