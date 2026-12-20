package markdowndoc

import (
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"wox/util/markdown"

	"github.com/google/uuid"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	goldmarkutil "github.com/yuin/goldmark/util"
	xhtml "golang.org/x/net/html"
)

var noteMarkdownParser = markdown.NewParser()

// EmptyDocument creates the smallest valid editable document.
func EmptyDocument() Document {
	return Document{Version: Version, Blocks: []Block{{ID: uuid.NewString(), Type: BlockParagraph}}}
}

// NormalizeDocument repairs persisted or externally parsed documents into the current schema.
func NormalizeDocument(document Document) Document {
	document.Version = Version
	if len(document.Blocks) == 0 {
		return EmptyDocument()
	}
	usedIDs := make(map[string]struct{}, len(document.Blocks))
	for _, source := range document.Blocks {
		if source.ID != "" {
			usedIDs[source.ID] = struct{}{}
		}
	}
	blocks := make([]Block, 0, len(document.Blocks))
	for _, source := range document.Blocks {
		block := source
		if block.ID == "" {
			block.ID = uuid.NewString()
		}
		usedIDs[block.ID] = struct{}{}
		if !validBlockType(block.Type) {
			block.Type = BlockParagraph
		}
		if block.Type == BlockParagraph && block.Table == nil {
			if extracted := splitParagraphTables(block); len(extracted) > 0 {
				for _, part := range extracted {
					if part.ID == "" {
						part.ID = uuid.NewString()
					}
					if part.Type == BlockTable {
						part.Table = normalizeTable(part.Table, part.Text)
						part.Text = tableToMarkdown(*part.Table)
						part.Spans = nil
						part.Image = nil
						blocks = append(blocks, part)
						continue
					}
					part.Table = nil
					part.Image = nil
					part.Spans = normalizeSpans(part.Text, part.Spans)
					blocks = append(blocks, part)
				}
				continue
			}
		}
		if block.Type != BlockTask {
			block.Checked = false
		}
		if noteListBlockType(block.Type) {
			block.Indent = max(0, min(MaximumIndent, block.Indent))
		} else {
			block.Indent = 0
		}
		if block.Type == BlockTable {
			block.Table = normalizeTable(block.Table, block.Text)
			block.Text = tableToMarkdown(*block.Table)
			block.Spans = nil
			block.Image = nil
			block.File = nil
			block.Custom = nil
			blocks = append(blocks, block)
			continue
		}
		if block.Type == BlockImage {
			if image := normalizeNoteImage(block.Image); image != nil {
				block.Image = image
				block.Table = nil
				block.File = nil
				block.Custom = nil
				block.Text = ""
				block.Spans = nil
				blocks = append(blocks, block)
			}
			continue
		}
		if block.Type == BlockFile {
			if file := normalizeNoteFile(block.File); file != nil {
				block.File = file
				block.Table = nil
				block.Image = nil
				block.Custom = nil
				block.Text = ""
				block.Spans = nil
				blocks = append(blocks, block)
			}
			continue
		}
		if block.Type == BlockCustom {
			if block.Custom != nil {
				key := strings.TrimSpace(block.Custom.Key)
				if markdown.ValidateCustomBlockKey(key) {
					custom := *block.Custom
					custom.Key = key
					block.Custom = &custom
					block.Table = nil
					block.Image = nil
					block.File = nil
					block.Text = ""
					block.Spans = nil
					block.Indent = 0
					block.Checked = false
					blocks = append(blocks, block)
				}
			}
			continue
		}
		block.Table = nil
		block.Image = nil
		block.File = nil
		block.Custom = nil
		block.Spans = normalizeSpans(block.Text, block.Spans)
		if (block.Type == BlockCode || block.Type == BlockQuote) && strings.Contains(block.Text, "\n") {
			// Code and quotes stay line-oriented so the editor can map each line's
			// gutter, indentation, and inline styles independently. Prose soft breaks
			// stay inside one block so Markdown source does not grow blank lines.
			blocks = append(blocks, splitNoteTextBlocks(block, usedIDs)...)
			continue
		}
		blocks = append(blocks, block)
	}
	if len(blocks) == 0 {
		return EmptyDocument()
	}
	document.Blocks = blocks
	return EnsureNoteImageEditGaps(document)
}

func isNoteAttachmentBlock(t BlockType) bool {
	return t == BlockImage || t == BlockFile || t == BlockCustom
}

// EnsureNoteImageEditGaps keeps an empty paragraph before, after, and between images/files so the caret can land there.
func EnsureNoteImageEditGaps(document Document) Document {
	if len(document.Blocks) == 0 {
		return document
	}
	blocks := make([]Block, 0, len(document.Blocks)+2)
	if isNoteAttachmentBlock(document.Blocks[0].Type) {
		blocks = append(blocks, Block{ID: uuid.NewString(), Type: BlockParagraph})
	}
	for index, block := range document.Blocks {
		if index > 0 && isNoteAttachmentBlock(document.Blocks[index-1].Type) && isNoteAttachmentBlock(block.Type) {
			blocks = append(blocks, Block{ID: uuid.NewString(), Type: BlockParagraph})
		}
		blocks = append(blocks, block)
	}
	if isNoteAttachmentBlock(blocks[len(blocks)-1].Type) {
		blocks = append(blocks, Block{ID: uuid.NewString(), Type: BlockParagraph})
	}
	document.Blocks = blocks
	return document
}

// splitNoteTextBlocks turns one block that contains newlines into one block per line
// so the editor's line-oriented model can remap inline styles. The first line keeps
// block.ID and subsequent lines get deterministic derived IDs so repeated normalization is stable.
func splitNoteTextBlocks(block Block, usedIDs map[string]struct{}) []Block {
	lines := strings.Split(strings.ReplaceAll(block.Text, "\r\n", "\n"), "\n")
	if len(lines) <= 1 {
		return []Block{block}
	}
	parts := make([]Block, 0, len(lines))
	offset := 0
	keepSpans := block.Type != BlockCode
	for index, line := range lines {
		part := block
		part.Text = line
		if keepSpans {
			part.Spans = normalizeSpans(line, spansIntersectingLine(block.Spans, offset, utf8.RuneCountInString(line)))
		} else {
			part.Spans = nil
		}
		if index > 0 {
			candidate := fmt.Sprintf("%s:line:%d", block.ID, index)
			if usedIDs != nil {
				suffix := 2
				for _, exists := usedIDs[candidate]; exists; _, exists = usedIDs[candidate] {
					candidate = fmt.Sprintf("%s:line:%d:%d", block.ID, index, suffix)
					suffix++
				}
				usedIDs[candidate] = struct{}{}
			}
			part.ID = candidate
		}
		parts = append(parts, part)
		offset += utf8.RuneCountInString(line) + 1
	}
	return parts
}

