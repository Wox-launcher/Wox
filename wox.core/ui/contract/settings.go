package contract

import (
	"context"
	"errors"

	"wox/account"
	"wox/cloudsync"
	"wox/common"
	"wox/common/widget"
	"wox/i18n"
	"wox/plugin"
	"wox/setting"
	"wox/setting/definition"
	"wox/util/autostart"
	"wox/util/shell"
)

// PluginSettingUpdateError identifies the setting whose update failed.
type PluginSettingUpdateError struct {
	Key string
	Err error
}

func (e *PluginSettingUpdateError) Error() string { return e.Err.Error() }
func (e *PluginSettingUpdateError) Unwrap() error { return e.Err }

// UpdateChannelVersion describes the latest version published for one update channel.
type UpdateChannelVersion struct {
	Channel       string
	LatestVersion string
	Error         string
}

// RuntimeStatus describes the current state of one plugin runtime host.
type RuntimeStatus struct {
	Runtime           string
	IsStarted         bool
	HostVersion       string
	StatusCode        string
	StatusMessage     string
	ExecutablePath    string
	LastStartError    string
	CanRestart        bool
	InstallURL        string
	LoadedPluginCount int
	LoadedPluginNames []string
}

// AboutSettingsServices exposes product metadata used by the About page.
type AboutSettingsServices interface {
	Version(ctx context.Context, sessionID string) (string, error)
}

// UpdateSettingsServices exposes release metadata used by update settings.
type UpdateSettingsServices interface {
	UpdateChannelVersions(ctx context.Context, sessionID string) ([]UpdateChannelVersion, error)
}

// RuntimeSettingsServices exposes plugin runtime status and recovery operations.
type RuntimeSettingsServices interface {
	RuntimeStatuses(ctx context.Context, sessionID string) ([]RuntimeStatus, error)
	RestartRuntime(ctx context.Context, sessionID string, runtime string) error
	RefreshRuntime(ctx context.Context, sessionID string, runtime string) error
}

// UsageStatsDay contains one calendar bucket in a usage report.
type UsageStatsDay struct {
	Date  string
	Count int64
}

// UsageStatsItem contains one ranked application or plugin in a usage report.
type UsageStatsItem struct {
	ID    string
	Name  string
	Count int64
	Icon  common.WoxImage
}

// UsageStats contains the report fields consumed by the embedded settings UI.
type UsageStats struct {
	Period          string
	PeriodOpened    int64
	PeriodAppLaunch int64
	PeriodAppsUsed  int64
	PeriodActions   int64
	UsageDays       int
	MostActiveHour  int
	MostActiveDay   int
	OpenedByDay     []UsageStatsDay
	TopApps         []UsageStatsItem
	TopPlugins      []UsageStatsItem
}

// UsageSettingsServices exposes usage reports without transport decoding.
type UsageSettingsServices interface {
	UsageStats(ctx context.Context, sessionID string, period string) (UsageStats, error)
}

// DataBackup describes one restorable settings backup.
type DataBackup struct {
	ID        string
	Name      string
	Timestamp int64
	Type      string
	Path      string
}

// ErrBackupInProgress is returned when a backup is requested while one is already running.
var ErrBackupInProgress = errors.New("backup already in progress")

// DataSettingsServices exposes user-data, backup, and log operations.
type DataSettingsServices interface {
	DataLocation(ctx context.Context, sessionID string) (string, error)
	DataBackups(ctx context.Context, sessionID string) ([]DataBackup, error)
	CreateDataBackup(ctx context.Context, sessionID string) error
	// WatchDataBackup invokes onChange with the current run immediately and on each later change.
	// onChange may run on the backup goroutine. The returned function removes the watcher.
	WatchDataBackup(ctx context.Context, sessionID string, onChange func(running bool, failure error)) (cancel func())
	RestoreDataBackup(ctx context.Context, sessionID string, backupID string) error
	DeleteDataBackup(ctx context.Context, sessionID string, backupID string) error
	ChangeDataLocation(ctx context.Context, sessionID string, location string) error
	ClearLogs(ctx context.Context, sessionID string) error
	OpenPath(ctx context.Context, sessionID string, path string) error
	BackupFolder(ctx context.Context, sessionID string) (string, error)
	OpenLog(ctx context.Context, sessionID string) error
}

