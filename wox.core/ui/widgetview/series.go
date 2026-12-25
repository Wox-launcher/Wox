package widgetview

import (
	"cmp"
	"math"
	"strconv"
	"strings"
	widgetmodel "wox/common/widget"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
)

// widgetSeries draws normalized timestamped or evenly spaced readings, clipping segments at the time window.
func widgetSeries(p WidgetCardProps, series *widgetmodel.LineSeries, width, height float32) widget.Widget {
	s := series
	points := s.Points
	if points == nil {
		points = make([]widgetmodel.TimedPoint, len(s.Values))
		for i, v := range s.Values {
			points[i] = widgetmodel.TimedPoint{Time: int64(i), Value: v}
		}
	}
	return widget.Painter{Width: width, Height: height, Paint: func(dl *ui.DisplayList, b ui.Rect) {
		if len(points) < 2 || b.Width <= 0 || b.Height <= 0 {
			return
		}
		left, right := float64(points[0].Time), float64(points[len(points)-1].Time)
		if s.Points != nil {
			if s.Start != nil {
				left = float64(*s.Start)
			}
			if s.End != nil {
				right = float64(*s.End)
			}
		}
		if right <= left {
			return
		}
		low, high := math.Inf(1), math.Inf(-1)
		for _, pt := range points {
			if pt.Value != nil {
				low = min(low, *pt.Value)
				high = max(high, *pt.Value)
			}
		}
		if low > high {
			return
		}
		if s.ReferenceLine != nil {
			low = min(low, *s.ReferenceLine)
			high = max(high, *s.ReferenceLine)
		}
		if s.Min != nil {
			low = *s.Min
			high = max(low, high)
		}
		if s.Max != nil {
			high = *s.Max
			low = min(low, high)
		}
		y := func(v float64) float32 {
			if high == low {
				if s.Min != nil {
					return b.Y + b.Height
				}
				if s.Max != nil {
					return b.Y
				}
				return b.Y + b.Height/2
			}
			v = min(high, max(low, v))
			span := high - low
			ratio := (v - low) / span
			if math.IsInf(span, 0) {
				ratio = (v/2 - low/2) / (high/2 - low/2)
			}
			return b.Y + b.Height*float32(1-ratio)
		}
		dl.PushClipRect(b)
		defer dl.PopClipRect()
		if s.ReferenceLine != nil && *s.ReferenceLine >= low && *s.ReferenceLine <= high {
			dash := p.Theme.Scaled(3)
			for x := b.X; x < b.X+b.Width; x += 2 * dash {
				dl.FillRect(ui.Rect{X: x, Y: y(*s.ReferenceLine), Width: dash, Height: p.Theme.Scaled(1)}, p.Theme.Border)
			}
		}
		color := woxview.ColorValue(s.Color.ForAppearance(p.Theme.Dark)).Resolve(p.Theme, p.Theme.TextSecondary)
		radius := p.Theme.Scaled(1)
		var run []ui.Point
		flushRun := func() {
			if len(run) < 2 {
				run = run[:0]
				return
			}
			pts := woxview.DecimateMonotonicLinePoints(run, b.Width)
			for j := 1; j < len(pts); j++ {
				start, end := pts[j-1], pts[j]
				dx, dy := end.X-start.X, end.Y-start.Y
				length := float32(math.Hypot(float64(dx), float64(dy)))
				if length == 0 {
					continue
				}
				nx, ny := -dy/length*radius, dx/length*radius
				dl.FillConvexPolygon([]ui.Point{{X: start.X + nx, Y: start.Y + ny}, {X: end.X + nx, Y: end.Y + ny}, {X: end.X - nx, Y: end.Y - ny}, {X: start.X - nx, Y: start.Y - ny}}, color)
			}
			run = run[:0]
		}
		for i := 1; i < len(points); i++ {
			a, z := points[i-1], points[i]
			if a.Value == nil || z.Value == nil {
				flushRun()
				continue
			}
			x0, x1 := float64(a.Time), float64(z.Time)
			if x1 < left || x0 > right {
				flushRun()
				continue
			}
			y0, y1 := float64(y(*a.Value)), float64(y(*z.Value))
			if x1 > x0 {
				slope := (y1 - y0) / (x1 - x0)
				if x0 < left {
					y0 += slope * (left - x0)
					x0 = left
				}
				if x1 > right {
					y1 -= slope * (x1 - right)
					x1 = right
				}
			}
			start := ui.Point{X: b.X + b.Width*float32((x0-left)/(right-left)), Y: float32(y0)}
			end := ui.Point{X: b.X + b.Width*float32((x1-left)/(right-left)), Y: float32(y1)}
			if len(run) == 0 {
				run = append(run, start, end)
			} else if run[len(run)-1] == start {
				run = append(run, end)
			} else {
				flushRun()
				run = append(run, start, end)
			}
		}
		flushRun()
	}}
}

