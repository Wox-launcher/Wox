package lunarnewyear

import (
	"image"
	"math"

	"wox/ui/launcher/decoration/internal/art"
)

type vec2 struct {
	x, y float64
}

type rgbaCol struct {
	r, g, b, a float64
}

type vecCanvas struct {
	img *image.NRGBA
	w   int
	h   int
	sd  float64 // pixels per logical unit (scale * density)
	ox  int     // pixel x-offset for atlas tiles
	oy  int     // pixel y-offset for atlas tiles
}

func newVecCanvas(img *image.NRGBA, sd float64) *vecCanvas {
	return &vecCanvas{
		img: img,
		w:   img.Bounds().Dx(),
		h:   img.Bounds().Dy(),
		sd:  sd,
	}
}

func newVecTileCanvas(img *image.NRGBA, ox, oy, tileW, tileH int, sd float64) *vecCanvas {
	return &vecCanvas{
		img: img,
		w:   tileW,
		h:   tileH,
		sd:  sd,
		ox:  ox,
		oy:  oy,
	}
}

func sampleQuadBezier(p0, p1, p2 vec2, steps int) []vec2 {
	if steps < 2 {
		steps = 2
	}
	pts := make([]vec2, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1 - t
		pts[i] = vec2{
			x: u*u*p0.x + 2*u*t*p1.x + t*t*p2.x,
			y: u*u*p0.y + 2*u*t*p1.y + t*t*p2.y,
		}
	}
	return pts
}

func sampleCubicBezier(p0, p1, p2, p3 vec2, steps int) []vec2 {
	if steps < 2 {
		steps = 2
	}
	pts := make([]vec2, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1 - t
		u2, t2 := u*u, t*t
		pts[i] = vec2{
			x: u2*u*p0.x + 3*u2*t*p1.x + 3*u*t2*p2.x + t2*t*p3.x,
			y: u2*u*p0.y + 3*u2*t*p1.y + 3*u*t2*p2.y + t2*t*p3.y,
		}
	}
	return pts
}

func (c *vecCanvas) fillPolygon(pts []vec2, col rgbaCol) {
	c.fillPolygonShader(pts, func(_, _, _ float64) rgbaCol { return col })
}

