package wasm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wox/common/widget"
	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func wasmFixturePath(t testing.TB, name string) string {
	t.Helper()
	p := filepath.Join("..", "..", "..", "..", "wox.plugin.rust", "target", "wasm32-wasip1", "release", name)
	abs, err := filepath.Abs(p)
	require.NoError(t, err)
	if _, statErr := os.Stat(abs); statErr != nil {
		t.Fatalf("compiled wasm fixture %s not found; run cargo build --target wasm32-wasip1 --release: %v", abs, statErr)
	}
	return abs
}

func initTestWoxDirs(t testing.TB) {
	t.Helper()
	// Keep process-wide log handles outside the fixture's TempDir on Windows.
	util.GetLogger()
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	require.NoError(t, util.GetLocation().Init())
}

func stageWasmPluginDir(t testing.TB, wasmSrc string, entryName string) string {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile(wasmSrc)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, entryName), data, 0o600))
	return dir
}

func loadFixturePlugin(t testing.TB, maxPages uint32, network []string, capabilities ...plugin.PluginCapability) (*WasmHost, *WasmPlugin, *plugin.Instance) {
	t.Helper()
	initTestWoxDirs(t)
	ctx := context.Background()
	dir := stageWasmPluginDir(t, wasmFixturePath(t, "test_fixture_wasm.wasm"), "fixture.wasm")

	meta := plugin.Metadata{
		Id:      "wasm-fixture-test",
		Name:    "WASM Fixture",
		Runtime: string(plugin.PLUGIN_RUNTIME_WASM),
		Entry:   "fixture.wasm",
		Permissions: &plugin.MetadataPermissions{
			Network:      network,
			Capabilities: capabilities,
		},
	}
	instance := &plugin.Instance{
		Metadata:        meta,
		PluginDirectory: dir,
	}
	instance.API = plugin.NewAPI(instance)

	host := &WasmHost{maxMemoryPages: maxPages}
	require.NoError(t, host.Start(ctx))
	t.Cleanup(func() { host.Stop(context.Background()) })

	loaded, err := host.LoadPlugin(ctx, meta, dir)
	require.NoError(t, err)
	wp := loaded.(*WasmPlugin)
	require.NoError(t, wp.InitWithError(ctx, plugin.InitParams{
		API:             instance.API,
		PluginDirectory: dir,
	}))
	return host, wp, instance
}

func serverHostPort(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	return u.Host
}

// Exercise the unified request and response wire format with only the in-tree guest.
func TestWasmUnifiedRefresh(t *testing.T) {
	_, wp, _ := loadFixturePlugin(t, 1024, nil)
	card := func(id, region string, surface plugin.RefreshSurface, reason widget.Reason) plugin.RefreshWidget {
		return plugin.RefreshWidget{
			Request: widget.Request{InstanceId: id, WidgetId: "region", Settings: map[string]string{"region": region}},
			Surface: surface, Reason: reason,
		}
	}
	home := card("home", "west", plugin.RefreshHomepage, widget.Background)
	desk := card("desk", "west", plugin.RefreshDesktop, widget.Interval)
	other := card("other", "east", plugin.RefreshDesktop, widget.Interval)
	scheduled := card("scheduled", "default", plugin.RefreshHomepage, widget.Background)
	ctx := plugin.WithBackgroundSchedule(t.Context())
	result, err := wp.Refresh(ctx, plugin.RefreshOption{
		Scheduled: true, Widgets: []plugin.RefreshWidget{home},
		Candidates: []plugin.RefreshWidget{desk, other, scheduled},
	})
	require.NoError(t, err)
	require.Len(t, result.Snapshots, 3)
	for i, expected := range []struct{ id, region, description string }{
		{"home", "west", "Homepage Background"},
		{"desk", "west", "Desktop Interval"},
		{"scheduled", "default", "Homepage Background"},
	} {
		snap := result.Snapshots[i]
		require.NoError(t, snap.Validate(widget.Status))
		require.Equal(t, expected.id, snap.InstanceId)
		require.Equal(t, expected.region, snap.Status.Title)
		require.Equal(t, expected.description, snap.Status.Description)
	}
	desk.Reason = widget.Manual
	result, err = wp.Refresh(t.Context(), plugin.RefreshOption{
		Widgets: []plugin.RefreshWidget{desk}, Candidates: []plugin.RefreshWidget{scheduled},
	})
	require.NoError(t, err)
	require.Len(t, result.Snapshots, 1)
	require.Equal(t, "desk", result.Snapshots[0].InstanceId)
	require.NotNil(t, result.Snapshots[0].Status)
	require.Equal(t, "Desktop Manual", result.Snapshots[0].Status.Description)
}

