package woxview

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/markdowndoc"
)

const (
	maxMarkdownEditorTriggers          = 16
	maxMarkdownEditorCompletions       = 50
	maxTriggerQueryRunes               = 128
	maxMarkdownEditorCustomLinkSchemes = 16
)

// MarkdownEditorTrigger declares a character prefix that activates plugin-driven autocomplete.
type MarkdownEditorTrigger struct {
	ID     string `json:"id"`
	Prefix string `json:"prefix"`
}

// MarkdownEditorCompletionLink inserts a styled link span in rich mode or a Markdown link in source mode.
type MarkdownEditorCompletionLink struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

// MarkdownEditorCompletion represents one candidate item in the trigger autocomplete popup.
type MarkdownEditorCompletion struct {
	ID         string                        `json:"id"`
	Label      string                        `json:"label"`
	Subtitle   string                        `json:"subtitle,omitempty"`
	InsertText string                        `json:"insertText,omitempty"`
	InsertLink *MarkdownEditorCompletionLink `json:"insertLink,omitempty"`
}

// MarkdownEditorTriggerEvent is emitted via onTriggerChange when a trigger activates, updates, or closes.
type MarkdownEditorTriggerEvent struct {
	Active    bool   `json:"active"`
	TriggerID string `json:"triggerId,omitempty"`
	Query     string `json:"query,omitempty"`
}

// MarkdownEditorCompletionSelectEvent is emitted via onCompletionSelect after a candidate is committed.
type MarkdownEditorCompletionSelectEvent struct {
	TriggerID string `json:"triggerId"`
	ID        string `json:"id"`
	Query     string `json:"query,omitempty"`
}

type activeEditorTrigger struct {
	active    bool
	triggerID string
	prefix    string
	query     string
	startRune int
	endRune   int
}

func validateMarkdownEditorTriggers(triggers []MarkdownEditorTrigger) error {
	if len(triggers) > maxMarkdownEditorTriggers {
		return fmt.Errorf("triggers exceeds %d entries", maxMarkdownEditorTriggers)
	}
	seen := make(map[string]bool, len(triggers))
	for _, t := range triggers {
		if len(t.ID) == 0 || len(t.ID) > 64 {
			return errors.New("trigger id must be 1-64 bytes")
		}
		if seen[t.ID] {
			return fmt.Errorf("duplicate trigger id %q", t.ID)
		}
		seen[t.ID] = true
		if len(t.Prefix) == 0 || len(t.Prefix) > 8 {
			return errors.New("trigger prefix must be 1-8 bytes")
		}
		for _, r := range t.Prefix {
			if unicode.IsSpace(r) || unicode.IsControl(r) {
				return errors.New("trigger prefix cannot contain whitespace or control characters")
			}
		}
	}
	return nil
}

func validateMarkdownEditorCompletions(items []MarkdownEditorCompletion) error {
	if len(items) > maxMarkdownEditorCompletions {
		return fmt.Errorf("completions exceeds %d entries", maxMarkdownEditorCompletions)
	}
	for _, item := range items {
		if len(item.ID) == 0 || len(item.ID) > 128 {
			return errors.New("completion id must be 1-128 bytes")
		}
		if len(item.Label) == 0 || len(item.Label) > 256 {
			return errors.New("completion label must be 1-256 bytes")
		}
		if item.InsertLink != nil && (strings.TrimSpace(item.InsertLink.Text) == "" || strings.TrimSpace(item.InsertLink.URL) == "") {
			return errors.New("completion insertLink requires non-empty text and url")
		}
	}
	return nil
}

func (s *markdownEditorState) completionVisible() bool {
	return s.activeTrigger.active && !s.ReadOnly && len(s.config.props.Completions) > 0
}

func (s *markdownEditorState) triggerSearchBounds(caret int) (minStart int, ok bool) {
	if s.MarkdownView {
		return 0, true
	}
	for _, r := range s.BlockRanges {
		if caret >= r.TextStart && caret <= r.TextEnd {
			return r.TextStart, true
		}
	}
	return 0, false
}

