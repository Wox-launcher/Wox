package markdowneditor

import (
	"strings"
	"unicode/utf8"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/util/markdowndoc"
)

// alignMarkdownOffset maps a caret from live source onto canonical ToMarkdown text.
func alignMarkdownOffset(source, canonical string, offset int) int {
	limit := utf8.RuneCountInString(canonical)
	if source == canonical {
		return min(limit, max(0, offset))
	}
	runes := []rune(source)
	if offset < 0 {
		offset = 0
	}
	if offset > len(runes) {
		offset = len(runes)
	}
	start := max(0, offset-16)
	needle := string(runes[start:offset])
	guess := 0
	if len(runes) > 0 && limit > 0 {
		guess = offset * limit / len(runes)
	}
	if needle == "" {
		return min(guess, limit)
	}
	if index := strings.LastIndex(canonical, needle); index >= 0 {
		return min(limit, utf8.RuneCountInString(canonical[:index])+utf8.RuneCountInString(needle))
	}
	return min(guess, limit)
}

// markdownPreviewSelectionToMarkdown maps a preview caret onto the raw Markdown source.
func markdownPreviewSelectionToMarkdown(document markdowndoc.Document, ranges []woxcomponent.MarkdownBlockRange, selection woxui.TextSelection, imageBlock, fileBlock, customBlock, tableBlock int, mapped markdowndoc.MarkdownCaretMap) woxui.TextSelection {
	limit := utf8.RuneCountInString(mapped.Markdown)
	return woxui.TextSelection{
		Anchor: markdownPreviewOffsetToMarkdown(document, ranges, selection.Anchor, imageBlock, fileBlock, customBlock, tableBlock, mapped, limit),
		Focus:  markdownPreviewOffsetToMarkdown(document, ranges, selection.Focus, imageBlock, fileBlock, customBlock, tableBlock, mapped, limit),
	}
}

// markdownPreviewOffsetToMarkdown maps one preview rune offset onto Markdown.
func markdownPreviewOffsetToMarkdown(document markdowndoc.Document, ranges []woxcomponent.MarkdownBlockRange, offset, imageBlock, fileBlock, customBlock, tableBlock int, mapped markdowndoc.MarkdownCaretMap, limit int) int {
	block := imageBlock
	if block < 0 {
		block = fileBlock
	}
	if block < 0 {
		block = customBlock
	}
	if block < 0 {
		block = tableBlock
	}
	textOff := 0
	if block < 0 {
		block = woxcomponent.MarkdownBlockAt(ranges, offset)
		for _, item := range ranges {
			if item.Block == block {
				textOff = max(0, offset-item.TextStart)
				break
			}
		}
	}
	for _, span := range mapped.Blocks {
		if span.Index != block {
			continue
		}
		if block >= 0 && block < len(document.Blocks) {
			textOff = markdowndoc.MarkdownSourceOffset(document.Blocks[block], textOff)
		}
		return min(limit, max(span.Start, span.TextStart+textOff))
	}
	return min(limit, max(0, offset))
}

// markdownCaretTarget finds the preview block and intra-block offset for a Markdown caret.
func markdownCaretTarget(document markdowndoc.Document, mapped markdowndoc.MarkdownCaretMap, offset int) (block, imageBlock, fileBlock, customBlock, tableBlock, textOff int) {
	span := markdownDocBlockAt(mapped, offset)
	block = span.Index
	if block < 0 || block >= len(document.Blocks) {
		return 0, -1, -1, -1, -1, 0
	}
	textOff = markdowndoc.MarkdownTextOffset(document.Blocks[block], max(0, offset-span.TextStart))
	switch document.Blocks[block].Type {
	case markdowndoc.BlockImage:
		return block, block, -1, -1, -1, 0
	case markdowndoc.BlockFile:
		return block, -1, block, -1, -1, 0
	case markdowndoc.BlockCustom:
		return block, -1, -1, block, -1, 0
	case markdowndoc.BlockTable:
		return block, -1, -1, -1, block, 0
	default:
		return block, -1, -1, -1, -1, textOff
	}
}

// markdownDocBlockAt returns the Markdown span that contains offset.
func markdownDocBlockAt(mapped markdowndoc.MarkdownCaretMap, offset int) markdowndoc.MarkdownCaretBlock {
	for _, block := range mapped.Blocks {
		if offset <= block.End {
			return block
		}
	}
	if len(mapped.Blocks) == 0 {
		return markdowndoc.MarkdownCaretBlock{}
	}
	return mapped.Blocks[len(mapped.Blocks)-1]
}

// markdownPreviewOffsetForBlock converts a block-local text offset into the preview field.
func markdownPreviewOffsetForBlock(ranges []woxcomponent.MarkdownBlockRange, block, textOff int) int {
	for _, item := range ranges {
		if item.Block != block {
			continue
		}
		return min(item.End, max(item.TextStart, item.TextStart+textOff))
	}
	if len(ranges) == 0 {
		return 0
	}
	return ranges[len(ranges)-1].End
}

// markdownSegmentForCaretBlock picks the editable text run that should own a restored caret.
func markdownSegmentForCaretBlock(document markdowndoc.Document, block int) woxcomponent.MarkdownDocumentSegment {
	segment := woxcomponent.MarkdownSegmentAtBlock(document, block)
	if !segment.Structural() {
		return segment
	}
	for _, candidate := range woxcomponent.MarkdownDocumentSegments(document) {
		if !candidate.Structural() {
			return candidate
		}
	}
	return segment
}
