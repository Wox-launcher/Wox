package edition2026

import (
	"testing"
	"time"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	wrappedui "wox/ui/wrapped"
	"wox/wrapped"

	"github.com/stretchr/testify/require"
)

func sampleTestReport() wrapped.YearReport {
	var hours [24]wrapped.HourBucket
	for i := 0; i < 24; i++ {
		hours[i] = wrapped.HourBucket{Hour: i, Count: int64((i%12 + 1) * 8), TopAppName: "VS Code", TopPluginName: "Clipboard"}
	}
	var weeks [52]int64
	for i := 0; i < 52; i++ {
		weeks[i] = int64(20 + (i*7)%60)
	}
	days := make([]wrapped.DayBucket, 365)
	for i := range days {
		days[i] = wrapped.DayBucket{
			Date:          time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local).AddDate(0, 0, i).Format("2006-01-02"),
			Count:         int64((i%5 + 1) * 6),
			TopAppName:    "VS Code",
			TopPluginName: "Clipboard",
		}
	}

	return wrapped.YearReport{
		Year:             2026,
		Eligible:         true,
		TotalOpens:       14820,
		TotalAppLaunches: 4210,
		TotalActions:     2185,
		ActiveDays:       312,
		DistinctApps:     39,
		DistinctPlugins:  16,
		LongestStreak:    42,
		Days:             days,
		Hours:            hours,
		PeakHour:         22,
		Weeks:            weeks,
		BusiestDay: wrapped.BusiestDayReport{
			Date:       "2026-08-14",
			Count:      142,
			Multiplier: 3.4,
			Breakdown:  []wrapped.NamedCount{{Name: "Terminal", Count: 38}, {Name: "Clipboard", Count: 26}},
		},
		QuietGap: wrapped.QuietGapReport{Valid: true, StartDate: "2026-07-18", EndDate: "2026-07-24", Days: 7, StartCol: 28, EndCol: 29},
		Milestone: wrapped.MilestoneReport{
			Valid:     true,
			Number:    10000,
			Timestamp: time.Date(2026, 12, 3, 15, 42, 0, 0, time.Local),
			AppName:   "Calculator",
		},
		WorkdayWeekend: wrapped.WorkdayWeekendReport{
			HasComparison:      true,
			WorkdayFirstMinute: 9*60 + 24,
			WeekendFirstMinute: 11*60 + 6,
			DiffMinutes:        102,
			WorkdayTopApp:      wrapped.AppRef{ID: "vscode", Name: "VS Code"},
			WeekendTopApp:      wrapped.AppRef{ID: "steam", Name: "Steam"},
		},
		TopApps: []wrapped.AppSummary{
			{ID: "vscode", Name: "VS Code", Launches: 1284, ActiveDays: 186},
			{ID: "wechat", Name: "WeChat", Launches: 642, ActiveDays: 298},
		},
		LongestCompanion: &wrapped.AppSummary{ID: "wechat", Name: "WeChat", Launches: 642, ActiveDays: 298},
		TopPlugins: []wrapped.PluginSummary{
			{ID: "clipboard", Name: "Clipboard History", Count: 892, ActiveDays: 140},
			{ID: "files", Name: "File Search", Count: 614, ActiveDays: 120},
		},
		AppStory: wrapped.AppStory{
			Kind:           wrapped.AppStoryRankReversal,
			PrimaryApp:     wrapped.AppRef{ID: "cursor", Name: "Cursor"},
			SecondaryApp:   wrapped.AppRef{ID: "vscode", Name: "VS Code"},
			FirstSeen:      time.Date(2026, 5, 16, 0, 0, 0, 0, time.Local),
			OvertakeMonth:  8,
			PrimaryCurve:   [12]int64{0, 0, 0, 0, 12, 24, 38, 60, 75, 84, 92, 98},
			SecondaryCurve: [12]int64{70, 75, 80, 76, 68, 58, 52, 46, 38, 32, 26, 20},
		},
		ToolStory: wrapped.ToolStory{
			Kind:       wrapped.ToolStoryGrowingHabit,
			PluginName: "Clipboard History",
			EarlyCount: 3,
			LateCount:  126,
		},
		ShiftStory: wrapped.ShiftStory{
			Kind:          wrapped.ShiftStoryLauncherToToolbox,
			EarlyAppRatio: 9,
			LateAppRatio:  4,
		},
		Highlights: []wrapped.HighlightItem{
			{Kind: wrapped.HighlightLaunchVsCompanion, PrimaryName: "VS Code", SecondaryName: "WeChat", CountA: 1284, CountB: 298},
		},
	}
}

