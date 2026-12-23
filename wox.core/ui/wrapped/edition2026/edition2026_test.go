package edition2026

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strings"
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
		PeakHour:         11,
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
	host.AttachServices(wrappedTestSurface{})
	defer host.Dispose()

	baseClock := time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local)
	now := baseClock
	host.SetAnimationClock(func() time.Time { return now })

	frameInfo := woxui.FrameInfo{
		Size:      woxui.Size{Width: wrappedui.DefaultWindowWidth, Height: wrappedui.DefaultWindowHeight},
		PixelSize: woxui.PixelSize{Width: int(wrappedui.DefaultWindowWidth), Height: int(wrappedui.DefaultWindowHeight)},
		Scale:     1,
	}

	for _, handoffElapsed := range []time.Duration{0, 400 * time.Millisecond, 1400 * time.Millisecond, 2800 * time.Millisecond, 4100 * time.Millisecond, 5300 * time.Millisecond} {
		now = baseClock.Add(handoffElapsed)
		var flightList woxui.DisplayList
		host.Frame(&flightList, frameInfo)
		require.NoError(t, renderer.Render(&flightList))
	}

	for slideIdx := 0; slideIdx < len(sess.chapters); slideIdx++ {
		if slideIdx > 0 {
			sess.goTo(slideIdx)
		}
		now = baseClock.Add(time.Duration(slideIdx*2+6) * time.Second)
		var list woxui.DisplayList
		host.Frame(&list, frameInfo)
		require.Positive(t, list.TextDrawCount())
		require.NoError(t, renderer.Render(&list))
	}

	// Verify returning from slide 1 to slide 0 skips the launcher handoff replay.
	sess.goTo(0)
	require.True(t, sess.handoffPlayed)
	now = now.Add(100 * time.Millisecond)
	var backList woxui.DisplayList
	host.Frame(&backList, frameInfo)
	require.NoError(t, renderer.Render(&backList))

	// A private note must never change the exported postcard.
	sess.goTo(len(sess.chapters) - 1)
	sess.skipSlideAnim = true
	sess.exporting = true
	var exportList woxui.DisplayList
	host.Frame(&exportList, frameInfo)
	require.NoError(t, renderer.Render(&exportList))

	require.Positive(t, exportList.TextDrawCount())
	withoutNote := renderer.RGBA()
	sess.noteController.SetText("Private note for next year", false)
	var withNote woxui.DisplayList
	host.Frame(&withNote, frameInfo)
	require.NoError(t, renderer.Render(&withNote))
	require.True(t, bytes.Equal(withoutNote.Pix, renderer.RGBA().Pix))
	crop := sess.ExportCropRect(wrappedui.DefaultWindowWidth, wrappedui.DefaultWindowHeight)
	require.Equal(t, float32(wrappedui.DefaultWindowWidth), crop.Width)
	require.Equal(t, float32(wrappedui.DefaultWindowHeight-wrappedui.FooterHeight), crop.Height)
}