func spansIntersectingLine(spans []Span, start, length int) []Span {
	end := start + length
	intersected := make([]Span, 0, len(spans))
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

func noteListBlockType(blockType BlockType) bool {
	return blockType == BlockBullet || blockType == BlockOrdered || blockType == BlockTask
}

func validBlockType(blockType BlockType) bool {
	switch blockType {
	case BlockParagraph, BlockHeading1, BlockHeading2, BlockHeading3,
		BlockQuote, BlockCode, BlockBullet, BlockOrdered,
		BlockTask, BlockDivider, BlockTable, BlockImage, BlockFile, BlockCustom:
		return true
	default:
		return false
	}
}

// normalizeSpans clamps persisted rune ranges and removes spans with no visible style.
func normalizeSpans(value string, spans []Span) []Span {
	limit := utf8.RuneCountInString(value)
	normalized := make([]Span, 0, len(spans))
	for _, span := range spans {
		span.Start = max(0, min(limit, span.Start))
		span.End = max(span.Start, min(limit, span.End))
		span.Link = strings.TrimSpace(span.Link)
		if span.Start == span.End || (!span.Bold && !span.Italic && !span.Underline && !span.Strike && !span.Code && span.Link == "") {
			continue
		}
		normalized = append(normalized, span)
	}
	sort.SliceStable(normalized, func(i, j int) bool {
		if normalized[i].Start == normalized[j].Start {
			return normalized[i].End < normalized[j].End
		}
		return normalized[i].Start < normalized[j].Start
	})
	return normalized
}

// DocumentIsEmpty reports whether the user has not entered any note content.
func DocumentIsEmpty(document Document) bool {
	for _, block := range NormalizeDocument(document).Blocks {
		if block.Type == BlockDivider || block.IsStructural() || strings.TrimSpace(block.Text) != "" {
			return false
		}
	}
	return true
}

// DocumentCharacterCount counts user-visible characters, excluding markup and whitespace.
func DocumentCharacterCount(document Document) int {
	count := 0
	for _, block := range NormalizeDocument(document).Blocks {
		if block.Type == BlockImage {
			continue
		}
		if block.Type == BlockCustom {
			if block.Custom != nil {
				count += noteVisibleCharacterCount(block.Custom.FallbackText)
			}
			continue
		}
		if block.Table != nil {
			for _, row := range block.Table.Rows {
				for _, cell := range row {
					count += noteVisibleCharacterCount(cell.Text)
				}
			}
			continue
		}
		count += noteVisibleCharacterCount(block.Text)
	}
	return count
}

// noteVisibleCharacterCount skips whitespace so CJK 字数 and Latin letters stay comparable.
func noteVisibleCharacterCount(value string) int {
	count := 0
	for _, current := range value {
		if !unicode.IsSpace(current) {
			count++
		}
	}
	return count
}

// ToPlainText exports the note without inline formatting.
func ToPlainText(document Document) string {
	lines := make([]string, 0, len(document.Blocks))
	ordered := 1
	for _, block := range NormalizeDocument(document).Blocks {
		prefix := ""
		switch block.Type {
		case BlockBullet:
			prefix = "• "
		case BlockOrdered:
			prefix = fmt.Sprintf("%d. ", ordered)
			ordered++
		case BlockTask:
			if block.Checked {
				prefix = "☑ "
			} else {
				prefix = "☐ "
			}
		case BlockQuote:
			prefix = "> "
		case BlockDivider:
			lines = append(lines, "────────")
			continue
		case BlockTable:
			if block.Table != nil {
				lines = append(lines, tableToPlainText(*block.Table))
			}
			continue
		case BlockImage:
			if name := noteImagePlainLabel(block.Image); name != "" {
				lines = append(lines, name)
			}
			continue
		case BlockFile:
			if name := noteFilePlainLabel(block.File); name != "" {
				lines = append(lines, name)
			}
			continue
		case BlockCustom:
			if block.Custom != nil && strings.TrimSpace(block.Custom.FallbackText) != "" {
				lines = append(lines, block.Custom.FallbackText)
			}
			continue
		default:
			ordered = 1
		}
		if noteListBlockType(block.Type) {
			prefix = strings.Repeat("    ", block.Indent) + prefix
		}
		if prefix == "" && strings.TrimSpace(block.Text) == "" {
			continue
		}
		lines = append(lines, prefix+block.Text)
	}
	return strings.Join(lines, "\n")
}

// MarkdownCaretBlock is one document block's rune range inside ToMarkdown output.
type MarkdownCaretBlock struct {
	Index     int
	Start     int
	TextStart int
	End       int
}

// MarkdownCaretMap is ToMarkdown output plus per-block caret ranges.
type MarkdownCaretMap struct {
	Markdown string
	Blocks   []MarkdownCaretBlock
}

// ToMarkdown exports every Notes block and supported inline style.
func ToMarkdown(document Document) string {
	return MapMarkdown(document).Markdown
}

// MapMarkdown exports Markdown and records where each block sits so view toggles can keep the caret.
func MapMarkdown(document Document) MarkdownCaretMap {
	document = NormalizeDocument(document)
	lines := make([]string, 0, len(document.Blocks)*2)
	spans := make([]MarkdownCaretBlock, 0, len(document.Blocks))
	lineStarts := make([]int, 0, len(document.Blocks)*2)
	ordered := [MaximumIndent + 1]int{1, 1, 1}
	var previous BlockType
	for index := 0; index < len(document.Blocks); index++ {
		block := document.Blocks[index]
		indent := max(0, min(MaximumIndent, block.Indent))
		value := markdownInline(block.Text, block.Spans, nil)
		prefix := 0
		codeIndexes := []int{index}
		switch block.Type {
		case BlockHeading1:
			value = "# " + value
			prefix = 2
		case BlockHeading2:
			value = "## " + value
			prefix = 3
		case BlockHeading3:
			value = "### " + value
			prefix = 4
		case BlockQuote:
			value = "> " + prefixMarkdownQuoteLines(value, block.Text, nil)
			prefix = 2
		case BlockCode:
			codeLines := []string{block.Text}
			for index+1 < len(document.Blocks) && document.Blocks[index+1].Type == BlockCode {
				index++
				codeIndexes = append(codeIndexes, index)
				codeLines = append(codeLines, document.Blocks[index].Text)
			}
			value = "```\n" + strings.Join(codeLines, "\n") + "\n```"
			prefix = 4
		case BlockBullet:
			value = "- " + value
			prefix = 2
		case BlockOrdered:
			marker := fmt.Sprintf("%d. ", ordered[indent])
			value = marker + value
			prefix = utf8.RuneCountInString(marker)
			ordered[indent]++
			for level := indent + 1; level < len(ordered); level++ {
				ordered[level] = 1
			}
		case BlockTask:
			marker := "[ ]"
			if block.Checked {
				marker = "[x]"
			}
			value = "- " + marker + " " + value
			prefix = 6
		case BlockDivider:
			value = "---"
		case BlockTable:
			if block.Table != nil {
				value = tableToMarkdown(*block.Table)
			}
		case BlockImage:
			value = noteImageMarkdown(block.Image)
		case BlockFile:
			value = noteFileMarkdown(block.File)
		case BlockCustom:
			if block.Custom != nil {
				value = markdown.FormatCustomBlockFence(block.Custom.Key, block.Custom.FallbackText)
			}
		default:
			ordered = [MaximumIndent + 1]int{1, 1, 1}
			escaped, inserted := escapeMarkdownBlockStart(value, block.Text, nil)
			value = escaped
			prefix = inserted
		}
		if noteBlankParagraph(block) {
			ordered = [MaximumIndent + 1]int{1, 1, 1}
			if index > 0 && !noteBlankParagraph(document.Blocks[index-1]) {
				next := index + 1
				for next < len(document.Blocks) && noteBlankParagraph(document.Blocks[next]) {
					next++
				}
				if next < len(document.Blocks) && (!noteMarkdownProse(document.Blocks[index-1].Type) || !noteMarkdownProse(document.Blocks[next].Type)) {
					// The parser consumes one separator around non-prose blocks; preserve explicit empty blocks after it.
					lineStarts = append(lineStarts, markdownJoinOffset(lines))
					lines = append(lines, "")
				}
			}
			lineStarts = append(lineStarts, markdownJoinOffset(lines))
			lines = append(lines, "")
			start := lineStarts[len(lineStarts)-1]
			spans = append(spans, MarkdownCaretBlock{Index: index, Start: start, TextStart: start, End: start})
			previous = block.Type
			continue
		}
		if noteListBlockType(block.Type) {
			pad := strings.Repeat("    ", indent)
			value = pad + value
			prefix += utf8.RuneCountInString(pad)
		}
		if len(lines) > 0 && !keepTightMarkdown(previous, block.Type) && lines[len(lines)-1] != "" {
			lineStarts = append(lineStarts, markdownJoinOffset(lines))
			lines = append(lines, "")
		}
		start := markdownJoinOffset(lines)
		lineStarts = append(lineStarts, start)
		lines = append(lines, value)
		if block.Type == BlockCode && len(codeIndexes) > 0 {
			spans = append(spans, markdownCodeCaretBlocks(codeIndexes, start, value)...)
		} else {
			end := start + utf8.RuneCountInString(value)
			spans = append(spans, MarkdownCaretBlock{Index: index, Start: start, TextStart: start + prefix, End: end})
		}
		previous = block.Type
	}
	return MarkdownCaretMap{Markdown: strings.Join(lines, "\n"), Blocks: spans}
}

func markdownJoinOffset(lines []string) int {
	if len(lines) == 0 {
		return 0
	}
	offset := 0
	for _, line := range lines {
		offset += utf8.RuneCountInString(line) + 1
	}
	return offset
}

// markdownCodeCaretBlocks maps each fenced code line onto its source code block.
func markdownCodeCaretBlocks(indexes []int, start int, value string) []MarkdownCaretBlock {
	// value is ```\nline\nline\n```
	offset := start + 4
	spans := make([]MarkdownCaretBlock, 0, len(indexes))
	lines := strings.Split(value, "\n")
	lineIndex := 0
	for _, line := range lines[1:] {
		if lineIndex >= len(indexes) {
			break
		}
		if line == "```" {
			break
		}
		end := offset + utf8.RuneCountInString(line)
		blockStart := offset
		if lineIndex == 0 {
			blockStart = start
		}
		spans = append(spans, MarkdownCaretBlock{Index: indexes[lineIndex], Start: blockStart, TextStart: offset, End: end})
		offset = end + 1
		lineIndex++
	}
	if len(spans) > 0 {
		spans[len(spans)-1].End = start + utf8.RuneCountInString(value)
	}
	return spans
}

// escapeMarkdownBlockStart escapes the character that would make a paragraph line read back
// as a heading, quote, list or table. It returns the line and how many characters were
// inserted before the text starts.
func escapeMarkdownBlockStart(value, text string, carets []int) (string, int) {
	line, plain := []rune(value), []rune(text)
	if len(line) == 0 || len(plain) == 0 || line[0] != plain[0] {
		return value, 0
	}
	switch line[0] {
	case '#', '>', '|':
		return "\\" + value, 1
	case '-', '+':
		if len(line) == 1 || line[1] == ' ' || line[1] == '\t' || line[1] == line[0] {
			return "\\" + value, 1
		}
		return value, 0
	}
	if line[0] < '0' || line[0] > '9' {
		return value, 0
	}
	index := 0
	for index < len(line) && line[index] >= '0' && line[index] <= '9' {
		index++
	}
	if index >= len(line) || (line[index] != '.' && line[index] != ')') {
		return value, 0
	}
	if index+1 < len(line) && line[index+1] != ' ' && line[index+1] != '\t' {
		return value, 0
	}
	// The escape is inside the text, so only carets past the delimiter move.
	for i, offset := range carets {
		if offset > index {
			carets[i]++
		}
	}
	return string(line[:index]) + "\\" + string(line[index:]), 0
}

// keepTightMarkdown leaves adjacent list items and quote lines without a blank line between them.
func keepTightMarkdown(previous, next BlockType) bool {
	return (noteListBlockType(previous) && noteListBlockType(next)) || (previous == BlockQuote && next == BlockQuote)
}

func noteMarkdownProse(blockType BlockType) bool {
	return blockType == BlockParagraph || blockType == BlockQuote
}

func noteBlankParagraph(block Block) bool {
	return block.Type == BlockParagraph && strings.TrimSpace(block.Text) == "" && !block.IsStructural()
}

type inlineStyle struct {
	bold, italic, underline, strike, code bool
	link                                  string
}

// markdownInline optionally records rune offsets while emitting the same escapes used on disk.
func markdownInline(value string, spans []Span, carets []int) string {
	index, offset := 0, 0
	return encodeInline(value, spans, func(text string, style inlineStyle) string {
		prefix, suffix := markdownRunMarkers(text, style)
		var out strings.Builder
		out.WriteString(prefix)
		offset += utf8.RuneCountInString(prefix)
		for _, r := range text {
			if carets != nil {
				carets[index] = offset
			}
			if !style.code && strings.ContainsRune("\\`*_~[]", r) {
				out.WriteByte('\\')
				offset++
			}
			out.WriteRune(r)
			offset++
			index++
		}
		out.WriteString(suffix)
		offset += utf8.RuneCountInString(suffix)
		if carets != nil {
			carets[index] = offset
		}
		return out.String()
	})
}

// markdownRunMarkers keeps generated formatting separate from literal text.
func markdownRunMarkers(text string, style inlineStyle) (string, string) {
	prefix, suffix := "", ""
	if style.code {
		// Code spans have no backslash escapes. Use a longer delimiter than any run in the code.
		longest, run := 0, 0
		for _, r := range text {
			if r == '`' {
				run++
				longest = max(longest, run)
			} else {
				run = 0
			}
		}
		prefix = strings.Repeat("`", longest+1)
		suffix = prefix
		// The parser trims one space on each side unless the entire span is blank.
		padded := strings.HasPrefix(text, " ") && strings.HasSuffix(text, " ") && strings.Trim(text, " ") != ""
		if padded || strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
			prefix += " "
			suffix = " " + suffix
		}
	}
	if style.bold {
		prefix, suffix = "**"+prefix, suffix+"**"
	}
	if style.italic {
		prefix, suffix = "*"+prefix, suffix+"*"
	}
	if style.underline {
		prefix, suffix = "<u>"+prefix, suffix+"</u>"
	}
	if style.strike {
		prefix, suffix = "~~"+prefix, suffix+"~~"
	}
	if style.link != "" {
		destination := markdownDestination(style.link)
		prefix, suffix = "["+prefix, suffix+"]("+destination+")"
	}
	return prefix, suffix
}

