package window

import (
	"math"
	"runtime"
)

// TrackDrawingDamage opts a complete textured surface into clip-aware
// comparisons. A regular animation still uses the stricter positional diff.
func (d *DisplayList) TrackDrawingDamage() {
	d.trackAnimation = true
	d.trackDrawing = true
}

// Clip commands replace the complete clip. A changed clip therefore
// affects every leaf up to the next clip, even if its own paint is identical.
type paintCursor struct {
	commands []displayCommand
	clip     *displayCommand
}

func (c *paintCursor) next() *displayCommand {
	for len(c.commands) > 0 {
		a := &c.commands[0]
		c.commands = c.commands[1:]
		switch a.kind {
		case displayCommandSetClipRect:
			c.clip = a
		case displayCommandClearClip:
			c.clip = nil
		case displayCommandFillRoundedRect:
			// A fill moved to an underlay leaves a no-op in the list.
			// ClearRect, in contrast, still cuts a real hole in the raster.
			if a.rect == (Rect{}) && a.color.A == 0 && !a.caret {
				continue
			}
			return a
		default:
			return a
		}
	}
	return nil
}

// Peek through clip changes without advancing the real cursor. The next
// iteration still checks the active clips before accepting a match.
func (c paintCursor) nextMatches(other *displayCommand) bool {
	next := c.next()
	return next != nil && next.samePaint(other)
}

// Only independent leaf commands may be inserted or removed. Retain group
// boundaries in lockstep so unmatched opacity, masks and filters fall back.
func (d *DisplayList) drawingDamage(old *DisplayList, scale float32, regions []Rect) []Rect {
	viewport := Rect{Width: d.compositorSize.Width, Height: d.compositorSize.Height}
	if viewport.Width <= 0 || viewport.Height <= 0 {
		return nil
	}
	a, b := paintCursor{commands: old.commands}, paintCursor{commands: d.commands}
	for x, y := a.next(), b.next(); x != nil || y != nil; {
		sameClip := a.clip == b.clip || a.clip != nil && b.clip != nil && a.clip.samePaint(b.clip)
		if sameClip && x != nil && y != nil && x.samePaint(y) {
			x, y = a.next(), b.next()
			continue
		}
		// A selection often introduces a background before unchanged text.
		// A one-command lookahead recovers correspondence in linear time.
		left, right := x, y
		if x != nil && y != nil {
			if a.nextMatches(y) {
				right = nil
			} else if b.nextMatches(x) {
				left = nil
			}
		}
		for _, cmd := range [...]*displayCommand{left, right} {
			if cmd == nil {
				continue
			}
			switch cmd.kind {
			case displayCommandFillRoundedRect, displayCommandStrokeRoundedRect, displayCommandFillConvexPolygon, displayCommandFillPolygon, displayCommandDrawImage, displayCommandDrawText, displayCommandClearRect:
			default:
				return nil
			}
			r := cmd.paintBounds()
			if !finiteLayerValues(r.X, r.Y, r.Width, r.Height) || r.Width < 0 || r.Height < 0 {
				return nil
			}
			pad := 2 / scale
			r = intersectRects(viewport, Rect{X: r.X - pad, Y: r.Y - pad, Width: r.Width + 2*pad, Height: r.Height + 2*pad})
			if r.Width <= 0 || r.Height <= 0 {
				continue
			}
			regions = appendDamage(regions, r, viewport)
			if len(regions) == 0 {
				return nil
			}
		}
		if left != nil {
			x = a.next()
		}
		if right != nil {
			y = b.next()
		}
	}
	return regions
}

// Merge overlapping footprints without joining disjoint rows or exceeding
// the retaining compositor's bounded list of repaint regions.
func appendDamage(regions []Rect, r, viewport Rect) []Rect {
	for j := 0; j < len(regions); {
		if !rectsOverlap(r, regions[j]) {
			j++
			continue
		}
		r = unionRects(r, regions[j])
		regions[j] = regions[len(regions)-1]
		regions = regions[:len(regions)-1]
		j = 0
	}
	if len(regions) == cap(regions) || r.Width*r.Height > viewport.Width*viewport.Height*.65 || math.IsNaN(float64(r.Width*r.Height)) {
		return nil
	}
	return append(regions, r)
}

