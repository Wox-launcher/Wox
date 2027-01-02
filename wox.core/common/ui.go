package common

import (
	"context"
	"wox/util/selection"
)

type ShowSource string

const (
	ShowSourceDefault     ShowSource = "default"
	ShowSourceMainHotkey  ShowSource = "main_hotkey"
	ShowSourceQueryHotkey ShowSource = "query_hotkey"
	ShowSourceSelection   ShowSource = "selection"
	ShowSourceTrayQuery   ShowSource = "tray_query"
	ShowSourceQuickJump   ShowSource = "quickjump"
	// ShowSourceDeeplink marks a query injected by a wox:// URL so Fresh launch
	// mode cannot wipe it and replace it with the empty-query start page.
	ShowSourceDeeplink ShowSource = "deeplink"
	// ShowSourceDesktopWidget marks a launcher reveal triggered by a desktop widget
	// action calling ChangeQuery so Fresh launch mode preserves the injected query.
	ShowSourceDesktopWidget ShowSource = "desktop_widget"
)

type PlainQuery struct {
	QueryId        string
	QueryType      string     // see plugin.QueryType
	QueryHint      *QueryHint `json:",omitempty"`
	QueryText      string
	QuerySelection selection.Selection
	// QueryScope pins routing to an allowlist of plugins. Empty means default
	// keyword / selection-feature routing. Orthogonal to QueryType.
	// Core-internal only; not exposed through the public plugin SDK.
	QueryScope QueryScope
	// QueryRefinements carries selected secondary controls from the UI. The
	// public transport stays a simple string map; multi-select refinements use a
	// comma-separated value that plugins can decode with shared helpers.
	QueryRefinements map[string]string
	// ContextData carries hidden query-scoped data between plugin-driven query
	// changes and the plugin that handles the resulting query.
	ContextData ContextData
}

var DefaultSettingWindowContext = SettingWindowContext{Path: "/"}

type SettingWindowSource string

const (
	// SettingWindowSourceDefault keeps the setting page tied to the launcher flow.
	// It is the safe default for query-result actions and plugin-initiated opens.
	SettingWindowSourceDefault SettingWindowSource = "default"
	// SettingWindowSourceTray marks settings opened from the tray/menu-bar menu,
	// where Escape should close the management window instead of restoring query UI.
	SettingWindowSourceTray SettingWindowSource = "tray"
)

// SettingWindowContext carries both the target settings page and the opener source.
// The source is explicit because native visibility is not a reliable proxy for
// whether settings came from the launcher or from the tray/menu-bar entry.
type SettingWindowContext struct {
	Path   string
	Param  string
	Source SettingWindowSource
}

func (c PlainQuery) IsEmpty() bool {
	return c.QueryHint == nil && c.QueryText == "" && c.QuerySelection.String() == "" && c.QueryScope.IsEmpty()
}

func (c PlainQuery) String() string {
	if c.QueryText != "" {
		return c.QueryText
	}
	if selectionText := c.QuerySelection.String(); selectionText != "" {
		return selectionText
	}
	// Empty-text scoped input still needs a history/display identity.
	if !c.QueryScope.IsEmpty() {
		return c.QueryScope.Identity()
	}
	return ""
}

// RefreshQueryOptions chooses which row stays selected after the current query runs again.
type RefreshQueryOptions struct {
	PreserveSelectedIndex bool
	// SelectedResultId reselects the result with this id. Empty keeps the index behavior.
	SelectedResultId string
	// ExpectedQueryId guards an asynchronous refresh against a newer query.
	ExpectedQueryId string
	// ContextData supplements the outgoing query for this refresh only.
	ContextData ContextData
}

