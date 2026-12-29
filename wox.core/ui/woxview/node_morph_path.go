package woxview

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// PathCommand is a normalized SVG-style path segment. Coordinates are relative to a 1x1 view box.
type PathCommand struct {
	Op     PathOp    `json:"op"`
	Values []float64 `json:"values,omitempty"`
}

type PathOp string

const (
	PathMove  PathOp = "M"
	PathLine  PathOp = "L"
	PathQuad  PathOp = "Q"
	PathCubic PathOp = "C"
	PathClose PathOp = "Z"
)

func (PathOp) enumValues() []string { return []string{"M", "L", "Q", "C", "Z"} }

// Match the largest backing grid used by filledPath.
const morphBoundsScale = 1024

// MorphPathProps interpolates compatible vector outlines using the shared animation clock.
type MorphPathProps struct {
	Styled
	Keyframes  []MorphPathKeyframe `json:"keyframes"`
	Progress   float32             `json:"progress,omitempty"`
	Duration   *int                `json:"duration,omitempty"`
	Curve      TransitionCurve     `json:"curve,omitempty"`
	digest     [32]byte
	inkBounds  image.Rectangle
	decoration bool
	morphTrack
}

// An animated outline and a bending spine share the same time interpolation.
// Adjacent segments share a single row of values and slopes at each keyframe.
type morphTrack struct {
	segments         []morphSegment
	timelineProgress bool
}

// MorphPathKeyframe is an outline at a normalized point on the shared timeline.
type MorphPathKeyframe struct {
	At   float64       `json:"at"`
	Path []PathCommand `json:"path"`
}

type morphKnot struct {
	value, slope float64
}

type morphSegment struct {
	start, end float64
	from, to   []morphKnot
}

// PathProps is a single filled outline with no interpolation state.
type PathProps struct {
	Styled
	Path   []PathCommand `json:"path"`
	digest [32]byte
}

func (p *PathProps) prepare() error {
	if err := p.Style.validate(); err != nil {
		return err
	}
	if err := validateOutline(p.Path); err != nil {
		return err
	}
	encoded, _ := json.Marshal(p.Path)
	p.digest = sha256.Sum256(encoded)
	return nil
}

// Static and interpolated outlines use the same command grammar.
func validateOutline(first []PathCommand) error {
	return validateCommands(first, 128, 4)
}

// Drawing coordinates use logical units while standalone paths use a normalized box.
func validateCommands(first []PathCommand, limit int, extent float64) error {
	if len(first) == 0 || len(first) > limit || first[0].Op != PathMove {
		return fmt.Errorf("path requires outlines of 1 to %d commands starting with M", limit)
	}
	open := false
	for i, a := range first {
		count := 0
		ok := true
		switch a.Op {
		case PathMove, PathLine:
			count = 2
		case PathQuad:
			count = 4
		case PathCubic:
			count = 6
		case PathClose:
		default:
			ok = false
		}
		if !ok || len(a.Values) != count {
			return fmt.Errorf("path command %d has invalid operation or coordinates", i)
		}
		for _, value := range a.Values {
			if math.IsNaN(value) || math.Abs(value) > extent {
				return fmt.Errorf("path coordinates must be between -%g and %g", extent, extent)
			}
		}
		if a.Op == PathMove {
			open = true
		} else if !open {
			return fmt.Errorf("path command %d requires an open subpath", i)
		} else if a.Op == PathClose {
			open = false
		}
	}
	return nil
}

func (p *MorphPathProps) prepare() error {
	if err := p.Style.validate(); err != nil {
		return err
	}
	if p.Duration != nil && (*p.Duration < 0 || *p.Duration > 60000) {
		return fmt.Errorf("morph-path duration must be between 0 and 60000 milliseconds")
	}
	if p.Curve != "" && p.Curve != TransitionLinear && p.Curve != TransitionEaseInOut && p.Curve != TransitionEaseOutBack {
		return fmt.Errorf("unknown morph-path curve %q", p.Curve)
	}
	if err := p.prepareTrack(NodeMorphPath, p.Keyframes, p.Progress, p.Timeline); err != nil {
		return err
	}
	// Passive animation keys its latest pose by track identity. Static and
	// producer-owned paths still share images by geometry across parses.
	if !p.decoration || !p.timelineProgress {
		encoded, _ := json.Marshal(p.Keyframes)
		p.digest = sha256.Sum256(encoded)
	}
	if p.timelineProgress {
		// Monotone coordinates stay within the keyframe hull. Pad it so
		// Rectangle.Union also includes poses collapsed to a line or point.
		p.inkBounds = image.Rectangle{}
		for _, k := range p.Keyframes {
			p.inkBounds = p.inkBounds.Union(outlineBounds(k.Path, morphBoundsScale, morphBoundsScale, 1))
		}
	}
	return nil
}

