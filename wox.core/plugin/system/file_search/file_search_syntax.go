package system

import (
	"context"
	"strings"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	"wox/util/filesearch"
)

// syntaxHelp completes a selected example using the user's actual trigger.
func (c *FileSearchPlugin) syntaxHelp(query plugin.Query) plugin.QueryResponse {
	prefix := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(query.Search, "?")))
	var rows []plugin.QueryResult
	for _, example := range []string{`in:"~/Documents"`, `parent:"~/Downloads"`, "ext:pdf,docx", "file:", "folder:", "size:>10mb", "dm:today", "!draft", "!node_modules/", "report | invoice", "report?.pdf", "^README$", "regex:^IMG_[0-9]+"} {
		if !strings.HasPrefix(strings.ToLower(example), prefix) {
			continue
		}
		rows = append(rows, plugin.QueryResult{
			Title: example, SubTitle: "i18n:plugin_file_syntax_example",
			Icon: fileIcon, Score: int64(100 - len(rows)),
			Actions: []plugin.QueryResultAction{c.changeFileSearch(query, example+" ", "i18n:plugin_file_syntax_example")},
		})
	}
	return plugin.NewQueryResponse(rows)
}

// A non-modal row keeps invalid or incomplete expressions from triggering a
// toast on every keystroke and leaves the current refinement available.
func (c *FileSearchPlugin) searchNotice(ctx context.Context, query plugin.Query, title string) plugin.QueryResponse {
	response := plugin.NewQueryResponse([]plugin.QueryResult{{Title: title, Icon: fileIcon, SubTitle: query.TriggerKeyword + " ?", Actions: []plugin.QueryResultAction{c.changeFileSearch(query, "?", "i18n:plugin_file_syntax_help")}}})
	response.Refinements = c.buildFileSearchRefinements(ctx)
	return response
}

// Keep the active type refinement when editing the search text.
func (c *FileSearchPlugin) changeFileSearch(query plugin.Query, text, name string) plugin.QueryResultAction {
	return plugin.QueryResultAction{Name: name, Icon: icons.Get(icons.ActionSearch), PreventHideAfterAction: true, Action: func(ctx context.Context, _ plugin.ActionContext) {
		c.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: query.TriggerKeyword + " " + text, QueryRefinements: query.Refinements})
	}}
}

// Reuse the hotkey editor so a saved search follows normal shortcut validation.
func (c *FileSearchPlugin) searchQueryActions(query plugin.Query, request filesearch.SearchQuery) []plugin.QueryResultAction {
	var actions []plugin.QueryResultAction
	if next, ok := request.ToggleScope(); ok {
		actions = append(actions, c.changeFileSearch(query, next+" ", "i18n:plugin_file_scope_toggle"))
	}
	actions = append(actions, plugin.QueryResultAction{Name: "i18n:plugin_file_save_query", Icon: icons.Get(icons.ActionHotkey), Action: func(ctx context.Context, _ plugin.ActionContext) {
		result := c.api.PromptQueryHotkey(ctx, plugin.PromptQueryHotkeyOption{Query: query.TriggerKeyword + " " + query.Search})
		if !result.Success {
			c.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: result.ErrMsg})
		}
	}})
	return actions
}
