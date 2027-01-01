package component

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"github.com/benoitkugler/textprocessing/fribidi"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	goldmarkutil "github.com/yuin/goldmark/util"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/markdown"
)

var (
	markdownParser          = markdown.NewParser()
	markdownWikiImageSyntax = regexp.MustCompile(`!\[\[([^\]]+)\]\]`)
	markdownImageLine       = regexp.MustCompile(`^!\[[^\]]*\]\([^)]+\)$`)
	markdownListItemLine    = regexp.MustCompile(`^(\s*)([*+-]|[0-9]{1,9}[.)])(\s+|$)`)
	markdownFenceLine       = regexp.MustCompile("^[ \t]{0,3}(`{3,}|~{3,})")
)

type markdownBlockKind uint8

const (
	markdownParagraph markdownBlockKind = iota
	markdownHeading
	markdownCode
	markdownQuote
	markdownList
	markdownRule
	markdownTable
	markdownImage
	markdownCustomBlock
)

type markdownInlineStyle struct {
	bold   bool
	italic bool
	code   bool
	strike bool
	link   string
}

type markdownRun struct {
	text  string
	style markdownInlineStyle
}

type markdownBlock struct {
	kind           markdownBlockKind
	level          int
	language       string
	image          string
	imageLabel     string
	customKey      string
	customFallback string
	runs           []markdownRun
	children       []markdownBlock
	items          []markdownListItem
	table          markdownTableData
}

type markdownListItem struct {
	marker  string
	label   string
	task    bool
	checked bool
	blocks  []markdownBlock
}

type markdownTableData struct {
	rows       [][]string
	cellRuns   [][][]markdownRun
	headerRows int
}

var nextMarkdownDocumentRevision atomic.Uint64

type markdownLayoutConfig struct {
	width      float32
	fontSize   float32
	fontFamily string
	window     *woxui.Window
}

type markdownTextLayoutKey struct {
	index      int
	width      float32
	fontSize   float32
	fontFamily string
	window     *woxui.Window
}

type markdownTextLayout struct {
	value      string
	lines      []textFieldLine
	lineHeight float32
}

// markdownLayoutCache retains per-block wrapped lines and line heights for one parsed document.
// Changing width, base font size, font family, or window clears the previous layout snapshot.
type markdownLayoutCache struct {
	config  atomic.Pointer[markdownLayoutConfig]
	entries *util.HashMap[markdownTextLayoutKey, markdownTextLayout]
}

func newMarkdownLayoutCache() *markdownLayoutCache {
	return &markdownLayoutCache{
		entries: util.NewHashMap[markdownTextLayoutKey, markdownTextLayout](),
	}
}

func (c *markdownLayoutCache) prepare(width, fontSize float32, window *woxui.Window) {
	if c == nil || window == nil {
		return
	}
	cfg := markdownLayoutConfig{width: width, fontSize: fontSize, fontFamily: window.FontFamily(), window: window}
	if prev := c.config.Load(); prev == nil || *prev != cfg {
		c.entries.Clear()
		c.config.Store(&cfg)
	}
}

// MarkdownDocument is the reusable parsed representation consumed by WoxMarkdown.
type MarkdownDocument struct {
	revision    uint64
	hasImages   bool
	blocks      []markdownBlock
	layoutCache *markdownLayoutCache
}

// Revision returns a unique non-zero identifier for parsed documents.
func (d MarkdownDocument) Revision() uint64 {
	return d.revision
}

// HasImages reports whether the document contains any standalone image block.
func (d MarkdownDocument) HasImages() bool {
	return d.hasImages
}

func markdownBlocksHaveImages(blocks []markdownBlock) bool {
	for _, block := range blocks {
		switch block.kind {
		case markdownImage:
			return true
		case markdownQuote:
			if markdownBlocksHaveImages(block.children) {
				return true
			}
		case markdownList:
			for _, item := range block.items {
				if markdownBlocksHaveImages(item.blocks) {
					return true
				}
			}
		}
	}
	return false
}

// MarkdownProps describes one native Markdown document and its external actions.
type MarkdownProps struct {
	ID       string
	Document MarkdownDocument
	Width    float32
	FontSize float32
	// BlockGap overrides the default 12px preview spacing between top-level blocks.
	// Compact form help text should pass a smaller gap so multi-paragraph tips stay dense.
	BlockGap float32
	// ExcludeLinkFocus keeps pointer-activated links out of the keyboard focus chain.
	// Flutter wraps form-table tooltips in ExcludeFocus for the same reason.
	ExcludeLinkFocus bool
	Theme            ControlTheme
	// Window enables pointer hit-testing so rendered text can be selected and copied.
	Window       *woxui.Window
	Selection    *MarkdownSelection
	ResolveImage func(source string) (*woxui.Image, string)
	// ImageDownloading reports whether source is currently downloading from cloud sync.
	ImageDownloading      func(source string) bool
	DownloadingImageLabel string
	EnlargeImageLabel     string
	// ReleaseImage drops the viewport pin after the picture scrolls away.
	ReleaseImage func(source string)
	OnOpenImage  func(source string)
	OnOpenLink   func(target string)
	// LinkStyles customizes appearance and clickability for links matching a URI scheme.
	LinkStyles []MarkdownLinkStyle
	// StyleLinkedTitle uses body text color and a hover underline for a leading bold link.
	StyleLinkedTitle bool
	// RenderCustomBlock supplies a native widget for a wox-block:<key> slot.
	// Returning nil falls back to displaying fallbackText or the slot key.
	RenderCustomBlock func(key, fallbackText string, width float32) woxwidget.Widget
	// InlineTrailing appends a control to the final top-level inline paragraph.
	InlineTrailing woxwidget.Widget
	// strikeText paints every inline run as completed checklist text.
	strikeText bool
	codeBlock  bool
}

// MarkdownParseOptions configures optional custom link schemes and custom block slots when parsing read-only Markdown.
type MarkdownParseOptions struct {
	CustomLinkSchemes  []string
	EnableCustomBlocks bool
}

// ParseMarkdown parses GFM with Wox's inline formatting compatibility rules.
func ParseMarkdown(value string) MarkdownDocument {
	return ParseMarkdownWithOptions(value, MarkdownParseOptions{})
}

// ParseMarkdownWithOptions parses GFM with optional allowlisted custom link schemes.
func ParseMarkdownWithOptions(value string, opts MarkdownParseOptions) MarkdownDocument {
	source := []byte(normalizeMarkdownListIndent(normalizeMarkdownImages(value)))
	document := markdownParser.Parse(text.NewReader(source))
	blocks := parseMarkdownBlocks(document, source, 0, opts)
	return MarkdownDocument{
		revision:    nextMarkdownDocumentRevision.Add(1),
		hasImages:   markdownBlocksHaveImages(blocks),
		blocks:      blocks,
		layoutCache: newMarkdownLayoutCache(),
	}
}

// WoxFormHelp renders complete Markdown instructions without inserting links into form tab order.
func WoxFormHelp(id, text string, width float32, theme ControlTheme, window *woxui.Window, onOpenLink func(string)) woxwidget.Widget {
	theme.BodyText = theme.TextSecondary
	return WoxMarkdown(MarkdownProps{
		ID: id, Document: ParseMarkdown(text), Width: width, Window: window, Theme: theme,
		FontSize: theme.Scaled(SettingsHelpFontSize), BlockGap: theme.Scaled(8),
		ExcludeLinkFocus: true, OnOpenLink: onOpenLink,
		LinkStyles: []MarkdownLinkStyle{
			{Scheme: "https", Color: theme.Focus, HasColor: theme.Focus.A != 0},
			{Scheme: "http", Color: theme.Focus, HasColor: theme.Focus.A != 0},
		},
	})
}

