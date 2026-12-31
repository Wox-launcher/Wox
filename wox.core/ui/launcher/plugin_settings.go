package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"wox/util/diagnostic"

	widgetmodel "wox/common/widget"
	"wox/plugin"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/shell"
)

type pluginTriggerKeywordMeta struct {
	Icon        woxImage `json:"Icon,omitempty"`
	Description string   `json:"Description,omitempty"`
}

type pluginSettingsPlugin struct {
	source                      plugin.CompatibilitySource
	Process                     *plugin.ProcessSnapshot
	HasDynamicSettings          bool
	ID                          string                              `json:"Id"`
	Name                        string                              `json:"Name"`
	NameEn                      string                              `json:"NameEn"`
	Description                 string                              `json:"Description"`
	DescriptionEn               string                              `json:"DescriptionEn"`
	Author                      string                              `json:"Author"`
	Website                     string                              `json:"Website"`
	Version                     string                              `json:"Version"`
	Runtime                     string                              `json:"Runtime"`
	Entry                       string                              `json:"Entry"`
	PluginDirectory             string                              `json:"PluginDirectory"`
	Icon                        woxImage                            `json:"Icon"`
	ScreenshotURLs              []string                            `json:"ScreenshotUrls"`
	TriggerKeywords             []string                            `json:"TriggerKeywords"`
	RuntimeTriggerKeywords      []string                            `json:"RuntimeTriggerKeywords,omitempty"`
	TriggerKeywordMetadata      map[string]pluginTriggerKeywordMeta `json:"TriggerKeywordMetadata,omitempty"`
	Commands                    []pluginCommand                     `json:"Commands"`
	SupportedOS                 []string                            `json:"SupportedOS"`
	Features                    []pluginFeature                     `json:"Features"`
	Permissions                 *plugin.MetadataPermissions         `json:"Permissions,omitempty"`
	GrantedNetworkHosts         []string                            `json:"GrantedNetworkHosts,omitempty"`
	GrantedFilesystemPaths      []string                            `json:"GrantedFilesystemPaths,omitempty"`
	GrantedFilesystemWritePaths []string                            `json:"GrantedFilesystemWritePaths,omitempty"`
	AuthorizedDirectories       []string                            `json:"AuthorizedDirectories,omitempty"`
	Glances                     []pluginGlance                      `json:"Glances"`
	IsSystem                    bool                                `json:"IsSystem"`
	IsInstalled                 bool                                `json:"IsInstalled"`
	IsDisable                   bool                                `json:"IsDisable"`
	IsUpgradable                bool                                `json:"IsUpgradable"`
	Store                       string                              `json:"Store"`
	StarCount                   *int                                `json:"StarCount"`
	DownloadCount               *int                                `json:"DownloadCount"`
	DateUpdated                 string                              `json:"DateUpdated"`
	SettingDefinitions          []formDefinition                    `json:"SettingDefinitions"`
	Setting                     pluginSettingsData                  `json:"Setting"`
	HasNativeSettings           bool                                `json:"HasNativeSettings"`

	Tools   []contract.PluginContribution `json:"Tools"`
	Widgets []widgetmodel.Declaration     `json:"Widgets"`
}

type pluginCommand struct {
	Command     string `json:"Command"`
	Description string `json:"Description"`
}

type pluginFeature struct {
	Name   string         `json:"Name"`
	Params map[string]any `json:"Params"`
}

type filteredPlugin struct {
	index  int
	plugin pluginSettingsPlugin
}

const (
	pluginFilterAll = "all"

	pluginFilterEnabled  = "enabled"
	pluginFilterDisabled = "disabled"

	pluginFilterUpgradable    = "upgradable"
	pluginFilterNotUpgradable = "not-upgradable"

	pluginFilterSystem     = "system"
	pluginFilterThirdParty = "third-party"

	pluginFilterInstalled   = "installed"
	pluginFilterUninstalled = "uninstalled"

	pluginFilterSourcePrefix  = "source:"
	pluginFilterRuntimeNodeJS = "nodejs"
	pluginFilterRuntimePython = "python"
	pluginFilterRuntimeScript = "script"
	pluginFilterRuntimeWasm   = "wasm"

	pluginFilterHasWidgets = "has-widgets"
	pluginFilterNoWidgets  = "no-widgets"
)

// pluginFilterState stores exclusive catalog dropdowns. Empty or "all" means no restriction.
type pluginFilterState struct {
	enabledStatus string
	upgradeStatus string
	pluginType    string
	runtime       string
	installStatus string
	widgets       string
	storeSort     plugin.StorePluginSort
}

func pluginFilterIsAll(value string) bool {
	return value == "" || value == pluginFilterAll
}

func (filters pluginFilterState) applied(store bool) bool {
	if store {
		return filters.storeSort != plugin.StorePluginSortDefault || !pluginFilterIsAll(filters.installStatus) || !pluginFilterIsAll(filters.pluginType) || !pluginFilterIsAll(filters.runtime) || !pluginFilterIsAll(filters.widgets)
	}
	return !pluginFilterIsAll(filters.enabledStatus) || !pluginFilterIsAll(filters.upgradeStatus) || !pluginFilterIsAll(filters.pluginType) || !pluginFilterIsAll(filters.runtime) || !pluginFilterIsAll(filters.widgets)
}

// filterPlugins applies the same keyword and advanced-filter contract as the retired Flutter catalog.
// Keyword matching follows the action panel: fuzzy + optional pinyin on localized text, and English
// names/descriptions always stay searchable.
func filterPlugins(plugins []pluginSettingsPlugin, query string, filters pluginFilterState, store bool, usePinYin bool) []filteredPlugin {
	query = strings.TrimSpace(query)
	filtered := make([]filteredPlugin, 0, len(plugins))
	for index, plugin := range plugins {
		if pluginMatchesQuery(plugin, query, usePinYin) && pluginMatchesFilters(plugin, filters, store) {
			filtered = append(filtered, filteredPlugin{index: index, plugin: plugin})
		}
	}
	if store {
		sort.SliceStable(filtered, func(i, j int) bool {
			return filters.storeSort.Less(filtered[i].plugin.storeSortKey(), filtered[j].plugin.storeSortKey())
		})
	}
	return filtered
}

func (p pluginSettingsPlugin) storeSortKey() plugin.StorePluginSortKey {
	return plugin.StorePluginSortKey{
		Store: p.Store, Name: p.Name, StarCount: p.StarCount, DownloadCount: p.DownloadCount, DateUpdated: p.DateUpdated,
	}
}

const (
	pluginSectionEnabled  = pluginFilterEnabled
	pluginSectionDisabled = pluginFilterDisabled
)

type installedPluginSection struct {
	ID      string
	Plugins []filteredPlugin
}

// groupInstalledPlugins splits the visible installed catalog into Enabled, then Disabled.
// Empty groups are omitted so search and filters can leave a single section.
func groupInstalledPlugins(filtered []filteredPlugin) []installedPluginSection {
	enabled := make([]filteredPlugin, 0, len(filtered))
	disabled := make([]filteredPlugin, 0, len(filtered))
	for _, entry := range filtered {
		if entry.plugin.IsDisable {
			disabled = append(disabled, entry)
			continue
		}
		enabled = append(enabled, entry)
	}
	sections := make([]installedPluginSection, 0, 2)
	if len(enabled) > 0 {
		sortInstalledPluginsByName(enabled)
		sections = append(sections, installedPluginSection{ID: pluginSectionEnabled, Plugins: enabled})
	}
	if len(disabled) > 0 {
		sortInstalledPluginsByName(disabled)
		sections = append(sections, installedPluginSection{ID: pluginSectionDisabled, Plugins: disabled})
	}
	return sections
}

// pluginCatalogLess orders installed plugins with system entries first, and store plugins by catalog then name.
func pluginCatalogLess(left, right pluginSettingsPlugin, store bool) bool {
	if store {
		return plugin.StorePluginSortName.Less(left.storeSortKey(), right.storeSortKey())
	}
	if left.IsSystem != right.IsSystem {
		return left.IsSystem
	}
	return strings.ToLower(left.Name) < strings.ToLower(right.Name)
}

type storePluginSection struct {
	ID      string
	Plugins []filteredPlugin
}

// groupStorePlugins splits the visible store catalog by publishing store.
// The official store stays first. Empty groups are omitted.
func groupStorePlugins(filtered []filteredPlugin, orderBy plugin.StorePluginSort) []storePluginSection {
	order := make([]string, 0)
	grouped := map[string][]filteredPlugin{}
	for _, entry := range filtered {
		id := plugin.StoreCatalogID(entry.plugin.Store)
		if _, found := grouped[id]; !found {
			order = append(order, id)
		}
		grouped[id] = append(grouped[id], entry)
	}
	sort.SliceStable(order, func(i, j int) bool {
		return plugin.StoreCatalogLess(order[i], order[j])
	})
	sections := make([]storePluginSection, 0, len(order))
	for _, id := range order {
		plugins := grouped[id]
		sort.SliceStable(plugins, func(i, j int) bool {
			return orderBy.Less(plugins[i].plugin.storeSortKey(), plugins[j].plugin.storeSortKey())
		})
		sections = append(sections, storePluginSection{ID: id, Plugins: plugins})
	}
	return sections
}

// sortInstalledPluginsByName keeps each section alphabetical, including system plugins.
func sortInstalledPluginsByName(plugins []filteredPlugin) {
	sort.SliceStable(plugins, func(i, j int) bool {
		return strings.ToLower(plugins[i].plugin.Name) < strings.ToLower(plugins[j].plugin.Name)
	})
}

// pluginMatchesQuery keeps catalog search aligned with action-panel matching.
func pluginMatchesQuery(plugin pluginSettingsPlugin, query string, usePinYin bool) bool {
	if query == "" {
		return true
	}
	for _, text := range pluginSearchTexts(plugin) {
		if text != "" && util.IsStringMatch(text, query, usePinYin) {
			return true
		}
	}
	return false
}

// pluginSearchTexts includes localized fields plus English aliases used by the action panel.
func pluginSearchTexts(plugin pluginSettingsPlugin) []string {
	texts := []string{plugin.Name, plugin.NameEn, plugin.ID, plugin.Author, plugin.Description, plugin.DescriptionEn, plugin.Runtime}
	texts = append(texts, plugin.TriggerKeywords...)
	for _, w := range plugin.Widgets {
		texts = append(texts, string(w.Name), string(w.Description))
	}
	return texts
}

// pluginMatchesFilters applies one exclusive value per dropdown, keeping store and installed catalogs separate.
func pluginMatchesFilters(plugin pluginSettingsPlugin, filters pluginFilterState, store bool) bool {
	if store {
		switch filters.installStatus {
		case pluginFilterInstalled:
			if !plugin.IsInstalled {
				return false
			}
		case pluginFilterUninstalled:
			if plugin.IsInstalled {
				return false
			}
		}
	} else {
		switch filters.enabledStatus {
		case pluginFilterEnabled:
			if plugin.IsDisable {
				return false
			}
		case pluginFilterDisabled:
			if !plugin.IsDisable {
				return false
			}
		}
		switch filters.upgradeStatus {
		case pluginFilterUpgradable:
			if !plugin.IsUpgradable {
				return false
			}
		case pluginFilterNotUpgradable:
			if plugin.IsUpgradable {
				return false
			}
		}
	}
	switch filters.pluginType {
	case pluginFilterSystem:
		if !plugin.IsSystem {
			return false
		}
	case pluginFilterThirdParty:
		if plugin.IsSystem {
			return false
		}
	}
	switch filters.widgets {
	case pluginFilterHasWidgets:
		if len(plugin.Widgets) == 0 {
			return false
		}
	case pluginFilterNoWidgets:
		if len(plugin.Widgets) > 0 {
			return false
		}
	}
	return pluginMatchesRuntimeFilter(plugin, filters.runtime)
}