func TestPostcardSignoffByCurrentTime(t *testing.T) {
	sess := &session{
		deps: wrappedui.SessionDeps{
			Translate: func(key string) string {
				switch key {
				case "i18n:ui_wrapped_header_see_you":
					return "See you in {nextYear}."
				case "i18n:ui_wrapped_header_welcome":
					return "Welcome to {nextYear}."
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

func TestShortTermDynamicChaptersAndEnterDuringIntro(t *testing.T) {
	// Short-term user with 2 days, 12 opens, 1 app, 0 plugins skips Days, Tools, and Shift.
	short := wrapped.YearReport{
		Year:          2026,
		Eligible:      true,
		ActiveDays:    2,
		IsShortTerm:   true,
		TotalOpens:    12,
		DailyAvgOpens: 6,
		TopApps:       []wrapped.AppSummary{{ID: "vscode", Name: "VS Code", Launches: 5, ActiveDays: 2}},
	}
	require.Equal(t, []chapterID{chapterCover, chapterClock, chapterFriends, chapterPostcard}, computeChapters(short))

	// Pressing Enter during cover intro reveals cover instead of advancing.
	sess := newSession(wrappedui.SessionDeps{
		Report:    short,
		Translate: func(key string) string { return key },
	})
	defer sess.Dispose()
	require.Equal(t, 0, sess.slide)
	require.False(t, sess.coverIntroDone)

	require.True(t, sess.HandleKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}))
	require.Equal(t, 0, sess.slide)
	require.True(t, sess.coverIntroDone)
	require.True(t, sess.handoffPlayed)

	// Second Enter advances to next chapter.
	require.True(t, sess.HandleKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}))
	require.Equal(t, 1, sess.slide)

	// ReducedMotion starts settled immediately.
	rmSess := newSession(wrappedui.SessionDeps{
		Report:        short,
		ReducedMotion: true,
		Translate:     func(key string) string { return key },
	})
	defer rmSess.Dispose()
	require.True(t, rmSess.coverIntroDone)
	require.True(t, rmSess.handoffPlayed)
}

func TestPrivacyHighlightPreservesBusiestDayDate(t *testing.T) {
	sess := newSession(wrappedui.SessionDeps{
		Report: wrapped.YearReport{
			Year:     2026,
			Eligible: true,
			Highlights: []wrapped.HighlightItem{
				{Kind: wrapped.HighlightBusiestDay, PrimaryName: "2026-10-24", CountA: 386},
			},
		},
		Translate: func(key string) string {
			switch key {
			case "i18n:ui_wrapped_hl_busiest":
				return "On {date}, {count} times."
			case "i18n:ui_wrapped_month_day":
				return "{month}/{day}"
			case "i18n:ui_wrapped_masked_app":
				return "App"
			default:
				return key
			}
		},
	})
	defer sess.Dispose()
	sess.privacyMode = true
	require.Equal(t, "On 10/24, 386 times.", sess.postcardHighlight())
}

func TestAllShiftAndAppStoriesRender(t *testing.T) {
	renderer, err := woxui.NewSoftwareRenderer(int(wrappedui.DefaultWindowWidth), int(wrappedui.DefaultWindowHeight))
	require.NoError(t, err)

	base := sampleTestReport()
	appStories := []wrapped.AppStory{
		{Kind: wrapped.AppStoryInseparablePair, PrimaryApp: wrapped.AppRef{ID: "a", Name: "VS Code"}, SecondaryApp: wrapped.AppRef{ID: "b", Name: "Terminal"}, PairCount: 42},
		{Kind: wrapped.AppStoryWeekendOnly, PrimaryApp: wrapped.AppRef{ID: "s", Name: "Steam"}, TotalCount: 30, WeekendCount: 26},
		{Kind: wrapped.AppStoryBriefInfatuation, PrimaryApp: wrapped.AppRef{ID: "n", Name: "Notion"}, SpikeMonth: 4, SpikeCount: 40, AfterCount: 2},
		{Kind: wrapped.AppStoryAllYearCompanion, PrimaryApp: wrapped.AppRef{ID: "c", Name: "Chrome"}, TotalCount: 500},
	}
	shiftStories := []wrapped.ShiftStory{
		{Kind: wrapped.ShiftStoryLauncherToToolbox, EarlyMonth: 3, LateMonth: 11, EarlyAppRatio: 8, LateAppRatio: 4},
		{Kind: wrapped.ShiftStoryFocusedLauncher, FocusedPercent: 91},
		{Kind: wrapped.ShiftStoryGrowingFrequency, EarlyMonth: 2, LateMonth: 10, EarlyDailyAvg: 12, LateDailyAvg: 36},
		{Kind: wrapped.ShiftStoryReturner, GapDays: 28, ReturnDate: "2026-09-01"},
		{Kind: wrapped.ShiftStoryNewcomer, FirstDate: "2026-12-01", TotalOpens: 617},
		{Kind: wrapped.ShiftStorySteadyYear, TotalOpens: 4200},
	}

	frameInfo := woxui.FrameInfo{
		Size:      woxui.Size{Width: wrappedui.DefaultWindowWidth, Height: wrappedui.DefaultWindowHeight},
		PixelSize: woxui.PixelSize{Width: int(wrappedui.DefaultWindowWidth), Height: int(wrappedui.DefaultWindowHeight)},
		Scale:     1,
	}

	for _, as := range appStories {
		r := base
		r.AppStory = as
		sess := newSession(wrappedui.SessionDeps{Report: r, ReducedMotion: true, Translate: func(k string) string { return k }})
		sess.slide = 3
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return sess.Build(wrappedui.DefaultWindowWidth, wrappedui.DefaultWindowHeight)
		})
		host.AttachServices(wrappedTestSurface{})
		var list woxui.DisplayList
		host.Frame(&list, frameInfo)
		require.Positive(t, list.TextDrawCount())
		require.NoError(t, renderer.Render(&list))
		host.Dispose()
		sess.Dispose()
	}

	for _, ss := range shiftStories {
		r := base
		r.ShiftStory = ss
		sess := newSession(wrappedui.SessionDeps{Report: r, ReducedMotion: true, Translate: func(k string) string { return k }})
		sess.slide = 5
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return sess.Build(wrappedui.DefaultWindowWidth, wrappedui.DefaultWindowHeight)
		})
		host.AttachServices(wrappedTestSurface{})
		var list woxui.DisplayList
		host.Frame(&list, frameInfo)
		require.Positive(t, list.TextDrawCount())
		require.NoError(t, renderer.Render(&list))
		host.Dispose()
		sess.Dispose()
	}
}