// GlanceCatalogItem describes one translated plugin glance available for selection.
type GlanceCatalogItem struct {
	PluginID          string
	GlanceID          string
	PluginName        string
	Name              string
	Description       string
	Icon              common.WoxImage
	RefreshIntervalMs int
}

// AppearanceSettingsServices exposes core-owned appearance resources.
type AppearanceSettingsServices interface {
	SystemFontFamilies(ctx context.Context, sessionID string) ([]string, error)
	GlanceCatalog(ctx context.Context, sessionID string) ([]GlanceCatalogItem, error)
}

// GeneralSettings contains the shared launcher settings consumed by the embedded UI.
type GeneralSettings struct {
	Autostart                             autostart.Status
	MainHotkey                            string
	MainHotkeyRegistrationFailed          bool
	MainHotkeyDeliveryPending             bool
	MainHotkeyRegistrationError           string
	SelectionHotkey                       string
	RefinementHotkey                      string
	ActionPanelHotkey                     string
	PreviewToggleHotkey                   string
	ClearQueryHotkey                      string
	RecallQueryHotkey                     string
	NavigationBindings                    setting.NavigationBindingMode
	NavigationUpHotkey                    string
	NavigationDownHotkey                  string
	NavigationLeftHotkey                  string
	NavigationRightHotkey                 string
	IgnoreHotkeysOnFullscreen             bool
	FullscreenDetectionSupported          bool
	IgnoredHotkeyApps                     []setting.IgnoredHotkeyApp
	LogLevel                              string
	UsePinYin                             bool
	SwitchInputMethodABC                  bool
	HideOnStart                           bool
	OnboardingFinished                    bool
	HideOnLostFocus                       bool
	ShowTray                              bool
	LangCode                              i18n.LangCode
	LanguageRevision                      uint64
	QueryHotkeys                          []setting.QueryHotkey
	ResultBindings                        []setting.ResultBinding
	QueryAliases                          []setting.QueryAlias
	TrayQueries                           []setting.TrayQuery
	LaunchMode                            setting.LaunchMode
	StartPage                             setting.StartPage
	AIProviders                           []setting.AIProvider
	AIMCPServers                          []common.AIChatMCPServerConfig
	AISkills                              []common.Skill
	AIDisabledBuiltinTools                []string
	AIConfigurableBuiltinTools            []common.AIConfigurableBuiltinTool
	HTTPProxyEnabled                      bool
	HTTPProxyURL                          string
	ShowPosition                          setting.PositionType
	ShowDisplay                           setting.ShowDisplayTarget
	IsLinuxWaylandSession                 bool
	WaylandHotkeyExclusions               bool
	SelectionQuerySupported               bool
	TrayQuerySupported                    bool
	IsEvdevReadAvailable                  bool
	EnableAutoBackup                      bool
	EnableAutoUpdate                      bool
	ManagedUpdateCommand                  string
	ReleaseChannel                        setting.ReleaseChannel
	EnableAnonymousUsageStats             bool
	DeveloperAPIEnabled                   bool
	DeveloperAPIActive                    bool
	DeveloperAPIPort                      int
	EnablePrivacyMode                     bool
	EnableOfflineMode                     bool
	CustomPythonPath                      string
	CustomNodejsPath                      string
	FileManager                           shell.FileManager
	CloudSyncServerURL                    string
	CloudSyncDisabledPlugins              []string
	CloudSyncCrossPlatformLaunchHotkeys   bool
	CloudSyncCrossPlatformQueryHotkeys    bool
	CloudSyncCrossPlatformLauncherHotkeys bool
	HiddenPluginStores                    []string
	AppWidth                              int
	MaxResultCount                        int
	PluginIdleExitSeconds                 int
	EnablePluginStandby                   bool
	UIDensity                             setting.UiDensity
	ThemeID                               string
	AppFontFamily                         string
	HolidayDecorations                    bool
	ShowHomepageResults                   bool
	HomepageMaxResultCount                int
	EnableQueryCompletionHint             bool
	EnableGlance                          bool
	PrimaryGlance                         setting.GlanceRef
	HideGlanceIcon                        bool
	ShowScoreTail                         bool
	ShowPerformanceTail                   bool
	ShowPerformanceTailBatch              bool
	ShowPerformanceTailPluginQuery        bool
	ShowPerformanceTailBackendPrepared    bool
	ShowPerformanceTailUIReceived         bool
	DebugHolidayDecoration                string
	DebugHomepageHighlight                string
	DisableQueryHotkeySuggestions         bool
	DebugQueryShortcuts                   bool
}

