package view

import (
	"reflect"
	"testing"

	"wox/common"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestLauncherQueryWiresClipboardAccessibilityActions(t *testing.T) {
	selectAll, copy, cut, paste := false, false, false, false
	query := launcherQueryEditable(LauncherQueryView(LauncherQueryProps{
		Height: 40, Enabled: true, State: woxui.TextEditingState{Text: "query"},
		OnSelectAll: func() error { selectAll = true; return nil },
		OnCopy:      func() error { copy = true; return nil },
		OnCut:       func() error { cut = true; return nil },
		OnPaste:     func() error { paste = true; return nil },
	}))
	if query.OnSelectAll == nil || query.OnCopy == nil || query.OnCut == nil || query.OnPaste == nil {
		t.Fatal("launcher query should expose clipboard handlers when wired")
	}
	_ = query.OnSelectAll()
	_ = query.OnCopy()
	_ = query.OnCut()
	_ = query.OnPaste()
	if !selectAll || !copy || !cut || !paste {
		t.Fatalf("clipboard handlers not invoked: selectAll=%v copy=%v cut=%v paste=%v", selectAll, copy, cut, paste)
	}
}

func TestLauncherQueryRemainsFocusableWithoutOwningFocus(t *testing.T) {
	query := launcherQueryEditable(LauncherQueryView(LauncherQueryProps{Height: 40, Focused: false, Enabled: true}))
	if query.Disabled {
		t.Fatal("unfocused query was disabled instead of remaining pointer-focusable")
	}
}

type queryPointerHostServices struct {
	pointerCursor woxui.PointerCursor
}

func (queryPointerHostServices) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	return woxui.TextMetrics{Size: woxui.Size{Width: float32(len([]rune(text))) * max(style.Size/2, 1), Height: max(style.Size, 1)}}, nil
}
func (queryPointerHostServices) Invalidate() error                            { return nil }
func (queryPointerHostServices) InvalidateRect(woxui.Rect) error              { return nil }
func (queryPointerHostServices) SetTextInputState(woxui.TextInputState) error { return nil }
func (s *queryPointerHostServices) SetPointerCursor(cursor woxui.PointerCursor) error {
	s.pointerCursor = cursor
	return nil
}
func (queryPointerHostServices) UpdateAccessibility(woxui.AccessibilityTree, woxui.AccessibilityActionHandler) error {
	return nil
}

func TestLauncherQueryDragAreaKeepsDefaultCursorWhileQueryChanges(t *testing.T) {
	textWidth := float32(40)
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return LauncherQueryBoundary(LauncherQueryProps{
			Width: 500, Height: 40, TextWidth: textWidth, Enabled: true,
			State: woxui.TextEditingState{Text: "query"},
		})
	})
	services := &queryPointerHostServices{}
	host.AttachServices(services)
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 500, Height: 40}, PixelSize: woxui.PixelSize{Width: 500, Height: 40}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 400, Y: 20}})
	if services.pointerCursor != woxui.PointerCursorDefault {
		t.Fatalf("drag hover cursor = %v, want default", services.pointerCursor)
	}

	textWidth = 70
	host.Frame(&woxui.DisplayList{}, frame)
	if services.pointerCursor != woxui.PointerCursorDefault {
		t.Fatalf("cursor after query change = %v, want default", services.pointerCursor)
	}

	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerLeave, Position: woxui.Point{X: 400, Y: 20}})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerEnter, Position: woxui.Point{X: 400, Y: 20}})
	if services.pointerCursor != woxui.PointerCursorDefault {
		t.Fatalf("cursor after leave/enter on drag area = %v, want default", services.pointerCursor)
	}
}

func TestLauncherQueryKeepsMinimumEditableAreaBeforeDragOverlay(t *testing.T) {
	tapped := false
	query := LauncherQueryView(LauncherQueryProps{
		Width: 500, Height: 40, TextWidth: 50, Enabled: true,
		OnTapEnd: func() { tapped = true },
	}).(woxwidget.Stack)
	dragArea := query.Children[1]
	if dragArea.Left != 350 {
		t.Fatalf("drag area left = %v, want 350", dragArea.Left)
	}
	dragGesture := dragArea.Child.(woxwidget.Gesture)
	if dragGesture.Cursor != woxui.PointerCursorDefault {
		t.Fatalf("drag area cursor = %v, want default", dragGesture.Cursor)
	}
	dragGesture.OnTap()
	if !tapped {
		t.Fatal("drag area tap did not request query focus")
	}
}

func TestLauncherQueryForwardsMultiClickSelection(t *testing.T) {
	doubleTaps, tripleTaps := 0, 0
	query := launcherQueryEditable(LauncherQueryView(LauncherQueryProps{
		Height: 40, Enabled: true, OnDoubleTapAt: func(woxui.Point) { doubleTaps++ }, OnTripleTapAt: func(woxui.Point) { tripleTaps++ },
	}))
	gesture := query.Child.(woxwidget.Gesture)
	gesture.OnDoubleTapAt(woxui.Point{X: 10})
	gesture.OnTripleTapAt(woxui.Point{X: 10})
	if doubleTaps != 1 || tripleTaps != 1 {
		t.Fatalf("query multi-click callbacks = double %d, triple %d, want 1 each", doubleTaps, tripleTaps)
	}
}

func TestLauncherQueryHorizontalOffsetFollowsFocusedCaret(t *testing.T) {
	props := LauncherQueryProps{Width: 100, CaretWidth: 240, Focused: true}
	if got := launcherQueryHorizontalOffset(props); got != 144 {
		t.Fatalf("focused overflow offset = %v, want 144 so the caret stays 4px from the right edge", got)
	}
	props.Focused = false
	if got := launcherQueryHorizontalOffset(props); got != 0 {
		t.Fatalf("unfocused overflow offset = %v, want 0 so the start stays visible", got)
	}
	props.Focused = true
	props.CaretWidth = 40
	if got := launcherQueryHorizontalOffset(props); got != 0 {
		t.Fatalf("short query offset = %v, want 0", got)
	}
}

func TestLauncherQueryOverflowKeepsCaretVisible(t *testing.T) {
	theme := woxcomponent.Theme{QueryText: woxui.Color{A: 255}, Cursor: woxui.Color{R: 255, A: 255}}
	props := LauncherQueryProps{
		Width: 100, Height: 34, LineHeight: 34, CaretHeight: 34, CaretWidth: 240, Focused: true,
		State: woxui.TextEditingState{Text: "long query text that overflows", Selection: woxui.TextSelection{Anchor: 30, Focus: 30}},
		Lines: []LauncherQueryLine{{Text: "long query text that overflows", TextWidth: 240}},
		Theme: theme,
	}
	bounds := woxui.Rect{X: 20, Width: 100, Height: 34}
	var actual, expected woxui.DisplayList
	expected.DrawText(props.Lines[0].Text, woxui.Rect{X: -124, Y: bounds.Y, Width: 244, Height: 34}, props.Style, theme.QueryText)
	expected.DrawCaret(woxui.Rect{X: 116, Y: bounds.Y, Width: 2, Height: 34}, theme.Cursor, true)
	launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&actual, bounds, true, true)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("overflow caret paint = %#v, want the caret at the visible right edge", actual)
	}

	var ime woxui.TextInputState
	props.OnTextInputState = func(state woxui.TextInputState) { ime = state }
	launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&woxui.DisplayList{}, bounds, true, true)
	if ime.CursorRect.X != 116 || ime.CursorRect.X < bounds.X || ime.CursorRect.X >= bounds.X+bounds.Width {
		t.Fatalf("IME caret = %#v, want a visible anchor at 116", ime.CursorRect)
	}
}

