package window

import (
	"fmt"
	stdimage "image"
	"math"
	"unicode/utf8"
)

// SoftwareRenderer is a deterministic retained RGBA target for damage correctness tests.
// It intentionally approximates platform text antialiasing while preserving command geometry,
// clipping, alpha compositing, and partial-frame retention.
type SoftwareRenderer struct {
	pixels             *stdimage.RGBA
	transform, inverse AffineTransform
	transformed        bool
	invertible         bool
	clipPolygon        []Point
}

// NewSoftwareRenderer creates one persistent reference surface.
func NewSoftwareRenderer(width, height int) (*SoftwareRenderer, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("software renderer dimensions are invalid: %dx%d", width, height)
	}
	return &SoftwareRenderer{pixels: stdimage.NewRGBA(stdimage.Rect(0, 0, width, height))}, nil
}

// RGBA returns a detached snapshot of the current retained surface.
func (r *SoftwareRenderer) RGBA() *stdimage.RGBA {
	if r == nil || r.pixels == nil {
		return nil
	}
	clone := stdimage.NewRGBA(r.pixels.Bounds())
	copy(clone.Pix, r.pixels.Pix)
	return clone
}

// Render applies a full or damage-scoped display list to the retained surface.
func (r *SoftwareRenderer) Render(displayList *DisplayList) error {
	if r == nil || r.pixels == nil {
		return fmt.Errorf("software renderer is not initialized")
	}
	if displayList == nil {
		return fmt.Errorf("display list is nil")
	}
	r.transform, r.inverse, r.invertible = IdentityTransform(), IdentityTransform(), true
	r.clipPolygon = nil
	r.transformed = false
	surface := Rect{Width: float32(r.pixels.Bounds().Dx()), Height: float32(r.pixels.Bounds().Dy())}
	damage := displayList.damage
	if damage.Width <= 0 || damage.Height <= 0 {
		damage = surface
	} else {
		damage = intersectRects(surface, damage)
	}
	r.clear(damage, displayList.clearColor)
	var clip *Rect
	var renderErr error
	var fadeLayers []*stdimage.RGBA
	displayList.forEachCommand(func(command displayCommand) bool {
		r.transform, r.inverse, r.invertible = IdentityTransform(), IdentityTransform(), true
		r.transformed = command.transformed && command.transform != IdentityTransform()
		if command.transformed {
			if !command.transform.Finite() {
				renderErr = fmt.Errorf("nonfinite drawing transform")
				return false
			}
			r.transform = command.transform
			r.inverse, r.invertible = command.transform.Inverse()
		}
		switch command.kind {
		case displayCommandBeginEdgeFade, displayCommandBeginOpacity:
			fadeLayers = append(fadeLayers, r.pixels)
			r.pixels = stdimage.NewRGBA(r.pixels.Bounds())
		case displayCommandEndEdgeFade, displayCommandEndOpacity:
			if len(fadeLayers) == 0 {
				renderErr = fmt.Errorf("unbalanced display-list composite layer")
				return false
			}
			layer := r.pixels
			r.pixels = fadeLayers[len(fadeLayers)-1]
			fadeLayers = fadeLayers[:len(fadeLayers)-1]
			r.forEachPixel(command.rect, damage, clip, func(_, y float32, offset int) {
				alpha := float32(1)
				if command.radius > 0 {
					alpha = min(alpha, (y-command.rect.Y)/command.radius)
				}
				if command.stroke > 0 {
					alpha = min(alpha, (command.rect.Y+command.rect.Height-y)/command.stroke)
				}
				alpha = max(float32(0), alpha)
				if command.kind == displayCommandEndOpacity {
					alpha = command.opacity
				}
				r.blendPremultiplied(offset, byte(float32(layer.Pix[offset])*alpha), byte(float32(layer.Pix[offset+1])*alpha), byte(float32(layer.Pix[offset+2])*alpha), byte(float32(layer.Pix[offset+3])*alpha))
			})
		case displayCommandSetClipRect:
			value := command.rect
			clip = &value
			r.clipPolygon = command.points
		case displayCommandClearClip:
			clip = nil
			r.clipPolygon = nil
		case displayCommandFillRoundedRect:
			r.fillRoundedRect(command.rect, command.radius, command.color, damage, clip)
		case displayCommandStrokeRoundedRect:
			r.strokeRoundedRect(command.rect, command.radius, command.stroke, command.color, damage, clip)
		case displayCommandFillConvexPolygon:
			r.fillConvexPolygon(command.points, command.rect, command.color, damage, clip)
		case displayCommandFillPolygon:
			r.fillPolygon(command.points, command.rect, command.color, damage, clip)
		case displayCommandDrawText:
			r.drawReferenceText(command, damage, clip)
		case displayCommandDrawImage:
			r.drawImage(command, damage, clip)
		case displayCommandBeginEmbeddedSurfaceOverlay:
			// Native composition surfaces are not part of deterministic software output.
		case displayCommandFloatingMaterial:
			// Stand in for the native or renderer-blurred material with the same tint
			// and hairline, so reference output stays comparable without a GPU blur.
			r.fillRoundedRect(command.rect, command.radius, command.color, damage, clip)
			r.strokeRoundedRect(command.rect, command.radius, 1, command.edge, damage, clip)
		default:
			renderErr = fmt.Errorf("unsupported display command kind %d", command.kind)
			return false
		}
		return true
	})
	if len(fadeLayers) > 0 {
		r.pixels = fadeLayers[0]
		if renderErr == nil {
			renderErr = fmt.Errorf("unclosed display-list composite layer")
		}
	}
	return renderErr
}

