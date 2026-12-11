package widget

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTemplatePayloads(t *testing.T) {
	for _, tc := range []struct {
		kind  Template
		input string
	}{
		{Stats, `{"Stats":[{"Value":"72","Unit":" °F"}]}`}, {Gauges, `{"Gauges":[{"Fraction":0.25}]}`}, {Charts, `{"Chart":{"type":"pie-chart","props":{"values":[1,3]}}}`},
		{List, `{"Items":[]}`}, {Status, `{"Status":{"Title":"Online"}}`}, {Timer, `{"Timer":{"DurationMs":90000,"Countdown":true}}`}, {Media, `{"Media":{"Title":"Track","Position":{"ElapsedMs":6000}}}`},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			var s Snapshot
			if err := json.Unmarshal([]byte(tc.input), &s); err != nil {
				t.Fatal(err)
			}
			s.InstanceId = "instance"
			if err := s.Validate(tc.kind); err != nil {
				t.Fatal(err)
			}
			data, _ := json.Marshal(s)
			var restored Snapshot
			if err := json.Unmarshal(data, &restored); err != nil {
				t.Fatal(err)
			}
			if err := restored.Validate(tc.kind); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestWidgetClockUsesObservationTime(t *testing.T) {
	clock := Clock{ElapsedMs: 2000, ObservedAtMs: 1000, DurationMs: 10000, Running: true}
	if got := clock.Elapsed(time.UnixMilli(4000)); got != 5000 {
		t.Fatalf("playing position = %d", got)
	}
	clock.Running = false
	if got := clock.Elapsed(time.UnixMilli(50000)); got != 2000 {
		t.Fatalf("paused position = %d", got)
	}
	clock.Running = true
	if got := clock.Elapsed(time.UnixMilli(50000)); got != 10000 {
		t.Fatalf("finished position = %d", got)
	}
}

func TestWidgetSnapshotChartCollection(t *testing.T) {
	var s Snapshot
	if err := json.Unmarshal([]byte(`{"InstanceId":"card","Chart":{"type":"pie-chart","props":{}},"Charts":[{"type":"line-chart","props":{"values":[2]}},{"type":"bar-chart","props":{"values":[4]}}]}`), &s); err != nil {
		t.Fatal(err)
	}
	if err := s.Validate(Charts); err != nil || len(s.ChartItems()) != 2 || s.ChartItems()[1].Type != BarChart {
		t.Fatalf("chart collection %v: %v", s.ChartItems(), err)
	}
	s.Charts[1].Type = "unknown"
	if s.Validate(Charts) == nil {
		t.Fatal("invalid chart on a later page was accepted")
	}
	s.Charts = nil
	if err := s.Validate(Charts); err != nil || s.ChartItems()[0].Type != PieChart {
		t.Fatalf("legacy chart %v: %v", s.ChartItems(), err)
	}
	s.ChartPages = []ChartPage{{Chart: Chart{Type: BarChart, Props: json.RawMessage(`{"values":[42]}`)}, ActionId: "open"}}
	if s.Validate(Charts) == nil {
		t.Fatal("unknown chart page action was accepted")
	}
	s.Actions = []Action{{Id: "open", Title: "Open details"}}
	if err := s.Validate(Charts); err != nil || s.ChartItems()[0].Type != BarChart {
		t.Fatalf("explicit chart page %v: %v", s.ChartItems(), err)
	}
}
