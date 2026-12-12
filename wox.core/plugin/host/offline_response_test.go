package host

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"wox/database"
	"wox/network"
	"wox/plugin"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
)

// TestOfflineCallbackGetsError verifies rejection is delivered before host shutdown.
func TestOfflineCallbackGetsError(t *testing.T) {
	host, received, _ := newPluginRequestPeer(t)
	network.Default.SetOffline(true)
	host.handleRequestFromPlugin(context.Background(), JsonRpcRequest{Id: "offline-request", Method: "ignored"})
	select {
	case response := <-received:
		if response.Id != "offline-request" || response.Error != network.ErrOffline.Error() {
			t.Fatalf("unexpected response: %+v", response)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("offline request was dropped")
	}
}

// TestOfflineAllowsResultRelease keeps local cleanup available without allowing plugin execution.
func TestOfflineAllowsResultRelease(t *testing.T) {
	host, _, requests := newPluginRequestPeer(t)
	network.Default.SetOffline(true)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, "silent-session"), "query")
	metadata := plugin.Metadata{Id: "owner", Name: "Test"}
	if _, err := host.invokeMethod(ctx, metadata, "query", nil); !errors.Is(err, network.ErrOffline) {
		t.Fatalf("ordinary query bypassed offline mode: %v", err)
	}
	if _, err := host.invokeMethod(ctx, metadata, "releaseQueryResults", nil); err != nil {
		t.Fatalf("offline cleanup failed: %v", err)
	}
	select {
	case request := <-requests:
		if request.Method != "releaseQueryResults" || request.SessionId != "silent-session" || request.QueryId != "query" {
			t.Fatalf("unexpected cleanup request: %+v", request)
		}
	case <-ctx.Done():
		t.Fatal("cleanup was not delivered")
	}
	if host.requestMap.Len() != 0 {
		t.Fatal("completed cleanup retained its RPC waiter")
	}
}

type stubRestoreHost struct {
	runtime plugin.Runtime
	ipcHost *IPCHost
	started bool
}

func (s *stubRestoreHost) GetRuntime(context.Context) plugin.Runtime { return s.runtime }
func (s *stubRestoreHost) Start(context.Context) error               { s.started = true; return nil }
func (s *stubRestoreHost) Stop(context.Context)                      { s.started = false }
func (s *stubRestoreHost) IsStarted(context.Context) bool            { return s.started }
func (s *stubRestoreHost) RuntimeStatus(context.Context) plugin.RuntimeHostStatus {
	return plugin.RuntimeHostStatus{}
}
func (s *stubRestoreHost) LoadPlugin(_ context.Context, metadata plugin.Metadata, _ string) (plugin.Plugin, error) {
	return NewIPCPlugin(metadata, s.ipcHost), nil
}
func (s *stubRestoreHost) UnloadPlugin(context.Context, plugin.Metadata) {}

type restoreLifetimeUI struct {
	leaseFixtureUI
	updated chan struct{}
}

func (u *restoreLifetimeUI) UpdateResult(context.Context, interface{}) bool {
	select {
	case u.updated <- struct{}{}:
	default:
	}
	return true
}

