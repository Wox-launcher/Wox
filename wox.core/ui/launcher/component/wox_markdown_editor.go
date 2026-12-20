package component

import (
	"fmt"
	"slices"
	"strings"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/markdowndoc"
)

const markdownEditorSegmentGap = float32(10)

// MarkdownEditorProps describes the editable Markdown document surface.
type MarkdownEditorProps struct {
	FindReveal            bool
	FindQuery             string
	FindTarget            *MarkdownFindTarget
	EdgeFade              float32
	ID                    string
	Document              markdowndoc.Document
	Width                 float32
	Height                float32
	Padding               woxwidget.Insets
	Style                 woxui.TextStyle
	LineHeight            float32
	Zoom                  float32
	TextColor             woxui.Color
	Theme                 ControlTheme
	Window                *woxui.Window
	ReadOnly              bool
	Autofocus             bool
	Controller            *woxwidget.TextEditingController
	FocusNode             *woxwidget.FocusNode
	Focused               bool
	Selection             woxui.TextSelection
	Label                 string
	OnChanged             func(segmentStart int, value string)
	OnSelectionChanged    func(woxui.TextSelection)
	OnTapOffset           func(int) bool
	OnTapBelowText        func() bool
	CursorAtOffset        func(int) woxui.PointerCursor
	OnKey                 func(woxui.KeyEvent) bool
	OnUndo                func() bool
	OnRedo                func() bool
	OnPaste               func(string) bool
	TransformPaste        func(string) string
	OnTableChange         func(block int, table markdowndoc.Table)
	OnTableFocus          func(block, row, column int)
	OnTableKey            func(block, row, column int, event woxui.KeyEvent) bool
	OnTablePaste          func(block, row, column int, value string) bool
	OnTableInsertRow      func(block int)
	OnTableInsertColumn   func(block int)
	OnTableDeleteRow      func(block int)
	OnTableDeleteColumn   func(block int)
	OnTableDelete         func(block int)
	OnTableActionHover    func(inside bool, label string, bounds woxui.Rect)
	OnDeleteEmptySegment  func(segmentStart int) bool
	TableActionLabels     MarkdownTableActionLabels
	FocusedTableBlock     int
	FocusedTableRow       int
	FocusedTableCol       int
	ResolveImage          func(markdowndoc.Image) *woxui.Image
	ImageDownloading      func(markdowndoc.Image) bool
	DownloadingImageLabel string
	ReleaseImage          func(markdowndoc.Image)
	MissingImageLabel     string
	ActiveSegmentStart    int
	FocusedImageBlock     int
	OnImageFocus          func(block int)
	OnImageLeave          func(block int, after bool)
	OnImageScale          func(block, delta int)
	OnImageDelete         func(block int)
	OnImageActionHover    func(inside bool, label string, bounds woxui.Rect)
	FocusedFileBlock      int
	FileLocal             func(markdowndoc.File) bool
	FileCloudLabel        string
	OnFileFocus           func(block int)
	OnFileLeave           func(block int, after bool)
	OnFileOpen            func(block int)
	OnFileReveal          func(block int)
	OnFileDelete          func(block int)
	OnFileActionHover     func(inside bool, label string, bounds woxui.Rect)
	FileActionLabels      MarkdownFileActionLabels
	OnTextFocus           func(segmentStart int)
	ImageActionLabels     MarkdownImageActionLabels
	ReorderTaskLabel      string
	ReorderingTask        int
	HoveredTask           int
	ReorderDest           int
	OnHoverTask           func(block int)
	OnReorderTaskStart    func(block int)
	OnReorderTaskDrag     func(block int, contentY float32)
	OnReorderTaskEnd      func()
	// RevealCaret scrolls the document so the text caret is inside the viewport.
	RevealCaret bool
	// DocumentSelected highlights every text run and image because select-all spans structural blocks.
	DocumentSelected       bool
	OnSelectAll            func() bool
	OnCopy                 func() bool
	OnCut                  func() bool
	OnScrollOffset         func(float32)
	OnCaretLayout          func(woxui.Point, float32)
	CustomLinkSchemes      []string
	LinkStyles             []MarkdownLinkStyle
	FocusedCustomBlock     int
	RenderCustomBlock      func(block int, custom markdowndoc.CustomBlock, width float32) woxwidget.Widget
	CustomBlockHeight      func(anchorKey woxwidget.Key, child woxwidget.Widget, width float32) float32
	OnCustomBlockFocus     func(block int)
	OnCustomBlockDelete    func(block int)
	CustomBlockDeleteLabel string
}

