package system

import (
	"testing"
	"wox/network"
	"wox/plugin"
	"wox/setting"
)

type indicatorStubHost struct{ plugin.Host }

func TestIndicatorOfflineSuspensionPolicy(t *testing.T) {
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(previous) })

	unsandboxed := &plugin.Instance{
		Host: indicatorStubHost{},
		Metadata: plugin.Metadata{
			Id:              "offline-indicator-nodejs",
			Name:            "OfflineNode",
			Runtime:         string(plugin.PLUGIN_RUNTIME_NODEJS),
			TriggerKeywords: []string{"offnode"},
		},
		Setting: &setting.PluginSetting{},
	}
	wasmPlugin := &plugin.Instance{
		Host: indicatorStubHost{},
		Metadata: plugin.Metadata{
			Id:              "offline-indicator-wasm",
			Name:            "OfflineWasm",
			Runtime:         string(plugin.PLUGIN_RUNTIME_WASM),
			TriggerKeywords: []string{"offwasm"},
		},
		Setting: &setting.PluginSetting{},
	}

	if !unsandboxed.IsOfflineSuspended() {
		t.Fatal("expected unsandboxed plugin to be suspended offline")
	}
	if wasmPlugin.IsOfflineSuspended() {
		t.Fatal("expected sandboxed WASM plugin to remain active offline")
	}
}
