package launcher

import (
	"testing"

	"wox/common/icons"
	woxplugin "wox/plugin"
)

func TestRuntimeSettingsUsesDedicatedWasmIcon(t *testing.T) {
	want := fromCoreImage(icons.MustGet(icons.RuntimeWasm))
	if got := runtimeIconSource(string(woxplugin.PLUGIN_RUNTIME_WASM)); got != want {
		t.Fatal("WASM runtime settings must use the WASM catalog icon")
	}
	if got := pluginMetadataIconSource("wasm"); got != want {
		t.Fatal("WASM plugin metadata must use the same catalog icon")
	}
}

func TestRuntimeStatusRefreshableOnlyForMissingPythonAndNode(t *testing.T) {
	cases := []struct {
		runtime    string
		statusCode woxplugin.RuntimeHostStatusCode
		want       bool
	}{
		{runtime: "PYTHON", statusCode: "executable_missing", want: true},
		{runtime: "NODEJS", statusCode: "unsupported_version", want: true},
		{runtime: "PYTHON", statusCode: "start_failed", want: true},
		{runtime: "PYTHON", statusCode: "running", want: false},
		{runtime: "SCRIPT", statusCode: "executable_missing", want: false},
	}
	for _, testCase := range cases {
		got := runtimeStatusRefreshable(runtimeStatus{Runtime: testCase.runtime, StatusCode: testCase.statusCode})
		if got != testCase.want {
			t.Fatalf("runtimeStatusRefreshable(%s, %s) = %v, want %v", testCase.runtime, testCase.statusCode, got, testCase.want)
		}
	}
}

// Keep keyboard traversal in the same order as the corresponding host rows.
func TestRuntimeExecutablePathOrder(t *testing.T) {
	items := settingItems("runtime", settingsData{CustomNodejsPath: "node", CustomPythonPath: "python"})
	if len(items) != 2 || items[0].key != "CustomNodejsPath" || items[0].value != "node" || items[1].key != "CustomPythonPath" || items[1].value != "python" {
		t.Fatalf("unexpected runtime path editors: %+v", items)
	}
}
