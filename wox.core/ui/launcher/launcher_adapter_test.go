package launcher

import (
	"strings"
	"testing"

	"wox/common"
	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// A background selection should paint like a hover without changing the
// selected result, its accessible state, or its position across panel changes.
func TestActionPanelKeepsResultSelectionInactive(t *testing.T) {
	for _, layout := range []struct {
		name string
		grid *gridLayout
	}{
		{"list", nil},
		{"grid", &gridLayout{Columns: 4, ItemPadding: 4, ShowTitle: true}},
	} {
		t.Run(layout.name, func(t *testing.T) {
			palette := defaultPalette()
			palette.selectedBorderLeftWidth = 4
			palette.ResultItemHoverBackgroundColor = &woxui.Color{R: 20, G: 30, B: 120, A: 45}
			result := queryResult{
				ID: "doc", Title: "Document", SubTitle: "Projects", IconShowContainer: true,
				TitleTags: []resultTitleTag{{Text: "open", Kind: "alias"}},
				Tails:     []resultTail{{Type: "text", Text: "PDF"}},
			}
			results := []queryResult{result, {ID: "other", Title: "Other"}}
			app := bindTestApp(&App{resultList: resultController{results: results}})
			snapshot := viewSnapshot{
				results: app.resultList.results, selected: -1, hoveredResult: 0, palette: palette,
				layout: queryLayout{GridLayout: layout.grid}, densityMetrics: launcherDensityMetricsFor("normal"),
			}
			host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
				return app.buildResults(snapshot, frame.Size.Width, frame.Size.Height, frame.Scale, 0)
			})
			defer host.Dispose()
			host.AttachServices(&chatEditorHostServices{})
			bounds := make([]woxui.Rect, len(results))
			render := func() *woxui.DisplayList {
				t.Helper()
				display := &woxui.DisplayList{}
				host.Frame(display, woxui.FrameInfo{Size: woxui.Size{Width: 600, Height: 200}, PixelSize: woxui.PixelSize{Width: 900, Height: 300}, Scale: 1.5})
				nodes := make(map[string]woxui.AccessibilityNode)
				for _, node := range host.Snapshot().Tree.Nodes {
					nodes[node.AutomationID] = node
				}
				for index, item := range results {
					node, ok := nodes["launcher.result."+item.ID]
					if !ok {
						t.Fatalf("missing result %s", item.ID)
					}
					wantHover := !snapshot.actionPanel && snapshot.hoveredResult == index
					if node.Selected != (snapshot.selected == index) || node.Hovered != wantHover {
						t.Fatalf("panel open=%v result %s: selected=%v hovered=%v", snapshot.actionPanel, item.ID, node.Selected, node.Hovered)
					}
					if bounds[index].Width != 0 && node.Bounds != bounds[index] {
						t.Fatalf("result %s moved from %v to %v", item.ID, bounds[index], node.Bounds)
					}
					bounds[index] = node.Bounds
				}
				return display
			}
			hover := render()
			snapshot.selected, snapshot.hoveredResult = 0, -1
			active := render()
			if active.Compare(hover) == nil {
				t.Fatal("active selection must stand out from hover")
			}
			snapshot.hoveredResult = 1
			mixed := render()
			if mixed.Compare(active) == nil {
				t.Fatal("hovering a different result should be visible before the panel opens")
			}
			for _, purpose := range []actionPanelPurpose{actionPanelPurposeAbout, actionPanelPurposeResult, actionPanelPurposeToolbar, actionPanelPurposeWidget} {
				snapshot.actionPanel, snapshot.actionPanelPurpose = true, purpose
				if err := render().Compare(hover); err != nil {
					t.Fatalf("panel %v: only the selected result should be highlighted: %v", purpose, err)
				}
				snapshot.actionPanel = false
				if err := render().Compare(mixed); err != nil {
					t.Fatalf("panel %v: closing did not restore selection and hover: %v", purpose, err)
				}
			}
			// The panel keeps only the chosen item's WoxView underlay. An
			// unrelated hover must not pick up a second copy of that art.
			var painted []woxui.Rect
			snapshot.palette.Surfaces = &woxcomponent.ThemeSurfaceSet{InactiveResult: &woxwidget.ImageSurface{
				Underlay: func(_ *woxui.DisplayList, r woxui.Rect, _ float32) { painted = append(painted, r) },
			}}
			snapshot.actionPanel, snapshot.actionPanelPurpose = true, actionPanelPurposeResult
			render()
			if len(painted) != 1 {
				t.Fatalf("expected one muted background, got %v", painted)
			}
			x, y := painted[0].X+painted[0].Width/2, painted[0].Y+painted[0].Height/2
			if row := bounds[0]; x < row.X || x > row.X+row.Width || y < row.Y || y > row.Y+row.Height {
				t.Fatalf("inactive background %v, selected result %v", painted, bounds[0])
			}
		})
	}
}

