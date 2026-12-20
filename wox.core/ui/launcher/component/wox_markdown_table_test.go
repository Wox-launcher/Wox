package component

import (
	"fmt"
	"testing"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/markdowndoc"
)

func TestMarkdownTextRunFieldRunUsesGenericDecorations(t *testing.T) {
	run := MarkdownTextRun{Start: 0, End: 1, Style: woxui.TextStyle{Size: 14}, Color: DocumentListMarkerColor, Checkbox: true, Checked: true}
	field := run.FieldRun()
	if field.Advance <= 0 || !field.HideText || !field.HangingIndent || field.Paint == nil {
		t.Fatalf("checkbox run was not converted to a generic paint hook: %#v", field)
	}
	quote := MarkdownTextRun{Start: 0, End: 4, Style: woxui.TextStyle{Size: 14}, Color: DocumentListMarkerColor, LeadingBar: true}.FieldRun()
	if !quote.LineGutter || quote.PaintLineGutter == nil {
		t.Fatalf("quote run was not converted to a line gutter: %#v", quote)
	}
	rule := MarkdownTextRun{Start: 0, End: 8, Color: woxui.Color{A: 255}, HorizontalRule: true}.FieldRun()
	if !rule.HideText || rule.Paint == nil {
		t.Fatalf("divider run was not converted to a custom paint: %#v", rule)
	}
}

func TestMarkdownActiveFormatsForTableIgnoreOutsideBullet(t *testing.T) {
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}}, {{Text: "1"}}}}
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "t", Type: markdowndoc.BlockTable, Table: &table},
		{ID: "b", Type: markdowndoc.BlockBullet, Text: "example"},
	}}
	formats := MarkdownActiveFormatsForTable(document, 0, 1, 0)
	if formats["bullet"] || !formats["table"] {
		t.Fatalf("focused table cell = %#v, want table without leftover bullet", formats)
	}
}

func TestInsertAndDeleteTableRowsKeepAGrid(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{{Type: markdowndoc.BlockParagraph}}}
	document, index := InsertMarkdownTable(document, nil, woxui.TextSelection{})
	if document.Blocks[index].Table == nil || len(document.Blocks[index].Table.Rows) != 2 {
		t.Fatalf("inserted table = %#v", document.Blocks[index])
	}
	expanded := InsertMarkdownTableRow(document, index, 0)
	if len(expanded.Blocks[index].Table.Rows) != 3 {
		t.Fatalf("insert row = %#v", expanded.Blocks[index].Table)
	}
	expanded = InsertMarkdownTableColumn(expanded, index, 0)
	if markdownTableColumns(*expanded.Blocks[index].Table) != 4 {
		t.Fatalf("insert column = %#v", expanded.Blocks[index].Table)
	}
	shrunk := DeleteMarkdownTableColumn(expanded, index, 0)
	if markdownTableColumns(*shrunk.Blocks[index].Table) != 3 {
		t.Fatalf("delete column = %#v", shrunk.Blocks[index].Table)
	}
	removed := DeleteMarkdownTable(shrunk, index)
	if len(removed.Blocks) == 0 || removed.Blocks[0].Type == markdowndoc.BlockTable {
		t.Fatalf("delete table = %#v", removed.Blocks)
	}
}

func TestEnsureMarkdownImageEditGapsInsertsCaretParagraphs(t *testing.T) {
	document := ensureMarkdownImageEditGaps(markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "img", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "shot.png"}},
	}})
	segments := MarkdownDocumentSegments(document)
	if len(segments) != 3 || segments[0].Structural() || !segments[1].Image || segments[2].Structural() {
		t.Fatalf("image edit gaps = %#v", segments)
	}
}

func TestMarkdownEditorImageSizeAppliesScaleAfterHeightFit(t *testing.T) {
	image := &woxui.Image{Width: 800, Height: 1200}
	meta := &markdowndoc.Image{Width: 800, Height: 1200}
	fullW, fullH := markdownEditorImageSize(image, meta, 380, 1, 0)
	if fullH != MarkdownEditorImageMaxHeight {
		t.Fatalf("full tall image = %.0fx%.0f, want height %v", fullW, fullH, MarkdownEditorImageMaxHeight)
	}
	small := &markdowndoc.Image{Width: 800, Height: 1200, Scale: 90}
	smallW, smallH := markdownEditorImageSize(image, small, 380, 1, 0)
	if smallW >= fullW || smallH >= fullH {
		t.Fatalf("90%% tall image = %.0fx%.0f, want smaller than %.0fx%.0f", smallW, smallH, fullW, fullH)
	}
	if smallW != fullW*0.9 || smallH != fullH*0.9 {
		t.Fatalf("90%% tall image = %.0fx%.0f, want 90%% of %.0fx%.0f", smallW, smallH, fullW, fullH)
	}
}

func TestMarkdownEditorImageSizeScalesWidePictures(t *testing.T) {
	image := &woxui.Image{Width: 1600, Height: 800}
	fullW, fullH := markdownEditorImageSize(image, &markdowndoc.Image{Scale: 0}, 320, 1, 0)
	if fullW != 320 || fullH != 160 {
		t.Fatalf("full wide image = %.0fx%.0f, want 320x160", fullW, fullH)
	}
	halfW, halfH := markdownEditorImageSize(image, &markdowndoc.Image{Scale: 50}, 320, 1, 0)
	if halfW != 160 || halfH != 80 {
		t.Fatalf("50%% wide image = %.0fx%.0f, want 160x80", halfW, halfH)
	}
}

