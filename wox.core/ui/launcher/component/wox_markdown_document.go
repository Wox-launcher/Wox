package component

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	woxui "wox/ui/runtime"
	"wox/util/markdowndoc"
)

// MarkdownBlockRange maps one document block onto the editor's plain-text backing value.
type MarkdownBlockRange struct {
	Block     int
	Start     int
	Marker    int
	TextStart int
	TextEnd   int
	End       int
}

// MarkdownTextRun represents a projected rich text run with document decorations.
type MarkdownTextRun struct {
	Start            int
	End              int
	Style            woxui.TextStyle
	Color            woxui.Color
	Underline        bool
	Strike           bool
	Background       woxui.Color
	BackgroundRadius float32
	BorderColor      woxui.Color
	BorderWidth      float32
	Checkbox         bool
	Checked          bool
	LeadingBar       bool
	HorizontalRule   bool
	HangingIndent    bool
	// ListMarker replaces the backing prefix with the shared fixed-width list gutter.
	ListMarker string
	// BlockGapBefore is extra space above the visual line that starts this run.
	BlockGapBefore float32
	// BlockGap is extra space after the visual line that ends this run.
	BlockGap float32
	// LineBox reserves minimum vertical space for visual lines containing this run.
	LineBox float32
}

type markdownDocInlineStyle struct {
	bold, italic, underline, strike, code bool
	link                                  string
}

// MarkdownDocumentSegment is one linear text run or one structural table/image/file/custom block.
type MarkdownDocumentSegment struct {
	Start  int
	End    int
	Table  bool
	Image  bool
	File   bool
	Custom bool
}

// Structural reports segments that render outside the linear text field.
func (s MarkdownDocumentSegment) Structural() bool {
	return s.Table || s.Image || s.File || s.Custom
}

var markdownDocInlineRules = []struct {
	pattern *regexp.Regexp
	apply   func(*markdowndoc.Span)
}{
	{regexp.MustCompile(`\[([^\]]+)\]\(([^\s)]+)\)`), func(span *markdowndoc.Span) { span.Link = "$2" }},
	{regexp.MustCompile("`([^`]+)`"), func(span *markdowndoc.Span) { span.Code = true }},
	{regexp.MustCompile(`\*\*([^*]+)\*\*`), func(span *markdowndoc.Span) { span.Bold = true }},
	{regexp.MustCompile(`~~([^~]+)~~`), func(span *markdowndoc.Span) { span.Strike = true }},
	{regexp.MustCompile(`\*([^*]+)\*`), func(span *markdowndoc.Span) { span.Italic = true }},
}

var markdownDocOrderedPrefix = regexp.MustCompile(`^\d+\. `)

// Vertical spacing constants follow Obsidian's proportional rhythm scaled to Wox's 14px base body size.
// An explicit empty paragraph still renders as a full empty line.
const (
	markdownParagraphGap      = float32(10)
	markdownHeading1GapBefore = float32(24)
	markdownHeading2GapBefore = float32(20)
	markdownHeading3GapBefore = float32(16)
)

// MarkdownLinkStyle holds resolved paint-only overrides for links matching Scheme.
// This type is independent of woxview so component stays decoupled from the JSON protocol.
type MarkdownLinkStyle struct {
	Scheme           string
	Color            woxui.Color
	HasColor         bool
	Background       woxui.Color
	HasBackground    bool
	BorderColor      woxui.Color
	HasBorderColor   bool
	BorderWidth      float32
	BackgroundRadius float32
	FontWeight       woxui.FontWeight
	HasFontWeight    bool
	FontFamily       woxui.FontFamily
	HasFontFamily    bool
	Italic           *bool
	Underline        *bool
	Interactive      *bool // nil or true means clickable; false renders as styled non-clickable span
}

// MarkdownProjectionOptions configures custom link schemes and styling during document projection.
type MarkdownProjectionOptions struct {
	CustomLinkSchemes []string
	LinkStyles        []MarkdownLinkStyle
}

func markdownLinkScheme(target string) string {
	parsed, err := url.Parse(strings.TrimSpace(target))
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Scheme)
}

func findMarkdownLinkStyle(styles []MarkdownLinkStyle, target string) (MarkdownLinkStyle, bool) {
	if len(styles) == 0 || target == "" {
		return MarkdownLinkStyle{}, false
	}
	scheme := markdownLinkScheme(target)
	if scheme == "" {
		return MarkdownLinkStyle{}, false
	}
	for _, entry := range styles {
		if strings.EqualFold(entry.Scheme, scheme) {
			return entry, true
		}
	}
	return MarkdownLinkStyle{}, false
}

// MarkdownLinkInteractive reports whether a link target should display a hand cursor and trigger click handlers.
func MarkdownLinkInteractive(styles []MarkdownLinkStyle, target string) bool {
	entry, ok := findMarkdownLinkStyle(styles, target)
	if !ok || entry.Interactive == nil {
		return true
	}
	return *entry.Interactive
}

// applyMarkdownLinkStyle applies link defaults followed by any explicit overrides from linkStyle.
func applyMarkdownLinkStyle(style *woxui.TextStyle, color *woxui.Color, underline *bool, background *woxui.Color, radius *float32, borderColor *woxui.Color, borderWidth *float32, linkStyle MarkdownLinkStyle, hasRule bool, defaultLinkColor woxui.Color) {
	if defaultLinkColor != (woxui.Color{}) && color.A == 0 {
		*color = defaultLinkColor
	}
	*underline = true
	if !hasRule {
		return
	}
	if linkStyle.HasColor {
		*color = linkStyle.Color
	}
	if linkStyle.HasFontWeight {
		style.Weight = linkStyle.FontWeight
	}
	if linkStyle.HasFontFamily {
		style.Family = linkStyle.FontFamily
	}
	if linkStyle.Italic != nil {
		style.Italic = *linkStyle.Italic
	}
	if linkStyle.Underline != nil {
		*underline = *linkStyle.Underline
	}
	if linkStyle.HasBackground {
		*background = linkStyle.Background
	}
	if linkStyle.BackgroundRadius > 0 {
		*radius = linkStyle.BackgroundRadius
	}
	if linkStyle.HasBorderColor {
		*borderColor = linkStyle.BorderColor
	}
	if linkStyle.BorderWidth > 0 {
		*borderWidth = linkStyle.BorderWidth
	}
}

// FieldRun converts a document decoration into a generic text-field run.
func (run MarkdownTextRun) FieldRun() TextFieldRichRun {
	field := TextFieldRichRun{
		Start: run.Start, End: run.End, Style: run.Style, Color: run.Color,
		Underline: run.Underline, Strike: run.Strike,
		Background: run.Background, BackgroundRadius: run.BackgroundRadius,
		BorderColor: run.BorderColor, BorderWidth: run.BorderWidth,
		BlockGapBefore: run.BlockGapBefore, BlockGap: run.BlockGap, LineBox: run.LineBox,
	}
	if run.Checkbox {
		size, color, checked := run.Style.Size, run.Color, run.Checked
		field.Advance = documentCheckboxWidth(size)
		field.HideText = true
		field.HangingIndent = true
		field.Paint = func(displayList *woxui.DisplayList, bounds woxui.Rect) {
			paintDocumentCheckbox(displayList, bounds, size, color, checked)
		}
	}
	if run.HangingIndent {
		field.HangingIndent = true
	}
	if run.ListMarker != "" {
		marker, style, color := run.ListMarker, run.Style, run.Color
		field.Advance = documentListMarkerWidth(marker)
		field.HideText = true
		field.Paint = func(displayList *woxui.DisplayList, bounds woxui.Rect) {
			displayList.DrawText(marker, bounds, style, color)
		}
	}
	if run.LeadingBar {
		size, color := run.Style.Size, run.Color
		field.LineGutter = true
		field.LineGutterWidth = documentQuoteWidth(size)
		field.PaintLineGutter = func(displayList *woxui.DisplayList, bounds woxui.Rect) {
			paintDocumentQuoteBar(displayList, bounds, size, color)
		}
	}
	if run.HorizontalRule {
		color := run.Color
		field.HideText = true
		field.Paint = func(displayList *woxui.DisplayList, bounds woxui.Rect) {
			paintDocumentHorizontalRule(displayList, woxui.Rect{
				X: bounds.X, Y: bounds.Y + (bounds.Height-documentRuleHeight)/2,
				Width: bounds.Width, Height: documentRuleHeight,
			}, color)
		}
	}
	return field
}

// MarkdownFieldRuns converts document decorations into generic text-field runs.
func MarkdownFieldRuns(runs []MarkdownTextRun) []TextFieldRichRun {
	fields := make([]TextFieldRichRun, 0, len(runs))
	for _, run := range runs {
		fields = append(fields, run.FieldRun())
	}
	return fields
}

