package markdowneditor

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/markdowndoc"

	"github.com/google/uuid"
)

// markdownUndoEntry restores the document, caret, and whole-document selection that belonged to it.
type markdownUndoEntry struct {
	Document         markdowndoc.Document
	Selection        woxui.TextSelection
	segment          woxcomponent.MarkdownDocumentSegment
	tableBlock       int
	imageBlock       int
	fileBlock        int
	customBlock      int
	DocumentSelected bool
}

// Session owns document changes, selection, projection, and undo history.
// It has no window, service, or timer dependency; effects are supplied by its host.
type Session struct {
	Editor             *woxwidget.TextEditingController
	EditorFocus        *woxwidget.FocusNode
	RequestTextFocus   bool
	ReadOnly           bool
	EnableCustomBlocks bool
	CustomLinkSchemes  []string
	LinkStyles         []woxcomponent.MarkdownLinkStyle
	HydrateImages      func(markdowndoc.Document)
	Document           markdowndoc.Document
	RichRuns           []woxcomponent.MarkdownTextRun
	BlockRanges        []woxcomponent.MarkdownBlockRange
	Selection          woxui.TextSelection
	FocusedTableBlock  int
	FocusedTableRow    int
	FocusedTableCol    int
	FocusedImageBlock  int
	FocusedFileBlock   int
	FocusedCustomBlock int
	DocumentSelected   bool
	MarkdownView       bool
	RevealEditorCaret  bool
	ActiveTextSegment  woxcomponent.MarkdownDocumentSegment

	Zoom            float32
	undoDocuments   []markdownUndoEntry
	redoDocuments   []markdownUndoEntry
	lastTextEdit    time.Time
	TaskReorderFrom int
	TaskReorderTo   int
	TaskHover       int
	ControlTheme    func() woxcomponent.ControlTheme
	OnChanged       func()
	OnInvalidate    func()
	RevealCaret     func()
	MapVisualCaret  func(string, int, []woxcomponent.TextFieldRichRun, string, []woxcomponent.TextFieldRichRun) (int, bool)
}

// NewSession can be used without a native window or persistence service.
func NewSession() *Session {
	return &Session{
		Editor: woxwidget.NewTextEditingController(""), EditorFocus: woxwidget.NewFocusNode(),
		Zoom: 1, FocusedTableBlock: -1, FocusedImageBlock: -1, FocusedFileBlock: -1, FocusedCustomBlock: -1,
		TaskReorderFrom: -1, TaskReorderTo: -1, TaskHover: -1,
		ControlTheme: func() woxcomponent.ControlTheme { return woxcomponent.ControlTheme{} },
	}
}

// edited is the single notification point for document mutations and save retries.
func (c *Session) edited() {
	if c.OnChanged != nil {
		c.OnChanged()
	}
	c.invalidate()
}

func (c *Session) invalidate() {
	if c.OnInvalidate != nil {
		c.OnInvalidate()
	}
}

// visualCaret lets a window refine semantic caret mapping using its text metrics.
func (c *Session) visualCaret(source string, offset int, sourceRuns []woxcomponent.TextFieldRichRun, dest string, destRuns []woxcomponent.TextFieldRichRun) (int, bool) {
	if c.MapVisualCaret == nil {
		return 0, false
	}
	return c.MapVisualCaret(source, offset, sourceRuns, dest, destRuns)
}

// load resets document-local selection and history when switching records.
func (c *Session) Load(document markdowndoc.Document) {
	c.Document = markdowndoc.EnsureNoteImageEditGaps(document)
	if c.HydrateImages != nil {
		c.HydrateImages(c.Document)
	}
	c.ActiveTextSegment = woxcomponent.MarkdownDocumentSegment{}
	c.FocusedTableBlock = -1
	c.FocusedImageBlock = -1
	c.FocusedFileBlock = -1
	c.FocusedCustomBlock = -1
	c.DocumentSelected = false
	c.TaskReorderFrom, c.TaskReorderTo, c.TaskHover = -1, -1, -1
	if c.MarkdownView {
		c.Editor.SetText(markdowndoc.ToMarkdown(c.Document), false)
		c.RichRuns, c.BlockRanges = nil, nil
	} else {
		value, runs, ranges := c.ProjectActiveText()
		c.RichRuns, c.BlockRanges = runs, ranges
		c.Editor.SetText(value, false)
	}
	c.Selection = c.Editor.State().Selection

	c.undoDocuments, c.redoDocuments = nil, nil
	c.lastTextEdit = time.Time{}
}

