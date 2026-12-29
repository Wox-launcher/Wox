package plugin

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"time"
	"wox/common"
	"wox/setting"
	"wox/setting/definition"
	"wox/util/selection"

	"github.com/samber/lo"
)

type QueryResultActionType = string
type QueryType = string
type QueryResultTailType = string
type QueryResultTailTextCategory = string
type QueryRefinementType = string

const (
	QueryTypeInput     QueryType = "input"     // user input query
	QueryTypeSelection QueryType = "selection" // user selection query
)

// QueryContextDataRecipientKey marks a core handoff whose data belongs to one plugin.
// The recipient still needs to match the query through normal keyword routing.
const QueryContextDataRecipientKey = "__wox_query_context_recipient"

const (
	QueryResultActionTypeExecute QueryResultActionType = "execute"
	QueryResultActionTypeForm    QueryResultActionType = "form"
)

const (
	QueryResultTailTypeText  QueryResultTailType = "text"  // string type
	QueryResultTailTypeImage QueryResultTailType = "image" // WoxImage type
)

const (
	QueryResultTailTextCategoryDefault QueryResultTailTextCategory = "default"
	QueryResultTailTextCategoryDanger  QueryResultTailTextCategory = "danger"
	QueryResultTailTextCategoryWarning QueryResultTailTextCategory = "warning"
	QueryResultTailTextCategorySuccess QueryResultTailTextCategory = "success"
)

const (
	QueryRefinementTypeSingleSelect QueryRefinementType = "singleSelect"
	QueryRefinementTypeMultiSelect  QueryRefinementType = "multiSelect"
	QueryRefinementTypeToggle       QueryRefinementType = "toggle"

	// Deprecated: Use QueryRefinementTypeSingleSelect for sort controls.
	QueryRefinementTypeSort QueryRefinementType = "sort"
)

// Query from Wox. See "Doc/Query.md" for details.
type Query struct {
	// UserEdited excludes automatic launches and restored input from shortcut suggestions.
	UserEdited bool `json:"-"`
	// Id identifies the current query session from UI.
	// It can be used to correlate async updates with the active query.
	Id string

	// SessionId identifies the UI session that owns this query.
	// It stays stable for the lifetime of a UI instance.
	SessionId string

	// By default, Wox will only pass QueryTypeInput query to plugin.
	// plugin author need to enable MetadataFeatureQuerySelection feature to handle QueryTypeSelection query
	Type QueryType

	// Raw query, this includes trigger keyword if it has.
	// We didn't recommend use this property directly. You should always use Search property.
	RawQuery string

	// Trigger keyword of a query. It can be empty if user is using global trigger keyword.
	// Empty trigger keyword means this query will be a global query, see IsGlobalQuery.
	//
	// NOTE: Only available when query type is QueryTypeInput
	TriggerKeyword string

	// Command part of a query.
	// Empty command means this query doesn't have a command.
	//
	// NOTE: Only available when query type is QueryTypeInput
	Command string

	// Search part of a query.
	// Empty search means this query doesn't have a search part.
	Search string

	// User selected or drag-drop data, can be text or file or image etc
	//
	// NOTE: Only available when query type is QueryTypeSelection
	Selection selection.Selection

	// additional query environment data
	// expose more context env data to plugin, E.g. plugin A only show result when active window title is "Chrome"
	Env QueryEnv

	// Refinements carries query-scoped UI state selected by the user. Values are
	// strings to keep the plugin-facing API close to Env-style key/value data;
	// multi-select refinements are encoded as comma-separated strings.
	Refinements map[string]string

	// ContextData carries hidden query-scoped data. Unlike Refinements, this is
	// not rendered by the UI and is intended for plugin handoffs such as a shell
	// working directory.
	QueryHint *common.QueryHint `json:",omitempty"`
	// QueryVariables is immutable source context for built-in plugins, never sent to runtime hosts.
	QueryVariables map[string]string `json:"-"`

	ContextData common.ContextData

	// Scope pins routing to an allowlist of plugins. Empty means default routing.
	// Orthogonal to Type; when set, Search is the visible QueryText without a
	// trigger-keyword prefix.
	// Core-internal only; not forwarded to Node/Python plugin hosts or SDKs.
	Scope common.QueryScope
}