var markdownDestinationEscaper = strings.NewReplacer("\\", "\\\\", "<", "\\<", ">", "\\>")
var markdownDestinationUnescaper = strings.NewReplacer("\\\\", "\\", "\\<", "<", "\\>", ">")

// Angle destinations keep literal parentheses and spaces out of Markdown link syntax.
func markdownDestination(value string) string {
	if filepath.IsAbs(value) {
		value = filepath.ToSlash(value)
	} else if !strings.ContainsAny(value, "()<>\\ \t") {
		return value
	}
	return "<" + markdownDestinationEscaper.Replace(value) + ">"
}

// Goldmark leaves escapes in destinations. Only undo the writer's escapes for
// non-local links so existing relative paths such as docs\_draft keep their separator.
func readMarkdownDestination(raw []byte) string {
	value := string(raw)
	if filepath.IsAbs(value) {
		return filepath.FromSlash(string(goldmarkutil.UnescapePunctuations(raw)))
	}
	return markdownDestinationUnescaper.Replace(value)
}

// MarkdownTextOffset maps a caret inside one block's Markdown (after the marker) onto document.Text.
func MarkdownTextOffset(block Block, markdownOff int) int {
	textLen := utf8.RuneCountInString(block.Text)
	if textLen == 0 || markdownOff <= 0 || block.IsStructural() || block.Type == BlockCode || block.Type == BlockDivider {
		return min(textLen, max(0, markdownOff))
	}
	table := mapInlineCarets(block)
	for index := 0; index < len(table)-1; index++ {
		if markdownOff >= table[index+1] {
			continue
		}
		if markdownOff > table[index] {
			return index + 1
		}
		return index
	}
	return len(table) - 1
}

// MarkdownSourceOffset maps a document.Text caret onto the block's Markdown after the marker.
func MarkdownSourceOffset(block Block, textOff int) int {
	textLen := utf8.RuneCountInString(block.Text)
	textOff = min(textLen, max(0, textOff))
	if textLen == 0 || block.IsStructural() || block.Type == BlockCode || block.Type == BlockDivider {
		return textOff
	}
	table := mapInlineCarets(block)
	return table[textOff]
}

// prefixMarkdownQuoteLines prefixes continuation lines inside a BlockQuote with "> "
// and, when carets is non-nil, shifts subsequent rune offsets by the inserted marker width.
func prefixMarkdownQuoteLines(value, rawText string, carets []int) string {
	if !strings.Contains(value, "\n") {
		return value
	}
	if carets != nil {
		shift := 0
		runeIndex := 0
		for _, r := range rawText {
			if runeIndex < len(carets) {
				carets[runeIndex] += shift
			}
			if r == '\n' {
				shift += 2
			}
			runeIndex++
		}
		if runeIndex < len(carets) {
			carets[runeIndex] += shift
		}
	}
	return strings.ReplaceAll(value, "\n", "\n> ")
}

// mapInlineCarets records the Markdown rune offset of each document.Text caret.
func mapInlineCarets(block Block) []int {
	table := make([]int, utf8.RuneCountInString(block.Text)+1)
	value := markdownInline(block.Text, block.Spans, table)
	if block.Type == BlockParagraph {
		escapeMarkdownBlockStart(value, block.Text, table)
	} else if block.Type == BlockQuote {
		prefixMarkdownQuoteLines(value, block.Text, table)
	}
	return table
}

// ToHTML exports semantic HTML with all user content escaped.
func ToHTML(document Document) string {
	var output strings.Builder
	output.WriteString("<!doctype html><meta charset=\"utf-8\"><article>\n")
	orderedOpen := false
	bulletOpen := false
	closeLists := func() {
		if orderedOpen {
			output.WriteString("</ol>\n")
			orderedOpen = false
		}
		if bulletOpen {
			output.WriteString("</ul>\n")
			bulletOpen = false
		}
	}
	for _, block := range NormalizeDocument(document).Blocks {
		value := htmlInline(block.Text, block.Spans)
		switch block.Type {
		case BlockOrdered:
			if !orderedOpen {
				closeLists()
				output.WriteString("<ol>\n")
				orderedOpen = true
			}
			output.WriteString("<li>" + value + "</li>\n")
		case BlockBullet, BlockTask:
			if !bulletOpen {
				closeLists()
				output.WriteString("<ul>\n")
				bulletOpen = true
			}
			if block.Type == BlockTask {
				output.WriteString(fmt.Sprintf("<li data-task=\"true\" data-checked=\"%t\">%s</li>\n", block.Checked, value))
			} else {
				output.WriteString("<li>" + value + "</li>\n")
			}
		default:
			closeLists()
			switch block.Type {
			case BlockHeading1:
				output.WriteString("<h1>" + value + "</h1>\n")
			case BlockHeading2:
				output.WriteString("<h2>" + value + "</h2>\n")
			case BlockHeading3:
				output.WriteString("<h3>" + value + "</h3>\n")
			case BlockQuote:
				output.WriteString("<blockquote>" + value + "</blockquote>\n")
			case BlockCode:
				output.WriteString("<pre><code>" + html.EscapeString(block.Text) + "</code></pre>\n")
			case BlockDivider:
				output.WriteString("<hr>\n")
			case BlockTable:
				if block.Table != nil {
					output.WriteString(tableToHTML(*block.Table))
				}
			case BlockImage:
				output.WriteString(noteImageHTML(block.Image))
			case BlockFile:
				output.WriteString(noteFileHTML(block.File))
			case BlockCustom:
				if block.Custom != nil {
					output.WriteString(`<div data-wox-block="` + html.EscapeString(block.Custom.Key) + `">` + html.EscapeString(block.Custom.FallbackText) + "</div>\n")
				}
			default:
				output.WriteString("<p>" + value + "</p>\n")
			}
		}
	}
	closeLists()
	output.WriteString("</article>\n")
	return output.String()
}

