package setting

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"wox/cloudsync"
	"wox/common"
	"wox/common/widget"
	"wox/i18n"
	"wox/util"
	"wox/util/locale"
	"wox/util/shell"
)

const (
	DefaultPluginIdleExitSeconds = 60
	MinPluginIdleExitSeconds     = 30
	MinDisplayResultCount        = 5
	DefaultDisplayResultCount    = 8
	MaxDisplayResultCount        = 15
	MinHomepageResultCount       = 1
	MaxHomepageResultCount       = 10
)

// NormalizePluginIdleExitSeconds keeps the idle-exit timeout at or above the supported minimum.
func NormalizePluginIdleExitSeconds(seconds int) int {
	if seconds < MinPluginIdleExitSeconds {
		return MinPluginIdleExitSeconds
	}
	return seconds
}

// Older clients can sync a limit above ten. Apply the current bounds when displaying results or settings.
func (s *WoxSetting) HomepageResultLimit() int {
	return min(MaxHomepageResultCount, max(MinHomepageResultCount, s.HomepageMaxResultCount.Get()))
}

type WoxSetting struct {
	EnableAutostart           *PlatformValue[bool]
	MainHotkey                *PlatformValue[string]
	SelectionHotkey           *PlatformValue[string]
	RefinementHotkey          *PlatformValue[string]
	ActionPanelHotkey         *PlatformValue[string] // Action Hotkey; new default primary+K, existing users keep J via migration.
	PreviewToggleHotkey       *PlatformValue[string]
	HomepageWidgetLayout      *WoxSettingValue[widget.Layout]
	DesktopWidgetLayout       *WoxSettingValue[widget.DesktopLayout]
	ClearQueryHotkey          *PlatformValue[string] // Clear Query Hotkey; empty by default (opt-in).
	RecallQueryHotkey         *PlatformValue[string]
	NavigationBindings        *WoxSettingValue[NavigationBindingMode]
	NavigationUpHotkey        *PlatformValue[string]
	NavigationDownHotkey      *PlatformValue[string]
	NavigationLeftHotkey      *PlatformValue[string]
	NavigationRightHotkey     *PlatformValue[string]
	IgnoreHotkeysOnFullscreen *PlatformValue[bool]
	IgnoredHotkeyApps         *PlatformValue[[]IgnoredHotkeyApp]
	LogLevel                  *WoxSettingValue[string]
	UsePinYin                 *WoxSettingValue[bool]
	SwitchInputMethodABC      *WoxSettingValue[bool]
	HideOnStart               *WoxSettingValue[bool]
	// OnboardingFinished records whether this user data directory has already
	// seen the first-run guide. This is independent of account age because old
	// users who never saw the guide should still get one skippable pass.
	OnboardingFinished            *WoxSettingValue[bool]
	HideOnLostFocus               *WoxSettingValue[bool]
	ShowTray                      *WoxSettingValue[bool]
	LangCode                      *WoxSettingValue[i18n.LangCode]
	QueryHotkeyUsage              *WoxSettingValue[[]QueryHotkeyUsage]
	DisableQueryHotkeySuggestions *WoxSettingValue[bool]
	QueryHotkeys                  *PlatformValue[[]QueryHotkey]
	// ResultBindings stores result-level hotkeys and aliases independently of
	// homepage MRU. PlatformValue keeps same-OS Cloud Sync. Sync apply must
	// persist the payload as-is and must not restore-validate or drop failed
	// bindings.
	ResultBindings *PlatformValue[[]ResultBinding]
	QueryAliases   *WoxSettingValue[[]QueryAlias]
	TrayQueries    *WoxSettingValue[[]TrayQuery]
	LaunchMode     *WoxSettingValue[LaunchMode]
	StartPage      *WoxSettingValue[StartPage]
	ShowPosition   *WoxSettingValue[PositionType]
	// ShowDisplay is the monitor chosen for PositionTypeSpecificScreen.
	// Display ids belong to this machine, so the value stays local.
	ShowDisplay            *WoxSettingValue[ShowDisplayTarget]
	AIProviders            *WoxSettingValue[[]AIProvider]
	AIMCPServers           *WoxSettingValue[[]common.AIChatMCPServerConfig]
	AISkills               *WoxSettingValue[[]common.Skill]
	AIDisabledBuiltinTools *WoxSettingValue[[]string]
	EnableAutoBackup       *WoxSettingValue[bool]
	EnableAutoUpdate       *WoxSettingValue[bool]
	ReleaseChannel         *WoxSettingValue[ReleaseChannel]
	CustomPythonPath       *PlatformValue[string]
	CustomNodejsPath       *PlatformValue[string]
	FileManager            *PlatformValue[shell.FileManager]

	// CloudSyncServerUrl is a local-only development override. It must not be
	// synced because each device may target a different test server.
	CloudSyncServerUrl                    *WoxSettingValue[string]
	DeveloperAPIEnabled                   *WoxSettingValue[bool]
	DeveloperAPIPort                      *WoxSettingValue[int]
	CloudSyncDisabledPlugins              *WoxSettingValue[[]string]
	CloudSyncCrossPlatformLaunchHotkeys   *WoxSettingValue[bool]
	CloudSyncCrossPlatformQueryHotkeys    *WoxSettingValue[bool]
	CloudSyncCrossPlatformLauncherHotkeys *WoxSettingValue[bool]
	// HiddenPluginStores lists catalog ids omitted from the store plugin page.
	// An empty list shows every catalog. The official Wox store is never omitted.
	HiddenPluginStores *WoxSettingValue[[]string]

	// HTTP proxy settings
	HttpProxyEnabled *PlatformValue[bool]
	HttpProxyUrl     *PlatformValue[string]

	// UI related
	AppWidth       *WoxSettingValue[int]
	MaxResultCount *WoxSettingValue[int]
	// PluginIdleExitSeconds is how long an on-demand plugin process may sit idle before Wox stops it.
	PluginIdleExitSeconds *WoxSettingValue[int]
	EnablePluginStandby   *WoxSettingValue[bool]
	// UiDensity keeps launcher, chat, and text-overlay sizing in one user preference.
	// The setting is stored as an enum instead of individual dimensions so Go
	// window estimates and UI rendering can derive the same compact,
	// normal, comfortable, and large sizes without expanding the settings DTO.
	UiDensity                 *WoxSettingValue[UiDensity]
	ThemeId                   *WoxSettingValue[string]
	AppFontFamily             *PlatformValue[string]
	HolidayDecorations        *WoxSettingValue[bool]
	ShowHomepageResults       *WoxSettingValue[bool]
	HomepageMaxResultCount    *WoxSettingValue[int]
	EnableQueryCompletionHint *WoxSettingValue[bool]
	EnableGlance              *WoxSettingValue[bool]
	PrimaryGlance             *WoxSettingValue[GlanceRef]
	// HideGlanceIcon is a presentation-only switch for the query-box glance.
	// Glance providers still return icons for metadata and future surfaces, but
	// the launcher can render a quieter text-only accessory when users prefer it.
	HideGlanceIcon *WoxSettingValue[bool]

	// Development-only debug display switches. Score and performance tails were
	// previously hard-coded around dev-only code paths, so storing the switches
	// here gives the settings UI and backend rendering one shared source of truth.
	ShowScoreTail                      *WoxSettingValue[bool]
	ShowPerformanceTail                *WoxSettingValue[bool]
	ShowPerformanceTailBatch           *WoxSettingValue[bool]
	ShowPerformanceTailPluginQuery     *WoxSettingValue[bool]
	ShowPerformanceTailBackendPrepared *WoxSettingValue[bool]
	ShowPerformanceTailUiReceived      *WoxSettingValue[bool]
	DebugHolidayDecoration             *WoxSettingValue[string]
	FeatureTipUsage                    *WoxSettingValue[FeatureTipUsage]
	FeatureTipVersion                  *WoxSettingValue[FeatureTipVersion]
	DismissedHomepageHighlights        *WoxSettingValue[[]string]
	DebugHomepageHighlight             *WoxSettingValue[string]
	DebugQueryShortcuts                *WoxSettingValue[bool]

	// LastWindowPosition is a local, atomic origin for last-location mode.
	LastWindowPosition *WoxSettingValue[SavedWindowPosition]
	// Legacy keys remain declared as local so Cloud Sync snapshots cannot upload
	// stale rows received from older devices after the migration has run.
	LastWindowX *WoxSettingValue[int]
	LastWindowY *WoxSettingValue[int]

	QueryHistories           *WoxSettingValue[[]QueryHistory]
	QueryCompletionFeedbacks *WoxSettingValue[[]QueryCompletionFeedback]
	PinedResults             *WoxSettingValue[*util.HashMap[ResultHash, PinedQueryResult]]
	InjectedActionUsages     *WoxSettingValue[*util.HashMap[string, InjectedActionUsage]]
	ActionedResults          *WoxSettingValue[*util.HashMap[ResultHash, []ActionedResult]]

	// Anonymous usage statistics
	EnableAnonymousUsageStats *WoxSettingValue[bool]
	EnableOfflineMode         *WoxSettingValue[bool]

	// IgnoredDoctorChecks stores doctor check types the user has dismissed.
	// Ignored checks are skipped in the toolbar but still visible in the
	// doctor query with an Unignore action.
	IgnoredDoctorChecks *WoxSettingValue[[]string]
}

