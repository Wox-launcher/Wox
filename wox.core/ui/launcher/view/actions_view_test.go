package view

import (
	"strconv"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestActionsBoundaryEqualCoversAllFields(t *testing.T) {
	woxwidget.AssertEqualCoversAllFields(t, ActionItem{})
	woxwidget.AssertEqualCoversAllFields(t, ActionsProps{})
	woxwidget.AssertEqualCoversAllFields(t, actionSearchProps{})
}

type actionSearchHostServices struct{}

// Small lists skip scrollbar State once their content extent is known.
func actionScrollProps(list woxwidget.Widget) woxcomponent.ScrollViewProps {
	if stateful, ok := list.(woxwidget.Stateful); ok {
		return stateful.Widget.(woxcomponent.ScrollViewProps)
	}
	scroll := list.(woxwidget.Gesture).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.ScrollView)
	return woxcomponent.ScrollViewProps{
		Width: scroll.Width, Height: scroll.Height, ContentHeight: scroll.ContentHeight,
		KeepVisible: scroll.KeepVisible, Content: scroll.Child,
	}
}

type actionDamageHostServices struct {
	actionSearchHostServices
	fullInvalidations int
}

func (s *actionDamageHostServices) Invalidate() error {
	s.fullInvalidations++
	return nil
}

// Filtering must not turn scroll geometry updates into a full-window invalidation.
func TestActionFilterGeometryStaysLocal(t *testing.T) {
	items := []ActionItem{{ID: "execute", Index: 0, Label: "Execute"}, {ID: "shortcut", Index: 1, Label: "Add shortcut"}}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		panel, _, _ := ActionsView(ActionsProps{
			Window: &woxui.Window{}, WindowWidth: 800, WindowHeight: 600, DensityScale: 1,
			ActionPadding: woxwidget.UniformInsets(10), Items: items,
		})
		return panel
	})
	defer host.Dispose()
	services := &actionDamageHostServices{}
	host.AttachServices(services)
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 800, Height: 600}, PixelSize: woxui.PixelSize{Width: 2000, Height: 1500}, Scale: 2.5}
	for range 3 {
		host.Frame(&woxui.DisplayList{}, frame)
	}
	for _, filtered := range [][]ActionItem{items[:1], nil, items} {
		items = filtered
		services.fullInvalidations = 0
		if !host.InvalidateKey("action-panel-surface") {
			t.Fatal("action panel is not mounted")
		}
		for range 3 {
			host.Frame(&woxui.DisplayList{}, frame)
		}
		if services.fullInvalidations != 0 {
			t.Fatalf("filter with %d rows triggered %d full-window invalidations", len(items), services.fullInvalidations)
		}
	}
}

func (actionSearchHostServices) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	return woxui.TextMetrics{Size: woxui.Size{Width: float32(len([]rune(text))) * max(style.Size/2, 1), Height: max(style.Size, 1)}}, nil
}
func (actionSearchHostServices) Invalidate() error { return nil }
func (actionSearchHostServices) InvalidateRect(woxui.Rect) error {
	return nil
}
func (actionSearchHostServices) SetTextInputState(woxui.TextInputState) error { return nil }
func (actionSearchHostServices) SetPointerCursor(woxui.PointerCursor) error   { return nil }
func (actionSearchHostServices) UpdateAccessibility(woxui.AccessibilityTree, woxui.AccessibilityActionHandler) error {
	return nil
}

func TestActionSearchBoundaryVerifyPasses(t *testing.T) {
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return actionSearchBoundary(actionSearchProps{
			Width: 300, Height: 40, Window: &woxui.Window{},
			Style: woxui.TextStyle{Size: 14}, Padding: woxwidget.Insets{Left: 37}, IconSize: 16, Hint: "Search actions...",
		})
	})
	host.AttachServices(actionSearchHostServices{})
	if err := host.SetRepaintDebugMode(woxwidget.RepaintDebugVerify); err != nil {
		t.Fatal(err)
	}
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 40}, PixelSize: woxui.PixelSize{Width: 300, Height: 40}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	host.Frame(&woxui.DisplayList{}, frame)
	if diagnostics := host.Snapshot().Diagnostics; len(diagnostics) != 0 {
		t.Fatalf("action search verify diagnostics = %v", diagnostics)
	}
}

