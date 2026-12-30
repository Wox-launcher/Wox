package launcher

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxOfficeZipEntries    = 50000
	maxOfficeXMLBytes      = 4 * 1024 * 1024
	maxOfficePreviewBytes  = 32 * 1024
	maxOfficeSheets        = 5
	maxOfficeSheetRows     = 50
	maxOfficeSheetCols     = 12
	maxOfficeSharedStrings = 50000
	maxOfficeDocBlocks     = 120
	maxOfficeDocTableRows  = 30
	maxOfficeSlides        = 15
	maxOfficeCellRunes     = 120
)

// isOOXMLPreviewExtension reports whether extension is a ZIP-based Office format
// supported by the built-in lightweight previewer.
func isOOXMLPreviewExtension(extension string) bool {
	switch strings.ToLower(extension) {
	case ".docx", ".xlsx", ".pptx":
		return true
	default:
		return false
	}
}

// inspectOfficePreview parses bounded OOXML content into Markdown off the UI thread
// so Office previews open immediately without launching Microsoft Office or COM hosts.
func inspectOfficePreview(ctx context.Context, filePath, extension string, base filePreviewContent) (filePreviewContent, bool) {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return filePreviewContent{}, false
	}
	defer reader.Close()

	if len(reader.File) > maxOfficeZipEntries {
		return filePreviewContent{}, false
	}
	entries := make(map[string]*zip.File, len(reader.File))
	for _, file := range reader.File {
		key := normalizeOfficeZipPath(file.Name)
		if key != "" {
			entries[key] = file
		}
	}

	var (
		markdown string
		limited  bool
	)
	switch strings.ToLower(extension) {
	case ".xlsx":
		markdown, limited, err = inspectXLSXPreview(ctx, entries)
	case ".docx":
		markdown, limited, err = inspectDOCXPreview(ctx, entries)
	case ".pptx":
		markdown, limited, err = inspectPPTXPreview(ctx, entries)
	default:
		return filePreviewContent{}, false
	}
	if ctx.Err() != nil || err != nil || strings.TrimSpace(markdown) == "" {
		return filePreviewContent{}, false
	}
	base.Kind = filePreviewMarkdown
	base.Text = markdown
	base.Limited = limited
	return base, true
}

