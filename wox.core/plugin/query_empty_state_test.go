package plugin

import (
	"encoding/json"
	"testing"
)

// Exercise the same payload used by IPC and WASM plugins, including plugin-local translations.
func TestQueryEmptyStateContract(t *testing.T) {
	var response QueryResponse
	if err := json.Unmarshal([]byte(`{"Results":[],"EmptyState":{"Title":"i18n:none","SubTitle":"i18n:how"}}`), &response); err != nil {
		t.Fatal(err)
	}
	instance := &Instance{Metadata: Metadata{I18n: map[string]map[string]string{"en_US": {"none": "No bookmarks", "how": "Add one"}}}}
	original := response.EmptyState
	m := &Manager{}
	response.EmptyState = m.resolveQueryEmptyState(t.Context(), instance, response)
	state := response.ToUI().EmptyState
	if state == nil || state.Title != "No bookmarks" || state.SubTitle != "Add one" || original.Title != "i18n:none" {
		t.Fatalf("state = %+v, template = %+v", state, original)
	}
	for _, r := range []QueryResponse{
		{}, {EmptyState: &QueryEmptyState{Title: "   ", SubTitle: "alone"}},
		{EmptyState: &QueryEmptyState{Title: "i18n:missing_empty_title"}},
		{EmptyState: state, Results: []QueryResult{{Title: "item"}}},
		{EmptyState: state, PluginPreview: &WoxPreview{}},
	} {
		if got := m.resolveQueryEmptyState(t.Context(), instance, r); got != nil {
			t.Fatalf("unexpected feedback: %+v", got)
		}
	}
}
