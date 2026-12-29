package widgetview

import (
	"fmt"
	"strconv"
	"strings"

	"wox/common/icons"
	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
)

type metricPage struct {
	card          WidgetCardProps
	metrics       []widgetmodel.Metric
	width, height float32
}
type metricHover struct{ index int }

// widgetMetrics shares one ring chart between the stat values visible on a page.
func widgetMetrics(p WidgetCardProps, metrics []widgetmodel.Metric, width, height float32) (widget.Widget, string) {
	var readings []string
	for _, m := range metrics {
		parts := []string{strings.TrimSpace(m.Label + " " + metricValue(m))}
		for _, span := range m.Accessories {
			if text := strings.TrimSpace(span.Text); text != "" {
				parts = append(parts, text)
			}
		}
		readings = append(readings, strings.Join(parts, " "))
	}
	page := metricPage{p, metrics, width, height}
	var body widget.Widget
	if p.Declaration.Template == widgetmodel.Stats && len(metrics) > 1 && !p.Preview {
		first, _ := p.Pages.Range()
		body = widget.Stateful{Key: widget.Key(fmt.Sprintf("widget-stats-%s-%d", p.Instance.Id, first)), Type: (*metricHover)(nil), Widget: page, CreateState: func() widget.State { return &metricHover{index: -1} }}
	} else {
		body = page.build(-1, nil)
	}
	return body, strings.Join(readings, ", ")
}

func (*metricHover) InitState(widget.StateContext, any)            {}
func (*metricHover) DidUpdateWidget(widget.StateContext, any, any) {}
func (*metricHover) Dispose()                                      {}
func (s *metricHover) Build(ctx widget.StateContext, v any) widget.Widget {
	return v.(metricPage).build(s.index, func(index int, inside bool) {
		if !inside && s.index != index {
			return
		}
		if !inside {
			index = -1
		}
		if index != s.index {
			ctx.SetState(func() { s.index = index })
		}
	})
}

func metricValue(m widgetmodel.Metric) string {
	value := m.Value
	if value == "" && m.Fraction != nil {
		value = fmt.Sprintf("%.0f%%", min(1, max(0, *m.Fraction))*100)
	}
	return value + m.Unit
}

