package wrapped

import (
	"context"
	"errors"
	"sort"
	"time"
	"wox/analytics"

	"gorm.io/gorm"
)

const (
	coLaunchWindowMs  = int64(60 * 1000)
	milestoneWindowMs = int64(60 * 1000)
	minEligibleOpens  = 1
)

type dayAccum struct {
	opens        int64
	appCounts    map[string]int64
	pluginCounts map[string]int64
}

type hourAccum struct {
	opens        int64
	appCounts    map[string]int64
	pluginCounts map[string]int64
}

type appAccum struct {
	id              string
	name            string
	launches        int64
	days            map[string]struct{}
	monthly         [12]int64
	weekendLaunches int64
	firstSeen       time.Time
}

type pluginAccum struct {
	id      string
	name    string
	count   int64
	days    map[string]struct{}
	monthly [12]int64
}

type pairKey struct {
	first  string
	second string
}

type aggregateContext struct {
	appNames             map[string]string
	pluginNames          map[string]string
	appMap               map[string]*appAccum
	pluginMap            map[string]*pluginAccum
	coLaunchCounts       map[pairKey]int64
	firstOpenDay         string
	lastOpenDay          string
	latestActiveMonth    int
	longestGapDays       int
	longestGapStart      string
	longestGapEnd        string
	longestGapReturnDate string
	longestGapReturned   bool
	lateNightOpens       int64
	latestNightScore     int
	latestNightTime      string
	latestNightAppID     string
}

