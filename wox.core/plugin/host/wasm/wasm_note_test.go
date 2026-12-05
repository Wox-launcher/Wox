package wasm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"wox/plugin"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type noteStubWindowDriver struct {
	mu           sync.Mutex
	saveFileOpts []plugin.WindowSaveFileOption
	savePath     string
}

func (d *noteStubWindowDriver) Show(plugin.WindowShowOption) error             { return nil }
func (d *noteStubWindowDriver) Hide() error                                    { return nil }
func (d *noteStubWindowDriver) Close() error                                   { return nil }
func (d *noteStubWindowDriver) SetOptions(plugin.WindowSetOptionsOption) error { return nil }
func (d *noteStubWindowDriver) GetBounds() (*plugin.WindowBounds, *plugin.WindowBounds, error) {
	return &plugin.WindowBounds{X: 10, Y: 10, Width: 716, Height: 480}, nil, nil
}
func (d *noteStubWindowDriver) SaveFile(opt plugin.WindowSaveFileOption) (string, error) {
	d.mu.Lock()
	d.saveFileOpts = append(d.saveFileOpts, opt)
	path := d.savePath
	d.mu.Unlock()
	return path, nil
}
func (d *noteStubWindowDriver) SetContent(plugin.WindowContent) error                  { return nil }
func (d *noteStubWindowDriver) UpdateContent(plugin.WindowContentUpdateOption) error   { return nil }
func (d *noteStubWindowDriver) ContentCommand(plugin.WindowContentCommandOption) error { return nil }
func (d *noteStubWindowDriver) AcceptEvent(plugin.WindowEvent) bool                    { return true }

type noteBridgeAPI struct {
	*plugin.APIImpl
	inst          *plugin.Instance
	t             *testing.T
	mu            sync.Mutex
	settings      map[string]string
	tools         map[string]plugin.RegisterPluginToolOption
	resultActions map[string]plugin.RegisterResultActionOption
}

func (a *noteBridgeAPI) GetTranslation(_ context.Context, key string) string { return key }
func (a *noteBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}
func (a *noteBridgeAPI) GetSetting(_ context.Context, key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings[key]
}
func (a *noteBridgeAPI) ListSettings(_ context.Context, opt plugin.ListSettingsOption) plugin.ListSettingsResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	var keys []string
	for k := range a.settings {
		if strings.HasPrefix(k, opt.Prefix) && (opt.Cursor == "" || k > opt.Cursor) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	limit := opt.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	var nextCursor string
	if len(keys) > limit {
		keys = keys[:limit]
		nextCursor = keys[len(keys)-1]
	}
	items := make([]setting.StoredPluginSetting, 0, len(keys))
	for _, k := range keys {
		items = append(items, setting.StoredPluginSetting{Key: k, Value: a.settings[k]})
	}
	return plugin.ListSettingsResult{Success: true, Items: items, NextCursor: nextCursor}
}
func (a *noteBridgeAPI) SetSettings(_ context.Context, opt plugin.SetSettingsOption) plugin.SetSettingsResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, edit := range opt.Items {
		cur, exists := a.settings[edit.Key]
		if edit.ExpectMissing && exists {
			return plugin.SetSettingsResult{ConflictKey: edit.Key, ErrMsg: "conflict"}
		}
		if edit.ExpectedValue != nil && (!exists || cur != *edit.ExpectedValue) {
			return plugin.SetSettingsResult{ConflictKey: edit.Key, ErrMsg: "conflict"}
		}
	}
	for _, edit := range opt.Items {
		if edit.Delete {
			delete(a.settings, edit.Key)
		} else {
			a.settings[edit.Key] = edit.Value
		}
	}
	return plugin.SetSettingsResult{Success: true}
}
func (a *noteBridgeAPI) OnSettingChanged(_ context.Context, _ func(context.Context, string, string)) {
}
func (a *noteBridgeAPI) OnDeepLink(_ context.Context, _ func(context.Context, map[string]string)) {}
func (a *noteBridgeAPI) OnMRURestore(_ context.Context, _ func(context.Context, plugin.MRUData) (*plugin.QueryResult, error)) {
}
func (a *noteBridgeAPI) RegisterPluginTool(_ context.Context, opt plugin.RegisterPluginToolOption) plugin.RegisterPluginToolResult {
	a.mu.Lock()
	a.tools[opt.Tool.Name] = opt
	a.mu.Unlock()
	return plugin.RegisterPluginToolResult{}
}
func (a *noteBridgeAPI) RegisterResultAction(_ context.Context, opt plugin.RegisterResultActionOption) plugin.RegisterResultActionResult {
	a.mu.Lock()
	a.resultActions[opt.Action.Id] = opt
	a.mu.Unlock()
	return plugin.RegisterResultActionResult{Success: true}
}