// WoxMarkdown builds a native Markdown widget tree without a browser surface.
func WoxMarkdown(props MarkdownProps) woxwidget.Widget {
	width := max(float32(0), props.Width)
	props.Document.layoutCache.prepare(width, markdownFontSize(props), props.Window)
	linkIndex := 0
	blockGap := props.BlockGap
	if blockGap <= 0 {
		blockGap = 12
	}
	textIndex := 0
	blocks := renderMarkdownBlocks(props.Document.blocks, props, width, &linkIndex, &textIndex)
	if props.InlineTrailing != nil && len(blocks) > 0 {
		if paragraph, ok := blocks[len(blocks)-1].(woxwidget.Wrap); ok {
			paragraph.Children = append(paragraph.Children, props.InlineTrailing)
			blocks[len(blocks)-1] = paragraph
		}
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: blockGap, Children: blocks}
}

// normalizeMarkdownImages preserves Wox's wiki-image shorthand before CommonMark parsing.
func normalizeMarkdownImages(value string) string {
	value = markdownWikiImageSyntax.ReplaceAllStringFunc(value, func(match string) string {
		parts := markdownWikiImageSyntax.FindStringSubmatch(match)
		if len(parts) != 2 {
			return match
		}
		content := strings.TrimSpace(parts[1])
		path, label, _ := strings.Cut(content, "|")
		path = strings.TrimSpace(path)
		label = strings.TrimSpace(label)
		if path == "" {
			return match
		}
		return fmt.Sprintf("![%s](%s)", label, path)
	})
	lines := strings.Split(value, "\n")
	normalized := make([]string, 0, len(lines)+2)
	for index, line := range lines {
		standaloneImage := markdownImageLine.MatchString(strings.TrimSpace(line))
		if standaloneImage && len(normalized) > 0 && strings.TrimSpace(normalized[len(normalized)-1]) != "" {
			normalized = append(normalized, "")
		}
		normalized = append(normalized, line)
		if standaloneImage && index+1 < len(lines) && strings.TrimSpace(lines[index+1]) != "" {
			normalized = append(normalized, "")
		}
	}
	return strings.Join(normalized, "\n")
}

type markdownListIndentLevel struct {
	indent      int
	childIndent int
}

// normalizeMarkdownListIndent lifts 2-space nested ordered items into the parent item.
// CommonMark treats "  1." after "4. " as a sibling because "4. " occupies 3 columns.
func normalizeMarkdownListIndent(value string) string {
	lines := strings.Split(value, "\n")
	normalized := make([]string, 0, len(lines))
	levels := make([]markdownListIndentLevel, 0, 4)
	inFence := false
	for _, line := range lines {
		if markdownFenceLine.MatchString(line) {
			inFence = !inFence
			levels = levels[:0]
			normalized = append(normalized, line)
			continue
		}
		if inFence {
			normalized = append(normalized, line)
			continue
		}
		indent, childIndent, isList := markdownListItemColumns(line)
		if !isList {
			if strings.TrimSpace(line) == "" {
				normalized = append(normalized, line)
				continue
			}
			if markdownLeadingColumns(line) == 0 {
				levels = levels[:0]
			}
			normalized = append(normalized, line)
			continue
		}
		for len(levels) > 0 && indent < levels[len(levels)-1].indent {
			levels = levels[:len(levels)-1]
		}
		if len(levels) > 0 {
			parent := levels[len(levels)-1]
			if indent > parent.indent && indent < parent.childIndent {
				line = strings.Repeat(" ", parent.childIndent-indent) + line
				indent = parent.childIndent
			}
		}
		if len(levels) == 0 || indent == 0 {
			levels = []markdownListIndentLevel{{indent: indent, childIndent: childIndent}}
		} else if indent == levels[len(levels)-1].indent {
			levels[len(levels)-1] = markdownListIndentLevel{indent: indent, childIndent: childIndent}
		} else if indent >= levels[len(levels)-1].childIndent {
			levels = append(levels, markdownListIndentLevel{indent: indent, childIndent: childIndent})
		}
		normalized = append(normalized, line)
	}
	return strings.Join(normalized, "\n")
}

func markdownListItemColumns(line string) (indent, childIndent int, ok bool) {
	parts := markdownListItemLine.FindStringSubmatch(line)
	if len(parts) != 4 {
		return 0, 0, false
	}
	indent = markdownLeadingColumns(parts[1])
	markerWidth := len(parts[2])
	spaceAfter := len(parts[3])
	if spaceAfter == 0 {
		spaceAfter = 1
	} else if spaceAfter > 4 {
		spaceAfter = 4
	}
	return indent, indent + markerWidth + spaceAfter, true
}

func markdownLeadingColumns(value string) int {
	columns := 0
	for _, r := range value {
		switch r {
		case ' ':
			columns++
		case '\t':
			columns += 4 - columns%4
		default:
			return columns
		}
	}
	return columns
}

// parseMarkdownBlocks converts Goldmark nodes into a renderer-owned immutable block model.
func parseMarkdownBlocks(parent ast.Node, source []byte, orderedDepth int, opts MarkdownParseOptions) []markdownBlock {
	blocks := make([]markdownBlock, 0)
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		switch value := node.(type) {
		case *ast.Paragraph:
			if image, ok := paragraphMarkdownImage(value, source); ok {
				blocks = append(blocks, image)
			} else {
				blocks = append(blocks, markdownBlock{kind: markdownParagraph, runs: collectMarkdownRuns(value, source, markdownInlineStyle{}, opts.CustomLinkSchemes)})
			}
		case *ast.TextBlock:
			blocks = append(blocks, markdownBlock{kind: markdownParagraph, runs: collectMarkdownRuns(value, source, markdownInlineStyle{}, opts.CustomLinkSchemes)})
		case *ast.Heading:
			blocks = append(blocks, markdownBlock{kind: markdownHeading, level: value.Level, runs: collectMarkdownRuns(value, source, markdownInlineStyle{bold: true}, opts.CustomLinkSchemes)})
		case *ast.CodeBlock:
			blocks = append(blocks, markdownBlock{kind: markdownCode, runs: []markdownRun{{text: string(value.Text(source))}}})
		case *ast.FencedCodeBlock:
			if opts.EnableCustomBlocks {
				if key, fallback, ok := markdown.ExtractCustomBlock(value, source); ok {
					blocks = append(blocks, markdownBlock{kind: markdownCustomBlock, customKey: key, customFallback: fallback})
					continue
				}
			}
			blocks = append(blocks, markdownBlock{kind: markdownCode, language: string(value.Language(source)), runs: []markdownRun{{text: string(value.Text(source))}}})
		case *ast.Blockquote:
			blocks = append(blocks, markdownBlock{kind: markdownQuote, children: parseMarkdownBlocks(value, source, orderedDepth, opts)})
		case *ast.List:
			blocks = append(blocks, parseMarkdownList(value, source, orderedDepth, opts))
		case *ast.ThematicBreak:
			blocks = append(blocks, markdownBlock{kind: markdownRule})
		case *extast.Table:
			blocks = append(blocks, markdownBlock{kind: markdownTable, table: parseMarkdownTable(value, source, opts)})
		case *ast.HTMLBlock:
			text := strings.TrimSpace(string(value.Text(source)))
			if text != "" {
				blocks = append(blocks, markdownBlock{kind: markdownParagraph, runs: []markdownRun{{text: text}}})
			}
		default:
			if value.Type() == ast.TypeBlock {
				blocks = append(blocks, parseMarkdownBlocks(value, source, orderedDepth, opts)...)
			}
		}
	}
	return blocks
}