func TestMarkdownEditorImageTapHitsCenteredPicture(t *testing.T) {
	if !markdownEditorImageTapHitsPicture(woxui.Point{X: 160, Y: 40}, 320, 200, 80) {
		t.Fatal("center of the picture should select the image")
	}
	if markdownEditorImageTapHitsPicture(woxui.Point{X: 8, Y: 40}, 320, 200, 80) {
		t.Fatal("padding beside the picture should move the caret instead of selecting the image")
	}
}

func TestMarkdownDocumentSegmentsTreatImagesAsStructural(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "img", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "shot.png", FileName: "shot.png"}},
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "after"},
	}}
	segments := MarkdownDocumentSegments(document)
	if len(segments) != 2 || !segments[0].Image || segments[0].Table || segments[1].Structural() {
		t.Fatalf("image segments = %#v", segments)
	}
	value, _, ranges := ProjectMarkdownDocument(document, woxui.TextStyle{Size: 14}, ControlTheme{})
	if value != "after" || len(ranges) != 1 || ranges[0].Block != 1 {
		t.Fatalf("image projection = %q %#v", value, ranges)
	}
}

func TestWoxMarkdownEditorHidesImageActionsUntilSelected(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "img", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "shot.png", FileName: "shot.png", Width: 400, Height: 200}},
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "caption"},
	}}
	props := func(focused int) MarkdownEditorProps {
		return MarkdownEditorProps{
			ID: "notes.editor", Document: document, Width: 320, Height: 240, LineHeight: 24,
			Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
			Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}, BodyText: woxui.Color{A: 255}, Focus: woxui.Color{R: 80, G: 160, B: 255, A: 255}},
			FocusedImageBlock: focused, OnImageFocus: func(int) {}, OnImageScale: func(int, int) {}, OnImageDelete: func(int) {},
			ImageActionLabels: MarkdownImageActionLabels{Smaller: "Smaller", Larger: "Larger", Delete: "Delete image"},
			ResolveImage:      func(markdowndoc.Image) *woxui.Image { return &woxui.Image{Width: 400, Height: 200} },
		}
	}
	idle := WoxMarkdownEditor(props(-1))
	focused := WoxMarkdownEditor(props(0))
	if overlay := noteEditorFloatingOverlay(t, idle); overlay != nil {
		t.Fatalf("idle image floating overlay = %#v, want nil", overlay)
	}
	if _, ok := markdownEditorImageChromeOrNil(t, idle); ok {
		t.Fatal("idle image should not reserve an in-flow toolbar slot above the picture")
	}
	if _, ok := markdownEditorImageChromeOrNil(t, focused); ok {
		t.Fatal("focused image should not insert an in-flow toolbar slot above the picture")
	}
	overlay := noteEditorFloatingOverlay(t, focused)
	if overlay == nil {
		t.Fatal("focused image missing floating toolbar overlay")
	}
	if !overlay.AnchorRight || overlay.AnchorKey != "notes.editor.image.img.anchor" {
		t.Fatalf("focused image overlay = %#v, want AnchorRight anchored to image", overlay)
	}
	focusedIDs := markdownTableActionIDs(overlay.Child)
	for _, id := range []string{"notes.editor.image.img.image-smaller", "notes.editor.image.img.image-larger", "notes.editor.image.img.image-delete"} {
		if !focusedIDs[id] {
			t.Fatalf("focused image missing %s in %#v", id, focusedIDs)
		}
	}
	idlePicture := markdownEditorImagePictureBox(t, idle)
	focusedPicture := markdownEditorImagePictureBox(t, focused)
	if idlePicture.BorderWidth != 0 || focusedPicture.BorderWidth != 2 {
		t.Fatalf("image highlight idle/focused = %.0f/%.0f, want 0 then 2", idlePicture.BorderWidth, focusedPicture.BorderWidth)
	}
}

func TestWoxMarkdownEditorDocumentSelectedHighlightsImages(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "img", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "shot.png", FileName: "shot.png", Width: 400, Height: 200}},
		{ID: "after", Type: markdowndoc.BlockParagraph, Text: "after"},
	}}
	editor := WoxMarkdownEditor(MarkdownEditorProps{
		ID: "notes.editor", Document: document, Width: 320, Height: 240, LineHeight: 24,
		Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
		Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}, BodyText: woxui.Color{A: 255}, Focus: woxui.Color{R: 80, G: 160, B: 255, A: 255}},
		DocumentSelected:  true,
		FocusedImageBlock: 0,
		OnImageFocus:      func(int) {},
		OnImageScale:      func(int, int) {},
		OnImageDelete:     func(int) {},
		ImageActionLabels: MarkdownImageActionLabels{Smaller: "Smaller", Larger: "Larger", Delete: "Delete image"},
		ResolveImage:      func(markdowndoc.Image) *woxui.Image { return &woxui.Image{Width: 400, Height: 200} },
	})
	if overlay := noteEditorFloatingOverlay(t, editor); overlay != nil {
		t.Fatalf("document select-all showed floating image toolbar = %#v", overlay)
	}
	picture := markdownEditorImagePictureBox(t, editor)
	if picture.BorderWidth != 2 {
		t.Fatalf("document select-all image highlight = %.0f, want 2", picture.BorderWidth)
	}
}

