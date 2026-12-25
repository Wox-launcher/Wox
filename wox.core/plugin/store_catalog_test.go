package plugin

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"wox/common/widget"
)

func TestSelectCurrentOSManifestsKeepsOnlyThisMachine(t *testing.T) {
	manifests := []StorePluginManifest{
		{Id: "win", SupportedOS: []string{"Windows"}},
		{Id: "mac", SupportedOS: []string{"Darwin"}},
		{Id: "mac-alias", SupportedOS: []string{"Macos"}},
		{Id: "linux", SupportedOS: []string{"Linux"}},
		{Id: "all", SupportedOS: []string{"Windows", "Darwin", "Linux"}},
	}
	var ids []string
	for _, manifest := range selectCurrentOSManifests(manifests) {
		ids = append(ids, manifest.Id)
	}
	want := []string{"mac", "mac-alias", "all"}
	if runtime.GOOS == "windows" {
		want = []string{"win", "all"}
	} else if runtime.GOOS == "linux" {
		want = []string{"linux", "all"}
	}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("ids = %#v, want %#v", ids, want)
	}
}

func TestPluginOSValidationAcceptsMacOSAlias(t *testing.T) {
	if !IsAllSupportedOS([]string{"Windows", "Linux", "Macos"}) {
		t.Fatal("Macos should be valid alongside the other platforms")
	}
	if IsAllSupportedOS([]string{"macOS", "unknown"}) {
		t.Fatal("an unknown platform should still invalidate the list")
	}
}

func TestPluginStorePresentation(t *testing.T) {
	label, icon := PluginStorePresentation("")
	if label != "i18n:ui_plugin_store_wox" || icon.IsEmpty() {
		t.Fatalf("official presentation = %q empty=%v", label, icon.IsEmpty())
	}
	label, icon = PluginStorePresentation("acme")
	if label != "Acme Store" || icon.IsEmpty() {
		t.Fatalf("unknown presentation = %q empty=%v", label, icon.IsEmpty())
	}
}

func TestPluginStoreStatisticsChangeSignature(t *testing.T) {
	store := &Store{}
	zero, one := 0, 1
	base := []StorePluginManifest{{Id: "a", Version: "1"}}
	withZero := []StorePluginManifest{{Id: "a", Version: "1", StarCount: &zero}}
	withOne := []StorePluginManifest{{Id: "a", Version: "1", StarCount: &one}}
	withDownloads := []StorePluginManifest{{Id: "a", Version: "1", DownloadCount: &zero}}
	if store.buildManifestSignature(base) == store.buildManifestSignature(withZero) || store.buildManifestSignature(withZero) == store.buildManifestSignature(withOne) || store.buildManifestSignature(base) == store.buildManifestSignature(withDownloads) {
		t.Fatal("statistics changes must refresh the store catalog")
	}
}

func TestPluginStoreUpdatedDateChangesSignature(t *testing.T) {
	store := &Store{}
	before := []StorePluginManifest{{Id: "a", Version: "1", DateUpdated: "2025-01-01 00:00:00"}}
	after := []StorePluginManifest{{Id: "a", Version: "1", DateUpdated: "2026-01-01 00:00:00"}}
	if store.buildManifestSignature(before) == store.buildManifestSignature(after) {
		t.Fatal("updated date changes must refresh the store catalog")
	}
}

func TestPluginStoreIconChangesSignature(t *testing.T) {
	store := &Store{}
	entry := []StorePluginManifest{{Id: "a", Version: "1", IconUrl: "https://example.com/old.svg"}}
	before := store.buildManifestSignature(entry)
	entry[0].IconUrl = "https://example.com/new.svg"
	if store.buildManifestSignature(entry) == before {
		t.Fatal("changing only the icon must refresh the store catalog")
	}
}

// Reordering aliases changes the primary keyword displayed in onboarding.
func TestPluginStoreKeywordOrderChangesSignature(t *testing.T) {
	store := &Store{}
	entry := []StorePluginManifest{{Id: "a", TriggerKeywords: []string{"unsplash", "wallpaper"}}}
	before := store.buildManifestSignature(entry)
	entry[0].TriggerKeywords = []string{"wallpaper", "unsplash"}
	if store.buildManifestSignature(entry) == before {
		t.Fatal("changing the primary keyword must refresh the store catalog")
	}
}

func TestPluginStoreWidgetsChangeSignature(t *testing.T) {
	store := &Store{}
	without := []StorePluginManifest{{Id: "a", Version: "1"}}
	withWidget := []StorePluginManifest{{Id: "a", Version: "1", Widgets: []StorePluginWidget{{Id: "clock", Name: "Clock", Template: widget.Timer}}}}
	withListTemplate := []StorePluginManifest{{Id: "a", Version: "1", Widgets: []StorePluginWidget{{Id: "clock", Name: "Clock", Template: widget.List}}}}
	if store.buildManifestSignature(without) == store.buildManifestSignature(withWidget) {
		t.Fatal("widget changes must refresh the store catalog")
	}
	if store.buildManifestSignature(withWidget) == store.buildManifestSignature(withListTemplate) {
		t.Fatal("widget template changes must refresh the store catalog")
	}
}

func TestStorePluginManifestWidgetDeclarationsFiltersOSAndTranslates(t *testing.T) {
	otherOS := "Windows"
	if IsAnySupportedInCurrentOS([]string{otherOS}) {
		otherOS = "Linux"
	}
	manifest := StorePluginManifest{
		Id: "demo",
		Widgets: []StorePluginWidget{
			{Id: "clock", Name: "i18n:widget_clock", Description: "i18n:widget_clock_desc", Template: widget.Timer},
			{Id: "other", Name: "Other OS Widget", SupportedOS: []string{otherOS}},
		},
		I18n: map[string]map[string]string{
			"en_US": {
				"widget_clock":      "World Clock",
				"widget_clock_desc": "Show multiple time zones",
			},
		},
	}
	got := manifest.WidgetDeclarations(t.Context())
	if len(got) != 1 || got[0].Id != "clock" || got[0].Template != widget.Timer || string(got[0].Name) != "World Clock" || string(got[0].Description) != "Show multiple time zones" {
		t.Fatalf("WidgetDeclarations = %+v, want localized current-OS widget", got)
	}
}

func TestResolveStorePluginManifestUsesCatalogCache(t *testing.T) {
	store := &Store{
		allCatalogManifests: []StorePluginManifest{
			{Id: "cached-plugin", Version: "1.2.3", Store: OfficialPluginStoreID},
		},
		allCatalogFetchedAt: time.Now(),
	}
	manifest, ok, err := store.ResolveStorePluginManifest(t.Context(), "cached-plugin")
	if err != nil || !ok || manifest.Version != "1.2.3" {
		t.Fatalf("cached lookup = (%+v, %v, %v), want cached-plugin 1.2.3", manifest, ok, err)
	}
	missing, ok, err := store.ResolveStorePluginManifest(t.Context(), "not-in-store")
	if err != nil || ok || missing.Id != "" {
		t.Fatalf("missing cached lookup = (%+v, %v, %v), want (zero, false, nil)", missing, ok, err)
	}
}
