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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

type obsidianBridgeAPI struct {
	*plugin.APIImpl
	inst        *plugin.Instance
	t           *testing.T
	mu          sync.Mutex
	openFolders []plugin.OpenFolderOption
	copied      []string
	openedURLs  []string
	refreshed   int
	toasts      []string
}

func (a *obsidianBridgeAPI) GetTranslation(_ context.Context, key string) string { return key }
func (a *obsidianBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}
func (a *obsidianBridgeAPI) RefreshQuery(_ context.Context, _ plugin.RefreshQueryParam) {
	a.mu.Lock()
	a.refreshed++
	a.mu.Unlock()
}
func (a *obsidianBridgeAPI) ShowToastMsg(_ context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	a.mu.Lock()
	a.toasts = append(a.toasts, option.Message)
	a.mu.Unlock()
	return plugin.ShowToastMsgResult{Success: true}
}
func (a *obsidianBridgeAPI) Copy(_ context.Context, params plugin.CopyParams) {
	if !a.inst.HasCapability(plugin.PluginCapabilityClipboardWrite) {
		return
	}
	a.mu.Lock()
	a.copied = append(a.copied, params.Text)
	a.mu.Unlock()
}
func (a *obsidianBridgeAPI) OpenURL(_ context.Context, option plugin.OpenURLOption) plugin.OpenURLResult {
	// Validate Core permission & scheme checks without launching external Obsidian.
	if !a.inst.HasCapability(plugin.PluginCapabilityOpenURL) {
		return plugin.OpenURLResult{ErrMsg: "permission denied: open_url capability not declared"}
	}
	if !a.inst.CanOpenCustomURLScheme("obsidian") {
		return plugin.OpenURLResult{ErrMsg: "permission denied: obsidian scheme not allowed"}
	}
	a.mu.Lock()
	a.openedURLs = append(a.openedURLs, option.URL)
	a.mu.Unlock()
	return plugin.OpenURLResult{Success: true}
}
func (a *obsidianBridgeAPI) OpenFolder(ctx context.Context, option plugin.OpenFolderOption) plugin.OpenFolderResult {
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
func (a *obsidianBridgeAPI) MatchStrings(_ context.Context, option plugin.MatchStringsOption) plugin.MatchStringsResult {
	matches := make([]plugin.StringMatch, len(option.Candidates))
	for i, candidate := range option.Candidates {
		if option.Query == "" || containsFold(candidate, option.Query) {
			matches[i] = plugin.StringMatch{Matched: true, Score: 100}
		}
	}
	return plugin.MatchStringsResult{Matches: matches}
}

func containsFold(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && (stringIndexFold(haystack, needle) >= 0))
}

