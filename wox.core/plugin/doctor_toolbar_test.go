package plugin

import (
	"testing"

	"wox/common"
)

// TestDoctorToolbarMessage skips ignored or passing checks and keeps Doctor's action.
func TestDoctorToolbarMessage(t *testing.T) {
	checks := []DoctorCheckResult{
		{Ignored: true, Description: "Ignored"},
		{Passed: true, Severity: DoctorCheckSeverityWarning, Description: "Passed"},
		{Type: DoctorCheckAccessibility, Description: "Permission required"},
		{Type: DoctorCheckLinuxInputGroup, Description: "Keyboard group required"},
	}
	if _, ok := doctorToolbarMessage(checks[:2], "diagnostics"); ok {
		t.Fatal("ignored or passing checks produced a message")
	}
	got, ok := doctorToolbarMessage(checks, "diagnostics")
	if !ok || got.Title != "Permission required" || !got.EmptyQueryFallback || got.DisplaySeconds != 0 ||
		got.Priority != common.SystemToolbarPriorityFallback || got.Icon.IsEmpty() || len(got.Actions) != 1 {
		t.Fatalf("unexpected Doctor toolbar message: %+v", got)
	}
	if action := got.Actions[0]; action.QueryText != "diagnostics " {
		t.Fatalf("unexpected Doctor toolbar action: %+v", action)
	}
	checks[2].Ignored = true
	if next, ok := doctorToolbarMessage(checks, "diagnostics"); !ok || next.Title != "Keyboard group required" {
		t.Fatalf("ignoring one failure should reveal the next warning: %+v", next)
	}
	checks[3].Ignored = true
	if next, ok := doctorToolbarMessage(checks, "diagnostics"); ok {
		t.Fatalf("ignoring the last failure should clear the warning: %+v", next)
	}
}
