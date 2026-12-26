package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Masterminds/semver/v3"
)

var testStableWox = semver.MustParse("2.5.4")

func unchangedRelease(raw string) (*pluginRelease, error) {
	return &pluginRelease{DownloadURL: raw}, nil
}

// TestUpdatePluginStore covers upgrades and compatibility repairs without altering other fields.
func TestUpdatePluginStore(t *testing.T) {
	const original = `[
  {"Id":"test-plugin","Name":"Test","Version":"1.0.0","MinWoxVersion":"2.0.0","DateUpdated":"old","Custom":{"keep":true}}
]`
	for _, tc := range []struct {
		name       string
		metadata   storePluginManifest
		loadErr    error
		wantChange bool
		wantMin    string
	}{
		{name: "upgrade", metadata: storePluginManifest{Id: "test-plugin", Version: "1.1.0", MinWoxVersion: "2.4.5"}, wantChange: true, wantMin: "2.4.5"},
		{name: "repair same version", metadata: storePluginManifest{Id: "test-plugin", Version: "1.0.0", MinWoxVersion: "2.4.5"}, wantChange: true, wantMin: "2.4.5"},
		{name: "legacy default", metadata: storePluginManifest{Id: "test-plugin", Version: "1.1.0"}, wantChange: true, wantMin: "2.0.0"},
		{name: "unchanged", metadata: storePluginManifest{Id: "test-plugin", Version: "v1.0.0", MinWoxVersion: "2.0.0"}},
		{name: "no downgrade", metadata: storePluginManifest{Id: "test-plugin", Version: "0.9.0", MinWoxVersion: "2.4.5"}},
		{name: "invalid minimum", metadata: storePluginManifest{Id: "test-plugin", Version: "1.1.0", MinWoxVersion: "invalid"}},
		{name: "invalid version", metadata: storePluginManifest{Id: "test-plugin", Version: "invalid", MinWoxVersion: "2.4.5"}},
		{name: "wrong plugin", metadata: storePluginManifest{Id: "different", Version: "1.1.0", MinWoxVersion: "2.4.5"}},
		{name: "download failure", loadErr: fmt.Errorf("download failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updated, _, err := updatePluginStore(nil, []byte(original), testStableWox, func(string) (storePluginManifest, error) {
				return tc.metadata, tc.loadErr
			}, unchangedRelease)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.wantChange {
				if string(updated) != original {
					t.Fatalf("unexpected catalog change: %s", updated)
				}
				return
			}
			var plugins []struct {
				storePluginManifest
				Custom map[string]bool
			}
			if err := json.Unmarshal(updated, &plugins); err != nil {
				t.Fatal(err)
			}
			if plugins[0].Version != tc.metadata.Version || plugins[0].MinWoxVersion != tc.wantMin || (plugins[0].DateUpdated == "old") != (tc.name == "repair same version") {
				t.Fatalf("unexpected updated manifest: %+v", plugins[0])
			}
			if !plugins[0].Custom["keep"] || !strings.Contains(string(updated), `"Custom":{"keep":true}`) {
				t.Fatalf("unrelated field was changed: %s", updated)
			}
		})
	}
}

func TestUpdatePluginStoreReleaseDate(t *testing.T) {
	const original = `[{"Id":"test","Version":"1.0.0","MinWoxVersion":"2.0.0","DateUpdated":"2020-01-01 00:00:00","DownloadUrl":"latest"}]`
	metadata := storePluginManifest{Id: "test", Version: "1.1.0", MinWoxVersion: "2.0.0"}
	published := time.Date(2026, 11, 4, 1, 22, 32, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		releaseErr error
		pinned     storePluginManifest
		pinnedErr  error
		wantUpdate bool
	}{
		{name: "release date", pinned: metadata, wantUpdate: true},
		{name: "release lookup failed", releaseErr: fmt.Errorf("offline"), pinned: metadata},
		{name: "wrong artifact", pinned: storePluginManifest{Id: "other", Version: "1.2.0", MinWoxVersion: "2.0.0"}},
		{name: "pinned download failed", pinnedErr: fmt.Errorf("offline")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updated, _, err := updatePluginStore(nil, []byte(original), testStableWox, func(url string) (storePluginManifest, error) {
				if url != "pinned" {
					t.Fatalf("unexpected URL %q", url)
				}
				return tc.pinned, tc.pinnedErr
			}, func(string) (*pluginRelease, error) {
				return &pluginRelease{DownloadURL: "pinned", PublishedAt: published}, tc.releaseErr
			})
			if err != nil {
				t.Fatal(err)
			}
			if !tc.wantUpdate && string(updated) != original {
				t.Fatalf("unexpected update: %s", updated)
			}
			if tc.wantUpdate && (!strings.Contains(string(updated), `"DownloadUrl":"pinned"`) || !strings.Contains(string(updated), `"Version":"1.1.0"`) || !strings.Contains(string(updated), `"DateUpdated":"2026-11-04 01:22:32"`)) {
				t.Fatalf("wrong release update: %s", updated)
			}
		})
	}
}

