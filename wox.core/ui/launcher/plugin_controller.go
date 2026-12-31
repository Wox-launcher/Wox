package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"wox/plugin"
	"wox/ui/contract"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// pluginSettingsSnapshot is the immutable Plugin tab state consumed by the view layer.
// Mirrors the flat fields that previously lived on settingsSnapshot (plugins,
// pluginsLoading, pluginsError, pluginSelected, pluginSearch, pluginSearchFocused,
// pluginFilters, pluginFilterOpen, pluginDetailTab, pluginForm, pluginsStore,
// pluginOperation, pluginOperationError, pluginUninstallArmed) and adds pluginsLoaded
// which the load decisions in selectSettingTab need.
type pluginSettingsSnapshot struct {
	Plugins              []pluginSettingsPlugin
	InstalledPlugins     []pluginSettingsPlugin
	InstalledLoaded      bool
	PluginsLoading       bool
	PluginsLoaded        bool
	PluginsError         string
	PluginSelected       int
	PluginSearch         woxui.TextEditingState
	PluginSearchFocused  bool
	PluginFilters        pluginFilterState
	PluginFilterOpen     bool
	PluginDetailTab      string
	PluginForm           *pluginSettingsFormSnapshot
	PluginsStore         bool
	PluginOperation      string
	PluginOperationError string
	InstallGuideID       string
	PluginUninstallArmed string
	PluginSettingAction  pluginSettingActionState
	ModelManager         *modelManagerSnapshot
}

// pluginSettingActionState belongs to the operation, so form refreshes cannot discard its progress or error.
type pluginSettingActionState struct {
	pluginID  string
	actionID  string
	errorText string
}

// pluginSettingsServices is the Core surface used by the Plugins settings page.
type pluginSettingsServices interface {
	contract.PluginCatalogSettingsServices
	contract.PluginOperationSettingsServices
	contract.ModelManagementSettingsServices
	OpenPath(ctx context.Context, sessionID string, path string) error
}

// Each catalog can be prepared independently while Settings displays another page.
type pluginCatalogCache struct {
	plugins       []pluginSettingsPlugin
	loaded        bool
	cancelPreload context.CancelFunc
}

func (cache *pluginCatalogCache) stopPreload() {
	if cache.cancelPreload != nil {
		cache.cancelPreload()
		cache.cancelPreload = nil
	}
}

// pluginSettingsController owns the Plugins settings page: catalogs, selection, search,
// filters, detail tabs, lifecycle operations, the editable settings form and its
// auto-save. The page renders in the Settings window and shares that window's choice
// picker, search index, AI model catalog and table editor with other pages; those
// collaborators and the App-owned flows it starts are injected by bindPluginSettings.
type pluginSettingsController struct {
	page             *pluginSettingPage
	resolvingDynamic string
	dynamicRevision  uint64
	deps             CommonDeps

	services     pluginSettingsServices
	sessionID    string
	lifecycleCtx context.Context
	runOnUI      func(string, func()) error
	language     *languageCatalog
	settings     *settingsWindowController
	formTables   *formTableController

	generalSettings func() *generalSettingsController
	themeSettings   func() *themeSettingsController
	aiSettings      func() *aiSettingsController
	settingsSearch  func() *settingsSearchController

	imageForTint                func(woxImage, *woxui.Color, int) *woxui.Image
	imageForSurface             func(woxImage, int, woxui.Color) *woxui.Image
	imageErrorForSurface        func(woxImage, int, woxui.Color) string
	imagesReady                 func() bool
	usePinYin                   func() bool
	updateSettingsText          func(bool)
	buildFormField              func(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) woxwidget.Widget
	measureFormLabelWidth       func(definitions []formDefinition, window *woxui.Window, minimum, maximum float32) float32
	localizedRuntimeDisplayName func(runtime string) string
	setSettingChoiceTooltip     func(inside bool, text string, anchor woxui.Rect)
	closeSettingChoicePicker    func()
	selectSettingTab            func(tab string)
	openPreviewImage            func(image woxImage)
	runQueryTest                func(query plainQuery)
	openQueryHotkey             func(queryHotkeyPrefill)
	openPluginSettings          func(string)
	openWidgetManager           func()

	stopHotkeyRecording                  func()
	stopHotkeyRecordingForDifferentField func(target *formFieldsState, index int)
	startHotkeyRecording                 func(idPrefix string, target *formFieldsState, index int, persistKey string, allowedKinds []string, onKey func(woxui.KeyEvent) bool)
	retargetHotkeyRecording              func(previous, current *formFieldsState)

	loadAIModels          func()
	loadAIProviderCatalog func()
	openFormTable         func(index int)

	// modelManager is the modal download manager opened from OCR model fields.
	modelManager *modelManagerState

	// nativeSettingsPluginID disables the native settings button while that plugin's own window is open.
	nativeSettingsPluginID string

	plugins              []pluginSettingsPlugin
	installedCatalog     pluginCatalogCache
	storeCatalog         pluginCatalogCache
	pluginsLoading       bool
	pluginsLoaded        bool
	pluginsError         string
	pluginSelected       int
	pluginSearchEditor   *woxui.TextEditor
	pluginSearchFocused  bool
	pluginFilters        pluginFilterState
	pluginFilterOpen     bool
	pluginDetailTab      string
	pluginForm           *pluginSettingsFormState
	pluginsStore         bool
	pluginOperation      string
	pluginOperationError string
	installGuideID       string
	pluginUninstallArmed string
	settingAction        pluginSettingActionState
	memoryRevision       uint64
	// settingSaveRevisions prevents an earlier definition refresh from reverting a later save of the same plugin.
	settingSaveRevisions map[string]uint64
}

