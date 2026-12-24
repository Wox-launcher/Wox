package view

import (
	"strconv"
	"strings"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestRefinementControlsUseFlutterTranslucentFill(t *testing.T) {
	queryText := woxui.Color{R: 230, G: 235, B: 240, A: 48}
	resultTitle := woxui.Color{R: 210, G: 220, B: 230, A: 255}
	actionSelected := woxui.Color{R: 80, G: 90, B: 100, A: 255}
	controls := RefinementsView(RefinementsProps{
		Width:  400,
		Height: 44,
		Theme: woxcomponent.Theme{
			QueryText:      queryText,
			ResultTitle:    resultTitle,
			ResultSubtitle: woxui.Color{R: 120, G: 130, B: 140, A: 96},
			ActionSelected: actionSelected,
		},
		Groups: []RefinementGroup{{Title: "Type", Hotkey: "Cmd+T", Options: []RefinementOption{{Value: "all", Label: "All", Selected: true}, {Value: "text", Label: "Text"}}}},
	}).(woxwidget.Container)
	scroll, scrollContent := refinementScroll(t, controls.Child)
	content := scrollContent.(woxwidget.Flex).Children[0].(woxwidget.Container)

	if !scroll.Horizontal || content.Width >= scroll.Width {
		t.Fatalf("refinement strip = %#v with shell width %v, want shrink-wrapped horizontal scroller", scroll, content.Width)
	}
	if content.Color != (woxui.Color{R: 210, G: 220, B: 230, A: 9}) {
		t.Fatalf("refinement fill = %#v, want result title color at Flutter 0.035 alpha", content.Color)
	}
	if content.BorderWidth != 1 || content.BorderColor.A != 31 {
		t.Fatalf("refinement border = %#v at %v, want a translucent 1px stroke", content.BorderColor, content.BorderWidth)
	}
	group := content.Child.(woxwidget.Flex)
	if group.CrossAxisAlignment != woxwidget.CrossAxisCenter || len(group.Children) != 11 {
		t.Fatalf("refinement group = %#v, want title, two options, dividers, and hotkey", group)
	}
	optionStateful := group.Children[3].(woxwidget.Stateful)
	optionGesture := optionStateful.CreateState().Build(woxwidget.StateContext{}, optionStateful.Widget).(woxwidget.Gesture)
	option := optionGesture.Child.(woxwidget.Container)
	optionAlignment, ok := option.Child.(woxwidget.Align)
	if !ok || optionAlignment.Horizontal != 0.5 || optionAlignment.Vertical != 0.5 {
		t.Fatalf("refinement option alignment = %#v, want centered on both axes", option.Child)
	}
	if optionGesture.OnHoverAt == nil {
		t.Fatal("refinement option gesture has no hover handler, want shared hover state")
	}
	if option.Color != (woxui.Color{R: 80, G: 90, B: 100, A: 56}) {
		t.Fatalf("selected option fill = %#v, want Flutter action active color at 0.22 alpha", option.Color)
	}
	hotkey := group.Children[len(group.Children)-2].(woxwidget.Text)
	if hotkey.Value != woxcomponent.InlineHotkeyLabel("Cmd+T") || hotkey.Style.Size != 11 || hotkey.Style.Weight == woxui.FontWeightSemibold {
		t.Fatalf("refinement hotkey = %#v, want regular platform chord", hotkey)
	}
	if color := refinementColorWithOpacity(queryText, 0.075); color.A != 19 {
		t.Fatalf("refinement alpha = %d, want Flutter absolute 0.075 alpha", color.A)
	}
}

func TestRefinementStripUsesSharedHorizontalScrollbar(t *testing.T) {
	groups := []RefinementGroup{
		{Title: "Unread", Options: []RefinementOption{{Value: "unread", Label: "Unread only"}}},
		{Title: "Type", Options: []RefinementOption{{Value: "issue", Label: "Issue"}, {Value: "pr", Label: "Pull Request"}, {Value: "release", Label: "Release"}}},
		{Title: "Repository", Options: []RefinementOption{{Value: "wox", Label: "Wox-launcher/Wox"}, {Value: "other", Label: "other/repo"}}},
	}
	controls := RefinementsView(RefinementsProps{
		Width:  320,
		Height: 44,
		Theme:  woxcomponent.Theme{ResultTitle: woxui.Color{R: 210, G: 220, B: 230, A: 255}},
		Groups: groups,
	}).(woxwidget.Container)
	props, _ := refinementScroll(t, controls.Child)
	if !props.Horizontal || props.AlwaysShowScrollbar || props.Key != "launcher-refinements-scroll" {
		t.Fatalf("refinement scroll = %#v, want hover-revealed horizontal WoxScrollView", props)
	}
	if props.ContentWidth <= props.Width {
		t.Fatalf("refinement content width = %v, want greater than viewport %v", props.ContentWidth, props.Width)
	}
	if props.ThumbColor != (woxui.Color{R: 210, G: 220, B: 230, A: 255}) {
		t.Fatalf("refinement thumb = %#v, want result title color", props.ThumbColor)
	}
}

func TestRefinementDefaultStaysAtRightWhileFiltersScroll(t *testing.T) {
	const width, height, density = 380, 55, 1.25
	groups := make([]RefinementGroup, 8)
	for i := range groups {
		groups[i] = RefinementGroup{ID: strconv.Itoa(i), Title: "Filter", Current: "All"}
	}
	visibleGroups, clicked := groups[:1], false
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return RefinementsView(RefinementsProps{
			Width: width, Height: height, DensityScale: density, Groups: visibleGroups,
			DefaultButton: &RefinementDefaultButtonProps{Label: "Save default", Hotkey: "Ctrl+Shift+D", OnToggle: func() { clicked = true }},
		})
	})
	defer host.Dispose()
	host.AttachServices(&queryPointerHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: width, Height: height}, PixelSize: woxui.PixelSize{Width: 475, Height: 69}, Scale: density}
	bounds := func(key woxwidget.Key) woxui.Rect {
		t.Helper()
		rect, found := host.BoundsForKey(key)
		if !found {
			t.Fatalf("missing widget %q", key)
		}
		return rect
	}
	host.Frame(&woxui.DisplayList{}, frame)
	bookmark := bounds("refinement-default")
	if right := bookmark.X + bookmark.Width; right != width-scaledLauncherSize(8, density) {
		t.Fatalf("bookmark right edge = %v, want right edge of the padded bar", right)
	}

	visibleGroups = groups
	host.Frame(&woxui.DisplayList{}, frame)
	viewport := bounds("launcher-refinements-scroll-viewport")
	if viewport.X+viewport.Width >= bookmark.X {
		t.Fatalf("filter viewport %v overlaps bookmark %v", viewport, bookmark)
	}
	first := bounds(RefinementGroupKey(groups[0].ID))
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: viewport.X + 5, Y: viewport.Y + 5}, Scroll: woxui.Point{X: -40}})
	host.Frame(&woxui.DisplayList{}, frame)
	if after := bounds(RefinementGroupKey(groups[0].ID)); after.X >= first.X {
		t.Fatalf("filter did not scroll left, before %v, after %v", first, after)
	}
	if after := bounds("refinement-default"); after != bookmark {
		t.Fatalf("bookmark moved from %v to %v after adding and scrolling filters", bookmark, after)
	}
	position := woxui.Point{X: bookmark.X + bookmark.Width/2, Y: bookmark.Y + bookmark.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: position, Button: woxui.PointerButtonPrimary})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: position, Button: woxui.PointerButtonPrimary})
	if !clicked {
		t.Fatal("bookmark must remain clickable while filters overflow")
	}
}

