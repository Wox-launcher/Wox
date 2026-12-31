package launcher

import (
	"slices"
	"strings"
	"unicode/utf8"
	"wox/common"
	launcherview "wox/ui/launcher/view"
)

// Separate argument hints without treating spaces inside a label as boundaries.
const queryHintChipGap = float32(12)

// queryHintSuggestionsLabel limits only the preview; all candidates remain available for completion.
func queryHintSuggestionsLabel(suggestions []string, shortestFirst bool, width float32, measure func(string) float32) string {
	choices := append([]string(nil), suggestions...)
	if shortestFirst {
		slices.SortStableFunc(choices, func(a, b string) int { return utf8.RuneCountInString(a) - utf8.RuneCountInString(b) })
	}
	for count := min(3, len(choices)); count > 0; count-- {
		label := strings.Join(choices[:count], " / ")
		if count < len(choices) {
			label += " / …"
		}
		if measure(label) <= width {
			return label
		}
	}
	if measure("…") <= width {
		return "…"
	}
	return ""
}

// withQueryHints shares the measured spans with both the editor and its
// surrounding decoration so placeholder chips and Tab hints stay unobscured.
func (a *App) withQueryHints(snapshot viewSnapshot, props launcherview.LauncherQueryProps, measure func(string) float32) launcherview.LauncherQueryProps {
	valueSlots := 0
	for _, element := range snapshot.hint.Elements {
		if element.Kind == common.QueryElementArgument || element.Kind == common.QueryElementBlock {
			valueSlots++
		}
	}
	// Composition temporarily changes display offsets; resume marks after commit.
	if props.State.Composition == "" {
		offset := 0
		text := []rune(props.State.Text)
		for index, element := range snapshot.hint.Elements {
			start, end := offset, offset+len([]rune(element.Content()))
			offset = end
			if element.Kind == common.QueryElementText {
				continue
			}
			start, end = min(start, len(text)), min(end, len(text))
			if start == end {
				if props.CompletionSuffix == "" && strings.Trim(string(text[end:]), " ") == "" {
					// Empty later arguments still contribute separators to the editor text.
					// Anchor ghost text at this argument, before those trailing separators.
					props.CompletionOffset = -measure(string(text[end:]))
					hints := []string{}
					anchorX, _ := queryTextOffsetPoint(props, end, measure)
					viewportOffset := max(float32(0), props.CaretWidth-max(float32(0), props.Width-4))
					available := max(float32(0), props.Width-anchorX+viewportOffset-3)
					for _, e := range snapshot.hint.Elements {
						if e.Kind == common.QueryElementArgument && e.Value == "" {
							placeholder := string(e.Placeholder)
							if len(e.Suggestions) > 0 {
								placeholder = queryHintSuggestionsLabel(e.Suggestions, snapshot.hint.CommandSuggestions, available, measure)
							}
							hints = append(hints, placeholder)
							available = max(float32(0), available-measure(placeholder)-queryHintChipGap)
						}
					}
					props.CompletionSuffix = strings.Join(hints, " ")
					if snapshot.queryHintCandidate {
						props.CompletionSuffix = " " + props.CompletionSuffix
					} else if index > 1 && snapshot.hint.Elements[index-1].Kind == common.QueryElementText && snapshot.hint.Elements[index-1].Text == "" {
						// Deferred separators still separate the next ghost hint visually.
						props.CompletionSuffix = " " + props.CompletionSuffix
					}
					// Measure each placeholder separately so the painter can mark its
					// range without adding decoration to the editable document.
					x := float32(0)
					if strings.HasPrefix(props.CompletionSuffix, " ") {
						x = measure(" ")
					}
					for i, hint := range hints {
						if i > 0 {
							x += queryHintChipGap
						}
						chipWidth := measure(hint)
						props.CompletionChips = append(props.CompletionChips, launcherview.LauncherQueryCompletionChip{Text: hint, X: x, Width: chipWidth})
						x += chipWidth
					}
					props.TextWidth += x
				}
				continue
			}
			if element.Kind != common.QueryElementBlock && (element.Kind != common.QueryElementArgument || valueSlots < 2) {
				continue
			}
			lineStart := 0
			for lineIndex, line := range props.Lines {
				lineEnd := lineStart + len([]rune(line.Text))
				left, right := max(start, lineStart), min(end, lineEnd)
				if left < right {
					runes := []rune(line.Text)
					x := measure(string(runes[:left-lineStart]))
					rightX := measure(string(runes[:right-lineStart]))
					props.Marks = append(props.Marks, launcherview.LauncherQueryMark{Line: lineIndex, X: x, Width: rightX - x,
						Active: props.State.Selection.Collapsed() && props.State.Selection.Focus >= start && props.State.Selection.Focus <= end})
				}
				lineStart = lineEnd + 1
			}
		}
	}
	if index, suffix := queryHintSuggestion(snapshot.hint, snapshot.queryHintActive, props.State, props.Focused); suffix != "" {
		_, end := queryElementRange(snapshot.hint, index)
		x, line := queryTextOffsetPoint(props, end, measure)
		size, gap := a.queryTabHintChrome(snapshot.densityMetrics)
		suffixWidth := measure(suffix)
		if snapshot.hint.CommandSuggestions && !strings.HasSuffix(suffix, " ") {
			// Match ordinary completion: the Tab mark follows the full accepted
			// suffix, including the context space appended for commands.
			suffixWidth = measure(suffix + " ")
		}
		lineStart := 0
		for i := 0; i < line; i++ {
			lineStart += len([]rune(props.Lines[i].Text)) + 1
		}
		runes := []rune(props.Lines[line].Text)
		// Insert only painted space for the suggestion. The view maps pointer
		// positions back across it; text, selection and IME remain one document.
		props.CompletionInsertion = launcherview.LauncherQueryCompletionInsertion{
			Visible: true, Line: line, X: x, Width: suffixWidth + gap + size + gap,
			Prefix: string(runes[:end-lineStart]), Remainder: string(runes[end-lineStart:]),
		}
		props.CompletionSuffix, props.CompletionChips = suffix, nil
		props.CompletionOffset = 0
		for i := range props.Marks {
			if props.Marks[i].Line == line && props.Marks[i].X >= x {
				props.Marks[i].X += props.CompletionInsertion.Width
			}
		}
		props.TextWidth = max(props.TextWidth, props.Lines[line].TextWidth+props.CompletionInsertion.Width)
		attachQueryTabHint(&props, launcherview.LauncherQueryTabHint{Visible: true, Label: formatHotkeyLabels("tab")[0], X: x + suffixWidth + gap, Width: size, Height: size, Line: line})
	} else {
		a.applyQueryTabHint(&props, snapshot, measure)
	}
	return props
}

