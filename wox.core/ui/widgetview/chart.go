// Package widgetview prepares plugin widget charts and pages for rendering.
package widgetview

import (
	"encoding/json"
	"fmt"
	"wox/common/widget"
	"wox/ui/woxview"
)

// ParseChart accepts chart-specific data and options. The host owns container styling,
// input, and layout, so common WoxView interaction and composition props are excluded.
func ParseChart(chart *widget.Chart) (*woxview.Tree, error) {
	if chart == nil {
		return nil, fmt.Errorf("missing chart")
	}
	switch chart.Type {
	case widget.LineChart, widget.BarChart, widget.ScatterChart, widget.PieChart:
	default:
		return nil, fmt.Errorf("unknown chart type %q", chart.Type)
	}
	var props map[string]json.RawMessage
	if err := json.Unmarshal(chart.Props, &props); err != nil {
		return nil, err
	}
	for key := range props {
		switch key {
		case "values", "points", "pointLabels", "pointRadii", "label", "chart":
		case "style":
			// Plugins may color a series, while the card retains control of its geometry.
			var style map[string]json.RawMessage
			if err := json.Unmarshal(props[key], &style); err != nil {
				return nil, err
			}
			for field := range style {
				if field != "color" {
					return nil, fmt.Errorf("unsupported widget chart style %q", field)
				}
			}
		default:
			return nil, fmt.Errorf("unsupported widget chart property %q", key)
		}
	}
	data, err := json.Marshal(struct {
		Version int            `json:"version"`
		Root    map[string]any `json:"root"`
	}{woxview.SchemaVersion, map[string]any{"type": chart.Type, "props": chart.Props}})
	if err != nil {
		return nil, err
	}
	return woxview.Parse(data)
}
