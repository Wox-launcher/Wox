package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"wox/common"
	"wox/resource"
	"wox/setting"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

// TestActionBorderThemeMapping covers old themes, explicit zero, and independent edge colors.
func TestActionBorderThemeMapping(t *testing.T) {
	for _, tc := range []struct {
		json  string
		width float32
		color woxui.Color
	}{
		{`{"PreviewSplitLineColor":"#123456"}`, 1, woxui.Color{R: 0x12, G: 0x34, B: 0x56, A: 255}},
		{`{"ActionContainerBorderWidth":0,"ActionContainerBorderColor":"#ABCDEF80"}`, 0, woxui.Color{R: 0xAB, G: 0xCD, B: 0xEF, A: 128}},
		{`{"ActionContainerBorderWidth":2,"ActionContainerBorderColor":"#ABCDEF80"}`, 2, woxui.Color{R: 0xAB, G: 0xCD, B: 0xEF, A: 128}},
		{`{"ActionContainerBorderWidth":-2,"ActionContainerBorderColor":"rgba(0, 0, 0, 0)"}`, 0, woxui.Color{}},
	} {
		var core common.Theme
		if err := json.Unmarshal([]byte(tc.json), &core); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(core)
		if err != nil {
			t.Fatal(err)
		}
		var draft themeData
		if err := json.Unmarshal(encoded, &draft); err != nil {
			t.Fatal(err)
		}
		for _, data := range []themeData{fromCoreTheme(core), draft} {
			theme := paletteForTheme(data).componentTheme()
			if theme.ActionBorderWidth != tc.width || theme.ActionBorder != tc.color {
				t.Fatalf("%s: border = %v %#v, want %v %#v", tc.json, theme.ActionBorderWidth, theme.ActionBorder, tc.width, tc.color)
			}
		}
	}
}

type themeFakeService struct {
	contract.Services
	revision contract.ThemeCatalogRevision
	themes   map[contract.ThemeCatalog][]contract.ThemeCatalogItem
	storeErr error
	instErr  error
}

// TestActiveResultBorderThemeMapping covers the core adapter and preview palette path.
func TestActiveResultBorderThemeMapping(t *testing.T) {
	for _, width := range []int{-4, 0, 4} {
		data := fromCoreTheme(common.Theme{ResultItemActiveBorderLeftWidth: width, QueryBoxCursorColor: "#12AB34"})
		theme := paletteForTheme(data).componentTheme()
		if data.ResultItemActiveBorderLeftWidth != width || theme.SelectedBorderLeftWidth != float32(max(0, width)) {
			t.Fatalf("width %d lost in theme mapping: data=%d, component=%v", width, data.ResultItemActiveBorderLeftWidth, theme.SelectedBorderLeftWidth)
		}
		if theme.Cursor != (woxui.Color{R: 0x12, G: 0xAB, B: 0x34, A: 255}) {
			t.Fatalf("unexpected marker color: %#v", theme.Cursor)
		}
	}
}

func (f *themeFakeService) ThemeCatalogRevision(contract.ThemeCatalog) contract.ThemeCatalogRevision {
	return f.revision
}

func (f *themeFakeService) Themes(_ context.Context, _ string, catalog contract.ThemeCatalog) ([]contract.ThemeCatalogItem, error) {
	switch catalog {
	case contract.ThemeCatalogStore:
		if f.storeErr != nil {
			return nil, f.storeErr
		}
	case contract.ThemeCatalogInstalled:
		if f.instErr != nil {
			return nil, f.instErr
		}
	}
	return append([]contract.ThemeCatalogItem(nil), f.themes[catalog]...), nil
}

func newThemeControllerDeps() (CommonDeps, *int) {
	invalidateCalled := 0
	deps := CommonDeps{
		Invalidate: func() { invalidateCalled++ },
		Translate:  func(s string) string { return s },
	}
	return deps, &invalidateCalled
}