func newPluginSettingsController(deps CommonDeps) *pluginSettingsController {
	return &pluginSettingsController{
		deps:                 deps,
		settingSaveRevisions: make(map[string]uint64),
	}
}

// bindPluginSettings wires the Plugins page to Core, the Settings window and the
// App-owned flows it opens (table editor, model manager, hotkey recording).
func (a *App) bindPluginSettings() {
	c := a.pluginSettings
	if c == nil {
		return
	}
	c.services = a.services
	c.sessionID = a.sessionID
	c.lifecycleCtx = a.lifecycleCtx
	c.runOnUI = a.runOnUI
	c.language = &a.language
	c.settings = &a.settingsWindow
	c.formTables = &a.formTables

	c.generalSettings = func() *generalSettingsController { return a.generalSettings }
	c.themeSettings = func() *themeSettingsController { return a.themeSettings }
	c.aiSettings = func() *aiSettingsController { return a.aiSettings }
	c.settingsSearch = func() *settingsSearchController { return a.settingsSearch }

	c.imageForTint = a.imageForTint
	c.imageForSurface = a.imageForSurface
	c.imageErrorForSurface = a.imageErrorForSurface
	c.imagesReady = func() bool { return a.imageStore.imageLastUsed != nil }
	c.usePinYin = a.usePinYin
	c.updateSettingsText = a.updateSettingsTextInput
	c.buildFormField = a.buildFormField
	c.measureFormLabelWidth = a.measureFormLabelWidth
	c.localizedRuntimeDisplayName = func(runtime string) string { return a.runtimeSettings.localizedRuntimeDisplayName(runtime) }
	c.setSettingChoiceTooltip = a.settingsWindow.setSettingChoiceTooltip
	c.closeSettingChoicePicker = func() { a.generalSettings.closeSettingChoicePicker() }
	c.selectSettingTab = a.selectSettingTab
	c.openPreviewImage = a.previews.openPreviewImageOverlay
	c.runQueryTest = a.runLauncherQueryTest
	c.openQueryHotkey = a.openPrefilledQueryHotkeyEditor
	c.openPluginSettings = a.openInstalledPluginSettings
	c.openWidgetManager = func() { a.selectSettingsNavItem(settingNavSpec{tab: "general", mode: widgetSettingsPath}) }

	c.stopHotkeyRecording = a.hotkeyRecording.stopHotkeyRecording
	c.stopHotkeyRecordingForDifferentField = a.hotkeyRecording.stopHotkeyRecordingForDifferentField
	c.startHotkeyRecording = a.hotkeyRecording.startHotkeyRecording
	c.retargetHotkeyRecording = a.hotkeyRecording.retargetHotkeyRecording

	c.loadAIModels = a.loadAIModels
	c.loadAIProviderCatalog = func() { a.aiSettings.loadAIProviderCatalog() }
	c.openFormTable = a.openPluginFormTable
}

func (c *pluginSettingsController) Plugins() []pluginSettingsPlugin {
	return append([]pluginSettingsPlugin(nil), c.plugins...)
}

