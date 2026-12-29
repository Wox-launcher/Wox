package widgetview

import (
	"fmt"
	"strconv"
	"strings"

	widgetmodel "wox/common/widget"
	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
	"wox/util"
)

type WidgetCardProps struct {
	// These optional host paints are applied after provider colors are resolved.
	Appearance                        func(string, string, ui.Color) ui.Color
	CoverRadius                       *float32
	ChartAppearance                   func(string) woxview.ChartAppearance
	Instance                          widgetmodel.Instance
	Declaration                       widgetmodel.Declaration
	Width, Height                     float32
	Theme                             component.ControlTheme
	Background, Border                ui.Color
	Failed, Selected, Hovered         bool
	Preview                           bool
	Surface                           CardSurface
	CardRadius                        float32
	Frameless                         bool // Fill the bounds when the host supplies the outline and clipping.
	Occluded                          bool
	HoverBackground, SelectedSubtitle ui.Color
	OnHover                           func(bool)
	Unavailable, NoData               string
	TintedImage                       func(string, float32, ui.Color) *ui.Image
	Image                             func(string, float32) *ui.Image
	Chart                             func(int, float32, float32, func(*woxview.ChartHover)) widget.Widget
	Pages                             Pages
	PageLabel                         string
	OnPage                            func(int)
	OnScrollPage                      func(int)
	OnAction                          func(string)
	OnSelect, OnActivate              func()
	OnSelectItem                      func(string)
	OnActivateItem                    func(string, string)
	OnMenu                            func(ui.Point)
	OnItemMenu                        func(string, ui.Point)
	OnDragStart                       func()
	SelectedItemID                    string
}

func (p WidgetCardProps) resolvedSurface() CardSurface {
	if p.Surface != "" {
		return p.Surface
	}
	if p.Preview {
		return CardSurfacePreview
	}
	return CardSurfaceHomepage
}

func (p WidgetCardProps) isDesktop() bool {
	return p.resolvedSurface() == CardSurfaceDesktop
}

func (p WidgetCardProps) cardSelected() bool {
	return p.Selected && p.SelectedItemID == ""
}

func (p WidgetCardProps) itemSelected(itemID string) bool {
	return !p.Preview && p.Selected && itemID != "" && p.SelectedItemID == itemID
}

// itemProps applies selection foreground colors when itemID is individually selected.
func (p WidgetCardProps) itemProps(itemID string) WidgetCardProps {
	if p.itemSelected(itemID) {
		p.Theme.Text = p.Theme.SelectionText
		p.Theme.TextSecondary = p.SelectedSubtitle
	}
	return p
}

func cardText(value string, width, size float32, color ui.Color) widget.Widget {
	return widget.TextBlock{Value: value, Width: width, MaxLines: 1, Style: ui.TextStyle{Size: size}, Color: color}
}

// Card headers keep the icon next to the title and reserve the trailing edge for accessories.
func (p WidgetCardProps) heading(title string, width float32, icon string, accessory widget.Widget) widget.Widget {
	t := p.Theme
	var row []widget.Widget
	defaultIcon := p.Declaration.Icon
	if p.Declaration.Template == widgetmodel.List {
		defaultIcon = p.Declaration.TitleIcon
	}
	// A lone stat owns the page heading. Grouped stats show their artwork
	// beside each value so the card can keep its shared title icon.
	var stat *widgetmodel.Metric
	if s := p.Instance.Snapshot; s != nil && p.Declaration.Template == widgetmodel.Stats {
		if first, end := p.Pages.Range(); end-first == 1 && end <= len(s.Stats) && s.Stats[first].Icon != "" {
			stat = &s.Stats[first]
		}
	}
	if p.Image != nil && (stat != nil || icon != "" || defaultIcon != "") {
		size := t.Scaled(14)
		var img *ui.Image
		if stat != nil {
			img = p.itemImage(stat.Icon, stat.IconTint, size)
		}
		if img == nil && icon != "" && (stat == nil || stat.Icon != icon) {
			img = p.Image(icon, size)
		}
		if img == nil && defaultIcon != "" && defaultIcon != icon {
			img = p.Image(defaultIcon, size)
		}
		row = append(row, widget.Image{PaintRole: "Icon", Source: img, Width: size, Height: size, Fit: widget.ImageFitContain})
	}
	headerHeight := t.Scaled(widgetCardHeaderHeight)
	if title != "" || accessory != nil {
		row = append(row, widget.Expanded{Child: widget.TextBlock{Value: title, MaxLines: 1, HardEllipsis: true,
			LineHeight: headerHeight, AlignmentY: 0.5, Style: ui.TextStyle{Size: t.Scaled(component.ResultSubtitleFontSize)}, Color: t.TextSecondary}})
	}
	if accessory != nil {
		row = append(row, accessory)
	}
	return widget.Align{Width: width, Height: headerHeight, Vertical: .5,
		Child: widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(4), CrossAxisAlignment: widget.CrossAxisCenter, Children: row}}
}

