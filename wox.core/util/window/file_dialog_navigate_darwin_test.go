//go:build darwin && cgo

package window

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// TestDarwinFileDialogNavigationStateMachine exercises Go-to-Folder polling,
// write/readback verification, Return retry, Escape cleanup, and focus-loss aborts.
func TestDarwinFileDialogNavigationStateMachine(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "file-dialog-navigate")
	command := exec.Command("clang", "testdata/file_dialog_navigate_darwin.m", "-framework", "Cocoa", "-framework", "ApplicationServices", "-framework", "ScriptingBridge", "-o", binary)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build native file dialog navigate fixture: %v\n%s", err, output)
	}
	if output, err := exec.Command(binary).CombinedOutput(); err != nil {
		t.Fatalf("native file dialog navigate state machine: %v\n%s", err, output)
	}
}
