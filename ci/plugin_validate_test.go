package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestValidatePluginStorePRValidNewWasmEntry(t *testing.T) {
	base := `[
  {
    "Id": "legacy-id",
    "Name": "Legacy Plugin",
    "Author": "legacy",
    "Version": "1.0.0",
    "MinWoxVersion": "2.0.0",
    "Runtime": "nodejs",
    "DownloadUrl": "https://example.com/legacy.wox",
    "Website": "https://example.com/legacy",
    "ScreenshotUrls": ["https://example.com/legacy.png"],
    "SupportedOS": ["Windows"]
  }
]`
	head := `[
  {
    "Id": "legacy-id",
    "Name": "Legacy Plugin",
    "Author": "legacy",
    "Version": "1.0.0",
    "MinWoxVersion": "2.0.0",
    "Runtime": "nodejs",
    "DownloadUrl": "https://example.com/legacy.wox",
    "Website": "https://example.com/legacy",
    "ScreenshotUrls": ["https://example.com/legacy.png"],
    "SupportedOS": ["Windows"]
  },
  {
    "Id": "new-wasm-id",
    "Name": "New WASM Plugin",
    "Author": "dev",
    "Version": "1.0.0",
    "MinWoxVersion": "2.5.2",
    "Runtime": "wasm",
    "DownloadUrl": "https://example.com/new.wox",
    "Website": "https://example.com/new",
    "ScreenshotUrls": ["https://example.com/shot.png"],
    "SupportedOS": ["Windows", "Darwin", "Linux"]
  }
]`
	meta := map[string]storePluginManifest{
		"https://example.com/legacy.wox": {
			Id:              "legacy-id",
			Version:         "1.0.0",
			MinWoxVersion:   "2.0.0",
			Runtime:         "nodejs",
			TriggerKeywords: []string{"leg", "*"},
		},
		"https://example.com/new.wox": {
			Id:              "new-wasm-id",
			Version:         "1.0.0",
			MinWoxVersion:   "2.5.2",
			Runtime:         "WASM",
			TriggerKeywords: []string{"newwasm", "*"},
		},
	}

	var warnings strings.Builder
	issues, changed, err := validatePluginStorePR(
		[]byte(base),
		[]byte(head),
		func(u string) (storePluginManifest, error) {
			m, ok := meta[u]
			if !ok {
				return storePluginManifest{}, fmt.Errorf("not found")
			}
			return m, nil
		},
		func(string) error { return nil },
		&warnings,
	)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("changed = %d, want 1", changed)
	}
	if len(issues) != 0 || warnings.Len() != 0 {
		t.Fatalf("shared wildcard should pass silently: %+v, %s", issues, warnings.String())
	}

	withExtra := strings.Replace(head, `"Name": "New WASM Plugin"`, `"Name": "New WASM Plugin", "I18n":{"en_US":{"internal":"Unused"}}`, 1)
	issues, _, err = validatePluginStorePR([]byte(base), []byte(withExtra),
		func(u string) (storePluginManifest, error) { return meta[u], nil },
		func(string) error { return nil }, &warnings)
	if err != nil || len(issues) != 0 || !strings.Contains(warnings.String(), "Keep only I18n keys") {
		t.Fatalf("unused translations should only warn: %v, %+v, %s", err, issues, warnings.String())
	}

	for _, baseCatalog := range []string{base, "[]"} {
		warnings.Reset()
		plugin := meta["https://example.com/new.wox"]
		plugin.TriggerKeywords = []string{"LEG", "*"}
		meta["https://example.com/new.wox"] = plugin
		issues, _, err := validatePluginStorePR([]byte(baseCatalog), []byte(head),
			func(u string) (storePluginManifest, error) { return meta[u], nil },
			func(string) error { return nil }, &warnings)
		if err != nil || len(issues) != 0 {
			t.Fatalf("keyword conflict blocked submission: %v, %+v", err, issues)
		}
		if strings.Count(warnings.String(), "::warning") != 1 || !strings.Contains(warnings.String(), `TriggerKeyword "LEG" conflicts with existing store plugin "Legacy Plugin"`) {
			t.Fatalf("unexpected warnings: %s", warnings.String())
		}
	}
}

