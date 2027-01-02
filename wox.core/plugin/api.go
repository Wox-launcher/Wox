package plugin

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"wox/ai"
	"wox/common"
	"wox/common/icons"
	"wox/setting/definition"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
	"wox/util/notifier"

	"github.com/samber/lo"
)

type LogLevel = string

type GetTriggerKeywordsOption struct{}

type GetTriggerKeywordsResult struct {
	TriggerKeywords []string
}

// TriggerKeywordDisplay holds resolved per-trigger presentation metadata for Indicator and Settings.
type TriggerKeywordDisplay struct {
	Icon        common.WoxImage `json:",omitempty"`
	Description string          `json:",omitempty"`
}

type RegisterTriggerKeywordOption struct {
	Keyword     string
	Description string           `json:",omitempty"`
	Icon        *common.WoxImage `json:",omitempty"`
	QueryHint   *common.QueryHint
	// DebounceMs overrides plugin-wide debounce for input queries using this keyword.
	// Nil inherits the metadata trigger policy, then the plugin default; zero executes immediately.
	DebounceMs *int
	// QueryVariables is core-only context requested by built-in searches before launcher activation.
	QueryVariables []QueryVariable `json:"-"`
}

type RegisterTriggerKeywordResult struct {
	Success bool
}

type UnregisterTriggerKeywordOption struct {
	Keyword string
}

type UnregisterTriggerKeywordResult struct {
	Success bool
}

type DragOutStatus string

const (
	DragOutStatusSuccess        DragOutStatus = "success"
	DragOutStatusCancel         DragOutStatus = "cancel"
	DragOutStatusCancelInSource DragOutStatus = "cancel_in_source"
)

// DragOutEvent is a post-drag notification. It does not enable, disable, or cancel the drag.
type DragOutEvent struct {
	ResultId string        `json:"ResultId"`
	Files    []string      `json:"Files"`
	Status   DragOutStatus `json:"Status"`
}

type DragOutListenOption struct {
	Callback func(ctx context.Context, event DragOutEvent)
}

type DragOutListenResult struct {
	Success bool
}

const (
	LogLevelInfo    LogLevel = "Info"
	LogLevelError   LogLevel = "Error"
	LogLevelDebug   LogLevel = "Debug"
	LogLevelWarning LogLevel = "Warning"
)

type CopyType string

const (
	CopyTypePlainText CopyType = "text"
	CopyTypeImage     CopyType = "image"
)

// API exposes the runtime services available to a plugin instance.
// Published plugin and SDK entry points must remain backward compatible.
type API interface {
	QueryAPI
	ResultAPI
	PresentationAPI
	SettingAPI
	RuntimeAPI
	StorageAPI
	FilesystemAPI
	NetworkAPI
	SystemAPI
	AlarmAPI
	AudioAPI
	PluginToolAPI
	AIAPI
}

// QueryAPI controls launcher visibility, query navigation, triggers, commands, and launcher-consistent string matching.
type QueryAPI interface {
	// ShowApp shows the launcher and selects its query text.
	ShowApp(ctx context.Context)

	// HideApp hides the launcher.
	HideApp(ctx context.Context)

	// IsVisible reports visibility for the context's session when known; otherwise it reports the
	// primary launcher, without counting secondary panels.
	IsVisible(ctx context.Context) bool

	// ChangeQuery changes the launcher query. Only input and selection query types are accepted.
	ChangeQuery(ctx context.Context, query common.PlainQuery)

	// RefreshQuery re-executes the current query. Selection behavior is controlled by param;
	// SelectedResultId requires the rebuilt result to retain its ID.
	RefreshQuery(ctx context.Context, param RefreshQueryParam)

	// OnEnterPluginQuery fires when a session enters this plugin's query context,
	// including selection of its first result in a multi-plugin query.
	OnEnterPluginQuery(ctx context.Context, callback func(ctx context.Context))

	// OnLeavePluginQuery registers a callback that fires once when a session leaves this plugin's query context.
	OnLeavePluginQuery(ctx context.Context, callback func(ctx context.Context))

	// GetTriggerKeywords returns a snapshot of this plugin's effective triggers in configured order,
	// including user overrides, runtime registrations, and "*" when global search is enabled.
	GetTriggerKeywords(ctx context.Context, option GetTriggerKeywordsOption) GetTriggerKeywordsResult

	// RegisterTriggerKeyword registers a runtime trigger. It fails for invalid keywords or keywords
	// owned by another enabled plugin; re-registering this plugin's keyword succeeds.
	RegisterTriggerKeyword(ctx context.Context, option RegisterTriggerKeywordOption) RegisterTriggerKeywordResult

	// UnregisterTriggerKeyword removes this plugin's runtime trigger registration. An absent
	// registration also succeeds.
	UnregisterTriggerKeyword(ctx context.Context, option UnregisterTriggerKeywordOption) UnregisterTriggerKeywordResult

	// RegisterQueryCommands replaces runtime query commands. Invalid debounce values leave the
	// previous commands intact; metadata commands take precedence over duplicates.
	//
	// Deprecated: Declare static Commands in plugin.json instead.
	RegisterQueryCommands(ctx context.Context, commands []MetadataCommand)

	// MatchStrings scores candidates using the launcher search preferences.
	MatchStrings(ctx context.Context, option MatchStringsOption) MatchStringsResult
}

// ResultAPI manages query results, previews, drag-out events, MRU restoration, and cross-plugin result actions.
type ResultAPI interface {
	// PushResults adds results for the supplied query. The query must include its ID and session ID;
	// false means the UI did not accept the update.
	PushResults(ctx context.Context, query Query, results []QueryResult) bool

	// GetUpdatableResult returns a snapshot of a cached result, or nil if it is not found. Modify the
	// snapshot and pass it to UpdateResult to apply changes.
	GetUpdatableResult(ctx context.Context, resultId string) *UpdatableResult

	// UpdateResult applies a patch to a query result in the UI. Nil fields are left unchanged. Returns
	// false if the update is rejected, including when the result is no longer available. Stop periodic
	// updates when it returns false; use PreventHideAfterAction if an action needs the result to stay visible.
	UpdateResult(ctx context.Context, result UpdatableResult) bool

	// RemoveResult removes a visible result owned by this plugin. SelectedResultId, when present,
	// selects another visible result; otherwise the current selection or nearest row is retained.
	RemoveResult(ctx context.Context, option RemoveResultOption) RemoveResultResult

	// UpdatePluginPreview updates the current session's plugin-owned WoxView document.
	UpdatePluginPreview(ctx context.Context, option UpdatePluginPreviewOption) UpdatePluginPreviewResult

	// UpdatePluginPreviewData updates a keyed chart without replacing its WoxView document.
	UpdatePluginPreviewData(ctx context.Context, option UpdatePluginPreviewDataOption) UpdatePluginPreviewDataResult

	// OnDragOut registers a post-drag notification for draggable results. It cannot cancel a drag;
	// native drags are copy-only, so remove source files after a successful drag if needed.
	OnDragOut(ctx context.Context, option DragOutListenOption) DragOutListenResult

	// OnMRURestore registers a callback that reconstructs a result from its MRU data.
	//
	// Deprecated: Return QueryResult.Restore on restorable results and implement QueryResultRestorer
	// (RestoreQueryResult / restore_query_result / restoreQueryResult) instead.
	OnMRURestore(ctx context.Context, callback func(ctx context.Context, mruData MRUData) (*QueryResult, error))

	// RegisterResultAction publishes or replaces an action on matching results from other plugins.
	//
	// Deprecated: Declare static ResultActions in plugin.json instead.
	RegisterResultAction(ctx context.Context, option RegisterResultActionOption) RegisterResultActionResult

	// UnregisterResultAction withdraws this plugin's action and invalidates its cached callbacks.
	//
	// Deprecated: Declare static ResultActions in plugin.json instead.
	UnregisterResultAction(ctx context.Context, option UnregisterResultActionOption) UnregisterResultActionResult
}

// PresentationAPI manages plugin-owned UI surfaces outside query rows, such as windows, toasts, attention, toolbar messages, glance, and theme colors.
type PresentationAPI interface {
	// CreateWindow creates a hidden WoxView window and installs its event callback before the ready event.
	CreateWindow(ctx context.Context, option CreateWindowOption) CreateWindowResult

	// ShowToastMsg displays a transient toast message.
	// Requires Wox >= 2.5.0.
	ShowToastMsg(ctx context.Context, option ShowToastMsgOption) ShowToastMsgResult

	// PushAttention persists a plugin-owned attention item and refreshes the unread badge.
	PushAttention(ctx context.Context, request PushAttentionRequest)
	// MarkAttentionRead marks a persistent item owned by the calling plugin as read.
	MarkAttentionRead(ctx context.Context, option MarkAttentionReadOption) MarkAttentionReadResult

	// ShowToolbarMsg creates or updates a toolbar message in the plugin's active context.
	// Messages expire after 10 seconds unless IsPersist is true; updates reset the timer.
	// Each plugin owns one current message per window; a new message replaces it even if its ID differs.
	// ClearToolbarMsg only clears the current matching ID. Indeterminate takes precedence over Progress,
	// and determinate progress is clamped to 0–100.
	// In global text searches, messages appear only after an action on the plugin's result.
	// Use the enter or action callback context for a selected result in a multi-plugin query.
	// ClearToolbarMsg closes it explicitly; leaving the context also clears it.
	ShowToolbarMsg(ctx context.Context, msg ToolbarMsg)

	// ClearToolbarMsg removes a toolbar message previously shown by this plugin by ID.
	ClearToolbarMsg(ctx context.Context, toolbarMsgId string)

	// RefreshGlance asks the UI to fetch the latest Global Glance data for this plugin and the given
	// IDs.
	RefreshGlance(ctx context.Context, ids []string)

	// GetThemeColors returns the current launcher palette as opaque #RRGGBB colors for plugin HTML and
	// webviews. Requires Wox >= 2.4.5.
	GetThemeColors(ctx context.Context, option GetThemeColorsOption) GetThemeColorsResult
}