func (q *Query) IsGlobalQuery() bool {
	return q.Type == QueryTypeInput && q.TriggerKeyword == "" && q.Scope.IsEmpty()
}

// HasScope reports whether this query carries an explicit plugin allowlist.
func (q *Query) HasScope() bool {
	return !q.Scope.IsEmpty()
}

// contextDataForPlugin keeps handoff data private if the query's routing changes.
func (q Query) contextDataForPlugin(pluginID string) common.ContextData {
	recipient := q.ContextData[QueryContextDataRecipientKey]
	if recipient == "" {
		return q.ContextData
	}
	if q.TriggerKeyword == "" || !strings.EqualFold(recipient, pluginID) {
		return nil
	}
	data := maps.Clone(q.ContextData)
	delete(data, QueryContextDataRecipientKey)
	return data
}

func (q *Query) String() string {
	if q.Type == QueryTypeInput {
		return q.RawQuery
	}
	if q.Type == QueryTypeSelection {
		return q.Selection.String()
	}
	return ""
}

type QueryEnv struct {
	ActiveWindowTitle string          // active window title when user query, empty if not available
	ActiveWindowPid   int             // active window pid when user query, 0 if not available
	ActiveWindowIcon  common.WoxImage // active window icon when user query, empty if not available

	// active browser url when user query
	// Only available when active window is browser and https://github.com/Wox-launcher/Wox.Chrome.Extension is installed
	ActiveBrowserUrl string

	// These fields are core-only. Do not add them to SDK models or public plugin
	// docs unless we explicitly decide to expose the behavior as public plugin API.
	ActiveWindowId                           string `json:"-"` // exact top-level window ID, including KWin UUIDs
	ActiveWindowIsOpenSaveDialog             bool   `json:"-"` // active window is open/save dialog when user query
	ActiveWindowIsOpenSaveDialogSelectFolder bool   `json:"-"` // open/save dialog is folder-only; implies ActiveWindowIsOpenSaveDialog
	IsHomepage                               bool   `json:"-"` // query is restoring homepage results
}

// QueryEmptyState describes a passive message for a completed, empty single-plugin query.
// Title is required. Both fields accept plain text or plugin-local i18n keys.
type QueryEmptyState struct {
	Title    string
	SubTitle string `json:",omitempty"`
}

// QueryResponse is the complete plugin answer for one query execution.
// The old API returned only []QueryResult, which forced query-scoped UI data
// such as refinements and layout hints into side channels. Keeping them in one
// response lets the UI apply the controls and results from the same query id.
type QueryResponse struct {
	QueryFailed        bool `json:"-"`
	QueryBackpressured bool `json:"-"`
	Results            []QueryResult
	Refinements        []QueryRefinement
	Layout             QueryLayout
	EmptyState         *QueryEmptyState `json:",omitempty"`
	Context            QueryContext
	// PluginPreview is installed once for the active plugin context; later queries do not replace it.
	PluginPreview *WoxPreview `json:",omitempty"`
	// AutoRecordQueryHistory lets built-in Go plugins mark a successful display-only query as completed.
	// It stays inside core so external plugin protocols do not gain a new compatibility contract.
	AutoRecordQueryHistory bool `json:"-"`
}

func NewQueryResponse(results []QueryResult) QueryResponse {
	return QueryResponse{Results: results}
}

// QueryLayout carries query-scoped presentation hints.
// These fields are pointers because zero is a meaningful value for some hints:
// ResultPreviewWidthRatio=0 intentionally gives the preview the full result
// area. The old metadata side request could return that value explicitly; the
// QueryResponse path must keep the same distinction between unset and zero.
type QueryLayout struct {
	Interactions            *QueryInteractions               `json:"-"`
	Icon                    *common.WoxImage                 `json:"Icon,omitempty"`
	ResultPreviewWidthRatio *float64                         `json:"ResultPreviewWidthRatio,omitempty"`
	GridLayout              *MetadataFeatureParamsGridLayout `json:"GridLayout,omitempty"`
	// Window dimensions are internal logical-unit hints, excluded from the plugin wire contract.
	// Non-positive values keep the launcher's normal sizing.
	WindowWidth  int `json:"-"`
	WindowHeight int `json:"-"`
	// ChatMode is an internal UI hint used by the built-in chat plugin.
	ChatMode bool `json:"ChatMode,omitempty"`
}