func detectActiveTrigger(text string, minStart int, caret int, triggers []MarkdownEditorTrigger) activeEditorTrigger {
	runes := []rune(text)
	if caret < 0 || caret > len(runes) || minStart < 0 || minStart > caret {
		return activeEditorTrigger{}
	}
	lineStart := minStart
	for i := caret - 1; i >= minStart; i-- {
		if runes[i] == '\n' {
			lineStart = i + 1
			break
		}
	}
	if caret-lineStart > maxTriggerQueryRunes+8 {
		lineStart = caret - (maxTriggerQueryRunes + 8)
	}
	lineRunes := runes[lineStart:caret]
	lineStr := string(lineRunes)

	bestStart := -1
	var bestTrigger MarkdownEditorTrigger
	bestQuery := ""

	for _, trig := range triggers {
		idx := strings.LastIndex(lineStr, trig.Prefix)
		if idx < 0 {
			continue
		}
		prefixStartRune := lineStart + utf8.RuneCountInString(lineStr[:idx])
		query := lineStr[idx+len(trig.Prefix):]
		if utf8.RuneCountInString(query) > maxTriggerQueryRunes {
			continue
		}
		if trig.Prefix == "[[" && strings.Contains(query, "]]") {
			continue
		}
		if prefixStartRune > bestStart || (prefixStartRune == bestStart && len(trig.Prefix) > len(bestTrigger.Prefix)) {
			bestStart = prefixStartRune
			bestTrigger = trig
			bestQuery = query
		}
	}

	if bestStart < 0 {
		return activeEditorTrigger{}
	}
	return activeEditorTrigger{
		active:    true,
		triggerID: bestTrigger.ID,
		prefix:    bestTrigger.Prefix,
		query:     bestQuery,
		startRune: bestStart,
		endRune:   caret,
	}
}

func (s *markdownEditorState) clearTrigger(notify bool) {
	wasActive := s.activeTrigger.active
	s.activeTrigger = activeEditorTrigger{}
	s.dismissedTriggerStart = -1
	s.completionIndex = 0
	s.hoveredCompletion = -1
	if notify && wasActive && s.config.triggerChange != nil {
		s.config.triggerChange(MarkdownEditorTriggerEvent{Active: false})
	}
}

func (s *markdownEditorState) dismissTrigger() {
	if !s.activeTrigger.active {
		return
	}
	s.dismissedTriggerStart = s.activeTrigger.startRune
	s.activeTrigger = activeEditorTrigger{}
	s.completionIndex = 0
	s.hoveredCompletion = -1
	if s.config.triggerChange != nil {
		s.config.triggerChange(MarkdownEditorTriggerEvent{Active: false})
	}
	if s.OnInvalidate != nil {
		s.OnInvalidate()
	}
}

func (s *markdownEditorState) syncTrigger() {
	if s.ReadOnly || len(s.config.props.Triggers) == 0 || !s.Selection.Collapsed() || s.FocusedTableBlock >= 0 || s.FocusedImageBlock >= 0 || s.FocusedFileBlock >= 0 {
		s.clearTrigger(true)
		return
	}
	state := s.Editor.State()
	if !state.Selection.Collapsed() {
		s.clearTrigger(true)
		return
	}
	caret := state.Selection.Focus
	minStart, ok := s.triggerSearchBounds(caret)
	if !ok {
		s.clearTrigger(true)
		return
	}
	next := detectActiveTrigger(state.Text, minStart, caret, s.config.props.Triggers)
	if !next.active {
		s.clearTrigger(true)
		return
	}
	if next.startRune == s.dismissedTriggerStart {
		return
	}
	s.dismissedTriggerStart = -1

	prev := s.activeTrigger
	s.activeTrigger = next
	if !prev.active || prev.triggerID != next.triggerID || prev.query != next.query {
		s.completionIndex = 0
		s.hoveredCompletion = -1
		if s.config.triggerChange != nil {
			s.config.triggerChange(MarkdownEditorTriggerEvent{
				Active:    true,
				TriggerID: next.triggerID,
				Query:     next.query,
			})
		}
	}
}