// ProjectMarkdownDocument creates the editor's plain-text backing value and its non-overlapping visual runs.
func ProjectMarkdownDocument(document markdowndoc.Document, base woxui.TextStyle, theme ControlTheme, customLinkSchemes ...string) (string, []MarkdownTextRun, []MarkdownBlockRange) {
	return projectMarkdownDocument(document, base, theme, false, MarkdownProjectionOptions{CustomLinkSchemes: customLinkSchemes})
}

// ProjectMarkdownDocumentWithOptions creates the editor's plain-text backing value using custom link schemes and styles.
func ProjectMarkdownDocumentWithOptions(document markdowndoc.Document, base woxui.TextStyle, theme ControlTheme, opts MarkdownProjectionOptions) (string, []MarkdownTextRun, []MarkdownBlockRange) {
	return projectMarkdownDocument(document, base, theme, false, opts)
}

func projectMarkdownDocument(document markdowndoc.Document, base woxui.TextStyle, theme ControlTheme, segmentPreceded bool, opts MarkdownProjectionOptions) (string, []MarkdownTextRun, []MarkdownBlockRange) {
	var output strings.Builder
	runs := make([]MarkdownTextRun, 0)
	ranges := make([]MarkdownBlockRange, 0, len(document.Blocks))
	ordered := [markdowndoc.MaximumIndent + 1]int{1, 1, 1}
	offset := 0
	codeBackground := theme.InputBackground
	codeBackground.A = min(uint8(150), codeBackground.A)
	first := true
	for index, block := range document.Blocks {
		if block.IsStructural() {
			ordered = [markdowndoc.MaximumIndent + 1]int{1, 1, 1}
			continue
		}
		if !first {
			output.WriteRune('\n')
			offset++
		}
		first = false
		start := offset
		indent := max(0, min(markdowndoc.MaximumIndent, block.Indent))
		marker := start + indent*4
		prefix := strings.Repeat("    ", indent) + markdownDocBlockPrefix(block, ordered[indent])
		if block.Type == markdowndoc.BlockOrdered {
			ordered[indent]++
			for level := indent + 1; level < len(ordered); level++ {
				ordered[level] = 1
			}
		} else if block.Type != markdowndoc.BlockBullet && block.Type != markdowndoc.BlockTask {
			ordered = [markdowndoc.MaximumIndent + 1]int{1, 1, 1}
		}
		output.WriteString(prefix)
		textStart := start + utf8.RuneCountInString(prefix)
		offset = textStart
		value := block.Text
		if block.Type == markdowndoc.BlockDivider {
			value = "────────"
		}
		output.WriteString(value)
		textEnd := textStart + utf8.RuneCountInString(value)
		offset = textEnd
		ranges = append(ranges, MarkdownBlockRange{Block: index, Start: start, Marker: marker, TextStart: textStart, TextEnd: textEnd, End: textEnd})
		if block.Type == markdowndoc.BlockTask {
			runs = append(runs, MarkdownTextRun{Start: marker, End: marker + 1, Style: base, Color: DocumentListMarkerColor, Checkbox: true, Checked: block.Checked})
		} else if block.Type == markdowndoc.BlockBullet || block.Type == markdowndoc.BlockOrdered {
			runs = append(runs, MarkdownTextRun{Start: marker, End: textStart, Style: base, Color: DocumentListMarkerColor, HangingIndent: true, ListMarker: strings.TrimSpace(prefix)})
		}
		if block.Type == markdowndoc.BlockQuote {
			runs = append(runs, MarkdownTextRun{Start: start, End: textEnd, Style: base, Color: DocumentListMarkerColor, LeadingBar: true})
		}
		if block.Type == markdowndoc.BlockDivider {
			gapAfter := float32(0)
			if index+1 < len(document.Blocks) {
				gapAfter = markdownParagraphGapSize(base)
			}
			runs = append(runs, MarkdownTextRun{Start: textStart, End: textEnd, Style: base, Color: theme.Border, HorizontalRule: true, BlockGap: gapAfter})
			continue
		}
		scale := base.Size / 14
		if scale <= 0 {
			scale = 1
		}
		headingStyle := base
		switch block.Type {
		case markdowndoc.BlockHeading1:
			headingStyle.Size, headingStyle.Weight = 22*scale, woxui.FontWeightSemibold
		case markdowndoc.BlockHeading2:
			headingStyle.Size, headingStyle.Weight = 18*scale, woxui.FontWeightSemibold
		case markdowndoc.BlockHeading3:
			headingStyle.Size, headingStyle.Weight = 16*scale, woxui.FontWeightSemibold
		case markdowndoc.BlockCode:
			headingStyle.Family = woxui.FontFamilyMonospace
		}
		gapBefore := float32(0)
		if isMarkdownHeadingBlock(block.Type) {
			if index == 0 && !segmentPreceded {
				gapBefore = 0
			} else if index == 0 && segmentPreceded {
				// Account for the segment gap already inserted after the preceding table/image/file block.
				gapBefore = max(float32(0), markdownHeadingGapBefore(block.Type, scale)-markdownEditorSegmentGap)
			} else {
				gapBefore = markdownHeadingGapBefore(block.Type, scale)
				if isMarkdownHeadingBlock(document.Blocks[index-1].Type) {
					gapBefore = max(markdownParagraphGap*scale, gapBefore*0.5)
				}
			}
		}
		styles := markdownDocBlockStyles(block, value)
		if len(styles) == 0 && isMarkdownHeadingBlock(block.Type) {
			// Keep empty headings at heading height and top spacing so typing does not shift the line vertically.
			runs = append(runs, MarkdownTextRun{
				Start: textStart, End: textStart, Style: headingStyle,
				LineBox: headingStyle.Size * 1.4, BlockGapBefore: gapBefore,
			})
		}
		for offset := 0; offset < len(styles); {
			end := offset + 1
			for end < len(styles) && styles[end] == styles[offset] {
				end++
			}
			style := headingStyle
			inline := styles[offset]
			if inline.bold {
				style.Weight = woxui.FontWeightSemibold
			}
			style.Italic = inline.italic
			if inline.code {
				style.Family = woxui.FontFamilyMonospace
			}
			background := woxui.Color{}
			color := woxui.Color{}
			if inline.code || block.Type == markdowndoc.BlockCode {
				background = codeBackground
			}
			if block.Type == markdowndoc.BlockTask && block.Checked {
				color = theme.TextSecondary
			}
			link := MarkdownCustomLink(inline.link, opts.CustomLinkSchemes...)
			underline := inline.underline
			bgRadius := float32(0)
			borderColor := woxui.Color{}
			borderWidth := float32(0)
			if link != "" {
				rule, hasRule := findMarkdownLinkStyle(opts.LinkStyles, link)
				applyMarkdownLinkStyle(&style, &color, &underline, &background, &bgRadius, &borderColor, &borderWidth, rule, hasRule, DocumentListMarkerColor)
			}
			lineBox := float32(0)
			runGapBefore := float32(0)
			if isMarkdownHeadingBlock(block.Type) {
				// Heading glyphs need more room than the body line height, including when wrapped.
				lineBox = style.Size * 1.4
				if offset == 0 {
					runGapBefore = gapBefore
				}
			}
			runs = append(runs, MarkdownTextRun{
				Start: textStart + offset, End: textStart + end, Style: style,
				LineBox: lineBox, BlockGapBefore: runGapBefore,
				Color: color, Underline: underline,
				Strike:     inline.strike || block.Type == markdowndoc.BlockTask && block.Checked,
				Background: background, BackgroundRadius: bgRadius,
				BorderColor: borderColor, BorderWidth: borderWidth,
			})
			offset = end
		}
		if markdownParagraphSeparates(document.Blocks, index) {
			markdownMarkParagraphGap(runs, textEnd, markdownParagraphGapSize(base))
		}
	}
	return output.String(), runs, ranges
}

// markdownParagraphGapSize tracks zoom, which is already baked into the editor font size.
func markdownParagraphGapSize(base woxui.TextStyle) float32 {
	scale := base.Size / 14
	if scale <= 0 {
		scale = 1
	}
	return markdownParagraphGap * scale
}

func isMarkdownHeadingBlock(blockType markdowndoc.BlockType) bool {
	return blockType == markdowndoc.BlockHeading1 || blockType == markdowndoc.BlockHeading2 || blockType == markdowndoc.BlockHeading3
}

func markdownHeadingGapBefore(blockType markdowndoc.BlockType, scale float32) float32 {
	switch blockType {
	case markdowndoc.BlockHeading1:
		return markdownHeading1GapBefore * scale
	case markdowndoc.BlockHeading2:
		return markdownHeading2GapBefore * scale
	case markdowndoc.BlockHeading3:
		return markdownHeading3GapBefore * scale
	default:
		return 0
	}
}

