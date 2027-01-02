package launcher

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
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

// The catalog supplies image references, while only preview requests supply PNG bytes.
type previewTestService struct {
	*themePreloadService
	requests chan string
	image    []byte
}

// Return a fresh asset map for each selected endpoint.
func (s *previewTestService) InstalledThemePreview(_ context.Context, _, id string) common.Theme {
	s.requests <- id
	theme := s.themes[contract.ThemeCatalogInstalled][0].Theme
	theme.ThemeId = id
	theme.AssetFiles = map[string][]byte{"frame.png": s.image}
	return theme
}

// Verify that decoded artwork never enters the warm catalog, even for a paired preview.
func TestSettingsThemeArtworkFollowsSelection(t *testing.T) {
	c, service, finished := newThemePreloadController(t)
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	previews := &previewTestService{service, make(chan string, 8), data.Bytes()}
	c.services = previews
	var art common.Theme
	if err := json.Unmarshal([]byte(`{"SchemaVersion":2,"ThemeId":"art","ThemeName":"A","Version":"1.0.0","MinWoxVersion":"2.0.0","BaseBackgroundColor":"#111111","BaseTextColor":"#ffffff","BaseAccentColor":"#ffffff","Surfaces":{"App":{"Background":{"Source":"frame.png","Mode":"stretch"}}}}`), &art); err != nil {
		t.Fatal(err)
	}
	dark := art
	dark.ThemeId, dark.ThemeName = "dark", "B"
	service.themes[contract.ThemeCatalogInstalled] = []contract.ThemeCatalogItem{
		{Theme: art}, {Theme: dark.CatalogSummary()},
		{Theme: common.Theme{ThemeId: "plain", ThemeName: "C"}},
		{Theme: common.Theme{ThemeId: "auto", ThemeName: "D", IsAutoAppearance: true, LightThemeId: "art", DarkThemeId: "dark"}},
		{Theme: common.Theme{ThemeId: "document", ThemeName: "E"}.CatalogSummary()},
	}
	close(service.release)
	c.preloadCatalogs()
	waitSettingsPreloads(t, finished)
	if len(previews.requests) != 0 || !c.installedCatalog.themes[0].ImageTheme || c.installedCatalog.themes[0].previewTheme.Surfaces != nil {
		t.Fatal("preload should retain only the image marker")
	}
	c.settings.tab = "theme"
	c.switchThemeSettingsMode("installed")
	waitPreview := func() {
		t.Helper()
		select {
		case <-finished:
		case <-time.After(3 * time.Second):
			t.Fatal("preview did not finish")
		}
	}
	waitPreview()
	app := c.themes[0].previewTheme.Surfaces.Get("App")
	if len(previews.requests) != 1 || <-previews.requests != "art" || app == nil || app.Background == nil || app.Background.Image == nil {
		t.Fatal("selected artwork missing")
	}
	c.selectTheme(2)
	if c.themes[0].previewTheme.Surfaces != nil || c.cancelPreview != nil {
		t.Fatal("plain selection retained previous artwork")
	}
	c.selectTheme(3)
	waitPreview()
	if len(previews.requests) != 2 || !c.themes[0].previewTheme.Surfaces.UsesImages() || !c.themes[1].previewTheme.Surfaces.UsesImages() {
		t.Fatal("AUTO needs both endpoint previews")
	}
	if <-previews.requests != "art" || <-previews.requests != "dark" {
		t.Fatal("wrong preview endpoints")
	}
	c.settings.tab = "general"
	c.SetAutoEditor(nil)
	if c.themes[0].previewTheme.Surfaces != nil || c.themes[1].previewTheme.Surfaces != nil {
		t.Fatal("leaving the page retained decoded images")
	}
	// File-backed documents can contain component overrides without any images.
	c.settings.tab = "theme"
	c.selectTheme(4)
	waitPreview()
	if len(previews.requests) != 1 || <-previews.requests != "document" {
		t.Fatal("missing document preview")
	}
	// Delay publication until after close, as a queued UI callback would be.
	queued := make(chan func(), 1)
	c.deps.RunOnUI = func(_ string, fn func()) error { queued <- fn; return nil }
	c.settings.tab = "theme"
	c.selectTheme(0)
	select {
	case publish := <-queued:
		c.releaseThemeCatalog()
		publish()
		if c.themes != nil || c.cancelPreview != nil {
			t.Fatal("late preview returned after close")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("preview callback was not queued")
	}
}