// WoxMarkdownEditor renders linear Markdown text segments and structural table and image blocks.
func WoxMarkdownEditor(props MarkdownEditorProps) woxwidget.Widget {
	if props.FocusedTableBlock < 0 {
		props.FocusedTableBlock = -1
	}
	if props.FocusedImageBlock < 0 {
		props.FocusedImageBlock = -1
	}
	if props.FocusedFileBlock < 0 {
		props.FocusedFileBlock = -1
	}
	if props.FocusedCustomBlock < 0 {
		props.FocusedCustomBlock = -1
	}
	if props.ActiveSegmentStart < 0 {
		props.ActiveSegmentStart = -1
	}
	if props.ReorderingTask < 0 {
		props.ReorderingTask = -1
		props.ReorderDest = -1
	}
	if props.HoveredTask < 0 {
		props.HoveredTask = -1
	}
	segments := markdownDocumentSegments(props.Document)
	children := make([]woxwidget.Widget, 0, len(segments))
	textIndex := 0
	contentHeight := float32(0)
	var caretVisible *woxwidget.ScrollRange
	var floatingToolbar woxwidget.Widget
	var floatingAnchorKey woxwidget.Key
	for _, segment := range segments {
		if len(children) > 0 {
			contentHeight += markdownEditorSegmentGap
		}
		if segment.Image {
			block := props.Document.Blocks[segment.Start]
			padding := markdownEditorEdgePadding(props.Padding, len(children) == 0)
			width := max(float32(0), props.Width-props.Padding.Left-props.Padding.Right)
			child, height := markdownEditorImage(props, segment.Start, block, width)
			imageID := block.ID
			if imageID == "" {
				imageID = fmt.Sprintf("%d", segment.Start)
			}
			imageAnchorKey := woxwidget.Key(fmt.Sprintf("%s.image.%s.anchor", props.ID, imageID))
			if props.FocusedImageBlock == segment.Start && !props.DocumentSelected {
				if bar := markdownEditorImageFloatingToolbar(props, segment.Start); bar != nil {
					floatingToolbar = bar
					floatingAnchorKey = imageAnchorKey
				}
			}
			children = append(children, woxwidget.Container{Width: props.Width, Padding: padding, Child: woxwidget.Keyed{Key: imageAnchorKey, Child: child}})
			contentHeight += padding.Top + height
			continue
		}
		if segment.File {
			block := props.Document.Blocks[segment.Start]
			padding := markdownEditorEdgePadding(props.Padding, len(children) == 0)
			width := max(float32(0), props.Width-props.Padding.Left-props.Padding.Right)
			child, height := markdownEditorFile(props, segment.Start, block, width)
			children = append(children, woxwidget.Container{Width: props.Width, Padding: padding, Child: child})
			contentHeight += padding.Top + height
			continue
		}
		if segment.Custom {
			block := props.Document.Blocks[segment.Start]
			custom := markdowndoc.CustomBlock{}
			if block.Custom != nil {
				custom = *block.Custom
			}
			padding := markdownEditorEdgePadding(props.Padding, len(children) == 0)
			width := max(float32(0), props.Width-props.Padding.Left-props.Padding.Right)
			customID := block.ID
			if customID == "" {
				customID = fmt.Sprintf("%d", segment.Start)
			}
			customAnchorKey := woxwidget.Key(fmt.Sprintf("%s.custom.%s", props.ID, customID))
			var rendered woxwidget.Widget
			if props.RenderCustomBlock != nil {
				rendered = props.RenderCustomBlock(segment.Start, custom, width)
			}
			if rendered == nil {
				rendered = markdownEditorCustomFallback(props, segment.Start, custom, customAnchorKey, width)
			} else if props.DocumentSelected || props.FocusedCustomBlock == segment.Start || (props.FindTarget != nil && props.FindTarget.Block == segment.Start) {
				rendered = woxwidget.Container{Width: width, Radius: 6, BorderColor: props.Theme.Focus, BorderWidth: 1.5, Child: rendered}
			} else {
				rendered = woxwidget.Container{Width: width, Child: rendered}
			}
			var height float32
			if props.CustomBlockHeight != nil {
				height = props.CustomBlockHeight(customAnchorKey, rendered, width)
			} else {
				height = woxwidget.MeasureStateless(props.Window, rendered, width).Height
			}
			if target := props.FindTarget; props.FindReveal && target != nil && target.Block == segment.Start {
				top := contentHeight + padding.Top
				caretVisible = &woxwidget.ScrollRange{Start: max(float32(0), top-props.Theme.Scaled(44)), End: top + max(height, props.LineHeight)}
			}
			children = append(children, woxwidget.Container{Width: props.Width, Padding: padding, Child: woxwidget.Keyed{Key: customAnchorKey, Child: rendered}})
			contentHeight += padding.Top + height
			continue
		}
		if segment.Table {
			block := props.Document.Blocks[segment.Start]
			table := markdowndoc.Table{}
			if block.Table != nil {
				table = *block.Table
			}
			height := markdownTableBlockHeight(table, props.Zoom)
			if target := props.FindTarget; props.FindReveal && target != nil && target.Block == segment.Start {
				top := contentHeight + markdownEditorEdgePadding(props.Padding, len(children) == 0).Top + float32(target.Row)*markdownTableRowHeight(props.Zoom)
				caretVisible = &woxwidget.ScrollRange{Start: max(float32(0), top-props.Theme.Scaled(44)), End: top + markdownTableRowHeight(props.Zoom)}
			}
			padding := markdownEditorEdgePadding(props.Padding, len(children) == 0)
			tableProps := MarkdownTableProps{
				ID: fmt.Sprintf("%s.table.%s", props.ID, block.ID), Block: segment.Start, Table: table,
				Width: max(float32(0), props.Width-props.Padding.Left-props.Padding.Right), ReadOnly: props.ReadOnly,
				Theme: props.Theme, Window: props.Window, Zoom: props.Zoom, Style: props.Style,
				FindQuery: props.FindQuery, FindTarget: props.FindTarget, CustomLinkSchemes: props.CustomLinkSchemes, LinkStyles: props.LinkStyles,
				Focused: props.FocusedTableBlock == segment.Start && !props.DocumentSelected, FocusRow: props.FocusedTableRow, FocusCol: props.FocusedTableCol,
				OnChange: func(updated markdowndoc.Table) {
					if props.OnTableChange != nil {
						props.OnTableChange(segment.Start, updated)
					}
				},
				OnFocus: func(row, column int) {
					if props.OnTableFocus != nil {
						props.OnTableFocus(segment.Start, row, column)
					}
				},
				OnKey: func(row, column int, event woxui.KeyEvent) bool {
					if props.OnTableKey != nil {
						return props.OnTableKey(segment.Start, row, column, event)
					}
					return false
				},
				OnPaste: func(row, column int, value string) bool {
					if props.OnTablePaste != nil {
						return props.OnTablePaste(segment.Start, row, column, value)
					}
					return false
				},
				OnUndo: props.OnUndo, OnRedo: props.OnRedo,
				OnSelectAll: props.OnSelectAll, OnCopy: props.OnCopy, OnCut: props.OnCut,
				Actions: markdownEditorTableActions(props, segment.Start),
			}
			if tableProps.Focused {
				if bar := markdownTableFloatingToolbar(tableProps); bar != nil {
					floatingToolbar = bar
					floatingAnchorKey = woxwidget.Key(tableProps.ID)
				}
			}
			children = append(children, woxwidget.Container{Width: props.Width, Padding: padding, Child: WoxMarkdownTable(tableProps)})
			contentHeight += padding.Top + height
			continue
		}
		fieldID := props.ID
		if textIndex > 0 {
			fieldID = fmt.Sprintf("%s.%d", props.ID, textIndex)
		}
		primary := textIndex == 0
		if props.ActiveSegmentStart >= 0 {
			primary = segment.Start == props.ActiveSegmentStart
		}
		padding := markdownEditorEdgePadding(props.Padding, len(children) == 0)
		field := markdownEditorTextFieldProps(props, segment, fieldID, primary, padding)
		// The scroller, caret and editable field all use the same wrapped segment.
		width := max(float32(0), props.Width-padding.Left-padding.Right)
		lines := textFieldRichLines(field.Value, field.textMeasurer(), field.textStyle(), width, true, field.RichRuns)
		field.wrapped = textFieldWrap{width: width, lines: lines}
		lineHeight := props.LineHeight
		if lineHeight <= 0 {
			lineHeight = textFieldLineHeight
		}
		layout := textFieldLayoutLines(lines, lineHeight)
		field.Height = max(lineHeight, layout.total+padding.Top+padding.Bottom)
		if segment.End == len(props.Document.Blocks) {
			field.Height = max(field.Height, props.Height-contentHeight-props.Padding.Bottom)
		}
		if primary && props.OnCaretLayout != nil {
			caret := props.Selection.Focus
			if props.Controller != nil {
				caret = props.Controller.State().Selection.Focus
			}
			if caretLayout, ok := TextFieldCaretLayoutAt(field.Value, caret, props.Window, field.textStyle(), width, lineHeight, field.RichRuns); ok {
				props.OnCaretLayout(woxui.Point{
					X: padding.Left + caretLayout.Point.X,
					Y: contentHeight + padding.Top + caretLayout.Point.Y,
				}, lineHeight)
			} else {
				props.OnCaretLayout(woxui.Point{
					X: padding.Left,
					Y: contentHeight + padding.Top,
				}, lineHeight)
			}
		}
		if props.RevealCaret && primary && caretVisible == nil && props.LineHeight > 0 {
			caret := props.Selection.Focus
			if props.Controller != nil {
				caret = props.Controller.State().Selection.Focus
			}
			top := contentHeight + padding.Top + layout.top(textFieldLineIndex(lines, caret))
			caretVisible = &woxwidget.ScrollRange{Start: top, End: top + lineHeight}
		}
		if target := props.FindTarget; props.FindReveal && target != nil && target.Block == segment.Start && target.Row < 0 {
			top := contentHeight + padding.Top + layout.top(textFieldLineIndex(lines, target.Offset))
			caretVisible = &woxwidget.ScrollRange{Start: max(float32(0), top-props.Theme.Scaled(44)), End: top + lineHeight}
		}
		children = append(children, WoxTextField(field))
		contentHeight += field.Height
		textIndex++
	}
	// Omit ContentHeight so the shared scroller measures the document and can show a vertical thumb.
	var content woxwidget.Widget = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: markdownEditorSegmentGap, Children: children}
	if props.Padding.Bottom > 0 {
		// Tables sit outside the text field, so the document scroller must own the trailing inset.
		content = woxwidget.Container{Width: props.Width, Padding: woxwidget.Insets{Bottom: props.Padding.Bottom}, Child: content}
	}
	if floatingToolbar != nil {
		// Render focused table/image actions as a floating capsule so idle blocks keep zero extra gap.
		content = woxwidget.Stack{
			SizeToFirstChild: true,
			Children: []woxwidget.StackChild{
				{Child: content},
				{AnchorKey: floatingAnchorKey, AnchorGap: markdownFloatingToolbarGap, AnchorRight: true, Child: floatingToolbar},
			},
		}
	}
	return WoxScrollView(ScrollViewProps{
		EdgeFade: props.EdgeFade,
		Key:      woxwidget.Key(props.ID + ".scroll"), AutomationID: props.ID + ".scroll", Label: props.Label,
		Width: props.Width, Height: props.Height, Content: content, KeepVisible: caretVisible,
		RetainState: true, Theme: props.Theme, ThumbColor: props.Theme.TextSecondary,
		OnOffsetChanged: props.OnScrollOffset,
	})
}