// WidgetCardHeight reserves space for the declared layout in unscaled logical units.
func WidgetCardHeight(d widgetmodel.Declaration) float32 {
	const compactHeight = 68
	switch d.Template {
	case widgetmodel.Charts, widgetmodel.Status:
		return 84
	case widgetmodel.List:
		if d.HasListHeader() {
			return compactHeight + widgetCardHeaderHeight + widgetCardContentGap
		}
	}
	return compactHeight
}

const (
	widgetCardHoverGroup widget.Key = "widget-card"

	widgetCardVerticalInset = 4
	widgetCardHeaderHeight  = 18
	widgetCardContentGap    = 4
	widgetCardPagerWidth    = 18
)

// WidgetCardDragOverlay paints the lifted card above the window content. An opaque
// backing keeps translucent themes readable when the card crosses text or charts.
func WidgetCardDragOverlay(child widget.Widget, drag widget.DragFeedback, theme component.Theme) widget.Widget {
	overlay := widget.PaintOverlay{Child: child}
	if drag.Preview != nil {
		overlay.Paint = func(list *ui.DisplayList, _ ui.Rect) {
			b := drag.PreviewBounds
			background := theme.Background
			background.A = 255
			radius := theme.Controls.Scaled(8)
			widget.PaintStateless(nil, widget.BoxShadow{
				Radius: radius, Sigma: theme.Controls.Scaled(5), Offset: ui.Point{Y: theme.Controls.Scaled(3)}, Color: ui.Color{A: 72},
				Child: widget.Container{Width: b.Width, Height: b.Height, Radius: radius, Color: background},
			}, list, b)
			list.FillRoundedRect(b, radius, theme.AppContentBackground)
			list.BeginSnapshotScope(ui.Point{X: b.X, Y: b.Y})
			list.DrawSnapshot(drag.Preview)
			list.EndSnapshotScope()
		}
	}
	return overlay
}

func (p WidgetCardProps) paintColor(key string, fallback ui.Color) ui.Color {
	if p.Appearance == nil {
		return fallback
	}
	return p.Appearance(key, "", fallback)
}

// Preserve the provider's semantic tone even when the visual color changes.
func (p WidgetCardProps) changeColor(tone widgetmodel.TextTone, fallback ui.Color) ui.Color {
	if p.Appearance == nil {
		return fallback
	}
	semantic := "Neutral"
	switch tone {
	case widgetmodel.Positive:
		semantic = "Positive"
	case widgetmodel.Negative:
		semantic = "Negative"
	}
	return p.Appearance("ChangeColor", semantic, fallback)
}

