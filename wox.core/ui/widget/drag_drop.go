package widget

import (
	"slices"
	"time"

	ui "wox/ui/runtime"
)

// DragScope confines payloads to one producer-owned document within a shared host.
type DragScope struct{ identity byte }

type DropPosition string

const (
	DropBefore DropPosition = "before"
	DropInside DropPosition = "inside"
	DropAfter  DropPosition = "after"
)

// DragRegion retains normal child clicks until the primary pointer crosses the drag threshold.
type DragRegion struct {
	Key                   Key
	Scope                 *DragScope
	SourceKey, SourceType string
	// ExcludeDragStartKey reserves presses in a keyed subtree for its own controls.
	ExcludeDragStartKey Key
	Horizontal          bool
	Positions           func(sourceType string) []DropPosition
	OnDrop              func(source string, position DropPosition)
	OnHoverInside       func(source string)
	// CapturePreview records the source once when the drag threshold is crossed.
	CapturePreview bool
	// OnDragFeedback receives window-local logical geometry and a zero value on release or cancellation.
	OnDragFeedback         func(DragFeedback)
	ScrollController       *ScrollController
	ScrollEdge, ScrollStep float32
	Indicator              ui.Color
	Child                  Widget
}

// DragFeedback carries paint only. PreviewBounds preserves the original grab point as the pointer moves.
type DragFeedback struct {
	SourceKey     string
	TargetKey     Key
	DropPosition  DropPosition
	Position      ui.Point
	PreviewBounds ui.Rect
	Preview       *ui.PaintSnapshot
}

type regionDrag struct {
	source               ui.AccessibilityNodeID
	sourceKey, targetKey Key
	scope                *DragScope
	start                ui.Point
	active               bool
	position             DropPosition
	pointer              ui.Point
	grab                 ui.Point
	preview              *ui.PaintSnapshot
	feedback             func(DragFeedback)
	hoverSince           time.Time
	hoverSent            bool
	timer                *time.Timer
	tickToken            *byte
	tickAt               time.Time
}

func (w DragRegion) layout(ctx context, available constraints) *node {
	region := &node{key: w.Key, kind: "drag-region", dragRegion: &w}
	child := PaintOverlay{Child: w.Child, Paint: func(list *ui.DisplayList, b ui.Rect) {
		if w.Indicator.A == 0 || ctx.elements == nil || region.id == 0 {
			return
		}
		d := ctx.elements.host.regionDrag
		if !d.active || d.targetKey != w.Key || d.scope != w.Scope {
			return
		}
		if d.position == DropInside {
			list.StrokeRoundedRect(b, 4, 2, w.Indicator)
			return
		}
		if w.Horizontal {
			if d.position == DropAfter {
				b.X += b.Width - 2
			}
			b.Width = 2
		} else {
			if d.position == DropAfter {
				b.Y += b.Height - 2
			}
			b.Height = 2
		}
		list.FillRect(b, w.Indicator)
	}}.layout(ctx, available)
	region.bounds = child.bounds
	region.children = []*node{child}
	return region
}

// dropHit resolves an allowed insertion position along the frontmost hit path for this drag.
func (h *Host) dropHit(source, hit *node, at ui.Point) (*node, DropPosition) {
	for n := hit; n != nil; n = n.parent {
		w := n.dragRegion
		if w == nil {
			continue
		}
		if w.Scope != source.dragRegion.Scope {
			return nil, ""
		}
		if w.Positions == nil {
			continue
		}
		if n == source {
			return nil, ""
		}
		positions := w.Positions(source.dragRegion.SourceType)
		if len(positions) == 0 {
			return nil, ""
		}
		local := n.localPoint(at)
		f := local.Y / max(n.bounds.Height, 1)
		if w.Horizontal {
			f = local.X / max(n.bounds.Width, 1)
		}
		before, inside, after := slices.Contains(positions, DropBefore), slices.Contains(positions, DropInside), slices.Contains(positions, DropAfter)
		if inside {
			if before && f < .25 {
				return n, DropBefore
			}
			if after && f > .75 {
				return n, DropAfter
			}
			return n, DropInside
		}
		if before && (!after || f < .5) {
			return n, DropBefore
		}
		return n, DropAfter
	}
	return nil, ""
}

