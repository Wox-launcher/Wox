package markdowndoc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNoteCodecsPreserveSupportedFormattingAndEscapeHTML(t *testing.T) {
	document := Document{Blocks: []Block{
		{Type: BlockHeading1, Text: "Hello <Wox>", Spans: []Span{{Start: 0, End: 5, Bold: true}}},
		{Type: BlockTask, Text: "ship notes", Checked: true, Spans: []Span{{Start: 5, End: 10, Strike: true}}},
		{Type: BlockQuote, Text: "中文"},
	}}
	markdown := ToMarkdown(document)
	if !strings.Contains(markdown, "# **Hello** <Wox>") || !strings.Contains(markdown, "- [x]") {
		t.Fatalf("unexpected markdown: %s", markdown)
	}
	htmlValue := ToHTML(document)
	if strings.Contains(htmlValue, "<Wox>") || !strings.Contains(htmlValue, "&lt;Wox&gt;") || !strings.Contains(htmlValue, "<strong>Hello</strong>") {
		t.Fatalf("unexpected html: %s", htmlValue)
	}
	plain := ToPlainText(document)
	if !strings.Contains(plain, "☑ ship notes") || !strings.Contains(plain, "> 中文") {
		t.Fatalf("unexpected plain text: %s", plain)
	}
}

func TestParseMarkdownKeepsBareURLs(t *testing.T) {
	const url = "https://v2ex.com/t/93922"
	document := ParseMarkdown(url)
	if len(document.Blocks) != 1 || document.Blocks[0].Type != BlockParagraph || document.Blocks[0].Text != url {
		t.Fatalf("bare URL was dropped: %#v", document.Blocks)
	}
	if len(document.Blocks[0].Spans) == 0 || document.Blocks[0].Spans[0].Link != url {
		t.Fatalf("bare URL was not stored as a link span: %#v", document.Blocks[0])
	}
	if got := ToMarkdown(document); !strings.Contains(got, url) {
		t.Fatalf("exported markdown lost the URL: %q", got)
	}
}

func TestParseMarkdownKeepsPunctuationAdjacentBold(t *testing.T) {
	for _, input := range []string{"**通常不行。**孩子", "- **没有资格：**内地"} {
		for _, source := range []string{input, ToMarkdown(ParseMarkdown(input))} {
			document := ParseMarkdown(source)
			if len(document.Blocks) != 1 || len(document.Blocks[0].Spans) != 1 || !document.Blocks[0].Spans[0].Bold {
				t.Fatalf("source %q: blocks = %#v, want one bold span", source, document.Blocks)
			}
			span := document.Blocks[0].Spans[0]
			if span.Start != 0 || span.End != 5 {
				t.Fatalf("source %q: bold span = %#v, want first five runes", source, span)
			}
		}
	}
}

func TestParseMarkdownBuildsRichBlocks(t *testing.T) {
	document := ParseMarkdown("# **Title**\n- [x] done\n- item\n\n> quote")
	if len(document.Blocks) != 4 {
		t.Fatalf("block count = %d, want 4: %#v", len(document.Blocks), document.Blocks)
	}
	if document.Blocks[0].Type != BlockHeading1 || len(document.Blocks[0].Spans) == 0 || !document.Blocks[0].Spans[0].Bold {
		t.Fatalf("heading formatting not preserved: %#v", document.Blocks[0])
	}
	if document.Blocks[1].Type != BlockTask || !document.Blocks[1].Checked || document.Blocks[2].Type != BlockBullet {
		t.Fatalf("list types not preserved: %#v", document.Blocks[1:3])
	}
	if document.Blocks[3].Type != BlockQuote {
		t.Fatalf("quote type = %s", document.Blocks[3].Type)
	}
}

func TestParseMarkdownKeepsSoftLineBreaksInOneBlock(t *testing.T) {
	const markdown = "first line with [link](https://wox.one)\nsecond line"
	document := ParseMarkdown(markdown)
	if len(document.Blocks) != 1 || document.Blocks[0].Text != "first line with link\nsecond line" {
		t.Fatalf("soft break blocks = %#v", document.Blocks)
	}
	if len(document.Blocks[0].Spans) != 1 || document.Blocks[0].Spans[0].Link != "https://wox.one" || document.Blocks[0].Spans[0].Start != 16 || document.Blocks[0].Spans[0].End != 20 {
		t.Fatalf("soft break link span = %#v", document.Blocks[0].Spans)
	}
	if got := ToMarkdown(document); got != markdown {
		t.Fatalf("soft break markdown = %q, want the original source", got)
	}
}

func TestParseMarkdownKeepsBlankLinesAsEmptyParagraphs(t *testing.T) {
	document := ParseMarkdown("first\n\nsecond\n\n\nthird")
	if len(document.Blocks) != 6 {
		t.Fatalf("blocks = %#v", document.Blocks)
	}
	want := []string{"first", "", "second", "", "", "third"}
	for index, text := range want {
		if document.Blocks[index].Type != BlockParagraph || document.Blocks[index].Text != text {
			t.Fatalf("block %d = %#v, want paragraph %q", index, document.Blocks[index], text)
		}
	}
	if got := ToMarkdown(document); got != "first\n\nsecond\n\n\nthird" {
		t.Fatalf("markdown round-trip = %q", got)
	}
}

func TestMarkdownRoundTripPreservesExplicitBlankParagraphs(t *testing.T) {
	for _, pair := range [][2]BlockType{
		{BlockParagraph, BlockHeading1},
		{BlockTask, BlockHeading1},
		{BlockHeading1, BlockTask},
		{BlockParagraph, BlockParagraph},
	} {
		for _, blanks := range []int{1, 2} {
			blocks := []Block{{Type: pair[0], Text: "first"}}
			for i := 0; i < blanks; i++ {
				blocks = append(blocks, Block{Type: BlockParagraph})
			}
			blocks = append(blocks, Block{Type: pair[1], Text: "second"})
			document := Document{Blocks: blocks}
			for cycle := 0; cycle < 2; cycle++ {
				markdown := ToMarkdown(document)
				document = ParseMarkdown(markdown)
				if len(document.Blocks) != len(blocks) {
					t.Fatalf("%v, %d blanks, cycle %d: %q parsed as %#v", pair, blanks, cycle, markdown, document.Blocks)
				}
				for i, want := range blocks {
					if document.Blocks[i].Type != want.Type || document.Blocks[i].Text != want.Text {
						t.Fatalf("%v, %d blanks, cycle %d: block %d = %#v", pair, blanks, cycle, i, document.Blocks[i])
					}
				}
			}
		}
	}
}

