package preview

import (
	"strconv"

	c "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	w "wox/ui/widget"
)

const (
	// File and image drafts share one compact tile strip instead of stacked rows.
	chatAttachmentTileSize        = float32(80)
	chatAttachmentTileGap         = float32(8)
	chatAttachmentTileRadius      = float32(8)
	chatFileWidth                 = float32(188)
	chatFileHeight                = float32(48)
	chatAttachmentTileIconSize    = float32(24)
	chatAttachmentTileDismissSize = float32(20)
	chatComposerAttachmentInset   = float32(8)
	chatAttachmentBottomGap       = float32(6)
)

// chatAttachmentRow shares tile geometry and scrolling between drafts and sent messages.
type chatAttachmentRow struct {
	key          string
	width, scale float32
	window       *ui.Window
	theme        c.Theme
	sent         bool
	dismissLabel string
	dismiss      func(string)
}

// chatAttachmentGroupEnd keeps contiguous tiles in one row and each intervening quote on its own.
func chatAttachmentGroupEnd(attachments []ChatAttachmentProps, start int) int {
	end := start + 1
	if chatAttachmentIsTile(attachments[start]) {
		for end < len(attachments) && chatAttachmentIsTile(attachments[end]) {
			end++
		}
	}
	return end
}

// chatAttachmentSize keeps image thumbnails square and scales file labels with the UI.
func chatAttachmentSize(a ChatAttachmentProps, scale float32) ui.Size {
	if a.Kind == "image" {
		return ui.Size{Width: chatAttachmentTileSize, Height: chatAttachmentTileSize}
	}
	return ui.Size{Width: ChatScaledSize(scale, chatFileWidth), Height: ChatScaledSize(scale, chatFileHeight)}
}

// chatAttachmentRowSize excludes quotes and leaves space under the cards for the thumb.
func chatAttachmentRowSize(attachments []ChatAttachmentProps, scale float32) ui.Size {
	var size ui.Size
	for _, a := range attachments {
		if !chatAttachmentIsTile(a) {
			continue
		}
		if size.Width > 0 {
			size.Width += chatAttachmentTileGap
		}
		tile := chatAttachmentSize(a, scale)
		size.Width += tile.Width
		size.Height = max(size.Height, tile.Height+chatAttachmentBottomGap)
	}
	return size
}

// build keeps the total visible even when only part of the last card fits.
func (r chatAttachmentRow) build(attachments []ChatAttachmentProps) w.Widget {
	size := chatAttachmentRowSize(attachments, r.scale)
	row := w.Flex{Axis: w.Horizontal, Gap: chatAttachmentTileGap, CrossAxisAlignment: w.CrossAxisCenter}
	for _, a := range attachments {
		row.Children = append(row.Children, r.tile(a))
	}
	if size.Width <= r.width {
		return w.Container{Height: size.Height, Child: row}
	}
	color := r.theme.ResultSubtitle
	if r.sent {
		color = r.theme.SelectedTitle
	}
	count := c.WoxTag("×"+strconv.Itoa(len(attachments)), color, r.theme.Controls)
	viewport := max(0, r.width-w.MeasureStateless(r.window, count, r.width).Width-row.Gap)
	key := "chat-files-" + r.key
	scroll := c.WoxScrollView(c.ScrollViewProps{
		Key: w.Key(key), AutomationID: key, Width: viewport, Height: size.Height, ContentWidth: size.Width,
		Horizontal: true, Theme: r.theme.Controls, ThumbColor: color, Content: row, AlwaysShowScrollbar: true,
	})
	return w.Flex{Axis: w.Horizontal, Gap: row.Gap, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{scroll, count}}
}

