package widget

import (
	"math"
	"strings"
	"testing"

	woxui "wox/ui/runtime"
)

func TestFittingRunePrefixSkipsBinarySearchWhenShortLineFits(t *testing.T) {
	measurer := &countingMeasurer{}
	style := woxui.TextStyle{Size: 2}
	if got := fittingRunePrefix(measurer, []rune("alpha"), style, 20); got != 5 {
		t.Fatalf("fit = %d, want 5", got)
	}
	if measurer.calls != 1 {
		t.Fatalf("MeasureText calls = %d, want one cheap full-line check", measurer.calls)
	}
}

type countingMeasurer struct {
	fakeHostServices
	calls int
}

func (m *countingMeasurer) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	m.calls++
	return m.fakeHostServices.MeasureText(text, style)
}

func TestWrapTextLinesUsesAvailableWidthForMixedCJKText(t *testing.T) {
	measurer := &fakeHostServices{}
	style := woxui.TextStyle{Size: 2}

	mixed, _ := wrapTextLines(measurer, "帮助我们了解 Wox 的整体使用情况", style, 16, 0)
	if mixed[0] != "帮助我们了解 Wox 的整体使用" {
		t.Fatalf("mixed CJK first line = %q, want available width filled", mixed[0])
	}

	latin, _ := wrapTextLines(measurer, "alpha beta gamma", style, 11, 0)
	if latin[0] != "alpha beta" {
		t.Fatalf("Latin first line = %q, want whitespace boundary preserved", latin[0])
	}
}

func TestTextBlockShrinkWrapUsesContentWidthUpToLimit(t *testing.T) {
	measurer := &fakeHostServices{}
	style := woxui.TextStyle{Size: 10}

	short := MeasureStateless(measurer, TextBlock{Value: "sync", Style: style, Width: 100, MaxLines: 1, ShrinkWrap: true}, 100)
	if short.Width != 20 {
		t.Fatalf("short shrink-wrapped width = %v, want 20", short.Width)
	}

	long := MeasureStateless(measurer, TextBlock{Value: "a long sync mode label", Style: style, Width: 40, MaxLines: 1, ShrinkWrap: true}, 100)
	if long.Width != 40 {
		t.Fatalf("long shrink-wrapped width = %v, want truncation limit 40", long.Width)
	}
}

func TestTextBlockReflowsPrecomputedLayoutWhenWidthChanges(t *testing.T) {
	measurer := &fakeHostServices{}
	style := woxui.TextStyle{Size: 10}
	value := "alpha beta gamma delta"
	precomputed := layoutTextBlock(measurer, value, style, 100, 0, 10)
	expected := layoutTextBlock(measurer, value, style, 25, 0, 10)
	tree := &elementTree{}

	root := (TextBlock{Value: value, Style: style, LineHeight: 10, Layout: &precomputed}).layout(
		context{window: measurer, debug: &repaintDebugFrame{mode: RepaintDebugCounts}, elements: tree},
		constraints{width: 25, height: 100},
	)

	if root.bounds.Height != expected.Size.Height || root.bounds.Height == precomputed.Size.Height {
		t.Fatalf("reflowed height = %.0f, want %.0f instead of precomputed %.0f", root.bounds.Height, expected.Size.Height, precomputed.Size.Height)
	}
	if len(tree.diagnostics) != 1 || tree.diagnostics[0] != "text layout measured at width 100.0 was reflowed for width 25.0" {
		t.Fatalf("text layout diagnostics = %v", tree.diagnostics)
	}
}

func TestTextBlockPaintsWhenFontLineHeightExceedsBox(t *testing.T) {
	style := woxui.TextStyle{Size: 13}
	color := woxui.Color{R: 240, G: 240, B: 240, A: 255}
	value := "继续上次查询"
	root := (TextBlock{Value: value, Style: style, Width: 120, Height: 18, MaxLines: 1, Color: color}).layout(
		context{window: tallLineMeasurer{height: 22}}, constraints{width: 120, height: 18},
	)

	actual := &woxui.DisplayList{}
	root.draw(actual, 0, 0, false, false, false, nil)

	expected := &woxui.DisplayList{}
	expected.DrawText(value, woxui.Rect{Width: 120, Height: 18}, style, color)
	if err := actual.Compare(expected); err != nil {
		t.Fatalf("tall CJK line in 18px slot: %v", err)
	}
}

