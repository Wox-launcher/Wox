//go:build linux && cgo

package screen

import (
	"errors"
	"fmt"
	"wox/util/gnomeshell"
)

// Mutter and GTK use logical stage units even across mixed-scale monitors.
func getGnomeScreen(active bool) (Size, string, error) {
	x, y, w, h, err := gnomeshell.Monitor(active)
	if err != nil {
		return Size{}, "", err
	}
	size, err := gnomeMonitorSize(x, y, w, h)
	return size, fmt.Sprintf("source=gnome-shell active=%t", active), err
}

// Keep signed logical origins. Applying the monitor scale again would offset
// the launcher on mixed-DPI layouts.
func gnomeMonitorSize(x, y, w, h int32) (Size, error) {
	if w <= 0 || h <= 0 {
		return Size{}, errors.New("empty GNOME monitor")
	}
	return Size{X: int(x), Y: int(y), Width: int(w), Height: int(h)}, nil
}