func TestValidatePluginStorePRRejectsBadEntries(t *testing.T) {
	base := `[
  {
    "Id": "existing-id",
    "Name": "Existing",
    "Author": "alice",
    "Version": "1.0.0",
    "MinWoxVersion": "2.0.0",
    "Runtime": "nodejs",
    "TriggerKeywords": ["calc"],
    "DownloadUrl": "https://example.com/existing.wox",
    "Website": "https://example.com/existing",
    "ScreenshotUrls": ["https://example.com/existing.png"],
    "SupportedOS": ["Windows"]
  }
]`
	head := `[
  {
    "Id": "existing-id",
    "Name": "Existing",
    "Author": "alice",
    "Version": "1.0.0",
    "MinWoxVersion": "2.0.0",
    "Runtime": "nodejs",
    "TriggerKeywords": ["calc"],
    "DownloadUrl": "https://example.com/existing.wox",
    "Website": "https://example.com/existing",
    "ScreenshotUrls": ["https://example.com/existing.png"],
    "SupportedOS": ["Windows"]
  },
  {
    "Id": "new-bad-id",
    "Name": "Bad Plugin",
    "Author": "bob",
    "Version": "1.0.0",
    "MinWoxVersion": "2.5.2-rc.1",
    "Runtime": "wasm",
    "DownloadUrl": "https://example.com/bad.wox",
    "Website": "https://example.com/bad",
    "ScreenshotUrls": [],
    "SupportedOS": ["Windows"]
  }
]`
	var warnings strings.Builder
	issues, changed, err := validatePluginStorePR(
		[]byte(base),
		[]byte(head),
		func(u string) (storePluginManifest, error) {
			return storePluginManifest{
				Id:              "wrong-id",
				Version:         "2.0.0",
				MinWoxVersion:   "2.5.2",
				Runtime:         "wasm",
				TriggerKeywords: []string{"CALC"},
			}, nil
		},
		func(string) error { return fmt.Errorf("HTTP 404") },
		&warnings,
	)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("changed = %d, want 1", changed)
	}
	if !strings.Contains(warnings.String(), "conflicts with existing store plugin") {
		t.Fatalf("missing conflict warning alongside errors: %s", warnings.String())
	}
	joined := formatValidationIssues(issues)
	for _, want := range []string{
		"ScreenshotUrls must contain at least one",
		"below required floor 2.5.2",
		"does not match store Id",
		"does not match store Version",
		"截图要求",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, joined)
		}
	}
}

func TestValidatePluginStorePRDuplicateIdAndSingleFileFloor(t *testing.T) {
	base := `[]`
	head := `[
  {
    "Id": "dup-id",
    "Name": "Plugin A",
    "Author": "a",
    "Version": "1.0.0",
    "MinWoxVersion": "2.4.1",
    "Runtime": "nodejs",
    "DownloadUrl": "https://example.com/a.js",
    "Website": "https://example.com/a",
    "ScreenshotUrls": ["https://example.com/a.png"],
    "SupportedOS": ["Darwin"]
  },
  {
    "Id": "dup-id",
    "Name": "Plugin B",
    "Author": "b",
    "Version": "1.0.0",
    "MinWoxVersion": "2.4.2",
    "Runtime": "nodejs",
    "DownloadUrl": "https://example.com/b.js",
    "Website": "https://example.com/b",
    "ScreenshotUrls": ["https://example.com/bad.txt"],
    "SupportedOS": ["Darwin"]
  }
]`
	var warnings strings.Builder
	issues, changed, err := validatePluginStorePR(
		[]byte(base),
		[]byte(head),
		func(u string) (storePluginManifest, error) {
			return storePluginManifest{
				Id:              "dup-id",
				Version:         "1.0.0",
				MinWoxVersion:   "2.4.2",
				Runtime:         "nodejs",
				TriggerKeywords: []string{"uniq-" + u},
			}, nil
		},
		func(u string) error {
			if strings.HasSuffix(u, ".txt") {
				return fmt.Errorf("expected image content")
			}
			return nil
		},
		&warnings,
	)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 2 {
		t.Fatalf("changed = %d, want 2", changed)
	}
	joined := formatValidationIssues(issues)
	for _, want := range []string{"Duplicate Id", "below required floor 2.4.2", "expected image content"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, joined)
		}
	}
}

func TestCheckPublicImageURL(t *testing.T) {
	pngBytes := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/image.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		case "/sniff.bin":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(pngBytes)
		case "/not-image.html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>nope</body></html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	if err := checkPublicImageURL(server.URL + "/image.png"); err != nil {
		t.Fatalf("image.png failed: %v", err)
	}
	if err := checkPublicImageURL(server.URL + "/sniff.bin"); err != nil {
		t.Fatalf("sniff.bin failed: %v", err)
	}
	if err := checkPublicImageURL(server.URL + "/not-image.html"); err == nil {
		t.Fatal("expected not-image.html to fail")
	}
	if err := checkPublicImageURL(server.URL + "/missing.png"); err == nil {
		t.Fatal("expected missing.png to fail")
	}
}

func TestUpdatePluginStoreSyncsTriggerKeywords(t *testing.T) {
	original := `[{"Id":"test-plugin","Name":"Test","Version":"1.0.0","MinWoxVersion":"2.0.0","Runtime":"nodejs","DateUpdated":"old"}]`
	metadata := storePluginManifest{
		Id:              "test-plugin",
		Version:         "1.0.0",
		MinWoxVersion:   "2.0.0",
		Runtime:         "nodejs",
		TriggerKeywords: []string{" foo ", "FOO", "bar"},
	}
	updated, err := updatePluginStore([]byte(original), func(string) (storePluginManifest, error) {
		return metadata, nil
	}, func(string) (*pluginRelease, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	var plugins []storePluginManifest
	if err := json.Unmarshal(updated, &plugins); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plugins[0].TriggerKeywords, []string{"foo", "bar"}) {
		t.Fatalf("TriggerKeywords = %v, want [foo bar]", plugins[0].TriggerKeywords)
	}
}