// pluginMatchesRuntimeFilter treats every Wox script plugin as one runtime, in both catalogs.
func pluginMatchesRuntimeFilter(plugin pluginSettingsPlugin, runtime string) bool {
	if pluginFilterIsAll(runtime) {
		return true
	}
	if source, ok := strings.CutPrefix(runtime, pluginFilterSourcePrefix); ok {
		return source != "" && plugin.source.ID == source
	}
	switch runtime {
	case pluginFilterRuntimeNodeJS:
		return strings.EqualFold(plugin.Runtime, "nodejs")
	case pluginFilterRuntimePython:
		return strings.EqualFold(plugin.Runtime, "python")
	case pluginFilterRuntimeScript:
		return strings.EqualFold(plugin.Runtime, "script")
	case pluginFilterRuntimeWasm:
		return strings.EqualFold(plugin.Runtime, "wasm")
	default:
		return strings.EqualFold(plugin.Runtime, runtime)
	}
}

// thirdPartyRuntimeFilterValues lists host runtimes that are not the built-in Node.js, Python, script, or Go hosts.
// Installed compatibility sources are grouped separately, one option per launcher.
func thirdPartyRuntimeFilterValues() []string {
	seen := map[string]struct{}{}
	values := make([]string, 0)
	for _, host := range plugin.AllHosts {
		if host == nil || !plugin.RuntimeSettingsVisible(host) {
			continue
		}
		runtime := strings.TrimSpace(string(host.GetRuntime(context.Background())))
		key := strings.ToLower(runtime)
		if key == "" || isBuiltinRuntimeFilter(key) {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		values = append(values, runtime)
	}
	sort.Slice(values, func(i, j int) bool {
		return strings.ToLower(values[i]) < strings.ToLower(values[j])
	})
	return values
}

// isBuiltinRuntimeFilter reports runtimes that already have their own filter rows.
func isBuiltinRuntimeFilter(runtime string) bool {
	switch strings.ToLower(strings.TrimSpace(runtime)) {
	case pluginFilterRuntimeNodeJS, pluginFilterRuntimePython, pluginFilterRuntimeScript, pluginFilterRuntimeWasm, "go":
		return true
	default:
		return false
	}
}

type pluginGlance struct {
	ID                string `json:"Id"`
	Name              string `json:"Name"`
	Description       string `json:"Description"`
	Icon              string `json:"Icon"`
	RefreshIntervalMs int    `json:"RefreshIntervalMs"`
}

type pluginSettingsData struct {
	Disabled        bool              `json:"Disabled"`
	TriggerKeywords []string          `json:"TriggerKeywords"`
	Settings        map[string]string `json:"Settings"`
}

type pluginSettingsFormState struct {
	hotkeyTargets []plugin.PluginHotkeyTarget
	hotkeyRequest uint64
	formFieldsState
	pluginID    string
	initial     map[string]string
	saving      bool // Only editable setting values participate in this save transaction.
	status      string
	statusError bool
	fieldErrors map[string]string
	revision    uint64
}

type pluginSettingsFormSnapshot struct {
	hotkeyTargets []plugin.PluginHotkeyTarget
	formFieldsSnapshot
	pluginID    string
	initial     map[string]string
	saving      bool
	status      string
	statusError bool
	fieldErrors map[string]string
	dirty       bool
}

// reloadPlugins fetches either the store or installed catalog, then applies the side
// effects on other Settings state (settings search mirror, AI model loading, form
// rebuild via setPluginSelectionLocked) in one UI-thread transaction.
func (c *pluginSettingsController) reloadPlugins(store bool, preferredID string) error {
	if err := c.ReloadPlugins(context.Background(), c.services, c.sessionID, store, preferredID); err != nil {
		return err
	}

	requestModels := false
	requestProviders := false
	if err := c.runOnUI("apply loaded plugin catalog", func() {
		if !c.pluginsLoaded || c.pluginsStore != store {
			return
		}
		plugins := c.Plugins()
		if !store {
			c.settingsSearch().SetPlugins(plugins)
			c.settingsSearch().SetLoading(false)
			c.settingsSearch().SetLoaded(true)
			c.settingsSearch().SetError("")
		}
		selected := c.Selected()
		if selected >= 0 && selected < len(plugins) {
			c.setPluginSelectionLocked(selected)
		}
		requestModels, requestProviders = c.queuePluginFormAIModelsLocked()
		c.settings.invalidateSettingsWindow()
	}); err != nil {
		return err
	}
	c.startPluginFormAIModelLoads(requestModels, requestProviders)
	return nil
}

func pluginSettingsPathIsStore(path string) bool {
	path = strings.TrimSpace(path)
	return path == "/plugins/store" || path == "plugins.store"
}

// preloadCatalogs starts only after the window is shown. Search owns the installed
// fetch, so opening Settings directly on an installed plugin needs no second read.
func (c *pluginSettingsController) preloadCatalogs() {
	if !c.settings.open {
		return
	}
	c.preloadCatalog(false)
	c.preloadCatalog(true)
}

// preloadCatalog reserves the request on the UI thread before scheduling any I/O.
// Navigation can then join it, and closing the window cancels even a queued job.
func (c *pluginSettingsController) preloadCatalog(store bool) {
	cache := c.catalogCache(store)
	if cache.loaded || cache.cancelPreload != nil || c.services == nil {
		return
	}
	ctx, cancel := context.WithCancel(c.lifecycleCtx)
	cache.cancelPreload = cancel
	util.Go(ctx, "preload settings plugin catalog", func() {
		defer cancel()
		var err error
		if store {
			err = c.PreloadPlugins(ctx, c.services, c.sessionID, true)
		} else {
			err = c.settingsSearch().ReloadPlugins(ctx, c.services, c.sessionID)
		}
		_ = c.runOnUI("finish settings plugin preload", func() {
			if ctx.Err() != nil {
				return
			}
			cache.cancelPreload = nil
			if !store && err == nil && c.settingsSearch().Loaded() {
				c.cachePlugins(false, c.settingsSearch().plugins)
				c.settings.invalidateSettingsWindow()
			}
			if c.pluginsStore != store || !c.pluginsLoading || c.pluginsLoaded {
				return
			}
			c.pluginsLoading = false
			if err != nil {
				c.pluginsError = err.Error()
			} else if cache.loaded {
				c.restorePluginCatalog(cache, 0)
			}
			c.settings.invalidateSettingsWindow()
		})
	})
}

// restorePluginCatalog builds the requested detail form only when its catalog is opened.
func (c *pluginSettingsController) restorePluginCatalog(cache *pluginCatalogCache, index int) {
	c.SetPlugins(cache.plugins)
	c.pluginsLoaded = true
	c.pluginsLoading = false
	if len(c.plugins) > 0 {
		c.setPluginSelectionLocked(index)
		c.startPluginFormAIModelLoads(c.queuePluginFormAIModelsLocked())
	}
}

// showPluginCatalog is shared by sidebar navigation and switches between the two catalogs.
func (c *pluginSettingsController) showPluginCatalog(store bool, index int) {
	c.SetPluginsStore(store)
	c.SetPlugins(nil)
	c.SetPluginsLoaded(false)
	c.SetPluginsLoading(true)
	c.SetPluginsError("")
	c.SetSelected(-1)
	c.SetForm(nil)
	c.SetUninstallArmed("")
	c.SetOperationError("")
	c.SetSearchEditor(woxui.NewTextEditor(""))
	c.SetSearchFocused(true)
	c.settingsSearch().SetFocused(false)
	c.settingsSearch().SetPanel(false)
	c.SetFilters(pluginFilterState{})
	c.SetFilterOpen(false)
	if store {
		c.SetDetailTab("description")
	} else {
		c.SetDetailTab("settings")
	}
	cache := c.catalogCache(store)
	if cache.loaded {
		c.restorePluginCatalog(cache, index)
	} else {
		c.preloadCatalog(store)
	}
}

// openCachedInstalledPlugin keeps jumps from search and privacy on the same catalog
// as the sidebar. An active form still goes through selectPlugin's dirty-edit guard.
func (c *pluginSettingsController) openCachedInstalledPlugin(pluginID string) bool {
	active := !c.pluginsStore && c.pluginsLoaded && !c.pluginsLoading
	plugins := c.installedCatalog.plugins
	if active {
		plugins = c.plugins
	} else if !c.installedCatalog.loaded || (!c.pluginsStore && c.pluginForm != nil) {
		return false
	}
	for index, item := range plugins {
		if item.ID != pluginID {
			continue
		}
		if !active {
			c.showPluginCatalog(false, index)
		}
		c.selectSettingTab("plugins")
		if active {
			c.selectPlugin(index)
		}
		return true
	}
	return false
}

// switchPluginList preserves edits before switching the visible catalog.
func (c *pluginSettingsController) switchPluginList(store bool) {
	if c.Operation() != "" || (c.pluginsLoading && c.catalogCache(c.pluginsStore).cancelPreload == nil) {
		return
	}
	if c.pluginsStore == store && (c.pluginsLoaded || c.pluginsLoading) {
		return
	}
	if form := c.Form(); form != nil {
		syncFormFieldsEditorLocked(&form.formFieldsState)
		if pluginFormDirty(form.definitions, form.values, form.initial) {
			c.submitPluginSettings()
		}
	}
	c.showPluginCatalog(store, 0)
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

// runPluginOperation uses the same core install operation for fresh installs and upgrades.
func (c *pluginSettingsController) runPluginOperation(kind string) {
	plugins := c.Plugins()
	selected := c.Selected()
	form := c.Form()
	if c.Operation() != "" || selected < 0 || selected >= len(plugins) {
		return
	}
	plugin := plugins[selected]
	if form != nil {
		syncFormFieldsEditorLocked(&form.formFieldsState)
		if pluginFormDirty(form.definitions, form.values, form.initial) {
			c.submitPluginSettings()
		}
	}
	switch kind {
	case "install":
		if plugin.IsInstalled {
			return
		}
	case "upgrade":
		if !plugin.IsInstalled || !plugin.IsUpgradable {
			return
		}
	case "uninstall":
		if !plugin.IsInstalled || plugin.IsSystem {
			return
		}
		if c.UninstallArmed() != plugin.ID {
			c.SetUninstallArmed(plugin.ID)
			c.settings.invalidateSettingsWindow()
			return
		}
	case "enable":
		if !plugin.IsInstalled || !plugin.IsDisable {
			return
		}
	case "disable":
		if !plugin.IsInstalled || plugin.IsDisable {
			return
		}
	default:
		return
	}
	c.SetUninstallArmed("")
	c.SetOperationError("")
	c.SetOperation(kind + ":" + plugin.ID)
	store := c.PluginsStore()
	c.installGuideID = ""
	preferredID := plugin.ID
	if store && kind == "install" {
		// Reserve the guide for this selection. Browsing away during installation
		// cancels it, and the refresh must not pull the user back.
		c.installGuideID = plugin.ID
		preferredID = ""
	}
	c.settings.invalidateSettingsWindow()

	util.Go(c.lifecycleCtx, kind+" plugin", func() {
		operation := contract.PluginOperation(kind)
		if kind == "upgrade" {
			operation = contract.PluginOperationInstall
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		err := c.services.OperatePlugin(ctx, c.sessionID, plugin.ID, operation)
		cancel()
		if err == nil {
			err = c.reloadPlugins(store, preferredID)
		}
		if err == nil {
			_ = c.runOnUI("refresh related plugin catalog", func() {
				c.invalidateCachedPlugins(!store)
				if c.settings.open {
					c.preloadCatalog(!store)
				}
			})
		}
		_ = c.runOnUI("apply plugin operation", func() {
			c.SetOperation("")
			if err != nil {
				c.installGuideID = ""
				c.SetOperationError(err.Error())
			} else {
				c.SetOperationError("")
			}
			c.settings.invalidateSettingsWindow()
		})
		if err != nil {
			util.GetLogger().Warn(c.lifecycleCtx, fmt.Sprintf("%s plugin failed: %s", kind, diagnostic.ErrorKind(err)))
		}
	})
}

// guidePath identifies the canonical English guide URL declared by a system plugin.
func (p pluginSettingsPlugin) guidePath() (string, bool) {
	if !p.IsSystem {
		return "", false
	}
	return strings.CutPrefix(strings.TrimSpace(p.Website), plugin.SystemPluginGuideBaseURL+"/")
}

func (p pluginSettingsPlugin) websiteURL(lang string) string {
	if path, ok := p.guidePath(); ok && isChineseLangCode(lang) {
		return plugin.SystemPluginGuideBaseURL + "/zh/" + path
	}
	return strings.TrimSpace(p.Website)
}

// openSelectedPluginWebsite keeps browser dispatch behind the portable Window capability.
func (c *pluginSettingsController) openSelectedPluginWebsite() {
	plugins := c.Plugins()
	selected := c.Selected()
	if selected < 0 || selected >= len(plugins) {
		return
	}
	target := plugins[selected].websiteURL(c.language.activeCode())
	if target == "" {
		return
	}
	if err := c.settings.settingsNativeWindow().OpenExternalURL(target); err != nil {
		c.SetOperationError(err.Error())
		c.settings.invalidateSettingsWindow()
	}
}

// openSelectedPluginDirectory delegates reveal behavior to core's cross-platform shell adapter.
func (c *pluginSettingsController) openSelectedPluginDirectory() {
	plugins := c.Plugins()
	selected := c.Selected()
	if selected < 0 || selected >= len(plugins) {
		return
	}
	target := plugins[selected]
	directory := strings.TrimSpace(target.PluginDirectory)
	if directory == "" {
		return
	}
	util.Go(c.lifecycleCtx, "open selected plugin directory", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		var err error
		if plugin.IsSingleFilePluginDirectory(directory) && strings.TrimSpace(target.Entry) != "" {
			err = shell.OpenFileInFolder(filepath.Join(directory, target.Entry))
		} else {
			err = c.services.OpenPath(ctx, c.sessionID, directory)
		}
		cancel()
		if err != nil {
			_ = c.runOnUI("apply plugin directory error", func() {
				c.SetOperationError(err.Error())
				c.settings.invalidateSettingsWindow()
			})
		}
	})
}

// runSelectedPluginPrimaryOperation gives keyboard users the same install or upgrade action as the detail button.
func (c *pluginSettingsController) runSelectedPluginPrimaryOperation() {
	plugins := c.Plugins()
	selected := c.Selected()
	if selected < 0 || selected >= len(plugins) {
		return
	}
	plugin := plugins[selected]
	if !plugin.IsInstalled {
		c.runPluginOperation("install")
	} else if plugin.IsUpgradable {
		c.runPluginOperation("upgrade")
	}
}

// setPluginSelectionLocked replaces the editor state with one plugin's current persisted values.
// The controller's Form/Selected are swapped together on the UI thread so cross-domain readers
// (model_manager, form_table) observing the same form pointer stay in sync.
func (c *pluginSettingsController) setPluginSelectionLocked(index int) {
	plugins := c.Plugins()
	if index < 0 || index >= len(plugins) {
		return
	}
	plugin := plugins[index]
	c.resolveSelectedDynamicFields(plugin)
	previousForm := c.Form()
	if form := previousForm; form != nil && form.pluginID == plugin.ID {
		syncFormFieldsEditorLocked(&form.formFieldsState)
		refreshFormDisplayDefinitions(&form.formFieldsState, pluginSettingsFormDefinitions(plugin))
		if editor := c.formTables.settingsEditor; editor != nil && editor.target == &form.formFieldsState {
			// A post-save definition refresh rebuilds this form. The settings overlay
			// is published only while settingsTableEditor.target matches the live form
			// pointer, so replacing it here would hide an in-flight row editor.
			c.SetSelected(index)
			return
		}
		// Refresh can arrive while a save is still in flight, before initial moves
		// forward. An edit that matches the previous initial then looks clean, and
		// replacing the form would drop it. A dirty form is kept for the same reason.
		if form.saving || pluginFormDirty(form.definitions, form.values, form.initial) {
			c.SetSelected(index)
			return
		}
	}
	c.abandonModelManager()
	// Only a change of plugin resets the detail tab. Catalog reloads and post-save
	// definition refreshes re-run this for the already selected plugin, and jumping
	// back to Settings there loses the Trigger Keywords tab the user just edited in.
	previous := c.Selected()
	samePlugin := previous >= 0 && previous < len(plugins) && plugins[previous].ID == plugin.ID
	if !samePlugin {
		c.SetDetailTab("settings")
		if c.PluginsStore() {
			c.SetDetailTab("description")
		}
	}
	if c.PluginsStore() {
		c.SetSelected(index)
		c.SetForm(nil)
		if previousForm != nil {
			c.retargetHotkeyRecording(&previousForm.formFieldsState, nil)
		}
		return
	}
	definitions := pluginSettingsFormDefinitions(plugin)
	values := make(map[string]string, len(plugin.Setting.Settings)+2)
	// Keep only editable static trigger keywords in the form; runtime triggers are rendered as read-only rows.
	values["TriggerKeywords"] = encodePluginTriggerKeywordRows(staticPluginTriggerKeywords(plugin))
	for key, value := range plugin.Setting.Settings {
		values[key] = value
	}
	fields := newFormFieldsState(definitions, values, false)
	if previousForm != nil && previousForm.pluginID == plugin.ID && previousForm.active && previousForm.focused >= 0 && previousForm.focused < len(previousForm.definitions) && previousForm.focused < len(fields.definitions) {
		fieldIndex := previousForm.focused
		previous := previousForm.definitions[fieldIndex]
		current := fields.definitions[fieldIndex]
		if previous.Type == current.Type && previous.Value.Key != "" && previous.Value.Key == current.Value.Key && formDefinitionFocusable(current) {
			// A post-save refresh must not discard the active editor and its selection.
			setFormFieldsFocusLocked(&fields, fieldIndex)
			if previousForm.editor != nil && previousForm.editor.Text() == fields.values[current.Value.Key] {
				fields.editor = previousForm.editor
			}
		}
	}
	if models := c.aiSettings().Models(); len(models) > 0 {
		applyAIModelOptionsLocked(&fields, models)
	}
	initial := make(map[string]string, len(fields.values))
	for key, value := range fields.values {
		initial[key] = value
	}
	c.SetSelected(index)
	next := &pluginSettingsFormState{formFieldsState: fields, pluginID: plugin.ID, initial: initial}
	if previousForm != nil && previousForm.pluginID == plugin.ID {
		next.hotkeyTargets = previousForm.hotkeyTargets
	}
	c.SetForm(next)
	c.loadPluginHotkeys()
	if previousForm != nil {
		var target *formFieldsState
		if previousForm.pluginID == plugin.ID {
			target = &c.Form().formFieldsState
		}
		c.retargetHotkeyRecording(&previousForm.formFieldsState, target)
	}
}

// pluginSettingsFormDefinitions separates plugin metadata controls from the
// manifest-defined Settings tab while retaining one shared save transaction.
func pluginSettingsFormDefinitions(selected pluginSettingsPlugin) []formDefinition {
	// Plugin lifecycle actions belong to the detail header, while trigger keywords have
	// their own tab. Keeping only the keyword editor ahead of manifest definitions
	// preserves its save flow without duplicating either control in the Settings tab.
	definitions := []formDefinition{pluginTriggerKeywordDefinition()}
	// Permission fields are rendered from Core policy, including their display text.
	for _, field := range selected.SettingDefinitions {
		if !isPluginProcessSettingKey(field.Value.Key) {
			definitions = append(definitions, field)
		}
	}
	if _, ok := selected.Setting.Settings["AllowActionInjection"]; ok {
		definitions = append(definitions, formDefinition{Type: "checkbox", Value: formDefinitionValue{Key: "AllowActionInjection", Label: "i18n:ui_plugin_allow_action_injection_label", Tooltip: "i18n:ui_plugin_allow_action_injection_tooltip", DefaultValue: "true"}})
	}
	// Inline layout depends only on plugin-owned settings; Wox-owned process controls are appended after them.
	allSettingsAreTables := len(definitions) > 1
	for _, definition := range definitions[1:] {
		if definition.Type != "table" {
			allSettingsAreTables = false
			break
		}
	}
	if allSettingsAreTables {
		for index := 1; index < len(definitions); index++ {
			definitions[index].Value.InlineTable = true
		}
	}
	// Process controls render in their own section after the plugin's settings.
	// Plugin-declared lifecycle permissions come first, followed by the user's optional keep-resident override.
	if s := selected.Process; s != nil {
		if s.Mode == plugin.LifecycleScheduled {
			definitions = append(definitions, formDefinition{Type: "checkbox", Value: formDefinitionValue{Key: "wox.lifecycle.scheduled", Label: "i18n:ui_plugin_process_allow_scheduled", Tooltip: s.Reason}})
		}
		if s.Mode == plugin.LifecycleBackground {
			bgTooltip := "i18n:ui_plugin_process_allow_background_tooltip"
			if strings.TrimSpace(s.Reason) != "" {
				bgTooltip = s.Reason
			}
			definitions = append(definitions, formDefinition{Type: "checkbox", Value: formDefinitionValue{Key: "wox.lifecycle.background", Label: "i18n:ui_plugin_process_allow_background", Tooltip: bgTooltip}})
		} else {
			tooltip := "i18n:ui_plugin_process_keep_resident_tooltip"
			// A global trigger only works while the plugin stays loaded, so say so where the user decides.
			if slices.Contains(selected.TriggerKeywords, "*") {
				tooltip = "i18n:ui_plugin_process_keep_resident_global_tooltip"
			}
			definitions = append(definitions, formDefinition{Type: "checkbox", Value: formDefinitionValue{Key: "wox.lifecycle.background", Label: "i18n:ui_plugin_process_keep_resident", Tooltip: tooltip}})
		}
	}
	return definitions
}

// isPluginProcessSettingKey reports Wox-owned process lifecycle controls that render outside the plugin's Settings.
func isPluginProcessSettingKey(key string) bool {
	return strings.HasPrefix(key, "wox.lifecycle.")
}

// pluginTriggerKeywordDefinition maps the built-in keyword editor onto the shared table flow.
func pluginTriggerKeywordDefinition() formDefinition {
	return formDefinition{Type: "table", Value: formDefinitionValue{
		Key: "TriggerKeywords", InlineTable: true, MaxHeight: 300, MinimumRowCount: 1, MinimumRowMessage: "i18n:ui_plugin_trigger_keyword_keep_one",
		Columns:       []formTableColumn{{Key: "keyword", Label: "i18n:ui_plugin_trigger_keyword_column", Tooltip: "i18n:ui_plugin_trigger_keyword_tooltip", Type: "text", TextMaxLines: 1, Validators: []formValidator{{Type: "not_empty"}}}},
		SortColumnKey: "keyword",
	}}
}

// encodePluginTriggerKeywordRows adapts core's string list to the portable table value.
func encodePluginTriggerKeywordRows(keywords []string) string {
	rows := make([]map[string]string, 0, len(keywords))
	for _, keyword := range keywords {
		if keyword = strings.TrimSpace(keyword); keyword != "" {
			rows = append(rows, map[string]string{"keyword": keyword})
		}
	}
	encoded, _ := json.Marshal(rows)
	return string(encoded)
}

// pluginKeywordQueryText is the query a user types to activate this trigger keyword.
func pluginKeywordQueryText(keyword string) string {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || keyword == "*" {
		return ""
	}
	return keyword + " "
}

// pluginCommandQueryText is the query a user types to enter this command, including the trailing space.
func pluginCommandQueryText(triggerKeywords []string, command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if trigger := primaryPluginTriggerKeyword(triggerKeywords); trigger != "" {
		return trigger + " " + command + " "
	}
	return command + " "
}

// primaryPluginTriggerKeyword skips "*" because command queries need a typed prefix.
func primaryPluginTriggerKeyword(keywords []string) string {
	for _, keyword := range keywords {
		keyword = strings.TrimSpace(keyword)
		if keyword != "" && keyword != "*" {
			return keyword
		}
	}
	return ""
}

// staticPluginTriggerKeywords returns only the editable static keywords, excluding runtime registrations.
func staticPluginTriggerKeywords(plugin pluginSettingsPlugin) []string {
	if len(plugin.Setting.TriggerKeywords) > 0 {
		return append([]string(nil), plugin.Setting.TriggerKeywords...)
	}
	if len(plugin.RuntimeTriggerKeywords) == 0 {
		return append([]string(nil), plugin.TriggerKeywords...)
	}
	static := make([]string, 0, len(plugin.TriggerKeywords))
	for _, keyword := range plugin.TriggerKeywords {
		if !slices.Contains(plugin.RuntimeTriggerKeywords, keyword) {
			static = append(static, keyword)
		}
	}
	return static
}

// mergePluginTriggerKeywords combines editable static keywords with deduplicated runtime keywords.
func mergePluginTriggerKeywords(staticKeywords, runtimeKeywords []string) []string {
	merged := append([]string(nil), staticKeywords...)
	for _, keyword := range runtimeKeywords {
		if !slices.Contains(merged, keyword) {
			merged = append(merged, keyword)
		}
	}
	return merged
}

// pluginFormTriggerKeywords prefers unsaved keyword editor values so command tests match the table.
func pluginFormTriggerKeywords(plugin pluginSettingsPlugin, values map[string]string) []string {
	var static []string
	if keywords, err := decodePluginTriggerKeywordRows(values["TriggerKeywords"]); err == nil && len(keywords) > 0 {
		static = keywords
	} else {
		static = staticPluginTriggerKeywords(plugin)
	}
	return mergePluginTriggerKeywords(static, plugin.RuntimeTriggerKeywords)
}

// decodePluginTriggerKeywordRows adapts table rows back to core's normalized string list.
func decodePluginTriggerKeywordRows(value string) ([]string, error) {
	rows, err := decodeFormTableRows(value)
	if err != nil {
		return nil, err
	}
	keywords := make([]string, 0, len(rows))
	for _, row := range rows {
		keyword := strings.TrimSpace(fmt.Sprint(row["keyword"]))
		if keyword == "" {
			return nil, fmt.Errorf("trigger keyword must not be empty")
		}
		keywords = append(keywords, keyword)
	}
	return keywords, nil
}

// snapshotPluginSettingsFormLocked copies mutable maps before the render lock is released.
func snapshotPluginSettingsFormLocked(state *pluginSettingsFormState) *pluginSettingsFormSnapshot {
	if state == nil {
		return nil
	}
	initial := make(map[string]string, len(state.initial))
	for key, value := range state.initial {
		initial[key] = value
	}
	return &pluginSettingsFormSnapshot{
		formFieldsSnapshot: snapshotFormFieldsLocked(&state.formFieldsState),
		hotkeyTargets:      state.hotkeyTargets,
		pluginID:           state.pluginID,
		initial:            initial,
		saving:             state.saving,
		status:             state.status,
		statusError:        state.statusError,
		fieldErrors:        cloneFormTableFieldErrors(state.fieldErrors),
		dirty:              pluginFormDirty(state.definitions, state.values, state.initial),
	}
}

func pluginFormDirty(definitions []formDefinition, values, initial map[string]string) bool {
	for _, key := range editableFormKeys(definitions) {
		if values[key] != initial[key] {
			return true
		}
	}
	return false
}

// selectPlugin changes the detail editor without coupling selection to a platform list control.
func (c *pluginSettingsController) selectPlugin(index int) {
	plugins := c.Plugins()
	current := c.Selected()
	if index < 0 || index >= len(plugins) || index == current {
		return
	}
	c.SetSearchFocused(false)
	form := c.Form()
	if form != nil {
		syncFormFieldsEditorLocked(&form.formFieldsState)
		if pluginFormDirty(form.definitions, form.values, form.initial) {
			c.submitPluginSettings()
		}
	}
	c.setPluginSelectionLocked(index)
	requestModels, requestProviders := c.queuePluginFormAIModelsLocked()
	c.updateSettingsText(false)
	c.startPluginFormAIModelLoads(requestModels, requestProviders)
	c.settings.invalidateSettingsWindow()
}

// queuePluginFormAIModelsLocked applies any cached catalog to selectAIModel fields
// and reports whether a fetch is still needed. Callers start the async load after
// finishing other UI-thread work so the helper stays free of goroutine launches.
func (c *pluginSettingsController) queuePluginFormAIModelsLocked() (requestModels, requestProviders bool) {
	form := c.Form()
	if form == nil || !hasFormDefinitionType(form.definitions, "selectAIModel") {
		return false, false
	}
	if models := c.aiSettings().Models(); len(models) > 0 {
		applyAIModelOptionsLocked(&form.formFieldsState, models)
	}
	if !c.aiSettings().ModelsLoaded() && !c.aiSettings().ModelsLoading() {
		c.aiSettings().SetModelsLoading(true)
		requestModels = true
	}
	return requestModels, true
}

// startPluginFormAIModelLoads fetches the shared model catalog and provider icons
// after a plugin form that contains selectAIModel has been built or rebuilt.
func (c *pluginSettingsController) startPluginFormAIModelLoads(requestModels, requestProviders bool) {
	if requestModels {
		util.Go(c.lifecycleCtx, "load AI models for plugin settings", c.loadAIModels)
	}
	if requestProviders {
		util.Go(c.lifecycleCtx, "load AI provider icons for plugin settings", c.loadAIProviderCatalog)
	}
}

func (c *pluginSettingsController) movePluginSelection(delta int) {
	count := len(c.Plugins())
	selected := c.Selected()
	if count == 0 {
		return
	}
	selected = (selected + delta + count) % count
	c.selectPlugin(selected)
}

// setPluginSearchFocused keeps plugin input routing aligned with retained focus changes.
func (c *pluginSettingsController) setPluginSearchFocused(focused bool) {
	if c.SearchEditor() == nil {
		c.SetSearchEditor(woxui.NewTextEditor(""))
	}
	c.SetSearchFocused(focused)
	if focused {
		c.settingsSearch().SetFocused(false)
		c.settingsSearch().SetPanel(false)
		c.themeSettings().SetThemeSearchFocused(false)
		if form := c.Form(); form != nil {
			syncFormFieldsEditorLocked(&form.formFieldsState)
			form.active = false
		}
	}
	c.settings.invalidateSettingsWindow()
}

// setPluginSearchValue applies accessibility value changes and resets the filtered viewport.
func (c *pluginSettingsController) setPluginSearchValue(value string) error {
	editor := c.SearchEditor()
	if editor == nil {
		c.SetSearchEditor(woxui.NewTextEditor(value))
	} else {
		editor.SetText(value, false)
	}
	c.settings.invalidateSettingsWindow()
	return nil
}

func (c *pluginSettingsController) clearPluginSearch() {
	editor := c.SearchEditor()
	if editor == nil {
		c.SetSearchEditor(woxui.NewTextEditor(""))
	} else {
		editor.SetText("", false)
	}
	c.settings.invalidateSettingsWindow()
}

// togglePluginFilterPanel shows or hides the catalog's anchored advanced filters.
func (c *pluginSettingsController) togglePluginFilterPanel() {
	if c.FilterOpen() {
		c.closePluginFilterPanel()
		return
	}
	c.SetFilterOpen(true)
	c.SetSearchFocused(false)
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

func (c *pluginSettingsController) closePluginFilterPanel() {
	c.SetFilterOpen(false)
	if picker := c.generalSettings().ChoicePicker(); picker != nil && strings.HasPrefix(picker.item.key, "plugin-filter-") {
		c.closeSettingChoicePicker()
		return
	}
	c.settings.invalidateSettingsWindow()
}

// openPluginFilterChoice opens the shared settings dropdown for one catalog filter field.
func (c *pluginSettingsController) openPluginFilterChoice(id string, anchor woxui.Rect) {
	item := c.pluginFilterChoiceItem(id)
	c.generalSettings().openCatalogFilterChoice(item, anchor, func(choice settingChoice) { c.setPluginFilter(id, choice.value) })
}

// setPluginFilter writes one exclusive dropdown value and keeps the current detail selected when it still matches.
func (c *pluginSettingsController) setPluginFilter(id, value string) {
	if value == pluginFilterAll {
		value = ""
	}
	filters := c.Filters()
	switch id {
	case "enabled":
		filters.enabledStatus = value
	case "upgrade":
		filters.upgradeStatus = value
	case "type":
		filters.pluginType = value
	case "runtime":
		filters.runtime = value
	case "install":
		filters.installStatus = value
	case "widgets":
		filters.widgets = value
	case "sort":
		filters.storeSort = plugin.StorePluginSort(value)
	default:
		return
	}
	c.applyPluginFilters(filters)
}

// resetPluginFilters restores every catalog dropdown to All.
func (c *pluginSettingsController) resetPluginFilters() {
	c.applyPluginFilters(pluginFilterState{})
}

// filteredPluginCatalog applies search and dropdowns to the visible catalog.
func (c *pluginSettingsController) filteredPluginCatalog() []filteredPlugin {
	query := ""
	if editor := c.SearchEditor(); editor != nil {
		query = editor.State().Text
	}
	store := c.PluginsStore()
	return filterPlugins(c.Plugins(), query, c.Filters(), store, c.usePinYin())
}

// applyPluginFilters commits catalog filters and keeps the current plugin selected when it still matches.
func (c *pluginSettingsController) applyPluginFilters(filters pluginFilterState) {
	c.SetFilters(filters)
	selected := c.Selected()
	filtered := c.filteredPluginCatalog()
	selectedVisible := false
	for _, entry := range filtered {
		if entry.index == selected {
			selectedVisible = true
			break
		}
	}
	if !selectedVisible && len(filtered) > 0 {
		c.setPluginSelectionLocked(filtered[0].index)
	}
	c.settings.invalidateSettingsWindow()
}

func (c *pluginSettingsController) blurPluginSearch() {
	c.SetSearchFocused(false)
	host := c.settings.host
	if host != nil {
		host.ClearFocus()
	}
	c.settings.invalidateSettingsWindow()
}

func (c *pluginSettingsController) moveFilteredPluginSelection(delta int) {
	selected := c.Selected()
	filtered := c.filteredPluginCatalog()
	if len(filtered) == 0 {
		return
	}
	position := -1
	for index, entry := range filtered {
		if entry.index == selected {
			position = index
			break
		}
	}
	if position < 0 {
		if delta < 0 {
			position = len(filtered) - 1
		} else {
			position = 0
		}
	} else {
		position = (position + delta + len(filtered)) % len(filtered)
	}
	c.selectPlugin(filtered[position].index)
}

func (c *pluginSettingsController) onPluginSearchKey(event woxui.KeyEvent) bool {
	// Key releases must not repeat list navigation, and composing keys belong to native text input.
	if !event.Down || event.Composing {
		return false
	}
	active := c.settings.open && c.settings.tab == "plugins" && c.SearchFocused() && c.SearchEditor() != nil
	if !active {
		return false
	}
	switch event.Key {
	case woxui.KeyEscape:
		c.blurPluginSearch()
	case woxui.KeyArrowUp:
		c.moveFilteredPluginSelection(-1)
	case woxui.KeyArrowDown:
		c.moveFilteredPluginSelection(1)
	case woxui.KeyEnter, woxui.KeyTab:
		c.blurPluginSearch()
	default:
		return false
	}
	return true
}

func (c *pluginSettingsController) onPluginSearchTextInput(_ woxui.TextInputEvent) bool {
	return c.settings.open && c.settings.tab == "plugins" && c.SearchFocused() && c.SearchEditor() != nil
}

// selectPluginDetailTab changes detail content without discarding staged plugin settings.
func (c *pluginSettingsController) selectPluginDetailTab(tab string) {
	switch tab {
	case "settings", "description", "keywords", "commands", "privacy":
	default:
		return
	}
	c.stopHotkeyRecording()
	c.SetDetailTab(tab)
	if form := c.Form(); form != nil {
		syncFormFieldsEditorLocked(&form.formFieldsState)
		form.active = false
		if pluginFormDirty(form.definitions, form.values, form.initial) {
			c.submitPluginSettings()
		}
	}
	c.SetSearchFocused(false)
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

// onPluginSettingsKey routes keys either to list navigation or the active shared field editor.
func (c *pluginSettingsController) onPluginSettingsKey(event woxui.KeyEvent) bool {
	if event.Down && !event.Composing && event.Key == woxui.KeyEscape && c.FilterOpen() {
		c.closePluginFilterPanel()
		return true
	}
	if c.onPluginSearchKey(event) {
		return true
	}
	if !event.Down || event.Composing {
		return false
	}
	if c.settings.tab != "plugins" {
		return false
	}
	state := c.Form()
	store := c.PluginsStore()
	active := state != nil && state.active
	focused := -1
	fieldType := ""
	multiline := false
	if active {
		focused = state.focused
		if focused >= 0 && focused < len(state.definitions) {
			fieldType = state.definitions[focused].Type
			multiline = fieldType == "textbox" && state.definitions[focused].Value.MaxLines > 1
		}
	}
	if !active {
		switch event.Key {
		case woxui.KeyArrowUp:
			c.movePluginSelection(-1)
			return true
		case woxui.KeyArrowDown:
			c.movePluginSelection(1)
			return true
		case woxui.KeyEnter:
			if store && state == nil {
				c.runSelectedPluginPrimaryOperation()
			} else {
				c.activatePluginForm()
			}
			return true
		case woxui.KeySpace:
			if store {
				c.runSelectedPluginPrimaryOperation()
			}
			return true
		case woxui.KeyTab:
			c.activatePluginForm()
			return true
		default:
			return false
		}
	}
	if event.Key == woxui.KeyEscape {
		c.deactivatePluginForm()
		return true
	}
	textEditable := fieldType == "textbox" || fieldType == "password" || fieldType == "dirPath" || fieldType == "filePath"
	if textEditable {
		switch event.Key {
		case woxui.KeyTab:
			delta := 1
			if event.Modifiers&woxui.KeyModifierShift != 0 {
				delta = -1
			}
			c.movePluginFormFocus(delta)
			return true
		case woxui.KeyArrowDown:
			if !multiline {
				c.movePluginFormFocus(1)
				return true
			}
		case woxui.KeyArrowUp:
			if !multiline {
				c.movePluginFormFocus(-1)
				return true
			}
		case woxui.KeyEnter:
			if !multiline && event.Modifiers == 0 && !event.Repeat {
				c.submitPluginSettings()
			}
			return !multiline
		}
		return false
	}
	switch event.Key {
	case woxui.KeyTab, woxui.KeyArrowDown:
		if event.Key == woxui.KeyArrowDown && multiline {
			c.editPluginFormKey(event)
			break
		}
		delta := 1
		if event.Key == woxui.KeyTab && event.Modifiers&woxui.KeyModifierShift != 0 {
			delta = -1
		}
		c.movePluginFormFocus(delta)
	case woxui.KeyArrowUp:
		if multiline {
			c.editPluginFormKey(event)
		} else {
			c.movePluginFormFocus(-1)
		}
	case woxui.KeyArrowLeft:
		if fieldType == "select" || fieldType == "selectAIModel" {
			c.changePluginFormChoice(focused, -1)
		} else {
			c.editPluginFormKey(event)
		}
	case woxui.KeyArrowRight:
		if fieldType == "select" || fieldType == "selectAIModel" {
			c.changePluginFormChoice(focused, 1)
		} else {
			c.editPluginFormKey(event)
		}
	case woxui.KeySpace, woxui.KeyEnter:
		if event.Key == woxui.KeyEnter && multiline {
			c.editPluginFormKey(event)
		} else if fieldType == "woxview" {
			if !event.Repeat {
				c.openSettingPage(focused)
			}
		} else if fieldType == "fileIndexService" {
			c.runFocusedPluginServiceAction(focused)
		} else if fieldType == "table" {
			c.openFormTable(focused)
		} else if fieldType == "ocrModel" {
			anchor := woxui.Rect{}
			if host := c.settings.host; host != nil {
				anchor, _ = host.BoundsForKey(woxwidget.Key(fmt.Sprintf("plugin-settings-field-%d", focused)))
			}
			c.openPluginModelManager(focused, anchor)
		} else if fieldType == "hotkey" {
			c.recordPluginFormHotkey(focused)
		} else if fieldType == "select" || fieldType == "selectAIModel" {
			c.openFocusedPluginFormChoice(focused)
		} else if fieldType == "checkbox" {
			c.changePluginFormChoice(focused, 1)
		}
	default:
		c.editPluginFormKey(event)
	}
	return true
}

func (c *pluginSettingsController) runFocusedPluginServiceAction(index int) {
	form := c.Form()
	if form == nil || index < 0 || index >= len(form.definitions) {
		return
	}
	for _, action := range form.definitions[index].Value.Actions {
		if action.Primary && action.Enabled {
			c.runPluginServiceAction(action.ID)
			return
		}
	}
}

// openNativePluginSettings shows the plugin host's own settings window.
// The button stays disabled until that window closes and the plugin reloads.
func (c *pluginSettingsController) openNativePluginSettings(pluginID string) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" || c.services == nil || c.nativeSettingsPluginID != "" {
		return
	}
	c.nativeSettingsPluginID = pluginID
	c.settings.invalidateSettingsWindow()
	util.Go(c.lifecycleCtx, "open native plugin settings", func() {
		err := c.services.OpenNativePluginSettings(context.Background(), c.sessionID, pluginID)
		if err != nil {
			util.GetLogger().Error(c.lifecycleCtx, fmt.Sprintf("open native plugin settings: %v", err))
		}
		var reloadErr error
		if err == nil {
			reloadErr = c.reloadPlugins(false, pluginID)
		}
		_ = c.runOnUI("finish native plugin settings", func() {
			if c.nativeSettingsPluginID == pluginID {
				c.nativeSettingsPluginID = ""
			}
			if current := c.Form(); current != nil && current.pluginID == pluginID {
				if err != nil {
					current.status = err.Error()
					current.statusError = true
				} else if reloadErr != nil {
					current.status = reloadErr.Error()
					current.statusError = true
				}
			}
			c.settings.invalidateSettingsWindow()
		})
	})
}

// uninstallInstalledPlugin performs the same two-step confirmation uninstall as the plugin detail page
// without forcing the Plugins tab to switch away from Store Plugins.
func (c *pluginSettingsController) uninstallInstalledPlugin(pluginID string, onError func(string)) {
	pluginID = strings.TrimSpace(pluginID)
	if pluginID == "" || c.Operation() != "" || c.services == nil {
		return
	}
	if c.UninstallArmed() != pluginID {
		c.SetUninstallArmed(pluginID)
		c.settings.invalidateSettingsWindow()
		return
	}
	c.SetUninstallArmed("")
	c.SetOperationError("")
	c.SetOperation("uninstall:" + pluginID)
	c.settings.invalidateSettingsWindow()

	util.Go(c.lifecycleCtx, "uninstall plugin", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		err := c.services.OperatePlugin(ctx, c.sessionID, pluginID, contract.PluginOperationUninstall)
		cancel()
		if err == nil {
			err = c.refreshInstalledPluginsAfterRevoke("")
		}
		if err == nil {
			_ = c.runOnUI("invalidate store plugin cache after uninstall", func() {
				if !c.settings.open {
					return
				}
				c.invalidateCachedPlugins(true)
				plugins, _ := c.CachedPlugins(false)
				c.settingsSearch().SetPlugins(plugins)
				c.settingsSearch().SetLoaded(true)
				c.settingsSearch().SetError("")
			})
		}
		errMsg := ""
		if err != nil {
			errMsg = err.Error()
		}
		_ = c.runOnUI("finish plugin uninstall", func() {
			c.SetOperation("")
			if onError != nil {
				onError(errMsg)
			}
			c.settings.invalidateSettingsWindow()
		})
	})
}

// refreshInstalledPluginsAfterRevoke refreshes the installed catalog without flipping the
// Plugins tab away from Store Plugins when a permission is revoked from Settings -> Privacy.
func (c *pluginSettingsController) refreshInstalledPluginsAfterRevoke(pluginID string) error {
	shouldReloadActive := false
	_ = c.runOnUI("check active plugin catalog", func() {
		shouldReloadActive = !c.pluginsStore && (c.pluginsLoaded || len(c.plugins) > 0)
	})
	if shouldReloadActive {
		return c.reloadPlugins(false, pluginID)
	}
	return c.PreloadPlugins(c.lifecycleCtx, c.services, c.sessionID, false)
}

// revokePluginNetworkHost revokes a user-granted custom network host and refreshes the plugin catalog.
func (c *pluginSettingsController) revokePluginNetworkHost(pluginID, host string) {
	pluginID = strings.TrimSpace(pluginID)
	host = strings.TrimSpace(host)
	if pluginID == "" || host == "" || c.services == nil {
		return
	}
	util.Go(c.lifecycleCtx, "revoke plugin network host", func() {
		err := c.services.RevokePluginNetworkHost(context.Background(), c.sessionID, pluginID, host)
		if err == nil {
			err = c.refreshInstalledPluginsAfterRevoke(pluginID)
		}
		if err != nil {
			util.GetLogger().Error(c.lifecycleCtx, fmt.Sprintf("revoke plugin network host %q for %s: %v", host, pluginID, err))
		}
	})
}

// revokePluginFilesystemPath revokes a user-granted custom filesystem path and refreshes the plugin catalog.
func (c *pluginSettingsController) revokePluginFilesystemPath(pluginID, path string) {
	pluginID = strings.TrimSpace(pluginID)
	path = strings.TrimSpace(path)
	if pluginID == "" || path == "" || c.services == nil {
		return
	}
	util.Go(c.lifecycleCtx, "revoke plugin filesystem path", func() {
		err := c.services.RevokePluginFilesystemPath(context.Background(), c.sessionID, pluginID, path)
		if err == nil {
			err = c.refreshInstalledPluginsAfterRevoke(pluginID)
		}
		if err != nil {
			util.GetLogger().Error(c.lifecycleCtx, fmt.Sprintf("revoke plugin filesystem path %q for %s: %v", path, pluginID, err))
		}
	})
}

// revokePluginFilesystemWritePath revokes a user-granted custom writable filesystem path and refreshes the plugin catalog.
func (c *pluginSettingsController) revokePluginFilesystemWritePath(pluginID, path string) {
	pluginID = strings.TrimSpace(pluginID)
	path = strings.TrimSpace(path)
	if pluginID == "" || path == "" || c.services == nil {
		return
	}
	util.Go(c.lifecycleCtx, "revoke plugin filesystem write path", func() {
		err := c.services.RevokePluginFilesystemWritePath(context.Background(), c.sessionID, pluginID, path)
		if err == nil {
			err = c.refreshInstalledPluginsAfterRevoke(pluginID)
		}
		if err != nil {
			util.GetLogger().Error(c.lifecycleCtx, fmt.Sprintf("revoke plugin filesystem write path %q for %s: %v", path, pluginID, err))
		}
	})
}

// runPluginServiceAction executes one service lifecycle operation and reloads its dynamic state.
func (c *pluginSettingsController) runPluginServiceAction(actionID string) {
	form := c.Form()
	if form == nil || c.settingAction.actionID != "" || actionID == "" {
		return
	}
	pluginID := form.pluginID
	c.settingAction = pluginSettingActionState{pluginID: pluginID, actionID: actionID}
	c.settings.invalidateSettingsWindow()
	util.Go(c.lifecycleCtx, "run plugin service action", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		err := c.services.ExecutePluginSettingAction(ctx, c.sessionID, pluginID, actionID)
		cancel()
		if err == nil {
			err = c.reloadPlugins(false, pluginID)
		}
		_ = c.runOnUI("finish plugin service action", func() {
			c.settingAction.actionID = ""
			if err != nil {
				c.settingAction.errorText = err.Error()
			}
			c.settings.invalidateSettingsWindow()
		})
	})
}

