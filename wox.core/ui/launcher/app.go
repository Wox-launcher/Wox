package launcher

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/util/diagnostic"

	"wox/common"
	"wox/network"
	"wox/plugin"
	"wox/setting"
	"wox/setting/definition"
	"wox/ui/contract"
	"wox/ui/desktopwidget"
	"wox/ui/idle"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	"wox/ui/settingsrpc"
	woxwidget "wox/ui/widget"
	"wox/ui/woxview"
	wrappedui "wox/ui/wrapped"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/ime"
	"wox/util/screen"
	"wox/util/shell"
)

const (
	defaultWidth     = 760
	defaultMaxResult = 10
	resultRowGap     = 0
)

const (
	launcherWindowID   woxui.WindowID = "wox.launcher"
	settingsWindowID   woxui.WindowID = "wox.settings"
	onboardingWindowID woxui.WindowID = "wox.onboarding"
	chatWindowID       woxui.WindowID = "wox.chat"
)

// pendingResultSelection restores the highlight after RefreshQuery or query undo/redo.
// resultID follows one result when the plugin rebuilds it with the same id.
// preserveIndex keeps the old row when resultID is empty or that result is gone.
type pendingResultSelection struct {
	queryID       string
	index         int
	resultID      string
	preserveIndex bool
	// querySnapshot uses text matching and first-row overflow fallback only for undo/redo.
	querySnapshot *queryResultSelection
}

type plainQuery struct {
	QueryHint        *common.QueryHint `json:"QueryHint,omitempty"`
	QueryID          string            `json:"QueryId"`
	QueryType        string            `json:"QueryType"`
	QueryText        string            `json:"QueryText"`
	QuerySelection   selection         `json:"QuerySelection"`
	QueryScope       queryScope        `json:"QueryScope"`
	QueryRefinements map[string]string `json:"QueryRefinements"`
	ContextData      map[string]string `json:"ContextData"`
}

type queryScope struct {
	Plugins []queryScopePlugin `json:"Plugins,omitempty"`
}

type queryScopePlugin struct {
	PluginID string `json:"PluginId"`
	Command  string `json:"Command,omitempty"`
}

type selection struct {
	Type      string   `json:"Type"`
	Text      string   `json:"Text"`
	FilePaths []string `json:"FilePaths"`
}

func newInputQuery(text string) plainQuery {
	return plainQuery{
		QueryID:          newID(),
		QueryType:        "input",
		QueryText:        text,
		QuerySelection:   selection{FilePaths: []string{}},
		QueryScope:       queryScope{},
		QueryRefinements: map[string]string{},
		ContextData:      map[string]string{},
	}
}

type showAppParams struct {
	// ShowPreviewTitleBar is an internal launcher control for full preview windows.
	ShowPreviewTitleBar bool                         `json:"-"`
	SelectAll           bool                         `json:"SelectAll"`
	Position            position                     `json:"Position"`
	PositionHeight      int                          `json:"PositionHeight"`
	WindowWidth         int                          `json:"WindowWidth"`
	MaxResultCount      int                          `json:"MaxResultCount"`
	QueryHistories      []plainQuery                 `json:"QueryHistories"`
	LaunchMode          string                       `json:"LaunchMode"`
	StartPage           string                       `json:"StartPage"`
	HideQueryBox        bool                         `json:"HideQueryBox"`
	HideToolbar         bool                         `json:"HideToolbar"`
	HideResults         bool                         `json:"HideResults"`
	HidePreviewTags     bool                         `json:"HidePreviewTags"`
	QueryBoxAtBottom    bool                         `json:"QueryBoxAtBottom"`
	HideOnBlur          bool                         `json:"HideOnBlur"`
	RememberPosition    bool                         `json:"-"`
	ShowSource          string                       `json:"ShowSource"`
	RestoreWindow       *common.ActiveWindowSnapshot `json:"-"`
}

type position struct {
	DisplayID string `json:"DisplayID"`
	Type      string `json:"Type"`
	X         int    `json:"X"`
	Y         int    `json:"Y"`
}

type queryResponse struct {
	QueryID             string              `json:"QueryId"`
	Results             []queryResult       `json:"Results"`
	Refinements         []queryRefinement   `json:"Refinements"`
	Layout              queryLayout         `json:"Layout"`
	Context             queryContext        `json:"Context"`
	IsFinal             bool                `json:"IsFinal"`
	QueryStartTimestamp int64               `json:"QueryStartTimestamp"`
	ActionIconRefs      map[string]woxImage `json:"ActionIconRefs"`
}

// resolveActionIconRefs restores response-local action icons before shared widgets see the result batch.
func resolveActionIconRefs(results []queryResult, refs map[string]woxImage) {
	for resultIndex := range results {
		for actionIndex := range results[resultIndex].Actions {
			icon := &results[resultIndex].Actions[actionIndex].Icon
			if icon.ImageType != "iconref" {
				continue
			}
			if resolved, ok := refs[icon.ImageData]; ok {
				*icon = resolved
			}
		}
	}
}

type queryContext struct {
	IsGlobalQuery      bool   `json:"IsGlobalQuery"`
	PluginID           string `json:"PluginId"`
	refinementDefaults contract.RefinementDefaults
	emptyState         launcherview.LauncherEmptyState
}

type queryLayout struct {
	Interactions            *plugin.QueryInteractions `json:"-"`
	Icon                    woxImage                  `json:"Icon"`
	ScopeIcons              []woxImage                `json:"ScopeIcons,omitempty"`
	ResultPreviewWidthRatio *float64                  `json:"ResultPreviewWidthRatio"`
	GridLayout              *gridLayout               `json:"GridLayout"`
	ChatMode                bool                      `json:"ChatMode"`
	WindowWidth             int                       `json:"-"`
	WindowHeight            int                       `json:"-"`
}

type gridLayout struct {
	Columns     int      `json:"Columns"`
	ShowTitle   bool     `json:"ShowTitle"`
	ItemPadding int      `json:"ItemPadding"`
	ItemMargin  int      `json:"ItemMargin"`
	AspectRatio float64  `json:"AspectRatio"`
	Commands    []string `json:"Commands"`
}

type queryRefinement struct {
	ID           string                  `json:"Id"`
	Title        string                  `json:"Title"`
	Type         string                  `json:"Type"`
	Options      []queryRefinementOption `json:"Options"`
	DefaultValue []string                `json:"DefaultValue"`
	Hotkey       string                  `json:"Hotkey"`
	Persist      bool                    `json:"Persist"`
}

type queryRefinementOption struct {
	Value    string   `json:"Value"`
	Title    string   `json:"Title"`
	Icon     woxImage `json:"Icon"`
	Keywords []string `json:"Keywords"`
	Count    *int     `json:"Count"`
}

type queryResult struct {
	SourcePluginID    string
	QueryID           string               `json:"QueryId"`
	ID                string               `json:"Id"`
	Title             string               `json:"Title"`
	SubTitle          string               `json:"SubTitle"`
	Icon              woxImage             `json:"Icon"`
	IconShowContainer bool                 `json:"IconShowContainer"`
	Preview           queryPreview         `json:"Preview"`
	TitleTags         []resultTitleTag     `json:"TitleTags"`
	Tails             []resultTail         `json:"Tails"`
	Actions           []resultAction       `json:"Actions"`
	DragData          *queryResultDragData `json:"DragData"`
	IsGroup           bool                 `json:"IsGroup"`
	Revision          uint64               `json:"-"`
	score, groupScore int64
	listSubTitle      string
	localShellRow     bool
}

type queryResultDragData struct {
	Type                 string   `json:"Type"`
	Files                []string `json:"Files"`
	PreventHideAfterDrag bool     `json:"PreventHideAfterDrag"`
}

func (d *queryResultDragData) isFiles() bool {
	return d != nil && d.Type == "files" && len(d.Files) > 0
}

type resultTitleTag struct {
	Text             string    `json:"Text"`
	Kind             string    `json:"Kind"`
	Labels           []string  `json:"Labels"`
	Tooltip          string    `json:"Tooltip"`
	TooltipAgeFormat string    `json:"-"`
	TooltipSavedAt   time.Time `json:"-"`
}

type resultTail struct {
	Type         string            `json:"Type"`
	Text         string            `json:"Text"`
	TextCategory string            `json:"TextCategory"`
	TextColor    string            `json:"TextColor,omitempty"`
	Image        woxImage          `json:"Image"`
	ImageWidth   *float64          `json:"ImageWidth"`
	ImageHeight  *float64          `json:"ImageHeight"`
	Tooltip      string            `json:"Tooltip"`
	ContextData  map[string]string `json:"ContextData"`
}

const uiReceivedTailTooltip = "onReceivedQueryResults elapsed since Go UI query request"

// appendUIReceivedTails replaces the UI-owned timing tail while preserving core and plugin tails.
func appendUIReceivedTails(results []queryResult, elapsed int64) {
	for index := range results {
		if results[index].IsGroup {
			continue
		}
		tails := results[index].Tails[:0]
		for _, tail := range results[index].Tails {
			if tail.Tooltip != uiReceivedTailTooltip {
				tails = append(tails, tail)
			}
		}
		results[index].Tails = append(tails, resultTail{Type: "text", Text: fmt.Sprintf("%dms", elapsed), TextCategory: "default", Tooltip: uiReceivedTailTooltip})
	}
}

type queryPreview struct {
	// woxViewTree carries validation work across the UI handoff; it is never wire data.
	woxViewTree        *woxview.Tree
	showHiddenFiles    bool
	FallbackText       string            `json:"FallbackText,omitempty"`
	DefaultHidden      bool              `json:"DefaultHidden"`
	PreviewType        string            `json:"PreviewType"`
	PreviewData        string            `json:"PreviewData"`
	WoxViewID          string            `json:"WoxViewID"`
	PreviewOverlayData string            `json:"PreviewOverlayData"`
	PreviewTags        []previewTag      `json:"PreviewTags"`
	PreviewProperties  map[string]string `json:"PreviewProperties"`
	ScrollPosition     string            `json:"ScrollPosition"`
}

type previewTag struct {
	Label          string `json:"Label"`
	Tooltip        string `json:"Tooltip"`
	MiddleEllipsis bool   `json:"-"`
}

type resultAction struct {
	RestoreDefault         bool
	ID                     string            `json:"Id"`
	Type                   string            `json:"Type"`
	Name                   string            `json:"Name"`
	SearchAliases          []string          `json:"SearchAliases"`
	Icon                   woxImage          `json:"Icon"`
	IsDefault              bool              `json:"IsDefault"`
	PreventHideAfterAction bool              `json:"PreventHideAfterAction"`
	ShowInToolbar          bool              `json:"ShowInToolbar"`
	Hotkey                 string            `json:"Hotkey"`
	Form                   []formDefinition  `json:"Form"`
	IsInjectedAction       bool              `json:"IsInjectedAction"`
	IsSystemAction         bool              `json:"IsSystemAction"`
	Tail                   string            `json:"Tail"`
	TailIcon               woxImage          `json:"TailIcon"`
	ContextData            map[string]string `json:"ContextData"`
}

type formDefinition struct {
	defaultApps bool
	// Dynamic row fields keep their indices while an asynchronous catalog changes visibility.
	hidden        bool
	nested        bool
	readOnly      bool
	demoKind      string
	queryEditor   generalQueryEditor
	Type          string              `json:"Type"`
	Value         formDefinitionValue `json:"Value"`
	SearchAliases []string            `json:"SearchAliases"`
}

type formDefinitionValue struct {
	Size                definition.WoxViewSettingSize `json:"Size"`
	ActionLabel         string                        `json:"ActionLabel"`
	Extensions          []string                      `json:"Extensions"`
	HotkeyScope         string                        `json:"Scope"`
	AllowedHotkeyKinds  []string                      `json:"AllowedHotkeyKinds"`
	HotkeyIdentityField string                        `json:"HotkeyIdentityField"`
	Key                 string                        `json:"Key"`
	Label               string                        `json:"Label"`
	Title               string                        `json:"Title"`
	Suffix              string                        `json:"Suffix"`
	DefaultValue        string                        `json:"DefaultValue"`
	Tooltip             string                        `json:"Tooltip"`
	// Filterable shows a search field in a select dropdown.
	Filterable bool `json:"Filterable,omitempty"`
	// ColumnType keeps the original table column type after the row editor maps it to a textbox.
	ColumnType string `json:"ColumnType"`
	// QueryVariableKind selects the {wox:...} picker set for query-variable columns.
	QueryVariableKind string               `json:"QueryVariableKind"`
	VariableOptions   []formVariableOption `json:"VariableOptions"`
	// QueryTest shows the test button that runs this field's value as a launcher query.
	QueryTest         bool              `json:"QueryTest"`
	Content           string            `json:"Content"`
	MaxLines          int               `json:"MaxLines"`
	IsMulti           bool              `json:"IsMulti"`
	Options           []formOption      `json:"Options"`
	Validators        []formValidator   `json:"Validators"`
	Columns           []formTableColumn `json:"Columns"`
	SortColumnKey     string            `json:"SortColumnKey"`
	SortOrder         string            `json:"SortOrder"`
	MaxHeight         int               `json:"MaxHeight"`
	InlineTable       bool              `json:"InlineTable"`
	MinimumRowCount   int               `json:"MinimumRowCount"`
	MinimumRowMessage string            `json:"MinimumRowMessage"`
	UpdateDialogWidth int               `json:"UpdateDialogWidth"`
	EnableSearch      bool              `json:"EnableSearch"`
	SearchColumnKey   string            `json:"SearchColumnKey"`
	Groups            []formTableGroup  `json:"Groups"`
	// Group is the row-editor section this field belongs to after a table column is mapped.
	Group       string              `json:"Group"`
	Rows        []formStatsRow      `json:"Rows"`
	Description string              `json:"Description"`
	Status      string              `json:"Status"`
	Detail      string              `json:"Detail"`
	Actions     []formServiceAction `json:"Actions"`
}

type formServiceAction struct {
	ID      string `json:"ID"`
	Label   string `json:"Label"`
	Primary bool   `json:"Primary"`
	Danger  bool   `json:"Danger"`
	Enabled bool   `json:"Enabled"`
}

type formStatsRow struct {
	Label string `json:"Label"`
	Value string `json:"Value"`
}

type formVariableOption struct {
	Value       string `json:"Value"`
	Label       string `json:"Label"`
	Description string `json:"Description"`
	Icon        string `json:"Icon"`
}