// markdownEditorTextFieldProps projects a segment once and binds its editing callbacks.
func markdownEditorTextFieldProps(props MarkdownEditorProps, segment MarkdownDocumentSegment, id string, primary bool, padding woxwidget.Insets) TextFieldProps {
	value, runs, ranges := ProjectMarkdownSegmentWithOptions(props.Document, segment, props.Style, props.Theme, MarkdownProjectionOptions{
		CustomLinkSchemes: props.CustomLinkSchemes,
		LinkStyles:        props.LinkStyles,
	})
	controller := (*woxwidget.TextEditingController)(nil)
	focus := (*woxwidget.FocusNode)(nil)
	focused := false
	autofocus := false
	if primary {
		controller = props.Controller
		focus = props.FocusNode
		focused = props.Focused
		// Reclaiming focus after a structural selection would clear it through OnTextFocus.
		autofocus = props.Autofocus && props.FocusedImageBlock < 0 && props.FocusedFileBlock < 0 && props.FocusedCustomBlock < 0 && props.FocusedTableBlock < 0
		if controller != nil {
			value = controller.Text()
		}
	}
	start := segment.Start
	empty := strings.TrimSpace(value) == ""
	var onTapBelowText func() bool
	if segment.End == len(props.Document.Blocks) {
		onTapBelowText = props.OnTapBelowText
	}
	return TextFieldProps{
		ID: id, Label: props.Label, Width: props.Width, Padding: padding,
		Find:        markdownFieldFind(props.FindQuery, props.FindTarget, segment.Start, -1, -1),
		Transparent: true, DisableHover: true, Style: props.Style, RichRuns: MarkdownFieldRuns(runs),
		LineHeight: props.LineHeight, TextAlignmentY: 0.5, TextColor: props.TextColor, Value: value,
		Controller: controller, FocusNode: focus, Focused: focused, Autofocus: autofocus,
		ReadOnly: props.ReadOnly, MaxLines: 10000, ExposeVisualLines: true, Window: props.Window, Theme: props.Theme,
		TrailingHandle: markdownEditorTaskReorderHandle(props, segment, ranges),
		OnHoverOffset:  markdownEditorHoverTask(props, ranges),
		OnChanged: func(text string) {
			if props.OnChanged != nil {
				props.OnChanged(start, text)
			}
		},
		OnSelectionChanged: props.OnSelectionChanged,
		OnFocusChange: func(focused bool) {
			if focused && props.OnTextFocus != nil {
				props.OnTextFocus(start)
			}
		},
		OnTapOffset:    props.OnTapOffset,
		OnTapBelowText: onTapBelowText,
		CursorAtOffset: props.CursorAtOffset,
		OnKey: func(event woxui.KeyEvent) bool {
			if markdownEditorEmptyBoundaryKey(event) && empty && props.OnDeleteEmptySegment != nil && props.OnDeleteEmptySegment(start) {
				return true
			}
			if props.OnKey != nil {
				return props.OnKey(event)
			}
			return false
		},
		OnUndo:         props.OnUndo,
		OnRedo:         props.OnRedo,
		OnPaste:        props.OnPaste,
		TransformPaste: props.TransformPaste,
		OnSelectAll:    props.OnSelectAll,
		OnCopy:         props.OnCopy,
		OnCut:          props.OnCut,
		PaintSelection: props.DocumentSelected && !primary,
	}
}