// htmlInline escapes user text before wrapping supported semantic inline tags.
func htmlInline(value string, spans []Span) string {
	return encodeInline(value, spans, func(text string, style inlineStyle) string {
		text = html.EscapeString(text)
		if style.code {
			text = "<code>" + text + "</code>"
		}
		if style.bold {
			text = "<strong>" + text + "</strong>"
		}
		if style.italic {
			text = "<em>" + text + "</em>"
		}
		if style.underline {
			text = "<u>" + text + "</u>"
		}
		if style.strike {
			text = "<s>" + text + "</s>"
		}
		if style.link != "" {
			if link := safeNoteLink(style.link); link != "" {
				text = "<a href=\"" + html.EscapeString(link) + "\">" + text + "</a>"
			}
		}
		return text
	})
}

// safeNoteLink allows only schemes that are safe to place in an exported href.
func safeNoteLink(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return ""
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "mailto":
		return parsed.String()
	default:
		return ""
	}
}

// encodeInline splits overlapping spans into contiguous runs for the selected codec.
func encodeInline(value string, spans []Span, encode func(string, inlineStyle) string) string {
	runes := []rune(value)
	spans = normalizeSpans(value, spans)
	var output strings.Builder
	for start := 0; start < len(runes); {
		style := styleAt(start, spans)
		end := start + 1
		for end < len(runes) && styleAt(end, spans) == style {
			end++
		}
		output.WriteString(encode(string(runes[start:end]), style))
		start = end
	}
	return output.String()
}

func styleAt(offset int, spans []Span) inlineStyle {
	style := inlineStyle{}
	for _, span := range spans {
		if span.Start > offset || span.End <= offset {
			continue
		}
		style.bold = style.bold || span.Bold
		style.italic = style.italic || span.Italic
		style.underline = style.underline || span.Underline
		style.strike = style.strike || span.Strike
		style.code = style.code || span.Code
		if span.Link != "" {
			style.link = span.Link
		}
	}
	return style
}

// ParseOptions configures optional extensions when parsing Markdown into a Document.
type ParseOptions struct {
	EnableCustomBlocks bool
}

// ParseMarkdown converts GFM input into the Notes block model.
func ParseMarkdown(value string) Document {
	return ParseMarkdownWithOptions(value, ParseOptions{})
}

// ParseMarkdownWithOptions converts GFM input with optional custom block slot parsing.
func ParseMarkdownWithOptions(value string, opts ParseOptions) Document {
	source := []byte(value)
	root := noteMarkdownParser.Parse(text.NewReader(source))
	document := Document{Version: Version, Blocks: markdownSiblingBlocks(root, source, opts)}
	return NormalizeDocument(document)
}

// markdownBlocks maps one Goldmark block node into the line-oriented Notes model.
func markdownBlocks(node ast.Node, source []byte, opts ParseOptions) []Block {
	block := Block{ID: uuid.NewString(), Type: BlockParagraph}
	switch value := node.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		if parts := markdownInlineBlocks(node, source); len(parts) > 0 {
			return parts
		}
		block.Text, block.Spans = markdownInlineContent(node, source)
	case *ast.Heading:
		block.Text, block.Spans = markdownInlineContent(node, source)
		switch value.Level {
		case 1:
			block.Type = BlockHeading1
		case 2:
			block.Type = BlockHeading2
		default:
			block.Type = BlockHeading3
		}
	case *ast.CodeBlock:
		block.Type, block.Text = BlockCode, string(value.Text(source))
	case *ast.FencedCodeBlock:
		if opts.EnableCustomBlocks {
			if key, fallback, ok := markdown.ExtractCustomBlock(value, source); ok {
				return []Block{{ID: uuid.NewString(), Type: BlockCustom, Custom: &CustomBlock{Key: key, FallbackText: fallback}}}
			}
		}
		block.Type, block.Text = BlockCode, strings.TrimSuffix(string(value.Text(source)), "\n")
	case *ast.Blockquote:
		blocks := markdownChildBlocks(value, source, opts)
		ordered := [MaximumIndent + 1]int{1, 1, 1}
		for index := range blocks {
			if noteBlankParagraph(blocks[index]) {
				// Preserve empty lines inside one blockquote so "> a\n>\n> b" stays continuous.
				ordered = [MaximumIndent + 1]int{1, 1, 1}
				blocks[index].Type = BlockQuote
				continue
			}
			switch blocks[index].Type {
			case BlockBullet, BlockOrdered, BlockTask:
				indent := max(0, min(MaximumIndent, blocks[index].Indent))
				var marker string
				switch blocks[index].Type {
				case BlockBullet:
					marker = "- "
				case BlockOrdered:
					marker = fmt.Sprintf("%d. ", ordered[indent])
					ordered[indent]++
					for level := indent + 1; level < len(ordered); level++ {
						ordered[level] = 1
					}
				case BlockTask:
					if blocks[index].Checked {
						marker = "- [x] "
					} else {
						marker = "- [ ] "
					}
				}
				prefix := strings.Repeat("    ", indent) + marker
				shift := utf8.RuneCountInString(prefix)
				blocks[index].Text = prefix + blocks[index].Text
				for spanIndex := range blocks[index].Spans {
					blocks[index].Spans[spanIndex].Start += shift
					blocks[index].Spans[spanIndex].End += shift
				}
				blocks[index].Indent = 0
				blocks[index].Checked = false
			default:
				ordered = [MaximumIndent + 1]int{1, 1, 1}
			}
			blocks[index].Type = BlockQuote
		}
		return blocks
	case *ast.List:
		return markdownListBlocks(value, source, opts)
	case *ast.ThematicBreak:
		block.Type = BlockDivider
	case *extast.Table:
		block.Type = BlockTable
		block.Table = markdownTable(value, source)
		block.Text = tableToMarkdown(*block.Table)
	default:
		if node.Type() == ast.TypeBlock {
			return markdownChildBlocks(node, source, opts)
		}
		return nil
	}
	return []Block{block}
}

func markdownChildBlocks(parent ast.Node, source []byte, opts ParseOptions) []Block {
	return markdownSiblingBlocks(parent, source, opts)
}

// markdownSiblingBlocks flattens sibling Goldmark nodes and keeps source blank
// lines as empty paragraphs. Goldmark treats those lines as separators only,
// but the Notes editor is line-oriented and needs a block to render the gap.
func markdownSiblingBlocks(parent ast.Node, source []byte, opts ParseOptions) []Block {
	var blocks []Block
	var previous ast.Node
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		if previous != nil {
			blocks = append(blocks, emptyParagraphsBetween(previous, node, source)...)
		}
		blocks = append(blocks, markdownBlocks(node, source, opts)...)
		previous = node
	}
	return blocks
}

// emptyParagraphsBetween creates one empty paragraph for each blank source line
// between two Goldmark siblings so paste and Markdown preview keep the gap.
func emptyParagraphsBetween(prev, next ast.Node, source []byte) []Block {
	count := blankParagraphsToInsert(prev, next, blankLinesBetweenNodes(prev, next, source))
	if count == 0 {
		return nil
	}
	blocks := make([]Block, count)
	for index := range blocks {
		blocks[index] = Block{ID: uuid.NewString(), Type: BlockParagraph}
	}
	return blocks
}

// blankParagraphsToInsert keeps every blank line between prose blocks and only
// the extra blanks around headings, lists, and tables. ToMarkdown already emits
// one GFM separator there; turning that into an empty paragraph would add a
// visual gap after a Markdown view round-trip.
func blankParagraphsToInsert(prev, next ast.Node, blankLines int) int {
	if blankLines <= 0 {
		return 0
	}
	if markdownNodeProse(prev) && markdownNodeProse(next) {
		return blankLines
	}
	return blankLines - 1
}

func markdownNodeProse(node ast.Node) bool {
	switch node.(type) {
	case *ast.Paragraph, *ast.TextBlock, *ast.Blockquote:
		return true
	default:
		return false
	}
}

// blankLinesBetweenNodes counts visual blank lines in the source between two nodes.
func blankLinesBetweenNodes(prev, next ast.Node, source []byte) int {
	_, prevEnd, okPrev := markdownNodeSourceSpan(prev)
	nextStart, _, okNext := markdownNodeSourceSpan(next)
	if !okPrev || !okNext {
		if next.HasBlankPreviousLines() {
			return 1
		}
		return 0
	}
	prevEnd = extendToLineEnd(prevEnd, source)
	nextStart = extendToLineStart(nextStart, source)
	if nextStart <= prevEnd {
		if next.HasBlankPreviousLines() {
			return 1
		}
		return 0
	}
	return blankLinesInSourceGap(source[prevEnd:nextStart])
}