// handleRegionDrag owns only an established drag; clicks and text selection keep their original routing.
func (h *Host) handleRegionDrag(e ui.PointerEvent) bool {
	d := &h.regionDrag
	if e.Kind == ui.PointerDown && e.Button == ui.PointerButtonPrimary {
		h.cancelRegionDrag()
		hit := h.root.hitTest(e.Position)
		for n := hit; n != nil; n = n.parent {
			if g := n.gesture; g != nil && (g.onSelectionStart != nil || g.onPanStart != nil) {
				break
			}
			if w := n.dragRegion; w != nil && w.SourceType != "" {
				if w.ExcludeDragStartKey != "" {
					for child := hit; child != n; child = child.parent {
						if child.key == w.ExcludeDragStartKey {
							return false
						}
					}
				}
				*d = regionDrag{source: n.id, sourceKey: w.Key, scope: w.Scope, start: e.Position, grab: n.localPoint(e.Position)}
				break
			}
		}
		return false
	}
	if d.source == 0 {
		return false
	}
	source := h.regionDragSource()
	if source == nil || (h.activeModalScope() != 0 && !h.isDescendantOf(source, h.activeModalScope())) {
		h.cancelRegionDrag()
		h.invalidate()
		return false
	}
	if e.Kind == ui.PointerLeave {
		// A captured drag can return to the window. Drop the hover target and its timer.
		if d.active {
			d.pointer = e.Position
			h.updateDragFeedback(source, nil, nil, "", time.Now(), false)
		}
		return false
	}
	if e.Kind != ui.PointerMove && !(e.Kind == ui.PointerUp && e.Button == ui.PointerButtonPrimary) {
		return false
	}
	if !d.active {
		if e.Kind == ui.PointerUp {
			h.cancelRegionDrag()
			return false
		}
		dx, dy := e.Position.X-d.start.X, e.Position.Y-d.start.Y
		if dx*dx+dy*dy < 9 {
			return false
		}
		h.endObservedPress()
		if pressed := h.nodes[h.pressed]; pressed != nil && pressed.gesture != nil && !pressed.gesture.observeDescendants && pressed.gesture.onPressChange != nil {
			pressed.gesture.onPressChange(false)
		}
		d.active = true
		d.feedback = source.dragRegion.OnDragFeedback
		if source.dragRegion.CapturePreview && d.feedback != nil {
			d.preview = h.captureDragPreview(source)
		}
		h.pressed = 0
	}
	hit := h.root.hitTestDrop(e.Position)
	target, pos := h.dropHit(source, hit, e.Position)
	if e.Kind == ui.PointerUp {
		h.cancelRegionDrag()
		h.invalidate()
		if target != nil && target.dragRegion.OnDrop != nil {
			target.dragRegion.OnDrop(source.dragRegion.SourceKey, pos)
		}
	} else {
		d.pointer = e.Position
		h.updateDragFeedback(source, hit, target, pos, time.Now(), false)
	}
	return true
}

// Record the mounted subtree outside its row's clip without mounting a second set of controls.
func (h *Host) captureDragPreview(source *node) *ui.PaintSnapshot {
	list := &ui.DisplayList{RasterScale: h.lastFrameScale}
	list.BeginSnapshotScope(ui.Point{})
	capture := list.BeginSnapshot(ui.Rect{Width: source.bounds.Width, Height: source.bounds.Height})
	source.drawAt(list, ui.Point{X: -source.bounds.X, Y: -source.bounds.Y}, h.focused, 0, false, false, false, nil)
	preview := list.EndSnapshot(capture)
	list.EndSnapshotScope()
	return preview
}

func (h *Host) cancelRegionDrag() {
	if timer := h.regionDrag.timer; timer != nil {
		timer.Stop()
	}
	d := h.regionDrag
	h.regionDrag = regionDrag{}
	if d.feedback != nil {
		d.feedback(DragFeedback{})
	}
}