// paragraphMarkdownImage promotes standalone images into native image blocks.
func paragraphMarkdownImage(paragraph *ast.Paragraph, source []byte) (markdownBlock, bool) {
	var image *ast.Image
	for child := paragraph.FirstChild(); child != nil; child = child.NextSibling() {
		switch value := child.(type) {
		case *ast.Image:
			if image != nil {
				return markdownBlock{}, false
			}
			image = value
		case *ast.Text:
			if strings.TrimSpace(string(value.Segment.Value(source))) != "" {
				return markdownBlock{}, false
			}
		default:
			return markdownBlock{}, false
		}
	}
	if image == nil {
		return markdownBlock{}, false
	}
	return markdownBlock{
		kind: markdownImage, image: strings.TrimSpace(markdownText(image.Destination, false)), imageLabel: strings.TrimSpace(markdownPlainText(image, source)),
	}, true
}

// parseMarkdownList keeps nested block structure while assigning visible markers.
func parseMarkdownList(list *ast.List, source []byte, orderedDepth int, opts MarkdownParseOptions) markdownBlock {
	block := markdownBlock{kind: markdownList}
	index := list.Start
	if index <= 0 {
		index = 1
	}
	childDepth := orderedDepth
	if list.IsOrdered() {
		childDepth++
	}
	for child := list.FirstChild(); child != nil; child = child.NextSibling() {
		item, ok := child.(*ast.ListItem)
		if !ok {
			continue
		}
		marker := "•"
		if list.IsOrdered() {
			marker = markdownOrderedMarker(orderedDepth, index)
			index++
		}
		task, checked := markdownTaskState(item)
		if task {
			marker = ""
		}
		blocks := parseMarkdownBlocks(item, source, childDepth, opts)
		block.items = append(block.items, markdownListItem{marker: marker, label: strings.TrimSpace(markdownPlainText(item, source)), task: task, checked: checked, blocks: blocks})
	}
	return block
}

// markdownOrderedMarker uses outline sequences so nested numbered lists stay visually distinct: 1. / a. / i. / A.
func markdownOrderedMarker(depth, index int) string {
	if index <= 0 {
		index = 1
	}
	switch depth % 4 {
	case 1:
		return markdownAlphaMarker(index, false) + "."
	case 2:
		return markdownRomanMarker(index) + "."
	case 3:
		return markdownAlphaMarker(index, true) + "."
	default:
		return fmt.Sprintf("%d.", index)
	}
}

// markdownAlphaMarker converts a 1-based index into a spreadsheet-style letter sequence.
func markdownAlphaMarker(index int, upper bool) string {
	letters := make([]byte, 0, 4)
	for index > 0 {
		index--
		letter := byte('a' + index%26)
		if upper {
			letter = byte('A' + index%26)
		}
		letters = append(letters, letter)
		index /= 26
	}
	for i, j := 0, len(letters)-1; i < j; i, j = i+1, j-1 {
		letters[i], letters[j] = letters[j], letters[i]
	}
	return string(letters)
}

// markdownRomanMarker converts a 1-based index into lowercase Roman numerals.
func markdownRomanMarker(index int) string {
	values := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	symbols := []string{"m", "cm", "d", "cd", "c", "xc", "l", "xl", "x", "ix", "v", "iv", "i"}
	var builder strings.Builder
	for i, value := range values {
		for index >= value {
			builder.WriteString(symbols[i])
			index -= value
		}
	}
	return builder.String()
}

// markdownTaskState reads the GFM task node without leaking emoji markers into text runs.
func markdownTaskState(item *ast.ListItem) (bool, bool) {
	firstBlock := item.FirstChild()
	if firstBlock == nil {
		return false, false
	}
	for node := firstBlock.FirstChild(); node != nil; node = node.NextSibling() {
		if checkbox, ok := node.(*extast.TaskCheckBox); ok {
			return true, checkbox.IsChecked
		}
	}
	return false, false
}

// parseMarkdownTable flattens cell content into the compact native table model while retaining inline runs.
func parseMarkdownTable(table *extast.Table, source []byte, opts MarkdownParseOptions) markdownTableData {
	data := markdownTableData{}
	for row := table.FirstChild(); row != nil; row = row.NextSibling() {
		_, header := row.(*extast.TableHeader)
		if header {
			data.headerRows++
		}
		cells := make([]string, 0)
		runsRow := make([][]markdownRun, 0)
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, strings.TrimSpace(markdownPlainText(cell, source)))
			runsRow = append(runsRow, collectMarkdownRuns(cell, source, markdownInlineStyle{bold: header}, opts.CustomLinkSchemes))
		}
		if len(cells) > 0 {
			data.rows = append(data.rows, cells)
			data.cellRuns = append(data.cellRuns, runsRow)
		}
	}
	return data
}

// collectMarkdownRuns preserves inline styles supported by the portable renderer.
func collectMarkdownRuns(parent ast.Node, source []byte, style markdownInlineStyle, customLinkSchemes []string) []markdownRun {
	runs := make([]markdownRun, 0)
	var visit func(ast.Node, markdownInlineStyle)
	visit = func(node ast.Node, inherited markdownInlineStyle) {
		current := inherited
		switch value := node.(type) {
		case *ast.Text:
			text := markdownText(value.Segment.Value(source), value.IsRaw() || current.code)
			if value.HardLineBreak() {
				text += "\n"
			} else if value.SoftLineBreak() {
				text += " "
			}
			appendMarkdownRun(&runs, text, current)
			return
		case *ast.String:
			appendMarkdownRun(&runs, markdownText(value.Value, value.IsRaw() || value.IsCode() || current.code), current)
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
			current.link = safeMarkdownLinkWithSchemes(string(value.Destination), customLinkSchemes)
		case *ast.AutoLink:
			target := safeMarkdownLinkWithSchemes(string(value.URL(source)), customLinkSchemes)
			appendMarkdownRun(&runs, string(value.Label(source)), markdownInlineStyle{link: target})
			return
		case *extast.Strikethrough:
			current.strike = true
		case *extast.TaskCheckBox:
			return
		case *ast.Image:
			label := strings.TrimSpace(markdownPlainText(value, source))
			if label == "" {
				label = strings.TrimSpace(string(value.Destination))
			}
			appendMarkdownRun(&runs, "🖼 "+label, current)
			return
		case *ast.RawHTML:
			appendMarkdownRun(&runs, string(value.Text(source)), current)
			return
		}
		for child := node.FirstChild(); child != nil; child = child.NextSibling() {
			visit(child, current)
		}
	}
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		visit(child, style)
	}
	return runs
}

func appendMarkdownRun(runs *[]markdownRun, value string, style markdownInlineStyle) {
	if value == "" {
		return
	}
	if len(*runs) > 0 && (*runs)[len(*runs)-1].style == style {
		(*runs)[len(*runs)-1].text += value
		return
	}
	*runs = append(*runs, markdownRun{text: value, style: style})
}

// markdownText applies the same punctuation and entity decoding as Goldmark's HTML writer.
func markdownText(value []byte, raw bool) string {
	if raw {
		return string(value)
	}
	value = goldmarkutil.UnescapePunctuations(value)
	value = goldmarkutil.ResolveNumericReferences(value)
	return string(goldmarkutil.ResolveEntityNames(value))
}

// markdownPlainText extracts accessible labels and compact table values.
func markdownPlainText(parent ast.Node, source []byte) string {
	var value strings.Builder
	_ = ast.Walk(parent, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch current := node.(type) {
		case *ast.Text:
			value.Write(current.Segment.Value(source))
		case *ast.String:
			value.Write(current.Value)
		case *ast.AutoLink:
			value.Write(current.Label(source))
		}
		return ast.WalkContinue, nil
	})
	return value.String()
}

// safeMarkdownLink accepts only schemes supported by Window.OpenExternalURL.
func safeMarkdownLink(target string) string {
	target = strings.TrimSpace(markdownText([]byte(target), false))
	parsed, err := url.ParseRequestURI(target)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return parsed.String()
}