func TestThemeControllerThemes(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	c := newThemeSettingsController(deps)
	c.SetThemes([]themeSettingsTheme{{ID: "a"}, {ID: "b"}})
	got := c.Themes()
	if len(got) != 2 {
		t.Fatalf("Themes len = %d, want 2", len(got))
	}
	if got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("Themes = %+v, want [a, b]", got)
	}
}

func TestThemeControllerSelected(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	c := newThemeSettingsController(deps)
	c.SetThemeSelected(3)
	if got := c.ThemeSelected(); got != 3 {
		t.Fatalf("ThemeSelected = %d, want 3", got)
	}
}

func TestThemeControllerSearchEditor(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	c := newThemeSettingsController(deps)
	editor := woxui.NewTextEditor("query")
	c.SetThemeSearchEditor(editor)
	if got := c.ThemeSearchEditor(); got != editor {
		t.Fatalf("ThemeSearchEditor mismatch: got %v, want %v", got, editor)
	}
}

func TestThemeControllerWallpaper(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	c := newThemeSettingsController(deps)
	c.SetThemeWallpaperPath("/path/to/wallpaper.jpg")
	if got := c.ThemeWallpaperPath(); got != "/path/to/wallpaper.jpg" {
		t.Fatalf("ThemeWallpaperPath = %q, want /path/to/wallpaper.jpg", got)
	}
}

func TestThemeControllerReloadThemesSuccess(t *testing.T) {
	deps, invalidateCalled := newThemeControllerDeps()
	c := newThemeSettingsController(deps)
	items := []contract.ThemeCatalogItem{
		{Theme: common.Theme{ThemeId: "t1", ThemeName: "Theme One", AppBackgroundColor: "#000000", ResultItemActiveSubTitleColor: "#20202A"}},
		{Theme: common.Theme{ThemeId: "t2", ThemeName: "Theme Two", AppBackgroundColor: "#111111"}},
	}
	service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{contract.ThemeCatalogStore: items}}
	err := c.ReloadThemes(context.Background(), service, "session", "store", "", "")
	if err != nil {
		t.Fatalf("ReloadThemes error: %v", err)
	}
	snap := c.Snapshot()
	if !snap.ThemesLoaded {
		t.Fatalf("ThemesLoaded should be true after successful reload")
	}
	if snap.ThemesError != "" {
		t.Fatalf("ThemesError should be empty, got %q", snap.ThemesError)
	}
	if snap.ThemesLoading {
		t.Fatalf("ThemesLoading should be false after reload completes")
	}
	if len(snap.Themes) != 2 {
		t.Fatalf("Themes len = %d, want 2", len(snap.Themes))
	}
	if got := themeCatalogItem(snap.Themes[0], 0, settingsSnapshot{}).PreviewTheme.SelectedSubtitle; got != (woxui.Color{R: 32, G: 32, B: 42, A: 255}) {
		t.Fatalf("preview selected subtitle = %#v, want actual theme color", got)
	}
	if *invalidateCalled < 2 {
		t.Fatalf("Invalidate should be called at least twice, got %d", *invalidateCalled)
	}
}

func TestThemeControllerReloadStoreManifest(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	controller := newThemeSettingsController(deps)
	items := []contract.ThemeCatalogItem{{
		Theme: common.Theme{ThemeId: "s1", IsInstalled: true},
		Manifest: common.StoreThemeManifest{
			Id: "s1", Name: "Omarchy", Author: "qianlifeng", Version: "1.0.2", Description: "Charcoal",
			Website:        "https://example.com/omarchy",
			ScreenshotUrls: []string{"https://example.com/shot.png"},
			IconColors:     common.StoreThemeIconColors{Background: "#2D343A", Query: "transparent", Selected: "#394144", Outline: "#C7C2B3", OutlineWidth: 2},
			ImageTheme:     true,
			WoxViewTheme:   true,
		},
	}}
	service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{contract.ThemeCatalogStore: items}}
	if err := controller.ReloadThemes(context.Background(), service, "session", "store", "", ""); err != nil {
		t.Fatal(err)
	}
	theme := controller.Snapshot().Themes[0]
	if theme.ID != "s1" || theme.Name != "Omarchy" || theme.URL != "https://example.com/omarchy" || !theme.IsInstalled || !theme.ImageTheme || !theme.WoxViewTheme {
		t.Fatalf("store theme = %#v", theme)
	}
	if len(theme.ScreenshotURLs) != 1 {
		t.Fatalf("store media = %#v", theme)
	}
	if !theme.HasSwatch || theme.previewTheme.AppBackgroundColor != "#2D343A" || theme.previewTheme.QueryBoxBackgroundColor != "#00000000" || theme.previewTheme.ResultItemActiveBackgroundColor != "#394144" {
		t.Fatalf("store swatch = %#v", theme.previewTheme)
	}
	if theme.previewTheme.AppBorderWidth == nil || *theme.previewTheme.AppBorderWidth != 2 {
		t.Fatal("store swatch should keep the authored outline width")
	}
}

