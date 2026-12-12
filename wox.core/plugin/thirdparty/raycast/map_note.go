package raycast

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"wox/util/markdowndoc"
)

type rayNoteNode struct {
	Type    string        `json:"type"`
	Text    string        `json:"text"`
	Attrs   rayNoteAttrs  `json:"attrs"`
	Marks   []rayNoteMark `json:"marks"`
	Content []rayNoteNode `json:"content"`
}

type rayNoteAttrs struct {
	Level   float64 `json:"level"`
	Kind    string  `json:"kind"`
	Checked bool    `json:"checked"`
}

type rayNoteMark struct {
	Type  string `json:"type"`
	Attrs struct {
		Href string `json:"href"`
	} `json:"attrs"`
}

// mapNoteRows keeps notes whose document has visible text. The text field is only a preview.
func mapNoteRows(payload Payload) []mappedNote {
	var rows []mappedNote
	for index, note := range payload.Notes.Notes {
		document, ok := rayNoteDocument(note)
		if !ok {
			continue
		}
		title, body := noteSnapshotText(document)
		row := mappedNote{
			id: "note:" + strconv.Itoa(index), sourceID: strings.TrimSpace(note.ID),
			title: title, body: body, detail: trimPreview(body), document: document, selectable: true,
		}
		rows = append(rows, row)
	}
	return rows
}

func noteFingerprint(sourceID, title, body string) string {
	return snippetFingerprint(sourceID, title, body, "", false)
}

// rayNoteDocument maps one Raycast note onto the Wox note block model.
func rayNoteDocument(note Note) (markdowndoc.Document, bool) {
	blocks := rayNoteBlocksFromRaw(note.RawContent)
	if len(blocks) == 0 && strings.TrimSpace(note.Text) != "" {
		blocks = []markdowndoc.Block{{
			Type: markdowndoc.BlockParagraph, Text: strings.ReplaceAll(note.Text, "\r\n", "\n"),
		}}
	}
	blocks = ensureRayNoteTitle(blocks, note.Title)
	document := markdowndoc.Document{Version: markdowndoc.Version, Blocks: blocks}
	if rayNoteTitle(document) == "" {
		return markdowndoc.Document{}, false
	}
	return document, true
}

func rayNoteBlocksFromRaw(raw json.RawMessage) []markdowndoc.Block {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var node rayNoteNode
	if json.Unmarshal(raw, &node) != nil {
		return nil
	}
	return rayNoteBlocks(node, 0)
}

func ensureRayNoteTitle(blocks []markdowndoc.Block, title string) []markdowndoc.Block {
	title = strings.TrimSpace(title)
	if title == "" || len(blocks) == 0 {
		return blocks
	}
	if rayNoteTitle(markdowndoc.Document{Blocks: blocks}) == title {
		return blocks
	}
	return append([]markdowndoc.Block{{Type: markdowndoc.BlockParagraph, Text: title}}, blocks...)
}

func rayNoteBlocks(node rayNoteNode, indent int) []markdowndoc.Block {
	switch node.Type {
	case "", "doc":
		return rayNoteChildren(node, indent)
	case "paragraph":
		return rayVisibleBlocks(rayInlineBlock(node, markdowndoc.BlockParagraph))
	case "heading":
		return rayVisibleBlocks(rayInlineBlock(node, rayHeadingType(node.Attrs.Level)))
	case "blockquote":
		var blocks []markdowndoc.Block
		for _, child := range node.Content {
			for _, block := range rayNoteBlocks(child, indent) {
				if block.Type == markdowndoc.BlockParagraph {
					block.Type = markdowndoc.BlockQuote
				}
				blocks = append(blocks, block)
			}
		}
		return blocks
	case "horizontalRule":
		return []markdowndoc.Block{{Type: markdowndoc.BlockDivider}}
	case "list":
		return rayListBlocks(node, indent)
	case "codeBlock":
		return rayVisibleBlocks(rayInlineBlock(node, markdowndoc.BlockCode))
	default:
		return rayNoteChildren(node, indent)
	}
}

func rayNoteChildren(node rayNoteNode, indent int) []markdowndoc.Block {
	var blocks []markdowndoc.Block
	for _, child := range node.Content {
		blocks = append(blocks, rayNoteBlocks(child, indent)...)
	}
	return blocks
}

