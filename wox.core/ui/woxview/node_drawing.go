package woxview

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"strings"
)

// DrawingCanvas is an ordered, local coordinate space. Symbols have their own
// bounds so a pattern never samples pixels from a neighboring illustration.
type DrawingCanvas struct {
	Width    int           `json:"width"`
	Height   int           `json:"height"`
	Items    []DrawingItem `json:"items"`
	ClipPath []PathCommand `json:"clipPath,omitempty"`
}

type DrawingSymbol struct {
	Name string `json:"name"`
	DrawingCanvas
}

type DrawingProps struct {
	Styled
	DrawingCanvas
	Repeat  bool            `json:"repeat,omitempty"`
	Symbols []DrawingSymbol `json:"symbols,omitempty"`
	digest  [32]byte
	cost    int
	work    int64
	maxSide int
	packed  []rectFill
	circles []circleFill
}

// A private decoration never needs to re-encode its validated wire items.
// A single contiguous buffer stores coordinates in exact half units.
type rectFill struct {
	fill   Color
	coords []int16
}

// Dense dot fields only need the original geometry and ink between rasters.
// Preserve the validated control hull so clipping and work accounting agree.
type circleFill struct {
	x, y, radius float64
	fill         Color
	bounds       image.Rectangle
}

var unitCircle = ellipseOutline(0, 0, 1, 1, 0, 360)

func (a *DrawingItem) isCircleFill() bool {
	return a.Kind == DrawingCircle && a.LinearGradient == nil && a.RadialGradient == nil && a.Stroke == nil && a.Pattern == ""
}

func (a *DrawingItem) circleFill() circleFill {
	return circleFill{a.X, a.Y, a.Radius, a.Fill, a.bounds}
}

// Compact only homogeneous fills after validation and digest calculation.
// Mixed, patterned and stroked items keep their original paint order.
func (p *DrawingProps) packFills() {
	// Go siblings may share props that were already packed.
	if len(p.Items) == 0 {
		return
	}
	if p.Items[0].Kind == DrawingRects {
		p.packRectangles()
		return
	}
	for i := range p.Items {
		a := &p.Items[i]
		if !a.isCircleFill() {
			return
		}
	}
	p.circles = make([]circleFill, len(p.Items))
	for i := range p.Items {
		a := &p.Items[i]
		p.circles[i] = a.circleFill()
	}
	p.Items = nil
	p.Symbols = nil
}

// Retain the ordinary representation for mixed canvases and coordinates
// which would change on the half-unit grid. Validation bounded |v| to 4096.
func (p *DrawingProps) packRectangles() {
	total := 0
	for i := range p.Items {
		a := &p.Items[i]
		if a.Kind != DrawingRects {
			return
		}
		for _, v := range a.Rects {
			if float64(int16(2*v)) != 2*v {
				return
			}
		}
		total += len(a.Rects)
	}
	coords := make([]int16, total)
	p.packed = make([]rectFill, len(p.Items))
	for i := range p.Items {
		a := &p.Items[i]
		for j, v := range a.Rects {
			coords[j] = int16(2 * v)
		}
		n := len(a.Rects)
		p.packed[i] = rectFill{fill: a.Fill, coords: coords[:n:n]}
		coords = coords[n:]
	}
	p.Items = nil
	p.Symbols = nil
}

type DrawingKind string

const (
	DrawingPath    DrawingKind = "path"
	DrawingCircle  DrawingKind = "circle"
	DrawingEllipse DrawingKind = "ellipse"
	DrawingArc     DrawingKind = "arc"
	DrawingGrain   DrawingKind = "grain"
	DrawingRects   DrawingKind = "rects"
	DrawingUse     DrawingKind = "use"
)

func (DrawingKind) enumValues() []string {
	return []string{string(DrawingPath), string(DrawingCircle), string(DrawingEllipse), string(DrawingArc), string(DrawingUse), string(DrawingGrain), string(DrawingRects)}
}

type StrokeCap string

const (
	CapButt   StrokeCap = "butt"
	CapRound  StrokeCap = "round"
	CapSquare StrokeCap = "square"
)

func (StrokeCap) enumValues() []string {
	return []string{string(CapButt), string(CapRound), string(CapSquare)}
}

type StrokeJoin string

const (
	JoinMiter StrokeJoin = "miter"
	JoinRound StrokeJoin = "round"
	JoinBevel StrokeJoin = "bevel"
)

func (StrokeJoin) enumValues() []string {
	return []string{string(JoinMiter), string(JoinRound), string(JoinBevel)}
}

type DrawingStroke struct {
	Width float64    `json:"width"`
	Color Color      `json:"color,omitzero"`
	Cap   StrokeCap  `json:"cap,omitempty"`
	Join  StrokeJoin `json:"join,omitempty"`
}