// SettingAPI reads, persists, batches, and observes plugin settings.
type SettingAPI interface {
	// GetSetting returns a plugin setting, preferring the current platform's value. Returns an empty
	// string if absent.
	GetSetting(ctx context.Context, key string) string

	// SetSetting persists a plugin setting with explicit platform and device-local behavior. Available
	// since Wox v2.4.0.
	SetSetting(ctx context.Context, option SetSettingOption) SetSettingResult

	// SaveSetting persists a synchronized plugin setting.
	//
	// Deprecated: use SetSetting.
	SaveSetting(ctx context.Context, key string, value string, isPlatformSpecific bool)

	// ListSettings enumerates stored keys owned by this plugin, in key order.
	ListSettings(ctx context.Context, option ListSettingsOption) ListSettingsResult

	// SetSettings applies a conditional batch of local writes and their sync logs atomically.
	SetSettings(ctx context.Context, option SetSettingsOption) SetSettingsResult

	// OnSettingChanged registers a callback for plugin setting changes.
	OnSettingChanged(ctx context.Context, callback func(ctx context.Context, key string, value string))

	RegisterSettingPage(ctx context.Context, option RegisterSettingPageOption) RegisterSettingPageResult
	UnregisterSettingPage(ctx context.Context, option UnregisterSettingPageOption) UnregisterSettingPageResult
	UpdateSettingPage(ctx context.Context, option UpdateSettingPageOption) UpdateSettingPageResult

	// OnGetDynamicSetting registers a callback that supplies a dynamic setting definition for a key.
	OnGetDynamicSetting(ctx context.Context, callback func(ctx context.Context, key string) definition.PluginSettingDefinitionItem)
}

// RuntimeAPI provides plugin logging, translations, metadata lookup, process keep-alive, and runtime event subscriptions.
type RuntimeAPI interface {
	// Log writes a message to the Wox log under this plugin name.
	Log(ctx context.Context, level LogLevel, msg string)

	// GetTranslation resolves a translation using the plugin and Wox translations for the current
	// language.
	GetTranslation(ctx context.Context, key string) string

	// GetPluginInfo looks up a locally installed plugin by ID without starting it.
	GetPluginInfo(ctx context.Context, option GetPluginInfoOption) GetPluginInfoResult

	// AcquireKeepAlive acquires an idempotent process lease during an active user task to prevent
	// Core from retiring an idle external plugin process while long-running work continues.
	AcquireKeepAlive(ctx context.Context, option AcquireKeepAliveOption) AcquireKeepAliveResult

	// ReleaseKeepAlive releases a previously acquired process lease by ID and restarts the plugin's
	// idle retirement countdown once no leases remain.
	ReleaseKeepAlive(ctx context.Context, option ReleaseKeepAliveOption) ReleaseKeepAliveResult

	// OnHotkey subscribes to plugin hotkey events once per initialization cycle. Bindings become
	// active after successful initialization.
	OnHotkey(ctx context.Context, option OnHotkeyOption) OnHotkeyResult

	// OnDeepLink registers a callback for deep link arguments. The plugin must declare the deep link
	// feature.
	OnDeepLink(ctx context.Context, callback func(ctx context.Context, arguments map[string]string))

	// OnUnload registers a callback invoked when the plugin is unloaded.
	OnUnload(ctx context.Context, callback func(ctx context.Context))
}

// StorageAPI provides plugin-scoped persistent data files, machine-local cache, and machine-local SQLite databases.
type StorageAPI interface {
	// GetDataFolder creates the plugin's persistent directory under the active user-data root.
	GetDataFolder(ctx context.Context, option GetDataFolderOption) GetDataFolderResult

	// ReadDataFile reads a file scoped to the plugin's persistent DataFolder.
	ReadDataFile(ctx context.Context, option ReadDataFileOption) ReadDataFileResult

	// WriteDataFile writes a file scoped to the plugin's persistent DataFolder.
	WriteDataFile(ctx context.Context, option WriteDataFileOption) WriteDataFileResult

	// DeleteDataFile deletes a file scoped to the plugin's persistent DataFolder.
	DeleteDataFile(ctx context.Context, option DeleteDataFileOption) DeleteDataFileResult

	// ListDataFiles lists files inside the plugin's persistent DataFolder.
	ListDataFiles(ctx context.Context, option ListDataFilesOption) ListDataFilesResult

	// CopyFileToData copies an authorized host file into the plugin's persistent DataFolder.
	CopyFileToData(ctx context.Context, option CopyFileToDataOption) CopyFileToDataResult

	// EnsureDataFile ensures a synced DataFolder file is locally available (lazy-downloading if cloud_only).
	EnsureDataFile(ctx context.Context, option EnsureDataFileOption) EnsureDataFileResult

	// SyncDataFile enqueues an existing regular file in the plugin's DataFolder for cloud blob sync.
	SyncDataFile(ctx context.Context, option SyncDataFileOption) SyncDataFileResult

	// OpenDataFile opens or reveals a regular file inside the plugin's DataFolder (forcing reveal for executables/scripts).
	OpenDataFile(ctx context.Context, option OpenDataFileOption) OpenDataFileResult

	// GetCacheFolder returns this plugin's machine-local cache directory, creating it if needed, or an
	// empty string on failure. Wox deletes it on uninstall; store settings through GetSetting and
	// SetSetting instead.
	GetCacheFolder(ctx context.Context) string

	// ReadCache reads a machine-local cache entry scoped to this plugin.
	ReadCache(ctx context.Context, option ReadCacheOption) ReadCacheResult

	// WriteCache writes a machine-local cache entry scoped to this plugin.
	WriteCache(ctx context.Context, option WriteCacheOption) WriteCacheResult

	// DeleteCache deletes a machine-local cache entry scoped to this plugin.
	DeleteCache(ctx context.Context, option DeleteCacheOption) DeleteCacheResult

	// Plugin SQLite databases live under the plugin's machine-local cache directory (<plugin-cache-dir>/db/).
	// They are NOT cloud-synced, stay on this machine only, and MAY BE DELETED (cache cleanup, privacy
	// clear, uninstall). Store only rebuildable data such as indexes or cached catalogs; use GetSetting /
	// SaveSetting / SetSetting (and SettingDefinitions) for configuration and persistent preferences.

	// DBExec runs a write statement, or a batch in one transaction, on a plugin-scoped SQLite database.
	DBExec(ctx context.Context, option DBExecOption) DBExecResult

	// DBQuery runs a read statement on a plugin-scoped SQLite database and returns bounded rows.
	DBQuery(ctx context.Context, option DBQueryOption) DBQueryResult

	// DBDelete removes a plugin-scoped SQLite database.
	DBDelete(ctx context.Context, option DBDeleteOption) DBDeleteResult

	// DBRename atomically replaces one plugin database with another.
	DBRename(ctx context.Context, option DBRenameOption) DBRenameResult
}

// FilesystemAPI provides authorized host filesystem access and filesystem permission management.
type FilesystemAPI interface {
	// ListDir lists entries of a directory authorized in this plugin's settings.
	ListDir(ctx context.Context, option ListDirOption) ListDirResult

	// StatPath returns metadata for a path inside a directory authorized in this plugin's settings.
	StatPath(ctx context.Context, option StatPathOption) StatPathResult

	// ReadFile reads a file inside a directory authorized in this plugin's settings.
	ReadFile(ctx context.Context, option ReadFileOption) ReadFileResult

	// OpenFolder opens an authorized directory in the file manager or an allowlisted editor.
	OpenFolder(ctx context.Context, option OpenFolderOption) OpenFolderResult

	// RequestFilesystemPermission asks the user to approve custom host files or directories during an interactive flow.
	RequestFilesystemPermission(ctx context.Context, option FilesystemPermissionRequestOption) FilesystemPermissionRequestResult

	// ListFilesystemPermissions lists setting-configured directories and user-approved custom filesystem paths.
	ListFilesystemPermissions(ctx context.Context, option ListFilesystemPermissionsOption) ListFilesystemPermissionsResult

	// RevokeFilesystemPermission removes user-approved custom filesystem paths from Core's permission ledger.
	RevokeFilesystemPermission(ctx context.Context, option RevokeFilesystemPermissionOption) RevokeFilesystemPermissionResult

	// WriteFile atomically writes UTF-8 text or base64 binary data inside a write-authorized directory.
	WriteFile(ctx context.Context, option WriteFileOption) WriteFileResult

	// CreateDir creates a directory inside a write-authorized directory.
	CreateDir(ctx context.Context, option CreateDirOption) CreateDirResult

	// MovePath moves or renames a regular file within the same write-authorized directory.
	MovePath(ctx context.Context, option MovePathOption) MovePathResult

	// DeletePath removes a file or directory inside a write-authorized directory (preferring system Trash).
	DeletePath(ctx context.Context, option DeletePathOption) DeletePathResult
}

// NetworkAPI handles HTTP requests, network permissions, background downloads, and archive reading.
type NetworkAPI interface {
	// HttpFetch performs an HTTP request through Core, using Wox's proxy and enforcing
	// Permissions.Network. Sandboxed plugins have no other network access.
	HttpFetch(ctx context.Context, option HttpFetchOption) HttpFetchResult

	// HttpFetchBatch runs several HttpFetch requests concurrently and returns results in request order.
	HttpFetchBatch(ctx context.Context, option HttpFetchBatchOption) HttpFetchBatchResult

	// StartHttpRequest executes an asynchronous HTTP request and streams headers/chunks/terminal events.
	StartHttpRequest(ctx context.Context, option StartHttpRequestOption) StartHttpRequestResult

	// CancelHttpRequest signals a running asynchronous HTTP request owned by this plugin to stop.
	CancelHttpRequest(ctx context.Context, option CancelHttpRequestOption) CancelHttpRequestResult

	// GetHttpRequestStatus returns the latest snapshot of an asynchronous HTTP request.
	GetHttpRequestStatus(ctx context.Context, option GetHttpRequestStatusOption) GetHttpRequestStatusResult

	// RequestNetworkPermission asks the user to approve custom network hosts during an interactive flow.
	RequestNetworkPermission(ctx context.Context, option NetworkPermissionRequestOption) NetworkPermissionRequestResult

	// ListNetworkPermissions lists manifest-declared and user-approved custom network hosts.
	ListNetworkPermissions(ctx context.Context, option ListNetworkPermissionsOption) ListNetworkPermissionsResult

	// RevokeNetworkPermission removes user-approved custom network hosts from Core's permission ledger.
	RevokeNetworkPermission(ctx context.Context, option RevokeNetworkPermissionOption) RevokeNetworkPermissionResult

	// StartDownload downloads an allowlisted URL into the plugin's download cache in the background.
	// Downloaded files are machine-local cache: not synced and may be deleted at any time.
	StartDownload(ctx context.Context, option StartDownloadOption) StartDownloadResult

	// GetDownloadStatus returns the latest snapshot of a download job.
	GetDownloadStatus(ctx context.Context, option GetDownloadStatusOption) GetDownloadStatusResult

	// CancelDownload stops a running download job.
	CancelDownload(ctx context.Context, option CancelDownloadOption) CancelDownloadResult

	// DeleteDownloadCache removes a downloaded file.
	DeleteDownloadCache(ctx context.Context, option DeleteDownloadCacheOption) DeleteDownloadCacheResult

	// OpenArchive opens a downloaded .tar.gz or .zip for sequential reading.
	OpenArchive(ctx context.Context, option OpenArchiveOption) OpenArchiveResult

	// ReadNextArchiveEntry reads the next matching entry of an open archive.
	ReadNextArchiveEntry(ctx context.Context, option ReadNextArchiveEntryOption) ReadNextArchiveEntryResult

	// CloseArchive releases an open archive.
	CloseArchive(ctx context.Context, option CloseArchiveOption) CloseArchiveResult
}

