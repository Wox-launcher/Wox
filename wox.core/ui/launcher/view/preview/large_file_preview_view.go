package preview

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// LargeFileIconSize is the normal-density logical size of the system artwork.
const LargeFileIconSize = 88

type LargeFilePreviewProperty struct {
	ID      string
	Label   string
	Value   string
	Tooltip string
}

// LargeFilePreviewProps describes a deferred or unavailable local document.
type LargeFilePreviewProps struct {
	Width, Height float32
	Theme         woxcomponent.Theme
	Icon          *woxui.Image
	Path          string
	Title         string
	Summary       string
	Modified      PreviewTag
	Message       string
	Properties    []LargeFilePreviewProperty
	Action        string
	Hotkey        string
	OnLoad        func()
	PreviewAction string
	PreviewHotkey string
	OnPreview     func()
	OnHover       func(bool, string, woxui.Rect)
}

// LargeFilePreviewView keeps the file identity and action together, shrinking
// the artwork first and allowing the details to scroll in a short window.
func LargeFilePreviewView(props LargeFilePreviewProps) woxwidget.Widget {
	return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
		return props.content(measurer)
	}}
}

// content reserves the actual height of the status and action before sizing the artwork.
func (props LargeFilePreviewProps) content(measurer woxwidget.TextMeasurer) woxwidget.Widget {
	scale := props.Theme.Controls.Scaled
	width := max(float32(1), props.Width-scale(32))
	titleStyle := woxui.TextStyle{Size: scale(woxcomponent.FilePreviewTitleFontSize), Weight: woxui.FontWeightSemibold}
	smallStyle := woxui.TextStyle{Size: scale(woxcomponent.ResultSubtitleFontSize)}
	titleHeight, line, textGap := scale(22), scale(18), scale(4)
	var summary woxwidget.Widget = woxwidget.TextBlock{Value: props.Summary, Width: width, Centered: true, MaxLines: 1, LineHeight: line, Style: smallStyle, Color: props.Theme.PreviewPropertyTitle}
	if props.Modified.Label != "" {
		prefix := props.Summary + " · "
		left, _ := measurer.MeasureText(prefix, smallStyle)
		right, _ := measurer.MeasureText(props.Modified.Label, smallStyle)
		ageWidth := min(right.Size.Width, width/2)
		summary = woxwidget.Flex{Axis: woxwidget.Horizontal, MainAxisAlignment: woxwidget.MainAxisCenter, Children: []woxwidget.Widget{
			props.detailText("file-preview-summary", prefix, "", smallStyle, props.Theme.PreviewPropertyTitle, min(left.Size.Width, width-ageWidth), line, false),
			props.detailText("file-preview-age", props.Modified.Label, props.Modified.Tooltip, smallStyle, props.Theme.PreviewPropertyTitle, ageWidth, line, false),
		}}
	}
	identity := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: textGap, Children: []woxwidget.Widget{
		props.detailText("file-preview-name", props.Title, props.Path, titleStyle, props.Theme.PreviewText, width, titleHeight, true),
		summary,
	}}
	padding := scale(8)
	required := 2*padding + titleHeight + textGap + line
	gaps := float32(0)
	var message, action woxwidget.Widget
	if props.Message != "" {
		status := woxwidget.TextBlock{Value: props.Message, Width: width, Centered: true, Style: smallStyle, LineHeight: line, Color: props.Theme.PreviewPropertyTitle}
		required += woxwidget.MeasureStateless(measurer, status, width).Height
		message = woxwidget.Keyed{Key: "file-preview-message", Child: status}
		gaps++
	}
	if props.Action != "" {
		button := props.actionButton(measurer, width)
		action = woxcomponent.WoxButton(button)
		if props.OnPreview != nil {
			preview := props
			preview.Action, preview.Hotkey, preview.OnLoad = props.PreviewAction, props.PreviewHotkey, props.OnPreview
			open := preview.actionButton(measurer, width)
			open.ID, open.Variant = "file-preview-window", woxcomponent.ButtonPrimary
			first := woxcomponent.WoxButton(open)
			// Preserve both translated actions and the shortcut in narrow preview panes.
			axis := woxwidget.Horizontal
			if woxwidget.MeasureStateless(measurer, first, width).Width+woxwidget.MeasureStateless(measurer, action, width).Width+scale(8) > width {
				axis = woxwidget.Vertical
			}
			action = woxwidget.Flex{Axis: axis, Gap: scale(8), MainAxisAlignment: woxwidget.MainAxisCenter, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{first, action}}
		}
		required += woxwidget.MeasureStateless(measurer, action, width).Height
		gaps++
	}
	iconSize, gap := min(scale(LargeFileIconSize), width), scale(16)
	if props.Height < scale(300) || required+iconSize+(gaps+1)*gap > props.Height {
		gap = scale(8)
		iconSize = min(width, scale(52), props.Height-required-(gaps+1)*gap)
	}
	var icon woxwidget.Widget
	if iconSize >= scale(32) {
		icon = woxwidget.Keyed{Key: "file-preview-icon", Child: woxwidget.Image{Source: props.Icon, Width: iconSize, Height: iconSize, Fit: woxwidget.ImageFitContain}}
	} else if required+gaps*gap > props.Height {
		gap = scale(4)
	}
	children := []woxwidget.Widget{icon, identity}
	// Native errors can span many lines. Keep the recovery action above them
	// when even the text-only layout would push it below the viewport.
	if required+gaps*gap > props.Height {
		children = append(children, action, message)
	} else {
		children = append(children, message, action)
	}
	if len(props.Properties) > 0 {
		children = append(children, woxwidget.Container{
			Padding: woxwidget.Insets{Top: scale(8)}, Child: props.details(min(width, scale(324)), smallStyle),
		})
	}
	content := woxwidget.Flex{Axis: woxwidget.Vertical, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children}
	// Center short details as a group while keeping wrapped metadata scrollable.
	body := woxwidget.Container{Padding: woxwidget.Insets{Top: padding, Bottom: padding}, Child: content}
	extent := woxwidget.MeasureStateless(measurer, body, width).Height
	return woxwidget.Align{Width: props.Width, Height: props.Height, Horizontal: 0.5, Vertical: 0.5,
		Child: woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: woxwidget.Key("file-details-" + props.Path), Width: width, Height: min(props.Height, extent),
			ContentHeight: extent, Content: body, Theme: props.Theme.Controls, ThumbColor: props.Theme.PreviewText,
		}),
	}
}

