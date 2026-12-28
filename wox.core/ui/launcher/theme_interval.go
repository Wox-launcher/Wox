package launcher

import (
	"math/rand/v2"
	"time"

	"wox/common"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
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
	spec *common.ThemeViewPosition
	x, y float32
	flip bool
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

func (i *motionInterval) schedule(now time.Time) {
	ms := i.spec.MinIntervalMs + rand.IntN(i.spec.MaxIntervalMs-i.spec.MinIntervalMs+1)
	i.due = now.Add(time.Duration(ms) * time.Millisecond)
}

// An explicit event takes priority. Once its slot is free, play at most one
// overdue occurrence and schedule from now, even after a long sleep.
func (l *motionLayer) advanceIntervals(now time.Time) time.Time {
	var next *motionInterval
	for i := range l.intervals {
		item := &l.intervals[i]
		if item.due.IsZero() {
			item.schedule(now)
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
	next.schedule(now)
	p := eventPlacement{spec: next.spec.RandomPosition}
	if p.spec != nil {
		p.x, p.y = rand.Float32(), rand.Float32()
		p.flip = p.spec.RandomFlipX && rand.IntN(2) == 1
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
	if l.event != nil && l == l.owner.top {
		l.owner.painter.ReleaseBackdrop(l.event)
	}
	l.event = nil
}
