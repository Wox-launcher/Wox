package component

import (
	"testing"
	"unicode/utf8"

	woxui "wox/ui/runtime"
	"wox/util/markdowndoc"
)

func TestMarkdownEditorImageKeepsHeightAfterLeavingViewport(t *testing.T) {
	for _, image := range []woxui.Image{{Width: 400, Height: 800}, {Width: 1000, Height: 500}} {
		meta := &markdowndoc.Image{Scale: 40}
		loadedWidth, loadedHeight := markdownEditorImageSize(&image, meta, 500, 1, 0)
		deferredWidth, deferredHeight := markdownEditorImageSize(nil, meta, 500, 1, float32(image.Width)/float32(image.Height))
		if loadedWidth != deferredWidth || loadedHeight != deferredHeight {
			t.Fatalf("image %dx%d changes size after unloading: loaded %.1fx%.1f, deferred %.1fx%.1f", image.Width, image.Height, loadedWidth, loadedHeight, deferredWidth, deferredHeight)
		}
	}
}

func TestDocumentFromEditorKeepsRepeatedLinkLabel(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{{
		Type: markdowndoc.BlockParagraph,
		Text: "Wox经历过两届主要维护者。然后第二届主要维护者",
		Spans: []markdowndoc.Span{
			{Start: 6, End: 13, Link: "https://example.com/a"},
			{Start: 16, End: 24, Link: "https://example.com/b"},
		},
	}}}
	parsed := DocumentFromEditor("Wox经历过两轮主要维护者。然后第二届主要维护者", document)
	if len(parsed.Blocks) != 1 || parsed.Blocks[0].Text != "Wox经历过两轮主要维护者。然后第二届主要维护者" {
		t.Fatalf("edited text = %#v", parsed.Blocks)
	}
	if len(parsed.Blocks[0].Spans) != 2 || parsed.Blocks[0].Spans[0].Link != "https://example.com/a" || parsed.Blocks[0].Spans[0].Start != 6 || parsed.Blocks[0].Spans[0].End != 13 {
		t.Fatalf("first link after edit = %#v", parsed.Blocks[0].Spans)
	}
	if parsed.Blocks[0].Spans[1].Link != "https://example.com/b" || parsed.Blocks[0].Spans[1].Start != 16 || parsed.Blocks[0].Spans[1].End != 24 {
		t.Fatalf("second link after edit = %#v", parsed.Blocks[0].Spans)
	}
}

func TestDocumentFromEditorKeepsHeadingsWhenInsertingLinesBefore(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "h2", Type: markdowndoc.BlockHeading2, Text: "Heading 2"},
		{ID: "p1", Type: markdowndoc.BlockParagraph, Text: "Test"},
		{ID: "h3", Type: markdowndoc.BlockHeading3, Text: "Heading 3"},
		{ID: "p2", Type: markdowndoc.BlockParagraph, Text: "Test"},
	}}
	parsed := DocumentFromEditor("Heading 2\nTest\n\n\nHeading 3\nTest", document)
	want := []markdowndoc.BlockType{markdowndoc.BlockHeading2, markdowndoc.BlockParagraph, markdowndoc.BlockParagraph, markdowndoc.BlockParagraph, markdowndoc.BlockHeading3, markdowndoc.BlockParagraph}
	if len(parsed.Blocks) != len(want) {
		t.Fatalf("blocks = %#v", parsed.Blocks)
	}
	for index, blockType := range want {
		if parsed.Blocks[index].Type != blockType {
			t.Fatalf("block %d type = %v, want %v (%#v)", index, parsed.Blocks[index].Type, blockType, parsed.Blocks)
		}
	}
	if parsed.Blocks[4].ID != "h3" || parsed.Blocks[5].ID != "p2" {
		t.Fatalf("shifted block ids = %q %q", parsed.Blocks[4].ID, parsed.Blocks[5].ID)
	}
}

func TestMarkdownTaskGroupIncludesIndentedChildren(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "a", Type: markdowndoc.BlockTask, Text: "parent"},
		{ID: "b", Type: markdowndoc.BlockTask, Text: "child", Indent: 1},
		{ID: "c", Type: markdowndoc.BlockTask, Text: "other"},
	}}
	start, end := MarkdownTaskGroup(document, 0)
	if start != 0 || end != 2 {
		t.Fatalf("parent group = [%d, %d), want [0, 2)", start, end)
	}
	start, end = MarkdownTaskGroup(document, 1)
	if start != 1 || end != 2 {
		t.Fatalf("child group = [%d, %d), want [1, 2)", start, end)
	}
}