// build keeps reading order and the concentric ring order stable as the pointer moves.
func (page metricPage) build(hover int, onHover func(int, bool)) widget.Widget {
	p := page.card
	t := p.Theme
	gap := t.Scaled(4)
	if p.Pages.GridRows > 1 && len(page.metrics) > 2 {
		// Desktop Medium/Large cards arrange metrics in a balanced multi-row grid.
		rows := min(p.Pages.GridRows, (len(page.metrics)+1)/2)
		perRow := (len(page.metrics) + rows - 1) / rows
		rowGap := t.Scaled(8)
		rowHeight := max(1, (page.height-rowGap*float32(rows-1))/float32(rows))
		var grid []widget.Widget
		for start := 0; start < len(page.metrics); start += perRow {
			end := min(len(page.metrics), start+perRow)
			sub := metricPage{card: p, metrics: page.metrics[start:end], width: page.width, height: rowHeight}
			grid = append(grid, widget.Expanded{Child: sub.build(hover-start, func(i int, inside bool) {
				if onHover != nil {
					onHover(start+i, inside)
				}
			})})
		}
		return widget.Flex{Axis: widget.Vertical, Gap: rowGap, Children: grid}
	}
	diameter := min(t.Scaled(40), page.height, page.width/3)
	count := max(1, len(page.metrics))
	cellWidth := page.width / float32(count)
	if p.Declaration.Template == widgetmodel.Gauges && count > 1 {
		gaps := float32(count - 1)
		// Widen the gutters only when each reading can retain 128 logical units for its text and gauge.
		sparePerGap := (page.width - float32(count)*t.Scaled(128)) / gaps
		gap = min(t.Scaled(56), max(t.Scaled(16), sparePerGap))
		cellWidth = max(1, (page.width-gap*gaps)/float32(count))
	}
	colors := []string{"#ed5252", "#46ac63", "#4489d8", "#a168c5"}
	var cells []widget.Widget
	rings := widget.Stack{Width: diameter, Height: diameter}
	for i, m := range page.metrics {
		key := "metric-" + strconv.Itoa(i)
		value := metricValue(m)
		tip := m.Tooltip
		// A lone metric owns the whole card and heading via pageActions(), so only multi-metric pages use item-level selection.
		multiActionable := len(page.metrics) > 1 && len(m.ActionIds) > 0
		ip := p
		if multiActionable {
			ip = p.itemProps(m.Id)
		}
		it := ip.Theme
		it.Text = ip.paintColor("ValueColor", it.Text)
		it.TextSecondary = ip.paintColor("LabelColor", it.TextSecondary)
		ip.Theme = it
		availHeight := page.height
		if multiActionable {
			availHeight = max(1, page.height-2*it.Scaled(2))
		}
		var body widget.Widget
		if p.Declaration.Template == widgetmodel.Gauges {
			body, tip = page.gauge(ip, m, value, cellWidth, availHeight)
		} else {
			var dot widget.Widget
			if m.Fraction != nil {
				ordinal := len(rings.Children)
				color := woxview.ColorValue(colors[ordinal%len(colors)]).Resolve(it, it.Text)
				color = ip.paintColor("ProgressColor", woxview.ColorValue(m.Color.ForAppearance(it.Dark)).Resolve(it, color))
				d := diameter * (1 - .21*float32(ordinal))
				ring := component.WoxProgressIndicator(d, int(min(1, max(0, *m.Fraction))*100+.5), false, color)
				if hover >= 0 && hover != i {
					ring = widget.Opacity{Value: .35, Child: ring}
				}
				rings.Children = append(rings.Children, widget.StackChild{Child: widget.Align{Width: diameter, Height: diameter, Horizontal: .5, Vertical: .5, Child: ring}})
				if len(page.metrics) > 1 {
					dot = widget.Container{Width: it.Scaled(6), Height: it.Scaled(6), Radius: it.Scaled(3), Color: color}
				}
			}
			var line []widget.Widget
			if dot != nil {
				line = append(line, dot)
			}
			size := it.Scaled(18)
			if len(page.metrics) == 1 {
				size = it.Scaled(20)
			} else if m.Icon != "" && ip.Image != nil {
				n := it.Scaled(16)
				line = append(line, widget.Image{PaintRole: "Icon", Source: ip.itemImage(m.Icon, m.IconTint, n), Width: n, Height: n, Fit: widget.ImageFitContain})
			}
			// A compact metric has 38 logical units beneath its heading. Use
			// explicit single-line boxes so native font leading cannot push its label out.
			line = append(line, widget.Flexible{Child: widget.TextBlock{Value: value, MaxLines: 1, LineHeight: size + it.Scaled(4), AlignmentY: .5, ShrinkWrap: true, HardEllipsis: true, Color: it.Text, Style: ui.TextStyle{Size: size}}})
			if len(m.Accessories) > 0 {
				if acc, _ := widgetAccessories(ip, m.Accessories, key+"-acc", cellWidth, multiActionable && ip.itemSelected(m.Id)); acc != nil {
					line = append(line, acc)
				}
			}
			if m.IsStale {
				line = append(line, component.IconGlyph(icons.ControlClock, it.Scaled(12), it.TextSecondary))
			}
			lines := []widget.Widget{widget.Flex{Axis: widget.Horizontal, Gap: gap, CrossAxisAlignment: widget.CrossAxisCenter, Children: line}}
			if m.Label != "" {
				lines = append(lines, widget.TextBlock{Value: m.Label, Width: cellWidth, MaxLines: 1, LineHeight: it.Scaled(14), AlignmentY: .5, Color: it.TextSecondary, Style: ui.TextStyle{Size: it.Scaled(component.ResultSubtitleFontSize)}})
			}
			body = widget.Flex{Axis: widget.Vertical, Children: lines}
		}
		if multiActionable {
			insetX, insetY := it.Scaled(4), it.Scaled(2)
			body = widget.Container{Padding: widget.Insets{Left: insetX, Right: insetX, Top: insetY, Bottom: insetY}, Child: body}
			body = widgetItemAction(ip, m.Id, m.Label, m.ActionIds[0], i+1, body)
		}
		if onHover != nil && m.Fraction != nil {
			body = widget.Gesture{ID: "widget-" + p.Instance.Id + "-" + key, CoverHover: true, DeferPressToParent: true, OnHover: func(inside bool) { onHover(i, inside) }, Child: body}
		}
		cells = append(cells, widget.Expanded{Child: widgetHint(ip, key, component.TooltipProps{Message: tip, Child: body})})
	}
	if len(rings.Children) > 0 {
		cells = append(cells, rings)
	}
	return widget.Align{Width: page.width, Height: page.height, Vertical: .5, Child: widget.Flex{Axis: widget.Horizontal, Gap: gap, CrossAxisAlignment: widget.CrossAxisCenter, Children: cells}}
}

