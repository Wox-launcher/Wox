package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"wox/network"
	woxcomponent "wox/ui/launcher/component"
	"wox/ui/launcher/decoration"
	"wox/util/autostart"
	"wox/util/diagnostic"

	"wox/common"
	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

const (
	settingsWindowWidth  = woxcomponent.SettingsWindowWidth
	settingsWindowHeight = woxcomponent.SettingsWindowHeight
)

type settingWindowContext struct {
	Path   string `json:"Path"`
	Param  string `json:"Param"`
	Source string `json:"Source"`
}

type settingsInlineTooltipState struct {
	Text   string
	Side   string
	Anchor woxui.Rect
}

type settingsInlineTooltipSnapshot struct {
	Text   string
	Side   string
	Anchor woxui.Rect
}

type settingsData struct {
	Autostart                             autostart.Status
	AutostartFailed                       bool
	LogLevel                              string
	MainHotkey                            string
	MainHotkeyRegistrationFailed          bool
	MainHotkeyRegistrationError           string
	SelectionHotkey                       string
	RefinementHotkey                      string
	ActionPanelHotkey                     string
	PreviewToggleHotkey                   string
	ClearQueryHotkey                      string
	RecallQueryHotkey                     string
	NavigationBindings                    setting.NavigationBindingMode
	NavigationUpHotkey                    string
	NavigationDownHotkey                  string
	NavigationLeftHotkey                  string
	NavigationRightHotkey                 string
	IgnoreHotkeysOnFullscreen             bool
	FullscreenDetectionSupported          bool
	IgnoredHotkeyApps                     json.RawMessage
	QueryHotkeys                          []queryHotkeySetting
	ResultBindings                        []setting.ResultBinding
	QueryAliases                          []queryAliasSetting
	TrayQueries                           json.RawMessage
	IsLinuxWaylandSession                 bool
	SelectionQuerySupported               bool
	TrayQuerySupported                    bool
	UsePinYin                             bool
	SwitchInputMethodABC                  bool
	HideOnStart                           bool
	OnboardingFinished                    bool
	HideOnLostFocus                       bool
	ShowTray                              bool
	LangCode                              string
	LaunchMode                            string
	StartPage                             string
	HttpProxyEnabled                      bool
	HttpProxyURL                          string `json:"HttpProxyUrl"`
	ShowPosition                          string
	ShowDisplay                           setting.ShowDisplayTarget
	EnableAutoBackup                      bool
	EnableAutoUpdate                      bool
	ManagedUpdateCommand                  string
	ReleaseChannel                        string
	EnableAnonymousUsageStats             bool
	DeveloperAPIEnabled                   bool
	DeveloperAPIActive                    bool
	DeveloperAPIPort                      int
	EnablePrivacyMode                     bool
	EnableOfflineMode                     bool
	CustomPythonPath                      string
	CustomNodejsPath                      string
	CloudSyncServerURL                    string `json:"CloudSyncServerUrl"`
	AppWidth                              int
	MaxResultCount                        int
	PluginIdleExitSeconds                 int
	EnablePluginStandby                   bool
	UIDensity                             string `json:"UiDensity"`
	ThemeID                               string `json:"ThemeId"`
	AppFontFamily                         string
	HolidayDecorations                    bool
	ShowHomepageResults                   bool
	HomepageMaxResultCount                int
	EnableQueryCompletionHint             bool
	EnableGlance                          bool
	PrimaryGlance                         glanceRef
	HideGlanceIcon                        bool
	AIProviders                           json.RawMessage
	AIMCPServers                          json.RawMessage
	AISkills                              json.RawMessage
	AIDisabledBuiltinTools                []string
	AIConfigurableBuiltinTools            []aiBuiltinToolInfo
	CloudSyncDisabledPlugins              []string
	CloudSyncCrossPlatformLaunchHotkeys   bool
	CloudSyncCrossPlatformQueryHotkeys    bool
	CloudSyncCrossPlatformLauncherHotkeys bool
	HiddenPluginStores                    []string
	ShowScoreTail                         bool
	ShowPerformanceTail                   bool
	ShowPerformanceTailBatch              bool
	ShowPerformanceTailPluginQuery        bool
	ShowPerformanceTailBackendPrepared    bool
	ShowPerformanceTailUIReceived         bool `json:"ShowPerformanceTailUiReceived"`
	DebugHolidayDecoration                string
	DebugHomepageHighlight                string
	DisableQueryHotkeySuggestions         bool
	DebugQueryShortcuts                   bool
}

type queryHotkeySetting struct {
	Name              string
	Hotkey            string
	Query             string
	IsSilentExecution bool
	HideQueryBox      bool
	HideToolbar       bool
	HideResults       bool
	HidePreviewTags   bool
	Width             int
	MaxResultCount    int
	Position          string
	Disabled          bool
}

type queryAliasSetting struct {
	Alias    string `json:"Shortcut"`
	Query    string
	Disabled bool
}

type aiBuiltinToolInfo struct {
	Name        string
	Description string
}

type settingChoice struct {
	value string
	label string
}

// A dependent row follows its parent in declaration order. Use settingEquals
// for ordinary switches and choices, or matches for runtime-dependent states.
type settingCondition struct {
	key     string
	matches func(parent settingItem) bool
}

func settingEquals(key, value string) settingCondition {
	return settingCondition{key: key, matches: func(parent settingItem) bool { return parent.value == value }}
}

type settingItem struct {
	key                string
	title              string
	description        string
	value              string
	choices            []settingChoice
	trailers           map[string]string
	choiceDescriptions map[string]string
	icons              map[string]woxImage
	preserveIconColor  bool
	filterable         bool
	text               bool
	controlWidth       float32
	browseFile         bool
	visibleWhen        settingCondition
	hiddenChildren     []settingItem
	sectionRoot        string
	disabled           bool
}

// Dependent rows inherit the parent's section without a separate key registration.
func (item settingItem) sectionKey() string {
	if item.sectionRoot != "" {
		return item.sectionRoot
	}
	return item.key
}

type settingsSnapshot struct {
	isDev       bool
	tab         string
	row         int
	saving      bool
	highlight   string
	tooltip     *settingsInlineTooltipSnapshot
	search      settingsSearchSnapshot
	update      updateSettingsSnapshot
	palette     woxcomponent.ControlTheme
	plugins     pluginSettingsSnapshot
	hotkey      hotkeySettingsSnapshot
	appearance  appearanceSettingsSnapshot
	theme       themeSettingsSnapshot
	ai          aiSettingsSnapshot
	tableEditor *formTableEditorSnapshot
	usage       usageSettingsSnapshot
	about       aboutSettingsSnapshot
	privacy     privacySettingsSnapshot
	dataState   dataSettingsSnapshot
	network     networkSettingsSnapshot
	runtime     runtimeSettingsSnapshot
	cloud       cloudSettingsSnapshot
	general     generalSettingsSnapshot

	widgetsAvailable bool
}

type settingTab struct {
	id    string
	label string
}

var baseSettingTabs = []settingTab{
	{id: "general", label: "General"},
	{id: "appearance", label: "Appearance"},
	{id: "hotkey", label: "Hotkey"},
	{id: "data", label: "Data & backup"},
	{id: "cloud", label: "Cloud Sync"},
	{id: "runtime", label: "Runtime"},
	{id: "processes", label: "Plugin Processes"},
	{id: "theme", label: "Themes"},
	{id: "plugins", label: "Plugins"},
	{id: "ai", label: "AI"},
	{id: "usage", label: "Usage"},
	{id: "updates", label: "Updates"},
	{id: "privacy", label: "Privacy"},
	{id: "about", label: "About"},
}

func settingTabs(isDev bool) []settingTab {
	tabs := append([]settingTab(nil), baseSettingTabs...)
	if !isDev {
		return tabs
	}
	for index, tab := range tabs {
		if tab.id == "updates" {
			return append(tabs[:index], append([]settingTab{{id: "debug", label: "Debug"}}, tabs[index:]...)...)
		}
	}
	return append(tabs, settingTab{id: "debug", label: "Debug"})
}

var boolChoices = []settingChoice{{value: "false", label: "Off"}, {value: "true", label: "On"}}

type settingNavSpec struct {
	id            string
	tab           string
	labelKey      string
	fallback      string
	icon          string
	mode          string
	depth         int
	parent        bool
	searchAliases []string
}

func settingNavSpecs(isDev bool) []settingNavSpec {
	specs := []settingNavSpec{
		{id: "general", tab: "general", labelKey: "ui_general", fallback: "General", icon: "⚙"},
		{id: "ui", tab: "appearance", labelKey: "ui_ui", fallback: "Interface", icon: "◉"},
		{id: "hotkey", tab: "hotkey", labelKey: "ui_hotkeys", fallback: "Hotkey", icon: "⌘"},
		{id: "ai", tab: "ai", labelKey: "ui_ai", fallback: "AI", icon: "◇"},
		{id: "data", labelKey: "ui_data", fallback: "Data", icon: "□", parent: true},
		{id: "data.backup", tab: "data", labelKey: "ui_data_backup_restore_nav", fallback: "Backup & Logs", icon: "☁", depth: 1},
		{id: "data.cloudsync", tab: "cloud", labelKey: "ui_cloud_sync", fallback: "Cloud Sync", icon: "☁", depth: 1},
		{id: "plugins", labelKey: "ui_plugins", fallback: "Plugins", icon: "♧", parent: true},
		{id: "plugins.store", tab: "plugins", labelKey: "ui_store_plugins", fallback: "Plugin Store", icon: "▢", mode: "store", depth: 1},
		{id: "plugins.installed", tab: "plugins", labelKey: "ui_installed_plugins", fallback: "Installed Plugins", icon: "▦", mode: "installed", depth: 1},
		{id: "plugins.runtime", tab: "runtime", labelKey: "ui_runtime_settings", fallback: "Runtime Settings", icon: "▣", depth: 1},
		{id: "plugins.processes", tab: "processes", labelKey: "ui_runtime_processes_section", fallback: "Plugin Processes", icon: "⚡", depth: 1},
		{id: "themes", labelKey: "ui_themes", fallback: "Themes", icon: "◉", parent: true},
		{id: "themes.store", tab: "theme", labelKey: "ui_store_themes", fallback: "Theme Store", icon: "▢", mode: "store", depth: 1},
		{id: "themes.installed", tab: "theme", labelKey: "ui_installed_themes", fallback: "Installed Themes", icon: "⌁", mode: "installed", depth: 1},
		{id: "themes.edit", tab: "theme", labelKey: "ui_theme_editor_title", fallback: "Theme Editor", icon: "⚑", mode: "editor", depth: 1},
		{id: "usage", tab: "usage", labelKey: "ui_usage", fallback: "Usage", icon: "⌁"},
	}
	if isDev {
		specs = append(specs, settingNavSpec{id: "debug", tab: "debug", labelKey: "ui_debug", fallback: "Debug", icon: "!"})
	}
	return append(specs,
		settingNavSpec{id: "update", tab: "updates", labelKey: "ui_update", fallback: "Updates", icon: "↻"},
		settingNavSpec{id: "privacy", tab: "privacy", labelKey: "ui_privacy", fallback: "Privacy", icon: "◇"},
		settingNavSpec{id: "about", tab: "about", labelKey: "ui_about", fallback: "About", icon: "ⓘ"},
	)
}

