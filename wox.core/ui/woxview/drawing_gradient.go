package woxview

import (
	"fmt"
	"image"
	"image/color"
	"math"
)

// Coordinates belong to the containing canvas, including symbol-local canvases.
type LinearGradient struct {
	X1    float64        `json:"x1"`
	Y1    float64        `json:"y1"`
	X2    float64        `json:"x2"`
	Y2    float64        `json:"y2"`
	Stops []GradientStop `json:"stops"`
}

type RadialGradient struct {
	X      float64        `json:"x"`
	Y      float64        `json:"y"`
	Radius float64        `json:"radius"`
	Stops  []GradientStop `json:"stops"`
}

type GradientStop struct {
	Offset float64 `json:"offset"`
	Color  Color   `json:"color"`
}

// A single bounded ramp replaces repeated searches and token resolution per pixel.
func (a *DrawingItem) validateGradient() error {
	if a.Fill != (Color{}) || a.Pattern != "" || a.LinearGradient != nil && a.RadialGradient != nil || a.Kind == DrawingGrain || a.Kind == DrawingRects || a.Kind == DrawingUse {
		return fmt.Errorf("gradient requires a single shape fill")
	}
	var stops []GradientStop
	if g := a.LinearGradient; g != nil {
		if !(math.Abs(g.X1) <= 4096 && math.Abs(g.X2) <= 4096 && math.Abs(g.Y1) <= 4096 && math.Abs(g.Y2) <= 4096 && math.Hypot(g.X2-g.X1, g.Y2-g.Y1) >= .001) {
			return fmt.Errorf("invalid linear gradient endpoints")
		}
		stops = g.Stops
	} else {
		g := a.RadialGradient
		if !(math.Abs(g.X) <= 4096 && math.Abs(g.Y) <= 4096 && g.Radius >= .001 && g.Radius <= 4096) {
			return fmt.Errorf("invalid radial gradient")
		}
		stops = g.Stops
	}
	if len(stops) < 2 || len(stops) > 16 {
		return fmt.Errorf("gradient requires 2..16 stops")
	}
	for i, s := range stops {
		if !(s.Offset >= 0 && s.Offset <= 1) || i > 0 && s.Offset <= stops[i-1].Offset || s.Color == (Color{}) || s.Color.validate() != nil {
			return fmt.Errorf("invalid gradient stop %d", i)
		}
	}
	return nil
}

// Interpolate premultiplied colors so a transparent stop introduces no dark fringe.
func (d *drawingPainter) gradientRamp(stops []GradientStop) [512]color.RGBA {
	var ramp [512]color.RGBA
	var colors [16]color.RGBA
	for i, s := range stops {
		colors[i] = color.RGBAModel.Convert(d.paint(s.Color)).(color.RGBA)
	}
	j := 1
	for i := range ramp {
		t := float64(i) / float64(len(ramp)-1)
		for j < len(stops)-1 && t > stops[j].Offset {
			j++
		}
		f := min(1, max(0, (t-stops[j-1].Offset)/(stops[j].Offset-stops[j-1].Offset)))
		mix := func(a, b uint8) uint8 { return uint8(float64(a)*(1-f) + float64(b)*f + .5) }
		a, b := colors[j-1], colors[j]
		ramp[i] = color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), mix(a.A, b.A)}
	}
	return ramp
}

// Blend only covered pixels in the clipped hull, reusing the path mask.
func (d *drawingPainter) gradient(dst *image.RGBA, a *DrawingItem, r image.Rectangle, sx, sy float64) {
	mask := d.mask(a.outline, r, sx, sy)
	var x0, y0, dx, dy float64
	var stops []GradientStop
	if g := a.LinearGradient; g != nil {
		x0, y0 = g.X1, g.Y1
		dx, dy = g.X2-x0, g.Y2-y0
		norm := dx*dx + dy*dy
		dx, dy = dx/norm, dy/norm
		stops = g.Stops
	} else {
		g := a.RadialGradient
		x0, y0, dx = g.X, g.Y, 1/g.Radius
		stops = g.Stops
	}
	ramp := d.gradientRamp(stops)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		v := (float64(y)+.5)/sy - y0
		i := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			coverage := uint32(mask.Pix[(y-r.Min.Y)*mask.Stride+x-r.Min.X])
			if coverage != 0 {
				u := (float64(x)+.5)/sx - x0
				t := u*dx + v*dy
				if a.RadialGradient != nil {
					t = math.Sqrt(u*u+v*v) * dx
				}
				c := ramp[int(min(1, max(0, t))*float64(len(ramp)-1)+.5)]
				inv := 255 - (uint32(c.A)*coverage+127)/255
				blend := func(src, bg uint8) uint8 { return uint8((uint32(src)*coverage + uint32(bg)*inv + 127) / 255) }
				p := dst.Pix[i : i+4]
				p[0], p[1], p[2], p[3] = blend(c.R, p[0]), blend(c.G, p[1]), blend(c.B, p[2]), blend(c.A, p[3])
			}
			i += 4
		}
	}
}