func TestActionsEmptyStateCentersMessageWithoutRepeatingSearchIcon(t *testing.T) {
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{}, ActionHeader: woxui.Color{A: 255}, NoMatchesLabel: "No matches",
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	panel := view.Child.(woxwidget.Container)
	content := panel.Child.(woxwidget.Flex)
	actionList := actionScrollProps(content.Children[2])
	empty := actionList.Content.(woxwidget.Flex).Children[0].(woxwidget.Align)
	if empty.Horizontal != 0.5 || empty.Vertical != 0.5 || empty.Width != ActionPanelContentWidth || empty.Height != ActionRowHeight {
		t.Fatalf("empty state geometry = %+v, want centered %vx%v slot", empty, ActionPanelContentWidth, ActionRowHeight)
	}
	if message, ok := empty.Child.(woxwidget.Text); !ok || message.Value != "No matches" {
		t.Fatalf("empty state message = %#v, want No matches", empty.Child)
	}
}

func TestActionPanelIsFloatingSurfaceTintedByTheme(t *testing.T) {
	theme := woxcomponent.Theme{
		ActionBackground:      woxui.Color{R: 22, G: 22, B: 26, A: 56},
		ActionBorder:          woxui.Color{R: 70, G: 160, B: 120, A: 100},
		ActionBorderWidth:     2,
		ActionContainerRadius: 9,
		PreviewSplit:          woxui.Color{R: 255, G: 255, B: 255, A: 40},
	}
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10), ActionQueryRadius: 9,
		Theme: theme,
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	panel := view.Child.(woxwidget.Container)
	if !panel.Floating || panel.Color != theme.ActionBackground || panel.BorderColor != theme.ActionBorder || panel.BorderWidth != 2 || panel.Radius != 9 {
		t.Fatalf("action panel surface = %#v, want a floating surface whose tint and edge come straight from the theme", panel)
	}
}

// TestActionPanelIndependentRadii separates panel, result row, and query geometry.
func TestActionPanelIndependentRadii(t *testing.T) {
	for _, radius := range []float32{0, 12} {
		view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
			WindowWidth: 600, WindowHeight: 600, DensityScale: 1.5, ActionQueryRadius: 4,
			Theme: woxcomponent.Theme{ActionContainerRadius: radius, ActionItemRadius: 6},
			Items: []ActionItem{{ID: "open", Label: "Open"}},
		}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
		panel := view.Child.(woxwidget.Container)
		rows := actionScrollProps(panel.Child.(woxwidget.Flex).Children[2]).Content.(woxwidget.Flex).Children
		row := rows[0].(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container)
		if panel.Radius != radius || row.Radius != 6 {
			t.Fatalf("panel=%v row=%v", panel.Radius, row.Radius)
		}
	}
}

func TestActionHeaderCentersLabel(t *testing.T) {
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{}, ActionHeader: woxui.Color{A: 255}, HeaderLabel: "操作",
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	panel := view.Child.(woxwidget.Container)
	header := panel.Child.(woxwidget.Flex).Children[0].(woxwidget.Align)
	if header.Width != ActionPanelContentWidth || header.Height != ActionHeaderHeight || header.Vertical != 0.5 {
		t.Fatalf("action header slot = %#v, want a full-width centered %v-high slot", header, ActionHeaderHeight)
	}
	label := header.Child.(woxwidget.TextBlock)
	if label.Style.Size != 12 {
		t.Fatalf("action header font size = %v, want 12", label.Style.Size)
	}
	if label.Height != ActionHeaderHeight || label.LineHeight != ActionHeaderHeight || label.AlignmentY != 0.5 || label.Value != "操作" {
		t.Fatalf("action header label = %#v, want an 18px optically centered line", label)
	}
}