func TestMarkdownCaretSkipsLinkDestination(t *testing.T) {
	document := ParseMarkdown("最终改名 **Wox**，寓意 it just works. 见[建议](https://v2ex.com/t/986005/#r_939222)后面")
	if len(document.Blocks) != 1 {
		t.Fatalf("blocks = %#v", document.Blocks)
	}
	markdown := ToMarkdown(document)
	urlOff := utf8.RuneCountInString(markdown[:strings.Index(markdown, "https://v2ex.com")])
	textOff := MarkdownTextOffset(document.Blocks[0], urlOff+3)
	if got := []rune(document.Blocks[0].Text)[:textOff]; !strings.HasSuffix(string(got), "建议") || strings.Contains(string(got), "后面") {
		t.Fatalf("url caret mapped to %q (%d), want the link label", string(got), textOff)
	}
}

func TestDocumentCharacterCountSkipsMarkupAndWhitespace(t *testing.T) {
	document := ParseMarkdown("# Title\n\nhello **world**\n\n| A | B |\n| --- | --- |\n| 1 | 2 |")
	if got := DocumentCharacterCount(document); got != 19 {
		t.Fatalf("character count = %d, want 19 for TitlehelloworldAB12", got)
	}
}

func TestMapMarkdownRecordsHeadingAndBodyCarets(t *testing.T) {
	mapped := MapMarkdown(ParseMarkdown("# Title\n\nbody"))
	if mapped.Markdown != "# Title\n\nbody" {
		t.Fatalf("markdown = %q", mapped.Markdown)
	}
	if len(mapped.Blocks) != 2 {
		t.Fatalf("spans = %#v", mapped.Blocks)
	}
	if mapped.Blocks[0].Start != 0 || mapped.Blocks[0].TextStart != 2 || mapped.Blocks[0].End != 7 {
		t.Fatalf("heading span = %+v, want [0,2,7]", mapped.Blocks[0])
	}
	if mapped.Blocks[1].Start != 9 || mapped.Blocks[1].TextStart != 9 || mapped.Blocks[1].End != 13 {
		t.Fatalf("body span = %+v, want [9,9,13]", mapped.Blocks[1])
	}
}

func TestParseMarkdownDoesNotInsertBlankBetweenHeadingAndBody(t *testing.T) {
	document := ParseMarkdown("# Title\n\nbody")
	if len(document.Blocks) != 2 || document.Blocks[0].Type != BlockHeading1 || document.Blocks[1].Text != "body" {
		t.Fatalf("heading body = %#v", document.Blocks)
	}
	if got := ToMarkdown(document); got != "# Title\n\nbody" {
		t.Fatalf("heading markdown = %q", got)
	}
}

func TestParseMarkdownKeepsTightListsWithoutBlankLines(t *testing.T) {
	document := ParseMarkdown("- a\n- b\n\npara")
	if len(document.Blocks) != 3 || document.Blocks[0].Type != BlockBullet || document.Blocks[1].Type != BlockBullet || document.Blocks[2].Text != "para" {
		t.Fatalf("tight list = %#v", document.Blocks)
	}
	if got := ToMarkdown(document); got != "- a\n- b\n\npara" {
		t.Fatalf("list markdown = %q", got)
	}
}

func TestParseMarkdownKeepsMultilineCodeEditableAndExportsOneFence(t *testing.T) {
	document := ParseMarkdown("```go\nfirst()\nsecond()\n```")
	if len(document.Blocks) != 2 || document.Blocks[0].Type != BlockCode || document.Blocks[1].Type != BlockCode {
		t.Fatalf("multiline code was not normalized into editable lines: %#v", document.Blocks)
	}
	if got := ToMarkdown(document); got != "```\nfirst()\nsecond()\n```" {
		t.Fatalf("unexpected multiline code export: %q", got)
	}
}

func TestNormalizeDocumentClampsInvalidSpansAndRepairsEmptyDocument(t *testing.T) {
	document := NormalizeDocument(Document{Blocks: []Block{{Text: "中a", Spans: []Span{{Start: -3, End: 99, Italic: true}, {Start: 1, End: 1, Bold: true}}}}})
	if document.Version != Version || document.Blocks[0].ID == "" || document.Blocks[0].Type != BlockParagraph {
		t.Fatalf("document was not repaired: %#v", document)
	}
	if len(document.Blocks[0].Spans) != 1 || document.Blocks[0].Spans[0].Start != 0 || document.Blocks[0].Spans[0].End != 2 {
		t.Fatalf("spans were not normalized: %#v", document.Blocks[0].Spans)
	}
	if len(NormalizeDocument(Document{}).Blocks) != 1 {
		t.Fatal("empty document should receive one paragraph")
	}
}

func TestHTMLExportRejectsExecutableLinkSchemes(t *testing.T) {
	document := Document{Blocks: []Block{{Text: "click", Spans: []Span{{Start: 0, End: 5, Link: "javascript:alert(1)"}}}}}
	value := ToHTML(document)
	if strings.Contains(value, "javascript:") || strings.Contains(value, "<a ") {
		t.Fatalf("unsafe link was exported: %s", value)
	}
}

func TestDocumentIsEmptyIgnoresBlankBlocksAndKeepsStructuralContent(t *testing.T) {
	if !DocumentIsEmpty(EmptyDocument()) || !DocumentIsEmpty(Document{Blocks: []Block{{Type: BlockHeading1, Text: "  "}, {Type: BlockTask}}}) {
		t.Fatal("blank notes should be empty")
	}
	if DocumentIsEmpty(Document{Blocks: []Block{{Text: "hello"}}}) || DocumentIsEmpty(Document{Blocks: []Block{{Type: BlockDivider}}}) {
		t.Fatal("typed or divider notes should be kept")
	}
}

