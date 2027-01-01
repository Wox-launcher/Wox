package plugin

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"wox/common"
	"wox/i18n"
	"wox/setting"
	"wox/setting/definition"
	"wox/util"
)

type Instance struct {
	RuntimeCallbacks
	callbacksMu             sync.RWMutex
	process                 *processLifecycle
	toastEpoch              atomic.Uint64
	toolbarEpoch            atomic.Uint64
	triggerMetadataRevision atomic.Uint64
	imageMu                 sync.RWMutex
	imageCacheClosed        bool

	networkGrantsMu     sync.Mutex
	networkGrantsLoaded bool
	networkGrants       []string
	networkGrantsStore  *setting.WoxSettingStore

	fsGrantsMu          sync.Mutex
	fsGrantsLoaded      bool
	fsGrants            []string
	fsWriteGrantsLoaded bool
	fsWriteGrants       []FilesystemWriteGrant
	fsGrantsStore       *setting.WoxSettingStore

	Plugin                 Plugin                 // plugin implementation
	API                    API                    // APIs exposed to plugin
	Metadata               Metadata               // metadata parsed from plugin.json
	IsSystemPlugin         bool                   // is system plugin, see `plugin.md` for more detail
	RuntimeLoaded          bool                   // host runtime has loaded this plugin
	Initialized            bool                   // plugin Init has run and runtime callbacks may be registered
	PluginDirectory        string                 // absolute path to plugin directory
	Host                   Host                   // plugin host to run this plugin
	Setting                *setting.PluginSetting // setting for this plugin
	RuntimeQueryCommands   []MetadataCommand      // query commands registered at runtime
	runtimeQueryCommandsMu sync.RWMutex

	runtimeTriggerKeywords   []string
	runtimeTriggerOptions    map[string]RegisterTriggerKeywordOption
	runtimeTriggerKeywordsMu sync.RWMutex

	pluginTools   map[string]*pluginToolRegistration
	pluginToolsMu sync.RWMutex
	// Unload closes admission before cancelling and draining active handlers.
	pluginToolsStopping bool
	pluginToolCalls     map[*pluginToolActiveCall]struct{}

	// for measure performance
	LoadStartTimestamp    int64
	LoadFinishedTimestamp int64
	InitStartTimestamp    int64
	InitFinishedTimestamp int64

	// InitError is set when Init finishes unsuccessfully. Waiters distinguish
	// "still initializing" from "init completed with an error" through the current init cycle.
	InitError       error
	initCycle       *pluginInitCycle
	initStateMu     sync.Mutex
	initLifecycleMu sync.Mutex
}

// Closing done publishes this attempt's error, even if a later retry has already begun.
type pluginInitCycle struct {
	done chan struct{}
	err  error
}

// RuntimeCallbacks contains the subscriptions published by a plugin initialization.
type RuntimeCallbacks struct {
	settingPages              *settingPageRegistry
	DynamicSettingCallbacks   []func(ctx context.Context, key string) definition.PluginSettingDefinitionItem // dynamic setting callbacks
	SettingChangeCallbacks    []func(ctx context.Context, key string, value string)
	DeepLinkCallbacks         []func(ctx context.Context, arguments map[string]string)
	UnloadCallbacks           []func(ctx context.Context)
	MRURestoreCallbacks       []func(ctx context.Context, mruData MRUData) (*QueryResult, error) // MRU restore callbacks
	EnterPluginQueryCallbacks []func(ctx context.Context)
	LeavePluginQueryCallbacks []func(ctx context.Context)
	DragOutCallbacks          []func(ctx context.Context, event DragOutEvent)
}

// Callbacks captures the current subscriptions before invoking plugin code outside the lock.
func (i *Instance) Callbacks() RuntimeCallbacks {
	i.callbacksMu.RLock()
	defer i.callbacksMu.RUnlock()
	return i.RuntimeCallbacks
}

func (i *Instance) clearEventSubscriptions() {
	i.callbacksMu.Lock()
	pages := i.settingPages
	i.RuntimeCallbacks = RuntimeCallbacks{}
	i.callbacksMu.Unlock()
	pages.close(nil)
}

