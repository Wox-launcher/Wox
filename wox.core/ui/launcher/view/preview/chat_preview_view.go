package preview

import (
	"math"
	"strings"
	"time"

	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// ChatHistoryRowHeight keeps drawer layout and controller scrolling in logical units.
const ChatHistoryRowHeight = woxcomponent.SidebarRowHeight

// ChatHistoryFloatingInset leaves space around the chat sidebar.
const ChatHistoryFloatingInset = float32(8)

const (
	chatContentBottomInset  = float32(8)
	chatComposerBottomInset = float32(8)
	// ChatHistoryFloatingBottomInset aligns the sidebar with the composer surface.
	ChatHistoryFloatingBottomInset = chatContentBottomInset + chatComposerBottomInset
)

// ChatHistorySectionGap separates the project and recent conversation sections.
const ChatHistorySectionGap = float32(12)

// ChatHistorySearchHeaderHeight keeps the new-chat action and search field above the scrollport.
func ChatHistorySearchHeaderHeight(scale float32) float32 {
	return ChatScaledSize(scale, 38) + ChatScaledSize(scale, 8) + ChatScaledSize(scale, 32) + ChatScaledSize(scale, 8)
}

// Sidebar rows share one inset and trailing-action size. Vertical drawer padding stays 12
// because the history scrollport subtracts 24; horizontal padding is the tighter 4-unit inset.
const (
	chatSidebarRowInset       = float32(12)
	chatSidebarActionSize     = float32(28)
	chatSidebarActionGlyph    = float32(16)
	chatSidebarActionGap      = float32(8)
	chatSidebarIconGap        = float32(8)
	chatSidebarDrawerPaddingX = float32(8)
	chatSidebarDrawerPaddingY = float32(12)
)

const chatMessageGap = float32(12)

const chatCopyFeedbackDuration = 1200 * time.Millisecond

const (
	chatMessageFontSize   = float32(13)
	chatMessageLineHeight = float32(19)

	// The composer starts at one line and grows with typed or wrapped lines.
	chatComposerMinLines   = 1
	chatComposerMaxLines   = 5
	chatComposerLineHeight = float32(20)
	// Favor the outer inset; the centered toolbar already supplies space below the editor.
	chatComposerEditorPaddingTop    = float32(12)
	chatComposerEditorPaddingBottom = float32(3)
	chatComposerEditorPaddingX      = float32(14)
	chatComposerToolbarHeight       = float32(42)
	chatComposerButtonSize          = float32(24)
	chatComposerButtonGap           = float32(4)
	chatComposerToolbarGap          = float32(1)
	chatComposerOuterPaddingY       = float32(14)
	chatQuoteCardHeight             = float32(56)
	// File and image drafts share one compact tile strip instead of stacked rows.
	chatAttachmentTileSize            = float32(80)
	chatAttachmentTileGap             = float32(8)
	chatAttachmentTileRadius          = float32(8)
	chatAttachmentTileLabelHeight     = float32(22)
	chatAttachmentTileIconSize        = float32(24)
	chatAttachmentTileDismissSize     = float32(20)
	chatComposerAttachmentInset       = float32(8)
	chatComposerAttachmentStripHeight = chatComposerAttachmentInset + chatAttachmentTileSize
)

// ChatScaledSize rounds a normal-density chat metric into the active interface size.
// A missing or normal scale keeps the authored size so existing hosts and tests stay put.
func ChatScaledSize(scale, value float32) float32 {
	if scale <= 0 || scale == 1 {
		return value
	}
	return float32(math.Round(float64(value * scale)))
}

// ChatMessageFontSize is the user-message and Markdown body size for one interface size.
func ChatMessageFontSize(scale float32) float32 {
	return ChatScaledSize(scale, chatMessageFontSize)
}

// ChatMessageLineHeight is the body line box that matches ChatMessageFontSize.
func ChatMessageLineHeight(scale float32) float32 {
	return ChatScaledSize(scale, chatMessageLineHeight)
}

func chatComposerClampLines(lineCount int) int {
	return max(chatComposerMinLines, min(chatComposerMaxLines, lineCount))
}

// chatComposerEditorHeight is the field needed to show the given visible line count.
func chatComposerEditorHeight(lineCount int) float32 {
	return chatComposerEditorHeightFor(lineCount, 0)
}

func chatComposerEditorHeightFor(lineCount int, scale float32) float32 {
	return chatComposerContentHeightFor(chatComposerClampLines(lineCount), scale)
}

// chatComposerContentHeight is the unclamped editor height for a measured line count.
func chatComposerContentHeight(lineCount int) float32 {
	return chatComposerContentHeightFor(lineCount, 0)
}

func chatComposerContentHeightFor(lineCount int, scale float32) float32 {
	return float32(max(1, lineCount))*ChatScaledSize(scale, chatComposerLineHeight) + chatComposerEditorPaddingTop + chatComposerEditorPaddingBottom
}

// ChatComposerVisibleLines counts wrapped composer lines, capped at the scroll threshold.
func ChatComposerVisibleLines(text string, width float32, window *woxui.Window, richRuns []woxcomponent.TextFieldRichRun) int {
	return chatComposerVisibleLines(text, width, window, richRuns, 0)
}

func chatComposerVisibleLines(text string, width float32, window *woxui.Window, richRuns []woxcomponent.TextFieldRichRun, scale float32) int {
	innerWidth := max(float32(0), width-chatComposerEditorPaddingX*2)
	return chatComposerClampLines(woxcomponent.TextFieldVisualLineCount(text, window, woxui.TextStyle{Size: ChatMessageFontSize(scale)}, innerWidth, richRuns))
}

// ChatComposerHeight returns the one-line chat input pane height, including quote cards.
func ChatComposerHeight(attachmentCount int) float32 {
	return ChatComposerHeightForLines(attachmentCount, chatComposerMinLines)
}

// ChatComposerHeightForLines returns the pane height for a 1-5 line composer of quote cards.
func ChatComposerHeightForLines(attachmentCount, lineCount int) float32 {
	return chatComposerBaseHeight(lineCount) + float32(min(attachmentCount, 3))*chatQuoteCardHeight
}

// ChatComposerHeightForAttachments sizes the pane from quote cards plus one file/image tile strip.
func ChatComposerHeightForAttachments(attachments []ChatAttachmentProps, lineCount int) float32 {
	return chatComposerHeightForAttachments(attachments, lineCount, 0)
}

func chatComposerHeightForAttachments(attachments []ChatAttachmentProps, lineCount int, scale float32) float32 {
	return chatComposerBaseHeightFor(lineCount, scale) + chatComposerAttachmentsExtentFor(attachments, scale)
}

func chatComposerBaseHeight(lineCount int) float32 {
	return chatComposerBaseHeightFor(lineCount, 0)
}

func chatComposerBaseHeightFor(lineCount int, scale float32) float32 {
	return chatComposerOuterPaddingY + chatComposerEditorHeightFor(lineCount, scale) + chatComposerToolbarHeight + chatComposerToolbarGap
}

func chatComposerAttachmentsExtent(attachments []ChatAttachmentProps) float32 {
	return chatComposerAttachmentsExtentFor(attachments, 0)
}

func chatComposerAttachmentsExtentFor(attachments []ChatAttachmentProps, scale float32) float32 {
	quotes, tiles := 0, 0
	for _, attachment := range attachments {
		if chatAttachmentIsTile(attachment) {
			tiles++
			continue
		}
		quotes++
	}
	height := float32(0)
	if tiles > 0 {
		height += chatComposerAttachmentStripHeight
	}
	return height + float32(min(quotes, 3))*chatQuoteCardHeightFor(scale)
}

// chatQuoteCardHeightFor keeps the draft quote card tall enough for its scaled preview lines.
func chatQuoteCardHeightFor(scale float32) float32 {
	return chatQuoteCardHeight + (ChatScaledSize(scale, 14)*2 - 28)
}

func chatAttachmentIsTile(attachment ChatAttachmentProps) bool {
	return attachment.Kind == "file" || attachment.Kind == "folder" || attachment.Kind == "image"
}

// ChatPreviewProps contains the typed chat panes and optional catalog drawer.
type ChatPreviewProps struct {
	Dedicated       bool
	FlushHorizontal bool
	Width           float32
	Height          float32
	Key             string
	Panel           string
	Header          *ChatHeaderProps
	Messages        ChatMessagesProps
	Question        *ChatQuestionProps
	Input           ChatInputProps
	History         *ChatCatalogProps
	Catalog         *ChatCatalogProps
	OnDismiss       func()
}

// ChatPreview builds the chat reading flow and floating catalog layers.
func ChatPreview(props ChatPreviewProps) woxwidget.Widget {
	headerHeight := float32(52)
	inputHeight := props.Input.Height
	if inputHeight <= 0 {
		inputHeight = chatComposerHeightForAttachments(props.Input.Attachments, chatComposerVisibleLines(props.Input.Editing.Text, props.Input.Width, props.Input.Window, props.Input.RichRuns, props.Input.DensityScale), props.Input.DensityScale) + chatStatusHeight(props.Input) + ChatProjectToolbarExtra(props.Input, props.Input.Width)
	}
	inset := float32(10)
	if props.FlushHorizontal {
		inset = 0
	}
	innerWidth := max(float32(0), props.Width-2*inset)
	innerHeight := max(float32(0), props.Height-14)
	children := make([]woxwidget.Widget, 0, 5)
	if props.Header != nil {
		children = append(children, ChatHeader(*props.Header))
	} else {
		headerHeight = 0
	}
	children = append(children, ChatMessages(props.Messages))
	if props.Question != nil {
		children = append(children, ChatQuestion(*props.Question))
	}
	children = append(children, ChatInput(props.Input))
	history := props.History
	overlay := props.Catalog
	if history == nil && props.Panel == "history" {
		history = props.Catalog
		overlay = nil
	}
	if history != nil {
		contentWidth := max(float32(0), props.Width-history.Width)
		column := woxwidget.Widget(woxwidget.Flex{Axis: woxwidget.Vertical, Children: children})
		if props.Dedicated {
			column = woxwidget.Align{Width: max(float32(0), contentWidth-2*inset), Horizontal: 0.5, Child: column}
		}
		content := woxwidget.Container{Width: contentWidth, Height: props.Height, Padding: woxwidget.Insets{Left: inset, Top: 6, Right: inset, Bottom: chatContentBottomInset}, Child: column}
		if overlay == nil {
			return woxcomponent.SidebarSplit(ChatCatalog(*history), content)
		}
		contentInnerWidth := max(float32(0), contentWidth-2*inset)
		contentInnerHeight := max(float32(0), props.Height-14)
		left := inset + chatCatalogLeft(props, contentInnerWidth, *overlay)
		top := 6 + max(headerHeight, contentInnerHeight-inputHeight-overlay.Height-6)
		return woxcomponent.SidebarSplit(ChatCatalog(*history),
			woxwidget.Stack{Width: contentWidth, Height: props.Height, Children: []woxwidget.StackChild{
				{Child: content},
				{Child: woxwidget.Gesture{ID: "chat-panel-dismiss-" + props.Key, OnTap: props.OnDismiss, Child: woxwidget.Container{Width: contentWidth, Height: props.Height}}},
				{Left: left, Top: top, Child: ChatCatalog(*overlay)},
			}})
	}
	column := woxwidget.Widget(woxwidget.Flex{Axis: woxwidget.Vertical, Children: children})
	if props.Dedicated {
		column = woxwidget.Align{Width: innerWidth, Horizontal: 0.5, Child: column}
	}
	layers := []woxwidget.StackChild{{Left: inset, Top: 6, Child: column}}
	if overlay != nil {
		layers = append(layers, woxwidget.StackChild{Child: woxwidget.Gesture{ID: "chat-panel-dismiss-" + props.Key, OnTap: props.OnDismiss, Child: woxwidget.Container{Width: props.Width, Height: props.Height}}})
		left := inset + chatCatalogLeft(props, innerWidth, *overlay)
		top := 6 + max(headerHeight, innerHeight-inputHeight-overlay.Height-6)
		layers = append(layers, woxwidget.StackChild{Left: left, Top: top, Child: ChatCatalog(*overlay)})
	}
	return woxwidget.Stack{Width: props.Width, Height: props.Height, Children: layers}
}

// ChatHeaderProps contains the current conversation title and header actions.
type ChatHeaderProps struct {
	Width             float32
	Height            float32
	DensityScale      float32
	Key               string
	Title             string
	ShowDebug         bool
	DebugCopied       bool
	DebugCopiedLabel  string
	ShowExit          bool
	ShowOpenWindow    bool
	ExitLabel         string
	OpenWindowLabel   string
	HistoryLabel      string
	HistoryTooltip    string
	SidebarOpen       bool
	Theme             woxcomponent.Theme
	OnHistory         func()
	OnDebug           func() bool
	OnExit            func()
	OnOpenWindow      func()
	OnDrag            func()
	OnDoubleTap       func()
	OnExitHover       func(bool, string, woxui.Rect)
	OnOpenWindowHover func(bool, string, woxui.Rect)
	OnHistoryHover    func(bool, string, woxui.Rect)
}

// ChatHeader builds the compact chat title bar.
func ChatHeader(props ChatHeaderProps) woxwidget.Widget {
	return woxwidget.Stateful{
		Key: woxwidget.Key("chat-header-" + props.Key), Type: (*chatHeaderState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &chatHeaderState{} },
	}
}

// chatHeaderState retains copy feedback independently in each chat window.
type chatHeaderState struct {
	chatCopyFeedbackState
}

func (s *chatHeaderState) InitState(_ woxwidget.StateContext, _ any) {}

func (s *chatHeaderState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}

func (s *chatHeaderState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(ChatHeaderProps)
	props.DebugCopied = s.copied
	if original := props.OnDebug; original != nil {
		props.OnDebug = func() bool {
			if !original() {
				return false
			}
			s.confirmCopied(context, nil, "")
			return true
		}
	}
	return chatHeaderContent(props)
}

// chatHeaderContent composes header actions from prepared props and local feedback.
func chatHeaderContent(props ChatHeaderProps) woxwidget.Widget {
	menuHoverBackground := props.Theme.ResultSubtitle
	menuHoverBackground.A = uint8(float32(menuHoverBackground.A) * 0.1)
	debugWidth := float32(0)
	if props.ShowDebug {
		debugWidth = 48
	}
	exitWidth := float32(0)
	if props.ShowExit {
		exitWidth = 40
	}
	openWindowWidth := float32(0)
	if props.ShowOpenWindow {
		openWindowWidth = 40
	}
	title := woxwidget.Gesture{ID: "chat-title-drag-" + props.Key, OnDragStart: props.OnDrag, OnDoubleTap: props.OnDoubleTap, Child: woxwidget.Align{
		Height: 36, Horizontal: 0, Vertical: 0.5,
		Child: woxwidget.Text{Value: props.Title, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, woxcomponent.SidebarTitleFontSize), Weight: woxui.FontWeightSemibold}, Color: props.Theme.PreviewText},
	}}
	children := []woxwidget.StackChild{
		{Child: woxwidget.Gesture{ID: "chat-titlebar-drag-" + props.Key, OnDragStart: props.OnDrag, OnDoubleTap: props.OnDoubleTap, Child: woxwidget.Container{Width: props.Width, Height: props.Height}}},
		{Left: 2, Child: woxwidget.Align{Width: 36, Height: props.Height, Vertical: 0.5, Child: woxcomponent.SidebarToggle(woxcomponent.IconButtonProps{
			ID: "chat-history-" + props.Key, Label: props.HistoryLabel, Width: 36, Height: 36, Radius: 7,
			HoverBackground: menuHoverBackground, FocusRingColor: props.Theme.Cursor, OnTap: props.OnHistory,
			OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if props.OnHistoryHover != nil {
					props.OnHistoryHover(inside, props.HistoryTooltip, bounds)
				}
			},
		}, woxcomponent.SidebarTitleIconSize, props.Theme.ResultSubtitle, props.Theme.PreviewText, props.SidebarOpen)}},
		{Left: 44, Right: 4 + debugWidth + openWindowWidth + exitWidth, StretchWidth: true, Child: woxwidget.Align{Height: props.Height, Vertical: 0.5, Child: title}},
	}
	if props.ShowDebug {
		icon := woxcomponent.DebugGlyph(16, props.Theme.ResultSubtitle)
		label := "Debug trace"
		if props.DebugCopied {
			icon = woxcomponent.CheckGlyph(16, props.Theme.ResultSubtitle)
			label = props.DebugCopiedLabel
		}
		children = append(children, woxwidget.StackChild{Right: 12 + openWindowWidth + exitWidth, AnchorRight: true, Child: woxwidget.Align{Width: 28, Height: props.Height, Vertical: 0.5, Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "chat-debug-" + props.Key, Label: label, Icon: icon,
			Width: 28, Height: 28, Radius: 7, HoverBackground: menuHoverBackground, FocusRingColor: props.Theme.Cursor, OnTap: func() {
				if props.OnDebug != nil {
					props.OnDebug()
				}
			},
		})}})
	}
	if props.ShowOpenWindow {
		hoverBackground := props.Theme.ResultSubtitle
		hoverBackground.A = uint8(float32(hoverBackground.A) * 0.1)
		button := woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "chat-open-window-" + props.Key, Label: props.OpenWindowLabel, Icon: woxcomponent.OpenWindowGlyph(16, props.Theme.ResultSubtitle), Width: 28, Height: 28, Radius: 14,
			HoverBackground: hoverBackground, FocusRingColor: props.Theme.Cursor, OnTap: props.OnOpenWindow, OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if props.OnOpenWindowHover != nil {
					props.OnOpenWindowHover(inside, props.OpenWindowLabel, bounds)
				}
			},
		})
		children = append(children, woxwidget.StackChild{Right: 6 + exitWidth, AnchorRight: true, Child: woxwidget.Align{Width: 28, Height: props.Height, Vertical: 0.5, Child: button}})
	}
	if props.ShowExit {
		hoverBackground := props.Theme.ResultSubtitle
		hoverBackground.A = uint8(float32(hoverBackground.A) * 0.1)
		button := woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "chat-exit-" + props.Key, Label: props.ExitLabel, Icon: woxcomponent.CloseGlyph(16, props.Theme.ResultSubtitle), Width: 28, Height: 28, Radius: 14,
			HoverBackground: hoverBackground, FocusRingColor: props.Theme.Cursor, OnTap: props.OnExit, OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if props.OnExitHover != nil {
					props.OnExitHover(inside, props.ExitLabel, bounds)
				}
			},
		})
		children = append(children, woxwidget.StackChild{Right: 6, AnchorRight: true, Child: woxwidget.Align{Width: 28, Height: props.Height, Vertical: 0.5, Child: button}})
	}
	return woxwidget.Container{Width: props.Width, Height: props.Height, Child: woxwidget.Stack{Width: props.Width, Height: props.Height, Children: children}}
}