// BuildYearReport aggregates all local analytics events for year into one consistent YearReport.
func BuildYearReport(ctx context.Context, db *gorm.DB, year int, now time.Time) (YearReport, error) {
	if db == nil {
		return YearReport{}, errors.New("database is not initialized")
	}

	loc := now.Local().Location()
	yearStart := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	yearEnd := time.Date(year, time.December, 31, 23, 59, 59, 999999999, loc)
	coverageEnd := yearEnd
	if now.Local().Year() == year && now.Local().Before(yearEnd) {
		coverageEnd = now.Local()
	}

	var events []analytics.Event
	if err := db.WithContext(ctx).
		Where("timestamp >= ? AND timestamp <= ?", yearStart.UnixMilli(), yearEnd.UnixMilli()).
		Order("timestamp ASC, id ASC").
		Find(&events).Error; err != nil {
		return YearReport{}, err
	}

	report := YearReport{
		Year:          year,
		CoverageStart: yearStart,
		CoverageEnd:   coverageEnd,
		PeakHour:      -1,
	}
	for i := range report.Hours {
		report.Hours[i].Hour = i
	}

	totalDays := int(yearEnd.Sub(yearStart)/(24*time.Hour)) + 1
	report.Days = make([]DayBucket, totalDays)
	dayIndexByDate := make(map[string]int, totalDays)
	dayAccums := make([]dayAccum, totalDays)
	for i := 0; i < totalDays; i++ {
		d := yearStart.AddDate(0, 0, i).Format("2006-01-02")
		report.Days[i].Date = d
		dayIndexByDate[d] = i
	}

	var hourAccums [24]hourAccum
	agg := aggregateContext{
		appNames:          make(map[string]string),
		pluginNames:       make(map[string]string),
		appMap:            make(map[string]*appAccum),
		pluginMap:         make(map[string]*pluginAccum),
		coLaunchCounts:    make(map[pairKey]int64),
		latestActiveMonth: -1,
		latestNightScore:  -1,
	}

	openEvents := make([]analytics.Event, 0, len(events)/2)
	workdayFirstMin := make(map[string]int)
	weekendFirstMin := make(map[string]int)
	workdayApps := make(map[string]int64)
	weekendApps := make(map[string]int64)

	var lastAppID string
	var lastAppTs int64

	for idx, ev := range events {
		t := time.UnixMilli(ev.Timestamp).In(loc)
		dateStr := t.Format("2006-01-02")
		dayIdx, ok := dayIndexByDate[dateStr]
		if !ok {
			continue
		}
		monthIdx := int(t.Month()) - 1
		if monthIdx > agg.latestActiveMonth {
			agg.latestActiveMonth = monthIdx
		}
		isWeekend := t.Weekday() == time.Saturday || t.Weekday() == time.Sunday

		switch ev.EventType {
		case analytics.EventTypeUIOpened:
			report.TotalOpens++
			openEvents = append(openEvents, ev)
			if agg.firstOpenDay == "" {
				agg.firstOpenDay = dateStr
				report.CoverageStart = t
			}
			agg.lastOpenDay = dateStr

			dayAccums[dayIdx].opens++
			hour := t.Hour()
			hourAccums[hour].opens++
			weekIdx := min(51, (t.YearDay()-1)/7)
			report.Weeks[weekIdx]++

			minuteOfDay := t.Hour()*60 + t.Minute()
			if t.Hour() >= 22 || t.Hour() < 4 {
				agg.lateNightOpens++
			}
			if isWeekend {
				if _, exists := weekendFirstMin[dateStr]; !exists {
					weekendFirstMin[dateStr] = minuteOfDay
				}
			} else {
				if _, exists := workdayFirstMin[dateStr]; !exists {
					workdayFirstMin[dateStr] = minuteOfDay
				}
			}

		case analytics.EventTypeAppLaunched:
			report.TotalAppLaunches++
			report.MonthlyOps[monthIdx].AppLaunches++
			name := ev.SubjectName
			if name == "" {
				name = ev.SubjectID
			}
			agg.appNames[ev.SubjectID] = name

			if dayAccums[dayIdx].appCounts == nil {
				dayAccums[dayIdx].appCounts = make(map[string]int64)
			}
			dayAccums[dayIdx].appCounts[ev.SubjectID]++

			hour := t.Hour()
			if hourAccums[hour].appCounts == nil {
				hourAccums[hour].appCounts = make(map[string]int64)
			}
			hourAccums[hour].appCounts[ev.SubjectID]++

			if isWeekend {
				weekendApps[ev.SubjectID]++
			} else {
				workdayApps[ev.SubjectID]++
			}

			acc, exists := agg.appMap[ev.SubjectID]
			if !exists {
				acc = &appAccum{
					id:        ev.SubjectID,
					name:      name,
					days:      make(map[string]struct{}),
					firstSeen: t,
				}
				agg.appMap[ev.SubjectID] = acc
			}
			acc.name = name
			acc.launches++
			acc.days[dateStr] = struct{}{}
			acc.monthly[monthIdx]++
			if isWeekend {
				acc.weekendLaunches++
			}

			if lastAppID != "" && lastAppID != ev.SubjectID && ev.Timestamp-lastAppTs <= coLaunchWindowMs {
				agg.coLaunchCounts[pairKey{first: lastAppID, second: ev.SubjectID}]++
			}
			lastAppID = ev.SubjectID
			lastAppTs = ev.Timestamp

			// Track the latest night moment (22:30..03:59), shifting 00..03 past 24:00 so 01:15 beats 23:40.
			if (t.Hour() == 22 && t.Minute() >= 30) || t.Hour() == 23 || t.Hour() < 4 {
				score := t.Hour()*60 + t.Minute()
				if t.Hour() < 4 {
					score += 24 * 60
				}
				if score > agg.latestNightScore {
					agg.latestNightScore = score
					agg.latestNightTime = t.Format("15:04")
					agg.latestNightAppID = ev.SubjectID
				}
			}

		case analytics.EventTypeActionExecuted:
			report.TotalActions++
			report.MonthlyOps[monthIdx].OtherActions++
			name := ev.SubjectName
			if name == "" {
				name = ev.SubjectID
			}
			agg.pluginNames[ev.SubjectID] = name

			if dayAccums[dayIdx].pluginCounts == nil {
				dayAccums[dayIdx].pluginCounts = make(map[string]int64)
			}
			dayAccums[dayIdx].pluginCounts[ev.SubjectID]++

			hour := t.Hour()
			if hourAccums[hour].pluginCounts == nil {
				hourAccums[hour].pluginCounts = make(map[string]int64)
			}
			hourAccums[hour].pluginCounts[ev.SubjectID]++

			pAcc, exists := agg.pluginMap[ev.SubjectID]
			if !exists {
				pAcc = &pluginAccum{
					id:   ev.SubjectID,
					name: name,
					days: make(map[string]struct{}),
				}
				agg.pluginMap[ev.SubjectID] = pAcc
			}
			pAcc.name = name
			pAcc.count++
			pAcc.days[dateStr] = struct{}{}
			pAcc.monthly[monthIdx]++
		}

		// Record milestone correlation if this event just completed a round UI open.
		_ = idx
	}

	report.Eligible = report.TotalOpens >= minEligibleOpens
	if !report.Eligible {
		return report, nil
	}

	finalizeDaysAndStreaks(&report, dayAccums, &agg, dayIndexByDate)
	report.DailyAvgOpens = float64(report.TotalOpens) / float64(max(1, report.ActiveDays))
	report.IsShortTerm = report.ActiveDays <= 14
	report.HasEarlierHistory = detectEarlierHistory(ctx, db, yearStart, report.CoverageStart)
	finalizeHours(&report, hourAccums, &agg)
	finalizeLateNight(&report, &agg)
	finalizeBusiestDay(&report, dayAccums, &agg, dayIndexByDate)
	finalizeMilestone(&report, events, openEvents, loc, &agg)
	finalizeWorkdayWeekend(&report, workdayFirstMin, weekendFirstMin, workdayApps, weekendApps, &agg)
	finalizeAppsAndPlugins(&report, &agg)
	PopulateStories(&report, &agg)

	return report, nil
}

