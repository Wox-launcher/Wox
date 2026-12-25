package textoverlay

import (
	"math"
	"strings"

	"wox/setting"
	"wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/util/overlay"
)

// The title and message share a scroll viewport. Both controls and the source
// icon stay outside it, even when a plugin supplies a very long title.
type toastLayout struct {
	padding                   widget.Insets
	bodyInset                 float32
	scale                     float32
	iconSize, controlSize     float32
	titleStyle, messageStyle  woxui.TextStyle
	title                     widget.TextBlockLayout
	messageLines              int
	lineHeight, messageHeight float32
	columnWidth, textHeight   float32
	actionWidth, actionHeight float32
	actionPadding             float32
	actionBelow               bool
	actionLines               int
}

// measureToast keeps short messages in one row and gives wrapped text the full column.
func (instance *runtimeTextOverlay) measureToast(window *woxui.Window, workArea woxui.Rect) runtimeTextLayout {
	opts := instance.options
	toast := opts.Toast
	t := &toastLayout{scale: setting.CurrentUiDensityScale()}
	scale := component.ControlTheme{DensityScale: t.scale}.Scaled
	t.padding = widget.Insets{Left: scale(16), Right: scale(8), Top: scale(8), Bottom: scale(8)}
	t.controlSize = scale(component.SettingsCompactControlHeight)
	t.messageStyle = woxui.TextStyle{Size: scale(component.SettingsLabelFontSize)}
	t.titleStyle = woxui.TextStyle{Size: t.messageStyle.Size, Weight: woxui.FontWeightSemibold}
	if toast.Title != "" {
		t.messageStyle.Size = scale(component.SettingsSecondaryFontSize)
	}
	maxWidth, maxHeight := workArea.Width, workArea.Height
	if opts.Window.MaxWidth > 0 {
		maxWidth = min(maxWidth, float32(opts.Window.MaxWidth))
	}
	if opts.Window.MaxHeight > 0 {
		maxHeight = min(maxHeight, float32(opts.Window.MaxHeight))
	}
	reserved := t.padding.Left + t.padding.Right + t.controlSize + scale(8)
	if instance.icon != nil || toast.VectorIcon != nil {
		t.iconSize = scale(20)
		reserved += t.iconSize + scale(12)
	}
	// Measure paragraphs separately so explicit newlines don't widen the window.
	naturalWidth := func(text string, style woxui.TextStyle) float32 {
		var width float32
		for line := range strings.SplitSeq(text, "\n") {
			m, _ := window.MeasureText(line, style)
			width = max(width, m.Size.Width)
			if width >= maxWidth {
				break
			}
		}
		return float32(math.Ceil(float64(width)))
	}
	bodyWidth := max(naturalWidth(opts.Message, t.messageStyle), naturalWidth(toast.Title, t.titleStyle))
	maxColumn := max(1, maxWidth-reserved)
	t.columnWidth = min(maxColumn, max(scale(16), bodyWidth))
	var inlineAction, footer float32
	if toast.ActionLabel != "" {
		labelStyle := woxui.TextStyle{Size: scale(component.SettingsSecondaryFontSize)}
		t.actionPadding = scale(10)
		insets := 2 * t.actionPadding
		t.actionWidth = min(maxColumn, naturalWidth(toast.ActionLabel, labelStyle)+insets)
		t.actionHeight = scale(24)
		inlineAction = scale(12) + t.actionWidth
		t.actionBelow = t.columnWidth+inlineAction > maxColumn || strings.ContainsAny(opts.Message, "\r\n") || strings.ContainsAny(toast.Title, "\r\n")
		if t.actionBelow {
			inlineAction = 0
			t.columnWidth = max(t.columnWidth, t.actionWidth)
			label := widget.LayoutTextBlock(window, toast.ActionLabel, labelStyle, max(1, t.actionWidth-insets), 2, scale(18))
			t.actionLines = len(label.Lines)
			if t.actionLines > 1 {
				t.actionHeight = label.Size.Height + scale(8)
			}
			footer = scale(8) + max(t.controlSize, t.actionHeight)
		}
	}
	metrics, _ := window.MeasureText("Mg", t.messageStyle)
	t.lineHeight = max(scale(18), metrics.Size.Height)
	measureText := func(width float32) {
		t.messageLines = component.TextFieldVisualLineCount(opts.Message, window, t.messageStyle, width, nil)
		// Keep the selectable field's line boxes centered between equal insets.
		t.messageHeight = float32(t.messageLines)*t.lineHeight + 2
		t.textHeight = t.messageHeight
		if toast.Title != "" {
			t.title = widget.LayoutTextBlock(window, toast.Title, t.titleStyle, width, 0, scale(20))
			t.textHeight += t.title.Size.Height + scale(4)
		}
	}
	textWidth := t.columnWidth
	measureText(textWidth)
	if t.actionBelow || t.messageLines > 1 || len(t.title.Lines) > 1 {
		// Give multi-line content a larger inset while keeping Close in the corner.
		t.bodyInset = scale(4)
		t.padding.Bottom = scale(12)
	}
	available := max(1, maxHeight-t.padding.Top-t.padding.Bottom-t.bodyInset-footer)
	scrollable := t.textHeight > available
	if scrollable {
		// Grow into unused width first. Otherwise adding the scrollbar can
		// force every previously exact-fit line to wrap a second time.
		scroll := component.ScrollViewProps{Width: maxColumn - inlineAction, ReserveScrollbarSpace: true, Theme: component.ControlTheme{DensityScale: t.scale}}
		gutter := scroll.Width - scroll.ContentViewportWidth()
		t.columnWidth = min(scroll.Width, textWidth+gutter)
		if t.columnWidth-gutter < textWidth {
			textWidth = max(1, t.columnWidth-gutter)
			measureText(textWidth)
		}
	}
	viewport := min(t.textHeight, available)
	height := t.padding.Top + t.padding.Bottom + max(t.controlSize, t.bodyInset+viewport+footer)
	return runtimeTextLayout{
		windowSize: woxui.Size{Width: min(maxWidth, reserved+t.columnWidth+inlineAction), Height: min(maxHeight, height)},
		textWidth:  textWidth, viewportHeight: viewport, scrollable: scrollable, toast: t,
	}
}

