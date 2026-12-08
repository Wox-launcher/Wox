package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestRefreshSearchPathForPowerShell simulates a launcher that outlived its inherited PATH.
func TestRefreshSearchPathForPowerShell(t *testing.T) {
	stale := t.TempDir()
	t.Setenv("PATH", stale)
	t.Setenv("WOX_TEST_PROCESS_ONLY", "preserved")
	if err := RefreshSearchPath(); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH")
	if strings.Contains(path, stale) || path == "" {
		t.Fatal("expected the user environment to replace the stale PATH")
	}
	powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	output, err := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-Command",
		"[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false); [Console]::Write($env:WOX_TEST_PROCESS_ONLY + '|' + $env:Path)").Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != "preserved|"+path {
		t.Fatal("PowerShell did not inherit the refreshed PATH and process-local variable")
	}
}
