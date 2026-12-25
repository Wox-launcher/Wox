package view

import (
	"runtime"
	"strings"
	"testing"
	"time"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestPreviewButtonUsesLogicalBounds verifies the icon stays clickable beside tails at different display scales.
func TestPreviewButtonUsesLogicalBounds(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		opened, activated := 0, 0
		tooltip := ""
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return LauncherResultsView(LauncherResultsProps{
				Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
				Items: []LauncherResultItem{{
					ID: "preview", Title: "A long file name that must not cover the preview button", Selected: true,
					PreviewIcon: &woxui.Image{}, PreviewTooltip: "Open preview (Ctrl+P)",
					OnOpenPreview: func() { opened++ }, OnActivate: func() { activated++ },
					OnTooltip: func(inside bool, text string, _ woxui.Rect) {
						if inside {
							tooltip = text
						}
					},
					Tails: []LauncherResultTail{{Text: "1ms", Width: 32, Height: 22}}, TailWidth: 32, TailHeight: 22,
				}},
			})
		})
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 50}, PixelSize: woxui.PixelSize{Width: int(320 * scale), Height: int(50 * scale)}, Scale: scale})
		var button woxui.AccessibilityNode
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == "result-preview-preview" {
				button = node
			}
		}
		if button.Label != "Open preview (Ctrl+P)" || button.Bounds.Width != 28 || button.Bounds.X+button.Bounds.Width > 320 {
			t.Fatalf("scale %v: invalid preview button: %#v", scale, button)
		}
		point := woxui.Point{X: button.Bounds.X + 14, Y: button.Bounds.Y + 14}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: point})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: point, Button: woxui.PointerButtonPrimary})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: point, Button: woxui.PointerButtonPrimary})
		if opened != 1 || activated != 0 || tooltip != button.Label {
			t.Fatalf("scale %v: opened=%d activated=%d tooltip=%q", scale, opened, activated, tooltip)
		}
	}
}

// Group headings use secondary theme text without changing the supplied row geometry.
func TestLauncherResultGroupUsesSecondaryTypography(t *testing.T) {
	secondary := woxui.Color{R: 120, G: 125, B: 130, A: 255}
	result := LauncherResultsView(LauncherResultsProps{
		Width:         320,
		Height:        50,
		ContentHeight: 50,
		RowHeight:     50,
		Theme: woxcomponent.Theme{
			ResultTitle:    woxui.Color{R: 240, G: 242, B: 244, A: 255},
			ResultSubtitle: secondary,
		},
		Items: []LauncherResultItem{{Title: "Today", Group: true}},
	}).(woxwidget.Semantics)
	scrollGesture := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture)
	stack := scrollGesture.Child.(woxwidget.Stack)
	scroll := stack.Children[0].Child.(woxwidget.ScrollView)
	content := scroll.Child.(woxwidget.Container)
	row := content.Child.(woxwidget.Flex).Children[0].(woxwidget.Container)
	if row.Height != 50 {
		t.Fatalf("group row height = %.0f, want the supplied row height when GroupRowHeight is unset", row.Height)
	}
	titleBoundary := row.Child.(woxwidget.Align).Child.(woxwidget.Boundary[launcherResultTextProps])
	label := titleBoundary.Build(titleBoundary.Props).(woxwidget.Text)

	if label.Color != secondary {
		t.Fatalf("group title color = %#v, want theme secondary color %#v", label.Color, secondary)
	}
	if label.Style.Size != 12 || label.Style.Weight != woxui.FontWeightSemibold {
		t.Fatalf("group title style = %#v, want size 12 semibold", label.Style)
	}
}

// Changing the font must not change the list's supplied group height or the label inset.
func TestLauncherResultGroupFollowsDensity(t *testing.T) {
	for _, tc := range []struct{ scale, height, size, inset float32 }{
		{0.9, 25, 11, 7}, {1, 28, 12, 8}, {1.1, 31, 13, 9}, {1.2, 34, 14, 10},
	} {
		row := launcherResultRow(launcherResultRowProps{
			Item:     LauncherResultItem{Title: "文件", Group: true},
			RowWidth: 320, RowHeight: 56, GroupRowHeight: tc.height, DensityScale: tc.scale,
		}).(woxwidget.Container)
		label := row.Child.(woxwidget.Align).Child.(woxwidget.Boundary[launcherResultTextProps]).Props
		if row.Height != tc.height || row.Padding.Left != tc.inset || label.Style.Size != tc.size {
			t.Errorf("density %v: group height %v, inset %v, font size %v", tc.scale, row.Height, row.Padding.Left, label.Style.Size)
		}
	}
}

func TestLauncherResultsScrollbarUsesValueText(t *testing.T) {
	title := woxui.Color{R: 240, G: 242, B: 244, A: 255}
	result := LauncherResultsView(LauncherResultsProps{
		Width: 320, Height: 50, ContentHeight: 150, RowHeight: 50,
		Theme: woxcomponent.Theme{ResultTitle: title, ResultSubtitle: woxui.Color{R: 255, A: 255}},
		Items: []LauncherResultItem{{Title: "Result"}},
	}).(woxwidget.Semantics)
	scroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	if scroll.ThumbColor != title {
		t.Fatalf("launcher scrollbar = %#v, want ResultTitle so ResultSubtitle cannot restyle it", scroll.ThumbColor)
	}
}

func TestLauncherResultsExposeCompletionState(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50, Complete: true}).(woxwidget.Semantics)
	if result.Value != "complete" || !result.ReadOnly {
		t.Fatalf("result completion semantics = value %q readonly %v", result.Value, result.ReadOnly)
	}
}

func TestLauncherResultExposesHoveredSemantics(t *testing.T) {
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return LauncherResultsView(LauncherResultsProps{
			Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
			Items: []LauncherResultItem{{ID: "hovered", Title: "Hovered", Hovered: true}},
		})
	})
	host.AttachServices(actionSearchHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 50}, PixelSize: woxui.PixelSize{Width: 320, Height: 50}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	var row woxui.AccessibilityNode
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID == "launcher.result.hovered" {
			row = node
			break
		}
	}
	if row.AutomationID == "" {
		t.Fatal("hovered result was missing from the host snapshot")
	}
	if !row.Hovered || row.Selected {
		t.Fatalf("hovered result snapshot = hovered %v selected %v, want hover without selection", row.Hovered, row.Selected)
	}
}

func TestLauncherResultWiresSecondaryTap(t *testing.T) {
	tapped := false
	result := LauncherResultsView(LauncherResultsProps{
		Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
		Items: []LauncherResultItem{{ID: "result", Title: "Result", OnSecondaryTapDown: func() { tapped = true }}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	gesture := row.Child.(woxwidget.Gesture)

	gesture.OnSecondaryTapDown(woxui.Point{})
	if !tapped {
		t.Fatal("secondary tap callback was not wired to the result row")
	}
}

func TestLauncherResultStillPointerDoesNotHoverUntilMove(t *testing.T) {
	phase := 0
	hovered := ""
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		if phase == 0 {
			return woxwidget.Gesture{ID: "placeholder", Child: woxwidget.Container{Width: 320, Height: 120}}
		}
		return LauncherResultsView(LauncherResultsProps{
			Width: 320, Height: 120, ContentHeight: 100, RowHeight: 50, Complete: true,
			Theme: woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}},
			Items: []LauncherResultItem{
				{ID: "first", Title: "Open Wox Settings", OnHover: func(inside bool) {
					if inside {
						hovered = "first"
					} else if hovered == "first" {
						hovered = ""
					}
				}},
				{ID: "second", Title: "QQ Music", OnHover: func(inside bool) {
					if inside {
						hovered = "second"
					} else if hovered == "second" {
						hovered = ""
					}
				}},
			},
		})
	})
	host.AttachServices(actionSearchHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 120}, PixelSize: woxui.PixelSize{Width: 320, Height: 120}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 160, Y: 75}})
	phase = 1
	host.Frame(&woxui.DisplayList{}, frame)
	if hovered != "" {
		t.Fatalf("opening results under a still pointer hovered %q, want no hover", hovered)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 162, Y: 77}})
	if hovered != "second" {
		t.Fatalf("pointer move hovered %q, want the row under the cursor", hovered)
	}
}