func finalizeDaysAndStreaks(report *YearReport, dayAccums []dayAccum, agg *aggregateContext, dayIndexByDate map[string]int) {
	firstIdx := 0
	if idx, ok := dayIndexByDate[agg.firstOpenDay]; ok {
		firstIdx = idx
	}
	endIdx := len(report.Days) - 1
	endDate := report.CoverageEnd.Format("2006-01-02")
	if idx, ok := dayIndexByDate[endDate]; ok {
		endIdx = idx
	}

	curStreak := 0
	curStreakStart := ""
	curGap := 0
	curGapStart := ""

	for i := 0; i < len(report.Days); i++ {
		da := dayAccums[i]
		report.Days[i].Count = da.opens
		if id, _ := maxMapEntry(da.appCounts); id != "" {
			report.Days[i].TopAppID = id
			report.Days[i].TopAppName = agg.appNames[id]
		}
		if id, _ := maxMapEntry(da.pluginCounts); id != "" {
			report.Days[i].TopPluginID = id
			report.Days[i].TopPluginName = agg.pluginNames[id]
		}

		if da.opens > 0 {
			report.ActiveDays++
			if curStreak == 0 {
				curStreakStart = report.Days[i].Date
			}
			curStreak++
			if curStreak > report.LongestStreak {
				report.LongestStreak = curStreak
				report.StreakStartDate = curStreakStart
				report.StreakEndDate = report.Days[i].Date
			}

			if curGap > agg.longestGapDays {
				agg.longestGapDays = curGap
				agg.longestGapStart = curGapStart
				agg.longestGapEnd = report.Days[i-1].Date
				agg.longestGapReturnDate = report.Days[i].Date
				agg.longestGapReturned = true
			}
			curGap = 0
			curGapStart = ""
		} else {
			curStreak = 0
			curStreakStart = ""
			if i > firstIdx && i <= endIdx {
				if curGap == 0 {
					curGapStart = report.Days[i].Date
				}
				curGap++
			}
		}
	}

	// Also consider trailing silence between lastOpenDay and coverageEnd.
	if curGap > agg.longestGapDays && endIdx >= firstIdx {
		agg.longestGapDays = curGap
		agg.longestGapStart = curGapStart
		agg.longestGapEnd = report.Days[endIdx].Date
		agg.longestGapReturnDate = ""
		agg.longestGapReturned = false
	}

	if agg.longestGapDays >= 3 && agg.longestGapStart != "" {
		startCol := dayIndexByDate[agg.longestGapStart] / 7
		endCol := dayIndexByDate[agg.longestGapEnd] / 7
		report.QuietGap = QuietGapReport{
			Valid:      true,
			StartDate:  agg.longestGapStart,
			EndDate:    agg.longestGapEnd,
			ReturnDate: agg.longestGapReturnDate,
			Returned:   agg.longestGapReturned,
			Days:       agg.longestGapDays,
			StartCol:   startCol,
			EndCol:     endCol,
		}
	}
}

