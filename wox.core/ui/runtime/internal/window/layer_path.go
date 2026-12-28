package window

import "slices"

// LayerPathElement pairs matching normalized control points. Progress is
// interpolated linearly between two compatible outlines.
type LayerPathElement struct {
	Op       LayerPathOp
	From, To [6]float32
}

type LayerPathOp byte

const (
	LayerMove  LayerPathOp = 'M'
	LayerLine  LayerPathOp = 'L'
	LayerQuad  LayerPathOp = 'Q'
	LayerCubic LayerPathOp = 'C'
	LayerClose LayerPathOp = 'Z'
)

const maxScenePathElements = 8192

// PathCapacityReached lets a caller retry dense vector art with fewer
// items, while avoiding a second layout for unsupported drawing commands.
func (r *LayerRecorder) PathCapacityReached() bool {
	return r.pathElements > maxScenePathElements || r.pathElements > 0 && len(r.scene.items) >= maxSceneLayers
}

// FillPath keeps the outline in logical space even inside an animated group.
func (r *LayerRecorder) FillPath(list *DisplayList, rect Rect, color Color, path []LayerPathElement) {
	r.recordPath(list, rect, color, path, false)
}

// Morph records a filled path using the enclosing timeline's progress.
func (r *LayerRecorder) Morph(list *DisplayList, rect Rect, color Color, path []LayerPathElement) {
	r.recordPath(list, rect, color, path, true)
}

// Count each static outline once and each morph pose separately.
func (r *LayerRecorder) recordPath(list *DisplayList, rect Rect, color Color, path []LayerPathElement, morph bool) {
	// A short viewport can fully collapse a positioned child. Match
	// DrawImage's no-op so the other layers can keep their clocks.
	if rect.Width == 0 || rect.Height == 0 {
		return
	}
	r.flush(list)
	if r.failed || len(path) == 0 || len(path) > 128 || len(r.scene.items) >= maxSceneLayers || rect.Width <= 0 || rect.Height <= 0 || !finiteLayerValues(rect.X, rect.Y, rect.Width, rect.Height) {
		r.failed = true
		return
	}
	var a LayerAnimation
	if morph {
		if r.parent == 0 {
			r.failed = true
			return
		}
		a = r.scene.items[r.parent-1].animation
	}
	r.pathElements += len(path) * max(1, len(a.Frames))
	if r.pathElements > maxScenePathElements || path[0].Op != LayerMove {
		r.failed = true
		return
	}
	for _, e := range path {
		switch e.Op {
		case LayerMove, LayerLine, LayerQuad, LayerCubic, LayerClose:
		default:
			r.failed = true
			return
		}
		if !finiteLayerValues(e.From[:]...) || !finiteLayerValues(e.To[:]...) {
			r.failed = true
			return
		}
	}
	r.scene.items = append(r.scene.items, layerItem{parent: r.parent, rect: rect, color: color, path: slices.Clone(path), animation: a})
}
