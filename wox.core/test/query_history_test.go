package test

import (
	"context"
	"fmt"
	"testing"
	"time"
	"wox/common"
	"wox/plugin"
	"wox/plugin/plugintest"
	"wox/plugin/system"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
)

// Apply the limit after matching so older hits remain reachable through search.
func TestQueryHistoryReturnsLatestHundredMatches(t *testing.T) {
	ctx := NewTestSuite(t).ctx
	histories := setting.GetSettingManager().GetWoxSetting(ctx).QueryHistories
	original := histories.Get()
	t.Cleanup(func() { require.NoError(t, histories.Set(original)) })
	now := time.Now()
	var entries []setting.QueryHistory
	for n := 1; n <= 102; n++ {
		title := fmt.Sprintf("sample %03d", n)
		if n == 102 {
			title = "other"
		}
		entries = append(entries, setting.QueryHistory{
			Query:     common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: title},
			Timestamp: now.Add(time.Duration(n-102) * time.Hour).UnixMilli(),
		})
	}
	require.NoError(t, histories.Set(entries))

	rows, err := runQuery(ctx, "h ")
	require.NoError(t, err)
	require.Len(t, rows, 100)
	require.Equal(t, "other", rows[0].Title)
	require.Equal(t, "sample 003", rows[99].Title)

	rows, err = runQuery(ctx, "h sample")
	require.NoError(t, err)
	require.Len(t, rows, 100)
	require.Equal(t, "sample 101", rows[0].Title)
	require.Equal(t, "sample 002", rows[99].Title)
}

// Check the launcher's sorted snapshot, since plugin return order is lost in the result cache.
func TestQueryHistoryShowsLatestInputFirst(t *testing.T) {
	ctx := util.WithSessionContext(NewTestSuite(t).ctx, "history-order")
	histories := setting.GetSettingManager().GetWoxSetting(ctx).QueryHistories
	original := histories.Get()
	t.Cleanup(func() { require.NoError(t, histories.Set(original)) })
	now := time.Now()
	require.NoError(t, histories.Set([]setting.QueryHistory{
		{Query: common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: "example archive"}, Timestamp: now.Add(-72 * time.Hour).UnixMilli()},
		{Query: common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: "1+2"}, Timestamp: now.Add(-36 * time.Hour).UnixMilli()},
		{Query: common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: "1+1"}, Timestamp: now.Add(-time.Minute).UnixMilli()},
		{Query: common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: "emoji "}, Timestamp: now.UnixMilli()},
	}))

	manager := plugin.GetPluginManager()
	for _, tc := range []struct {
		input  string
		titles []string
	}{
		{"h ", []string{"Today", "emoji ", "1+1", "Yesterday", "1+2", "History", "example archive"}},
		{"h e", []string{"Today", "emoji ", "History", "example archive"}},
	} {
		query, _, err := manager.NewQuery(ctx, common.PlainQuery{QueryId: tc.input, QueryType: plugin.QueryTypeInput, QueryText: tc.input})
		require.NoError(t, err)
		execution := manager.Query(ctx, query)
		select {
		case <-execution.Done:
		case <-time.After(5 * time.Second):
			t.Fatal("history query timed out")
		}
		rows := manager.BuildQueryResultsSnapshot(query.SessionId, query.Id)
		require.Len(t, rows, len(tc.titles), tc.input)
		for i, title := range tc.titles {
			require.Equal(t, title, rows[i].Title)
			require.Equal(t, title == "Today" || title == "Yesterday" || title == "History", rows[i].IsGroup)
		}
	}
}

type historyActionAPI struct {
	plugintest.StubAPI
	prompt    plugin.ConfirmOption
	approve   bool
	refreshes []plugin.RefreshQueryParam
}

func (a *historyActionAPI) Confirm(_ context.Context, option plugin.ConfirmOption) plugin.ConfirmResult {
	a.prompt = option
	return plugin.ConfirmResult{Confirmed: a.approve}
}

func (a *historyActionAPI) RefreshQuery(_ context.Context, param plugin.RefreshQueryParam) {
	a.refreshes = append(a.refreshes, param)
}

// A row is tied to a specific occurrence even when its title matches another scope.
func TestQueryHistoryDeleteEntry(t *testing.T) {
	ctx := NewTestSuite(t).ctx
	histories := setting.GetSettingManager().GetWoxSetting(ctx).QueryHistories
	original := histories.Get()
	t.Cleanup(func() { require.NoError(t, histories.Set(original)) })
	entry := setting.QueryHistory{Query: common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: "sample"}, Timestamp: time.Now().UnixMilli()}
	scoped := entry
	scoped.Query.QueryScope.Plugins = []common.QueryScopePlugin{{PluginID: "sample-plugin"}}
	snapshot := []setting.QueryHistory{entry, scoped}
	require.NoError(t, histories.Set(snapshot))

	api := &historyActionAPI{}
	p := &system.QueryHistoryPlugin{}
	p.Init(ctx, plugin.InitParams{API: api})
	rows := p.Query(ctx, plugin.Query{}).Results
	require.Len(t, rows, 2)
	actions := rows[0].Actions
	require.Len(t, actions, 3)
	require.Equal(t, "i18n:plugin_query_history_use", actions[0].Name)
	require.Equal(t, "i18n:plugin_query_history_delete", actions[1].Name)
	require.Equal(t, util.PrimaryHotkey("d"), actions[1].Hotkey)
	actions[1].Action(ctx, plugin.ActionContext{})
	require.Equal(t, []setting.QueryHistory{entry}, histories.Get())
	require.Equal(t, []setting.QueryHistory{entry, scoped}, snapshot)
	require.Equal(t, []plugin.RefreshQueryParam{{PreserveSelectedIndex: true}}, api.refreshes)

	scoped.Timestamp++
	require.NoError(t, histories.Set([]setting.QueryHistory{entry, scoped}))
	actions[1].Action(ctx, plugin.ActionContext{})
	require.Equal(t, []setting.QueryHistory{entry, scoped}, histories.Get())
}

// Clearing from a filtered list requires explicit confirmation and includes unseen entries.
func TestQueryHistoryClearAll(t *testing.T) {
	ctx := NewTestSuite(t).ctx
	histories := setting.GetSettingManager().GetWoxSetting(ctx).QueryHistories
	original := histories.Get()
	t.Cleanup(func() { require.NoError(t, histories.Set(original)) })
	var entries []setting.QueryHistory
	for n := 0; n < 102; n++ {
		entries = append(entries, setting.QueryHistory{Query: common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: fmt.Sprintf("sample %03d", n)}, Timestamp: int64(n + 1)})
	}
	require.NoError(t, histories.Set(entries))
	api := &historyActionAPI{}
	p := &system.QueryHistoryPlugin{}
	p.Init(ctx, plugin.InitParams{API: api})
	filter := plugin.Query{Search: "101"}
	rows := p.Query(ctx, filter).Results
	require.Len(t, rows, 1)
	action := plugin.ActionContext{ResultId: "selected"}
	clearAll := rows[0].Actions[2]
	require.Equal(t, "i18n:plugin_query_history_clear_all", clearAll.Name)
	clearAll.Action(ctx, action)
	require.Equal(t, entries, histories.Get())
	require.True(t, api.prompt.Destructive)
	require.Equal(t, "i18n:plugin_query_history_clear_warning", api.prompt.Message)
	require.Empty(t, api.refreshes)
	api.approve = true
	clearAll.Action(ctx, action)
	require.Empty(t, histories.Get())
	require.NotNil(t, p.Query(ctx, filter).EmptyState)
	require.Len(t, api.refreshes, 1)
}
