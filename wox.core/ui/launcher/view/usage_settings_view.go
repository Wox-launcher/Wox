package view

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"

	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// UsageRankingIconSize is the logical size shared by image decoding and both lists.
const UsageRankingIconSize = 18

// UsagePeriod describes one report period selector.
type UsagePeriod struct {
	ID       string
	Label    string
	Selected bool
	OnSelect func()
}

// UsageKPI contains one usage summary value and its semantic visual treatment.
type UsageKPI struct {
	Label   string
	Value   int64
	Primary bool
}

// UsageDay contains one daily activity bucket.
type UsageDay struct {
	Date  string
	Count int64
}

// UsageRankingItem contains one ranked app or plugin.
type UsageRankingItem struct {
	Name  string
	Count int64
	Icon  *woxui.Image
}

// UsageSettingsProps contains the local usage report presentation data.
type UsageSettingsProps struct {
	Width           float32
	Height          float32
	Theme           woxcomponent.ControlTheme
	AnimateEntrance bool
	Title           string
	HeatmapLess     string
	HeatmapMore     string
	ActivityTitle   string
	TopAppsTitle    string
	TopPluginsTitle string
	EmptyLabel      string
	Periods         []UsagePeriod
	Error           string
	KPIs            []UsageKPI
	Days            []UsageDay
	MonthLabels     []string
	TopApps         []UsageRankingItem
	TopPlugins      []UsageRankingItem
	HeatmapAccent   woxui.Color
}

// UsageSettingsView builds the responsive dashboard used by the Usage settings route.
func UsageSettingsView(props UsageSettingsProps) woxwidget.Widget {
	contentWidth := SettingsPageContentWidth(props.Width)
	children := []woxwidget.Widget{
		woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
			return usageSummaryHeader(props, contentWidth, measure)
		}},
	}
	if props.Error != "" {
		children = append(children, woxwidget.TextBlock{
			Value: props.Error, Width: contentWidth, MinLineHeight: props.Theme.Scaled(20),
			Style: woxui.TextStyle{Size: props.Theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: props.Theme.Error,
		})
	}
	children = append(children, usageKPIGrid(props, contentWidth), usageActivityPanel(props, contentWidth), usageRankings(props, contentWidth))
	return SettingsPage(SettingsPageProps{
		Theme: props.Theme, ID: "usage-page-scroll", Width: props.Width, Height: props.Height, SeparateSections: true, Children: children,
	})
}

// usageTextWidth measures translated labels with the same font as their controls.
func usageTextWidth(measure woxwidget.TextMeasurer, text string, style woxui.TextStyle) float32 {
	if measure != nil {
		if metrics, err := measure.MeasureText(text, style); err == nil {
			return float32(math.Ceil(float64(metrics.Size.Width)))
		}
	}
	return settingsChoiceEstimateTextWidth(text, style.Size)
}

// Equal side columns keep the period selector centered until it needs its own row.
func usageSummaryHeader(props UsageSettingsProps, width float32, measure woxwidget.TextMeasurer) woxwidget.Widget {
	s := props.Theme.Scaled
	gap := s(12)
	titleStyle := woxui.TextStyle{Size: s(woxcomponent.SettingsPageTitleFontSize), Weight: woxui.FontWeightSemibold}
	title := woxwidget.TextBlock{Value: props.Title, Style: titleStyle, Color: props.Theme.Text, MinLineHeight: s(28)}
	selector := usagePeriodSelector(props, width, measure)
	titleWidth := usageTextWidth(measure, props.Title, titleStyle)
	if width >= 2*(titleWidth+gap)+selector.Width {
		return woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: gap, Children: []woxwidget.Widget{
			woxwidget.Expanded{Child: title}, selector, woxwidget.Expanded{Child: woxwidget.Container{}},
		}}
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: gap, Children: []woxwidget.Widget{title, selector}}
}

// Let segments wrap at very narrow widths instead of clipping the last period.
func usagePeriodSelector(props UsageSettingsProps, width float32, measure woxwidget.TextMeasurer) woxwidget.Container {
	s := props.Theme.Scaled
	padding := s(3)
	selectorWidth := 2 * padding
	buttons := woxwidget.Wrap{RunGap: s(4)}
	for _, period := range props.Periods {
		labelWidth := usageTextWidth(measure, period.Label, woxui.TextStyle{Size: s(woxcomponent.CompactButtonFontSize)})
		buttonWidth := max(s(64), labelWidth+2*s(16))
		selectorWidth += buttonWidth
		onSelect := period.OnSelect
		if period.Selected {
			onSelect = nil
		}
		buttons.Children = append(buttons.Children, woxcomponent.WoxSegmentedButton(woxcomponent.SegmentedButtonProps{
			ID: "usage-period-" + period.ID, Label: period.Label, Width: buttonWidth,
			Selected: period.Selected, Theme: props.Theme, OnTap: onSelect,
		}))
	}
	return woxwidget.Container{
		Width: min(width, selectorWidth), Radius: s(8), Color: props.Theme.InputBackground, BorderColor: usageOutlineColor(props.Theme), BorderWidth: 1,
		Padding: woxwidget.UniformInsets(padding), Child: buttons,
	}
}

