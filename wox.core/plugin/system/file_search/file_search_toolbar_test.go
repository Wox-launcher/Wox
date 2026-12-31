package system

import (
	"context"
	"strings"
	"testing"
	"wox/plugin"
	"wox/plugin/plugintest"
	"wox/util"
	"wox/util/filesearch"
)

type fileSearchToolbarTestAPI struct {
	plugintest.StubAPI
}

type fullProgressToolbarAPI struct {
	fileSearchToolbarTestAPI
	messages []plugin.ToolbarMsg
}

func (a *fullProgressToolbarAPI) ShowToolbarMsg(_ context.Context, msg plugin.ToolbarMsg) {
	a.messages = append(a.messages, msg)
}

func (a fileSearchToolbarTestAPI) GetTranslation(ctx context.Context, key string) string {
	switch key {
	case "plugin_file_status_indexed_files":
		return "%s files"
	case "plugin_file_status_full_indexing_progress":
		return "Full indexing... %s files (%s/s) · %s"
	case "plugin_file_status_full_indexing_saving":
		return "Full indexing... %s files · %s · saving index"
	case "plugin_file_status_incremental_indexing_elapsed":
		return "Incremental indexing %s %s"
	case "plugin_file_status_index_duration_seconds":
		return "%ds"
	case "plugin_file_status_index_duration_minutes":
		return "%dm %02ds"
	case "plugin_file_status_index_duration_hours":
		return "%dh %02dm"
	case "plugin_file_setting_index_stats_unavailable":
		return "-"
	case "plugin_file_setting_index_stats_duration_ms":
		return "%dms"
	case "plugin_file_setting_index_stats_duration_seconds_ms":
		return "%ds %dms"
	default:
		return key
	}
}

func TestIncrementalToolbarMessageWaitsForMinimumVisibleDuration(t *testing.T) {
	plugin := &FileSearchPlugin{api: fileSearchToolbarTestAPI{}}

	status := filesearch.StatusSnapshot{
		IsIndexing:         true,
		ActiveRunKind:      filesearch.RunKindIncremental,
		ActiveRunElapsedMs: 999,
		ActiveRunFileCount: 3,
	}
	if _, found := plugin.buildToolbarMsgFromStatus(context.Background(), status, false); found {
		t.Fatal("expected sub-second incremental indexing to stay silent")
	}

	status.ActiveRunElapsedMs = 1000
	msg, found := plugin.buildToolbarMsgFromStatus(context.Background(), status, false)
	if !found {
		t.Fatal("expected one-second incremental indexing to show toolbar status")
	}
	if !msg.Indeterminate || !msg.IsPersist {
		t.Fatal("expected incremental indexing toolbar status to keep spinner and remain visible")
	}
	if !strings.Contains(msg.Title, "Incremental indexing") {
		t.Fatalf("expected incremental indexing title, got %q", msg.Title)
	}
}

// TestFullIndexToolbarKeepsElapsedDuringSaving checks progress before the first
// file, during scanning, and while counts stop changing during publication.
func TestFullIndexToolbarKeepsElapsedDuringSaving(t *testing.T) {
	c := &FileSearchPlugin{api: fileSearchToolbarTestAPI{}}
	status := filesearch.StatusSnapshot{IsIndexing: true, ActiveRunKind: filesearch.RunKindFull, ActiveRunStatus: filesearch.RunStatusPlanning}
	msg, found := c.buildToolbarMsgFromStatus(context.Background(), status, false)
	if !found || !msg.Indeterminate || !msg.IsPersist || !strings.Contains(msg.Title, "0 files") || !strings.Contains(msg.Title, "0s") {
		t.Fatalf("initial progress: %+v", msg)
	}
	status.ActiveRunFileCount, status.ActiveRunElapsedMs = 12345, 5000
	status.ActiveRunStatus = filesearch.RunStatusExecuting
	scanning := c.buildIndexingToolbarTitle(context.Background(), status)
	if !strings.Contains(scanning, "12,345 files") || !strings.Contains(scanning, "5s") {
		t.Fatalf("scan progress: %s", scanning)
	}
	status.ActiveRunStatus = filesearch.RunStatusFinalizing
	saving := c.buildIndexingToolbarTitle(context.Background(), status)
	status.ActiveRunElapsedMs = 6000
	later := c.buildIndexingToolbarTitle(context.Background(), status)
	if !strings.Contains(saving, "saving index") || !strings.Contains(saving, "12,345 files") || !strings.Contains(later, "6s") || saving == later {
		t.Fatalf("saving progress froze: %q -> %q", saving, later)
	}
}

// TestNewFullIndexReplacesCompletionHold preserves the hold for incidental
// incremental work, while a deliberate full rebuild shows progress immediately.
func TestNewFullIndexReplacesCompletionHold(t *testing.T) {
	api := &fullProgressToolbarAPI{}
	c := &FileSearchPlugin{api: api}
	c.armCompletionToolbarHold()
	status := filesearch.StatusSnapshot{IsIndexing: true, ActiveRunKind: filesearch.RunKindIncremental, ActiveRunElapsedMs: 2000}
	c.syncToolbarMsgWithStatus(context.Background(), status, false)
	if len(api.messages) != 0 {
		t.Fatal("incidental incremental work replaced the completion summary")
	}
	status.ActiveRunKind = filesearch.RunKindFull
	c.syncToolbarMsgWithStatus(context.Background(), status, false)
	if len(api.messages) != 1 || c.shouldHoldCompletionToolbar() {
		t.Fatal("new full build remained hidden behind the previous completion hold")
	}
}