func TestFetchPluginRelease(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "test-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/releases/latest" {
			t.Errorf("unexpected API path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("GitHub token was not sent")
		}
		fmt.Fprint(w, `{"tag_name":"v1.0","published_at":"2026-11-04T09:22:32+08:00","assets":[{"name":"plugin.wox"}]}`)
	}))
	defer server.Close()
	for _, downloadURL := range []string{
		"https://github.com/owner/repo/releases/latest/download/plugin.wox",
		"https://github.com/owner/repo/releases/download/old-tag/plugin.wox",
	} {
		release, err := fetchPluginRelease(downloadURL, server.URL, server.Client(), nil)
		if err != nil || release == nil || release.DownloadURL != "https://github.com/owner/repo/releases/download/v1.0/plugin.wox" || release.PublishedAt.UTC().Format(time.RFC3339) != "2026-11-04T01:22:32Z" {
			t.Fatalf("release for %q = %+v, %v", downloadURL, release, err)
		}
	}
	if release, err := fetchPluginRelease("https://gist.github.com/owner/123", server.URL, server.Client(), nil); err == nil || release != nil {
		t.Fatalf("non-release URL = %+v, %v", release, err)
	}
	if _, err := fetchPluginRelease("https://github.com/owner/repo/releases/latest/download/missing.wox", server.URL, server.Client(), nil); err == nil {
		t.Fatal("missing asset must fail")
	}
}

