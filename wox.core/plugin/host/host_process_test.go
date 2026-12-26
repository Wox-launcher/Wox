package host

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wox/common/widget"
	"wox/internal/localipc"
	"wox/plugin"
	"wox/util"
	"wox/util/shell"
)

// TestHostExitHelper is a subprocess fixture that dies before connecting to Core.
func TestHostExitHelper(t *testing.T) {
	mode := os.Getenv("WOX_HOST_EXIT_TEST")
	if mode == "" {
		return
	}
	if mode == "error" {
		_, _ = os.Stderr.WriteString(strings.Repeat("x", 20000) + "\nReferenceError: __dirname is not defined in ES module scope\n")
		os.Exit(7)
	}
	if mode == "idle" {
		time.Sleep(30 * time.Second)
	}
	os.Exit(0)
}

// TestLiveHostConnectionDeadline preserves the timeout path and reaps a host that never listens.
func TestLiveHostConnectionDeadline(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := shell.BuildCommand(executable, []string{"WOX_HOST_EXIT_TEST=idle"}, "-test.run=^TestHostExitHelper$")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	group, err := startHostGroup(cmd)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	process := watchHostProcess(cmd, &hostStderr{}, group, cancel)
	host := &IPCHost{host: &NodejsHost{}}
	defer host.terminateHostProcess(context.Background(), process)
	listener, err := localipc.ListenPrivate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dialCtx, stop := context.WithTimeout(ctx, 300*time.Millisecond)
	defer stop()
	defer listener.Close()
	err = host.acceptHost(dialCtx, listener, "test-secret")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected connection deadline, got %v", err)
	}
	select {
	case <-process.done:
		t.Fatal("host exited before its connection deadline")
	default:
	}
}

// TestHostStartupEarlyExit checks the actual process/retry path and the error consumed by Runtime Settings.
func TestHostStartupEarlyExit(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"error", "success"} {
		t.Run(mode, func(t *testing.T) {
			host := &IPCHost{host: &NodejsHost{}}
			start := time.Now()
			err := host.StartHost(context.Background(), executable, "-test.run=^TestHostExitHelper$", []string{"WOX_HOST_EXIT_TEST=" + mode})
			defer host.StopHost(context.Background())
			if err == nil || !strings.Contains(err.Error(), "host process exited") {
				t.Fatalf("expected early exit, got %v", err)
			}
			if mode == "error" && !strings.Contains(err.Error(), "ReferenceError: __dirname") {
				t.Fatalf("missing stderr: %v", err)
			}
			if mode == "success" && !strings.Contains(err.Error(), "code 0") {
				t.Fatalf("missing successful early exit: %v", err)
			}
			if time.Since(start) > 10*time.Second {
				t.Fatal("startup waited for retries after process exit")
			}
			if detail, stage := host.lastStartFailure(); detail != err.Error() || stage != plugin.RuntimeHostStartEarlyExit || host.IsHostStarted(context.Background()) {
				t.Fatal("runtime status does not reflect startup failure")
			}
		})
	}
}

// TestNodeHostIgnoresAncestorModuleType runs the staged production bundle under an ESM package scope.
func TestNodeHostIgnoresAncestorModuleType(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is not installed")
	}
	bundle, err := os.ReadFile("../../resource/hosts/node-host.cjs")
	if os.IsNotExist(err) {
		t.Skip("build the Node.js host to test the production bundle")
	}
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"type":"module"}`), 0600); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(root, ".wox", "hosts")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(directory, "node-host.cjs")
	if err := os.WriteFile(entry, bundle, 0600); err != nil {
		t.Fatal(err)
	}
	host := &IPCHost{host: &NodejsHost{}, requestMap: util.NewHashMap[string, chan JsonRpcResponse]()}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	defer host.StopHost(context.Background())
	if err := host.StartHost(ctx, node, entry, nil); err != nil {
		t.Fatal(err)
	}
	if detail, stage := host.lastStartFailure(); !host.IsHostStarted(ctx) || detail != "" || stage != "" {
		t.Fatal("host did not reach a healthy runtime status")
	}
}

// TestPackagedScriptHostLifecycle exercises Core with the staged release hosts.
func TestPackagedScriptHostLifecycle(t *testing.T) {
	tests := []struct {
		name, executable, bundle, entry, source string
		runtime                                 plugin.Host
	}{
		{"node", "node", "node-host.cjs", "plugin.cjs", `let calls = 0