func TestMoveMarkdownTaskGroupReordersWithChildren(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "a", Type: markdowndoc.BlockTask, Text: "first"},
		{ID: "b", Type: markdowndoc.BlockTask, Text: "second"},
		{ID: "c", Type: markdowndoc.BlockTask, Text: "child", Indent: 1},
		{ID: "d", Type: markdowndoc.BlockParagraph, Text: "tail"},
	}}
	moved, index := MoveMarkdownTaskGroup(document, 1, 0)
	if index != 0 || moved.Blocks[0].ID != "b" || moved.Blocks[1].ID != "c" || moved.Blocks[2].ID != "a" || moved.Blocks[3].ID != "d" {
		t.Fatalf("move second to top = index %d blocks %#v", index, moved.Blocks)
	}
	moved, index = MoveMarkdownTaskGroup(document, 1, 4)
	if index != 2 || moved.Blocks[0].ID != "a" || moved.Blocks[1].ID != "d" || moved.Blocks[2].ID != "b" || moved.Blocks[3].ID != "c" {
		t.Fatalf("move second past tail = index %d blocks %#v", index, moved.Blocks)
	}
	unchanged, index := MoveMarkdownTaskGroup(document, 1, 1)
	if index != 1 || unchanged.Blocks[1].ID != "b" {
		t.Fatalf("no-op move = index %d blocks %#v", index, unchanged.Blocks)
	}
}

func TestMarkdownTaskLiveDestUsesLineMidpoints(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "a", Type: markdowndoc.BlockTask, Text: "one"},
		{ID: "b", Type: markdowndoc.BlockTask, Text: "two"},
		{ID: "c", Type: markdowndoc.BlockTask, Text: "three"},
	}}
	_, _, ranges := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	lines := []textFieldLine{
		{start: ranges[0].Start, end: ranges[0].End},
		{start: ranges[1].Start, end: ranges[1].End},
		{start: ranges[2].Start, end: ranges[2].End},
	}
	if dest := markdownTaskLiveDest(document, ranges, 1, 0, 24, lines); dest != 0 {
		t.Fatalf("above first midpoint = %d, want 0", dest)
	}
	if dest := markdownTaskLiveDest(document, ranges, 1, 36, 24, lines); dest != 1 {
		t.Fatalf("over self = %d, want 1", dest)
	}
	if dest := markdownTaskLiveDest(document, ranges, 1, 70, 24, lines); dest != 3 {
		t.Fatalf("past last midpoint = %d, want 3", dest)
	}
}

func TestMarkdownTaskDropAndNudgeDest(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "a", Type: markdowndoc.BlockTask, Text: "one"},
		{ID: "b", Type: markdowndoc.BlockTask, Text: "two"},
		{ID: "c", Type: markdowndoc.BlockTask, Text: "three"},
	}}
	_, _, ranges := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	if dest := MarkdownTaskDropDest(document, ranges, 1, ranges[0].TextStart); dest != 0 {
		t.Fatalf("drop onto first = %d, want 0", dest)
	}
	if dest := MarkdownTaskDropDest(document, ranges, 1, ranges[2].TextStart); dest != 3 {
		t.Fatalf("drop onto last = %d, want 3", dest)
	}
	if dest := MarkdownTaskDropDest(document, ranges, 1, ranges[1].TextStart); dest != 1 {
		t.Fatalf("drop onto self = %d, want 1", dest)
	}
	if dest := MarkdownTaskNudgeDest(document, 1, -1); dest != 0 {
		t.Fatalf("nudge up = %d, want 0", dest)
	}
	if dest := MarkdownTaskNudgeDest(document, 1, 1); dest != 3 {
		t.Fatalf("nudge down = %d, want 3", dest)
	}
}