func TestThemeControllerReloadInstalledImageTheme(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	controller := newThemeSettingsController(deps)
	var imageTheme common.Theme
	if err := json.Unmarshal([]byte(`{"SchemaVersion":2,"ThemeId":"knit","ThemeName":"Knit","ThemeAuthor":"qianlifeng","Version":"1.1.1","MinWoxVersion":"2.0.0","BaseBackgroundColor":"#F5F1E9","BaseTextColor":"#243140","BaseAccentColor":"#526F89","Surfaces":{"App":{"Background":{"Source":"frame.png","Mode":"stretch"}}}}`), &imageTheme); err != nil {
		t.Fatal(err)
	}
	var plain common.Theme
	if err := json.Unmarshal([]byte(`{"SchemaVersion":2,"ThemeId":"plain","ThemeName":"Plain","Version":"1.0.0","MinWoxVersion":"2.0.0","BaseBackgroundColor":"#111111","BaseTextColor":"#ffffff","BaseAccentColor":"#ffffff"}`), &plain); err != nil {
		t.Fatal(err)
	}
	service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogInstalled: {{Theme: imageTheme}, {Theme: plain}},
	}}
	if err := controller.ReloadThemes(context.Background(), service, "session", "installed", "", ""); err != nil {
		t.Fatal(err)
	}
	themes := controller.Snapshot().Themes
	if len(themes) != 2 || themes[0].ID != "knit" || !themes[0].ImageTheme || themes[1].ID != "plain" || themes[1].ImageTheme {
		t.Fatalf("installed image marker = %#v", themes)
	}
}

// Even a static decoration earns the badge. A packaged image can also require
// the memory hint while its preview is still unloaded.
func TestThemeCatalogWoxViewArtwork(t *testing.T) {
	const leaf = `{"type":"path","props":{"path":[{"op":"M","values":[0,0]},{"op":"L","values":[1,0]},{"op":"L","values":[1,1]},{"op":"Z"}]}}`
	const tile = `{"type":"image","props":{"source":{"imageType":"asset","imageData":"tile.png"}}}`
	for _, tc := range []struct {
		name, node string
		image      bool
	}{
		{"static", leaf, false},
		{"mixed", tile, true},
	} {
		data := `{"SchemaVersion":2,"ThemeId":"test","ThemeName":"Test","MinWoxVersion":"2.5.5","BaseBackgroundColor":"#123456","BaseTextColor":"#FFFFFF","BaseAccentColor":"#AAFFEE","Surfaces":{"Toolbar":{"WoxView":{"Foreground":{"View":{"version":1,"root":` + tc.node + `}}}}}}`
		theme, err := common.ParseThemeDocument([]byte(data), themeMotionMinVersion)
		if err != nil {
			t.Fatal(err)
		}
		service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
			contract.ThemeCatalogInstalled: {{Theme: theme}},
		}}
		themes, err := loadThemeCatalog(context.Background(), service, "session", contract.ThemeCatalogInstalled)
		if err != nil {
			t.Fatal(err)
		}
		item := themeCatalogItem(themes[0], 0, settingsSnapshot{})
		if !item.WoxViewTheme || item.ImageTheme != tc.image {
			t.Fatalf("%s: WoxView=%v image=%v", tc.name, item.WoxViewTheme, item.ImageTheme)
		}
	}
}