// previewOnlyQueryLayout hides the result list so a core-owned guidance form
// can use the full result area. Flutter used this for QueryRequirements and
// trigger-keyword conflicts.
func previewOnlyQueryLayout(icon *common.WoxImage) QueryLayout {
	previewOnly := 0.0
	return QueryLayout{
		Icon:                    icon,
		ResultPreviewWidthRatio: &previewOnly,
	}
}

// QueryContext carries the backend's canonical classification for a query.
// The UI can make a quick local guess for immediate rendering, but only core
// has the final parser state after shortcuts and trigger-keyword matching.
type QueryContext struct {
	IsGlobalQuery bool   `json:"IsGlobalQuery"`
	PluginId      string `json:"PluginId"`
}

// BuildQueryContext centralizes the parser result that the UI cannot reproduce
// cheaply. In particular, shortcuts and trigger-keyword parsing happen in core,
// so the response carries the resolved global/plugin classification back.
func BuildQueryContext(query Query, queryPlugin *Instance) QueryContext {
	queryContext := QueryContext{IsGlobalQuery: query.IsGlobalQuery()}
	if !queryContext.IsGlobalQuery && queryPlugin != nil {
		queryContext.PluginId = queryPlugin.Metadata.Id
	}
	return queryContext
}

// ScopeOwnerPlugin returns the scoped plugin instance when exactly one allowlist entry exists.
func ScopeOwnerPlugin(query Query, resolve func(pluginID string) *Instance) *Instance {
	deduped := query.Scope.Deduplicate()
	if len(deduped.Plugins) != 1 {
		return nil
	}
	if resolve == nil {
		return nil
	}
	return resolve(deduped.Plugins[0].PluginID)
}

// QueryRefinement describes one query-scoped control such as type filters or
// sort modes. Options are deliberately simple values because plugins, not core,
// interpret the selected values when the next query is executed.
type QueryRefinement struct {
	Id           string
	Title        string
	Type         QueryRefinementType
	Options      []QueryRefinementOption
	DefaultValue []string
	Hotkey       string
	Persist      bool
}

type QueryRefinementOption struct {
	Value    string
	Title    string
	Icon     common.WoxImage
	Keywords []string
	Count    *int
}

// RefreshQueryParam contains parameters for refreshing a query
type RefreshQueryParam struct {
	// PreserveSelectedIndex controls whether to maintain the previously selected item index after refresh.
	// When true, the user's current selection index in the results list is preserved.
	// When false, the selection resets to the first item (index 0).
	// This keeps the row, so a result that moved to another index is no longer selected.
	PreserveSelectedIndex bool
	// SelectedResultId reselects the result with this id after refresh.
	// The plugin must set the same QueryResult.Id on the rebuilt result.
	// A non-empty id takes precedence over PreserveSelectedIndex, so the highlight
	// follows that result when its row moves. An empty id keeps the index behavior.
	SelectedResultId string
}

const QueryResultDragDataTypeFiles = "files"

// QueryResultDragData opts a result into a native file drag. Leaving it unset
// keeps the result undraggable. OnDragOut is only a post-drag notification.
// After the drag ends Wox hides, unless PreventHideAfterDrag is true.
type QueryResultDragData struct {
	Type  string
	Files []string
	// PreventHideAfterDrag keeps Wox visible after the drag ends. The default
	// is false, matching action PreventHideAfterAction.
	PreventHideAfterDrag bool
}

// QueryResultRestore marks a QueryResult as restorable outside its original query.
// Restorable results support Result Hotkeys/Aliases and, unless ExcludeFromHomepage is true, Homepage.
type QueryResultRestore struct {
	// Data carries optional plugin-defined payload needed to reconstruct this result later.
	Data map[string]string `json:",omitempty"`
	// Dynamic indicates display content changes over time (e.g. stock price, weather).
	// On Homepage/Alias open, Wox renders the saved snapshot immediately and refreshes asynchronously.
	Dynamic bool `json:",omitempty"`
	// ExcludeFromHomepage keeps the result restorable for hotkeys and aliases without showing it on Homepage.
	ExcludeFromHomepage bool `json:",omitempty"`
}

