package widget

import (
	"encoding/json"
	"errors"
	"maps"
	"strings"
)

// Only configuration crosses devices. In particular time.Time's zero value is
// still serialized by omitempty, so never encode Instance itself on the wire.
type homepageConfig struct {
	Enabled   bool
	RowBreaks []int `json:",omitempty"`
	Instances []homepageCard
}

type homepageCard struct {
	Id, PluginId, WidgetId string
	Width                  int
	Settings               map[string]string
	Background             bool
	AutoPage               AutoPage `json:",omitempty"`
}

// HomepageConfigJSON projects a stored layout or queued record without decoding cached provider payloads.
func HomepageConfigJSON(raw string, filter func(id, pluginID, widgetID string, settings map[string]string)) (string, error) {
	var config homepageConfig
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return "", err
	}
	if filter != nil {
		for _, card := range config.Instances {
			filter(card.Id, card.PluginId, card.WidgetId, card.Settings)
		}
	}
	data, err := json.Marshal(config)
	return string(data), err
}

// DecodeHomepageConfig accepts only portable fields, even from an older or malformed sender.
func DecodeHomepageConfig(raw string) (Layout, error) {
	var config homepageConfig
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return Layout{}, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || fields["Enabled"] == nil || fields["Instances"] == nil || string(fields["Enabled"]) == "null" {
		return Layout{}, errors.New("missing homepage widget configuration")
	}
	l := Layout{Enabled: config.Enabled, RowBreaks: config.RowBreaks}
	for _, c := range config.Instances {
		if strings.TrimSpace(c.PluginId) == "" || strings.TrimSpace(c.WidgetId) == "" {
			return Layout{}, errors.New("missing widget provider")
		}
		l.Instances = append(l.Instances, Instance{Id: c.Id, PluginId: c.PluginId, WidgetId: c.WidgetId, Width: c.Width, Settings: c.Settings, Background: c.Background, AutoPage: c.AutoPage})
	}
	return l, l.Validate()
}

// Validate checks the complete layout, including slots for unavailable providers.
func (l Layout) Validate() error {
	if len(l.Instances) > MaxCards {
		return errors.New("widget layout is full")
	}
	start := 0
	for _, end := range l.RowBreaks {
		if end <= start || end >= len(l.Instances) || end-start > CardsPerRow {
			return errors.New("invalid widget row breaks")
		}
		start = end
	}
	if l.RowCount() > MaxRows || len(l.RowBreaks) > 0 && len(l.Instances)-start > CardsPerRow {
		return errors.New("invalid widget row breaks")
	}
	ids := map[string]bool{}
	columns := 0
	for n, c := range l.Instances {
		if c.Id == "" || ids[c.Id] || c.Width < MinWidth || c.Width > RowColumns || !c.AutoPage.Valid() {
			return errors.New("invalid widget layout")
		}
		ids[c.Id] = true
		columns += c.Width
		if _, end := l.RowBounds(n); n+1 == end {
			if columns != RowColumns {
				return errors.New("widget widths in each row must add up to 12")
			}
			columns = 0
		}
	}
	return nil
}

// SameProviderInput reports whether cached output is still valid after a remote edit.
func (c Instance) SameProviderInput(other Instance) bool {
	return c.PluginId == other.PluginId && c.WidgetId == other.WidgetId && c.Width == other.Width && maps.Equal(c.Settings, other.Settings)
}
