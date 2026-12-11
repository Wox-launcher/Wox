package view

import (
	"fmt"
	"strings"

	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// widgetMetrics centers the visible readings within the space below the card header.
func widgetMetrics(p WidgetCardProps, metrics []widgetmodel.Metric, width, height float32) (widget.Widget, string) {
	t := p.Theme
	// A partial last page keeps the same reading size as the rest of the collection.
	single := len(metrics) == 1 && p.Pages.Count() == 1
	gap := t.Scaled(6)
	cellWidth := (width - gap*float32(len(metrics)-1)) / float32(max(1, len(metrics)))
	var row []widget.Widget
	var readings []string
	for _, m := range metrics {
		value := m.Value
		if value == "" && m.Fraction != nil {
			value = fmt.Sprintf("%.0f%%", *m.Fraction*100)
		}
		value += m.Unit
		readings = append(readings, strings.TrimSpace(m.Label+" "+value))
		size := t.Scaled(18)
		if single {
			size = t.Scaled(20)
		}
		lines := []widget.Widget{widget.TextBlock{Value: value, Width: cellWidth, MaxLines: 1,
			Style: ui.TextStyle{Size: size}, LineHeight: t.Scaled(22), Color: t.Text}}
		if m.Label != "" {
			lines = append(lines, widget.TextBlock{Value: m.Label, Width: cellWidth, MaxLines: 1,
				Style: ui.TextStyle{Size: t.Scaled(11)}, LineHeight: t.Scaled(14), Color: t.TextSecondary})
		}
		cell := []widget.Widget{widget.Expanded{Child: widget.Flex{Axis: widget.Vertical, Children: lines}}}
		if m.Fraction != nil {
			diameter := t.Scaled(22)
			if single {
				diameter = min(t.Scaled(40), height)
			} else if cellWidth < t.Scaled(86) {
				diameter = t.Scaled(14)
			}
			var graphic widget.Widget
			if p.Declaration.Template == widgetmodel.Gauges && m.Style == widgetmodel.Dial {
				graphic = widgetDial(diameter, *m.Fraction, t)
			} else {
				graphic = component.WoxProgressIndicator(diameter, int(*m.Fraction*100+.5), false, t.Text)
			}
			cell = append(cell, graphic)
		}
		row = append(row, widget.Expanded{Child: widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(4), CrossAxisAlignment: widget.CrossAxisCenter, Children: cell}})
	}
	content := widget.Flex{Axis: widget.Horizontal, Gap: gap, CrossAxisAlignment: widget.CrossAxisCenter, Children: row}
	return widget.Align{Width: width, Height: height, Vertical: .5, Child: content}, strings.Join(readings, ", ")
}