func TestParseMarkdownKeepsGFMTables(t *testing.T) {
	document := ParseMarkdown("| A | **B** |\n| --- | --- |\n| 1 | 2 |")
	if len(document.Blocks) != 1 || document.Blocks[0].Type != BlockTable || document.Blocks[0].Table == nil {
		t.Fatalf("table was not parsed: %#v", document.Blocks)
	}
	table := document.Blocks[0].Table
	if table.HeaderRows != 1 || len(table.Rows) != 2 || table.Rows[0][0].Text != "A" || table.Rows[1][1].Text != "2" {
		t.Fatalf("table cells = %#v", table)
	}
	if len(table.Rows[0][1].Spans) == 0 || !table.Rows[0][1].Spans[0].Bold {
		t.Fatalf("header inline style lost: %#v", table.Rows[0][1])
	}
	markdown := ToMarkdown(document)
	if !strings.Contains(markdown, "| A |") || !strings.Contains(markdown, "| --- |") || !strings.Contains(markdown, "| 1 |") {
		t.Fatalf("table markdown = %q", markdown)
	}
	if !strings.Contains(ToHTML(document), "<table>") || !strings.Contains(ToHTML(document), "<th>") {
		t.Fatalf("table html = %s", ToHTML(document))
	}
	if ToPlainText(document) != "A\tB\n1\t2" && !strings.Contains(ToPlainText(document), "A") {
		t.Fatalf("table plain text = %q", ToPlainText(document))
	}
}

func TestParseHTMLKeepsRemoteImages(t *testing.T) {
	const url = "https://www.woxlauncher.com/images/hero-glass-dark.png"
	document := ParseHTML(`<article><p>intro</p><img alt="" src="` + url + `"><p>after</p></article>`)
	image := noteTestImageBlock(document)
	if image == nil || image.URL != url {
		t.Fatalf("html remote image = %#v", document.Blocks)
	}
}

func TestParseHTMLAndTSVBuildTables(t *testing.T) {
	htmlDocument := ParseHTML(`<article><table><tr><th>Name</th><th>Age</th></tr><tr><td>Ada</td><td>36</td></tr></table></article>`)
	if len(htmlDocument.Blocks) != 1 || htmlDocument.Blocks[0].Type != BlockTable || htmlDocument.Blocks[0].Table.Rows[0][0].Text != "Name" {
		t.Fatalf("html table = %#v", htmlDocument.Blocks)
	}
	tsv := ParseClipboard("Name\tAge\nAda\t36")
	if len(tsv.Blocks) != 1 || tsv.Blocks[0].Type != BlockTable || tsv.Blocks[0].Table.Rows[1][0].Text != "Ada" {
		t.Fatalf("tsv table = %#v", tsv.Blocks)
	}
}

func TestNormalizeDocumentUpgradesPipeTableParagraphs(t *testing.T) {
	document := NormalizeDocument(Document{Blocks: []Block{{
		Type: BlockParagraph, Text: "| A | B |\n| --- | --- |\n| 1 | 2 |",
	}}})
	if len(document.Blocks) != 1 || document.Blocks[0].Type != BlockTable || document.Blocks[0].Table == nil {
		t.Fatalf("legacy pipe table was not upgraded: %#v", document.Blocks)
	}
	if !strings.Contains(document.Blocks[0].Text, "| A |") {
		t.Fatalf("table fallback text missing: %q", document.Blocks[0].Text)
	}
}

func TestToMarkdownRoundTripsTableAfterParagraph(t *testing.T) {
	document := Document{Blocks: []Block{
		{Type: BlockParagraph, Text: "intro"},
		{Type: BlockTable, Table: &Table{HeaderRows: 1, Rows: [][]TableCell{
			{{Text: "A"}, {Text: "B"}},
			{{Text: "1"}, {Text: "2"}},
		}}},
	}}
	markdown := ToMarkdown(document)
	if !strings.Contains(markdown, "intro\n\n|") {
		t.Fatalf("table markdown must leave a blank line after the paragraph: %q", markdown)
	}
	parsed := ParseMarkdown(markdown)
	if len(parsed.Blocks) != 2 || parsed.Blocks[0].Text != "intro" || parsed.Blocks[1].Type != BlockTable || parsed.Blocks[1].Table == nil {
		t.Fatalf("round-tripped table = %#v from %q", parsed.Blocks, markdown)
	}
	if parsed.Blocks[1].Table.Rows[0][0].Text != "A" || parsed.Blocks[1].Table.Rows[1][1].Text != "2" {
		t.Fatalf("round-tripped cells = %#v", parsed.Blocks[1].Table)
	}
}

func TestNormalizeDocumentExtractsTableGluedToParagraph(t *testing.T) {
	document := NormalizeDocument(Document{Blocks: []Block{{
		Type: BlockParagraph, Text: "intro\n| A | B |\n| --- | --- |\n| 1 | 2 |\nafter",
	}}})
	if len(document.Blocks) != 3 || document.Blocks[0].Text != "intro" || document.Blocks[1].Type != BlockTable || document.Blocks[2].Text != "after" {
		t.Fatalf("glued table = %#v", document.Blocks)
	}
	if document.Blocks[1].Table == nil || document.Blocks[1].Table.Rows[1][1].Text != "2" {
		t.Fatalf("extracted cells = %#v", document.Blocks[1].Table)
	}
}

func TestDocumentIsEmptyKeepsTables(t *testing.T) {
	if DocumentIsEmpty(Document{Blocks: []Block{{Type: BlockTable, Table: &Table{Rows: [][]TableCell{{{Text: "A"}}}}}}}) {
		t.Fatal("tables should keep a note from being empty")
	}
}

func TestParseMarkdownKeepsRemoteImages(t *testing.T) {
	const url = "https://www.woxlauncher.com/images/hero-glass-dark.png"
	const markdown = "好在随着Wox v2功能越来越完善，也越来越稳定，我想可能是时候在本论坛再次向大家推荐一次Wox了。\n\n\n![](" + url + ")\n\n\n以下是Wox的特性："
	document := ParseMarkdown(markdown)
	image := noteTestImageBlock(document)
	if image == nil || image.URL != url || image.ID != "" {
		t.Fatalf("remote image = %#v", document.Blocks)
	}
	if got := ToMarkdown(document); !strings.Contains(got, "![]("+url+")") || !strings.Contains(got, "好在随着Wox v2") || !strings.Contains(got, "以下是Wox的特性：") {
		t.Fatalf("remote image markdown = %q", got)
	}
	if !strings.Contains(ToHTML(document), `src="`+url+`"`) {
		t.Fatalf("remote image html = %s", ToHTML(document))
	}
}

