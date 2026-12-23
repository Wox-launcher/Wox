package wasm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"wox/plugin"
	"wox/ui/woxview"
	"wox/util/selection"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type deeplWindowRecord struct {
	id      string
	options plugin.CreateWindowOption
	emit    func(plugin.WindowEvent)
}

// deeplBridgeAPI records network, clipboard, paste, window, hotkey, and toast calls so the plugin runs offline.
type deeplBridgeAPI struct {
	*plugin.APIImpl
	inst *plugin.Instance
	t    *testing.T
	mu   sync.Mutex

	settings        map[string]string
	setSettings     map[string]string
	queryHotkeys    []plugin.PluginQueryHotkey
	promptedHotkeys []plugin.PromptQueryHotkeyOption
	requests        []plugin.HttpFetchOption
	previews        []plugin.WoxPreview
	actions         [][]plugin.QueryResultAction
	copied          []string
	pasted          []plugin.PasteOption
	toasts          []plugin.ShowToastMsgOption
	windows         []deeplWindowRecord
	windowUpdates   []plugin.WindowContentUpdateOption
	windowOptions   []plugin.WindowSetOptionsOption
	closedWindows   []string
	eventLog        []string
	nextWinSeq      int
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
func (a *deeplBridgeAPI) SetSetting(_ context.Context, option plugin.SetSettingOption) plugin.SetSettingResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.settings[option.Key] = option.Value
	if a.setSettings == nil {
		a.setSettings = map[string]string{}
	}
	a.setSettings[option.Key] = option.Value
	return plugin.SetSettingResult{Success: true}
}
func (a *deeplBridgeAPI) Copy(_ context.Context, params plugin.CopyParams) {
	if !a.inst.HasCapability(plugin.PluginCapabilityClipboardWrite) {
		return
	}
	a.mu.Lock()
	a.copied = append(a.copied, params.Text)
	a.mu.Unlock()
}
func (a *deeplBridgeAPI) Paste(_ context.Context, option plugin.PasteOption) plugin.PasteResult {
	if !a.inst.HasCapability(plugin.PluginCapabilityClipboardWrite) {
		return plugin.PasteResult{ErrMsg: "permission denied"}
	}
	a.mu.Lock()
	a.pasted = append(a.pasted, option)
	a.eventLog = append(a.eventLog, "paste:"+option.Text)
	a.mu.Unlock()
	return plugin.PasteResult{Success: true}
}
func (a *deeplBridgeAPI) ShowToastMsg(_ context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	a.mu.Lock()
	a.toasts = append(a.toasts, option)
	a.mu.Unlock()
	return plugin.ShowToastMsgResult{Success: true}
}
func (a *deeplBridgeAPI) ListQueryHotkeys(_ context.Context, _ plugin.ListQueryHotkeysOption) plugin.ListQueryHotkeysResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return plugin.ListQueryHotkeysResult{Success: true, Hotkeys: append([]plugin.PluginQueryHotkey(nil), a.queryHotkeys...)}
}
func (a *deeplBridgeAPI) PromptQueryHotkey(_ context.Context, option plugin.PromptQueryHotkeyOption) plugin.PromptQueryHotkeyResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.promptedHotkeys = append(a.promptedHotkeys, option)
	return plugin.PromptQueryHotkeyResult{Success: true}
}

type deeplFakeWindowDriver struct {
	bridge *deeplBridgeAPI
	id     string
	emit   func(plugin.WindowEvent)
}