func stringIndexFold(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		match := true
		for j := 0; j < len(sub); j++ {
			a, b := s[i+j], sub[j]
			if a >= 'A' && a <= 'Z' {
				a += 'a' - 'A'
			}
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if a != b {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func TestWasmObsidianPluginIntegration(t *testing.T) {
	initTestWoxDirs(t)
	obsidianRoot, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Obsidian"))
	require.NoError(t, err)
	wasmPath := filepath.Join(obsidianRoot, "target", "wasm32-wasip1", "release", "wox_plugin_obsidian.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("obsidian wasm binary not built at %s", wasmPath)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(obsidianRoot, "plugin.json"))
	require.NoError(t, err)

	var metadata plugin.Metadata
	require.NoError(t, json.Unmarshal(manifestBytes, &metadata))
	require.NoError(t, metadata.ValidatePermissions())

	// Redirect user home/config directories to a temp directory for obsidian.json discovery.
	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(homeDir, ".config"))
	t.Setenv("AppData", filepath.Join(homeDir, "AppData", "Roaming"))

	userCfgDir, err := os.UserConfigDir()
	require.NoError(t, err)
	obsCfgDir := filepath.Join(userCfgDir, "obsidian")
	require.NoError(t, os.MkdirAll(obsCfgDir, 0o755))
	obsCfgFile := filepath.Join(obsCfgDir, "obsidian.json")

	vaultRoot := t.TempDir()
	realVaultRoot, err := filepath.EvalSymlinks(vaultRoot)
	require.NoError(t, err)
	notesDir := filepath.Join(realVaultRoot, "notes")
	assetsDir := filepath.Join(realVaultRoot, "assets")
	require.NoError(t, os.MkdirAll(notesDir, 0o755))
	require.NoError(t, os.MkdirAll(assetsDir, 0o755))

	diagramFile := filepath.Join(assetsDir, "diagram.png")
	require.NoError(t, os.WriteFile(diagramFile, []byte("PNG"), 0o644))

	noteFile := filepath.Join(notesDir, "Architecture.md")
	require.NoError(t, os.WriteFile(noteFile, []byte("---\ntags: wasm\nstatus: ready\n---\n\n![[diagram.png|Arch]]\n"), 0o644))

	pdfFile := filepath.Join(realVaultRoot, "Spec.pdf")
	require.NoError(t, os.WriteFile(pdfFile, []byte("%PDF-1.4"), 0o644))

	staleVault := filepath.Join(realVaultRoot, "nonexistent-vault")
	cfgPayload, err := json.Marshal(map[string]any{
		"vaults": map[string]any{
			"v1": map[string]any{"path": realVaultRoot},
			"v2": map[string]any{"path": staleVault},
		},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(obsCfgFile, cfgPayload, 0o644))

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "obsidian_test.db")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.PluginSetting{}, &database.Oplog{}, &database.WoxSetting{}))

	inst := &plugin.Instance{
		Metadata:        metadata,
		PluginDirectory: obsidianRoot,
		Setting:         setting.NewPluginSetting(setting.NewPluginSettingStore(db, metadata.Id), metadata.SettingDefinitions.ToMap()),
	}
	innerAPI := plugin.NewAPI(inst).(*plugin.APIImpl)
	bridge := &obsidianBridgeAPI{APIImpl: innerAPI, inst: inst, t: t}
	inst.API = bridge

	var promptedBatches [][]string
	plugin.SetFilesystemPermissionReviewPresenter(func(_ context.Context, req plugin.FilesystemPermissionReviewRequest) ([]bool, error) {
		promptedBatches = append(promptedBatches, append([]string(nil), req.Paths...))
		choices := make([]bool, len(req.Paths))
		for i := range choices {
			choices[i] = true
		}
		return choices, nil
	})
	defer plugin.SetFilesystemPermissionReviewPresenter(nil)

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

	// 1. Initial empty query returns the auto-detect onboarding row.
	setupResp, err := wasmPlugin.QueryWithError(ctx, plugin.Query{Id: "q-0", SessionId: "s-1", Search: ""})
	require.NoError(t, err)
	require.Len(t, setupResp.Results, 1)
	assert.Equal(t, "i18n:setup_title", setupResp.Results[0].Title)
	require.NotEmpty(t, setupResp.Results[0].Actions)

	// 2. Executing the onboarding action prompts first for obsidian.json, then ONLY for the existing vault (skipping staleVault).
	setupAction := setupResp.Results[0].Actions[0]
	wasmPlugin.CreateActionProxy(setupAction.Id)(ctx, plugin.ActionContext{
		ResultId:    setupResp.Results[0].Id,
		ContextData: setupAction.ContextData,
	})
	require.Len(t, promptedBatches, 2)
	realObsCfgFile, err := filepath.EvalSymlinks(obsCfgFile)
	require.NoError(t, err)
	assert.Equal(t, []string{realObsCfgFile}, promptedBatches[0])
	assert.Equal(t, []string{realVaultRoot}, promptedBatches[1])

	// 3. Subsequent empty query returns Architecture.md with rewritten embed & front-matter tags.
	recentResp, err := wasmPlugin.QueryWithError(ctx, plugin.Query{Id: "q-1", SessionId: "s-1", Search: ""})
	require.NoError(t, err)
	require.Len(t, recentResp.Results, 1)
	noteRes := recentResp.Results[0]
	assert.Equal(t, "Architecture.md", noteRes.Title)
	assert.Equal(t, "obsidian:"+noteFile, noteRes.IdentityKey)
	assert.Equal(t, plugin.WoxPreviewTypeMarkdown, noteRes.Preview.PreviewType)
	assert.Contains(t, noteRes.Preview.PreviewData, "![Arch]("+diagramFile+")")
	require.Len(t, noteRes.Preview.PreviewTags, 2)
	assert.Equal(t, map[string]string{"path": noteFile}, map[string]string(noteRes.Actions[0].ContextData))

	// 4. Search query matches Spec.pdf as well.
	pdfResp, err := wasmPlugin.QueryWithError(ctx, plugin.Query{Id: "q-2", SessionId: "s-1", Search: "Spec"})
	require.NoError(t, err)
	require.Len(t, pdfResp.Results, 1)
	assert.Equal(t, "Spec.pdf", pdfResp.Results[0].Title)
	assert.Equal(t, plugin.WoxPreviewTypeFile, pdfResp.Results[0].Preview.PreviewType)

	// 5. Execute Open, Open Containing Folder, and Copy File Path actions.
	require.Len(t, noteRes.Actions, 3)
	for _, act := range noteRes.Actions {
		wasmPlugin.CreateActionProxy(act.Id)(ctx, plugin.ActionContext{
			ResultId:    noteRes.Id,
			ContextData: act.ContextData,
		})
	}
	bridge.mu.Lock()
	require.Len(t, bridge.openedURLs, 1)
	assert.Contains(t, bridge.openedURLs[0], "obsidian://open?vault=")
	assert.Contains(t, bridge.openedURLs[0], "notes%2FArchitecture.md")
	require.Len(t, bridge.openFolders, 1)
	assert.Equal(t, plugin.OpenFolderOption{Path: notesDir}, bridge.openFolders[0])
	assert.Equal(t, []string{noteFile}, bridge.copied)
	bridge.mu.Unlock()

	// 6. Revoking filesystem permission immediately blocks ReadFile / ListDir on the vault.
	revoked := innerAPI.RevokeFilesystemPermission(ctx, plugin.RevokeFilesystemPermissionOption{Paths: []string{realVaultRoot}})
	require.True(t, revoked.Success)
	assert.False(t, innerAPI.ReadFile(ctx, plugin.ReadFileOption{Path: noteFile}).Success)
	assert.False(t, innerAPI.ListDir(ctx, plugin.ListDirOption{Path: realVaultRoot}).Success)
}