// WidgetCard owns typography, spacing and interaction for every declared template.
func WidgetCard(p WidgetCardProps) widget.Widget {
	c, w, h, t := p.Instance, p.Width, p.Height, p.Theme
	cardSelected := p.cardSelected()
	background := p.Background
	if cardSelected {
		background = t.SelectionBackground
		t.Text, t.TextSecondary = t.SelectionText, p.SelectedSubtitle
		// Only reapply authored paints when selection replaces the resolved defaults.
		t.Text = p.paintColor("TextColor", p.paintColor("TitleColor", t.Text))
		t.TextSecondary = p.paintColor("SubTitleColor", t.TextSecondary)
		p.Theme = t
	} else if p.Hovered {
		background = p.HoverBackground
	}
	if cardSelected || p.Hovered {
		background = p.paintColor("BackgroundColor", background)
	}
	pad := t.Scaled(10)
	verticalPad := t.Scaled(widgetCardVerticalInset)
	if p.isDesktop() {
		pad = t.Scaled(14)
		verticalPad = t.Scaled(10)
	}
	height := h - 2*verticalPad
	bodyHeight := max(1, height-t.Scaled(widgetCardHeaderHeight)-t.Scaled(widgetCardContentGap))
	first, end := p.Pages.Range()
	rightPad, dotWidth := pad, float32(0)
	if p.Pages.Count() > 1 {
		rightPad, dotWidth = 0, t.Scaled(widgetCardPagerWidth)
	}
	width := max(1, w-pad-rightPad-dotWidth)
	s := c.Snapshot
	title := string(p.Declaration.Name)
	if s != nil && s.Title != "" {
		title = s.Title
	}
	text := func(value string, size float32) widget.Widget { return cardText(value, width, t.Scaled(size), t.Text) }
	var children []widget.Widget
	value := ""
	var listHeaderReading string
	valid := s != nil && s.Validate(p.Declaration.Template) == nil
	if p.Declaration.HasListHeader() && (s == nil || !s.Empty(widgetmodel.List) || s.EmptyState == nil) {
		headerTitle := string(p.Declaration.Title)
		var headerIcon string
		var headerAccessory widget.Widget
		if valid {
			headerIcon = s.TitleIcon
			headerAccessory, listHeaderReading = widgetTitleAccessory(p, s.TitleAccessory, width)
		}
		children = append(children, p.heading(headerTitle, width, headerIcon, headerAccessory))
		if headerTitle != "" {
			title = headerTitle
		}
	}
	if !valid {
		if p.Failed {
			value = strings.TrimSpace(p.Unavailable)
			children = []widget.Widget{widgetMessage(p, title, p.Unavailable, "", widgetmodel.Color{}, width, height, true)}
		} else {
			if p.Declaration.Template != widgetmodel.List || !p.Declaration.HasListHeader() {
				children = append(children, p.heading(title, width, "", nil))
			}
			children = append(children, text("…", 20))
		}
	} else if s.Empty(p.Declaration.Template) && !(p.Declaration.Template == widgetmodel.List && s.EmptyState == nil && (s.Title != "" || p.Declaration.HasListHeader())) {
		heading, detail := title, p.NoData
		var emptyIcon string
		var emptyIconTint widgetmodel.Color
		if s.EmptyState != nil {
			heading, detail = s.EmptyState.Title, s.EmptyState.Subtitle
			emptyIcon, emptyIconTint = s.EmptyState.Icon, s.EmptyState.IconTint
		}
		value = strings.TrimSpace(heading + " " + detail)
		// When a card provides a single-line empty state (such as GitHub "No unread notifications"),
		// keep the declared card header title beside the top-left icon and center the message below.
		if s.EmptyState != nil && detail == "" {
			cardTitle := title
			if p.Declaration.HasListHeader() && strings.TrimSpace(string(p.Declaration.Title)) != "" {
				cardTitle = string(p.Declaration.Title)
			}
			if cardTitle != "" && cardTitle != heading {
				heading, detail = cardTitle, heading
			}
		}
		children = []widget.Widget{widgetMessage(p, heading, detail, emptyIcon, emptyIconTint, width, height, true)}
	} else {
		switch p.Declaration.Template {
		case widgetmodel.Stats, widgetmodel.Gauges:
			metrics := s.Stats
			if p.Declaration.Template == widgetmodel.Gauges {
				metrics = s.Gauges
			}
			content, readings := widgetMetrics(p, metrics[first:end], width, bodyHeight)
			var age widget.Widget
			if s.UpdatedAtMs > 0 {
				ageColor := t.TextSecondary
				if !cardSelected {
					// Preserve the theme's selected contrast and any already-muted subtitle color.
					ageColor.A = min(ageColor.A, 235)
				}
				age = widget.Constrained{MaxWidth: width / 2, Child: widgetClock(c.Id+"-updated", widgetClockProps{
					format: widgetClockAge, clock: widgetmodel.Clock{Running: true, ObservedAtMs: s.UpdatedAtMs},
					size: t.Scaled(component.WidgetUpdateAgeFontSize), color: ageColor, theme: t, occluded: p.Occluded,
					ageHint: func(message string, child widget.Widget) widget.Widget {
						return widgetHint(p, "updated", component.TooltipProps{Message: message, Child: child})
					},
				})}
			}
			children = append(children, p.heading(title, width, s.TitleIcon, age), content)
			value = readings
		case widgetmodel.Charts:
			charts := s.ChartItems()
			var headingInset float32
			if len(charts) == 1 && charts[0].Series != nil {
				// A lone sampled line reaches both card edges while its heading stays inset.
				headingInset = pad
				pad, rightPad, width = 0, 0, w
			}
			children, title, value = widgetChartPage(p, charts, title, width, bodyHeight, headingInset)
		case widgetmodel.Status:
			value = strings.TrimSpace(s.Status.Title + " " + s.Status.Description)
			children = append(children, widgetMessage(p, s.Status.Title, s.Status.Description, "", widgetmodel.Color{}, width, height, false))
		case widgetmodel.Timer:
			if s.Timer.Subtitle != "" {
				value = s.Timer.Subtitle
				textWidth := width * .5
				caption := widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(2), Children: []widget.Widget{text(title, 15), cardText(value, textWidth, t.Scaled(component.ResultSubtitleFontSize), t.TextSecondary)}}
				clock := widgetClock(c.Id, widgetClockProps{appearance: p.Appearance, format: widgetClockDuration, clock: *s.Timer, size: t.Scaled(20), width: max(1, width-textWidth-t.Scaled(4)), color: t.Text, theme: t, occluded: p.Occluded})
				children = append(children, widget.Align{Width: width, Height: height, Vertical: .5, Child: widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(4), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{widget.Expanded{Child: caption}, clock}}})
			} else {
				children = append(children, p.heading(title, width, "", nil), widgetClock(c.Id, widgetClockProps{appearance: p.Appearance, format: widgetClockDuration, clock: *s.Timer, size: t.Scaled(20), width: width, color: t.Text, theme: t, occluded: p.Occluded}))
			}
		case widgetmodel.List:
			if len(s.Items) == 0 {
				// A snapshot can explain an empty list independently of its declared header.
				emptyMessage := ""
				if s.Title == "" && p.NoData != "" {
					emptyMessage = p.NoData
					value = p.NoData
				} else if s.Title != "" && s.Title != string(p.Declaration.Title) {
					emptyMessage = s.Title
					if s.Title != title {
						value = s.Title
					}
				}
				if emptyMessage != "" {
					emptyHeight := height
					if p.Declaration.HasListHeader() {
						emptyHeight = bodyHeight
					}
					children = append(children, widget.Align{
						Width: width, Height: emptyHeight, Vertical: .5,
						Child: widget.TextBlock{Value: emptyMessage, Width: width, MaxLines: 2, Centered: true, Style: ui.TextStyle{Size: t.Scaled(component.ResultSubtitleFontSize)}, Color: t.TextSecondary},
					})
				}
				if listHeaderReading != "" {
					if value == "" {
						value = listHeaderReading
					} else {
						value = listHeaderReading + ", " + value
					}
				}
				break
			}
			items := s.Items[first:end]
			children = append(children, widget.Expanded{Child: widgetListPage(p, items, width, bodyHeight)})
			var titles []string
			if listHeaderReading != "" {
				titles = append(titles, listHeaderReading)
			}
			for _, item := range items {
				titles = append(titles, item.Title)
			}
			value = strings.Join(titles, ", ")
		case widgetmodel.Media:
			value = strings.TrimSpace(s.Media.Title + " " + s.Media.Subtitle)
			children = []widget.Widget{widgetMedia(p, title, width, height)}
		}
	}
	id := "widget-card-" + c.Id
	var content widget.Widget = widget.Clip{Width: width, Height: height, Child: widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(widgetCardContentGap), Children: children}}
	description := ""
	if p.Pages.Count() > 1 {
		description = fmt.Sprintf(p.PageLabel, p.Pages.Index+1, p.Pages.Count())
		if !p.Preview {
			content = widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{content, widgetPageDots(p, dotWidth)}}
		}
	}
	body := widget.Container{
		Width: w, Height: h, Color: background,
		Padding: widget.Insets{Left: pad, Right: rightPad, Top: verticalPad, Bottom: verticalPad},
		Child:   content,
	}
	if !p.Frameless {
		body.Radius = p.CardRadius
		if body.Radius <= 0 {
			body.Radius = t.Scaled(8)
		}
		body.BorderWidth = 1
		body.BorderColor = p.Border
	}
	if p.Preview {
		return widget.Semantics{Key: widget.Key("preview-" + id), AutomationID: "preview-" + id, Role: ui.AccessibilityRoleText, Label: title, Value: value, Description: description, Child: body}
	}
	activate := p.OnActivate
	onPointer, onHover := hoverEnterOnPointerMove(p.OnHover)
	card := widget.Semantics{Key: widget.Key(id), AutomationID: id, Role: ui.AccessibilityRoleButton, Label: title, Value: value, Description: description, Selected: cardSelected, Hovered: p.Hovered,
		Actions: []ui.AccessibilityAction{ui.AccessibilityActionActivate}, OnAction: func(_ ui.AccessibilityAction, _ string) error {
			if activate != nil {
				activate()
			}
			return nil
		},
		Child: widget.Gesture{ID: id + "/body", OnSecondaryTapDown: p.OnMenu, CoverHover: true, CoverHoverGroup: widgetCardHoverGroup,
			OnPointer: onPointer, OnHover: onHover, OnDragStart: p.OnDragStart,
			OnTap: p.OnSelect, OnDoubleTap: activate, Child: body},
	}
	return widgetScrollPager(p, card)
}