func TestActionFilterUsesReadableTypeWithoutChangingGeometry(t *testing.T) {
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		FilterHint: "Search menu...", ActionHeader: woxui.Color{A: 255},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	panel := view.Child.(woxwidget.Container)
	searchSlot := panel.Child.(woxwidget.Flex).Children[3].(woxwidget.Container)
	searchBoundary := searchSlot.Child.(woxwidget.Boundary[actionSearchProps])
	search := searchBoundary.Props
	content := searchBoundary.Build(search).(woxwidget.Stack)
	field := content.Children[0].Child.(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
	glyph := content.Children[1].Child.(woxwidget.Align)
	if _, ok := glyph.Child.(woxwidget.Image); !ok {
		t.Fatalf("search field glyph = %T, want the shared search image", glyph.Child)
	}
	if field.Label != "Search menu..." || field.Hint != field.Label || !field.Autofocus || field.Width != searchSlot.Width {
		t.Fatal("the full search slot must stay focused and expose its localized hint")
	}
	if field.Padding.Left != 37 || glyph.Width != 22 || glyph.Horizontal != .5 || glyph.Vertical != .5 || field.Theme.TextSecondary.A >= 255 {
		t.Fatal("search guidance must align with the row icon and text columns and stay secondary")
	}
	if searchSlot.Height != ActionSearchHeight || search.Height != 40 {
		t.Fatalf("action filter geometry = slot %v input %v, want %v and 40", searchSlot.Height, search.Height, ActionSearchHeight)
	}
	if search.Style.Size != woxcomponent.ActionFilterFontSize {
		t.Fatalf("action filter font size = %v, want shared size %v", search.Style.Size, woxcomponent.ActionFilterFontSize)
	}
	if search.Style.Size != 13 {
		t.Fatalf("action filter font size = %v, want readable 13px type", search.Style.Size)
	}
}

func TestActionPanelMaxHeightClearsQueryAndBottomInset(t *testing.T) {
	bottomOffset := ActionPanelBottomOffset(10)
	got := ActionPanelMaxHeight(600, 80, 40, bottomOffset)
	want := float32(600 - 80 - 40 - bottomOffset - ActionPanelTopGap)
	if got != want {
		t.Fatalf("max panel height = %v, want %v so a bottom-anchored search box clears the query", got, want)
	}
}

// TestActionPanelClampedHeightKeepsSearchVisible covers a work-area-limited launcher.
func TestActionPanelClampedHeightKeepsSearchVisible(t *testing.T) {
	props := ActionsProps{
		WindowWidth: 800, WindowHeight: 400, QueryHeight: 80, ToolbarHeight: 40,
		ActionPadding: woxwidget.UniformInsets(10), BottomOffset: 20,
		Items: make([]ActionItem, MaxVisibleActions),
	}
	_, _, panelHeight, listHeight := actionPanelGeometry(props)
	if want := ActionPanelMaxHeight(400, 80, 40, 20); panelHeight != want {
		t.Fatalf("panel height = %v, want %v", panelHeight, want)
	}
	if listHeight >= ActionPanelListHeight(props.Items) || listHeight+ActionPanelBaseHeight(props.ActionPadding) != panelHeight {
		t.Fatalf("list height %v does not reserve search chrome inside panel height %v", listHeight, panelHeight)
	}
}

func TestActionPanelListHeightIncludesGroupHeader(t *testing.T) {
	items := []ActionItem{
		{ID: "feedback"}, {ID: "guide"}, {Kind: ActionItemKindGroupHeader, ID: "community", Label: "Community"}, {ID: "reddit"},
	}
	got := ActionPanelListHeight(items)
	want := float32(3*ActionRowHeight + ActionGroupHeaderHeight)
	if got != want {
		t.Fatalf("group header list height = %v, want %v", got, want)
	}
}

func TestActionGroupHeaderIsNotInteractive(t *testing.T) {
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{}, ActionHeader: woxui.Color{A: 255},
		Items: []ActionItem{{ID: "guide", Label: "Guide"}, {Kind: ActionItemKindGroupHeader, ID: "community", Label: "Community"}, {ID: "reddit", Label: "Reddit"}},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	panel := view.Child.(woxwidget.Container)
	actionList := actionScrollProps(panel.Child.(woxwidget.Flex).Children[2])
	rows := actionList.Content.(woxwidget.Flex).Children
	if len(rows) != 3 {
		t.Fatalf("row count = %d, want action, header, action", len(rows))
	}
	if _, ok := rows[1].(woxwidget.Align); !ok {
		t.Fatalf("group header = %#v, want a non-interactive align slot", rows[1])
	}
	label := rows[1].(woxwidget.Align).Child.(woxwidget.TextBlock)
	if label.Style.Size != 11 || label.Style.Weight != woxui.FontWeightMedium || label.Color != (woxui.Color{A: 255}) || rows[1].(woxwidget.Align).Vertical <= .5 {
		t.Fatalf("group header = %#v, want a compact label closer to the following actions", label)
	}
}

func TestActionPanelListHeightIncludesVisibleGroupDivider(t *testing.T) {
	items := []ActionItem{
		{ID: "copy"}, {ID: "keyword"}, {Kind: ActionItemKindSeparator}, {ID: "pin"}, {ID: "reset"},
	}
	got := ActionPanelListHeight(items)
	want := float32(4*ActionRowHeight + ActionGroupDividerHeight)
	if got != want {
		t.Fatalf("grouped list height = %v, want %v", got, want)
	}
}

func TestActionPanelListHeightOmitsDividerBelowFold(t *testing.T) {
	items := make([]ActionItem, 0, MaxVisibleActions+2)
	for index := 0; index < MaxVisibleActions; index++ {
		items = append(items, ActionItem{ID: "plugin"})
	}
	items = append(items, ActionItem{Kind: ActionItemKindSeparator}, ActionItem{ID: "pin"})
	if got := ActionPanelListHeight(items); got != float32(MaxVisibleActions*ActionRowHeight) {
		t.Fatalf("below-fold divider height = %v, want %v action rows", got, MaxVisibleActions)
	}
}

func TestActionGroupDividerGeometry(t *testing.T) {
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{PreviewSplit: woxui.Color{A: 255}},
		Items: []ActionItem{{ID: "copy", Label: "Copy"}, {Kind: ActionItemKindSeparator}, {ID: "pin", Label: "Pin"}},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	panel := view.Child.(woxwidget.Container)
	actionList := actionScrollProps(panel.Child.(woxwidget.Flex).Children[2])
	if actionList.Height != float32(2*ActionRowHeight+ActionGroupDividerHeight) {
		t.Fatalf("grouped list slot = %v, want two rows plus a %v divider", actionList.Height, ActionGroupDividerHeight)
	}
	rows := actionList.Content.(woxwidget.Flex).Children
	if len(rows) != 3 {
		t.Fatalf("grouped row count = %d, want action, divider, action", len(rows))
	}
	divider, ok := rows[1].(woxwidget.Align)
	if !ok || divider.Height != ActionGroupDividerHeight || divider.Vertical != 0.5 {
		t.Fatalf("group divider = %#v, want a %v-high title-divider slot", rows[1], ActionGroupDividerHeight)
	}
	line, ok := divider.Child.(woxwidget.Container)
	if !ok || line.Height != 1 || line.Color.A != 255 {
		t.Fatalf("group divider line = %#v, want a 1px PreviewSplit hairline", divider.Child)
	}
	gap, ok := panel.Child.(woxwidget.Flex).Children[1].(woxwidget.Container)
	if !ok || gap.Height != ActionHeaderGap || gap.Color.A != 0 || gap.Child != nil {
		t.Fatalf("title separator = %#v, want an empty %v-high gap without a hairline", panel.Child.(woxwidget.Flex).Children[1], ActionHeaderGap)
	}
}

func TestActionGroupDividerIsNotInteractive(t *testing.T) {
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{},
		Items: []ActionItem{{ID: "copy", Label: "Copy"}, {Kind: ActionItemKindSeparator}, {ID: "pin", Label: "Pin"}},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	rows := actionScrollProps(view.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2]).Content.(woxwidget.Flex).Children
	if _, ok := rows[1].(woxwidget.Gesture); ok {
		t.Fatal("group divider used a gesture")
	}
	if semantics, ok := rows[1].(woxwidget.Semantics); ok {
		t.Fatalf("group divider semantics = %#v, want no action automation node", semantics)
	}
	if _, ok := rows[0].(woxwidget.Semantics); !ok {
		t.Fatalf("plugin action = %T, want a menu item", rows[0])
	}
}

