package component

import (
	"testing"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/markdowndoc"
)

func boolPtr(v bool) *bool { return &v }

func TestEqualTextFieldRichRunsIncludesBorderAndRadius(t *testing.T) {
	base := []TextFieldRichRun{{
		Start: 0, End: 5,
		Background:       woxui.Color{R: 10, G: 20, B: 30, A: 40},
		BackgroundRadius: 4,
		BorderColor:      woxui.Color{R: 50, G: 60, B: 70, A: 255},
		BorderWidth:      1,
	}}
	same := []TextFieldRichRun{base[0]}
	if !equalTextFieldRichRuns(base, same) {
		t.Fatal("identical runs must compare equal")
	}

	diffRadius := []TextFieldRichRun{base[0]}
	diffRadius[0].BackgroundRadius = 6
	if equalTextFieldRichRuns(base, diffRadius) {
		t.Fatal("different BackgroundRadius must not compare equal")
	}

	diffBorderColor := []TextFieldRichRun{base[0]}
	diffBorderColor[0].BorderColor.R = 99
	if equalTextFieldRichRuns(base, diffBorderColor) {
		t.Fatal("different BorderColor must not compare equal")
	}

	diffBorderWidth := []TextFieldRichRun{base[0]}
	diffBorderWidth[0].BorderWidth = 2
	if equalTextFieldRichRuns(base, diffBorderWidth) {
		t.Fatal("different BorderWidth must not compare equal")
	}
}

func TestDrawTextFieldRichRangeGatesCustomBackgroundOnSelection(t *testing.T) {
	measurer := fixedWidthMeasurer{charWidth: 8}
	style := woxui.TextStyle{Size: 14}
	linkBg := woxui.Color{R: 250, G: 204, B: 21, A: 120}
	linkBorder := woxui.Color{R: 202, G: 138, B: 4, A: 255}
	runs := []TextFieldRichRun{{
		Start: 0, End: 6, Style: style,
		Color:            woxui.Color{R: 10, G: 20, B: 30, A: 255},
		Background:       linkBg,
		BackgroundRadius: 5,
		BorderColor:      linkBorder,
		BorderWidth:      1,
	}}
	runes := []rune("foobar")

	// Unselected pass (useRunColor = true) paints both Background and Border.
	unselected := &woxui.DisplayList{}
	drawTextFieldRichRange(unselected, measurer, runes, 0, 6, 0, 100, 0, 20, style, runs, woxui.Color{A: 255}, true, 0.5)
	unselectedCount := unselected.CommandCount()
	if unselectedCount == 0 {
		t.Fatal("expected draw commands for unselected run")
	}

	// Selected pass (useRunColor = false) must NOT paint custom Background or Border over selection highlight.
	selected := &woxui.DisplayList{}
	drawTextFieldRichRange(selected, measurer, runes, 0, 6, 0, 100, 0, 20, style, runs, woxui.Color{R: 255, G: 255, B: 255, A: 255}, false, 0.5)
	selectedCount := selected.CommandCount()
	if selectedCount >= unselectedCount {
		t.Fatalf("selected pass should omit custom background/border commands: unselected=%d selected=%d", unselectedCount, selectedCount)
	}
}

func TestWrappedStyledLinkSplitsAcrossLines(t *testing.T) {
	measurer := fixedWidthMeasurer{charWidth: 8}
	style := woxui.TextStyle{Size: 14}
	value := "alpha_beta_gamma delta_epsilon"
	runs := []TextFieldRichRun{{
		Start: 0, End: len([]rune(value)), Style: style,
		Background:       woxui.Color{R: 59, G: 130, B: 246, A: 40},
		BackgroundRadius: 4,
		BorderColor:      woxui.Color{R: 59, G: 130, B: 246, A: 180},
		BorderWidth:      1,
	}}
	lines := textFieldRichLines(value, measurer, style, 100, true, runs)
	if len(lines) < 2 {
		t.Fatalf("expected wrapped link across >=2 lines, got %d: %+v", len(lines), lines)
	}
	// Each visual line segment must carry the link's background and border properties.
	for i, line := range lines {
		segs := textFieldRichSegments(line.start, line.end, style, runs)
		if len(segs) != 1 || segs[0].BorderWidth != 1 || segs[0].BackgroundRadius != 4 || segs[0].Background.A == 0 {
			t.Fatalf("line %d segments = %+v, want link background/border on each wrapped line", i, segs)
		}
	}
}