// ui methods that can be invoked by plugins
// because the golang recycle dependency issue, we can't use UI interface directly from plugin, so we need to define a new interface here
type UI interface {
	ChangeQuery(ctx context.Context, query PlainQuery)
	RefreshQuery(ctx context.Context, options RefreshQueryOptions)
	HideApp(ctx context.Context)
	ShowApp(ctx context.Context, showContext ShowContext)
	ToggleApp(ctx context.Context, showContext ShowContext)
	OpenWoxInstance(ctx context.Context, request OpenWoxInstanceRequest)
	RecordHotkey(ctx context.Context, hotkey string, kind string)
	OpenSettingWindow(ctx context.Context, windowContext SettingWindowContext)
	OpenOnboardingWindow(ctx context.Context)
	OpenWrappedWindow(ctx context.Context, year int)
	OpenMacOSPermissionFlow(ctx context.Context, permissionType string)
	PickFiles(ctx context.Context, params PickFilesParams) []string
	CaptureScreenshot(ctx context.Context, request CaptureScreenshotRequest) (CaptureScreenshotResult, error)
	// WriteClipboardImageFile asks the UI process to write an image file using its native clipboard owner.
	WriteClipboardImageFile(ctx context.Context, filePath string) error
	GetActiveWindowSnapshot(ctx context.Context) ActiveWindowSnapshot
	GetAllThemes(ctx context.Context) []Theme
	GetCurrentTheme(ctx context.Context) Theme
	ChangeTheme(ctx context.Context, theme Theme)
	InstallTheme(ctx context.Context, theme Theme)
	UninstallTheme(ctx context.Context, theme Theme)
	RestoreTheme(ctx context.Context)
	ShowToast(ctx context.Context, msg ToastMsg)
	UpdateAttentionUnreadCount(ctx context.Context, unreadCount int)
	Confirm(ctx context.Context, option ConfirmOption) bool
	ShowToolbarMsg(ctx context.Context, msg ToolbarMsgUI)
	ClearToolbarMsg(ctx context.Context, toolbarMsgId string)
	ShowSystemToolbarMsg(ctx context.Context, msg SystemToolbarMsg)
	ClearSystemToolbarMsg(ctx context.Context, id string)
	// UpdateResult updates a result that is currently displayed in the UI.
	// Returns true if the result was successfully updated (still visible in UI).
	// Returns false if the result is no longer visible (caller should stop updating).
	// The result parameter should be plugin.UpdatableResult, but we use interface{} to avoid circular dependency.
	UpdateResult(ctx context.Context, result interface{}) bool
	// RemoveResult removes a visible plugin result. The payload is plugin.RemoveResultOption.
	RemoveResult(ctx context.Context, option interface{}) bool
	// PushResults pushes additional results for the current query.
	// Returns true if results were accepted by UI, false if query is no longer active.
	// The payload should be plugin.PushResultsPayload, but we use interface{} to avoid circular dependency.
	PushResults(ctx context.Context, payload interface{}) bool
	// IsVisible reports primary-launcher visibility when session id is empty,
	// or the named session when one is present. Used for refresh gating and
	// in-app notification routing.
	IsVisible(ctx context.Context) bool
	IsPrimarySession(sessionID string) bool
	HasAnyVisibleSession() bool

	// AI chat plugin related methods
	SendChatResponse(ctx context.Context, chatData AIChatData)
	// RemoveChat drops a chat that no longer exists in storage, such as one deleted on another
	// device, from the history list and from the active view if it is open.
	RemoveChat(ctx context.Context, chatID string)
	ReloadChatResources(ctx context.Context, resouceName string)
	SendAIQuestion(ctx context.Context, questionId string, question string, options []AIQuestionOption)

	// ReloadSettingPlugins asks the UI to refresh plugin lists.
	ReloadSettingPlugins(ctx context.Context)

	// ReloadSetting asks the UI to reload Wox settings from backend.
	ReloadSetting(ctx context.Context)

	// ReloadSettingThemes asks the UI to refresh theme lists.
	ReloadSettingThemes(ctx context.Context)

	// CloudSyncProgressChanged pushes transient sync progress to the settings UI.
	CloudSyncProgressChanged(ctx context.Context, progress any)

	// RefreshGlance asks the UI to pull the latest Global Glance items. The
	// backend sends ids only; UI still applies user slot settings before rendering.
	RefreshGlance(ctx context.Context, pluginId string, ids []string)
}