func TestWoxMarkdownEditorPlacesImageDeleteOnTheRight(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "img", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "shot.png", FileName: "shot.png", Width: 400, Height: 200}},
	}}
	overlay := noteEditorFloatingOverlay(t, WoxMarkdownEditor(MarkdownEditorProps{
		ID: "notes.editor", Document: document, Width: 320, Height: 240, LineHeight: 24,
		Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
		Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}, BodyText: woxui.Color{A: 255}},
		FocusedImageBlock: 0, OnImageFocus: func(int) {}, OnImageScale: func(int, int) {}, OnImageDelete: func(int) {},
		ImageActionLabels: MarkdownImageActionLabels{Smaller: "Smaller", Larger: "Larger", Delete: "Delete image"},
		ResolveImage:      func(markdowndoc.Image) *woxui.Image { return &woxui.Image{Width: 400, Height: 200} },
	}))
	if overlay == nil {
		t.Fatal("missing floating image toolbar overlay")
	}
	capsule, ok := overlay.Child.(woxwidget.Container)
	if !ok || !capsule.Floating {
		t.Fatalf("image toolbar capsule = %#v, want floating Container", overlay.Child)
	}
	toolbar, ok := capsule.Child.(woxwidget.Flex)
	if !ok || toolbar.Axis != woxwidget.Horizontal || len(toolbar.Children) != 3 {
		t.Fatalf("image toolbar = %#v, want leading actions, divider, and trailing delete", capsule.Child)
	}
	left := markdownTableActionIDs(toolbar.Children[0])
	right := markdownTableActionIDs(toolbar.Children[2])
	if left["notes.editor.image.img.image-delete"] || !right["notes.editor.image.img.image-delete"] {
		t.Fatalf("delete placement = left %#v right %#v, want delete only on the right", left, right)
	}
	if !left["notes.editor.image.img.image-smaller"] || !left["notes.editor.image.img.image-larger"] {
		t.Fatalf("left image actions = %#v, want scale controls on the left", left)
	}
	confirmWidget, ok := toolbar.Children[2].(woxwidget.Stateful)
	confirmProps, okProps := confirmWidget.Widget.(ConfirmIconButtonProps)
	if !ok || !okProps || !confirmProps.Tooltip {
		t.Fatalf("image delete button = %#v, want WoxConfirmIconButton with Tooltip=true", toolbar.Children[2])
	}
}

func TestWoxMarkdownEditorKeepsImageSkeletonWithoutFilename(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "img", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "shot.png", FileName: "clipboard.png", Width: 400, Height: 200}},
	}}
	editor := WoxMarkdownEditor(MarkdownEditorProps{
		ID: "notes.editor", Document: document, Width: 320, Height: 240, LineHeight: 24,
		Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
		Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{BodyText: woxui.Color{A: 255}},
		MissingImageLabel: "Image is missing",
	})
	if _, ok := findMarkdownEditorTextBlock(noteEditorColumn(t, editor)); ok {
		t.Fatal("sized image should reserve a blank skeleton, not filename or missing-image text")
	}
}

func findMarkdownEditorTextBlock(widget woxwidget.Widget) (woxwidget.TextBlock, bool) {
	switch typed := widget.(type) {
	case woxwidget.TextBlock:
		return typed, true
	case woxwidget.Semantics:
		return findMarkdownEditorTextBlock(typed.Child)
	case woxwidget.Gesture:
		return findMarkdownEditorTextBlock(typed.Child)
	case woxwidget.Stateful:
		if child, ok := typed.Widget.(woxwidget.Widget); ok {
			return findMarkdownEditorTextBlock(child)
		}
	case woxwidget.Align:
		return findMarkdownEditorTextBlock(typed.Child)
	case woxwidget.Container:
		return findMarkdownEditorTextBlock(typed.Child)
	case woxwidget.Expanded:
		return findMarkdownEditorTextBlock(typed.Child)
	case woxwidget.Flex:
		for _, child := range typed.Children {
			if found, ok := findMarkdownEditorTextBlock(child); ok {
				return found, true
			}
		}
	}
	return woxwidget.TextBlock{}, false
}

func TestMarkdownImageSemanticsReportBitmapState(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "img", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "shot.png", FileName: "shot.png", Width: 400, Height: 200}},
	}}
	editor := WoxMarkdownEditor(MarkdownEditorProps{
		ID: "notes.editor", Document: document, Width: 320, Height: 240, LineHeight: 24,
		Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
		Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{BodyText: woxui.Color{A: 255}},
		OnImageFocus: func(int) {},
		ResolveImage: func(markdowndoc.Image) *woxui.Image { return &woxui.Image{Width: 400, Height: 200} },
	})
	box := noteEditorColumn(t, editor).Children[0].(woxwidget.Container)
	child := box.Child
	if keyed, ok := child.(woxwidget.Keyed); ok {
		child = keyed.Child
	}
	slot := child.(woxwidget.ViewportSlot)
	hidden, _ := slot.Build(false, 0)
	if value := markdownImageSemanticsValue(t, hidden); value != "deferred" {
		t.Fatalf("offscreen image value = %q, want deferred", value)
	}
	shown, _ := slot.Build(true, 0)
	if value := markdownImageSemanticsValue(t, shown); value != "loaded" {
		t.Fatalf("visible image value = %q, want loaded", value)
	}
}

