package component

import (
	"fmt"
	"slices"

	"github.com/google/uuid"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/markdowndoc"
)

const (
	markdownTableCellHeight           = float32(32)
	markdownTableMinCell              = float32(120)
	markdownFloatingToolbarGap        = float32(6)
	markdownFloatingToolbarButtonSize = float32(26)
)

// MarkdownTableActionLabels holds already-translated table structure commands.
type MarkdownTableActionLabels struct {
	InsertRow, InsertColumn, DeleteRow, DeleteColumn, DeleteTable string
}

// MarkdownTableActions exposes structure commands above the grid while the caret is inside the table.
type MarkdownTableActions struct {
	Labels         MarkdownTableActionLabels
	OnInsertRow    func()
	OnInsertColumn func()
	OnDeleteRow    func()
	OnDeleteColumn func()
	OnDeleteTable  func()
	OnHover        func(inside bool, label string, bounds woxui.Rect)
}

// markdownTableCellPadding is a non-zero inset so WoxTextField does not apply form-field defaults.
var markdownTableCellPadding = woxwidget.Insets{Top: 2, Bottom: 2}

// MarkdownTableProps describes one editable Markdown table block.
type MarkdownTableProps struct {
	FindQuery         string
	FindTarget        *MarkdownFindTarget
	ID                string
	Block             int
	Table             markdowndoc.Table
	Width             float32
	ReadOnly          bool
	Theme             ControlTheme
	Window            *woxui.Window
	Zoom              float32
	Style             woxui.TextStyle
	Focused           bool
	FocusRow          int
	FocusCol          int
	OnChange          func(markdowndoc.Table)
	OnFocus           func(row, column int)
	OnKey             func(row, column int, event woxui.KeyEvent) bool
	OnPaste           func(row, column int, value string) bool
	OnUndo            func() bool
	OnRedo            func() bool
	OnSelectAll       func() bool
	OnCopy            func() bool
	OnCut             func() bool
	Actions           MarkdownTableActions
	CustomLinkSchemes []string
	LinkStyles        []MarkdownLinkStyle
}

// WoxMarkdownTable builds an editable GFM table at document editor density.
func WoxMarkdownTable(props MarkdownTableProps) woxwidget.Widget {
	if len(props.Table.Rows) == 0 {
		return woxwidget.Container{Width: props.Width}
	}
	table := &props.Table
	columns := 1
	for _, row := range table.Rows {
		columns = max(columns, len(row))
	}
	cellWidth := max(markdownTableMinCell, props.Width/float32(columns))
	contentWidth := cellWidth * float32(columns)
	rows := make([]woxwidget.Widget, 0, len(table.Rows))
	for rowIndex, row := range table.Rows {
		cells := make([]woxwidget.Widget, 0, columns)
		for column := 0; column < columns; column++ {
			cell := markdowndoc.TableCell{}
			if column < len(row) {
				cell = row[column]
			}
			cells = append(cells, markdownTableCellField(props, *table, rowIndex, column, columns, cell, cellWidth))
		}
		rows = append(rows, woxwidget.Flex{Axis: woxwidget.Horizontal, Children: cells})
	}
	var visible *woxwidget.ScrollRange
	if target := props.FindTarget; target != nil && target.Block == props.Block {
		visible = &woxwidget.ScrollRange{Start: float32(target.Column) * cellWidth, End: float32(target.Column+1) * cellWidth}
	}
	gridHeight := float32(len(rows)) * markdownTableRowHeight(props.Zoom)
	grid := WoxTableGridFrame(props.Width, gridHeight, markdownTableBorder(props.Theme), woxwidget.ScrollView{
		Key: woxwidget.Key(props.ID + "-hscroll"), ID: props.ID + "-hscroll",
		Width: props.Width, Height: gridHeight, ContentWidth: contentWidth, Horizontal: true, KeepVisible: visible,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
	})
	return woxwidget.Semantics{
		Key: woxwidget.Key(props.ID), AutomationID: props.ID, Role: woxui.AccessibilityRoleGroup, Label: "Table",
		Child: grid,
	}
}

func markdownTableHasActions(props MarkdownTableProps) bool {
	return !props.ReadOnly && props.Actions.OnInsertRow != nil && props.Actions.OnInsertColumn != nil &&
		props.Actions.OnDeleteRow != nil && props.Actions.OnDeleteColumn != nil && props.Actions.OnDeleteTable != nil
}

func markdownTableBlockHeight(table markdowndoc.Table, zoom float32) float32 {
	return float32(max(1, len(table.Rows))) * markdownTableRowHeight(zoom)
}

