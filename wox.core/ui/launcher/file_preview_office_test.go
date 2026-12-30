package launcher

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
)

func writeTestOOXML(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	fullPath := filepath.Join(t.TempDir(), name)
	out, err := os.Create(fullPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(out)
	for entryName, content := range files {
		w, err := writer.Create(entryName)
		if err != nil {
			_ = writer.Close()
			_ = out.Close()
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			_ = writer.Close()
			_ = out.Close()
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		_ = out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return fullPath
}

func TestOfficePreviewXLSX(t *testing.T) {
	path := writeTestOOXML(t, "budget.xlsx", map[string]string{
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <workbookPr date1904="0"/>
  <sheets>
    <sheet name="Summary" sheetId="2" r:id="rId2"/>
    <sheet name="Details" sheetId="1" r:id="rId1"/>
  </sheets>
</workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Target="/xl/worksheets/sheet2.xml"/>
</Relationships>`,
		"xl/sharedStrings.xml": `<?xml version="1.0" encoding="UTF-8"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <si><t>Item | Name</t></si>
  <si><r><t>東京</t></r><rPh sb="0" eb="2"><t>トウキョウ</t></rPh><r><t> Office</t></r></si>
</sst>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <numFmts count="1">
    <numFmt numFmtId="164" formatCode="yyyy-mm-dd"/>
  </numFmts>
  <cellXfs count="3">
    <xf numFmtId="0"/>
    <xf numFmtId="14"/>
    <xf numFmtId="164"/>
  </cellXfs>
</styleSheet>`,
		"xl/worksheets/sheet2.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1">
      <c r="A1" t="s"><v>0</v></c>
      <c r="C1" t="inlineStr"><is><t>Flag</t></is></c>
      <c r="D1" t="inlineStr"><is><t>Date</t></is></c>
    </row>
    <row r="2">
      <c r="A2" t="s"><v>1</v></c>
      <c r="B2" t="str"><f>"A"+"B"</f><v>Line1
Line2</v></c>
      <c r="C2" t="b"><v>1</v></c>
      <c r="D2" s="2"><v>45658</v></c>
    </row>
  </sheetData>
</worksheet>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <sheetData>
    <row r="1"><c r="A1" t="inlineStr"><is><t>Second</t></is></c></row>
  </sheetData>
</worksheet>`,
	})

	file := resolveFilePreview(t.Context(), path, ".xlsx", false, func(string) string { return "{00020827-0000-0000-C000-000000000046}" })
	if file.Kind != filePreviewMarkdown {
		t.Fatalf("got kind %q, want %q", file.Kind, filePreviewMarkdown)
	}
	if file.NativeHandler != "{00020827-0000-0000-C000-000000000046}" {
		t.Fatalf("NativeHandler was not preserved: %q", file.NativeHandler)
	}
	if file.Limited {
		t.Fatalf("small workbook should not be marked limited")
	}
	summaryIdx := strings.Index(file.Text, "## Summary")
	detailsIdx := strings.Index(file.Text, "## Details")
	if summaryIdx < 0 || detailsIdx < 0 || summaryIdx > detailsIdx {
		t.Fatalf("unexpected sheet order:\n%s", file.Text)
	}
	for _, want := range []string{`Item \| Name`, "東京 Office", "Line1 Line2", "TRUE", "2025-01-01"} {
		if !strings.Contains(file.Text, want) {
			t.Fatalf("missing %q in:\n%s", want, file.Text)
		}
	}
	if strings.Contains(file.Text, "トウキョウ") {
		t.Fatalf("phonetic <rPh> text should be skipped:\n%s", file.Text)
	}
	if doc := woxcomponent.ParseMarkdown(file.Text); doc.Revision() == 0 {
		t.Fatal("generated XLSX Markdown failed to parse")
	}
}

func TestOfficePreviewXLSXDate1904AndLimits(t *testing.T) {
	var rows strings.Builder
	for r := 1; r <= maxOfficeSheetRows+2; r++ {
		fmt.Fprintf(&rows, `<row r="%d"><c r="A%d" t="inlineStr"><is><t>row-%d</t></is></c><c r="N%d" t="inlineStr"><is><t>overflow</t></is></c></row>`, r, r, r, r)
	}
	var sheetEntries strings.Builder
	var relEntries strings.Builder
	files := map[string]string{
		"xl/styles.xml": `<styleSheet><cellXfs><xf numFmtId="14"/></cellXfs></styleSheet>`,
	}
	for s := 1; s <= maxOfficeSheets+1; s++ {
		fmt.Fprintf(&sheetEntries, `<sheet name="S%d" sheetId="%d" r:id="rId%d"/>`, s, s, s)
		fmt.Fprintf(&relEntries, `<Relationship Id="rId%d" Target="worksheets/sheet%d.xml"/>`, s, s)
		if s == 1 {
			files[fmt.Sprintf("xl/worksheets/sheet%d.xml", s)] = fmt.Sprintf(`<worksheet><sheetData><row r="1"><c r="A1" s="0"><v>1</v></c></row>%s</sheetData></worksheet>`, rows.String())
		} else {
			files[fmt.Sprintf("xl/worksheets/sheet%d.xml", s)] = `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>ok</t></is></c></row></sheetData></worksheet>`
		}
	}
	files["xl/workbook.xml"] = fmt.Sprintf(`<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><workbookPr date1904="true"/><sheets>%s</sheets></workbook>`, sheetEntries.String())
	files["xl/_rels/workbook.xml.rels"] = fmt.Sprintf(`<Relationships>%s</Relationships>`, relEntries.String())

	path := writeTestOOXML(t, "large.xlsx", files)
	file := resolveFilePreview(t.Context(), path, ".xlsx", false, func(string) string { return "" })
	if file.Kind != filePreviewMarkdown || !file.Limited {
		t.Fatalf("expected limited markdown preview, got kind=%q limited=%t", file.Kind, file.Limited)
	}
	if !strings.Contains(file.Text, "1904-01-02") {
		t.Fatalf("expected 1904 epoch date in:\n%s", file.Text)
	}
	if strings.Contains(file.Text, "overflow") || strings.Contains(file.Text, "## S6") {
		t.Fatalf("exceeded sheet/column limits:\n%s", file.Text)
	}
}

func TestOfficePreviewDOCX(t *testing.T) {
	path := writeTestOOXML(t, "spec.docx", map[string]string{
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="Title"/></w:pPr><w:r><w:t>Project Spec</w:t></w:r></w:p>
    <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Overview</w:t></w:r></w:p>
    <w:p><w:r><w:t>Keep this</w:t></w:r><w:del><w:delText> deleted</w:delText></w:del><w:r><w:instrText> PAGE </w:instrText></w:r><w:r><w:t> text</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/></w:numPr></w:pPr><w:r><w:t>First item</w:t></w:r></w:p>
    <w:tbl>
      <w:tr>
        <w:tc><w:p><w:r><w:t>Key</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>Value</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:r><w:t>Mode</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>Fast</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
  </w:body>
</w:document>`,
	})

	file := resolveFilePreview(t.Context(), path, ".docx", false, func(string) string { return "handler-id" })
	if file.Kind != filePreviewMarkdown || file.Limited {
		t.Fatalf("got kind=%q limited=%t", file.Kind, file.Limited)
	}
	for _, want := range []string{"# Project Spec", "# Overview", "Keep this text", "- First item", "| Key | Value |", "| Mode | Fast |"} {
		if !strings.Contains(file.Text, want) {
			t.Fatalf("missing %q in:\n%s", want, file.Text)
		}
	}
	if strings.Contains(file.Text, "deleted") || strings.Contains(file.Text, "PAGE") {
		t.Fatalf("deleted or instruction text leaked:\n%s", file.Text)
	}
	if strings.Count(file.Text, "Mode") != 1 {
		t.Fatalf("table paragraph was duplicated:\n%s", file.Text)
	}
	if doc := woxcomponent.ParseMarkdown(file.Text); doc.Revision() == 0 {
		t.Fatal("generated DOCX Markdown failed to parse")
	}
}

func TestOfficePreviewDOCXBlockLimit(t *testing.T) {
	var body strings.Builder
	for i := 1; i <= maxOfficeDocBlocks+5; i++ {
		fmt.Fprintf(&body, `<w:p><w:r><w:t>Para %d</w:t></w:r></w:p>`, i)
	}
	path := writeTestOOXML(t, "long.docx", map[string]string{
		"word/document.xml": fmt.Sprintf(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>%s</w:body></w:document>`, body.String()),
	})
	file := resolveFilePreview(t.Context(), path, ".docx", false, func(string) string { return "" })
	if file.Kind != filePreviewMarkdown || !file.Limited {
		t.Fatalf("expected limited DOCX preview, got kind=%q limited=%t", file.Kind, file.Limited)
	}
	if strings.Contains(file.Text, fmt.Sprintf("Para %d", maxOfficeDocBlocks+1)) {
		t.Fatalf("exceeded block limit:\n%s", file.Text)
	}
}

func TestOfficePreviewPPTX(t *testing.T) {
	path := writeTestOOXML(t, "deck.pptx", map[string]string{
		"ppt/presentation.xml": `<?xml version="1.0" encoding="UTF-8"?>
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <p:sldIdLst>
    <p:sldId id="256" r:id="rId2"/>
    <p:sldId id="257" r:id="rId1"/>
  </p:sldIdLst>
</p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Target="slides/slide1.xml"/>
  <Relationship Id="rId2" Target="slides/slide2.xml"/>
</Relationships>`,
		"ppt/slides/slide2.xml": `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld><p:spTree>
    <p:sp>
      <p:nvSpPr><p:nvPr><p:ph type="ctrTitle"/></p:nvPr></p:nvSpPr>
      <p:txBody><a:p><a:r><a:t>Intro Slide</a:t></a:r></a:p></p:txBody>
    </p:sp>
    <p:sp>
      <p:txBody><a:p><a:pPr lvl="1"/><a:r><a:t>Bullet point</a:t></a:r></a:p></p:txBody>
    </p:sp>
    <p:graphicFrame><a:graphic><a:graphicData><a:tbl>
      <a:tr><a:tc><a:txBody><a:p><a:r><a:t>Col1</a:t></a:r></a:p></a:txBody></a:tc><a:tc><a:txBody><a:p><a:r><a:t>Col2</a:t></a:r></a:p></a:txBody></a:tc></a:tr>
      <a:tr><a:tc><a:txBody><a:p><a:r><a:t>A</a:t></a:r></a:p></a:txBody></a:tc><a:tc><a:txBody><a:p><a:r><a:t>B</a:t></a:r></a:p></a:txBody></a:tc></a:tr>
    </a:tbl></a:graphicData></a:graphic></p:graphicFrame>
  </p:spTree></p:cSld>
</p:sld>`,
		"ppt/slides/slide1.xml": `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld><p:spTree>
    <p:sp>
      <p:nvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr>
      <p:txBody><a:p><a:r><a:t>Closing</a:t></a:r></a:p></p:txBody>
    </p:sp>
  </p:spTree></p:cSld>
</p:sld>`,
	})

	file := resolveFilePreview(t.Context(), path, ".pptx", false, func(string) string { return "" })
	if file.Kind != filePreviewMarkdown || file.Limited {
		t.Fatalf("got kind=%q limited=%t", file.Kind, file.Limited)
	}
	first := strings.Index(file.Text, "## 1. Intro Slide")
	second := strings.Index(file.Text, "## 2. Closing")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("unexpected slide order:\n%s", file.Text)
	}
	for _, want := range []string{"- Bullet point", "| Col1 | Col2 |", "| A | B |", "---"} {
		if !strings.Contains(file.Text, want) {
			t.Fatalf("missing %q in:\n%s", want, file.Text)
		}
	}
}

func TestOfficePreviewPPTXFallbackOrderAndLimit(t *testing.T) {
	files := map[string]string{
		"ppt/slides/slide2.xml":  `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>Early</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`,
		"ppt/slides/slide10.xml": `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>Late</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`,
	}
	path := writeTestOOXML(t, "fallback.pptx", files)
	file := resolveFilePreview(t.Context(), path, ".pptx", false, func(string) string { return "" })
	if strings.Index(file.Text, "Early") > strings.Index(file.Text, "Late") {
		t.Fatalf("expected natural slide2 before slide10:\n%s", file.Text)
	}

	many := map[string]string{}
	for i := 1; i <= maxOfficeSlides+2; i++ {
		many[fmt.Sprintf("ppt/slides/slide%d.xml", i)] = fmt.Sprintf(`<p:sld><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>SlideBody%d</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`, i)
	}
	manyPath := writeTestOOXML(t, "many.pptx", many)
	manyFile := resolveFilePreview(t.Context(), manyPath, ".pptx", false, func(string) string { return "" })
	if manyFile.Kind != filePreviewMarkdown || !manyFile.Limited {
		t.Fatalf("expected limited PPTX preview, got kind=%q limited=%t", manyFile.Kind, manyFile.Limited)
	}
	if strings.Contains(manyFile.Text, fmt.Sprintf("SlideBody%d", maxOfficeSlides+1)) {
		t.Fatalf("exceeded slide limit:\n%s", manyFile.Text)
	}
}

func TestOfficePreviewFallbacksAndSizeLimit(t *testing.T) {
	corrupt := writeSizedPreviewFile(t, "encrypted.docx", 64, 0xD0)
	file := resolveFilePreview(t.Context(), corrupt, ".docx", false, func(string) string { return "handler" })
	if file.Kind != filePreviewSeparate {
		t.Fatalf("corrupt OOXML should fall back to nativePreview, got %+v", file)
	}

	empty := writeTestOOXML(t, "empty.docx", map[string]string{
		"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body/></w:document>`,
	})
	emptyFile := resolveFilePreview(t.Context(), empty, ".docx", false, func(string) string { return "handler" })
	if emptyFile.Kind != filePreviewSeparate {
		t.Fatalf("empty OOXML should fall back to nativePreview, got %+v", emptyFile)
	}

	oversized := writeSizedPreviewFile(t, "huge.xlsx", 0, 0)
	if err := os.Truncate(oversized, tooLargePreviewBytes+1); err != nil {
		t.Fatal(err)
	}
	hugeFile := resolveFilePreview(t.Context(), oversized, ".xlsx", false, func(string) string { return "handler" })
	if hugeFile.Kind != filePreviewTooLarge {
		t.Fatalf("oversized OOXML should be filePreviewTooLarge, got %+v", hugeFile)
	}
}

func TestOfficePreviewShortcutOnMarkdown(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skip("separate preview shortcut is only available on Windows and macOS")
	}
	path := filepath.Join(t.TempDir(), "report.xlsx")
	app := bindTestApp(&App{visible: true})
	app.querySession.query.QueryID, app.resultList.resultsQueryID = "q", "q"
	app.resultList.selected = 0
	app.resultList.results = []queryResult{{Preview: queryPreview{PreviewType: "file", PreviewData: path}}}
	app.filePreview.filePreviews = map[string]filePreviewContent{
		path: {Kind: filePreviewMarkdown, Path: path, Size: 1024, NativeHandler: "handler"},
	}
	opened := 0
	app.filePreview.openWindow = func(selected string) {
		if selected == path {
			opened++
		}
	}
	mod := woxui.KeyModifierControl
	if runtime.GOOS == "darwin" {
		mod = woxui.KeyModifierMeta
	}
	event := woxui.KeyEvent{Key: "y", Modifiers: mod, Down: true}
	if !app.onFileWindowKey(event) || opened != 1 {
		t.Fatalf("expected shortcut to open native preview for OOXML with handler, opened=%d", opened)
	}

	app.filePreview.filePreviews[path] = filePreviewContent{Kind: filePreviewMarkdown, Path: path, Size: 1024}
	if app.onFileWindowKey(event) || opened != 1 {
		t.Fatalf("shortcut should not intercept when NativeHandler is empty, opened=%d", opened)
	}
}

