package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// TestWindowsPluginChildOwnership uses the public runtime spawn APIs, including Node's detached flag.
// Hold process handles across StopHost to distinguish termination from PID reuse.
func TestWindowsPluginChildOwnership(t *testing.T) {
	for _, test := range []struct {
		name, bundle, exe, entry, source string
		runtime                          plugin.Host
	}{
		{"node", "node-host.cjs", "node", "plugin.cjs", `const {spawn}=require("node:child_process");
module.exports.plugin={async init(){},async children(){
const {once}=require("node:events");
const args=["text with spaces", 'quoted"argument', "trailing slash "+String.fromCharCode(92)];
const check=spawn(process.execPath,["-e","process.stdout.write(JSON.stringify(process.argv.slice(1)));process.exitCode=17",...args],{detached:true,stdio:["ignore","pipe","ignore"]});
if(!Number.isInteger(check.pid)||check.pid<=0)throw Error("missing desktop PID");
let output="";check.stdout.on("data",buf=>output+=buf);
const [exitCode]=await once(check,"close");
if(exitCode!==17||output!==JSON.stringify(args))throw Error("detached stdout, argv or exit code changed");
const missing=spawn("wox-missing-detached-fixture.exe",[],{detached:true,stdio:"ignore"});
const [err]=await once(missing,"error");
if(missing.pid||err.code!=="ENOENT")throw Error("missing executable should fail without a PID");
const start=detached=>spawn(process.execPath,["-e","setTimeout(()=>{},60000)"],{detached,stdio:"ignore"});
const helper=start(false), desktop=start(true);
return {Output:{helper:helper.pid,desktop:desktop.pid}}
}}`, &NodejsHost{}},
		{"python", "python-host.pyz", os.Getenv("WOX_TEST_PYTHON"), "plugin.py", `import subprocess,sys
from wox_plugin import InvokePluginToolHandlerResult
class Fixture:
    async def init(self,ctx,params): pass
    async def children(self,ctx,option):
        command=[sys.executable,"-c","import time;time.sleep(60)"]
        helper=subprocess.Popen(command)
        desktop=subprocess.Popen(command,creationflags=subprocess.DETACHED_PROCESS)
        return InvokePluginToolHandlerResult(output={"helper":helper.pid,"desktop":desktop.pid})
plugin=Fixture()`, &PythonHost{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.exe == "" {
				t.Skip("set WOX_TEST_PYTHON to run Python integration")
			}
			exe, err := exec.LookPath(test.exe)
			if err != nil {
				t.Skip(err)
			}
			bundle, err := filepath.Abs(filepath.Join("../../resource/hosts", test.bundle))
			require.NoError(t, err)
			if _, err = os.Stat(bundle); os.IsNotExist(err) {
				t.Skip("build release host first")
			}
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, test.entry), []byte(test.source), 0600))
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			w := &IPCHost{host: test.runtime, requestMap: util.NewHashMap[string, chan JsonRpcResponse]()}
			defer w.StopHost(ctx)
			require.NoError(t, w.StartHost(ctx, exe, bundle, nil))
			meta := plugin.Metadata{Id: "children"}
			params := map[string]string{"PluginDirectory": dir, "Entry": test.entry}
			_, err = w.invokeMethod(ctx, meta, "loadPlugin", params)
			require.NoError(t, err)
			_, err = w.invokeMethod(ctx, meta, "init", params)
			require.NoError(t, err)
			raw, err := w.invokeMethod(ctx, meta, "onInvokePluginTool", map[string]string{"Handler": "children", "Arguments": "{}"})
			require.NoError(t, err)
			var response struct {
				Output struct{ Helper, Desktop uint32 }
			}
			require.NoError(t, w.decodeHostResult(raw, &response))
			open := func(pid uint32) windows.Handle {
				h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, pid)
				require.NoError(t, err)
				t.Cleanup(func() { _ = windows.TerminateProcess(h, 0); _ = windows.CloseHandle(h) })
				return h
			}
			desktop := open(response.Output.Desktop)
			helper := open(response.Output.Helper)
			members, err := w.hostProcess.group.members()
			require.NoError(t, err)
			var pids []int
			for _, m := range members {
				if m.ProcessID == int(response.Output.Helper) {
					require.Equal(t, w.ProcessID(), m.ParentProcessID)
					require.True(t, strings.EqualFold(filepath.Base(exe), m.Name), "helper image: %s", m.Name)
				}
				// CREATE_NO_WINDOW spawns a headless conhost.exe inside the job for the host interpreter.
				if strings.EqualFold(m.Name, "conhost.exe") {
					continue
				}
				pids = append(pids, m.ProcessID)
			}
			require.Contains(t, pids, int(response.Output.Helper))
			require.NotContains(t, pids, int(response.Output.Desktop))
			require.ElementsMatch(t, []int{w.ProcessID(), int(response.Output.Helper)}, pids, "only the interpreter and managed helper should remain in the job")
			w.StopHost(ctx)
			state, err := windows.WaitForSingleObject(helper, 5000)
			require.NoError(t, err)
			require.EqualValues(t, windows.WAIT_OBJECT_0, state)
			state, err = windows.WaitForSingleObject(desktop, 0)
			require.NoError(t, err)
			require.EqualValues(t, windows.WAIT_TIMEOUT, state)
		})
	}
}

// Simulate a PID from a stale job snapshot now belonging to another process.
func TestJobMemberRejectsUnrelatedProcess(t *testing.T) {
	job, err := windows.CreateJobObject(nil, nil)
	require.NoError(t, err)
	defer windows.CloseHandle(job)
	_, ok := jobMember(job, uint32(os.Getpid()))
	require.False(t, ok)
}