func TestActionKeepVisibleAccountsForGroupDivider(t *testing.T) {
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{}, Selected: 1,
		Items: []ActionItem{{Index: 0, ID: "copy", Label: "Copy"}, {Kind: ActionItemKindSeparator}, {Index: 1, ID: "pin", Label: "Pin"}},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	actionList := actionScrollProps(view.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2])
	if actionList.KeepVisible == nil {
		t.Fatal("grouped selection did not request KeepVisible")
	}
	start := float32(ActionRowHeight + ActionGroupDividerHeight)
	if actionList.KeepVisible.Start != start || actionList.KeepVisible.End != start+ActionRowHeight {
		t.Fatalf("KeepVisible = %+v, want [%v, %v] after the group divider", actionList.KeepVisible, start, start+ActionRowHeight)
	}
}

// A selection crossing the fold must paint in the first frame, even across a divider.
func TestActionPanelPaintsSelectionOnFirstScrollFrame(t *testing.T) {
	highlight := woxui.Color{B: 255, A: 255}
	props := ActionsProps{
		WindowWidth: 400, WindowHeight: 500, DensityScale: 1,
		Theme: woxcomponent.Theme{ActionSelected: highlight}, FilterHint: "Search actions",
	}
	for i := 0; i < MaxVisibleActions+2; i++ {
		if i == MaxVisibleActions {
			props.Items = append(props.Items, ActionItem{Kind: ActionItemKindSeparator})
		}
		props.Items = append(props.Items, ActionItem{Index: i, ID: strconv.Itoa(i), Label: "Action " + strconv.Itoa(i)})
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		panel, _, _ := ActionsView(props)
		return panel
	})
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 400, Height: 500}, PixelSize: woxui.PixelSize{Width: 800, Height: 1000}, Scale: 2}
	renderer, err := woxui.NewSoftwareRenderer(frame.PixelSize.Width, frame.PixelSize.Height)
	if err != nil {
		t.Fatal(err)
	}
	// Sample the last visible row away from text and the scrollbar.
	const y = ActionHeaderHeight + ActionHeaderGap + MaxVisibleActions*ActionRowHeight - ActionRowHeight/2
	for selected := MaxVisibleActions - 1; selected <= MaxVisibleActions+1; selected++ {
		props.Selected = selected
		list := &woxui.DisplayList{}
		host.Frame(list, frame)
		list.TransformScene(frame.Scale, woxui.Point{})
		if err := renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		pixel := renderer.RGBA().RGBAAt(int(240*frame.Scale), int(y*frame.Scale))
		if woxui.Color(pixel) != highlight {
			t.Fatalf("selection %d: last visible row has pixel %v, want %v", selected, pixel, highlight)
		}
	}
}

