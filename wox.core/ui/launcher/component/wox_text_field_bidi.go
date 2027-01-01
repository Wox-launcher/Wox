package component

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/benoitkugler/textprocessing/fribidi"
	woxui "wox/ui/runtime"
)

// Visual runs retain logical rune offsets for copying, links and selection.
// The platform shaper receives each run in logical order, including combining marks.
type visualTextRun struct {
	start, end                int
	rtl                       bool
	level                     fribidi.Level
	x, width, inkOffset       float32
	metrics                   woxui.TextMetrics
	baselineShift, lineHeight float32
	first, last               int // Inclusive indices in the line's logical run carets.
}

type visualCaret struct {
	offset int
	x      float32
}

type visualTextLine struct {
	runs  []visualTextRun
	width float32
	rtl   bool
	// At direction boundaries a logical offset can have two visual positions.
	// Keep both for selection geometry, and one primary position for arrow keys.
	carets, navigation []visualCaret
}

func (v *visualTextLine) equal(other *visualTextLine) bool {
	return v.rtl == other.rtl && slices.Equal(v.runs, other.runs) && slices.Equal(v.carets, other.carets)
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
				if i > first {
					// The shared wrap boundary is still a valid hit and selection edge.
					visual.navigation = slices.DeleteFunc(visual.navigation, func(stop visualCaret) bool { return stop.offset == line.start })
				}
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
	visual := &visualTextLine{rtl: base.IsRtl()}
	var baseline, descent float32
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
			r := visualTextRun{start: seg.Start, end: seg.End, rtl: rtl, level: level, x: visual.width, first: len(visual.carets)}
			visual.carets = r.measure(window, string(text[seg.Start:seg.End]), seg.Style, visual.carets)
			r.last = len(visual.carets) - 1
			baseline = max(baseline, r.metrics.Baseline)
			descent = max(descent, r.metrics.Size.Height-r.metrics.Baseline)
			visual.runs = append(visual.runs, r)
			visual.width += r.width
		}
		j = k
	}
	for i := range visual.runs {
		r := &visual.runs[i]
		r.lineHeight = baseline + descent
		r.baselineShift = baseline - r.metrics.Baseline
	}
	visual.buildNavigation()
	return visual
}

// Isolated punctuation needs the same directional context for measurement and paint.
func (r visualTextRun) displayText(text string) string {
	if r.rtl {
		return "\u202B\u200F" + text + "\u200F\u202C"
	}
	return text
}

// Align the whole ascent/descent box once, then place each run on its baseline.
func (r visualTextRun) inkBounds(bounds woxui.Rect, alignment float32) woxui.Rect {
	bounds.X += r.inkOffset
	bounds.Width -= r.inkOffset
	bounds.Y += max(0, bounds.Height-r.lineHeight)*min(max(alignment, 0), 1) + r.baselineShift
	bounds.Height = min(bounds.Height, r.metrics.Size.Height)
	return bounds
}

// Measure the complete run once. Simple non-native measurers can only supply
// a width, so distribute it over graphemes without reshaping isolated prefixes.
func (r *visualTextRun) measure(window textFieldMeasurer, text string, style woxui.TextStyle, carets []visualCaret) []visualCaret {
	var positions []float32
	if shaper, ok := window.(interface {
		MeasureTextCarets(string, woxui.TextStyle) (woxui.TextMetrics, []float32, error)
	}); ok {
		display := r.displayText(text)
		metrics, xs, err := shaper.MeasureTextCarets(display, style)
		if err == nil && len(xs) == utf8.RuneCountInString(display) {
			r.metrics = metrics
			positions = xs
			if r.rtl {
				positions = positions[2:] // Skip the embedding and direction marks.
				// Core Text includes trailing spaces in the advance but places the
				// RTL ink at zero. Restore that left margin for both draw and hits.
				last, _ := utf8.DecodeLastRuneInString(text)
				if unicode.IsSpace(last) && positions[0] > 0 {
					r.inkOffset = max(0, metrics.Size.Width-positions[0])
				}
			}
		}
	}
	if positions == nil {
		r.metrics, _ = window.MeasureText(text, style)
	}
	r.width = r.metrics.Size.Width
	spans := woxui.GraphemeSpans(text)
	first := len(carets)
	for _, span := range spans {
		carets = append(carets, visualCaret{offset: r.start + span.Start})
	}
	carets = append(carets, visualCaret{offset: r.end})
	stops := carets[first:]
	// Some shapers expose only a cluster's outer edges. Interpolate missing
	// internal stops between distinct edges, never inside a combining grapheme.
	prev := 0
	for i := 1; i < len(stops); i++ {
		x := r.width
		if i < len(spans) {
			if positions == nil {
				continue
			}
			x = positions[spans[i].Start]
			if r.rtl {
				x = r.width - (x + r.inkOffset)
			}
			if x <= stops[prev].x || x >= r.width {
				continue
			}
		}
		for j := prev + 1; j < i; j++ {
			stops[j].x = stops[prev].x + (x-stops[prev].x)*float32(j-prev)/float32(i-prev)
		}
		stops[i].x = x
		prev = i
	}
	if r.rtl {
		for i := range stops {
			stops[i].x = r.width - stops[i].x
		}
	}
	return carets
}