func TestTextBlockAlignmentYCentersTallCJKLineInSlot(t *testing.T) {
	style := woxui.TextStyle{Size: 13}
	color := woxui.Color{R: 240, G: 240, B: 240, A: 255}
	value := "快捷键"
	root := (TextBlock{Value: value, Style: style, Width: 120, Height: 18, LineHeight: 18, MaxLines: 1, AlignmentY: 0.5, Color: color}).layout(
		context{window: tallLineMeasurer{height: 22}}, constraints{width: 120, height: 18},
	)

	actual := &woxui.DisplayList{}
	root.draw(actual, 0, 0, false, false, false, nil)

	expected := &woxui.DisplayList{}
	expected.PushClipRect(woxui.Rect{Width: 120, Height: 18})
	expected.DrawText(value, woxui.Rect{Y: -2, Width: 120, Height: 22}, style, color)
	expected.PopClipRect()
	if err := actual.Compare(expected); err != nil {
		t.Fatalf("aligned CJK line in 18px slot: %v", err)
	}
}

func TestTextBlockMinimumLineHeightFitsFallbackFont(t *testing.T) {
	style := woxui.TextStyle{Size: 13}
	color := woxui.Color{A: 255}
	block := TextBlock{Value: "English\r\n漢字g", Style: style, Color: color, MinLineHeight: 18, AlignmentY: 0.5}
	root := block.layout(context{window: fallbackLineMeasurer{}}, constraints{width: 120, height: 60})
	if root.bounds.Height != 48 {
		t.Fatalf("text height = %g, want two 24-unit lines", root.bounds.Height)
	}
	actual := &woxui.DisplayList{}
	root.draw(actual, 0, 0, false, false, false, nil)
	expected := &woxui.DisplayList{}
	expected.DrawText("English", woxui.Rect{Y: 4, Width: 120, Height: 16}, style, color)
	expected.DrawText("漢字g", woxui.Rect{Y: 24, Width: 120, Height: 24}, style, color)
	if err := actual.Compare(expected); err != nil {
		t.Fatalf("measured lines should draw without clipping: %v", err)
	}
}

type fallbackLineMeasurer struct{}

func (fallbackLineMeasurer) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	height := float32(16)
	if strings.Contains(text, "漢") {
		height = 24
	}
	return (tallLineMeasurer{height: height}).MeasureText(text, style)
}

func TestTextBlockSkipsLinesThatStartPastTheBox(t *testing.T) {
	style := woxui.TextStyle{Size: 10}
	color := woxui.Color{A: 255}
	layout := TextBlockLayout{
		Lines: []string{"alpha", "beta"}, Size: woxui.Size{Width: 30, Height: 36},
		LineHeight: 18, ConstraintWidth: 30, HasConstraintWidth: true,
	}
	root := (TextBlock{Value: "alpha beta", Style: style, Width: 30, Height: 18, LineHeight: 18, MaxLines: 2, Color: color, Layout: &layout}).layout(
		context{window: &fakeHostServices{}}, constraints{width: 30, height: 18},
	)

	actual := &woxui.DisplayList{}
	root.draw(actual, 0, 0, false, false, false, nil)

	expected := &woxui.DisplayList{}
	expected.DrawText("alpha", woxui.Rect{Width: 30, Height: 18}, style, color)
	if err := actual.Compare(expected); err != nil {
		t.Fatalf("overflowing second line: %v", err)
	}
}

func TestTextBlockReflowsLayoutMeasuredAtZeroWidth(t *testing.T) {
	measurer := &fakeHostServices{}
	style := woxui.TextStyle{Size: 10}
	value := "alpha beta"
	precomputed := layoutTextBlock(measurer, value, style, 0, 0, 10)
	expected := layoutTextBlock(measurer, value, style, 25, 0, 10)

	root := (TextBlock{Value: value, Style: style, LineHeight: 10, Layout: &precomputed}).layout(
		context{window: measurer}, constraints{width: 25, height: 100},
	)

	if !precomputed.HasConstraintWidth || root.bounds.Height != expected.Size.Height {
		t.Fatalf("zero-width layout contract = known %v height %.0f, want known width and height %.0f", precomputed.HasConstraintWidth, root.bounds.Height, expected.Size.Height)
	}
}

func TestTextBlockUnboundedHeightHonorsMaxLines(t *testing.T) {
	measurer := &fakeHostServices{}
	style := woxui.TextStyle{Size: 10}
	value := "alpha beta gamma delta"
	block := TextBlock{Value: value, Style: style, Width: 25, MaxLines: 2, LineHeight: 10}

	root := block.layout(context{window: measurer}, constraints{width: 25, height: math.MaxFloat32})
	expected := layoutTextBlock(measurer, value, style, 25, 2, 10)
	if root.bounds.Height != expected.Size.Height || expected.Size.Height != 20 {
		t.Fatalf("unbounded MaxLines 2 height = %.0f lines %d, want 20px across %d wrapped lines", root.bounds.Height, len(expected.Lines), 2)
	}

	unlimited := TextBlock{Value: value, Style: style, Width: 25, LineHeight: 10}.layout(
		context{window: measurer}, constraints{width: 25, height: math.MaxFloat32},
	)
	full := layoutTextBlock(measurer, value, style, 25, 0, 10)
	if unlimited.bounds.Height != full.Size.Height || full.Size.Height <= 20 {
		t.Fatalf("unbounded unlimited height = %.0f, want full wrap %.0f taller than two lines", unlimited.bounds.Height, full.Size.Height)
	}
}

