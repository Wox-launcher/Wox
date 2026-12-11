package decoration

import (
	"image"
	"image/color"
	"math"

	ui "wox/ui/runtime"
)

const (
	maxIcicleLength  = 30  // Logical units at the default launcher density.
	maxOverhangDepth = 6.0 // Logical units of snow lip draping over the launcher's top edge.
)

type icicle struct {
	offset, length, halfWidth, lean, seed float64
}

// Cluster anchors follow the window width, while the spacing within each cluster
// follows UI density. The same tips stay attached to the snow overhang as it grows.
var icicleClusters = [...]struct {
	anchor float64
	tips   []icicle
}{
	{0.11, []icicle{{-9, 15, 2.9, -0.4, 1.1}, {0, 26, 4.0, 0.5, 2.4}, {11, 13, 2.6, -0.3, 3.8}}},
	{0.27, []icicle{{-4, 13, 2.6, -0.25, 4.5}, {5, 17, 3.2, 0.35, 5.2}}},
	{0.46, []icicle{{-12, 16, 3.1, -0.45, 1.9}, {-1, maxIcicleLength, 4.2, 0.4, 3.1}, {10, 18, 3.1, -0.35, 4.7}}},
	{0.65, []icicle{{-4, 13, 2.7, -0.35, 2.1}, {6, 18, 3.1, 0.45, 3.6}}},
	{0.82, []icicle{{-10, 16, 2.9, 0.4, 2.6}, {0, 25, 3.9, -0.5, 3.9}, {10, 12, 2.5, 0.2, 5.6}}},
}

// snowOverhangProfile shapes an organic, irregularly scalloped snow lip draping over the top border.
func snowOverhangProfile(x, width, radius, density float32) float32 {
	edge := float64(min(x, width-x) - radius)
	if edge <= 0 || width <= 0 {
		return 0
	}
	taper := smoothstep(0, 16*float64(density), edge)
	u := float64(x / density)
	front := float64(snowBankFrontProfile(x, width, radius, density))
	lip := 0.22 + 0.52*front +
		0.16*snowValueNoise(u/18, 0x6a31) +
		0.08*snowValueNoise(u/8.5, 0x3b8f)
	return float32(min(1.0, max(0.16, lip)) * taper)
}