// prepareTrack validates matching poses and packs their monotone cubic interpolation data.
func (p *morphTrack) prepareTrack(kind NodeType, frames []MorphPathKeyframe, progress float32, timeline *Timeline) error {
	if len(frames) < 2 || len(frames) > 18 || frames[0].At != 0 || frames[len(frames)-1].At != 1 {
		return fmt.Errorf("%s requires 2 to 18 keyframes spanning 0 to 1", kind)
	}
	first := frames[0].Path
	if err := validateOutline(first); err != nil {
		return err
	}
	previous := -1.0
	for i, frame := range frames {
		// Progress is float32; closer positions can be indistinguishable or make slopes overflow.
		if math.IsNaN(frame.At) || (i > 0 && frame.At-previous < 1e-7) || frame.At > 1 || len(frame.Path) != len(first) {
			return fmt.Errorf("%s keyframes require increasing positions at least 1e-7 apart and matching paths", kind)
		}
		previous = frame.At
		for i, command := range frame.Path {
			if command.Op != first[i].Op || len(command.Values) != len(first[i].Values) {
				return fmt.Errorf("%s keyframe command %d has mismatched operation or coordinates", kind, i)
			}
			for _, value := range command.Values {
				if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 4 {
					return fmt.Errorf("%s coordinates must be between -4 and 4", kind)
				}
			}
		}
	}
	if math.IsNaN(float64(progress)) || progress < 0 || progress > 1 {
		return fmt.Errorf("%s progress must be between 0 and 1", kind)
	}
	p.timelineProgress = false
	if timeline != nil {
		for _, frame := range timeline.Keyframes {
			if frame.Progress != nil {
				p.timelineProgress = true
				break
			}
		}
	}
	count := len(frames)
	slope := func(i, command, coordinate int) float64 {
		value := func(j int) float64 { return frames[j].Path[command].Values[coordinate] }
		if count == 2 {
			return value(1) - value(0)
		}
		if i == 0 || i == count-1 {
			return 0
		}
		a, b, c := frames[i-1], frames[i], frames[i+1]
		left, right := (value(i)-value(i-1))/(b.At-a.At), (value(i+1)-value(i))/(c.At-b.At)
		if left*right <= 0 {
			return 0
		}
		w1, w2 := 2*(c.At-b.At)+(b.At-a.At), (c.At-b.At)+2*(b.At-a.At)
		return (w1 + w2) / (w1/left + w2/right)
	}
	// Store only authored coordinates. A line uses one pair, a cubic three,
	// and a close command needs no storage.
	width := 0
	for _, item := range first {
		width += len(item.Values)
	}
	knots := make([]morphKnot, count*width)
	p.segments = make([]morphSegment, count-1)
	for i, frame := range frames {
		row := knots[i*width : (i+1)*width]
		offset := 0
		for command, item := range frame.Path {
			for j, value := range item.Values {
				row[offset] = morphKnot{value, slope(i, command, j)}
				offset++
			}
		}
		if i > 0 {
			p.segments[i-1] = morphSegment{start: frames[i-1].At, end: frame.At, from: knots[(i-1)*width : i*width], to: row}
		}
	}
	return nil
}

func (p *morphTrack) segmentAt(progress float64) (*morphSegment, float64) {
	index := 0
	for index < len(p.segments)-1 && progress > p.segments[index].end {
		index++
	}
	segment := &p.segments[index]
	return segment, (progress - segment.start) / (segment.end - segment.start)
}

