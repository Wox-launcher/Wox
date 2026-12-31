package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/internal/localipc"
	"wox/plugin"
	"wox/plugin/system"
	"wox/plugin/system/browser/bridge"
	"wox/setting/definition"
	"wox/util"
	"wox/util/browser"
	"wox/util/diagnostic"

	"github.com/samber/lo"
)

var browserIcon = icons.Get(icons.PluginBrowser)

const (
	browserConnectionSetting       = "connectBrowserExtension"
	browserConnectionStatusSetting = "connectBrowserExtensionStatus"
)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &BrowserPlugin{})
}

type BrowserPlugin struct {
	api          plugin.API
	sessions     *util.HashMap[*browserSession, struct{}]
	sessionsOnce sync.Once
	server       net.Listener
	acceptDone   chan struct{}
	workers      sync.WaitGroup
	initialized  bool
	serverMu     sync.Mutex

	openedTabs []browserTab
	activeTab  browserTab
	tabsMu     sync.RWMutex
}

type browserMethod string

const (
	browserHello browserMethod = "hello"
	browserTabs  browserMethod = "tabs"
)

type browserMessage struct {
	Method browserMethod   `json:"method"`
	Data   json.RawMessage `json:"data"`
}

type browserSession struct {
	conn      net.Conn
	writeMu   sync.Mutex
	metaMu    sync.RWMutex
	browserID string
	tabs      []browserTab
}

// A timeout prevents a stalled extension from blocking tab actions in other browsers.
func (s *browserSession) writeText(msg []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.conn.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return err
	}
	return bridge.WriteMessage(s.conn, msg)
}

func (s *browserSession) ready() bool {
	s.metaMu.RLock()
	defer s.metaMu.RUnlock()
	return s.browserID != ""
}

func (s *browserSession) getTabs() []browserTab {
	s.metaMu.RLock()
	defer s.metaMu.RUnlock()
	return append([]browserTab(nil), s.tabs...)
}

func (s *browserSession) setTabs(tabs []browserTab) {
	s.metaMu.Lock()
	s.tabs = tabs
	s.metaMu.Unlock()
}

func (c *BrowserPlugin) sessionMap() *util.HashMap[*browserSession, struct{}] {
	c.sessionsOnce.Do(func() {
		c.sessions = util.NewHashMap[*browserSession, struct{}]()
	})
	return c.sessions
}

type browserTab struct {
	TabId       int    `json:"tabId"`
	WindowId    int    `json:"windowId"`
	TabIndex    int    `json:"tabIndex"`
	Title       string `json:"title"`
	Url         string `json:"url"`
	Pinned      bool   `json:"pinned"`
	Highlighted bool   `json:"highlighted"`
	Browser     string `json:"browser"`
	session     *browserSession
}

func (c *BrowserPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            common.BrowserPluginID,
		Name:          "i18n:plugin_browser_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/browser.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_browser_plugin_description",
		Icon:          browserIcon.String(),
		Entry:         "",
		TriggerKeywords: []string{
			"*", "browser",
		},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
		Features: []plugin.MetadataFeature{
			{
				Name: plugin.MetadataFeatureQueryEnv,
				Params: map[string]any{
					"requireActiveWindowName": "true",
					"requireActiveBrowserUrl": "true",
				},
			},
		},
		SettingDefinitions: []definition.PluginSettingDefinitionItem{
			{
				Type: definition.PluginSettingDefinitionTypeCheckBox,
				Value: &definition.PluginSettingValueCheckBox{
					Key:          browserConnectionSetting,
					DefaultValue: "false",
					Label:        "i18n:plugin_browser_connect_extension",
					Tooltip:      "i18n:plugin_browser_connect_extension_tooltip",
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeDynamic,
				Value: &definition.PluginSettingValueDynamic{
					Key: browserConnectionStatusSetting,
				},
			},
		},
	}
}

