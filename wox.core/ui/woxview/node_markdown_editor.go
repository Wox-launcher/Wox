package woxview

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"wox/common/icons"
	"wox/ui/launcher/component"
	"wox/ui/markdowneditor"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/clipboard"
	"wox/util/markdowndoc"
)

// ToolbarAlignment positions formatting actions when they fit in the editor viewport.
type ToolbarAlignment string

const (
	ToolbarStart  ToolbarAlignment = "start"
	ToolbarCenter ToolbarAlignment = "center"
	ToolbarEnd    ToolbarAlignment = "end"
)

func (ToolbarAlignment) enumValues() []string {
	return []string{"", string(ToolbarStart), string(ToolbarCenter), string(ToolbarEnd)}
}

// MarkdownEditorProps initializes a local edit session. Change revision to explicitly replace the document.
type MarkdownEditorProps struct {
	Styled
	Value               string                     `json:"value,omitempty"`
	Document            *markdowndoc.Document      `json:"document,omitempty"`
	Zoom                *float32                   `json:"zoom,omitempty"`
	OnZoomChange        *Handler                   `json:"onZoomChange,omitempty"`
	Revision            uint64                     `json:"revision,omitempty"`
	Label               string                     `json:"label,omitempty"`
	Autofocus           bool                       `json:"autofocus,omitempty"`
	ContentPadding      *Edges                     `json:"contentPadding,omitempty"`
	EdgeFade            Size                       `json:"edgeFade,omitempty"`
	ToolbarAlign        ToolbarAlignment           `json:"toolbarAlign,omitempty"`
	ShowSourceToggle    *bool                      `json:"showSourceToggle,omitempty"`
	ShowCharacterCount  bool                       `json:"showCharacterCount,omitempty"`
	ShowToolbar         *bool                      `json:"showToolbar,omitempty"`
	SourceMode          bool                       `json:"sourceMode,omitempty"`
	ReadOnly            bool                       `json:"readOnly,omitempty"`
	ChangeDebounce      int                        `json:"changeDebounce,omitempty"`
	AttachmentDirectory string                     `json:"attachmentDirectory,omitempty"`
	CustomLinkSchemes   []string                   `json:"customLinkSchemes,omitempty"`
	LinkStyles          []MarkdownLinkStyle        `json:"linkStyles,omitempty"`
	Triggers            []MarkdownEditorTrigger    `json:"triggers,omitempty"`
	Completions         []MarkdownEditorCompletion `json:"completions,omitempty"`
	OnChange            *Handler                   `json:"onChange,omitempty"`
	OnLinkPress         *Handler                   `json:"onLinkPress,omitempty"`
	OnTriggerChange     *Handler                   `json:"onTriggerChange,omitempty"`
	OnCompletionSelect  *Handler                   `json:"onCompletionSelect,omitempty"`
	OnAttachmentAdd     *Handler                   `json:"onAttachmentAdd,omitempty"`
	OnAttachmentMissing *Handler                   `json:"onAttachmentMissing,omitempty"`
	OnAttachmentPress   *Handler                   `json:"onAttachmentPress,omitempty"`
}

func (p *MarkdownEditorProps) handlers() []namedHandler {
	return append(
		p.Styled.handlers(),
		namedHandler{"onChange", p.OnChange},
		namedHandler{"onLinkPress", p.OnLinkPress},
		namedHandler{"onZoomChange", p.OnZoomChange},
		namedHandler{"onTriggerChange", p.OnTriggerChange},
		namedHandler{"onCompletionSelect", p.OnCompletionSelect},
		namedHandler{"onAttachmentAdd", p.OnAttachmentAdd},
		namedHandler{"onAttachmentMissing", p.OnAttachmentMissing},
		namedHandler{"onAttachmentPress", p.OnAttachmentPress},
	)
}

func (p *MarkdownEditorProps) prepare() error {
	if p.Zoom != nil && !(*p.Zoom >= .75 && *p.Zoom <= 2) {
		return errors.New("zoom must be between 0.75 and 2")
	}
	if p.ChangeDebounce < 0 || p.ChangeDebounce > 60000 {
		return errors.New("changeDebounce must be between 0 and 60000")
	}
	if p.Document != nil && p.Value != "" {
		return errors.New("provide either document or value")
	}
	if dir := p.AttachmentDirectory; dir != "" && (!filepath.IsLocal(dir) || dir == "." || strings.ContainsAny(dir, `/\:`)) {
		return errors.New("attachmentDirectory must be one relative directory name")
	}
	if p.ContentPadding != nil {
		if err := (Style{Padding: *p.ContentPadding}).validate(); err != nil {
			return err
		}
	}
	if err := p.EdgeFade.validate(); err != nil {
		return err
	}
	switch p.ToolbarAlign {
	case "", ToolbarStart, ToolbarCenter, ToolbarEnd:
	default:
		return errors.New("toolbarAlign must be start, center or end")
	}
	if err := validateMarkdownCustomLinkSchemes(p.CustomLinkSchemes); err != nil {
		return err
	}
	if err := validateMarkdownLinkStyles(p.LinkStyles, p.CustomLinkSchemes); err != nil {
		return err
	}
	if err := validateMarkdownEditorTriggers(p.Triggers); err != nil {
		return err
	}
	if err := validateMarkdownEditorCompletions(p.Completions); err != nil {
		return err
	}
	return p.Style.validate()
}

