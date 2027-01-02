package ui

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"wox/common"
	"wox/util"
)

const testThemeJSON = `{"SchemaVersion":2,"ThemeId":"theme-watch-new","ThemeName":"Watch New","BaseBackgroundColor":"#FCEEE0","BaseTextColor":"#2A241C","BaseAccentColor":"#81C7C7"}`

func TestShouldIgnoreThemeWatchName(t *testing.T) {
	if !shouldIgnoreThemeWatchName(".hidden.json") || !shouldIgnoreThemeWatchName("theme.json~") || !shouldIgnoreThemeWatchName("theme.json.tmp") || !shouldIgnoreThemeWatchName("readme.txt") {
		t.Fatal("temp and non-json names should be ignored")
	}
	if shouldIgnoreThemeWatchName("8f8591d8-28fd-476f-aae8-7c7099641777.json") {
		t.Fatal("user theme json should be watched")
	}
}

func TestUpsertUserThemeFromFileAddsNewTheme(t *testing.T) {
	manager := &Manager{themes: util.NewHashMap[string, common.Theme]()}
	path := filepath.Join(t.TempDir(), "theme-watch-new.json")
	if err := os.WriteFile(path, []byte(testThemeJSON), 0644); err != nil {
		t.Fatal(err)
	}
	theme, err := manager.upsertUserThemeFromFile(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if theme.ThemeId != "theme-watch-new" || !theme.IsInstalled || theme.IsSystem {
		t.Fatalf("loaded %+v", theme)
	}
	stored, ok := manager.themes.Load("theme-watch-new")
	if !ok || stored.ThemeName != "Watch New" {
		t.Fatal("new theme was not stored")
	}
}

func TestUpsertUserThemeFromFileUpdatesExisting(t *testing.T) {
	manager := &Manager{themes: util.NewHashMap[string, common.Theme]()}
	path := filepath.Join(t.TempDir(), "theme-watch-new.json")
	if err := os.WriteFile(path, []byte(testThemeJSON), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.upsertUserThemeFromFile(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	updated := `{"SchemaVersion":2,"ThemeId":"theme-watch-new","ThemeName":"Watch Updated","BaseBackgroundColor":"#FCEEE0","BaseTextColor":"#2A241C","BaseAccentColor":"#81C7C7"}`
	if err := os.WriteFile(path, []byte(updated), 0644); err != nil {
		t.Fatal(err)
	}
	theme, err := manager.upsertUserThemeFromFile(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if theme.ThemeName != "Watch Updated" {
		t.Fatalf("name=%s", theme.ThemeName)
	}
}

func TestUpsertUserThemeFromFileSkipsSystemTheme(t *testing.T) {
	manager := &Manager{
		themes:         util.NewHashMap[string, common.Theme](),
		systemThemeIds: []string{"theme-watch-new"},
	}
	manager.themes.Store("theme-watch-new", common.Theme{ThemeId: "theme-watch-new", ThemeName: "System", IsSystem: true})
	path := filepath.Join(t.TempDir(), "theme-watch-new.json")
	if err := os.WriteFile(path, []byte(testThemeJSON), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.upsertUserThemeFromFile(context.Background(), path); err == nil {
		t.Fatal("system theme overwrite should fail")
	}
	stored, _ := manager.themes.Load("theme-watch-new")
	if stored.ThemeName != "System" {
		t.Fatalf("system theme was replaced with %s", stored.ThemeName)
	}
}

func TestRemoveUserThemeByPath(t *testing.T) {
	manager := &Manager{themes: util.NewHashMap[string, common.Theme]()}
	path := filepath.Join(t.TempDir(), "theme-watch-new.json")
	if err := os.WriteFile(path, []byte(testThemeJSON), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.upsertUserThemeFromFile(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	removedID, ok := manager.removeUserThemeByPath(path)
	if !ok || removedID != "theme-watch-new" {
		t.Fatalf("removed=%s ok=%v", removedID, ok)
	}
	if _, exists := manager.themes.Load("theme-watch-new"); exists {
		t.Fatal("theme remained after file removal")
	}
}

func TestIgnoreThemeWatchExpires(t *testing.T) {
	manager := &Manager{}
	path := filepath.Join(t.TempDir(), "theme.json")
	manager.IgnoreThemeWatch(path)
	if !manager.isThemeWatchIgnored(path) {
		t.Fatal("managed write should ignore watch events")
	}
	manager.themeWatchIgnored.Store(themeWatchKey(path), time.Now().Add(-time.Millisecond).UnixMilli())
	if manager.isThemeWatchIgnored(path) {
		t.Fatal("expired ignore window should not suppress reload")
	}
}

func TestGetAllThemesCachesAndInvalidates(t *testing.T) {
	manager := &Manager{
		themes:         util.NewHashMap[string, common.Theme](),
		resolvedThemes: util.NewHashMap[string, resolvedThemeCacheEntry](),
		themePaths:     util.NewHashMap[string, string](),
	}
	parsed, err := manager.parseTheme(testThemeJSON)
	if err != nil {
		t.Fatal(err)
	}
	manager.StoreTheme(parsed)

	themes := manager.GetAllThemes(context.Background())
	if len(themes) != 1 || themes[0].ThemeName != "Watch New" {
		t.Fatalf("unexpected themes: %+v", themes)
	}
	if _, ok := manager.resolvedThemes.Load(parsed.ThemeId); !ok {
		t.Fatal("expected GetAllThemes to cache resolved theme")
	}

	updatedJSON := `{"SchemaVersion":2,"ThemeId":"theme-watch-new","ThemeName":"Watch Updated","BaseBackgroundColor":"#FCEEE0","BaseTextColor":"#2A241C","BaseAccentColor":"#81C7C7"}`
	updated, err := manager.parseTheme(updatedJSON)
	if err != nil {
		t.Fatal(err)
	}
	revision := manager.themeRevision.Load()
	manager.StoreTheme(updated)
	if manager.themeRevision.Load() == revision {
		t.Fatal("updating an installed theme should invalidate Settings previews")
	}
	if _, ok := manager.resolvedThemes.Load(parsed.ThemeId); ok {
		t.Fatal("expected StoreTheme to invalidate resolved theme cache")
	}

	// Finish an old read after the file was replaced. It cannot publish
	// the earlier document for the next hotkey press or settings preview.
	manager.resolvedCatalogTheme(context.Background(), parsed, revision, "linux", "", nil)
	if _, ok := manager.resolvedThemes.Load(parsed.ThemeId); ok {
		t.Fatal("a stale resolver repopulated the cache")
	}
	if layout := manager.selectedTheme(context.Background(), parsed.ThemeId, false); layout.ThemeName != "Watch Updated" {
		t.Fatal("window positioning used the stale document")
	}
	themes = manager.GetAllThemes(context.Background())
	if len(themes) != 1 || themes[0].ThemeName != "Watch Updated" {
		t.Fatalf("unexpected updated themes: %+v", themes)
	}

	revision = manager.themeRevision.Load()
	manager.RemoveTheme(context.Background(), updated)
	if manager.themeRevision.Load() == revision {
		t.Fatal("removing a theme should invalidate the installed list")
	}
	if _, ok := manager.resolvedThemes.Load(parsed.ThemeId); ok {
		t.Fatal("expected RemoveTheme to invalidate resolved theme cache")
	}
}

// Auto appearance must not reuse the previous concrete theme's padding
// just because the user's selected ID stayed the same.
func TestThemeLayoutTracksAppearance(t *testing.T) {
	manager := &Manager{}
	manager.ensureThemeWatchMaps()
	light, err := manager.parseTheme(testThemeJSON)
	if err != nil {
		t.Fatal(err)
	}
	dark, err := manager.parseTheme(`{"SchemaVersion":2,"ThemeId":"layout-dark","ThemeName":"Dark","BaseBackgroundColor":"#000000","BaseTextColor":"#FFFFFF","BaseAccentColor":"#81C7C7","AppPaddingTop":3,"macos":{"AppPaddingTop":17},"windows":{"AppPaddingTop":17},"linux":{"AppPaddingTop":17}}`)
	if err != nil {
		t.Fatal(err)
	}
	manager.StoreTheme(light)
	manager.StoreTheme(dark)
	auto := common.Theme{ThemeId: "layout-auto", IsAutoAppearance: true, LightThemeId: light.ThemeId, DarkThemeId: dark.ThemeId}
	manager.StoreTheme(auto)
	for _, useDark := range []bool{false, true, false} {
		manager.isSystemDark = useDark
		expected := light.AppPaddingTop
		if useDark {
			expected = 17
		}
		got := manager.selectedTheme(context.Background(), auto.ThemeId, false)
		if got.AppPaddingTop != expected || got.ThemeId != auto.ThemeId || !got.IsAutoAppearance {
			t.Fatalf("dark=%v: automatic layout %q has padding %d, want %d", useDark, got.ThemeId, got.AppPaddingTop, expected)
		}
	}
}

// Listing and switching themes must not pin every authored drawing.
func TestFileThemeCatalogLoadsOnlySelectedDocument(t *testing.T) {
	ctx := context.Background()
	manager := &Manager{}
	path := filepath.Join(t.TempDir(), "custom-name.json")
	const document = `{"SchemaVersion":3,"ThemeId":"drawing","ThemeName":"Drawing","Base":{"BackgroundColor":"#222222","TextColor":"#eeeeee","AccentColor":"#112233"},"Surfaces":{"App":{"WoxView":{"Background":{"View":{"version":1,"root":{"type":"view"}}}}}}}`
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(document)
	full, err := manager.upsertUserThemeFromFile(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	summary := manager.GetAllThemes(ctx)[0]
	if !summary.IsCatalogSummary() || !summary.IsDynamic() || summary.V3 != nil || summary.Surfaces != nil || !reflect.DeepEqual(summary.ResolvedColors(), full.ResolvedColors()) {
		t.Fatal("catalog must keep colors and classification only")
	}
	if manager.selectedFileTheme.Load() != nil {
		t.Fatal("listing loaded a document")
	}
	first := manager.selectedTheme(ctx, "drawing", false)
	if first.V3 == nil || !first.IsDynamic() || manager.selectedTheme(ctx, "drawing", true).V3 != first.V3 {
		t.Fatal("selection did not reuse the drawing")
	}
	if _, ok := manager.resolvedThemes.Load("drawing"); ok {
		t.Fatal("drawing entered unbounded cache")
	}
	write(strings.Replace(document, "Drawing", "Changed", 1))
	if _, err = manager.upsertUserThemeFromFile(ctx, path); err != nil {
		t.Fatal(err)
	}
	if next := manager.selectedTheme(ctx, "drawing", true); next.ThemeName != "Changed" || next.V3 == first.V3 {
		t.Fatal("selection used stale document")
	}
	write(testThemeJSON)
	if manager.GetThemeById("drawing").ThemeId != "" {
		t.Fatal("accepted a different document before file watcher ran")
	}
	manager.removeUserThemeByPath(path)
	if manager.selectedFileTheme.Load() != nil || len(manager.GetAllThemes(ctx)) != 0 {
		t.Fatal("removal kept the document")
	}
}
