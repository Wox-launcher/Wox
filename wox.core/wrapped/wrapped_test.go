package wrapped

import (
	"context"
	"testing"
	"time"
	"wox/analytics"
	"wox/database"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func newTestWrappedDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&analytics.Event{}, &database.PluginSetting{}, &database.Oplog{}))
	return db
}

func TestEdition2026AvailabilityWindow(t *testing.T) {
	meta, ok := GetEdition(2026)
	require.True(t, ok)

	loc := time.Local
	require.False(t, meta.IsAvailableAt(time.Date(2026, time.December, 14, 23, 59, 0, 0, loc)))
	require.True(t, meta.IsAvailableAt(time.Date(2026, time.December, 15, 0, 0, 0, 0, loc)))
	require.True(t, meta.IsAvailableAt(time.Date(2026, time.December, 31, 12, 0, 0, 0, loc)))
	require.True(t, meta.IsAvailableAt(time.Date(2027, time.January, 15, 23, 59, 0, 0, loc)))
	require.False(t, meta.IsAvailableAt(time.Date(2027, time.January, 16, 0, 0, 0, 0, loc)))
}

func TestNoteStoreRoundTrip(t *testing.T) {
	db := newTestWrappedDB(t)
	now := time.Date(2026, time.December, 16, 9, 30, 0, 0, time.Local)

	note, err := LoadNote(db, 2026)
	require.NoError(t, err)
	require.Empty(t, note.Text)

	require.NoError(t, SaveNote(db, 2026, "  希望明年早点睡  ", now))
	loaded, err := LoadNote(db, 2026)
	require.NoError(t, err)
	require.Equal(t, "希望明年早点睡", loaded.Text)
	require.Equal(t, "2026-12-16", loaded.UpdatedAt)

	// Verify IsLocal=false and Cloud Sync oplog entry recorded.
	var row database.PluginSetting
	require.NoError(t, db.Where("key = ?", "wrapped_note_2026").First(&row).Error)
	require.False(t, row.IsLocal)
	var oplogCount int64
	require.NoError(t, db.Model(&database.Oplog{}).Where("entity_type = ? AND entity_id = ? AND key = ?", "plugin_setting", row.PluginID, row.Key).Count(&oplogCount).Error)
	require.Equal(t, int64(1), oplogCount)

	// Clearing text deletes the setting and records a delete oplog.
	require.NoError(t, SaveNote(db, 2026, "   ", now))
	loaded, err = LoadNote(db, 2026)
	require.NoError(t, err)
	require.Empty(t, loaded.Text)
	require.NoError(t, db.Model(&database.Oplog{}).Where("entity_type = ? AND entity_id = ? AND key = ?", "plugin_setting", row.PluginID, row.Key).Count(&oplogCount).Error)
	require.Equal(t, int64(2), oplogCount)
}