// applyQueryTabHint attaches one keycap after the next successful Tab target.
func (a *App) applyQueryTabHint(props *launcherview.LauncherQueryProps, snapshot viewSnapshot, measure func(string) float32) {
	if props == nil || !props.Focused || props.State.Composition != "" {
		return
	}
	size, gap := a.queryTabHintChrome(snapshot.densityMetrics)
	if size <= 0 {
		return
	}
	label := formatHotkeyLabels("tab")[0]
	if snapshot.queryHintCandidate {
		if props.CompletionSuffix == "" {
			return
		}
		x, line := queryTabHintAfterGhost(*props, measure)
		attachQueryTabHint(props, launcherview.LauncherQueryTabHint{
			Visible: true, Label: label, X: x + gap, Width: size, Height: size, Line: line,
		})
		return
	}
	if snapshot.hint == nil {
		return
	}
	active := queryHintResolveActive(snapshot.hint, snapshot.queryHintActive, props.State.Selection)
	next, ok := queryHintForwardTabTarget(snapshot.hint, active)
	if !ok {
		return
	}
	x, line := queryTabHintAfterElement(*props, snapshot.hint, next, measure)
	attachQueryTabHint(props, launcherview.LauncherQueryTabHint{
		Visible: true, Label: label, X: x + gap, Width: size, Height: size, Line: line,
	})
}

func (a *App) queryTabHintChrome(density launcherDensityMetrics) (size, gap float32) {
	return launcherview.LauncherQueryTabHintChrome(density.normalized().scale)
}

func attachQueryTabHint(props *launcherview.LauncherQueryProps, hint launcherview.LauncherQueryTabHint) {
	props.TabHint = hint
	if end := hint.X + hint.Width; end > props.TextWidth {
		props.TextWidth = end
	}
}