func isMarkdownListBlock(blockType markdowndoc.BlockType) bool {
	return blockType == markdowndoc.BlockBullet || blockType == markdowndoc.BlockOrdered || blockType == markdowndoc.BlockTask
}

// markdownParagraphSeparates reports whether this block should open space before the next one.
// Keeping the gap before an empty paragraph keeps the newly inserted line and caret at the same Y
// position when the user starts typing or backspaces it.
func markdownParagraphSeparates(blocks []markdowndoc.Block, index int) bool {
	if index < 0 || index+1 >= len(blocks) {
		return false
	}
	block := blocks[index]
	if strings.TrimSpace(block.Text) == "" {
		return false
	}
	switch block.Type {
	case markdowndoc.BlockParagraph, markdowndoc.BlockHeading1, markdowndoc.BlockHeading2, markdowndoc.BlockHeading3:
		return true
	case markdowndoc.BlockBullet, markdowndoc.BlockOrdered, markdowndoc.BlockTask:
		return !isMarkdownListBlock(blocks[index+1].Type)
	case markdowndoc.BlockQuote:
		return blocks[index+1].Type != markdowndoc.BlockQuote
	case markdowndoc.BlockCode:
		return blocks[index+1].Type != markdowndoc.BlockCode
	default:
		return false
	}
}

// markdownMarkParagraphGap attaches the gap to the run that finishes the block.
func markdownMarkParagraphGap(runs []MarkdownTextRun, textEnd int, gap float32) {
	for index := len(runs) - 1; index >= 0; index-- {
		if runs[index].End == textEnd && runs[index].Start < runs[index].End {
			runs[index].BlockGap = gap
			return
		}
	}
}

func markdownDocBlockPrefix(block markdowndoc.Block, ordered int) string {
	switch block.Type {
	case markdowndoc.BlockQuote:
		return "│ "
	case markdowndoc.BlockBullet:
		return "• "
	case markdowndoc.BlockOrdered:
		return strconv.Itoa(ordered) + ". "
	case markdowndoc.BlockTask:
		if block.Checked {
			return "☑ "
		}
		return "☐ "
	default:
		return ""
	}
}

func markdownDocBlockStyles(block markdowndoc.Block, value string) []markdownDocInlineStyle {
	styles := make([]markdownDocInlineStyle, utf8.RuneCountInString(value))
	for _, span := range block.Spans {
		start := max(0, min(len(styles), span.Start))
		end := max(start, min(len(styles), span.End))
		for index := start; index < end; index++ {
			styles[index] = markdownDocInlineStyle{
				bold: styles[index].bold || span.Bold, italic: styles[index].italic || span.Italic,
				underline: styles[index].underline || span.Underline, strike: styles[index].strike || span.Strike,
				code: styles[index].code || span.Code, link: markdownDocFirstNonEmpty(styles[index].link, span.Link),
			}
		}
	}
	return styles
}

func markdownDocFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// DocumentFromEditor applies Markdown input rules and preserves existing inline styles across local edits.
func DocumentFromEditor(value string, previous markdowndoc.Document) markdowndoc.Document {
	previous.Blocks = flattenMarkdownBlockLines(previous.Blocks)
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")

	// Match lines to previous blocks through the unchanged leading and trailing lines instead of by
	// index. Headings have no prefix in the editor text, so index matching made inserted or removed
	// lines shift heading types onto neighboring lines.
	oldValue, _, oldRanges := ProjectMarkdownDocument(previous, woxui.TextStyle{}, ControlTheme{})
	oldLines := strings.Split(oldValue, "\n")
	oldCount := len(oldRanges)
	prefix := 0
	for prefix < len(lines) && prefix < oldCount && lines[prefix] == oldLines[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(lines)-prefix && suffix < oldCount-prefix && lines[len(lines)-1-suffix] == oldLines[oldCount-1-suffix] {
		suffix++
	}

	blocks := make([]markdowndoc.Block, 0, len(lines))
	inCodeFence := false
	for lineIndex, raw := range lines {
		if strings.HasPrefix(strings.TrimSpace(raw), "```") {
			inCodeFence = !inCodeFence
			continue
		}
		oldLine := -1
		switch {
		case lineIndex < prefix:
			oldLine = lineIndex
		case lineIndex >= len(lines)-suffix:
			oldLine = lineIndex - len(lines) + oldCount
		case lineIndex < oldCount-suffix:
			// Changed lines between the unchanged ends are edits of the previous line at the same position.
			oldLine = lineIndex
		}
		old := markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph}
		index := len(blocks)
		if oldLine >= 0 {
			old = previous.Blocks[oldRanges[oldLine].Block]
		} else if index > 0 && blocks[index-1].Type == markdowndoc.BlockCode {
			old.Type = markdowndoc.BlockCode
		}
		if inCodeFence {
			old.Type = markdowndoc.BlockCode
		}
		blockType, checked, indent, text := old.Type, old.Checked, old.Indent, raw
		var spans []markdowndoc.Span
		if blockType == markdowndoc.BlockCode {
			checked = false
		} else {
			blockType, checked, indent, text = parseMarkdownDocBlock(raw, old.Type, old.Checked)
			spans = remapMarkdownSpans(old.Text, text, old.Spans)
			text, spans = parseMarkdownInline(text, spans)
		}
		blocks = append(blocks, markdowndoc.Block{ID: old.ID, Type: blockType, Text: text, Checked: checked, Indent: indent, Spans: compactMarkdownSpans(text, spans)})
	}
	if len(blocks) == 0 {
		blocks = append(blocks, markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph})
	}
	return markdowndoc.Document{Version: 1, Blocks: promoteTypedTables(blocks)}
}

func parseMarkdownDocBlock(raw string, previous markdowndoc.BlockType, checked bool) (markdowndoc.BlockType, bool, int, string) {
	type prefixRule struct {
		prefix string
		typeID markdowndoc.BlockType
	}
	for _, rule := range []prefixRule{{"### ", markdowndoc.BlockHeading3}, {"## ", markdowndoc.BlockHeading2}, {"# ", markdowndoc.BlockHeading1}, {"> ", markdowndoc.BlockQuote}, {"│ ", markdowndoc.BlockQuote}} {
		if strings.HasPrefix(strings.ToLower(raw), strings.ToLower(rule.prefix)) {
			return rule.typeID, false, 0, raw[len(rule.prefix):]
		}
	}
	indent, listValue := markdownDocListIndent(raw)
	// "- " turns the line into a bullet on the keystroke that completes it, so by the time the
	// checkbox is typed the marker has already been consumed and reprojected as "• ". Strip the
	// bullet marker first and retry the task prefix on what is left, otherwise "- [ ] " is only
	// ever reachable when a whole line arrives at once (Markdown import or paste).
	for _, marker := range []string{"- ", "• "} {
		if !strings.HasPrefix(listValue, marker) {
			continue
		}
		rest := listValue[len(marker):]
		if blockType, taskChecked, text, ok := parseMarkdownTaskPrefix(rest); ok {
			return blockType, taskChecked, indent, text
		}
		return markdowndoc.BlockBullet, false, indent, rest
	}
	if blockType, taskChecked, text, ok := parseMarkdownTaskPrefix(listValue); ok {
		return blockType, taskChecked, indent, text
	}
	if markdownDocOrderedPrefix.MatchString(listValue) {
		return markdowndoc.BlockOrdered, false, indent, markdownDocOrderedPrefix.ReplaceAllString(listValue, "")
	}
	if raw == "---" || raw == "────────" {
		return markdowndoc.BlockDivider, false, 0, ""
	}
	if previous == markdowndoc.BlockBullet || previous == markdowndoc.BlockOrdered || previous == markdowndoc.BlockTask || previous == markdowndoc.BlockQuote || previous == markdowndoc.BlockDivider || previous == markdowndoc.BlockTable || previous == markdowndoc.BlockImage || previous == markdowndoc.BlockFile || previous == markdowndoc.BlockCustom {
		previous = markdowndoc.BlockParagraph
	}
	return previous, checked && previous == markdowndoc.BlockTask, 0, raw
}

// parseMarkdownTaskPrefix reports whether value opens with a checkbox marker, returning the task block
// it describes and the text that follows the marker.
func parseMarkdownTaskPrefix(value string) (markdowndoc.BlockType, bool, string, bool) {
	for _, rule := range []struct {
		prefix  string
		checked bool
	}{{"[ ] ", false}, {"[x] ", true}, {"\u2610 ", false}, {"\u2611 ", true}} {
		if strings.HasPrefix(strings.ToLower(value), rule.prefix) {
			return markdowndoc.BlockTask, rule.checked, value[len(rule.prefix):], true
		}
	}
	return markdowndoc.BlockParagraph, false, value, false
}

