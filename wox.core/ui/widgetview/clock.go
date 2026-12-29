package widgetview

import (
	"context"
	"fmt"
	"time"

	widgetmodel "wox/common/widget"
	"wox/i18n"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
	"wox/util"
)

type widgetClockFormat uint8

const (
	widgetClockDuration widgetClockFormat = iota
	widgetClockMedia
	widgetClockAge
)

type widgetClockProps struct {
	appearance  func(string, string, ui.Color) ui.Color
	clock       widgetmodel.Clock
	size, width float32
	color       ui.Color
	format      widgetClockFormat
	theme       component.ControlTheme
	occluded    bool
	ageHint     func(string, widget.Widget) widget.Widget
}
type widgetClockState struct{ timer *time.Timer }

func widgetClock(id string, props widgetClockProps) widget.Widget {
	return widget.Stateful{Key: widget.Key("widget-clock-" + id), Type: (*widgetClockState)(nil), Widget: props, CreateState: func() widget.State { return &widgetClockState{} }}
}
func (*widgetClockState) InitState(widget.StateContext, any) {}
func (s *widgetClockState) DidUpdateWidget(_ widget.StateContext, old, new any) {
	previous, next := old.(widgetClockProps), new.(widgetClockProps)
	if previous.clock != next.clock || previous.format != next.format || previous.occluded != next.occluded {
		s.Dispose()
	}
}
func (s *widgetClockState) Dispose() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}

// Build schedules the next label change independently of the plugin's refresh interval.
func (s *widgetClockState) Build(ctx widget.StateContext, value any) widget.Widget {
	p := value.(widgetClockProps)
	c := p.clock
	absolute := c.EndsAtMs > 0 || c.StartedAtMs > 0
	if absolute {
		c.Countdown = c.EndsAtMs > 0
		// A stopwatch is unbounded. Playback can have a known track duration.
		if !c.Countdown && p.format == widgetClockDuration {
			c.DurationMs = 0
		}
	}
	now := time.Now()
	elapsed, ms := c.Reading(now)
	if p.format == widgetClockAge {
		age := time.Duration(elapsed) * time.Millisecond
		label, hint := widgetUpdateAge(age, c.ObservedAtMs)
		if !p.occluded {
			s.wakeAfter(ctx, nextWidgetAgeChange(age))
		}
		return p.ageHint(hint, widget.Semantics{Role: ui.AccessibilityRoleText, Label: label, Description: hint, Child: widget.TextBlock{
			LineHeight: p.theme.Scaled(widgetCardHeaderHeight), AlignmentY: .5,
			Value: label, MaxLines: 1, HardEllipsis: true, ShrinkWrap: true, Color: p.color, Style: ui.TextStyle{Size: p.size},
		}})
	}
	seconds := ms / 1000
	if c.Countdown && ms%1000 != 0 {
		seconds++
	}
	if !p.occluded && c.IsRunning() && (!c.Countdown || ms > 0) && (c.DurationMs == 0 || elapsed < c.DurationMs) {
		delay := 1000 - elapsed%1000
		if c.Countdown {
			// Countdown labels round up. At an exact second the next change is a full second away.
			delay = (ms-1)%1000 + 1
		}
		s.wakeAfter(ctx, time.Duration(delay)*time.Millisecond)
	}
	label := fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	if absolute {
		label = mediaTime(seconds)
	}
	paint := func(key string, fallback ui.Color) ui.Color {
		if p.appearance == nil {
			return fallback
		}
		return p.appearance(key, "", fallback)
	}
	if p.format == widgetClockMedia {
		if c.DurationMs == 0 {
			return cardText(mediaTime(seconds), p.width, p.size, p.color)
		}
		t := p.theme
		timeLabel := func(s int64) widget.Widget {
			return widget.Text{Value: mediaTime(s), Style: ui.TextStyle{Size: p.size}, Color: p.color}
		}
		bar := widget.Expanded{Child: widget.LayoutBuilder{Build: func(available ui.Size) widget.Widget {
			h := t.Scaled(3)
			w := available.Width * float32(elapsed) / float32(c.DurationMs)
			var fill widget.Widget
			if w > 0 {
				fill = widget.Container{Width: w, Height: h, Radius: h / 2, Color: paint("ProgressColor", t.TextSecondary)}
			}
			return widget.Container{Width: available.Width, Height: h, Radius: h / 2, Color: paint("TrackColor", t.Border), Child: fill}
		}}}
		return widget.Container{Width: p.width, Child: widget.Flex{Axis: widget.Horizontal, Gap: t.Scaled(8), CrossAxisAlignment: widget.CrossAxisCenter, Children: []widget.Widget{timeLabel(seconds), bar, timeLabel(c.DurationMs / 1000)}}}
	}
	color := woxview.ColorValue(c.Color.ForAppearance(p.theme.Dark)).Resolve(p.theme, p.color)
	if c.Countdown && c.DurationMs > 0 {
		height := p.theme.Scaled(3)
		track := widget.Container{Width: p.width, Height: height, Color: paint("TrackColor", p.theme.Border), Radius: height / 2}
		if elapsed > 0 {
			track.Child = widget.Container{Width: p.width * float32(min(elapsed, c.DurationMs)) / float32(c.DurationMs), Height: height, Radius: height / 2, Color: paint("ProgressColor", color)}
		}
		return widget.Flex{Axis: widget.Vertical, Gap: p.theme.Scaled(2), Children: []widget.Widget{cardText(label, p.width, p.size, p.color), track}}
	}
	return cardText(label, p.width, p.size, paint("ValueColor", color))
}