// GeneralSettingsServices exposes the shared settings snapshot and language catalog.
type GeneralSettingsServices interface {
	AutostartStatus(ctx context.Context, sessionID string) (autostart.Status, error)
	GeneralSettings(ctx context.Context, sessionID string) (GeneralSettings, error)
	AvailableLanguages(ctx context.Context, sessionID string) ([]i18n.Lang, error)
	// LanguageBundle returns the parsed translation table for langCode. The map is shared
	// with core and must be treated as read-only.
	LanguageBundle(ctx context.Context, sessionID string, langCode i18n.LangCode) (map[string]string, error)
	UpdateGeneralSetting(ctx context.Context, sessionID string, key string, value string) error
}

// LanguagePackServices is the internal Settings and onboarding language picker contract.
type LanguagePackServices interface {
	ChangeLanguage(ctx context.Context, sessionID string, code i18n.LangCode, progress func(i18n.PackProgress)) error
	RedownloadLanguage(ctx context.Context, sessionID string, code i18n.LangCode, progress func(i18n.PackProgress)) error
}

// MacOSPermissionStatus contains passive onboarding permission checks.
type MacOSPermissionStatus struct {
	Accessibility  string
	FullDiskAccess string
}

// OnboardingPlugin carries just the card data, without plugin settings or widget definitions.
type OnboardingPlugin struct {
	ID              string
	Name            string
	TriggerKeywords []string
	Icon            common.WoxImage
	IsInstalled     bool
}

// MainHotkeyStatus keeps an unverified shared registration distinct from success.
type MainHotkeyStatus uint8

const (
	MainHotkeyUnavailable MainHotkeyStatus = iota
	MainHotkeyAwaitingPress
	MainHotkeyReady
)

// MainHotkeyRecovery identifies the persisted shortcut a retry may replace.
// Only a staged migration can have a target different from the stored value.
type MainHotkeyRecovery struct {
	Expected string
	Hotkey   string
}

// OnboardingSettingsServices exposes first-run recommendations, permission state and actions.
type OnboardingSettingsServices interface {
	OnboardingPlugins(ctx context.Context, sessionID string, ids []string, fetchIfMissing bool) ([]OnboardingPlugin, error)
	MacOSPermissionStatus(ctx context.Context, sessionID string) (MacOSPermissionStatus, error)
	OpenMacOSPermission(ctx context.Context, sessionID string, permissionType string) error
	SaveMainHotkey(ctx context.Context, sessionID string, hotkey string) (MainHotkeyStatus, error)
	TryRecoverMainHotkey(ctx context.Context, sessionID string, request MainHotkeyRecovery) (MainHotkeyStatus, error)
}

// HotkeyApp describes one application that can be excluded from launcher hotkeys.
type HotkeyApp struct {
	Name     string
	Identity string
	Path     string
	Icon     common.WoxImage
}

// HotkeySettingsServices exposes platform application identities used by hotkey settings.
type HotkeySettingsServices interface {
	HotkeyAppCandidates(ctx context.Context, sessionID string) ([]HotkeyApp, error)
}

// AppSettingsServices exposes the application plugin's ignore-rule preview.
type AppSettingsServices interface {
	IndexedApps(ctx context.Context, sessionID string, pattern string) ([]HotkeyApp, error)
}

// HotkeyRecordingCapability describes raw-recorder and local fallback support.
type HotkeyRecordingCapability struct {
	RawRecorderAvailable bool
	FallbackAllowedKinds []string
	UnavailableReason    string
}

// HotkeyAvailability describes one configured or system hotkey conflict.
type HotkeyAvailability struct {
	Available         bool
	NeedsConfirmation bool
	ConflictType      string
	ConflictValue     string
	PluginID          string
	SettingKey        string
	ItemID            string
	ColumnKey         string
}

