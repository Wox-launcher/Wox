package view

import (
	"slices"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

type widgetDragSource string

const (
	widgetLibrarySource widgetDragSource = "library"
	widgetPinnedSource  widgetDragSource = "pinned"
)

// WidgetStripCard keeps its identity and width as its neighbors slide past it.
type WidgetStripCard struct {
	ID                  string
	Width               float32
	Child, DividerAfter widget.Widget
	Place               func(source string, after bool)
}

type WidgetCardStripProps struct {
	Width, Height, Gap float32
	Cards              []WidgetStripCard
	Scope              *widget.DragScope
	Drag               widget.DragFeedback
	OnDrag             func(widget.DragFeedback)
	AcceptLibrary      bool
	LibraryIndicator   ui.Color
}

// A card takes the hovered slot. A gap inserts directly after its left neighbor.
func widgetDropIndex(from, slot int, gap bool) int {
	if gap && from > slot {
		return slot + 1
	}
	return slot
}

func (p WidgetCardStripProps) index(id string) int {
	return slices.IndexFunc(p.Cards, func(c WidgetStripCard) bool { return c.ID == id })
}

func (c WidgetStripCard) dropKey(gap bool) widget.Key {
	if gap {
		return widget.Key("widget-gap/" + c.ID)
	}
	return widget.Key("widget-drop/" + c.ID)
}

// WidgetCardStrip keeps drop targets in the saved layout while animating the actual
// cards. A stationary pointer therefore keeps the same destination throughout a slide.
func WidgetCardStrip(p WidgetCardStripProps) widget.Widget {
	from := p.index(p.Drag.SourceKey)
	to := from
	if from >= 0 {
		p.LibraryIndicator = ui.Color{}
		for i, card := range p.Cards {
			switch p.Drag.TargetKey {
			case card.dropKey(false):
				to = i
			case card.dropKey(true):
				to = widgetDropIndex(from, i, true)
			}
		}
	}
	stack := widget.Stack{Width: p.Width, Height: p.Height}
	var targets []widget.StackChild
	var x float32
	for i, card := range p.Cards {
		left := x
		switch {
		case from < i && i <= to:
			left -= p.Cards[from].Width + p.Gap
		case to <= i && i < from:
			left += p.Cards[from].Width + p.Gap
		}
		opacity, duration := float32(1), 160*time.Millisecond
		if i == from {
			// The floating preview owns this card until release. Remount its position
			// animation at the committed slot so it never flies back from the old one.
			opacity, duration = 0, 0
		}
		source := widget.DragRegion{Key: widget.Key(card.ID + "-drag"), SourceKey: card.ID, SourceType: string(widgetPinnedSource),
			Scope: p.Scope, CapturePreview: true, OnDragFeedback: p.OnDrag, Child: widget.Opacity{Value: opacity, Child: card.Child}}
		slide := widget.AnimatedFloat{Key: widget.Key("widget-slide/" + card.ID), Target: left, Duration: duration, Curve: widget.AnimationEaseInOutCubic,
			Builder: func(at float32) widget.Widget {
				return widget.Stack{Width: p.Width, Height: p.Height, Children: []widget.StackChild{{Left: at, Child: source}}}
			}}
		stack.Children = append(stack.Children, widget.StackChild{Child: slide})
		targets = append(targets, widget.StackChild{Left: x, Child: p.dropTarget(i, false, widget.Container{Width: card.Width, Height: p.Height})})
		x += card.Width
		if i+1 < len(p.Cards) {
			spacer := card.DividerAfter
			if spacer == nil || from >= 0 {
				spacer = widget.Container{Width: p.Gap, Height: p.Height}
			}
			targets = append(targets, widget.StackChild{Left: x, Child: p.dropTarget(i, true, spacer)})
			x += p.Gap
		}
	}
	stack.Children = append(stack.Children, targets...)
	return stack
}

// Drop-only regions leave ordinary clicks and divider presses with the live controls.
func (p WidgetCardStripProps) dropTarget(slot int, gap bool, child widget.Widget) widget.Widget {
	card := p.Cards[slot]
	return widget.DragRegion{Key: card.dropKey(gap), Scope: p.Scope, Horizontal: true, Child: child, Indicator: p.LibraryIndicator,
		Positions: func(kind string) []widget.DropPosition {
			if kind == string(widgetPinnedSource) {
				return []widget.DropPosition{widget.DropInside}
			}
			if kind != string(widgetLibrarySource) || !p.AcceptLibrary {
				return nil
			}
			if gap {
				return []widget.DropPosition{widget.DropAfter}
			}
			return []widget.DropPosition{widget.DropBefore, widget.DropAfter}
		},
		OnDrop: func(id string, pos widget.DropPosition) {
			after := pos == widget.DropAfter
			if pos == widget.DropInside {
				from := p.index(id)
				if from < 0 || widgetDropIndex(from, slot, gap) == from {
					return
				}
				after = gap || from < slot
			}
			card.Place(id, after)
		}}
}