// Query result return from plugin
type QueryResult struct {
	producer              *Plugin
	restoreItem           *setting.HomepageItem
	isSnapshotPlaceholder bool
	restoreTimedOut       bool
	Payloads              []QueryResultPayload `json:",omitempty"`
	// Result id, should be unique. It's optional, if you don't set it, Wox will assign a random id for you
	Id string
	// Title support i18n
	Title string
	// SubTitle support i18n
	SubTitle string
	// ListSubTitle lets built-in results shorten the list label while preserving SubTitle for lookup and hover.
	ListSubTitle string `json:"-"`
	Icon         common.WoxImage
	// IconShowContainer opts into a theme-aware rounded icon background and border.
	IconShowContainer bool
	Preview           WoxPreview
	// Score of the result, the higher the score, the more relevant the result is, more likely to be displayed on top
	Score int64
	// isFallback keeps provisional suggestions below ordinary results after score boosts.
	isFallback bool
	// RankAboveUsage keeps a system-plugin navigation row ahead of action history.
	// A query pin still ranks higher. json:"-" keeps it off the plugin SDK wire format.
	RankAboveUsage bool `json:"-"`
	// IdentityKey optionally identifies one durable item or command, independent of its displayed text.
	// Omit it for placeholders, prompts, and transient states without a durable identity.
	// Usage history, result restoration, Homepage, Result Bindings, and query pins use it.
	IdentityKey string
	// Group results, Wox will group results by group name
	Group string
	// Score of the group, the higher the score, the more relevant the group is, more likely to be displayed on top
	GroupScore int64
	// TitleTags are core-owned chips shown immediately after the title, such as
	// a bound result hotkey or alias. Plugins should leave this empty.
	TitleTags []QueryResultTitleTag
	// Tails are additional results associate with this result, can be displayed in result detail view
	Tails   []QueryResultTail
	Actions []QueryResultAction
	// DragData declares what can be dragged out of Wox for this result.
	DragData *QueryResultDragData
	// Restore declares whether this result can be reconstructed offline/later for Homepage and Result Bindings.
	// Leave nil for non-restorable placeholders, prompts, errors, and transient states.
	Restore *QueryResultRestore `json:",omitempty"`
}

const (
	QueryResultTitleTagKindAlias    = "alias"
	QueryResultTitleTagKindHotkey   = "hotkey"
	QueryResultTitleTagKindSnapshot = "snapshot"
)

// QueryResultTitleTag is one compact chip rendered after a result title.
type QueryResultTitleTag struct {
	Text             string
	Kind             string
	Tooltip          string
	TooltipAgeFormat string    `json:"-"`
	TooltipSavedAt   time.Time `json:"-"`
}

type QueryResultTail struct {
	// Tail id, should be unique. It's optional, if you don't set it, Wox will assign a random id for you
	Id           string
	Type         QueryResultTailType
	Text         string                      // only available when type is QueryResultTailTypeText
	TextCategory QueryResultTailTextCategory // optional semantic category when type is QueryResultTailTypeText
	TextColor    string                      `json:",omitempty"` // Optional #RRGGBB or #RRGGBBAA accent for text tails.
	Image        common.WoxImage             // only available when type is QueryResultTailTypeImage
	ImageWidth   *float64                    // optional width for image tails
	ImageHeight  *float64                    // optional height for image tails
	// Tooltip is hover-only context for compact tails. This keeps visual-only tails
	// readable without forcing plugins to trade result width for explanatory text.
	Tooltip string
	// Additional data associate with this tail, can be retrieved later
	ContextData map[string]string

	// internal use
	IsSystemTail bool
}

func NewQueryResultTailText(text string) QueryResultTail {
	return NewQueryResultTailTextWithCategory(text, QueryResultTailTextCategoryDefault)
}