// HotkeyInteractionSettingsServices exposes the recorder lifecycle used by settings forms.
type HotkeyInteractionSettingsServices interface {
	StartHotkeyRecording(ctx context.Context, sessionID string, purpose string, allowedKinds []string) (HotkeyRecordingCapability, error)
	StopHotkeyRecording(ctx context.Context, sessionID string) error
	SubmitHotkeyRecordingCandidate(ctx context.Context, sessionID string, hotkey string) error
	CheckHotkeyAvailability(ctx context.Context, sessionID string, hotkey string) (HotkeyAvailability, error)
}

// WindowManagerSettingsServices exposes browser integration used by workspace layouts.
type WindowManagerSettingsServices interface {
	BrowserExtensionConnected(ctx context.Context, sessionID string) (bool, error)
}

// AIProvider describes one built-in provider option.
type AIProvider struct {
	Name        string
	Icon        common.WoxImage
	DefaultHost string
}

// AIModel describes one model exposed by a configured provider.
type AIModel struct {
	Name          string
	Provider      string
	ProviderAlias string
	common.ModelCapabilities
	ReasoningEfforts       []string
	DefaultReasoningEffort string
}

// AICommandTemplate contains the editable command fields exposed by the shared template store.
type AICommandTemplate struct {
	ID            string
	Category      string
	Name          string
	Description   string
	Command       string
	Prompt        string
	ThinkingMode  string
	DefaultAction string
	Vision        bool
}

// AICommandTemplateServices exposes the optional command-template catalog used by plugin settings.
type AICommandTemplateServices interface {
	AICommandTemplates(ctx context.Context, sessionID string) ([]AICommandTemplate, error)
	DefaultAIModel(ctx context.Context, sessionID string) (AIModel, error)
}

// AISkill describes one discovered AI skill consumed by launcher selection surfaces.
type AISkill struct {
	ID           string
	Name         string
	Description  string
	Path         string
	ManifestPath string
	Source       string
	SourceName   string
	SourceURL    string
	Error        string
	Enabled      bool
}

// AIPluginMention describes one plugin the chat composer can @mention.
type AIPluginMention struct {
	ID     string
	Name   string
	NameEn string
	Icon   common.WoxImage
}

// AICatalogSettingsServices exposes provider, model, and skill catalogs.
type AICatalogSettingsServices interface {
	AIProviders(ctx context.Context, sessionID string) ([]AIProvider, error)
	AIModels(ctx context.Context, sessionID string) ([]AIModel, error)
	AISkills(ctx context.Context, sessionID string) ([]AISkill, error)
	ChatPluginMentions(ctx context.Context, sessionID string) ([]AIPluginMention, error)
}

// AIOperationSettingsServices exposes settings-owned AI skill mutations.
type AIOperationSettingsServices interface {
	CloneAISkills(ctx context.Context, sessionID string, sourceURL string) ([]AISkill, error)
}

// ManagedModelKind identifies one downloadable model family.
type ManagedModelKind string

const (
	ManagedModelOCR ManagedModelKind = "ocr"
)

// ManagedModelStatus contains runtime download state merged into settings metadata.
type ManagedModelStatus struct {
	ID               string
	DisplayName      string
	Description      string
	Languages        string
	Recommended      bool
	Status           string
	DownloadProgress int
	SizeMB           int
	Error            string
}

// ManagedModelEngineStatus contains runtime state for a model inference engine.
type ManagedModelEngineStatus struct {
	State    string
	Progress int
	Error    string
	Ready    bool
}

// ManagedModelOperation identifies a download or deletion action.
type ManagedModelOperation string

const (
	ManagedModelOperationDownload       ManagedModelOperation = "download"
	ManagedModelOperationDelete         ManagedModelOperation = "delete"
	ManagedModelOperationDownloadEngine ManagedModelOperation = "download-engine"
)

// ModelManagementSettingsServices exposes downloadable model and engine state.
type ModelManagementSettingsServices interface {
	ManagedModelStatuses(ctx context.Context, sessionID string, kind ManagedModelKind) ([]ManagedModelStatus, error)
	ManagedModelEngineStatus(ctx context.Context, sessionID string, kind ManagedModelKind) (ManagedModelEngineStatus, error)
	OperateManagedModel(ctx context.Context, sessionID string, kind ManagedModelKind, operation ManagedModelOperation, modelID string) error
}

// ThemeCatalog identifies one core-owned theme collection.
type ThemeCatalog string

