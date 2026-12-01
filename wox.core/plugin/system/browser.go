package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/plugin"
	"wox/setting/definition"
	"wox/setting/validator"
	"wox/util"
	"wox/util/browser"
	"wox/util/diagnostic"

	"github.com/gorilla/websocket"
	"github.com/samber/lo"
)

var browserIcon = icons.Get(icons.PluginBrowser)
var browserWebsocketPortSettingKey = "browserWebsocketPort"

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &BrowserPlugin{})
}

type BrowserPlugin struct {
	api          plugin.API
	sessions     *util.HashMap[*browserWSSession, struct{}]
	sessionsOnce sync.Once
	wsReady      atomic.Bool
	server       *http.Server
	serverMu     sync.Mutex

	openedTabs []browserTab
	activeTab  browserTab
	tabsMu     sync.RWMutex
}

type websocketMsg struct {
	Method string `json:"method"`
	Data   string `json:"data"`
}

type browserWSSession struct {
	conn    *websocket.Conn
	req     *http.Request
	writeMu sync.Mutex

	metaMu    sync.RWMutex
	browserID string
	tabs      []browserTab
}

func (s *browserWSSession) writeText(msg []byte) error {
	if s == nil || s.conn == nil {
		return fmt.Errorf("websocket session is closed")
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.conn.WriteMessage(websocket.TextMessage, msg)
}

func (s *browserWSSession) close() error {
	if s == nil || s.conn == nil {
		return nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.conn.Close()
}

func (s *browserWSSession) getBrowserID() string {
	s.metaMu.RLock()
	defer s.metaMu.RUnlock()
	return s.browserID
}

func (s *browserWSSession) setBrowserID(id string) {
	s.metaMu.Lock()
	s.browserID = id
	s.metaMu.Unlock()
}

func (s *browserWSSession) getTabs() []browserTab {
	s.metaMu.RLock()
	defer s.metaMu.RUnlock()
	return append([]browserTab(nil), s.tabs...)
}

func (s *browserWSSession) setTabs(tabs []browserTab) {
	s.metaMu.Lock()
	s.tabs = tabs
	s.metaMu.Unlock()
}

func (c *BrowserPlugin) sessionMap() *util.HashMap[*browserWSSession, struct{}] {
	c.sessionsOnce.Do(func() {
		c.sessions = util.NewHashMap[*browserWSSession, struct{}]()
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
	session     *browserWSSession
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
			{
				Name: plugin.MetadataFeatureMRU,
				Params: map[string]any{
					"HashBy": "identityKey",
				},
			},
		},
		SettingDefinitions: []definition.PluginSettingDefinitionItem{
			{
				Type: definition.PluginSettingDefinitionTypeTextBox,
				Value: &definition.PluginSettingValueTextBox{
					Key:          browserWebsocketPortSettingKey,
					DefaultValue: "34988",
					Label:        "i18n:plugin_browser_server_port",
					Tooltip:      "i18n:plugin_browser_server_port_tooltip",
					Style: definition.PluginSettingValueStyle{
						PaddingRight: 10,
					},
					Validators: []validator.PluginSettingValidator{
						{
							Type:  validator.PluginSettingValidatorTypeNotEmpty,
							Value: &validator.PluginSettingValidatorNotEmpty{},
						},
						{
							Type: validator.PluginSettingValidatorTypeIsNumber,
							Value: &validator.PluginSettingValidatorIsNumber{
								IsInteger: true,
							},
						},
					},
				},
			},
		},
	}
}

func (c *BrowserPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	c.api = initParams.API

	util.Go(ctx, "newWebsocketServer on init", func() {
		err := c.newWebsocketServer(ctx)
		if err != nil {
			c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_browser_server_start_error"), err.Error())})
		}
	})

	c.api.OnMRURestore(ctx, c.handleMRURestore)
	c.api.OnSettingChanged(ctx, func(callbackCtx context.Context, key string, value string) {
		if key == browserWebsocketPortSettingKey {
			util.Go(callbackCtx, "newWebsocketServer on port changed", func() {
				err := c.newWebsocketServer(callbackCtx)
				if err != nil {
					c.api.ShowToastMsg(callbackCtx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(callbackCtx, "plugin_browser_server_start_error"), err.Error())})
				}
			})
		}
	})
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

	for _, tab := range tabs {
		isTitleMatched, titleScore := plugin.IsStringMatchScore(ctx, tab.Title, query.Search)
		isUrlMatched, urlScore := strings.Contains(tab.Url, query.Search), int64(1)
		if !isTitleMatched && !isUrlMatched {
			continue
		}

		browserIcon := browser.IconForBrowserID(tab.Browser)
		icon := browserIcon
		if tabIcon, err := GetWebsiteIconWithCache(ctx, tab.Url); err == nil {
			icon = browserIcon.Overlay(tabIcon, 0.4, 0.6, 0.6)
		}

		results = append(results, plugin.QueryResult{
			Title:       tab.Title,
			SubTitle:    tab.Url,
			Score:       util.MaxInt64(titleScore, urlScore),
			IdentityKey: tab.Url,
			Icon:        icon,
			Actions: []plugin.QueryResultAction{
				{
					Name:        "i18n:plugin_browser_open_tab",
					Icon:        icons.Get(icons.ActionOpen),
					ContextData: common.ContextData{"url": tab.Url, "title": tab.Title},
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						msg := []byte(fmt.Sprintf(`{"method":"highlightTab","data":"{\"tabId\":%d,\"windowId\":%d,\"tabIndex\": %d}"}`, tab.TabId, tab.WindowId, tab.TabIndex))
						if tab.session != nil {
							_ = tab.session.writeText(msg)
							return
						}
						_ = c.broadcastWS(msg)
					},
				},
			},
		})
	}

	return plugin.NewQueryResponse(results)
}

