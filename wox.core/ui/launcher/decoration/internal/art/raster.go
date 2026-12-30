// Package art rasterizes procedural artwork shared by holiday scenes.
package art

import (
	"image"
	"image/color"
	"math"
)

// Smoothstep supports both increasing and decreasing ramps.
func Smoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := min(1, max(0, (x-edge0)/(edge1-edge0)))
	return t * t * (3 - 2*t)
}

// ClampByte rounds an unbounded channel to an 8-bit value.
func ClampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// BlendOver composites straight RGB channels with a normalized source alpha.
func BlendOver(dst color.NRGBA, r, g, b, a float64) color.NRGBA {
	if a <= 0.001 {
		return dst
	}
	sa := min(1, max(0, a))
	da := float64(dst.A) / 255.0
	outA := sa + da*(1-sa)
	if outA <= 0.001 {
		return color.NRGBA{}
	}
	outR := (r*sa + float64(dst.R)*da*(1-sa)) / outA
	outG := (g*sa + float64(dst.G)*da*(1-sa)) / outA
	outB := (b*sa + float64(dst.B)*da*(1-sa)) / outA
	return color.NRGBA{
		R: ClampByte(outR),
		G: ClampByte(outG),
		B: ClampByte(outB),
		A: ClampByte(outA * 255.0),
	}
}

// SetBlendPixel clips a procedural fragment to its atlas before blending.
func SetBlendPixel(img *image.NRGBA, x, y int, r, g, b, a float64) {
	if a <= 0.001 || uint(x) >= uint(img.Rect.Dx()) || uint(y) >= uint(img.Rect.Dy()) {
		return
	}
	off := y*img.Stride + x*4
	dst := color.NRGBA{R: img.Pix[off], G: img.Pix[off+1], B: img.Pix[off+2], A: img.Pix[off+3]}
	res := BlendOver(dst, r, g, b, a)
	img.Pix[off], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = res.R, res.G, res.B, res.A
}

// SampleRidgeHeight adds deterministic detail between the supplied control points.
func SampleRidgeHeight(u float64, knots [][2]float64, jagAmp float64, seed uint64) float64 {
	if len(knots) == 0 {
		return 0
	}
	base := knots[len(knots)-1][1]
	if u <= knots[0][0] {
		base = knots[0][1]
	} else {
		for i := 1; i < len(knots); i++ {
			if u <= knots[i][0] {
				span := max(1e-6, knots[i][0]-knots[i-1][0])
				t := (u - knots[i-1][0]) / span
				base = knots[i-1][1] + (knots[i][1]-knots[i-1][1])*t
				break
			}
		}
	}

	// Two-octave piecewise-linear rock noise for natural alpine crags without smooth sine domes.
	n1Pos := u * 26.0
	n1Idx := int64(math.Floor(n1Pos))
	n1Frac := n1Pos - float64(n1Idx)
	n1 := (Noise(n1Idx, seed)-0.5)*(1-n1Frac) + (Noise(n1Idx+1, seed)-0.5)*n1Frac

	n2Pos := u * 64.0
	n2Idx := int64(math.Floor(n2Pos))
	n2Frac := n2Pos - float64(n2Idx)
	n2 := (Noise(n2Idx, seed^0x55a1)-0.5)*(1-n2Frac) + (Noise(n2Idx+1, seed^0x55a1)-0.5)*n2Frac

	return max(0, base+jagAmp*(0.72*n1+0.28*n2))
}

// Noise returns a stable sample in [0,1) for a channel and index.
func Noise(n int64, seed uint64) float64 {
	v := uint64(n)*0x9e3779b97f4a7c15 ^ seed
	v = (v ^ (v >> 30)) * 0xbf58476d1ce4e5b9
	v = (v ^ (v >> 27)) * 0x94d049bb133111eb
	v ^= v >> 31
	return float64(v>>11) / float64(uint64(1)<<53)
}
