package launcher

import (
	"strings"
	"testing"

	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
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
			app := bindTestApp(&App{resultList: resultController{results: []queryResult{result}}})
			snapshot := viewSnapshot{
				results: app.resultList.results, selected: -1, hoveredResult: 0, palette: palette,
				layout: queryLayout{GridLayout: layout.grid}, densityMetrics: launcherDensityMetricsFor("normal"),
			}
			host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
				return app.buildResults(snapshot, frame.Size.Width, frame.Size.Height, frame.Scale, 0)
			})
			defer host.Dispose()
			host.AttachServices(&chatEditorHostServices{})
			var bounds woxui.Rect
			render := func() *woxui.DisplayList {
				t.Helper()
				display := &woxui.DisplayList{}
				host.Frame(display, woxui.FrameInfo{Size: woxui.Size{Width: 600, Height: 200}, PixelSize: woxui.PixelSize{Width: 900, Height: 300}, Scale: 1.5})
				for _, node := range host.Snapshot().Tree.Nodes {
					if node.AutomationID != "launcher.result.doc" {
						continue
					}
					if node.Selected != (snapshot.selected == 0) || node.Hovered != (snapshot.hoveredResult == 0) {
						t.Fatalf("selection or hover changed with panel visibility: selected=%v hovered=%v", node.Selected, node.Hovered)
					}
					if bounds.Width != 0 && node.Bounds != bounds {
						t.Fatalf("result moved from %v to %v", bounds, node.Bounds)
					}
					bounds = node.Bounds
					return display
				}
				t.Fatal("missing result")
				return nil
			}
			hover := render()
			snapshot.selected, snapshot.hoveredResult = 0, -1
			active := render()
			if active.Compare(hover) == nil {
				t.Fatal("active selection must stand out from hover")
			}
			for _, purpose := range []actionPanelPurpose{actionPanelPurposeAbout, actionPanelPurposeResult} {
				snapshot.actionPanel, snapshot.actionPanelPurpose = true, purpose
				if err := render().Compare(hover); err != nil {
					t.Fatalf("panel %v: background selection differs from hover: %v", purpose, err)
				}
				snapshot.actionPanel = false
				if err := render().Compare(active); err != nil {
					t.Fatalf("panel %v: closing did not restore selection: %v", purpose, err)
				}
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