func TestBuildYearReportSingleTruthAndStories(t *testing.T) {
	db := newTestWrappedDB(t)
	loc := time.Local

	var events []analytics.Event
	var expectedOpens int64
	addOpen := func(ts time.Time) {
		expectedOpens++
		events = append(events, analytics.Event{
			Timestamp: ts.UnixMilli(), EventType: analytics.EventTypeUIOpened, SubjectType: analytics.SubjectTypeUI, SubjectID: "main", SubjectName: "Wox",
		})
	}
	addApp := func(ts time.Time, id, name string) {
		events = append(events, analytics.Event{
			Timestamp: ts.UnixMilli(), EventType: analytics.EventTypeAppLaunched, SubjectType: analytics.SubjectTypeApp, SubjectID: id, SubjectName: name,
		})
	}
	addPlugin := func(ts time.Time, id, name string) {
		events = append(events, analytics.Event{
			Timestamp: ts.UnixMilli(), EventType: analytics.EventTypeActionExecuted, SubjectType: analytics.SubjectTypePlugin, SubjectID: id, SubjectName: name,
		})
	}

	// Jan..Apr: VS Code dominates on weekdays, WeChat opened once per day across many days.
	for d := 0; d < 20; d++ {
		day := time.Date(2026, time.January, 5+d, 9, 20, 0, 0, loc)
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			continue
		}
		addOpen(day)
		addApp(day.Add(2*time.Second), "vscode", "VS Code")
		addApp(day.Add(5*time.Second), "vscode", "VS Code")
		addApp(day.Add(10*time.Second), "wechat", "WeChat")
	}
	// Extra WeChat days in Feb, Mar, Apr so WeChat has more ActiveDays than VS Code.
	for m := time.February; m <= time.April; m++ {
		for d := 1; d <= 12; d++ {
			day := time.Date(2026, m, d, 9, 30, 0, 0, loc)
			if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
				continue
			}
			addOpen(day)
			addApp(day.Add(3*time.Second), "vscode", "VS Code")
			addApp(day.Add(6*time.Second), "wechat", "WeChat")
		}
	}
	// Early clipboard in Jan (3 times)
	for i := 0; i < 3; i++ {
		ts := time.Date(2026, time.January, 10+i, 14, 0, 0, 0, loc)
		addPlugin(ts, "clipboard", "Clipboard History")
	}

	// May..Oct: Cursor arrives and overtakes VS Code in August.
	// Keep morning workday opens at 09:30 and evening opens at 22:00 on weekdays.
	for m := time.May; m <= time.October; m++ {
		for d := 1; d <= 12; d++ {
			day := time.Date(2026, m, d, 9, 30, 0, 0, loc)
			if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
				continue
			}
			addOpen(day)
			evening := time.Date(2026, m, d, 22, 0, 0, 0, loc)
			addOpen(evening)
			addApp(day.Add(2*time.Second), "wechat", "WeChat")
			if m >= time.August {
				addApp(evening.Add(5*time.Second), "cursor", "Cursor")
				addApp(evening.Add(8*time.Second), "cursor", "Cursor")
				addApp(evening.Add(11*time.Second), "cursor", "Cursor")
				addPlugin(evening.Add(14*time.Second), "clipboard", "Clipboard History")
				addPlugin(evening.Add(16*time.Second), "clipboard", "Clipboard History")
			} else {
				addApp(evening.Add(5*time.Second), "cursor", "Cursor")
				addApp(evening.Add(8*time.Second), "vscode", "VS Code")
				addApp(evening.Add(11*time.Second), "vscode", "VS Code")
			}
		}
	}

	// Weekend openings at 11:10 with Steam
	for w := 0; w < 6; w++ {
		sat := time.Date(2026, time.September, 5+w*7, 11, 10, 0, 0, loc)
		addOpen(sat)
		addApp(sat.Add(2*time.Second), "steam", "Steam")
	}

	// Quiet gap in July: 2026-07-05 .. 2026-07-25 (all zero opens between Jun 30 and Jul 31)
	// Busiest day on 2026-08-14 with 18 opens (also pushes TotalOpens >= 100 for Milestone)
	busiest := time.Date(2026, time.August, 14, 22, 15, 0, 0, loc)
	for i := 0; i < 18; i++ {
		ts := busiest.Add(time.Duration(i) * time.Minute)
		addOpen(ts)
		addApp(ts.Add(2*time.Second), "cursor", "Cursor")
	}

	require.NoError(t, db.CreateInBatches(&events, 100).Error)

	now := time.Date(2026, time.December, 16, 9, 0, 0, 0, loc)
	report, err := BuildYearReport(context.Background(), db, 2026, now)
	require.NoError(t, err)
	require.True(t, report.Eligible)
	require.Equal(t, expectedOpens, report.TotalOpens)
	require.Equal(t, "2026-08-14", report.BusiestDay.Date)
	require.Equal(t, int64(18), report.BusiestDay.Count)
	require.Equal(t, 9, report.PeakHour)

	// Milestone 100 should be recorded with a valid correlated app.
	require.True(t, report.Milestone.Valid)
	require.Equal(t, int64(100), report.Milestone.Number)

	// Workday vs Weekend comparison
	require.True(t, report.WorkdayWeekend.HasComparison)
	require.Greater(t, report.WorkdayWeekend.DiffMinutes, 60)
	require.Equal(t, "Steam", report.WorkdayWeekend.WeekendTopApp.Name)

	// Longest companion should be WeChat (launched fewer times than VS Code, but active more days).
	require.NotNil(t, report.LongestCompanion)
	require.Equal(t, "WeChat", report.LongestCompanion.Name)

	// AppStory should pick RankReversal (Cursor overtaking VS Code in August).
	require.Equal(t, AppStoryRankReversal, report.AppStory.Kind)
	require.Equal(t, "Cursor", report.AppStory.PrimaryApp.Name)
	require.Equal(t, "VS Code", report.AppStory.SecondaryApp.Name)
	require.Equal(t, 8, report.AppStory.OvertakeMonth)

	// ToolStory should pick GrowingHabit for Clipboard History.
	require.Equal(t, ToolStoryGrowingHabit, report.ToolStory.Kind)
	require.Equal(t, "Clipboard History", report.ToolStory.PluginName)

	// ShiftStory should detect LauncherToToolbox or Returner (since July has a >= 21 day gap? Let's check!)
	require.NotEmpty(t, report.ShiftStory.Kind)
	require.NotEmpty(t, report.Highlights)
}

