package plugin

import (
	"context"

	"wox/common"
)

var AllSystemPlugin []SystemPlugin

type Plugin interface {
	Init(ctx context.Context, initParams InitParams)
	Query(ctx context.Context, query Query) QueryResponse
}

// FallibleInit is implemented by host-backed plugins whose Init can fail.
// System plugins keep the void Init contract; the manager calls this when present
// so load/enable/health paths can distinguish a finished init from a failed one.
type FallibleInit interface {
	InitWithError(ctx context.Context, initParams InitParams) error
}

type SystemPlugin interface {
	Plugin
	GetMetadata() Metadata
}

// When there is no result from the plugin in global query, Wox will call QueryFallback
type FallbackSearcher interface {
	QueryFallback(ctx context.Context, query Query) []QueryResult
}

// GlanceProvider is implemented by plugins that expose Global Glance items.
// The method is optional so existing plugins keep the minimal Init/Query contract.
type GlanceProvider interface {
	Glance(ctx context.Context, request GlanceRequest) GlanceResponse
}

// QueryResultRestorer is implemented by built-in Go plugins and external host adapters
// that reconstruct a QueryResult from persisted restore data.
type QueryResultRestorer interface {
	RestoreQueryResult(ctx context.Context, request RestoreQueryResultRequest) (*QueryResult, error)
}

// PreparedSearchReleaser drops precomputed fuzzy-match text kept for the query hot path.
// The next query rebuilds it.
type PreparedSearchReleaser interface {
	ReleasePreparedSearchText()
}

// ActionProxyCreator is implemented by plugins that need to create proxy callbacks for actions
// This is used by external plugins (Node.js/Python) to create callbacks that invoke the host
type ActionProxyCreator interface {
	CreateActionProxy(actionId string) func(context.Context, ActionContext)
}

// FormActionProxyCreator is implemented by plugins that need to create proxy callbacks for form actions
// This is used by external plugins (Node.js/Python) to create callbacks that invoke the host
type FormActionProxyCreator interface {
	CreateFormActionProxy(actionId string) func(context.Context, FormActionContext)
}

// ToolbarMsgActionProxyCreator is implemented by external plugins that need
// toolbar msg action callbacks to round-trip through the host runtime.
type ToolbarMsgActionProxyCreator interface {
	CreateToolbarMsgActionProxy(actionId string) func(context.Context, ToolbarMsgActionContext)
}

// ManagedToolbarMsgActionProxyCreator routes actions through a host-owned message snapshot.
type ManagedToolbarMsgActionProxyCreator interface {
	CreateManagedToolbarMsgActionProxy(actionId, snapshotId string) func(context.Context, ToolbarMsgActionContext)
}

// ToolbarSnapshotRetirer discards a host-owned snapshot after its message leaves the session.
type ToolbarSnapshotRetirer interface {
	RetireToolbarSnapshot(context.Context, string)
}

type InitParams struct {
	BackgroundAllowed bool
	API               API
	PluginDirectory   string
	// ConvertIcon prepares an icon in this instance's image cache.
	ConvertIcon func(context.Context, common.WoxImage) common.WoxImage
}