func TestActionStillPointerDoesNotStealDefaultSelection(t *testing.T) {
	phase := 0
	selected := 0
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		if phase == 0 {
			return woxwidget.Gesture{ID: "placeholder", Child: woxwidget.Container{Width: 400, Height: 220}}
		}
		view, _, _ := ActionsView(ActionsProps{
			Window: &woxui.Window{}, WindowWidth: 600, WindowHeight: 600, DensityScale: 1,
			ActionPadding: woxwidget.UniformInsets(10), Theme: woxcomponent.Theme{}, Selected: selected,
			Items: []ActionItem{
				{Index: 0, ID: "result-execute-0", Label: "Execute"},
				{Index: 1, ID: "result-execute_background-1", Label: "Background"},
			},
			OnSelect: func(index int) { selected = index },
		})
		return view
	})
	host.AttachServices(actionSearchHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 400, Height: 220}, PixelSize: woxui.PixelSize{Width: 400, Height: 220}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	// Park the pointer where the second action row will appear after the panel opens.
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 170, Y: 84}})
	phase = 1
	host.Frame(&woxui.DisplayList{}, frame)
	if selected != 0 {
		t.Fatalf("opening under a still pointer selected %d, want the default action", selected)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 172, Y: 86}})
	if selected != 1 {
		t.Fatalf("pointer move selected %d, want the hovered action", selected)
	}
}

func TestActionRowUsesSelectedIconWithLabelColor(t *testing.T) {
	normal := &woxui.Image{Width: 1, Height: 1}
	selected := &woxui.Image{Width: 2, Height: 2}
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{}, Selected: 0,
		Items: []ActionItem{
			{Index: 0, ID: "copy", Label: "Copy Path", Icon: normal, SelectedIcon: selected},
			{Index: 1, ID: "open", Label: "Open", Icon: normal, SelectedIcon: selected},
		},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	rows := actionScrollProps(view.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2]).Content.(woxwidget.Flex).Children
	selectedIcon := rows[0].(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Image)
	if selectedIcon.Source != selected || selectedIcon.Width != 20 || selectedIcon.Height != 20 {
		t.Fatalf("selected action icon = %#v, want the selected-text tint", selectedIcon.Source)
	}
	idleIcon := rows[1].(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Image)
	if idleIcon.Source != normal || idleIcon.Width != 20 || idleIcon.Height != 20 {
		t.Fatalf("unselected action icon = %#v, want the default text tint", idleIcon.Source)
	}
}

