package system

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"wox/internal/localipc"
	"wox/plugin"
	"wox/plugin/system/browserbridge"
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
	listener, err := localipc.Listen(dataDir, browserbridge.Name)
	if err != nil {
		t.Fatal(err)
	}
	bp.serve(context.Background(), listener)
	defer bp.stopBridge()
	conn, err := localipc.Dial(dataDir, browserbridge.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if bp.IsExtensionConnected() {
		t.Fatal("missing handshake")
	}
	if err := browserbridge.WriteMessage(conn, []byte(`{"method":"hello","data":"firefox"}`)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	ready, err := browserbridge.ReadMessage(conn)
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
	if err := browserbridge.WriteMessage(conn, tabsMsg); err != nil {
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
	highlightMsg, err := browserbridge.ReadMessage(conn)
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
	openMsg, err := browserbridge.ReadMessage(conn)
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
