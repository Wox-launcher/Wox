package preview

import (
	"strings"

	c "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	w "wox/ui/widget"
)

// ChatQuestionOptionProps separates the display text from the controller's answer value.
type ChatQuestionOptionProps struct {
	ID, Title, Subtitle   string
	Recommended, Selected bool
	OnSelect              func()
}

// ChatQuestionInputProps is present for an open question or the custom answer choice.
type ChatQuestionInputProps struct {
	Editing   ui.TextEditingState
	Focused   bool
	OnFocus   func()
	OnChanged func(string)
}

// ChatQuestionProps describes the current tool question in the presenting window.
type ChatQuestionProps struct {
	Key, Question                                          string
	RecommendedLabel, AnswerHint, CancelLabel, SubmitLabel string
	DensityScale                                           float32
	Window                                                 *ui.Window
	Theme                                                  c.Theme
	Options                                                []ChatQuestionOptionProps
	Input                                                  *ChatQuestionInputProps
	OnCancel, OnSubmit                                     func()
	OnKey                                                  func(ui.KeyEvent) bool
}

// chatQuestionPanel pins the prompt, editor and actions. Only the list yields space to a short window.
func chatQuestionPanel(p ChatQuestionProps, width, available float32, composer ChatInputProps) (w.Widget, float32) {
	theme := p.Theme.Controls
	theme.DensityScale = p.DensityScale
	s := theme.Scaled
	pad, gap := s(12), s(8)
	titleLines := 3
	if available < s(250) {
		pad, gap = s(6), s(4)
		titleLines = 1
	}
	inner := max(0, width-2*pad)
	buttonHeight := s(c.SettingsControlHeight)
	key := "chat-question-" + p.Key
	titleStyle := ui.TextStyle{Size: s(14), Weight: ui.FontWeightSemibold}
	titleLine := s(20)
	title := w.LayoutTextBlock(p.Window, p.Question, titleStyle, inner, titleLines, titleLine)
	titleHeight := max(titleLine, title.Size.Height)
	prompt := c.WoxTooltip(c.TooltipProps{Key: w.Key(key + "-prompt"), Message: p.Question, OnlyWhenTruncated: true, Theme: theme, Child: w.TextBlock{
		Value: p.Question, Width: inner, Height: titleHeight, LineHeight: titleLine, MaxLines: titleLines, Style: titleStyle, Layout: &title, Color: p.Theme.PreviewText,
	}})
	editorHeight := float32(0)
	if p.Input != nil {
		editorHeight = s(52)
		if available < s(180) {
			editorHeight = s(34)
		}
	}
	fixed := 2*pad + titleHeight + buttonHeight + gap
	if editorHeight > 0 {
		fixed += editorHeight + gap
	}
	if len(p.Options) > 0 {
		fixed += gap
	}
	// Keep some conversation context when possible, but never trade the last visible choice for it.
	maxList := max(0, available-fixed)
	children := []w.Widget{prompt}
	if len(p.Options) > 0 {
		listHeight := min(maxList, max(s(60), maxList-s(116)))
		list, height := chatQuestionOptions(p, theme, inner, listHeight)
		children = append(children, list)
		fixed += height
	}
	if input := p.Input; input != nil {
		children = append(children, c.WoxTextField(c.TextFieldProps{
			ID: "chat-question-input-" + p.Key, Label: p.AnswerHint, Hint: p.AnswerHint, Width: inner, Height: editorHeight,
			Radius: s(6), Padding: w.Insets{Left: s(10), Top: s(8), Right: s(10), Bottom: s(8)}, Background: p.Theme.QueryBackground,
			Style: ui.TextStyle{Size: s(13)}, LineHeight: s(18), Value: input.Editing.Text, Focused: input.Focused, MaxLines: 4,
			Window: p.Window, Theme: theme, OnChanged: input.OnChanged, OnKey: p.OnKey,
			OnFocusChange: func(focused bool) {
				if focused && input.OnFocus != nil {
					input.OnFocus()
				}
			},
		}))
	}
	var actions []w.Widget
	if composer.Sending && composer.OnStop != nil {
		actions = append(actions, c.WoxTooltip(c.TooltipProps{Key: w.Key(key + "-stop"), Message: composer.StopLabel, Theme: theme, PreferAbove: true, Child: c.WoxIconButton(c.IconButtonProps{
			ID: "chat-send-" + composer.Key, Label: composer.StopLabel, Icon: c.StopGlyph(s(16), p.Theme.ResultTitle),
			Width: buttonHeight, Height: buttonHeight, Radius: s(6), Background: chatIconHoverBackground(p.Theme), HoverBackground: theme.SelectionBackground, FocusRingColor: p.Theme.Cursor, OnTap: composer.OnStop,
		})}))
	}
	actions = append(actions, w.Expanded{Child: w.Container{}},
		c.WoxButton(c.ButtonProps{ID: "chat-question-cancel", Label: p.CancelLabel, Height: buttonHeight, FontSize: c.ButtonFontSize, Variant: c.ButtonSurface, OnTap: p.OnCancel, Theme: theme}),
		c.WoxButton(c.ButtonProps{ID: "chat-question-submit", Label: p.SubmitLabel, Height: buttonHeight, FontSize: c.ButtonFontSize, Variant: c.ButtonPrimary, Disabled: p.Input != nil && strings.TrimSpace(p.Input.Editing.Text) == "", OnTap: p.OnSubmit, Theme: theme}),
	)
	children = append(children, w.Flex{Axis: w.Horizontal, Gap: gap, CrossAxisAlignment: w.CrossAxisCenter, Children: actions})
	panel := w.Container{Width: width, Height: fixed, Radius: s(12), Color: p.Theme.ActionBackground, BorderColor: theme.Border, BorderWidth: 1, Padding: w.UniformInsets(pad),
		Child: w.Flex{Axis: w.Vertical, Gap: gap, Children: children}}
	return w.Semantics{AutomationID: key, Role: ui.AccessibilityRoleGroup, Label: p.Question, Child: panel}, fixed
}