func TestTextBlockBoundedHeightStillClipsMaxLines(t *testing.T) {
	measurer := &fakeHostServices{}
	style := woxui.TextStyle{Size: 10}
	root := (TextBlock{Value: "alpha beta gamma", Style: style, Width: 25, MaxLines: 2, LineHeight: 10}).layout(
		context{window: measurer}, constraints{width: 25, height: 10},
	)
	if root.bounds.Height != 10 {
		t.Fatalf("bounded height = %.0f, want one 10px line", root.bounds.Height)
	}
}

type tallLineMeasurer struct {
	height float32
}

func (m tallLineMeasurer) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	return woxui.TextMetrics{Size: woxui.Size{Width: float32(len([]rune(text))) * max(style.Size/2, 1), Height: m.height}}, nil
}

func TestSingleLineTextBlockAddsEllipsisOnlyWhenTruncated(t *testing.T) {
	measurer := &fakeHostServices{}
	style := woxui.TextStyle{Size: 10}
	value := "A long message that needs truncation"
	narrow := layoutTextBlock(measurer, value, style, 80, 1, 18)
	if !narrow.Truncated || len(narrow.Lines) != 1 || !strings.HasSuffix(narrow.Lines[0], "…") {
		t.Fatalf("narrow text = %v, want an ellipsis", narrow.Lines)
	}
	wide := layoutTextBlock(measurer, value, style, 400, 1, 18)
	if wide.Truncated || len(wide.Lines) != 1 || wide.Lines[0] != value {
		t.Fatalf("wide text = %v, want the complete message", wide.Lines)
	}
}

// TestHardEllipsisUsesAvailableWidth keeps long paths visible without splitting graphemes.
func TestHardEllipsisUsesAvailableWidth(t *testing.T) {
	measurer := &fakeHostServices{}
	style := woxui.TextStyle{Size: 2}
	for _, test := range []struct {
		name, value, want string
		width             float32
	}{
		{"long path", `error: C:\LongFolder\missing`, `error: C:\LongF…`, 16},
		{"exact fit", "short text", "short text", 10},
		{"newline", "hello\nworld", "hello…", 10},
		{"grapheme", "A👩‍💻BCDE", "A👩‍💻B…", 6},
		{"ellipsis only", "too long", "…", 1},
		{"no room", "too long", "", 0.5},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got, truncated := ellipsizeSingleLine(measurer, test.value, style, test.width); got != test.want || truncated != (test.want != test.value) {
				t.Fatalf("ellipsized text = %q, want %q", got, test.want)
			}
		})
	}

	value := `error: C:\LongFolder\missing`
	precomputed := layoutTextBlock(measurer, value, style, 16, 1, 10)
	for _, layout := range []*TextBlockLayout{nil, &precomputed} {
		root := (TextBlock{Value: value, Style: style, Width: 16, Height: 10, LineHeight: 10, MaxLines: 1, HardEllipsis: true, Layout: layout}).layout(
			context{window: measurer}, constraints{width: 16, height: 10},
		)
		actual, expected := &woxui.DisplayList{}, &woxui.DisplayList{}
		root.draw(actual, 0, 0, false, false, false, nil)
		expected.DrawText(`error: C:\LongF…`, woxui.Rect{Width: 16, Height: 10}, style, woxui.Color{})
		if err := actual.Compare(expected); err != nil {
			t.Fatalf("hard-ellipsized text rendering with precomputed=%t: %v", layout != nil, err)
		}
	}
	if normal, _ := wrapTextLines(measurer, value, style, 16, 1); len(normal) != 1 || normal[0] != "error:…" {
		t.Fatalf("word-wrapped text changed: %v", normal)
	}
}

func TestHardEllipsisShrinkWrapsToVisibleText(t *testing.T) {
	measurer := &fakeHostServices{}
	block := TextBlock{Value: "long name", Style: woxui.TextStyle{Size: 10}, Width: 22, MaxLines: 1, HardEllipsis: true, ShrinkWrap: true}
	node := block.layout(context{window: measurer}, constraints{width: 50, height: 24})
	if node.bounds.Width != 20 {
		t.Fatalf("shrink-wrapped ellipsis width = %v, want 20", node.bounds.Width)
	}
}