// TestCollapsedPreviewSelection keeps text and shortcut positions stable even
// when moving between a default-hidden preview and a row without a preview.
func TestCollapsedPreviewSelection(t *testing.T) {
	palette := defaultPalette()
	density := launcherDensityMetricsFor("large")
	size := physicalImageSize(int(density.scaled(20)), 1.5)
	key, _, _ := imageAppearanceCacheKey(fromCoreImage(icons.Get(icons.ControlPreviewOpen)), &palette.selectedTail, size, size, false, nil)
	row := queryResult{
		ID: "doc", Title: strings.Repeat("2026 财务报告 ", 10), SubTitle: strings.Repeat("/documents", 10),
		TitleTags: []resultTitleTag{{Text: "ctrl+k", Kind: "hotkey", Labels: []string{"Ctrl", "K"}, Tooltip: "Shortcut"}},
		Tails:     []resultTail{{Type: "text", Text: "PDF", Tooltip: "Document type"}},
	}
	plain := row
	plain.ID = "plain"
	row.Preview = queryPreview{PreviewType: "text", PreviewData: "report", DefaultHidden: true}
	app := bindTestApp(&App{
		resultList: resultController{results: []queryResult{row, plain}},
		imageStore: imageStore{images: map[string]*woxui.Image{key: {Width: size, Height: size}}, imageLastUsed: map[string]uint64{}},
	})
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		return app.buildResults(viewSnapshot{
			results: app.resultList.results, selected: app.resultList.selected, layout: app.previews.selectedPreviewLayout(),
			palette: palette, densityMetrics: density,
		}, frame.Size.Width, frame.Size.Height, frame.Scale, 0)
	})
	defer host.Dispose()
	host.AttachServices(&chatEditorHostServices{})
	render := func(selected int) map[string]woxui.AccessibilityNode {
		app.resultList.selected = selected
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 640, Height: 180}, PixelSize: woxui.PixelSize{Width: 960, Height: 270}, Scale: 1.5})
		nodes := map[string]woxui.AccessibilityNode{}
		for _, node := range host.Snapshot().Tree.Nodes {
			nodes[node.AutomationID] = node
		}
		return nodes
	}
	idle, selected := render(1), render(0)
	if _, ok := idle["result-preview-doc"]; ok || selected["result-preview-doc"].Bounds.Width != density.scaled(28) {
		t.Fatal("only the selected document should expose the preview action")
	}
	for _, id := range []string{"result-title-doc", "result-subtitle-doc", "result-title-tag-doc-ctrl+k", "result-tail-doc-0"} {
		before, after := idle[id], selected[id]
		if before.Label == "" || before.Label != after.Label || before.Bounds != after.Bounds {
			t.Errorf("%s moved on selection: %q %+v -> %q %+v", id, before.Label, before.Bounds, after.Label, after.Bounds)
		}
	}
	if len(selected["result-title-plain"].Label) <= len(selected["result-title-doc"].Label) {
		t.Fatal("a row without a preview should use the full width")
	}
	app.resultList.results[0].Preview.DefaultHidden = false
	expanded := render(0)
	if _, ok := expanded["result-preview-doc"]; ok || expanded["result-title-doc"].Label != expanded["result-title-plain"].Label {
		t.Fatal("an open preview should release the button slot")
	}
}