// Usage totals are nonnegative. Keep the exact count visible even for all-time reports.
func usageCount(value int64) string {
	text := strconv.FormatInt(value, 10)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return text
}

// Measure the largest total before choosing columns so a long all-time count can reflow.
func usageKPIGrid(props UsageSettingsProps, width float32) woxwidget.Widget {
	return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
		theme := props.Theme
		s := theme.Scaled
		grid := woxwidget.Grid{Width: width, Columns: 4, ColumnGap: s(16), RowGap: s(12), CrossAxisAlignment: woxwidget.CrossAxisCenter}
		minWidth := s(144)
		for _, item := range props.KPIs {
			style := woxui.TextStyle{Size: s(22), Weight: woxui.FontWeightSemibold}
			color := theme.TextSecondary
			if item.Primary {
				style.Size = s(36)
				color = theme.Text
			}
			count := usageCount(item.Value)
			// Choose columns using the final number, even while the displayed count is shorter.
			minWidth = max(minWidth, usageTextWidth(measure, count, style))
			text := woxwidget.Text{Value: count, Style: style, Color: color}
			var value woxwidget.Widget = text
			if item.Primary && props.AnimateEntrance {
				value = usageCountEntrance(text, item.Value)
			}
			grid.Children = append(grid.Children, woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(woxcomponent.SettingsDescriptionGap), Children: []woxwidget.Widget{
				woxwidget.TextBlock{Value: item.Label, MinLineHeight: s(18), Style: woxui.TextStyle{Size: s(woxcomponent.SettingsLabelFontSize)}, Color: theme.TextSecondary},
				value,
			}})
		}
		for grid.Columns > 1 && width < float32(grid.Columns)*minWidth+float32(grid.Columns-1)*grid.ColumnGap {
			grid.Columns /= 2
		}
		return grid
	}}
}

// The chart is the only enclosed surface; the summary and rankings sit on the page.
func usageActivityPanel(props UsageSettingsProps, width float32) woxwidget.Widget {
	theme := props.Theme
	s := theme.Scaled
	legend := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: s(4), CrossAxisAlignment: woxwidget.CrossAxisCenter}
	label := func(value string) woxwidget.Text {
		return woxwidget.Text{Value: value, Style: woxui.TextStyle{Size: s(11)}, Color: theme.TextSecondary}
	}
	legend.Children = append(legend.Children, label(props.HeatmapLess))
	for level := 0; level <= 4; level++ {
		legend.Children = append(legend.Children, woxwidget.Container{
			Width: s(12), Height: s(12), Radius: s(2), Color: usageHeatmapColor(level, props.HeatmapAccent, theme),
		})
	}
	legend.Children = append(legend.Children, label(props.HeatmapMore))
	title := usageSectionTitle(props.ActivityTitle, theme)
	header := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: s(woxcomponent.SettingsContentGap), CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: []woxwidget.Widget{woxwidget.Expanded{Child: title}, legend}}
	if width < s(380) {
		header.Axis = woxwidget.Vertical
		header.CrossAxisAlignment = woxwidget.CrossAxisStart
		header.Children = []woxwidget.Widget{title, legend}
	}
	padding := s(20)
	return woxcomponent.WoxPanel(woxcomponent.PanelProps{
		Width: width, Padding: woxwidget.UniformInsets(padding), BorderColor: usageOutlineColor(theme), Theme: theme,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: s(16), Children: []woxwidget.Widget{
			header, usageHeatmap(props, max(0, width-2*padding)),
		}},
	})
}

func usageSectionTitle(title string, theme woxcomponent.ControlTheme) woxwidget.TextBlock {
	return woxwidget.TextBlock{Value: title, MinLineHeight: theme.Scaled(20), Color: theme.Text,
		Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}}
}

type usageHeatmapDay struct {
	date  time.Time
	count int64
}

type usageHeatmapThresholds struct {
	low    int64
	medium int64
	high   int64
}

