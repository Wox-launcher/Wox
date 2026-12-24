package component

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// A focused hint must leave the caret clear throughout the blink cycle and
// disappear as soon as IME composition starts, before any characters commit.
func TestFocusedTextFieldHintClearsCaret(t *testing.T) {
	style := woxui.TextStyle{Size: 13}
	props := TextFieldProps{Hint: "搜索菜单…", Theme: ControlTheme{TextSecondary: woxui.Color{A: 180}}}
	bounds := woxui.Rect{Width: 120, Height: 20}
	for _, composition := range []string{"", "w"} {
		state := woxui.TextEditingState{Composition: composition}
		box := textFieldInnerContent(props, state, style, woxui.Color{}, woxwidget.Insets{}, 0, woxui.Color{}, 120, 20, 20, 1, false)
		painter := box.(woxwidget.Container).Child.(woxwidget.Clip).Child.(woxwidget.CaretPainter)
		want := &woxui.DisplayList{}
		if composition == "" {
			want.DrawText(props.Hint, woxui.Rect{X: 3, Width: 117, Height: 20}, style, props.Theme.TextSecondary)
		}
		for _, visible := range []bool{true, false} {
			got := &woxui.DisplayList{}
			painter.Paint(got, bounds, true, visible)
			if err := got.Compare(want); err != nil {
				t.Fatalf("composition %q, visible %v: %v", composition, visible, err)
			}
		}
	}
}

// A tall editor lives inside an outer viewport. Only its visible lines should submit paint.
func TestTextFieldScrollPaintsPartiallyVisibleEdgeLines(t *testing.T) {
	var painted []int
	state := woxui.TextEditingState{Text: "a\nb\nc\nd\ne"}
	var runs []TextFieldRichRun
	for i := range 5 {
		runs = append(runs, TextFieldRichRun{Start: 2 * i, End: 2*i + 1, Advance: 10, Paint: func(*woxui.DisplayList, woxui.Rect) {
			painted = append(painted, i)
		}})
	}
	list := &woxui.DisplayList{}
	list.PushClipRect(woxui.Rect{Width: 100, Height: 28})
	drawTextField(list, woxui.Rect{Y: -35, Width: 100, Height: 100}, state, woxui.TextStyle{Size: 14}, runs, woxui.Color{}, ControlTheme{}, false, false, false, 5, 20, 0, 0, true, nil, textFieldWrap{})
	if !slices.Equal(painted, []int{1, 2, 3}) {
		t.Fatalf("painted lines = %v, want both partial edges and the visible line between them", painted)
	}
}

// A field shares one wrap until the painter gets a different width or the IME replaces backing text.
func TestTextFieldWrapMatchesPaintGeometry(t *testing.T) {
	style := woxui.TextStyle{Size: 14}
	measurer := &fakeTextMeasurer{charWidth: 10}
	base := textFieldWrap{width: 40, lines: textFieldRichLines("abcd", measurer, style, 40, true, nil)}
	lines := base.displayLines([]rune("abcd"), "", measurer, style, 40, true, nil)
	if &lines[0] != &base.lines[0] {
		t.Fatal("unchanged paint geometry reshaped the backing text")
	}
	narrow := base.displayLines([]rune("abcd"), "", measurer, style, 20, true, nil)
	composed := base.displayLines([]rune("ab中文cd"), "中文", measurer, style, 40, true, nil)
	if len(narrow) != 2 || narrow[0].text != "ab" || len(composed) != 2 || composed[0].text != "ab中文" {
		t.Fatalf("narrow = %+v, composed = %+v", narrow, composed)
	}
}

// TestTextFieldSelectionClipsOriginalLine prevents selected text from being
// independently laid out and painted over the unselected glyphs.
func TestTextFieldSelectionClipsOriginalLine(t *testing.T) {
	var clips, positions []woxui.Rect
	runs := make([]TextFieldRichRun, 3)
	for index := range runs {
		runs[index] = TextFieldRichRun{Start: index, End: index + 1, Advance: 10,
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				clip, ok := list.ClipRect()
				if !ok {
					t.Fatal("selection painted without clipping out the other text color")
				}
				clips = append(clips, clip)
				positions = append(positions, bounds)
			},
		}
	}
	list := &woxui.DisplayList{}
	drawTextField(list, woxui.Rect{Width: 30, Height: 40},
		woxui.TextEditingState{Text: "中A文", Selection: woxui.TextSelection{Anchor: 1, Focus: 2}},
		woxui.TextStyle{Size: 14}, runs, woxui.Color{}, ControlTheme{}, true, false, false, 2, 20, 0, 0, false, nil, textFieldWrap{})
	if len(clips) != 9 {
		t.Fatalf("paint calls = %d, want the same three segments in each color region", len(clips))
	}
	for index := range clips {
		wantClip := woxui.Rect{X: float32(index / 3 * 10), Width: 10, Height: 20}
		wantPosition := woxui.Rect{X: float32(index % 3 * 10), Width: 10, Height: 20}
		if clips[index] != wantClip || positions[index] != wantPosition {
			t.Fatalf("paint %d: clip %v, position %v; want %v, %v", index, clips[index], positions[index], wantClip, wantPosition)
		}
	}
	if _, active := list.ClipRect(); active {
		t.Fatal("selection clip was not restored")
	}
}