func (c *BrowserPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	c.serverMu.Lock()
	c.api = initParams.API
	c.initialized = true
	var startErr error
	if enabled, _ := c.GetSettingOverride(ctx, browserConnectionSetting); enabled == "true" {
		startErr = c.startBridge(ctx)
	}
	c.serverMu.Unlock()
	if startErr != nil {
		c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_browser_connection_error"), startErr)})
	}
	c.api.OnGetDynamicSetting(ctx, c.connectionStatus)
	c.api.OnUnload(ctx, func(callbackCtx context.Context) {
		c.serverMu.Lock()
		defer c.serverMu.Unlock()
		c.initialized = false
		if c.server == nil {
			return
		}
		c.stopBridge()
		// While the plugin is unloaded the browser can retry without spawning Wox.
		dir, err := util.ResolveWoxDataDirectory()
		if err == nil {
			var warnings []error
			warnings, err = bridge.UpdateRegistration(dir, false)
			for _, warn := range warnings {
				util.GetLogger().Warn(callbackCtx, "skipped browser native messaging cleanup: "+warn.Error())
			}
		}
		if err != nil {
			util.GetLogger().Warn(callbackCtx, "could not unregister browser integration: "+diagnostic.ErrorKind(err))
		}
	})
}

// connectionStatus explains why automatic native messaging registration cannot cover detected browsers.
func (c *BrowserPlugin) connectionStatus(ctx context.Context, key string) definition.PluginSettingDefinitionItem {
	if key != browserConnectionStatusSetting {
		return definition.PluginSettingDefinitionItem{}
	}
	if enabled, _ := c.GetSettingOverride(ctx, browserConnectionSetting); enabled != "true" {
		return definition.PluginSettingDefinitionItem{}
	}
	issue := bridge.InspectRegistration()
	if issue == bridge.RegistrationIssueNone {
		return definition.PluginSettingDefinitionItem{}
	}
	return definition.PluginSettingDefinitionItem{
		Type: definition.PluginSettingDefinitionTypeLabel,
		Value: &definition.PluginSettingValueLabel{
			Content: "i18n:plugin_browser_connection_status_" + string(issue),
		},
	}
}

// The opt-in belongs to this Wox installation, including when the plugin is disabled.
func (c *BrowserPlugin) GetSettingOverride(_ context.Context, key string) (string, bool) {
	if key != browserConnectionSetting {
		return "", false
	}
	dir, err := util.ResolveWoxDataDirectory()
	if err != nil {
		return "false", true
	}
	_, err = os.Stat(filepath.Join(dir, "browser-extension.enabled"))
	return strconv.FormatBool(err == nil), true
}

// Persist the opt-in only after host registration and the private listener succeed.
func (c *BrowserPlugin) HandleSettingUpdate(ctx context.Context, key, value string) (bool, error) {
	if key != browserConnectionSetting {
		return false, nil
	}
	if value != "true" && value != "false" {
		return true, errors.New("invalid browser connection setting")
	}
	c.serverMu.Lock()
	defer c.serverMu.Unlock()
	dir, err := util.ResolveWoxDataDirectory()
	if err != nil {
		return true, err
	}
	path := filepath.Join(dir, "browser-extension.enabled")
	if value == "true" {
		if c.initialized {
			if err := c.startBridge(ctx); err != nil {
				return true, err
			}
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			c.stopBridge()
			_, cleanupErr := bridge.UpdateRegistration(dir, false)
			return true, errors.Join(err, cleanupErr)
		}
		return true, nil
	}
	c.stopBridge()
	err = os.Remove(path)
	if os.IsNotExist(err) {
		err = nil
	}
	warnings, unregErr := bridge.UpdateRegistration(dir, false)
	for _, warn := range warnings {
		util.GetLogger().Warn(ctx, "skipped browser native messaging cleanup: "+warn.Error())
	}
	return true, errors.Join(err, unregErr)
}

// Browser-internal pages, local files and data URLs should not become web actions.
func tabPayloads(raw, title string) []plugin.QueryResultPayload {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil
	}
	return []plugin.QueryResultPayload{{Type: plugin.ResultPayloadURL, URL: raw, Title: title}}
}