func TestFileSearchResultDeclaresPath(t *testing.T) {
	c := &FileSearchPlugin{api: fileSearchToolbarTestAPI{}}
	item := filesearch.SearchResult{Path: t.TempDir(), Name: "folder", IsDir: true}
	results := c.materializeFileSearchResults(t.Context(), plugin.Query{}, []filesearch.SearchResult{item}, false, &fileSearchQueryDiagnostics{})
	if len(results) != 1 || len(results[0].Payloads) != 1 || results[0].Payloads[0].Path != item.Path || results[0].Payloads[0].Type != plugin.ResultPayloadDirectory {
		t.Fatalf("unexpected path result: %#v", results)
	}
}

func TestFileSearchCopyActionsWorkForFilesAndFolders(t *testing.T) {
	api := &fileSearchStatusCopyAPI{}
	fileSearchPlugin := &FileSearchPlugin{api: api}

	fileItem := filesearch.SearchResult{Path: `/Users/demo/main.go`, Name: "main.go", IsDir: false}
	folderItem := filesearch.SearchResult{Path: `C:\Users\qianl\Droppy`, Name: "Droppy", IsDir: true}

	assertFileSearchCopyAction(t, api, fileSearchPlugin.buildFileSearchResultActions(context.Background(), fileItem, false), "i18n:plugin_file_copy_path", util.PrimaryHotkey("shift+c"), fileItem.Path)
	assertFileSearchCopyAction(t, api, fileSearchPlugin.buildFileSearchResultActions(context.Background(), fileItem, false), "i18n:plugin_file_copy_name", util.PrimaryHotkey("shift+n"), "main.go")
	assertFileSearchCopyAction(t, api, fileSearchPlugin.buildFileSearchResultActions(context.Background(), folderItem, false), "i18n:plugin_file_copy_path", util.PrimaryHotkey("shift+c"), folderItem.Path)
	assertFileSearchCopyAction(t, api, fileSearchPlugin.buildFileSearchResultActions(context.Background(), folderItem, false), "i18n:plugin_file_copy_name", util.PrimaryHotkey("shift+n"), "Droppy")
}

func assertFileSearchCopyAction(t *testing.T, api *fileSearchStatusCopyAPI, actions []plugin.QueryResultAction, name, hotkey, want string) {
	t.Helper()
	for _, action := range actions {
		if action.Name != name {
			continue
		}
		if action.Hotkey != hotkey {
			t.Errorf("%s hotkey = %q, want %q", name, action.Hotkey, hotkey)
		}
		api.copiedText = ""
		action.Action(context.Background(), plugin.ActionContext{})
		if api.copiedText != want {
			t.Fatalf("%s copied %q, want %q", name, api.copiedText, want)
		}
		return
	}
	t.Fatalf("missing action %s in %#v", name, actions)
}

func TestFileIndexErrorActionsPreserveOriginalDetails(t *testing.T) {
	c := &FileSearchPlugin{api: fileSearchToolbarTestAPI{}}
	status := filesearch.StatusSnapshot{ErrorRootCount: 1, ErrorRootPath: "/long/index/root", LastError: "scanner: wrapped: permission denied"}
	msg, found := c.buildToolbarMsgFromStatus(context.Background(), status, false)
	if !found || !msg.IsPersist || len(msg.Actions) < 2 {
		t.Fatalf("error toolbar message = %+v", msg)
	}
	var settings, copy bool
	for _, action := range msg.Actions {
		if action.Id == "open-settings" {
			settings = action.Action != nil
		}
		if action.Id == "copy-error" {
			copy = action.Action != nil && action.ContextData["details"] == status.ErrorRootPath+"\n"+status.LastError
		}
	}
	if !settings || !copy {
		t.Fatalf("missing recovery or full diagnostic action: %+v", msg.Actions)
	}
	original := buildToolbarMsgSignature(msg)
	status.LastError = "another scanner: wrapped: permission denied"
	updated, _ := c.buildToolbarMsgFromStatus(context.Background(), status, false)
	if buildToolbarMsgSignature(updated) == original {
		t.Fatal("changed full details must refresh callbacks even if the short title is unchanged")
	}
	status.ActiveRunKind = filesearch.RunKindFull
	status.ActiveRunStatus = filesearch.RunStatusCompleted
	status.ActiveRunElapsedMs = 1000
	if msg, found := c.buildToolbarMsgFromStatus(context.Background(), status, false); !found || len(msg.Actions) < 2 {
		t.Fatalf("completed index with failed roots must remain actionable: %+v", msg)
	}
	status = filesearch.StatusSnapshot{LastError: "index database failure"}
	if msg, found := c.buildToolbarMsgFromStatus(context.Background(), status, false); !found || len(msg.Actions) < 2 {
		t.Fatalf("unscoped index error = %+v, found %v", msg, found)
	}
}

// TestFileSearchFolderPreviewVisibility keeps search previews aligned with the index preference.
func TestFileSearchFolderPreviewVisibility(t *testing.T) {
	item := filesearch.SearchResult{Path: t.TempDir(), Name: "folder", IsDir: true}
	for _, skip := range []string{"", "true", "false"} {
		c := &FileSearchPlugin{api: fileSearchSettingAPI{settings: map[string]string{fileSkipHiddenFilesSettingKey: skip}}}
		results := c.materializeFileSearchResults(t.Context(), plugin.Query{}, []filesearch.SearchResult{item}, false, &fileSearchQueryDiagnostics{})
		if len(results) != 1 || results[0].Preview.ShowHiddenFiles != (skip == "false") {
			t.Fatalf("folder preview visibility for skipHiddenFiles=%q", skip)
		}
	}
}