func markdownImageSemanticsValue(t *testing.T, widget woxwidget.Widget) string {
	t.Helper()
	switch typed := widget.(type) {
	case woxwidget.Semantics:
		if typed.Role == woxui.AccessibilityRoleImage {
			return typed.Value
		}
		return markdownImageSemanticsValue(t, typed.Child)
	case woxwidget.Flex:
		for _, child := range typed.Children {
			if value := markdownImageSemanticsValue(t, child); value != "" {
				return value
			}
		}
	case woxwidget.Gesture:
		return markdownImageSemanticsValue(t, typed.Child)
	case woxwidget.Container:
		return markdownImageSemanticsValue(t, typed.Child)
	}
	t.Fatalf("image semantics missing in %T", widget)
	return ""
}

func TestWoxMarkdownEditorDefersImageDecodeUntilVisible(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "img", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "shot.png", Width: 400, Height: 200}},
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "caption"},
	}}
	calls := 0
	editor := WoxMarkdownEditor(MarkdownEditorProps{
		ID: "notes.editor", Document: document, Width: 320, Height: 240, LineHeight: 24,
		Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
		Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{BodyText: woxui.Color{A: 255}},
		ResolveImage: func(markdowndoc.Image) *woxui.Image {
			calls++
			return &woxui.Image{Width: 400, Height: 200}
		},
	})
	if calls != 0 {
		t.Fatalf("editor build decoded %d images, want none until the slot is visible", calls)
	}
	box := noteEditorColumn(t, editor).Children[0].(woxwidget.Container)
	unwrapMarkdownImageSlot(box.Child)
	if calls != 1 {
		t.Fatalf("visible image decoded %d times, want 1", calls)
	}
}

func TestWoxMarkdownEditorRendersImageSegments(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "img", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "shot.png", FileName: "shot.png", Width: 400, Height: 200}},
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "caption"},
	}}
	editor := WoxMarkdownEditor(MarkdownEditorProps{
		ID: "notes.editor", Document: document, Width: 320, Height: 240, LineHeight: 24,
		Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
		Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}, BodyText: woxui.Color{A: 255}},
		ResolveImage: func(markdowndoc.Image) *woxui.Image {
			return &woxui.Image{Width: 400, Height: 200}
		},
	})
	column := noteEditorColumn(t, editor)
	if column.Gap != markdownEditorSegmentGap || len(column.Children) != 2 {
		t.Fatalf("image editor column = %#v, want image then text", column)
	}
	if _, ok := column.Children[1].(woxwidget.Stateful); !ok {
		t.Fatalf("trailing text = %T, want a text field", column.Children[1])
	}
}

func TestWoxMarkdownEditorKeepsDocumentInsetsOffTableGaps(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "before"},
		{ID: "t", Type: markdowndoc.BlockTable, Table: &markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{
			{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}},
		}}},
	}}
	editor := WoxMarkdownEditor(MarkdownEditorProps{
		ID: "notes.editor", Document: document, Width: 320, Height: 240, LineHeight: 24,
		Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
		Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}},
	})
	column := noteEditorColumn(t, editor)
	if column.Gap != markdownEditorSegmentGap || len(column.Children) != 2 {
		t.Fatalf("note editor column = %#v, want text then table with a %.0f-unit gap", column, markdownEditorSegmentGap)
	}
	field := column.Children[0].(woxwidget.Stateful).Widget.(TextFieldProps)
	if field.Padding.Top != 12 || field.Padding.Bottom != 0 || field.Padding.Left != 16 {
		t.Fatalf("leading text padding = %#v, want top 12 and no bottom inset above the table", field.Padding)
	}
	if field.Height != 36 {
		t.Fatalf("leading text height = %.0f, want one line plus the top inset", field.Height)
	}
}

func TestWoxMarkdownEditorScrollsWhenTextOverflows(t *testing.T) {
	blocks := make([]markdowndoc.Block, 20)
	for index := range blocks {
		blocks[index] = markdowndoc.Block{ID: fmt.Sprintf("p%d", index), Type: markdowndoc.BlockParagraph, Text: "line"}
	}
	editor := WoxMarkdownEditor(MarkdownEditorProps{
		ID: "notes.editor", Document: markdowndoc.Document{Blocks: blocks}, Width: 320, Height: 80, LineHeight: 24,
		Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
		Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}},
	})
	stateful, ok := editor.(woxwidget.Stateful)
	if !ok {
		t.Fatalf("overflowing text note = %T, want a stateful WoxScrollView", editor)
	}
	props, ok := stateful.Widget.(ScrollViewProps)
	if !ok || props.Key != "notes.editor.scroll" || props.Height != 80 || props.AlwaysShowScrollbar {
		t.Fatalf("text note scroll = %#v, want a fading WoxScrollView", stateful.Widget)
	}
	field, ok := noteEditorColumn(t, editor).Children[0].(woxwidget.Stateful)
	if !ok {
		t.Fatalf("text note field = %T", noteEditorColumn(t, editor).Children[0])
	}
	text, ok := field.Widget.(TextFieldProps)
	if !ok || text.Height <= 80 {
		t.Fatalf("text note field height = %#v, want content taller than the viewport", field.Widget)
	}
}

