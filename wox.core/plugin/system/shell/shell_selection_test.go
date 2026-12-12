package shell

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"wox/plugin"
	"wox/util/selection"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestShellPresetDisabledCompatibility(t *testing.T) {
	for _, tc := range []struct {
		row      string
		disabled bool
	}{
		{`{"Alias":"new"}`, false},
		{`{"Enabled":true}`, false},
		{`{"Enabled":false}`, true},
		{`{"Disabled":false,"Enabled":false}`, false},
		{`{"Disabled":true,"Enabled":true}`, true},
	} {
		var cmd shellCommand
		if err := json.Unmarshal([]byte(tc.row), &cmd); err != nil || cmd.Disabled != tc.disabled || cmd.ShowInSelection {
			t.Fatalf("%s: command=%+v, err=%v", tc.row, cmd, err)
		}
	}
}

// A selection query can be populated by a drop or automation without a matching front-window snapshot.
func TestShellSelectionQueriesUseCurrentPayload(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&ShellHistory{}); err != nil {
		t.Fatal(err)
	}
	const presets = `[
		{"Alias":"files","Command":"tool {wox:selected_file}","ShowInSelection":true},
		{"Alias":"text","Command":"tool {wox:selected_text}","ShowInSelection":true},
		{"Alias":"off","Command":"off","Disabled":true,"ShowInSelection":true},
		{"Alias":"ordinary","Command":"ordinary"},
		{"Alias":"both","Command":"tool","ShowInSelection":true}
	]`
	s := ShellPlugin{api: &shellQueryTestAPI{settings: map[string]string{shellCommandsSettingKey: presets, shellInterpreterSettingKey: "sh"}}, historyManager: &ShellHistoryManager{db: db}}
	stale := map[string]string{plugin.QueryVariableSelectedText: "stale-text"}
	for _, tc := range []struct {
		selected selection.Selection
		want     []string
		input    string
	}{
		{selection.Selection{Type: selection.SelectionTypeFile, FilePaths: []string{"Weather.wox"}}, []string{"files", "both"}, "Weather.wox"},
		{selection.Selection{Type: selection.SelectionTypeText, Text: "new selection"}, []string{"text", "both"}, "new selection"},
		{selection.Selection{Type: selection.SelectionTypeFile, FilePaths: []string{"a b", "new-file"}}, []string{"files", "both"}, "new-file"},
	} {
		results := s.Query(context.Background(), plugin.Query{
			Type: plugin.QueryTypeSelection, Selection: tc.selected, Search: "menu filter", QueryVariables: stale,
		}).Results
		var titles []string
		for _, result := range results {
			if result.Group != "" || result.GroupScore != 0 {
				t.Errorf("selection %s: %q should rank alongside other actions, got group %q with score %d", tc.selected.Type, result.Title, result.Group, result.GroupScore)
			}
			titles = append(titles, result.Title)
		}
		if !slices.Equal(titles, tc.want) {
			t.Fatalf("selection %s: got %v, want %v", tc.selected.Type, titles, tc.want)
		}
		command := results[0].Actions[0].ContextData[shellActionCommandKey]
		if !strings.Contains(command, tc.input) || strings.Contains(command, "stale-") || strings.Contains(command, "menu filter") {
			t.Fatalf("unexpected selection command %q", command)
		}
	}
	shellResults := s.Query(context.Background(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: ">"}).Results
	if !slices.ContainsFunc(shellResults, func(result plugin.QueryResult) bool {
		return result.Title == "both" && result.Group == "i18n:plugin_shell_commands" && result.GroupScore == 100
	}) {
		t.Fatal("empty > query should keep saved commands grouped above history")
	}
	normalResults := s.Query(context.Background(), plugin.Query{
		Type: plugin.QueryTypeInput, Search: "files",
	}).Results
	if len(normalResults) != 1 || normalResults[0].Title != "files" {
		t.Fatalf("normal query results = %+v", normalResults)
	}
	for _, action := range normalResults[0].Actions {
		if action.Id == "execute" || action.Id == "execute_background" {
			t.Fatalf("normal query without selection produced executable action: %+v", action)
		}
	}
	if stale[plugin.QueryVariableSelectedText] != "stale-text" {
		t.Fatal("selection query mutated the shared window snapshot")
	}
}
