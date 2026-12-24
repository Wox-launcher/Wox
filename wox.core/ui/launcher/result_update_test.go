package launcher

import (
	"context"
	"strings"
	"testing"

	"wox/plugin"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

// A fitting list label keeps the full accessible path without creating a hover target.
func TestListSubtitlePreservesFullPath(t *testing.T) {
	const path = "/tmp/report.pdf"
	app := bindTestApp(&App{})
	result := plugin.QueryResult{Id: "file", Title: "report.pdf", SubTitle: path, ListSubTitle: "/tmp/"}
	app.resultList.publishRows("query", []queryResult{fromCoreQueryResult(result.ToUI())})
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return app.buildResults(viewSnapshot{results: app.resultList.results, selected: -1}, 700, 80, 1, 0)
	})
	defer host.Dispose()
	host.AttachServices(formTableHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 700, Height: 80}, Scale: 1})
	found := false
	for _, node := range host.Snapshot().Tree.Nodes {
		switch node.AutomationID {
		case "result-subtitle-file":
			t.Fatal("a fitting parent directory should not have a tooltip")
		case "launcher.result.file":
			found = true
			if node.Description != path {
				t.Fatalf("accessible path = %q, want %q", node.Description, path)
			}
		}
	}
	if !found {
		t.Fatal("missing file result")
	}
	title := "Renamed"
	changes := app.resultList.applyUpdate(0, plugin.UpdatableResult{Title: &title}, nil)
	if !changes.subtitle || app.resultList.results[0].listSubTitle != "" || app.resultList.results[0].SubTitle != path {
		t.Fatal("title update did not restore the full subtitle")
	}
}

func TestUpdateResultRejectsObsoleteQueryScope(t *testing.T) {
	cases := []struct {
		name       string
		sessionID  string
		queryID    string
		retained   bool
		transition bool
		want       bool
	}{
		{name: "current", sessionID: "session", queryID: "current", want: true},
		{name: "old query", sessionID: "session", queryID: "old"},
		{name: "other window", sessionID: "other", queryID: "current"},
		{name: "retained results", sessionID: "session", queryID: "current", retained: true},
		{name: "transition during dispatch", sessionID: "session", queryID: "current", transition: true},
		{name: "legacy unscoped", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := bindTestApp(&App{
				sessionID:    "session",
				querySession: queryController{query: plainQuery{QueryID: "current"}},
				resultList: resultController{
					resultsQueryID: "current",
					results:        []queryResult{{ID: "row", Title: "before"}},
					selected:       -1,
				},
			})
			if tc.retained {
				app.resultList.resultsQueryID = "old"
			}
			if tc.transition {
				app.uiCall = func(fn func()) error {
					app.querySession.query.QueryID = "next"
					fn()
					return nil
				}
			}
			ctx := util.WithQueryIdContext(util.WithSessionContext(context.Background(), tc.sessionID), tc.queryID)
			title := "after"
			updated, err := app.UpdateResult(ctx, plugin.UpdatableResult{Id: "row", Title: &title})
			if err != nil || updated != tc.want {
				t.Fatalf("update = %v, err = %v, want %v", updated, err, tc.want)
			}
			if tc.want && app.resultList.results[0].Title != title {
				t.Fatal("current query's update was not applied")
			}
			if !tc.want && app.resultList.results[0].Title != "before" {
				t.Fatal("obsolete update overwrote the visible row")
			}
		})
	}
}

func TestScriptUpdateRejectsMissingCurrentDocument(t *testing.T) {
	for _, selected := range []int{-1, 0, 1} {
		app := bindTestApp(&App{
			sessionID:    "session",
			querySession: queryController{query: plainQuery{QueryID: "query"}},
			resultList: resultController{
				resultsQueryID: "query",
				results:        []queryResult{{ID: "row", Title: "before"}, {ID: "other"}},
				selected:       selected,
			},
		})
		ctx := util.WithQueryIdContext(util.WithSessionContext(context.Background(), "session"), "query")
		command := plugin.WoxPreview{PreviewType: plugin.WoxPreviewTypeWebView, PreviewData: `{"updateMode":"script","script":"tick()"}`}
		title := "after"
		accepted, err := app.UpdateResult(ctx, plugin.UpdatableResult{Id: "row", Title: &title, Preview: &command})
		if err != nil || accepted || app.resultList.results[0].Title != "before" {
			t.Fatal("script without current document was applied")
		}
	}
}
func TestQueryPreviewRejectsScriptInstructions(t *testing.T) {
	for _, data := range []string{`{"updateMode":"script","script":"tick()"}`, `{"html":"<p>hi</p>","updateMode":"script","script":"tick()"}`, `{"html":"<p>hi</p>","script":""}`} {
		if _, err := decodeWebViewPreview(data); err == nil {
			t.Fatal("query accepted script instruction")
		}
	}
}

// A tag-only patch must schedule a frame for the mounted row and update its
// accessible description without waiting for an unrelated user interaction.
func TestUpdateResultTitleTagsInvalidateMountedRow(t *testing.T) {
	app := newQuerySelectionTestApp(t)
	t.Cleanup(app.unsubscribeAll)
	app.visible = true
	app.resultList.publishRows(app.querySession.query.QueryID, []queryResult{{ID: "live", Title: "first"}})
	surface := &actionDamageServices{}
	app.host = woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return app.buildResults(app.snapshot(), 700, 80, 1, 0)
	})
	app.host.AttachServices(surface)
	t.Cleanup(app.host.Dispose)
	frame := func() string {
		t.Helper()
		app.host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 700, Height: 80}, Scale: 1})
		surface.full, surface.damage = false, woxui.Rect{}
		for _, node := range app.host.Snapshot().Tree.Nodes {
			if node.AutomationID == "launcher.result.live" {
				return node.Description
			}
		}
		t.Fatal("result row is not mounted")
		return ""
	}
	if strings.Contains(frame(), "changed") {
		t.Fatal("unexpected initial label")
	}
	tags := []plugin.QueryResultTitleTag{{Text: "changed", Kind: "snapshot"}}
	update := plugin.UpdatableResult{Id: "live", TitleTags: &tags}
	if ok, err := app.UpdateResult(t.Context(), update); !ok || err != nil || surface.full || surface.damage.Width <= 0 || surface.damage.Height <= 0 {
		t.Fatalf("tag update did not invalidate the mounted row: ok=%v err=%v full=%v damage=%v", ok, err, surface.full, surface.damage)
	}
	if got := frame(); !strings.Contains(got, "changed") {
		t.Fatalf("stale accessible description %q", got)
	}
	if ok, err := app.UpdateResult(t.Context(), update); !ok || err != nil || surface.full || surface.damage != (woxui.Rect{}) {
		t.Fatalf("unchanged patch: ok=%v err=%v full=%v damage=%v", ok, err, surface.full, surface.damage)
	}
}