// markdownEditorCustomFallback renders a focusable, deletable degraded card when a custom block slot has no child widget.
func markdownEditorCustomFallback(props MarkdownEditorProps, blockIndex int, custom markdowndoc.CustomBlock, anchorKey woxwidget.Key, width float32) woxwidget.Widget {
	text := custom.FallbackText
	if strings.TrimSpace(text) == "" {
		text = "[" + custom.Key + "]"
	}
	fontSize := props.Style.Size
	if fontSize <= 0 {
		fontSize = 14
	}
	color := props.Theme.TextSecondary
	if color.A == 0 {
		color = withAlpha(props.Theme.BodyText, 180)
	}
	textWidth := max(float32(0), width-20)
	var actions woxwidget.Widget
	if !props.ReadOnly && props.OnCustomBlockDelete != nil {
		textWidth = max(float32(0), textWidth-props.Theme.Scaled(32))
		label := strings.TrimSpace(props.CustomBlockDeleteLabel)
		if label == "" {
			label = "Delete"
		}
		actions = WoxIconButton(IconButtonProps{
			ID:             string(anchorKey) + ".delete",
			Label:          label,
			Icon:           FormatGlyph("delete", 14, color),
			Width:          props.Theme.Scaled(24),
			Height:         props.Theme.Scaled(24),
			Radius:         props.Theme.Scaled(5),
			FocusRingColor: props.Theme.Focus,
			OnTap:          func() { props.OnCustomBlockDelete(blockIndex) },
		})
	}
	lineHeight := max(float32(18), fontSize+6)
	style := woxui.TextStyle{Size: fontSize}
	layout := woxwidget.LayoutTextBlock(props.Window, text, style, textWidth, 0, lineHeight)
	rowChildren := []woxwidget.Widget{
		woxwidget.Expanded{Child: woxwidget.TextBlock{Value: text, Width: textWidth, Height: layout.Size.Height, Layout: &layout, Style: style, LineHeight: lineHeight, Color: color}},
	}
	if actions != nil {
		rowChildren = append(rowChildren, actions)
	}
	borderColor := withAlpha(props.Theme.Border, 90)
	borderWidth := float32(1)
	if props.DocumentSelected || props.FocusedCustomBlock == blockIndex || (props.FindTarget != nil && props.FindTarget.Block == blockIndex) {
		borderColor = props.Theme.Focus
		borderWidth = 1.5
	}
	card := woxwidget.Container{
		Width: width, Padding: woxwidget.UniformInsets(10), Radius: 6,
		Color: withAlpha(props.Theme.BodyText, 10), BorderColor: borderColor, BorderWidth: borderWidth,
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisStart, Children: rowChildren},
	}
	if props.ReadOnly || props.OnCustomBlockFocus == nil {
		return card
	}
	return woxwidget.Gesture{
		ID:     string(anchorKey),
		Cursor: woxui.PointerCursorHand,
		OnTap:  func() { props.OnCustomBlockFocus(blockIndex) },
		Child:  card,
	}
}

