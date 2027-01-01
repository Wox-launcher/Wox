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