func TestRefinementToggleTracksHoverAcrossClearAction(t *testing.T) {
	queryText := woxui.Color{R: 230, G: 235, B: 240, A: 48}
	toggle := RefinementToggle(RefinementsProps{
		DefaultLabel: "Filters", Theme: woxcomponent.Theme{QueryText: queryText}, OnToggle: func() {},
	}).(woxwidget.Stateful)
	gesture := toggle.CreateState().Build(woxwidget.StateContext{}, toggle.Widget).(woxwidget.Gesture)
	if gesture.OnTap == nil || gesture.OnHoverAt == nil || !gesture.CoverHover {
		t.Fatalf("refinement toggle gesture = tap %v hover %v, want subtree hover tracking", gesture.OnTap != nil, gesture.OnHoverAt != nil)
	}
}

func TestRefinementToggleForwardsHotkeyTooltip(t *testing.T) {
	var gotInside bool
	var gotText string
	toggle := RefinementToggle(RefinementsProps{
		DefaultLabel: "Filters", Tooltip: "Filter search results (Ctrl+F)",
		Theme:    woxcomponent.Theme{QueryText: woxui.Color{R: 230, G: 235, B: 240, A: 48}},
		OnToggle: func() {},
		OnTooltip: func(inside bool, text string, _ woxui.Rect) {
			gotInside = inside
			gotText = text
		},
	}).(woxwidget.Stateful)
	gesture := toggle.CreateState().Build(woxwidget.StateContext{}, toggle.Widget).(woxwidget.Gesture)
	body := gesture.Child.(woxwidget.Container).Child.(woxwidget.Container).Child.(woxwidget.Gesture)
	body.OnHoverAt(true, woxui.Rect{Width: 80, Height: 26})
	if !gotInside || gotText != "Filter search results (Ctrl+F)" {
		t.Fatalf("refinement tooltip = inside %v text %q, want hover with hotkey hint", gotInside, gotText)
	}
}