func finalizeLateNight(report *YearReport, agg *aggregateContext) {
	if agg.lateNightOpens < 3 || agg.latestNightAppID == "" {
		return
	}
	report.LateNight = LateNightReport{
		Valid: true,
		Time:  agg.latestNightTime,
		Count: agg.lateNightOpens,
		App:   AppRef{ID: agg.latestNightAppID, Name: agg.appNames[agg.latestNightAppID]},
	}
}

// detectEarlierHistory checks whether this database shows signs of Wox usage before the
// current year's analytics coverage, so short-term analytics are not mislabeled as new users.
func detectEarlierHistory(ctx context.Context, db *gorm.DB, yearStart, coverageStart time.Time) bool {
	if db == nil {
		return false
	}
	var priorEventCount int64
	if err := db.WithContext(ctx).Model(&analytics.Event{}).
		Where("timestamp < ?", yearStart.UnixMilli()).
		Limit(1).
		Count(&priorEventCount).Error; err == nil && priorEventCount > 0 {
		return true
	}

	cutoff := coverageStart.AddDate(0, 0, -7)
	cutoffMs := cutoff.UnixMilli()

	if db.Migrator().HasTable("homepage_records") {
		var cnt int64
		if err := db.WithContext(ctx).Table("homepage_records").
			Where("created_at < ?", cutoff).
			Limit(1).
			Count(&cnt).Error; err == nil && cnt > 0 {
			return true
		}
	}
	if db.Migrator().HasTable("oplogs") {
		var cnt int64
		if err := db.WithContext(ctx).Table("oplogs").
			Where("timestamp > 0 AND timestamp < ?", cutoffMs).
			Limit(1).
			Count(&cnt).Error; err == nil && cnt > 0 {
			return true
		}
	}
	if db.Migrator().HasTable("migration_records") {
		var cnt int64
		if err := db.WithContext(ctx).Table("migration_records").
			Where("applied_at > 0 AND applied_at < ?", cutoffMs).
			Limit(1).
			Count(&cnt).Error; err == nil && cnt > 0 {
			return true
		}
	}
	return false
}

func finalizeHours(report *YearReport, hourAccums [24]hourAccum, agg *aggregateContext) {
	maxHourCount := int64(0)
	for h := 0; h < 24; h++ {
		ha := hourAccums[h]
		report.Hours[h].Count = ha.opens
		if id, _ := maxMapEntry(ha.appCounts); id != "" {
			report.Hours[h].TopAppID = id
			report.Hours[h].TopAppName = agg.appNames[id]
		}
		if id, _ := maxMapEntry(ha.pluginCounts); id != "" {
			report.Hours[h].TopPluginID = id
			report.Hours[h].TopPluginName = agg.pluginNames[id]
		}
		if ha.opens > maxHourCount {
			maxHourCount = ha.opens
			report.PeakHour = h
		}
	}
}

