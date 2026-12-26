package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const iconTestID = "AAAAAAAA-0000-4000-8AAA-000000000009"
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

type iconTransport func(*http.Request) (*http.Response, error)

func (f iconTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// Keep tests offline and verify that only expected GitHub endpoints are used.
func iconTestClient(t *testing.T, files map[string]string) *http.Client {
	t.Setenv("GITHUB_TOKEN", "test-token")
	return &http.Client{Transport: iconTransport(func(r *http.Request) (*http.Response, error) {
		body, ok := files[r.URL.String()]
		wantAuth := ""
		if r.URL.Host == "api.github.com" && !strings.HasPrefix(r.URL.Path, "/gists/") {
			wantAuth = "Bearer test-token"
		}
		if !ok || r.Header.Get("Authorization") != wantAuth {
			t.Fatalf("unexpected icon request: %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"image/svg+xml"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

func TestCatalogIconUpdate(t *testing.T) {
	const repo = "https://raw.githubusercontent.com/owner/repo/refs/tags/"
	const gist = "https://gist.githubusercontent.com/owner/abcdef/raw/"
	const hash = "0123456789abcdef0123456789abcdef01234567"
	for _, tc := range []struct{ name, download, old, want, icon string }{
		{"release", "https://github.com/owner/repo/releases/latest/download/a.wox", repo + "v0/icons/app.svg", repo + "release-1/images/new%20icon.svg", "relative:images/new icon.svg"},
		{"script", gist + strings.Repeat("1", 40) + "/script.py", gist + strings.Repeat("0", 40) + "/app.svg", gist + hash + "/app.svg", "svg:" + iconTestSVG},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := storePluginManifest{Id: iconTestID, Version: "1.0.0", MinWoxVersion: "2.0.0", DateUpdated: "old", DownloadUrl: tc.download, IconUrl: tc.old}
			data, _ := json.Marshal([]storePluginManifest{entry})
			meta := entry
			meta.Icon, _ = json.Marshal(tc.icon)
			meta.iconSVG = iconTestSVG
			load := func(string) (storePluginManifest, error) { return meta, nil }
			files := map[string]string{
				tc.want: iconTestSVG + "\n",
			}
			client := iconTestClient(t, files)
			release := func(raw string) (*pluginRelease, error) {
				if tc.name == "release" {
					return &pluginRelease{TagName: "release-1", DownloadURL: tc.download}, nil
				}
				// No second Gist API request should be needed to resolve the icon.
				const endpoint = githubAPI + "/gists/abcdef"
				files[endpoint] = fmt.Sprintf(`{"files":{"script.py":{"raw_url":%q},"app.svg":{"raw_url":%q}}}`, tc.download, tc.want)
				defer delete(files, endpoint)
				return fetchPluginRelease(raw, githubAPI, client)
			}
			want := bytes.Replace(data, []byte(tc.old), []byte(tc.want), 1)
			updated, _, err := updatePluginStore(client, data, testStableWox, load, release)
			if err != nil || !bytes.Equal(updated, want) {
				t.Fatalf("expected only IconUrl to change: %s %v", updated, err)
			}
			same, _, err := updatePluginStore(client, updated, testStableWox, load, release)
			if err != nil || !bytes.Equal(updated, same) {
				t.Fatalf("non-idempotent update: %s %v", same, err)
			}
			files[tc.want] = "<svg/>"
			unchanged, report, err := updatePluginStore(client, data, testStableWox, load, release)
			if err != nil || !bytes.Equal(data, unchanged) {
				t.Fatalf("published mismatched icon: %s %v", unchanged, err)
			}
			if len(report.iconWarnings) != 1 || len(report.failures) != 0 {
				t.Fatalf("bad icon should only warn: %+v", report)
			}
		})
	}
}

func TestCatalogIconSkipsUntrustedOrUnrelatedArtwork(t *testing.T) {
	for _, bad := range []string{`<script/>`, `<foreignObject/>`, `<path onclick="alert(1)"/>`, `<image href="https://example.com/"/>`, `<path style="fill:red"/>`, `<path fill="url(https://example.com)"/>`, `<path xmlns="other"/>`, `</svg><svg>`, `<path>`, `<?xml-stylesheet href="bad"?>`, `<!DOCTYPE svg>`} {
		if staticCatalogSVG(strings.Replace(iconTestSVG, "</svg>", bad+"</svg>", 1)) {
			t.Errorf("accepted %s", bad)
		}
	}
	oversize, _ := json.Marshal("svg:" + strings.Repeat("x", maxCatalogSVG+1))
	if artifactSVG(oversize, nil) != "" {
		t.Error("accepted oversized icon")
	}
	entry := storePluginManifest{DownloadUrl: "https://github.com/owner/repo/releases/latest/download/a.wox", IconUrl: "https://example.org/custom.svg"}
	if entry.taggedIconBase() != "" {
		t.Fatal("replaced custom URL")
	}
	entry.DownloadUrl = "https://gist.githubusercontent.com/owner/abcdef/raw/a.js"
	entry.IconUrl = ""
	client := iconTestClient(t, nil)
	if u, err := entry.catalogIcon(client, storePluginManifest{iconSVG: iconTestSVG}, "", &pluginRelease{GistIconURL: "https://example.com/app.svg"}); u != "" || err == nil {
		t.Fatal("accepted unrelated Gist file")
	}
}

func TestCatalogIconChecksReleaseBeforeUpdating(t *testing.T) {
	entry := storePluginManifest{Id: iconTestID, Version: "1.0.0", MinWoxVersion: "2.0.0", DownloadUrl: "https://github.com/owner/repo/releases/latest/download/a.wox"}
	data, _ := json.Marshal([]storePluginManifest{entry})
	for _, v := range []string{"0.9.0", "1.1.0"} {
		load := func(url string) (storePluginManifest, error) {
			m := entry
			m.Version = v
			m.MinWoxVersion = "2.5.5"
			m.iconSVG = iconTestSVG
			if url != "pinned" {
				t.Fatalf("read unpinned URL %q", url)
			}
			return m, nil
		}
		release := func(string) (*pluginRelease, error) {
			return &pluginRelease{DownloadURL: "pinned", PublishedAt: time.Now()}, nil
		}
		updated, _, err := updatePluginStore(iconTestClient(t, nil), data, testStableWox, load, release)
		if err != nil || !bytes.Equal(data, updated) {
			t.Fatalf("published unverified icon %s: %s %v", v, updated, err)
		}
	}
}
