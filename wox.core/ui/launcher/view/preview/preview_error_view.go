package preview

import (
	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// PreviewError builds a localized failure without a retry action.
func PreviewError(message string, width, height float32, theme woxcomponent.Theme) woxwidget.Widget {
	return PreviewFailure(PreviewFailureProps{Message: message, Width: width, Height: height, Theme: theme})
}

// PreviewFailureProps carries a recovery action only for requests that can be repeated.
type PreviewFailureProps struct {
	Width, Height       float32
	Message, RetryLabel string
	OnRetry             func()
	Theme               woxcomponent.Theme
}

// PreviewFailure removes the decorative glyph before letting long messages and their action scroll.
func PreviewFailure(p PreviewFailureProps) woxwidget.Widget {
	return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
		s := p.Theme.Controls.Scaled
		gap, size := s(12), s(36)
		width := max(1, p.Width-s(32))
		label := woxwidget.TextBlock{Value: p.Message, Width: width, Style: woxui.TextStyle{Size: s(13)}, LineHeight: s(20), Centered: true, Color: p.Theme.PreviewText}
		message := woxwidget.Semantics{
			AutomationID: "preview.error", Role: woxui.AccessibilityRoleText, Label: p.Message, ReadOnly: true,
			LiveRegion: woxui.AccessibilityLiveRegionPolite, Child: label,
		}
		extent := woxwidget.MeasureStateless(measurer, label, width).Height
		var icon, retry woxwidget.Widget
		if p.OnRetry != nil && p.RetryLabel != "" {
			retry = woxcomponent.WoxButton(woxcomponent.ButtonProps{
				ID: "preview.retry", Label: p.RetryLabel, OnTap: p.OnRetry, Theme: p.Theme.Controls,
				Variant: woxcomponent.ButtonMuted, Height: s(32), Radius: s(8), FontSize: woxcomponent.ButtonFontSize,
			})
			extent += gap + s(32)
		}
		if extent+size+gap <= p.Height && width >= size {
			icon = woxcomponent.IconGlyph(icons.ControlWarning, size, p.Theme.PreviewPropertyTitle)
		}
		var content woxwidget.Widget = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{icon, message, retry}}
		if extent > p.Height {
			content = woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
				Key: woxwidget.Key("preview-error-" + p.Message), Width: width, Height: p.Height, ContentHeight: extent,
				Content: content, Theme: p.Theme.Controls, ThumbColor: p.Theme.PreviewText,
			})
		}
		return woxwidget.Align{Width: p.Width, Height: p.Height, Horizontal: 0.5, Vertical: 0.5, Child: content}
	}}
}