// A host without a surface silently skips layout and painting.
type wrappedTestSurface struct{}

func (wrappedTestSurface) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	return woxui.TextMetrics{Size: woxui.Size{Width: float32(len([]rune(text))) * style.Size / 2, Height: style.Size}}, nil
}
func (wrappedTestSurface) Invalidate() error                            { return nil }
func (wrappedTestSurface) InvalidateRect(woxui.Rect) error              { return nil }
func (wrappedTestSurface) SetTextInputState(woxui.TextInputState) error { return nil }
func (wrappedTestSurface) SetPointerCursor(woxui.PointerCursor) error   { return nil }
func (wrappedTestSurface) UpdateAccessibility(woxui.AccessibilityTree, woxui.AccessibilityActionHandler) error {
	return nil
}

// Check hit testing around midnight and at different logical dial sizes.
func TestCoverDialHours(t *testing.T) {
	sess := newSession(wrappedui.SessionDeps{Report: sampleTestReport()})
	defer sess.Dispose()
	for _, size := range []float32{260, 340} {
		dial := sess.coverDial(size, 1).(woxwidget.Gesture)
		for h := 0; h < 24; h++ {
			angle := float64(h) * math.Pi / 12
			pos := woxui.Point{X: size * (.5 + .32*float32(math.Sin(angle))), Y: size * (.5 - .32*float32(math.Cos(angle)))}
			dial.OnPointerObserve(woxui.PointerEvent{Position: pos})
			require.Equal(t, h, sess.hoveredHour)
		}
		dial.OnHover(false)
		require.Equal(t, -1, sess.hoveredHour)
		require.Equal(t, -1, dialHour(woxui.Point{X: size / 2, Y: size / 2}, size))
		require.Equal(t, -1, dialHour(woxui.Point{}, size))
	}
}

// The dial keeps moving after the cover text settles and stops on a stable frame.
func TestCoverDialAnimation(t *testing.T) {
	report := sampleTestReport()
	renderer, err := woxui.NewSoftwareRenderer(340, 340)
	require.NoError(t, err)
	render := func(progress float32) []byte {
		var list woxui.DisplayList
		paintCoverDial(&list, woxui.Rect{Width: 340, Height: 340}, &report.Hours, report.Hours[report.PeakHour].Count, report.PeakHour, progress)
		require.NoError(t, renderer.Render(&list))
		return renderer.RGBA().Pix
	}
	start, mid, end := render(0), render(.5), render(1)
	require.False(t, bytes.Equal(start, mid))
	require.False(t, bytes.Equal(mid, end))
	require.True(t, bytes.Equal(end, render(1)))
}