func TestLauncherQueryOverflowExposesVisibleCursorRect(t *testing.T) {
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return LauncherQueryView(LauncherQueryProps{
			Width: 100, Height: 34, LineHeight: 34, CaretHeight: 34, CaretWidth: 240, Focused: true, Enabled: true,
			State: woxui.TextEditingState{Text: "long query text that overflows", Selection: woxui.TextSelection{Anchor: 30, Focus: 30}},
			Lines: []LauncherQueryLine{{Text: "long query text that overflows", TextWidth: 240}},
		})
	})
	host.AttachServices(&queryPointerHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 100, Height: 34}, PixelSize: woxui.PixelSize{Width: 100, Height: 34}, Scale: 1})
	host.RequestFocus(LauncherQueryInputKey)
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 100, Height: 34}, PixelSize: woxui.PixelSize{Width: 100, Height: 34}, Scale: 1})
	var input woxui.AccessibilityNode
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID == "launcher.query.input" {
			input = node
			break
		}
	}
	if input.AutomationID == "" || input.CursorRect.Width <= 0 {
		t.Fatalf("query input cursor = %#v, want an exposed IME caret", input.CursorRect)
	}
	if input.CursorRect.X < input.Bounds.X || input.CursorRect.X+input.CursorRect.Width > input.Bounds.X+input.Bounds.Width {
		t.Fatalf("overflow caret %#v left the query bounds %#v", input.CursorRect, input.Bounds)
	}
}

func TestLauncherQueryCaretSharesStableFontBoxWithIME(t *testing.T) {
	for _, text := range []string{"test", "gyp", "中文🙂", ""} {
		t.Run(text, func(t *testing.T) {
			length := len([]rune(text))
			var ime woxui.TextInputState
			props := LauncherQueryProps{
				Width: 240, Height: 42, LineHeight: 38, CaretHeight: 34, CaretWidth: float32(length * 10),
				Enabled: true, Focused: true, Style: woxui.TextStyle{Size: 28},
				FontMetrics:      woxui.TextMetrics{Size: woxui.Size{Height: 36}, Baseline: 32},
				State:            woxui.TextEditingState{Text: text, Selection: woxui.TextSelection{Anchor: length, Focus: length}},
				Lines:            []LauncherQueryLine{{Text: text}},
				Theme:            woxcomponent.Theme{Cursor: woxui.Color{A: 255}, QueryText: woxui.Color{A: 255}},
				OnTextInputState: func(state woxui.TextInputState) { ime = state },
			}
			bounds := woxui.Rect{X: -120, Y: -16, Width: props.Width, Height: props.Height}
			want := woxui.Rect{X: bounds.X + props.CaretWidth, Y: bounds.Y + 6, Width: 2, Height: 32}
			var actual, expected woxui.DisplayList
			expected.DrawText(text, woxui.Rect{X: bounds.X, Y: bounds.Y + 2, Width: bounds.Width, Height: 38}, props.Style, props.Theme.QueryText)
			expected.DrawCaret(want, props.Theme.Cursor, true)
			launcherQueryCaretPainter(props).Paint(&actual, bounds, true, true)
			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("caret paint must use the stable font rectangle %+v", want)
			}
			editor := launcherQueryEditable(LauncherQueryView(props))
			if state := editor.TextInput(bounds); state != ime || !ime.Enabled || ime.CursorRect != want {
				t.Fatalf("IME rectangles differ: editor %+v, painter %+v, want %+v", state, ime, want)
			}
		})
	}
}

// The IME anchor follows the visible caret while the composition underline clears a tall fallback font.
func TestLauncherQueryCompositionWithTallFont(t *testing.T) {
	var ime woxui.TextInputState
	props := LauncherQueryProps{
		Width: 240, Height: 76, LineHeight: 36, CaretHeight: 30, CaretLine: 1, CaretWidth: 24,
		Enabled: true, Focused: true, Style: woxui.TextStyle{Size: 24},
		FontMetrics:     woxui.TextMetrics{Size: woxui.Size{Height: 36}, Baseline: 30},
		State:           woxui.TextEditingState{Text: "Wox\n", Composition: "中"},
		Lines:           []LauncherQueryLine{{Text: "Wox"}, {Text: "中"}},
		CompositionLine: 1, CompositionWidth: 24,
		Theme:            woxcomponent.Theme{Cursor: woxui.Color{A: 255}, QueryText: woxui.Color{A: 255}},
		OnTextInputState: func(state woxui.TextInputState) { ime = state },
	}
	bounds := woxui.Rect{X: -120, Y: -20, Width: props.Width, Height: props.Height}
	var actual, expected woxui.DisplayList
	expected.DrawText("Wox", woxui.Rect{X: -120, Y: -18, Width: 240, Height: 36}, props.Style, props.Theme.QueryText)
	expected.DrawText("中", woxui.Rect{X: -120, Y: 18, Width: 240, Height: 36}, props.Style, props.Theme.QueryText)
	caret := woxui.Rect{X: -96, Y: 24, Width: 2, Height: 30}
	expected.DrawCaret(caret, props.Theme.Cursor, true)
	expected.FillRect(woxui.Rect{X: -120, Y: 53, Width: 24, Height: 1}, props.Theme.Cursor)
	launcherQueryCaretPainter(props).Paint(&actual, bounds, true, true)
	if err := actual.Compare(&expected); err != nil {
		t.Fatal(err)
	}
	if !ime.Enabled || ime.CursorRect != caret {
		t.Fatalf("IME state = %+v, want caret %+v", ime, caret)
	}
}

func TestLauncherQueryOverflowRemapsPointerToContent(t *testing.T) {
	var tapped woxui.Point
	props := LauncherQueryProps{
		Width: 100, Height: 42, LineHeight: 38, CaretWidth: 240, Focused: true, Enabled: true,
		OnTapAt: func(point woxui.Point) { tapped = point },
	}
	launcherQueryEditor(props).(woxwidget.EditableText).Child.(woxwidget.Gesture).OnTapAt(woxui.Point{X: 10, Y: 8})
	if tapped.X != 154 || tapped.Y != 6 {
		t.Fatalf("overflow tap = %#v, want content point 154,6", tapped)
	}
}

func TestLauncherQueryHidesCaretWhenTextIsSelected(t *testing.T) {
	theme := woxcomponent.Theme{
		QueryText:           woxui.Color{A: 255},
		SelectionBackground: woxui.Color{B: 255, A: 255},
		SelectionText:       woxui.Color{R: 255, G: 255, B: 255, A: 255},
		Cursor:              woxui.Color{A: 255},
	}
	style := woxui.TextStyle{Size: 20}
	bounds := woxui.Rect{Width: 200, Height: 40}
	selected := launcherQueryCaretPainter(LauncherQueryProps{
		Width: 200, Height: 40, LineHeight: 34, CaretHeight: 34, Focused: true, Style: style, Theme: theme,
		State: woxui.TextEditingState{Text: "note", Selection: woxui.TextSelection{Anchor: 0, Focus: 3}},
		Lines: []LauncherQueryLine{{Text: "note", SelectedWidth: 30, TextWidth: 40}},
	})
	selectedVisible := &woxui.DisplayList{}
	selectedHidden := &woxui.DisplayList{}
	selected.Paint(selectedVisible, bounds, true, true)
	selected.Paint(selectedHidden, bounds, true, false)
	if selectedVisible.CommandCount() != selectedHidden.CommandCount() {
		t.Fatalf("selected query still paints a blinking caret: visible=%d hidden=%d", selectedVisible.CommandCount(), selectedHidden.CommandCount())
	}

	collapsed := launcherQueryCaretPainter(LauncherQueryProps{
		Width: 200, Height: 40, LineHeight: 34, CaretHeight: 34, Focused: true, Style: style, Theme: theme,
		State: woxui.TextEditingState{Text: "note", Selection: woxui.TextSelection{Anchor: 3, Focus: 3}},
		Lines: []LauncherQueryLine{{Text: "note", TextWidth: 40}},
	})
	collapsedVisible := &woxui.DisplayList{}
	collapsedHidden := &woxui.DisplayList{}
	collapsed.Paint(collapsedVisible, bounds, true, true)
	collapsed.Paint(collapsedHidden, bounds, true, false)
	if collapsedVisible.Compare(collapsedHidden) == nil {
		t.Fatal("collapsed query should still paint a caret while focused")
	}
}