// Use the bundled English labels and synchronous artwork for catalog view tests.
func newThemeCatalogTestController(t *testing.T) *themeSettingsController {
	t.Helper()
	app := bindTestApp(&App{})
	raw, err := resource.LangFS.ReadFile("lang/en_US.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &app.language.translations); err != nil {
		t.Fatal(err)
	}
	c := app.themeSettings
	c.imageForTint = func(source woxImage, tint *woxui.Color, size int) *woxui.Image {
		img, err := decodeWoxImageWithTint(source, tint, size)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	c.imageForSurface = func(source woxImage, size int, _ woxui.Color) *woxui.Image {
		return c.imageForTint(source, nil, size)
	}
	return c
}

// Returning from the store must restore installed previews before the next frame.
func TestInstalledThemeCatalogSwitchBack(t *testing.T) {
	c := newThemeCatalogTestController(t)
	c.deps, _ = newThemeControllerDeps()
	c.settings.open = true
	c.lifecycleCtx = context.Background()
	c.updateSettingsText = func(bool) {}
	c.generalSettings().Update(func(data *settingsData) { data.ThemeID = "night" })
	service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogInstalled: {{Theme: common.Theme{ThemeId: "day", ThemeName: "Day"}}, {Theme: common.Theme{ThemeId: "night", ThemeName: "Night"}}},
		contract.ThemeCatalogStore:     {{Manifest: common.StoreThemeManifest{Id: "other", Name: "Other"}}},
	}}
	c.services = service
	for _, mode := range []string{"installed", "store"} {
		c.SetThemesMode(mode)
		if err := c.ReloadThemes(context.Background(), service, "session", mode, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	c.SetThemeSearchEditor(woxui.NewTextEditor("other"))
	c.switchThemeSettingsMode("installed")
	snap := c.Snapshot()
	if snap.ThemesLoading || !snap.ThemesLoaded || len(snap.Themes) != 2 {
		t.Fatalf("first frame after switch: loading=%t, loaded=%t, themes=%d", snap.ThemesLoading, snap.ThemesLoaded, len(snap.Themes))
	}
	if snap.ThemeSearch.Text != "" || snap.ThemeSelected != 1 || snap.Themes[1].ID != "night" {
		t.Fatal("the restored list should clear store search and select the applied theme")
	}
}

// A warm store should display its own rows immediately after browsing installed themes.
func TestThemeStoreSwitchBack(t *testing.T) {
	c := newThemeCatalogTestController(t)
	c.deps, _ = newThemeControllerDeps()
	c.settings.open = true
	c.lifecycleCtx = context.Background()
	c.updateSettingsText = func(bool) {}
	c.services = &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogStore:     {{Manifest: common.StoreThemeManifest{Id: "store-only", Name: "Store theme"}}},
		contract.ThemeCatalogInstalled: {{Theme: common.Theme{ThemeId: "local"}}},
	}}
	for _, mode := range []string{"store", "installed"} {
		c.resetThemeCatalog(mode)
		if err := c.reloadThemes(mode, ""); err != nil {
			t.Fatal(err)
		}
	}
	c.SetThemeSearchEditor(woxui.NewTextEditor("local"))
	c.switchThemeSettingsMode("store")
	snap := c.Snapshot()
	if snap.ThemesLoading || !snap.ThemesLoaded || len(snap.Themes) != 1 {
		t.Fatalf("first store frame: loading=%t, loaded=%t, themes=%d", snap.ThemesLoading, snap.ThemesLoaded, len(snap.Themes))
	}
	if snap.ThemeSearch.Text != "" || snap.ThemeSelected != 0 || snap.Themes[0].ID != "store-only" {
		t.Fatal("the store should clear installed search and show its own first theme")
	}
}

