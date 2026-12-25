package launcher

import (
	"context"
	"testing"
	"time"

	"wox/common"
	"wox/ui/contract"
)

type themePreloadService struct {
	themeFakeService
	started   chan contract.ThemeCatalog
	release   chan struct{}
	cancelled chan contract.ThemeCatalog
}

// Simulate a slow package reader that may still return data after cancellation.
func (s *themePreloadService) Themes(ctx context.Context, session string, catalog contract.ThemeCatalog) ([]contract.ThemeCatalogItem, error) {
	s.started <- catalog
	select {
	case <-ctx.Done():
		s.cancelled <- catalog
	case <-s.release:
	}
	return s.themeFakeService.Themes(ctx, session, catalog)
}

// Wait for UI publication independently of the order in which the catalogs finish.
func newThemePreloadController(t *testing.T) (*themeSettingsController, *themePreloadService, <-chan struct{}) {
	t.Helper()
	c := newThemeCatalogTestController(t)
	service := &themePreloadService{
		started: make(chan contract.ThemeCatalog, 8), cancelled: make(chan contract.ThemeCatalog, 8), release: make(chan struct{}),
	}
	service.themes = map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogInstalled: {{Theme: common.Theme{ThemeId: "local"}}},
		contract.ThemeCatalogStore:     {{Manifest: common.StoreThemeManifest{Id: "remote"}}},
	}
	c.services = service
	c.settings.open = true
	c.lifecycleCtx = t.Context()
	c.updateSettingsText = func(bool) {}
	c.deps, _ = newThemeControllerDeps()
	ui := &testUIRunner{}
	finished := make(chan struct{}, 8)
	c.deps.RunOnUI = func(name string, fn func()) error {
		err := ui.Run(name, fn)
		finished <- struct{}{}
		return err
	}
	return c, service, finished
}

func TestSettingsThemePreloadsJoinNavigation(t *testing.T) {
	c, service, finished := newThemePreloadController(t)
	c.preloadCatalogs()
	if got := waitSettingsPreloads(t, service.started); got[0] == got[1] {
		t.Fatalf("expected installed and store requests, got %v", got)
	}
	c.preloadCatalogs()
	c.switchThemeSettingsMode("installed")
	c.switchThemeSettingsMode("store")
	if !c.themesLoading || len(service.started) != 0 {
		t.Fatal("navigation should join the existing preloads")
	}
	close(service.release)
	waitSettingsPreloads(t, finished)
	if c.themesLoading || !c.themesLoaded || len(c.themes) != 1 || c.themes[0].ID != "remote" || c.themeSelected != 0 {
		t.Fatal("only the visible store should publish its selection")
	}
	c.switchThemeSettingsMode("installed")
	if c.themesLoading || len(c.themes) != 1 || c.themes[0].ID != "local" || len(service.started) != 0 {
		t.Fatal("installed previews were not available on the first frame")
	}
	c.releaseThemeCatalog()
	if c.themes != nil || c.storeCatalog.themes != nil || c.installedCatalog.themes != nil || c.pickerCatalog != nil {
		t.Fatal("closed settings retained theme previews")
	}
}

func TestSettingsThemePreloadsCancelledOnClose(t *testing.T) {
	c, service, finished := newThemePreloadController(t)
	c.preloadCatalogs()
	waitSettingsPreloads(t, service.started)
	c.settings.open = false
	c.releaseThemeCatalog()
	waitSettingsPreloads(t, service.cancelled)
	waitSettingsPreloads(t, finished)
	if c.storeCatalog.themes != nil || c.installedCatalog.themes != nil {
		t.Fatal("late results restored a released catalog")
	}
	c.settings.open = true
	close(service.release)
	c.preloadCatalogs()
	waitSettingsPreloads(t, finished)
	if len(c.storeCatalog.themes) != 1 || len(c.installedCatalog.themes) != 1 || c.themesLoaded || c.themesLoading || c.themes != nil {
		t.Fatal("reopening should warm both catalogs without selecting a theme page")
	}
}

func TestSettingsThemePreloadFailureRetriesOnVisit(t *testing.T) {
	c, service, finished := newThemePreloadController(t)
	service.storeErr = context.DeadlineExceeded
	close(service.release)
	c.preloadCatalogs()
	waitSettingsPreloads(t, finished)
	if c.themesError != "" || c.storeCatalog.themes != nil || c.installedCatalog.themes == nil {
		t.Fatal("background store failure leaked into the active page or was cached")
	}
	service.storeErr = nil
	c.switchThemeSettingsMode("store")
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("store retry did not finish")
	}
	if c.themesLoading || !c.themesLoaded || len(c.themes) != 1 || c.themes[0].ID != "remote" {
		t.Fatal("visiting the store should retry a failed preload")
	}
}
