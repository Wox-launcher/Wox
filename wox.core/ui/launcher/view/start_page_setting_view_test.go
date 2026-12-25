package view

import (
	"strings"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func testStartPageTheme(scale float32) woxcomponent.ControlTheme {
	return woxcomponent.ControlTheme{
		Dark:                true,
		Background:          woxui.Color{R: 22, G: 22, B: 26, A: 191},
		Surface:             woxui.Color{R: 22, G: 22, B: 26, A: 88},
		Text:                woxui.Color{R: 245, G: 245, B: 247, A: 255},
		TextSecondary:       woxui.Color{R: 168, G: 168, B: 179, A: 255},
		InputBackground:     woxui.Color{R: 255, G: 255, B: 255, A: 10},
		SelectionBackground: woxui.Color{R: 255, G: 255, B: 255, A: 32},
		SelectionText:       woxui.Color{R: 255, G: 255, B: 255, A: 255},
		Accent:              woxui.Color{R: 245, G: 245, B: 247, A: 255},
		AccentText:          woxui.Color{R: 22, G: 22, B: 26, A: 255},
		Focus:               woxui.Color{R: 245, G: 245, B: 247, A: 255},
		Border:              woxui.Color{R: 255, G: 255, B: 255, A: 40},
		DensityScale:        scale,
	}
}

func testStartPageOptions(selected string) []StartPageSettingOption {
	return []StartPageSettingOption{
		{
			ID:          StartPageOptionID("blank"),
			Value:       "blank",
			Label:       "Blank Page",
			Description: "Show nothing when the query is empty",
			Preview:     StartPagePreviewBlank,
			Selected:    selected == "blank",
		},
		{
			ID:          StartPageOptionID("homepage"),
			Value:       "homepage",
			Label:       "Homepage",
			Description: "Show your chosen widgets and results when the query is empty",
			Preview:     StartPagePreviewHomepage,
			Selected:    selected == "homepage",
		},
	}
}

func TestStartPageSettingRowRendersEqualHeightCardsAndDistinctSchematics(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.2} {
		for _, width := range []float32{480, 800} {
			options := testStartPageOptions("homepage")
			options[1].Description = strings.Repeat("Show widgets and frequent results when the query is empty. ", 3)
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
				return StartPageSettingRow(StartPageSettingRowProps{
					ID:          "StartPage",
					Title:       "Start Page",
					Description: "Controls what to display when the query box is empty",
					Width:       width,
					Theme:       testStartPageTheme(scale),
					Options:     options,
				})
			})
			host.AttachServices(actionSearchHostServices{})
			dl := &woxui.DisplayList{}
			host.Frame(dl, woxui.FrameInfo{
				Size:      woxui.Size{Width: width, Height: 600},
				PixelSize: woxui.PixelSize{Width: int(width), Height: 600},
				Scale:     1,
			})
			blankBounds, blankOK := host.BoundsForKey(StartPageOptionKey("blank"))
			homeBounds, homeOK := host.BoundsForKey(StartPageOptionKey("homepage"))
			if !blankOK || !homeOK {
				t.Fatalf("scale=%v width=%v: missing card bounds blank=%v home=%v", scale, width, blankOK, homeOK)
			}
			if blankBounds.Height != homeBounds.Height {
				t.Fatalf("scale=%v width=%v: card heights differ blank=%.1f home=%.1f", scale, width, blankBounds.Height, homeBounds.Height)
			}
			if homeBounds.X+homeBounds.Width > width {
				t.Fatalf("scale=%v width=%v: right card overflows row right=%.1f", scale, width, homeBounds.X+homeBounds.Width)
			}
			snapshot := host.Snapshot()
			group, ok := findStartPageAutomationNode(snapshot, "setting-choice-StartPage")
			if !ok || group.Value != "Homepage" {
				t.Fatalf("scale=%v width=%v: group semantics = (%v, %+v), want Value=Homepage", scale, width, ok, group)
			}
			blankNode, _ := findStartPageAutomationNode(snapshot, StartPageOptionID("blank"))
			homeNode, _ := findStartPageAutomationNode(snapshot, StartPageOptionID("homepage"))
			if blankNode.Selected || !homeNode.Selected {
				t.Fatalf("scale=%v width=%v: selection semantics blank=%v home=%v, want false/true", scale, width, blankNode.Selected, homeNode.Selected)
			}
			host.Dispose()
		}
	}

	blankDL := &woxui.DisplayList{}
	homeDL := &woxui.DisplayList{}
	bounds := woxui.Rect{X: 0, Y: 0, Width: 260, Height: 84}
	theme := testStartPageTheme(1)
	paintStartPageSchematic(blankDL, bounds, StartPagePreviewBlank, true, theme)
	paintStartPageSchematic(homeDL, bounds, StartPagePreviewHomepage, true, theme)
	// The schematic should leave the card surface visible around the launcher.
	renderer, err := woxui.NewSoftwareRenderer(int(bounds.Width), int(bounds.Height))
	if err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(homeDL); err != nil {
		t.Fatal(err)
	}
	pixels := renderer.RGBA()
	if pixels.RGBAAt(12, 42).A != 0 || pixels.RGBAAt(130, 42).A == 0 {
		t.Fatal("expected a centered launcher without a second background or frame")
	}
	if blankDL.CommandCount() == 0 || homeDL.CommandCount() <= blankDL.CommandCount() {
		t.Fatalf("schematic draw commands: blank=%d homepage=%d, want homepage to draw widgets and results beyond blank query box", blankDL.CommandCount(), homeDL.CommandCount())
	}
}