func TestLauncherQuerySelectionUsesStableLineBox(t *testing.T) {
	const text = "abcdefg"
	props := LauncherQueryProps{
		Width: 200, Height: 46, LineHeight: 38, CaretHeight: 34, Focused: true,
		CaretWidth: 110,
		Style:      woxui.TextStyle{Size: 28},
		State:      woxui.TextEditingState{Text: text, Selection: woxui.TextSelection{Focus: 7}},
		Lines:      []LauncherQueryLine{{Text: text, TextWidth: 110}},
		Theme: woxcomponent.Theme{
			QueryText:           woxui.Color{A: 255},
			SelectionBackground: woxui.Color{B: 255, A: 255},
			SelectionText:       woxui.Color{R: 255, G: 255, B: 255, A: 255},
		},
	}
	bounds := woxui.Rect{X: -20, Y: 20, Width: props.Width, Height: props.Height}
	lineBounds := woxui.Rect{X: -20, Y: 24, Width: 200, Height: 38}
	for _, test := range []struct {
		name          string
		anchor        int
		prefix, width float32
	}{
		{"g", 6, 90, 20},
		{"fg", 5, 77, 33},
	} {
		t.Run(test.name, func(t *testing.T) {
			props.State.Selection.Anchor = test.anchor
			props.Lines[0].PrefixWidth = test.prefix
			props.Lines[0].SelectedWidth = test.width
			selection := woxui.Rect{X: bounds.X + test.prefix, Y: 24, Width: test.width, Height: 38}
			var actual, expected woxui.DisplayList
			expected.FillRoundedRect(selection, 3, props.Theme.SelectionBackground)
			expected.PushClipRect(woxui.Rect{X: bounds.X, Y: 24, Width: test.prefix, Height: 38})
			expected.DrawText(text, lineBounds, props.Style, props.Theme.QueryText)
			expected.PopClipRect()
			expected.PushClipRect(selection)
			expected.DrawText(text, lineBounds, props.Style, props.Theme.SelectionText)
			expected.PopClipRect()
			expected.PushClipRect(woxui.Rect{X: 90, Y: 24, Width: 90, Height: 38})
			expected.DrawText(text, lineBounds, props.Style, props.Theme.QueryText)
			expected.PopClipRect()
			launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&actual, bounds, true, false)
			if !reflect.DeepEqual(actual, expected) {
				t.Fatal("selection must fill the stable line box and recolor the original text layout")
			}
		})
	}

	props.State.Selection.Anchor = props.State.Selection.Focus
	props.Lines[0] = LauncherQueryLine{Text: text, TextWidth: 110}
	var deselected, expectedDeselected woxui.DisplayList
	expectedDeselected.DrawText(text, lineBounds, props.Style, props.Theme.QueryText)
	expectedDeselected.DrawCaret(woxui.Rect{X: 90, Y: 24, Width: 2, Height: 34}, props.Theme.Cursor, false)
	launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&deselected, bounds, true, false)
	if !reflect.DeepEqual(deselected, expectedDeselected) {
		t.Fatal("deselecting must preserve the text layout")
	}
}

func TestLauncherQueryUsesSharedScrollViewForHiddenLines(t *testing.T) {
	query := LauncherQueryView(LauncherQueryProps{
		Width: 100, Height: 156, LineHeight: 38, CaretHeight: 34, CaretLine: 4, Lines: make([]LauncherQueryLine, 5),
	}).(woxwidget.Stateful)
	props := query.Widget.(woxcomponent.ScrollViewProps)
	if props.ContentHeight != 190 || props.KeepVisible == nil || props.KeepVisible.Start != 152 || props.KeepVisible.End != 190 || !props.AlwaysShowScrollbar || props.AutomationID != "launcher.query.scroll" {
		t.Fatalf("query scroll props = content %.0f keep %#v always visible %v automation %q", props.ContentHeight, props.KeepVisible, props.AlwaysShowScrollbar, props.AutomationID)
	}
}

func TestLauncherQueryLeavesSharedScrollbarGutterOutsideDragOverlay(t *testing.T) {
	query := LauncherQueryView(LauncherQueryProps{
		Width: 500, Height: 136, TextWidth: 50, LineHeight: 34, Lines: make([]LauncherQueryLine, 5),
	}).(woxwidget.Stack)
	dragArea := query.Children[1].Child.(woxwidget.Gesture).Child.(woxwidget.Container)
	if dragArea.Width != 136 {
		t.Fatalf("multiline drag area width = %.0f, want 136", dragArea.Width)
	}
}

// Multi-argument hints start before unused separators without moving the editor text.
func TestQueryHintCompletionOffset(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		props := LauncherQueryProps{Width: 400 * scale, Height: 34 * scale, LineHeight: 34 * scale,
			State: woxui.TextEditingState{Text: "g  "}, Lines: []LauncherQueryLine{{Text: "g  ", TextWidth: 30 * scale}},
			CompletionSuffix: "query time", CompletionOffset: -8 * scale}
		bounds := woxui.Rect{X: -100 * scale, Width: props.Width, Height: props.Height}
		var actual, expected woxui.DisplayList
		launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&actual, bounds, true, false)
		color := props.Theme.QueryText
		color.A = 96
		expected.DrawText(props.CompletionSuffix, woxui.Rect{X: bounds.X + 22*scale, Width: props.Width - 22*scale, Height: props.LineHeight}, props.Style, color)
		expected.DrawText("g  ", bounds, props.Style, props.Theme.QueryText)
		if !reflect.DeepEqual(actual, expected) {
			t.Fatalf("hint did not start at the first empty argument at scale %v", scale)
		}
		original := props
		original.CompletionOffset = 0
		if props.Equal(original) {
			t.Fatal("hint offset missing from boundary dependencies")
		}
	}
}

func TestQueryHintSingleEmptyArgumentPaintsPlainHint(t *testing.T) {
	props := LauncherQueryProps{Width: 400, Height: 34, LineHeight: 34, CaretHeight: 30,
		Style: woxui.TextStyle{Size: 28},
		State: woxui.TextEditingState{Text: "set volume "}, Lines: []LauncherQueryLine{{Text: "set volume ", TextWidth: 90}},
		CompletionSuffix: "Volume (0–100)",
		CompletionChips:  []LauncherQueryCompletionChip{{Text: "Volume (0–100)", X: 0, Width: 120}},
		Theme:            woxcomponent.Theme{QueryText: woxui.Color{R: 255, G: 255, B: 255, A: 255}}}
	bounds := woxui.Rect{Width: props.Width, Height: props.Height}
	var actual, expected woxui.DisplayList
	hint := props.Theme.QueryText
	hint.A = 96
	expected.DrawText("Volume (0–100)", woxui.Rect{X: 90, Width: 310, Height: props.LineHeight}, props.Style, hint)
	expected.DrawText("set volume ", bounds, props.Style, props.Theme.QueryText)
	expected.DrawCaret(woxui.Rect{Width: 2, Height: props.CaretHeight}, props.Theme.Cursor, false)
	launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&actual, bounds, true, false)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("single empty argument chip = %#v", actual)
	}
}

