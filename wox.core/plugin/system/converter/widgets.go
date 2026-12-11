package converter

import (
	"context"
	"math/big"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"wox/common/icons"
	"wox/common/widget"
	"wox/plugin/system/converter/engine"
	"wox/setting/definition"
)

const (
	worldClockWidget    = "world-clock"
	exchangeRatesWidget = "exchange-rates"
	targetDateWidget    = "target-date"
	defaultZones        = "Asia/Shanghai, Europe/London, America/New_York"
	defaultPairs        = "USD/CNY, JPY/CNY"
)

type targetDateMode string

const (
	targetDateRemaining targetDateMode = "remaining"
	targetDateElapsed   targetDateMode = "elapsed"
)

// converterWidgets keeps each card's choices independent of the query converter's defaults.
func converterWidgets() []widget.Declaration {
	zones := &definition.PluginSettingValueTextBox{
		Key: "zones", Label: "i18n:plugin_converter_widget_zones", Tooltip: "i18n:plugin_converter_widget_zones_hint", DefaultValue: defaultZones,
	}
	pairs := &definition.PluginSettingValueTextBox{
		Key: "pairs", Label: "i18n:plugin_converter_widget_pairs", Tooltip: "i18n:plugin_converter_widget_pairs_hint", DefaultValue: defaultPairs,
	}
	return []widget.Declaration{
		{
			Id: worldClockWidget, Name: "i18n:plugin_converter_widget_clock", Icon: icons.Get(icons.ControlClock).String(),
			Template: widget.Stats, RefreshIntervalSeconds: 60,
			PreviewMetrics:     []widget.Metric{{Value: "09:41", Label: "UTC"}, {Value: "17:41", Label: "UTC+8"}},
			SettingDefinitions: definition.PluginSettingDefinitions{{Type: definition.PluginSettingDefinitionTypeTextBox, Value: zones}},
		},
		{
			Id: exchangeRatesWidget, Name: "i18n:plugin_converter_widget_rates", Icon: icons.Get(icons.PluginConverter).String(),
			Template: widget.Stats, RefreshIntervalSeconds: 300,
			PreviewMetrics:     []widget.Metric{{Value: "7.08", Label: "USD/CNY"}, {Value: "0.05", Label: "JPY/CNY"}},
			SettingDefinitions: definition.PluginSettingDefinitions{{Type: definition.PluginSettingDefinitionTypeTextBox, Value: pairs}},
		},
		{
			Id: targetDateWidget, Name: "i18n:plugin_converter_widget_target_date", Icon: icons.Get(icons.UsageCalendar).String(),
			Template: widget.Stats, RefreshIntervalSeconds: 60,
			PreviewMetrics: []widget.Metric{{Value: "12"}},
			SettingDefinitions: definition.PluginSettingDefinitions{
				{Type: definition.PluginSettingDefinitionTypeTextBox, Value: &definition.PluginSettingValueTextBox{
					Key: "name", Label: "i18n:plugin_converter_widget_event_name",
				}},
				{Type: definition.PluginSettingDefinitionTypeTextBox, Value: &definition.PluginSettingValueTextBox{
					Key: "date", Label: "i18n:plugin_converter_widget_event_date",
				}},
				{Type: definition.PluginSettingDefinitionTypeSelect, Value: &definition.PluginSettingValueSelect{
					Key: "mode", Label: "i18n:plugin_converter_widget_count_mode", DefaultValue: string(targetDateRemaining),
					Options: []definition.PluginSettingValueSelectOption{
						{Value: string(targetDateRemaining), Label: "i18n:plugin_converter_widget_days_remaining"},
						{Value: string(targetDateElapsed), Label: "i18n:plugin_converter_widget_days_elapsed"},
					},
				}},
			},
		},
	}
}