// Keep the compact heading and its full tooltip on the same clock tick.
func widgetUpdateAge(age time.Duration, updatedAtMs int64) (label, hint string) {
	ctx := context.Background()
	lang := i18n.GetI18nManager()
	exact := util.FormatTimestamp(updatedAtMs)
	format := func(count time.Duration, compact, one, many string) (string, string) {
		label := fmt.Sprintf(lang.TranslateWox(ctx, compact), count)
		if count == 1 {
			return label, fmt.Sprintf(lang.TranslateWox(ctx, one), exact)
		}
		return label, fmt.Sprintf(lang.TranslateWox(ctx, many), count, exact)
	}
	switch {
	case age < time.Minute:
		return lang.TranslateWox(ctx, "i18n:ui_widget_age_now"), fmt.Sprintf(lang.TranslateWox(ctx, "i18n:ui_widget_updated_now"), exact)
	case age < time.Hour:
		return format(age/time.Minute, "i18n:ui_widget_age_minutes", "i18n:ui_widget_updated_minute", "i18n:ui_widget_updated_minutes")
	case age < 24*time.Hour:
		return format(age/time.Hour, "i18n:ui_widget_age_hours", "i18n:ui_widget_updated_hour", "i18n:ui_widget_updated_hours")
	default:
		return format(age/(24*time.Hour), "i18n:ui_widget_age_days", "i18n:ui_widget_updated_day", "i18n:ui_widget_updated_days")
	}
}

// Relative labels change at whole minutes, then at whole hours or days as the data ages.
func nextWidgetAgeChange(age time.Duration) time.Duration {
	unit := time.Minute
	if age >= 24*time.Hour {
		unit = 24 * time.Hour
	} else if age >= time.Hour {
		unit = time.Hour
	}
	return unit - age%unit
}

// Keep one wakeup per mounted clock and discard callbacks from a replaced snapshot.
func (s *widgetClockState) wakeAfter(ctx widget.StateContext, delay time.Duration) {
	if s.timer != nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		_ = ui.Post(func() {
			if ctx.Mounted() && s.timer == timer {
				s.timer = nil
				ctx.Invalidate()
			}
		})
	})
	s.timer = timer
}

func mediaTime(seconds int64) string {
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
