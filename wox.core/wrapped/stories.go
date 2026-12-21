package wrapped

import (
	"math"
	"sort"
)

// PopulateStories selects deterministic, data-backed narratives for Chapters 03, 04, 05, and 06.
func PopulateStories(report *YearReport, agg *aggregateContext) {
	selectAppStory(report, agg)
	selectToolStory(report)
	selectShiftStory(report)
	buildHighlights(report)
}

func selectAppStory(report *YearReport, agg *aggregateContext) {
	apps := make([]*appAccum, 0, len(agg.appMap))
	for _, acc := range agg.appMap {
		apps = append(apps, acc)
	}
	sort.Slice(apps, func(i, j int) bool {
		if apps[i].launches != apps[j].launches {
			return apps[i].launches > apps[j].launches
		}
		return apps[i].name < apps[j].name
	})

	// 1. Rank reversal: a newcomer or rising app overtakes a previously dominant app and stays ahead.
	if story, ok := findRankReversal(apps); ok {
		report.AppStory = story
		return
	}

	// 2. Inseparable pair: two distinct apps frequently launched within 60 seconds.
	pairMin := int64(10)
	if report.IsShortTerm {
		pairMin = 5
	}
	if story, ok := findInseparablePair(agg, pairMin); ok {
		report.AppStory = story
		return
	}

	// 3. Weekend-only app: >= 75% of launches occur on Saturday/Sunday with meaningful volume.
	if story, ok := findWeekendOnly(apps); ok {
		report.AppStory = story
		return
	}

	// 4. Brief infatuation: one month spike >= 20 followed by <= 5 in the next month.
	if story, ok := findBriefInfatuation(apps); ok {
		report.AppStory = story
		return
	}

	// 5. All-year companion: active in all 12 months.
	if story, ok := findAllYearCompanion(apps); ok {
		report.AppStory = story
		return
	}
}

func findRankReversal(apps []*appAccum) (AppStory, bool) {
	limit := min(8, len(apps))
	for i := 0; i < limit; i++ {
		for j := 0; j < limit; j++ {
			if i == j {
				continue
			}
			leader := apps[i]
			challenger := apps[j]
			if leader.launches < 20 || challenger.launches < 20 {
				continue
			}

			earlyLeadMonths := 0
			overtakeMonth := -1
			for m := 0; m < 12; m++ {
				if leader.monthly[m] > challenger.monthly[m]+2 && overtakeMonth < 0 {
					earlyLeadMonths++
				}
				if earlyLeadMonths >= 2 && challenger.monthly[m] > leader.monthly[m]+2 {
					// Confirm challenger stays >= leader in the following month (or at year end).
					if m == 11 || challenger.monthly[m+1] >= leader.monthly[m+1] {
						overtakeMonth = m + 1
						break
					}
				}
			}
			if overtakeMonth > 0 {
				return AppStory{
					Kind:           AppStoryRankReversal,
					PrimaryApp:     AppRef{ID: challenger.id, Name: challenger.name},
					SecondaryApp:   AppRef{ID: leader.id, Name: leader.name},
					PrimaryCurve:   challenger.monthly,
					SecondaryCurve: leader.monthly,
					FirstSeen:      challenger.firstSeen,
					OvertakeMonth:  overtakeMonth,
				}, true
			}
		}
	}
	return AppStory{}, false
}

func findInseparablePair(agg *aggregateContext, minCount int64) (AppStory, bool) {
	var bestPair pairKey
	var bestCount int64
	for pk, cnt := range agg.coLaunchCounts {
		if cnt > bestCount || (cnt == bestCount && pk.first < bestPair.first) {
			bestCount = cnt
			bestPair = pk
		}
	}
	if bestCount < minCount {
		return AppStory{}, false
	}
	return AppStory{
		Kind:         AppStoryInseparablePair,
		PrimaryApp:   AppRef{ID: bestPair.first, Name: agg.appNames[bestPair.first]},
		SecondaryApp: AppRef{ID: bestPair.second, Name: agg.appNames[bestPair.second]},
		PairCount:    bestCount,
	}, true
}

func findWeekendOnly(apps []*appAccum) (AppStory, bool) {
	for _, acc := range apps {
		if acc.launches < 15 {
			continue
		}
		if float64(acc.weekendLaunches)/float64(acc.launches) >= 0.75 {
			return AppStory{
				Kind:         AppStoryWeekendOnly,
				PrimaryApp:   AppRef{ID: acc.id, Name: acc.name},
				WeekendCount: acc.weekendLaunches,
				TotalCount:   acc.launches,
			}, true
		}
	}
	return AppStory{}, false
}

