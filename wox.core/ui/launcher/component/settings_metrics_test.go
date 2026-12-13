package component

import "testing"

func TestSettingsDefaultWindowFitsPluginDetails(t *testing.T) {
	if SettingsWindowWidth != 1200 || SettingsWindowHeight != 760 {
		t.Fatalf("settings window = %.0fx%.0f, want 1200x760", SettingsWindowWidth, SettingsWindowHeight)
	}
	if SettingsRailMaxWidth != 244 || SettingsPageFormMaxWidth != 700 {
		t.Fatalf("settings chrome = rail %.0f form %.0f, want 244/700", SettingsRailMaxWidth, SettingsPageFormMaxWidth)
	}
	rail := SettingsRailWidth(SettingsWindowWidth)
	page := SettingsWindowWidth - rail
	if rail != SettingsRailMaxWidth {
		t.Fatalf("default rail = %.0f, want %.0f", rail, SettingsRailMaxWidth)
	}
	if page < SettingsPageFrameWidth() || page-SettingsPageHorizontalInset*2 < SettingsPageFormMaxWidth {
		t.Fatalf("default page = %.0f, want a filled %.0f form column", page, SettingsPageFormMaxWidth)
	}
	catalogInner := page - 40
	catalogList := SettingsCatalogListWidth(catalogInner)
	catalogDetail := catalogInner - catalogList - SettingsCatalogDividerGutter
	if catalogList != 320 || catalogDetail != 575 {
		t.Fatalf("default catalog split = list %.0f detail %.0f, want 320/575", catalogList, catalogDetail)
	}
}

func TestSettingsCatalogListWidthMatchesPluginCatalog(t *testing.T) {
	if SettingsCatalogListMinWidth != 220 || SettingsCatalogListMaxWidth != 320 || SettingsCatalogDividerGutter != 21 {
		t.Fatalf("catalog column = min %.0f max %.0f gutter %.0f, want 220/320/21", SettingsCatalogListMinWidth, SettingsCatalogListMaxWidth, SettingsCatalogDividerGutter)
	}
	if got := SettingsCatalogListWidth(1000); got != 320 {
		t.Fatalf("wide catalog list = %.0f, want the 320 maximum", got)
	}
	if got := SettingsCatalogListWidth(600); got != 220 {
		t.Fatalf("narrow catalog list = %.0f, want the 220 minimum", got)
	}
	if got := SettingsCatalogListWidth(800); got != 280 {
		t.Fatalf("mid catalog list = %.0f, want 35 percent of 800", got)
	}
}

func TestSettingsRailWidthStaysOnWholeUnits(t *testing.T) {
	for _, width := range []float32{900, 1000, 1200} {
		rail := SettingsRailWidth(width)
		if rail != float32(int(rail)) || rail < SettingsRailMinWidth || rail > SettingsRailMaxWidth {
			t.Fatalf("rail at %.0f = %v, want a whole unit between %.0f and %.0f", width, rail, SettingsRailMinWidth, SettingsRailMaxWidth)
		}
	}
}