// markdownFloatingToolbarCapsule frames contextual block actions in a compact floating pill.
func markdownFloatingToolbarCapsule(theme ControlTheme, leading []woxwidget.Widget, trailing woxwidget.Widget) woxwidget.Widget {
	background := theme.Surface
	if background.A == 0 {
		background = theme.InputBackground
	}
	if background.A == 0 {
		background = theme.Background
	}
	border := theme.Border
	if border.A == 0 {
		border = withAlpha(theme.TextSecondary, 90)
	}
	children := []woxwidget.Widget{
		woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 2, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: leading},
		woxwidget.Container{Width: 1, Height: 16, Color: border},
		trailing,
	}
	return woxwidget.Container{
		Floating: true, Color: background, BorderColor: border, BorderWidth: 1, Radius: 8,
		Padding: woxwidget.Insets{Left: 4, Right: 4, Top: 3, Bottom: 3},
		Child:   woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 4, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children},
	}
}

func markdownTableFloatingToolbar(props MarkdownTableProps) woxwidget.Widget {
	if !props.Focused || !markdownTableHasActions(props) {
		return nil
	}
	color := props.Theme.TextSecondary
	if color.A == 0 {
		color = props.Theme.BodyText
	}
	button := func(id, label string, action func()) woxwidget.Widget {
		buttonID := props.ID + "." + id
		btn := WoxIconButton(IconButtonProps{
			ID: buttonID, Label: label, Icon: FormatGlyph(id, 16, color),
			Width: markdownFloatingToolbarButtonSize, Height: markdownFloatingToolbarButtonSize, Radius: 5,
			HoverBackground: TitleBarAlpha(color, 20), FocusRingColor: props.Theme.Focus, OnTap: action,
			OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if props.Actions.OnHover != nil {
					props.Actions.OnHover(inside, label, bounds)
				}
			},
		})
		return WoxTooltip(TooltipProps{Key: woxwidget.Key(buttonID + "/hint"), Message: label, Theme: props.Theme, Child: btn})
	}
	labels := props.Actions.Labels
	leading := []woxwidget.Widget{
		button("table-insert-row", labels.InsertRow, props.Actions.OnInsertRow),
		button("table-insert-column", labels.InsertColumn, props.Actions.OnInsertColumn),
		button("table-delete-row", labels.DeleteRow, props.Actions.OnDeleteRow),
		button("table-delete-column", labels.DeleteColumn, props.Actions.OnDeleteColumn),
	}
	trailing := button("table-delete", labels.DeleteTable, props.Actions.OnDeleteTable)
	return markdownFloatingToolbarCapsule(props.Theme, leading, trailing)
}

func markdownTableCellField(props MarkdownTableProps, table markdowndoc.Table, row, column, columns int, cell markdowndoc.TableCell, width float32) woxwidget.Widget {
	background := woxui.Color{}
	weight := props.Style.Weight
	if row < table.HeaderRows {
		weight = woxui.FontWeightSemibold
		background = withAlpha(props.Theme.BodyText, 12)
	}
	focused := props.Focused && props.FocusRow == row && props.FocusCol == column
	runs := MarkdownFieldRuns(markdownTableCellRunsWithOptions(cell, woxui.TextStyle{Size: props.Style.Size, Weight: weight, Family: props.Style.Family}, MarkdownProjectionOptions{
		CustomLinkSchemes: props.CustomLinkSchemes,
		LinkStyles:        props.LinkStyles,
	}))
	rowIndex, colIndex := row, column
	cellHeight := markdownTableRowHeight(props.Zoom)
	lineHeight := markdownTableLineHeight(props.Zoom)
	return WoxTableGridCell(TableGridCellProps{
		Width: width, Height: cellHeight, Color: background, Border: markdownTableBorder(props.Theme),
		Trailing: column < columns-1, Bottom: row < len(table.Rows)-1,
		Padding: woxwidget.Insets{Left: 8, Right: 8},
		Child: WoxTextField(TextFieldProps{
			ID: fmt.Sprintf("%s.%d.%d", props.ID, row, column), Label: "Table cell",
			Find:  markdownFieldFind(props.FindQuery, props.FindTarget, props.Block, row, column),
			Width: max(float32(0), width-16), Height: cellHeight - 2, Padding: markdownTableCellPadding,
			Transparent: true, DisableHover: true,
			Style:    woxui.TextStyle{Size: props.Style.Size, Weight: weight, Family: props.Style.Family},
			RichRuns: runs, LineHeight: lineHeight, TextAlignmentY: 0.5,
			TextColor: props.Theme.BodyText, Value: cell.Text, Focused: focused, ReadOnly: props.ReadOnly,
			MaxLines: 1, Window: props.Window, Theme: props.Theme,
			OnFocusChange: func(hasFocus bool) {
				if hasFocus && props.OnFocus != nil {
					props.OnFocus(rowIndex, colIndex)
				}
			},
			OnChanged: func(value string) {
				if props.OnChange == nil {
					return
				}
				updated := table
				updated.Rows = append([][]markdowndoc.TableCell(nil), table.Rows...)
				if rowIndex < len(updated.Rows) {
					updated.Rows[rowIndex] = append([]markdowndoc.TableCell(nil), updated.Rows[rowIndex]...)
					if colIndex < len(updated.Rows[rowIndex]) {
						updated.Rows[rowIndex][colIndex].Text = value
					}
				}
				props.OnChange(updated)
			},
			OnKey: func(event woxui.KeyEvent) bool {
				if props.OnKey != nil {
					return props.OnKey(rowIndex, colIndex, event)
				}
				return false
			},
			OnPaste: func(value string) bool {
				if props.OnPaste != nil {
					return props.OnPaste(rowIndex, colIndex, value)
				}
				return false
			},
			OnUndo:      props.OnUndo,
			OnRedo:      props.OnRedo,
			OnSelectAll: props.OnSelectAll,
			OnCopy:      props.OnCopy,
			OnCut:       props.OnCut,
		}),
	})
}

