package markdowneditor

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/util/markdowndoc"
)

func (c *Session) ReplaceTable(block int, table markdowndoc.Table) {
	c.RememberDocumentUndo(c.Document, true)
	c.Document = woxcomponent.ReplaceMarkdownTable(c.Document, block, &table)
	c.edited()
}

func (c *Session) FocusTableCell(block, row, column int) {
	c.DocumentSelected = false
	c.FocusedTableBlock, c.FocusedTableRow, c.FocusedTableCol = block, row, column
	c.FocusedImageBlock = -1
	c.FocusedFileBlock = -1
	c.FocusedCustomBlock = -1
	c.invalidate()
}

func (c *Session) OnTableKey(block, row, column int, event woxui.KeyEvent) bool {
	if !event.Down || event.Composing || block < 0 || block >= len(c.Document.Blocks) || c.Document.Blocks[block].Table == nil {
		return false
	}
	table := *c.Document.Blocks[block].Table
	switch event.Key {
	case woxui.KeyTab:
		delta := 1
		if event.Modifiers&woxui.KeyModifierShift != 0 {
			delta = -1
		}
		nextRow, nextCol, ok := woxcomponent.NextMarkdownTableCell(table, row, column, 0, delta)
		if ok {
			c.FocusTableCell(block, nextRow, nextCol)
			return true
		}
		c.FocusedTableBlock = -1
		c.EditorFocus.RequestFocus()
		c.invalidate()
		return true
	case woxui.KeyEnter:
		nextRow, nextCol, ok := woxcomponent.NextMarkdownTableCell(table, row, column, 1, 0)
		if !ok {
			c.RememberDocumentUndo(c.Document, false)
			c.Document = woxcomponent.InsertMarkdownTableRow(c.Document, block, row)
			c.FocusTableCell(block, row+1, column)
			c.Reproject(false)
			return true
		}
		c.FocusTableCell(block, nextRow, nextCol)
		return true
	case woxui.KeyArrowUp:
		if row == 0 {
			c.FocusedTableBlock = -1
			c.EditorFocus.RequestFocus()
			c.invalidate()
			return true
		}
		c.FocusTableCell(block, row-1, column)
		return true
	case woxui.KeyArrowDown:
		if row+1 >= len(table.Rows) {
			c.FocusedTableBlock = -1
			c.EditorFocus.RequestFocus()
			c.invalidate()
			return true
		}
		c.FocusTableCell(block, row+1, column)
		return true
	default:
		return false
	}
}

func (c *Session) InsertTableRow() {
	c.TableInsertRow(c.FocusedTableBlock)
}

func (c *Session) InsertTableColumn() {
	c.TableInsertColumn(c.FocusedTableBlock)
}

func (c *Session) DeleteTableRow() {
	c.TableDeleteRow(c.FocusedTableBlock)
}

func (c *Session) DeleteTableColumn() {
	c.TableDeleteColumn(c.FocusedTableBlock)
}

func (c *Session) DeleteFocusedTable() {
	c.TableDelete(c.FocusedTableBlock)
}

func (c *Session) TableInsertRow(block int) {
	row, column, ok := c.tableActionTarget(block)
	if !ok {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = woxcomponent.InsertMarkdownTableRow(c.Document, block, row)
	c.FocusTableCell(block, row+1, column)
	c.Reproject(false)
}

func (c *Session) TableInsertColumn(block int) {
	row, column, ok := c.tableActionTarget(block)
	if !ok {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = woxcomponent.InsertMarkdownTableColumn(c.Document, block, column)
	c.FocusTableCell(block, row, column+1)
	c.Reproject(false)
}

func (c *Session) TableDeleteRow(block int) {
	row, column, ok := c.tableActionTarget(block)
	if !ok {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = woxcomponent.DeleteMarkdownTableRow(c.Document, block, row)
	if table := c.Document.Blocks[block].Table; table != nil {
		c.FocusTableCell(block, min(row, len(table.Rows)-1), column)
	}
	c.Reproject(false)
}

func (c *Session) TableDeleteColumn(block int) {
	row, column, ok := c.tableActionTarget(block)
	if !ok {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = woxcomponent.DeleteMarkdownTableColumn(c.Document, block, column)
	if table := c.Document.Blocks[block].Table; table != nil {
		c.FocusTableCell(block, row, min(column, TableColumnCount(*table)-1))
	}
	c.Reproject(false)
}

// markdownSegmentTouchesImage reports empty caret gaps that must stay so typing can land beside an image or file card.
func markdownSegmentTouchesImage(document markdowndoc.Document, segment woxcomponent.MarkdownDocumentSegment) bool {
	if segment.Start > 0 && segment.Start <= len(document.Blocks) {
		prev := document.Blocks[segment.Start-1].Type
		if prev == markdowndoc.BlockImage || prev == markdowndoc.BlockFile || prev == markdowndoc.BlockCustom {
			return true
		}
	}
	if segment.End < len(document.Blocks) {
		next := document.Blocks[segment.End].Type
		return next == markdowndoc.BlockImage || next == markdowndoc.BlockFile || next == markdowndoc.BlockCustom
	}
	return false
}

// deleteEmptyTextSegment removes a blank paragraph so Backspace can close the gap between tables.
func (c *Session) DeleteEmptyTextSegment(segmentStart int) bool {
	if c.ReadOnly {
		return false
	}
	segment := woxcomponent.MarkdownSegmentAtBlock(c.Document, segmentStart)
	if markdownSegmentTouchesImage(c.Document, segment) {
		return false
	}
	updated, ok := woxcomponent.RemoveEmptyMarkdownSegment(c.Document, segment)
	if !ok {
		return false
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = updated
	if prev := segment.Start - 1; prev >= 0 && prev < len(c.Document.Blocks) && c.Document.Blocks[prev].Type == markdowndoc.BlockTable {
		row := 0
		if table := c.Document.Blocks[prev].Table; table != nil && len(table.Rows) > 0 {
			row = len(table.Rows) - 1
		}
		c.FocusTableCell(prev, row, 0)
	} else {
		c.FocusedTableBlock = -1
		if c.EditorFocus != nil {
			c.EditorFocus.RequestFocus()
		}
	}
	c.Reproject(true)
	return true
}

func (c *Session) TableDelete(block int) {
	if block < 0 || block >= len(c.Document.Blocks) || c.Document.Blocks[block].Table == nil {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = woxcomponent.DeleteMarkdownTable(c.Document, block)
	c.FocusedTableBlock = -1
	c.Reproject(false)
}

func (c *Session) tableActionTarget(block int) (int, int, bool) {
	if block < 0 || block >= len(c.Document.Blocks) || c.Document.Blocks[block].Table == nil {
		return 0, 0, false
	}
	table := *c.Document.Blocks[block].Table
	row, column := len(table.Rows)-1, 0
	if columns := TableColumnCount(table); columns > 0 {
		column = columns - 1
	}
	if c.FocusedTableBlock == block {
		row, column = c.FocusedTableRow, c.FocusedTableCol
	}
	return row, column, true
}

func TableColumnCount(table markdowndoc.Table) int {
	columns := 1
	for _, row := range table.Rows {
		columns = max(columns, len(row))
	}
	return columns
}