func TestUnfocusedSingleLineFieldKeepsOverflowLeftAligned(t *testing.T) {
	measurer := &fakeTextMeasurer{charWidth: 10}
	runes := []rune("abcdefghijklmnopqrstuvwxyz")
	style := woxui.TextStyle{Size: 14}
	if got := textFieldHorizontalOffset(false, runes, len(runes), style, 40, measurer); got != 0 {
		t.Fatalf("unfocused overflow offset = %v, want 0 so the start stays visible", got)
	}
	if got := textFieldHorizontalOffset(true, runes, len(runes), style, 40, measurer); got <= 0 {
		t.Fatalf("focused overflow offset = %v, want the caret to stay in view", got)
	}
}

func TestSingleLineTextFieldDefaultsToVerticalCenter(t *testing.T) {
	singleLine := WoxTextField(TextFieldProps{ID: "single"}).(woxwidget.Stateful).Widget.(TextFieldProps)
	if singleLine.TextAlignmentY != 0.5 {
		t.Fatalf("single-line vertical alignment = %v, want 0.5", singleLine.TextAlignmentY)
	}

	multiline := WoxTextField(TextFieldProps{ID: "multi", MaxLines: 2}).(woxwidget.Stateful).Widget.(TextFieldProps)
	if multiline.TextAlignmentY != 0 {
		t.Fatalf("multiline vertical alignment = %v, want 0", multiline.TextAlignmentY)
	}
}

// TestShortTextFieldDoesNotScrollOnTyping covers a line box taller than the content viewport.
func TestShortTextFieldDoesNotScrollOnTyping(t *testing.T) {
	field := WoxTextField(TextFieldProps{ID: "project-name", Width: 200, Height: 32, Value: "Wox"}).(woxwidget.Stateful)
	state := field.CreateState().(*textFieldState)
	state.InitState(woxwidget.StateContext{}, field.Widget)
	for _, value := range []string{"Wox", "Wox1", "Wox12", "Wox123"} {
		state.controller.SetText(value, false)
		state.Build(woxwidget.StateContext{}, field.Widget)
		if state.verticalOffset != 0 {
			t.Fatalf("value %q: vertical offset = %v, want 0", value, state.verticalOffset)
		}
	}
}

func TestMultilineTextFieldStillScrollsToCaret(t *testing.T) {
	field := WoxTextField(TextFieldProps{ID: "multiline", Width: 200, Height: 56, MaxLines: 2, Value: "one\ntwo\nthree"}).(woxwidget.Stateful)
	state := field.CreateState().(*textFieldState)
	state.InitState(woxwidget.StateContext{}, field.Widget)
	state.Build(woxwidget.StateContext{}, field.Widget)
	if state.verticalOffset != 20 {
		t.Fatalf("last line offset = %v, want 20", state.verticalOffset)
	}
	state.controller.SetCaret(1)
	state.Build(woxwidget.StateContext{}, field.Widget)
	if state.verticalOffset != 0 {
		t.Fatalf("first line offset = %v, want 0", state.verticalOffset)
	}
}

func TestTextFieldDismissibleChipAnimatesHover(t *testing.T) {
	field := WoxTextField(TextFieldProps{
		ID: "urls", Width: 200, Height: 40,
		OnDismissRun: func(int, int) bool { return true },
		Theme:        ControlTheme{Error: woxui.Color{R: 200, A: 255}},
	}).(woxwidget.Stateful)
	state := field.CreateState().(*textFieldState)
	state.InitState(woxwidget.StateContext{}, field.Widget)
	idle := state.Build(woxwidget.StateContext{}, field.Widget).(woxwidget.AnimatedFloat)
	if idle.Target != 0 || idle.Duration != tokenChipDismissMs*time.Millisecond || idle.Curve != woxwidget.AnimationEaseInOutCubic {
		t.Fatalf("idle dismiss animation = target %.0f duration %s curve %d", idle.Target, idle.Duration, idle.Curve)
	}
	state.hasHoveredDismiss = true
	hovered := state.Build(woxwidget.StateContext{}, field.Widget).(woxwidget.AnimatedFloat)
	if hovered.Target != 1 {
		t.Fatalf("hovered dismiss animation target = %.0f, want 1 so the close control eases in", hovered.Target)
	}
}

func TestTextFieldHoverUsesSharedOverlayAndSkipsDisabledFields(t *testing.T) {
	base := woxui.Color{R: 20, G: 30, B: 40, A: 255}
	foreground := woxui.Color{R: 220, G: 230, B: 240, A: 255}
	build := func(disabled, disableHover, focused bool) woxwidget.Gesture {
		field := WoxTextField(TextFieldProps{ID: "hover", Width: 200, Height: 40, Background: base, Disabled: disabled, DisableHover: disableHover, Theme: ControlTheme{Text: foreground}}).(woxwidget.Stateful)
		state := field.CreateState().(*textFieldState)
		state.InitState(woxwidget.StateContext{}, field.Widget)
		state.hovered = true
		state.focusNode.UpdateFocus(focused)
		return state.Build(woxwidget.StateContext{}, field.Widget).(woxwidget.EditableText).Child.(woxwidget.Gesture)
	}

	hovered := build(false, false, false)
	if hovered.OnHoverAt == nil || hovered.Child.(woxwidget.Container).Color != controlHoverColor(base, foreground) {
		t.Fatal("enabled text field did not expose the shared hover treatment")
	}
	disabled := build(true, false, false)
	if disabled.OnHoverAt != nil || disabled.Child.(woxwidget.Container).Color != base {
		t.Fatal("disabled text field should not react to hover")
	}
	optedOut := build(false, true, false)
	if optedOut.OnHoverAt != nil || optedOut.Child.(woxwidget.Container).Color != base {
		t.Fatal("text field with hover disabled should not react to hover")
	}
	focused := build(false, false, true)
	if focused.Child.(woxwidget.Container).Color != base {
		t.Fatal("focused text field should not draw its hover treatment")
	}
}

