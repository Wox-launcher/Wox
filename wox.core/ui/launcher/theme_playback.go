package launcher

import (
	"math/rand/v2"
	"time"

	"wox/common"
)

// Keep random decisions local to the mount. The source drawing, event
// transforms and interval deadlines still have independent clocks.
type layerPlayback struct {
	random          *rand.Rand
	current         *common.ThemeViewSegment
	start, duration time.Duration
}

// choose samples only at a boundary. Repainting the same instant must not
// consume more randomness, even when a surface is split into several strips.
func (p *layerPlayback) choose(spec *common.ThemeViewPlayback, from string, pick func(int) int) {
	total := 0
	for _, s := range spec.Segments {
		if s.From == from {
			total += s.Weight
		}
	}
	ticket := pick(total)
	for i := range spec.Segments {
		s := &spec.Segments[i]
		if s.From != from {
			continue
		}
		ticket -= s.Weight
		if ticket >= 0 {
			continue
		}
		p.current = s
		ms := s.EndMs - s.StartMs
		if s.MinDurationMs > 0 {
			ms = s.MinDurationMs + pick(s.MaxDurationMs-s.MinDurationMs+1)
		}
		p.duration = time.Duration(ms) * time.Millisecond
		return
	}
}

// Preserve overshoot at ordinary boundaries. After a very long suspension
// skip unobserved time instead of simulating an unbounded number of choices.
func (p *layerPlayback) sample(spec *common.ThemeViewPlayback, elapsed time.Duration) time.Duration {
	pick := rand.IntN
	limit := 64
	if p.random != nil {
		// A fixed-time preview can seek up to 600 s through 100 ms segments.
		pick = p.random.IntN
		limit = 6001
	}
	if p.current == nil || elapsed < p.start {
		p.start = 0
		p.choose(spec, spec.Start, pick)
	}
	for n := 0; elapsed-p.start >= p.duration; n++ {
		p.start += p.duration
		p.choose(spec, p.current.To, pick)
		if n+1 == limit {
			p.start = elapsed
			break
		}
	}
	s := p.current
	fraction := float64(elapsed-p.start) / float64(p.duration)
	return time.Duration(s.StartMs)*time.Millisecond + time.Duration(fraction*float64(s.EndMs-s.StartMs)*float64(time.Millisecond))
}

// A finite timeline may already be at rest within a range. Wake at its
// boundary anyway. Scale sprite deadlines, keeping continuous motion at 60 Hz.
func (p *layerPlayback) nextWake(elapsed, wait time.Duration) time.Duration {
	left := p.duration - (elapsed - p.start)
	if wait <= 0 {
		return left
	}
	if wait != themeFrameInterval {
		span := time.Duration(p.current.EndMs-p.current.StartMs) * time.Millisecond
		wait = max(themeFrameInterval, time.Duration(float64(wait)*float64(p.duration)/float64(span)))
	}
	return min(wait, left)
}

// A mount owns one playhead per group. A hidden, reset or late-mounted
// member samples the same branch as the layers that remained visible.
type sharedPlayback struct {
	route            layerPlayback
	origin, pausedAt time.Time
}

// Pause on the editor transaction, independent of each layer's paint cadence.
func (g *sharedPlayback) setPaused(now time.Time, paused bool) {
	if g.origin.IsZero() {
		g.origin = now
	}
	if paused && g.pausedAt.IsZero() {
		g.pausedAt = now
	}
	if !paused && !g.pausedAt.IsZero() {
		g.origin = g.origin.Add(now.Sub(g.pausedAt))
		g.pausedAt = time.Time{}
	}
}

// Both the main window and the accessory may be the first to paint.
func (g *sharedPlayback) elapsed(now time.Time) time.Duration {
	if g.origin.IsZero() {
		g.origin = now
	}
	if !g.pausedAt.IsZero() {
		now = g.pausedAt
	}
	return max(0, now.Sub(g.origin))
}
