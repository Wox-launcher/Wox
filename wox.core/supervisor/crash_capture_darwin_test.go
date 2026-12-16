//go:build darwin

package supervisor

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFindMacOSCrashReportForPID(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()

	other := filepath.Join(dir, "wox-2026-12-16-100000.ips")
	if err := os.WriteFile(other, []byte(`{"pid":111}`+"\n"+`{"pid":111}`), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "wox-2026-12-16-100001.ips")
	if err := os.WriteFile(target, []byte(`{"pid":222}`+"\n"+`{"pid":222}`), 0600); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(dir, "Safari-2026-12-16-100001.ips")
	if err := os.WriteFile(unrelated, []byte(`{"pid":222}`+"\n"+`{"pid":222}`), 0600); err != nil {
		t.Fatal(err)
	}

	if got := findMacOSCrashReportForPID(dir, 222, now.Add(-time.Minute)); got != target {
		t.Fatalf("findMacOSCrashReportForPID = %q, want %q", got, target)
	}
	if got := findMacOSCrashReportForPID(dir, 999, now.Add(-time.Minute)); got != "" {
		t.Fatalf("expected empty match for missing pid, got %q", got)
	}
}
