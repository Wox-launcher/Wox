package launcher

import (
	"testing"
	"time"
	"wox/network"
	woxplugin "wox/plugin"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestPluginOfflineStatusAfterStartup does not depend on a settings-toggle notification.
func TestPluginOfflineStatusAfterStartup(t *testing.T) {
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	defer network.Default.SetOffline(previous)
	app := bindTestApp(&App{})
	for _, disabled := range []bool{false, true} {
		plugin := pluginSettingsPlugin{ID: "offline-plugin", Runtime: "PYTHON", IsInstalled: true, IsDisable: disabled, IsUpgradable: true}
		actions := app.pluginSettings.pluginManagementActions(settingsSnapshot{}, plugin)
		foundLifecycle := false
		foundUpgrade := false
		for _, action := range actions {
			if action.ID == "plugin-enable" || action.ID == "plugin-disable" {
				foundLifecycle = true
				if action.Enabled || action.OnTap != nil || action.Label != app.language.translate("i18n:ui_plugin_offline_paused") {
					t.Fatal("offline unsandboxed plugin lifecycle action did not explain the pause")
				}
			}
			if action.ID == "plugin-upgrade" {
				foundUpgrade = true
				if action.Enabled || action.OnTap != nil || action.Label != app.language.translate("i18n:ui_plugin_offline_paused") {
					t.Fatal("offline upgrade action did not explain the pause")
				}
			}
		}
		if !foundLifecycle || !foundUpgrade {
			t.Fatal("missing lifecycle or upgrade status")
		}
		if plugin.IsDisable != disabled {
			t.Fatal("saved preference changed")
		}
	}

	// Sandboxed WASM plugins keep enable/disable active offline while upgrades remain paused.
	wasmPlugin := pluginSettingsPlugin{ID: "offline-wasm", Runtime: "WASM", IsInstalled: true, IsUpgradable: true}
	wasmActions := app.pluginSettings.pluginManagementActions(settingsSnapshot{}, wasmPlugin)
	foundDisable := false
	foundUpgrade := false
	for _, action := range wasmActions {
		if action.ID == "plugin-disable" {
			foundDisable = true
			if !action.Enabled || action.OnTap == nil {
				t.Fatal("offline WASM disable action should stay enabled")
			}
		}
		if action.ID == "plugin-upgrade" {
			foundUpgrade = true
			if action.Enabled || action.OnTap != nil || action.Label != app.language.translate("i18n:ui_plugin_offline_paused") {
				t.Fatal("offline WASM upgrade action should stay paused")
			}
		}
	}
	if !foundDisable || !foundUpgrade {
		t.Fatal("missing WASM actions")
	}

	// Catalog badges mark only unsandboxed plugins as paused offline.
	entries := app.pluginSettings.pluginListEntries(settingsSnapshot{}, []filteredPlugin{
		{index: 0, plugin: pluginSettingsPlugin{ID: "py", Name: "Py", Runtime: "PYTHON", IsInstalled: true}},
		{index: 1, plugin: pluginSettingsPlugin{ID: "wasm", Name: "Wasm", Runtime: "WASM", IsInstalled: true}},
	}, 1)
	var pyBadge, wasmBadge string
	for _, entry := range entries {
		if entry.Item.ID == "py" {
			pyBadge = entry.Item.Badge
		}
		if entry.Item.ID == "wasm" {
			wasmBadge = entry.Item.Badge
		}
	}
	if pyBadge != app.language.translate("i18n:ui_plugin_offline_paused") {
		t.Fatalf("expected Python offline badge, got %q", pyBadge)
	}
	if wasmBadge != "" {
		t.Fatalf("expected empty WASM offline badge, got %q", wasmBadge)
	}

	// Runtime process rows keep restart and wakeup tags for WASM plugins offline.
	app.runtimeSettings.imageForSurface = func(woxImage, int, woxui.Color) *woxui.Image { return nil }
	app.runtimeSettings.imageForTint = func(woxImage, *woxui.Color, int) *woxui.Image { return nil }
	future := time.Now().Add(time.Minute)
	rows := app.runtimeSettings.runtimeProcessRows(settingsSnapshot{
		runtime: runtimeSettingsSnapshot{
			ProcessFilter: runtimeProcessFilterAll,
			Processes: contract.RuntimeProcessSummary{
				Items: []contract.PluginProcessItem{
					{PluginID: "wasm-p", Name: "Wasm", Runtime: "WASM", Snapshot: woxplugin.ProcessSnapshot{State: woxplugin.ProcessSleeping}, Wakeups: []woxplugin.ProcessWakeup{{Kind: woxplugin.ProcessWakeupScheduled, At: future}}},
					{PluginID: "py-p", Name: "Py", Runtime: "PYTHON", Snapshot: woxplugin.ProcessSnapshot{State: woxplugin.ProcessSleeping}, Wakeups: []woxplugin.ProcessWakeup{{Kind: woxplugin.ProcessWakeupScheduled, At: future}}},
				},
			},
		},
	}, 1)
	for _, row := range rows {
		if row.ID == "wasm-p" && (!row.CanRestart || len(row.Tags) == 0) {
			t.Fatalf("expected WASM row to keep restart and wakeup tag offline: %+v", row)
		}
		if row.ID == "py-p" && (row.CanRestart || len(row.Tags) != 0) {
			t.Fatalf("expected Python row to hide restart and wakeup tag offline: %+v", row)
		}
	}

	network.Default.SetOffline(false)
	for _, action := range app.pluginSettings.pluginManagementActions(settingsSnapshot{}, pluginSettingsPlugin{Runtime: "PYTHON", IsInstalled: true}) {
		if action.ID == "plugin-disable" && !action.Enabled {
			t.Fatal("online lifecycle action remained disabled")
		}
	}
}

// The store can show installed plugins too. Only the catalog being viewed controls the placeholder.
func TestPluginScreenshotPlaceholderFollowsCatalog(t *testing.T) {
	app := bindTestApp(&App{})
	app.language.translations = map[string]string{"ui_plugin_no_screenshots": "No screenshots provided"}
	app.pluginSettings.imageForTint = func(woxImage, *woxui.Color, int) *woxui.Image { return nil }
	app.pluginSettings.imageForSurface = func(source woxImage, _ int, _ woxui.Color) *woxui.Image {
		if source.ImageType == "url" {
			t.Fatalf("requested absent screenshot %q", source.ImageData)
		}
		return nil
	}
	for _, store := range []bool{true, false} {
		for _, urls := range [][]string{nil, {"", "  "}} {
			plugin := pluginSettingsPlugin{ID: "example", IsInstalled: true, ScreenshotURLs: urls}
			snapshot := settingsSnapshot{plugins: pluginSettingsSnapshot{PluginsStore: store}}
			detail := app.pluginSettings.pluginStoreDetailProps(snapshot, plugin, 600, 1)
			want := ""
			if store {
				want = "No screenshots provided"
			}
			if detail.ScreenshotPlaceholder != want || detail.ScreenshotLoading || detail.OnScreenshot != nil {
				t.Fatalf("store=%t, urls=%q: placeholder=%q, loading=%t, clickable=%t", store, urls, detail.ScreenshotPlaceholder, detail.ScreenshotLoading, detail.OnScreenshot != nil)
			}
		}
	}
}

func TestOfflineSkipsPluginDetailScreenshotsAndStopsSpinnerOnError(t *testing.T) {
	previous := network.IsOffline()
	defer network.Default.SetOffline(previous)

	app := bindTestApp(&App{})
	app.pluginSettings.imageForSurface = func(source woxImage, _ int, _ woxui.Color) *woxui.Image {
		if source.ImageType == "url" {
			t.Fatalf("unexpected remote image request for %+v", source)
		}
		return nil
	}
	plugin := pluginSettingsPlugin{
		ID:             "tracker",
		Name:           "Tracker",
		Runtime:        "WASM",
		IsInstalled:    true,
		ScreenshotURLs: []string{"https://example.com/shot.png"},
	}

	app.language.translations = map[string]string{"ui_plugin_offline_paused": "Paused", "ui_preview_image_load_failed": "Failed"}
	store := settingsSnapshot{plugins: pluginSettingsSnapshot{PluginsStore: true}}
	network.Default.SetOffline(true)
	if detail := app.pluginSettings.pluginStoreDetailProps(store, plugin, 600, 1); detail.ScreenshotPlaceholder != "Paused" || detail.ScreenshotLoading || detail.OnScreenshot != nil {
		t.Fatal("offline store must distinguish a paused screenshot from a missing one")
	}
	offlineDetail := app.pluginSettings.pluginStoreDetailProps(settingsSnapshot{}, plugin, 600, 1)
	if offlineDetail.Screenshot != nil || offlineDetail.ScreenshotLoading || offlineDetail.OnScreenshot != nil {
		t.Fatalf("expected offline detail to skip screenshot, got %+v", offlineDetail)
	}

	// Online: if image fetch already failed, ScreenshotLoading must stop spinning.
	network.Default.SetOffline(false)
	requested := false
	app.pluginSettings.imageForSurface = func(source woxImage, _ int, _ woxui.Color) *woxui.Image {
		if source.ImageType == "url" {
			requested = true
		}
		return nil
	}
	app.pluginSettings.imageErrorForSurface = func(woxImage, int, woxui.Color) string {
		return "network error"
	}
	failedDetail := app.pluginSettings.pluginStoreDetailProps(settingsSnapshot{}, plugin, 600, 1)
	if !requested {
		t.Fatal("expected online detail to request screenshot")
	}
	if failedDetail.ScreenshotLoading || failedDetail.ScreenshotPlaceholder != "" {
		t.Fatal("installed settings must omit failed screenshots")
	}
	if detail := app.pluginSettings.pluginStoreDetailProps(store, plugin, 600, 1); detail.ScreenshotPlaceholder != "Failed" || detail.ScreenshotLoading || detail.OnScreenshot != nil {
		t.Fatal("failed store screenshot must have a non-interactive error caption")
	}
	app.pluginSettings.imageErrorForSurface = nil
	plugin.ScreenshotURLs = []string{" ", " https://example.com/shot.png "}
	if detail := app.pluginSettings.pluginStoreDetailProps(store, plugin, 600, 1); !detail.ScreenshotLoading || detail.ScreenshotPlaceholder != "" {
		t.Fatal("waiting for an image should show only the loading indicator")
	}
	image := &woxui.Image{Width: 800, Height: 500}
	app.pluginSettings.imageForSurface = func(source woxImage, _ int, _ woxui.Color) *woxui.Image {
		if source.ImageType == "url" && source.ImageData == "https://example.com/shot.png" {
			return image
		}
		return nil
	}
	var opened woxImage
	app.pluginSettings.openPreviewImage = func(source woxImage) { opened = source }
	detail := app.pluginSettings.pluginStoreDetailProps(store, plugin, 600, 1)
	if detail.Screenshot != image || detail.ScreenshotLoading || detail.ScreenshotPlaceholder != "" || detail.OnScreenshot == nil {
		t.Fatal("loaded image should replace the spinner and open its preview")
	}
	detail.OnScreenshot()
	if opened.ImageData != "https://example.com/shot.png" {
		t.Fatalf("opened %q", opened.ImageData)
	}
}

func TestOfflineLauncherPreviewSkipsRemoteScreenshot(t *testing.T) {
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	defer network.Default.SetOffline(previous)

	app := bindTestApp(&App{})
	app.imageStore.images = map[string]*woxui.Image{}
	app.imageStore.imageRequested = map[string]string{}
	app.imageStore.imageLastUsed = map[string]uint64{}
	app.imageStore.imageErrors = map[string]string{}
	app.language.translations = map[string]string{
		"ui_plugin_sandboxed_tooltip": "Sandboxed",
	}
	// buildPluginDetailPreview should never touch imageStore for the remote URL when offline.
	data := pluginDetailPreviewData{
		ID:             "tr",
		Name:           "Tracker",
		Description:    "Desc",
		Runtime:        "WASM",
		ScreenshotURLs: []string{"https://example.com/shot.png"},
	}
	preview := app.buildPluginDetailPreview(data, defaultPalette(), 400, 500, 1)
	if preview == nil {
		t.Fatal("expected preview widget")
	}
	for requested := range app.imageStore.imageRequested {
		if requested != "" {
			if errStr := app.imageStore.imageErrors[requested]; errStr == "" {
				// Only non-URL icons (e.g. bundled runtime/sandbox SVG icons) may be requested.
				if source := app.imageStore.imageRequested[requested]; source == "https://example.com/shot.png" {
					t.Fatalf("unexpected remote screenshot request while offline: %s", requested)
				}
			}
		}
	}
}

func TestOfflineHeaderShowsDisconnectedIconButton(t *testing.T) {
	previous := network.IsOffline()
	defer network.Default.SetOffline(previous)

	app := bindTestApp(&App{})
	app.window = &woxui.Window{}
	app.language.translations = map[string]string{
		"ui_offline_enabled_tooltip": "Offline mode is enabled",
	}

	findSemantics := func(w woxwidget.Widget, id string) (woxwidget.Semantics, bool) {
		var found woxwidget.Semantics
		var ok bool
		var walk func(woxwidget.Widget)
		walk = func(node woxwidget.Widget) {
			if node == nil || ok {
				return
			}
			switch n := node.(type) {
			case woxwidget.Semantics:
				if n.AutomationID == id {
					found, ok = n, true
					return
				}
				walk(n.Child)
			case woxwidget.Stateful:
				if state := n.CreateState(); state != nil {
					walk(state.Build(woxwidget.StateContext{}, n.Widget))
				}
			case woxwidget.Container:
				walk(n.Child)
			case woxwidget.Align:
				walk(n.Child)
			case woxwidget.Expanded:
				walk(n.Child)
			case woxwidget.Gesture:
				walk(n.Child)
			case woxwidget.Constrained:
				walk(n.Child)
			case woxwidget.Flex:
				for _, child := range n.Children {
					walk(child)
				}
			case woxwidget.Stack:
				for _, child := range n.Children {
					walk(child.Child)
				}
			}
		}
		walk(w)
		return found, ok
	}

	snapshot := viewSnapshot{palette: defaultPalette(), densityMetrics: launcherDensityMetricsFor("")}
	network.Default.SetOffline(true)
	header := app.buildHeader(snapshot, 800, 60, 24, 1)
	if _, hasTag := findSemantics(header, "launcher.offline-mode"); hasTag {
		t.Fatal("did not expect yellow launcher.offline-mode warning tag")
	}
	offlineBtn, found := findSemantics(header, "launcher.query.offline")
	if !found {
		t.Fatal("expected launcher.query.offline icon button while offline")
	}
	if offlineBtn.Label != "Offline mode is enabled" {
		t.Fatalf("unexpected offline icon button label: %q", offlineBtn.Label)
	}

	network.Default.SetOffline(false)
	if _, found := findSemantics(app.buildHeader(snapshot, 800, 60, 24, 1), "launcher.query.offline"); found {
		t.Fatal("did not expect launcher.query.offline icon button while online")
	}
}

func TestOfflineSkipsDynamicSettingsAndHidesRuntimeControls(t *testing.T) {
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	defer network.Default.SetOffline(previous)

	app := bindTestApp(&App{})
	app.language.translations = map[string]string{
		"ui_plugin_offline_paused":       "Paused by offline mode",
		"ui_runtime_status_stopped":      "Stopped",
		"ui_runtime_status_running":      "Running",
		"ui_runtime_status_plugin_count": "{count} plugins",
		"ui_runtime_status_refresh":      "Refresh",
		"ui_runtime_restart_host":        "Restart",
	}

	// Dynamic settings resolution must skip offline-suspended unsandboxed plugins without error.
	app.pluginSettings.resolveSelectedDynamicFields(pluginSettingsPlugin{
		ID:                 "py-dyn",
		Runtime:            "PYTHON",
		HasDynamicSettings: true,
		Process:            &woxplugin.ProcessSnapshot{State: woxplugin.ProcessSleeping},
	})
	if app.pluginSettings.resolvingDynamic != "" {
		t.Fatalf("expected dynamic settings resolve to be skipped offline, got %q", app.pluginSettings.resolvingDynamic)
	}
	if app.pluginSettings.OperationError() != "" {
		t.Fatalf("expected no error when skipping dynamic settings offline, got %q", app.pluginSettings.OperationError())
	}

	// Runtime settings page marks unsandboxed runtimes paused and hides Refresh/Restart buttons offline.
	app.runtimeSettings.imageForSurface = func(woxImage, int, woxui.Color) *woxui.Image { return nil }
	app.runtimeSettings.imageForTint = func(woxImage, *woxui.Color, int) *woxui.Image { return nil }
	snap := settingsSnapshot{
		palette: settingsPalette(),
		runtime: runtimeSettingsSnapshot{
			Statuses: []runtimeStatus{
				{Runtime: "PYTHON", StatusCode: "stopped", CanRestart: true, LoadedPluginCount: 2},
				{Runtime: "WASM", StatusCode: "running", CanRestart: false, LoadedPluginCount: 1},
			},
		},
	}
	page := app.runtimeSettings.buildRuntimeSettingsPage(snap, nil, 800, 600, 1)
	if page == nil {
		t.Fatal("expected runtime settings page widget")
	}
	var walk func(woxwidget.Widget)
	sawPaused := false
	sawRefreshOrRestart := false
	walk = func(node woxwidget.Widget) {
		if node == nil {
			return
		}
		switch n := node.(type) {
		case woxwidget.TextLayoutBuilder:
			walk(n.Build(woxui.Size{Width: 720}, nil))
		case woxwidget.Wrap:
			for _, child := range n.Children {
				walk(child)
			}
		case woxwidget.Focusable:
			walk(n.Child)
		case woxwidget.Text:
			if n.Value == "Paused by offline mode" {
				sawPaused = true
			}
			if n.Value == "Refresh" || n.Value == "Restart" {
				sawRefreshOrRestart = true
			}
		case woxwidget.TextBlock:
			if n.Value == "Paused by offline mode" {
				sawPaused = true
			}
			if n.Value == "Refresh" || n.Value == "Restart" {
				sawRefreshOrRestart = true
			}
		case woxwidget.Semantics:
			walk(n.Child)
		case woxwidget.Stateful:
			if state := n.CreateState(); state != nil {
				walk(state.Build(woxwidget.StateContext{}, n.Widget))
			}
		case woxwidget.ScrollView:
			walk(n.Child)
		case woxwidget.Container:
			walk(n.Child)
		case woxwidget.Align:
			walk(n.Child)
		case woxwidget.Expanded:
			walk(n.Child)
		case woxwidget.Gesture:
			walk(n.Child)
		case woxwidget.Constrained:
			walk(n.Child)
		case woxwidget.Keyed:
			walk(n.Child)
		case woxwidget.Flex:
			for _, child := range n.Children {
				walk(child)
			}
		case woxwidget.Grid:
			for _, child := range n.Children {
				walk(child)
			}
		case woxwidget.Stack:
			for _, child := range n.Children {
				walk(child.Child)
			}
		}
	}
	walk(page)
	if !sawPaused {
		t.Fatal("expected unsandboxed runtime status to show Paused by offline mode")
	}
	if sawRefreshOrRestart {
		t.Fatal("did not expect Refresh or Restart button for unsandboxed runtime while offline")
	}
}