func (c *vecCanvas) fillPolygonShader(pts []vec2, shade func(x, y, edgeDist float64) rgbaCol) {
	n := len(pts)
	if n < 3 || c.sd <= 0 {
		return
	}
	minX, maxX := pts[0].x, pts[0].x
	minY, maxY := pts[0].y, pts[0].y
	for _, p := range pts[1:] {
		if p.x < minX {
			minX = p.x
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.y > maxY {
			maxY = p.y
		}
	}
	ix0 := max(0, int(math.Floor(minX*c.sd))-2)
	ix1 := min(c.w-1, int(math.Ceil(maxX*c.sd))+2)
	iy0 := max(0, int(math.Floor(minY*c.sd))-2)
	iy1 := min(c.h-1, int(math.Ceil(maxY*c.sd))+2)
	aa := 0.55 / c.sd

	for py := iy0; py <= iy1; py++ {
		ly := (float64(py) + 0.5) / c.sd
		for px := ix0; px <= ix1; px++ {
			lx := (float64(px) + 0.5) / c.sd

			inside := false
			minDistSq := math.MaxFloat64
			j := n - 1
			for i := 0; i < n; i++ {
				a, b := pts[j], pts[i]
				if (a.y > ly) != (b.y > ly) {
					xInt := a.x + (ly-a.y)*(b.x-a.x)/(b.y-a.y)
					if lx < xInt {
						inside = !inside
					}
				}
				ex, ey := b.x-a.x, b.y-a.y
				lenSq := ex*ex + ey*ey
				var tProj float64
				if lenSq > 1e-12 {
					tProj = min(1, max(0, ((lx-a.x)*ex+(ly-a.y)*ey)/lenSq))
				}
				dx := lx - (a.x + tProj*ex)
				dy := ly - (a.y + tProj*ey)
				dSq := dx*dx + dy*dy
				if dSq < minDistSq {
					minDistSq = dSq
				}
				j = i
			}

			dist := math.Sqrt(minDistSq)
			signedDist := dist
			if inside {
				signedDist = -dist
			}
			if signedDist > aa {
				continue
			}
			cov := art.Smoothstep(aa, -aa, signedDist)
			if cov <= 0.004 {
				continue
			}
			col := shade(lx, ly, max(0, -signedDist))
			if col.a > 0.004 {
				art.SetBlendPixel(c.img, c.ox+px, c.oy+py, col.r, col.g, col.b, col.a*cov)
			}
		}
	}
}

func (c *vecCanvas) fillRotatedEllipse(cx, cy, rx, ry, angle float64, col rgbaCol) {
	c.fillRotatedEllipseShader(cx, cy, rx, ry, angle, func(_, _ float64) rgbaCol { return col })
}

func (c *vecCanvas) fillRotatedEllipseShader(cx, cy, rx, ry, angle float64, shade func(nx, ny float64) rgbaCol) {
	if rx <= 0 || ry <= 0 || c.sd <= 0 {
		return
	}
	maxR := max(rx, ry) + 1.5/c.sd
	ix0 := max(0, int(math.Floor((cx-maxR)*c.sd))-1)
	ix1 := min(c.w-1, int(math.Ceil((cx+maxR)*c.sd))+1)
	iy0 := max(0, int(math.Floor((cy-maxR)*c.sd))-1)
	iy1 := min(c.h-1, int(math.Ceil((cy+maxR)*c.sd))+1)
	cosA, sinA := math.Cos(angle), math.Sin(angle)
	aa := 0.7 / (min(rx, ry) * c.sd)

	for py := iy0; py <= iy1; py++ {
		dy := (float64(py)+0.5)/c.sd - cy
		for px := ix0; px <= ix1; px++ {
			dx := (float64(px)+0.5)/c.sd - cx
			nx := (dx*cosA + dy*sinA) / rx
			ny := (-dx*sinA + dy*cosA) / ry
			d := math.Hypot(nx, ny)
			if d > 1+aa {
				continue
			}
			cov := art.Smoothstep(1+aa, 1-aa, d)
			if cov <= 0.004 {
				continue
			}
			col := shade(nx, ny)
			if col.a > 0.004 {
				art.SetBlendPixel(c.img, c.ox+px, c.oy+py, col.r, col.g, col.b, col.a*cov)
			}
		}
	}
}

// strokeVariableCurve renders a continuous smooth anti-aliased stroke along pts
// with variable radius r(t) and analytical per-pixel shading (t ∈ [0,1], side ∈ [-1,1], normDist ∈ [0,1]).
func (c *vecCanvas) strokeVariableCurve(
	pts []vec2,
	radiusAt func(t float64) float64,
	shade func(t, side, normDist float64) rgbaCol,
) {
	n := len(pts)
	if n < 2 || c.sd <= 0 {
		return
	}
	cumLen := make([]float64, n)
	totalLen := 0.0
	for i := 1; i < n; i++ {
		totalLen += math.Hypot(pts[i].x-pts[i-1].x, pts[i].y-pts[i-1].y)
		cumLen[i] = totalLen
	}
	if totalLen <= 1e-6 {
		return
	}

	tAt := make([]float64, n)
	rAt := make([]float64, n)
	maxR := 0.0
	minX, maxX := pts[0].x, pts[0].x
	minY, maxY := pts[0].y, pts[0].y
	for i := 0; i < n; i++ {
		tAt[i] = cumLen[i] / totalLen
		rAt[i] = max(0.05, radiusAt(tAt[i]))
		if rAt[i] > maxR {
			maxR = rAt[i]
		}
		if pts[i].x < minX {
			minX = pts[i].x
		}
		if pts[i].x > maxX {
			maxX = pts[i].x
		}
		if pts[i].y < minY {
			minY = pts[i].y
		}
		if pts[i].y > maxY {
			maxY = pts[i].y
		}
	}

	pad := maxR + 2.0/c.sd
	ix0 := max(0, int(math.Floor((minX-pad)*c.sd)))
	ix1 := min(c.w-1, int(math.Ceil((maxX+pad)*c.sd)))
	iy0 := max(0, int(math.Floor((minY-pad)*c.sd)))
	iy1 := min(c.h-1, int(math.Ceil((maxY+pad)*c.sd)))
	aa := 0.65 / c.sd

	for py := iy0; py <= iy1; py++ {
		ly := (float64(py) + 0.5) / c.sd
		for px := ix0; px <= ix1; px++ {
			lx := (float64(px) + 0.5) / c.sd

			bestNorm := math.MaxFloat64
			bestT := 0.0
			bestSide := 0.0
			bestR := 1.0
			bestDist := math.MaxFloat64

			for i := 0; i < n-1; i++ {
				a, b := pts[i], pts[i+1]
				segR := max(rAt[i], rAt[i+1]) + aa
				if lx < min(a.x, b.x)-segR || lx > max(a.x, b.x)+segR || ly < min(a.y, b.y)-segR || ly > max(a.y, b.y)+segR {
					continue
				}
				ex, ey := b.x-a.x, b.y-a.y
				segLenSq := ex*ex + ey*ey
				if segLenSq <= 1e-12 {
					continue
				}
				u := min(1, max(0, ((lx-a.x)*ex+(ly-a.y)*ey)/segLenSq))
				cx := a.x + u*ex
				cy := a.y + u*ey
				dx, dy := lx-cx, ly-cy
				dist := math.Hypot(dx, dy)
				r := rAt[i] + (rAt[i+1]-rAt[i])*u
				if dist > r+aa {
					continue
				}
				norm := dist / r
				if norm < bestNorm {
					bestNorm = norm
					bestT = tAt[i] + (tAt[i+1]-tAt[i])*u
					// Signed perpendicular side relative to segment tangent (+1 = right/ventral, -1 = left/dorsal)
					segLen := math.Sqrt(segLenSq)
					perp := (dx*(-ey) + dy*ex) / segLen
					bestSide = perp / r
					bestR = r
					bestDist = dist
				}
			}

			if bestDist > bestR+aa || bestNorm >= 1.0+aa/bestR {
				continue
			}
			cov := art.Smoothstep(bestR+aa, bestR-aa, bestDist)
			if cov <= 0.004 {
				continue
			}
			col := shade(bestT, min(1, max(-1, bestSide)), min(1, bestNorm))
			if col.a > 0.004 {
				art.SetBlendPixel(c.img, c.ox+px, c.oy+py, col.r, col.g, col.b, col.a*cov)
			}
		}
	}
}