func TestTextFieldScrolledOffsetConsumesOnlyMovableWheelDeltas(t *testing.T) {
	if next, changed := textFieldScrolledOffset(0, 240, -40); next != 40 || !changed {
		t.Fatalf("scroll down = %.0f, %v, want 40, true", next, changed)
	}
	if next, changed := textFieldScrolledOffset(240, 240, -20); next != 240 || changed {
		t.Fatalf("scroll at bottom = %.0f, %v, want 240, false", next, changed)
	}
	if next, changed := textFieldScrolledOffset(40, 240, 20); next != 20 || !changed {
		t.Fatalf("scroll up = %.0f, %v, want 20, true", next, changed)
	}
}

func TestTextFieldCompositionDoesNotPublishCommittedSelection(t *testing.T) {
	controller := woxwidget.NewTextEditingController("")
	var selections []woxui.TextSelection
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{
			ID: "compose", Width: 200, Height: 32, Controller: controller,
			OnSelectionChanged: func(selection woxui.TextSelection) { selections = append(selections, selection) },
		})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	defer host.Dispose()
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 32}, Scale: 1})
	host.RequestFocus("compose")
	for _, marked := range []string{"n", "ni", "", "ni"} {
		host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCompose, Text: marked})
		if len(selections) != 0 || controller.State().Composition != marked {
			t.Fatalf("composition %q should leave the committed selection alone, got %v", marked, selections)
		}
	}
	host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: "你"})
	if len(selections) != 1 || selections[0] != (woxui.TextSelection{Anchor: 1, Focus: 1}) {
		t.Fatalf("selection after commit = %v", selections)
	}
}

func TestMultilineTextFieldOwnsStandardEditingShortcutsBeforeParent(t *testing.T) {
	controller := woxwidget.NewTextEditingController("alpha\nbeta")
	controller.SetCaret(5)
	controller.InsertText(" changed")
	parentCalls := 0
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{
			ID: "multi-shortcuts", Width: 200, Height: 80, MaxLines: 4, Controller: controller,
			OnKey: func(woxui.KeyEvent) bool {
				parentCalls++
				return true
			},
		})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	displayList := &woxui.DisplayList{}
	host.Frame(displayList, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 80}, PixelSize: woxui.PixelSize{Width: 200, Height: 80}, Scale: 1})
	host.RequestFocus("multi-shortcuts")
	primary := woxui.KeyModifierControl | woxui.KeyModifierMeta

	if !host.Key(woxui.KeyEvent{Key: woxui.Key("a"), Modifiers: primary, Down: true}) || controller.SelectedText() != controller.Text() {
		t.Fatalf("Ctrl+A selection = %q, want all text", controller.SelectedText())
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.Key("z"), Modifiers: primary, Down: true}) || controller.Text() != "alpha\nbeta" {
		t.Fatalf("Ctrl+Z text = %q, want original multiline value", controller.Text())
	}
	word := woxui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		word = woxui.KeyModifierAlt
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.KeyBackspace, Modifiers: word, Down: true}) || controller.Text() != "\nbeta" {
		t.Fatalf("word+Backspace text = %q, want previous word deleted", controller.Text())
	}
	if parentCalls != 0 {
		t.Fatalf("parent shortcut handler called %d times, want standard editing shortcuts retained by the field", parentCalls)
	}
}

func TestTextFieldOnSelectAllReplacesDefault(t *testing.T) {
	controller := woxwidget.NewTextEditingController("alpha")
	controller.SetCaret(2)
	called := false
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{
			ID: "custom-select-all", Width: 200, Height: 40, Controller: controller,
			OnSelectAll: func() bool {
				called = true
				return true
			},
		})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	displayList := &woxui.DisplayList{}
	host.Frame(displayList, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 40}, PixelSize: woxui.PixelSize{Width: 200, Height: 40}, Scale: 1})
	host.RequestFocus("custom-select-all")
	primary := woxui.KeyModifierControl | woxui.KeyModifierMeta
	if !host.Key(woxui.KeyEvent{Key: woxui.Key("a"), Modifiers: primary, Down: true}) || !called {
		t.Fatal("Ctrl+A should invoke OnSelectAll")
	}
	if controller.SelectedText() != "" {
		t.Fatalf("OnSelectAll true should skip the field select-all, got %q", controller.SelectedText())
	}
}

func TestProtectedTextFieldRejectsCopyAndCut(t *testing.T) {
	controller := woxwidget.NewTextEditingController("secret")
	controller.SelectAll()
	provider := &memoryClipboard{}
	SetClipboardProvider(provider)
	t.Cleanup(func() { SetClipboardProvider(nil) })

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{ID: "password", Width: 200, Height: 40, Protected: true, Controller: controller})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	displayList := &woxui.DisplayList{}
	host.Frame(displayList, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 40}, PixelSize: woxui.PixelSize{Width: 200, Height: 40}, Scale: 1})
	host.RequestFocus("password")
	primary := woxui.KeyModifierControl | woxui.KeyModifierMeta

	if !host.Key(woxui.KeyEvent{Key: woxui.Key("c"), Modifiers: primary, Down: true}) {
		t.Fatal("Ctrl+C should be handled on protected fields")
	}
	if provider.text != "" {
		t.Fatalf("protected copy wrote %q", provider.text)
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.Key("x"), Modifiers: primary, Down: true}) || controller.Text() != "secret" {
		t.Fatalf("protected cut changed text to %q", controller.Text())
	}
	if provider.text != "" {
		t.Fatalf("protected cut wrote %q", provider.text)
	}
}

