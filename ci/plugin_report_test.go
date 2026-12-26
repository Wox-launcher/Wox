package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A bad upstream must be visible without blocking unrelated upgrades.
func TestPluginCheckReportMixedResults(t *testing.T) {
	var entries []storePluginManifest
	for _, id := range []string{"upgrade", "deferred", "same", "older", "gist", "download", "wrong", "bad-store", "bad-version", "bad-min"} {
		entry := storePluginManifest{Id: id, Name: id, Version: "1.0.0", MinWoxVersion: "2.0.0", DownloadUrl: id}
		switch id {
		case "gist":
			entry.Name = "i18n:plugin_name"
			entry.I18n = map[string]map[string]string{"en_US": {"plugin_name": "Public script"}}
		case "bad-store":
			entry.Version = "invalid"
		}
		entries = append(entries, entry)
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(id string) (*pluginRelease, error) {
		if id == "gist" {
			return nil, fmt.Errorf("GitHub API: HTTP 403")
		}
		return unchangedRelease(id)
	}
	load := func(id string) (storePluginManifest, error) {
		meta := storePluginManifest{Id: id, Version: "1.0.0", MinWoxVersion: "2.0.0"}
		switch id {
		case "upgrade":
			meta.Version = "1.1.0"
		case "deferred":
			meta.Version, meta.MinWoxVersion = "1.2.0", "2.5.5"
		case "older":
			meta.Version = "0.9.0"
		case "download":
			return meta, fmt.Errorf("50%% complete\r\n::error::unexpected command")
		case "wrong":
			meta.Id = "other"
		case "bad-version":
			meta.Version = "bad"
		case "bad-min":
			meta.MinWoxVersion = "bad"
		}
		return meta, nil
	}
	updated, report, err := updatePluginStore(nil, raw, testStableWox, load, resolve)
	if err != nil || !bytes.Contains(updated, []byte(`"Version":"1.1.0"`)) || bytes.Contains(updated, []byte(`"Version":"1.2.0"`)) {
		t.Fatalf("catalog update: %s %v", updated, err)
	}

	var log strings.Builder
	path := filepath.Join(t.TempDir(), "summary.md")
	if err := report.publish(&log, path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{log.String(), string(data)} {
		for _, want := range []string{"4/10 checked", "6 failed", "1 upgraded", "1 deferred", "2 without an upgrade", "Public script (gist)", "HTTP 403"} {
			if !strings.Contains(output, want) {
				t.Errorf("missing %q in %s", want, output)
			}
		}
		if strings.Contains(output, "\n::error") {
			t.Errorf("unescaped workflow command in %q", output)
		}
	}
	if strings.Count(log.String(), "::warning file=store-plugin.json::") != 6 || !strings.Contains(log.String(), "50%25 complete%0D%0A") {
		t.Fatalf("unexpected annotations: %s", log.String())
	}
}

func TestPluginCheckReportNoFailures(t *testing.T) {
	var log strings.Builder
	if err := (pluginCheckReport{total: 2}).publish(&log, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "2/2 checked, 0 failed") || strings.Contains(log.String(), "::warning") {
		t.Fatal(log.String())
	}
}