// SystemAPI provides desktop and OS integrations such as clipboard, screenshot, URL opening, and OS permissions.
type SystemAPI interface {
	// Copy copies text or an image to the system clipboard according to params.Type.
	Copy(ctx context.Context, params CopyParams)

	// GetClipboardRevision returns an opaque monotonic clipboard revision token.
	GetClipboardRevision(ctx context.Context, option GetClipboardRevisionOption) GetClipboardRevisionResult

	// CopyIfUnchanged writes text or an image only if the clipboard revision still matches ExpectedRevision.
	CopyIfUnchanged(ctx context.Context, option CopyIfUnchangedOption) CopyIfUnchangedResult

	// Paste sends text or an image to the last active window recorded by Wox.
	Paste(ctx context.Context, option PasteOption) PasteResult

	// Screenshot captures a user-selected screen area and returns the saved image path.
	Screenshot(ctx context.Context, option ScreenshotOption) ScreenshotResult

	// OpenURL opens an http/https URL in the user's default browser.
	OpenURL(ctx context.Context, option OpenURLOption) OpenURLResult

	// GetOSPermissionStatus checks Wox's permission without showing a prompt.
	GetOSPermissionStatus(ctx context.Context, option OSPermissionOption) OSPermissionResult

	// RequestOSPermission may prompt the user and should follow an explicit user action.
	RequestOSPermission(ctx context.Context, option OSPermissionOption) OSPermissionResult

	// ListQueryHotkeys returns Query Hotkeys whose Query targets one of this plugin's non-global trigger keywords.
	ListQueryHotkeys(ctx context.Context, option ListQueryHotkeysOption) ListQueryHotkeysResult

	// Confirm waits for an explicit choice in the originating launcher. Only Confirmed authorizes the operation.
	Confirm(ctx context.Context, option ConfirmOption) ConfirmResult

	// PromptQueryHotkey opens Wox Settings with a pre-filled Query Hotkey editor for one of this plugin's non-global trigger keywords.
	PromptQueryHotkey(ctx context.Context, option PromptQueryHotkeyOption) PromptQueryHotkeyResult
}

// AlarmAPI schedules Core-managed one-shot or periodic wake-ups that invoke the plugin's alarm handler.
// By default, alarms persist across restarts and wake idle on-demand or sandboxed plugins when due;
// set PersistAcrossSessions to false for ephemeral in-memory timers that run only while the plugin is loaded.
type AlarmAPI interface {
	// CreateAlarm schedules (or replaces by name) a one-shot or repeating Core-managed wake-up for the plugin,
	// waking an idle on-demand plugin when due unless PersistAcrossSessions is false.
	CreateAlarm(ctx context.Context, option CreateAlarmOption) CreateAlarmResult

	// ClearAlarm cancels a scheduled alarm by name.
	ClearAlarm(ctx context.Context, option ClearAlarmOption) ClearAlarmResult

	// ClearAllAlarms cancels all alarms owned by this plugin.
	ClearAllAlarms(ctx context.Context, option ClearAllAlarmsOption) ClearAllAlarmsResult

	// GetAlarm returns a scheduled alarm by name.
	GetAlarm(ctx context.Context, option GetAlarmOption) GetAlarmResult

	// ListAlarms returns all scheduled alarms owned by this plugin.
	ListAlarms(ctx context.Context, option ListAlarmsOption) ListAlarmsResult
}

// AudioAPI controls plugin-owned audio playback sessions.
type AudioAPI interface {
	// PlayAudio plays a packaged/data audio file or streams an audio URL.
	PlayAudio(ctx context.Context, option PlayAudioOption) PlayAudioResult

	// ControlAudio pauses, resumes, toggles, stops, adjusts volume, or updates metadata for an active audio session.
	ControlAudio(ctx context.Context, option ControlAudioOption) ControlAudioResult

	// GetAudioState returns the current state of an audio session owned by this plugin.
	GetAudioState(ctx context.Context, option GetAudioStateOption) GetAudioStateResult

	// SpeakText synthesizes text using the operating system's native TTS engine.
	SpeakText(ctx context.Context, option SpeakTextOption) SpeakTextResult

	// StopSpeech stops an active speech task owned by this plugin.
	StopSpeech(ctx context.Context, option StopSpeechOption) StopSpeechResult

	// ListSpeechVoices enumerates available system TTS voices.
	ListSpeechVoices(ctx context.Context, option ListSpeechVoicesOption) ListSpeechVoicesResult
}

// PluginToolAPI registers, discovers, and invokes callable plugin tools.
type PluginToolAPI interface {
	// RegisterPluginTool publishes a callable tool owned by this plugin.
	// Requires Wox >= 2.4.5.
	//
	// Deprecated: Declare static PluginTools in plugin.json instead.
	RegisterPluginTool(ctx context.Context, option RegisterPluginToolOption) RegisterPluginToolResult

	// UnregisterPluginTool removes a tool registered by this plugin. Repeating the operation succeeds.
	// Requires Wox >= 2.4.5.
	//
	// Deprecated: Declare static PluginTools in plugin.json instead.
	UnregisterPluginTool(ctx context.Context, option UnregisterPluginToolOption) UnregisterPluginToolResult

	// ListPluginTools returns callable tools from initialized, enabled plugins.
	// Requires Wox >= 2.4.5.
	ListPluginTools(ctx context.Context, option ListPluginToolsOption) ListPluginToolsResult

	// InvokePluginTool invokes another plugin's registered tool after schema validation.
	// Requires Wox >= 2.4.5.
	InvokePluginTool(ctx context.Context, option InvokePluginToolOption) InvokePluginToolResult
}

// AIAPI provides AI chat streaming services for plugins.
type AIAPI interface {
	// AIChatStream starts an asynchronous AI chat stream and delivers updates to a non-nil callback.
	// The plugin must declare the AI feature; setup errors are returned immediately. A nil callback
	// does not start a stream.
	AIChatStream(ctx context.Context, model common.Model, conversations []common.Conversation, options common.ChatOptions, callback common.ChatStreamFunc) error
}

type CopyParams struct {
	Type     CopyType
	Text     string
	WoxImage *common.WoxImage
}

// ScreenshotOption controls optional screenshot behavior.
type ScreenshotOption struct {
	// HideAnnotationToolbar keeps plugin capture flows focused on raw image selection when callers,
	// such as OCR plugins, do not need Wox's markup tools. Cancel and confirm remain visible so the
	// user still has an explicit escape/finish path when AutoConfirm is not requested.
	HideAnnotationToolbar bool `json:"hideAnnotationToolbar"`
	// AutoConfirm completes the screenshot as soon as the user finishes drawing the selection.
	// The previous API always required a manual confirm click, which is unnecessary for callers that
	// only need the selected image path and do their own processing after capture.
	AutoConfirm bool `json:"autoConfirm"`
}

// ScreenshotResult reports the screenshot capture outcome and saved image path.
type ScreenshotResult struct {
	Success        bool
	ScreenshotPath string
	ErrMsg         string
}

// GetThemeColorsOption is reserved so later filters can be added without a new API.
// Requires Wox >= 2.4.5.
type GetThemeColorsOption struct{}

// GetThemeColorsResult is the opaque launcher palette for plugin-authored HTML.
// Requires Wox >= 2.4.5.
type GetThemeColorsResult struct {
	Background    string `json:"Background"`
	Text          string `json:"Text"`
	SecondaryText string `json:"SecondaryText"`
	Border        string `json:"Border"`
	Accent        string `json:"Accent"`
	AccentText    string `json:"AccentText"`
	Selection     string `json:"Selection"`
	Dark          bool   `json:"Dark"`
}

// SetSettingOption controls how a plugin setting is persisted.
// Available since Wox v2.4.0.
type SetSettingOption struct {
	Key              string `json:"key"`
	Value            string `json:"value"`
	PlatformSpecific bool   `json:"platformSpecific,omitempty"`
	IsLocal          bool   `json:"isLocal,omitempty"`
}

// SetSettingResult reports whether a plugin setting was persisted.
// Available since Wox v2.4.0.
type SetSettingResult struct {
	Success bool
	ErrMsg  string
}

// APIImpl is the concrete API implementation bound to one plugin instance.
type APIImpl struct {
	hotkeyMu             sync.Mutex
	hotkeys              *hotkeySubscription
	hotkeysStopped       bool
	windowEpoch          atomic.Uint64
	windowSuspended      atomic.Bool
	windowOnce           sync.Once
	windows              *util.HashMap[string, *PluginWindow]
	pluginInstance       *Instance
	toolCallStartTimeMap *util.HashMap[string, int64] // store the start time of tool calls
}

