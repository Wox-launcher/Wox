package view

import (
	"math"
	"time"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const (
	usageCountDuration   = 500 * time.Millisecond
	usageHeatmapDelay    = 200 * time.Millisecond
	usageHeatmapStagger  = 180 * time.Millisecond
	usageDayFade         = 220 * time.Millisecond
	usageHeatmapDuration = usageHeatmapDelay + usageHeatmapStagger + usageDayFade
)

// Keep the clock independent of the selected period. Only leaving the tab unmounts it.
func usageCountEntrance(text woxwidget.Text, total int64) woxwidget.Widget {
	animation := woxwidget.TimelineAnimation{
		Key: "usage-opens-entrance", Duration: usageCountDuration,
		Builder: func(elapsed time.Duration) woxwidget.Widget {
			if elapsed >= usageCountDuration || total == 0 {
				return text
			}
			remaining := 1 - float64(elapsed)/float64(usageCountDuration)
			frame := text
			frame.Value = usageCount(int64(math.Round(float64(total) * (1 - remaining*remaining*remaining))))
			return frame
		},
	}
	if total == 0 {
		animation.Elapsed = usageCountDuration
	}
	return animation
}

// Stagger active days only, so even a short history at the far right starts on time.
func usageDayReveal(empty, target woxui.Color, elapsed time.Duration, index, count int) woxui.Color {
	if elapsed >= usageHeatmapDuration {
		return target
	}
	start := usageHeatmapDelay + usageHeatmapStagger*time.Duration(index)/time.Duration(max(1, count-1))
	if elapsed <= start {
		return empty
	}
	if elapsed >= start+usageDayFade {
		return target
	}
	t := float32(elapsed-start) / float32(usageDayFade)
	t = t * t * (3 - 2*t)
	// Interpolate premultiplied colors to avoid a bright gray flash between translucent fills.
	from, to := float32(empty.A)*(1-t), float32(target.A)*t
	channel := func(a, b uint8) uint8 {
		return uint8((from*float32(a)+to*float32(b))/(from+to) + 0.5)
	}
	return woxui.Color{R: channel(empty.R, target.R), G: channel(empty.G, target.G), B: channel(empty.B, target.B), A: uint8(from + to + 0.5)}
}