// actionButton gives long translations the hint's space, then reduces the
// horizontal insets before allowing the label to wrap.
func (p LargeFilePreviewProps) actionButton(measurer woxwidget.TextMeasurer, width float32) woxcomponent.ButtonProps {
	scale := p.Theme.Controls.Scaled
	button := woxcomponent.ButtonProps{
		ID: "file-preview-load", Label: p.Action, Hotkey: p.Hotkey, Theme: p.Theme.Controls, OnTap: p.OnLoad,
		Variant: woxcomponent.ButtonMuted, Height: scale(36), Radius: scale(8), FontSize: woxcomponent.ButtonFontSize,
	}
	padding := scale(20)
	style := woxui.TextStyle{Size: scale(button.FontSize), Weight: woxui.FontWeightRegular}
	if metrics, err := measurer.MeasureText(p.Action, style); err == nil && metrics.Size.Width+2*padding > width {
		padding = scale(8)
		if metrics.Size.Width+2*padding > width {
			button.LabelLines = 2
			button.Height += scale(18)
		}
	}
	button.Padding = woxwidget.Insets{Left: padding, Right: padding}
	return button
}

// details switches to stacked rows when a translated label would leave little room for the value.
func (p LargeFilePreviewProps) details(width float32, style woxui.TextStyle) woxwidget.Widget {
	scale := p.Theme.Controls.Scaled
	return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
		labelWidth, gap, line := scale(88), scale(16), scale(18)
		if measurer != nil {
			for _, prop := range p.Properties {
				if metrics, err := measurer.MeasureText(prop.Label, style); err == nil {
					labelWidth = max(labelWidth, metrics.Size.Width)
				}
			}
		}
		stacked := width-labelWidth-gap < scale(132)
		rows := []woxwidget.Widget{
			woxwidget.Container{Width: width, Height: 1, Color: p.Theme.PreviewSplit},
			woxwidget.Container{Height: scale(4)},
		}
		for _, prop := range p.Properties {
			label := woxwidget.TextBlock{Value: prop.Label, Style: style, LineHeight: line, Color: p.Theme.PreviewPropertyTitle, MaxLines: 1, ShrinkWrap: true}
			id := "file-preview-" + prop.ID
			if stacked {
				rows = append(rows, woxwidget.Flex{Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
					label, p.detailText(id, prop.Value, prop.Tooltip, style, p.Theme.PreviewPropertyContent, width, line, true),
				}})
				continue
			}
			rows = append(rows, woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, Children: []woxwidget.Widget{
				woxwidget.Align{Width: labelWidth, Height: line, Horizontal: 1, Child: label},
				p.detailText(id, prop.Value, prop.Tooltip, style, p.Theme.PreviewPropertyContent, width-labelWidth-gap, line, false),
			}})
		}
		return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: scale(8), Children: rows}
	}}
}

// detailText preserves the file extension and trailing path segments. The
// original path stays available to pointer users and accessibility clients.
func (p LargeFilePreviewProps) detailText(id, value, tooltip string, style woxui.TextStyle, color woxui.Color, width, line float32, centered bool) woxwidget.Widget {
	if tooltip == "" {
		tooltip = value
	}
	return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
		display, truncated := woxwidget.EllipsizeMiddle(measurer, value, style, width)
		var child woxwidget.Widget = woxwidget.TextBlock{Value: display, Width: width, LineHeight: line, Style: style, Color: color, Centered: centered, MaxLines: 1}
		if p.OnHover != nil && (truncated || tooltip != value) {
			child = woxwidget.Gesture{ID: id, OnHoverAt: func(inside bool, bounds woxui.Rect) { p.OnHover(inside, tooltip, bounds) }, Child: child}
		}
		return woxwidget.Semantics{Key: woxwidget.Key(id), AutomationID: id, Role: woxui.AccessibilityRoleText, Label: value, Description: tooltip, Child: child}
	}}
}