func finalizeBusiestDay(report *YearReport, dayAccums []dayAccum, agg *aggregateContext, dayIndexByDate map[string]int) {
	bestIdx := -1
	bestCount := int64(0)
	for i := range dayAccums {
		if dayAccums[i].opens > bestCount {
			bestCount = dayAccums[i].opens
			bestIdx = i
		}
	}
	if bestIdx < 0 || bestCount == 0 {
		return
	}

	avg := float64(report.TotalOpens) / float64(max(1, report.ActiveDays))
	multiplier := 1.0
	if avg > 0 {
		multiplier = float64(bestCount) / avg
	}

	breakdown := make([]NamedCount, 0)
	for id, cnt := range dayAccums[bestIdx].appCounts {
		breakdown = append(breakdown, NamedCount{Name: agg.appNames[id], Count: cnt})
	}
	for id, cnt := range dayAccums[bestIdx].pluginCounts {
		breakdown = append(breakdown, NamedCount{Name: agg.pluginNames[id], Count: cnt})
	}
	sort.Slice(breakdown, func(i, j int) bool {
		if breakdown[i].Count != breakdown[j].Count {
			return breakdown[i].Count > breakdown[j].Count
		}
		return breakdown[i].Name < breakdown[j].Name
	})
	if len(breakdown) > 3 {
		breakdown = breakdown[:3]
	}

	_ = dayIndexByDate
	report.BusiestDay = BusiestDayReport{
		Date:       report.Days[bestIdx].Date,
		Count:      bestCount,
		Multiplier: multiplier,
		Breakdown:  breakdown,
	}
}

func finalizeMilestone(report *YearReport, allEvents []analytics.Event, openEvents []analytics.Event, loc *time.Location, agg *aggregateContext) {
	thresholds := []int64{50000, 20000, 10000, 5000, 2000, 1000, 500, 100}
	var chosenThreshold int64
	for _, th := range thresholds {
		if report.TotalOpens >= th {
			chosenThreshold = th
			break
		}
	}
	if chosenThreshold == 0 || int64(len(openEvents)) < chosenThreshold {
		return
	}

	targetOpen := openEvents[chosenThreshold-1]
	// Find the nearest subsequent app launch or plugin action within 60 seconds.
	startIdx := sort.Search(len(allEvents), func(i int) bool {
		return allEvents[i].Timestamp >= targetOpen.Timestamp
	})

	var appName, actionName string
	for i := startIdx; i < len(allEvents); i++ {
		ev := allEvents[i]
		if ev.Timestamp-targetOpen.Timestamp > milestoneWindowMs {
			break
		}
		if ev.EventType == analytics.EventTypeAppLaunched && appName == "" {
			appName = agg.appNames[ev.SubjectID]
			if appName == "" {
				appName = ev.SubjectName
			}
			break
		}
		if ev.EventType == analytics.EventTypeActionExecuted && actionName == "" {
			actionName = agg.pluginNames[ev.SubjectID]
			if actionName == "" {
				actionName = ev.SubjectName
			}
			break
		}
	}

	report.Milestone = MilestoneReport{
		Valid:      appName != "" || actionName != "",
		Number:     chosenThreshold,
		Timestamp:  time.UnixMilli(targetOpen.Timestamp).In(loc),
		AppName:    appName,
		ActionName: actionName,
	}
}

func finalizeWorkdayWeekend(
	report *YearReport,
	workdayFirstMin map[string]int,
	weekendFirstMin map[string]int,
	workdayApps map[string]int64,
	weekendApps map[string]int64,
	agg *aggregateContext,
) {
	if len(workdayFirstMin) == 0 || len(weekendFirstMin) == 0 {
		return
	}

	wdMedian := medianInts(mapValuesInt(workdayFirstMin))
	weMedian := medianInts(mapValuesInt(weekendFirstMin))
	wdAppID, _ := maxMapEntry(workdayApps)
	weAppID, _ := maxMapEntry(weekendApps)

	report.WorkdayWeekend = WorkdayWeekendReport{
		HasComparison:      true,
		WorkdayFirstMinute: wdMedian,
		WeekendFirstMinute: weMedian,
		DiffMinutes:        weMedian - wdMedian,
		WorkdayTopApp:      AppRef{ID: wdAppID, Name: agg.appNames[wdAppID]},
		WeekendTopApp:      AppRef{ID: weAppID, Name: agg.appNames[weAppID]},
	}
}

