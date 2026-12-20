package widget

import woxui "wox/ui/runtime"

// prepareNodeTree assigns parent pointers and stamps Boundary window bounds in one origin-passing walk.
// The root's own parent is cleared first: a cached subtree that was nested last frame keeps its old
// parent pointer, and damage resolution calls globalRect before assignIdentities rebinds it, which
// would otherwise fold a stale ancestor's offset into every damage rect this frame.
func prepareNodeTree(current *node) {
	if current != nil {
		current.parent = nil
	}
	wireTree(current, woxui.Point{}, woxui.IdentityTransform(), false)
}

// wireTree walks once, wiring parents and stamping each Boundary from the accumulated origin.
func wireTree(current *node, origin woxui.Point, parentTransform woxui.AffineTransform, transformed bool) {
	if current == nil {
		return
	}
	if current.boundary != nil {
		current.boundary.globalBounds = offsetRect(current.bounds, origin)
	}
	bounds := offsetRect(current.bounds, origin)
	current.paintMatrix = current.drawingTransform(bounds).Then(parentTransform)
	current.paintTransformed = transformed || current.transform != nil
	childOrigin := woxui.Point{X: origin.X + current.bounds.X, Y: origin.Y + current.bounds.Y}
	for _, child := range current.children {
		child.parent = current
		wireTree(child, childOrigin, current.paintMatrix, current.paintTransformed)
	}
	// Paint-only effects must invalidate their old halo when a cached subtree
	// moves, changes, or disappears. Ordinary layout/input bounds stay unchanged.
	o := current.paintOutsets
	if current.paintTransformed && current.focus != nil {
		ring := current.focus.focusRingOutsets
		o.Top, o.Right = max(o.Top, ring.Top), max(o.Right, ring.Right)
		o.Bottom, o.Left = max(o.Bottom, ring.Bottom), max(o.Left, ring.Left)
	}
	current.paintBounds = woxui.Rect{X: bounds.X - o.Left, Y: bounds.Y - o.Top, Width: bounds.Width + o.Left + o.Right, Height: bounds.Height + o.Top + o.Bottom}
	if current.paintTransformed {
		current.paintBounds = current.paintMatrix.Bounds(current.paintBounds)
	}
	current.hasPaintOverflow = o != (Insets{}) || current.paintTransformed
	if !current.clip {
		for _, child := range current.children {
			if child.hasPaintOverflow {
				current.paintBounds = unionDamageRects(current.paintBounds, child.paintBounds)
				current.hasPaintOverflow = true
			}
		}
	}
	if current.boundary != nil {
		current.boundary.paintBounds = current.paintBounds
		current.boundary.paintTransformed = current.paintTransformed
	}
	cullBox := current.paintBounds
	if current.focus != nil && current.focus.focusRingColor.A != 0 {
		outsets := current.focus.focusRingOutsets
		ring := woxui.Rect{
			X: bounds.X - outsets.Left, Y: bounds.Y - outsets.Top,
			Width: bounds.Width + outsets.Left + outsets.Right, Height: bounds.Height + outsets.Top + outsets.Bottom,
		}
		if current.paintTransformed {
			ring = current.paintMatrix.Bounds(ring)
		}
		cullBox = unionCullRects(cullBox, ring)
	}
	if current.floating && current.materialMargin > 0 {
		m := current.materialMargin
		halo := woxui.Rect{X: bounds.X - m, Y: bounds.Y - m, Width: bounds.Width + 2*m, Height: bounds.Height + 2*m}
		if current.paintTransformed {
			halo = current.paintMatrix.Bounds(halo)
		}
		cullBox = unionCullRects(cullBox, halo)
	}
	hasSideEffect := current.snapshotScope || current.capturePaint != nil
	for _, child := range current.children {
		hasSideEffect = hasSideEffect || child.hasPaintSideEffect
		if !current.clip {
			cullBox = unionCullRects(cullBox, child.cullBounds)
		}
	}
	current.cullBounds = cullBox
	current.hasPaintSideEffect = hasSideEffect
	current.cullReady = true
}

// unionCullRects merges two window-space envelopes without discarding zero-area coordinates.
func unionCullRects(left, right woxui.Rect) woxui.Rect {
	x := min(left.X, right.X)
	y := min(left.Y, right.Y)
	rightEdge := max(left.X+left.Width, right.X+right.Width)
	bottomEdge := max(left.Y+left.Height, right.Y+right.Height)
	return woxui.Rect{X: x, Y: y, Width: rightEdge - x, Height: bottomEdge - y}
}

// globalPaintBounds keeps decorative outsets separate from layout and hit geometry.
func globalPaintBounds(current *node) woxui.Rect {
	if current != nil && current.hasPaintOverflow {
		return current.paintBounds
	}
	return globalRect(current)
}

// globalRect maps a local node box into window coordinates by walking ancestors.
func globalRect(current *node) woxui.Rect {
	if current == nil {
		return woxui.Rect{}
	}
	x, y := current.bounds.X, current.bounds.Y
	for parent := current.parent; parent != nil; parent = parent.parent {
		x += parent.bounds.X
		y += parent.bounds.Y
	}
	return woxui.Rect{X: x, Y: y, Width: current.bounds.Width, Height: current.bounds.Height}
}

// localPoint converts a window-space point into this node's local coordinates.
func (n *node) localPoint(point woxui.Point) woxui.Point {
	bounds := globalRect(n)
	return woxui.Point{X: point.X - bounds.X, Y: point.Y - bounds.Y}
}

func boundaryWindowBounds(cache *boundaryCache) woxui.Rect {
	if cache == nil {
		return woxui.Rect{}
	}
	if cache.paintBounds.Width > 0 && cache.paintBounds.Height > 0 {
		return cache.paintBounds
	}
	if cache.node != nil {
		return globalPaintBounds(cache.node)
	}
	return woxui.Rect{}
}

func containsPoint(bounds woxui.Rect, point woxui.Point) bool {
	return point.X >= bounds.X && point.Y >= bounds.Y && point.X < bounds.X+bounds.Width && point.Y < bounds.Y+bounds.Height
}

func offsetRect(bounds woxui.Rect, origin woxui.Point) woxui.Rect {
	return woxui.Rect{X: origin.X + bounds.X, Y: origin.Y + bounds.Y, Width: bounds.Width, Height: bounds.Height}
}

// offsetInAncestor sums local offsets from current up to, but not including, ancestor.
func offsetInAncestor(current, ancestor *node) (float32, float32) {
	var x, y float32
	for n := current; n != nil && n != ancestor; n = n.parent {
		x += n.bounds.X
		y += n.bounds.Y
	}
	return x, y
}
