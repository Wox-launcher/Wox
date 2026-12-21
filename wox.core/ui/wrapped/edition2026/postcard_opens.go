package edition2026

import (
	"strings"
	"time"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Match the report's Jan 1-based buckets, including the extra days in the last week.
func (s *session) weekDetail(week int) string {
	r := &s.deps.Report
	start := time.Date(r.Year, time.January, 1+week*7, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 0, 6)
	if week == len(r.Weeks)-1 {
		end = time.Date(r.Year, time.December, 31, 0, 0, 0, 0, time.Local)
	}
	if !r.CoverageEnd.IsZero() && r.CoverageEnd.Before(end) {
		if r.CoverageEnd.Before(start) {
			return start.Format("01/02") + "–" + end.Format("01/02") + " · —"
		}
		end = r.CoverageEnd
	}
	dates := start.Format("01/02")
	if start.YearDay() != end.YearDay() {
		dates += "–" + end.Format("01/02")
	}
	return dates + " · " + s.trFmt("i18n:ui_wrapped_count_times", "{count}", formatComma(r.Weeks[week]))
}

// Only active dates get a slot on short reports. Explicit labels preserve gaps
// between visits without filling the chart with hundreds of empty dates.
func (s *session) postcardOpensChart(width, progress float32) woxwidget.Widget {
	r := &s.deps.Report
	counts := r.Weeks[:]
	var dates []string
	title, peakLabel := "i18n:ui_wrapped_weekly_opens", "i18n:ui_wrapped_peak_week"
	if r.IsShortTerm {
		daily := make([]int64, 0, r.ActiveDays)
		for _, day := range r.Days {
			if day.Count > 0 {
				daily = append(daily, day.Count)
				dates = append(dates, strings.ReplaceAll(shortMonthDay(day.Date), "-", "/"))
			}
		}
		if len(daily) > 0 {
			counts = daily
			title, peakLabel = "i18n:ui_wrapped_daily_opens", "i18n:ui_wrapped_peak_day"
		}
	}

	peak := 0
	for i, n := range counts {
		if n > counts[peak] {
			peak = i
		}
	}
	selected := peak
	prefix := s.tr(peakLabel) + " · "
	if !s.exporting && s.hoveredOpenBar >= 0 && s.hoveredOpenBar < len(counts) {
		selected = s.hoveredOpenBar
		prefix = ""
	}
	var detail string
	if len(dates) > 0 {
		detail = dates[selected] + " · " + s.trFmt("i18n:ui_wrapped_count_times", "{count}", formatComma(counts[selected]))
	} else {
		detail = s.weekDetail(selected)
	}
	header := woxwidget.Flex{
		Axis: woxwidget.Horizontal, MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
		Children: []woxwidget.Widget{
			woxwidget.Text{Value: s.tr(title), Style: woxui.TextStyle{Size: 13, Weight: woxui.FontWeightSemibold}, Color: colorTextMuted},
			woxwidget.Text{Value: prefix + detail, Style: woxui.TextStyle{Size: 13, Weight: woxui.FontWeightSemibold}, Color: colorAmber},
		},
	}
	if len(counts) == 1 {
		return header
	}

	step := width / float32(len(counts))
	barW := step - 3
	if len(dates) > 0 {
		barW = min(56, step*.68)
	}
	chart := woxwidget.PaintOverlay{
		Child: woxwidget.Container{Width: width, Height: 44},
		Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
			for i, n := range counts {
				t := easeOutCubic((progress - .42*float32(i)/float32(len(counts)-1)) / .35)
				ratio := float32(n) / float32(max(int64(1), counts[peak]))
				h := max(float32(3), ratio*bounds.Height) * t
				bar := woxui.Rect{X: bounds.X + (float32(i)+.5)*step - barW/2, Y: bounds.Y + bounds.Height - h, Width: barW, Height: h}
				color := colorWithAlpha(colorTextPrimary, 130)
				if n == 0 {
					color = colorWithAlpha(colorTextPrimary, 32)
				}
				if i == selected {
					color = colorAmber
				}
				list.FillRoundedRect(bar, 1.5, color)
			}
		},
	}
	content := []woxwidget.Widget{chart}
	if len(dates) > 0 {
		labels := make([]woxwidget.Widget, 0, len(dates))
		for i, date := range dates {
			color := colorTextMuted
			if i == selected {
				color = colorAmber
			}
			labels = append(labels, woxwidget.TextBlock{Value: date, Width: step, Centered: true, MaxLines: 1, Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: color})
		}
		content = append(content, woxwidget.Flex{Axis: woxwidget.Horizontal, Children: labels})
	}
	update := func(i int) {
		if s.hoveredOpenBar != i {
			s.hoveredOpenBar = i
			s.invalidate()
		}
	}
	const id = "wrapped-postcard-opens"
	bars := woxwidget.Keyed{Key: id, Child: woxwidget.Gesture{
		ID: id,
		OnPointerObserve: func(ev woxui.PointerEvent) {
			update(min(len(counts)-1, max(0, int(ev.Position.X/step))))
		},
		OnHover: func(inside bool) {
			if !inside {
				update(-1)
			}
		},
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 6, Children: content},
	}}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 8, Children: []woxwidget.Widget{header, bars}}
}
