//go:build linux

package window

import (
	"context"
	"wox/util/gnomeshell"
)

// Shell provides both foreground checks without an external command.
func hasGnomeWindowInfo() bool {
	return currentForegroundBackend() == linuxForegroundGnome && gnomeshell.Present()
}

func SupportsWaylandHotkeyExclusions() bool { return hasGnomeWindowInfo() }

// Shell may synthesize a window-specific ID for applications without a desktop file.
func queryGnomeForeground(ctx context.Context) (linuxForegroundApp, error) {
	w, err := gnomeshell.Foreground(ctx)
	if err != nil {
		return linuxForegroundApp{}, errLinuxForegroundUnavailable
	}
	if w.PID <= 0 || w.ID == "" {
		return linuxForegroundApp{}, errLinuxForegroundMissing
	}
	return linuxForegroundApp{Pid: int(w.PID), WindowID: w.ID, Title: w.Title, AppID: firstLinuxName(w.Class, w.AppID), AltID: w.AppID}, nil
}

func isGnomeActiveWindowFullscreen(ctx context.Context) bool {
	w, err := gnomeshell.Foreground(ctx)
	return err == nil && w.Fullscreen
}