func (c *Session) EditorStyle() woxui.TextStyle {
	return woxui.TextStyle{Size: 14 * c.Zoom, Family: woxui.FontFamilyUI}
}

// onEditorChanged converts the plain backing value into rich blocks and schedules persistence.
func (c *Session) OnEditorChanged(value string) {
	c.OnSegmentChanged(c.ActiveTextSegment.Start, value)
}

func (c *Session) OnSegmentChanged(segmentStart int, value string) {
	previous := c.Document
	c.RememberDocumentUndo(previous, time.Since(c.lastTextEdit) < 750*time.Millisecond)
	c.lastTextEdit = time.Now()
	segment := woxcomponent.MarkdownSegmentAtBlock(previous, segmentStart)
	if c.DocumentSelected {
		// The active field only holds one run; replace the whole document so typing after
		// select-all does not leave images and later paragraphs behind.
		c.DocumentSelected = false
		c.Document = markdowndoc.EnsureNoteImageEditGaps(woxcomponent.DocumentFromEditor(value, markdowndoc.Document{}))
	} else {
		parsed := woxcomponent.DocumentFromEditor(value, woxcomponent.MarkdownSegmentDocument(previous, segment))
		c.Document = woxcomponent.ReplaceMarkdownSegment(previous, segment, parsed.Blocks)
	}
	projected, runs, ranges := c.ProjectActiveText()
	c.RichRuns, c.BlockRanges = runs, ranges
	// SetText always moves the caret to the end. Keep the live editor selection
	// when the projection already matches, and restore it after a rewrite.
	if segment.Start == c.ActiveTextSegment.Start && projected != value {
		state := c.Editor.State()
		delta := utf8.RuneCountInString(value) - utf8.RuneCountInString(projected)
		c.Editor.SetText(projected, false)
		c.Editor.SetSelection(max(0, state.Selection.Anchor-delta), max(0, state.Selection.Focus-delta))
	}
	c.Selection = c.Editor.State().Selection
	c.edited()
}

func (c *Session) ProjectActiveText() (string, []woxcomponent.MarkdownTextRun, []woxcomponent.MarkdownBlockRange) {
	// Loaded, pasted, or edited documents can end in a table without a field for typing below it.
	if count := len(c.Document.Blocks); count > 0 && c.Document.Blocks[count-1].IsStructural() {
		c.Document.Blocks = append(c.Document.Blocks, markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph})
	}
	c.ActiveTextSegment = c.resolveActiveTextSegment()
	return woxcomponent.ProjectMarkdownSegmentWithOptions(c.Document, c.ActiveTextSegment, c.EditorStyle(), c.ControlTheme(), woxcomponent.MarkdownProjectionOptions{
		CustomLinkSchemes: c.CustomLinkSchemes,
		LinkStyles:        c.LinkStyles,
	})
}

// resolveActiveTextSegment keeps the caret in the text run the user last entered.
func (c *Session) resolveActiveTextSegment() woxcomponent.MarkdownDocumentSegment {
	if c.ActiveTextSegment.End > c.ActiveTextSegment.Start && !c.ActiveTextSegment.Structural() {
		resolved := woxcomponent.MarkdownSegmentAtBlock(c.Document, c.ActiveTextSegment.Start)
		if !resolved.Structural() {
			return resolved
		}
	}
	return c.preferredTextSegment()
}

func (c *Session) firstTextSegment() woxcomponent.MarkdownDocumentSegment {
	for _, segment := range woxcomponent.MarkdownDocumentSegments(c.Document) {
		if !segment.Structural() {
			return segment
		}
	}
	return woxcomponent.MarkdownDocumentSegment{Start: 0, End: len(c.Document.Blocks)}
}

func (c *Session) lastTextSegment() woxcomponent.MarkdownDocumentSegment {
	found := c.firstTextSegment()
	for _, segment := range woxcomponent.MarkdownDocumentSegments(c.Document) {
		if !segment.Structural() {
			found = segment
		}
	}
	return found
}