// Grain distributes seeded round marks in local coordinates. Length zero
// produces dots. Angles are clockwise degrees in the screen coordinate space.
type Grain struct {
	Count  int     `json:"count"`
	Seed   uint32  `json:"seed,omitempty"`
	Width  float64 `json:"width"`
	Length float64 `json:"length,omitempty"`
	Angle  float64 `json:"angle,omitempty"`
	Spread float64 `json:"spread,omitempty"`
}

const maxGrains = 65536

// A use references a single non-recursive symbol. The prepared outline and
// local ink bounds never enter the wire format or depend on a display scale.
type DrawingItem struct {
	LinearGradient *LinearGradient `json:"linearGradient,omitempty"`
	RadialGradient *RadialGradient `json:"radialGradient,omitempty"`
	Kind           DrawingKind     `json:"kind"`
	Path           []PathCommand   `json:"path,omitempty"`
	X              float64         `json:"x,omitempty"`
	Y              float64         `json:"y,omitempty"`
	Radius         float64         `json:"radius,omitempty"`
	RadiusX        float64         `json:"radiusX,omitempty"`
	RadiusY        float64         `json:"radiusY,omitempty"`
	Start          float64         `json:"start,omitempty"`
	Sweep          float64         `json:"sweep,omitempty"`
	Fill           Color           `json:"fill,omitzero"`
	Pattern        string          `json:"pattern,omitempty"`
	Stroke         *DrawingStroke  `json:"stroke,omitempty"`
	Symbol         string          `json:"symbol,omitempty"`
	Scale          float64         `json:"scale,omitempty"`
	Rotate         float64         `json:"rotate,omitempty"`
	Tint           Color           `json:"tint,omitzero"`

	Grain *Grain    `json:"grain,omitempty"`
	Rects []float64 `json:"rects,omitempty"`

	outline []PathCommand
	bounds  image.Rectangle
}

const (
	maxDrawingSide     = 2048
	maxDrawingCommands = 4096
	maxDrawingItems    = 2048
	maxDrawingRects    = 4096
	maxDrawingSymbols  = 64
)

// Charge the actual touched area and command count, including offscreen
// symbols. A small tree with thousands of full-canvas overdraws is expensive.
func (p *DrawingProps) prepare() error {
	if err := p.Style.validate(); err != nil {
		return err
	}
	if len(p.Symbols) > maxDrawingSymbols {
		return fmt.Errorf("too many drawing symbols")
	}
	p.cost, p.work, p.maxSide = 0, 0, 0
	symbols := make(map[string]*DrawingCanvas, len(p.Symbols))
	for i := range p.Symbols {
		s := &p.Symbols[i]
		if strings.TrimSpace(s.Name) == "" || len(s.Name) > 128 || symbols[s.Name] != nil {
			return fmt.Errorf("invalid or duplicate symbol %q", s.Name)
		}
		if err := p.prepareCanvas(&s.DrawingCanvas, nil); err != nil {
			return fmt.Errorf("symbol %q: %w", s.Name, err)
		}
		symbols[s.Name] = &s.DrawingCanvas
	}
	if err := p.prepareCanvas(&p.DrawingCanvas, symbols); err != nil {
		return err
	}
	if p.work > maxImagePixels {
		return fmt.Errorf("drawing exceeds raster work budget")
	}
	p.cost += int(p.work / 8192)
	// Keep outer style and timeline independent of the immutable artwork.
	data, err := json.Marshal(struct {
		DrawingCanvas
		Symbols []DrawingSymbol
		Repeat  bool
	}{p.DrawingCanvas, p.Symbols, p.Repeat})
	if err != nil {
		return err
	}
	p.digest = sha256.Sum256(data)
	return nil
}