func (d *deeplFakeWindowDriver) Show(plugin.WindowShowOption) error { return nil }
func (d *deeplFakeWindowDriver) Hide() error                        { return nil }
func (d *deeplFakeWindowDriver) Close() error {
	d.bridge.mu.Lock()
	d.bridge.closedWindows = append(d.bridge.closedWindows, d.id)
	d.bridge.eventLog = append(d.bridge.eventLog, "close:"+d.id)
	d.bridge.mu.Unlock()
	if d.emit != nil {
		d.emit(plugin.WindowEvent{Type: plugin.WindowEventClosed})
	}
	return nil
}
func (d *deeplFakeWindowDriver) SetOptions(option plugin.WindowSetOptionsOption) error {
	d.bridge.mu.Lock()
	d.bridge.windowOptions = append(d.bridge.windowOptions, option)
	d.bridge.mu.Unlock()
	return nil
}
func (d *deeplFakeWindowDriver) GetBounds() (*plugin.WindowBounds, *plugin.WindowBounds, error) {
	return nil, nil, nil
}
func (d *deeplFakeWindowDriver) SaveFile(plugin.WindowSaveFileOption) (string, error) {
	return "", nil
}
func (d *deeplFakeWindowDriver) SetContent(content plugin.WindowContent) error {
	if content.Type == plugin.WindowContentWoxView {
		_, err := woxview.Parse([]byte(content.Data))
		require.NoError(d.bridge.t, err, "SetContent WoxView JSON invalid: %s", content.Data)
	}
	return nil
}
func (d *deeplFakeWindowDriver) UpdateContent(option plugin.WindowContentUpdateOption) error {
	_, err := woxview.Parse([]byte(option.Data))
	require.NoError(d.bridge.t, err, "UpdateContent WoxView JSON invalid: %s", option.Data)
	d.bridge.mu.Lock()
	d.bridge.windowUpdates = append(d.bridge.windowUpdates, option)
	d.bridge.mu.Unlock()
	return nil
}
func (d *deeplFakeWindowDriver) ContentCommand(plugin.WindowContentCommandOption) error { return nil }
func (d *deeplFakeWindowDriver) AcceptEvent(plugin.WindowEvent) bool                    { return true }