// Retaining backends with a single native scissor need the union of
// changed rows. Keep just one bounded command snapshot after a good frame.
type drawingHistory struct {
	last  DisplayList
	scale float32
	font  string
}

func (h *drawingHistory) reset() { *h = drawingHistory{} }

// A complete Windows recording may contain a stationary backdrop outside
// the animated row. Only the positional diff can prove its command unchanged.
func (d *DisplayList) canRetainDrawing() bool {
	if d.spritePlanes() != 0 || len(d.layers) > 0 {
		return false
	}
	if runtime.GOOS == "windows" && !d.trackDrawing {
		return d.hasAnimationCommands() && d.caretPatch.Width == 0
	}
	return d.trackDrawing && d.canTrackAnimation()
}

// No references to clip stacks, caret caches or native resources escape
// the submission. Point arrays on paint commands are immutable.
func (h *drawingHistory) remember(d *DisplayList, scale float32, font string) {
	if !d.canRetainDrawing() {
		h.reset()
		return
	}
	commands := h.last.commands
	clear(commands)
	h.last = DisplayList{commands: append(commands[:0], d.commands...), trackDrawing: d.trackDrawing, trackAnimation: true, compositorSize: d.compositorSize, clearColor: d.clearColor}
	h.scale, h.font = scale, font
}

// A partial replay must reconstruct a backdrop's source before sampling it.
// Include the two physical pixels of antialiasing slack used by the diff.
func (d *DisplayList) overlapsMaterial(region Rect, scale float32) bool {
	pad := d.materialMargin + 2/scale
	for _, surface := range d.floatingMaterials {
		if rectsOverlap(region, Rect{X: surface.X - pad, Y: surface.Y - pad, Width: surface.Width + 2*pad, Height: surface.Height + 2*pad}) {
			return true
		}
	}
	return false
}

// Resize, font and plane transitions all require a complete redraw.
func (h *drawingHistory) diff(d *DisplayList, scale float32, font string) Rect {
	var parts [16]Rect
	return d.drawingBounds(h.changes(d, scale, font, parts[:0]), scale)
}

// Keep separate footprints until the backend chooses how many clips it can replay.
func (h *drawingHistory) changes(d *DisplayList, scale float32, font string, parts []Rect) []Rect {
	if !h.last.trackAnimation || !d.canRetainDrawing() || d.trackDrawing != h.last.trackDrawing ||
		d.compositorSize != h.last.compositorSize || scale != h.scale || font != h.font ||
		d.caretPatch.Width > 0 || scale <= 0 {
		return nil
	}
	region := d.NativeDamage()
	// Keep any partial update the host already expanded for a backdrop.
	if region != (Rect{}) && (runtime.GOOS != "windows" || d.trackDrawing || d.overlapsMaterial(region, scale)) {
		return nil
	}
	return d.animationDamage(&h.last, scale, parts)
}

// A single native clip must cover every changed footprint.
func (d *DisplayList) drawingBounds(parts []Rect, scale float32) Rect {
	region := d.NativeDamage()
	var damage Rect
	for _, r := range parts {
		damage = unionRects(damage, r)
	}
	if region != (Rect{}) {
		damage = intersectRects(damage, region)
		if damage.Width <= 0 || damage.Height <= 0 {
			return Rect{}
		}
	} else if d.overlapsMaterial(damage, scale) {
		// A full invalidation may just be animation following an edit.
		// The positional diff rejects changed materials and clip commands.
		return Rect{}
	}
	// Distant moving objects can cover almost the whole window once merged
	// into a single scissor. Apply the same area limit as appendDamage.
	if !d.trackDrawing && damage.Width*damage.Height > d.compositorSize.Width*d.compositorSize.Height*.65 {
		return Rect{}
	}
	return damage
}