func activeSettingNavID(tab string, pluginsStore bool, themesMode string) string {
	switch tab {
	case "appearance":
		return "ui"
	case "data":
		return "data.backup"
	case "cloud":
		return "data.cloudsync"
	case "plugins":
		if pluginsStore {
			return "plugins.store"
		}
		return "plugins.installed"
	case "runtime":
		return "plugins.runtime"
	case "processes":
		return "plugins.processes"
	case "theme":
		switch themesMode {
		case "store":
			return "themes.store"
		case "editor":
			return "themes.edit"
		default:
			return "themes.installed"
		}
	case "updates":
		return "update"
	default:
		return tab
	}
}

// openSettings creates or focuses the independent settings window at one platform-neutral route.
func (a *App) openSettings(windowContext settingWindowContext) error {
	if a.helper != nil && a.helper.task == OnboardingHelperTask {
		return a.helper.peer.Notify(a.lifecycleCtx, "settings", windowContext)
	}
	wasOnboarding := false
	var onboardingView *woxui.ManagedWindow
	if err := a.runOnUI("leave onboarding for settings", func() {
		wasOnboarding = a.onboarding.leaveLocked()
		onboardingView = a.onboarding.view
	}); err != nil {
		return err
	}
	if wasOnboarding {
		if onboardingView != nil {
			_ = onboardingView.Close()
		}
		if err := a.onboarding.notifyOnboardingViewChanged(false); err != nil {
			return err
		}
	}
	if a.management != nil {
		if err := a.hideWindow(true); err != nil {
			return err
		}
		return a.openManagementWindow(SettingsHelperTask, windowContext)
	}
	if err := a.reloadSettings(); err != nil {
		return err
	}
	if a.helper == nil {
		if err := a.hideWindow(true); err != nil {
			return err
		}
	}
	tab := settingTabForPath(windowContext.Path)
	if tab == "debug" && !a.isDev {
		tab = "general"
	}
	themeMode := ""
	if tab == "theme" {
		themeMode = themeSettingsModeForPath(windowContext.Path)
	}
	if err := a.runOnUI("open settings state", func() {
		a.settingsWindow.beginSessionLocked(tab)
		if isWidgetSettingsPath(windowContext.Path) {
			if strings.HasPrefix(windowContext.Param, desktopWidgetParamPrefix) {
				a.widgets.managingDesktop = true
				a.widgets.editingDesktop = strings.TrimPrefix(windowContext.Param, desktopWidgetParamPrefix)
			} else {
				a.widgets.managingDesktop = false
				a.widgets.editing = windowContext.Param
			}
			a.widgets.openManager()
		} else {
			a.widgets.managing = false
		}
		a.syncHolidayDecoration()
		if tab == "processes" {
			a.runtimeSettings.pollPluginProcesses()
		}
		a.settingsSearch.SetEditor(woxwidget.NewTextEditingController(""))
		a.settingsSearch.SetFocused(tab != "plugins")
		a.settingsSearch.SetPanel(false)
		a.settingsSearch.SetSelected(0)
		if tab == "plugins" {
			store := pluginSettingsPathIsStore(windowContext.Path)
			if windowContext.Param == "" {
				a.pluginSettings.showPluginCatalog(store, 0)
			} else {
				a.pluginSettings.SetPluginsStore(store)
			}
			if a.pluginSettings.SearchEditor() == nil {
				a.pluginSettings.SetSearchEditor(woxui.NewTextEditor(""))
			}
			a.pluginSettings.SetSearchFocused(true)
		} else {
			a.pluginSettings.SetSearchFocused(false)
		}
		if tab == "hotkey" {
			a.hotkeySettings.resetPage()
		} else {
			a.hotkeySettings.SetFocused(false)
		}
		a.pluginSettings.abandonModelManager()
		a.cloudSettings.SetForm(nil)
		a.cloudSettings.SetActionMenu("")
		a.cloudSettings.SetPluginDialog(nil)
		a.cloudSettings.SetConfigNotesOpen(false)
		a.cloudSettings.SetStorageDialogOpen(false)
		a.cloudSettings.SetBackupsDialogOpen(false)
		a.forms.form = nil
		a.requirements.requirementForm = nil
		a.formTables.discardLauncherEditor()
		a.conflicts.triggerConflict = nil
		// A live draft must survive reopening Settings together with its applied preview.
		if editor := a.themeSettings.ThemeEditor(); editor == nil || (!editor.saving && !themeEditorDirtyLocked(editor)) {
			a.themeSettings.SetThemeEditor(nil)
		}
		a.rebuildSettingsFormsOnUI(a.generalSettings.Data())
		if tab == "theme" {
			a.themeSettings.resetThemeCatalog(themeMode)
			a.themeSettings.prepareThemeCatalog()
			a.themeSettings.SetThemeOperation("")
		}
		if form := a.pluginSettings.Form(); form != nil {
			form.active = false
		}
		// Reset the shared built-in editor and any open choice picker on settings open.
		a.generalSettings.EndEdit()
		a.generalSettings.SetChoicePicker(nil)
		if windowContext.Path == "/general/homepage" {
			a.settingsSearch.SetFocused(false)
			a.settingsSearch.focusBuiltInSettingsSearchTarget("general", "ShowHomepageResults")
			a.settingsWindow.flashLocked(settingsSearchHighlightTarget(settingsSearchResult{settingKey: "ShowHomepageResults"}))
		}
		a.reconcileShellPreview(queryResult{})
		a.chat.resetChatPreview()
		a.webView.clearWebViewPreviewModeLocked()
	}); err != nil {
		return err
	}
	if tab == "plugins" && windowContext.Param != "" {
		if err := a.pluginSettings.reloadPlugins(pluginSettingsPathIsStore(windowContext.Path), windowContext.Param); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "load settings plugins failed: "+diagnostic.ErrorKind(err))
		}
	}
	if tab == "theme" {
		a.themeSettings.preloadDemoWallpaper(true)
	}
	if tab == "theme" && themeMode == "editor" {
		if err := a.themeSettings.loadSettingsThemeEditor(); err != nil {
			_ = a.runOnUI("apply theme editor load error", func() {
				a.themeSettings.SetThemesError(err.Error())
			})
		}
	}
	if tab == "usage" {
		util.Go(a.lifecycleCtx, "reload usage stats", func() {
			a.reloadUsageStats(a.currentUsagePeriod())
		})
	}
	if tab == "ai" {
		util.Go(a.lifecycleCtx, "load AI provider catalog", a.aiSettings.loadAIProviderCatalog)
	}
	if tab == "appearance" {
		util.Go(a.lifecycleCtx, "load glance catalog", a.loadGlanceCatalog)
		util.Go(a.lifecycleCtx, "load system font families", a.loadSystemFontFamilies)
	}
	if tab == "data" {
		util.Go(a.lifecycleCtx, "reload data settings", a.dataSettings.reloadDataSettings)
	}
	if tab == "cloud" {
		util.Go(a.lifecycleCtx, "reload cloud sync", a.cloudSettings.reloadCloudSync)
	} else {
		util.Go(a.lifecycleCtx, "preload cloud sync", a.cloudSettings.preloadCloudSync)
	}
	if tab == "runtime" {
		util.Go(a.lifecycleCtx, "reload runtime statuses", a.runtimeSettings.reloadRuntimeStatuses)
	}
	if tab == "processes" {
		util.Go(a.lifecycleCtx, "reload runtime plugin processes", a.runtimeSettings.reloadPluginProcesses)
	}
	if tab == "about" {
		util.Go(a.lifecycleCtx, "reload about version", a.reloadAboutVersion)
	}
	if tab == "privacy" {
		util.Go(a.lifecycleCtx, "reload privacy version", a.reloadAboutVersion)
	}
	util.Go(a.lifecycleCtx, "reload update channel versions", a.reloadUpdateChannelVersions)

	settingsView, err := a.settingsWindow.ensureSettingsWindow()
	if err != nil {
		_ = a.runOnUI("rollback settings open", func() {
			a.settingsWindow.open = false
			a.settingsSearch.ReleaseWindowMemory()
			a.pluginSettings.ReleaseWindowMemory()
			a.themeSettings.releaseThemeCatalog()
			a.themeSettings.releaseDemoWallpaperLocked()
		})
		return err
	}
	settingsWindow := settingsView.Window()
	if err := settingsWindow.SetHideOnBlur(false); err != nil {
		return err
	}
	if err := settingsWindow.SetTextInputState(woxui.TextInputState{}); err != nil {
		return err
	}
	if err := settingsWindow.CenterOnMouseScreen(woxui.Size{Width: settingsWindowWidth, Height: settingsWindowHeight}); err != nil {
		return err
	}
	if err := a.notifySettingViewChanged(true); err != nil {
		return err
	}
	if _, err := settingsView.Show(); err != nil {
		_ = settingsView.Close()
		return err
	}
	a.updateSettingsTextInput(false)
	if err := a.runOnUI("preload settings catalogs", func() {
		a.pluginSettings.preloadCatalogs()
		a.themeSettings.preloadCatalogs()
	}); err != nil {
		return err
	}
	if tab == "hotkey" && (windowContext.Param == "MainHotkey" || windowContext.Param == "ResultBindings") {
		if err := a.runOnUI("focus hotkey setting", func() {
			a.focusHotkeySetting(windowContext.Param)
		}); err != nil {
			return err
		}
	}
	if tab == "hotkey" {
		if prefill, ok := queryHotkeyPrefillFromParam(windowContext.Param); ok {
			if err := a.runOnUI("open query hotkey editor", func() {
				a.openPrefilledQueryHotkeyEditor(prefill)
			}); err != nil {
				return err
			}
		}
	}
	if rowIndex, ok := trayQueryRowIndexFromParam(windowContext.Param); ok {
		if err := a.runOnUI("open tray query editor", func() {
			a.hotkeySettings.openTrayQueryEditor(rowIndex)
		}); err != nil {
			return err
		}
	}
	return settingsWindow.Invalidate()
}

// focusHotkeySetting selects and scrolls the requested setting after the window opens.
func (a *App) focusHotkeySetting(key string) {
	if form := a.hotkeySettings.Form(); form != nil {
		for index, field := range form.definitions {
			if field.Value.Key == key {
				a.settingsSearch.SetFocused(false)
				a.hotkeySettings.focusHotkeySettingsField(index)
				return
			}
		}
	}
}

type queryHotkeyPrefill struct {
	Name              string `json:"name"`
	Query             string `json:"query"`
	IsSilentExecution bool   `json:"isSilentExecution"`
}

func queryHotkeyPrefillFromParam(param string) (queryHotkeyPrefill, bool) {
	if !strings.HasPrefix(param, "queryHotkey:") {
		return queryHotkeyPrefill{}, false
	}
	raw := strings.TrimPrefix(param, "queryHotkey:")
	var prefill queryHotkeyPrefill
	if err := json.Unmarshal([]byte(raw), &prefill); err != nil {
		return queryHotkeyPrefill{}, false
	}
	prefill.Query = strings.TrimSpace(prefill.Query)
	prefill.Name = strings.TrimSpace(prefill.Name)
	if prefill.Query == "" {
		return queryHotkeyPrefill{}, false
	}
	return prefill, true
}

