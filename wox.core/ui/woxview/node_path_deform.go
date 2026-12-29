package woxview

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

const (
	maxSpinePoints    = 32
	maxDeformLayers   = 16
	maxDeformVertices = 8192
)

// PathDeformProps binds flat, normalized outlines to one animated centerline.
// Rest geometry is shared by every pose and requires no per-layer morph keys.
type PathDeformProps struct {
	Styled
	Layers    []DeformLayer   `json:"layers"`
	Keyframes []SpineKeyframe `json:"keyframes"`
	Progress  float32         `json:"progress,omitempty"`
	spine     morphTrack
	cost      int
}

type DeformLayer struct {
	Color    Color         `json:"color,omitempty"`
	Path     []PathCommand `json:"path"`
	vertices []deformVertex
}

type SpineKeyframe struct {
	At     float64      `json:"at"`
	Points []SpinePoint `json:"points"`
}

type SpinePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Station is measured in spline segments. Offset is a fraction of box height.
type deformVertex struct {
	station, offset float32
	move            bool
}

// Reuse morph's monotone time interpolation for just the spine stations.
// Keep the source outlines independent of both keyframe count and color.
func (p *PathDeformProps) prepare() error {
	if err := p.Style.validate(); err != nil {
		return err
	}
	if len(p.Layers) < 1 || len(p.Layers) > maxDeformLayers || len(p.Keyframes) < 2 || len(p.Keyframes) > 18 {
		return fmt.Errorf("path-deform requires 1..%d layers and 2..18 keyframes", maxDeformLayers)
	}
	n := len(p.Keyframes[0].Points)
	if n < 2 || n > maxSpinePoints {
		return fmt.Errorf("path-deform requires 2..%d spine points", maxSpinePoints)
	}
	frames := make([]MorphPathKeyframe, len(p.Keyframes))
	for i, f := range p.Keyframes {
		if len(f.Points) != n {
			return fmt.Errorf("path-deform keyframe %d has mismatched point count", i)
		}
		path := make([]PathCommand, n)
		for j, pt := range f.Points {
			path[j] = PathCommand{Op: PathLine, Values: []float64{pt.X, pt.Y}}
		}
		path[0].Op = PathMove
		frames[i] = MorphPathKeyframe{At: f.At, Path: path}
	}
	if err := p.spine.prepareTrack(NodePathDeform, frames, p.Progress, p.Timeline); err != nil {
		return err
	}
	vertices := 0
	for i := range p.Layers {
		layer := &p.Layers[i]
		if err := layer.Color.validate(); err != nil {
			return err
		}
		if err := validateOutline(layer.Path); err != nil {
			return fmt.Errorf("path-deform layer %d: %w", i, err)
		}
		mesh, err := flattenDeform(layer.Path, n-1, maxDeformVertices-vertices)
		if err != nil {
			return fmt.Errorf("path-deform layer %d: %w", i, err)
		}
		layer.vertices = mesh
		vertices += len(mesh)
	}
	p.cost = len(p.Layers) + (vertices+31)/32 + (n*len(p.Keyframes)+7)/8
	return nil
}