type formTableColumn struct {
	// Transient fields are local to the editor, such as connection test inputs.
	Transient     bool            `json:"-"`
	Extensions    []string        `json:"Extensions"`
	HotkeyScope   string          `json:"Scope"`
	Key           string          `json:"Key"`
	Label         string          `json:"Label"`
	Tooltip       string          `json:"Tooltip"`
	Width         int             `json:"Width"`
	Type          string          `json:"Type"`
	Validators    []formValidator `json:"Validators"`
	SelectOptions []formOption    `json:"SelectOptions"`
	// Filterable shows a search field in this column's select dropdown.
	Filterable         bool     `json:"Filterable,omitempty"`
	TextMaxLines       int      `json:"TextMaxLines"`
	HideInTable        bool     `json:"HideInTable"`
	HideInUpdate       bool     `json:"HideInUpdate"`
	AllowedHotkeyKinds []string `json:"AllowedHotkeyKinds"`
	// EmptyAsZero maps blank editor text to persisted integer 0 (and the reverse on load).
	EmptyAsZero bool `json:"EmptyAsZero"`
	// VisibleWhen hides the column in the add/edit dialog unless another field matches.
	VisibleWhen formTableColumnVisibleWhen `json:"VisibleWhen"`
	// PreviewMatchedApps shows a live indexed-app list under this text column.
	PreviewMatchedApps bool `json:"PreviewMatchedApps"`
	// QueryVariableKind selects the {wox:...} picker set for query-variable columns.
	QueryVariableKind string               `json:"QueryVariableKind"`
	VariableOptions   []formVariableOption `json:"VariableOptions"`
	// QueryTest shows the test button that runs this column's value as a launcher query.
	QueryTest bool `json:"QueryTest"`
	// Group is a formTableGroup.Key. Empty keeps the field ungrouped at the top.
	Group string `json:"Group"`
}

// formTableGroup names a collapsible section in the add/edit row dialog.
type formTableGroup struct {
	Key                string `json:"Key"`
	Title              string `json:"Title"`
	Tooltip            string `json:"Tooltip"`
	CollapsedByDefault bool   `json:"CollapsedByDefault"`
}

// formTableColumnVisibleWhen shows a row-editor field only when another field has one of Values.
type formTableColumnVisibleWhen struct {
	Key    string   `json:"Key"`
	Values []string `json:"Values"`
	Not    bool     `json:"Not,omitempty"`
}

type formOption struct {
	Label string   `json:"Label"`
	Value string   `json:"Value"`
	Icon  woxImage `json:"Icon"`
	// IsSelectAll stores only this option and clears every other selection.
	IsSelectAll bool `json:"IsSelectAll,omitempty"`
	// Group is a translated or i18n section label shown above this option.
	Group            string `json:"Group,omitempty"`
	GroupTooltip     string `json:"GroupTooltip,omitempty"`
	ID               string `json:"ID"`
	DisplayName      string `json:"DisplayName"`
	Description      string `json:"Description"`
	Languages        string `json:"Languages"`
	Recommended      bool   `json:"Recommended"`
	Available        bool   `json:"Available"`
	Status           string `json:"Status"`
	DownloadProgress int    `json:"DownloadProgress"`
	SizeMB           int    `json:"SizeMB"`
	Error            string `json:"Error"`
}

type formValidator struct {
	Type  string             `json:"Type"`
	Value formValidatorValue `json:"Value"`
}

type formValidatorValue struct {
	IsInteger bool   `json:"IsInteger"`
	IsFloat   bool   `json:"IsFloat"`
	Optional  bool   `json:"Optional"`
	HasRange  bool   `json:"HasRange"`
	Min       int    `json:"Min"`
	Max       int    `json:"Max"`
	ErrorKey  string `json:"ErrorKey"`
}

// App composes one launcher instance and coordinates cross-feature transitions.
// Feature controllers own their state and receive only the capabilities they need.
type App struct {
	management      *managementWindows
	helper          *managementChild
	widgets         widgetState
	desktopWidgets  *desktopwidget.Controller
	idleMonitor     idle.Monitor
	wakeMetrics     launcherWakeMetrics
	attention       attentionController
	resultDrag      resultDragController
	decoration      holidayDecorationWindow
	motion          *themeMotion
	motionPlan      *themeMotionPlan
	pendingMotion   atomic.Pointer[themeMotion]
	decorationTimer *time.Timer
	appearance      appearanceController
	requirements    requirementController
	conflicts       triggerConflictController
	quickSelect     quickSelectController
	previews        previewController
	forms           formActionController
	formTables      formTableController
	// hotkeyRecording is shared by Settings, onboarding and launcher forms; only one field records at a time.
	hotkeyRecording  hotkeyRecordingController
	windowGroups     windowGroupEditorController
	offlineIndicator offlineIndicatorState
	mediaIndicator   mediaIndicatorState
	glance           glanceController
	toolbar          toolbarController
	settingsWindow   settingsWindowController
	onboarding       onboardingController
	wrapped          *wrappedui.Controller
	chatWindow       chatWindowController
	chat             chatController
	querySession     queryController
	featureTip       featureTipState
	resultList       resultController
	actions          actionPanelController
	confirmation     *launcherConfirmation
	shellPreview     shellPreviewState
	webView          webViewPreviewController
	nativeFile       nativeFilePreviewController
	fileWindow       *filePreviewSession
	remotePreview    remotePreviewController
	filePreview      filePreviewController
	language         languageCatalog
	tooltips         tooltipController
	imageStore       imageStore

	unsubscribersMu sync.Mutex

	isDev                        bool
	isPrimary                    bool
	instanceName                 string
	sessionID                    string
	windowID                     woxui.WindowID
	services                     contract.Services
	uiCall                       func(func()) error
	uiPost                       func(func()) error
	windows                      *woxui.WindowManager
	instances                    *appInstanceRegistry
	primary                      *App
	destroyOnce                  sync.Once
	unsubscribers                []func()
	lifecycleCtx                 context.Context
	cancel                       context.CancelFunc
	destroyed                    atomic.Bool
	launcher                     *woxui.ManagedWindow
	beforeFocusSwitchInputMethod func() error

	window *woxui.Window
	host   *woxwidget.Host
	// requestedWindowBounds also tracks resizes that GTK has not applied yet.
	requestedWindowBounds woxui.Rect
	resultResizeTimer     *time.Timer

	visible             bool
	showEpoch           woxui.FocusEpoch
	blurredSinceShow    bool
	cancelIdleImageTrim context.CancelFunc
	show                showAppParams
	// permissionFlow remembers which Wox windows the macOS permission guide hid so
	// they can be restored when System Settings is closed.
	permissionFlow *macOSPermissionFlowHost
	// bottomAnchorY keeps QueryBoxAtBottom windows from drifting when DPI
	// round-trips make Bounds().Height slightly larger than the logical height
	// we last requested.
	bottomAnchorY float32
	// automationFocusInstance routes smoke Snapshot/Bounds/Perform to a named
	// secondary when set; empty keeps the primary launcher surface.
	automationFocusInstance string

	// Settings controllers (zero App back-dependency; populated by newApp).
	generalSettings    *generalSettingsController
	appearanceSettings *appearanceSettingsController
	networkSettings    *networkSettingsController
	dataSettings       *dataSettingsController
	cloudSettings      *cloudSettingsController
	runtimeSettings    *runtimeSettingsController
	themeSettings      *themeSettingsController
	pluginSettings     *pluginSettingsController

	aiSettings      *aiSettingsController
	usageSettings   *usageSettingsController
	updateSettings  *updateSettingsController
	privacySettings *privacySettingsController
	aboutSettings   *aboutSettingsController
	hotkeySettings  *hotkeySettingsController
	settingsSearch  *settingsSearchController
	sharedEdit      *sharedEditState

	// appIcon is decoded during app construction so native title bars never start without their icon.
	appIcon *woxui.Image
}

// New creates a launcher whose typed core services are supplied by the process composition root.
func New(isDev bool, services contract.Services) *App {
	windows := woxui.NewWindowManager()
	instances := newAppInstanceRegistry()
	app := newApp(isDev, services, windows, instances, nil, true, "", launcherWindowID)
	app.primary = app
	instances.registerPrimary(app)
	return app
}

// WindowManager returns the process-local registry shared by launcher-owned secondary surfaces.
func (a *App) WindowManager() *woxui.WindowManager {
	return a.windows
}

// newApp builds isolated launcher state while sharing only process-wide window and message infrastructure.
func newApp(isDev bool, services contract.Services, windows *woxui.WindowManager, instances *appInstanceRegistry, primary *App, isPrimary bool, instanceName string, windowID woxui.WindowID) *App {
	sessionID := newID()
	if remote, ok := services.(*settingsrpc.Client); ok {
		sessionID = remote.SessionID
	}
	lifecycleCtx, cancel := context.WithCancel(context.Background())
	if windowID == "" {
		windowID = woxui.WindowID("wox.instance." + sessionID)
	}
	// Title bars draw this at 20 logical px, so 64 px covers 3x scaling; decoding the
	// full 256 px source kept a 256 KB raster per launcher instance for a 20 px glyph.
	appIcon, _ := decodeWoxImageWithTint(appIconImageSource, nil, appIconTitleBarPixels)
	app := &App{
		isDev:        isDev,
		isPrimary:    isPrimary,
		instanceName: instanceName,
		sessionID:    sessionID,
		windowID:     windowID,
		services:     services,
		uiCall:       woxui.Call,
		uiPost:       woxui.Post,
		windows:      windows,
		instances:    instances,
		primary:      primary,
		lifecycleCtx: lifecycleCtx,
		cancel:       cancel,
		appIcon:      appIcon,
		querySession: queryController{
			query:  newInputQuery(""),
			editor: woxui.NewTextEditor(""),
		},
		resultList: resultController{
			selected:      -1,
			hoveredResult: -1,
		},
		settingsWindow: settingsWindowController{tab: "general"},
		appearance: appearanceController{
			palette:        defaultPalette(),
			densityMetrics: launcherDensityMetricsFor(""),
		},
		language: languageCatalog{translations: map[string]string{}},
		imageStore: imageStore{
			images:           map[string]*woxui.Image{},
			imageRequested:   map[string]string{},
			imageVariants:    map[string]string{},
			imageVariantKeys: map[string]string{},
			imageLastUsed:    map[string]uint64{},
			imageErrors:      map[string]string{},
		},
		remotePreview: remotePreviewController{
			remotePreviews:  map[string]queryPreview{},
			previewRequests: map[string]bool{},
		},
		filePreview: filePreviewController{
			filePreviews:           map[string]filePreviewContent{},
			fileRequests:           map[string]bool{},
			filePreviewManualPaths: map[string]bool{},
		},
		previews: previewController{
			mdDocs:         map[string]woxcomponent.MarkdownDocument{},
			previewLayouts: map[string]*textLayoutCache{},
		},
		show: showAppParams{
			WindowWidth:    defaultWidth,
			MaxResultCount: defaultMaxResult,
			StartPage:      setting.StartPageHomepage,
		},
	}
	// Settings controllers exist before binding so feature bindings can wire them.
	deps := CommonDeps{
		Invalidate: app.settingsWindow.invalidateSettingsWindow,
		Translate:  app.language.translate,
		IsDev:      isDev,
		RunOnUI:    app.runOnUI,
	}
	app.sharedEdit = newSharedEditState()
	app.generalSettings = newGeneralSettingsController(deps, app.sharedEdit)
	app.appearanceSettings = newAppearanceSettingsController(deps)
	app.networkSettings = newNetworkSettingsController(deps)
	app.dataSettings = newDataSettingsController(deps)
	app.cloudSettings = newCloudSettingsController(deps)
	app.runtimeSettings = newRuntimeSettingsController(deps)
	app.themeSettings = newThemeSettingsController(deps)
	app.pluginSettings = newPluginSettingsController(deps)
	app.aiSettings = newAISettingsController(deps)
	app.usageSettings = newUsageSettingsController(deps)
	app.updateSettings = newUpdateSettingsController(deps)
	app.privacySettings = newPrivacySettingsController(deps)
	app.aboutSettings = newAboutSettingsController(deps)
	app.hotkeySettings = newHotkeySettingsController(deps)
	app.settingsSearch = newSettingsSearchController(deps)
	app.bindControllers()
	app.unsubscribersMu.Lock()
	app.unsubscribers = append(app.unsubscribers, app.windows.SubscribeMessages(app.windowID, settingsChangedTopic, app.onSharedSettingsChanged))
	app.unsubscribers = append(app.unsubscribers, network.Subscribe(func(enabled bool) {
		_ = app.runOnUI("apply offline mode", func() {
			if enabled {
				app.webView.resetWebView()
			} else {
				app.dismissOfflineIndicatorTooltip()
				app.imageStore.retryErrors()
			}
			if app.window != nil {
				_ = app.window.Invalidate()
			}
			app.settingsWindow.invalidateSettingsWindow()
		})
	}))
	app.unsubscribersMu.Unlock()
	return app
}

// Start connects to core and creates the hidden native window on the UI runtime thread.
func (a *App) Start() error {
	return a.start()
}

// launcherQueryWindowTopmost reports whether the query window shares the always-on-top
// band with overlay HUDs. Windows needs HWND_TOPMOST to stay above other apps.
// macOS floating windows and Linux layer-shell TOP already sit above ordinary
// apps, so the launcher stays below Topmost timer and tooltip overlays.
func launcherQueryWindowTopmost(goos string) bool {
	return goos == "windows"
}

