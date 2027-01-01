package browserbookmark

import (
	"context"
	"crypto/md5"
	"fmt"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/network"
	"wox/plugin"
	"wox/plugin/system/browser_bookmark/indexstats"
	"wox/setting/definition"
	"wox/util"
	"wox/util/browser"
	"wox/util/imagecache"
	"wox/util/shell"
	"wox/util/websiteicon"
)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &BrowserBookmarkPlugin{})
}

var browserBookmarkIcon = icons.Get(icons.PluginBookmark)

const (
	browserBookmarkIndexBrowsersSettingKey = "indexBrowsers"
)

var browserBookmarkLoaders = map[string]func(*bookmarkScan, context.Context) []Bookmark{}

func registerBrowserBookmarkLoader(browserID string, loader func(*bookmarkScan, context.Context) []Bookmark) {
	if browserID == "" || loader == nil {
		return
	}
	browserBookmarkLoaders[browserID] = loader
}

type Bookmark struct {
	Name string
	Url  string
	Icon common.WoxImage
}

// Each reload gathers its diagnostics alongside the bookmarks it will publish.
type bookmarkScan struct {
	api   plugin.API
	stats indexstats.Summary
}

type BrowserBookmarkPlugin struct {
	indexSummary *indexstats.Summary
	api          plugin.API
	bookmarks    []Bookmark
	bookmarksMu  sync.RWMutex
}

func (c *BrowserBookmarkPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            common.BrowserBookmarkPluginID,
		Name:          "i18n:plugin_browser_bookmark_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/browser-bookmark.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_browser_bookmark_plugin_description",
		Icon:          browserBookmarkIcon.String(),
		Entry:         "",
		TriggerKeywords: []string{
			"*",
			"b",
		},
		Commands: []plugin.MetadataCommand{},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
		SettingDefinitions: c.getBrowserBookmarkSettingDefinitions(),
	}
}

func (c *BrowserBookmarkPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	c.api = initParams.API

	c.reloadBookmarks(ctx)

	c.api.OnSettingChanged(ctx, func(callbackCtx context.Context, key string, value string) {
		if key == browserBookmarkIndexBrowsersSettingKey {
			c.reloadBookmarks(callbackCtx)
		}
	})
}

func (c *BrowserBookmarkPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	var results []plugin.QueryResult
	bookmarks := c.getBookmarksSnapshot()
	loose := !query.IsGlobalQuery()
	if loose && len(bookmarks) == 0 && strings.TrimSpace(query.Search) == "" {
		return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{
			Title:    "i18n:plugin_browser_bookmark_empty",
			SubTitle: "i18n:plugin_browser_bookmark_empty_hint",
		}}
	}
	for _, b := range bookmarks {
		var bookmark = b
		isMatch, matchScore := matchBookmark(ctx, bookmark, query.Search, loose)
		if isMatch {
			icon := bookmarkResultIcon(ctx, bookmark.Url, bookmark.Icon)
			results = append(results, plugin.QueryResult{
				Title:       bookmark.Name,
				SubTitle:    bookmark.Url,
				Payloads:    []plugin.QueryResultPayload{{Type: plugin.ResultPayloadURL, URL: bookmark.Url, Title: bookmark.Name}},
				IdentityKey: bookmark.Url,
				Score:       matchScore,
				Icon:        icon,
				Restore: &plugin.QueryResultRestore{
					Data: common.ContextData{
						"name": bookmark.Name,
						"url":  bookmark.Url,
					},
				},
				Actions: []plugin.QueryResultAction{
					{
						Name: "i18n:plugin_browser_bookmark_open_in_browser",
						Icon: icons.Get(icons.ActionOpen),
						Action: func(ctx context.Context, actionContext plugin.ActionContext) {
							shell.Open(bookmark.Url)
						},
					},
				},
			})
		}
	}

	return plugin.NewQueryResponse(results)
}

