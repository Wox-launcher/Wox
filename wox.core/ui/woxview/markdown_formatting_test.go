package woxview

import (
	"strings"
	"testing"
	"unicode/utf8"

	woxcomponent "wox/ui/launcher/component"
	"wox/ui/markdowneditor"
	woxui "wox/ui/runtime"
	"wox/util/markdowndoc"
)

func TestMarkdownEditorRoundTripAndMarkdownRules(t *testing.T) {
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "title", Type: markdowndoc.BlockHeading1, Text: "Roadmap", Spans: []markdowndoc.Span{{Start: 0, End: 7, Bold: true}}},
		{ID: "task", Type: markdowndoc.BlockTask, Text: "Ship it"},
	}}
	value, runs, _ := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{InputBackground: woxui.Color{A: 20}})
	if value != "Roadmap\n☐ Ship it" || len(runs) == 0 {
		t.Fatalf("unexpected projection: %q %#v", value, runs)
	}
	parsed := woxcomponent.DocumentFromEditor("Roadmap\n- [x] **Ship** `it`", document)
	if parsed.Blocks[1].Type != markdowndoc.BlockTask || !parsed.Blocks[1].Checked || parsed.Blocks[1].Text != "Ship it" {
		t.Fatalf("unexpected parsed task: %#v", parsed.Blocks[1])
	}
	if len(parsed.Blocks[1].Spans) != 2 || !parsed.Blocks[1].Spans[0].Bold || !parsed.Blocks[1].Spans[1].Code {
		t.Fatalf("inline rules were not retained: %#v", parsed.Blocks[1].Spans)
	}
}

func TestMarkdownDividerProjectsAsHorizontalRule(t *testing.T) {
	dividerColor := woxui.Color{R: 80, G: 90, B: 100, A: 255}
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{{ID: "divider", Type: markdowndoc.BlockDivider}}}
	value, runs, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{Border: dividerColor})
	if value != "────────" || len(runs) != 1 || !runs[0].HorizontalRule || runs[0].Color != dividerColor {
		t.Fatalf("divider projection = %q %#v, want one semantic horizontal rule", value, runs)
	}
	if !woxcomponent.MarkdownDividerAtOffset(document, ranges, ranges[0].Start) || !woxcomponent.MarkdownDividerAtOffset(document, ranges, ranges[0].End) {
		t.Fatal("divider placeholder offsets must be treated as one atomic visual block")
	}
}

func TestToggleMarkdownInlineAcrossBlocks(t *testing.T) {
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "a", Type: markdowndoc.BlockParagraph, Text: "one"},
		{ID: "b", Type: markdowndoc.BlockParagraph, Text: "two"},
	}}
	_, _, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{})
	document = woxcomponent.ToggleMarkdownInline(document, ranges, woxui.TextSelection{Anchor: 1, Focus: 6}, "italic", "")
	if len(document.Blocks[0].Spans) != 1 || len(document.Blocks[1].Spans) != 1 || !document.Blocks[0].Spans[0].Italic || !document.Blocks[1].Spans[0].Italic {
		t.Fatalf("cross-block selection was not formatted: %#v", document.Blocks)
	}
}

func TestDocumentFromEditorConvertsFencedCodePaste(t *testing.T) {
	document := woxcomponent.DocumentFromEditor("```go\n# first()\nsecond()\n```", markdowndoc.Document{})
	if len(document.Blocks) != 2 || document.Blocks[0].Type != markdowndoc.BlockCode || document.Blocks[1].Type != markdowndoc.BlockCode {
		t.Fatalf("fenced code paste was not converted: %#v", document.Blocks)
	}
	if document.Blocks[0].Text != "# first()" {
		t.Fatalf("code content was parsed as Markdown: %#v", document.Blocks[0])
	}
}