func (a *APIImpl) ChangeQuery(ctx context.Context, query common.PlainQuery) {
	if query.QueryType != QueryTypeInput && query.QueryType != QueryTypeSelection {
		util.GetLogger().Error(ctx, "ChangeQuery requires QueryType input or selection")
		return
	}
	query.QueryHint = query.QueryHint.NormalizeForQuery(query.QueryType, query.QueryText)
	if query.QueryHint != nil {
		query.QueryHint = query.QueryHint.Clone()
		for i := range query.QueryHint.Elements {
			query.QueryHint.Elements[i].Placeholder = common.I18nString(a.pluginInstance.TranslateMetadataText(ctx, query.QueryHint.Elements[i].Placeholder))
		}
	}
	GetPluginManager().GetUI().ChangeQuery(ctx, query)
	if w := GetPluginManager().Widgets; w != nil && a.pluginInstance != nil && w.onDesktopActionChangeQuery(a.pluginInstance.Metadata.Id) {
		// Desktop widget actions run while the launcher is hidden; reveal Wox with the injected query preserved.
		GetPluginManager().GetUI().ShowApp(ctx, common.ShowContext{
			ShowSource: common.ShowSourceDesktopWidget,
		})
	}
}

func (a *APIImpl) HideApp(ctx context.Context) {
	GetPluginManager().GetUI().HideApp(ctx)
}

func (a *APIImpl) ShowApp(ctx context.Context) {
	if w := GetPluginManager().Widgets; w != nil && a.pluginInstance != nil && w.desktopActionChangedQuery(a.pluginInstance.Metadata.Id) {
		GetPluginManager().GetUI().ShowApp(ctx, common.ShowContext{
			ShowSource: common.ShowSourceDesktopWidget,
		})
		return
	}
	GetPluginManager().GetUI().ShowApp(ctx, common.ShowContext{
		SelectAll: true,
	})
}

// ShowToastMsg displays an independent transient window owned by this plugin.
func (a *APIImpl) ShowToastMsg(ctx context.Context, option ShowToastMsgOption) ShowToastMsgResult {
	if util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
		return ShowToastMsgResult{ErrMsg: util.ErrRequiresInteraction.Error()}
	}
	if option.Message == "" {
		return ShowToastMsgResult{ErrMsg: "message is required"}
	}
	if option.Action != nil && (option.Action.Name == "" || option.Action.Action == nil) {
		return ShowToastMsgResult{ErrMsg: "action requires a name and callback"}
	}
	icon := a.pluginInstance.Metadata.Icon
	epoch := a.pluginInstance.toastEpoch.Load()
	toast := notifier.Toast{PluginID: a.pluginInstance.Metadata.Id, Title: a.GetTranslation(ctx, option.Title), Message: a.GetTranslation(ctx, option.Message), IsValid: func() bool { return a.pluginInstance.toastEpoch.Load() == epoch }}
	if parsed, err := common.ParseWoxImage(icon); err == nil {
		converted := a.pluginInstance.ConvertIcon(ctx, parsed)
		if decodeErr := toast.SetIcon(ctx, converted); decodeErr != nil {
			util.GetLogger().Warn(ctx, "failed to load plugin toast icon: "+diagnostic.ErrorKind(decodeErr))
		}
	}
	if option.Action != nil {
		action := *option.Action
		action.ContextData = make(common.ContextData, len(option.Action.ContextData))
		for key, value := range option.Action.ContextData {
			action.ContextData[key] = value
		}
		toast.ActionLabel = a.GetTranslation(ctx, action.Name)
		toast.OnDone = func(clicked bool) {
			if clicked && toast.IsValid() {
				action.Action(context.WithoutCancel(ctx), ToastMsgActionContext{ContextData: action.ContextData})
			} else if action.Release != nil {
				action.Release()
			}
		}
	}
	if !notifier.ShowToast(toast) {
		return ShowToastMsgResult{ErrMsg: "could not show notification"}
	}
	return ShowToastMsgResult{Success: true}
}

// PushAttention persists a plugin-owned item and refreshes the launcher unread badge.
func (a *APIImpl) PushAttention(ctx context.Context, request PushAttentionRequest) {
	if a.pluginInstance == nil {
		return
	}

	request.Title = a.GetTranslation(ctx, request.Title)
	if request.Description != "" {
		request.Description = a.GetTranslation(ctx, request.Description)
	}

	defaultIcon := a.pluginInstance.Metadata.GetIconOrDefault(a.pluginInstance.PluginDirectory, icons.Get(icons.BrandWox))
	_, err := GetAttentionManager().Push(ctx, AttentionPluginSource{
		PluginID:        a.pluginInstance.Metadata.Id,
		PluginDirectory: a.pluginInstance.PluginDirectory,
		DefaultIcon:     defaultIcon,
	}, request)
	if err != nil {
		a.Log(ctx, LogLevelWarning, fmt.Sprintf("failed to push attention item: %s", diagnostic.ErrorKind(err)))
		return
	}

	PublishAttentionUnreadCount(ctx)
}

// MarkAttentionRead syncs an external read without running the item's action.
func (a *APIImpl) MarkAttentionRead(ctx context.Context, option MarkAttentionReadOption) MarkAttentionReadResult {
	if a.pluginInstance == nil {
		return MarkAttentionReadResult{}
	}
	if err := GetAttentionManager().MarkPluginRead(ctx, a.pluginInstance.Metadata.Id, option.Key); err != nil {
		a.Log(ctx, LogLevelWarning, fmt.Sprintf("failed to mark attention item read: %s", diagnostic.ErrorKind(err)))
		return MarkAttentionReadResult{}
	}
	PublishAttentionUnreadCount(ctx)
	return MarkAttentionReadResult{Success: true}
}

// PublishAttentionUnreadCount pushes the current unread attention count to the UI.
func PublishAttentionUnreadCount(ctx context.Context) {
	count := 0
	if !IsAttentionPluginDisabled() {
		unread, err := GetAttentionManager().UnreadCount(ctx)
		if err != nil {
			util.GetLogger().Warn(ctx, fmt.Sprintf("failed to count unread attention items: %s", diagnostic.ErrorKind(err)))
			return
		}
		count = int(unread)
	}

	ui := GetPluginManager().GetUI()
	if ui == nil {
		return
	}
	ui.UpdateAttentionUnreadCount(ctx, count)
}

// Log writes plugin output into the shared Wox log tagged with the plugin name.
// Plugins used to get a private logger and log file each; that duplicated every
// line already written here and cost a goroutine, a pipe, and an open file per plugin.
func (a *APIImpl) Log(ctx context.Context, level LogLevel, msg string) {
	logCtx := util.WithComponentContext(ctx, queryDiagnosticPluginLabel(a.pluginInstance))
	// Third-party messages are arbitrary text; retain the severity for support in normal sessions.
	if !a.pluginInstance.IsSystemPlugin {
		switch level {
		case LogLevelError:
			logger.Error(logCtx, "plugin reported an error")
		case LogLevelWarning:
			logger.Warn(logCtx, "plugin reported a warning")
		}
		logger.Debug(logCtx, msg)
		return
	}
	switch level {
	case LogLevelError:
		logger.Error(logCtx, msg)
	case LogLevelInfo:
		logger.Info(logCtx, msg)
	case LogLevelDebug:
		logger.Debug(logCtx, msg)
	case LogLevelWarning:
		logger.Warn(logCtx, msg)
	}
}

func (a *APIImpl) GetTranslation(ctx context.Context, key string) string {
	return a.pluginInstance.Metadata.translate(ctx, common.I18nString(key))
}

func (a *APIImpl) GetSetting(ctx context.Context, key string) string {
	// Wox-owned workflow settings can derive their displayed value from one atomic persisted state.
	if provider, ok := a.pluginInstance.Implementation().(interface {
		GetSettingOverride(context.Context, string) (string, bool)
	}); ok {
		if value, handled := provider.GetSettingOverride(ctx, key); handled {
			return value
		}
	}
	// try to get platform specific setting first
	platformSpecificKey := key + "@" + util.GetCurrentPlatform()
	v, exist := a.pluginInstance.Setting.Get(platformSpecificKey)
	if exist {
		return v
	}

	v, exist = a.pluginInstance.Setting.Get(key)
	if exist {
		return v
	}
	return ""
}

// SaveSetting persists a synchronized plugin setting for compatibility with older plugins.
//
// Deprecated: use SetSetting.
func (a *APIImpl) SaveSetting(ctx context.Context, key string, value string, isPlatformSpecific bool) {
	result := a.SetSetting(ctx, SetSettingOption{
		Key:              key,
		Value:            value,
		PlatformSpecific: isPlatformSpecific,
	})
	if !result.Success {
		a.Log(ctx, LogLevelError, "failed to save plugin setting")
	}
}

// SetSetting persists a plugin setting according to the request's platform and local-only options.
func (a *APIImpl) SetSetting(ctx context.Context, option SetSettingOption) SetSettingResult {
	// Apply metadata policy to both the query setup form and the full settings window.
	if !option.IsLocal && a.pluginInstance != nil {
		for _, item := range a.pluginInstance.Metadata.SettingDefinitions {
			if item.LocalOnly && item.Value != nil && item.Value.GetKey() == option.Key {
				option.IsLocal = true
				break
			}
		}
	}
	return a.setHotkeySetting(ctx, option)
}

// persistSetting performs storage and notifications after hotkey registration has been validated.
func (a *APIImpl) persistSetting(ctx context.Context, option SetSettingOption) SetSettingResult {
	if option.Key == "" {
		return SetSettingResult{ErrMsg: "setting key cannot be empty"}
	}
	if a.pluginInstance.IsSandboxed() && !isTrustedSettingWrite(ctx) && a.pluginInstance.Metadata.isDirPathSettingKey(option.Key) {
		return SetSettingResult{ErrMsg: "permission denied: directory path settings can only be modified by the user in Settings"}
	}

	finalKey := option.Key
	if option.PlatformSpecific {
		finalKey = option.Key + "@" + util.GetCurrentPlatform()
	} else {
		// if not platform specific, remove platform specific setting, otherwise it will be loaded first
		platformSpecificKey := option.Key + "@" + util.GetCurrentPlatform()
		var deleteErr error
		if option.IsLocal {
			deleteErr = a.pluginInstance.Setting.DeleteLocal(platformSpecificKey)
		} else {
			deleteErr = a.pluginInstance.Setting.Delete(platformSpecificKey)
		}
		if deleteErr != nil {
			return SetSettingResult{ErrMsg: fmt.Sprintf("failed to remove platform-specific setting: %s", deleteErr)}
		}
	}

	existValue, exist := a.pluginInstance.Setting.Get(finalKey)
	var saveErr error
	if option.IsLocal {
		saveErr = a.pluginInstance.Setting.SetLocal(finalKey, option.Value)
	} else {
		saveErr = a.pluginInstance.Setting.Set(finalKey, option.Value)
	}
	if saveErr != nil {
		return SetSettingResult{ErrMsg: fmt.Sprintf("failed to persist setting: %s", saveErr)}
	}

	if !exist || existValue != option.Value {
		a.notifySettingChanged(ctx, option.Key, option.Value)
	}
	return SetSettingResult{Success: true}
}