func TestNoteImageCodecsRoundTripRemoteDisplayScale(t *testing.T) {
	const url = "https://www.woxlauncher.com/images/hero-glass-dark.png"
	document := NormalizeDocument(Document{Blocks: []Block{{
		Type: BlockImage, Image: &Image{URL: url, Scale: 60},
	}}})
	markdown := ToMarkdown(document)
	if !strings.Contains(markdown, "![]("+url+"?scale=60)") {
		t.Fatalf("scaled remote markdown = %q", markdown)
	}
	parsed := ParseMarkdown(markdown)
	image := noteTestImageBlock(parsed)
	if image == nil || image.URL != url || image.Scale != 60 || image.ID != "" {
		t.Fatalf("parsed scaled remote image = %#v", parsed.Blocks)
	}
	html := ToHTML(document)
	if !strings.Contains(html, `src="`+url+`"`) || !strings.Contains(html, `data-notes-image-scale="60"`) {
		t.Fatalf("scaled remote html = %s", html)
	}
}

func TestParseMarkdownPromotesSoftBreakRemoteImage(t *testing.T) {
	const url = "https://www.woxlauncher.com/images/hero-glass-dark.png"
	document := ParseMarkdown("intro\n![](" + url + ")\nafter")
	image := noteTestImageBlock(document)
	if image == nil || image.URL != url {
		t.Fatalf("promoted remote image = %#v", document.Blocks)
	}
	if document.Blocks[0].Text != "intro" {
		t.Fatalf("intro = %#v", document.Blocks[0])
	}
	if last := document.Blocks[len(document.Blocks)-1]; last.Text != "after" {
		t.Fatalf("after = %#v markdown=%q", last, ToMarkdown(document))
	}
}

func TestNoteImageCodecsRoundTripAttachmentRefs(t *testing.T) {
	document := NormalizeDocument(Document{Blocks: []Block{{
		Type: BlockImage, Image: &Image{ID: "abc.png", FileName: "capture.png"},
	}}})
	markdown := ToMarkdown(document)
	if !strings.Contains(markdown, "![capture.png](notes-image:abc.png)") {
		t.Fatalf("image markdown = %q", markdown)
	}
	parsed := ParseMarkdown(markdown)
	image := noteTestImageBlock(parsed)
	if image == nil || image.ID != "abc.png" {
		t.Fatalf("parsed image = %#v", parsed.Blocks)
	}
	html := ToHTML(document)
	if !strings.Contains(html, `data-notes-image="abc.png"`) || !strings.Contains(html, `alt="capture.png"`) {
		t.Fatalf("image html = %s", html)
	}
	if ToPlainText(document) != "capture.png" {
		t.Fatalf("image plain text = %q", ToPlainText(document))
	}
}

func TestNoteImageCodecsRoundTripDisplayScale(t *testing.T) {
	document := NormalizeDocument(Document{Blocks: []Block{{
		Type: BlockImage, Image: &Image{ID: "abc.png", FileName: "capture.png", Scale: 60},
	}}})
	markdown := ToMarkdown(document)
	if !strings.Contains(markdown, "![capture.png](notes-image:abc.png?scale=60)") {
		t.Fatalf("scaled image markdown = %q", markdown)
	}
	parsed := ParseMarkdown(markdown)
	if image := noteTestImageBlock(parsed); image == nil || image.Scale != 60 {
		t.Fatalf("parsed scaled image = %#v", parsed.Blocks)
	}
	html := ToHTML(document)
	if !strings.Contains(html, `data-notes-image-scale="60"`) {
		t.Fatalf("scaled image html = %s", html)
	}
}

func TestNoteImageCodecsRoundTripIntrinsicSize(t *testing.T) {
	document := NormalizeDocument(Document{Blocks: []Block{{
		Type: BlockImage, Image: &Image{ID: "abc.png", FileName: "capture.png", Width: 1920, Height: 1080, Scale: 60},
	}}})
	markdown := ToMarkdown(document)
	if !strings.Contains(markdown, "![capture.png](notes-image:abc.png?scale=60&width=1920&height=1080)") {
		t.Fatalf("sized image markdown = %q", markdown)
	}
	parsed := ParseMarkdown(markdown)
	if image := noteTestImageBlock(parsed); image == nil || image.Width != 1920 || image.Height != 1080 || image.Scale != 60 {
		t.Fatalf("parsed sized image = %#v", parsed.Blocks)
	}
	html := ToHTML(document)
	if !strings.Contains(html, `data-notes-image-width="1920"`) || !strings.Contains(html, `data-notes-image-height="1080"`) {
		t.Fatalf("sized image html = %s", html)
	}
}

func TestNoteCodecsPreserveNestedTaskLevels(t *testing.T) {
	document := Document{Blocks: []Block{
		{Type: BlockTask, Text: "parent"},
		{Type: BlockTask, Text: "child", Indent: 1},
		{Type: BlockTask, Text: "grandchild", Checked: true, Indent: 2},
	}}
	markdown := ToMarkdown(document)
	if markdown != "- [ ] parent\n    - [ ] child\n        - [x] grandchild" {
		t.Fatalf("nested task markdown = %q", markdown)
	}
	parsed := ParseMarkdown(markdown)
	if len(parsed.Blocks) != 3 || parsed.Blocks[0].Indent != 0 || parsed.Blocks[1].Indent != 1 || parsed.Blocks[2].Indent != 2 || !parsed.Blocks[2].Checked {
		t.Fatalf("nested task parse = %#v", parsed.Blocks)
	}
	if plain := ToPlainText(document); plain != "☐ parent\n    ☐ child\n        ☑ grandchild" {
		t.Fatalf("nested task plain text = %q", plain)
	}
}

func TestEnsureNoteImageEditGapsAddsCaretParagraphs(t *testing.T) {
	document := EnsureNoteImageEditGaps(Document{Blocks: []Block{
		{ID: "img", Type: BlockImage, Image: &Image{ID: "shot.png"}},
	}})
	if len(document.Blocks) != 3 || document.Blocks[0].Type != BlockParagraph || document.Blocks[1].Type != BlockImage || document.Blocks[2].Type != BlockParagraph {
		t.Fatalf("image gaps = %#v", document.Blocks)
	}
	again := EnsureNoteImageEditGaps(document)
	if len(again.Blocks) != 3 {
		t.Fatalf("image gaps should be idempotent: %#v", again.Blocks)
	}
}