// start initializes one independent launcher session against the shared window runtime.
func (a *App) start() error {
	if a.services == nil {
		return errors.New("core lifecycle services are required")
	}
	if err := a.appearance.reloadTheme(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "load Wox theme, using fallback palette: "+diagnostic.ErrorKind(err))
	}
	if err := a.reloadSettings(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "load Wox settings, using fallback launcher behavior: "+diagnostic.ErrorKind(err))
	}
	if err := a.reloadTranslations(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "load Wox translations, using source labels: "+diagnostic.ErrorKind(err))
	}

	host := woxwidget.NewHost(a.buildLauncher)
	onPresented := a.onThemeFramePresented
	var onEnvironmentChanged func()
	if a.isPrimary {
		onPresented = func(id uint64, at time.Time) {
			a.wakeMetrics.presented(id, at)
			a.onThemeFramePresented(id, at)
			a.onFeatureTipPresented(id)
		}
		// Every top-level window receives the broadcast. Refresh once on the primary launcher.
		onEnvironmentChanged = func() {
			if err := shell.RefreshSearchPath(); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "refresh process PATH failed: "+err.Error())
			}
		}
	}
	launcher, _, err := a.windows.Open(a.windowID, woxui.WindowOptions{
		Title:                     "Wox",
		CanFocusWithoutActivation: true,
		AsyncHeightExpansion:      true,
		// The idle launcher has no results yet, so this first size omits the about-menu-only toolbar.
		Size: woxui.Size{Width: float32(a.show.WindowWidth), Height: a.appearance.densityMetrics.queryBoxHeight + a.appearance.palette.appPadding.Top + a.appearance.palette.appPadding.Bottom},
		// Windows uses HWND_TOPMOST so the query window stays above other apps.
		// macOS floating level and Linux layer-shell TOP already do that without
		// occupying the overlay band, so timer/tooltip HUDs can sit above Wox.
		Topmost: launcherQueryWindowTopmost(runtime.GOOS),
		OnFrame: func(list *woxui.DisplayList, frame woxui.FrameInfo) {
			if !a.motion.repaint(host, list, frame) {
				host.Frame(list, frame)
			}
			a.motion.finishOpening()
			a.trackFeatureTipFrame(host, list.FrameMetricsID(), frame.Size.Height)
			if a.shellPreview.focusPending && host.RequestFocus(shellPreviewFocusKey) {
				a.shellPreview.focusPending = false
			}
			a.decoration.paintForeground(list, frame)
		},
		OnFramePresented:     onPresented,
		OnBoundsChanged:      a.scheduleDecorationPlacement,
		OnBeforeFocus:        a.onBeforeLauncherFocus,
		OnEnvironmentChanged: onEnvironmentChanged,
		OnPointer: func(event woxui.PointerEvent) {
			a.idleMonitor.Activity()
			if event.Kind == woxui.PointerDown {
				a.resultDrag.releaseResultFileDragHold()
			}
			host.Pointer(event)
		},
		OnFileDrop:      a.handleFileDrop,
		OnFileDragEnded: a.resultDrag.handleResultDragEnded,
		OnKey: func(event woxui.KeyEvent) bool {
			a.idleMonitor.Activity()
			if a.confirmation != nil {
				a.handleConfirmationKey(event)
				return true
			}
			if event.Down && event.Key == woxui.KeyBackspace && !event.Repeat {
				util.GetLogger().Debug(a.lifecycleCtx, fmt.Sprintf("launcher backspace: session=%s queryId=%s windowFocused=%t focusedKey=%q composing=%t modifiers=%d",
					a.sessionID, a.querySession.query.QueryID, host.WindowFocused(), host.FocusedKey(), event.Composing, event.Modifiers))
			}
			if event.Down {
				a.resultDrag.releaseResultFileDragHold()
			}
			// Focused controls can consume a key before onKey sees it; any other
			// key still cancels the current hold-to-number gesture.
			if event.Down && !isQuickSelectModifierKey(event) && quickSelectDigit(event.Key) == 0 {
				a.quickSelect.stopQuickSelectLocked()
			}
			if event.Down && !event.Composing && !a.hotkeyRecordingUsesSettingsWindow() && !a.hotkeyRecordingUsesOnboardingWindow() && a.hotkeyRecording.onHotkeyRecordingKey(event) {
				return true
			}
			settingsPluginID := ""
			if a.chat.chatFullscreen {
				settingsPluginID = common.AIChatPluginID
			} else if a.webView.webViewPreviewData != "" {
				settingsPluginID = firstNonEmpty(a.querySession.queryContext.PluginID, common.WebSearchPluginID)
			}
			// Only eligible file details take precedence over the editor's redo chord.
			if a.onFileWindowKey(event) {
				return true
			}
			return a.dispatchWindowKey(event, host, settingsPluginID, a.requestLauncherShortcutClose, a.onKey)
		},
		OnTextInput: func(event woxui.TextInputEvent) {
			if a.confirmation != nil {
				return
			}
			a.idleMonitor.Activity()
			if !host.TextInput(event) {
				a.onTextInput(event)
			}
		},
		OnFocus: func(event woxui.FocusEvent) {
			a.idleMonitor.Activity()
			util.GetLogger().Debug(a.lifecycleCtx, fmt.Sprintf("launcher focus: session=%s queryId=%s epoch=%d active=%t focusedKey=%q visible=%t hideOnBlur=%t",
				a.sessionID, a.querySession.query.QueryID, event.Epoch, event.Active, host.FocusedKey(), a.visible, a.show.HideOnBlur))
			host.SetWindowFocused(event.Active)
			a.onFocus(event)
		},
		OnWebViewHideRequested: func() {
			util.Go(a.lifecycleCtx, "hide launcher from webview toolbar", func() {
				if err := a.hideWindow(true); err != nil {
					util.GetLogger().Warn(a.lifecycleCtx, "hide launcher from webview toolbar failed: "+diagnostic.ErrorKind(err))
				}
			})
		},
		OnWebViewNavigationChanged: func(state woxui.WebViewNavigationState) {
			if a.isDestroyed() || a.webView.webViewPreviewData == "" {
				return
			}
			a.webView.webViewNavigation = state
			if a.window != nil {
				_ = a.window.Invalidate()
			}
		},
		OnClosed: func() {
			host.Dispose()
			a.onLauncherWindowClosed()
		},
		OnCloseRequested: a.closePreviewWindow,
	})
	if err != nil {
		return err
	}
	a.launcher = launcher
	a.window = launcher.Window()
	a.host = host
	host.Attach(a.window)
	if runtime.GOOS == "windows" {
		host.SetLocalAnimationScheduler(a.scheduleLocalAnimation)
	}
	if err := a.window.SetAppearance(a.appearance.palette.isDark()); err != nil {
		return fmt.Errorf("apply Wox UI appearance: %w", err)
	}
	if err := a.window.SetWindowChrome(a.appearance.palette.AppWindowChrome, a.appearance.palette.AppBorderRadius, a.appearance.palette.background.A != 0); err != nil {
		return fmt.Errorf("apply Wox UI chrome: %w", err)
	}
	a.window.SetMonochrome(a.appearance.palette.monochromeWindow())
	if err := a.window.SetFontFamily(a.generalSettings.Data().AppFontFamily); err != nil {
		return fmt.Errorf("apply Wox UI font: %w", err)
	}
	if err := a.window.SetTextInputState(woxui.TextInputState{Enabled: true, CursorRect: woxui.Rect{X: 130, Y: 29, Width: 1, Height: 24}}); err != nil {
		return err
	}

	lifecycleContext, cancelLifecycle := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelLifecycle()
	if a.isPrimary {
		if a.desktopWidgets != nil {
			a.desktopWidgets.Start()
		}
		if err := a.services.Ready(lifecycleContext, a.sessionID); err != nil {
			return fmt.Errorf("notify Wox core that Go UI is ready: %w", err)
		}
	} else if err := a.services.RegisterInstance(lifecycleContext, a); err != nil {
		return fmt.Errorf("register secondary Wox UI instance: %w", err)
	}
	return nil
}

// Close releases the protocol connection after the final native window closes.
func (a *App) Close() error {
	if !a.isPrimary {
		if err := a.chatWindow.closeChatWindow(); err != nil {
			return err
		}
		var launcher *woxui.ManagedWindow
		if err := a.runOnUI("resolve secondary launcher for close", func() {
			launcher = a.launcher
		}); err != nil {
			return err
		}
		if launcher != nil {
			return launcher.Close()
		}
		a.destroySecondary()
		return nil
	}

	a.destroyed.Store(true)
	cancel := a.cancel
	if cancel != nil {
		cancel()
	}
	cleanupErr := a.runOnUI("dispose launcher controllers", a.disposeControllers)
	a.shellPreview.detachRun()
	var closeErr error
	if a.windows != nil {
		closeErr = a.windows.CloseAll()
	}
	a.unsubscribeAll()
	return errors.Join(cleanupErr, closeErr)
}

// Hiding a native window can stop frames without rebuilding the launcher header.
func (a *App) setLauncherVisible(visible bool) {
	if visible && !a.visible {
		a.decoration.opening = true
		if a.isPrimary {
			a.featureTip.showID = newID()
		}
	}
	if visible != a.visible {
		a.idleMonitor.Activity()
	}
	opening := visible && !a.visible
	a.visible = visible
	if opening || !visible {
		a.resetThemeMotion(opening)
	}
	a.syncHomepageWidgetRow()
	if !visible {
		a.cancelConfirmation()
		a.cancelResultResize()
		a.clearFeatureTip()
		a.featureTip.showID = ""
		a.widgets.cachedCharts = nil
		a.prepareOnOpenAutoPageForNextShow()
		a.syncHolidayDecoration()
		a.stopMediaIndicator()
		a.dismissOfflineIndicatorTooltip()
	}
}

func (a *App) showWindow(params showAppParams) error {
	started := time.Now()
	refreshInlinePreview := false
	refreshShellQueryID := ""
	var showErr error
	if err := a.runOnUI("prepare and present launcher", func() {
		launcher := a.launcher
		if launcher == nil {
			showErr = errors.New("launcher window is not initialized")
			return
		}
		if params.WindowWidth <= 0 {
			params.WindowWidth = defaultWidth
		}
		if params.MaxResultCount <= 0 {
			params.MaxResultCount = defaultMaxResult
		}
		a.resultDrag.releaseResultFileDragHold()
		wasVisible := a.visible
		wasBlurred := a.blurredSinceShow
		if !wasVisible {
			a.querySession.clipboardImagePasteGeneration++
		}
		defer func() {
			if showErr != nil {
				a.setLauncherVisible(wasVisible)
				a.blurredSinceShow = wasBlurred
			}
		}()
		a.show = params
		a.querySession.editedSinceShow = false
		// A selection query on the primary launcher is always transient (Space Quick
		// Look preview or a selection-bearing query hotkey). Reopening through the
		// main hotkey must start fresh; otherwise the stale selection context keeps
		// every keystroke pinned to the previous selection query.
		source := common.ShowSource(params.ShowSource)
		if (source == common.ShowSourceDefault || source == common.ShowSourceMainHotkey) && a.querySession.query.QueryType == "selection" {
			a.querySession.queryHintEditorState = queryHintEditor{}
			a.querySession.resetToGlobalInputLocked()
		}
		preserveQuery := a.applyLaunchModeOnShowLocked()
		refreshInlinePreview = !wasVisible && a.previews.hasInlinePreviewToRestore()
		if !wasVisible && preserveQuery && a.previews.pluginPreview.pluginID == common.ShellPluginID &&
			a.resultList.resultsQueryID == a.querySession.query.QueryID &&
			slices.ContainsFunc(a.resultList.results, func(row queryResult) bool { return row.localShellRow }) {
			// The old PTY is gone. Replace its local rows with saved history when the query is retained.
			refreshShellQueryID = a.querySession.query.QueryID
		}
		a.querySession.armHistoryRecall(params.QueryHistories, params.LaunchMode == "continue")
		if params.SelectAll {
			a.querySession.selectEntireQuery()
		}
		a.actions.clearActionPanelStateLocked()
		a.forms.form = nil
		a.blurredSinceShow = false
		a.setLauncherVisible(true)
		a.stopIdleImageTrim()
		a.webView.keepQueryFocusOnWebViewActivate = true
		a.previews.reconcileSelectedPreview()
		a.webView.keepQueryFocusOnWebViewActivate = false
		a.restoreQueryTextInput()

		if showErr = a.window.SetHideOnBlur(params.HideOnBlur); showErr != nil {
			return
		}
		// Explorer type-to-search re-Shows the same secondary on every key.
		// Keep resizing in place so the initial position cannot fight its bottom anchor.
		if wasVisible && params.QueryBoxAtBottom {
			showErr = a.applyWindowBoundsOnUI(false)
		} else {
			showErr = a.applyWindowBoundsAtShowPosition()
		}
		if showErr != nil {
			return
		}
		// Bind the startup homepage generation before native input can replace it.
		if !preserveQuery && a.shouldRequestStartPage() {
			if showErr = a.requestStartPage(); showErr != nil {
				return
			}
		}
		if !wasVisible {
			after := launcher.Window().FrameSequence()
			if a.isPrimary {
				a.wakeMetrics.begin(started, after)
			}
			if m := a.motion; m != nil && m.waitingForWake {
				m.afterFrame = after
				a.pendingMotion.Store(m)
			}
		}
		a.prepareEmbeddedHolidayDecorationBeforeShow()
		if !wasVisible {
			a.prepareLauncherPlacement()
		}
		epoch, err := launcher.Show()
		if err != nil {
			showErr = err
			a.wakeMetrics.cancel(started)
			return
		}
		a.showEpoch = epoch
		a.noteTutorialLauncherShown(source, a.querySession.query.QueryText)
		// Native input can run as soon as this UI turn returns.
		a.restoreQueryFocusAfterShow()
		a.scheduleHolidayDecorationOnShow()
	}); err != nil {
		return err
	}
	if showErr != nil {
		return showErr
	}
	if err := a.notifyShown(); err != nil {
		return err
	}
	if refreshInlinePreview {
		util.GetLogger().Info(a.lifecycleCtx, "refresh inline WebView state after launcher restore")
		if err := a.RefreshQuery(a.lifecycleCtx, common.RefreshQueryOptions{PreserveSelectedIndex: true}); err != nil {
			return err
		}
	}
	if refreshShellQueryID != "" {
		if err := a.RefreshQuery(a.lifecycleCtx, common.RefreshQueryOptions{PreserveSelectedIndex: true, ExpectedQueryId: refreshShellQueryID}); err != nil {
			return err
		}
	}
	util.Go(a.lifecycleCtx, "refresh glance after window shown", func() {
		a.glance.refreshGlance("windowShown", "", nil)
	})
	return nil
}

// shouldSwitchInputMethodBeforeFocus reports whether native show should switch to a Latin
// input source before AppKit binds an IMK session to the query view.
func (a *App) shouldSwitchInputMethodBeforeFocus() bool {
	return a.generalSettings != nil &&
		a.generalSettings.Data().SwitchInputMethodABC &&
		a.queryCanFocus() &&
		!(a.webView.isWebViewFullPreviewWindow() && a.webView.isGlobalWebViewPreview())
}

func (a *App) onBeforeLauncherFocus() {
	a.querySession.switchedInputMethodBeforeFocusAt = time.Time{}
	if !a.shouldSwitchInputMethodBeforeFocus() {
		return
	}
	switchFn := a.beforeFocusSwitchInputMethod
	if switchFn == nil {
		switchFn = ime.SwitchInputMethodABC
	}
	if err := switchFn(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "switch input method before focus failed: "+diagnostic.ErrorKind(err))
		return
	}
	a.querySession.switchedInputMethodBeforeFocusAt = time.Now()
}

// restoreQueryFocusAfterShow resets retained preview focus once the visible query tree is mounted.
func (a *App) restoreQueryFocusAfterShow() bool {
	if a.webView.isWebViewFullPreviewWindow() && a.webView.isGlobalWebViewPreview() {
		// A hotkey query can finish before Show; keep its pending page-focus handoff.
		a.webView.beginWebViewKeyboardFocus()
		return false
	}
	if a.isPreviewOnlyWindow() && a.shellPreviewHasLiveInput() {
		a.focusLiveShellPreview()
		return false
	}
	// A restored WebView must not retry page focus after the query box is selected.
	a.webView.webViewWantKeyboardFocus = false
	if a.host == nil || !a.queryCanFocus() {
		return false
	}
	a.host.RequestFocus(launcherview.LauncherQueryInputKey)
	if !a.host.HasFocus(launcherview.LauncherQueryInputKey) {
		return false
	}
	a.restoreQueryTextInput()
	return true
}

func (a *App) woxViewPreviewFocused() bool {
	if a == nil || a.host == nil || a.previews.woxView == nil || a.previews.woxViewKey == "" {
		return false
	}
	prefix := "preview/" + a.previews.woxViewKey + "/"
	return strings.HasPrefix(string(a.host.FocusedKey()), prefix)
}