// Evaluate the cubic from its shared endpoints without storing four coefficients per span.
func (s *morphSegment) coordinate(index int, t float64) float64 {
	a, b := s.from[index], s.to[index]
	h := s.end - s.start
	m0, m1 := h*a.slope, h*b.slope
	c3 := 2*a.value - 2*b.value + m0 + m1
	c2 := -3*a.value + 3*b.value - 2*m0 - m1
	return ((c3*t+c2)*t+m0)*t + a.value
}

func buildPath(b *builder, node *Node, _ string) widget.Widget {
	p := node.Props.(*PathProps)
	return b.filledPath(p.Style, p.Path, p.digest, nil, 0)
}

// The timeline has already interpolated progress. Only producer-driven
// target changes need the retained widget's transition.
func buildMorphPath(b *builder, node *Node, id string) widget.Widget {
	p := node.Props.(*MorphPathProps)
	draw := func(value float32) widget.Widget {
		value = max(float32(0), min(float32(1), value))
		return b.filledPath(p.Style, p.Keyframes[0].Path, p.digest, p, value)
	}
	if b.sampling != nil || p.timelineProgress {
		return draw(p.Progress)
	}
	duration, curve := (Transition{Duration: p.Duration, Curve: p.Curve}).timing()
	return widget.AnimatedFloat{Key: widget.Key(fmt.Sprintf("%p/%s/morph-path", b.view, id)), Target: p.Progress, Duration: duration, Curve: curve, Builder: draw}
}

// Resolve the same layout and color for retained outlines and raster playback.
func (b *builder) filledPath(source Style, path []PathCommand, digest [32]byte, morph *MorphPathProps, value float32) widget.Widget {
	style := source.resolve(b.theme())
	width, height := style.Width, style.Height
	if width <= 0 {
		width = 24
	}
	if height <= 0 {
		height = width
	}
	paint := style.Color.resolve(b.theme(), b.theme().Text)
	animated := morph != nil && morph.timelineProgress
	if b.sampling != nil && b.sampling.layers != nil && (animated || morph == nil && b.sampling.vectorPaths) {
		if animated && b.sampling.bitmapLayers {
			return style.wrapOuter(b.theme(), widget.Painter{Width: width, Height: height, Paint: func(list *ui.DisplayList, rect ui.Rect) {
				b.recordBitmapMorph(list, rect, paint, morph)
			}})
		}
		// Record normalized outlines at the measured size. Only a morph
		// consumes progress from the enclosing animation.
		record := b.sampling.layers.FillPath
		if morph != nil {
			// Recording a single raster pose would also freeze a cubic
			// morph. Fall back to sampling the entire scene instead.
			if len(morph.Keyframes) != 2 {
				b.sampling.layers.Reject()
				return widget.Container{Width: width, Height: height}
			}
			record = b.sampling.layers.Morph
		}
		elements := make([]ui.LayerPathElement, len(path))
		for i, c := range path {
			e := &elements[i]
			e.Op = ui.LayerPathOp(c.Op[0])
			for j, v := range c.Values {
				e.From[j] = float32(v)
				if morph != nil {
					e.To[j] = float32(morph.Keyframes[1].Path[i].Values[j])
				}
			}
		}
		return style.wrapOuter(b.theme(), widget.Painter{Width: width, Height: height, Paint: func(list *ui.DisplayList, rect ui.Rect) {
			record(list, rect, paint, elements)
		}})
	}
	// Long, shallow outlines otherwise reserve a square the size of their
	// longest edge. Keep the sampling bounds on each axis independently.
	grid := pathGrid(width, height)
	if animated && b.sampling != nil {
		crop := morph.rasterBounds(grid)
		painter := b.morphPainter(width, height, grid, crop, value, func(progress float32) *ui.Image {
			return b.pathImage(grid, crop, paint, path, digest, morph, progress)
		})
		return style.wrapOuter(b.theme(), painter)
	}
	resource := b.pathImage(grid, image.Rectangle{Max: grid}, paint, path, digest, morph, value)
	if resource == nil {
		return widget.Container{Width: width, Height: height}
	}
	return style.wrapOuter(b.theme(), widget.Image{Source: resource, Width: width, Height: height, Fit: widget.ImageFitFill})
}

func pathGrid(width, height float32) image.Point {
	pixels := func(v float32) int { return max(32, int(math.Ceil(float64(min(v, 512)*2)))) }
	return image.Pt(pixels(width), pixels(height))
}