func queryTabHintAfterGhost(props launcherview.LauncherQueryProps, measure func(string) float32) (x float32, line int) {
	if len(props.Lines) == 0 {
		return 0, 0
	}
	line = len(props.Lines) - 1
	x = props.Lines[line].TextWidth + props.CompletionOffset
	if n := len(props.CompletionChips); n > 0 {
		chip := props.CompletionChips[n-1]
		return x + chip.X + chip.Width, line
	}
	return x + measure(props.CompletionSuffix), line
}

func queryTabHintAfterElement(props launcherview.LauncherQueryProps, hint *common.QueryHint, index int, measure func(string) float32) (x float32, line int) {
	if hint == nil || index < 0 || index >= len(hint.Elements) {
		return queryTabHintAfterGhost(props, measure)
	}
	element := hint.Elements[index]
	if element.Kind == common.QueryElementArgument && element.Value == "" {
		if len(props.Lines) > 0 {
			line = len(props.Lines) - 1
			x = props.Lines[line].TextWidth + props.CompletionOffset
		}
		if slot := queryHintEmptyArgumentIndex(hint, index); slot >= 0 && slot < len(props.CompletionChips) {
			chip := props.CompletionChips[slot]
			return x + chip.X + chip.Width, line
		}
		if props.CompletionSuffix != "" {
			return x + measure(props.CompletionSuffix), line
		}
	}
	_, end := queryElementRange(hint, index)
	return queryTextOffsetPoint(props, end, measure)
}

func queryHintEmptyArgumentIndex(hint *common.QueryHint, index int) int {
	slot := 0
	for i, element := range hint.Elements {
		if element.Kind != common.QueryElementArgument || element.Value != "" {
			continue
		}
		if i == index {
			return slot
		}
		slot++
	}
	return -1
}

func queryTextOffsetPoint(props launcherview.LauncherQueryProps, offset int, measure func(string) float32) (x float32, line int) {
	remaining := offset
	for index, queryLine := range props.Lines {
		runes := []rune(queryLine.Text)
		if remaining <= len(runes) {
			return measure(string(runes[:remaining])), index
		}
		remaining -= len(runes) + 1
		line = index
		x = queryLine.TextWidth
	}
	return x, line
}

type queryHighlightResolver interface {
	ResolveQueryHighlights(string) []common.QueryHighlightSpan
}

// Match only on document changes. Selection, caret blinking and result updates
// reuse the spans; their pixel positions are measured with the current font.
func (a *queryController) queryHighlights(text string, hint *common.QueryHint) []common.QueryHighlightSpan {
	s := &a.queryHintEditorState
	if text == s.highlightText {
		return s.highlights
	}
	s.highlightText = text
	s.highlights = nil
	if s.paintHint != nil {
		s.highlights = s.paintHint.HighlightSpans(text, 0)
	} else if hint != nil && len(hint.Highlights) > 0 {
		offset := 0
		if len(hint.Elements) > 0 && hint.Elements[0].Kind == common.QueryElementText {
			offset = len(hint.Elements[0].Text)
		}
		s.highlights = hint.HighlightSpans(text, offset)
	} else if resolver, ok := a.services.(queryHighlightResolver); ok && strings.Contains(text, " ") {
		s.highlights = resolver.ResolveQueryHighlights(text)
	}
	return s.highlights
}

// Convert UTF-8 offsets to logical advances in the original, unscrolled line.
// A multiline match can contribute one paint interval per visible line.
func measureQueryHighlights(lines []launcherview.LauncherQueryLine, spans []common.QueryHighlightSpan, measure func(string) float32) []launcherview.LauncherQueryHighlight {
	if len(spans) == 0 {
		return nil
	}
	var result []launcherview.LauncherQueryHighlight
	start := 0
	for index, line := range lines {
		end := start + len(line.Text)
		for _, span := range spans {
			if span.Start >= end {
				break
			}
			left, right := max(start, span.Start), min(end, span.End)
			if left >= right {
				continue
			}
			result = append(result, launcherview.LauncherQueryHighlight{Line: index, Left: measure(line.Text[:left-start]), Right: measure(line.Text[:right-start]), Kind: span.Kind})
		}
		start = end + 1
	}
	return result
}