func TestSingleLineTextFieldFiltersNewlinesOnPaste(t *testing.T) {
	controller := woxwidget.NewTextEditingController("")
	provider := &memoryClipboard{text: "a\r\nb\nc"}
	SetClipboardProvider(provider)
	t.Cleanup(func() { SetClipboardProvider(nil) })

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{ID: "single-line", Width: 200, Height: 40, Controller: controller})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	displayList := &woxui.DisplayList{}
	host.Frame(displayList, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 40}, PixelSize: woxui.PixelSize{Width: 200, Height: 40}, Scale: 1})
	host.RequestFocus("single-line")
	primary := woxui.KeyModifierControl | woxui.KeyModifierMeta
	if !host.Key(woxui.KeyEvent{Key: woxui.Key("v"), Modifiers: primary, Down: true}) || controller.Text() != "abc" {
		t.Fatalf("paste = %q, want abc", controller.Text())
	}
}

func TestTextFieldOnPasteRunsForEmptyClipboard(t *testing.T) {
	controller := woxwidget.NewTextEditingController("keep")
	provider := &memoryClipboard{}
	SetClipboardProvider(provider)
	t.Cleanup(func() { SetClipboardProvider(nil) })
	called := false
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{
			ID: "notes", Width: 200, Height: 40, Controller: controller,
			OnPaste: func(value string) bool {
				called = true
				return value == ""
			},
		})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 40}, PixelSize: woxui.PixelSize{Width: 200, Height: 40}, Scale: 1})
	host.RequestFocus("notes")
	primary := woxui.KeyModifierControl | woxui.KeyModifierMeta
	if !host.Key(woxui.KeyEvent{Key: woxui.Key("v"), Modifiers: primary, Down: true}) || !called {
		t.Fatal("empty clipboard must still invoke OnPaste so images can be handled")
	}
	if controller.Text() != "keep" {
		t.Fatalf("empty handled paste mutated text to %q", controller.Text())
	}
}

func TestReadOnlyTextFieldAllowsSelectAndCopy(t *testing.T) {
	controller := woxwidget.NewTextEditingController("readable")
	provider := &memoryClipboard{}
	SetClipboardProvider(provider)
	t.Cleanup(func() { SetClipboardProvider(nil) })

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{ID: "readonly", Width: 200, Height: 40, ReadOnly: true, Controller: controller})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	displayList := &woxui.DisplayList{}
	host.Frame(displayList, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 40}, PixelSize: woxui.PixelSize{Width: 200, Height: 40}, Scale: 1})
	host.RequestFocus("readonly")
	primary := woxui.KeyModifierControl | woxui.KeyModifierMeta
	if !host.Key(woxui.KeyEvent{Key: woxui.Key("a"), Modifiers: primary, Down: true}) || controller.SelectedText() != "readable" {
		t.Fatalf("readonly select all = %q", controller.SelectedText())
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.Key("c"), Modifiers: primary, Down: true}) || provider.text != "readable" {
		t.Fatalf("readonly copy = %q", provider.text)
	}
	if host.Key(woxui.KeyEvent{Key: woxui.Key("v"), Modifiers: primary, Down: true}) && controller.Text() != "readable" {
		t.Fatalf("readonly paste mutated text to %q", controller.Text())
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.KeyArrowLeft, Modifiers: woxui.KeyModifierShift, Down: true}) {
		t.Fatal("readonly shift+left should adjust selection")
	}
	if controller.State().Selection.Collapsed() {
		t.Fatal("readonly shift+left should keep a non-empty selection from select-all")
	}
}

func TestTextFieldShiftClickExtendsAndKeepsSelection(t *testing.T) {
	controller := woxwidget.NewTextEditingController("abcdefghij")
	measurer := &fakeTextMeasurer{charWidth: 10}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{
			ID: "field", Label: "Field", Width: 200, Height: 40,
			Padding:    woxwidget.Insets{Left: 0, Top: 0, Right: 0, Bottom: 0},
			Style:      woxui.TextStyle{Size: 14},
			Controller: controller,
			Measurer:   measurer,
		})
	})
	defer host.Dispose()
	host.AttachServices(&hotkeyRecorderHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 40}, Scale: 1})

	click := func(x float32, modifiers woxui.KeyModifiers) {
		p := woxui.Point{X: x, Y: 14}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: p, Modifiers: modifiers})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: p})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 40}, Scale: 1})
	}

	// Default TextField padding applies when Padding is zero (Left: 12, Top: 9).
	// Click near offset 2 (x = 12 + 20 = 32), then Shift+Click near offset 6 (x = 12 + 60 = 72).
	click(32, 0)
	if sel := controller.State().Selection; sel.Anchor != 2 || sel.Focus != 2 {
		t.Fatalf("initial caret = %#v, want 2..2", sel)
	}
	click(72, woxui.KeyModifierShift)
	if got := controller.SelectedText(); got != "cdef" {
		t.Fatalf("shift-click selected = %q (sel=%#v), want %q", got, controller.State().Selection, "cdef")
	}
	// A second Shift+Click keeps the original anchor (2) and moves focus to offset 8.
	click(92, woxui.KeyModifierShift)
	if got := controller.SelectedText(); got != "cdefgh" {
		t.Fatalf("second shift-click selected = %q (sel=%#v), want %q", got, controller.State().Selection, "cdefgh")
	}
}