// widgetTitleAccessory keeps short readings at their intrinsic width and reserves room
// for the title on narrow cards. Accessibility retains the full reading.
func widgetTitleAccessory(p WidgetCardProps, spans []widgetmodel.TextSpan, width float32) (widget.Widget, string) {
	for _, span := range spans {
		if span.Color != (widgetmodel.Color{}) || span.Icon != "" || span.Tooltip != "" {
			return widgetAccessories(p, spans, "header", width, p.cardSelected())
		}
	}
	var runs []component.RichTextRun
	var labels []string
	id := "widget-" + p.Instance.Id + "-title-accessory"
	for _, span := range spans {
		label := strings.TrimSpace(span.Text)
		if label == "" {
			continue
		}
		color := p.Theme.TextSecondary
		if !p.cardSelected() {
			switch span.Tone {
			case widgetmodel.Positive:
				color = p.Theme.Success
			case widgetmodel.Negative:
				color = p.Theme.Error
			}
		}
		color = p.changeColor(span.Tone, color)
		labels = append(labels, label)
		if len(runs) > 0 {
			label = "  " + label
		}
		runs = append(runs, component.RichTextRun{ID: id + "-" + strconv.Itoa(len(runs)), Text: label, Color: color})
	}
	if len(runs) == 0 {
		return nil, ""
	}
	accessory := component.WoxRichText(component.RichTextProps{ID: id, Runs: runs, Theme: p.Theme,
		Style: ui.TextStyle{Size: component.ResultSubtitleFontSize}, LineHeight: widgetCardHeaderHeight, TextAlignmentY: 0.5, MaxLines: 1})
	return widget.Constrained{MaxWidth: width * 2 / 3, Child: accessory}, strings.Join(labels, " ")
}