func TestProjectMarkdownDocumentKeepsEmptyParagraphFullHeight(t *testing.T) {
	style := woxui.TextStyle{Size: 14}
	cases := []struct {
		name  string
		first string
		next  markdowndoc.Block
	}{
		{name: "paragraph-blank-paragraph", first: "first", next: markdowndoc.Block{Type: markdowndoc.BlockParagraph, Text: "second"}},
		{name: "paragraph-blank-heading", first: "FCP", next: markdowndoc.Block{Type: markdowndoc.BlockHeading2, Text: "v2.0.0.beta3"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			document := markdowndoc.Document{Blocks: []markdowndoc.Block{
				{Type: markdowndoc.BlockParagraph, Text: tc.first},
				{Type: markdowndoc.BlockParagraph},
				tc.next,
			}}
			value, runs, _ := ProjectMarkdownDocument(document, style, ControlTheme{})
			wantValue := tc.first + "\n\n" + tc.next.Text
			if value != wantValue {
				t.Fatalf("projection = %q, want %q", value, wantValue)
			}
			fields := MarkdownFieldRuns(runs)
			lines := textFieldRichLines(value, nil, style, 400, true, fields)
			layout := textFieldLayoutLines(lines, 24)
			wantLine2Top := 24 + markdownParagraphGap + 24
			if tc.next.Type == markdowndoc.BlockHeading2 {
				wantLine2Top += markdownHeading2GapBefore
			}
			if layout.box(1) != 24 || layout.top(1) != 24+markdownParagraphGap || layout.top(2) != wantLine2Top {
				t.Fatalf("empty line box=%v top1=%v top2=%v, want box=24 top1=%v top2=%v",
					layout.box(1), layout.top(1), layout.top(2), 24+markdownParagraphGap, wantLine2Top)
			}

			caretOffset := utf8.RuneCountInString(tc.first + "\n")
			state := woxui.TextEditingState{
				Text:      value,
				Selection: woxui.TextSelection{Anchor: caretOffset, Focus: caretOffset},
			}
			caret := textFieldCursorRect(state, style, fields, 1000, 24, 0, woxui.Rect{Width: 400, Height: 200}, true, nil, textFieldWrap{})
			if caret.Height != 24 || caret.Y != 24+markdownParagraphGap {
				t.Fatalf("caret on empty line = %+v, want Height=24 Y=%v", caret, 24+markdownParagraphGap)
			}

			typed := markdowndoc.Document{Blocks: []markdowndoc.Block{
				{Type: markdowndoc.BlockParagraph, Text: tc.first},
				{Type: markdowndoc.BlockParagraph, Text: "a"},
				tc.next,
			}}
			typedValue, typedRuns, _ := ProjectMarkdownDocument(typed, style, ControlTheme{})
			typedLines := textFieldRichLines(typedValue, nil, style, 400, true, MarkdownFieldRuns(typedRuns))
			typedLayout := textFieldLayoutLines(typedLines, 24)
			if typedLayout.top(1) != 24+markdownParagraphGap {
				t.Fatalf("line 1 top after typing = %v, want %v", typedLayout.top(1), 24+markdownParagraphGap)
			}
		})
	}
}

func TestProjectMarkdownDocumentHeadingLineHeight(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		document := markdowndoc.Document{Blocks: []markdowndoc.Block{
			{Type: markdowndoc.BlockHeading1, Text: "Heading"},
			{Type: markdowndoc.BlockParagraph, Text: "body"},
		}}
		style := woxui.TextStyle{Size: 14 * scale}
		value, runs, _ := ProjectMarkdownDocument(document, style, ControlTheme{})
		lines := textFieldRichLines(value, nil, style, 400, true, MarkdownFieldRuns(runs))
		layout := textFieldLayoutLines(lines, 21*scale)
		wantHeadingBox := (22 * scale) * 1.4
		if layout.box(0) != wantHeadingBox || layout.box(1) != 21*scale {
			t.Fatalf("scale %v: heading and body boxes = %v, %v (want %v, %v)", scale, layout.box(0), layout.box(1), wantHeadingBox, 21*scale)
		}
	}
}

func TestProjectMarkdownDocumentKeepsExtraBlankLinesFullHeight(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{Type: markdowndoc.BlockParagraph, Text: "first"},
		{Type: markdowndoc.BlockParagraph},
		{Type: markdowndoc.BlockParagraph},
		{Type: markdowndoc.BlockParagraph, Text: "second"},
	}}
	value, runs, _ := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	lines := textFieldRichLines(value, nil, woxui.TextStyle{Size: 14}, 400, true, MarkdownFieldRuns(runs))
	layout := textFieldLayoutLines(lines, 24)
	if layout.box(1) != 24 || layout.box(2) != 24 || layout.top(len(lines)-1) != 24*3+markdownParagraphGap {
		t.Fatalf("boxes=(%v,%v) tops end at %v across %d lines, want two full blank lines plus paragraph gap",
			layout.box(1), layout.box(2), layout.top(len(lines)-1), len(lines))
	}
}