type widgetChartPageConfig struct {
	props        WidgetCardProps
	charts       []widgetmodel.Chart
	title        string
	icon         string
	spans        []widgetmodel.TextSpan
	width        float32
	bodyHeight   float32
	headingInset float32
	first        int
	end          int
	perItem      bool
}

type widgetChartPageState struct {
	hoveredIndex int
	hover        *woxview.ChartHover
}

func (s *widgetChartPageState) InitState(_ widget.StateContext, _ any) { s.hoveredIndex = -1 }

func (s *widgetChartPageState) DidUpdateWidget(_ widget.StateContext, old, next any) {
	prev, curr := old.(widgetChartPageConfig), next.(widgetChartPageConfig)
	if prev.first != curr.first || prev.end != curr.end || curr.props.Preview || s.hoveredIndex < curr.first || s.hoveredIndex >= curr.end {
		s.hoveredIndex = -1
		s.hover = nil
	}
}

func (s *widgetChartPageState) Dispose() {}

func (s *widgetChartPageState) Build(ctx widget.StateContext, value any) widget.Widget {
	cfg := value.(widgetChartPageConfig)
	p, charts, title := cfg.props, cfg.charts, cfg.title
	width, bodyHeight, headingInset := cfg.width, cfg.bodyHeight, cfg.headingInset
	first, end, perItem := cfg.first, cfg.end, cfg.perItem
	t, st := p.Theme, p.Instance.Snapshot

	heading := func(props WidgetCardProps, headingTitle string, headingWidth float32, headingIcon string, acc widget.Widget) widget.Widget {
		header := props.heading(headingTitle, max(1, headingWidth-2*headingInset), headingIcon, acc)
		if headingInset == 0 {
			return header
		}
		return widget.Container{Width: headingWidth, Padding: widget.Insets{Left: headingInset, Right: headingInset}, Child: header}
	}

	var children []widget.Widget
	if !perItem {
		activeSpans := cfg.spans
		if s.hover != nil && s.hoveredIndex >= first && s.hoveredIndex < end {
			if hoverSpans := widgetChartHoverSpans(s.hover); len(hoverSpans) > 0 {
				activeSpans = hoverSpans
			}
		}
		accessory, _ := widgetTitleAccessory(p, activeSpans, width)
		children = append(children, heading(p, title, width, cfg.icon, accessory))
	}
	if end > first {
		var cells []widget.Widget
		gap := t.Scaled(4)
		stackVertical := p.Pages.GridRows > 1 && end-first > 1
		cellW := max(1, (width-gap*float32(end-first-1))/float32(end-first))
		cellH := bodyHeight
		if stackVertical {
			cellW = width
			cellH = max(1, (bodyHeight-gap*float32(end-first-1))/float32(end-first))
		}
		// A lone chart on the page owns the whole card via pageActions(), so only multi-chart pages use item-level selection.
		itemInteractive := end-first > 1
		for i := first; i < end; i++ {
			ch := charts[i]
			ids := st.ItemActions(widgetmodel.Charts, i)
			key := ch.Id
			if key == "" && len(ids) > 0 {
				key = ids[0]
			}
			ip := p
			selectedColors := p.cardSelected()
			if itemInteractive && len(ids) > 0 {
				ip = p.itemProps(key)
				selectedColors = selectedColors || p.itemSelected(key)
			}
			var body widget.Widget = widget.Container{Width: cellW, Height: cellH}
			if ch.Series != nil {
				body = widgetSeries(ip, ch.Series, cellW, cellH)
			} else if ip.Chart != nil {
				var onHover func(*woxview.ChartHover)
				if !p.Preview {
					idx := i
					onHover = func(hover *woxview.ChartHover) {
						ctx.SetState(func() {
							if hover == nil {
								if s.hoveredIndex == idx {
									s.hoveredIndex = -1
									s.hover = nil
								}
								return
							}
							copy := *hover
							s.hoveredIndex = idx
							s.hover = &copy
						})
					}
				}
				body = ip.Chart(i, cellW, cellH, onHover)
			}
			if perItem {
				itemTitle := ch.Title
				if itemTitle == "" {
					itemTitle = title
				}
				activeSpans := ch.Accessories
				if s.hover != nil && s.hoveredIndex == i {
					if hoverSpans := widgetChartHoverSpans(s.hover); len(hoverSpans) > 0 {
						activeSpans = hoverSpans
					}
				}
				acc, _ := widgetAccessories(ip, activeSpans, "chart-"+strconv.Itoa(i), cellW, selectedColors)
				itemProps := ip
				itemProps.Declaration.Icon = ""
				body = widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(widgetCardContentGap), Children: []widget.Widget{heading(itemProps, itemTitle, cellW, "", acc), body}}
			}
			if itemInteractive && len(ids) > 0 {
				body = widgetItemAction(ip, key, cmp.Or(ch.Title, title), ids[0], i-first+1, body)
			}
			cells = append(cells, widget.Container{Width: cellW, Child: body})
		}
		axis := widget.Horizontal
		if stackVertical {
			axis = widget.Vertical
		}
		children = append(children, widget.Flex{Axis: axis, Gap: gap, Children: cells})
	}
	return widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(widgetCardContentGap), Children: children}
}