type ActiveWindowSnapshot struct {
	// QueryVariables is an immutable snapshot captured before the launcher takes focus.
	QueryVariables map[string]string `json:"-"`
	Name           string            // active window name before wox is activated
	Pid            int               // active window pid before wox is activated
	// WindowId identifies the exact top-level window captured before Wox is activated.
	// Pid is process-scoped, so it cannot distinguish multiple windows owned by the same app.
	// Windows stores the top-level HWND as a decimal string; macOS stores the CGWindowID from the focused AX window.
	WindowId         string
	Icon             WoxImage // active window icon before wox is activated
	IsOpenSaveDialog bool     // is active window open/save dialog before wox is activated
	// IsOpenSaveDialogSelectFolder is true only when the dialog is folder-only.
	// It implies IsOpenSaveDialog; uncertain dialogs stay false to avoid hiding files.
	IsOpenSaveDialogSelectFolder bool
}

type ShowContext struct {
	SelectAll       bool
	HideQueryBox    bool
	HideToolbar     bool
	HideResults     bool
	HidePreviewTags bool
	// ShowPreviewTitleBar is an internal launcher control for full preview windows.
	ShowPreviewTitleBar bool
	QueryBoxAtBottom    bool
	HideOnBlur          bool
	ShowSource          ShowSource
	// RestoreWindow identifies the source window that should regain focus after
	// this transient launcher instance is hidden.
	RestoreWindow *ActiveWindowSnapshot
	// ActivationStartedAt carries the original hotkey callback timestamp to the
	// UI. The bridge acknowledgement arrives before the native window is visible,
	// so visibility diagnostics must finish in the UI.
	ActivationStartedAt int64

	WindowPosition *WindowPosition
	// WindowPositionHeight is the window height used when WindowPosition was
	// computed. Bottom-anchored launchers (explorer/tray) need it so later shows
	// can keep the same bottom edge while result height changes.
	WindowPositionHeight int
	TrayAnchor           *TrayAnchor
	WindowWidth          int
	MaxResultCount       int
}

type WoxInstanceRole string

const (
	WoxInstanceRolePrimary   WoxInstanceRole = "primary"
	WoxInstanceRoleSecondary WoxInstanceRole = "secondary"
)

// OpenWoxInstanceRequest opens or reuses an independently hosted launcher session.
type OpenWoxInstanceRequest struct {
	Role         WoxInstanceRole
	InstanceName string
	Query        PlainQuery
	ShowApp      ShowContext
}

type WindowPosition struct {
	X int
	Y int
	// DisplayID identifies the monitor whose logical coordinates X and Y use.
	DisplayID string
}

type TrayAnchor struct {
	WindowX    int
	Bottom     int
	ScreenRect WindowRect
}

type WindowRect struct {
	X      int
	Y      int
	Width  int
	Height int
}

type PickFilesParams struct {
	IsDirectory bool
}

type CaptureScreenshotStatus string

const (
	CaptureScreenshotStatusCompleted CaptureScreenshotStatus = "completed"
	CaptureScreenshotStatusCancelled CaptureScreenshotStatus = "cancelled"
	CaptureScreenshotStatusFailed    CaptureScreenshotStatus = "failed"
)