func markdownTableCellRuns(cell markdowndoc.TableCell, base woxui.TextStyle, customLinkSchemes ...string) []MarkdownTextRun {
	return markdownTableCellRunsWithOptions(cell, base, MarkdownProjectionOptions{CustomLinkSchemes: customLinkSchemes})
}

func markdownTableCellRunsWithOptions(cell markdowndoc.TableCell, base woxui.TextStyle, opts MarkdownProjectionOptions) []MarkdownTextRun {
	styles := markdownDocBlockStyles(markdowndoc.Block{Text: cell.Text, Spans: cell.Spans}, cell.Text)
	runs := make([]MarkdownTextRun, 0)
	for offset := 0; offset < len(styles); {
		end := offset + 1
		for end < len(styles) && styles[end] == styles[offset] {
			end++
		}
		style := base
		inline := styles[offset]
		if inline.bold {
			style.Weight = woxui.FontWeightSemibold
		}
		style.Italic = inline.italic
		if inline.code {
			style.Family = woxui.FontFamilyMonospace
		}
		color := woxui.Color{}
		underline := inline.underline
		background := woxui.Color{}
		bgRadius := float32(0)
		borderColor := woxui.Color{}
		borderWidth := float32(0)
		link := MarkdownCustomLink(inline.link, opts.CustomLinkSchemes...)
		if link != "" {
			rule, hasRule := findMarkdownLinkStyle(opts.LinkStyles, link)
			applyMarkdownLinkStyle(&style, &color, &underline, &background, &bgRadius, &borderColor, &borderWidth, rule, hasRule, DocumentListMarkerColor)
		}
		runs = append(runs, MarkdownTextRun{
			Start: offset, End: end, Style: style, Color: color,
			Underline: underline, Strike: inline.strike,
			Background: background, BackgroundRadius: bgRadius,
			BorderColor: borderColor, BorderWidth: borderWidth,
		})
		offset = end
	}
	return runs
}

// InsertMarkdownTable places a default 3x2 table at the caret block and keeps a trailing paragraph after the last table.
func InsertMarkdownTable(document markdowndoc.Document, ranges []MarkdownBlockRange, selection woxui.TextSelection) (markdowndoc.Document, int) {
	updated := CloneMarkdownDocument(document)
	if len(updated.Blocks) == 0 {
		updated.Blocks = []markdowndoc.Block{{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph}}
	}
	index := 0
	if len(ranges) > 0 {
		index = MarkdownBlockAt(ranges, selection.Focus)
	}
	table := defaultMarkdownTable()
	block := markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockTable, Table: &table, Text: markdownTableSource(table)}
	if updated.Blocks[index].Type == markdowndoc.BlockParagraph && updated.Blocks[index].Text == "" {
		updated.Blocks[index] = block
	} else {
		updated.Blocks = slices.Insert(updated.Blocks, index+1, block)
		index++
	}
	if index+1 >= len(updated.Blocks) {
		updated.Blocks = slices.Insert(updated.Blocks, index+1, markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph})
	}
	return ensureMarkdownDocumentHasTextBlock(updated), index
}

// InsertMarkdownTableRow inserts an empty row after the focused row.
func InsertMarkdownTableRow(document markdowndoc.Document, block, row int) markdowndoc.Document {
	table := markdownTableCopy(document, block)
	if table == nil {
		return document
	}
	columns := 1
	for _, existing := range table.Rows {
		columns = max(columns, len(existing))
	}
	cells := make([]markdowndoc.TableCell, columns)
	table.Rows = slices.Insert(table.Rows, min(len(table.Rows), max(0, row+1)), cells)
	return replaceMarkdownTable(document, block, table)
}