// updateDragFeedback rechecks the live hit path while the pointer is stationary:
// scrolling or expanding a target can replace the row under it.
func (h *Host) updateDragFeedback(source, hit, target *node, pos DropPosition, now time.Time, tick bool) {
	d := &h.regionDrag
	var key Key
	if target != nil {
		key = target.dragRegion.Key
	}
	changed := key != d.targetKey || d.position != pos
	if changed {
		d.targetKey, d.position = key, pos
		d.hoverSince, d.hoverSent = now, false
		h.invalidate()
	}
	if d.feedback != nil && (!tick || changed) {
		b := d.preview.Bounds()
		b.X, b.Y = d.pointer.X-d.grab.X, d.pointer.Y-d.grab.Y
		d.feedback(DragFeedback{SourceKey: source.dragRegion.SourceKey, TargetKey: key, DropPosition: pos, Position: d.pointer, PreviewBounds: b, Preview: d.preview})
	}
	hover := target != nil && pos == DropInside && target.dragRegion.OnHoverInside != nil && !d.hoverSent
	scroll := false
	for n := hit; n != nil; n = n.parent {
		w := n.dragRegion
		if w == nil {
			continue
		}
		if w.Scope != d.scope {
			break
		}
		if w.ScrollController == nil {
			continue
		}
		p := n.localPoint(d.pointer)
		offset, size := p.Y, n.bounds.Height
		if w.Horizontal {
			offset, size = p.X, n.bounds.Width
		}
		edge := min(w.ScrollEdge, size/2)
		var step float32
		if offset < edge {
			step = -w.ScrollStep
		} else if offset > size-edge {
			step = w.ScrollStep
		}
		if step < 0 && w.ScrollController.Offset() > 0 || step > 0 && w.ScrollController.Offset() < w.ScrollController.MaxOffset() {
			scroll = true
			if tick {
				w.ScrollController.ScrollBy(step)
			}
			break
		}
	}
	// During edge scrolling the row under the cursor is moving, so start its
	// dwell interval only once the viewport settles.
	if scroll {
		d.hoverSince = now
	}
	if hover && !scroll && now.Sub(d.hoverSince) >= 600*time.Millisecond {
		d.hoverSent = true
		target.dragRegion.OnHoverInside(source.dragRegion.SourceKey)
		hover = false
	}
	if !hover && !scroll {
		if d.timer != nil {
			d.timer.Stop()
			d.timer = nil
			d.tickToken = nil
		}
		return
	}
	delay := 40 * time.Millisecond
	if !scroll {
		delay = 600*time.Millisecond - now.Sub(d.hoverSince)
	}
	deadline := now.Add(delay)
	if d.timer != nil {
		if !deadline.Before(d.tickAt) {
			return
		}
		d.timer.Stop()
	}
	d.tickAt = deadline
	token := new(byte)
	// Only the UI thread touches Host state. A callback already posted when the
	// drag was cancelled must not advance a subsequent drag with the same key.
	timer := time.AfterFunc(delay, func() {
		_ = ui.Post(func() {
			if h.regionDrag.tickToken != token {
				return
			}
			h.regionDrag.timer = nil
			h.tickRegionDrag(time.Now())
		})
	})
	d.tickToken = token
	d.timer = timer
}

// tickRegionDrag reacquires both nodes after retained trees are rebuilt.
func (h *Host) tickRegionDrag(now time.Time) {
	d := &h.regionDrag
	if !d.active || h.root == nil {
		return
	}
	source := h.regionDragSource()
	if source == nil || (h.activeModalScope() != 0 && !h.isDescendantOf(source, h.activeModalScope())) {
		h.cancelRegionDrag()
		h.invalidate()
		return
	}
	hit := h.root.hitTestDrop(d.pointer)
	target, pos := h.dropHit(source, hit, d.pointer)
	h.updateDragFeedback(source, hit, target, pos, now, true)
}

func (h *Host) regionDragSource() *node {
	d := &h.regionDrag
	source := h.nodes[d.source]
	// Transient host overlays can reparent the entire tree. Retain the mounted
	// producer identity across that relayout, but cancel if the source was replaced.
	if source == nil || source.dragRegion == nil || source.dragRegion.Key != d.sourceKey || source.dragRegion.Scope != d.scope {
		source = nil
		for _, n := range h.nodes {
			if w := n.dragRegion; w != nil && w.Scope == d.scope && w.Key == d.sourceKey {
				source, d.source = n, n.id
				break
			}
		}
	}
	return source
}