// Split in rest space, including implicit closing edges. Even a straight
// line can span several bends, so ordinary Bézier flatness alone is unsafe.
func flattenDeform(path []PathCommand, segments, limit int) ([]deformVertex, error) {
	var vertices []deformVertex
	var start, prev SpinePoint
	open := false
	appendPoint := func(p SpinePoint, move bool) {
		vertices = append(vertices, deformVertex{station: float32(p.X) * float32(segments), offset: float32(p.Y - .5), move: move})
	}
	var split func([4]SpinePoint, int, int)
	split = func(points [4]SpinePoint, degree, depth int) {
		if len(vertices) > limit {
			return
		}
		first, last := points[0], points[degree]
		lo, hi := first.X, first.X
		var curvature float64
		for j := 1; j <= degree; j++ {
			lo, hi = min(lo, points[j].X), max(hi, points[j].X)
			if j < degree {
				a, b, c := points[j-1], points[j], points[j+1]
				curvature = max(curvature, math.Abs(a.X-2*b.X+c.X), math.Abs(a.Y-2*b.Y+c.Y))
			}
		}
		if depth >= 10 || (hi-lo)*float64(segments) <= .125 && curvature <= .001 {
			appendPoint(last, false)
			return
		}
		// de Casteljau subdivision works for lines, quadratics and cubics.
		var left, right [4]SpinePoint
		left[0], right[degree] = first, last
		for i := 1; i <= degree; i++ {
			for j := 0; j <= degree-i; j++ {
				a, b := points[j], points[j+1]
				points[j] = SpinePoint{(a.X + b.X) / 2, (a.Y + b.Y) / 2}
			}
			left[i], right[degree-i] = points[0], points[degree-i]
		}
		split(left, degree, depth+1)
		split(right, degree, depth+1)
	}
	closePath := func() {
		if open && prev != start {
			split([4]SpinePoint{prev, start}, 1, 0)
		}
		open = false
	}
	for _, cmd := range path {
		var pts [4]SpinePoint
		pts[0] = prev
		degree := len(cmd.Values) / 2
		for i := 0; i < degree; i++ {
			x, y := cmd.Values[i*2], cmd.Values[i*2+1]
			if x < 0 || x > 1 {
				return nil, fmt.Errorf("station must be between 0 and 1")
			}
			pts[i+1] = SpinePoint{x, y}
		}
		switch cmd.Op {
		case PathMove:
			closePath()
			prev, start, open = pts[1], pts[1], true
			appendPoint(prev, true)
		case PathClose:
			closePath()
		default:
			split(pts, degree, 0)
			prev = pts[degree]
		}
	}
	closePath()
	if len(vertices) > limit {
		return nil, fmt.Errorf("exceeds %d flattened vertices", maxDeformVertices)
	}
	return vertices, nil
}

// The centerline and its normals live in logical coordinates. Raster scale
// and non-square aspect ratios must not change the apparent band thickness.
func (p *PathDeformProps) curveAt(width, height, progress float32, storage []motionSegment) motionCurve {
	seg, t := p.spine.segmentAt(float64(progress))
	curve := motionCurve{segments: storage[:len(seg.coefficients)-1]}
	fitSpline(curve.segments, len(seg.coefficients), false, func(i int) ui.Point {
		return ui.Point{X: width * float32(seg.coordinate(i, 0, t)), Y: height * float32(seg.coordinate(i, 1, t))}
	})
	return curve
}

// Map the signed offset onto the local normal before scaling to pixels.
func (v deformVertex) position(curve *motionCurve, height, sx, sy float32) ui.Point {
	pt, dir := curve.pose(v.station)
	length := math.Hypot(float64(dir.X), float64(dir.Y))
	if length > 0 {
		d := float64(v.offset*height) / length
		pt.X -= float32(float64(dir.Y) * d)
		pt.Y += float32(float64(dir.X) * d)
	} else {
		// Preserve the rest-space normal at a collapsed tangent.
		pt.Y += v.offset * height
	}
	pt.X *= sx
	pt.Y *= sy
	return pt
}

