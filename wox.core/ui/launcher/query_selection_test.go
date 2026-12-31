package launcher

import (
	"context"
	"testing"

	"wox/plugin"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

// newQuerySelectionTestApp supplies the launcher controllers without a native UI event loop.
func newQuerySelectionTestApp(t *testing.T) *App {
	t.Helper()
	a := New(false, nil)
	a.uiCall = nil
	t.Cleanup(func() {
		a.querySession.resetQueryTransitionLocked()
		a.querySession.resetQueryLoadingLocked()
		a.cancel()
	})
	return a
}

// TestManualSelectionSurvivesLaterQuerySnapshots reproduces navigation while a query is still publishing results.
func TestManualSelectionSurvivesLaterQuerySnapshots(t *testing.T) {
	a := newQuerySelectionTestApp(t)
	a.setQuery(newInputQuery("sound "))
	queryID := a.querySession.query.QueryID
	first := queryResult{ID: "next"}
	station := queryResult{ID: "station:selected"}
	a.applyResults(queryID, []queryResult{first, station}, nil, nil, nil, 0, false)
	a.moveSelection(1)
	a.applyResults(queryID, []queryResult{first, {ID: "station:new"}, station}, nil, nil, nil, 0, false)
	if a.resultList.selected != 2 {
		t.Fatalf("later batch selected row %d, want the station at row 2", a.resultList.selected)
	}
	a.applyResults(queryID, []queryResult{first, {IsGroup: true}, station}, nil, nil, nil, 0, true)
	if a.resultList.selected != 2 || a.resultList.pendingSelection != nil {
		t.Fatalf("final batch selected row %d with pending selection %+v", a.resultList.selected, a.resultList.pendingSelection)
	}
	a.setQuery(newInputQuery("sound different"))
	a.applyResults(a.querySession.query.QueryID, []queryResult{first, station}, nil, nil, nil, 0, true)
	if a.resultList.selected != 0 {
		t.Fatalf("new query selected row %d, want first result", a.resultList.selected)
	}
}

// TestQueryUndoSelectionMatching covers text identity, duplicate rows, and positional fallback.
func TestQueryUndoSelectionMatching(t *testing.T) {
	target := queryResultSelection{title: "target", subTitle: "detail", index: 2}
	match := queryResult{ID: "new-id", Title: "target", SubTitle: "detail"}
	other := queryResult{Title: "other"}
	group := queryResult{Title: "target", SubTitle: "detail", IsGroup: true}
	for _, test := range []struct {
		name    string
		results []queryResult
		want    int
	}{
		{"reordered new ID", []queryResult{match, other, other}, 0},
		{"duplicate at original position", []queryResult{match, other, match}, 2},
		{"duplicate away from original position", []queryResult{match, match, other}, 0},
		{"subtitle must match", []queryResult{{Title: "target", SubTitle: "different"}, match, other}, 1},
		{"case must match", []queryResult{{Title: "Target", SubTitle: "detail"}, other, other}, 2},
		{"missing preserves position", []queryResult{other, other, other}, 2},
		{"overflow selects first", []queryResult{group, other}, 1},
		{"group is not a match", []queryResult{group, match, other}, 1},
		{"fallback skips group", []queryResult{other, other, group, other}, 3},
		{"final group falls back to first", []queryResult{other, other, group}, 0},
		{"only groups", []queryResult{group, group, group}, -1},
		{"empty", nil, -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			pending := &pendingResultSelection{queryID: "current", querySnapshot: &target}
			for _, complete := range []bool{false, true} {
				selected, preserved, keep := restoreRefreshSelection(test.results, pending, "current", complete)
				if selected != test.want || !preserved || keep == complete {
					t.Fatalf("selection = %d preserved=%v keep=%v complete=%v, want %d", selected, preserved, keep, complete, test.want)
				}
			}
		})
	}
}