// Settings RPCs end as soon as the write returns. A committed change must
// still reach asynchronous consumers such as the file index after that point.
func (a *APIImpl) notifySettingChanged(ctx context.Context, key, value string) {
	if isTrustedSettingWrite(ctx) {
		ctx = context.WithoutCancel(ctx)
	}
	for _, callback := range a.pluginInstance.Callbacks().SettingChangeCallbacks {
		util.Go(ctx, "plugin setting change callback", func() {
			callback(ctx, key, value)
		})
	}
}

func (a *APIImpl) OnSettingChanged(ctx context.Context, callback func(ctx context.Context, key string, value string)) {
	a.pluginInstance.callbacksMu.Lock()
	a.pluginInstance.SettingChangeCallbacks = append(a.pluginInstance.SettingChangeCallbacks, callback)
	a.pluginInstance.callbacksMu.Unlock()
}

func (a *APIImpl) OnGetDynamicSetting(
	ctx context.Context,
	callback func(ctx context.Context, key string) definition.PluginSettingDefinitionItem,
) {
	a.pluginInstance.callbacksMu.Lock()
	a.pluginInstance.DynamicSettingCallbacks = append(a.pluginInstance.DynamicSettingCallbacks, callback)
	a.pluginInstance.callbacksMu.Unlock()
}

func (a *APIImpl) OnDeepLink(ctx context.Context, callback func(ctx context.Context, arguments map[string]string)) {
	if !a.pluginInstance.Metadata.IsSupportFeature(MetadataFeatureDeepLink) {
		a.Log(ctx, LogLevelError, "plugin has no access to deep link feature")
		return
	}

	a.pluginInstance.callbacksMu.Lock()
	a.pluginInstance.DeepLinkCallbacks = append(a.pluginInstance.DeepLinkCallbacks, callback)
	a.pluginInstance.callbacksMu.Unlock()
}

func (a *APIImpl) OnUnload(ctx context.Context, callback func(ctx context.Context)) {
	a.pluginInstance.callbacksMu.Lock()
	a.pluginInstance.UnloadCallbacks = append(a.pluginInstance.UnloadCallbacks, callback)
	a.pluginInstance.callbacksMu.Unlock()
}

func (a *APIImpl) ShowToolbarMsg(ctx context.Context, msg ToolbarMsg) {
	GetPluginManager().ShowToolbarMsg(ctx, a.pluginInstance, msg)
}

func (a *APIImpl) ClearToolbarMsg(ctx context.Context, toolbarMsgId string) {
	GetPluginManager().ClearToolbarMsg(ctx, a.pluginInstance, toolbarMsgId)
}

func (a *APIImpl) OnEnterPluginQuery(ctx context.Context, callback func(ctx context.Context)) {
	a.pluginInstance.callbacksMu.Lock()
	a.pluginInstance.EnterPluginQueryCallbacks = append(a.pluginInstance.EnterPluginQueryCallbacks, callback)
	a.pluginInstance.callbacksMu.Unlock()
}

func (a *APIImpl) OnLeavePluginQuery(ctx context.Context, callback func(ctx context.Context)) {
	a.pluginInstance.callbacksMu.Lock()
	a.pluginInstance.LeavePluginQueryCallbacks = append(a.pluginInstance.LeavePluginQueryCallbacks, callback)
	a.pluginInstance.callbacksMu.Unlock()
}

func (a *APIImpl) OnDragOut(ctx context.Context, option DragOutListenOption) DragOutListenResult {
	if option.Callback == nil {
		return DragOutListenResult{Success: false}
	}
	a.pluginInstance.callbacksMu.Lock()
	a.pluginInstance.DragOutCallbacks = append(a.pluginInstance.DragOutCallbacks, option.Callback)
	a.pluginInstance.callbacksMu.Unlock()
	return DragOutListenResult{Success: true}
}

func (a *APIImpl) RegisterQueryCommands(ctx context.Context, commands []MetadataCommand) {
	if err := validateCommandDebounce(commands); err != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("register query commands: %v", err))
		return
	}
	a.pluginInstance.setRuntimeQueryCommands(commands)
}

func (a *APIImpl) RegisterTriggerKeyword(ctx context.Context, option RegisterTriggerKeywordOption) RegisterTriggerKeywordResult {
	ok, _ := GetPluginManager().lifecycle.registerTriggerKeyword(ctx, a.pluginInstance, option, true)
	return RegisterTriggerKeywordResult{Success: ok}
}

// GetTriggerKeywords copies the effective list so callers cannot mutate routing state.
func (a *APIImpl) GetTriggerKeywords(ctx context.Context, option GetTriggerKeywordsOption) GetTriggerKeywordsResult {
	return GetTriggerKeywordsResult{TriggerKeywords: append([]string{}, a.pluginInstance.GetTriggerKeywords()...)}
}

func (a *APIImpl) UnregisterTriggerKeyword(ctx context.Context, option UnregisterTriggerKeywordOption) UnregisterTriggerKeywordResult {
	return UnregisterTriggerKeywordResult{Success: GetPluginManager().lifecycle.unregisterTriggerKeyword(ctx, a.pluginInstance, option.Keyword)}
}

func (a *APIImpl) AIChatStream(ctx context.Context, model common.Model, conversations []common.Conversation, options common.ChatOptions, callback common.ChatStreamFunc) error {
	//check if plugin has the feature permission
	if !a.pluginInstance.Metadata.IsSupportFeature(MetadataFeatureAI) || !a.pluginInstance.HasCapability(PluginCapabilityAI) {
		return fmt.Errorf("plugin has no access to ai feature")
	}

	provider, providerErr := GetPluginManager().GetAIProvider(ctx, model.Provider, model.ProviderAlias)
	if providerErr != nil {
		return providerErr
	}

	policy := options.LoopPolicy
	if policy.MaxIterations == 0 {
		policy.MaxIterations = 25
	}
	if policy.MaxRetries == 0 {
		policy.MaxRetries = 3
	}

	if callback != nil {
		done := a.pluginInstance.TrackProcessActivityWithReason(ProcessPinAIChat)
		if done == nil {
			return fmt.Errorf("plugin is stopping")
		}
		util.Go(ctx, "ai chat stream", func() {
			defer done()
			a.runChatLoop(ctx, model, conversations, options, policy, provider, callback)
		})
	}

	return nil
}