func TestActionRowShowsScoreTextAsTail(t *testing.T) {
	tailColor := woxui.Color{R: 180, G: 180, B: 190, A: 255}
	selectedTail := woxui.Color{R: 255, G: 255, B: 255, A: 255}
	selectedActionText := woxui.Color{R: 24, G: 18, B: 42, A: 255}
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme:    woxcomponent.Theme{ResultTail: tailColor, SelectedTail: selectedTail, ActionSelectedText: selectedActionText},
		Selected: 0,
		Items: []ActionItem{
			{Index: 0, ID: "reset", Label: "Reset ranking", Icon: &woxui.Image{}, Tail: "+55"},
			{Index: 1, ID: "pin", Label: "Pin", Icon: &woxui.Image{}, Tail: "+8"},
		},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	rows := actionScrollProps(view.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2]).Content.(woxwidget.Flex).Children
	selectedRow := rows[0].(woxwidget.Semantics)
	if selectedRow.Label != "Reset ranking +55" {
		t.Fatalf("selected score semantics = %q, want the boost in the accessible label", selectedRow.Label)
	}
	selectedTailSlot := selectedRow.Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2].(woxwidget.Align)
	selectedTextWidth := actionPanelTailTextWidth(nil, "+55", woxcomponent.TailFontSize)
	if selectedTailSlot.Width != selectedTextWidth+15 || selectedTailSlot.Height != ActionRowHeight || selectedTailSlot.Vertical != 0.5 {
		t.Fatalf("selected score tail slot = %#v, want measured text in the trailing hotkey gutter", selectedTailSlot)
	}
	selectedContainer := selectedTailSlot.Child.(woxwidget.Container)
	if selectedContainer.Padding.Left != 10 || selectedContainer.Padding.Right != 5 {
		t.Fatalf("selected score tail inset = %#v, want the same 10/5 gutter as hotkeys", selectedContainer.Padding)
	}
	selectedText, ok := selectedContainer.Child.(woxwidget.Text)
	if !ok || selectedText.Value != "+55" || selectedText.Style.Size != woxcomponent.TailFontSize || selectedText.Color != selectedActionText {
		t.Fatalf("selected score tail = %#v, want +55 in ActionSelectedText at TailFontSize", selectedContainer.Child)
	}
	idleText := rows[1].(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2].(woxwidget.Align).Child.(woxwidget.Container).Child.(woxwidget.Text)
	if idleText.Value != "+8" || idleText.Color != tailColor {
		t.Fatalf("unselected score tail = %#v, want +8 in ResultTail", idleText)
	}
}

// Selection only changes the palette, keeping the title and shortcut in place.
func TestActionRowShortcutDensity(t *testing.T) {
	for _, scale := range []float32{.9, 1, 1.1, 1.2} {
		panel := buildActionsView(woxwidget.StateContext{}, ActionsProps{
			WindowWidth: 600, WindowHeight: 600, DensityScale: scale, ActionPadding: woxwidget.UniformInsets(10),
			Selected: 0, Items: []ActionItem{
				{Index: 0, ID: "first", Label: "First", HotkeyLabels: []string{"J", "K"}},
				{Index: 1, ID: "second", Label: "Second", HotkeyLabels: []string{"J", "K"}},
			},
		}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
		rows := actionScrollProps(panel.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2]).Content.(woxwidget.Flex).Children
		for i, row := range rows {
			slot := row.(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2].(woxwidget.Align)
			inset := slot.Child.(woxwidget.Container)
			chip := inset.Child.(woxwidget.Container)
			want := 2*scaledLauncherSize(20, scale) + scaledLauncherSize(4, scale)
			if chip.Width != want || slot.Width != want+inset.Padding.Left+inset.Padding.Right || slot.Vertical != .5 || chip.Height > slot.Height {
				t.Fatalf("scale %v row %d: shortcut %vx%v in slot %vx%v", scale, i, chip.Width, chip.Height, slot.Width, slot.Height)
			}
		}
	}
}

func TestActionRowShowsPluginIconAsTail(t *testing.T) {
	tail := &woxui.Image{Width: 18, Height: 18}
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{}, Items: []ActionItem{{ID: "settings", Label: "Open App settings", Icon: &woxui.Image{}, TailIcon: tail}},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	content := actionScrollProps(view.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2]).Content.(woxwidget.Flex).Children[0].(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(content.Children) != 3 {
		t.Fatalf("action row children = %d, want leading icon, label, and plugin tail", len(content.Children))
	}
	tailSlot := content.Children[2].(woxwidget.Align)
	if tailSlot.Width != ActionTailIconSize+15 || tailSlot.Height != ActionRowHeight || tailSlot.Vertical != 0.5 {
		t.Fatalf("plugin tail slot = %#v, want an 18px icon in the trailing hotkey gutter", tailSlot)
	}
	if image, ok := tailSlot.Child.(woxwidget.Container).Child.(woxwidget.Image); !ok || image.Source != tail || image.Width != ActionTailIconSize {
		t.Fatalf("plugin tail icon = %#v, want the authored plugin image", tailSlot.Child)
	}
}

