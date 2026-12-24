package preview

import (
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// ChatConversationProps is the host contract for a complete embedded conversation.
// Hosts supply data and actions; pane geometry and the composer toolbar belong here.
type ChatConversationProps struct {
	ChatPreviewProps
	Footer   woxwidget.Widget
	Question *ChatQuestionProps
	// PrepareMessages supports cached rich messages and tool rounds in AI Chat.
	// It runs before building widgets, never inside a cached Boundary.Build.
	PrepareMessages func(width, height float32) ChatMessagesProps
	PrepareCatalog  func(width, available float32) *ChatCatalogProps
}

// ChatConversation is shared by launcher chat, dedicated chat and theme assistance.
func ChatConversation(props ChatConversationProps) woxwidget.Widget {
	panes := prepareChatConversation(props)
	conversation := ChatPreview(panes)
	if props.Footer == nil {
		return conversation
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 8, Children: []woxwidget.Widget{
		conversation, woxwidget.Align{Width: props.Width, Height: 32, Horizontal: 1, Child: props.Footer},
	}}
}

const (
	chatMaxColumnWidth = float32(700)
	chatColumnInset    = float32(24)
	chatMessageEdge    = float32(2)
)

// chatColumnWidths uses the space left after the history split. The message stack
// already insets its bubbles, so only the remaining editor padding belongs here.
func chatColumnWidths(available, scale float32) (composer, messages float32) {
	// Keep compact panes usable when history is open, then grow the margins from 10 at 540 units to 24 at 680.
	inset := min(chatColumnInset, max(10, 10+(available-540)/10))
	composer = max(0, min(available-2*inset, ChatScaledSize(scale, chatMaxColumnWidth)))
	messages = max(0, composer-2*(chatComposerEditorPaddingX-chatMessageEdge))
	return composer, messages
}

// prepareChatConversation measures all common panes in the host window's logical units.
func prepareChatConversation(props ChatConversationProps) ChatPreviewProps {
	p := props.ChatPreviewProps
	if props.Footer != nil {
		p.Height = max(float32(0), p.Height-40)
	}
	available := p.Width
	if p.History != nil {
		available = max(0, available-p.History.Width)
	}
	width, messageWidth := available, available
	if !p.FlushHorizontal {
		width, messageWidth = chatColumnWidths(available, p.Input.DensityScale)
	}
	p.Input.Width = width
	padding := p.contentPadding()
	height := p.Height - padding.Top - padding.Bottom
	if p.Header != nil {
		height -= p.Header.Height
	}
	height = max(float32(0), height)
	if props.Question != nil {
		// Only the active editor participates in layout and IME focus. The host retains the draft.
		var panelHeight float32
		p.questionPanel, panelHeight = chatQuestionPanel(*props.Question, width, height, p.Input)
		height = max(float32(0), height-panelHeight)
	} else {
		p.Input.Height = chatComposerHeightForAttachments(p.Input.Attachments, chatComposerVisibleLines(p.Input.Editing.Text, width, p.Input.Window, p.Input.RichRuns, p.Input.DensityScale), p.Input.DensityScale) + ChatProjectToolbarExtra(p.Input, width) + chatStatusHeight(p.Input)
		height = max(float32(0), height-p.Input.Height)
	}
	if props.PrepareMessages != nil {
		p.Messages = props.PrepareMessages(messageWidth, height)
	} else {
		// Copy before measuring: callers may retain their message snapshots across frames.
		p.Messages.Messages = append([]ChatMessageProps(nil), p.Messages.Messages...)
		for i := range p.Messages.Messages {
			p.Messages.Messages[i] = MeasureChatMessage(p.Messages.Messages[i], p.Input.Window, messageWidth, nil)
		}
		p.Messages.ContentHeight, p.Messages.ExtentRevision = ChatMessagesScrollMetrics(p.Messages.Messages, height-14)
		style, lineHeight := p.Messages.EmptyTextStyle, p.Messages.EmptyLineHeight
		if style.Size <= 0 {
			style = woxui.TextStyle{Size: ChatScaledSize(p.Messages.DensityScale, 22), Weight: woxui.FontWeightSemibold}
		} else {
			style.Size = ChatScaledSize(p.Messages.DensityScale, style.Size)
		}
		if lineHeight <= 0 {
			lineHeight = ChatScaledSize(p.Messages.DensityScale, 36)
		} else {
			lineHeight = ChatScaledSize(p.Messages.DensityScale, lineHeight)
		}
		p.Messages.EmptyTextStyle, p.Messages.EmptyLineHeight = style, lineHeight
		p.Messages.EmptyTextWidth = max(float32(0), messageWidth-24)
		layout := woxwidget.LayoutTextBlock(p.Input.Window, p.Messages.EmptyMessage, style, p.Messages.EmptyTextWidth, 0, lineHeight)
		p.Messages.EmptyTextHeight, p.Messages.EmptyTextLayout = layout.Size.Height, &layout
	}
	p.Messages.Width, p.Messages.Height = messageWidth, height
	if props.Question != nil {
		p.Catalog = nil
		return p
	}
	hostKey := p.Input.OnKey
	p.Input.OnKey = func(event woxui.KeyEvent) bool {
		if hostKey != nil && hostKey(event) {
			return true
		}
		return ChatComposerKey(event, p.Input.Sending, p.Input.sendDisabled(), p.Input.OnSend, func(delta float32) {
			if p.Messages.OnScroll != nil {
				p.Messages.OnScroll(delta, max(float32(0), p.Messages.ContentHeight-max(float32(0), height-14)))
			}
		})
	}
	if props.PrepareCatalog != nil {
		p.Catalog = props.PrepareCatalog(width, height)
	}
	if p.Catalog != nil {
		catalog := *p.Catalog
		catalog.Width = width
		catalog.Height = ChatCatalogHeight(catalog.ContentHeight, catalog.Label != "", height)
		if catalog.Picker {
			maxWidth := float32(560)
			switch p.Panel {
			case "models":
				maxWidth = 488
			case "reasoning":
				maxWidth = 244
			case "context":
				maxWidth = 304
			}
			catalog.Width = min(width, ChatScaledSize(catalog.DensityScale, maxWidth))
			// Content height is scaled already; the header follows the same density.
			catalog.Height = ChatPickerHeight(catalog.ContentHeight, catalog.DensityScale, height)
		}
		p.Catalog = &catalog
	}
	return p
}

// ChatCatalogHeight fits short lists to their content and caps long command palettes.
func ChatCatalogHeight(contentHeight float32, hasTitle bool, available float32) float32 {
	height := max(float32(40), contentHeight) + 14
	if hasTitle {
		height += 28
	}
	return max(float32(0), min(height, 310, available))
}

// ChatCatalogKey handles command navigation consistently across conversation hosts.
func ChatCatalogKey(event woxui.KeyEvent, move func(int), activate, dismiss func()) bool {
	if !event.Down || event.Composing {
		return false
	}
	switch event.Key {
	case woxui.KeyEscape:
		dismiss()
	case woxui.KeyEnter:
		activate()
	case woxui.KeyArrowUp:
		move(-1)
	case woxui.KeyArrowDown, woxui.KeyTab:
		delta := 1
		if event.Key == woxui.KeyTab && event.Modifiers&woxui.KeyModifierShift != 0 {
			delta = -1
		}
		move(delta)
	default:
		return false
	}
	return true
}

// ChatComposerKey leaves composition and Shift+Enter to the native text editor.
func ChatComposerKey(event woxui.KeyEvent, sending, disabled bool, send func(), scrollPage func(float32)) bool {
	if !event.Down || event.Composing {
		return false
	}
	if event.Key == woxui.KeyEnter && event.Modifiers&woxui.KeyModifierShift == 0 {
		if !sending && !disabled && send != nil {
			send()
		}
		return true
	}
	if scrollPage != nil && (event.Key == woxui.KeyPageUp || event.Key == woxui.KeyPageDown) {
		delta := float32(-240)
		if event.Key == woxui.KeyPageDown {
			delta = 240
		}
		scrollPage(delta)
		return true
	}
	return false
}

// SubmitChatMessage consumes the composer only after the host accepts the turn.
// Request completion must never clear a newer draft or restore an already sent message.
func SubmitChatMessage(text string, accept func(string) bool, clearDraft func()) bool {
	if !accept(strings.TrimSpace(text)) {
		return false
	}
	clearDraft()
	return true
}

// ChatMessageTextWidth is the shared wrapping limit for plain text, reasoning and Markdown.
func ChatMessageTextWidth(width float32, role string) float32 {
	if role == "user" {
		return max(float32(24), (width-2*chatMessageEdge)*.82-24)
	}
	return max(float32(24), width-2*chatMessageEdge-4)
}

// MeasureChatMessage owns message geometry for every host; layout optionally supplies a cache.
func MeasureChatMessage(props ChatMessageProps, window *woxui.Window, width float32, layout func(string, string, woxui.TextStyle, float32, float32) woxwidget.TextBlockLayout) ChatMessageProps {
	if layout == nil {
		layout = func(_ string, text string, style woxui.TextStyle, width, lineHeight float32) woxwidget.TextBlockLayout {
			return woxwidget.LayoutTextBlock(window, text, style, width, 0, lineHeight)
		}
	}
	textWidth := ChatMessageTextWidth(width, props.Role)
	bodyWidth := textWidth
	if props.TextTrailing != nil {
		bodyWidth = max(float32(0), bodyWidth-38)
	}
	bodyStyle := woxui.TextStyle{Size: ChatMessageFontSize(props.DensityScale)}
	bodyLine := ChatMessageLineHeight(props.DensityScale)
	if props.Markdown == nil {
		if len(props.RichRuns) > 0 {
			size := woxcomponent.TextFieldVisualContentSize(props.Text, window, bodyStyle, bodyWidth, bodyLine, props.RichRuns)
			// WoxTextField treats zero padding as the default 12-unit inset; Bottom: 1
			// matches markdown selectable text and must be included in the measured height.
			props.TextLayout.Size = woxui.Size{Width: size.Width, Height: size.Height + 1}
		} else {
			props.TextLayout = layout("chat-text-"+props.Key, props.Text, bodyStyle, bodyWidth, bodyLine)
		}
	}
	props.ReasoningLayout = layout("chat-reasoning-"+props.Key, props.Reasoning, woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 11)}, textWidth, ChatScaledSize(props.DensityScale, 16))
	props.ContentWidth = textWidth
	if props.Role == "user" {
		props.ContentWidth = 0
		if len(props.RichRuns) > 0 {
			props.ContentWidth = props.TextLayout.Size.Width
		} else {
			for _, line := range props.TextLayout.Lines {
				if metrics, err := window.MeasureText(line, bodyStyle); err == nil {
					props.ContentWidth = max(props.ContentWidth, metrics.Size.Width)
				}
			}
		}
		if props.Skills != "" {
			if metrics, err := window.MeasureText(props.Skills, woxui.TextStyle{Size: ChatScaledSize(props.DensityScale, 10)}); err == nil {
				props.ContentWidth = max(props.ContentWidth, metrics.Size.Width)
			}
		}
		if len(props.Images) > 0 {
			props.ContentWidth = max(props.ContentWidth, float32(len(props.Images))*82+float32(len(props.Images)-1)*8)
		}
		if len(props.Attachments) > 0 {
			row := chatAttachmentRowSize(props.Attachments, props.DensityScale)
			props.ContentWidth = max(props.ContentWidth, row.Width)
			for _, attachment := range props.Attachments {
				if !chatAttachmentIsTile(attachment) {
					props.ContentWidth = textWidth
					break
				}
			}
		}
		props.ContentWidth = min(textWidth, props.ContentWidth)
	}
	return props
}
