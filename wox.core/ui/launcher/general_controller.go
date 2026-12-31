package launcher

import (
	"context"
	"sync"
	"sync/atomic"

	woxui "wox/ui/runtime"
	"wox/util/autostart"
	"wox/util/clipboard"
	"wox/util/screen"
	"wox/util/shell"
)

// generalSettingsSnapshot is the immutable General tab state consumed by the view layer.
// It owns the full settingsData struct (general, appearance, network, data, cloud domains)
// plus the shared built-in editor session and the language choice list. Other domain
// controllers keep their own narrow mirrors (e.g. networkSettingsController.proxyEnabled)
// and read their slice via ApplyData calls driven by App.reloadSettings.
type generalSettingsSnapshot struct {
	DeveloperTokenVisible         bool
	DeveloperTokenRotationPending bool
	DeveloperFeedback             string
	EditKey                       string
	Editing                       woxui.TextEditingState
	ChoicePicker                  *settingChoicePickerSnapshot
	ShowDisplayPicker             *showDisplayPickerSnapshot
	ShowDisplays                  []screen.Display
	ShowDisplaysLoaded            bool
	Languages                     []settingChoice
	Data                          settingsData
	Form                          *formFieldsSnapshot
	FormFocused                   bool
}

// generalSettingsController owns the General tab state and the single shared built-in
// settings editor session. The shared editor is owned here (not on App) so every
// settings domain can claim it via BeginEdit while mutual exclusion is enforced by
// sharedEditState. The full settingsData struct lives on this controller; other
// controllers that need their slice read it through ApplyData called from
// App.reloadSettings.
//
// It also drives the built-in setting rows shown on the General, Appearance, Hotkey,
// Runtime, Debug, Updates and Privacy pages: row selection and activation, inline text
// editing, the shared choice picker, row rendering and starting a save. Persisting a
// saved value and reacting to it across features stays with App's saveSetting callback.
type generalSettingsController struct {
	// Readers can start concurrently. Only the UI thread publishes snapshots.
	reloadRevision    atomic.Uint64
	appliedRevision   uint64
	autostartRevision uint64

	developerTokenVisible         bool
	developerTokenRotationPending bool
	developerFeedback             string

	deps   CommonDeps
	shared *sharedEditState

	services       generalSettingServices
	sessionID      string
	lifecycleCtx   context.Context
	runOnUI        func(string, func()) error
	language       *languageCatalog
	settings       *settingsWindowController
	languagePicker *languagePickerController

	settingsSearch        func() *settingsSearchController
	hotkeySettings        func() *hotkeySettingsController
	settingsSnapshot      func() settingsSnapshot
	updateSettingsText    func(active bool)
	imageForTint          func(woxImage, *woxui.Color, int) *woxui.Image
	imageForSurface       func(woxImage, int, woxui.Color) *woxui.Image
	reloadUsageStats      func(period string)
	openDefaultApps       func()
	pendingManager        *shell.FileManager
	openShowDisplayPicker func()
	// saveSetting persists one built-in value and applies its cross-feature effects.
	saveSetting func(item settingItem, choice settingChoice)
	// Background query, glance, and cloud work read the immutable settings snapshot.
	dataMu    sync.RWMutex
	data      settingsData
	languages []settingChoice

	// Query Aliases and Tray Queries live on General, not Hotkey.
	form        *formFieldsState
	formFocused bool

	// Show-display cache and picker are touched only on the UI thread.
	showDisplayPicker   *showDisplayPickerState
	showDisplays        []screen.Display
	showDisplaysLoaded  bool
	showDisplaysLoading bool
	showDisplaysError   string
}

func newGeneralSettingsController(deps CommonDeps, shared *sharedEditState) *generalSettingsController {
	return &generalSettingsController{
		deps:   deps,
		shared: shared,
		data:   settingsData{PreviewToggleHotkey: primaryHotkey("p")},
	}
}

// These requests do not require reloading the full settings snapshot.
type generalSettingServices interface {
	UpdateGeneralSetting(ctx context.Context, sessionID string, key string, value string) error
	AutostartStatus(ctx context.Context, sessionID string) (autostart.Status, error)
}

// Keep the token out of settings snapshots, including while the eye is held.
func (c *generalSettingsController) developerToken() string {
	provider, ok := c.services.(interface{ DeveloperAPIToken() string })
	if !ok {
		return ""
	}
	return provider.DeveloperAPIToken()
}

// Always allow a release, including during an in-flight settings change.
func (c *generalSettingsController) showDeveloperToken(held bool) {
	if held == c.developerTokenVisible || held && c.settings.saving {
		return
	}
	c.developerTokenVisible = held
	c.settings.invalidateSettingsWindow()
}

