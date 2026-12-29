package window

import (
	"math"
	"wox/ui/runtime/internal/graphics"
)

// displayClip keeps exact target geometry beside its cheap culling envelope.
// A nil polygon denotes an axis-aligned rectangle, including an empty clip.
type displayClip struct {
	radius float32 // Nonzero only for a complete, axis-aligned rounded rectangle.
	rect   Rect
	points []Point
}

// PushTransform composes a local drawing map inside its parent. Translations use
// logical units; display scale is applied separately. Pair each call with PopTransform.
// Existing clips stay in target coordinates. Zero collapses paint; identity is explicit.
func (d *DisplayList) PushTransform(transform AffineTransform) {
	d.transformStack = append(d.transformStack, transform.Then(d.paintTransform()))
}

// PopTransform restores the previous drawing map without changing the clip stack.
func (d *DisplayList) PopTransform() {
	if len(d.transformStack) > 0 {
		d.transformStack = d.transformStack[:len(d.transformStack)-1]
	}
}

func (d *DisplayList) paintTransform() AffineTransform {
	if len(d.transformStack) == 0 {
		return IdentityTransform()
	}
	return d.transformStack[len(d.transformStack)-1]
}

func (d *DisplayList) appendClip(clip displayClip) {
	d.appendCommand(displayCommand{kind: displayCommandSetClipRect, rect: clip.rect, points: clip.points})
}

// transformedClip preserves the rectangle fast path until rotation/skew requires a polygon.
func (d *DisplayList) transformedClip(rect Rect) displayClip {
	transform := d.paintTransform()
	if float64(transform.A)*float64(transform.D)-float64(transform.B)*float64(transform.C) == 0 {
		// A diagonal collapsed rectangle can have a nonempty envelope but no area.
		return displayClip{}
	}
	clip := displayClip{rect: rect}
	if transform != IdentityTransform() {
		clip.rect = transform.Bounds(rect)
		if transform.B != 0 || transform.C != 0 {
			clip.points = transform.RectPolygon(rect)
		}
	}
	return d.intersectClip(clip)
}

// PushClipRoundedRect clips all commands, including transformed images, to the
// same convex outline. Use PopClipRect to restore the previous clip.
func (d *DisplayList) PushClipRoundedRect(rect Rect, radius float32) {
	r := min(radius, rect.Width/2, rect.Height/2)
	if r <= 0 {
		d.PushClipRect(rect)
		return
	}
	transform := d.paintTransform()
	scale := max(1, math.Hypot(float64(transform.A), float64(transform.B)), math.Hypot(float64(transform.C), float64(transform.D))) * max(1, float64(d.RasterScale))
	// Limit radial error to half a physical pixel for ordinary window radii.
	steps := min(64, max(2, int(math.Ceil(math.Pi/4/math.Acos(1-min(1, 0.5/(float64(r)*scale)))))))
	points := make([]Point, 0, 4*(steps+1))
	for i, center := range [...]Point{{X: rect.X + rect.Width - r, Y: rect.Y + r}, {X: rect.X + rect.Width - r, Y: rect.Y + rect.Height - r}, {X: rect.X + r, Y: rect.Y + rect.Height - r}, {X: rect.X + r, Y: rect.Y + r}} {
		for j := 0; j <= steps; j++ {
			sin, cos := math.Sincos((float64(i-1) + float64(j)/float64(steps)) * math.Pi / 2)
			p := transform.Point(Point{X: center.X + r*float32(cos), Y: center.Y + r*float32(sin)})
			if len(points) == 0 || points[len(points)-1] != p {
				points = append(points, p)
			}
		}
	}
	if len(points) > 1 && points[0] == points[len(points)-1] {
		points = points[:len(points)-1]
	}
	clip := d.intersectClip(displayClip{rect: graphics.PolygonBounds(points), points: points})
	complete := len(d.clipStack) == 0
	if !complete {
		parent := d.clipStack[len(d.clipStack)-1]
		complete = len(parent.points) == 0 && displayListRectsEqual(intersectRects(parent.rect, rect), rect)
	}
	if transform == IdentityTransform() && complete {
		clip.radius = r
	}
	d.clipStack = append(d.clipStack, clip)
	d.appendClip(clip)
}

// intersectClip keeps the rectangular fast path for untransformed surfaces.
func (d *DisplayList) intersectClip(clip displayClip) displayClip {
	if len(d.clipStack) == 0 {
		return clip
	}
	parent := d.clipStack[len(d.clipStack)-1]
	if clip.points == nil && parent.points == nil {
		clip.rect = intersectRects(clip.rect, parent.rect)
		return clip
	}
	if !rectsOverlap(clip.rect, parent.rect) {
		return displayClip{}
	}
	// Only a rectangular outer clip can prove containment from bounds alone.
	// Reuse immutable vertices without changing the inner clip's metadata.
	if parent.points == nil && clipContains(parent.rect, clip.rect) {
		return clip
	}
	if clip.points == nil && clipContains(clip.rect, parent.rect) {
		clip.rect, clip.points = parent.rect, parent.points
		return clip
	}
	points, parentPoints := clip.points, parent.points
	if points == nil {
		points = IdentityTransform().RectPolygon(clip.rect)
	}
	if parentPoints == nil {
		parentPoints = IdentityTransform().RectPolygon(parent.rect)
	}
	clip.points = graphics.ClipConvexPolygon(points, parentPoints)
	clip.rect = graphics.PolygonBounds(clip.points)
	return clip
}

func clipContains(outer, inner Rect) bool {
	return outer.X <= inner.X && outer.Y <= inner.Y &&
		outer.X+outer.Width >= inner.X+inner.Width && outer.Y+outer.Height >= inner.Y+inner.Height
}

// displayTransformsEqual uses the same tolerance as other recorded geometry.
func displayTransformsEqual(a, b AffineTransform) bool {
	return displayListFloatsEqual(a.A, b.A) && displayListFloatsEqual(a.B, b.B) && displayListFloatsEqual(a.C, b.C) && displayListFloatsEqual(a.D, b.D) && displayListFloatsEqual(a.TX, b.TX) && displayListFloatsEqual(a.TY, b.TY)
}

// displayBackdropGroups marks just the groups whose pending content must be readable by a material.
func displayBackdropGroups(d *DisplayList) map[int]bool {
	var groups map[int]bool
	var stack []int
	for i, command := range d.commands {
		switch command.kind {
		case displayCommandBeginOpacity, displayCommandBeginEdgeFade:
			stack = append(stack, i)
		case displayCommandEndOpacity, displayCommandEndEdgeFade:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case displayCommandFloatingMaterial:
			if len(stack) > 0 && groups == nil {
				groups = make(map[int]bool)
			}
			for _, index := range stack {
				groups[index] = true
			}
		}
	}
	return groups
}
