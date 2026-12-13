package preview

import (
	"strings"
	"testing"

	"wox/plugin/system/shell/interactive"
	woxui "wox/ui/runtime"
)

// shellTestFrame lays text lines onto a row-major grid, one printable cell per character.
func shellTestFrame(columns int, lines ...string) *interactive.Frame {
	frame := &interactive.Frame{Size: interactive.Size{Columns: columns, Rows: len(lines)}, Cells: make([]interactive.Cell, columns*len(lines))}
	for row, line := range lines {
		for column, glyph := range []rune(line) {
			if glyph != ' ' {
				frame.Cells[row*columns+column] = interactive.Cell{Text: string(glyph)}
			}
		}
	}
	return frame
}

func shellTestProps(frame *interactive.Frame) ShellPreviewProps {
	return ShellPreviewProps{Width: 600, Height: 600, CellWidth: 8, CellHeight: 16, Style: woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace}, Frame: frame}
}

// TestPaintShellGridCoalescesRows keeps a populated terminal at one text command per row so a
// frame stays cheap with software rendering.
func TestPaintShellGridCoalescesRows(t *testing.T) {
	const rows = 25
	line := "d-----        2026/12/9     18:06            Wox.Plugin.Timer"
	lines := make([]string, rows)
	for i := range lines {
		lines[i] = line
	}
	frame := shellTestFrame(65, lines...)
	list := &woxui.DisplayList{}
	paintShellGrid(list, woxui.Rect{Width: 600, Height: 600}, shellTestProps(frame), false, false)
	if got := list.TextDrawCount(); got != rows {
		t.Fatalf("text commands = %d, want one per row (%d)", got, rows)
	}
}

// TestPaintShellGridSplitsRunsOnStyleAndWideCells verifies runs break where attributes change and
// that wide or non-ASCII glyphs keep their own cell.
func TestPaintShellGridSplitsRunsOnStyleAndWideCells(t *testing.T) {
	frame := shellTestFrame(20, "abcd  ef界gh")
	frame.Cells[2].Foreground = 0xff0000ff
	frame.Cells[3].Foreground = 0xff0000ff
	frame.Cells[8].Wide, frame.Cells[9].Continuation = true, true
	frame.Cells[9].Text = ""
	frame.Cells[10].Text, frame.Cells[11].Text = "g", "h"
	list := &woxui.DisplayList{}
	paintShellGrid(list, woxui.Rect{Width: 200, Height: 100}, shellTestProps(frame), false, false)
	// "ab", red "cd", "ef", wide glyph, and "gh" after it.
	if got := list.TextDrawCount(); got != 5 {
		t.Fatalf("text commands = %d, want 5", got)
	}
}

// TestPaintShellGridUnderlineAndSelectionBackgrounds merges selected cells into one background.
func TestPaintShellGridUnderlineAndSelectionBackgrounds(t *testing.T) {
	frame := shellTestFrame(10, "abcdef")
	for i := range frame.Cells[:6] {
		frame.Cells[i].Underline = true
	}
	plain := &woxui.DisplayList{}
	paintShellGrid(plain, woxui.Rect{Width: 100, Height: 20}, shellTestProps(frame), false, false)
	props := shellTestProps(frame)
	props.Selection = ShellSelection{Anchor: 1, End: 4}
	selected := &woxui.DisplayList{}
	paintShellGrid(selected, woxui.Rect{Width: 100, Height: 20}, props, false, false)
	if plain.TextDrawCount() != 1 || selected.TextDrawCount() != 1 {
		t.Fatalf("text commands plain=%d selected=%d, want 1 each", plain.TextDrawCount(), selected.TextDrawCount())
	}
	// Selection adds exactly one merged background rectangle, not one per selected cell.
	if got := selected.CommandCount() - plain.CommandCount(); got != 1 {
		t.Fatalf("selection added %d commands, want 1", got)
	}
}

// TestPaintShellGridRecordsHiddenCaretPhase keeps the blink phases structurally identical, which
// lets the renderer restore the caret backdrop instead of repainting the terminal.
func TestPaintShellGridRecordsHiddenCaretPhase(t *testing.T) {
	frame := shellTestFrame(20, strings.Repeat("x", 10))
	frame.CursorVisible, frame.CursorColumn = true, 10
	visible, hidden := &woxui.DisplayList{}, &woxui.DisplayList{}
	paintShellGrid(visible, woxui.Rect{Width: 200, Height: 20}, shellTestProps(frame), true, true)
	paintShellGrid(hidden, woxui.Rect{Width: 200, Height: 20}, shellTestProps(frame), true, false)
	if visible.CommandCount() != hidden.CommandCount() {
		t.Fatalf("caret phases record %d and %d commands, want equal", visible.CommandCount(), hidden.CommandCount())
	}
}
