package view

import (
	"slices"
	"strings"
	"time"

	widgetmodel "wox/common/widget"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

type widgetDragSource string

const (
	widgetLibrarySource widgetDragSource = "library"
	widgetPinnedSource  widgetDragSource = "pinned"
)

// WidgetGridCard supplies the content and preferred row height for a visible instance.
type WidgetGridCard struct {
	Height float32
	Build  func(width, height float32, columns int) widget.Widget
}

// WidgetCardGridProps shares drag geometry across the homepage and the layout editor.
// Cards absent from the homepage still count toward their saved row's capacity.
type WidgetCardGridProps struct {
	Width, Gap, RowGap float32
	Layout             widgetmodel.Layout
	Cards              map[string]WidgetGridCard
	Scope              *widget.DragScope
	Drag               widget.DragFeedback
	OnDrag             func(widget.DragFeedback)
	Place              func(source, target string, after bool)
	AcceptLibrary      bool
	RowBackground      func(width, height float32) widget.Widget
	Divider            func(index int, height float32) widget.Widget
}

// Resolve both hover and release from the original slots. Animating cards underneath
// the pointer must never change which card will exchange places or yield a gap.
func (p WidgetCardGridProps) placement(source string, key widget.Key, pos widget.DropPosition) (string, bool, bool) {
	prefix, target, _ := strings.Cut(string(key), "/")
	gap := prefix == "widget-gap"
	slot := p.Layout.Index(target)
	if slot < 0 || (!gap && prefix != "widget-drop") {
		return "", false, false
	}
	from := p.Layout.Index(source)
	after := gap || pos == widget.DropAfter
	if from >= 0 {
		start, end := p.Layout.RowBounds(slot)
		if from >= start && from < end {
			if from == slot || (gap && from == slot+1) {
				return "", false, false
			}
			after = gap || from < slot
		} else if gap && end-start == widgetmodel.CardsPerRow {
			return "", false, false
		}
	} else if !p.AcceptLibrary {
		return "", false, false
	}
	return target, after, true
}

// previewLayout applies the same model edit as release to a private copy.
func (p WidgetCardGridProps) previewLayout() widgetmodel.Layout {
	l := p.Layout
	if p.Drag.SourceKey == "" {
		return l
	}
	target, after, ok := p.placement(p.Drag.SourceKey, p.Drag.TargetKey, p.Drag.DropPosition)
	if ok {
		l.Instances = slices.Clone(l.Instances)
		if l.Index(p.Drag.SourceKey) >= 0 {
			l.Place(p.Drag.SourceKey, target, after)
		} else {
			l.Insert(widgetmodel.Instance{Id: p.Drag.SourceKey}, target, after)
		}
	}
	return l
}

type widgetGridSlot struct {
	id             string
	index, columns int
	bounds         ui.Rect
	gapAfter       bool
}

// measure omits unavailable cards and distributes their space within the same row.
func (p WidgetCardGridProps) measure(l widgetmodel.Layout) ([]widgetGridSlot, float32) {
	var slots []widgetGridSlot
	var bottom float32
	for start := 0; start < len(l.Instances); {
		_, end := l.RowBounds(start)
		row := l.Instances[start:end]
		var height float32
		count, columns := 0, 0
		for _, instance := range row {
			if card, ok := p.Cards[instance.Id]; ok {
				height = max(height, card.Height)
				count++
				columns += instance.Width
			}
		}
		if count > 0 && columns > 0 {
			top := bottom
			if len(slots) > 0 {
				top += p.RowGap
			}
			bottom = top + height
			unit := max(0, p.Width-float32(count-1)*p.Gap) / float32(columns)
			var x float32
			for i, instance := range row {
				if _, ok := p.Cards[instance.Id]; !ok {
					continue
				}
				w := float32(instance.Width) * unit
				count--
				slots = append(slots, widgetGridSlot{id: instance.Id, index: start + i, columns: instance.Width * widgetmodel.RowColumns / columns,
					bounds: ui.Rect{X: x, Y: top, Width: w, Height: height}, gapAfter: count > 0})
				x += w + p.Gap
			}
		}
		start = end
	}
	return slots, bottom
}

// Height reserves both the original hit targets and the projected arrangement during a drag.
func (p WidgetCardGridProps) Height() float32 {
	_, height := p.measure(p.Layout)
	if p.Drag.SourceKey != "" {
		_, preview := p.measure(p.previewLayout())
		height = max(height, preview)
	}
	return height
}

// WidgetCardGrid animates the complete rectangle so rows can trade cards of different sizes.
func WidgetCardGrid(p WidgetCardGridProps) widget.Widget {
	saved, height := p.measure(p.Layout)
	slots := saved
	if p.Drag.SourceKey != "" {
		preview, h := p.measure(p.previewLayout())
		slots, height = preview, max(height, h)
	}
	grid := widget.Stack{Width: p.Width, Height: height}
	for _, slot := range slots {
		b := slot.bounds
		if b.X == 0 && p.RowBackground != nil {
			grid.Children = append(grid.Children, widget.StackChild{Top: b.Y, Child: p.RowBackground(p.Width, b.Height)})
		}
	}
	for _, slot := range slots {
		card := p.Cards[slot.id]
		if card.Build == nil {
			// A library item occupies space before its new instance has content.
			continue
		}
		duration, opacity := 160*time.Millisecond, float32(1)
		if p.Drag.SourceKey == slot.id {
			duration, opacity = 0, 0
		}
		slide := widget.AnimatedRect{Key: widget.Key("widget-slide/" + slot.id), Target: slot.bounds, Duration: duration, Curve: widget.AnimationEaseInOutCubic,
			Builder: func(b ui.Rect) widget.Widget {
				// A shorter row or a smaller window can take effect before the
				// animation finishes. Give the card the same bounds the stack will lay out.
				b.Width, b.Height = min(b.Width, p.Width), min(b.Height, height)
				b.X, b.Y = min(b.X, p.Width-b.Width), min(b.Y, height-b.Height)
				child := card.Build(b.Width, b.Height, slot.columns)
				if p.Scope != nil {
					child = widget.DragRegion{Key: widget.Key(slot.id + "-drag"), SourceKey: slot.id, SourceType: string(widgetPinnedSource),
						Scope: p.Scope, CapturePreview: true, OnDragFeedback: p.OnDrag, Child: widget.Opacity{Value: opacity, Child: child}}
				}
				return widget.Stack{Width: p.Width, Height: height, Children: []widget.StackChild{{Left: b.X, Top: b.Y, Child: child}}}
			}}
		grid.Children = append(grid.Children, widget.StackChild{Child: slide})
	}
	if p.Scope != nil {
		for _, slot := range saved {
			b := slot.bounds
			grid.Children = append(grid.Children, widget.StackChild{Left: b.X, Top: b.Y, Child: p.dropTarget("widget-drop/"+slot.id, widget.Container{Width: b.Width, Height: b.Height})})
			if slot.gapAfter {
				var spacer widget.Widget = widget.Container{Width: p.Gap, Height: b.Height}
				if p.Divider != nil && p.Drag.SourceKey == "" {
					spacer = p.Divider(slot.index, b.Height)
				}
				grid.Children = append(grid.Children, widget.StackChild{Left: b.X + b.Width, Top: b.Y, Child: p.dropTarget("widget-gap/"+slot.id, spacer)})
			}
		}
	}
	return grid
}

// Invisible drop targets keep clicks and divider presses with the controls underneath.
func (p WidgetCardGridProps) dropTarget(key string, child widget.Widget) widget.Widget {
	return widget.DragRegion{Key: widget.Key(key), Scope: p.Scope, Horizontal: true, Child: child,
		Positions: func(kind string) []widget.DropPosition {
			if kind == string(widgetPinnedSource) || kind == string(widgetLibrarySource) && p.AcceptLibrary {
				return []widget.DropPosition{widget.DropBefore, widget.DropAfter}
			}
			return nil
		}, OnDrop: func(source string, pos widget.DropPosition) {
			if target, after, ok := p.placement(source, widget.Key(key), pos); ok {
				p.Place(source, target, after)
			}
		}}
}