// recordPluginFormHotkey reuses core's global hotkey recorder while keeping the value staged with other plugin changes.
func (c *pluginSettingsController) recordPluginFormHotkey(index int) {
	state := c.Form()
	if state == nil || index < 0 || index >= len(state.definitions) || (state.definitions[index].Type != "hotkey") {
		return
	}
	target := &state.formFieldsState
	kinds := state.definitions[index].Value.AllowedHotkeyKinds
	if len(kinds) == 0 {
		kinds = defaultHotkeyRecordingKinds
		if state.definitions[index].Value.HotkeyScope == "global" {
			kinds = globalHotkeyRecordingKinds
		}
	}
	c.startHotkeyRecording("plugin-settings", target, index, "", kinds, nil)
}

// activatePluginForm transfers keyboard and IME ownership from the plugin list to its first field.
func (c *pluginSettingsController) activatePluginForm() {
	state := c.Form()
	if state == nil || len(state.definitions) == 0 {
		return
	}
	index := state.focused
	if index < 0 || index >= len(state.definitions) || !formDefinitionFocusable(state.definitions[index]) {
		for candidate, definition := range state.definitions {
			if formDefinitionFocusable(definition) {
				index = candidate
				break
			}
		}
	}
	if index < 0 || index >= len(state.definitions) {
		return
	}
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	textInput := state.editor != nil
	c.updateSettingsText(textInput)
	c.settings.invalidateSettingsWindow()
}

