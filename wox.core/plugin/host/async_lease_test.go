package host

import (
	"context"
	"fmt"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"wox/common"
	"wox/database"
	"wox/plugin"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
)

type leaseFixtureUI struct{ common.UI }

func (leaseFixtureUI) ShowToast(context.Context, common.ToastMsg) {}

func (leaseFixtureUI) GetActiveWindowSnapshot(context.Context) common.ActiveWindowSnapshot {
	return common.ActiveWindowSnapshot{}
}

func (leaseFixtureUI) UpdateResult(context.Context, interface{}) bool {
	return true
}

// TestAsyncActionLease starts the staged hosts with isolated Wox data. The fixture cannot ask
// for a lease until the dispatch RPC has returned to Go.
func TestAsyncActionLease(t *testing.T) {
	const fixtureEnv = "WOX_TEST_ASYNC_LEASE_RUNTIME"
	if runtime := os.Getenv(fixtureEnv); runtime != "" {
		runAsyncLeaseFixture(t, runtime)
		return
	}
	for _, runtime := range []string{"nodejs", "python"} {
		t.Run(runtime, func(t *testing.T) {
			executable := "node"
			bundle := "node-host.cjs"
			if runtime == "python" {
				executable = os.Getenv("WOX_TEST_PYTHON")
				bundle = "python-host.pyz"
			}
			if executable == "" {
				t.Skip("set WOX_TEST_PYTHON to run the Python bundle")
			}
			path, err := exec.LookPath(executable)
			if err != nil {
				t.Skip(err)
			}
			data, err := os.ReadFile(filepath.Join("../../resource/hosts", bundle))
			if os.IsNotExist(err) {
				t.Skip("build release host first")
			}
			require.NoError(t, err)
			root := t.TempDir()
			dir := filepath.Join(root, "hosts")
			require.NoError(t, os.MkdirAll(dir, 0700))
			require.NoError(t, os.WriteFile(filepath.Join(dir, bundle), data, 0600))
			self, err := os.Executable()
			require.NoError(t, err)
			cmd := exec.Command(self, "-test.run=^TestAsyncActionLease$", "-test.timeout=35s")
			cmd.Env = append(os.Environ(), fixtureEnv+"="+runtime, "WOX_TEST_LEASE_EXE="+path, util.TestWoxDataDirEnv+"="+root, util.TestUserDataDirEnv+"="+filepath.Join(root, "user"))
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, "%s", out)
		})
	}
}