// safeMarkdownLinkWithSchemes accepts safe http(s) links plus explicitly allowlisted custom schemes.
func safeMarkdownLinkWithSchemes(target string, customLinkSchemes []string) string {
	if link := safeMarkdownLink(target); link != "" {
		return link
	}
	if len(customLinkSchemes) == 0 {
		return ""
	}
	return MarkdownCustomLink(markdownText([]byte(target), false), customLinkSchemes...)
}

// renderMarkdownBlocks maps the parsed document to portable widgets.
func renderMarkdownBlocks(blocks []markdownBlock, props MarkdownProps, width float32, linkIndex, textIndex *int) []woxwidget.Widget {
	widgets := make([]woxwidget.Widget, 0, len(blocks))
	blockGap := props.BlockGap
	if blockGap <= 0 {
		blockGap = 12
	}
	// A cover image may precede the title. Leave headings and inline links alone.
	titleIndex := 0
	if len(blocks) > 0 && blocks[0].kind == markdownImage {
		titleIndex++
	}
	styleTitle := props.StyleLinkedTitle
	for index, block := range blocks {
		props.StyleLinkedTitle = styleTitle && index == titleIndex && block.kind == markdownParagraph &&
			len(block.runs) == 1 && block.runs[0].style.bold && block.runs[0].style.link != ""
		child := renderMarkdownBlock(block, props, width, linkIndex, textIndex)
		if index > 0 && block.kind == markdownHeading && blocks[index-1].kind != markdownHeading {
			// Give non-leading headings extra top spacing so sections read as visually distinct.
			child = woxwidget.Container{
				Width:   width,
				Padding: woxwidget.Insets{Top: markdownHeadingExtraTopGap(block.level, blockGap)},
				Child:   child,
			}
		}
		widgets = append(widgets, child)
	}
	return widgets
}

// renderMarkdownBlock picks the simplest native surface for one block.
func renderMarkdownBlock(block markdownBlock, props MarkdownProps, width float32, linkIndex, textIndex *int) woxwidget.Widget {
	fontSize := markdownFontSize(props)
	switch block.kind {
	case markdownHeading:
		return markdownRunsWidget(block.runs, props, width, markdownHeadingFontSize(block.level, fontSize), linkIndex, textIndex)
	case markdownCode:
		return markdownCodeWidget(block, props, width, textIndex)
	case markdownQuote:
		innerWidth := max(float32(0), width-documentQuoteWidth(fontSize))
		return documentQuote(width, fontSize, DocumentListMarkerColor, markdownLeadingRTL(block.children), woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 8, Children: renderMarkdownBlocks(block.children, props, innerWidth, linkIndex, textIndex)})
	case markdownList:
		return markdownListWidget(block, props, width, linkIndex, textIndex)
	case markdownRule:
		return documentHorizontalRule(width, props.Theme.Border)
	case markdownTable:
		return markdownTableWidget(block.table, props, width, textIndex)
	case markdownImage:
		return markdownImageWidget(block, props, width, linkIndex)
	case markdownCustomBlock:
		if props.RenderCustomBlock != nil {
			if child := props.RenderCustomBlock(block.customKey, block.customFallback, width); child != nil {
				return woxwidget.Container{Width: width, Child: child}
			}
		}
		return markdownCustomBlockFallbackWidget(block.customKey, block.customFallback, props, width, textIndex)
	default:
		return markdownRunsWidget(block.runs, props, width, fontSize, linkIndex, textIndex)
	}
}

func markdownFontSize(props MarkdownProps) float32 {
	if props.FontSize > 0 {
		return props.FontSize
	}
	return 12
}

func markdownHeadingFontSize(level int, base float32) float32 {
	switch level {
	case 1:
		return float32(math.Round(float64(base * 1.57)))
	case 2:
		return float32(math.Round(float64(base * 1.29)))
	case 3:
		return float32(math.Round(float64(base * 1.14)))
	default:
		return base
	}
}

func markdownHeadingExtraTopGap(level int, blockGap float32) float32 {
	switch level {
	case 1:
		return blockGap * 1.2
	case 2:
		return blockGap * 0.8
	default:
		return blockGap * 0.5
	}
}

// markdownRunsWidget wraps inline text while retaining native link actions.
func markdownRunsWidget(runs []markdownRun, props MarkdownProps, width, fontSize float32, linkIndex, textIndex *int) woxwidget.Widget {
	if field := markdownSelectableRuns(runs, props, width, fontSize, textIndex); field != nil {
		return field
	}
	children := make([]woxwidget.Widget, 0, len(runs)*2)
	for _, run := range runs {
		style := woxui.TextStyle{Size: fontSize, Italic: run.style.italic}
		if run.style.bold {
			style.Weight = woxui.FontWeightSemibold
		}
		color := props.Theme.BodyText
		if run.style.strike {
			color = withAlpha(color, 150)
		}
		if run.style.code {
			for _, token := range markdownTokens(run.text) {
				children = append(children, woxwidget.Container{
					Padding: woxwidget.Insets{Left: 4, Top: 2, Right: 4, Bottom: 2}, Radius: 3, Color: withAlpha(props.Theme.BodyText, 18),
					Child: woxwidget.Text{Value: token, Style: woxui.TextStyle{Size: max(float32(10), fontSize-1)}, Color: color, Strike: run.style.strike || props.strikeText},
				})
			}
			continue
		}
		if run.style.link != "" {
			rule, hasRule := findMarkdownLinkStyle(props.LinkStyles, run.style.link)
			interactive := MarkdownLinkInteractive(props.LinkStyles, run.style.link)
			linkColor := woxui.Color{}
			if run.style.strike {
				linkColor = color
			}
			underline := false
			background := woxui.Color{}
			bgRadius := float32(0)
			borderColor := woxui.Color{}
			borderWidth := float32(0)
			applyMarkdownLinkStyle(&style, &linkColor, &underline, &background, &bgRadius, &borderColor, &borderWidth, rule, hasRule, DocumentListMarkerColor)
			if bgRadius <= 0 && (background.A > 0 || (borderWidth > 0 && borderColor.A > 0)) {
				bgRadius = 3
			}
			wrapDecorated := func(child woxwidget.Widget) woxwidget.Widget {
				if background.A == 0 && (borderWidth <= 0 || borderColor.A == 0) {
					return child
				}
				return woxwidget.Container{Radius: bgRadius, Color: background, BorderColor: borderColor, BorderWidth: borderWidth, Child: child}
			}
			if !interactive || props.OnOpenLink == nil {
				if !interactive || hasRule {
					for _, token := range markdownTokens(run.text) {
						children = append(children, wrapDecorated(woxwidget.Text{Value: token, Style: style, Color: linkColor, Underline: underline, Strike: run.style.strike || props.strikeText}))
					}
					continue
				}
			} else {
				(*linkIndex)++
				id := fmt.Sprintf("%s-link-%d", props.ID, *linkIndex)
				target := run.style.link
				label := strings.TrimSpace(run.text)
				if label == "" {
					continue
				}
				// The caret color can match body text; use the document accent to keep links recognizable.
				link := woxwidget.Gesture{ID: id, Cursor: woxui.PointerCursorHand, OnTap: func() { props.OnOpenLink(target) }, Child: wrapDecorated(woxwidget.Text{Value: label, Style: style, Color: linkColor, Underline: underline, Strike: run.style.strike || props.strikeText})}
				semantics := woxwidget.Semantics{
					Key: woxwidget.Key(id), AutomationID: id, Role: woxui.AccessibilityRoleLink, Label: label, Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
					OnAction: func(action woxui.AccessibilityAction, _ string) error {
						if action == woxui.AccessibilityActionActivate {
							props.OnOpenLink(target)
						}
						return nil
					},
					Child: link,
				}
				if !props.ExcludeLinkFocus {
					semantics.Child = woxwidget.Focusable{Key: woxwidget.Key(id), FocusRingColor: props.Theme.Focus, FocusRingRadius: 2, OnKey: func(event woxui.KeyEvent) bool {
						if event.Key != woxui.KeyEnter && event.Key != woxui.KeySpace {
							return false
						}
						if event.Down {
							props.OnOpenLink(target)
						}
						return true
					}, Child: link}
				}
				children = append(children, semantics)
				continue
			}
		}
		for _, token := range markdownTokens(run.text) {
			children = append(children, woxwidget.Text{Value: token, Style: style, Color: color, Strike: run.style.strike || props.strikeText})
		}
	}
	return woxwidget.Wrap{Gap: 0, RunGap: max(float32(3), fontSize*0.25), Children: children}
}

