package markdowneditor

import (
	"testing"
	"time"

	woxui "wox/ui/runtime"
	"wox/util/markdowndoc"
)

// TestMarkdownSessionHistory exercises document and caret transitions without App or a native host.
func TestMarkdownSessionHistory(t *testing.T) {
	for _, markdown := range []bool{false, true} {
		t.Run(map[bool]string{false: "preview", true: "markdown"}[markdown], func(t *testing.T) {
			session := NewSession()
			session.MarkdownView = markdown
			session.Load(markdowndoc.ParseMarkdown("hello world"))
			changes := 0
			session.OnChanged = func() { changes++ }
			session.Editor.SetSelection(5, 5)
			session.OnEditorSelectionChanged(session.Editor.State().Selection)
			session.Editor.SetText("helloXY world", false)
			session.Editor.SetSelection(7, 7)
			if markdown {
				session.OnMarkdownChanged(session.Editor.Text())
			} else {
				session.OnEditorChanged(session.Editor.Text())
			}
			session.UndoDocument()
			if session.Editor.Text() != "hello world" || session.Selection != (woxui.TextSelection{Anchor: 5, Focus: 5}) {
				t.Fatalf("undo = %q, %+v", session.Editor.Text(), session.Selection)
			}
			session.RedoDocument()
			if session.Editor.Text() != "helloXY world" || session.Selection != (woxui.TextSelection{Anchor: 7, Focus: 7}) {
				t.Fatalf("redo = %q, %+v", session.Editor.Text(), session.Selection)
			}
			if changes != 3 {
				t.Fatalf("edits must notify persistence once each: changes=%d", changes)
			}
		})
	}
}

func TestMarkdownSessionStructuralSelectionAndHistory(t *testing.T) {
	session := NewSession()
	session.Load(markdowndoc.Document{Version: 1, Blocks: []markdowndoc.Block{
		{ID: "before", Type: markdowndoc.BlockParagraph, Text: "before"},
		{ID: "image", Type: markdowndoc.BlockImage, Image: &markdowndoc.Image{ID: "missing.png", Width: 100, Height: 100}},
		{ID: "table", Type: markdowndoc.BlockTable, Table: &markdowndoc.Table{Rows: [][]markdowndoc.TableCell{{{Text: "A"}, {Text: "B"}}}}},
		{ID: "after", Type: markdowndoc.BlockParagraph, Text: "after"},
	}})
	if !session.SelectEntireDocument() || !session.ClearDocumentSelection() || !markdowndoc.DocumentIsEmpty(session.Document) {
		t.Fatal("whole-document selection must delete text, images, and tables")
	}
	session.UndoDocument()
	if !session.DocumentSelected || session.Document.Blocks[1].Image == nil || session.Editor.SelectedText() != "before" {
		t.Fatal("undo must restore the full document and selection")
	}
	tableBlock := -1
	for i, block := range session.Document.Blocks {
		if block.Table != nil {
			tableBlock = i
		}
	}
	if tableBlock < 0 {
		t.Fatal("undo lost the table")
	}
	session.FocusTableCell(tableBlock, 0, 1)
	session.TableDeleteColumn(tableBlock)
	session.UndoDocument()
	if table := session.Document.Blocks[tableBlock].Table; len(table.Rows[0]) != 2 || table.Rows[0][1].Text != "B" {
		t.Fatalf("table history was aliased by column deletion: %+v", table)
	}
	session.RedoDocument()
	if len(session.Document.Blocks[tableBlock].Table.Rows[0]) != 1 {
		t.Fatal("redo must reapply column deletion")
	}
}

func TestMarkdownSessionSwitchResetsHistoryAndTypingGroup(t *testing.T) {
	session := NewSession()
	session.Load(markdowndoc.ParseMarkdown("first"))
	session.OnEditorChanged("edited")
	session.UndoDocument()
	session.lastTextEdit = time.Now()
	session.Load(markdowndoc.ParseMarkdown("second"))
	if len(session.undoDocuments) != 0 || len(session.redoDocuments) != 0 || !session.lastTextEdit.IsZero() {
		t.Fatal("a new record inherited edit history or typing coalescence")
	}
	session.OnEditorChanged("second edit")
	session.UndoDocument()
	if session.Editor.Text() != "second" {
		t.Fatalf("undo crossed the record boundary: %q", session.Editor.Text())
	}
}