func TestQueryHintCompletionChipsPaintSeparately(t *testing.T) {
	props := LauncherQueryProps{Width: 400, Height: 34, LineHeight: 34, CaretHeight: 30,
		Style: woxui.TextStyle{Size: 28},
		State: woxui.TextEditingState{Text: "g "}, Lines: []LauncherQueryLine{{Text: "g ", TextWidth: 20}},
		CompletionSuffix: "search query time range",
		CompletionChips: []LauncherQueryCompletionChip{
			{Text: "search query", X: 0, Width: 80},
			{Text: "time range", X: 92, Width: 70},
		},
		Theme: woxcomponent.Theme{QueryText: woxui.Color{R: 255, G: 255, B: 255, A: 255}}}
	bounds := woxui.Rect{Width: props.Width, Height: props.Height}
	var actual, expected woxui.DisplayList
	chip := props.Theme.QueryText
	chip.A = 24
	hint := props.Theme.QueryText
	hint.A = 96
	expected.FillRect(woxui.Rect{X: 20, Y: 29, Width: 80, Height: 1}, chip)
	expected.DrawText("search query", woxui.Rect{X: 20, Width: 380, Height: props.LineHeight}, props.Style, hint)
	expected.FillRect(woxui.Rect{X: 112, Y: 29, Width: 70, Height: 1}, chip)
	expected.DrawText("time range", woxui.Rect{X: 112, Width: 288, Height: props.LineHeight}, props.Style, hint)
	expected.DrawText("g ", bounds, props.Style, props.Theme.QueryText)
	expected.DrawCaret(woxui.Rect{Width: 2, Height: props.CaretHeight}, props.Theme.Cursor, false)
	launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&actual, bounds, true, false)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("multi-hint chips = %#v", actual)
	}
}

func TestLauncherQueryTabHintCentersOnLetterInk(t *testing.T) {
	props := LauncherQueryProps{
		LineHeight: 38, Style: woxui.TextStyle{Size: 28}, FontMetrics: woxui.TextMetrics{Baseline: 30},
		Lines:   []LauncherQueryLine{{Text: "ing"}},
		TabHint: LauncherQueryTabHint{Height: 14},
	}
	lineBoxCenterTop := float32(2) + (38-14)/2
	top := launcherQueryTabHintTop(props, 38, 2)
	if top != 18 || top <= lineBoxCenterTop {
		t.Fatalf("tab hint top = %v, want 18 below the line-box center %v so it sits on the lowercase ink", top, lineBoxCenterTop)
	}
}

func TestLauncherQueryPlacesTabHintAfterTarget(t *testing.T) {
	theme := woxcomponent.Theme{QueryText: woxui.Color{R: 255, G: 255, B: 255, A: 255}}
	hint := LauncherQueryTabHint{Visible: true, Label: "Tab", X: 80, Width: 14, Height: 14}
	props := LauncherQueryProps{Width: 400, Height: 42, LineHeight: 38, CaretHeight: 34, Focused: true,
		Style: woxui.TextStyle{Size: 28}, FontMetrics: woxui.TextMetrics{Baseline: 30},
		State: woxui.TextEditingState{Text: "sett"}, Lines: []LauncherQueryLine{{Text: "sett", TextWidth: 40}},
		CompletionSuffix: "ing", TabHint: hint, Theme: theme}
	feedback := launcherQueryFeedback(props).(woxwidget.AnimatedFloat)
	stack := feedback.Builder(feedback.Target).(woxwidget.Stack)
	if stack.Children[1].Left != 80 || stack.Children[1].Top != 18 {
		t.Fatalf("tab hint origin = %v,%v, want 80,18 on the lowercase text center", stack.Children[1].Left, stack.Children[1].Top)
	}
	glyph := stack.Children[1].Child.(woxwidget.Image)
	if glyph.Width != 14 || glyph.Height != 14 || glyph.Source == nil {
		t.Fatalf("tab hint glyph = %#v, want a 14x14 keyboard-tab image", glyph)
	}

	hidden := props
	hidden.TabHint.Visible = false
	if props.Equal(hidden) {
		t.Fatal("tab hint missing from boundary dependencies")
	}
	idle := launcherQueryFeedback(hidden).(woxwidget.AnimatedFloat).Builder(0)
	if _, ok := idle.(woxwidget.CaretPainter); !ok {
		t.Fatalf("hidden tab hint = %T, want the bare caret painter", idle)
	}
}

func TestLauncherQueryExposesInlineCompletionSuffix(t *testing.T) {
	query := LauncherQueryView(LauncherQueryProps{Width: 500, Height: 40, CompletionSuffix: "pleted", Enabled: true}).(woxwidget.Stack)
	scrollSemantic := query.Children[0].Child.(woxwidget.Semantics)
	scrollStack := scrollSemantic.Child.(woxwidget.Gesture).Child.(woxwidget.Stack)
	scroll := scrollStack.Children[0].Child.(woxwidget.ScrollView)
	content := scroll.Child.(woxwidget.Stack)
	completion := content.Children[1].Child.(woxwidget.Semantics)
	if completion.AutomationID != "launcher.query.completion" || completion.Role != woxui.AccessibilityRoleText || completion.Value != "pleted" || !completion.ReadOnly || completion.LiveRegion != woxui.AccessibilityLiveRegionPolite {
		t.Fatalf("query completion semantics = %#v", completion)
	}
}

func TestLauncherQueryExposesTabHintSemantics(t *testing.T) {
	query := LauncherQueryView(LauncherQueryProps{
		Width: 500, Height: 40, Focused: true, Enabled: true,
		TabHint: LauncherQueryTabHint{Visible: true, Label: "Tab", Width: 14, Height: 14},
	}).(woxwidget.Stack)
	scrollSemantic := query.Children[0].Child.(woxwidget.Semantics)
	scrollStack := scrollSemantic.Child.(woxwidget.Gesture).Child.(woxwidget.Stack)
	scroll := scrollStack.Children[0].Child.(woxwidget.ScrollView)
	content := scroll.Child.(woxwidget.Stack)
	hint := content.Children[1].Child.(woxwidget.Semantics)
	if hint.AutomationID != "launcher.query.tab-hint" || hint.Role != woxui.AccessibilityRoleText || hint.Value != "Tab" || !hint.ReadOnly {
		t.Fatalf("query tab hint semantics = %#v", hint)
	}
}