func TestRefinementToggleEllipsizesSummaryAndShowsFullTextOnHover(t *testing.T) {
	// A fractional advance must still fit after the layout subtracts the insets, icon and gap.
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		padding, gap, icon := refinementToggleHorizontalMetrics(density)
		for _, label := range []string{"Folders", "Folder", "Files", "文件夹"} {
			p := RefinementsProps{SummaryLabels: []string{label}, DensityScale: density}
			available := RefinementToggleWidth(p) - padding.Left - padding.Right - icon - gap
			measured := refinementTextWidth(nil, label, refinementSummaryStyle(density))
			if available < measured || available >= measured+1 {
				t.Errorf("%q at density %g: available %g, want a snug fit for %g", label, density, available, measured)
			}
		}
	}

	const shortcut = "Filter search results (Ctrl+F)"
	var tooltip string
	props := RefinementsProps{
		SummaryLabels: []string{"entretenimiento", "China", "中文广播"}, DefaultLabel: "Filters", DensityScale: 1.25, Tooltip: shortcut,
		OnTooltip: func(_ bool, text string, _ woxui.Rect) { tooltip = text },
	}
	toggle := RefinementToggle(props).(woxwidget.Stateful)
	gesture := toggle.CreateState().Build(woxwidget.StateContext{}, toggle.Widget).(woxwidget.Gesture)
	button := gesture.Child.(woxwidget.Container).Child.(woxwidget.Container)
	if button.Width != scaledLauncherSize(192, 1.25) {
		t.Fatalf("button width = %v, want the scaled maximum", button.Width)
	}
	body := button.Child.(woxwidget.Gesture)
	content := body.Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	padding, gap, iconSize := refinementToggleHorizontalMetrics(props.DensityScale)
	budget := button.Width - padding.Left - padding.Right - gap - iconSize
	layout := content.Children[1].(woxwidget.Flexible).Child.(woxwidget.LayoutBuilder)
	parts := layout.Build(woxui.Size{Width: budget, Height: button.Height}).(woxwidget.Flex).Children
	if len(parts) != 5 {
		t.Fatalf("got %d parts, want three values and two separators", len(parts))
	}
	total := float32(0)
	for i, part := range parts {
		label := part.(woxwidget.TextBlock)
		total += label.Width
		if i%2 != 0 {
			continue
		}
		fullWidth := refinementTextWidth(nil, label.Value, label.Style)
		if label.Value != props.SummaryLabels[i/2] || !label.HardEllipsis || label.MaxLines != 1 ||
			(i == 0 && label.Width >= fullWidth) || (i > 0 && label.Width != fullWidth) {
			t.Fatalf("button label %d = %#v, want only the long value truncated", i/2, label)
		}
	}
	if total > budget+0.01 {
		t.Fatalf("summary width = %v, exceeds text budget %v", total, budget)
	}
	body.OnHoverAt(true, woxui.Rect{Width: button.Width, Height: button.Height})
	if tooltip != strings.Join(props.SummaryLabels, ", ")+"\n"+shortcut {
		t.Fatalf("tooltip = %q, want the full summary and shortcut", tooltip)
	}
}