// preferredTextSegment puts the caret below a leading image or file so the large empty editor area is editable.
func (c *Session) preferredTextSegment() woxcomponent.MarkdownDocumentSegment {
	first := c.firstTextSegment()
	if first.End < len(c.Document.Blocks) && (c.Document.Blocks[first.End].Type == markdowndoc.BlockImage || c.Document.Blocks[first.End].Type == markdowndoc.BlockFile || c.Document.Blocks[first.End].Type == markdowndoc.BlockCustom) && woxcomponent.MarkdownSegmentIsEmpty(c.Document, first) {
		return c.lastTextSegment()
	}
	return first
}

// ToggleMarkdownView switches between the rich preview and raw Markdown source.
func (c *Session) ToggleMarkdownView() {
	selection := c.Editor.State().Selection
	source := c.Editor.Text()
	sourceRuns := woxcomponent.MarkdownFieldRuns(c.RichRuns)
	if c.MarkdownView {
		c.ApplyMarkdownToDocument()
		c.MarkdownView = false
		mapped := markdowndoc.MapMarkdown(c.Document)
		anchor := alignMarkdownOffset(source, mapped.Markdown, selection.Anchor)
		focus := alignMarkdownOffset(source, mapped.Markdown, selection.Focus)
		block, imageBlock, fileBlock, customBlock, tableBlock, textOff := markdownCaretTarget(c.Document, mapped, focus)
		anchorBlock, _, _, _, _, textOffAnchor := markdownCaretTarget(c.Document, mapped, anchor)
		c.FocusedImageBlock = imageBlock
		c.FocusedFileBlock = fileBlock
		c.FocusedCustomBlock = customBlock
		c.FocusedTableBlock = tableBlock
		c.ActiveTextSegment = markdownSegmentForCaretBlock(c.Document, block)
		value, runs, ranges := c.ProjectActiveText()
		c.RichRuns, c.BlockRanges = runs, ranges
		c.Editor.SetText(value, false)
		next := woxui.TextSelection{
			Anchor: markdownPreviewOffsetForBlock(c.BlockRanges, anchorBlock, textOffAnchor),
			Focus:  markdownPreviewOffsetForBlock(c.BlockRanges, block, textOff),
		}
		if visual, ok := c.visualCaret(source, selection.Focus, sourceRuns, value, woxcomponent.MarkdownFieldRuns(runs)); ok {
			next = woxui.TextSelection{Anchor: visual, Focus: visual}
		}
		c.setEditorSelection(next, utf8.RuneCountInString(value))
	} else {
		mapped := markdowndoc.MapMarkdown(c.Document)
		next := markdownPreviewSelectionToMarkdown(c.Document, c.BlockRanges, selection, c.FocusedImageBlock, c.FocusedFileBlock, c.FocusedCustomBlock, c.FocusedTableBlock, mapped)
		c.MarkdownView = true
		c.FocusedTableBlock = -1
		c.FocusedImageBlock = -1
		c.FocusedFileBlock = -1
		c.FocusedCustomBlock = -1
		c.Editor.SetText(mapped.Markdown, false)
		if visual, ok := c.visualCaret(source, selection.Focus, sourceRuns, mapped.Markdown, nil); ok {
			next = woxui.TextSelection{Anchor: visual, Focus: visual}
		}
		c.setEditorSelection(next, utf8.RuneCountInString(mapped.Markdown))
	}
	if c.DocumentSelected {
		c.Editor.SelectAll()
		c.Selection = c.Editor.State().Selection
		if c.MarkdownView {
			c.DocumentSelected = false
		}
	}
	c.RevealEditorCaret = true
	if c.EditorFocus != nil {
		c.EditorFocus.RequestFocus()
	}
	if c.RevealCaret != nil {
		c.RevealCaret()
	}
	c.invalidate()
}

// applyMarkdownToDocument parses the raw source editor into the durable document.
func (c *Session) ApplyMarkdownToDocument() {
	if !c.MarkdownView {
		return
	}
	c.Document = markdowndoc.NormalizeDocument(markdowndoc.ParseMarkdownWithOptions(c.Editor.Text(), markdowndoc.ParseOptions{
		EnableCustomBlocks: c.EnableCustomBlocks,
	}))
	if c.HydrateImages != nil {
		c.HydrateImages(c.Document)
	}
}

// onMarkdownChanged keeps the durable document in sync while the source editor is open.
func (c *Session) OnMarkdownChanged(value string) {
	c.RememberDocumentUndo(c.Document, time.Since(c.lastTextEdit) < 750*time.Millisecond)
	c.lastTextEdit = time.Now()
	c.Document = markdowndoc.NormalizeDocument(markdowndoc.ParseMarkdown(value))
	c.edited()
}

