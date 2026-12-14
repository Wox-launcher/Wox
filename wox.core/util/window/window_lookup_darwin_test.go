//go:build darwin && cgo

package window

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestDarwinWindowLookupCoversFocusedPanelsAndSheets verifies that copyWindowForId
// and activateWindowForManagement resolve focused panels and AXSheets absent from kAXWindowsAttribute.
func TestDarwinWindowLookupCoversFocusedPanelsAndSheets(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "window-lookup")
	command := exec.Command("clang", "testdata/window_lookup_darwin.m", "-framework", "Cocoa", "-framework", "ApplicationServices", "-framework", "ScriptingBridge", "-o", binary)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build native window lookup fixture: %v\n%s", err, output)
	}
	if output, err := exec.Command(binary).CombinedOutput(); err != nil {
		t.Fatalf("native window lookup: %v\n%s", err, output)
	}
}
