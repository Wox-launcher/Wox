package component

import (
	"context"
	"errors"
	"strings"
	"testing"

	"wox/i18n"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestParseMarkdownBuildsSharedPreviewBlocks(t *testing.T) {
	document := ParseMarkdown("# Title\n\nParagraph with **bold** and [link](https://wox.one).\n\n- [x] done\n\n> quote\n\n```go\nfmt.Println(1)\n```\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n![[/tmp/example.png|Example]]")
	if len(document.blocks) != 7 {
		t.Fatalf("block count = %d, want 7", len(document.blocks))
	}
	wants := []markdownBlockKind{markdownHeading, markdownParagraph, markdownList, markdownQuote, markdownCode, markdownTable, markdownImage}
	for index, want := range wants {
		if document.blocks[index].kind != want {
			t.Fatalf("block %d kind = %d, want %d", index, document.blocks[index].kind, want)
		}
	}
	if document.blocks[2].items[0].marker != "" {
		t.Fatalf("task list marker = %q, want empty", document.blocks[2].items[0].marker)
	}
	if !document.blocks[2].items[0].task || !document.blocks[2].items[0].checked || document.blocks[2].items[0].label != "done" || document.blocks[2].items[0].blocks[0].runs[0].text != "done" {
		t.Fatalf("task list item = %#v, want checked task metadata without emoji text", document.blocks[2].items[0])
	}
	if document.blocks[4].language != "go" {
		t.Fatalf("code language = %q, want go", document.blocks[4].language)
	}
	if document.blocks[5].table.headerRows != 1 || len(document.blocks[5].table.rows) != 2 {
		t.Fatalf("table = %#v, want one header and two rows", document.blocks[5].table)
	}
	if document.blocks[6].image != "/tmp/example.png" || document.blocks[6].imageLabel != "Example" {
		t.Fatalf("image = %#v, want normalized wiki image", document.blocks[6])
	}
}

func TestMarkdownUsesSharedDocumentDecorations(t *testing.T) {
	theme := ControlTheme{
		Focus:         woxui.Color{R: 30, G: 120, B: 220, A: 255},
		BodyText:      woxui.Color{R: 230, G: 230, B: 230, A: 255},
		Border:        woxui.Color{R: 90, G: 90, B: 90, A: 255},
		TextSecondary: woxui.Color{R: 140, G: 140, B: 140, A: 255},
	}
	document := ParseMarkdown("- [x] done\n\n> quote\n\n---")

	list := renderMarkdownBlock(document.blocks[0], MarkdownProps{Theme: theme}, 300, new(int), new(int)).(woxwidget.Flex)
	row := list.Children[0].(woxwidget.Flex)
	marker := row.Children[0].(woxwidget.Container).Child.(woxwidget.Semantics)
	if marker.Role != woxui.AccessibilityRoleCheckBox || !marker.Checked || !marker.Disabled {
		t.Fatalf("task marker semantics = %#v, want disabled checked checkbox", marker)
	}
	if painter, ok := marker.Child.(woxwidget.Painter); !ok || painter.Width != documentCheckboxWidth(12) || painter.Height != 15 {
		t.Fatalf("task marker = %#v, want shared document checkbox with line height 15", marker.Child)
	}
	body := row.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Wrap)
	if text := body.Children[0].(woxwidget.Text); text.Color != theme.TextSecondary || !text.Strike {
		t.Fatalf("completed task text = %#v, want muted %#v with strikethrough", text, theme.TextSecondary)
	}
	bullet := renderMarkdownBlock(ParseMarkdown("- item").blocks[0], MarkdownProps{Theme: theme}, 300, new(int), new(int)).(woxwidget.Flex)
	bulletAlign := bullet.Children[0].(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Align)
	if bulletAlign.Vertical != 0.5 || bulletAlign.Height != 15 {
		t.Fatalf("bullet align = %#v, want Vertical=0.5 Height=15", bulletAlign)
	}
	bulletMarker := bulletAlign.Child.(woxwidget.Text)
	if bulletMarker.Value != "•" || bulletMarker.Color != DocumentListMarkerColor {
		t.Fatalf("list marker = %#v, want fixed #1379D2", bulletMarker)
	}

	quote := renderMarkdownBlock(document.blocks[1], MarkdownProps{Theme: theme}, 300, new(int), new(int)).(woxwidget.Container).Child.(woxwidget.Container)
	if quote.LeftBorderColor != DocumentListMarkerColor || quote.LeftBorderWidth != documentQuoteBarWidth*documentDecorationScale(12) {
		t.Fatalf("quote bar = %.1f/%#v, want shared #1379D2 accent bar", quote.LeftBorderWidth, quote.LeftBorderColor)
	}
	rule := renderMarkdownBlock(document.blocks[2], MarkdownProps{Theme: theme}, 300, new(int), new(int)).(woxwidget.Painter)
	if rule.Width != 300 || rule.Height != documentRuleHeight {
		t.Fatalf("rule = %.0fx%.0f, want shared full-width rule", rule.Width, rule.Height)
	}
}

