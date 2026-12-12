package decoration

import (
	"testing"
	"time"
)

// Boundary checks use the same instant in different time zones as well as a
// second, cross-year holiday with both dates included.
func TestHolidayCalendar(t *testing.T) {
	open := time.Date(2026, 12, 1, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	end := open.AddDate(0, 0, 25)
	for _, now := range []time.Time{open, end.Add(-time.Nanosecond), open.AddDate(1, 0, 0)} {
		d, period := Active(now)
		from := open.AddDate(now.Year()-open.Year(), 0, 0)
		if d != &christmasSnow || d.NameKey == "" || !period.From.Equal(from) || !period.Through.Equal(from.AddDate(0, 0, 24)) {
			t.Fatalf("incorrect December occurrence on %v: %+v", now, period)
		}
	}
	for _, now := range []time.Time{open.UTC(), end} {
		if d, _ := Active(now); d != nil {
			t.Fatalf("unexpected decoration on %v", now)
		}
	}
	newYear := Definition{PeriodStartingIn: annualPeriod{monthDay{time.December, 30}, monthDay{time.January, 2}}.startingIn}
	original := calendar
	register(&newYear)
	t.Cleanup(func() { calendar = original })
	for _, day := range []int{29, 30, 31, 32, 33, 34} {
		date := time.Date(2026, time.December, day, 12, 0, 0, 0, time.UTC)
		d, period := Active(date)
		if day >= 30 && day <= 33 {
			if d != &newYear || period.From.Format(time.DateOnly) != "2026-12-30" || period.Through.Format(time.DateOnly) != "2027-01-02" {
				t.Errorf("incorrect cross-year occurrence on %s: %+v", date, period)
			}
		} else if d != nil {
			t.Errorf("unexpected decoration on %s", date)
		}
	}
}
