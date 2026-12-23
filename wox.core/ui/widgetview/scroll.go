package widgetview

import (
	"math"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

type CardPagerProps struct {
	Pages, Index int
	Step         func(int)
	Child        widget.Widget
}

type CardPagerState struct {
	last           time.Time
	travel         float64 // signed distance accumulated toward the next turn
	wheelRemainder float64
	lastTurn       int
	smooth         bool
	consumed       bool
}

func widgetScrollPager(p WidgetCardProps, child widget.Widget) widget.Widget {
	if p.Pages.Count() <= 1 || p.OnScrollPage == nil {
		return child
	}
	return widget.Stateful{Key: widget.Key("widget-scroll-pages-" + p.Instance.Id), Widget: CardPagerProps{Pages: p.Pages.Count(), Index: p.Pages.Index, Step: p.OnScrollPage, Child: child},
		Type: (*CardPagerState)(nil), CreateState: func() widget.State { return &CardPagerState{} }}
}

func (*CardPagerState) InitState(widget.StateContext, any)            {}
func (*CardPagerState) DidUpdateWidget(widget.StateContext, any, any) {}
func (*CardPagerState) Dispose()                                      {}

func (s *CardPagerState) Build(_ widget.StateContext, raw any) widget.Widget {
	p := raw.(CardPagerProps)
	return widget.Gesture{OnScrollEvent: func(event ui.PointerEvent) bool { return s.Scroll(p, event, time.Now()) }, Child: p.Child}
}

// Latch each swipe in its paging direction. A new finger stroke or a brief
// pause rearms it. Discrete wheel notches can always advance independently.
func (s *CardPagerState) Scroll(p CardPagerProps, event ui.PointerEvent, now time.Time) bool {
	const pageDistance = 40 // logical scroll units per wheel notch
	const swipePause = 80 * time.Millisecond
	if math.Abs(float64(event.Scroll.X)) > math.Abs(float64(event.Scroll.Y)) {
		if event.ScrollPhase == ui.ScrollPhaseMomentum {
			return s.consumed
		}
		*s = CardPagerState{}
		return false
	}
	if ticks := event.WheelTicks; ticks != 0 {
		remainder := s.wheelRemainder
		*s = CardPagerState{}
		if ticks > 0 && p.Index == 0 || ticks < 0 && p.Index == p.Pages-1 {
			return false
		}
		if remainder*ticks < 0 {
			remainder = 0
		}
		total := ticks + remainder
		steps := int(math.Copysign(math.Floor(math.Abs(total)+1e-9), total))
		s.wheelRemainder = total - float64(steps)
		if steps != 0 {
			p.Step(-steps)
		}
		return true
	}
	s.wheelRemainder = 0
	if event.ScrollPhase == ui.ScrollPhaseMomentum {
		return s.consumed
	}
	d := event.Scroll.Y
	if event.ScrollPhase == ui.ScrollPhaseBegan || (d != 0 && now.Sub(s.last) >= swipePause) {
		*s = CardPagerState{}
	}
	if d == 0 {
		return s.consumed
	}
	s.last = now
	// Some native backends report only deltas. Once a fractional notch identifies
	// a smooth stream, a later whole-notch delta is still part of that swipe.
	if event.ScrollPhase != ui.ScrollPhaseUnspecified || math.Mod(math.Abs(float64(d)), pageDistance) != 0 {
		s.smooth = true
	}
	direction := 1
	if d > 0 {
		direction = -1
	}
	if s.smooth && direction == s.lastTurn {
		s.travel = 0
		return true
	}
	if p.Index+direction < 0 || p.Index+direction >= p.Pages {
		s.travel, s.consumed = 0, false
		return false
	}
	s.consumed = true
	if (s.travel > 0) != (d > 0) {
		s.travel = 0
	}
	s.travel += float64(d)
	if math.Abs(s.travel) >= pageDistance {
		s.travel, s.lastTurn = 0, direction
		p.Step(direction)
	}
	return true
}