// Rasterize the launcher-side edge once at full size: a soft downward contact shadow,
// translucent crystal icicles with rounded water-drop tips, and a fluffy snow overhang lip.
func winterIcicles(key winterBankKey) (*ui.Image, *iceTip) {
	if key.width <= 0 || key.scale <= 0 || key.density <= 0 {
		return nil, nil
	}
	scale := float64(key.scale * key.density)
	width := int(math.Ceil(float64(key.width * key.scale)))
	height := int(math.Ceil(maxIcicleLength * scale))
	pixels := image.NewNRGBA(image.Rect(0, 0, width, height))
	cornerMargin := int(math.Ceil(float64(key.radius * key.scale)))
	if 2*cornerMargin >= width {
		layer, _ := ui.NewImage(pixels)
		return layer, nil
	}

	lipDepths := make([]float64, width)
	for px := cornerMargin; px < width-cornerMargin; px++ {
		x := (float32(px) + 0.5) / key.scale
		lipDepths[px] = float64(snowOverhangProfile(x, key.width, key.radius, key.density)) * maxOverhangDepth * scale
	}

	// Pass 1: soft downward contact shadow underneath the snow overhang lip.
	for px := cornerMargin; px < width-cornerMargin; px++ {
		lipDepth := lipDepths[px]
		if lipDepth <= 0.1 {
			continue
		}
		shadowSpan := 5.2 * scale * smoothstep(0, 1.2*scale, lipDepth)
		yStart := max(0, int(math.Floor(lipDepth-0.5*scale)))
		yEnd := min(height, int(math.Ceil(lipDepth+shadowSpan)))
		for y := yStart; y < yEnd; y++ {
			sT := (float64(y) + 0.5 - (lipDepth - 0.5*scale)) / max(1, shadowSpan)
			sAlpha := math.Pow(1-min(1, max(0, sT)), 1.65) * 0.46
			pixels.SetNRGBA(px, y, color.NRGBA{R: 6, G: 14, B: 26, A: clampByte(255 * sAlpha)})
		}
	}

	// Pass 2: translucent crystal icicles emerging from beneath the snow overhang.
	margin := float64(key.radius*key.scale) + 6*scale
	lastRight := margin
	var loose *iceTip
	for _, cluster := range icicleClusters {
		for _, tip := range cluster.tips {
			center := float64(width)*cluster.anchor + tip.offset*scale
			rad := tip.halfWidth * scale
			if center-rad < lastRight || center+rad > float64(width)-margin {
				continue
			}
			lastRight = center + rad*0.95
			centerPx := min(width-1, max(0, int(math.Round(center))))
			rootY := lipDepths[centerPx] * 0.55
			tipBottom := tip.length / maxIcicleLength * float64(height)
			span := tipBottom - rootY
			if span < 2*scale {
				continue
			}
			yStart := max(0, int(math.Floor(rootY)))
			yEnd := min(height, int(math.Ceil(tipBottom)))
			// Give the longest tip its own texture below a jagged fracture line.
			// The overhang and its contact shadow stay on the launcher when it falls.
			var piece *image.NRGBA
			if tip.length == maxIcicleLength {
				reach := rad*1.4 + 4*scale
				piece = image.NewNRGBA(image.Rect(int(math.Floor(center-reach)), int(math.Floor(6*scale)), int(math.Ceil(center+reach)), yEnd))
			}
			for y := yStart; y < yEnd; y++ {
				v := min(1, max(0, (float64(y)+0.5-rootY)/span))
				flare := 1 + 0.30*smoothstep(0.22, 0, v)
				wave := 1 + 0.065*math.Sin(v*11+tip.seed)
				baseTaper := math.Pow(1-0.84*v, 0.78)
				roundTip := 1.0
				if v > 0.86 {
					roundTip = math.Sqrt(max(0, (1-v)/0.14))
				}
				half := max(0.75*scale, rad*baseTaper*flare*wave) * roundTip
				if half <= 0.1 {
					continue
				}
				axis := center + tip.lean*scale*v
				xStart := max(cornerMargin, int(math.Floor(axis-half-1.5*scale)))
				xEnd := min(width-cornerMargin, int(math.Ceil(axis+half+2.5*scale)))
				for px := xStart; px < xEnd; px++ {
					target := pixels
					if piece != nil {
						u := (float64(px) + 0.5 - center) / scale
						fracture := (8 + 0.24*u + 0.9*math.Abs(u+0.7)) * scale
						if float64(y)+0.5 >= fracture {
							target = piece
						}
					}
					dst := target.NRGBAAt(px, y)
					left, right := max(float64(px), axis-half), min(float64(px+1), axis+half)
					cov := max(0, right-left)

					sOff := 1.3 * scale
					sLeft, sRight := max(float64(px), axis+sOff-half), min(float64(px+1), axis+sOff+half)
					if sCov := max(0, sRight-sLeft); sCov > 0 && cov < 0.95 {
						dst = blendNRGBA(dst, 5, 12, 24, sCov*0.24*(1-0.4*v))
					}
					if cov <= 0 {
						if dst.A > 0 {
							target.SetNRGBA(px, y, dst)
						}
						continue
					}

					face := min(1, max(-1, ((left+right)*0.5-axis)/max(0.01, half)))
					fresnel := math.Pow(math.Abs(face), 2.0)
					spec := math.Exp(-math.Pow((face+0.40)/0.21, 2))
					rimR := math.Exp(-math.Pow((face-0.72)/0.16, 2)) * 0.45
					collar := smoothstep(0.22, 0, v)
					tipGlint := math.Exp(-math.Pow((v-0.89)/0.06, 2)) * math.Exp(-math.Pow(face/0.48, 2))

					cr := 158 + 60*fresnel + 92*spec + 45*rimR + 72*collar + 75*tipGlint
					cg := 204 + 40*fresnel + 50*spec + 32*rimR + 42*collar + 45*tipGlint
					cb := 240 + 15*fresnel + 15*spec + 15*rimR + 15*collar + 15*tipGlint
					ca := min(0.96, cov*(0.36+0.34*fresnel+0.55*spec+0.20*rimR+0.52*collar+0.35*tipGlint))

					target.SetNRGBA(px, y, blendNRGBA(dst, cr, cg, cb, ca))
				}
			}
			if piece != nil {
				loose = &iceTip{}
				loose.image, _ = ui.NewImage(piece)
				sx, sy := key.width/float32(width), maxIcicleLength*key.density/float32(height)
				loose.rect = ui.Rect{X: float32(piece.Rect.Min.X) * sx, Y: float32(piece.Rect.Min.Y) * sy,
					Width: float32(piece.Rect.Dx()) * sx, Height: float32(piece.Rect.Dy()) * sy}
			}
		}
	}

	// Pass 3: fluffy snow overhang lip drawn over icicle roots to bridge the window seam.
	for px := cornerMargin; px < width-cornerMargin; px++ {
		lipDepth := lipDepths[px]
		if lipDepth <= 0.1 {
			continue
		}
		for y := 0; float64(y) < lipDepth && y < height; y++ {
			lipCov := min(1, lipDepth-float64(y))
			v := min(1, max(0, (float64(y)+0.5)/max(1, lipDepth)))
			crest := math.Exp(-math.Pow((v-0.25)/0.28, 2))
			lr := 240 - 62*math.Pow(v, 1.15) + 8*crest
			lg := 248 - 45*math.Pow(v, 1.15) + 5*crest
			lb := 255 - 27*math.Pow(v, 1.15) + 2*crest
			pixels.SetNRGBA(px, y, blendNRGBA(pixels.NRGBAAt(px, y), lr, lg, lb, lipCov*0.97))
		}
	}

	layer, _ := ui.NewImage(pixels)
	return layer, loose
}
