package contract

import (
	"context"

	"wox/cloudsync"
	"wox/common"
	"wox/plugin"
)

// Position describes the launcher window origin chosen by core policy.
type Position struct {
	// DisplayID disambiguates Windows per-monitor logical coordinates.
	DisplayID string
	Type      string
	X         int
	Y         int
}

// ShowOptions contains the launch-time state and window behavior consumed by the Go UI.
type ShowOptions struct {
	SelectAll bool
	Position  Position
	// RememberPosition asks the launcher to store its origin when it hides.
	// Explicit window positions leave this false so they do not replace Last location.
	RememberPosition bool
	// PositionHeight is the height WindowPosition was computed for. When
	// QueryBoxAtBottom is set, the launcher keeps that implied bottom edge fixed.
	PositionHeight  int
	WindowWidth     int
	MaxResultCount  int
	QueryHistories  []common.PlainQuery
	LaunchMode      string
	StartPage       string
	HideQueryBox    bool
	HideToolbar     bool
	HideResults     bool
	HidePreviewTags bool
	// ShowPreviewTitleBar is an internal launcher control and is not part of plugin query responses.
	ShowPreviewTitleBar bool
	QueryBoxAtBottom    bool
	HideOnBlur          bool
	ShowSource          string
	// RestoreWindow identifies the source window that should regain focus after
	// this transient launcher instance is hidden.
	RestoreWindow *common.ActiveWindowSnapshot
}

// OpenInstanceOptions describes a primary handoff or an independently hosted secondary launcher.
type OpenInstanceOptions struct {
	Role         string
	InstanceName string
	Query        common.PlainQuery
	Show         ShowOptions
}

// InstanceToggleResult reports how an existing named secondary instance handled a toggle trigger.
type InstanceToggleResult string

const (
	// InstanceToggleResultOpen indicates no visible instance handled the trigger, so the caller should open or refresh it.
	InstanceToggleResultOpen InstanceToggleResult = "open"
	// InstanceToggleResultHidden indicates a focused visible instance was hidden or closed.
	InstanceToggleResultHidden InstanceToggleResult = "hidden"
	// InstanceToggleResultFocused indicates an unfocused visible instance was raised and focused in place.
	InstanceToggleResultFocused InstanceToggleResult = "focused"
)

// View is the typed boundary used by core to update the embedded UI.
type View interface {
	SessionID() string
	Show(ctx context.Context, options ShowOptions) error
	Hide(ctx context.Context) error
	Toggle(ctx context.Context, options ShowOptions) error
	OpenInstance(ctx context.Context, options OpenInstanceOptions) error
	ToggleVisibleInstance(ctx context.Context, instanceName string, focusIfUnfocused bool) (InstanceToggleResult, error)
	ChangeQuery(ctx context.Context, query common.PlainQuery) error
	RefreshQuery(ctx context.Context, options common.RefreshQueryOptions) error
	RefreshGlance(ctx context.Context, pluginID string, ids []string) error
	RecordHotkey(ctx context.Context, hotkey string, kind string) error
	ChangeTheme(ctx context.Context, theme common.Theme) error
	OpenSetting(ctx context.Context, windowContext common.SettingWindowContext) error
	FocusSetting(ctx context.Context) error
	OpenOnboarding(ctx context.Context) error
	OpenWrapped(ctx context.Context, year int) error
	OpenMacOSPermissionFlow(ctx context.Context, permissionType string) error
	Confirm(ctx context.Context, option common.ConfirmOption) bool
	ShowToolbarMessage(ctx context.Context, message plugin.ToolbarMsgUI) error
	ClearToolbarMessage(ctx context.Context, toolbarMessageID string) error
	ShowSystemToolbarMessage(ctx context.Context, message common.SystemToolbarMsg) error
	ClearSystemToolbarMessage(ctx context.Context, id string) error
	UpdateAttentionUnreadCount(ctx context.Context, unreadCount int) error
	SendChatResponse(ctx context.Context, chat common.AIChatData) error
	RemoveChat(ctx context.Context, chatID string) error
	ReloadChatResources(ctx context.Context, resourceName string) error
	SendAIQuestion(ctx context.Context, questionID string, question string, options []common.AIQuestionOption) error
	ReloadSettingPlugins(ctx context.Context) error
	ReloadSetting(ctx context.Context) error
	ReloadSettingThemes(ctx context.Context) error
	CloudSyncProgressChanged(ctx context.Context, progress cloudsync.CloudSyncProgress) error
	RefreshAccountStatus(ctx context.Context) error
	UpdateResult(ctx context.Context, result plugin.UpdatableResult) (bool, error)
	RemoveResult(ctx context.Context, option plugin.RemoveResultOption) (bool, error)
	PushResults(ctx context.Context, payload plugin.PushResultsPayload) (bool, error)
	ToggleRecordingMode(ctx context.Context) (bool, error)
	ToggleRepaintDebugMode(ctx context.Context) (string, error)
	PickFiles(ctx context.Context, params common.PickFilesParams) ([]string, error)
	CaptureScreenshot(ctx context.Context, request common.CaptureScreenshotRequest) (common.CaptureScreenshotResult, error)
	WriteClipboardImageFile(ctx context.Context, filePath string) error
}