func TestMarkdownListAlignsMarkersWithFirstLine(t *testing.T) {
	theme := ControlTheme{
		Focus:         woxui.Color{R: 30, G: 120, B: 220, A: 255},
		BodyText:      woxui.Color{R: 230, G: 230, B: 230, A: 255},
		TextSecondary: woxui.Color{R: 140, G: 140, B: 140, A: 255},
	}
	for _, fontSize := range []float32{12, 16} {
		props := MarkdownProps{ID: "md", FontSize: fontSize, Theme: theme, Window: &woxui.Window{}}

		taskList := renderMarkdownBlock(ParseMarkdown("- [ ] task").blocks[0], props, 300, new(int), new(int)).(woxwidget.Flex)
		taskRow := taskList.Children[0].(woxwidget.Flex)
		taskMarkerContainer := taskRow.Children[0].(woxwidget.Container)
		if taskMarkerContainer.Padding != (woxwidget.Insets{}) {
			t.Fatalf("fontSize=%g task marker padding = %#v, want zero", fontSize, taskMarkerContainer.Padding)
		}
		taskField := taskRow.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Stateful).Widget.(TextFieldProps)
		if taskField.TextAlignmentY != 0.5 {
			t.Fatalf("fontSize=%g task field TextAlignmentY = %g, want 0.5", fontSize, taskField.TextAlignmentY)
		}
		taskPainter := taskMarkerContainer.Child.(woxwidget.Semantics).Child.(woxwidget.Painter)
		if taskPainter.Height != taskField.LineHeight {
			t.Fatalf("fontSize=%g task checkbox height = %g, want body line height %g", fontSize, taskPainter.Height, taskField.LineHeight)
		}

		bulletList := renderMarkdownBlock(ParseMarkdown("- bullet").blocks[0], props, 300, new(int), new(int)).(woxwidget.Flex)
		bulletRow := bulletList.Children[0].(woxwidget.Flex)
		bulletContainer := bulletRow.Children[0].(woxwidget.Container)
		if bulletContainer.Padding != (woxwidget.Insets{}) {
			t.Fatalf("fontSize=%g bullet marker padding = %#v, want zero", fontSize, bulletContainer.Padding)
		}
		bulletField := bulletRow.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Stateful).Widget.(TextFieldProps)
		if bulletField.TextAlignmentY != 0.5 {
			t.Fatalf("fontSize=%g bullet field TextAlignmentY = %g, want 0.5", fontSize, bulletField.TextAlignmentY)
		}
		bulletAlign := bulletContainer.Child.(woxwidget.Align)
		if bulletAlign.Height != bulletField.LineHeight || bulletAlign.Vertical != 0.5 {
			t.Fatalf("fontSize=%g bullet align = %#v, want Height=%g Vertical=0.5", fontSize, bulletAlign, bulletField.LineHeight)
		}

		orderedList := renderMarkdownBlock(ParseMarkdown("1. ordered").blocks[0], props, 300, new(int), new(int)).(woxwidget.Flex)
		orderedRow := orderedList.Children[0].(woxwidget.Flex)
		orderedContainer := orderedRow.Children[0].(woxwidget.Container)
		if orderedContainer.Padding != (woxwidget.Insets{}) {
			t.Fatalf("fontSize=%g ordered marker padding = %#v, want zero", fontSize, orderedContainer.Padding)
		}
		orderedField := orderedRow.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Stateful).Widget.(TextFieldProps)
		if orderedField.TextAlignmentY != 0.5 {
			t.Fatalf("fontSize=%g ordered field TextAlignmentY = %g, want 0.5", fontSize, orderedField.TextAlignmentY)
		}
		orderedAlign := orderedContainer.Child.(woxwidget.Align)
		if orderedAlign.Height != orderedField.LineHeight || orderedAlign.Vertical != 0.5 {
			t.Fatalf("fontSize=%g ordered align = %#v, want Height=%g Vertical=0.5", fontSize, orderedAlign, orderedField.LineHeight)
		}
	}

	headingProps := MarkdownProps{ID: "md", FontSize: 12, Theme: theme, Window: &woxui.Window{}}
	headingList := renderMarkdownBlock(ParseMarkdown("- # Heading").blocks[0], headingProps, 300, new(int), new(int)).(woxwidget.Flex)
	headingRow := headingList.Children[0].(woxwidget.Flex)
	headingField := headingRow.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Stateful).Widget.(TextFieldProps)
	headingAlign := headingRow.Children[0].(woxwidget.Container).Child.(woxwidget.Align)
	if headingAlign.Height != headingField.LineHeight || headingAlign.Vertical != 0.5 {
		t.Fatalf("heading list marker align = %#v, want Height=%g Vertical=0.5", headingAlign, headingField.LineHeight)
	}
}

func TestMarkdownListUsesCompactNestedGutters(t *testing.T) {
	document := ParseMarkdown("- parent\n  - child\n\n10. ordered")
	list := renderMarkdownBlock(document.blocks[0], MarkdownProps{}, 300, new(int), new(int)).(woxwidget.Flex)
	row := list.Children[0].(woxwidget.Flex)
	if gutter := row.Children[0].(woxwidget.Container).Width; gutter != 16 {
		t.Fatalf("bullet gutter = %v, want 16", gutter)
	}
	body := row.Children[1].(woxwidget.Container)
	nested := body.Child.(woxwidget.Flex).Children[1].(woxwidget.Flex).Children[0].(woxwidget.Flex)
	if gutter := nested.Children[0].(woxwidget.Container).Width; gutter != 16 || body.Width != 284 {
		t.Fatalf("nested gutter/body width = %v/%v, want 16/284", gutter, body.Width)
	}
	if documentListMarkerWidth("1.") != 24 || documentListMarkerWidth("100.") != 40 {
		t.Fatal("ordered gutters must retain room for longer labels")
	}
}

func TestParseMarkdownNestsUnderIndentedOrderedLists(t *testing.T) {
	document := ParseMarkdown("Create an app:\n1. **App Name**: Wox\n2. **App description**: Wox mixdeck plugin\n3. **Website**: https://github.com/Wox-launcher/Wox\n4. **Redirect URIs**:\n  1. wox://plugin/aaaaaaaa-0000-4000-8aaa-000000000008?action=mixdeck-access-token\n  2. wox://plugin/aaaaaaaa-0000-4000-8aaa-000000000008?action=mixdeck-auth\n5. **Which API/SDKs are you planning to use**: Web API")
	if len(document.blocks) != 2 || document.blocks[1].kind != markdownList {
		t.Fatalf("blocks = %#v, want an intro paragraph and one list", document.blocks)
	}
	items := document.blocks[1].items
	if len(items) != 5 {
		t.Fatalf("top-level items = %d (%#v), want 5 so Redirect URIs stay nested", len(items), items)
	}
	if items[3].marker != "4." || items[4].marker != "5." {
		t.Fatalf("markers = %q %q, want 4. then 5.", items[3].marker, items[4].marker)
	}
	nested := markdownNestedList(items[3].blocks)
	if nested == nil || len(nested.items) != 2 {
		t.Fatalf("redirect children = %#v, want two nested URI items", items[3].blocks)
	}
	if !strings.Contains(nested.items[0].label, "mixdeck-access-token") || !strings.Contains(nested.items[1].label, "mixdeck-auth") {
		t.Fatalf("nested URIs = %#v", nested.items)
	}
	if nested.items[0].marker != "a." || nested.items[1].marker != "b." {
		t.Fatalf("nested markers = %q %q, want a. then b.", nested.items[0].marker, nested.items[1].marker)
	}
}

func TestMarkdownOrderedMarkersChangeByNestingDepth(t *testing.T) {
	if markdownOrderedMarker(0, 4) != "4." || markdownOrderedMarker(1, 1) != "a." || markdownOrderedMarker(1, 27) != "aa." {
		t.Fatalf("decimal/alpha markers = %q %q %q", markdownOrderedMarker(0, 4), markdownOrderedMarker(1, 1), markdownOrderedMarker(1, 27))
	}
	if markdownOrderedMarker(2, 2) != "ii." || markdownOrderedMarker(2, 4) != "iv." || markdownOrderedMarker(3, 1) != "A." {
		t.Fatalf("roman/upper markers = %q %q %q", markdownOrderedMarker(2, 2), markdownOrderedMarker(2, 4), markdownOrderedMarker(3, 1))
	}
	document := ParseMarkdown("1. one\n   1. two\n      1. three\n         1. four")
	first := document.blocks[0].items[0]
	second := markdownNestedList(first.blocks).items[0]
	third := markdownNestedList(second.blocks).items[0]
	fourth := markdownNestedList(third.blocks).items[0]
	if first.marker != "1." || second.marker != "a." || third.marker != "i." || fourth.marker != "A." {
		t.Fatalf("nested outline = %q %q %q %q", first.marker, second.marker, third.marker, fourth.marker)
	}
}

func markdownNestedList(blocks []markdownBlock) *markdownBlock {
	for index := range blocks {
		if blocks[index].kind == markdownList {
			return &blocks[index]
		}
	}
	return nil
}