func TestStartPageSettingRowSupportsKeyboardNavigationAndDisabledState(t *testing.T) {
	selected := ""
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return StartPageSettingRow(StartPageSettingRowProps{
			ID:      "StartPage",
			Title:   "Start Page",
			Width:   720,
			Theme:   testStartPageTheme(1),
			Options: testStartPageOptions("blank"),
			OnSelect: func(value string) {
				selected = value
			},
		})
	})
	host.AttachServices(actionSearchHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 720, Height: 400}, PixelSize: woxui.PixelSize{Width: 720, Height: 400}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	if !host.RequestFocus(StartPageOptionKey("blank")) {
		t.Fatal("failed to focus Blank Page card")
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.KeyArrowRight, Down: true}) {
		t.Fatal("ArrowRight should move focus to Homepage card")
	}
	if !host.HasFocus(StartPageOptionKey("homepage")) {
		t.Fatal("Homepage card did not receive focus after ArrowRight")
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) {
		t.Fatal("Enter should activate focused Homepage card")
	}
	if selected != "homepage" {
		t.Fatalf("selected = %q, want homepage", selected)
	}
	host.Dispose()

	disabledSelected := ""
	disabledHost := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return StartPageSettingRow(StartPageSettingRowProps{
			ID:       "StartPage",
			Title:    "Start Page",
			Width:    720,
			Disabled: true,
			Theme:    testStartPageTheme(1),
			Options:  testStartPageOptions("blank"),
			OnSelect: func(value string) {
				disabledSelected = value
			},
		})
	})
	disabledHost.AttachServices(actionSearchHostServices{})
	disabledHost.Frame(&woxui.DisplayList{}, frame)
	snapshot := disabledHost.Snapshot()
	homeNode, ok := findStartPageAutomationNode(snapshot, StartPageOptionID("homepage"))
	if !ok || homeNode.Enabled || len(homeNode.Actions) != 0 {
		t.Fatalf("disabled option node = %+v, want Enabled=false with no actions", homeNode)
	}
	if disabledSelected != "" {
		t.Fatalf("disabled option fired OnSelect with %q", disabledSelected)
	}
	disabledHost.Dispose()
}

func findStartPageAutomationNode(snapshot woxwidget.AutomationSnapshot, id string) (woxui.AccessibilityNode, bool) {
	for _, node := range snapshot.Tree.Nodes {
		if node.AutomationID == id {
			return node, true
		}
	}
	return woxui.AccessibilityNode{}, false
}
