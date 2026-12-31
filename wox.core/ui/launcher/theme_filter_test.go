package launcher

import (
	"testing"
	"wox/common"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

// The dropdowns, keyboard navigation and preview should use the same source indexes.
func TestThemeFiltersAndSelection(t *testing.T) {
	c := newThemeCatalogTestController(t)
	c.settings.open, c.settings.tab = true, "theme"
	c.updateSettingsText = func(bool) {}
	c.SetThemesMode("installed")
	c.SetThemes([]themeSettingsTheme{
		{ID: "plain", Name: "Plain", IsSystem: true},
		{ID: "flow", Name: "Flow", IsSystem: true, DynamicTheme: true},
		{ID: "auto", Name: "Auto", IsAuto: true},
		{ID: "mixed", Name: "Flowing river", DynamicTheme: true, ImageTheme: true, IsUpgradable: true},
		{ID: "paper", Name: "Paper", ImageTheme: true},
	})
	c.generalSettings().Update(func(d *settingsData) { d.ThemeID = "plain" })
	c.openThemeFilterPanel()
	snapshot := func() settingsSnapshot { return settingsSnapshot{theme: c.Snapshot(), palette: settingsPalette()} }
	choose := func(id, label string) {
		t.Helper()
		panel := c.themeFilterPanelProps(snapshot())
		anchor := woxui.Rect{X: 100, Y: 40, Width: 200, Height: 32}
		panel.OnOpen(id, anchor)
		picker := c.generalSettings().ChoicePicker()
		if picker == nil || picker.item.key != "theme-filter-"+id || picker.anchor != anchor {
			t.Fatalf("missing anchored picker for %s", id)
		}
		for i, option := range picker.item.choices {
			if option.label == label {
				c.generalSettings().chooseSettingChoice(i)
				return
			}
		}
		t.Fatalf("no %s option on %s", label, id)
	}
	choose("type", "Dynamic")
	props := c.themeCatalogProps(snapshot(), 920, 700, 1.5)
	if !props.FilterActive || props.FilterIcon.Width != 24 || props.SearchPlaceholder != "Search 2 themes" || props.Detail == nil || props.Detail.ID != "flow" || props.Items[1].SourceIndex != 3 {
		t.Fatal("dynamic theme filter lost physical icon size, count or selection")
	}
	if !c.onThemeSettingsKey(woxui.KeyEvent{Key: woxui.KeyArrowDown, Down: true}) || c.themeSelected != 1 {
		t.Fatal("panel leaked an arrow key into the list")
	}
	choose("source", "Third-party")
	choose("upgrade", "Upgradable")
	props = c.themeCatalogProps(snapshot(), 920, 700, 1)
	panel := props.FilterPanel
	if props.SearchPlaceholder != "Search 1 theme" || !panel.ResetEnabled || len(panel.Fields) != 3 || panel.Fields[0].Value != "Dynamic" || c.themeSelected != 3 {
		t.Fatal("combined filters should preserve the matching mixed theme")
	}
	choose("type", "Image")
	_ = c.setThemeSearchValue("  PAPER ")
	props = c.themeCatalogProps(snapshot(), 920, 700, 1)
	if len(props.Items) != 0 || props.Detail != nil || props.EmptyTitle == "" || c.themeSelected != -1 {
		t.Fatal("an empty filter result must clear the previous preview")
	}
	panel.OnReset()
	if c.themeSelected != 4 || c.themeFilters != (themeFilterState{}) || c.themeSearchEditor.State().Text != "  PAPER " {
		t.Fatal("reset must clear the filters but preserve search")
	}
	choose("type", "Auto")
	_ = c.setThemeSearchValue("")
	if c.themeSelected != 2 {
		t.Fatal("Auto filter did not select the Auto theme")
	}
	choose("type", "Dynamic")
	if !c.onThemeSettingsKey(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true}) || c.themeFilterOpen {
		t.Fatal("Escape did not dismiss the filter panel")
	}
	c.SetThemeSearchFocused(true)
	if !c.onThemeSearchKey(woxui.KeyEvent{Key: woxui.KeyArrowUp, Down: true}) || c.themeSelected != 3 {
		t.Fatal("up did not wrap across the section heading")
	}
	if !c.onThemeSearchKey(woxui.KeyEvent{Key: woxui.KeyArrowDown, Down: true}) || c.themeSelected != 1 {
		t.Fatal("down did not skip hidden rows")
	}
	_ = c.setThemeSearchValue("river")
	c.locateCurrentTheme()
	if c.themeSelected != 0 || c.themeFilters != (themeFilterState{}) || c.themeSearchEditor.State().Text != "" {
		t.Fatal("locate should reveal the applied theme even when excluded")
	}
}

// Installation can remove the selected store row without changing the search text.
func TestThemeStoreFilterRefresh(t *testing.T) {
	c := newThemeCatalogTestController(t)
	c.deps, _ = newThemeControllerDeps()
	c.settings.open, c.settings.tab = true, "theme"
	c.resetThemeCatalog("store")
	service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogStore: {
			{Manifest: common.StoreThemeManifest{Id: "a", Name: "A"}},
			{Manifest: common.StoreThemeManifest{Id: "b", Name: "B", ImageTheme: true}},
			{Manifest: common.StoreThemeManifest{Id: "c", Name: "C"}},
		},
	}}
	load := func() {
		t.Helper()
		if err := c.ReloadThemes(t.Context(), service, "session", "store", "a", ""); err != nil {
			t.Fatal(err)
		}
	}
	load()
	fields := c.themeFilterItems(c.Snapshot())
	if len(fields) != 2 || fields[1].key != "install" || len(fields[0].choices) != 4 {
		t.Fatal("store must offer theme type and install status")
	}
	c.applyThemeFilters(themeFilterState{kind: themeFilterStandard, install: themeFilterUninstalled})
	if c.themeSelected != 0 {
		t.Fatal("visible preview changed")
	}
	service.themes[contract.ThemeCatalogStore][0].Theme.IsInstalled = true
	load()
	if c.themeSelected != 2 {
		t.Fatal("installed theme should leave the uninstalled view after reload")
	}
	c.setThemeFilter(themeFieldInstall, themeFilterInstalled)
	if c.themeSelected != 0 {
		t.Fatal("installed filter should find the newly installed theme")
	}
	c.resetThemeCatalog("installed")
	if c.themeFilters != (themeFilterState{}) || c.themeFilterOpen {
		t.Fatal("store filters leaked into installed themes")
	}
}

