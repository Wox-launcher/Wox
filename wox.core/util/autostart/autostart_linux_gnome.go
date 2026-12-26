//go:build linux

package autostart

import "strings"

func gnomeAutostartDisabled(fields map[string]string) bool {
	return strings.EqualFold(fields["X-GNOME-Autostart-enabled"], "false")
}
