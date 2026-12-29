package woxview

import (
	"image"
	"math"

	"golang.org/x/image/vector"

	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// A stack's children and their order are immutable. The available box and
// resolved theme can still change on resize or appearance changes.
type pathStackLayout struct {
	size    ui.Size
	theme   component.ControlTheme
	origin  image.Point
	stretch bool
}

// Insets must be explicit zeroes on both axes so every outline samples
// exactly the same destination, including at fractional display scales.
func fillsStack(s Style) bool {
	return s.Left != nil && s.Top != nil && s.Right != nil && s.Bottom != nil &&
		*s.Left == (Size{}) && *s.Top == (Size{}) && *s.Right == (Size{}) && *s.Bottom == (Size{})
}

// A moving sibling or a narrow accent separates runs but need not disable
// batching for all the remaining siblings.
func (b *builder) hasPathRun(children []*Node) bool {
	for len(children) >= 2 {
		count := b.staticPathPrefix(children)
		if count >= 2 {
			return true
		}
		children = children[max(1, count):]
	}
	return false
}

// Fully stretched paths can share one texture when they use the same
// source grid. Mixing these with fixed paths would stretch the latter.
func (b *builder) staticPathPrefix(children []*Node) int {
	if len(children) < 2 {
		return 0
	}
	var first Style
	for i, child := range children {
		p, ok := child.Props.(*PathProps)
		if !ok || p.Timeline != nil || b.sampling != nil && b.sampling.animations[child.Key].Timeline != nil {
			return i
		}
		s := p.Style
		// Narrow details use a minimum 32-pixel raster. Keep that extra
		// precision instead of drawing them directly at the combined scale.
		if s.Width.resolve(b.theme()) < 16 || s.Height.resolve(b.theme()) < 16 ||
			s != (Style{Left: s.Left, Top: s.Top, Right: s.Right, Bottom: s.Bottom, Width: s.Width, Height: s.Height, Color: s.Color}) {
			return i
		}
		if i == 0 {
			first = s
		}
		if s.Right != nil || s.Bottom != nil {
			if !fillsStack(s) || first.Right == nil || s.Width != first.Width || s.Height != first.Height {
				return i
			}
		} else if first.Right != nil {
			return i
		}
	}
	return len(children)
}

func (l pathStackLayout) child(resource *ui.Image) widget.StackChild {
	return widget.StackChild{
		Left: float32(l.origin.X) / 2, Top: float32(l.origin.Y) / 2,
		StretchWidth: l.stretch, StretchHeight: l.stretch,
		Child: widget.Image{Source: resource, Width: float32(resource.Width) / 2, Height: float32(resource.Height) / 2, Fit: widget.ImageFitFill},
	}
}

// pathStack replaces overlapping vector layers with one budgeted texture.
// Use the same 2x sampling grid as individual paths. Keep sparse stacks
// separate so an empty gap between two icons never becomes a large bitmap.
func (b *builder) pathStack(children []*Node, size ui.Size) (widget.StackChild, bool) {
	theme := b.theme()
	// Use the authored size even when the window is smaller. Stack stretches
	// the result after rasterization, just as it does for individual paths.
	first := children[0].Props.(*PathProps).Style
	stretch := fillsStack(first)
	if stretch {
		size = ui.Size{Width: first.Width.resolve(theme), Height: first.Height.resolve(theme)}
		if size.Width > 512 || size.Height > 512 {
			return widget.StackChild{}, false
		}
	}
	cache := &b.view.images
	key := imageCacheKey{stack: children[0]}
	layout := pathStackLayout{size: size, theme: theme, stretch: stretch}
	if e := cache.entries[key]; e != nil {
		if e.stack.size == size && e.stack.theme == theme {
			if !cache.markUsed(e) {
				return widget.StackChild{}, false
			}
			return e.stack.child(e.image), true
		}
		cache.discard(key, e)
	}
	var bounds image.Rectangle
	var opaqueBounds image.Rectangle
	var area int
	rects := make([]image.Rectangle, len(children))
	for i, child := range children {
		style := child.Props.(*PathProps).Style
		s := style.resolve(theme)
		var x, y float32
		if s.Left != nil {
			x = *s.Left
		}
		if s.Top != nil {
			y = *s.Top
		}
		if x < 0 || y < 0 || s.Width <= 0 || s.Height <= 0 {
			return widget.StackChild{}, false
		}
		w, h := min(s.Width, size.Width-x), min(s.Height, size.Height-y)
		if w <= 0 || h <= 0 {
			continue
		}
		for _, v := range []float32{x, y, w, h} {
			if v > 1024 || math.Trunc(float64(2*v)) != float64(2*v) {
				return widget.StackChild{}, false
			}
		}
		r := image.Rect(int(2*x), int(2*y), int(2*(x+w)), int(2*(y+h)))
		// Solid edges from independent sampling grids can shift by a
		// physical pixel when combined, particularly at fractional scales.
		if style.Color.resolve(theme, theme.Text).A == 255 {
			if !opaqueBounds.Empty() && opaqueBounds != r {
				return widget.StackChild{}, false
			}
			opaqueBounds = r
		}
		rects[i] = r
		bounds = bounds.Union(r)
		area += r.Dx() * r.Dy()
		// Do not bypass the normal work limit with many overlapping paths.
		if area > maxImageCacheBytes/4 {
			return widget.StackChild{}, false
		}
	}
	pixels := bounds.Dx() * bounds.Dy()
	if pixels == 0 || area < 2*pixels || !cache.reserve(4*pixels) {
		return widget.StackChild{}, false
	}
	layout.origin = bounds.Min
	dst := image.NewRGBA(bounds.Sub(layout.origin))
	var raster vector.Rasterizer
	for i, r := range rects {
		if r.Empty() {
			continue
		}
		path := children[i].Props.(*PathProps)
		rasterizeOutline(&raster, dst, r.Sub(layout.origin), path.Style.Color.resolve(theme, theme.Text), path.Path, nil, 0)
	}
	resource, _ := ui.NewImageFromPackedRGBA(dst)
	cache.entries[key] = &imageCacheEntry{image: resource, bytes: 4 * pixels, used: true, stack: &layout}
	return layout.child(resource), true
}
