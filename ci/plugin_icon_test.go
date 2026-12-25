package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const iconTestID = "A7F3B2C1-9D4E-4F6A-8B2C-1E5D9A3F7B24"
const iconTestSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48"><defs><linearGradient id="bg"><stop stop-color="#fff"/></linearGradient></defs><rect width="48" height="48" rx="11" fill="url(#bg)"/></svg>`

func TestReadPluginArtwork(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range map[string]string{"plugin.json": `{"Icon":"relative:images/app.svg"}`, "images/app.svg": iconTestSVG} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = fmt.Fprintln(w, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	hdr, _ := json.Marshal(map[string]string{"Icon": "svg:" + iconTestSVG})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plugin.wox":
			w.Write(buf.Bytes())
		case "/plugin.py":
			fmt.Fprintln(w, "#", string(hdr))
		case "/plugin.js":
			fmt.Fprintln(w, "//", string(hdr))
		}
	}))
	defer server.Close()
	for _, file := range []string{"plugin.wox", "plugin.py", "plugin.js"} {
		meta, err := getLatestPluginMetadata(server.URL + "/" + file)
		if err != nil || meta.iconSVG != iconTestSVG {
			t.Fatalf("%s: %s %v", file, meta.iconSVG, err)
		}
	}
}

func TestCatalogIconUpdate(t *testing.T) {
	dir := t.TempDir()
	entry := storePluginManifest{Id: iconTestID, Version: "1.0.0", MinWoxVersion: "2.0.0", IconEmoji: "⏱", DateUpdated: "old"}
	data, _ := json.Marshal([]storePluginManifest{entry})
	meta := storePluginManifest{Id: iconTestID, Version: "1.0.0", MinWoxVersion: "2.0.0", iconSVG: iconTestSVG}
	load := func(string) (storePluginManifest, error) { return meta, nil }
	updated, err := updatePluginStore(dir, data, load, nil)
	if err != nil {
		t.Fatal(err)
	}
	var items []storePluginManifest
	if err = json.Unmarshal(updated, &items); err != nil {
		t.Fatal(err)
	}
	iconPath := strings.ToLower(iconTestID) + ".svg"
	url := items[0].IconUrl
	if !strings.HasPrefix(url, catalogIconRoot+iconPath+"?v=") || bytes.Contains(updated, []byte("IconEmoji")) || items[0].DateUpdated != "old" {
		t.Fatalf("unexpected catalog %s", updated)
	}
	same, err := updatePluginStore(dir, updated, load, nil)
	if err != nil || !bytes.Equal(updated, same) {
		t.Fatalf("non-idempotent update: %s %v", same, err)
	}
	meta.iconSVG = strings.ReplaceAll(iconTestSVG, "#fff", "#abc")
	changed, err := updatePluginStore(dir, same, load, nil)
	if err != nil || bytes.Contains(changed, []byte(url)) {
		t.Fatalf("stale URL: %s %v", changed, err)
	}
	saved, err := os.ReadFile(filepath.Join(dir, iconPath))
	if err != nil || string(saved) != meta.iconSVG+"\n" {
		t.Fatalf("wrong file: %s %v", saved, err)
	}
}

func TestCatalogIconSkipsUntrustedOrUnrelatedArtwork(t *testing.T) {
	entry := storePluginManifest{Id: iconTestID}
	for _, bad := range []string{`<script/>`, `<foreignObject/>`, `<path onclick="alert(1)"/>`, `<image href="https://example.com/"/>`, `<path style="fill:red"/>`, `<path fill="url(https://example.com)"/>`, `<path xmlns="other"/>`, `</svg><svg>`, `<path>`, `<?xml-stylesheet href="bad"?>`, `<!DOCTYPE svg>`} {
		if entry.catalogIcon(strings.Replace(iconTestSVG, "</svg>", bad+"</svg>", 1)) != "" {
			t.Errorf("accepted %s", bad)
		}
	}
	oversize, _ := json.Marshal("svg:" + strings.Repeat("x", maxCatalogSVG+1))
	if artifactSVG(oversize, nil) != "" {
		t.Error("accepted oversized icon")
	}
	if (storePluginManifest{Id: "../escape"}).catalogIcon(iconTestSVG) != "" {
		t.Error("unsafe filename")
	}
	entry.IconUrl = "https://example.org/custom.svg"
	if entry.catalogIcon(iconTestSVG) != "" {
		t.Error("replaced custom URL")
	}
}

func TestCatalogIconChecksReleaseBeforeWriting(t *testing.T) {
	entry := storePluginManifest{Id: iconTestID, Version: "1.0.0", MinWoxVersion: "2.0.0", DownloadUrl: "latest"}
	data, _ := json.Marshal([]storePluginManifest{entry})
	for _, v := range []string{"0.9.0", "1.1.0"} {
		dir := t.TempDir()
		load := func(url string) (storePluginManifest, error) {
			m := entry
			m.Version = v
			m.iconSVG = iconTestSVG
			if url == "pinned" {
				m.iconSVG = strings.ReplaceAll(iconTestSVG, "#fff", "#888")
			}
			return m, nil
		}
		release := func(string) (*pluginRelease, error) {
			return &pluginRelease{DownloadURL: "pinned", PublishedAt: time.Now()}, nil
		}
		updated, err := updatePluginStore(dir, data, load, release)
		files, readErr := os.ReadDir(dir)
		if err != nil || readErr != nil || !bytes.Equal(data, updated) || len(files) != 0 {
			t.Fatalf("wrote unverified icon %s: %s %v", v, updated, err)
		}
	}
}