// ResetRuntimeSubscriptions lets an embedded host replace its guest's listeners before replaying Init.
func (a *APIImpl) ResetRuntimeSubscriptions(ctx context.Context) {
	GetPluginManager().lifecycle.clearGuestRegistrations(a.pluginInstance)
	a.hotkeyMu.Lock()
	defer a.hotkeyMu.Unlock()
	sub := a.hotkeys
	if sub == nil {
		return
	}
	if sub.managed {
		// The native wake-up binding belongs to the installed plugin, across guest lifetimes.
		sub.mu.Lock()
		sub.runtimeCallback = nil
		sub.mu.Unlock()
		return
	}
	a.stopHotkeysLocked(ctx)
	a.hotkeysStopped = false
}

// Implementation returns a single generation's interface while a managed host may be stopped concurrently.
func (i *Instance) Implementation() Plugin {
	if current := i.implementationSlot(); current != nil {
		return *current
	}
	return nil
}

// implementationSlot identifies the host generation that owns a callback, independent of the plugin's concrete type.
func (i *Instance) implementationSlot() *Plugin {
	if i.process == nil {
		return &i.Plugin
	}
	return i.process.implementation.Load()
}

// setImplementation publishes a new runtime generation while holding the instance lifecycle lock.
func (i *Instance) setImplementation(loaded Plugin) {
	if i.process == nil {
		i.Plugin = loaded
		return
	}
	if loaded == nil {
		i.process.implementation.Store(nil)
		return
	}
	i.process.implementation.Store(&loaded)
}

// beginInitCycle opens a new wait channel so later WaitInit calls block on this
// enable/load attempt instead of observing a previous finished cycle.
func (i *Instance) beginInitCycle() {
	if i == nil {
		return
	}
	// Reopen window admission only when a new plugin initialization starts.
	if api, ok := i.API.(*APIImpl); ok {
		api.windowSuspended.Store(false)
		api.hotkeyMu.Lock()
		api.hotkeysStopped = false
		api.hotkeyMu.Unlock()
	}
	i.pluginToolsMu.Lock()
	i.pluginToolsStopping = false
	i.pluginToolsMu.Unlock()
	i.initStateMu.Lock()
	defer i.initStateMu.Unlock()
	i.Initialized = false
	i.InitError = nil
	i.initCycle = &pluginInitCycle{done: make(chan struct{})}
}

// finishInit publishes the result before waking every waiter for this cycle.
func (i *Instance) finishInit(initialized bool, err error) {
	if i == nil {
		return
	}
	i.initStateMu.Lock()
	defer i.initStateMu.Unlock()
	i.Initialized = initialized
	i.InitError = err
	if i.initCycle == nil {
		return
	}
	select {
	case <-i.initCycle.done:
	default:
		i.initCycle.err = err
		close(i.initCycle.done)
	}
}

func (i *Instance) resetInitState() {
	i.initStateMu.Lock()
	defer i.initStateMu.Unlock()
	i.Initialized = false
	i.InitError = nil
}

func (i *Instance) initStatus() (bool, error) {
	i.initStateMu.Lock()
	defer i.initStateMu.Unlock()
	return i.Initialized, i.InitError
}

// initCycleFinished reports whether the current cycle has notified its waiters.
func (i *Instance) initCycleFinished() bool {
	if i == nil {
		return true
	}
	i.initStateMu.Lock()
	defer i.initStateMu.Unlock()
	if i.initCycle == nil {
		return true
	}
	select {
	case <-i.initCycle.done:
		return true
	default:
		return false
	}
}

// WaitInit blocks until this instance's current init cycle finishes or ctx ends.
func (i *Instance) WaitInit(ctx context.Context) error {
	if i == nil {
		return fmt.Errorf("plugin instance is nil")
	}
	i.initStateMu.Lock()
	cycle := i.initCycle
	i.initStateMu.Unlock()
	if cycle == nil {
		return fmt.Errorf("plugin init has not started")
	}
	select {
	case <-cycle.done:
		return cycle.err
	case <-ctx.Done():
		return fmt.Errorf("timed out waiting for plugin init: %w", ctx.Err())
	}
}

func (i *Instance) translateMetadataText(ctx context.Context, text common.I18nString) string {
	return i.Metadata.translate(ctx, text)
}

func (i *Instance) TranslateMetadataText(ctx context.Context, text common.I18nString) string {
	return i.translateMetadataText(ctx, text)
}