// A fitted layer stays between the rendered query and the accessory slot.
// Changing its bounds must not constrain the editor or the other layer.
func TestQueryDecorationFreeSpace(t *testing.T) {
	var back, front woxui.Rect
	surface := &woxwidget.ImageSurface{
		Underlay: func(_ *woxui.DisplayList, r woxui.Rect, _ float32) { back = r },
		Overlay:  func(_ *woxui.DisplayList, r woxui.Rect, _ float32) { front = r },
	}
	set := &woxcomponent.ThemeSurfaceSet{
		Views: common.ThemeSurfaces{"QueryBox": {WoxView: &common.ThemeViewLayers{Background: &common.ThemeViewLayer{}, Foreground: &common.ThemeViewLayer{MinFreeWidth: 60}}}},
		Items: map[string]*woxwidget.ImageSurface{"QueryBox": surface},
	}
	for _, tc := range []struct {
		name       string
		query      LauncherQueryProps
		left, free float32
	}{
		{"empty caret", LauncherQueryProps{}, 5, 395},
		{"IME", LauncherQueryProps{State: woxui.TextEditingState{Composition: "海"}, CompositionX: 120, CompositionWidth: 25, CaretWidth: 145}, 150, 250},
		{"inline hint", LauncherQueryProps{TextWidth: 213.5, CaretWidth: 62}, 213.5, 186.5},
		{"scrolled", LauncherQueryProps{TextWidth: 528, CaretWidth: 528}, 400, 0},
		{"long selection", LauncherQueryProps{TextWidth: 528, CaretWidth: 20}, 400, 0},
		{"multiline scrollbar", LauncherQueryProps{TextWidth: 258, Lines: make([]LauncherQueryLine, 3)}, 258, 128},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := tc.query
			q.Width, q.Height, q.LineHeight, q.Focused = 400, 40, 30, true
			p := LauncherHeaderProps{
				Width: 550, Height: 60, QueryBoxHeight: 60, QueryWidth: 400, DensityScale: 1.5,
				AppPadding: woxwidget.Insets{Left: 12, Right: 14}, Query: q, Theme: woxcomponent.Theme{Surfaces: set},
				Glance: woxwidget.Container{Width: 85}, GlanceWidth: 85,
			}
			header := LauncherHeaderView(p).(woxwidget.Container)
			box := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container)
			row := box.Child.(woxwidget.Flex)
			slot := row.Children[0].(woxwidget.Expanded).Child.(woxwidget.Align)
			bounds := woxui.Rect{X: -300, Y: 40, Width: 524, Height: 60}
			list := &woxui.DisplayList{RasterScale: 1.25}
			box.Surface.Paint(list, bounds, 12)
			box.Surface.Overlay(list, bounds, 12)
			want := woxui.Rect{X: bounds.X + 12 + tc.left, Y: 40, Width: tc.free, Height: 60}
			if front != want || back != bounds || slot.Width != 400 {
				t.Fatalf("foreground %v, want %v, background %v, editor width %v", front, want, back, slot.Width)
			}
		})
	}
}

func TestLauncherHeaderExposesQueryLoadingProgress(t *testing.T) {
	header := LauncherHeaderView(LauncherHeaderProps{
		Width: 500, Height: 50, QueryBoxHeight: 50, QueryEditorHeight: 34, QueryWidth: 400,
		Loading: true, LoadingWidth: 49, LoadingSize: 20,
	}).(woxwidget.Container)
	row := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	loading := row.Children[1].(woxwidget.Semantics)
	if loading.AutomationID != "launcher.query.loading" || loading.Role != woxui.AccessibilityRoleProgressBar || loading.Value != "loading" || !loading.ReadOnly {
		t.Fatalf("query loading semantics = id %q role %q value %q readonly %v", loading.AutomationID, loading.Role, loading.Value, loading.ReadOnly)
	}
	boundary := loading.Child.(woxwidget.Boundary[launcherQueryLoadingProps])
	if boundary.Key != LauncherQueryLoadingBoundaryKey {
		t.Fatalf("query loading boundary key = %q, want %q", boundary.Key, LauncherQueryLoadingBoundaryKey)
	}
	loadingIndicator := boundary.Build(boundary.Props).(woxwidget.Align)
	if loadingIndicator.Horizontal != 0.5 || loadingIndicator.Vertical != 0.5 {
		t.Fatalf("query loading alignment = %.1f/%.1f, want centered", loadingIndicator.Horizontal, loadingIndicator.Vertical)
	}
}

func TestLauncherHeaderKeepsPluginModeVisibleWhileLoading(t *testing.T) {
	for _, loading := range []bool{false, true} {
		header := LauncherHeaderView(LauncherHeaderProps{
			Width: 400, Height: 60, QueryBoxHeight: 50, QueryWidth: 180,
			StatusTags: []LauncherStatusTag{{ID: "launcher.plugin-mode", Label: "第三方插件已禁用", Description: "Quit and reopen Wox to restore plugins.", Width: 140}},
			Loading:    loading, LoadingWidth: 30, LoadingSize: 20,
		}).(woxwidget.Container)
		row := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container).Child.(woxwidget.Flex)
		status := row.Children[1].(woxwidget.Align)
		semantics := status.Child.(woxwidget.Semantics)
		if status.Vertical != 0.5 || status.Width != 140 || semantics.AutomationID != "launcher.plugin-mode" || semantics.Label != "第三方插件已禁用" || semantics.Description == "" {
			t.Fatalf("loading=%t: plugin mode indicator lost placement or accessible text: %+v", loading, status)
		}
		if _, ok := row.Children[0].(woxwidget.Expanded); !ok {
			t.Fatalf("loading=%t: query slot = %T, want Expanded before the plugin mode tag", loading, row.Children[0])
		}
	}
}

func TestLauncherHeaderKeepsPluginModeAfterQueryAndBeforeGlance(t *testing.T) {
	header := LauncherHeaderView(LauncherHeaderProps{
		Width: 700, Height: 60, QueryBoxHeight: 50, QueryWidth: 200,
		StatusTags: []LauncherStatusTag{{ID: "launcher.plugin-mode", Label: "Third-party plugins disabled", Description: "Quit and reopen Wox to restore plugins.", Width: 180}},
		Refinement: woxwidget.Container{Width: 40, Height: 34}, RefinementWidth: 40,
		Attention: woxwidget.Container{Width: 30, Height: 30}, AttentionWidth: 30,
		Glance: woxwidget.Container{Width: 40, Height: 30}, GlanceWidth: 40,
		Icon:    &woxui.Image{},
		Loading: true, LoadingWidth: 30, LoadingSize: 20,
	}).(woxwidget.Container)
	row := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	status, ok := row.Children[2].(woxwidget.Align)
	if !ok || status.Child.(woxwidget.Semantics).AutomationID != "launcher.plugin-mode" {
		t.Fatalf("trailing accessory = %#v, want the plugin mode tag after refinement", row.Children[2])
	}
	if _, ok := row.Children[0].(woxwidget.Expanded); !ok {
		t.Fatalf("query slot = %T, want Expanded before the plugin mode tag", row.Children[0])
	}
	if _, ok := row.Children[1].(woxwidget.Align); !ok || row.Children[1].(woxwidget.Align).Width != 40 {
		t.Fatalf("filters slot = %#v, want the refinement after the query", row.Children[1])
	}
	accessories := row.Children[3].(woxwidget.Flex)
	if glance := accessories.Children[1].(woxwidget.Align); glance.Width != 40 {
		t.Fatalf("glance slot = %#v, want glance to the right of the plugin mode tag", glance)
	}
}

