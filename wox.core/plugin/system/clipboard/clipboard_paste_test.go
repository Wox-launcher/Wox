package system

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"wox/plugin"
	"wox/util"
	"wox/util/clipboard"
)

func TestClipboardMetadataRegistersPasteCommand(t *testing.T) {
	commands := (&ClipboardPlugin{}).GetMetadata().Commands
	for _, command := range commands {
		if command.Command == clipboardPasteCommand {
			if command.Description != "i18n:plugin_clipboard_command_paste_description" {
				t.Fatalf("paste command description = %q", command.Description)
			}
			return
		}
	}
	t.Fatal("paste command missing from clipboard metadata")
}

func TestResolvePasteCursorEmptyMeansNewest(t *testing.T) {
	records := []ClipboardRecord{
		{ID: "c", Content: "C"},
		{ID: "b", Content: "B"},
		{ID: "a", Content: "A"},
	}

	record, cursorID, found := resolvePasteCursor(records, "")
	if !found {
		t.Fatal("expected newest record")
	}
	if record.ID != "c" || cursorID != "" {
		t.Fatalf("record=%s cursor=%q, want newest C with empty cursor", record.ID, cursorID)
	}
}

type sequentialPasteTestAPI struct {
	clipboardFavoritesTestAPI
	success bool
}

func (a *sequentialPasteTestAPI) Paste(context.Context, plugin.PasteOption) plugin.PasteResult {
	return plugin.PasteResult{Success: a.success}
}

func (a *sequentialPasteTestAPI) GetTranslation(ctx context.Context, key string) string {
	if key == "plugin_clipboard_paste_next" {
		return "Next: %s"
	}
	return a.clipboardFavoritesTestAPI.GetTranslation(ctx, key)
}

// The launcher retains the last row until the plugin asks it to refresh.
func TestAdvancePasteCursorWalksNewestToOldestAndStays(t *testing.T) {
	api := &sequentialPasteTestAPI{}
	db := &trackingDB{recent: []ClipboardRecord{
		{ID: "c", Type: "text", Content: "C"},
		{ID: "b", Type: "text", Content: "B"},
		{ID: "a", Type: "text", Content: "A"},
	}}
	c := &ClipboardPlugin{api: api, db: db}
	query := plugin.Query{Command: clipboardPasteCommand, Env: plugin.QueryEnv{ActiveWindowTitle: "Editor"}}
	row := c.Query(t.Context(), query).Results[0]
	paste := func() {
		t.Helper()
		for _, action := range row.Actions {
			if action.IsDefault {
				action.Action(t.Context(), plugin.ActionContext{ResultId: row.Id})
				return
			}
		}
		t.Fatal("missing default paste action")
	}

	paste()
	if api.refreshCount != 0 || c.pasteCursorID != "" {
		t.Fatal("failed paste advanced the row")
	}
	api.success = true
	for i, want := range []struct{ id, title, subtitle string }{
		{"c", "C", "Next: B"},
		{"b", "B", "Next: A"},
		{"a", "A", ""},
	} {
		if row.Id != want.id || row.Title != want.title || row.SubTitle != want.subtitle {
			t.Fatalf("row = %q / %q / %q, want %+v", row.Id, row.Title, row.SubTitle, want)
		}
		paste()
		if i == len(db.recent)-1 {
			break
		}
		if api.refreshCount != i+1 || !api.lastRefresh.PreserveSelectedIndex {
			t.Fatalf("after successful paste %d: got %d in-place refreshes, want %d", i+1, api.refreshCount, i+1)
		}
		row = c.Query(t.Context(), query).Results[0]
	}
	if c.pasteCursorID != "a" || api.refreshCount != 2 {
		t.Fatal("oldest record must stay selected")
	}
}

func TestResolvePasteCursorMissingIDFallsBackToNewest(t *testing.T) {
	records := []ClipboardRecord{
		{ID: "c", Content: "C"},
		{ID: "b", Content: "B"},
	}

	record, cursorID, found := resolvePasteCursor(records, "missing")
	if !found {
		t.Fatal("expected fallback record")
	}
	if record.ID != "c" || cursorID != "" {
		t.Fatalf("record=%s cursor=%q, want newest C with cleared cursor", record.ID, cursorID)
	}
}

func TestResolvePasteCursorEmptyHistory(t *testing.T) {
	if _, _, found := resolvePasteCursor(nil, "c"); found {
		t.Fatal("empty history must not resolve a record")
	}
	if cursor := advancePasteCursor(nil, "c"); cursor != "" {
		t.Fatalf("empty history advance = %q, want empty", cursor)
	}
}