// markdownNodeSourceSpan returns the first and last source offsets owned by a node.
func markdownNodeSourceSpan(node ast.Node) (start, end int, ok bool) {
	start, end = -1, -1
	var visit func(ast.Node)
	visit = func(current ast.Node) {
		if current.Type() == ast.TypeBlock || current.Type() == ast.TypeDocument {
			if lines := current.Lines(); lines != nil {
				for index := 0; index < lines.Len(); index++ {
					segment := lines.At(index)
					if start < 0 || segment.Start < start {
						start = segment.Start
					}
					if segment.Stop > end {
						end = segment.Stop
					}
				}
			}
		}
		if text, isText := current.(*ast.Text); isText {
			if start < 0 || text.Segment.Start < start {
				start = text.Segment.Start
			}
			if text.Segment.Stop > end {
				end = text.Segment.Stop
			}
		}
		for child := current.FirstChild(); child != nil; child = child.NextSibling() {
			visit(child)
		}
	}
	visit(node)
	return start, end, start >= 0
}

func extendToLineStart(offset int, source []byte) int {
	for offset > 0 && source[offset-1] != '\n' {
		offset--
	}
	return offset
}

func extendToLineEnd(offset int, source []byte) int {
	for offset < len(source) && source[offset] != '\n' {
		offset++
	}
	return offset
}

// blankLinesInSourceGap counts empty lines inside the exclusive source gap
// between two block line ranges. The first and last split parts are the
// previous line ending and the next line start, not visible blank lines.
func blankLinesInSourceGap(gap []byte) int {
	lines := strings.Split(strings.ReplaceAll(string(gap), "\r\n", "\n"), "\n")
	if len(lines) < 3 {
		return 0
	}
	count := 0
	for _, line := range lines[1 : len(lines)-1] {
		// Inside a blockquote, a line containing only quote markers and whitespace is a blank line.
		if strings.Trim(line, " \t>") == "" {
			count++
		}
	}
	return count
}

// markdownListBlocks flattens list items while preserving ordered and task semantics.
func markdownListBlocks(list *ast.List, source []byte, opts ParseOptions) []Block {
	return markdownListBlocksAtIndent(list, source, 0, opts)
}

func markdownListBlocksAtIndent(list *ast.List, source []byte, indent int, opts ParseOptions) []Block {
	blocks := make([]Block, 0, list.ChildCount())
	for itemNode := list.FirstChild(); itemNode != nil; itemNode = itemNode.NextSibling() {
		item, ok := itemNode.(*ast.ListItem)
		if !ok {
			continue
		}
		for childNode := item.FirstChild(); childNode != nil; childNode = childNode.NextSibling() {
			if nested, ok := childNode.(*ast.List); ok {
				blocks = append(blocks, markdownListBlocksAtIndent(nested, source, min(MaximumIndent, indent+1), opts)...)
				continue
			}
			for _, child := range markdownBlocks(childNode, source, opts) {
				child.Type = BlockBullet
				child.Indent = indent
				if list.IsOrdered() {
					child.Type = BlockOrdered
				}
				if task, checked := markdownTask(child.Text); task {
					child.Type, child.Checked = BlockTask, checked
					child.Text = strings.TrimSpace(child.Text[3:])
					child.Spans = nil
				}
				blocks = append(blocks, child)
			}
		}
	}
	return blocks
}

func markdownTask(value string) (bool, bool) {
	value = strings.TrimSpace(value)
	if len(value) < 3 || value[0] != '[' || value[2] != ']' {
		return false, false
	}
	return value[1] == ' ' || value[1] == 'x' || value[1] == 'X', value[1] == 'x' || value[1] == 'X'
}

// Raw underline tags are siblings, unlike Markdown's nested style nodes.
// Their depth belongs to the paragraph and survives text flushes around images.
type markdownInlineReader struct {
	output         strings.Builder
	spans          []Span
	underlineDepth int
}

// markdownInlineContent collects plain text and rune-based styles from inline AST nodes.
func markdownInlineContent(parent ast.Node, source []byte) (string, []Span) {
	var reader markdownInlineReader
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		reader.appendNode(child, source, inlineStyle{})
	}
	value := reader.output.String()
	return value, normalizeSpans(value, reader.spans)
}

// markdownInlineBlocks splits a paragraph that contains pictures into text and image blocks.
func markdownInlineBlocks(parent ast.Node, source []byte) []Block {
	if image, ok := standaloneMarkdownImage(parent, source); ok {
		return []Block{{ID: uuid.NewString(), Type: BlockImage, Image: &image}}
	}
	if file, ok := standaloneMarkdownFile(parent, source); ok {
		return []Block{{ID: uuid.NewString(), Type: BlockFile, File: &file}}
	}
	type part struct {
		image *Image
		text  string
		spans []Span
	}
	var parts []part
	var reader markdownInlineReader
	flushText := func() {
		value := strings.TrimSuffix(reader.output.String(), "\n")
		if value != "" {
			parts = append(parts, part{text: value, spans: normalizeSpans(value, reader.spans)})
		}
		reader.output.Reset()
		reader.spans = nil
	}
	sawImage := false
	skipLeadingBreak := false
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		if imageNode, ok := child.(*ast.Image); ok {
			if image, ok := noteImageFromAST(imageNode, source); ok {
				sawImage = true
				flushText()
				copied := image
				parts = append(parts, part{image: &copied})
				skipLeadingBreak = true
				continue
			}
		}
		if skipLeadingBreak {
			if text, ok := child.(*ast.Text); ok && strings.TrimSpace(string(text.Segment.Value(source))) == "" {
				continue
			}
			skipLeadingBreak = false
		}
		reader.appendNode(child, source, inlineStyle{})
	}
	if !sawImage {
		return nil
	}
	flushText()
	blocks := make([]Block, 0, len(parts))
	for _, part := range parts {
		if part.image != nil {
			blocks = append(blocks, Block{ID: uuid.NewString(), Type: BlockImage, Image: part.image})
			continue
		}
		blocks = append(blocks, Block{ID: uuid.NewString(), Type: BlockParagraph, Text: part.text, Spans: part.spans})
	}
	return blocks
}

// appendNode scopes Markdown styles to their subtree while tracking HTML tags in source order.
func (r *markdownInlineReader) appendNode(node ast.Node, source []byte, current inlineStyle) {
	switch value := node.(type) {
	case *ast.RawHTML:
		switch strings.ToLower(strings.TrimSpace(string(value.Segments.Value(source)))) {
		case "<u>":
			r.underlineDepth++
		case "</u>":
			r.underlineDepth = max(0, r.underlineDepth-1)
		}
		return
	case *ast.Text:
		content := value.Segment.Value(source)
		if !current.code {
			content = goldmarkutil.UnescapePunctuations(content)
		}
		r.appendText(string(content), current)
		if value.HardLineBreak() || value.SoftLineBreak() {
			r.output.WriteRune('\n')
		}
		return
	case *ast.String:
		r.appendText(string(value.Value), current)
		return
	case *ast.Emphasis:
		if value.Level >= 2 {
			current.bold = true
		} else {
			current.italic = true
		}
	case *ast.CodeSpan:
		current.code = true
	case *ast.Link:
		current.link = readMarkdownDestination(value.Destination)
	case *ast.Image:
		// Pictures that are not promoted to image blocks keep their destination as a link.
		current.link = strings.TrimSpace(readMarkdownDestination(value.Destination))
		alt, _ := markdownInlineContent(value, source)
		if strings.TrimSpace(alt) == "" {
			alt = current.link
		}
		r.appendText(alt, current)
		return
	case *ast.AutoLink:
		// GFM bare URLs are AutoLink nodes. They do not expose a child Text
		// segment, so skipping this case drops the pasted URL entirely.
		current.link = string(value.URL(source))
		r.appendText(string(value.Label(source)), current)
		return
	case *extast.Strikethrough:
		current.strike = true
	case *extast.TaskCheckBox:
		if value.IsChecked {
			r.output.WriteString("[x] ")
		} else {
			r.output.WriteString("[ ] ")
		}
		return
	}
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		r.appendNode(child, source, current)
	}
}

// appendText records styles relative to the current text block.
func (r *markdownInlineReader) appendText(value string, style inlineStyle) {
	style.underline = r.underlineDepth > 0
	start := utf8.RuneCountInString(r.output.String())
	r.output.WriteString(value)
	end := start + utf8.RuneCountInString(value)
	if start == end || style == (inlineStyle{}) {
		return
	}
	r.spans = append(r.spans, Span{
		Start: start, End: end, Bold: style.bold, Italic: style.italic, Underline: style.underline,
		Strike: style.strike, Code: style.code, Link: style.link,
	})
}