func (a *App) openPrefilledQueryHotkeyEditor(prefill queryHotkeyPrefill) {
	form := a.hotkeySettings.Form()
	if form == nil {
		return
	}
	idx := -1
	for index, field := range form.definitions {
		if field.Value.Key == "QueryHotkeys" {
			idx = index
			break
		}
	}
	if idx < 0 {
		return
	}
	a.settingsSearch.SetFocused(false)
	a.formTables.openFormTableLocked(form, idx)
	state := a.formTables.activeFormTableEditor()
	if state == nil || state.invalid {
		return
	}
	existing := -1
	for i, row := range state.rows {
		q, _ := row["Query"].(string)
		// A plugin shortcut includes the activating space. A bare keyword may
		// already be bound to a different, ordinary search.
		if q == prefill.Query || strings.EqualFold(strings.TrimSpace(q), prefill.Query) {
			existing = i
			break
		}
	}
	if existing >= 0 {
		state.selected = existing
		a.formTables.beginFormTableRowEdit(existing, true, false)
	} else {
		a.formTables.beginPrefilledFormTableRow(map[string]any{
			"Name":              prefill.Name,
			"Query":             prefill.Query,
			"IsSilentExecution": prefill.IsSilentExecution,
		}, true)
	}
	a.formTables.focusFormTableRowFieldByKey("Hotkey")
}

func (a *App) reloadSettings() error {
	_, err := a.reloadSettingsSnapshot()
	return err
}

// reloadSettingsSnapshot returns the published revision, or zero when a newer
// snapshot already won. Pending and failed reads do not supersede successful ones.
func (a *App) reloadSettingsSnapshot() (uint64, error) {
	if a.isDestroyed() {
		return 0, context.Canceled
	}
	revision := a.generalSettings.reloadRevision.Add(1)
	ctx, cancel := context.WithTimeout(a.lifecycleCtx, 5*time.Second)
	defer cancel()
	loaded, err := a.services.GeneralSettings(ctx, a.sessionID)
	if err != nil {
		return 0, fmt.Errorf("load Wox settings: %w", err)
	}
	data, err := settingsDataFromContract(loaded)
	if err != nil {
		return 0, err
	}
	languages, _ := a.services.AvailableLanguages(ctx, a.sessionID)
	languageChoices := make([]settingChoice, 0, len(languages))
	for _, language := range languages {
		code := string(language.Code)
		if strings.TrimSpace(code) != "" {
			languageChoices = append(languageChoices, settingChoice{value: code, label: firstNonEmpty(language.Name, code)})
		}
	}
	if data.LaunchMode == "" {
		data.LaunchMode = "continue"
	}
	data.StartPage = string(setting.NormalizeStartPage(data.StartPage))
	if data.ShowPosition == "" {
		data.ShowPosition = "mouse_screen"
	}
	if data.UIDensity == "" {
		data.UIDensity = "normal"
	}
	if data.ReleaseChannel == "" {
		data.ReleaseChannel = "stable"
	}
	if data.LogLevel == "" {
		data.LogLevel = "INFO"
	}
	var applied uint64
	var applyErr error
	if err := a.runOnUI("apply general settings snapshot", func() {
		if a.isDestroyed() {
			applyErr = context.Canceled
			return
		}
		if revision <= a.generalSettings.appliedRevision {
			return
		}
		a.generalSettings.appliedRevision = revision
		applied = revision
		// A reload still returns the shortcut that was registered before import.
		data = a.onboarding.applyStagedHotkey(data)
		if a.settingsWindow.open || a.onboarding.isOpen() {
			a.rebuildSettingsFormsOnUI(data)
		}

		nextDensityMetrics := launcherDensityMetricsFor(data.UIDensity)
		densityChanged := a.appearance.densityMetrics != nextDensityMetrics
		a.appearance.densityMetrics = nextDensityMetrics
		// Domain controllers receive the same authoritative payload in one UI transaction.
		previous := a.generalSettings.Data()
		homepageChanged := previous.ShowHomepageResults != data.ShowHomepageResults ||
			data.ShowHomepageResults && previous.HomepageMaxResultCount != data.HomepageMaxResultCount
		a.generalSettings.applyReload(data, revision)
		if a.settingsWindow.open && a.settingsWindow.tab == "plugins" {
			a.pluginSettings.loadPluginHotkeys()
		}
		if a.helper != nil {
			if network.IsOffline() != data.EnableOfflineMode {
				network.Default.SetOffline(data.EnableOfflineMode)
				network.Notify()
			}
			if previous.HttpProxyEnabled != data.HttpProxyEnabled || previous.HttpProxyURL != data.HttpProxyURL {
				proxy := ""
				if data.HttpProxyEnabled {
					proxy = data.HttpProxyURL
				}
				util.UpdateHTTPProxy(ctx, proxy)
			}
		}
		if a.motion != nil && a.motion.reduced != woxui.PrefersReducedMotion() {
			a.resetThemeMotion(false)
		}
		a.syncHolidayDecoration()
		a.generalSettings.SetLanguages(languageChoices)
		a.generalSettings.languagePicker.setCatalog(languages)
		a.networkSettings.ApplyData(data.HttpProxyEnabled, data.HttpProxyURL)
		a.webView.syncWebViewActionHotkey()
		if a.window != nil {
			if err := a.window.SetFontFamily(data.AppFontFamily); err != nil {
				applyErr = fmt.Errorf("apply Wox UI font: %w", err)
				return
			}
			_ = a.window.Invalidate()
		}
		if a.settingsWindow.view != nil {
			if err := a.settingsWindow.view.Window().SetFontFamily(data.AppFontFamily); err != nil {
				applyErr = fmt.Errorf("apply Wox settings UI font: %w", err)
			}
			if densityChanged {
				_ = a.settingsWindow.view.Window().Invalidate()
			}
		}
		if err := a.onboarding.setFontFamily(data.AppFontFamily); err != nil {
			applyErr = fmt.Errorf("apply Wox onboarding UI font: %w", err)
		}
		if window := a.chatWindow.chatNativeWindow(); window != nil {
			if err := window.SetFontFamily(data.AppFontFamily); err != nil {
				applyErr = fmt.Errorf("apply Wox chat UI font: %w", err)
			}
			_ = window.Invalidate()
		}
		// Check visibility and register the refresh in one UI turn so it cannot replace a newer edit.
		if applyErr == nil && homepageChanged && a.showsHomepageWidgetRow() {
			applyErr = a.requestStartPage()
		}
		if applyErr == nil && densityChanged && a.window != nil {
			applyErr = a.applyWindowBoundsOnUI(false)
		}
	}); err != nil {
		return 0, err
	}
	return applied, applyErr
}

// rebuildSettingsFormsOnUI runs when a window opens and on subsequent reloads.
// Building from the published data at open time covers reloads that finished
// while the window was still being prepared, without retaining hidden forms.
func (a *App) rebuildSettingsFormsOnUI(data settingsData) {
	previousHotkeyForm := a.hotkeySettings.Form()
	aiForm := newAISettingsForm(data)
	hotkeyForm := newHotkeySettingsForm(data)
	generalForm := newGeneralQuerySettingsForm(data)
	applyAIProviderCatalogLocked(&aiForm, a.aiSettings.ProviderCatalog())
	aiForm.active = a.settingsWindow.open && a.settingsWindow.tab == "ai"
	hotkeyForm.active = a.onboarding.isOpen() || (a.settingsWindow.open && a.settingsWindow.tab == "hotkey")
	generalForm.active = a.settingsWindow.open && a.settingsWindow.tab == "general"
	a.aiSettings.SetForm(&aiForm)
	a.hotkeySettings.SetForm(&hotkeyForm)
	if hotkeyForm.active && !a.onboarding.isOpen() {
		a.hotkeySettings.loadShortcuts(data)
	}
	a.hotkeyRecording.retargetHotkeyRecording(previousHotkeyForm, &hotkeyForm)
	a.generalSettings.SetForm(&generalForm)
}

