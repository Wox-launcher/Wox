package browserbookmark

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wox/plugin"
	"wox/plugin/system/browser_bookmark/indexstats"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadChromiumBookmarkFiles_ReadsAccountBookmarksWhenBookmarksIsEmpty(t *testing.T) {
	profileDir := t.TempDir()
	writeChromiumBookmarkJSON(t, filepath.Join(profileDir, "Bookmarks"))
	writeChromiumBookmarkJSON(t, filepath.Join(profileDir, "AccountBookmarks"),
		chromiumBookmarkEntry{Name: "GitHub", URL: "https://github.com"},
		chromiumBookmarkEntry{Name: "Wox", URL: "https://github.com/Wox-launcher/Wox"},
	)
	require.NoError(t, os.WriteFile(filepath.Join(profileDir, "EncryptedBookmarks"), []byte("not-json"), 0o600))

	scan := &bookmarkScan{}
	bookmarks := scan.loadChromiumBookmarkFiles(context.Background(), profileDir, string(os.PathSeparator))

	assert.Equal(t, indexstats.Source{FilesIndexed: 1}, scan.stats.Bookmarks)
	assert.Equal(t, indexstats.Source{FilesIndexed: 1, Entries: 2}, scan.stats.AccountBookmarks)
	assert.ElementsMatch(t, []string{"GitHub", "Wox"}, bookmarkNames(bookmarks))
}

func TestLoadChromiumBookmarkFiles_MergesLocalAndAccountBookmarks(t *testing.T) {
	profileDir := t.TempDir()
	writeChromiumBookmarkJSON(t, filepath.Join(profileDir, "Bookmarks"),
		chromiumBookmarkEntry{Name: "Local Docs", URL: "https://local.example/docs"},
	)
	writeChromiumBookmarkJSON(t, filepath.Join(profileDir, "AccountBookmarks"),
		chromiumBookmarkEntry{Name: "Account Docs", URL: "https://account.example/docs"},
	)

	scan := &bookmarkScan{}
	bookmarks := scan.loadChromiumBookmarkFiles(context.Background(), profileDir, string(os.PathSeparator))

	assert.ElementsMatch(t, []string{"Local Docs", "Account Docs"}, bookmarkNames(bookmarks))
}

func TestLoadChromiumBookmarkFiles_IgnoresMissingAccountBookmarks(t *testing.T) {
	profileDir := t.TempDir()
	writeChromiumBookmarkJSON(t, filepath.Join(profileDir, "Bookmarks"),
		chromiumBookmarkEntry{Name: "Local Only", URL: "https://local.example"},
	)

	scan := &bookmarkScan{}
	bookmarks := scan.loadChromiumBookmarkFiles(context.Background(), profileDir, string(os.PathSeparator))

	assert.True(t, scan.stats.AccountBookmarks.Errors.NotFound)
	assert.Equal(t, []string{"Local Only"}, bookmarkNames(bookmarks))
}

func TestLoadChromiumBookmarkFiles_PreservesTitlesInAdjacentFolders(t *testing.T) {
	profileDir := t.TempDir()
	content := `{
		"roots": {
			"bookmark_bar": {
				"children": [
					{"children": [], "name": "Wox", "type": "folder"},
					{
						"children": [
							{
								"name": "IP 质量检测",
								"type": "url",
								"url": "https://example.com/check?a=1\u0026b=2"
							},
							{
								"name": "My \"IP\"",
								"type": "url",
								"url": "https://example.com/ip"
							}
						],
						"name": "IP",
						"type": "folder"
					}
				],
				"name": "Bookmarks bar",
				"type": "folder"
			}
		}
	}`
	require.NoError(t, os.WriteFile(filepath.Join(profileDir, "AccountBookmarks"), []byte(content), 0o600))

	scan := &bookmarkScan{}
	bookmarks := scan.loadChromiumBookmarkFiles(context.Background(), profileDir, string(os.PathSeparator))

	require.Equal(t, []string{"IP 质量检测", `My "IP"`}, bookmarkNames(bookmarks))
	assert.Equal(t, "https://example.com/check?a=1&b=2", bookmarks[0].Url)
	assert.Equal(t, "https://example.com/ip", bookmarks[1].Url)
}

// A scan may encounter missing candidates on either side of a readable or damaged profile.
func TestChromiumBookmarkDiagnosticsAcrossProfiles(t *testing.T) {
	ctx := context.Background()
	good, bad, absent := t.TempDir(), t.TempDir(), t.TempDir()
	writeChromiumBookmarkJSON(t, filepath.Join(good, "AccountBookmarks"), chromiumBookmarkEntry{Name: "fixture", URL: "https://fixture.invalid"})
	require.NoError(t, os.WriteFile(filepath.Join(bad, "AccountBookmarks"), []byte("{!"), 0600))
	var scan bookmarkScan
	for _, dir := range []string{absent, good, bad, absent} {
		scan.loadChromiumBookmarkFiles(ctx, dir, string(os.PathSeparator))
	}
	assert.Equal(t, indexstats.Source{FilesIndexed: 1, Entries: 1, Errors: indexstats.Errors{InvalidJSON: true}}, scan.stats.AccountBookmarks)
	assert.Equal(t, indexstats.Source{Errors: indexstats.Errors{NotFound: true}}, scan.stats.Bookmarks)

	empty := &BrowserBookmarkPlugin{bookmarks: scan.loadChromiumBookmarkFiles(ctx, absent, string(os.PathSeparator))}
	response := empty.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "b"})
	require.Empty(t, response.Results)
	require.Equal(t, &plugin.QueryEmptyState{Title: "i18n:plugin_browser_bookmark_empty", SubTitle: "i18n:plugin_browser_bookmark_empty_hint"}, response.EmptyState)
	require.Nil(t, empty.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "b", Search: "missing"}).EmptyState)
	require.Nil(t, empty.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput}).EmptyState)
}

type chromiumBookmarkEntry struct {
	Name string
	URL  string
}

func writeChromiumBookmarkJSON(t *testing.T, path string, entries ...chromiumBookmarkEntry) {
	t.Helper()

	children := make([]string, 0, len(entries))
	for i, entry := range entries {
		children = append(children, fmt.Sprintf(`{
          "date_added": "13300000000000000",
          "guid": "00000000-0000-0000-0000-00000000000%d",
          "id": "%d",
          "name": "%s",
          "type": "url",
          "url": "%s"
        }`, i+1, i+5, entry.Name, entry.URL))
	}

	content := `{
  "checksum": "00000000000000000000000000000000",
  "roots": {
    "bookmark_bar": {
      "children": [` + strings.Join(children, ",") + `],
      "date_added": "13300000000000000",
      "date_modified": "0",
      "guid": "00000000-0000-4000-a000-000000000001",
      "id": "1",
      "name": "Bookmarks bar",
      "type": "folder"
    },
    "other": {
      "children": [],
      "date_added": "13300000000000000",
      "date_modified": "0",
      "guid": "00000000-0000-4000-a000-000000000002",
      "id": "2",
      "name": "Other bookmarks",
      "type": "folder"
    },
    "synced": {
      "children": [],
      "date_added": "13300000000000000",
      "date_modified": "0",
      "guid": "00000000-0000-4000-a000-000000000003",
      "id": "3",
      "name": "Mobile bookmarks",
      "type": "folder"
    }
  },
  "version": 1
}`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func bookmarkNames(bookmarks []Bookmark) []string {
	names := make([]string, 0, len(bookmarks))
	for _, bookmark := range bookmarks {
		names = append(names, bookmark.Name)
	}
	return names
}