func TestLauncherResultWithoutSubtitleCentersTitleVertically(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{
		Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
		Items: []LauncherResultItem{{ID: "no-subtitle", Title: "Everything"}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	content := launcherResultRowContent(row)
	if len(content.Children) != 2 {
		t.Fatalf("row children = %d, want icon and label without a zero-width tail slot", len(content.Children))
	}
	labelViewport := content.Children[1].(woxwidget.Clip)
	label := labelViewport.Child.(woxwidget.Container).Child.(woxwidget.Align)

	if label.Vertical != 0.5 || label.Height != 50 {
		t.Fatalf("title alignment = vertical %.1f height %.0f, want 0.5/50", label.Vertical, label.Height)
	}
}

func TestLauncherResultMultilineSubtitleUsesSingleLineCenteredGroup(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{
		Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
		Items: []LauncherResultItem{{ID: "multiline-subtitle", Title: "Reinstall plugin", Subtitle: "Version: 1.0\nDescription: details"}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	labelContainer := launcherResultRowContent(row).Children[1].(woxwidget.Clip).Child.(woxwidget.Container)
	label := labelContainer.Child.(woxwidget.Align)
	labels := label.Child.(woxwidget.Flex)
	title := labels.Children[0].(woxwidget.Boundary[launcherResultTextProps])
	subtitle := labels.Children[1].(woxwidget.Boundary[launcherResultTextProps])

	if title.Props.Style.Size != 14 || title.Props.Style.Weight != woxui.FontWeightMedium || subtitle.Props.Style.Weight != woxui.FontWeightRegular {
		t.Fatalf("result title/subtitle styles = %+v / %+v, want 14 medium / regular", title.Props.Style, subtitle.Props.Style)
	}
	if label.Vertical != 0.5 || subtitle.Props.Value != "Version: 1.0 Description: details" {
		t.Fatalf("multiline subtitle layout = vertical %.1f value %q, want 0.5/single-line flattened text", label.Vertical, subtitle.Props.Value)
	}
}

func TestLauncherResultMultilineTitleUsesSingleLine(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{
		Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
		Items: []LauncherResultItem{{ID: "multiline-title", Title: "你说得对，是我把战略\r\n真正的问题不是“Wox"}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	labels := launcherResultRowContent(row).Children[1].(woxwidget.Clip).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	title := labels.Children[0].(woxwidget.Boundary[launcherResultTextProps])

	if title.Props.Value != "你说得对，是我把战略 真正的问题不是“Wox" {
		t.Fatalf("multiline title = %q, want a single flattened line", title.Props.Value)
	}
	if row.Label != title.Props.Value {
		t.Fatalf("result accessibility label = %q, want the flattened title", row.Label)
	}
}

func TestLauncherResultTailsScrollHorizontallyWhenClipped(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{
		Width: 300, Height: 50, ContentHeight: 50, RowHeight: 50,
		Theme: woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}},
		Items: []LauncherResultItem{{
			ID: "many-tags", Title: "Result", TailWidth: 80, TailHeight: 22,
			Tails: []LauncherResultTail{{Text: "first", Width: 50, Height: 22}, {Text: "second", Width: 50, Height: 22}},
		}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	tailAlignment := launcherResultRowContent(row).Children[2].(woxwidget.Align)
	tailBoundary := tailAlignment.Child.(woxwidget.Boundary[launcherResultTailsProps])
	if tailAlignment.Vertical != 0.5 || tailAlignment.Height != 50 {
		t.Fatalf("tail alignment = %#v, want full-height vertical center", tailAlignment)
	}
	tails := tailBoundary.Build(tailBoundary.Props).(woxwidget.ScrollView)

	if !tails.Horizontal || tails.Key != "launcher-result-tails-many-tags" {
		t.Fatalf("tail scroll = horizontal %v key %q, want true/stable result key", tails.Horizontal, tails.Key)
	}
	if tails.Width != 80 || tails.ContentWidth != 120 || tails.InitialOffset != 40 {
		t.Fatalf("tail scroll geometry = viewport %.0f content %.0f offset %.0f, want 80/120 starting at the right edge", tails.Width, tails.ContentWidth, tails.InitialOffset)
	}
	if tails.KeepVisible == nil || tails.KeepVisible.Start != 40 || tails.KeepVisible.End != 120 {
		t.Fatalf("tail keep-visible = %#v, want the overflowing right edge", tails.KeepVisible)
	}
}

func TestLauncherResultTailsAlignToTheRightWhenTheyFit(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{
		Width: 300, Height: 50, ContentHeight: 50, RowHeight: 50,
		Theme: woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}},
		Items: []LauncherResultItem{{
			ID: "short-tags", Title: "Result", TailWidth: 120, TailHeight: 22,
			Tails: []LauncherResultTail{{Text: "cpu", Width: 40, Height: 22}},
		}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	tailBoundary := launcherResultRowContent(row).Children[2].(woxwidget.Align).Child.(woxwidget.Boundary[launcherResultTailsProps])
	aligned := tailBoundary.Build(tailBoundary.Props).(woxwidget.Align)
	pinned := aligned.Child.(woxwidget.Container)
	if aligned.Width != 120 || aligned.Horizontal != 1 || pinned.Width != 50 {
		t.Fatalf("fitting tails = slot %.0f horizontal %.1f content %.0f, want a right-aligned 50-wide tag in a 120 slot", aligned.Width, aligned.Horizontal, pinned.Width)
	}
}

func TestLauncherResultLoadingIconAnimatesSpinner(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{
		Width: 300, Height: 50, ContentHeight: 50, RowHeight: 50,
		Theme: woxcomponent.Theme{Cursor: woxui.Color{R: 10, G: 20, B: 30, A: 255}},
		Items: []LauncherResultItem{{ID: "ai-match", Title: "AI matching...", Loading: true}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	icon := launcherResultRowContent(row).Children[0].(woxwidget.Align).Child.(woxwidget.Boundary[launcherResultIconProps])
	if _, ok := icon.Build(icon.Props).(woxwidget.LoopAnimation); !ok {
		t.Fatal("loading list result does not animate the shared loading indicator")
	}
}

func TestLauncherResultBoundaryEqualCoversAllFields(t *testing.T) {
	woxwidget.AssertEqualCoversAllFields(t, launcherResultBackgroundProps{})
	woxwidget.AssertEqualCoversAllFields(t, launcherResultIconProps{})
	woxwidget.AssertEqualCoversAllFields(t, launcherResultTextProps{})
	woxwidget.AssertEqualCoversAllFields(t, launcherResultTailsProps{})
}

// TestLauncherResultActiveLeftBorder keeps marker state separate from content geometry.
func TestLauncherResultActiveLeftBorder(t *testing.T) {
	color := woxui.Color{R: 20, G: 180, B: 100, A: 255}
	for _, selected := range []bool{false, true} {
		for _, width := range []float32{-4, 0, 4} {
			for _, density := range []float32{1, 1.5, 2} {
				props := launcherResultRowProps{
					Item:     LauncherResultItem{ID: "border", Title: "Title", Selected: selected, Hovered: true},
					RowWidth: 300, RowHeight: 54, InnerRowWidth: 284, BaseHeight: 50,
					ItemPadding: woxwidget.Insets{Left: 8, Right: 8}, DensityScale: density,
					Theme: woxcomponent.Theme{SelectedBorderLeftWidth: width, SelectedBorderLeftColor: color, Cursor: woxui.Color{A: 255}},
				}
				row := launcherResultRow(props).(woxwidget.Semantics)
				stack := row.Child.(woxwidget.Gesture).Child.(woxwidget.Stack)
				boundary := stack.Children[0].Child.(woxwidget.Boundary[launcherResultBackgroundProps])
				background := boundary.Build(boundary.Props).(woxwidget.Container)
				want := float32(0)
				if selected {
					want = max(float32(0), width)
				}
				if background.LeftBorderWidth != want || (selected && background.LeftBorderColor != color) {
					t.Fatalf("selected=%t width=%v density=%v: unexpected border %#v", selected, width, density, background)
				}
				content := stack.Children[1].Child.(woxwidget.Container)
				if content.Width != props.RowWidth || content.Padding != props.ItemPadding {
					t.Fatalf("marker changed content geometry: %#v", content)
				}
				props.Item.Group = true
				group := launcherResultRow(props).(woxwidget.Container)
				if group.LeftBorderWidth != 0 {
					t.Fatal("group heading must not have a selection marker")
				}
			}
		}
	}
}

func TestLauncherResultUsesIndependentUpdateBoundaries(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{
		Width: 300, Height: 50, ContentHeight: 50, RowHeight: 50,
		Theme: woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}},
		Items: []LauncherResultItem{{
			ID: "live", Title: "Title", Subtitle: "Subtitle", Icon: &woxui.Image{Width: 28, Height: 28}, TailWidth: 60, TailHeight: 22,
			Tails: []LauncherResultTail{{Text: "1%", Width: 60, Height: 22}},
		}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	rowStack := row.Child.(woxwidget.Gesture).Child.(woxwidget.Stack)
	background := rowStack.Children[0].Child.(woxwidget.Boundary[launcherResultBackgroundProps])
	content := launcherResultRowContent(row)
	icon := content.Children[0].(woxwidget.Align).Child.(woxwidget.Boundary[launcherResultIconProps])
	labelViewport := content.Children[1].(woxwidget.Clip)
	labels := labelViewport.Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	title := labels.Children[0].(woxwidget.Boundary[launcherResultTextProps])
	subtitle := labels.Children[1].(woxwidget.Boundary[launcherResultTextProps])
	tails := content.Children[2].(woxwidget.Align).Child.(woxwidget.Boundary[launcherResultTailsProps])

	want := []woxwidget.Key{
		LauncherResultBackgroundBoundaryKey("live"), LauncherResultIconBoundaryKey("live"), LauncherResultTitleBoundaryKey("live"),
		LauncherResultSubtitleBoundaryKey("live"), LauncherResultTailsBoundaryKey("live"),
	}
	got := []woxwidget.Key{background.Key, icon.Key, title.Key, subtitle.Key, tails.Key}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("result boundary keys = %v, want %v", got, want)
		}
	}
}

// TestNarrowResultRow checks the actual title, keycap group and tail hit targets in split view.
func TestNarrowResultRow(t *testing.T) {
	const metadata = "Design Team / Project Management / Weekly Report"
	for _, tc := range []struct {
		width      float32
		tooltip    string
		wantHotkey bool
	}{
		{320, "", true}, {320, "Open project details", true}, {240, "", false},
	} {
		var hovered string
		item := LauncherResultItem{
			ID: "doc", Title: "Wox plugin development guide", Subtitle: "/Projects/Wox/docs/guide.md",
			TitleTags: []LauncherResultTitleTag{{Text: "cmd+shift+k", Kind: LauncherResultTitleTagKindHotkey, Labels: []string{"⌘", "⇧", "K"}, Tooltip: "Shortcut"}},
			Tails:     []LauncherResultTail{{Text: metadata, Width: 164, Height: 22, Tooltip: tc.tooltip}}, TailWidth: 174, TailHeight: 22,
			OnTooltip: func(inside bool, value string, _ woxui.Rect) {
				if inside {
					hovered = value
				}
			},
		}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return LauncherResultsView(LauncherResultsProps{
				Width: tc.width, Height: 50, ContentHeight: 50, RowHeight: 50, Items: []LauncherResultItem{item},
				ContainerPadding: woxwidget.Insets{Left: 10, Right: 10}, ItemPadding: woxwidget.Insets{Left: 13, Right: 13},
			})
		})
		t.Cleanup(host.Dispose)
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: tc.width, Height: 50}, PixelSize: woxui.PixelSize{Width: int(tc.width * 1.5), Height: 75}, Scale: 1.5})
		nodes := map[string]woxui.AccessibilityNode{}
		for _, node := range host.Snapshot().Tree.Nodes {
			nodes[node.AutomationID] = node
		}
		title := nodes["result-title-doc"]
		if !strings.HasPrefix(title.Label, "Wox plugin") || title.Description != item.Title {
			t.Fatalf("width %g: lost identifying title: %q (%q)", tc.width, title.Label, title.Description)
		}
		hotkey, visible := nodes["result-title-tag-doc-cmd+shift+k"]
		if visible != tc.wantHotkey || !strings.Contains(nodes["launcher.result.doc"].Description, "cmd+shift+k") {
			t.Fatalf("width %g: hotkey visible=%v, row=%q", tc.width, visible, nodes["launcher.result.doc"].Description)
		}
		tail := nodes["result-tail-doc-0"]
		if visible && (hotkey.Bounds.Width < 56 || hotkey.Bounds.X < title.Bounds.X+title.Bounds.Width || hotkey.Bounds.X+hotkey.Bounds.Width > tail.Bounds.X) {
			t.Fatalf("clipped or overlapping shortcut: title=%+v hotkey=%+v tail=%+v", title.Bounds, hotkey.Bounds, tail.Bounds)
		}
		if tail.Label != metadata || tail.Bounds.X+tail.Bounds.Width > tc.width-23 || tail.Bounds.Width >= item.Tails[0].Width {
			t.Fatalf("width %g: expected a shortened tail with the full label: %+v", tc.width, tail)
		}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: tail.Bounds.X + tail.Bounds.Width/2, Y: tail.Bounds.Y + tail.Bounds.Height/2}})
		want := tc.tooltip
		if want == "" {
			want = metadata
		}
		if hovered != want || item.Tails[0].Text != metadata || item.Tails[0].Width != 164 {
			t.Fatalf("width %g: hover=%q, original=%+v", tc.width, hovered, item.Tails)
		}
	}
}

