// Package widget defines plugin widget declarations, snapshots, actions and layout.
package widget

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"wox/common"
	"wox/setting/definition"
)

type Template string

// MaxPageItems is the default result budget for built-in providers, independent of pagination.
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
	// HideShortcutBadges hides the card's visual hints without disabling shortcuts or hiding them in the Actions panel.
	HideShortcutBadges bool `json:",omitempty"`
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
	Resize     Reason = "resize"
)

type Request struct {
	InstanceId, WidgetId string
	// Width is the card's share of the twelve-column row (3..12).
	Width    int `json:",omitempty"`
	Settings map[string]string
}
type GetWidgetSnapshotsOption struct {
	Reason    Reason
	Instances []Request
}
type GetWidgetSnapshotsResult struct{ Snapshots []Snapshot }
type Action struct {
	Id, Title string
	// In-process plugins can select a catalog glyph for the panel without changing card artwork or the SDK wire format.
	PanelIconName string `json:"-"`
	// ToolbarTitle is an optional short label for the footer. The action panel uses Title.
	ToolbarTitle  string   `json:",omitempty"`
	SearchAliases []string `json:",omitempty"`
}
type RunWidgetActionOption struct {
	Request
	ActionId string
}
type RunWidgetActionResult struct{ Success bool }
type Color = common.AppearanceColor[string]

type GaugeStyle string

const (
	Ring GaugeStyle = "ring"
	Dial GaugeStyle = "dial"
)

type Metric struct {
	Id                 string     `json:",omitempty"`
	Subtitle           string     `json:",omitempty"`
	Icon               string     `json:",omitempty"`
	IconTint           Color      `json:",omitzero"`
	Color              Color      `json:",omitzero"`
	IsStale            bool       `json:",omitempty"`
	Tooltip            string     `json:",omitempty"`
	ActionIds          []string   `json:",omitempty"`
	Style              GaugeStyle `json:",omitempty"`
	Label, Value, Unit string
	Accessories        []TextSpan `json:",omitempty"`
	Fraction           *float64
}
type Item struct {
	IconTint                                       Color `json:",omitzero"`
	Id, Title, Subtitle, Accessory, Icon, ActionId string
	SubtitleColor                                  Color      `json:",omitzero"`
	IconTooltip                                    string     `json:",omitempty"`
	Accessories                                    []TextSpan `json:",omitempty"`
	ActionIds                                      []string   `json:",omitempty"`
}
type EmptyState struct {
	Title    string
	Subtitle string `json:",omitempty"`
	Icon     string `json:",omitempty"`
	IconTint Color  `json:",omitzero"`
}
type ListLayout string

const (
	ListRows  ListLayout = "rows"
	ListTiles ListLayout = "tiles"
)

