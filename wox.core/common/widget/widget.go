// Package widget defines plugin widget declarations, snapshots, actions and layout.
package widget

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"wox/common"
	"wox/setting/definition"
)

type Template string

// MaxPageItems bounds the content visible across all pages of a single card.
const MaxPageItems = 12

const (
	Stats  Template = "stats"
	Gauges Template = "gauges"
	Charts Template = "charts"
	List   Template = "list"
	Status Template = "status"
	Timer  Template = "timer"
	Media  Template = "media"
)

type Declaration struct {
	Id                     string
	Name                   common.I18nString
	Description            common.I18nString
	Icon                   string
	Template               Template
	SupportedOS            []string
	RefreshIntervalSeconds int
	SettingDefinitions     definition.PluginSettingDefinitions
	// Title and TitleIcon are the optional list header, independent of the catalog name and icon.
	Title     common.I18nString `json:",omitempty"`
	TitleIcon string            `json:",omitempty"`
	// PreviewMetrics are static examples for the stats and gauges catalog thumbnails.
	PreviewMetrics []Metric `json:",omitempty"`
}

func (d Declaration) HasListHeader() bool {
	return d.Template == List && (strings.TrimSpace(string(d.Title)) != "" || strings.TrimSpace(d.TitleIcon) != "")
}

type Reason string

const (
	Open       Reason = "open"
	Interval   Reason = "interval"
	Background Reason = "background"
	Manual     Reason = "manual"
)

type Request struct {
	InstanceId, WidgetId string
	Settings             map[string]string
}
type GetWidgetSnapshotsOption struct {
	Reason    Reason
	Instances []Request
}
type GetWidgetSnapshotsResult struct{ Snapshots []Snapshot }
type Action struct {
	Id, Title string
	// ToolbarTitle is an optional short label for the footer. The action panel uses Title.
	ToolbarTitle  string   `json:",omitempty"`
	SearchAliases []string `json:",omitempty"`
}
type RunWidgetActionOption struct {
	Request
	ActionId string
}
type RunWidgetActionResult struct{ Success bool }
type GaugeStyle string

const (
	Ring GaugeStyle = "ring"
	Dial GaugeStyle = "dial"
)

type Metric struct {
	Style              GaugeStyle `json:",omitempty"`
	Label, Value, Unit string
	Fraction           *float64
}
type Item struct{ Id, Title, Subtitle, Accessory, Icon, ActionId string }
type ListLayout string

const (
	ListRows  ListLayout = "rows"
	ListTiles ListLayout = "tiles"
)

type StatusData struct{ Title, Description string }
type Clock struct {
	ElapsedMs, DurationMs, ObservedAtMs int64
	Running, Countdown                  bool
}
type MediaData struct {
	Title, Subtitle, Cover                            string
	Position                                          Clock
	PlayPauseActionId, PreviousActionId, NextActionId string
}
type ChartType string

const (
	LineChart    ChartType = "line-chart"
	BarChart     ChartType = "bar-chart"
	ScatterChart ChartType = "scatter-chart"
	PieChart     ChartType = "pie-chart"
)

type Chart struct {
	Type  ChartType       `json:"type"`
	Props json.RawMessage `json:"props"`
}
type TextTone string

const (
	Neutral  TextTone = "neutral"
	Positive TextTone = "positive"
	Negative TextTone = "negative"
)

// TextSpan is a single reading in a chart header's trailing accessory.
type TextSpan struct {
	Text string
	Tone TextTone `json:",omitempty"`
}

// ChartPage describes one full-width chart with its own heading and optional Enter target.
type ChartPage struct {
	Chart          Chart
	Title          string     `json:",omitempty"`
	TitleIcon      string     `json:",omitempty"`
	TitleAccessory []TextSpan `json:",omitempty"`
	ActionId       string     `json:",omitempty"`
}

type Snapshot struct {
	InstanceId string
	// Stats and gauges show the age of the source data when this Unix timestamp is provided.
	UpdatedAtMs    int64       `json:",omitempty"`
	Title          string      `json:",omitempty"`
	TitleIcon      string      `json:",omitempty"`
	TitleAccessory []TextSpan  `json:",omitempty"`
	Stats          []Metric    `json:",omitempty"`
	Gauges         []Metric    `json:",omitempty"`
	Chart          *Chart      `json:",omitempty"`
	Charts         []Chart     `json:",omitempty"`
	ChartPages     []ChartPage `json:",omitempty"`
	ListLayout     ListLayout  `json:",omitempty"`
	Items          []Item      `json:",omitzero"`
	Status         *StatusData `json:",omitempty"`
	Timer          *Clock      `json:",omitempty"`
	Media          *MediaData  `json:",omitempty"`
	Actions        []Action    `json:",omitempty"`
	Error          string      `json:",omitempty"`
}