// runChatLoop is the explicit tool-enabled loop. Each iteration starts a new
// stream, drains it, executes any tool calls, and either finishes or feeds the
// tool results back for the next iteration. Bounded by MaxIterations and the
// loop context.
func (a *APIImpl) runChatLoop(ctx context.Context, model common.Model, conversations []common.Conversation, options common.ChatOptions, policy common.LoopPolicy, provider ai.Provider, callback common.ChatStreamFunc) {
	var loopCtx context.Context
	var cancel context.CancelFunc
	if policy.Timeout > 0 {
		loopCtx, cancel = context.WithTimeout(ctx, policy.Timeout)
	} else {
		loopCtx, cancel = context.WithCancel(ctx)
	}
	defer cancel()

	// localCopy keeps iterations from mutating the shared options while still
	// letting the loop update the conversations slice each round.
	opts := options
	debugTraceName := opts.DebugTraceName
	if debugTraceName == "" {
		debugTraceName = "chat"
	}

	for iteration := 0; policy.MaxIterations < 0 || iteration < policy.MaxIterations; iteration++ {
		iterationNumber := iteration + 1
		modelCallId := fmt.Sprintf("%s-%d", debugTraceName, iterationNumber)
		if loopCtx.Err() != nil {
			opts.DebugTrace.AppendEvent(common.AIChatDebugEvent{
				Type:      common.AIChatDebugEventModelCallError,
				Name:      debugTraceName,
				Iteration: iterationNumber,
				CallId:    modelCallId,
				Model:     model,
				Status:    string(common.ChatStreamStatusError),
				Error:     "chat loop cancelled",
			})
			callback(common.ChatStreamData{Status: common.ChatStreamStatusError, Data: "chat loop cancelled"})
			return
		}

		opts.DebugTrace.AppendEvent(common.AIChatDebugEvent{
			Type:         common.AIChatDebugEventModelCallStarted,
			Name:         debugTraceName,
			Iteration:    iterationNumber,
			CallId:       modelCallId,
			Model:        model,
			Status:       "started",
			Request:      cloneDebugConversations(conversations),
			VisibleTools: debugToolSummaries(opts.Tools),
		})

		if model.Provider.IsInstalledCLI() {
			opts.ExecuteTool = func(toolCtx context.Context, option common.AgentToolExecutionOption) (result common.AgentToolExecutionResult) {
				state := common.ChatStreamData{ToolCalls: []common.ToolCallInfo{option.Call}}
				defer func() {
					if recovered := recover(); recovered != nil {
						util.GetLogger().Error(toolCtx, fmt.Sprintf("AI: installed tool execution panicked: %T", recovered))
						state.ToolCalls[0].Status = common.ToolCallStatusFailed
						state.ToolCalls[0].Response = "tool execution failed"
						option.OnUpdate(state.ToolCalls[0])
					}
					result.Call = state.ToolCalls[0]
				}()
				result.Result = a.runSingleToolCall(toolCtx, option.Tool, &state, 0, opts, func(update common.ChatStreamData) {
					option.OnUpdate(update.ToolCalls[0])
				}, map[string]int{}, iterationNumber, modelCallId)
				return result
			}
		}
		stream, err := provider.ChatStream(loopCtx, model, conversations, opts)
		if err != nil {
			opts.DebugTrace.AppendEvent(common.AIChatDebugEvent{
				Type:      common.AIChatDebugEventModelCallError,
				Name:      debugTraceName,
				Iteration: iterationNumber,
				CallId:    modelCallId,
				Model:     model,
				Status:    string(common.ChatStreamStatusError),
				Error:     err.Error(),
			})
			callback(common.ChatStreamData{Status: common.ChatStreamStatusError, Data: err.Error(), ToolCalls: []common.ToolCallInfo{}})
			return
		}

		streamedResult, drainErr := a.drainStream(loopCtx, stream, callback, opts.Tools)
		if drainErr != nil {
			opts.DebugTrace.AppendEvent(common.AIChatDebugEvent{
				Type:      common.AIChatDebugEventModelCallError,
				Name:      debugTraceName,
				Iteration: iterationNumber,
				CallId:    modelCallId,
				Model:     model,
				Status:    string(common.ChatStreamStatusError),
				Error:     drainErr.Error(),
			})
			callback(common.ChatStreamData{
				Status:                common.ChatStreamStatusError,
				Data:                  drainErr.Error(),
				ToolCalls:             []common.ToolCallInfo{},
				IterationLimitReached: errors.Is(drainErr, ai.ErrChatIterationLimit),
			})
			return
		}
		if streamedResult == nil {
			opts.DebugTrace.AppendEvent(common.AIChatDebugEvent{
				Type:      common.AIChatDebugEventModelCallError,
				Name:      debugTraceName,
				Iteration: iterationNumber,
				CallId:    modelCallId,
				Model:     model,
				Status:    string(common.ChatStreamStatusError),
				Error:     "stream ended without a result",
			})
			// drainStream already reported a terminal status; nothing more to do.
			return
		}

		// No tool calls means the model is done.
		if len(streamedResult.ToolCalls) == 0 || (model.Provider.IsInstalledCLI() && !hasPendingToolCalls(streamedResult.ToolCalls)) {
			finalResult := *streamedResult
			finalResult.Status = common.ChatStreamStatusFinished
			opts.DebugTrace.AppendEvent(common.AIChatDebugEvent{
				Type:      common.AIChatDebugEventModelCallFinished,
				Name:      debugTraceName,
				Iteration: iterationNumber,
				CallId:    modelCallId,
				Model:     model,
				Status:    string(finalResult.Status),
				Response:  buildDebugResponseConversations(modelCallId, &finalResult),
			})
			callback(finalResult)
			return
		}

		opts.DebugTrace.AppendEvent(common.AIChatDebugEvent{
			Type:      common.AIChatDebugEventModelCallFinished,
			Name:      debugTraceName,
			Iteration: iterationNumber,
			CallId:    modelCallId,
			Model:     model,
			Status:    string(streamedResult.Status),
			Response:  buildDebugResponseConversations(modelCallId, streamedResult),
		})

		allSucceeded := a.executeToolCalls(loopCtx, streamedResult, opts, callback, iterationNumber, modelCallId)

		if !allSucceeded && !policy.RetryOnFailure {
			streamedResult.Status = common.ChatStreamStatusError
			callback(*streamedResult)
			return
		}

		// load_tools expands only this chat loop's visible tool set; the global
		// registry remains the discovery source and is not mutated.
		opts.Tools = ai.AppendRequestedTools(opts.Tools, streamedResult.ToolCalls)

		// Append the assistant message so the model sees its own response
		// in the next iteration. Without this the model may repeat itself
		// because it has no memory of what it already said.
		conversations = append(conversations, common.Conversation{
			Id:             fmt.Sprintf("%s-assistant", modelCallId),
			ProviderOutput: streamedResult.ProviderOutput,
			Role:           common.ConversationRoleAssistant,
			Text:           streamedResult.Data,
			Reasoning:      streamedResult.Reasoning,
			Timestamp:      util.GetSystemTimestamp(),
		})

		// Append tool results as tool-role conversations so the next iteration
		// shows the model what each tool returned.
		conversations = append(conversations, buildToolConversations(streamedResult)...)

		// Sync this iteration's tool results to the UI before looping.
		callback(*streamedResult)
	}

	limitMessage := fmt.Sprintf("chat loop exceeded max iterations (%d)", policy.MaxIterations)
	opts.DebugTrace.AppendEvent(common.AIChatDebugEvent{
		Type:      common.AIChatDebugEventModelCallError,
		Name:      debugTraceName,
		Iteration: policy.MaxIterations,
		CallId:    fmt.Sprintf("%s-%d", debugTraceName, policy.MaxIterations),
		Model:     model,
		Status:    string(common.ChatStreamStatusError),
		Error:     limitMessage,
	})
	callback(common.ChatStreamData{
		Status:                common.ChatStreamStatusError,
		Data:                  limitMessage,
		ToolCalls:             []common.ToolCallInfo{},
		IterationLimitReached: true,
	})
}

// drainStream consumes a provider stream until it either reaches the Streamed
// status (returning the aggregated result) or hits a terminal error. Streaming
// chunks are forwarded to the callback as they arrive.
func (a *APIImpl) drainStream(ctx context.Context, stream ai.ChatStream, callback common.ChatStreamFunc, tools []common.Tool) (*common.ChatStreamData, error) {
	noContentCount := 0
	for {
		streamResult, streamErr := stream.Receive(ctx)
		if streamErr != nil {
			if streamErr == ai.ChatStreamNoContentErr {
				noContentCount++
				if noContentCount > 10 {
					return nil, fmt.Errorf("too many empty stream retries")
				}
				time.Sleep(200 * time.Millisecond)
				continue
			}
			return nil, streamErr
		}

		a.applyStartTimeIfAbsent(&streamResult)
		ai.AnnotateToolCalls(streamResult.ToolCalls, tools)

		if streamResult.Status == common.ChatStreamStatusStreaming {
			callback(streamResult)
			continue
		}

		if streamResult.Status == common.ChatStreamStatusStreamed {
			return &streamResult, nil
		}
	}
}

// executeToolCalls runs every tool call in streamedResult concurrently and
// reports per-call status updates to the callback. Returns true when all calls
// succeeded. Honors LoopPolicy.MaxRetries for repeated same-name failures.
func (a *APIImpl) executeToolCalls(ctx context.Context, streamedResult *common.ChatStreamData, options common.ChatOptions, callback common.ChatStreamFunc, iteration int, parentCallId string) bool {
	streamedResult.Status = common.ChatStreamStatusRunningToolCall
	ai.AnnotateToolCalls(streamedResult.ToolCalls, options.Tools)

	var sw sync.WaitGroup
	retryCounts := make(map[string]int)

	for toolCallIndex, toolCall := range streamedResult.ToolCalls {
		tool, ok := findVisibleTool(options.Tools, toolCall.Name)
		if !ok {
			options.DebugTrace.AppendEvent(common.AIChatDebugEvent{
				Type:         common.AIChatDebugEventToolCallStarted,
				Name:         "tool_call",
				Iteration:    iteration,
				CallId:       toolCall.Id,
				ParentCallId: parentCallId,
				Status:       string(toolCall.Status),
				ToolCallInfo: &toolCall,
			})
			util.GetLogger().Error(ctx, "AI: requested tool is not available in this chat step")
			util.GetLogger().Debug(ctx, fmt.Sprintf("AI: tool not available in this chat step: %s", toolCall.Name))
			streamedResult.ToolCalls[toolCallIndex].Status = common.ToolCallStatusSucceeded
			streamedResult.ToolCalls[toolCallIndex].Response = fmt.Sprintf("tool %q is not loaded; call load_tools first", toolCall.Name)
			streamedResult.ToolCalls[toolCallIndex].EndTimestamp = util.GetSystemTimestamp()
			failedToolCall := streamedResult.ToolCalls[toolCallIndex]
			options.DebugTrace.AppendEvent(common.AIChatDebugEvent{
				Type:         common.AIChatDebugEventToolCallFinished,
				Name:         "tool_call",
				Iteration:    iteration,
				CallId:       failedToolCall.Id,
				ParentCallId: parentCallId,
				Status:       string(failedToolCall.Status),
				ToolCallInfo: &failedToolCall,
			})
			continue
		}

		sw.Add(1)
		util.Go(ctx, "ai tool call execution", func() {
			defer sw.Done()
			a.runSingleToolCall(ctx, tool, streamedResult, toolCallIndex, options, callback, retryCounts, iteration, parentCallId)
		}, func() {
			defer sw.Done()
			util.GetLogger().Error(ctx, fmt.Sprintf("AI: tool execution panicked: source=%s", tool.Source))
			streamedResult.ToolCalls[toolCallIndex].Status = common.ToolCallStatusFailed
			streamedResult.ToolCalls[toolCallIndex].Response = "tool execution failed with panic"
			streamedResult.ToolCalls[toolCallIndex].EndTimestamp = util.GetSystemTimestamp()
			failedToolCall := streamedResult.ToolCalls[toolCallIndex]
			options.DebugTrace.AppendEvent(common.AIChatDebugEvent{
				Type:         common.AIChatDebugEventToolCallFinished,
				Name:         "tool_call",
				Iteration:    iteration,
				CallId:       failedToolCall.Id,
				ParentCallId: parentCallId,
				Status:       string(failedToolCall.Status),
				ToolCallInfo: &failedToolCall,
			})
			callback(*streamedResult)
		})
	}

	sw.Wait()

	return !lo.SomeBy(streamedResult.ToolCalls, func(tc common.ToolCallInfo) bool {
		return tc.Status == common.ToolCallStatusFailed
	})
}

// findVisibleTool enforces the per-step tool boundary advertised to the model.
func findVisibleTool(tools []common.Tool, name string) (common.Tool, bool) {
	for _, tool := range tools {
		if tool.Name == name {
			return tool, true
		}
	}
	return common.Tool{}, false
}