func TestProjectMarkdownDocumentSpacesAdjacentParagraphs(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{Type: markdowndoc.BlockParagraph, Text: "first"},
		{Type: markdowndoc.BlockHeading2, Text: "Title"},
		{Type: markdowndoc.BlockBullet, Text: "item"},
		{Type: markdowndoc.BlockBullet, Text: "next"},
		{Type: markdowndoc.BlockParagraph, Text: "second"},
	}}
	value, runs, _ := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	if value != "first\nTitle\n• item\n• next\nsecond" {
		t.Fatalf("projection = %q", value)
	}
	if gap := markdownDocRunGap(runs, utf8.RuneCountInString("first")); gap != markdownParagraphGap {
		t.Fatalf("paragraph gap = %v, want %v", gap, markdownParagraphGap)
	}
	if gap := markdownDocRunGap(runs, utf8.RuneCountInString("first\nTitle")); gap != markdownParagraphGap {
		t.Fatalf("heading gap = %v, want %v", gap, markdownParagraphGap)
	}
	if gap := markdownDocRunGap(runs, utf8.RuneCountInString("first\nTitle\n• item")); gap != 0 {
		t.Fatalf("list item gap = %v, want list items to stay compact", gap)
	}
	if gap := markdownDocRunGap(runs, utf8.RuneCountInString("first\nTitle\n• item\n• next")); gap != markdownParagraphGap {
		t.Fatalf("last list item gap = %v, want %v", gap, markdownParagraphGap)
	}
	if gap := markdownDocRunGap(runs, utf8.RuneCountInString(value)); gap != 0 {
		t.Fatalf("last block gap = %v, want 0", gap)
	}
	_, zoomed, _ := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 28}, ControlTheme{})
	if gap := markdownDocRunGap(zoomed, utf8.RuneCountInString("first")); gap != markdownParagraphGap*2 {
		t.Fatalf("zoomed paragraph gap = %v, want %v", gap, markdownParagraphGap*2)
	}
	if gap := markdownDocRunGapBefore(zoomed, utf8.RuneCountInString("first\n")); gap != markdownHeading2GapBefore*2 {
		t.Fatalf("zoomed heading top gap = %v, want %v", gap, markdownHeading2GapBefore*2)
	}
	fields := MarkdownFieldRuns(runs)
	lines := textFieldRichLines(value, nil, woxui.TextStyle{Size: 14}, 400, true, fields)
	layout := textFieldLayoutLines(lines, 24)
	// first -> Title collapses max(10, 20)=20; Title (box 18*1.4) -> bullet uses 10; bullets stay tight; last bullet -> second uses 10.
	headingBox := float32(18) * 1.4
	wantTitleTop := 24 + markdownHeading2GapBefore
	wantBulletTop := wantTitleTop + headingBox + markdownParagraphGap
	wantSecondTop := wantBulletTop + 24 + 24 + markdownParagraphGap
	if layout.top(1) != wantTitleTop || layout.top(2) != wantBulletTop || layout.top(4) != wantSecondTop {
		t.Fatalf("tops = %v %v %v, want %v %v %v", layout.top(1), layout.top(2), layout.top(4), wantTitleTop, wantBulletTop, wantSecondTop)
	}
}

func TestProjectMarkdownDocumentHeadingTopSpacingRules(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{Type: markdowndoc.BlockHeading1, Text: "Top"},
		{Type: markdowndoc.BlockHeading2, Text: "Sub"},
		{Type: markdowndoc.BlockTask, Text: "a"},
		{Type: markdowndoc.BlockTask, Text: "b"},
		{Type: markdowndoc.BlockHeading2, Text: "Next"},
		{Type: markdowndoc.BlockHeading3, Text: ""},
		{Type: markdowndoc.BlockParagraph, Text: "after"},
	}}
	_, runs, ranges := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	if got := markdownDocRunGapBefore(runs, ranges[0].TextStart); got != 0 {
		t.Fatalf("first heading gapBefore = %v, want 0", got)
	}
	if got := markdownDocRunGapBefore(runs, ranges[1].TextStart); got != markdownParagraphGap {
		t.Fatalf("consecutive H2 gapBefore = %v, want %v", got, markdownParagraphGap)
	}
	if got := markdownDocRunGap(runs, ranges[2].TextEnd); got != 0 {
		t.Fatalf("task-to-task gap = %v, want 0", got)
	}
	if got := markdownDocRunGap(runs, ranges[3].TextEnd); got != markdownParagraphGap {
		t.Fatalf("last task gap = %v, want %v", got, markdownParagraphGap)
	}
	if got := markdownDocRunGapBefore(runs, ranges[4].TextStart); got != markdownHeading2GapBefore {
		t.Fatalf("heading after tasks gapBefore = %v, want %v", got, markdownHeading2GapBefore)
	}
	if got := markdownDocRunGap(runs, ranges[4].TextEnd); got != markdownParagraphGap {
		t.Fatalf("heading after gap = %v, want %v", got, markdownParagraphGap)
	}
	if got := markdownDocRunGapBefore(runs, ranges[5].TextStart); got != markdownParagraphGap {
		t.Fatalf("empty heading after heading gapBefore = %v, want %v", got, markdownParagraphGap)
	}
	if got := markdownDocRunLineBox(runs, ranges[5].TextStart); got != float32(16)*1.4 {
		t.Fatalf("empty heading lineBox = %v, want %v", got, float32(16)*1.4)
	}
}