func (c *BrowserPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	var results []plugin.QueryResult
	// only show results when the active window is a browser in global query
	isInBrowser := browser.IsBrowserWindowName(query.Env.ActiveWindowTitle)
	if query.IsGlobalQuery() && !isInBrowser {
		return plugin.NewQueryResponse(results)
	}

	c.tabsMu.RLock()
	tabs := append([]browserTab(nil), c.openedTabs...)
	c.tabsMu.RUnlock()
	if !query.IsGlobalQuery() && len(tabs) == 0 && strings.TrimSpace(query.Search) == "" {
		return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{
			Title:    "i18n:plugin_browser_no_tabs",
			SubTitle: "i18n:plugin_browser_no_tabs_hint",
		}}
	}

	for _, tab := range tabs {
		isTitleMatched, titleScore := plugin.IsStringMatchScore(ctx, tab.Title, query.Search)
		isUrlMatched, urlScore := strings.Contains(tab.Url, query.Search), int64(1)
		if !isTitleMatched && !isUrlMatched {
			continue
		}

		browserIcon := browser.IconForBrowserID(tab.Browser)
		icon := browserIcon
		if tabIcon, err := system.GetWebsiteIconWithCache(ctx, tab.Url); err == nil {
			icon = browserIcon.Overlay(tabIcon, 0.4, 0.6, 0.6)
		}

		results = append(results, plugin.QueryResult{
			Title:       tab.Title,
			SubTitle:    tab.Url,
			Score:       util.MaxInt64(titleScore, urlScore),
			IdentityKey: tab.Url,
			Payloads:    tabPayloads(tab.Url, tab.Title),
			Icon:        icon,
			Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"url": tab.Url, "title": tab.Title}},
			Actions: []plugin.QueryResultAction{
				{
					Name: "i18n:plugin_browser_open_tab",
					Icon: icons.Get(icons.ActionOpen),
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						msg := []byte(fmt.Sprintf(`{"method":"highlightTab","data":{"tabId":%d,"windowId":%d,"tabIndex":%d}}`, tab.TabId, tab.WindowId, tab.TabIndex))
						if tab.session != nil {
							_ = tab.session.writeText(msg)
							return
						}
						_ = c.broadcast(msg)
					},
				},
			},
		})
	}

	return plugin.NewQueryResponse(results)
}

// startBridge and stopBridge run under serverMu; the accept loop owns worker creation.
func (c *BrowserPlugin) startBridge(ctx context.Context) error {
	if c.server != nil {
		return nil
	}
	dir, err := util.ResolveWoxDataDirectory()
	if err != nil {
		return err
	}
	listener, err := localipc.Listen(dir, bridge.Name)
	if err != nil {
		return err
	}
	warnings, err := bridge.UpdateRegistration(dir, true)
	if err != nil {
		listener.Close()
		_, cleanupErr := bridge.UpdateRegistration(dir, false)
		return errors.Join(err, cleanupErr)
	}
	for _, warn := range warnings {
		util.GetLogger().Warn(ctx, "skipped browser native messaging registration: "+warn.Error())
	}
	c.serve(ctx, listener)
	return nil
}

// Register each connection before starting the reader, so shutdown sees pending handshakes too.
func (c *BrowserPlugin) serve(ctx context.Context, listener net.Listener) {
	c.server = listener
	done := make(chan struct{})
	c.acceptDone = done
	util.Go(ctx, "accept browser extensions", func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			s := &browserSession{conn: conn}
			c.sessionMap().Store(s, struct{}{})
			c.workers.Add(1)
			util.Go(ctx, "browser extension session", func() {
				defer c.workers.Done()
				defer func() {
					conn.Close()
					c.sessionMap().Delete(s)
					c.refreshOpenedTabs()
				}()
				c.serveSession(s)
			})
		}
	})
}

// Stop accepting before waiting for workers, including requests already accepted during shutdown.
func (c *BrowserPlugin) stopBridge() {
	if c.server == nil {
		return
	}
	c.server.Close()
	<-c.acceptDone
	for _, session := range c.sessionMap().Keys() {
		session.conn.Close()
	}
	c.workers.Wait()
	c.server = nil
}

