//go:build linux

package screenshot

import (
	"time"
	"wox/util"
)

const linuxGnomePortalChooserCloseDelay = 500 * time.Millisecond
const linuxGnomePortalRestoreTokenFile = "screenshot-portal-restore-token-gnome"

func init() {
	registerLinuxWaylandCaptureBackend(linuxWaylandCaptureBackend{
		name:     "gnome-portal",
		priority: 100,
		matches:  util.IsGnomeWayland,
		open:     newLinuxGnomeDesktopCapture,
	})
}

// newLinuxGnomeDesktopCapture uses the monitor the user chose in the Portal.
// The chooser can outlive the Start response, so allow it to disappear before accepting a frame.
func newLinuxGnomeDesktopCapture() (linuxDesktopCapture, error) {
	return newLinuxPortalDesktopCapture(linuxGnomePortalCaptureConfig())
}

func linuxGnomePortalCaptureConfig() linuxPortalCaptureConfig {
	return linuxPortalCaptureConfig{
		backend:               "gnome-portal",
		multiple:              false,
		cursorMode:            1,
		initialLatestFrameFor: linuxGnomePortalChooserCloseDelay,
		restoreTokenFile:      linuxGnomePortalRestoreTokenFile,
	}
}