func TestResultTailWidthBudget(t *testing.T) {
	app := bindTestApp(&App{})
	theme := woxcomponent.Theme{}
	// A nil window uses zero text metrics; enough chips still fill the budget
	// through their padding without requiring native font measurement.
	tails := make([]resultTail, 40)
	for i := range tails {
		tails[i] = resultTail{Type: "text", Text: "metadata"}
	}
	for _, tc := range []struct {
		width, scale, want float32
	}{
		{900, 1, 585},
		{240, 1, 145},
		{20, 1, 0},
		{900, 0.9, 586},
		{900, 1.1, 583},
	} {
		metrics := launcherDensityMetrics{scale: tc.scale}
		_, width, _ := app.resultTailViewProps(tails, tc.width, metrics, theme.ResultTailMetrics(tc.scale), 1.5)
		if width != tc.want {
			t.Fatalf("row %.0f, density %.1f: tail width %.0f, want %.0f", tc.width, tc.scale, width, tc.want)
		}
	}
	_, width, _ := app.resultTailViewProps(tails[:1], 900, launcherDensityMetrics{scale: 1}, theme.ResultTailMetrics(1), 1)
	if width != 24 {
		t.Fatalf("one small tail should shrink to its content, got width %.0f", width)
	}
}

// TestResultTailDensity keeps logical layout independent of the image's physical scale.
func TestResultTailDensity(t *testing.T) {
	app := bindTestApp(&App{})
	horizontal, vertical, radius := 6, 2, 5
	theme := woxcomponent.Theme{ResultItemTailPaddingHorizontal: &horizontal, ResultItemTailPaddingVertical: &vertical, ResultItemTailBorderRadius: &radius}
	for _, tc := range []struct{ density, height, padding, radius float32 }{
		{0.9, 16, 5, 5}, {1, 18, 6, 5}, {1.1, 20, 7, 6},
	} {
		metrics := theme.ResultTailMetrics(tc.density)
		for _, displayScale := range []float32{1, 1.5, 2} {
			items, _, height := app.resultTailViewProps([]resultTail{{Type: "text", Text: "CPU"}}, 320, launcherDensityMetrics{scale: tc.density}, metrics, displayScale)
			if len(items) != 1 || height != tc.height || items[0].Width != 2*tc.padding || metrics.Radius != tc.radius {
				t.Fatalf("density %v display %v: metrics %+v, items %+v", tc.density, displayScale, metrics, items)
			}
		}
	}
}

// TestEmptyResultsMessage keeps global search and stale generations at their existing height.
func TestEmptyResultsMessage(t *testing.T) {
	app := bindTestApp(&App{})
	q := &app.querySession
	q.query.QueryID = "new"
	q.queryContextKnown = true
	q.queryContext.PluginID = "plugin"
	app.resultList.resultsQueryID = "new"
	for _, tc := range []struct {
		complete, global, hide bool
		id, hint, want         string
	}{
		{false, false, false, "new", "", ""},
		{true, true, false, "new", "", ""},
		{true, false, true, "new", "", ""},
		{true, false, false, "old", "hint", ""},
		{true, false, false, "new", "", "i18n:ui_no_matches"},
		{true, false, false, "new", "hint", "hint"},
	} {
		q.queryComplete = tc.complete
		q.queryContext.IsGlobalQuery = tc.global
		app.show.HideResults = tc.hide
		app.resultList.resultsQueryID = tc.id
		q.queryContext.emptyState.Title = tc.hint
		if got := app.emptyResultsState().Title; got != tc.want {
			t.Errorf("%+v: message=%q", tc, got)
		}
	}
	app.resultList.results = []queryResult{{ID: "one"}}
	if app.emptyResultsState().Title != "" {
		t.Fatal("feedback should disappear on first result")
	}
}

