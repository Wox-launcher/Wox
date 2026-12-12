package preview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"wox/plugin/system/shell/interactive"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

type ShellSelection struct {
	Anchor, End int
	All         bool
}

type ShellPreviewProps struct {
	Width, Height, Padding, BarHeight float32
	CellWidth, CellHeight             float32
	Style                             woxui.TextStyle
	Theme                             woxcomponent.Theme
	Frame                             *interactive.Frame
	Selection                         ShellSelection
	Footer                            woxwidget.Widget
	FocusKey                          woxwidget.Key
	SessionKey                        string
	AutomationID                      string
	Interactive                       bool
	Label                             string
	Open, Reopen, Help                string
	Error, MarkedText                 string
	OnOpen, OnFocus, OnBlur           func()
	OnKey                             func(woxui.KeyEvent) bool
	OnText                            func(woxui.TextInputEvent) bool
	OnSelect                          func(index int, extend bool)
	OnSelectWord, OnSelectLine        func(index int)
	OnCopy, OnSelectAll               func()
	OnContextMenu                     func(woxui.Point)
	OnScroll                          func(rows int)
}

// ShellPreviewView renders the unified Ghostty grid and toolbar from a single frame snapshot.
func ShellPreviewView(p ShellPreviewProps) woxwidget.Widget {
	if p.Frame == nil && p.Error == "" {
		if p.Footer == nil || p.BarHeight <= 0 {
			return woxwidget.Container{Width: p.Width, Height: p.Height}
		}
		gridWidth := max(0, p.Width-2*p.Padding)
		gridHeight := max(0, p.Height-p.BarHeight-p.Padding)
		return woxwidget.Stack{Width: p.Width, Height: p.Height, Children: []woxwidget.StackChild{
			{Top: p.Padding + gridHeight, Left: p.Padding, Child: woxwidget.Align{Width: gridWidth, Height: p.BarHeight, Vertical: 0.5, Child: p.Footer}},
		}}
	}
	button := woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: "shell-interactive-open", Label: p.Reopen, Variant: woxcomponent.ButtonOutlinedSurface,
		Theme: p.Theme.Controls, OnTap: p.OnOpen,
	})
	status := func(label string) woxwidget.Widget {
		return woxwidget.Text{Value: label, Style: woxui.TextStyle{Size: p.Theme.Controls.Scaled(woxcomponent.ResultSubtitleFontSize)}, Color: p.Theme.Controls.TextSecondary}
	}
	if p.Frame == nil {
		return woxwidget.Align{
			Width: p.Width, Height: p.Height, Horizontal: 0.5, Vertical: 0.5,
			Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: p.Padding, Children: []woxwidget.Widget{status(p.Error), button}},
		}
	}

	gridWidth := max(0, p.Width-2*p.Padding)
	bottomInset := p.BarHeight
	if bottomInset <= 0 {
		bottomInset = p.Padding
	}
	gridHeight := max(0, p.Height-bottomInset-p.Padding)
	children := []woxwidget.StackChild{
		{Top: p.Padding, Left: p.Padding, Child: shellGrid(p, gridWidth, gridHeight)},
	}
	if p.BarHeight > 0 {
		footer := p.Footer
		if footer == nil {
			footer = status(p.Help)
			if p.Interactive && (p.Frame.Exited || p.Error != "") {
				footer = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: p.Padding, Children: []woxwidget.Widget{button, status(p.Error)}}
			}
		}
		children = append(children, woxwidget.StackChild{Top: p.Padding + gridHeight, Left: p.Padding, Child: woxwidget.Align{Width: gridWidth, Height: p.BarHeight, Vertical: 0.5, Child: footer}})
	}
	return woxwidget.Stack{Width: p.Width, Height: p.Height, Children: children}
}