// TestFileResultTitleSuffix keeps revisions distinct when the list shows only their parent directory.
func TestFileResultTitleSuffix(t *testing.T) {
	const parent = "/Documents/2026/"
	const prefix = "2026 年度产品设计评审报告与后续改进计划-"
	var items []LauncherResultItem
	for _, suffix := range []string{"初稿.pdf", "终稿.pdf"} {
		items = append(items, LauncherResultItem{
			ID: suffix, Title: prefix + suffix, Subtitle: parent + prefix + suffix, ListSubtitle: parent,
			OnTooltip: func(bool, string, woxui.Rect) {},
		})
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return LauncherResultsView(LauncherResultsProps{Width: 240, Height: 100, ContentHeight: 100, RowHeight: 50, Items: items,
			ItemPadding: woxwidget.Insets{Left: 23, Right: 23}})
	})
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 240, Height: 100}, PixelSize: woxui.PixelSize{Width: 480, Height: 200}, Scale: 2})
	for _, item := range items {
		var title woxui.AccessibilityNode
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == "result-title-"+item.ID {
				title = node
			}
		}
		if !strings.HasPrefix(title.Label, "2026") || !strings.Contains(title.Label, "…") || !strings.HasSuffix(title.Label, item.ID) || title.Description != item.Title {
			t.Fatalf("file %q: displayed %q, tooltip %q", item.ID, title.Label, title.Description)
		}
	}
}