// Definitions cannot reference other symbols, even indirectly via a pattern.
func (p *DrawingProps) prepareCanvas(c *DrawingCanvas, symbols map[string]*DrawingCanvas) error {
	if c.Width < 1 || c.Height < 1 || max(c.Width, c.Height) > maxDrawingSide || len(c.Items) < 1 || len(c.Items) > maxDrawingItems {
		return fmt.Errorf("invalid drawing dimensions or item count")
	}
	p.maxSide = max(p.maxSide, c.Width, c.Height)
	p.work += int64(c.Width * c.Height)
	if c.ClipPath != nil {
		if err := validateCommands(c.ClipPath, maxDrawingCommands, 4096); err != nil {
			return fmt.Errorf("clipPath: %w", err)
		}
		p.work += int64(c.Width * c.Height)
		p.cost += len(c.ClipPath) / 32
	}
	commands := 0
	for i := range c.Items {
		item := &c.Items[i]
		if err := item.prepare(symbols); err != nil {
			return fmt.Errorf("items[%d]: %w", i, err)
		}
		if item.Kind == DrawingRects {
			// Charge every rectangle, including coincident and subpixel marks.
			// The union bounds would overcharge sparse fills and miss overdraw.
			for j := 0; j < len(item.Rects); j += 4 {
				p.work += int64(math.Ceil(item.Rects[j+2])) * int64(math.Ceil(item.Rects[j+3]))
			}
			p.cost += (len(item.Rects)/4 + 31) / 32
			continue
		}
		if g := item.Grain; g != nil {
			// Account for antialiasing and a diagonal bounding box at 1x.
			p.work += int64(g.Count) * int64(math.Ceil(g.Length+g.Width+2)) * int64(math.Ceil(g.Length+g.Width+2))
			p.cost += (g.Count + 63) / 64
			continue
		}
		item.bounds = item.bounds.Intersect(image.Rect(0, 0, c.Width, c.Height))
		if item.Tint != (Color{}) {
			s := symbols[item.Symbol]
			p.work += int64(s.Width * s.Height)
		}
		passes := 1
		if item.Stroke != nil {
			passes++
		}
		if item.Pattern != "" || item.LinearGradient != nil || item.RadialGradient != nil {
			passes++
		}
		p.work += int64(item.bounds.Dx() * item.bounds.Dy() * passes)
		if item.isCircleFill() {
			commands += len(unitCircle)
		} else {
			commands += len(item.outline)
		}
	}
	p.cost += len(c.Items) + commands/32
	return nil
}

// Reject incompatible geometry rather than silently dropping a paint or transform.
func (a *DrawingItem) prepare(symbols map[string]*DrawingCanvas) error {
	if a.LinearGradient != nil || a.RadialGradient != nil {
		if err := a.validateGradient(); err != nil {
			return err
		}
	}
	if err := a.Fill.validate(); err != nil {
		return err
	}
	if err := a.Tint.validate(); err != nil {
		return err
	}
	if a.Pattern != "" && symbols[a.Pattern] == nil {
		return fmt.Errorf("unknown pattern %q", a.Pattern)
	}
	for _, v := range [...]float64{a.X, a.Y, a.Radius, a.RadiusX, a.RadiusY, a.Rotate, a.Scale, a.Start, a.Sweep} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("non-finite drawing property")
		}
	}
	if math.Abs(a.X) > 4096 || math.Abs(a.Y) > 4096 {
		return fmt.Errorf("invalid drawing position")
	}
	if a.Kind != DrawingPath && a.Path != nil || a.Kind != DrawingCircle && a.Kind != DrawingArc && a.Radius != 0 ||
		a.Kind != DrawingEllipse && (a.RadiusX != 0 || a.RadiusY != 0) || a.Kind != DrawingArc && (a.Start != 0 || a.Sweep != 0) {
		return fmt.Errorf("unexpected geometry for %q", a.Kind)
	}
	if a.Kind == DrawingRects || a.Rects != nil {
		if a.Kind != DrawingRects || len(a.Rects) == 0 || len(a.Rects) > 4*maxDrawingRects || len(a.Rects)%4 != 0 || a.Grain != nil || a.X != 0 || a.Y != 0 || a.Pattern != "" || a.Stroke != nil || a.Symbol != "" || a.Rotate != 0 || a.Scale != 0 || a.Tint != (Color{}) {
			return fmt.Errorf("rects requires x, y, width, height groups and optional fill only")
		}
		for j := 0; j < len(a.Rects); j += 4 {
			v := a.Rects[j : j+4]
			if !(math.Abs(v[0]) <= 4096 && math.Abs(v[1]) <= 4096 && v[2] > 0 && v[2] <= 4096 && v[3] > 0 && v[3] <= 4096) {
				return fmt.Errorf("invalid rectangle %d", j/4)
			}
		}
		return nil
	}
	if a.Kind == DrawingGrain || a.Grain != nil {
		g := a.Grain
		if a.Kind != DrawingGrain || g == nil || a.X != 0 || a.Y != 0 || a.Pattern != "" || a.Stroke != nil || a.Symbol != "" || a.Rotate != 0 || a.Scale != 0 || a.Tint != (Color{}) {
			return fmt.Errorf("grain requires grain geometry and optional fill only")
		}
		if !(g.Count >= 1 && g.Count <= maxGrains && g.Width > 0 && g.Width <= 16 && g.Length >= 0 && g.Length <= 32 && math.Abs(g.Angle) <= 360 && g.Spread >= 0 && g.Spread <= 180) {
			return fmt.Errorf("invalid grain dimensions, angle or count")
		}
		return nil
	}
	if a.Kind == DrawingUse {
		s := symbols[a.Symbol]
		if s == nil {
			return fmt.Errorf("unknown symbol %q", a.Symbol)
		}
		if a.scale() < 1.0/64 || a.scale() > 16 || math.Abs(a.Rotate) > 36000 {
			return fmt.Errorf("invalid symbol transform")
		}
		if a.Fill != (Color{}) || a.Stroke != nil || a.Pattern != "" {
			return fmt.Errorf("invalid symbol instance %q", a.Symbol)
		}
		w, h := float64(s.Width)*a.scale(), float64(s.Height)*a.scale()
		sin, cos := math.Sincos(a.Rotate * math.Pi / 180)
		rx, ry := (math.Abs(w*cos)+math.Abs(h*sin))/2, (math.Abs(w*sin)+math.Abs(h*cos))/2
		a.bounds = drawingBounds(a.X+w/2-rx, a.Y+h/2-ry, a.X+w/2+rx, a.Y+h/2+ry)
		return nil
	}
	if a.Symbol != "" || a.Rotate != 0 || a.Scale != 0 || a.Tint != (Color{}) {
		return fmt.Errorf("instance properties require use")
	}
	pad := 0.0
	if s := a.Stroke; s != nil {
		if err := s.Color.validate(); err != nil {
			return err
		}
		validCap := s.Cap == "" || s.Cap == CapButt || s.Cap == CapRound || s.Cap == CapSquare
		validJoin := s.Join == "" || s.Join == JoinMiter || s.Join == JoinBevel || s.Join == JoinRound
		if !(s.Width > 0 && s.Width <= 256 && validCap && validJoin) {
			return fmt.Errorf("invalid stroke")
		}
		pad = s.Width
		if s.Join == JoinMiter || s.Join == "" {
			pad *= 2
		}
	}
	switch a.Kind {
	case DrawingPath:
		if a.X != 0 || a.Y != 0 {
			return fmt.Errorf("path uses absolute coordinates")
		}
		if err := validateCommands(a.Path, maxDrawingCommands, 4096); err != nil {
			return err
		}
		a.outline = a.Path
	case DrawingCircle, DrawingEllipse, DrawingArc:
		rx, ry, start, sweep := a.Radius, a.Radius, 0., 360.
		if a.Kind == DrawingEllipse {
			rx, ry = a.RadiusX, a.RadiusY
		}
		if a.Kind == DrawingArc {
			start, sweep = a.Start, a.Sweep
		}
		if min(rx, ry) <= 0 || max(rx, ry) > 2048 || sweep == 0 || math.Abs(sweep) > 360 || math.Abs(start) > 36000 {
			return fmt.Errorf("invalid radius or arc angles")
		}
		if a.isCircleFill() {
			// The four quarter-circle cubics have the same hull as the disk.
			a.bounds = drawingBounds(a.X-rx, a.Y-ry, a.X+rx, a.Y+ry)
			return nil
		}
		a.outline = ellipseOutline(a.X, a.Y, rx, ry, start, sweep)
	default:
		return fmt.Errorf("unknown drawing kind %q", a.Kind)
	}
	a.bounds = outlineBounds(a.outline, 1, 1, pad)
	return nil
}