func NewQueryResultTailTextWithCategory(text string, category QueryResultTailTextCategory) QueryResultTail {
	if category == "" {
		category = QueryResultTailTextCategoryDefault
	}

	return QueryResultTail{
		Type:         QueryResultTailTypeText,
		Text:         text,
		TextCategory: category,
	}
}

func NewQueryResultTailTexts(texts ...string) []QueryResultTail {
	return lo.Map(texts, func(text string, index int) QueryResultTail {
		return NewQueryResultTailText(text)
	})
}

type QueryResultAction struct {
	restoreDefault  bool
	deferredRestore bool
	callbackOwner   *Plugin
	// HostCallbackId identifies the closure for this row when a runtime reuses public action IDs.
	HostCallbackId string `json:",omitempty"`
	// Action id, should be unique. It's optional, if you don't set it, Wox will assign a random id for you
	Id string
	// Action type, use QueryResultActionTypeExecute for immediate execution and QueryResultActionTypeForm for form submission
	Type QueryResultActionType
	// Name support i18n
	Name string
	// SearchAliases are additional terms that can find this action in the action panel
	SearchAliases []string
	Icon          common.WoxImage
	// If true, Wox will use this action as default action. There can be only one default action in results
	// This can be omitted, if you don't set it, Wox will use the first action as default action
	IsDefault bool
	// If true, Wox will not hide after user select this result
	PreventHideAfterAction bool
	// Show this action in the toolbar. The default Enter action is always shown;
	// other actions default to panel-only, with their hotkeys still available.
	ShowInToolbar bool
	// Hotkey to trigger this action. E.g. "ctrl+Shift+Space", "Ctrl+1", "Command+K"
	// Case insensitive, space insensitive
	// If IsDefault is true, Hotkey will be set to enter key by default
	// Wox will normalize the hotkey to platform specific format. E.g. "ctrl" will be converted to "control" on macOS
	Hotkey string
	// Additional data associate with this action, can be retrieved later
	ContextData map[string]string

	// For execute action
	Action func(ctx context.Context, actionContext ActionContext) `json:"-"` // Exclude from JSON serialization

	// For form action
	Form     definition.PluginSettingDefinitions
	OnSubmit func(ctx context.Context, actionContext FormActionContext) `json:"-"` // Exclude from JSON serialization

	// internal use
	IsInjectedAction bool `json:"-"`
	IsSystemAction   bool
	// Tail is optional trailing text on the Action Panel row, such as the
	// usage-history score boost on Reset ranking.
	Tail string
	// TailIcon is an optional identity glyph shown at the trailing edge of the
	// Action Panel row, such as the plugin icon on Open plugin settings.
	TailIcon common.WoxImage
}

type ActionContext struct {
	dispatchErr    *error
	HostCallbackId string `json:"-"`
	// The ID of the result that triggered this action
	// This is automatically set by Wox when the action is invoked
	// Useful for calling UpdateResult API to update the result's UI
	ResultId string

	// The ID of the action that was triggered
	// This is automatically set by Wox when the action is invoked
	// Useful for calling UpdateResul API to update this specific action's UI
	ResultActionId string

	// Additional data associate with this action
	ContextData common.ContextData
}

// ReportDispatchError returns host dispatch failures to the originating Core action.
func (c ActionContext) ReportDispatchError(err error) {
	if c.dispatchErr != nil {
		*c.dispatchErr = err
	}
}

type FormActionContext struct {
	ActionContext
	Values map[string]string
}

// UnmarshalJSON accepts IdentityKey and older plugin names.
// identity_key wins over score_key when a plugin sends only the older field.
func (q *QueryResult) UnmarshalJSON(data []byte) error {
	type queryResultAlias QueryResult
	aux := &struct {
		*queryResultAlias
		IdentityKeyCamel string `json:"identityKey"`
		IdentityKeySnake string `json:"identity_key"`
		ScoreKey         string `json:"ScoreKey"`
		ScoreKeyCamel    string `json:"scoreKey"`
		ScoreKeySnake    string `json:"score_key"`
	}{queryResultAlias: (*queryResultAlias)(q)}
	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}
	if strings.TrimSpace(q.IdentityKey) == "" {
		q.IdentityKey = firstResultIdentityKey(aux.IdentityKeyCamel, aux.IdentityKeySnake, aux.ScoreKey, aux.ScoreKeyCamel, aux.ScoreKeySnake)
	}
	return nil
}

