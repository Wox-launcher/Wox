package view

import (
	"fmt"
	"strconv"
	"strings"

	widgetmodel "wox/common/widget"
	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/widgetview"
)

type WidgetCardProps struct {
	Instance                          widgetmodel.Instance
	Declaration                       widgetmodel.Declaration
	Width, Height                     float32
	Theme                             component.ControlTheme
	Background, Border                ui.Color
	Failed, Selected, Hovered         bool
	Preview                           bool
	HoverBackground, SelectedSubtitle ui.Color
	OnHover                           func(bool)
	Unavailable                       string
	Image                             func(string, float32) *ui.Image
	Chart                             func(int, float32, float32) widget.Widget
	Pages                             widgetview.Pages
	PageLabel                         string
	OnPage                            func(int)
	OnScrollPage                      func(int)
	OnAction                          func(string)
	OnSelect, OnActivate              func()
	OnMenu                            func(ui.Point)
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
	if p.Image != nil && (icon != "" || defaultIcon != "") {
		size := t.Scaled(14)
		var img *ui.Image
		if icon != "" {
			img = p.Image(icon, size)
		}
		if img == nil && defaultIcon != "" && defaultIcon != icon {
			img = p.Image(defaultIcon, size)
		}
		row = append(row, widget.Image{Source: img, Width: size, Height: size, Fit: widget.ImageFitContain})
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
	widgetCardVerticalInset = 4
	widgetCardHeaderHeight  = 18
	widgetCardContentGap    = 4
	widgetCardPagerWidth    = 18
)

// WidgetCard owns typography, spacing and interaction for every declared template.
func WidgetCard(p WidgetCardProps) widget.Widget {
	c, w, h, t := p.Instance, p.Width, p.Height, p.Theme
	background := p.Background
	if p.Selected {
		background = t.SelectionBackground
		t.Text, t.TextSecondary = t.SelectionText, p.SelectedSubtitle
		p.Theme = t
	} else if p.Hovered {
		background = p.HoverBackground
	}
	pad := t.Scaled(10)
	verticalPad := t.Scaled(widgetCardVerticalInset)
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
	if p.Declaration.HasListHeader() {
		headerTitle := string(p.Declaration.Title)
		children = append(children, p.heading(headerTitle, width, "", nil))
		if headerTitle != "" {
			title = headerTitle
		}
	}
	if s == nil || s.Validate(p.Declaration.Template) != nil {
		if p.Declaration.Template != widgetmodel.List {
			children = append(children, p.heading(title, width, "", nil))
		}
		if p.Failed {
			children = append(children, text(p.Unavailable, 13))
		} else {
			children = append(children, text("…", 20))
		}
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
				age = widget.Constrained{MaxWidth: width / 2, Child: widgetClock(c.Id+"-updated", widgetClockProps{
					format: widgetClockAge, clock: widgetmodel.Clock{Running: true, ObservedAtMs: s.UpdatedAtMs},
					size: t.Scaled(component.TailFontSize), color: t.TextSecondary,
				})}
			}
			children = append(children, p.heading(title, width, "", age), content)
			value = readings
		case widgetmodel.Charts:
			icon, spans := s.TitleIcon, s.TitleAccessory
			if len(s.ChartPages) > 0 {
				page := s.ChartPages[first]
				if page.Title != "" {
					title = page.Title
				}
				icon, spans = page.TitleIcon, page.TitleAccessory
			}
			accessory, reading := chartTitleAccessory(p, spans, width)
			value = reading
			children = append(children, p.heading(title, width, icon, accessory))
			if p.Chart != nil && end > first {
				var charts []widget.Widget
				gap := t.Scaled(4)
				chartWidth := max(1, (width-gap*float32(end-first-1))/float32(end-first))
				for i := first; i < end; i++ {
					charts = append(charts, p.Chart(i, chartWidth, bodyHeight))
				}
				children = append(children, widget.Flex{Axis: widget.Horizontal, Gap: gap, Children: charts})
			}
		case widgetmodel.Status:
			value = strings.TrimSpace(s.Status.Title + " " + s.Status.Description)
			children = append(children, p.heading(title, width, "", nil), text(s.Status.Title, 19), widget.TextBlock{Value: s.Status.Description, Width: width, MaxLines: 2, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(12)}})
		case widgetmodel.Timer:
			children = append(children, p.heading(title, width, "", nil), widgetClock(c.Id, widgetClockProps{format: widgetClockDuration, clock: *s.Timer, size: t.Scaled(24), width: width, color: t.Text}))
		case widgetmodel.List:
			if len(s.Items) == 0 {
				// A snapshot can explain an empty list independently of its declared header.
				if s.Title != "" && s.Title != string(p.Declaration.Title) {
					children = append(children, cardText(s.Title, width, t.Scaled(component.ResultSubtitleFontSize), t.TextSecondary))
					if s.Title != title {
						value = s.Title
					}
				}
				break
			}
			items := s.Items[first:end]
			children = append(children, widget.Expanded{Child: widgetListPage(p, items, width)})
			var titles []string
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
		Width: w, Height: h, Color: background, Radius: t.Scaled(8), BorderWidth: 1, BorderColor: p.Border,
		Padding: widget.Insets{Left: pad, Right: rightPad, Top: verticalPad, Bottom: verticalPad},
		Child:   content,
	}
	if p.Preview {
		return widget.Semantics{Key: widget.Key("preview-" + id), AutomationID: "preview-" + id, Role: ui.AccessibilityRoleText, Label: title, Value: value, Description: description, Child: body}
	}
	activate := p.OnActivate
	onPointer, onHover := hoverEnterOnPointerMove(p.OnHover)
	card := widget.Semantics{Key: widget.Key(id), AutomationID: id, Role: ui.AccessibilityRoleButton, Label: title, Value: value, Description: description, Selected: p.Selected, Hovered: p.Hovered,
		Actions: []ui.AccessibilityAction{ui.AccessibilityActionActivate}, OnAction: func(_ ui.AccessibilityAction, _ string) error { activate(); return nil },
		Child: widget.Gesture{ID: id + "/body", OnSecondaryTapDown: p.OnMenu, CoverHover: p.Declaration.Template != widgetmodel.List,
			OnPointer: onPointer, OnHover: onHover,
			OnTap: p.OnSelect, OnDoubleTap: activate, Child: body},
	}
	return widgetScrollPager(p, card)
}