func TestLauncherResultTitleTagsStayVisibleWhenTitleIsLong(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{
		Width: 260, Height: 50, ContentHeight: 50, RowHeight: 50,
		Theme: woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}},
		Items: []LauncherResultItem{{
			ID: "bound", Title: "Open a very long settings result title that would otherwise hide trailing chips",
			TitleTags: []LauncherResultTitleTag{
				{Text: "sz", Kind: LauncherResultTitleTagKindAlias, Tooltip: "Result alias"},
				{Text: "ctrl+alt+s", Kind: LauncherResultTitleTagKindHotkey, Labels: []string{"Ctrl", "Alt", "S"}, Tooltip: "Result hotkey"},
			},
			TailWidth: 40, Tails: []LauncherResultTail{{Text: "tail", Width: 40, Height: 22}},
		}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	if row.Description != "sz ctrl+alt+s" {
		t.Fatalf("row description = %q, want title tags to stay readable", row.Description)
	}
	content := launcherResultRowContent(row)
	viewport := content.Children[1].(woxwidget.Clip)
	label := viewport.Child.(woxwidget.Container)
	if viewport.Width != label.Width {
		t.Fatalf("tagged label widths = viewport %.0f content %.0f, want the title clip to reserve the same width as the visible label", viewport.Width, label.Width)
	}
	labels := label.Child.(woxwidget.Align).Child.(woxwidget.Flex)
	titleRow := labels.Children[0].(woxwidget.Flex)
	if len(titleRow.Children) != 3 {
		t.Fatalf("title row children = %d, want clipped title plus alias and hotkey chips", len(titleRow.Children))
	}
	flexible, ok := titleRow.Children[0].(woxwidget.Flexible)
	if !ok {
		t.Fatal("long titles must shrink before title tags")
	}
	built := flexible.Child.(woxwidget.LayoutBuilder).Build(woxui.Size{Width: 180, Height: 50})
	constrained, ok := built.(woxwidget.Constrained)
	if !ok || constrained.MaxWidth != 180 || constrained.FillWidth {
		t.Fatalf("title constraint = %#v, want a shrink-wrapped max width so tags follow the text", built)
	}
	aliasCaps := titleRow.Children[1].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex).Children
	if len(aliasCaps) != 1 || launcherResultHotkeyKeycapLabel(aliasCaps[0]) != "SZ" {
		t.Fatalf("alias keycaps = %v, want one SZ chip matching hotkey glyph case", aliasCaps)
	}
	hotkeyCaps := titleRow.Children[2].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex).Children
	if len(hotkeyCaps) != 3 {
		t.Fatalf("hotkey keycaps = %d, want Ctrl, Alt, and S", len(hotkeyCaps))
	}
	wantControl := "Ctrl"
	if runtime.GOOS == "darwin" {
		wantControl = "⌃"
	}
	if got := launcherResultHotkeyKeycapLabel(hotkeyCaps[0]); got != wantControl {
		t.Fatalf("first hotkey keycap = %q, want %q", got, wantControl)
	}
	if got := launcherResultHotkeyKeycapLabel(hotkeyCaps[2]); got != "S" {
		t.Fatalf("last hotkey keycap = %q, want S", got)
	}
	aliasStyle := launcherResultHotkeyKeycapText(aliasCaps[0]).Style
	// Compare letter keycaps because modifier glyphs can need optical centering.
	hotkeyStyle := launcherResultHotkeyKeycapText(hotkeyCaps[2]).Style
	if aliasStyle != hotkeyStyle || aliasStyle.Size != woxcomponent.ResultTitleTagFontSize {
		t.Fatalf("title tag text style = alias %+v hotkey %+v, want the same keycap type", aliasStyle, hotkeyStyle)
	}
	if aliasStyle.Size != woxcomponent.TailFontSize {
		t.Fatalf("title tag font = %v, want tail size %v", aliasStyle.Size, woxcomponent.TailFontSize)
	}
	if aliasCaps[0].(woxwidget.Stack).Height != 16 || hotkeyCaps[0].(woxwidget.Stack).Height != 16 {
		t.Fatalf("title tag keycap height = alias %.0f hotkey %.0f, want dense 16", aliasCaps[0].(woxwidget.Stack).Height, hotkeyCaps[0].(woxwidget.Stack).Height)
	}

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return LauncherResultsView(LauncherResultsProps{
			Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
			Theme: woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}},
			Items: []LauncherResultItem{{
				ID: "bound", Title: "Open Wox Settings",
				TitleTags: []LauncherResultTitleTag{{
					Text: "ctrl+shift+s", Kind: LauncherResultTitleTagKindHotkey, Labels: []string{"Ctrl", "Shift", "S"}, Tooltip: "Result hotkey",
				}},
				OnTooltip: func(bool, string, woxui.Rect) {},
			}},
		})
	})
	host.AttachServices(actionSearchHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 50}, PixelSize: woxui.PixelSize{Width: 320, Height: 50}, Scale: 1})
	var laidOutRow, tag woxui.AccessibilityNode
	for _, node := range host.Snapshot().Tree.Nodes {
		switch node.AutomationID {
		case "launcher.result.bound":
			laidOutRow = node
		case "result-title-tag-bound-ctrl+shift+s":
			tag = node
		}
	}
	if laidOutRow.AutomationID == "" || tag.AutomationID == "" {
		t.Fatal("laid-out result and title tag were missing from the host snapshot")
	}
	if tag.Bounds.X < laidOutRow.Bounds.X+80 || tag.Bounds.X > laidOutRow.Bounds.X+laidOutRow.Bounds.Width*0.7 {
		t.Fatalf("title tag bounds = %#v in row %#v, want the chip immediately after the title", tag.Bounds, laidOutRow.Bounds)
	}
	if tag.Bounds.Height > 16 {
		t.Fatalf("title tag height = %.0f, want dense keycaps that sit on the title line", tag.Bounds.Height)
	}
}

func launcherResultHotkeyKeycapLabel(child woxwidget.Widget) string {
	return launcherResultHotkeyKeycapText(child).Value
}

func launcherResultHotkeyKeycapText(child woxwidget.Widget) woxwidget.Text {
	return child.(woxwidget.Stack).Children[2].Child.(woxwidget.Align).Child.(woxwidget.Text)
}