// The report supplies a continuous year of local days, including zero counts.
// Prepare buckets outside Paint so scrolling does not reparse or sort dates.
func usageHeatmap(props UsageSettingsProps, width float32) woxwidget.Widget {
	theme := props.Theme
	s := theme.Scaled
	days := make([]usageHeatmapDay, 0, len(props.Days))
	positive := make([]int64, 0, len(props.Days))
	for _, day := range props.Days {
		date, err := time.Parse(time.DateOnly, day.Date)
		if err != nil {
			continue
		}
		days = append(days, usageHeatmapDay{date: date, count: day.Count})
		if day.Count > 0 {
			positive = append(positive, day.Count)
		}
	}
	if len(days) == 0 {
		return woxwidget.Align{Width: width, Height: s(120), Vertical: 0.5, Horizontal: 0.5, Child: woxwidget.Text{
			Value: props.EmptyLabel, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary,
		}}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].date.Before(days[j].date) })
	thresholds := usageHeatmapThresholdValues(positive)
	offset := int(days[0].date.Weekday())
	weeks := float32((offset + len(days) + 6) / 7)
	gap := min(s(2), width/weeks/3)
	cell := min(s(13), (width-(weeks-1)*gap)/weeks)
	step := cell + gap
	gridWidth := weeks*step - gap
	gridHeight := 7*step - gap
	empty := usageHeatmapColor(0, props.HeatmapAccent, theme)
	radius := min(s(2), cell/3)
	drawGrid := func(elapsed time.Duration) woxwidget.Widget {
		return woxwidget.Painter{Width: gridWidth, Height: gridHeight, Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
			activeIndex := 0
			for i, day := range days {
				pos := offset + i
				rect := woxui.Rect{X: bounds.X + float32(pos/7)*step, Y: bounds.Y + float32(pos%7)*step, Width: cell, Height: cell}
				color := empty
				if day.count > 0 {
					target := usageHeatmapColor(thresholds.level(day.count), props.HeatmapAccent, theme)
					color = usageDayReveal(empty, target, elapsed, activeIndex, len(positive))
					activeIndex++
				}
				list.FillRoundedRect(rect, radius, color)
			}
		}}
	}
	var grid woxwidget.Widget
	if props.AnimateEntrance && len(positive) > 0 {
		grid = woxwidget.TimelineAnimation{Key: "usage-heatmap-entrance", Duration: usageHeatmapDuration, Builder: drawGrid}
	} else {
		grid = drawGrid(usageHeatmapDuration)
	}
	months := usageMonthLabels(days, props.MonthLabels, offset, step, gridWidth, theme)
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(4), Children: []woxwidget.Widget{months, grid}}
}

// Label month starts in the trailing year only. Use a uniform interval when translated
// labels would collide, including the last label that moves left to fit the chart.
func usageMonthLabels(days []usageHeatmapDay, names []string, offset int, step, width float32, theme woxcomponent.ControlTheme) woxwidget.Widget {
	return woxwidget.TextLayoutBuilder{Build: func(_ woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
		s := theme.Scaled
		style := woxui.TextStyle{Size: s(woxcomponent.SettingsSectionMetadataFontSize), Weight: woxui.FontWeightMedium}
		type monthLabel struct {
			text        string
			left, right float32
		}
		months := make([]monthLabel, 0, 12)
		end := days[len(days)-1].date
		start := time.Date(end.Year(), end.Month()-11, 1, 0, 0, 0, 0, time.UTC)
		for i, day := range days {
			if day.date.Day() != 1 || day.date.Before(start) {
				continue
			}
			month := int(day.date.Month())
			label := strconv.Itoa(month)
			if month <= len(names) {
				label = names[month-1]
			}
			labelWidth := usageTextWidth(measure, label, style)
			left := min(float32((offset+i)/7)*step, width-labelWidth)
			months = append(months, monthLabel{label, left, left + labelWidth})
		}
		labels := woxwidget.Stack{Width: width, Height: s(16)}
		for _, interval := range []int{1, 2, 3, 4, 6, 12} {
			for i := 0; i < len(months); i += interval {
				month := months[i]
				if month.left < 0 || (i > 0 && month.left < months[i-interval].right+s(8)) {
					labels.Children = nil
					break
				}
				labels.Children = append(labels.Children, woxwidget.StackChild{Left: month.left, Child: woxwidget.Text{Value: month.text, Style: style, Color: theme.TextSecondary}})
			}
			if len(labels.Children) > 0 {
				break
			}
		}
		return labels
	}}
}

// Compare active days only, so sparse histories still show differences in usage.
func usageHeatmapThresholdValues(positive []int64) usageHeatmapThresholds {
	if len(positive) == 0 {
		return usageHeatmapThresholds{}
	}
	sort.Slice(positive, func(i, j int) bool { return positive[i] < positive[j] })
	percentile := func(value float64) int64 {
		index := int(float64(len(positive)-1) * value)
		return positive[min(max(0, index), len(positive)-1)]
	}
	return usageHeatmapThresholds{low: percentile(0.25), medium: percentile(0.50), high: percentile(0.75)}
}