func (c *pluginSettingsController) SetPlugins(plugins []pluginSettingsPlugin) {
	c.plugins = slices.Clone(plugins)
	c.clearMissingSourceFilter()
}

func (c *pluginSettingsController) catalogCache(store bool) *pluginCatalogCache {
	if store {
		return &c.storeCatalog
	}
	return &c.installedCatalog
}

// CachedPlugins returns the previously loaded catalog for immediate list switching.
func (c *pluginSettingsController) CachedPlugins(store bool) ([]pluginSettingsPlugin, bool) {
	cache := c.catalogCache(store)
	return slices.Clone(cache.plugins), cache.loaded
}

// cachePlugins stores one catalog independently from the currently visible list.
func (c *pluginSettingsController) cachePlugins(store bool, plugins []pluginSettingsPlugin) {
	cache := c.catalogCache(store)
	cache.plugins = slices.Clone(plugins)
	cache.loaded = true
}

// invalidateCachedPlugins also prevents an earlier preload from restoring stale metadata.
func (c *pluginSettingsController) invalidateCachedPlugins(store bool) {
	cache := c.catalogCache(store)
	cache.stopPreload()
	cache.loaded = false
	if !store && c.settingsSearch != nil {
		search := c.settingsSearch()
		search.revision++
		search.SetLoaded(false)
		search.SetLoading(false)
	}
}

func (c *pluginSettingsController) PluginsLoading() bool {
	return c.pluginsLoading
}

func (c *pluginSettingsController) SetPluginsLoading(loading bool) {
	c.pluginsLoading = loading
}

func (c *pluginSettingsController) PluginsLoaded() bool {
	return c.pluginsLoaded
}

func (c *pluginSettingsController) SetPluginsLoaded(loaded bool) {
	c.pluginsLoaded = loaded
}

func (c *pluginSettingsController) PluginsError() string {
	return c.pluginsError
}

func (c *pluginSettingsController) SetPluginsError(msg string) {
	c.pluginsError = msg
}

func (c *pluginSettingsController) Selected() int {
	return c.pluginSelected
}

func (c *pluginSettingsController) SetSelected(index int) {
	if c.page != nil && (index < 0 || index >= len(c.plugins) || c.plugins[index].ID != c.page.pluginID || c.plugins[index].IsDisable) {
		c.closeSettingPage()
	}
	if index < 0 || index >= len(c.plugins) || c.plugins[index].ID != c.installGuideID {
		c.installGuideID = ""
	}
	c.pluginSelected = index
}

func (c *pluginSettingsController) SearchEditor() *woxui.TextEditor {
	return c.pluginSearchEditor
}

func (c *pluginSettingsController) SetSearchEditor(editor *woxui.TextEditor) {
	c.pluginSearchEditor = editor
}

func (c *pluginSettingsController) SearchFocused() bool {
	return c.pluginSearchFocused
}

func (c *pluginSettingsController) SetSearchFocused(focused bool) {
	c.pluginSearchFocused = focused
}

func (c *pluginSettingsController) Filters() pluginFilterState {
	return c.pluginFilters
}

func (c *pluginSettingsController) SetFilters(filters pluginFilterState) {
	c.pluginFilters = filters
	c.clearMissingSourceFilter()
}

// A refresh can remove the last plugin from a source while its filter is
// selected. Keep all other filters, including the user's enabled-state choice.
func (c *pluginSettingsController) clearMissingSourceFilter() {
	id, ok := strings.CutPrefix(c.pluginFilters.runtime, pluginFilterSourcePrefix)
	if !ok {
		return
	}
	for i := range c.plugins {
		if c.plugins[i].source.ID == id {
			return
		}
	}
	c.pluginFilters.runtime = ""
}

func (c *pluginSettingsController) FilterOpen() bool {
	return c.pluginFilterOpen
}

func (c *pluginSettingsController) SetFilterOpen(open bool) {
	c.pluginFilterOpen = open
}

func (c *pluginSettingsController) DetailTab() string {
	return c.pluginDetailTab
}

func (c *pluginSettingsController) SetDetailTab(tab string) {
	c.pluginDetailTab = tab
}

// Form returns the live plugin settings form pointer. Cross-domain callers
// (model_manager, settings_search, requirement_preview, form_table) compare table-editor
// and recording targets against &Form().formFieldsState and mutate the form on the UI thread.
func (c *pluginSettingsController) Form() *pluginSettingsFormState {
	return c.pluginForm
}