type markdownLinkRange struct {
	start  int
	end    int
	target string
}

// markdownSelectableRuns uses a read-only text field so users can drag-select and copy rendered text.
func markdownSelectableRuns(runs []markdownRun, props MarkdownProps, width, fontSize float32, textIndex *int) woxwidget.Widget {
	if props.Window == nil || props.InlineTrailing != nil || textIndex == nil {
		return nil
	}
	value, rich, links := markdownRunsContent(runs, fontSize, props.Theme, props.strikeText, props.LinkStyles...)
	if strings.TrimSpace(value) == "" {
		return nil
	}
	*textIndex++
	return markdownSelectableText(*textIndex, fmt.Sprintf("%s-text-%d", markdownSelectableID(props.ID), *textIndex), value, rich, links, props, width, fontSize)
}

func markdownSelectableID(id string) string {
	if strings.TrimSpace(id) == "" {
		return "markdown"
	}
	return id
}

func markdownRunsContent(runs []markdownRun, fontSize float32, theme ControlTheme, strikeText bool, linkStyles ...MarkdownLinkStyle) (string, []TextFieldRichRun, []markdownLinkRange) {
	var builder strings.Builder
	rich := make([]TextFieldRichRun, 0, len(runs))
	links := make([]markdownLinkRange, 0)
	offset := 0
	for _, run := range runs {
		if run.text == "" {
			continue
		}
		start := offset
		builder.WriteString(run.text)
		offset += utf8.RuneCountInString(run.text)
		style := woxui.TextStyle{Size: fontSize, Italic: run.style.italic}
		if run.style.bold {
			style.Weight = woxui.FontWeightSemibold
		}
		color := theme.BodyText
		if run.style.strike {
			color = withAlpha(color, 150)
		}
		underline := false
		background := woxui.Color{}
		bgRadius := float32(0)
		borderColor := woxui.Color{}
		borderWidth := float32(0)
		if run.style.link != "" {
			rule, hasRule := findMarkdownLinkStyle(linkStyles, run.style.link)
			linkColor := woxui.Color{}
			if run.style.strike {
				linkColor = color
			}
			applyMarkdownLinkStyle(&style, &linkColor, &underline, &background, &bgRadius, &borderColor, &borderWidth, rule, hasRule, DocumentListMarkerColor)
			color = linkColor
			if MarkdownLinkInteractive(linkStyles, run.style.link) {
				links = append(links, markdownLinkRange{start: start, end: offset, target: run.style.link})
			}
		}
		if run.style.code {
			style.Size = max(float32(10), fontSize-1)
			background = withAlpha(theme.BodyText, 18)
		}
		rich = append(rich, TextFieldRichRun{
			Start: start, End: offset, Style: style, Color: color, Underline: underline, Strike: run.style.strike || strikeText,
			Background: background, BackgroundRadius: bgRadius, BorderColor: borderColor, BorderWidth: borderWidth,
		})
	}
	return builder.String(), rich, links
}

func markdownLinkAt(links []markdownLinkRange, offset int) string {
	for _, link := range links {
		if offset >= link.start && offset < link.end {
			return link.target
		}
	}
	return ""
}

func markdownSelectableText(ordinal int, id, value string, rich []TextFieldRichRun, links []markdownLinkRange, props MarkdownProps, width, fontSize float32) woxwidget.Widget {
	field, _ := markdownSelectableTextWithHeight(ordinal, id, value, rich, links, props, width, fontSize)
	return field
}

// markdownSelectableTextLayout reuses cached wrapped lines and line height for unchanged document inputs.
func markdownSelectableTextLayout(cache *markdownLayoutCache, ordinal int, value string, rich []TextFieldRichRun, style woxui.TextStyle, width float32, measurer textFieldMeasurer, fontFamily string, cacheWindow *woxui.Window) ([]textFieldLine, float32) {
	if cache != nil && ordinal > 0 {
		key := markdownTextLayoutKey{index: ordinal, width: width, fontSize: style.Size, fontFamily: fontFamily, window: cacheWindow}
		if entry, ok := cache.entries.Load(key); ok && entry.value == value {
			return entry.lines, entry.lineHeight
		}
		lines := textFieldRichLines(value, measurer, style, width, true, rich)
		lineHeight := markdownSelectableLineHeight(value, lines, rich, style, measurer)
		cache.entries.Store(key, markdownTextLayout{value: value, lines: lines, lineHeight: lineHeight})
		return lines, lineHeight
	}
	lines := textFieldRichLines(value, measurer, style, width, true, rich)
	lineHeight := markdownSelectableLineHeight(value, lines, rich, style, measurer)
	return lines, lineHeight
}

func markdownSelectableTextWithHeight(ordinal int, id, value string, rich []TextFieldRichRun, links []markdownLinkRange, props MarkdownProps, width, fontSize float32) (woxwidget.Widget, float32) {
	style := woxui.TextStyle{Size: fontSize}
	lines, lineHeight := markdownSelectableTextLayout(props.Document.layoutCache, ordinal, value, rich, style, width, props.Window, props.Window.FontFamily(), props.Window)
	height := max(lineHeight, float32(max(1, len(lines)))*lineHeight+1)
	var onTapOffset func(int) bool
	var cursorAt func(int) woxui.PointerCursor
	if len(links) > 0 {
		cursorAt = func(offset int) woxui.PointerCursor { return markdownCursorAt(links, offset) }
		if props.OnOpenLink != nil {
			onTapOffset = func(offset int) bool {
				target := markdownLinkAt(links, offset)
				if target == "" {
					return false
				}
				props.OnOpenLink(target)
				return true
			}
		}
	}
	fieldProps := TextFieldProps{
		ID: id, Label: value, Width: width, Height: height, Padding: woxwidget.Insets{Bottom: 1},
		Transparent: true, DisableHover: true, Style: style, RichRuns: rich, LineHeight: lineHeight, TextAlignmentY: 0.5,
		TextColor: props.Theme.BodyText, Value: value, ReadOnly: true, AutoDirection: !props.codeBlock, MaxLines: max(8, len(lines)+4),
		Window: props.Window, Theme: props.Theme, OnTapOffset: onTapOffset, CursorAtOffset: cursorAt,
		wrapped: textFieldWrap{width: width, lines: lines},
	}
	if props.Selection != nil {
		field := props.Selection.field(id, value)
		fieldProps.Controller = field.controller
		fieldProps.markdownSelection = field
	}
	if props.StyleLinkedTitle && len(links) == 1 && len(props.LinkStyles) == 0 {
		return hoverable(woxwidget.Key(id+"-title"), false, func(hovered bool, onHover func(bool, woxui.Rect)) woxwidget.Widget {
			title := rich[0]
			title.Color = props.Theme.BodyText
			title.Underline = hovered
			field := fieldProps
			field.RichRuns = []TextFieldRichRun{title}
			field.OnHoverOffset = func(offset int, inside bool) {
				onHover(inside && markdownLinkAt(links, offset) != "", woxui.Rect{})
			}
			return WoxTextField(field)
		}), height
	}
	return WoxTextField(fieldProps), height
}