// chatHeaderButton applies the compact selected state shared by chat header actions.
func chatHeaderButton(id, label string, selected bool, theme woxcomponent.Theme, action func()) woxwidget.Widget {
	variant := woxcomponent.ButtonSurface
	if selected {
		variant = woxcomponent.ButtonSelected
	}
	return woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: id, Label: label, Radius: 7, FontSize: 10, Variant: variant, OnTap: action, Theme: theme.Controls})
}

// ChatCatalogItemProps contains one selectable history, model, or skill entry.
type ChatCatalogItemProps struct {
	ModeChoice    bool
	Features      ChatModelFeatures
	OnTooltip     func(bool, string, woxui.Rect)
	SelectID      string
	DeleteID      string
	DensityScale  float32
	Kind          string
	Title         string
	Subtitle      string
	Picker        bool
	RowHeight     float32
	SpacingBefore float32
	DeleteLabel   string
	// ConfirmDeleteLabel describes the destructive second activation for assistive technology.
	ConfirmDeleteLabel string
	GroupLabel         string
	SectionLabel       string
	GroupIcon          *woxui.Image
	Selected           bool
	Current            bool
	Streaming          bool
	// Placeholder is a non-interactive loading row and must not take keyboard selection.
	Placeholder         bool
	Icon                *woxui.Image
	OnSelect            func()
	OnDelete            func()
	OnEdit              func()
	OnNew               func()
	EditLabel, NewLabel string
	Collapsed           bool
	Indented            bool
	deleteFocused       bool
	onDeleteFocusChange func(bool)
}

// ChatCatalogProps contains a typed history, model, or skill catalog.
type ChatCatalogProps struct {
	Width            float32
	Height           float32
	DensityScale     float32
	Key              string
	Label            string
	Items            []ChatCatalogItemProps
	EmptyMessage     string
	Scroll           float32
	ContentHeight    float32
	ShowNew          bool
	NewLabel         string
	Theme            woxcomponent.Theme
	OnScroll         func(float32)
	OnNew            func()
	Picker           bool
	OnOptionKey      func(woxui.KeyEvent) bool
	Filters          []ChatCatalogFilter
	Search           *woxcomponent.TextFieldProps
	SearchClearLabel string
	OnSearchClear    func()
}

// ChatCatalog builds a floating chat catalog.
func ChatCatalog(props ChatCatalogProps) woxwidget.Widget {
	if props.ShowNew {
		return chatHistoryCatalog(props)
	}
	if props.Picker {
		picker := chatPickerCatalog(props)
		if props.OnOptionKey != nil {
			return woxwidget.FocusScope{Key: woxwidget.Key("chat-options-" + props.Key), Modal: true, OnKey: props.OnOptionKey, Child: picker}
		}
		return picker
	}
	const rowHeight = float32(38)
	innerWidth := max(float32(0), props.Width-20)
	viewportHeight := max(float32(40), props.Height-14)
	children := make([]woxwidget.Widget, 0, 2)
	header := woxwidget.Widget(nil)
	if props.Label != "" {
		viewportHeight = max(float32(40), viewportHeight-30)
		header = woxwidget.Container{Width: innerWidth, Height: 28, Padding: woxwidget.Insets{Left: 4, Top: 6}, Child: woxwidget.Text{Value: props.Label, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ActionHeader}}
	}
	if props.ShowNew {
		header = woxwidget.Stack{Width: innerWidth, Height: 28, Children: []woxwidget.StackChild{
			{Top: 5, Right: 54, StretchWidth: true, Child: woxwidget.Container{Height: 18, Child: woxwidget.Text{Value: props.Label, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ActionHeader}}},
			{AnchorRight: true, Right: 0, Child: chatHeaderButton("chat-new-"+props.Key, props.NewLabel, false, props.Theme, props.OnNew)},
		}}
	}
	if header != nil {
		children = append(children, header)
	}
	rows := make([]woxwidget.Widget, 0, max(1, len(props.Items)))
	groupLabel := ""
	for _, item := range props.Items {
		if item.GroupLabel != "" && item.GroupLabel != groupLabel {
			groupLabel = item.GroupLabel
			rows = append(rows, woxwidget.Container{Width: innerWidth, Height: 28, Padding: woxwidget.Insets{Left: 4, Top: 6}, Child: woxwidget.Text{Value: groupLabel, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ActionHeader}})
		}
		item.DensityScale = props.DensityScale
		rows = append(rows, ChatCatalogItem(item, innerWidth, rowHeight, props.Theme))
	}
	if len(rows) == 0 {
		rows = append(rows, woxwidget.Container{Width: innerWidth, Height: viewportHeight, Padding: woxwidget.Insets{Left: 10, Top: 18, Right: 10}, Child: woxwidget.TextBlock{Value: props.EmptyMessage, Height: 48, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11)}, LineHeight: ChatScaledSize(props.DensityScale, 17), Color: props.Theme.ResultSubtitle}})
	}
	border := props.Theme.ResultSubtitle
	border.A = uint8(float32(border.A) * 0.14)
	children = append(children, woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
		Key: woxwidget.Key("chat-catalog-scroll-" + props.Key), Width: innerWidth, Height: viewportHeight, ContentHeight: props.ContentHeight,
		Offset: props.Scroll, Content: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows}, Theme: props.Theme.Controls, ThumbColor: props.Theme.ResultTitle, OnScroll: props.OnScroll,
	}))
	// The catalog pops over the conversation, so it is a floating surface: the theme's
	// ActionBackground may be translucent and only reads correctly over the native material.
	return woxwidget.Container{Width: props.Width, Height: props.Height, Radius: 9, Floating: true, Color: props.Theme.ActionBackground, BorderColor: border, BorderWidth: 1, Padding: woxwidget.Insets{Left: 10, Top: 7, Right: 10, Bottom: 7}, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children}}
}