// Walk from left to right. A bidi junction has two possible logical offsets,
// but each arrow step must visit a different grapheme boundary.
func (v *visualTextLine) buildNavigation() {
	type junction struct{ index, alternate int }
	var joins []junction
	for i, r := range v.runs {
		for k := 0; k <= r.last-r.first; k++ {
			index := r.first + k
			if r.rtl {
				index = r.last - k
			}
			stop := v.carets[index]
			stop.x += r.x
			if k == 0 && i > 0 {
				j := len(v.navigation) - 1
				prior := &v.navigation[j]
				if prior.offset != stop.offset {
					// Prefer the outer embedding when both choices are available.
					if r.level < v.runs[i-1].level {
						prior.offset, stop.offset = stop.offset, prior.offset
					}
					joins = append(joins, junction{j, stop.offset})
				}
				continue
			}
			v.navigation = append(v.navigation, stop)
		}
	}
	if len(joins) == 0 {
		return
	}
	// Start with the two unambiguous visual edges. Each reserved offset
	// forces its other occurrence to take the alternative, including nested
	// number runs at the end of a paragraph. Closed pairs keep the outer caret.
	used := map[int]bool{v.navigation[0].offset: true, v.navigation[len(v.navigation)-1].offset: true}
	for len(joins) > 0 {
		remaining := joins[:0]
		for _, join := range joins {
			stop := &v.navigation[join.index]
			if used[stop.offset] {
				stop.offset = join.alternate
			} else if !used[join.alternate] {
				remaining = append(remaining, join)
				continue
			}
			used[stop.offset] = true
		}
		if len(remaining) == len(joins) {
			used[v.navigation[remaining[0].index].offset] = true
			remaining = remaining[1:]
		}
		joins = remaining
	}
}

// The editor stores logical offsets, including one shared offset at a soft
// wrap. Match textFieldLineIndex by visiting that stop only on the earlier line.
func visualArrowOffset(lines []textFieldLine, index int, selection woxui.TextSelection, right, extend bool) int {
	line := lines[index]
	visual := line.visual
	forward := right != visual.rtl
	if !extend && !selection.Collapsed() {
		if textFieldLineIndex(lines, selection.Anchor) == index {
			anchorOnLeft := visual.caretX(selection.Anchor) < visual.caretX(selection.Focus)
			if anchorOnLeft == right {
				return selection.Focus
			}
			return selection.Anchor
		}
		if forward {
			return selection.End()
		}
		return selection.Start()
	}
	stops := visual.navigation
	for i, stop := range stops {
		if stop.offset != selection.Focus {
			continue
		}
		if right && i+1 < len(stops) {
			return stops[i+1].offset
		}
		if !right && i > 0 {
			return stops[i-1].offset
		}
		break
	}
	if forward {
		index++
	} else {
		index--
	}
	if index < 0 || index >= len(lines) {
		return selection.Focus
	}
	target := lines[index]
	if target.visual == nil {
		if forward {
			return target.start
		}
		return target.end
	}
	stops = target.visual.navigation
	if forward != target.visual.rtl {
		return stops[0].offset
	}
	return stops[len(stops)-1].offset
}

// Each logical boundary has one primary caret for painting and navigation.
func (v *visualTextLine) caretX(focus int) float32 {
	for _, stop := range v.navigation {
		if stop.offset == focus {
			return stop.x
		}
	}
	return 0
}

// A link hit identifies the glyph itself. Drag selection snaps to its nearest edge.
func (v *visualTextLine) offset(x float32, glyph bool) int {
	for i, r := range v.runs {
		if x >= r.x+r.width && i < len(v.runs)-1 {
			continue
		}
		pos := x - r.x
		for j := r.first; j < r.last; j++ {
			a, b := v.carets[j], v.carets[j+1]
			edge := b.x
			if !glyph {
				edge = (a.x + b.x) / 2
			}
			if (!r.rtl && pos < edge) || (r.rtl && (pos > edge || glyph && pos == edge)) {
				return a.offset
			}
		}
		return r.end
	}
	return 0
}

// Selection endpoints use run-local coordinates even at ambiguous bidi boundaries.
func (v *visualTextLine) selectionX(r visualTextRun, offset int) float32 {
	for _, stop := range v.carets[r.first : r.last+1] {
		if stop.offset >= offset {
			return stop.x
		}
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
		left, right := v.selectionX(r, a), v.selectionX(r, b)
		if r.rtl {
			left, right = right, left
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