func (c *BrowserPlugin) newWebsocketServer(ctx context.Context) error {
	serverPortStr := c.api.GetSetting(ctx, browserWebsocketPortSettingKey)
	if serverPortStr == "" {
		return fmt.Errorf("server port is empty")
	}
	port, parseErr := strconv.Atoi(serverPortStr)
	if parseErr != nil {
		return fmt.Errorf("failed to parse server port: %s", parseErr.Error())
	}

	c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Starting browser websocket server at port %d", port))

	c.serverMu.Lock()
	existingServer := c.server
	c.server = nil
	c.serverMu.Unlock()
	if existingServer != nil {
		c.api.Log(ctx, plugin.LogLevelInfo, "closing existing server")
		if closeErr := existingServer.Shutdown(ctx); closeErr != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to close server: %s", diagnostic.ErrorKind(closeErr)))
			return fmt.Errorf("failed to close server: %s", closeErr.Error())
		}
	}
	c.closeAllSessions(ctx)

	mux := c.newWebsocketMux()
	// Do not wrap the WebSocket endpoint with CORS. rs/cors writes
	// Access-Control-* headers onto the 101 upgrade response, and Firefox
	// rejects that handshake while Chrome accepts it.
	server := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", port), Handler: mux}
	c.serverMu.Lock()
	c.server = server
	c.serverMu.Unlock()

	err := server.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to start server: %s", diagnostic.ErrorKind(err)))
		return fmt.Errorf("failed to start server: %s", err.Error())
	}

	return nil
}

func (c *BrowserPlugin) newWebsocketMux() *http.ServeMux {
	c.wsReady.Store(true)
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin: func(r *http.Request) bool {
			return true
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		ctxNew := util.NewTraceContext()
		origin := r.Header.Get("Origin")
		ua := r.UserAgent()
		c.api.Log(ctxNew, plugin.LogLevelInfo, "browser extension websocket handshake")

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			c.api.Log(ctxNew, plugin.LogLevelError, fmt.Sprintf("ws handshake failed: %s", diagnostic.ErrorKind(err)))
			return
		}
		conn.SetReadLimit(1024 * 1024 * 10) // 10MB

		browserID := browser.BrowserIDFromExtensionRequest(origin, ua)
		session := &browserWSSession{
			conn:      conn,
			req:       r,
			browserID: browserID,
		}
		c.sessionMap().Store(session, struct{}{})
		c.api.Log(ctxNew, plugin.LogLevelDebug, fmt.Sprintf("browser extension connected browser=%s", browserID))
		c.api.Log(ctxNew, plugin.LogLevelInfo, "browser extension connected")

		defer func() {
			c.sessionMap().Delete(session)
			session.setTabs(nil)
			_ = session.close()
			c.refreshOpenedTabs()
			c.api.Log(util.NewTraceContext(), plugin.LogLevelInfo, "browser extension disconnected")
		}()

		for {
			msgType, msg, readErr := conn.ReadMessage()
			if readErr != nil {
				if !websocket.IsCloseError(readErr, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					c.api.Log(util.NewTraceContext(), plugin.LogLevelError, fmt.Sprintf("browser extension websocket error: %T", readErr))
				}
				return
			}
			if msgType != websocket.TextMessage && msgType != websocket.BinaryMessage {
				continue
			}
			c.handleWebsocketMessage(session, msg)
		}
	})
	return mux
}