func TestLauncherHeaderPlacesAttentionBesideGlance(t *testing.T) {
	header := LauncherHeaderView(LauncherHeaderProps{
		Width: 600, Height: 60, QueryBoxHeight: 50, QueryWidth: 400,
		Attention: woxwidget.Container{Width: 30, Height: 30}, AttentionWidth: 30,
		Glance: woxwidget.Container{Width: 40, Height: 30}, GlanceWidth: 40,
	}).(woxwidget.Container)
	row := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(row.Children) != 2 {
		t.Fatalf("header children = %d, want query and accessory group", len(row.Children))
	}
	accessories := row.Children[1].(woxwidget.Flex)
	if accessories.Gap != 4 || row.Gap != 12 {
		t.Fatalf("accessory/query gaps = %v/%v, want 4/12", accessories.Gap, row.Gap)
	}
	attention, ok := accessories.Children[0].(woxwidget.Align)
	if !ok || attention.Width != 30 || attention.Vertical != 0.5 {
		t.Fatalf("attention slot = %#v, want vertically centered 30-wide Align left of glance", row.Children[1])
	}
	glance, ok := accessories.Children[1].(woxwidget.Align)
	if !ok || glance.Width != 40 || glance.Vertical != 0.5 {
		t.Fatalf("glance slot = %#v, want vertically centered 40-wide Align after attention", accessories.Children[1])
	}
}

func TestLauncherHeaderUsesAlignmentForVerticalAccessoryPlacement(t *testing.T) {
	header := LauncherHeaderView(LauncherHeaderProps{
		Width: 600, Height: 60, QueryBoxHeight: 50, QueryWidth: 400,
		Refinement: woxwidget.Container{Width: 40, Height: 34}, RefinementWidth: 40,
		Glance: woxwidget.Container{Width: 30, Height: 30}, GlanceWidth: 30,
		Icon: &woxui.Image{},
	}).(woxwidget.Container)
	row := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container).Child.(woxwidget.Flex)

	querySlot, ok := row.Children[0].(woxwidget.Expanded)
	if !ok {
		t.Fatalf("query slot = %T, want Expanded", row.Children[0])
	}
	if alignment, ok := querySlot.Child.(woxwidget.Align); !ok || alignment.Vertical != 0.5 || alignment.Width != 400 {
		t.Fatalf("query alignment = %#v, want vertically centered Align 400 wide", querySlot.Child)
	}
	for index, child := range row.Children[1:4] {
		alignment, ok := child.(woxwidget.Align)
		if !ok || alignment.Vertical != 0.5 {
			t.Fatalf("header accessory %d = %T, want vertically centered Align", index+1, child)
		}
	}
}

func TestLauncherScopeIconsWidthIncludesRightPadding(t *testing.T) {
	if got := LauncherScopeIconsWidth(1, 1); got != 49 {
		t.Fatalf("single scope icon width = %.0f, want 49", got)
	}
	if got := LauncherScopeIconsWidth(3, 1); got != 77 {
		t.Fatalf("three scope icons width = %.0f, want 77", got)
	}
}

func TestLauncherHeaderExposesScopeIconGroup(t *testing.T) {
	header := LauncherHeaderView(LauncherHeaderProps{
		Width: 500, Height: 50, QueryBoxHeight: 50, QueryWidth: 400,
		Icons: []*woxui.Image{{}, {}},
	}).(woxwidget.Container)
	row := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	scopeIcons := row.Children[1].(woxwidget.Semantics)
	if scopeIcons.AutomationID != "launcher.query.scope-icons" || scopeIcons.Role != woxui.AccessibilityRoleGroup || scopeIcons.Value != "2" || !scopeIcons.ReadOnly {
		t.Fatalf("scope icon semantics = id %q role %q value %q readonly %v", scopeIcons.AutomationID, scopeIcons.Role, scopeIcons.Value, scopeIcons.ReadOnly)
	}
	alignment := scopeIcons.Child.(woxwidget.Align)
	if alignment.Width != LauncherScopeIconsWidth(2, 1) || alignment.Vertical != 0.5 {
		t.Fatalf("scope icon alignment = width %.0f vertical %.1f", alignment.Width, alignment.Vertical)
	}
}

func TestLauncherHeaderHidesQuerySeparatorWithoutResults(t *testing.T) {
	thickness := 1
	color := woxui.Color{R: 255, G: 255, B: 255, A: 36}
	props := LauncherHeaderProps{
		Width: 400, Height: 60, QueryBoxHeight: 50, QueryWidth: 300,
		Theme: woxcomponent.Theme{QuerySeparatorThickness: &thickness, QuerySeparatorColor: &color},
	}
	if _, ok := LauncherHeaderView(props).(woxwidget.Container); !ok {
		t.Fatal("query separator painted while no results are showing")
	}
	props.ShowQuerySeparator = true
	stack, ok := LauncherHeaderView(props).(woxwidget.Stack)
	if !ok || len(stack.Children) != 2 {
		t.Fatalf("header with results = %T, want the query and its separator", LauncherHeaderView(props))
	}
	line := stack.Children[1].Child.(woxwidget.Container)
	if line.Height != 1 || line.Color.A == 0 {
		t.Fatalf("separator = %#v, want a 1px line under the query", line)
	}
}

func TestLauncherHeaderAppliesBottomAppPaddingForBottomQueryChrome(t *testing.T) {
	header := LauncherHeaderView(LauncherHeaderProps{
		Width: 400, Height: 65, QueryBoxHeight: 55, QueryWidth: 300,
		AppPadding: woxwidget.Insets{Left: 8, Bottom: 10, Right: 8},
	}).(woxwidget.Container)
	if header.Padding.Top != 0 || header.Padding.Bottom != 10 || header.Padding.Left != 8 || header.Padding.Right != 8 {
		t.Fatalf("header padding = %+v, want bottom app padding under the query pill", header.Padding)
	}
	pill := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container)
	if pill.Height != 55 {
		t.Fatalf("query pill height = %.0f, want 55", pill.Height)
	}
}

func TestLauncherViewPutsEmptyLeadingSpaceAboveBottomQuery(t *testing.T) {
	view := LauncherView(LauncherViewProps{
		Width: 400, Height: 75, QueryAtBottom: true,
		Content: woxwidget.Container{Width: 400, Height: 10},
		Header:  woxwidget.Container{Width: 400, Height: 65},
	}).(woxwidget.Semantics).Child.(woxwidget.Container).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.Flex)
	if len(view.Children) != 2 {
		t.Fatalf("section count = %d, want leading space then query chrome", len(view.Children))
	}
	leading, ok := view.Children[0].(woxwidget.Container)
	if !ok || leading.Height != 10 {
		t.Fatalf("leading section = %#v, want 10px top app padding", view.Children[0])
	}
	header, ok := view.Children[1].(woxwidget.Container)
	if !ok || header.Height != 65 {
		t.Fatalf("query section = %#v, want bottom-anchored query chrome", view.Children[1])
	}
}

func TestLauncherQueryBoundaryEqualCoversAllFields(t *testing.T) {
	woxwidget.AssertEqualCoversAllFields(t, LauncherQueryProps{})
	woxwidget.AssertEqualCoversAllFields(t, launcherQueryLoadingProps{})
}

func TestGlanceBoundaryEqualCoversAllFields(t *testing.T) {
	woxwidget.AssertEqualCoversAllFields(t, GlanceProps{})
}

func launcherQueryCaretPainter(props LauncherQueryProps) woxwidget.CaretPainter {
	animation := launcherQueryEditable(LauncherQueryView(props)).Child.(woxwidget.Gesture).Child.(woxwidget.AnimatedFloat)
	return animation.Builder(animation.Target).(woxwidget.CaretPainter)
}