// SetForm installs the plugin settings inline form. Passing nil clears it. The form is
// built by setPluginSelectionLocked from the selected plugin's SettingDefinitions and
// persisted values, and the view layer reads it through the snapshot.
func (c *pluginSettingsController) SetForm(form *pluginSettingsFormState) {
	c.pluginForm = form
}

func (c *pluginSettingsController) PluginsStore() bool {
	return c.pluginsStore
}

func (c *pluginSettingsController) SetPluginsStore(store bool) {
	if store {
		c.closeSettingPage()
	}
	c.pluginsStore = store
}

func (c *pluginSettingsController) Operation() string {
	return c.pluginOperation
}

func (c *pluginSettingsController) SetOperation(op string) {
	c.pluginOperation = op
}

func (c *pluginSettingsController) OperationError() string {
	return c.pluginOperationError
}

func (c *pluginSettingsController) SetOperationError(msg string) {
	c.pluginOperationError = msg
}

func (c *pluginSettingsController) UninstallArmed() string {
	return c.pluginUninstallArmed
}

func (c *pluginSettingsController) SetUninstallArmed(id string) {
	c.pluginUninstallArmed = id
}

// ModelManager returns the live model-manager overlay state; Snapshot copies it for the view layer.
func (c *pluginSettingsController) ModelManager() *modelManagerState {
	return c.modelManager
}

// SetModelManager installs (or clears, when nil) the model-manager overlay state.
func (c *pluginSettingsController) SetModelManager(state *modelManagerState) {
	c.modelManager = state
}

// ReleaseWindowMemory drops catalogs and interaction state owned only by Settings.
func (c *pluginSettingsController) ReleaseWindowMemory() {
	c.closeSettingPage()
	c.memoryRevision++
	c.dynamicRevision++
	c.resolvingDynamic = ""
	c.plugins = nil
	c.installedCatalog.stopPreload()
	c.storeCatalog.stopPreload()
	c.installedCatalog = pluginCatalogCache{}
	c.storeCatalog = pluginCatalogCache{}
	c.pluginsLoading = false
	c.pluginsLoaded = false
	c.pluginsError = ""
	c.pluginSelected = -1
	c.pluginSearchEditor = nil
	c.pluginSearchFocused = false
	c.pluginFilters = pluginFilterState{}
	c.pluginFilterOpen = false
	c.pluginDetailTab = "settings"
	c.pluginForm = nil
	c.pluginOperationError = ""
	c.installGuideID = ""
	c.pluginUninstallArmed = ""
}

// ReloadPlugins fetches either the store or installed catalog from the shared core service.
// store selects which catalog is loaded.
// preferredID, when non-empty, selects which plugin becomes Selected after the load;
// when empty and the current selection is valid, the previously selected plugin's ID
// is retained. On success PluginsLoaded becomes true and PluginsError is cleared; on
// failure PluginsLoaded becomes false and PluginsError records the message.
func (c *pluginSettingsController) ReloadPlugins(ctx context.Context, service contract.PluginCatalogSettingsServices, sessionID string, store bool, preferredID string) error {
	var revision uint64
	var load bool
	if !c.deps.OnUI("start loading plugin catalog", func() {
		if c.settings != nil && !c.settings.open && c.pluginForm == nil {
			return
		}
		load = true
		revision = c.memoryRevision
		cache := c.catalogCache(store)
		if cache.cancelPreload != nil {
			c.invalidateCachedPlugins(store)
		}
		if c.settings != nil && c.pluginsStore != store {
			return
		}
		c.pluginsLoading = true
		c.pluginsError = ""
		c.deps.Invalidate()
	}) || !load {
		return nil
	}

	plugins, err := loadPluginSettingsPlugins(ctx, service, sessionID, store)
	if err != nil {
		c.finishPluginLoadError(err, revision, store)
		return err
	}

	c.deps.OnUI("apply plugin catalog", func() {
		if revision != c.memoryRevision {
			return
		}
		if c.settings != nil && store != c.pluginsStore {
			c.cachePlugins(store, plugins)
			return
		}
		if preferredID == "" && c.pluginSelected >= 0 && c.pluginSelected < len(c.plugins) {
			preferredID = c.plugins[c.pluginSelected].ID
		}
		c.plugins = plugins
		c.clearMissingSourceFilter()
		c.cachePlugins(store, plugins)
		c.pluginsLoading = false
		c.pluginsLoaded = true
		c.pluginsError = ""
		c.pluginOperationError = ""
		if c.pluginSearchEditor == nil {
			c.pluginSearchEditor = woxui.NewTextEditor("")
		}
		if c.pluginDetailTab == "" {
			c.pluginDetailTab = "settings"
		}
		selected := 0
		for index, plugin := range plugins {
			if plugin.ID == preferredID {
				selected = index
				break
			}
		}
		if len(plugins) == 0 {
			c.SetSelected(-1)
			c.pluginForm = nil
		} else {
			c.SetSelected(selected)
		}
		c.deps.Invalidate()
	})
	return nil
}