func TestRefinementToggleOverlaysClearActionOnHover(t *testing.T) {
	const clearKey woxwidget.Key = "query-refinements-clear"
	var toggled, cleared int
	var tooltip string
	props := RefinementsProps{
		SummaryLabels: []string{"music", "Chinese"}, ClearLabel: "Clear all filters", DensityScale: 1.1,
		OnToggle: func() { toggled++ }, OnClear: func() { cleared++ },
		OnTooltip: func(inside bool, text string, _ woxui.Rect) {
			if inside {
				tooltip = text
			}
		},
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return RefinementToggleBoundary(props) })
	defer host.Dispose()
	host.AttachServices(&queryPointerHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 220, Height: 44}, PixelSize: woxui.PixelSize{Width: 330, Height: 66}, Scale: 1.5}
	render := func() int {
		display := &woxui.DisplayList{}
		host.Frame(display, frame)
		return display.ImageDrawCount()
	}
	center := func(bounds woxui.Rect) woxui.Point {
		return woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
	}
	click := func(position woxui.Point) {
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: position, Button: woxui.PointerButtonPrimary})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: position, Button: woxui.PointerButtonPrimary})
	}
	idleIcons := render()
	body, _ := host.BoundsForKey("query-refinements-toggle")
	clear, found := host.BoundsForKey(clearKey)
	if !found || clear.X <= body.X || clear.X+clear.Width > body.X+body.Width {
		t.Fatalf("clear button %v must overlap the right side of the summary %v", clear, body)
	}
	withoutClear := props
	withoutClear.ClearLabel = ""
	if body.Width != RefinementToggleWidth(withoutClear) {
		t.Fatalf("summary width = %v, want no space reserved for clear", body.Width)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: center(body)})
	if icons := render(); icons != idleIcons+1 {
		t.Fatalf("hover drew %d icons, want one more than idle (%d)", icons, idleIcons)
	}
	if after, _ := host.BoundsForKey(clearKey); after != clear {
		t.Fatalf("clear button moved on hover from %v to %v", clear, after)
	}
	if after, _ := host.BoundsForKey("query-refinements-toggle"); after != body {
		t.Fatalf("summary bounds moved on hover from %v to %v", body, after)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerLeave})
	if icons := render(); icons != idleIcons {
		t.Fatalf("pointer leave drew %d icons, want idle count %d", icons, idleIcons)
	}
	click(center(clear)) // The same spot belongs to the summary while the glyph is hidden.
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: center(clear)})
	render()
	click(center(clear))
	if toggled != 1 || cleared != 1 || tooltip != props.ClearLabel {
		t.Fatalf("toggle calls = %d, clear calls = %d, tooltip = %q", toggled, cleared, tooltip)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerLeave})
	host.ClearFocus()
	if render() != idleIcons {
		t.Fatal("clear button must hide when pointer and focus leave")
	}
	if !host.FocusAutomationID(string(clearKey)) || render() != idleIcons+1 ||
		!host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || cleared != 2 {
		t.Fatal("keyboard focus must reveal the clear button and Enter must activate it")
	}
	props.SummaryLabels = nil
	render()
	if _, found := host.BoundsForKey(clearKey); found {
		t.Fatal("clear button remained available with no active filters")
	}
	props.SummaryLabels = []string{"Chinese"}
	if icons := render(); icons != idleIcons {
		t.Fatalf("new filter drew %d icons without hover, want idle count %d", icons, idleIcons)
	}
}

func TestRefinementBoundaryEqualCoversAllFields(t *testing.T) {
	woxwidget.AssertEqualCoversAllFields(t, RefinementOption{})
	woxwidget.AssertEqualCoversAllFields(t, RefinementGroup{})
	woxwidget.AssertEqualCoversAllFields(t, RefinementsProps{})
}

