package woxview

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/srwiley/rasterx"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

type drawingPalette struct {
	theme component.ControlTheme
	ink   ui.Color
}

// Only the finished surface is retained. Changes to translation, rotation
// and opacity use the same image, including on native animation layers.
func buildDrawing(b *builder, n *Node, _ string) widget.Widget {
	p := n.Props.(*DrawingProps)
	theme := b.theme()
	style := p.Style.resolve(theme)
	spec := planDrawing(p, theme, style, b.props.DisplayScale)
	// A stretched background often moves between rows without changing
	// dimensions. Filter once at its actual pixel size, outside the paint loop.
	if b.sampling != nil && b.sampling.layout != nil && !p.Repeat && fillsStack(p.Style) && spec.bytes() >= 64<<10 {
		return style.wrapOuter(theme, spec.fittedLayout(&b.view.images, n, b.props.DisplayScale))
	}
	w, h, tile := spec.width, spec.height, spec.tile
	img := spec.cached(&b.view.images, nil, spec.block)
	if img == nil {
		return widget.Container{Width: w, Height: h}
	}
	if p.Repeat {
		var recorder *ui.LayerRecorder
		fullSurface := b.sampling != nil && b.sampling.tile
		if b.sampling != nil {
			recorder = b.sampling.layers
		}
		return style.wrapOuter(theme, widget.Painter{Width: w, Height: h, Paint: func(list *ui.DisplayList, bounds ui.Rect) {
			if recorder != nil {
				if fullSurface {
					recorder.Tile(list, img, tile)
				} else {
					recorder.TileRegion(list, img, tile, bounds)
				}
				return
			}
			list.TrackDrawingDamage()
			widget.PaintImageTiles(list, img, bounds, tile)
		}})
	}
	return style.wrapOuter(theme, widget.Image{Source: img, Width: w, Height: h, Fit: widget.ImageFitFill})
}

// Keep the deferred layout capture off the ordinary drawing path.
func (spec drawingPlan) fittedLayout(cache *imageCache, node *Node, scale float32) widget.Widget {
	return widget.LayoutBuilder{Build: func(size ui.Size) widget.Widget {
		return spec.fittedImage(cache, node, size, scale)
	}}
}

// Leave extreme aspect changes and non-integral device extents to native
// filtering. Avoid a second large buffer when the backing budget is tight.
func (spec drawingPlan) fittedImage(cache *imageCache, node *Node, size ui.Size, scale float32) widget.Widget {
	target := spec.block
	w, h := size.Width*scale, size.Height*scale
	if w >= 1 && h >= 1 && w <= maxDrawingSide && h <= maxDrawingSide && w == float32(int(w)) && h == float32(int(h)) {
		dst := image.Pt(int(w), int(h))
		if dst != spec.size && dst.X*2 >= spec.size.X && dst.Y*2 >= spec.size.Y && dst.X <= 2*spec.size.X && dst.Y <= 2*spec.size.Y && dst.X*dst.Y*4 <= 1<<20 {
			target = dst
		}
	}
	img := spec.cached(cache, node, target)
	if img == nil {
		return widget.Container{Width: spec.width, Height: spec.height}
	}
	return widget.Image{Source: img, Width: spec.width, Height: spec.height, Fit: widget.ImageFitFill}
}