// settingsDataFromContract adapts core domain types to launcher-owned form state.
func settingsDataFromContract(loaded contract.GeneralSettings) (settingsData, error) {
	ignoredHotkeyApps, err := json.Marshal(loaded.IgnoredHotkeyApps)
	if err != nil {
		return settingsData{}, fmt.Errorf("encode ignored hotkey apps: %w", err)
	}
	trayQueries, err := json.Marshal(loaded.TrayQueries)
	if err != nil {
		return settingsData{}, fmt.Errorf("encode tray queries: %w", err)
	}
	aiProviders, err := json.Marshal(loaded.AIProviders)
	if err != nil {
		return settingsData{}, fmt.Errorf("encode AI providers: %w", err)
	}
	mcpServers, err := json.Marshal(loaded.AIMCPServers)
	if err != nil {
		return settingsData{}, fmt.Errorf("encode AI MCP servers: %w", err)
	}
	aiSkills, err := json.Marshal(loaded.AISkills)
	if err != nil {
		return settingsData{}, fmt.Errorf("encode AI skills: %w", err)
	}

	queryHotkeys := make([]queryHotkeySetting, len(loaded.QueryHotkeys))
	for index, item := range loaded.QueryHotkeys {
		queryHotkeys[index] = queryHotkeySetting{
			Name: item.Name, Hotkey: item.Hotkey, Query: item.Query, IsSilentExecution: item.IsSilentExecution,
			HideQueryBox: item.HideQueryBox, HideToolbar: item.HideToolbar, HideResults: item.HideResults, HidePreviewTags: item.HidePreviewTags, Width: item.Width,
			MaxResultCount: item.MaxResultCount, Position: string(item.Position), Disabled: item.Disabled,
		}
	}
	queryAliases := make([]queryAliasSetting, len(loaded.QueryAliases))
	for index, item := range loaded.QueryAliases {
		queryAliases[index] = queryAliasSetting{Alias: item.Alias, Query: item.Query, Disabled: item.Disabled}
	}
	return settingsData{
		Autostart:                             loaded.Autostart,
		LogLevel:                              loaded.LogLevel,
		MainHotkey:                            loaded.MainHotkey,
		MainHotkeyRegistrationFailed:          loaded.MainHotkeyRegistrationFailed,
		MainHotkeyRegistrationError:           loaded.MainHotkeyRegistrationError,
		SelectionHotkey:                       loaded.SelectionHotkey,
		RefinementHotkey:                      loaded.RefinementHotkey,
		ActionPanelHotkey:                     loaded.ActionPanelHotkey,
		PreviewToggleHotkey:                   loaded.PreviewToggleHotkey,
		ClearQueryHotkey:                      loaded.ClearQueryHotkey,
		RecallQueryHotkey:                     loaded.RecallQueryHotkey,
		NavigationBindings:                    loaded.NavigationBindings,
		NavigationUpHotkey:                    loaded.NavigationUpHotkey,
		NavigationDownHotkey:                  loaded.NavigationDownHotkey,
		NavigationLeftHotkey:                  loaded.NavigationLeftHotkey,
		NavigationRightHotkey:                 loaded.NavigationRightHotkey,
		IgnoreHotkeysOnFullscreen:             loaded.IgnoreHotkeysOnFullscreen,
		FullscreenDetectionSupported:          loaded.FullscreenDetectionSupported,
		IgnoredHotkeyApps:                     ignoredHotkeyApps,
		QueryHotkeys:                          queryHotkeys,
		ResultBindings:                        setting.CloneResultBindings(loaded.ResultBindings),
		QueryAliases:                          queryAliases,
		TrayQueries:                           trayQueries,
		IsLinuxWaylandSession:                 loaded.IsLinuxWaylandSession,
		SelectionQuerySupported:               loaded.SelectionQuerySupported,
		TrayQuerySupported:                    loaded.TrayQuerySupported,
		UsePinYin:                             loaded.UsePinYin,
		SwitchInputMethodABC:                  loaded.SwitchInputMethodABC,
		HideOnStart:                           loaded.HideOnStart,
		OnboardingFinished:                    loaded.OnboardingFinished,
		HideOnLostFocus:                       loaded.HideOnLostFocus,
		ShowTray:                              loaded.ShowTray,
		LangCode:                              string(loaded.LangCode),
		LaunchMode:                            string(loaded.LaunchMode),
		StartPage:                             string(loaded.StartPage),
		HttpProxyEnabled:                      loaded.HTTPProxyEnabled,
		HttpProxyURL:                          loaded.HTTPProxyURL,
		ShowPosition:                          string(loaded.ShowPosition),
		ShowDisplay:                           loaded.ShowDisplay,
		EnableAutoBackup:                      loaded.EnableAutoBackup,
		EnableAutoUpdate:                      loaded.EnableAutoUpdate,
		ManagedUpdateCommand:                  loaded.ManagedUpdateCommand,
		ReleaseChannel:                        string(loaded.ReleaseChannel),
		EnableAnonymousUsageStats:             loaded.EnableAnonymousUsageStats,
		DeveloperAPIEnabled:                   loaded.DeveloperAPIEnabled,
		DeveloperAPIActive:                    loaded.DeveloperAPIActive,
		DeveloperAPIPort:                      loaded.DeveloperAPIPort,
		EnablePrivacyMode:                     loaded.EnablePrivacyMode,
		EnableOfflineMode:                     loaded.EnableOfflineMode,
		CustomPythonPath:                      loaded.CustomPythonPath,
		CustomNodejsPath:                      loaded.CustomNodejsPath,
		CloudSyncServerURL:                    loaded.CloudSyncServerURL,
		AppWidth:                              loaded.AppWidth,
		MaxResultCount:                        loaded.MaxResultCount,
		PluginIdleExitSeconds:                 loaded.PluginIdleExitSeconds,
		EnablePluginStandby:                   loaded.EnablePluginStandby,
		UIDensity:                             string(loaded.UIDensity),
		ThemeID:                               loaded.ThemeID,
		AppFontFamily:                         loaded.AppFontFamily,
		HolidayDecorations:                    loaded.HolidayDecorations,
		ShowHomepageResults:                   loaded.ShowHomepageResults,
		HomepageMaxResultCount:                loaded.HomepageMaxResultCount,
		EnableQueryCompletionHint:             loaded.EnableQueryCompletionHint,
		EnableGlance:                          loaded.EnableGlance,
		PrimaryGlance:                         glanceRef{PluginID: loaded.PrimaryGlance.PluginId, GlanceID: loaded.PrimaryGlance.GlanceId},
		HideGlanceIcon:                        loaded.HideGlanceIcon,
		AIProviders:                           aiProviders,
		AIMCPServers:                          mcpServers,
		AISkills:                              aiSkills,
		AIDisabledBuiltinTools:                append([]string(nil), loaded.AIDisabledBuiltinTools...),
		AIConfigurableBuiltinTools:            aiBuiltinToolInfosFromContract(loaded.AIConfigurableBuiltinTools),
		CloudSyncDisabledPlugins:              append([]string(nil), loaded.CloudSyncDisabledPlugins...),
		CloudSyncCrossPlatformLaunchHotkeys:   loaded.CloudSyncCrossPlatformLaunchHotkeys,
		CloudSyncCrossPlatformQueryHotkeys:    loaded.CloudSyncCrossPlatformQueryHotkeys,
		CloudSyncCrossPlatformLauncherHotkeys: loaded.CloudSyncCrossPlatformLauncherHotkeys,
		HiddenPluginStores:                    append([]string(nil), loaded.HiddenPluginStores...),
		ShowScoreTail:                         loaded.ShowScoreTail,
		ShowPerformanceTail:                   loaded.ShowPerformanceTail,
		ShowPerformanceTailBatch:              loaded.ShowPerformanceTailBatch,
		ShowPerformanceTailPluginQuery:        loaded.ShowPerformanceTailPluginQuery,
		ShowPerformanceTailBackendPrepared:    loaded.ShowPerformanceTailBackendPrepared,
		ShowPerformanceTailUIReceived:         loaded.ShowPerformanceTailUIReceived,
		DebugHolidayDecoration:                loaded.DebugHolidayDecoration,
		DebugHomepageHighlight:                loaded.DebugHomepageHighlight,
		DebugQueryShortcuts:                   loaded.DebugQueryShortcuts,
		DisableQueryHotkeySuggestions:         loaded.DisableQueryHotkeySuggestions,
	}, nil
}

func aiBuiltinToolInfosFromContract(tools []common.AIConfigurableBuiltinTool) []aiBuiltinToolInfo {
	out := make([]aiBuiltinToolInfo, 0, len(tools))
	for _, tool := range tools {
		out = append(out, aiBuiltinToolInfo{Name: tool.Name, Description: tool.Description})
	}
	return out
}

func (a *App) closeSettings() error {
	var settingsView *woxui.ManagedWindow
	if err := a.runOnUI("prepare settings close", func() {
		a.hotkeyRecording.stopHotkeyRecording()
		if form := a.pluginSettings.Form(); form != nil {
			syncFormFieldsEditorLocked(&form.formFieldsState)
			if pluginFormDirty(form.definitions, form.values, form.initial) {
				a.pluginSettings.submitPluginSettings()
			}
		}
		settingsView = a.settingsWindow.view
	}); err != nil {
		return err
	}
	if settingsView == nil {
		return nil
	}
	return settingsView.Close()
}

func (a *App) onSettingsKey(event woxui.KeyEvent) bool {
	if a.generalSettings.developerTokenRotationPending {
		if event.Key == woxui.KeyEscape {
			a.generalSettings.finishDeveloperTokenRotation(false)
		}
		return true
	}
	if a.onPrivacySettingsKey(event) {
		return true
	}
	if a.pluginSettings.onModelManagerKey(event) {
		return true
	}
	if a.cloudSettings.onCloudSettingsKey(event) {
		return true
	}
	if a.generalSettings.ShowDisplayPicker() != nil {
		if event.Key == woxui.KeyEscape {
			a.closeShowDisplayPicker()
		}
		return true
	}
	choicePicker := a.generalSettings.ChoicePicker()
	if choicePicker != nil {
		if event.Key == woxui.KeyEscape {
			a.generalSettings.closeSettingChoicePicker()
			return true
		}
		// Printable keys must reach the native text-input path while the filter field owns focus.
		return !choicePicker.item.filterable
	}
	if a.settingsSearch.onSettingsSearchKey(event) {
		return true
	}
	// A focused search field owns printable keys; stale page editors must not consume them.
	if a.settingsSearch.Focused() {
		return false
	}
	if a.widgets.managerVisible(a.settingsWindow.tab) {
		// The focused widget control already handled its keys. Text edits save on change;
		// an unclaimed Return must not activate the selected row of the hidden General page.
		return event.Key == woxui.KeyEnter && event.Modifiers == 0
	}
	if a.pluginSettings.onPluginSettingsKey(event) {
		return true
	}
	if a.hotkeySettings.onHotkeySettingsKey(event) || a.hotkeySettings.onGeneralQuerySettingsKey(event) {
		return true
	}
	if a.themeSettings.onThemeSettingsKey(event) {
		return true
	}
	themeTab := a.settingsWindow.tab == "theme"
	if themeTab && a.themeSettings.onThemeEditorPreviewKey(event) {
		return true
	}
	if a.aiSettings.onAISettingsKey(event) {
		return true
	}
	if a.generalSettings.onBuiltInSettingsEditorKey(event) {
		return true
	}
	switch event.Key {
	case woxui.KeyArrowUp:
		a.generalSettings.moveSettingRow(-1)
	case woxui.KeyArrowDown:
		a.generalSettings.moveSettingRow(1)
	case woxui.KeyArrowLeft:
		a.generalSettings.activateSetting(-1)
	case woxui.KeyArrowRight:
		a.generalSettings.activateSetting(1)
	case woxui.KeyEnter, woxui.KeySpace:
		a.generalSettings.openOrActivateSetting()
	default:
		return false
	}
	return true
}

func (a *App) settingsSnapshot() settingsSnapshot {
	search := a.settingsSearch.Snapshot()
	update := a.updateSettings.Snapshot()
	plugins := a.pluginSettings.Snapshot()
	hotkey := a.hotkeySettings.Snapshot()
	appearance := a.appearanceSettings.Snapshot()
	theme := a.themeSettings.Snapshot()
	ai := a.aiSettings.Snapshot()
	usage := a.usageSettings.Snapshot()
	about := a.aboutSettings.Snapshot()
	privacy := a.privacySettings.Snapshot()
	dataState := a.dataSettings.Snapshot()
	network := a.networkSettings.Snapshot()
	runtime := a.runtimeSettings.Snapshot()
	cloud := a.cloudSettings.Snapshot()
	general := a.generalSettings.Snapshot()
	var tooltip *settingsInlineTooltipSnapshot
	if current := a.settingsWindow.inlineTooltip; current != nil {
		copy := *current
		tooltip = &settingsInlineTooltipSnapshot{Text: copy.Text, Side: copy.Side, Anchor: copy.Anchor}
	}

	// Resolve controller-owned form pointers in the same UI-thread snapshot transaction.
	pluginForm := a.pluginSettings.Form()
	aiForm := a.aiSettings.Form()
	hotkeyForm := a.hotkeySettings.Form()
	generalForm := a.generalQuerySettingsForm()

	var tableEditor *formTableEditorSnapshot
	if a.formTables.settingsEditor != nil && a.formTableTargetCurrentWithFormsLocked(a.formTables.settingsEditor.target, pluginForm, aiForm, hotkeyForm, generalForm) {
		tableEditor = snapshotFormTableEditorLocked(a.formTables.settingsEditor)
	}
	return settingsSnapshot{
		isDev:       a.isDev,
		tab:         a.settingsWindow.tab,
		row:         a.settingsWindow.row,
		saving:      a.settingsWindow.saving,
		highlight:   a.settingsWindow.flash,
		tooltip:     tooltip,
		search:      search,
		update:      update,
		palette:     settingsPalette(),
		plugins:     plugins,
		hotkey:      hotkey,
		appearance:  appearance,
		theme:       theme,
		ai:          ai,
		tableEditor: tableEditor,
		usage:       usage,
		about:       about,
		privacy:     privacy,
		dataState:   dataState,
		network:     network,
		runtime:     runtime,
		cloud:       cloud,
		general:     general,

		widgetsAvailable: a.widgetService() != nil,
	}
}