func (a *App) hideWindow(notify bool) error {
	// Secondaries are named and can coexist (selection, explorer, tray, webview).
	// Only cacheable WebView panels hide-and-retain so navigation can resume;
	// every other secondary still destroys on dismiss.
	if !a.isPrimary && !a.shouldRetainSecondaryOnHide() {
		var restoreWindow *common.ActiveWindowSnapshot
		if err := a.runOnUI("capture launcher source window", func() {
			if a.show.RestoreWindow != nil {
				snapshot := *a.show.RestoreWindow
				restoreWindow = &snapshot
			}
		}); err != nil {
			return err
		}
		closeErr := a.Close()
		if restoreWindow != nil && a.services != nil {
			if err := a.services.RestoreActiveWindow(context.Background(), a.sessionID, *restoreWindow); err != nil {
				util.GetLogger().Warn(context.Background(), fmt.Sprintf("restore launcher source window after hide: %v", err))
			}
		}
		return closeErr
	}

	var launcher *woxui.ManagedWindow
	alreadyHidden := false
	var hideErr error
	var lastPosition setting.SavedWindowPosition
	saveLast := false
	if err := a.runOnUI("prepare launcher hide", func() {
		if !a.visible {
			alreadyHidden = true
			return
		}
		a.cancelFilePreviewWindow()
		if a.isPrimary && a.show.RememberPosition {
			lastPosition, saveLast = a.captureLauncherOriginLocked()
		}
		a.actions.clearActionPanelStateLocked()
		a.resultList.refinementPicker = refinementPicker{}
		a.resultList.refinementFocusPending = ""
		a.forms.form = nil
		a.quickSelect.stopQuickSelectLocked()
		// Clear visible before native Hide so synchronous focus-out callbacks do not
		// re-enter hide, and unmap the toplevel before detaching any embedded top accessory.
		a.idleMonitor.Activity()
		a.visible = false
		a.blurredSinceShow = false
		a.wakeMetrics.cancel(time.Time{})
		a.bottomAnchorY = 0
		a.glance.stopGlanceLocked(false)
		a.dismissLauncherHoverTooltipsOnUI()
		launcher = a.launcher
		a.previews.reconcileSelectedPreview()
		a.requirements.requirementForm = nil
		a.conflicts.triggerConflict = nil
		a.chat.resetChatPreview()
		a.webView.clearWebViewPreviewModeLocked()
		if launcher != nil {
			hideErr = launcher.Hide()
			if hideErr == nil {
				a.scheduleIdleImageTrim()
			}
		}
		a.setLauncherVisible(false)
	}); err != nil {
		return err
	}
	if alreadyHidden {
		return nil
	}
	if launcher == nil {
		return errors.New("launcher window is not initialized")
	}
	if hideErr != nil {
		return hideErr
	}
	if saveLast {
		if err := saveLastWindowOrigin(lastPosition); err != nil {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("save last window location: %v", err))
		}
	}
	if notify {
		return a.notifyHidden()
	}
	return nil
}

// shouldRetainSecondaryOnHide keeps only cacheable WebView secondaries alive across hide.
func (a *App) shouldRetainSecondaryOnHide() bool {
	retain := false
	if err := a.runOnUI("inspect secondary webview retain", func() {
		retain = a.hasCacheableWebViewPreviewLocked()
	}); err != nil {
		return false
	}
	return retain
}

// hasCacheableWebViewPreviewLocked reports an active WebView preview that opted into session reuse.
func (a *App) hasCacheableWebViewPreviewLocked() bool {
	if strings.TrimSpace(a.webView.webViewPreviewData) == "" {
		return false
	}
	data, err := decodeWebViewPreview(a.webView.webViewPreviewData)
	if err != nil {
		return false
	}
	return data.HTML != "" || !data.CacheDisabled
}

// closePreviewWindow dismisses only the launcher instance that owns the preview.
func (a *App) closePreviewWindow() {
	util.Go(a.lifecycleCtx, "close launcher from preview close", func() {
		if err := a.hideWindow(true); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "close launcher from preview close failed: "+diagnostic.ErrorKind(err))
		}
	})
}

// captureLauncherOriginLocked records the logical origin and its actual native monitor.
func (a *App) captureLauncherOriginLocked() (setting.SavedWindowPosition, bool) {
	if a.window == nil {
		return setting.SavedWindowPosition{}, false
	}
	bounds, err := a.window.Bounds()
	if err != nil {
		return setting.SavedWindowPosition{}, false
	}
	if x, y, ok := a.launcherDesktopOrigin(); ok {
		bounds.X, bounds.Y = float32(x), float32(y)
	}
	position := setting.SavedWindowPosition{X: roundLogicalCoordinate(bounds.X), Y: roundLogicalCoordinate(bounds.Y), Width: roundLogicalCoordinate(bounds.Width), Height: roundLogicalCoordinate(bounds.Height), Valid: true}
	if displays, err := screen.ListDisplays(); err == nil {
		if display, err := a.window.BoundsDisplay(bounds, true, displays); err == nil && display.ID != "" {
			area := display.WorkArea
			if area.IsEmpty() {
				area = display.Bounds
			}
			position.DisplayID, position.WorkX, position.WorkY = display.ID, area.X, area.Y
		}
	}
	return position, true
}

func roundLogicalCoordinate(value float32) int {
	if value >= 0 {
		return int(value + 0.5)
	}
	return int(value - 0.5)
}

// saveLastWindowOrigin writes one local value before the next show reads it.
func saveLastWindowOrigin(position setting.SavedWindowPosition) error {
	woxSetting := setting.CurrentWoxSetting()
	if woxSetting == nil || woxSetting.ShowPosition == nil || woxSetting.ShowPosition.Get() != setting.PositionTypeLastLocation {
		return nil
	}
	if woxSetting.LastWindowPosition == nil {
		return nil
	}
	previous := woxSetting.LastWindowPosition.Get()
	if previous == position {
		return nil
	}
	return woxSetting.LastWindowPosition.Set(position)
}

func (a *App) onFocus(event woxui.FocusEvent) {
	if event.Active {
		a.blurredSinceShow = false
		a.releaseTrayQueryKeyboardGrab()
		a.notifyQueryBoxFocusOnWindowActivation()
		return
	}
	a.querySession.queryFocusNotifiedInActiveWindow = false
	a.querySession.switchedInputMethodBeforeFocusAt = time.Time{}
	a.querySession.clipboardImagePasteGeneration++
	if !a.visible {
		return
	}
	// Before the helper is ready, losing focus cancels the launch so a late
	// window cannot steal focus. After handoff, keep the query mounted until
	// the helper reports whether the user dismissed it or switched apps.
	if a.fileWindow != nil {
		if a.fileWindow.handoff {
			return
		}
		a.cancelFilePreviewWindow()
	}
	// Result file drag visibility is owned by PreventHideAfterDrag, not hide-on-blur.
	if a.resultDrag.resultFileDragActive {
		return
	}
	// A Wayland popup must go away before its parent unmaps, including
	// transient launchers that hide here without going through hideWindow.
	if a.window.PopupParentID() != "" {
		a.dismissLauncherHoverTooltipsOnUI()
	}
	hideOnBlur := a.show.HideOnBlur
	launcher := a.launcher
	// A pop-out still uses this session's services after the launcher loses focus.
	retainSecondary := a.isPrimary || a.chatWindow.chatWindowOpen() || a.hasCacheableWebViewPreviewLocked()
	var lastPosition setting.SavedWindowPosition
	saveLast := false
	if hideOnBlur && a.isPrimary && a.show.RememberPosition {
		lastPosition, saveLast = a.captureLauncherOriginLocked()
	}
	if hideOnBlur {
		a.resultList.refinementPicker = refinementPicker{}
		a.resultList.refinementFocusPending = ""
		a.idleMonitor.Activity()
		a.visible = false
		a.blurredSinceShow = false
		a.bottomAnchorY = 0
		a.glance.stopGlanceLocked(false)
		if !retainSecondary {
			a.setLauncherVisible(false)
			util.Go(a.lifecycleCtx, "close secondary launcher after blur", func() {
				if err := a.Close(); err != nil {
					util.GetLogger().Warn(a.lifecycleCtx, "close secondary launcher after blur failed: "+diagnostic.ErrorKind(err))
				}
			})
			return
		}
		a.previews.reconcileSelectedPreview()
		if launcher != nil {
			if err := launcher.Hide(); err == nil {
				a.scheduleIdleImageTrim()
			}
		}
		a.setLauncherVisible(false)
		a.chat.resetChatPreview()
		a.webView.clearWebViewPreviewModeLocked()
	} else {
		a.blurredSinceShow = true
	}
	if saveLast {
		if err := saveLastWindowOrigin(lastPosition); err != nil {
			util.GetLogger().Warn(context.Background(), "save last window location after blur failed: "+diagnostic.ErrorKind(err))
		}
	}
	util.Go(a.lifecycleCtx, "notify launcher focus change", func() {
		if hideOnBlur {
			if err := a.notifyHidden(); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "notify Wox core after blur hide failed: "+diagnostic.ErrorKind(err))
			}
			return
		}
		if err := a.notifyFocusLost(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "notify Wox core after focus loss failed: "+diagnostic.ErrorKind(err))
		}
	})
}

func (a *App) lifecycleContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 3*time.Second)
}

func (a *App) notifyShown() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return a.services.Shown(ctx, a.sessionID)
}

func (a *App) notifyHidden() error {
	ctx, cancel := a.lifecycleContext()
	defer cancel()
	return a.services.Hidden(ctx, a.sessionID)
}

func (a *App) notifyFocusLost() error {
	if !a.isPrimary {
		return nil
	}
	ctx, cancel := a.lifecycleContext()
	defer cancel()
	return a.services.FocusLost(ctx, a.sessionID)
}

func (a *App) notifySettingViewChanged(inSettingView bool) error {
	ctx, cancel := a.lifecycleContext()
	defer cancel()
	return a.services.SettingViewChanged(ctx, a.sessionID, inSettingView)
}

// beginQueryGenerationLocked stamps a new query generation in place. Every field it
// clears describes the results some earlier generation produced, so a caller that mints
// a QueryID without clearing them keeps reporting that older state for the new query.
// Callers that replace the whole query, such as setQuery, own this bookkeeping already.
func (a *App) beginQueryGenerationLocked() {
	a.cancelConfirmation()
	a.idleMonitor.Activity()
	a.querySession.releaseRefreshResultHoldLocked()
	a.querySession.startNewGeneration()
	a.resultList.pendingSelection = nil
}

// clearQueryAccessoriesLocked drops the controls and previews that belonged to a replaced query.
func (a *App) clearQueryAccessoriesLocked() {
	a.resultList.clearRefinements()
	a.querySession.completionHint = nil
	a.actions.clearActionPanelStateLocked()
	a.forms.form = nil
	a.previews.reconcileSelectedPreviewOnUI()
	a.requirements.requirementForm = nil
	a.conflicts.triggerConflict = nil
	a.chat.resetChatPreview()
	a.webView.clearWebViewPreviewModeLocked()
}

func (a *App) setQuery(query plainQuery) {
	a.replaceQuery(query, true)
}

// resetQuery replaces the query without creating an undo step, used for session clears.
func (a *App) resetQuery(query plainQuery) {
	a.replaceQuery(query, false)
}

// replaceQuery installs a complete query. When rememberPrevious is set, Ctrl/Cmd+Z
// restores the prior query box state, including plugin context from ChangeQuery.
func (a *App) replaceQuery(query plainQuery, rememberPrevious bool) {
	a.cancelConfirmation()
	a.idleMonitor.Activity()
	var previous queryHintSnapshot
	var previousUndo []queryHintSnapshot
	if rememberPrevious {
		previous = a.querySession.captureQuerySnapshot()
		previousUndo = append([]queryHintSnapshot(nil), a.querySession.queryHintEditorState.undo...)
	}
	if query.QueryID == "" {
		query.QueryID = newID()
	}
	if query.QueryType == "" {
		query.QueryType = "input"
	}
	a.querySession.queryHintEditorState = queryHintEditor{}
	hasExplicitHint := query.QueryHint != nil
	query.QueryHint = query.QueryHint.Clone()
	query.QueryHint = query.QueryHint.NormalizeForQuery(query.QueryType, query.QueryText)
	a.querySession.query = query
	a.syncHomepageWidgetRow()
	a.resultList.pendingSelection = nil
	a.querySession.previousQueryWasGlobal = false
	a.querySession.queryContext = queryContext{}
	a.querySession.queryContextKnown = false
	a.querySession.editor.SetText(query.QueryText, false)
	if query.QueryHint != nil {
		if len(query.QueryHint.Elements) == 0 {
			// Paint-only declarations must not create editor slots or replace typed text.
			a.querySession.queryHintEditorState.paintHint = query.QueryHint.PrepareHighlights()
			a.querySession.query.QueryHint = nil
		} else {
			a.querySession.installQueryHint(query.QueryHint.PrepareHighlights())
		}
	} else if !hasExplicitHint && query.QueryType == "input" {
		// Indicator and other ChangeQuery replacements resolve the same guidance as typing.
		a.querySession.query.QueryText = a.querySession.updateQueryHintText(query.QueryText)
	}
	a.querySession.resetQueryTransitionLocked()
	a.querySession.releaseRefreshResultHoldLocked()
	a.querySession.resetQueryLoadingLocked()
	a.querySession.queryComplete = false
	a.resultList.clearRows()
	a.glance.stopGlanceLocked(true)
	a.clearQueryAccessoriesLocked()
	a.restoreQueryTextInput()
	if rememberPrevious {
		a.querySession.queryHintEditorState.undo = previousUndo
		if !querySnapshotSameContent(previous, a.querySession.captureQuerySnapshot()) {
			a.querySession.appendQueryUndo(previous)
		}
	}
	_ = a.window.Invalidate()
}

// applyLaunchModeOnShowLocked resets stale launcher state unless this show action carries an explicit query.
func (a *App) applyLaunchModeOnShowLocked() bool {
	preserveQuery := a.shouldPreserveQueryOnShowLocked()
	if a.show.LaunchMode == "fresh" && !preserveQuery {
		a.resetQuery(newInputQuery(""))
	}
	return preserveQuery
}

// shouldPreserveQueryOnShowLocked mirrors Flutter's incoming-query preservation:
// selection/query-hotkey/tray/quickjump/deeplink shows inject a new query payload on show, and
// continue mode keeps an existing input or selection query. Both must survive the
// MRU/blank start-page handling that otherwise replaces an empty input query.
func (a *App) shouldPreserveQueryOnShowLocked() bool {
	switch a.show.ShowSource {
	case "query_hotkey", "selection", "tray_query", "quickjump", "deeplink", "desktop_widget":
		return true
	}
	if a.show.LaunchMode == "continue" {
		if a.querySession.query.QueryType == "selection" {
			return true
		}
		return a.querySession.query.QueryType == "input" && (a.querySession.query.QueryText != "" || len(a.querySession.query.QueryScope.Plugins) > 0)
	}
	return false
}