type StatusData struct{ Title, Description string }
type Clock struct {
	Subtitle string `json:",omitempty"`
	Color    Color  `json:",omitzero"`
	// EndsAtMs and StartedAtMs let providers describe a timer without manufacturing an elapsed sample.
	EndsAtMs                            int64 `json:",omitempty"`
	StartedAtMs                         int64 `json:",omitempty"`
	PausedAtMs                          int64 `json:",omitempty"`
	ElapsedMs, DurationMs, ObservedAtMs int64
	Running, Countdown                  bool
}
type MediaData struct {
	AppIcon                                           string `json:",omitempty"`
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

// LineSeries describes sampled or timestamped readings. A nil reading breaks the line.
type LineSeries struct {
	Values                  []*float64   `json:",omitempty"`
	Points                  []TimedPoint `json:",omitempty"`
	Min, Max, ReferenceLine *float64     `json:",omitempty"`
	Start, End              *int64       `json:",omitempty"`
	Color                   Color        `json:",omitzero"`
}
type TimedPoint struct {
	Time  int64
	Value *float64
}
type Chart struct {
	Id          string          `json:",omitempty"`
	Title       string          `json:",omitempty"`
	Accessories []TextSpan      `json:",omitempty"`
	ActionIds   []string        `json:",omitempty"`
	Series      *LineSeries     `json:",omitempty"`
	Type        ChartType       `json:"type"`
	Props       json.RawMessage `json:"props,omitempty"`
}
type TextTone string

const (
	Neutral  TextTone = "neutral"
	Positive TextTone = "positive"
	Negative TextTone = "negative"
)

// TextSpan describes an accessory beside a chart title or list item.
type TextSpan struct {
	IconTint Color  `json:",omitzero"`
	Icon     string `json:",omitempty"`
	Color    Color  `json:",omitzero"`
	Tooltip  string `json:",omitempty"`
	Text     string
	Tone     TextTone `json:",omitempty"`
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
	EmptyState *EmptyState `json:",omitempty"`
	// CardActionIds optionally separates card commands from descriptors used only by items.
	CardActionIds []string   `json:",omitzero"`
	GaugeStyle    GaugeStyle `json:",omitempty"`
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

// AutoPage controls whether a paginated homepage card advances through its cached pages automatically.
type AutoPage string

const (
	AutoPageOff    AutoPage = ""
	AutoPageOnOpen AutoPage = "on_open"
	AutoPage5s     AutoPage = "5s"
	AutoPage10s    AutoPage = "10s"
	AutoPage15s    AutoPage = "15s"
	AutoPage30s    AutoPage = "30s"
)

func (m AutoPage) Valid() bool {
	switch m {
	case AutoPageOff, AutoPageOnOpen, AutoPage5s, AutoPage10s, AutoPage15s, AutoPage30s:
		return true
	}
	return false
}

// Interval returns the dwell duration for timed auto-paging, or zero for off and on-open modes.
func (m AutoPage) Interval() time.Duration {
	switch m {
	case AutoPage5s:
		return 5 * time.Second
	case AutoPage10s:
		return 10 * time.Second
	case AutoPage15s:
		return 15 * time.Second
	case AutoPage30s:
		return 30 * time.Second
	default:
		return 0
	}
}

// Instance includes the last successful snapshot so a cold open never waits for a plugin.
type Instance struct {
	Id, PluginId, WidgetId string
	Width                  int
	Settings               map[string]string
	// Remember keys received from Cloud Sync so a device without the plugin can
	// round-trip those fields without exporting arbitrary local settings.
	SyncedSettingKeys []string `json:",omitempty"`
	Background        bool
	AutoPage          AutoPage  `json:",omitempty"`
	Snapshot          *Snapshot `json:",omitempty"`
	UpdatedAt         time.Time `json:",omitempty"`
}
type Layout struct {
	// RowBreaks holds the flat index of the first instance in each subsequent row.
	RowBreaks []int `json:",omitempty"`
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

// SupportsPagination reports whether cards of this template can span multiple pages.
func (t Template) SupportsPagination() bool {
	switch t {
	case Stats, Gauges, Charts, List:
		return true
	}
	return false
}

// Empty reports whether a successful snapshot has content for its declared template.
func (s Snapshot) Empty(kind Template) bool {
	switch kind {
	case Stats:
		return len(s.Stats) == 0
	case Gauges:
		return len(s.Gauges) == 0
	case Charts:
		return len(s.Charts) == 0 && s.Chart == nil && len(s.ChartPages) == 0
	case List:
		return len(s.Items) == 0
	case Timer:
		return s.Timer == nil
	case Media:
		return s.Media == nil || s.EmptyState != nil && s.Media.Title == ""
	}
	return false
}

// ItemID returns the stable identifier for a collection entry at index, matching
// the key used for item selection and accessibility.
func (s Snapshot) ItemID(kind Template, index int) string {
	if index < 0 {
		return ""
	}
	switch kind {
	case Stats:
		if index < len(s.Stats) {
			return s.Stats[index].Id
		}
	case Gauges:
		if index < len(s.Gauges) {
			return s.Gauges[index].Id
		}
	case List:
		if index < len(s.Items) {
			return s.Items[index].Id
		}
	case Charts:
		charts := s.ChartItems()
		if index < len(charts) {
			if charts[index].Id != "" {
				return charts[index].Id
			}
			if ids := s.ItemActions(kind, index); len(ids) > 0 {
				return ids[0]
			}
		}
	}
	return ""
}

// ItemActions returns ordered descriptor IDs for a visible item, including legacy single-action fields.
func (s Snapshot) ItemActions(kind Template, index int) []string {
	if index < 0 {
		return nil
	}
	var legacy string
	var actions []string
	switch kind {
	case Stats:
		if index < len(s.Stats) {
			actions = s.Stats[index].ActionIds
		}
	case Gauges:
		if index < len(s.Gauges) {
			actions = s.Gauges[index].ActionIds
		}
	case List:
		if index < len(s.Items) {
			actions, legacy = s.Items[index].ActionIds, s.Items[index].ActionId
		}
	case Charts:
		if len(s.ChartPages) > 0 {
			if index >= len(s.ChartPages) {
				return nil
			}
			page := s.ChartPages[index]
			legacy, actions = page.ActionId, page.Chart.ActionIds
		} else if len(s.Charts) > 0 {
			if index >= len(s.Charts) {
				return nil
			}
			actions = s.Charts[index].ActionIds
		} else if s.Chart != nil && index == 0 {
			actions = s.Chart.ActionIds
		}
	}
	if len(actions) == 0 && legacy != "" {
		return []string{legacy}
	}
	return actions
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
		valid = true
		for _, v := range values {
			if v.Style != "" && v.Style != Ring && v.Style != Dial || v.Fraction != nil && (math.IsInf(*v.Fraction, 0) || math.IsNaN(*v.Fraction)) {
				valid = false
			}
		}
	case Status:
		valid = s.Status != nil
	case Timer:
		valid = s.Timer == nil || s.Timer.Valid()
	case Media:
		valid = s.Media == nil || s.Media.Position.Valid()
	case List:
		valid = (s.ListLayout == "" || s.ListLayout == ListRows || s.ListLayout == ListTiles)
		for _, item := range s.Items {
			if item.Title == "" {
				valid = false
			}
		}
	case Charts:
		charts := s.ChartItems()
		valid = true
		for _, chart := range charts {
			switch chart.Type {
			case LineChart, BarChart, ScatterChart, PieChart:
				if chart.Series != nil {
					valid = valid && chart.ValidateSeries() == nil
				} else {
					valid = valid && json.Valid(chart.Props)
				}
			default:
				valid = false
			}
		}
	}
	// A payload for the wrong template must never erase a cached success as an empty result.
	if s.Empty(template) {
		wrongTemplate := (s.Stats != nil && template != Stats) ||
			(s.Gauges != nil && template != Gauges) ||
			(!s.Empty(Charts) && template != Charts) ||
			(s.Items != nil && template != List) ||
			s.Status != nil ||
			(s.Media != nil && template != Media) ||
			(s.Timer != nil && template != Timer)
		valid = valid && !wrongTemplate
	}
	if s.EmptyState != nil && (template == Status || strings.TrimSpace(s.EmptyState.Title) == "") {
		valid = false
	}
	if s.GaugeStyle != "" && s.GaugeStyle != Ring && s.GaugeStyle != Dial {
		valid = false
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
	itemIds := map[string]bool{}
	validateItem := func(id string, actions []string) bool {
		if len(actions) > 0 && id == "" || id != "" && itemIds[id] {
			return false
		}
		if id != "" {
			itemIds[id] = true
		}
		for i, action := range actions {
			if action == "" || !ids[action] || slices.Contains(actions[:i], action) {
				return false
			}
		}
		return true
	}
	for i, action := range s.CardActionIds {
		if action == "" || !ids[action] || slices.Contains(s.CardActionIds[:i], action) {
			return fmt.Errorf("unknown card action")
		}
	}
	for _, metrics := range [][]Metric{s.Stats, s.Gauges} {
		for _, m := range metrics {
			if !validateItem(m.Id, m.ActionIds) {
				return fmt.Errorf("invalid metric identity or actions")
			}
		}
	}
	for _, c := range s.ChartItems() {
		if !validateItem(c.Id, c.ActionIds) {
			return fmt.Errorf("invalid chart identity or actions")
		}
	}
	for _, item := range s.Items {
		if !validateItem(item.Id, item.ActionIds) || item.ActionId != "" && item.Id == "" || !ids[item.ActionId] {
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
	if c.EndsAtMs != 0 || c.StartedAtMs != 0 {
		return c.EndsAtMs >= 0 && c.StartedAtMs >= 0 && c.PausedAtMs >= 0 && c.DurationMs >= 0 && c.DurationMs <= maxClockMs
	}
	return c.ElapsedMs >= 0 && c.ElapsedMs <= maxClockMs && c.DurationMs >= 0 && c.DurationMs <= maxClockMs && (!c.Running || c.ObservedAtMs > 0) && (!c.Countdown || c.DurationMs > 0)
}

// Absolute timestamps describe playback independently of the legacy sampled Running flag.
func (c Clock) IsRunning() bool {
	if c.EndsAtMs > 0 || c.StartedAtMs > 0 {
		return c.PausedAtMs == 0
	}
	return c.Running
}

// Reading resolves both the progress and the displayed time at the same instant.
func (c Clock) Reading(now time.Time) (elapsed, display int64) {
	instant := now.UnixMilli()
	if c.EndsAtMs > 0 || c.StartedAtMs > 0 {
		if c.PausedAtMs > 0 {
			instant = c.PausedAtMs
		}
		if c.EndsAtMs > 0 {
			remaining := max(int64(0), c.EndsAtMs-instant)
			return max(0, c.DurationMs-remaining), remaining
		}
		elapsed = max(int64(0), instant-c.StartedAtMs)
		if c.DurationMs > 0 {
			elapsed = min(elapsed, c.DurationMs)
		}
		return elapsed, elapsed
	}
	elapsed = c.ElapsedMs
	if c.Running {
		elapsed += min(maxClockMs-elapsed, max(int64(0), now.UnixMilli()-c.ObservedAtMs))
	}
	if c.DurationMs > 0 {
		elapsed = min(elapsed, c.DurationMs)
	}
	if c.Countdown {
		return elapsed, max(0, c.DurationMs-elapsed)
	}
	return elapsed, elapsed
}

func (c Clock) Elapsed(now time.Time) int64 {
	elapsed, _ := c.Reading(now)
	return elapsed
}
