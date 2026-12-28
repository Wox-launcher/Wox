//go:build darwin

package window

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// AppKit needs the process main thread. Opt in to showing real nonactivating
// panels so the regular unit suite can still run without a desktop session.
func TestDarwinHideAttachedPanels(t *testing.T) {
	if os.Getenv("WOX_TEST_NATIVE_PANELS") != "1" {
		t.Skip("set WOX_TEST_NATIVE_PANELS=1 to check macOS window visibility during hide")
	}
	binary := filepath.Join(t.TempDir(), "attached-panels")
	cmd := exec.Command("clang", "-fblocks", "-framework", "Cocoa", "-framework", "QuartzCore",
		"testdata/window_visibility_darwin.m", "window_visibility_darwin.m", "-o", binary)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build native panel test: %v\n%s", err, output)
	}
	if output, err := exec.Command(binary).CombinedOutput(); err != nil {
		t.Fatalf("native panel hide: %v\n%s", err, output)
	}
}