// ScreenshotRect keeps screenshot geometry in logical desktop coordinates.
// The UI workspace uses this rect shape for selection, display bounds, and export metadata
// so Go can forward one stable contract without depending on platform-specific geometry types.
type ScreenshotRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// CaptureScreenshotRequest defines the single v1 screenshot workflow that the system plugin supports.
// We keep the request explicit instead of inferring defaults in UI so both layers stay aligned
// when tests trigger the flow directly through the UI bridge.
type CaptureScreenshotRequest struct {
	// Set when the invoking launcher should disappear before the helper freezes the desktop.
	HideLauncherBeforeCapture bool `json:"-"`
	// ExportDirectory is an in-process history destination supplied by Wox-owned callers.
	ExportDirectory string `json:"-"`
	// OnClipboardReady runs on the capture worker after a successful clipboard write, so callers can
	// distinguish later history or scene errors from a failure to publish the image.
	OnClipboardReady func() `json:"-"`
	// Editable scenes are opt-in for Wox-owned screenshot history, never third-party captures.
	SaveEditableScene  bool     `json:"saveEditableScene,omitempty"`
	EditScreenshotPath string   `json:"editScreenshotPath,omitempty"`
	SessionId          string   `json:"sessionId"`
	Trigger            string   `json:"trigger"`
	Scope              string   `json:"scope"`
	Output             string   `json:"output"`
	Tools              []string `json:"tools"`
	ExportFilePath     string   `json:"exportFilePath"`
	// HideAnnotationToolbar is an API-facing simplification for plugins that only need a selected
	// image region. The previous toolbar always exposed markup controls, which slowed down raw OCR
	// style workflows and implied annotation support the caller would ignore.
	HideAnnotationToolbar bool `json:"hideAnnotationToolbar"`
	// AutoConfirm lets capture-only plugins finish on mouse-up after a valid rectangle is selected.
	// It reuses the normal confirm/export path so file output, clipboard behavior, and cleanup stay
	// identical to an explicit confirm button press.
	AutoConfirm bool `json:"autoConfirm"`
	// AllowVideoRecording exposes the recording workflow only to trusted Wox-owned callers. The
	// zero value deliberately preserves the image-only contract used by third-party plugins.
	AllowVideoRecording bool `json:"allowVideoRecording"`
	// CallerIcon is set only by plugin-originated screenshot API calls. The previous request did not
	// carry caller identity, so UI could not visually distinguish a third-party capture from the
	// built-in Wox screenshot flow; passing the already-resolved icon keeps that decision in Go.
	CallerIcon *WoxImage `json:"callerIcon,omitempty"`
	// ExtraActions adds caller-owned buttons between the built-in record control and Cancel.
	// The editor treats them as complete actions and returns ExtraActionID; it does not interpret IDs.
	ExtraActions []ScreenshotExtraAction `json:"extraActions,omitempty"`
}

// ScreenshotExtraAction is one caller-owned button on the screenshot editor toolbar.
type ScreenshotExtraAction struct {
	ID      string `json:"id,omitempty"`
	Icon    string `json:"icon,omitempty"`
	Tooltip string `json:"tooltip,omitempty"`
}

// CaptureArtifactKind distinguishes the image compatibility path from saved video artifacts.
type CaptureArtifactKind string

const (
	CaptureArtifactKindImage CaptureArtifactKind = "image"
	CaptureArtifactKindVideo CaptureArtifactKind = "video"
)

// DisplaySnapshot describes one native capture surface that UI can render and crop from.
// The platform bridge must provide both image bytes and geometry from the same native source
// so mixed-DPI export does not drift because of mismatched coordinate systems.
type DisplaySnapshot struct {
	DisplayId        string         `json:"displayId"`
	LogicalBounds    ScreenshotRect `json:"logicalBounds"`
	PixelBounds      ScreenshotRect `json:"pixelBounds"`
	Scale            float64        `json:"scale"`
	Rotation         int            `json:"rotation"`
	ImageBytesBase64 string         `json:"imageBytesBase64"`
}

