package woxview

import (
	"image"
	"image/color"
	"math"
)

// A fixed 32-bit mix keeps placement independent of frame order and DPI.
func grainRandom(n uint32) float64 {
	n ^= n >> 16
	n *= 0x7feb352d
	n ^= n >> 15
	n *= 0x846ca68b
	n ^= n >> 16
	return float64(n>>8) / 16777216
}

// Shade an antialiased capsule in its tight pixel bounds. The tile wraps on
// both axes so clipping long fibers never leaves a pale line at a repeat.
func paintGrain(dst *image.RGBA, g Grain, ink color.NRGBA, sx, sy float64) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	for i := 0; i < g.Count; i++ {
		n := g.Seed + uint32(i)*5
		x, y := grainRandom(n)*float64(w), grainRandom(n+1)*float64(h)
		sin, cos := math.Sincos((g.Angle + (grainRandom(n+2)*2-1)*g.Spread) * math.Pi / 180)
		length := g.Length * (.15 + .35*grainRandom(n+3))
		dx, dy := cos*sx*length, sin*sy*length
		r := g.Width * (sx + sy) * .25
		opacity := float64(ink.A) * (.35 + .65*grainRandom(n+4)) * min(1, 2*r)
		half := math.Max(.5, r) + .5
		rx, ry := math.Abs(dx)+half, math.Abs(dy)+half
		inv := 0.
		if length > 0 {
			inv = 1 / (dx*dx + dy*dy)
		}
		for py := int(math.Ceil(y - ry - .5)); float64(py)+.5 < y+ry; py++ {
			row := ((py%h + h) % h) * dst.Stride
			v := float64(py) + .5 - y
			for px := int(math.Ceil(x - rx - .5)); float64(px)+.5 < x+rx; px++ {
				u := float64(px) + .5 - x
				t := max(-1., min(1., (u*dx+v*dy)*inv))
				ax, ay := u-t*dx, v-t*dy
				coverage := half - math.Sqrt(ax*ax+ay*ay)
				if coverage <= 0 {
					continue
				}
				a := uint32(min(1., coverage)*opacity + .5)
				j := row + ((px%w+w)%w)*4
				pix := dst.Pix[j : j+4]
				pix[0] = byte((uint32(ink.R)*a + uint32(pix[0])*(255-a) + 127) / 255)
				pix[1] = byte((uint32(ink.G)*a + uint32(pix[1])*(255-a) + 127) / 255)
				pix[2] = byte((uint32(ink.B)*a + uint32(pix[2])*(255-a) + 127) / 255)
				pix[3] = byte(a + (uint32(pix[3])*(255-a)+127)/255)
			}
		}
	}
}