func replaceBlockTextAndSpans(block *markdowndoc.Block, localStart, localEnd int, replText, linkURL string) {
	runes := []rune(block.Text)
	if localStart < 0 {
		localStart = 0
	}
	if localEnd > len(runes) {
		localEnd = len(runes)
	}
	if localEnd < localStart {
		localEnd = localStart
	}

	replRunes := []rune(replText)
	replLen := len(replRunes)
	delta := replLen - (localEnd - localStart)

	nextRunes := make([]rune, 0, len(runes)+delta)
	nextRunes = append(nextRunes, runes[:localStart]...)
	nextRunes = append(nextRunes, replRunes...)
	nextRunes = append(nextRunes, runes[localEnd:]...)
	block.Text = string(nextRunes)

	nextSpans := make([]markdowndoc.Span, 0, len(block.Spans)+1)
	for _, sp := range block.Spans {
		if sp.End <= localStart {
			nextSpans = append(nextSpans, sp)
			continue
		}
		if sp.Start >= localEnd {
			shifted := sp
			shifted.Start += delta
			shifted.End += delta
			nextSpans = append(nextSpans, shifted)
			continue
		}
		// Overlapping span: preserve any prefix before localStart and suffix after localEnd.
		if sp.Start < localStart {
			head := sp
			head.End = localStart
			nextSpans = append(nextSpans, head)
		}
		if sp.End > localEnd {
			tail := sp
			tail.Start = localStart + replLen
			tail.End = sp.End + delta
			if tail.End > tail.Start {
				nextSpans = append(nextSpans, tail)
			}
		}
	}
	if linkURL != "" && replLen > 0 {
		nextSpans = append(nextSpans, markdowndoc.Span{
			Start: localStart,
			End:   localStart + replLen,
			Link:  linkURL,
		})
	}
	block.Spans = nextSpans
}

func (s *markdownEditorState) applyCompletion(item MarkdownEditorCompletion) {
	if !s.activeTrigger.active || s.ReadOnly {
		return
	}
	trig := s.activeTrigger
	s.clearTrigger(true)

	if s.MarkdownView {
		repl := item.InsertText
		if repl == "" {
			if item.InsertLink != nil {
				repl = fmt.Sprintf("[%s](%s)", item.InsertLink.Text, item.InsertLink.URL)
			} else {
				repl = item.Label
			}
		}
		runes := []rune(s.Editor.Text())
		start := max(0, min(trig.startRune, len(runes)))
		end := max(start, min(trig.endRune, len(runes)))
		if trig.prefix == "[[" && strings.HasSuffix(repl, "]]") && end+2 <= len(runes) && runes[end] == ']' && runes[end+1] == ']' {
			end += 2
		}
		replRunes := []rune(repl)
		nextRunes := make([]rune, 0, len(runes)-(end-start)+len(replRunes))
		nextRunes = append(nextRunes, runes[:start]...)
		nextRunes = append(nextRunes, replRunes...)
		nextRunes = append(nextRunes, runes[end:]...)
		nextText := string(nextRunes)
		newCaret := start + len(replRunes)

		s.Editor.SetText(nextText, false)
		s.Editor.SetSelection(newCaret, newCaret)
		s.Selection = s.Editor.State().Selection
		s.OnMarkdownChanged(nextText)
		if s.config.completionSelect != nil {
			s.config.completionSelect(MarkdownEditorCompletionSelectEvent{
				TriggerID: trig.triggerID,
				ID:        item.ID,
				Query:     trig.query,
			})
		}
		return
	}

	var targetRange *component.MarkdownBlockRange
	for i := range s.BlockRanges {
		r := &s.BlockRanges[i]
		if trig.startRune >= r.TextStart && trig.endRune <= r.TextEnd {
			targetRange = r
			break
		}
	}
	if targetRange == nil || targetRange.Block < 0 || targetRange.Block >= len(s.Document.Blocks) {
		return
	}

	replText := item.Label
	linkURL := ""
	if item.InsertLink != nil {
		replText = item.InsertLink.Text
		linkURL = item.InsertLink.URL
	} else if item.InsertText != "" {
		replText = item.InsertText
	}
	replLen := utf8.RuneCountInString(replText)

	s.RememberDocumentUndo(s.Document, false)
	updated := component.CloneMarkdownDocument(s.Document)
	localStart := trig.startRune - targetRange.TextStart
	localEnd := trig.endRune - targetRange.TextStart
	replaceBlockTextAndSpans(&updated.Blocks[targetRange.Block], localStart, localEnd, replText, linkURL)
	s.Document = updated
	s.Reproject(false)

	newCaret := trig.startRune + replLen
	limit := utf8.RuneCountInString(s.Editor.Text())
	newCaret = max(0, min(newCaret, limit))
	s.Editor.SetSelection(newCaret, newCaret)
	s.Selection = s.Editor.State().Selection
	if s.OnInvalidate != nil {
		s.OnInvalidate()
	}

	if s.config.completionSelect != nil {
		s.config.completionSelect(MarkdownEditorCompletionSelectEvent{
			TriggerID: trig.triggerID,
			ID:        item.ID,
			Query:     trig.query,
		})
	}
}