type editorConfig struct {
	props                                                                                                        *MarkdownEditorProps
	node                                                                                                         *Node
	builder                                                                                                      builder
	id, key                                                                                                      string
	view                                                                                                         *View
	host                                                                                                         BuildProps
	change, link, zoomChange, triggerChange, completionSelect, attachmentAdd, attachmentMissing, attachmentPress func(...any)
	translate                                                                                                    func(string) string
}
type markdownEditorState struct {
	*markdowneditor.Session
	config                 editorConfig
	changed                bool
	countDirty             bool
	characterCount         int
	ctx                    context.Context
	cancel                 context.CancelFunc
	images                 map[editorImageKey]*editorImageEntry
	missingNotified        map[string]bool
	fileLocalCache         map[string]bool
	lastCustomHeights      map[widget.Key]float32
	imageBytes             int
	imageSeq               uint64
	imageInFlight          int
	pendingChangeStop      func()
	pendingChangeToken     *byte
	findOpen, linkOpen     bool
	findReveal             bool
	viewportWidth          float32
	findIndex              int
	findEditor, linkEditor *widget.TextEditingController
	findFocus, linkFocus   *widget.FocusNode
	activeTrigger          activeEditorTrigger
	dismissedTriggerStart  int
	completionIndex        int
	hoveredCompletion      int
	scrollOffset           float32
	caretPoint             ui.Point
	caretLineHeight        float32
}

// buildMarkdownEditor retains selection, native input and undo history independently of plugin updates.
func buildMarkdownEditor(b *builder, n *Node, id string) widget.Widget {
	p := n.Props.(*MarkdownEditorProps)
	config := editorConfig{
		props:             p,
		node:              n,
		builder:           *b,
		id:                id,
		key:               n.Key,
		view:              b.view,
		host:              b.props,
		change:            b.emitChange(p.OnChange),
		link:              b.emitAction(p.OnLinkPress),
		zoomChange:        b.emit(p.OnZoomChange),
		triggerChange:     b.emit(p.OnTriggerChange),
		completionSelect:  b.emit(p.OnCompletionSelect),
		attachmentAdd:     b.emit(p.OnAttachmentAdd),
		attachmentMissing: b.emit(p.OnAttachmentMissing),
		attachmentPress:   b.emit(p.OnAttachmentPress),
		translate:         b.translate,
	}
	return p.Style.wrapControl(b.theme(), widget.Stateful{Key: widget.Key(id), Type: (*markdownEditorState)(nil), Widget: config, CreateState: func() widget.State { return &markdownEditorState{} }})
}

func (s *markdownEditorState) activeCustomLinkSchemes() []string {
	return activeMarkdownLinkSchemes(s.config.link != nil, s.config.props.CustomLinkSchemes, s.config.props.LinkStyles)
}

func (s *markdownEditorState) resolvedLinkStyles() []component.MarkdownLinkStyle {
	return resolveMarkdownLinkStyles(s.config.props.LinkStyles, s.config.host.Theme)
}

func (s *markdownEditorState) hasCustomBlocks() bool {
	if s.config.node != nil && len(s.config.node.Children) > 0 {
		return true
	}
	for _, block := range s.Document.Blocks {
		if block.Type == markdowndoc.BlockCustom {
			return true
		}
	}
	return false
}

func (s *markdownEditorState) InitState(ctx widget.StateContext, value any) {
	s.Session = markdowneditor.NewSession()
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.images = make(map[editorImageKey]*editorImageEntry)
	s.missingNotified = make(map[string]bool)
	s.fileLocalCache = make(map[string]bool)
	s.lastCustomHeights = make(map[widget.Key]float32)
	s.findEditor = widget.NewTextEditingController("")
	s.linkEditor = widget.NewTextEditingController("")
	s.findFocus, s.linkFocus = widget.NewFocusNode(), widget.NewFocusNode()
	s.dismissedTriggerStart = -1
	s.hoveredCompletion = -1
	s.config = value.(editorConfig)
	s.CustomLinkSchemes = s.activeCustomLinkSchemes()
	s.LinkStyles = s.resolvedLinkStyles()
	s.EnableCustomBlocks = s.hasCustomBlocks()
	if s.config.view.editors == nil {
		s.config.view.editors = map[string]*markdownEditorState{}
	}
	s.config.view.editors[s.config.id] = s
	s.OnInvalidate = ctx.Invalidate
	s.ControlTheme = func() component.ControlTheme { return s.config.host.Theme }
	s.MapVisualCaret = s.visualCaret
	s.OnChanged = func() {
		s.changed = true
		s.countDirty = true
		s.syncTrigger()
		s.scheduleOnChange()
	}
	if s.config.props.Zoom != nil {
		s.Zoom = *s.config.props.Zoom
	}
	s.reset()
}

func (s *markdownEditorState) cancelPendingChange() {
	s.pendingChangeToken = nil
	if s.pendingChangeStop != nil {
		s.pendingChangeStop()
		s.pendingChangeStop = nil
	}
}

// flushPendingChange emits a queued debounced change immediately before focus loss or discrete actions.
func (s *markdownEditorState) flushPendingChange() {
	if s.pendingChangeToken == nil {
		return
	}
	s.cancelPendingChange()
	if s.config.change != nil {
		s.config.change(s.markdown(), s.Document)
	}
}

