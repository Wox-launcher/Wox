package system

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"wox/common"
	"wox/plugin"
	"wox/util"
	"wox/util/filesearch"
)

type fileSearchNavigationAPI struct {
	fileSearchToolbarTestAPI
	query common.PlainQuery
}

func (a *fileSearchNavigationAPI) ChangeQuery(_ context.Context, query common.PlainQuery) {
	a.query = query
}

// TestFileSearchShiftEnterBrowsesFilesAndFolders checks the path queries handed to Folder.
func TestFileSearchShiftEnterBrowsesFilesAndFolders(t *testing.T) {
	root := filepath.Join(t.TempDir(), "项目 files")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "report.txt")
	if err := os.WriteFile(file, []byte("report"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, item := range []filesearch.SearchResult{{Path: root, IsDir: true}, {Path: file}} {
		t.Run(filepath.Base(item.Path), func(t *testing.T) {
			api := &fileSearchNavigationAPI{}
			search := &FileSearchPlugin{api: api}
			actions := search.buildFileSearchResultActions(t.Context(), item, false)
			if actions[0].Name != "i18n:plugin_file_open" || actions[0].PreventHideAfterAction {
				t.Fatal("Enter must keep opening the result")
			}
			browseCount := 0
			revealFound := false
			for _, action := range actions {
				if action.Name == "i18n:plugin_file_open_containing_folder" {
					revealFound = action.Hotkey == util.PrimaryHotkey("enter")
				}
				if action.Hotkey == "shift+enter" {
					browseCount++
					if !action.PreventHideAfterAction || action.IsDefault {
						t.Fatal("browsing must keep Wox visible without becoming the default action")
					}
					action.Action(t.Context(), plugin.ActionContext{})
				}
			}
			want := plugin.FolderBrowseQuery(root)
			if browseCount != 1 || api.query.QueryType != want.QueryType || api.query.QueryText != want.QueryText {
				t.Fatalf("browse count=%d query=%+v, want %+v", browseCount, api.query, want)
			}
			if !item.IsDir && !revealFound {
				t.Fatal("file results must retain the system file manager shortcut")
			}
		})
	}
}

// TestFileSearchSyntaxNavigation exercises completion and scope switching
// without assuming the default trigger or losing the active refinement.
func TestFileSearchSyntaxNavigation(t *testing.T) {
	api := &fileSearchNavigationAPI{}
	search := &FileSearchPlugin{api: api}
	q := plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "find", Search: "? par", Refinements: map[string]string{fileSearchTypeRefinementKey: fileSearchTypeRefinementFile}}
	response := search.Query(t.Context(), q)
	if len(response.Results) != 1 {
		t.Fatalf("help results: %v", response.Results)
	}
	response.Results[0].Actions[0].Action(t.Context(), plugin.ActionContext{})
	if api.query.QueryText != `find parent:"~/Downloads" ` {
		t.Fatal(api.query)
	}
	q.Search = `parent:"~/Downloads"report`
	request, err := filesearch.ParseSearchQuery(q.Search, false, filesearch.FilesOnly)
	if err != nil {
		t.Fatal(err)
	}
	actions := search.searchQueryActions(q, request)
	actions[0].Action(t.Context(), plugin.ActionContext{})
	if api.query.QueryText != `find in:"~/Downloads" report ` || api.query.QueryRefinements[fileSearchTypeRefinementKey] != fileSearchTypeRefinementFile {
		t.Fatal(api.query)
	}
}