// tile preserves the original name and path for accessibility even when the stem is shortened.
func (r chatAttachmentRow) tile(a ChatAttachmentProps) w.Semantics {
	s := func(v float32) float32 { return ChatScaledSize(r.scale, v) }
	size := chatAttachmentSize(a, r.scale)
	width, height := size.Width, size.Height
	var body w.Widget
	fg, secondary := r.theme.PreviewText, r.theme.ResultSubtitle
	if r.sent {
		fg, secondary = r.theme.SelectedTitle, r.theme.SelectedSubtitle
	}
	if a.Kind == "image" {
		// Reserve the final thumbnail bounds while the host decodes the image.
		if a.Image != nil {
			body = w.Image{Source: a.Image, Width: width, Height: height, Fit: w.ImageFitCover, Radius: chatAttachmentTileRadius}
		} else {
			body = w.Container{Width: width, Height: height, Radius: chatAttachmentTileRadius, Color: chatIconHoverBackground(r.theme),
				Child: w.Align{Width: width, Height: height, Horizontal: 0.5, Vertical: 0.5, Child: c.ArticleGlyph(s(chatAttachmentTileIconSize), secondary)}}
		}
	} else {
		fill, border := fg, fg
		fill.A, border.A = uint8(float32(fg.A)*0.07), uint8(float32(fg.A)*0.13)
		iconSize := s(chatAttachmentTileIconSize)
		var icon w.Widget = c.ArticleGlyph(iconSize, secondary)
		if a.Image != nil {
			icon = w.Image{Source: a.Image, Width: iconSize, Height: iconSize, Fit: w.ImageFitContain}
		}
		right := s(10)
		if r.dismiss != nil {
			right += chatAttachmentTileDismissSize
		}
		textWidth := max(0, width-s(10)-iconSize-s(8)-right)
		style := ui.TextStyle{Size: s(12), Weight: ui.FontWeightMedium}
		name := a.DisplayName
		if name == "" {
			name = a.Label
		}
		if r.window != nil {
			name, _ = w.EllipsizeMiddle(r.window, name, style, textWidth)
		}
		lines := w.Flex{Axis: w.Vertical, MainAxisAlignment: w.MainAxisCenter, Children: []w.Widget{
			w.TextBlock{Value: name, Width: textWidth, Height: s(18), LineHeight: s(18), Style: style, Color: fg, MaxLines: 1},
			w.TextBlock{Value: a.TypeLabel, Width: textWidth, Height: s(15), LineHeight: s(15), Style: ui.TextStyle{Size: s(10)}, Color: secondary, MaxLines: 1},
		}}
		body = w.Container{Width: width, Height: height, Radius: chatAttachmentTileRadius, Color: fill, BorderColor: border, BorderWidth: 1,
			Padding: w.Insets{Left: s(10), Right: right}, Child: w.Flex{Axis: w.Horizontal, Gap: s(8), CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{icon, lines}}}
		hint := a.Label
		if a.Text != "" {
			hint += "\n" + a.Text
		}
		body = c.WoxTooltip(c.TooltipProps{Key: w.Key("chat-file-" + r.key + "-" + a.ID), Message: hint, PreferAbove: true, ShowOnFocus: true, Theme: r.theme.Controls, Child: body})
	}
	layers := []w.StackChild{{Child: body}}
	if r.dismiss != nil {
		layers = append(layers, w.StackChild{Top: 4, Right: 4, AnchorRight: true, Child: c.WoxIconButton(c.IconButtonProps{
			ID: "chat-attachment-dismiss-" + a.ID, Label: r.dismissLabel, Icon: c.CloseGlyph(12, r.theme.ResultTitle),
			Width: chatAttachmentTileDismissSize, Height: chatAttachmentTileDismissSize, Radius: 10, Background: chatAttachmentTileDismissBackground(r.theme),
			HoverBackground: chatIconHoverBackground(r.theme), FocusRingColor: r.theme.Cursor, OnTap: func() { r.dismiss(a.ID) },
		})})
	}
	return w.Semantics{AutomationID: "chat-attachment-" + a.ID, Role: ui.AccessibilityRoleGroup, Label: a.Label + ": " + a.Text,
		Child: w.Stack{Width: width, Height: height, Children: layers}}
}
