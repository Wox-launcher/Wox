package browserbookmark

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"wox/plugin/system/browser_bookmark/indexstats"
	"wox/util"
	"wox/util/browser"
	"wox/util/diagnostic"

	"howett.net/plist"
)

type safariBookmarkType string

const (
	safariBookmarkList safariBookmarkType = "WebBookmarkTypeList"
	safariBookmarkLeaf safariBookmarkType = "WebBookmarkTypeLeaf"
)

type safariBookmarkNode struct {
	Type     safariBookmarkType   `plist:"WebBookmarkType"`
	Title    string               `plist:"Title"`
	URL      string               `plist:"URLString"`
	Children []safariBookmarkNode `plist:"Children"`
	URI      struct {
		Title string `plist:"title"`
	} `plist:"URIDictionary"`
}

func init() {
	registerBrowserBookmarkLoader(browser.BrowserIDSafari, func(c *bookmarkScan, ctx context.Context) []Bookmark {
		return c.loadSafariBookmarks(ctx)
	})
}

// loadSafariBookmarks reads the current user's Safari bookmarks and reports macOS access failures.
func (c *bookmarkScan) loadSafariBookmarks(ctx context.Context) []Bookmark {
	home, err := os.UserHomeDir()
	if err != nil {
		c.stats.Safari.Record(0, indexstats.ReadError)
		util.GetLogger().Warn(ctx, fmt.Sprintf("cannot locate Safari bookmarks: %s", diagnostic.ErrorKind(err)))
		return nil
	}

	bookmarks, outcome, err := readSafariBookmarks(filepath.Join(home, "Library", "Safari", "Bookmarks.plist"))
	c.stats.Safari.Record(len(bookmarks), outcome)
	switch outcome {
	case indexstats.Success:
		return bookmarks
	case indexstats.NotFound:
		return nil
	case indexstats.PermissionDenied:
		util.GetLogger().Warn(ctx, fmt.Sprintf("cannot read Safari bookmarks: %s. Grant Wox Full Disk Access and restart it", diagnostic.ErrorKind(err)))
	default:
		util.GetLogger().Warn(ctx, fmt.Sprintf("cannot load Safari bookmarks: %s", diagnostic.ErrorKind(err)))
	}
	return nil
}

// readSafariBookmarks flattens the bookmark tree while skipping Safari's system Reading List folder.
func readSafariBookmarks(path string) ([]Bookmark, indexstats.Failure, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, indexstats.FileFailure(err, indexstats.ReadError), err
	}
	var root safariBookmarkNode
	if _, err := plist.Unmarshal(data, &root); err != nil {
		return nil, indexstats.InvalidPlist, fmt.Errorf("parse Safari bookmark plist: %w", err)
	}

	var bookmarks []Bookmark
	for _, child := range root.Children {
		if child.Type == safariBookmarkList && child.Title == "com.apple.ReadingList" {
			continue
		}
		child.appendBookmarks(&bookmarks)
	}
	return bookmarks, indexstats.Success, nil
}

// appendBookmarks visits folders in Safari order and uses the URL for untitled bookmarks.
func (node safariBookmarkNode) appendBookmarks(bookmarks *[]Bookmark) {
	switch node.Type {
	case safariBookmarkList:
		for _, child := range node.Children {
			child.appendBookmarks(bookmarks)
		}
	case safariBookmarkLeaf:
		url := strings.TrimSpace(node.URL)
		if url == "" {
			return
		}
		name := strings.TrimSpace(node.URI.Title)
		if name == "" {
			name = url
		}
		*bookmarks = append(*bookmarks, Bookmark{Name: name, Url: url, Icon: browserBookmarkIcon})
	}
}
