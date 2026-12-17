package bridge

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

// Register only under HKCU. Firefox requires a separate manifest because its
// allowlist contains add-on IDs rather than extension origins.
func updatePlatform(dataDir, exe string, enabled bool) ([]error, error) {
	var errs []error
	for _, family := range []string{"chromium", "firefox"} {
		dir := filepath.Join(dataDir, "native-messaging", family)
		firefox := family == "firefox"
		if err := writeManifest(dir, exe, firefox, enabled); err != nil {
			errs = append(errs, err)
			continue
		}
		vendors := []string{`Google\Chrome`, `Chromium`, `Microsoft\Edge`}
		if firefox {
			vendors = []string{"Mozilla"}
		}
		for _, vendor := range vendors {
			path := `Software\` + vendor + `\NativeMessagingHosts\` + Name
			if !enabled {
				err := registry.DeleteKey(registry.CURRENT_USER, path)
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					errs = append(errs, err)
				}
				continue
			}
			key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
			if err == nil {
				err = key.SetStringValue("", filepath.Join(dir, Name+".json"))
				key.Close()
			}
			errs = append(errs, err)
		}
	}
	return nil, errors.Join(errs...)
}

func inspectPlatform() RegistrationIssue {
	return RegistrationIssueNone
}