// markdownEditorHoverTask maps pointer offsets onto the hovered checklist item.
func markdownEditorHoverTask(props MarkdownEditorProps, ranges []MarkdownBlockRange) func(int, bool) {
	if props.OnHoverTask == nil || props.ReadOnly {
		return nil
	}
	return func(offset int, inside bool) {
		if !inside {
			props.OnHoverTask(-1)
			return
		}
		index := MarkdownBlockAt(ranges, offset)
		if index < 0 || index >= len(props.Document.Blocks) || props.Document.Blocks[index].Type != markdowndoc.BlockTask {
			props.OnHoverTask(-1)
			return
		}
		props.OnHoverTask(index)
	}
}

// markdownEditorTaskReorderHandle shows a left-gutter move handle for the hovered or focused task.
func markdownEditorTaskReorderHandle(props MarkdownEditorProps, segment MarkdownDocumentSegment, ranges []MarkdownBlockRange) *TextFieldTrailingHandle {
	if props.ReadOnly || props.OnReorderTaskStart == nil || props.OnReorderTaskDrag == nil {
		return nil
	}
	index := props.ReorderingTask
	if index < 0 && props.OnHoverTask != nil && props.HoveredTask >= 0 {
		index = props.HoveredTask
	}
	if index < 0 {
		if !props.Focused {
			return nil
		}
		index = MarkdownTaskAtCaret(props.Document, ranges, props.Selection)
	}
	if index < segment.Start || index >= segment.End || index >= len(props.Document.Blocks) || props.Document.Blocks[index].Type != markdowndoc.BlockTask {
		return nil
	}
	blockRange := MarkdownRangeForBlock(ranges, index)
	start, onStart, onDrag, onEnd := index, props.OnReorderTaskStart, props.OnReorderTaskDrag, props.OnReorderTaskEnd
	handle := &TextFieldTrailingHandle{
		Start: blockRange.Start, End: blockRange.End, Size: 16, Label: props.ReorderTaskLabel,
		Preview: markdownTaskReorderPreview(props.Document.Blocks[index].Text),
		Active:  props.ReorderingTask >= 0,
		OnPanStart: func() {
			if onStart != nil {
				onStart(start)
			}
		},
		OnPanUpdate: func(contentY float32) {
			if onDrag != nil {
				onDrag(start, contentY)
			}
		},
		OnPanEnd: onEnd,
	}
	if props.ReorderingTask >= 0 {
		groupStart, groupEnd := MarkdownTaskGroup(props.Document, props.ReorderingTask)
		if dest := props.ReorderDest; dest < groupStart || dest > groupEnd {
			if y, ok := markdownEditorInsertLineY(props, segment, ranges, dest); ok {
				handle.ShowDropLine = true
				handle.DropLineY = y
			}
		}
	}
	return handle
}