func (r *SoftwareRenderer) fill(rect Rect, color Color, clip *Rect) {
	r.forEachPixel(rect, Rect{Width: float32(r.pixels.Bounds().Dx()), Height: float32(r.pixels.Bounds().Dy())}, clip, func(_, _ float32, offset int) {
		r.blendColor(offset, color)
	})
}

func (r *SoftwareRenderer) clear(rect Rect, color Color) {
	alpha := uint32(color.A)
	red := byte(uint32(color.R) * alpha / 255)
	green := byte(uint32(color.G) * alpha / 255)
	blue := byte(uint32(color.B) * alpha / 255)
	r.forEachPixel(rect, Rect{Width: float32(r.pixels.Bounds().Dx()), Height: float32(r.pixels.Bounds().Dy())}, nil, func(_, _ float32, offset int) {
		r.pixels.Pix[offset] = red
		r.pixels.Pix[offset+1] = green
		r.pixels.Pix[offset+2] = blue
		r.pixels.Pix[offset+3] = color.A
	})
}

func (r *SoftwareRenderer) fillRoundedRect(rect Rect, radius float32, color Color, damage Rect, clip *Rect) {
	radius = min(max(float32(0), radius), min(rect.Width, rect.Height)/2)
	r.forEachPixel(rect, damage, clip, func(x, y float32, offset int) {
		if pointInRoundedRect(x, y, rect, radius) {
			r.blendColor(offset, color)
		}
	})
}

func (r *SoftwareRenderer) strokeRoundedRect(rect Rect, radius, width float32, color Color, damage Rect, clip *Rect) {
	inner := Rect{X: rect.X + width, Y: rect.Y + width, Width: rect.Width - 2*width, Height: rect.Height - 2*width}
	outerRadius := min(max(float32(0), radius), min(rect.Width, rect.Height)/2)
	innerRadius := max(float32(0), outerRadius-width)
	r.forEachPixel(rect, damage, clip, func(x, y float32, offset int) {
		if pointInRoundedRect(x, y, rect, outerRadius) && (inner.Width <= 0 || inner.Height <= 0 || !pointInRoundedRect(x, y, inner, innerRadius)) {
			r.blendColor(offset, color)
		}
	})
}

func (r *SoftwareRenderer) fillConvexPolygon(points []Point, bounds Rect, color Color, damage Rect, clip *Rect) {
	r.forEachPixel(bounds, damage, clip, func(x, y float32, offset int) {
		if pointInConvexPolygon(x, y, points) {
			r.blendColor(offset, color)
		}
	})
}

func (r *SoftwareRenderer) fillPolygon(points []Point, bounds Rect, color Color, damage Rect, clip *Rect) {
	r.forEachPixel(bounds, damage, clip, func(x, y float32, offset int) {
		if pointInPolygon(x, y, points) {
			r.blendColor(offset, color)
		}
	})
}

// drawReferenceText uses deterministic bars instead of platform glyph rasterization.
func (r *SoftwareRenderer) drawReferenceText(command displayCommand, damage Rect, clip *Rect) {
	count := utf8.RuneCountInString(command.text)
	if count == 0 {
		return
	}
	barWidth := min(command.rect.Width/float32(count), max(float32(1), command.style.Size*0.5))
	if command.style.CellWidth > 0 {
		// Fixed-pitch runs advance one cell per rune and leave blanks empty, like a terminal grid.
		barWidth = command.style.CellWidth
	}
	barHeight := min(command.rect.Height, max(float32(1), command.style.Size*0.75))
	index := 0
	for _, glyph := range command.text {
		if command.style.CellWidth > 0 && glyph == ' ' {
			index++
			continue
		}
		bar := Rect{X: command.rect.X + float32(index)*barWidth, Y: command.rect.Y + (command.rect.Height-barHeight)/2, Width: max(float32(1), barWidth-1), Height: barHeight}
		r.fillRoundedRect(bar, 0, command.color, damage, clip)
		index++
	}
}