// InsertMarkdownTableColumn inserts an empty column after the focused column.
func InsertMarkdownTableColumn(document markdowndoc.Document, block, column int) markdowndoc.Document {
	table := markdownTableCopy(document, block)
	if table == nil {
		return document
	}
	insertAt := min(column+1, markdownTableColumns(*table))
	for index := range table.Rows {
		table.Rows[index] = slices.Insert(table.Rows[index], min(insertAt, len(table.Rows[index])), markdowndoc.TableCell{})
	}
	return replaceMarkdownTable(document, block, table)
}

// DeleteMarkdownTableRow removes the focused row, keeping at least one row.
func DeleteMarkdownTableRow(document markdowndoc.Document, block, row int) markdowndoc.Document {
	table := markdownTableCopy(document, block)
	if table == nil || len(table.Rows) <= 1 || row < 0 || row >= len(table.Rows) {
		return document
	}
	table.Rows = slices.Delete(table.Rows, row, row+1)
	if table.HeaderRows > len(table.Rows) {
		table.HeaderRows = len(table.Rows)
	}
	return replaceMarkdownTable(document, block, table)
}

// DeleteMarkdownTableColumn removes the focused column, keeping at least one column.
func DeleteMarkdownTableColumn(document markdowndoc.Document, block, column int) markdowndoc.Document {
	table := markdownTableCopy(document, block)
	if table == nil || markdownTableColumns(*table) <= 1 {
		return document
	}
	for index := range table.Rows {
		if column >= 0 && column < len(table.Rows[index]) {
			table.Rows[index] = slices.Delete(table.Rows[index], column, column+1)
		}
	}
	return replaceMarkdownTable(document, block, table)
}

// DeleteMarkdownTable removes the table block and leaves a paragraph in its place when needed.
func DeleteMarkdownTable(document markdowndoc.Document, block int) markdowndoc.Document {
	if block < 0 || block >= len(document.Blocks) {
		return document
	}
	updated := CloneMarkdownDocument(document)
	updated.Blocks = slices.Delete(updated.Blocks, block, block+1)
	if len(updated.Blocks) == 0 {
		updated.Blocks = []markdowndoc.Block{{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph}}
	}
	return updated
}

func markdownTableCopy(document markdowndoc.Document, block int) *markdowndoc.Table {
	if block < 0 || block >= len(document.Blocks) || document.Blocks[block].Table == nil {
		return nil
	}
	clone := CloneMarkdownDocument(markdowndoc.Document{Blocks: []markdowndoc.Block{document.Blocks[block]}})
	return clone.Blocks[0].Table
}

// ReplaceMarkdownTable writes one table payload back onto its document block.
func ReplaceMarkdownTable(document markdowndoc.Document, block int, table *markdowndoc.Table) markdowndoc.Document {
	return replaceMarkdownTable(document, block, table)
}

func replaceMarkdownTable(document markdowndoc.Document, block int, table *markdowndoc.Table) markdowndoc.Document {
	updated := CloneMarkdownDocument(document)
	if block < 0 || block >= len(updated.Blocks) || table == nil {
		return document
	}
	updated.Blocks[block].Type = markdowndoc.BlockTable
	updated.Blocks[block].Table = table
	updated.Blocks[block].Text = markdownTableSource(*table)
	return updated
}

func markdownTableBorder(theme ControlTheme) woxui.Color {
	return withAlpha(theme.Border, 100)
}

func markdownTableZoom(zoom float32) float32 {
	if zoom <= 0 {
		return 1
	}
	return zoom
}

func markdownTableRowHeight(zoom float32) float32 {
	return markdownTableCellHeight * markdownTableZoom(zoom)
}

func markdownTableLineHeight(zoom float32) float32 {
	return 24 * markdownTableZoom(zoom)
}

func markdownTableColumns(table markdowndoc.Table) int {
	columns := 1
	for _, row := range table.Rows {
		columns = max(columns, len(row))
	}
	return columns
}

// NextMarkdownTableCell moves within the table and reports when the move leaves the grid.
func NextMarkdownTableCell(table markdowndoc.Table, row, column, rowDelta, colDelta int) (int, int, bool) {
	return nextMarkdownTableCell(table, row, column, rowDelta, colDelta)
}

func nextMarkdownTableCell(table markdowndoc.Table, row, column, rowDelta, colDelta int) (int, int, bool) {
	columns := markdownTableColumns(table)
	row += rowDelta
	column += colDelta
	if colDelta != 0 {
		if column >= columns {
			column = 0
			row++
		}
		if column < 0 {
			column = columns - 1
			row--
		}
	}
	if row < 0 || row >= len(table.Rows) {
		return row, column, false
	}
	return row, min(column, columns-1), true
}