// chatHistoryCatalog builds the conversation drawer and its scrollable content.
func chatHistoryCatalog(props ChatCatalogProps) woxwidget.Widget {
	inset := ChatScaledSize(props.DensityScale, chatSidebarRowInset)
	outerInset := ChatScaledSize(props.DensityScale, ChatHistoryFloatingInset)
	panelWidth := max(float32(0), props.Width-2*outerInset)
	panelHeight := max(float32(0), props.Height-outerInset-ChatHistoryFloatingBottomInset)
	innerWidth := max(float32(0), panelWidth-chatSidebarDrawerPaddingX*2)
	viewportHeight := max(float32(40), panelHeight-chatSidebarDrawerPaddingY*2)
	if props.Search != nil {
		viewportHeight = max(float32(0), panelHeight-chatSidebarDrawerPaddingY*2-ChatHistorySearchHeaderHeight(props.DensityScale))
	}
	scrollProps := woxcomponent.ScrollViewProps{
		Key: woxwidget.Key("chat-catalog-scroll-" + props.Key), Width: innerWidth, Height: viewportHeight, ContentHeight: props.ContentHeight,
		Offset: props.Scroll, OnScroll: props.OnScroll, RetainState: true, ReserveScrollbarSpace: true,
		Theme: woxcomponent.ControlTheme{DensityScale: props.DensityScale},
	}
	rowWidth := scrollProps.ContentViewportWidth()
	newChat := ChatCatalogItem(ChatCatalogItemProps{SelectID: "chat-new-" + props.Key, Kind: "history-new", Title: props.NewLabel, DensityScale: props.DensityScale, OnSelect: props.OnNew}, rowWidth, ChatScaledSize(props.DensityScale, 38), props.Theme)
	var rows []woxwidget.Widget
	if props.Search == nil {
		rows = append(rows, newChat, woxwidget.Container{Width: rowWidth, Height: ChatScaledSize(props.DensityScale, 8)})
	}

	groupLabel := ""
	for _, item := range props.Items {
		if item.GroupLabel != "" && item.GroupLabel != groupLabel {
			groupLabel = item.GroupLabel
			groupHeight := float32(32)
			groupLine := ChatScaledSize(props.DensityScale, 16)
			rows = append(rows, woxwidget.Container{Width: rowWidth, Height: groupHeight, Padding: woxwidget.Insets{Left: inset, Right: inset}, Child: woxwidget.Align{Height: groupHeight, Vertical: 0.5, Child: woxwidget.TextBlock{
				Value: groupLabel, Height: groupLine, LineHeight: groupLine, MaxLines: 1, AlignmentY: 0.5,
				Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ResultSubtitle,
			}}})
		}
		if item.SpacingBefore > 0 {
			rows = append(rows, woxwidget.Container{Width: rowWidth, Height: ChatScaledSize(props.DensityScale, item.SpacingBefore)})
		}
		item.DensityScale = props.DensityScale
		rows = append(rows, ChatCatalogItem(item, rowWidth, ChatScaledSize(props.DensityScale, ChatHistoryRowHeight), props.Theme))
	}
	if len(props.Items) == 0 {
		rowHeight := ChatScaledSize(props.DensityScale, ChatHistoryRowHeight)
		line := ChatScaledSize(props.DensityScale, 16)
		rows = append(rows, woxwidget.Container{Width: rowWidth, Height: rowHeight, Padding: woxwidget.Insets{Left: inset, Right: inset}, Child: woxwidget.Align{Height: rowHeight, Vertical: 0.5, Child: woxwidget.TextBlock{
			Value: props.EmptyMessage, Height: line, LineHeight: line, MaxLines: 1, AlignmentY: 0.5,
			Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11)}, Color: props.Theme.ResultSubtitle,
		}}})
	}
	thumbColor := props.Theme.ResultSubtitle
	thumbColor.A = uint8(float32(thumbColor.A) * 0.5)
	scrollProps.Content = woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows}
	scrollProps.ThumbColor = thumbColor
	scroll := woxcomponent.WoxScrollView(scrollProps)
	theme := props.Theme
	theme.Controls.DensityScale = props.DensityScale
	var content woxwidget.Widget = scroll
	if props.Search != nil {
		s := func(value float32) float32 { return ChatScaledSize(props.DensityScale, value) }
		search := *props.Search
		search.Width, search.Height, search.Theme = rowWidth, s(32), theme.Controls
		right := s(12)
		if search.Value != "" {
			right = s(36)
		}
		search.Padding = woxwidget.Insets{Left: s(12), Top: s(4), Right: right, Bottom: s(4)}
		search.LineHeight = search.Height - 2*s(4)
		search.Background = woxcomponent.TitleBarAlpha(theme.Controls.BodyText, 18)
		search.Style = woxui.TextStyle{Size: woxcomponent.SettingsControlFontSize}
		search.MaxLines = 1
		field := woxwidget.Stack{Width: rowWidth, Height: s(32), Children: []woxwidget.StackChild{{Child: woxcomponent.WoxTextField(search)}}}
		if search.Value != "" && props.OnSearchClear != nil {
			field.Children = append(field.Children, woxwidget.StackChild{Right: s(2), AnchorRight: true, Child: woxwidget.Align{Width: s(28), Height: s(32), Horizontal: .5, Vertical: .5, Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{ID: "chat-history-search-clear", Label: props.SearchClearLabel, Width: s(28), Height: s(28), Radius: s(14), Icon: woxcomponent.CloseGlyph(s(16), theme.Controls.TextSecondary), HoverBackground: woxcomponent.TitleBarAlpha(theme.Controls.TextSecondary, 25), FocusRingColor: theme.Controls.Focus, OnTap: props.OnSearchClear})}})
		}
		content = woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{newChat, woxwidget.Container{Height: s(8)}, field, woxwidget.Container{Height: s(8)}, scroll}}
	}
	panel := woxcomponent.SidebarPanel(panelWidth, panelHeight, woxwidget.Insets{Left: chatSidebarDrawerPaddingX, Top: chatSidebarDrawerPaddingY, Right: chatSidebarDrawerPaddingX, Bottom: chatSidebarDrawerPaddingY}, theme, content)
	return woxwidget.Stack{Width: props.Width, Height: props.Height, Children: []woxwidget.StackChild{{Left: outerInset, Top: outerInset, Child: panel}}}
}

type chatCatalogItemState struct {
	hovered       bool
	deleteHovered bool
	deleteFocused bool
	newFocused    bool
	editFocused   bool
	deleteConfirm bool
}

type chatCatalogItemWidget struct {
	item   ChatCatalogItemProps
	width  float32
	height float32
	theme  woxcomponent.Theme
}

// ChatCatalogItem retains pointer hover independently for each catalog row.
func ChatCatalogItem(item ChatCatalogItemProps, width, height float32, theme woxcomponent.Theme) woxwidget.Widget {
	return woxwidget.Stateful{
		Key: woxwidget.Key(item.SelectID), Type: (*chatCatalogItemState)(nil), Widget: chatCatalogItemWidget{item: item, width: width, height: height, theme: theme},
		CreateState: func() woxwidget.State { return &chatCatalogItemState{} },
	}
}

func (s *chatCatalogItemState) InitState(_ woxwidget.StateContext, _ any) {}

func (s *chatCatalogItemState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}

func (s *chatCatalogItemState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(chatCatalogItemWidget)
	props.item.deleteFocused = s.deleteFocused
	props.item.onDeleteFocusChange = func(focused bool) {
		if focused != s.deleteFocused {
			context.SetState(func() {
				s.deleteFocused = focused
				if !focused {
					s.deleteConfirm = false
				}
			})
		}
	}
	if props.item.Kind == "project-group" || props.item.Kind == "projects-section" {
		return chatProjectHistoryGroup(props.item, props.width, props.theme, s.hovered, s.newFocused, s.editFocused, s.deleteFocused,
			func(inside bool) {
				if inside != s.hovered {
					context.SetState(func() { s.hovered = inside })
				}
			},
			func(focused bool) {
				if focused != s.newFocused {
					context.SetState(func() { s.newFocused = focused })
				}
			},
			func(focused bool) {
				if focused != s.editFocused {
					context.SetState(func() { s.editFocused = focused })
				}
			}, props.item.onDeleteFocusChange)
	}
	return chatCatalogItemWithDeleteState(props.item, props.width, props.height, props.theme, s.hovered, s.deleteHovered, s.deleteConfirm, func(inside bool) {
		if inside != s.hovered {
			context.SetState(func() { s.hovered = inside })
		}
	}, func(inside bool) {
		if inside != s.deleteHovered || !inside && s.deleteConfirm {
			context.SetState(func() { s.setDeleteHovered(inside) })
		}
	}, func() {
		deleteConfirmed := false
		context.SetState(func() { deleteConfirmed = s.advanceDeleteConfirmation() })
		if deleteConfirmed && props.item.OnDelete != nil {
			props.item.OnDelete()
		}
	})
}

func (s *chatCatalogItemState) setDeleteHovered(inside bool) {
	s.deleteHovered = inside
	if !inside {
		s.deleteConfirm = false
	}
}

// advanceDeleteConfirmation requires two consecutive activations before deletion.
func (s *chatCatalogItemState) advanceDeleteConfirmation() bool {
	if !s.deleteConfirm {
		s.deleteConfirm = true
		return false
	}
	s.deleteConfirm = false
	return true
}

func (s *chatCatalogItemState) Dispose() {}

// chatCatalogItem renders the shared two-line catalog row and optional delete target.
func chatCatalogLeadingIcon(item ChatCatalogItemProps, color woxui.Color) woxwidget.Widget {
	if item.Icon != nil {
		return woxwidget.Image{Source: item.Icon, Width: 18, Height: 18}
	}
	if item.Kind == "skills" || item.Kind == "plugin" {
		return woxcomponent.ExtensionGlyph(18, color)
	}
	return woxcomponent.SparklesGlyph(18, color)
}

func chatCatalogItem(item ChatCatalogItemProps, width, height float32, theme woxcomponent.Theme, hovered bool, onHover func(bool)) woxwidget.Widget {
	return chatCatalogItemWithDeleteState(item, width, height, theme, hovered, false, false, onHover, nil, item.OnDelete)
}

// chatCatalogLoadingItem renders a quiet, non-interactive catalog row while a group is still fetching.
func chatCatalogLoadingItem(item ChatCatalogItemProps, width, height float32, theme woxcomponent.Theme) woxwidget.Widget {
	icon := chatCatalogLeadingIcon(item, theme.ResultSubtitle)
	titleWidth := min(float32(220), max(float32(100), width*0.42))
	line := ChatScaledSize(item.DensityScale, 18)
	return woxwidget.Container{Width: width, Height: height, Padding: woxwidget.Insets{Left: 14, Right: 8}, Child: woxwidget.Align{Height: height, Vertical: 0.5, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			icon,
			woxwidget.TextBlock{Value: item.Title, Width: titleWidth, Height: line, LineHeight: line, MaxLines: 1, AlignmentY: 0.5, Style: woxui.TextStyle{Size: ChatScaledSize(item.DensityScale, 11)}, Color: theme.ResultSubtitle},
		},
	}}}
}

func chatCatalogItemWithDeleteState(item ChatCatalogItemProps, width, height float32, theme woxcomponent.Theme, hovered, deleteHovered, deleteConfirm bool, onHover, onDeleteHover func(bool), onDelete func()) woxwidget.Widget {
	if item.Kind == "history" || item.Kind == "history-new" {
		return chatHistoryItemWithDeleteState(item, width, height, theme, hovered, deleteHovered, deleteConfirm, onHover, onDeleteHover, onDelete)
	}
	if item.Placeholder {
		return chatCatalogLoadingItem(item, width, height, theme)
	}
	if item.Picker {
		return chatPickerItem(item, width, height, theme, hovered, onHover)
	}
	background := woxui.Color{}
	if item.Selected {
		background = theme.SelectedBackground
	} else if hovered && item.OnDelete == nil {
		background = theme.SelectedBackground
		background.A = 40
	}
	mainWidth := width
	rightPadding := float32(10)
	if item.OnDelete != nil {
		mainWidth = max(float32(80), width-44)
		rightPadding = 8
	}
	if item.OnDelete == nil {
		iconColor := theme.PreviewText
		if item.Selected {
			iconColor = theme.SelectedTitle
		}
		var check woxwidget.Widget
		if item.Current {
			check = woxcomponent.CheckGlyph(18, iconColor)
		}
		titleWidth := min(float32(220), max(float32(100), width*0.42))
		if item.Kind == "plugin" || item.Kind == "files" {
			titleWidth = max(float32(100), width-56)
		}
		icon := chatCatalogLeadingIcon(item, iconColor)
		line := ChatScaledSize(item.DensityScale, 18)
		row := []woxwidget.Widget{
			icon,
			woxwidget.TextBlock{Value: item.Title, Width: titleWidth, Height: line, LineHeight: line, MaxLines: 1, AlignmentY: 0.5, Style: woxui.TextStyle{Size: ChatScaledSize(item.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: iconColor},
			woxwidget.Expanded{Child: woxwidget.TextBlock{Value: item.Subtitle, Height: line, LineHeight: line, MaxLines: 1, AlignmentY: 0.5, Style: woxui.TextStyle{Size: ChatScaledSize(item.DensityScale, 11)}, Color: theme.ResultSubtitle}},
		}
		if check != nil {
			row = append(row, check)
		}
		return woxwidget.Gesture{ID: item.SelectID, OnTap: item.OnSelect, OnHover: onHover, Child: woxwidget.Container{
			Width: width, Height: height, Color: background, Padding: woxwidget.Insets{Left: 14, Right: 8},
			Child: woxwidget.Align{Height: height, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 10, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: row}},
		}}
	}
	titleLine := ChatScaledSize(item.DensityScale, 16)
	subtitleLine := ChatScaledSize(item.DensityScale, 14)
	mainHeight := height - 4
	main := woxwidget.Gesture{ID: item.SelectID, OnTap: item.OnSelect, Child: woxwidget.Container{
		Width: mainWidth, Height: mainHeight, Radius: 7, Color: background, Padding: woxwidget.Insets{Left: 10, Right: rightPadding},
		Child: woxwidget.Align{Height: mainHeight, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 2, CrossAxisAlignment: woxwidget.CrossAxisStretch, Children: []woxwidget.Widget{
			woxwidget.TextBlock{Value: item.Title, Height: titleLine, LineHeight: titleLine, MaxLines: 1, AlignmentY: 0.5, Style: woxui.TextStyle{Size: ChatScaledSize(item.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: theme.PreviewText},
			woxwidget.TextBlock{Value: item.Subtitle, Height: subtitleLine, LineHeight: subtitleLine, MaxLines: 1, AlignmentY: 0.5, Style: woxui.TextStyle{Size: ChatScaledSize(item.DensityScale, 9)}, Color: theme.ResultSubtitle},
		}}},
	}}
	children := []woxwidget.Widget{main}
	if item.OnDelete != nil {
		hoverBackground := theme.ResultSubtitle
		hoverBackground.A = uint8(float32(hoverBackground.A) * 0.1)
		children = append(children, woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: item.DeleteID, Label: item.DeleteLabel, Icon: woxcomponent.CloseGlyph(14, theme.ResultSubtitle), Width: 40, Height: height - 4, Radius: 7,
			Background: theme.QueryBackground, HoverBackground: hoverBackground, FocusRingColor: theme.Cursor, OnTap: item.OnDelete,
		}))
	}
	return woxwidget.Container{Width: width, Height: height, Padding: woxwidget.Insets{Bottom: 4}, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 4, Children: children}}
}

func chatHistoryItem(item ChatCatalogItemProps, width, height float32, theme woxcomponent.Theme, hovered bool, onHover func(bool)) woxwidget.Widget {
	return chatHistoryItemWithDeleteState(item, width, height, theme, hovered, false, false, onHover, nil, item.OnDelete)
}