func (r *SoftwareRenderer) drawImage(command displayCommand, damage Rect, clip *Rect) {
	region := command.sourceRect()
	bounds := rotatedRectBounds(command.rect, command.rotation)
	centerX := command.rect.X + command.rect.Width/2
	centerY := command.rect.Y + command.rect.Height/2
	sine := float32(math.Sin(float64(-command.rotation)))
	cosine := float32(math.Cos(float64(-command.rotation)))
	r.forEachPixel(bounds, damage, clip, func(x, y float32, offset int) {
		deltaX := x - centerX
		deltaY := y - centerY
		localX := deltaX*cosine - deltaY*sine + command.rect.Width/2
		localY := deltaX*sine + deltaY*cosine + command.rect.Height/2
		localRect := Rect{Width: command.rect.Width, Height: command.rect.Height}
		if !pointInRoundedRect(localX, localY, localRect, command.radius) {
			return
		}
		sourceX := min(command.image.Width-1, max(0, int(region.X+localX/command.rect.Width*region.Width)))
		sourceY := min(command.image.Height-1, max(0, int(region.Y+localY/command.rect.Height*region.Height)))
		source := command.image.RGBAAt(sourceX, sourceY)
		r.blendPremultiplied(offset, source.R, source.G, source.B, source.A)
	})
}

func (r *SoftwareRenderer) forEachPixel(bounds, damage Rect, clip *Rect, visit func(x, y float32, offset int)) {
	localBounds := bounds
	if r.transformed {
		if !r.invertible {
			return
		}
		bounds = r.transform.Bounds(bounds)
	}
	bounds = intersectRects(bounds, damage)
	if clip != nil {
		bounds = intersectRects(bounds, *clip)
	}
	left := max(0, int(math.Floor(float64(bounds.X))))
	top := max(0, int(math.Floor(float64(bounds.Y))))
	right := min(r.pixels.Bounds().Dx(), int(math.Ceil(float64(bounds.X+bounds.Width))))
	bottom := min(r.pixels.Bounds().Dy(), int(math.Ceil(float64(bounds.Y+bounds.Height))))
	for y := top; y < bottom; y++ {
		for x := left; x < right; x++ {
			point := Point{X: float32(x) + 0.5, Y: float32(y) + 0.5}
			if len(r.clipPolygon) > 0 && !pointInConvexPolygon(point.X, point.Y, r.clipPolygon) {
				continue
			}
			local := point
			if r.transformed {
				local = r.inverse.Point(point)
				if local.X < localBounds.X || local.Y < localBounds.Y || local.X >= localBounds.X+localBounds.Width || local.Y >= localBounds.Y+localBounds.Height {
					continue
				}
			}
			visit(local.X, local.Y, y*r.pixels.Stride+x*4)
		}
	}
}

func (r *SoftwareRenderer) blendColor(offset int, color Color) {
	alpha := uint32(color.A)
	r.blendPremultiplied(offset, byte(uint32(color.R)*alpha/255), byte(uint32(color.G)*alpha/255), byte(uint32(color.B)*alpha/255), color.A)
}

func (r *SoftwareRenderer) blendPremultiplied(offset int, red, green, blue, alpha byte) {
	inverse := uint32(255 - alpha)
	r.pixels.Pix[offset] = byte(min(uint32(255), uint32(red)+uint32(r.pixels.Pix[offset])*inverse/255))
	r.pixels.Pix[offset+1] = byte(min(uint32(255), uint32(green)+uint32(r.pixels.Pix[offset+1])*inverse/255))
	r.pixels.Pix[offset+2] = byte(min(uint32(255), uint32(blue)+uint32(r.pixels.Pix[offset+2])*inverse/255))
	r.pixels.Pix[offset+3] = byte(min(uint32(255), uint32(alpha)+uint32(r.pixels.Pix[offset+3])*inverse/255))
}

func pointInRoundedRect(x, y float32, rect Rect, radius float32) bool {
	if x < rect.X || y < rect.Y || x >= rect.X+rect.Width || y >= rect.Y+rect.Height {
		return false
	}
	if radius <= 0 || (x >= rect.X+radius && x < rect.X+rect.Width-radius) || (y >= rect.Y+radius && y < rect.Y+rect.Height-radius) {
		return true
	}
	centerX := rect.X + radius
	if x >= rect.X+rect.Width-radius {
		centerX = rect.X + rect.Width - radius
	}
	centerY := rect.Y + radius
	if y >= rect.Y+rect.Height-radius {
		centerY = rect.Y + rect.Height - radius
	}
	deltaX := x - centerX
	deltaY := y - centerY
	return deltaX*deltaX+deltaY*deltaY <= radius*radius
}

func pointInConvexPolygon(x, y float32, points []Point) bool {
	direction := float32(0)
	for index, current := range points {
		next := points[(index+1)%len(points)]
		cross := (next.X-current.X)*(y-current.Y) - (next.Y-current.Y)*(x-current.X)
		if cross == 0 {
			continue
		}
		if direction != 0 && direction*cross < 0 {
			return false
		}
		direction = cross
	}
	return true
}

// pointInPolygon tests containment with the non-zero winding rule to match native path fills.
func pointInPolygon(x, y float32, points []Point) bool {
	winding := 0
	for index, current := range points {
		next := points[(index+1)%len(points)]
		if current.Y <= y {
			if next.Y > y && (next.X-current.X)*(y-current.Y)-(x-current.X)*(next.Y-current.Y) > 0 {
				winding++
			}
		} else if next.Y <= y && (next.X-current.X)*(y-current.Y)-(x-current.X)*(next.Y-current.Y) < 0 {
			winding--
		}
	}
	return winding != 0
}