func markdownDocListIndent(value string) (int, string) {
	indent := 0
	for indent < markdowndoc.MaximumIndent {
		switch {
		case strings.HasPrefix(value, "    "):
			value = strings.TrimPrefix(value, "    ")
		case strings.HasPrefix(value, "\t"):
			value = strings.TrimPrefix(value, "\t")
		default:
			return indent, value
		}
		indent++
	}
	return indent, value
}

func promoteTypedTables(blocks []markdowndoc.Block) []markdowndoc.Block {
	promoted := make([]markdowndoc.Block, 0, len(blocks))
	for index := 0; index < len(blocks); {
		if table, consumed := typedTableAt(blocks, index); consumed > 0 {
			promoted = append(promoted, markdowndoc.Block{ID: blocks[index].ID, Type: markdowndoc.BlockTable, Table: table, Text: markdownTableSource(*table)})
			index += consumed
			continue
		}
		promoted = append(promoted, blocks[index])
		index++
	}
	return promoted
}

func typedTableAt(blocks []markdowndoc.Block, start int) (*markdowndoc.Table, int) {
	if start+1 >= len(blocks) || blocks[start].Type == markdowndoc.BlockCode || blocks[start+1].Type == markdowndoc.BlockCode {
		return nil, 0
	}
	lines := []string{blocks[start].Text, blocks[start+1].Text}
	if !strings.Contains(lines[0], "|") || !markdownTypedTableSeparator(lines[1]) {
		return nil, 0
	}
	end := start + 2
	for end < len(blocks) && blocks[end].Type != markdowndoc.BlockCode && strings.Contains(blocks[end].Text, "|") {
		lines = append(lines, blocks[end].Text)
		end++
	}
	table := markdownTableFromPipeLines(lines)
	if table == nil {
		return nil, 0
	}
	return table, end - start
}

func markdownTableFromPipeLines(lines []string) *markdowndoc.Table {
	if len(lines) < 2 {
		return nil
	}
	table := markdowndoc.Table{HeaderRows: 1}
	for index, line := range lines {
		if index == 1 && markdownTypedTableSeparator(line) {
			continue
		}
		cells := splitMarkdownPipeRow(line)
		if len(cells) == 0 {
			return nil
		}
		table.Rows = append(table.Rows, cells)
	}
	if len(table.Rows) == 0 {
		return nil
	}
	return &table
}

func splitMarkdownPipeRow(line string) []markdowndoc.TableCell {
	line = strings.TrimSpace(line)
	line = strings.Trim(line, "|")
	if strings.TrimSpace(line) == "" {
		return nil
	}
	parts := strings.Split(line, "|")
	cells := make([]markdowndoc.TableCell, 0, len(parts))
	for _, part := range parts {
		text, spans := parseMarkdownInline(strings.TrimSpace(part), nil)
		cells = append(cells, markdowndoc.TableCell{Text: text, Spans: compactMarkdownSpans(text, spans)})
	}
	return cells
}

func markdownTableSource(table markdowndoc.Table) string {
	if len(table.Rows) == 0 {
		return ""
	}
	columns := markdownTableColumns(table)
	lines := make([]string, 0, len(table.Rows)+1)
	for index, row := range table.Rows {
		cells := make([]string, columns)
		for column := 0; column < columns; column++ {
			value := ""
			if column < len(row) {
				value = row[column].Text
			}
			cells[column] = " " + strings.ReplaceAll(value, "|", "\\|") + " "
		}
		lines = append(lines, "|"+strings.Join(cells, "|")+"|")
		if index+1 == max(1, table.HeaderRows) || (table.HeaderRows == 0 && index == 0) {
			sep := make([]string, columns)
			for column := range sep {
				sep[column] = " --- "
			}
			lines = append(lines, "|"+strings.Join(sep, "|")+"|")
		}
	}
	return strings.Join(lines, "\n")
}

func defaultMarkdownTable() markdowndoc.Table {
	row := func() []markdowndoc.TableCell { return []markdowndoc.TableCell{{}, {}, {}} }
	return markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{row(), row()}}
}

func markdownTypedTableSeparator(value string) bool {
	value = strings.TrimSpace(value)
	if !strings.Contains(value, "-") {
		return false
	}
	trimmed := strings.Trim(value, "|")
	for _, cell := range strings.Split(trimmed, "|") {
		cell = strings.TrimSpace(strings.Trim(strings.TrimSpace(cell), ":"))
		if cell != "" && strings.Trim(cell, "-") != "" {
			return false
		}
	}
	return true
}

// flattenMarkdownBlockLines splits stored blocks that still contain newlines so each
// editor line remaps against the matching previous line's spans.
func flattenMarkdownBlockLines(blocks []markdowndoc.Block) []markdowndoc.Block {
	flattened := make([]markdowndoc.Block, 0, len(blocks))
	for _, block := range blocks {
		if block.IsStructural() || !strings.Contains(block.Text, "\n") {
			flattened = append(flattened, block)
			continue
		}
		lines := strings.Split(strings.ReplaceAll(block.Text, "\r\n", "\n"), "\n")
		offset := 0
		for index, line := range lines {
			part := block
			part.Text = line
			part.Spans = markdownDocSpansIntersectingLine(block.Spans, offset, utf8.RuneCountInString(line))
			if index > 0 {
				part.ID = uuid.NewString()
			}
			flattened = append(flattened, part)
			offset += utf8.RuneCountInString(line) + 1
		}
	}
	return flattened
}

func markdownDocSpansIntersectingLine(spans []markdowndoc.Span, start, length int) []markdowndoc.Span {
	end := start + length
	intersected := make([]markdowndoc.Span, 0, len(spans))
	for _, span := range spans {
		from, to := max(span.Start, start), min(span.End, end)
		if to <= from {
			continue
		}
		span.Start = from - start
		span.End = to - start
		intersected = append(intersected, span)
	}
	return intersected
}

