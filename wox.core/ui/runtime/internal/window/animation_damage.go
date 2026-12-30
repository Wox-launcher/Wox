package window

import (
	"math"
	"runtime"
	"slices"
)

// TrackAnimationDamage allows retaining renderers to refine broad invalidations
// when small animations share a surface with otherwise stationary content.
func (d *DisplayList) TrackAnimationDamage() {
	d.trackAnimation = true
}

func (d *DisplayList) canTrackAnimation() bool {
	return d.hasAnimationCommands() && len(d.floatingMaterials) == 0
}

func (d *DisplayList) hasAnimationCommands() bool {
	return d.trackAnimation && d.damage == (Rect{}) && len(d.commands) <= maxRetainedDisplayListCommands && !d.overlayBegun
}

// Unlike diagnostic comparisons, even subpixel changes matter. Display list
// images are immutable, so identity is sufficient and never scans pixel data.
func (a *displayCommand) samePaint(b *displayCommand) bool {
	return a.kind == b.kind && a.rect == b.rect && a.transformed == b.transformed && a.transform == b.transform &&
		a.image == b.image && a.imageSource == b.imageSource && a.rotation == b.rotation &&
		a.caret == b.caret && a.caretVisible == b.caretVisible && a.color == b.color && a.edge == b.edge &&
		a.radius == b.radius && a.stroke == b.stroke && a.opacity == b.opacity &&
		a.text == b.text && a.style == b.style && a.material == b.material && slices.Equal(a.points, b.points)
}

// paintBounds includes rotations about the image center before ancestor transforms.
func (c *displayCommand) paintBounds() Rect {
	r := c.rect
	switch c.kind {
	case displayCommandDrawImage:
		r = rotatedRectBounds(r, c.rotation)
	case displayCommandStrokeRoundedRect:
		r = Rect{X: r.X - c.stroke, Y: r.Y - c.stroke, Width: r.Width + 2*c.stroke, Height: r.Height + 2*c.stroke}
	}
	if c.transformed {
		r = c.transform.Bounds(r)
	}
	return r
}

// animationDamage compares complete submissions. A changed clip affects later
// commands, and a changed command count invalidates positional correspondence.
// In either case keep the caller's original damage.
func (d *DisplayList) animationDamage(previous *DisplayList, scale float32, regions []Rect) []Rect {
	// Underlays are submitted independently. Their raster holes and any
	// restored fills are already represented in the complete command streams.
	sameLayers := slices.Equal(d.layers, previous.layers)
	planes := d.spritePlanes()
	if d.trackDrawing && previous.trackDrawing && d.compositorSize == previous.compositorSize && scale > 0 &&
		d.canTrackAnimation() && previous.canTrackAnimation() && (sameLayers || planes&layerBackdrop != 0) &&
		planes == previous.spritePlanes() && d.clearColor == previous.clearColor {
		return d.drawingDamage(previous, scale, regions)
	}
	if !sameLayers || planes != previous.spritePlanes() || d.clearColor != previous.clearColor || len(d.commands) != len(previous.commands) || scale <= 0 {
		return nil
	}
	viewport := Rect{Width: d.compositorSize.Width, Height: d.compositorSize.Height}
	padding := 2 / scale
	for i := range d.commands {
		a, b := &previous.commands[i], &d.commands[i]
		if a.samePaint(b) {
			continue
		}
		if a.kind != b.kind {
			return nil
		}
		switch a.kind {
		case displayCommandDrawText:
			// Direct2D clips glyphs to the layout box. On a full invalidation
			// both boxes can join the moving ink without truncating either
			// one to a caller-supplied animation region.
			if runtime.GOOS != "windows" || d.NativeDamage() != (Rect{}) {
				return nil
			}
		case displayCommandFillRoundedRect, displayCommandStrokeRoundedRect, displayCommandFillConvexPolygon, displayCommandFillPolygon,
			displayCommandDrawImage, displayCommandBeginOpacity, displayCommandEndOpacity, displayCommandBeginEdgeFade, displayCommandEndEdgeFade:
		default:
			return nil
		}
		for _, cmd := range []*displayCommand{a, b} {
			r := cmd.paintBounds()
			sum := float64(r.X + r.Y + r.Width + r.Height)
			if math.IsInf(sum, 0) || math.IsNaN(sum) {
				return nil
			}
			r = intersectRects(viewport, Rect{X: r.X - padding, Y: r.Y - padding, Width: r.Width + 2*padding, Height: r.Height + 2*padding})
			if r.Width <= 0 || r.Height <= 0 {
				continue
			}
			regions = appendDamage(regions, r, viewport)
			if len(regions) == 0 {
				return nil
			}
		}
	}
	return regions
}
