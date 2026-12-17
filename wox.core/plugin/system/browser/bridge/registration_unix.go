//go:build linux || darwin

package bridge

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

type unixBrowserTarget struct {
	manifestDir string
	detectDirs  []string
	firefox     bool
}

func unixBrowserTargets(home, base, goos string) []unixBrowserTarget {
	if goos == "darwin" {
		return []unixBrowserTarget{
			{
				manifestDir: filepath.Join(base, "Google/Chrome/NativeMessagingHosts"),
				detectDirs:  []string{filepath.Join(base, "Google/Chrome")},
			},
			{
				manifestDir: filepath.Join(base, "Chromium/NativeMessagingHosts"),
				detectDirs:  []string{filepath.Join(base, "Chromium")},
			},
			{
				manifestDir: filepath.Join(base, "Microsoft Edge/NativeMessagingHosts"),
				detectDirs:  []string{filepath.Join(base, "Microsoft Edge")},
			},
			{
				manifestDir: filepath.Join(base, "BraveSoftware/Brave-Browser/NativeMessagingHosts"),
				detectDirs:  []string{filepath.Join(base, "BraveSoftware/Brave-Browser")},
			},
			{
				manifestDir: filepath.Join(base, "com.operasoftware.Opera/NativeMessagingHosts"),
				detectDirs:  []string{filepath.Join(base, "com.operasoftware.Opera")},
			},
			// On macOS Firefox profiles live in Firefox while native messaging manifests live in Mozilla/NativeMessagingHosts.
			{
				manifestDir: filepath.Join(base, "Mozilla/NativeMessagingHosts"),
				detectDirs:  []string{filepath.Join(base, "Firefox"), filepath.Join(base, "Mozilla")},
				firefox:     true,
			},
		}
	}

	return []unixBrowserTarget{
		{
			manifestDir: filepath.Join(base, "google-chrome/NativeMessagingHosts"),
			detectDirs:  []string{filepath.Join(base, "google-chrome")},
		},
		{
			manifestDir: filepath.Join(base, "chromium/NativeMessagingHosts"),
			detectDirs:  []string{filepath.Join(base, "chromium")},
		},
		{
			manifestDir: filepath.Join(base, "microsoft-edge/NativeMessagingHosts"),
			detectDirs:  []string{filepath.Join(base, "microsoft-edge")},
		},
		{
			manifestDir: filepath.Join(base, "BraveSoftware/Brave-Browser/NativeMessagingHosts"),
			detectDirs:  []string{filepath.Join(base, "BraveSoftware/Brave-Browser")},
		},
		{
			manifestDir: filepath.Join(base, "opera/NativeMessagingHosts"),
			detectDirs:  []string{filepath.Join(base, "opera")},
		},
		{
			manifestDir: filepath.Join(home, ".mozilla/native-messaging-hosts"),
			detectDirs:  []string{filepath.Join(home, ".mozilla")},
			firefox:     true,
		},
	}
}

func anyDirExists(dirs []string) (bool, error) {
	var firstErr error
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err == nil {
			if info.IsDir() {
				return true, nil
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return false, firstErr
}

// Each Chromium distribution has its own user configuration root. Firefox
// looks in the Mozilla directory even when profiles live elsewhere.
func updatePlatform(_, exe string, enabled bool) ([]error, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	targets := unixBrowserTargets(home, base, runtime.GOOS)

	if !enabled {
		var warnings []error
		var errs []error
		for _, target := range targets {
			if err := writeManifest(target.manifestDir, exe, target.firefox, false); err != nil {
				if errors.Is(err, os.ErrPermission) {
					warnings = append(warnings, err)
				} else {
					errs = append(errs, err)
				}
			}
		}
		return warnings, errors.Join(errs...)
	}

	registered := 0
	var errs []error
	for _, target := range targets {
		exists, err := anyDirExists(target.detectDirs)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !exists {
			continue
		}
		if err := writeManifest(target.manifestDir, exe, target.firefox, true); err != nil {
			errs = append(errs, err)
			continue
		}
		registered++
	}
	if registered == 0 && len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return errs, nil
}