func TestQuietGapOngoingVsClosedAndRealMonths(t *testing.T) {
	loc := time.Local

	t.Run("ongoing trailing silence is not marked returned", func(t *testing.T) {
		db := newTestWrappedDB(t)
		var events []analytics.Event
		for d := 1; d <= 15; d++ {
			ts := time.Date(2026, time.January, d, 10, 0, 0, 0, loc)
			events = append(events, analytics.Event{
				Timestamp: ts.UnixMilli(), EventType: analytics.EventTypeUIOpened, SubjectType: analytics.SubjectTypeUI, SubjectID: "main", SubjectName: "Wox",
			})
		}
		require.NoError(t, db.Create(&events).Error)

		now := time.Date(2026, time.February, 15, 12, 0, 0, 0, loc)
		report, err := BuildYearReport(context.Background(), db, 2026, now)
		require.NoError(t, err)
		require.True(t, report.QuietGap.Valid)
		require.False(t, report.QuietGap.Returned)
		require.Empty(t, report.QuietGap.ReturnDate)
		require.NotEqual(t, ShiftStoryReturner, report.ShiftStory.Kind)
	})

	t.Run("closed gap records actual return date", func(t *testing.T) {
		db := newTestWrappedDB(t)
		var events []analytics.Event
		for d := 1; d <= 15; d++ {
			ts := time.Date(2026, time.January, d, 10, 0, 0, 0, loc)
			events = append(events, analytics.Event{
				Timestamp: ts.UnixMilli(), EventType: analytics.EventTypeUIOpened, SubjectType: analytics.SubjectTypeUI, SubjectID: "main", SubjectName: "Wox",
			})
		}
		// Resume on Feb 15 after 30 silent days (Jan 16 .. Feb 14).
		resume := time.Date(2026, time.February, 15, 9, 30, 0, 0, loc)
		events = append(events, analytics.Event{
			Timestamp: resume.UnixMilli(), EventType: analytics.EventTypeUIOpened, SubjectType: analytics.SubjectTypeUI, SubjectID: "main", SubjectName: "Wox",
		})
		require.NoError(t, db.Create(&events).Error)

		now := time.Date(2026, time.February, 16, 12, 0, 0, 0, loc)
		report, err := BuildYearReport(context.Background(), db, 2026, now)
		require.NoError(t, err)
		require.True(t, report.QuietGap.Valid)
		require.True(t, report.QuietGap.Returned)
		require.Equal(t, 30, report.QuietGap.Days)
		require.Equal(t, "2026-02-15", report.QuietGap.ReturnDate)
		require.Equal(t, ShiftStoryReturner, report.ShiftStory.Kind)
		require.Equal(t, "2026-02-15", report.ShiftStory.ReturnDate)
	})

	t.Run("shift and tool stories record real active months", func(t *testing.T) {
		db := newTestWrappedDB(t)
		var events []analytics.Event
		// March 22..31: mostly app launches (10 app launches vs 1 plugin action) so there is no >= 21-day gap before April.
		for d := 22; d <= 31; d++ {
			ts := time.Date(2026, time.March, d, 10, 0, 0, 0, loc)
			events = append(events, analytics.Event{Timestamp: ts.UnixMilli(), EventType: analytics.EventTypeUIOpened, SubjectType: analytics.SubjectTypeUI, SubjectID: "main", SubjectName: "Wox"})
			events = append(events, analytics.Event{Timestamp: ts.Add(time.Second).UnixMilli(), EventType: analytics.EventTypeAppLaunched, SubjectType: analytics.SubjectTypeApp, SubjectID: "vscode", SubjectName: "VS Code"})
		}
		events = append(events, analytics.Event{Timestamp: time.Date(2026, time.March, 25, 11, 0, 0, 0, loc).UnixMilli(), EventType: analytics.EventTypeActionExecuted, SubjectType: analytics.SubjectTypePlugin, SubjectID: "clipboard", SubjectName: "Clipboard"})

		// April: mostly plugin actions (2 app launches vs 15 plugin actions so Count >= 15 triggers ToolStoryGrowingHabit)
		for d := 1; d <= 10; d++ {
			ts := time.Date(2026, time.April, d, 10, 0, 0, 0, loc)
			events = append(events, analytics.Event{Timestamp: ts.UnixMilli(), EventType: analytics.EventTypeUIOpened, SubjectType: analytics.SubjectTypeUI, SubjectID: "main", SubjectName: "Wox"})
			events = append(events, analytics.Event{Timestamp: ts.Add(time.Second).UnixMilli(), EventType: analytics.EventTypeActionExecuted, SubjectType: analytics.SubjectTypePlugin, SubjectID: "clipboard", SubjectName: "Clipboard"})
		}
		for d := 1; d <= 5; d++ {
			ts := time.Date(2026, time.April, d, 14, 0, 0, 0, loc)
			if d <= 2 {
				events = append(events, analytics.Event{Timestamp: ts.UnixMilli(), EventType: analytics.EventTypeAppLaunched, SubjectType: analytics.SubjectTypeApp, SubjectID: "vscode", SubjectName: "VS Code"})
			}
			events = append(events, analytics.Event{Timestamp: ts.Add(time.Second).UnixMilli(), EventType: analytics.EventTypeActionExecuted, SubjectType: analytics.SubjectTypePlugin, SubjectID: "clipboard", SubjectName: "Clipboard"})
		}
		require.NoError(t, db.Create(&events).Error)

		now := time.Date(2026, time.April, 12, 12, 0, 0, 0, loc)
		report, err := BuildYearReport(context.Background(), db, 2026, now)
		require.NoError(t, err)
		require.Equal(t, ShiftStoryLauncherToToolbox, report.ShiftStory.Kind)
		require.Equal(t, 3, report.ShiftStory.EarlyMonth)
		require.Equal(t, 4, report.ShiftStory.LateMonth)
		require.Equal(t, ToolStoryGrowingHabit, report.ToolStory.Kind)
		require.Equal(t, 3, report.ToolStory.EarlyMonth)
		require.Equal(t, 4, report.ToolStory.LateMonth)
	})
}