// Copying uses the private clipboard path without revealing the token in the UI.
func (c *generalSettingsController) copyDeveloperToken() {
	if c.settings.saving {
		return
	}
	if token := c.developerToken(); token != "" && clipboard.WritePrivateText(token) == nil {
		c.developerFeedback = "ui_dev_copied"
		c.settings.invalidateSettingsWindow()
	}
}

func (c *generalSettingsController) resetDeveloperTokenState() {
	c.developerTokenVisible = false
	c.developerTokenRotationPending = false
	c.developerFeedback = ""
}

// Mask the current token while the confirmation dialog is open.
func (c *generalSettingsController) requestDeveloperTokenRotation() {
	if c.settings.saving || c.developerTokenRotationPending {
		return
	}
	c.developerTokenVisible = false
	c.developerTokenRotationPending = true
	c.settings.invalidateSettingsWindow()
}

// Consume the prompt before starting the save so a repeated activation cannot rotate twice.
func (c *generalSettingsController) finishDeveloperTokenRotation(confirmed bool) {
	if !c.developerTokenRotationPending {
		return
	}
	c.developerTokenRotationPending = false
	data := c.Data()
	if confirmed && !c.settings.saving && data.DeveloperAPIEnabled && data.DeveloperAPIActive && !data.EnablePrivacyMode {
		c.developerFeedback = ""
		c.startGeneralSettingSave("rotate developer token", settingItem{key: "DeveloperAPIRotate"}, settingChoice{})
	}
	c.settings.invalidateSettingsWindow()
}

// bindGeneralSettings wires the built-in setting rows to the Settings window and App's save pipeline.
func (a *App) bindGeneralSettings() {
	c := a.generalSettings
	if c == nil {
		return
	}
	c.services = a.services
	c.sessionID = a.sessionID
	c.lifecycleCtx = a.lifecycleCtx
	c.runOnUI = a.runOnUI
	c.language = &a.language
	c.settings = &a.settingsWindow
	c.settingsSearch = func() *settingsSearchController { return a.settingsSearch }
	c.hotkeySettings = func() *hotkeySettingsController { return a.hotkeySettings }
	c.settingsSnapshot = a.settingsSnapshot
	c.updateSettingsText = a.updateSettingsTextInput
	c.imageForTint = a.imageForTint
	c.imageForSurface = a.imageForSurface
	c.reloadUsageStats = a.reloadUsageStats
	c.openDefaultApps = a.openDefaultApps
	c.openShowDisplayPicker = a.openShowDisplayPicker
	c.saveSetting = a.saveSetting
	a.bindLanguagePicker()
}

func (c *generalSettingsController) ApplyData(data settingsData) {
	c.applyReload(data, c.reloadRevision.Add(1))
}

// A focus refresh may finish while an older full reload is still fetching
// languages. Only the login item needs to survive that older snapshot.
func (c *generalSettingsController) applyReload(data settingsData, revision uint64) {
	c.dataMu.Lock()
	if revision < c.autostartRevision {
		data.Autostart = c.data.Autostart
		data.AutostartFailed = c.data.AutostartFailed
	} else {
		c.autostartRevision = revision
	}
	c.data = data
	c.dataMu.Unlock()
}

// Data returns a copy of the full settingsData. Cross-domain readers (query, glance,
// theme, data, cloud, ai) use this to read their slice without owning the struct.
func (c *generalSettingsController) Data() settingsData {
	c.dataMu.RLock()
	defer c.dataMu.RUnlock()
	return c.data
}

// SetLanguages replaces the language choice list. Called by App.reloadSettings after
// it fetches the available languages from core.
func (c *generalSettingsController) SetLanguages(languages []settingChoice) {
	c.languages = append([]settingChoice(nil), languages...)
}

// Languages returns a copy of the language choice list.
func (c *generalSettingsController) Languages() []settingChoice {
	return append([]settingChoice(nil), c.languages...)
}

// SetForm installs the General query-tables form. Passing nil clears it.
func (c *generalSettingsController) SetForm(form *formFieldsState) {
	c.form = form
	if form == nil {
		c.formFocused = false
	}
}

// Form returns the live General query-tables form pointer.
func (c *generalSettingsController) Form() *formFieldsState {
	return c.form
}

// FormFocused reports whether the General query tables currently hold focus.
func (c *generalSettingsController) FormFocused() bool {
	return c.formFocused
}

// SetFormFocused records whether the General query tables hold focus.
func (c *generalSettingsController) SetFormFocused(focused bool) {
	c.formFocused = focused
}

// BeginEdit claims the shared built-in editor for one owner/key. Returns whether the
// claim succeeded. Only one settings domain edits at a time; the shared mutex enforces
// mutual exclusion across controllers.
func (c *generalSettingsController) BeginEdit(owner, key string) bool {
	return c.shared.Begin(owner, key)
}