// Zero stays distinct from every active day, including ties at the lowest quartile.
func (thresholds usageHeatmapThresholds) level(count int64) int {
	switch {
	case count <= 0:
		return 0
	case count > thresholds.high:
		return 4
	case count > thresholds.medium:
		return 3
	case count > thresholds.low:
		return 2
	default:
		return 1
	}
}

// The legend and the daily cells share the same five fills.
func usageHeatmapColor(level int, accent woxui.Color, theme woxcomponent.ControlTheme) woxui.Color {
	if level == 0 {
		return usageWithAlpha(theme.Text, 18)
	}
	return usageWithAlpha(accent, uint8(56+level*41))
}

// Size the divider from the taller list, including wrapped headings and empty states.
func usageRankings(props UsageSettingsProps, width float32) woxwidget.Widget {
	theme := props.Theme
	s := theme.Scaled
	apps := usageRankingPanel(props.TopAppsTitle, props.TopApps, icons.UsageApps, props.EmptyLabel, theme)
	plugins := usageRankingPanel(props.TopPluginsTitle, props.TopPlugins, icons.UsageExtension, props.EmptyLabel, theme)
	if width < s(640) {
		return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(woxcomponent.SettingsSectionGap), Children: []woxwidget.Widget{apps, plugins}}
	}
	lists := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: s(64), Children: []woxwidget.Widget{
		woxwidget.Expanded{Child: apps}, woxwidget.Expanded{Child: plugins},
	}}
	return woxwidget.Stack{SizeToFirstChild: true, Children: []woxwidget.StackChild{
		{Child: lists},
		{StretchHeight: true, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, MainAxisAlignment: woxwidget.MainAxisCenter, CrossAxisAlignment: woxwidget.CrossAxisStretch,
			Children: []woxwidget.Widget{woxwidget.Container{Width: 1, Color: usageOutlineColor(theme)}},
		}},
	}}
}

// Both rankings use the same numeric gutter and icon slot, even for missing images.
func usageRankingPanel(title string, items []UsageRankingItem, fallback, emptyLabel string, theme woxcomponent.ControlTheme) woxwidget.Widget {
	body := woxwidget.Flex{Axis: woxwidget.Vertical}
	if len(items) == 0 {
		body.Children = append(body.Children, woxwidget.TextBlock{Value: emptyLabel, MinLineHeight: theme.Scaled(24), Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsSecondaryFontSize)}, Color: theme.TextSecondary})
	}
	for index, item := range items {
		body.Children = append(body.Children, usageRankingRow(index, item, fallback, theme))
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(woxcomponent.SettingsContentGap), Children: []woxwidget.Widget{usageSectionTitle(title, theme), body}}
}

// Reserve the exact count before ellipsizing a long name. Hover reveals the full name.
func usageRankingRow(index int, item UsageRankingItem, fallback string, theme woxcomponent.ControlTheme) woxwidget.Widget {
	s := theme.Scaled
	size := s(UsageRankingIconSize)
	var icon woxwidget.Widget
	if item.Icon != nil {
		icon = woxwidget.Image{Source: item.Icon, Width: size, Height: size, Fit: woxwidget.ImageFitContain}
	} else {
		icon = woxcomponent.IconGlyph(fallback, size, theme.TextSecondary)
	}
	name := woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
		Key: woxwidget.Key(fmt.Sprintf("%s-rank-%d", fallback, index)), Message: item.Name, OnlyWhenTruncated: true, Theme: theme,
		Child: woxwidget.TextBlock{Value: item.Name, MaxLines: 1, HardEllipsis: true, Style: woxui.TextStyle{Size: s(woxcomponent.SettingsLabelFontSize)}, Color: theme.Text},
	})
	meta := woxui.TextStyle{Size: s(woxcomponent.SettingsSecondaryFontSize), Weight: woxui.FontWeightMedium}
	return woxwidget.Align{Height: s(34), Vertical: 0.5, Child: woxwidget.Flex{
		Axis: woxwidget.Horizontal, Gap: s(12), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.TextBlock{Value: strconv.Itoa(index + 1), Width: s(16), Centered: true, MaxLines: 1, Style: meta, Color: theme.TextSecondary},
			icon, woxwidget.Expanded{Child: name},
			woxwidget.Text{Value: usageCount(item.Count), Style: meta, Color: theme.TextSecondary},
		},
	}}
}

func usageOutlineColor(theme woxcomponent.ControlTheme) woxui.Color {
	color := theme.Border
	if color.A == 0 {
		color = theme.TextSecondary
	}
	return usageWithAlpha(color, 34)
}

func usageWithAlpha(color woxui.Color, alpha uint8) woxui.Color {
	color.A = alpha
	return color
}