func TestFetchPluginReleaseRejectsUnpublishedRelease(t *testing.T) {
	for _, body := range []string{
		`{"tag_name":"v1.0","published_at":null,"assets":[{"name":"plugin.wox"}]}`,
		`{"tag_name":"v1.0","published_at":"2026-11-04T01:22:32Z","draft":true,"assets":[{"name":"plugin.wox"}]}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, body)
		}))
		_, err := fetchPluginRelease("https://github.com/owner/repo/releases/latest/download/plugin.wox", server.URL, server.Client(), nil)
		server.Close()
		if err == nil {
			t.Fatalf("expected an error for %s", body)
		}
	}
}

// TestGetLatestPluginMetadata exercises real downloads of packages and both inline comment formats.
func TestGetLatestPluginMetadata(t *testing.T) {
	const manifest = `{"Id":"test-plugin","Version":"1.2.3-beta.1","MinWoxVersion":"2.4.5"}`
	for _, tc := range []struct {
		name    string
		path    string
		body    []byte
		status  int
		wantErr bool
	}{
		{name: "package", path: "/plugin.wox?download=1", body: pluginTestPackage(t, "plugin.json", manifest)},
		{name: "python", path: "/plugin.py", body: []byte("#!/usr/bin/env python3\r\n# Plugin\r\n# " + manifest + "\r\nprint('hello')")},
		{name: "nodejs long header", path: "/plugin.js", body: []byte(strings.Repeat("// Header\n", 25) + "// " + manifest + "\nconsole.log('hello')")},
		{name: "extensionless gist", path: "/raw/plugin", body: []byte("# " + manifest)},
		{name: "multiline metadata", path: "/plugin.py", body: []byte("# {\n# \"Id\":\"test-plugin\",\n# \"Version\":\"1.2.3-beta.1\",\n# \"MinWoxVersion\":\"2.4.5\",\n# \"Description\":\"contains } and \\\"quotes\\\"\"\n# }\n# trailing notes\nprint('hello')")},
		{name: "missing manifest", path: "/plugin.wox", body: pluginTestPackage(t, "nested/plugin.json", manifest), wantErr: true},
		{name: "invalid zip", path: "/plugin.wox", body: []byte("not a zip"), wantErr: true},
		{name: "invalid manifest", path: "/plugin.wox", body: pluginTestPackage(t, "plugin.json", "{"), wantErr: true},
		{name: "no header", path: "/plugin.py", body: []byte("print('hello')\n# " + manifest), wantErr: true},
		{name: "invalid inline JSON", path: "/plugin.js", body: []byte("// {broken}"), wantErr: true},
		{name: "http failure", path: "/plugin.py", body: []byte("# " + manifest), status: http.StatusNotFound, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.status != 0 {
					w.WriteHeader(tc.status)
				}
				_, _ = w.Write(tc.body)
			}))
			defer server.Close()
			metadata, err := getLatestPluginMetadata(server.URL + tc.path)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", metadata)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if metadata.Id != "test-plugin" || metadata.Version != "1.2.3-beta.1" || metadata.MinWoxVersion != "2.4.5" {
				t.Fatalf("unexpected metadata: %+v", metadata)
			}
		})
	}
}

// pluginTestPackage builds an in-memory plugin archive for download tests.
func pluginTestPackage(t *testing.T, name, content string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestUpdatePluginStorePublishesWasmPermissionsAtSameVersion(t *testing.T) {
	const catalog = `[{"Id":"demo","Runtime":"WASM","Version":"1.0.0","MinWoxVersion":"2.5.2","Custom":true}]`
	metadata := storePluginManifest{
		Id: "demo", Runtime: "WASM", Version: "1.0.0", MinWoxVersion: "2.5.2",
		Permissions: &catalogPermissions{
			Network:               []string{"sound.example"},
			AllowCustomFilesystem: true,
			URLSchemes:            []string{"notebook"},
			WriteExtensions:       []string{".md"},
		},
	}
	load := func(string) (storePluginManifest, error) { return metadata, nil }
	updated, _, err := updatePluginStore(nil, []byte(catalog), testStableWox, load, unchangedRelease)
	if err != nil ||
		!strings.Contains(string(updated), `"sound.example"`) ||
		!strings.Contains(string(updated), `"AllowCustomFilesystem":true`) ||
		!strings.Contains(string(updated), `"notebook"`) ||
		!strings.Contains(string(updated), `"WriteExtensions":[".md"]`) ||
		!strings.Contains(string(updated), `"Custom":true`) {
		t.Fatalf("permission update: %s %v", updated, err)
	}
	again, _, err := updatePluginStore(nil, updated, testStableWox, load, unchangedRelease)
	if err != nil || !bytes.Equal(again, updated) {
		t.Fatalf("repeated update: %s %v", again, err)
	}
}

func TestUpdatePluginStoreSyncsRuntimeTransitions(t *testing.T) {
	const catalog = `[{"Id":"demo","Runtime":"nodejs","Version":"1.0.0","MinWoxVersion":"2.0.0","DownloadUrl":"https://example.com/demo.wox","DateUpdated":"old"}]`
	metadata := storePluginManifest{
		Id: "demo", Runtime: "WASM", Version: "1.1.0", MinWoxVersion: "2.5.2",
		Permissions: &catalogPermissions{Capabilities: []string{"audio"}},
	}
	release := func(string) (*pluginRelease, error) {
		return &pluginRelease{DownloadURL: "pinned", PublishedAt: time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)}, nil
	}
	load := func(string) (storePluginManifest, error) { return metadata, nil }
	updated, _, err := updatePluginStore(nil, []byte(catalog), testStableWox, load, release)
	if err != nil {
		t.Fatal(err)
	}
	var plugins []storePluginManifest
	if err := json.Unmarshal(updated, &plugins); err != nil {
		t.Fatal(err)
	}
	if len(plugins) != 1 || plugins[0].Runtime != "WASM" || plugins[0].Permissions == nil || !slices.Equal(plugins[0].Permissions.Capabilities, []string{"audio"}) {
		t.Fatalf("unexpected runtime transition result: %+v", plugins)
	}
}

func TestUpdatePluginStorePublishesAndRemovesWidgetsAtSameVersion(t *testing.T) {
	const catalog = `[{"Id":"demo","Name":"i18n:plugin_name","Runtime":"WASM","Version":"1.0.0","MinWoxVersion":"2.5.2","I18n":{"en_US":{"plugin_name":"Demo"}},"Custom":true}]`
	metadata := storePluginManifest{
		Id: "demo", Runtime: "WASM", Version: "1.0.0", MinWoxVersion: "2.5.2",
		Widgets: []catalogWidget{
			{Id: "clock", Name: "i18n:widget_clock", Description: "i18n:widget_clock_desc", Template: "List", SupportedOS: []string{"Macos", "windows"}},
			{Id: "", Name: "Invalid"},
		},
		I18n: map[string]map[string]string{
			"en_US": {"widget_clock": "Clock", "widget_clock_desc": "Show time", "unused": "Skip"},
			"zh_CN": {"widget_clock": "时钟", "widget_clock_desc": "显示时间"},
		},
	}
	load := func(string) (storePluginManifest, error) { return metadata, nil }
	updated, _, err := updatePluginStore(nil, []byte(catalog), testStableWox, load, unchangedRelease)
	if err != nil {
		t.Fatal(err)
	}
	var plugins []storePluginManifest
	if err := json.Unmarshal(updated, &plugins); err != nil {
		t.Fatal(err)
	}
	if len(plugins[0].Widgets) != 1 || plugins[0].Widgets[0].Id != "clock" || plugins[0].Widgets[0].Template != "list" || !slices.Equal(plugins[0].Widgets[0].SupportedOS, []string{"Darwin", "Windows"}) {
		t.Fatalf("unexpected widgets: %+v", plugins[0].Widgets)
	}
	if plugins[0].I18n["en_US"]["plugin_name"] != "Demo" || plugins[0].I18n["en_US"]["widget_clock"] != "Clock" || plugins[0].I18n["zh_CN"]["widget_clock"] != "时钟" {
		t.Fatalf("widget i18n was not merged cleanly: %+v", plugins[0].I18n)
	}
	if _, leaked := plugins[0].I18n["en_US"]["unused"]; leaked {
		t.Fatalf("unrelated i18n key leaked into store entry: %+v", plugins[0].I18n)
	}
	if !strings.Contains(string(updated), `"Custom":true`) {
		t.Fatalf("unrelated field was lost: %s", updated)
	}
	again, _, err := updatePluginStore(nil, updated, testStableWox, load, unchangedRelease)
	if err != nil || !bytes.Equal(again, updated) {
		t.Fatalf("repeated widget sync must be idempotent: %s %v", again, err)
	}

	// Changing only Template updates the catalog entry at the same version.
	changedTemplate := metadata
	changedTemplate.Widgets = []catalogWidget{
		{Id: "clock", Name: "i18n:widget_clock", Description: "i18n:widget_clock_desc", Template: "timer", SupportedOS: []string{"Macos", "windows"}},
	}
	templateUpdated, _, err := updatePluginStore(nil, updated, testStableWox, func(string) (storePluginManifest, error) { return changedTemplate, nil }, unchangedRelease)
	if err != nil {
		t.Fatal(err)
	}
	var templatePlugins []storePluginManifest
	if err := json.Unmarshal(templateUpdated, &templatePlugins); err != nil {
		t.Fatal(err)
	}
	if len(templatePlugins[0].Widgets) != 1 || templatePlugins[0].Widgets[0].Template != "timer" {
		t.Fatalf("template update was not synced at same version: %+v", templatePlugins[0].Widgets)
	}

	// Removing widgets deletes the field cleanly at the same version.
	noWidgets := storePluginManifest{Id: "demo", Runtime: "WASM", Version: "1.0.0", MinWoxVersion: "2.5.2"}
	removed, _, err := updatePluginStore(nil, updated, testStableWox, func(string) (storePluginManifest, error) { return noWidgets, nil }, unchangedRelease)
	if err != nil || strings.Contains(string(removed), `"Widgets"`) {
		t.Fatalf("removed widgets should delete field: %s %v", removed, err)
	}
	if strings.Contains(string(removed), "widget_clock") || !strings.Contains(string(removed), `"plugin_name":"Demo"`) {
		t.Fatalf("unexpected translations after widget removal: %s", removed)
	}
}

// Cleanup must also work when an artifact cannot be fetched or declares no translations.
func TestUpdatePluginStorePrunesUnusedTranslations(t *testing.T) {
	const catalog = `[
		{"Name":"i18n:title","Description":"i18n:desc","Widgets":[{"Name":"i18n:w.title","Description":"i18n:w.desc"}],
		 "I18n":{"en_US":{"title":"A","desc":"B","w.title":"C","w.desc":"D","private":"E"},"zh_CN":{"title":"甲"},"fr_FR":{"private":"F"}},"Custom":true},
		{"Name":"Plain","I18n":{"en_US":{"plugin_name":"unused"}}}
	]`
	load := func(string) (storePluginManifest, error) { return storePluginManifest{}, fmt.Errorf("offline") }
	got, _, err := updatePluginStore(nil, []byte(catalog), testStableWox, load, unchangedRelease)
	if err != nil {
		t.Fatal(err)
	}
	const want = `[{"Name":"i18n:title","Description":"i18n:desc","Widgets":[{"Name":"i18n:w.title","Description":"i18n:w.desc"}],"I18n":{"en_US":{"desc":"B","title":"A","w.desc":"D","w.title":"C"},"zh_CN":{"title":"甲"}},"Custom":true},{"Name":"Plain"}]`
	if compactJSON(got) != want {
		t.Fatalf("unexpected catalog: %s", got)
	}
	if again, _, err := updatePluginStore(nil, got, testStableWox, load, unchangedRelease); err != nil || !bytes.Equal(again, got) {
		t.Fatalf("repeated cleanup changed catalog: %s %v", again, err)
	}
}

func TestGetLatestPluginMetadataExtractsPackageWidgetsAndLangFiles(t *testing.T) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	writeEntry := func(name, content string) {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	writeEntry("plugin.json", `{"Id":"demo","Version":"1.0.0","MinWoxVersion":"2.5.2","Widgets":[{"Id":"now","Name":"i18n:widget.title","Description":"i18n:widget.desc","Template":"media","SupportedOS":["Macos"]}]}`)
	writeEntry("lang/en_US.json", `{"widget":{"title":"Now Playing","desc":"Current track"}}`)
	writeEntry("lang/zh_CN.json", `{"widget":{"title":"正在播放","desc":"当前曲目"}}`)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buffer.Bytes())
	}))
	defer server.Close()

	metadata, err := getLatestPluginMetadata(server.URL + "/demo.wox")
	if err != nil {
		t.Fatal(err)
	}
	if len(metadata.Widgets) != 1 || metadata.Widgets[0].Id != "now" || metadata.Widgets[0].Template != "media" || !slices.Equal(metadata.Widgets[0].SupportedOS, []string{"Darwin"}) {
		t.Fatalf("unexpected widgets: %+v", metadata.Widgets)
	}
	if metadata.I18n["en_US"]["widget.title"] != "Now Playing" || metadata.I18n["zh_CN"]["widget.desc"] != "当前曲目" {
		t.Fatalf("lang files were not merged into metadata.I18n: %+v", metadata.I18n)
	}
}

func TestFormatStoreJSONKeepsOneTrailingNewline(t *testing.T) {
	raw := []byte("[]\n\n\n")
	for i := 1; i <= 2; i++ {
		formatted, err := formatStoreJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		if string(formatted) != "[]\n" {
			t.Fatalf("pass %d: expected one trailing newline, got %q", i, formatted)
		}
		raw = formatted
	}
}

func TestFormatStoreJSONExpandsSjsonFields(t *testing.T) {
	const catalog = `[{"Id":"demo","Runtime":"WASM","Version":"1.0.0","MinWoxVersion":"2.5.2","Custom":true}]`
	metadata := storePluginManifest{
		Id: "demo", Runtime: "WASM", Version: "1.0.0", MinWoxVersion: "2.5.2",
		Permissions: &catalogPermissions{Capabilities: []string{"audio"}},
		Widgets:     []catalogWidget{{Id: "now", Name: "Now", Template: "media"}},
	}
	updated, _, err := updatePluginStore(nil, []byte(catalog), testStableWox, func(string) (storePluginManifest, error) { return metadata, nil }, unchangedRelease)
	if err != nil {
		t.Fatal(err)
	}
	formatted, err := formatStoreJSON(updated)
	if err != nil {
		t.Fatal(err)
	}
	text := string(formatted)
	if !strings.HasSuffix(text, "\n") || !strings.Contains(text, "\n    \"Permissions\": {\n") || !strings.Contains(text, "\n    \"Widgets\": [\n") || !strings.Contains(text, "\n    \"Custom\": true,") {
		t.Fatalf("formatted store json did not expand sjson fields cleanly:\n%s", text)
	}
}
