package smoke

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wox/internal/localipc"
	"wox/test/automationdriver"
	"wox/ui/automation"
	woxwidget "wox/ui/widget"
)

// CaseTimeout is the budget for one smoke case body. Individual waits still cap at ActionTimeout.
const CaseTimeout = 60 * time.Second

// Case runs one smoke case between mandatory resets of the shared Wox process.
func Case(t *testing.T, run func(context.Context, *automationdriver.Client)) {
	CaseWithTimeout(t, CaseTimeout, run)
}

// CaseWithTimeout keeps the shared-process reset contract for explicit, large
// workloads whose operational timeout differs from ordinary interaction cases.
func CaseWithTimeout(t *testing.T, timeout time.Duration, run func(context.Context, *automationdriver.Client)) {
	t.Helper()
	connectCtx, connectCancel := context.WithTimeout(context.Background(), automationdriver.ActionTimeout)
	client := sharedClient(t, connectCtx)
	connectCancel()
	captured := false
	captureFailure := func() {
		if t.Failed() && !captured {
			captured = true
			logFailureState(t, client)
		}
	}
	// Capture body failures before the case's cleanups restore the clipboard or hide the window.
	defer captureFailure()
	resetCtx, resetCancel := context.WithTimeout(context.Background(), automationdriver.ActionTimeout)
	err := client.Reset(resetCtx)
	resetCancel()
	if err != nil {
		t.Fatalf("reset shared Wox before case: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	t.Cleanup(cancel)
	t.Cleanup(func() {
		captureFailure() // A case cleanup can itself be the first operation to time out.
		afterCtx, afterCancel := context.WithTimeout(context.Background(), automationdriver.ActionTimeout)
		defer afterCancel()
		if err := client.Reset(afterCtx); err != nil {
			t.Errorf("reset shared Wox after case: %v", err)
			logFailureState(t, client)
		}
	})
	run(ctx, client)
}

// LocalizedText reads the expected label from the Wox process that renders the UI.
func LocalizedText(t *testing.T, ctx context.Context, client *automationdriver.Client, key string) string {
	t.Helper()
	text, err := client.Translate(ctx, key)
	if err != nil {
		t.Fatalf("translate %q: %v", key, err)
	}
	if text == "" || text == key {
		t.Fatalf("missing smoke translation for %q", key)
	}
	return text
}

// StubAutomationClient serves scripted responses over the same private IPC transport as Wox.
func StubAutomationClient(t *testing.T, handler http.HandlerFunc) *automationdriver.Client {
	t.Helper()
	listener, err := localipc.ListenPrivate(t.TempDir())
	if err != nil {
		t.Fatalf("listen for automation requests: %v", err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: handler}}
	server.Start()
	t.Cleanup(server.Close)
	client, err := automationdriver.NewClient(automation.Info{Address: listener.Addr().String(), Token: "test-token"})
	if err != nil {
		t.Fatalf("create automation client: %v", err)
	}
	return client
}

// SharedClient connects lifecycle phases that intentionally terminate Wox before the test returns.
func SharedClient(t *testing.T, ctx context.Context) *automationdriver.Client {
	t.Helper()
	client := sharedClient(t, ctx)
	t.Cleanup(func() {
		if t.Failed() {
			logFailureState(t, client)
		}
	})
	return client
}

// logFailureState records the active surface with the suite artifacts, even when the original wait exhausted its context.
func logFailureState(t *testing.T, client *automationdriver.Client) {
	t.Helper()
	detail, snapshot := client.FailureDiagnostics()
	t.Log(detail)
	dataDir := os.Getenv(automationdriver.SharedDataDirectoryEnvironment)
	if dataDir == "" {
		return
	}
	dir, err := os.MkdirTemp(filepath.Dir(dataDir), "failure-"+strings.SplitN(t.Name(), "/", 2)[0]+"-")
	if err != nil {
		t.Logf("create frame capture directory: %v", err)
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "diagnostics.txt"), []byte(detail+"\n"), 0o600); err != nil {
		t.Logf("save failure diagnostics: %v", err)
	}
	if snapshot != nil {
		path := filepath.Join(dir, "last-frame.json")
		contents, err := json.Marshal(snapshot)
		if err == nil {
			err = os.WriteFile(path, contents, 0o600)
		}
		if err != nil {
			t.Logf("save last semantics frame: %v", err)
		} else {
			t.Logf("last semantics frame: %s", path)
		}
	}
	path := filepath.Join(dir, "window-at-failure.png")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Capture(ctx, path); err != nil {
		t.Logf("capture window at failure: %v", err)
		return
	}
	t.Logf("window at failure: %s", path)
}

// sharedClient connects one test package to the suite-owned Wox process.
func sharedClient(t *testing.T, ctx context.Context) *automationdriver.Client {
	t.Helper()
	infoFile := strings.TrimSpace(os.Getenv(automationdriver.SharedInfoFileEnvironment))
	if infoFile == "" {
		t.Fatalf("%s is not configured; run smoke through make smoke", automationdriver.SharedInfoFileEnvironment)
	}
	info, err := automationdriver.ReadInfo(ctx, infoFile)
	if err != nil {
		t.Fatalf("read shared Wox automation endpoint: %v", err)
	}
	client, err := automationdriver.NewClient(info)
	if err != nil {
		t.Fatalf("connect to shared Wox automation endpoint: %v", err)
	}
	return client
}

// ShowLauncher presents the launcher and waits for a visible window carrying its query input.
//
// The window state has to be confirmed before the semantics tree is trusted. A
// hidden window stops producing frames but keeps answering snapshots from its
// last one, so every launcher node, including stale results, stays visible to
// automation. A tree-only wait is therefore satisfied by a launcher that never
// came back, and each following wait then polls a frozen tree until it times out.
func ShowLauncher(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	if err := client.Show(ctx); err != nil {
		t.Fatalf("show launcher: %v", err)
	}
	if _, err := client.WaitForWindowState(ctx, "primary", func(state automationdriver.WindowState) bool {
		return state.Exists && state.Visible && state.Lifecycle == "visible"
	}); err != nil {
		t.Fatalf("wait for visible launcher window: %v", err)
	}
	if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
		_, found := automationdriver.Find(snapshot, "launcher.query.input")
		return found
	}); err != nil {
		t.Fatalf("wait for query input: %v", err)
	}
}