func (c *BrowserPlugin) handleWebsocketMessage(session *browserWSSession, msg []byte) {
	ctxNew := util.NewTraceContext()
	var request websocketMsg
	if unmarshalErr := json.Unmarshal(msg, &request); unmarshalErr != nil {
		c.api.Log(ctxNew, plugin.LogLevelError, fmt.Sprintf("failed to unmarshal websocket request: %s", diagnostic.ErrorKind(unmarshalErr)))
		return
	}

	util.Go(ctxNew, "handle chrome extension request", func() {
		switch request.Method {
		case "ping":
			if err := c.broadcastWS([]byte(`{"method":"pong"}`)); err != nil {
				c.api.Log(ctxNew, plugin.LogLevelError, fmt.Sprintf("failed to broadcast pong: %s", diagnostic.ErrorKind(err)))
				return
			}
		case "tabs":
			c.onUpdateTabs(ctxNew, session, request.Data)
		default:
			c.api.Log(ctxNew, plugin.LogLevelError, "unknown websocket method")
		}
	})
}

func (c *BrowserPlugin) closeAllSessions(ctx context.Context) {
	sessions := c.sessionMap()
	if sessions.Len() == 0 {
		return
	}
	c.api.Log(ctx, plugin.LogLevelInfo, "closing existing websocket sessions")
	var toClose []*browserWSSession
	sessions.Range(func(s *browserWSSession, _ struct{}) bool {
		toClose = append(toClose, s)
		return true
	})
	sessions.Clear()
	for _, s := range toClose {
		s.setTabs(nil)
		if closeErr := s.close(); closeErr != nil {
			c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to close websocket session: %s", diagnostic.ErrorKind(closeErr)))
		}
	}
	c.refreshOpenedTabs()
}

func (c *BrowserPlugin) broadcastWS(msg []byte) error {
	var firstErr error
	c.sessionMap().Range(func(s *browserWSSession, _ struct{}) bool {
		if err := s.writeText(msg); err != nil && firstErr == nil {
			firstErr = err
		}
		return true
	})
	return firstErr
}

func (c *BrowserPlugin) onUpdateTabs(ctx context.Context, s *browserWSSession, data string) {
	var tabs []browserTab
	err := json.Unmarshal([]byte(data), &tabs)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to unmarshal tabs: %s", diagnostic.ErrorKind(err)))
		return
	}

	browserID := sessionBrowserID(s)
	for i := range tabs {
		if tabs[i].Browser == "" {
			tabs[i].Browser = browserID
		}
		tabs[i].session = s
	}

	activeTab, exist := lo.Find(tabs, func(tab browserTab) bool {
		return tab.Highlighted
	})
	if exist {
		c.tabsMu.Lock()
		c.activeTab = activeTab
		c.tabsMu.Unlock()
		plugin.GetPluginManager().SetActiveBrowserUrl(activeTab.Url)
	}

	//remove duplicate tabs
	uniqueTabs := lo.UniqBy(tabs, func(tab browserTab) string {
		return fmt.Sprintf("%s|%d|%d|%s", tab.Browser, tab.WindowId, tab.TabId, tab.Url)
	})
	// filter invalid tabs
	filtered := lo.Filter(uniqueTabs, func(tab browserTab, _ int) bool {
		return tab.Url != ""
	})
	if s != nil {
		s.setTabs(filtered)
	}
	c.refreshOpenedTabs()

	util.Go(ctx, "index browser icons", func() {
		for _, tab := range filtered {
			GetWebsiteIconWithCache(ctx, tab.Url)
		}
	})
}

