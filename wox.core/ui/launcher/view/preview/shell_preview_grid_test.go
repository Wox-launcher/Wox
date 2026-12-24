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

// The native display list expands fixed-pitch runs into individual slots on
// renderers without fixed-advance support. Compare against the same backend.
func shellTextDrawCount(runs ...string) int {
	var list woxui.DisplayList
	for _, run := range runs {
		list.DrawText(run, woxui.Rect{Width: 600, Height: 16}, woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace, CellWidth: 8}, woxui.Color{A: 255})
	}
	return list.TextDrawCount()
}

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
	if got, want := list.TextDrawCount(), rows*shellTextDrawCount(line); got != want {
		t.Fatalf("text commands = %d, want %d", got, want)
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
	if got, want := list.TextDrawCount(), shellTextDrawCount("ab", "cd", "ef", "界", "gh"); got != want {
		t.Fatalf("text commands = %d, want %d", got, want)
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
	if want := shellTextDrawCount("abcdef"); plain.TextDrawCount() != want || selected.TextDrawCount() != want {
		t.Fatalf("text commands plain=%d selected=%d, want %d each", plain.TextDrawCount(), selected.TextDrawCount(), want)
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

// TestPaintShellGridSearchColors checks actual cell fills and text, including manual selection priority.
func TestPaintShellGridSearchColors(t *testing.T) {
	black, white := woxui.Color{A: 255}, woxui.Color{R: 255, G: 255, B: 255, A: 255}
	for _, tc := range []struct{ focus, ink woxui.Color }{
		{woxui.Color{R: 247, G: 247, B: 248, A: 255}, black},
		{woxui.Color{R: 112, G: 214, B: 166, A: 255}, black},
		{black, white},
	} {
		frame := shellTestFrame(4, "abcd")
		frame.Cells[0].SearchMatch, frame.Cells[1].SearchMatch, frame.Cells[2].SearchMatch = 2, 1, 2
		props := shellTestProps(frame)
		props.Theme.PreviewText = white
		props.Theme.Controls.Focus = tc.focus
		props.Theme.Controls.TextSelectionBackground = woxui.Color{B: 255, A: 255}
		props.Theme.Controls.TextSelectionText = white
		props.Selection = ShellSelection{Anchor: 2, End: 3}
		list := &woxui.DisplayList{}
		list.Clear(black)
		paintShellGrid(list, woxui.Rect{Width: 32, Height: 16}, props, false, false)
		renderer, err := woxui.NewSoftwareRenderer(32, 16)
		if err != nil {
			t.Fatal(err)
		}
		if err = renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		image := renderer.RGBA()
		for _, pixel := range []struct {
			x, y int
			want woxui.Color
		}{
			{1, 0, tc.focus}, {1, 8, tc.ink}, {9, 8, white}, {17, 0, props.Theme.Controls.TextSelectionBackground}, {17, 8, white},
		} {
			if got := woxui.Color(image.RGBAAt(pixel.x, pixel.y)); got != pixel.want {
				t.Errorf("focus %v pixel (%d,%d) = %v, want %v", tc.focus, pixel.x, pixel.y, got, pixel.want)
			}
		}
		if image.RGBAAt(9, 0) == image.RGBAAt(1, 0) || image.RGBAAt(9, 0) == image.RGBAAt(17, 0) {
			t.Fatal("passive matches must differ from active matches and selection")
		}
	}
}