func TestNormalizeMarkdownListIndentSkipsFencedCode(t *testing.T) {
	source := "```\n1. keep\n  1. also keep\n```"
	if got := normalizeMarkdownListIndent(source); got != source {
		t.Fatalf("fenced list indent = %q, want unchanged", got)
	}
}

func TestNestedMarkdownTaskStateStaysOnTheOwningListItem(t *testing.T) {
	document := ParseMarkdown("- parent\n  - [x] child")
	parent := document.blocks[0].items[0]
	if parent.task {
		t.Fatal("parent list item inherited its nested task state")
	}
	if len(parent.blocks) < 2 || len(parent.blocks[1].items) != 1 || !parent.blocks[1].items[0].task || !parent.blocks[1].items[0].checked {
		t.Fatalf("nested task = %#v, want checked state on child only", parent.blocks)
	}
}

func TestParseMarkdownKeepsLocalImagePathWithSpaces(t *testing.T) {
	document := ParseMarkdown("![](<C:/Users/qian l/cache/shot.png>)\n\n**Page title**")
	if len(document.blocks) != 2 || document.blocks[0].kind != markdownImage || document.blocks[1].kind != markdownParagraph {
		t.Fatalf("blocks = %#v, want image then title", document.blocks)
	}
	if document.blocks[0].image != "C:/Users/qian l/cache/shot.png" {
		t.Fatalf("image = %q", document.blocks[0].image)
	}
}

func TestParseMarkdownPromotesImageOnSoftLineBreak(t *testing.T) {
	document := ParseMarkdown("Intro paragraph\n![](https://example.com/shot.png)")
	if len(document.blocks) != 2 || document.blocks[0].kind != markdownParagraph || document.blocks[1].kind != markdownImage {
		t.Fatalf("blocks = %#v, want paragraph followed by image", document.blocks)
	}
	if document.blocks[1].image != "https://example.com/shot.png" {
		t.Fatalf("image = %q", document.blocks[1].image)
	}
}

func TestMarkdownImagePlaceholderKeepsAspectAndHidesSourceURL(t *testing.T) {
	document := ParseMarkdown("![](https://example.com/shot.png)")
	resolved := 0
	props := MarkdownProps{
		ID: "preview", ResolveImage: func(string) (*woxui.Image, string) {
			resolved++
			return nil, ""
		},
	}
	hidden, aspect := markdownImageFrame(document.blocks[0], props, 690, false, 2560.0/1788.0, 1)
	if aspect != 0 || resolved != 0 {
		t.Fatalf("hidden image aspect %v resolved %d, want the previous aspect and no decode", aspect, resolved)
	}
	box, ok := hidden.(woxwidget.Container)
	if !ok || box.Child != nil || box.Height < 400 {
		t.Fatalf("hidden image = %#v, want a stable empty slot", hidden)
	}
	loading, _ := markdownImageFrame(document.blocks[0], props, 690, true, 0, 1)
	loadingBox, ok := loading.(woxwidget.Container)
	if !ok || loadingBox.Child != nil || loadingBox.Height != markdownImagePlaceholderHeight || resolved != 1 {
		t.Fatalf("loading image = %#v resolved %d, want an empty placeholder without the source URL", loading, resolved)
	}
}

func TestMarkdownImageUsesAvailableWidthWithoutHeightCap(t *testing.T) {
	document := ParseMarkdown("![](https://example.com/shot.png)")
	widget, _ := markdownImageFrame(document.blocks[0], MarkdownProps{
		ID: "preview", ResolveImage: func(string) (*woxui.Image, string) { return &woxui.Image{Width: 2560, Height: 1788}, "" },
	}, 690, true, 0, 1)
	align := widget.(woxwidget.Align)
	image := align.Child.(woxwidget.Image)
	if image.Width != 690 || image.Height <= 280 {
		t.Fatalf("image size = %.0fx%.0f, want full width without 280px cap", image.Width, image.Height)
	}
}

func TestMarkdownImageErrorUsesTwoLineSlot(t *testing.T) {
	document := ParseMarkdown("![](file:///C:/Users/demo/missing.png)")
	widget, _ := markdownImageFrame(document.blocks[0], MarkdownProps{
		ID: "preview",
		ResolveImage: func(string) (*woxui.Image, string) {
			return nil, "Failed to load image"
		},
	}, 300, true, 0, 1)
	box, ok := widget.(woxwidget.Container)
	if !ok {
		t.Fatalf("widget = %T, want Container", widget)
	}
	tb, ok := box.Child.(woxwidget.TextBlock)
	if !ok {
		t.Fatalf("child = %T, want TextBlock", box.Child)
	}
	if tb.Value != "Failed to load image" || tb.MaxLines != 2 || tb.Height < 40 {
		t.Fatalf("error TextBlock = %+v, want Value='Failed to load image', MaxLines=2, Height>=40", tb)
	}
}

func TestMarkdownImageShowsDownloadingPlaceholderWhenCloudDownloading(t *testing.T) {
	document := ParseMarkdown("![](file:///C:/Users/demo/cloud.png)")
	widget, _ := markdownImageFrame(document.blocks[0], MarkdownProps{
		ID:                    "preview",
		DownloadingImageLabel: "Downloading from Cloud Sync...",
		ResolveImage:          func(string) (*woxui.Image, string) { return nil, "" },
		ImageDownloading:      func(string) bool { return true },
	}, 300, true, 0, 1)
	box, ok := widget.(woxwidget.Container)
	if !ok {
		t.Fatalf("widget = %T, want Container", widget)
	}
	align, ok := box.Child.(woxwidget.Align)
	if !ok {
		t.Fatalf("child = %T, want Align", box.Child)
	}
	flex, ok := align.Child.(woxwidget.Flex)
	if !ok || len(flex.Children) != 2 {
		t.Fatalf("align.Child = %#v, want Flex with 2 children", align.Child)
	}
	if _, ok := flex.Children[0].(woxwidget.LoopAnimation); !ok {
		t.Fatalf("first child = %T, want WoxLoadingIndicator (LoopAnimation)", flex.Children[0])
	}
	label, ok := flex.Children[1].(woxwidget.Text)
	if !ok || label.Value != "Downloading from Cloud Sync..." {
		t.Fatalf("second child = %#v, want Text('Downloading from Cloud Sync...')", flex.Children[1])
	}
}

func TestParseMarkdownRejectsUnsafeLinksWithoutDroppingText(t *testing.T) {
	document := ParseMarkdown(`[safe \[label\]](https://wox.one) [unsafe](javascript:alert(1))`)
	if len(document.blocks) != 1 {
		t.Fatalf("block count = %d, want 1", len(document.blocks))
	}
	var safeFound, unsafeTextFound bool
	for _, run := range document.blocks[0].runs {
		if strings.TrimSpace(run.text) == "safe [label]" && run.style.link == "https://wox.one" {
			safeFound = true
		}
		if strings.TrimSpace(run.text) == "unsafe" && run.style.link == "" {
			unsafeTextFound = true
		}
	}
	if !safeFound || !unsafeTextFound {
		t.Fatalf("runs = %#v, want safe link and plain unsafe label", document.blocks[0].runs)
	}
}