func TestTextFieldGlyphHitIgnoresEmptySpaceAroundText(t *testing.T) {
	measurer := &fakeTextMeasurer{charWidth: 10}
	state := woxui.TextEditingState{Text: "sadf\nmore"}
	style := woxui.TextStyle{Size: 14}
	const lineHeight = float32(24)
	hit := func(x, y float32) (int, bool) {
		return textFieldGlyphHitAt(state, measurer, style, nil, 100, lineHeight, 0, 400, textFieldRichLines(state.Text, measurer, style, 400, true, nil), true, woxui.Point{X: x, Y: y})
	}
	if _, ok := hit(15, 10); !ok {
		t.Fatal("pointer over the first-line glyphs must hit")
	}
	if _, ok := hit(200, 10); ok {
		t.Fatal("pointer past the end of a short line must not count as a glyph hit")
	}
	if _, ok := hit(15, 60); ok {
		t.Fatal("pointer below the last line must not count as a glyph hit")
	}
	if _, ok := hit(-4, 10); ok {
		t.Fatal("pointer in the left gutter must not count as a glyph hit")
	}
}

func TestTextFieldParagraphGapSeparatesBlocksButNotWrappedLines(t *testing.T) {
	style := woxui.TextStyle{Size: 14}
	value := "abcdefghij\nnext"
	runs := []TextFieldRichRun{{Start: 0, End: 10, BlockGap: 12}}
	lines := textFieldRichLines(value, &fakeTextMeasurer{charWidth: 10}, style, 50, true, runs)
	if len(lines) != 3 {
		t.Fatalf("lines = %#v, want two wrapped lines plus the next paragraph", lines)
	}
	if lines[0].gapAfter != 0 || lines[1].gapAfter != 12 || lines[2].gapAfter != 0 {
		t.Fatalf("gaps = %v %v %v, want the gap only after the paragraph", lines[0].gapAfter, lines[1].gapAfter, lines[2].gapAfter)
	}
	layout := textFieldLayoutLines(lines, 24)
	if layout.top(1) != 24 || layout.top(2) != 60 || layout.total != 84 {
		t.Fatalf("tops = %v %v total %v, want wrapped lines tight and the next paragraph 12 units lower", layout.top(1), layout.top(2), layout.total)
	}
	if layout.lineIndexAt(50) != 1 || layout.lineIndexAt(56) != 2 {
		t.Fatalf("gap hit = %d/%d, want the closer paragraph", layout.lineIndexAt(50), layout.lineIndexAt(56))
	}
	padding := woxwidget.Insets{Top: 12}
	plain := TextFieldVisualHeight("first\nsecond", nil, style, 200, 24, padding, nil)
	height := TextFieldVisualHeight("first\nsecond", nil, style, 200, 24, padding, []TextFieldRichRun{{Start: 0, End: 5, BlockGap: 12}})
	if height != plain+12 {
		t.Fatalf("spaced height %v, plain %v, want one paragraph gap", height, plain)
	}
}

func TestTextFieldBlockGapBeforeCollapsesAndSurvivesComposition(t *testing.T) {
	style := woxui.TextStyle{Size: 14}
	// Wrapped heading at start of field, preceded by a top gap and followed by a paragraph gap.
	value := "abcdefghij\nnext"
	runs := []TextFieldRichRun{
		{Start: 0, End: 10, BlockGapBefore: 16, BlockGap: 8},
		{Start: 11, End: 15, BlockGapBefore: 20},
	}
	lines := textFieldRichLines(value, &fakeTextMeasurer{charWidth: 10}, style, 50, true, runs)
	if len(lines) != 3 {
		t.Fatalf("lines = %#v, want two wrapped lines plus the next block", lines)
	}
	if lines[0].gapBefore != 16 || lines[1].gapBefore != 0 || lines[2].gapBefore != 20 {
		t.Fatalf("gapBefore = %v %v %v, want top gap only on block start lines", lines[0].gapBefore, lines[1].gapBefore, lines[2].gapBefore)
	}
	layout := textFieldLayoutLines(lines, 24)
	// Line 0 starts at 16, wrapped line 1 at 40, line 2 collapses max(8, 20)=20 -> 64+20=84.
	if layout.top(0) != 16 || layout.top(1) != 40 || layout.top(2) != 84 || layout.total != 108 {
		t.Fatalf("tops = %v %v %v total %v, want collapsed margins", layout.top(0), layout.top(1), layout.top(2), layout.total)
	}
	if layout.lineIndexAt(4) != 0 || layout.lineIndexAt(70) != 1 || layout.lineIndexAt(78) != 2 {
		t.Fatalf("gap hit = %d/%d/%d, want closest line", layout.lineIndexAt(4), layout.lineIndexAt(70), layout.lineIndexAt(78))
	}
	// IME composition starting at the beginning of a heading preserves its BlockGapBefore.
	composedStart := textFieldCompositionRichRuns(woxui.TextEditingState{
		Text:        "Title",
		Selection:   woxui.TextSelection{Anchor: 0, Focus: 0},
		Composition: "a",
	}, []TextFieldRichRun{{Start: 0, End: 5, BlockGapBefore: 20, LineBox: 25}})
	composedLines := textFieldRichLines("aTitle", nil, style, 200, true, composedStart)
	if composedLines[0].gapBefore != 20 || composedLines[0].box != 25 {
		t.Fatalf("composed start gapBefore=%v box=%v, want 20/25", composedLines[0].gapBefore, composedLines[0].box)
	}
	// IME composition splitting the middle of a heading clears BlockGapBefore on the right half and BlockGap on the left.
	composedMid := textFieldCompositionRichRuns(woxui.TextEditingState{
		Text:        "Title",
		Selection:   woxui.TextSelection{Anchor: 2, Focus: 2},
		Composition: "x",
	}, []TextFieldRichRun{{Start: 0, End: 5, BlockGapBefore: 20, BlockGap: 10}})
	if len(composedMid) != 2 || composedMid[0].BlockGap != 0 || composedMid[0].BlockGapBefore != 20 || composedMid[1].BlockGapBefore != 0 || composedMid[1].BlockGap != 10 {
		t.Fatalf("composed mid runs = %#v, want edge gaps kept only on outer halves", composedMid)
	}
}

