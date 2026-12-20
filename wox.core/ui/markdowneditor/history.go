package markdowneditor

import (
	"time"
	"unicode/utf8"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/util/markdowndoc"
)

// rememberDocumentUndo keeps bounded document snapshots and coalesces adjacent typing.
func (c *Session) RememberDocumentUndo(document markdowndoc.Document, coalesce bool) {
	if coalesce && len(c.undoDocuments) > 0 {
		return
	}
	if !coalesce {
		c.lastTextEdit = time.Time{}
	}
	if len(c.undoDocuments) >= 100 {
		copy(c.undoDocuments, c.undoDocuments[1:])
		c.undoDocuments = c.undoDocuments[:99]
	}
	c.undoDocuments = append(c.undoDocuments, markdownUndoEntry{
		Document:         woxcomponent.CloneMarkdownDocument(document),
		Selection:        c.Selection,
		segment:          c.ActiveTextSegment,
		tableBlock:       c.FocusedTableBlock,
		imageBlock:       c.FocusedImageBlock,
		fileBlock:        c.FocusedFileBlock,
		customBlock:      c.FocusedCustomBlock,
		DocumentSelected: c.DocumentSelected,
	})
	c.redoDocuments = nil
}

// liveUndoEntry captures the current document and caret for the opposite history stack.
func (c *Session) liveUndoEntry() markdownUndoEntry {
	return markdownUndoEntry{
		Document:         woxcomponent.CloneMarkdownDocument(c.Document),
		Selection:        c.Editor.State().Selection,
		segment:          c.ActiveTextSegment,
		tableBlock:       c.FocusedTableBlock,
		imageBlock:       c.FocusedImageBlock,
		fileBlock:        c.FocusedFileBlock,
		customBlock:      c.FocusedCustomBlock,
		DocumentSelected: c.DocumentSelected,
	}
}

func (c *Session) UndoDocument() bool {
	if len(c.undoDocuments) == 0 || c.ReadOnly {
		return true
	}
	previous := c.undoDocuments[len(c.undoDocuments)-1]
	c.undoDocuments = c.undoDocuments[:len(c.undoDocuments)-1]
	c.redoDocuments = append(c.redoDocuments, c.liveUndoEntry())
	c.applyUndoEntry(previous)
	return true
}

func (c *Session) RedoDocument() bool {
	if len(c.redoDocuments) == 0 || c.ReadOnly {
		return true
	}
	next := c.redoDocuments[len(c.redoDocuments)-1]
	c.redoDocuments = c.redoDocuments[:len(c.redoDocuments)-1]
	c.undoDocuments = append(c.undoDocuments, c.liveUndoEntry())
	c.applyUndoEntry(next)
	return true
}

// applyUndoEntry restores a snapshot and the caret that belonged to that version.
func (c *Session) applyUndoEntry(entry markdownUndoEntry) {
	c.Document = entry.Document
	c.ActiveTextSegment = entry.segment
	c.FocusedTableBlock = entry.tableBlock
	c.FocusedImageBlock = entry.imageBlock
	c.FocusedFileBlock = entry.fileBlock
	c.FocusedCustomBlock = entry.customBlock
	if c.FocusedCustomBlock >= len(c.Document.Blocks) || (c.FocusedCustomBlock >= 0 && c.Document.Blocks[c.FocusedCustomBlock].Type != markdowndoc.BlockCustom) {
		c.FocusedCustomBlock = -1
	}
	c.DocumentSelected = entry.DocumentSelected
	c.lastTextEdit = time.Time{}
	c.syncEditorAfterDocumentChange(entry.Selection)
	if c.DocumentSelected {
		c.FocusedImageBlock = -1
		c.FocusedFileBlock = -1
		c.FocusedCustomBlock = -1
		c.FocusedTableBlock = -1
		c.Editor.SelectAll()
		c.Selection = c.Editor.State().Selection
	}
}

// syncEditorAfterDocumentChange refreshes the visible editor after undo or redo.
func (c *Session) syncEditorAfterDocumentChange(selection woxui.TextSelection) {
	if c.MarkdownView {
		value := markdowndoc.ToMarkdown(c.Document)
		c.Editor.SetText(value, false)
		c.RichRuns, c.BlockRanges = nil, nil
		c.setEditorSelection(selection, utf8.RuneCountInString(value))
		c.edited()
		return
	}
	value, runs, ranges := c.ProjectActiveText()
	c.RichRuns, c.BlockRanges = runs, ranges
	c.Editor.SetText(value, false)
	c.setEditorSelection(selection, utf8.RuneCountInString(value))
	c.Selection = c.Editor.State().Selection
	c.edited()
}

// setEditorSelection clamps a restored caret onto the current editor text.
func (c *Session) setEditorSelection(selection woxui.TextSelection, limit int) {
	c.Editor.SetSelection(min(max(0, selection.Anchor), limit), min(max(0, selection.Focus), limit))
	c.Selection = c.Editor.State().Selection
}