// A tray popup without a query box must have visible content even before the first batch.
func TestTrayQueryFeedback(t *testing.T) {
	app := newSendQueryTestApp(&sendQueryRecorderServices{}, newInputQuery("fixture"), showAppParams{
		ShowSource: string(common.ShowSourceTrayQuery), HideQueryBox: true, HideToolbar: true,
	})
	id := app.querySession.query.QueryID
	density := launcherDensityMetricsFor("normal")
	rowHeight := int(density.resultRowHeight(defaultPalette()))
	check := func(title, subtitle string, height int) {
		t.Helper()
		state := app.emptyResultsState()
		if state.Title != title || state.SubTitle != subtitle || state.Loading != (title == "i18n:ui_query_loading") {
			t.Fatalf("feedback = %+v, want %q / %q", state, title, subtitle)
		}
		if got := app.emptyResultsHeight(density, rowHeight); got != height {
			t.Fatalf("feedback height = %d, want %d", got, height)
		}
	}
	check("i18n:ui_query_loading", "", rowHeight)
	app.applyResults("stale", nil, nil, nil, nil, 0, true)
	check("i18n:ui_query_loading", "", rowHeight)
	app.applyResults(id, nil, nil, nil, nil, 0, false)
	check("i18n:ui_query_loading", "", rowHeight)
	app.applyResults(id, nil, nil, nil, nil, 0, true)
	check("i18n:ui_no_matches", "", rowHeight)
	ctx := &queryContext{PluginID: "fixture", emptyState: launcherview.LauncherEmptyState{Title: "No items", SubTitle: "Add an item to begin"}}
	app.applyResults(id, nil, nil, nil, ctx, 0, true)
	check("No items", "Add an item to begin", 72)
	app.show.HideResults = true
	check("", "", 0)
	app.show.HideResults = false
	app.show.ShowSource = string(common.ShowSourceQueryHotkey)
	check("", "", 0)
	app.show.ShowSource = string(common.ShowSourceTrayQuery)
	app.applyResults(id, []queryResult{{ID: "first"}}, nil, nil, nil, 0, false)
	check("", "", 0)
}

// TestQueryFeedback distinguishes delayed loading from a settled empty query without adding a result.
func TestQueryFeedback(t *testing.T) {
	app := bindTestApp(&App{})
	app.language.translations = map[string]string{"ui_no_matches": "No matches", "ui_query_searching": "Searching…", "ui_query_loading": "Loading…"}
	snapshot := viewSnapshot{selected: -1, palette: defaultPalette(), densityMetrics: launcherDensityMetricsFor("large")}
	height := float32(120)
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return app.buildContent(snapshot, 440, height, 1.5, 0) })
	defer host.Dispose()
	host.AttachServices(&chatEditorHostServices{})
	assertMessage := func(want string) {
		t.Helper()
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 440, Height: height}, Scale: 1.5})
		got := ""
		for _, n := range host.Snapshot().Tree.Nodes {
			if n.AutomationID == "launcher.results.message" {
				got = n.Label
			}
			if strings.HasPrefix(n.AutomationID, "launcher.result.") || n.Selected {
				t.Fatalf("selectable feedback: %+v", n)
			}
		}
		if got != want {
			t.Fatalf("message=%q, want %q", got, want)
		}
	}
	assertMessage("")
	snapshot.queryLoading = true
	assertMessage("Searching…")
	height = 20
	assertMessage("")
	height = 52
	snapshot.queryLoading = false
	snapshot.queryComplete = true
	snapshot.emptyState.Title = "i18n:ui_no_matches"
	assertMessage("No matches")
	snapshot.emptyState = launcherview.LauncherEmptyState{Title: "No captures", SubTitle: "Type screenshot new to begin"}
	height = snapshot.densityMetrics.scaled(snapshot.emptyState.Height())
	assertMessage("No captures")
	if height != 86 {
		t.Fatalf("large density height = %v", height)
	}
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID == "launcher.results.message" && node.Description != snapshot.emptyState.SubTitle {
			t.Fatalf("missing secondary description: %+v", node)
		}
	}
	snapshot.emptyState.SubTitle = ""
	if snapshot.emptyState.Height() != 44 {
		t.Fatal("a title alone should return to compact feedback")
	}

	// The delayed header spinner must not replace the tray's first-frame message.
	app.show = showAppParams{ShowSource: string(common.ShowSourceTrayQuery), HideQueryBox: true}
	snapshot.show = app.show
	snapshot.emptyState = app.emptyResultsState()
	snapshot.queryComplete = false
	assertMessage("Loading…")
	snapshot.queryLoading = true
	assertMessage("Loading…")
}