func TestActionRowCentersSmallerBrandIconInLeadingSlot(t *testing.T) {
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{}, Items: []ActionItem{{ID: "reddit", Label: "Reddit", Icon: &woxui.Image{}, IconSize: ActionBrandIconSize}},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	content := actionScrollProps(view.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[2]).Content.(woxwidget.Flex).Children[0].(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	slot := content.Children[0].(woxwidget.Align)
	if slot.Width != 37 {
		t.Fatalf("brand icon slot width = %v, want the shared leading gutter", slot.Width)
	}
	centered := slot.Child.(woxwidget.Container).Child.(woxwidget.Align)
	if centered.Width != 22 || centered.Height != 22 || centered.Horizontal != 0.5 || centered.Vertical != 0.5 {
		t.Fatalf("brand icon centering = %#v", centered)
	}
	image := centered.Child.(woxwidget.Image)
	if image.Width != ActionBrandIconSize || image.Height != ActionBrandIconSize {
		t.Fatalf("brand glyph = %vx%v, want %v", image.Width, image.Height, ActionBrandIconSize)
	}
}

func TestActionRowCentersIconAndLabel(t *testing.T) {
	view := buildActionsView(woxwidget.StateContext{}, ActionsProps{
		WindowWidth: 600, WindowHeight: 600, DensityScale: 1, ActionPadding: woxwidget.UniformInsets(10),
		Theme: woxcomponent.Theme{}, Items: []ActionItem{{ID: "open", Label: "打开 系统命令 设置", Icon: &woxui.Image{}}},
	}, woxwidget.NewScrollController(0)).(woxwidget.Gesture)
	panel := view.Child.(woxwidget.Container)
	actionList := actionScrollProps(panel.Child.(woxwidget.Flex).Children[2])
	row := actionList.Content.(woxwidget.Flex).Children[0].(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container)
	content := row.Child.(woxwidget.Flex)
	if content.CrossAxisAlignment != woxwidget.CrossAxisCenter {
		t.Fatalf("action row alignment = %v, want vertical center", content.CrossAxisAlignment)
	}
	icon := content.Children[0].(woxwidget.Align)
	if icon.Height != ActionRowHeight || icon.Vertical != 0.5 || icon.Child.(woxwidget.Container).Padding.Top != 0 {
		t.Fatalf("action icon slot = %#v, want a full-height centered slot", icon)
	}
	label := content.Children[1].(woxwidget.Align).Child.(woxwidget.TextBlock)
	if label.Height != 18 || label.LineHeight != 18 || label.AlignmentY != 0.5 || label.Value != "打开 系统命令 设置" {
		t.Fatalf("action label slot = %#v, want an 18px optically centered line", label)
	}
}

// Scroll chrome occupies the themed right gutter without widening action rows or the filter.
func TestActionScrollbarUsesPanelGutter(t *testing.T) {
	for _, padding := range []float32{0, 10, 16} {
		for _, border := range []float32{0, 2, 6} {
			props := ActionsProps{
				WindowWidth: 600, WindowHeight: 600, DensityScale: 1,
				ActionPadding: woxwidget.UniformInsets(padding),
				Theme:         woxcomponent.Theme{ActionBorderWidth: border},
				Items:         []ActionItem{{ID: "open", Label: "Open", Tail: "Enter"}},
			}
			width, innerWidth, height, _ := actionPanelGeometry(props)
			panel := buildActionsView(woxwidget.StateContext{}, props, woxwidget.NewScrollController(0)).(woxwidget.Gesture).Child.(woxwidget.Container)
			content := panel.Child.(woxwidget.Flex)
			scroll := actionScrollProps(content.Children[2])
			row := scroll.Content.(woxwidget.Flex).Children[0].(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container)
			if panel.Width != width || panel.Height != height || row.Width != innerWidth || content.Children[3].(woxwidget.Container).Width != innerWidth {
				t.Fatalf("padding %v border %v changed panel or content geometry", padding, border)
			}
			wantInset := min(padding, max(float32(0), border-2))
			if panel.Padding.Right != wantInset || scroll.Width != innerWidth+padding-wantInset {
				t.Fatalf("padding %v border %v: scroll width %v, right inset %v", padding, border, scroll.Width, panel.Padding.Right)
			}
		}
	}
}

func TestActionGroupHeaderGeometryMatchesScrollExtentAcrossDensities(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.1} {
		props := ActionsProps{WindowWidth: 600, WindowHeight: 600, DensityScale: scale, Selected: 3,
			Items: []ActionItem{
				{Kind: ActionItemKindGroupHeader, Label: "Community"},
				{Kind: ActionItemKindInline, ID: "github", Index: 1, Label: "GitHub"},
				{Kind: ActionItemKindInline, ID: "reddit", Index: 2, Label: "Reddit"},
				{Kind: ActionItemKindInline, ID: "discord", Index: 3, Label: "Discord"},
			},
		}
		panel := buildActionsView(woxwidget.StateContext{}, props, woxwidget.NewScrollController(0)).(woxwidget.Gesture).Child.(woxwidget.Container)
		scroll := actionScrollProps(panel.Child.(woxwidget.Flex).Children[2])
		header := scroll.Content.(woxwidget.Flex).Children[0].(woxwidget.Align)
		if header.Height != ActionItemHeight(props.Items[0]) || scroll.ContentHeight != header.Height+ActionRowHeight || scroll.KeepVisible.Start != header.Height {
			t.Fatalf("density %v: header %v, content %v, selected offset %v", scale, header.Height, scroll.ContentHeight, scroll.KeepVisible.Start)
		}
		// Verify independent hit targets in logical units on a 150% display.
		selected := 0
		props.OnSelect = func(index int) { selected = index }
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			panel, _, _ := ActionsView(props)
			return panel
		})
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{
			Size: woxui.Size{Width: 600, Height: 600}, PixelSize: woxui.PixelSize{Width: 900, Height: 900}, Scale: 1.5,
		})
		right := float32(0)
		count := 0
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.Role != woxui.AccessibilityRoleMenuItem {
				continue
			}
			count++
			b := node.Bounds
			if node.AutomationID != "action-"+props.Items[count].ID || node.Selected != (count == props.Selected) ||
				b.Y != ActionHeaderHeight+ActionHeaderGap+ActionGroupHeaderHeight || b.X < right || b.Height != ActionRowHeight {
				t.Fatalf("density %v: incorrect inline target %d: %+v", scale, count, node)
			}
			right = b.X + b.Width
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}})
			if selected != count {
				t.Fatalf("hovering %s selected %d", node.Label, selected)
			}
		}
		host.Dispose()
		if count != 3 || right != ActionPanelContentWidth {
			t.Fatalf("density %v: %d community targets end at %v", scale, count, right)
		}
	}
}

