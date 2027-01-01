package component

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/benoitkugler/textprocessing/fribidi"
	woxui "wox/ui/runtime"
)

// Visual runs retain logical rune offsets for copying, links and selection.
// The platform shaper receives each run in logical order, including combining marks.
type visualTextRun struct {
	start, end    int
	rtl           bool
	x, width      float32
	style         woxui.TextStyle
	baselineShift float32
}

type visualTextLine struct {
	runs  []visualTextRun
	width float32
}

// Resolve the paragraph before reordering individual wrapped lines (UAX #9 L1/L2).
// Markdown may share its cached logical lines between views, so never edit them.
func previewVisualLines(lines []textFieldLine, value string, width float32, window textFieldMeasurer, style woxui.TextStyle, rich []TextFieldRichRun) []textFieldLine {
	if window == nil || strings.IndexFunc(value, func(r rune) bool { return r >= utf8.RuneSelf && fribidi.GetBidiType(r).IsRtl() }) < 0 {
		return lines
	}
	lines = slices.Clone(lines)
	text := []rune(value)
	for first := 0; first < len(lines); {
		last := first + 1
		for last < len(lines) && lines[last].start == lines[last-1].end {
			last++
		}
		start := lines[first].start
		paragraph := text[start:lines[last-1].end]
		types := make([]fribidi.CharType, len(paragraph))
		brackets := make([]fribidi.BracketType, len(paragraph))
		hasRTL := false
		for i, r := range paragraph {
			types[i] = fribidi.GetBidiType(r)
			hasRTL = hasRTL || types[i].IsRtl()
			if types[i] == fribidi.ON {
				brackets[i] = fribidi.GetBracket(r)
			}
		}
		if hasRTL {
			base := fribidi.ParType(fribidi.ON)
			levels, _ := fribidi.GetParEmbeddingLevels(types, brackets, &base)
			for i := first; i < last; i++ {
				line := &lines[i]
				if line.start == line.end {
					continue
				}
				lo, hi := line.start-start, line.end-start
				visual := layoutVisualLine(text, line.start, base, types[lo:hi], levels[lo:hi], window, style, rich)
				line.visual = visual
				if base.IsRtl() {
					line.indent = max(0, width-visual.width)
				}
			}
		}
		first = last
	}
	return lines
}

// Reorder indices only. Split at embedding and style boundaries, keeping
// each native shaping call in logical order even for odd embedding levels.
func layoutVisualLine(text []rune, start int, base fribidi.ParType, types []fribidi.CharType, levels []fribidi.Level, window textFieldMeasurer, style woxui.TextStyle, rich []TextFieldRichRun) *visualTextLine {
	order := make([]int, len(levels))
	for j := range order {
		order[j] = j
	}
	fribidi.ReorderLine(0, types, len(order), 0, base, levels, nil, order)
	visual := &visualTextLine{}
	var baseline float32
	for j := 0; j < len(order); {
		level := levels[order[j]]
		k := j + 1
		for k < len(order) && levels[order[k]] == level {
			k++
		}
		a, b := order[j]+start, order[k-1]+start
		segments := textFieldRichSegments(min(a, b), max(a, b)+1, style, rich)
		rtl := level%2 != 0
		if rtl {
			slices.Reverse(segments)
		}
		for _, seg := range segments {
			metrics, _ := window.MeasureText(string(text[seg.Start:seg.End]), seg.Style)
			baseline = max(baseline, metrics.Baseline)
			visual.runs = append(visual.runs, visualTextRun{
				start: seg.Start, end: seg.End, rtl: rtl, style: seg.Style,
				x: visual.width, width: metrics.Size.Width, baselineShift: metrics.Baseline,
			})
			visual.width += metrics.Size.Width
		}
		j = k
	}

	// Fallback fonts for Arabic and Latin can have different ascents on the same line.
	for i := range visual.runs {
		visual.runs[i].baselineShift = baseline - visual.runs[i].baselineShift
	}
	return visual
}

// Resolve caret positions in the same shaped spans used for pointer hits.
func (v *visualTextLine) caretX(window textFieldMeasurer, line textFieldLine, focus int) float32 {
	text := []rune(line.text)
	for _, r := range v.runs {
		if focus < r.start || focus > r.end || (focus == r.end && focus != line.end) {
			continue
		}
		m, _ := window.MeasureText(string(text[r.start-line.start:focus-line.start]), r.style)
		x := m.Size.Width
		if r.rtl {
			x = r.width - x
		}
		return line.indent + r.x + x
	}
	return line.indent
}

// A link hit identifies the glyph itself. Drag selection snaps to its nearest edge.
func (v *visualTextLine) offset(x float32, glyph bool, window textFieldMeasurer, line textFieldLine) int {
	text := []rune(line.text)
	for i, r := range v.runs {
		if x >= r.x+r.width && i < len(v.runs)-1 {
			continue
		}
		pos := x - r.x
		if r.rtl {
			pos = r.width - pos
		}
		prev := float32(0)
		part := text[r.start-line.start : r.end-line.start]
		for _, span := range woxui.GraphemeSpans(string(part)) {
			m, _ := window.MeasureText(string(part[:span.End]), r.style)
			next := m.Size.Width
			if (glyph && (pos < next || r.rtl && pos == next)) || (!glyph && pos < (prev+next)/2) {
				return r.start + span.Start
			}
			prev = next
		}
		return r.end
	}
	return 0
}

// One logical selection can cover disjoint visual intervals. Clip the fully shaped
// run at each selection edge so highlighting never splits Arabic joining forms.
func (v *visualTextLine) draw(list *woxui.DisplayList, window textFieldMeasurer, text []rune, box woxui.Rect, style woxui.TextStyle, rich []TextFieldRichRun, color woxui.Color, theme ControlTheme, alignment float32, start, end int) {
	for _, r := range v.runs {
		x := box.X + r.x
		draw := func(selected bool) {
			ink := color
			if selected {
				ink = theme.TextSelectionText
			}
			drawTextFieldRichRange(list, window, text, r.start, r.end, x, x+r.width, box.Y, box.Height, style, rich, ink, !selected, alignment, r)
		}
		a, b := max(start, r.start), min(end, r.end)
		if a >= b {
			draw(false)
			continue
		}
		left := textFieldMeasureRange(window, text, r.start, a, style, rich)
		right := textFieldMeasureRange(window, text, r.start, b, style, rich)
		if r.rtl {
			left, right = r.width-right, r.width-left
		}
		edges := [4]float32{0, left, right, r.width}
		for i := 0; i < 3; i++ {
			clip := woxui.Rect{X: x + edges[i], Y: box.Y, Width: edges[i+1] - edges[i], Height: box.Height}
			if clip.Width <= 0 {
				continue
			}
			if i == 1 {
				list.FillRect(clip, theme.TextSelectionBackground)
			}
			list.PushClipRect(clip)
			draw(i == 1)
			list.PopClipRect()
		}
	}
}