// markdownTaskReorderPreview is the short label that follows the pointer while dragging.
func markdownTaskReorderPreview(value string) string {
	runes := []rune(strings.Join(strings.Fields(value), " "))
	if len(runes) > 24 {
		return string(runes[:24]) + "…"
	}
	return string(runes)
}

// markdownEditorInsertLineY maps an insert-before block index onto document Y in this text segment.
func markdownEditorInsertLineY(props MarkdownEditorProps, segment MarkdownDocumentSegment, ranges []MarkdownBlockRange, dest int) (float32, bool) {
	if props.LineHeight <= 0 {
		return 0, false
	}
	value, runs, _ := ProjectMarkdownSegment(props.Document, segment, props.Style, props.Theme, props.CustomLinkSchemes...)
	if props.Controller != nil && props.ActiveSegmentStart == segment.Start && props.Controller.Text() != "" {
		value = props.Controller.Text()
	}
	innerWidth := max(float32(0), props.Width-props.Padding.Left-props.Padding.Right)
	var measurer textFieldMeasurer
	if props.Window != nil {
		measurer = props.Window
	}
	lines := textFieldRichLines(value, measurer, props.Style, innerWidth, true, MarkdownFieldRuns(runs))
	return markdownTaskInsertLineY(props.Document, ranges, dest, props.LineHeight, lines)
}

const (
	MarkdownEditorImageMaxHeight         = float32(360)
	markdownEditorImagePlaceholderHeight = float32(52)
	markdownEditorImageScaleStep         = 10
	markdownEditorImageHighlightPad      = float32(2)
)

// MarkdownImageActionLabels holds already-translated image structure commands.
type MarkdownImageActionLabels struct {
	Smaller, Larger, Delete, DeleteConfirm string
}

// DeleteMarkdownImage removes one image block and keeps a text block when the document would be empty.
func DeleteMarkdownImage(document markdowndoc.Document, block int) markdowndoc.Document {
	if block < 0 || block >= len(document.Blocks) || document.Blocks[block].Type != markdowndoc.BlockImage {
		return document
	}
	updated := CloneMarkdownDocument(document)
	updated.Blocks = slices.Delete(updated.Blocks, block, block+1)
	return ensureMarkdownDocumentHasTextBlock(updated)
}

// markdownEditorImage renders one attachment without reserving an in-flow toolbar slot.
// The bitmap is decoded only while the block intersects the editor viewport.
func markdownEditorImage(props MarkdownEditorProps, blockIndex int, block markdowndoc.Block, width float32) (woxwidget.Widget, float32) {
	focused := props.FocusedImageBlock == blockIndex
	highlight := focused || props.DocumentSelected
	_, pictureHeight, _ := markdownEditorImagePicture(props, block, width, highlight, false, 0)
	height := pictureHeight
	id := block.ID
	if id == "" {
		id = fmt.Sprintf("%d", blockIndex)
	}
	return woxwidget.ViewportSlot{
		Key: woxwidget.Key(props.ID + ".image." + id + ".viewport"),
		Release: func() {
			if props.ReleaseImage != nil && block.Image != nil {
				props.ReleaseImage(*block.Image)
			}
		},
		Build: func(visible bool, aspect float32) (woxwidget.Widget, float32) {
			return markdownEditorImageBlock(props, blockIndex, block, width, highlight, visible, aspect)
		},
	}, height
}

// markdownEditorImageBlock renders the picture for one visibility pass.
func markdownEditorImageBlock(props MarkdownEditorProps, blockIndex int, block markdowndoc.Block, width float32, highlight, visible bool, knownAspect float32) (woxwidget.Widget, float32) {
	picture, pictureHeight, image := markdownEditorImagePicture(props, block, width, highlight, visible, knownAspect)
	drawWidth, drawHeight := markdownEditorImageSize(image, block.Image, width, props.Zoom, knownAspect)
	aspect := float32(0)
	if image != nil && image.Width > 0 && image.Height > 0 {
		aspect = float32(image.Width) / float32(image.Height)
	} else if block.Image != nil && block.Image.Width > 0 && block.Image.Height > 0 {
		aspect = float32(block.Image.Width) / float32(block.Image.Height)
	}
	if !props.ReadOnly && props.OnImageFocus != nil {
		id := fmt.Sprintf("%s.image.%s", props.ID, block.ID)
		bitmap := "deferred"
		if visible {
			bitmap = "pending"
		}
		if image != nil && image.Width > 0 && image.Height > 0 {
			bitmap = "loaded"
		}
		picture = woxwidget.Semantics{
			Key: woxwidget.Key(id), AutomationID: id, Role: woxui.AccessibilityRoleImage,
			Label: markdownEditorImageLabel(props, block), Value: bitmap, Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
			OnAction: func(action woxui.AccessibilityAction, _ string) error {
				if action == woxui.AccessibilityActionActivate && props.OnImageFocus != nil {
					props.OnImageFocus(blockIndex)
				}
				return nil
			},
			Child: woxwidget.Gesture{ID: id, OnTapAt: func(position woxui.Point) {
				if markdownEditorImageTapHitsPicture(position, width, drawWidth, drawHeight) {
					if props.OnImageFocus != nil {
						props.OnImageFocus(blockIndex)
					}
					return
				}
				if props.OnImageLeave != nil {
					props.OnImageLeave(blockIndex, position.Y >= pictureHeight/2)
				}
			}, Child: picture},
		}
	}
	return picture, aspect
}