func TestWoxMarkdownEditorScrollsWhenATableOverflows(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "p", Type: markdowndoc.BlockParagraph, Text: "before"},
		{ID: "t", Type: markdowndoc.BlockTable, Table: &markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{
			{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}}, {{Text: "3"}, {Text: "4"}}, {{Text: "5"}, {Text: "6"}},
		}}},
	}}
	editor := WoxMarkdownEditor(MarkdownEditorProps{
		ID: "notes.editor", Document: document, Width: 320, Height: 80, LineHeight: 24,
		Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
		Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}},
	})
	stateful, ok := editor.(woxwidget.Stateful)
	if !ok {
		t.Fatalf("overflowing note editor = %T, want a stateful WoxScrollView", editor)
	}
	props, ok := stateful.Widget.(ScrollViewProps)
	if !ok || props.Key != "notes.editor.scroll" || props.Height != 80 || props.AlwaysShowScrollbar {
		t.Fatalf("note editor scroll = %#v, want a fading WoxScrollView", stateful.Widget)
	}
	inset, ok := props.Content.(woxwidget.Container)
	if !ok || inset.Padding.Bottom != 24 {
		t.Fatalf("note editor bottom inset = %#v, want 24 so the last row stays readable", props.Content)
	}
}

func TestWoxMarkdownTableHidesStructureActionsUntilCaretEnters(t *testing.T) {
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}}}}
	actions := MarkdownTableActions{
		Labels:         MarkdownTableActionLabels{InsertRow: "Insert row", DeleteTable: "Delete table"},
		OnInsertRow:    func() {},
		OnInsertColumn: func() {},
		OnDeleteRow:    func() {},
		OnDeleteColumn: func() {},
		OnDeleteTable:  func() {},
	}
	idleProps := MarkdownTableProps{
		ID: "notes.table.demo", Table: table, Width: 360, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}}, Style: woxui.TextStyle{Size: 14},
		Actions: actions,
	}
	focusedProps := idleProps
	focusedProps.Focused = true
	idle := WoxMarkdownTable(idleProps).(woxwidget.Semantics)
	focused := WoxMarkdownTable(focusedProps).(woxwidget.Semantics)
	if _, ok := idle.Child.(woxwidget.Stack); !ok {
		t.Fatalf("idle table child = %T, want grid frame Stack without reserved toolbar", idle.Child)
	}
	if _, ok := focused.Child.(woxwidget.Stack); !ok {
		t.Fatalf("focused table child = %T, want grid frame Stack without reserved toolbar", focused.Child)
	}
	if markdownTableFloatingToolbar(idleProps) != nil {
		t.Fatal("idle table floating toolbar should be nil")
	}
	focusedBar := markdownTableFloatingToolbar(focusedProps)
	if focusedBar == nil {
		t.Fatal("focused table floating toolbar should not be nil")
	}
	focusedIDs := markdownTableActionIDs(focusedBar)
	for _, id := range []string{"notes.table.demo.table-insert-row", "notes.table.demo.table-insert-column", "notes.table.demo.table-delete-row", "notes.table.demo.table-delete-column", "notes.table.demo.table-delete"} {
		if !focusedIDs[id] {
			t.Fatalf("focused table missing %s in %#v", id, focusedIDs)
		}
	}
}

func TestWoxMarkdownTablePlacesDeleteActionOnTheRight(t *testing.T) {
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}}}}
	capsule, ok := markdownTableFloatingToolbar(MarkdownTableProps{
		ID: "notes.table.demo", Table: table, Width: 360, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}}, Style: woxui.TextStyle{Size: 14}, Focused: true,
		Actions: MarkdownTableActions{
			Labels:         MarkdownTableActionLabels{InsertRow: "Insert row", DeleteTable: "Delete table"},
			OnInsertRow:    func() {},
			OnInsertColumn: func() {},
			OnDeleteRow:    func() {},
			OnDeleteColumn: func() {},
			OnDeleteTable:  func() {},
		},
	}).(woxwidget.Container)
	if !ok || !capsule.Floating {
		t.Fatalf("table toolbar capsule = %#v, want floating Container", capsule)
	}
	toolbar, ok := capsule.Child.(woxwidget.Flex)
	if !ok || toolbar.Axis != woxwidget.Horizontal || len(toolbar.Children) != 3 {
		t.Fatalf("table toolbar = %#v, want leading structure actions, divider, and trailing delete", capsule.Child)
	}
	left := markdownTableActionIDs(toolbar.Children[0])
	right := markdownTableActionIDs(toolbar.Children[2])
	if left["notes.table.demo.table-delete"] || !right["notes.table.demo.table-delete"] {
		t.Fatalf("delete placement = left %#v right %#v, want delete only on the right", left, right)
	}
	if !left["notes.table.demo.table-insert-row"] || !left["notes.table.demo.table-insert-column"] {
		t.Fatalf("left table actions = %#v, want insert controls on the left", left)
	}
}