// deactivatePluginForm returns keyboard ownership to the settings page while preserving edits.
func (c *pluginSettingsController) deactivatePluginForm() {
	c.stopHotkeyRecording()
	if form := c.Form(); form != nil {
		syncFormFieldsEditorLocked(&form.formFieldsState)
		focused := form.focused
		form.active = false
		c.validatePluginFormField(form, focused)
		if pluginFormDirty(form.definitions, form.values, form.initial) {
			c.submitPluginSettings()
		}
	}
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

func (c *pluginSettingsController) focusPluginFormField(index int) {
	state := c.Form()
	if state == nil || index < 0 || index >= len(state.definitions) || !formDefinitionFocusable(state.definitions[index]) {
		return
	}
	c.stopHotkeyRecordingForDifferentField(&state.formFieldsState, index)
	previousFocused := state.focused
	syncFormFieldsEditorLocked(&state.formFieldsState)
	if previousFocused != index {
		c.validatePluginFormField(state, previousFocused)
	}
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	state.status = ""
	textInput := state.editor != nil
	c.updateSettingsText(textInput)
	c.settings.invalidateSettingsWindow()
	if previousFocused != index && state.definitions[index].Type != "woxview" && pluginFormDirty(state.definitions, state.values, state.initial) {
		c.submitPluginSettings()
	}
}

// blurPluginFormField shows validator messages under a plugin setting after it loses focus.
func (c *pluginSettingsController) blurPluginFormField(index int) {
	form := c.Form()
	if form == nil || form.saving {
		return
	}
	syncFormFieldsEditorLocked(&form.formFieldsState)
	c.validatePluginFormField(form, index)
	c.settings.invalidateSettingsWindow()
}

// validatePluginFormField records the first failing validator for one setting under that field.
func (c *pluginSettingsController) validatePluginFormField(form *pluginSettingsFormState, index int) {
	if form == nil || index < 0 || index >= len(form.definitions) {
		return
	}
	key := form.definitions[index].Value.Key
	if key == "" {
		return
	}
	errors := c.formTables.translateFormTableFieldErrors(validateFormFieldErrors([]formDefinition{form.definitions[index]}, form.values))
	if form.fieldErrors == nil {
		form.fieldErrors = map[string]string{}
	}
	if message := errors[key]; message != "" {
		form.fieldErrors[key] = message
	} else {
		delete(form.fieldErrors, key)
	}
	if len(form.fieldErrors) == 0 {
		form.fieldErrors = nil
	}
}

func clearPluginFormFieldError(form *pluginSettingsFormState, index int) {
	if form == nil || form.fieldErrors == nil || index < 0 || index >= len(form.definitions) {
		return
	}
	delete(form.fieldErrors, form.definitions[index].Value.Key)
	if len(form.fieldErrors) == 0 {
		form.fieldErrors = nil
	}
}

func (c *pluginSettingsController) movePluginFormFocus(delta int) {
	state := c.Form()
	if state == nil || len(state.definitions) == 0 {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	index := state.focused
	for step := 0; step < len(state.definitions); step++ {
		index = (index + delta + len(state.definitions)) % len(state.definitions)
		if formDefinitionFocusable(state.definitions[index]) {
			setFormFieldsFocusLocked(&state.formFieldsState, index)
			break
		}
	}
	if host := c.settings.host; host != nil {
		host.RequestFocus(woxwidget.Key(fmt.Sprintf("plugin-settings-field-%d", index)))
	}
	c.stopHotkeyRecordingForDifferentField(&state.formFieldsState, index)
	textInput := state.editor != nil
	c.updateSettingsText(textInput)
	c.settings.invalidateSettingsWindow()
}

func (c *pluginSettingsController) changePluginFormChoice(index, delta int) {
	state := c.Form()
	if state == nil || !state.active {
		return
	}
	if index >= 0 && index < len(state.definitions) && state.definitions[index].Type == "select" && state.definitions[index].Value.IsMulti {
		// Left/right must not replace the selected set with a single option.
		c.openFocusedPluginFormChoice(index)
		return
	}
	changeFormFieldsChoiceLocked(&state.formFieldsState, index, delta)
	state.status = ""
	clearPluginFormFieldError(state, index)
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
	c.submitPluginSettings()
}

// openFocusedPluginFormChoice resolves the retained field bounds for keyboard-opened menus.
func (c *pluginSettingsController) openFocusedPluginFormChoice(index int) {
	anchor := woxui.Rect{}
	if host := c.settings.host; host != nil {
		key := fmt.Sprintf("plugin-settings-field-%d", index)
		if form := c.Form(); form != nil && index >= 0 && index < len(form.definitions) && form.definitions[index].Type == "selectAIModel" {
			key += "-model"
		}
		anchor, _ = host.BoundsForKey(woxwidget.Key(key))
	}
	c.openPluginFormChoice(index, anchor)
}

// openPluginFormChoice presents the shared anchored dropdown for a plugin select field.
func (c *pluginSettingsController) openPluginFormChoice(index int, anchor woxui.Rect) {
	state := c.Form()
	if state == nil || index < 0 || index >= len(state.definitions) {
		return
	}
	definition := state.definitions[index]
	if definition.Type == "selectAIModel" {
		c.openPluginAIModelChoice(index, false, anchor)
		return
	}
	if definition.Type != "select" || len(definition.Value.Options) == 0 {
		return
	}
	if anchor.Width <= 0 || anchor.Height <= 0 {
		if host := c.settings.host; host != nil {
			anchor, _ = host.BoundsForKey(woxwidget.Key(fmt.Sprintf("plugin-settings-field-%d", index)))
		}
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	choices := make([]settingChoice, len(definition.Value.Options))
	icons := make(map[string]woxImage)
	for optionIndex, option := range definition.Value.Options {
		label := c.language.translate(option.Label)
		if strings.TrimSpace(label) == "" {
			label = option.Value
		}
		choices[optionIndex] = settingChoice{value: option.Value, label: label}
		if option.Icon.ImageType != "" && option.Icon.ImageData != "" {
			icons[option.Value] = option.Icon
		}
	}
	item := settingItem{
		key: "plugin:" + state.pluginID + ":" + definition.Value.Key, title: c.language.translate(definition.Value.Label),
		value: state.values[definition.Value.Key], choices: choices,
		icons: icons, preserveIconColor: len(icons) > 0,
		filterable: definition.Value.Filterable,
	}
	c.generalSettings().SetChoicePicker(&settingChoicePickerState{
		item: item, anchor: anchor,
		multi:    definition.Value.IsMulti,
		onChoose: func(choice settingChoice) { c.setPluginFormChoice(index, choice.value) },
	})
	state.status = ""
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

func aiModelProviderKey(model aiModel) string {
	return model.Provider + "\x00" + model.ProviderAlias
}

// openPluginAIModelChoice opens the provider or filterable model menu for one AI model field.
func (c *pluginSettingsController) openPluginAIModelChoice(index int, providerChoice bool, anchor woxui.Rect) {
	state := c.Form()
	if state == nil || index < 0 || index >= len(state.definitions) {
		return
	}
	definition := state.definitions[index]
	if definition.Type != "selectAIModel" {
		return
	}
	models := aiModelsFromOptions(definition.Value.Options)
	if len(models) == 0 {
		if cached := c.aiSettings().Models(); len(cached) > 0 {
			applyAIModelOptionsLocked(&state.formFieldsState, cached)
			models = aiModelsFromOptions(state.definitions[index].Value.Options)
		}
	}
	if len(models) == 0 {
		c.openPluginAIModelEmptyChoice(index, anchor)
		return
	}
	var selected aiModel
	_ = json.Unmarshal([]byte(state.values[definition.Value.Key]), &selected)
	selectedProvider := aiModelProviderKey(selected)
	choices := make([]settingChoice, 0, len(models))
	icons := make(map[string]woxImage)
	if providerChoice {
		seen := make(map[string]bool)
		for _, model := range models {
			key := aiModelProviderKey(model)
			if seen[key] {
				continue
			}
			seen[key] = true
			label := model.Provider
			if model.ProviderAlias != "" {
				label = model.ProviderAlias
			}
			choices = append(choices, settingChoice{value: key, label: label})
		}
		for _, provider := range c.aiSettings().ProviderCatalog() {
			for _, choice := range choices {
				providerName, _, _ := strings.Cut(choice.value, "\x00")
				if provider.Name == providerName {
					icons[choice.value] = provider.Icon
				}
			}
		}
	} else {
		for _, model := range models {
			if selectedProvider != "\x00" && aiModelProviderKey(model) != selectedProvider {
				continue
			}
			encoded, err := json.Marshal(model)
			if err == nil {
				choices = append(choices, settingChoice{value: string(encoded), label: model.Name})
			}
		}
		if len(choices) == 0 && selected.Name != "" {
			choices = append(choices, settingChoice{value: state.values[definition.Value.Key], label: selected.Name})
		}
		for _, provider := range c.aiSettings().ProviderCatalog() {
			if provider.Name != selected.Provider {
				continue
			}
			for _, choice := range choices {
				icons[choice.value] = provider.Icon
			}
		}
	}
	if len(choices) == 0 {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	currentValue := state.values[definition.Value.Key]
	if providerChoice {
		currentValue = selectedProvider
	}
	c.generalSettings().SetChoicePicker(&settingChoicePickerState{
		item: settingItem{
			key: "plugin-ai-model:" + definition.Value.Key, title: c.language.translate(definition.Value.Label), value: currentValue,
			choices: choices, icons: icons, preserveIconColor: true, filterable: !providerChoice,
		},
		anchor: anchor,
		onChoose: func(choice settingChoice) {
			if providerChoice {
				c.setPluginAIModelProvider(index, choice.value)
			} else {
				c.setPluginFormChoice(index, choice.value)
			}
		},
	})
	state.status = ""
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

const pluginAIModelOpenSettingsValue = "open-ai-settings"

// openPluginAIModelEmptyChoice keeps an empty picker usable by offering a jump to AI settings.
func (c *pluginSettingsController) openPluginAIModelEmptyChoice(index int, anchor woxui.Rect) {
	state := c.Form()
	if state == nil || index < 0 || index >= len(state.definitions) {
		return
	}
	if anchor.Width <= 0 || anchor.Height <= 0 {
		if host := c.settings.host; host != nil {
			anchor, _ = host.BoundsForKey(woxwidget.Key(fmt.Sprintf("plugin-settings-field-%d-provider", index)))
		}
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	c.generalSettings().SetChoicePicker(&settingChoicePickerState{
		item: settingItem{
			key:   "plugin-ai-model-empty:" + state.definitions[index].Value.Key,
			title: c.language.translate("i18n:ui_ai_model_selector_no_models_title"),
			choices: []settingChoice{{
				value: pluginAIModelOpenSettingsValue,
				label: c.language.translate("i18n:ui_ai_model_selector_open_ai_settings"),
			}},
		},
		anchor:   anchor,
		onChoose: func(settingChoice) { c.openPluginAISettings() },
	})
	state.status = c.language.translate("i18n:ui_ai_model_selector_no_models_desc")
	state.statusError = false
	if !c.aiSettings().ModelsLoaded() && !c.aiSettings().ModelsLoading() {
		c.aiSettings().SetModelsLoading(true)
		util.Go(c.lifecycleCtx, "load AI models for empty plugin picker", c.loadAIModels)
	}
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
}

// openPluginAISettings leaves the plugin form so the user can add a provider.
func (c *pluginSettingsController) openPluginAISettings() {
	c.generalSettings().SetChoicePicker(nil)
	c.selectSettingTab("ai")
}

func (c *pluginSettingsController) setPluginAIModelProvider(index int, providerKey string) {
	state := c.Form()
	if state == nil || index < 0 || index >= len(state.definitions) {
		return
	}
	for _, model := range aiModelsFromOptions(state.definitions[index].Value.Options) {
		if aiModelProviderKey(model) == providerKey {
			encoded, err := json.Marshal(model)
			if err == nil {
				c.setPluginFormChoice(index, string(encoded))
			}
			return
		}
	}
}

func (c *pluginSettingsController) setPluginAIModelName(index int, name string) {
	state := c.Form()
	if state == nil || index < 0 || index >= len(state.definitions) || strings.TrimSpace(name) == "" {
		return
	}
	definition := state.definitions[index]
	var model aiModel
	if json.Unmarshal([]byte(state.values[definition.Value.Key]), &model) != nil || model.Provider == "" {
		return
	}
	model.Name = name
	encoded, err := json.Marshal(model)
	if err != nil {
		return
	}
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	state.values[definition.Value.Key] = string(encoded)
	state.status = ""
	c.settings.invalidateSettingsWindow()
	c.submitPluginSettings()
}

func (c *pluginSettingsController) finishPluginAIModelEdit(index int, name string) {
	state := c.Form()
	if state == nil || index < 0 || index >= len(state.definitions) {
		return
	}
	definition := state.definitions[index]
	var selected aiModel
	_ = json.Unmarshal([]byte(state.values[definition.Value.Key]), &selected)
	models := aiModelsFromOptions(definition.Value.Options)
	for _, model := range models {
		if aiModelProviderKey(model) == aiModelProviderKey(selected) && model.Name == name {
			encoded, err := json.Marshal(model)
			if err == nil {
				c.setPluginFormChoice(index, string(encoded))
			}
			return
		}
	}
	for _, model := range models {
		if aiModelProviderKey(model) == aiModelProviderKey(selected) {
			encoded, err := json.Marshal(model)
			if err == nil {
				c.setPluginFormChoice(index, string(encoded))
			}
			return
		}
	}
}

// togglePluginMultiChoice adds or removes one option in a comma-separated setting.
// Selecting an IsSelectAll option stores only that value. Any other choice removes select-all values,
// so a stored "all" does not keep every option selected after the user picks one.
func togglePluginMultiChoice(options []formOption, current, value string) string {
	selectAll := false
	selectAllValues := map[string]struct{}{}
	for _, option := range options {
		if !option.IsSelectAll {
			continue
		}
		selectAllValues[option.Value] = struct{}{}
		if option.Value == value {
			selectAll = true
		}
	}
	selected := false
	values := make([]string, 0)
	for _, existing := range strings.Split(current, ",") {
		existing = strings.TrimSpace(existing)
		if existing == "" {
			continue
		}
		if existing == value {
			selected = true
			continue
		}
		if selectAll {
			continue
		}
		if _, drop := selectAllValues[existing]; drop {
			continue
		}
		values = append(values, existing)
	}
	if selectAll && !selected {
		return value
	}
	if !selected {
		values = append(values, value)
	}
	return strings.Join(values, ",")
}

// setPluginFormChoice stages one exact dropdown value without depending on option ordering.
func (c *pluginSettingsController) setPluginFormChoice(index int, value string) {
	state := c.Form()
	if state == nil || index < 0 || index >= len(state.definitions) {
		return
	}
	definition := state.definitions[index]
	found := false
	for _, option := range definition.Value.Options {
		if option.Value == value {
			found = true
			break
		}
	}
	if !found {
		return
	}
	if definition.Type == "select" && definition.Value.IsMulti {
		value = togglePluginMultiChoice(definition.Value.Options, state.values[definition.Value.Key], value)
		if picker := c.generalSettings().ChoicePicker(); picker != nil && picker.multi {
			picker.item.value = value
		}
	}
	setFormFieldsFocusLocked(&state.formFieldsState, index)
	state.values[definition.Value.Key] = value
	state.status = ""
	clearPluginFormFieldError(state, index)
	c.updateSettingsText(false)
	c.settings.invalidateSettingsWindow()
	c.submitPluginSettings()
}

func (c *pluginSettingsController) editPluginFormKey(event woxui.KeyEvent) {
	state := c.Form()
	if state != nil && state.active && state.editor != nil && state.focused >= 0 && state.focused < len(state.definitions) {
		_, changed := handleFormEditorKey(state.editor, state.definitions[state.focused], event)
		if changed {
			syncFormFieldsEditorLocked(&state.formFieldsState)
			state.status = ""
			clearPluginFormFieldError(state, state.focused)
		}
	}
	c.settings.invalidateSettingsWindow()
}

// onPluginSettingsTextInput commits native IME events only while a plugin textbox owns focus.
func (c *pluginSettingsController) onPluginSettingsTextInput(_ woxui.TextInputEvent) bool {
	state := c.Form()
	active := c.settings.open && c.settings.tab == "plugins" && state != nil && state.active
	return active
}

func (c *pluginSettingsController) setPluginFormText(index int, value string) {
	form := c.Form()
	changed := form != nil && setFormFieldsTextLocked(&form.formFieldsState, index, value)
	if !changed {
		return
	}
	form.status = ""
	clearPluginFormFieldError(form, index)
	c.settings.invalidateSettingsWindow()
	// A picked path is complete, so persist it before the next launcher query.
	if form.definitions[index].Type == "dirPath" || form.definitions[index].Type == "filePath" {
		c.submitPluginSettings()
	}
}

// pickPluginFormPath fills a plugin path setting from the native picker.
func (c *pluginSettingsController) pickPluginFormPath(index int) {
	form := c.Form()
	if form == nil || index < 0 || index >= len(form.definitions) || (form.definitions[index].Type != "dirPath" && form.definitions[index].Type != "filePath") {
		return
	}
	window := c.settings.settingsNativeWindow()
	if window == nil {
		return
	}
	path, err := window.PickFile(formPathDialogOptions(form.definitions[index]))
	if c.Form() != form {
		return
	}
	if err != nil {
		form.status = err.Error()
		c.settings.invalidateSettingsWindow()
		return
	}
	if path != "" {
		c.setPluginFormText(index, path)
	}
}

// preparePluginSettingSaveValues separates staged form values from the normalized payload sent to core.
func preparePluginSettingSaveValues(state *pluginSettingsFormState) (map[string]string, map[string]string, error) {
	submitted := make(map[string]string)
	for _, key := range editableFormKeys(state.definitions) {
		if state.values[key] != state.initial[key] {
			submitted[key] = state.values[key]
		}
	}
	persisted := make(map[string]string, len(submitted))
	for key, value := range submitted {
		persisted[key] = value
	}
	if value, ok := persisted["TriggerKeywords"]; ok {
		keywords, err := decodePluginTriggerKeywordRows(value)
		if err != nil {
			return nil, nil, err
		}
		persisted["TriggerKeywords"] = strings.Join(keywords, ",")
	}
	return submitted, persisted, nil
}

// validatePluginTriggerKeywordTableRow prevents installed plugins from claiming the same non-global route.
func (c *pluginSettingsController) validatePluginTriggerKeywordTableRow(state *formTableEditorState) string {
	if state == nil || state.definition.Value.Key != "TriggerKeywords" || state.rowForm == nil {
		return ""
	}
	keyword := strings.TrimSpace(state.rowForm.values["keyword"])
	state.rowForm.values["keyword"] = keyword
	if keyword == "" || keyword == "*" {
		return ""
	}
	for index, row := range state.rows {
		if index != state.rowIndex && strings.TrimSpace(fmt.Sprint(row["keyword"])) == keyword {
			return c.language.translate("i18n:ui_plugin_trigger_keyword_duplicate_in_plugin")
		}
	}
	pluginForm := c.Form()
	if pluginForm == nil {
		return ""
	}
	for _, plugin := range c.Plugins() {
		if plugin.ID == pluginForm.pluginID {
			if slices.Contains(plugin.RuntimeTriggerKeywords, keyword) {
				return c.language.translate("i18n:ui_plugin_trigger_keyword_duplicate_in_plugin")
			}
			continue
		}
		for _, existing := range plugin.TriggerKeywords {
			if strings.TrimSpace(existing) == keyword {
				name := strings.TrimSpace(plugin.Name)
				if name == "" {
					name = plugin.ID
				}
				return fmt.Sprintf(c.language.translate("i18n:ui_plugin_trigger_keyword_duplicate_in_other_plugin"), name)
			}
		}
	}
	return ""
}

// submitPluginSettings serializes auto-saves while retaining edits made during an in-flight request.
func (c *pluginSettingsController) submitPluginSettings() {
	state := c.Form()
	if state == nil || state.saving || c.Operation() != "" {
		return
	}
	syncFormFieldsEditorLocked(&state.formFieldsState)
	if fieldErrors := c.formTables.translateFormTableFieldErrors(validateFormFieldErrors(state.definitions, state.values)); len(fieldErrors) > 0 {
		pluginID := state.pluginID
		if form := c.Form(); form != nil && form.pluginID == pluginID {
			form.fieldErrors = fieldErrors
		}
		c.settings.invalidateSettingsWindow()
		return
	}
	submittedValues, persistedValues, err := preparePluginSettingSaveValues(state)
	if err != nil {
		state.status = "Could not prepare plugin settings: " + err.Error()
		state.statusError = true
		c.settings.invalidateSettingsWindow()
		return
	}
	if len(persistedValues) == 0 {
		return
	}
	state.saving = true
	state.status = ""
	state.statusError = false
	state.fieldErrors = nil
	state.revision++
	pluginID := state.pluginID
	submitted := state
	c.settings.invalidateSettingsWindow()

	c.settings.runSave(c.lifecycleCtx, "save plugin settings", func() {
		ctx := c.lifecycleCtx
		if !slices.Contains(splitPluginTriggerKeywords(persistedValues["TriggerKeywords"]), "*") {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
		}
		saveErr := c.services.UpdatePluginSettings(ctx, c.sessionID, pluginID, persistedValues)
		var saveRevision uint64
		_ = c.runOnUI("apply plugin settings save", func() {
			resubmit := c.reconcilePluginSettingSave(submitted, pluginID, submittedValues, persistedValues, saveErr)
			saveRevision = c.settingSaveRevisions[pluginID]
			if resubmit {
				c.submitPluginSettings()
			}
			c.settings.invalidateSettingsWindow()
		})
		if saveErr != nil {
			util.GetLogger().Warn(c.lifecycleCtx, "save plugin settings failed: "+diagnostic.ErrorKind(saveErr))
			return
		}
		// Dynamic settings may depend on any saved value, so always resolve them again.
		c.refreshPluginFormDefinitions(pluginID, saveRevision)
	})
}

// reconcilePluginSettingSave applies one finished save to the form that started it.
// Switching plugins replaces that form before UpdatePluginSettings returns. The
// callback used to match only the plugin id, write the saved value into the new
// form's initial, and resubmit. A fast switch-back had rebuilt that form from the
// stale empty value, so the resubmit failed not_empty and the refresh then refused
// to replace the now-dirty form. Edits on the original form are submitted again.
// A later form is left alone when it already has edits; a clean one is rebuilt
// from the catalog so the saved value shows up. It returns true when the original
// form still has unsaved edits.
func (c *pluginSettingsController) reconcilePluginSettingSave(submitted *pluginSettingsFormState, pluginID string, submittedValues, persistedValues map[string]string, saveErr error) bool {
	form := c.Form()
	sameForm := form != nil && form == submitted
	if sameForm {
		form.saving = false
		if saveErr != nil {
			var fieldErr *contract.PluginSettingUpdateError
			if errors.As(saveErr, &fieldErr) {
				if value, ok := submittedValues[fieldErr.Key]; ok {
					if value != form.values[fieldErr.Key] {
						return true
					}
					form.fieldErrors = map[string]string{fieldErr.Key: fieldErr.Err.Error()}
					return false
				}
			}
			form.status, form.statusError = saveErr.Error(), true
		} else {
			for key, value := range submittedValues {
				form.initial[key] = value
			}
			form.status = ""
			form.statusError = false
		}
	}
	if saveErr != nil {
		return false
	}
	c.settingSaveRevisions[pluginID]++
	c.applySavedPluginSettingValues(pluginID, persistedValues)
	if sameForm {
		return pluginFormDirty(form.definitions, form.values, form.initial)
	}
	if form == nil || form.pluginID != pluginID || pluginFormDirty(form.definitions, form.values, form.initial) {
		return false
	}
	plugins := c.Plugins()
	selected := c.Selected()
	if selected < 0 || selected >= len(plugins) || plugins[selected].ID != pluginID {
		return false
	}
	c.setPluginSelectionLocked(selected)
	return false
}

// refreshPluginFormDefinitions reloads one installed plugin's setting definitions without flashing the catalog.
func (c *pluginSettingsController) refreshPluginFormDefinitions(pluginID string, saveRevision uint64) {
	plugins, err := loadPluginSettingsPlugins(c.lifecycleCtx, c.services, c.sessionID, false)
	if err != nil {
		util.GetLogger().Warn(c.lifecycleCtx, "refresh plugin form definitions failed: "+diagnostic.ErrorKind(err))
		return
	}
	requestModels := false
	requestProviders := false
	_ = c.runOnUI("refresh plugin form definitions", func() {
		// Catalog reads include setting values as well as dynamic definitions. A
		// slower earlier read must not overwrite values committed by a later save.
		if saveRevision != c.settingSaveRevisions[pluginID] {
			return
		}
		current := c.Plugins()
		if c.PluginsStore() {
			current = c.installedCatalog.plugins
		}
		for index := range current {
			if current[index].ID != pluginID {
				continue
			}
			for _, updated := range plugins {
				if updated.ID != pluginID {
					continue
				}
				if updated.Process == nil || !updated.HasDynamicSettings {
					current[index].SettingDefinitions = updated.SettingDefinitions
				} else {
					// A catalog row omits dynamic keys. Keep the resolved definitions and
					// their values together until the selected plugin returns fresh detail.
					if updated.Setting.Settings == nil {
						updated.Setting.Settings = make(map[string]string)
					}
					for _, def := range current[index].SettingDefinitions {
						key := def.Value.Key
						if _, present := updated.Setting.Settings[key]; !present {
							if value, ok := current[index].Setting.Settings[key]; ok {
								updated.Setting.Settings[key] = value
							}
						}
					}
				}
				current[index].HasDynamicSettings = updated.HasDynamicSettings
				current[index].Process = updated.Process
				current[index].TriggerKeywords = updated.TriggerKeywords
				current[index].RuntimeTriggerKeywords = updated.RuntimeTriggerKeywords
				current[index].TriggerKeywordMetadata = updated.TriggerKeywordMetadata
				current[index].Commands = updated.Commands
				if c.resolvingDynamic == pluginID {
					c.dynamicRevision++
					c.resolvingDynamic = ""
				}
				current[index].Setting = updated.Setting
				break
			}
			if !c.PluginsStore() {
				c.SetPlugins(current)
			}
			c.cachePlugins(false, current)
			c.settingsSearch().SetPlugins(current)
			if form := c.Form(); !c.PluginsStore() && form != nil && form.pluginID == pluginID {
				c.setPluginSelectionLocked(c.Selected())
				requestModels, requestProviders = c.queuePluginFormAIModelsLocked()
			}
			break
		}
		c.settings.invalidateSettingsWindow()
	})
	c.startPluginFormAIModelLoads(requestModels, requestProviders)
}

// applySavedPluginSettingValues keeps the local catalog consistent until its next normal refresh.
func (c *pluginSettingsController) applySavedPluginSettingValues(pluginID string, values map[string]string) {
	plugins := c.Plugins()
	if c.PluginsStore() {
		plugins = c.installedCatalog.plugins
	}
	updated := false
	for index := range plugins {
		if plugins[index].ID != pluginID {
			continue
		}
		if plugins[index].Setting.Settings == nil {
			plugins[index].Setting.Settings = make(map[string]string)
		}
		for key, value := range values {
			if key == "TriggerKeywords" {
				keywords := splitPluginTriggerKeywords(value)
				plugins[index].Setting.TriggerKeywords = keywords
				plugins[index].TriggerKeywords = mergePluginTriggerKeywords(keywords, plugins[index].RuntimeTriggerKeywords)
				continue
			}
			plugins[index].Setting.Settings[key] = value
		}
		updated = true
		break
	}
	// A save that finishes after ReleaseWindowMemory has cleared the catalog must not
	// mark an empty installed catalog as loaded.
	if !updated {
		return
	}
	if !c.PluginsStore() {
		c.SetPlugins(plugins)
	}
	c.cachePlugins(false, plugins)
	c.settingsSearch().SetPlugins(plugins)
}

// splitPluginTriggerKeywords normalizes the comma-separated core representation.
func splitPluginTriggerKeywords(value string) []string {
	parts := strings.Split(value, ",")
	keywords := make([]string, 0, len(parts))
	for _, part := range parts {
		if keyword := strings.TrimSpace(part); keyword != "" {
			keywords = append(keywords, keyword)
		}
	}
	return keywords
}

// resolveSelectedDynamicFields runs plugin callbacks off the UI thread and discards stale selections.
func (c *pluginSettingsController) resolveSelectedDynamicFields(p pluginSettingsPlugin) {
	if c.resolvingDynamic != p.ID {
		c.dynamicRevision++
		c.resolvingDynamic = ""
	}
	if c.PluginsStore() || p.IsDisable || p.Process == nil || !p.HasDynamicSettings || c.resolvingDynamic == p.ID || pluginSuspendedOffline(p) {
		return
	}
	resolver, ok := c.services.(contract.PluginProcessSettingsServices)
	if !ok {
		return
	}
	c.resolvingDynamic = p.ID
	rev := c.dynamicRevision
	util.Go(c.lifecycleCtx, "resolve selected plugin settings", func() {
		item, err := resolver.PluginSettingsDetail(c.lifecycleCtx, c.sessionID, p.ID)
		var resolved []pluginSettingsPlugin
		if err == nil {
			resolved, err = pluginSettingsPluginsFromContract([]contract.PluginCatalogItem{item})
		}
		_ = c.runOnUI("apply dynamic plugin settings", func() {
			if rev != c.dynamicRevision {
				return
			}
			c.resolvingDynamic = ""
			index := c.Selected()
			if c.PluginsStore() || index < 0 || index >= len(c.plugins) || c.plugins[index].ID != p.ID {
				return
			}
			if err != nil {
				c.SetOperationError(err.Error())
			} else {
				detail := resolved[0]
				detail.HasDynamicSettings = false
				c.plugins[index] = detail
				c.cachePlugins(false, c.plugins)
				c.settingsSearch().SetPlugins(c.plugins)
				c.setPluginSelectionLocked(index)
			}
			c.settings.invalidateSettingsWindow()
		})
	})
}

// refreshInstalledRuntimeState updates runtime-owned trigger keywords, commands, and clean
// settings in place without rebuilding dirty forms or discarding unsaved user edits.
func (c *pluginSettingsController) refreshInstalledRuntimeState() {
	if c == nil || c.services == nil {
		return
	}
	if !c.installedCatalog.loaded && len(c.installedCatalog.plugins) == 0 && (c.PluginsStore() || len(c.plugins) == 0) {
		return
	}
	revision := c.memoryRevision
	saveRevisions := maps.Clone(c.settingSaveRevisions)
	util.Go(c.lifecycleCtx, "refresh installed plugin runtime state", func() {
		plugins, err := loadPluginSettingsPlugins(c.lifecycleCtx, c.services, c.sessionID, false)
		if err != nil {
			util.GetLogger().Warn(c.lifecycleCtx, "refresh installed plugin runtime state failed: "+diagnostic.ErrorKind(err))
			return
		}
		_ = c.runOnUI("apply installed plugin runtime state", func() {
			if revision != c.memoryRevision {
				return
			}
			c.applyInstalledRuntimeStateWithRevisionsLocked(plugins, saveRevisions)
			c.settings.invalidateSettingsWindow()
		})
	})
}

func (c *pluginSettingsController) applyInstalledRuntimeStateLocked(updatedPlugins []pluginSettingsPlugin) {
	c.applyInstalledRuntimeStateWithRevisionsLocked(updatedPlugins, nil)
}

func (c *pluginSettingsController) applyInstalledRuntimeStateWithRevisionsLocked(updatedPlugins []pluginSettingsPlugin, saveRevisions map[string]uint64) {
	activeInstalled := !c.PluginsStore() && len(c.Plugins()) > 0
	current := c.installedCatalog.plugins
	if activeInstalled {
		current = c.Plugins()
	}
	if len(current) == 0 && !c.installedCatalog.loaded {
		return
	}
	existingByID := make(map[string]pluginSettingsPlugin, len(current))
	for _, existing := range current {
		existingByID[existing.ID] = existing
	}
	selectedSettingsChanged := false
	selectedRoutesChanged := false
	merged := make([]pluginSettingsPlugin, 0, len(updatedPlugins))
	for _, updated := range updatedPlugins {
		if existing, ok := existingByID[updated.ID]; ok {
			if activeInstalled && c.Form() != nil && c.Form().pluginID == existing.ID {
				selectedRoutesChanged = !slices.Equal(existing.TriggerKeywords, updated.TriggerKeywords) || !slices.Equal(existing.Commands, updated.Commands)
			}
			existing.Runtime = updated.Runtime
			existing.source = updated.source
			existing.TriggerKeywords = updated.TriggerKeywords
			existing.RuntimeTriggerKeywords = updated.RuntimeTriggerKeywords
			existing.TriggerKeywordMetadata = updated.TriggerKeywordMetadata
			existing.Commands = updated.Commands
			existing.GrantedNetworkHosts = updated.GrantedNetworkHosts
			existing.GrantedFilesystemPaths = updated.GrantedFilesystemPaths
			existing.GrantedFilesystemWritePaths = updated.GrantedFilesystemWritePaths
			existing.AuthorizedDirectories = updated.AuthorizedDirectories
			existing.Process = updated.Process
			revisionCurrent := saveRevisions == nil || saveRevisions[updated.ID] == c.settingSaveRevisions[updated.ID]
			if revisionCurrent {
				changed := false
				if len(updated.Setting.Settings) > 0 {
					nextSettings := maps.Clone(existing.Setting.Settings)
					if nextSettings == nil {
						nextSettings = make(map[string]string, len(updated.Setting.Settings))
					}
					for key, value := range updated.Setting.Settings {
						if prev, exists := nextSettings[key]; !exists || prev != value {
							nextSettings[key] = value
							changed = true
						}
					}
					if changed {
						existing.Setting.Settings = nextSettings
					}
				}
				if len(updated.Setting.TriggerKeywords) > 0 && !slices.Equal(existing.Setting.TriggerKeywords, updated.Setting.TriggerKeywords) {
					existing.Setting.TriggerKeywords = slices.Clone(updated.Setting.TriggerKeywords)
					changed = true
				}
				if changed && activeInstalled && c.Form() != nil && c.Form().pluginID == existing.ID {
					selectedSettingsChanged = true
				}
			}
			merged = append(merged, existing)
			continue
		}
		merged = append(merged, updated)
	}
	if activeInstalled {
		c.SetPlugins(merged)
		if len(merged) == 0 {
			c.SetSelected(-1)
			c.SetForm(nil)
		} else if c.Selected() >= len(merged) {
			c.SetSelected(len(merged) - 1)
		}
	}
	c.cachePlugins(false, merged)
	c.settingsSearch().SetPlugins(merged)
	if selectedSettingsChanged && c.Selected() >= 0 && c.Selected() < len(merged) && c.Form() != nil && c.Form().pluginID == merged[c.Selected()].ID {
		c.setPluginSelectionLocked(c.Selected())
	} else if selectedRoutesChanged {
		c.loadPluginHotkeys()
	}
}