// markdownEditorImageTapHitsPicture reports taps on the centered bitmap, not the full-width chrome.
func markdownEditorImageTapHitsPicture(local woxui.Point, rowWidth, drawWidth, drawHeight float32) bool {
	left := max(float32(0), (rowWidth-drawWidth)/2)
	top := markdownEditorImageHighlightPad
	return local.X >= left && local.X <= left+drawWidth && local.Y >= top && local.Y <= top+drawHeight
}

func markdownEditorImagePicture(props MarkdownEditorProps, block markdowndoc.Block, width float32, focused, load bool, knownAspect float32) (woxwidget.Widget, float32, *woxui.Image) {
	var image *woxui.Image
	if load && props.ResolveImage != nil && block.Image != nil {
		image = props.ResolveImage(*block.Image)
	}
	drawWidth, drawHeight := markdownEditorImageSize(image, block.Image, width, props.Zoom, knownAspect)
	var child woxwidget.Widget
	if image == nil || image.Width <= 0 || image.Height <= 0 {
		if load && props.ImageDownloading != nil && block.Image != nil && props.ImageDownloading(*block.Image) {
			drawHeight = max(drawHeight, markdownEditorImagePlaceholderHeight)
			child = markdownImageDownloadingPlaceholder(drawWidth, drawHeight, props.DownloadingImageLabel, props.Theme)
		} else {
			child = woxwidget.Container{Width: drawWidth, Height: drawHeight, Color: withAlpha(props.Theme.BodyText, 10)}
			if knownAspect <= 0 && (block.Image == nil || block.Image.Width <= 0 || block.Image.Height <= 0) {
				child = woxwidget.Container{
					Width: drawWidth, Height: drawHeight, Padding: woxwidget.UniformInsets(10),
					Color: withAlpha(props.Theme.BodyText, 10),
					Child: woxwidget.TextBlock{
						Value: markdownEditorImageMissingLabel(props), Width: max(float32(0), drawWidth-20), Height: 32, MaxLines: 2,
						Style: woxui.TextStyle{Size: 12}, Color: props.Theme.BodyText,
					},
				}
			}
		}
	} else {
		child = woxwidget.Image{Source: image, Width: drawWidth, Height: drawHeight, Fit: woxwidget.ImageFitContain}
	}
	border := woxui.Color{}
	borderWidth := float32(0)
	if focused {
		border = props.Theme.Focus
		if border.A == 0 {
			border = props.Theme.BodyText
		}
		borderWidth = 2
	}
	return woxwidget.Container{
		Width: width, Height: drawHeight + markdownEditorImageHighlightPad*2, Padding: woxwidget.UniformInsets(markdownEditorImageHighlightPad),
		BorderWidth: borderWidth, BorderColor: border, Radius: 6,
		Child: woxwidget.Align{Width: width - markdownEditorImageHighlightPad*2, Height: drawHeight, Horizontal: 0.5, Child: child},
	}, drawHeight + markdownEditorImageHighlightPad*2, image
}

func markdownEditorImageLabel(props MarkdownEditorProps, block markdowndoc.Block) string {
	if block.Image != nil {
		if name := strings.TrimSpace(block.Image.FileName); name != "" {
			return name
		}
		if id := strings.TrimSpace(block.Image.ID); id != "" {
			return id
		}
		if remote := strings.TrimSpace(block.Image.URL); remote != "" {
			return remote
		}
	}
	return markdownEditorImageMissingLabel(props)
}

// markdownEditorImageMissingLabel is shown only when the attachment cannot be sized or found.
func markdownEditorImageMissingLabel(props MarkdownEditorProps) string {
	if props.MissingImageLabel != "" {
		return props.MissingImageLabel
	}
	return "Image"
}

