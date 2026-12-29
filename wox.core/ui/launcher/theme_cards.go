package launcher

import (
	"wox/common"
	model "wox/common/widget"
	"wox/ui/launcher/view"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

func v3Color(values map[string]any, key string, fallback ui.Color) ui.Color {
	s, ok := values[key].(string)
	if !ok {
		return fallback
	}
	return parseThemeColor(s, fallback)
}

// Preserve provider colors until the theme explicitly names a property.
func applyV3Card(v *common.ThemeV3, p *view.WidgetCardProps) {
	if v == nil {
		return
	}
	states := []string{}
	if p.Hovered {
		states = append(states, "Hover")
	}
	if p.Selected {
		states = append(states, "Active")
		if p.Hovered {
			states = append(states, "ActiveHover")
		}
		states = append(states, "Focus")
	}
	id, wid := p.Instance.PluginId, p.Instance.WidgetId
	if p.Failed {
		states = []string{"Disabled"}
	}
	names := map[model.Template]string{model.Stats: "WidgetStats", model.Gauges: "WidgetGauges", model.Charts: "WidgetCharts", model.List: "WidgetList", model.Status: "WidgetStatus", model.Timer: "WidgetTimer", model.Media: "WidgetMedia"}
	groups := []string{"Widget", names[p.Declaration.Template]}
	type cardPaints map[string]map[string]any
	paints := cardPaints{}
	for _, semantic := range []string{"", "Positive", "Negative", "Neutral"} {
		active := states
		if semantic != "" {
			active = append([]string{semantic}, states...)
		}
		paints[semantic] = v.ComponentGroupsFor(groups, id, wid, active...)
	}
	p.Appearance = func(key, semantic string, fallback ui.Color) ui.Color {
		return v3Color(paints[semantic], key, fallback)
	}
	if n, ok := paints[""]["CoverRadius"].(float64); ok {
		radius := p.Theme.Scaled(float32(n))
		p.CoverRadius = &radius
	}
	{
		fields := paints[""]
		p.Background = v3Color(fields, "BackgroundColor", p.Background)
		p.Border = v3Color(fields, "BorderColor", p.Border)
		p.Theme.Text = v3Color(fields, "TitleColor", p.Theme.Text)
		p.Theme.Text = v3Color(fields, "TextColor", p.Theme.Text)
		p.Theme.TextSecondary = v3Color(fields, "SubTitleColor", p.Theme.TextSecondary)
		p.Theme.Accent = v3Color(fields, "AccentColor", p.Theme.Accent)
		p.Theme.Success = v3Color(fields, "SuccessColor", p.Theme.Success)
		p.Theme.Error = v3Color(fields, "ErrorColor", p.Theme.Error)
		p.Theme.Focus = v3Color(fields, "FocusRingColor", p.Theme.Focus)
	}
	p.ChartAppearance = func(token string) woxview.ChartAppearance {
		semantic := "Neutral"
		switch token {
		case "$success":
			semantic = "Positive"
		case "$error":
			semantic = "Negative"
		case "$neutral":
			semantic = "Neutral"
		default:
			semantic = ""
		}
		active := states
		if semantic != "" {
			active = append([]string{semantic}, states...)
		}
		fields := v.ComponentsFor("WidgetCharts", id, wid, active...)
		var style woxview.ChartAppearance
		if _, ok := fields["LineColor"]; ok {
			c := v3Color(fields, "LineColor", ui.Color{})
			style.Color = &c
		}
		if _, ok := fields["FillColor"]; ok {
			c := v3Color(fields, "FillColor", ui.Color{})
			style.Fill = &c
		}
		if width, ok := fields["LineWidth"].(float64); ok {
			style.Width = float32(width)
		}
		switch fields["LineStyle"] {
		case "Dashed":
			style.Dash = 6
			style.Gap = 4
		case "Dotted":
			style.Dash = 1
			style.Gap = 3
		}
		return style
	}
}

// Resolve the same state precedence for list rows and grid tiles.
func resultThemeColors(profile *common.ThemeV3, pluginID string, hovered, active bool) (title, subtitle, background *ui.Color) {
	if profile == nil {
		return
	}
	var states []string
	if hovered {
		states = append(states, "Hover")
	}
	if active {
		states = append(states, "Active")
		if hovered {
			states = append(states, "ActiveHover")
		}
	}
	style := profile.ComponentsFor("ResultItem", pluginID, "", states...)
	color := func(key string) *ui.Color { value, _ := style[key].(string); return optionalThemeColor(value) }
	return color("TitleColor"), color("SubTitleColor"), color("BackgroundColor")
}