// TestRestoreQueryResultReleasesHostCallbacks verifies restoreQueryResult joins QueryResultLifetime
// so host-retained preview/action callbacks are released via releaseQueryResults when results evict.
func TestRestoreQueryResultReleasesHostCallbacks(t *testing.T) {
	const fixtureEnv = "WOX_TEST_RESTORE_LIFETIME"
	if os.Getenv(fixtureEnv) == "1" {
		runRestoreQueryResultLifetimeFixture(t)
		return
	}
	root := t.TempDir()
	self, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.Command(self, "-test.run=^TestRestoreQueryResultReleasesHostCallbacks$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), fixtureEnv+"=1", util.TestWoxDataDirEnv+"="+root, util.TestUserDataDirEnv+"="+filepath.Join(root, "user"))
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
}

func runRestoreQueryResultLifetimeFixture(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	require.NoError(t, util.GetLocation().Init())
	require.NoError(t, database.Init(ctx))
	require.NoError(t, database.GetDB().AutoMigrate(&database.HomepageRecord{}))

	requests := make(chan JsonRpcRequest, 16)
	host, peer := newIPCTestPeer(t)
	go func() {
		for {
			data, err := readFrame(peer.conn, maxHostFrame)
			if err != nil {
				return
			}
			var rpc JsonRpcRequest
			if json.Unmarshal(data, &rpc) != nil {
				return
			}
			requests <- rpc
			resp := JsonRpcResponse{Id: rpc.Id, Method: rpc.Method, Type: JsonRpcTypeResponse}
			if rpc.Method == "restoreQueryResult" {
				resp.Result = plugin.QueryResult{
					IdentityKey: "stock-1",
					Title:       "Live Quote",
					Actions:     []plugin.QueryResultAction{{Id: "open", Name: "Open", IsDefault: true}},
				}
			}
			if writeTestRPC(peer, resp) != nil {
				return
			}
		}
	}()
	const stubRuntime = plugin.Runtime("stub-ipc-restore")
	pool := plugin.NewProcessPool(func() plugin.Host {
		return &stubRestoreHost{runtime: stubRuntime, ipcHost: host}
	})
	plugin.AllHosts = append(plugin.AllHosts, pool)
	defer pool.Stop(context.Background())

	ui := &restoreLifetimeUI{updated: make(chan struct{}, 4)}
	manager := plugin.GetPluginManager()
	manager.AttachUI(ui)
	defer manager.AttachUI(nil)

	meta := plugin.Metadata{
		Id:        "ipc-restore",
		Name:      "IPCRestore",
		Runtime:   string(stubRuntime),
		Lifecycle: &plugin.LifecycleDeclaration{Mode: plugin.LifecycleOnDemand},
	}
	require.NoError(t, manager.LoadRuntimePlugin(ctx, meta))
	inst := manager.GetPluginInstanceById(meta.Id)
	require.NotNil(t, inst)
	defer manager.UnloadPlugin(context.Background(), inst)

	hp := setting.GetSettingManager()
	require.NoError(t, hp.AddHomepageItem(ctx, setting.HomepageItem{
		Hash:        "ipc-restore-item",
		PluginID:    meta.Id,
		IdentityKey: "stock-1",
		Title:       "Cached Quote",
		IsDynamic:   true,
	}))

	_ = manager.QueryHomepage(ctx, "hp-session", "hp-query")

	var restoreReq JsonRpcRequest
	for restoreReq.Method != "restoreQueryResult" {
		select {
		case rpc := <-requests:
			if rpc.Method == "restoreQueryResult" {
				restoreReq = rpc
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for restoreQueryResult RPC")
		}
	}
	require.True(t, restoreReq.ManagedQuery, "restoreQueryResult must participate in QueryResultLifetime")
	require.Equal(t, "hp-session", restoreReq.SessionId)
	require.Equal(t, "hp-query", restoreReq.QueryId)

	// Wait until dynamic refresh finishes updating the row so deferred lifetime registration has run.
	select {
	case <-ui.updated:
	case <-ctx.Done():
		t.Fatal("timed out waiting for UpdateResult after restoreQueryResult")
	}

	manager.ClearSessionState(ctx, "hp-session")

	for {
		select {
		case rpc := <-requests:
			if rpc.Method == "releaseQueryResults" {
				require.Equal(t, "hp-session", rpc.SessionId)
				require.Equal(t, "hp-query", rpc.QueryId)
				require.Equal(t, meta.Id, rpc.PluginId)
				return
			}
		case <-ctx.Done():
			t.Fatal("timed out waiting for releaseQueryResults RPC after ClearSessionState")
		}
	}
}