// runSingleToolCall invokes one tool and records its result. Failures are
// recorded as the tool-call response so the model can see them when
// RetryOnFailure is on.
func (a *APIImpl) runSingleToolCall(ctx context.Context, tool common.Tool, streamedResult *common.ChatStreamData, toolCallIndex int, options common.ChatOptions, callback common.ChatStreamFunc, retryCounts map[string]int, iteration int, parentCallId string) common.ToolResult {
	ai.ApplyToolOrigin(&streamedResult.ToolCalls[toolCallIndex], tool)
	toolCall := streamedResult.ToolCalls[toolCallIndex]
	util.GetLogger().Info(ctx, fmt.Sprintf("AI: executing tool: source=%s argumentCount=%d", tool.Source, len(toolCall.Arguments)))

	streamedResult.ToolCalls[toolCallIndex].Status = common.ToolCallStatusRunning
	runningToolCall := streamedResult.ToolCalls[toolCallIndex]
	options.DebugTrace.AppendEvent(common.AIChatDebugEvent{
		Type:         common.AIChatDebugEventToolCallStarted,
		Name:         "tool_call",
		Iteration:    iteration,
		CallId:       runningToolCall.Id,
		ParentCallId: parentCallId,
		Status:       string(runningToolCall.Status),
		ToolCallInfo: &runningToolCall,
	})
	callback(*streamedResult)

	toolResponse, toolErr := tool.Callback(ctx, toolCall.Arguments)
	if toolErr != nil {
		util.GetLogger().Info(ctx, fmt.Sprintf("AI: tool returned error (still counts as a result): %T", toolErr))
		// Allow a few retries for transient failures within the same iteration.
		retryCounts[tool.Name]++
		if retryCounts[tool.Name] < options.LoopPolicy.MaxRetries {
			toolResponse, toolErr = tool.Callback(ctx, toolCall.Arguments)
		}
	}
	// Any response from the tool — even an error message like "file not found"
	// or "permission denied" — is a valid result. The AI can read the error
	// and self-correct. Only mark as failed when the tool crashed without
	// producing any usable output (handled by the panic recovery above).
	if toolErr != nil {
		streamedResult.ToolCalls[toolCallIndex].Status = common.ToolCallStatusSucceeded
		streamedResult.ToolCalls[toolCallIndex].Response = toolErr.Error()
	} else {
		streamedResult.ToolCalls[toolCallIndex].Status = common.ToolCallStatusSucceeded
		streamedResult.ToolCalls[toolCallIndex].Response = toolResponse.Text
	}
	streamedResult.ToolCalls[toolCallIndex].EndTimestamp = util.GetSystemTimestamp()
	finishedToolCall := streamedResult.ToolCalls[toolCallIndex]
	options.DebugTrace.AppendEvent(common.AIChatDebugEvent{
		Type:         common.AIChatDebugEventToolCallFinished,
		Name:         "tool_call",
		Iteration:    iteration,
		CallId:       finishedToolCall.Id,
		ParentCallId: parentCallId,
		Status:       string(finishedToolCall.Status),
		ToolCallInfo: &finishedToolCall,
	})
	callback(*streamedResult)
	return toolResponse
}

// hasPendingToolCalls prevents an installed agent's completed tool calls from executing twice.
func hasPendingToolCalls(calls []common.ToolCallInfo) bool {
	for _, call := range calls {
		if call.Status != common.ToolCallStatusSucceeded && call.Status != common.ToolCallStatusFailed {
			return true
		}
	}
	return false
}

// buildToolConversations turns a streamed result's tool calls into tool-role
// conversation entries so the next loop iteration presents them to the model.
func buildToolConversations(streamedResult *common.ChatStreamData) []common.Conversation {
	convs := make([]common.Conversation, 0, len(streamedResult.ToolCalls))
	for _, tc := range streamedResult.ToolCalls {
		convs = append(convs, common.Conversation{
			Id:           tc.Id,
			Role:         common.ConversationRoleTool,
			Text:         tc.Delta,
			Reasoning:    "",
			ToolCallInfo: tc,
			Timestamp:    tc.StartTimestamp,
		})
	}
	return convs
}

func (a *APIImpl) applyStartTimeIfAbsent(streamResult *common.ChatStreamData) {
	for toolCallIndex, toolCall := range streamResult.ToolCalls {
		startTime := util.GetSystemTimestamp()
		if v, ok := a.toolCallStartTimeMap.Load(toolCall.Id); ok {
			startTime = v
		} else {
			a.toolCallStartTimeMap.Store(toolCall.Id, startTime)
		}
		streamResult.ToolCalls[toolCallIndex].StartTimestamp = startTime
	}
}

// debugToolSummaries strips executable callbacks from tool definitions for trace output.
func debugToolSummaries(tools []common.Tool) []common.AIChatDebugTool {
	summaries := make([]common.AIChatDebugTool, 0, len(tools))
	for _, tool := range tools {
		server := ""
		if tool.ServerConfig != nil {
			server = tool.ServerConfig.Name
		}
		if tool.PluginName != "" {
			server = tool.PluginName
		}
		summaries = append(summaries, common.AIChatDebugTool{
			Name:        tool.Name,
			Description: tool.Description,
			Source:      tool.Source,
			Server:      server,
		})
	}
	return summaries
}

// buildDebugResponseConversations converts a streamed response into trace-friendly messages.
func buildDebugResponseConversations(parentCallId string, streamedResult *common.ChatStreamData) []common.Conversation {
	if len(streamedResult.Conversations) > 0 {
		return cloneDebugConversations(streamedResult.Conversations)
	}
	conversations := []common.Conversation{}
	if streamedResult.Data != "" || streamedResult.Reasoning != "" {
		conversations = append(conversations, common.Conversation{
			Id:        parentCallId + "-assistant",
			Role:      common.ConversationRoleAssistant,
			Text:      streamedResult.Data,
			Reasoning: streamedResult.Reasoning,
			Timestamp: util.GetSystemTimestamp(),
		})
	}
	conversations = append(conversations, buildToolConversations(streamedResult)...)
	return cloneDebugConversations(conversations)
}

// cloneDebugConversations detaches trace snapshots from mutable stream state.
func cloneDebugConversations(conversations []common.Conversation) []common.Conversation {
	cloned := make([]common.Conversation, len(conversations))
	for i, conversation := range conversations {
		cloned[i] = conversation
		cloned[i].Attachments = append([]common.AIChatAttachment(nil), conversation.Attachments...)
		cloned[i].Images = append([]common.WoxImage(nil), conversation.Images...)
		cloned[i].SkillRefs = append([]common.AISkillRef(nil), conversation.SkillRefs...)
		cloned[i].Mentions = append([]common.AIMentionRef(nil), conversation.Mentions...)
		if conversation.ToolCallInfo.Arguments != nil {
			cloned[i].ToolCallInfo.Arguments = map[string]any{}
			for key, value := range conversation.ToolCallInfo.Arguments {
				cloned[i].ToolCallInfo.Arguments[key] = value
			}
		}
	}
	return cloned
}

func (a *APIImpl) OnMRURestore(ctx context.Context, callback func(ctx context.Context, mruData MRUData) (*QueryResult, error)) {
	if !a.pluginInstance.Metadata.IsSupportFeature(MetadataFeatureMRU) {
		a.Log(ctx, LogLevelError, "plugin has no access to MRU feature")
		return
	}

	a.pluginInstance.callbacksMu.Lock()
	a.pluginInstance.MRURestoreCallbacks = append(a.pluginInstance.MRURestoreCallbacks, callback)
	a.pluginInstance.callbacksMu.Unlock()
}

func (a *APIImpl) UpdateResult(ctx context.Context, result UpdatableResult) bool {
	// Resolve the producer and query together. Stable result IDs can occur in different windows.
	manager := GetPluginManager()
	cache, found := manager.resultStore.findWithContext(ctx, result.Id)
	if !found || cache.PluginInstance != a.pluginInstance {
		return false
	}
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, cache.Query.SessionId), cache.Query.Id)
	if _, command, err := WebViewScriptUpdate(result.Preview); command && (err != nil || !IsInlineWebViewPreview(cache.Result.Preview)) {
		return false
	}
	var previousPreview *WoxPreview
	if result.Preview != nil && result.Preview.PreviewType == WoxPreviewTypeWoxView {
		previousPreview = cache.previewSnapshot.Load()
	}
	polishedResult := manager.polishCachedResultUpdate(ctx, cache, result)
	success := GetPluginManager().GetUI().UpdateResult(ctx, polishedResult)
	if !success && previousPreview != nil && polishedResult.Preview != nil && cache.previewSnapshot.CompareAndSwap(polishedResult.Preview, previousPreview) {
		// A rejected tree must not become the callback owner in Core's result cache.
		cache.Result.Preview = *previousPreview
	}
	return success
}

// UpdatePluginPreview delegates ownership and document validation to the active launcher.
func (a *APIImpl) UpdatePluginPreview(ctx context.Context, option UpdatePluginPreviewOption) UpdatePluginPreviewResult {
	if util.GetContextSessionId(ctx) == "" {
		return UpdatePluginPreviewResult{}
	}
	if ui, ok := GetPluginManager().GetUI().(interface {
		UpdatePluginPreview(context.Context, string, UpdatePluginPreviewOption) UpdatePluginPreviewResult
	}); ok {
		return ui.UpdatePluginPreview(ctx, a.pluginInstance.Metadata.Id, option)
	}
	return UpdatePluginPreviewResult{}
}

// UpdatePluginPreviewData delegates the scoped update to the active launcher.
func (a *APIImpl) UpdatePluginPreviewData(ctx context.Context, option UpdatePluginPreviewDataOption) UpdatePluginPreviewDataResult {
	if util.GetContextSessionId(ctx) == "" || option.WoxViewID == "" || option.WoxViewNodeKey == "" {
		return UpdatePluginPreviewDataResult{}
	}
	if ui, ok := GetPluginManager().GetUI().(interface {
		UpdatePluginPreviewData(context.Context, string, UpdatePluginPreviewDataOption) UpdatePluginPreviewDataResult
	}); ok {
		return ui.UpdatePluginPreviewData(ctx, a.pluginInstance.Metadata.Id, option)
	}
	return UpdatePluginPreviewDataResult{}
}

