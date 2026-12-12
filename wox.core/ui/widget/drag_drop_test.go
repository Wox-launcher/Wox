package widget

import (
	"testing"
	"time"

	ui "wox/ui/runtime"
)

// Raw hover handlers inside a draggable card can decline a press. An editor
// that captures the same press must still receive the complete pointer stream.
func TestRegionDragWithRawChild(t *testing.T) {
	var capture bool
	var moves, releases, taps int
	var feedback DragFeedback
	h := NewHost(func(ui.FrameInfo) Widget {
		return DragRegion{Key: "card", SourceKey: "card", SourceType: "card", CapturePreview: true,
			OnDragFeedback: func(f DragFeedback) { feedback = f },
			Child: Gesture{OnTap: func() { taps++ }, OnPointer: func(e ui.PointerEvent) bool {
				switch e.Kind {
				case ui.PointerMove:
					moves++
				case ui.PointerUp:
					releases++
				}
				return capture
			}, Child: Container{Width: 120, Height: 50, Color: ui.Color{A: 255}}}}
	})
	h.AttachServices(&fakeHostServices{})
	defer h.Dispose()
	renderTestFrame(h)
	send := func(kind ui.PointerEventKind, x float32) {
		h.Pointer(ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: ui.Point{X: x, Y: 10}})
	}
	send(ui.PointerDown, 5)
	send(ui.PointerMove, 6)
	send(ui.PointerUp, 6)
	if taps != 1 || feedback.Preview != nil {
		t.Fatal("sub-threshold movement must preserve the click")
	}
	send(ui.PointerDown, 5)
	send(ui.PointerMove, 20)
	if feedback.Preview == nil || feedback.PreviewBounds.X != 15 {
		t.Fatalf("hover-only handler blocked lift: %+v", feedback)
	}
	send(ui.PointerLeave, 121)
	send(ui.PointerMove, 18)
	if feedback.Preview == nil || feedback.PreviewBounds.X != 13 {
		t.Fatal("returning to the window lost the captured drag")
	}
	send(ui.PointerUp, 20)
	if taps != 1 || feedback != (DragFeedback{}) {
		t.Fatal("drag release must clear the preview and suppress the click")
	}
	capture = true
	moves, releases = 0, 0
	send(ui.PointerDown, 5)
	send(ui.PointerMove, 150)
	send(ui.PointerUp, 150)
	if moves != 1 || releases != 1 || h.regionDrag.active || taps != 1 {
		t.Fatalf("raw capture lost the pointer: moves=%d releases=%d taps=%d", moves, releases, taps)
	}
}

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