// TestQuerySelectionSnapshotRejectsStaleResults prevents transition frames from polluting undo history.
func TestQuerySelectionSnapshotRejectsStaleResults(t *testing.T) {
	a := newQuerySelectionTestApp(t)
	a.querySession.query = newInputQuery("current")
	a.resultList.results = []queryResult{{Title: "live", SubTitle: "detail"}, {IsGroup: true}}
	a.resultList.resultsQueryID = a.querySession.query.QueryID
	a.resultList.selected = 0
	snapshot := a.querySession.captureQuerySnapshot()
	if snapshot.resultSelection == nil || *snapshot.resultSelection != (queryResultSelection{title: "live", subTitle: "detail", index: 0}) {
		t.Fatalf("live snapshot = %+v", snapshot.resultSelection)
	}
	a.querySession.appendQueryUndo(snapshot)
	a.resultList.selected = 1
	a.querySession.appendQueryUndo(a.querySession.captureQuerySnapshot())
	if len(a.querySession.queryHintEditorState.undo) != 1 || a.querySession.queryHintEditorState.undo[0].resultSelection != nil {
		t.Fatal("selection changes must update duplicate snapshots without adding undo steps")
	}
	for _, selected := range []int{-1, 1, 2} {
		a.resultList.selected = selected
		if a.querySession.captureQuerySnapshot().resultSelection != nil {
			t.Fatalf("invalid selected index %d was captured", selected)
		}
	}
	a.resultList.selected = 0
	a.resultList.resultsQueryID = "previous"
	if a.querySession.captureQuerySnapshot().resultSelection != nil {
		t.Fatal("stale results were captured for the new query")
	}
	target := queryResultSelection{title: "pending", index: 4}
	a.resultList.pendingSelection = &pendingResultSelection{queryID: a.querySession.query.QueryID, querySnapshot: &target}
	snapshot = a.querySession.captureQuerySnapshot()
	target.index = 9
	if snapshot.resultSelection == nil || snapshot.resultSelection.index != 4 {
		t.Fatal("pending undo target must be captured without aliasing mutable state")
	}
	a.resultList.pendingSelection.queryID = "previous"
	if a.querySession.captureQuerySnapshot().resultSelection != nil {
		t.Fatal("stale pending selection was captured")
	}
}

// TestChangeQueryUndoRedoSelection exercises repeated navigation before the restored queries respond.
func TestChangeQueryUndoRedoSelection(t *testing.T) {
	a := newQuerySelectionTestApp(t)
	a.setQuery(newInputQuery("first"))
	a.applyResults(a.querySession.query.QueryID, []queryResult{{Title: "other"}, {Title: "first target", SubTitle: "detail"}}, nil, nil, nil, 0, true)
	a.selectResult(1)
	a.setQuery(newInputQuery("second"))
	a.applyResults(a.querySession.query.QueryID, []queryResult{{Title: "second target"}, {Title: "other"}}, nil, nil, nil, 0, true)
	a.selectResult(0)
	a.setQuery(newInputQuery("third"))
	a.applyResults(a.querySession.query.QueryID, []queryResult{{Title: "other"}, {Title: "other"}, {Title: "third target"}}, nil, nil, nil, 0, true)
	a.selectResult(2)
	for _, step := range []struct{ key, query, target string }{
		{"z", "second", "second target"},
		{"z", "first", "first target"},
		{"y", "second", "second target"},
		{"y", "third", "third target"},
		{"z", "second", "second target"},
		{"y", "third", "third target"},
	} {
		previousID := a.querySession.query.QueryID
		if !a.querySession.onQueryHintKey(woxui.KeyEvent{Key: woxui.Key(step.key), Modifiers: queryPrimaryModifier(), Down: true}) {
			t.Fatal("undo/redo key was not handled")
		}
		if a.querySession.query.QueryText != step.query || a.querySession.query.QueryID == previousID || a.resultList.pendingSelection == nil || a.resultList.pendingSelection.queryID != a.querySession.query.QueryID || a.resultList.pendingSelection.querySnapshot.title != step.target {
			t.Fatalf("%s query=%+v pending=%+v, want query=%s target=%s", step.key, a.querySession.query, a.resultList.pendingSelection, step.query, step.target)
		}
	}
	a.applyResults(a.querySession.query.QueryID, []queryResult{{Title: "third target"}, {Title: "other"}}, nil, nil, nil, 0, true)
	if a.resultList.selected != 0 || a.resultList.pendingSelection != nil {
		t.Fatal("completed redo must select the reordered target and clear pending state")
	}
}