// matchBookmark keeps global search strict so bookmarks do not flood every query.
// Command search drops the score floor and matches each query word against title or URL.
func matchBookmark(ctx context.Context, bookmark Bookmark, search string, loose bool) (bool, int64) {
	search = strings.TrimSpace(search)
	if search == "" {
		return loose, 5
	}

	minMatchScore := int64(50)
	if loose {
		minMatchScore = 0
	}

	isNameMatch, nameScore := plugin.IsStringMatchScore(ctx, bookmark.Name, search)
	if isNameMatch && nameScore >= minMatchScore {
		return true, nameScore
	}

	if !loose {
		if !strings.Contains(bookmark.Url, search) {
			return false, 0
		}
		isUrlMatch, urlScore := plugin.IsStringMatchScoreNoPinYin(ctx, bookmark.Url, search)
		if isUrlMatch && urlScore >= minMatchScore {
			return true, urlScore
		}
		return false, 0
	}

	var urlScore int64
	for _, token := range strings.Fields(search) {
		isUrlMatch, tokenScore := plugin.IsStringMatchScoreNoPinYin(ctx, bookmark.Url, token)
		if !isUrlMatch {
			return false, 0
		}
		urlScore += tokenScore
	}
	return true, urlScore
}

func (c *BrowserBookmarkPlugin) reloadBookmarks(ctx context.Context) {
	bookmarks := c.indexBookmarks(ctx, c.getSelectedBookmarkBrowsers(ctx))

	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("loaded %d bookmarks", len(bookmarks)))

	// Prefetch all bookmark favicons in background without blocking
	urls := make([]string, 0, len(bookmarks))
	for _, b := range bookmarks {
		urls = append(urls, b.Url)
	}
	util.Go(ctx, "prefetch bookmark favicons", func() { c.prefetchWebsiteIcons(ctx, urls) })
}

// PrefetchWebsiteIcons downloads favicons for given URLs in background using Google's service.
// - Deduplicates by hostname
// - Skips if cache already exists
// - Uses short timeout per request
func (c *BrowserBookmarkPlugin) prefetchWebsiteIcons(ctx context.Context, urls []string) {
	if network.IsOffline() {
		return
	}
	// build unique hostnames
	domainSet := map[string]struct{}{}
	for _, raw := range urls {
		if u, err := url.Parse(raw); err == nil {
			if u.Hostname() != "" {
				domainSet[u.Hostname()] = struct{}{}
			}
		}
	}

	jobs := make(chan string, len(domainSet))
	workerCount := 8
	for i := 0; i < workerCount; i++ {
		util.Go(ctx, "prefetch favicon worker", func() {
			for domain := range jobs {
				// compute both http/https cache paths to keep key consistent with getWebsiteIconFromCacheOnly()
				httpKey := "http://" + domain
				httpsKey := "https://" + domain
				httpCache := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("website_icon_%s.png", fmt.Sprintf("%x", md5.Sum([]byte(httpKey)))))
				httpsCache := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("website_icon_%s.png", fmt.Sprintf("%x", md5.Sum([]byte(httpsKey)))))

				httpInfo, httpErr := os.Stat(httpCache)
				httpsInfo, httpsErr := os.Stat(httpsCache)
				if httpErr == nil {
					imagecache.Touch(ctx, httpCache, httpInfo)
				}
				if httpsErr == nil {
					imagecache.Touch(ctx, httpsCache, httpsInfo)
				}
				if httpErr == nil && httpsErr == nil {
					continue
				}

				if network.IsOffline() {
					return
				}
				googleFaviconURL := fmt.Sprintf("https://www.google.com/s2/favicons?sz=96&domain_url=%s", url.QueryEscape(domain))
				// ensure https cache
				if os.IsNotExist(httpsErr) {
					gctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
					_ = util.HttpDownload(gctx, googleFaviconURL, httpsCache)
					cancel()
				}
				// ensure http cache (copy from https if available; otherwise download again)
				if os.IsNotExist(httpErr) {
					if _, ok := os.Stat(httpsCache); ok == nil {
						if data, readErr := os.ReadFile(httpsCache); readErr == nil {
							_ = os.WriteFile(httpCache, data, os.ModePerm)
						}
					} else {
						gctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
						_ = util.HttpDownload(gctx, googleFaviconURL, httpCache)
						cancel()
					}
				}
			}
		})
	}
	for d := range domainSet {
		jobs <- d
	}
	close(jobs)
}

func (c *BrowserBookmarkPlugin) getBookmarksSnapshot() []Bookmark {
	c.bookmarksMu.RLock()
	defer c.bookmarksMu.RUnlock()

	return append([]Bookmark(nil), c.bookmarks...)
}