func TestProjectMarkdownSegmentAddsHeadingGapAfterStructuralBlock(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "t", Type: markdowndoc.BlockTable, Table: &markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}}}}},
		{ID: "h", Type: markdowndoc.BlockHeading2, Text: "Ref"},
	}}
	segment := MarkdownDocumentSegment{Start: 1, End: 2}
	_, runs, ranges := ProjectMarkdownSegment(document, segment, woxui.TextStyle{Size: 14}, ControlTheme{})
	want := markdownHeading2GapBefore - markdownEditorSegmentGap
	if got := markdownDocRunGapBefore(runs, ranges[0].TextStart); got != want {
		t.Fatalf("post-table heading gapBefore = %v, want %v", got, want)
	}
}

func markdownDocRunGap(runs []MarkdownTextRun, end int) float32 {
	gap := float32(0)
	for _, run := range runs {
		if run.End == end && run.BlockGap > gap {
			gap = run.BlockGap
		}
	}
	return gap
}

func markdownDocRunGapBefore(runs []MarkdownTextRun, start int) float32 {
	gap := float32(0)
	for _, run := range runs {
		if run.Start == start && run.BlockGapBefore > gap {
			gap = run.BlockGapBefore
		}
	}
	return gap
}

func markdownDocRunLineBox(runs []MarkdownTextRun, start int) float32 {
	box := float32(0)
	for _, run := range runs {
		if run.Start == start && run.LineBox > box {
			box = run.LineBox
		}
	}
	return box
}

func TestProjectMarkdownDocumentUsesSharedListGutters(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{Type: markdowndoc.BlockBullet, Text: "bullet"},
		{Type: markdowndoc.BlockOrdered, Text: "ordered"},
	}}
	_, runs, _ := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	markers := make([]TextFieldRichRun, 0, 2)
	for _, run := range runs {
		if run.ListMarker != "" {
			markers = append(markers, run.FieldRun())
		}
	}
	if len(markers) != 2 {
		t.Fatalf("list marker runs = %d, want 2", len(markers))
	}
	bullet, ordered := markers[0], markers[1]
	if bullet.Advance != 16 || ordered.Advance != 24 || bullet.Paint == nil || ordered.Paint == nil {
		t.Fatalf("list gutters = %v/%v, want painted 16/24", bullet.Advance, ordered.Advance)
	}
}

func TestMarkdownTaskAtCaret(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "plain"},
		{ID: "t", Type: markdowndoc.BlockTask, Text: "task"},
	}}
	_, _, ranges := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	if index := MarkdownTaskAtCaret(document, ranges, woxui.TextSelection{Focus: ranges[0].TextStart}); index != -1 {
		t.Fatalf("caret in paragraph = %d, want -1", index)
	}
	if index := MarkdownTaskAtCaret(document, ranges, woxui.TextSelection{Focus: ranges[1].TextStart}); index != 1 {
		t.Fatalf("caret in task = %d, want 1", index)
	}
}

