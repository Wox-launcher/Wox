package plugin

import (
	"context"
	"testing"
	"time"

	"wox/setting"
	"wox/util"
)

// Both write paths dispatch after commit and may race the end of the Settings RPC.
func TestSettingCallbacksOutliveSettingsRequest(t *testing.T) {
	_, api := openFSTestPlugin(t, "settings-notify", nil)
	type notification struct {
		ctx        context.Context
		key, value string
	}
	events := make(chan notification, 2)
	api.OnSettingChanged(t.Context(), func(ctx context.Context, key, value string) {
		events <- notification{ctx, key, value}
	})
	ctx, cancel := context.WithCancel(WithTrustedSettingWrite(util.WithSessionContext(t.Context(), "settings")))
	defer cancel()
	if result := api.SetSetting(ctx, SetSettingOption{Key: "roots", Value: "saved"}); !result.Success {
		t.Fatal(result.ErrMsg)
	}
	if result := api.SetSettings(ctx, SetSettingsOption{Items: []setting.PluginSettingEdit{{Key: "batch", Value: "changed"}}}); !result.Success {
		t.Fatal(result.ErrMsg)
	}
	cancel()
	pending := map[string]string{"roots": "saved", "batch": "changed"}
	for len(pending) > 0 {
		select {
		case event := <-events:
			if want, ok := pending[event.key]; !ok || want != event.value {
				t.Fatalf("unexpected notification %q = %q", event.key, event.value)
			}
			delete(pending, event.key)
			if event.ctx.Err() != nil || util.GetContextSessionId(event.ctx) != "settings" {
				t.Fatalf("lost callback lifetime or session: %v", event.ctx.Err())
			}
		case <-time.After(3 * time.Second):
			t.Fatal("missing setting change callback")
		}
	}
}
