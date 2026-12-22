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
	)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("changed = %d, want 1", changed)
	}
	if len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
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
	)
	if err != nil {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("changed = %d, want 1", changed)
	}
	joined := formatValidationIssues(issues)
	for _, want := range []string{
		"ScreenshotUrls must contain at least one",
		"below required floor 2.5.2",
		"does not match store Id",
		"does not match store Version",
		"conflicts with existing store plugin",
		"截图要求",
		"触发词唯一性",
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