// Account for just the final retained image. Prepared sources are consumed
// with their original density key before any destination-specific scaling.
func (spec drawingPlan) cached(cache *imageCache, node *Node, target image.Point) *ui.Image {
	palette, key := spec.palette, spec.key
	// Only the latest fitted size for this node is live. Keying by the
	// destination would retain every intermediate width during a resize.
	key.stack = node
	entry := cache.entries[key]
	if entry != nil && (entry.drawing == nil || *entry.drawing != palette || entry.image.Width != target.X || entry.image.Height != target.Y) {
		cache.discard(key, entry)
		entry = nil
	}
	if entry == nil {
		bytes := target.X * target.Y * 4
		limited := cache.limited
		if !cache.reserve(bytes) {
			// Upsampling is optional. Leave room for the original raster
			// and let the compositor stretch it if the larger one won't fit.
			if bytes <= spec.bytes() || !cache.reserve(spec.bytes()) {
				return nil
			}
			cache.limited = limited
			target, bytes = spec.block, spec.bytes()
		}
		img := cache.prepared.take(spec)
		if img == nil {
			img = spec.render()
		}
		if target != spec.block {
			src := &image.RGBA{Pix: img.NativePixels(), Stride: img.Width * 4, Rect: image.Rect(0, 0, img.Width, img.Height)}
			dst := image.NewRGBA(image.Rectangle{Max: target})
			xdraw.ApproxBiLinear.Scale(dst, dst.Rect, src, src.Rect, draw.Src, nil)
			img, _ = ui.NewImageFromPackedRGBA(dst)
		}
		entry = &imageCacheEntry{image: img, bytes: bytes, used: true, drawing: &palette}
		cache.entries[key] = entry
	}
	if !cache.markUsed(entry) {
		return nil
	}
	return entry.image
}

// Reuse scratch space across all shapes. The symbol table lives for one
// rasterization only, never across theme or display changes.
type drawingPainter struct {
	drawingPalette
	density     float64
	symbols     map[string]*image.RGBA
	raster      vector.Rasterizer
	scanner     *rasterx.ScannerGV
	stroker     *rasterx.Stroker
	alpha, rgba []byte
}

func drawingSize(c *DrawingCanvas, density float64) image.Point {
	return image.Pt(max(1, int(math.Round(float64(c.Width)*density))), max(1, int(math.Round(float64(c.Height)*density))))
}

// Only referenced symbols are rasterized, once per definition.
func (d *drawingPainter) render(p *DrawingProps) *image.RGBA {
	if len(p.Symbols) > 0 {
		d.symbols = make(map[string]*image.RGBA, len(p.Symbols))
		for i := range p.Items {
			a := &p.Items[i]
			if a.Symbol != "" {
				d.symbols[a.Symbol] = nil
			}
			if a.Pattern != "" {
				d.symbols[a.Pattern] = nil
			}
		}
		for i := range p.Symbols {
			s := &p.Symbols[i]
			if _, ok := d.symbols[s.Name]; ok {
				d.symbols[s.Name] = d.canvas(&s.DrawingCanvas, nil, nil)
			}
		}
	}
	return d.canvas(&p.DrawingCanvas, p.packed, p.circles)
}

func (d *drawingPainter) paint(c Color) color.NRGBA {
	v := c.resolve(d.theme, d.ink)
	return color.NRGBA{R: v.R, G: v.G, B: v.B, A: v.A}
}

// Snap both edges independently so adjacent bands share one physical
// boundary at fractional DPI. Convert before adding to preserve the range.
func paintRects[T float64 | int16](dst *image.RGBA, fill color.NRGBA, coords []T, sx, sy float64) {
	src := image.NewUniform(fill)
	for len(coords) >= 4 {
		x, y := float64(coords[0]), float64(coords[1])
		right, bottom := x+float64(coords[2]), y+float64(coords[3])
		r := image.Rect(int(math.Round(x*sx)), int(math.Round(y*sy)), int(math.Round(right*sx)), int(math.Round(bottom*sy)))
		draw.Draw(dst, r, src, image.Point{}, draw.Over)
		coords = coords[4:]
	}
}

// Transform one unit-circle cubic at a time. Round to physical pixels in
// the same order as traceOutline, including the cropped raster origin.
func (d *drawingPainter) paintCircle(dst *image.RGBA, a circleFill, sx, sy float64) {
	b := a.bounds
	if b.Empty() {
		return
	}
	r := drawingBounds(float64(b.Min.X)*sx, float64(b.Min.Y)*sy, float64(b.Max.X)*sx, float64(b.Max.Y)*sy).Intersect(dst.Rect)
	if r.Empty() {
		return
	}
	d.raster.Reset(r.Dx(), r.Dy())
	x := func(u float64) float32 { return float32((a.x+a.radius*u)*sx) - float32(r.Min.X) }
	y := func(v float64) float32 { return float32((a.y+a.radius*v)*sy) - float32(r.Min.Y) }
	d.raster.MoveTo(x(1), y(0))
	for _, cmd := range unitCircle[1 : len(unitCircle)-1] {
		v := cmd.Values
		d.raster.CubeTo(x(v[0]), y(v[1]), x(v[2]), y(v[3]), x(v[4]), y(v[5]))
	}
	d.raster.ClosePath()
	d.raster.Draw(dst, r, image.NewUniform(d.paint(a.fill)), image.Point{})
}

