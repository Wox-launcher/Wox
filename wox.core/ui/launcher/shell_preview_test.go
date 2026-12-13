package launcher

import (
	"testing"

	"wox/plugin/system/shell/interactive"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
)

func TestShellViewportFollowsConfiguredFont(t *testing.T) {
	app := bindTestApp(&App{})
	theme := defaultPalette().componentTheme()
	for _, test := range []struct {
		font   string
		family woxui.FontFamily
	}{
		{"", woxui.FontFamilyMonospace},
		{"Pixel Operator", woxui.FontFamilyUI},
		{"", woxui.FontFamilyMonospace},
	} {
		app.generalSettings.ApplyData(settingsData{AppFontFamily: test.font})
		props, _ := app.shellViewportProps(theme, 400, 300, 1.5, 34)
		if props.Style.Family != test.family {
			t.Errorf("font %q: got family %v, want %v", test.font, props.Style.Family, test.family)
		}
	}
}

func TestShellCellMetricsFitProportionalAndWideGlyphs(t *testing.T) {
	measure := func(value string, _ woxui.TextStyle) (woxui.TextMetrics, error) {
		size := woxui.Size{Width: 8, Height: 18}
		switch value {
		case "W", "@":
			size.Width = 12
		case "界":
			size = woxui.Size{Width: 26, Height: 20}
		}
		return woxui.TextMetrics{Size: size}, nil
	}
	for _, test := range []struct {
		family        woxui.FontFamily
		width, height float32
	}{
		{woxui.FontFamilyMonospace, 8, 18},
		{woxui.FontFamilyUI, 13, 20},
	} {
		width, height := shellCellMetrics(woxui.TextStyle{Size: 13, Family: test.family}, measure)
		if width != test.width || height != test.height {
			t.Errorf("family %v: got %vx%v, want %vx%v", test.family, width, height, test.width, test.height)
		}
	}
}

func TestShellGridMetricsFollowDisplayScale(t *testing.T) {
	for _, test := range []struct {
		scale, logicalWidth float32
		pixelWidth, columns int
	}{
		{1, 8, 8, 30},
		{1.5, 8, 12, 30},
		{2, 7.5, 15, 32},
	} {
		size, width, height := shellGridMetrics(240, 180, 7.45, 18, test.scale)
		if size.Columns != test.columns || size.Rows != 10 || size.CellWidthPixels != test.pixelWidth || width != test.logicalWidth ||
			height != 18 || size.CellHeightPixels != int(18*test.scale) {
			t.Errorf("scale %v: grid %+v, logical cell %vx%v", test.scale, size, width, height)
		}
	}
}

func shellDirtyTestFrame(rows int) *interactive.Frame {
	size := interactive.Size{Columns: 4, Rows: rows}
	return &interactive.Frame{Size: size, Cells: make([]interactive.Cell, size.Columns*rows)}
}

// TestShellFrameDirtyRows limits typing repaints to the prompt row and spots geometry changes.
func TestShellFrameDirtyRows(t *testing.T) {
	prev := shellDirtyTestFrame(5)
	next := shellDirtyTestFrame(5)
	if minRow, maxRow, ok := shellFrameDirtyRows(prev, next); !ok || minRow <= maxRow {
		t.Fatalf("identical frames: min=%d max=%d ok=%v, want nothing dirty", minRow, maxRow, ok)
	}

	next.Cells[3*4+1].Text = "x"
	if minRow, maxRow, ok := shellFrameDirtyRows(prev, next); !ok || minRow != 3 || maxRow != 3 {
		t.Fatalf("one edited row: min=%d max=%d ok=%v, want 3..3", minRow, maxRow, ok)
	}

	moved := shellDirtyTestFrame(5)
	moved.CursorRow, moved.CursorColumn = 4, 2
	if minRow, maxRow, ok := shellFrameDirtyRows(prev, moved); !ok || minRow != 0 || maxRow != 4 {
		t.Fatalf("cursor move: min=%d max=%d ok=%v, want old and new cursor rows 0..4", minRow, maxRow, ok)
	}

	if _, _, ok := shellFrameDirtyRows(prev, shellDirtyTestFrame(6)); ok {
		t.Fatal("different geometry must not be compared row by row")
	}
	if _, _, ok := shellFrameDirtyRows(nil, next); ok {
		t.Fatal("a missing previous frame must not be compared")
	}
}

// TestShellCopyTextUsesFullScrollbackForSelectAll covers Select All and the no-selection fallback.
func TestShellCopyTextUsesFullScrollbackForSelectAll(t *testing.T) {
	session, err := interactive.NewStatic("first\nsecond", "completed", interactive.Size{Columns: 20, Rows: 4, CellWidthPixels: 8, CellHeightPixels: 16})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	run := &shellPreviewRun{session: session, frame: session.Frame()}
	if got := shellCopyText(run, previewview.ShellSelection{All: true}, false); got != "first\nsecond" {
		t.Fatalf("select all copy = %q", got)
	}
	if got := shellCopyText(run, previewview.ShellSelection{}, false); got != "" {
		t.Fatalf("empty selection without fallback = %q, want empty", got)
	}
	if got := shellCopyText(run, previewview.ShellSelection{}, true); got != "first\nsecond" {
		t.Fatalf("empty selection with fallback = %q", got)
	}
}