func chatHistoryItemWithDeleteState(item ChatCatalogItemProps, width, height float32, theme woxcomponent.Theme, hovered, deleteHovered, deleteConfirm bool, onHover, onDeleteHover func(bool), onDelete func()) woxwidget.Widget {
	background := woxui.Color{}
	radius := ChatScaledSize(item.DensityScale, 6)
	inset := ChatScaledSize(item.DensityScale, chatSidebarRowInset)
	selected := hovered || item.Selected
	if selected {
		background = theme.SelectedBackground
	}
	if item.Kind == "history-new" {
		iconColor := theme.ActionHeader
		iconColor.A = 200
		titleColor := theme.PreviewText
		if selected {
			iconColor = theme.SelectedSubtitle
			titleColor = theme.SelectedTitle
		}
		labelLine := ChatScaledSize(item.DensityScale, 18)
		return woxwidget.Gesture{Child: woxcomponent.WoxListItem(woxcomponent.ListItemProps{
			OnHover: onHover,
			ID:      item.SelectID, Label: item.Title, OnTap: item.OnSelect, Width: width, Height: height,
			Background: &background, HoverBackground: &theme.SelectedBackground, Radius: &radius, Theme: theme.Controls,
			Padding: woxwidget.Insets{Left: inset, Right: inset},
			Child: woxwidget.Align{Height: height, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: ChatScaledSize(item.DensityScale, chatSidebarIconGap), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
				woxcomponent.AddGlyph(labelLine, iconColor),
				woxwidget.TextBlock{Value: item.Title, Height: labelLine, LineHeight: labelLine, MaxLines: 1, ShrinkWrap: true, AlignmentY: 0.5, Style: woxui.TextStyle{Size: ChatScaledSize(item.DensityScale, 13), Weight: woxui.FontWeightSemibold}, Color: titleColor},
			}}},
		})}
	}
	if item.Indented {
		inset += ChatScaledSize(item.DensityScale, 20)
	}
	titleColor := theme.PreviewText
	deleteColor := theme.ResultSubtitle
	if selected {
		titleColor = theme.SelectedTitle
		deleteColor = theme.SelectedSubtitle
	}
	// Fill the slot. A shorter bottom-weighted pill sat 2 units above the project and new-chat centerline.
	action := ChatScaledSize(item.DensityScale, chatSidebarActionSize)
	glyph := ChatScaledSize(item.DensityScale, chatSidebarActionGlyph)
	gap := ChatScaledSize(item.DensityScale, chatSidebarActionGap)
	labelLine := ChatScaledSize(item.DensityScale, 18)
	deleteLabel := item.DeleteLabel
	deleteIcon := woxcomponent.DeleteGlyph(glyph, theme.ErrorText)
	deleteIdleIcon := woxcomponent.DeleteGlyph(glyph, theme.PreviewText)
	if deleteConfirm {
		if item.ConfirmDeleteLabel != "" {
			deleteLabel = item.ConfirmDeleteLabel
		}
		deleteIcon = woxcomponent.CheckGlyph(glyph, theme.ErrorText)
		deleteIdleIcon = nil
	}
	// Keep the button mounted so keyboard focus can reveal the otherwise quiet action.
	if !hovered && !deleteHovered && !item.deleteFocused && !deleteConfirm {
		deleteIcon = nil
		deleteIdleIcon = nil
	}
	deleteButton := woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: item.DeleteID, Label: deleteLabel, Icon: deleteIcon, IdleIcon: deleteIdleIcon, Width: action, Height: action, Radius: ChatScaledSize(item.DensityScale, 4),
		FocusRingColor: theme.Cursor, OnFocusChange: item.onDeleteFocusChange, OnTap: onDelete, OnHoverAt: func(inside bool, _ woxui.Rect) {
			if onDeleteHover != nil {
				onDeleteHover(inside)
			}
		},
	})
	deleteRight := gap
	if item.Streaming {
		deleteRight += action
	}
	row := woxwidget.Gesture{Child: woxcomponent.WoxListItem(woxcomponent.ListItemProps{
		ID: item.SelectID, Label: item.Title, OnTap: item.OnSelect, Selected: item.Selected,
		Width: width, Height: height, Background: &background, HoverBackground: &theme.SelectedBackground, Radius: &radius, Theme: theme.Controls,
		Padding: woxwidget.Insets{Left: inset, Right: action + gap + deleteRight},
		Child: woxwidget.Align{Height: height, Vertical: 0.5, Child: woxwidget.TextBlock{
			Value: item.Title, Height: labelLine, LineHeight: labelLine, MaxLines: 1, AlignmentY: 0.5,
			Style: woxui.TextStyle{Size: ChatScaledSize(item.DensityScale, 13)}, Color: titleColor,
		}},
	})}
	children := []woxwidget.StackChild{
		{Child: row},
		{Right: deleteRight, AnchorRight: true, Child: woxwidget.Align{Width: action, Height: height, Vertical: 0.5, Child: deleteButton}},
	}
	if item.Streaming {
		children = append(children, woxwidget.StackChild{Right: gap, AnchorRight: true, Child: woxwidget.Align{Width: action, Height: height, Horizontal: 0.5, Vertical: 0.5, Child: woxcomponent.WoxLoadingIndicator(glyph, deleteColor)}})
	}
	return woxwidget.Container{Width: width, Height: height, Child: woxwidget.Gesture{ID: item.SelectID + "-hover", CoverHover: true, OnHover: onHover, Child: woxwidget.Stack{Width: width, Height: height, Children: children}}}
}

// ChatToolDetailProps contains one labeled tool-call detail value.
type ChatToolDetailProps struct {
	Label  string
	Value  string
	Layout woxwidget.TextBlockLayout
}

// ChatToolCallProps contains one collapsible tool row inside an activity group.
type ChatToolCallProps struct {
	Key           string
	DensityScale  float32
	Name          string
	NameWidth     float32
	Duration      string
	DurationWidth float32
	Status        string
	StatusColor   woxui.Color
	Expanded      bool
	Details       []ChatToolDetailProps
	DetailsHeight float32
	OnToggle      func()
}

// ChatAttachmentProps carries reference content and an optional measured message layout.
type ChatAttachmentProps struct {
	Kind   string
	Image  *woxui.Image
	ID     string
	Label  string
	Text   string
	Layout woxwidget.TextBlockLayout
}

// ChatMessageProps contains one prepared conversation and its controller callbacks.
type ChatMessageProps struct {
	Key              string
	DensityScale     float32
	AvailableWidth   float32
	Kind             string
	Role             string
	Timestamp        string
	TimestampWidth   float32
	RoundLabel       string
	RoundExpanded    bool
	ToolSummary      string
	ToolSummaryWidth float32
	ToolLeading      string
	ToolStatus       string
	ToolStatusColor  woxui.Color
	Tools            []ChatToolCallProps
	Text             string
	ContentWidth     float32
	TextTrailing     woxwidget.Widget // Optional 32-unit action beside the message text.
	TextLayout       woxwidget.TextBlockLayout
	RichRuns         []woxcomponent.TextFieldRichRun
	Window           *woxui.Window
	Markdown         *woxcomponent.MarkdownProps
	Reasoning        string
	ReasoningLayout  woxwidget.TextBlockLayout
	ToolText         string
	ToolLayout       woxwidget.TextBlockLayout
	Skills           string
	Attachments      []ChatAttachmentProps
	Images           []*woxui.Image
	Theme            woxcomponent.Theme
	ShowMeta         bool
	Copied           bool
	CopyLabel        string
	CopiedLabel      string
	EditLabel        string
	RetryLabel       string
	OnCopy           func() bool
	OnEdit           func()
	OnRetry          func()
	OnTooltip        func(bool, string, woxui.Rect)
	OnToggleRound    func()
}

// ChatMessagesProps contains typed conversations and scroll geometry.
type ChatMessagesProps struct {
	Width           float32
	Height          float32
	DensityScale    float32
	Key             string
	Messages        []ChatMessageProps
	EmptyMessage    string
	EmptyTextWidth  float32
	EmptyTextHeight float32
	EmptyTextLayout *woxwidget.TextBlockLayout
	EmptyTextStyle  woxui.TextStyle
	EmptyLineHeight float32
	ContentHeight   float32
	ExtentRevision  uint64
	Scroll          ChatScrollState
	Theme           woxcomponent.Theme
	OnScroll        func(float32, float32)
}

// ChatMessagesContentHeight returns the shared scroll extent for prepared messages.
func ChatMessagesContentHeight(messages []ChatMessageProps, viewportHeight float32) float32 {
	height, _ := ChatMessagesScrollMetrics(messages, viewportHeight)
	return height
}

// chatMessageExtent includes inter-message space in both virtualization and scroll metrics.
func chatMessageExtent(messages []ChatMessageProps, index int) float32 {
	height := chatMessageHeight(messages[index])
	if index < len(messages)-1 {
		height += chatMessageGap
	}
	return height
}

// ChatMessagesScrollMetrics walks messages once for scroll extent and a trusted prefix revision.
func ChatMessagesScrollMetrics(messages []ChatMessageProps, viewportHeight float32) (float32, uint64) {
	height := float32(0)
	revision := uint64(len(messages)) + 1
	for index := range messages {
		item := chatMessageExtent(messages, index)
		height += item
		revision = revision*16777619 ^ uint64(math.Float32bits(item))
	}
	return max(viewportHeight, height), revision
}

// ChatMessages builds the scrollable conversation viewport.
func ChatMessages(props ChatMessagesProps) woxwidget.Widget {
	innerWidth := max(float32(0), props.Width)
	innerHeight := max(float32(0), props.Height-14)
	if len(props.Messages) == 0 {
		color := props.Theme.ResultTitle
		color.A = uint8(float32(color.A) * 0.59)
		textWidth := min(max(float32(0), innerWidth), props.EmptyTextWidth)
		style, lineHeight := props.EmptyTextStyle, props.EmptyLineHeight
		if style.Size == 0 {
			style = woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 22), Weight: woxui.FontWeightSemibold}
		}
		if lineHeight == 0 {
			lineHeight = ChatScaledSize(props.DensityScale, 36)
		}
		var empty woxwidget.Widget = woxwidget.Text{Value: props.EmptyMessage, Style: style, Color: color}
		if props.EmptyTextLayout != nil {
			empty = woxwidget.TextBlock{Value: props.EmptyMessage, Width: textWidth, Height: props.EmptyTextHeight, Centered: true, Style: style, LineHeight: lineHeight, Layout: props.EmptyTextLayout, Color: color}
		}
		return woxwidget.Container{Width: props.Width, Height: props.Height, Padding: woxwidget.Insets{Top: 6, Bottom: 8}, Child: woxwidget.Align{
			Width: innerWidth, Height: innerHeight, Horizontal: 0.5, Vertical: 0.5,
			Child: woxwidget.Container{Width: textWidth, Height: props.EmptyTextHeight, Child: empty},
		}}
	}
	messages := props.Messages
	contentHeight := max(innerHeight, props.ContentHeight)
	maxOffset := max(float32(0), contentHeight-innerHeight)
	return woxwidget.Container{Width: props.Width, Height: props.Height, Padding: woxwidget.Insets{Top: 6, Bottom: 8}, Child: woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
		Key: woxwidget.Key("chat-message-scroll-" + props.Key), Width: innerWidth, Height: innerHeight, ContentHeight: contentHeight,
		Offset: props.Scroll.Position(maxOffset), Content: woxwidget.LazyList{
			Key: woxwidget.Key("chat-messages-" + props.Key), Width: innerWidth, Viewport: innerHeight, ItemCount: len(messages),
			ExtentRevision: props.ExtentRevision,
			ItemExtentAt:   func(index int) float32 { return chatMessageExtent(messages, index) },
			ItemKey:        func(index int) woxwidget.Key { return woxwidget.Key(messages[index].Key) },
			ItemBuilder: func(index int) woxwidget.Widget {
				return woxwidget.Container{Width: innerWidth, Height: chatMessageExtent(messages, index), Child: ChatMessage(messages[index], innerWidth)}
			},
		},
		Theme: props.Theme.Controls, ThumbColor: props.Theme.ResultTitle, OnScroll: func(delta float32) {
			if props.OnScroll != nil {
				props.OnScroll(delta, maxOffset)
			}
		},
		AutomationID: "chat.messages", Label: props.EmptyMessage,
	})}
}

// chatMessageState keeps message-local interaction state out of the launcher controller.
type chatMessageState struct {
	chatCopyFeedbackState
	hovered       bool
	selection     woxcomponent.MarkdownSelection
	actionHovered bool
}

// chatCopyFeedbackState shares the success indicator and reset timer across chat copy actions.
type chatCopyFeedbackState struct {
	copied     bool
	copyAnchor woxui.Rect
	copyReset  *time.Timer
}

// ChatMessage maps a prepared conversation to the Flutter-aligned reading surface.
func ChatMessage(props ChatMessageProps, width float32) woxwidget.Widget {
	props.AvailableWidth = width
	return woxwidget.Stateful{
		Key: woxwidget.Key("chat-message-" + props.Key), Type: (*chatMessageState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &chatMessageState{} },
	}
}

func (s *chatMessageState) InitState(_ woxwidget.StateContext, _ any) {}

func (s *chatMessageState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}

func (s *chatMessageState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(ChatMessageProps)
	if props.Markdown != nil {
		markdown := *props.Markdown
		markdown.Selection = &s.selection
		s.selection.Reset()
		props.Markdown = &markdown
	}
	props.Copied = s.copied
	if original := props.OnCopy; original != nil {
		props.OnCopy = func() bool {
			if !original() {
				return false
			}
			s.confirmCopied(context, props.OnTooltip, props.CopiedLabel)
			return true
		}
	}
	width := props.AvailableWidth
	return chatMessageContent(props, width, s.hovered || s.actionHovered, func(inside bool) {
		if inside != s.hovered {
			context.SetState(func() { s.hovered = inside })
		}
	}, func(inside bool, bounds woxui.Rect) {
		if inside {
			s.copyAnchor = bounds
		}
		if inside != s.actionHovered {
			context.SetState(func() { s.actionHovered = inside })
		}
	})
}

