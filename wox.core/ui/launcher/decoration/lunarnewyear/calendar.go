package lunarnewyear

import (
	"time"

	"wox/ui/launcher/decoration"
)

const (
	lunarCalendarStartYear = 2020
	lunarCalendarEndYear   = 2100
)

type lunarNewYearEntry struct {
	month     time.Month
	day       uint8
	laYueDays uint8 // 29 or 30 days in preceding Lunar December (腊月)
}

// lunarNewYearDates records exact Chinese New Year (正月初一) Gregorian dates and
// preceding 腊月 month lengths for 2020..2100 (verified against HKO/ICU tables).
var lunarNewYearDates = [...]lunarNewYearEntry{
	// 2020..2029
	{time.January, 25, 30}, {time.February, 12, 30}, {time.February, 1, 29}, {time.January, 22, 30}, {time.February, 10, 30},
	{time.January, 29, 29}, {time.February, 17, 29}, {time.February, 6, 29}, {time.January, 26, 29}, {time.February, 13, 29},
	// 2030..2039
	{time.February, 3, 30}, {time.January, 23, 29}, {time.February, 11, 29}, {time.January, 31, 30}, {time.February, 19, 30},
	{time.February, 8, 30}, {time.January, 28, 30}, {time.February, 15, 30}, {time.February, 4, 30}, {time.January, 24, 29},
	// 2040..2049
	{time.February, 12, 29}, {time.February, 1, 29}, {time.January, 22, 30}, {time.February, 10, 30}, {time.January, 30, 30},
	{time.February, 17, 30}, {time.February, 6, 30}, {time.January, 26, 30}, {time.February, 14, 30}, {time.February, 2, 29},
	// 2050..2059
	{time.January, 23, 29}, {time.February, 11, 29}, {time.February, 1, 30}, {time.February, 19, 30}, {time.February, 8, 30},
	{time.January, 28, 30}, {time.February, 15, 29}, {time.February, 4, 30}, {time.January, 24, 29}, {time.February, 12, 29},
	// 2060..2069
	{time.February, 2, 29}, {time.January, 21, 29}, {time.February, 9, 29}, {time.January, 29, 29}, {time.February, 17, 30},
	{time.February, 5, 29}, {time.January, 26, 30}, {time.February, 14, 30}, {time.February, 3, 29}, {time.January, 23, 30},
	// 2070..2079
	{time.February, 11, 30}, {time.January, 31, 30}, {time.February, 19, 30}, {time.February, 7, 30}, {time.January, 27, 29},
	{time.February, 15, 29}, {time.February, 5, 30}, {time.January, 24, 29}, {time.February, 12, 29}, {time.February, 2, 30},
	// 2080..2089
	{time.January, 22, 30}, {time.February, 9, 30}, {time.January, 29, 30}, {time.February, 17, 30}, {time.February, 6, 29},
	{time.January, 26, 30}, {time.February, 14, 30}, {time.February, 3, 29}, {time.January, 24, 30}, {time.February, 10, 29},
	// 2090..2099
	{time.January, 30, 29}, {time.February, 18, 29}, {time.February, 7, 29}, {time.January, 27, 29}, {time.February, 15, 29},
	{time.February, 5, 30}, {time.January, 25, 29}, {time.February, 12, 30}, {time.February, 1, 30}, {time.January, 21, 30},
	// 2100
	{time.February, 9, 30},
}

// lunarNewYearPeriod returns the inclusive celebration window from Lunar Dec 28 (腊月廿八)
// through Lunar Jan 15 (正月十五) in the given Gregorian year and location.
func lunarNewYearPeriod(year int, loc *time.Location) decoration.Period {
	if year < lunarCalendarStartYear || year > lunarCalendarEndYear {
		return decoration.Period{
			From:    time.Date(year, time.January, 2, 0, 0, 0, 0, loc),
			Through: time.Date(year, time.January, 1, 0, 0, 0, 0, loc),
		}
	}
	entry := lunarNewYearDates[year-lunarCalendarStartYear]
	cny := time.Date(year, entry.month, int(entry.day), 0, 0, 0, 0, loc)
	// 腊月廿八 is 2 days before 正月初一 when 腊月 has 29 days, or 3 days before when it has 30 days.
	daysBefore := int(entry.laYueDays) - 27
	return decoration.Period{
		From:    cny.AddDate(0, 0, -daysBefore),
		Through: cny.AddDate(0, 0, 14),
	}
}