func TestMarkdownEditorTaskReorderHandleFollowsCaret(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "plain"},
		{ID: "t", Type: markdowndoc.BlockTask, Text: "task"},
	}}
	_, _, ranges := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	segment := MarkdownDocumentSegment{Start: 0, End: 2}
	started := false
	props := MarkdownEditorProps{
		Document: document, Selection: woxui.TextSelection{Focus: ranges[1].TextStart}, Focused: true,
		ReorderingTask: -1, OnReorderTaskStart: func(int) { started = true }, OnReorderTaskDrag: func(int, float32) {},
	}
	handle := markdownEditorTaskReorderHandle(props, segment, ranges)
	if handle == nil || handle.Start != ranges[1].Start || handle.End != ranges[1].End || handle.Size != 16 {
		t.Fatalf("caret on task handle = %#v, want range %+v", handle, ranges[1])
	}
	handle.OnPanStart()
	if !started {
		t.Fatal("handle pan must start a reorder")
	}
	props.Selection = woxui.TextSelection{Focus: ranges[0].TextStart}
	if handle := markdownEditorTaskReorderHandle(props, segment, ranges); handle != nil {
		t.Fatal("caret on a paragraph must hide the reorder handle")
	}
	hovered := -2
	props.Focused = false
	props.HoveredTask = 1
	props.OnHoverTask = func(block int) { hovered = block }
	handle = markdownEditorTaskReorderHandle(props, segment, ranges)
	if handle == nil || handle.Start != ranges[1].Start {
		t.Fatalf("hover on task handle = %#v", handle)
	}
	markdownEditorHoverTask(props, ranges)(ranges[1].TextStart, true)
	if hovered != 1 {
		t.Fatalf("hover task = %d, want 1", hovered)
	}
}

func TestSelectionAcrossDividerDoesNotPanic(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{Type: markdowndoc.BlockParagraph, Text: "before", Spans: []markdowndoc.Span{{Start: 0, End: 6, Bold: true}}},
		{Type: markdowndoc.BlockDivider},
		{Type: markdowndoc.BlockParagraph, Text: "after", Spans: []markdowndoc.Span{{Start: 0, End: 5, Bold: true}}},
	}}
	value, _, ranges := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	all := woxui.TextSelection{Anchor: 0, Focus: len([]rune(value))}
	if formats := MarkdownActiveFormats(document, ranges, all); !formats["bold"] {
		t.Fatalf("select-all formats = %#v, want bold from the text blocks", formats)
	}
	updated := ToggleMarkdownInline(document, ranges, all, "bold", "")
	if len(updated.Blocks[0].Spans) != 0 || len(updated.Blocks[2].Spans) != 0 || len(updated.Blocks[1].Spans) != 0 {
		t.Fatalf("toggle bold across divider = %#v, want bold removed from text and none on the divider", updated.Blocks)
	}
}

// typeMarkdownLine replays a line one rune at a time through the editor projection, the way the note
// window reparses the backing text on every keystroke.
func typeMarkdownLine(line string) markdowndoc.Document {
	document := markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{{Type: markdowndoc.BlockParagraph}}}
	for _, char := range line {
		text, _, _ := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
		document = DocumentFromEditor(text+string(char), document)
	}
	return document
}

func TestTypingTaskPrefixCreatesTaskBlock(t *testing.T) {
	for _, testCase := range []struct {
		line    string
		checked bool
	}{
		{"- [ ] buy milk", false},
		{"- [x] buy milk", true},
		{"[ ] buy milk", false},
		{"[x] buy milk", true},
	} {
		document := typeMarkdownLine(testCase.line)
		if len(document.Blocks) != 1 {
			t.Fatalf("typing %q produced %d blocks, want 1", testCase.line, len(document.Blocks))
		}
		block := document.Blocks[0]
		if block.Type != markdowndoc.BlockTask || block.Checked != testCase.checked || block.Text != "buy milk" {
			t.Fatalf("typing %q = type %s checked %v text %q, want task checked %v text %q",
				testCase.line, block.Type, block.Checked, block.Text, testCase.checked, "buy milk")
		}
	}
}

func TestTypingBulletAndOrderedPrefixesStayLists(t *testing.T) {
	for _, testCase := range []struct {
		line      string
		blockType markdowndoc.BlockType
		text      string
	}{
		{"- buy milk", markdowndoc.BlockBullet, "buy milk"},
		{"1. buy milk", markdowndoc.BlockOrdered, "buy milk"},
		{"- 1. buy milk", markdowndoc.BlockBullet, "1. buy milk"},
		{"- [draft] buy milk", markdowndoc.BlockBullet, "[draft] buy milk"},
	} {
		document := typeMarkdownLine(testCase.line)
		if len(document.Blocks) != 1 {
			t.Fatalf("typing %q produced %d blocks, want 1", testCase.line, len(document.Blocks))
		}
		block := document.Blocks[0]
		if block.Type != testCase.blockType || block.Text != testCase.text {
			t.Fatalf("typing %q = type %s text %q, want type %s text %q",
				testCase.line, block.Type, block.Text, testCase.blockType, testCase.text)
		}
	}
}

