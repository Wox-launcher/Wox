package woxview

import (
	"image"
	"image/color"
	"slices"

	"golang.org/x/image/vector"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// Co-located layers retain their individual coverage bounds but share one
// progress sample, premultiplied image and texture upload.
type morphLayer struct {
	shape  *MorphPathProps
	crop   image.Rectangle
	deform *PathDeformProps
	inks   []image.Uniform
}

// Timelines decoded from separate nodes own distinct progress pointers.
func sameMorphClock(a, b *Timeline) bool {
	if a == b {
		return true
	}
	if b == nil || b.MotionPath != nil || a.Duration != b.Duration || a.Elapsed != b.Elapsed || a.Loop != b.Loop || a.Paused != b.Paused || a.PlaybackID != b.PlaybackID {
		return false
	}
	return slices.EqualFunc(a.Keyframes, b.Keyframes, func(x, y TimelineKeyframe) bool {
		if x.Progress != nil && y.Progress != nil && *x.Progress == *y.Progress {
			y.Progress = x.Progress
		}
		return x == y
	})
}

// Only batch untouched, progress-only siblings. A transform or a separately
// targeted clock must still receive its own layout and animation callback.
func (b *builder) morphStack(children []*Node) (widget.Widget, int) {
	if len(children) < 2 || shapeProgress(children[1]) == nil {
		return nil, 1
	}
	first, track, initial := animatedPath(children[0])
	if first == nil || !track.timelineProgress || first.Timeline.MotionPath != nil {
		return nil, 1
	}
	for _, k := range first.Timeline.Keyframes {
		if k != (TimelineKeyframe{At: k.At, Curve: k.Curve, Progress: k.Progress}) {
			return nil, 1
		}
	}
	theme := b.theme()
	w, h := first.Style.Width.resolve(theme), first.Style.Height.resolve(theme)
	if w <= 0 || h <= 0 {
		return nil, 1
	}
	grid := pathGrid(w, h)
	var bounds image.Rectangle
	var area int
	var layers []morphLayer
	var hasDeform bool
	for _, child := range children {
		p, _, progress := animatedPath(child)
		if p == nil || child.Key != "" || *progress != *initial ||
			p.Style != (Style{Width: first.Style.Width, Height: first.Style.Height, Color: p.Style.Color}) ||
			!sameMorphClock(first.Timeline, p.Timeline) {
			break
		}
		var layer morphLayer
		switch shape := child.Props.(type) {
		case *MorphPathProps:
			layer.shape = shape
			layer.crop = shape.rasterBounds(grid)
			paint := p.Style.Color.resolve(theme, theme.Text)
			layer.inks = []image.Uniform{{C: color.NRGBA{R: paint.R, G: paint.G, B: paint.B, A: paint.A}}}
		case *PathDeformProps:
			// The spine's normals can move ink beyond the knot bounds.
			// Use the full grid and let draw clip individual fills inside it.
			layer.deform = shape
			hasDeform = true
			layer.crop = image.Rectangle{Max: grid}
			layer.inks = shape.resolveInks(theme, nil)
		}
		crop := layer.crop
		area += crop.Dx() * crop.Dy()
		if area > maxImageCacheBytes/4 {
			break
		}
		bounds = bounds.Union(crop)
		layers = append(layers, layer)
	}
	// Keep sparse outlines separate when their shared backing costs more.
	if len(layers) < 2 || bounds.Empty() || area < bounds.Dx()*bounds.Dy() {
		return nil, len(layers)
	}
	// The first node identifies a fixed run. Replace the existing reservation
	// when a new layout resolves different colors or sampling dimensions.
	key := imageCacheKey{stack: children[0], morph: &track.segments[0]}
	layout := &pathStackLayout{size: ui.Size{Width: w, Height: h}, theme: theme}
	local := *b
	painter := local.morphPainter(w, h, grid, bounds, *initial, func(progress float32) *ui.Image {
		// Routed clips cannot run on a linear compositor clock. Reuse the
		// last immutable pose only when every synchronized layer still fits.
		if e := local.view.images.entries[key]; hasDeform && e != nil && e.stack == layout && e.progress != progress && sameStackPose(layers, e.progress, progress, w, h, grid) {
			progress = e.progress
		}
		return local.cachedPath(key, bounds, progress, layout, func(raster *vector.Rasterizer, pixels *image.RGBA) {
			for i := range layers {
				layer := &layers[i]
				if layer.deform != nil {
					layer.deform.draw(raster, pixels, w, h, progress, layer.inks)
					continue
				}
				if layer.crop.Empty() {
					continue
				}
				traceOutline(raster, layer.crop, float64(grid.X), float64(grid.Y), layer.shape.Keyframes[0].Path, layer.shape, progress)
				raster.Draw(pixels, layer.crop.Sub(bounds.Min), &layer.inks[0], image.Point{})
			}
		})
	})
	return local.animateDecoration(children[0], first.Timeline, first.Style, painter), len(layers)
}

// Bezier points lie in the convex hull of their controls. Bound each
// control displacement in the same sampling grid as the bent layers.
func sameStackPose(layers []morphLayer, from, to, w, h float32, grid image.Point) bool {
	if to == 0 || to == 1 {
		return false
	}
	for _, l := range layers {
		if l.deform != nil {
			if !l.deform.samePose(from, to, w, h, grid) {
				return false
			}
			continue
		}
		a, t := l.shape.segmentAt(float64(from))
		b, u := l.shape.segmentAt(float64(to))
		for i, c := range l.shape.Keyframes[0].Path {
			for j := 0; j < len(c.Values); j += 2 {
				dx := (a.coordinate(i, j, t) - b.coordinate(i, j, u)) * float64(grid.X)
				dy := (a.coordinate(i, j+1, t) - b.coordinate(i, j+1, u)) * float64(grid.Y)
				if dx*dx+dy*dy > maxPoseShiftSquared {
					return false
				}
			}
		}
	}
	return true
}