func (i *Instance) GetName(ctx context.Context) string {
	return i.Metadata.GetName(ctx)
}

func (i *Instance) GetDescription(ctx context.Context) string {
	return i.Metadata.GetDescription(ctx)
}

// trigger keywords to trigger this plugin. Maybe user defined or pre-defined in plugin.json
func (i *Instance) GetTriggerKeywords() []string {
	keywords := i.ConfiguredTriggerKeywords()
	if i.process != nil && (!i.backgroundAllowed() || i.process.manualStop.Load()) && slices.Contains(keywords, "*") {
		return slices.DeleteFunc(slices.Clone(keywords), func(keyword string) bool { return keyword == "*" })
	}
	return keywords
}

// StaticTriggerKeywords returns user-configured trigger keywords or manifest defaults.
func (i *Instance) StaticTriggerKeywords() []string {
	keywords := i.Metadata.TriggerKeywords
	if i.Setting != nil && i.Setting.TriggerKeywords != nil {
		userDefinedKeywords := i.Setting.TriggerKeywords.Get()
		if len(userDefinedKeywords) > 0 {
			keywords = userDefinedKeywords
		}
	}
	return slices.Clone(keywords)
}

// RuntimeTriggerKeywords returns a copy of the plugin's runtime-registered trigger keywords.
func (i *Instance) RuntimeTriggerKeywords() []string {
	i.runtimeTriggerKeywordsMu.RLock()
	defer i.runtimeTriggerKeywordsMu.RUnlock()
	return slices.Clone(i.runtimeTriggerKeywords)
}

// RuntimeOnlyTriggerKeywords returns runtime trigger keywords that are not already in StaticTriggerKeywords.
func (i *Instance) RuntimeOnlyTriggerKeywords() []string {
	static := i.StaticTriggerKeywords()
	i.runtimeTriggerKeywordsMu.RLock()
	defer i.runtimeTriggerKeywordsMu.RUnlock()
	if len(i.runtimeTriggerKeywords) == 0 {
		return nil
	}
	var out []string
	for _, keyword := range i.runtimeTriggerKeywords {
		if !slices.Contains(static, keyword) && !slices.Contains(out, keyword) {
			out = append(out, keyword)
		}
	}
	return out
}

// ConfiguredTriggerKeywords preserves denied wildcard entries in the settings editor.
func (i *Instance) ConfiguredTriggerKeywords() []string {
	keywords := i.StaticTriggerKeywords()
	if runtimeOnly := i.RuntimeOnlyTriggerKeywords(); len(runtimeOnly) > 0 {
		keywords = append(keywords, runtimeOnly...)
	}
	return keywords
}

func cloneRegisterTriggerKeywordOption(option RegisterTriggerKeywordOption) RegisterTriggerKeywordOption {
	option.Description = strings.TrimSpace(option.Description)
	if option.Icon != nil && !option.Icon.IsEmpty() {
		iconCopy := *option.Icon
		option.Icon = &iconCopy
	} else {
		option.Icon = nil
	}
	option.QueryHint = option.QueryHint.Clone()
	option.QueryVariables = slices.Clone(option.QueryVariables)
	if option.DebounceMs != nil {
		interval := *option.DebounceMs
		option.DebounceMs = &interval
	}
	return option
}

// runtimeTriggerOptionSnapshot returns ordered cloned registration options matching runtimeTriggerKeywords.
func (i *Instance) runtimeTriggerOptionSnapshot() []RegisterTriggerKeywordOption {
	i.runtimeTriggerKeywordsMu.RLock()
	defer i.runtimeTriggerKeywordsMu.RUnlock()
	return i.runtimeTriggerOptionSnapshotLocked()
}

func (i *Instance) runtimeTriggerOptionSnapshotLocked() []RegisterTriggerKeywordOption {
	if len(i.runtimeTriggerKeywords) == 0 {
		return nil
	}
	snapshot := make([]RegisterTriggerKeywordOption, 0, len(i.runtimeTriggerKeywords))
	for _, keyword := range i.runtimeTriggerKeywords {
		if option, ok := i.runtimeTriggerOptions[keyword]; ok {
			snapshot = append(snapshot, cloneRegisterTriggerKeywordOption(option))
		} else {
			snapshot = append(snapshot, RegisterTriggerKeywordOption{Keyword: keyword})
		}
	}
	return snapshot
}