func (s *markdownEditorState) completionAnchor(bodyWidth, bodyHeight float32) (ui.Point, float32) {
	t := s.config.host.Theme
	const markdownEditorBaseLineHeight = float32(21)
	lineHeight := t.Scaled(markdownEditorBaseLineHeight) * s.Zoom
	if !s.MarkdownView {
		if s.caretLineHeight > 0 {
			lineHeight = s.caretLineHeight
		}
		return ui.Point{
			X: s.caretPoint.X,
			Y: s.caretPoint.Y - s.scrollOffset,
		}, lineHeight
	}
	pad := s.editorContentPadding(t)
	width := max(float32(1), bodyWidth-pad.Left-pad.Right)
	style := s.EditorStyle()
	style.Size = t.Scaled(style.Size)
	caret := s.Editor.State().Selection.Focus
	if layout, ok := component.TextFieldCaretLayoutAt(s.Editor.Text(), caret, s.config.host.Window, style, width, lineHeight, nil); ok {
		return ui.Point{
			X: pad.Left + layout.Point.X,
			Y: pad.Top + layout.Point.Y - s.scrollOffset,
		}, lineHeight
	}
	return ui.Point{X: pad.Left, Y: pad.Top - s.scrollOffset}, lineHeight
}

type completionPalette struct {
	cardBg        ui.Color
	border        ui.Color
	selectedBg    ui.Color
	hoverBg       ui.Color
	textPrimary   ui.Color
	textSecondary ui.Color
	selectedText  ui.Color
	selectedSub   ui.Color
	scrollThumb   ui.Color
	shadowColor   ui.Color
	shadowSigma   float32
	shadowOffsetY float32
}

func blendOpaque(fg, bg ui.Color) ui.Color {
	if fg.A == 255 {
		return fg
	}
	if fg.A == 0 {
		bg.A = 255
		return bg
	}
	alpha := float64(fg.A) / 255.0
	return ui.Color{
		R: uint8(math.Round(float64(fg.R)*alpha + float64(bg.R)*(1-alpha))),
		G: uint8(math.Round(float64(fg.G)*alpha + float64(bg.G)*(1-alpha))),
		B: uint8(math.Round(float64(fg.B)*alpha + float64(bg.B)*(1-alpha))),
		A: 255,
	}
}

func mixColor(a, b ui.Color, ratio float64) ui.Color {
	if ratio <= 0 {
		a.A = 255
		return a
	}
	if ratio >= 1 {
		b.A = 255
		return b
	}
	return ui.Color{
		R: uint8(math.Round(float64(a.R)*(1-ratio) + float64(b.R)*ratio)),
		G: uint8(math.Round(float64(a.G)*(1-ratio) + float64(b.G)*ratio)),
		B: uint8(math.Round(float64(a.B)*(1-ratio) + float64(b.B)*ratio)),
		A: 255,
	}
}