func TestLauncherResultTailWidthDoesNotChangeLabelBoundaryConstraints(t *testing.T) {
	labelGeometry := func(tailWidth float32) (float32, float32) {
		result := LauncherResultsView(LauncherResultsProps{
			Width: 300, Height: 50, ContentHeight: 50, RowHeight: 50,
			Items: []LauncherResultItem{{ID: "live", Title: "Title", TailWidth: tailWidth}},
		}).(woxwidget.Semantics)
		listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
		row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
		viewport := launcherResultRowContent(row).Children[1].(woxwidget.Clip)
		content := viewport.Child.(woxwidget.Container)
		return viewport.Width, content.Width
	}

	firstViewport, firstContent := labelGeometry(40)
	secondViewport, secondContent := labelGeometry(80)
	if firstViewport == secondViewport || firstContent != secondContent {
		t.Fatalf("label widths = viewport %.0f/%.0f content %.0f/%.0f, want changing viewport and stable content", firstViewport, secondViewport, firstContent, secondContent)
	}
}

func TestLauncherResultShowsQuickSelectBadge(t *testing.T) {
	fill := woxui.Color{R: 180, G: 180, B: 190, A: 255}
	text := woxui.Color{R: 24, G: 29, B: 38, A: 255}
	result := LauncherResultsView(LauncherResultsProps{
		Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
		TailColor: fill, Theme: woxcomponent.Theme{Background: text, ResultTitle: woxui.Color{A: 255}},
		Items: []LauncherResultItem{{ID: "one", Title: "One", QuickSelectNumber: "1"}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	content := launcherResultRowContent(row)
	if len(content.Children) != 3 {
		t.Fatalf("row children = %d, want icon, label, and quick select badge", len(content.Children))
	}
	badgeSlot := content.Children[2].(woxwidget.Align).Child.(woxwidget.Container)
	chip := badgeSlot.Child.(woxwidget.Container)
	label := chip.Child.(woxwidget.Align).Child.(woxwidget.Text)
	if badgeSlot.Width != 35 || chip.Width != 20 || chip.Height != 20 || chip.Radius != 4 {
		t.Fatalf("quick select badge geometry = slot %.0f chip %.0fx%.0f radius %.0f, want Flutter 35/20/4", badgeSlot.Width, chip.Width, chip.Height, chip.Radius)
	}
	if chip.Color != fill || label.Value != "1" || label.Color != text || label.Style.Size != 11 || label.Style.Weight != woxui.FontWeightSemibold {
		t.Fatalf("quick select badge style = fill %#v text %q color %#v style %#v", chip.Color, label.Value, label.Color, label.Style)
	}
	if row.Value != "1" {
		t.Fatalf("quick select result value = %q, want the visible number", row.Value)
	}
}

func TestLauncherQuickSelectTextContrastsTransparentFrame(t *testing.T) {
	light := woxui.Color{R: 245, G: 245, B: 245, A: 255}
	dark := woxui.Color{R: 24, G: 29, B: 38, A: 255}
	if got := launcherQuickSelectText(light, woxui.Color{}); got != (woxui.Color{A: 255}) {
		t.Fatalf("light chip digit = %#v, want black", got)
	}
	if got := launcherQuickSelectText(dark, woxui.Color{}); got != (woxui.Color{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("dark chip digit = %#v, want white", got)
	}
	if got := launcherQuickSelectText(light, dark); got != dark {
		t.Fatalf("opaque window digit = %#v, want the window fill", got)
	}
}

func TestLauncherResultSelectedQuickSelectKeepsReadableDigit(t *testing.T) {
	background := woxui.Color{R: 24, G: 29, B: 38, A: 255}
	selectedFill := woxui.Color{R: 245, G: 245, B: 245, A: 255}
	result := LauncherResultsView(LauncherResultsProps{
		Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
		SelectedTailColor: selectedFill,
		Theme:             woxcomponent.Theme{Background: background, SelectedBackground: selectedFill, ResultTitle: woxui.Color{A: 255}},
		Items:             []LauncherResultItem{{ID: "one", Title: "One", Selected: true, QuickSelectNumber: "1"}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	badgeSlot := launcherResultRowContent(row).Children[2].(woxwidget.Align).Child.(woxwidget.Container)
	label := badgeSlot.Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if label.Color != background {
		t.Fatalf("selected quick select digit = %#v, want the window background so it stays readable on a light chip", label.Color)
	}
}

func TestLauncherResultTrailingClusterKeepsBadgeOnTheRightEdge(t *testing.T) {
	result := LauncherResultsView(LauncherResultsProps{
		Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50, ItemPadding: woxwidget.Insets{Left: 8, Right: 8},
		Theme: woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}, Background: woxui.Color{A: 255}},
		Items: []LauncherResultItem{{
			ID: "tagged", Title: "QQ Music", TailWidth: 80, TailHeight: 22, QuickSelectNumber: "2",
			Tails: []LauncherResultTail{{Text: "CPU", Width: 40, Height: 22}, {Text: "MEM", Width: 40, Height: 22}},
		}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	content := launcherResultRowContent(row)
	if len(content.Children) != 3 {
		t.Fatalf("row children = %d, want icon, label, and one trailing cluster", len(content.Children))
	}
	cluster := content.Children[2].(woxwidget.Container)
	if cluster.Width != 115 {
		t.Fatalf("trailing cluster width = %.0f, want tails plus badge without an extra flex gap", cluster.Width)
	}
	children := cluster.Child.(woxwidget.Flex).Children
	if len(children) != 2 {
		t.Fatalf("trailing children = %d, want tails then badge", len(children))
	}
	badge := children[1].(woxwidget.Align)
	if badge.Width != 35 {
		t.Fatalf("trailing badge width = %.0f, want the 35-wide quick select slot", badge.Width)
	}
}

func launcherResultRowContent(row woxwidget.Semantics) woxwidget.Flex {
	stack := row.Child.(woxwidget.Gesture).Child.(woxwidget.Stack)
	return stack.Children[1].Child.(woxwidget.Container).Child.(woxwidget.Flex)
}

func TestLauncherResultTailHoverUsesTooltipAndKeepsRowActions(t *testing.T) {
	var hovered bool
	var tooltip string
	var anchor woxui.Rect
	tapped := false
	result := LauncherResultsView(LauncherResultsProps{
		Width: 320, Height: 50, ContentHeight: 50, RowHeight: 50,
		Theme: woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}},
		Items: []LauncherResultItem{{
			ID: "perf", Title: "Result", TailWidth: 160, TailHeight: 22,
			Tails:     []LauncherResultTail{{Text: "B1", Width: 40, Height: 22, Tooltip: "First batch flush tick: 5.0ms"}, {Text: "1ms", Width: 40, Height: 22}},
			OnSelect:  func() { tapped = true },
			OnTooltip: func(inside bool, text string, bounds woxui.Rect) { hovered, tooltip, anchor = inside, text, bounds },
		}},
	}).(woxwidget.Semantics)
	listScroll := result.Child.(woxwidget.Container).Child.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	row := listScroll.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	tailBoundary := launcherResultRowContent(row).Children[2].(woxwidget.Align).Child.(woxwidget.Boundary[launcherResultTailsProps])
	aligned := tailBoundary.Build(tailBoundary.Props).(woxwidget.Align)
	rowFlex := aligned.Child.(woxwidget.Container).Child.(woxwidget.Flex)
	batch := rowFlex.Children[0].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Semantics)
	if batch.AutomationID != "result-tail-perf-0" || batch.Label != "B1" || batch.Description != "First batch flush tick: 5.0ms" {
		t.Fatalf("batch tail semantics = %+v, want a hoverable performance tooltip target", batch)
	}
	wantAnchor := woxui.Rect{X: 4, Y: 6, Width: 40, Height: 22}
	batch.Child.(woxwidget.Gesture).OnHoverAt(true, wantAnchor)
	if !hovered || tooltip != "First batch flush tick: 5.0ms" || anchor != wantAnchor {
		t.Fatalf("hover = %v, %q, %#v; want tooltip and anchor", hovered, tooltip, anchor)
	}
	batch.Child.(woxwidget.Gesture).OnTap()
	if !tapped {
		t.Fatal("tooltip tail should still activate the result row")
	}
	plain := rowFlex.Children[1].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Container)
	if plain.Child == nil {
		t.Fatal("tails without tooltip should stay unwrapped")
	}
}

func TestLauncherResultImageTailOverlaysCenteredSVGText(t *testing.T) {
	tails := launcherResultTails([]LauncherResultTail{{
		Image: &woxui.Image{Width: 192, Height: 36}, Width: 96, Height: 18,
		ImageText: "5H 100%", ImageTextColor: woxui.Color{R: 31, G: 41, B: 55, A: 255}, ImageTextSize: 9.5,
	}}, 106, 18, woxui.Color{}, false).(woxwidget.Align)
	row := tails.Child.(woxwidget.Container).Child.(woxwidget.Flex)
	item := row.Children[0].(woxwidget.Container)
	stack := item.Child.(woxwidget.Align).Child.(woxwidget.Stack)
	label := stack.Children[1].Child.(woxwidget.Align).Child.(woxwidget.Text)

	if label.Value != "5H 100%" || label.Style.Size != 9.5 || label.Color != (woxui.Color{R: 31, G: 41, B: 55, A: 255}) {
		t.Fatalf("image tail label = %#v", label)
	}
}

// TestResultUnderlayPaintsBeyondPaddedViewport checks pixels available to the footer blur.
func TestResultUnderlayPaintsBeyondPaddedViewport(t *testing.T) {
	for _, bottom := range []float32{0, 8} {
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return LauncherResultsView(LauncherResultsProps{
				Width: 320, Height: 200, UnderlayHeight: 40, ContentHeight: 300, RowHeight: 50,
				ContainerPadding: woxwidget.Insets{Top: 8, Bottom: bottom},
				Theme:            woxcomponent.Theme{ToolbarBorderWidth: 1, SelectedBackground: woxui.Color{R: 255, A: 255}},
				Items:            []LauncherResultItem{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"}, {ID: "5", Selected: true}, {ID: "6"}},
			})
		})
		host.AttachServices(actionSearchHostServices{})
		list := &woxui.DisplayList{}
		host.Frame(list, woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 256}, PixelSize: woxui.PixelSize{Width: 320, Height: 256}, Scale: 1})
		renderer, err := woxui.NewSoftwareRenderer(320, 256)
		if err != nil {
			t.Fatal(err)
		}
		if err = renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		if pixel := renderer.RGBA().RGBAAt(160, 230); pixel.R != 255 || pixel.A != 255 {
			t.Fatalf("bottom=%v footer backdrop was clipped: %v", bottom, pixel)
		}
	}
}

// TestResultBottomGutterTransparency paints list content through padding while retaining the footer sample.
func TestResultBottomGutterTransparency(t *testing.T) {
	for _, underlay := range []float32{0, 40} {
		for _, scale := range []float32{1, 1.5, 2} {
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
				return LauncherResultsView(LauncherResultsProps{
					Width: 320, Height: 200, UnderlayHeight: underlay, ContentHeight: 300, RowHeight: 50,
					ContainerPadding: woxwidget.Insets{Top: 8, Bottom: 8},
					Theme:            woxcomponent.Theme{SelectedBackground: woxui.Color{R: 255, A: 255}},
					Items:            []LauncherResultItem{{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4", Selected: true}, {ID: "5", Selected: true}, {ID: "6"}},
				})
			})
			host.AttachServices(actionSearchHostServices{})
			list := &woxui.DisplayList{}
			host.Frame(list, woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 256}, PixelSize: woxui.PixelSize{Width: int(320 * scale), Height: int(256 * scale)}, Scale: scale})
			renderer, err := woxui.NewSoftwareRenderer(320, 256)
			if err != nil {
				t.Fatal(err)
			}
			if err = renderer.Render(list); err != nil {
				t.Fatal(err)
			}
			img := renderer.RGBA()
			before, start, end, after := img.RGBAAt(160, 207).A, img.RGBAAt(160, 209).A, img.RGBAAt(160, 214).A, img.RGBAAt(160, 216+int(underlay)).A
			if underlay > 0 && img.RGBAAt(160, 230).A != 255 {
				t.Fatalf("footer sample was faded or clipped: %v", img.RGBAAt(160, 230))
			}
			if before != 255 || start != 255 || end != 255 || after != 0 {
				t.Fatalf("scale=%v alpha before/start/end/after=%v/%v/%v/%v", scale, before, start, end, after)
			}
		}

	}

}