func TestMarkdownLinkOpensFromPointerAction(t *testing.T) {
	document := ParseMarkdown(`[#4497](https://github.com/Wox-launcher/Wox/issues/4497)`)
	opened := ""
	widget := renderMarkdownBlock(document.blocks[0], MarkdownProps{
		ID: "preview", Theme: ControlTheme{Focus: woxui.Color{R: 255, G: 255, B: 255, A: 255}}, OnOpenLink: func(target string) { opened = target },
	}, 300, new(int), new(int))

	wrap := widget.(woxwidget.Wrap)
	semantics := wrap.Children[0].(woxwidget.Semantics)
	focusable := semantics.Child.(woxwidget.Focusable)
	gesture := focusable.Child.(woxwidget.Gesture)
	gesture.OnTap()

	if opened != "https://github.com/Wox-launcher/Wox/issues/4497" {
		t.Fatalf("opened link = %q, want the Wox issue URL", opened)
	}
	if gesture.Cursor != woxui.PointerCursorHand {
		t.Fatalf("link cursor = %v, want hand", gesture.Cursor)
	}
	text := gesture.Child.(woxwidget.Text)
	if text.Value != "#4497" || text.Style.Size != 12 || !text.Underline || text.Color != DocumentListMarkerColor {
		t.Fatalf("link style = %#v, want the issue label with document accent and underline", text)
	}
	opened = ""
	if !focusable.OnKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || opened != "https://github.com/Wox-launcher/Wox/issues/4497" {
		t.Fatalf("keyboard activation opened %q, want the Wox issue URL", opened)
	}
}

// A linked title stays selectable and opens the original URL, including query parameters.
func TestMarkdownPreviewLinkedTitle(t *testing.T) {
	const target = "https://example.com/open-data?periods=180&view=data"
	body := woxui.Color{R: 210, G: 210, B: 210, A: 255}
	for _, cover := range []string{"", "![](</cover.png>)\n\n"} {
		var opened string
		view := WoxMarkdown(MarkdownProps{
			ID: "preview", Width: 300, Window: &woxui.Window{}, StyleLinkedTitle: true,
			Document: ParseMarkdown(cover + "**[Open \\[Data\\]](" + target + ")**\n\n[Details](https://example.com)"),
			Theme:    ControlTheme{BodyText: body}, OnOpenLink: func(url string) { opened = url },
		}).(woxwidget.Flex)
		title := view.Children[len(view.Children)-2].(woxwidget.Stateful).Widget.(hoverableProps)
		hovered := false
		build := func() TextFieldProps {
			return title.build(hovered, func(inside bool, _ woxui.Rect) { hovered = inside }).(woxwidget.Stateful).Widget.(TextFieldProps)
		}
		field := build()
		run := field.RichRuns[0]
		if field.Value != "Open [Data]" || run.Style.Weight != woxui.FontWeightSemibold || run.Color != body || run.Underline {
			t.Fatalf("title = %q, style = %+v", field.Value, run)
		}
		field.OnHoverOffset(1, true)
		if !build().RichRuns[0].Underline || field.CursorAtOffset(1) != woxui.PointerCursorHand || !field.OnTapOffset(1) || opened != target {
			t.Fatalf("title hover=%v opened=%q", hovered, opened)
		}
		field.OnHoverOffset(0, false)
		if build().RichRuns[0].Underline {
			t.Fatal("title remained underlined after pointer exit")
		}
		details := view.Children[len(view.Children)-1].(woxwidget.Stateful).Widget.(TextFieldProps)
		if !details.RichRuns[0].Underline || details.RichRuns[0].Color != DocumentListMarkerColor {
			t.Fatal("ordinary links should retain their default style")
		}
	}
}

func TestMarkdownLinkCanExcludeKeyboardFocus(t *testing.T) {
	document := ParseMarkdown(`[Install](https://wox.one)`)
	widget := renderMarkdownBlock(document.blocks[0], MarkdownProps{
		ID: "form-help", ExcludeLinkFocus: true, Theme: ControlTheme{Focus: woxui.Color{A: 255}}, OnOpenLink: func(string) {},
	}, 300, new(int), new(int))
	wrap := widget.(woxwidget.Wrap)
	semantics := wrap.Children[0].(woxwidget.Semantics)
	if _, ok := semantics.Child.(woxwidget.Focusable); ok {
		t.Fatal("form help markdown links should match Flutter ExcludeFocus")
	}
	if _, ok := semantics.Child.(woxwidget.Gesture); !ok {
		t.Fatalf("excluded link child = %T, want pointer Gesture", semantics.Child)
	}
}

func TestMarkdownTableUsesCollapsedGridLines(t *testing.T) {
	theme := ControlTheme{Border: woxui.Color{R: 90, G: 90, B: 90, A: 255}, BodyText: woxui.Color{A: 255}}
	widget := renderMarkdownBlock(ParseMarkdown("| A | B |\n| - | - |\n| 1 | 2 |").blocks[0], MarkdownProps{Theme: theme}, 300, new(int), new(int)).(woxwidget.Stack)
	if len(widget.Children) != 2 {
		t.Fatalf("markdown table children = %d, want content plus one outer stroke", len(widget.Children))
	}
	outline := widget.Children[1].Child.(woxwidget.Container)
	if outline.BorderWidth != TableGridBorderWidth || outline.Color.A != 0 {
		t.Fatalf("markdown table stroke = %#v, want the shared 1px frame", outline)
	}
	rows := widget.Children[0].Child.(woxwidget.ScrollView).Child.(woxwidget.Flex)
	header := rows.Children[0].(woxwidget.Flex).Children[0].(woxwidget.Container)
	if header.BorderWidth != 0 || header.RightBorderWidth != TableGridBorderWidth || header.BottomBorderWidth != TableGridBorderWidth {
		t.Fatalf("markdown header cell = %#v, want collapsed right+bottom", header)
	}
	last := rows.Children[1].(woxwidget.Flex).Children[1].(woxwidget.Container)
	if last.RightBorderWidth != 0 || last.BottomBorderWidth != 0 {
		t.Fatalf("markdown last cell = %#v, want the outer frame to own that corner", last)
	}
}

func TestMarkdownLinkUsesHandCursor(t *testing.T) {
	_, _, links := markdownRunsContent(ParseMarkdown("[Dashboard](https://developer.mixdeck.example/dashboard)").blocks[0].runs, 12, ControlTheme{}, false)
	if markdownCursorAt(links, 0) != woxui.PointerCursorHand {
		t.Fatal("hovering a Markdown link should use the hand cursor")
	}
	if markdownCursorAt(links, len("Dashboard")) != woxui.PointerCursorText {
		t.Fatal("text after a Markdown link should keep the text cursor")
	}
}