func rayListBlocks(node rayNoteNode, indent int) []markdowndoc.Block {
	if indent < 0 {
		indent = 0
	}
	if indent > markdowndoc.MaximumIndent {
		indent = markdowndoc.MaximumIndent
	}
	listType := markdowndoc.BlockBullet
	switch node.Attrs.Kind {
	case "ordered":
		listType = markdowndoc.BlockOrdered
	case "task":
		listType = markdowndoc.BlockTask
	}
	if node.Attrs.Checked && listType == markdowndoc.BlockBullet {
		listType = markdowndoc.BlockTask
	}
	var blocks []markdowndoc.Block
	claimed := false
	for _, child := range node.Content {
		if child.Type == "list" {
			blocks = append(blocks, rayListBlocks(child, indent+1)...)
			continue
		}
		for _, block := range rayNoteBlocks(child, indent) {
			if !claimed && block.Type == markdowndoc.BlockParagraph && strings.TrimSpace(block.Text) != "" {
				block.Type = listType
				block.Indent = indent
				block.Checked = listType == markdowndoc.BlockTask && node.Attrs.Checked
				claimed = true
			}
			blocks = append(blocks, block)
		}
	}
	return blocks
}

func rayVisibleBlocks(block markdowndoc.Block) []markdowndoc.Block {
	if block.Type != markdowndoc.BlockDivider && strings.TrimSpace(block.Text) == "" {
		return nil
	}
	return []markdowndoc.Block{block}
}

func rayHeadingType(level float64) markdowndoc.BlockType {
	switch int(level) {
	case 1:
		return markdowndoc.BlockHeading1
	case 2:
		return markdowndoc.BlockHeading2
	case 0:
		return markdowndoc.BlockHeading1
	default:
		return markdowndoc.BlockHeading3
	}
}

func rayInlineBlock(node rayNoteNode, kind markdowndoc.BlockType) markdowndoc.Block {
	block := markdowndoc.Block{Type: kind}
	var walk func(rayNoteNode)
	walk = func(node rayNoteNode) {
		switch node.Type {
		case "text":
			rayAppendText(&block, node.Text, node.Marks)
		case "hardBreak":
			rayAppendText(&block, "\n", nil)
		default:
			for _, child := range node.Content {
				walk(child)
			}
		}
	}
	for _, child := range node.Content {
		walk(child)
	}
	return block
}

func rayAppendText(block *markdowndoc.Block, text string, marks []rayNoteMark) {
	if text == "" {
		return
	}
	start := utf8.RuneCountInString(block.Text)
	block.Text += text
	end := start + utf8.RuneCountInString(text)
	span := markdowndoc.Span{Start: start, End: end}
	styled := false
	for _, mark := range marks {
		switch mark.Type {
		case "bold", "strong":
			span.Bold = true
			styled = true
		case "italic", "em":
			span.Italic = true
			styled = true
		case "underline":
			span.Underline = true
			styled = true
		case "strike", "strikethrough":
			span.Strike = true
			styled = true
		case "code":
			span.Code = true
			styled = true
		case "link":
			if href := rayNoteLink(mark.Attrs.Href); href != "" {
				span.Link = href
				styled = true
			}
		}
	}
	if styled {
		block.Spans = append(block.Spans, span)
	}
}

func rayNoteLink(href string) string {
	parsed, err := url.Parse(strings.TrimSpace(href))
	if err != nil || parsed.Scheme == "" {
		return ""
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "mailto":
		return parsed.String()
	default:
		return ""
	}
}

// noteSnapshotText matches the plain text a stored note reports back on the next import.
func noteSnapshotText(document markdowndoc.Document) (title, body string) {
	title = rayNoteTitle(document)
	body = strings.Trim(strings.TrimPrefix(rayNotePlain(document), title), "\n")
	return title, body
}

func rayNoteTitle(document markdowndoc.Document) string {
	for _, block := range document.Blocks {
		line := strings.TrimSpace(strings.SplitN(block.Text, "\n", 2)[0])
		if line != "" {
			return line
		}
	}
	return ""
}

func rayNotePlain(document markdowndoc.Document) string {
	lines := make([]string, 0, len(document.Blocks))
	ordered := 1
	for _, block := range document.Blocks {
		prefix := ""
		switch block.Type {
		case markdowndoc.BlockBullet:
			prefix = "• "
		case markdowndoc.BlockOrdered:
			prefix = strconv.Itoa(ordered) + ". "
			ordered++
		case markdowndoc.BlockTask:
			if block.Checked {
				prefix = "☑ "
			} else {
				prefix = "☐ "
			}
		case markdowndoc.BlockQuote:
			prefix = "> "
		case markdowndoc.BlockDivider:
			lines = append(lines, "────────")
			continue
		default:
			ordered = 1
		}
		if block.Type == markdowndoc.BlockBullet || block.Type == markdowndoc.BlockOrdered || block.Type == markdowndoc.BlockTask {
			prefix = strings.Repeat("    ", block.Indent) + prefix
		}
		if prefix == "" && strings.TrimSpace(block.Text) == "" {
			continue
		}
		lines = append(lines, prefix+block.Text)
	}
	return strings.Join(lines, "\n")
}
