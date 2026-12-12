package plugin

import (
	"context"
	"testing"
	"time"

	"wox/common"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClearSessionStateLeavesOnlyDestroyedWindow(t *testing.T) {
	logger = util.GetLogger()
	manager := newManager()
	left := make(chan context.Context, 2)
	instance := &Instance{Metadata: Metadata{Id: "session-owner", Name: "Session Owner"},
		RuntimeCallbacks: RuntimeCallbacks{LeavePluginQueryCallbacks: []func(context.Context){func(ctx context.Context) { left <- ctx }}}}
	manager.lifecycle.appendPluginInstance(instance)
	for _, session := range []string{"first", "second"} {
		manager.presentation.sessionPluginQueries.Store(session, &sessionPluginQueryState{PluginId: instance.Metadata.Id, QueryId: "query-" + session})
	}
	manager.ClearSessionState(context.Background(), "first")
	select {
	case ctx := <-left:
		assert.Equal(t, "first", util.GetContextSessionId(ctx))
		assert.Equal(t, "query-first", util.GetContextQueryId(ctx))
	case <-time.After(time.Second):
		t.Fatal("destroyed window did not leave the active plugin query")
	}
	assert.False(t, manager.presentation.isPluginActiveInSession("first", instance.Metadata.Id))
	assert.True(t, manager.presentation.isPluginActiveInSession("second", instance.Metadata.Id))
	manager.ClearSessionState(context.Background(), "first")
	select {
	case <-left:
		t.Fatal("duplicate leave callback")
	case <-time.After(30 * time.Millisecond):
	}
}

func newTestManagerWithCachedResult(query Query, result QueryResult) (*Manager, *Instance) {
	manager := &Manager{
		resultStore: newQueryResultStore(),
	}
	pluginInstance := &Instance{
		Metadata: Metadata{
			Id:              "test-plugin",
			TriggerKeywords: []string{"*", "media"},
		},
	}
	sessionQueries := util.NewHashMap[string, *QueryResultSet]()
	resultSet := newQueryResultSet(query)
	resultSet.Results.Store(result.Id, &QueryResultCache{
		Result:         result,
		PluginInstance: pluginInstance,
		Query:          query,
	})
	sessionQueries.Store(query.Id, resultSet)
	manager.resultStore.sessions.Store(query.SessionId, sessionQueries)

	return manager, pluginInstance
}

// Exercise the launcher dispatch path with distinct host bindings and stable public action IDs.
func TestCachedActionsForwardHostCallbackID(t *testing.T) {
	query := Query{Id: "query", SessionId: "session"}
	called := []string{}
	record := func(_ context.Context, action ActionContext) {
		called = append(called, action.ResultId+"/"+action.ResultActionId+"/"+action.HostCallbackId)
		action.ReportDispatchError(context.Canceled)
	}
	manager, _ := newTestManagerWithCachedResult(query, QueryResult{
		Id: "row", Actions: []QueryResultAction{
			{Id: "open", HostCallbackId: "cb1", Action: record},
			{Id: "edit", HostCallbackId: "cb2", Type: QueryResultActionTypeForm, OnSubmit: func(ctx context.Context, form FormActionContext) { record(ctx, form.ActionContext) }},
		},
	})
	manager.presentation = newPluginPresentation(nil, nil)
	require.ErrorIs(t, manager.ExecuteAction(t.Context(), "session", "query", "row", "open"), context.Canceled)
	require.ErrorIs(t, manager.SubmitFormAction(t.Context(), "session", "query", "row", "edit", nil), context.Canceled)
	require.Equal(t, []string{"row/open/cb1", "row/edit/cb2"}, called)
}

func TestGetUpdatableResultKeepsExplicitQueryScope(t *testing.T) {
	oldQuery := Query{Id: "old", SessionId: "session"}
	manager, instance := newTestManagerWithCachedResult(oldQuery, QueryResult{Id: "row", Title: "old title"})
	currentQuery := Query{Id: "current", SessionId: "session"}
	current := newQueryResultSet(currentQuery)
	current.Results.Store("row", &QueryResultCache{Query: currentQuery, PluginInstance: instance, Result: QueryResult{Id: "row", Title: "current title"}})
	session, _ := manager.resultStore.sessions.Load("session")
	session.Store("current", current)
	for _, query := range []Query{oldQuery, currentQuery} {
		ctx := util.WithQueryIdContext(util.WithSessionContext(context.Background(), query.SessionId), query.Id)
		update := manager.GetUpdatableResult(ctx, "row")
		require.NotNil(t, update)
		assert.Equal(t, query.Id+" title", *update.Title)
	}
	for _, query := range []Query{{Id: "missing", SessionId: "session"}, {Id: "current", SessionId: "missing"}} {
		ctx := util.WithQueryIdContext(util.WithSessionContext(context.Background(), query.SessionId), query.Id)
		assert.Nil(t, manager.GetUpdatableResult(ctx, "row"), "missing scope must not resolve another query's row")
	}
	assert.NotNil(t, manager.GetUpdatableResult(context.Background(), "row"), "unscoped legacy lookup remains supported")
}

func TestTrimHiddenSessionQueryCacheKeepsNewest(t *testing.T) {
	initPluginImageTestLocation(t)
	manager := &Manager{
		resultStore: newQueryResultStore(),
	}
	sessionID := "session-hide"
	oldSet := newQueryResultSet(Query{Id: "q1", SessionId: sessionID})
	oldSet.StartedAt = 100
	oldSet.Results.Store("r1", &QueryResultCache{Result: QueryResult{Id: "r1"}})
	newSet := newQueryResultSet(Query{Id: "q2", SessionId: sessionID})
	newSet.StartedAt = 200
	newSet.Results.Store("r2", &QueryResultCache{Result: QueryResult{Id: "r2"}})
	sessionQueries := util.NewHashMap[string, *QueryResultSet]()
	sessionQueries.Store("q1", oldSet)
	sessionQueries.Store("q2", newSet)
	manager.resultStore.sessions.Store(sessionID, sessionQueries)
	manager.resultStore.lazyResultIcons.Store("old-token", &lazyResultIconEntry{SessionId: sessionID, QueryId: "q1"})
	manager.resultStore.lazyResultIcons.Store("new-token", &lazyResultIconEntry{SessionId: sessionID, QueryId: "q2"})

	manager.TrimHiddenSessionQueryCache(context.Background(), sessionID)

	if sessionQueries.Len() != 1 {
		t.Fatalf("cached queries after hide = %d, want 1", sessionQueries.Len())
	}
	if _, ok := sessionQueries.Load("q2"); !ok {
		t.Fatal("newest query must remain after hide")
	}
	if _, ok := sessionQueries.Load("q1"); ok {
		t.Fatal("older query caches must be dropped on hide")
	}
	if _, ok := manager.resultStore.lazyResultIcons.Load("old-token"); ok {
		t.Fatal("stale lazy icons must be dropped with the old query")
	}
	if _, ok := manager.resultStore.lazyResultIcons.Load("new-token"); !ok {
		t.Fatal("newest query lazy icons must remain")
	}

	manager.TrimHiddenSessionQueryCache(context.Background(), sessionID)
	if sessionQueries.Len() != 1 {
		t.Fatalf("second hide trim changed the kept query set, len=%d", sessionQueries.Len())
	}
}

type resultSessionUI struct {
	common.UI
	visible bool
}

func (ui resultSessionUI) IsVisible(context.Context) bool    { return ui.visible }
func (ui resultSessionUI) HasAnyVisibleSession() bool        { return ui.visible }
func (resultSessionUI) IsPrimarySession(session string) bool { return session == "primary" }

// Continue pins only interpreters owning callbacks in the retained query, including pushed rows.
func TestHiddenContinuePinsLatestLiveResults(t *testing.T) {
	ctx := context.Background()
	m := newManager()
	m.AttachUI(resultSessionUI{})
	q := Query{SessionId: "hidden", Id: "latest"}
	i := &Instance{Metadata: Metadata{Id: "producer"}, process: &processLifecycle{}}
	i.setImplementation(lifecycleTestPlugin{})
	m.BeginSessionQuery(q.SessionId, q.Id)
	m.resultStore.startQuery(ctx, q)
	m.resultStore.storeResult(ctx, i, q, QueryLayout{}, QueryResult{Id: "pushed", producer: i.implementationSlot()}, "", aliasMatchNone)
	static := &Instance{Metadata: Metadata{Id: "static"}, process: &processLifecycle{}}
	m.resultStore.storeResult(ctx, static, q, QueryLayout{}, QueryResult{Id: "mru", restoreItem: &setting.HomepageItem{}}, "", aliasMatchNone)
	// A late older pipeline can start after the launcher has already selected its latest query.
	old := Query{Id: "late-old", SessionId: q.SessionId}
	m.resultStore.startQuery(ctx, old)
	m.TrimHiddenSessionQueryCache(ctx, q.SessionId)
	require.Equal(t, map[string]bool{"producer": true}, m.pinnedProcessOwners(ctx, setting.LaunchModeContinue))
	require.Empty(t, m.pinnedProcessOwners(ctx, setting.LaunchModeFresh))
	require.Equal(t, map[string][]ProcessPinReason{"producer": {ProcessPinRetainedQuery}}, m.pinnedProcessReasons(ctx, setting.LaunchModeContinue))
	m.AttachUI(resultSessionUI{visible: true})
	require.Equal(t, map[string][]ProcessPinReason{"producer": {ProcessPinVisibleQuery}}, m.pinnedProcessReasons(ctx, setting.LaunchModeFresh))
	m.AttachUI(resultSessionUI{})
	i.setImplementation(lifecycleTestPlugin{})
	require.Empty(t, m.pinnedProcessOwners(ctx, setting.LaunchModeContinue))
}

func TestContinueSelectionProcessOwners(t *testing.T) {
	ctx := context.Background()
	m := newManager()
	for _, session := range []string{"primary", "secondary"} {
		q := Query{Id: "selection", SessionId: session, Type: QueryTypeSelection}
		i := &Instance{Metadata: Metadata{Id: session}, process: &processLifecycle{}}
		i.setImplementation(lifecycleTestPlugin{})
		m.BeginSessionQuery(session, q.Id)
		m.resultStore.startQuery(ctx, q)
		m.resultStore.storeResult(ctx, i, q, QueryLayout{}, QueryResult{Id: "row", producer: i.implementationSlot()}, "", aliasMatchNone)
	}
	m.AttachUI(resultSessionUI{visible: true})
	require.Equal(t, map[string]bool{"primary": true, "secondary": true}, m.pinnedProcessOwners(ctx, setting.LaunchModeContinue))
	m.AttachUI(resultSessionUI{})
	require.Equal(t, map[string]bool{"secondary": true}, m.pinnedProcessOwners(ctx, setting.LaunchModeContinue))
}

func TestMRUQueriesAndRestoredRowsNeverPinProcesses(t *testing.T) {
	ctx := context.Background()
	m := newManager()
	m.AttachUI(resultSessionUI{visible: true})

	inst := &Instance{Metadata: Metadata{Id: "stock"}, process: &processLifecycle{}}
	inst.setImplementation(lifecycleTestPlugin{})

	homeQuery := Query{Id: "home", SessionId: "primary", Type: QueryTypeInput}
	homeQuery.Env.IsHomepage = true
	m.BeginSessionQuery("primary", homeQuery.Id)
	m.resultStore.startQuery(ctx, homeQuery)
	m.resultStore.storeResult(ctx, inst, homeQuery, QueryLayout{}, QueryResult{
		Id:          "aapl",
		producer:    inst.implementationSlot(),
		restoreItem: &setting.HomepageItem{Hash: "aapl", PluginID: "stock"},
	}, "", aliasMatchNone)

	require.Empty(t, m.pinnedProcessOwners(ctx, setting.LaunchModeFresh))
	require.Empty(t, m.pinnedProcessOwners(ctx, setting.LaunchModeContinue))
	require.Empty(t, m.pinnedProcessReasons(ctx, setting.LaunchModeContinue))

	// Restored alias rows inside a normal global query must also not pin processes.
	globalQuery := Query{Id: "global", SessionId: "primary", Type: QueryTypeInput}
	m.BeginSessionQuery("primary", globalQuery.Id)
	m.resultStore.startQuery(ctx, globalQuery)
	m.resultStore.storeResult(ctx, inst, globalQuery, QueryLayout{}, QueryResult{
		Id:          "alias-aapl",
		producer:    inst.implementationSlot(),
		restoreItem: &setting.HomepageItem{Hash: "aapl", PluginID: "stock"},
	}, "", aliasMatchExact)

	require.Empty(t, m.pinnedProcessOwners(ctx, setting.LaunchModeContinue))
}
