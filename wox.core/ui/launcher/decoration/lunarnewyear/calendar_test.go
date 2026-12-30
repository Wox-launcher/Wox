package lunarnewyear_test

import (
	"testing"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/calendar"
	"wox/ui/launcher/decoration/lunarnewyear"
)

func TestLunarNewYearCalendar(t *testing.T) {
	loc := time.FixedZone("UTC+8", 8*3600)
	cases := []struct {
		year        int
		wantFrom    string
		wantThrough string
	}{
		{2023, "2023-01-19", "2023-02-05"},
		{2024, "2024-02-07", "2024-02-24"},
		{2030, "2030-01-31", "2030-02-17"},
		{2033, "2033-01-28", "2033-02-14"},
		{2034, "2034-02-16", "2034-03-05"},
		{2035, "2035-02-05", "2035-02-22"},
		{2025, "2025-01-27", "2025-02-12"},
		{2026, "2026-02-15", "2026-03-03"},
		{2027, "2027-02-04", "2027-02-20"},
		{2028, "2028-01-24", "2028-02-09"},
		{2029, "2029-02-11", "2029-02-27"},
	}

	for _, tc := range cases {
		p := lunarnewyear.Definition.PeriodStartingIn(tc.year, loc)
		if p.From.Format(time.DateOnly) != tc.wantFrom || p.Through.Format(time.DateOnly) != tc.wantThrough {
			t.Fatalf("year %d: got %s..%s, want %s..%s",
				tc.year, p.From.Format(time.DateOnly), p.Through.Format(time.DateOnly), tc.wantFrom, tc.wantThrough)
		}

		for _, ctx := range []decoration.Context{
			{LangCode: "zh_CN", Timezone: "America/New_York"},
			{LangCode: "en_US", Timezone: "Asia/Shanghai"},
			{LangCode: "en_US", Timezone: "Asia/Taipei"},
			{LangCode: "en_US", Timezone: "Asia/Singapore"},
			{LangCode: "ko_KR", Timezone: "America/Los_Angeles"},
		} {
			if d, _ := calendar.Active(p.From, ctx); d != &lunarnewyear.Definition {
				t.Fatalf("year %d from (%v): expected lunarNewYear for %+v, got %+v", tc.year, p.From, ctx, d)
			}
			if d, _ := calendar.Active(p.Through, ctx); d != &lunarnewyear.Definition {
				t.Fatalf("year %d through (%v): expected lunarNewYear for %+v, got %+v", tc.year, p.Through, ctx, d)
			}
			if d, _ := calendar.Active(p.From.AddDate(0, 0, -1), ctx); d != nil {
				t.Fatalf("year %d before From: expected nil, got %+v", tc.year, d)
			}
			if d, _ := calendar.Active(p.Through.AddDate(0, 0, 1), ctx); d != nil {
				t.Fatalf("year %d after Through: expected nil, got %+v", tc.year, d)
			}
		}

		nonRegional := decoration.Context{LangCode: "en_US", Timezone: "America/New_York"}
		if d, _ := calendar.Active(p.From.AddDate(0, 0, 2), nonRegional); d != nil {
			t.Fatalf("year %d non-regional context: expected nil, got %+v", tc.year, d)
		}
	}

	for _, y := range []int{1999, 2105} {
		p := lunarnewyear.Definition.PeriodStartingIn(y, loc)
		if !p.Through.Before(p.From) {
			t.Fatalf("out-of-range year %d expected inverted empty period, got %+v", y, p)
		}
	}
}
