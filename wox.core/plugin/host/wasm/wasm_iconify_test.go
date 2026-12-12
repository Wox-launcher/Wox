package wasm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// iconifyBridgeAPI keeps the real SQLite, download and archive APIs but fakes metadata lookups,
// the clipboard and result updates so the plugin runs end to end without the network.
type iconifyBridgeAPI struct {
	*plugin.APIImpl
	inst        *plugin.Instance
	t           *testing.T
	mu          sync.Mutex
	tarballURL  string
	integrity   string
	size        int
	copied      []string
	toasts      []string
	updates     []string
	refreshes   int
	metadataHit int
}

func (a *iconifyBridgeAPI) GetTranslation(_ context.Context, key string) string { return key }
func (a *iconifyBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}
func (a *iconifyBridgeAPI) Copy(_ context.Context, params plugin.CopyParams) {
	if !a.inst.HasCapability(plugin.PluginCapabilityClipboardWrite) {
		return
	}
	a.mu.Lock()
	a.copied = append(a.copied, params.Text)
	a.mu.Unlock()
}
func (a *iconifyBridgeAPI) ShowToastMsg(_ context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	a.mu.Lock()
	a.toasts = append(a.toasts, option.Message)
	a.mu.Unlock()
	return plugin.ShowToastMsgResult{Success: true}
}
func (a *iconifyBridgeAPI) UpdateResult(_ context.Context, result plugin.UpdatableResult) bool {
	a.mu.Lock()
	if result.Title != nil {
		a.updates = append(a.updates, *result.Title)
	}
	a.mu.Unlock()
	return true
}
func (a *iconifyBridgeAPI) RefreshQuery(context.Context, plugin.RefreshQueryParam) {
	a.mu.Lock()
	a.refreshes++
	a.mu.Unlock()
}

// HttpFetch answers the registry lookups the plugin makes before it starts the real download.
func (a *iconifyBridgeAPI) HttpFetch(_ context.Context, option plugin.HttpFetchOption) plugin.HttpFetchResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if option.URL == "https://registry.npmjs.org/@iconify/json/latest" {
		a.metadataHit++
		body, _ := json.Marshal(map[string]any{
			"version": "2.2.0",
			"dist":    map[string]string{"tarball": a.tarballURL, "integrity": a.integrity},
		})
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: string(body)}
	}
	if option.URL == a.tarballURL {
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Headers: map[string]string{"Content-Length": strconv.Itoa(a.size)}}
	}
	return plugin.HttpFetchResult{ErrMsg: "unexpected url " + option.URL}
}

func (a *iconifyBridgeAPI) snapshot() (copied, toasts []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.copied...), append([]string(nil), a.toasts...)
}

func iconifyFixtureTarball(t *testing.T) []byte {
	t.Helper()
	files := map[string]string{
		"package/package.json": `{"name":"@iconify/json"}`,
		"package/chars.json":   `{"ignored":true}`,
		"package/json/mdi.json": `{
			"prefix": "mdi", "width": 24, "height": 24,
			"icons": {
				"home": {"body": "<path fill=\"currentColor\" d=\"M10 20v-6h4v6\"/>"},
				"home-outline": {"body": "<path fill=\"currentColor\" d=\"M3 3\"/>"}
			},
			"aliases": {"house": {"parent": "home", "hFlip": true}, "broken": {"parent": "nowhere"}}
		}`,
		"package/json/noto.json": `{
			"prefix": "noto", "width": 32, "height": 32,
			"icons": {
				"house": {"body": "<path fill=\"#ff0000\" d=\"M1 1\"/>"},
				"dog": {"body": "<path fill=\"#00aa00\" d=\"M2 2\"/>"}
			}
		}`,
	}
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(gz)
	for name, body := range files {
		require.NoError(t, writer.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}))
		_, err := writer.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	require.NoError(t, gz.Close())
	return buffer.Bytes()
}

