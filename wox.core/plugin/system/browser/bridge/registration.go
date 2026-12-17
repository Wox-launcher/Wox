package bridge

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

type manifest struct {
	Name              string   `json:"name"`
	Description       string   `json:"description"`
	Path              string   `json:"path"`
	Type              string   `json:"type"`
	AllowedOrigins    []string `json:"allowed_origins,omitempty"`
	AllowedExtensions []string `json:"allowed_extensions,omitempty"`
}

// RegistrationIssue explains why automatic native messaging registration did not cover a browser.
type RegistrationIssue string

const (
	RegistrationIssueNone               RegistrationIssue = ""
	RegistrationIssueSandboxedOnly      RegistrationIssue = "sandboxed_only"
	RegistrationIssueSandboxedSkipped   RegistrationIssue = "sandboxed_skipped"
	RegistrationIssueNoSupportedBrowser RegistrationIssue = "no_supported_browser"
)

// UpdateRegistration refreshes absolute executable paths after Wox is moved or upgraded.
// It returns non-fatal per-browser warnings alongside any fatal error.
func UpdateRegistration(dataDir string, enabled bool) ([]error, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if runtime.GOOS == "linux" && filepath.IsAbs(os.Getenv("APPIMAGE")) {
		exe = os.Getenv("APPIMAGE")
	}
	return updatePlatform(dataDir, exe, enabled)
}

// InspectRegistration checks whether supported native browsers are present for automatic extension connection.
func InspectRegistration() RegistrationIssue {
	return inspectPlatform()
}

// writeManifest atomically publishes a complete browser-readable configuration.
func writeManifest(dir, exe string, firefox, enabled bool) error {
	target := filepath.Join(dir, Name+".json")
	if !enabled {
		return removeFile(target)
	}
	m := manifest{Name: Name, Description: "Wox browser integration", Path: exe, Type: "stdio"}
	if firefox {
		m.AllowedExtensions = []string{firefoxID}
	} else {
		m.AllowedOrigins = []string{chromeOrigin}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if previous, _ := os.ReadFile(target); bytes.Equal(previous, data) {
		return nil
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".wox-browser-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), target)
}

func removeFile(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