func shellGrid(p ShellPreviewProps, width, height float32) woxwidget.Widget {
	frame := p.Frame
	cellAt := func(point woxui.Point) int {
		if frame.Size.Columns <= 0 || frame.Size.Rows <= 0 {
			return 0
		}
		column := min(frame.Size.Columns-1, max(0, int(point.X/p.CellWidth)))
		row := min(frame.Size.Rows-1, max(0, int(point.Y/p.CellHeight)))
		index := row*frame.Size.Columns + column
		if index > 0 && index < len(frame.Cells) && column > 0 && frame.Cells[index].Continuation && frame.Cells[index-1].Wide {
			index--
		}
		return index
	}
	liveInput := p.Interactive && !frame.Exited && !frame.ReadOnly && p.Error == ""
	painter := woxwidget.CaretPainter{
		Width: width, Height: height, Active: liveInput,
		Paint: func(list *woxui.DisplayList, bounds woxui.Rect, focused, caretVisible bool) {
			paintShellGrid(list, bounds, p, focused, caretVisible)
		},
	}

	scrollStep := func(delta woxui.Point) {
		if p.OnScroll == nil {
			return
		}
		if delta.Y > 0 {
			p.OnScroll(-3)
		} else if delta.Y < 0 {
			p.OnScroll(3)
		}
	}

	gesture := woxwidget.Gesture{
		ID: string(TerminalOutputKey(p.SessionKey)), Child: painter, Cursor: woxui.PointerCursorText,
		OnTapAt: func(point woxui.Point) {
			if liveInput && p.OnFocus != nil {
				p.OnFocus()
			}
			if p.OnSelect != nil {
				p.OnSelect(cellAt(point), false)
			}
		},
		OnSelectionStart: func(point woxui.Point, mods woxui.KeyModifiers) {
			if liveInput && p.OnFocus != nil {
				p.OnFocus()
			}
			if p.OnSelect != nil {
				p.OnSelect(cellAt(point), mods&woxui.KeyModifierShift != 0)
			}
		},
		OnSelectionExtend: func(point woxui.Point) {
			if point.Y < 0 && p.OnScroll != nil {
				p.OnScroll(-1)
			} else if point.Y > height && p.OnScroll != nil {
				p.OnScroll(1)
			}
			if p.OnSelect != nil {
				p.OnSelect(cellAt(point), true)
			}
		},
		OnDoubleTapAt: func(point woxui.Point) {
			if p.OnSelectWord != nil {
				p.OnSelectWord(cellAt(point))
			}
		},
		OnTripleTapAt: func(point woxui.Point) {
			if p.OnSelectLine != nil {
				p.OnSelectLine(cellAt(point))
			}
		},
		OnSecondaryTapDown: p.OnContextMenu,
		OnScroll:           scrollStep,
	}

	fullText := frame.FullText
	if fullText == "" {
		fullText = shellTextRange(frame, 0, len(frame.Cells))
	}
	automationID := p.AutomationID
	if automationID == "" {
		automationID = "launcher.preview.terminal.output"
	}
	label := p.Label
	if label == "" {
		label = p.Open
	}
	role := woxui.AccessibilityRoleText
	if liveInput && automationID == "shell-interactive-screen" {
		role = woxui.AccessibilityRoleTextField
	}
	semantics := woxwidget.Semantics{
		Key: TerminalOutputKey(p.SessionKey), AutomationID: automationID, Role: role,
		Label: label, Value: fullText, ReadOnly: true,
		Child: gesture,
	}
	if strings.TrimSpace(fullText) != "" {
		semantics.HasTextSelection = true
		if p.Selection.All {
			semantics.SelectionStart, semantics.SelectionEnd = 0, utf8.RuneCountInString(fullText)
		} else if selected := ShellSelectedText(frame, p.Selection); selected != "" {
			if idx := strings.Index(fullText, selected); idx >= 0 {
				semantics.SelectionStart = utf8.RuneCountInString(fullText[:idx])
				semantics.SelectionEnd = semantics.SelectionStart + utf8.RuneCountInString(selected)
			}
		}
		if p.OnSelectAll != nil || p.OnCopy != nil {
			semantics.Actions = []woxui.AccessibilityAction{woxui.AccessibilityActionSelectAll, woxui.AccessibilityActionCopy}
			semantics.OnAction = func(action woxui.AccessibilityAction, _ string) error {
				switch action {
				case woxui.AccessibilityActionSelectAll:
					if p.OnSelectAll != nil {
						p.OnSelectAll()
					}
				case woxui.AccessibilityActionCopy:
					if p.OnCopy != nil {
						p.OnCopy()
					}
				}
				return nil
			}
		}
	}

	if !liveInput {
		return semantics
	}
	return woxwidget.Focusable{
		Key: p.FocusKey, SkipTraversal: true, UnfocusOnPointerOutside: true, FocusRingColor: p.Theme.Controls.Focus,
		OnKey: p.OnKey, OnTextInput: p.OnText,
		OnFocusChange: func(focused bool) {
			if !focused && p.OnBlur != nil {
				p.OnBlur()
			}
		},
		TextInput: func(bounds woxui.Rect) woxui.TextInputState {
			return woxui.TextInputState{Enabled: liveInput, CursorRect: shellCellRect(bounds, p, frame.CursorColumn, frame.CursorRow)}
		},
		Child: semantics,
	}
}