func markdownCursorAt(links []markdownLinkRange, offset int) woxui.PointerCursor {
	if markdownLinkAt(links, offset) != "" {
		return woxui.PointerCursorHand
	}
	return woxui.PointerCursorText
}

// markdownSelectableLineHeight reserves the native line box for every shaped run;
// a guessed height can clip descenders when the font or fallback face is taller.
func markdownSelectableLineHeight(value string, lines []textFieldLine, rich []TextFieldRichRun, style woxui.TextStyle, window textFieldMeasurer) float32 {
	height := max(float32(15), style.Size+3)
	runes := []rune(value)
	for _, line := range lines {
		for _, segment := range textFieldRichSegments(line.start, line.end, style, rich) {
			metrics, err := window.MeasureText(string(runes[segment.Start:segment.End]), segment.Style)
			if err == nil {
				height = max(height, float32(math.Ceil(float64(metrics.Size.Height))))
			}
		}
	}
	return height
}

// markdownTokens exposes word and CJK boundaries to the existing Wrap widget.
func markdownTokens(value string) []string {
	tokens := make([]string, 0, utf8.RuneCountInString(value))
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			tokens = append(tokens, word.String())
			word.Reset()
		}
	}
	for _, r := range value {
		if r == '\n' || unicode.IsSpace(r) {
			flush()
			tokens = append(tokens, " ")
			continue
		}
		if isMarkdownWideRune(r) {
			flush()
			tokens = append(tokens, string(r))
			continue
		}
		word.WriteRune(r)
	}
	flush()
	return tokens
}

func isMarkdownWideRune(value rune) bool {
	return unicode.Is(unicode.Han, value) || unicode.Is(unicode.Hangul, value) || unicode.Is(unicode.Hiragana, value) || unicode.Is(unicode.Katakana, value)
}

// markdownCodeWidget reuses the cross-platform text layout inside a code surface.
func markdownCodeWidget(block markdownBlock, props MarkdownProps, width float32, textIndex *int) woxwidget.Widget {
	props.codeBlock = true
	innerWidth := max(float32(0), width-20)
	code := strings.TrimSuffix(block.runs[0].text, "\n")
	fontSize := markdownFontSize(props)
	style := woxui.TextStyle{Size: max(float32(10), fontSize-1)}
	index := 0
	if textIndex != nil {
		*textIndex++
		index = *textIndex
	}
	buttonSize := min(innerWidth, props.Theme.Scaled(24))
	iconColor := withAlpha(props.Theme.BodyText, 180)
	label := woxwidget.Widget(woxwidget.Container{})
	if block.language != "" {
		label = woxwidget.Text{Value: block.language, Style: woxui.TextStyle{Size: max(float32(9), fontSize-2), Weight: woxui.FontWeightSemibold}, Color: iconColor}
	}
	copyButton := WoxCopyButton(CopyButtonProps{
		ID: fmt.Sprintf("%s-code-copy-%d", markdownSelectableID(props.ID), index), Text: code, Size: buttonSize, Theme: props.Theme,
	})
	children := []woxwidget.Widget{woxwidget.Container{Width: innerWidth, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: []woxwidget.Widget{woxwidget.Expanded{Child: label}, copyButton},
	}}}
	if props.Window != nil && textIndex != nil {
		rich := []TextFieldRichRun{{Start: 0, End: utf8.RuneCountInString(code), Style: style, Color: props.Theme.BodyText}}
		children = append(children, markdownSelectableText(index, fmt.Sprintf("%s-code-%d", markdownSelectableID(props.ID), index), code, rich, nil, props, innerWidth, style.Size))
	} else {
		layout := woxwidget.LayoutTextBlock(props.Window, code, style, innerWidth, 0, 17)
		children = append(children, woxwidget.TextBlock{Value: code, Width: innerWidth, Height: layout.Size.Height, Layout: &layout, Style: style, LineHeight: 17, Color: props.Theme.BodyText})
	}
	return woxwidget.Container{
		Width: width, Padding: woxwidget.UniformInsets(10), Radius: 5, Color: withAlpha(props.Theme.BodyText, 14), BorderColor: withAlpha(props.Theme.Border, 90), BorderWidth: 1,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 7, Children: children},
	}
}

// documentListMarkerWidth keeps list gutters consistent across Markdown and Notes.
func documentListMarkerWidth(marker string) float32 {
	if marker == "•" || marker == "" {
		return 16
	}
	return max(float32(24), float32(len([]rune(marker)))*8+8)
}

// markdownListFirstLineHeight reads the rendered first-line height so list markers center with the body text.
func markdownListFirstLineHeight(blocks []woxwidget.Widget, itemBlocks []markdownBlock, fontSize float32) float32 {
	if len(blocks) > 0 {
		if stateful, ok := blocks[0].(woxwidget.Stateful); ok {
			if fieldProps, ok := stateful.Widget.(TextFieldProps); ok && fieldProps.LineHeight > 0 {
				return fieldProps.LineHeight
			}
		}
	}
	if len(itemBlocks) > 0 && itemBlocks[0].kind == markdownHeading {
		fontSize = markdownHeadingFontSize(itemBlocks[0].level, fontSize)
	}
	return max(float32(15), fontSize+3)
}

// markdownListWidget preserves nested blocks inside one row per list item.
func markdownListWidget(block markdownBlock, props MarkdownProps, width float32, linkIndex, textIndex *int) woxwidget.Widget {
	rows := make([]woxwidget.Widget, 0, len(block.items))
	for _, item := range block.items {
		fontSize := markdownFontSize(props)
		markerWidth := documentListMarkerWidth(item.marker)
		itemProps := props
		if item.task {
			markerWidth = documentCheckboxWidth(fontSize) + 4
			if item.checked {
				itemProps.Theme.BodyText = props.Theme.TextSecondary
				itemProps.strikeText = true
			}
		}
		bodyWidth := max(float32(0), width-markerWidth)
		bodyChildren := renderMarkdownBlocks(item.blocks, itemProps, bodyWidth, linkIndex, textIndex)
		lineHeight := markdownListFirstLineHeight(bodyChildren, item.blocks, fontSize)
		rtl := markdownLeadingRTL(item.blocks)
		var marker woxwidget.Widget
		if item.task {
			marker = woxwidget.Semantics{Role: woxui.AccessibilityRoleCheckBox, Label: item.label, Checked: item.checked, Disabled: true, Child: documentCheckbox(fontSize, lineHeight, DocumentListMarkerColor, item.checked)}
		} else {
			horizontal := float32(0)
			if rtl {
				horizontal = 1
			}
			marker = woxwidget.Align{
				Width: markerWidth, Height: lineHeight, Horizontal: horizontal, Vertical: 0.5,
				Child: woxwidget.Text{Value: item.marker, Style: woxui.TextStyle{Size: fontSize, Weight: woxui.FontWeightSemibold}, Color: DocumentListMarkerColor},
			}
		}
		// Both marker and text center inside the first line's lineHeight without manual top padding.
		children := []woxwidget.Widget{
			woxwidget.Container{Width: markerWidth, Child: marker},
			woxwidget.Container{Width: bodyWidth, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 7, Children: bodyChildren}},
		}
		if rtl {
			children[0], children[1] = children[1], children[0]
		}
		rows = append(rows, woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisStart, Children: children})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 7, Children: rows}
}