type LaunchMode = string
type StartPage = string

type UiDensity string
type ReleaseChannel string

// FeatureTipUsage stays on this device across upgrades. Explicit dismissals sync separately.
type FeatureTipUsage struct {
	HomepageGuideEligible bool
	Impressions           []FeatureTipImpression
}

type FeatureTipImpression struct {
	ID    string
	Count int
}

// FeatureTipVersion tracks local app version transitions for post-upgrade tips.
type FeatureTipVersion struct {
	LastSeenVersion    string `json:"LastSeenVersion,omitempty"`
	UpgradeFromVersion string `json:"UpgradeFromVersion,omitempty"`
	UpgradeToVersion   string `json:"UpgradeToVersion,omitempty"`
	UpgradeDetectedAt  int64  `json:"UpgradeDetectedAt,omitempty"`
}

type PositionType string

const (
	PositionTypeMouseScreen    PositionType = "mouse_screen"
	PositionTypeActiveScreen   PositionType = "active_screen"
	PositionTypeLastLocation   PositionType = "last_location"
	PositionTypeSpecificScreen PositionType = "specific_screen"
)

type NavigationBindingMode string

const (
	NavigationBindingModeOff    NavigationBindingMode = "off"
	NavigationBindingModeEmacs  NavigationBindingMode = "emacs"
	NavigationBindingModeVim    NavigationBindingMode = "vim"
	NavigationBindingModeCustom NavigationBindingMode = "custom"
)