func remapMarkdownSpans(oldValue, newValue string, spans []markdowndoc.Span) []markdowndoc.Span {
	oldRunes, newRunes := []rune(oldValue), []rune(newValue)
	prefix := 0
	for prefix < len(oldRunes) && prefix < len(newRunes) && oldRunes[prefix] == newRunes[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(oldRunes)-prefix && suffix < len(newRunes)-prefix && oldRunes[len(oldRunes)-1-suffix] == newRunes[len(newRunes)-1-suffix] {
		suffix++
	}
	oldEnd, newEnd := len(oldRunes)-suffix, len(newRunes)-suffix
	delta := newEnd - oldEnd
	result := make([]markdowndoc.Span, 0, len(spans))
	for _, span := range spans {
		if span.End <= prefix {
			result = append(result, span)
			continue
		}
		if span.Start >= oldEnd {
			span.Start += delta
			span.End += delta
			result = append(result, span)
			continue
		}
		span.Start = min(span.Start, prefix)
		span.End = max(span.Start, span.End+delta)
		if span.End > span.Start {
			result = append(result, span)
		}
	}
	return result
}

func parseMarkdownInline(value string, spans []markdowndoc.Span) (string, []markdowndoc.Span) {
	for _, rule := range markdownDocInlineRules {
		for {
			match := rule.pattern.FindStringSubmatchIndex(value)
			if match == nil {
				break
			}
			runes := []rune(value)
			byteToRune := func(byteOffset int) int { return utf8.RuneCountInString(value[:byteOffset]) }
			fullStart, fullEnd := byteToRune(match[0]), byteToRune(match[1])
			contentStart, contentEnd := byteToRune(match[2]), byteToRune(match[3])
			content := string(runes[contentStart:contentEnd])
			span := markdowndoc.Span{Start: fullStart, End: fullStart + utf8.RuneCountInString(content)}
			rule.apply(&span)
			if span.Link == "$2" && len(match) >= 6 {
				span.Link = value[match[4]:match[5]]
			}
			value = string(runes[:fullStart]) + content + string(runes[fullEnd:])
			spans = remapMarkdownSpans(string(runes), value, spans)
			spans = append(spans, span)
		}
	}
	return value, spans
}

func compactMarkdownSpans(value string, spans []markdowndoc.Span) []markdowndoc.Span {
	styles := make([]markdownDocInlineStyle, utf8.RuneCountInString(value))
	for _, span := range spans {
		for index := max(0, span.Start); index < min(len(styles), span.End); index++ {
			styles[index].bold = styles[index].bold || span.Bold
			styles[index].italic = styles[index].italic || span.Italic
			styles[index].underline = styles[index].underline || span.Underline
			styles[index].strike = styles[index].strike || span.Strike
			styles[index].code = styles[index].code || span.Code
			styles[index].link = markdownDocFirstNonEmpty(styles[index].link, span.Link)
		}
	}
	return spansFromMarkdownDocStyles(styles)
}

// ToggleMarkdownInline applies or removes one style across every selected block range.
func ToggleMarkdownInline(document markdowndoc.Document, ranges []MarkdownBlockRange, selection woxui.TextSelection, kind string, link string) markdowndoc.Document {
	start, end := selection.Start(), selection.End()
	if start == end {
		return document
	}
	allActive := true
	for _, blockRange := range ranges {
		from, to := max(start, blockRange.TextStart), min(end, blockRange.TextEnd)
		// Dividers project a placeholder rule but own no inline text to style.
		if from >= to || document.Blocks[blockRange.Block].Type == markdowndoc.BlockDivider {
			continue
		}
		styles := markdownDocBlockStyles(document.Blocks[blockRange.Block], document.Blocks[blockRange.Block].Text)
		for index := from - blockRange.TextStart; index < to-blockRange.TextStart; index++ {
			if !markdownDocStyleActive(styles[index], kind, link) {
				allActive = false
			}
		}
	}
	for _, blockRange := range ranges {
		from, to := max(start, blockRange.TextStart), min(end, blockRange.TextEnd)
		if from >= to || document.Blocks[blockRange.Block].Type == markdowndoc.BlockDivider {
			continue
		}
		block := &document.Blocks[blockRange.Block]
		styles := markdownDocBlockStyles(*block, block.Text)
		for index := from - blockRange.TextStart; index < to-blockRange.TextStart; index++ {
			setMarkdownDocStyle(&styles[index], kind, !allActive, link)
		}
		block.Spans = spansFromMarkdownDocStyles(styles)
	}
	return document
}

// ToggleMarkdownTableInline applies one inline style to the focused table cell.
func ToggleMarkdownTableInline(document markdowndoc.Document, block, row, column int, kind, link string) markdowndoc.Document {
	cell := markdownTableCell(document, block, row, column)
	if cell == nil || cell.Text == "" {
		return document
	}
	styles := markdownDocBlockStyles(markdowndoc.Block{Text: cell.Text, Spans: cell.Spans}, cell.Text)
	allActive := len(styles) > 0
	for _, style := range styles {
		if !markdownDocStyleActive(style, kind, link) {
			allActive = false
			break
		}
	}
	for index := range styles {
		setMarkdownDocStyle(&styles[index], kind, !allActive, link)
	}
	cell.Spans = spansFromMarkdownDocStyles(styles)
	return document
}

func markdownTableCell(document markdowndoc.Document, block, row, column int) *markdowndoc.TableCell {
	if block < 0 || block >= len(document.Blocks) || document.Blocks[block].Table == nil {
		return nil
	}
	table := document.Blocks[block].Table
	if row < 0 || row >= len(table.Rows) || column < 0 || column >= len(table.Rows[row]) {
		return nil
	}
	return &table.Rows[row][column]
}

// MarkdownActiveFormats reports which format-bar controls match the caret or selection.
func MarkdownActiveFormats(document markdowndoc.Document, ranges []MarkdownBlockRange, selection woxui.TextSelection) map[string]bool {
	active := map[string]bool{}
	if len(document.Blocks) == 0 {
		return active
	}
	if len(ranges) > 0 {
		index := MarkdownBlockAt(ranges, selection.Focus)
		if index >= 0 && index < len(document.Blocks) {
			applyMarkdownBlockFormat(active, document.Blocks[index].Type)
		}
		inline := markdownDocInlineStyleAt(document, ranges, selection)
		applyMarkdownInlineFormat(active, inline)
	}
	return active
}

// MarkdownActiveFormatsForTable reports format-bar state for a focused table cell.
// Block styles come from the table itself, not leftover text-caret selection outside the grid.
func MarkdownActiveFormatsForTable(document markdowndoc.Document, block, row, column int) map[string]bool {
	active := map[string]bool{}
	applyMarkdownBlockFormat(active, markdowndoc.BlockTable)
	cell := markdownTableCell(document, block, row, column)
	if cell == nil || cell.Text == "" {
		return active
	}
	styles := markdownDocBlockStyles(markdowndoc.Block{Text: cell.Text, Spans: cell.Spans}, cell.Text)
	if len(styles) == 0 {
		return active
	}
	combined := styles[0]
	for _, style := range styles[1:] {
		combined.bold = combined.bold && style.bold
		combined.italic = combined.italic && style.italic
		combined.underline = combined.underline && style.underline
		combined.strike = combined.strike && style.strike
		combined.code = combined.code && style.code
		if combined.link != style.link {
			combined.link = ""
		}
	}
	applyMarkdownInlineFormat(active, combined)
	return active
}

func applyMarkdownBlockFormat(active map[string]bool, blockType markdowndoc.BlockType) {
	switch blockType {
	case markdowndoc.BlockHeading1, markdowndoc.BlockHeading2, markdowndoc.BlockHeading3:
		active["block"] = true
	case markdowndoc.BlockCode:
		active["code"] = true
	case markdowndoc.BlockBullet:
		active["bullet"] = true
	case markdowndoc.BlockOrdered:
		active["ordered"] = true
	case markdowndoc.BlockTask:
		active["task"] = true
	case markdowndoc.BlockQuote:
		active["quote"] = true
	case markdowndoc.BlockDivider:
		active["divider"] = true
	case markdowndoc.BlockTable:
		active["table"] = true
	}
}

func applyMarkdownInlineFormat(active map[string]bool, inline markdownDocInlineStyle) {
	if inline.bold {
		active["bold"] = true
	}
	if inline.italic {
		active["italic"] = true
	}
	if inline.underline {
		active["underline"] = true
	}
	if inline.strike {
		active["strike"] = true
	}
	if inline.code {
		active["code"] = true
	}
	if inline.link != "" {
		active["link"] = true
	}
}

func markdownDocInlineStyleAt(document markdowndoc.Document, ranges []MarkdownBlockRange, selection woxui.TextSelection) markdownDocInlineStyle {
	start, end := selection.Start(), selection.End()
	if start == end {
		return markdownDocInlineStyleAtOffset(document, ranges, start)
	}
	var combined *markdownDocInlineStyle
	for _, blockRange := range ranges {
		from, to := max(start, blockRange.TextStart), min(end, blockRange.TextEnd)
		// A divider's placeholder rule has no backing text, so select-all must not index its styles.
		if from >= to || document.Blocks[blockRange.Block].Type == markdowndoc.BlockDivider {
			continue
		}
		styles := markdownDocBlockStyles(document.Blocks[blockRange.Block], document.Blocks[blockRange.Block].Text)
		for index := from - blockRange.TextStart; index < to-blockRange.TextStart; index++ {
			style := styles[index]
			if combined == nil {
				current := style
				combined = &current
				continue
			}
			combined.bold = combined.bold && style.bold
			combined.italic = combined.italic && style.italic
			combined.underline = combined.underline && style.underline
			combined.strike = combined.strike && style.strike
			combined.code = combined.code && style.code
			if combined.link != style.link {
				combined.link = ""
			}
		}
	}
	if combined == nil {
		return markdownDocInlineStyle{}
	}
	return *combined
}

func markdownDocInlineStyleAtOffset(document markdowndoc.Document, ranges []MarkdownBlockRange, offset int) markdownDocInlineStyle {
	index := MarkdownBlockAt(ranges, offset)
	if index < 0 || index >= len(document.Blocks) {
		return markdownDocInlineStyle{}
	}
	blockRange := ranges[0]
	for _, candidate := range ranges {
		if candidate.Block == index {
			blockRange = candidate
			break
		}
	}
	styles := markdownDocBlockStyles(document.Blocks[index], document.Blocks[index].Text)
	if len(styles) == 0 {
		return markdownDocInlineStyle{}
	}
	runeOffset := offset - blockRange.TextStart
	if runeOffset >= len(styles) {
		runeOffset = len(styles) - 1
	}
	if runeOffset < 0 {
		return markdownDocInlineStyle{}
	}
	return styles[runeOffset]
}

func markdownDocStyleActive(style markdownDocInlineStyle, kind, link string) bool {
	switch kind {
	case "bold":
		return style.bold
	case "italic":
		return style.italic
	case "underline":
		return style.underline
	case "strike":
		return style.strike
	case "code":
		return style.code
	case "link":
		return style.link != "" && (link == "" || style.link == link)
	default:
		return false
	}
}

func setMarkdownDocStyle(style *markdownDocInlineStyle, kind string, enabled bool, link string) {
	switch kind {
	case "bold":
		style.bold = enabled
	case "italic":
		style.italic = enabled
	case "underline":
		style.underline = enabled
	case "strike":
		style.strike = enabled
	case "code":
		style.code = enabled
	case "link":
		if enabled {
			style.link = link
		} else {
			style.link = ""
		}
	}
}

func spansFromMarkdownDocStyles(styles []markdownDocInlineStyle) []markdowndoc.Span {
	spans := make([]markdowndoc.Span, 0)
	for start := 0; start < len(styles); {
		if styles[start] == (markdownDocInlineStyle{}) {
			start++
			continue
		}
		end := start + 1
		for end < len(styles) && styles[end] == styles[start] {
			end++
		}
		style := styles[start]
		spans = append(spans, markdowndoc.Span{Start: start, End: end, Bold: style.bold, Italic: style.italic, Underline: style.underline, Strike: style.strike, Code: style.code, Link: style.link})
		start = end
	}
	return spans
}

// MarkdownBlockAt returns the document block that contains the projected caret offset.
func MarkdownBlockAt(ranges []MarkdownBlockRange, offset int) int {
	for _, blockRange := range ranges {
		if offset <= blockRange.End {
			return blockRange.Block
		}
	}
	if len(ranges) == 0 {
		return 0
	}
	return ranges[len(ranges)-1].Block
}

// MarkdownOpenableLink keeps pointer activation on the same schemes Window.OpenExternalURL accepts.
func MarkdownOpenableLink(target string) string {
	target = strings.TrimSpace(target)
	parsed, err := url.ParseRequestURI(target)
	if err != nil {
		return ""
	}
	if (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" {
		return parsed.String()
	}
	if parsed.Scheme == "mailto" && parsed.Opaque != "" {
		return parsed.String()
	}
	return ""
}

// ValidateCustomLinkScheme checks that a plugin-declared custom URI scheme uses valid
// lowercase ASCII scheme syntax and does not shadow built-in or dangerous schemes.
func ValidateCustomLinkScheme(scheme string) error {
	if len(scheme) == 0 || len(scheme) > 32 {
		return fmt.Errorf("customLinkSchemes entry must be 1-32 bytes")
	}
	for i := 0; i < len(scheme); i++ {
		c := scheme[i]
		if i == 0 {
			if c < 'a' || c > 'z' {
				return fmt.Errorf("customLinkSchemes entry %q must start with lowercase a-z", scheme)
			}
			continue
		}
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.') {
			return fmt.Errorf("customLinkSchemes entry %q contains invalid character %q", scheme, c)
		}
	}
	switch scheme {
	case "http", "https", "mailto", "javascript", "vbscript", "data", "file", "blob", "about":
		return fmt.Errorf("customLinkSchemes cannot include built-in or disallowed scheme %q", scheme)
	}
	return nil
}