func markdownEditorImageFloatingToolbar(props MarkdownEditorProps, block int) woxwidget.Widget {
	if props.ReadOnly || props.OnImageScale == nil || props.OnImageDelete == nil {
		return nil
	}
	color := props.Theme.TextSecondary
	if color.A == 0 {
		color = props.Theme.BodyText
	}
	id := fmt.Sprintf("%s.image.%s", props.ID, props.Document.Blocks[block].ID)
	button := func(kind, label string, action func()) woxwidget.Widget {
		btn := WoxIconButton(IconButtonProps{
			ID: id + "." + kind, Label: label, Icon: FormatGlyph(kind, 16, color),
			Width: markdownFloatingToolbarButtonSize, Height: markdownFloatingToolbarButtonSize, Radius: 5,
			HoverBackground: TitleBarAlpha(color, 20), FocusRingColor: props.Theme.Focus, OnTap: action,
			OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if props.OnImageActionHover != nil {
					props.OnImageActionHover(inside, label, bounds)
				}
			},
		})
		return WoxTooltip(TooltipProps{Key: woxwidget.Key(id + "." + kind + "/hint"), Message: label, Theme: props.Theme, Child: btn})
	}
	labels := props.ImageActionLabels
	deleteLabel := labels.Delete
	if deleteLabel == "" {
		deleteLabel = "Delete image"
	}
	confirmLabel := labels.DeleteConfirm
	if confirmLabel == "" {
		confirmLabel = "Click again to delete"
	}
	deleteButton := WoxConfirmIconButton(ConfirmIconButtonProps{
		ID:           id + ".image-delete",
		Label:        deleteLabel,
		ConfirmLabel: confirmLabel,
		IdleIcon:     FormatGlyph("image-delete", 16, color),
		Width:        markdownFloatingToolbarButtonSize,
		Height:       markdownFloatingToolbarButtonSize,
		Radius:       5,
		Tooltip:      true,
		Theme:        props.Theme,
		OnDelete:     func() { props.OnImageDelete(block) },
		OnHoverAt: func(inside bool, bounds woxui.Rect) {
			if props.OnImageActionHover != nil {
				props.OnImageActionHover(inside, deleteLabel, bounds)
			}
		},
	})
	leading := []woxwidget.Widget{
		button("image-smaller", labels.Smaller, func() { props.OnImageScale(block, -markdownEditorImageScaleStep) }),
		button("image-larger", labels.Larger, func() { props.OnImageScale(block, markdownEditorImageScaleStep) }),
	}
	return markdownFloatingToolbarCapsule(props.Theme, leading, deleteButton)
}

// markdownEditorImageSize keeps remote images at the same height after their bitmap leaves the viewport.
func markdownEditorImageSize(image *woxui.Image, meta *markdowndoc.Image, availableWidth, zoom, knownAspect float32) (float32, float32) {
	srcWidth, srcHeight := 0, 0
	if image != nil && image.Width > 0 && image.Height > 0 {
		srcWidth, srcHeight = image.Width, image.Height
	} else if meta != nil && meta.Width > 0 && meta.Height > 0 {
		srcWidth, srcHeight = meta.Width, meta.Height
	} else if knownAspect > 0 {
		return markdownEditorImageFit(availableWidth, 1/knownAspect, zoom, meta)
	}
	if srcWidth <= 0 || srcHeight <= 0 {
		scale := float32(1)
		if meta != nil {
			scale = float32(markdownImageScale(meta.Scale)) / 100
		}
		return max(availableWidth*scale, 80), markdownEditorImagePlaceholderHeight
	}
	return markdownEditorImageFit(availableWidth, float32(srcHeight)/float32(srcWidth), zoom, meta)
}

func markdownEditorImageFit(availableWidth, heightPerWidth, zoom float32, meta *markdowndoc.Image) (float32, float32) {
	scale := float32(1)
	if meta != nil {
		scale = float32(markdownImageScale(meta.Scale)) / 100
	}
	maxHeight := MarkdownEditorImageMaxHeight * max(zoom, 1)
	// Fit 100% into the editor box first, then apply the user's percent.
	// Scaling width before the height cap made +/- a no-op for tall pictures.
	fitWidth := availableWidth
	fitHeight := fitWidth * heightPerWidth
	if fitHeight > maxHeight {
		fitHeight = maxHeight
		fitWidth = fitHeight / heightPerWidth
	}
	return fitWidth * scale, fitHeight * scale
}

func markdownImageScale(scale int) int {
	if scale <= 0 {
		return 100
	}
	if scale < 20 {
		return 20
	}
	if scale > 100 {
		return 100
	}
	return scale
}

func markdownEditorTableActions(props MarkdownEditorProps, block int) MarkdownTableActions {
	if props.ReadOnly || props.OnTableInsertRow == nil || props.OnTableInsertColumn == nil ||
		props.OnTableDeleteRow == nil || props.OnTableDeleteColumn == nil || props.OnTableDelete == nil {
		return MarkdownTableActions{}
	}
	return MarkdownTableActions{
		Labels:         props.TableActionLabels,
		OnInsertRow:    func() { props.OnTableInsertRow(block) },
		OnInsertColumn: func() { props.OnTableInsertColumn(block) },
		OnDeleteRow:    func() { props.OnTableDeleteRow(block) },
		OnDeleteColumn: func() { props.OnTableDeleteColumn(block) },
		OnDeleteTable:  func() { props.OnTableDelete(block) },
		OnHover:        props.OnTableActionHover,
	}
}

// markdownEditorEdgePadding keeps the document top inset on the first segment only.
// The scroller owns the trailing inset so text-above-table does not inherit Bottom: 24.
func markdownEditorEdgePadding(padding woxwidget.Insets, first bool) woxwidget.Insets {
	edge := woxwidget.Insets{Left: padding.Left, Right: padding.Right}
	if first {
		edge.Top = padding.Top
	}
	return edge
}

func markdownEditorEmptyBoundaryKey(event woxui.KeyEvent) bool {
	return event.Down && !event.Composing && event.Modifiers == 0 && (event.Key == woxui.KeyBackspace || event.Key == woxui.KeyDelete)
}