// Theme catalog search should match author, descriptions, English metadata, ID and optional pinyin.
func TestThemeSearchMatchesCatalogMetadataAndPinYin(t *testing.T) {
	c := newThemeCatalogTestController(t)
	c.settings.open, c.settings.tab = true, "theme"
	c.updateSettingsText = func(bool) {}
	c.SetThemesMode("installed")
	c.SetThemes([]themeSettingsTheme{
		{
			ID:            "aurora-night",
			Name:          "极光之夜",
			NameEn:        "Aurora Night",
			Author:        "Alex Mercer",
			Description:   "柔和的深色渐变主题",
			DescriptionEn: "Soft dark gradient theme",
		},
		{
			ID:            "paper-day",
			Name:          "纸墨",
			NameEn:        "Paper Ink",
			Author:        "Sam Rivera",
			Description:   "明亮简洁的阅读主题",
			DescriptionEn: "Bright minimal reading theme",
		},
	})
	snapshot := func() settingsSnapshot {
		return settingsSnapshot{
			general: generalSettingsSnapshot{Data: c.generalSettings().Data()},
			theme:   c.Snapshot(),
			palette: settingsPalette(),
		}
	}

	cases := []struct {
		name      string
		query     string
		usePinYin bool
		wantID    string
	}{
		{name: "author exact", query: "Alex Mercer", wantID: "aurora-night"},
		{name: "author fuzzy", query: "alx mrc", wantID: "aurora-night"},
		{name: "author case insensitive", query: "rivera", wantID: "paper-day"},
		{name: "id", query: "aurora-night", wantID: "aurora-night"},
		{name: "localized name", query: "极光", wantID: "aurora-night"},
		{name: "english name", query: "Paper Ink", wantID: "paper-day"},
		{name: "localized description", query: "渐变", wantID: "aurora-night"},
		{name: "english description", query: "reading", wantID: "paper-day"},
		{name: "pinyin enabled", query: "jiguang", usePinYin: true, wantID: "aurora-night"},
		{name: "pinyin disabled", query: "jiguang", usePinYin: false, wantID: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c.generalSettings().Update(func(d *settingsData) { d.UsePinYin = tc.usePinYin })
			_ = c.setThemeSearchValue(tc.query)
			props := c.themeCatalogProps(snapshot(), 920, 700, 1)
			if tc.wantID == "" {
				if len(props.Items) != 0 || props.Detail != nil || c.themeSelected != -1 {
					t.Fatalf("query %q matched %d items (selected=%d), want none", tc.query, len(props.Items), c.themeSelected)
				}
				return
			}
			if len(props.Items) != 1 || props.Items[0].ID != tc.wantID || props.Detail == nil || props.Detail.ID != tc.wantID {
				t.Fatalf("query %q items=%v detail=%v, want %q", tc.query, props.Items, props.Detail, tc.wantID)
			}
			if props.UsePinYin != tc.usePinYin {
				t.Fatalf("UsePinYin prop = %v, want %v", props.UsePinYin, tc.usePinYin)
			}
		})
	}
}

// loadThemeCatalog must preserve English name and description for both store and installed entries.
func TestLoadThemeCatalogPopulatesEnglishSearchFields(t *testing.T) {
	translations := map[string]map[string]string{
		"en_US": {"sample_name": "Starlight", "sample_desc": "Cool twilight palette"},
		"zh_CN": {"sample_name": "星光", "sample_desc": "清凉暮色配色"},
	}
	service := &themeFakeService{themes: map[contract.ThemeCatalog][]contract.ThemeCatalogItem{
		contract.ThemeCatalogStore: {{
			Manifest: common.StoreThemeManifest{
				Id: "store-starlight", Name: "i18n:sample_name", Description: "i18n:sample_desc",
				Author: "Demo Author", I18n: translations,
			},
		}},
		contract.ThemeCatalogInstalled: {{
			Theme: common.Theme{
				ThemeId: "installed-starlight", ThemeName: "i18n:sample_name", Description: "i18n:sample_desc",
				ThemeAuthor: "Demo Author", I18n: translations,
			},
		}},
	}}
	for _, tc := range []struct {
		catalog contract.ThemeCatalog
		id      string
	}{
		{catalog: contract.ThemeCatalogStore, id: "store-starlight"},
		{catalog: contract.ThemeCatalogInstalled, id: "installed-starlight"},
	} {
		themes, err := loadThemeCatalog(t.Context(), service, "session", tc.catalog)
		if err != nil {
			t.Fatalf("%s load failed: %v", tc.catalog, err)
		}
		if len(themes) != 1 || themes[0].ID != tc.id {
			t.Fatalf("%s themes = %+v", tc.catalog, themes)
		}
		if themes[0].NameEn != "Starlight" || themes[0].DescriptionEn != "Cool twilight palette" {
			t.Fatalf("%s English fields = (%q, %q), want (Starlight, Cool twilight palette)", tc.catalog, themes[0].NameEn, themes[0].DescriptionEn)
		}
	}
}