// TestPluginInstallFeedback only changes the pending plugin's label and prevents duplicate actions.
func TestPluginInstallFeedback(t *testing.T) {
	app := bindTestApp(&App{})
	app.language.translations = map[string]string{"ui_plugin_install": "Install", "ui_plugin_installing": "Installing…"}
	for _, tc := range []struct {
		operation, label string
		enabled          bool
	}{
		{"", "Install", true}, {"install:a", "Installing…", false}, {"install:b", "Install", false},
	} {
		snapshot := settingsSnapshot{plugins: pluginSettingsSnapshot{PluginOperation: tc.operation}}
		actions := app.pluginSettings.pluginManagementActions(snapshot, pluginSettingsPlugin{ID: "a"})
		if len(actions) != 1 || actions[0].Label != tc.label || actions[0].Enabled != tc.enabled {
			t.Fatalf("%s: %+v", tc.operation, actions)
		}
	}
}

// A bottom-anchored form must replace the action panel cutout with its actual
// window bounds, including after a resize, and release it on close.
func TestFormPreviewOcclusionFollowsLayout(t *testing.T) {
	app := newQuerySelectionTestApp(t)
	app.host = woxwidget.NewHost(app.buildLauncher)
	app.host.AttachServices(&chatEditorHostServices{})
	defer app.host.Dispose()
	// Keep the deferred native call off the test goroutine. Inspect the requested bounds.
	app.nativeFile.runOnUI = func(string, func()) error { return nil }
	defer app.nativeFile.stopNativeFilePreviewTimers()
	app.nativeFile.nativeFilePreviewOcclusion = woxui.Rect{Width: 200, Height: 300}
	app.forms.form = &formState{formFieldsState: newFormFieldsState(nil, nil, true)}
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 800, Height: 500}, PixelSize: woxui.PixelSize{Width: 1600, Height: 1000}, Scale: 2}
	for _, height := range []float32{500, 600} {
		frame.Size.Height = height
		frame.PixelSize.Height = int(height * frame.Scale)
		app.host.Frame(&woxui.DisplayList{}, frame)
		bounds, ok := app.host.BoundsForKey("launcher-form-section")
		if !ok || bounds.Y <= 0 || bounds.Height <= 0 || bounds.Height >= 200 || bounds != app.nativeFile.nativeFilePreviewOcclusion {
			t.Fatalf("form bounds %+v, requested occlusion %+v", bounds, app.nativeFile.nativeFilePreviewOcclusion)
		}
	}
	app.forms.form = nil
	app.host.Frame(&woxui.DisplayList{}, frame)
	if got := app.nativeFile.nativeFilePreviewOcclusion; got != (woxui.Rect{}) {
		t.Fatalf("closed form still occludes %+v", got)
	}
}
