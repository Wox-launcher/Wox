package calendar

import (
	"testing"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/christmas"

	"wox/ui/launcher/decoration/newyear"
)

// Boundary checks use the same instant in different time zones as well as a
// second, cross-year holiday with both dates included.
func TestHolidayCalendar(t *testing.T) {
	open := time.Date(2026, 12, 1, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	end := open.AddDate(0, 0, 25)
	for _, now := range []time.Time{open, end.Add(-time.Nanosecond), open.AddDate(1, 0, 0)} {
		d, period := Active(now, decoration.Context{})
		from := open.AddDate(now.Year()-open.Year(), 0, 0)
		if d != &christmas.Definition || d.NameKey == "" || !period.From.Equal(from) || !period.Through.Equal(from.AddDate(0, 0, 24)) {
			t.Fatalf("incorrect December occurrence on %v: %+v", now, period)
		}
	}
	for _, now := range []time.Time{open.UTC(), end} {
		if d, _ := Active(now, decoration.Context{}); d != nil {
			t.Fatalf("unexpected decoration on %v", now)
		}
	}
	nyOpen := time.Date(2026, 12, 30, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	if d, _ := Active(nyOpen.UTC(), decoration.Context{}); d != nil {
		t.Fatalf("unexpected decoration on %v", nyOpen.UTC())
	}
	for _, day := range []int{29, 30, 31, 32, 33, 34, 35} {
		date := time.Date(2026, time.December, day, 12, 0, 0, 0, time.UTC)
		d, period := Active(date, decoration.Context{})
		if day >= 30 && day <= 34 {
			if d != &newyear.Definition || d.NameKey != "i18n:ui_holiday_decoration_new_year" ||
				period.From.Format(time.DateOnly) != "2026-12-30" || period.Through.Format(time.DateOnly) != "2027-01-03" {
				t.Errorf("incorrect cross-year occurrence on %s: %+v", date, period)
			}
		} else if d != nil {
			t.Errorf("unexpected decoration on %s", date)
		}
	}
}

// Regional decorations filter by decoration.Context and take precedence over overlapping global decorations.
func TestRegionalDecorationPrecedence(t *testing.T) {
	regional := decoration.Definition{
		NameKey:          "i18n:test_regional",
		PeriodStartingIn: decoration.Annual(time.December, 31, time.January, 1),
		Audience:         decoration.AudienceChinese,
	}
	entries := append(All(), &regional)

	date := time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC)
	if d, _ := active(entries, date, decoration.Context{LangCode: "zh_CN", Timezone: "America/New_York"}); d != &regional {
		t.Fatalf("expected regional decoration for zh_CN, got %+v", d)
	}
	if d, _ := active(entries, date, decoration.Context{LangCode: "en_US", Timezone: "Asia/Shanghai"}); d != &regional {
		t.Fatalf("expected regional decoration for Asia/Shanghai, got %+v", d)
	}
	if d, _ := active(entries, date, decoration.Context{LangCode: "en_US", Timezone: "America/New_York"}); d != &newyear.Definition {
		t.Fatalf("expected global fallback for non-regional user, got %+v", d)
	}
}

func TestDecorationRegistryAllAndByID(t *testing.T) {
	all := All()
	if len(all) < 2 {
		t.Fatalf("expected at least 2 registered decorations, got %d", len(all))
	}
	seen := map[string]bool{}
	for _, d := range all {
		if d.ID == "" {
			t.Fatalf("decoration %+v has empty ID", d)
		}
		if seen[d.ID] {
			t.Fatalf("duplicate decoration ID %q", d.ID)
		}
		seen[d.ID] = true
		if ByID(d.ID) != d {
			t.Fatalf("ByID(%q) did not return registered definition", d.ID)
		}
	}
	for _, id := range []string{"winter_snow", "new_year", "lunar_new_year"} {
		if !seen[id] {
			t.Fatalf("missing expected decoration ID %q in All()", id)
		}
	}
	if ByID("") != nil || ByID("nonexistent") != nil {
		t.Fatal("ByID should return nil for empty or unknown IDs")
	}
}