func (s *chatCopyFeedbackState) confirmCopied(context woxwidget.StateContext, tooltip func(bool, string, woxui.Rect), label string) {
	if s.copyReset != nil {
		s.copyReset.Stop()
	}
	context.SetState(func() { s.copied = true })
	if tooltip != nil && label != "" && (s.copyAnchor.Width > 0 || s.copyAnchor.Height > 0) {
		tooltip(true, label, s.copyAnchor)
	}
	s.copyReset = time.AfterFunc(chatCopyFeedbackDuration, func() {
		_ = woxui.Call(func() {
			if !context.Mounted() {
				return
			}
			context.SetState(func() { s.copied = false })
			if tooltip != nil {
				tooltip(false, "", woxui.Rect{})
			}
		})
	})
}

func (s *chatCopyFeedbackState) Dispose() {
	if s.copyReset != nil {
		s.copyReset.Stop()
		s.copyReset = nil
	}
}

// chatMessageBodyText paints user text. Mention/skill tags reuse the composer chip field
// without stealing focus from the composer.
func chatMessageBodyText(props ChatMessageProps, width float32, textColor woxui.Color) woxwidget.Widget {
	style := woxui.TextStyle{Size: ChatMessageFontSize(props.DensityScale)}
	lineHeight := ChatMessageLineHeight(props.DensityScale)
	if len(props.RichRuns) == 0 {
		return woxwidget.TextBlock{Value: props.Text, Width: width, Height: props.TextLayout.Size.Height, Style: style, LineHeight: lineHeight, Color: textColor, Layout: &props.TextLayout}
	}
	lines := max(1, woxcomponent.TextFieldVisualLineCount(props.Text, props.Window, style, width, props.RichRuns))
	return woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
		ID: "chat-message-text-" + props.Key, Label: props.Text, Width: width, Height: props.TextLayout.Size.Height,
		Padding: woxwidget.Insets{Bottom: 1}, Transparent: true, DisableHover: true,
		Style: style, RichRuns: props.RichRuns, LineHeight: lineHeight,
		TextColor: textColor, Value: props.Text, Disabled: true, ReadOnly: true, MaxLines: max(8, lines+4),
		Window: props.Window, Theme: props.Theme.Controls,
	})
}

// chatMessageContent builds the message body while its retained owner supplies hover state.
func chatMessageContent(props ChatMessageProps, width float32, hovered bool, onHover func(bool), onActionHover func(bool, woxui.Rect)) woxwidget.Widget {
	if props.Kind == "round" {
		disclosure := woxcomponent.KeyboardArrowRightGlyph(16, props.Theme.ResultSubtitle)
		if props.RoundExpanded {
			disclosure = woxcomponent.KeyboardArrowDownGlyph(16, props.Theme.ResultSubtitle)
		}
		return woxwidget.Gesture{ID: "chat-round-" + props.Key, OnTap: props.OnToggleRound, Child: woxwidget.Container{
			Width: width, Height: 30, Padding: woxwidget.Insets{Left: 4, Top: 7, Right: 2, Bottom: 7}, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 6, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
				disclosure,
				woxwidget.Text{Value: props.RoundLabel, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ResultSubtitle},
			}},
		}}
	}
	if props.Kind == "tool-activity" {
		return chatToolActivity(props, width)
	}
	if props.Kind == "waiting" {
		size := ChatScaledSize(props.DensityScale, 16)
		return woxwidget.Semantics{Key: woxwidget.Key("chat-waiting-" + props.Key), AutomationID: "chat.waiting", Role: woxui.AccessibilityRoleProgressBar, Label: props.Text, Value: "loading", ReadOnly: true,
			Child: woxwidget.Container{Width: width, Height: ChatScaledSize(props.DensityScale, 24), Padding: woxwidget.Insets{Left: ChatScaledSize(props.DensityScale, 2)}, Child: woxwidget.Align{Height: ChatScaledSize(props.DensityScale, 24), Vertical: 0.5, Child: woxcomponent.WoxLoadingIndicator(size, props.Theme.ResultSubtitle)}},
		}
	}
	cardWidth := max(float32(0), width-4)
	left := float32(2)
	background := woxui.Color{}
	textColor := props.Theme.PreviewText
	role := strings.ToUpper(props.Role)
	if props.Role == "user" {
		cardWidth = min(cardWidth*0.82, max(float32(24), props.ContentWidth+24))
		left = max(float32(2), width-cardWidth-2)
		background = props.Theme.SelectedBackground
		textColor = props.Theme.SelectedTitle
		role = "YOU"
	} else if props.Role == "assistant" {
		role = "WOX"
	} else if props.Role == "tool" {
		role = "TOOL"
		background = props.Theme.ActionBackground
	} else if props.Role == "system" {
		role = "SYSTEM"
		background = props.Theme.ActionBackground
	}
	if role == "" {
		role = "MESSAGE"
	}

	innerWidth := max(float32(24), cardWidth-24)
	if props.Role != "user" {
		// Frameless messages have only 4 units of right padding. Using bubble padding
		// here invalidates the prepared layout and reflows long reasoning every frame.
		innerWidth = max(float32(24), cardWidth-4)
	}
	actions, _ := chatMessageActions(props, hovered, onActionHover)
	hasActions := len(actions) > 0
	showRoleHeader := props.Role == "tool" || props.Role == "system" || props.ToolText != ""
	children := make([]woxwidget.Widget, 0, 6)
	var footer woxwidget.Widget
	meta := role
	if props.Timestamp != "" {
		meta += "  " + props.Timestamp
	}
	if showRoleHeader {
		headerChildren := []woxwidget.Widget{woxwidget.Expanded{Child: woxwidget.Container{Height: 18, Child: woxwidget.Text{Value: meta, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 10), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ResultSubtitle}}}}
		if hasActions {
			headerChildren = append(headerChildren, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 6, Children: actions})
		}
		children = append(children, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: headerChildren})
	}
	pendingTiles := make([]woxwidget.Widget, 0, len(props.Attachments))
	flushTiles := func() {
		if len(pendingTiles) == 0 {
			return
		}
		children = append(children, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: chatAttachmentTileGap, Children: append([]woxwidget.Widget{}, pendingTiles...)})
		pendingTiles = pendingTiles[:0]
	}
	for _, attachment := range props.Attachments {
		if chatAttachmentIsTile(attachment) {
			pendingTiles = append(pendingTiles, chatAttachmentCard(attachment, innerWidth, props.Theme, "", nil, true, props.DensityScale))
			continue
		}
		flushTiles()
		children = append(children, chatAttachmentCard(attachment, innerWidth, props.Theme, "", nil, true, props.DensityScale))
	}
	flushTiles()
	if props.ToolText != "" {
		children = append(children, woxwidget.TextBlock{Value: props.ToolText, Width: innerWidth, Height: props.ToolLayout.Size.Height, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11)}, LineHeight: ChatScaledSize(props.DensityScale, 17), Color: textColor, Layout: &props.ToolLayout})
	} else {
		if props.Reasoning != "" {
			reasoningColor := textColor
			reasoningColor.A = 120
			reasoning := woxwidget.TextBlock{Value: props.Reasoning, Width: innerWidth, Height: props.ReasoningLayout.Size.Height, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11)}, LineHeight: ChatScaledSize(props.DensityScale, 16), Color: reasoningColor, Layout: &props.ReasoningLayout}
			if props.Text != "" {
				children = append(children, woxwidget.Container{Width: innerWidth, Height: props.ReasoningLayout.Size.Height + 3, Padding: woxwidget.Insets{Bottom: 3}, Child: reasoning})
			} else {
				children = append(children, reasoning)
			}
		}
		if props.Text != "" {
			if props.Markdown != nil {
				children = append(children, woxcomponent.WoxMarkdown(*props.Markdown))
			} else {
				textWidth := innerWidth
				if props.TextTrailing != nil {
					textWidth = max(float32(0), textWidth-38)
				}
				body := chatMessageBodyText(props, textWidth, textColor)
				if props.TextTrailing != nil {
					body = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 6, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{woxwidget.Expanded{Child: body}, props.TextTrailing}}
				}
				children = append(children, body)
			}
		}
	}
	if props.Skills != "" {
		children = append(children, woxwidget.Container{Width: innerWidth, Height: 18, Child: woxwidget.Text{Value: props.Skills, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 10)}, Color: props.Theme.ResultSubtitle}})
	}
	if len(props.Images) > 0 {
		imageChildren := make([]woxwidget.Widget, 0, len(props.Images))
		for _, image := range props.Images {
			var child woxwidget.Widget = woxwidget.Container{Width: 82, Height: 82, Radius: 8, Color: props.Theme.ActionBackground, Padding: woxwidget.Insets{Left: 13, Top: 31}, Child: woxwidget.Text{Value: "Image", Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 10)}, Color: props.Theme.ResultSubtitle}}
			if image != nil {
				child = woxwidget.Image{Source: image, Width: 82, Height: 82}
			}
			imageChildren = append(imageChildren, child)
		}
		children = append(children, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: imageChildren})
	}
	if !showRoleHeader && props.ShowMeta {
		metaColor := props.Theme.ResultSubtitle
		if !hovered {
			metaColor.A = 0
		}
		footerChildren := []woxwidget.Widget{
			woxwidget.Text{Value: props.Timestamp, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11)}, Color: metaColor},
			woxwidget.Container{Width: 10},
			woxwidget.Painter{Width: 4, Height: 4, Paint: func(displayList *woxui.DisplayList, bounds woxui.Rect) {
				displayList.FillRoundedRect(bounds, 2, metaColor)
			}},
			woxwidget.Container{Width: 10},
		}
		if hasActions {
			footerChildren = append(footerChildren, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: actions})
		} else if reserved := chatMessageActionWidth(props); reserved > 0 {
			footerChildren = append(footerChildren, woxwidget.Container{Width: reserved})
		}
		footer = woxwidget.Container{Height: 18, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: footerChildren}}
	}

	cardHeight := chatMessageHeight(props)
	bodyHeight := cardHeight
	if footer != nil {
		bodyHeight -= 21
	}
	padding := woxwidget.Insets{Top: 3, Right: 4, Bottom: 3}
	radius := float32(0)
	if props.Role == "user" {
		padding = woxwidget.Insets{Left: 12, Top: 8, Right: 12, Bottom: 8}
		radius = 8
	}
	body := woxwidget.Container{Width: cardWidth, Height: bodyHeight, Radius: radius, Color: background, Padding: padding, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 3, Children: children}}
	cardChildren := []woxwidget.Widget{body}
	if footer != nil {
		cardChildren = append(cardChildren, footer)
	}
	crossAxisAlignment := woxwidget.CrossAxisStart
	if props.Role == "user" {
		crossAxisAlignment = woxwidget.CrossAxisEnd
	}
	card := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 3, CrossAxisAlignment: crossAxisAlignment, Children: cardChildren}
	// Text, tables, and the action row are nested gestures. Without covering them,
	// moving across the answer drops hover in the gaps and the action row flickers.
	return woxwidget.Gesture{ID: "chat-message-hover-" + props.Key, CoverHover: true, OnHover: onHover, Child: woxwidget.Stack{Width: width, Height: cardHeight, Children: []woxwidget.StackChild{{Left: left, Child: card}}}}
}

// chatToolActivity builds Flutter's grouped two-level tool disclosure.
func chatToolActivity(props ChatMessageProps, width float32) woxwidget.Widget {
	innerWidth := max(float32(0), width-4)
	statusWidth := float32(0)
	if props.ToolStatus == "failed" {
		statusWidth = 22
	}
	titleWidth := min(max(float32(0), innerWidth-46-statusWidth), props.ToolSummaryWidth)
	leadingColor := props.Theme.ResultSubtitle
	if props.ToolStatus == "failed" {
		leadingColor = props.ToolStatusColor
	}
	leading := woxcomponent.TerminalGlyph(16, leadingColor)
	if props.ToolLeading == "search" {
		leading = woxcomponent.SearchGlyph(16, leadingColor)
	} else if props.ToolLeading == "document" {
		leading = woxcomponent.ArticleGlyph(16, leadingColor)
	} else if props.ToolLeading == "extension" {
		leading = woxcomponent.ExtensionGlyph(16, leadingColor)
	}
	disclosure := woxcomponent.KeyboardArrowRightGlyph(16, props.Theme.ResultSubtitle)
	if props.RoundExpanded {
		disclosure = woxcomponent.KeyboardArrowDownGlyph(16, props.Theme.ResultSubtitle)
	}
	headerChildren := []woxwidget.Widget{
		leading,
		woxwidget.Container{Width: 8},
		woxwidget.Container{Width: titleWidth, Height: 16, Child: woxwidget.Text{Value: props.ToolSummary, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: props.Theme.ResultSubtitle}},
	}
	if props.ToolStatus == "failed" {
		headerChildren = append(headerChildren, woxwidget.Container{Width: 8}, chatToolStatusGlyph(props.ToolStatus, props.ToolStatusColor))
	}
	headerChildren = append(headerChildren, woxwidget.Container{Width: 6}, disclosure)
	header := woxwidget.Gesture{ID: "chat-tool-activity-" + props.Key, OnTap: props.OnToggleRound, Child: woxwidget.Container{Width: innerWidth, Height: 28, Padding: woxwidget.Insets{Left: 2, Top: 6, Right: 2, Bottom: 6}, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: 0, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: headerChildren,
	}}}
	children := []woxwidget.Widget{header}
	if props.RoundExpanded {
		toolWidth := max(float32(0), innerWidth-24)
		toolChildren := make([]woxwidget.Widget, 0, len(props.Tools))
		for _, tool := range props.Tools {
			toolChildren = append(toolChildren, woxwidget.Container{Width: toolWidth, Height: chatToolCallHeight(tool) + 6, Padding: woxwidget.Insets{Bottom: 6}, Child: chatToolCall(tool, toolWidth, props.Theme)})
		}
		children = append(children, woxwidget.Container{Width: innerWidth, Height: chatToolActivityDetailsHeight(props.Tools) + 6, Padding: woxwidget.Insets{Left: 24, Top: 2, Bottom: 4}, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: toolChildren}})
	}
	return woxwidget.Container{Width: width, Height: chatMessageHeight(props), Padding: woxwidget.Insets{Left: 2, Top: 3, Right: 2, Bottom: 3}, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children}}
}