// PreloadPlugins fills one catalog cache without changing the visible plugin page.
func (c *pluginSettingsController) PreloadPlugins(ctx context.Context, service contract.PluginCatalogSettingsServices, sessionID string, store bool) error {
	var revision uint64
	var load bool
	if !c.deps.OnUI("start preloading plugin catalog", func() {
		load = c.settings == nil || c.settings.open
		revision = c.memoryRevision
	}) || !load || ctx.Err() != nil {
		return ctx.Err()
	}
	plugins, err := loadPluginSettingsPlugins(ctx, service, sessionID, store)
	if err != nil {
		return err
	}
	c.deps.OnUI("cache plugin catalog", func() {
		if revision != c.memoryRevision || ctx.Err() != nil {
			return
		}
		c.cachePlugins(store, plugins)
		if !store {
			c.deps.Invalidate()
		}
	})
	return nil
}

// loadPluginSettingsPlugins fetches and sorts one plugin catalog for active and background loads.
func loadPluginSettingsPlugins(ctx context.Context, service contract.PluginCatalogSettingsServices, sessionID string, store bool) ([]pluginSettingsPlugin, error) {
	timeoutCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	catalog := contract.PluginCatalogInstalled
	if store {
		catalog = contract.PluginCatalogStore
	}
	loaded, err := service.Plugins(timeoutCtx, sessionID, catalog)
	if err != nil {
		return nil, err
	}
	plugins, err := pluginSettingsPluginsFromContract(loaded)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(plugins, func(i, j int) bool {
		return pluginCatalogLess(plugins[i], plugins[j], store)
	})
	return plugins, nil
}

// pluginSettingsPluginsFromContract adapts canonical plugin metadata to launcher-owned form models.
func pluginSettingsPluginsFromContract(items []contract.PluginCatalogItem) ([]pluginSettingsPlugin, error) {
	plugins := make([]pluginSettingsPlugin, len(items))
	for index, item := range items {
		definitionPayload, err := json.Marshal(item.SettingDefinitions)
		if err != nil {
			return nil, fmt.Errorf("encode plugin setting definitions: %w", err)
		}
		var definitions []formDefinition
		if err := json.Unmarshal(definitionPayload, &definitions); err != nil {
			return nil, fmt.Errorf("decode plugin setting definitions: %w", err)
		}

		commands := make([]pluginCommand, len(item.Commands))
		for commandIndex, command := range item.Commands {
			commands[commandIndex] = pluginCommand{Command: command.Command, Description: string(command.Description)}
		}
		features := make([]pluginFeature, len(item.Features))
		for featureIndex, feature := range item.Features {
			params := make(map[string]any, len(feature.Params))
			for key, value := range feature.Params {
				params[key] = value
			}
			features[featureIndex] = pluginFeature{Name: feature.Name, Params: params}
		}
		glances := make([]pluginGlance, len(item.Glances))
		for glanceIndex, glance := range item.Glances {
			glances[glanceIndex] = pluginGlance{
				ID: glance.Id, Name: string(glance.Name), Description: string(glance.Description), Icon: glance.Icon, RefreshIntervalMs: glance.RefreshIntervalMs,
			}
		}
		var triggerMetadata map[string]pluginTriggerKeywordMeta
		if len(item.TriggerKeywordMetadata) > 0 {
			triggerMetadata = make(map[string]pluginTriggerKeywordMeta, len(item.TriggerKeywordMetadata))
			for keyword, display := range item.TriggerKeywordMetadata {
				triggerMetadata[keyword] = pluginTriggerKeywordMeta{
					Icon:        woxImage{ImageType: display.Icon.ImageType, ImageData: display.Icon.ImageData},
					Description: display.Description,
				}
			}
		}
		var source plugin.CompatibilitySource
		if item.IsInstalled && !item.IsSystem {
			source = plugin.CompatibilitySourceForRuntime(item.Runtime)
		}
		plugins[index] = pluginSettingsPlugin{
			source: source,
			ID:     item.ID, Name: item.Name, NameEn: item.NameEn, Description: item.Description, DescriptionEn: item.DescriptionEn,
			Author: item.Author, Website: item.Website, Version: item.Version,
			Runtime: item.Runtime, Entry: item.Entry, PluginDirectory: item.PluginDirectory, Store: item.Store, StarCount: item.StarCount, DownloadCount: item.DownloadCount, DateUpdated: item.DateUpdated,
			Icon:           woxImage{ImageType: item.Icon.ImageType, ImageData: item.Icon.ImageData},
			ScreenshotURLs: append([]string(nil), item.ScreenshotURLs...), TriggerKeywords: append([]string(nil), item.TriggerKeywords...), RuntimeTriggerKeywords: append([]string(nil), item.RuntimeTriggerKeywords...),
			TriggerKeywordMetadata: triggerMetadata,
			Commands:               commands, SupportedOS: append([]string(nil), item.SupportedOS...), Features: features, Permissions: item.Permissions,
			GrantedNetworkHosts:         append([]string(nil), item.GrantedNetworkHosts...),
			GrantedFilesystemPaths:      append([]string(nil), item.GrantedFilesystemPaths...),
			GrantedFilesystemWritePaths: append([]string(nil), item.GrantedFilesystemWritePaths...),
			AuthorizedDirectories:       append([]string(nil), item.AuthorizedDirectories...),
			Glances:                     glances,
			Widgets:                     slices.Clone(item.Widgets),
			IsSystem:                    item.IsSystem, IsInstalled: item.IsInstalled, IsDisable: item.IsDisable, IsUpgradable: item.IsUpgradable,
			SettingDefinitions: definitions,
			Process:            item.Process, HasDynamicSettings: item.HasDynamicSettings,
			HasNativeSettings: item.HasNativeSettings,
			Setting: pluginSettingsData{
				Disabled: item.Setting.Disabled, TriggerKeywords: append([]string(nil), item.Setting.TriggerKeywords...), Settings: cloneStringMap(item.Setting.Settings),
			},
		}
	}
	return plugins, nil
}