func TestEdition2026RendersAllSlides(t *testing.T) {
	ed, ok := wrappedui.GetUIEdition(2026)
	require.True(t, ok)

	deps := wrappedui.SessionDeps{
		Report: sampleTestReport(),
		Origin: wrapped.LaunchOrigin{
			HasOrigin:      true,
			LauncherBounds: wrapped.Rect{X: 300, Y: 200, Width: 750, Height: 475},
			QueryText:      "2026",
			QueryBarHeight: 56,
		},
		Handoff: wrappedui.HandoffGeometry{
			Active: true,
			Start:  wrapped.Rect{X: 120, Y: 140, Width: 750, Height: 56},
			Target: wrapped.Rect{X: 250, Y: 260, Width: 540, Height: 60},
		},
		WindowWidth:  wrappedui.DefaultWindowWidth,
		WindowHeight: wrappedui.DefaultWindowHeight,
		Translate:    func(key string) string { return key },
	}

	sess := ed.NewSession(deps).(*session)
	defer sess.Dispose()

	renderer, err := woxui.NewSoftwareRenderer(int(wrappedui.DefaultWindowWidth), int(wrappedui.DefaultWindowHeight))
	require.NoError(t, err)

	host := woxwidget.NewHost(func(info woxui.FrameInfo) woxwidget.Widget {
		return sess.Build(wrappedui.DefaultWindowWidth, wrappedui.DefaultWindowHeight)
	})
	defer host.Dispose()

	baseClock := time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local)
	now := baseClock
	host.SetAnimationClock(func() time.Time { return now })

	frameInfo := woxui.FrameInfo{
		Size:      woxui.Size{Width: wrappedui.DefaultWindowWidth, Height: wrappedui.DefaultWindowHeight},
		PixelSize: woxui.PixelSize{Width: int(wrappedui.DefaultWindowWidth), Height: int(wrappedui.DefaultWindowHeight)},
		Scale:     1,
	}

	for _, handoffElapsed := range []time.Duration{400 * time.Millisecond, 1400 * time.Millisecond, 2800 * time.Millisecond, 4100 * time.Millisecond} {
		now = baseClock.Add(handoffElapsed)
		var flightList woxui.DisplayList
		host.Frame(&flightList, frameInfo)
		require.NoError(t, renderer.Render(&flightList))
	}

	for slideIdx := 0; slideIdx < totalSlides; slideIdx++ {
		if slideIdx > 0 {
			sess.goTo(slideIdx)
		}
		now = baseClock.Add(time.Duration(slideIdx*2+5) * time.Second)
		var list woxui.DisplayList
		host.Frame(&list, frameInfo)
		require.NoError(t, renderer.Render(&list))
	}

	// Verify returning from slide 1 to slide 0 skips the launcher handoff replay.
	sess.goTo(0)
	require.True(t, sess.handoffPlayed)
	now = baseClock.Add(100 * time.Millisecond)
	var backList woxui.DisplayList
	host.Frame(&backList, frameInfo)
	require.NoError(t, renderer.Render(&backList))

	// Verify privacy mode & exporting mode on Postcard slide.
	sess.privacyMode = true
	sess.exporting = true
	var exportList woxui.DisplayList
	host.Frame(&exportList, frameInfo)
	require.NoError(t, renderer.Render(&exportList))
}

func TestPostcardSignoffByCurrentTime(t *testing.T) {
	sess := &session{
		deps: wrappedui.SessionDeps{
			Translate: func(key string) string {
				switch key {
				case "i18n:ui_wrapped_signoff_minutes":
					return "in {mins} minutes"
				case "i18n:ui_wrapped_signoff_hours":
					return "in {hours} hours"
				case "i18n:ui_wrapped_signoff_days":
					return "in {days} days"
				case "i18n:ui_wrapped_signoff_1_past":
					return "used in {year}"
				case "i18n:ui_wrapped_signoff_2_past":
					return "already {nextYear}"
				default:
					return key
				}
			},
		},
	}

	loc := time.Local
	h1, _, _, l3 := sess.postcardSignoff(time.Date(2026, 12, 31, 23, 35, 0, 0, loc), 2026)
	require.Equal(t, "See you in 2027.", h1)
	require.Contains(t, l3, "25")

	_, _, _, l3Hours := sess.postcardSignoff(time.Date(2026, 12, 31, 18, 10, 0, 0, loc), 2026)
	require.Contains(t, l3Hours, "6")

	_, _, _, l3Days := sess.postcardSignoff(time.Date(2026, 12, 16, 10, 0, 0, 0, loc), 2026)
	require.Contains(t, l3Days, "16")

	hPast, l1Past, l2Past, l3Past := sess.postcardSignoff(time.Date(2027, 1, 3, 9, 0, 0, 0, loc), 2026)
	require.Equal(t, "Welcome to 2027.", hPast)
	require.Contains(t, l1Past, "2026")
	require.Contains(t, l2Past, "2027")
	require.Equal(t, "i18n:ui_wrapped_signoff_3_past", l3Past)
}

func TestAllAppCategoryAmbientIllustrationsRender(t *testing.T) {
	categories := []wrapped.AppCategory{
		wrapped.AppCategoryUnknown,
		wrapped.AppCategoryAIAgent,
		wrapped.AppCategoryMusic,
		wrapped.AppCategoryIDE,
		wrapped.AppCategoryTerminal,
		wrapped.AppCategoryBrowser,
		wrapped.AppCategoryChat,
		wrapped.AppCategoryNotes,
		wrapped.AppCategoryDesign,
		wrapped.AppCategoryRemote,
		wrapped.AppCategoryGame,
		wrapped.AppCategoryVideo,
		wrapped.AppCategoryOffice,
		wrapped.AppCategorySystem,
		wrapped.AppCategoryReading,
	}

	for _, cat := range categories {
		woxImg := appCategoryAmbientImage(cat)
		require.False(t, woxImg.IsEmpty(), "category=%s", cat)
		img, err := woxImg.ToImage()
		require.NoError(t, err, "category=%s", cat)
		require.NotNil(t, img, "category=%s", cat)
	}
}
