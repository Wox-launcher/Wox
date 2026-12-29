package view

import (
	"wox/common/icons"
	widgetmodel "wox/common/widget"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
)

const widgetThumbnailWidth = float32(104)

// Apply launcher effects only to the sample, leaving settings controls intact.
func (item WidgetManagerEntry) filteredPreview(child widget.Widget) widget.Widget {
	if item.PreviewFilter == nil {
		return child
	}
	return widget.PaintScope{Filter: item.PreviewFilter, Child: child}
}

// Catalog thumbnails illustrate widget layouts using only metadata. The parent
// decides whether a row is interactive or read-only.
func widgetCatalogThumbnail(t component.ControlTheme, card WidgetCardProps) widget.Container {
	d := card.Declaration
	width, height := t.Scaled(widgetThumbnailWidth), t.Scaled(40)
	inset := t.Scaled(6)
	innerWidth, innerHeight := width-2*inset, height-2*inset
	ink, muted := t.TextSecondary, settingsColorAlpha(t.TextSecondary, 130)
	surface := t.Surface
	if card.Appearance != nil {
		ink, muted, surface = card.Theme.Text, card.Theme.TextSecondary, card.Background
	}
	rule := func(w, h float32, color ui.Color) widget.Widget {
		return widget.Container{Width: t.Scaled(w), Height: t.Scaled(h), Radius: t.Scaled(1), Color: color}
	}
	row := func(gap float32, children ...widget.Widget) widget.Flex {
		return widget.Flex{Axis: widget.Horizontal, CrossAxisAlignment: widget.CrossAxisCenter, Gap: t.Scaled(gap), Children: children}
	}
	column := func(gap float32, children ...widget.Widget) widget.Flex {
		return widget.Flex{Axis: widget.Vertical, Gap: t.Scaled(gap), Children: children}
	}
	var body widget.Widget
	switch d.Template {
	case widgetmodel.Stats, widgetmodel.Gauges:
		metrics := d.PreviewMetrics[:min(len(d.PreviewMetrics), 2)]
		if len(metrics) == 0 {
			if d.Template == widgetmodel.Gauges {
				low, high := 0.25, 0.7
				metrics = []widgetmodel.Metric{{Fraction: &low}, {Fraction: &high}}
			} else {
				metrics = []widgetmodel.Metric{{Value: "24.8"}, {Value: "96.2"}}
			}
		}
		// Use the card's real metric layout at thumbnail scale, including fractional gauges.
		mini := t
		if mini.DensityScale <= 0 {
			mini.DensityScale = 1
		}
		mini.DensityScale *= 2.0 / 3
		mini.Text, mini.TextSecondary, mini.Accent = ink, muted, ink
		card.Theme = mini
		card.Preview = true
		body, _ = widgetMetrics(card, metrics, innerWidth, innerHeight)
	case widgetmodel.List:
		var rows []widget.Widget
		gap := float32(4)
		if d.HasListHeader() {
			var header []widget.Widget
			if d.TitleIcon != "" {
				header = append(header, rule(5, 5, muted))
			}
			if d.Title != "" {
				header = append(header, rule(28, 4, ink))
			}
			rows = append(rows, row(3, header...))
			gap = 2
		}
		for _, length := range []float32{54, 42, 49} {
			rows = append(rows, row(4, rule(5, 5, muted), rule(length, 3, ink)))
		}
		body = column(gap, rows...)
	case widgetmodel.Charts:
		header := row(4, rule(22, 3, muted), widget.Expanded{Child: widget.Container{}}, rule(16, 3, ink))
		var style woxview.ChartAppearance
		if card.ChartAppearance != nil {
			style = card.ChartAppearance("")
		}
		body = column(3, header, widget.PaintScope{Role: "Chart", Child: thumbnailSparkline(innerWidth, t.Scaled(19), ink, style)})
	case widgetmodel.Status:
		body = column(4, rule(38, 5, ink), rule(79, 3, muted), rule(55, 3, muted))
	case widgetmodel.Timer:
		body = column(2, rule(26, 3, muted), widget.Text{Value: "00:24:18", Color: ink,
			Style: ui.TextStyle{Size: t.Scaled(component.SettingsLabelFontSize), Weight: ui.FontWeightSemibold}})
	case widgetmodel.Media:
		lines := column(3, rule(24, 3, ink), rule(17, 2, muted))
		transport := row(2, component.IconGlyph(icons.ActionSkipPrevious, t.Scaled(6), muted),
			component.IconGlyph(icons.ControlPlayArrow, t.Scaled(9), ink), component.IconGlyph(icons.ActionSkipNext, t.Scaled(6), muted))
		track := row(4, rule(16, 16, muted), widget.Expanded{Child: lines}, transport)
		progress := widget.Container{Width: innerWidth, Height: t.Scaled(2), Color: t.Border, Child: rule(34, 2, ink)}
		body = column(4, track, progress)
	}
	return widget.Container{Width: width, Height: height, Padding: widget.UniformInsets(inset), Radius: t.Scaled(5), Color: surface,
		Child: widget.Align{Width: innerWidth, Height: innerHeight, Vertical: .5, Child: body}}
}

// Draw the sample in the allocated logical bounds so display scaling stays with the renderer.
func thumbnailSparkline(width, height float32, color ui.Color, style woxview.ChartAppearance) widget.Widget {
	return widget.Painter{Width: width, Height: height, Paint: func(dl *ui.DisplayList, bounds ui.Rect) {
		levels := [...]float32{5, 2, 4, 3, 7, 6, 8, 5, 6, 3, 5, 2, 4, 1, 3, 2, 4, 2}
		stroke := bounds.Height / 12
		step := bounds.Width / float32(len(levels)-1)
		if style.Color != nil || style.Width > 0 || style.Dash > 0 {
			var points [len(levels)]ui.Point
			for i, value := range levels {
				points[i] = ui.Point{X: bounds.X + float32(i)*step, Y: bounds.Y + value*bounds.Height/10}
			}
			woxview.PaintChartStroke(dl, points[:], stroke, color, style)
			return
		}
		for i := 1; i < len(levels); i++ {
			x := bounds.X + float32(i-1)*step
			y1, y2 := bounds.Y+levels[i-1]*bounds.Height/10, bounds.Y+levels[i]*bounds.Height/10
			dl.FillConvexPolygon([]ui.Point{{X: x, Y: y1}, {X: x + step, Y: y2}, {X: x + step, Y: y2 + stroke}, {X: x, Y: y1 + stroke}}, color)
		}
	}}
}