// paintShellGrid draws backgrounds first so the second cell of a wide glyph cannot cover its text.
func paintShellGrid(list *woxui.DisplayList, bounds woxui.Rect, p ShellPreviewProps, focused, caretVisible bool) {
	list.PushClipRect(bounds)
	defer list.PopClipRect()
	themeFG := p.Theme.PreviewText
	themeBG := woxui.Color{}
	if p.Theme.PreviewBackgroundColor != nil {
		themeBG = *p.Theme.PreviewBackgroundColor
	}
	frame := p.Frame
	if frame.Size.Columns <= 0 {
		return
	}
	first, last := shellSelectionRange(frame, p.Selection)
	selectedColor := p.Theme.Controls.TextSelectionBackground
	activeMatchColor := p.Theme.Controls.Focus
	for index, cell := range frame.Cells {
		bg := shellRGBA(cell.Background, themeBG)
		if cell.Inverse {
			bg = shellRGBA(cell.Foreground, themeFG)
		}
		highlighted := false
		if cell.SearchMatch == 2 {
			bg = activeMatchColor
			highlighted = true
		} else if cell.SearchMatch == 1 {
			bg = selectedColor
			highlighted = true
		}
		if index >= first && index < last {
			bg = selectedColor
			highlighted = true
		}
		if bg != themeBG || highlighted {
			list.FillRect(shellCellRect(bounds, p, index%frame.Size.Columns, index/frame.Size.Columns), bg)
		}
	}
	for index, cell := range frame.Cells {
		if cell.Text == "" || cell.Continuation {
			continue
		}
		rect := shellCellRect(bounds, p, index%frame.Size.Columns, index/frame.Size.Columns)
		if cell.Wide {
			rect.Width *= 2
		}
		fg := shellRGBA(cell.Foreground, themeFG)
		if cell.Inverse {
			fg = shellRGBA(cell.Background, p.Theme.Controls.Surface)
		}
		if cell.SearchMatch > 0 || (index >= first && index < last) {
			fg = p.Theme.Controls.TextSelectionText
		}
		style := p.Style
		if cell.Bold {
			style.Weight = woxui.FontWeightSemibold
		}
		style.Italic = cell.Italic
		list.DrawText(cell.Text, rect, style, fg)
		if cell.Underline {
			list.FillRect(woxui.Rect{X: rect.X, Y: rect.Y + rect.Height - 2, Width: rect.Width, Height: 1}, fg)
		}
	}
	if !frame.CursorVisible || frame.Exited || frame.ReadOnly || !focused {
		return
	}
	cursor := shellCellRect(bounds, p, frame.CursorColumn, frame.CursorRow)
	if p.MarkedText != "" {
		cursor.Width = max(0, bounds.X+bounds.Width-cursor.X)
		list.DrawText(p.MarkedText, cursor, p.Style, themeFG)
	} else if caretVisible {
		cursor.Width = 2
		list.FillRect(cursor, themeFG)
	}
}

