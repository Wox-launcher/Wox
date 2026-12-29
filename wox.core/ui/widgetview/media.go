package widgetview

import (
	"wox/common/icons"
	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// widgetMedia shares the artist line with transport controls on narrow cards.
func widgetMedia(p WidgetCardProps, label string, width, height float32) widget.Widget {
	t := p.Theme
	m := p.Instance.Snapshot.Media
	var corner *widget.Image
	if m.AppIcon != "" && p.Image != nil {
		n := t.Scaled(14)
		corner = &widget.Image{PaintRole: "Icon", Source: p.Image(m.AppIcon, n), Width: n, Height: n, Fit: widget.ImageFitContain}
	}
	fullWidth := width
	if corner != nil {
		width = max(1, width-corner.Width-t.Scaled(4))
	}
	wide := width >= t.Scaled(280)
	inlineControls := width >= t.Scaled(200)
	coverSize, titleSize, buttonSize := t.Scaled(40), t.Scaled(16), t.Scaled(28)
	gap := t.Scaled(4)
	if !wide {
		coverSize, titleSize, buttonSize = t.Scaled(28), t.Scaled(14), t.Scaled(22)
		gap = t.Scaled(2)
	}
	if p.isDesktop() && height >= t.Scaled(150) {
		coverSize = t.Scaled(56)
		titleSize = t.Scaled(17)
		buttonSize = t.Scaled(32)
		gap = t.Scaled(10)
	}
	var artwork widget.Widget
	if m.Cover != "" && p.Image != nil {
		if img := p.Image(m.Cover, coverSize); img != nil {
			radius := t.Scaled(6)
			if p.CoverRadius != nil {
				radius = *p.CoverRadius
			}
			artwork = widget.Image{Source: img, Width: coverSize, Height: coverSize, Radius: radius, Fit: widget.ImageFitCover}
		}
	}
	if artwork == nil {
		var glyph widget.Widget = component.IconGlyph(icons.ControlMusicNote, coverSize/2, t.TextSecondary)
		if p.Declaration.Icon != "" && p.Image != nil {
			glyph = widget.Image{PaintRole: "Icon", Source: p.Image(p.Declaration.Icon, coverSize/2), Width: coverSize / 2, Height: coverSize / 2, Fit: widget.ImageFitContain}
		}
		artwork = widget.Container{Width: coverSize, Height: coverSize, Radius: t.Scaled(8), Color: t.InputBackground, Child: widget.Align{Width: coverSize, Height: coverSize, Horizontal: .5, Vertical: .5, Child: glyph}}
	}
	var buttons []widget.Widget
	for _, id := range []string{m.PreviousActionId, m.PlayPauseActionId, m.NextActionId} {
		for _, act := range p.Instance.Snapshot.Actions {
			if act.Id != id {
				continue
			}
			fg, bg := t.TextSecondary, ui.Color{}
			if act.Id == m.PlayPauseActionId {
				fg, bg = t.Background, t.Text
				fg.A = 255
			}
			fg = p.paintColor("ButtonColor", fg)
			bg = p.paintColor("ButtonBackgroundColor", bg)
			icon := WidgetActionIcon(m, id)
			glyph := component.IconGlyph(icon, t.Scaled(14), fg)
			if p.Preview {
				buttons = append(buttons, widget.Container{Width: buttonSize, Height: buttonSize, Radius: buttonSize / 2, Color: bg,
					Child: widget.Align{Width: buttonSize, Height: buttonSize, Horizontal: .5, Vertical: .5, Child: glyph}})
				continue
			}
			button := component.IconButtonProps{ID: "widget-" + p.Instance.Id + "-" + act.Id, Label: act.Title,
				Width: buttonSize, Height: buttonSize, Radius: buttonSize / 2, Icon: glyph, Background: bg,
				HoverBackground: t.TextSecondary, FocusRingColor: t.Focus, OnTap: func() { p.OnAction(act.Id) }}
			if id != m.PlayPauseActionId {
				button.IdleIcon = glyph
				button.Icon = component.IconGlyph(icon, t.Scaled(16), t.Text)
				// The track button needs its own visible circle even when the card underneath is hovered.
				button.HoverBackground = t.Text
				button.HoverBackground.A = uint8(float32(t.Text.A) * 0.28)
			}
			button.HoverBackground = p.paintColor("ButtonHoverBackgroundColor", button.HoverBackground)
			buttons = append(buttons, component.WoxIconButton(button))
		}
	}
	controls := widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(4), CrossAxisAlignment: widget.CrossAxisCenter, Children: buttons}
	title := m.Title
	if title == "" {
		title = label
	}
	lines := []widget.Widget{widget.TextBlock{Value: title, MaxLines: 1, HardEllipsis: true, Style: ui.TextStyle{Size: titleSize, Weight: ui.FontWeightSemibold}, Color: t.Text}}
	subtitle := widget.TextBlock{Value: m.Subtitle, MaxLines: 1, HardEllipsis: true, Style: ui.TextStyle{Size: t.Scaled(12)}, Color: t.TextSecondary}
	trackGap := t.Scaled(10)
	if !inlineControls && len(buttons) > 0 {
		trackGap = t.Scaled(4)
		lines = append(lines, widget.Flex{Axis: widget.Horizontal, Gap: trackGap, CrossAxisAlignment: widget.CrossAxisCenter,
			Children: []widget.Widget{widget.Expanded{Child: subtitle}, controls}})
	} else if m.Subtitle != "" {
		lines = append(lines, subtitle)
	}
	var track []widget.Widget
	controlsWidth := float32(len(buttons))*buttonSize + float32(max(0, len(buttons)-1))*t.Scaled(4)
	// A narrow slot at large UI density can fit the artist and transport only without artwork.
	if inlineControls || len(buttons) == 0 || width >= coverSize+2*trackGap+controlsWidth+t.Scaled(24) {
		track = append(track, artwork)
	}
	track = append(track, widget.Expanded{Child: widget.Flex{Axis: widget.Vertical, Children: lines}})
	if inlineControls && len(buttons) > 0 {
		track = append(track, controls)
	}
	rows := []widget.Widget{widget.Flex{Axis: widget.Horizontal, Gap: trackGap, CrossAxisAlignment: widget.CrossAxisCenter, Children: track}}
	if m.Position != (widgetmodel.Clock{}) {
		rows = append(rows, widgetClock(p.Instance.Id, widgetClockProps{appearance: p.Appearance, clock: m.Position, format: widgetClockMedia, theme: t, width: width, size: t.Scaled(10), color: t.TextSecondary, occluded: p.Occluded}))
	}
	body := widget.Align{Width: width, Height: height, Vertical: .5, Child: widget.Flex{Axis: widget.Vertical, Gap: gap, Children: rows}}
	if corner != nil {
		return widget.Stack{Width: fullWidth, Height: height, Children: []widget.StackChild{{Child: body}, {AnchorRight: true, Child: *corner}}}
	}
	return body
}

// WidgetActionIcon keeps transport commands recognizable both on the card and in its Actions panel.
func WidgetActionIcon(media *widgetmodel.MediaData, id string) string {
	if media != nil {
		switch id {
		case media.PreviousActionId:
			return icons.ActionSkipPrevious
		case media.NextActionId:
			return icons.ActionSkipNext
		case media.PlayPauseActionId:
			if media.Position.IsRunning() {
				return icons.ControlPause
			}
			return icons.ControlPlayArrow
		}
	}
	return icons.ActionExecute
}