// Hidden timelines still advance. Defer pixel work until ancestor transforms,
// opacity and the clip are known, both for single paths and shared rasters.
func (b *builder) morphPainter(width, height float32, grid image.Point, crop image.Rectangle, value float32, render func(float32) *ui.Image) widget.Painter {
	return widget.Painter{Width: width, Height: height, Paint: func(list *ui.DisplayList, rect ui.Rect) {
		if crop.Empty() {
			return
		}
		if crop != (image.Rectangle{Max: grid}) {
			sx, sy := rect.Width/float32(grid.X), rect.Height/float32(grid.Y)
			rect.X += float32(crop.Min.X) * sx
			rect.Y += float32(crop.Min.Y) * sy
			rect.Width = float32(crop.Dx()) * sx
			rect.Height = float32(crop.Dy()) * sy
		}
		if clip, ok := list.ClipRect(); ok {
			if max(clip.X, rect.X) >= min(clip.X+clip.Width, rect.X+rect.Width) ||
				max(clip.Y, rect.Y) >= min(clip.Y+clip.Height, rect.Y+rect.Height) {
				return
			}
		}
		progress := value
		if b.sampling.layout != nil {
			progress = max(float32(0), min(float32(1), b.morphProgress))
		}
		list.DrawImage(render(progress), rect)
	}}
}

// Leave two texels for filtering. Only move the image edges for substantial
// savings, since the native renderer can snap them to display pixels.
func (p *MorphPathProps) rasterBounds(grid image.Point) image.Rectangle {
	b := p.inkBounds
	sx, sy := float64(grid.X)/morphBoundsScale, float64(grid.Y)/morphBoundsScale
	full := image.Rectangle{Max: grid}
	crop := drawingBounds(float64(b.Min.X)*sx-2, float64(b.Min.Y)*sy-2, float64(b.Max.X)*sx+2, float64(b.Max.Y)*sy+2)
	// Four texels on the 2x grid span whole display pixels at 1x and 1.5x.
	// Round outwards before clipping so an edge pose never loses coverage.
	crop.Min = image.Pt(crop.Min.X&^3, crop.Min.Y&^3)
	crop.Max = image.Pt((crop.Max.X+3)&^3, (crop.Max.Y+3)&^3)
	crop = crop.Intersect(full)
	if crop.Dx()*crop.Dy()*3 > grid.X*grid.Y*2 {
		return full
	}
	return crop
}

// Keep immutable output images separate from the rasterizer's scratch space.
func (b *builder) pathImage(grid image.Point, crop image.Rectangle, paint ui.Color, path []PathCommand, digest [32]byte, morph *MorphPathProps, value float32) *ui.Image {
	var key imageCacheKey
	if morph != nil && morph.timelineProgress && b.sampling != nil {
		key.morph = &morph.segments[0]
		key.ink = paint
		key.rasterSize = grid.X<<16 | grid.Y
	} else {
		var keyData [44]byte
		copy(keyData[:32], digest[:])
		binary.LittleEndian.PutUint32(keyData[32:36], math.Float32bits(value))
		keyData[36], keyData[37], keyData[38], keyData[39] = paint.R, paint.G, paint.B, paint.A
		binary.LittleEndian.PutUint16(keyData[40:42], uint16(grid.X))
		binary.LittleEndian.PutUint16(keyData[42:44], uint16(grid.Y))
		key.digest = sha256.Sum256(keyData[:])
	}
	return b.cachedPath(key, crop, value, nil, nil, func(raster *vector.Rasterizer, pixels *image.RGBA) {
		// Translate the full grid into the cropped backing, preserving its scale.
		dst := image.Rectangle{Max: grid}.Sub(crop.Min)
		rasterizeOutline(raster, pixels, dst, paint, path, morph, value)
	})
}