// Render into tight local rectangles. Filling a tiny leaf or stroking a
// short segment should cost only the pixels it can touch.
func (d *drawingPainter) canvas(c *DrawingCanvas, packed []rectFill, circles []circleFill) *image.RGBA {
	size := drawingSize(c, d.density)
	dst := image.NewRGBA(image.Rectangle{Max: size})
	sx, sy := float64(size.X)/float64(c.Width), float64(size.Y)/float64(c.Height)
	for _, batch := range packed {
		paintRects(dst, d.paint(batch.fill), batch.coords, sx*.5, sy*.5)
	}
	for _, dot := range circles {
		d.paintCircle(dst, dot, sx, sy)
	}
	for i := range c.Items {
		a := &c.Items[i]
		if a.isCircleFill() {
			d.paintCircle(dst, a.circleFill(), sx, sy)
			continue
		}
		if a.Kind == DrawingRects {
			paintRects(dst, d.paint(a.Fill), a.Rects, sx, sy)
			continue
		}
		if a.Grain != nil {
			paintGrain(dst, *a.Grain, d.paint(a.Fill), sx, sy)
			continue
		}
		b := a.bounds
		if b.Empty() {
			continue
		}
		if a.Kind == DrawingUse {
			d.instance(dst, a, sx, sy)
			continue
		}
		r := drawingBounds(float64(b.Min.X)*sx, float64(b.Min.Y)*sy, float64(b.Max.X)*sx, float64(b.Max.Y)*sy).Intersect(dst.Rect)
		if r.Empty() {
			continue
		}
		if a.LinearGradient != nil || a.RadialGradient != nil {
			d.gradient(dst, a, r, sx, sy)
		} else if a.Fill != (Color{}) || a.Stroke == nil && a.Pattern == "" {
			traceOutline(&d.raster, r, sx, sy, a.outline, nil, 0)
			d.raster.Draw(dst, r, image.NewUniform(d.paint(a.Fill)), image.Point{})
		}
		if a.Pattern != "" {
			mask := d.mask(a.outline, r, sx, sy)
			d.pattern(dst, r, d.symbols[a.Pattern], mask)
		}
		if a.Stroke != nil {
			d.stroke(dst, a, r, sx, sy)
		}
	}
	if c.ClipPath != nil {
		mask := d.mask(c.ClipPath, dst.Rect, sx, sy)
		draw.DrawMask(dst, dst.Rect, dst, image.Point{}, mask, image.Point{}, draw.Src)
	}
	return dst
}

// Src replaces all coverage values, including pixels outside the contour.
func (d *drawingPainter) mask(path []PathCommand, r image.Rectangle, sx, sy float64) *image.Alpha {
	n := r.Dx() * r.Dy()
	if n > cap(d.alpha) {
		d.alpha = make([]byte, n)
	}
	mask := &image.Alpha{Pix: d.alpha[:n], Stride: r.Dx(), Rect: image.Rectangle{Max: r.Size()}}
	traceOutline(&d.raster, r, sx, sy, path, nil, 0)
	d.raster.DrawOp = draw.Src
	d.raster.Draw(mask, mask.Rect, image.Opaque, image.Point{})
	return mask
}

// Tile in canvas coordinates, so adjacent shapes keep the same phase.
// Copy repeated rows in bulk instead of sampling a Go image per pixel.
func (d *drawingPainter) pattern(dst *image.RGBA, r image.Rectangle, tile *image.RGBA, mask *image.Alpha) {
	src := repeatedPixels(tile, r, d.rgba)
	d.rgba = src.Pix
	draw.DrawMask(dst, r, src, image.Point{}, mask, image.Point{}, draw.Over)
}

