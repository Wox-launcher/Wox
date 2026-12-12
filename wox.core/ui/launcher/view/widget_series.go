package view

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

// widgetChartPage preserves legacy shared headers while allowing each chart its own title, readings and actions.
func widgetChartPage(p WidgetCardProps, charts []widgetmodel.Chart, title string, width, bodyHeight, headingInset float32) ([]widget.Widget, string, string) {
	var children []widget.Widget
	var value string
	t, s := p.Theme, p.Instance.Snapshot
	first, end := p.Pages.Range()
	icon, spans := s.TitleIcon, s.TitleAccessory
	if len(s.ChartPages) > 0 {
		page := s.ChartPages[first]
		if page.Title != "" {
			title = page.Title
		}
		icon, spans = page.TitleIcon, page.TitleAccessory
	}
	heading := func(props WidgetCardProps, title string, width float32, icon string, acc widget.Widget) widget.Widget {
		header := props.heading(title, max(1, width-2*headingInset), icon, acc)
		if headingInset == 0 {
			return header
		}
		return widget.Container{Width: width, Padding: widget.Insets{Left: headingInset, Right: headingInset}, Child: header}
	}
	perItem := false
	for _, c := range charts[first:end] {
		if c.Title != "" || len(c.Accessories) > 0 {
			perItem = true
			break
		}
	}
	if !perItem {
		accessory, reading := widgetTitleAccessory(p, spans, width)
		value = reading
		children = append(children, heading(p, title, width, icon, accessory))
	}
	if end > first {
		var cells []widget.Widget
		gap := t.Scaled(4)
		cellW := max(1, (width-gap*float32(end-first-1))/float32(end-first))
		// A lone chart on the page owns the whole card via pageActions(), so only multi-chart pages use item-level selection.
		itemInteractive := end-first > 1
		for i := first; i < end; i++ {
			ch := charts[i]
			ids := s.ItemActions(widgetmodel.Charts, i)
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
			var body widget.Widget = widget.Container{Width: cellW, Height: bodyHeight}
			if ch.Series != nil {
				body = widgetSeries(ip, ch.Series, cellW, bodyHeight)
			} else if ip.Chart != nil {
				body = ip.Chart(i, cellW, bodyHeight)
			}
			if perItem {
				itemTitle := ch.Title
				if itemTitle == "" {
					itemTitle = title
				}
				acc, reading := widgetAccessories(ip, ch.Accessories, "chart-"+strconv.Itoa(i), cellW, selectedColors)
				value = strings.TrimSpace(value + " " + itemTitle + " " + reading)
				itemProps := ip
				itemProps.Declaration.Icon = ""
				body = widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(widgetCardContentGap), Children: []widget.Widget{heading(itemProps, itemTitle, cellW, "", acc), body}}
			}
			if itemInteractive && len(ids) > 0 {
				body = widgetItemAction(ip, key, cmp.Or(ch.Title, title), ids[0], i-first+1, body)
			}
			cells = append(cells, widget.Container{Width: cellW, Child: body})
		}
		children = append(children, widget.Flex{Axis: widget.Horizontal, Gap: gap, Children: cells})
	}
	return children, title, value
}