func (a *deeplBridgeAPI) HttpFetch(_ context.Context, option plugin.HttpFetchOption) plugin.HttpFetchResult {
	a.mu.Lock()
	a.requests = append(a.requests, option)
	a.mu.Unlock()
	if option.Method == "GET" {
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: `{"character_count":1200,"character_limit":500000,"end_time":"2099-01-01T00:00:00Z"}`}
	}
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
	if result.Preview != nil && result.Preview.PreviewType == plugin.WoxPreviewTypeWoxView {
		_, err := woxview.Parse([]byte(result.Preview.PreviewData))
		require.NoError(a.t, err, "UpdateResult WoxView JSON invalid: %s", result.Preview.PreviewData)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if result.Preview != nil {
		a.previews = append(a.previews, *result.Preview)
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
	a.pasted, a.toasts, a.windows, a.windowUpdates = nil, nil, nil, nil
	a.windowOptions, a.closedWindows, a.promptedHotkeys, a.eventLog = nil, nil, nil, nil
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
	require.NotNil(t, metadata.Lifecycle)
	assert.Equal(t, plugin.LifecycleScheduled, metadata.Lifecycle.Mode)
	assert.Equal(t, "refresh_usage", metadata.Lifecycle.Handler)
	assert.Equal(t, 1800, metadata.Lifecycle.IntervalSeconds)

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
	plugin.SetWindowFactory(func(id string, option plugin.CreateWindowOption, emit func(plugin.WindowEvent), _ func(string) string) (plugin.WindowDriver, error) {
		if option.Content.Type == plugin.WindowContentWoxView {
			_, parseErr := woxview.Parse([]byte(option.Content.Data))
			require.NoError(t, parseErr, "CreateWindow WoxView JSON invalid: %s", option.Content.Data)
		}
		bridge.mu.Lock()
		bridge.nextWinSeq++
		bridge.windows = append(bridge.windows, deeplWindowRecord{id: id, options: option, emit: emit})
		bridge.eventLog = append(bridge.eventLog, "create:"+id)
		bridge.mu.Unlock()
		return &deeplFakeWindowDriver{bridge: bridge, id: id, emit: emit}, nil
	})
	t.Cleanup(func() { plugin.SetWindowFactory(nil) })

	ctx := context.Background()
	host := &WasmHost{maxMemoryPages: 1024}
	require.NoError(t, host.Start(ctx))
	t.Cleanup(func() { host.Stop(context.Background()) })
	loaded, err := host.LoadPlugin(ctx, metadata, pluginDir)
	require.NoError(t, err)
	wp := loaded.(*WasmPlugin)
	require.NoError(t, wp.InitWithError(ctx, plugin.InitParams{API: bridge, PluginDirectory: pluginDir}))

	queryResp := func(q plugin.Query) plugin.QueryResponse {
		resp, queryErr := wp.QueryWithError(ctx, q)
		require.NoError(t, queryErr)
		for _, r := range resp.Results {
			if r.Preview.PreviewType == plugin.WoxPreviewTypeWoxView {
				_, parseErr := woxview.Parse([]byte(r.Preview.PreviewData))
				require.NoError(t, parseErr, "QueryResult WoxView JSON invalid: %s", r.Preview.PreviewData)
			}
		}
		return resp
	}
	run := func(result plugin.QueryResult, index int) {
		wp.CreateActionProxy(result.Actions[index].Id)(ctx, plugin.ActionContext{ResultId: result.Id})
	}

	// 1. Missing API key.
	missingResp := queryResp(plugin.Query{Id: "q0", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Search: "hello"})
	require.Len(t, missingResp.Results, 1)
	assert.Equal(t, "msg_api_key_not_set", missingResp.Results[0].Title)

	// 2. Scheduled background refresh populates persistent cache, then empty `deepl ` query renders cached usage with zero HTTP calls.
	bridge.reset()
	bridge.settings = map[string]string{"key": "test-key:fx", "nativeLanguage": "zh", "foreignLanguage": "en-US"}
	require.NoError(t, wp.RunScheduled(plugin.WithBackgroundSchedule(ctx), "refresh_usage"))
	require.Len(t, bridge.requests, 1)
	assert.Equal(t, "GET", bridge.requests[0].Method)
	assert.Equal(t, "https://api-free.deepl.com/v2/usage", bridge.requests[0].URL)

	bridge.reset()
	homeResp := queryResp(plugin.Query{Id: "q-home", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Search: ""})
	require.NotNil(t, homeResp.Layout)
	require.NotNil(t, homeResp.Layout.ResultPreviewWidthRatio)
	assert.Equal(t, 0.0, *homeResp.Layout.ResultPreviewWidthRatio)
	require.Len(t, homeResp.Results, 1)
	assert.Equal(t, plugin.WoxPreviewTypeWoxView, homeResp.Results[0].Preview.PreviewType)
	assert.Contains(t, homeResp.Results[0].Preview.PreviewData, `"pie-chart"`)
	assert.Contains(t, homeResp.Results[0].Preview.PreviewData, `1.2k/500k`)
	assert.Empty(t, bridge.requests)

	run(homeResp.Results[0], 0)
	require.Len(t, bridge.promptedHotkeys, 1)
	assert.Equal(t, "deepl show {wox:selected_text}", bridge.promptedHotkeys[0].Query)
	assert.True(t, bridge.promptedHotkeys[0].IsSilentExecution)

	// 3. `deepl Hello world` does NOT call HTTP in query(), uses full-width layout, translates on Enter.
	bridge.reset()
	inputResp := queryResp(plugin.Query{Id: "q1", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Search: "Hello world"})
	require.NotNil(t, inputResp.Layout)
	require.NotNil(t, inputResp.Layout.ResultPreviewWidthRatio)
	assert.Equal(t, 0.0, *inputResp.Layout.ResultPreviewWidthRatio)
	assert.Empty(t, bridge.requests, "input query must not auto-translate")
	require.Len(t, inputResp.Results, 1)
	assert.True(t, inputResp.Results[0].Actions[0].IsDefault)

	run(inputResp.Results[0], 0)
	req, target := bridge.request(0)
	assert.Equal(t, "https://api-free.deepl.com/v2/translate", req.URL)
	assert.Equal(t, "DeepL-Auth-Key test-key:fx", req.Headers["Authorization"])
	assert.Equal(t, "ZH", target)
	require.Len(t, bridge.requests, 1, "cached usage avoids extra GET /v2/usage")
	require.NotEmpty(t, bridge.actions)
	finalActions := bridge.actions[len(bridge.actions)-1]
	assert.Equal(t, "action_copy", finalActions[0].Name)
	assert.True(t, finalActions[0].IsDefault)
	require.NotEmpty(t, bridge.previews)
	finalPreviewJSON := bridge.previews[len(bridge.previews)-1].PreviewData
	assert.Contains(t, finalPreviewJSON, `"pie-chart"`)
	assert.Contains(t, finalPreviewJSON, `"tooltip"`)
	wp.CreateActionProxy(finalActions[0].Id)(ctx, plugin.ActionContext{ResultId: inputResp.Results[0].Id})
	assert.Equal(t, []string{"你好世界"}, bridge.copied)

	// 4. Third language (Japanese) translates directly to native language (zh) in 1 call.
	bridge.reset()
	jpResp := queryResp(plugin.Query{Id: "q-jp", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Search: "こんにちは世界"})
	run(jpResp.Results[0], 0)
	_, target = bridge.request(0)
	assert.Equal(t, "ZH", target)
	assert.Len(t, bridge.requests, 1)

	// 5. `deepl replace Hello world` opens cursor loading pill, translates, closes pill BEFORE pasting.
	bridge.reset()
	repResp := queryResp(plugin.Query{Id: "q-rep", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Command: "replace", Search: "Hello world"})
	require.Len(t, repResp.Results, 1)
	assert.True(t, repResp.Results[0].Actions[0].IsDefault)
	run(repResp.Results[0], 0)
	require.Len(t, bridge.windows, 1)
	assert.Equal(t, plugin.WindowAnchorCursor, bridge.windows[0].options.Window.Anchor)
	assert.Equal(t, []string{"create:" + bridge.windows[0].id, "close:" + bridge.windows[0].id, "paste:你好世界"}, bridge.eventLog)

	// 6. `deepl show Hello world` opens cursor-anchored CloseOnBlur popup and updates content.
	//    When pinned, subsequent `deepl show` reuses the window in place; when unpinned, it replaces it.
	bridge.reset()
	showResp := queryResp(plugin.Query{Id: "q-show", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Command: "show", Search: "Hello world"})
	require.Len(t, showResp.Results, 1)
	run(showResp.Results[0], 0)
	require.Len(t, bridge.windows, 1)
	w1 := bridge.windows[0]
	assert.Equal(t, plugin.WindowAnchorCursor, w1.options.Window.Anchor)
	require.NotNil(t, w1.options.Window.CloseOnBlur)
	assert.True(t, *w1.options.Window.CloseOnBlur)
	require.NotEmpty(t, bridge.windowUpdates)

	// Pin w1 -> CloseOnBlur becomes false and icon flips to control.pin-filled.
	w1.emit(plugin.WindowEvent{Type: plugin.WindowEventWoxView, Data: []byte(`{"Handler":"popup_toggle_pin"}`)})
	require.Eventually(t, func() bool {
		bridge.mu.Lock()
		defer bridge.mu.Unlock()
		hasPinOff := false
		for _, opt := range bridge.windowOptions {
			if opt.CloseOnBlur != nil && !*opt.CloseOnBlur {
				hasPinOff = true
			}
		}
		return hasPinOff && len(bridge.windowUpdates) > 0 &&
			json.Valid([]byte(bridge.windowUpdates[len(bridge.windowUpdates)-1].Data)) &&
			strings.Contains(bridge.windowUpdates[len(bridge.windowUpdates)-1].Data, `"control.pin-filled"`)
	}, 2*time.Second, 10*time.Millisecond)

	// Trigger `deepl show` again while pinned -> reuses w1 in place without closing or recreating.
	showResp2 := queryResp(plugin.Query{Id: "q-show-2", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Command: "show", Search: "こんにちは世界"})
	require.Len(t, showResp2.Results, 1)
	run(showResp2.Results[0], 0)
	bridge.mu.Lock()
	assert.Len(t, bridge.windows, 1, "pinned popup must be reused in place")
	assert.Empty(t, bridge.closedWindows, "pinned popup must not be closed")
	latestData := bridge.windowUpdates[len(bridge.windowUpdates)-1].Data
	bridge.mu.Unlock()
	assert.Contains(t, latestData, "你好世界")
	assert.Contains(t, latestData, `"control.pin-filled"`)

	// Unpin w1 -> CloseOnBlur becomes true again.
	prevOptCount := func() int {
		bridge.mu.Lock()
		defer bridge.mu.Unlock()
		return len(bridge.windowOptions)
	}()
	w1.emit(plugin.WindowEvent{Type: plugin.WindowEventWoxView, Data: []byte(`{"Handler":"popup_toggle_pin"}`)})
	require.Eventually(t, func() bool {
		bridge.mu.Lock()
		defer bridge.mu.Unlock()
		hasPinOn := false
		for i := prevOptCount; i < len(bridge.windowOptions); i++ {
			if bridge.windowOptions[i].CloseOnBlur != nil && *bridge.windowOptions[i].CloseOnBlur {
				hasPinOn = true
			}
		}
		return hasPinOn &&
			strings.Contains(bridge.windowUpdates[len(bridge.windowUpdates)-1].Data, `"control.pin"`)
	}, 2*time.Second, 10*time.Millisecond)

	// Trigger `deepl show` again while unpinned -> closes w1 and creates w2.
	showResp3 := queryResp(plugin.Query{Id: "q-show-3", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Command: "show", Search: "Hello world"})
	require.Len(t, showResp3.Results, 1)
	run(showResp3.Results[0], 0)
	bridge.mu.Lock()
	assert.Len(t, bridge.windows, 2, "unpinned popup should be replaced with a new window")
	assert.Contains(t, bridge.closedWindows, w1.id)
	w2 := bridge.windows[1]
	bridge.mu.Unlock()

	// Enter shortcut (`popup_copy_and_close`) copies translation and closes w2.
	w2.emit(plugin.WindowEvent{Type: plugin.WindowEventWoxView, Data: []byte(`{"Handler":"popup_copy_and_close"}`)})
	require.Eventually(t, func() bool {
		bridge.mu.Lock()
		defer bridge.mu.Unlock()
		hasCopy := false
		for _, c := range bridge.copied {
			if c == "你好世界" {
				hasCopy = true
			}
		}
		hasClose := false
		for _, id := range bridge.closedWindows {
			if id == w2.id {
				hasClose = true
			}
		}
		return hasCopy && hasClose
	}, 2*time.Second, 10*time.Millisecond)

	// 7. Empty `deepl replace ` returns 1 result and shows a friendly toast without HTTP calls.
	bridge.reset()
	emptyRepResp := queryResp(plugin.Query{Id: "q-empty-rep", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Command: "replace", Search: ""})
	require.Len(t, emptyRepResp.Results, 1)
	run(emptyRepResp.Results[0], 0)
	assert.Empty(t, bridge.requests)
	require.Len(t, bridge.toasts, 1)
	assert.Equal(t, "msg_empty_selection", bridge.toasts[0].Message)

	// 8. Selection query does NOT auto-translate, omits WidthRatio=0, and respects selectionDefaultAction.
	bridge.reset()
	bridge.settings["selectionDefaultAction"] = "replace"
	selResp := queryResp(plugin.Query{Id: "q-sel", SessionId: "s", Type: plugin.QueryTypeSelection, Selection: selection.Selection{Type: selection.SelectionTypeText, Text: "Hello world"}})
	assert.Nil(t, selResp.Layout.ResultPreviewWidthRatio)
	assert.Empty(t, bridge.requests)
	require.Len(t, selResp.Results, 1)
	assert.Equal(t, "action_replace_selection", selResp.Results[0].Actions[0].Name)
	assert.True(t, selResp.Results[0].Actions[0].IsDefault)

	// 9. Pro key routes to paid endpoint & PluginTools work.
	bridge.reset()
	bridge.settings["key"] = "pro-key"
	proResp := queryResp(plugin.Query{Id: "q-pro", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "deepl", Search: "Hello world"})
	run(proResp.Results[0], 0)
	req, _ = bridge.request(0)
	assert.Equal(t, "https://api.deepl.com/v2/translate", req.URL)

	usageTool := wp.InvokeManifestTool(ctx, "get_usage", plugin.InvokePluginToolHandlerOption{Arguments: map[string]any{}})
	assert.Nil(t, usageTool.Error)
	assert.Equal(t, float64(1200), usageTool.Output["character_count"])

	// 10. Multi-trigger-keyword hotkey recognition: querying via `fy` recognizes and edits
	// hotkeys bound to `deepl` because the plugin fetches all effective trigger keywords.
	bridge.reset()
	origKeywords := inst.Metadata.TriggerKeywords
	inst.Metadata.TriggerKeywords = []string{"deepl", "fy"}
	t.Cleanup(func() { inst.Metadata.TriggerKeywords = origKeywords })
	bridge.queryHotkeys = []plugin.PluginQueryHotkey{
		{
			Name:              "Translate & Show",
			Hotkey:            "capslock+k",
			Query:             "deepl show {wox:selected_text}",
			IsSilentExecution: true,
			Disabled:          false,
		},
	}
	fyHomeResp := queryResp(plugin.Query{Id: "q-fy-home", SessionId: "s", Type: plugin.QueryTypeInput, TriggerKeyword: "fy", Search: ""})
	require.Len(t, fyHomeResp.Results, 1)
	assert.Contains(t, strings.ToLower(fyHomeResp.Results[0].Preview.PreviewData), "capslock")
	assert.Contains(t, fyHomeResp.Results[0].Preview.PreviewData, `"action_edit_hotkey"`)
	run(fyHomeResp.Results[0], 0)
	require.Len(t, bridge.promptedHotkeys, 1)
	assert.Equal(t, "deepl show {wox:selected_text}", bridge.promptedHotkeys[0].Query)
	assert.True(t, bridge.promptedHotkeys[0].IsSilentExecution)
}