func colorLuminance(c ui.Color) float64 {
	linear := func(channel uint8) float64 {
		v := float64(channel) / 255.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

func colorContrast(a, b ui.Color) float64 {
	la := colorLuminance(a)
	lb := colorLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func completionPopoverPalette(t component.ControlTheme) completionPalette {
	darkProbe := ui.Color{R: 24, G: 26, B: 32, A: 255}
	isDark := t.Dark || (!t.Dark && t.Text.A > 0 && colorLuminance(blendOpaque(t.Text, darkProbe)) > 0.65 && t.Surface.A > 0 && colorLuminance(blendOpaque(t.Surface, darkProbe)) < 0.35)

	var cardBg ui.Color
	if isDark {
		cardBg = ui.Color{R: 32, G: 34, B: 41, A: 255}
		if t.Surface.A > 0 {
			cardBg = blendOpaque(t.Surface, ui.Color{R: 26, G: 28, B: 34, A: 255})
			lum := colorLuminance(cardBg)
			if lum < 0.018 {
				cardBg = mixColor(cardBg, ui.Color{R: 40, G: 43, B: 52, A: 255}, 0.45)
			} else if lum > 0.12 {
				cardBg = mixColor(cardBg, ui.Color{R: 35, G: 37, B: 44, A: 255}, 0.65)
			}
		}
	} else {
		cardBg = ui.Color{R: 255, G: 255, B: 255, A: 255}
		if t.Surface.A > 0 {
			cardBg = blendOpaque(t.Surface, ui.Color{R: 255, G: 255, B: 255, A: 255})
		}
	}

	var border ui.Color
	if t.Border.A > 0 {
		border = blendOpaque(t.Border, cardBg)
	}
	if isDark {
		if t.Border.A == 0 || colorContrast(border, cardBg) < 1.18 {
			border = mixColor(cardBg, ui.Color{R: 255, G: 255, B: 255, A: 255}, 0.14)
		}
	} else {
		if t.Border.A == 0 || colorContrast(border, cardBg) < 1.12 {
			border = mixColor(cardBg, ui.Color{R: 15, G: 23, B: 42, A: 255}, 0.14)
		}
	}

	var selectedBg ui.Color
	if t.SelectionBackground.A > 0 {
		cand := blendOpaque(t.SelectionBackground, cardBg)
		if colorContrast(cand, cardBg) >= 1.14 && !(isDark && colorLuminance(cand) > 0.40) {
			selectedBg = cand
		}
	}
	if selectedBg.A == 0 {
		if isDark {
			selectedBg = mixColor(cardBg, ui.Color{R: 255, G: 255, B: 255, A: 255}, 0.11)
		} else {
			selectedBg = mixColor(cardBg, ui.Color{R: 37, G: 99, B: 235, A: 255}, 0.10)
		}
	}

	hoverBg := mixColor(cardBg, selectedBg, 0.55)

	var textPrimary ui.Color
	if t.Text.A > 0 {
		textPrimary = blendOpaque(t.Text, cardBg)
	} else if isDark {
		textPrimary = ui.Color{R: 243, G: 244, B: 246, A: 255}
	} else {
		textPrimary = ui.Color{R: 24, G: 26, B: 31, A: 255}
	}

	var textSecondary ui.Color
	if t.TextSecondary.A > 0 {
		textSecondary = blendOpaque(t.TextSecondary, cardBg)
	} else {
		textSecondary = mixColor(cardBg, textPrimary, 0.58)
	}
	if colorContrast(textSecondary, cardBg) < 3.0 {
		textSecondary = mixColor(cardBg, textPrimary, 0.62)
	}

	var selectedText ui.Color
	if t.SelectionText.A > 0 {
		cand := blendOpaque(t.SelectionText, selectedBg)
		if colorContrast(cand, selectedBg) >= 4.5 {
			selectedText = cand
		}
	}
	if selectedText.A == 0 {
		if colorContrast(textPrimary, selectedBg) >= 4.5 {
			selectedText = textPrimary
		} else {
			white := ui.Color{R: 255, G: 255, B: 255, A: 255}
			dark := ui.Color{R: 20, G: 22, B: 26, A: 255}
			if colorContrast(white, selectedBg) >= colorContrast(dark, selectedBg) {
				selectedText = white
			} else {
				selectedText = dark
			}
		}
	}
	selectedSub := mixColor(selectedBg, selectedText, 0.65)

	scrollThumb := mixColor(cardBg, textPrimary, 0.32)
	scrollThumb.A = 160

	shadowColor := ui.Color{R: 15, G: 23, B: 42, A: 42}
	shadowSigma := t.Scaled(10)
	if isDark {
		shadowColor = ui.Color{R: 0, G: 0, B: 0, A: 120}
		shadowSigma = t.Scaled(12)
	}

	return completionPalette{
		cardBg:        cardBg,
		border:        border,
		selectedBg:    selectedBg,
		hoverBg:       hoverBg,
		textPrimary:   textPrimary,
		textSecondary: textSecondary,
		selectedText:  selectedText,
		selectedSub:   selectedSub,
		scrollThumb:   scrollThumb,
		shadowColor:   shadowColor,
		shadowSigma:   shadowSigma,
		shadowOffsetY: t.Scaled(4),
	}
}

func (s *markdownEditorState) completionPopover(bodyWidth, bodyHeight float32) (widget.StackChild, bool) {
	if !s.completionVisible() {
		return widget.StackChild{}, false
	}
	items := s.config.props.Completions
	if len(items) == 0 {
		return widget.StackChild{}, false
	}
	t := s.config.host.Theme
	palette := completionPopoverPalette(t)
	selected := min(max(0, s.completionIndex), len(items)-1)

	cardRadius := t.Scaled(10)
	rowRadius := t.Scaled(6)
	padX, padY := t.Scaled(6), t.Scaled(6)
	rowHeight := t.Scaled(32)
	rowGap := t.Scaled(2)
	rowStride := rowHeight + rowGap
	maxVisible := min(len(items), 7)
	listHeight := float32(maxVisible)*rowHeight + float32(max(0, maxVisible-1))*rowGap
	popupWidth := min(max(t.Scaled(200), bodyWidth-t.Scaled(16)), t.Scaled(340))
	popupHeight := listHeight + padY*2
	innerWidth := max(float32(1), popupWidth-padX*2)
	scrollable := len(items) > maxVisible

	var scrollProps component.ScrollViewProps
	rowWidth := innerWidth
	if scrollable {
		scrollProps = component.ScrollViewProps{
			Key:                   widget.Key(s.config.id + "/completion-scroll"),
			Width:                 innerWidth,
			Height:                listHeight,
			Theme:                 t,
			ThumbColor:            palette.scrollThumb,
			RetainState:           true,
			ReserveScrollbarSpace: true,
			KeepVisible: &widget.ScrollRange{
				Start: float32(selected) * rowStride,
				End:   float32(selected)*rowStride + rowHeight,
			},
		}
		rowWidth = max(float32(1), scrollProps.ContentViewportWidth())
	}

	anchor, lineHeight := s.completionAnchor(bodyWidth, bodyHeight)
	margin := t.Scaled(8)
	left := max(margin, min(anchor.X, bodyWidth-popupWidth-margin))
	gap := t.Scaled(6)
	top := anchor.Y + lineHeight + gap
	if top+popupHeight > bodyHeight-margin && anchor.Y-popupHeight-gap >= margin {
		top = anchor.Y - popupHeight - gap
	} else {
		top = max(margin, min(top, max(margin, bodyHeight-popupHeight-margin)))
	}

	rowPadH := t.Scaled(10)
	rowContentWidth := max(float32(1), rowWidth-rowPadH*2)

	rows := make([]widget.Widget, 0, len(items))
	for i, item := range items {
		var rowBg, fg, subColor ui.Color
		labelWeight := ui.FontWeightRegular
		switch {
		case i == selected:
			rowBg = palette.selectedBg
			fg = palette.selectedText
			subColor = palette.selectedSub
			labelWeight = ui.FontWeightSemibold
		case i == s.hoveredCompletion:
			rowBg = palette.hoverBg
			fg = palette.textPrimary
			subColor = palette.textSecondary
		default:
			fg = palette.textPrimary
			subColor = palette.textSecondary
		}

		titleWidget := widget.TextBlock{
			Value:        item.Label,
			MaxLines:     1,
			HardEllipsis: true,
			AlignmentY:   0.5,
			LineHeight:   rowHeight,
			Style:        ui.TextStyle{Size: t.Scaled(13), Weight: labelWeight},
			Color:        fg,
		}
		var innerChild widget.Widget
		if item.Subtitle != "" {
			subMaxWidth := max(t.Scaled(48), rowContentWidth*0.42)
			subWidget := widget.Constrained{
				MaxWidth: subMaxWidth,
				Child: widget.TextBlock{
					Value:        item.Subtitle,
					MaxLines:     1,
					HardEllipsis: true,
					ShrinkWrap:   true,
					AlignmentY:   0.5,
					LineHeight:   rowHeight,
					Style:        ui.TextStyle{Size: t.Scaled(11)},
					Color:        subColor,
				},
			}
			innerChild = widget.Align{
				Width:    rowContentWidth,
				Height:   rowHeight,
				Vertical: 0.5,
				Child: widget.Flex{
					Axis:               widget.Horizontal,
					CrossAxisAlignment: widget.CrossAxisCenter,
					Gap:                t.Scaled(12),
					Children: []widget.Widget{
						widget.Expanded{Flex: 1, Child: titleWidget},
						subWidget,
					},
				},
			}
		} else {
			titleWidget.Width = rowContentWidth
			innerChild = widget.Align{
				Width:    rowContentWidth,
				Height:   rowHeight,
				Vertical: 0.5,
				Child:    titleWidget,
			}
		}

		idx := i
		captured := item
		row := widget.Gesture{
			ID:     fmt.Sprintf("%s/completion/%d", s.config.id, i),
			Cursor: ui.PointerCursorHand,
			OnTap: func() {
				s.applyCompletion(captured)
			},
			OnHover: func(inside bool) {
				if inside && s.hoveredCompletion != idx {
					s.hoveredCompletion = idx
					if s.OnInvalidate != nil {
						s.OnInvalidate()
					}
				} else if !inside && s.hoveredCompletion == idx {
					s.hoveredCompletion = -1
					if s.OnInvalidate != nil {
						s.OnInvalidate()
					}
				}
			},
			Child: widget.Container{
				Width:   rowWidth,
				Height:  rowHeight,
				Padding: widget.Insets{Left: rowPadH, Right: rowPadH},
				Radius:  rowRadius,
				Color:   rowBg,
				Child:   innerChild,
			},
		}
		rows = append(rows, row)
	}

	var listWidget widget.Widget = widget.Flex{
		Axis:     widget.Vertical,
		Gap:      rowGap,
		Children: rows,
	}
	if scrollable {
		scrollProps.Content = listWidget
		listWidget = component.WoxScrollView(scrollProps)
	}

	card := widget.Container{
		Width:       popupWidth,
		Height:      popupHeight,
		Padding:     widget.Insets{Left: padX, Right: padX, Top: padY, Bottom: padY},
		Floating:    false,
		Color:       palette.cardBg,
		BorderColor: palette.border,
		BorderWidth: 1,
		Radius:      cardRadius,
		Child:       listWidget,
	}
	shadowCard := widget.BoxShadow{
		Sigma:  palette.shadowSigma,
		Radius: cardRadius,
		Offset: ui.Point{Y: palette.shadowOffsetY},
		Color:  palette.shadowColor,
		Child:  card,
	}
	return widget.StackChild{Left: left, Top: top, Child: shadowCard}, true
}