func TestImageUnmarshalJSONAcceptsIntegralFloatsAndRejectsUnknownFields(t *testing.T) {
	var img Image
	if err := json.Unmarshal([]byte(`{"id":"a.png","fileName":"clipboard.png","width":2222.0,"height":1823.0,"scale":80.0}`), &img); err != nil {
		t.Fatalf("unmarshal float image dimensions failed: %v", err)
	}
	if img.ID != "a.png" || img.FileName != "clipboard.png" || img.Width != 2222 || img.Height != 1823 || img.Scale != 80 {
		t.Fatalf("unexpected decoded image: %+v", img)
	}

	var intImg Image
	if err := json.Unmarshal([]byte(`{"id":"b.png","width":640,"height":480}`), &intImg); err != nil {
		t.Fatalf("unmarshal integer image dimensions failed: %v", err)
	}
	if intImg.Width != 640 || intImg.Height != 480 {
		t.Fatalf("unexpected integer decoded image: %+v", intImg)
	}

	var badImg Image
	if err := json.Unmarshal([]byte(`{"id":"a.png","bogus":1}`), &badImg); err == nil {
		t.Fatal("expected unknown field in image to be rejected")
	}

	var doc Document
	if err := json.Unmarshal([]byte(`{"version":1,"blocks":[{"id":"1","type":"paragraph","text":"Wox Note"},{"id":"2","type":"image","image":{"id":"cba1003b-5431-4d11-b40b-3f0d17780a0e.png","fileName":"clipboard.png","width":2222.0,"height":1823.0}}]}`), &doc); err != nil {
		t.Fatalf("unmarshal real note document failed: %v", err)
	}
	got := noteTestImageBlock(doc)
	if got == nil || got.Width != 2222 || got.Height != 1823 {
		t.Fatalf("decoded document image = %+v", got)
	}
}

func noteTestImageBlock(document Document) *Image {
	for _, block := range document.Blocks {
		if block.Type == BlockImage && block.Image != nil {
			return block.Image
		}
	}
	return nil
}

