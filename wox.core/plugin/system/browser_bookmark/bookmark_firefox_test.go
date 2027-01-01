package browserbookmark

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"wox/plugin"
	"wox/plugin/plugintest"
	"wox/util/browser"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Exercise discovery, settings and indexing without fetching icons or printing private data.
func TestBrowserBookmarkPlugin_LoadFirefoxBookmarksFromLocalProfile(t *testing.T) {
	if os.Getenv("WOX_LIVE_BROWSER_BOOKMARKS") != "1" {
		t.Skip("set WOX_LIVE_BROWSER_BOOKMARKS=1 to read local browser data")
	}
	p := &BrowserBookmarkPlugin{api: &mockAPI{}}
	installed := p.getBookmarkIndexableInstalledBrowsers()
	for _, id := range []string{browser.BrowserIDFirefox, firefoxNightlyBookmarkID} {
		t.Run(id, func(t *testing.T) {
			if !slices.Contains(p.getBrowserIDs(installed), id) {
				t.Skip("browser not installed")
			}
			selected := p.resolveSelectedBookmarkBrowsers(id, installed)
			require.Equal(t, []string{id}, selected)
			bookmarks := p.indexBookmarks(context.Background(), selected)
			stats := p.BookmarkIndexSummary().Places
			t.Logf("Indexed %d databases, %d entries, %d unique bookmarks", stats.FilesIndexed, stats.Entries, len(bookmarks))
			require.Positive(t, stats.FilesIndexed)
			require.Positive(t, len(bookmarks))
		})
	}
}

// Nightly has a separate setting even when there is no release installation.
func TestFirefoxNightlyBookmarkOptions(t *testing.T) {
	p := &BrowserBookmarkPlugin{}
	nightly := browser.BrowserOption{ID: "win:firefox-1234abcd", Label: "Firefox Nightly"}
	release := browser.BrowserOption{ID: browser.BrowserIDFirefox}
	other := browser.BrowserOption{ID: "win:firefox-dev", Label: "Firefox Developer Edition"}
	installed := p.bookmarkBrowserOptions([]browser.BrowserOption{nightly, other, release, nightly})
	both := []string{browser.BrowserIDFirefox, firefoxNightlyBookmarkID}
	require.Equal(t, both, p.getBrowserIDs(installed))
	options := p.getBookmarkIndexBrowserOptions(installed)
	require.Len(t, options, 3)
	assert.Equal(t, nightly.Label, options[2].Label)
	assert.Equal(t, both, p.resolveSelectedBookmarkBrowsers(options[0].Value, installed))
	assert.Equal(t, []string{firefoxNightlyBookmarkID}, p.resolveSelectedBookmarkBrowsers(options[2].Value, installed))
	assert.Equal(t, []string{browser.BrowserIDFirefox}, p.resolveSelectedBookmarkBrowsers(options[1].Value, installed))
	for _, option := range []browser.BrowserOption{nightly, {ID: "mac:org.mozilla.nightly"}, {ID: "linux:firefox-nightly.desktop"}} {
		assert.Equal(t, []string{firefoxNightlyBookmarkID}, p.getBrowserIDs(p.bookmarkBrowserOptions([]browser.BrowserOption{option})))
	}
}

// A single Firefox registry can contain both channels, including renamed profiles.
func TestFirefoxBookmarkChannels(t *testing.T) {
	root := t.TempDir()
	external := t.TempDir()
	ini := "[Profile0]\nIsRelative=0\nPath=" + external + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "profiles.ini"), []byte(ini), 0o600))
	for _, profile := range []struct{ dir, version, title string }{
		{filepath.Join(root, "Profiles", "abc.default-release"), "142.0", "Release"},
		{filepath.Join(root, "Profiles", "def.default-nightly"), "", "Nightly"},
		{external, "143.0a1", "Custom Nightly"},
	} {
		require.NoError(t, os.MkdirAll(profile.dir, 0o700))
		if profile.version != "" {
			data := "[Compatibility]\r\nLastVersion=" + profile.version + "_20250101000000/20250101000000\r\n"
			require.NoError(t, os.WriteFile(filepath.Join(profile.dir, "compatibility.ini"), []byte(data), 0o600))
		}
		db := createFirefoxPlacesForTest(t, filepath.Join(profile.dir, "places.sqlite"), false)
		_, err := db.Exec("UPDATE moz_bookmarks SET title = ?", profile.title)
		require.NoError(t, err)
		require.NoError(t, db.Close())
	}
	scan := &bookmarkScan{api: &mockAPI{}}
	roots := []string{root}
	assert.Equal(t, []string{"Release"}, bookmarkNames(scan.loadFirefoxBookmarksFromRootDirs(t.Context(), roots, firefoxRelease)))
	assert.ElementsMatch(t, []string{"Nightly", "Custom Nightly"}, bookmarkNames(scan.loadFirefoxBookmarksFromRootDirs(t.Context(), roots, firefoxNightly)))
	assert.Equal(t, 3, scan.stats.Places.FilesIndexed)
}