func TestWasmWidgets(t *testing.T) {
	_, wp, _ := loadFixturePlugin(t, 1024, nil)
	ctx := context.Background()
	request := widget.Request{InstanceId: "local-id", WidgetId: "region", Settings: map[string]string{"region": "west"}}
	result, err := wp.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{Reason: widget.Open, Instances: []widget.Request{request}})
	require.NoError(t, err)
	require.Len(t, result.Snapshots, 1)
	snapshot := result.Snapshots[0]
	require.NoError(t, snapshot.Validate(widget.Status))
	require.Equal(t, request.InstanceId, snapshot.InstanceId)
	require.Equal(t, "west", snapshot.Status.Title)
	require.Len(t, snapshot.Actions, 1)
	action, err := wp.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: request, ActionId: snapshot.Actions[0].Id})
	require.NoError(t, err)
	require.True(t, action.Success)
}

type recordingAPI struct {
	plugin.API
	copiedTexts []string
}

func (r *recordingAPI) Copy(ctx context.Context, params plugin.CopyParams) {
	if r.API != nil {
		// Delegate to real APIImpl if we want capability check, but avoid touching system clipboard when allowed:
		r.copiedTexts = append(r.copiedTexts, params.Text)
	}
}

func TestWasmIntegrationSandboxNetworkFSAndEnv(t *testing.T) {
	t.Setenv("WOX_SECRET_ENV_SHOULD_NOT_LEAK", "super-secret-value")

	allowedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "hello:%s", r.URL.Path)
	}))
	defer allowedSrv.Close()

	blockedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "secret-target")
	}))
	defer blockedSrv.Close()

	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, blockedSrv.URL+"/escape", http.StatusFound)
	}))
	defer redirectSrv.Close()

	_, wp, _ := loadFixturePlugin(t, 1024, []string{serverHostPort(t, allowedSrv), serverHostPort(t, redirectSrv)})
	ctx := context.Background()

	// 1. Allowed network domain succeeds
	resp, err := wp.QueryWithError(ctx, plugin.Query{Id: "q1", SessionId: "s1", Search: "fetch " + allowedSrv.URL + "/ok"})
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "OK 200: hello:/ok", resp.Results[0].Title)

	// 2. Unauthorized network domain is hard-blocked
	resp, err = wp.QueryWithError(ctx, plugin.Query{Id: "q2", SessionId: "s1", Search: "fetch " + blockedSrv.URL + "/nope"})
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.Contains(t, resp.Results[0].Title, "PermissionDenied")

	// 3. Redirect from allowed domain to disallowed domain is hard-blocked per hop
	resp, err = wp.QueryWithError(ctx, plugin.Query{Id: "q3", SessionId: "s1", Search: "fetch " + redirectSrv.URL + "/hop"})
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.Contains(t, resp.Results[0].Title, "PermissionDenied")

	// 4. Batch fetch with SaveToCache writes files into Core-managed plugin cache
	resp, err = wp.QueryWithError(ctx, plugin.Query{Id: "q4", SessionId: "s1", Search: fmt.Sprintf("batch %s/a,%s/b", allowedSrv.URL, allowedSrv.URL)})
	require.NoError(t, err)
	require.Len(t, resp.Results, 2)
	for _, r := range resp.Results {
		data, readErr := os.ReadFile(r.Title)
		require.NoError(t, readErr)
		assert.True(t, strings.HasPrefix(string(data), "hello:/"))
	}

	// 5. Host filesystem access is denied
	resp, err = wp.QueryWithError(ctx, plugin.Query{Id: "q5", SessionId: "s1", Search: "fs_read /etc/hosts"})
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.True(t, strings.HasPrefix(resp.Results[0].Title, "FS_DENIED:"), resp.Results[0].Title)

	// 6. Host environment variables are never leaked
	resp, err = wp.QueryWithError(ctx, plugin.Query{Id: "q6", SessionId: "s1", Search: "env_dump"})
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "ENV_COUNT:0", resp.Results[0].Title)
}