// Successful empty lists are reusable until their inputs change or the window closes.
func TestThemeCatalogInvalidation(t *testing.T) {
	for _, mode := range []string{"installed", "store"} {
		t.Run(mode, func(t *testing.T) {
			c := newThemeCatalogTestController(t)
			c.deps, _ = newThemeControllerDeps()
			c.settings.open = true
			service := &themeFakeService{}
			c.services = service
			revisions := []contract.ThemeCatalogRevision{{}, {Themes: 1}, {Themes: 1, Language: 1}}
			if mode == "store" {
				revisions = append(revisions, contract.ThemeCatalogRevision{Themes: 1, Language: 1, Store: 1})
			}
			for _, revision := range revisions {
				service.revision = revision
				c.resetThemeCatalog(mode)
				if !c.prepareThemeCatalog() {
					t.Fatalf("expected a fresh load for revision %+v", revision)
				}
				if err := c.reloadThemes(mode, ""); err != nil {
					t.Fatal(err)
				}
				c.resetThemeCatalog(mode)
				if c.prepareThemeCatalog() || !c.ThemesLoaded() || c.ThemesLoading() {
					t.Fatalf("reloaded unchanged revision %+v", revision)
				}
			}
			c.releaseThemeCatalog()
			c.resetThemeCatalog(mode)
			if !c.prepareThemeCatalog() {
				t.Fatal("closed settings retained the catalog")
			}
		})
	}
}

// Offline errors should replace online rows without becoming a cached empty result.
func TestThemeStoreOfflineRetry(t *testing.T) {
	c := newThemeCatalogTestController(t)
	c.deps, _ = newThemeControllerDeps()
	c.settings.open = true
	service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogStore: {{Manifest: common.StoreThemeManifest{Id: "a"}}},
	}}
	c.services = service
	c.resetThemeCatalog("store")
	if err := c.reloadThemes("store", ""); err != nil {
		t.Fatal(err)
	}
	service.revision.Offline = true
	service.storeErr = errors.New("offline")
	if !c.prepareThemeCatalog() || len(c.themes) != 0 {
		t.Fatal("offline mode reused online results")
	}
	if err := c.reloadThemes("store", ""); err == nil {
		t.Fatal("expected the offline error")
	}
	service.revision.Offline = false
	service.storeErr = nil
	c.resetThemeCatalog("store")
	if !c.prepareThemeCatalog() {
		t.Fatal("failed store requests must be retried")
	}
}

// Simulate navigation or window closure between fetching a catalog and publishing its result.
func TestThemeCatalogIgnoresLateResponse(t *testing.T) {
	c := newThemeCatalogTestController(t)
	c.deps, _ = newThemeControllerDeps()
	c.settings.open = true
	c.updateSettingsText = func(bool) {}
	c.services = &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogInstalled: {{Theme: common.Theme{ThemeId: "day"}}},
	}}
	c.resetThemeCatalog("installed")
	if err := c.reloadThemes("installed", ""); err != nil {
		t.Fatal(err)
	}
	c.resetThemeCatalog("store")
	c.deps.RunOnUI = func(name string, apply func()) error {
		if name == "apply theme catalog" {
			c.switchThemeSettingsMode("installed")
		}
		apply()
		return nil
	}
	if err := c.reloadThemes("store", ""); err != nil {
		t.Fatal(err)
	}
	if c.ThemesMode() != "installed" || c.ThemesLoading() || len(c.themes) != 1 || c.themes[0].ID != "day" {
		t.Fatal("a late store response replaced the installed list")
	}
	c.deps.RunOnUI = func(name string, apply func()) error {
		if name == "apply theme catalog" {
			c.releaseThemeCatalog()
		}
		apply()
		return nil
	}
	if err := c.reloadThemes("installed", ""); err != nil {
		t.Fatal(err)
	}
	if c.themes != nil || c.installedCatalog.themes != nil || c.storeCatalog.themes != nil {
		t.Fatal("a late response retained previews after closing settings")
	}
}

