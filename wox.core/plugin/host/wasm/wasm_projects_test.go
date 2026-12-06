package wasm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"wox/database"
	"wox/plugin"
	"wox/setting"
	"wox/setting/definition"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type projectsBridgeAPI struct {
	*plugin.APIImpl
	inst        *plugin.Instance
	t           *testing.T
	mu          sync.Mutex
	openFolders []plugin.OpenFolderOption
	copied      []string
	openedURLs  []string
}

func (a *projectsBridgeAPI) GetTranslation(_ context.Context, key string) string { return key }
func (a *projectsBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}
func (a *projectsBridgeAPI) Copy(_ context.Context, params plugin.CopyParams) {
	if !a.inst.HasCapability(plugin.PluginCapabilityClipboardWrite) {
		return
	}
	a.mu.Lock()
	a.copied = append(a.copied, params.Text)
	a.mu.Unlock()
}
func (a *projectsBridgeAPI) OpenURL(_ context.Context, option plugin.OpenURLOption) plugin.OpenURLResult {
	if !a.inst.HasCapability(plugin.PluginCapabilityOpenURL) {
		return plugin.OpenURLResult{ErrMsg: "permission denied: open_url capability not declared"}
	}
	a.mu.Lock()
	a.openedURLs = append(a.openedURLs, option.URL)
	a.mu.Unlock()
	return plugin.OpenURLResult{Success: true}
}
func (a *projectsBridgeAPI) OpenFolder(ctx context.Context, option plugin.OpenFolderOption) plugin.OpenFolderResult {
	// Run full Core validation up to launching the external app? We verify authorization via StatPath,
	// and record the requested OpenFolderOption without spawning VS Code or Finder during tests.
	stat := a.APIImpl.StatPath(ctx, plugin.StatPathOption{Path: option.Path})
	if !stat.Success {
		return plugin.OpenFolderResult{ErrMsg: stat.ErrMsg}
	}
	if !stat.Exists || !stat.IsDir {
		return plugin.OpenFolderResult{ErrMsg: "path is not a directory"}
	}
	a.mu.Lock()
	a.openFolders = append(a.openFolders, option)
	a.mu.Unlock()
	return plugin.OpenFolderResult{Success: true}
}

