package launcher

import (
	"testing"
	"wox/common"
	"wox/plugin"
	"wox/plugin/system/shell/interactive"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestQueryFullPreviewLayout applies content and layout together, even before query completion.
func TestQueryFullPreviewLayout(t *testing.T) {
	for _, kind := range []string{"webview", "text", "markdown", "woxview"} {
		t.Run(kind, func(t *testing.T) {
			app := New(false, nil)
			app.uiCall = nil
			app.visible = true
			app.querySession.query = newInputQuery("g wox")
			defer app.cancel()
			data := "Preview content"
			if kind == "webview" {
				data = `{"url":"https://example.com/?q=wox","cacheDisabled":true}`
			}
			if kind == "woxview" {
				data = `{"version":1,"root":{"type":"line-chart","props":{"values":[1,2]}}}`
			}
			result := queryResult{ID: "search", Preview: queryPreview{PreviewType: kind, PreviewData: data}}
			ratio := 0.0
			layout := queryLayout{ResultPreviewWidthRatio: &ratio}
			for _, complete := range []bool{false, true} {
				app.applyResults(app.querySession.query.QueryID, []queryResult{result}, &layout, nil, nil, 0, complete)
				_, preview, visible := app.previews.selectedPreviewForLifecycle()
				if !visible || preview.PreviewData != data || launcherPreviewRatio(app.previews.selectedPreviewLayout(), false) != 0 {
					t.Fatalf("complete=%v: response exposed the result list instead of the preview", complete)
				}
				if app.webView.webViewFullscreen || app.webView.webViewWantKeyboardFocus || !app.queryCanFocus() {
					t.Fatal("query layout must not execute the manual WebView action or take query focus")
				}
			}
			app.applyResults(app.querySession.query.QueryID, []queryResult{{ID: "plain"}}, &queryLayout{}, nil, nil, 0, true)
			if launcherPreviewRatio(app.previews.selectedPreviewLayout(), false) == 0 {
				t.Fatal("ordinary response retained the old full-preview layout")
			}
		})
	}
}

// TestQueryFullPreviewPanelFocus preserves pending page focus across partial/final delivery and Show.
func TestQueryFullPreviewPanelFocus(t *testing.T) {
	app := New(false, nil)
	app.uiCall = nil
	app.visible = true
	app.show = showAppParams{HideQueryBox: true, HideToolbar: true, ShowPreviewTitleBar: true}
	app.querySession.query = newInputQuery("g wox")
	defer app.cancel()
	ratio := 0.0
	layout := queryLayout{ResultPreviewWidthRatio: &ratio}
	result := queryResult{ID: "search", Preview: queryPreview{PreviewType: "webview", PreviewData: `{"url":"https://example.com"}`}}
	for _, complete := range []bool{false, true} {
		app.applyResults(app.querySession.query.QueryID, []queryResult{result}, &layout, nil, nil, 0, complete)
		if !app.webView.webViewWantKeyboardFocus {
			t.Fatalf("complete=%v: preview-only window lost pending page focus", complete)
		}
	}
	if app.restoreQueryFocusAfterShow() || !app.webView.webViewWantKeyboardFocus {
		t.Fatal("Show canceled the pending page focus")
	}
}

// TestQueryFullPreviewSiteFocus distinguishes a fixed site from a search with input slots.
func TestQueryFullPreviewSiteFocus(t *testing.T) {
	app := New(false, nil)
	app.uiCall = nil
	app.visible = true
	app.querySession.query = newInputQuery("example ")
	defer app.cancel()
	ratio := 0.0
	layout := queryLayout{ResultPreviewWidthRatio: &ratio}
	result := queryResult{ID: "page", Preview: queryPreview{PreviewType: "webview", PreviewData: `{"url":"https://example.com"}`}}
	app.applyResults(app.querySession.query.QueryID, []queryResult{result}, &layout, nil, &queryContext{PluginID: common.WebSearchPluginID}, 0, true)
	if !app.webView.webViewWantKeyboardFocus {
		t.Fatal("fixed sites must focus their page")
	}
	app.webView.webViewWantKeyboardFocus = false
	app.querySession.query.QueryHint = &common.QueryHint{Elements: []common.QueryElement{{Kind: common.QueryElementArgument, Value: "wox"}}}
	result.Preview.PreviewData = `{"url":"https://example.com/?q=wox"}`
	app.applyResults(app.querySession.query.QueryID, []queryResult{result}, &layout, nil, nil, 0, true)
	if app.webView.webViewWantKeyboardFocus {
		t.Fatal("parameterized searches must keep query focus")
	}
}

// TestQueryPreviewReplacesManualContent prevents a reused result ID from restoring an obsolete page.
func TestQueryPreviewReplacesManualContent(t *testing.T) {
	app := New(false, nil)
	app.uiCall = nil
	app.visible = true
	app.querySession.query = newInputQuery("g wox")
	defer app.cancel()
	app.resultList.publishRows(app.querySession.query.QueryID, []queryResult{{ID: "search"}})
	app.webView.enterWebViewPreviewMode(0, map[string]string{webViewPreviewURLContextKey: "https://example.com/old"})
	ratio := 0.0
	layout := queryLayout{ResultPreviewWidthRatio: &ratio}
	result := queryResult{ID: "search", Preview: queryPreview{PreviewType: "webview", PreviewData: `{"url":"https://example.com/new"}`}}
	app.applyResults(app.querySession.query.QueryID, []queryResult{result}, &layout, nil, nil, 0, false)
	if app.resultList.results[0].Preview.PreviewData != result.Preview.PreviewData || app.webView.webViewFullscreen {
		t.Fatal("restoring the manual preview overwrote the incoming response")
	}
}

// TestHideResultsOverridesPluginLayout for every combination of the other display options.
func TestHideResultsOverridesPluginLayout(t *testing.T) {
	app := New(false, nil)
	defer app.cancel()
	app.resultList.selected = 0
	app.resultList.results = []queryResult{{Preview: queryPreview{PreviewType: "file", PreviewData: "main.go", DefaultHidden: true}}}
	for _, hideQuery := range []bool{false, true} {
		for _, hideToolbar := range []bool{false, true} {
			for _, grid := range []bool{false, true} {
				ratio := 0.4
				app.show = showAppParams{HideResults: true, HideQueryBox: hideQuery, HideToolbar: hideToolbar, ShowPreviewTitleBar: hideQuery && hideToolbar}
				app.resultList.layout = queryLayout{ResultPreviewWidthRatio: &ratio}
				if grid {
					app.resultList.layout.GridLayout = &gridLayout{Columns: 4}
				}
				layout := app.previews.selectedPreviewLayout()
				if launcherPreviewRatio(layout, false) != 0 || layout.GridLayout != nil || !launcherPreviewVisible(layout, app.resultList.results[0].Preview) {
					t.Fatalf("query hidden %t toolbar hidden %t grid %t: layout = %#v", hideQuery, hideToolbar, grid, layout)
				}
				if *app.resultList.layout.ResultPreviewWidthRatio != ratio || (app.resultList.layout.GridLayout != nil) != grid {
					t.Fatal("HideResults modified the plugin layout")
				}
				snapshot := viewSnapshot{show: app.show, results: app.resultList.results, selected: 0, layout: layout}
				if launcherPreviewTitleBarVisible(snapshot) != (hideQuery && hideToolbar) {
					t.Fatalf("unexpected title bar visibility for query %t toolbar %t", hideQuery, hideToolbar)
				}
			}
		}
	}
	app.show = showAppParams{HideQueryBox: true, HideToolbar: true, ShowPreviewTitleBar: true}
	ratio := 0.4
	app.resultList.layout = queryLayout{ResultPreviewWidthRatio: &ratio}
	app.resultList.results[0].Preview.DefaultHidden = false
	if launcherPreviewRatio(app.previews.selectedPreviewLayout(), false) != 0.4 {
		t.Fatal("old settings without HideResults must retain the split layout")
	}
}

func TestHideResultsDoesNotShowListWithoutPreview(t *testing.T) {
	app := New(false, nil)
	defer app.cancel()
	result := queryResult{ID: "plain"}
	snapshot := viewSnapshot{show: showAppParams{HideResults: true}, results: []queryResult{result}, selected: 0, layout: queryLayout{}}
	view := app.buildContent(snapshot, 400, 300, 1, 0).(woxwidget.Semantics)
	blank, ok := view.Child.(woxwidget.Container)
	if !ok || blank.Child != nil || blank.Width != 400 || blank.Height != 300 {
		t.Fatalf("hidden results should render an empty content area, got %#v", view.Child)
	}
}

// TestHidePreviewTagsOmitsTagStripAcrossPreviewPaths checks both deferred and eager preview builders.
func TestHidePreviewTagsOmitsTagStripAcrossPreviewPaths(t *testing.T) {
	app := New(false, nil)
	defer app.cancel()

	cases := []struct {
		name    string
		preview queryPreview
	}{
		{
			name:    "text",
			preview: queryPreview{PreviewType: "text", PreviewData: "hello", PreviewTags: []previewTag{{Label: "5 chars", Tooltip: "Length"}}},
		},
		{
			name:    "ai_stream",
			preview: queryPreview{PreviewType: "ai_stream", PreviewData: `{"content":"answer","statusLabel":"Streaming"}`, PreviewTags: []previewTag{{Label: "GPT"}}},
		},
		{
			name:    "markdown",
			preview: queryPreview{PreviewType: "markdown", PreviewData: "# Title", PreviewTags: []previewTag{{Label: "Markdown"}}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := queryResult{QueryID: "q1", ID: "r1", Preview: tc.preview}
			baseShow := showAppParams{HideQueryBox: true, HideToolbar: true, HideResults: true, ShowPreviewTitleBar: true}
			shown := app.buildPreviewSection(result, viewSnapshot{palette: defaultPalette(), show: baseShow}, 500, 300, 1)
			hiddenShow := baseShow
			hiddenShow.HidePreviewTags = true
			hidden := app.buildPreviewSection(result, viewSnapshot{palette: defaultPalette(), show: hiddenShow}, 500, 300, 1)
			if tc.preview.PreviewType != "markdown" {
				shownSection := shown.(woxwidget.Boundary[previewSectionProps])
				hiddenSection := hidden.(woxwidget.Boundary[previewSectionProps])
				if shownSection.Props.Equal(hiddenSection.Props) {
					t.Fatal("preview boundary props must differ when HidePreviewTags changes")
				}
				shown = buildPreviewSectionChild(shownSection.Props)
				hidden = buildPreviewSectionChild(hiddenSection.Props)
			}

			shownStack := shown.(woxwidget.Container).Child.(woxwidget.Stack)
			if len(shownStack.Children) != 2 {
				t.Fatalf("default preview should include tag strip, got %d stack children", len(shownStack.Children))
			}

			hiddenStack := hidden.(woxwidget.Container).Child.(woxwidget.Stack)
			if len(hiddenStack.Children) != 1 {
				t.Fatalf("HidePreviewTags preview should omit tag strip, got %d stack children", len(hiddenStack.Children))
			}
		})
	}
}

// TestShellPreviewInPreviewQueryWindowHidesToolbarAndDismissesOnEscape covers preview-only shell chrome and Escape dismissal.
func TestShellPreviewInPreviewQueryWindowHidesToolbarAndDismissesOnEscape(t *testing.T) {
	app := New(false, nil)
	defer app.cancel()
	app.language.translations = map[string]string{"plugin_shell_find_no_matches": "No matches"}

	result := queryResult{
		QueryID: "q1",
		ID:      "shell-1",
		Preview: queryPreview{
			PreviewType: plugin.WoxPreviewTypeShell,
			PreviewData: `{"mode":"interactive","sessionId":"s1"}`,
		},
	}
	liveFrame := &interactive.Frame{Size: interactive.Size{Columns: 60, Rows: 20}, FullText: "$ "}
	app.show = showAppParams{HideQueryBox: true, HideToolbar: true, HideResults: true, ShowPreviewTitleBar: true}
	app.resultList.results = []queryResult{result}
	app.resultList.selected = 0
	app.shellPreview = shellPreviewState{
		queryID:    result.QueryID,
		resultID:   result.ID,
		sessionKey: "s1",
		options:    interactive.Options{Mode: interactive.PreviewModeInteractive, SessionID: "s1"},
		run:        &shellPreviewRun{frame: liveFrame},
	}

	fullBleedView := app.buildShellPreview(result, defaultPalette().componentTheme(), 500, 320, 1, true).(woxwidget.Stack)
	if len(fullBleedView.Children) != 1 {
		t.Fatalf("running preview-only shell should hide footer row, got %d stack children", len(fullBleedView.Children))
	}

	normalView := app.buildShellPreview(result, defaultPalette().componentTheme(), 500, 320, 1, false).(woxwidget.Stack)
	if len(normalView.Children) != 2 {
		t.Fatalf("regular launcher shell should keep footer row, got %d stack children", len(normalView.Children))
	}

	app.shellPreview.searchOpen = true
	searchView := app.buildShellPreview(result, defaultPalette().componentTheme(), 500, 320, 1, true).(woxwidget.Stack)
	if len(searchView.Children) != 2 {
		t.Fatalf("preview-only shell with Find open should show search bar, got %d stack children", len(searchView.Children))
	}
	footer := searchView.Children[1]
	if bar, ok := footer.Child.(woxwidget.Container); !ok || !footer.AnchorBottom || bar.Height != 36 {
		t.Fatalf("preview-only Find should occupy one bottom row, got %T with height %v", footer.Child, bar.Height)
	}
	app.shellPreview.searchOpen = false

	app.toggleShellFullscreen()
	if app.shellPreview.fullscreen {
		t.Fatal("toggleShellFullscreen must be a no-op inside a preview-only window")
	}

	// Plain Escape inside a live preview-only shell should dismiss the preview window directly.
	app.shellPreview.focusPending = true
	if !app.onShellPreviewKey(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true}) {
		t.Fatal("onShellPreviewKey should handle Escape in a preview-only window")
	}
	if !app.shellPreview.focusPending {
		t.Fatal("preview-only Escape should close the preview window instead of calling returnShellFocus")
	}

	// Interactive shell in a preview-only window should request automatic focus on attach,
	// whereas split-view (HideResults=false) or normal launcher windows must not.
	if !app.shouldAutoFocusShellPreview(interactive.Options{Mode: interactive.PreviewModeInteractive}) {
		t.Fatal("interactive shell in preview-only window should auto-focus")
	}
	app.show.HideResults = false
	if app.shouldAutoFocusShellPreview(interactive.Options{Mode: interactive.PreviewModeInteractive}) {
		t.Fatal("interactive shell with visible result list must not auto-focus")
	}
	app.show.HideQueryBox = false
	if app.shouldAutoFocusShellPreview(interactive.Options{Mode: interactive.PreviewModeInteractive}) {
		t.Fatal("interactive shell in normal launcher with query box must not auto-focus")
	}
}