// Preserve the phase at the cropped origin and grow the result by copying
// complete periods. The last copy may end in a partial row or column.
func repeatedPixels(tile *image.RGBA, r image.Rectangle, buf []byte) *image.RGBA {
	w, h := r.Dx()*4, r.Dy()
	if cap(buf) < w*h {
		buf = make([]byte, w*h)
	}
	pixels := buf[:w*h]
	x := r.Min.X * 4 % tile.Stride
	for y := 0; y < min(h, tile.Rect.Dy()); y++ {
		offset := (r.Min.Y + y) % tile.Rect.Dy() * tile.Stride
		src := tile.Pix[offset : offset+tile.Stride]
		row := pixels[y*w : (y+1)*w]
		n := copy(row, src[x:])
		n += copy(row[n:], src[:x])
		for n < w {
			n += copy(row[n:], row[:n])
		}
	}
	for n := tile.Rect.Dy() * w; n < len(pixels); {
		n += copy(pixels[n:], pixels[:n])
	}
	return &image.RGBA{Pix: pixels, Stride: w, Rect: image.Rectangle{Max: r.Size()}}
}

// Reuse the rendered symbol directly for aligned translations. The affine
// path rotates about the scaled symbol center, not the canvas origin.
func (d *drawingPainter) instance(dst *image.RGBA, a *DrawingItem, sx, sy float64) {
	src := d.symbols[a.Symbol]
	w, h := src.Rect.Dx(), src.Rect.Dy()
	x, y := a.X*sx, a.Y*sy
	if a.Tint != (Color{}) {
		if cap(d.rgba) < len(src.Pix) {
			d.rgba = make([]byte, len(src.Pix))
		}
		tinted := &image.RGBA{Pix: d.rgba[:len(src.Pix)], Stride: src.Stride, Rect: src.Rect}
		draw.DrawMask(tinted, src.Rect, image.NewUniform(d.paint(a.Tint)), image.Point{}, src, image.Point{}, draw.Src)
		src = tinted
	}
	if a.Rotate == 0 && a.scale() == 1 && x == math.Round(x) && y == math.Round(y) {
		draw.Draw(dst, src.Rect.Add(image.Pt(int(x), int(y))), src, image.Point{}, draw.Over)
		return
	}
	sin, cos := math.Sincos(a.Rotate * math.Pi / 180)
	scale := a.scale()
	u, v := scale*cos, scale*sin
	x += (scale-u)*float64(w)/2 + v*float64(h)/2
	y += (scale-u)*float64(h)/2 - v*float64(w)/2
	xdraw.BiLinear.Transform(dst, f64.Aff3{u, -v, x, v, u, y}, src, src.Rect, draw.Over, nil)
}

// Feed centerlines to the stroker directly. In particular, an M following
// an open contour must terminate it without drawing a closing segment.
func (d *drawingPainter) stroke(dst *image.RGBA, a *DrawingItem, r image.Rectangle, sx, sy float64) {
	if d.scanner == nil {
		d.scanner = rasterx.NewScannerGV(0, 0, nil, image.Rectangle{})
		d.stroker = rasterx.NewStroker(0, 0, d.scanner)
	}
	d.scanner.Dest = dst.SubImage(r).(*image.RGBA)
	d.scanner.SetBounds(r.Dx(), r.Dy())
	z := d.stroker
	s := a.Stroke
	capFn, join := rasterx.ButtCap, rasterx.Miter
	switch s.Cap {
	case CapRound:
		capFn = rasterx.RoundCap
	case CapSquare:
		capFn = rasterx.SquareCap
	}
	switch s.Join {
	case JoinRound:
		join = rasterx.Round
	case JoinBevel:
		join = rasterx.Bevel
	}
	z.SetStroke(max(2, fixed.Int26_6(math.Round(64*s.Width*math.Sqrt(sx*sy)))), 4<<6, capFn, capFn, nil, join)
	z.SetColor(d.paint(s.Color))
	open := false
	for _, cmd := range a.outline {
		var v [3]fixed.Point26_6
		for i := 0; i < len(cmd.Values); i += 2 {
			v[i/2] = fixed.Point26_6{X: fixed.Int26_6(math.Round((cmd.Values[i]*sx - float64(r.Min.X)) * 64)), Y: fixed.Int26_6(math.Round((cmd.Values[i+1]*sy - float64(r.Min.Y)) * 64))}
		}
		switch cmd.Op {
		case PathMove:
			if open {
				z.Stop(false)
			}
			z.Start(v[0])
			open = true
		case PathLine:
			z.Line(v[0])
		case PathQuad:
			z.QuadBezier(v[0], v[1])
		case PathCubic:
			z.CubeBezier(v[0], v[1], v[2])
		case PathClose:
			z.Stop(true)
			open = false
		}
	}
	if open {
		z.Stop(false)
	}
	z.Draw()
}