func TestLauncherResultLooksLikeFilePath(t *testing.T) {
	for _, path := range []string{
		"/Users/qianlifeng/Projects/Wox/ci/main.go",
		"/tmp/a.go",
		`C:\Users\Alex\OneDrive\proposal.docx`,
		"D:/Workspace/Wox/main.go",
		`\\server\share\folder\file.txt`,
		"~/Projects/Wox/main.go",
		`~\Documents\notes.md`,
	} {
		if !launcherResultLooksLikeFilePath(path) {
			t.Fatalf("expected %q to be recognized as a file path", path)
		}
	}
	for _, nonPath := range []string{
		"",
		"Version: 1.0 Description: details",
		"https://github.com/Wox-launcher/Wox/issues/4775",
		"/help",
		"/",
		"C:relative",
	} {
		if launcherResultLooksLikeFilePath(nonPath) {
			t.Fatalf("expected %q NOT to be recognized as a file path", nonPath)
		}
	}
}

// TestResultHomeAbbreviation keeps unrelated paths and embedded text untouched.
func TestResultHomeAbbreviation(t *testing.T) {
	const home = "/Users/alex"
	for _, tc := range []struct{ path, want string }{
		{home, "~"},
		{home + "/Documents/报告 1.pdf", "~/Documents/报告 1.pdf"},
		{"/Users/alexander/notes.txt", "/Users/alexander/notes.txt"},
		{"/Users/sam/notes.txt", "/Users/sam/notes.txt"},
		{"Open /Users/alex/notes.txt", "Open /Users/alex/notes.txt"},
		{"~/notes.txt", "~/notes.txt"},
	} {
		if got := abbreviateResultHome(tc.path, home); got != tc.want {
			t.Errorf("abbreviated %q = %q, want %q", tc.path, got, tc.want)
		}
	}
	if got := abbreviateResultHome("/tmp/file", ""); got != "/tmp/file" {
		t.Fatalf("missing home changed path to %q", got)
	}
}

// A fitting path should render as plain text even if its original absolute path would overflow.
func TestResultHomeBeforeEllipsis(t *testing.T) {
	const path = "/Users/alex/Documents/report.pdf"
	for _, tc := range []struct{ listSubtitle, want string }{
		{"", "~/Documents/report.pdf"},
		{"/Users/alex/Documents/", "~/Documents/"},
	} {
		props := launcherResultTextProps{
			Value: path, DisplayValue: tc.listSubtitle, HomeDir: "/Users/alex", Style: woxui.TextStyle{Size: 12},
			Ellipsis: launcherResultEllipsisMiddle, TooltipID: "result-subtitle-file", OnTooltip: func(bool, string, woxui.Rect) {},
		}
		boundary := launcherResultTextBoundary("file", "subtitle", props).(woxwidget.Boundary[launcherResultTextProps])
		layout := boundary.Build(boundary.Props).(woxwidget.TextLayoutBuilder)
		child := layout.Build(woxui.Size{Width: 140}, actionSearchHostServices{})
		if label, ok := child.(woxwidget.Text); !ok || label.Value != tc.want {
			t.Fatalf("got %T with label %q, want plain text %q without tooltip", child, label.Value, tc.want)
		}
	}
}

