package decoration

import (
	"bytes"
	"testing"
	"time"

	ui "wox/ui/runtime"
)

// Boundary checks use the same instant in different time zones as well as a
// second, cross-year holiday with both dates included.
func TestHolidayCalendar(t *testing.T) {
	open := time.Date(2026, 12, 1, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	end := open.AddDate(0, 0, 25)
	for _, now := range []time.Time{open, end.Add(-time.Nanosecond), open.AddDate(1, 0, 0)} {
		d, period := Active(now, Context{})
		from := open.AddDate(now.Year()-open.Year(), 0, 0)
		if d != &christmasSnow || d.NameKey == "" || !period.From.Equal(from) || !period.Through.Equal(from.AddDate(0, 0, 24)) {
			t.Fatalf("incorrect December occurrence on %v: %+v", now, period)
		}
	}
	for _, now := range []time.Time{open.UTC(), end} {
		if d, _ := Active(now, Context{}); d != nil {
			t.Fatalf("unexpected decoration on %v", now)
		}
	}
	nyOpen := time.Date(2026, 12, 30, 0, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	if d, _ := Active(nyOpen.UTC(), Context{}); d != nil {
		t.Fatalf("unexpected decoration on %v", nyOpen.UTC())
	}
	for _, day := range []int{29, 30, 31, 32, 33, 34, 35} {
		date := time.Date(2026, time.December, day, 12, 0, 0, 0, time.UTC)
		d, period := Active(date, Context{})
		if day >= 30 && day <= 34 {
			if d != &newYearFireworks || d.NameKey != "i18n:ui_holiday_decoration_new_year" ||
				period.From.Format(time.DateOnly) != "2026-12-30" || period.Through.Format(time.DateOnly) != "2027-01-03" {
				t.Errorf("incorrect cross-year occurrence on %s: %+v", date, period)
			}
		} else if d != nil {
			t.Errorf("unexpected decoration on %s", date)
		}
	}
}

// Regional decorations filter by Context and take precedence over overlapping global decorations.
func TestRegionalDecorationPrecedence(t *testing.T) {
	regional := Definition{
		NameKey:          "i18n:test_regional",
		PeriodStartingIn: annualPeriod{monthDay{time.December, 31}, monthDay{time.January, 1}}.startingIn,
		Audience:         AudienceChinese,
	}
	original := calendar
	register(&regional)
	t.Cleanup(func() { calendar = original })

	date := time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC)
	if d, _ := Active(date, Context{LangCode: "zh_CN", Timezone: "America/New_York"}); d != &regional {
		t.Fatalf("expected regional decoration for zh_CN, got %+v", d)
	}
	if d, _ := Active(date, Context{LangCode: "en_US", Timezone: "Asia/Shanghai"}); d != &regional {
		t.Fatalf("expected regional decoration for Asia/Shanghai, got %+v", d)
	}
	if d, _ := Active(date, Context{LangCode: "en_US", Timezone: "America/New_York"}); d != &newYearFireworks {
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

// Rendering the same point in the timeline must give identical pixels after an idle trim.
func TestDecorationRebuildsImagesAfterIdle(t *testing.T) {
	for _, definition := range []*Definition{&christmasSnow, &newYearFireworks, &lunarNewYear} {
		t.Run(definition.ID, func(t *testing.T) {
			effect := definition.New()
			frame := Frame{FrameInfo: ui.FrameInfo{Size: ui.Size{Width: 500, Height: definition.Height}, Scale: 2},
				Now: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC), Elapsed: 11 * time.Minute, Density: 1, CornerRadius: 14, LauncherHeight: 200}
			draw := func() []byte {
				var list ui.DisplayList
				result := effect.Draw(&list, frame)
				result.Edge.Draw(&list)
				if list.ImageDrawCount() == 0 {
					t.Fatal("expected decorated frame")
				}
				renderer, err := ui.NewSoftwareRenderer(500, int(definition.Height))
				if err != nil {
					t.Fatal(err)
				}
				if err := renderer.Render(&list); err != nil {
					t.Fatal(err)
				}
				return renderer.RGBA().Pix
			}
			before := draw()
			effect.ReleaseImages()
			effect.ReleaseImages()
			switch e := effect.(type) {
			case *snowfall:
				if e.sprites != nil || e.bank != nil || e.icicles != nil || e.tip != nil {
					t.Fatal("snow textures retained")
				}
			case *newYearEffect:
				if e.sprites != nil || e.reflections != nil || e.train.atlas != nil || e.fish.atlas != nil || e.scenery.mountains != nil {
					t.Fatal("new year textures retained")
				}
			case *lunarNewYearEffect:
				if e.sprites != nil || e.reflections != nil || e.lion.atlas != nil || e.scenery.backdrop != nil {
					t.Fatal("lunar new year textures retained")
				}
			}
			if !bytes.Equal(before, draw()) {
				t.Fatal("redrawing after image release changed pixels")
			}
		})
	}
}