// gauge keeps optional detail in the tooltip when the gauge shows its title on the card.
func (page metricPage) gauge(p WidgetCardProps, m widgetmodel.Metric, value string, width, height float32) (widget.Widget, string) {
	t := p.Theme
	style := m.Style
	if style == "" && p.Instance.Snapshot != nil {
		style = p.Instance.Snapshot.GaugeStyle
	}
	color := p.paintColor("ProgressColor", woxview.ColorValue(m.Color.ForAppearance(t.Dark)).Resolve(t, t.Text))
	t.Border = p.paintColor("TrackColor", t.Border)
	fraction := float64(0)
	if m.Fraction != nil {
		fraction = min(1, max(0, *m.Fraction))
	}
	tip, label := m.Subtitle, m.Label
	var body widget.Widget
	if style == widgetmodel.Dial {
		t.Accent = color
		labelHeight := float32(0)
		if label != "" {
			labelHeight = t.Scaled(14)
		}
		maxArcHeight := max(1, height-labelHeight)
		d := max(1, min(width, height*1.15, maxArcHeight/.6, t.Scaled(64)))
		arcHeight := d * .6
		arc := widget.Stack{Width: d, Height: arcHeight, Children: []widget.StackChild{
			{Child: widgetDial(d, m.Fraction, t)},
			{Child: widget.Align{Width: d, Height: arcHeight, Horizontal: .5, Vertical: 1, Child: widget.TextBlock{Value: value, MaxLines: 1, LineHeight: t.Scaled(14), AlignmentY: .5, ShrinkWrap: true, HardEllipsis: true, Color: t.Text, Style: ui.TextStyle{Size: t.Scaled(11)}}}},
		}}
		dialLines := []widget.Widget{arc}
		if label != "" {
			dialLines = append(dialLines, widget.TextBlock{Value: label, MaxLines: 1, LineHeight: labelHeight, AlignmentY: .5, HardEllipsis: true, ShrinkWrap: true, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(11)}})
		}
		body = widget.Flex{Axis: widget.Vertical, CrossAxisAlignment: widget.CrossAxisCenter, Children: dialLines}
	} else {
		grouped := len(page.metrics) > 1
		d := min(t.Scaled(32), height, width/3)
		if grouped {
			d = min(d, t.Scaled(24))
		}
		ring := component.WoxProgressIndicator(d, int(fraction*100+.5), false, color)
		if m.Icon != "" && p.Image != nil {
			n := d / 2
			ring = widget.Stack{Width: d, Height: d, Children: []widget.StackChild{{Child: ring}, {Child: widget.Align{Width: d, Height: d, Horizontal: .5, Vertical: .5, Child: widget.Image{PaintRole: "Icon", Source: p.itemImage(m.Icon, m.IconTint, n), Width: n, Height: n, Fit: widget.ImageFitContain}}}}}
			if value != "" || m.Subtitle != "" {
				label, tip = m.Subtitle, m.Label
			}
		}
		// Compact gauge cards share the same 38 logical unit body beneath their heading,
		// so pin single-line heights to avoid overflow under taller native font leading.
		var lines []widget.Widget
		if value != "" {
			lines = append(lines, widget.TextBlock{Value: value, Width: width, MaxLines: 1, LineHeight: t.Scaled(20), AlignmentY: .5, Color: t.Text, Style: ui.TextStyle{Size: t.Scaled(16)}})
		}
		if label != "" {
			lines = append(lines, widget.TextBlock{Value: label, HardEllipsis: grouped, MaxLines: 1, LineHeight: t.Scaled(14), AlignmentY: .5, Color: t.TextSecondary, Style: ui.TextStyle{Size: t.Scaled(11)}})
		}
		text := widget.Expanded{Child: widget.Flex{Axis: widget.Vertical, Children: lines}}
		body = widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(4), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{text, ring}}
	}
	if m.IsStale {
		body = widget.Opacity{Value: .55, Child: body}
	}
	return body, strings.TrimSpace(tip + "\n" + m.Tooltip)
}