// MarkdownCustomLink accepts external openable links plus explicitly allowlisted custom
// URI schemes handled by a plugin's onLinkPress callback (for example "notebook-wiki:...").
// Unlisted or dangerous schemes are rejected.
func MarkdownCustomLink(target string, allowedSchemes ...string) string {
	if link := MarkdownOpenableLink(target); link != "" {
		return link
	}
	if len(allowedSchemes) == 0 {
		return ""
	}
	target = strings.TrimSpace(target)
	if target == "" || strings.ContainsAny(target, " \t\r\n") {
		return ""
	}
	parsed, err := url.Parse(target)
	if err != nil || parsed.Scheme == "" {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if ValidateCustomLinkScheme(scheme) != nil {
		return ""
	}
	allowed := false
	for _, s := range allowedSchemes {
		if strings.EqualFold(s, scheme) {
			allowed = true
			break
		}
	}
	if !allowed {
		return ""
	}
	if parsed.Opaque == "" && parsed.Host == "" && parsed.Path == "" {
		return ""
	}
	return parsed.String()
}

// MarkdownLinkAtOffset returns the openable URL under a projected editor offset.
func MarkdownLinkAtOffset(document markdowndoc.Document, ranges []MarkdownBlockRange, offset int) string {
	return markdownLinkAtOffset(document, ranges, offset, MarkdownOpenableLink)
}

// MarkdownCustomLinkAtOffset returns the openable or allowlisted custom-scheme URL under a projected editor offset.
func MarkdownCustomLinkAtOffset(document markdowndoc.Document, ranges []MarkdownBlockRange, offset int, allowedSchemes ...string) string {
	return markdownLinkAtOffset(document, ranges, offset, func(target string) string {
		return MarkdownCustomLink(target, allowedSchemes...)
	})
}

func markdownLinkAtOffset(document markdowndoc.Document, ranges []MarkdownBlockRange, offset int, resolve func(string) string) string {
	if len(document.Blocks) == 0 || len(ranges) == 0 {
		return ""
	}
	index := MarkdownBlockAt(ranges, offset)
	blockRange := MarkdownRangeForBlock(ranges, index)
	if offset < blockRange.TextStart || offset > blockRange.TextEnd {
		return ""
	}
	block := document.Blocks[index]
	styles := markdownDocBlockStyles(block, block.Text)
	if len(styles) == 0 {
		return ""
	}
	runeOffset := offset - blockRange.TextStart
	if runeOffset < 0 || runeOffset > len(styles) {
		return ""
	}
	if runeOffset < len(styles) {
		if link := resolve(styles[runeOffset].link); link != "" {
			return link
		}
	}
	if runeOffset > 0 {
		return resolve(styles[runeOffset-1].link)
	}
	return ""
}

// MarkdownInteractiveLinkAtOffset returns the openable or allowlisted custom-scheme URL under offset
// only when its resolved MarkdownLinkStyle permits interaction.
func MarkdownInteractiveLinkAtOffset(document markdowndoc.Document, ranges []MarkdownBlockRange, offset int, opts MarkdownProjectionOptions) string {
	return markdownLinkAtOffset(document, ranges, offset, func(target string) string {
		resolved := MarkdownCustomLink(target, opts.CustomLinkSchemes...)
		if resolved == "" || !MarkdownLinkInteractive(opts.LinkStyles, resolved) {
			return ""
		}
		return resolved
	})
}

// MarkdownRangeForBlock resolves a document block index to offsets within the projected text segment.
func MarkdownRangeForBlock(ranges []MarkdownBlockRange, block int) MarkdownBlockRange {
	for _, blockRange := range ranges {
		if blockRange.Block == block {
			return blockRange
		}
	}
	return ranges[0]
}

// MarkdownTaskAtCaret returns the task block that contains the caret, or -1.
func MarkdownTaskAtCaret(document markdowndoc.Document, ranges []MarkdownBlockRange, selection woxui.TextSelection) int {
	if len(document.Blocks) == 0 || len(ranges) == 0 {
		return -1
	}
	index := MarkdownBlockAt(ranges, selection.Focus)
	if index < 0 || index >= len(document.Blocks) || document.Blocks[index].Type != markdowndoc.BlockTask {
		return -1
	}
	return index
}

// MarkdownTaskGroup reports the inclusive start and exclusive end of a task plus
// following more-indented list items that should move with it.
func MarkdownTaskGroup(document markdowndoc.Document, index int) (int, int) {
	if index < 0 || index >= len(document.Blocks) || document.Blocks[index].Type != markdowndoc.BlockTask {
		return index, index
	}
	end := index + 1
	indent := document.Blocks[index].Indent
	for end < len(document.Blocks) {
		block := document.Blocks[end]
		if !markdownDocListBlock(block) || block.Indent <= indent {
			break
		}
		end++
	}
	return index, end
}

func markdownDocListBlock(block markdowndoc.Block) bool {
	return block.Type == markdowndoc.BlockBullet || block.Type == markdowndoc.BlockOrdered || block.Type == markdowndoc.BlockTask
}

// MarkdownTaskLiveDest maps a document-local Y onto an insert-before index using
// wrapped-line midpoints so neighboring items do not oscillate while dragging.
func MarkdownTaskLiveDest(document markdowndoc.Document, ranges []MarkdownBlockRange, from int, contentY, lineHeight, innerWidth float32, value string, runs []MarkdownTextRun, style woxui.TextStyle, window *woxui.Window) int {
	var measurer textFieldMeasurer
	if window != nil {
		measurer = window
	}
	return markdownTaskLiveDest(document, ranges, from, contentY, lineHeight, textFieldRichLines(value, measurer, style, innerWidth, true, MarkdownFieldRuns(runs)))
}

func markdownTaskLiveDest(document markdowndoc.Document, ranges []MarkdownBlockRange, from int, contentY, lineHeight float32, lines []textFieldLine) int {
	start, end := MarkdownTaskGroup(document, from)
	if start >= end || lineHeight <= 0 || len(lines) == 0 {
		return start
	}
	target := -1
	var targetTop, targetBottom float32
	for _, blockRange := range ranges {
		top, bottom, ok := markdownRangeContentSpan(ranges, lines, lineHeight, blockRange.Block)
		if !ok {
			continue
		}
		if contentY >= top && contentY < bottom {
			target = blockRange.Block
			targetTop, targetBottom = top, bottom
		}
	}
	if target < 0 {
		if contentY < 0 {
			return 0
		}
		return len(document.Blocks)
	}
	if target >= start && target < end {
		return start
	}
	mid := (targetTop + targetBottom) / 2
	if target < start {
		if contentY < mid {
			return target
		}
		return target + 1
	}
	if contentY > mid {
		return target + 1
	}
	return target
}

func markdownRangeContentSpan(ranges []MarkdownBlockRange, lines []textFieldLine, lineHeight float32, block int) (float32, float32, bool) {
	blockRange, ok := markdownBlockRangeByIndex(ranges, block)
	if !ok {
		return 0, 0, false
	}
	first, last := -1, -1
	for index, line := range lines {
		if line.end < blockRange.Start || line.start > blockRange.End {
			continue
		}
		if first < 0 {
			first = index
		}
		last = index
	}
	if first < 0 {
		return 0, 0, false
	}
	layout := textFieldLayoutLines(lines, lineHeight)
	top := layout.top(first)
	bottom := layout.top(last) + layout.box(last)
	if last+1 < layout.count {
		bottom = layout.top(last + 1)
	}
	return top, bottom, true
}

func markdownBlockRangeByIndex(ranges []MarkdownBlockRange, block int) (MarkdownBlockRange, bool) {
	for _, blockRange := range ranges {
		if blockRange.Block == block {
			return blockRange, true
		}
	}
	return MarkdownBlockRange{}, false
}

// markdownTaskInsertLineY is the document Y of the gap before dest.
func markdownTaskInsertLineY(document markdowndoc.Document, ranges []MarkdownBlockRange, dest int, lineHeight float32, lines []textFieldLine) (float32, bool) {
	if lineHeight <= 0 || len(lines) == 0 {
		return 0, false
	}
	if dest <= 0 {
		return 0, true
	}
	if dest >= len(document.Blocks) {
		return textFieldLayoutLines(lines, lineHeight).total, true
	}
	top, _, ok := markdownRangeContentSpan(ranges, lines, lineHeight, dest)
	return top, ok
}

// MarkdownTaskDropDest maps a pointer offset onto an insert-before index for MoveMarkdownTaskGroup.
func MarkdownTaskDropDest(document markdowndoc.Document, ranges []MarkdownBlockRange, from, offset int) int {
	start, end := MarkdownTaskGroup(document, from)
	if start >= end || len(ranges) == 0 {
		return start
	}
	target := MarkdownBlockAt(ranges, offset)
	if target < start {
		return target
	}
	if target >= end {
		return target + 1
	}
	return start
}

// MarkdownTaskNudgeDest moves a task group one slot up or down.
func MarkdownTaskNudgeDest(document markdowndoc.Document, from, delta int) int {
	start, end := MarkdownTaskGroup(document, from)
	if start >= end {
		return start
	}
	if delta < 0 {
		return max(0, start-1)
	}
	return min(len(document.Blocks), end+1)
}

// MoveMarkdownTaskGroup moves the task at from (and its indented descendants) so the
// group starts at dest in the resulting document. dest is an insert-before index
// in the original document; dest == len(Blocks) appends.
func MoveMarkdownTaskGroup(document markdowndoc.Document, from, dest int) (markdowndoc.Document, int) {
	start, end := MarkdownTaskGroup(document, from)
	if start >= end {
		return document, from
	}
	if dest < 0 {
		dest = 0
	}
	if dest > len(document.Blocks) {
		dest = len(document.Blocks)
	}
	if dest >= start && dest <= end {
		return document, start
	}
	updated := CloneMarkdownDocument(document)
	group := append([]markdowndoc.Block(nil), updated.Blocks[start:end]...)
	updated.Blocks = slices.Delete(updated.Blocks, start, end)
	if dest > start {
		dest -= end - start
	}
	updated.Blocks = slices.Insert(updated.Blocks, dest, group...)
	return updated, dest
}

// MarkdownTaskAtOffset limits task activation to the rendered checkbox prefix.
func MarkdownTaskAtOffset(document markdowndoc.Document, ranges []MarkdownBlockRange, offset int) (int, bool) {
	if len(document.Blocks) == 0 || len(ranges) == 0 {
		return 0, false
	}
	index := MarkdownBlockAt(ranges, offset)
	blockRange := MarkdownRangeForBlock(ranges, index)
	return index, document.Blocks[index].Type == markdowndoc.BlockTask && offset >= blockRange.Marker && offset <= blockRange.TextStart
}

// MarkdownDividerAtOffset treats a horizontal rule as an atomic visual block rather than selectable placeholder text.
func MarkdownDividerAtOffset(document markdowndoc.Document, ranges []MarkdownBlockRange, offset int) bool {
	if len(document.Blocks) == 0 || len(ranges) == 0 {
		return false
	}
	index := MarkdownBlockAt(ranges, offset)
	blockRange := MarkdownRangeForBlock(ranges, index)
	return document.Blocks[index].Type == markdowndoc.BlockDivider && offset >= blockRange.Start && offset <= blockRange.End
}

// ContinueMarkdownBlock splits a list or quote and keeps the same marker on the new block.
func ContinueMarkdownBlock(document markdowndoc.Document, ranges []MarkdownBlockRange, selection woxui.TextSelection) (markdowndoc.Document, int, bool) {
	if !selection.Collapsed() || len(document.Blocks) == 0 || len(ranges) == 0 {
		return document, 0, false
	}
	index := MarkdownBlockAt(ranges, selection.Focus)
	block := document.Blocks[index]
	switch block.Type {
	case markdowndoc.BlockBullet, markdowndoc.BlockOrdered, markdowndoc.BlockTask, markdowndoc.BlockQuote:
	default:
		return document, 0, false
	}

	updated := CloneMarkdownDocument(document)
	if block.Text == "" {
		updated.Blocks[index].Type = markdowndoc.BlockParagraph
		updated.Blocks[index].Checked = false
		updated.Blocks[index].Indent = 0
		return updated, index, true
	}

	runes := []rune(block.Text)
	blockRange := MarkdownRangeForBlock(ranges, index)
	offset := max(0, min(len(runes), selection.Focus-blockRange.TextStart))
	styles := markdownDocBlockStyles(block, block.Text)
	updated.Blocks[index].Text = string(runes[:offset])
	updated.Blocks[index].Spans = spansFromMarkdownDocStyles(styles[:offset])
	next := markdowndoc.Block{ID: uuid.NewString(), Type: block.Type, Text: string(runes[offset:]), Indent: block.Indent, Spans: spansFromMarkdownDocStyles(styles[offset:])}
	updated.Blocks = slices.Insert(updated.Blocks, index+1, next)
	return updated, index + 1, true
}

// AdjustMarkdownListIndent changes the active list item without exposing indentation as document text.
func AdjustMarkdownListIndent(document markdowndoc.Document, ranges []MarkdownBlockRange, selection woxui.TextSelection, delta int) (markdowndoc.Document, int, bool, bool) {
	if !selection.Collapsed() || len(document.Blocks) == 0 || len(ranges) == 0 {
		return document, 0, false, false
	}
	index := MarkdownBlockAt(ranges, selection.Focus)
	block := document.Blocks[index]
	if block.Type != markdowndoc.BlockBullet && block.Type != markdowndoc.BlockOrdered && block.Type != markdowndoc.BlockTask {
		return document, index, false, false
	}
	next := max(0, min(markdowndoc.MaximumIndent, block.Indent+delta))
	if delta > 0 {
		if index == 0 {
			next = block.Indent
		} else {
			previous := document.Blocks[index-1]
			if (previous.Type != markdowndoc.BlockBullet && previous.Type != markdowndoc.BlockOrdered && previous.Type != markdowndoc.BlockTask) || previous.Indent < block.Indent {
				next = block.Indent
			}
		}
	}
	if next == block.Indent {
		return document, index, false, true
	}
	updated := CloneMarkdownDocument(document)
	updated.Blocks[index].Indent = next
	return updated, index, true, true
}

// CloneMarkdownDocument copies blocks, spans, and table cells for undo snapshots.
func CloneMarkdownDocument(document markdowndoc.Document) markdowndoc.Document {
	clone := markdowndoc.Document{Version: document.Version, Blocks: make([]markdowndoc.Block, len(document.Blocks))}
	for index, block := range document.Blocks {
		clone.Blocks[index] = block
		clone.Blocks[index].Spans = append([]markdowndoc.Span(nil), block.Spans...)
		if block.Table != nil {
			table := *block.Table
			table.Rows = make([][]markdowndoc.TableCell, len(block.Table.Rows))
			for rowIndex, row := range block.Table.Rows {
				table.Rows[rowIndex] = make([]markdowndoc.TableCell, len(row))
				for column, cell := range row {
					table.Rows[rowIndex][column] = cell
					table.Rows[rowIndex][column].Spans = append([]markdowndoc.Span(nil), cell.Spans...)
				}
			}
			clone.Blocks[index].Table = &table
		}
		if block.Image != nil {
			image := *block.Image
			clone.Blocks[index].Image = &image
		}
		if block.File != nil {
			file := *block.File
			clone.Blocks[index].File = &file
		}
		if block.Custom != nil {
			custom := *block.Custom
			clone.Blocks[index].Custom = &custom
		}
	}
	return clone
}

// MarkdownDocumentSegments splits a document into linear text runs and table blocks.
func MarkdownDocumentSegments(document markdowndoc.Document) []MarkdownDocumentSegment {
	return markdownDocumentSegments(document)
}

// MarkdownSegmentDocument returns the blocks owned by one editor segment.
func MarkdownSegmentDocument(document markdowndoc.Document, segment MarkdownDocumentSegment) markdowndoc.Document {
	return markdownSegmentDocument(document, segment)
}

func markdownDocumentSegments(document markdowndoc.Document) []MarkdownDocumentSegment {
	segments := make([]MarkdownDocumentSegment, 0)
	start := 0
	for index, block := range document.Blocks {
		if !block.IsStructural() {
			continue
		}
		if start < index {
			segments = append(segments, MarkdownDocumentSegment{Start: start, End: index})
		}
		segments = append(segments, MarkdownDocumentSegment{
			Start:  index,
			End:    index + 1,
			Table:  block.Type == markdowndoc.BlockTable,
			Image:  block.Type == markdowndoc.BlockImage,
			File:   block.Type == markdowndoc.BlockFile,
			Custom: block.Type == markdowndoc.BlockCustom,
		})
		start = index + 1
	}
	if start < len(document.Blocks) || len(segments) == 0 {
		segments = append(segments, MarkdownDocumentSegment{Start: start, End: max(start, len(document.Blocks))})
	}
	return segments
}

// ProjectMarkdownSegment projects one text segment and remaps ranges onto the full document.
func ProjectMarkdownSegment(document markdowndoc.Document, segment MarkdownDocumentSegment, base woxui.TextStyle, theme ControlTheme, customLinkSchemes ...string) (string, []MarkdownTextRun, []MarkdownBlockRange) {
	return ProjectMarkdownSegmentWithOptions(document, segment, base, theme, MarkdownProjectionOptions{CustomLinkSchemes: customLinkSchemes})
}

// ProjectMarkdownSegmentWithOptions projects one text segment with custom link schemes and styles.
func ProjectMarkdownSegmentWithOptions(document markdowndoc.Document, segment MarkdownDocumentSegment, base woxui.TextStyle, theme ControlTheme, opts MarkdownProjectionOptions) (string, []MarkdownTextRun, []MarkdownBlockRange) {
	value, runs, ranges := projectMarkdownDocument(markdownSegmentDocument(document, segment), base, theme, segment.Start > 0, opts)
	for index := range ranges {
		ranges[index].Block += segment.Start
	}
	return value, runs, ranges
}

// ReplaceMarkdownSegment writes parsed text-segment blocks back without disturbing neighboring tables.
func ReplaceMarkdownSegment(document markdowndoc.Document, segment MarkdownDocumentSegment, blocks []markdowndoc.Block) markdowndoc.Document {
	return replaceMarkdownSegment(document, segment, blocks)
}

// MarkdownSegmentAtBlock returns the text or table segment that contains the document block.
func MarkdownSegmentAtBlock(document markdowndoc.Document, block int) MarkdownDocumentSegment {
	for _, segment := range markdownDocumentSegments(document) {
		if block >= segment.Start && block < segment.End {
			return segment
		}
	}
	return MarkdownDocumentSegment{Start: 0, End: len(document.Blocks)}
}

func markdownSegmentDocument(document markdowndoc.Document, segment MarkdownDocumentSegment) markdowndoc.Document {
	if segment.Start >= len(document.Blocks) {
		return markdowndoc.Document{Version: document.Version, Blocks: []markdowndoc.Block{{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph}}}
	}
	return markdowndoc.Document{Version: document.Version, Blocks: append([]markdowndoc.Block(nil), document.Blocks[segment.Start:segment.End]...)}
}

func markdownDocBlockIsEmptyText(block markdowndoc.Block) bool {
	if block.IsStructural() {
		return false
	}
	return strings.TrimSpace(block.Text) == ""
}

// MarkdownSegmentIsEmpty reports whether a text segment contains only blank blocks.
func MarkdownSegmentIsEmpty(document markdowndoc.Document, segment MarkdownDocumentSegment) bool {
	if segment.Structural() || segment.Start < 0 || segment.Start >= segment.End || segment.End > len(document.Blocks) {
		return false
	}
	for index := segment.Start; index < segment.End; index++ {
		if !markdownDocBlockIsEmptyText(document.Blocks[index]) {
			return false
		}
	}
	return true
}

func ensureMarkdownDocumentHasTextBlock(document markdowndoc.Document) markdowndoc.Document {
	if len(document.Blocks) == 0 {
		document.Blocks = []markdowndoc.Block{{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph}}
		return document
	}
	hasText := false
	for _, block := range document.Blocks {
		if !block.IsStructural() {
			hasText = true
			break
		}
	}
	if !hasText {
		document.Blocks = append(document.Blocks, markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph})
	}
	return ensureMarkdownImageEditGaps(document)
}