func TestFileBlockRoundTripAndImportLimit(t *testing.T) {
	doc := NormalizeDocument(Document{
		Version: 1,
		Blocks: []Block{
			{ID: "f1", Type: BlockFile, File: &File{ID: "abc.pdf", FileName: "spec.pdf", Size: 2048}},
		},
	})
	if len(doc.Blocks) != 3 || doc.Blocks[0].Type != BlockParagraph || doc.Blocks[1].Type != BlockFile || doc.Blocks[2].Type != BlockParagraph {
		t.Fatalf("expected edit gaps around BlockFile, got %+v", doc.Blocks)
	}
	md := ToMarkdown(doc)
	if !strings.Contains(md, "[spec.pdf](notes-file:abc.pdf?size=2048)") {
		t.Fatalf("unexpected markdown for BlockFile: %q", md)
	}
	fromMD := ParseMarkdown(md)
	if len(fromMD.Blocks) < 2 || fromMD.Blocks[1].Type != BlockFile || fromMD.Blocks[1].File == nil || fromMD.Blocks[1].File.ID != "abc.pdf" || fromMD.Blocks[1].File.Size != 2048 {
		t.Fatalf("markdown round-trip failed: %+v", fromMD.Blocks)
	}
	htmlOut := ToHTML(doc)
	if !strings.Contains(htmlOut, `data-notes-file="abc.pdf"`) || !strings.Contains(htmlOut, `data-notes-file-size="2048"`) {
		t.Fatalf("unexpected HTML for BlockFile: %q", htmlOut)
	}
	fromHTML := ParseHTML(htmlOut)
	var found *File
	for _, b := range fromHTML.Blocks {
		if b.Type == BlockFile && b.File != nil {
			found = b.File
		}
	}
	if found == nil || found.ID != "abc.pdf" || found.FileName != "spec.pdf" || found.Size != 2048 {
		t.Fatalf("HTML round-trip failed: %+v", fromHTML.Blocks)
	}

	// ImportAttachmentFile copies <= 10 MiB and rejects > 10 MiB.
	dir := t.TempDir()
	okSrc := filepath.Join(t.TempDir(), "report.pdf")
	if err := os.WriteFile(okSrc, []byte("pdf-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	imported, err := ImportAttachmentFile(dir, okSrc)
	if err != nil || imported.FileName != "report.pdf" || imported.Size != 9 || !strings.HasSuffix(imported.ID, ".pdf") {
		t.Fatalf("ImportAttachmentFile failed: %+v err=%v", imported, err)
	}
	bigSrc := filepath.Join(t.TempDir(), "huge.bin")
	f, err := os.Create(bigSrc)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxImportedFileBytes + 1); err != nil {
		f.Close()
		t.Fatal(err)
	}
	_ = f.Close()
	if _, err := ImportAttachmentFile(dir, bigSrc); err == nil {
		t.Fatal("expected ImportAttachmentFile to reject > 10 MiB file")
	}
}

// A backslash escapes the punctuation after it, so the note holds the character itself and
// saving it does not add another backslash.
func TestMarkdownRoundTripKeepsEscapedPunctuation(t *testing.T) {
	for _, tt := range []struct{ raw, want string }{
		{raw: `a \# b`, want: `a # b`},
		{raw: `C:\Users\fran`, want: `C:\Users\fran`},
		{raw: `\# heading`, want: `# heading`},
		{raw: `1\. not a list`, want: `1. not a list`},
		{raw: `\# ñ`, want: `# ñ`},
	} {
		document := ParseMarkdown(tt.raw)
		if len(document.Blocks) != 1 || document.Blocks[0].Text != tt.want {
			t.Fatalf("ParseMarkdown(%q) = %#v, want text %q", tt.raw, document.Blocks, tt.want)
		}
		markdown := ToMarkdown(document)
		if reparsed := ParseMarkdown(markdown); len(reparsed.Blocks) != 1 || reparsed.Blocks[0].Text != tt.want {
			t.Fatalf("%q -> %q -> %#v, want text %q", tt.raw, markdown, reparsed.Blocks, tt.want)
		}
	}
}

// A paragraph whose text starts with a block marker stays that paragraph when it is written
// back, instead of turning into a heading, quote, list or code fence.
func TestMarkdownParagraphKeepsBlockMarkerText(t *testing.T) {
	for _, text := range []string{"# not a heading", "- not a list", "> not a quote", "1. not a list", "``` not code", "* x", "# ñ"} {
		document := Document{Blocks: []Block{{Type: BlockParagraph, Text: text}}}
		markdown := ToMarkdown(document)
		reparsed := ParseMarkdown(markdown)
		if len(reparsed.Blocks) != 1 || reparsed.Blocks[0].Type != BlockParagraph || reparsed.Blocks[0].Text != text {
			t.Fatalf("%q -> %q -> %#v", text, markdown, reparsed.Blocks)
		}
	}
}

// Inline code preserves literal backslashes and delimiters across repeated saves.
func TestMarkdownLiteralCodeRoundTrip(t *testing.T) {
	for _, tt := range []struct{ source, want string }{
		{"`a\\.b`", "a\\.b"},
		{"`\\\\server\\share`", "\\\\server\\share"},
		{"`` a`b` ``", "a`b`"},
		{"`  padded  `", " padded "},
		{"`a``b`", "a``b"},
	} {
		d := ParseMarkdown(tt.source)
		for i := 0; i < 3; i++ {
			if len(d.Blocks) != 1 || d.Blocks[0].Text != tt.want || len(d.Blocks[0].Spans) != 1 || !d.Blocks[0].Spans[0].Code {
				t.Errorf("%q after %d saves: %#v", tt.source, i, d.Blocks)
				break
			}
			d = ParseMarkdown(ToMarkdown(d))
		}
	}
}

// Literal punctuation must not turn into emphasis, code, links or images on save.
func TestMarkdownLiteralInlineRoundTrip(t *testing.T) {
	for _, source := range []string{`\*literal\*`, `\_中文\_`, `\~\~strike\~\~`, `\[x\](url)`, `\!\[x\](url)`, "\\`code\\`"} {
		d := ParseMarkdown(source)
		want := strings.ReplaceAll(source, `\`, "")
		for i := 0; i < 3; i++ {
			if len(d.Blocks) != 1 || d.Blocks[0].Type != BlockParagraph || d.Blocks[0].Text != want || len(d.Blocks[0].Spans) != 0 {
				t.Errorf("%q after %d saves: %#v", source, i, d.Blocks)
				break
			}
			d = ParseMarkdown(ToMarkdown(d))
		}
	}
}

// Both directions must account for escapes inside the text, not just a leading marker.
func TestMarkdownEscapedCaretOffsets(t *testing.T) {
	for _, tt := range []struct {
		text, source string
		offsets      []int
	}{
		{"1. abc", `1\. abc`, []int{0, 1, 3, 4, 5, 6, 7}},
		{"12) 中", `12\) 中`, []int{0, 1, 2, 4, 5, 6}},
		{"# 中", `\# 中`, []int{1, 2, 3, 4}},
		{"*中*", `\*中\*`, []int{0, 2, 3, 5}},
	} {
		b := Block{Type: BlockParagraph, Text: tt.text}
		m := MapMarkdown(Document{Blocks: []Block{b}})
		if m.Markdown != tt.source {
			t.Errorf("source %q want %q", m.Markdown, tt.source)
			continue
		}
		start := m.Blocks[0].TextStart
		for i, want := range tt.offsets {
			if got := start + MarkdownSourceOffset(b, i); got != want {
				t.Errorf("%q text %d => %d want %d", tt.text, i, got, want)
			}
			if got := MarkdownTextOffset(b, want-start); got != i {
				t.Errorf("%q source %d => %d want %d", tt.text, want, got, i)
			}
		}
	}
}

// The writer emits <u>…</u> for an underline span, so reading it back has to restore the span
// instead of dropping the tag and the formatting with it.
func TestMarkdownRoundTripKeepsUnderline(t *testing.T) {
	for _, spans := range [][]Span{
		{{Start: 0, End: 10, Underline: true}},
		{{Start: 0, End: 10, Underline: true, Bold: true}},
	} {
		document := Document{Blocks: []Block{{Type: BlockParagraph, Text: "underlined", Spans: spans}}}
		markdown := ToMarkdown(document)
		reparsed := ParseMarkdown(markdown)
		if len(reparsed.Blocks) != 1 || reparsed.Blocks[0].Text != "underlined" {
			t.Fatalf("%v -> %q -> %#v", spans, markdown, reparsed.Blocks)
		}
		if got := reparsed.Blocks[0].Spans; len(got) != 1 || !got[0].Underline || got[0].Start != 0 || got[0].End != 10 || got[0].Bold != spans[0].Bold {
			t.Fatalf("%v -> %q -> spans %#v", spans, markdown, got)
		}
	}
}

func TestMultiLineBlockQuoteNormalizeStableIDsAndIdempotent(t *testing.T) {
	input := Document{
		Version: Version,
		Blocks: []Block{
			{
				ID:   "q1",
				Type: BlockQuote,
				Text: "first bold\n\nsecond line",
				Spans: []Span{
					{Start: 6, End: 18, Bold: true},
				},
			},
			{
				ID:   "q1:line:1",
				Type: BlockParagraph,
				Text: "existing colliding id",
			},
		},
	}
	once := NormalizeDocument(input)
	if len(once.Blocks) != 4 {
		t.Fatalf("blocks = %d, want 4: %#v", len(once.Blocks), once.Blocks)
	}
	if once.Blocks[0].ID != "q1" || once.Blocks[0].Text != "first bold" || once.Blocks[0].Type != BlockQuote {
		t.Fatalf("line 0 = %#v", once.Blocks[0])
	}
	if once.Blocks[1].ID == "q1:line:1" || once.Blocks[1].Text != "" || once.Blocks[1].Type != BlockQuote {
		t.Fatalf("empty quote line = %#v", once.Blocks[1])
	}
	if once.Blocks[2].ID != "q1:line:2" || once.Blocks[2].Text != "second line" || once.Blocks[2].Type != BlockQuote {
		t.Fatalf("line 2 = %#v", once.Blocks[2])
	}
	if len(once.Blocks[0].Spans) != 1 || once.Blocks[0].Spans[0].Start != 6 || once.Blocks[0].Spans[0].End != 10 || !once.Blocks[0].Spans[0].Bold {
		t.Fatalf("line 0 spans = %#v", once.Blocks[0].Spans)
	}
	if len(once.Blocks[1].Spans) != 0 {
		t.Fatalf("empty line spans = %#v", once.Blocks[1].Spans)
	}
	if len(once.Blocks[2].Spans) != 1 || once.Blocks[2].Spans[0].Start != 0 || once.Blocks[2].Spans[0].End != 6 || !once.Blocks[2].Spans[0].Bold {
		t.Fatalf("line 2 spans = %#v", once.Blocks[2].Spans)
	}

	twice := NormalizeDocument(once)
	if len(twice.Blocks) != len(once.Blocks) {
		t.Fatalf("second normalize changed block count: %d -> %d", len(once.Blocks), len(twice.Blocks))
	}
	for i := range once.Blocks {
		if twice.Blocks[i].ID != once.Blocks[i].ID || twice.Blocks[i].Text != once.Blocks[i].Text || twice.Blocks[i].Type != once.Blocks[i].Type {
			t.Fatalf("block %d changed on second normalize: %#v -> %#v", i, once.Blocks[i], twice.Blocks[i])
		}
	}
}

func TestBlockQuoteExportTightVsSeparateAndNestedLists(t *testing.T) {
	multi := ParseMarkdown("> first\n> second\n>\n> third")
	if got := ToMarkdown(multi); got != "> first\n> second\n> \n> third" {
		t.Fatalf("multi-line quote export = %q", got)
	}

	separate := ParseMarkdown("> q1\n\n> q2")
	if got := ToMarkdown(separate); got != "> q1\n\n> q2" {
		t.Fatalf("separate quotes export = %q", got)
	}

	withLists := ParseMarkdown("> - item\n> 1. **one**\n> 2. two\n> - [x] done")
	for i, b := range withLists.Blocks {
		if b.Type != BlockQuote {
			t.Fatalf("block %d type = %s, want quote", i, b.Type)
		}
	}
	if withLists.Blocks[0].Text != "- item" {
		t.Fatalf("bullet inside quote = %q", withLists.Blocks[0].Text)
	}
	if withLists.Blocks[1].Text != "1. one" || len(withLists.Blocks[1].Spans) != 1 || withLists.Blocks[1].Spans[0].Start != 3 || withLists.Blocks[1].Spans[0].End != 6 || !withLists.Blocks[1].Spans[0].Bold {
		t.Fatalf("ordered inside quote = %#v", withLists.Blocks[1])
	}
	if withLists.Blocks[2].Text != "2. two" {
		t.Fatalf("ordered 2 inside quote = %q", withLists.Blocks[2].Text)
	}
	if withLists.Blocks[3].Text != "- [x] done" {
		t.Fatalf("task inside quote = %q", withLists.Blocks[3].Text)
	}

	nested := ParseMarkdown("> outer\n>> inner")
	if len(nested.Blocks) != 2 {
		t.Fatalf("nested quote blocks = %d, want 2: %#v", len(nested.Blocks), nested.Blocks)
	}
	for i, b := range nested.Blocks {
		if b.Type != BlockQuote {
			t.Fatalf("nested block %d type = %s, want quote", i, b.Type)
		}
	}
	if nested.Blocks[0].Text != "outer" || nested.Blocks[1].Text != "inner" {
		t.Fatalf("nested quote texts = %q, %q", nested.Blocks[0].Text, nested.Blocks[1].Text)
	}
	if got := ToMarkdown(nested); got != "> outer\n> inner" {
		t.Fatalf("nested quote export = %q", got)
	}
}

func TestBlockQuoteMultiLineCaretOffsetsRoundTrip(t *testing.T) {
	block := Block{
		ID:   "q",
		Type: BlockQuote,
		Text: "hi **x**\nend",
		Spans: []Span{
			{Start: 0, End: 2, Bold: true},
			{Start: 9, End: 12, Link: "https://example.com"},
		},
	}
	// Expected markdown after leading "> ": "**hi** \\*\\*x\\*\\*\n> [end](https://example.com)"
	wantAfterPrefix := "**hi** \\*\\*x\\*\\*\n> [end](https://example.com)"
	gotAfterPrefix := prefixMarkdownQuoteLines(markdownInline(block.Text, block.Spans, nil), block.Text, nil)
	if gotAfterPrefix != wantAfterPrefix {
		t.Fatalf("got %q, want %q", gotAfterPrefix, wantAfterPrefix)
	}
	textLen := len([]rune(block.Text))
	for i := 0; i <= textLen; i++ {
		src := MarkdownSourceOffset(block, i)
		back := MarkdownTextOffset(block, src)
		if back != i {
			t.Errorf("textOffset %d -> source %d -> text %d (want %d)", i, src, back, i)
		}
	}
	// Check snapping inside the inserted "> " after '\n'.
	nlSrc := MarkdownSourceOffset(block, 8) // '\n'
	nextBodyText := 9                       // 'e'
	for mid := nlSrc + 1; mid <= nlSrc+2; mid++ {
		if got := MarkdownTextOffset(block, mid); got != nextBodyText {
			t.Errorf("mid-prefix source offset %d snapped to %d, want %d", mid, got, nextBodyText)
		}
	}
	// Verify BlockCode and BlockParagraph are unaffected by quote prefixing.
	code := Block{Type: BlockCode, Text: "a\nb"}
	if MarkdownSourceOffset(code, 2) != 2 || MarkdownTextOffset(code, 2) != 2 {
		t.Fatalf("BlockCode caret offsets should stay 1:1")
	}
	para := Block{Type: BlockParagraph, Text: "a\nb"}
	if MarkdownSourceOffset(para, 2) != 2 || MarkdownTextOffset(para, 2) != 2 {
		t.Fatalf("BlockParagraph caret offsets should stay 1:1")
	}
}

func TestBlockCustomParseExportCountAndEditGaps(t *testing.T) {
	src := "```wox-block:callout-0\n[!tip] hi\n```"

	// Default ParseMarkdown must treat wox-block fences as ordinary code blocks.
	plain := ParseMarkdown(src)
	if len(plain.Blocks) != 1 || plain.Blocks[0].Type != BlockCode {
		t.Fatalf("default ParseMarkdown = %#v, want single BlockCode", plain.Blocks)
	}

	// Enabled option parses BlockCustom with edit gaps before and after.
	doc := ParseMarkdownWithOptions(src, ParseOptions{EnableCustomBlocks: true})
	if len(doc.Blocks) != 3 || doc.Blocks[0].Type != BlockParagraph || doc.Blocks[1].Type != BlockCustom || doc.Blocks[2].Type != BlockParagraph {
		t.Fatalf("custom block doc = %#v, want paragraph + custom + paragraph", doc.Blocks)
	}
	if doc.Blocks[1].Custom == nil || doc.Blocks[1].Custom.Key != "callout-0" || doc.Blocks[1].Custom.FallbackText != "[!tip] hi" {
		t.Fatalf("custom block payload = %#v", doc.Blocks[1].Custom)
	}

	// Character count includes non-whitespace fallback text.
	if got := DocumentCharacterCount(doc); got != 8 {
		t.Fatalf("DocumentCharacterCount = %d, want 8", got)
	}
	// Plain text export includes fallback text.
	if got := ToPlainText(doc); !strings.Contains(got, "[!tip] hi") {
		t.Fatalf("ToPlainText = %q, want fallback text", got)
	}
	// Markdown round-trip preserves key and fallback text (including nested backticks).
	nested := Document{Blocks: []Block{{ID: "c1", Type: BlockCustom, Custom: &CustomBlock{Key: "code-card", FallbackText: "```go\nfmt.Println()\n```"}}}}
	md := ToMarkdown(nested)
	if !strings.Contains(md, "````wox-block:code-card") {
		t.Fatalf("ToMarkdown did not widen fence: %q", md)
	}
	reparsed := ParseMarkdownWithOptions(md, ParseOptions{EnableCustomBlocks: true})
	if len(reparsed.Blocks) != 3 || reparsed.Blocks[1].Custom == nil || reparsed.Blocks[1].Custom.FallbackText != "```go\nfmt.Println()\n```" {
		t.Fatalf("round-trip custom block = %#v", reparsed.Blocks)
	}
	// Invalid custom block without key is dropped by NormalizeDocument.
	dropped := NormalizeDocument(Document{Blocks: []Block{{ID: "bad", Type: BlockCustom, Custom: &CustomBlock{Key: "bad key"}}}})
	if len(dropped.Blocks) != 1 || dropped.Blocks[0].Type != BlockParagraph {
		t.Fatalf("invalid custom block should be dropped: %#v", dropped.Blocks)
	}
}

// Splitting a paragraph around an image must retain styles and restart text offsets.
func TestMarkdownUnderlineAroundImage(t *testing.T) {
	for _, source := range []string{
		"<u>左</u>![pic](https://example.com/i.png)<u>右</u>尾",
		"<u>左![pic](https://example.com/i.png)右</u>尾",
	} {
		doc := ParseMarkdown(source)
		for pass := 0; pass < 2; pass++ {
			var blocks []Block
			for _, block := range doc.Blocks {
				if !noteBlankParagraph(block) {
					blocks = append(blocks, block)
				}
			}
			if len(blocks) != 3 || blocks[1].Type != BlockImage || blocks[0].Text != "左" || blocks[2].Text != "右尾" {
				t.Fatalf("%q: unexpected blocks %#v", source, blocks)
			}
			for _, i := range []int{0, 2} {
				if spans := blocks[i].Spans; len(spans) != 1 || spans[0] != (Span{Start: 0, End: 1, Underline: true}) {
					t.Errorf("%q pass %d block %d: spans %+v", source, pass, i, spans)
				}
			}
			doc = ParseMarkdown(ToMarkdown(doc))
		}
	}
}

// Closing the inner tag must not end the outer underline or extend it past its close.
func TestMarkdownNestedUnderline(t *testing.T) {
	for _, source := range []string{"<u>甲<u>乙</u>丙</u>丁", "<u>甲<u>**乙**</u>丙</u>丁"} {
		doc := ParseMarkdown(source)
		for pass := 0; pass < 2; pass++ {
			if len(doc.Blocks) != 1 || doc.Blocks[0].Text != "甲乙丙丁" {
				t.Fatalf("%q: unexpected blocks %#v", source, doc.Blocks)
			}
			for i := 0; i < 4; i++ {
				style := styleAt(i, doc.Blocks[0].Spans)
				if style.underline != (i < 3) || style.bold != (i == 1 && strings.Contains(source, "**")) {
					t.Errorf("%q pass %d rune %d: style %+v", source, pass, i, style)
				}
			}
			doc = ParseMarkdown(ToMarkdown(doc))
		}
	}
}

// A destination that holds parentheses has to come back as a link. The writer escaped only the
// closing one, which left the destination unbalanced and turned the whole line into plain text.
func TestMarkdownRoundTripKeepsLinkWithParentheses(t *testing.T) {
	for _, link := range []string{"https://example.test/a(b)", "https://example.test/a)b", "https://example.test/a(b)c(d)"} {
		document := Document{Blocks: []Block{{Type: BlockParagraph, Text: "label", Spans: []Span{{Start: 0, End: 5, Link: link}}}}}
		markdown := ToMarkdown(document)
		reparsed := ParseMarkdown(markdown)
		if len(reparsed.Blocks) != 1 || reparsed.Blocks[0].Text != "label" {
			t.Fatalf("%q -> %q -> %#v", link, markdown, reparsed.Blocks)
		}
		if got := reparsed.Blocks[0].Spans; len(got) != 1 || got[0].Link != link {
			t.Fatalf("%q -> %q -> spans %#v", link, markdown, got)
		}
	}
}

// Each save must escape the original destination exactly once.
func TestMarkdownLinkDestinationRepeatedSaves(t *testing.T) {
	for _, link := range []string{"docs\\a(b).md", "docs\\_draft.md", "docs\\(x).md", "https://example.test/a(b)>z", "https://example.test/a(b)\\z", "https://example.test/a%28b%29"} {
		doc := Document{Blocks: []Block{{Type: BlockParagraph, Text: "标签", Spans: []Span{{Start: 0, End: 2, Link: link, Bold: true}}}}}
		for pass := 1; pass <= 3; pass++ {
			md := ToMarkdown(doc)
			doc = ParseMarkdown(md)
			if len(doc.Blocks) != 1 || doc.Blocks[0].Text != "标签" {
				t.Errorf("%q pass %d: %q lost label", link, pass, md)
				break
			}
			if spans := doc.Blocks[0].Spans; len(spans) != 1 || spans[0].Link != link || !spans[0].Bold {
				t.Errorf("%q pass %d: %q yielded %+v", link, pass, md, spans)
				break
			}
		}
	}
}

// Parentheses in a picture URL must survive Markdown parsing with its display metadata.
func TestMarkdownImageDestinationRepeatedSaves(t *testing.T) {
	for _, want := range []Image{
		{URL: "https://example.test/a(b).png", FileName: "pic"},
		{URL: "https://example.test/a)b.png", FileName: "pic"},
		{URL: "https://example.test/a(b(c)).png?v=1", FileName: "pic", Width: 120, Height: 90, Scale: 60},
		{URL: "https://example.test/a.png?z=2&crop=(1,2)#frame(3)", FileName: "pic", Width: 120, Height: 90, Scale: 60},
		{ID: "local(1).png", FileName: "pic", Scale: 60},
	} {
		doc := Document{Blocks: []Block{{Type: BlockImage, Image: &want}}}
		for pass := 1; pass <= 3; pass++ {
			md := ToMarkdown(doc)
			doc = ParseMarkdown(md)
			if got := noteTestImageBlock(doc); got == nil || *got != want {
				t.Errorf("want %+v, pass %d: %q yielded %+v", want, pass, md, got)
				break
			}
		}
	}
}