func TestMarkdownSessionMarkdownRoundTripWithoutWindow(t *testing.T) {
	session := NewSession()
	session.Load(markdowndoc.ParseMarkdown("hello **world**"))
	session.setEditorSelection(woxui.TextSelection{Anchor: 3, Focus: 3}, len(session.Editor.Text()))
	session.ToggleMarkdownView()
	if !session.MarkdownView || session.Editor.Text() != "hello **world**" {
		t.Fatalf("Markdown projection = %q", session.Editor.Text())
	}
	session.ToggleMarkdownView()
	if session.MarkdownView || session.Selection.Focus != 3 || session.Editor.Text() != "hello world" {
		t.Fatalf("preview round trip changed the edit: text=%q selection=%+v", session.Editor.Text(), session.Selection)
	}
}

func TestMarkdownSessionMarkdownRoundTripKeepsBlankLinesBeforeHeadings(t *testing.T) {
	session := NewSession()
	session.Load(markdowndoc.Document{Blocks: []markdowndoc.Block{
		{Type: markdowndoc.BlockTask, Text: "first"},
		{Type: markdowndoc.BlockParagraph},
		{Type: markdowndoc.BlockHeading1, Text: "SEO"},
		{Type: markdowndoc.BlockTask, Text: "second"},
		{Type: markdowndoc.BlockParagraph},
		{Type: markdowndoc.BlockHeading1, Text: "Done"},
	}})
	before := session.Editor.Text()
	session.ToggleMarkdownView()
	session.ToggleMarkdownView()
	if got := session.Editor.Text(); got != before {
		t.Fatalf("preview round trip = %q, want %q", got, before)
	}
}

func TestMarkdownSessionFileBlockFocusDeleteAndUndo(t *testing.T) {
	session := NewSession()
	session.Load(markdowndoc.Document{Blocks: []markdowndoc.Block{
		{ID: "f1", Type: markdowndoc.BlockFile, File: &markdowndoc.File{ID: "spec.pdf", FileName: "spec.pdf", Size: 1024}},
	}})
	if len(session.Document.Blocks) != 3 || session.Document.Blocks[1].Type != markdowndoc.BlockFile {
		t.Fatalf("expected edit gaps around BlockFile, got %+v", session.Document.Blocks)
	}

	session.FocusFile(1)
	if session.FocusedFileBlock != 1 {
		t.Fatalf("FocusedFileBlock = %d, want 1", session.FocusedFileBlock)
	}
	session.DeleteFile(1)
	if session.FocusedFileBlock != -1 {
		t.Fatalf("expected FocusedFileBlock=-1 after delete, got %d", session.FocusedFileBlock)
	}
	for _, b := range session.Document.Blocks {
		if b.Type == markdowndoc.BlockFile {
			t.Fatalf("expected BlockFile deleted, got %+v", session.Document.Blocks)
		}
	}

	if !session.UndoDocument() {
		t.Fatal("expected UndoDocument to succeed")
	}
	if len(session.Document.Blocks) != 3 || session.Document.Blocks[1].Type != markdowndoc.BlockFile || session.FocusedFileBlock != 1 {
		t.Fatalf("expected BlockFile and focus restored on undo, got blocks=%+v focus=%d", session.Document.Blocks, session.FocusedFileBlock)
	}
}

// Toggling source must keep both ends of a selection across an escaped list delimiter.
func TestMarkdownSessionEscapedListSelection(t *testing.T) {
	session := NewSession()
	session.Load(markdowndoc.ParseMarkdown("1\\. 中文"))
	preview := woxui.TextSelection{Anchor: 1, Focus: 5}
	session.setEditorSelection(preview, 5)
	session.ToggleMarkdownView()
	if got := session.Editor.State().Selection; got.Anchor != 1 || got.Focus != 6 || session.Editor.Text() != "1\\. 中文" {
		t.Fatalf("source %q selection %+v", session.Editor.Text(), got)
	}
	session.ToggleMarkdownView()
	if got := session.Editor.State().Selection; got.Anchor != preview.Anchor || got.Focus != preview.Focus || session.Editor.Text() != "1. 中文" {
		t.Fatalf("preview %q selection %+v", session.Editor.Text(), got)
	}
}