// DeleteMarkdownCustomBlock removes one custom block slot and keeps a text block when the document would be empty.
func DeleteMarkdownCustomBlock(document markdowndoc.Document, block int) markdowndoc.Document {
	if block < 0 || block >= len(document.Blocks) || document.Blocks[block].Type != markdowndoc.BlockCustom {
		return document
	}
	updated := CloneMarkdownDocument(document)
	updated.Blocks = slices.Delete(updated.Blocks, block, block+1)
	return ensureMarkdownDocumentHasTextBlock(updated)
}

// ensureMarkdownImageEditGaps keeps empty paragraphs around images and files so clicks and arrow keys can land a caret.
func ensureMarkdownImageEditGaps(document markdowndoc.Document) markdowndoc.Document {
	if len(document.Blocks) == 0 {
		return document
	}
	isAttachment := func(t markdowndoc.BlockType) bool {
		return t == markdowndoc.BlockImage || t == markdowndoc.BlockFile || t == markdowndoc.BlockCustom
	}
	blocks := make([]markdowndoc.Block, 0, len(document.Blocks)+2)
	if isAttachment(document.Blocks[0].Type) {
		blocks = append(blocks, markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph})
	}
	for index, block := range document.Blocks {
		if index > 0 && isAttachment(document.Blocks[index-1].Type) && isAttachment(block.Type) {
			blocks = append(blocks, markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph})
		}
		blocks = append(blocks, block)
	}
	if isAttachment(blocks[len(blocks)-1].Type) {
		blocks = append(blocks, markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph})
	}
	document.Blocks = blocks
	return document
}

// RemoveEmptyMarkdownSegment deletes a blank text run so neighboring tables can sit together.
func RemoveEmptyMarkdownSegment(document markdowndoc.Document, segment MarkdownDocumentSegment) (markdowndoc.Document, bool) {
	if !MarkdownSegmentIsEmpty(document, segment) || len(document.Blocks) <= segment.End-segment.Start {
		return document, false
	}
	updated := CloneMarkdownDocument(document)
	updated.Blocks = slices.Delete(updated.Blocks, segment.Start, segment.End)
	return ensureMarkdownDocumentHasTextBlock(updated), true
}

func replaceMarkdownSegment(document markdowndoc.Document, segment MarkdownDocumentSegment, blocks []markdowndoc.Block) markdowndoc.Document {
	updated := CloneMarkdownDocument(document)
	if segment.Start == segment.End && len(updated.Blocks) == 0 {
		updated.Blocks = blocks
		return updated
	}
	updated.Blocks = slices.Replace(updated.Blocks, segment.Start, min(segment.End, len(updated.Blocks)), blocks...)
	if len(updated.Blocks) == 0 {
		updated.Blocks = []markdowndoc.Block{{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph}}
	}
	return updated
}
