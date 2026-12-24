package component

import (
	"reflect"
	"time"

	ui "wox/ui/runtime"
	widget "wox/ui/widget"
)

// HoverTooltipDelay is the dwell shared by window-local hints and native launcher tooltips.
const HoverTooltipDelay = 300 * time.Millisecond

// TooltipProps adds a noninteractive, theme-aware hint without changing its trigger's geometry.
type TooltipProps struct {
	Key               widget.Key
	Message           string
	Delay             time.Duration
	OnlyWhenTruncated bool
	// ShowOnFocus makes a passive trigger keyboard accessible as well as hoverable.
	ShowOnFocus bool
	PreferAbove bool
	CenterX     bool
	Theme       ControlTheme
	Child       widget.Widget
	// DeferPressToParent keeps a noninteractive label inside its enclosing button's hit area.
	DeferPressToParent bool
}

// WoxTooltip uses the shared hover path, including when a child control owns pointer input.
func WoxTooltip(p TooltipProps) widget.Widget {
	if p.Message == "" {
		return p.Child
	}
	return widget.Stateful{Key: p.Key, Type: (*tooltipState)(nil), Widget: p, CreateState: func() widget.State { return &tooltipState{} }}
}

type tooltipState struct {
	hovered, focused bool
	timer            *time.Timer
	showAt           time.Time
	dirty            bool
	anchor           ui.Rect
	viewport         ui.Size
	token            uint64
}

func (*tooltipState) InitState(widget.StateContext, any) {}

func (s *tooltipState) cancelDwell() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}

func (s *tooltipState) Dispose() { s.cancelDwell() }

// DidUpdateWidget refreshes translations and theme colors while a hint stays open.
func (s *tooltipState) DidUpdateWidget(_ widget.StateContext, old, next any) {
	a, b := old.(TooltipProps), next.(TooltipProps)
	s.dirty = s.dirty || a.Message != b.Message || !reflect.DeepEqual(a.Theme, b.Theme)
}

// Build owns only hover/overlay state; the child keeps its focus, gestures, and semantics.
func (s *tooltipState) Build(ctx widget.StateContext, value any) widget.Widget {
	p := value.(TooltipProps)
	key := widget.Key(string(p.Key) + "/trigger")
	show := func(anchor ui.Rect) {
		s.anchor, s.viewport, s.dirty = anchor, ctx.HostFrameSize(), false
		s.token = ctx.SetPassiveHostOverlay(key, widget.AnchoredOverlay{Anchor: anchor, Gap: p.Theme.Scaled(4), Margin: p.Theme.Scaled(8),
			PreferAbove: p.PreferAbove, CenterX: p.CenterX,
			Child: widget.Constrained{MaxWidth: p.Theme.Scaled(400), Child: widget.Container{
				Floating: true, Color: p.Theme.Surface, BorderColor: p.Theme.Border, BorderWidth: 1, Radius: p.Theme.Scaled(8),
				Padding: widget.Insets{Left: p.Theme.Scaled(8), Right: p.Theme.Scaled(8), Top: p.Theme.Scaled(8), Bottom: p.Theme.Scaled(8)},
				Child: widget.Semantics{AutomationID: string(p.Key) + "/hint", Label: p.Message,
					Child: widget.TextBlock{Value: p.Message, ShrinkWrap: true, Style: ui.TextStyle{Size: p.Theme.Scaled(SettingsHelpFontSize)}, Color: p.Theme.Text}},
			}},
		})
	}
	ctx.PostFrame(func() {
		if (!s.hovered && !s.focused) || !ctx.Mounted() {
			return
		}
		owner := ctx.HostOverlayOwner()
		if s.timer != nil {
			if time.Now().Before(s.showAt) {
				return
			}
			s.cancelDwell()
			if owner != "" {
				return
			}
		} else if owner != key {
			return
		}
		if bounds, ok := ctx.HostBoundsForKey(key); ok && (owner == "" || bounds != s.anchor || ctx.HostFrameSize() != s.viewport || s.dirty) {
			show(bounds)
		}
	})
	delay := p.Delay
	if delay <= 0 {
		delay = HoverTooltipDelay
	}
	update := func() {
		if s.focused {
			s.cancelDwell()
			if anchor, ok := ctx.HostBoundsForKey(key); ok && (ctx.HostOverlayOwner() == "" || ctx.HostOverlayOwner() == key) {
				show(anchor)
			}
		} else if s.hovered {
			if s.timer != nil || ctx.HostOverlayOwner() == key {
				return
			}
			s.showAt = time.Now().Add(delay)
			// The timer only requests a frame. That frame uses the latest hover, bounds and message.
			s.timer = time.AfterFunc(delay, func() { _ = ui.Post(ctx.Invalidate) })
		} else {
			s.cancelDwell()
			ctx.ClearHostOverlay(key, s.token)
		}
	}
	onHoverAt := func(inside bool, _ ui.Rect) {
		if s.hovered != inside {
			s.hovered = inside
			update()
		}
	}
	if p.ShowOnFocus {
		p.Child = widget.Focusable{Key: key, FocusRingColor: p.Theme.Accent, FocusRingRadius: p.Theme.Scaled(8), OnFocusChange: func(focused bool) { s.focused = focused; update() }, Child: p.Child}
	}
	return widget.Gesture{
		ID: string(key), CoverHover: true, CoverHoverGroup: "tooltip", OnHoverAt: onHoverAt,
		DeferPressToParent: p.DeferPressToParent, HoverOnlyWhenTextTruncated: p.OnlyWhenTruncated, Child: p.Child,
	}
}