// Both catalogs show a loading message before their first results arrive.
func TestThemeCatalogLoadingMessage(t *testing.T) {
	c := newThemeCatalogTestController(t)
	for _, mode := range []string{"installed", "store"} {
		snapshot := settingsSnapshot{palette: settingsPalette()}
		snapshot.theme.ThemesMode = mode
		snapshot.theme.ThemesLoading = true
		props := c.themeCatalogProps(snapshot, 920, 720, 1.5)
		if props.Message != "Loading themes..." {
			t.Errorf("%s loading message = %q", mode, props.Message)
		}
	}
}

// The installed catalog must show the applied theme even while previewing another one.
func TestInstalledThemeCatalogPreview(t *testing.T) {
	c := newThemeCatalogTestController(t)
	snapshot := settingsSnapshot{palette: settingsPalette()}
	snapshot.general.Data.ThemeID = "glass"
	snapshot.theme.ThemesMode = "installed"
	snapshot.theme.Themes = []themeSettingsTheme{{ID: "glass", IsSystem: true}, {ID: "night", ImageTheme: true, WoxViewTheme: true}}
	snapshot.theme.ThemeSelected = 1
	props := c.themeCatalogProps(snapshot, 920, 720, 1.5)
	if props.MemoryHint != "May use more memory" || props.MemoryTooltip != "Because this theme uses images and WoxView, it may use more memory than a standard theme." || !props.Detail.ImageTheme || !props.Detail.WoxViewTheme {
		t.Fatal("the mixed theme preview must include both badges and a localized memory hint")
	}
	if !props.Items[0].Active || props.Items[0].Selected || props.Detail.Active || !props.Detail.Selected || props.SystemIcon == nil || props.InstalledIcon == nil {
		t.Fatal("applied theme and preview selection must remain independent")
	}
	want := [][2]string{{"Visual Studio Code", "Application"}, {"Downloads", "~/Downloads"}, {"Search on Google", "Web Search"}, {"128 × 64", "8192"}}
	if len(props.PreviewResults) != len(want) {
		t.Fatalf("preview row count = %d", len(props.PreviewResults))
	}
	for i, result := range props.PreviewResults {
		if result.Title != want[i][0] || result.Subtitle != want[i][1] || result.Selected != (i == 1) || result.Icon == nil || result.Icon.Width == 0 {
			t.Fatalf("preview row %d = %+v", i, result)
		}
	}
	snapshot.theme.Themes = append(snapshot.theme.Themes, themeSettingsTheme{ID: "auto", Name: "Auto", IsAuto: true})
	snapshot.theme.ThemeSearch.Text = "auto"
	snapshot.theme.AutoEditor = &autoThemeEditorSnapshot{Active: true, PickerSlot: "dark"}
	picker := c.themeCatalogProps(snapshot, 920, 720, 1.5)
	if picker.AutoPickerThemes[0].WoxViewTheme || !picker.AutoPickerThemes[1].WoxViewTheme || picker.WoxViewThemeIcon == nil || picker.WoxViewThemeIcon.Width != 24 || picker.WoxViewThemeLabel != "WoxView theme · Supports vector graphics and animation" {
		t.Fatal("picker lost the WoxView badge, physical icon size or localized tooltip")
	}
	if picker.PickerSearchHint != "Search 2 themes" || picker.PickerEmptyLabel == "" {
		t.Fatalf("unexpected picker labels %q, %q", picker.PickerSearchHint, picker.PickerEmptyLabel)
	}
	if picker.PickerCurrentLabel != "Current dark theme" {
		t.Fatalf("dark endpoint tooltip = %q", picker.PickerCurrentLabel)
	}
	snapshot.theme.AutoEditor.PickerSlot = "light"
	if label := c.themeCatalogProps(snapshot, 920, 720, 1.5).PickerCurrentLabel; label != "Current light theme" {
		t.Fatalf("light endpoint tooltip = %q", label)
	}
	snapshot.theme.AutoEditor = nil
	snapshot.theme.ThemeSearch.Text = ""
	snapshot.theme.ThemesMode = "store"
	store := c.themeCatalogProps(snapshot, 920, 720, 1.5)
	if len(store.PreviewResults) != 0 || store.SystemIcon != nil {
		t.Fatal("store screenshots should not load installed catalog artwork")
	}
}

