package widget

import (
	"testing"
	"time"

	ui "wox/ui/runtime"
)

// Exercise a horizontal tab strip and a vertical folder tree with a stationary drag.
func TestDragFeedbackScrollAndDwell(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		h := NewHost(nil)
		scope := &DragScope{}
		scroll := NewScrollController(0)
		scroll.setGeometry(100, 400)
		viewport := &node{bounds: ui.Rect{Width: 100, Height: 100}, dragRegion: &DragRegion{Scope: scope, ScrollController: scroll, Horizontal: horizontal, ScrollEdge: 20, ScrollStep: 12}}
		source := &node{dragRegion: &DragRegion{Scope: scope, SourceKey: "source"}}
		var hovered []string
		target := &node{parent: viewport, dragRegion: &DragRegion{Key: "folder", Scope: scope, OnHoverInside: func(key string) { hovered = append(hovered, key) }}}
		point := ui.Point{X: 50, Y: 98}
		if horizontal {
			point.X, point.Y = point.Y, point.X
		}
		h.regionDrag = regionDrag{active: true, scope: scope, pointer: point}
		now := time.Now()
		h.updateDragFeedback(source, target, target, DropInside, now, false)
		h.updateDragFeedback(source, target, target, DropInside, now.Add(time.Second), true)
		if scroll.Offset() != 12 || len(hovered) != 0 {
			t.Fatalf("axis %v while scrolling: offset=%v hover=%v", horizontal, scroll.Offset(), hovered)
		}
		h.regionDrag.pointer = ui.Point{X: 50, Y: 50}
		h.updateDragFeedback(source, target, target, DropInside, now.Add(1599*time.Millisecond), true)
		if len(hovered) != 0 {
			t.Fatal("hover fired before dwell")
		}
		h.updateDragFeedback(source, target, target, DropInside, now.Add(1600*time.Millisecond), true)
		h.updateDragFeedback(source, target, target, DropInside, now.Add(2*time.Second), true)
		if len(hovered) != 1 || hovered[0] != "source" {
			t.Fatalf("hover: %v", hovered)
		}
		h.updateDragFeedback(source, target, target, DropBefore, now.Add(3*time.Second), true)
		h.updateDragFeedback(source, target, target, DropInside, now.Add(4*time.Second), false)
		h.Key(ui.KeyEvent{Key: ui.KeyEscape, Down: true})
		if h.regionDrag.active || h.regionDrag.timer != nil {
			t.Fatal("escape left drag feedback active")
		}
		h.Dispose()
	}
}
