package system

import (
	"context"
	"testing"
	"wox/network"
	"wox/updater"
)

func TestUpdatePluginOfflineActions(t *testing.T) {
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(previous) })

	p := &UpdatePlugin{}
	ctx := context.Background()

	actions := p.buildActions(ctx, updater.UpdateInfo{CurrentVersion: "2.0.0", DownloadUrl: "https://example.com/wox.dmg"}, false, "stable", nil)
	if len(actions) != 1 || actions[0].Name != "i18n:ui_offline_open_settings" || !actions[0].IsDefault {
		t.Fatalf("offline actions without ready update = %+v", actions)
	}

	readyActions := p.buildActions(ctx, updater.UpdateInfo{
		CurrentVersion: "2.0.0",
		Status:         updater.UpdateStatusReady,
		DownloadedPath: "/tmp/wox.dmg",
	}, true, "stable", nil)
	if len(readyActions) != 2 || readyActions[0].Name != "i18n:plugin_update_action_apply" || !readyActions[0].IsDefault || readyActions[1].Name != "i18n:ui_offline_open_settings" {
		t.Fatalf("offline actions with ready update = %+v", readyActions)
	}
}