const (
	ThemeCatalogInstalled ThemeCatalog = "installed"
	ThemeCatalogSystem    ThemeCatalog = "system"
	ThemeCatalogStore     ThemeCatalog = "store"
)

// ThemeCatalogItem contains one installed theme or one store manifest.
// Store entries keep Theme limited to install state; the document is downloaded on install.
type ThemeCatalogItem struct {
	Theme        common.Theme
	Manifest     common.StoreThemeManifest
	IsUpgradable bool
}

// ThemeCatalogRevision tracks the inputs to a localized list, including store install badges.
type ThemeCatalogRevision struct {
	Themes   uint64
	Language uint64
	Store    uint64
	Offline  bool
}

// ThemeCatalogSettingsServices exposes system, installed and store theme collections.
type ThemeCatalogSettingsServices interface {
	ThemeCatalogRevision(catalog ThemeCatalog) ThemeCatalogRevision
	Themes(ctx context.Context, sessionID string, catalog ThemeCatalog) ([]ThemeCatalogItem, error)
}

// ThemePreviewSettingsServices loads package artwork only for visible installed previews.
type ThemePreviewSettingsServices interface {
	InstalledThemePreview(ctx context.Context, sessionID, themeID string) common.Theme
}

// ThemeCurrentSettingsServices exposes the active platform-resolved theme.
type ThemeCurrentSettingsServices interface {
	CurrentTheme(ctx context.Context, sessionID string) (common.Theme, error)
}

// PluginCatalog identifies installed or store plugin collections.
type PluginCatalog string

const (
	PluginCatalogInstalled PluginCatalog = "installed"
	PluginCatalogStore     PluginCatalog = "store"
)

// PluginSetting contains persisted settings state associated with an installed plugin.
type PluginSetting struct {
	Disabled        bool
	TriggerKeywords []string
	Settings        map[string]string
}

// PluginContribution describes a tool listed in plugin settings.
type PluginContribution struct {
	Name        string
	Description string
}

// PluginCatalogItem contains the plugin metadata consumed across settings surfaces.
type PluginCatalogItem struct {
	Process                     *plugin.ProcessSnapshot
	HasDynamicSettings          bool
	ID                          string
	Name                        string
	NameEn                      string
	Description                 string
	DescriptionEn               string
	Author                      string
	Website                     string
	Version                     string
	Runtime                     string
	Entry                       string
	PluginDirectory             string
	Icon                        common.WoxImage
	ScreenshotURLs              []string
	TriggerKeywords             []string
	RuntimeTriggerKeywords      []string
	TriggerKeywordMetadata      map[string]plugin.TriggerKeywordDisplay
	Commands                    []plugin.MetadataCommand
	SupportedOS                 []string
	Features                    []plugin.MetadataFeature
	Permissions                 *plugin.MetadataPermissions
	GrantedNetworkHosts         []string
	GrantedFilesystemPaths      []string
	GrantedFilesystemWritePaths []string
	AuthorizedDirectories       []string
	Glances                     []plugin.MetadataGlance
	Widgets                     []widget.Declaration
	IsSystem                    bool
	IsInstalled                 bool
	IsDisable                   bool
	IsUpgradable                bool
	Store                       string
	StarCount                   *int
	DownloadCount               *int
	DateUpdated                 string
	SettingDefinitions          definition.PluginSettingDefinitions
	Setting                     PluginSetting
	HasNativeSettings           bool
}

// PluginProcessItem summarizes one external plugin's runtime identity and resource sample.
type PluginProcessItem struct {
	PluginID string
	Name     string
	Runtime  string
	Icon     common.WoxImage
	Disabled bool
	Snapshot plugin.ProcessSnapshot
	Wakeups  []plugin.ProcessWakeup
}

// RuntimeProcessSummary aggregates active plugin processes and warm standby pools.
type RuntimeProcessSummary struct {
	RunningCount int
	StandbyCount int
	TotalBytes   uint64
	Items        []PluginProcessItem
}

