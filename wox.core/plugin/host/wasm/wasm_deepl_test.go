package wasm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"wox/plugin"
	"wox/util/selection"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deeplBridgeAPI replaces the network, clipboard and result UI so the plugin can run offline.
type deeplBridgeAPI struct {
	*plugin.APIImpl
	inst     *plugin.Instance
	t        *testing.T
	mu       sync.Mutex
	settings map[string]string
	requests []plugin.HttpFetchOption
	previews []string
	actions  [][]plugin.QueryResultAction
	copied   []string
}

func (a *deeplBridgeAPI) GetTranslation(_ context.Context, key string) string { return key }
func (a *deeplBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}
func (a *deeplBridgeAPI) GetSetting(_ context.Context, key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings[key]
}
func (a *deeplBridgeAPI) Copy(_ context.Context, params plugin.CopyParams) {
	if !a.inst.HasCapability(plugin.PluginCapabilityClipboardWrite) {
		return
	}
	a.mu.Lock()
	a.copied = append(a.copied, params.Text)
	a.mu.Unlock()
}
func (a *deeplBridgeAPI) HttpFetch(_ context.Context, option plugin.HttpFetchOption) plugin.HttpFetchResult {
	a.mu.Lock()
	a.requests = append(a.requests, option)
	a.mu.Unlock()
	var body struct {
		Target string `json:"target_lang"`
	}
	_ = json.Unmarshal([]byte(option.Body), &body)
	translations := map[string]string{"ZH": "你好世界", "EN-US": "Hello world", "JA": "こんにちは世界"}
	payload, _ := json.Marshal(map[string]any{"translations": []map[string]string{
		{"detected_source_language": "EN", "text": translations[body.Target]},
	}})
	return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: string(payload)}
}
func (a *deeplBridgeAPI) UpdateResult(_ context.Context, result plugin.UpdatableResult) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if result.Preview != nil {
		a.previews = append(a.previews, result.Preview.PreviewData)
	}
	if result.Actions != nil {
		a.actions = append(a.actions, *result.Actions)
	}
	return true
}

func (a *deeplBridgeAPI) reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.requests, a.previews, a.actions, a.copied = nil, nil, nil, nil
}

func (a *deeplBridgeAPI) request(index int) (plugin.HttpFetchOption, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	require.Greater(a.t, len(a.requests), index)
	var body struct {
		Target string `json:"target_lang"`
	}
	require.NoError(a.t, json.Unmarshal([]byte(a.requests[index].Body), &body))
	return a.requests[index], body.Target
}

func TestWasmDeepLPluginIntegration(t *testing.T) {
	initTestWoxDirs(t)
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.DeepL"))
	require.NoError(t, err)
	wasmPath := filepath.Join(root, "target", "wasm32-wasip1", "release", "wox_plugin_deepl.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("deepl wasm binary not built at %s", wasmPath)
	}
	manifest, err := os.ReadFile(filepath.Join(root, "plugin.json"))
	require.NoError(t, err)
	var metadata plugin.Metadata
	require.NoError(t, json.Unmarshal(manifest, &metadata))
	require.NoError(t, metadata.ValidatePermissions())

	pluginDir := t.TempDir()
	wasmBytes, err := os.ReadFile(wasmPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, metadata.Entry), wasmBytes, 0o644))

	inst := &plugin.Instance{Metadata: metadata, PluginDirectory: pluginDir}
	bridge := &deeplBridgeAPI{
		APIImpl:  plugin.NewAPI(inst).(*plugin.APIImpl),
		inst:     inst,
		t:        t,
		settings: map[string]string{},
	}

	ctx := context.Background()
	host := &WasmHost{maxMemoryPages: 1024}
	require.NoError(t, host.Start(ctx))
	t.Cleanup(func() { host.Stop(context.Background()) })
	loaded, err := host.LoadPlugin(ctx, metadata, pluginDir)
	require.NoError(t, err)
	wp := loaded.(*WasmPlugin)
	require.NoError(t, wp.InitWithError(ctx, plugin.InitParams{API: bridge, PluginDirectory: pluginDir}))

	query := func(q plugin.Query) plugin.QueryResult {
		resp, queryErr := wp.QueryWithError(ctx, q)
		require.NoError(t, queryErr)
		require.Len(t, resp.Results, 1)
		return resp.Results[0]
	}
	run := func(result plugin.QueryResult, index int) {
		wp.CreateActionProxy(result.Actions[index].Id)(ctx, plugin.ActionContext{ResultId: result.Id})
	}

	// 1. Without an API key the user is told to configure one.
	missing := query(plugin.Query{Id: "q0", SessionId: "s", Type: plugin.QueryTypeInput, Search: "hello"})
	assert.Equal(t, "msg_api_key_not_set", missing.Title)
	assert.Empty(t, missing.Actions)

	// 2. Latin input goes to Language B, using the free endpoint for ":fx" keys.
	bridge.settings = map[string]string{"key": "test-key:fx", "languageA": "en-US", "languageB": "zh"}
	result := query(plugin.Query{Id: "q1", SessionId: "s", Type: plugin.QueryTypeInput, Search: "Hello world"})
	assert.Equal(t, "result_title_translate", result.Title)
	require.Len(t, result.Actions, 2)
	assert.Equal(t, "form", string(result.Actions[1].Type))

	run(result, 0)
	req, target := bridge.request(0)
	assert.Equal(t, "https://api-free.deepl.com/v2/translate", req.URL)
	assert.Equal(t, "POST", req.Method)
	assert.Equal(t, "DeepL-Auth-Key test-key:fx", req.Headers["Authorization"])
	assert.Equal(t, "ZH", target)
	require.Len(t, bridge.requests, 1, "different scripts must not need a detection call")
	assert.Equal(t, []string{"msg_translating", "你好世界"}, bridge.previews)

	// The updated result offers Copy for the translation.
	require.Len(t, bridge.actions, 1)
	require.Len(t, bridge.actions[0], 1)
	wp.CreateActionProxy(bridge.actions[0][0].Id)(ctx, plugin.ActionContext{ResultId: result.Id})
	assert.Equal(t, []string{"你好世界"}, bridge.copied)

	// 3. Selected Chinese text goes to Language A.
	bridge.reset()
	selected := query(plugin.Query{Id: "q2", SessionId: "s", Type: plugin.QueryTypeSelection, Selection: selection.Selection{Type: selection.SelectionTypeText, Text: "你好世界"}})
	run(selected, 0)
	_, target = bridge.request(0)
	assert.Equal(t, "EN-US", target)
	assert.Equal(t, []string{"msg_translating", "Hello world"}, bridge.previews)

	// 4. The form action translates into the chosen language.
	bridge.reset()
	wp.CreateFormActionProxy(result.Actions[1].Id)(ctx, plugin.FormActionContext{
		ActionContext: plugin.ActionContext{ResultId: result.Id},
		Values:        map[string]string{"targetLanguage": "ja"},
	})
	_, target = bridge.request(0)
	assert.Equal(t, "JA", target)
	assert.Equal(t, []string{"msg_translating", "こんにちは世界"}, bridge.previews)

	// 5. Pro keys use the paid endpoint.
	bridge.reset()
	bridge.settings["key"] = "pro-key"
	pro := query(plugin.Query{Id: "q3", SessionId: "s", Type: plugin.QueryTypeInput, Search: "Hello world"})
	run(pro, 0)
	req, _ = bridge.request(0)
	assert.Equal(t, "https://api.deepl.com/v2/translate", req.URL)
}