// Check duration units and direction against the actual localized sentences.
func TestMorningComparison(t *testing.T) {
	data, err := os.ReadFile("../../../resource/lang/zh_CN.json")
	require.NoError(t, err)
	var catalog map[string]string
	require.NoError(t, json.Unmarshal(data, &catalog))
	sess := newSession(wrappedui.SessionDeps{Translate: func(key string) string { return catalog[strings.TrimPrefix(key, "i18n:")] }})
	defer sess.Dispose()
	for _, tc := range []struct {
		minutes int
		want    string
	}{
		{(10*60 + 10) - (7*60 + 24), "晚 2 小时 46 分钟"},
		{-60, "早 1 小时见面"},
		{26, "晚 26 分钟"},
		{0, "差不多"},
	} {
		require.Contains(t, sess.morningComparison(wrapped.WorkdayWeekendReport{HasComparison: true, DiffMinutes: tc.minutes}), tc.want)
	}
	require.Contains(t, sess.morningComparison(wrapped.WorkdayWeekendReport{}), "还需要")
}

// Both scenes should move beyond the slide fade and settle within their own bounds.
func TestMorningScenes(t *testing.T) {
	for _, paint := range []func(*woxui.DisplayList, woxui.Rect, float32){paintCityMorning, paintWeekendMorning} {
		renderer, err := woxui.NewSoftwareRenderer(200, 160)
		require.NoError(t, err)
		render := func(progress float32) []byte {
			var list woxui.DisplayList
			paint(&list, woxui.Rect{X: 8, Y: 8, Width: 184, Height: 144}, progress)
			require.NoError(t, renderer.Render(&list))
			return renderer.RGBA().Pix
		}
		start, mid, end := render(.12), render(.5), render(1)
		require.False(t, bytes.Equal(start, mid))
		require.False(t, bytes.Equal(mid, end))
		require.True(t, bytes.Equal(end, render(1)))
	}
}

type gridTestSurface struct {
	wrappedTestSurface
	labels []string
}

func (g *gridTestSurface) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	g.labels = append(g.labels, text)
	return g.wrappedTestSurface.MeasureText(text, style)
}

// Reports can contain more apps than the icon wall, and names can exceed the tile width.
func TestFriendsDefaultStoryGrid(t *testing.T) {
	for _, n := range []int{1, 4, 9, 52} {
		report := sampleTestReport()
		report.AppStory = wrapped.AppStory{}
		report.DistinctApps = n
		report.WallApps = nil
		for i := 0; i < min(n, 40); i++ {
			name := string(rune('A'+i)) + "pp"
			report.WallApps = append(report.WallApps, wrapped.AppRef{ID: name, Name: name})
		}
		report.WallApps[0].Name = "Microsoft Remote Desktop"
		sess := newSession(wrappedui.SessionDeps{Report: report, ReducedMotion: true})
		host := woxwidget.NewHost(func(info woxui.FrameInfo) woxwidget.Widget {
			return sess.buildAppStoryPane(info.Size.Width, info.Size.Height, settledElapsed)
		})
		surface := &gridTestSurface{}
		host.AttachServices(surface)
		frame := woxui.FrameInfo{Size: woxui.Size{Width: 458, Height: 604}, PixelSize: woxui.PixelSize{Width: 458, Height: 604}, Scale: 1}
		var list woxui.DisplayList
		host.Frame(&list, frame)
		require.Contains(t, surface.labels, "Microsoft Remote Desktop")
		if n > 9 {
			require.Contains(t, surface.labels, "+44")
			require.NotContains(t, surface.labels, "Ipp")
		} else {
			require.Contains(t, surface.labels, report.WallApps[n-1].Name)
		}
		host.Dispose()
		sess.Dispose()
	}
}

