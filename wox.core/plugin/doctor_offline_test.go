package plugin

import (
	"context"
	"testing"
	"wox/i18n"
	"wox/network"
	"wox/updater"
)

func TestDoctorCheckWoxVersionOffline(t *testing.T) {
	if updater.ManagedUpdateCommand() != "" {
		t.Skip("managed update build returns package-manager instructions")
	}
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(previous) })

	ctx := context.Background()
	res := checkWoxVersion(ctx)
	if !res.Passed || res.Severity != DoctorCheckSeverityWarning {
		t.Fatalf("offline checkWoxVersion = %+v, want passed warning", res)
	}
	if res.Description != i18n.GetI18nManager().TranslateWox(ctx, "ui_offline_paused") {
		t.Fatalf("offline checkWoxVersion description = %q, want ui_offline_paused", res.Description)
	}
	if res.ActionName != "i18n:ui_offline_open_settings" {
		t.Fatalf("offline checkWoxVersion action = %q, want i18n:ui_offline_open_settings", res.ActionName)
	}
}