func TestWoxMarkdownTableExposesStructureActions(t *testing.T) {
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}}}}
	bar := markdownTableFloatingToolbar(MarkdownTableProps{
		ID: "notes.table.demo", Table: table, Width: 360, Theme: ControlTheme{TextSecondary: woxui.Color{A: 255}}, Style: woxui.TextStyle{Size: 14}, Focused: true,
		Actions: MarkdownTableActions{
			Labels:         MarkdownTableActionLabels{InsertRow: "Insert row", DeleteTable: "Delete table"},
			OnInsertRow:    func() {},
			OnInsertColumn: func() {},
			OnDeleteRow:    func() {},
			OnDeleteColumn: func() {},
			OnDeleteTable:  func() {},
		},
	})
	ids := markdownTableActionIDs(bar)
	for _, id := range []string{"notes.table.demo.table-insert-row", "notes.table.demo.table-insert-column", "notes.table.demo.table-delete-row", "notes.table.demo.table-delete-column", "notes.table.demo.table-delete"} {
		if !ids[id] {
			t.Fatalf("missing table action %s in %#v", id, ids)
		}
	}
}

func TestWoxMarkdownEditorTableFocusDoesNotJumpAndFloatsAboveRight(t *testing.T) {
	document := markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "p1", Type: markdowndoc.BlockParagraph, Text: "Line 1"},
		{ID: "p2", Type: markdowndoc.BlockParagraph, Text: "Line 2"},
		{ID: "p3", Type: markdowndoc.BlockParagraph, Text: "Line 3"},
		{ID: "t", Type: markdowndoc.BlockTable, Table: &markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{
			{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}},
		}}},
		{ID: "p4", Type: markdowndoc.BlockParagraph, Text: "After"},
	}}
	build := func(focusedTable int) woxwidget.Widget {
		return WoxMarkdownEditor(MarkdownEditorProps{
			ID: "notes.editor", Document: document, Width: 400, Height: 300, LineHeight: 24,
			Padding: woxwidget.Insets{Left: 16, Top: 12, Right: 16, Bottom: 24},
			Style:   woxui.TextStyle{Size: 14}, Theme: ControlTheme{Surface: woxui.Color{R: 30, G: 30, B: 30, A: 255}, Border: woxui.Color{R: 80, G: 80, B: 80, A: 255}, TextSecondary: woxui.Color{R: 200, G: 200, B: 200, A: 255}},
			FocusedTableBlock:   focusedTable,
			OnTableInsertRow:    func(int) {},
			OnTableInsertColumn: func(int) {},
			OnTableDeleteRow:    func(int) {},
			OnTableDeleteColumn: func(int) {},
			OnTableDelete:       func(int) {},
			TableActionLabels:   MarkdownTableActionLabels{InsertRow: "Insert row", InsertColumn: "Insert col", DeleteRow: "Delete row", DeleteColumn: "Delete col", DeleteTable: "Delete table"},
		})
	}
	findBounds := func(host *woxwidget.Host, automationID string) (woxui.Rect, bool) {
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == automationID {
				return node.Bounds, true
			}
		}
		return woxui.Rect{}, false
	}

	idleHost := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return build(-1) })
	defer idleHost.Dispose()
	idleHost.AttachServices(&hotkeyRecorderHostServices{})
	idleHost.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 400, Height: 300}, Scale: 1})
	idleTable, ok := findBounds(idleHost, "notes.editor.table.t")
	if !ok {
		t.Fatal("idle table bounds not found")
	}

	focusedHost := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return build(3) })
	defer focusedHost.Dispose()
	focusedHost.AttachServices(&hotkeyRecorderHostServices{})
	focusedHost.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 400, Height: 300}, Scale: 1})
	focusedTable, ok := findBounds(focusedHost, "notes.editor.table.t")
	if !ok {
		t.Fatal("focused table bounds not found")
	}
	if focusedTable.Y != idleTable.Y || focusedTable.Height != idleTable.Height {
		t.Fatalf("table jumped when focused: idle=%#v focused=%#v", idleTable, focusedTable)
	}
	deleteBtn, ok := findBounds(focusedHost, "notes.editor.table.t.table-delete")
	if !ok {
		t.Fatal("floating table delete button not found")
	}
	if deleteBtn.Y+deleteBtn.Height > focusedTable.Y {
		t.Fatalf("floating toolbar button (%#v) should sit above table (%#v)", deleteBtn, focusedTable)
	}
	if deleteBtn.X < focusedTable.X+focusedTable.Width/2 {
		t.Fatalf("floating toolbar delete button (%#v) should be right-aligned to table (%#v)", deleteBtn, focusedTable)
	}
}

func markdownTableActionIDs(widget woxwidget.Widget) map[string]bool {
	ids := map[string]bool{}
	collectMarkdownTableIDs(widget, ids)
	return ids
}