func TestLauncherResultFilePathSubtitleMiddleEllipsisAndTooltipAndRowActions(t *testing.T) {
	longUnix := "/Users/qianlifeng/Projects/VeryLongOrganizationWorkspace/Wox/ci/main.go"
	longWin := `C:\Users\Alex\OneDrive - Very Long Organization Name\Projects\Client A\Contracts\proposal.docx`
	shortPath := "/tmp/a.go"

	var hovered bool
	var selected, activated, secondary int
	var tooltipInside bool
	var tooltipText string
	var tooltipAnchor woxui.Rect

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return LauncherResultsView(LauncherResultsProps{
			HomeDir: "/Users/qianlifeng",
			Width:   320, Height: 170, ContentHeight: 162, RowHeight: 50, RowGap: 4,
			ItemPadding: woxwidget.Insets{Left: 8, Right: 8},
			Theme:       woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}, ResultSubtitle: woxui.Color{R: 120, G: 120, B: 120, A: 255}},
			Items: []LauncherResultItem{
				{
					ID: "unix", Title: "main.go", Subtitle: longUnix, ListSubtitle: strings.TrimSuffix(longUnix, "main.go"),
					OnHover:            func(inside bool) { hovered = inside },
					OnSelect:           func() { selected++ },
					OnActivate:         func() { activated++ },
					OnSecondaryTapDown: func() { secondary++ },
					OnTooltip: func(inside bool, text string, bounds woxui.Rect) {
						tooltipInside, tooltipText, tooltipAnchor = inside, text, bounds
					},
				},
				{
					ID: "win", Title: "proposal.docx", Subtitle: longWin,
					OnTooltip: func(bool, string, woxui.Rect) {},
				},
				{
					ID: "short", Title: "a.go", Subtitle: shortPath,
					OnTooltip: func(bool, string, woxui.Rect) {},
				},
			},
		})
	})
	host.AttachServices(actionSearchHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 170}, PixelSize: woxui.PixelSize{Width: 320, Height: 170}, Scale: 1})

	nodes := map[string]woxui.AccessibilityNode{}
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID != "" {
			nodes[node.AutomationID] = node
		}
	}

	unixSub, ok := nodes["result-subtitle-unix"]
	if !ok {
		t.Fatal("missing result-subtitle-unix semantics node for truncated Unix path")
	}
	if unixSub.Description != longUnix || !strings.HasPrefix(unixSub.Label, "~") || !strings.Contains(unixSub.Label, "…") || !strings.HasSuffix(unixSub.Label, "/Wox/ci/") {
		t.Fatalf("unix subtitle node = label %q description %q, want middle-ellipsized suffix and full path description", unixSub.Label, unixSub.Description)
	}

	winSub, ok := nodes["result-subtitle-win"]
	if !ok {
		t.Fatal("missing result-subtitle-win semantics node for truncated Windows path")
	}
	if winSub.Description != longWin || !strings.Contains(winSub.Label, "…") || !strings.HasSuffix(winSub.Label, `\Contracts\proposal.docx`) {
		t.Fatalf("windows subtitle node = label %q description %q, want middle-ellipsized suffix and full path description", winSub.Label, winSub.Description)
	}

	if _, exists := nodes["result-subtitle-short"]; exists {
		t.Fatal("short path subtitle that fits without truncation must not attach a tooltip target")
	}

	point := woxui.Point{X: unixSub.Bounds.X + unixSub.Bounds.Width/2, Y: unixSub.Bounds.Y + unixSub.Bounds.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: point})
	if !hovered || !tooltipInside || tooltipText != longUnix || tooltipAnchor != unixSub.Bounds {
		t.Fatalf("subtitle hover = hovered:%v tooltip:(%v, %q, %#v), want hovered row and full path tooltip at %#v", hovered, tooltipInside, tooltipText, tooltipAnchor, unixSub.Bounds)
	}

	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: point, Button: woxui.PointerButtonPrimary})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: point, Button: woxui.PointerButtonPrimary})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: point, Button: woxui.PointerButtonPrimary})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: point, Button: woxui.PointerButtonPrimary})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: point, Button: woxui.PointerButtonSecondary})
	if selected < 1 || activated != 1 || secondary != 1 {
		t.Fatalf("subtitle actions = selected:%d activated:%d secondary:%d, want >=1, 1, 1", selected, activated, secondary)
	}
}