// Feedback must move only the painted caret and settle without moving the IME anchor.
func TestQueryTabFeedbackKeepsEditorGeometry(t *testing.T) {
	var anchor woxui.TextInputState
	props := LauncherQueryProps{Width: 200, Height: 34, LineHeight: 34, CaretHeight: 30,
		CaretWidth: 40, Focused: true, TabFeedback: 1,
		OnTextInputState: func(state woxui.TextInputState) { anchor = state }}
	bounds := woxui.Rect{X: -100, Width: 200, Height: 34}
	animation := launcherQueryFeedback(props).(woxwidget.AnimatedFloat)
	var moving, resting, expected woxui.DisplayList
	animation.Builder(0.125).(woxwidget.CaretPainter).Paint(&moving, bounds, true, false)
	if anchor.CursorRect.X != -60 {
		t.Fatal("feedback moved IME anchor")
	}
	animation.Builder(1).(woxwidget.CaretPainter).Paint(&resting, bounds, true, false)
	launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&expected, bounds, true, false)
	if reflect.DeepEqual(moving, resting) || !reflect.DeepEqual(resting, expected) {
		t.Fatal("feedback must reveal the shaking caret then restore normal blink rendering")
	}
}

func launcherQueryEditable(widget woxwidget.Widget) woxwidget.EditableText {
	if stack, ok := widget.(woxwidget.Stack); ok {
		widget = stack.Children[0].Child
	}
	if stateful, ok := widget.(woxwidget.Stateful); ok {
		return stateful.Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.EditableText)
	}
	if semantics, ok := widget.(woxwidget.Semantics); ok {
		widget = semantics.Child
	}
	stack := widget.(woxwidget.Gesture).Child.(woxwidget.Stack)
	scroll := stack.Children[0].Child.(woxwidget.ScrollView)
	return scroll.Child.(woxwidget.EditableText)
}

func TestQueryTextBaselineSurvivesQueryHintFocusTransition(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		props := LauncherQueryProps{Width: 240 * scale, Height: 42 * scale, LineHeight: 38 * scale, CaretHeight: 34 * scale,
			Style: woxui.TextStyle{Size: 28 * scale}, State: woxui.TextEditingState{Text: "set volume "},
			Lines: []LauncherQueryLine{{Text: "set volume "}}, Theme: woxcomponent.Theme{QueryText: woxui.Color{A: 255}}}
		editable := launcherQueryEditor(props).(woxwidget.EditableText)
		animation := editable.Child.(woxwidget.Gesture).Child.(woxwidget.AnimatedFloat)
		before := animation.Builder(animation.Target).(woxwidget.CaretPainter)
		after := LauncherQueryLabel(props).(woxwidget.CaretPainter)
		bounds := woxui.Rect{X: -120 * scale, Y: 18 * scale, Width: props.Width, Height: props.Height}
		var editing, label, expected woxui.DisplayList
		before.Paint(&editing, bounds, true, false)
		after.Paint(&label, bounds, false, false)
		expected.DrawText("set volume ", woxui.Rect{X: bounds.X, Y: bounds.Y + 2*scale, Width: bounds.Width, Height: props.LineHeight}, props.Style, props.Theme.QueryText)
		if !reflect.DeepEqual(label, expected) {
			t.Fatalf("query label baseline changed at scale %v", scale)
		}
		expected.DrawCaret(woxui.Rect{X: bounds.X, Y: bounds.Y + 2*scale, Width: 2, Height: props.CaretHeight}, props.Theme.Cursor, false)
		if !reflect.DeepEqual(editing, expected) {
			t.Fatalf("query baseline changed at scale %v", scale)
		}
	}
}

// Decoration must not move text, selection or caret at fractional display scales.
func TestInlineQueryMarkPreservesTextGeometry(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		props := LauncherQueryProps{Width: 400 * scale, Height: 42 * scale, LineHeight: 38 * scale, CaretHeight: 34 * scale,
			Style: woxui.TextStyle{Size: 28 * scale}, State: woxui.TextEditingState{Text: "set volume 30"},
			Lines: []LauncherQueryLine{{Text: "set volume 30"}}, Theme: woxcomponent.Theme{QueryText: woxui.Color{A: 255}}}
		bounds := woxui.Rect{X: -120 * scale, Y: 18 * scale, Width: props.Width, Height: props.Height}
		var expected, actual woxui.DisplayList
		color := props.Theme.QueryText
		color.A = 56
		expected.FillRect(woxui.Rect{X: bounds.X + 160*scale, Y: bounds.Y + 2*scale + props.CaretHeight - 1, Width: 32 * scale, Height: 1}, color)
		launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&expected, bounds, true, false)
		props.Marks = []LauncherQueryMark{{X: 160 * scale, Width: 32 * scale, Active: true}}
		launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&actual, bounds, true, false)
		if !reflect.DeepEqual(actual, expected) {
			t.Fatalf("decoration changed editor geometry at scale %v", scale)
		}
	}
}

// Tight parameter gaps and editor edges must not produce overlapping decoration.
func TestInlineQueryUnderlineStopsAtNeighborsAndEdges(t *testing.T) {
	props := LauncherQueryProps{Width: 40, Height: 30, LineHeight: 30, CaretHeight: 26,
		Theme: woxcomponent.Theme{QueryText: woxui.Color{R: 255, G: 255, B: 255, A: 255}}}
	bounds := woxui.Rect{X: -100, Y: 20, Width: 40, Height: 30}
	var expected, actual woxui.DisplayList
	color := props.Theme.QueryText
	color.A = 24
	expected.FillRect(woxui.Rect{X: -100, Y: 45, Width: 20, Height: 1}, color)
	expected.FillRect(woxui.Rect{X: -78, Y: 45, Width: 18, Height: 1}, color)
	launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&expected, bounds, true, false)
	props.Marks = []LauncherQueryMark{{X: -2, Width: 22}, {X: 22, Width: 20}}
	launcherQueryPainter(props).(woxwidget.CaretPainter).Paint(&actual, bounds, true, false)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("parameter decoration exceeded editor edges or overlapped its neighbor")
	}
}

// TestLauncherHeaderDiagnosticTagsCoexist keeps both modes visible during loading at each density.
func TestLauncherHeaderDiagnosticTagsCoexist(t *testing.T) {
	for _, density := range []float32{1, 1.5, 2} {
		for _, loading := range []bool{false, true} {
			tags := []LauncherStatusTag{
				{ID: "launcher.plugin-mode", Label: "Plugins disabled", Description: "Plugin session", Width: 110 * density},
				{ID: "launcher.debug-mode", Label: "Debug mode", Description: "Debug session", Width: 85 * density},
			}
			header := LauncherHeaderView(LauncherHeaderProps{
				Width: 700 * density, Height: 60 * density, QueryBoxHeight: 50 * density, QueryWidth: 200 * density,
				DensityScale: density, StatusTags: tags, Glance: woxwidget.Container{Width: 40 * density}, GlanceWidth: 40 * density,
				Loading: loading, LoadingWidth: 30 * density, LoadingSize: 20 * density,
			}).(woxwidget.Container)
			row := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container).Child.(woxwidget.Flex)
			for i, tag := range tags {
				aligned := row.Children[i+1].(woxwidget.Align)
				semantics := aligned.Child.(woxwidget.Semantics)
				if aligned.Width != tag.Width || aligned.Vertical != 0.5 || semantics.AutomationID != tag.ID || semantics.Label != tag.Label {
					t.Fatalf("density=%v loading=%t: invalid tag %+v", density, loading, aligned)
				}
			}
			if _, ok := row.Children[0].(woxwidget.Expanded); !ok {
				t.Fatal("query must expand before diagnostic tags to keep them on the right")
			}
			if glance := row.Children[3].(woxwidget.Align); glance.Width != 40*density {
				t.Fatalf("density=%v loading=%t: glance must follow diagnostic tags", density, loading)
			}
		}
	}
}

