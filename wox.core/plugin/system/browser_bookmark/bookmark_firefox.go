package browserbookmark

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"wox/plugin"
	"wox/plugin/system"
	"wox/plugin/system/browser_bookmark/indexstats"
	"wox/util"
	"wox/util/browser"
	"wox/util/diagnostic"

	"github.com/mattn/go-sqlite3"
)

const firefoxNightlyBookmarkID = "firefox-nightly"

type firefoxChannel string

const (
	firefoxRelease firefoxChannel = "Firefox"
	firefoxNightly firefoxChannel = "Firefox Nightly"
)

func init() {
	registerBrowserBookmarkLoader(browser.BrowserIDFirefox, func(c *bookmarkScan, ctx context.Context) []Bookmark {
		return c.loadFirefoxBookmarksFromRootDirs(ctx, getFirefoxBookmarkRootDirs(), firefoxRelease)
	})
	registerBrowserBookmarkLoader(firefoxNightlyBookmarkID, func(c *bookmarkScan, ctx context.Context) []Bookmark {
		return c.loadFirefoxBookmarksFromRootDirs(ctx, getFirefoxBookmarkRootDirs(), firefoxNightly)
	})
}

// Windows uses a per-install ID, while macOS and Linux can identify Nightly by app ID.
func isFirefoxNightlyBrowser(option browser.BrowserOption) bool {
	switch option.ID {
	case "mac:org.mozilla.nightly", "linux:firefox-nightly.desktop", "linux:org.mozilla.firefoxnightly.desktop":
		return true
	}
	label := strings.TrimSpace(option.Label)
	return strings.EqualFold(label, "Firefox Nightly") || strings.EqualFold(label, "Mozilla Firefox Nightly")
}

// getFirefoxBookmarkRootDirs keeps profile discovery and local verification in sync.
func getFirefoxBookmarkRootDirs() []string {
	var roots []string

	switch {
	case util.IsMacOS():
		roots = []string{"~/Library/Application Support/Firefox"}
	case util.IsWindows():
		appData := os.Getenv("APPDATA")
		if appData != "" {
			roots = append(roots, filepath.Join(appData, "Mozilla", "Firefox"))
		}
	case util.IsLinux():
		roots = getLinuxBookmarkRootDirs(browser.BrowserIDFirefox)
	}

	return roots
}

func (c *bookmarkScan) loadFirefoxBookmarksFromRootDirs(ctx context.Context, rootDirs []string, channel firefoxChannel) []Bookmark {
	profileDirs := c.resolveFirefoxProfileDirs(ctx, rootDirs, channel)
	if len(profileDirs) == 0 {
		c.stats.Places.Record(0, indexstats.NotFound)
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("%s profiles not found in candidate roots", channel))
		return []Bookmark{}
	}

	var bookmarks []Bookmark
	for _, profileDir := range profileDirs {
		placesFile := filepath.Join(profileDir, "places.sqlite")
		bookmarks = append(bookmarks, c.loadFirefoxBookmarkFromPlacesFile(ctx, placesFile)...)
	}

	return bookmarks
}

func (c *bookmarkScan) resolveFirefoxProfileDirs(ctx context.Context, rootDirs []string, channel firefoxChannel) []string {
	seen := map[string]struct{}{}
	var profileDirs []string

	addProfileDir := func(dir string) {
		if dir == "" {
			return
		}
		if _, ok := seen[dir]; ok {
			return
		}
		seen[dir] = struct{}{}
		if firefoxProfileChannel(dir) == channel {
			profileDirs = append(profileDirs, dir)
		}
	}

	for _, rootDir := range rootDirs {
		resolvedRoot, err := util.ExpandHomeDir(rootDir)
		if err != nil {
			c.stats.Places.Record(0, indexstats.FileFailure(err, indexstats.ReadError))
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("error expanding %s root path: %s", channel, diagnostic.ErrorKind(err)))
			continue
		}

		for _, profileDir := range c.resolveFirefoxProfileDirsByRoot(ctx, resolvedRoot) {
			addProfileDir(profileDir)
		}
	}

	return profileDirs
}