func (a *App) selectSettingTab(tab string) {
	// Searching within General reselects the tab. Keep the failed bind's port row available for correction.
	keepPortError := tab == "general" && a.settingsWindow.tab == "general" && a.generalSettings.developerFeedback == "ui_dev_error"
	a.generalSettings.resetDeveloperTokenState()
	if keepPortError {
		a.generalSettings.developerFeedback = "ui_dev_error"
	}
	if tab == "debug" && !a.isDev {
		return
	}
	a.widgets.managing = false
	a.settingsSearch.blurSettingsSearch()
	a.hotkeyRecording.stopHotkeyRecording()
	loadTheme := false
	loadUsage := false
	loadAbout := false
	loadAIProviders := false
	loadGlanceCatalog := false
	loadSystemFonts := false
	loadData := false
	loadRuntime := false
	loadCloud := false
	loadUpdateChannels := false
	a.generalSettings.SetChoicePicker(nil)
	a.generalSettings.SetShowDisplayPicker(nil)
	if tab == "plugins" {
		if a.pluginSettings.SearchEditor() == nil {
			a.pluginSettings.SetSearchEditor(woxui.NewTextEditor(""))
		}
		a.pluginSettings.SetSearchFocused(true)
		a.settingsSearch.SetFocused(false)
		a.settingsSearch.SetPanel(false)
	} else {
		a.pluginSettings.SetSearchFocused(false)
	}
	if a.settingsWindow.tab != tab {
		if form := a.pluginSettings.Form(); form != nil {
			syncFormFieldsEditorLocked(&form.formFieldsState)
			form.active = false
			if pluginFormDirty(form.definitions, form.values, form.initial) {
				a.pluginSettings.submitPluginSettings()
			}
		}
		a.settingsWindow.selectTabLocked(tab)
		if tab == "hotkey" {
			a.hotkeySettings.loadShortcuts(a.generalSettings.Data())
		}
		a.generalSettings.EndEdit()
		a.cloudSettings.SetForm(nil)
		a.cloudSettings.SetPluginDialog(nil)
		a.cloudSettings.SetConfigNotesOpen(false)
		a.cloudSettings.SetStorageDialogOpen(false)
		a.cloudSettings.SetBackupsDialogOpen(false)
		if tab != "plugins" {
			a.pluginSettings.installGuideID = ""
			a.pluginSettings.abandonModelManager()
		}
		if themeEditor := a.themeSettings.ThemeEditor(); themeEditor != nil {
			themeEditor.active = false
		}
		if tab != "theme" {
			a.themeSettings.leaveThemePage()
		}
	}
	if form := a.aiSettings.Form(); form != nil {
		form.active = tab == "ai"
		if tab == "ai" {
			setFormFieldsFocusLocked(form, 0)
		}
	}
	if tab == "hotkey" {
		a.hotkeySettings.resetPage()
	}
	if hotkeyForm := a.hotkeySettings.Form(); hotkeyForm != nil {
		hotkeyForm.active = tab == "hotkey"
	}
	if generalForm := a.generalSettings.Form(); generalForm != nil {
		generalForm.active = tab == "general"
		if tab != "general" {
			a.generalSettings.SetFormFocused(false)
		}
	}
	if tab == "theme" && a.themeSettings.ThemesMode() == "" {
		a.themeSettings.SetThemesMode("installed")
	}
	if tab == "processes" {
		a.runtimeSettings.pollPluginProcesses()
		util.Go(a.lifecycleCtx, "reload runtime plugin processes", a.runtimeSettings.reloadPluginProcesses)
	}
	if tab == "privacy" {
		a.pluginSettings.preloadCatalog(false)
	}
	if tab == "plugins" && a.pluginSettings.PluginsLoaded() {
		a.pluginSettings.loadPluginHotkeys()
	}
	if tab == "plugins" && !a.pluginSettings.PluginsLoaded() && !a.pluginSettings.PluginsLoading() {
		a.pluginSettings.showPluginCatalog(a.pluginSettings.PluginsStore(), 0)
	}
	themeEditor := a.themeSettings.ThemeEditor()
	loadTheme = tab == "theme" && a.themeSettings.ThemesMode() == "editor" && (themeEditor == nil || !strings.HasPrefix(themeEditor.key, "settings-theme|"))
	if tab == "theme" {
		a.themeSettings.showThemeCatalog()
		a.themeSettings.preloadDemoWallpaper(true)
	}
	usageSnap := a.usageSettings.Snapshot()
	loadUsage = tab == "usage" && !usageSnap.Loaded && !usageSnap.Loading
	aboutSnap := a.aboutSettings.Snapshot()
	loadAbout = (tab == "about" || tab == "privacy") && !aboutSnap.Loaded && !aboutSnap.Loading
	aiSnap := a.aiSettings.Snapshot()
	loadAIProviders = tab == "ai" && !aiSnap.ProvidersLoaded && !aiSnap.ProvidersLoading
	appearanceSnap := a.appearanceSettings.Snapshot()
	loadGlanceCatalog = tab == "appearance" && !appearanceSnap.GlanceCatalogLoaded && !appearanceSnap.GlanceCatalogLoading
	loadSystemFonts = tab == "appearance" && !appearanceSnap.FontsLoaded && !appearanceSnap.FontsLoading
	dataSnap := a.dataSettings.Snapshot()
	loadData = tab == "data" && !dataSnap.Loaded && !dataSnap.Loading
	runtimeSnap := a.runtimeSettings.Snapshot()
	loadRuntime = tab == "runtime" && !runtimeSnap.Loaded && !runtimeSnap.Loading
	loadCloud = tab == "cloud" && !a.cloudSettings.Loaded() && !a.cloudSettings.Loading()
	loadBilling := tab == "cloud" && !a.cloudSettings.BillingCurrent() && !a.cloudSettings.BillingLoading()
	updateSnap := a.updateSettings.Snapshot()
	loadUpdateChannels = tab == "updates" && len(updateSnap.ChannelVersions) == 0 && !updateSnap.ChannelsLoading
	a.updateSettingsTextInput(false)
	if loadTheme {
		util.Go(a.lifecycleCtx, "load settings theme editor", func() {
			if err := a.themeSettings.loadSettingsThemeEditor(); err != nil {
				_ = a.runOnUI("apply theme editor load error", func() {
					a.themeSettings.SetThemesError(err.Error())
					a.settingsWindow.invalidateSettingsWindow()
				})
			}
		})
	}
	if loadUsage {
		util.Go(a.lifecycleCtx, "reload usage stats", func() {
			a.reloadUsageStats(a.currentUsagePeriod())
		})
	}
	if loadAbout {
		util.Go(a.lifecycleCtx, "reload about version", a.reloadAboutVersion)
	}
	if loadAIProviders {
		util.Go(a.lifecycleCtx, "load AI provider catalog", a.aiSettings.loadAIProviderCatalog)
	}
	if loadGlanceCatalog {
		util.Go(a.lifecycleCtx, "load glance catalog", a.loadGlanceCatalog)
	}
	if loadSystemFonts {
		util.Go(a.lifecycleCtx, "load system font families", a.loadSystemFontFamilies)
	}
	if loadData {
		util.Go(a.lifecycleCtx, "reload data settings", a.dataSettings.reloadDataSettings)
	}
	if loadRuntime {
		util.Go(a.lifecycleCtx, "reload runtime statuses", a.runtimeSettings.reloadRuntimeStatuses)
	}
	if loadCloud {
		util.Go(a.lifecycleCtx, "reload cloud sync", a.cloudSettings.reloadCloudSync)
	} else if loadBilling {
		// Sync status can become loaded via silent progress refresh without prices.
		a.cloudSettings.ensureCloudBillingPlan()
	}
	if loadUpdateChannels {
		util.Go(a.lifecycleCtx, "reload update channel versions", a.reloadUpdateChannelVersions)
	}
	a.settingsWindow.invalidateSettingsWindow()
}

// selectSettingsNavItem keeps hierarchical Flutter routes mapped onto the existing page and catalog state.
func (a *App) selectSettingsNavItem(item settingNavSpec) {
	if item.parent || item.tab == "" {
		return
	}
	currentTab := a.settingsWindow.tab
	if item.tab == "plugins" {
		store := item.mode == "store"
		if currentTab == "plugins" {
			a.pluginSettings.switchPluginList(store)
			return
		}
		if a.pluginSettings.PluginsStore() != store {
			a.pluginSettings.showPluginCatalog(store, 0)
		}
		a.selectSettingTab("plugins")
		return
	}
	if item.tab == "theme" {
		mode := item.mode
		if currentTab == "theme" {
			a.themeSettings.switchThemeSettingsMode(mode)
			return
		}
		if a.themeSettings.ThemesMode() != mode {
			a.themeSettings.resetThemeCatalog(mode)
		}
		a.selectSettingTab("theme")
		return
	}
	a.selectSettingTab(item.tab)
	if item.mode == widgetSettingsPath {
		a.widgets.openManager()
	}
}

func (a *App) moveSettingTab(delta int) {
	current := a.settingsWindow.tab
	index := 0
	tabs := settingTabs(a.isDev)
	for candidate, tab := range tabs {
		if tab.id == current {
			index = candidate
			break
		}
	}
	index = (index + delta + len(tabs)) % len(tabs)
	a.selectSettingTab(tabs[index].id)
}

func (c *generalSettingsController) moveSettingRow(delta int) {
	snapshot := c.settingsSnapshot()
	items := settingItemsForSnapshot(snapshot)
	if len(items) == 0 {
		return
	}
	c.settings.row = (c.settings.row + delta + len(items)) % len(items)
	c.settings.invalidateSettingsWindow()
}

