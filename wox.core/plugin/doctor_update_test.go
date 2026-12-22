package plugin

import (
	"context"
	"errors"
	"testing"
	"wox/updater"
)

func TestDoctorCheckResultForUpdateInfoManifestFetchErrorIsToolbarNonBlocking(t *testing.T) {
	ctx := context.Background()
	res := doctorCheckResultForUpdateInfo(ctx, updater.UpdateInfo{
		Status:              updater.UpdateStatusError,
		UpdateError:         errors.New("failed to download version manifest file: i/o timeout"),
		ManifestFetchFailed: true,
	})
	if !res.Passed {
		t.Fatalf("manifest fetch error should pass for toolbar suppression, got %+v", res)
	}
	if res.Severity != DoctorCheckSeverityWarning {
		t.Fatalf("manifest fetch error severity = %q, want %q", res.Severity, DoctorCheckSeverityWarning)
	}
	if res.Description != "failed to download version manifest file: i/o timeout" {
		t.Fatalf("unexpected description: %q", res.Description)
	}
	if res.ActionName == "" {
		t.Fatal("expected non-empty ActionName to open update query")
	}
	if _, ok := doctorToolbarMessage([]DoctorCheckResult{res}, "doctor"); ok {
		t.Fatal("manifest fetch warning must not produce a blocking toolbar message")
	}
}

func TestDoctorCheckResultForUpdateInfoDownloadErrorSurfacesToolbarWarning(t *testing.T) {
	ctx := context.Background()
	res := doctorCheckResultForUpdateInfo(ctx, updater.UpdateInfo{
		Status:      updater.UpdateStatusError,
		UpdateError: errors.New("checksum verification failed"),
	})
	if res.Passed {
		t.Fatalf("download/checksum error should fail Doctor check, got %+v", res)
	}
	if res.ActionName == "" {
		t.Fatal("expected non-empty ActionName to open update query")
	}
	msg, ok := doctorToolbarMessage([]DoctorCheckResult{res}, "doctor")
	if !ok {
		t.Fatal("expected download/checksum error to produce a toolbar message")
	}
	if msg.Title != "checksum verification failed" {
		t.Fatalf("unexpected toolbar title: %q", msg.Title)
	}
}