func TestMarkdownSessionMultiLineQuoteToggleSelection(t *testing.T) {
	session := NewSession()
	session.Load(markdowndoc.ParseMarkdown("> line one\n> line two"))
	// Projected text is "│ line one\n│ line two" (21 runes).
	// Select inside line two: "line two" starts at 13, ends at 21.
	preview := woxui.TextSelection{Anchor: 13, Focus: 21}
	session.setEditorSelection(preview, 21)
	session.ToggleMarkdownView()
	if got := session.Editor.Text(); got != "> line one\n> line two" {
		t.Fatalf("source = %q, want %q", got, "> line one\n> line two")
	}
	if got := session.Editor.State().Selection; got.Anchor != 13 || got.Focus != 21 {
		t.Fatalf("source selection = %+v, want {13 21}", got)
	}
	session.ToggleMarkdownView()
	if got := session.Editor.State().Selection; got.Anchor != preview.Anchor || got.Focus != preview.Focus {
		t.Fatalf("restored preview selection = %+v, want %+v", got, preview)
	}
}

func TestMarkdownSessionCustomBlockFocusDeleteUndoAndSelectAll(t *testing.T) {
	session := NewSession()
	session.EnableCustomBlocks = true
	session.Load(markdowndoc.Document{
		Version: 1,
		Blocks: []markdowndoc.Block{
			{ID: "c1", Type: markdowndoc.BlockCustom, Custom: &markdowndoc.CustomBlock{Key: "callout-0", FallbackText: "callout text"}},
		},
	})
	if len(session.Document.Blocks) != 3 || session.Document.Blocks[1].Type != markdowndoc.BlockCustom {
		t.Fatalf("expected edit gaps around BlockCustom, got %+v", session.Document.Blocks)
	}
	if !session.SelectEntireDocument() || !session.DocumentSelected {
		t.Fatal("expected SelectEntireDocument to select document with BlockCustom")
	}
	if !session.ClearDocumentSelection() || !markdowndoc.DocumentIsEmpty(session.Document) {
		t.Fatalf("expected ClearDocumentSelection to clear BlockCustom document, got %+v", session.Document.Blocks)
	}
	if !session.UndoDocument() || len(session.Document.Blocks) != 3 || session.Document.Blocks[1].Type != markdowndoc.BlockCustom {
		t.Fatalf("expected UndoDocument to restore BlockCustom document, got %+v", session.Document.Blocks)
	}

	session.FocusCustomBlock(1)
	if session.FocusedCustomBlock != 1 {
		t.Fatalf("FocusedCustomBlock = %d, want 1", session.FocusedCustomBlock)
	}
	session.DeleteCustomBlock(1)
	if session.FocusedCustomBlock != -1 {
		t.Fatalf("expected FocusedCustomBlock=-1 after delete, got %d", session.FocusedCustomBlock)
	}
	for _, b := range session.Document.Blocks {
		if b.Type == markdowndoc.BlockCustom {
			t.Fatalf("expected BlockCustom deleted, got %+v", session.Document.Blocks)
		}
	}
	if !session.UndoDocument() || session.FocusedCustomBlock != 1 || session.Document.Blocks[1].Type != markdowndoc.BlockCustom {
		t.Fatalf("expected BlockCustom and focus restored on undo, got blocks=%+v focus=%d", session.Document.Blocks, session.FocusedCustomBlock)
	}

	// Source-mode round-trip preserves BlockCustom when EnableCustomBlocks is set.
	session.ToggleMarkdownView()
	if got := session.Editor.Text(); got != "\n```wox-block:callout-0\ncallout text\n```\n" {
		t.Fatalf("source markdown = %q", got)
	}
	session.ToggleMarkdownView()
	if len(session.Document.Blocks) != 3 || session.Document.Blocks[1].Type != markdowndoc.BlockCustom || session.Document.Blocks[1].Custom.Key != "callout-0" {
		t.Fatalf("round-trip blocks = %+v", session.Document.Blocks)
	}
}