func shellCellRect(bounds woxui.Rect, p ShellPreviewProps, column, row int) woxui.Rect {
	return woxui.Rect{X: bounds.X + float32(column)*p.CellWidth, Y: bounds.Y + float32(row)*p.CellHeight, Width: p.CellWidth, Height: p.CellHeight}
}

func shellRGBA(value uint32, fallback woxui.Color) woxui.Color {
	if value == 0 {
		return fallback
	}
	return woxui.Color{R: uint8(value >> 24), G: uint8(value >> 16), B: uint8(value >> 8), A: uint8(value)}
}

func shellSelectionRange(frame *interactive.Frame, selection ShellSelection) (first, end int) {
	if frame == nil {
		return 0, 0
	}
	if selection.All {
		return 0, len(frame.Cells)
	}
	if selection.Anchor == selection.End {
		return 0, 0
	}
	return min(selection.Anchor, selection.End), max(selection.Anchor, selection.End) + 1
}

// ShellSelectedText returns the highlighted terminal text, or FullText when Select All is active.
func ShellSelectedText(frame *interactive.Frame, selection ShellSelection) string {
	if frame == nil {
		return ""
	}
	if selection.All {
		if frame.FullText != "" {
			return frame.FullText
		}
		return shellTextRange(frame, 0, len(frame.Cells))
	}
	first, end := shellSelectionRange(frame, selection)
	return shellTextRange(frame, first, end)
}

// ShellWordCellRange expands a double-clicked cell index to the surrounding word on that row.
func ShellWordCellRange(frame *interactive.Frame, index int) (int, int) {
	if frame == nil || frame.Size.Columns <= 0 || index < 0 || index >= len(frame.Cells) {
		return index, index
	}
	rowStart := (index / frame.Size.Columns) * frame.Size.Columns
	rowEnd := min(len(frame.Cells)-1, rowStart+frame.Size.Columns-1)
	isWordCell := func(i int) bool {
		c := frame.Cells[i]
		if c.Continuation {
			return true
		}
		r, _ := utf8.DecodeRuneInString(c.Text)
		return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_')
	}
	if !isWordCell(index) {
		return index, index
	}
	start, end := index, index
	for start > rowStart && isWordCell(start-1) {
		start--
	}
	for end < rowEnd && isWordCell(end+1) {
		end++
	}
	return start, end
}

// ShellLineCellRange expands a triple-clicked cell index to its non-empty row span.
func ShellLineCellRange(frame *interactive.Frame, index int) (int, int) {
	if frame == nil || frame.Size.Columns <= 0 || index < 0 || index >= len(frame.Cells) {
		return index, index
	}
	rowStart := (index / frame.Size.Columns) * frame.Size.Columns
	rowEnd := min(len(frame.Cells)-1, rowStart+frame.Size.Columns-1)
	for rowEnd > rowStart && frame.Cells[rowEnd].Text == "" && !frame.Cells[rowEnd].Continuation {
		rowEnd--
	}
	return rowStart, rowEnd
}

// shellTextRange skips the second cell of wide glyphs and trims padding at each row boundary.
func shellTextRange(frame *interactive.Frame, first, end int) string {
	if frame == nil || frame.Size.Columns == 0 || first >= end || first >= len(frame.Cells) {
		return ""
	}
	var text, line strings.Builder
	for index := max(0, first); index < min(end, len(frame.Cells)); index++ {
		if index > first && index%frame.Size.Columns == 0 {
			text.WriteString(strings.TrimRight(line.String(), " "))
			text.WriteByte('\n')
			line.Reset()
		}
		cell := frame.Cells[index]
		if cell.Continuation {
			continue
		}
		if cell.Text == "" {
			line.WriteByte(' ')
		} else {
			line.WriteString(cell.Text)
		}
	}
	text.WriteString(strings.TrimRight(line.String(), " "))
	return strings.TrimRight(text.String(), "\n")
}