// GetWidgetSnapshots reads the existing in-memory rate table only if a rate card is due.
func (c *Converter) GetWidgetSnapshots(ctx context.Context, option widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
	result := widget.GetWidgetSnapshotsResult{}
	now := time.Now()
	rates := sync.OnceValues(c.currencyModule.Snapshot)
	for _, request := range option.Instances {
		s := widget.Snapshot{InstanceId: request.InstanceId}
		switch request.WidgetId {
		case worldClockWidget:
			s.Stats = c.worldClockMetrics(request.Settings["zones"], now)
		case targetDateWidget:
			s = c.targetDateSnapshot(ctx, request, now)
		case exchangeRatesWidget:
			prices, updated := rates()
			s.Stats = exchangeRateMetrics(request.Settings["pairs"], prices)
			s.UpdatedAtMs = updated
			if updated == 0 {
				s.Title = c.api.GetTranslation(ctx, "plugin_converter_widget_reference_rates")
			}
		default:
			continue
		}
		result.Snapshots = append(result.Snapshots, s)
	}
	return result, nil
}

// targetDateSnapshot returns a valid placeholder while the user is entering a date,
// so the homepage replaces any previously cached count.
func (c *Converter) targetDateSnapshot(ctx context.Context, request widget.Request, now time.Time) widget.Snapshot {
	s := widget.Snapshot{InstanceId: request.InstanceId, Title: strings.TrimSpace(request.Settings["name"])}
	date := strings.TrimSpace(request.Settings["date"])
	target, err := time.Parse(time.DateOnly, date)
	metric := widget.Metric{Value: "—"}
	switch {
	case date == "":
		metric.Label = c.api.GetTranslation(ctx, "plugin_converter_widget_set_date")
	case err != nil || target.Year() < 1:
		metric.Label = c.api.GetTranslation(ctx, "plugin_converter_widget_invalid_date")
	default:
		if s.Title == "" {
			s.Title = date
		}
		days := engine.CalendarDaysBetween(now, target)
		label := "plugin_converter_widget_days_remaining"
		if targetDateMode(request.Settings["mode"]) == targetDateElapsed {
			days = -days
			label = "plugin_converter_widget_days_elapsed"
		}
		metric.Value = strconv.FormatInt(max(0, days), 10)
		metric.Label = c.api.GetTranslation(ctx, label)
	}
	s.Stats = []widget.Metric{metric}
	return s
}

// widgetEntries also accepts a full-width comma, keeping the user's display order.
func widgetEntries(raw, defaults string) []string {
	entries := make([]string, 0)
	for field := range strings.SplitSeq(strings.ReplaceAll(raw, "，", ","), ",") {
		if entry := strings.TrimSpace(field); entry != "" {
			entries = append(entries, entry)
			if len(entries) == widget.MaxPageItems {
				break
			}
		}
	}
	if len(entries) == 0 {
		return strings.Split(defaults, ", ")
	}
	return entries
}

// worldClockMetrics resolves each entry separately so a mistyped zone doesn't hide the other cities.
func (c *Converter) worldClockMetrics(zones string, now time.Time) []widget.Metric {
	var metrics []widget.Metric
	for _, zone := range widgetEntries(zones, defaultZones) {
		label := strings.ReplaceAll(path.Base(zone), "_", " ")
		value := "—"
		if local, err := c.catalog.TimeInZone(now, zone); err == nil {
			value = local.Format("15:04")
		}
		metrics = append(metrics, widget.Metric{Label: label, Value: value})
	}
	return metrics
}

// exchangeRateMetrics quotes one source unit in the target currency using USD-per-unit prices.
func exchangeRateMetrics(pairs string, prices map[string]*big.Rat) []widget.Metric {
	var metrics []widget.Metric
	for _, pair := range widgetEntries(strings.ToUpper(pairs), defaultPairs) {
		from, to, _ := strings.Cut(pair, "/")
		from, to = strings.TrimSpace(from), strings.TrimSpace(to)
		value := "—"
		if base, quote := prices[from], prices[to]; base != nil && quote != nil && quote.Sign() > 0 {
			pair = from + "/" + to
			value = new(big.Float).SetRat(new(big.Rat).Quo(base, quote)).Text('g', 6)
		}
		metrics = append(metrics, widget.Metric{Label: pair, Value: value})
	}
	return metrics
}