// Keep the selected page centered until the window reaches either end.
func (p Pages) dotRange() (int, int) {
	const visible = 7
	count := p.Count()
	start := max(0, min(p.Index-visible/2, count-visible))
	return start, min(start+visible, count)
}

// Fade only toward hidden pages. Keep the true first and last dots at normal opacity.
func (p Pages) dotOpacity(index int) float32 {
	if index == p.Index {
		return 1
	}
	start, end := p.dotRange()
	opacity := float32(.4)
	if start > 0 {
		opacity = min(opacity, .13*float32(index-start+1))
	}
	if end < p.Count() {
		opacity = min(opacity, .13*float32(end-index))
	}
	return opacity
}

// widgetPageDots reserves a compact pointer target around each visible dot.
func widgetPageDots(p WidgetCardProps, target float32) widget.Widget {
	var dots []widget.Widget
	count := p.Pages.Count()
	start, end := p.Pages.dotRange()
	hitHeight := min(target, (p.Height-2*p.Theme.Scaled(widgetCardVerticalInset))/float32(end-start))
	pitch := min(p.Theme.Scaled(7), hitHeight)
	size := p.Theme.Scaled(3)
	for index := start; index < end; index++ {
		selected := index == p.Pages.Index
		color := p.Theme.Text
		color.A = uint8(float32(color.A) * p.Pages.dotOpacity(index))
		color = p.paintColor("PageDotColor", color)
		if selected {
			color = p.paintColor("ActivePageDotColor", color)
		}
		// Extend the outer hit areas away from the dots so closely spaced pages remain easy to click.
		var inset widget.Insets
		if index == start {
			inset.Top = hitHeight - pitch
		}
		if index == end-1 {
			inset.Bottom = hitHeight - pitch
		}
		id := "widget-page-" + p.Instance.Id + "-" + strconv.Itoa(index+1)
		activate := func() { p.OnPage(index) }
		dots = append(dots, widget.Semantics{
			Key: widget.Key(id), AutomationID: id, Role: ui.AccessibilityRoleButton, Selected: selected,
			Label: fmt.Sprintf(p.PageLabel, index+1, count), Actions: []ui.AccessibilityAction{ui.AccessibilityActionActivate},
			OnAction: func(ui.AccessibilityAction, string) error { activate(); return nil },
			Child: widget.Gesture{ID: id, OnTap: activate, Cursor: ui.PointerCursorHand, Child: widget.Container{Padding: inset, Child: widget.Align{
				Width: target, Height: pitch, Horizontal: .5, Vertical: .5,
				Child: widget.Container{Width: size, Height: size, Radius: size / 2, Color: color},
			}}},
		})
	}
	return widget.Flex{Axis: widget.Vertical, MainAxisAlignment: widget.MainAxisCenter, Children: dots}
}

