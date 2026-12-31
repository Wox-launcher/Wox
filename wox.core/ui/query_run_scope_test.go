package ui

import (
	"context"
	"testing"

	"wox/common"
	"wox/plugin"
	"wox/ui/contract"
)

func TestQueryRunKeepsCanonicalContextForMultiPluginScope(t *testing.T) {
	query := plugin.Query{
		Id:   "query",
		Type: plugin.QueryTypeInput,
		Scope: common.QueryScope{Plugins: []common.QueryScopePlugin{
			{PluginID: "one"},
			{PluginID: "two"},
		}},
	}
	run := newQueryRun(context.Background(), contract.QueryRequest{}, nil, query, nil, newSessionQuery(query.Id, nil))
	run.addResponse(plugin.QueryResponseUI{
		Context:    plugin.QueryContext{PluginId: "one"},
		EmptyState: &plugin.QueryEmptyState{Title: "not shared"},
	})
	if run.latestResponse.EmptyState != nil {
		t.Fatal("plugin controlled the aggregate empty state")
	}
	if run.latestResponse.Context.IsGlobalQuery || run.latestResponse.Context.PluginId != "" {
		t.Fatalf("multi-scope context = %#v, want non-global without owner", run.latestResponse.Context)
	}
}

func TestQueryRunRetainsPluginPreviewOnlyForSingleOwner(t *testing.T) {
	preview := &plugin.WoxPreview{PreviewType: plugin.WoxPreviewTypeText, PreviewData: "player"}
	query := plugin.Query{Id: "query", Type: plugin.QueryTypeInput}
	global := newQueryRun(context.Background(), contract.QueryRequest{}, nil, query, nil, newSessionQuery(query.Id, nil))
	global.addResponse(plugin.QueryResponseUI{PluginPreview: preview})
	if global.latestResponse.PluginPreview != nil {
		t.Fatal("global query accepted plugin preview")
	}
	scoped := newQueryRun(context.Background(), contract.QueryRequest{}, nil, query, &plugin.Instance{}, newSessionQuery(query.Id, nil))
	scoped.addResponse(plugin.QueryResponseUI{PluginPreview: preview})
	scoped.addResponse(plugin.QueryResponseUI{})
	if scoped.latestResponse.PluginPreview != preview {
		t.Fatal("scoped query lost plugin preview before flush")
	}
}

// Only an owner can customize feedback, and only for the current response.
func TestQueryRunEmptyStateRequiresSingleOwner(t *testing.T) {
	ctx := context.Background()
	response := plugin.QueryResponseUI{EmptyState: &plugin.QueryEmptyState{Title: "Empty", SubTitle: "Details"}}
	query := plugin.Query{Id: "query", Type: plugin.QueryTypeInput}
	global := newQueryRun(ctx, contract.QueryRequest{}, nil, query, nil, newSessionQuery(query.Id, nil))
	global.addResponse(response)
	if global.latestResponse.EmptyState != nil {
		t.Fatal("global query retained empty state")
	}
	query.TriggerKeyword = "books"
	scoped := newQueryRun(ctx, contract.QueryRequest{}, nil, query, &plugin.Instance{}, newSessionQuery(query.Id, nil))
	scoped.addResponse(response)
	if scoped.latestResponse.EmptyState != response.EmptyState {
		t.Fatal("lost empty state on a zero-result response")
	}
	scoped.addResponse(plugin.QueryResponseUI{})
	if scoped.latestResponse.EmptyState != nil {
		t.Fatal("stale empty state")
	}
}