func widgetChartHoverSpans(hover *woxview.ChartHover) []widgetmodel.TextSpan {
	if hover == nil {
		return nil
	}
	pt := strings.TrimSpace(hover.PointLabel)
	val := strings.TrimSpace(hover.Label)
	switch {
	case pt != "" && val != "":
		return []widgetmodel.TextSpan{
			{Text: pt, Color: widgetmodel.Color{Value: "$textSecondary"}},
			{Text: "·", Color: widgetmodel.Color{Value: "$textSecondary"}},
			{Text: val, Color: widgetmodel.Color{Value: "$text"}},
		}
	case val != "":
		return []widgetmodel.TextSpan{{Text: val, Color: widgetmodel.Color{Value: "$text"}}}
	case pt != "":
		return []widgetmodel.TextSpan{{Text: pt, Color: widgetmodel.Color{Value: "$textSecondary"}}}
	default:
		return nil
	}
}

func widgetSpanReading(spans []widgetmodel.TextSpan) string {
	var labels []string
	for _, span := range spans {
		if text := strings.TrimSpace(span.Text); text != "" {
			labels = append(labels, text)
		}
	}
	return strings.Join(labels, " ")
}

// ChartHeading keeps the card, its accessible reading and the settings editor on the same chart page.
func ChartHeading(s *widgetmodel.Snapshot, first int, title string) (string, string, []widgetmodel.TextSpan) {
	if first >= 0 && first < len(s.ChartPages) {
		page := s.ChartPages[first]
		return cmp.Or(page.Title, title), page.TitleIcon, page.TitleAccessory
	}
	return title, s.TitleIcon, s.TitleAccessory
}

// widgetChartPage preserves legacy shared headers while allowing each chart its own title, readings and actions.
func widgetChartPage(p WidgetCardProps, charts []widgetmodel.Chart, title string, width, bodyHeight, headingInset float32) ([]widget.Widget, string, string) {
	s := p.Instance.Snapshot
	first, end := p.Pages.Range()
	title, icon, spans := ChartHeading(s, first, title)
	perItem := false
	for _, c := range charts[first:end] {
		if c.Title != "" || len(c.Accessories) > 0 {
			perItem = true
			break
		}
	}
	var value string
	if !perItem {
		value = widgetSpanReading(spans)
	} else {
		for i := first; i < end; i++ {
			ch := charts[i]
			itemTitle := ch.Title
			if itemTitle == "" {
				itemTitle = title
			}
			reading := widgetSpanReading(ch.Accessories)
			value = strings.TrimSpace(value + " " + itemTitle + " " + reading)
		}
	}
	cfg := widgetChartPageConfig{
		props: p, charts: charts, title: title, icon: icon, spans: spans,
		width: width, bodyHeight: bodyHeight, headingInset: headingInset,
		first: first, end: end, perItem: perItem,
	}
	return []widget.Widget{widget.Stateful{
		Key:         widget.Key("widget-chart-page-" + p.Instance.Id),
		Type:        (*widgetChartPageState)(nil),
		Widget:      cfg,
		CreateState: func() widget.State { return &widgetChartPageState{hoveredIndex: -1} },
	}}, title, value
}