// EmptyNoteTable creates the default 3x2 editable table (one header row and one body row).
func EmptyNoteTable() Table {
	row := func() []TableCell {
		return []TableCell{{}, {}, {}}
	}
	return Table{HeaderRows: 1, Rows: [][]TableCell{row(), row()}}
}

// ParseClipboard turns pasted Markdown, HTML, or TSV into a Notes document.
func ParseClipboard(value string) Document {
	if looksLikeHTML(value) {
		return ParseHTML(value)
	}
	if looksLikeTSV(value) {
		return NormalizeDocument(Document{Version: Version, Blocks: []Block{{
			ID: uuid.NewString(), Type: BlockTable, Table: tableFromTSV(value),
		}}})
	}
	return ParseMarkdown(value)
}

// ParseHTML converts Notes export HTML and pasted table markup into the block model.
func ParseHTML(value string) Document {
	document, err := xhtml.Parse(strings.NewReader(value))
	if err != nil {
		return ParseMarkdown(value)
	}
	roots := findHTMLElementsByTag(document, "article")
	if len(roots) == 0 {
		roots = []*xhtml.Node{document}
	}
	parsed := Document{Version: Version}
	for _, root := range roots {
		for child := root.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == xhtml.ElementNode {
				parsed.Blocks = append(parsed.Blocks, htmlBlocks(child)...)
			}
		}
	}
	if len(parsed.Blocks) == 0 {
		if tables := findHTMLElementsByTag(document, "table"); len(tables) > 0 {
			if table := htmlTable(tables[0]); table != nil {
				parsed.Blocks = append(parsed.Blocks, Block{ID: uuid.NewString(), Type: BlockTable, Table: table})
			}
		}
	}
	return NormalizeDocument(parsed)
}

func htmlBlocks(node *xhtml.Node) []Block {
	block := Block{ID: uuid.NewString(), Type: BlockParagraph}
	tag := strings.ToLower(node.Data)
	switch tag {
	case "h1":
		block.Type = BlockHeading1
		block.Text, block.Spans = htmlSelectionText(node)
	case "h2":
		block.Type = BlockHeading2
		block.Text, block.Spans = htmlSelectionText(node)
	case "h3", "h4", "h5", "h6":
		block.Type = BlockHeading3
		block.Text, block.Spans = htmlSelectionText(node)
	case "p":
		if image := standaloneHTMLImage(node); image != nil {
			block.Type = BlockImage
			block.Image = image
			break
		}
		if file := standaloneHTMLFile(node); file != nil {
			block.Type = BlockFile
			block.File = file
			break
		}
		block.Text, block.Spans = htmlSelectionText(node)
	case "a":
		if file := standaloneHTMLFile(node); file != nil {
			block.Type = BlockFile
			block.File = file
			break
		}
		block.Text, block.Spans = htmlSelectionText(node)
	case "img":
		if image := standaloneHTMLImage(node); image != nil {
			block.Type = BlockImage
			block.Image = image
			break
		}
		return nil
	case "blockquote":
		block.Type = BlockQuote
		block.Text, block.Spans = htmlSelectionText(node)
	case "pre":
		block.Type, block.Text = BlockCode, htmlTextExcluding(node)
	case "hr":
		block.Type = BlockDivider
	case "ul", "ol":
		return htmlListBlocks(node, tag == "ol", 0)
	case "table":
		if table := htmlTable(node); table != nil {
			block.Type, block.Table = BlockTable, table
			break
		}
		return nil
	default:
		var blocks []Block
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == xhtml.ElementNode {
				blocks = append(blocks, htmlBlocks(child)...)
			}
		}
		return blocks
	}
	return []Block{block}
}

func htmlListBlocks(list *xhtml.Node, ordered bool, indent int) []Block {
	var blocks []Block
	for item := list.FirstChild; item != nil; item = item.NextSibling {
		if item.Type != xhtml.ElementNode || !strings.EqualFold(item.Data, "li") {
			continue
		}
		text, spans := htmlSelectionText(item)
		block := Block{ID: uuid.NewString(), Type: BlockBullet, Text: text, Spans: spans, Indent: indent}
		if ordered {
			block.Type = BlockOrdered
		}
		if task, ok := htmlAttr(item, "data-task"); ok && task == "true" {
			block.Type = BlockTask
			checked, _ := htmlAttr(item, "data-checked")
			block.Checked = checked == "true"
		}
		blocks = append(blocks, block)
		for child := item.FirstChild; child != nil; child = child.NextSibling {
			if child.Type != xhtml.ElementNode {
				continue
			}
			childTag := strings.ToLower(child.Data)
			if childTag == "ul" || childTag == "ol" {
				blocks = append(blocks, htmlListBlocks(child, childTag == "ol", min(MaximumIndent, indent+1))...)
			}
		}
	}
	return blocks
}

func htmlSelectionText(node *xhtml.Node) (string, []Span) {
	return markdownInlineContentFromPlain(strings.TrimSpace(htmlTextExcluding(node, "ul", "ol", "table")))
}

func markdownInlineContentFromPlain(value string) (string, []Span) {
	return value, nil
}

func htmlTable(node *xhtml.Node) *Table {
	if node == nil {
		return nil
	}
	table := Table{}
	for _, row := range findHTMLElementsByTag(node, "tr") {
		cells := make([]TableCell, 0)
		for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
			if cell.Type != xhtml.ElementNode {
				continue
			}
			cellTag := strings.ToLower(cell.Data)
			if cellTag != "th" && cellTag != "td" {
				continue
			}
			text, spans := markdownInlineContentFromPlain(strings.TrimSpace(htmlTextExcluding(cell)))
			if cellTag == "th" && table.HeaderRows == 0 {
				table.HeaderRows = 1
			}
			cells = append(cells, TableCell{Text: text, Spans: spans})
		}
		if len(cells) > 0 {
			table.Rows = append(table.Rows, cells)
		}
	}
	if len(table.Rows) == 0 {
		return nil
	}
	return &table
}

func markdownTable(table *extast.Table, source []byte) *Table {
	data := Table{}
	for row := table.FirstChild(); row != nil; row = row.NextSibling() {
		_, header := row.(*extast.TableHeader)
		if header {
			data.HeaderRows++
		}
		cells := make([]TableCell, 0)
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			text, spans := markdownInlineContent(cell, source)
			cells = append(cells, TableCell{Text: strings.TrimSpace(text), Spans: normalizeSpans(strings.TrimSpace(text), spans)})
		}
		if len(cells) > 0 {
			data.Rows = append(data.Rows, cells)
		}
	}
	return &data
}

func normalizeTable(table *Table, fallback string) *Table {
	if table == nil || len(table.Rows) == 0 {
		if parsed := tableFromMarkdown(fallback); parsed != nil {
			table = parsed
		} else {
			empty := EmptyNoteTable()
			return &empty
		}
	}
	columns := 1
	for _, row := range table.Rows {
		columns = max(columns, len(row))
	}
	normalized := Table{HeaderRows: max(0, min(len(table.Rows), table.HeaderRows)), Rows: make([][]TableCell, 0, len(table.Rows))}
	for _, row := range table.Rows {
		cells := make([]TableCell, columns)
		for index := 0; index < columns; index++ {
			if index < len(row) {
				cells[index] = row[index]
				cells[index].Spans = normalizeSpans(cells[index].Text, cells[index].Spans)
			}
		}
		normalized.Rows = append(normalized.Rows, cells)
	}
	return &normalized
}

func tableFromMarkdown(value string) *Table {
	document := Document{Version: Version}
	source := []byte(value)
	root := noteMarkdownParser.Parse(text.NewReader(source))
	for node := root.FirstChild(); node != nil; node = node.NextSibling() {
		document.Blocks = append(document.Blocks, markdownBlocks(node, source, ParseOptions{})...)
	}
	if len(document.Blocks) == 1 && document.Blocks[0].Type == BlockTable && document.Blocks[0].Table != nil {
		return document.Blocks[0].Table
	}
	return nil
}

func tableToMarkdown(table Table) string {
	if len(table.Rows) == 0 {
		return ""
	}
	columns := 1
	for _, row := range table.Rows {
		columns = max(columns, len(row))
	}
	lines := make([]string, 0, len(table.Rows)+1)
	for index, row := range table.Rows {
		lines = append(lines, markdownTableRow(row, columns))
		if index+1 == max(1, table.HeaderRows) || (table.HeaderRows == 0 && index == 0) {
			lines = append(lines, markdownTableSeparator(columns))
		}
	}
	return strings.Join(lines, "\n")
}

func markdownTableRow(row []TableCell, columns int) string {
	cells := make([]string, columns)
	for index := 0; index < columns; index++ {
		value := ""
		if index < len(row) {
			value = markdownInline(row[index].Text, row[index].Spans, nil)
		}
		cells[index] = " " + strings.ReplaceAll(value, "|", "\\|") + " "
	}
	return "|" + strings.Join(cells, "|") + "|"
}