// A display list may outlive the current pose. Replace its image on progress
// changes and reuse only the temporary coverage buffer.
func (b *builder) cachedPath(key imageCacheKey, crop image.Rectangle, value float32, stack *pathStackLayout, samePose func(float32) bool, draw func(*vector.Rasterizer, *image.RGBA)) *ui.Image {
	cache := &b.view.images
	entry := cache.entries[key]
	if entry != nil && key.morph != nil {
		// Subpixel motion keeps the original transient image and progress.
		// Only a held pose can enter native caches without changing older lists.
		if stack == entry.stack && entry.progress == value {
			entry.image = entry.image.ForReuse()
		} else if stack != entry.stack || samePose == nil || !samePose(entry.progress) {
			cache.discard(key, entry)
			entry = nil
		}
	}
	if entry == nil {
		bytes := crop.Dx() * crop.Dy() * 4
		if !cache.reserve(bytes) {
			return nil
		}
		pixels := image.NewRGBA(image.Rectangle{Max: crop.Size()})
		var raster *vector.Rasterizer
		if key.morph != nil && b.sampling != nil && b.sampling.morph != nil {
			scratch := b.sampling.morph
			// Only retain small fixed-point coverage buffers across paints.
			// Larger grids can also switch vector to floating-point storage.
			if bytes <= 64<<10 && crop.Dx() <= 512 && crop.Dy() <= 512 {
				scratch.used = true
				raster = &scratch.raster
			} else {
				if scratch.largeRaster == nil {
					scratch.largeRaster = new(vector.Rasterizer)
				}
				raster = scratch.largeRaster
			}
		} else {
			raster = new(vector.Rasterizer)
		}
		draw(raster, pixels)
		pack := ui.NewImageFromPackedRGBA
		if b.sampling != nil && key.morph != nil {
			pack = ui.NewSupersampledFrameRGBA
		} else if b.sampling != nil {
			pack = ui.NewSupersampledRGBA
		}
		resource, _ := pack(pixels)
		entry = &imageCacheEntry{image: resource, bytes: bytes, used: true, progress: value, stack: stack}
		cache.entries[key] = entry
	}
	if !cache.markUsed(entry) {
		return nil
	}
	return entry.image
}

// Rasterize one normalized outline into its destination. A static stack can
// share both the scratch buffer and the destination across several paths.
func rasterizeOutline(raster *vector.Rasterizer, pixels *image.RGBA, dst image.Rectangle, paint ui.Color, path []PathCommand, morph *MorphPathProps, value float32) {
	size := dst.Size()
	region := dst.Intersect(pixels.Bounds()).Sub(dst.Min)
	if morph == nil && size.X*size.Y > 4096 {
		// Stretched stacks can have hundreds of tiny details sharing the same
		// large view box. Keep the original coordinate grid but scan only the
		// control hull of this path, plus one pixel for raster rounding.
		region = outlineBounds(path, float64(size.X), float64(size.Y), 1).Intersect(region)
	}
	if region.Empty() {
		return
	}
	traceOutline(raster, region, float64(size.X), float64(size.Y), path, morph, value)
	raster.Draw(pixels, region.Add(dst.Min), image.NewUniform(color.NRGBA{R: paint.R, G: paint.G, B: paint.B, A: paint.A}), image.Point{})
}

// The destination is local to the authored grid. Fills and masks close
// each contour independently, including contours without an explicit Z.
func traceOutline(raster *vector.Rasterizer, region image.Rectangle, sx, sy float64, path []PathCommand, morph *MorphPathProps, value float32) {
	raster.Reset(region.Dx(), region.Dy())
	open := false
	var segment *morphSegment
	var t float64
	if morph != nil {
		segment, t = morph.segmentAt(float64(value))
	}
	offset := 0
	for _, command := range path {
		var v [6]float32
		for j := 0; j < len(command.Values); j += 2 {
			x, y := command.Values[j], command.Values[j+1]
			if segment != nil {
				x, y = segment.coordinate(offset, t), segment.coordinate(offset+1, t)
				offset += 2
			}
			v[j] = float32(x*sx) - float32(region.Min.X)
			v[j+1] = float32(y*sy) - float32(region.Min.Y)
		}
		switch command.Op {
		case PathMove:
			if open {
				raster.ClosePath()
			}
			raster.MoveTo(v[0], v[1])
			open = true
		case PathLine:
			raster.LineTo(v[0], v[1])
		case PathQuad:
			raster.QuadTo(v[0], v[1], v[2], v[3])
		case PathCubic:
			raster.CubeTo(v[0], v[1], v[2], v[3], v[4], v[5])
		case PathClose:
			raster.ClosePath()
			open = false
		}
	}
	if open {
		raster.ClosePath()
	}
}