// Both channels share profiles.ini. The last build that opened a profile
// identifies Nightly even for custom names and external profile directories.
func firefoxProfileChannel(dir string) firefoxChannel {
	data, _ := os.ReadFile(filepath.Join(dir, "compatibility.ini"))
	for line := range strings.Lines(string(data)) {
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "LastVersion" {
			continue
		}
		version, _, _ := strings.Cut(strings.TrimSpace(value), "_")
		if strings.HasSuffix(version, "a1") {
			return firefoxNightly
		}
		if version != "" {
			return firefoxRelease
		}
	}

	// A new or restored profile may not have compatibility metadata yet.
	name := strings.ToLower(filepath.Base(dir))
	_, suffix, found := strings.Cut(name, ".")
	if found {
		name = suffix
	}
	if name == "default-nightly" || strings.HasPrefix(name, "default-nightly-") {
		return firefoxNightly
	}
	return firefoxRelease
}

func (c *bookmarkScan) resolveFirefoxProfileDirsByRoot(ctx context.Context, rootDir string) []string {
	if _, err := os.ReadDir(rootDir); err != nil {
		if !os.IsNotExist(err) {
			c.stats.Places.Record(0, indexstats.FileFailure(err, indexstats.ReadError))
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("error reading Firefox root directory: %s", diagnostic.ErrorKind(err)))
		}
		return []string{}
	}

	var profileDirs []string
	seen := map[string]struct{}{}
	add := func(dir string) {
		if dir == "" {
			return
		}
		if _, ok := seen[dir]; ok {
			return
		}
		seen[dir] = struct{}{}
		profileDirs = append(profileDirs, dir)
	}

	// 1) Prefer profiles.ini because it contains the exact active profile locations.
	profilesIni := filepath.Join(rootDir, "profiles.ini")
	if dirs, err := c.parseFirefoxProfilesIni(profilesIni, rootDir); err == nil {
		for _, dir := range dirs {
			add(dir)
		}
	} else if !os.IsNotExist(err) {
		c.stats.Places.Record(0, indexstats.FileFailure(err, indexstats.ReadError))
	}

	// 2) Fallback scan common locations for profile folders that contain places.sqlite.
	for _, baseDir := range []string{rootDir, filepath.Join(rootDir, "Profiles")} {
		baseEntries, err := os.ReadDir(baseDir)
		if err != nil {
			if !os.IsNotExist(err) {
				c.stats.Places.Record(0, indexstats.FileFailure(err, indexstats.ReadError))
			}
			continue
		}
		for _, entry := range baseEntries {
			if !entry.IsDir() {
				continue
			}
			dir := filepath.Join(baseDir, entry.Name())
			info, err := os.Stat(filepath.Join(dir, "places.sqlite"))
			if err == nil && !info.IsDir() {
				add(dir)
			} else if err != nil && !os.IsNotExist(err) {
				c.stats.Places.Record(0, indexstats.FileFailure(err, indexstats.ReadError))
			}
		}
	}

	return profileDirs
}

func (c *bookmarkScan) parseFirefoxProfilesIni(profilesIniPath string, rootDir string) ([]string, error) {
	file, err := os.Open(profilesIniPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	type profileConfig struct {
		path       string
		isRelative bool
	}

	var result []string
	seen := map[string]struct{}{}
	currentSection := ""
	current := profileConfig{isRelative: true}

	flushCurrent := func() {
		if !strings.HasPrefix(currentSection, "Profile") {
			return
		}
		if strings.TrimSpace(current.path) == "" {
			return
		}

		profileDir := strings.TrimSpace(current.path)
		if current.isRelative && !filepath.IsAbs(profileDir) {
			profileDir = filepath.Join(rootDir, profileDir)
		}
		profileDir = filepath.Clean(profileDir)

		if _, ok := seen[profileDir]; ok {
			return
		}
		seen[profileDir] = struct{}{}
		result = append(result, profileDir)
	}

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flushCurrent()
			currentSection = strings.TrimSpace(line[1 : len(line)-1])
			current = profileConfig{isRelative: true}
			continue
		}

		if !strings.HasPrefix(currentSection, "Profile") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		switch strings.TrimSpace(strings.ToLower(key)) {
		case "path":
			current.path = strings.TrimSpace(value)
		case "isrelative":
			current.isRelative = strings.TrimSpace(value) != "0"
		}
	}

	if scannerErr := scanner.Err(); scannerErr != nil {
		return result, scannerErr
	}

	flushCurrent()
	return result, nil
}