// EndEdit releases the shared editor back to idle.
func (c *generalSettingsController) EndEdit() {
	c.languagePicker.dismiss(settingsLanguagePicker)
	c.shared.End()
}

// EditState returns a snapshot of the current shared edit session. When idle the
// returned editKey is empty and the editor state is zero-valued.
func (c *generalSettingsController) EditState() (string, woxui.TextEditingState, *settingChoicePickerSnapshot) {
	return c.shared.State()
}

// EditKey returns the currently editing key, or "" when idle. Convenience for readers
// that only need the key (e.g. focus checks in the settings adapter).
func (c *generalSettingsController) EditKey() string {
	return c.shared.editKey
}

// Editor returns the shared text editor. The editor is always non-nil (allocated in
// newSharedEditState), so callers can safely read its state even when idle.
func (c *generalSettingsController) Editor() *woxui.TextEditor {
	return c.shared.editor
}

// SetChoicePicker stores the active choice picker state inside the shared edit session.
// Passing nil clears an open picker. The choice picker lives on the shared state so
// EndEdit naturally clears it when the session ends.
func (c *generalSettingsController) SetChoicePicker(state *settingChoicePickerState) {
	if state == nil || state.item.key != "LangCode" {
		c.languagePicker.dismiss(settingsLanguagePicker)
	}
	c.shared.choicePicker = state
	if state == nil && c.shared.editor != nil {
		c.shared.editor.SetText("", false)
	}
}

// ChoicePicker returns the active choice picker state, or nil when none is open.
func (c *generalSettingsController) ChoicePicker() *settingChoicePickerState {
	return c.shared.choicePicker
}

// SetEditText forwards a new text value to the shared editor when the active key
// matches. Used by setBuiltInSettingEditValue and browseBuiltInSettingFile to keep
// the shared editor in sync without exposing the shared state directly.
func (c *generalSettingsController) SetEditText(key, value string) {
	if c.shared.editKey == key && c.shared.editor != nil {
		c.shared.editor.SetText(value, false)
	}
}

// StartEdit claims the editor for the general owner and seeds the editor with the
// given value. Returns whether the claim succeeded. When caret >= 0 the caret is
// moved to that offset after seeding.
func (c *generalSettingsController) StartEdit(key, value string, caret int) bool {
	if c.shared.owner != "" && c.shared.owner != "general" {
		return false
	}
	c.shared.owner = "general"
	c.shared.editKey = key
	if c.shared.editor != nil {
		c.shared.editor.SetText(value, false)
		if caret >= 0 {
			c.shared.editor.SetCaret(caret)
		}
	}
	c.languagePicker.dismiss(settingsLanguagePicker)
	c.shared.choicePicker = nil
	return true
}

// Update runs fn under the controller's lock so callers can mutate specific fields
// of the owned settingsData. Cross-domain writers (hotkey recording, AI raw apply,
// theme apply, hotkey settings raw apply) use this to patch their slice without
// taking ownership of the whole struct.
func (c *generalSettingsController) Update(fn func(data *settingsData)) {
	c.dataMu.Lock()
	defer c.dataMu.Unlock()
	fn(&c.data)
}

// Snapshot returns a copy of the general tab state for the view layer.
func (c *generalSettingsController) Snapshot() generalSettingsSnapshot {
	c.dataMu.RLock()
	data := c.data
	languages := append([]settingChoice(nil), c.languages...)
	c.dataMu.RUnlock()
	editKey, editing, choicePicker := c.shared.State()
	var form *formFieldsSnapshot
	if c.form != nil {
		snap := snapshotFormFieldsLocked(c.form)
		form = &snap
	}
	displays := append([]screen.Display(nil), c.showDisplays...)
	var picker *showDisplayPickerSnapshot
	if c.showDisplayPicker != nil {
		copy := showDisplayPickerSnapshot{
			Loading: c.showDisplayPicker.loading, Error: c.showDisplayPicker.error,
			Displays: append([]screen.Display(nil), c.showDisplayPicker.displays...),
		}
		picker = &copy
	}
	return generalSettingsSnapshot{
		DeveloperTokenVisible:         c.developerTokenVisible,
		DeveloperTokenRotationPending: c.developerTokenRotationPending,
		DeveloperFeedback:             c.developerFeedback,
		EditKey:                       editKey,
		Editing:                       editing,
		ChoicePicker:                  choicePicker,
		ShowDisplayPicker:             picker,
		ShowDisplays:                  displays,
		ShowDisplaysLoaded:            c.showDisplaysLoaded,
		Languages:                     languages,
		Data:                          data,
		Form:                          form,
		FormFocused:                   c.formFocused,
	}
}