func TestWoxMarkdownUsesSelectableTextWhenWindowIsSet(t *testing.T) {
	const body = "Copy this and that."
	widget := WoxMarkdown(MarkdownProps{
		ID: "md", Document: ParseMarkdown("Copy **this** and [that](https://wox.one)."),
		Width: 300, Window: &woxui.Window{}, Theme: ControlTheme{BodyText: woxui.Color{A: 255}},
		OnOpenLink: func(string) {},
	})
	flex := widget.(woxwidget.Flex)
	field, ok := flex.Children[0].(woxwidget.Stateful)
	if !ok {
		t.Fatalf("child = %T, want a read-only text field for selection", flex.Children[0])
	}
	props := field.Widget.(TextFieldProps)
	if props.ID != "md-text-1" || props.Label != body || props.Value != body || !props.ReadOnly {
		t.Fatalf("selectable markdown field = %#v, want labeled read-only text %q", props, body)
	}
}

type markdownLineHeightMeasurer struct{}

func (markdownLineHeightMeasurer) MeasureText(value string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	height := float32(14)
	if value == "中文" && style.Weight == woxui.FontWeightSemibold {
		height = 21.3
	}
	return woxui.TextMetrics{Size: woxui.Size{Height: height}}, nil
}

func TestMarkdownSelectableLineHeightFitsEveryRichRun(t *testing.T) {
	style := woxui.TextStyle{Size: 12}
	rich := []TextFieldRichRun{{Start: 4, End: 6, Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold}}}
	lines := []textFieldLine{{start: 0, end: 3}, {start: 4, end: 6}}
	height := markdownSelectableLineHeight("abc\n中文", lines, rich, style, markdownLineHeightMeasurer{})
	if height != 22 {
		t.Fatalf("line height = %g, want 22 for the tallest measured run", height)
	}
}

func TestMarkdownCodeCopyButtons(t *testing.T) {
	provider := &memoryClipboard{}
	SetClipboardProvider(provider)
	t.Cleanup(func() { SetClipboardProvider(nil) })

	const source = "```go\n  first  \nsecond\n\n```\n\n```\nplain text\n```"
	props := MarkdownProps{ID: "md", Document: ParseMarkdown(source), Width: 300, Window: &woxui.Window{}, Theme: ControlTheme{BodyText: woxui.Color{A: 255}}}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return WoxMarkdown(props) })
	defer host.Dispose()
	host.AttachServices(&hotkeyRecorderHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 240}, Scale: 1})
	if diagnostics := host.Snapshot().Diagnostics; len(diagnostics) > 0 {
		t.Fatalf("Markdown accessibility diagnostics: %v", diagnostics)
	}
	buttons := map[string]woxui.AccessibilityNode{}
	for _, node := range host.Snapshot().Tree.Nodes {
		if strings.Contains(node.AutomationID, "code-copy") {
			buttons[node.AutomationID] = node
		}
	}
	if len(buttons) != 2 {
		t.Fatalf("copy buttons = %#v, want one per code block", buttons)
	}
	first := buttons["md-code-copy-1"]
	if first.Role != woxui.AccessibilityRoleButton || first.Label == "" || first.Bounds.X < 250 {
		t.Fatalf("first copy button = %#v, want a labeled button at the right edge", first)
	}
	point := woxui.Point{X: first.Bounds.X + first.Bounds.Width/2, Y: first.Bounds.Y + first.Bounds.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
	if provider.text != "  first  \nsecond\n" {
		t.Fatalf("copied first block = %q", provider.text)
	}
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 240}, Scale: 1})
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID == "md-code-copy-1" && node.Label != i18n.GetI18nManager().TranslateWox(context.Background(), "toolbar_copied") {
			t.Fatalf("copied button label = %q", node.Label)
		}
		if node.AutomationID == "md-code-copy-2" && node.Label != first.Label {
			t.Fatalf("other button label changed: %q", node.Label)
		}
	}
	if !host.FocusAutomationID("md-code-copy-2") || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) {
		t.Fatal("second copy button must be keyboard accessible")
	}
	if provider.text != "plain text" {
		t.Fatalf("copied second block = %q", provider.text)
	}
}

type failingMarkdownClipboard struct{}

func (failingMarkdownClipboard) ReadText() (string, error) { return "", nil }
func (failingMarkdownClipboard) WriteText(string) error    { return errors.New("clipboard unavailable") }

func TestMarkdownCopyFailureDoesNotConfirm(t *testing.T) {
	SetClipboardProvider(failingMarkdownClipboard{})
	t.Cleanup(func() { SetClipboardProvider(nil) })
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxMarkdown(MarkdownProps{ID: "md", Document: ParseMarkdown("```\ntext\n```"), Width: 300})
	})
	defer host.Dispose()
	host.AttachServices(&hotkeyRecorderHostServices{})
	frame := func() {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 100}, Scale: 1})
	}
	frame()
	if !host.FocusAutomationID("md-code-copy-1") || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) {
		t.Fatal("copy button must be keyboard accessible")
	}
	frame()
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID == "md-code-copy-1" {
			if node.Label != i18n.GetI18nManager().TranslateWox(context.Background(), "selection_copy_to_clipboard") {
				t.Fatalf("failed copy changed button label to %q", node.Label)
			}
			return
		}
	}
	t.Fatal("copy button missing")
}

func TestWoxMarkdownSelectAllCopiesPlainText(t *testing.T) {
	provider := &memoryClipboard{}
	SetClipboardProvider(provider)
	t.Cleanup(func() { SetClipboardProvider(nil) })

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return WoxMarkdown(MarkdownProps{
			ID: "md", Document: ParseMarkdown("Copy **this** and [that](https://wox.one)."),
			Width: 300, Window: &woxui.Window{}, Theme: ControlTheme{BodyText: woxui.Color{A: 255}},
			OnOpenLink: func(string) {},
		})
	})
	host.AttachServices(&hotkeyRecorderHostServices{})
	displayList := &woxui.DisplayList{}
	host.Frame(displayList, woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 80}, PixelSize: woxui.PixelSize{Width: 300, Height: 80}, Scale: 1})
	if diagnostics := host.Snapshot().Diagnostics; len(diagnostics) > 0 {
		t.Fatalf("selectable markdown semantics diagnostics: %v", diagnostics)
	}
	host.RequestFocus("md-text-1")
	primary := woxui.KeyModifierControl | woxui.KeyModifierMeta
	if !host.Key(woxui.KeyEvent{Key: woxui.Key("a"), Modifiers: primary, Down: true}) {
		t.Fatal("Ctrl/Cmd+A should select the markdown text")
	}
	if !host.Key(woxui.KeyEvent{Key: woxui.Key("c"), Modifiers: primary, Down: true}) {
		t.Fatal("Ctrl/Cmd+C should copy the selected markdown text")
	}
	if provider.text != "Copy this and that." {
		t.Fatalf("copied markdown = %q, want the rendered plain text", provider.text)
	}
}

// TestChatMarkdownStartsWithoutSelection compares the actual paint output, not just controller state.
func TestChatMarkdownStartsWithoutSelection(t *testing.T) {
	props := MarkdownProps{
		ID: "md", Document: ParseMarkdown("First paragraph\n\n- List item\n\nLast paragraph"),
		Width: 300, Window: &woxui.Window{},
		Theme: ControlTheme{BodyText: woxui.Color{R: 220, A: 255}, TextSelectionBackground: woxui.Color{B: 180, A: 255}},
	}
	render := func(selection *MarkdownSelection) *woxui.DisplayList {
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			props.Selection = selection
			if selection != nil {
				selection.Reset()
			}
			return WoxMarkdown(props)
		})
		host.AttachServices(&hotkeyRecorderHostServices{})
		list := &woxui.DisplayList{}
		host.Frame(list, woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 200}, PixelSize: woxui.PixelSize{Width: 300, Height: 200}, Scale: 1})
		return list
	}
	if err := render(nil).Compare(render(&MarkdownSelection{})); err != nil {
		t.Fatalf("opening an answer changed its unselected paint: %v", err)
	}
}