// Quadratic and cubic curves stay inside the hull of their control points.
func outlineBounds(outline []PathCommand, sx, sy, pad float64) image.Rectangle {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range outline {
		for j := 0; j < len(c.Values); j += 2 {
			x, y := c.Values[j], c.Values[j+1]
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
		}
	}
	return drawingBounds(x0*sx-pad, y0*sy-pad, x1*sx+pad, y1*sy+pad)
}

func (a *DrawingItem) scale() float64 {
	if a.Scale == 0 {
		return 1
	}
	return a.Scale
}

func drawingBounds(x0, y0, x1, y1 float64) image.Rectangle {
	return image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1)))
}

// Split at most every quarter turn so a full ellipse takes four cubics.
func ellipseOutline(x, y, rx, ry, start, sweep float64) []PathCommand {
	n := max(1, int(math.Ceil(math.Abs(sweep)/90)))
	step := sweep * math.Pi / (180 * float64(n))
	k := 4.0 / 3 * math.Tan(step/4)
	angle := start * math.Pi / 180
	s, c := math.Sincos(angle)
	path := make([]PathCommand, 1, n+2)
	path[0] = PathCommand{Op: PathMove, Values: []float64{x + rx*c, y + ry*s}}
	for i := 0; i < n; i++ {
		angle += step
		ns, nc := math.Sincos(angle)
		path = append(path, PathCommand{Op: PathCubic, Values: []float64{x + rx*(c-k*s), y + ry*(s+k*c), x + rx*(nc+k*ns), y + ry*(ns-k*nc), x + rx*nc, y + ry*ns}})
		s, c = ns, nc
	}
	if math.Abs(sweep) == 360 {
		path = append(path, PathCommand{Op: PathClose})
	}
	return path
}
