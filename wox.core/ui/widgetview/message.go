package widgetview

import (
	"strconv"
	"strings"
	"time"
	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
)

// Homepage widget cards have large hover surfaces; require a longer dwell so
// passing the pointer across cards does not immediately pop up tooltips.
const widgetHoverTooltipDelay = 800 * time.Millisecond

// widgetMessage aligns the card icon in the top-left header slot via p.heading
// so empty and status cards share the same header geometry as populated cards.
// Empty-state copy and optional artwork are centered within the card body.
func widgetMessage(p WidgetCardProps, title, subtitle, emptyIcon string, emptyIconTint widgetmodel.Color, w, h float32, empty bool) widget.Widget {
	t := p.Theme
	heading, detail := t.Text, t.TextSecondary
	titleSize, subSize := t.Scaled(component.WidgetMessageTitleFontSize), t.Scaled(component.ResultSubtitleFontSize)
	if empty && subtitle != "" {
		heading, detail = detail, heading
		titleSize, subSize = subSize, titleSize
	}
	icon := p.Declaration.Icon
	if p.Declaration.Template == widgetmodel.List && p.Declaration.TitleIcon != "" {
		icon = p.Declaration.TitleIcon
	}
	hasIcon := p.Image != nil && icon != ""
	gap := t.Scaled(widgetCardContentGap)
	bodyHeight := max(1, h-t.Scaled(widgetCardHeaderHeight)-gap)
	contentHeight := h
	if hasIcon {
		contentHeight = bodyHeight
	}
	var emptyArtwork widget.Widget
	emptyGap := t.Scaled(2)
	if empty && emptyIcon != "" && p.Image != nil {
		artworkSize := t.Scaled(22)
		emptyGap = t.Scaled(4)
		if contentHeight < t.Scaled(46) {
			artworkSize = t.Scaled(16)
			emptyGap = t.Scaled(2)
		}
		if img := p.itemImage(emptyIcon, emptyIconTint, artworkSize); img != nil {
			emptyArtwork = widget.Image{Source: img, Width: artworkSize, Height: artworkSize, Fit: widget.ImageFitContain}
		}
	}
	if hasIcon && empty && subtitle != "" {
		var bodyChild widget.Widget
		if emptyArtwork != nil {
			maxLines := 2
			if bodyHeight < t.Scaled(46) {
				maxLines = 1
			}
			label := widget.TextBlock{Value: subtitle, Width: w, MaxLines: maxLines, Centered: true, Style: ui.TextStyle{Size: t.Scaled(component.ResultSubtitleFontSize)}, Color: t.TextSecondary}
			bodyChild = widget.Flex{Axis: widget.Vertical, Gap: emptyGap, CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{emptyArtwork, label}}
		} else {
			bodyChild = widget.TextBlock{Value: subtitle, Width: w, MaxLines: 2, Centered: true, Style: ui.TextStyle{Size: subSize}, Color: detail}
		}
		body := widget.Align{Width: w, Height: bodyHeight, Horizontal: .5, Vertical: .5, Child: bodyChild}
		return widget.Flex{Axis: widget.Vertical, Gap: gap, Children: []widget.Widget{p.heading(title, w, icon, nil), body}}
	}
	var lines []widget.Widget
	if emptyArtwork != nil {
		lines = append(lines, emptyArtwork)
		heading, titleSize = t.TextSecondary, t.Scaled(component.ResultSubtitleFontSize)
	}
	lines = append(lines, widget.TextBlock{Value: title, Width: w, MaxLines: 1, Centered: empty, Style: ui.TextStyle{Size: titleSize}, Color: heading})
	if subtitle != "" {
		lines = append(lines, widget.TextBlock{Value: subtitle, Width: w, MaxLines: 2, Centered: empty, Style: ui.TextStyle{Size: subSize}, Color: detail})
	}
	crossAxis := widget.CrossAxisStart
	if empty {
		crossAxis = widget.CrossAxisCenter
	}
	content := widget.Flex{Axis: widget.Vertical, Gap: emptyGap, CrossAxisAlignment: crossAxis, Children: lines}
	if hasIcon {
		body := widget.Align{Width: w, Height: bodyHeight, Vertical: .5, Child: content}
		return widget.Flex{Axis: widget.Vertical, Gap: gap, Children: []widget.Widget{p.heading("", w, icon, nil), body}}
	}
	return widget.Align{Width: w, Height: h, Vertical: .5, Child: content}
}

// widgetHint scopes each trigger to its card and keeps previews noninteractive.
func widgetHint(p WidgetCardProps, key string, hint component.TooltipProps) widget.Widget {
	if p.Preview || hint.Message == "" {
		return hint.Child
	}
	hint.Key = widget.Key("widget-" + p.Instance.Id + "-" + key)
	hint.Theme = p.Theme
	if hint.Delay <= 0 {
		hint.Delay = widgetHoverTooltipDelay
	}
	// Tooltips are hover-only across all templates; defer clicks and context menus to the enclosing item or card.
	hint.DeferPressToParent = true
	// The popup keeps its own surface even when the card or item uses selection colors.
	if hint.Theme.ControlText.A != 0 {
		hint.Theme.Text = hint.Theme.ControlText
	}
	return component.WoxTooltip(hint)
}

// widgetAccessories constrains trailing artwork and text so the item label retains space.
func widgetAccessories(p WidgetCardProps, spans []widgetmodel.TextSpan, key string, width float32, selected bool) (widget.Widget, string) {
	var children []widget.Widget
	var labels []string
	t := p.Theme
	for i, span := range spans {
		var parts []widget.Widget
		if span.Icon != "" && p.Image != nil {
			size := t.Scaled(12)
			parts = append(parts, widget.Image{PaintRole: "Icon", Source: p.itemImage(span.Icon, span.IconTint, size), Width: size, Height: size, Fit: widget.ImageFitContain})
		}
		color := t.TextSecondary
		if !selected {
			switch span.Tone {
			case widgetmodel.Positive:
				color = t.Success
			case widgetmodel.Negative:
				color = t.Error
			}
			color = woxview.ColorValue(span.Color.ForAppearance(t.Dark)).Resolve(t, color)
		}
		color = p.changeColor(span.Tone, color)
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