// TestRefinementOptionTransparentStates verifies selected and hover fallbacks cannot replace authored transparency.
func TestRefinementOptionTransparentStates(t *testing.T) {
	transparent := woxui.Color{}
	theme := woxcomponent.Theme{
		ResultTitle: woxui.Color{R: 255, A: 255}, ActionSelected: woxui.Color{G: 255, A: 255},
		RefinementItemFontColor: &transparent, RefinementItemBackgroundColor: &transparent,
		RefinementItemHoverBackgroundColor: &transparent, RefinementItemActiveFontColor: &transparent,
		RefinementItemActiveBackgroundColor: &transparent, RefinementItemActiveHoverBackgroundColor: &transparent,
	}
	for _, selected := range []bool{false, true} {
		view, _ := refinementOption(RefinementOption{Value: "all", Selected: selected}, theme, nil, 1)
		stateful := view.(woxwidget.Stateful)
		state := stateful.CreateState()
		for _, hovered := range []bool{false, true} {
			gesture := state.Build(woxwidget.StateContext{}, stateful.Widget).(woxwidget.Gesture)
			gesture.OnHoverAt(hovered, woxui.Rect{})
			gesture = state.Build(woxwidget.StateContext{}, stateful.Widget).(woxwidget.Gesture)
			container := gesture.Child.(woxwidget.Container)
			label := container.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[0].(woxwidget.Text)
			if container.Color.A != 0 || label.Color.A != 0 {
				t.Fatal("refinement option lost explicit transparency")
			}
		}
	}
}

func refinementScroll(t *testing.T, view woxwidget.Widget) (woxcomponent.ScrollViewProps, woxwidget.Widget) {
	t.Helper()
	switch typed := view.(type) {
	case woxwidget.Stateful:
		props := typed.Widget.(woxcomponent.ScrollViewProps)
		return props, props.Content
	case woxwidget.Gesture:
		scroll := typed.Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
		return woxcomponent.ScrollViewProps{Width: scroll.Width, ContentWidth: scroll.ContentWidth, Horizontal: scroll.Horizontal}, scroll.Child
	default:
		t.Fatalf("refinement scroll = %T, want WoxScrollView", view)
		return woxcomponent.ScrollViewProps{}, nil
	}
}

// Opening the bar moves selected values into their controls without losing the clear action.
func TestRefinementExpandedToggleKeepsSelection(t *testing.T) {
	p := RefinementsProps{SummaryLabels: []string{"Unrealized P/L ↓"}, DefaultLabel: "Filters", ClearLabel: "Clear", Open: true}
	label := refinementSummaryView(p, woxui.Color{}, 26).(woxwidget.TextBlock)
	if label.Value != "Filters" || RefinementToggleWidth(p) != RefinementToggleWidth(RefinementsProps{DefaultLabel: "Filters"}) {
		t.Fatal("expanded toggle repeated the selected value")
	}
	cleared := false
	p.OnClear = func() { cleared = true }
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return RefinementToggleBoundary(p) })
	defer host.Dispose()
	host.AttachServices(&queryPointerHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 240, Height: 44}, Scale: 1, PixelSize: woxui.PixelSize{Width: 240, Height: 44}})
	if !host.FocusAutomationID("query-refinements-clear") || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || !cleared {
		t.Fatal("expanded toggle lost keyboard clearing")
	}
	p.Open = false
	if label := refinementSummaryView(p, woxui.Color{}, 26).(woxwidget.TextBlock); label.Value != p.SummaryLabels[0] {
		t.Fatal("collapsed summary did not restore selected value")
	}
}