func TestMarkdownShiftClickSelectsAcrossParagraphs(t *testing.T) {
	var selection MarkdownSelection
	props := MarkdownProps{
		ID: "md", Document: ParseMarkdown("First paragraph\n\nMiddle paragraph\n\nLast paragraph"),
		Width: 300, Window: &woxui.Window{},
		Theme: ControlTheme{BodyText: woxui.Color{R: 220, A: 255}, TextSelectionBackground: woxui.Color{B: 180, A: 255}},
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		selection.Reset()
		props.Selection = &selection
		return WoxMarkdown(props)
	})
	defer host.Dispose()
	host.AttachServices(&hotkeyRecorderHostServices{})
	frame := func() {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 300, Height: 160}, PixelSize: woxui.PixelSize{Width: 300, Height: 160}, Scale: 1})
	}
	frame()

	first, ok := host.BoundsForKey("md-text-1")
	if !ok {
		t.Fatal("first paragraph bounds missing")
	}
	last, ok := host.BoundsForKey("md-text-3")
	if !ok {
		t.Fatal("last paragraph bounds missing")
	}
	start := woxui.Point{X: first.X + first.Width - 2, Y: first.Y + 5}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: start})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: start})
	frame()

	end := woxui.Point{X: last.X + last.Width - 2, Y: last.Y + 5}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: end, Modifiers: woxui.KeyModifierShift})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: end})
	frame()

	const want = "\nMiddle paragraph\nLast paragraph"
	if got := selection.SelectedText(); got != want {
		t.Fatalf("cross-paragraph Shift+Click selected %q, want %q", got, want)
	}
}

// TestChatMarkdownDragCopyAndClear exercises the real pointer, scrolling and paint paths.
func TestChatMarkdownDragCopyAndClear(t *testing.T) {
	provider := &memoryClipboard{}
	SetClipboardProvider(provider)
	t.Cleanup(func() { SetClipboardProvider(nil) })
	for _, scale := range []float32{1, 1.5, 2} {
		var selection MarkdownSelection
		props := MarkdownProps{
			ID: "md", Document: ParseMarkdown("First paragraph\n\n- List item\n\n```\ncode\n```\n\nLast paragraph"),
			Width: 300, Window: &woxui.Window{},
			Theme: ControlTheme{BodyText: woxui.Color{R: 220, A: 255}, TextSelectionBackground: woxui.Color{B: 180, A: 255}},
		}
		height := woxwidget.MeasureStateless(props.Window, WoxMarkdown(props), 300).Height
		offset := float32(0)
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			selection.Reset()
			props.Selection = &selection
			return woxwidget.Container{Width: 340, Height: 200, Padding: woxwidget.Insets{Left: 18, Top: 10}, Child: woxwidget.Flex{
				Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
					WoxScrollView(ScrollViewProps{
						Key: "scroll", Width: 300, Height: 90, ContentHeight: height, Offset: offset, HideScrollbar: true,
						OnScroll: func(delta float32) { offset = min(max(float32(0), offset+delta), height-90) }, Content: WoxMarkdown(props),
					}),
					woxwidget.Focusable{Key: "outside", Child: woxwidget.Container{Width: 300, Height: 20}},
				},
			}}
		})
		host.AttachServices(&hotkeyRecorderHostServices{})
		frame := func() *woxui.DisplayList {
			list := &woxui.DisplayList{}
			host.Frame(list, woxui.FrameInfo{Size: woxui.Size{Width: 340, Height: 200}, PixelSize: woxui.PixelSize{Width: int(340 * scale), Height: int(200 * scale)}, Scale: scale})
			return list
		}
		frame()
		host.RequestFocus("outside")
		initial := frame()
		first, _ := host.BoundsForKey("md-text-1")
		start := woxui.Point{X: first.X + first.Width - 2, Y: first.Y + 5}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: start})
		frame()
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: start, Scroll: woxui.Point{Y: -100}})
		frame()
		if offset <= 0 {
			t.Fatal("text selection swallowed the parent scroll")
		}
		last, _ := host.BoundsForKey("md-text-4")
		end := woxui.Point{X: last.X + last.Width - 2, Y: last.Y + 5}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: end})
		frame()
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: end})
		frame()
		const want = "\nList item\ncode\nLast paragraph"
		if got := selection.SelectedText(); got != want {
			t.Fatalf("scale %v: drag selection = %q, want %q", scale, got, want)
		}
		host.Key(woxui.KeyEvent{Key: "c", Modifiers: woxui.KeyModifierControl | woxui.KeyModifierMeta, Down: true})
		if provider.text != want {
			t.Fatalf("scale %v: copied %q", scale, provider.text)
		}
		host.Key(woxui.KeyEvent{Key: "a", Modifiers: woxui.KeyModifierControl | woxui.KeyModifierMeta, Down: true})
		host.Key(woxui.KeyEvent{Key: "c", Modifiers: woxui.KeyModifierControl | woxui.KeyModifierMeta, Down: true})
		if provider.text != "First paragraph" {
			t.Fatalf("keyboard selection retained stale sibling ranges: %q", provider.text)
		}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: end})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: end})
		offset = 0
		host.RequestFocus("outside")
		if err := initial.Compare(frame()); err != nil {
			t.Fatalf("scale %v: clearing selection left highlighted text: %v", scale, err)
		}
	}
}

func TestMarkdownSelectionSpansFieldsInBothDirections(t *testing.T) {
	var selection MarkdownSelection
	selection.Reset()
	for index, value := range []string{"first", "middle", "last"} {
		field := selection.field(value, value)
		field.bounds = woxui.Rect{X: 0, Y: float32(index * 20), Width: 100, Height: 16}
		field.hitTest = func(point woxui.Point) int {
			if point.X < 50 {
				return 1
			}
			return 3
		}
	}
	selection.selectField(selection.fields[0], 2)
	selection.dragging = true
	selection.extend(woxui.Point{X: 5, Y: 45})
	if got := selection.SelectedText(); got != "rst\nmiddle\nl" {
		t.Fatalf("forward selection = %q", got)
	}
	selection.dragging = false
	selection.extend(woxui.Point{X: 80, Y: 45})
	if got := selection.SelectedText(); got != "rst\nmiddle\nl" {
		t.Fatalf("ended drag changed selection = %q", got)
	}
	selection.selectField(selection.fields[2], 3)
	selection.dragging = true
	selection.extend(woxui.Point{X: 5, Y: 5})
	if got := selection.SelectedText(); got != "irst\nmiddle\nlas" {
		t.Fatalf("backward selection = %q", got)
	}
	selection.Reset()
	for _, value := range []string{"first", "middle", "last"} {
		selection.field(value, value)
	}
	if got := selection.SelectedText(); got != "irst\nmiddle\nlas" {
		t.Fatalf("selection after widget rebuild = %q", got)
	}
}