func (c *generalSettingsController) selectSettingRow(index int) {
	c.settingsSearch().blurSettingsSearch()
	snapshot := c.settingsSnapshot()
	items := settingItemsForSnapshot(snapshot)
	if index < 0 || index >= len(items) {
		return
	}
	if c.EditKey() != "" {
		if c.settings.row != index {
			return
		}
		c.settings.invalidateSettingsWindow()
		return
	}
	c.settings.row = index
	c.SetFormFocused(false)
	c.hotkeySettings().SetFocused(false)
	// Pointer-selected rows are already visible; moving the viewport here would invalidate popup anchors captured by the same click.
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

func (c *generalSettingsController) activateSetting(direction int) {
	snapshot := c.settingsSnapshot()
	items := settingItemsForSnapshot(snapshot)
	if snapshot.saving || snapshot.row < 0 || snapshot.row >= len(items) {
		return
	}
	item := items[snapshot.row]
	if network.IsOffline() && (item.key == "EnableAutoUpdate" || item.key == "EnableAnonymousUsageStats") {
		return
	}
	if item.disabled {
		return
	}
	if item.key == "LangCode" {
		c.openSettingChoicePicker(c.localizedSettingItem(item))
		return
	}
	if item.key == "UsagePeriod" {
		next, ok := nextSettingChoice(item, direction)
		if ok {
			util.Go(c.lifecycleCtx, "reload usage stats", func() {
				c.reloadUsageStats(next.value)
			})
		}
		return
	}
	if item.text {
		c.startBuiltInSettingEdit(item, -1)
		return
	}
	next, ok := nextSettingChoice(item, direction)
	if !ok {
		return
	}
	c.settings.invalidateSettingsWindow()
	c.startGeneralSettingSave("save setting choice", item, next)
}

// startBuiltInSettingEdit gives a core-backed text value shared editor and native IME ownership.
func (c *generalSettingsController) startBuiltInSettingEdit(item settingItem, caret int) {
	if !item.text {
		return
	}
	if c.settings.saving {
		return
	}
	if c.EditKey() != item.key || c.Editor() == nil {
		if !c.StartEdit(item.key, item.value, caret) {
			return
		}
	} else if caret >= 0 {
		c.Editor().SetCaret(caret)
	}
	c.updateSettingsText(true)
	c.settings.invalidateSettingsWindow()
}

// cancelBuiltInSettingEdit discards an unsaved text value without mutating the loaded settings snapshot.
func (c *generalSettingsController) cancelBuiltInSettingEdit() {
	c.EndEdit()
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

// submitBuiltInSettingEdit persists the active text row through the shared general settings service.
func (c *generalSettingsController) submitBuiltInSettingEdit() {
	snapshot := c.settingsSnapshot()
	if snapshot.general.EditKey == "" || snapshot.saving {
		return
	}
	items := settingItemsForSnapshot(snapshot)
	index := -1
	for candidate, item := range items {
		if item.key == snapshot.general.EditKey && item.text {
			index = candidate
			break
		}
	}
	if index < 0 {
		c.cancelBuiltInSettingEdit()
		return
	}
	item := items[index]
	value := snapshot.general.Editing.Text
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
	c.startGeneralSettingSave("save setting text value", item, settingChoice{value: value, label: value})
}

// blurBuiltInSettingEdit ends a built-in text session when its field loses focus.
// A press blurs the field on pointer-down and activates the clicked control on pointer-up,
// so a changed value waits for that click and is written with it when the click saves another setting.
func (c *generalSettingsController) blurBuiltInSettingEdit(item settingItem) {
	if !item.text || c.settings.saving || c.EditKey() != item.key {
		return
	}
	value := item.value
	if editor := c.Editor(); editor != nil {
		value = editor.State().Text
	}
	c.cancelBuiltInSettingEdit()
	if value == item.value {
		return
	}
	if c.settings.host != nil && c.settings.host.DispatchingPointer() {
		c.settings.pendingBuiltInText = &pendingBuiltInText{key: item.key, value: value}
		return
	}
	c.startGeneralSettingSave("save setting text value", item, settingChoice{value: value, label: value})
}

// finishSettingsPointer writes a blurred text value when the click that left the field did not save one itself.
func (c *generalSettingsController) finishSettingsPointer(event woxui.PointerEvent) {
	if event.Kind != woxui.PointerUp || event.Button != woxui.PointerButtonPrimary || c.settings.saving || c.settings.pendingBuiltInText == nil {
		return
	}
	pending := *c.settings.pendingBuiltInText
	c.startGeneralSettingSave("save setting text value", settingItem{key: pending.key, text: true}, settingChoice{value: pending.value, label: pending.value})
	c.settings.invalidateSettingsWindow()
}

// onBuiltInSettingsEditorKey keeps text editing separate from rail and choice navigation.
func (c *generalSettingsController) onBuiltInSettingsEditorKey(event woxui.KeyEvent) bool {
	if !event.Down || event.Composing {
		return false
	}
	active := c.settings.open && c.EditKey() != "" && c.Editor() != nil
	saving := c.settings.saving
	if !active {
		return false
	}
	if saving {
		return true
	}
	if event.Key == woxui.KeyEscape {
		c.cancelBuiltInSettingEdit()
		return true
	}
	if event.Key == woxui.KeyEnter || (event.Modifiers.HasPrimary() && event.Key == woxui.Key("s")) {
		c.submitBuiltInSettingEdit()
		return true
	}
	return false
}

// setBuiltInSettingEditValue keeps only the committed business value in launcher state.
func (c *generalSettingsController) setBuiltInSettingEditValue(item settingItem, value string) {
	if c.settings.open && c.EditKey() == item.key {
		c.SetEditText(item.key, value)
	}
	c.settings.invalidateSettingsWindow()
}

// onBuiltInSettingsTextInput commits native text and IME events into the active settings editor.
func (c *generalSettingsController) onBuiltInSettingsTextInput(_ woxui.TextInputEvent) bool {
	choicePickerOpen := c.ChoicePicker() != nil
	if choicePickerOpen {
		return true
	}
	active := c.settings.open && !c.settings.saving && c.EditKey() != "" && c.Editor() != nil
	return active
}

// browseBuiltInSettingFile uses the common Window picker and leaves persistence on explicit Enter.
func (c *generalSettingsController) browseBuiltInSettingFile(item settingItem) {
	if !item.text || !item.browseFile {
		return
	}
	settingsWindow := c.settings.settingsNativeWindow()
	if settingsWindow == nil {
		return
	}
	path, err := settingsWindow.PickFile(woxui.FileDialogOptions{})
	if err != nil {
		util.GetLogger().Warn(c.lifecycleCtx, "select setting file failed: "+diagnostic.ErrorKind(err))
		return
	}
	if path == "" {
		return
	}
	c.startBuiltInSettingEdit(item, -1)
	c.SetEditText(item.key, path)
	c.settings.invalidateSettingsWindow()
}

func (a *settingsWindowController) beginSettingSave() {
	a.saving = true
}

// pendingBuiltInText is one blurred text value waiting to be written with the click that left the field.
type pendingBuiltInText struct {
	key   string
	value string
}

// startGeneralSettingSave writes one setting and, when a blurred text value is still waiting, writes that first.
func (c *generalSettingsController) startGeneralSettingSave(job string, item settingItem, choice settingChoice) {
	leadingKey, leadingValue := "", ""
	if c.settings.pendingBuiltInText != nil && c.settings.pendingBuiltInText.key != item.key {
		leadingKey = c.settings.pendingBuiltInText.key
		leadingValue = c.settings.pendingBuiltInText.value
	}
	c.settings.pendingBuiltInText = nil
	c.settings.beginSettingSave()
	c.settings.runSave(c.lifecycleCtx, job, func() {
		if leadingKey != "" {
			if err := c.writeGeneralSetting(leadingKey, leadingValue); err != nil {
				c.saveSettingFailed(leadingKey, err)
				return
			}
		}
		c.saveSetting(item, choice)
	})
}

// writeGeneralSetting persists one key without reloading the settings snapshot.
func (c *generalSettingsController) writeGeneralSetting(key, value string) error {
	if c.services == nil {
		return fmt.Errorf("settings services are unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return c.services.UpdateGeneralSetting(ctx, c.sessionID, key, value)
}

// saveSettingFailed releases the saving flag when a leading write fails before the main save.
func (c *generalSettingsController) saveSettingFailed(key string, err error) {
	_ = c.runOnUI("apply general setting save", func() {
		c.settings.saving = false
		if strings.HasPrefix(key, "DeveloperAPI") {
			c.developerFeedback = "ui_dev_error"
		}
		util.GetLogger().Warn(c.lifecycleCtx, "save setting failed: "+diagnostic.ErrorKind(err))
		c.settings.invalidateSettingsWindow()
	})
}

// Refresh only the login item after an external change. Rebuilding all forms
// on focus would discard drafts in unrelated Settings pages.
func (c *generalSettingsController) refreshAutostart(failed bool) {
	if !c.settings.open || c.settings.saving {
		return
	}
	revision := c.reloadRevision.Add(1)
	util.Go(c.lifecycleCtx, "refresh login item", func() {
		ctx, cancel := context.WithTimeout(c.lifecycleCtx, 5*time.Second)
		defer cancel()
		status, err := c.services.AutostartStatus(ctx, c.sessionID)
		if err != nil {
			status = autostart.Unavailable
		}
		_ = c.runOnUI("apply login item status", func() {
			if !c.settings.open || c.settings.saving || revision <= c.autostartRevision {
				return
			}
			c.autostartRevision = revision
			c.Update(func(data *settingsData) {
				data.Autostart = status
				data.AutostartFailed = failed
			})
			c.settings.invalidateSettingsWindow()
		})
	})
}

func (a *App) saveSetting(item settingItem, choice settingChoice) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	err := a.services.UpdateGeneralSetting(ctx, a.sessionID, item.key, choice.value)
	if err == nil && item.key == "CloudSyncServerUrl" {
		err = a.services.LogoutAccount(ctx, a.sessionID)
	}
	cancel()
	if err == nil && (item.key == "CustomPythonPath" || item.key == "CustomNodejsPath") {
		runtime := "NODEJS"
		if item.key == "CustomPythonPath" {
			runtime = "PYTHON"
		}
		// Persist first so the replacement host resolves the new path. A host failure
		// must not turn a successful setting save into an unsaved edit.
		restartCtx, restartCancel := context.WithTimeout(context.Background(), 20*time.Second)
		if restartErr := a.services.RestartRuntime(restartCtx, a.sessionID, runtime); restartErr != nil {
			util.GetLogger().Error(restartCtx, fmt.Sprintf("restart %s after saving executable path: %s", runtime, diagnostic.ErrorKind(restartErr)))
		}
		restartCancel()
	}
	if err == nil {
		err = a.reloadSettings()
	}
	if err == nil && item.key == "LangCode" {
		err = a.reloadTranslations()
	}
	restoreTextInput := false
	refreshGlance := false
	reloadGlanceCatalog := false
	_ = a.runOnUI("apply general setting save", func() {
		a.settingsWindow.saving = false
		if item.key == "EnableAutostart" && err != nil {
			a.generalSettings.refreshAutostart(true)
		}
		if strings.HasPrefix(item.key, "DeveloperAPI") || item.key == "EnablePrivacyMode" {
			a.generalSettings.resetDeveloperTokenState()
			if err != nil && item.key != "EnablePrivacyMode" {
				a.generalSettings.developerFeedback = "ui_dev_error"
			}
		}
		if a.generalSettings.EditKey() == item.key {
			if err == nil {
				a.generalSettings.EndEdit()
			} else if item.text {
				a.generalSettings.Editor().SetText(choice.value, false)
				restoreTextInput = true
			}
		}
		if item.key == "EnableOfflineMode" || item.key == "EnablePrivacyMode" {
			if err != nil {
				a.privacySettings.SetError(err.Error())
			} else {
				a.privacySettings.SetError("")
			}
		}
		if err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "save setting failed: "+diagnostic.ErrorKind(err))
		}
		if err == nil && (item.key == "EnableGlance" || item.key == "PrimaryGlance") {
			a.glance.stopGlanceLocked(true)
			refreshGlance = a.glanceEligibleLocked()
		}
		if err == nil && item.key == "LangCode" {
			reloadGlanceCatalog = true
		}
		a.updateSettingsTextInput(restoreTextInput)
		a.settingsWindow.invalidateSettingsWindow()
	})
	if reloadGlanceCatalog {
		util.Go(a.lifecycleCtx, "reload glance catalog after language change", a.reloadGlanceCatalogFromCore)
	}
	if refreshGlance {
		util.Go(a.lifecycleCtx, "refresh glance after settings change", func() {
			a.glance.refreshGlance("settingsChanged", "", nil)
		})
	}
	if item.key == "CustomPythonPath" || item.key == "CustomNodejsPath" {
		if err != nil {
			a.runtimeSettings.SetError(err.Error())
		} else {
			a.runtimeSettings.SetError("")
			util.Go(a.lifecycleCtx, "reload runtime statuses", a.runtimeSettings.reloadRuntimeStatuses)
		}
	}
	switch item.key {
	case "PluginIdleExitSeconds", "EnablePluginStandby":
		if err != nil {
			a.runtimeSettings.SetProcessSettingError(item.key, err.Error())
		} else {
			a.runtimeSettings.SetProcessSettingError(item.key, "")
			util.Go(a.lifecycleCtx, "reload plugin processes after settings change", a.runtimeSettings.reloadPluginProcesses)
		}
	}
	a.publishSettingsChanged(item.key)
}

// openInstalledPluginSettings jumps from another Settings page to one installed plugin's detail page.
// It runs on the UI thread and mirrors the dirty-form guard used by settings search results.
func (a *App) openInstalledPluginSettings(pluginID string) {
	if pluginID == "" {
		return
	}
	if a.pluginSettings.openCachedInstalledPlugin(pluginID) {
		return
	}
	if form := a.pluginSettings.Form(); form != nil {
		syncFormFieldsEditorLocked(&form.formFieldsState)
		if pluginFormDirty(form.definitions, form.values, form.initial) {
			a.pluginSettings.submitPluginSettings()
		}
	}
	a.pluginSettings.SetPluginsStore(false)
	a.pluginSettings.SetPluginsLoaded(false)
	a.pluginSettings.SetPluginsLoading(true)
	a.pluginSettings.SetPluginsError("")
	a.pluginSettings.SetSelected(-1)
	a.pluginSettings.SetForm(nil)
	a.selectSettingTab("plugins")
	util.Go(a.lifecycleCtx, "open plugin settings", func() {
		if err := a.pluginSettings.reloadPlugins(false, pluginID); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "open plugin settings failed: "+diagnostic.ErrorKind(err))
		}
	})
}

