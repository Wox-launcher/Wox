//go:build darwin || linux

package browser

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"wox/internal/localipc"
	"wox/plugin"
	"wox/plugin/system/browser/bridge"
	"wox/util"
)

type browserLifecycleAPI struct {
	browserTestAPI
	unload func(context.Context)
}

func (a *browserLifecycleAPI) OnUnload(_ context.Context, callback func(context.Context)) {
	a.unload = callback
}

func TestBrowserExtensionOptIn(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv(util.TestWoxDataDirEnv, root)
	ctx := context.Background()
	api := &browserLifecycleAPI{}
	bp := &BrowserPlugin{}
	bp.Init(ctx, plugin.InitParams{API: api})
	defer bp.stopBridge()
	if value, handled := bp.GetSettingOverride(ctx, browserConnectionSetting); !handled || value != "false" {
		t.Fatalf("default = %s", value)
	}
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	browserRoot := "google-chrome"
	absentBrowserRoot := "microsoft-edge"
	if runtime.GOOS == "darwin" {
		browserRoot = "Google/Chrome"
		absentBrowserRoot = "Microsoft Edge"
	}
	if err := os.MkdirAll(filepath.Join(config, browserRoot), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := bp.HandleSettingUpdate(ctx, browserConnectionSetting, "true"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(config, absentBrowserRoot)); !os.IsNotExist(err) {
		t.Fatalf("absent browser dir created: %v", err)
	}
	path := filepath.Join(config, browserRoot, "NativeMessagingHosts", bridge.Name+".json")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	conn, err := localipc.Dial(root, bridge.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	api.unload(ctx)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("manifest after unload: %v", err)
	}
	bp = &BrowserPlugin{}
	bp.Init(ctx, plugin.InitParams{API: api})
	defer bp.stopBridge()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if value, _ := bp.GetSettingOverride(ctx, browserConnectionSetting); value != "true" {
		t.Fatalf("persisted = %s", value)
	}
	if _, err := bp.HandleSettingUpdate(ctx, browserConnectionSetting, "false"); err != nil {
		t.Fatal(err)
	}
	if value, _ := bp.GetSettingOverride(ctx, browserConnectionSetting); value != "false" {
		t.Fatalf("disabled = %s", value)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("manifest after disable: %v", err)
	}
	if c, err := localipc.Dial(root, bridge.Name); err == nil {
		c.Close()
		t.Fatal("connected after disabling the integration")
	}
}