// chatToolCall builds one tool badge and its optional details panel.
func chatToolCall(tool ChatToolCallProps, width float32, theme woxcomponent.Theme) woxwidget.Widget {
	innerWidth := max(float32(0), width-4)
	nameWidth := min(max(float32(0), innerWidth-tool.DurationWidth-76), tool.NameWidth)
	disclosure := woxcomponent.KeyboardArrowRightGlyph(16, theme.ResultSubtitle)
	if tool.Expanded {
		disclosure = woxcomponent.KeyboardArrowDownGlyph(16, theme.ResultSubtitle)
	}
	header := woxwidget.Gesture{ID: "chat-tool-call-" + tool.Key, OnTap: tool.OnToggle, Child: woxwidget.Container{Width: width, Height: 28, Padding: woxwidget.Insets{Left: 2, Top: 6, Right: 2, Bottom: 6}, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxcomponent.ToolGlyph(16, theme.ResultSubtitle),
			woxwidget.Container{Width: 8},
			woxwidget.Container{Width: nameWidth, Height: 16, Child: woxwidget.Text{Value: tool.Name, Style: woxui.TextStyle{Size: ChatScaledSize(tool.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: theme.ResultSubtitle}},
			woxwidget.Container{Width: 8},
			woxwidget.Container{Width: tool.DurationWidth, Height: 16, Child: woxwidget.Text{Value: tool.Duration, Style: woxui.TextStyle{Size: ChatScaledSize(tool.DensityScale, 11)}, Color: theme.ResultSubtitle}},
			woxwidget.Container{Width: 8},
			chatToolStatusGlyph(tool.Status, tool.StatusColor),
			woxwidget.Container{Width: 6},
			disclosure,
		},
	}}}
	if !tool.Expanded {
		return header
	}
	detailWidth := max(float32(0), width-24)
	return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
		header,
		woxwidget.Container{Width: width, Height: tool.DetailsHeight + 14, Padding: woxwidget.Insets{Left: 24, Top: 10, Bottom: 4}, Child: chatToolDetails(tool, detailWidth, theme)},
	}}
}

// chatToolDetails builds Flutter's bordered label/value detail card.
func chatToolDetails(tool ChatToolCallProps, width float32, theme woxcomponent.Theme) woxwidget.Widget {
	panelColor := theme.ActionBackground
	panelColor.A = 15
	borderColor := theme.ActionBackground
	borderColor.A = 40
	children := make([]woxwidget.Widget, 0, len(tool.Details))
	for _, detail := range tool.Details {
		valueHeight := detail.Layout.Size.Height + 12
		children = append(children, woxwidget.Container{Height: detail.Layout.Size.Height + 40, Padding: woxwidget.Insets{Bottom: 8}, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 4, CrossAxisAlignment: woxwidget.CrossAxisStretch, Children: []woxwidget.Widget{
			woxwidget.Container{Height: 16, Child: woxwidget.Text{Value: detail.Label, Style: woxui.TextStyle{Size: ChatScaledSize(tool.DensityScale, 11), Weight: woxui.FontWeightSemibold}, Color: theme.ResultSubtitle}},
			woxwidget.Container{Height: valueHeight, Color: woxui.Color{A: 20}, BorderColor: woxui.Color{A: 10}, BorderWidth: 1, Padding: woxwidget.Insets{Left: 6, Top: 6, Right: 6, Bottom: 6}, Child: woxwidget.TextBlock{Value: detail.Value, Height: detail.Layout.Size.Height, Style: woxui.TextStyle{Size: ChatScaledSize(tool.DensityScale, 11)}, LineHeight: ChatScaledSize(tool.DensityScale, 16), Color: theme.PreviewText, Layout: &detail.Layout}},
		}}})
	}
	return woxwidget.Container{Width: width, Height: tool.DetailsHeight, Radius: 8, Color: panelColor, BorderColor: borderColor, BorderWidth: 1, Padding: woxwidget.Insets{Left: 8, Top: 8, Right: 8, Bottom: 8}, Child: woxwidget.Flex{Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisStretch, Children: children}}
}

func chatToolStatusGlyph(status string, color woxui.Color) woxwidget.Widget {
	switch status {
	case "succeeded":
		return woxcomponent.CheckCircleGlyph(14, color)
	case "failed":
		return woxcomponent.ErrorGlyph(14, color)
	case "streaming":
		return woxcomponent.PlayArrowGlyph(14, color)
	case "running":
		return woxcomponent.RefreshGlyph(14, color)
	default:
		return woxcomponent.HourglassGlyph(14, color)
	}
}

func chatToolCallHeight(tool ChatToolCallProps) float32 {
	if !tool.Expanded {
		return 28
	}
	return 42 + tool.DetailsHeight
}

func chatToolActivityDetailsHeight(tools []ChatToolCallProps) float32 {
	height := float32(0)
	for _, tool := range tools {
		height += chatToolCallHeight(tool) + 6
	}
	return height
}

// chatMessageActions builds the available controller-owned message actions.
func chatMessageActions(props ChatMessageProps, visible bool, onHover func(bool, woxui.Rect)) ([]woxwidget.Widget, float32) {
	if !visible {
		return nil, 0
	}
	hoverBackground := props.Theme.ResultSubtitle
	hoverBackground.A = uint8(float32(hoverBackground.A) * 0.1)
	actions := make([]woxwidget.Widget, 0, 2)
	width := float32(0)
	appendAction := func(name, label string, actionWidth float32, icon woxwidget.Widget, action func()) {
		if action == nil {
			return
		}
		if len(actions) > 0 {
			width += 8
		}
		width += actionWidth
		actions = append(actions, woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "chat-" + name + "-" + props.Key, Label: label, Icon: icon,
			Width: actionWidth, Height: 18, Radius: 5, HoverBackground: hoverBackground, FocusRingColor: props.Theme.Cursor, OnTap: action,
			OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if onHover != nil {
					onHover(inside, bounds)
				}
				if name == "copy" && props.OnTooltip != nil {
					props.OnTooltip(inside, label, bounds)
				}
			},
		}))
	}
	copyLabel := props.CopyLabel
	copyIcon := woxcomponent.CopyGlyph(14, props.Theme.ResultSubtitle)
	if props.Copied {
		copyIcon = woxcomponent.CheckGlyph(14, props.Theme.ResultSubtitle)
		if props.CopiedLabel != "" {
			copyLabel = props.CopiedLabel
		}
	}
	var onCopy func()
	if props.OnCopy != nil {
		onCopy = func() { _ = props.OnCopy() }
	}
	appendAction("copy", copyLabel, 18, copyIcon, onCopy)
	appendAction("edit", props.EditLabel, 18, woxcomponent.EditGlyph(14, props.Theme.ResultSubtitle), props.OnEdit)
	appendAction("retry", props.RetryLabel, 18, woxcomponent.RefreshGlyph(14, props.Theme.ResultSubtitle), props.OnRetry)
	return actions, width
}