func TestWasmIntegrationInfiniteLoopInterruptAndRecovery(t *testing.T) {
	host, wp, _ := loadFixturePlugin(t, 1024, nil)

	// Run infinite loop with short ctx timeout -> must interrupt cleanly via WithCloseOnContextDone
	spinCtx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := wp.QueryWithError(spinCtx, plugin.Query{Id: "spin", SessionId: "s1", Search: "spin"})
	elapsed := time.Since(start)
	require.Error(t, err)
	assert.Less(t, elapsed, 2*time.Second)

	// Subsequent query transparently re-instantiates a clean module and succeeds
	resp, err := wp.QueryWithError(context.Background(), plugin.Query{Id: "after", SessionId: "s1", Search: "hello"})
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "echo:hello", resp.Results[0].Title)
	assert.Greater(t, host.InProcessMemoryBytes(), uint64(0))
}

func TestWasmIntegrationMemoryLimitAndRelease(t *testing.T) {
	// Cap memory at 128 pages (8 MiB) so the 256 MiB OOM test traps safely
	host, wp, _ := loadFixturePlugin(t, 128, nil)
	ctx := context.Background()

	_, err := wp.QueryWithError(ctx, plugin.Query{Id: "oom", SessionId: "s1", Search: "oom"})
	require.Error(t, err)

	// Module recovers on next query
	resp, err := wp.QueryWithError(ctx, plugin.Query{Id: "ok", SessionId: "s1", Search: "recovered"})
	require.NoError(t, err)
	assert.Equal(t, "echo:recovered", resp.Results[0].Title)
	assert.Greater(t, host.InProcessMemoryBytes(), uint64(0))

	// UnloadPlugin releases all WASM linear memory
	host.UnloadPlugin(ctx, plugin.Metadata{Id: "wasm-fixture-test"})
	assert.Zero(t, host.InProcessMemoryBytes())
	assert.False(t, host.IsStarted(ctx))
}

func TestWasmRecoveryReplacesCallbackSubscriptions(t *testing.T) {
	_, wp, instance := loadFixturePlugin(t, 1024, nil)
	ctx := context.Background()
	for range 2 {
		previous := instance.Callbacks().SettingChangeCallbacks
		require.Len(t, previous, 2)
		spinCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		_, err := wp.QueryWithError(spinCtx, plugin.Query{Search: "spin"})
		cancel()
		require.ErrorIs(t, err, context.DeadlineExceeded)

		query := plugin.Query{Search: "setting_changes"}
		result, err := wp.QueryWithError(ctx, query)
		require.NoError(t, err)
		require.Len(t, result.Results, 1)
		require.Equal(t, "0", result.Results[0].Title)
		current := instance.Callbacks().SettingChangeCallbacks
		require.Len(t, current, 2)
		// An event may have captured the old subscriptions before recovery.
		for _, callback := range previous {
			callback(ctx, "theme", "dark")
		}
		for _, callback := range current {
			callback(ctx, "theme", "dark")
		}
		result, err = wp.QueryWithError(ctx, query)
		require.NoError(t, err)
		require.Len(t, result.Results, 1)
		require.Equal(t, "11", result.Results[0].Title)
	}
}

func TestWasmIntegrationProcessPoolWithoutStandbyAndCapabilities(t *testing.T) {
	initTestWoxDirs(t)
	ctx := context.Background()
	dir := stageWasmPluginDir(t, wasmFixturePath(t, "test_fixture_wasm.wasm"), "fixture.wasm")

	pool := plugin.NewProcessPoolWithoutStandby(newWasmHost)
	require.NoError(t, pool.Start(ctx))
	assert.Zero(t, pool.ProcessID())

	// Without clipboard_write capability: APIImpl denies Copy
	deniedInst := &plugin.Instance{
		Metadata: plugin.Metadata{
			Id:      "cap-denied",
			Runtime: string(plugin.PLUGIN_RUNTIME_WASM),
			Entry:   "fixture.wasm",
		},
		PluginDirectory: dir,
	}
	assert.False(t, deniedInst.HasCapability(plugin.PluginCapabilityClipboardWrite))

	// With clipboard_write capability: action callback executes through WASM proxy
	allowedInst := &plugin.Instance{
		Metadata: plugin.Metadata{
			Id:      "cap-allowed",
			Runtime: string(plugin.PLUGIN_RUNTIME_WASM),
			Entry:   "fixture.wasm",
			Permissions: &plugin.MetadataPermissions{
				Capabilities: []plugin.PluginCapability{plugin.PluginCapabilityClipboardWrite},
			},
		},
		PluginDirectory: dir,
	}
	assert.True(t, allowedInst.HasCapability(plugin.PluginCapabilityClipboardWrite))
	rec := &recordingAPI{API: plugin.NewAPI(allowedInst)}
	allowedInst.API = rec

	host := newWasmHost().(*WasmHost)
	require.NoError(t, host.Start(ctx))
	defer host.Stop(ctx)
	loaded, err := host.LoadPlugin(ctx, allowedInst.Metadata, dir)
	require.NoError(t, err)
	wp := loaded.(*WasmPlugin)
	require.NoError(t, wp.InitWithError(ctx, plugin.InitParams{API: rec, PluginDirectory: dir}))

	resp, err := wp.QueryWithError(ctx, plugin.Query{Id: "act-q", SessionId: "s1", Search: "action"})
	require.NoError(t, err)
	require.Len(t, resp.Results, 1)
	require.Len(t, resp.Results[0].Actions, 1)

	proxy := wp.CreateActionProxy(resp.Results[0].Actions[0].Id)
	proxy(ctx, plugin.ActionContext{ResultId: resp.Results[0].Id, ResultActionId: resp.Results[0].Actions[0].Id})
	assert.Equal(t, []string{"copied-from-wasm"}, rec.copiedTexts)
}

