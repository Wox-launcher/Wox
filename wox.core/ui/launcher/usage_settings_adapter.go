package launcher

import (
	"fmt"

	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

// buildUsageSettingsPage maps the local analytics snapshot into its portable view.
func (a *App) buildUsageSettingsPage(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	theme := snapshot.palette
	periods := make([]launcherview.UsagePeriod, 0, 4)
	for _, id := range []string{"7d", "30d", "365d", "all"} {
		periods = append(periods, launcherview.UsagePeriod{
			ID: id, Label: a.language.translate("i18n:" + usagePeriodLabelKey(id)), Selected: id == snapshot.usage.Period,
			OnSelect: func() {
				util.Go(a.lifecycleCtx, "reload usage stats", func() {
					a.reloadUsageStats(id)
				})
			},
		})
	}
	stats := snapshot.usage.Stats
	days := make([]launcherview.UsageDay, 0, len(stats.OpenedByDay))
	for _, day := range stats.OpenedByDay {
		days = append(days, launcherview.UsageDay{Date: day.Date, Count: day.Count})
	}
	monthLabels := make([]string, 12)
	for month := 1; month <= 12; month++ {
		monthLabels[month-1] = a.language.translate(fmt.Sprintf("i18n:ui_month_short_%d", month))
	}
	iconSize := physicalImageSize(int(theme.Scaled(launcherview.UsageRankingIconSize)), imageScale)
	return launcherview.UsageSettingsView(launcherview.UsageSettingsProps{
		Width: width, Height: height, Theme: theme, Title: a.language.translate("i18n:ui_usage"),
		Periods: periods, Error: snapshot.usage.Error,
		// Wait for real data before mounting the entrance clocks. Refreshes keep the current report mounted.
		AnimateEntrance: snapshot.usage.Loaded && !a.settingsWindow.reducedMotion,
		ActivityTitle:   a.language.translate("i18n:ui_usage_opened_by_day"),
		HeatmapLess:     a.language.translate("i18n:ui_usage_heatmap_less"),
		HeatmapMore:     a.language.translate("i18n:ui_usage_heatmap_more"),
		TopAppsTitle:    a.language.translate("i18n:ui_usage_top_apps"),
		TopPluginsTitle: a.language.translate("i18n:ui_usage_top_plugins"),
		EmptyLabel:      a.language.translate("i18n:ui_usage_no_data"),
		MonthLabels:     monthLabels,
		KPIs: []launcherview.UsageKPI{
			{Label: a.language.translate("i18n:ui_usage_opened"), Value: stats.PeriodOpened, Primary: true},
			{Label: a.language.translate("i18n:ui_usage_app_launches"), Value: stats.PeriodAppLaunch},
			{Label: a.language.translate("i18n:ui_usage_apps_used"), Value: stats.PeriodAppsUsed},
			{Label: a.language.translate("i18n:ui_usage_actions"), Value: stats.PeriodActions},
		},
		Days: days, HeatmapAccent: woxui.Color{R: 34, G: 197, B: 94, A: 255},
		TopApps:    usageRankingItems(a, stats.TopApps, iconSize, theme.Background),
		TopPlugins: usageRankingItems(a, stats.TopPlugins, iconSize, theme.Background),
	})
}

// usageRankingItems normalizes and limits ranking rows before rendering.
func usageRankingItems(a *App, items []usageStatsItem, iconSize int, background woxui.Color) []launcherview.UsageRankingItem {
	result := make([]launcherview.UsageRankingItem, 0, min(10, len(items)))
	for index, item := range items {
		if index == 10 {
			break
		}
		name := item.Name
		if name == "" {
			name = item.ID
		}
		icon := a.imageForSurface(item.Icon, iconSize, background)
		result = append(result, launcherview.UsageRankingItem{Name: name, Count: item.Count, Icon: icon})
	}
	return result
}