func markdownTableSeparator(columns int) string {
	cells := make([]string, columns)
	for index := range cells {
		cells[index] = " --- "
	}
	return "|" + strings.Join(cells, "|") + "|"
}

func tableToHTML(table Table) string {
	var output strings.Builder
	output.WriteString("<table>\n")
	for index, row := range table.Rows {
		tag := "td"
		if index < table.HeaderRows {
			if index == 0 {
				output.WriteString("<thead>\n")
			}
			tag = "th"
		} else if index == table.HeaderRows {
			if table.HeaderRows > 0 {
				output.WriteString("</thead>\n")
			}
			output.WriteString("<tbody>\n")
		}
		output.WriteString("<tr>")
		for _, cell := range row {
			output.WriteString("<" + tag + ">" + htmlInline(cell.Text, cell.Spans) + "</" + tag + ">")
		}
		output.WriteString("</tr>\n")
	}
	if table.HeaderRows > 0 && table.HeaderRows < len(table.Rows) {
		output.WriteString("</tbody>\n")
	} else if table.HeaderRows > 0 {
		output.WriteString("</thead>\n")
	}
	output.WriteString("</table>\n")
	return output.String()
}

func tableToPlainText(table Table) string {
	lines := make([]string, 0, len(table.Rows))
	for _, row := range table.Rows {
		cells := make([]string, 0, len(row))
		for _, cell := range row {
			cells = append(cells, cell.Text)
		}
		lines = append(lines, strings.Join(cells, "\t"))
	}
	return strings.Join(lines, "\n")
}

func tableFromTSV(value string) *Table {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	table := Table{HeaderRows: 1}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" && len(table.Rows) == 0 {
			continue
		}
		parts := strings.Split(line, "\t")
		row := make([]TableCell, 0, len(parts))
		for _, part := range parts {
			row = append(row, TableCell{Text: part})
		}
		table.Rows = append(table.Rows, row)
	}
	return &table
}

func looksLikeGFMTable(value string) bool {
	lines := nonEmptyLines(value)
	return len(lines) >= 2 && strings.Contains(lines[0], "|") && isTableSeparator(lines[1])
}

// splitParagraphTables pulls GFM tables out of a paragraph that Goldmark treated as one block.
func splitParagraphTables(block Block) []Block {
	text := block.Text
	if !strings.Contains(text, "|") {
		return nil
	}
	var blocks []Block
	for strings.TrimSpace(text) != "" {
		prefix, table, suffix, ok := extractEmbeddedGFMTable(text)
		if !ok {
			if len(blocks) == 0 {
				return nil
			}
			rest := block
			rest.ID = uuid.NewString()
			rest.Type = BlockParagraph
			rest.Text = text
			rest.Table = nil
			rest.Spans = nil
			return append(blocks, rest)
		}
		if strings.TrimSpace(prefix) != "" {
			para := block
			if len(blocks) > 0 {
				para.ID = uuid.NewString()
			}
			para.Type = BlockParagraph
			para.Text = strings.TrimRight(prefix, "\n")
			para.Table = nil
			para.Spans = nil
			blocks = append(blocks, para)
		}
		blocks = append(blocks, Block{ID: uuid.NewString(), Type: BlockTable, Table: table})
		text = strings.TrimLeft(suffix, "\n")
	}
	return blocks
}

// extractEmbeddedGFMTable finds the first pipe table even when it shares a paragraph.
func extractEmbeddedGFMTable(value string) (prefix string, table *Table, suffix string, ok bool) {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	for start := 0; start < len(lines)-1; start++ {
		if !strings.Contains(lines[start], "|") || !isTableSeparator(lines[start+1]) {
			continue
		}
		end := start + 2
		for end < len(lines) && strings.TrimSpace(lines[end]) != "" && strings.Contains(lines[end], "|") {
			end++
		}
		parsed := tableFromMarkdown(strings.Join(lines[start:end], "\n"))
		if parsed == nil {
			continue
		}
		return strings.Join(lines[:start], "\n"), parsed, strings.Join(lines[end:], "\n"), true
	}
	return "", nil, "", false
}

func looksLikeHTML(value string) bool {
	trimmed := strings.TrimSpace(value)
	return strings.Contains(strings.ToLower(trimmed), "<table") || strings.Contains(strings.ToLower(trimmed), "<article")
}

func looksLikeTSV(value string) bool {
	lines := nonEmptyLines(value)
	if len(lines) < 2 {
		return false
	}
	columns := 0
	for _, line := range lines {
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			return false
		}
		if columns == 0 {
			columns = len(parts)
			continue
		}
		if len(parts) != columns {
			return false
		}
	}
	return columns >= 2
}

func isTableSeparator(line string) bool {
	line = strings.TrimSpace(line)
	if !strings.Contains(line, "|") && !strings.Contains(line, "-") {
		return false
	}
	line = strings.Trim(line, "|")
	for _, cell := range strings.Split(line, "|") {
		cell = strings.TrimSpace(cell)
		if cell == "" {
			continue
		}
		cell = strings.Trim(cell, ":")
		if strings.Trim(cell, "-") != "" {
			return false
		}
	}
	return strings.Contains(line, "-")
}

func normalizeNoteImage(image *Image) *Image {
	if image == nil {
		return nil
	}
	normalized := *image
	normalized.ID = SanitizeNoteImageID(image.ID)
	normalized.URL = safeNoteImageURL(image.URL)
	if normalized.ID == "" && normalized.URL == "" {
		return nil
	}
	if normalized.ID != "" {
		normalized.URL = ""
	}
	normalized.FileName = strings.TrimSpace(image.FileName)
	if normalized.Width < 0 {
		normalized.Width = 0
	}
	if normalized.Height < 0 {
		normalized.Height = 0
	}
	normalized.Scale = ClampNoteImageScale(normalized.Scale)
	if normalized.Scale == 100 {
		normalized.Scale = 0
	}
	return &normalized
}

func noteImagePlainLabel(image *Image) string {
	if image == nil {
		return ""
	}
	if name := strings.TrimSpace(image.FileName); name != "" {
		return name
	}
	return strings.TrimSpace(image.ID)
}

func noteImageMarkdown(image *Image) string {
	if image == nil {
		return ""
	}
	alt := noteImagePlainLabel(image)
	alt = strings.ReplaceAll(alt, "]", "")
	base := NoteImageRemoteURL(*image)
	if base == "" {
		if SanitizeNoteImageID(image.ID) == "" {
			return ""
		}
		base = notesImageRefPrefix + image.ID
	}
	return fmt.Sprintf("![%s](%s)", alt, markdownDestination(noteImageDestinationWithParams(base, image)))
}

// noteImageQueryParams writes portable scale and intrinsic size for Markdown destinations.
func noteImageQueryParams(image *Image) []string {
	params := make([]string, 0, 3)
	if scale := ClampNoteImageScale(image.Scale); scale > 0 && scale < 100 {
		params = append(params, fmt.Sprintf("scale=%d", scale))
	}
	if image.Width > 0 && image.Height > 0 {
		params = append(params, fmt.Sprintf("width=%d", image.Width), fmt.Sprintf("height=%d", image.Height))
	}
	return params
}

// noteImageDestinationWithParams appends display params without breaking an existing query.
func noteImageDestinationWithParams(base string, image *Image) string {
	params := noteImageQueryParams(image)
	if len(params) == 0 {
		return base
	}
	path, fragment, _ := strings.Cut(base, "#")
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	result := path + sep + strings.Join(params, "&")
	if fragment != "" {
		result += "#" + fragment
	}
	return result
}

func noteImageHTML(image *Image) string {
	if image == nil {
		return ""
	}
	attrs := ""
	if scale := ClampNoteImageScale(image.Scale); scale > 0 && scale < 100 {
		attrs += fmt.Sprintf(" data-notes-image-scale=\"%d\"", scale)
	}
	if image.Width > 0 && image.Height > 0 {
		attrs += fmt.Sprintf(" data-notes-image-width=\"%d\" data-notes-image-height=\"%d\"", image.Width, image.Height)
	}
	if remote := NoteImageRemoteURL(*image); remote != "" {
		return fmt.Sprintf("<img alt=\"%s\" src=\"%s\"%s>\n", html.EscapeString(noteImagePlainLabel(image)), html.EscapeString(remote), attrs)
	}
	if SanitizeNoteImageID(image.ID) == "" {
		return ""
	}
	return fmt.Sprintf("<img alt=\"%s\" data-notes-image=\"%s\"%s>\n", html.EscapeString(noteImagePlainLabel(image)), html.EscapeString(image.ID), attrs)
}

func normalizeNoteFile(file *File) *File {
	if file == nil {
		return nil
	}
	id := SanitizeNoteImageID(file.ID)
	if id == "" {
		return nil
	}
	name := strings.TrimSpace(file.FileName)
	if name == "" {
		name = id
	}
	size := file.Size
	if size < 0 {
		size = 0
	}
	return &File{ID: id, FileName: name, Size: size}
}