func TestWasmIntegrationForwardBackwardCompat(t *testing.T) {
	_, wp, _ := loadFixturePlugin(t, 1024, nil)
	ctx := context.Background()

	// Send unknown enum Type and extra fields directly via callGuest -> guest must ignore unknown fields cleanly
	raw, err := wp.callGuest(ctx, "query", map[string]any{
		"Id":                    "compat-1",
		"SessionId":             "s1",
		"Type":                  "future_query_type",
		"Search":                "compat",
		"UnknownFutureProperty": map[string]any{"v": 99},
	})
	require.NoError(t, err)
	var resp plugin.QueryResponse
	require.NoError(t, json.Unmarshal(raw, &resp))
	require.Len(t, resp.Results, 1)
	assert.Equal(t, "compat:compat-1", resp.Results[0].Title)
	assert.Equal(t, "type:Unknown", resp.Results[0].SubTitle)
}

// Reuse the compiled fixture to isolate guest creation, growth and teardown.
// Touch each new OS page so demand paging isn't mistaken for free memory.
func BenchmarkWasmMemoryGrowth(b *testing.B) {
	_, wp, _ := loadFixturePlugin(b, defaultMaxMemoryPages, nil)
	ctx := b.Context()
	stride := uint32(os.Getpagesize())
	wp.callGate <- struct{}{}
	defer func() { <-wp.callGate }()
	wp.modMu.Lock()
	defer wp.modMu.Unlock()
	wp.closeGuestLocked()
	b.ReportAllocs()
	for b.Loop() {
		if err := wp.instantiateGuestLocked(ctx); err != nil {
			b.Fatal(err)
		}
		mem := wp.mod.Memory()
		for range 16 {
			start := mem.Size()
			if _, ok := mem.Grow(16); !ok {
				b.Fatal("failed to grow memory by 1 MiB")
			}
			end := mem.Size()
			for offset := start; offset < end; offset += stride {
				if !mem.WriteByte(offset, 1) {
					b.Fatal("new page is not writable")
				}
			}
		}
		wp.closeGuestLocked()
	}
}

// Measure repeated background wakeups with a warm disk cache and a fresh guest.
func BenchmarkWasmWidgetWakeup(b *testing.B) {
	host, _, instance := loadFixturePlugin(b, defaultMaxMemoryPages, nil)
	ctx := b.Context()
	host.Stop(ctx)
	option := widget.GetWidgetSnapshotsOption{Reason: widget.Background, Instances: []widget.Request{
		{InstanceId: "local-id", WidgetId: "region", Settings: map[string]string{"region": "west"}},
	}}
	b.ReportAllocs()
	for b.Loop() {
		require.NoError(b, host.Start(ctx))
		loaded, err := host.LoadPlugin(ctx, instance.Metadata, instance.PluginDirectory)
		require.NoError(b, err)
		wp := loaded.(*WasmPlugin)
		require.NoError(b, wp.InitWithError(ctx, plugin.InitParams{API: instance.API, PluginDirectory: instance.PluginDirectory}))
		result, err := wp.GetWidgetSnapshots(ctx, option)
		require.NoError(b, err)
		require.Len(b, result.Snapshots, 1)
		host.Stop(ctx)
	}
}