// A lone dropdown uses spare space and drops only its visual shortcut under pressure.
func TestRefinementDropdownFitsSelectionBeforeShortcut(t *testing.T) {
	var hint string
	g := RefinementGroup{ID: "sort", Title: "Sort", Current: "Unrealized P/L (highest first)", Hotkey: "Ctrl+S"}
	p := RefinementsProps{Width: 760, Height: 44, Groups: []RefinementGroup{g}, OnTooltip: func(_ bool, text string, _ woxui.Rect) { hint = text },
		Theme: woxcomponent.Theme{ResultTitle: woxui.Color{R: 255, A: 255}, ResultSubtitle: woxui.Color{G: 255, A: 255}}}
	build := func() (woxwidget.Gesture, []woxwidget.Widget) {
		t.Helper()
		bar := RefinementsView(p).(woxwidget.Container)
		scroll, content := refinementScroll(t, bar.Child)
		if scroll.ContentWidth > scroll.Width+0.01 {
			t.Fatalf("unexpected overflow: %+v", scroll)
		}
		control := content.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
		if control.Label != "Sort · "+g.Current || control.Description != g.Hotkey {
			t.Fatalf("incomplete accessible label: %+v", control)
		}
		state := control.Child.(woxwidget.Focusable).Child.(woxwidget.Stateful)
		gesture := state.CreateState().Build(woxwidget.StateContext{}, state.Widget).(woxwidget.Gesture)
		return gesture, gesture.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children
	}
	_, wide := build()
	prefix, value := wide[1].(woxwidget.TextBlock), wide[2].(woxwidget.TextBlock)
	if prefix.Color != p.Theme.ResultSubtitle || value.Color != p.Theme.ResultTitle || value.Style.Weight != woxui.FontWeightMedium || value.Width < refinementTextWidth(nil, g.Current, value.Style) {
		t.Fatalf("title and value styles or widths: %+v %+v", prefix, value)
	}
	p.Width = measureRefinementDropdown(g, p).labelWidth + 38 + 16 + 2
	gesture, compact := build()
	if len(compact) != len(wide)-2 || compact[2].(woxwidget.TextBlock).Width < refinementTextWidth(nil, g.Current, value.Style) {
		t.Fatalf("shortcut must give way before the value: wide %v, compact %v, width %v", len(wide), len(compact), compact[2].(woxwidget.TextBlock).Width)
	}
	gesture.OnHoverAt(true, woxui.Rect{})
	if !strings.Contains(hint, g.Current) || !strings.Contains(hint, g.Hotkey) {
		t.Fatalf("missing label or shortcut: %q", hint)
	}
	p.Width = 190
	_, narrow := build()
	if text := narrow[2].(woxwidget.TextBlock); !text.HardEllipsis || text.Width >= value.Width {
		t.Fatal("long value should ellipsize in a narrow window")
	}
}

// Exercise layout constraints across densities with mixed-script selections.
func TestRefinementBarResponsiveLayout(t *testing.T) {
	for _, scale := range []float32{.9, 1, 1.1, 1.2} {
		p := RefinementsProps{DensityScale: scale, Height: scaledLauncherSize(44, scale), DefaultButton: &RefinementDefaultButtonProps{Label: "Save", Hotkey: "Cmd+Shift+D"},
			Groups: []RefinementGroup{{ID: "sort", Title: "排序", Current: "持仓收益率 ↓", Hotkey: "Cmd+S"}, {ID: "market", Title: "Market", Current: "All exchanges in the United States", Hotkey: "Cmd+M"}}}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return RefinementsBoundary(p) })
		host.AttachServices(&queryPointerHostServices{})
		for _, width := range []float32{800, 490, 220, 800} {
			p.Width = width
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: p.Height}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: int(p.Height * 1.5)}})
			if diagnostics := host.Snapshot().Diagnostics; len(diagnostics) > 0 {
				t.Fatalf("width %.0f density %.1f: %+v", width, scale, diagnostics)
			}
			bookmark, _ := host.BoundsForKey("refinement-default")
			viewport, scrolls := host.BoundsForKey("launcher-refinements-scroll-viewport")
			if !scrolls {
				viewport, _ = host.BoundsForKey(RefinementGroupKey("market"))
			}
			if viewport.Width <= 0 || viewport.X+viewport.Width >= bookmark.X {
				t.Fatalf("viewport %+v overlaps bookmark %+v", viewport, bookmark)
			}
		}
		host.Dispose()
	}
}