// A sparse report must still show the peak, support empty slots, and reset after hover.
func TestPostcardWeeklyOpens(t *testing.T) {
	report := sampleTestReport()
	report.Weeks = [52]int64{50: 1}
	report.CoverageEnd = time.Date(2026, 12, 21, 12, 0, 0, 0, time.Local)
	sess := newSession(wrappedui.SessionDeps{Report: report, ReducedMotion: true, Translate: func(key string) string {
		if key == "i18n:ui_wrapped_count_times" {
			return "{count}"
		}
		return key
	}})
	defer sess.Dispose()
	sess.goTo(len(sess.chapters) - 1)
	host := woxwidget.NewHost(func(info woxui.FrameInfo) woxwidget.Widget { return sess.Build(info.Size.Width, info.Size.Height) })
	surface := &gridTestSurface{}
	host.AttachServices(surface)
	defer host.Dispose()
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 1040, Height: 660}, PixelSize: woxui.PixelSize{Width: 1040, Height: 660}, Scale: 1}
	host.Frame(&woxui.DisplayList{}, frame)
	bounds, ok := host.BoundsForKey("wrapped-postcard-opens")
	require.True(t, ok)
	require.Contains(t, surface.labels, "i18n:ui_wrapped_peak_week · 12/17–12/21 · 1")
	move := func(x float32) {
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: x, Y: bounds.Y + 1}})
	}
	move(bounds.X + 1)
	require.Equal(t, 0, sess.hoveredOpenBar)
	require.Equal(t, "01/01–01/07 · 0", sess.weekDetail(0))
	move(bounds.X + bounds.Width - 1)
	require.Equal(t, 51, sess.hoveredOpenBar)
	require.Equal(t, "12/24–12/31 · —", sess.weekDetail(51))
	sess.exporting = true
	surface.labels = nil
	host.Frame(&woxui.DisplayList{}, frame)
	require.Contains(t, surface.labels, "i18n:ui_wrapped_peak_week · 12/17–12/21 · 1")
	move(bounds.X - 1)
	require.Equal(t, -1, sess.hoveredOpenBar)
}

// Nonconsecutive active dates should occupy consecutive slots without losing their dates.
func TestPostcardDailyOpens(t *testing.T) {
	report := sampleTestReport()
	report.IsShortTerm = true
	report.ActiveDays = 5
	report.Days = []wrapped.DayBucket{
		{Date: "2026-01-01", Count: 15},
		{Date: "2026-01-02"},
		{Date: "2026-12-18", Count: 80},
		{Date: "2026-12-19", Count: 250},
		{Date: "2026-12-20", Count: 145},
		{Date: "2026-12-21", Count: 140},
	}
	sess := newSession(wrappedui.SessionDeps{Report: report, ReducedMotion: true, Translate: func(key string) string {
		if key == "i18n:ui_wrapped_count_times" {
			return "{count}"
		}
		return key
	}})
	defer sess.Dispose()
	sess.goTo(len(sess.chapters) - 1)
	host := woxwidget.NewHost(func(info woxui.FrameInfo) woxwidget.Widget { return sess.Build(info.Size.Width, info.Size.Height) })
	surface := &gridTestSurface{}
	host.AttachServices(surface)
	defer host.Dispose()
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 1040, Height: 660}, PixelSize: woxui.PixelSize{Width: 1040, Height: 660}, Scale: 1}
	render := func() {
		surface.labels = nil
		host.Frame(&woxui.DisplayList{}, frame)
	}
	render()
	require.Contains(t, surface.labels, "i18n:ui_wrapped_daily_opens")
	require.Contains(t, surface.labels, "i18n:ui_wrapped_peak_day · 12/19 · 250")
	require.NotContains(t, surface.labels, "01/02")
	bounds, ok := host.BoundsForKey("wrapped-postcard-opens")
	require.True(t, ok)
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: bounds.X + bounds.Width*.3, Y: bounds.Y + 1}})
	require.Equal(t, 1, sess.hoveredOpenBar)
	render()
	require.Contains(t, surface.labels, "12/18 · 80")
	sess.exporting = true
	render()
	require.Contains(t, surface.labels, "i18n:ui_wrapped_peak_day · 12/19 · 250")
	sess.deps.Report.Days = report.Days[:1]
	sess.deps.Report.ActiveDays = 1
	render()
	require.Contains(t, surface.labels, "i18n:ui_wrapped_peak_day · 01/01 · 15")
	_, ok = host.BoundsForKey("wrapped-postcard-opens")
	require.False(t, ok)
}