func TestContinueMarkdownBlockCreatesTheNextMarker(t *testing.T) {
	for _, blockType := range []markdowndoc.BlockType{markdowndoc.BlockBullet, markdowndoc.BlockOrdered, markdowndoc.BlockTask, markdowndoc.BlockQuote} {
		document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{{ID: "item", Type: blockType, Text: "first"}}}
		_, runs, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{})
		if blockType == markdowndoc.BlockQuote && (len(runs) == 0 || !runs[0].LeadingBar || runs[0].Color != woxcomponent.DocumentListMarkerColor || runs[0].End != ranges[0].TextEnd) {
			t.Fatalf("quote did not project a continuous #1379D2 leading bar: %#v", runs)
		}
		selection := woxui.TextSelection{Anchor: ranges[0].TextEnd, Focus: ranges[0].TextEnd}
		updated, active, handled := woxcomponent.ContinueMarkdownBlock(document, ranges, selection)
		if !handled || active != 1 || len(updated.Blocks) != 2 || updated.Blocks[1].Type != blockType || updated.Blocks[1].Text != "" || updated.Blocks[1].Checked {
			t.Fatalf("%s list was not continued: %#v", blockType, updated.Blocks)
		}
	}
}

func TestCheckedTaskUsesMutedTextAndClickablePrefix(t *testing.T) {
	muted := woxui.Color{R: 120, G: 120, B: 120, A: 255}
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{{ID: "task", Type: markdowndoc.BlockTask, Text: "done", Checked: true}}}
	_, runs, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{TextSecondary: muted, Focus: woxui.Color{R: 40, G: 130, B: 230, A: 255}})
	if len(runs) != 2 || !runs[0].Checkbox || !runs[0].Checked || runs[0].Color != woxcomponent.DocumentListMarkerColor || runs[1].Color != muted || !runs[1].Strike {
		t.Fatalf("checked task = %#v, want marker %#v and muted strikethrough %#v", runs, woxcomponent.DocumentListMarkerColor, muted)
	}
	if index, ok := woxcomponent.MarkdownTaskAtOffset(document, ranges, ranges[0].Start); !ok || index != 0 {
		t.Fatal("task checkbox prefix was not clickable")
	}
	if _, ok := woxcomponent.MarkdownTaskAtOffset(document, ranges, ranges[0].TextStart+1); ok {
		t.Fatal("task text must keep normal caret behavior")
	}
}

func TestMarkdownActiveFormatsFollowCaretAndSelection(t *testing.T) {
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "plain underlined", Spans: []markdowndoc.Span{{Start: 6, End: 16, Underline: true}}},
		{ID: "h", Type: markdowndoc.BlockHeading1, Text: "title"},
	}}
	_, _, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{})
	if formats := woxcomponent.MarkdownActiveFormats(document, ranges, woxui.TextSelection{Anchor: ranges[0].TextStart + 8, Focus: ranges[0].TextStart + 8}); !formats["underline"] || formats["bold"] || formats["block"] {
		t.Fatalf("caret in underline = %#v", formats)
	}
	if formats := woxcomponent.MarkdownActiveFormats(document, ranges, woxui.TextSelection{Anchor: ranges[0].TextStart, Focus: ranges[0].TextStart}); formats["underline"] {
		t.Fatalf("caret in plain text = %#v", formats)
	}
	if formats := woxcomponent.MarkdownActiveFormats(document, ranges, woxui.TextSelection{Anchor: ranges[1].TextStart + 1, Focus: ranges[1].TextStart + 1}); !formats["block"] {
		t.Fatalf("caret in heading = %#v", formats)
	}
	if formats := woxcomponent.MarkdownActiveFormats(document, ranges, woxui.TextSelection{Anchor: ranges[0].TextStart, Focus: ranges[0].TextEnd}); formats["underline"] {
		t.Fatalf("mixed selection must not keep underline active: %#v", formats)
	}
}