// The editor can scroll through the same rows until a catalog input changes.
func TestThemeAutoPickerCatalog(t *testing.T) {
	c := bindTestApp(&App{}).themeSettings
	c.SetThemes([]themeSettingsTheme{
		{ID: "auto", Name: "Wox Auto", IsAuto: true, LightThemeID: "light", DarkThemeID: "dark"},
		{ID: "light", Name: "Wox Light"},
		{ID: "dark", Name: "Wox Dark"},
	})
	snap := settingsSnapshot{theme: c.Snapshot()}
	snap.theme.ThemesMode = "installed"
	snap.theme.AutoEditor = &autoThemeEditorSnapshot{Active: true, PickerSlot: "dark"}
	snap.theme.ThemeSearch.Text = "auto"
	items, choices, _ := c.themeCatalogRows(snap, 920)
	if len(items) != 1 || !items[0].IsAuto || len(choices) != 2 || choices[0].ID != "light" || choices[1].ID != "dark" {
		t.Fatal("choices should include all non-auto themes regardless of the underlying search")
	}
	snap.theme.Themes = c.Snapshot().Themes
	_, again, _ := c.themeCatalogRows(snap, 1200)
	if &again[0] != &choices[0] {
		t.Fatal("overlay should reuse the page palettes")
	}
	snap.theme.ThemeSearch.Text = "dark"
	snap.theme.ThemeSelected = 2
	snap.general.Data.ThemeID = "light"
	items, choices, detail := c.themeCatalogRows(snap, 920)
	if len(items) != 1 || !items[0].Selected || !choices[0].Active || detail == nil || detail.ID != "dark" {
		t.Fatal("catalog selection or search became stale")
	}
	reloaded := c.Themes()
	reloaded[2].Name = "New Dark"
	c.SetThemes(reloaded)
	snap.theme.Themes = c.Snapshot().Themes
	_, choices, _ = c.themeCatalogRows(snap, 920)
	if choices[1].Name != "New Dark" {
		t.Fatal("reload must invalidate cached choices")
	}
	snap.theme.AutoEditor = nil
	_, choices, _ = c.themeCatalogRows(snap, 920)
	if c.pickerCatalog != nil || choices != nil {
		t.Fatal("closed editor should release picker rows")
	}
}

func TestAutoThemeEditorSnapshotRequiresActiveDraft(t *testing.T) {
	if snapshotAutoThemeEditor(nil) != nil || snapshotAutoThemeEditor(&autoThemeEditorState{}) != nil {
		t.Fatal("inactive auto editor should not appear in the catalog snapshot")
	}
	state := &autoThemeEditorState{
		active: true, overwrite: true, sourceID: "user-auto", nameEditor: woxui.NewTextEditor("Evening"),
		lightThemeID: "light", darkThemeID: "dark", hoverSlot: "light", pickerSlot: "dark",
	}
	got := snapshotAutoThemeEditor(state)
	if got == nil || !got.Active || got.Name.Text != "Evening" || got.LightThemeID != "light" || got.PickerSlot != "dark" {
		t.Fatalf("auto editor snapshot = %#v", got)
	}
}

func TestThemeControllerRetainsAutoAppearanceVariantIDs(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	c := newThemeSettingsController(deps)
	service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogInstalled: {{Theme: common.Theme{ThemeId: "auto", IsAutoAppearance: true, LightThemeId: "light", DarkThemeId: "dark"}}},
	}}

	if err := c.ReloadThemes(context.Background(), service, "session", "installed", "", ""); err != nil {
		t.Fatalf("ReloadThemes error: %v", err)
	}
	got := c.Snapshot().Themes[0]
	if got.LightThemeID != "light" || got.DarkThemeID != "dark" {
		t.Fatalf("AUTO variant IDs = %q/%q, want light/dark", got.LightThemeID, got.DarkThemeID)
	}
}

