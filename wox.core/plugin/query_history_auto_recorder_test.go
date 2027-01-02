package plugin

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"wox/common"
	"wox/setting"
)

func TestAutoQueryHistoryRecorderRecordsStableQueryForCompletion(t *testing.T) {
	recorded := make(chan common.PlainQuery, 1)
	recorder := newAutoQueryHistoryRecorder(10*time.Millisecond, func(ctx context.Context, query common.PlainQuery) {
		recorded <- query
	})
	query := Query{Id: "query", SessionId: "session", Type: QueryTypeInput, RawQuery: "time in ny"}

	recorder.beginQuery(query)
	var response QueryResponse
	if err := json.Unmarshal([]byte(`{"Results":[{"Title":"12:24"}]}`), &response); err != nil {
		t.Fatal(err)
	}
	recorder.schedule(context.Background(), query, response)
	recorder.schedule(context.Background(), query, response)

	var history common.PlainQuery
	select {
	case history = <-recorded:
	case <-time.After(time.Second):
		t.Fatal("stable display query was not recorded")
	}
	if history.QueryText != "time in ny" || history.QueryType != QueryTypeInput {
		t.Fatalf("recorded query = %#v", history)
	}
	// A slow plugin can finish after the first response has already been recorded.
	recorder.schedule(context.Background(), query, response)
	select {
	case duplicate := <-recorded:
		t.Fatalf("recorded duplicate query: %#v", duplicate)
	case <-time.After(30 * time.Millisecond):
	}

	prefix, _ := newQueryInputWithPlugins("time in", getFakePluginInstances())
	hint := BuildQueryCompletionHint(prefix, nil, []setting.QueryHistory{{Query: history, Timestamp: 1}})
	if hint == nil || hint.CompletionText != "time in ny" || hint.Suffix != " ny" {
		t.Fatalf("completion hint = %#v", hint)
	}
}

func TestAutoQueryHistoryRecorderPreservesScope(t *testing.T) {
	recorded := make(chan common.PlainQuery, 1)
	recorder := newAutoQueryHistoryRecorder(10*time.Millisecond, func(ctx context.Context, query common.PlainQuery) {
		recorded <- query
	})
	query := Query{
		Id:        "scoped",
		SessionId: "session",
		Type:      QueryTypeInput,
		RawQuery:  "desktop",
		Scope:     common.QueryScope{Plugins: []common.QueryScopePlugin{{PluginID: "explorer"}}},
	}
	recorder.beginQuery(query)
	recorder.schedule(context.Background(), query, QueryResponse{
		Results: []QueryResult{{Title: "Desktop"}},
	})

	var history common.PlainQuery
	select {
	case history = <-recorded:
	case <-time.After(time.Second):
		t.Fatal("scoped display query was not recorded")
	}
	if history.QueryScope.Identity() != "explorer" {
		t.Fatalf("recorded scope = %#v", history.QueryScope)
	}
}

func TestAutoQueryHistoryRecorderCancelsOlderQuery(t *testing.T) {
	recorded := make(chan common.PlainQuery, 1)
	recorder := newAutoQueryHistoryRecorder(20*time.Millisecond, func(ctx context.Context, query common.PlainQuery) {
		recorded <- query
	})
	oldQuery := Query{Id: "old", SessionId: "session", Type: QueryTypeInput, RawQuery: "time in ny"}
	newQuery := Query{Id: "new", SessionId: "session", Type: QueryTypeInput, RawQuery: "time in lon"}
	response := QueryResponse{Results: []QueryResult{{Title: "time"}}}

	recorder.beginQuery(oldQuery)
	recorder.schedule(context.Background(), oldQuery, response)
	recorder.beginQuery(newQuery)
	// A response from the old plugin pipeline must not revive the cancelled query.
	recorder.schedule(context.Background(), oldQuery, response)
	recorder.schedule(context.Background(), newQuery, response)
	if recorder.finish(oldQuery.SessionId, oldQuery.Id) {
		t.Fatal("an action on a previous query cancelled the current query")
	}

	select {
	case query := <-recorded:
		if query.QueryText != newQuery.RawQuery {
			t.Fatalf("recorded stale query %q", query.QueryText)
		}
	case <-time.After(time.Second):
		t.Fatal("latest display query was not recorded")
	}
	select {
	case query := <-recorded:
		t.Fatalf("recorded an extra query: %#v", query)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestAutoQueryHistoryRecorderRejectsIneligibleResponses(t *testing.T) {
	recorded := make(chan common.PlainQuery, 1)
	recorder := newAutoQueryHistoryRecorder(5*time.Millisecond, func(ctx context.Context, query common.PlainQuery) {
		recorded <- query
	})
	tests := []struct {
		name     string
		query    Query
		response QueryResponse
	}{
		{name: "history search", query: Query{Id: "one", SessionId: "one", Type: QueryTypeInput, RawQuery: "history abc"}, response: QueryResponse{Context: QueryContext{PluginId: common.QueryHistoryPluginID}, Results: []QueryResult{{Title: "abc"}}}},
		{name: "failed", query: Query{Id: "failed", SessionId: "failed", Type: QueryTypeInput, RawQuery: "sample"}, response: QueryResponse{QueryFailed: true, Results: []QueryResult{{Title: "error"}}}},
		{name: "settings required", query: Query{Id: "setup", SessionId: "setup", Type: QueryTypeInput, RawQuery: "sample"}, response: QueryResponse{Results: []QueryResult{{Preview: WoxPreview{PreviewType: WoxPreviewTypeQueryRequirementSettings}}}}},
		{name: "empty results", query: Query{Id: "two", SessionId: "two", Type: QueryTypeInput, RawQuery: "1+1"}, response: QueryResponse{}},
		{name: "selection query", query: Query{Id: "three", SessionId: "three", Type: QueryTypeSelection, RawQuery: "1+1"}, response: QueryResponse{Results: []QueryResult{{Title: "2"}}}},
		{name: "blank input", query: Query{Id: "four", SessionId: "four", Type: QueryTypeInput, RawQuery: "   "}, response: QueryResponse{Results: []QueryResult{{Title: "2"}}}},
		{name: "no session", query: Query{Id: "five", Type: QueryTypeInput, RawQuery: "1+1"}, response: QueryResponse{Results: []QueryResult{{Title: "2"}}}},
		{name: "no query id", query: Query{SessionId: "six", Type: QueryTypeInput, RawQuery: "1+1"}, response: QueryResponse{Results: []QueryResult{{Title: "2"}}}},
	}

	for _, test := range tests {
		recorder.beginQuery(test.query)
		recorder.schedule(context.Background(), test.query, test.response)
	}
	actioned := Query{Id: "action", SessionId: "action", Type: QueryTypeInput, RawQuery: "sample"}
	recorder.beginQuery(actioned)
	result := NewQueryResponse([]QueryResult{{Title: "sample"}})
	recorder.schedule(t.Context(), actioned, result)
	if !recorder.finish(actioned.SessionId, actioned.Id) {
		t.Fatal("action did not cancel pending history")
	}
	recorder.schedule(t.Context(), actioned, result)
	select {
	case query := <-recorded:
		t.Fatalf("recorded ineligible query: %#v", query)
	case <-time.After(30 * time.Millisecond):
	}
}
