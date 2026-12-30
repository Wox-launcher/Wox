package christmas

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"wox/ui/launcher/decoration/internal/art"
	ui "wox/ui/runtime"
)

const (
	maxIcicleLength  = 30  // Logical units at the default launcher density.
	maxOverhangDepth = 6.0 // Logical units of snow lip draping over the launcher's top edge.
)

type icicle struct {
	length, halfWidth, lean, seed float64
}

type icicleCluster struct {
	shift   float64 // Offset from the slot center as a fraction of its free width.
	spacing float64 // Logical units at the default density.
	tips    []icicle
}

// Keep the layout for the entire process, even when the effect or its textures are rebuilt.
var icicleClusters = newIcicleClusters(rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))

// Give each cluster a dominant crystal, reserving exactly one full-length tip for the fall.
func newIcicleClusters(rng *rand.Rand) []icicleCluster {
	clusters := make([]icicleCluster, 3+rng.IntN(5))
	falling := rng.IntN(len(clusters))
	for i := range clusters {
		tips := make([]icicle, 1+rng.IntN(4))
		peak := rng.IntN(len(tips))
		for j := range tips {
			length := 14 + 6*rng.Float64()
			switch {
			case j == peak && i == falling:
				length = maxIcicleLength
			case j == peak:
				length += 6
			}
			tips[j] = icicle{
				length:    length,
				halfWidth: 1.3 + 0.09*length + 0.3*rng.Float64(),
				lean:      rng.Float64() - 0.5,
				seed:      2 * math.Pi * rng.Float64(),
			}
		}
		clusters[i] = icicleCluster{shift: rng.Float64() - 0.5, spacing: 9.5 + 2*rng.Float64(), tips: tips}
	}
	return clusters
}

// snowOverhangProfile shapes an organic, irregularly scalloped snow lip draping over the top border.
func snowOverhangProfile(x, width, radius, density float32) float32 {
	edge := float64(min(x, width-x) - radius)
	if edge <= 0 || width <= 0 {
		return 0
	}
	taper := art.Smoothstep(0, 16*float64(density), edge)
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
	cornerMargin := max(0, int(math.Ceil(float64(key.radius*key.scale))))
	if 2*cornerMargin >= width {
		return art.FreezeImage(pixels), nil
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
		shadowSpan := 5.2 * scale * art.Smoothstep(0, 1.2*scale, lipDepth)
		yStart := max(0, int(math.Floor(lipDepth-0.5*scale)))
		yEnd := min(height, int(math.Ceil(lipDepth+shadowSpan)))
		for y := yStart; y < yEnd; y++ {
			sT := (float64(y) + 0.5 - (lipDepth - 0.5*scale)) / max(1, shadowSpan)
			sAlpha := math.Pow(1-min(1, max(0, sT)), 1.65) * 0.46
			pixels.SetNRGBA(px, y, color.NRGBA{R: 6, G: 14, B: 26, A: art.ClampByte(255 * sAlpha)})
		}
	}

	// Pass 2: translucent crystal icicles emerging from beneath the snow overhang.
	margin := float64(key.radius*key.scale) + 6*scale
	slotWidth := (float64(width) - 2*margin) / float64(len(icicleClusters))
	var loose *iceTip
	for i, cluster := range icicleClusters {
		// Leave a gap between clusters. On narrow windows compress the spacing
		// and roots together so the falling tip cannot be clipped by a neighbor.
		spacing := min(cluster.spacing*scale, slotWidth/float64(len(cluster.tips)+1))
		if spacing < 3*scale {
			continue
		}
		clusterSpan := float64(len(cluster.tips)-1) * spacing
		freeWidth := max(0, slotWidth-clusterSpan-32*scale)
		anchor := margin + (float64(i)+0.5)*slotWidth + cluster.shift*freeWidth
		for j, tip := range cluster.tips {
			center := anchor - clusterSpan/2 + float64(j)*spacing
			rad := min(tip.halfWidth*scale, 0.45*spacing)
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
				flare := 1 + 0.30*art.Smoothstep(0.22, 0, v)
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
					collar := art.Smoothstep(0.22, 0, v)
					tipGlint := math.Exp(-math.Pow((v-0.89)/0.06, 2)) * math.Exp(-math.Pow(face/0.48, 2))

					cr := 158 + 60*fresnel + 92*spec + 45*rimR + 72*collar + 75*tipGlint
					cg := 204 + 40*fresnel + 50*spec + 32*rimR + 42*collar + 45*tipGlint
					cb := 240 + 15*fresnel + 15*spec + 15*rimR + 15*collar + 15*tipGlint
					ca := min(0.96, cov*(0.36+0.34*fresnel+0.55*spec+0.20*rimR+0.52*collar+0.35*tipGlint))

					target.SetNRGBA(px, y, blendNRGBA(dst, cr, cg, cb, ca))
				}
			}
			if piece != nil {
				loose = &iceTip{image: art.FreezeImage(piece)}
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

	return art.FreezeImage(pixels), loose
}