func (s *markdownEditorState) scheduleOnChange() {
	s.cancelPendingChange()
	if s.config.change == nil {
		return
	}
	delay := s.config.props.ChangeDebounce
	if delay == 0 {
		s.config.change(s.markdown(), s.Document)
		return
	}
	token := new(byte)
	s.pendingChangeToken = token
	schedule := scheduleTextChange
	if s.config.view != nil && s.config.view.scheduleChange != nil {
		schedule = s.config.view.scheduleChange
	}
	// Defer Markdown projection and JSON serialization until typing settles.
	s.pendingChangeStop = schedule(time.Duration(delay)*time.Millisecond, func() {
		if s.pendingChangeToken != token {
			return
		}
		s.pendingChangeToken = nil
		s.pendingChangeStop = nil
		if s.config.change != nil {
			s.config.change(s.markdown(), s.Document)
		}
	})
}

func (s *markdownEditorState) markdown() string {
	if s.MarkdownView {
		return s.Editor.Text()
	}
	return markdowndoc.ToMarkdown(s.Document)
}

// reset clones structured input before editing so shared WoxView trees remain immutable.
func (s *markdownEditorState) reset() {
	s.cancelPendingChange()
	s.clearTrigger(false)
	s.unpinImages()
	s.evictUnpinnedImages()
	p := s.config.props
	s.ReadOnly = p.ReadOnly
	if s.ReadOnly && s.linkOpen {
		s.linkOpen = false
	}
	s.MarkdownView = p.SourceMode
	var doc markdowndoc.Document
	enableCustom := s.config.node != nil && len(s.config.node.Children) > 0
	if p.Document == nil {
		doc = markdowndoc.ParseMarkdownWithOptions(p.Value, markdowndoc.ParseOptions{EnableCustomBlocks: enableCustom})
	} else {
		doc = component.CloneMarkdownDocument(*p.Document)
	}
	s.EnableCustomBlocks = enableCustom || documentHasCustomBlocks(doc)
	s.Load(markdowndoc.NormalizeDocument(doc))
	if p.SourceMode && p.Document == nil {
		s.Editor.SetText(p.Value, false)
	}
	s.changed = false
	s.countDirty = true
	clear(s.missingNotified)
	clear(s.fileLocalCache)
	clear(s.lastCustomHeights)
}

func documentHasCustomBlocks(doc markdowndoc.Document) bool {
	for _, block := range doc.Blocks {
		if block.Type == markdowndoc.BlockCustom {
			return true
		}
	}
	return false
}

func (s *markdownEditorState) DidUpdateWidget(_ widget.StateContext, previous, value any) {
	old := previous.(editorConfig).props
	s.config = value.(editorConfig)
	s.CustomLinkSchemes = s.activeCustomLinkSchemes()
	s.LinkStyles = s.resolvedLinkStyles()
	s.EnableCustomBlocks = s.hasCustomBlocks()
	clear(s.fileLocalCache)
	oldHandler, newHandler := HandlerID(""), HandlerID("")
	if old.OnChange != nil {
		oldHandler = old.OnChange.ID
	}
	if s.config.props.OnChange != nil {
		newHandler = s.config.props.OnChange.ID
	}
	if old.ChangeDebounce != s.config.props.ChangeDebounce || oldHandler != newHandler || old.ReadOnly != s.config.props.ReadOnly {
		s.cancelPendingChange()
	}
	if old.ReadOnly != s.config.props.ReadOnly {
		s.ReadOnly = s.config.props.ReadOnly
		if s.ReadOnly && s.linkOpen {
			s.closeInput()
		}
	}
	if zoom := s.config.props.Zoom; zoom != nil && (old.Zoom == nil || *old.Zoom != *zoom) {
		s.setZoom(*zoom, false)
	}
	if old.AttachmentDirectory != s.config.props.AttachmentDirectory {
		clear(s.missingNotified)
		clear(s.fileLocalCache)
		s.images = make(map[editorImageKey]*editorImageEntry)
		s.imageBytes = 0
		if s.OnInvalidate != nil {
			s.OnInvalidate()
		}
	} else {
		s.retryRecoveredAttachments()
	}
	if old.Revision != s.config.props.Revision {
		s.reset()
		return
	}
	if old.SourceMode != s.config.props.SourceMode && s.MarkdownView != s.config.props.SourceMode {
		s.ToggleMarkdownView()
	}
}

func (s *markdownEditorState) Dispose() {
	s.cancelPendingChange()
	s.cancel()
	s.images = nil
	s.lastCustomHeights = nil
	s.imageBytes = 0
	delete(s.config.view.editors, s.config.id)
}

// EditorSnapshot preserves edits when window close overtakes a queued change callback.
type EditorSnapshot struct {
	Key, Markdown string
	Document      markdowndoc.Document
}