// RemoveResult removes only this plugin's result from the query that produced it.
func (a *APIImpl) RemoveResult(ctx context.Context, option RemoveResultOption) RemoveResultResult {
	manager := GetPluginManager()
	sessionID, queryID := util.GetContextSessionId(ctx), util.GetContextQueryId(ctx)
	var cache *QueryResultCache
	var found bool
	if sessionID != "" {
		cache, found = manager.resultStore.findInSession(sessionID, queryID, option.ResultId)
	} else if queryID == "" {
		cache, found = manager.resultStore.findByID(option.ResultId)
	}
	if !found || cache.PluginInstance != a.pluginInstance {
		return RemoveResultResult{}
	}
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, cache.Query.SessionId), cache.Query.Id)
	if !manager.GetUI().RemoveResult(ctx, option) {
		return RemoveResultResult{}
	}
	if set, ok := manager.resultStore.getQuery(cache.Query.SessionId, cache.Query.Id); ok {
		set.Results.Compute(option.ResultId, func(current *QueryResultCache, exists bool) (*QueryResultCache, bool) {
			return current, exists && current != cache
		})
	}
	return RemoveResultResult{Success: true}
}

func (a *APIImpl) PushResults(ctx context.Context, query Query, results []QueryResult) bool {
	if query.Id == "" {
		a.Log(ctx, LogLevelWarning, "PushResults ignored: query id is empty")
		return false
	}
	if query.SessionId == "" {
		a.Log(ctx, LogLevelWarning, "PushResults ignored: session id is empty")
		return false
	}
	if util.GetContextSessionId(ctx) == "" {
		ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, query.SessionId), query.Id)
	}
	manager := GetPluginManager()
	if ctx.Err() != nil {
		return false
	}
	if latest, ok := manager.presentation.latestSessionQueries.Load(query.SessionId); ok && latest != query.Id {
		return false
	}
	set, ok := manager.resultStore.getQuery(query.SessionId, query.Id)
	if ok {
		select {
		case <-set.queryDone:
			return false
		default:
		}
		if set.timedOutPlugins.Exist(a.pluginInstance.Metadata.Id) {
			return false
		}
	}

	// Only this batch has been offered to the UI. The cache can already contain
	// other plugins' results that have not reached the query runner yet.
	layout := manager.getCachedLayoutForPluginQuery(ctx, a.pluginInstance, query)
	payload := PushResultsPayload{QueryId: query.Id, Results: make([]QueryResultUI, len(results))}
	for i := range results {
		polished := manager.PolishResult(ctx, a.pluginInstance, query, layout, results[i])
		payload.Results[i] = polished.ToUI()
	}
	accepted := manager.GetUI().PushResults(ctx, payload)
	if accepted && len(results) > 0 {
		manager.queryScheduler.notePluginQueryProgress(query, a.pluginInstance.Metadata.Id)
		// Streaming plugins may return an empty final response. Keep the original
		// launcher input and scope even if the host only echoed part of the query.
		if set != nil && manager.autoQueryHistory != nil {
			manager.autoQueryHistory.schedule(ctx, set.Query, QueryResponse{Results: results, Context: BuildQueryContext(set.Query, a.pluginInstance)})
		}
	}
	return accepted
}

func (a *APIImpl) GetUpdatableResult(ctx context.Context, resultId string) *UpdatableResult {
	m := GetPluginManager()
	cache, found := m.resultStore.findWithContext(ctx, resultId)
	if !found || cache.PluginInstance != a.pluginInstance {
		return nil
	}
	return updatableResultFromCache(cache)
}

func (a *APIImpl) IsVisible(ctx context.Context) bool {
	return GetPluginManager().GetUI().IsVisible(ctx)
}

func (a *APIImpl) RefreshQuery(ctx context.Context, param RefreshQueryParam) {
	GetPluginManager().GetUI().RefreshQuery(ctx, common.RefreshQueryOptions{
		PreserveSelectedIndex: param.PreserveSelectedIndex,
		SelectedResultId:      param.SelectedResultId,
	})
}

func (a *APIImpl) RefreshGlance(ctx context.Context, ids []string) {
	if a.pluginInstance == nil {
		return
	}
	GetPluginManager().GetUI().RefreshGlance(ctx, a.pluginInstance.Metadata.Id, ids)
}

func (a *APIImpl) Copy(ctx context.Context, params CopyParams) {
	if !a.pluginInstance.HasCapability(PluginCapabilityClipboardWrite) {
		a.Log(ctx, LogLevelWarning, "permission denied: clipboard_write capability not declared")
		return
	}
	if params.Type != CopyTypePlainText && params.Type != CopyTypeImage {
		return
	}
	if err := writeClipboardContent(ctx, params); err != nil {
		a.Log(ctx, LogLevelError, fmt.Sprintf("failed to write clipboard: %s", diagnostic.ErrorKind(err)))
	}
}

// writeClipboardContent shares the clipboard formats and image handling between Copy and Paste.
func writeClipboardContent(ctx context.Context, params CopyParams) error {
	return writeClipboardContentWithWriter(ctx, params, nil)
}

// writeClipboardContentWithWriter writes clipboard content through writer, defaulting to
// a zero-value ConditionalWriter (expectedSeq == 0, unconditional write) when writer is nil.
func writeClipboardContentWithWriter(ctx context.Context, params CopyParams, writer *clipboard.ConditionalWriter) error {
	if writer == nil {
		writer = &clipboard.ConditionalWriter{}
	}
	switch params.Type {
	case CopyTypePlainText:
		return writer.WriteText(params.Text)
	case CopyTypeImage:
		if params.WoxImage == nil {
			return fmt.Errorf("clipboard image is required")
		}
		if params.WoxImage.IsAnimatedGif() {
			path, cleanup, err := params.WoxImage.ResolveAnimatedGIFPath(ctx)
			if err != nil {
				return fmt.Errorf("resolve animated GIF: %w", err)
			}
			defer cleanup()
			return writer.WriteAnimatedGIF(path)
		}
		img, err := params.WoxImage.ToImageWithContext(ctx)
		if err != nil {
			return fmt.Errorf("decode clipboard image: %w", err)
		}
		return writer.Write(&clipboard.ImageData{Image: img})
	default:
		return fmt.Errorf("unsupported clipboard content type %q", params.Type)
	}
}

func (a *APIImpl) Screenshot(ctx context.Context, option ScreenshotOption) ScreenshotResult {
	if util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
		return ScreenshotResult{ErrMsg: util.ErrRequiresInteraction.Error()}
	}
	if !a.pluginInstance.HasCapability(PluginCapabilityScreenshot) {
		return ScreenshotResult{ErrMsg: "permission denied: screenshot capability not declared"}
	}
	request := common.DefaultCaptureScreenshotRequest()
	// Plugin screenshots return a saved file path and leave clipboard handling to the caller.
	request.Output = "file"
	// Screenshot API options are translated in core where the plugin caller is known. Keeping UI
	// on a request-only contract avoids making the UI infer SDK defaults from plugin runtime details.
	request.HideAnnotationToolbar = option.HideAnnotationToolbar
	request.AutoConfirm = option.AutoConfirm
	if !a.pluginInstance.IsSystemPlugin {
		// Third-party screenshot callers need a visible identity marker in the floating toolbox.
		// The UI cannot reliably infer the plugin from the generic CaptureScreenshot method,
		// so core resolves the metadata icon here and sends only the render-ready WoxImage.
		callerIcon := a.pluginInstance.Metadata.GetIconOrDefault(a.pluginInstance.PluginDirectory, icons.Get(icons.BrandWox))
		request.CallerIcon = &callerIcon
	}

	result, err := GetPluginManager().GetUI().CaptureScreenshot(ctx, request)
	if err != nil {
		return ScreenshotResult{
			Success: false,
			ErrMsg:  err.Error(),
		}
	}

	switch result.Status {
	case common.CaptureScreenshotStatusCompleted:
		if result.ScreenshotPath == "" {
			return ScreenshotResult{
				Success: false,
				ErrMsg:  "screenshot completed without an export path",
			}
		}

		return ScreenshotResult{
			Success:        true,
			ScreenshotPath: result.ScreenshotPath,
			ErrMsg:         result.ClipboardWarningMessage,
		}
	case common.CaptureScreenshotStatusCancelled:
		return ScreenshotResult{
			Success: false,
			ErrMsg:  "cancelled",
		}
	case common.CaptureScreenshotStatusFailed:
		errMsg := result.ErrorMessage
		if errMsg == "" {
			errMsg = "screenshot session failed"
		}
		return ScreenshotResult{
			Success: false,
			ErrMsg:  errMsg,
		}
	default:
		return ScreenshotResult{
			Success: false,
			ErrMsg:  fmt.Sprintf("unexpected screenshot status: %s", result.Status),
		}
	}
}

// GetThemeColors maps the active Wox theme to opaque HTML-safe colors.
func (a *APIImpl) GetThemeColors(ctx context.Context, _ GetThemeColorsOption) GetThemeColorsResult {
	ui := GetPluginManager().GetUI()
	if ui == nil {
		return themeColorsResult(common.Theme{}.PluginColors())
	}
	theme := ui.GetCurrentTheme(ctx)
	result := themeColorsResult(theme.PluginColors())
	a.Log(ctx, LogLevelDebug, fmt.Sprintf("theme colors themeId=%s dark=%t background=%s text=%s", theme.ThemeId, result.Dark, result.Background, result.Text))
	return result
}

func themeColorsResult(colors common.ThemePluginColors) GetThemeColorsResult {
	return GetThemeColorsResult{
		Background:    colors.Background,
		Text:          colors.Text,
		SecondaryText: colors.SecondaryText,
		Border:        colors.Border,
		Accent:        colors.Accent,
		AccentText:    colors.AccentText,
		Selection:     colors.Selection,
		Dark:          colors.Dark,
	}
}

// GetCacheFolder returns this plugin's cache directory, creating it if needed.
func (a *APIImpl) GetCacheFolder(ctx context.Context) string {
	if a.pluginInstance == nil {
		return ""
	}
	// Sandboxed plugins have no filesystem access; Core writes their cache through HttpFetch.
	if a.pluginInstance.IsSandboxed() {
		return ""
	}

	folder, err := util.GetLocation().EnsurePluginCacheDirectory(a.pluginInstance.Metadata.Id)
	if err != nil {
		a.Log(ctx, LogLevelError, fmt.Sprintf("failed to create plugin cache folder: %s", diagnostic.ErrorKind(err)))
		return ""
	}
	return folder
}

func NewAPI(instance *Instance) API {
	return &APIImpl{
		pluginInstance:       instance,
		toolCallStartTimeMap: util.NewHashMap[string, int64](),
	}
}
