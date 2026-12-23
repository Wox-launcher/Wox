package contract

import (
	"context"

	"wox/common"
	"wox/plugin"
)

// Services is the typed boundary exposed by core to the embedded UI.
type Services interface {
	LifecycleServices
	QueryServices
	InteractionServices
	SettingsServices
	WrappedServices
}

// QueryRequest contains one already-decoded query from the launcher.
type QueryRequest struct {
	UserEdited         bool
	RequestID          string
	SessionID          string
	Query              common.PlainQuery
	SkipCompletionHint bool
	SentTimestamp      int64
	RefinementScope    RefinementScope
}

// RefinementScope identifies one plugin command's saved defaults.
type RefinementScope struct {
	PluginID string
	Command  string
}

// RefinementDefaults carries a scope and its saved selections on entry.
type RefinementDefaults struct {
	Scope RefinementScope
	// SavedValues is only loaded on scope changes. An empty non-nil map is a saved combination.
	SavedValues   map[string]string
	Restored      bool
	AppliedValues map[string]string
}

// QueryResponse contains one incremental or terminal result snapshot.
type QueryResponse struct {
	QueryID            string
	Response           plugin.QueryResponseUI
	IsFinal            bool
	RefinementDefaults RefinementDefaults
}

// RefinementDefaultServices writes a saved selection. A nil map removes it.
type RefinementDefaultServices interface {
	SetRefinementDefault(context.Context, RefinementScope, map[string]string) error
}

// QueryView receives typed query output from core.
type QueryView interface {
	ApplyQueryResponse(ctx context.Context, response QueryResponse)
	ApplyQueryCompletionHint(ctx context.Context, queryID string, hint *plugin.QueryCompletionHint)
	ApplyQueryError(ctx context.Context, queryID string, err error)
}

// QueryServices exposes high-frequency query and action behavior without transport encoding.
type QueryServices interface {
	// StartQuery registers the generation synchronously in UI submission order.
	// Core schedules plugin work asynchronously and never registers it a second time.
	StartQuery(ctx context.Context, request QueryRequest, view QueryView) error
	QueryStartPage(ctx context.Context, request plugin.StartPageRequest) (plugin.StartPageResponse, error)
	FeatureTipPresented(ctx context.Context, ref plugin.FeatureTipRef) error
	FinishFeatureTip(ctx context.Context, ref plugin.FeatureTipRef, actionID string) error
	PrepareResultDrag(ctx context.Context, sessionID string, queryID string, resultID string) func(plugin.DragOutEvent)
	ResolveDefaultAction(ctx context.Context, sessionID, queryID, resultID string) (plugin.QueryResultUI, string, error)
	ExecuteAction(ctx context.Context, sessionID string, queryID string, resultID string, actionID string) error
	SubmitFormAction(ctx context.Context, sessionID string, queryID string, resultID string, actionID string, values map[string]string) error
	AcceptQueryCompletionHint(ctx context.Context, sessionID string, inputPrefix string, completionText string, source string) error
}

// QuerySelectionServices synchronizes selected-result context with core.
type QuerySelectionServices interface {
	BeginSessionQuery(ctx context.Context, sessionID, queryID string) context.Context
	SelectedResultChanged(ctx context.Context, sessionID, queryID, resultID string)
}