// ShowDisplayTarget is the monitor the user picked for a specific-screen position.
// Work-area fields are the fingerprint from selection time, not the window origin.
type ShowDisplayTarget struct {
	ID         string `json:"id"`
	WorkX      int    `json:"workX"`
	WorkY      int    `json:"workY"`
	WorkWidth  int    `json:"workWidth"`
	WorkHeight int    `json:"workHeight"`
	Primary    bool   `json:"primary"`
}

// SavedWindowPosition keeps both coordinates together, including negative origins.
type SavedWindowPosition struct {
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	Valid     bool   `json:"valid"`
	DisplayID string `json:"displayId,omitempty"`
	WorkX     int    `json:"workX,omitempty"`
	WorkY     int    `json:"workY,omitempty"`
}

// Chosen reports whether the user has picked a monitor.
func (t ShowDisplayTarget) Chosen() bool {
	return strings.TrimSpace(t.ID) != "" || t.WorkWidth > 0 || t.WorkHeight > 0
}

const (
	LaunchModeFresh    LaunchMode = "fresh"    // start fresh with empty query
	LaunchModeContinue LaunchMode = "continue" // continue with last query
)

const (
	StartPageBlank    StartPage = "blank"    // show blank page
	StartPageHomepage StartPage = "homepage" // show homepage with frequent and saved restorable items
)

// NormalizeStartPage maps legacy StartPage="mru" values to StartPageHomepage at runtime.
func NormalizeStartPage(value StartPage) StartPage {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || strings.EqualFold(trimmed, "mru") || strings.EqualFold(trimmed, StartPageHomepage) {
		return StartPageHomepage
	}
	if strings.EqualFold(trimmed, StartPageBlank) {
		return StartPageBlank
	}
	return trimmed
}

const (
	UiDensityCompact     UiDensity = "compact"
	UiDensityNormal      UiDensity = "normal"
	UiDensityComfortable UiDensity = "comfortable"
	UiDensityLarge       UiDensity = "large"
)

const (
	ReleaseChannelStable ReleaseChannel = "stable"
	ReleaseChannelBeta   ReleaseChannel = "beta"
)

const (
	DefaultThemeId      = "44a933d5-e6de-4c1f-8ee5-b2305c6abdf3"
	DefaultAutoThemeId  = "532238bc-6eda-4011-a080-c365b67486fc"
	DefaultLightThemeId = "92dc0ea7-a52f-4b0a-9f0d-7cb36a634860"
	DefaultDarkThemeId  = "53c1d0a4-ffc8-4d90-91dc-b408fb0b9a03"
)

const (
	DefaultActionPanelHotkeyWindows = "ctrl+k"
	DefaultActionPanelHotkeyMac     = "command+k"
	DefaultActionPanelHotkeyLinux   = "ctrl+k"
	LegacyActionPanelHotkeyWindows  = "ctrl+j"
	LegacyActionPanelHotkeyMac      = "command+j"
	LegacyActionPanelHotkeyLinux    = "ctrl+j"
)