func TestTextFieldVisualLineCountUsesHardBreaksWithoutWindow(t *testing.T) {
	if got := TextFieldVisualLineCount("", nil, woxui.TextStyle{Size: 13}, 200, nil); got != 1 {
		t.Fatalf("empty line count = %d, want 1", got)
	}
	if got := TextFieldVisualLineCount("a\nb\nc", nil, woxui.TextStyle{Size: 13}, 200, nil); got != 3 {
		t.Fatalf("hard-break line count = %d, want 3", got)
	}
	if got := TextFieldVisualLineIndex("a\nb\nc", 4, nil, woxui.TextStyle{Size: 13}, 200, nil); got != 2 {
		t.Fatalf("caret line = %d, want 2", got)
	}
}

func TestTextFieldVisualContentSizeHonorsChipAdvanceWithoutWindow(t *testing.T) {
	tag := "{plugin:notes}"
	end := len([]rune(tag))
	run := NewTokenChipRun(0, end, "@Notes", nil, ControlTheme{})
	size := TextFieldVisualContentSize(tag+" hi", nil, woxui.TextStyle{Size: 13}, 400, 19, []TextFieldRichRun{run})
	if size.Height != 19 {
		t.Fatalf("height = %.0f, want 19", size.Height)
	}
	if size.Width < run.Advance {
		t.Fatalf("width = %.0f, want at least chip advance %.0f", size.Width, run.Advance)
	}
}

func TestTextFieldLinesSoftWrapPreservesOffsets(t *testing.T) {
	lines := textFieldLines("hello world", nil, woxui.TextStyle{Size: 12}, 0, true)
	if len(lines) != 1 || lines[0].text != "hello world" {
		t.Fatalf("without window soft wrap should stay hard-only, got %#v", lines)
	}
	hard := textFieldLines("a\nb", nil, woxui.TextStyle{}, 0, false)
	if len(hard) != 2 || hard[0].text != "a" || hard[1].text != "b" {
		t.Fatalf("hard lines = %#v", hard)
	}
}

func TestTextFieldLinesSoftWrapUsesGraphemeClusters(t *testing.T) {
	measurer := &fakeTextMeasurer{charWidth: 10}
	style := woxui.TextStyle{Size: 12}

	// Width 70 fits "hello w" so the break prefers the space after "hello ".
	spaceWrapped := textFieldLines("hello world", measurer, style, 70, true)
	if len(spaceWrapped) != 2 || spaceWrapped[0].text != "hello " || spaceWrapped[1].text != "world" {
		t.Fatalf("space wrap = %#v", spaceWrapped)
	}
	if spaceWrapped[0].start != 0 || spaceWrapped[0].end != 6 || spaceWrapped[1].start != 6 || spaceWrapped[1].end != 11 {
		t.Fatalf("space wrap offsets = %#v", spaceWrapped)
	}

	cjk := textFieldLines("中文测试内容", measurer, style, 30, true)
	if len(cjk) < 2 {
		t.Fatalf("cjk wrap expected multiple lines, got %#v", cjk)
	}
	for _, line := range cjk {
		if line.end < line.start {
			t.Fatalf("invalid offsets %#v", line)
		}
		if string([]rune("中文测试内容")[line.start:line.end]) != line.text {
			t.Fatalf("line text/offset mismatch %#v", line)
		}
	}

	emoji := "✈️✈️✈️"
	emojiLines := textFieldLines(emoji, measurer, style, 25, true)
	if len(emojiLines) < 2 {
		t.Fatalf("emoji wrap expected multiple lines, got %#v", emojiLines)
	}
	for _, line := range emojiLines {
		spans := woxui.GraphemeSpans(line.text)
		joined := ""
		for _, span := range spans {
			joined += span.Text
		}
		if joined != line.text {
			t.Fatalf("emoji line split a grapheme: %#v", line)
		}
		runes := []rune(emoji)
		if line.text != string(runes[line.start:line.end]) {
			t.Fatalf("emoji offsets mismatch %#v", line)
		}
	}

	longWord := textFieldLines("supercalifragilistic", measurer, style, 40, true)
	if len(longWord) < 2 {
		t.Fatalf("long word wrap expected multiple lines, got %#v", longWord)
	}
	narrow := textFieldLines("ab", measurer, style, 5, true)
	if len(narrow) != 2 || narrow[0].text != "a" || narrow[1].text != "b" {
		t.Fatalf("narrow wrap = %#v", narrow)
	}

	// The space after a list marker must not steal the first line from following CJK.
	markerCJK := textFieldLines("☐ 顺序复制，进入顺序复制模式", measurer, style, 50, true)
	if len(markerCJK) < 2 || markerCJK[0].text == "☐ " {
		t.Fatalf("CJK after a list marker must stay on the first line, got %#v", markerCJK)
	}
}

