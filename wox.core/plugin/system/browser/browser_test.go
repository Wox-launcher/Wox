package browser

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"wox/internal/localipc"
	"wox/plugin"
	"wox/plugin/system/browser/bridge"
	"wox/util"
)

type browserTestAPI struct {
	plugin.API
}

func (browserTestAPI) Log(context.Context, plugin.LogLevel, string) {}

func TestBrowserPluginNativeLifecycle(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, dataDir)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(dataDir, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatalf("init test location: %v", err)
	}

	bp := &BrowserPlugin{api: browserTestAPI{}}
	empty := bp.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "browser"})
	if len(empty.Results) != 0 || empty.EmptyState == nil || empty.EmptyState.Title != "i18n:plugin_browser_no_tabs" {
		t.Fatalf("empty tabs = %+v", empty)
	}
	if miss := bp.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "browser", Search: "missing"}); miss.EmptyState != nil {
		t.Fatalf("tab search = %+v", miss)
	}
	listener, err := localipc.Listen(dataDir, bridge.Name)
	if err != nil {
		t.Fatal(err)
	}
	bp.serve(context.Background(), listener)
	defer bp.stopBridge()
	conn, err := localipc.Dial(dataDir, bridge.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if bp.IsExtensionConnected() {
		t.Fatal("missing handshake")
	}
	if err := bridge.WriteMessage(conn, []byte(`{"method":"hello","data":"firefox"}`)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	ready, err := bridge.ReadMessage(conn)
	if err != nil || string(ready) != `{"method":"ready"}` || !bp.IsExtensionConnected() {
		t.Fatalf("ready: %s, %v", ready, err)
	}
	tabsPayload, _ := json.Marshal([]browserTab{{
		TabId:    42,
		WindowId: 7,
		TabIndex: 1,
		Title:    "Wox",
		Url:      "https://example.com",
	}})
	tabsMsg, _ := json.Marshal(browserMessage{Method: "tabs", Data: tabsPayload})
	if err := bridge.WriteMessage(conn, tabsMsg); err != nil {
		t.Fatalf("write tabs failed: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for len(bp.GetOpenedTabs()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	tabs := bp.GetOpenedTabs()
	if len(tabs) != 1 || tabs[0].TabId != 42 || tabs[0].Browser != "firefox" || tabs[0].Url != "https://example.com" {
		t.Fatalf("GetOpenedTabs = %+v", tabs)
	}

	if err := bp.HighlightTab(42, 7, 1); err != nil {
		t.Fatalf("HighlightTab failed: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	highlightMsg, err := bridge.ReadMessage(conn)
	if err != nil {
		t.Fatalf("read highlightTab failed: %v", err)
	}
	if !strings.Contains(string(highlightMsg), `"method":"highlightTab"`) {
		t.Fatalf("highlightMsg = %q", string(highlightMsg))
	}

	if err := bp.OpenUrlViaExtension("https://wox-launcher.github.io"); err != nil {
		t.Fatalf("OpenUrlViaExtension failed: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	openMsg, err := bridge.ReadMessage(conn)
	if err != nil {
		t.Fatalf("read openUrl failed: %v", err)
	}
	if !strings.Contains(string(openMsg), `"method":"openUrl"`) {
		t.Fatalf("openMsg = %q", string(openMsg))
	}

	_ = conn.Close()
	deadline = time.Now().Add(2 * time.Second)
	for (bp.IsExtensionConnected() || len(bp.GetOpenedTabs()) > 0) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if bp.IsExtensionConnected() || len(bp.GetOpenedTabs()) != 0 {
		t.Fatalf("expected disconnect cleanup, connected=%v tabs=%v", bp.IsExtensionConnected(), bp.GetOpenedTabs())
	}
}

// A saved tab may have closed since its result was recorded.
func TestBrowserTabPayloads(t *testing.T) {
	for _, raw := range []string{"about:blank", "chrome://settings", "file:///example", "data:text/plain,example", "https://user@example.com", "https://"} {
		if p := tabPayloads(raw, "Example"); len(p) != 0 {
			t.Fatalf("unexpected tab payload: %+v", p)
		}
	}
	const raw = "https://example.com/docs?q=one#two"
	c := &BrowserPlugin{}
	restored, err := c.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{IdentityKey: raw})
	if err != nil {
		t.Fatal(err)
	}
	if p := restored.Payloads; len(p) != 1 || p[0].Type != plugin.ResultPayloadURL || p[0].URL != raw || p[0].Title != raw {
		t.Fatalf("restored tab: %+v", p)
	}
}