func TestWasmIconifyDownloadIndexSearchAndTools(t *testing.T) {
	initTestWoxDirs(t)
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Iconify"))
	require.NoError(t, err)
	wasmPath := filepath.Join(root, "target", "wasm32-wasip1", "release", "wox_plugin_iconify.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("iconify wasm binary not built at %s", wasmPath)
	}
	manifest, err := os.ReadFile(filepath.Join(root, "plugin.json"))
	require.NoError(t, err)
	var metadata plugin.Metadata
	require.NoError(t, json.Unmarshal(manifest, &metadata))
	require.NoError(t, metadata.ValidatePermissions())
	require.Len(t, metadata.PluginTools, 2)

	archive := iconifyFixtureTarball(t)
	sum := sha512.Sum512(archive)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) }))
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	require.NoError(t, err)
	// Only the download itself reaches the fixture server, so only it needs permission.
	metadata.Permissions.Network = append(metadata.Permissions.Network, parsed.Host)

	pluginDir := t.TempDir()
	wasmBytes, err := os.ReadFile(wasmPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, metadata.Entry), wasmBytes, 0o644))
	inst := &plugin.Instance{Metadata: metadata, PluginDirectory: pluginDir}
	t.Cleanup(func() {
		plugin.CancelPluginDownloads(metadata.Id)
		plugin.ClosePluginArchives(metadata.Id)
		plugin.ClosePluginDBs(metadata.Id)
	})
	bridge := &iconifyBridgeAPI{
		APIImpl:    plugin.NewAPI(inst).(*plugin.APIImpl),
		inst:       inst,
		t:          t,
		tarballURL: server.URL + "/json.tgz",
		integrity:  "sha512-" + base64.StdEncoding.EncodeToString(sum[:]),
		size:       len(archive),
	}

	ctx := context.Background()
	load := func() *WasmPlugin {
		host := &WasmHost{maxMemoryPages: defaultMaxMemoryPages}
		require.NoError(t, host.Start(ctx))
		t.Cleanup(func() { host.Stop(context.Background()) })
		loaded, loadErr := host.LoadPlugin(ctx, metadata, pluginDir)
		require.NoError(t, loadErr)
		wp := loaded.(*WasmPlugin)
		require.NoError(t, wp.InitWithError(ctx, plugin.InitParams{API: bridge, PluginDirectory: pluginDir}))
		return wp
	}
	wp := load()
	queryID := 0
	query := func(wp *WasmPlugin, search string, refinements map[string]string) plugin.QueryResponse {
		queryID++
		resp, queryErr := wp.QueryWithError(ctx, plugin.Query{
			Id: "q" + strconv.Itoa(queryID), SessionId: "s", Type: plugin.QueryTypeInput, Search: search, Refinements: refinements,
		})
		require.NoError(t, queryErr)
		return resp
	}
	ids := func(resp plugin.QueryResponse) []string {
		var out []string
		for _, result := range resp.Results {
			out = append(out, result.Id)
		}
		return out
	}

	// 1. Before the catalog exists, the only result offers to download it.
	offer := query(wp, "home", nil)
	require.Len(t, offer.Results, 1)
	assert.Equal(t, "iconify-catalog-status", offer.Results[0].Id)
	assert.Equal(t, "download_title", offer.Results[0].Title)
	require.Len(t, offer.Results[0].Actions, 1)

	// 2. Running the action downloads, verifies and indexes in the background.
	download := offer.Results[0].Actions[0]
	wp.CreateActionProxy(download.Id)(ctx, plugin.ActionContext{ResultId: offer.Results[0].Id, HostCallbackId: download.HostCallbackId})
	require.Eventually(t, func() bool {
		_, toasts := bridge.snapshot()
		for _, toast := range toasts {
			if toast == "i18n:download_ready_title" {
				return true
			}
		}
		return false
	}, 20*time.Second, 50*time.Millisecond, "catalog should become ready")
	cacheDir, err := util.GetLocation().EnsurePluginCacheDirectory(metadata.Id)
	require.NoError(t, err)
	_, statErr := os.Stat(filepath.Join(cacheDir, "downloads", "iconify-json.tgz"))
	assert.True(t, os.IsNotExist(statErr), "the archive is deleted after indexing")
	bridge.mu.Lock()
	assert.Positive(t, bridge.refreshes, "the open search is refreshed once icons are ready")
	assert.Contains(t, bridge.updates, "progress_indexing_title")
	bridge.mu.Unlock()

	// 3. Search is local and ranks exact names first.
	found := query(wp, "home", nil)
	assert.Equal(t, []string{"mdi:home", "mdi:home-outline"}, ids(found))
	require.NotNil(t, found.Layout.GridLayout)
	assert.Equal(t, 10, found.Layout.GridLayout.Columns)
	require.Len(t, found.Refinements, 1)
	assert.Equal(t, "palette", found.Refinements[0].Id)
	assert.Contains(t, found.Results[0].Icon.ImageData, "var(--wox-theme-icon-color)")
	assert.Equal(t, int64(100), int64(found.Results[0].Score))

	// 4. A trailing color recolors the previews and is remembered by the actions.
	colored := query(wp, "home #ff0000", nil)
	require.NotEmpty(t, colored.Results)
	assert.Contains(t, colored.Results[0].Icon.ImageData, `fill="#ff0000"`)
	assert.Equal(t, "#ff0000", colored.Results[0].Actions[0].ContextData["color"])

	// 5. The palette refinement splits colorful from monochrome icons.
	assert.Equal(t, []string{"mdi:house", "noto:house"}, ids(query(wp, "house", nil)))
	assert.Equal(t, []string{"noto:house"}, ids(query(wp, "house", map[string]string{"palette": "color"})))
	assert.Equal(t, []string{"mdi:house"}, ids(query(wp, "house", map[string]string{"palette": "mono"})))
	assert.Equal(t, []string{"noto:dog", "noto:house"}, ids(query(wp, "noto:", map[string]string{"palette": "color"})), "prefix queries list one set")
	assert.Empty(t, ids(query(wp, "", nil)))

	// 6. Copy actions hand over the SVG (with the alias flip applied), URL and name.
	house := query(wp, "mdi:house", nil).Results[0]
	require.Len(t, house.Actions, 3)
	for _, action := range house.Actions {
		wp.CreateActionProxy(action.Id)(ctx, plugin.ActionContext{ResultId: house.Id, HostCallbackId: action.HostCallbackId, ContextData: action.ContextData})
	}
	copied, _ := bridge.snapshot()
	require.Len(t, copied, 3)
	assert.Contains(t, copied[0], "scale(-1 1)")
	assert.Equal(t, "https://api.iconify.design/mdi/house.svg", copied[1])
	assert.Equal(t, "mdi:house", copied[2])

	// 7. Static plugin tools answer from the same catalog.
	search := wp.InvokeManifestTool(ctx, "search_icons", plugin.InvokePluginToolHandlerOption{Arguments: map[string]any{"query": "house", "limit": 1}})
	require.Nil(t, search.Error)
	assert.Equal(t, []any{"mdi:house"}, search.Output["icons"])
	get := wp.InvokeManifestTool(ctx, "get_icon", plugin.InvokePluginToolHandlerOption{Arguments: map[string]any{"name": "NOTO:House", "color": "red"}})
	require.Nil(t, get.Error)
	assert.Equal(t, "noto:house", get.Output["name"])
	assert.Contains(t, get.Output["svg"], `fill="#ff0000"`)
	missing := wp.InvokeManifestTool(ctx, "get_icon", plugin.InvokePluginToolHandlerOption{Arguments: map[string]any{"name": "mdi:nothing"}})
	require.NotNil(t, missing.Error)
	assert.Equal(t, "ICON_NOT_FOUND", missing.Error.Code)
	invalid := wp.InvokeManifestTool(ctx, "get_icon", plugin.InvokePluginToolHandlerOption{Arguments: map[string]any{"name": "nocolon"}})
	require.NotNil(t, invalid.Error)
	assert.Equal(t, "INVALID_ARGUMENTS", invalid.Error.Code)
	badColor := wp.InvokeManifestTool(ctx, "get_icon", plugin.InvokePluginToolHandlerOption{Arguments: map[string]any{"name": "mdi:home", "color": "javascript"}})
	require.NotNil(t, badColor.Error)
	assert.Equal(t, "INVALID_ARGUMENTS", badColor.Error.Code)

	// 8. A fresh process finds the finished index on disk without downloading again.
	fresh := load()
	assert.Equal(t, []string{"mdi:home", "mdi:home-outline"}, ids(query(fresh, "home", nil)))
}