// TestFirefoxBookmarksFromProfilesIni covers relative, external and fallback profiles.
func TestFirefoxBookmarksFromProfilesIni(t *testing.T) {
	root := t.TempDir()
	external := t.TempDir()
	for _, profile := range []string{filepath.Join(root, "release"), filepath.Join(root, "Profiles", "dev"), external} {
		require.NoError(t, os.MkdirAll(profile, 0o700))
		db := createFirefoxPlacesForTest(t, filepath.Join(profile, "places.sqlite"), false)
		require.NoError(t, db.Close())
	}
	ini := "[Profile0]\nIsRelative=1\nPath=release\n[Profile1]\nIsRelative=0\nPath=" + external + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "profiles.ini"), []byte(ini), 0o600))
	p := &bookmarkScan{api: &mockAPI{}}
	assert.ElementsMatch(t, []string{filepath.Join(root, "release"), filepath.Join(root, "Profiles", "dev"), external},
		p.resolveFirefoxProfileDirs(context.Background(), []string{root, root}, firefoxRelease))
	bookmarks := p.loadFirefoxBookmarksFromRootDirs(context.Background(), []string{root}, firefoxRelease)
	assert.Equal(t, []string{"Fixture Bookmark", "Fixture Bookmark", "Fixture Bookmark"}, bookmarkNames(bookmarks))
}

// TestFirefoxBookmarksFromLockedWAL ensures committed WAL data is read without changing the source.
func TestFirefoxBookmarksFromLockedWAL(t *testing.T) {
	places := filepath.Join(t.TempDir(), "places.sqlite")
	db := createFirefoxPlacesForTest(t, places, true)
	defer db.Close()
	before := make(map[string][32]byte)
	for _, suffix := range []string{"", "-wal"} {
		data, err := os.ReadFile(places + suffix)
		require.NoError(t, err)
		before[suffix] = sha256.Sum256(data)
	}

	reader, err := sql.Open("sqlite3", places+"?mode=ro&_busy_timeout=1")
	require.NoError(t, err)
	_, err = reader.Query("SELECT title FROM moz_bookmarks")
	require.ErrorContains(t, err, "database is locked")
	require.NoError(t, reader.Close())

	p := &bookmarkScan{api: &mockAPI{}}
	bookmarks := p.loadFirefoxBookmarkFromPlacesFile(context.Background(), places)
	require.Len(t, bookmarks, 1)
	assert.Equal(t, 1, p.stats.Places.Entries)
	assert.Equal(t, 1, p.stats.Places.FilesIndexed)
	assert.Equal(t, "Fixture Bookmark", bookmarks[0].Name)
	assert.Equal(t, "https://example.com/bookmark", bookmarks[0].Url)
	for suffix, digest := range before {
		data, err := os.ReadFile(places + suffix)
		require.NoError(t, err)
		assert.Equal(t, digest, sha256.Sum256(data), "source file changed: %s", suffix)
	}
}

// createFirefoxPlacesForTest leaves the bookmark in WAL when exclusive is requested.
func createFirefoxPlacesForTest(t *testing.T, places string, exclusive bool) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", places)
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if exclusive {
		_, err = db.Exec("PRAGMA locking_mode=EXCLUSIVE; PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0;")
		require.NoError(t, err)
	}
	_, err = db.Exec(`CREATE TABLE moz_places (id INTEGER PRIMARY KEY, url TEXT);
		CREATE TABLE moz_bookmarks (title TEXT, fk INTEGER, type INTEGER);`)
	require.NoError(t, err)
	if exclusive {
		_, err = db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
		require.NoError(t, err)
	}
	_, err = db.Exec(`INSERT INTO moz_places VALUES (1, 'https://example.com/bookmark');
		INSERT INTO moz_bookmarks VALUES ('Fixture Bookmark', 1, 1);`)
	require.NoError(t, err)
	return db
}

// Mock API for testing
type mockAPI struct {
	plugintest.StubAPI
}

func (m *mockAPI) Log(ctx context.Context, level plugin.LogLevel, msg string) {
	// Output log messages during testing
	if testing.Verbose() {
		println("LOG:", msg)
	}
}

func (m *mockAPI) GetTranslation(ctx context.Context, key string) string { return key }
