package launcher

import (
	"testing"

	"wox/plugin"
	"wox/plugin/system/shell/interactive"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestShellViewportUsesMonospaceFont(t *testing.T) {
	app := bindTestApp(&App{})
	theme := defaultPalette().componentTheme()
	for _, font := range []string{"", "Roboto", "Pixel Operator"} {
		app.generalSettings.ApplyData(settingsData{AppFontFamily: font})
		props, _ := app.shellViewportProps(400, 300, 1.5, previewview.ShellOutputToolbarProps{Theme: theme, ShowStatus: true})
		if props.Style.Family != woxui.FontFamilyMonospace {
			t.Errorf("font %q: got family %v, want %v", font, props.Style.Family, woxui.FontFamilyMonospace)
		}
	}
}

func TestShellCellMetricsMeasuresMonospaceCell(t *testing.T) {
	measure := func(value string, _ woxui.TextStyle) (woxui.TextMetrics, error) {
		if value == "M" {
			return woxui.TextMetrics{Size: woxui.Size{Width: 8, Height: 18}}, nil
		}
		return woxui.TextMetrics{Size: woxui.Size{Width: 26, Height: 24}}, nil
	}
	width, height := shellCellMetrics(woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace}, measure)
	if width != 8 || height != 18 {
		t.Errorf("measured monospace: got %vx%v, want 8x18", width, height)
	}
	fallbackW, fallbackH := shellCellMetrics(woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace}, nil)
	if fallbackW != float32(13)*0.61 || fallbackH != float32(13)*1.35 {
		t.Errorf("fallback monospace: got %vx%v, want %vx%v", fallbackW, fallbackH, float32(13)*0.61, float32(13)*1.35)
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

// TestShellSearchAcrossLayouts exercises focus and actual session navigation through the launcher adapter.
func TestShellSearchAcrossLayouts(t *testing.T) {
	session, err := interactive.NewStatic("cache\nCACHE", "completed", interactive.DefaultSize())
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	app := bindTestApp(&App{})
	result := queryResult{ID: "r", QueryID: "q", Title: "Output", Preview: queryPreview{PreviewType: plugin.WoxPreviewTypeShell}}
	app.shellPreview = shellPreviewState{queryID: "q", resultID: "r", sessionKey: "s", options: interactive.Options{Mode: interactive.PreviewModeStatic}, run: &shellPreviewRun{session: session}}
	app.language.translations = map[string]string{"plugin_shell_find_no_matches": "无匹配", "plugin_shell_find_in_output": "在终端输出中查找"}
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		app.shellPreview.run.frame = session.Frame()
		return app.buildPreview(result, defaultPalette(), frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	app.host = host
	host.AttachServices(formTableHostServices{})
	defer host.Dispose()
	frame := func(width float32) woxui.AccessibilityNode {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 300}, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: 450}, Scale: 1.5})
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == "launcher.preview.terminal.search.match-count" {
				return node
			}
		}
		return woxui.AccessibilityNode{}
	}
	app.openShellSearch()
	frame(560)
	if !host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: "cache"}) || frame(560).Value != "1/2" {
		t.Fatalf("search did not receive input, focus %q", host.FocusedKey())
	}
	normal := app.shellPreview.size
	app.appearance.densityMetrics = launcherDensityMetricsFor("large")
	if got := frame(300); got.Value != "1/2" || !app.shellSearchFocused() || app.shellPreview.size.Rows >= normal.Rows || app.shellPreview.size.CellHeightPixels <= normal.CellHeightPixels {
		t.Fatalf("reflow lost focus, count or density: %q, %+v -> %+v", got.Value, normal, app.shellPreview.size)
	}
	for _, tc := range []struct {
		mods woxui.KeyModifiers
		want string
	}{{0, "2/2"}, {woxui.KeyModifierShift, "1/2"}} {
		if !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true, Modifiers: tc.mods}) || frame(300).Value != tc.want {
			t.Fatalf("Enter did not navigate to %s", tc.want)
		}
	}
	app.toggleShellSearchCase()
	if got := frame(300).Value; got != "1/1" {
		t.Fatalf("case-sensitive search: %s", got)
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true}) || frame(300).AutomationID != "" || session.Frame().SearchTotal != 0 {
		t.Fatal("Escape did not dismiss search and clear highlights")
	}
}