func TestMarkdownActiveFormatsInTableIgnoreOutsideBullet(t *testing.T) {
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}}, {{Text: "1"}}}}
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "t", Type: markdowndoc.BlockTable, Table: &table},
		{ID: "b", Type: markdowndoc.BlockBullet, Text: "example"},
	}}
	_, _, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{})
	if formats := woxcomponent.MarkdownActiveFormats(document, ranges, woxui.TextSelection{Anchor: ranges[0].TextStart + 1, Focus: ranges[0].TextStart + 1}); !formats["bullet"] {
		t.Fatalf("caret in the following bullet = %#v", formats)
	}
	formats := woxcomponent.MarkdownActiveFormatsForTable(document, 0, 1, 0)
	if formats["bullet"] || !formats["table"] {
		t.Fatalf("focused table cell = %#v, want table without leftover bullet", formats)
	}
}

func TestMarkdownLinkLooksClickableAndOpensFromText(t *testing.T) {
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "task", Type: markdowndoc.BlockTask, Text: "sadf more", Spans: []markdowndoc.Span{{Start: 0, End: 4, Link: "https://wox.one"}}},
	}}
	_, runs, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{Focus: woxui.Color{R: 250, G: 250, B: 250, A: 255}})
	found := false
	for _, run := range runs {
		if run.Start == ranges[0].TextStart && run.End == ranges[0].TextStart+4 && run.Underline && run.Color == woxcomponent.DocumentListMarkerColor {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("link run = %#v, want the list accent on sadf", runs)
	}
	if got := woxcomponent.MarkdownLinkAtOffset(document, ranges, ranges[0].TextStart); got != "https://wox.one" {
		t.Fatalf("link at label = %q", got)
	}
	if got := woxcomponent.MarkdownLinkAtOffset(document, ranges, ranges[0].TextStart+4); got != "https://wox.one" {
		t.Fatalf("link at exclusive label end = %q", got)
	}
	if got := woxcomponent.MarkdownLinkAtOffset(document, ranges, ranges[0].TextStart+5); got != "" {
		t.Fatalf("plain text next to link = %q, want empty", got)
	}
	if got := woxcomponent.MarkdownLinkAtOffset(document, ranges, ranges[0].Marker); got != "" {
		t.Fatalf("checkbox prefix must not be a link: %q", got)
	}
	if woxcomponent.MarkdownOpenableLink("javascript:alert(1)") != "" || woxcomponent.MarkdownOpenableLink("not-a-url") != "" {
		t.Fatal("unsafe link targets must not become clickable")
	}
	controller := &markdownEditorState{Session: markdowneditor.NewSession()}
	controller.Document, controller.BlockRanges = document, ranges
	if controller.EditorCursorAt(ranges[0].TextStart) != woxui.PointerCursorHand {
		t.Fatal("link hover must show a hand cursor")
	}
	if controller.EditorCursorAt(ranges[0].TextStart+5) != woxui.PointerCursorText {
		t.Fatal("plain text next to a link must keep the text cursor")
	}
	if !controller.tap(ranges[0].TextStart) {
		t.Fatal("clicking a link must consume the tap")
	}
}

func TestMarkdownListMarkersUseFixedAccent(t *testing.T) {
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "bullet", Type: markdowndoc.BlockBullet, Text: "one"},
		{ID: "ordered", Type: markdowndoc.BlockOrdered, Text: "two"},
		{ID: "task", Type: markdowndoc.BlockTask, Text: "three"},
	}}
	_, runs, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{Focus: woxui.Color{R: 250, G: 250, B: 250, A: 255}})
	want := []struct {
		start    int
		checkbox bool
	}{
		{ranges[0].Marker, false},
		{ranges[1].Marker, false},
		{ranges[2].Marker, true},
	}
	for _, item := range want {
		found := false
		for _, run := range runs {
			if run.Start == item.start && run.Color == woxcomponent.DocumentListMarkerColor && run.Checkbox == item.checkbox {
				found = true
				if !run.FieldRun().HangingIndent {
					t.Fatalf("list marker at %d is missing hanging indent", item.start)
				}
				break
			}
		}
		if !found {
			t.Fatalf("missing list marker at %d checkbox=%t in %#v", item.start, item.checkbox, runs)
		}
	}
}