// A late burst of activity should still have motion during the quiet first months.
func TestHeatmapEntrance(t *testing.T) {
	days := sampleTestReport().Days
	for i := range days {
		days[i].Count = 0
	}
	for i := 350; i < 355; i++ {
		days[i].Count = 1
	}
	days[353].Count = 274
	bounds := woxui.Rect{Width: 952, Height: 138}
	renderer, err := woxui.NewSoftwareRenderer(952, 138)
	require.NoError(t, err)
	render := func(progress float32) []byte {
		var list woxui.DisplayList
		paintHeatmap(&list, bounds, days, days[353].Date, days[353].Date, wrapped.QuietGapReport{}, progress, -1)
		require.NoError(t, renderer.Render(&list))
		return renderer.RGBA().Pix
	}
	early, mid, pulse, end := render(.15), render(.4), render(.74), render(1)
	require.False(t, bytes.Equal(early, mid))
	require.False(t, bytes.Equal(mid, pulse))
	require.False(t, bytes.Equal(pulse, end))
	require.True(t, bytes.Equal(end, render(10)))
}

// The icon wall must follow the measured highlight and stop above the note on both chart layouts.
func TestPostcardWallStaysBesideSignoff(t *testing.T) {
	report := sampleTestReport()
	report.Highlights[0].SecondaryName = strings.Repeat("Remote Desktop ", 16)
	sess := newSession(wrappedui.SessionDeps{Report: report, ReducedMotion: true, Translate: func(key string) string {
		if key == "i18n:ui_wrapped_hl_companion" {
			return "{primary} · {secondary}"
		}
		return key
	}})
	defer sess.Dispose()
	sess.goTo(len(sess.chapters) - 1)
	host := woxwidget.NewHost(func(info woxui.FrameInfo) woxwidget.Widget { return sess.Build(info.Size.Width, info.Size.Height) })
	host.AttachServices(wrappedTestSurface{})
	defer host.Dispose()
	bounds := func(key woxwidget.Key) woxui.Rect {
		rect, ok := host.BoundsForKey(key)
		require.True(t, ok)
		return rect
	}
	for _, daily := range []bool{true, false} {
		sess.deps.Report.IsShortTerm = daily
		if daily {
			sess.deps.Report.Days = report.Days[:5]
		}
		for _, export := range []bool{false, true} {
			sess.exporting = export
			var list woxui.DisplayList
			host.Frame(&list, woxui.FrameInfo{Size: woxui.Size{Width: 1040, Height: 660}, PixelSize: woxui.PixelSize{Width: 2080, Height: 1320}, Scale: 2})
			wall := bounds("wrapped-postcard-wall")
			highlight := bounds("wrapped-postcard-highlight")
			note := bounds("wrapped-postcard-note")
			require.GreaterOrEqual(t, highlight.Height, float32(48))
			require.Greater(t, wall.Y, highlight.Y+highlight.Height)
			require.Greater(t, wall.X, float32(520))
			require.Less(t, wall.Y+wall.Height, note.Y)
			require.Greater(t, wall.Height, float32(100))
			require.Greater(t, wall.Width, float32(400))
		}
	}
}