func settingTabForPath(path string) string {
	switch strings.TrimSpace(path) {
	case "", "/", "/general", "/general/homepage", widgetSettingsPath, legacyWidgetSettingsPath:
		return "general"
	case "/ui", "/appearance":
		return "appearance"
	case "/hotkeys", "hotkeys", "/query/hotkeys", "/hotkey":
		return "hotkey"
	case "/network":
		return "general"
	case "/data", "/data/backup", "/data.backup", "data", "data.backup":
		return "data"
	case "/data/cloudsync", "/cloud", "/cloud-sync", "data.cloudsync":
		return "cloud"
	case "/runtime", "/plugins/runtime", "plugins.runtime":
		return "runtime"
	case "/processes", "/plugins/processes", "plugins.processes":
		return "processes"
	case "/themes", "/themes/installed", "themes.installed", "/themes/store", "themes.store", "/themes/edit", "/themes.edit", "themes.edit":
		return "theme"
	case "/plugin", "/plugins", "/plugins/installed", "plugins.installed", "/plugin/setting":
		return "plugins"
	case "/plugins/store", "plugins.store":
		return "plugins"
	case "/ai", "ai":
		return "ai"
	case "/debug", "debug":
		return "debug"
	case "/update", "/updates":
		return "updates"
	case "/privacy", "privacy":
		return "privacy"
	case "/usage", "usage":
		return "usage"
	case "/about", "about":
		return "about"
	default:
		return "general"
	}
}

// Resolve parents in declaration order. A hidden row points to the closest
// visible ancestor so searches for deeper descendants still have a target.
func visibleSettingItems(items []settingItem) []settingItem {
	visible := items[:0]
	targets := make(map[string]int, len(items))
	for _, item := range items {
		if condition := item.visibleWhen; condition.key != "" {
			index, found := targets[condition.key]
			if !found {
				continue
			}
			parent := &visible[index]
			if parent.key != condition.key || !condition.matches(*parent) {
				targets[item.key] = index
				parent.hiddenChildren = append(parent.hiddenChildren, settingItem{key: item.key, title: item.title})
				continue
			}
			// Multi-level dependencies share one visual indent and one section.
			item.sectionRoot = parent.sectionKey()
		}
		targets[item.key] = len(visible)
		visible = append(visible, item)
	}
	return visible
}

// settingItemsForSnapshot adds page-local controls without storing them in the core settings snapshot.
func settingItemsForSnapshot(snapshot settingsSnapshot) []settingItem {
	if snapshot.tab == "usage" {
		return []settingItem{{
			key: "UsagePeriod", title: "Reporting period", value: snapshot.usage.Period,
			choices: []settingChoice{{"7d", "7 days"}, {"30d", "30 days"}, {"365d", "365 days"}, {"all", "All time"}},
		}}
	}
	if snapshot.tab == "ai" || snapshot.tab == "data" || snapshot.tab == "cloud" || snapshot.tab == "plugins" || snapshot.tab == "theme" || snapshot.tab == "about" {
		return nil
	}
	items := visibleSettingItems(settingDefinitions(snapshot))
	if snapshot.tab == "updates" {
		for index := range items {
			if items[index].key == "ReleaseChannel" {
				items[index].trailers = updateChannelVersionTrailers(snapshot.update.ChannelVersions)
				break
			}
		}
	}
	if snapshot.tab == "appearance" {
		if len(snapshot.general.Languages) > 0 {
			for index := range items {
				if items[index].key == "LangCode" {
					items[index].choices = append([]settingChoice(nil), snapshot.general.Languages...)
					break
				}
			}
		}
		font := systemFontSettingItem(snapshot)
		insertAt := appearanceFontInsertIndex(items)
		items = append(items[:insertAt], append([]settingItem{font}, items[insertAt:]...)...)
	}
	return items
}

// appearanceFontInsertIndex keeps the font picker after the launcher size controls
// even when language is the first appearance row.
func appearanceFontInsertIndex(items []settingItem) int {
	for index, item := range items {
		if item.key == "EnableQueryCompletionHint" {
			return index
		}
	}
	return min(5, len(items))
}

func debugHolidayDecorationSettingItem(current string) settingItem {
	all := decoration.All()
	choices := make([]settingChoice, 0, len(all)+1)
	choices = append(choices, settingChoice{value: "", label: "Automatic"})
	value := ""
	for _, d := range all {
		choices = append(choices, settingChoice{value: d.ID, label: d.NameKey})
		if d.ID == current {
			value = current
		}
	}
	return settingItem{
		key:         "DebugHolidayDecoration",
		title:       "Holiday decoration preview",
		description: "Preview any registered holiday decoration without changing the system date",
		value:       value,
		choices:     choices,
	}
}

func debugFeatureTipSettingItem(current string) settingItem {
	all := plugin.ListFeatureTips()
	choices := make([]settingChoice, 0, len(all)+1)
	choices = append(choices, settingChoice{value: "", label: "Automatic"})
	value := ""
	for _, h := range all {
		choices = append(choices, settingChoice{value: h.ID, label: h.NameKey})
		if h.ID == current {
			value = current
		}
	}
	return settingItem{
		key:         "DebugHomepageHighlight",
		title:       "Feature tip preview",
		description: "Preview a registered feature tip without meeting its display conditions",
		value:       value,
		choices:     choices,
	}
}

func primaryGlanceSettingItem(snapshot settingsSnapshot) settingItem {
	appearance := snapshot.appearance
	current := snapshot.general.Data.PrimaryGlance
	currentValue := glanceRefJSON(current)
	choices := make([]settingChoice, 0, len(appearance.GlanceCatalog)+1)
	trailers := make(map[string]string, len(appearance.GlanceCatalog))
	icons := make(map[string]woxImage, len(appearance.GlanceCatalog))
	found := false
	for _, glance := range appearance.GlanceCatalog {
		value := glanceRefJSON(glance.Ref)
		label := glance.Name
		if strings.TrimSpace(label) == "" {
			label = glance.Ref.GlanceID
		}
		choices = append(choices, settingChoice{value: value, label: label})
		icons[value] = glance.Icon
		if glance.Preview != nil {
			trailers[value] = glance.Preview.Text
			if glance.Preview.Icon.ImageData != "" {
				icons[value] = glance.Preview.Icon
			}
		}
		if glance.Ref == current {
			found = true
		}
	}
	if !found && current.PluginID != "" && current.GlanceID != "" {
		choices = append([]settingChoice{{value: currentValue, label: current.GlanceID}}, choices...)
	}
	description := "Select the status shown in the global query box"
	if appearance.GlanceCatalogError != "" {
		description = "Could not load Glance providers: " + appearance.GlanceCatalogError
	}
	return settingItem{key: "PrimaryGlance", visibleWhen: settingEquals("EnableGlance", "true"), title: "Primary glance", description: description, value: currentValue, choices: choices, trailers: trailers, icons: icons}
}

func glanceRefJSON(ref glanceRef) string {
	encoded, _ := json.Marshal(ref)
	return string(encoded)
}

// resultCountChoices includes both endpoints of the setting's range.
func resultCountChoices(minCount, maxCount int) []settingChoice {
	choices := make([]settingChoice, 0, maxCount-minCount+1)
	for count := minCount; count <= maxCount; count++ {
		label := strconv.Itoa(count)
		choices = append(choices, settingChoice{value: label, label: label})
	}
	return choices
}

func developerPortItem(port int) settingItem {
	return settingItem{key: "DeveloperAPIPort", title: "Port", value: strconv.Itoa(port), text: true, controlWidth: 140}
}

