package converter

import (
	"context"
	"math/big"
	"testing"
	"time"
	"wox/common/widget"
	"wox/plugin/system/converter/modules"

	"github.com/stretchr/testify/require"
)

func TestWorldClockPreservesOrderAndDaylightSaving(t *testing.T) {
	c := &Converter{catalog: newCatalog()}
	for _, tc := range []struct {
		month        time.Month
		london, york string
	}{{time.January, "12:00", "07:00"}, {time.July, "13:00", "08:00"}} {
		now := time.Date(2026, tc.month, 1, 12, 0, 0, 0, time.UTC)
		got := c.worldClockMetrics("America/New_York，Missing/City, London, UTC+05:30", now)
		require.Equal(t, []widget.Metric{{Label: "New York", Value: tc.york}, {Label: "City", Value: "—"}, {Label: "London", Value: tc.london}, {Label: "UTC+05:30", Value: "17:30"}}, got)
	}
}

func TestExchangeRatesUseOneSourceUnitAndKeepSmallQuotes(t *testing.T) {
	rates := map[string]*big.Rat{"USD": big.NewRat(1, 1), "JPY": big.NewRat(1, 150), "CNY": big.NewRat(1, 7), "VND": big.NewRat(1, 25000)}
	got := exchangeRateMetrics(" usd / cny,JPY/CNY,xxx, VND/USD", rates)
	require.Equal(t, []widget.Metric{{Label: "USD/CNY", Value: "7"}, {Label: "JPY/CNY", Value: "0.0466667"}, {Label: "XXX", Value: "—"}, {Label: "VND/USD", Value: "4e-05"}}, got)
	require.Equal(t, big.NewRat(1, 7), rates["CNY"])
}

func TestTargetDateCountsLocalCalendarDays(t *testing.T) {
	c := &Converter{api: converterTestAPI{}}
	zone, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	for _, tc := range []struct {
		name, today, target string
		mode                targetDateMode
		want                string
	}{
		{"spring forward", "2026-03-07", "2026-03-09", targetDateRemaining, "2"},
		{"fall back", "2026-11-02", "2026-10-31", targetDateElapsed, "2"},
		{"leap day", "2028-02-28", "2028-03-01", targetDateRemaining, "2"},
		{"today", "2026-12-11", "2026-12-11", targetDateRemaining, "0"},
		{"past deadline", "2026-12-11", "2026-12-01", targetDateRemaining, "0"},
		{"before start", "2026-12-11", "2027-01-01", targetDateElapsed, "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The UTC date has already rolled over when it is late evening in New York.
			now, err := time.ParseInLocation(time.DateTime, tc.today+" 23:59:59", zone)
			require.NoError(t, err)
			req := widget.Request{InstanceId: "event", Settings: map[string]string{"date": tc.target, "mode": string(tc.mode)}}
			s := c.targetDateSnapshot(context.Background(), req, now)
			require.Equal(t, tc.target, s.Title)
			label := "plugin_converter_widget_days_remaining"
			if tc.mode == targetDateElapsed {
				label = "plugin_converter_widget_days_elapsed"
			}
			require.Equal(t, []widget.Metric{{Label: label, Value: tc.want}}, s.Stats)
		})
	}
}

func TestTargetDateSnapshotsKeepSettingsAndErrorsPerInstance(t *testing.T) {
	c := &Converter{api: converterTestAPI{}}
	result, err := c.GetWidgetSnapshots(context.Background(), widget.GetWidgetSnapshotsOption{Instances: []widget.Request{
		{InstanceId: "launch", WidgetId: targetDateWidget, Settings: map[string]string{"name": "  Launch  ", "date": "2000-01-01"}},
		{InstanceId: "empty", WidgetId: targetDateWidget},
		{InstanceId: "invalid", WidgetId: targetDateWidget, Settings: map[string]string{"name": "Anniversary", "date": "2026-02-29"}},
	}})
	require.NoError(t, err)
	require.Equal(t, []widget.Snapshot{
		{InstanceId: "launch", Title: "Launch", Stats: []widget.Metric{{Label: "plugin_converter_widget_days_remaining", Value: "0"}}},
		{InstanceId: "empty", Stats: []widget.Metric{{Label: "plugin_converter_widget_set_date", Value: "—"}}},
		{InstanceId: "invalid", Title: "Anniversary", Stats: []widget.Metric{{Label: "plugin_converter_widget_invalid_date", Value: "—"}}},
	}, result.Snapshots)
	for _, s := range result.Snapshots {
		require.NoError(t, s.Validate(widget.Stats))
	}
}

func TestConverterWidgetInstancesUseIndependentSettingsOffline(t *testing.T) {
	c := &Converter{catalog: newCatalog(), api: converterTestAPI{}, currencyModule: modules.NewCurrencyModule()}
	md := c.GetMetadata()
	require.NoError(t, md.ValidateWidgets())
	options := widget.GetWidgetSnapshotsOption{Instances: []widget.Request{
		{InstanceId: "default", WidgetId: exchangeRatesWidget},
		{InstanceId: "custom", WidgetId: exchangeRatesWidget, Settings: map[string]string{"pairs": "JPY/JPY"}},
		{InstanceId: "clock", WidgetId: worldClockWidget},
	}}
	result, err := c.GetWidgetSnapshots(context.Background(), options)
	require.NoError(t, err)
	require.Len(t, result.Snapshots, 3)
	for _, s := range result.Snapshots {
		require.NoError(t, s.Validate(widget.Stats))
	}
	require.Equal(t, "USD/CNY", result.Snapshots[0].Stats[0].Label)
	require.Equal(t, "plugin_converter_widget_reference_rates", result.Snapshots[0].Title)
	require.Zero(t, result.Snapshots[0].UpdatedAtMs)
	require.Equal(t, []widget.Metric{{Label: "JPY/JPY", Value: "1"}}, result.Snapshots[1].Stats)
	require.Len(t, result.Snapshots[2].Stats, 3)
}