func (v *View) EditorSnapshots() []EditorSnapshot {
	ids := make([]string, 0, len(v.editors))
	for id, s := range v.editors {
		if s.changed && s.config.props.OnChange != nil {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b string) int {
		if c := strings.Compare(v.editors[a].config.key, v.editors[b].config.key); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	editors := make([]EditorSnapshot, 0, len(ids))
	for _, id := range ids {
		s := v.editors[id]
		editors = append(editors, EditorSnapshot{s.config.key, s.markdown(), s.Document})
	}
	return editors
}

// DropEditorFiles routes native drops to the focused editor, or the sole editor in a window.
func (v *View) DropEditorFiles(paths []string) {
	for _, s := range v.editors {
		if len(v.editors) == 1 || s.EditorFocus.HasFocus() {
			s.insertFiles(paths)
			return
		}
	}
}

func (s *markdownEditorState) Build(ctx widget.StateContext, _ any) widget.Widget {
	c := s.config
	theme := c.host.Theme
	style := c.props.Style.resolve(theme)
	revealCaret := s.RevealEditorCaret
	findReveal := s.findReveal
	requestTextFocus := s.RequestTextFocus
	if revealCaret || findReveal || requestTextFocus {
		ctx.PostFrame(func() {
			s.RevealEditorCaret = false
			s.findReveal = false
			if !s.MarkdownView {
				s.RequestTextFocus = false
			}
		})
	}
	return widget.FocusObserver{
		Key: widget.Key(c.id + "/editor-focus"),
		OnChange: func(focused bool) {
			if !focused {
				s.clearTrigger(true)
				s.flushPendingChange()
			}
		},
		Child: widget.LayoutBuilder{Build: func(available ui.Size) widget.Widget {
			width := widthOr(style, available)
			s.viewportWidth = width
			height := style.Height
			if height <= 0 {
				height = available.Height
			}
			if height <= 0 || height > 16384 {
				height = 240
			}
			bar := float32(0)
			if c.props.ShowToolbar == nil || *c.props.ShowToolbar {
				bar = theme.Scaled(32)
			}
			auxHeight := float32(0)
			if s.findOpen || s.linkOpen {
				auxHeight = theme.Scaled(32)
			}
			bodyHeight := max(float32(1), height-bar-auxHeight)
			bodyWidget := s.body(ctx, width, bodyHeight, revealCaret, findReveal, requestTextFocus)
			if popup, ok := s.completionPopover(width, bodyHeight); ok {
				bodyWidget = widget.Stack{
					Width:  width,
					Height: bodyHeight,
					Children: []widget.StackChild{
						{Child: bodyWidget},
						popup,
					},
				}
			}
			children := []widget.Widget{bodyWidget}
			if auxHeight > 0 {
				children = append(children, s.inputBar(width, auxHeight))
			}
			if bar > 0 {
				children = append(children, s.toolbar(width, bar))
			}
			return widget.Flex{Axis: widget.Vertical, Children: children}
		}},
	}
}

func (s *markdownEditorState) editorContentPadding(t component.ControlTheme) widget.Insets {
	if s.config.props.ContentPadding != nil {
		return s.config.props.ContentPadding.resolve(t)
	}
	return widget.Insets{Left: t.Scaled(26), Right: t.Scaled(16), Top: t.Scaled(10), Bottom: t.Scaled(14)}
}

// visualCaret keeps a wrapped-line caret near the same screen position across view toggles.
func (s *markdownEditorState) visualCaret(source string, offset int, sourceRuns []component.TextFieldRichRun, dest string, destRuns []component.TextFieldRichRun) (int, bool) {
	window := s.config.host.Window
	t := s.config.host.Theme
	pad := s.editorContentPadding(t)
	width := s.viewportWidth - pad.Left - pad.Right
	if window == nil || width <= 0 || !markdownSourceLooksWrapped(source, offset) {
		return 0, false
	}
	if markdownRunsHaveParagraphGap(sourceRuns) != markdownRunsHaveParagraphGap(destRuns) {
		return 0, false
	}
	// markdownEditorBaseLineHeight is 1.5x the 14px base body size, matching Obsidian's --line-height-normal.
	const markdownEditorBaseLineHeight = float32(21)
	lineHeight := t.Scaled(markdownEditorBaseLineHeight) * s.Zoom
	style := s.EditorStyle()
	style.Size = t.Scaled(style.Size)
	layout, ok := component.TextFieldCaretLayoutAt(source, offset, window, style, width, lineHeight, sourceRuns)
	if !ok || !layout.AtLineEnd || layout.LineWidth >= width*0.7 {
		return 0, false
	}
	point := ui.Point{X: max(layout.Point.X, width*0.45), Y: layout.Point.Y}
	return component.TextFieldOffsetAtContentPoint(dest, point, window, style, width, lineHeight, destRuns), true
}

func markdownRunsHaveParagraphGap(runs []component.TextFieldRichRun) bool {
	for _, run := range runs {
		if run.BlockGap > 0 || run.BlockGapBefore > 0 {
			return true
		}
	}
	return false
}

func markdownSourceLooksWrapped(source string, offset int) bool {
	runes := []rune(source)
	if offset < 0 || offset >= len(runes) || runes[offset] != '\n' {
		return false
	}
	return offset+1 >= len(runes) || runes[offset+1] != '\n'
}

// body hosts both representations on the same editing session and keyboard history.
func (s *markdownEditorState) body(ctx widget.StateContext, width, height float32, revealCaret, findReveal, requestTextFocus bool) widget.Widget {
	c := s.config
	t := c.host.Theme
	pad := s.editorContentPadding(t)
	const markdownEditorBaseLineHeight = float32(21)
	line := t.Scaled(markdownEditorBaseLineHeight) * s.Zoom
	label := c.translate(c.props.Label)
	query, target := s.currentFind()
	sourceFind := &component.TextFieldFind{Query: query}
	if target != nil {
		sourceFind.Active = target.Offset
	} else {
		sourceFind.Active = -1
	}
	if s.MarkdownView {
		field := component.WoxTextField(component.TextFieldProps{
			ID:          c.id + "/source",
			Label:       label,
			Width:       width,
			Height:      max(height, component.TextFieldVisualHeight(s.Editor.Text(), c.host.Window, s.EditorStyle(), width, line, pad, nil)),
			Padding:     pad,
			Transparent: true,
			Style:       s.EditorStyle(),
			LineHeight:  line,
			TextColor:   t.Text,
			Value:       s.Editor.Text(),
			Controller:  s.Editor,
			FocusNode:   s.EditorFocus,
			Autofocus:   c.props.Autofocus,
			ReadOnly:    s.ReadOnly,
			MaxLines:    10000,
			Window:      c.host.Window,
			Theme:       t,
			Find:        sourceFind,
			OnChanged:   s.OnMarkdownChanged,
			OnSelectionChanged: func(sel ui.TextSelection) {
				s.Selection = sel
				s.syncTrigger()
			},
			OnUndo: s.UndoDocument,
			OnRedo: s.RedoDocument,
			OnKey:  s.key,
		})
		return component.WoxScrollView(component.ScrollViewProps{
			Key:             widget.Key(c.id + "/scroll"),
			Width:           width,
			Height:          height,
			EdgeFade:        c.props.EdgeFade.resolve(t),
			Content:         field,
			Theme:           t,
			OnOffsetChanged: func(off float32) { s.scrollOffset = off },
		})
	}
	var renderCustom func(block int, custom markdowndoc.CustomBlock, width float32) widget.Widget
	if c.node != nil && len(c.node.Children) > 0 {
		slots := make(map[string]int, len(c.node.Children))
		for i, child := range c.node.Children {
			slots[child.Key] = i
		}
		renderCustom = func(_ int, custom markdowndoc.CustomBlock, _ float32) widget.Widget {
			idx, ok := slots[custom.Key]
			if !ok {
				return nil
			}
			child := c.node.Children[idx]
			return c.builder.node(child, nodeID(c.id, child, idx))
		}
	}
	var customKeys []widget.Key
	customBlockHeight := func(anchorKey widget.Key, child widget.Widget, w float32) float32 {
		customKeys = append(customKeys, anchorKey)
		if bounds, ok := ctx.HostBoundsForKey(anchorKey); ok && bounds.Height > 0 {
			if s.lastCustomHeights != nil {
				s.lastCustomHeights[anchorKey] = bounds.Height
			}
			return bounds.Height
		}
		if cached, ok := s.lastCustomHeights[anchorKey]; ok && cached > 0 {
			return cached
		}
		measured := widget.MeasureStateless(c.host.Window, child, w).Height
		if s.lastCustomHeights != nil && measured > 0 {
			s.lastCustomHeights[anchorKey] = measured
		}
		return measured
	}
	editorWidget := component.WoxMarkdownEditor(component.MarkdownEditorProps{
		ID:                 c.id,
		Label:              label,
		Document:           s.Document,
		Width:              width,
		Height:             height,
		Padding:            pad,
		EdgeFade:           c.props.EdgeFade.resolve(t),
		Style:              s.EditorStyle(),
		LineHeight:         line,
		Zoom:               s.Zoom,
		Theme:              t,
		TextColor:          t.Text,
		Window:             c.host.Window,
		ReadOnly:           s.ReadOnly,
		Controller:         s.Editor,
		FocusNode:          s.EditorFocus,
		Autofocus:          c.props.Autofocus,
		Focused:            (s.EditorFocus.HasFocus() || requestTextFocus) && s.FocusedImageBlock < 0 && s.FocusedFileBlock < 0 && s.FocusedCustomBlock < 0 && s.FocusedTableBlock < 0,
		Selection:          s.Selection,
		FindQuery:          query,
		FindTarget:         target,
		FindReveal:         findReveal,
		RevealCaret:        revealCaret,
		ActiveSegmentStart: s.ActiveTextSegment.Start,
		OnTextFocus:        s.FocusText,
		OnChanged:          s.OnSegmentChanged,
		OnSelectionChanged: func(sel ui.TextSelection) {
			s.OnEditorSelectionChanged(sel)
			s.syncTrigger()
		},
		OnScrollOffset: func(off float32) {
			s.scrollOffset = off
		},
		OnCaretLayout: func(pt ui.Point, lh float32) {
			s.caretPoint = pt
			s.caretLineHeight = lh
		},
		CustomLinkSchemes:      s.CustomLinkSchemes,
		LinkStyles:             s.resolvedLinkStyles(),
		FocusedCustomBlock:     s.FocusedCustomBlock,
		RenderCustomBlock:      renderCustom,
		CustomBlockHeight:      customBlockHeight,
		OnCustomBlockFocus:     s.FocusCustomBlock,
		OnCustomBlockDelete:    s.DeleteCustomBlock,
		CustomBlockDeleteLabel: c.translate("i18n:ui_markdown_editor_file_delete"),
		DocumentSelected:       s.DocumentSelected,
		OnSelectAll:            s.SelectEntireDocument,
		OnCopy:                 s.copySelection,
		OnCut:                  s.cutSelection,
		OnKey:                  s.key,
		OnUndo:                 s.UndoDocument,
		OnRedo:                 s.RedoDocument,
		OnPaste:                s.paste,
		OnTapOffset:            s.tap,
		OnTapBelowText:         s.AppendParagraphBelowText,
		CursorAtOffset:         s.EditorCursorAt,
		FocusedTableBlock:      s.FocusedTableBlock,
		FocusedTableRow:        s.FocusedTableRow,
		FocusedTableCol:        s.FocusedTableCol,
		OnTableChange:          s.ReplaceTable,
		OnTableFocus:           s.FocusTableCell,
		OnTableKey: func(b, r, col int, e ui.KeyEvent) bool {
			if e.Modifiers.HasPrimary() && (e.Key == "f" || e.Key == "k" || e.Key == "+" || e.Key == "=" || e.Key == "-" || e.Key == "0") {
				return s.key(e)
			}
			return s.OnTableKey(b, r, col, e)
		},
		OnTableInsertRow:      s.TableInsertRow,
		OnTableInsertColumn:   s.TableInsertColumn,
		OnTableDeleteRow:      s.TableDeleteRow,
		OnTableDeleteColumn:   s.TableDeleteColumn,
		OnTableDelete:         s.TableDelete,
		OnTablePaste:          func(_, _, _ int, v string) bool { return s.PasteDocument(v) },
		OnDeleteEmptySegment:  s.DeleteEmptyTextSegment,
		TableActionLabels:     component.MarkdownTableActionLabels{InsertRow: c.translate("i18n:ui_markdown_editor_table_insert_row"), InsertColumn: c.translate("i18n:ui_markdown_editor_table_insert_column"), DeleteRow: c.translate("i18n:ui_markdown_editor_table_delete_row"), DeleteColumn: c.translate("i18n:ui_markdown_editor_table_delete_column"), DeleteTable: c.translate("i18n:ui_markdown_editor_table_delete")},
		ResolveImage:          s.image,
		ImageDownloading:      s.imageDownloading,
		DownloadingImageLabel: c.translate("i18n:ui_preview_image_cloud_downloading"),
		ReleaseImage:          s.releaseImage,
		MissingImageLabel:     c.translate("i18n:ui_markdown_editor_image_missing"),
		FocusedImageBlock:     s.FocusedImageBlock,
		OnImageFocus:          s.FocusImage,
		OnImageLeave:          s.FocusTextBesideImage,
		OnImageScale:          s.ScaleImage,
		OnImageDelete:         s.DeleteImage,
		ImageActionLabels:     component.MarkdownImageActionLabels{Smaller: c.translate("i18n:ui_markdown_editor_image_smaller"), Larger: c.translate("i18n:ui_markdown_editor_image_larger"), Delete: c.translate("i18n:ui_markdown_editor_image_delete"), DeleteConfirm: c.translate("i18n:ui_markdown_editor_file_delete_confirm")},
		FocusedFileBlock:      s.FocusedFileBlock,
		FileLocal:             s.fileLocal,
		FileCloudLabel:        c.translate("i18n:ui_markdown_editor_file_cloud"),
		OnFileFocus:           s.FocusFile,
		OnFileLeave:           s.LeaveFile,
		OnFileOpen:            func(block int) { s.emitAttachmentPress(block, "open") },
		OnFileReveal:          func(block int) { s.emitAttachmentPress(block, "reveal") },
		OnFileDelete:          s.DeleteFile,
		FileActionLabels: component.MarkdownFileActionLabels{
			Open:          c.translate("i18n:ui_markdown_editor_file_open"),
			Download:      c.translate("i18n:ui_markdown_editor_file_download"),
			Reveal:        c.translate("i18n:ui_markdown_editor_file_reveal"),
			Delete:        c.translate("i18n:ui_markdown_editor_file_delete"),
			DeleteConfirm: c.translate("i18n:ui_markdown_editor_file_delete_confirm"),
		},
		ReorderTaskLabel:   c.translate("i18n:ui_markdown_editor_reorder_task"),
		ReorderingTask:     s.TaskReorderFrom,
		HoveredTask:        s.TaskHover,
		ReorderDest:        s.TaskReorderTo,
		OnHoverTask:        s.HoverTask,
		OnReorderTaskStart: s.StartTaskReorder,
		OnReorderTaskEnd:   s.EndTaskReorder,
		OnReorderTaskDrag: func(block int, y float32) {
			s.TaskReorderTo = component.MarkdownTaskLiveDest(s.Document, s.BlockRanges, block, y, line, width-pad.Left-pad.Right, s.Editor.Text(), s.RichRuns, s.EditorStyle(), c.host.Window)
			s.OnInvalidate()
		},
	})
	if len(customKeys) > 0 {
		keys := customKeys
		ctx.PostFrame(func() {
			changed := false
			for _, key := range keys {
				if bounds, ok := ctx.HostBoundsForKey(key); ok && bounds.Height > 0 {
					prev := s.lastCustomHeights[key]
					if math.Abs(float64(bounds.Height-prev)) > 0.5 {
						if s.lastCustomHeights != nil {
							s.lastCustomHeights[key] = bounds.Height
						}
						changed = true
					}
				}
			}
			if changed {
				ctx.Invalidate()
			}
		})
	}
	return editorWidget
}

// setZoom reprojects styled runs without replacing the document, caret or undo history.
func (s *markdownEditorState) setZoom(value float32, notify bool) {
	zoom := max(float32(.75), min(float32(2), value))
	if zoom == s.Zoom {
		return
	}
	s.Zoom = zoom
	if !s.MarkdownView {
		_, s.RichRuns, s.BlockRanges = s.ProjectActiveText()
	}
	s.OnInvalidate()
	if notify && s.config.zoomChange != nil {
		s.config.zoomChange(zoom)
	}
}

func (s *markdownEditorState) copySelection() bool {
	return s.DocumentSelected && clipboard.WriteText(markdowndoc.ToMarkdown(s.Document)) == nil
}
func (s *markdownEditorState) cutSelection() bool {
	return s.copySelection() && s.ClearDocumentSelection()
}

func (s *markdownEditorState) tap(offset int) bool {
	if index, ok := component.MarkdownTaskAtOffset(s.Document, s.BlockRanges, offset); ok {
		return s.ToggleTaskBlock(index)
	}
	var url string
	if s.config.link != nil || len(s.LinkStyles) > 0 {
		url = component.MarkdownInteractiveLinkAtOffset(s.Document, s.BlockRanges, offset, component.MarkdownProjectionOptions{
			CustomLinkSchemes: s.CustomLinkSchemes,
			LinkStyles:        s.LinkStyles,
		})
	} else {
		url = component.MarkdownLinkAtOffset(s.Document, s.BlockRanges, offset)
	}
	if url != "" {
		if s.config.link != nil {
			s.flushPendingChange()
			s.config.link(url)
		} else if s.config.host.OnOpenLink != nil && (strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "mailto:")) {
			s.config.host.OnOpenLink(url)
		}
		return true
	}
	return component.MarkdownDividerAtOffset(s.Document, s.BlockRanges, offset)
}

// key leaves composing and ordinary text input with the native text field.
func (s *markdownEditorState) key(e ui.KeyEvent) bool {
	if !e.Down || e.Composing {
		return false
	}
	if s.completionVisible() {
		items := s.config.props.Completions
		switch e.Key {
		case ui.KeyEscape:
			s.dismissTrigger()
			return true
		case ui.KeyArrowDown:
			s.completionIndex = (s.completionIndex + 1) % len(items)
			s.hoveredCompletion = -1
			s.OnInvalidate()
			return true
		case ui.KeyArrowUp:
			s.completionIndex = (s.completionIndex - 1 + len(items)) % len(items)
			s.hoveredCompletion = -1
			s.OnInvalidate()
			return true
		case ui.KeyEnter, ui.KeyTab:
			idx := min(max(0, s.completionIndex), len(items)-1)
			s.applyCompletion(items[idx])
			return true
		}
	}
	if e.Modifiers.HasPrimary() {
		if s.config.props.Zoom != nil || s.config.zoomChange != nil {
			// Round the delta so repeated steps survive JSON and preference round trips.
			switch e.Key {
			case "+", "=":
				s.setZoom(float32(math.Round(float64(s.Zoom)*100+10))/100, true)
				return true
			case "-":
				s.setZoom(float32(math.Round(float64(s.Zoom)*100-10))/100, true)
				return true
			case "0":
				s.setZoom(1, true)
				return true
			}
		}
		switch e.Key {
		case "f":
			s.openInput(true)
			return true
		case "k":
			if !s.MarkdownView && !s.ReadOnly {
				s.openInput(false)
				return true
			}
			return false
		case "e":
			s.ToggleMarkdownView()
			return true
		case "z":
			if s.ReadOnly {
				return false
			}
			if e.Modifiers&ui.KeyModifierShift != 0 {
				return s.RedoDocument()
			}
			return s.UndoDocument()
		case "y":
			if s.ReadOnly {
				return false
			}
			return s.RedoDocument()
		}
	}
	if s.MarkdownView {
		return false
	}
	if e.Modifiers.HasPrimary() {
		if e.Key == "a" {
			return s.SelectEntireDocument()
		}
		if s.ReadOnly {
			return false
		}
		switch e.Key {
		case "b":
			s.ToggleInline("bold")
		case "i":
			s.ToggleInline("italic")
		case "u":
			s.ToggleInline("underline")
		case "x":
			if e.Modifiers&ui.KeyModifierShift == 0 {
				return false
			}
			s.ToggleInline("strike")
		case "v":
			return s.paste("")
		case ui.KeyEnter:
			s.ToggleTask()
		default:
			return false
		}
		return true
	}
	if s.ReadOnly {
		return false
	}
	if e.Modifiers == ui.KeyModifierAlt {
		switch e.Key {
		case ui.KeyArrowUp:
			return s.NudgeTaskBlock(-1)
		case ui.KeyArrowDown:
			return s.NudgeTaskBlock(1)
		}
	}
	if e.Key == ui.KeyTab && e.Modifiers&^ui.KeyModifierShift == 0 {
		if e.Modifiers == 0 {
			return s.ChangeListIndent(1)
		}
		return s.ChangeListIndent(-1)
	}
	if e.Modifiers == 0 {
		if s.FocusedCustomBlock >= 0 {
			switch e.Key {
			case ui.KeyDelete, ui.KeyBackspace:
				s.DeleteCustomBlock(s.FocusedCustomBlock)
				return true
			case ui.KeyArrowUp, ui.KeyArrowLeft:
				s.LeaveCustomBlock(s.FocusedCustomBlock, false)
				return true
			case ui.KeyArrowDown, ui.KeyArrowRight:
				s.LeaveCustomBlock(s.FocusedCustomBlock, true)
				return true
			}
		}
		if s.FocusedFileBlock >= 0 {
			switch e.Key {
			case ui.KeyEnter:
				s.emitAttachmentPress(s.FocusedFileBlock, "open")
				return true
			case ui.KeyDelete, ui.KeyBackspace:
				s.DeleteFile(s.FocusedFileBlock)
				return true
			case ui.KeyArrowUp, ui.KeyArrowLeft:
				s.LeaveFile(s.FocusedFileBlock, false)
				return true
			case ui.KeyArrowDown, ui.KeyArrowRight:
				s.LeaveFile(s.FocusedFileBlock, true)
				return true
			}
		}
		if e.Key == ui.KeyEnter {
			return s.ContinueBlock()
		}
		if e.Key == ui.KeyDelete || e.Key == ui.KeyBackspace {
			if s.FocusedImageBlock >= 0 {
				s.DeleteImage(s.FocusedImageBlock)
				return true
			}
			return s.ClearDocumentSelection()
		}
	}
	return false
}

func (s *markdownEditorState) toolbar(width, height float32) widget.Widget {
	c := s.config
	t := c.host.Theme
	type action struct {
		name, icon string
		run        func()
	}
	actions := []action{
		{"block", icons.ControlFormatHeading, s.CycleBlock},
		{"bold", icons.ControlFormatBold, func() { s.ToggleInline("bold") }},
		{"italic", icons.ControlFormatItalic, func() { s.ToggleInline("italic") }},
		{"underline", icons.ControlFormatUnderline, func() { s.ToggleInline("underline") }},
		{"strike", icons.ControlFormatStrikethrough, func() { s.ToggleInline("strike") }},
		{"code", icons.ControlCode, func() { s.ToggleInline("code") }},
		{"link", icons.ControlLink, func() { s.openInput(false) }},
		{"bullet", icons.ControlList, func() { s.SetBlock(markdowndoc.BlockBullet) }},
		{"ordered", icons.ControlFormatOrdered, func() { s.SetBlock(markdowndoc.BlockOrdered) }},
		{"task", icons.ControlCheckboxUnchecked, func() { s.SetBlock(markdowndoc.BlockTask) }},
		{"quote", icons.ControlFormatQuote, func() { s.SetBlock(markdowndoc.BlockQuote) }},
		{"divider", icons.ControlFormatDivider, func() { s.SetBlock(markdowndoc.BlockDivider) }},
		{"table", icons.ControlFormatTable, s.InsertTable},
	}
	active := component.MarkdownActiveFormats(s.Document, s.BlockRanges, s.Selection)
	if s.FocusedTableBlock >= 0 {
		active = component.MarkdownActiveFormatsForTable(s.Document, s.FocusedTableBlock, s.FocusedTableRow, s.FocusedTableCol)
	}
	active["source"] = s.MarkdownView
	var children []widget.Widget
	add := func(name, icon, label string, run func(), disabled bool) {
		selected := active[name] && !disabled
		color := t.Text
		if selected {
			color = t.Focus
			if name == "task" {
				icon = icons.ControlCheckboxChecked
			}
		}
		children = append(children, component.WoxIconButton(component.IconButtonProps{
			ID: c.id + "/format/" + name, Label: c.translate(label), Icon: component.IconGlyph(icon, t.Scaled(16), color),
			Width: t.Scaled(28), Height: height, Radius: t.Scaled(6), Disabled: disabled,
			Selected: selected, SelectedBackground: component.TitleBarAlpha(t.Text, 40),
			HoverBackground: t.Hover, FocusRingColor: t.Focus, OnTap: run,
		}))
	}
	if c.props.ShowSourceToggle == nil || *c.props.ShowSourceToggle {
		add("source", icons.ControlCode, "i18n:ui_markdown_editor_view_markdown", s.ToggleMarkdownView, false)
	}
	for _, a := range actions {
		add(a.name, a.icon, "i18n:ui_markdown_editor_format_"+a.name, a.run, s.MarkdownView || s.ReadOnly)
	}
	tools := widget.Flex{Axis: widget.Horizontal, Children: children}
	if c.props.ShowCharacterCount {
		tools.Gap = t.Scaled(2)
		if s.countDirty {
			s.characterCount = markdowndoc.DocumentCharacterCount(s.Document)
			s.countDirty = false
		}
		label := fmt.Sprintf(c.translate("i18n:ui_markdown_editor_character_count"), s.characterCount)
		style := ui.TextStyle{Size: t.Scaled(11)}
		labelWidth := float32(utf8.RuneCountInString(label)) * t.Scaled(7)
		if c.host.Window != nil {
			if metrics, err := c.host.Window.MeasureText(label, style); err == nil && metrics.Size.Width > 0 {
				labelWidth = metrics.Size.Width
			}
		}
		available := width - t.Scaled(24)
		toolsWidth := float32(len(children))*t.Scaled(28) + float32(len(children)-1)*tools.Gap
		reserve := labelWidth + t.Scaled(8)
		if c.props.ToolbarAlign == ToolbarCenter {
			reserve *= 2
		}
		if toolsWidth+reserve <= available {
			align, labelAlign := float32(0), float32(1)
			if c.props.ToolbarAlign == ToolbarEnd {
				align, labelAlign = 1, 0
			} else if c.props.ToolbarAlign == ToolbarCenter {
				align, labelAlign = .5, 0
			}
			return widget.Container{Width: width, Height: height, Padding: widget.Insets{Left: t.Scaled(12), Right: t.Scaled(12)}, Child: widget.Stack{Width: available, Height: height, Children: []widget.StackChild{
				{Child: widget.Align{Width: available, Height: height, Horizontal: labelAlign, Vertical: .5, Child: widget.Text{Value: label, Style: style, Color: t.TextSecondary}}},
				{Child: widget.Align{Width: available, Height: height, Horizontal: align, Vertical: .5, Child: tools}},
			}}}
		}
	}
	if c.props.ToolbarAlign == ToolbarEnd || c.props.ToolbarAlign == ToolbarCenter {
		tools.Gap = t.Scaled(2)
		if float32(len(children))*t.Scaled(28)+float32(len(children)-1)*tools.Gap <= width-t.Scaled(24) {
			align := float32(1)
			if c.props.ToolbarAlign == ToolbarCenter {
				align = .5
			}
			return widget.Container{Width: width, Height: height, Padding: widget.Insets{Left: t.Scaled(12), Right: t.Scaled(12)}, Child: widget.Align{Height: height, Horizontal: align, Vertical: .5, Child: tools}}
		}
	}
	return component.WoxScrollView(component.ScrollViewProps{Key: widget.Key(c.id + "/toolbar"), Horizontal: true, Width: width, Height: height, Theme: t, Content: tools})
}