func TestOfficePreviewFooterAction(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skip("separate preview shortcut is only available on Windows and macOS")
	}
	path := filepath.Join(t.TempDir(), "report.xlsx")
	app := bindTestApp(&App{visible: true})
	app.language.translations = map[string]string{"ui_file_preview_full_preview": "Full Preview"}
	opened := 0
	app.filePreview.openWindow = func(selected string) {
		if selected == path {
			opened++
		}
	}
	preview := queryPreview{PreviewType: "file", PreviewData: path}

	app.filePreview.filePreviews = map[string]filePreviewContent{
		path: {Kind: filePreviewMarkdown, Path: path, Size: 1024, NativeHandler: "handler"},
	}
	action := app.previews.previewFooterAction(preview)
	if action == nil || action.Label != "Full Preview" || action.Hotkey != filePreviewWindowHotkey() {
		t.Fatalf("unexpected footer action: %+v", action)
	}
	action.OnTap()
	if opened != 1 {
		t.Fatalf("expected footer action OnTap to open window, got %d", opened)
	}

	// Plain Markdown without a native handler must not show the action.
	app.filePreview.filePreviews[path] = filePreviewContent{Kind: filePreviewMarkdown, Path: path, Size: 1024}
	if got := app.previews.previewFooterAction(preview); got != nil {
		t.Fatalf("unexpected action for plain markdown: %+v", got)
	}

	// Details-only separate previews already display the primary Preview button.
	app.filePreview.filePreviews[path] = filePreviewContent{Kind: filePreviewSeparate, Path: path, Size: 1024, NativeHandler: "handler"}
	if got := app.previews.previewFooterAction(preview); got != nil {
		t.Fatalf("unexpected footer action for separate preview: %+v", got)
	}
}
