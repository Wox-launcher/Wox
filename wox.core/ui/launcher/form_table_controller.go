package launcher

import (
	"context"

	"wox/common"
	"wox/ui/contract"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// formTableServices is the Core surface used by table row helpers.
type formTableServices interface {
	FetchWebsiteIcon(ctx context.Context, sessionID string, websiteURL string) (common.WoxImage, error)
	IndexedApps(ctx context.Context, sessionID string, pattern string) ([]contract.HotkeyApp, error)
	CloneAISkills(ctx context.Context, sessionID string, sourceURL string) ([]contract.AISkill, error)
}

// formTableController owns the shared table editor overlay used by Settings pages,
// plugin settings, action forms and requirement forms. Editors opened from a Settings
// form live in settingsEditor and render in the Settings window; all others live in
// launcherEditor. The Settings editor wins when both exist because it stays modal while
// the launcher is used. Which form currently owns a table is decided by App through
// targetCurrent and targetUsesSettings.
//
// Some tables carry feature-specific row editors (window-manager groups, AI providers,
// MCP servers, skills, plugin trigger keywords). Those features stay with their owners and
// are reached through the callbacks below.
type formTableCellKey struct {
	row int
	col string
}

type formTableDecodeCacheEntry struct {
	raw       string
	rows      []map[string]any
	err       error
	imageKeys map[formTableCellKey]string
}

func (e *formTableDecodeCacheEntry) imageKeyFor(rowIndex int, columnKey string, icon woxImage) string {
	if e == nil || rowIndex < 0 {
		return imageKey(icon)
	}
	cellKey := formTableCellKey{row: rowIndex, col: columnKey}
	if cached, ok := e.imageKeys[cellKey]; ok {
		return cached
	}
	if e.imageKeys == nil {
		e.imageKeys = make(map[formTableCellKey]string)
	}
	computed := imageKey(icon)
	e.imageKeys[cellKey] = computed
	return computed
}

const formTableDecodeCacheLimit = 16

type formTableController struct {
	settingsEditor *formTableEditorState
	launcherEditor *formTableEditorState
	emoji          formTableEmojiCatalog
	decodedRows    []*formTableDecodeCacheEntry

	services     formTableServices
	sessionID    string
	lifecycleCtx context.Context
	runOnUI      func(string, func()) error
	language     *languageCatalog
	launcher     func() *woxui.Window
	launcherHost func() *woxwidget.Host
	settings     *settingsWindowController

	aiSettings     func() *aiSettingsController
	pluginSettings func() *pluginSettingsController
	hotkeySettings func() *hotkeySettingsController

	imageForTint           func(woxImage, *woxui.Color, int) *woxui.Image
	imageForSurface        func(woxImage, int, woxui.Color) *woxui.Image
	imageForSurfaceWithKey func(woxImage, string, int, woxui.Color) *woxui.Image
	buildAIModelField      func(formFieldsSnapshot, formFieldCallbacks, woxcomponent.ControlTheme, int, formDefinition, float32, float32) woxwidget.Widget
	usePinYin              func() bool

	targetCurrent      func(*formFieldsState) bool
	targetUsesSettings func(*formFieldsState) bool
	settingsOwned      func(*formFieldsState) bool
	updateSettingsText func(bool)
	updateLauncherText func(bool)
	runQueryTest       func(plainQuery)

	// Settings page capabilities.
	saveSettingsTable       func(state *formTableEditorState, key, value, previousValue string)
	setSettingChoiceTooltip func(inside bool, text string, anchor woxui.Rect)
	setSettingsDemoHover    func(kind string, inside bool, anchor woxui.Rect)
	selectSettingTab        func(tab string)
	openQueryHotkeys        func()
	openAboutLink           func(target string)

	// Hotkey recording inside row editors.
	stopHotkeyRecording                  func()
	stopHotkeyRecordingForDifferentField func(target *formFieldsState, index int)
	commitHotkeyRecordingValue           func()
	hotkeyRecordingBlocksSave            func(target *formFieldsState, allowChecking bool) bool
	recordFormTableRowHotkey             func(index int)
	hotkeyRecordingFieldStatus           func(idPrefix string, index int) hotkeyRecordingPresentation
	loadHotkeyAppCandidates              func()

	// Plugin settings tables.
	selectedPluginID                     func() string
	submitPluginSettings                 func()
	validatePluginTriggerKeywordTableRow func(state *formTableEditorState) string
	openAICommandTemplatePicker          func(fieldIndex int)

	// AI settings tables.
	openAISettingsTable func(index int)
	loadAIModels        func()

	// Window-manager group rows use their own editor inside the table overlay.
	beginWindowManagerGroupEdit       func(rowIndex int, rowEditorOnly bool) bool
	buildWindowManagerGroupEditor     func(snapshot *windowGroupEditorSnapshot, palette woxcomponent.ControlTheme, width, height, imageScale float32) woxwidget.Widget
	cancelWindowManagerGroupEdit      func()
	cancelWindowManagerGroupUrlEditor func()
	closeWindowManagerGroupAppPicker  func()
}

// bindFormTables supplies the editor's host windows, App-owned target checks and the
// feature hooks used by specialised tables.
func (a *App) bindFormTables() {
	c := &a.formTables
	c.services = a.services
	c.sessionID = a.sessionID
	c.lifecycleCtx = a.lifecycleCtx
	c.emoji.lifecycleCtx = a.lifecycleCtx
	c.runOnUI = a.runOnUI
	c.language = &a.language
	c.launcher = func() *woxui.Window { return a.window }
	c.launcherHost = func() *woxwidget.Host { return a.host }
	c.settings = &a.settingsWindow

	c.aiSettings = func() *aiSettingsController { return a.aiSettings }
	c.pluginSettings = func() *pluginSettingsController { return a.pluginSettings }
	c.hotkeySettings = func() *hotkeySettingsController { return a.hotkeySettings }

	c.imageForTint = a.imageForTint
	c.buildAIModelField = a.buildFormAIModelField
	c.imageForSurface = a.imageForSurface
	c.imageForSurfaceWithKey = a.imageForSurfaceWithKey
	c.usePinYin = a.usePinYin

	c.targetCurrent = a.formTableTargetCurrentLocked
	c.targetUsesSettings = a.formTableTargetUsesSettingsLocked
	c.settingsOwned = a.settingsOwnedTableTarget
	c.updateSettingsText = a.updateSettingsTextInput
	c.updateLauncherText = a.updateFormTextInput
	c.runQueryTest = a.runLauncherQueryTest

	c.saveSettingsTable = a.saveSettingsTable
	c.setSettingChoiceTooltip = a.settingsWindow.setSettingChoiceTooltip
	c.setSettingsDemoHover = a.setSettingsDemoHover
	c.selectSettingTab = a.selectSettingTab
	c.openQueryHotkeys = func() {
		a.settingsSearch.activateSettingsSearchResult(settingsSearchResult{kind: settingsSearchSetting, tab: "hotkey", settingKey: "QueryHotkeys"})
	}
	c.openAboutLink = a.openAboutLink

	c.stopHotkeyRecording = a.hotkeyRecording.stopHotkeyRecording
	c.stopHotkeyRecordingForDifferentField = a.hotkeyRecording.stopHotkeyRecordingForDifferentField
	c.commitHotkeyRecordingValue = a.hotkeyRecording.commitHotkeyRecordingValue
	c.hotkeyRecordingBlocksSave = a.hotkeyRecording.hotkeyRecordingBlocksSave
	c.recordFormTableRowHotkey = a.hotkeyRecording.recordFormTableRowHotkey
	c.hotkeyRecordingFieldStatus = a.hotkeyRecording.hotkeyRecordingFieldStatus
	c.loadHotkeyAppCandidates = func() { a.hotkeySettings.loadHotkeyAppCandidates() }

	c.selectedPluginID = a.selectedPluginID
	c.submitPluginSettings = func() { a.pluginSettings.submitPluginSettings() }
	c.validatePluginTriggerKeywordTableRow = func(state *formTableEditorState) string {
		return a.pluginSettings.validatePluginTriggerKeywordTableRow(state)
	}
	c.openAICommandTemplatePicker = a.openAICommandTemplatePicker

	c.openAISettingsTable = func(index int) { a.aiSettings.openAISettingsTable(index) }
	c.loadAIModels = a.loadAIModels

	c.beginWindowManagerGroupEdit = a.windowGroups.beginWindowManagerGroupEdit
	c.buildWindowManagerGroupEditor = a.windowGroups.buildWindowManagerGroupEditor
	c.cancelWindowManagerGroupEdit = a.windowGroups.cancelWindowManagerGroupEdit
	c.cancelWindowManagerGroupUrlEditor = a.windowGroups.cancelWindowManagerGroupUrlEditor
	c.closeWindowManagerGroupAppPicker = a.windowGroups.closeWindowManagerGroupAppPicker
}

// activeFormTableEditor returns the Settings editor first because its modal state
// remains independent when the launcher is activated.
func (c *formTableController) activeFormTableEditor() *formTableEditorState {
	if c.settingsEditor != nil {
		return c.settingsEditor
	}
	return c.launcherEditor
}

func (c *formTableController) formTableUsesSettingsWindow() bool {
	return c.settingsEditor != nil
}

func (c *formTableController) formTableNativeWindow() *woxui.Window {
	if c.formTableUsesSettingsWindow() {
		return c.settings.settingsNativeWindow()
	}
	return c.launcher()
}

// formTableHost is the widget host of the window presenting the active editor.
func (c *formTableController) formTableHost() *woxwidget.Host {
	if c.formTableUsesSettingsWindow() {
		return c.settings.host
	}
	return c.launcherHost()
}

func (c *formTableController) invalidateFormTableWindow() {
	if window := c.formTableNativeWindow(); window != nil {
		_ = window.Invalidate()
	}
}

func (c *formTableController) updateFormTableTextInput(enabled bool) {
	if c.formTableUsesSettingsWindow() {
		c.updateSettingsText(enabled)
		return
	}
	c.updateLauncherText(enabled)
}

// Flush inline settings even when the window closes before the field loses focus.
func (c *formTableController) discardSettingsEditor() {
	c.settingsEditor.commitIfAutomatic()
	c.settingsEditor = nil
}

// discardLauncherEditor drops a launcher-hosted editor when Settings takes over.
func (c *formTableController) discardLauncherEditor() {
	c.launcherEditor = nil
}

// cachedFormTableEntry caches decoded JSON rows and derived image keys for the UI
// thread so repeated frames skip re-parsing and re-hashing. Callers must treat
// returned slices and row maps as read-only.
func (c *formTableController) cachedFormTableEntry(raw string) *formTableDecodeCacheEntry {
	for i, entry := range c.decodedRows {
		if entry.raw != raw {
			continue
		}
		if i > 0 {
			copy(c.decodedRows[1:i+1], c.decodedRows[:i])
			c.decodedRows[0] = entry
		}
		return entry
	}
	rows, err := decodeFormTableRows(raw)
	entry := &formTableDecodeCacheEntry{raw: raw, rows: rows, err: err}
	if len(c.decodedRows) >= formTableDecodeCacheLimit {
		copy(c.decodedRows[1:], c.decodedRows[:formTableDecodeCacheLimit-1])
		c.decodedRows[0] = entry
	} else {
		c.decodedRows = append([]*formTableDecodeCacheEntry{entry}, c.decodedRows...)
	}
	return entry
}

// cachedFormTableRows caches decoded JSON rows for the UI thread so repeated
// frames skip full re-parsing. Callers must treat returned slices and row maps
// as read-only.
func (c *formTableController) cachedFormTableRows(raw string) ([]map[string]any, error) {
	entry := c.cachedFormTableEntry(raw)
	return entry.rows, entry.err
}