// usePinYin is a cross-domain reader for the general-domain UsePinYin setting.
// Query, action filter, settings search, plugin catalog search, and table search all use pinyin matching when this is on.
func (a *App) usePinYin() bool {
	return a.generalSettings.Data().UsePinYin
}

func (a *App) applyResults(queryID string, results []queryResult, layout *queryLayout, refinements *[]queryRefinement, context *queryContext, queryStartTimestamp int64, complete bool) {
	if a.destroyed.Load() || queryID == "" || queryID != a.querySession.query.QueryID {
		return
	}
	if a.querySession.holdRefreshResultsLocked(queryID, results, layout, refinements, context, queryStartTimestamp, complete) {
		return
	}
	a.querySession.releaseRefreshResultHoldLocked()
	if a.isDev && a.generalSettings.Data().ShowPerformanceTail && a.generalSettings.Data().ShowPerformanceTailUIReceived && queryStartTimestamp > 0 {
		appendUIReceivedTails(results, max(int64(0), time.Now().UnixMilli()-queryStartTimestamp))
	}
	for index := range results {
		if results[index].QueryID == "" {
			results[index].QueryID = queryID
		}
	}
	if len(results) > 0 || complete {
		a.querySession.resetQueryLoadingLocked()
	}
	a.querySession.resetQueryTransitionLocked()
	// Restore temporary manual content before publishing a replacement with the same result ID.
	if a.webView.webViewFullscreen {
		a.webView.clearWebViewPreviewModeLocked()
	}
	if refinements != nil {
		if a.applyRefinementDefaults(queryID, context, *refinements, complete) {
			return
		}
		a.applyRefinementsLocked(*refinements)
	}
	a.resultList.publishRows(queryID, results)
	if a.visible && common.ShowSource(a.show.ShowSource) == common.ShowSourceMainHotkey {
		a.noteTutorialResults(a.querySession.query.QueryText, results)
	}
	previousPage := a.resultList.layout.Interactions
	a.querySession.queryComplete = complete
	enterChatMode := layout != nil && layout.ChatMode
	if layout != nil {
		a.resultList.layout = *layout
		if !layout.ChatMode {
			a.chat.chatFullscreen = false
		}
	}
	if context != nil {
		a.querySession.queryContext = *context
		a.querySession.queryContextKnown = true
	}
	glanceEligible := a.glanceEligibleLocked()
	refreshGlance := glanceEligible && a.glance.glanceItem == nil && !a.glance.glanceLoading
	if glanceEligible && a.glance.glanceItem != nil && !a.glance.glanceLoading && a.glance.glanceTimer == nil {
		a.glance.scheduleGlanceRefreshLocked(a.generalSettings.Data().PrimaryGlance)
	} else if !glanceEligible {
		a.glance.stopGlanceLocked(true)
	}
	a.resultList.restoreSelection(queryID, complete)
	if callbacks := a.resultList.layout.Interactions; callbacks != nil {
		if previousPage == nil || previousPage.PageID != callbacks.PageID {
			a.resultList.resultScroll.offset = callbacks.ScrollOffset
			a.resultList.resultScrollDetached = callbacks.ScrollOffset > 0
		}
		if index := resultIndexByID(results, callbacks.SelectedResultID); callbacks.SelectedResultID != "" && index >= 0 {
			a.resultList.selected = index
		}
	}
	a.forms.reconcileForm(queryID, results, a.resultList.layout.Interactions)
	// A live form is the page itself. Only enter it once, so edits and dismissal survive refreshes.
	if page := a.resultList.layout.Interactions; page != nil && page.Form != nil && a.forms.form == nil &&
		(previousPage == nil || previousPage.PageID != page.PageID || previousPage.Form == nil) && len(results) == 1 {
		for _, action := range results[0].Actions {
			if action.Type == "form" && len(action.Form) > 0 {
				a.forms.openFormAction(results[0], action)
				break
			}
		}
	}
	a.notifySelectedResult()
	closedActionPanel := false
	if a.actions.shouldSyncActionPanelWithResults() && len(a.actions.currentActionPanelEntries()) == 0 {
		closedActionPanel = a.actions.resetActionPanelLocked()
	} else if a.actions.shouldSyncActionPanelWithResults() {
		a.actions.normalizeActionSelectionLocked()
	}
	a.previews.reconcileSelectedPreview()
	if enterChatMode {
		a.chat.enterChatMode()
	}
	if closedActionPanel {
		a.restoreQueryTextInput()
	}
	if refreshGlance {
		util.Go(a.lifecycleCtx, "refresh glance after query results", func() {
			a.glance.refreshGlance("manualRefresh", "", nil)
		})
	}
	if !complete && runtime.GOOS == "windows" && a.decoration.nativeAccessory && a.motion != nil && a.motion.accessory.timer != nil {
		a.scheduleResultResize()
		return
	}
	a.cancelResultResize()
	a.resizeForResults()
}

// Windows prepares a new native frame synchronously for each height change.
// Keep publishing every batch, but let provisional sizes and redraw requests
// share one frame while the top accessory animates. Never delay final results.
func (a *App) scheduleResultResize() {
	if a.resultResizeTimer != nil {
		return
	}
	post := a.uiPost
	if post == nil {
		post = woxui.Post
	}
	var timer *time.Timer
	timer = time.AfterFunc(themeFrameInterval, func() {
		_ = post(func() {
			if a.resultResizeTimer != timer {
				return
			}
			a.resultResizeTimer = nil
			if a.visible && !a.isDestroyed() && a.querySession.query.QueryID == a.resultList.resultsQueryID {
				a.resizeForResults()
			}
		})
	})
	a.resultResizeTimer = timer
}

// A queued callback must not resize a hidden window or supersede final results.
func (a *App) cancelResultResize() {
	if a.resultResizeTimer != nil {
		a.resultResizeTimer.Stop()
		a.resultResizeTimer = nil
	}
}

// Queue the state update before resizing so macOS can consume it in the
// synchronous target-size frame instead of rendering the same state twice.
func (a *App) resizeForResults() {
	_ = a.window.InvalidateInteractive()
	if err := a.applyWindowBounds(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "resize launcher for query results failed: "+diagnostic.ErrorKind(err))
	}
}

// launcherResultAreaHeight sizes the result viewport for list and grid.
// The full-height budget is the list contract: container padding plus
// MaxResultCount list rows. Grid content is capped to that same row budget so a
// full grid window matches a full list window.
func launcherResultAreaHeight(results []queryResult, layout queryLayout, width float32, maxResults, resultRowHeight, resultPaddingTop, resultPaddingBottom int, density launcherDensityMetrics) int {
	if len(results) == 0 || maxResults <= 0 {
		return 0
	}
	contentHeight := 0
	if layout.GridLayout != nil {
		contentHeight = min(gridResultsHeight(results, gridLayoutProps(width, layout.GridLayout, density)), maxResults*resultRowHeight)
	} else {
		visibleRows := listVisibleRowCount(results, maxResults)
		contentHeight = int(listResultsContentHeight(results[:visibleRows], 0, 0, float32(resultRowHeight), density.groupHeaderHeight(), float32(resultRowGap)))
	}
	return resultPaddingTop + resultPaddingBottom + contentHeight
}

// resultAreaHeightLocked resolves the same logical geometry for refresh snapshots and window sizing.
func (a *App) resultAreaHeightLocked(results []queryResult, layout queryLayout) int {
	width := a.show.WindowWidth
	if width <= 0 {
		width = defaultWidth
	}
	if layout.WindowWidth > 0 {
		width = layout.WindowWidth
	}
	if a.webView.webViewFullscreen && a.webView.webViewPreviewWidth > 0 {
		width = a.webView.webViewPreviewWidth
	}
	contentWidth := max(float32(0), float32(width)-2*a.appearance.palette.AppContentInset)
	if a.appearance.palette.Surfaces != nil {
		extra := a.appearance.palette.Surfaces.ContentInsets
		contentWidth = max(0, contentWidth-extra.Left-extra.Right)
	}
	maxResults := a.show.MaxResultCount
	if maxResults <= 0 {
		maxResults = defaultMaxResult
	}
	paddingTop, paddingBottom := int(a.appearance.palette.resultContainerPadding.Top), int(a.appearance.palette.resultContainerPadding.Bottom)
	if layout.GridLayout == nil && len(results) > 0 {
		padding := launcherListPadding(a.appearance.palette, a.show)
		paddingTop, paddingBottom = int(padding.Top), int(padding.Bottom)
	}
	density := a.appearance.densityMetrics.normalized()
	return launcherResultAreaHeight(results, layout, contentWidth, maxResults, int(density.resultRowHeight(a.appearance.palette)), paddingTop, paddingBottom, density)
}

// A tray popup without a query box has no other loading indicator. Give it
// feedback on the first frame, before the delayed query spinner would start.
func (a *App) emptyResultsState() launcherview.LauncherEmptyState {
	q := &a.querySession
	trayPopup := a.show.HideQueryBox && common.ShowSource(a.show.ShowSource) == common.ShowSourceTrayQuery
	if len(a.resultList.results) != 0 || a.show.HideResults || (a.show.HideQueryBox && !trayPopup) ||
		a.previews.pluginPreview.preview != nil || a.resultList.layout.ChatMode {
		return launcherview.LauncherEmptyState{}
	}
	if !q.queryComplete {
		if trayPopup {
			return launcherview.LauncherEmptyState{Title: "i18n:ui_query_loading", Loading: true}
		}
		// Preserve feedback across same-scope edits without reporting completion.
		return q.transitionEmptyState
	}
	if a.resultList.resultsQueryID != q.query.QueryID {
		return launcherview.LauncherEmptyState{}
	}
	if q.queryContextKnown && !q.queryContext.IsGlobalQuery && q.queryContext.PluginID != "" {
		if state := q.queryContext.emptyState; state.Title != "" {
			return state
		}
	} else if !trayPopup {
		return launcherview.LauncherEmptyState{}
	}
	return launcherview.LauncherEmptyState{Title: "i18n:ui_no_matches"}
}

// Keep a hidden-query popup at least one row tall even when the theme's
// bottom padding alone would make the window height positive.
func (a *App) emptyResultsHeight(density launcherDensityMetrics, resultRowHeight int) int {
	height := int(density.scaled(a.emptyResultsState().Height()))
	if a.show.HideQueryBox && height > 0 {
		return max(height, resultRowHeight)
	}
	return height
}

func (a *App) applyWindowBounds() error {
	return a.applyWindowBoundsWithPlacement(false)
}

func (a *App) applyWindowBoundsAtShowPosition() error {
	return a.applyWindowBoundsWithPlacement(true)
}

// applyWindowBoundsWithPlacement keeps state reads and native resizing in one UI turn.
func (a *App) applyWindowBoundsWithPlacement(useShowPosition bool) error {
	var boundsErr error
	if err := a.runOnUI("apply launcher window bounds", func() {
		boundsErr = a.applyWindowBoundsOnUI(useShowPosition)
	}); err != nil {
		return err
	}
	return boundsErr
}