// buildToast uses the measured density for the whole frame, including both hit targets.
func (instance *runtimeTextOverlay) buildToast(chrome overlay.ThemeChrome) widget.Widget {
	layout := instance.layout
	t := layout.toast
	toast := instance.options.Toast
	theme := component.ControlTheme{DensityScale: t.scale, InputBackground: textOverlayHoverFill(chrome), ControlText: chrome.Foreground, Text: chrome.Foreground, Focus: chrome.Foreground}
	scale := theme.Scaled
	color := chrome.Foreground
	// On light material, reducing the foreground alpha a second time makes
	// detail text hard to read. Size and weight already separate the two roles.
	if toast.Title != "" && !chrome.Light {
		color.A = uint8(uint16(color.A) * 3 / 4)
	}
	field := instance.messageField(t.messageStyle, color, chrome, layout.textWidth, t.messageHeight, t.lineHeight, t.messageLines)
	field.Padding = widget.Insets{Top: 1, Bottom: 1}
	// Selectable fields support wrapping, so they do not get the single-line
	// default that centers glyphs within the same line box as the action label.
	field.TextAlignmentY = 0.5
	text := component.WoxTextField(field)
	if toast.Title != "" {
		title := widget.TextBlock{Value: toast.Title, Style: t.titleStyle, Color: chrome.Foreground, Width: layout.textWidth, LineHeight: t.title.LineHeight, Layout: &t.title}
		text = widget.Flex{Axis: widget.Vertical, Gap: scale(4), Children: []widget.Widget{title, text}}
	}
	if layout.scrollable {
		text = component.WoxScrollView(component.ScrollViewProps{
			Key: "text-overlay-scroll", Content: text, Width: t.columnWidth, Height: layout.viewportHeight,
			ContentHeight: t.textHeight, Controller: instance.scroll, Theme: theme, EdgeFade: scale(12),
			ThumbColor: textOverlayMutedColor(chrome), AlwaysShowScrollbar: true, ReserveScrollbarSpace: true,
		})
	}
	if t.actionWidth > 0 {
		actionTheme := theme
		actionTheme.InputBackground.A = 12
		action := component.WoxButton(component.ButtonProps{
			ID: "toast-action", Label: toast.ActionLabel, OnTap: toast.OnAction, Theme: actionTheme,
			Width: t.actionWidth, Height: t.actionHeight, MinHitHeight: t.controlSize, Radius: scale(5), FontSize: component.SettingsSecondaryFontSize,
			LabelLines: t.actionLines, Padding: widget.Insets{Left: t.actionPadding, Right: t.actionPadding},
		})
		if t.actionBelow {
			// Align to the whole column so the scrollbar gutter stays inside its edge.
			text = widget.Flex{Axis: widget.Vertical, Gap: scale(8), CrossAxisAlignment: widget.CrossAxisEnd, Children: []widget.Widget{text, action}}
		} else {
			text = widget.Flex{Axis: widget.Horizontal, Gap: scale(12), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{text, action}}
		}
	}
	align := widget.CrossAxisCenter
	if t.bodyInset > 0 {
		align = widget.CrossAxisStart
	}
	source := instance.icon
	if toast.VectorIcon != nil {
		source = toast.VectorIcon.ForTheme(!chrome.Light)
	}
	if source != nil {
		icon := widget.Image{Source: source, Width: t.iconSize, Height: t.iconSize, Fit: widget.ImageFitContain}
		text = widget.Flex{Axis: widget.Horizontal, Gap: scale(12), CrossAxisAlignment: align, Children: []widget.Widget{icon, text}}
	}
	if t.bodyInset > 0 {
		text = widget.Container{Padding: widget.Insets{Top: t.bodyInset}, Child: text}
	}
	closeButton := component.WoxIconButton(component.IconButtonProps{
		ID: "text-overlay-close", Label: toast.CloseLabel, Icon: component.CloseGlyph(scale(14), chrome.Foreground),
		Width: t.controlSize, Height: t.controlSize, Radius: scale(6), FocusRingColor: theme.Focus,
		HoverBackground: theme.InputBackground, OnTap: func() { overlay.RequestClose(instance.id) },
	})
	return widget.Flex{Axis: widget.Horizontal, Gap: scale(8), CrossAxisAlignment: align, Children: []widget.Widget{text, closeButton}}
}