// markdownTableWidget keeps wide GFM tables horizontally scrollable.
func markdownTableWidget(table markdownTableData, props MarkdownProps, width float32, textIndex *int) woxwidget.Widget {
	if len(table.rows) == 0 {
		return woxwidget.Container{Width: width}
	}
	columns := 1
	for _, row := range table.rows {
		columns = max(columns, len(row))
	}
	cellWidth := max(float32(120), width/float32(columns))
	contentWidth := cellWidth * float32(columns)
	cellWidthInner := max(float32(0), cellWidth-16)
	const minRowHeight float32 = 38
	const cellPadV float32 = 8
	fontSize := markdownFontSize(props)

	type preparedCell struct {
		widget     woxwidget.Widget
		background woxui.Color
	}

	rows := make([]woxwidget.Widget, 0, len(table.rows))
	var totalHeight float32
	for rowIndex, row := range table.rows {
		prepared := make([]preparedCell, 0, columns)
		rowHeight := minRowHeight
		for column := 0; column < columns; column++ {
			value := ""
			if column < len(row) {
				value = row[column]
			}
			weight := woxui.FontWeightRegular
			background := woxui.Color{}
			if rowIndex < table.headerRows {
				weight = woxui.FontWeightSemibold
				background = withAlpha(props.Theme.BodyText, 12)
			}
			style := woxui.TextStyle{Size: fontSize, Weight: weight}
			var cellText woxwidget.Widget
			var cellHeight float32
			if props.Window != nil && textIndex != nil && strings.TrimSpace(value) != "" {
				*textIndex++
				var rich []TextFieldRichRun
				var links []markdownLinkRange
				if rowIndex < len(table.cellRuns) && column < len(table.cellRuns[rowIndex]) && len(table.cellRuns[rowIndex][column]) > 0 {
					var richValue string
					richValue, rich, links = markdownRunsContent(table.cellRuns[rowIndex][column], style.Size, props.Theme, props.strikeText, props.LinkStyles...)
					value = richValue
				} else {
					rich = []TextFieldRichRun{{Start: 0, End: utf8.RuneCountInString(value), Style: style, Color: props.Theme.BodyText}}
				}
				cellText, cellHeight = markdownSelectableTextWithHeight(*textIndex, fmt.Sprintf("%s-cell-%d", markdownSelectableID(props.ID), *textIndex), value, rich, links, props, cellWidthInner, style.Size)
			} else {
				lineHeight := max(float32(18), fontSize+6)
				layout := woxwidget.LayoutTextBlock(props.Window, value, style, cellWidthInner, 0, lineHeight)
				cellHeight = max(lineHeight, layout.Size.Height)
				cellText = woxwidget.TextBlock{
					Value: value, Width: cellWidthInner, Height: cellHeight, Layout: &layout, LineHeight: lineHeight, AlignmentY: 0.5, Style: style, Color: props.Theme.BodyText,
				}
			}
			rowHeight = max(rowHeight, float32(math.Ceil(float64(cellHeight)))+cellPadV*2)
			prepared = append(prepared, preparedCell{widget: cellText, background: background})
		}
		cells := make([]woxwidget.Widget, 0, columns)
		for column, cell := range prepared {
			cells = append(cells, WoxTableGridCell(TableGridCellProps{
				Width: cellWidth, Height: rowHeight, Color: cell.background, Border: withAlpha(props.Theme.Border, 100),
				Trailing: column < columns-1, Bottom: rowIndex < len(table.rows)-1,
				Padding: woxwidget.Insets{Left: 8, Right: 8},
				Child:   woxwidget.Align{Width: cellWidthInner, Height: rowHeight, Vertical: 0.5, Child: cell.widget},
			}))
		}
		rows = append(rows, woxwidget.Flex{Axis: woxwidget.Horizontal, Children: cells})
		totalHeight += rowHeight
	}
	return WoxTableGridFrame(width, totalHeight, withAlpha(props.Theme.Border, 100), woxwidget.ScrollView{
		Width: width, Height: totalHeight, ContentWidth: contentWidth, Horizontal: true,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
	})
}

// markdownCustomBlockFallbackWidget renders fallback text (or the slot key) when no custom slot widget is supplied.
func markdownCustomBlockFallbackWidget(key, fallback string, props MarkdownProps, width float32, textIndex *int) woxwidget.Widget {
	innerWidth := max(float32(0), width-20)
	fontSize := markdownFontSize(props)
	style := woxui.TextStyle{Size: fontSize}
	color := props.Theme.TextSecondary
	if color.A == 0 {
		color = withAlpha(props.Theme.BodyText, 180)
	}
	text := fallback
	if strings.TrimSpace(text) == "" {
		text = "[" + key + "]"
	}
	var content woxwidget.Widget
	if props.Window != nil && textIndex != nil {
		*textIndex++
		rich := []TextFieldRichRun{{Start: 0, End: utf8.RuneCountInString(text), Style: style, Color: color}}
		content = markdownSelectableText(*textIndex, fmt.Sprintf("%s-custom-%d", markdownSelectableID(props.ID), *textIndex), text, rich, nil, props, innerWidth, fontSize)
	} else {
		lineHeight := max(float32(16), fontSize+4)
		layout := woxwidget.LayoutTextBlock(props.Window, text, style, innerWidth, 0, lineHeight)
		content = woxwidget.TextBlock{Value: text, Width: innerWidth, Height: layout.Size.Height, Layout: &layout, Style: style, LineHeight: lineHeight, Color: color}
	}
	return woxwidget.Container{
		Width: width, Padding: woxwidget.UniformInsets(10), Radius: 6,
		Color: withAlpha(props.Theme.BodyText, 10), BorderColor: withAlpha(props.Theme.Border, 90), BorderWidth: 1,
		Child: content,
	}
}

// Reserve enough height before decoding so the following image does not briefly enter
// the viewport and start loading while this image still has an unknown aspect.
const markdownImagePlaceholderHeight float32 = 256

// markdownImageWidget loads a picture only while its slot is in the scroll viewport.
// Off-screen changelog and note images stay out of the decoded cache, so they cannot
// evict the picture currently on screen and collapse the page back to a URL line.
func markdownImageWidget(block markdownBlock, props MarkdownProps, width float32, linkIndex *int) woxwidget.Widget {
	*linkIndex++
	ordinal := *linkIndex
	return woxwidget.ViewportSlot{
		Key: woxwidget.Key(fmt.Sprintf("%s-image-%d", props.ID, ordinal)),
		// Markdown screenshots are large; load them only when they reach the viewport.
		Overscan: -1,
		Release: func() {
			if props.ReleaseImage != nil {
				props.ReleaseImage(block.image)
			}
		},
		Build: func(visible bool, aspect float32) (woxwidget.Widget, float32) {
			return markdownImageFrame(block, props, width, visible, aspect, ordinal)
		},
	}
}