func TestShortTermEarlierHistoryAndLateNight(t *testing.T) {
	loc := time.Local

	t.Run("short-term without prior history", func(t *testing.T) {
		db := newTestWrappedDB(t)
		var events []analytics.Event
		for d := 1; d <= 5; d++ {
			ts := time.Date(2026, time.December, d, 23, 30+d, 0, 0, loc)
			events = append(events, analytics.Event{Timestamp: ts.UnixMilli(), EventType: analytics.EventTypeUIOpened, SubjectType: analytics.SubjectTypeUI, SubjectID: "main", SubjectName: "Wox"})
			events = append(events, analytics.Event{Timestamp: ts.Add(2 * time.Second).UnixMilli(), EventType: analytics.EventTypeAppLaunched, SubjectType: analytics.SubjectTypeApp, SubjectID: "vscode", SubjectName: "VS Code"})
		}
		require.NoError(t, db.Create(&events).Error)

		report, err := BuildYearReport(context.Background(), db, 2026, time.Date(2026, time.December, 10, 12, 0, 0, 0, loc))
		require.NoError(t, err)
		require.True(t, report.IsShortTerm)
		require.False(t, report.HasEarlierHistory)
		require.InDelta(t, 1.0, report.DailyAvgOpens, 0.01)
		require.True(t, report.LateNight.Valid)
		require.Equal(t, "23:35", report.LateNight.Time)
		require.Equal(t, "VS Code", report.LateNight.App.Name)
	})

	t.Run("prior-year event marks HasEarlierHistory", func(t *testing.T) {
		db := newTestWrappedDB(t)
		prior := time.Date(2025, time.November, 1, 9, 0, 0, 0, loc)
		cur := time.Date(2026, time.December, 1, 9, 0, 0, 0, loc)
		require.NoError(t, db.Create(&[]analytics.Event{
			{Timestamp: prior.UnixMilli(), EventType: analytics.EventTypeUIOpened, SubjectType: analytics.SubjectTypeUI, SubjectID: "main", SubjectName: "Wox"},
			{Timestamp: cur.UnixMilli(), EventType: analytics.EventTypeUIOpened, SubjectType: analytics.SubjectTypeUI, SubjectID: "main", SubjectName: "Wox"},
		}).Error)

		report, err := BuildYearReport(context.Background(), db, 2026, time.Date(2026, time.December, 10, 12, 0, 0, 0, loc))
		require.NoError(t, err)
		require.True(t, report.IsShortTerm)
		require.True(t, report.HasEarlierHistory)
	})
}