// settingDefinitions declares rows before resolving their visibility.
func settingDefinitions(snapshot settingsSnapshot) []settingItem {
	tab, data := snapshot.tab, snapshot.general.Data
	boolValue := func(value bool) string {
		if value {
			return "true"
		}
		return "false"
	}
	switch tab {
	case "appearance":
		widthChoices := make([]settingChoice, 0, 21)
		for width := 600; width <= 1600; width += 50 {
			widthChoices = append(widthChoices, settingChoice{value: fmt.Sprintf("%d", width), label: fmt.Sprintf("%d", width)})
		}
		return []settingItem{
			{key: "LangCode", title: "Language", description: "Language used by Wox", value: data.LangCode, choices: []settingChoice{{data.LangCode, data.LangCode}}},
			{key: "ShowPosition", title: "Window position", description: "Display used when Wox opens", value: data.ShowPosition, choices: []settingChoice{{"mouse_screen", "Mouse display"}, {"active_screen", "Active display"}, {"last_location", "Last location"}, {"specific_screen", "Specific screen"}}},
			{key: "ShowDisplay", title: "Screen", visibleWhen: settingEquals("ShowPosition", string(setting.PositionTypeSpecificScreen))},
			{key: "ShowTray", title: "Tray icon", description: "Show Wox in the system tray or menu bar", value: boolValue(data.ShowTray), choices: boolChoices},
			{key: "AppWidth", title: "Launcher width", description: "Logical width of the query and result window", value: fmt.Sprintf("%d", data.AppWidth), choices: widthChoices},
			{key: "UiDensity", title: "UI density", description: "Spacing and row size across the launcher", value: data.UIDensity, choices: []settingChoice{{"compact", "Compact"}, {"normal", "Normal"}, {"comfortable", "Comfortable"}, {"large", "Large"}}},
			{key: "EnableQueryCompletionHint", title: "Query completion hints", description: "Show completion text while typing", value: boolValue(data.EnableQueryCompletionHint), choices: boolChoices},
			{key: "HolidayDecorations", title: "i18n:ui_holiday_decorations", description: "i18n:ui_holiday_decorations_tips", value: boolValue(data.HolidayDecorations), choices: boolChoices},
			{key: "MaxResultCount", title: "Maximum results", description: "Number of result rows visible before scrolling", value: fmt.Sprintf("%d", data.MaxResultCount), choices: resultCountChoices(setting.MinDisplayResultCount, setting.MaxDisplayResultCount)},
			{key: "EnableGlance", title: "Glance", description: "Show glance content beside the query", value: boolValue(data.EnableGlance), choices: boolChoices},
			primaryGlanceSettingItem(snapshot),
			{key: "HideGlanceIcon", visibleWhen: settingEquals("EnableGlance", "true"), title: "Hide glance icon", description: "Keep the query box visually minimal", value: boolValue(data.HideGlanceIcon), choices: boolChoices},
		}
	case "hotkey":
		navigation, _ := navigationSettings(data)
		items := []settingItem{navigation}
		// Native fullscreen on macOS also covers everyday work, so this restriction is unsupported.
		if !util.IsMacOS() {
			items = append(items, settingItem{key: "IgnoreHotkeysOnFullscreen", value: boolValue(data.IgnoreHotkeysOnFullscreen), choices: boolChoices, disabled: !data.FullscreenDetectionSupported})
		}
		return items
	case "runtime":
		return []settingItem{
			{key: "CustomNodejsPath", title: "Node.js executable", description: "Optional Node.js 20 or newer executable", value: data.CustomNodejsPath, text: true, browseFile: true},
			{key: "CustomPythonPath", title: "Python executable", description: "Optional Python 3.10 or newer executable", value: data.CustomPythonPath, text: true, browseFile: true},
		}
	case "processes":
		idleSeconds := data.PluginIdleExitSeconds
		if idleSeconds < setting.MinPluginIdleExitSeconds {
			idleSeconds = setting.DefaultPluginIdleExitSeconds
		}
		return []settingItem{
			{key: "PluginIdleExitSeconds", title: "Idle exit timeout", description: "Automatically stop idle on-demand plugins after this many seconds (minimum 30)", value: fmt.Sprintf("%d", idleSeconds), text: true},
			{key: "EnablePluginStandby", value: boolValue(data.EnablePluginStandby), choices: boolChoices},
		}
	case "debug":
		timing := settingEquals("ShowPerformanceTail", "true")
		return []settingItem{
			{key: "CloudSyncServerUrl", title: "Cloud Sync server", description: "Switching endpoints logs out the current cloud account", value: normalizedCloudSyncServerURL(data.CloudSyncServerURL), choices: []settingChoice{{"https://sync.woxlauncher.com", "Production"}, {"http://127.0.0.1:8787", "Local"}}},
			{key: "ShowScoreTail", title: "Score tails", description: "Show ranking scores on query results", value: boolValue(data.ShowScoreTail), choices: boolChoices},
			{key: "ShowPerformanceTail", title: "Performance tails", description: "Show query timing diagnostics on results", value: boolValue(data.ShowPerformanceTail), choices: boolChoices},
			{key: "ShowPerformanceTailBatch", title: "Batch timing", description: "Show the result batch and queue timing", value: boolValue(data.ShowPerformanceTailBatch), choices: boolChoices, visibleWhen: timing},
			{key: "ShowPerformanceTailPluginQuery", title: "Plugin query timing", description: "Show time spent querying each plugin", value: boolValue(data.ShowPerformanceTailPluginQuery), choices: boolChoices, visibleWhen: timing},
			{key: "ShowPerformanceTailBackendPrepared", title: "Backend prepared timing", description: "Show time until core prepared the response", value: boolValue(data.ShowPerformanceTailBackendPrepared), choices: boolChoices, visibleWhen: timing},
			{key: "ShowPerformanceTailUiReceived", title: "UI received timing", description: "Show time until the Go UI received the result", value: boolValue(data.ShowPerformanceTailUIReceived), choices: boolChoices, visibleWhen: timing},
			debugHolidayDecorationSettingItem(data.DebugHolidayDecoration),
			debugFeatureTipSettingItem(data.DebugHomepageHighlight),
			{key: "DebugQueryShortcuts", value: boolValue(data.DebugQueryShortcuts), choices: boolChoices},
		}
	case "updates":
		if data.ManagedUpdateCommand != "" {
			return nil
		}
		return []settingItem{
			{key: "EnableAutoUpdate", title: "Enable auto update", description: "Download updates in the background and wait for confirmation before installing", value: boolValue(data.EnableAutoUpdate), choices: boolChoices},
			{key: "ReleaseChannel", title: "Update channel", description: "Choose whether Wox checks the stable update channel or the beta update channel", value: data.ReleaseChannel, choices: []settingChoice{{"stable", "Stable channel"}, {"beta", "Beta channel"}}},
		}
	case "privacy":
		return []settingItem{
			{key: "EnablePrivacyMode", title: "Clear local data on exit", description: "Clear local data after exit while retaining non-sensitive settings", value: boolValue(data.EnablePrivacyMode), choices: boolChoices},
			{key: "EnableOfflineMode", title: "Offline mode", description: "Pause Wox network features, block network access for sandboxed plugins, and pause unsandboxed plugins", value: boolValue(data.EnableOfflineMode), choices: boolChoices},
			{key: "EnableAnonymousUsageStats", title: "Anonymous usage stats", description: "Help improve Wox with anonymous telemetry", value: boolValue(data.EnableAnonymousUsageStats), choices: boolChoices},
		}
	default:
		items := []settingItem{
			{
				key: "EnableAutostart", title: "i18n:ui_autostart", description: "i18n:ui_autostart_tips",
				value: boolValue(data.Autostart == autostart.Enabled), choices: boolChoices,
				disabled: data.Autostart == autostart.Unavailable || data.Autostart == autostart.RequiresApproval,
			},
			{key: "HideOnStart", title: "Start hidden", description: "Keep Wox hidden after startup", value: boolValue(data.HideOnStart), choices: boolChoices},
			{key: "LaunchMode", title: "Launch mode", description: "Start fresh or continue the previous query", value: data.LaunchMode, choices: []settingChoice{{"fresh", "Fresh"}, {"continue", "Continue"}}},
			{key: "StartPage", title: "Start page", description: "Content shown for an empty query", value: data.StartPage, choices: []settingChoice{{"blank", "Blank"}, {"homepage", "Homepage"}}},
		}
		homepage := settingCondition{key: "StartPage", matches: func(parent settingItem) bool {
			return setting.NormalizeStartPage(setting.StartPage(parent.value)) == setting.StartPageHomepage
		}}
		if snapshot.widgetsAvailable {
			items = append(items, settingItem{key: "HomepageWidgets", visibleWhen: homepage})
		}
		// A failed first bind leaves the switch off. Keep the port editable for
		// recovery, but never expose credentials until the API is running.
		bindFailed := snapshot.general.DeveloperFeedback == "ui_dev_error"
		apiActive := data.DeveloperAPIActive
		port := developerPortItem(data.DeveloperAPIPort)
		port.visibleWhen = settingCondition{key: "DeveloperAPIEnabled", matches: func(parent settingItem) bool {
			return !parent.disabled && (parent.value == "true" || bindFailed)
		}}
		token := settingItem{key: "DeveloperAPIToken", title: "Access token"}
		token.visibleWhen = settingCondition{key: "DeveloperAPIEnabled", matches: func(parent settingItem) bool {
			return !parent.disabled && parent.value == "true" && apiActive
		}}
		return append(items,
			settingItem{key: "ShowHomepageResults", visibleWhen: homepage, title: "Show frequent results", description: "Show frequently used and manually added results on the homepage", value: boolValue(data.ShowHomepageResults), choices: boolChoices},
			settingItem{key: "HomepageMaxResultCount", visibleWhen: settingEquals("ShowHomepageResults", "true"), value: strconv.Itoa(data.HomepageMaxResultCount), choices: resultCountChoices(setting.MinHomepageResultCount, setting.MaxHomepageResultCount)},
			settingItem{key: "HideOnLostFocus", title: "Hide on focus loss", description: "Dismiss the launcher when focus moves away", value: boolValue(data.HideOnLostFocus), choices: boolChoices},
			settingItem{key: "UsePinYin", title: "Pinyin search", description: "Match Chinese text with Pinyin", value: boolValue(data.UsePinYin), choices: boolChoices},
			settingItem{key: "SwitchInputMethodABC", title: "Switch input method", description: "Use the Latin input source when Wox opens", value: boolValue(data.SwitchInputMethodABC), choices: boolChoices},
			settingItem{key: "HttpProxyEnabled", title: "HTTP proxy", value: boolValue(data.HttpProxyEnabled), choices: boolChoices},
			settingItem{key: "HttpProxyUrl", visibleWhen: settingEquals("HttpProxyEnabled", "true"), title: "Proxy URL", value: data.HttpProxyURL, text: true, controlWidth: 300},
			settingItem{key: "DeveloperAPIEnabled", title: "Local HTTP API", value: boolValue(data.DeveloperAPIEnabled), choices: boolChoices, disabled: data.EnablePrivacyMode},
			port, token,
		)
	}
}

func normalizedCloudSyncServerURL(value string) string {
	if strings.TrimSpace(value) == "http://127.0.0.1:8787" {
		return "http://127.0.0.1:8787"
	}
	return "https://sync.woxlauncher.com"
}

func nextSettingChoice(item settingItem, direction int) (settingChoice, bool) {
	if len(item.choices) == 0 {
		return settingChoice{}, false
	}
	index := 0
	for candidate, choice := range item.choices {
		if choice.value == item.value {
			index = candidate
			break
		}
	}
	if direction < 0 {
		index = (index - 1 + len(item.choices)) % len(item.choices)
	} else {
		index = (index + 1) % len(item.choices)
	}
	return item.choices[index], true
}

func settingValueLabel(item settingItem) string {
	for _, choice := range item.choices {
		if choice.value == item.value {
			return choice.label
		}
	}
	return item.value
}