// applyWindowBoundsOnUI prevents an older hotkey layout from overwriting newer query results.
func (a *App) applyWindowBoundsOnUI(useShowPosition bool) error {
	if runtime.GOOS == "darwin" && a.window != nil {
		controls := woxui.TitleBarControls{}
		snapshot := viewSnapshot{
			show: a.show, results: a.resultList.results, selected: a.resultList.selected, layout: a.previews.selectedPreviewLayout(),
			chatFullscreen: a.chat.chatFullscreen, webViewFullscreen: a.webView.webViewFullscreen, terminalFullscreen: a.shellPreview.fullscreen,
		}
		if launcherPreviewTitleBarVisible(snapshot) {
			controls = woxui.TitleBarControls{Height: launcherview.SettingsTitleBarHeight, Close: true}
		}
		if err := a.window.SetTitleBarControls(controls); err != nil {
			return err
		}
	}
	params := a.show
	results := a.resultList.results
	resultCount := len(results)
	layout := a.previews.selectedPreviewLayout()
	refinementVisible := len(a.resultList.refinements) > 0 && a.resultList.refinementOpen && !params.HideQueryBox
	actionPanel := a.actions.actionPanel
	palette := a.appearance.palette
	densityMetrics := a.appearance.densityMetrics.normalized()
	queryText := a.querySession.editor.State().Text
	formHeight := 0
	if a.forms.form != nil {
		formHeight = int(densityMetrics.scaled(formContentMaximumHeight) + 2*densityMetrics.scaled(10))
	}
	toolbarMessageVisible := a.toolbar.effectiveToolbarMessage() != nil
	chatFullscreen := a.chat.chatFullscreen
	previewFullscreen := a.isPreviewFullscreen()
	var queryFormResult *queryResult
	previewVisible := false
	if result, ok := a.previews.pluginPreview.result(); ok {
		previewVisible = launcherPreviewVisible(layout, result.Preview)
	} else if a.resultList.selected >= 0 && a.resultList.selected < len(a.resultList.results) {
		result := &a.resultList.results[a.resultList.selected]
		// Grid results can carry preview data without displaying a preview pane.
		previewVisible = launcherPreviewVisible(layout, result.Preview)
		if previewVisible && launcherPreviewRatio(layout, false) == 0 {
			switch result.Preview.PreviewType {
			case plugin.WoxPreviewTypeQueryRequirementSettings, plugin.WoxPreviewTypeTriggerKeywordConflict:
				queryFormResult = result
			}
		}
	}
	width := params.WindowWidth
	if width <= 0 {
		width = defaultWidth
	}
	if layout.WindowWidth > 0 {
		width = layout.WindowWidth
	}
	maxResults := params.MaxResultCount
	if maxResults <= 0 {
		maxResults = defaultMaxResult
	}
	if a.webView.webViewFullscreen && a.webView.webViewPreviewWidth > 0 {
		width = a.webView.webViewPreviewWidth
	}
	visibleResults := min(resultCount, maxResults)
	resultRowHeight := int(densityMetrics.resultRowHeight(palette))
	resultPaddingTop := int(palette.resultContainerPadding.Top)
	resultPaddingBottom := int(palette.resultContainerPadding.Bottom)
	queryBoxHeight := densityMetrics.queryBoxHeightForText(queryText, a.queryLineHeight(densityMetrics))
	queryAreaHeight := int(queryBoxHeight + palette.appPadding.Top + palette.appPadding.Bottom)
	resultBottomInset := 0
	// Round up so a fractional-density wall that fits does not start scrolling.
	widgetHeight := int(math.Ceil(float64(a.widgetRowHeight())))
	if layout.GridLayout == nil && (resultCount > 0 || widgetHeight > 0) {
		// Results and widgets supply their own gutters. Count only the outer
		// query padding, just as the rendered header does.
		padding := launcherListPadding(palette, params)
		resultPaddingTop, resultPaddingBottom = int(padding.Top), int(padding.Bottom)
		queryHeight, _ := launcherQueryChromeMetrics(queryBoxHeight, palette.appPadding, params.QueryBoxAtBottom)
		queryAreaHeight = int(queryHeight)
	} else if params.HideQueryBox {
		// Preserve the existing outer-edge budget for grids and empty launchers.
		resultBottomInset = int(palette.appPadding.Bottom)
	}
	aboutMenuOpen := actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeAbout
	toolbarHasContent := launcherToolbarHasContent(resultCount > 0 || widgetHeight > 0, toolbarMessageVisible, aboutMenuOpen || a.forms.form != nil)
	toolbarHeightIncluded := launcherToolbarHeightIncluded(params.HideToolbar, toolbarHasContent, previewFullscreen, chatFullscreen || a.webView.webViewFullscreen)
	height := widgetHeight + int(a.featureTipHeight())
	minimumPickerWindowHeight := 0
	if !params.HideQueryBox {
		height += queryAreaHeight
	} else {
		height += resultBottomInset
	}
	if refinementVisible {
		height += int(densityMetrics.refinementBarHeight)
		if picker := a.refinementByID(a.resultList.refinementPicker.id); picker != nil && a.resultList.refinementPicker.id != "" {
			pickerHeight := launcherview.RefinementPickerHeight(len(picker.Options), densityMetrics.scale)
			// The menu overlays existing rows and only grows a window that is too short to contain it.
			minimumPickerWindowHeight = height + int(pickerHeight+densityMetrics.scaled(8))
		}
	}
	emptyHeight := 0
	if visibleResults > 0 {
		height += a.resultAreaHeightLocked(results, layout)
	} else {
		emptyHeight = a.emptyResultsHeight(densityMetrics, resultRowHeight)
		height += emptyHeight
	}
	if toolbarHeightIncluded {
		height += int(densityMetrics.toolbarHeight)
	}
	height = max(height, minimumPickerWindowHeight)
	maximumResultWindowHeight := resultPaddingTop + resultPaddingBottom + maxResults*resultRowHeight + max(0, maxResults-1)*resultRowGap
	// Use the same content height with the action panel open so its toolbar anchor stays put.
	if queryFormResult != nil {
		maximumResultWindowHeight = a.queryFormPreviewHeight(*queryFormResult, palette, width, maximumResultWindowHeight)
	}
	if !params.HideQueryBox {
		maximumResultWindowHeight += queryAreaHeight
	} else {
		maximumResultWindowHeight += resultBottomInset
	}
	if refinementVisible {
		maximumResultWindowHeight += int(densityMetrics.refinementBarHeight)
	}
	if toolbarHeightIncluded {
		maximumResultWindowHeight += int(densityMetrics.toolbarHeight)
	}
	if launcherReservesFullPreviewHeight(params, previewVisible) {
		height = max(height, widgetHeight+int(a.featureTipHeight())+maximumResultWindowHeight)
	}
	if actionPanel {
		entries := a.actions.currentActionPanelEntries()
		listHeight := max(actionRowHeight, int(actionPanelVisibleListHeight(entries, actionPanelUnfilteredIndices(entries))))
		actionHeight := int(actionPanelBaseHeightForPalette(palette)+launcherview.ActionPanelBottomOffset(palette.appPadding.Bottom)+launcherview.ActionPanelTopGap) + listHeight
		if !params.HideQueryBox {
			actionHeight += queryAreaHeight
		} else {
			actionHeight += resultBottomInset
		}
		if refinementVisible {
			actionHeight += int(densityMetrics.refinementBarHeight)
		}
		if toolbarHeightIncluded {
			actionHeight += int(densityMetrics.toolbarHeight)
		}
		// The panel overlays widgets and results. Both share the expanded result
		// area, and filtering the panel keeps that window height stable.
		height = max(height, maximumResultWindowHeight, actionHeight)
	}
	if formHeight > 0 {
		formWindowHeight := formHeight + 20
		if !params.HideQueryBox {
			formWindowHeight += queryAreaHeight
		} else {
			formWindowHeight += resultBottomInset
		}
		if refinementVisible {
			formWindowHeight += int(densityMetrics.refinementBarHeight)
		}
		if toolbarHeightIncluded {
			formWindowHeight += int(densityMetrics.toolbarHeight)
		}
		height = max(height, formWindowHeight)
	}
	if height <= 0 {
		height = resultRowHeight
	}
	minimumHeight := 0
	if !params.HideQueryBox {
		minimumHeight += queryAreaHeight
	} else if emptyHeight > 0 {
		minimumHeight += resultBottomInset + emptyHeight
	}
	if refinementVisible {
		minimumHeight += int(densityMetrics.refinementBarHeight)
	}
	if toolbarHeightIncluded {
		minimumHeight += int(densityMetrics.toolbarHeight)
	}
	if minimumHeight <= 0 {
		minimumHeight = min(height, resultRowHeight)
	}
	// Keep the requested result capacity inside the panel; the material rim is additional window chrome.
	if palette.Surfaces != nil {
		extra := palette.Surfaces.ContentInsets
		height += int(extra.Top + extra.Bottom)
		minimumHeight += int(extra.Top + extra.Bottom)
	}
	height += int(2 * palette.AppContentInset)
	minimumHeight += int(2 * palette.AppContentInset)
	requestedHeight := layout.WindowHeight
	if a.webView.webViewFullscreen && a.webView.webViewPreviewHeight > 0 {
		requestedHeight = a.webView.webViewPreviewHeight
	}
	if requestedHeight > 0 {
		// Width is the launcher window width; height uses the same logical-pixel window size.
		height = max(requestedHeight, minimumHeight)
	}
	// A single result can leave less space than the dialog buttons alone need.
	if a.confirmation != nil {
		height = max(height, int(densityMetrics.scaled(244)))
	}
	current, err := a.window.Bounds()
	if err != nil {
		return err
	}
	bottomAnchor := a.bottomAnchorY
	targetHeight := float32(height)
	x, y, nextAnchor := launcherWindowOrigin(params, current, targetHeight, useShowPosition, bottomAnchor)
	requested := woxui.Rect{X: x, Y: y, Width: float32(width), Height: targetHeight}
	var targetDisplay screen.Display
	var autoHeightScale float32
	displays, listErr := screen.ListDisplays()
	if listErr == nil {
		displayID := ""
		if useShowPosition && runtime.GOOS == "windows" {
			displayID = params.Position.DisplayID
		}
		var displayErr error
		targetDisplay, displayErr = launcherResolveDisplay(displays, displayID, func() (screen.Display, error) {
			return a.window.BoundsDisplay(requested, !useShowPosition, displays)
		})
		if displayErr != nil {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("launcher-display resolve failed: showPos=%t requested=%+v error=%v", useShowPosition, requested, displayErr))
		}
		if runtime.GOOS == "windows" && requestedHeight <= 0 && targetDisplay.Scale > 0 {
			// Auto height must fit all measured content. Rounding down a fraction
			// of a physical pixel makes a full result row look scrollable.
			autoHeightScale = float32(targetDisplay.Scale)
			targetHeight = float32(math.Ceil(float64(targetHeight*autoHeightScale))) / autoHeightScale
			_, y, nextAnchor = launcherWindowOrigin(params, current, targetHeight, useShowPosition, bottomAnchor)
		}
		layoutDisplays := displays
		if targetDisplay.ID != "" {
			// Keep clipping and native placement on the same display. Mixed-DPI logical
			// rectangles can overlap even when the physical monitors do not (#4572).
			layoutDisplays = []screen.Display{targetDisplay}
		}
		unclampedY, unclampedHeight := y, targetHeight
		y, targetHeight, nextAnchor = constrainLauncherHeightToWorkArea(params.QueryBoxAtBottom, params.RememberPosition, x, y, float32(width), targetHeight, float32(minimumHeight), nextAnchor, layoutDisplays)
		if useShowPosition || y != unclampedY || targetHeight != unclampedHeight {
			util.GetLogger().Debug(context.Background(), fmt.Sprintf("launcher-display showPos=%t useNativeCurrent=%t requestedLogical=%+v minimumHeight=%.1f selected=%+v displays=%+v", useShowPosition, !useShowPosition, requested, float32(minimumHeight), targetDisplay, displays))
		}
	} else {
		util.GetLogger().Warn(context.Background(), "launcher-display enumeration failed: "+diagnostic.ErrorKind(listErr))
	}
	target := woxui.Rect{
		X:      x,
		Y:      y,
		Width:  float32(width),
		Height: targetHeight,
	}
	// TEMPORARY launcher-bounds diagnostic (remove once the Ctrl+G expand-direction
	// flicker is pinned down): records every layout pass so the visible one can be told
	// apart from the hidden pre-Show passes.
	util.GetLogger().Debug(context.Background(), fmt.Sprintf("launcher-bounds showPos=%t atBottom=%t visible=%t results=%d posY=%d posH=%d anchorIn=%.1f anchorOut=%.1f current=(%.1f,%.1f %.1fx%.1f) target=(%.1f,%.1f %.1fx%.1f)",
		useShowPosition, params.QueryBoxAtBottom, a.visible, resultCount, params.Position.Y, params.PositionHeight,
		bottomAnchor, nextAnchor,
		current.X, current.Y, current.Width, current.Height,
		target.X, target.Y, target.Width, target.Height))
	sameDisplay := true
	if useShowPosition && targetDisplay.ID != "" {
		currentDisplay, displayErr := a.window.BoundsDisplay(current, true, displays)
		// Equal logical bounds can still refer to different physical displays.
		sameDisplay = displayErr == nil && currentDisplay.ID == targetDisplay.ID
	}
	// The logical position tolerance can hide a whole missing pixel at high DPI.
	sameHeight := autoHeightScale <= 0 || math.Round(float64(current.Height*autoHeightScale)) == math.Round(float64(target.Height*autoHeightScale))
	if sameDisplay && sameHeight && a.requestedWindowBounds == target && launcherBoundsEffectivelyEqual(current, target) {
		if params.QueryBoxAtBottom && nextAnchor != bottomAnchor {
			a.bottomAnchorY = nextAnchor
		}
		return nil
	}
	if params.QueryBoxAtBottom {
		a.bottomAnchorY = nextAnchor
	}
	// GTK can still report the old size while a shrink is queued. Record the
	// replacement before SetBounds, which may synchronously render another frame.
	a.requestedWindowBounds = target
	if err := a.window.SetBoundsOnDisplay(target, targetDisplay); err != nil {
		a.requestedWindowBounds = woxui.Rect{}
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("launcher-bounds apply failed: error=%s", diagnostic.ErrorKind(err)))
		return err
	}
	actual, boundsErr := a.window.Bounds()
	actualDisplay, displayErr := a.window.BoundsDisplay(actual, true, displays)
	util.GetLogger().Debug(context.Background(), fmt.Sprintf("launcher-bounds applied: display=%q scale=%.2f requestedLogical=%+v targetLogical=%+v actualLogical=%+v actualDisplay=%q actualScale=%.2f boundsError=%s displayError=%s", targetDisplay.ID, targetDisplay.Scale, requested, target, actual, actualDisplay.ID, actualDisplay.Scale, diagnostic.ErrorKind(boundsErr), diagnostic.ErrorKind(displayErr)))
	return nil
}

func launcherReservesFullPreviewHeight(params showAppParams, previewVisible bool) bool {
	return previewVisible || params.ShowPreviewTitleBar && params.HideQueryBox && params.HideToolbar
}

// Reserve the footer for selectable content, including a homepage containing only cards.
func launcherToolbarHasContent(hasItems, messageVisible, overlayOpen bool) bool {
	return hasItems || messageVisible || overlayOpen
}

// launcherToolbarHeightIncluded preserves the hidden toolbar's space only in Flutter's chat mode.
func launcherToolbarHeightIncluded(hideToolbar, hasContent, previewFullscreen, chatFullscreen bool) bool {
	return !hideToolbar && hasContent && (!previewFullscreen || chatFullscreen)
}

// launcherWindowOrigin keeps user-moved windows in place while preserving a bottom query box during height changes.
func launcherWindowOrigin(params showAppParams, current woxui.Rect, targetHeight float32, useShowPosition bool, bottomAnchor float32) (x, y, nextAnchor float32) {
	if !params.QueryBoxAtBottom {
		if useShowPosition {
			return float32(params.Position.X), float32(params.Position.Y), 0
		}
		return current.X, current.Y, 0
	}

	x = current.X
	if useShowPosition {
		x = float32(params.Position.X)
	}
	nextAnchor = bottomAnchor
	switch {
	case useShowPosition && params.PositionHeight > 0:
		// Explorer/tray compute Position for an initial short height; remember the
		// implied bottom edge so later shows and result-driven resizes stay put.
		nextAnchor = float32(params.Position.Y + params.PositionHeight)
	case useShowPosition:
		nextAnchor = float32(params.Position.Y) + targetHeight
	case nextAnchor == 0:
		// Prefer the last requested logical height over Bounds() round-trip noise.
		nextAnchor = current.Y + current.Height
	}
	return x, nextAnchor - targetHeight, nextAnchor
}

// constrainLauncherHeightToWorkArea keeps the query chrome anchored while shrinking overflowing content into its scroll viewport.
func constrainLauncherHeightToWorkArea(queryAtBottom, rememberPosition bool, x, y, width, height, minimumHeight, bottomAnchor float32, displays []screen.Display) (constrainedY, constrainedHeight, constrainedBottomAnchor float32) {
	anchorInset := max(float32(1), minimumHeight/2)
	anchorY := y + anchorInset
	if queryAtBottom {
		anchorY = bottomAnchor - anchorInset
	}
	workArea, ok := launcherWorkAreaAt(x+width/2, anchorY, displays)
	if !ok {
		return y, height, bottomAnchor
	}

	workTop := float32(workArea.Y)
	workBottom := float32(workArea.Bottom())
	minimumHeight = min(max(0, minimumHeight), float32(workArea.Height))
	// A remembered window may intentionally extend past a display edge, even
	// into the taskbar area. Do not move its origin while it is still visible.
	if rememberPosition && (!queryAtBottom && (y < workTop || y > workBottom-minimumHeight) || queryAtBottom && (bottomAnchor > workBottom || bottomAnchor < workTop+minimumHeight)) {
		for _, display := range displays {
			bounds := display.Bounds
			if bounds.IsEmpty() {
				bounds = display.WorkArea
			}
			if !bounds.IsEmpty() && x < float32(bounds.Right()) && x+width > float32(bounds.X) && y < float32(bounds.Bottom()) && y+height > float32(bounds.Y) {
				return y, height, bottomAnchor
			}
		}
	}
	if queryAtBottom {
		bottomAnchor = max(workTop+minimumHeight, min(bottomAnchor, workBottom))
		height = min(height, bottomAnchor-workTop)
		return bottomAnchor - height, height, bottomAnchor
	}

	y = max(workTop, min(y, workBottom-minimumHeight))
	height = min(height, workBottom-y)
	return y, height, bottomAnchor
}