// PluginProcessSettingsServices supplies live process details independently of a catalog refresh.
type PluginProcessSettingsServices interface {
	RuntimePluginProcesses(ctx context.Context, sessionID string) (RuntimeProcessSummary, error)
	ControlPluginProcess(ctx context.Context, sessionID string, pluginID string, restart bool) error
	SetPluginProcessOnDemand(ctx context.Context, sessionID string, pluginID string) error
	PluginSettingsDetail(context.Context, string, string) (PluginCatalogItem, error)
}

// PluginCatalogSettingsServices exposes installed and store plugin collections.
type PluginCatalogSettingsServices interface {
	Plugins(ctx context.Context, sessionID string, catalog PluginCatalog) ([]PluginCatalogItem, error)
}

// PluginOperation identifies one lifecycle action supported by plugin settings.
type PluginOperation string

const (
	PluginOperationInstall   PluginOperation = "install"
	PluginOperationUninstall PluginOperation = "uninstall"
	PluginOperationEnable    PluginOperation = "enable"
	PluginOperationDisable   PluginOperation = "disable"
	PluginOperationStop      PluginOperation = "stop"
	PluginOperationRestart   PluginOperation = "restart"
)

// PluginOperationSettingsServices exposes plugin lifecycle and persisted setting changes.
type PluginOperationSettingsServices interface {
	WatchPluginSettingPage(ctx context.Context, session, pluginID, key string, publish func(plugin.SettingPageFrame) bool) func()
	DispatchPluginSettingPageEvent(ctx context.Context, session, pluginID string, event plugin.SettingPageEvent) error
	OperatePlugin(ctx context.Context, sessionID string, pluginID string, operation PluginOperation) error
	OpenNativePluginSettings(ctx context.Context, sessionID string, pluginID string) error
	ExecutePluginSettingAction(ctx context.Context, sessionID string, pluginID string, actionID string) error
	UpdatePluginSettings(ctx context.Context, sessionID string, pluginID string, values map[string]string) error
	RevokePluginNetworkHost(ctx context.Context, sessionID string, pluginID string, host string) error
	RevokePluginFilesystemPath(ctx context.Context, sessionID string, pluginID string, path string) error
	RevokePluginFilesystemWritePath(ctx context.Context, sessionID string, pluginID string, path string) error
}

// ThemeOperation identifies one lifecycle action supported by theme settings.
type ThemeOperation string

const (
	ThemeOperationInstall   ThemeOperation = "install"
	ThemeOperationUninstall ThemeOperation = "uninstall"
	ThemeOperationApply     ThemeOperation = "apply"
)

// ThemeOperationSettingsServices exposes theme lifecycle changes.
type ThemeOperationSettingsServices interface {
	OperateTheme(ctx context.Context, sessionID string, themeID string, operation ThemeOperation) error
	// InstallMigratedTheme saves a theme mapped from another launcher and selects it.
	InstallMigratedTheme(ctx context.Context, sessionID string, theme common.Theme) error
	SaveAutoTheme(ctx context.Context, sessionID string, name string, lightThemeID string, darkThemeID string, themeID string, overwrite bool) (common.Theme, error)
}

// CloudSettingsServices exposes account, sync, device, billing, storage, and exclusion metadata.
type CloudSettingsServices interface {
	AccountStatus(ctx context.Context, sessionID string) (account.Status, error)
	CloudSyncStatus(ctx context.Context, sessionID string) (cloudsync.ServiceStatus, error)
	CloudDevices(ctx context.Context, sessionID string) (cloudsync.CloudSyncDeviceListResponse, error)
	BillingPlan(ctx context.Context, sessionID string) (account.BillingPlan, error)
	CloudBlobUsage(ctx context.Context, sessionID string, forceRefresh bool) (cloudsync.BlobUsageResponse, cloudsync.BlobLocalCacheStats, error)
	CleanupCloudBlobs(ctx context.Context, sessionID string, scope cloudsync.BlobCleanupScope, sourcePluginID string) (int, error)
	ClearLocalBlobCache(ctx context.Context, sessionID string) (int64, error)
}

// BillingSessionKind identifies the hosted billing flow requested by settings.
type BillingSessionKind string

const (
	BillingSessionCheckout BillingSessionKind = "checkout"
	BillingSessionPortal   BillingSessionKind = "portal"
)

// CloudBootstrapStatus describes the remote state needed to build the recovery form.
type CloudBootstrapStatus struct {
	RemoteKeyVersion             int
	SupportsAuthenticatedRecords bool
	HasRemoteData                bool
	HasRemoteKey                 bool
}

