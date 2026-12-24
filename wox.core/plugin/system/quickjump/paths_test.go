package quickjump

import (
	"testing"
	"wox/plugin"
	"wox/plugin/plugintest"
)

func TestWindowsAndUnixQuickJumpPathDetection(t *testing.T) {
	p := &QuickJumpPlugin{api: plugintest.StubAPI{}}
	query := plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "jump", Command: quickJumpCommandAdd}
	empty := p.Query(t.Context(), query)
	if len(empty.Results) != 0 || empty.EmptyState == nil || empty.EmptyState.Title != "i18n:plugin_quickjump_no_current_folder" {
		t.Fatalf("missing directory = %+v", empty)
	}
	root := t.TempDir()
	query.Search = root + "/missing"
	if invalid := p.Query(t.Context(), query); len(invalid.Results) != 0 || invalid.EmptyState == nil || invalid.EmptyState.Title != "i18n:plugin_quickjump_invalid_folder" {
		t.Fatalf("invalid directory = %+v", invalid)
	}
	query.Search = root
	if valid := p.Query(t.Context(), query); len(valid.Results) != 1 || len(valid.Results[0].Actions) == 0 || valid.EmptyState != nil {
		t.Fatalf("valid directory = %+v", valid)
	}

	if !isWindowsQuickJumpPath(`C:\Users\qianlifeng\Projects`) {
		t.Fatal("expected a drive path to count as Windows")
	}
	if !isWindowsQuickJumpPath(`\\server\share\docs`) {
		t.Fatal("expected a UNC path to count as Windows")
	}
	if isWindowsQuickJumpPath(`/Users/qianlifeng/Projects`) {
		t.Fatal("unix paths must not count as Windows")
	}
	if !isUnixQuickJumpPath(`/Users/qianlifeng/Projects`) {
		t.Fatal("expected an absolute unix path")
	}
	if isUnixQuickJumpPath(`C:\Users\qianlifeng\Projects`) {
		t.Fatal("drive paths must not count as unix")
	}
	if isUnixQuickJumpPath(`\\server\share\docs`) {
		t.Fatal("UNC paths must not count as unix")
	}
}