// FocusImage selects one attachment so its action bar can appear.
func (c *Session) FocusImage(block int) {
	c.DocumentSelected = false
	c.FocusedImageBlock = block
	c.FocusedFileBlock = -1
	c.FocusedCustomBlock = -1
	c.FocusedTableBlock = -1
	c.invalidate()
}

// FocusFile selects one file attachment card.
func (c *Session) FocusFile(block int) {
	c.DocumentSelected = false
	c.FocusedFileBlock = block
	c.FocusedImageBlock = -1
	c.FocusedCustomBlock = -1
	c.FocusedTableBlock = -1
	c.invalidate()
}

// FocusCustomBlock selects one custom block slot (for example a missing-slot fallback card).
func (c *Session) FocusCustomBlock(block int) {
	c.DocumentSelected = false
	c.FocusedCustomBlock = block
	c.FocusedImageBlock = -1
	c.FocusedFileBlock = -1
	c.FocusedTableBlock = -1
	c.invalidate()
}

// LeaveCustomBlock moves the caret into the paragraph before or after the focused custom block.
func (c *Session) LeaveCustomBlock(block int, after bool) {
	c.FocusTextBesideImage(block, after)
}

// LeaveFile moves the caret into the paragraph before or after the focused file card.
func (c *Session) LeaveFile(block int, after bool) {
	c.FocusTextBesideImage(block, after)
}

// focusTextBesideImage puts the caret in the paragraph before or after the selected image.
func (c *Session) FocusTextBesideImage(block int, after bool) {
	id := ""
	if block >= 0 && block < len(c.Document.Blocks) {
		id = c.Document.Blocks[block].ID
	}
	c.Document = markdowndoc.EnsureNoteImageEditGaps(c.Document)
	if id != "" {
		for index, item := range c.Document.Blocks {
			if item.ID == id {
				block = index
				break
			}
		}
	}
	target := block
	if after {
		target = min(block+1, len(c.Document.Blocks)-1)
	} else if block > 0 {
		target = block - 1
	} else {
		target = 0
	}
	c.BindActiveText(target, !after)
	// The shared FocusNode still belongs to the previous segment until the next build.
	// Let the target field request focus after it has attached that node.
	c.RequestTextFocus = true
}

// focusNoteText moves editing into a text run after the user taps it.
func (c *Session) FocusText(segmentStart int) {
	if c.FocusedImageBlock < 0 && c.FocusedFileBlock < 0 && c.FocusedCustomBlock < 0 && c.FocusedTableBlock < 0 && c.ActiveTextSegment.Start == segmentStart && (c.EditorFocus == nil || c.EditorFocus.HasFocus()) {
		return
	}
	c.BindActiveText(segmentStart, true)
}

// bindActiveText projects a text run without requesting focus through the previous segment's attachment.
func (c *Session) BindActiveText(segmentStart int, caretAtEnd bool) {
	c.DocumentSelected = false
	c.FocusedImageBlock = -1
	c.FocusedFileBlock = -1
	c.FocusedCustomBlock = -1
	c.FocusedTableBlock = -1
	c.ActiveTextSegment = woxcomponent.MarkdownSegmentAtBlock(c.Document, segmentStart)
	if c.ActiveTextSegment.Structural() {
		c.ActiveTextSegment = c.preferredTextSegment()
	}
	value, runs, ranges := woxcomponent.ProjectMarkdownSegmentWithOptions(c.Document, c.ActiveTextSegment, c.EditorStyle(), c.ControlTheme(), woxcomponent.MarkdownProjectionOptions{
		CustomLinkSchemes: c.CustomLinkSchemes,
		LinkStyles:        c.LinkStyles,
	})
	c.RichRuns, c.BlockRanges = runs, ranges
	c.Editor.SetText(value, false)
	if caretAtEnd {
		end := utf8.RuneCountInString(value)
		c.Editor.SetSelection(end, end)
	} else {
		c.Editor.SetSelection(0, 0)
	}
	c.Selection = c.Editor.State().Selection
	c.invalidate()
}

