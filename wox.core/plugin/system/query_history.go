package system

import (
	"context"
	"strings"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	"wox/setting"
	"wox/util"
	"wox/util/diagnostic"
)

var queryHistoryIcon = icons.Get(icons.PluginQueryHistory)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &QueryHistoryPlugin{})
}

type QueryHistoryPlugin struct {
	api plugin.API
}

func (i *QueryHistoryPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            common.QueryHistoryPluginID,
		Name:          "i18n:plugin_query_history_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/query-history.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_query_history_plugin_description",
		Icon:          queryHistoryIcon.String(),
		Entry:         "",
		TriggerKeywords: []string{
			"h",
		},
		Features: []plugin.MetadataFeature{
			{
				Name: plugin.MetadataFeatureIgnoreAutoScore,
			},
		},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
	}
}

func (i *QueryHistoryPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	i.api = initParams.API
}

func (i *QueryHistoryPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	var results []plugin.QueryResult
	queryHistories := setting.GetSettingManager().GetWoxSetting(ctx).QueryHistories.Get()

	if len(queryHistories) == 0 {
		return plugin.QueryResponse{EmptyState: &plugin.QueryEmptyState{Title: "i18n:plugin_query_history_empty"}}
	}

	now := util.GetSystemTime()
	for k := len(queryHistories) - 1; k >= 0 && len(results) < 100; k-- {
		history := queryHistories[k]
		title := history.Query.String()
		if !strings.Contains(title, query.Search) {
			continue
		}

		group, groupScore := queryHistoryGroup(now.Sub(time.UnixMilli(history.Timestamp)))
		results = append(results, plugin.QueryResult{
			Title:       title,
			SubTitle:    util.FormatTimestamp(history.Timestamp),
			IdentityKey: title,
			Group:       group,
			GroupScore:  groupScore,
			// The launcher breaks score ties by title length, so encode the stored recency order.
			Score: int64(k + 1),
			Icon:  queryHistoryIcon,
			Actions: []plugin.QueryResultAction{
				{
					Name:                   "i18n:plugin_query_history_use",
					Icon:                   icons.Get(icons.ActionOpen),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						i.api.ChangeQuery(ctx, history.Query)
					},
				},
				{
					Name:                   "i18n:plugin_query_history_delete",
					Icon:                   icons.Get(icons.ActionDelete),
					Hotkey:                 util.PrimaryHotkey("d"),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, _ plugin.ActionContext) {
						i.refreshAfterEdit(ctx, setting.GetSettingManager().DeleteQueryHistory(history))
					},
				},
				{
					Name:                   "i18n:plugin_query_history_clear_all",
					Icon:                   icons.Get(icons.ActionDelete),
					PreventHideAfterAction: true,
					Action:                 i.confirmClear,
				},
			},
		})
	}

	return plugin.NewQueryResponse(results)
}

// Clearing applies to the full store even when the list is filtered.
func (i *QueryHistoryPlugin) confirmClear(ctx context.Context, _ plugin.ActionContext) {
	if i.api.Confirm(ctx, plugin.ConfirmOption{
		Title: "i18n:plugin_query_history_clear_title", Message: "i18n:plugin_query_history_clear_warning",
		ConfirmLabel: "i18n:plugin_query_history_confirm_clear", Destructive: true,
	}).Confirmed {
		i.refreshAfterEdit(ctx, setting.GetSettingManager().ClearQueryHistory())
	}
}

// Refresh the whole list to remove empty groups and backfill the last visible match.
func (i *QueryHistoryPlugin) refreshAfterEdit(ctx context.Context, err error) {
	if err != nil {
		util.GetLogger().Error(ctx, "failed to update query history: "+diagnostic.ErrorKind(err))
		i.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_query_history_edit_failed"})
	}
	i.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
}

// Match Clipboard's rolling 24-hour windows, including across midnight.
func queryHistoryGroup(age time.Duration) (string, int64) {
	switch {
	case age < 24*time.Hour:
		return "i18n:plugin_query_history_group_today", 90
	case age < 48*time.Hour:
		return "i18n:plugin_query_history_group_yesterday", 80
	default:
		return "i18n:plugin_query_history_group_history", 10
	}
}