func TestWasmNoteEndToEnd(t *testing.T) {
	pluginDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Note"))
	require.NoError(t, err)
	wasmPath := filepath.Join(pluginDir, "plugin.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("Note WASM artifact not built at %s", wasmPath)
	}

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	require.NoError(t, util.GetLocation().Init())

	metaRaw, err := os.ReadFile(filepath.Join(pluginDir, "plugin.json"))
	require.NoError(t, err)
	var meta plugin.Metadata
	require.NoError(t, json.Unmarshal(metaRaw, &meta))
	meta.Directory = pluginDir

	ctx := context.Background()
	host := newWasmHost()
	require.NoError(t, host.Start(ctx))
	defer host.Stop(ctx)

	loaded, err := host.LoadPlugin(ctx, meta, pluginDir)
	require.NoError(t, err)
	wp := loaded.(*WasmPlugin)

	inst := &plugin.Instance{Metadata: meta}
	exportTarget := filepath.Join(t.TempDir(), "exported.md")
	driver := &noteStubWindowDriver{savePath: exportTarget}
	plugin.SetWindowFactory(func(id string, option plugin.CreateWindowOption, emit func(plugin.WindowEvent), translate func(string) string) (plugin.WindowDriver, error) {
		return driver, nil
	})
	defer plugin.SetWindowFactory(nil)

	bridge := &noteBridgeAPI{
		APIImpl:       plugin.NewAPI(inst).(*plugin.APIImpl),
		inst:          inst,
		t:             t,
		settings:      make(map[string]string),
		tools:         make(map[string]plugin.RegisterPluginToolOption),
		resultActions: make(map[string]plugin.RegisterResultActionOption),
	}

	wp.Init(ctx, plugin.InitParams{
		API:             bridge,
		PluginDirectory: pluginDir,
	})

	// 1. All 4 tools and save_to_notes result action are statically declared in plugin.json (not dynamically registered)
	assert.Empty(t, bridge.tools)
	assert.Empty(t, bridge.resultActions)
	var toolNames []string
	for _, tool := range meta.PluginTools {
		toolNames = append(toolNames, tool.Name)
	}
	assert.ElementsMatch(t, []string{"create_note", "open_note", "preview_note_imports", "import_note"}, toolNames)
	require.Len(t, meta.ResultActions, 1)
	assert.Equal(t, "save_to_notes", meta.ResultActions[0].Id)
	assert.Equal(t, "save_to_notes", meta.ResultActions[0].Handler)

	// 2. create_note manifest tool creates a note
	createRes := wp.InvokeManifestTool(ctx, "create_note", plugin.InvokePluginToolHandlerOption{
		Arguments: map[string]any{"title": "WASM Note", "text": "Hello from Rust WASM"},
	})
	require.Nil(t, createRes.Error)
	noteID, ok := createRes.Output["noteId"].(string)
	require.True(t, ok)
	require.NotEmpty(t, noteID)

	// 3. Querying returns the note
	qRes := wp.Query(ctx, plugin.Query{Id: "q1", SessionId: "s1", Type: plugin.QueryTypeInput, Search: ""})
	require.False(t, qRes.QueryFailed)
	require.NotEmpty(t, qRes.Results)
	assert.Equal(t, "WASM Note", qRes.Results[0].Title)
	assert.Equal(t, plugin.WoxPreviewTypeMarkdown, qRes.Results[0].Preview.PreviewType)

	// 4. import_note + preview_note_imports deduplicate
	impRes := wp.InvokeManifestTool(ctx, "import_note", plugin.InvokePluginToolHandlerOption{
		Arguments: map[string]any{
			"source":      "raycast",
			"fingerprint": "fp-abc",
			"title":       "Imported Note",
			"body":        "Imported body",
		},
	})
	require.Nil(t, impRes.Error)
	assert.Equal(t, "imported", impRes.Output["status"])

	impDup := wp.InvokeManifestTool(ctx, "import_note", plugin.InvokePluginToolHandlerOption{
		Arguments: map[string]any{
			"source":      "raycast",
			"fingerprint": "fp-abc",
			"title":       "Imported Note",
			"body":        "Imported body",
		},
	})
	require.Nil(t, impDup.Error)
	assert.Equal(t, "exists", impDup.Output["status"])

	// 5. save_to_notes manifest result action with transient image path copies image into DataFolder
	imgPath := filepath.Join(t.TempDir(), "clip.png")
	require.NoError(t, os.WriteFile(imgPath, []byte{0x89, 0x50, 0x4e, 0x47}, 0o600))
	actionCtx := plugin.WithTransientReadPaths(ctx, []string{imgPath})
	require.NoError(t, wp.InvokeManifestAction(actionCtx, "save_to_notes", plugin.ResultActionContext{
		Payload: plugin.QueryResultPayload{
			Type:  plugin.ResultPayloadImage,
			Path:  imgPath,
			Title: "clip.png",
		},
	}))
	dataFiles := bridge.ListDataFiles(ctx, plugin.ListDataFilesOption{Prefix: "attachments"})
	require.True(t, dataFiles.Success)
	assert.Len(t, dataFiles.Files, 1)

	// 6. Export action calls WindowSaveFile with Content and writes file
	var exportActionID string
	for _, act := range qRes.Results[0].Actions {
		if act.Name == "i18n:plugin_notes_action_export_markdown" {
			exportActionID = act.Id
			break
		}
	}
	require.NotEmpty(t, exportActionID)
	wp.CreateActionProxy(exportActionID)(ctx, plugin.ActionContext{ResultId: qRes.Results[0].Id})
	exportedBytes, err := os.ReadFile(exportTarget)
	require.NoError(t, err)
	assert.Contains(t, string(exportedBytes), "WASM Note")
}