func (c *bookmarkScan) loadFirefoxBookmarkFromPlacesFile(ctx context.Context, placesFile string) []Bookmark {
	if _, err := os.Stat(placesFile); os.IsNotExist(err) {
		c.stats.Places.Record(0, indexstats.NotFound)
		return []Bookmark{}
	}

	// Firefox can hold an exclusive lock for its entire lifetime. Query a private
	// copy so SQLite can recover the WAL without touching the browser's files.
	snapshotFile, cleanup, err := snapshotFirefoxPlacesFile(placesFile)
	if err != nil {
		c.stats.Places.Record(0, indexstats.FileFailure(err, indexstats.ReadError))
		util.GetLogger().Error(ctx, fmt.Sprintf("error snapshotting Firefox places database: %s", diagnostic.ErrorKind(err)))
		return []Bookmark{}
	}
	defer cleanup()

	db, err := sql.Open("sqlite3", snapshotFile+"?mode=rw&_busy_timeout=2000")
	if err != nil {
		c.stats.Places.Record(0, indexstats.FileFailure(err, indexstats.DatabaseError))
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("error opening Firefox places database: %s", firefoxPlacesErrorKind(err)))
		return []Bookmark{}
	}
	defer db.Close()

	rows, queryErr := db.Query(`
		SELECT b.title, p.url
		FROM moz_bookmarks b
		INNER JOIN moz_places p ON b.fk = p.id
		WHERE b.type = 1
		  AND p.url IS NOT NULL
		  AND p.url <> ''
	`)
	if queryErr != nil {
		c.stats.Places.Record(0, indexstats.FileFailure(queryErr, indexstats.DatabaseError))
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("error querying Firefox places database: %s", firefoxPlacesErrorKind(queryErr)))
		return []Bookmark{}
	}
	defer rows.Close()

	outcome := indexstats.Success
	var bookmarks []Bookmark
	for rows.Next() {
		var title sql.NullString
		var url sql.NullString
		if scanErr := rows.Scan(&title, &url); scanErr != nil {
			outcome = indexstats.DatabaseError
			continue
		}

		if !url.Valid {
			continue
		}

		trimmedURL := strings.TrimSpace(url.String)
		if trimmedURL == "" {
			continue
		}

		name := strings.TrimSpace(title.String)
		if name == "" {
			name = trimmedURL
		}

		icon := browserBookmarkIcon
		if cachedIcon, ok := system.GetWebsiteIconFromCacheOnly(ctx, trimmedURL); ok {
			icon = cachedIcon
		}

		bookmarks = append(bookmarks, Bookmark{
			Name: name,
			Url:  trimmedURL,
			Icon: icon,
		})
	}

	if rowsErr := rows.Err(); rowsErr != nil {
		outcome = indexstats.FileFailure(rowsErr, indexstats.DatabaseError)
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("error iterating Firefox places rows: %s", firefoxPlacesErrorKind(rowsErr)))
	}

	c.stats.Places.Record(len(bookmarks), outcome)
	return bookmarks
}

// firefoxPlacesErrorKind preserves SQLite's numeric reason without including database paths or values.
func firefoxPlacesErrorKind(err error) string {
	var dbErr sqlite3.Error
	if errors.As(err, &dbErr) {
		return fmt.Sprintf("sqlite(code=%d extended=%d)", dbErr.Code, dbErr.ExtendedCode)
	}
	return diagnostic.ErrorKind(err)
}