func sessionBrowserID(s *browserWSSession) string {
	if s == nil {
		return browser.BrowserIDChrome
	}
	if id := s.getBrowserID(); id != "" {
		return id
	}
	if s.req != nil {
		id := browser.BrowserIDFromExtensionRequest(s.req.Header.Get("Origin"), s.req.UserAgent())
		s.setBrowserID(id)
		return id
	}
	return browser.BrowserIDChrome
}

func (c *BrowserPlugin) refreshOpenedTabs() {
	var merged []browserTab
	c.sessionMap().Range(func(sess *browserWSSession, _ struct{}) bool {
		merged = append(merged, sess.getTabs()...)
		return true
	})
	uniqueTabs := lo.UniqBy(merged, func(tab browserTab) string {
		return fmt.Sprintf("%s|%d|%d|%s", tab.Browser, tab.WindowId, tab.TabId, tab.Url)
	})
	c.tabsMu.Lock()
	c.openedTabs = uniqueTabs
	c.tabsMu.Unlock()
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

// IsExtensionConnected reports whether the browser extension WebSocket has
// at least one active session.
func (c *BrowserPlugin) IsExtensionConnected() bool {
	if !c.wsReady.Load() {
		return false
	}
	return c.sessionMap().Len() > 0
}

// OpenUrlViaExtension sends an openUrl command to the browser extension so it
// creates a new tab with the given URL. This opens the tab inside the already
// running browser instance instead of launching a new process.
func (c *BrowserPlugin) OpenUrlViaExtension(url string) error {
	if !c.wsReady.Load() {
		return fmt.Errorf("browser extension websocket not started")
	}
	msg := fmt.Sprintf(`{"method":"openUrl","data":%s}`, mustJSONString(url))
	return c.broadcastWS([]byte(msg))
}

// HighlightTab sends a highlightTab command to the browser extension so it
// switches focus to the specified tab within the specified window.
func (c *BrowserPlugin) HighlightTab(tabId, windowId, tabIndex int) error {
	if !c.wsReady.Load() {
		return fmt.Errorf("browser extension websocket not started")
	}
	msg := fmt.Sprintf(`{"method":"highlightTab","data":"{\"tabId\":%d,\"windowId\":%d,\"tabIndex\":%d}"}`, tabId, windowId, tabIndex)
	c.tabsMu.RLock()
	for _, tab := range c.openedTabs {
		if tab.TabId == tabId && tab.WindowId == windowId && tab.TabIndex == tabIndex && tab.session != nil {
			session := tab.session
			c.tabsMu.RUnlock()
			return session.writeText([]byte(msg))
		}
	}
	c.tabsMu.RUnlock()
	return c.broadcastWS([]byte(msg))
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

// handleMRURestore highlights a still-open tab or opens the stored URL.
func (c *BrowserPlugin) handleMRURestore(ctx context.Context, mruData plugin.MRUData) (*plugin.QueryResult, error) {
	url := strings.TrimSpace(mruData.ContextData["url"])
	if url == "" {
		return nil, fmt.Errorf("empty browser url in context data")
	}
	title := strings.TrimSpace(mruData.ContextData["title"])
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
		if tabIcon, err := GetWebsiteIconWithCache(ctx, current.Url); err == nil {
			icon = browserIcon.Overlay(tabIcon, 0.4, 0.6, 0.6)
		}
		result := plugin.QueryResult{
			Title:       current.Title,
			SubTitle:    current.Url,
			IdentityKey: current.Url,
			Icon:        icon,
			Actions: []plugin.QueryResultAction{
				{
					Name:        "i18n:plugin_browser_open_tab",
					Icon:        icons.Get(icons.ActionOpen),
					ContextData: common.ContextData{"url": current.Url, "title": current.Title},
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						msg := []byte(fmt.Sprintf(`{"method":"highlightTab","data":"{\"tabId\":%d,\"windowId\":%d,\"tabIndex\": %d}"}`, current.TabId, current.WindowId, current.TabIndex))
						if current.session != nil {
							_ = current.session.writeText(msg)
							return
						}
						_ = c.broadcastWS(msg)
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
		Icon:        browserIcon,
		Actions: []plugin.QueryResultAction{
			{
				Name:        "i18n:plugin_url_open",
				Icon:        icons.Get(icons.ActionOpen),
				ContextData: common.ContextData{"url": url, "title": title},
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