// chatQuestionOptions follows keyboard selection while allowing independent wheel scrolling.
func chatQuestionOptions(p ChatQuestionProps, theme c.ControlTheme, width, limit float32) (w.Widget, float32) {
	s := theme.Scaled
	key := w.Key("chat-options-" + p.Key)
	gap, inset := s(4), s(10)
	scroll := c.ScrollViewProps{Key: key, Width: width, Theme: theme, ThumbColor: p.Theme.ResultSubtitle, ReserveScrollbarSpace: true, AutomationID: string(key), Label: p.Question}
	rowWidth := scroll.ContentViewportWidth()
	rows := make([]w.Widget, 0, len(p.Options))
	for _, option := range p.Options {
		fg, secondary := p.Theme.PreviewText, p.Theme.ResultSubtitle
		var check w.Widget = w.Container{Width: s(16), Height: s(16)}
		if option.Selected {
			fg, secondary = p.Theme.SelectedTitle, p.Theme.SelectedSubtitle
			check = c.CheckGlyph(s(16), fg)
		}
		label := option.Title
		textWidth := max(0, rowWidth-2*inset-s(24))
		var badge w.Widget
		if option.Recommended {
			label += " · " + p.RecommendedLabel
			badge = c.WoxTag(p.RecommendedLabel, fg, theme)
			textWidth = max(0, textWidth-w.MeasureStateless(p.Window, badge, textWidth).Width-s(8))
		}
		line := s(18)
		titleStyle := ui.TextStyle{Size: s(13), Weight: ui.FontWeightMedium}
		title := w.LayoutTextBlock(p.Window, option.Title, titleStyle, textWidth, 0, line)
		textHeight := max(line, title.Size.Height)
		texts := []w.Widget{w.TextBlock{Value: option.Title, Width: textWidth, Height: textHeight, Style: titleStyle, LineHeight: line, Layout: &title, Color: fg}}
		if option.Subtitle != "" {
			label += " — " + option.Subtitle
			style := ui.TextStyle{Size: s(12)}
			detail := w.LayoutTextBlock(p.Window, option.Subtitle, style, textWidth, 0, s(16))
			textHeight += detail.Size.Height
			texts = append(texts, w.TextBlock{Value: option.Subtitle, Width: textWidth, Height: detail.Size.Height, Style: style, LineHeight: s(16), Layout: &detail, Color: secondary})
		}
		height := max(s(34), textHeight+2*s(6))
		content := []w.Widget{check, w.Expanded{Child: w.Flex{Axis: w.Vertical, MainAxisAlignment: w.MainAxisCenter, Children: texts}}}
		if badge != nil {
			content = append(content, badge)
		}
		if len(rows) > 0 {
			scroll.ContentHeight += gap
		}
		if option.Selected {
			scroll.KeepVisible = &w.ScrollRange{Start: scroll.ContentHeight, End: scroll.ContentHeight + min(limit, height)}
		}
		scroll.ContentHeight += height
		rows = append(rows, c.WoxListItem(c.ListItemProps{
			ID: option.ID, Label: label, Height: height, Selected: option.Selected, SkipFocus: true, Theme: theme, OnTap: option.OnSelect,
			Padding: w.Insets{Left: inset, Right: inset}, Child: w.Flex{Axis: w.Horizontal, Gap: s(8), CrossAxisAlignment: w.CrossAxisCenter, Children: content},
		}))
	}
	scroll.ReserveScrollbarSpace = scroll.ContentHeight > limit
	scroll.AlwaysShowScrollbar = scroll.ReserveScrollbarSpace
	scroll.EdgeFade = s(8)
	scroll.Height = min(limit, scroll.ContentHeight)
	scroll.Content = w.Flex{Axis: w.Vertical, Gap: gap, Children: rows}
	return w.Focusable{Key: key + "-focus", Autofocus: p.Input == nil, OnKey: p.OnKey, Child: c.WoxScrollView(scroll)}, scroll.Height
}