// Index and publish one completed scan so feedback always describes the searchable snapshot.
func (c *BrowserBookmarkPlugin) indexBookmarks(ctx context.Context, selectedBrowsers []string) []Bookmark {
	scan := bookmarkScan{api: c.api}
	var bookmarks []Bookmark

	for _, browserID := range selectedBrowsers {
		loader, ok := browserBookmarkLoaders[browserID]
		if !ok {
			continue
		}
		bookmarks = append(bookmarks, loader(&scan, ctx)...)
	}

	bookmarks = c.removeDuplicateBookmarks(bookmarks)
	c.bookmarksMu.Lock()
	c.bookmarks = bookmarks
	summary := scan.stats
	c.indexSummary = &summary
	c.bookmarksMu.Unlock()
	return bookmarks
}

// BookmarkIndexSummary returns a detached copy; nil means no scan has completed.
func (c *BrowserBookmarkPlugin) BookmarkIndexSummary() *indexstats.Summary {
	c.bookmarksMu.RLock()
	defer c.bookmarksMu.RUnlock()
	if c.indexSummary == nil {
		return nil
	}
	summary := *c.indexSummary
	return &summary
}

func (c *BrowserBookmarkPlugin) getSelectedBookmarkBrowsers(ctx context.Context) []string {
	installedBrowsers := c.getBookmarkIndexableInstalledBrowsers()
	settingValue := strings.TrimSpace(c.api.GetSetting(ctx, browserBookmarkIndexBrowsersSettingKey))
	return c.resolveSelectedBookmarkBrowsers(settingValue, installedBrowsers)
}

func (c *BrowserBookmarkPlugin) getBrowserBookmarkSettingDefinitions() []definition.PluginSettingDefinitionItem {
	indexableInstalledBrowsers := c.getBookmarkIndexableInstalledBrowsers()
	if len(indexableInstalledBrowsers) == 0 {
		return nil
	}

	settings := []definition.PluginSettingDefinitionItem{
		{
			Type:               definition.PluginSettingDefinitionTypeSelect,
			IsPlatformSpecific: true,
			Value: &definition.PluginSettingValueSelect{
				Key:          browserBookmarkIndexBrowsersSettingKey,
				Label:        "i18n:plugin_browser_bookmark_index_browsers",
				Tooltip:      "i18n:plugin_browser_bookmark_index_browsers_tooltip",
				DefaultValue: definition.PluginSettingValueSelectOptionValueSelectAll,
				IsMulti:      true,
				Options:      c.getBookmarkIndexBrowserOptions(indexableInstalledBrowsers),
			},
		},
	}

	return settings
}

func (c *BrowserBookmarkPlugin) getBookmarkIndexBrowserOptions(installedBrowsers []browser.BrowserOption) []definition.PluginSettingValueSelectOption {
	options := []definition.PluginSettingValueSelectOption{
		{
			Label:       "i18n:plugin_browser_bookmark_index_browsers_all",
			Value:       definition.PluginSettingValueSelectOptionValueSelectAll,
			Icon:        icons.Get(icons.PluginBrowser),
			IsSelectAll: true,
		},
	}

	for _, localBrowser := range installedBrowsers {
		options = append(options, definition.PluginSettingValueSelectOption{
			Label: localBrowser.Label,
			Value: localBrowser.ID,
			Icon:  localBrowser.Icon,
		})
	}

	return options
}

func (c *BrowserBookmarkPlugin) getBookmarkIndexableInstalledBrowsers() []browser.BrowserOption {
	installed := browser.GetInstalledBrowsers()
	if util.IsLinux() {
		// Flatpak browsers need not expose an executable on the host PATH.
		for _, option := range browser.SupportedBrowsers {
			for _, root := range getLinuxBookmarkRootDirs(option.ID) {
				resolvedRoot, err := util.ExpandHomeDir(root)
				if err == nil && util.IsDirExists(resolvedRoot) {
					installed = append(installed, option)
					break
				}
			}
		}
	}
	return c.bookmarkBrowserOptions(installed)
}

