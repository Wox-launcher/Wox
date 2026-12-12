package widgetview

import (
	"encoding/json"
	"testing"
	"wox/common/widget"
)

func TestChartContracts(t *testing.T) {
	for _, tc := range []struct {
		kind, props string
		valid       bool
	}{
		{"line-chart", `{"values":[2,5]}`, true}, {"bar-chart", `{"values":[2,5]}`, true}, {"scatter-chart", `{"points":[{"x":2,"y":5}]}`, true},
		{"pie-chart", `{"values":[4,6],"chart":{"innerRadius":0.6}}`, true},
		{"line-chart", `{"values":[5,2],"style":{"color":"$error"},"chart":{"lineWidth":1,"fill":true}}`, true},
		{"bar-chart", `{"values":[3,7],"style":{"color":{"light":"#136041","dark":"#42db9d"}}}`, true},
		{"line-chart", `{"values":[2,5],"style":{"color":"invalid"}}`, false},
		{"line-chart", `{"values":[2,5],"style":{"color":"$success","height":999}}`, false},
		{"pie-chart", `{"values":[-5]}`, false}, {"line-chart", `{"values":[1],"style":{"width":999}}`, false}, {"button", `{}`, false},
	} {
		if _, err := ParseChart(&widget.Chart{Type: widget.ChartType(tc.kind), Props: json.RawMessage(tc.props)}); (err == nil) != tc.valid {
			t.Fatalf("chart %s %s: %v", tc.kind, tc.props, err)
		}
	}
}
