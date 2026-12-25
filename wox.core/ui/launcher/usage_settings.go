package launcher

import "context"

type usageStatsData struct {
	Period          string
	PeriodOpened    int64
	PeriodAppLaunch int64
	PeriodAppsUsed  int64
	PeriodActions   int64
	UsageDays       int
	MostActiveHour  int
	MostActiveDay   int
	OpenedByDay     []usageStatsDay
	TopApps         []usageStatsItem
	TopPlugins      []usageStatsItem
}

type usageStatsDay struct {
	Date  string
	Count int64
}

type usageStatsItem struct {
	ID    string `json:"Id"`
	Name  string
	Count int64
	Icon  woxImage
}

// cloneUsageStats keeps render snapshots independent from asynchronous report refreshes.
func cloneUsageStats(source usageStatsData) usageStatsData {
	result := source
	result.OpenedByDay = append([]usageStatsDay(nil), source.OpenedByDay...)
	result.TopApps = append([]usageStatsItem(nil), source.TopApps...)
	result.TopPlugins = append([]usageStatsItem(nil), source.TopPlugins...)
	return result
}

func (a *App) currentUsagePeriod() string {
	return a.usageSettings.CurrentPeriod()
}

// reloadUsageStats refreshes one report period and ignores responses superseded by a later selection.
func (a *App) reloadUsageStats(period string) {
	a.usageSettings.Reload(context.Background(), a.services, a.sessionID, period)
}

func normalizeUsagePeriod(period string) string {
	switch period {
	case "7d", "30d", "365d", "all":
		return period
	default:
		return "30d"
	}
}

func usagePeriodLabelKey(period string) string {
	switch normalizeUsagePeriod(period) {
	case "7d":
		return "ui_usage_period_7d"
	case "365d":
		return "ui_usage_period_365d"
	case "all":
		return "ui_usage_period_all"
	default:
		return "ui_usage_period_30d"
	}
}