func TestThemeControllerReloadThemesError(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	c := newThemeSettingsController(deps)
	service := &themeFakeService{storeErr: errors.New("network failed")}
	err := c.ReloadThemes(context.Background(), service, "session", "store", "", "")
	if err == nil {
		t.Fatalf("ReloadThemes should return error on network failure")
	}
	snap := c.Snapshot()
	if snap.ThemesLoaded {
		t.Fatalf("ThemesLoaded should be false on error")
	}
	if snap.ThemesError == "" {
		t.Fatalf("ThemesError should be recorded, got empty")
	}
	if snap.ThemesLoading {
		t.Fatalf("ThemesLoading should be false after error")
	}
}

func TestThemeCatalogSelectionFallsBackToAppliedTheme(t *testing.T) {
	themes := []themeSettingsTheme{
		{ID: "auto", Name: "Wox Auto"},
		{ID: "dark", Name: "Wox Dark"},
		{ID: setting.DefaultThemeId, Name: "Wox Glass"},
		{ID: "light", Name: "Wox Light"},
	}
	if got := themeCatalogSelection(themes, "removed-user-theme", setting.DefaultThemeId); got != 2 {
		t.Fatalf("selection after uninstall = %d, want Glass at index 2", got)
	}
	if got := themeCatalogSelection(themes, setting.DefaultThemeId, "unused"); got != 2 {
		t.Fatalf("selection of Glass = %d, want 2", got)
	}
	if got := themeCatalogSelection(nil, "removed-user-theme", setting.DefaultThemeId); got != -1 {
		t.Fatalf("empty catalog selection = %d, want -1", got)
	}
}

func TestThemeControllerSelectsGlassWhenUninstalledThemeIsGone(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	c := newThemeSettingsController(deps)
	c.SetThemesMode("installed")
	c.SetThemes([]themeSettingsTheme{{ID: "removed-user-theme", Name: "Custom"}, {ID: setting.DefaultThemeId, Name: "Wox Glass"}})
	c.SetThemeSelected(0)
	service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogInstalled: {
			{Theme: common.Theme{ThemeId: "auto", ThemeName: "Wox Auto", IsSystem: true}},
			{Theme: common.Theme{ThemeId: setting.DefaultThemeId, ThemeName: "Wox Glass", IsSystem: true}},
			{Theme: common.Theme{ThemeId: "dark", ThemeName: "Wox Dark", IsSystem: true}},
		},
	}}
	if err := c.ReloadThemes(context.Background(), service, "session", "installed", "removed-user-theme", setting.DefaultThemeId); err != nil {
		t.Fatalf("ReloadThemes error: %v", err)
	}
	if got := c.Snapshot().Themes[c.ThemeSelected()].ID; got != setting.DefaultThemeId {
		t.Fatalf("selected after uninstall = %q, want Glass %q", got, setting.DefaultThemeId)
	}
}

func TestThemeControllerThemesMode(t *testing.T) {
	deps, _ := newThemeControllerDeps()
	c := newThemeSettingsController(deps)
	c.SetThemesMode("store")
	if got := c.ThemesMode(); got != "store" {
		t.Fatalf("ThemesMode = %q, want store", got)
	}
}

// A hovered icon can disappear without a pointer move when the dialog closes.
func TestThemeAutoPickerDismissesTooltip(t *testing.T) {
	c := bindTestApp(&App{}).themeSettings
	var hidden int
	c.setSettingChoiceTooltip = func(inside bool, _ string, _ woxui.Rect) {
		if !inside {
			hidden++
		}
	}
	editor := &autoThemeEditorState{active: true, pickerSlot: "light", lightThemeID: "light", darkThemeID: "dark"}
	c.SetAutoEditor(editor)
	c.closeAutoThemePicker()
	if hidden != 1 || editor.pickerSlot != "" || editor.lightThemeID != "light" {
		t.Fatal("cancel should hide the tooltip without changing the theme")
	}
	editor.pickerSlot = "dark"
	c.pickAutoThemeEndpoint("glass")
	if hidden != 2 || editor.pickerSlot != "" || editor.darkThemeID != "glass" {
		t.Fatal("selection should hide the tooltip and update the dark theme")
	}
}
