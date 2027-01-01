package component

import (
	"testing"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// A soft wrap may begin with Latin text even though the paragraph is RTL.
func TestPreviewParagraphDirection(t *testing.T) {
	m := fixedWidthMeasurer{charWidth: 10}
	value := "שלוםWox\nEnglish\n123 فارسی\nالعربية"
	lines := textFieldLines(value, m, woxui.TextStyle{Size: 14}, 40, true)
	visual := previewVisualLines(lines, value, 40, m, woxui.TextStyle{Size: 14}, nil)
	for i, line := range visual {
		if lines[i].visual != nil || lines[i].indent != 0 || line.text != lines[i].text {
			t.Fatal("modified cached text")
		}
		if line.text == "Wox" && line.indent != 10 {
			t.Errorf("wrapped Latin text lost RTL anchor: %+v", line)
		}
	}
	if len(visual) < 4 || visual[1].text != "Wox" || visual[2].visual != nil || visual[len(visual)-1].visual == nil {
		t.Fatalf("unexpected paragraph layout: %+v", visual)
	}
}

// Visual positions must map back to the original rune ranges even across bold/link boundaries.
func TestPreviewBidiHitTesting(t *testing.T) {
	m := fixedWidthMeasurer{charWidth: 10}
	style := woxui.TextStyle{Size: 14}
	value := "אב Wox 12"
	rich := []TextFieldRichRun{{Start: 3, End: 6, Style: style, Underline: true}}
	lines := previewVisualLines(textFieldRichLines(value, m, style, 130, true, rich), value, 130, m, style, rich)
	state := woxui.TextEditingState{Text: value}
	for x, want := range map[int]int{45: 3, 55: 4, 65: 5, 85: 7, 95: 8, 115: 1, 125: 0} {
		got, ok := textFieldGlyphHitAt(state, m, style, rich, 8, 22, 0, 130, lines, false, woxui.Point{X: float32(x), Y: 5})
		if !ok || got != want {
			t.Errorf("glyph at %d = %d, %v, want %d", x, got, ok, want)
		}
	}
	for x, want := range map[int]int{129: 0, 111: 2, 41: 3, 69: 6} {
		got := textFieldOffsetOnLines(state, m, style, rich, 8, 22, 0, 130, lines, false, woxui.Point{X: float32(x)})
		if got != want {
			t.Errorf("caret at %d = %d, want %d", x, got, want)
		}
	}
}

func TestMarkdownLeadingRTL(t *testing.T) {
	for value, want := range map[string]bool{"**123** سلام": true, "English שלום": false, "123": false, "فارسی": true, "[שלום](https://example.org)": true} {
		if markdownLeadingRTL(ParseMarkdown(value).blocks) != want {
			t.Errorf("wrong leading direction for %q", value)
		}
	}
}

// Decorations belong on the leading edge of each item, even in mixed lists.
func TestMarkdownBidiDecorations(t *testing.T) {
	props := MarkdownProps{ID: "bidi", FontSize: 14, Window: &woxui.Window{}}
	render := func(s string) woxwidget.Widget {
		return renderMarkdownBlock(ParseMarkdown(s).blocks[0], props, 300, new(int), new(int))
	}
	list := render("- שלום\n- English").(woxwidget.Flex)
	for i, markerIndex := range []int{1, 0} {
		row := list.Children[i].(woxwidget.Flex)
		if _, ok := row.Children[markerIndex].(woxwidget.Container).Child.(woxwidget.Align); !ok {
			t.Errorf("row %d marker on wrong edge", i)
		}
	}
	quote := render("> **سلام**").(woxwidget.Container).Child.(woxwidget.Container)
	if quote.RightBorderWidth <= 0 || quote.LeftBorderWidth != 0 {
		t.Error("expected right-hand quote bar")
	}
}

// The same logical selection may cross separated visual regions.
func TestPreviewBidiSelection(t *testing.T) {
	m := fixedWidthMeasurer{charWidth: 10}
	style := woxui.TextStyle{Size: 14}
	value := "אב ABC"
	var selected []woxui.Rect
	rich := []TextFieldRichRun{{Start: 0, End: 6, Style: style, DecoratePaint: func(list *woxui.DisplayList, bounds woxui.Rect, highlight bool, draw func()) {
		if highlight {
			clip, _ := list.ClipRect()
			selected = append(selected, clip)
		}
		draw()
	}}}
	lines := previewVisualLines(textFieldLines(value, m, style, 100, true), value, 100, m, style, rich)
	state := woxui.TextEditingState{Text: value, Selection: woxui.TextSelection{Anchor: 1, Focus: 4}}
	drawTextField(&woxui.DisplayList{}, woxui.Rect{Width: 100, Height: 20}, state, style, rich, woxui.Color{}, ControlTheme{}, false, false, true, 8, 20, 0, 0, true, m, textFieldWrap{width: 100, lines: lines})
	if len(selected) != 2 || selected[0].X != 40 || selected[0].Width != 10 || selected[1].X != 70 || selected[1].Width != 20 {
		t.Fatalf("selection clips: %+v", selected)
	}
}

// Neutral descendants should not decide the direction of their enclosing decoration.
func TestMarkdownNestedLeadingDirection(t *testing.T) {
	for value, want := range map[string]bool{"> 123\n\nשלום": true, "- 123\n- שלום": true, "> Latin\n\nשלום": false, "- 123\n- English\n- שלום": false, "> 123": false} {
		if markdownLeadingRTL(ParseMarkdown(value).blocks) != want {
			t.Errorf("wrong direction for %q", value)
		}
	}
}

// Exercise the same callbacks used by the read-only preview, including scroll ticks.
func TestPreviewRTLDrag(t *testing.T) {
	field := WoxTextField(TextFieldProps{
		ID: "rtl", Value: "אבג\nדהו\nזחט", Width: 100, Height: 20, Padding: woxwidget.Insets{Bottom: 1},
		LineHeight: 20, MaxLines: 8, ReadOnly: true, AutoDirection: true, Measurer: fixedWidthMeasurer{charWidth: 10},
	}).(woxwidget.Stateful)
	s := field.CreateState().(*textFieldState)
	ctx := woxwidget.StateContext{}
	s.InitState(ctx, field.Widget)
	s.controller.SetCaret(0)
	boundary := s.Build(ctx, field.Widget).(woxwidget.Boundary[readOnlyTextFieldBoundaryProps])
	gesture := boundary.Build(boundary.Props).(woxwidget.EditableText).Child.(woxwidget.Gesture)
	gesture.OnSelectionStart(woxui.Point{X: 99, Y: 5}, 0)
	gesture.OnSelectionExtend(woxui.Point{X: 89, Y: 5})
	if got := s.controller.SelectedText(); got != "א" {
		t.Errorf("drag selected %q", got)
	}
	s.dragScrollLocal = woxui.Point{X: 89, Y: 25}
	s.dragScrollEdge = 6
	s.applyDragScrollStep()
	if got := s.controller.SelectedText(); got != "אבג\nד" {
		t.Errorf("after scrolling selected %q", got)
	}
}

// A rightward traversal and its reverse must visit the same grapheme boundaries.
func TestPreviewVisualArrowKeys(t *testing.T) {
	m := fixedWidthMeasurer{charWidth: 10}
	style := woxui.TextStyle{Size: 14}
	for value, order := range map[string][]int{
		"abc אב 123": {0, 1, 2, 3, 7, 8, 9, 10, 6, 5, 4},
		"אבג":        {3, 2, 1, 0},
		"אב ABC":     {3, 4, 5, 6, 2, 1, 0},
		"א\u05b7ב":   {3, 2, 0},
		"A אבג B":    {0, 1, 2, 4, 3, 5, 6, 7},
	} {
		c := woxwidget.NewTextEditingController(value)
		lines := previewVisualLines(textFieldLines(value, m, style, 120, true), value, 120, m, style, nil)
		press := func(k woxui.Key, mods woxui.KeyModifiers) {
			handleTextFieldControllerKey(c, 8, lines, 20, m, style, 120, true, woxui.KeyEvent{Down: true, Key: k, Modifiers: mods})
		}
		c.SetCaret(order[0])
		for _, want := range order[1:] {
			press(woxui.KeyArrowRight, 0)
			if got := c.State().Selection.Focus; got != want {
				t.Errorf("%q Right got %d want %d", value, got, want)
				break
			}
		}
		c.SetCaret(order[0])
		press(woxui.KeyArrowRight, woxui.KeyModifierShift)
		if got := c.State().Selection; got.Anchor != order[0] || got.Focus != order[1] {
			t.Errorf("%q Shift+Right got %+v", value, got)
		}
		c.SetCaret(order[len(order)-1])
		for i := len(order) - 2; i >= 0; i-- {
			press(woxui.KeyArrowLeft, woxui.KeyModifierShift)
			if got := c.State().Selection; got.Anchor != order[len(order)-1] || got.Focus != order[i] {
				t.Errorf("%q Shift+Left got %+v want focus %d", value, got, order[i])
				break
			}
		}
		press(woxui.KeyArrowRight, 0)
		if got := c.State().Selection; !got.Collapsed() || got.Focus != order[len(order)-1] {
			t.Errorf("%q collapse right got %+v", value, got)
		}
	}
}

type ligatureMeasurer struct {
	fixedWidthMeasurer
	middle float32
}

// The isolated first letter is wider than the joined pair.
func (m ligatureMeasurer) MeasureText(value string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	if value == "ل" {
		return woxui.TextMetrics{Size: woxui.Size{Width: 24, Height: 16}}, nil
	}
	return m.fixedWidthMeasurer.MeasureText(value, style)
}

// Simulate a shaped cluster with either a shared edge or an explicit internal caret.
func (m ligatureMeasurer) MeasureTextCarets(_ string, style woxui.TextStyle) (woxui.TextMetrics, []float32, error) {
	metrics, _ := m.MeasureText("لا", style)
	return metrics, []float32{20, 20, 20, m.middle, 0, 0}, nil
}

// Both halves must be reachable even if the font supplies only the cluster edges.
func TestPreviewLigatureGeometry(t *testing.T) {
	m := ligatureMeasurer{fixedWidthMeasurer{charWidth: 10}, 20}
	style := woxui.TextStyle{Size: 14}
	value := "لا"
	var clips []woxui.Rect
	rich := []TextFieldRichRun{{Start: 0, End: 2, Style: style, DecoratePaint: func(list *woxui.DisplayList, _ woxui.Rect, highlight bool, draw func()) {
		if highlight {
			clip, _ := list.ClipRect()
			clips = append(clips, clip)
		}
		draw()
	}}}
	lines := previewVisualLines(textFieldLines(value, m, style, 100, true), value, 100, m, style, rich)
	if x := textFieldCaretX(lines[0], 1, m, style); x != 90 {
		t.Errorf("middle caret x=%v", x)
	}
	for x, want := range map[float32]int{99: 0, 91: 1, 89: 1, 81: 2} {
		if got := textFieldOffsetForX(lines[0], x, m, style); got != want {
			t.Errorf("x=%v got %d want %d", x, got, want)
		}
	}
	state := woxui.TextEditingState{Text: value, Selection: woxui.TextSelection{Anchor: 1, Focus: 2}}
	drawTextField(&woxui.DisplayList{}, woxui.Rect{Width: 100, Height: 20}, state, style, rich, woxui.Color{}, ControlTheme{}, false, false, true, 8, 20, 0, 0, true, m, textFieldWrap{width: 100, lines: lines})
	if len(clips) != 1 || clips[0].X != 80 || clips[0].Width != 10 {
		t.Errorf("selection clips %+v", clips)
	}
	// A real internal caret takes precedence over equal subdivision.
	m.middle = 7
	lines = previewVisualLines(textFieldLines(value, m, style, 100, true), value, 100, m, style, rich)
	if x := textFieldCaretX(lines[0], 1, m, style); x != 87 {
		t.Errorf("native middle caret x=%v", x)
	}
	if offset, ok := textFieldGlyphHitAt(state, m, style, rich, 8, 20, 0, 100, lines, false, woxui.Point{X: 88, Y: 5}); !ok || offset != 0 {
		t.Errorf("shaped glyph hit %d, %v", offset, ok)
	}
}

type previewBaselineMeasurer struct{}

// The taller run has a smaller descent, so the line needs both runs' metrics.
func (previewBaselineMeasurer) MeasureText(_ string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	if style.Size == 13 {
		return woxui.TextMetrics{Size: woxui.Size{Width: 24, Height: 16}, Baseline: 11}, nil
	}
	return woxui.TextMetrics{Size: woxui.Size{Width: 36, Height: 20}, Baseline: 17}, nil
}

// Markdown centers the combined 22-unit box, not each style separately.
func TestMarkdownVisualLineBaseline(t *testing.T) {
	m := previewBaselineMeasurer{}
	value, rich, _ := markdownRunsContent(ParseMarkdown("שלום `code`").blocks[0].runs, 14, ControlTheme{}, false)
	style := woxui.TextStyle{Size: 14}
	lines := previewVisualLines(textFieldRichLines(value, m, style, 120, true, rich), value, 120, m, style, rich)
	runs := lines[0].visual.runs
	if len(runs) != 2 {
		t.Fatalf("runs: %v", runs)
	}
	for _, run := range runs {
		bounds := run.inkBounds(woxui.Rect{Y: 4, Height: 30}, 0.5)
		if got := bounds.Y + run.metrics.Baseline; got != 25 {
			t.Errorf("baseline %v, want 25", got)
		}
	}
}

// A Latin continuation uses the paragraph direction when entering a new line.
func TestPreviewVisualArrowsAcrossWrap(t *testing.T) {
	m := fixedWidthMeasurer{charWidth: 10}
	style := woxui.TextStyle{Size: 14}
	const value = "שלוםWox"
	lines := previewVisualLines(textFieldLines(value, m, style, 40, true), value, 40, m, style, nil)
	c := woxwidget.NewTextEditingController(value)
	c.SetCaret(3)
	for _, want := range []int{4, 7, 6, 5} {
		handleTextFieldControllerKey(c, 8, lines, 40, m, style, 40, true, woxui.KeyEvent{Key: woxui.KeyArrowLeft, Down: true, Modifiers: woxui.KeyModifierShift})
		if got := c.State().Selection; got.Anchor != 3 || got.Focus != want {
			t.Fatalf("Shift+Left across wrap got %+v, want focus %d", got, want)
		}
	}
	for _, want := range []int{6, 7, 4, 3} {
		handleTextFieldControllerKey(c, 8, lines, 40, m, style, 40, true, woxui.KeyEvent{Key: woxui.KeyArrowRight, Down: true, Modifiers: woxui.KeyModifierShift})
		if got := c.State().Selection; got.Anchor != 3 || got.Focus != want {
			t.Fatalf("Shift+Right across wrap got %+v, want focus %d", got, want)
		}
	}
}
