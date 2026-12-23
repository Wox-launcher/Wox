package wrapped

import (
	"time"
	"wox/common"
)

// AppStoryKind identifies the selected Chapter 03 app-relationship narrative.
type AppStoryKind string

const (
	AppStoryNone             AppStoryKind = ""
	AppStoryRankReversal     AppStoryKind = "rank_reversal"
	AppStoryInseparablePair  AppStoryKind = "inseparable_pair"
	AppStoryWeekendOnly      AppStoryKind = "weekend_only"
	AppStoryBriefInfatuation AppStoryKind = "brief_infatuation"
	AppStoryAllYearCompanion AppStoryKind = "all_year_companion"
)

// ToolStoryKind identifies the selected Chapter 04 tool-habit narrative.
type ToolStoryKind string

const (
	ToolStoryNone              ToolStoryKind = ""
	ToolStoryGrowingHabit      ToolStoryKind = "growing_habit"
	ToolStoryPluginExploration ToolStoryKind = "plugin_exploration"
	ToolStoryFrequentDays      ToolStoryKind = "frequent_days"
)

// ShiftStoryKind identifies the selected Chapter 05 year-change narrative and title.
type ShiftStoryKind string

const (
	ShiftStorySteadyYear        ShiftStoryKind = "steady_year"
	ShiftStoryLauncherToToolbox ShiftStoryKind = "launcher_to_toolbox"
	ShiftStoryFocusedLauncher   ShiftStoryKind = "focused_launcher"
	ShiftStoryGrowingFrequency  ShiftStoryKind = "growing_frequency"
	ShiftStoryReturner          ShiftStoryKind = "returner"
	ShiftStoryNewcomer          ShiftStoryKind = "newcomer"
)

// HighlightKind identifies a shareable highlight sentence for the Postcard.
type HighlightKind string

// AppCategory identifies a well-known application domain for personalized annual taglines.
type AppCategory string

const (
	AppCategoryUnknown  AppCategory = ""
	AppCategoryAIAgent  AppCategory = "ai_agent"
	AppCategoryMusic    AppCategory = "music"
	AppCategoryIDE      AppCategory = "ide"
	AppCategoryTerminal AppCategory = "terminal"
	AppCategoryBrowser  AppCategory = "browser"
	AppCategoryChat     AppCategory = "chat"
	AppCategoryNotes    AppCategory = "notes"
	AppCategoryDesign   AppCategory = "design"
	AppCategoryRemote   AppCategory = "remote"
	AppCategoryGame     AppCategory = "game"
	AppCategoryVideo    AppCategory = "video"
	AppCategoryOffice   AppCategory = "office"
	AppCategorySystem   AppCategory = "system"
	AppCategoryReading  AppCategory = "reading"
)

const (
	HighlightLaunchVsCompanion HighlightKind = "launch_vs_companion"
	HighlightAppStory          HighlightKind = "app_story"
	HighlightWorkdayWeekend    HighlightKind = "workday_weekend"
	HighlightToolHabit         HighlightKind = "tool_habit"
	HighlightBusiestDay        HighlightKind = "busiest_day"
)

// CalendarDate represents a local calendar date (year, month, day) without time-of-day.
type CalendarDate struct {
	Year  int
	Month time.Month
	Day   int
}

// EditionMeta describes one annual Wrapped edition and its sys-command availability window.
type EditionMeta struct {
	Year            int
	CommandID       string
	TitleI18nKey    string
	SubTitleI18nKey string
	Aliases         []string
	AvailableFrom   CalendarDate
	AvailableUntil  CalendarDate
}

// IsAvailableAt reports whether now (in local time) falls within [AvailableFrom, AvailableUntil] inclusive.
func (m EditionMeta) IsAvailableAt(now time.Time) bool {
	local := now.Local()
	cur := local.Year()*10000 + int(local.Month())*100 + local.Day()
	from := m.AvailableFrom.Year*10000 + int(m.AvailableFrom.Month)*100 + m.AvailableFrom.Day
	until := m.AvailableUntil.Year*10000 + int(m.AvailableUntil.Month)*100 + m.AvailableUntil.Day
	return cur >= from && cur <= until
}

// Rect describes logical screen or window coordinates.
type Rect struct {
	X      float32
	Y      float32
	Width  float32
	Height float32
}

// LaunchOrigin captures the real launcher state at the moment a Wrapped command is triggered.
type LaunchOrigin struct {
	HasOrigin      bool
	LauncherBounds Rect
	DisplayBounds  Rect
	QueryText      string
	QueryBarHeight float32
	QueryBgHex     string
	QueryTextHex   string
}

// DayBucket holds aggregated activity and top items for one calendar day in the target year.
type DayBucket struct {
	Date          string
	Count         int64
	TopAppID      string
	TopAppName    string
	TopPluginID   string
	TopPluginName string
}

// HourBucket holds aggregated activity and representative items for one hour of day (0..23).
type HourBucket struct {
	Hour          int
	Count         int64
	TopAppID      string
	TopAppName    string
	TopPluginID   string
	TopPluginName string
}

// NamedCount pairs a display name with an integer count.
type NamedCount struct {
	Name  string
	Count int64
}

// BusiestDayReport summarizes the single highest-activity day in the year.
type BusiestDayReport struct {
	Date       string
	Count      int64
	Multiplier float64
	Breakdown  []NamedCount
}