func TestWasmProjectsPluginScanQueryAndActionsIntegration(t *testing.T) {
	initTestWoxDirs(t)
	projectsRoot, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Projects"))
	require.NoError(t, err)
	wasmPath := filepath.Join(projectsRoot, "target", "wasm32-wasip1", "release", "wox_plugin_projects.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("projects wasm binary not built at %s", wasmPath)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(projectsRoot, "plugin.json"))
	require.NoError(t, err)

	var metadata plugin.Metadata
	require.NoError(t, json.Unmarshal(manifestBytes, &metadata))
	require.NoError(t, metadata.ValidatePermissions())

	// Create mock authorized workspace and unauthorized sibling directory.
	allowedRoot := t.TempDir()
	unauthorizedRoot := t.TempDir()

	mockProj := filepath.Join(allowedRoot, "alpha-app")
	require.NoError(t, os.MkdirAll(filepath.Join(mockProj, ".git", "logs"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(mockProj, ".git", "config"), []byte(
		"[remote \"origin\"]\n\turl = https://github.com/Wox-launcher/alpha-app.git\n",
	), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(mockProj, ".git", "logs", "HEAD"), []byte(
		"0000000 1111111 Alice <a@b.c> 1700000500 +0800\tcommit (initial): init\n",
	), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(mockProj, "plugin.json"), []byte(
		`{"MinWoxVersion":"2.5.1","Icon":"relative:images/icon.svg"}`,
	), 0o644))

	secretProj := filepath.Join(unauthorizedRoot, "secret-repo")
	require.NoError(t, os.MkdirAll(filepath.Join(secretProj, ".git"), 0o755))

	// Back the plugin instance with a real SQLite PluginSettingStore.
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "projects_test.db")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.PluginSetting{}, &database.Oplog{}))

	inst := &plugin.Instance{
		Metadata:        metadata,
		PluginDirectory: projectsRoot,
		Setting:         setting.NewPluginSetting(setting.NewPluginSettingStore(db, metadata.Id), metadata.SettingDefinitions.ToMap()),
	}
	require.Equal(t, definition.PluginSettingDefinitionTypeTable, metadata.SettingDefinitions[0].Type)

	innerAPI := plugin.NewAPI(inst).(*plugin.APIImpl)
	bridge := &projectsBridgeAPI{APIImpl: innerAPI, inst: inst, t: t}

	// Configure authorized root via trusted Settings UI context.
	rowsJSON, err := json.Marshal([]map[string]any{
		{"dirPath": allowedRoot, "disabled": false},
		{"dirPath": unauthorizedRoot, "disabled": true},
	})
	require.NoError(t, err)
	require.True(t, innerAPI.SetSetting(plugin.WithTrustedSettingWrite(context.Background()), plugin.SetSettingOption{
		Key:              "scanDirectories",
		Value:            string(rowsJSON),
		PlatformSpecific: true,
	}).Success)

	// Confirm untrusted plugin self-write to scanDirectories is denied.
	assert.False(t, innerAPI.SetSetting(context.Background(), plugin.SetSettingOption{
		Key:              "scanDirectories",
		Value:            "[]",
		PlatformSpecific: true,
	}).Success)

	ctx := context.Background()
	pluginDir := t.TempDir()
	wasmBytes, err := os.ReadFile(wasmPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, metadata.Entry), wasmBytes, 0o644))
	inst.PluginDirectory = pluginDir

	host := &WasmHost{maxMemoryPages: 1024}
	require.NoError(t, host.Start(ctx))
	t.Cleanup(func() { host.Stop(context.Background()) })

	loaded, err := host.LoadPlugin(ctx, metadata, pluginDir)
	require.NoError(t, err)
	wasmPlugin := loaded.(*WasmPlugin)

	require.NoError(t, wasmPlugin.InitWithError(ctx, plugin.InitParams{API: bridge, PluginDirectory: pluginDir}))

	resp, err := wasmPlugin.QueryWithError(ctx, plugin.Query{
		Id:        "q-1",
		SessionId: "s-1",
		Search:    "alpha",
	})
	require.NoError(t, err)
	results := resp.Results
	require.Len(t, results, 1)
	res := results[0]
	assert.Equal(t, "alpha-app", res.Title)
	realMockProj, err := filepath.EvalSymlinks(mockProj)
	require.NoError(t, err)
	assert.Equal(t, realMockProj, res.SubTitle)
	assert.Equal(t, "project:"+realMockProj, res.IdentityKey)
	assert.Equal(t, "absolute:"+filepath.Join(realMockProj, "images", "icon.svg"), res.Icon.String())
	require.Len(t, res.Tails, 1)
	assert.Equal(t, "last-commit-at", res.Tails[0].Id)

	// Execute Open in VSCode, Copy Path, Open in File Manager, and Open GitHub Page actions.
	require.GreaterOrEqual(t, len(res.Actions), 4)
	for _, action := range res.Actions {
		wasmPlugin.CreateActionProxy(action.Id)(ctx, plugin.ActionContext{
			ResultId:    res.Id,
			ContextData: action.ContextData,
		})
	}

	bridge.mu.Lock()
	defer bridge.mu.Unlock()
	require.Len(t, bridge.openFolders, 2)
	assert.Equal(t, plugin.OpenFolderOption{Path: realMockProj, App: "vscode"}, bridge.openFolders[0])
	assert.Equal(t, plugin.OpenFolderOption{Path: realMockProj, App: ""}, bridge.openFolders[1])
	assert.Equal(t, []string{realMockProj}, bridge.copied)
	assert.Equal(t, []string{"https://github.com/Wox-launcher/alpha-app"}, bridge.openedURLs)
}