// chatMessageActionWidth reserves the Flutter toolbar width while hover metadata is hidden.
func chatMessageActionWidth(props ChatMessageProps) float32 {
	count := 0
	if props.OnCopy != nil {
		count++
	}
	for _, action := range []func(){props.OnEdit, props.OnRetry} {
		if action != nil {
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return float32(count*18 + (count-1)*8)
}

// chatMessageHeight derives the card extent from the visible message sections.
func chatMessageHeight(props ChatMessageProps) float32 {
	if props.Kind == "waiting" {
		return ChatScaledSize(props.DensityScale, 24)
	}
	if props.Kind == "round" {
		return 30
	}
	if props.Kind == "tool-activity" {
		height := float32(34)
		if props.RoundExpanded {
			height += chatToolActivityDetailsHeight(props.Tools) + 6
		}
		return height
	}
	height := float32(0)
	parts := 0
	add := func(value float32) {
		if value <= 0 {
			return
		}
		height += value
		parts++
	}
	showRoleHeader := props.Role == "tool" || props.Role == "system" || props.ToolText != ""
	if showRoleHeader {
		add(18)
	}
	pendingTiles := 0
	for _, attachment := range props.Attachments {
		if chatAttachmentIsTile(attachment) {
			pendingTiles++
			continue
		}
		if pendingTiles > 0 {
			add(chatAttachmentTileSize)
			pendingTiles = 0
		}
		add(chatAttachmentHeight(attachment))
	}
	if pendingTiles > 0 {
		add(chatAttachmentTileSize)
	}
	if props.ToolText != "" {
		add(props.ToolLayout.Size.Height)
	} else {
		if props.Reasoning != "" {
			add(props.ReasoningLayout.Size.Height)
			if props.Text != "" {
				height += 3
			}
		}
		if props.Text != "" {
			textHeight := props.TextLayout.Size.Height
			if props.TextTrailing != nil {
				textHeight = max(float32(32), textHeight)
			}
			add(textHeight)
		}
	}
	if props.Skills != "" {
		add(18)
	}
	if len(props.Images) > 0 {
		add(82)
	}
	if !showRoleHeader && props.ShowMeta {
		add(18)
	}
	verticalPadding := float32(6)
	if props.Role == "user" {
		verticalPadding = 16
	}
	return height + float32(max(0, parts-1))*3 + verticalPadding
}

// ChatInputProps contains the committed input value and toolbar state.
type ChatInputProps struct {
	ReasoningLabel, ContextLabel string
	ContextPercent               int
	OnReasoning, OnContext       func()
	OnTooltip                    func(bool, string, woxui.Rect)
	ProjectVisible, ProjectBusy  bool
	ProjectLabel                 string
	ProjectIcon                  *woxui.Image
	OnProjects                   func()
	Disabled                     bool
	Width                        float32
	Height                       float32
	DensityScale                 float32
	Key                          string
	Editing                      woxui.TextEditingState
	Focused                      bool
	Hint                         string
	Window                       *woxui.Window
	Model                        string
	ModelWidth                   float32
	Status                       string
	StatusColor                  woxui.Color
	ActionLabel                  string
	SendLabel                    string
	StopLabel                    string
	OnStop                       func()
	Sending                      bool
	Importing                    bool
	Attachments                  []ChatAttachmentProps
	QuoteDismissLabel            string
	RichRuns                     []woxcomponent.TextFieldRichRun
	AtomicTokens                 []woxcomponent.TextFieldTokenRange
	Theme                        woxcomponent.Theme
	OnFocus                      func()
	OnChanged                    func(string)
	OnKey                        func(woxui.KeyEvent) bool
	OnPaste                      func(string) bool `boundary:"stable"`
	OnAttach                     func()
	AttachLabel                  string
	OnModels                     func()
	OnSend                       func()
	OnDismissAttachment          func(string)
}

// chatComposerSelectorProps keeps the project and model chips on the same compact layout.
type chatComposerSelectorProps struct {
	ID, Label           string
	Width, DensityScale float32
	Icon                *woxui.Image
	Disabled            bool
	Theme               woxcomponent.Theme
	OnTap               func()
}

type chatModelSelectorState struct{ hovered bool }

// ChatModelSelector shares its compact chip treatment with project selection.
func ChatModelSelector(props ChatInputProps) woxwidget.Widget {
	return chatComposerSelector(chatComposerSelectorProps{
		ID: "chat-models-" + props.Key, Label: props.Model, Width: props.ModelWidth,
		DensityScale: props.DensityScale, Theme: props.Theme, OnTap: props.OnModels,
	})
}

func chatComposerSelector(props chatComposerSelectorProps) woxwidget.Widget {
	return woxwidget.Stateful{Key: woxwidget.Key(props.ID), Type: (*chatModelSelectorState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &chatModelSelectorState{} }}
}

// chatComposerSelectorChromeWidth adds individually rounded icon, gap and padding slots.
func chatComposerSelectorChromeWidth(scale float32) float32 {
	return 3*ChatScaledSize(scale, 4) + ChatScaledSize(scale, 16) + ChatScaledSize(scale, 5) + ChatScaledSize(scale, 14)
}

func (s *chatModelSelectorState) InitState(_ woxwidget.StateContext, _ any)          {}
func (s *chatModelSelectorState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}

// Build reserves the icon and chevron before truncating the label, even for very long names.
func (s *chatModelSelectorState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(chatComposerSelectorProps)
	scale := func(n float32) float32 { return ChatScaledSize(props.DensityScale, n) }
	background := woxui.Color{}
	if s.hovered && !props.Disabled {
		background = props.Theme.SelectedBackground
		background.A = 40
	}
	color := props.Theme.ResultTitle
	if props.Disabled {
		color.A = woxcomponent.DisabledContentAlpha
	}
	iconColor, arrowColor := color, color
	if !props.Disabled {
		iconColor.A, arrowColor.A = 180, 140
	}
	icon := woxcomponent.SparklesGlyph(scale(16), iconColor)
	if props.Icon != nil {
		icon = woxwidget.Image{Source: props.Icon, Width: scale(16), Height: scale(16)}
	}
	child := woxwidget.Container{Width: props.Width, Height: scale(20), Radius: scale(4), Color: background,
		Padding: woxwidget.Insets{Left: scale(4), Right: scale(4)}, Child: woxwidget.Align{Height: scale(20), Vertical: 0.5, Child: woxwidget.Flex{
			Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
				icon, woxwidget.Container{Width: scale(5)},
				// AlignmentY centers the measured glyphs in the 18 slot; Align then shares that centerline with the icon.
				woxwidget.Expanded{Child: woxwidget.Align{Height: scale(20), Vertical: 0.5, Child: woxwidget.TextBlock{Value: props.Label, Height: scale(18), LineHeight: scale(18), MaxLines: 1, AlignmentY: 0.5, Style: woxui.TextStyle{Size: scale(11)}, Color: color}}},
				woxwidget.Container{Width: scale(4)}, woxcomponent.KeyboardArrowDownGlyph(scale(14), arrowColor),
			},
		}}}
	if props.Width < scale(64) {
		child.Padding = woxwidget.Insets{}
		child.Child = woxwidget.Align{Horizontal: 0.5, Vertical: 0.5, Child: icon}
	}
	onTap := props.OnTap
	actions := []woxui.AccessibilityAction{woxui.AccessibilityActionActivate}
	if props.Disabled {
		onTap, actions = nil, nil
	}
	gesture := woxwidget.Gesture{ID: props.ID, OnTap: onTap, OnHover: func(inside bool) {
		if inside != s.hovered {
			context.SetState(func() { s.hovered = inside })
		}
	}, Child: child}
	key := woxwidget.Key(props.ID)
	return woxwidget.Semantics{Key: key, AutomationID: props.ID, Role: woxui.AccessibilityRoleButton, Label: props.Label,
		Disabled: props.Disabled, Actions: actions,
		Child: woxwidget.Focusable{Key: key, Disabled: props.Disabled, FocusRingColor: props.Theme.Cursor, FocusRingRadius: scale(4), OnKey: func(event woxui.KeyEvent) bool {
			if event.Key != woxui.KeyEnter && event.Key != woxui.KeySpace {
				return false
			}
			if event.Down && onTap != nil {
				onTap()
			}
			return true
		}, Child: gesture}}
}
func (s *chatModelSelectorState) Dispose() {}

// Status gets its own line so a long model or project label cannot hide a validation error.
func chatStatusHeight(props ChatInputProps) float32 {
	if props.Status == "" {
		return 0
	}
	return ChatScaledSize(props.DensityScale, 32)
}

// ChatInput builds the multiline editor card and send toolbar.
func ChatInput(props ChatInputProps) woxwidget.Widget {
	if props.SendLabel != "" {
		props.ActionLabel = props.SendLabel
	}
	if props.Sending && props.OnStop != nil {
		props.OnSend = props.OnStop
		props.ActionLabel = props.StopLabel
	}
	if props.AttachLabel == "" {
		props.AttachLabel = "Attach file"
	}
	quoteHeight := chatComposerAttachmentsExtentFor(props.Attachments, props.DensityScale)
	style := woxui.TextStyle{Size: ChatMessageFontSize(props.DensityScale)}
	lineHeight := ChatScaledSize(props.DensityScale, chatComposerLineHeight)
	innerWidth := max(float32(0), props.Width-chatComposerEditorPaddingX*2)
	contentLines := max(1, woxcomponent.TextFieldVisualLineCount(props.Editing.Text, props.Window, style, innerWidth, props.RichRuns))
	lineCount := chatComposerClampLines(contentLines)
	editorHeight := chatComposerEditorHeightFor(lineCount, props.DensityScale)
	extraToolbar := ChatProjectToolbarExtra(props, props.Width)
	cardHeight := editorHeight + chatComposerToolbarHeight + quoteHeight + chatComposerToolbarGap + extraToolbar + chatStatusHeight(props)
	fieldHeight := editorHeight
	maxLines := chatComposerMaxLines
	if contentLines > chatComposerMaxLines {
		// The shared scroller owns overflow. The field stays tall enough to paint every line.
		fieldHeight = chatComposerContentHeightFor(contentLines, props.DensityScale)
		maxLines = max(contentLines, chatComposerMaxLines)
	}
	hint := props.Hint
	if props.Editing.Text == "" && props.Window != nil {
		hint, _ = woxwidget.EllipsizeEnd(props.Window, hint, style, innerWidth)
	}
	input := woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
		ID: "chat-input-" + props.Key, Label: props.Hint, Hint: hint, Width: props.Width, Height: fieldHeight,
		Padding: woxwidget.Insets{Left: chatComposerEditorPaddingX, Top: chatComposerEditorPaddingTop, Right: chatComposerEditorPaddingX, Bottom: chatComposerEditorPaddingBottom}, Transparent: true, DisableHover: true,
		Style: style, LineHeight: lineHeight, Value: props.Editing.Text, Focused: props.Focused, MaxLines: maxLines, Window: props.Window, Theme: props.Theme.Controls,
		RichRuns: props.RichRuns, AtomicTokens: props.AtomicTokens, OnPaste: props.OnPaste, Disabled: props.Disabled,
		OnChanged: props.OnChanged, OnKey: props.OnKey, OnFocusChange: func(focused bool) {
			if focused && props.OnFocus != nil {
				props.OnFocus()
			}
		},
	})
	if contentLines > chatComposerMaxLines {
		caretLine := woxcomponent.TextFieldVisualLineIndex(props.Editing.Text, props.Editing.Selection.Focus, props.Window, style, innerWidth, props.RichRuns)
		caretTop := chatComposerEditorPaddingTop + float32(caretLine)*lineHeight
		input = woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: woxwidget.Key("chat-input-scroll-" + props.Key), Width: props.Width, Height: editorHeight,
			ContentHeight: fieldHeight, Content: input, AlwaysShowScrollbar: true,
			KeepVisible: &woxwidget.ScrollRange{Start: caretTop, End: caretTop + lineHeight},
			Theme:       props.Theme.Controls, ThumbColor: props.Theme.ResultTitle, AutomationID: "chat-input-scroll-" + props.Key, Label: props.Hint,
		})
	}
	border := props.Theme.ResultSubtitle
	border.A = uint8(float32(border.A) * 0.07)
	background := props.Theme.ResultSubtitle
	background.A = uint8(float32(background.A) * 0.08)
	if props.Focused {
		border = props.Theme.Cursor
		border.A = uint8(float32(border.A) * 0.40)
	}
	scale := func(n float32) float32 { return ChatScaledSize(props.DensityScale, n) }
	cardChildren := make([]woxwidget.Widget, 0, 5)
	cardChildren = append(cardChildren, chatComposerAttachmentPanes(props)...)
	cardChildren = append(cardChildren, input)
	if props.Status != "" {
		cardChildren = append(cardChildren, woxwidget.Container{Width: props.Width, Height: chatStatusHeight(props), Padding: woxwidget.Insets{Left: scale(8), Right: scale(8)}, Child: woxwidget.TextBlock{Value: props.Status, Style: woxui.TextStyle{Size: scale(woxcomponent.SettingsHelpFontSize)}, Height: chatStatusHeight(props), LineHeight: scale(16), MaxLines: 2, Color: props.StatusColor}})
	}
	if extraToolbar > 0 {
		cardChildren = append(cardChildren, woxwidget.Container{Width: props.Width, Height: extraToolbar, Padding: woxwidget.Insets{Left: 8, Right: 8}, Child: ChatProjectSelector(props, ChatProjectSelectorWidth(props, max(0, props.Width-16)))})
	}
	cardChildren = append(cardChildren,
		woxwidget.Container{Width: props.Width, Height: chatComposerToolbarGap},
		chatComposerToolbar(props),
	)
	card := woxwidget.Container{Width: props.Width, Height: cardHeight, Radius: ChatScaledSize(props.DensityScale, 12), Color: background, BorderColor: border, BorderWidth: 1, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: cardChildren}}
	return woxwidget.Container{Width: props.Width, Height: chatComposerHeightForAttachments(props.Attachments, lineCount, props.DensityScale) + extraToolbar + chatStatusHeight(props), Padding: woxwidget.Insets{Top: 6, Bottom: chatComposerBottomInset}, Child: card}
}

// Both the flexible toolbar and its floating menus use these logical widths.
type chatToolbarSizes struct {
	inset, button, gap     float32
	project, model, effort float32
	context                bool
}

// Reserve the action targets before shortening selectors. Narrow previews can
// still open the reasoning picker from its glyph when the label cannot fit.
func chatToolbarLayout(p ChatInputProps) chatToolbarSizes {
	s := func(n float32) float32 { return ChatScaledSize(p.DensityScale, n) }
	sizes := chatToolbarSizes{inset: s(8), button: s(chatComposerButtonSize), gap: s(chatComposerButtonGap)}
	slot := sizes.button + sizes.gap
	remaining := p.Width - 2*sizes.inset - slot - sizes.gap
	if p.OnAttach != nil {
		remaining -= slot
	}
	if p.ContextLabel != "" && remaining >= 3*slot {
		sizes.context = true
		remaining -= slot
	}
	if p.ProjectVisible && ChatProjectToolbarExtra(p, p.Width) == 0 {
		sizes.project = ChatProjectSelectorWidth(p, min(s(180), remaining*0.44))
		remaining -= sizes.project + sizes.gap
	}
	chrome := chatComposerSelectorChromeWidth(p.DensityScale)
	measure := func(label string) float32 {
		metrics, _ := p.Window.MeasureText(label, woxui.TextStyle{Size: s(woxcomponent.TailFontSize)})
		return max(s(72), metrics.Size.Width+chrome)
	}
	if p.ReasoningLabel != "" && remaining >= 2*sizes.button+sizes.gap {
		sizes.effort = min(s(132), measure(p.ReasoningLabel), remaining*0.44)
		if sizes.effort < s(72) {
			sizes.effort = sizes.button
		}
		remaining -= sizes.effort + sizes.gap
	}
	sizes.model = p.ModelWidth
	if sizes.model <= 0 {
		sizes.model = min(s(267), measure(p.Model))
	}
	sizes.model = min(sizes.model, max(0, remaining))
	return sizes
}

// A single flex row keeps the context button next to Send at every width.
func chatComposerToolbar(p ChatInputProps) woxwidget.Widget {
	s := func(n float32) float32 { return ChatScaledSize(p.DensityScale, n) }
	sizes := chatToolbarLayout(p)
	hover := p.Theme.SelectedBackground
	hover.A = 40
	iconColor := p.Theme.ResultTitle
	iconColor.A = 180
	var buttons []woxwidget.Widget
	if p.OnAttach != nil {
		attachColor := iconColor
		if p.Importing {
			attachColor.A = woxcomponent.DisabledContentAlpha
		}
		buttons = append(buttons, woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "chat-attach-" + p.Key, Label: p.AttachLabel, Icon: woxcomponent.AddGlyph(s(16), attachColor),
			Width: sizes.button, Height: sizes.button, Radius: s(4),
			HoverBackground: hover, FocusRingColor: p.Theme.Cursor, Disabled: p.Importing, OnTap: p.OnAttach,
		}))
	}
	if sizes.project > 0 {
		buttons = append(buttons, ChatProjectSelector(p, sizes.project))
	}
	p.ModelWidth = sizes.model
	if sizes.model > 0 {
		buttons = append(buttons, ChatModelSelector(p))
	}
	if sizes.effort > 0 {
		buttons = append(buttons, chatComposerSelector(chatComposerSelectorProps{
			ID: "chat-reasoning-" + p.Key, Label: p.ReasoningLabel, Width: sizes.effort, Icon: woxcomponent.IconImage(icons.ControlBrain, s(16), iconColor),
			DensityScale: p.DensityScale, Theme: p.Theme, OnTap: p.OnReasoning,
		}))
	}
	buttons = append(buttons, woxwidget.Expanded{Child: woxwidget.Container{}})
	if sizes.context {
		color := p.Theme.ResultSubtitle
		if p.ContextPercent >= 90 {
			color = p.Theme.ErrorText
		}
		buttons = append(buttons, woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "chat-context-" + p.Key, Label: p.ContextLabel, Icon: woxcomponent.WoxProgressIndicator(s(16), p.ContextPercent, false, color),
			Width: sizes.button, Height: sizes.button, Radius: s(4), HoverBackground: hover, FocusRingColor: p.Theme.Cursor, OnTap: p.OnContext,
			OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if p.OnTooltip != nil {
					p.OnTooltip(inside, p.ContextLabel, bounds)
				}
			},
		}))
	}
	if p.Importing && !p.Sending {
		iconColor.A = woxcomponent.DisabledContentAlpha
	}
	icon := woxcomponent.SendGlyph(s(16), iconColor)
	if p.Sending && p.OnStop != nil {
		icon = woxcomponent.StopGlyph(s(16), iconColor)
	}
	buttons = append(buttons, woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: "chat-send-" + p.Key, Label: p.ActionLabel, Icon: icon,
		Width: sizes.button, Height: sizes.button, Radius: s(4),
		HoverBackground: hover, FocusRingColor: p.Theme.Cursor, Disabled: p.Importing && !p.Sending, OnTap: p.OnSend,
	}))
	return woxwidget.Container{Width: p.Width, Height: chatComposerToolbarHeight, Padding: woxwidget.Insets{Left: sizes.inset, Right: sizes.inset},
		Child: woxwidget.Align{Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: sizes.gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: buttons}}}
}

// chatComposerAttachmentPanes stacks a horizontal file/image strip above quote cards.
func chatComposerAttachmentPanes(props ChatInputProps) []woxwidget.Widget {
	tiles := make([]woxwidget.Widget, 0, len(props.Attachments))
	quotes := make([]woxwidget.Widget, 0, len(props.Attachments))
	for _, attachment := range props.Attachments {
		id := attachment.ID
		var dismiss func()
		if props.OnDismissAttachment != nil {
			dismiss = func() { props.OnDismissAttachment(id) }
		}
		card := chatAttachmentCard(attachment, props.Width, props.Theme, props.QuoteDismissLabel, dismiss, false, props.DensityScale)
		if chatAttachmentIsTile(attachment) {
			tiles = append(tiles, card)
			continue
		}
		quotes = append(quotes, card)
	}
	panes := make([]woxwidget.Widget, 0, 2)
	if len(tiles) > 0 {
		panes = append(panes, chatComposerAttachmentStrip(props.Key, props.Width, tiles, props.Theme))
	}
	if len(quotes) > 3 {
		// A large selection must not push the editor and Send button out of the window.
		panes = append(panes, woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: woxwidget.Key("chat-attachments-" + props.Key), Width: props.Width, Height: float32(3) * chatQuoteCardHeight,
			ContentHeight: float32(len(quotes)) * chatQuoteCardHeight, Theme: props.Theme.Controls, ThumbColor: props.Theme.ResultSubtitle,
			Content: woxwidget.Flex{Axis: woxwidget.Vertical, Children: quotes},
		}))
	} else {
		panes = append(panes, quotes...)
	}
	return panes
}