// scaleImage changes display width while preserving the image's aspect ratio.
func (c *Session) ScaleImage(block, delta int) {
	if block < 0 || block >= len(c.Document.Blocks) || c.Document.Blocks[block].Image == nil {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	updated := woxcomponent.CloneMarkdownDocument(c.Document)
	updated.Blocks[block].Image.Scale = markdowndoc.AdjustNoteImageScale(updated.Blocks[block].Image.Scale, delta)
	c.Document = updated
	c.FocusedImageBlock = block
	c.edited()
}

// DeleteImage removes the focused attachment block from the document.
func (c *Session) DeleteImage(block int) {
	if block < 0 || block >= len(c.Document.Blocks) || c.Document.Blocks[block].Type != markdowndoc.BlockImage {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = woxcomponent.DeleteMarkdownImage(c.Document, block)
	c.FocusedImageBlock = -1
	c.Reproject(false)
}

// DeleteFile removes the focused file attachment card from the document.
func (c *Session) DeleteFile(block int) {
	if block < 0 || block >= len(c.Document.Blocks) || c.Document.Blocks[block].Type != markdowndoc.BlockFile {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = woxcomponent.DeleteMarkdownFile(c.Document, block)
	c.FocusedFileBlock = -1
	c.Reproject(false)
}

// DeleteCustomBlock removes the focused custom block slot from the document.
func (c *Session) DeleteCustomBlock(block int) {
	if block < 0 || block >= len(c.Document.Blocks) || c.Document.Blocks[block].Type != markdowndoc.BlockCustom {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = woxcomponent.DeleteMarkdownCustomBlock(c.Document, block)
	c.FocusedCustomBlock = -1
	c.Reproject(false)
}

// OnEditorSelectionChanged stores the live caret and drops a whole-document selection when it shrinks.
func (c *Session) OnEditorSelectionChanged(selection woxui.TextSelection) {
	if selection == c.Selection {
		return
	}
	c.Selection = selection
	c.FocusedTableBlock = -1
	c.FocusedImageBlock = -1
	c.FocusedFileBlock = -1
	c.FocusedCustomBlock = -1
	if c.DocumentSelected && !c.editorHasFullSelection() {
		c.DocumentSelected = false
	}
	c.invalidate()
}

// selectEntireDocument selects every block so Ctrl+A is not stopped by an image or table.
func (c *Session) SelectEntireDocument() bool {
	if c.MarkdownView || !markdownDocumentHasStructuralBlocks(c.Document) {
		return false
	}
	c.DocumentSelected = true
	c.FocusedImageBlock = -1
	c.FocusedFileBlock = -1
	c.FocusedCustomBlock = -1
	c.FocusedTableBlock = -1
	if c.EditorFocus != nil {
		c.EditorFocus.RequestFocus()
	}
	c.Editor.SelectAll()
	c.Selection = c.Editor.State().Selection
	c.invalidate()
	return true
}

// ClearDocumentSelection deletes a whole-document selection, including images and tables.
func (c *Session) ClearDocumentSelection() bool {
	if !c.DocumentSelected || c.ReadOnly {
		return false
	}
	return c.replaceSelectedDocument(markdowndoc.EmptyDocument())
}

// replaceSelectedDocument swaps the current document for pasted or cleared content.
func (c *Session) replaceSelectedDocument(next markdowndoc.Document) bool {
	c.RememberDocumentUndo(c.Document, false)
	c.DocumentSelected = false
	c.FocusedImageBlock = -1
	c.FocusedFileBlock = -1
	c.FocusedCustomBlock = -1
	c.FocusedTableBlock = -1
	c.Document = markdowndoc.EnsureNoteImageEditGaps(markdowndoc.NormalizeDocument(next))
	if c.HydrateImages != nil {
		c.HydrateImages(c.Document)
	}
	c.ActiveTextSegment = woxcomponent.MarkdownDocumentSegment{}
	if c.MarkdownView {
		c.Editor.SetText(markdowndoc.ToMarkdown(c.Document), false)
		c.Selection = c.Editor.State().Selection
		c.edited()
		return true
	}
	c.Reproject(true)
	return true
}

func (c *Session) editorHasFullSelection() bool {
	state := c.Editor.State()
	limit := utf8.RuneCountInString(state.Text)
	if limit == 0 {
		return true
	}
	return !state.Selection.Collapsed() && state.Selection.Start() == 0 && state.Selection.End() == limit
}

func markdownDocumentHasStructuralBlocks(document markdowndoc.Document) bool {
	for _, block := range document.Blocks {
		if block.IsStructural() {
			return true
		}
	}
	return false
}

// continueBlock applies Enter directly to the block model before the plain text field inserts a newline.
func (c *Session) ContinueBlock() bool {
	if c.ReadOnly {
		return false
	}
	document, block, handled := woxcomponent.ContinueMarkdownBlock(c.Document, c.BlockRanges, c.Editor.State().Selection)
	if !handled {
		return false
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = document
	c.Reproject(false)
	// document block numbers are not slice indexes after an image or table splits the editor.
	c.Editor.SetCaret(woxcomponent.MarkdownRangeForBlock(c.BlockRanges, block).TextStart)
	c.Selection = c.Editor.State().Selection
	c.invalidate()
	return true
}

func (c *Session) ChangeListIndent(delta int) bool {
	if c.ReadOnly {
		return false
	}
	selection := c.Editor.State().Selection
	document, block, changed, handled := woxcomponent.AdjustMarkdownListIndent(c.Document, c.BlockRanges, selection, delta)
	if !handled || !changed {
		return handled
	}
	oldTextStart := woxcomponent.MarkdownRangeForBlock(c.BlockRanges, block).TextStart
	c.RememberDocumentUndo(c.Document, false)
	c.Document = document
	c.Reproject(false)
	shift := woxcomponent.MarkdownRangeForBlock(c.BlockRanges, block).TextStart - oldTextStart
	c.Editor.SetCaret(selection.Focus + shift)
	c.Selection = c.Editor.State().Selection
	c.invalidate()
	return true
}

func (c *Session) ToggleInline(kind string) {
	if c.ReadOnly {
		return
	}
	if c.FocusedTableBlock >= 0 {
		c.RememberDocumentUndo(c.Document, false)
		c.Document = woxcomponent.ToggleMarkdownTableInline(c.Document, c.FocusedTableBlock, c.FocusedTableRow, c.FocusedTableCol, kind, "")
		c.Reproject(false)
		return
	}
	if c.Selection.Collapsed() {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = woxcomponent.ToggleMarkdownInline(c.Document, c.BlockRanges, c.Selection, kind, "")
	c.Reproject(false)
}

func (c *Session) SetBlock(blockType markdowndoc.BlockType) {
	if c.ReadOnly || len(c.Document.Blocks) == 0 || c.FocusedTableBlock >= 0 {
		return
	}
	index := woxcomponent.MarkdownBlockAt(c.BlockRanges, c.Selection.Focus)
	if index >= 0 && index < len(c.Document.Blocks) && c.Document.Blocks[index].Type != markdowndoc.BlockTable {
		c.RememberDocumentUndo(c.Document, false)
		c.Document.Blocks[index].Type = blockType
		if blockType != markdowndoc.BlockTask {
			c.Document.Blocks[index].Checked = false
		}
		if blockType != markdowndoc.BlockBullet && blockType != markdowndoc.BlockOrdered && blockType != markdowndoc.BlockTask {
			c.Document.Blocks[index].Indent = 0
		}
		c.Document.Blocks[index].Table = nil
		c.Reproject(false)
	}
}

func (c *Session) InsertTable() {
	if c.ReadOnly {
		return
	}
	c.RememberDocumentUndo(c.Document, false)
	document, index := woxcomponent.InsertMarkdownTable(c.Document, c.BlockRanges, c.Selection)
	c.Document = document
	c.FocusedTableBlock, c.FocusedTableRow, c.FocusedTableCol = index, 0, 0
	c.Reproject(false)
}

func (c *Session) CycleBlock() {
	if len(c.Document.Blocks) == 0 || c.FocusedTableBlock >= 0 {
		return
	}
	index := woxcomponent.MarkdownBlockAt(c.BlockRanges, c.Selection.Focus)
	if index < 0 || index >= len(c.Document.Blocks) {
		return
	}
	sequence := []markdowndoc.BlockType{markdowndoc.BlockParagraph, markdowndoc.BlockHeading1, markdowndoc.BlockHeading2, markdowndoc.BlockHeading3, markdowndoc.BlockCode}
	current := slices.Index(sequence, c.Document.Blocks[index].Type)
	c.SetBlock(sequence[(current+1)%len(sequence)])
}

func (c *Session) ToggleTask() {
	if len(c.Document.Blocks) == 0 {
		return
	}
	c.ToggleTaskBlock(woxcomponent.MarkdownBlockAt(c.BlockRanges, c.Selection.Focus))
}

// appendParagraphBelowText lets blank-space clicks leave a formatted block without changing Enter's continuation rules.
func (c *Session) AppendParagraphBelowText() bool {
	if c.ReadOnly || len(c.Document.Blocks) == 0 {
		return false
	}
	if last := c.Document.Blocks[len(c.Document.Blocks)-1]; last.Type == markdowndoc.BlockParagraph && last.Text == "" {
		return false
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document.Blocks = append(c.Document.Blocks, markdowndoc.Block{ID: uuid.NewString(), Type: markdowndoc.BlockParagraph})
	c.Reproject(false)
	c.Editor.SetCaret(utf8.RuneCountInString(c.Editor.Text()))
	c.Selection = c.Editor.State().Selection
	return true
}

// editorCursorAt distinguishes links and task markers from ordinary editable text.
func (c *Session) EditorCursorAt(offset int) woxui.PointerCursor {
	if _, ok := woxcomponent.MarkdownTaskAtOffset(c.Document, c.BlockRanges, offset); ok {
		return woxui.PointerCursorHand
	}
	var link string
	if len(c.CustomLinkSchemes) > 0 || len(c.LinkStyles) > 0 {
		link = woxcomponent.MarkdownInteractiveLinkAtOffset(c.Document, c.BlockRanges, offset, woxcomponent.MarkdownProjectionOptions{
			CustomLinkSchemes: c.CustomLinkSchemes,
			LinkStyles:        c.LinkStyles,
		})
	} else {
		link = woxcomponent.MarkdownLinkAtOffset(c.Document, c.BlockRanges, offset)
	}
	if link != "" {
		return woxui.PointerCursorHand
	}
	if woxcomponent.MarkdownDividerAtOffset(c.Document, c.BlockRanges, offset) {
		return woxui.PointerCursorDefault
	}
	return woxui.PointerCursorText
}

// hoverTask reveals the left-gutter handle for the checklist item under the pointer.
func (c *Session) HoverTask(block int) {
	if c.TaskHover == block {
		return
	}
	c.TaskHover = block
	c.invalidate()
}

// startTaskReorder begins a checklist drag without rewriting the document until drop.
func (c *Session) StartTaskReorder(block int) {
	if c.ReadOnly || block < 0 || block >= len(c.Document.Blocks) || c.Document.Blocks[block].Type != markdowndoc.BlockTask {
		return
	}
	c.TaskReorderFrom, c.TaskReorderTo = block, block
}

// endTaskReorder commits the pending checklist move.
func (c *Session) EndTaskReorder() {
	from, dest := c.TaskReorderFrom, c.TaskReorderTo
	c.TaskReorderFrom, c.TaskReorderTo = -1, -1
	if from < 0 {
		return
	}
	c.applyTaskMove(from, dest)
}

// nudgeTaskBlock moves the caret's checklist item one slot with Alt+Arrow.
func (c *Session) NudgeTaskBlock(delta int) bool {
	index := woxcomponent.MarkdownTaskAtCaret(c.Document, c.BlockRanges, c.Selection)
	if index < 0 || c.ReadOnly {
		return false
	}
	dest := woxcomponent.MarkdownTaskNudgeDest(c.Document, index, delta)
	return c.applyTaskMove(index, dest)
}

// applyTaskMove writes one checklist reorder through the shared undo and save path.
func (c *Session) applyTaskMove(from, dest int) bool {
	updated, next := woxcomponent.MoveMarkdownTaskGroup(c.Document, from, dest)
	if next == from && markdownDocumentsEqual(updated, c.Document) {
		c.invalidate()
		return false
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document = updated
	c.Reproject(false)
	c.focusMarkdownBlock(next)
	return true
}

// focusMarkdownBlock puts the caret on the moved task so the handle stays on that item.
func (c *Session) focusMarkdownBlock(index int) {
	for _, blockRange := range c.BlockRanges {
		if blockRange.Block == index {
			c.Editor.SetCaret(blockRange.TextStart)
			c.Selection = c.Editor.State().Selection
			return
		}
	}
}

func markdownDocumentsEqual(left, right markdowndoc.Document) bool {
	if len(left.Blocks) != len(right.Blocks) {
		return false
	}
	for index := range left.Blocks {
		if left.Blocks[index].ID != right.Blocks[index].ID {
			return false
		}
	}
	return true
}

// toggleTaskBlock updates one task through the same undo and autosave path as keyboard formatting.
func (c *Session) ToggleTaskBlock(index int) bool {
	if c.ReadOnly || index < 0 || index >= len(c.Document.Blocks) || c.Document.Blocks[index].Type != markdowndoc.BlockTask {
		return false
	}
	c.RememberDocumentUndo(c.Document, false)
	c.Document.Blocks[index].Checked = !c.Document.Blocks[index].Checked
	c.Reproject(false)
	return true
}

// reproject updates visible rich runs after a document-level formatting change.
func (c *Session) Reproject(resetSelection bool) {
	state := c.Editor.State()
	value, runs, ranges := c.ProjectActiveText()
	c.RichRuns, c.BlockRanges = runs, ranges
	if value != state.Text {
		c.Editor.SetText(value, false)
		if !resetSelection {
			c.Editor.SetSelection(min(state.Selection.Anchor, utf8.RuneCountInString(value)), min(state.Selection.Focus, utf8.RuneCountInString(value)))
		}
	}
	c.Selection = c.Editor.State().Selection
	c.edited()
}

func (c *Session) PasteDocument(value string) bool {
	pasted := markdowndoc.ParseClipboard(value)
	if !markdownClipboardHasStructure(pasted) {
		return false
	}
	return c.InsertPastedDocument(pasted)
}

// insertPastedDocument places structured clipboard blocks at the caret or table focus.
func (c *Session) InsertPastedDocument(pasted markdowndoc.Document) bool {
	if len(pasted.Blocks) == 0 {
		return false
	}
	if c.DocumentSelected {
		return c.replaceSelectedDocument(pasted)
	}
	c.RememberDocumentUndo(c.Document, false)
	index := 0
	if c.FocusedTableBlock >= 0 {
		index = c.FocusedTableBlock
	} else if len(c.BlockRanges) > 0 {
		index = woxcomponent.MarkdownBlockAt(c.BlockRanges, c.Selection.Focus)
	}
	insertAt := index + 1
	if index < 0 || index >= len(c.Document.Blocks) {
		insertAt = len(c.Document.Blocks)
		c.Document.Blocks = append(c.Document.Blocks, pasted.Blocks...)
	} else if c.Document.Blocks[index].Type == markdowndoc.BlockParagraph && strings.TrimSpace(c.Document.Blocks[index].Text) == "" {
		insertAt = index
		c.Document.Blocks = slices.Replace(c.Document.Blocks, index, index+1, pasted.Blocks...)
	} else {
		c.Document.Blocks = slices.Insert(c.Document.Blocks, index+1, pasted.Blocks...)
	}
	c.FocusedImageBlock = -1
	c.FocusedFileBlock = -1
	c.FocusedCustomBlock = -1
	if pasted.Blocks[0].Type == markdowndoc.BlockTable {
		c.FocusedTableBlock, c.FocusedTableRow, c.FocusedTableCol = index+1, 0, 0
		if index < len(c.Document.Blocks) && c.Document.Blocks[index].Type == markdowndoc.BlockTable && strings.TrimSpace(c.Document.Blocks[index].Text) == "" {
			c.FocusedTableBlock = index
		}
	} else {
		for offset, block := range pasted.Blocks {
			if block.Type == markdowndoc.BlockImage {
				c.FocusedTableBlock = -1
				c.FocusedImageBlock = insertAt + offset
				break
			}
			if block.Type == markdowndoc.BlockFile {
				c.FocusedTableBlock = -1
				c.FocusedFileBlock = insertAt + offset
				break
			}
			if block.Type == markdowndoc.BlockCustom {
				c.FocusedTableBlock = -1
				c.FocusedCustomBlock = insertAt + offset
				break
			}
		}
	}
	if c.MarkdownView {
		c.Editor.SetText(markdowndoc.ToMarkdown(c.Document), false)
		c.Selection = c.Editor.State().Selection
		c.edited()
		return true
	}
	c.Reproject(false)
	return true
}

func markdownClipboardHasStructure(document markdowndoc.Document) bool {
	if len(document.Blocks) != 1 {
		return true
	}
	return document.Blocks[0].Type == markdowndoc.BlockTable || document.Blocks[0].Type == markdowndoc.BlockImage || document.Blocks[0].Type == markdowndoc.BlockFile || document.Blocks[0].Type == markdowndoc.BlockCustom
}
