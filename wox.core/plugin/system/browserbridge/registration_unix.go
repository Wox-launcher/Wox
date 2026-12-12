//go:build linux || darwin

package browserbridge

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// Each Chromium distribution has its own user configuration root. Firefox
// looks in the Mozilla directory even when profiles live elsewhere.
func updatePlatform(_, exe string, enabled bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	browsers := []string{"google-chrome", "chromium", "microsoft-edge", "BraveSoftware/Brave-Browser", "opera"}
	firefox := filepath.Join(home, ".mozilla/native-messaging-hosts")
	if runtime.GOOS == "darwin" {
		browsers = []string{"Google/Chrome", "Chromium", "Microsoft Edge", "BraveSoftware/Brave-Browser", "com.operasoftware.Opera"}
		firefox = filepath.Join(base, "Mozilla/NativeMessagingHosts")
	}
	var errs []error
	for _, browser := range browsers {
		errs = append(errs, writeManifest(filepath.Join(base, browser, "NativeMessagingHosts"), exe, false, enabled))
	}
	return errors.Join(append(errs, writeManifest(firefox, exe, true, enabled))...)
}