// chatComposerAttachmentStrip keeps every file/image on one reserved row.
func chatComposerAttachmentStrip(key string, width float32, tiles []woxwidget.Widget, theme woxcomponent.Theme) woxwidget.Widget {
	innerWidth := max(float32(0), width-chatComposerAttachmentInset*2)
	contentWidth := float32(len(tiles))*chatAttachmentTileSize + float32(max(0, len(tiles)-1))*chatAttachmentTileGap
	row := woxwidget.Widget(woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: chatAttachmentTileGap, Children: tiles})
	if contentWidth > innerWidth {
		row = woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: woxwidget.Key("chat-attachments-" + key), Width: innerWidth, Height: chatAttachmentTileSize,
			ContentWidth: contentWidth, Horizontal: true, Theme: theme.Controls, ThumbColor: theme.ResultSubtitle, Content: row,
		})
	}
	return woxwidget.Container{Width: width, Height: chatComposerAttachmentStripHeight, Padding: woxwidget.Insets{Left: chatComposerAttachmentInset, Top: chatComposerAttachmentInset, Right: chatComposerAttachmentInset}, Child: row}
}

// chatAttachmentHeight matches quote-card geometry used by the message scroll list.
func chatAttachmentHeight(attachment ChatAttachmentProps) float32 {
	if chatAttachmentIsTile(attachment) {
		return chatAttachmentTileSize
	}
	return attachment.Layout.Size.Height + 36
}

// chatAttachmentCard renders file/image tiles or a quote reference card.
func chatAttachmentCard(attachment ChatAttachmentProps, width float32, theme woxcomponent.Theme, dismissLabel string, dismiss func(), sent bool, scale float32) woxwidget.Widget {
	if chatAttachmentIsTile(attachment) {
		return chatAttachmentTile(attachment, theme, dismissLabel, dismiss)
	}
	return chatQuoteCard(attachment, width, theme, dismissLabel, dismiss, sent, scale)
}

// chatAttachmentTile is a fixed square so many drafts share one composer row.
func chatAttachmentTile(attachment ChatAttachmentProps, theme woxcomponent.Theme, dismissLabel string, dismiss func()) woxwidget.Widget {
	fill := theme.ResultSubtitle
	fill.A = uint8(float32(fill.A) * 0.10)
	border := theme.ResultSubtitle
	border.A = uint8(float32(border.A) * 0.14)
	labelColor := theme.PreviewText
	iconColor := theme.ResultSubtitle
	var body woxwidget.Widget
	if attachment.Kind == "image" && attachment.Image != nil {
		body = woxwidget.Image{Source: attachment.Image, Width: chatAttachmentTileSize, Height: chatAttachmentTileSize, Fit: woxwidget.ImageFitCover, Radius: chatAttachmentTileRadius}
	} else {
		icon := woxwidget.Widget(woxcomponent.ArticleGlyph(chatAttachmentTileIconSize, iconColor))
		if attachment.Image != nil {
			icon = woxwidget.Image{Source: attachment.Image, Width: chatAttachmentTileIconSize, Height: chatAttachmentTileIconSize, Fit: woxwidget.ImageFitContain}
		}
		labelWidth := max(float32(0), chatAttachmentTileSize-32)
		body = woxwidget.Container{Width: chatAttachmentTileSize, Height: chatAttachmentTileSize, Radius: chatAttachmentTileRadius, Color: fill, BorderColor: border, BorderWidth: 1, Child: woxwidget.Flex{
			Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisStretch, Children: []woxwidget.Widget{
				woxwidget.Expanded{Child: woxwidget.Align{Horizontal: 0.5, Vertical: 0.5, Child: icon}},
				woxwidget.Container{Height: chatAttachmentTileLabelHeight, Padding: woxwidget.Insets{Left: 6, Right: 6, Bottom: 6}, Child: woxwidget.Flex{
					Axis: woxwidget.Horizontal, Gap: 4, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
						woxcomponent.ArticleGlyph(12, iconColor),
						woxwidget.TextBlock{Value: attachment.Label, Width: labelWidth, Height: 16, MaxLines: 1, Style: woxui.TextStyle{Size: woxcomponent.CompactButtonFontSize}, LineHeight: 16, Color: labelColor},
					},
				}},
			},
		}}
	}
	layers := []woxwidget.StackChild{{Child: body}}
	if dismiss != nil {
		layers = append(layers, woxwidget.StackChild{Top: 4, Right: 4, AnchorRight: true, Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "chat-attachment-dismiss-" + attachment.ID, Label: dismissLabel, Icon: woxcomponent.CloseGlyph(12, iconColor),
			Width: chatAttachmentTileDismissSize, Height: chatAttachmentTileDismissSize, Radius: 10, Background: chatAttachmentTileDismissBackground(theme),
			HoverBackground: chatIconHoverBackground(theme), FocusRingColor: theme.Cursor, OnTap: dismiss,
		})})
	}
	return woxwidget.Semantics{AutomationID: "chat-attachment-" + attachment.ID, Role: woxui.AccessibilityRoleGroup, Label: attachment.Label + ": " + attachment.Text,
		Child: woxwidget.Stack{Width: chatAttachmentTileSize, Height: chatAttachmentTileSize, Children: layers},
	}
}

// chatAttachmentTileDismissBackground stays opaque enough to read on photos and glass chrome.
func chatAttachmentTileDismissBackground(theme woxcomponent.Theme) woxui.Color {
	background := theme.ActionBackground
	if background.A < 180 {
		background.A = 200
	}
	return background
}

// chatIconHoverBackground uses the quiet ResultSubtitle wash shared by chat icon actions.
func chatIconHoverBackground(theme woxcomponent.Theme) woxui.Color {
	hover := theme.ResultSubtitle
	hover.A = uint8(float32(hover.A) * 0.1)
	return hover
}

// chatQuoteCard shares the reference treatment between the composer and sent messages.
// Sent messages preserve line breaks and show the full reference; drafts stay compact.
func chatQuoteCard(attachment ChatAttachmentProps, width float32, theme woxcomponent.Theme, dismissLabel string, dismiss func(), sent bool, scale float32) woxwidget.Widget {
	lineHeight := ChatScaledSize(scale, 14)
	fontSize := ChatScaledSize(scale, woxcomponent.CompactButtonFontSize)
	height := chatQuoteCardHeightFor(scale)
	textHeight := lineHeight * 2
	textWidth := max(float32(0), width-68-chatComposerAttachmentInset)
	value := chatQuotePreviewText(attachment.Text)
	var layout *woxwidget.TextBlockLayout
	maxLines := 2
	if sent {
		height = attachment.Layout.Size.Height + 36
		textHeight = attachment.Layout.Size.Height
		textWidth = max(float32(0), width-32)
		value = attachment.Text
		layout = &attachment.Layout
		maxLines = 0
		lineHeight = ChatScaledSize(scale, 18)
		fontSize = ChatScaledSize(scale, woxcomponent.SettingsHelpFontSize)
	}
	labelColor := theme.ResultSubtitle
	textColor := theme.PreviewText
	if sent {
		labelColor = theme.SelectedSubtitle
		textColor = theme.SelectedTitle
	}
	text := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 2, Children: []woxwidget.Widget{
		woxwidget.Text{Value: attachment.Label, Style: woxui.TextStyle{Size: ChatScaledSize(scale, woxcomponent.CompactButtonFontSize), Weight: woxui.FontWeightSemibold}, Color: labelColor},
		woxwidget.TextBlock{Value: value, Width: textWidth, Height: textHeight, MaxLines: maxLines, Style: woxui.TextStyle{Size: fontSize}, LineHeight: lineHeight, Color: textColor, Layout: layout},
	}}
	rowChildren := []woxwidget.Widget{
		woxcomponent.FormatGlyph("quote", 16, woxcomponent.DocumentListMarkerColor),
		woxwidget.Expanded{Child: text},
	}
	if dismiss != nil {
		rowChildren = append(rowChildren, woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: "chat-quote-dismiss-" + attachment.ID, Label: dismissLabel, Icon: woxcomponent.CloseGlyph(14, labelColor),
			Width: 28, Height: 28, Radius: 14, HoverBackground: chatIconHoverBackground(theme), FocusRingColor: theme.Cursor, OnTap: dismiss,
		}))
	}
	card := woxwidget.Container{Width: width, Height: height, Padding: woxwidget.Insets{Left: 8, Top: 6, Bottom: 6},
		LeftBorderColor: woxcomponent.DocumentListMarkerColor, LeftBorderWidth: 2,
		Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: rowChildren},
	}
	var content woxwidget.Widget = card
	if !sent {
		// Keep the quote accent clear of the composer's rounded outer border.
		card.Width = max(float32(0), width-chatComposerAttachmentInset)
		card.Height = height - 12
		card.Padding.Top, card.Padding.Bottom = 0, 0
		content = woxwidget.Container{Width: width, Height: height, Padding: woxwidget.Insets{Left: chatComposerAttachmentInset, Top: 6, Bottom: 6}, Child: card}
	}
	return woxwidget.Semantics{
		AutomationID: "chat-quote-" + attachment.ID, Role: woxui.AccessibilityRoleGroup, Label: attachment.Label + ": " + attachment.Text,
		Child: content,
	}
}

// chatQuotePreviewText collapses selected text into a compact composer preview.
func chatQuotePreviewText(quote string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(quote)), " ")
}

// ChatQuestionOptionProps contains one ask-user option.
type ChatQuestionOptionProps struct {
	ID       string
	Label    string
	Selected bool
	OnSelect func()
}

// ChatQuestionInputProps contains the optional committed free-form answer.
type ChatQuestionInputProps struct {
	ID        string
	Height    float32
	Editing   woxui.TextEditingState
	Focused   bool
	Window    *woxui.Window
	OnFocus   func()
	OnChanged func(string)
	OnKey     func(woxui.KeyEvent) bool
}

// ChatQuestionProps contains the typed ask-user options and actions.
type ChatQuestionProps struct {
	Width        float32
	Height       float32
	DensityScale float32
	Question     string
	Options      []ChatQuestionOptionProps
	Input        *ChatQuestionInputProps
	Theme        woxcomponent.Theme
	OnCancel     func()
	OnSubmit     func()
}

// ChatQuestion builds the inline ask-user panel.
func ChatQuestion(props ChatQuestionProps) woxwidget.Widget {
	innerWidth := max(float32(0), props.Width-24)
	questionLine := ChatScaledSize(props.DensityScale, 17)
	questionHeight := max(float32(34), questionLine*2)
	children := []woxwidget.Widget{woxwidget.Container{Width: innerWidth, Height: questionHeight, Child: woxwidget.TextBlock{Value: props.Question, Width: innerWidth, Height: questionHeight, MaxLines: 2, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 12), Weight: woxui.FontWeightSemibold}, LineHeight: questionLine, Color: props.Theme.PreviewText}}}
	for _, option := range props.Options {
		background := props.Theme.QueryBackground
		if option.Selected {
			background = props.Theme.SelectedBackground
		}
		children = append(children, woxwidget.Gesture{ID: option.ID, OnTap: option.OnSelect, Child: woxwidget.Container{
			Width: innerWidth, Height: 40, Radius: 7, Color: background, Padding: woxwidget.Insets{Left: 10, Right: 10}, Child: woxwidget.Align{Height: 40, Vertical: 0.5, Child: woxwidget.Text{Value: option.Label, Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11)}, Color: props.Theme.PreviewText}},
		}})
	}
	if props.Input != nil {
		children = append(children, woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
			ID: props.Input.ID, Label: "Answer", Hint: "Type an answer…", Width: innerWidth, Height: props.Input.Height,
			Radius: 7, Padding: woxwidget.Insets{Left: 10, Top: 8, Right: 10, Bottom: 8}, Background: props.Theme.QueryBackground,
			Style: woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 12)}, Value: props.Input.Editing.Text, Focused: props.Input.Focused, MaxLines: 4,
			Window: props.Input.Window, Theme: props.Theme.Controls, OnChanged: props.Input.OnChanged, OnKey: props.Input.OnKey,
			OnFocusChange: func(focused bool) {
				if focused && props.Input.OnFocus != nil {
					props.Input.OnFocus()
				}
			},
		}))
	}
	children = append(children, woxwidget.Align{Width: innerWidth, Height: 32, Horizontal: 1, Vertical: 0.5, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, Children: []woxwidget.Widget{
		woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: "chat-question-cancel", Label: "Cancel", Variant: woxcomponent.ButtonSurface, OnTap: props.OnCancel, Theme: props.Theme.Controls}),
		woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: "chat-question-submit", Label: "Submit", Variant: woxcomponent.ButtonPrimary, OnTap: props.OnSubmit, Theme: props.Theme.Controls}),
	}}})
	return woxwidget.Container{Width: props.Width, Height: props.Height, Radius: 9, Color: props.Theme.ActionBackground, Padding: woxwidget.Insets{Left: 12, Top: 8, Right: 12, Bottom: 8}, Child: woxwidget.Clip{
		Width: innerWidth, Height: max(float32(0), props.Height-16), Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 6, Children: children},
	}}
}
