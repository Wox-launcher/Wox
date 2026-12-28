package window

import (
	"math"
	"time"
)

// DrawLayerUnderlay moves the immediately preceding solid surface and its
// decoration together. Text, popups and short events keep their original
// order in the raster plane above them. Build only after checking the prefix.
func (d *DisplayList) DrawLayerUnderlay(bounds Rect, radius, opacity float32, start time.Time, build func() *LayerScene) bool {
	if !d.layerCompositor || len(d.layers) >= maxLayerScenes || len(d.layers) > 0 && d.layers[0].front || d.clearColor.A != 0 || d.overlayBegun || d.snapshotDepth != 0 ||
		d.backSprites != nil || d.frontSprites != nil || d.damage != (Rect{}) || d.paintTransform() != IdentityTransform() ||
		len(d.clipStack) == 0 || start.IsZero() {
		return false
	}
	clip := d.clipStack[len(d.clipStack)-1]
	if !finiteLayerValues(bounds.X, bounds.Y, bounds.Width, bounds.Height, radius, opacity) ||
		opacity <= 0 || opacity > 1 || radius < 0 || bounds.Width <= 0 || bounds.Height <= 0 ||
		!displayListRectsEqual(clip.rect, bounds) || clip.radius != radius || (len(clip.points) != 0 && radius == 0) {
		return false
	}
	i := len(d.commands) - 1
	for i >= 0 && (d.commands[i].kind == displayCommandSetClipRect || d.commands[i].kind == displayCommandClearClip) {
		i--
	}
	if i < 0 {
		return false
	}
	c := &d.commands[i]
	base := c.rect
	if c.kind != displayCommandFillRoundedRect || c.caret || c.transformed || !finiteLayerValues(base.X, base.Y, base.Width, base.Height, c.radius) ||
		!displayListRectsEqual(intersectRects(bounds, base), bounds) || !displayListRectsEqual(intersectRects(base, Rect{Width: d.compositorSize.Width, Height: d.compositorSize.Height}), base) {
		return false
	}

	clearBehind, ok := d.canMoveFill(i)
	if !ok {
		return false
	}
	scene := build()
	if scene == nil || len(scene.items) == 0 {
		return false
	}
	if tile := scene.items[0]; tile.tile && (math.Ceil(float64(bounds.Width/tile.rect.Width))*math.Ceil(float64(bounds.Height/tile.rect.Height)) > maxSceneRepeats ||
		math.Round(float64(bounds.X*d.RasterScale)) != float64(bounds.X*d.RasterScale) || math.Round(float64(bounds.Y*d.RasterScale)) != float64(bounds.Y*d.RasterScale)) {
		return false
	}
	if len(scene.items) == 1 && (scene.items[0].image != nil || scene.items[0].texture != nil) {
		d.TrackDrawingDamage()
	}
	d.layers = append(d.layers, layerPresentation{
		scene: scene, start: start, rect: bounds, radius: radius, scale: 1, opacity: opacity,
		base: base, baseRadius: c.radius, fill: c.color,
	})
	if clearBehind {
		*c = displayCommand{kind: displayCommandClearRect, rect: base}
	} else {
		*c = displayCommand{kind: displayCommandFillRoundedRect}
	}
	return true
}

// An opaque rectangular surface can cover a scrolling list. Clear the
// same pixels in the raster plane so scrolled rows cannot show through.
// Fractional edges and translucent fills need the original blend.
func (d *DisplayList) canMoveFill(i int) (clearBehind, ok bool) {
	c := &d.commands[i]
	base := c.rect
	depth := 0
	var activeClip *displayCommand
	for j := range d.commands[:i] {
		prev := &d.commands[j]
		switch prev.kind {
		case displayCommandSetClipRect:
			activeClip = prev
		case displayCommandClearClip:
			activeClip = nil
		case displayCommandBeginOpacity, displayCommandBeginEdgeFade:
			depth++
		case displayCommandEndOpacity, displayCommandEndEdgeFade:
			depth--
		case displayCommandFloatingMaterial, displayCommandBeginEmbeddedSurfaceOverlay:
			return false, false
		default:
			if rectsOverlap(prev.paintBounds(), base) {
				clearBehind = true
			}
		}
	}
	if depth != 0 || activeClip != nil && (len(activeClip.points) != 0 || !displayListRectsEqual(intersectRects(activeClip.rect, base), base)) {
		return false, false
	}
	if clearBehind {
		if c.color.A != 255 || c.radius != 0 || d.RasterScale <= 0 {
			return false, false
		}
		for _, v := range [...]float32{base.X, base.Y, base.X + base.Width, base.Y + base.Height} {
			px := float64(v) * float64(d.RasterScale)
			if math.Round(px) != px {
				return false, false
			}
		}
	}
	return clearBehind, true
}