// widgetListPage fills each column top to bottom. Tiles occupy a column each.
func widgetListPage(p WidgetCardProps, items []widgetmodel.Item, width, bodyHeight float32) widget.Widget {
	if len(items) == 0 {
		return widget.Container{}
	}
	t := p.Theme
	rowsPerColumn := 3
	tiles := p.Instance.Snapshot.ListLayout == widgetmodel.ListTiles
	if tiles {
		// Desktop presets supply GridRows so tiles wrap into balanced 2-column grids.
		rowsPerColumn = max(1, p.Pages.GridRows)
	} else if p.Pages.RowsPerColumn > 0 {
		rowsPerColumn = p.Pages.RowsPerColumn
	}
	showDividers := p.isDesktop() && !tiles && rowsPerColumn > 1 && bodyHeight/float32(rowsPerColumn) >= t.Scaled(28)
	dividerColor := t.Border
	if dividerColor.A > 90 {
		dividerColor.A = 90
	}
	gap := t.Scaled(4)
	count := (len(items) + rowsPerColumn - 1) / rowsPerColumn
	cellWidth := max(1, (width-gap*float32(count-1))/float32(count))
	// A page change under a stationary pointer starts a fresh hover delay.
	first, _ := p.Pages.Range()
	var columns []widget.Widget
	for start := 0; start < len(items); start += rowsPerColumn {
		var rows []widget.Widget
		for offset, item := range items[start:min(len(items), start+rowsPerColumn)] {
			key := "list-" + strconv.Itoa(first+start+offset)
			ip := p.itemProps(item.Id)
			it := ip.Theme
			selectedColors := p.cardSelected() || p.itemSelected(item.Id)
			var metadata []widget.Widget
			if item.Icon != "" && ip.Image != nil {
				size := it.Scaled(16)
				icon := widget.Image{PaintRole: "Icon", Source: ip.itemImage(item.Icon, item.IconTint, size), Width: size, Height: size}
				metadata = append(metadata, widgetHint(ip, key+"-icon", component.TooltipProps{Message: item.IconTooltip, Child: icon}))
			}
			title := item.Title
			if !tiles && item.Subtitle != "" && item.SubtitleColor == (widgetmodel.Color{}) {
				title += " · " + item.Subtitle
			}
			leading := title
			if tiles {
				leading = item.Subtitle
			}
			color := it.Text
			if tiles && !selectedColors {
				color = woxview.ColorValue(item.SubtitleColor.ForAppearance(it.Dark)).Resolve(it, color)
			}
			color = ip.paintColor("TitleColor", color)
			if tiles {
				color = ip.paintColor("SubTitleColor", color)
			}
			var label widget.Widget = cardText(leading, cellWidth, it.Scaled(12), color)
			if !tiles && item.SubtitleColor != (widgetmodel.Color{}) && item.Subtitle != "" {
				subColor := it.Text
				if !selectedColors {
					subColor = woxview.ColorValue(item.SubtitleColor.ForAppearance(it.Dark)).Resolve(it, subColor)
				}
				subColor = ip.paintColor("SubTitleColor", subColor)
				label = component.WoxRichText(component.RichTextProps{ID: key + "-" + ip.Instance.Id, Runs: []component.RichTextRun{{Text: leading, Color: it.Text}, {Text: " · " + item.Subtitle, Color: subColor}}, Theme: it, Style: ui.TextStyle{Size: 12}, MaxLines: 1})
			}
			metadata = append(metadata, widget.Expanded{Child: label})
			acc, accessoryText := widgetAccessories(ip, item.Accessories, key, cellWidth, selectedColors)
			if acc != nil {
				metadata = append(metadata, acc)
			}
			if item.Accessory != "" {
				metadata = append(metadata, widget.TextBlock{Value: item.Accessory, Width: cellWidth / 2, ShrinkWrap: true,
					MaxLines: 1, Style: ui.TextStyle{Size: it.Scaled(11)}, Color: it.TextSecondary})
			}
			var content widget.Widget = widget.Flex{Axis: widget.Horizontal, Gap: gap, Children: metadata}
			if tiles {
				content = widget.Flex{Axis: widget.Vertical, Gap: gap, Children: []widget.Widget{content, widget.TextBlock{
					Value: title, Width: cellWidth, MaxLines: 2, Style: ui.TextStyle{Size: it.Scaled(14)}, Color: it.Text,
				}}}
			}
			// Any label can be clipped after icons, badges and accessories take their share.
			message := item.Title
			for _, part := range []string{item.Subtitle, accessoryText, item.Accessory} {
				if part != "" {
					message += " · " + part
				}
			}
			cell := widgetListCell(ip, item, start+offset+1, content)
			if showDividers && offset > 0 {
				cell = widget.Flex{Axis: widget.Vertical, Children: []widget.Widget{
					widget.Container{Width: cellWidth, Height: 1, Color: dividerColor},
					widget.Expanded{Child: cell},
				}}
			}
			rows = append(rows, widget.Expanded{Child: widgetHint(ip, key, component.TooltipProps{Message: message, OnlyWhenTruncated: true, Child: cell})})
		}
		// Keep a partial column aligned with the other columns and leave its empty slots on the card body.
		if missing := rowsPerColumn - len(rows); missing > 0 {
			rows = append(rows, widget.Expanded{Flex: float32(missing), Child: widget.Container{}})
		}
		columns = append(columns, widget.Expanded{Child: widget.Flex{Axis: widget.Vertical, Children: rows}})
	}
	return widget.Flex{Axis: widget.Horizontal, Gap: gap, Children: columns}
}