// DefaultActionPanelHotkey is the Action Hotkey for new installs.
func DefaultActionPanelHotkey() string {
	if util.IsWindows() {
		return DefaultActionPanelHotkeyWindows
	}
	if util.IsMacOS() {
		return DefaultActionPanelHotkeyMac
	}
	return DefaultActionPanelHotkeyLinux
}

// LegacyActionPanelHotkey is the pre-customization Action Hotkey.
func LegacyActionPanelHotkey() string {
	if util.IsWindows() {
		return LegacyActionPanelHotkeyWindows
	}
	if util.IsMacOS() {
		return LegacyActionPanelHotkeyMac
	}
	return LegacyActionPanelHotkeyLinux
}

// LegacyActionPanelHotkeyForPlatform returns the pre-customization shortcut for one OS.
func LegacyActionPanelHotkeyForPlatform(platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case util.PlatformMacOS:
		return LegacyActionPanelHotkeyMac
	case util.PlatformLinux:
		return LegacyActionPanelHotkeyLinux
	default:
		return LegacyActionPanelHotkeyWindows
	}
}

const (
	LogLevelInfo  = "INFO"
	LogLevelDebug = "DEBUG"
)

type QueryAlias struct {
	// Alias is stored as "Shortcut" so existing settings and Cloud Sync payloads stay readable.
	Alias    string `json:"Shortcut"` // first-token expansion, e.g. "wi" => "wpm install {0} to {1}"
	Query    string
	Disabled bool
}

type IgnoredHotkeyApp struct {
	Name     string
	Identity string
	Path     string
	Icon     common.WoxImage
}

func (q *QueryAlias) HasPlaceholder() bool {
	return strings.Contains(q.Query, "{0}")
}

func (q *QueryAlias) PlaceholderCount() int {
	return len(regexp.MustCompile(`(?m){\d}`).FindAllString(q.Query, -1))
}

type AIProvider struct {
	APIFormat       common.AIProtocol   `json:",omitempty"`
	Name            common.ProviderName // see ai.ProviderName
	Alias           string              // optional, used to distinguish multiple configs for the same provider
	ApiKey          string
	Host            string
	Executable      string `json:",omitempty"` // Optional installed CLI path; empty uses executable discovery.
	ReasoningEffort string `json:",omitempty"` // Empty preserves the installed provider's model default.
}

const (
	DefaultAIWebSearchResultCount        = 5
	MaxAIWebSearchResultCount            = 10
	DefaultAIWebSearchFetchMaxCharacters = 12000
	MaxAIWebSearchFetchMaxCharacters     = 50000
	DefaultAIWebSearchExaEndpoint        = "https://mcp.exa.ai/mcp?tools=web_search_exa,web_fetch_exa"
)