func normalizeOfficeZipPath(raw string) string {
	cleaned := strings.ReplaceAll(raw, `\`, "/")
	cleaned = strings.TrimPrefix(path.Clean("/"+cleaned), "/")
	if cleaned == "" || cleaned == "." {
		return ""
	}
	return strings.ToLower(cleaned)
}

type boundedOfficeXMLReader struct {
	reader    io.Reader
	remaining int64
	hitLimit  bool
}

func (r *boundedOfficeXMLReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		r.hitLimit = true
		return 0, io.EOF
	}
	if int64(len(p)) > r.remaining {
		p = p[:r.remaining]
	}
	n, err := r.reader.Read(p)
	r.remaining -= int64(n)
	if r.remaining <= 0 && err == nil {
		r.hitLimit = true
	}
	return n, err
}

func openOfficeXML(entries map[string]*zip.File, entryPath string) (io.ReadCloser, *xml.Decoder, *boundedOfficeXMLReader, bool) {
	file, ok := entries[normalizeOfficeZipPath(entryPath)]
	if !ok {
		return nil, nil, nil, false
	}
	rc, err := file.Open()
	if err != nil {
		return nil, nil, nil, false
	}
	limited := &boundedOfficeXMLReader{reader: rc, remaining: maxOfficeXMLBytes}
	decoder := xml.NewDecoder(limited)
	decoder.Strict = false
	return rc, decoder, limited, true
}

func attrValue(attrs []xml.Attr, local string) string {
	for _, attr := range attrs {
		if attr.Name.Local == local {
			return attr.Value
		}
	}
	return ""
}

// relIDAttr reads the namespaced r:id attribute so elements like <p:sldId id="256" r:id="rId2"/>
// never return their numeric id instead of the relationship reference.
func relIDAttr(attrs []xml.Attr) string {
	for _, attr := range attrs {
		if attr.Name.Local == "id" && attr.Name.Space != "" {
			return attr.Value
		}
	}
	return ""
}

func readOfficeRelationships(entries map[string]*zip.File, relsPath, baseDir string) map[string]string {
	rc, decoder, _, ok := openOfficeXML(entries, relsPath)
	if !ok {
		return nil
	}
	defer rc.Close()

	rels := map[string]string{}
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "Relationship" {
			continue
		}
		if strings.EqualFold(attrValue(start.Attr, "TargetMode"), "External") {
			continue
		}
		id := attrValue(start.Attr, "Id")
		target := strings.ReplaceAll(attrValue(start.Attr, "Target"), `\`, "/")
		if id == "" || target == "" {
			continue
		}
		var resolved string
		if strings.HasPrefix(target, "/") {
			resolved = normalizeOfficeZipPath(target)
		} else {
			resolved = normalizeOfficeZipPath(path.Join(baseDir, target))
		}
		if resolved != "" {
			rels[id] = resolved
		}
	}
	return rels
}

func naturalXMLOrder(names []string) {
	sort.Slice(names, func(i, j int) bool {
		ni, oki := trailingXMLNumber(names[i])
		nj, okj := trailingXMLNumber(names[j])
		if oki && okj && ni != nj {
			return ni < nj
		}
		return names[i] < names[j]
	})
}

func trailingXMLNumber(name string) (int, bool) {
	stem := strings.TrimSuffix(path.Base(strings.ToLower(name)), ".xml")
	end := len(stem)
	start := end
	for start > 0 && stem[start-1] >= '0' && stem[start-1] <= '9' {
		start--
	}
	if start == end {
		return 0, false
	}
	value, err := strconv.Atoi(stem[start:end])
	if err != nil {
		return 0, false
	}
	return value, true
}

func skipXMLElement(decoder *xml.Decoder) error {
	depth := 1
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			return err
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return nil
}

func collapseOfficeWhitespace(value string) string {
	value = strings.ReplaceAll(value, "\r\n", " ")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "\t", " ")
	return strings.TrimSpace(value)
}

func truncateRunes(value string, maxRunes int) (string, bool) {
	if utf8.RuneCountInString(value) <= maxRunes {
		return value, false
	}
	var b strings.Builder
	count := 0
	for _, r := range value {
		if count >= maxRunes {
			b.WriteRune('…')
			return b.String(), true
		}
		b.WriteRune(r)
		count++
	}
	return value, false
}

func escapeMarkdownTableCell(value string) string {
	value = collapseOfficeWhitespace(value)
	value, _ = truncateRunes(value, maxOfficeCellRunes)
	return strings.ReplaceAll(value, "|", `\|`)
}

// sanitizeOfficeParagraph keeps arbitrary document text from opening an unclosed
// fenced code block in the Markdown renderer.
func sanitizeOfficeParagraph(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "```") || strings.HasPrefix(value, "~~~") {
		return `\` + value
	}
	return value
}

func sanitizeOfficeHeading(value string) string {
	return collapseOfficeWhitespace(value)
}

// limitedMarkdownBuilder appends Markdown blocks while enforcing maxOfficePreviewBytes.
type limitedMarkdownBuilder struct {
	buf     strings.Builder
	limited bool
}

func (b *limitedMarkdownBuilder) appendBlock(block string) bool {
	if block == "" {
		return true
	}
	if b.limited {
		return false
	}
	needed := len(block)
	if b.buf.Len() > 0 {
		needed += 2
	}
	if b.buf.Len()+needed > maxOfficePreviewBytes {
		b.limited = true
		return false
	}
	if b.buf.Len() > 0 {
		b.buf.WriteString("\n\n")
	}
	b.buf.WriteString(block)
	return true
}

func formatMarkdownTable(rows [][]string) string {
	if len(rows) == 0 {
		return ""
	}
	maxCols := 0
	for _, row := range rows {
		if len(row) > maxCols {
			maxCols = len(row)
		}
	}
	if maxCols == 0 {
		return ""
	}
	firstCol, lastCol := maxCols, -1
	for _, row := range rows {
		for col, cell := range row {
			if strings.TrimSpace(cell) != "" {
				if col < firstCol {
					firstCol = col
				}
				if col > lastCol {
					lastCol = col
				}
			}
		}
	}
	if lastCol < firstCol {
		return ""
	}
	colCount := lastCol - firstCol + 1
	var buf strings.Builder
	writeRow := func(row []string) {
		buf.WriteByte('|')
		for i := 0; i < colCount; i++ {
			col := firstCol + i
			cell := ""
			if col < len(row) {
				cell = escapeMarkdownTableCell(row[col])
			}
			buf.WriteByte(' ')
			buf.WriteString(cell)
			buf.WriteString(" |")
		}
		buf.WriteByte('\n')
	}
	writeRow(rows[0])
	buf.WriteByte('|')
	for i := 0; i < colCount; i++ {
		buf.WriteString(" --- |")
	}
	buf.WriteByte('\n')
	for _, row := range rows[1:] {
		writeRow(row)
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// --- XLSX ---

type xlsxSheetRef struct {
	name string
	path string
}

func inspectXLSXPreview(ctx context.Context, entries map[string]*zip.File) (string, bool, error) {
	sheets, date1904 := parseXLSXWorkbook(entries)
	if len(sheets) == 0 {
		return "", false, nil
	}
	limited := false
	if len(sheets) > maxOfficeSheets {
		sheets = sheets[:maxOfficeSheets]
		limited = true
	}
	sharedStrings, ssLimited := parseXLSXSharedStrings(ctx, entries)
	if ssLimited {
		limited = true
	}
	dateStyles := parseXLSXDateStyles(entries)

	var out limitedMarkdownBuilder
	for _, sheet := range sheets {
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		rows, sheetLimited, err := parseXLSXSheet(ctx, entries, sheet.path, sharedStrings, dateStyles, date1904)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return "", false, err
			}
			continue
		}
		if sheetLimited {
			limited = true
		}
		table := formatMarkdownTable(rows)
		if table == "" {
			continue
		}
		heading := "## " + sanitizeOfficeHeading(sheet.name)
		if !out.appendBlock(heading) {
			break
		}
		if !out.appendBlock(table) {
			break
		}
	}
	if out.limited {
		limited = true
	}
	return out.buf.String(), limited, nil
}

func parseXLSXWorkbook(entries map[string]*zip.File) ([]xlsxSheetRef, bool) {
	rels := readOfficeRelationships(entries, "xl/_rels/workbook.xml.rels", "xl")
	rc, decoder, _, ok := openOfficeXML(entries, "xl/workbook.xml")
	if ok {
		defer rc.Close()
		var (
			sheets   []xlsxSheetRef
			date1904 bool
		)
		for {
			tok, err := decoder.Token()
			if err != nil {
				break
			}
			start, ok := tok.(xml.StartElement)
			if !ok {
				continue
			}
			switch start.Name.Local {
			case "workbookPr":
				v := attrValue(start.Attr, "date1904")
				date1904 = v == "1" || strings.EqualFold(v, "true")
			case "sheet":
				name := attrValue(start.Attr, "name")
				rid := relIDAttr(start.Attr)
				target := rels[rid]
				if target == "" {
					continue
				}
				if _, exists := entries[target]; !exists {
					continue
				}
				if name == "" {
					name = strings.TrimSuffix(path.Base(target), ".xml")
				}
				sheets = append(sheets, xlsxSheetRef{name: name, path: target})
			}
		}
		if len(sheets) > 0 {
			return sheets, date1904
		}
	}
	var fallback []string
	for key := range entries {
		if strings.HasPrefix(key, "xl/worksheets/sheet") && strings.HasSuffix(key, ".xml") {
			fallback = append(fallback, key)
		}
	}
	naturalXMLOrder(fallback)
	sheets := make([]xlsxSheetRef, 0, len(fallback))
	for _, p := range fallback {
		sheets = append(sheets, xlsxSheetRef{name: strings.TrimSuffix(path.Base(p), ".xml"), path: p})
	}
	return sheets, false
}

func parseXLSXSharedStrings(ctx context.Context, entries map[string]*zip.File) ([]string, bool) {
	rc, decoder, reader, ok := openOfficeXML(entries, "xl/sharedStrings.xml")
	if !ok {
		return nil, false
	}
	defer rc.Close()

	var (
		stringsList []string
		limited     bool
	)
	for {
		if ctx.Err() != nil {
			break
		}
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "si" {
			continue
		}
		if len(stringsList) >= maxOfficeSharedStrings {
			limited = true
			break
		}
		stringsList = append(stringsList, readXLSXRichTextElement(decoder))
	}
	if reader.hitLimit {
		limited = true
	}
	return stringsList, limited
}

// readXLSXRichTextElement collects <t> text inside <si> or <is> while skipping
// <rPh> phonetic runs so CJK spreadsheets do not duplicate reading hints.
func readXLSXRichTextElement(decoder *xml.Decoder) string {
	var b strings.Builder
	depth := 1
	inText := false
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "rPh" {
				if err := skipXMLElement(decoder); err != nil {
					return b.String()
				}
				continue
			}
			depth++
			if t.Name.Local == "t" {
				inText = true
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inText = false
			}
			depth--
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	}
	return b.String()
}

func parseXLSXDateStyles(entries map[string]*zip.File) []bool {
	rc, decoder, _, ok := openOfficeXML(entries, "xl/styles.xml")
	if !ok {
		return nil
	}
	defer rc.Close()

	customDates := map[int]bool{}
	var dateStyles []bool
	inNumFmts := false
	inCellXfs := false
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "numFmts":
				inNumFmts = true
			case "numFmt":
				if inNumFmts {
					id, err := strconv.Atoi(attrValue(t.Attr, "numFmtId"))
					if err == nil {
						customDates[id] = isExcelDateFormat(attrValue(t.Attr, "formatCode"))
					}
				}
			case "cellXfs":
				inCellXfs = true
			case "xf":
				if inCellXfs {
					id, err := strconv.Atoi(attrValue(t.Attr, "numFmtId"))
					isDate := false
					if err == nil {
						if custom, exists := customDates[id]; exists {
							isDate = custom
						} else {
							isDate = (id >= 14 && id <= 22) || (id >= 45 && id <= 47)
						}
					}
					dateStyles = append(dateStyles, isDate)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "numFmts":
				inNumFmts = false
			case "cellXfs":
				inCellXfs = false
			}
		}
	}
	return dateStyles
}

func isExcelDateFormat(code string) bool {
	inQuotes := false
	inBracket := false
	escaped := false
	var bracketBuf strings.Builder
	for _, r := range code {
		if escaped {
			escaped = false
			continue
		}
		if inQuotes {
			if r == '"' {
				inQuotes = false
			}
			continue
		}
		if inBracket {
			if r == ']' {
				inBracket = false
				b := strings.ToLower(bracketBuf.String())
				if b == "h" || b == "hh" || b == "m" || b == "mm" || b == "s" || b == "ss" {
					return true
				}
				bracketBuf.Reset()
				continue
			}
			bracketBuf.WriteRune(r)
			continue
		}
		switch r {
		case '\\':
			escaped = true
		case '"':
			inQuotes = true
		case '[':
			inBracket = true
		case 'y', 'Y', 'm', 'M', 'd', 'D', 'h', 'H', 's', 'S':
			return true
		}
	}
	return false
}

func parseExcelColumn(ref string) (int, bool) {
	col := 0
	seen := false
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		if c >= 'A' && c <= 'Z' {
			col = col*26 + int(c-'A'+1)
			seen = true
		} else if c >= 'a' && c <= 'z' {
			col = col*26 + int(c-'a'+1)
			seen = true
		} else {
			break
		}
	}
	if !seen {
		return 0, false
	}
	return col - 1, true
}

func formatExcelDate(serial float64, date1904 bool) (string, bool) {
	if math.IsNaN(serial) || math.IsInf(serial, 0) || serial < 0 || serial > 2958465 {
		return "", false
	}
	totalSeconds := int64(math.Round(serial * 86400))
	days := totalSeconds / 86400
	secs := totalSeconds % 86400
	if days == 0 {
		return fmt.Sprintf("%02d:%02d:%02d", secs/3600, (secs%3600)/60, secs%60), true
	}
	epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if date1904 {
		epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	t := epoch.AddDate(0, 0, int(days)).Add(time.Duration(secs) * time.Second)
	if secs == 0 {
		return t.Format("2006-01-02"), true
	}
	return t.Format("2006-01-02 15:04"), true
}

func parseXLSXSheet(ctx context.Context, entries map[string]*zip.File, sheetPath string, sharedStrings []string, dateStyles []bool, date1904 bool) ([][]string, bool, error) {
	rc, decoder, reader, ok := openOfficeXML(entries, sheetPath)
	if !ok {
		return nil, false, nil
	}
	defer rc.Close()

	var (
		rows    [][]string
		limited bool
	)
	for {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "row" {
			continue
		}
		row, rowLimited := readXLSXRow(decoder, sharedStrings, dateStyles, date1904)
		if rowLimited {
			limited = true
		}
		if len(row) == 0 {
			continue
		}
		if len(rows) >= maxOfficeSheetRows {
			limited = true
			break
		}
		rows = append(rows, row)
	}
	if reader.hitLimit {
		limited = true
	}
	return rows, limited, nil
}

func readXLSXRow(decoder *xml.Decoder, sharedStrings []string, dateStyles []bool, date1904 bool) ([]string, bool) {
	var (
		row      []string
		limited  bool
		hasValue bool
		nextCol  int
	)
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local != "c" {
				continue
			}
			col := nextCol
			if parsedCol, ok := parseExcelColumn(attrValue(t.Attr, "r")); ok {
				col = parsedCol
			}
			nextCol = col + 1
			cellType := attrValue(t.Attr, "t")
			styleIdx, _ := strconv.Atoi(attrValue(t.Attr, "s"))
			if col >= maxOfficeSheetCols {
				limited = true
				_ = skipXMLElement(decoder)
				continue
			}
			value := readXLSXCellValue(decoder, cellType, styleIdx, sharedStrings, dateStyles, date1904)
			if strings.TrimSpace(value) == "" {
				continue
			}
			for len(row) <= col {
				row = append(row, "")
			}
			row[col] = value
			hasValue = true
		case xml.EndElement:
			if t.Name.Local == "row" {
				if !hasValue {
					return nil, limited
				}
				return row, limited
			}
		}
	}
	if !hasValue {
		return nil, limited
	}
	return row, limited
}

func readXLSXCellValue(decoder *xml.Decoder, cellType string, styleIdx int, sharedStrings []string, dateStyles []bool, date1904 bool) string {
	var (
		rawVal    strings.Builder
		inlineVal string
		inValue   bool
	)
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "v":
				inValue = true
			case "is":
				inlineVal = readXLSXRichTextElement(decoder)
			case "f":
				if err := skipXMLElement(decoder); err != nil {
					return ""
				}
			}
		case xml.EndElement:
			if t.Name.Local == "v" {
				inValue = false
			} else if t.Name.Local == "c" {
				return formatXLSXCell(cellType, styleIdx, rawVal.String(), inlineVal, sharedStrings, dateStyles, date1904)
			}
		case xml.CharData:
			if inValue {
				rawVal.Write(t)
			}
		}
	}
	return formatXLSXCell(cellType, styleIdx, rawVal.String(), inlineVal, sharedStrings, dateStyles, date1904)
}

func formatXLSXCell(cellType string, styleIdx int, raw, inline string, sharedStrings []string, dateStyles []bool, date1904 bool) string {
	switch cellType {
	case "s":
		idx, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || idx < 0 || idx >= len(sharedStrings) {
			return ""
		}
		return sharedStrings[idx]
	case "inlineStr":
		return inline
	case "str", "e":
		return raw
	case "b":
		if strings.TrimSpace(raw) == "1" {
			return "TRUE"
		}
		if strings.TrimSpace(raw) == "0" {
			return "FALSE"
		}
		return raw
	default:
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return ""
		}
		if styleIdx >= 0 && styleIdx < len(dateStyles) && dateStyles[styleIdx] {
			if serial, err := strconv.ParseFloat(trimmed, 64); err == nil {
				if formatted, ok := formatExcelDate(serial, date1904); ok {
					return formatted
				}
			}
		}
		return trimmed
	}
}

// --- DOCX ---

func inspectDOCXPreview(ctx context.Context, entries map[string]*zip.File) (string, bool, error) {
	rc, decoder, reader, ok := openOfficeXML(entries, "word/document.xml")
	if !ok {
		return "", false, nil
	}
	defer rc.Close()

	var (
		out     limitedMarkdownBuilder
		blocks  int
		limited bool
		inBody  bool
	)
	for {
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "body" {
				inBody = true
				continue
			}
			if !inBody {
				continue
			}
			switch t.Name.Local {
			case "p":
				block := readDOCXParagraph(decoder)
				if block == "" {
					continue
				}
				if blocks >= maxOfficeDocBlocks {
					limited = true
					return out.buf.String(), true, nil
				}
				if !out.appendBlock(block) {
					return out.buf.String(), true, nil
				}
				blocks++
			case "tbl":
				rows, tableLimited := readDOCXTable(decoder)
				if tableLimited {
					limited = true
				}
				table := formatMarkdownTable(rows)
				if table == "" {
					continue
				}
				if blocks >= maxOfficeDocBlocks {
					limited = true
					return out.buf.String(), true, nil
				}
				if !out.appendBlock(table) {
					return out.buf.String(), true, nil
				}
				blocks++
			}
		case xml.EndElement:
			if t.Name.Local == "body" {
				if reader.hitLimit || out.limited {
					limited = true
				}
				return out.buf.String(), limited, nil
			}
		}
	}
	if reader.hitLimit || out.limited {
		limited = true
	}
	return out.buf.String(), limited, nil
}

func docxHeadingLevel(style string) int {
	normalized := strings.ToLower(strings.TrimSpace(style))
	switch normalized {
	case "title":
		return 1
	case "subtitle":
		return 2
	}
	normalized = strings.TrimPrefix(normalized, "heading")
	normalized = strings.TrimSpace(normalized)
	if len(normalized) == 1 && normalized[0] >= '1' && normalized[0] <= '6' {
		return int(normalized[0] - '0')
	}
	return 0
}

func readDOCXParagraph(decoder *xml.Decoder) string {
	var (
		text   strings.Builder
		style  string
		isList bool
		inPPr  bool
		inText bool
		depth  = 1
	)
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "delText", "instrText":
				if err := skipXMLElement(decoder); err != nil {
					return ""
				}
				continue
			case "pPr":
				inPPr = true
			case "pStyle":
				if inPPr {
					style = attrValue(t.Attr, "val")
				}
			case "numPr":
				if inPPr {
					isList = true
				}
			case "t":
				inText = true
			case "tab", "br", "cr":
				text.WriteByte(' ')
			}
			depth++
		case xml.EndElement:
			switch t.Name.Local {
			case "pPr":
				inPPr = false
			case "t":
				inText = false
			}
			depth--
		case xml.CharData:
			if inText {
				text.Write(t)
			}
		}
	}
	content := strings.TrimSpace(text.String())
	if content == "" {
		return ""
	}
	if level := docxHeadingLevel(style); level > 0 {
		return strings.Repeat("#", level) + " " + sanitizeOfficeHeading(content)
	}
	if isList {
		return "- " + collapseOfficeWhitespace(content)
	}
	return sanitizeOfficeParagraph(content)
}

func readDOCXTable(decoder *xml.Decoder) ([][]string, bool) {
	var (
		rows    [][]string
		limited bool
		depth   = 1
	)
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 1 && t.Name.Local == "tr" {
				if len(rows) >= maxOfficeDocTableRows {
					limited = true
					_ = skipXMLElement(decoder)
					continue
				}
				row, rowLimited := readDOCXTableRow(decoder)
				if rowLimited {
					limited = true
				}
				if len(row) > 0 {
					rows = append(rows, row)
				}
				continue
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return rows, limited
}

func readDOCXTableRow(decoder *xml.Decoder) ([]string, bool) {
	var (
		cells   []string
		limited bool
		depth   = 1
	)
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 1 && t.Name.Local == "tc" {
				if len(cells) >= maxOfficeSheetCols {
					limited = true
					_ = skipXMLElement(decoder)
					continue
				}
				cells = append(cells, readDOCXTableCell(decoder))
				continue
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return cells, limited
}

func readDOCXTableCell(decoder *xml.Decoder) string {
	var (
		parts  []string
		inText bool
		cur    strings.Builder
		depth  = 1
	)
	flush := func() {
		if s := collapseOfficeWhitespace(cur.String()); s != "" {
			parts = append(parts, s)
		}
		cur.Reset()
	}
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "delText", "instrText":
				if err := skipXMLElement(decoder); err != nil {
					flush()
					return strings.Join(parts, " ")
				}
				continue
			case "t":
				inText = true
			case "tab", "br", "cr":
				cur.WriteByte(' ')
			}
			depth++
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				flush()
			}
			depth--
		case xml.CharData:
			if inText {
				cur.Write(t)
			}
		}
	}
	flush()
	return strings.Join(parts, " ")
}

// --- PPTX ---

func inspectPPTXPreview(ctx context.Context, entries map[string]*zip.File) (string, bool, error) {
	slides := parsePPTXSlidePaths(entries)
	if len(slides) == 0 {
		return "", false, nil
	}
	limited := false
	if len(slides) > maxOfficeSlides {
		slides = slides[:maxOfficeSlides]
		limited = true
	}

	var out limitedMarkdownBuilder
	rendered := 0
	for idx, slidePath := range slides {
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		title, blocks, slideLimited := parsePPTXSlide(entries, slidePath)
		if slideLimited {
			limited = true
		}
		if title == "" && len(blocks) == 0 {
			continue
		}
		if rendered > 0 && !out.appendBlock("---") {
			break
		}
		header := fmt.Sprintf("## %d", idx+1)
		if title != "" {
			header = fmt.Sprintf("## %d. %s", idx+1, sanitizeOfficeHeading(title))
		}
		if !out.appendBlock(header) {
			break
		}
		rendered++
		stopped := false
		for _, block := range blocks {
			if !out.appendBlock(block) {
				stopped = true
				break
			}
		}
		if stopped {
			break
		}
	}
	if out.limited {
		limited = true
	}
	return out.buf.String(), limited, nil
}

func parsePPTXSlidePaths(entries map[string]*zip.File) []string {
	rels := readOfficeRelationships(entries, "ppt/_rels/presentation.xml.rels", "ppt")
	rc, decoder, _, ok := openOfficeXML(entries, "ppt/presentation.xml")
	if ok {
		defer rc.Close()
		var slides []string
		for {
			tok, err := decoder.Token()
			if err != nil {
				break
			}
			start, ok := tok.(xml.StartElement)
			if !ok || start.Name.Local != "sldId" {
				continue
			}
			rid := relIDAttr(start.Attr)
			target := rels[rid]
			if target == "" {
				continue
			}
			if _, exists := entries[target]; exists {
				slides = append(slides, target)
			}
		}
		if len(slides) > 0 {
			return slides
		}
	}
	var fallback []string
	for key := range entries {
		if strings.HasPrefix(key, "ppt/slides/slide") && strings.HasSuffix(key, ".xml") {
			fallback = append(fallback, key)
		}
	}
	naturalXMLOrder(fallback)
	return fallback
}

func parsePPTXSlide(entries map[string]*zip.File, slidePath string) (string, []string, bool) {
	rc, decoder, reader, ok := openOfficeXML(entries, slidePath)
	if !ok {
		return "", nil, false
	}
	defer rc.Close()

	var (
		title   string
		blocks  []string
		limited bool
	)
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "sp":
			isTitle, paragraphs := readPPTXShape(decoder)
			if len(paragraphs) == 0 {
				continue
			}
			if isTitle && title == "" {
				title = collapseOfficeWhitespace(strings.Join(paragraphs, " "))
				continue
			}
			blocks = append(blocks, paragraphs...)
		case "tbl":
			rows, tableLimited := readPPTXTable(decoder)
			if tableLimited {
				limited = true
			}
			if table := formatMarkdownTable(rows); table != "" {
				blocks = append(blocks, table)
			}
		}
	}
	if reader.hitLimit {
		limited = true
	}
	return title, blocks, limited
}

func readPPTXShape(decoder *xml.Decoder) (bool, []string) {
	var (
		isTitle    bool
		inTxBody   bool
		inPPr      bool
		inText     bool
		isBodyList bool
		paraText   strings.Builder
		paragraphs []string
		depth      = 1
	)
	flush := func() {
		line := strings.TrimSpace(paraText.String())
		paraText.Reset()
		if line == "" {
			return
		}
		if isBodyList && !isTitle {
			paragraphs = append(paragraphs, "- "+collapseOfficeWhitespace(line))
		} else {
			paragraphs = append(paragraphs, sanitizeOfficeParagraph(line))
		}
		isBodyList = false
	}
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "ph":
				phType := attrValue(t.Attr, "type")
				if phType == "title" || phType == "ctrTitle" {
					isTitle = true
				}
			case "txBody":
				inTxBody = true
			case "pPr":
				if inTxBody {
					inPPr = true
					lvl := attrValue(t.Attr, "lvl")
					if lvl != "" && lvl != "0" {
						isBodyList = true
					}
				}
			case "buChar", "buAutoNum":
				if inPPr {
					isBodyList = true
				}
			case "t":
				if inTxBody {
					inText = true
				}
			case "br":
				if inTxBody {
					paraText.WriteByte(' ')
				}
			}
			depth++
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "pPr":
				inPPr = false
			case "p":
				if inTxBody {
					flush()
				}
			case "txBody":
				inTxBody = false
			}
			depth--
		case xml.CharData:
			if inText {
				paraText.Write(t)
			}
		}
	}
	flush()
	return isTitle, paragraphs
}

func readPPTXTable(decoder *xml.Decoder) ([][]string, bool) {
	var (
		rows    [][]string
		limited bool
		depth   = 1
	)
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 1 && t.Name.Local == "tr" {
				if len(rows) >= maxOfficeDocTableRows {
					limited = true
					_ = skipXMLElement(decoder)
					continue
				}
				row, rowLimited := readPPTXTableRow(decoder)
				if rowLimited {
					limited = true
				}
				if len(row) > 0 {
					rows = append(rows, row)
				}
				continue
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return rows, limited
}

func readPPTXTableRow(decoder *xml.Decoder) ([]string, bool) {
	var (
		cells   []string
		limited bool
		depth   = 1
	)
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 1 && t.Name.Local == "tc" {
				if len(cells) >= maxOfficeSheetCols {
					limited = true
					_ = skipXMLElement(decoder)
					continue
				}
				cells = append(cells, readPPTXTableCell(decoder))
				continue
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return cells, limited
}

func readPPTXTableCell(decoder *xml.Decoder) string {
	var (
		parts  []string
		cur    strings.Builder
		inText bool
		depth  = 1
	)
	flush := func() {
		if s := collapseOfficeWhitespace(cur.String()); s != "" {
			parts = append(parts, s)
		}
		cur.Reset()
	}
	for depth > 0 {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "br":
				cur.WriteByte(' ')
			}
			depth++
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				flush()
			}
			depth--
		case xml.CharData:
			if inText {
				// Trim control runes produced by malformed PPTX text runs.
				for _, r := range string(t) {
					if r == '\t' || r == '\n' || r == '\r' || !unicode.IsControl(r) {
						cur.WriteRune(r)
					}
				}
			}
		}
	}
	flush()
	return strings.Join(parts, " ")
}