func TestTextFieldRichLinesKeepsCJKBesideCheckbox(t *testing.T) {
	measurer := &fakeTextMeasurer{charWidth: 10}
	style := woxui.TextStyle{Size: 12}
	value := "☐ 顺序复制，进入顺序复制模式，标记为1, 2, 3, 4, 5的将按照这个顺序复制"
	runs := []TextFieldRichRun{{Start: 0, End: 1, Advance: 16, HideText: true, HangingIndent: true}}
	lines := textFieldRichLines(value, measurer, style, 80, true, runs)
	if len(lines) < 2 {
		t.Fatalf("long task should wrap, got %#v", lines)
	}
	if lines[0].text == "☐ " || !strings.Contains(lines[0].text, "顺") {
		t.Fatalf("first line = %q, want checkbox plus CJK", lines[0].text)
	}
	hang := float32(26)
	for index, line := range lines {
		if index == 0 {
			if line.indent != 0 {
				t.Fatalf("first line indent = %v, want 0", line.indent)
			}
			continue
		}
		if line.indent != hang {
			t.Fatalf("wrapped line %d indent = %v, want %v so text stays under the first glyph", index, line.indent, hang)
		}
	}
}

func (m *fakeTextMeasurer) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	width := m.charWidth
	if width <= 0 {
		width = 10
	}
	return woxui.TextMetrics{Size: woxui.Size{Width: float32(len([]rune(text))) * width, Height: style.Size}}, nil
}

func TestTextFieldTrailingHandleSitsInLeadingGutter(t *testing.T) {
	measurer := &fakeTextMeasurer{charWidth: 10}
	style := woxui.TextStyle{Size: 14}
	single := woxui.TextEditingState{Text: "☐ task"}
	bounds, ok := textFieldTrailingHandleBounds(textFieldRichLines(single.Text, measurer, style, 200, true, nil), 24, 0, 80, 16, 0, 6, 16)
	if !ok || bounds.Width != 16 || bounds.Height != 16 {
		t.Fatalf("handle bounds = %#v ok=%t", bounds, ok)
	}
	if bounds.X >= 0 || bounds.Y != 4 {
		t.Fatalf("single-line handle origin = %+v, want left gutter and vertically centered", bounds)
	}
	wrapped := woxui.TextEditingState{Text: "☐ 12345678901234567890"}
	end := len([]rune(wrapped.Text))
	lines := textFieldRichLines(wrapped.Text, measurer, style, 80, true, nil)
	if len(lines) < 2 {
		t.Fatalf("wrapped lines = %d, want at least two visual lines", len(lines))
	}
	bounds, ok = textFieldTrailingHandleBounds(lines, 24, 0, 200, 16, 0, end, 16)
	if !ok {
		t.Fatal("wrapped handle bounds missing")
	}
	if bounds.X >= 0 || bounds.Y != 4 {
		t.Fatalf("wrapped handle = %+v, want first-line left gutter", bounds)
	}
}

func TestTextFieldExposesVisualLineSemantics(t *testing.T) {
	controller := woxwidget.NewTextEditingController("☐ 第一行\n第二行")
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{ID: "notes.editor", Width: 200, Height: 80, MaxLines: 8, Controller: controller, ExposeVisualLines: true})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	displayList := &woxui.DisplayList{}
	host.Frame(displayList, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 80}, PixelSize: woxui.PixelSize{Width: 200, Height: 80}, Scale: 1})
	var found woxui.AccessibilityNode
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID == "notes.editor" {
			found = node
			break
		}
	}
	if len(found.TextLines) != 2 || found.TextLines[0].Text != "☐ 第一行" || found.TextLines[1].Text != "第二行" {
		t.Fatalf("visual lines = %#v, want two hard-wrapped editor lines", found.TextLines)
	}
}

func TestAccessibilityLinesFromTextFieldKeepHangingIndent(t *testing.T) {
	got := accessibilityLinesFromTextField([]textFieldLine{
		{text: "☐ 顺序复制，进入顺序复制模式", indent: 0},
		{text: "标记为1, 2, 3, 4, 5的将按照这个顺序复制", indent: 26},
	})
	if len(got) != 2 || got[0].Text == "☐ " || !strings.Contains(got[0].Text, "顺") || got[0].Indent != 0 {
		t.Fatalf("first visual line = %#v, want checkbox plus CJK", got)
	}
	if got[1].Indent != 26 || strings.HasPrefix(got[1].Text, "☐") {
		t.Fatalf("wrapped visual line = %#v, want hanging indent under the first glyph", got[1])
	}
}

func TestEditableTextExposesSelectionSemantics(t *testing.T) {
	controller := woxwidget.NewTextEditingController("hello")
	controller.SetSelection(1, 4)
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{ID: "semantic", Width: 200, Height: 40, Controller: controller})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	displayList := &woxui.DisplayList{}
	host.Frame(displayList, woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 40}, PixelSize: woxui.PixelSize{Width: 200, Height: 40}, Scale: 1})
	tree := host.Snapshot().Tree
	var found bool
	for _, node := range tree.Nodes {
		if node.AutomationID != "semantic" {
			continue
		}
		found = true
		if !node.HasTextSelection || node.SelectionStart != 1 || node.SelectionEnd != 4 {
			t.Fatalf("selection semantics = %#v", node)
		}
		if !containsAccessibilityAction(node.Actions, woxui.AccessibilityActionSelectAll) || !containsAccessibilityAction(node.Actions, woxui.AccessibilityActionCopy) {
			t.Fatalf("actions = %v", node.Actions)
		}
	}
	if !found {
		t.Fatal("semantic text field node missing")
	}
}