// widgetListCell uses the entire row or tile as the pointer target for its own action.
func widgetListCell(p WidgetCardProps, item widgetmodel.Item, number int, content widget.Widget) widget.Widget {
	inset := p.Theme.Scaled(4)
	cell := widget.Container{Padding: widget.Insets{Left: inset, Right: inset}, Child: widget.Align{Vertical: .5, Child: content}}
	action := item.ActionId
	if len(item.ActionIds) > 0 {
		action = item.ActionIds[0]
	}
	return widgetItemAction(p, item.Id, item.Title, action, number, cell)
}

// WidgetItemHotkey maps a one-based position on the current page to the shortcut used on both surfaces.
func WidgetItemHotkey(number int) string {
	if number < 1 || number > 10 {
		return ""
	}
	return util.PrimaryHotkey(strconv.Itoa(number % 10))
}

// widgetItemAction gives each collection template unified single-click selection and double-click activation.
func widgetItemAction(p WidgetCardProps, itemID, title, action string, number int, content widget.Widget) widget.Widget {
	if p.Preview || action == "" {
		return content
	}
	selected := p.itemSelected(itemID)
	cardSelected := p.cardSelected()
	var shortcut string
	if p.Selected && !p.isDesktop() {
		shortcut = strings.Join(component.FormatHotkeyLabels(WidgetItemHotkey(number)), "+")
	}
	if shortcut != "" && !p.Declaration.HideShortcutBadges {
		badge := component.WoxCompactTag(shortcut, p.Theme.Text, p.Theme)
		content = widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: p.Theme.Scaled(2), Children: []widget.Widget{widget.Expanded{Child: content}, badge}}
	}
	cell := widget.Container{Radius: p.Theme.Scaled(4), Child: content}
	id := "widget-item-" + p.Instance.Id + "-" + itemID
	selectItem := func() {
		if p.OnSelectItem != nil {
			p.OnSelectItem(itemID)
		} else if p.OnSelect != nil {
			p.OnSelect()
		}
	}
	activateItem := func() {
		if p.OnActivateItem != nil {
			p.OnActivateItem(itemID, action)
		} else if p.OnAction != nil {
			p.OnAction(action)
		}
	}
	var openMenu func(ui.Point)
	if p.OnItemMenu != nil {
		openMenu = func(pos ui.Point) { p.OnItemMenu(itemID, pos) }
	} else if p.OnMenu != nil {
		openMenu = p.OnMenu
	}
	return component.Hoverable(widget.Key(id+"/hover"), false, func(hovered bool, onHoverAt func(bool, ui.Rect)) widget.Widget {
		body := cell
		if selected {
			body.Color = p.Theme.SelectionBackground
		} else if hovered {
			body.Color = p.HoverBackground
			if cardSelected {
				body.Color = component.ControlHoverColor(ui.Color{}, p.Theme.Text)
			}
		}
		onTap := selectItem
		onDoubleTap := activateItem
		if p.isDesktop() {
			onTap = activateItem
			onDoubleTap = nil
		}
		var onDragStart func()
		if p.isDesktop() {
			onDragStart = p.OnDragStart
		}
		return widget.Semantics{Key: widget.Key(id), AutomationID: id, Role: ui.AccessibilityRoleButton, Label: title, Description: shortcut, Selected: selected, Hovered: hovered,
			Actions:  []ui.AccessibilityAction{ui.AccessibilityActionActivate},
			OnAction: func(ui.AccessibilityAction, string) error { activateItem(); return nil },
			// An actionable item owns hover and selection inside the card. Passive rows keep the card highlight.
			Child: widget.Gesture{ID: id, OnTap: onTap, OnDoubleTap: onDoubleTap, OnSecondaryTapDown: openMenu, OnHoverAt: onHoverAt,
				OnDragStart: onDragStart, CoverHover: true, CoverHoverGroup: widgetCardHoverGroup, Child: body}}
	})
}