// QuietGapReport summarizes the longest consecutive zero-open gap inside the user's active coverage.
type QuietGapReport struct {
	Valid      bool
	StartDate  string
	EndDate    string
	ReturnDate string // First active date after the gap; empty when silence is ongoing.
	Returned   bool   // True only when a subsequent active day closed the gap.
	Days       int
	StartCol   int
	EndCol     int
}

// LateNightReport captures the latest recorded evening/late-night app launch moment.
type LateNightReport struct {
	Valid bool
	Time  string // HH:MM in local time
	Count int64
	App   AppRef
}

// MilestoneReport captures one round-number UI open milestone and a nearby correlated operation.
type MilestoneReport struct {
	Valid      bool
	Number     int64
	Timestamp  time.Time
	AppName    string
	ActionName string
}

// AppRef identifies one application with its display name and optional resolved icon.
type AppRef struct {
	ID   string
	Name string
	Icon common.WoxImage
}

// WorkdayWeekendReport compares median first-open times and top apps between workdays and weekends.
type WorkdayWeekendReport struct {
	HasComparison      bool
	WorkdayFirstMinute int // Minutes since 00:00
	WeekendFirstMinute int // Minutes since 00:00
	DiffMinutes        int // Weekend - Workday (positive means later on weekends)
	WorkdayTopApp      AppRef
	WeekendTopApp      AppRef
}

// AppSummary summarizes one launched application for the year.
type AppSummary struct {
	ID              string
	Name            string
	Icon            common.WoxImage
	Category        AppCategory
	Launches        int64
	ActiveDays      int
	Monthly         [12]int64
	WeekendLaunches int64
	FirstSeen       time.Time
}

// PluginSummary summarizes one plugin's non-app action usage for the year.
type PluginSummary struct {
	ID         string
	Name       string
	Icon       common.WoxImage
	Count      int64
	ActiveDays int
	Monthly    [12]int64
}

// MonthlyOpSplit tracks app launches versus other plugin actions per month.
type MonthlyOpSplit struct {
	AppLaunches  int64
	OtherActions int64
}

// AppStory captures the dynamically chosen Chapter 03 narrative.
type AppStory struct {
	Kind           AppStoryKind
	PrimaryApp     AppRef
	SecondaryApp   AppRef
	PrimaryCurve   [12]int64
	SecondaryCurve [12]int64
	FirstSeen      time.Time
	OvertakeMonth  int // 1..12 for RankReversal
	PairCount      int64
	WeekendCount   int64
	TotalCount     int64
	SpikeMonth     int // 1..12 for BriefInfatuation
	SpikeCount     int64
	AfterCount     int64
}

// ToolStory captures the dynamically chosen Chapter 04 habit narrative.
type ToolStory struct {
	Kind          ToolStoryKind
	PluginID      string
	PluginName    string
	Icon          common.WoxImage
	EarlyMonth    int // 1..12
	LateMonth     int // 1..12
	EarlyCount    int64
	LateCount     int64
	Monthly       [12]int64
	ActiveDays    int
	TriedCount    int
	RetainedCount int
}

// ShiftStory captures the dynamically chosen Chapter 05 narrative and chapter title.
type ShiftStory struct {
	Kind           ShiftStoryKind
	EarlyMonth     int // 1..12
	LateMonth      int // 1..12
	EarlyAppRatio  int // 0..10 rounded out of 10
	LateAppRatio   int // 0..10 rounded out of 10
	EarlyDailyAvg  float64
	LateDailyAvg   float64
	FocusedPercent int
	GapDays        int
	ReturnDate     string
	FirstDate      string
	TotalOpens     int64
}

// HighlightItem is one selectable personal discovery shown on the Postcard.
type HighlightItem struct {
	Kind HighlightKind
	Text string
	// Params holds structured fields for i18n formatting in UI editions.
	PrimaryName   string
	SecondaryName string
	CountA        int64
	CountB        int64
	MonthA        int
}

// YearReport is the single source of truth for one Wrapped year.
type YearReport struct {
	Year              int
	CoverageStart     time.Time
	CoverageEnd       time.Time
	Eligible          bool
	TotalOpens        int64
	TotalActions      int64
	TotalAppLaunches  int64
	ActiveDays        int
	IsShortTerm       bool
	DailyAvgOpens     float64
	HasEarlierHistory bool
	DistinctApps      int
	DistinctPlugins   int
	LongestStreak     int
	StreakStartDate   string
	StreakEndDate     string

	Days           []DayBucket
	Hours          [24]HourBucket
	PeakHour       int
	Weeks          [52]int64
	BusiestDay     BusiestDayReport
	QuietGap       QuietGapReport
	Milestone      MilestoneReport
	LateNight      LateNightReport
	WorkdayWeekend WorkdayWeekendReport

	TopApps             []AppSummary
	LongestCompanion    *AppSummary
	TopPlugins          []PluginSummary
	WallApps            []AppRef
	WallPlugins         []AppRef
	TotalTriedPlugins   int
	RetainedLatePlugins int
	MonthlyOps          [12]MonthlyOpSplit

	AppStory   AppStory
	ToolStory  ToolStory
	ShiftStory ShiftStory
	Highlights []HighlightItem

	SavedNote            string
	PreviousYearNote     string
	PreviousYearNoteDate string
}