// BenchmarkChatMarkdownScroll compares the same retained scrolling path with and without shared selection.
func BenchmarkChatMarkdownScroll(b *testing.B) {
	for _, shared := range []bool{false, true} {
		name := "independent"
		if shared {
			name = "shared"
		}
		b.Run(name, func(b *testing.B) {
			props := MarkdownProps{
				ID: "md", Width: 500, Window: &woxui.Window{},
				Document: ParseMarkdown(strings.Repeat("Paragraph with **bold text**.\n\n- First item\n- Second item\n\n", 30)),
			}
			height := woxwidget.MeasureStateless(props.Window, WoxMarkdown(props), 500).Height
			var selection MarkdownSelection
			offset := float32(0)
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
				if shared {
					selection.Reset()
					props.Selection = &selection
				}
				return woxwidget.ScrollView{Width: 500, Height: 300, ContentHeight: height, Offset: offset, Child: WoxMarkdown(props)}
			})
			host.AttachServices(&hotkeyRecorderHostServices{})
			frame := woxui.FrameInfo{Size: woxui.Size{Width: 500, Height: 300}, PixelSize: woxui.PixelSize{Width: 500, Height: 300}, Scale: 1}
			host.Frame(&woxui.DisplayList{}, frame)
			b.ReportAllocs()
			b.ResetTimer()
			for index := 0; index < b.N; index++ {
				offset = float32(index%20) * (height - 300) / 20
				host.Frame(&woxui.DisplayList{}, frame)
			}
		})
	}
}

func TestMarkdownTableRowExpandsForWrappedMultiLineCells(t *testing.T) {
	theme := ControlTheme{Border: woxui.Color{R: 90, G: 90, B: 90, A: 255}, BodyText: woxui.Color{A: 255}}
	table := markdownTableData{
		headerRows: 1,
		rows: [][]string{
			{"Time", "Place", "Detail"},
			{"11:30", "二年坂", "Line 1\nLine 2\nLine 3\nLine 4"},
		},
	}
	widget := markdownTableWidget(table, MarkdownProps{
		ID:    "preview",
		Theme: theme,
	}, 360, new(int))

	frame := widget.(woxwidget.Stack)
	scroll := frame.Children[0].Child.(woxwidget.ScrollView)
	rows := scroll.Child.(woxwidget.Flex)
	if len(rows.Children) != 2 {
		t.Fatalf("row count = %d, want 2", len(rows.Children))
	}

	headerCell := rows.Children[0].(woxwidget.Flex).Children[0].(woxwidget.Container)
	if headerCell.Height != 38 {
		t.Fatalf("short header row height = %v, want 38", headerCell.Height)
	}

	bodyCell := rows.Children[1].(woxwidget.Flex).Children[2].(woxwidget.Container)
	if bodyCell.Height <= 38 {
		t.Fatalf("wrapped multi-line cell height = %v, want > 38", bodyCell.Height)
	}
	if scroll.Height != headerCell.Height+bodyCell.Height {
		t.Fatalf("table scroll height = %v, want %v", scroll.Height, headerCell.Height+bodyCell.Height)
	}
}

func TestWoxMarkdownScalesHeadingsAndAddsTopGap(t *testing.T) {
	document := ParseMarkdown("# H1\n\n## H2\n\nbody\n\n### H3")
	root := WoxMarkdown(MarkdownProps{
		ID:       "md",
		Document: document,
		Width:    300,
		FontSize: 14,
		BlockGap: 10,
	}).(woxwidget.Flex)
	if len(root.Children) != 4 {
		t.Fatalf("children = %d, want 4", len(root.Children))
	}
	h1 := root.Children[0].(woxwidget.Wrap)
	if size := h1.Children[0].(woxwidget.Text).Style.Size; size != 22 {
		t.Fatalf("h1 font size = %v, want 22", size)
	}
	// Consecutive heading stays unwrapped.
	h2 := root.Children[1].(woxwidget.Wrap)
	if size := h2.Children[0].(woxwidget.Text).Style.Size; size != 18 {
		t.Fatalf("h2 font size = %v, want 18", size)
	}
	// Heading after paragraph gets extra top padding.
	h3Container, ok := root.Children[3].(woxwidget.Container)
	if !ok || h3Container.Padding.Top != 5 {
		t.Fatalf("h3 wrapper = %#v, want Container with Top=5", root.Children[3])
	}
	h3 := h3Container.Child.(woxwidget.Wrap)
	if size := h3.Children[0].(woxwidget.Text).Style.Size; size != 16 {
		t.Fatalf("h3 font size = %v, want 16", size)
	}
}

type countingMarkdownMeasurer struct {
	calls int
}

func (m *countingMarkdownMeasurer) MeasureText(value string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	m.calls++
	return woxui.TextMetrics{Size: woxui.Size{Width: float32(len([]rune(value))) * 7, Height: style.Size + 4}}, nil
}

func TestMarkdownSelectableTextLayoutCachesAndInvalidates(t *testing.T) {
	cache := newMarkdownLayoutCache()
	measurer := &countingMarkdownMeasurer{}
	style := woxui.TextStyle{Size: 12}
	rich := []TextFieldRichRun{{Start: 0, End: 5, Style: style}}
	value := "Hello world"

	lines1, h1 := markdownSelectableTextLayout(cache, 1, value, rich, style, 200, measurer, "Inter", nil)
	firstCalls := measurer.calls
	if firstCalls == 0 {
		t.Fatal("expected initial layout to measure text")
	}

	lines2, h2 := markdownSelectableTextLayout(cache, 1, value, rich, style, 200, measurer, "Inter", nil)
	if measurer.calls != firstCalls {
		t.Fatalf("cache hit re-measured text: calls %d -> %d", firstCalls, measurer.calls)
	}
	if len(lines1) != len(lines2) || h1 != h2 {
		t.Fatalf("cached layout mismatch: (%d, %v) vs (%d, %v)", len(lines1), h1, len(lines2), h2)
	}

	markdownSelectableTextLayout(cache, 1, value, rich, style, 120, measurer, "Inter", nil)
	if measurer.calls == firstCalls {
		t.Fatal("width change did not invalidate cached layout")
	}
	afterWidth := measurer.calls

	markdownSelectableTextLayout(cache, 1, value, rich, woxui.TextStyle{Size: 14}, 120, measurer, "Inter", nil)
	if measurer.calls == afterWidth {
		t.Fatal("font size change did not invalidate cached layout")
	}
	afterSize := measurer.calls

	markdownSelectableTextLayout(cache, 1, value, rich, woxui.TextStyle{Size: 14}, 120, measurer, "Menlo", nil)
	if measurer.calls == afterSize {
		t.Fatal("font family change did not invalidate cached layout")
	}
}