type immediateQuerySelectionServices struct {
	contract.Services
	results []plugin.QueryResultUI
}

// StartQuery returns inline to ensure the undo target is installed before query dispatch.
func (s immediateQuerySelectionServices) StartQuery(ctx context.Context, request contract.QueryRequest, view contract.QueryView) error {
	view.ApplyQueryResponse(ctx, contract.QueryResponse{
		QueryID: request.Query.QueryId, IsFinal: true,
		Response: plugin.QueryResponseUI{Results: s.results},
	})
	return nil
}

// TestQueryUndoSelectionSynchronousResponse catches binding the target after services have already responded.
func TestQueryUndoSelectionSynchronousResponse(t *testing.T) {
	for _, test := range []struct {
		name   string
		target *queryResultSelection
		want   int
	}{
		{"restore target", &queryResultSelection{title: "target", subTitle: "detail", index: 0}, 1},
		{"no saved selection", nil, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newQuerySelectionTestApp(t)
			a.services = immediateQuerySelectionServices{results: []plugin.QueryResultUI{{Title: "other"}, {Title: "target", SubTitle: "detail"}}}
			a.querySession.applyQuerySnapshot(queryHintSnapshot{text: "restored", resultSelection: test.target})
			if a.resultList.selected != test.want || a.resultList.pendingSelection != nil || !a.querySession.queryComplete {
				t.Fatalf("inline response selected=%d pending=%+v complete=%v", a.resultList.selected, a.resultList.pendingSelection, a.querySession.queryComplete)
			}
		})
	}
}

// TestQueryUndoSelectionStreaming covers both snapshot replacement and pushed batches, including stale responses.
func TestQueryUndoSelectionStreaming(t *testing.T) {
	for _, pushResults := range []bool{false, true} {
		name := "snapshots"
		if pushResults {
			name = "pushed batches"
		}
		t.Run(name, func(t *testing.T) {
			a := newQuerySelectionTestApp(t)
			a.querySession.applyQuerySnapshot(queryHintSnapshot{text: "restored", resultSelection: &queryResultSelection{title: "target", subTitle: "detail", index: 3}})
			queryID := a.querySession.query.QueryID
			a.applyResults(queryID, []queryResult{{Title: "other"}}, nil, nil, nil, 0, false)
			if a.resultList.selected != 0 || a.resultList.pendingSelection == nil {
				t.Fatal("partial overflow must select the first result and retain the target")
			}
			a.applyResults("old", nil, nil, nil, nil, 0, true)
			if accepted, err := a.PushResults(context.Background(), plugin.PushResultsPayload{QueryId: "old"}); err != nil || accepted || a.resultList.pendingSelection == nil {
				t.Fatal("stale results must not consume the target")
			}
			if pushResults {
				payload := plugin.PushResultsPayload{QueryId: queryID, Results: []plugin.QueryResultUI{
					{Title: "other"}, {Title: "target", SubTitle: "detail", Preview: plugin.WoxPreview{PreviewType: plugin.WoxPreviewTypeText, PreviewData: "target preview"}},
				}}
				if accepted, err := a.PushResults(context.Background(), payload); err != nil || !accepted {
					t.Fatalf("push results: accepted=%v err=%v", accepted, err)
				}
			} else {
				a.applyResults(queryID, []queryResult{{Title: "other"}, {Title: "target", SubTitle: "detail", Preview: queryPreview{PreviewType: "text", PreviewData: "target preview"}}}, nil, nil, nil, 0, false)
			}
			if a.resultList.selected != 1 || a.resultList.pendingSelection == nil || a.resultList.results[a.resultList.selected].Preview.PreviewData != "target preview" {
				t.Fatal("late results must restore the selected result and its preview")
			}
			a.applyResults(queryID, append([]queryResult(nil), a.resultList.results...), nil, nil, nil, 0, true)
			if a.resultList.selected != 1 || a.resultList.pendingSelection != nil {
				t.Fatal("final results must restore the target and clear pending state")
			}
		})
	}
}