// CaptureScreenshotResult carries the exported screenshot file back to Go.
// Returning the exported file path keeps annotation state in the UI while giving
// core the saved artifact path and clipboard warning state without copying the image
// bytes back through the bridge.
type CaptureScreenshotResult struct {
	// SaveEditableScene owns detached Go data; the system plugin runs it after capture completion.
	SaveEditableScene    func() error            `json:"-"`
	EditableSceneWarning string                  `json:"editableSceneWarning,omitempty"`
	Status               CaptureScreenshotStatus `json:"status"`
	ArtifactKind         CaptureArtifactKind     `json:"artifactKind,omitempty"`
	ArtifactPath         string                  `json:"artifactPath,omitempty"`
	ScreenshotPath       string                  `json:"screenshotPath,omitempty"`
	LogicalSelectionRect *ScreenshotRect         `json:"logicalSelectionRect,omitempty"`
	// PinToScreen tells the Go screenshot plugin that UI exported the image for a pinned
	// desktop overlay. The previous completed result only described file/clipboard output, so Go had
	// no way to distinguish a normal confirmation from a toolbar pin action.
	PinToScreen bool `json:"pinToScreen,omitempty"`
	// PinOverlayShown is set when UI already opened the pinned desktop window from
	// the composited pixels. Go then skips a second file-backed overlay open.
	PinOverlayShown bool `json:"pinOverlayShown,omitempty"`
	// ClipboardWriteSucceeded stays explicit instead of overloading Status so export-success plus
	// clipboard-failure can still return a completed screenshot together with a warning.
	ClipboardWriteSucceeded bool   `json:"clipboardWriteSucceeded"`
	ClipboardWarningMessage string `json:"clipboardWarningMessage,omitempty"`
	// CopiedColor is set when the screenshot color inspector copied a value and closed without exporting an image.
	CopiedColor  string `json:"copiedColor,omitempty"`
	ErrorCode    string `json:"errorCode,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
	// ExtraActionID is set when a caller-owned toolbar button completed the capture.
	ExtraActionID string `json:"extraActionId,omitempty"`
}

func DefaultCaptureScreenshotRequest() CaptureScreenshotRequest {
	return CaptureScreenshotRequest{
		Trigger: "plugin",
		Scope:   "all_displays",
		Output:  "clipboard",
		Tools:   []string{"rect", "ellipse", "arrow", "text"},
	}
}

// ToastAction is the optional action for an internal Wox toast.
type ToastAction struct {
	Name   string
	Action func(context.Context)
}

// ToastStatus selects a fallback icon for Core notifications without explicit artwork.
type ToastStatus uint8

const (
	ToastStatusInfo ToastStatus = iota
	ToastStatusSuccess
	ToastStatusWarning
	ToastStatusError
)

// ToastMsg describes an independent, transient notification.
type ToastMsg struct {
	Status         ToastStatus
	Icon           string
	Text           string
	DisplaySeconds int // 0 uses the default toast duration.
	Action         *ToastAction
}

// SystemToolbarPriority orders independent system messages above plugin toolbar state.
type SystemToolbarPriority int

const (
	SystemToolbarPriorityFallback     SystemToolbarPriority = 0
	SystemToolbarPriorityWarning      SystemToolbarPriority = 10
	SystemToolbarPriorityConfirmation SystemToolbarPriority = 20
)

// SystemToolbarAction navigates to a core setting or a launcher query.
type SystemToolbarAction struct {
	ShowInToolbar bool
	Execute       func(context.Context) `json:"-"`
	Id            string
	Name          string
	Icon          WoxImage
	SettingsPath  string
	SettingsParam string
	QueryText     string
}

// SystemToolbarMsg describes a plugin-independent system message; zero duration stays until cleared.
type SystemToolbarMsg struct {
	Id             string
	Title          string
	Icon           WoxImage
	Priority       SystemToolbarPriority
	DisplaySeconds int
	Actions        []SystemToolbarAction
	// EmptyQueryFallback only appears in an empty search box with no active plugin toolbar message.
	EmptyQueryFallback bool
}