func TestLauncherHeaderPlacesPlaybackImmediatelyBeforeGlance(t *testing.T) {
	media := woxwidget.Container{Width: 30}
	glance := woxwidget.Container{Width: 60}
	props := LauncherHeaderProps{QueryBoxHeight: 50, MediaIndicator: media}
	for _, hasGlance := range []bool{false, true} {
		if hasGlance {
			props.Attention, props.AttentionWidth = woxwidget.Container{Width: 40}, 40
			props.Glance, props.GlanceWidth = glance, 60
		}
		header := LauncherHeaderView(props).(woxwidget.Container)
		row := header.Child.(woxwidget.Constrained).Child.(woxwidget.Container).Child.(woxwidget.Flex)
		if len(row.Children) != 2 {
			t.Fatalf("unexpected query and accessory layout: %#v", row.Children)
		}
		if !hasGlance {
			if row.Children[1].(woxwidget.Align).Width != 30 {
				t.Fatal("playback alone should occupy its own slot")
			}
			continue
		}
		group := row.Children[1].(woxwidget.Flex)
		if len(group.Children) != 3 || group.Children[1].(woxwidget.Align).Width != 30 || group.Children[2].(woxwidget.Align).Width != 60 {
			t.Fatalf("unexpected playback and Glance order: %#v", group)
		}
	}
}

func TestMediaIndicatorAnimatesInsideScaledButton(t *testing.T) {
	opened := false
	theme := woxcomponent.Theme{QueryText: woxui.Color{A: 255}}
	button := MediaIndicatorView(theme, 1.2, "Open Media Player", func() { opened = true }, nil).(woxwidget.Stateful)
	props := button.Widget.(woxcomponent.IconButtonProps)
	if props.Width != 36 || props.Height != 36 || props.Label != "Open Media Player" {
		t.Fatalf("unexpected playback button geometry or label: %+v", props)
	}
	wave := props.Icon.(woxwidget.Boundary[mediaWaveformProps])
	animation := wave.Build(wave.Props).(woxwidget.LoopAnimation)
	if animation.Builder(0).(woxwidget.Transform).Matrix == animation.Builder(0.5).(woxwidget.Transform).Matrix {
		t.Fatal("waveform did not change between animation phases")
	}
	semantics := button.CreateState().Build(woxwidget.StateContext{}, button.Widget).(woxwidget.Semantics)
	if err := semantics.OnAction(woxui.AccessibilityActionActivate, ""); err != nil || !opened {
		t.Fatalf("activate failed: opened=%v err=%v", opened, err)
	}
}

func TestOfflineIndicatorViewTriggersOpenAndHover(t *testing.T) {
	opened := false
	hovered := false
	theme := woxcomponent.Theme{QueryText: woxui.Color{A: 255}}
	button := OfflineIndicatorView(theme, 1.2, "Offline mode is enabled", func() { opened = true }, func(inside bool, _ woxui.Rect) { hovered = inside }).(woxwidget.Stateful)
	props := button.Widget.(woxcomponent.IconButtonProps)
	if props.ID != "launcher.query.offline" || props.Width != 36 || props.Height != 36 || props.Label != "Offline mode is enabled" {
		t.Fatalf("unexpected offline button geometry or label: %+v", props)
	}
	semantics := button.CreateState().Build(woxwidget.StateContext{}, button.Widget).(woxwidget.Semantics)
	if err := semantics.OnAction(woxui.AccessibilityActionActivate, ""); err != nil || !opened {
		t.Fatalf("activate failed: opened=%v err=%v", opened, err)
	}
	props.OnHoverAt(true, woxui.Rect{})
	if !hovered {
		t.Fatal("hover callback was not triggered")
	}
}

// A summary should fit next to the icon at the active density or cede all of its width.
func TestLauncherQuerySummary(t *testing.T) {
	theme := woxcomponent.Theme{QueryText: woxui.Color{A: 200}}
	services := &queryPointerHostServices{}
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		label := "128 个快捷键"
		summary, width := LauncherQuerySummary(services, label, theme, density, 400)
		semantics := summary.(woxwidget.Semantics)
		text := semantics.Child.(woxwidget.Text)
		if text.Style.Size != scaledLauncherSize(12, density) || text.Value != label || text.Color.A == 0 || text.Color.A >= theme.QueryText.A || semantics.Label != label {
			t.Fatalf("summary at %v = %+v", density, semantics)
		}
		if hidden, used := LauncherQuerySummary(services, label, theme, density, width-1); hidden != nil || used != 0 {
			t.Fatalf("narrow summary = %+v, width %v", hidden, used)
		}
		header := LauncherHeaderView(LauncherHeaderProps{Width: 600, Height: 60, QueryBoxHeight: 60, QueryWidth: 300, Query: LauncherQueryProps{Width: 300, Height: 32, LineHeight: 32}, Summary: summary, Icon: &woxui.Image{}, DensityScale: density})
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return header })
		t.Cleanup(host.Dispose)
		host.AttachServices(services)
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 600, Height: 60}, PixelSize: woxui.PixelSize{Width: 1200, Height: 120}, Scale: 2})
		var bounds woxui.Rect
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == "launcher.query.summary" {
				bounds = node.Bounds
			}
		}
		if bounds.Width != width || bounds.Y+bounds.Height/2 != 30 || bounds.X+width > 600-scaledLauncherSize(49, density) {
			t.Fatalf("unexpected query summary bounds at %v: %+v", density, bounds)
		}
	}
}

// Horizontal scrolling and selection must preserve the original glyph positions.
func TestLauncherQueryHighlightSelection(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := LauncherQueryProps{}
		p.Theme.Controls.Dark = dark
		p.Theme.QueryText = woxui.Color{G: 100, A: 255}
		p.Theme.SelectionText = woxui.Color{R: 200, A: 255}
		p.Theme.SelectionBackground = woxui.Color{B: 220, A: 255}
		plain := p
		p.Highlights = []LauncherQueryHighlight{{Left: 20, Right: 50, Kind: common.QueryHighlightKeyword}}
		if plain.Equal(p) {
			t.Fatal("highlight change must invalidate query")
		}
		blue := woxui.Color{G: 93, B: 196, A: 255}
		if dark {
			blue = woxui.Color{R: 106, G: 178, B: 255, A: 255}
		}
		line := LauncherQueryLine{Text: "f ext:txt", PrefixWidth: 30, SelectedWidth: 10}
		bounds := woxui.Rect{X: -10, Width: 100, Height: 24}
		var want, got woxui.DisplayList
		want.FillRoundedRect(woxui.Rect{X: 20, Width: 10, Height: 24}, 3, p.Theme.SelectionBackground)
		for _, part := range []struct {
			x, width float32
			color    woxui.Color
		}{
			{0, 10, p.Theme.QueryText}, {10, 10, blue}, {20, 10, p.Theme.SelectionText}, {30, 10, blue}, {40, 50, p.Theme.QueryText},
		} {
			want.PushClipRect(woxui.Rect{X: part.x, Width: part.width, Height: 24})
			want.DrawText(line.Text, bounds, p.Style, part.color)
			want.PopClipRect()
		}
		paintHighlightedQueryLine(&got, p, 0, line, woxui.Rect{Width: 90, Height: 24}, bounds, true)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("incorrect selection or highlight geometry, dark=%v", dark)
		}
	}
}