func TestMarkdownLinkStylesConsistentAcrossAllFourPaths(t *testing.T) {
	accent := woxui.Color{R: 15, G: 118, B: 110, A: 255}
	tagBg := woxui.Color{R: 59, G: 130, B: 246, A: 40}
	tagBorder := woxui.Color{R: 59, G: 130, B: 246, A: 200}
	markBg := woxui.Color{R: 250, G: 204, B: 21, A: 90}
	schemes := []string{"wiki", "tag", "mark"}
	styles := []MarkdownLinkStyle{
		{Scheme: "wiki", Color: accent, HasColor: true, Underline: boolPtr(false)},
		{Scheme: "tag", Color: accent, HasColor: true, Background: tagBg, HasBackground: true, BorderColor: tagBorder, HasBorderColor: true, BorderWidth: 1, BackgroundRadius: 4, Underline: boolPtr(false)},
		{Scheme: "mark", Background: markBg, HasBackground: true, Underline: boolPtr(false), Interactive: boolPtr(false)},
	}

	// 1. Read-only WoxMarkdown Wrap path & 2. Selectable TextField path (including table).
	src := "[A](wiki:a) [#t](tag:t) [hl](mark:h) `[code](wiki:code)`\n\n| Col |\n| - |\n| [T](tag:t) |\n\n```md\n[fenced](wiki:fenced)\n```"
	roDoc := ParseMarkdownWithOptions(src, MarkdownParseOptions{CustomLinkSchemes: schemes})
	if len(roDoc.blocks) != 3 {
		t.Fatalf("blocks = %d, want 3", len(roDoc.blocks))
	}

	// Wrap path: wiki & tag are clickable (Semantics/Gesture), mark is NOT clickable (plain Container/Text).
	wrap := markdownRunsWidget(roDoc.blocks[0].runs, MarkdownProps{
		ID: "ro", LinkStyles: styles, OnOpenLink: func(string) {},
	}, 400, 12, new(int), nil).(woxwidget.Wrap)
	linkSemantics := 0
	foundMarkContainer := false
	for _, child := range wrap.Children {
		if _, ok := child.(woxwidget.Semantics); ok {
			linkSemantics++
		}
		if c, ok := child.(woxwidget.Container); ok && c.Color == markBg {
			foundMarkContainer = true
		}
	}
	if linkSemantics != 2 {
		t.Fatalf("wrap link semantics count = %d, want 2 (wiki + tag, excluding mark and code)", linkSemantics)
	}
	if !foundMarkContainer {
		t.Fatal("wrap path did not paint non-interactive mark background")
	}

	// Selectable TextField path: mark is styled but NOT in links slice.
	_, roRich, roLinks := markdownRunsContent(roDoc.blocks[0].runs, 12, ControlTheme{}, false, styles...)
	if len(roLinks) != 2 {
		t.Fatalf("selectable links = %+v, want 2 (wiki + tag)", roLinks)
	}
	var foundTagRich, foundMarkRich bool
	for _, r := range roRich {
		if r.Background == tagBg && r.BorderColor == tagBorder && r.BorderWidth == 1 && r.BackgroundRadius == 4 && !r.Underline && r.Color == accent {
			foundTagRich = true
		}
		if r.Background == markBg && !r.Underline {
			foundMarkRich = true
		}
	}
	if !foundTagRich || !foundMarkRich {
		t.Fatalf("selectable rich runs missing expected link styles: %+v", roRich)
	}

	// Adjacent links with different schemes remain distinct runs.
	if roLinks[0].target != "wiki:a" || roLinks[1].target != "tag:t" {
		t.Fatalf("unexpected link targets: %+v", roLinks)
	}

	// Read-only Markdown table cell retains cellRuns with LinkStyles.
	tableCellRuns := roDoc.blocks[1].table.cellRuns[1][0]
	_, tableRich, tableLinks := markdownRunsContent(tableCellRuns, 12, ControlTheme{}, false, styles...)
	if len(tableLinks) != 1 || tableLinks[0].target != "tag:t" {
		t.Fatalf("read-only table links = %+v", tableLinks)
	}
	if len(tableRich) == 0 || tableRich[0].Background != tagBg || tableRich[0].BorderWidth != 1 {
		t.Fatalf("read-only table rich runs = %+v", tableRich)
	}

	// Fenced code block stays raw text (no link styling).
	if roDoc.blocks[2].kind != markdownCode || len(roDoc.blocks[2].runs) != 1 || roDoc.blocks[2].runs[0].style.link != "" {
		t.Fatalf("fenced code block should not parse links: %+v", roDoc.blocks[2])
	}

	// 3. Editor body projection.
	edDoc := markdowndoc.Document{
		Version: 1,
		Blocks: []markdowndoc.Block{{
			ID: "p", Type: markdowndoc.BlockParagraph, Text: "A t hl",
			Spans: []markdowndoc.Span{
				{Start: 0, End: 1, Link: "wiki:a"},
				{Start: 2, End: 3, Link: "tag:t"},
				{Start: 4, End: 6, Link: "mark:h"},
			},
		}},
	}
	opts := MarkdownProjectionOptions{CustomLinkSchemes: schemes, LinkStyles: styles}
	_, edRuns, edRanges := ProjectMarkdownDocumentWithOptions(edDoc, woxui.TextStyle{Size: 14}, ControlTheme{}, opts)
	foundEdTag, foundEdMark := false, false
	for _, r := range edRuns {
		if r.Background == tagBg && r.BorderColor == tagBorder && r.BorderWidth == 1 && r.BackgroundRadius == 4 && !r.Underline && r.Color == accent {
			foundEdTag = true
		}
		if r.Background == markBg && !r.Underline {
			foundEdMark = true
		}
	}
	if !foundEdTag || !foundEdMark {
		t.Fatalf("editor projected runs missing expected link styles: %+v", edRuns)
	}
	if got := MarkdownInteractiveLinkAtOffset(edDoc, edRanges, 0, opts); got != "wiki:a" {
		t.Fatalf("interactive offset 0 = %q, want wiki:a", got)
	}
	if got := MarkdownInteractiveLinkAtOffset(edDoc, edRanges, 4, opts); got != "" {
		t.Fatalf("non-interactive mark offset 4 = %q, want empty", got)
	}

	// 4. Editable table cell projection.
	cellRuns := markdownTableCellRunsWithOptions(markdowndoc.TableCell{
		Text:  "t",
		Spans: []markdowndoc.Span{{Start: 0, End: 1, Link: "tag:t"}},
	}, woxui.TextStyle{Size: 14}, opts)
	if len(cellRuns) != 1 || cellRuns[0].Background != tagBg || cellRuns[0].BorderColor != tagBorder || cellRuns[0].BorderWidth != 1 || cellRuns[0].BackgroundRadius != 4 || cellRuns[0].Underline || cellRuns[0].Color != accent {
		t.Fatalf("editable table cell runs = %+v", cellRuns)
	}
}