// CloudAccountOperationSettingsServices exposes account lifecycle and billing actions.
type CloudAccountOperationSettingsServices interface {
	LoginAccount(ctx context.Context, sessionID string, email string, password string, lang string) (account.ActionResult, error)
	RegisterAccount(ctx context.Context, sessionID string, email string, password string, lang string) (account.ActionResult, error)
	VerifyAccountEmail(ctx context.Context, sessionID string, email string, code string, lang string) (account.ActionResult, error)
	LogoutAccount(ctx context.Context, sessionID string) error
	ResendAccountVerification(ctx context.Context, sessionID string, email string, lang string) error
	RequestAccountPasswordReset(ctx context.Context, sessionID string, email string, lang string) error
	ConfirmAccountPasswordReset(ctx context.Context, sessionID string, token string, password string, lang string) error
	ChangeAccountPassword(ctx context.Context, sessionID string, currentPassword string, newPassword string, lang string) error
	BillingSession(ctx context.Context, sessionID string, kind BillingSessionKind) (account.BillingSession, error)
	// CreateCloudCheckoutSession starts hosted checkout for a server-provided offer id.
	CreateCloudCheckoutSession(ctx context.Context, sessionID string, offerID string) (account.BillingSession, error)
	// StartCloudTrial activates the server-side card-free trial for the signed-in account.
	StartCloudTrial(ctx context.Context, sessionID string) error
	// RedeemCloudCode exchanges a redeem code for Pro time.
	RedeemCloudCode(ctx context.Context, sessionID string, code string) (account.RedeemCodeResult, error)
}

// CloudSyncOperationSettingsServices exposes bootstrap, manual sync, and device actions.
type CloudSyncOperationSettingsServices interface {
	CloudBootstrapStatus(ctx context.Context, sessionID string) (CloudBootstrapStatus, error)
	StartCloudBootstrap(ctx context.Context, sessionID string, recoveryCode string) error
	PushCloudChanges(ctx context.Context, sessionID string) error
	PullCloudChanges(ctx context.Context, sessionID string) error
	SyncCloud(ctx context.Context, sessionID string) error
	JoinCloudDevice(ctx context.Context, sessionID string) error
	RevokeCloudDevice(ctx context.Context, sessionID string, targetDeviceID string) (*cloudsync.CloudSyncDeviceRevokeResponse, error)
	ListCloudPluginBackups(ctx context.Context, sessionID string) ([]cloudsync.CloudSyncPluginBackupSummary, error)
	RestoreCloudPluginBackup(ctx context.Context, sessionID string, pluginID string) (cloudsync.CloudSyncPluginBackupRestoreResult, error)
	DeleteCloudPluginBackup(ctx context.Context, sessionID string, pluginID string) error
}

// SettingsServices combines typed settings domains exposed by core.
type SettingsServices interface {
	AboutSettingsServices
	UpdateSettingsServices
	RuntimeSettingsServices
	UsageSettingsServices
	DataSettingsServices
	AppearanceSettingsServices
	GeneralSettingsServices
	OnboardingSettingsServices
	HotkeySettingsServices
	AppSettingsServices
	HotkeyInteractionSettingsServices
	WindowManagerSettingsServices
	AICatalogSettingsServices
	AIOperationSettingsServices
	ModelManagementSettingsServices
	ThemeCatalogSettingsServices
	ThemeCurrentSettingsServices
	ThemePreviewSettingsServices
	ThemeOperationSettingsServices
	PluginCatalogSettingsServices
	PluginOperationSettingsServices
	MigrationImportServices
	CloudSettingsServices
	CloudAccountOperationSettingsServices
	CloudSyncOperationSettingsServices
}

// MaxQueryShortcuts limits both hotkey probes and the number of editable suggestions.
const MaxQueryShortcuts = 3

// QueryShortcutServices is an internal launcher capability, independent of plugin SDKs.
type QueryShortcutServices interface {
	QueryShortcuts(context.Context) []plugin.QueryHotkeyRecommendation
	AddQueryShortcut(context.Context, plugin.QueryHotkeyRecommendation) ([]setting.QueryHotkey, error)
	DismissQueryShortcut(context.Context, setting.QueryEntrance) error
}