module.exports.plugin = {
  async init() {},
  async refresh(ctx, option) {
    if (!option) { calls++; return }
    return { Snapshots: option.Widgets.map(w => ({ InstanceId: w.InstanceId })) }
  },
  async saveAction() { calls++ },
  async toolEcho(ctx, option) { return { Output: { calls, n: option.Arguments.n } } }
}`, &NodejsHost{}},
		{"python", os.Getenv("WOX_TEST_PYTHON"), "python-host.pyz", "plugin.py", `from wox_plugin import InvokePluginToolHandlerResult
class Fixture:
    async def init(self, ctx, params): self.calls = 0
    async def refresh(self, ctx, option=None):
        if option is None:
            self.calls += 1
            return
        return {"Snapshots": [{"InstanceId": w["InstanceId"]} for w in option["Widgets"]]}
    async def saveAction(self, ctx, action): self.calls += 1
    async def toolEcho(self, ctx, option):
        return InvokePluginToolHandlerResult(output={"calls": self.calls, "n": option.arguments["n"]})
plugin = Fixture()
`, &PythonHost{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.executable == "" {
				t.Skip("set WOX_TEST_PYTHON to test the staged Python host")
			}
			executable, err := exec.LookPath(tc.executable)
			if err != nil {
				t.Skipf("host interpreter unavailable: %v", err)
			}
			bundle, err := filepath.Abs(filepath.Join("../../resource/hosts", tc.bundle))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(bundle); os.IsNotExist(err) {
				t.Skip("build the host bundle first")
			}
			directory := t.TempDir()
			if err := os.WriteFile(filepath.Join(directory, tc.entry), []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			host := &IPCHost{host: tc.runtime, requestMap: util.NewHashMap[string, chan JsonRpcResponse]()}
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			defer host.StopHost(context.Background())
			for _, mode := range []string{"package", "singleFile"} {
				if err := host.StartHost(ctx, executable, bundle, nil); err != nil {
					t.Fatal(err)
				}
				params := map[string]string{"PluginDirectory": directory, "Entry": tc.entry, "EntryMode": mode}
				if _, err := host.invokeMethod(ctx, plugin.Metadata{Id: mode}, "loadPlugin", params); err != nil {
					t.Fatalf("load %s plugin: %v", mode, err)
				}
				metadata := plugin.Metadata{Id: mode}
				for _, call := range []struct {
					method string
					params map[string]string
				}{
					{"init", params},
					{"scheduled", map[string]string{"Handler": "refresh"}},
					{"onExecuteResultAction", map[string]string{"Handler": "saveAction", "ActionContext": `{"Source":{"PluginId":"source","Title":"title"},"Payload":{"Type":"text","Text":"ok"}}`}},
				} {
					if _, err := host.invokeMethod(ctx, metadata, call.method, call.params); err != nil {
						t.Fatalf("%s: %v", call.method, err)
					}
				}
				provider := &IPCPlugin{metadata: metadata, ipcHost: host}
				result, err := provider.Refresh(ctx, plugin.RefreshOption{Scheduled: true, Widgets: []plugin.RefreshWidget{
					{Request: widget.Request{InstanceId: "card"}, Surface: plugin.RefreshDesktop, Reason: widget.Interval},
				}, Candidates: []plugin.RefreshWidget{}})
				if err != nil || len(result.Snapshots) != 1 || result.Snapshots[0].InstanceId != "card" {
					t.Fatalf("unexpected unified response: %v (%v)", result, err)
				}
				raw, err := host.invokeMethod(ctx, metadata, "onInvokePluginTool", map[string]string{"Handler": "toolEcho", "Arguments": `{"n":4}`})
				if err != nil {
					t.Fatal(err)
				}
				var received struct{ Output struct{ Calls, N int } }
				if err := host.decodeHostResult(raw, &received); err != nil || received.Output.Calls != 2 || received.Output.N != 4 {
					t.Fatalf("unexpected tool result: %v (%v)", raw, err)
				}
				if _, err := host.invokeMethod(ctx, metadata, "unloadPlugin", nil); err != nil {
					t.Fatal(err)
				}
				if _, err := host.invokeMethod(ctx, plugin.Metadata{Id: "second"}, "loadPlugin", params); err == nil || !strings.Contains(err.Error(), "already claimed") {
					t.Fatalf("expected second plugin to be rejected, got %v", err)
				}
				host.StopHost(ctx)
			}
		})
	}
}

// TestHostStderrBounded checks that a minified source dump cannot obscure the following exception.
func TestHostStderrBounded(t *testing.T) {
	stderr := &hostStderr{}
	_, _ = stderr.Write([]byte(strings.Repeat("x", 50000)))
	_, _ = stderr.Write([]byte("\nReferenceError: missing dirname\n    at example:1\n"))
	if len(stderr.tail) > 16*1024 || stderr.detail() != "ReferenceError: missing dirname" {
		t.Fatalf("unexpected diagnostic: %q", stderr.detail())
	}
}
