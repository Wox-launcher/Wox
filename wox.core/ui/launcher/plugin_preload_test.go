package launcher

import (
	"context"
	"testing"

	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

type pluginPreloadService struct {
	contract.Services
	started   chan contract.PluginCatalog
	release   chan struct{}
	cancelled chan contract.PluginCatalog
}

// Hold each catalog independently of the UI until the test releases it or Settings closes.
func (s *pluginPreloadService) Plugins(ctx context.Context, _ string, catalog contract.PluginCatalog) ([]contract.PluginCatalogItem, error) {
	s.started <- catalog
	select {
	case <-ctx.Done():
		s.cancelled <- catalog
		// A service may still deliver results after cancellation.
	case <-s.release:
	}
	return []contract.PluginCatalogItem{{ID: string(catalog), Name: string(catalog)}}, nil
}

// Serialize background callbacks and signal only after each preload has committed.
func newPluginPreloadApp(t *testing.T) (*App, *pluginPreloadService, <-chan struct{}) {
	t.Helper()
	service := &pluginPreloadService{started: make(chan contract.PluginCatalog, 8), cancelled: make(chan contract.PluginCatalog, 8), release: make(chan struct{})}
	app := newApp(false, service, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	t.Cleanup(app.cancel)
	ui := &testUIRunner{}
	app.uiCall = nil
	app.pluginSettings.deps.RunOnUI = ui.Run
	app.settingsSearch.deps.RunOnUI = ui.Run
	finished := make(chan struct{}, 8)
	app.pluginSettings.runOnUI = func(name string, fn func()) error {
		err := ui.Run(name, fn)
		if name == "finish settings plugin preload" {
			finished <- struct{}{}
		}
		return err
	}
	app.settingsWindow.open = true
	return app, service, finished
}

func TestSettingsPluginPreloadsJoinNavigation(t *testing.T) {
	app, service, finished := newPluginPreloadApp(t)
	c := app.pluginSettings
	c.preloadCatalogs()
	if got := waitSettingsPreloads(t, service.started); got[0] == got[1] {
		t.Fatalf("expected both installed and store requests, got %v", got)
	}
	c.preloadCatalogs()
	app.selectSettingsNavItem(settingNavSpec{tab: "plugins", mode: "store"})
	app.selectSettingsNavItem(settingNavSpec{tab: "plugins", mode: "installed"})
	close(service.release)
	waitSettingsPreloads(t, finished)
	if len(service.started) != 0 || !app.settingsSearch.Loaded() || len(app.settingsSearch.plugins) != 1 {
		t.Fatal("search and navigation should share the two preloads")
	}
	if c.pluginsStore || !c.pluginsLoaded || c.pluginsLoading || c.Form() == nil || c.Form().pluginID != string(contract.PluginCatalogInstalled) {
		t.Fatal("late store results replaced the installed plugin or its form")
	}
	app.selectSettingTab("general")
	app.selectSettingsNavItem(settingNavSpec{tab: "plugins", mode: "store"})
	if !c.pluginsStore || !c.pluginsLoaded || c.pluginsLoading || len(c.plugins) != 1 || c.plugins[0].ID != string(contract.PluginCatalogStore) || c.Form() != nil {
		t.Fatal("entering from General should show the cached store immediately")
	}
	app.openInstalledPluginSettings(string(contract.PluginCatalogInstalled))
	if c.pluginsLoading || c.Form() == nil || len(service.started) != 0 {
		t.Fatal("a plugin detail jump should reuse the installed catalog")
	}
	app.selectSettingsNavItem(settingNavSpec{tab: "plugins", mode: "store"})
	app.selectSettingsNavItem(settingNavSpec{tab: "plugins", mode: "installed"})
	if c.pluginsLoading || c.Form() == nil || len(service.started) != 0 {
		t.Fatal("switching back should restore installed settings without another load")
	}
	app.settingsSearch.ReleaseWindowMemory()
	c.ReleaseWindowMemory()
	if c.plugins != nil || c.storeCatalog.plugins != nil || c.installedCatalog.plugins != nil || c.Form() != nil || app.settingsSearch.plugins != nil {
		t.Fatal("window retained plugin catalogs or forms")
	}
}

func TestSettingsPluginPreloadsCancelledOnClose(t *testing.T) {
	app, service, finished := newPluginPreloadApp(t)
	c := app.pluginSettings
	c.preloadCatalogs()
	waitSettingsPreloads(t, service.started)
	app.settingsWindow.open = false
	app.settingsSearch.ReleaseWindowMemory()
	c.ReleaseWindowMemory()
	waitSettingsPreloads(t, service.cancelled)
	waitSettingsPreloads(t, finished)
	if c.installedCatalog.loaded || c.storeCatalog.loaded || app.settingsSearch.Loaded() || len(app.settingsSearch.plugins) != 0 {
		t.Fatal("late results repopulated a closed window")
	}
	app.settingsWindow.open = true
	close(service.release)
	c.preloadCatalogs()
	waitSettingsPreloads(t, finished)
	if !c.installedCatalog.loaded || !c.storeCatalog.loaded || !app.settingsSearch.Loaded() || c.pluginsLoaded || c.Form() != nil {
		t.Fatal("reopening should warm fresh caches without creating a visible plugin form")
	}
}