type fixedWidthMeasurer struct {
	charWidth float32
}

func (m fixedWidthMeasurer) MeasureText(text string, _ woxui.TextStyle) (woxui.TextMetrics, error) {
	return woxui.TextMetrics{Size: woxui.Size{Width: float32(len([]rune(text))) * m.charWidth, Height: 16}}, nil
}

func TestLineGutterContinuationAndMultiLineIndent(t *testing.T) {
	style := woxui.TextStyle{Size: 14}
	gutterW := documentQuoteWidth(14)
	measurer := fixedWidthMeasurer{charWidth: 8}

	// Single quote line that wraps across 3 visual lines: line 0 has indent 0, lines 1+ have indent == gutterW.
	// ProjectMarkdownDocument emits a LeadingBar run across [0, len] followed by body text runs starting at 2.
	value := "│ aaaaaaaaa bbbbbbbbb ccccccccc"
	runs := []TextFieldRichRun{
		{Start: 0, End: len([]rune(value)), Style: style, LineGutter: true, LineGutterWidth: gutterW},
		{Start: 2, End: len([]rune(value)), Style: style},
	}
	lines := textFieldRichLines(value, measurer, style, 100, true, runs)
	if len(lines) < 3 {
		t.Fatalf("expected >=3 wrapped lines, got %d: %+v", len(lines), lines)
	}
	if lines[0].indent != 0 {
		t.Fatalf("first line indent = %v, want 0 (no double indent)", lines[0].indent)
	}
	for i := 1; i < len(lines); i++ {
		if lines[i].indent != gutterW {
			t.Fatalf("wrapped line %d indent = %v, want %v", i, lines[i].indent, gutterW)
		}
	}

	// Un-split hard newline inside a LineGutter run (including an empty line): line 0 indent 0, later lines indent == gutterW.
	multi := "│ first\n\nsecond"
	multiRuns := []TextFieldRichRun{
		{Start: 0, End: len([]rune(multi)), Style: style, LineGutter: true, LineGutterWidth: gutterW},
		{Start: 2, End: len([]rune(multi)), Style: style},
	}
	multiLines := textFieldRichLines(multi, measurer, style, 200, true, multiRuns)
	if len(multiLines) != 3 {
		t.Fatalf("expected 3 lines for hard-break quote, got %d: %+v", len(multiLines), multiLines)
	}
	if multiLines[0].indent != 0 || multiLines[1].indent != gutterW || multiLines[2].indent != gutterW {
		t.Fatalf("multi-line indents = [%v, %v, %v], want [0, %v, %v]", multiLines[0].indent, multiLines[1].indent, multiLines[2].indent, gutterW, gutterW)
	}

	// Empty quote line projected from BlockQuote keeps indent 0 (prefix "│ " reserves the gutter).
	emptyDoc := markdowndoc.Document{Blocks: []markdowndoc.Block{{ID: "q", Type: markdowndoc.BlockQuote, Text: ""}}}
	emptyVal, emptyRuns, _ := ProjectMarkdownDocument(emptyDoc, style, ControlTheme{})
	emptyLines := textFieldRichLines(emptyVal, measurer, style, 200, true, MarkdownFieldRuns(emptyRuns))
	if len(emptyLines) != 1 || emptyLines[0].indent != 0 {
		t.Fatalf("empty quote line = %+v, want single line with indent 0", emptyLines)
	}

	// Nested blockquote parsed into adjacent BlockQuote blocks keeps indent 0 on each line (no double indent).
	nestedDoc := markdowndoc.ParseMarkdown("> outer\n>> inner")
	nestedVal, nestedRuns, _ := ProjectMarkdownDocument(nestedDoc, style, ControlTheme{})
	nestedLines := textFieldRichLines(nestedVal, measurer, style, 200, true, MarkdownFieldRuns(nestedRuns))
	if len(nestedLines) != 2 || nestedLines[0].indent != 0 || nestedLines[1].indent != 0 {
		t.Fatalf("nested quote lines = %+v, want 2 lines with indent 0", nestedLines)
	}
}