func collectMarkdownTableIDs(widget woxwidget.Widget, ids map[string]bool) {
	switch typed := widget.(type) {
	case woxwidget.Semantics:
		if typed.AutomationID != "" {
			ids[typed.AutomationID] = true
		}
		collectMarkdownTableIDs(typed.Child, ids)
	case woxwidget.Gesture:
		collectMarkdownTableIDs(typed.Child, ids)
	case woxwidget.Stateful:
		if child, ok := typed.Widget.(woxwidget.Widget); ok {
			collectMarkdownTableIDs(child, ids)
		} else if props, ok := typed.Widget.(TooltipProps); ok {
			collectMarkdownTableIDs(props.Child, ids)
		} else if props, ok := typed.Widget.(ConfirmIconButtonProps); ok {
			ids[props.ID] = true
		} else if props, ok := typed.Widget.(IconButtonProps); ok {
			ids[props.ID] = true
		}
	case woxwidget.Align:
		collectMarkdownTableIDs(typed.Child, ids)
	case woxwidget.Container:
		collectMarkdownTableIDs(typed.Child, ids)
	case woxwidget.Expanded:
		collectMarkdownTableIDs(typed.Child, ids)
	case woxwidget.Stack:
		for _, child := range typed.Children {
			collectMarkdownTableIDs(child.Child, ids)
		}
	case woxwidget.ScrollView:
		collectMarkdownTableIDs(typed.Child, ids)
	case woxwidget.Flex:
		for _, child := range typed.Children {
			collectMarkdownTableIDs(child, ids)
		}
	}
}

func markdownEditorImageChromeOrNil(t *testing.T, widget woxwidget.Widget) (woxwidget.Widget, bool) {
	t.Helper()
	box, ok := noteEditorColumn(t, widget).Children[0].(woxwidget.Container)
	if !ok {
		t.Fatalf("image slot = %T, want a padded container", noteEditorColumn(t, widget).Children[0])
	}
	child := box.Child
	if keyed, ok := child.(woxwidget.Keyed); ok {
		child = keyed.Child
	}
	column, ok := unwrapMarkdownImageSlot(child).(woxwidget.Flex)
	if !ok || column.Axis != woxwidget.Vertical || len(column.Children) != 2 {
		return nil, false
	}
	return column.Children[0], true
}

func markdownEditorImagePictureBox(t *testing.T, widget woxwidget.Widget) woxwidget.Container {
	t.Helper()
	box, ok := noteEditorColumn(t, widget).Children[0].(woxwidget.Container)
	if !ok {
		t.Fatalf("image slot = %T, want a padded container", noteEditorColumn(t, widget).Children[0])
	}
	child := box.Child
	if keyed, ok := child.(woxwidget.Keyed); ok {
		child = keyed.Child
	}
	picture := unwrapMarkdownImageSlot(child)
	for {
		switch typed := picture.(type) {
		case woxwidget.Semantics:
			picture = typed.Child
		case woxwidget.Gesture:
			picture = typed.Child
		default:
			container, ok := picture.(woxwidget.Container)
			if !ok {
				t.Fatalf("image picture = %T, want a highlight container", picture)
			}
			return container
		}
	}
}

// unwrapMarkdownImageSlot builds the visible image block held by a viewport slot.
func unwrapMarkdownImageSlot(widget woxwidget.Widget) woxwidget.Widget {
	if keyed, ok := widget.(woxwidget.Keyed); ok {
		widget = keyed.Child
	}
	slot, ok := widget.(woxwidget.ViewportSlot)
	if !ok || slot.Build == nil {
		return widget
	}
	child, _ := slot.Build(true, 0)
	return child
}

func noteEditorFloatingOverlay(t *testing.T, widget woxwidget.Widget) *woxwidget.StackChild {
	t.Helper()
	stateful, ok := widget.(woxwidget.Stateful)
	if !ok {
		t.Fatalf("note editor = %T, want a stateful scroll view", widget)
	}
	props, ok := stateful.Widget.(ScrollViewProps)
	if !ok {
		t.Fatalf("note editor scroll = %T, want ScrollViewProps", stateful.Widget)
	}
	stack, ok := props.Content.(woxwidget.Stack)
	if !ok || len(stack.Children) < 2 {
		return nil
	}
	overlay := stack.Children[1]
	return &overlay
}

func noteEditorColumn(t *testing.T, widget woxwidget.Widget) woxwidget.Flex {
	t.Helper()
	stateful, ok := widget.(woxwidget.Stateful)
	if !ok {
		t.Fatalf("note editor = %T, want a stateful scroll view", widget)
	}
	props, ok := stateful.Widget.(ScrollViewProps)
	if !ok {
		t.Fatalf("note editor scroll = %T, want ScrollViewProps", stateful.Widget)
	}
	content := props.Content
	if stack, ok := content.(woxwidget.Stack); ok && len(stack.Children) > 0 {
		content = stack.Children[0].Child
	}
	inset, ok := content.(woxwidget.Container)
	if !ok {
		t.Fatalf("note editor inset = %T, want a trailing-padding container", content)
	}
	column, ok := inset.Child.(woxwidget.Flex)
	if !ok {
		t.Fatalf("note editor column = %T, want a vertical flex", inset.Child)
	}
	return column
}

