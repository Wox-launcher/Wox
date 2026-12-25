package system

import (
	"context"
	"encoding/json"
	"strings"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
)

var hotkeyOverviewGlobalAliases = []string{"hotkeys", "shortcuts", "keyboard shortcuts", "keyboard shortcut", "快捷键"}

type hotkeyOverviewPreviewData struct {
	Search string `json:"search"`
}

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &HotkeyOverviewPlugin{})
}

type HotkeyOverviewPlugin struct{}

// GetMetadata declares the dedicated shortcut overview plugin context.
func (p *HotkeyOverviewPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            common.HotkeyOverviewPluginID,
		Name:          "i18n:plugin_hotkey_overview_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/hotkey-overview.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_hotkey_overview_plugin_description",
		Icon:          icons.Get(icons.PluginHotkeys).String(),
		Entry:         "",
		TriggerKeywords: []string{
			"hotkeys",
		},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
	}
}

func (p *HotkeyOverviewPlugin) Init(ctx context.Context, initParams plugin.InitParams) {}

// Query returns one preview-first result and asks the launcher to give it the full preview area.
func (p *HotkeyOverviewPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	if query.IsGlobalQuery() {
		if !p.isGlobalAlias(query.Search) {
			return plugin.QueryResponse{}
		}
		return plugin.NewQueryResponse([]plugin.QueryResult{p.buildGlobalEntryResult()})
	}

	widthRatio := 0.0
	return plugin.QueryResponse{
		Results: []plugin.QueryResult{
			{
				Title:       "i18n:plugin_hotkey_overview_title",
				SubTitle:    "i18n:plugin_hotkey_overview_subtitle",
				IdentityKey: "hotkey-overview",
				Score:       1000,
				Icon:        icons.Get(icons.PluginHotkeys),
				Preview: plugin.WoxPreview{
					PreviewType: plugin.WoxPreviewTypeHotkeyOverview,
					PreviewData: p.buildPreviewData(query.Search),
				},
				Actions: []plugin.QueryResultAction{
					{
						Name:                   "i18n:plugin_hotkey_overview_open_settings",
						Icon:                   icons.Get(icons.ActionSettings),
						PreventHideAfterAction: true,
						Action: func(ctx context.Context, actionContext plugin.ActionContext) {
							plugin.GetPluginManager().GetUI().OpenSettingWindow(ctx, common.DefaultSettingWindowContext)
						},
					},
				},
			},
		},
		Layout: plugin.QueryLayout{ResultPreviewWidthRatio: &widthRatio},
	}
}

func (p *HotkeyOverviewPlugin) buildPreviewData(search string) string {
	data, err := json.Marshal(hotkeyOverviewPreviewData{Search: strings.TrimSpace(search)})
	if err != nil {
		return "{}"
	}
	return string(data)
}

// isGlobalAlias keeps the global `*` hook limited to explicit shortcut overview searches.
func (p *HotkeyOverviewPlugin) isGlobalAlias(search string) bool {
	search = strings.TrimSpace(search)
	for _, alias := range hotkeyOverviewGlobalAliases {
		if strings.EqualFold(search, alias) {
			return true
		}
	}
	return false
}

// buildGlobalEntryResult sends users into the plugin query context where full preview layout is available.
func (p *HotkeyOverviewPlugin) buildGlobalEntryResult() plugin.QueryResult {
	return plugin.QueryResult{
		Title:       "i18n:plugin_hotkey_overview_title",
		SubTitle:    "i18n:plugin_hotkey_overview_subtitle",
		IdentityKey: "hotkey-overview",
		Score:       1000,
		Icon:        icons.Get(icons.PluginHotkeys),
		Actions: []plugin.QueryResultAction{
			{
				Name:                   "i18n:plugin_hotkey_overview_open_overview",
				Icon:                   icons.Get(icons.ActionOpen),
				IsDefault:              true,
				PreventHideAfterAction: true,
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					plugin.GetPluginManager().GetUI().ChangeQuery(ctx, common.PlainQuery{
						QueryType: plugin.QueryTypeInput,
						QueryText: "hotkeys ",
					})
				},
			},
		},
	}
}