// WaitForLauncherInputFocus waits for both native activation and the query editor to accept input.
func WaitForLauncherInputFocus(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	if _, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
		input, found := automationdriver.Find(snapshot, "launcher.query.input")
		return snapshot.Tree.WindowFocused && found && input.Focused, "waiting for window and query input focus"
	}); err != nil {
		t.Fatalf("wait for launcher input focus: %v", err)
	}
}

// WaitForLauncherHidden waits until both the app and the native window have finished hiding.
func WaitForLauncherHidden(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	if _, err := client.WaitForWindowState(ctx, "primary", func(state automationdriver.WindowState) bool {
		return state.Exists && !state.Visible && state.Lifecycle == "hidden"
	}); err != nil {
		t.Fatalf("wait for hidden launcher: %v", err)
	}
}

// WaitForPresentation lets the native compositor catch up with the accessibility tree before capturing pixels.
func WaitForPresentation(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	waitCtx, cancel := context.WithTimeout(ctx, automationdriver.ActionTimeout)
	defer cancel()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for range 2 {
		before, err := client.FrameMetrics(waitCtx)
		if err != nil {
			t.Fatal(err)
		}
		if err := client.RequestFrame(waitCtx); err != nil {
			t.Fatal(err)
		}
		for {
			select {
			case <-waitCtx.Done():
				t.Fatal("window did not present before the frame deadline")
			case <-ticker.C:
			}
			after, err := client.FrameMetrics(waitCtx)
			if err != nil {
				t.Fatal(err)
			}
			if after.PresentedFrameCount > before.PresentedFrameCount {
				break
			}
		}
	}
}