func TestLauncherResultEndEllipsisAndTooltipForNonPathLabelsAndTitleTags(t *testing.T) {
	longTitle := `__wox_selected_file_0='/Users/qianlifeng/Desktop/SilverRaster-vkdt-Phase3-Phase4-Plan.md' echo '${_}'`
	longSub := `Execute with zsh: __wox_selected_file_0='/Users/qianlifeng/Desktop/SilverRaster-vkdt-Phase3-Phase4-Plan.md' echo "${_}"`
	taggedTitle := "A long cached result title that leaves room for its status and price"
	cacheTooltip := "The plugin isn’t running. Showing the last cached result."
	cacheSavedAt := time.Now().Add(-2*time.Minute - 5*time.Second)
	var hoveredCacheTooltip string

	var hovered bool
	var selected, activated, secondary int
	var tooltipInside bool
	var tooltipText string
	var tooltipAnchor woxui.Rect

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return LauncherResultsView(LauncherResultsProps{
			Width: 320, Height: 170, ContentHeight: 162, RowHeight: 50, RowGap: 4,
			ItemPadding: woxwidget.Insets{Left: 8, Right: 8},
			Theme:       woxcomponent.Theme{ResultTitle: woxui.Color{A: 255}, ResultSubtitle: woxui.Color{R: 120, G: 120, B: 120, A: 255}},
			Items: []LauncherResultItem{
				{
					ID: "shell", Title: longTitle, Subtitle: longSub,
					OnHover:            func(inside bool) { hovered = inside },
					OnSelect:           func() { selected++ },
					OnActivate:         func() { activated++ },
					OnSecondaryTapDown: func() { secondary++ },
					OnTooltip: func(inside bool, text string, bounds woxui.Rect) {
						tooltipInside, tooltipText, tooltipAnchor = inside, text, bounds
					},
				},
				{
					ID: "tagged", Title: taggedTitle,
					TitleTags: []LauncherResultTitleTag{
						{
							Text: "Cached", Kind: LauncherResultTitleTagKindSnapshot, Tooltip: cacheTooltip,
							TooltipAgeFormat: "The plugin isn’t running. Showing the result cached %s.", TooltipSavedAt: cacheSavedAt,
						},
						{Text: "Cached", Kind: LauncherResultTitleTagKindAlias, Tooltip: "Result alias"},
					},
					TailWidth: 56,
					Tails:     []LauncherResultTail{{Text: "347.00", Width: 56, Height: 22}},
					OnTooltip: func(inside bool, text string, _ woxui.Rect) {
						if inside {
							hoveredCacheTooltip = text
						}
					},
				},
				{
					ID: "short", Title: "Open Wox Settings", Subtitle: "System Settings",
					OnTooltip: func(bool, string, woxui.Rect) {},
				},
			},
		})
	})
	host.AttachServices(actionSearchHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 170}, PixelSize: woxui.PixelSize{Width: 320, Height: 170}, Scale: 1})

	nodes := map[string]woxui.AccessibilityNode{}
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID != "" {
			nodes[node.AutomationID] = node
		}
	}

	shellTitle, ok := nodes["result-title-shell"]
	if !ok {
		t.Fatal("missing result-title-shell semantics node for truncated title")
	}
	if shellTitle.Description != longTitle || !strings.HasSuffix(shellTitle.Label, "…") {
		t.Fatalf("shell title node = label %q description %q, want trailing ellipsis and full description", shellTitle.Label, shellTitle.Description)
	}

	shellSub, ok := nodes["result-subtitle-shell"]
	if !ok {
		t.Fatal("missing result-subtitle-shell semantics node for truncated non-path subtitle")
	}
	if shellSub.Description != longSub || !strings.HasPrefix(shellSub.Label, "Execute with zsh:") || !strings.HasSuffix(shellSub.Label, "…") {
		t.Fatalf("shell subtitle node = label %q description %q, want end-ellipsized text and full description", shellSub.Label, shellSub.Description)
	}

	taggedTitleNode, ok := nodes["result-title-tagged"]
	if !ok {
		t.Fatal("missing result-title-tagged semantics node for truncated title beside TitleTags")
	}
	cacheTag, ok := nodes["result-snapshot-tagged"]
	if !ok || cacheTag.Description != cacheTooltip {
		t.Fatalf("cache tag = %#v, want its accessible description to explain the cached result", cacheTag)
	}
	if aliasTag := nodes["result-title-tag-tagged-Cached"]; aliasTag.Description != "Result alias" {
		t.Fatalf("alias tag = %#v, want a separate title tag for the result alias", aliasTag)
	}
	if taggedTitleNode.Description != taggedTitle || !strings.HasSuffix(taggedTitleNode.Label, "…") {
		t.Fatalf("tagged title node = label %q description %q", taggedTitleNode.Label, taggedTitleNode.Description)
	}
	if taggedTitleNode.Bounds.X+taggedTitleNode.Bounds.Width > cacheTag.Bounds.X {
		t.Fatalf("truncated title %#v overlaps cache tag %#v", taggedTitleNode.Bounds, cacheTag.Bounds)
	}
	cachePoint := woxui.Point{X: cacheTag.Bounds.X + cacheTag.Bounds.Width/2, Y: cacheTag.Bounds.Y + cacheTag.Bounds.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: cachePoint})
	if hoveredCacheTooltip != "The plugin isn’t running. Showing the result cached 2 min ago." {
		t.Fatalf("hovered cache tooltip = %q, want the relative cache age", hoveredCacheTooltip)
	}

	if _, exists := nodes["result-title-short"]; exists {
		t.Fatal("short title that fits without truncation must not attach a tooltip target")
	}
	if _, exists := nodes["result-subtitle-short"]; exists {
		t.Fatal("short subtitle that fits without truncation must not attach a tooltip target")
	}

	titlePoint := woxui.Point{X: shellTitle.Bounds.X + shellTitle.Bounds.Width/2, Y: shellTitle.Bounds.Y + shellTitle.Bounds.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: titlePoint})
	if !hovered || !tooltipInside || tooltipText != longTitle || tooltipAnchor != shellTitle.Bounds {
		t.Fatalf("title hover = hovered:%v tooltip:(%v, %q, %#v), want hovered row and full title tooltip at %#v", hovered, tooltipInside, tooltipText, tooltipAnchor, shellTitle.Bounds)
	}

	subPoint := woxui.Point{X: shellSub.Bounds.X + shellSub.Bounds.Width/2, Y: shellSub.Bounds.Y + shellSub.Bounds.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: subPoint})
	if !hovered || !tooltipInside || tooltipText != longSub || tooltipAnchor != shellSub.Bounds {
		t.Fatalf("subtitle hover = hovered:%v tooltip:(%v, %q, %#v), want hovered row and full subtitle tooltip at %#v", hovered, tooltipInside, tooltipText, tooltipAnchor, shellSub.Bounds)
	}

	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: subPoint, Button: woxui.PointerButtonPrimary})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: subPoint, Button: woxui.PointerButtonPrimary})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: subPoint, Button: woxui.PointerButtonPrimary})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: subPoint, Button: woxui.PointerButtonPrimary})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: subPoint, Button: woxui.PointerButtonSecondary})
	if selected < 1 || activated != 1 || secondary != 1 {
		t.Fatalf("truncated subtitle actions = selected:%d activated:%d secondary:%d, want >=1, 1, 1", selected, activated, secondary)
	}
}

// TestResultTailPaint checks cached fills and bounds across selection, theme and display changes.
func TestResultTailPaint(t *testing.T) {
	red, blue := woxui.Color{R: 255, A: 255}, woxui.Color{B: 255, A: 255}
	radius, horizontal, vertical := 5, 6, 2
	theme := woxcomponent.Theme{
		ResultItemTailBackgroundColor: &red, ResultItemActiveTailBackgroundColor: &blue,
		ResultItemTailBorderRadius: &radius, ResultItemTailPaddingHorizontal: &horizontal, ResultItemTailPaddingVertical: &vertical,
	}
	item := LauncherResultItem{ID: "metrics", Title: "QQ Music", TailWidth: 70, TailHeight: 18}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return LauncherResultsView(LauncherResultsProps{Width: 320, Height: 50, RowHeight: 50, ContentHeight: 50, Theme: theme, Items: []LauncherResultItem{item}})
	})
	host.AttachServices(actionSearchHostServices{})
	defer host.Dispose()
	for _, scale := range []float32{1, 1.5, 2} {
		frame := woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 50}, PixelSize: woxui.PixelSize{Width: int(320 * scale), Height: int(50 * scale)}, Scale: scale}
		renderer, err := woxui.NewSoftwareRenderer(frame.PixelSize.Width, frame.PixelSize.Height)
		if err != nil {
			t.Fatal(err)
		}
		for _, state := range []struct {
			selected bool
			fill     woxui.Color
			category string
			want     woxui.Color
		}{
			{false, red, "", red}, {true, red, "", blue}, {false, woxui.Color{}, "", woxui.Color{}},
			{false, blue, "", blue}, {false, blue, "danger", woxui.Color{R: 180, G: 35, B: 24, A: 255}},
			{true, red, "warning", woxui.Color{R: 181, G: 71, B: 8, A: 255}},
			{false, red, "success", woxui.Color{R: 2, G: 122, B: 72, A: 255}},
		} {
			item.Selected = state.selected
			item.Tails = []LauncherResultTail{{Text: "CPU", Width: 60, Height: 18, TextCategory: state.category}}
			theme.ResultItemTailBackgroundColor = &state.fill
			list := &woxui.DisplayList{}
			host.Frame(list, frame)
			list.TransformScene(scale, woxui.Point{})
			if err := renderer.Render(list); err != nil {
				t.Fatal(err)
			}
			pixels := renderer.RGBA()
			// Probe the left inset, away from glyphs, and the area above the compact tag.
			got := pixels.RGBAAt(int(263*scale), int(25*scale))
			if got.R != state.want.R || got.G != state.want.G || got.B != state.want.B || got.A != state.want.A || pixels.RGBAAt(int(270*scale), int(15*scale)).A != 0 {
				t.Fatalf("scale %v, state %+v: unexpected tail paint %v", scale, state, got)
			}
		}
	}
}