// finishPluginLoadError records a failed catalog load unless Settings memory was
// released while the request was in flight.
func (c *pluginSettingsController) finishPluginLoadError(err error, revision uint64, store bool) {
	c.deps.OnUI("apply plugin catalog error", func() {
		if revision != c.memoryRevision || (c.settings != nil && store != c.pluginsStore) {
			return
		}
		c.pluginsLoading = false
		c.pluginsLoaded = false
		c.pluginsError = err.Error()
		c.deps.Invalidate()
	})
}

// Snapshot returns a copy of the Plugin tab state for the view layer. Form is
// deep-copied via snapshotPluginSettingsFormLocked so the snapshot is safe to
// read outside the lock; all other fields are value types or copied slices.
func (c *pluginSettingsController) Snapshot() pluginSettingsSnapshot {
	var pluginSearch woxui.TextEditingState
	if c.pluginSearchEditor != nil {
		pluginSearch = c.pluginSearchEditor.State()
	}
	return pluginSettingsSnapshot{
		Plugins:              append([]pluginSettingsPlugin(nil), c.plugins...),
		InstalledPlugins:     append([]pluginSettingsPlugin(nil), c.installedCatalog.plugins...),
		InstalledLoaded:      c.installedCatalog.loaded,
		PluginsLoading:       c.pluginsLoading,
		PluginsLoaded:        c.pluginsLoaded,
		PluginsError:         c.pluginsError,
		PluginSelected:       c.pluginSelected,
		PluginSearch:         pluginSearch,
		PluginSearchFocused:  c.pluginSearchFocused,
		PluginFilters:        c.pluginFilters,
		PluginFilterOpen:     c.pluginFilterOpen,
		PluginDetailTab:      c.pluginDetailTab,
		PluginForm:           snapshotPluginSettingsFormLocked(c.pluginForm),
		PluginsStore:         c.pluginsStore,
		PluginOperation:      c.pluginOperation,
		PluginOperationError: c.pluginOperationError,
		InstallGuideID:       c.installGuideID,
		PluginUninstallArmed: c.pluginUninstallArmed,
		PluginSettingAction:  c.settingAction,
		ModelManager:         snapshotModelManagerLocked(c.modelManager),
	}
}
