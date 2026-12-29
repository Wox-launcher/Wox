package launcher

import (
	"math/rand/v2"
	"time"

	"wox/common"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
	"wox/util/screen"
)

// Each mounted layer owns its deadlines. The window's existing motion clock
// wakes a static scene without requiring polling or a timer for each effect.
type motionInterval struct {
	spec common.ThemeViewInterval
	view *woxview.Decoration
	due  time.Time
}

// Store the samples, not screen coordinates. Changes to the window or free
// span remap the same placement instead of picking a new spot every frame.
type eventPlacement struct {
	spec       *common.ThemeViewPosition
	x, y, edge float32
	flip       bool
}

// bounds picks one of the fitting spans when the author reserves the center.
func (p eventPlacement) bounds(r ui.Rect) (ui.Rect, bool) {
	if p.spec == nil {
		return r, true
	}
	s := p.spec
	w, h := float32(s.Width), float32(s.Height)
	left, right := float32(s.Left), r.Width-float32(s.Right)-w
	top, bottom := float32(s.Top), r.Height-float32(s.Bottom)-h
	if left > right || top > bottom {
		return ui.Rect{}, false
	}
	x := p.x
	if s.CenterGap > 0 {
		before := min(right, (r.Width-float32(s.CenterGap))/2-w)
		after := max(left, (r.Width+float32(s.CenterGap))/2)
		switch {
		case before < left && after > right:
			return ui.Rect{}, false
		case before < left:
			left = after
		case after > right:
			right = before
		case x < .5:
			right, x = before, x*2
		default:
			left, x = after, x*2-1
		}
	}
	return ui.Rect{X: r.X + left + x*(right-left), Y: r.Y + top + p.y*(bottom-top), Width: w, Height: h}, true
}

func (i *motionInterval) schedule(now time.Time, rng *rand.Rand) {
	n := i.spec.MaxIntervalMs - i.spec.MinIntervalMs + 1
	pick := rand.IntN
	if rng != nil {
		pick = rng.IntN
	}
	ms := i.spec.MinIntervalMs + pick(n)
	i.due = now.Add(time.Duration(ms) * time.Millisecond)
}

// An explicit event takes priority. Once its slot is free, play at most one
// overdue occurrence and schedule from now, even after a long sleep.
func (l *motionLayer) advanceIntervals(now time.Time) time.Time {
	rng := l.intervalRandom
	var next *motionInterval
	for i := range l.intervals {
		item := &l.intervals[i]
		if item.due.IsZero() {
			item.schedule(now, rng)
		}
		if next == nil || item.due.Before(next.due) {
			next = item
		}
	}
	if next == nil || l.event != nil {
		return time.Time{}
	}
	if now.Before(next.due) {
		return next.due
	}
	next.schedule(now, rng)
	p := eventPlacement{spec: next.spec.RandomPosition}
	if p.spec != nil {
		unit, pick := rand.Float32, rand.IntN
		if rng != nil {
			unit, pick = rng.Float32, rng.IntN
		}
		p.x, p.y = unit(), unit()
		if p.spec.Edge == common.ThemeEdgeVisible {
			p.edge = unit()
		}
		p.flip = p.spec.RandomFlipX && pick(2) == 1
	}
	l.beginEvent(next.view, p)
	return time.Time{}
}

// A new event owns the entire transient slot, including its local transform.
func (l *motionLayer) beginEvent(view *woxview.Decoration, placement eventPlacement) {
	l.endEvent()
	l.event, l.placement = view, placement
	l.eventAt, l.triggerNext, l.triggerElapsed = time.Time{}, time.Time{}, 0
}

// A trigger can be interrupted or unmounted before its last keyframe.
// Only the separate top window can retain a native event scene.
func (l *motionLayer) endEvent() {
	if l.event != nil && l == l.owner.exterior {
		l.owner.painter.ReleaseBackdrop(l.event)
	}
	l.event = nil
}

// Resolve the original random samples against the visible parts of the
// exterior. An omitted edge retains the old whole-surface coordinates.
func (l *motionLayer) eventBounds(r ui.Rect) (ui.Rect, bool) {
	p := l.placement
	if p.spec == nil || p.spec.Edge == "" {
		return p.bounds(r)
	}
	if l.owner.outer == nil || l != l.owner.exterior {
		return ui.Rect{}, false
	}
	var strips [4]ui.Rect
	if l.visibleStrips != nil {
		strips = *l.visibleStrips
	} else {
		i := l.owner.outer.Insets
		if topStripOnly(i) {
			strips[0] = r
		} else {
			owner := ui.Rect{X: r.X + float32(i.Left), Y: r.Y + float32(i.Top), Width: r.Width - float32(i.Left+i.Right), Height: r.Height - float32(i.Top+i.Bottom)}
			strips = outerGeometry(owner, i, 1, screen.Rect{}).strips
		}
	}
	var candidates [4]ui.Rect
	n := 0
	for j, edge := range [...]common.ThemeViewEdge{common.ThemeEdgeTop, common.ThemeEdgeBottom, common.ThemeEdgeLeft, common.ThemeEdgeRight} {
		if edge != p.spec.Edge && p.spec.Edge != common.ThemeEdgeVisible {
			continue
		}
		if b, ok := p.bounds(strips[j]); ok {
			candidates[n] = b
			n++
		}
	}
	if n == 0 {
		return ui.Rect{}, false
	}
	return candidates[min(n-1, int(p.edge*float32(n)))], true
}