// Preserve the canonical order and expose only browsers with a bookmark reader.
func (c *BrowserBookmarkPlugin) bookmarkBrowserOptions(installed []browser.BrowserOption) []browser.BrowserOption {
	available := make(map[string]browser.BrowserOption)
	for _, option := range installed {
		if isFirefoxNightlyBrowser(option) {
			// Multiple installations share one profile registry. Keep the setting
			// independent of the installation-specific Windows registry key.
			option.ID = firefoxNightlyBookmarkID
		}
		available[option.ID] = option
	}

	var browsers []browser.BrowserOption
	for _, localBrowser := range browser.SupportedBrowsers {
		if _, ok := available[localBrowser.ID]; ok && c.isBookmarkIndexableBrowser(localBrowser.ID) {
			browsers = append(browsers, localBrowser)
		}
		if localBrowser.ID == browser.BrowserIDFirefox {
			if nightly, ok := available[firefoxNightlyBookmarkID]; ok {
				browsers = append(browsers, nightly)
			}
		}
	}

	return browsers
}

func (c *BrowserBookmarkPlugin) isBookmarkIndexableBrowser(browserID string) bool {
	_, ok := browserBookmarkLoaders[browserID]
	return ok
}

func (c *BrowserBookmarkPlugin) resolveSelectedBookmarkBrowsers(settingValue string, installedBrowsers []browser.BrowserOption) []string {
	if len(installedBrowsers) == 0 {
		return nil
	}

	selectedSet := map[string]struct{}{}
	for _, rawValue := range strings.Split(settingValue, ",") {
		normalized := browser.NormalizeBrowserID(rawValue)
		if normalized == "" {
			continue
		}
		if normalized == definition.PluginSettingValueSelectOptionValueSelectAll {
			return c.getBrowserIDs(installedBrowsers)
		}
		selectedSet[normalized] = struct{}{}
	}

	if len(selectedSet) == 0 {
		return c.getBrowserIDs(installedBrowsers)
	}

	var selected []string
	for _, localBrowser := range installedBrowsers {
		if _, ok := selectedSet[localBrowser.ID]; ok {
			selected = append(selected, localBrowser.ID)
		}
	}

	if len(selected) == 0 {
		return c.getBrowserIDs(installedBrowsers)
	}

	return selected
}

func (c *BrowserBookmarkPlugin) getBrowserIDs(installedBrowsers []browser.BrowserOption) []string {
	var browserIDs []string
	for _, localBrowser := range installedBrowsers {
		browserIDs = append(browserIDs, localBrowser.ID)
	}
	return browserIDs
}

// removeDuplicateBookmarks removes duplicate bookmarks based on name and url
func (c *BrowserBookmarkPlugin) removeDuplicateBookmarks(bookmarks []Bookmark) []Bookmark {
	seen := make(map[string]bool)
	var result []Bookmark

	for _, bookmark := range bookmarks {
		// Create a unique key based on name and url
		key := bookmark.Name + "|" + bookmark.Url

		if !seen[key] {
			seen[key] = true
			result = append(result, bookmark)
		}
	}

	return result
}

// Saved bindings can refer to another device. Never stat their icon paths.
func bookmarkResultIcon(ctx context.Context, url string, fallback common.WoxImage) common.WoxImage {
	if icon, ok := websiteicon.Cached(ctx, url); ok {
		return icon
	}
	if !fallback.IsDeviceLocal() && !fallback.IsEmpty() {
		return fallback
	}
	return browserBookmarkIcon
}

// RestoreQueryResult rebuilds a bookmark result when the bookmark still exists.
func (c *BrowserBookmarkPlugin) RestoreQueryResult(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	name := request.Data["name"]
	url := request.Data["url"]
	if url == "" {
		url = request.IdentityKey
	}
	if url == "" {
		return nil, fmt.Errorf("empty url in restore data")
	}

	// Check if bookmark still exists in current bookmarks
	found := false
	for _, bookmark := range c.getBookmarksSnapshot() {
		if bookmark.Url == url && (name == "" || bookmark.Name == name) {
			name = bookmark.Name
			found = true
			break
		}
	}

	if !found {
		return nil, fmt.Errorf("bookmark no longer exists: %s", name)
	}

	icon := bookmarkResultIcon(ctx, url, request.Icon)

	result := &plugin.QueryResult{
		Title:       name,
		SubTitle:    url,
		Payloads:    []plugin.QueryResultPayload{{Type: plugin.ResultPayloadURL, URL: url, Title: name}},
		IdentityKey: url,
		Icon:        icon,
		Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"name": name, "url": url}},
		Actions: []plugin.QueryResultAction{
			{
				Name: "i18n:plugin_browser_bookmark_open_in_browser",
				Icon: icons.Get(icons.ActionOpen),
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					shell.Open(url)
				},
			},
		},
	}

	return result, nil
}
