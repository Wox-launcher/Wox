//go:build linux

package paste

import (
	"context"
	"strings"
	"wox/util/keyboard"
	"wox/util/window"
)

// pasteToKDEWindow waits for the compositor's virtual keyboard before restoring focus.
func pasteToKDEWindow(ctx context.Context, pid int, focus func() error) error {
	shift := kdePasteUsesShift(window.GetProcessIdentity(pid))
	return keyboard.SimulateKDEPasteAfterFocus(ctx, shift, focus)
}

func kdePasteUsesShift(identity string) bool {
	switch strings.TrimSuffix(strings.ToLower(identity), ".desktop") {
	case "org.kde.konsole", "konsole", "org.gnome.console", "kgx":
		return true
	default:
		return false
	}
}