// launcherWorkAreaAt resolves the nearest logical display work area for a launcher anchor.
func launcherWorkAreaAt(x, y float32, displays []screen.Display) (screen.Rect, bool) {
	display, ok := launcherDisplayAt(x, y, displays)
	if display.WorkArea.IsEmpty() {
		return display.Bounds, ok
	}
	return display.WorkArea, ok
}

// Keep the backing scale and work area from the same logical display.
func launcherDisplayAt(x, y float32, displays []screen.Display) (screen.Display, bool) {
	best := screen.Display{}
	bestDistance := float32(-1)

	for _, display := range displays {
		bounds := display.Bounds
		if bounds.IsEmpty() {
			bounds = display.WorkArea
		}
		if bounds.IsEmpty() {
			continue
		}
		dx := max(float32(bounds.X)-x, 0, x-float32(bounds.Right()))
		dy := max(float32(bounds.Y)-y, 0, y-float32(bounds.Bottom()))
		distance := dx*dx + dy*dy
		if bestDistance >= 0 && (distance > bestDistance || distance == bestDistance && best.Primary) {
			continue
		}
		best = display
		bestDistance = distance
	}
	return best, bestDistance >= 0
}

// launcherBoundsEffectivelyEqual tolerates DPI round-trip noise from SetBounds/Bounds.
func launcherBoundsEffectivelyEqual(current, target woxui.Rect) bool {
	const epsilon = float32(0.75)
	return absFloat32(current.X-target.X) < epsilon && absFloat32(current.Y-target.Y) < epsilon && absFloat32(current.Width-target.Width) < epsilon && absFloat32(current.Height-target.Height) < epsilon
}

func absFloat32(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

func (a *App) onKey(event woxui.KeyEvent) bool {
	if a.host != nil && a.host.HasFocus(shellPreviewFocusKey) {
		// Unhandled printable keys need to reach native text input, not launcher shortcuts.
		return false
	}
	if event.Composing {
		return false
	}
	if !event.Down {
		return a.quickSelect.onQuickSelectKey(event)
	}
	if a.resultList.refinementPicker.id != "" {
		return a.onRefinementPickerKey(event)
	}
	if !a.hotkeyRecordingUsesSettingsWindow() && a.hotkeyRecording.onHotkeyRecordingKey(event) {
		return true
	}
	if !a.formTables.formTableUsesSettingsWindow() && a.formTables.launcherEditor != nil {
		return a.formTables.onFormTableKey(event)
	}
	queryForm := a.selectedQueryForm(a.resultList.results, a.resultList.selected)
	// Passive hover tooltips must not block widget shortcuts; interactive overlays (such as context menus) still do.
	if !a.actions.actionPanel && a.forms.form == nil && queryForm == "" && (a.host == nil || !a.host.HasInteractiveOverlay()) {
		if id, action := a.widgetShortcutAction(event); action != "" {
			if !event.Repeat {
				a.quickSelect.stopQuickSelectLocked()
				a.runWidgetAction(id, action)
			}
			return true
		}
	}
	// Handle the hold state before feature-local handlers can consume the key.
	if a.quickSelect.onQuickSelectKey(event) {
		return true
	}
	if a.forms.form != nil {
		// An unhandled chord in a modal form belongs to its focused control.
		// Falling through could execute a shortcut on the result behind the form.
		return a.forms.onFormKey(event)
	}
	if !a.actions.actionPanel {
		if queryForm == plugin.WoxPreviewTypeQueryRequirementSettings && a.requirements.onRequirementFormKey(event) {
			return true
		}
		if queryForm == plugin.WoxPreviewTypeTriggerKeywordConflict && a.conflicts.onTriggerConflictPreviewKey(event) {
			return true
		}
	}
	if event.Modifiers == 0 && !a.actions.actionPanel && a.navigateWidgetCards(event.Key) {
		return true
	}
	if a.actions.onActionKey(event) {
		return true
	}
	// With the widget panel open, visible paging entries match first in onActionKey. At a page
	// boundary the entry is hidden, so the chord is still consumed here instead of reaching the editor.
	if (!a.actions.actionPanel || a.actions.actionPanelPurpose == actionPanelPurposeWidget) && (a.host == nil || !a.host.HasInteractiveOverlay()) && a.onWidgetCardPageKey(event) {
		return true
	}
	if hotkeyMatches(primaryHotkey("p"), event) && a.chat.onChatPreviewKey(event) {
		return true
	}
	if hotkeyMatches(a.previewToggleHotkey(), event) && !event.Repeat && a.toggleSelectedPreview() {
		return true
	}
	if a.chat.onChatPreviewKey(event) {
		return true
	}
	if a.webView.onWebViewPreviewModeKey(event) {
		return true
	}
	if a.onShellPreviewShortcutKey(event) {
		return true
	}
	if a.onFilePreviewKey(event) {
		return true
	}
	if !a.actions.actionPanel {
		// Navigation bindings select results directly, so Up cannot recall query history.
		direction := navigationDirection(navigationBindingConfigFromSettings(a.generalSettings.Data()), event)
		if a.navigateWidgetCards(direction) {
			return true
		}
		switch direction {
		case woxui.KeyArrowUp:
			a.moveSelection(-a.resultList.resultNavigationColumns())
			return true
		case woxui.KeyArrowDown:
			a.querySession.canRecallHistory = false
			a.moveSelection(a.resultList.resultNavigationColumns())
			return true
		case woxui.KeyArrowLeft:
			if a.resultList.layout.GridLayout != nil {
				a.moveSelection(-1)
				return true
			}
		case woxui.KeyArrowRight:
			if a.resultList.layout.GridLayout != nil {
				a.moveSelection(1)
				return true
			}
		}
	}
	// Plugin actions and refinements can bind the same chord (e.g. Clipboard's
	// Delete). An empty query or a held key must still consume the shortcut.
	recallHotkey := primaryHotkey("shift+h")
	if a.generalSettings != nil {
		recallHotkey = a.generalSettings.Data().RecallQueryHotkey
	}
	if hotkeyMatches(recallHotkey, event) && a.queryCanFocus() {
		if !event.Repeat {
			query, _ := a.querySession.previousQueryHistory()
			if query != nil {
				a.setQuery(*query)
				a.querySession.selectEntireQuery()
				if err := a.sendCurrentQuery(); err != nil {
					util.GetLogger().Warn(a.lifecycleCtx, "send recalled query failed: "+diagnostic.ErrorKind(err))
				}
			}
		}
		return true
	}
	if hotkeyMatches(a.clearQueryHotkey(), event) && a.queryCanFocus() {
		if !event.Repeat {
			a.clearQuery()
		}
		return true
	}
	if a.toolbar.onToolbarKey(event) {
		return true
	}
	if a.querySession.onQueryHintKey(event) {
		return true
	}
	if event.Key == woxui.KeyTab {
		if event.Modifiers == woxui.KeyModifierShift {
			a.querySession.autoCompleteQueryFromSelectedResult()
			return true
		}
		if event.Modifiers == 0 {
			if !a.querySession.acceptQueryCompletionHint() && !a.focusLiveShellPreview() {
				a.querySession.rejectQueryTab()
			}
			return true
		}
	}
	if hotkeyMatches(a.refinementHotkey(), event) && len(a.resultList.refinements) > 0 && !a.show.HideQueryBox {
		if !event.Repeat {
			a.toggleRefinementBar()
		}
		return true
	}
	if event.Key == woxui.Key("u") && event.Modifiers.HasPrimary() && a.attention.activateAttentionUnread() {
		return true
	}
	if a.onRefinementDefaultKey(event) || a.onRefinementHotkey(event) {
		return true
	}
	if a.actions.onResultActionHotkey(event) {
		return true
	}
	// Give configured navigation, widget, preview and result shortcuts first refusal.
	if event.Key == woxui.KeyEscape && event.Modifiers == woxui.KeyModifierShift && a.featureTipVisible() &&
		!a.actions.actionPanel && (a.host == nil || (a.featureTip.tracked && a.featureTip.pending.Load() == nil && !a.host.HasInteractiveOverlay())) {
		if !event.Repeat {
			a.finishFeatureTip(a.featureTip.ref, "")
		}
		return true
	}
	if a.resultList.layout.GridLayout != nil {
		switch event.Key {
		case woxui.KeyArrowLeft:
			a.moveSelection(-1)
			return true
		case woxui.KeyArrowRight:
			a.moveSelection(1)
			return true
		}
	}
	// Copy/cut/paste on the query editor use the primary modifier and the cross-platform clipboard.
	if event.Down && !event.Composing && event.Modifiers.HasPrimary() && (event.Key == woxui.Key("c") || event.Key == woxui.Key("x") || event.Key == woxui.Key("v")) {
		switch event.Key {
		case woxui.Key("c"):
			if a.querySession.queryHintEditorState.allSelected {
				_ = clipboard.WriteText(a.querySession.query.QueryText)
				return true
			}
			if selected := a.querySession.editor.SelectedText(); selected != "" {
				_ = clipboard.WriteText(selected)
			}
			return true
		case woxui.Key("x"):
			if a.querySession.queryHintEditorState.allSelected {
				if clipboard.WriteText(a.querySession.query.QueryText) == nil {
					a.querySession.replaceWholeQueryHint("")
				}
				return true
			}
			previousText := a.querySession.editor.State().Text
			selected := a.querySession.editor.SelectedText()
			if selected != "" {
				_ = clipboard.WriteText(selected)
				if a.querySession.editor.DeleteSelection() {
					a.applyQueryTextChangeLocked(a.querySession.editor.State().Text)
				}
			}
			_ = a.window.InvalidateInteractive()
			a.previews.reconcileSelectedPreview()
			if err := a.sendCurrentQuery(); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "send query after cut failed: "+diagnostic.ErrorKind(err))
			}
			a.resizeLauncherForQueryLineChange(previousText)
			return true
		case woxui.Key("v"):
			a.pasteQueryClipboard(!event.Repeat)
			return true
		}
	}
	// Intercept before the query editor so the group-jump shortcut cannot move the caret.
	if event.Modifiers == queryGroupJumpModifier() {
		switch event.Key {
		case woxui.KeyArrowUp:
			a.moveSelectionByGroup(-1)
			return true
		case woxui.KeyArrowDown:
			a.querySession.canRecallHistory = false
			a.moveSelectionByGroup(1)
			return true
		}
	}
	previousText := a.querySession.editor.State().Text
	if event.Down && !event.Composing && event.Key == woxui.KeyBackspace && event.Modifiers == 0 &&
		a.isPrimary && !a.show.HideQueryBox && previousText == "" && len(a.querySession.query.QueryScope.Plugins) > 0 {
		a.querySession.rememberQueryHint()
		a.clearQueryScopeLocked()
		_ = a.window.InvalidateInteractive()
		a.previews.reconcileSelectedPreview()
		if err := a.sendCurrentQuery(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "send query after clearing scope failed: "+diagnostic.ErrorKind(err))
		}
		return true
	}
	textHandled, textChanged := handleQueryEditorKey(a.querySession.editor, event)
	if textChanged {
		a.applyQueryTextChangeLocked(a.querySession.editor.State().Text)
	}
	if textHandled {
		_ = a.window.InvalidateInteractive()
		if textChanged {
			a.previews.reconcileSelectedPreview()
			if err := a.sendCurrentQuery(); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "send query after editing command failed: "+diagnostic.ErrorKind(err))
			}
			a.resizeLauncherForQueryLineChange(previousText)
		}
		return true
	}
	switch event.Key {
	case woxui.KeyArrowUp:
		a.moveSelection(-a.resultList.resultNavigationColumns())
		return true
	case woxui.KeyArrowDown:
		if event.Modifiers == 0 {
			a.querySession.canRecallHistory = false
		}
		a.moveSelection(a.resultList.resultNavigationColumns())
		return true
	case woxui.KeyEnter:
		a.activateSelected()
		return true
	case woxui.KeyEscape:
		if event.Modifiers != 0 {
			return false
		}
		if a.host != nil && a.host.HasOverlay() && a.host.OverlayOwner() == launcherview.LauncherQueryInputKey {
			a.host.ClearOverlay(launcherview.LauncherQueryInputKey, 0)
			return true
		}
		if callbacks := a.resultList.layout.Interactions; callbacks != nil && callbacks.Back != nil && a.resultList.resultsQueryID == a.querySession.query.QueryID {
			if !event.Repeat {
				callbacks.Back()
			}
			return true
		}
		if a.woxViewPreviewFocused() && a.queryCanFocus() {
			a.host.RequestFocus(launcherview.LauncherQueryInputKey)
			a.restoreQueryTextInput()
			if a.window != nil {
				_ = a.window.InvalidateInteractive()
			}
			return true
		}
		if a.shellPreview.fullscreen {
			a.toggleShellFullscreen()
			return true
		}
		util.Go(a.lifecycleCtx, "hide launcher from escape", func() {
			if err := a.hideWindow(true); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "hide launcher failed: "+diagnostic.ErrorKind(err))
				return
			}
			if p := a.onboardingPeer(); p != nil {
				_ = p.Notify(a.lifecycleCtx, "focus", true)
			} else {
				a.onboarding.refocusIfOpen()
			}
		})
		return true
	default:
		return false
	}
}

// clearQuery replaces the query in one undo step. Scoped secondary windows
// such as Quick Jump must still send the empty input to their owning plugin.
func (a *App) clearQuery() {
	query := a.querySession.query
	previousText := a.querySession.editor.State().Text
	hasSelection := query.QueryType == plugin.QueryTypeSelection || query.QuerySelection.Text != "" || len(query.QuerySelection.FilePaths) != 0
	clearScope := a.isPrimary && len(query.QueryScope.Plugins) != 0
	if previousText == "" && query.QueryText == "" && query.QueryHint == nil && !hasSelection && !clearScope &&
		len(query.QueryRefinements) == 0 && len(query.ContextData) == 0 {
		return
	}
	next := newInputQuery("")
	if !a.isPrimary {
		next.QueryScope = query.QueryScope
	}
	a.setQuery(next)
	if err := a.sendCurrentQuery(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "send query after clearing query failed: "+diagnostic.ErrorKind(err))
	}
	a.resizeLauncherForQueryLineChange(previousText)
}

// clearQueryScopeLocked exits plugin-scoped query mode on the primary launcher.
func (a *App) clearQueryScopeLocked() {
	wasShowingWidgets := a.widgets.observing
	a.querySession.query.QueryScope = queryScope{}
	a.querySession.query.QueryRefinements = map[string]string{}
	a.resultList.clearRefinements()
	a.resultList.layout = queryLayout{}
	a.syncHomepageWidgetRow()
	if !wasShowingWidgets && a.widgets.observing && len(a.widgets.cards) > 0 {
		a.resultList.clearRows()
	}
	a.beginQueryGenerationLocked()
	a.querySession.beginQueryTransitionLocked(queryTransition{})
	a.glance.stopGlanceLocked(false)
}