func TestMultilineTextFieldHomeEndUsesVisualLine(t *testing.T) {
	controller := woxwidget.NewTextEditingController("alpha\nbeta")
	controller.SetCaret(8)
	lines := textFieldLines(controller.Text(), nil, woxui.TextStyle{}, 0, false)
	handled, changed := handleTextFieldControllerKey(controller, 4, lines, 80, nil, woxui.TextStyle{}, 0, false, woxui.KeyEvent{Key: woxui.KeyHome, Down: true})
	if !handled || changed || controller.State().Selection.Focus != 6 {
		t.Fatalf("visual home = handled %v changed %v focus %d", handled, changed, controller.State().Selection.Focus)
	}
	handled, changed = handleTextFieldControllerKey(controller, 4, lines, 80, nil, woxui.TextStyle{}, 0, false, woxui.KeyEvent{Key: woxui.KeyEnd, Down: true})
	if !handled || changed || controller.State().Selection.Focus != 10 {
		t.Fatalf("visual end = handled %v changed %v focus %d", handled, changed, controller.State().Selection.Focus)
	}
}

func TestTextFieldContextMenuUsesHostOverlay(t *testing.T) {
	controller := woxwidget.NewTextEditingController("hello")
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxTextField(TextFieldProps{ID: "menu-field", Width: 200, Height: 40, Controller: controller})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	displayList := &woxui.DisplayList{}
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 200, Height: 40}, PixelSize: woxui.PixelSize{Width: 200, Height: 40}, Scale: 1}
	host.Frame(displayList, frame)
	host.RequestFocus("menu-field")
	host.Pointer(woxui.PointerEvent{
		Kind: woxui.PointerDown, Button: woxui.PointerButtonSecondary,
		Position: woxui.Point{X: 24, Y: 20},
	})
	host.Frame(displayList, frame)
	if !host.HasOverlay() {
		t.Fatal("secondary tap should open a host overlay context menu")
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true}) {
		t.Fatal("escape should dismiss the context menu")
	}
	host.Frame(displayList, frame)
	if host.HasOverlay() {
		t.Fatal("escape should clear the host overlay")
	}
}

func TestPreferredColumnSurvivesShortLines(t *testing.T) {
	controller := woxwidget.NewTextEditingController("abcdef\nab\nxyzxyz")
	controller.SetCaret(5)
	lines := textFieldLines(controller.Text(), nil, woxui.TextStyle{}, 0, false)
	handled, changed := handleTextFieldControllerKey(controller, 8, lines, 80, nil, woxui.TextStyle{}, 0, false, woxui.KeyEvent{Key: woxui.KeyArrowDown, Down: true})
	if !handled || changed {
		t.Fatalf("arrow down = handled %v changed %v", handled, changed)
	}
	if focus := controller.State().Selection.Focus; focus != len([]rune("abcdef\nab")) {
		t.Fatalf("focus on short line = %d, want end of second line", focus)
	}
	handled, changed = handleTextFieldControllerKey(controller, 8, textFieldLines(controller.Text(), nil, woxui.TextStyle{}, 0, false), 80, nil, woxui.TextStyle{}, 0, false, woxui.KeyEvent{Key: woxui.KeyArrowDown, Down: true})
	if !handled || changed {
		t.Fatalf("second arrow down = handled %v changed %v", handled, changed)
	}
	if focus := controller.State().Selection.Focus; focus != len([]rune("abcdef\nab\nxyzxy")) {
		t.Fatalf("preferred column restore = %d, want column 5 on third line", focus)
	}
}

type memoryClipboard struct {
	text string
}

func (m *memoryClipboard) ReadText() (string, error) { return m.text, nil }
func (m *memoryClipboard) WriteText(text string) error {
	m.text = text
	return nil
}

type fakeTextMeasurer struct {
	charWidth float32
}

func containsAccessibilityAction(actions []woxui.AccessibilityAction, want woxui.AccessibilityAction) bool {
	for _, action := range actions {
		if action == want {
			return true
		}
	}
	return false
}

func TestFilterHelperUsedBySingleLineContract(t *testing.T) {
	if got := woxui.FilterSingleLineNewlines("keep\nme"); got != "keepme" {
		t.Fatalf("filter = %q", got)
	}
	got := woxui.FilterSingleLineNewlines("ok")
	if strings.Contains(got, "\n") {
		t.Fatalf("unexpected newline in %q", got)
	}
}

func TestTextFieldCompositionPreservesAndShiftsRichDecorations(t *testing.T) {
	marker := TextFieldRichRun{Start: 0, End: 1, Advance: 16, HideText: true}
	following := TextFieldRichRun{Start: 5, End: 6, Advance: 16, HideText: true}
	state := woxui.TextEditingState{Text: "☐ abc☐", Selection: woxui.TextSelection{Anchor: 2, Focus: 2}, Composition: "中文"}
	runs := textFieldCompositionRichRuns(state, []TextFieldRichRun{marker, following})
	if len(runs) != 2 || runs[0].Advance != 16 || runs[0].Start != 0 || runs[0].End != 1 {
		t.Fatalf("decoration before composition changed: %#v", runs)
	}
	if runs[1].Advance != 16 || runs[1].Start != 7 || runs[1].End != 8 {
		t.Fatalf("decoration after composition was not shifted: %#v", runs)
	}
}