// persistRuntimeTriggerKeywords stores or clears runtime trigger registrations for managed plugins.
func (i *Instance) persistRuntimeTriggerKeywords(ctx context.Context, snapshot []RegisterTriggerKeywordOption) {
	if i == nil || i.process == nil || i.process.runtimeTriggers == nil {
		return
	}
	var err error
	if len(snapshot) == 0 {
		err = i.process.runtimeTriggers.DeleteLocal()
	} else {
		err = i.process.runtimeTriggers.Set(snapshot)
	}
	if err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("persist runtime trigger keywords for %s failed: %v", i.Metadata.Id, err))
	}
}

// setRuntimeTriggerKeywords replaces runtime registrations without persisting them as user overrides.
func (i *Instance) setRuntimeTriggerKeywords(keywords []string) {
	i.runtimeTriggerKeywordsMu.Lock()
	defer i.runtimeTriggerKeywordsMu.Unlock()
	i.runtimeTriggerKeywords = append([]string(nil), keywords...)
	i.runtimeTriggerOptions = nil
	i.triggerMetadataRevision.Add(1)
}

// unregisterTriggerKeyword leaves metadata and user-configured keywords untouched.
func (i *Instance) unregisterTriggerKeyword(keyword string) {
	i.runtimeTriggerKeywordsMu.Lock()
	defer i.runtimeTriggerKeywordsMu.Unlock()
	i.runtimeTriggerKeywords = slices.DeleteFunc(i.runtimeTriggerKeywords, func(value string) bool { return value == keyword })
	delete(i.runtimeTriggerOptions, keyword)
	i.triggerMetadataRevision.Add(1)
}

// TriggerMetadataRevision returns a monotonic counter bumped whenever runtime trigger metadata changes.
func (i *Instance) TriggerMetadataRevision() uint64 {
	if i == nil {
		return 0
	}
	return i.triggerMetadataRevision.Load()
}

// resolveMetadataIcon parses a metadata icon string and resolves relative paths against this plugin's directory.
func (i *Instance) resolveMetadataIcon(raw string) (common.WoxImage, bool) {
	if strings.TrimSpace(raw) == "" {
		return common.WoxImage{}, false
	}
	image, err := common.ParseWoxImage(raw)
	if err != nil || image.IsEmpty() {
		return common.WoxImage{}, false
	}
	if image.ImageType == common.WoxImageTypeRelativePath {
		image.ImageData = path.Join(i.PluginDirectory, image.ImageData)
		image.ImageType = common.WoxImageTypeAbsolutePath
	}
	return image, true
}

// GetTriggerKeywordDisplay resolves per-trigger icon and description, preferring runtime registrations over static metadata.
func (i *Instance) GetTriggerKeywordDisplay(ctx context.Context, keyword string) TriggerKeywordDisplay {
	if i == nil || keyword == "" || keyword == "*" {
		return TriggerKeywordDisplay{}
	}

	i.runtimeTriggerKeywordsMu.RLock()
	runtimeOpt, hasRuntime := i.runtimeTriggerOptions[keyword]
	i.runtimeTriggerKeywordsMu.RUnlock()

	var display TriggerKeywordDisplay
	if hasRuntime && runtimeOpt.Icon != nil && !runtimeOpt.Icon.IsEmpty() {
		icon := *runtimeOpt.Icon
		if icon.ImageType == common.WoxImageTypeRelativePath {
			icon.ImageData = path.Join(i.PluginDirectory, icon.ImageData)
			icon.ImageType = common.WoxImageTypeAbsolutePath
		}
		display.Icon = icon
	} else if raw, ok := i.Metadata.TriggerIcons[keyword]; ok {
		if icon, valid := i.resolveMetadataIcon(raw); valid {
			display.Icon = icon
		}
	}

	if hasRuntime && strings.TrimSpace(runtimeOpt.Description) != "" {
		display.Description = strings.TrimSpace(i.TranslateMetadataText(ctx, common.I18nString(strings.TrimSpace(runtimeOpt.Description))))
	} else if raw, ok := i.Metadata.TriggerDescriptions[keyword]; ok && strings.TrimSpace(string(raw)) != "" {
		display.Description = strings.TrimSpace(i.TranslateMetadataText(ctx, raw))
	}
	if strings.Contains(display.Description, "{wox:") {
		lang := i18n.GetI18nManager()
		display.Description = strings.ReplaceAll(display.Description, QueryVariableClipboardText, "<"+lang.TranslateWox(ctx, "ui_query_variable_clipboard_text")+">")
		display.Description = strings.ReplaceAll(display.Description, QueryVariableSelectedText, "<"+lang.TranslateWox(ctx, "ui_query_variable_selected_text")+">")
	}

	return display
}