func TestDocumentFromEditorPromotesTypedPipeTables(t *testing.T) {
	document := woxcomponent.DocumentFromEditor("| A | B |\n| --- | --- |\n| 1 | 2 |", markdowndoc.Document{})
	if len(document.Blocks) != 1 || document.Blocks[0].Type != markdowndoc.BlockTable || document.Blocks[0].Table == nil {
		t.Fatalf("typed pipe table was not promoted: %#v", document.Blocks)
	}
	if document.Blocks[0].Table.Rows[0][0].Text != "A" || document.Blocks[0].Table.Rows[1][1].Text != "2" {
		t.Fatalf("typed table cells = %#v", document.Blocks[0].Table)
	}
}

func TestReplaceMarkdownSegmentKeepsNeighboringTables(t *testing.T) {
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}}}}
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "hello"},
		{ID: "t", Type: markdowndoc.BlockTable, Table: &table},
		{ID: "q", Type: markdowndoc.BlockParagraph, Text: "tail"},
	}}
	parsed := woxcomponent.DocumentFromEditor("hello world", woxcomponent.MarkdownSegmentDocument(document, woxcomponent.MarkdownDocumentSegment{Start: 0, End: 1}))
	updated := woxcomponent.ReplaceMarkdownSegment(document, woxcomponent.MarkdownDocumentSegment{Start: 0, End: 1}, parsed.Blocks)
	if len(updated.Blocks) != 3 || updated.Blocks[1].Type != markdowndoc.BlockTable || updated.Blocks[2].Text != "tail" {
		t.Fatalf("neighboring table was disturbed: %#v", updated.Blocks)
	}
}

func TestRemoveEmptyMarkdownSegmentClosesTheGapBetweenTables(t *testing.T) {
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}}}}
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "t1", Type: markdowndoc.BlockTable, Table: &table},
		{ID: "gap", Type: markdowndoc.BlockParagraph},
		{ID: "t2", Type: markdowndoc.BlockTable, Table: &table},
		{ID: "tail", Type: markdowndoc.BlockParagraph},
	}}
	updated, ok := woxcomponent.RemoveEmptyMarkdownSegment(document, woxcomponent.MarkdownDocumentSegment{Start: 1, End: 2})
	if !ok || len(updated.Blocks) != 3 || updated.Blocks[0].ID != "t1" || updated.Blocks[1].ID != "t2" || updated.Blocks[2].ID != "tail" {
		t.Fatalf("removed inter-table gap = ok %t blocks %#v", ok, updated.Blocks)
	}
}

func TestInsertMarkdownTableAddsEditableGrid(t *testing.T) {
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{{ID: "p", Type: markdowndoc.BlockParagraph}}}
	_, _, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{})
	updated, index := woxcomponent.InsertMarkdownTable(document, ranges, woxui.TextSelection{})
	if index != 0 || updated.Blocks[0].Type != markdowndoc.BlockTable || updated.Blocks[0].Table == nil || len(updated.Blocks[0].Table.Rows) != 2 {
		t.Fatalf("insert table = %#v", updated.Blocks)
	}
	if len(updated.Blocks) < 2 || updated.Blocks[1].Type != markdowndoc.BlockParagraph {
		t.Fatal("insert table should leave a paragraph after the grid")
	}
}