func TestNextPasteRecordDescribesOlderItem(t *testing.T) {
	records := []ClipboardRecord{
		{ID: "c", Type: "text", Content: "C"},
		{ID: "b", Type: "text", Content: "B"},
		{ID: "a", Type: "text", Content: "A"},
	}

	next, found := nextPasteRecord(records, "")
	if !found || next.ID != "b" {
		t.Fatalf("next after newest = %+v found=%v, want B", next, found)
	}
	next, found = nextPasteRecord(records, "b")
	if !found || next.ID != "a" {
		t.Fatalf("next after B = %+v found=%v, want A", next, found)
	}
	if _, found = nextPasteRecord(records, "a"); found {
		t.Fatal("oldest item must not expose a next record")
	}
}

func TestClipboardRecordDescriptionPrefersAlias(t *testing.T) {
	alias := "receipt"
	record := ClipboardRecord{Type: "text", Content: "a very long clipboard body", Alias: &alias}
	if got := clipboardRecordDescription(record); got != alias {
		t.Fatalf("description = %q, want alias", got)
	}
}

func TestResetPasteCursorClearsID(t *testing.T) {
	plugin := &ClipboardPlugin{pasteCursorID: "b"}
	plugin.resetPasteCursor()
	if plugin.pasteCursorID != "" {
		t.Fatalf("pasteCursorID=%q, want empty after user copy reset", plugin.pasteCursorID)
	}
}

func TestShouldSkipPasteHistoryCapture(t *testing.T) {
	if !shouldSkipPasteHistoryCapture(2000, 1000) {
		t.Fatal("expected skip while window is open")
	}
	if shouldSkipPasteHistoryCapture(1000, 1000) {
		t.Fatal("skip must expire at the window boundary")
	}
	if shouldSkipPasteHistoryCapture(0, 1000) {
		t.Fatal("unset skip window must not block capture")
	}
}

func TestSkipHistoryCaptureDoesNotResetCursor(t *testing.T) {
	plugin := &ClipboardPlugin{
		pasteCursorID:    "b",
		skipHistoryUntil: util.GetSystemTimestamp() + pasteHistorySkipWindowMs,
	}
	if !plugin.shouldSkipHistoryCapture() {
		t.Fatal("expected active skip window")
	}
	if plugin.pasteCursorID != "b" {
		t.Fatal("skip-history window must not reset the paste cursor")
	}
}

type clipboardPasteTimingUI struct {
	imagePasteFailureUI
	onHide func()
}

func (ui clipboardPasteTimingUI) HideApp(context.Context) { ui.onHide() }

// A broken image exercises restoration without altering the system clipboard or sending input.
func TestClipboardImagePasteRespectsWriteFocus(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.png")
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	manager := plugin.GetPluginManager()
	previous := manager.GetUI()
	t.Cleanup(func() { manager.AttachUI(previous) })
	record := ClipboardRecord{ID: "broken", Type: "image", FilePath: path}
	for _, command := range []string{"", clipboardPasteCommand} {
		t.Run("cb "+command, func(t *testing.T) {
			api := &clipboardFavoritesTestAPI{}
			c := &ClipboardPlugin{
				api:        api,
				db:         &trackingDB{recent: []ClipboardRecord{record, {ID: "older", Type: "text", Content: "older"}}},
				imageCache: util.NewHashMap[string, *ImageCacheEntry](),
			}
			query := plugin.Query{TriggerKeyword: "cb", Command: command, Env: plugin.QueryEnv{ActiveWindowTitle: "Editor"}}
			row := c.Query(t.Context(), query).Results[0]
			needsFocus := clipboard.ImageWriteRequiresFocus()
			if row.Actions[0].PreventHideAfterAction == needsFocus {
				t.Errorf("unexpected copy dismissal policy for focus requirement %t", needsFocus)
			}
			beforeRestore := len(api.logs)
			hides := 0
			manager.AttachUI(clipboardPasteTimingUI{onHide: func() {
				hides++
				restoreStarted := len(api.logs) != beforeRestore || c.shouldSkipHistoryCapture()
				if restoreStarted != needsFocus {
					t.Errorf("restoration started before hide = %t, requires focus = %t", restoreStarted, needsFocus)
				}
			}})
			for _, action := range row.Actions {
				if action.IsDefault {
					action.Action(t.Context(), plugin.ActionContext{ResultId: row.Id})
				}
			}
			if hides != 1 || api.notification == "" || api.refreshCount != 0 || c.pasteCursorID != "" {
				t.Fatalf("failed paste: hides=%d, notification=%q, refreshes=%d, cursor=%q", hides, api.notification, api.refreshCount, c.pasteCursorID)
			}
		})
	}
}