// Runtime registrations replace exact metadata entries, including when the
// registration clears a previous hint. Only explicit triggers inherit the default.
func (i *Instance) triggerQueryHint(keyword string) *common.QueryHint {
	if keyword == "" || keyword == "*" {
		return nil
	}
	i.runtimeTriggerKeywordsMu.RLock()
	option, registered := i.runtimeTriggerOptions[keyword]
	i.runtimeTriggerKeywordsMu.RUnlock()
	hint := i.Metadata.TriggerQueryHints[keyword]
	if registered {
		hint = option.QueryHint
	}
	if hint == nil {
		hint = i.Metadata.DefaultQueryHint
	}
	return hint.Clone()
}

// queryDebounceOverride applies the most specific input policy: command, runtime trigger, metadata trigger.
func (i *Instance) queryDebounceOverride(query Query) (int, bool) {
	if query.Type != QueryTypeInput {
		return 0, false
	}
	if query.Command != "" {
		for _, command := range i.GetQueryCommands() {
			if command.Command == query.Command && command.DebounceMs != nil {
				return *command.DebounceMs, true
			}
		}
	}
	if query.TriggerKeyword == "" {
		return 0, false
	}
	i.runtimeTriggerKeywordsMu.RLock()
	defer i.runtimeTriggerKeywordsMu.RUnlock()
	option := i.runtimeTriggerOptions[query.TriggerKeyword]
	if option.DebounceMs != nil {
		return *option.DebounceMs, true
	}
	interval, exists := i.Metadata.TriggerDebounceMs[query.TriggerKeyword]
	return interval, exists
}

// setRuntimeQueryCommands takes ownership of mutable command data before publishing it to query readers.
func (i *Instance) setRuntimeQueryCommands(commands []MetadataCommand) {
	snapshot := slices.Clone(commands)
	for index := range snapshot {
		snapshot[index].Aliases = slices.Clone(snapshot[index].Aliases)
		snapshot[index].QueryHint = snapshot[index].QueryHint.Clone().PrepareHighlights()
		if snapshot[index].DebounceMs != nil {
			interval := *snapshot[index].DebounceMs
			snapshot[index].DebounceMs = &interval
		}
	}
	i.runtimeQueryCommandsMu.Lock()
	defer i.runtimeQueryCommandsMu.Unlock()
	i.RuntimeQueryCommands = snapshot
}

// PrimaryTriggerKeyword returns the first non-global ("*") trigger keyword.
// Scoped queries must not use GetTriggerKeywords()[0] because "*" often comes first.
func (i *Instance) PrimaryTriggerKeyword() string {
	for _, keyword := range i.GetTriggerKeywords() {
		if keyword != "" && keyword != "*" {
			return keyword
		}
	}
	return ""
}

// query commands to query this plugin. Commands come from plugin metadata and runtime registration only.
func (i *Instance) GetQueryCommands() []MetadataCommand {
	i.runtimeQueryCommandsMu.RLock()
	defer i.runtimeQueryCommandsMu.RUnlock()
	commands := make([]MetadataCommand, 0, len(i.Metadata.Commands)+len(i.RuntimeQueryCommands))
	seen := make(map[string]struct{}, len(i.Metadata.Commands)+len(i.RuntimeQueryCommands))
	translateCtx := context.Background()

	appendCommand := func(command MetadataCommand) {
		if command.Command == "" {
			return
		}
		if _, exists := seen[command.Command]; exists {
			return
		}
		seen[command.Command] = struct{}{}
		command.Description = common.I18nString(i.translateMetadataText(translateCtx, command.Description))
		commands = append(commands, command)
	}

	for _, command := range i.Metadata.Commands {
		appendCommand(command)
	}

	for _, command := range i.RuntimeQueryCommands {
		appendCommand(command)
	}

	return commands
}

func (i *Instance) String() string {
	return i.GetName(context.Background())
}