func handleQueryEditorKey(editor *woxui.TextEditor, event woxui.KeyEvent) (bool, bool) {
	if editor != nil && event.Down && !event.Composing && event.Key == woxui.KeyEnter && event.Modifiers == woxui.KeyModifierShift {
		return true, editor.InsertText("\n")
	}
	return editor.HandleKey(event)
}

// resizeLauncherForQueryLineChange avoids native window work for ordinary single-line edits.
func (a *App) resizeLauncherForQueryLineChange(previousText string) {
	if launcherQueryLineCount(previousText) == launcherQueryLineCount(a.querySession.editor.State().Text) {
		return
	}
	if err := a.applyWindowBounds(); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "resize launcher after query line change failed: "+diagnostic.ErrorKind(err))
	}
}

func (a *App) onTextInput(event woxui.TextInputEvent) {
	if a.resultList.refinementPicker.id != "" {
		return
	}
	if a.actions.onActionTextInput(event) {
		return
	}
	if !a.formTables.formTableUsesSettingsWindow() && a.formTables.onFormTableTextInput(event) {
		return
	}
	if a.forms.onFormTextInput(event) {
		return
	}
	if a.requirements.onRequirementFormTextInput(event) {
		return
	}
	if a.conflicts.onTriggerConflictPreviewTextInput(event) {
		return
	}
	if a.chat.onChatPreviewTextInput(event) {
		return
	}
	if a.onShellPreviewTextInput(event) {
		return
	}
	previousText := a.querySession.editor.State().Text
	if event.Kind == woxui.TextInputCommit {
		event.Text = normalizeQueryNewlines(event.Text)
	}
	if a.querySession.queryHintEditorState.allSelected && event.Kind == woxui.TextInputCommit {
		a.querySession.replaceWholeQueryHint(event.Text)
		return
	}
	a.querySession.selectTouchedQueryBlocks()
	committed := a.querySession.editor.HandleTextInput(event)
	if committed {
		a.applyQueryTextChangeLocked(a.querySession.editor.State().Text)
	}
	_ = a.window.InvalidateInteractive()
	if committed {
		a.previews.reconcileSelectedPreview()
		if err := a.sendCurrentQuery(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "send committed query failed: "+diagnostic.ErrorKind(err))
		}
		a.resizeLauncherForQueryLineChange(previousText)
	}
}

func normalizeQueryNewlines(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// normalizeQueryPaste drops copied line endings at the edges while preserving internal lines and spaces.
func normalizeQueryPaste(text string) string {
	return strings.Trim(normalizeQueryNewlines(text), "\n")
}

func (a *App) moveSelection(delta int) {
	if len(a.resultList.results) == 0 {
		return
	}
	target := a.resultList.selected
	columns := a.resultList.resultNavigationColumns()
	if a.resultList.layout.GridLayout != nil && (delta == columns || delta == -columns) {
		direction := 1
		if delta < 0 {
			direction = -1
		}
		target = gridSelectionIndex(a.resultList.results, a.resultList.selected, columns, direction)
	} else {
		index := a.resultList.selected
		for attempts := 0; attempts < len(a.resultList.results); attempts++ {
			index = (index + delta + len(a.resultList.results)) % len(a.resultList.results)
			if !a.resultList.results[index].IsGroup {
				target = index
				break
			}
		}
	}
	if target >= 0 && target < len(a.resultList.results) && !a.resultList.results[target].IsGroup {
		a.setFocusedWidget("")
		a.retainManualResultSelection(target)
	}
	if target != a.resultList.selected {
		a.resultList.selected = target
		a.notifySelectedResult()
		a.recordManualSelection()
		a.resultList.resultScrollDetached = false
		a.actions.clearActionPanelStateLocked()
		a.chat.chatFullscreen = false
		a.webView.clearWebViewPreviewModeLocked()
		a.previews.reconcileSelectedPreview()
		a.restoreQueryTextInput()
		_ = a.applyWindowBounds()
	}
	_ = a.window.Invalidate()
}

// moveSelectionByGroup jumps by result group. Down goes to the next group's
// first item, or the current group's last item when no later group exists. Up
// first returns to the current group's first item, then to the previous group's
// first item. Lists without group headers still treat the whole list as one group.
func (a *App) moveSelectionByGroup(direction int) {
	if len(a.resultList.results) == 0 {
		return
	}
	target := groupSelectionIndex(a.resultList.results, a.resultList.selected, direction)
	if target >= 0 && target < len(a.resultList.results) && !a.resultList.results[target].IsGroup {
		a.setFocusedWidget("")
		a.retainManualResultSelection(target)
	}
	if target != a.resultList.selected {
		a.resultList.selected = target
		a.notifySelectedResult()
		a.recordManualSelection()
		a.resultList.resultScrollDetached = false
		a.actions.clearActionPanelStateLocked()
		a.chat.chatFullscreen = false
		a.webView.clearWebViewPreviewModeLocked()
		a.previews.reconcileSelectedPreview()
		a.restoreQueryTextInput()
		_ = a.applyWindowBounds()
	}
	_ = a.window.Invalidate()
}

// hoverResult updates result hover and invalidates changed rows because
// Host.refreshHoverFromPointer can already track the node under a still cursor,
// leaving a later real PointerMove without a Host.setHovered transition.
func (a *App) hoverResult(index int, inside bool) {
	previous, next, changed := a.resultList.hoverResult(index, inside)
	if !changed {
		return
	}
	invalidated := false
	if a.host != nil {
		for _, rowIndex := range []int{previous, next} {
			if rowIndex >= 0 && rowIndex < len(a.resultList.results) {
				if a.host.InvalidateKey(woxwidget.Key("launcher-result-key-" + a.resultList.results[rowIndex].ID)) {
					invalidated = true
				}
			}
		}
	}
	if !invalidated && a.window != nil {
		_ = a.window.Invalidate()
	}
}

func (a *App) selectResult(index int) {
	a.setFocusedWidget("")
	closedPanel := false
	closedForm := false
	valid := false
	if index >= 0 && index < len(a.resultList.results) && !a.resultList.results[index].IsGroup {
		valid = true
		a.retainManualResultSelection(index)
		changed := a.resultList.selected != index
		a.resultList.selected = index
		if changed {
			a.notifySelectedResult()
		}
		closedPanel = a.actions.resetActionPanelLocked()
		closedForm = a.forms.form != nil
		a.forms.form = nil
		if changed {
			a.resultList.resultScrollDetached = false
			a.chat.chatFullscreen = false
			a.webView.clearWebViewPreviewModeLocked()
		}
	}
	if valid {
		a.previews.reconcileSelectedPreview()
		a.restoreQueryTextInput()
	}
	if valid || closedPanel || closedForm {
		_ = a.applyWindowBounds()
	}
	_ = a.window.Invalidate()
}

func (a *App) activateSelected() {
	selected := a.resultList.selected
	if selected < 0 {
		if result, ok := a.previews.pluginPreview.result(); ok && result.Preview.PreviewType == plugin.WoxPreviewTypeShell {
			a.openShellPreview(result)
			return
		}
	}
	a.activateResult(selected)
}

func (a *App) activateResult(index int) {
	if len(a.resultList.results) > 0 && (index < 0 || index >= len(a.resultList.results) || a.resultList.results[index].IsGroup) {
		return
	}
	entries := a.launcherActionEntries(a.resultList.results, index, nil)
	if len(entries) == 0 {
		return
	}
	var entry actionPanelEntry
	found := false
	for _, candidate := range entries {
		if candidate.IsInjectedAction || (candidate.Source == actionPanelSourceLocal && !candidate.IsDefault) {
			continue
		}
		if !found {
			entry = candidate
			found = true
		}
		if candidate.IsDefault {
			entry = candidate
			break
		}
	}
	if found {
		a.activateActionPanelEntry(entry)
	}
}

func selectableIndex(results []queryResult) int {
	for index, result := range results {
		if !result.IsGroup {
			return index
		}
	}
	return -1
}

// queryGroupJumpModifier is Option on macOS so it does not collide with Cocoa
// Cmd+Up/Down document caret movement, and Control elsewhere to avoid
// Mission Control and desktop switching.
func queryGroupJumpModifier() woxui.KeyModifiers {
	if runtime.GOOS == "darwin" {
		return woxui.KeyModifierAlt
	}
	return woxui.KeyModifierControl
}

// groupSelectionIndex returns the selectable index for group jumps.
func groupSelectionIndex(results []queryResult, current, direction int) int {
	if len(results) == 0 {
		return current
	}
	starts := selectableGroupStarts(results)
	if len(starts) == 0 {
		return current
	}
	if current < 0 {
		current = 0
	} else if current >= len(results) {
		current = len(results) - 1
	}
	group := 0
	for index, start := range starts {
		if start <= current {
			group = index
			continue
		}
		break
	}
	if direction > 0 {
		if group+1 < len(starts) {
			return starts[group+1]
		}
		return lastSelectableBefore(results, groupEndExclusive(starts, group, len(results)))
	}
	start := starts[group]
	if current > start {
		return start
	}
	if group > 0 {
		return starts[group-1]
	}
	return start
}

func selectableGroupStarts(results []queryResult) []int {
	starts := make([]int, 0)
	start := -1
	for index, result := range results {
		if result.IsGroup {
			if start >= 0 {
				starts = append(starts, start)
				start = -1
			}
			continue
		}
		if start < 0 {
			start = index
		}
	}
	if start >= 0 {
		starts = append(starts, start)
	}
	return starts
}

func groupEndExclusive(starts []int, group, resultCount int) int {
	if group+1 < len(starts) {
		return starts[group+1]
	}
	return resultCount
}

func lastSelectableBefore(results []queryResult, exclusiveEnd int) int {
	for index := min(exclusiveEnd, len(results)) - 1; index >= 0; index-- {
		if !results[index].IsGroup {
			return index
		}
	}
	return 0
}

// selectableIndexFrom restores an explicitly preserved refresh index while skipping group rows.
func selectableIndexFrom(results []queryResult, start int) int {
	for index := max(0, start); index < len(results); index++ {
		if !results[index].IsGroup {
			return index
		}
	}
	// A removed final row keeps selection near the end instead of jumping to the top.
	for index := len(results) - 1; index >= 0; index-- {
		if !results[index].IsGroup {
			return index
		}
	}
	return selectableIndex(results)
}

// resultIndexByID finds a refreshed result by the stable id the plugin set.
// Group headers are not selectable, so they never count as a match.
func resultIndexByID(results []queryResult, id string) int {
	if id == "" {
		return -1
	}
	for index, result := range results {
		if !result.IsGroup && result.ID == id {
			return index
		}
	}
	return -1
}

// restoreRefreshSelection applies a selection target to one result snapshot.
// Keep it pending until completion, since partial snapshots can omit or move the target.
// keepPending reports whether the caller should retain pending for the next snapshot.
func restoreRefreshSelection(results []queryResult, pending *pendingResultSelection, queryID string, complete bool) (selected int, preserved bool, keepPending bool) {
	selected = selectableIndex(results)
	if pending == nil || pending.queryID != queryID {
		return selected, false, false
	}
	if pending.querySnapshot != nil {
		return restoreQueryResultSelection(results, *pending.querySnapshot), true, !complete
	}
	if pending.resultID != "" {
		if index := resultIndexByID(results, pending.resultID); index >= 0 {
			return index, true, !complete
		}
		if pending.preserveIndex {
			return selectableIndexFrom(results, pending.index), true, !complete
		}
		return selected, false, !complete
	}
	return selectableIndexFrom(results, pending.index), true, !complete
}

// restoreQueryResultSelection follows matching text before falling back to the old row or first result.
func restoreQueryResultSelection(results []queryResult, snapshot queryResultSelection) int {
	if snapshot.index >= 0 && snapshot.index < len(results) {
		result := results[snapshot.index]
		if !result.IsGroup && result.Title == snapshot.title && result.SubTitle == snapshot.subTitle {
			return snapshot.index
		}
	}
	for index, result := range results {
		if !result.IsGroup && result.Title == snapshot.title && result.SubTitle == snapshot.subTitle {
			return index
		}
	}
	if snapshot.index >= 0 && snapshot.index < len(results) {
		for index := snapshot.index; index < len(results); index++ {
			if !results[index].IsGroup {
				return index
			}
		}
	}
	return selectableIndex(results)
}

// retainManualResultSelection lets the user's choice override an automatic selection while results arrive.
func (a *App) retainManualResultSelection(index int) {
	if a.widgets.homeScroll != nil {
		a.widgets.homeReveal = woxwidget.Key("launcher-result-key-" + a.resultList.results[index].ID)
	}
	queryID := a.querySession.query.QueryID
	pending := a.resultList.pendingSelection
	if a.querySession.queryComplete || (a.resultList.resultsQueryID != queryID && (pending == nil || pending.queryID != queryID)) {
		return
	}
	a.resultList.pendingSelection = &pendingResultSelection{
		queryID: queryID, index: index, resultID: a.resultList.results[index].ID, preserveIndex: true,
	}
}

// notifySelectedResult also delivers selection to queries that explicitly request it.
func (a *App) notifySelectedResult() {
	if a.resultList.resultsQueryID != a.querySession.query.QueryID {
		return
	}
	id := ""
	if a.resultList.selected >= 0 && a.resultList.selected < len(a.resultList.results) && !a.resultList.results[a.resultList.selected].IsGroup {
		id = a.resultList.results[a.resultList.selected].ID
	}
	if callbacks := a.resultList.layout.Interactions; callbacks != nil && callbacks.Select != nil {
		callbacks.Select(id)
	}
	if a.services == nil || !a.querySession.queryContextKnown || (!a.querySession.queryContext.IsGlobalQuery && a.querySession.queryContext.PluginID != "") {
		return
	}
	if services, ok := a.services.(contract.QuerySelectionServices); ok {
		services.SelectedResultChanged(a.lifecycleCtx, a.sessionID, a.querySession.query.QueryID, id)
	}
}

// Only direct pointer selection counts. Programmatic selection also calls selectResult.
func (a *App) selectManualResult(index int) {
	previous := a.resultList.selected
	a.selectResult(index)
	if a.resultList.selected != previous {
		a.recordManualSelection()
	}
}

// Never attribute rows kept on screen during the query grace period to newer input.
func (a *App) recordManualSelection() {
	list := &a.resultList
	if !a.querySession.editedSinceShow || list.resultsQueryID != a.querySession.editedQueryID || list.resultsQueryID != a.querySession.query.QueryID || list.selected < 0 || list.selected >= len(list.results) {
		return
	}
	if s, ok := a.services.(interface {
		RecordQuerySelection(context.Context, string, string, string)
	}); ok {
		s.RecordQuerySelection(a.lifecycleCtx, a.sessionID, list.resultsQueryID, list.results[list.selected].ID)
	}
}