func finalizeAppsAndPlugins(report *YearReport, agg *aggregateContext) {
	apps := make([]AppSummary, 0, len(agg.appMap))
	for _, acc := range agg.appMap {
		apps = append(apps, AppSummary{
			ID:              acc.id,
			Name:            acc.name,
			Category:        ClassifyApp(acc.id, acc.name),
			Launches:        acc.launches,
			ActiveDays:      len(acc.days),
			Monthly:         acc.monthly,
			WeekendLaunches: acc.weekendLaunches,
			FirstSeen:       acc.firstSeen,
		})
	}
	sort.Slice(apps, func(i, j int) bool {
		if apps[i].Launches != apps[j].Launches {
			return apps[i].Launches > apps[j].Launches
		}
		if apps[i].ActiveDays != apps[j].ActiveDays {
			return apps[i].ActiveDays > apps[j].ActiveDays
		}
		return apps[i].Name < apps[j].Name
	})

	report.DistinctApps = len(apps)
	if len(apps) > 0 {
		companionIdx := 0
		for i := 1; i < len(apps); i++ {
			if apps[i].ActiveDays > apps[companionIdx].ActiveDays {
				companionIdx = i
			}
		}
		if companionIdx != 0 && apps[companionIdx].ActiveDays > apps[0].ActiveDays {
			copyApp := apps[companionIdx]
			report.LongestCompanion = &copyApp
		}
	}
	if len(apps) > 5 {
		report.TopApps = apps[:5]
	} else {
		report.TopApps = apps
	}
	wallAppCount := min(40, len(apps))
	report.WallApps = make([]AppRef, 0, wallAppCount)
	for i := 0; i < wallAppCount; i++ {
		report.WallApps = append(report.WallApps, AppRef{ID: apps[i].ID, Name: apps[i].Name})
	}

	plugins := make([]PluginSummary, 0, len(agg.pluginMap))
	retained := 0
	for _, pAcc := range agg.pluginMap {
		plugins = append(plugins, PluginSummary{
			ID:         pAcc.id,
			Name:       pAcc.name,
			Count:      pAcc.count,
			ActiveDays: len(pAcc.days),
			Monthly:    pAcc.monthly,
		})
		if agg.latestActiveMonth >= 0 && pAcc.monthly[agg.latestActiveMonth] > 0 {
			retained++
		}
	}
	sort.Slice(plugins, func(i, j int) bool {
		if plugins[i].Count != plugins[j].Count {
			return plugins[i].Count > plugins[j].Count
		}
		if plugins[i].ActiveDays != plugins[j].ActiveDays {
			return plugins[i].ActiveDays > plugins[j].ActiveDays
		}
		return plugins[i].Name < plugins[j].Name
	})

	report.DistinctPlugins = len(plugins)
	report.TotalTriedPlugins = len(plugins)
	report.RetainedLatePlugins = retained
	if len(plugins) > 6 {
		report.TopPlugins = plugins[:6]
	} else {
		report.TopPlugins = plugins
	}
	wallPluginCount := min(40, len(plugins))
	report.WallPlugins = make([]AppRef, 0, wallPluginCount)
	for i := 0; i < wallPluginCount; i++ {
		report.WallPlugins = append(report.WallPlugins, AppRef{ID: plugins[i].ID, Name: plugins[i].Name})
	}
}

func maxMapEntry(counts map[string]int64) (string, int64) {
	var bestKey string
	var bestVal int64
	for k, v := range counts {
		if v > bestVal || (v == bestVal && k < bestKey) {
			bestVal = v
			bestKey = k
		}
	}
	return bestKey, bestVal
}

func mapValuesInt(m map[string]int) []int {
	out := make([]int, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func medianInts(vals []int) int {
	if len(vals) == 0 {
		return 0
	}
	sort.Ints(vals)
	mid := len(vals) / 2
	if len(vals)%2 == 1 {
		return vals[mid]
	}
	return (vals[mid-1] + vals[mid]) / 2
}
