//go:build linux

package screenshot

import "testing"

func TestLinuxGnomePortalCaptureConfigRestoresChosenMonitor(t *testing.T) {
	config := linuxGnomePortalCaptureConfig()
	if config.backend != "gnome-portal" || config.multiple || config.disableRestore || config.screenSpecificRestore {
		t.Fatalf("unexpected GNOME capture config: %+v", config)
	}
	if config.restoreTokenFile != linuxGnomePortalRestoreTokenFile || config.restoreTokenFile == linuxPortalRestoreTokenFile || config.restoreTokenFile == linuxHyprlandPortalRestoreTokenFile {
		t.Fatalf("GNOME must use its own restore token file, got %q", config.restoreTokenFile)
	}
	if config.initialLatestFrameFor != linuxGnomePortalChooserCloseDelay {
		t.Fatalf("initial latest frame duration = %s", config.initialLatestFrameFor)
	}
}
