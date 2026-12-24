package preview

import (
	"strconv"
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// PreviewListIconSize is the logical icon size before density and display scaling.
const PreviewListIconSize = 24

// PreviewListItem keeps the original path available even when the directory is shared.
type PreviewListItem struct {
	Title    string
	Subtitle string
	Tail     string
	FilePath string
	Icon     func() *woxui.Image
	Loading  bool
	Heading  bool
}

// PreviewListProps contains the rows rendered by a list preview.
type PreviewListProps struct {
	ID     string
	Width  float32
	Height float32
	Items  []PreviewListItem
	// For long, single-line lists with an icon column, supply Count and ItemAt
	// instead of Items. Only rows in or near the viewport are requested.
	Count     int
	ItemAt    func(int) PreviewListItem
	Error     string
	Empty     string
	EmptyIcon string // Optional monochrome catalog icon above the empty message.
	Theme     woxcomponent.Theme
	OnTooltip func(bool, string, woxui.Rect)
}

// PreviewList keeps the complete supplied list reachable in short preview panes.
func PreviewList(props PreviewListProps) woxwidget.Widget {
	s := props.Theme.Controls.Scaled
	count := len(props.Items)
	if props.ItemAt != nil {
		count = props.Count
	}
	if count == 0 || props.Error != "" {
		text, color := props.Empty, props.Theme.ResultSubtitle
		if props.Error != "" {
			text, color = props.Error, props.Theme.ErrorText
		}
		label := woxwidget.TextBlock{Value: text, Style: woxui.TextStyle{Size: s(13)}, Color: color,
			Width: max(0, props.Width-s(24)), MinLineHeight: s(18), Centered: true, AlignmentY: 0.5}
		center := woxwidget.Align{Width: props.Width, Height: props.Height, Horizontal: 0.5, Vertical: 0.5, Child: label}
		size, gap := s(40), s(8)
		// Give a wrapped message priority over the decorative icon in short panes.
		if props.Error == "" && props.EmptyIcon != "" && label.Width >= size && props.Height >= size+gap+2*label.MinLineHeight {
			icon := woxcomponent.IconGlyph(props.EmptyIcon, size, previewColorWithOpacity(color, 0.65))
			center.Child = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: gap, CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{icon, label}}
		}
		return center
	}
	padX, padY := s(12), s(8)
	scroll := woxcomponent.ScrollViewProps{
		Key: woxwidget.Key("preview-list-" + props.ID), Width: max(0, props.Width-2*padX), Height: max(0, props.Height-2*padY),
		Theme: props.Theme.Controls, ThumbColor: props.Theme.PreviewPropertyContent, RetainState: true,
	}
	rows := woxwidget.LazyList{Key: scroll.Key + "-rows", ItemCount: count}
	itemAt := props.ItemAt
	showIcons := itemAt != nil
	singleHeight, doubleHeight := s(36), s(48)
	rowHeight := func(item PreviewListItem) float32 {
		if item.Subtitle != "" {
			return doubleHeight
		}
		return singleHeight
	}
	if itemAt != nil {
		rows.ItemExtent = singleHeight
		scroll.ContentHeight = float32(count) * singleHeight
	} else {
		itemAt = func(index int) PreviewListItem { return props.Items[index] }
		rows.ItemExtentAt = func(index int) float32 { return rowHeight(props.Items[index]) }
		for _, item := range props.Items {
			showIcons = showIcons || item.Icon != nil || item.Loading
			scroll.ContentHeight += rowHeight(item)
		}
	}
	scroll.ReserveScrollbarSpace = scroll.ContentHeight > scroll.Height
	width := scroll.ContentViewportWidth()
	rows.Width = width
	rows.ItemBuilder = func(index int) woxwidget.Widget {
		item := itemAt(index)
		return previewListRow(props, item, index, width, rowHeight(item), showIcons)
	}
	scroll.Content = rows
	return woxwidget.Container{Width: props.Width, Height: props.Height,
		Padding: woxwidget.Insets{Left: padX, Right: padX, Top: padY, Bottom: padY}, Child: woxcomponent.WoxScrollView(scroll)}
}

// previewListRow reserves a consistent column while native icons load, without painting placeholder tiles.
func previewListRow(props PreviewListProps, item PreviewListItem, index int, width, height float32, showIcons bool) woxwidget.Widget {
	s := props.Theme.Controls.Scaled
	var icon, tail woxwidget.Widget
	if showIcons {
		size := s(PreviewListIconSize)
		icon = woxwidget.Painter{Width: size, Height: size}
		if item.Loading {
			icon = woxcomponent.WoxLoadingIndicator(size, props.Theme.Cursor)
		} else if item.Icon != nil {
			if image := item.Icon(); image != nil {
				icon = woxwidget.Image{Source: image, Width: size, Height: size}
				if item.Heading {
					icon = woxwidget.Align{Width: size, Height: size, Horizontal: 0.5, Vertical: 0.5, Child: woxwidget.Image{Source: image, Width: s(16), Height: s(16)}}
				}
			}
		}
	}
	labelStyle := woxui.TextStyle{Size: s(13), Weight: woxui.FontWeightMedium}
	labelColor := props.Theme.PreviewText
	if item.Heading {
		labelStyle.Size, labelColor = s(12), props.Theme.ResultSubtitle
	}
	secondary := woxui.TextStyle{Size: s(11)}
	labels := []woxwidget.Widget{previewListText(item.Title, labelStyle, labelColor, item.FilePath != "")}
	if item.Subtitle != "" {
		labels = append(labels, previewListText(item.Subtitle, secondary, props.Theme.ResultSubtitle, item.FilePath != ""))
	}
	if item.Tail != "" {
		tail = woxwidget.Constrained{MaxWidth: width / 3, Child: previewListText(item.Tail, secondary, props.Theme.ResultSubtitle, false)}
	}
	row := woxwidget.Align{Width: width, Height: height, Vertical: 0.5, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: s(8), CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: []woxwidget.Widget{icon, woxwidget.Expanded{Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(2), Children: labels}}, tail},
	}}
	detail := item.FilePath
	if detail == "" {
		detail = item.Subtitle
	}
	detail = strings.TrimSpace(detail + " " + item.Tail)
	id := "preview-list-row-" + strconv.Itoa(index)
	var child woxwidget.Widget = row
	if props.OnTooltip != nil {
		tooltip := detail
		if item.FilePath == "" {
			tooltip = strings.TrimSpace(item.Title + "\n" + detail)
		}
		child = woxwidget.Gesture{ID: id, HoverOnlyWhenTextTruncated: item.FilePath == "" || (!item.Heading && item.Subtitle == ""),
			OnHoverAt: func(inside bool, bounds woxui.Rect) { props.OnTooltip(inside, tooltip, bounds) }, Child: row}
	}
	return woxwidget.Semantics{AutomationID: id, Role: woxui.AccessibilityRoleText, Label: item.Title, Description: detail, Child: child}
}

// previewListText preserves file extensions and reports elision to the row's hover gesture.
func previewListText(value string, style woxui.TextStyle, color woxui.Color, middle bool) woxwidget.Widget {
	return woxwidget.TextLayoutBuilder{Build: func(size woxui.Size, measurer woxwidget.TextMeasurer) woxwidget.Widget {
		ellipsize := woxwidget.EllipsizeEnd
		if middle {
			ellipsize = woxwidget.EllipsizeMiddle
		}
		display, truncated := ellipsize(measurer, value, style, size.Width)
		text := woxwidget.Text{Value: display, Style: style, Color: color}
		if truncated {
			return woxwidget.TruncatedText{Child: text}
		}
		return text
	}}
}