// firstResultIdentityKey returns the first non-blank identity sent by a plugin.
func firstResultIdentityKey(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (q *QueryResult) ToUI() QueryResultUI {
	var titleTags []QueryResultTitleTag
	if len(q.TitleTags) > 0 {
		titleTags = append([]QueryResultTitleTag(nil), q.TitleTags...)
	}
	var actions []QueryResultActionUI
	if len(q.Actions) > 0 {
		actions = make([]QueryResultActionUI, len(q.Actions))
		for index := range q.Actions {
			action := &q.Actions[index]
			actionType := action.Type
			if actionType == "" {
				actionType = QueryResultActionTypeExecute
			}
			var searchAliases []string
			if len(action.SearchAliases) > 0 {
				searchAliases = append([]string(nil), action.SearchAliases...)
			}
			actions[index] = QueryResultActionUI{
				RestoreDefault:         action.restoreDefault,
				Id:                     action.Id,
				Type:                   actionType,
				Name:                   action.Name,
				SearchAliases:          searchAliases,
				Icon:                   action.Icon,
				IsDefault:              action.IsDefault,
				PreventHideAfterAction: action.PreventHideAfterAction,
				ShowInToolbar:          action.ShowInToolbar,
				Hotkey:                 action.Hotkey,
				Form:                   action.Form,
				ContextData:            action.ContextData,
				IsInjectedAction:       action.IsInjectedAction,
				IsSystemAction:         action.IsSystemAction,
				Tail:                   action.Tail,
				TailIcon:               action.TailIcon,
			}
		}
	}
	return QueryResultUI{
		Id:                q.Id,
		Title:             q.Title,
		SubTitle:          q.SubTitle,
		ListSubTitle:      q.ListSubTitle,
		Icon:              q.Icon,
		IconShowContainer: q.IconShowContainer,
		Preview:           q.Preview,
		Score:             q.Score,
		Group:             q.Group,
		GroupScore:        q.GroupScore,
		TitleTags:         titleTags,
		Tails:             q.Tails,
		DragData:          q.DragData,
		Actions:           actions,
	}
}

func (q *QueryResponse) ToUI() QueryResponseUI {
	var results []QueryResultUI
	if len(q.Results) > 0 {
		results = make([]QueryResultUI, len(q.Results))
		for index := range q.Results {
			results[index] = q.Results[index].ToUI()
		}
	}
	return QueryResponseUI{
		Results:       results,
		Refinements:   q.Refinements,
		Layout:        q.Layout,
		EmptyState:    q.EmptyState,
		Context:       q.Context,
		PluginPreview: q.PluginPreview,
	}
}

type QueryResultUI struct {
	SourcePluginID    string `json:"-"`
	QueryId           string
	Id                string
	Title             string
	SubTitle          string
	ListSubTitle      string `json:"-"`
	Icon              common.WoxImage
	IconShowContainer bool
	Preview           WoxPreview
	Score             int64
	Group             string
	GroupScore        int64
	TitleTags         []QueryResultTitleTag
	Tails             []QueryResultTail
	Actions           []QueryResultActionUI
	DragData          *QueryResultDragData
	IsGroup           bool
}

type QueryResponseUI struct {
	Results       []QueryResultUI
	Refinements   []QueryRefinement
	Layout        QueryLayout
	EmptyState    *QueryEmptyState
	Context       QueryContext
	PluginPreview *WoxPreview
	// ScopeIcons is core-owned and set from QueryScope before plugin responses.
	// It is not part of the public plugin QueryLayout API.
	ScopeIcons          []common.WoxImage
	QueryStartTimestamp int64 // end-to-end query start timestamp, preferably from UI request send time
}

// RemoveResultOption identifies the result to remove and an optional selection after removal.
type RemoveResultOption struct {
	ResultId         string
	SelectedResultId string
}

// RemoveResultResult reports whether the visible result was removed.
type RemoveResultResult struct {
	Success bool
}

// PushResultsPayload is used to push additional results to UI for a query.
type PushResultsPayload struct {
	QueryId string
	Results []QueryResultUI
}

type QueryResultActionUI struct {
	RestoreDefault         bool `json:",omitempty"`
	IsInjectedAction       bool
	Id                     string
	Type                   QueryResultActionType
	Name                   string
	SearchAliases          []string
	Icon                   common.WoxImage
	IsDefault              bool
	PreventHideAfterAction bool
	ShowInToolbar          bool
	Hotkey                 string
	Form                   definition.PluginSettingDefinitions
	ContextData            map[string]string

	// internal use
	IsSystemAction bool
	Tail           string
	TailIcon       common.WoxImage
}

// UpdatableResult is used to update a query result that is currently displayed in the UI.
//
// This struct serves two purposes:
// 1. As the return type of GetUpdatableResult() - contains the current state of the result
// 2. As the parameter of UpdateResult() - specifies which fields to update
//
// When returned by GetUpdatableResult():
// - All fields contain the current values from the result cache
// - You can modify any fields and pass it back to UpdateResult()
//
// When passed to UpdateResult():
// - All fields except Id are optional (pointers). Only non-nil fields will be updated.
// - This allows you to update specific fields without affecting others.
//
// Example usage:
//
//	// Get current result state
//	updatableResult := api.GetUpdatableResult(ctx, resultId)
//	if updatableResult != nil {
//	    // Modify any fields
//	    newTitle := "Downloading... 50%"
//	    updatableResult.Title = &newTitle
//	    updatableResult.Tails = append(*updatableResult.Tails, NewQueryResultTailText("50%"))
//
//	    // Update the result
//	    api.UpdateResult(ctx, *updatableResult)
//	}
type UpdatableResult struct {
	Payloads *[]QueryResultPayload `json:",omitempty"`
	// Id is required - identifies which result to update
	Id string

	// Optional fields - only non-nil fields will be updated
	Title     *string
	SubTitle  *string
	Icon      *common.WoxImage
	Preview   *WoxPreview
	Tails     *[]QueryResultTail
	TitleTags *[]QueryResultTitleTag
	Actions   *[]QueryResultAction
	DragData  *QueryResultDragData
}

// store latest result value after query/refresh, so we can retrieve data later in action/refresh
func newQueryInputWithPlugins(query string, pluginInstances []*Instance) (Query, *Instance) {
	var terms = strings.Split(query, " ")
	if len(terms) == 0 {
		return Query{
			Type:     QueryTypeInput,
			RawQuery: query,
		}, nil
	}

	var rawQuery = query
	var triggerKeyword, command, search string
	var possibleTriggerKeyword = terms[0]
	var mustContainSpace = strings.Contains(query, " ")

	pluginInstance, found := lo.Find(pluginInstances, func(instance *Instance) bool {
		return lo.Contains(instance.GetTriggerKeywords(), possibleTriggerKeyword)
	})
	if found && mustContainSpace {
		// non global trigger keyword
		triggerKeyword = possibleTriggerKeyword

		if len(terms) == 1 {
			// no command and search
			command = ""
			search = ""
		} else {
			if len(terms) == 2 {
				// e.g "wpm install", we treat "install" as search, only "wpm install " will be treated as command
				command = ""
				search = terms[1]
			} else {
				var possibleCommand = terms[1]
				if lo.ContainsBy(pluginInstance.GetQueryCommands(), func(item MetadataCommand) bool {
					return item.Command == possibleCommand
				}) {
					// command and search
					command = possibleCommand
					search = strings.Join(terms[2:], " ")
				} else {
					// no command, only search
					command = ""
					search = strings.Join(terms[1:], " ")
				}
			}
		}
	} else {
		// non trigger keyword
		triggerKeyword = ""
		command = ""
		search = rawQuery
		pluginInstance = nil
	}

	return Query{
		Type:           QueryTypeInput,
		RawQuery:       query,
		TriggerKeyword: triggerKeyword,
		Command:        command,
		Search:         search,
	}, pluginInstance
}