// TestActionPanelFilterCannotGrow checks a divider entering the first eight actions.
func TestActionPanelFilterCannotGrow(t *testing.T) {
	unfiltered := make([]ActionItem, 10)
	unfiltered = append(unfiltered, ActionItem{Kind: ActionItemKindSeparator}, ActionItem{}, ActionItem{})
	props := ActionsProps{WindowWidth: 800, WindowHeight: 900, QueryHeight: 60, ToolbarHeight: 40, Items: unfiltered}
	_, _, original, _ := actionPanelGeometry(props)
	filtered := make([]ActionItem, 3)
	filtered = append(filtered, ActionItem{Kind: ActionItemKindSeparator})
	filtered = append(filtered, make([]ActionItem, 5)...)
	props.Items = filtered
	_, _, height, viewport := actionPanelGeometry(props)
	if height != original || viewport != 8*ActionRowHeight {
		t.Fatalf("filtered panel=%v viewport=%v, original=%v", height, viewport, original)
	}
	panel := buildActionsView(woxwidget.StateContext{}, props, woxwidget.NewScrollController(0)).(woxwidget.Gesture).Child.(woxwidget.Container)
	scroll := actionScrollProps(panel.Child.(woxwidget.Flex).Children[2])
	if scroll.Height != viewport || scroll.ContentHeight != viewport+ActionGroupDividerHeight {
		t.Fatalf("scroll height=%v content=%v, want the divider to overflow inside the list", scroll.Height, scroll.ContentHeight)
	}
	props.Items = []ActionItem{{}}
	_, _, shorter, _ := actionPanelGeometry(props)
	if shorter >= original {
		t.Fatal("a short filtered list should still shrink")
	}
	props.Items = unfiltered
	_, _, restored, _ := actionPanelGeometry(props)
	if restored != original {
		t.Fatalf("cleared panel=%v, want %v", restored, original)
	}
}
