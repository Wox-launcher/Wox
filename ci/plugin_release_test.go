package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
)

func TestLatestStableWox(t *testing.T) {
	const endpoint = githubAPI + "/repos/Wox-launcher/Wox/releases/latest"
	for _, tc := range []struct{ response, want string }{
		{`{"tag_name":"v2.5.4","published_at":"2026-12-24T00:00:00Z"}`, "2.5.4"},
		{`{"tag_name":"v2.5.5-beta.1","published_at":"2026-12-24T00:00:00Z"}`, ""},
		{`{"tag_name":"v2.5.5","prerelease":true,"published_at":"2026-12-24T00:00:00Z"}`, ""},
		{`{"tag_name":"v2.5.5","draft":true,"published_at":"2026-12-24T00:00:00Z"}`, ""},
		{`{"tag_name":"v2.5.5"}`, ""},
		{`{"tag_name":"latest","published_at":"2026-12-24T00:00:00Z"}`, ""},
		{`{}`, ""},
	} {
		v, err := latestStableWox(iconTestClient(t, map[string]string{endpoint: tc.response}))
		if tc.want == "" && err == nil || tc.want != "" && (err != nil || v.String() != tc.want) {
			t.Errorf("%s: got %v, %v", tc.response, v, err)
		}
	}
}

// A single blocked upgrade must not suppress the other assets of a shared release.
func TestPluginStoreDefersUntilStableRelease(t *testing.T) {
	const base = "https://github.com/owner/repo/releases/download/"
	const original = `[{"Id":"a","Version":"1.0.0","MinWoxVersion":"2.0.0","DownloadUrl":"` + base + `old/a.wox","I18n":{"en_US":{"unused":"keep"}}},{"Id":"b","Version":"1.0.0","MinWoxVersion":"2.0.0","DownloadUrl":"` + base + `old/b.wox"}]`
	client := iconTestClient(t, map[string]string{
		githubAPI + "/repos/owner/repo/releases/latest": `{"tag_name":"build-7","published_at":"2026-12-23T00:00:00Z","assets":[{"name":"a.wox"},{"name":"b.wox"}]}`,
	})
	resolve := func(raw string) (*pluginRelease, error) { return fetchPluginRelease(raw, githubAPI, client) }
	load := func(raw string) (storePluginManifest, error) {
		switch raw {
		case base + "build-7/a.wox":
			return storePluginManifest{Id: "a", Version: "1.1.0", MinWoxVersion: "2.5.10"}, nil
		case base + "build-7/b.wox":
			return storePluginManifest{Id: "b", Version: "1.2.0", MinWoxVersion: "2.5.4"}, nil
		default:
			t.Fatalf("unexpected artifact %s", raw)
			return storePluginManifest{}, nil
		}
	}
	got, _, err := updatePluginStore(client, []byte(original), testStableWox, load, resolve)
	var rows []json.RawMessage
	if err != nil || json.Unmarshal(got, &rows) != nil || len(rows) != 2 || !strings.HasPrefix(original, "["+string(rows[0])+",") || !bytes.Contains(rows[1], []byte(base+"build-7/b.wox")) {
		t.Fatalf("mixed release: %s %v", got, err)
	}
	retry, _, err := updatePluginStore(client, got, testStableWox, load, resolve)
	if err != nil || !bytes.Equal(retry, got) {
		t.Fatalf("blocked upgrade produced a diff: %s %v", retry, err)
	}
	next, _, err := updatePluginStore(client, got, semver.MustParse("2.5.10"), load, resolve)
	if err != nil || !bytes.Contains(next, []byte(base+"build-7/a.wox")) || !bytes.Contains(next, []byte(`"Version":"1.1.0"`)) {
		t.Fatalf("deferred release not published: %s %v", next, err)
	}
}

func TestScriptPinsFollowNewRevisions(t *testing.T) {
	const gist = "https://gist.githubusercontent.com/owner/abc/raw/"
	const raw = "https://raw.githubusercontent.com/owner/repo/"
	const file = "Wox.%E5%A4%A9%E6%B0%94.js"
	old, next := strings.Repeat("1", 40), strings.Repeat("2", 40)
	for _, tc := range []struct{ original, endpoint, response, want string }{
		{gist + file, "/gists/abc", fmt.Sprintf(`{"files":{"Wox.天气.js":{"raw_url":%q}}}`, gist+next+"/"+file), gist + next + "/" + file},
		{gist + old + "/" + file, "/gists/abc", fmt.Sprintf(`{"files":{"Wox.天气.js":{"raw_url":%q}}}`, gist+next+"/"+file), gist + next + "/" + file},
		{gist + file, "/gists/abc", fmt.Sprintf(`{"files":{"Wox.天气.js":{"raw_url":%q}}}`, gist+file), ""},
		{gist + file, "/gists/abc", fmt.Sprintf(`{"files":{"Wox.天气.js":{"raw_url":%q}}}`, gist+next+"/other.js"), ""},
		{raw + old + "/src/a.py", "/repos/owner/repo/commits/HEAD", fmt.Sprintf(`{"sha":%q}`, next), raw + next + "/src/a.py"},
		{raw + "main/src/a.py", "/repos/owner/repo/commits/HEAD", `{"sha":"main"}`, ""},
	} {
		client := iconTestClient(t, map[string]string{githubAPI + tc.endpoint: tc.response})
		r, err := fetchPluginRelease(tc.original, githubAPI, client)
		if tc.want == "" && err == nil || tc.want != "" && (err != nil || r.DownloadURL != tc.want || !samePluginSource(tc.original, tc.want)) {
			t.Errorf("%s: got %+v, %v", tc.original, r, err)
		}
	}
}

func TestStorePinsWithoutChangingVersionDate(t *testing.T) {
	const original = `[{"Id":"a","Version":"1.0.0","MinWoxVersion":"2.0.0","DownloadUrl":"https://github.com/o/r/releases/latest/download/a.wox","DateUpdated":"old"}]`
	load := func(string) (storePluginManifest, error) {
		return storePluginManifest{Id: "a", Version: "1.0.0", MinWoxVersion: "2.0.0"}, nil
	}
	pin := "https://github.com/o/r/releases/download/release-42/a.wox"
	resolve := func(string) (*pluginRelease, error) { return &pluginRelease{DownloadURL: pin}, nil }
	got, _, err := updatePluginStore(nil, []byte(original), testStableWox, load, resolve)
	if err != nil || string(got) != strings.Replace(original, "latest/download", "download/release-42", 1) {
		t.Fatalf("pin: %s %v", got, err)
	}
	pin = "https://github.com/o/r/releases/download/release-43/a.wox"
	again, _, err := updatePluginStore(nil, got, testStableWox, load, resolve)
	if err != nil || !bytes.Equal(again, got) {
		t.Fatalf("republished same version: %s %v", again, err)
	}
}

func TestResolveVersionedReleaseFilename(t *testing.T) {
	const base = "https://github.com/owner/repo/releases/download/"
	client := iconTestClient(t, map[string]string{
		githubAPI + "/repos/owner/repo/releases/latest": `{"tag_name":"v2.0.0","published_at":"2026-12-23T00:00:00Z","assets":[{"name":"other.wox"},{"name":"demo-v2.0.0.wox"}]}`,
	})
	r, err := fetchPluginRelease(base+"v1.0.0/demo-v1.0.0.wox", githubAPI, client)
	if err != nil || r.DownloadURL != base+"v2.0.0/demo-v2.0.0.wox" {
		t.Fatalf("%+v %v", r, err)
	}
}
