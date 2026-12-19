package dto

import (
	"wox/common"
	"wox/i18n"
	"wox/setting"
)

type WoxSettingDto struct {
	EnableAutostart           bool
	MainHotkey                string
	SelectionHotkey           string
	ActionPanelHotkey         string
	IgnoreHotkeysOnFullscreen bool
	IgnoredHotkeyApps         []setting.IgnoredHotkeyApp
	LogLevel                  string
	UsePinYin                 bool
	SwitchInputMethodABC      bool
	HideOnStart               bool
	// OnboardingFinished is sent with the regular settings DTO so UI can
	// update the guide completion flag through the existing key-value API and
	// avoid a separate first-run state endpoint.
	OnboardingFinished     bool
	HideOnLostFocus        bool
	ShowTray               bool
	LangCode               i18n.LangCode
	QueryHotkeys           []setting.QueryHotkey
	QueryAliases           []setting.QueryAlias
	TrayQueries            []setting.TrayQuery
	LaunchMode             setting.LaunchMode
	StartPage              setting.StartPage
	AIProviders            []setting.AIProvider
	AIMCPServers           []common.AIChatMCPServerConfig
	AISkills               []common.Skill
	AIDisabledBuiltinTools []string
	HttpProxyEnabled       bool
	HttpProxyUrl           string
	ShowPosition           setting.PositionType
	IsLinuxWaylandSession  bool
	// IsEvdevReadAvailable reports whether evdev keyboard devices are readable
	// (user is in the 'input' group). UI uses this to decide whether to
	// show the Wayland double-modifier hotkey guidance prompt.
	IsEvdevReadAvailable      bool
	EnableAutoBackup          bool
	EnableAutoUpdate          bool
	ReleaseChannel            setting.ReleaseChannel
	EnableAnonymousUsageStats bool
	EnablePrivacyMode         bool
	EnableOfflineMode         bool
	CustomPythonPath          string
	CustomNodejsPath          string
	CloudSyncServerUrl        string
	CloudSyncDisabledPlugins  []string

	// UI related
	AppWidth       int
	MaxResultCount int
	// UiDensity is a compact enum rather than per-control dimensions because
	// backend window sizing and UI rendering both derive their local
	// metrics from the same four scale buckets.
	UiDensity                 setting.UiDensity
	ThemeId                   string
	AppFontFamily             string
	HolidayDecorations        bool
	ShowHomepageResults       bool
	HomepageMaxResultCount    int
	EnableQueryCompletionHint bool
	EnableGlance              bool
	PrimaryGlance             setting.GlanceRef
	// HideGlanceIcon is kept beside the Glance selection because UI needs
	// it with the rest of the UI settings to render the query-box accessory.
	HideGlanceIcon bool

	// Debug display switches are only shown by the dev UI, but the DTO keeps
	// them beside other settings so backend tail rendering and UI toggles
	// stay synchronized through the existing settings API.
	ShowScoreTail                      bool
	ShowPerformanceTail                bool
	ShowPerformanceTailBatch           bool
	ShowPerformanceTailPluginQuery     bool
	ShowPerformanceTailBackendPrepared bool
	ShowPerformanceTailUiReceived      bool
	DebugHolidayDecoration             string
	DebugHomepageHighlight             string
	DisableQueryHotkeySuggestions      bool
	DebugQueryShortcuts                bool
}