func TestWoxMarkdownTableExposesCellFields(t *testing.T) {
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}}}}
	widget := WoxMarkdownTable(MarkdownTableProps{ID: "notes.table.demo", Table: table, Width: 360, Theme: ControlTheme{}, Style: woxui.TextStyle{Size: 14}})
	semantics, ok := widget.(woxwidget.Semantics)
	if !ok || semantics.AutomationID != "notes.table.demo" {
		t.Fatalf("table widget = %#v", widget)
	}
	scroll := markdownTableScroll(t, widget)
	if scroll.Key != "notes.table.demo-hscroll" || !scroll.Horizontal {
		t.Fatalf("table horizontal scroll = %#v", scroll)
	}
	cell := markdownTableFirstCell(t, widget)
	field := cell.Child.(woxwidget.Stateful).Widget.(TextFieldProps)
	innerHeight := field.Height - field.Padding.Top - field.Padding.Bottom
	if field.Padding == (woxwidget.Insets{}) || innerHeight < field.LineHeight || field.LineHeight < 24 {
		t.Fatalf("table cell field = height %.0f padding %#v line %.0f, want room for glyphs", field.Height, field.Padding, field.LineHeight)
	}
}

func TestWoxMarkdownTableCellsUseDocumentUndo(t *testing.T) {
	undone := false
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}}}}
	widget := WoxMarkdownTable(MarkdownTableProps{
		ID: "notes.table.demo", Table: table, Width: 360, Theme: ControlTheme{}, Style: woxui.TextStyle{Size: 14},
		OnUndo: func() bool { undone = true; return true },
	})
	field := markdownTableFirstCell(t, widget).Child.(woxwidget.Stateful).Widget.(TextFieldProps)
	if field.OnUndo == nil || !field.OnUndo() || !undone {
		t.Fatal("table cells must use document undo so Ctrl+Z can restore a deleted column")
	}
}

func TestWoxMarkdownTableUsesCollapsedGridLines(t *testing.T) {
	theme := ControlTheme{Border: woxui.Color{R: 90, G: 90, B: 90, A: 255}, BodyText: woxui.Color{A: 255}}
	table := markdowndoc.Table{HeaderRows: 1, Rows: [][]markdowndoc.TableCell{{{Text: "A"}, {Text: "B"}}, {{Text: "1"}, {Text: "2"}}}}
	widget := WoxMarkdownTable(MarkdownTableProps{ID: "notes.table.demo", Table: table, Width: 360, Theme: theme, Style: woxui.TextStyle{Size: 14}})
	frame := widget.(woxwidget.Semantics).Child.(woxwidget.Stack)
	if len(frame.Children) != 2 {
		t.Fatalf("note table frame children = %d, want content plus one outer stroke", len(frame.Children))
	}
	outline := frame.Children[1].Child.(woxwidget.Container)
	if outline.BorderWidth != TableGridBorderWidth || outline.BorderColor != markdownTableBorder(theme) || outline.Color.A != 0 {
		t.Fatalf("note table stroke = %#v, want the shared 1px frame", outline)
	}

	header := markdownTableCellAt(t, widget, 0, 0)
	if header.BorderWidth != 0 || header.RightBorderWidth != TableGridBorderWidth || header.BottomBorderWidth != TableGridBorderWidth {
		t.Fatalf("header cell = %#v, want collapsed right+bottom", header)
	}
	last := markdownTableCellAt(t, widget, 1, 1)
	if last.BorderWidth != 0 || last.RightBorderWidth != 0 || last.BottomBorderWidth != 0 {
		t.Fatalf("last cell = %#v, want the outer frame to own that corner", last)
	}
}

func markdownTableScroll(t *testing.T, widget woxwidget.Widget) woxwidget.ScrollView {
	t.Helper()
	child := widget.(woxwidget.Semantics).Child
	if column, ok := child.(woxwidget.Flex); ok && column.Axis == woxwidget.Vertical && len(column.Children) == 2 {
		child = column.Children[1]
	}
	frame, ok := child.(woxwidget.Stack)
	if !ok || len(frame.Children) < 1 {
		t.Fatalf("table grid = %T, want a stacked outer frame", child)
	}
	scroll, ok := frame.Children[0].Child.(woxwidget.ScrollView)
	if !ok {
		t.Fatalf("table grid body = %T, want a horizontal scroll view", frame.Children[0].Child)
	}
	return scroll
}

func markdownTableFirstCell(t *testing.T, widget woxwidget.Widget) woxwidget.Container {
	t.Helper()
	return markdownTableCellAt(t, widget, 0, 0)
}

func markdownTableCellAt(t *testing.T, widget woxwidget.Widget, row, column int) woxwidget.Container {
	t.Helper()
	rows := markdownTableScroll(t, widget).Child.(woxwidget.Flex)
	if row < 0 || row >= len(rows.Children) {
		t.Fatalf("table row %d, have %d", row, len(rows.Children))
	}
	cells := rows.Children[row].(woxwidget.Flex)
	if column < 0 || column >= len(cells.Children) {
		t.Fatalf("table column %d, have %d", column, len(cells.Children))
	}
	cell, ok := cells.Children[column].(woxwidget.Container)
	if !ok {
		t.Fatalf("table cell = %T, want a container", cells.Children[column])
	}
	return cell
}
