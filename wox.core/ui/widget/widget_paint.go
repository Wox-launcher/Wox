package widget

import woxui "wox/ui/runtime"

func (n *node) draw(displayList *woxui.DisplayList, focused, focusRingTarget woxui.AccessibilityNodeID, caretVisible, focusWithin, focusableWithin bool, work *frameWorkCounters) {
	n.drawAtClipped(displayList, woxui.Point{}, woxui.Rect{}, false, false, focused, focusRingTarget, caretVisible, focusWithin, focusableWithin, work)
}

func (n *node) drawCulled(displayList *woxui.DisplayList, focused, focusRingTarget woxui.AccessibilityNodeID, caretVisible, focusWithin, focusableWithin bool, work *frameWorkCounters) {
	n.drawAtClipped(displayList, woxui.Point{}, woxui.Rect{}, false, true, focused, focusRingTarget, caretVisible, focusWithin, focusableWithin, work)
}

// drawAt paints this node in window space by adding origin to its local bounds.
func (n *node) drawAt(displayList *woxui.DisplayList, origin woxui.Point, focused, focusRingTarget woxui.AccessibilityNodeID, caretVisible, focusWithin, focusableWithin bool, work *frameWorkCounters) {
	n.drawAtClipped(displayList, origin, woxui.Rect{}, false, false, focused, focusRingTarget, caretVisible, focusWithin, focusableWithin, work)
}

func (n *node) drawAtClipped(displayList *woxui.DisplayList, origin woxui.Point, clip woxui.Rect, hasClip, cull bool, focused, focusRingTarget woxui.AccessibilityNodeID, caretVisible, focusWithin, focusableWithin bool, work *frameWorkCounters) {
	if cull && hasClip && n.cullReady && !n.hasPaintSideEffect && !n.paintTransformed && rectDisjoint(n.cullBounds, clip) {
		return
	}
	if work != nil {
		work.paintVisits++
	}
	bounds := offsetRect(n.bounds, origin)
	if scope := n.paintScope; scope != nil {
		if scope.Filter != nil {
			old := displayList.SetPaintFilter(scope.Filter)
			defer displayList.SetPaintFilter(old)
		}
		if scope.Role != "" {
			old := displayList.SetPaintRole(scope.Role)
			defer displayList.SetPaintRole(old)
		}
	}
	if n.snapshotScope {
		if n.snapshotPaint != nil {
			n.snapshotPaint()
		}
		displayList.BeginSnapshotScope(woxui.Point{X: bounds.X, Y: bounds.Y})
		defer displayList.EndSnapshotScope()
	}
	if n.capturePaint != nil {
		// Replay may use a different outer clip. Only cull against clips inside the capture.
		hasClip = false
		capture := displayList.BeginSnapshot(n.opacityPaintBounds(origin))
		defer func() { n.capturePaint(displayList.EndSnapshot(capture)) }()
	}
	if n.transform != nil {
		displayList.PushTransform(n.drawingTransform(bounds))
		defer displayList.PopTransform()
	}
	if n.opacity != nil && *n.opacity < 1 {
		if *n.opacity <= 0 {
			return
		}
		bounds := n.opacityPaintBounds(origin)
		if bounds.Width <= 0 || bounds.Height <= 0 {
			return
		}
		displayList.BeginOpacity(bounds, *n.opacity)
		defer displayList.EndOpacity(bounds, *n.opacity)
	}
	if n.fadeRight > 0 {
		mask := bounds
		mask.Width -= n.fadeRightInset
		if mask.Width <= 0 || mask.Height <= 0 {
			return
		}
		displayList.PushClipRect(mask)
		displayList.BeginHorizontalEdgeFade(mask, 0, n.fadeRight)
		defer func() {
			displayList.EndHorizontalEdgeFade(mask, 0, n.fadeRight)
			displayList.PopClipRect()
		}()
	}
	if n.focus != nil {
		focusWithin = n.id == focused
		focusableWithin = true
	} else {
		focusWithin = focusWithin || n.id == focused
	}
	childOrigin := woxui.Point{X: bounds.X, Y: bounds.Y}
	if n.paint != nil {
		n.paint(displayList, bounds)
	}
	if n.caretPaint != nil {
		caretFocused := n.caret
		if focusableWithin {
			// Reconciliation runs after retained widgets build, so the Host focus is the
			// authoritative caret state for this frame rather than the captured FocusNode value.
			caretFocused = focusWithin
		}
		n.caretPaint(displayList, bounds, caretFocused, caretVisible)
	}
	fading := n.fadeTop > 0 || n.fadeBottom > 0
	if fading {
		displayList.BeginEdgeFade(bounds, n.fadeTop, n.fadeBottom)
	}
	if n.clip {
		displayList.PushClipRect(bounds)
	}
	childClip, childHasClip := clip, hasClip
	if n.transform != nil {
		childHasClip = false
	} else if n.clip {
		if childHasClip {
			childClip = intersectClipRects(childClip, bounds)
		} else {
			childClip, childHasClip = bounds, true
		}
	}
	for _, child := range n.children {
		child.drawAtClipped(displayList, childOrigin, childClip, childHasClip, cull, focused, focusRingTarget, caretVisible, focusWithin, focusableWithin, work)
	}
	if n.id == focusRingTarget && n.focus != nil && n.focus.focusRingColor.A != 0 {
		outsets := n.focus.focusRingOutsets
		ring := woxui.Rect{
			X: bounds.X - outsets.Left, Y: bounds.Y - outsets.Top,
			Width: bounds.Width + outsets.Left + outsets.Right, Height: bounds.Height + outsets.Top + outsets.Bottom,
		}
		displayList.StrokeRoundedRect(ring, n.focus.focusRingRadius, 2, n.focus.focusRingColor)
	}
	if fading {
		displayList.EndEdgeFade(bounds, n.fadeTop, n.fadeBottom)
	}
	if n.clip {
		displayList.PopClipRect()
	}
}

func rectDisjoint(a, b woxui.Rect) bool {
	return a.X+a.Width < b.X || b.X+b.Width < a.X || a.Y+a.Height < b.Y || b.Y+b.Height < a.Y
}

func intersectClipRects(left, right woxui.Rect) woxui.Rect {
	x := max(left.X, right.X)
	y := max(left.Y, right.Y)
	rightEdge := min(left.X+left.Width, right.X+right.Width)
	bottomEdge := min(left.Y+left.Height, right.Y+right.Height)
	return woxui.Rect{X: x, Y: y, Width: max(float32(0), rightEdge-x), Height: max(float32(0), bottomEdge-y)}
}