// chartTitleAccessory keeps short readings at their intrinsic width and reserves room
// for the title on narrow cards. Accessibility retains the full reading.
func chartTitleAccessory(p WidgetCardProps, spans []widgetmodel.TextSpan, width float32) (widget.Widget, string) {
	var runs []component.RichTextRun
	var labels []string
	id := "widget-" + p.Instance.Id + "-title-accessory"
	for _, span := range spans {
		label := strings.TrimSpace(span.Text)
		if label == "" {
			continue
		}
		color := p.Theme.TextSecondary
		if !p.Selected {
			switch span.Tone {
			case widgetmodel.Positive:
				color = p.Theme.Success
			case widgetmodel.Negative:
				color = p.Theme.Error
			}
		}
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

// widgetPageDots reserve a compact pointer target around each visible dot.
func widgetPageDots(p WidgetCardProps, target float32) widget.Widget {
	var dots []widget.Widget
	count := p.Pages.Count()
	hitHeight := min(target, (p.Height-2*p.Theme.Scaled(widgetCardVerticalInset))/float32(count))
	pitch := min(p.Theme.Scaled(7), hitHeight)
	size := p.Theme.Scaled(3)
	for index := range count {
		selected := index == p.Pages.Index
		color := p.Theme.Text
		if !selected {
			color.A = uint8(float32(color.A) * .4)
		}
		// Extend the outer hit areas away from the dots so closely spaced pages remain easy to click.
		var inset widget.Insets
		if index == 0 {
			inset.Top = hitHeight - pitch
		}
		if index == count-1 {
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
func widgetListPage(p WidgetCardProps, items []widgetmodel.Item, width float32) widget.Widget {
	if len(items) == 0 {
		return widget.Container{}
	}
	t := p.Theme
	rowsPerColumn := 3
	tiles := p.Instance.Snapshot.ListLayout == widgetmodel.ListTiles
	if tiles {
		rowsPerColumn = 1
	}
	gap := t.Scaled(4)
	count := (len(items) + rowsPerColumn - 1) / rowsPerColumn
	cellWidth := max(1, (width-gap*float32(count-1))/float32(count))
	var columns []widget.Widget
	for start := 0; start < len(items); start += rowsPerColumn {
		var rows []widget.Widget
		for _, item := range items[start:min(len(items), start+rowsPerColumn)] {
			var metadata []widget.Widget
			if item.Icon != "" {
				size := t.Scaled(16)
				metadata = append(metadata, widget.Image{Source: p.Image(item.Icon, size), Width: size, Height: size})
			}
			title := item.Title
			if !tiles && item.Subtitle != "" {
				title += " · " + item.Subtitle
			}
			leading := title
			if tiles {
				leading = item.Subtitle
			}
			metadata = append(metadata, widget.Expanded{Child: cardText(leading, cellWidth, t.Scaled(12), t.Text)})
			if item.Accessory != "" {
				metadata = append(metadata, widget.TextBlock{Value: item.Accessory, Width: cellWidth / 2, ShrinkWrap: true,
					MaxLines: 1, Style: ui.TextStyle{Size: t.Scaled(11)}, Color: t.TextSecondary})
			}
			var content widget.Widget = widget.Flex{Axis: widget.Horizontal, Gap: gap, Children: metadata}
			if tiles {
				content = widget.Flex{Axis: widget.Vertical, Gap: gap, Children: []widget.Widget{content, widget.TextBlock{
					Value: title, Width: cellWidth, MaxLines: 2, Style: ui.TextStyle{Size: t.Scaled(14)}, Color: t.Text,
				}}}
			}
			rows = append(rows, widget.Expanded{Child: widgetListCell(p, item, content)})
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
func widgetListCell(p WidgetCardProps, item widgetmodel.Item, content widget.Widget) widget.Widget {
	inset := p.Theme.Scaled(4)
	cell := widget.Container{Radius: inset, Padding: widget.Insets{Left: inset, Right: inset}, Child: widget.Align{Vertical: .5, Child: content}}
	if p.Preview || item.ActionId == "" {
		return cell
	}
	id := "widget-item-" + p.Instance.Id + "-" + item.Id
	activate := func() { p.OnAction(item.ActionId) }
	return component.Hoverable(widget.Key(id+"/hover"), false, func(hovered bool, onHoverAt func(bool, ui.Rect)) widget.Widget {
		body := cell
		if hovered {
			body.Color = p.HoverBackground
			if p.Selected {
				body.Color = component.ControlHoverColor(ui.Color{}, p.Theme.Text)
			}
		}
		return widget.Semantics{Key: widget.Key(id), AutomationID: id, Role: ui.AccessibilityRoleButton, Label: item.Title, Hovered: hovered,
			Actions:  []ui.AccessibilityAction{ui.AccessibilityActionActivate},
			OnAction: func(ui.AccessibilityAction, string) error { activate(); return nil },
			Child: widget.Gesture{ID: id, OnTap: activate, OnSecondaryTapDown: p.OnMenu, OnHoverAt: onHoverAt,
				Cursor: ui.PointerCursorHand, Child: body}}
	})
}