func runAsyncLeaseFixture(t *testing.T, runtime string) {
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()
	require.NoError(t, util.GetLocation().Init())
	require.NoError(t, database.Init(ctx))
	settings := setting.GetSettingManager().GetWoxSetting(ctx)
	dir := util.GetLocation().GetWoxDataDirectory()
	t.Cleanup(func() {
		if t.Failed() {
			items, err := setting.GetSettingManager().GetHomepageItems(context.Background(), 5)
			t.Logf("MRU records=%+v err=%v", items, err)
			log, _ := os.ReadFile(filepath.Join(util.GetLocation().GetLogDirectory(), "wox.log"))
			for _, line := range strings.Split(string(log), "\n") {
				if strings.Contains(line, "panic") || strings.Contains(line, "failed") {
					t.Log(line)
				}
			}
		}
	})

	entry := "fixture.cjs"
	source := `const fs=require('node:fs'), path=require('node:path');
module.exports.plugin={
 async init(ctx,p){this.api=p.API;await this.api.OnMRURestore(ctx,async()=>({Title:"Row",Actions:[{Name:"Name",Type:"form",OnSubmit:async(ctx,a)=>{
 fs.writeFileSync(path.join(__dirname,"submitted"),ctx.Values.SessionId+" "+a.Values.name)
 }}]}))},
 async query(){return [{Title:"Row",Actions:[{Name:"Run",Action:async (ctx)=>{
   while(!fs.existsSync(path.join(__dirname,"dispatch-returned"))) await new Promise(r=>setTimeout(r,10));
   const result=await this.api.AcquireKeepAlive(ctx,{Reason:"after dispatch"});
   fs.writeFileSync(path.join(__dirname,"lease-result"),JSON.stringify(result));
 }}]}]}
}`
	if runtime == "python" {
		require.NoError(t, settings.CustomPythonPath.Set(os.Getenv("WOX_TEST_LEASE_EXE")))
		entry = "fixture.py"
		source = `import asyncio
from pathlib import Path
from wox_plugin import AcquireKeepAliveOption, Result, ResultAction, ResultActionType, WoxImage
class Fixture:
    async def init(self,ctx,params):
        self.api=params.api
        await self.api.on_mru_restore(ctx,self.restore)
    async def restore(self,ctx,data):
        return Result(title="Row",sub_title="",icon=WoxImage(),actions=[ResultAction(name="Name",type=ResultActionType.FORM,on_submit=self.submit)])
    async def submit(self,ctx,action):
        (Path(__file__).parent/"submitted").write_text(ctx.values["SessionId"]+" "+action.values["name"])
    async def query(self,ctx,query):
        return [Result(title="Row",sub_title="",icon=WoxImage(),actions=[ResultAction(id="", name="Run",action=self.run)])]
    async def run(self,ctx,action):
        root=Path(__file__).parent
        while not (root/"dispatch-returned").exists(): await asyncio.sleep(.01)
        result=await self.api.acquire_keep_alive(ctx,AcquireKeepAliveOption(reason="after dispatch"))
        (root/"lease-result").write_text(str(result))
plugin=Fixture()
`
	} else {
		require.NoError(t, settings.CustomNodejsPath.Set(os.Getenv("WOX_TEST_LEASE_EXE")))
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, entry), []byte(source), 0600))
	manager := plugin.GetPluginManager()
	manager.AttachUI(leaseFixtureUI{})
	metadata := plugin.Metadata{Id: "fixture", Name: "Fixture", Icon: "emoji:🧪", Features: []plugin.MetadataFeature{{Name: plugin.MetadataFeatureMRU}}, Runtime: runtime, Entry: entry, Directory: dir, Lifecycle: &plugin.LifecycleDeclaration{Mode: plugin.LifecycleOnDemand}}
	require.NoError(t, manager.LoadRuntimePlugin(ctx, metadata))
	i := manager.GetPluginInstanceById(metadata.Id)
	require.NotNil(t, i)
	defer manager.UnloadPlugin(ctx, i)
	for _, host := range plugin.AllHosts {
		if string(host.GetRuntime(ctx)) == runtime {
			defer host.Stop(ctx)
		}
	}
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, "window"), "query")
	query := plugin.Query{Id: "query", SessionId: "window", Type: plugin.QueryTypeInput, Scope: common.QueryScope{Plugins: []common.QueryScopePlugin{{PluginID: metadata.Id}}}}
	execution := manager.Query(ctx, query)
	var row plugin.QueryResultUI
	for row.Id == "" {
		select {
		case response, ok := <-execution.Results:
			if !ok {
				t.Fatal("host returned no results")
			}
			for _, candidate := range response.Results {
				if candidate.Title == "Row" {
					row = candidate
					break
				}
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	var actionID string
	for _, action := range row.Actions {
		if action.Name == "Run" {
			actionID = action.Id
			break
		}
	}
	require.NotEmpty(t, actionID)
	// A live row keeps the original callback and its context.
	require.NoError(t, manager.ExecuteAction(ctx, query.SessionId, query.Id, row.Id, actionID))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "dispatch-returned"), nil, 0600))
	for !slices.Contains(i.ProcessStatus().Reasons, "after dispatch") {
		if value, err := os.ReadFile(filepath.Join(dir, "lease-result")); err == nil {
			if !slices.Contains(i.ProcessStatus().Reasons, "after dispatch") {
				t.Fatalf("unexpected lease result: %s", value)
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	// The MRU start page becomes eligible after three uses. Keep using the original
	// visible action ID without refreshing the query.
	for count := 1; count <= 3; count++ {
		if count > 1 {
			require.NoError(t, manager.ExecuteAction(ctx, query.SessionId, query.Id, row.Id, actionID))
		}
		require.Eventually(t, func() bool {
			var record database.HomepageRecord
			return database.GetDB().Where("plugin_id = ?", metadata.Id).Find(&record).Error == nil && record.UseCount == count
		}, 2*time.Second, 10*time.Millisecond)
	}
	require.NoError(t, manager.ControlProcess(ctx, metadata.Id, false))
	require.Error(t, manager.ExecuteAction(ctx, query.SessionId, query.Id, row.Id, actionID))
	require.Zero(t, i.ProcessStatus().PID)
	rows := manager.QueryHomepage(ctx, "homepage-window", "homepage-query")
	require.Len(t, rows, 1)
	require.Zero(t, i.ProcessStatus().PID)
	restored, id, err := manager.ResolveDefaultAction(ctx, "homepage-window", "homepage-query", rows[0].Id)
	require.NoError(t, err)
	require.Equal(t, rows[0].Id, restored.Id)
	require.Len(t, manager.BuildQueryResultsSnapshot("homepage-window", "homepage-query"), 1)
	require.True(t, slices.ContainsFunc(restored.Actions, func(a plugin.QueryResultActionUI) bool { return a.Id == "__system_remove_from_homepage__" }))
	again, sameID, err := manager.ResolveDefaultAction(ctx, "homepage-window", "homepage-query", rows[0].Id)
	require.NoError(t, err)
	require.Equal(t, id, sameID)
	require.Equal(t, restored.Id, again.Id)
	require.True(t, slices.ContainsFunc(restored.Actions, func(a plugin.QueryResultActionUI) bool {
		return a.Id == id && a.Type == plugin.QueryResultActionTypeForm
	}))
	items, err := setting.GetSettingManager().GetHomepageItems(ctx, 5)
	require.NoError(t, err)
	require.Equal(t, 3, items[0].UseCount)
	require.NoError(t, manager.SubmitFormAction(ctx, "homepage-window", "homepage-query", restored.Id, id, map[string]string{"name": "hello"}))
	require.Eventually(t, func() bool {
		contents, _ := os.ReadFile(filepath.Join(dir, "submitted"))
		items, err := setting.GetSettingManager().GetHomepageItems(ctx, 5)
		return string(contents) == "homepage-window hello" && err == nil && len(items) == 1 && items[0].UseCount == 4
	}, 3*time.Second, 10*time.Millisecond)

}

// An acknowledged task outlives dispatch only on its original connection. A lost
// dispatch acknowledgement must release immediately, even if the interpreter stays alive.
func TestAsyncTaskCompletionLifetime(t *testing.T) {
	for _, ack := range []bool{false, true} {
		t.Run(fmt.Sprintf("ack=%t", ack), func(t *testing.T) {
			requests := make(chan JsonRpcRequest, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
				if err != nil {
					return
				}
				defer conn.Close()
				var req JsonRpcRequest
				if conn.ReadJSON(&req) != nil {
					return
				}
				requests <- req
				if ack {
					_ = conn.WriteJSON(JsonRpcResponse{Id: req.Id, Type: JsonRpcTypeResponse})
				}
				_, _, _ = conn.ReadMessage()
			}))
			defer server.Close()
			client := util.NewWebsocketClient("ws" + strings.TrimPrefix(server.URL, "http"))
			defer client.Close(context.Background())
			w := &WebsocketHost{host: requestTestRuntime{}, ws: client, hostProcess: &hostProcess{done: make(chan struct{})}, requestMap: util.NewHashMap[string, chan JsonRpcResponse]()}
			w.owner.Store(&plugin.Instance{})
			client.OnMessage(t.Context(), func(data []byte) { w.onMessage(string(data)) })
			require.NoError(t, client.Connect(t.Context()))
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := w.invokeMethod(ctx, plugin.Metadata{}, "action", nil); done <- err }()
			req := <-requests
			require.NotEmpty(t, req.Params["TaskCompletionId"])
			if ack {
				require.NoError(t, <-done)
				require.Equal(t, 1, w.requestMap.Len())
				require.NoError(t, client.Connect(t.Context()))
			} else {
				cancel()
				require.ErrorIs(t, <-done, context.Canceled)
			}
			require.Eventually(t, func() bool { return w.requestMap.Len() == 0 }, time.Second, time.Millisecond)
		})
	}
}
