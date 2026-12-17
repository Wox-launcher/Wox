//go:build linux || darwin

package bridge

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func testBrowserPaths(t *testing.T, root string) (chromeDir, edgeDir, firefoxDetectDir, firefoxManifestDir string) {
	t.Helper()
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(config, "Google/Chrome"),
			filepath.Join(config, "Microsoft Edge"),
			filepath.Join(config, "Firefox"),
			filepath.Join(config, "Mozilla/NativeMessagingHosts")
	}
	return filepath.Join(config, "google-chrome"),
		filepath.Join(config, "microsoft-edge"),
		filepath.Join(root, ".mozilla"),
		filepath.Join(root, ".mozilla/native-messaging-hosts")
}

func TestUpdatePlatformSkipsAbsentBrowsers(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))

	chromeDir, edgeDir, firefoxDetectDir, firefoxManifestDir := testBrowserPaths(t, root)
	if err := os.MkdirAll(chromeDir, 0700); err != nil {
		t.Fatal(err)
	}

	warnings, err := UpdateRegistration(root, true)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("unexpected result: warnings=%v err=%v", warnings, err)
	}
	if _, err := os.Stat(filepath.Join(chromeDir, "NativeMessagingHosts", Name+".json")); err != nil {
		t.Fatalf("chrome manifest missing: %v", err)
	}
	if _, err := os.Stat(edgeDir); !os.IsNotExist(err) {
		t.Fatalf("absent edge dir should not be created: %v", err)
	}
	if _, err := os.Stat(firefoxManifestDir); !os.IsNotExist(err) {
		t.Fatalf("absent firefox manifest dir should not be created: %v", err)
	}

	if err := os.MkdirAll(firefoxDetectDir, 0700); err != nil {
		t.Fatal(err)
	}
	warnings, err = UpdateRegistration(root, true)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("unexpected result with firefox: warnings=%v err=%v", warnings, err)
	}
	if _, err := os.Stat(filepath.Join(firefoxManifestDir, Name+".json")); err != nil {
		t.Fatalf("firefox manifest missing: %v", err)
	}
}

func TestUpdatePlatformToleratesPartialFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores chmod 0500")
	}

	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))

	chromeDir, edgeDir, _, _ := testBrowserPaths(t, root)
	if err := os.MkdirAll(chromeDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(edgeDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(edgeDir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(edgeDir, 0700)
	})

	warnings, err := UpdateRegistration(root, true)
	if err != nil {
		t.Fatalf("expected nil fatal error when chrome succeeds, got: %v", err)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected 1 warning for edge, got %d: %v", len(warnings), warnings)
	}
	chromeManifest := filepath.Join(chromeDir, "NativeMessagingHosts", Name+".json")
	if _, err := os.Stat(chromeManifest); err != nil {
		t.Fatalf("chrome manifest missing: %v", err)
	}

	warnings, err = UpdateRegistration(root, false)
	if err != nil {
		t.Fatalf("expected nil error on unregister, got: %v (warnings=%v)", err, warnings)
	}
	if _, err := os.Stat(chromeManifest); !os.IsNotExist(err) {
		t.Fatalf("chrome manifest should be removed: %v", err)
	}
}

func TestUpdatePlatformFailsWhenAllDetectedBrowsersFail(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores chmod 0500")
	}

	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))

	_, edgeDir, _, _ := testBrowserPaths(t, root)
	if err := os.MkdirAll(edgeDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(edgeDir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(edgeDir, 0700)
	})

	if _, err := UpdateRegistration(root, true); err == nil {
		t.Fatal("expected error when all detected browsers fail")
	}
}

func TestInspectRegistration(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))

	if got := InspectRegistration(); got != RegistrationIssueNoSupportedBrowser {
		t.Fatalf("empty env issue = %q, want %q", got, RegistrationIssueNoSupportedBrowser)
	}

	chromeDir, _, _, _ := testBrowserPaths(t, root)
	if runtime.GOOS == "linux" {
		flatpakChrome := filepath.Join(root, ".var/app/com.google.Chrome/config/google-chrome")
		if err := os.MkdirAll(flatpakChrome, 0700); err != nil {
			t.Fatal(err)
		}
		if got := InspectRegistration(); got != RegistrationIssueSandboxedOnly {
			t.Fatalf("flatpak-only issue = %q, want %q", got, RegistrationIssueSandboxedOnly)
		}

		if err := os.MkdirAll(chromeDir, 0700); err != nil {
			t.Fatal(err)
		}
		if got := InspectRegistration(); got != RegistrationIssueSandboxedSkipped {
			t.Fatalf("native+flatpak issue = %q, want %q", got, RegistrationIssueSandboxedSkipped)
		}

		if err := os.RemoveAll(filepath.Join(root, ".var")); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.MkdirAll(chromeDir, 0700); err != nil {
			t.Fatal(err)
		}
	}

	if got := InspectRegistration(); got != RegistrationIssueNone {
		t.Fatalf("native-only issue = %q, want %q", got, RegistrationIssueNone)
	}
}