// markdownImageFrame paints one Markdown image. A positive return aspect is width/height.
func markdownImageFrame(block markdownBlock, props MarkdownProps, width float32, visible bool, aspect float32, ordinal int) (woxwidget.Widget, float32) {
	image, imageError := (*woxui.Image)(nil), ""
	if visible && props.ResolveImage != nil {
		image, imageError = props.ResolveImage(block.image)
	}
	if image == nil {
		height := markdownImagePlaceholderHeight
		if aspect > 0 {
			height = max(float32(1), width/aspect)
		}
		if imageError != "" {
			return woxwidget.Container{Width: width, Height: max(height, float32(60)), Padding: woxwidget.UniformInsets(10), Color: withAlpha(props.Theme.BodyText, 10), Child: woxwidget.TextBlock{
				Value: imageError, Width: max(float32(0), width-20), Height: 40, MaxLines: 2, Style: woxui.TextStyle{Size: 12}, Color: props.Theme.BodyText,
			}}, 0
		}
		if visible && props.ImageDownloading != nil && props.ImageDownloading(block.image) {
			return markdownImageDownloadingPlaceholder(width, height, props.DownloadingImageLabel, props.Theme), 0
		}
		return woxwidget.Container{Width: width, Height: height, Color: withAlpha(props.Theme.BodyText, 10)}, 0
	}
	if image.Width <= 0 || image.Height <= 0 {
		return woxwidget.Container{Width: width, Height: 32, Child: woxwidget.Text{Value: "Invalid Markdown image", Style: woxui.TextStyle{Size: 12}, Color: props.Theme.Error}}, 0
	}
	availableWidth := max(float32(1), width)
	scale := availableWidth / float32(image.Width)
	drawWidth := float32(image.Width) * scale
	drawHeight := float32(image.Height) * scale
	nextAspect := float32(image.Width) / float32(image.Height)
	content := woxwidget.Align{Width: width, Height: drawHeight, Horizontal: 0.5, Child: woxwidget.Image{Source: image, Width: drawWidth, Height: drawHeight}}
	if props.OnOpenImage == nil {
		return content, nextAspect
	}
	id := fmt.Sprintf("%s-image-%d", props.ID, ordinal)
	gesture := woxwidget.Gesture{ID: id, OnTap: func() { props.OnOpenImage(block.image) }, Child: content}
	label := block.imageLabel
	if label == "" {
		label = props.EnlargeImageLabel
	}
	return woxwidget.Semantics{
		Key: woxwidget.Key(id), AutomationID: id, Role: woxui.AccessibilityRoleImage, Label: label, Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
		OnAction: func(action woxui.AccessibilityAction, _ string) error {
			if action == woxui.AccessibilityActionActivate {
				props.OnOpenImage(block.image)
			}
			return nil
		},
		Child: WoxImageZoomHint(id, gesture, woxui.Rect{Width: width, Height: drawHeight}, props.Theme, props.EnlargeImageLabel),
	}, nextAspect
}

// markdownImageDownloadingPlaceholder renders a centered spinner and status label while cloud sync fetches an image.
func markdownImageDownloadingPlaceholder(width, height float32, label string, theme ControlTheme) woxwidget.Widget {
	color := theme.TextSecondary
	if color.A == 0 {
		color = withAlpha(theme.BodyText, 180)
	}
	if strings.TrimSpace(label) == "" {
		label = "Downloading..."
	}
	return woxwidget.Container{
		Width: width, Height: height, Radius: 6, Color: withAlpha(theme.BodyText, 10),
		Child: woxwidget.Align{
			Width: width, Height: height, Horizontal: 0.5, Vertical: 0.5,
			Child: woxwidget.Flex{
				Axis: woxwidget.Vertical, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					WoxLoadingIndicator(18, color),
					woxwidget.Text{Value: label, Style: woxui.TextStyle{Size: 12}, Color: color},
				},
			},
		},
	}
}

// MarkdownSelection retains one answer's text selection while its Markdown widgets rebuild.
type MarkdownSelection struct {
	fields   []*markdownSelectionField
	byID     map[string]*markdownSelectionField
	anchor   *markdownSelectionField
	anchorAt int
	focus    *markdownSelectionField
	dragging bool
}

type markdownSelectionField struct {
	owner      *MarkdownSelection
	value      string
	index      int
	bounds     woxui.Rect
	padding    woxwidget.Insets
	hitTest    func(woxui.Point) int
	controller *woxwidget.TextEditingController
}

// Reset starts a new widget build without discarding controllers or the active range.
func (s *MarkdownSelection) Reset() {
	s.fields = s.fields[:0]
}

// field keeps each text controller stable while the answer is re-rendered during streaming.
func (s *MarkdownSelection) field(id, value string) *markdownSelectionField {
	if s.byID == nil {
		s.byID = make(map[string]*markdownSelectionField)
	}
	f := s.byID[id]
	if f == nil {
		f = &markdownSelectionField{owner: s, controller: woxwidget.NewTextEditingController(value)}
		s.byID[id] = f
	} else if f.value != value {
		f.controller.SetText(value, false)
	}
	f.value = value
	f.index = len(s.fields)
	f.bounds = woxui.Rect{}
	s.fields = append(s.fields, f)
	return f
}

// selectField clears sibling ranges when a click or keyboard action selects within one field.
func (s *MarkdownSelection) selectField(field *markdownSelectionField, offset int) {
	for _, other := range s.fields {
		if other != field {
			other.controller.SetCaret(0)
		}
	}
	s.anchor, s.focus, s.anchorAt = field, field, offset
	s.dragging = false
}

// extend maps the pointer to the nearest rendered field and fills the intervening range.
func (s *MarkdownSelection) extend(position woxui.Point) {
	if !s.dragging || s.anchor == nil || len(s.fields) == 0 {
		return
	}
	var target *markdownSelectionField
	best := float32(1e30)
	for _, field := range s.fields {
		if field.hitTest == nil || field.bounds.Width <= 0 || field.bounds.Height <= 0 {
			continue
		}
		dx := max(field.bounds.X-position.X, float32(0), position.X-field.bounds.X-field.bounds.Width)
		dy := max(field.bounds.Y-position.Y, float32(0), position.Y-field.bounds.Y-field.bounds.Height)
		distance := dx*dx + dy*dy
		if distance < best {
			best, target = distance, field
		}
	}
	if target == nil {
		return
	}
	point := woxui.Point{X: position.X - target.bounds.X + target.padding.Left, Y: position.Y - target.bounds.Y + target.padding.Top}
	focusAt := target.hitTest(point)
	if s.focus == target && target.controller.State().Selection.Focus == focusAt {
		return
	}
	s.extendTo(target, focusAt)
}

// extendTo updates the selection range from the retained anchor field to focusAt inside target.
func (s *MarkdownSelection) extendTo(target *markdownSelectionField, focusAt int) {
	if s.anchor == nil || target == nil {
		return
	}
	s.focus = target
	for _, field := range s.fields {
		switch {
		case field == s.anchor && field == target:
			field.controller.SetSelection(s.anchorAt, focusAt)
		case field == s.anchor && field.index < target.index:
			field.controller.SetSelection(s.anchorAt, utf8.RuneCountInString(field.value))
		case field == s.anchor:
			field.controller.SetSelection(s.anchorAt, 0)
		case field == target && field.index > s.anchor.index:
			field.controller.SetSelection(0, focusAt)
		case field == target:
			field.controller.SetSelection(utf8.RuneCountInString(field.value), focusAt)
		case field.index > min(s.anchor.index, target.index) && field.index < max(s.anchor.index, target.index):
			field.controller.SelectAll()
		default:
			field.controller.SetCaret(0)
		}
	}
}

// SelectedText returns the selected plain text in document order for the clipboard.
func (s *MarkdownSelection) SelectedText() string {
	if s.anchor == nil || s.focus == nil {
		return ""
	}
	parts := make([]string, 0, max(s.focus.index, s.anchor.index)-min(s.focus.index, s.anchor.index)+1)
	for index := min(s.anchor.index, s.focus.index); index <= max(s.anchor.index, s.focus.index) && index < len(s.fields); index++ {
		parts = append(parts, s.fields[index].controller.SelectedText())
	}
	return strings.Join(parts, "\n")
}

// List markers and quotation bars follow the first strong character across inline styles.
func markdownLeadingRTL(blocks []markdownBlock) bool {
	return markdownLeadingDirection(blocks).IsRtl()
}

// A neutral subtree leaves the direction open for its following siblings.
func markdownLeadingDirection(blocks []markdownBlock) fribidi.CharType {
	for _, block := range blocks {
		for _, run := range block.runs {
			for _, r := range run.text {
				if direction := fribidi.GetBidiType(r); direction.IsLetter() {
					return direction
				}
			}
		}
		if direction := markdownLeadingDirection(block.children); direction != fribidi.ON {
			return direction
		}
		for _, item := range block.items {
			if direction := markdownLeadingDirection(item.blocks); direction != fribidi.ON {
				return direction
			}
		}
	}
	return fribidi.ON
}