func normalizeAIWebSearchInt(value int, defaultValue int, minValue int, maxValue int) int {
	if value <= 0 {
		return defaultValue
	}
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

type QueryHotkey struct {
	Name              string
	Hotkey            string
	Query             string // Support plugin.QueryVariable
	IsSilentExecution bool   // If true, the query will be executed without showing the query in the input box
	HideQueryBox      bool
	HideToolbar       bool
	HideResults       bool
	HidePreviewTags   bool
	Width             int
	MaxResultCount    int
	Position          QueryHotkeyPosition
	Disabled          bool
}

func (q QueryHotkey) DisplayName() string {
	if strings.TrimSpace(q.Name) != "" {
		return strings.TrimSpace(q.Name)
	}

	return q.Query
}

type QueryHotkeyPosition string

const (
	QueryHotkeyPositionSystemDefault QueryHotkeyPosition = "system_default"
	QueryHotkeyPositionTopLeft       QueryHotkeyPosition = "top_left"
	QueryHotkeyPositionTopCenter     QueryHotkeyPosition = "top_center"
	QueryHotkeyPositionTopRight      QueryHotkeyPosition = "top_right"
	QueryHotkeyPositionMiddleLeft    QueryHotkeyPosition = "middle_left"
	QueryHotkeyPositionCenter        QueryHotkeyPosition = "center"
	QueryHotkeyPositionMiddleRight   QueryHotkeyPosition = "middle_right"
	QueryHotkeyPositionBottomLeft    QueryHotkeyPosition = "bottom_left"
	QueryHotkeyPositionBottomCenter  QueryHotkeyPosition = "bottom_center"
	QueryHotkeyPositionBottomRight   QueryHotkeyPosition = "bottom_right"
)

type TrayQuery struct {
	Icon           common.WoxImage
	Query          string
	Width          int `json:",omitempty"`
	MaxResultCount int `json:",omitempty"`
	HideQueryBox   bool
	HideToolbar    bool
	Disabled       bool
}

type GlanceRef struct {
	// PluginId plus GlanceId forms the persisted global identity so plugins can
	// reuse simple local ids without colliding with other providers.
	PluginId string
	GlanceId string
}

func (g GlanceRef) IsEmpty() bool {
	return g.PluginId == "" || g.GlanceId == ""
}

// ResultHash is a unique identifier for a result.
// It is used to store actioned results and favorite results.
type ResultHash string

func NewResultHash(pluginId, title, subTitle string) ResultHash {
	return ResultHash(util.Md5([]byte(fmt.Sprintf("%s%s%s", pluginId, title, subTitle))))
}

// NewResultHashFromParts resolves the stable result identity used by usage history, MRU restore, and query pins.
func NewResultHashFromParts(pluginId, title, subTitle, identityKey string) ResultHash {
	if strings.TrimSpace(identityKey) != "" {
		return NewResultHash(pluginId, identityKey, "")
	}
	return NewResultHash(pluginId, title, subTitle)
}

// NormalizeUiDensity converts missing or stale stored values to normal. The
// density setting is user-editable, so normalization keeps old config files and
// manual edits from pushing unsupported sizing states into the launcher.
func NormalizeUiDensity(value string) UiDensity {
	switch UiDensity(strings.ToLower(strings.TrimSpace(value))) {
	case UiDensityCompact:
		return UiDensityCompact
	case UiDensityComfortable:
		return UiDensityComfortable
	case UiDensityLarge:
		return UiDensityLarge
	default:
		return UiDensityNormal
	}
}

// IsValidUiDensity lets lazy setting loading fall back to normal when a stored
// value is not one of the four supported scale buckets.
func IsValidUiDensity(value UiDensity) bool {
	return value == UiDensityCompact || value == UiDensityNormal || value == UiDensityComfortable || value == UiDensityLarge
}

// UiDensityMultiplier is the exact compact/normal/comfortable/large factor.
// Integer window estimates multiply in float64 so halves such as 55 * 0.9 still round to 50.
func UiDensityMultiplier(density UiDensity) float64 {
	switch NormalizeUiDensity(string(density)) {
	case UiDensityCompact:
		return 0.9
	case UiDensityComfortable:
		return 1.1
	case UiDensityLarge:
		return 1.2
	default:
		return 1
	}
}

// UiDensityScale is the shared multiplier used by launcher, chat, and text-overlay text.
func UiDensityScale(density UiDensity) float32 {
	return float32(UiDensityMultiplier(density))
}

// ScaleUiDensity rounds a normal-density size into the selected interface-size bucket.
// A normal density returns the authored size unchanged.
func ScaleUiDensity(value float32, density UiDensity) float32 {
	scale := UiDensityScale(density)
	if scale == 1 {
		return value
	}
	return float32(math.Round(float64(value * scale)))
}

// NormalizeReleaseChannel converts missing or unsupported channel values to stable.
func NormalizeReleaseChannel(value string) ReleaseChannel {
	switch ReleaseChannel(strings.ToLower(strings.TrimSpace(value))) {
	case ReleaseChannelBeta:
		return ReleaseChannelBeta
	default:
		return ReleaseChannelStable
	}
}

func IsValidReleaseChannel(value ReleaseChannel) bool {
	return value == ReleaseChannelStable || value == ReleaseChannelBeta
}

// ActionedResult stores the information of an actioned result.
type ActionedResult struct {
	Timestamp int64
	Query     string // Record the raw query text when the user performs action on this result
}

// QueryHistory stores the information of a query history.
type QueryHistory struct {
	Query     common.PlainQuery
	Timestamp int64
}

// QueryCompletionFeedback records accepted inline completion hints for local ranking.
type QueryCompletionFeedback struct {
	CompletionText        string
	LastInputPrefix       string
	Source                string
	AcceptCount           int
	LastAcceptedTimestamp int64
}

// defaultLinuxMainHotkey is Ctrl+Space on Linux, and Alt+Space on Omarchy.
// Onboarding shows this platform default, so the guide does not offer Ctrl+Space there.
func defaultLinuxMainHotkey() string {
	if util.IsOmarchy() {
		return "alt+space"
	}
	return "ctrl+space"
}

func NewWoxSetting(store *WoxSettingStore) *WoxSetting {
	usePinYin := false
	defaultLangCode := i18n.LangCodeEnUs
	if locale.IsZhCN() {
		usePinYin = true
		defaultLangCode = i18n.LangCodeZhCn
	}

	return &WoxSetting{
		MainHotkey:                NewPlatformValue(store, "MainHotkey", "alt+space", "cmd+space", defaultLinuxMainHotkey()),
		SelectionHotkey:           NewPlatformValue(store, "SelectionHotkey", "win+alt+space", "command+option+space", "ctrl+shift+j"),
		RefinementHotkey:          NewPlatformValue(store, "RefinementHotkey", "ctrl+f", "command+f", "ctrl+f"),
		ActionPanelHotkey:         NewPlatformValue(store, "ActionPanelHotkey", DefaultActionPanelHotkeyWindows, DefaultActionPanelHotkeyMac, DefaultActionPanelHotkeyLinux),
		PreviewToggleHotkey:       NewPlatformValue(store, "PreviewToggleHotkey", "ctrl+p", "command+p", "ctrl+p"),
		HomepageWidgetLayout:      NewWoxSettingValue(store, "HomepageWidgetLayout", widget.Layout{Enabled: true}),
		DesktopWidgetLayout:       NewLocalWoxSettingValue(store, "DesktopWidgetLayout", widget.DesktopLayout{Enabled: true}),
		ClearQueryHotkey:          NewPlatformValue(store, "ClearQueryHotkey", "", "", ""),
		RecallQueryHotkey:         NewPlatformValue(store, "RecallQueryHotkey", "ctrl+shift+h", "command+shift+h", "ctrl+shift+h"),
		NavigationBindings:        NewWoxSettingValue(store, "NavigationBindings", NavigationBindingModeOff),
		NavigationUpHotkey:        NewPlatformValue(store, "NavigationUpHotkey", "", "", ""),
		NavigationDownHotkey:      NewPlatformValue(store, "NavigationDownHotkey", "", "", ""),
		NavigationLeftHotkey:      NewPlatformValue(store, "NavigationLeftHotkey", "", "", ""),
		NavigationRightHotkey:     NewPlatformValue(store, "NavigationRightHotkey", "", "", ""),
		IgnoreHotkeysOnFullscreen: NewPlatformValue(store, "IgnoreHotkeysOnFullscreen", false, false, false),
		IgnoredHotkeyApps:         NewPlatformValue(store, "IgnoredHotkeyApps", []IgnoredHotkeyApp{}, []IgnoredHotkeyApp{}, []IgnoredHotkeyApp{}),
		LogLevel: NewWoxSettingValueWithValidator(store, "LogLevel", LogLevelInfo, func(level string) bool {
			return strings.EqualFold(level, LogLevelInfo) || strings.EqualFold(level, LogLevelDebug)
		}),
		UsePinYin:            NewWoxSettingValue(store, "UsePinYin", usePinYin),
		SwitchInputMethodABC: NewWoxSettingValue(store, "SwitchInputMethodABC", false),
		ShowTray:             NewWoxSettingValue(store, "ShowTray", true),
		HideOnLostFocus:      NewWoxSettingValue(store, "HideOnLostFocus", false),
		HideOnStart:          NewWoxSettingValue(store, "HideOnStart", false),
		OnboardingFinished:   NewWoxSettingValue(store, "OnboardingFinished", false),
		LangCode: NewWoxSettingValueWithValidator(store, "LangCode", defaultLangCode, func(code i18n.LangCode) bool {
			return i18n.IsSupportedLangCode(string(code))
		}),
		LaunchMode:                         NewWoxSettingValue(store, "LaunchMode", LaunchModeContinue),
		StartPage:                          NewWoxSettingValue(store, "StartPage", StartPageHomepage),
		ShowPosition:                       NewWoxSettingValue(store, "ShowPosition", PositionTypeMouseScreen),
		ShowDisplay:                        NewLocalWoxSettingValue(store, "ShowDisplay", ShowDisplayTarget{}),
		AppWidth:                           NewWoxSettingValue(store, "AppWidth", 750),
		MaxResultCount:                     NewWoxSettingValue(store, "MaxResultCount", DefaultDisplayResultCount),
		PluginIdleExitSeconds:              NewWoxSettingValue(store, "PluginIdleExitSeconds", DefaultPluginIdleExitSeconds),
		EnablePluginStandby:                NewLocalWoxSettingValue(store, "EnablePluginStandby", true),
		UiDensity:                          NewWoxSettingValueWithValidator(store, "UiDensity", UiDensityNormal, IsValidUiDensity),
		ThemeId:                            NewWoxSettingValue(store, "ThemeId", DefaultThemeId),
		AppFontFamily:                      NewPlatformValue(store, "AppFontFamily", "", "", ""),
		HolidayDecorations:                 NewWoxSettingValue(store, "HolidayDecorations", true),
		ShowHomepageResults:                NewWoxSettingValue(store, "ShowHomepageResults", true),
		HomepageMaxResultCount:             NewWoxSettingValue(store, "HomepageMaxResultCount", DefaultDisplayResultCount),
		EnableQueryCompletionHint:          NewWoxSettingValue(store, "EnableQueryCompletionHint", false),
		EnableGlance:                       NewWoxSettingValue(store, "EnableGlance", true),
		PrimaryGlance:                      NewWoxSettingValue(store, "PrimaryGlance", GlanceRef{PluginId: common.GlancePluginID /* system glance plugin id*/, GlanceId: "time"}),
		HideGlanceIcon:                     NewWoxSettingValue(store, "HideGlanceIcon", false),
		ShowScoreTail:                      NewWoxSettingValue(store, "ShowScoreTail", false),
		ShowPerformanceTail:                NewWoxSettingValue(store, "ShowPerformanceTail", false),
		ShowPerformanceTailBatch:           NewWoxSettingValue(store, "ShowPerformanceTailBatch", true),
		ShowPerformanceTailPluginQuery:     NewWoxSettingValue(store, "ShowPerformanceTailPluginQuery", true),
		ShowPerformanceTailBackendPrepared: NewWoxSettingValue(store, "ShowPerformanceTailBackendPrepared", true),
		ShowPerformanceTailUiReceived:      NewWoxSettingValue(store, "ShowPerformanceTailUiReceived", true),
		DebugHolidayDecoration:             NewLocalWoxSettingValue(store, "DebugHolidayDecoration", ""),
		FeatureTipUsage:                    NewLocalWoxSettingValue(store, "FeatureTipUsage", FeatureTipUsage{}),
		// Keep the original storage and sync keys across the rename.
		FeatureTipVersion:                     NewLocalWoxSettingValue(store, "HomepageHighlightState", FeatureTipVersion{}),
		DismissedHomepageHighlights:           NewWoxSettingValue(store, "DismissedHomepageHighlights", []string{}),
		DebugHomepageHighlight:                NewLocalWoxSettingValue(store, "DebugHomepageHighlight", ""),
		DebugQueryShortcuts:                   NewLocalWoxSettingValue(store, "DebugQueryShortcuts", false),
		EnableAutostart:                       NewPlatformValue(store, "EnableAutostart", false, false, false),
		HttpProxyEnabled:                      NewLocalPlatformValue(store, "HttpProxyEnabled", false, false, false),
		HttpProxyUrl:                          NewLocalPlatformValue(store, "HttpProxyUrl", "", "", ""),
		CustomPythonPath:                      NewLocalPlatformValue(store, "CustomPythonPath", "", "", ""),
		CustomNodejsPath:                      NewLocalPlatformValue(store, "CustomNodejsPath", "", "", ""),
		FileManager:                           NewLocalPlatformValue(store, "FileManager", shell.FileManager{}, shell.FileManager{}, shell.FileManager{}),
		CloudSyncServerUrl:                    NewLocalWoxSettingValue(store, "CloudSyncServerUrl", ""),
		DeveloperAPIEnabled:                   NewLocalWoxSettingValue(store, "DeveloperAPIEnabled", false),
		DeveloperAPIPort:                      NewLocalWoxSettingValue(store, "DeveloperAPIPort", 34989),
		CloudSyncDisabledPlugins:              NewWoxSettingValue(store, "CloudSyncDisabledPlugins", []string{}),
		CloudSyncCrossPlatformLaunchHotkeys:   NewWoxSettingValue(store, cloudsync.CrossPlatformLaunchHotkeysSetting, false),
		CloudSyncCrossPlatformQueryHotkeys:    NewWoxSettingValue(store, cloudsync.CrossPlatformQueryHotkeysSetting, false),
		CloudSyncCrossPlatformLauncherHotkeys: NewWoxSettingValue(store, cloudsync.CrossPlatformLauncherHotkeysSetting, false),
		HiddenPluginStores:                    NewWoxSettingValue(store, "HiddenPluginStores", []string{}),
		EnableAutoBackup:                      NewWoxSettingValue(store, "EnableAutoBackup", true),
		EnableAutoUpdate:                      NewWoxSettingValue(store, "EnableAutoUpdate", true),
		ReleaseChannel:                        NewWoxSettingValueWithValidator(store, "ReleaseChannel", ReleaseChannelStable, IsValidReleaseChannel),
		LastWindowPosition:                    NewLocalWoxSettingValue(store, "LastWindowPosition", SavedWindowPosition{}),
		LastWindowX:                           NewLocalWoxSettingValue(store, "LastWindowX", -1),
		LastWindowY:                           NewLocalWoxSettingValue(store, "LastWindowY", -1),
		QueryHotkeyUsage:                      NewLocalWoxSettingValue(store, "QueryHotkeyUsage", []QueryHotkeyUsage{}),
		DisableQueryHotkeySuggestions:         NewLocalWoxSettingValue(store, "DisableQueryHotkeySuggestions", false),
		QueryHotkeys:                          NewPlatformValue(store, "QueryHotkeys", []QueryHotkey{}, []QueryHotkey{}, []QueryHotkey{}),
		ResultBindings:                        NewPlatformValue(store, "ResultBindings", []ResultBinding{}, []ResultBinding{}, []ResultBinding{}),
		QueryAliases:                          NewWoxSettingValue(store, "QueryAliases", []QueryAlias{}),
		TrayQueries:                           NewWoxSettingValue(store, "TrayQueries", []TrayQuery{}),
		AIProviders:                           NewWoxSettingValue(store, "AIProviders", []AIProvider{}),
		AIMCPServers:                          NewLocalWoxSettingValue(store, "AIMCPServers", []common.AIChatMCPServerConfig{}),
		AISkills:                              NewWoxSettingValue(store, "AISkills", []common.Skill{}),
		AIDisabledBuiltinTools:                NewWoxSettingValue(store, "AIDisabledBuiltinTools", []string{}),
		QueryHistories:                        NewWoxSettingValue(store, "QueryHistories", []QueryHistory{}),
		QueryCompletionFeedbacks:              NewWoxSettingValue(store, "QueryCompletionFeedback", []QueryCompletionFeedback{}),
		PinedResults:                          NewWoxSettingValue(store, "PinedResults", util.NewHashMap[ResultHash, PinedQueryResult]()),
		InjectedActionUsages:                  NewLocalWoxSettingValue(store, "InjectedActionUsages", util.NewHashMap[string, InjectedActionUsage]()),
		ActionedResults:                       NewWoxSettingValue(store, "ActionedResults", util.NewHashMap[ResultHash, []ActionedResult]()),
		EnableOfflineMode:                     NewLocalWoxSettingValue(store, "EnableOfflineMode", false),
		EnableAnonymousUsageStats:             NewWoxSettingValue(store, "EnableAnonymousUsageStats", true),
		IgnoredDoctorChecks:                   NewWoxSettingValue(store, "IgnoredDoctorChecks", []string{}),
	}
}

// ApplyHTTPProxy pushes the saved proxy switch and address onto the shared HTTP client.
func (w *WoxSetting) ApplyHTTPProxy(ctx context.Context) {
	if w == nil || w.HttpProxyEnabled == nil || w.HttpProxyUrl == nil {
		return
	}
	util.ApplyHTTPProxy(ctx, w.HttpProxyEnabled.Get(), w.HttpProxyUrl.Get())
}

func aiProviderSyncKey(p AIProvider) string {
	return strings.ToLower(strings.TrimSpace(string(p.Name))) + "\x00" + strings.TrimSpace(p.Alias)
}

// SanitizeSyncedAIProvidersJSON strips local-only CLI executable paths from AIProviders JSON before sync upload.
func SanitizeSyncedAIProvidersJSON(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return raw, nil
	}
	var providers []map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &providers); err != nil {
		return "", err
	}
	for i := range providers {
		for key := range providers[i] {
			if strings.EqualFold(key, "Executable") {
				delete(providers[i], key)
			}
		}
	}
	encoded, err := json.Marshal(providers)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// MergeSyncedAIProvidersJSON strips remote Executable paths and preserves matching local Executable paths.
func MergeSyncedAIProvidersJSON(local []AIProvider, remoteRaw string) (string, error) {
	if strings.TrimSpace(remoteRaw) == "" {
		return remoteRaw, nil
	}
	var remote []AIProvider
	if err := json.Unmarshal([]byte(remoteRaw), &remote); err != nil {
		return "", err
	}
	localExecutables := make(map[string]string, len(local))
	for _, p := range local {
		if p.Executable != "" {
			localExecutables[aiProviderSyncKey(p)] = p.Executable
		}
	}
	for i := range remote {
		remote[i].Executable = localExecutables[aiProviderSyncKey(remote[i])]
	}
	encoded, err := json.Marshal(remote)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
