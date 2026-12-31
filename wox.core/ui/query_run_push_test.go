package ui

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"wox/common/icons"
	"wox/database"
	"wox/plugin"
	"wox/ui/contract"
	"wox/util"
)

type pushSnapshotView struct {
	contract.View
	contract.QueryView
	sessionID string
	reject    bool
	rows      []plugin.QueryResultUI
	final     bool
}

func (v *pushSnapshotView) SessionID() string { return v.sessionID }

func (v *pushSnapshotView) PushResults(_ context.Context, payload plugin.PushResultsPayload) (bool, error) {
	v.rows = payload.Results
	return !v.reject, nil
}

func (v *pushSnapshotView) ApplyQueryResponse(_ context.Context, response contract.QueryResponse) {
	v.rows = response.Response.Results
	v.final = response.IsFinal
}

// A push may race ordinary responses already polished into the cache. Only
// delivered IDs should appear, and they must survive the empty terminal flush.
func TestQueryRunPushSnapshots(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	if err := database.Init(ctx); err != nil {
		t.Fatal(err)
	}
	db, err := database.GetDB().DB()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	query := plugin.Query{Id: "stream", SessionId: t.Name(), Type: plugin.QueryTypeInput, TriggerKeyword: "fixture"}
	manager := plugin.GetPluginManager()
	ui := GetUIManager()
	view := &pushSnapshotView{sessionID: query.SessionId}
	ui.RegisterView(view)
	defer ui.UnregisterView(query.SessionId)
	defer manager.AttachUI(manager.GetUI())
	manager.AttachUI(ui.GetUI(ctx))
	defer manager.ClearSessionState(ctx, query.SessionId)
	ctx = ui.replaceSessionQuery(ctx, query.SessionId, query.Id)
	<-manager.Query(ctx, query).Done
	run := newQueryRun(ctx, contract.QueryRequest{SessionID: query.SessionId}, view, query, nil, ui.activeQueries.MustLoad(query.SessionId))
	instance := &plugin.Instance{Metadata: plugin.Metadata{Id: "fixture"}}
	api := plugin.NewAPI(instance)
	row := func(id string, score int64) plugin.QueryResult {
		return plugin.QueryResult{Id: id, Title: id, Score: score, Icon: icons.Get(icons.PluginFile)}
	}
	check := func(want ...string) {
		t.Helper()
		var ids []string
		for _, row := range view.rows {
			ids = append(ids, row.Id)
		}
		if !slices.Equal(ids, want) {
			t.Fatalf("snapshot IDs = %v, want %v", ids, want)
		}
	}
	push := func(result plugin.QueryResult) {
		t.Helper()
		if ok := api.PushResults(ctx, query, []plugin.QueryResult{result}); ok == view.reject {
			t.Fatalf("push accepted=%v reject=%v", ok, view.reject)
		}
	}
	regular := manager.PolishResult(ctx, instance, query, plugin.QueryLayout{}, row("ordinary", 2))
	view.reject = true
	push(row("rejected", 5))
	view.reject = false
	push(row("a", 1))
	check("a")
	run.showFallbackResults()
	if run.fallbackHandled {
		t.Fatal("accepted push should suppress empty-query fallback")
	}
	push(row("b", 3))
	check("b", "a")
	push(row("a", 4))
	check("a", "b")
	run.resultDebouncer = util.NewDebouncer(1000, 1000, run.flush)
	run.addResponse(plugin.QueryResponseUI{Results: []plugin.QueryResultUI{regular.ToUI()}})
	run.resultDebouncer.FlushNow(ctx, "immediate")
	check("a", "b", "ordinary")
	// Both deliveries must include every accepted ID regardless of which wins.
	pushed := make(chan bool, 1)
	go func() {
		pushed <- api.PushResults(ctx, query, []plugin.QueryResult{row("c", 1)})
	}()
	run.flush(nil, "done")
	if !<-pushed {
		t.Fatal("current query rejected the concurrent push")
	}
	check("a", "b", "ordinary", "c")
	if !view.final {
		t.Fatal("missing terminal response")
	}
	ui.replaceSessionQuery(context.Background(), query.SessionId, "next")
	if api.PushResults(context.Background(), query, []plugin.QueryResult{row("late", 6)}) {
		t.Fatal("superseded query accepted a push")
	}
	check("a", "b", "ordinary", "c")
}