// The ready reply confirms the extension has reached the running plugin through the native host.
func (c *BrowserPlugin) serveSession(s *browserSession) {
	_ = s.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		raw, err := bridge.ReadMessage(s.conn)
		if err != nil {
			return
		}
		var msg browserMessage
		if json.Unmarshal(raw, &msg) != nil {
			return
		}
		if s.browserID == "" {
			var id string
			if msg.Method != browserHello || json.Unmarshal(msg.Data, &id) != nil {
				return
			}
			switch id {
			case browser.BrowserIDChrome, browser.BrowserIDFirefox, browser.BrowserIDEdge, browser.BrowserIDOpera, browser.BrowserIDBrave, browser.BrowserIDChromium:
			default:
				return
			}
			s.metaMu.Lock()
			s.browserID = id
			s.metaMu.Unlock()
			if s.writeText([]byte(`{"method":"ready"}`)) != nil {
				return
			}
			_ = s.conn.SetReadDeadline(time.Time{})
			continue
		}
		if msg.Method == browserTabs {
			c.onUpdateTabs(util.NewTraceContext(), s, msg.Data)
		}
	}
}

// Snapshot the sessions before writing: a slow client must not hold the registry lock.
func (c *BrowserPlugin) broadcast(msg []byte) error {
	sent := false
	var errs []error
	for _, session := range c.sessionMap().Keys() {
		if session.ready() {
			sent = true
			if err := session.writeText(msg); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if !sent {
		return errors.New("browser extension is disconnected")
	}
	return errors.Join(errs...)
}

func (c *BrowserPlugin) onUpdateTabs(ctx context.Context, s *browserSession, data json.RawMessage) {
	var tabs []browserTab
	err := json.Unmarshal(data, &tabs)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to unmarshal tabs: %s", diagnostic.ErrorKind(err)))
		return
	}

	browserID := s.browserID
	for i := range tabs {
		tabs[i].Browser = browserID
		tabs[i].session = s
	}

	activeTab, exist := lo.Find(tabs, func(tab browserTab) bool {
		return tab.Highlighted
	})
	if exist {
		c.tabsMu.Lock()
		c.activeTab = activeTab
		plugin.GetPluginManager().SetActiveBrowserUrl(activeTab.Url)
		c.tabsMu.Unlock()
	}

	//remove duplicate tabs
	uniqueTabs := lo.UniqBy(tabs, func(tab browserTab) string {
		return fmt.Sprintf("%s|%d|%d|%s", tab.Browser, tab.WindowId, tab.TabId, tab.Url)
	})
	// filter invalid tabs
	filtered := lo.Filter(uniqueTabs, func(tab browserTab, _ int) bool {
		return tab.Url != ""
	})
	s.setTabs(filtered)
	c.refreshOpenedTabs()

	util.Go(ctx, "index browser icons", func() {
		for _, tab := range filtered {
			system.GetWebsiteIconWithCache(ctx, tab.Url)
		}
	})
}

func (c *BrowserPlugin) refreshOpenedTabs() {
	c.tabsMu.Lock()
	defer c.tabsMu.Unlock()
	var merged []browserTab
	c.sessionMap().Range(func(sess *browserSession, _ struct{}) bool {
		merged = append(merged, sess.getTabs()...)
		return true
	})
	uniqueTabs := lo.UniqBy(merged, func(tab browserTab) string {
		return fmt.Sprintf("%s|%d|%d|%s", tab.Browser, tab.WindowId, tab.TabId, tab.Url)
	})
	c.openedTabs = uniqueTabs
	if c.activeTab.session != nil && c.sessionMap().NotExist(c.activeTab.session) {
		c.activeTab = browserTab{}
		plugin.GetPluginManager().SetActiveBrowserUrl("")
	}
}

// GetOpenedTabUrls returns the URLs of currently open tabs reported by the
// browser extension. Returns nil when no tabs have been reported.
func (c *BrowserPlugin) GetOpenedTabUrls() []string {
	c.tabsMu.RLock()
	defer c.tabsMu.RUnlock()
	urls := make([]string, len(c.openedTabs))
	for i, tab := range c.openedTabs {
		urls[i] = tab.Url
	}
	return urls
}

// GetOpenedTabs returns the full tab info (tabId, windowId, tabIndex, url)
// for currently open tabs reported by the browser extension.
func (c *BrowserPlugin) GetOpenedTabs() []browser.TabInfo {
	c.tabsMu.RLock()
	defer c.tabsMu.RUnlock()
	tabs := make([]browser.TabInfo, len(c.openedTabs))
	for i, tab := range c.openedTabs {
		tabs[i] = browser.TabInfo{TabId: tab.TabId, WindowId: tab.WindowId, TabIndex: tab.TabIndex, Url: tab.Url, Browser: tab.Browser}
	}
	return tabs
}

// IsExtensionConnected reports a completed native handshake.
func (c *BrowserPlugin) IsExtensionConnected() bool {
	ready := false
	c.sessionMap().Range(func(s *browserSession, _ struct{}) bool {
		ready = s.ready()
		return !ready
	})
	return ready
}

// OpenUrlViaExtension sends an openUrl command to the browser extension so it
// creates a new tab with the given URL. This opens the tab inside the already
// running browser instance instead of launching a new process.
func (c *BrowserPlugin) OpenUrlViaExtension(url string) error {
	msg := fmt.Sprintf(`{"method":"openUrl","data":%s}`, mustJSONString(url))
	return c.broadcast([]byte(msg))
}

// HighlightTab sends a highlightTab command to the browser extension so it
// switches focus to the specified tab within the specified window.
func (c *BrowserPlugin) HighlightTab(tabId, windowId, tabIndex int) error {
	msg := fmt.Sprintf(`{"method":"highlightTab","data":{"tabId":%d,"windowId":%d,"tabIndex":%d}}`, tabId, windowId, tabIndex)
	c.tabsMu.RLock()
	for _, tab := range c.openedTabs {
		if tab.TabId == tabId && tab.WindowId == windowId && tab.TabIndex == tabIndex && tab.session != nil {
			session := tab.session
			c.tabsMu.RUnlock()
			return session.writeText([]byte(msg))
		}
	}
	c.tabsMu.RUnlock()
	return c.broadcast([]byte(msg))
}

// mustJSONString encodes a string as a JSON string literal (with surrounding
// quotes and proper escaping). Panics if the string cannot be encoded, which
// only happens for invalid surrogate pairs — not possible in normal use.
func mustJSONString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

// RestoreQueryResult highlights a still-open tab or opens the stored URL.
func (c *BrowserPlugin) RestoreQueryResult(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	url := strings.TrimSpace(request.Data["url"])
	if url == "" {
		url = strings.TrimSpace(request.IdentityKey)
	}
	if url == "" {
		return nil, fmt.Errorf("empty browser url in restore data")
	}
	title := strings.TrimSpace(request.Data["title"])
	c.tabsMu.RLock()
	tabs := append([]browserTab(nil), c.openedTabs...)
	c.tabsMu.RUnlock()
	for _, tab := range tabs {
		if tab.Url != url {
			continue
		}
		current := tab
		browserIcon := browser.IconForBrowserID(current.Browser)
		icon := browserIcon
		if tabIcon, err := system.GetWebsiteIconWithCache(ctx, current.Url); err == nil {
			icon = browserIcon.Overlay(tabIcon, 0.4, 0.6, 0.6)
		}
		result := plugin.QueryResult{
			Title:       current.Title,
			SubTitle:    current.Url,
			IdentityKey: current.Url,
			Payloads:    tabPayloads(current.Url, current.Title),
			Icon:        icon,
			Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"url": current.Url, "title": current.Title}},
			Actions: []plugin.QueryResultAction{
				{
					Name: "i18n:plugin_browser_open_tab",
					Icon: icons.Get(icons.ActionOpen),
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						msg := []byte(fmt.Sprintf(`{"method":"highlightTab","data":{"tabId":%d,"windowId":%d,"tabIndex":%d}}`, current.TabId, current.WindowId, current.TabIndex))
						if current.session != nil {
							_ = current.session.writeText(msg)
							return
						}
						_ = c.broadcast(msg)
					},
				},
			},
		}
		return &result, nil
	}
	if title == "" {
		title = url
	}
	result := plugin.QueryResult{
		Title:       title,
		SubTitle:    url,
		IdentityKey: url,
		Payloads:    tabPayloads(url, title),
		Icon:        browserIcon,
		Restore:     &plugin.QueryResultRestore{Data: common.ContextData{"url": url, "title": title}},
		Actions: []plugin.QueryResultAction{
			{
				Name: "i18n:plugin_url_open",
				Icon: icons.Get(icons.ActionOpen),
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					if err := browser.OpenURL(url, ""); err != nil {
						c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to open browser url: %T", err))
					}
				},
			},
		},
	}
	return &result, nil
}