// Draw into a cell with a local origin, including cells in a larger atlas.
func (p *PathDeformProps) draw(r *vector.Rasterizer, pixels *image.RGBA, width, height, progress float32, inks []image.Uniform) {
	var cubics [maxSpinePoints - 1]motionSegment
	curve := p.curveAt(width, height, progress, cubics[:])
	sx, sy := float32(pixels.Rect.Dx())/width, float32(pixels.Rect.Dy())/height
	var points [maxDeformVertices]ui.Point
	for j, layer := range p.Layers {
		var minX, minY, maxX, maxY float32
		for i, v := range layer.vertices {
			pt := v.position(&curve, height, sx, sy)
			points[i] = pt
			if i == 0 {
				minX, minY, maxX, maxY = pt.X, pt.Y, pt.X, pt.Y
			}
			minX, minY = min(minX, pt.X), min(minY, pt.Y)
			maxX, maxY = max(maxX, pt.X), max(maxY, pt.Y)
		}
		// Avoid scanning the entire canvas for details such as narrow stripes.
		region := drawingBounds(float64(minX)-1, float64(minY)-1, float64(maxX)+1, float64(maxY)+1).Intersect(pixels.Rect)
		if region.Empty() {
			continue
		}
		r.Reset(region.Dx(), region.Dy())
		for i, v := range layer.vertices {
			pt := points[i]
			x, y := pt.X-float32(region.Min.X), pt.Y-float32(region.Min.Y)
			if v.move {
				if i > 0 {
					r.ClosePath()
				}
				r.MoveTo(x, y)
			} else {
				r.LineTo(x, y)
			}
		}
		r.ClosePath()
		r.Draw(pixels, region, &inks[j], image.Point{})
	}
}

// Standalone images key the resolved colors explicitly. A retained stack
// already tracks the entire theme and only needs the brushes.
func (p *PathDeformProps) resolveInks(theme component.ControlTheme, palette []byte) []image.Uniform {
	inks := make([]image.Uniform, len(p.Layers))
	fallback := p.Style.Color.resolve(theme, theme.Text)
	for i, layer := range p.Layers {
		ink := layer.Color.resolve(theme, fallback)
		inks[i].C = color.NRGBA{R: ink.R, G: ink.G, B: ink.B, A: ink.A}
		if palette != nil {
			copy(palette[i*4:], []byte{ink.R, ink.G, ink.B, ink.A})
		}
	}
	return inks
}

// A pose owns one immutable image regardless of layer count. The prepared
// spine identifies the art across the shallow copies made by timeline sampling.
func buildPathDeform(b *builder, node *Node, _ string) widget.Widget {
	p := node.Props.(*PathDeformProps)
	theme := b.theme()
	style := p.Style.resolve(theme)
	w, h := style.Width, style.Height
	if w <= 0 {
		w = 24
	}
	if h <= 0 {
		h = w
	}
	grid := pathGrid(w, h)
	crop := image.Rectangle{Max: grid}
	var data [8 + 4*maxDeformLayers]byte
	binary.LittleEndian.PutUint32(data[:], math.Float32bits(w))
	binary.LittleEndian.PutUint32(data[4:], math.Float32bits(h))
	inks := p.resolveInks(theme, data[8:])
	if b.sampling != nil && b.sampling.layers != nil && p.spine.timelineProgress {
		return style.wrapOuter(theme, widget.Painter{Width: w, Height: h, Paint: func(list *ui.DisplayList, rect ui.Rect) {
			b.recordDeform(list, rect, p, w, h, inks)
		}})
	}
	key := imageCacheKey{morph: &p.spine.segments[0], digest: sha256.Sum256(data[:])}
	render := func(progress float32) *ui.Image {
		if e := b.view.images.entries[key]; b.sampling != nil && p.spine.timelineProgress && e != nil && p.samePose(e.progress, progress, w, h, grid) {
			progress = e.progress
		}
		return b.cachedPath(key, crop, progress, nil, func(r *vector.Rasterizer, dst *image.RGBA) {
			p.draw(r, dst, w, h, progress, inks)
		})
	}
	if b.sampling != nil && p.spine.timelineProgress {
		return style.wrapOuter(theme, b.morphPainter(w, h, grid, crop, p.Progress, render))
	}
	img := render(p.Progress)
	if img == nil {
		return style.wrapOuter(theme, widget.Container{Width: w, Height: h})
	}
	return style.wrapOuter(theme, widget.Image{Source: img, Width: w, Height: h, Fit: widget.ImageFitFill})
}