func findBriefInfatuation(apps []*appAccum) (AppStory, bool) {
	for _, acc := range apps {
		for m := 0; m < 11; m++ {
			if acc.monthly[m] >= 20 && acc.monthly[m+1] <= 5 {
				return AppStory{
					Kind:       AppStoryBriefInfatuation,
					PrimaryApp: AppRef{ID: acc.id, Name: acc.name},
					SpikeMonth: m + 1,
					SpikeCount: acc.monthly[m],
					AfterCount: acc.monthly[m+1],
				}, true
			}
		}
	}
	return AppStory{}, false
}

func findAllYearCompanion(apps []*appAccum) (AppStory, bool) {
	for _, acc := range apps {
		activeMonths := 0
		for m := 0; m < 12; m++ {
			if acc.monthly[m] > 0 {
				activeMonths++
			}
		}
		if activeMonths == 12 {
			return AppStory{
				Kind:       AppStoryAllYearCompanion,
				PrimaryApp: AppRef{ID: acc.id, Name: acc.name},
				TotalCount: acc.launches,
			}, true
		}
	}
	return AppStory{}, false
}

func selectToolStory(report *YearReport) {
	if len(report.TopPlugins) == 0 {
		return
	}

	// 1. Growing habit: one plugin grew >= 3x between its first active month and its latest active month.
	for _, p := range report.TopPlugins {
		if p.Count < 15 {
			continue
		}
		firstMonth, lastMonth := -1, -1
		for m := 0; m < 12; m++ {
			if p.Monthly[m] > 0 {
				if firstMonth < 0 {
					firstMonth = m
				}
				lastMonth = m
			}
		}
		if firstMonth >= 0 && lastMonth > firstMonth && p.Monthly[lastMonth] >= p.Monthly[firstMonth]*3 && p.Monthly[lastMonth] >= 12 {
			report.ToolStory = ToolStory{
				Kind:       ToolStoryGrowingHabit,
				PluginID:   p.ID,
				PluginName: p.Name,
				EarlyMonth: firstMonth + 1,
				LateMonth:  lastMonth + 1,
				EarlyCount: p.Monthly[firstMonth],
				LateCount:  p.Monthly[lastMonth],
				Monthly:    p.Monthly,
				ActiveDays: p.ActiveDays,
			}
			return
		}
	}

	// 2. Plugin exploration & retention.
	if report.TotalTriedPlugins >= 5 && report.RetainedLatePlugins >= 2 {
		top := report.TopPlugins[0]
		report.ToolStory = ToolStory{
			Kind:          ToolStoryPluginExploration,
			PluginID:      top.ID,
			PluginName:    top.Name,
			TriedCount:    report.TotalTriedPlugins,
			RetainedCount: report.RetainedLatePlugins,
		}
		return
	}

	// 3. Frequent days for the top plugin.
	top := report.TopPlugins[0]
	report.ToolStory = ToolStory{
		Kind:       ToolStoryFrequentDays,
		PluginID:   top.ID,
		PluginName: top.Name,
		ActiveDays: top.ActiveDays,
		LateCount:  top.Count,
	}
}