// TestQueryUndoSelectionCancellation lets query transitions and explicit navigation supersede restoration.
func TestQueryUndoSelectionCancellation(t *testing.T) {
	for _, test := range []struct {
		name   string
		act    func(*App)
		manual bool
	}{
		{"new query", func(a *App) { a.setQuery(newInputQuery("new")) }, false},
		{"reset", func(a *App) { a.resetQuery(newInputQuery("")) }, false},
		{"edit", func(a *App) { a.querySession.queryHintChanged() }, false},
		{"click selected row", func(a *App) { a.selectResult(0) }, true},
		{"arrow", func(a *App) { a.moveSelection(1) }, true},
		{"group jump", func(a *App) { a.moveSelectionByGroup(1) }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newQuerySelectionTestApp(t)
			a.querySession.applyQuerySnapshot(queryHintSnapshot{text: "restored", resultSelection: &queryResultSelection{title: "target", index: 4}})
			a.applyResults(a.querySession.query.QueryID, []queryResult{{ID: "other", Title: "other"}, {IsGroup: true}, {ID: "another", Title: "another"}}, nil, nil, nil, 0, false)
			test.act(a)
			if !test.manual && a.resultList.pendingSelection != nil || test.manual && (a.resultList.pendingSelection == nil || a.resultList.pendingSelection.querySnapshot != nil) {
				t.Fatal("explicit input retained the pending undo target")
			}
			if test.manual {
				selected := a.resultList.results[a.resultList.selected]
				a.applyResults(a.querySession.query.QueryID, []queryResult{{Title: "target"}, selected}, nil, nil, nil, 0, false)
				a.applyResults(a.querySession.query.QueryID, []queryResult{{Title: "target"}, selected}, nil, nil, nil, 0, true)
				if a.resultList.selected != 1 || a.resultList.pendingSelection != nil {
					t.Fatal("late matching results must not override explicit selection")
				}
			}
		})
	}
}

// Consecutive pushes carry complete, sorted snapshots, including any group headers.
func TestPushResultsReplacesSnapshot(t *testing.T) {
	a := newQuerySelectionTestApp(t)
	a.setQuery(newInputQuery("stream"))
	id := a.querySession.query.QueryID
	group := plugin.QueryResultUI{Id: "group", Title: "Matches", IsGroup: true}
	first := plugin.QueryResultUI{Id: "a", Title: "First"}
	second := plugin.QueryResultUI{Id: "b", Title: "Second"}
	push := func(rows ...plugin.QueryResultUI) {
		t.Helper()
		accepted, err := a.PushResults(context.Background(), plugin.PushResultsPayload{QueryId: id, Results: rows})
		if err != nil || !accepted {
			t.Fatalf("push results: accepted=%v err=%v", accepted, err)
		}
	}
	push(group, first)
	push(group, first, second)
	if len(a.resultList.results) != 3 {
		t.Fatalf("second push displayed %d rows, want one header and two results", len(a.resultList.results))
	}
	a.moveSelection(1)
	second.Title = "Updated"
	push(group, second, first)
	if len(a.resultList.results) != 3 || a.resultList.selected != 1 || a.resultList.results[1].Title != "Updated" {
		t.Fatalf("reordered snapshot has %d rows, selected index %d", len(a.resultList.results), a.resultList.selected)
	}
}
