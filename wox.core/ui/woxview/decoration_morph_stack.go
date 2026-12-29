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
	shape *MorphPathProps
	crop  image.Rectangle
	ink   *image.Uniform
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
	if len(children) < 2 || children[1].Type != NodeMorphPath {
		return nil, 1
	}
	first := children[0].Props.(*MorphPathProps)
	if !first.timelineProgress || first.Timeline.MotionPath != nil {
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
	for _, child := range children {
		p, ok := child.Props.(*MorphPathProps)
		if !ok || child.Key != "" || p.Progress != first.Progress ||
			p.Style != (Style{Width: first.Style.Width, Height: first.Style.Height, Color: p.Style.Color}) ||
			!sameMorphClock(first.Timeline, p.Timeline) {
			break
		}
		crop := p.rasterBounds(grid)
		area += crop.Dx() * crop.Dy()
		if area > maxImageCacheBytes/4 {
			break
		}
		bounds = bounds.Union(crop)
		paint := p.Style.Color.resolve(theme, theme.Text)
		ink := image.NewUniform(color.NRGBA{R: paint.R, G: paint.G, B: paint.B, A: paint.A})
		layers = append(layers, morphLayer{p, crop, ink})
	}
	// Keep sparse outlines separate when their shared backing costs more.
	if len(layers) < 2 || bounds.Empty() || area < bounds.Dx()*bounds.Dy() {
		return nil, len(layers)
	}
	// The first node identifies a fixed run. Replace the existing reservation
	// when a new layout resolves different colors or sampling dimensions.
	key := imageCacheKey{stack: children[0], morph: &first.segments[0]}
	layout := &pathStackLayout{size: ui.Size{Width: w, Height: h}, theme: theme}
	local := *b
	painter := local.morphPainter(w, h, grid, bounds, first.Progress, func(progress float32) *ui.Image {
		return local.cachedPath(key, bounds, progress, layout, func(raster *vector.Rasterizer, pixels *image.RGBA) {
			for _, layer := range layers {
				if layer.crop.Empty() {
					continue
				}
				traceOutline(raster, layer.crop, float64(grid.X), float64(grid.Y), layer.shape.Keyframes[0].Path, layer.shape, progress)
				raster.Draw(pixels, layer.crop.Sub(bounds.Min), layer.ink, image.Point{})
			}
		})
	})
	return local.animateDecoration(children[0], first.Timeline, first.Style, painter), len(layers)
}
