package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// Old entries get a badge without a fake version bump. Repeat scans should
// reuse the recorded package flag and leave unrelated catalog fields alone.
func TestThemeCatalogArtwork(t *testing.T) {
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	doc, err := z.Create("theme.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Write([]byte(`{"linux":{"variants":{"kde":{"backgroundBlur":{"Surfaces":{"Preview":{"WoxView":{"Foreground":{}}}}}}}}}`)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	var downloads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/scene.json":
			w.Write([]byte(`{"Version":"1.0.0","Surfaces":{"App":{"WoxView":{"OuterDecoration":{"Insets":{"Top":24}}}}}}`))
		case "/plain.json":
			w.Write([]byte(`{"Version":"1.0.1","Description":"WoxView","Surfaces":{"App":{"WoxView":null}}}`))
		case "/releases/latest":
			w.Write([]byte(`<div class="breadcrumb-item-selected"><a class="Link">v1.0.0</a></div>`))
		case "/mixed.wox-theme":
			downloads.Add(1)
			w.Write(archive.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "ci"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "ci"))
	catalog := filepath.Join(dir, "store-theme.json")
	data := `[
		{"Version":"1.0.0","DownloadUrl":"` + server.URL + `/scene.json","DateUpdated":"original"},
		{"Version":"1.0.0","DownloadUrl":"` + server.URL + `/plain.json","DynamicTheme":true},
		{"Version":"1.0.0","DownloadUrl":"` + server.URL + `/mixed.wox-theme?download=1","Website":"` + server.URL + `","ImageTheme":true}
	]`
	if err := os.WriteFile(catalog, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := checkThemeNewVersion(); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(catalog)
	if err != nil {
		t.Fatal(err)
	}
	var got []struct {
		Version, DateUpdated     string
		DynamicTheme, ImageTheme bool
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || !got[0].DynamicTheme || got[0].DateUpdated != "original" ||
		got[1].DynamicTheme || got[1].Version != "1.0.1" ||
		!got[2].ImageTheme || !got[2].DynamicTheme || downloads.Load() != 1 {
		t.Fatalf("unexpected catalog %s, package downloads %d", raw, downloads.Load())
	}
}

func TestThemeLogNameUsesEnglishTranslation(t *testing.T) {
	theme := storeThemeManifest{
		Id:   "807b4689-606f-4e92-8eac-35e58c5d4f87",
		Name: "i18n:theme_name",
		I18n: map[string]map[string]string{
			"en_US": {"theme_name": "Knit"},
			"zh_CN": {"theme_name": "织"},
		},
	}
	if got := themeLogName(theme); got != "Knit" {
		t.Fatalf("themeLogName() = %q, want Knit", got)
	}
}

func TestThemeLogNameKeepsPlainName(t *testing.T) {
	theme := storeThemeManifest{Id: "saffron", Name: "Saffron"}
	if got := themeLogName(theme); got != "Saffron" {
		t.Fatalf("themeLogName() = %q, want Saffron", got)
	}
}

func TestThemeLogNameFallsBackToId(t *testing.T) {
	theme := storeThemeManifest{Id: "theme-id", Name: "i18n:theme_name"}
	if got := themeLogName(theme); got != "theme-id" {
		t.Fatalf("themeLogName() = %q, want theme-id", got)
	}
}