func TestTextFieldRichSegmentsFastPathsMatchFallback(t *testing.T) {
	base := woxui.TextStyle{Size: 12}
	bold := woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold}

	empty := textFieldRichSegments(2, 6, base, nil)
	if len(empty) != 1 || empty[0].Start != 2 || empty[0].End != 6 || empty[0].Style != base {
		t.Fatalf("empty runs = %+v", empty)
	}

	single := textFieldRichSegments(2, 6, base, []TextFieldRichRun{{Start: 0, End: 10, Style: bold}})
	if len(single) != 1 || single[0].Start != 2 || single[0].End != 6 || single[0].Style != bold {
		t.Fatalf("single covering run = %+v", single)
	}

	sorted := []TextFieldRichRun{
		{Start: 1, End: 3, Style: bold},
		{Start: 5, End: 8, Style: bold},
	}
	got := textFieldRichSegments(0, 10, base, sorted)
	if len(got) != 5 || got[0].Start != 0 || got[0].End != 1 || got[1].Start != 1 || got[1].End != 3 ||
		got[2].Start != 3 || got[2].End != 5 || got[3].Start != 5 || got[3].End != 8 || got[4].Start != 8 || got[4].End != 10 {
		t.Fatalf("sorted non-overlapping = %+v", got)
	}
	if got[0].Style != base || got[1].Style != bold || got[2].Style != base || got[3].Style != bold || got[4].Style != base {
		t.Fatalf("sorted styles = %+v", got)
	}
}

func TestWoxMarkdownScrollPassesRepaintDebugVerify(t *testing.T) {
	props := MarkdownProps{
		ID:       "md-verify",
		Width:    320,
		Window:   &woxui.Window{},
		Document: ParseMarkdown(strings.Repeat("Paragraph with **bold** text.\n\n- Item one\n- Item two\n\n", 8)),
		Theme:    ControlTheme{BodyText: woxui.Color{R: 220, G: 220, B: 220, A: 255}},
	}
	var selection MarkdownSelection
	offset := float32(0)
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		selection.Reset()
		props.Selection = &selection
		return woxwidget.ScrollView{Width: 320, Height: 180, Offset: offset, Child: WoxMarkdown(props)}
	})
	defer host.Dispose()
	host.AttachServices(&hotkeyRecorderHostServices{})
	host.SetRepaintDebugMode(woxwidget.RepaintDebugVerify)
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 180}, PixelSize: woxui.PixelSize{Width: 320, Height: 180}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	offset = 80
	host.Frame(&woxui.DisplayList{}, frame)
	if diagnostics := host.Snapshot().Diagnostics; len(diagnostics) > 0 {
		t.Fatalf("RepaintDebugVerify diagnostics: %v", diagnostics)
	}
}

func TestWoxMarkdownRendersItalicAndBoldItalic(t *testing.T) {
	doc := ParseMarkdown("a *italic* and ***both***")
	if len(doc.blocks) != 1 {
		t.Fatalf("blocks = %d, want 1", len(doc.blocks))
	}
	runs := doc.blocks[0].runs
	foundItalic, foundBoth := false, false
	for _, run := range runs {
		if run.text == "italic" && run.style.italic && !run.style.bold {
			foundItalic = true
		}
		if run.text == "both" && run.style.italic && run.style.bold {
			foundBoth = true
		}
	}
	if !foundItalic || !foundBoth {
		t.Fatalf("runs = %+v, want italic and bold+italic", runs)
	}

	// Verify Wrap path sets Italic on Text widgets.
	wrapped := markdownRunsWidget(runs, MarkdownProps{ID: "md"}, 300, 12, new(int), nil).(woxwidget.Wrap)
	wrapItalic, wrapBoth := false, false
	for _, child := range wrapped.Children {
		if text, ok := child.(woxwidget.Text); ok {
			if text.Value == "italic" && text.Style.Italic && text.Style.Weight != woxui.FontWeightSemibold {
				wrapItalic = true
			}
			if text.Value == "both" && text.Style.Italic && text.Style.Weight == woxui.FontWeightSemibold {
				wrapBoth = true
			}
		}
	}
	if !wrapItalic || !wrapBoth {
		t.Fatalf("wrap italic=%v both=%v children=%+v", wrapItalic, wrapBoth, wrapped.Children)
	}

	// Verify selectable TextField path sets Italic on TextFieldRichRun.
	_, rich, _ := markdownRunsContent(runs, 12, ControlTheme{}, false)
	richItalic, richBoth := false, false
	for _, r := range rich {
		if r.Style.Italic && r.Style.Weight != woxui.FontWeightSemibold {
			richItalic = true
		}
		if r.Style.Italic && r.Style.Weight == woxui.FontWeightSemibold {
			richBoth = true
		}
	}
	if !richItalic || !richBoth {
		t.Fatalf("rich italic=%v both=%v rich=%+v", richItalic, richBoth, rich)
	}
}

func TestWoxMarkdownCustomBlockSlotAndFallback(t *testing.T) {
	src := "```wox-block:slot-a\nfallback A\n```\n\n```wox-block:missing\nfallback missing\n```"

	// Default ParseMarkdown leaves wox-block fences as regular code blocks.
	defaultDoc := ParseMarkdown(src)
	if len(defaultDoc.blocks) != 2 || defaultDoc.blocks[0].kind != markdownCode || defaultDoc.blocks[1].kind != markdownCode {
		t.Fatalf("default parse = %+v, want code blocks", defaultDoc.blocks)
	}

	customDoc := ParseMarkdownWithOptions(src, MarkdownParseOptions{EnableCustomBlocks: true})
	if len(customDoc.blocks) != 2 || customDoc.blocks[0].kind != markdownCustomBlock || customDoc.blocks[1].kind != markdownCustomBlock {
		t.Fatalf("custom parse = %+v, want custom blocks", customDoc.blocks)
	}
	var seen []string
	root := WoxMarkdown(MarkdownProps{
		ID: "md", Document: customDoc, Width: 300,
		RenderCustomBlock: func(key, fallback string, _ float32) woxwidget.Widget {
			seen = append(seen, key)
			if key == "slot-a" {
				return woxwidget.Text{Value: "CUSTOM:" + fallback}
			}
			return nil
		},
	}).(woxwidget.Flex)
	if len(seen) != 2 || seen[0] != "slot-a" || seen[1] != "missing" {
		t.Fatalf("rendered keys = %v", seen)
	}
	slotContainer, ok := root.Children[0].(woxwidget.Container)
	if !ok {
		t.Fatalf("slot-a widget = %T, want Container", root.Children[0])
	}
	if txt, ok := slotContainer.Child.(woxwidget.Text); !ok || txt.Value != "CUSTOM:fallback A" {
		t.Fatalf("slot-a child = %#v, want CUSTOM:fallback A", slotContainer.Child)
	}
	missingContainer, ok := root.Children[1].(woxwidget.Container)
	if !ok {
		t.Fatalf("missing fallback widget = %T, want Container", root.Children[1])
	}
	if tb, ok := missingContainer.Child.(woxwidget.TextBlock); !ok || tb.Value != "fallback missing" {
		t.Fatalf("missing fallback child = %#v, want fallback missing", missingContainer.Child)
	}
}