func selectShiftStory(report *YearReport) {
	// 1. Newcomer: started late in the year or very few active days.
	if report.ActiveDays <= 14 || report.CoverageStart.Month() >= 11 && report.ActiveDays <= 35 {
		report.ShiftStory = ShiftStory{
			Kind:       ShiftStoryNewcomer,
			FirstDate:  report.CoverageStart.Format("2006-01-02"),
			TotalOpens: report.TotalOpens,
		}
		return
	}

	// 2. Returner: had a long gap (>= 21 days) and actually returned on a later active day.
	if report.QuietGap.Valid && report.QuietGap.Returned && report.QuietGap.ReturnDate != "" && report.QuietGap.Days >= 21 {
		report.ShiftStory = ShiftStory{
			Kind:       ShiftStoryReturner,
			GapDays:    report.QuietGap.Days,
			ReturnDate: report.QuietGap.ReturnDate,
		}
		return
	}

	// Find first and last months with recorded operations.
	firstM, lastM := -1, -1
	for m := 0; m < 12; m++ {
		total := report.MonthlyOps[m].AppLaunches + report.MonthlyOps[m].OtherActions
		if total > 0 {
			if firstM < 0 {
				firstM = m
			}
			lastM = m
		}
	}

	if firstM >= 0 && lastM > firstM {
		earlyTotal := report.MonthlyOps[firstM].AppLaunches + report.MonthlyOps[firstM].OtherActions
		lateTotal := report.MonthlyOps[lastM].AppLaunches + report.MonthlyOps[lastM].OtherActions
		if earlyTotal >= 5 && lateTotal >= 5 {
			earlyAppPct := float64(report.MonthlyOps[firstM].AppLaunches) / float64(earlyTotal)
			lateAppPct := float64(report.MonthlyOps[lastM].AppLaunches) / float64(lateTotal)
			if earlyAppPct >= 0.70 && earlyAppPct-lateAppPct >= 0.25 {
				report.ShiftStory = ShiftStory{
					Kind:          ShiftStoryLauncherToToolbox,
					EarlyMonth:    firstM + 1,
					LateMonth:     lastM + 1,
					EarlyAppRatio: int(math.Round(earlyAppPct * 10)),
					LateAppRatio:  int(math.Round(lateAppPct * 10)),
				}
				return
			}
		}
	}

	// 4. Growing frequency: late-period daily opens significantly higher than early-period.
	if firstM >= 0 && lastM > firstM {
		earlyAvg := avgOpensInMonth(report, firstM)
		lateAvg := avgOpensInMonth(report, lastM)
		if earlyAvg > 0 && lateAvg >= earlyAvg*1.8 && lateAvg-earlyAvg >= 5 {
			report.ShiftStory = ShiftStory{
				Kind:          ShiftStoryGrowingFrequency,
				EarlyMonth:    firstM + 1,
				LateMonth:     lastM + 1,
				EarlyDailyAvg: earlyAvg,
				LateDailyAvg:  lateAvg,
			}
			return
		}
	}

	// 5. Focused launcher: >= 85% of total recorded operations are app launches.
	totalOps := report.TotalAppLaunches + report.TotalActions
	if totalOps > 0 {
		pct := int(math.Round(float64(report.TotalAppLaunches) / float64(totalOps) * 100))
		if pct >= 85 {
			report.ShiftStory = ShiftStory{
				Kind:           ShiftStoryFocusedLauncher,
				FocusedPercent: pct,
			}
			return
		}
	}

	report.ShiftStory = ShiftStory{
		Kind:       ShiftStorySteadyYear,
		TotalOpens: report.TotalOpens,
	}
}

func avgOpensInMonth(report *YearReport, monthZeroBased int) float64 {
	var sum int64
	var days int
	targetMonth := monthZeroBased + 1
	for _, d := range report.Days {
		if d.Count == 0 {
			continue
		}
		// Date format is YYYY-MM-DD.
		m := int(d.Date[5]-'0')*10 + int(d.Date[6]-'0')
		if m == targetMonth {
			sum += d.Count
			days++
		}
	}
	if days == 0 {
		return 0
	}
	return float64(sum) / float64(days)
}

func buildHighlights(report *YearReport) {
	items := make([]HighlightItem, 0, 4)

	if len(report.TopApps) > 0 && report.LongestCompanion != nil {
		items = append(items, HighlightItem{
			Kind:          HighlightLaunchVsCompanion,
			PrimaryName:   report.TopApps[0].Name,
			SecondaryName: report.LongestCompanion.Name,
			CountA:        report.TopApps[0].Launches,
			CountB:        int64(report.LongestCompanion.ActiveDays),
		})
	}

	if report.AppStory.Kind == AppStoryRankReversal || report.AppStory.Kind == AppStoryInseparablePair || report.AppStory.Kind == AppStoryWeekendOnly {
		items = append(items, HighlightItem{
			Kind:          HighlightAppStory,
			PrimaryName:   report.AppStory.PrimaryApp.Name,
			SecondaryName: report.AppStory.SecondaryApp.Name,
			CountA:        report.AppStory.PairCount,
			CountB:        report.AppStory.WeekendCount,
			MonthA:        report.AppStory.OvertakeMonth,
		})
	}

	if report.WorkdayWeekend.HasComparison && report.WorkdayWeekend.DiffMinutes >= 30 {
		items = append(items, HighlightItem{
			Kind:   HighlightWorkdayWeekend,
			CountA: int64(report.WorkdayWeekend.DiffMinutes),
		})
	}

	if report.BusiestDay.Count > 0 {
		items = append(items, HighlightItem{
			Kind:        HighlightBusiestDay,
			PrimaryName: report.BusiestDay.Date,
			CountA:      report.BusiestDay.Count,
		})
	}

	report.Highlights = items
}
