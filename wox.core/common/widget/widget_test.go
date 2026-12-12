package widget

import (
	"encoding/json"
	"math"
	"slices"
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

func TestWidgetClockAbsoluteReadings(t *testing.T) {
	for _, tc := range []struct {
		clock            Clock
		running          bool
		elapsed, display int64
	}{
		{Clock{StartedAtMs: 1000}, true, 3000, 3000},
		{Clock{StartedAtMs: 1000, DurationMs: 2500}, true, 2500, 2500},
		{Clock{StartedAtMs: 1000, PausedAtMs: 2500}, false, 1500, 1500},
		{Clock{EndsAtMs: 6000, DurationMs: 3500}, true, 1500, 2000},
		{Clock{EndsAtMs: 3000, DurationMs: 1800}, true, 1800, 0},
		{Clock{EndsAtMs: 6000, StartedAtMs: 1000, PausedAtMs: 3500, DurationMs: 3500}, false, 1000, 2500},
	} {
		now := time.UnixMilli(4000)
		elapsed, display := tc.clock.Reading(now)
		if running := tc.clock.IsRunning(); running != tc.running || elapsed != tc.elapsed || display != tc.display || tc.clock.Elapsed(now) != elapsed {
			t.Errorf("%+v: running=%v, elapsed=%d, display=%d", tc.clock, running, elapsed, display)
		}
	}
}

func TestWidgetSnapshotRejectsInvalidFractionsAndHandlesMissingItems(t *testing.T) {
	nan := math.NaN()
	s := Snapshot{InstanceId: "load", Gauges: []Metric{{Fraction: &nan}}}
	if s.Validate(Gauges) == nil {
		t.Fatal("accepted a NaN gauge fraction")
	}
	for _, kind := range []Template{Stats, Gauges, Charts, List} {
		for _, index := range []int{-1, 1} {
			if actions := s.ItemActions(kind, index); len(actions) != 0 {
				t.Fatalf("%s[%d] has unexpected actions %v", kind, index, actions)
			}
		}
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

// Empty is a successful payload that may retain actions; invalid or unrelated data cannot masquerade as empty.
func TestWidgetEmptyStatesAndScopedActions(t *testing.T) {
	for _, kind := range []Template{Stats, Gauges, Charts, List, Timer, Media} {
		s := Snapshot{InstanceId: "instance", EmptyState: &EmptyState{Title: "No sessions", Subtitle: "Start one", Icon: "relative:empty.svg", IconTint: Color{Value: "$textSecondary"}}, Actions: []Action{{Id: "start", Title: "Start"}}, CardActionIds: []string{"start"}}
		if err := s.Validate(kind); err != nil || !s.Empty(kind) {
			t.Fatalf("%s empty: %v", kind, err)
		}
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatalf("%s marshal: %v", kind, err)
		}
		var roundTrip Snapshot
		if err := json.Unmarshal(raw, &roundTrip); err != nil {
			t.Fatalf("%s unmarshal: %v", kind, err)
		}
		if roundTrip.EmptyState == nil || roundTrip.EmptyState.Icon != "relative:empty.svg" || roundTrip.EmptyState.IconTint != (Color{Value: "$textSecondary"}) {
			t.Fatalf("%s empty state icon round-trip: %+v", kind, roundTrip.EmptyState)
		}
		if s.Validate(Status) == nil {
			t.Fatal("status accepted an empty state")
		}
		s.Error = "offline"
		if s.Validate(kind) == nil {
			t.Fatalf("%s error accepted as empty", kind)
		}
	}
	clock := Snapshot{InstanceId: "a", Timer: &Clock{EndsAtMs: 10000, PausedAtMs: 5000}, EmptyState: &EmptyState{Title: "Ready"}}
	if err := clock.Validate(Timer); err != nil || clock.Empty(Timer) || clock.Validate(Charts) == nil {
		t.Fatalf("active timer: %v", err)
	}
	list := Snapshot{InstanceId: "a", Items: []Item{{Title: "Read only"}, {Title: "Another"}, {Id: "issue", Title: "Issue", ActionIds: []string{"open", "copy"}}}, Actions: []Action{{Id: "open", Title: "Open"}, {Id: "copy", Title: "Copy"}}, CardActionIds: []string{}}
	data, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	var restored Snapshot
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if err := restored.Validate(List); err != nil || restored.CardActionIds == nil {
		t.Fatalf("restored action scope: %v %s", err, data)
	}
	list.Items[2].Id = ""
	if list.Validate(List) == nil {
		t.Fatal("actionable item without a stable ID accepted")
	}
}

func TestSnapshotItemID(t *testing.T) {
	stats := Snapshot{Stats: []Metric{{Id: "cpu"}, {Id: "mem"}}}
	if got := stats.ItemID(Stats, 1); got != "mem" {
		t.Fatalf("stats item ID = %q, want mem", got)
	}
	if got := stats.ItemID(Stats, -1); got != "" {
		t.Fatalf("negative index = %q, want empty", got)
	}
	if got := stats.ItemID(Stats, 2); got != "" {
		t.Fatalf("out-of-bounds index = %q, want empty", got)
	}
	gauges := Snapshot{Gauges: []Metric{{Id: "disk"}}}
	if got := gauges.ItemID(Gauges, 0); got != "disk" {
		t.Fatalf("gauges item ID = %q, want disk", got)
	}
	list := Snapshot{Items: []Item{{Id: "a"}, {Title: "Read only"}}}
	if got := list.ItemID(List, 0); got != "a" {
		t.Fatalf("list item ID = %q, want a", got)
	}
	if got := list.ItemID(List, 1); got != "" {
		t.Fatalf("read-only list item ID = %q, want empty", got)
	}
	charts := Snapshot{Charts: []Chart{{Id: "btc"}, {ActionIds: []string{"open-eth"}}}}
	if got := charts.ItemID(Charts, 0); got != "btc" {
		t.Fatalf("chart item ID = %q, want btc", got)
	}
	if got := charts.ItemID(Charts, 1); got != "open-eth" {
		t.Fatalf("chart fallback action ID = %q, want open-eth", got)
	}
	pages := Snapshot{ChartPages: []ChartPage{{ActionId: "east"}, {Chart: Chart{Id: "west-chart"}, ActionId: "west"}}}
	if got := pages.ItemID(Charts, 0); got != "east" {
		t.Fatalf("chart page fallback ID = %q, want east", got)
	}
	if got := pages.ItemID(Charts, 1); got != "west-chart" {
		t.Fatalf("chart page explicit ID = %q, want west-chart", got)
	}
}

// Timed reductions keep extremes, gaps and endpoints. Ordinary readings use the latest valid samples.
func TestWidgetLineSeriesNormalization(t *testing.T) {
	value := float64(1)
	peak := float64(9)
	nan := math.NaN()
	s := LineSeries{Min: &peak, Max: &value}
	for i := range 500 {
		s.Points = append(s.Points, TimedPoint{Time: int64(i), Value: &value})
	}
	s.Points[170].Value = &peak
	s.Points[172].Value = nil
	s.Points[185].Value = &nan
	actual := s.Normalized()
	if len(actual.Points) > 120 || actual.Points[0].Time != 0 || actual.Points[len(actual.Points)-1].Time != 499 || actual.Min != nil || actual.Max != nil {
		t.Fatalf("range or endpoints: %#v", actual)
	}
	if !slices.ContainsFunc(actual.Points, func(p TimedPoint) bool { return p.Value != nil && *p.Value == peak }) || !slices.ContainsFunc(actual.Points, func(p TimedPoint) bool { return p.Value == nil }) {
		t.Fatal("lost peak or gap")
	}
	start, end := int64(167), int64(174)
	s.Start, s.End = &start, &end
	cropped := s.Normalized().Points
	if cropped[0].Time != 166 || cropped[len(cropped)-1].Time != 174 {
		t.Fatalf("cropped: %v", cropped)
	}
	value = 2
	if *cropped[0].Value != 1 {
		t.Fatal("cached timed readings changed with the provider")
	}
	value = 1
	plain := LineSeries{Values: []*float64{&peak, &peak}}
	for range 119 {
		plain.Values = append(plain.Values, &value)
	}
	plain.Values = append(plain.Values, nil, &nan)
	got := plain.Normalized().Values
	if len(got) != 120 || *got[0] != 1 || got[119] != nil {
		t.Fatal("last 120 samples were not retained")
	}
}

func TestAutoPageModesAndPaginationTemplates(t *testing.T) {
	for _, tc := range []struct {
		mode     AutoPage
		valid    bool
		interval time.Duration
	}{
		{AutoPageOff, true, 0},
		{AutoPageOnOpen, true, 0},
		{AutoPage5s, true, 5 * time.Second},
		{AutoPage10s, true, 10 * time.Second},
		{AutoPage15s, true, 15 * time.Second},
		{AutoPage30s, true, 30 * time.Second},
		{AutoPage("2s"), false, 0},
	} {
		if tc.mode.Valid() != tc.valid || tc.mode.Interval() != tc.interval {
			t.Fatalf("mode %q: valid=%t interval=%v, want valid=%t interval=%v", tc.mode, tc.mode.Valid(), tc.mode.Interval(), tc.valid, tc.interval)
		}
	}
	for _, template := range []Template{Stats, Gauges, Charts, List} {
		if !template.SupportsPagination() {
			t.Fatalf("%q should support pagination", template)
		}
	}
	for _, template := range []Template{Status, Timer, Media, Template("")} {
		if template.SupportsPagination() {
			t.Fatalf("%q should not support pagination", template)
		}
	}
}
