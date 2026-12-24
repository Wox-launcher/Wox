package window_manager

import (
	"context"
	"testing"
	"wox/plugin"
)

type emptyGroupsAPI struct{ plugin.API }

func (emptyGroupsAPI) GetSetting(context.Context, string) string { return "[]" }

// A group command with no layouts is informational, including for silent queries.
func TestWindowGroupsEmptyState(t *testing.T) {
	p := &WindowManagerPlugin{api: emptyGroupsAPI{}}
	missing := p.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "window"})
	if len(missing.Results) != 0 || missing.EmptyState == nil || missing.EmptyState.Title != "i18n:plugin_window_manager_no_active_window_title" || missing.EmptyState.SubTitle == "" {
		t.Fatalf("missing target = %+v", missing)
	}
	if global := p.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput}); len(global.Results) != 0 || global.EmptyState != nil {
		t.Fatalf("global window query = %+v", global)
	}
	empty := p.queryWindowGroups(t.Context(), plugin.Query{})
	if len(empty.Results) != 0 || empty.EmptyState == nil || empty.EmptyState.Title != "i18n:plugin_window_manager_group_empty_title" || empty.EmptyState.SubTitle != "i18n:plugin_window_manager_group_empty_subtitle" {
		t.Fatalf("unexpected group feedback: %+v", empty)
	}
	search := p.queryWindowGroups(t.Context(), plugin.Query{Search: "missing"})
	if len(search.Results) != 0 || search.EmptyState != nil {
		t.Fatal("missing groups should use standard search feedback")
	}
}
