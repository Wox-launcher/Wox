package view

import (
	"strconv"
	"strings"
	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
)

// widgetMessage centers the text independently of the manifest icon anchored in the corner.
func widgetMessage(p WidgetCardProps, title, subtitle string, w, h float32, empty bool) widget.Widget {
	t := p.Theme
	size := t.Scaled(16)
	textWidth := w
	var corners []widget.StackChild
	if p.Image != nil && p.Declaration.Icon != "" {
		textWidth = max(1, w-size-t.Scaled(4))
		corners = append(corners, widget.StackChild{AnchorRight: true, Child: widget.Image{Source: p.Image(p.Declaration.Icon, size), Width: size, Height: size, Fit: widget.ImageFitContain}})
	}
	heading, detail := t.Text, t.TextSecondary
	titleSize, subSize := t.Scaled(component.ResultTitleFontSize), t.Scaled(component.ResultSubtitleFontSize)
	if empty && subtitle != "" {
		heading, detail = detail, heading
		titleSize, subSize = subSize, titleSize
	}
	lines := []widget.Widget{cardText(title, textWidth, titleSize, heading)}
	if subtitle != "" {
		lines = append(lines, widget.TextBlock{Value: subtitle, Width: textWidth, MaxLines: 2, Style: ui.TextStyle{Size: subSize}, Color: detail})
	}
	corners = append(corners, widget.StackChild{Child: widget.Align{Width: textWidth, Height: h, Vertical: .5, Child: widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(2), Children: lines}}})
	return widget.Stack{Width: w, Height: h, Children: corners}
}

// widgetHint scopes each trigger to its card and keeps previews noninteractive.
func widgetHint(p WidgetCardProps, key string, hint component.TooltipProps) widget.Widget {
	if p.Preview || hint.Message == "" {
		return hint.Child
	}
	hint.Key = widget.Key("widget-" + p.Instance.Id + "-" + key)
	hint.Theme = p.Theme
	if p.Declaration.Template == widgetmodel.List {
		hint.DeferPressToParent = true
		// The popup keeps its own surface even when the card uses selection colors.
		if hint.Theme.ControlText.A != 0 {
			hint.Theme.Text = hint.Theme.ControlText
		}
	}
	return component.WoxTooltip(hint)
}

// widgetAccessories constrains trailing artwork and text so the item label retains space.
func widgetAccessories(p WidgetCardProps, spans []widgetmodel.TextSpan, key string, width float32) (widget.Widget, string) {
	var children []widget.Widget
	var labels []string
	t := p.Theme
	for i, span := range spans {
		var parts []widget.Widget
		if span.Icon != "" && p.Image != nil {
			size := t.Scaled(12)
			parts = append(parts, widget.Image{Source: p.itemImage(span.Icon, span.IconTint, size), Width: size, Height: size, Fit: widget.ImageFitContain})
		}
		color := t.TextSecondary
		if !p.Selected {
			switch span.Tone {
			case widgetmodel.Positive:
				color = t.Success
			case widgetmodel.Negative:
				color = t.Error
			}
			color = woxview.ColorValue(span.Color.ForAppearance(t.Dark)).Resolve(t, color)
		}
		if span.Text != "" {
			labels = append(labels, span.Text)
			parts = append(parts, widget.TextBlock{Value: span.Text, MaxLines: 1, ShrinkWrap: true, HardEllipsis: true, Style: ui.TextStyle{Size: t.Scaled(component.ResultSubtitleFontSize)}, Color: color})
		}
		if len(parts) > 0 {
			accessory := widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(2), CrossAxisAlignment: widget.CrossAxisCenter, Children: parts}
			children = append(children, widgetHint(p, key+"-"+strconv.Itoa(i), component.TooltipProps{Message: span.Tooltip, Child: accessory}))
		}
	}
	if len(children) == 0 {
		return nil, ""
	}
	return widget.Constrained{MaxWidth: width * 2 / 3, Child: widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(4), Children: children}}, strings.Join(labels, " ")
}

// itemImage tints only explicitly colored artwork; ordinary images keep the theme-aware image path.
func (p WidgetCardProps) itemImage(src string, tint widgetmodel.Color, size float32) *ui.Image {
	if tint != (widgetmodel.Color{}) && p.TintedImage != nil {
		return p.TintedImage(src, size, woxview.ColorValue(tint.ForAppearance(p.Theme.Dark)).Resolve(p.Theme, p.Theme.Text))
	}
	return p.Image(src, size)
}
