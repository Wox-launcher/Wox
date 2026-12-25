// Package scheduler plans periodic work without owning plugin state or clocks.
package scheduler

import (
	"hash/fnv"
	"time"
)

// Window is inclusive. Exact jobs have Due == Latest.
type Window struct {
	Due, Latest time.Time
}

// Next advances from the planned slot, skipping missed periods after sleep or slow work.
func Next(slot time.Time, period time.Duration, now time.Time) time.Time {
	if period <= 0 {
		return time.Time{}
	}
	if slot.IsZero() {
		return now.Add(period)
	}
	if slot.After(now) {
		return slot
	}
	// Preserve the slot's clock across disk-backed wall times and live timers.
	elapsed := now.Sub(slot)
	return slot.Add(elapsed - elapsed%period).Add(period)
}

// Plan intersects the windows that can share the earliest deadline. Later jobs
// stay unclaimed. A stable offset spreads unrelated owners across the slack.
func Plan(owner string, windows []Window, quietUntil time.Time) Window {
	if len(windows) == 0 {
		return Window{}
	}
	end := windows[0].Latest
	for _, w := range windows[1:] {
		if w.Latest.Before(end) {
			end = w.Latest
		}
	}
	var start time.Time
	for _, w := range windows {
		if !w.Due.After(end) && w.Due.After(start) {
			start = w.Due
		}
	}
	if slack := end.Sub(start); slack > 0 {
		h := fnv.New32a()
		_, _ = h.Write([]byte(owner))
		start = start.Add(slack * time.Duration(h.Sum32()%1000) / 1000)
		if quietUntil.After(start) {
			start = quietUntil
			if start.After(end) {
				start = end
			}
		}
	}
	return Window{Due: start, Latest: end}
}

// Cadence represents a repeating clock. A zero period has no phase.
type Cadence struct {
	Slot   time.Time
	Period time.Duration
}

// Compatible clocks can share all ticks of the slower clock.
func (c Cadence) Compatible(period time.Duration) bool {
	return period > 0 && c.Period > 0 && max(period, c.Period)%min(period, c.Period) == 0
}

// Align delays a regular refresh toward a compatible clock. Restrict the
// correction to half a period and 30s per successful refresh. Never advance
// a request or change the interval of a slower peer.
func (c Cadence) Align(due time.Time, period time.Duration) time.Time {
	if !c.Compatible(period) || c.Slot.IsZero() {
		return due
	}
	step := min(period, c.Period)
	offset := due.Sub(c.Slot)
	delay := -(offset % step)
	if delay < 0 {
		delay += step
	}
	if limit := min(period/2, 30*time.Second); delay > limit {
		return due.Add(limit)
	}
	// Use the same clock as the anchor once aligned. A persisted wall-clock
	// timestamp can otherwise drift a few nanoseconds past a monotonic timer.
	return c.Slot.Add(offset).Add(delay)
}