// drawingPlan contains only immutable document data and resolved units.
// It can be rasterized without touching the host, widget tree, or cache.
type drawingPlan struct {
	props         *DrawingProps
	palette       drawingPalette
	key           imageCacheKey
	density       float64
	width, height float32
	tile          ui.Size
	size, block   image.Point
}

func (s drawingPlan) bytes() int { return s.block.X * s.block.Y * 4 }

func (s drawingPlan) render() *ui.Image {
	painter := drawingPainter{drawingPalette: s.palette, density: s.density}
	pixels := painter.render(s.props)
	if s.size != s.block {
		pixels = repeatedPixels(pixels, image.Rectangle{Max: s.block}, nil)
	}
	// Display-density drawings already include antialiasing. Avoid a second
	// expensive cubic pass on WARP while preserving filtering for tiles and
	// illustrations whose complexity forced a lower source density.
	pack := ui.NewImageFromPackedRGBA
	if !s.props.Repeat && s.density >= 1 {
		pack = ui.NewSupersampledRGBA
	}
	img, _ := pack(pixels)
	return img
}

// Resolve once on the UI thread, including the display's physical scale.
func planDrawing(p *DrawingProps, theme component.ControlTheme, style resolvedStyle, displayScale float32) drawingPlan {
	tile := ui.Size{Width: theme.Scaled(float32(p.Width)), Height: theme.Scaled(float32(p.Height))}
	w, h := style.Width, style.Height
	if w <= 0 {
		w = tile.Width
	}
	if h <= 0 {
		h = tile.Height
	}
	density := float64(displayScale)
	if density <= 0 {
		density = 1
	}
	targetW, targetH := w, h
	if p.Repeat {
		targetW, targetH = tile.Width, tile.Height
	}
	density *= max(float64(targetW)/float64(p.Width), float64(targetH)/float64(p.Height))
	// Limit both the peak buffer size and the total pixels touched by a
	// complex illustration. Round to a stable density for fractional DPI.
	density = min(density, 4, math.Sqrt(float64(maxImagePixels)/float64(p.work)), float64(maxDrawingSide)/float64(p.maxSide))
	units := max(1, int(math.Floor(density*1024)))
	density = float64(units) / 1024
	// Batch tiny motifs into one integral block. An eight-unit motif in an
	// ordinary launcher would otherwise exceed the repeated draw limit.
	size := drawingSize(&p.DrawingCanvas, density)
	block := size
	if p.Repeat {
		nx, ny := max(1, 128/p.Width), max(1, 128/p.Height)
		block = image.Pt(size.X*nx, size.Y*ny)
		tile.Width *= float32(nx)
		tile.Height *= float32(ny)
	}
	palette := drawingPalette{theme, style.Color.resolve(theme, theme.Text)}
	key := imageCacheKey{digest: p.digest, rasterSize: units, ink: palette.ink}
	return drawingPlan{props: p, palette: palette, key: key, density: density, width: w, height: h, tile: tile, size: size, block: block}
}