// ChartItems exposes the chart data in display order for host validation and preparation.
func (s Snapshot) ChartItems() []Chart {
	if len(s.ChartPages) > 0 {
		charts := make([]Chart, len(s.ChartPages))
		for i := range s.ChartPages {
			charts[i] = s.ChartPages[i].Chart
		}
		return charts
	}
	if len(s.Charts) == 0 && s.Chart != nil {
		return []Chart{*s.Chart}
	}
	return s.Charts
}

// Instance includes the last successful snapshot so a cold open never waits for a plugin.
type Instance struct {
	Id, PluginId, WidgetId string
	Width                  int
	Settings               map[string]string
	Background             bool
	Snapshot               *Snapshot `json:",omitempty"`
	UpdatedAt              time.Time `json:",omitempty"`
}
type Layout struct {
	Enabled   bool
	Instances []Instance
}

func (t Template) Valid() bool {
	switch t {
	case Stats, Gauges, Charts, List, Status, Timer, Media:
		return true
	}
	return false
}

// Validate rejects unusable or ambiguous snapshots before replacing a good cached value.
func (s Snapshot) Validate(template Template) error {
	valid := false
	switch template {
	case Stats, Gauges:
		values := s.Stats
		if template == Gauges {
			values = s.Gauges
		}
		valid = len(values) > 0
		for _, v := range values {
			if v.Style != "" && v.Style != Ring && v.Style != Dial || v.Fraction != nil && (*v.Fraction < 0 || *v.Fraction > 1) || template == Gauges && v.Fraction == nil {
				valid = false
			}
		}
	case Status:
		valid = s.Status != nil
	case Timer:
		valid = s.Timer != nil && s.Timer.Valid()
	case Media:
		valid = s.Media != nil && s.Media.Position.Valid()
	case List:
		valid = s.Items != nil && (s.ListLayout == "" || s.ListLayout == ListRows || s.ListLayout == ListTiles)
		ids := map[string]bool{}
		for _, item := range s.Items {
			if item.Id == "" || ids[item.Id] || item.Title == "" {
				valid = false
			}
			ids[item.Id] = true
		}
	case Charts:
		charts := s.ChartItems()
		valid = len(charts) > 0
		for _, chart := range charts {
			switch chart.Type {
			case LineChart, BarChart, ScatterChart, PieChart:
				valid = valid && json.Valid(chart.Props)
			default:
				valid = false
			}
		}
	}
	if !valid || s.InstanceId == "" || s.Error != "" {
		return fmt.Errorf("invalid %s widget snapshot", template)
	}
	ids := map[string]bool{"": true}
	for _, a := range s.Actions {
		if ids[a.Id] || strings.TrimSpace(a.Title) == "" {
			return fmt.Errorf("invalid widget action")
		}
		ids[a.Id] = true
	}
	for _, item := range s.Items {
		if !ids[item.ActionId] {
			return fmt.Errorf("unknown item action")
		}
	}
	for _, page := range s.ChartPages {
		if !ids[page.ActionId] {
			return fmt.Errorf("unknown chart page action")
		}
	}
	if s.Media != nil && (!ids[s.Media.PlayPauseActionId] || !ids[s.Media.NextActionId] || !ids[s.Media.PreviousActionId]) {
		return fmt.Errorf("unknown media action")
	}
	return nil
}

const maxClockMs = int64((1<<63 - 1) / int64(time.Millisecond))

func (c Clock) Valid() bool {
	return c.ElapsedMs >= 0 && c.ElapsedMs <= maxClockMs && c.DurationMs >= 0 && c.DurationMs <= maxClockMs && (!c.Running || c.ObservedAtMs > 0) && (!c.Countdown || c.DurationMs > 0)
}

// Elapsed advances using wall time even when Wox has slept since the snapshot.
func (c Clock) Elapsed(now time.Time) int64 {
	elapsed := c.ElapsedMs
	if c.Running {
		elapsed += min(maxClockMs-elapsed, max(int64(0), now.UnixMilli()-c.ObservedAtMs))
	}
	if c.DurationMs > 0 {
		elapsed = min(elapsed, c.DurationMs)
	}
	return elapsed
}