func TestInsertMarkdownTableDoesNotForceSpacerBetweenTables(t *testing.T) {
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}}, {{Text: "1"}}}}
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "first", Type: markdowndoc.BlockTable, Table: &table},
		{ID: "second", Type: markdowndoc.BlockTable, Table: &table},
	}}
	updated, index := woxcomponent.InsertMarkdownTable(document, nil, woxui.TextSelection{})
	if index != 1 || updated.Blocks[0].Type != markdowndoc.BlockTable || updated.Blocks[1].Type != markdowndoc.BlockTable {
		t.Fatalf("insert beside a table = index %d blocks %#v, want the new grid next to the existing one", index, updated.Blocks)
	}
	if len(updated.Blocks) < 3 || updated.Blocks[1].Type == markdowndoc.BlockParagraph {
		t.Fatalf("insert beside a table = %#v, want no forced blank paragraph between grids", updated.Blocks)
	}
}

func TestMarkdownListIndentSupportsThreeLevels(t *testing.T) {
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "parent", Type: markdowndoc.BlockTask, Text: "parent"},
		{ID: "child", Type: markdowndoc.BlockTask, Text: "child", Indent: 1},
		{ID: "grandchild", Type: markdowndoc.BlockTask, Text: "grandchild", Indent: 1},
	}}
	_, _, ranges := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{})
	selection := woxui.TextSelection{Anchor: ranges[2].TextEnd, Focus: ranges[2].TextEnd}
	indented, block, changed, handled := woxcomponent.AdjustMarkdownListIndent(document, ranges, selection, 1)
	if !handled || !changed || block != 2 || indented.Blocks[2].Indent != 2 {
		t.Fatalf("third-level indent = %#v, block %d, changed %t, handled %t", indented.Blocks, block, changed, handled)
	}
	value, runs, indentedRanges := woxcomponent.ProjectMarkdownDocument(indented, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{})
	thirdCheckbox := false
	for _, run := range runs {
		thirdCheckbox = thirdCheckbox || run.Checkbox && run.Start == indentedRanges[2].Marker
	}
	if value != "☐ parent\n    ☐ child\n        ☐ grandchild" || !thirdCheckbox {
		t.Fatalf("nested task projection = %q %#v", value, runs)
	}
	outdented, _, changed, handled := woxcomponent.AdjustMarkdownListIndent(indented, indentedRanges, woxui.TextSelection{Anchor: indentedRanges[2].TextEnd, Focus: indentedRanges[2].TextEnd}, -1)
	if !handled || !changed || outdented.Blocks[2].Indent != 1 {
		t.Fatalf("outdented task = %#v", outdented.Blocks[2])
	}
}

func TestDocumentFromEditorKeepsLinkWhenEditingInsideLabel(t *testing.T) {
	const markdown = "一转眼13年过去了，在这些年里，Wox经历过[两届主要维护者](https://github.com/Wox-launcher/Wox/graphs/contributors?all=1)。我从2013-2015，并在2015年因为开始转向使用Mac，将Wox从[我名下](https://github.com/qianlifeng/winalfred)转到github的组织(wox-launcher), 并交由社区维护。然后第二届主要维护者 [bao-qian](https://github.com/bao-qian) 继续接棒维护Wox。\n在这13年里，Wox有过辉煌"
	document := markdowndoc.ParseMarkdown(markdown)
	projected, _, _ := woxcomponent.ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, woxcomponent.ControlTheme{})
	edited := strings.Replace(projected, "两届主要维护者", "两轮主要维护者", 1)
	parsed := woxcomponent.DocumentFromEditor(edited, document)
	block := parsed.Blocks[0]
	start := utf8.RuneCountInString(strings.Split(block.Text, "两轮主要维护者")[0])
	end := start + utf8.RuneCountInString("两轮主要维护者")
	found := false
	for _, span := range block.Spans {
		if span.Link != "https://github.com/Wox-launcher/Wox/graphs/contributors?all=1" {
			continue
		}
		found = true
		if span.Start != start || span.End != end {
			t.Fatalf("edited link span = %+v text=%q, want [%d, %d) 两轮主要维护者", span, block.Text, start, end)
		}
	}
	if !found {
		t.Fatalf("contributor link was lost: text=%q spans=%#v blocks=%d", block.Text, block.Spans, len(parsed.Blocks))
	}
}
