package plugin

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"wox/common/widget"
	"wox/setting/definition"

	"github.com/stretchr/testify/require"
)

// A late reply from the old configuration must never replace a downloaded card.
func TestHomepageWidgetSyncRevokesInFlightRequests(t *testing.T) {
	started := make(chan struct{})
	cancelled := make(chan struct{})
	provider := &testDesktopWidgetProvider{getSnapshots: func(ctx context.Context, opt widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
		req := opt.Instances[0]
		if req.Settings["symbol"] == "old" {
			close(started)
			<-ctx.Done()
			close(cancelled)
		}
		return widget.GetWidgetSnapshotsResult{Snapshots: []widget.Snapshot{{InstanceId: req.InstanceId, Stats: []widget.Metric{{Label: "symbol", Value: req.Settings["symbol"]}}}}}, nil
	}}
	m, s, inst := newDesktopWidgetTestHarness(t, provider)
	inst.Metadata.Widgets[0].SettingDefinitions = definition.PluginSettingDefinitions{
		{Type: definition.PluginSettingDefinitionTypeTextBox, Value: &definition.PluginSettingValueTextBox{Key: "symbol"}},
	}
	h := m.Widgets
	layout := func(symbol string) widget.Layout {
		return widget.Layout{Enabled: true, Instances: []widget.Instance{{Id: "a", PluginId: "stocks", WidgetId: "ticker", Width: 12, Settings: map[string]string{"symbol": symbol}}}}
	}
	require.NoError(t, s.HomepageWidgetLayout.SetLocal(layout("old")))
	changed := make(chan struct{}, 4)
	h.Observe(true, func() { changed <- struct{}{} })
	defer h.Observe(false, nil)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("first request did not start")
	}
	require.NoError(t, h.ApplySyncedHomepage(layout("new"), false, nil))
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("old request still active")
	}
	require.Empty(t, changed)
	h.NotifySyncedHomepage()
	require.Eventually(t, func() bool {
		snap := h.Layout().Instances[0].Snapshot
		return snap != nil && snap.Stats[0].Value == "new"
	}, 3*time.Second, time.Millisecond)
	require.NotEmpty(t, changed)
}

// Neither a stale queued upload nor a remote layout can override device-specific values.
func TestHomepageWidgetSettingsPolicy(t *testing.T) {
	m, _, inst := newDesktopWidgetTestHarness(t, &testDesktopWidgetProvider{})
	require.NoError(t, json.Unmarshal([]byte(`[
		{"Type":"textbox","Value":{"Key":"symbol"}},
		{"Type":"textbox","Value":{"Key":"device"},"IsPlatformSpecific":true}
	]`), &inst.Metadata.Widgets[0].SettingDefinitions))
	const raw = `{"Enabled":true,"Instances":[{"Id":"a","PluginId":"stocks","WidgetId":"ticker","Width":12,"Settings":{"symbol":"AAPL","device":"host","unrecognized":"local"},"Snapshot":{"Title":"cached"}}]}`
	value, err := m.Widgets.HomepageUpload(raw, nil)
	require.NoError(t, err)
	require.Contains(t, value, "AAPL")
	require.NotContains(t, value, "host")
	require.NotContains(t, value, "unrecognized")
	require.NotContains(t, value, "cached")
	blocked, err := m.Widgets.HomepageUpload(raw, map[string]struct{}{"stocks": {}})
	require.NoError(t, err)
	require.NotContains(t, blocked, "AAPL")
	layout, err := widget.DecodeHomepageConfig(raw)
	require.NoError(t, err)
	require.NoError(t, m.Widgets.ApplySyncedHomepage(layout, false, nil))
	require.Equal(t, map[string]string{"symbol": "AAPL"}, m.Widgets.Layout().Instances[0].Settings)
}