func noteFilePlainLabel(file *File) string {
	if file == nil {
		return ""
	}
	if name := strings.TrimSpace(file.FileName); name != "" {
		return name
	}
	return strings.TrimSpace(file.ID)
}

func noteFileMarkdown(file *File) string {
	normalized := normalizeNoteFile(file)
	if normalized == nil {
		return ""
	}
	label := strings.NewReplacer("[", "", "]", "").Replace(noteFilePlainLabel(normalized))
	dest := notesFileRefPrefix + normalized.ID
	if normalized.Size > 0 {
		dest += fmt.Sprintf("?size=%d", normalized.Size)
	}
	return fmt.Sprintf("[%s](%s)", label, dest)
}

func noteFileHTML(file *File) string {
	normalized := normalizeNoteFile(file)
	if normalized == nil {
		return ""
	}
	sizeAttr := ""
	if normalized.Size > 0 {
		sizeAttr = fmt.Sprintf(" data-notes-file-size=\"%d\"", normalized.Size)
	}
	return fmt.Sprintf("<a class=\"notes-file\" data-notes-file=\"%s\"%s href=\"%s%s\">%s</a>\n",
		html.EscapeString(normalized.ID), sizeAttr, notesFileRefPrefix, html.EscapeString(normalized.ID), html.EscapeString(noteFilePlainLabel(normalized)))
}

func standaloneMarkdownFile(node ast.Node, source []byte) (File, bool) {
	child := node.FirstChild()
	if child == nil || child.NextSibling() != nil {
		return File{}, false
	}
	link, ok := child.(*ast.Link)
	if !ok {
		return File{}, false
	}
	id, size := ParseNoteFileRef(string(link.Destination))
	if id == "" {
		return File{}, false
	}
	var label strings.Builder
	for textNode := link.FirstChild(); textNode != nil; textNode = textNode.NextSibling() {
		if t, ok := textNode.(*ast.Text); ok {
			label.Write(t.Segment.Value(source))
		}
	}
	name := strings.TrimSpace(label.String())
	if name == "" {
		name = id
	}
	return File{ID: id, FileName: name, Size: size}, true
}

func standaloneHTMLFile(node *xhtml.Node) *File {
	link := node
	if !strings.EqualFold(node.Data, "a") {
		links := findHTMLElementsByTag(node, "a")
		if len(links) != 1 {
			return nil
		}
		link = links[0]
		if strings.TrimSpace(htmlTextExcluding(node, "a")) != "" {
			return nil
		}
	}
	dataID, _ := htmlAttr(link, "data-notes-file")
	hrefAttr, _ := htmlAttr(link, "href")
	sizeAttr, _ := htmlAttr(link, "data-notes-file-size")
	id := SanitizeNoteImageID(dataID)
	var size int64
	if id == "" {
		id, size = ParseNoteFileRef(hrefAttr)
	}
	if id == "" {
		return nil
	}
	if value := strings.TrimSpace(sizeAttr); value != "" {
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil && parsed > 0 {
			size = parsed
		}
	}
	name := strings.TrimSpace(htmlTextExcluding(link))
	if name == "" {
		name = id
	}
	return &File{ID: id, FileName: name, Size: size}
}

func standaloneMarkdownImage(node ast.Node, source []byte) (Image, bool) {
	child := node.FirstChild()
	if child == nil {
		return Image{}, false
	}
	image, ok := child.(*ast.Image)
	if !ok {
		return Image{}, false
	}
	for sibling := child.NextSibling(); sibling != nil; sibling = sibling.NextSibling() {
		text, isText := sibling.(*ast.Text)
		if !isText || strings.TrimSpace(string(text.Segment.Value(source))) != "" {
			return Image{}, false
		}
	}
	return noteImageFromAST(image, source)
}

// noteImageFromAST maps a Markdown image destination onto a local attachment or a remote URL.
func noteImageFromAST(image *ast.Image, source []byte) (Image, bool) {
	dest := strings.TrimSpace(readMarkdownDestination(image.Destination))
	alt, _ := markdownInlineContent(image, source)
	alt = strings.TrimSpace(alt)
	ref := parseNoteImageDestination(dest)
	if ref.ID != "" {
		return Image{ID: ref.ID, FileName: alt, Scale: ref.Scale, Width: ref.Width, Height: ref.Height}, true
	}
	if image, ok := parseRemoteNoteImage(dest); ok {
		image.FileName = alt
		return image, true
	}
	return Image{}, false
}

// parseRemoteNoteImage keeps http(s) pictures and reads optional display query params.
func parseRemoteNoteImage(dest string) (Image, bool) {
	parsed, err := url.Parse(strings.TrimSpace(dest))
	if err != nil || parsed.Host == "" {
		return Image{}, false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
	default:
		return Image{}, false
	}
	query := parsed.Query()
	image := Image{}
	if value := query.Get("scale"); value != "" {
		if scale, err := strconv.Atoi(value); err == nil {
			image.Scale = ClampNoteImageScale(scale)
			query.Del("scale")
		}
	}
	if value := query.Get("width"); value != "" {
		if width, err := strconv.Atoi(value); err == nil && width > 0 {
			image.Width = width
			query.Del("width")
		}
	}
	if value := query.Get("height"); value != "" {
		if height, err := strconv.Atoi(value); err == nil && height > 0 {
			image.Height = height
			query.Del("height")
		}
	}
	// Preserve the raw spelling and order of unrelated query values, including parentheses.
	var kept []string
	for _, part := range strings.Split(parsed.RawQuery, "&") {
		key, _, _ := strings.Cut(part, "=")
		name, err := url.QueryUnescape(key)
		if err == nil && (name == "scale" || name == "width" || name == "height") && !query.Has(name) {
			continue
		}
		kept = append(kept, part)
	}
	parsed.RawQuery = strings.Join(kept, "&")
	image.URL = parsed.String()
	return image, true
}

// safeNoteImageURL allows only http(s) destinations that can be loaded as pictures.
func safeNoteImageURL(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Host == "" {
		return ""
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return parsed.String()
	default:
		return ""
	}
}

func standaloneHTMLImage(node *xhtml.Node) *Image {
	img := node
	if !strings.EqualFold(node.Data, "img") {
		imgs := findHTMLElementsByTag(node, "img")
		if len(imgs) == 0 {
			return nil
		}
		img = imgs[0]
		if strings.TrimSpace(htmlTextExcluding(node, "img")) != "" {
			return nil
		}
	}
	dataNotesImage, _ := htmlAttr(img, "data-notes-image")
	srcAttr, _ := htmlAttr(img, "src")
	altAttr, _ := htmlAttr(img, "alt")
	scaleAttr, _ := htmlAttr(img, "data-notes-image-scale")
	widthAttr, _ := htmlAttr(img, "data-notes-image-width")
	heightAttr, _ := htmlAttr(img, "data-notes-image-height")

	ref := parsedNoteImageRef{ID: SanitizeNoteImageID(dataNotesImage)}
	if ref.ID == "" {
		ref = parseNoteImageDestination(srcAttr)
	}
	if ref.ID == "" {
		image, ok := parseRemoteNoteImage(srcAttr)
		if !ok {
			return nil
		}
		image.FileName = strings.TrimSpace(altAttr)
		if value := strings.TrimSpace(scaleAttr); value != "" {
			if parsed, err := strconv.Atoi(value); err == nil {
				image.Scale = ClampNoteImageScale(parsed)
			}
		}
		if value := strings.TrimSpace(widthAttr); value != "" {
			if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
				image.Width = parsed
			}
		}
		if value := strings.TrimSpace(heightAttr); value != "" {
			if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
				image.Height = parsed
			}
		}
		return &image
	}
	if value := strings.TrimSpace(scaleAttr); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			ref.Scale = ClampNoteImageScale(parsed)
		}
	}
	if value := strings.TrimSpace(widthAttr); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			ref.Width = parsed
		}
	}
	if value := strings.TrimSpace(heightAttr); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			ref.Height = parsed
		}
	}
	return &Image{ID: ref.ID, FileName: strings.TrimSpace(altAttr), Scale: ref.Scale, Width: ref.Width, Height: ref.Height}
}

func htmlAttr(node *xhtml.Node, key string) (string, bool) {
	for _, attr := range node.Attr {
		if strings.EqualFold(attr.Key, key) {
			return attr.Val, true
		}
	}
	return "", false
}

func findHTMLElementsByTag(root *xhtml.Node, tag string) []*xhtml.Node {
	var matches []*xhtml.Node
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n != root && n.Type == xhtml.ElementNode && strings.EqualFold(n.Data, tag) {
			matches = append(matches, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	if root != nil {
		walk(root)
	}
	return matches
}

func htmlTextExcluding(node *xhtml.Node, skipTags ...string) string {
	if node == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n != node && n.Type == xhtml.ElementNode {
			for _, tag := range skipTags {
				if strings.EqualFold(n.Data, tag) {
					return
				}
			}
		}
		if n.Type == xhtml.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(node)
	return b.String()
}

func nonEmptyLines(value string) []string {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
