package lunarnewyear

import (
	"image"
	"image/color"
	"math"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/internal/art"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

const (
	lunarSceneLogicalH  = 82.0
	lunarPlazaThickness = 6.0 // Continuous bluestone plaza thickness (5-7 logical px)
)

type lunarSceneKey struct {
	width, scale, density, radius float32
	darkTheme                     bool
}

type lunarScenery struct {
	backdrop      *ui.Image
	foreground    *ui.Image
	height        float32
	density       float32
	stageL        float32
	stageR        float32
	plazaY        float32
	poles         [7]ui.Point
	poleHeights   [7]float32
	leftDrumPos   ui.Point
	rightDrumPos  ui.Point
	leftStrStart  ui.Point
	leftStrEnd    ui.Point
	rightStrStart ui.Point
	rightStrEnd   ui.Point
	leftCracker   ui.Point
	rightCracker  ui.Point
	eaveLanterns  [4]ui.Point
	lanternCount  int
	chimneys      [2]ui.Point
	chimneyCount  int
	glowAnchors   [10]ui.Point
	glowCount     int
}

type lunarPoleSprites struct {
	scale, density float32
	img            *ui.Image
	pxW, pxH       int
	width, height  float32
}

var (
	lunarFarMountainKnots = [][2]float64{
		{0.00, 14}, {0.06, 26}, {0.12, 37}, {0.18, 25}, {0.24, 32}, {0.30, 21},
		{0.37, 15}, {0.44, 12}, {0.50, 11}, {0.56, 12}, {0.63, 15}, {0.70, 22},
		{0.76, 33}, {0.82, 36}, {0.88, 24}, {0.94, 29}, {1.00, 13},
	}
	lunarMidMountainKnots = [][2]float64{
		{0.00, 10}, {0.07, 20}, {0.14, 27}, {0.21, 18}, {0.28, 22}, {0.35, 13},
		{0.44, 9}, {0.50, 8}, {0.56, 9}, {0.65, 14}, {0.72, 22}, {0.79, 28},
		{0.86, 19}, {0.93, 23}, {1.00, 10},
	}
	lunarNearMountainKnots = [][2]float64{
		{0.00, 8}, {0.08, 16}, {0.16, 19}, {0.24, 12}, {0.34, 8},
		{0.50, 7}, {0.66, 8}, {0.76, 15}, {0.84, 19}, {0.92, 13}, {1.00, 8},
	}
)

func lunarStageBounds(width, density, cornerRadius float32) (stageL, stageR float32, ok bool) {
	if width <= 0 || density <= 0 {
		return 0, 0, false
	}
	corner := max(float32(0), cornerRadius)
	margin := max(14*density, corner+4*density)
	stageL = margin
	stageR = width - margin
	if stageR-stageL < 120*density {
		return 0, 0, false
	}
	return stageL, stageR, true
}

// buildLunarScenery pre-renders the 3-layer Jiangnan mountains (reusing art.SampleRidgeHeight with
// low-contrast smooth shading, valley mist & distant silhouettes) and the temple fair foreground
// (continuous bluestone plaza, left pagoda + shops, right paifang + teahouse, grounded plum trees).
func buildLunarScenery(key lunarSceneKey) lunarScenery {
	if key.width <= 0 || key.scale <= 0 || key.density <= 0 {
		return lunarScenery{}
	}
	sceneH := float32(lunarSceneLogicalH) * key.density
	pw := max(1, int(math.Ceil(float64(key.width*key.scale))))
	ph := max(1, int(math.Ceil(float64(sceneH*key.scale))))
	sd := float64(key.scale) * float64(key.density)
	d := float64(key.density)
	s := float64(key.scale)
	lh := float64(sceneH)

	stageL, stageR, ok := lunarStageBounds(key.width, key.density, key.radius)
	if !ok {
		empty := art.FreezeImage(image.NewNRGBA(image.Rect(0, 0, pw, ph)))
		return lunarScenery{backdrop: empty, foreground: empty, height: sceneH, density: key.density}
	}

	sL := float64(stageL)
	sR := float64(stageR)
	sSpan := sR - sL
	plazaY := lh - lunarPlazaThickness*d

	out := lunarScenery{
		height:  sceneH,
		density: key.density,
		stageL:  stageL,
		stageR:  stageR,
		plazaY:  float32(plazaY),
	}

	backdrop := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	foreground := image.NewNRGBA(image.Rect(0, 0, pw, ph))

	fillRect := func(dst *image.NRGBA, x0, y0, x1, y1, r, g, b, a float64) {
		if x1 <= x0 || y1 <= y0 {
			return
		}
		ix0 := max(0, int(math.Floor(x0*s))-1)
		ix1 := min(pw-1, int(math.Ceil(x1*s))+1)
		iy0 := max(0, int(math.Floor(y0*s))-1)
		iy1 := min(ph-1, int(math.Ceil(y1*s))+1)
		for py := iy0; py <= iy1; py++ {
			ly := (float64(py) + 0.5) / s
			cy := art.Smoothstep(y0-0.25*d, y0+0.25*d, ly) * art.Smoothstep(y1+0.25*d, y1-0.25*d, ly)
			if cy <= 0.005 {
				continue
			}
			for px := ix0; px <= ix1; px++ {
				lx := (float64(px) + 0.5) / s
				cx := art.Smoothstep(x0-0.25*d, x0+0.25*d, lx) * art.Smoothstep(x1+0.25*d, x1-0.25*d, lx)
				if cx > 0.005 {
					art.SetBlendPixel(dst, px, py, r, g, b, a*cx*cy)
				}
			}
		}
	}

	fillCircle := func(dst *image.NRGBA, cx, cy, rad, r, g, b, a float64) {
		ix0 := max(0, int(math.Floor((cx-rad)*s))-1)
		ix1 := min(pw-1, int(math.Ceil((cx+rad)*s))+1)
		iy0 := max(0, int(math.Floor((cy-rad)*s))-1)
		iy1 := min(ph-1, int(math.Ceil((cy+rad)*s))+1)
		for py := iy0; py <= iy1; py++ {
			ly := (float64(py) + 0.5) / s
			for px := ix0; px <= ix1; px++ {
				lx := (float64(px) + 0.5) / s
				cov := art.Smoothstep(rad+0.3*d, rad-0.3*d, math.Hypot(lx-cx, ly-cy))
				if cov > 0.005 {
					art.SetBlendPixel(dst, px, py, r, g, b, a*cov)
				}
			}
		}
	}

	// 1. Far Layer: 3-layer Shan-Shui mountains reusing art.SampleRidgeHeight with low-contrast shading,
	// valley mist, lower center silhouette, and distant warm window pinpoints.
	farAlpha, midAlpha, nearAlpha := 0.58, 0.68, 0.78
	if !key.darkTheme {
		farAlpha, midAlpha, nearAlpha = 0.50, 0.60, 0.72
	}
	prevFarH := art.SampleRidgeHeight(0, lunarFarMountainKnots, 1.8, 0x701) * d
	prevMidH := art.SampleRidgeHeight(0, lunarMidMountainKnots, 1.4, 0x702) * d

	for px := 0; px < pw; px++ {
		lx := (float64(px) + 0.5) / s
		if lx < sL || lx > sR {
			continue
		}
		edgeFade := art.Smoothstep(sL, sL+20*d, lx) * art.Smoothstep(sR, sR-20*d, lx)
		if edgeFade <= 0.002 {
			continue
		}
		u := (lx - sL) / sSpan
		farH := art.SampleRidgeHeight(u, lunarFarMountainKnots, 1.8, 0x701) * d
		midH := art.SampleRidgeHeight(u, lunarMidMountainKnots, 1.4, 0x702) * d
		nearH := art.SampleRidgeHeight(u, lunarNearMountainKnots, 1.0, 0x703) * d

		farShade := 0.5 + 0.5*math.Tanh((farH-prevFarH)*0.55)
		midShade := 0.5 + 0.5*math.Tanh((midH-prevMidH)*0.55)
		prevFarH, prevMidH = farH, midH

		farTop := lh - farH
		midTop := lh - midH
		nearTop := lh - nearH

		for py := 0; py < ph; py++ {
			ly := (float64(py) + 0.5) / s
			var dst color.NRGBA

			if ly >= farTop-0.7*d {
				cov := art.Smoothstep(farTop-0.6*d, farTop+0.6*d, ly)
				fr := 82.0 + 8.0*farShade // #586580 range
				fg := 95.0 + 9.0*farShade
				fb := 122.0 + 10.0*farShade
				dst = art.BlendOver(dst, fr, fg, fb, cov*farAlpha*edgeFade)
				mistBand := math.Exp(-math.Pow((ly-(lh-12.5*d))/(4.8*d), 2))
				if mistBand > 0.04 {
					dst = art.BlendOver(dst, 148, 166, 198, cov*mistBand*0.22*edgeFade)
				}
			}

			if ly >= midTop-0.7*d {
				cov := art.Smoothstep(midTop-0.6*d, midTop+0.6*d, ly)
				mr := 46.0 + 6.0*midShade // #303B55 range
				mg := 57.0 + 7.0*midShade
				mb := 83.0 + 8.0*midShade
				dst = art.BlendOver(dst, mr, mg, mb, cov*midAlpha*edgeFade)
				mistBand := math.Exp(-math.Pow((ly-(lh-8.5*d))/(3.8*d), 2))
				if mistBand > 0.04 {
					dst = art.BlendOver(dst, 134, 152, 186, cov*mistBand*0.16*edgeFade)
				}
			}

			if ly >= nearTop-0.7*d {
				cov := art.Smoothstep(nearTop-0.6*d, nearTop+0.6*d, ly)
				dst = art.BlendOver(dst, 32, 38, 56, cov*nearAlpha*edgeFade) // #202638
			}
			if dst.A > 0 {
				backdrop.SetNRGBA(px, py, dst)
			}
		}
	}

	// Distant hillside cottage pinpoints of warm light.
	for _, du := range [4]float64{0.21, 0.24, 0.74, 0.77} {
		dx := sL + sSpan*du
		dy := plazaY - 9.0*d
		fillRect(backdrop, dx-1.2*d, dy-1.2*d, dx+1.2*d, dy+1.2*d, 255, 227, 160, 0.72)
	}

	// Grounded Red Plum Blossom Trees growing inward from both outer flanks.
	bgVC := newVecCanvas(backdrop, sd)
	drawPlumBlossom := func(cx, cy, scaleR float64, tone int) {
		var pr, pg, pb float64
		switch tone % 3 {
		case 0:
			pr, pg, pb = 168, 28, 52
		case 1:
			pr, pg, pb = 217, 54, 80
		default:
			pr, pg, pb = 237, 120, 144 // #ED7890
		}
		for pi := 0; pi < 5; pi++ {
			ang := float64(pi)*(2*math.Pi/5.0) + float64(tone)*0.35
			px := cx + math.Cos(ang)*1.45*scaleR
			py := cy + math.Sin(ang)*1.45*scaleR
			bgVC.fillRotatedEllipse(px, py, 1.15*scaleR, 1.0*scaleR, ang, rgbaCol{pr, pg, pb, 0.95})
		}
		bgVC.fillRotatedEllipse(cx, cy, 0.65*scaleR, 0.65*scaleR, 0, rgbaCol{255, 227, 160, 0.97})
	}

	drawPlumTree := func(baseX, baseY, dir float64) {
		bx, by := baseX/d, baseY/d
		trunk := sampleCubicBezier(
			vec2{bx, by},
			vec2{bx + dir*4.0, by - 12.0},
			vec2{bx + dir*14.0, by - 22.0},
			vec2{bx + dir*18.0, by - 36.0},
			16,
		)
		bgVC.strokeVariableCurve(trunk, func(t float64) float64 {
			return 2.9 * (1 - 0.68*t)
		}, func(_, _, _ float64) rgbaCol { return rgbaCol{46, 28, 32, 0.97} })

		branches := [4][]vec2{
			sampleQuadBezier(vec2{bx + dir*7.5, by - 17.0}, vec2{bx + dir*21.0, by - 22.0}, vec2{bx + dir*34.0, by - 27.0}, 10),
			sampleQuadBezier(vec2{bx + dir*12.5, by - 26.0}, vec2{bx + dir*26.0, by - 33.0}, vec2{bx + dir*38.0, by - 38.0}, 10),
			sampleQuadBezier(vec2{bx + dir*9.0, by - 22.0}, vec2{bx + dir*2.0, by - 31.0}, vec2{bx - dir*4.0, by - 36.0}, 10),
			sampleQuadBezier(vec2{bx + dir*16.0, by - 30.0}, vec2{bx + dir*18.0, by - 39.0}, vec2{bx + dir*27.0, by - 43.0}, 8),
		}
		for _, br := range branches {
			bgVC.strokeVariableCurve(br, func(t float64) float64 {
				return 1.25 * (1 - 0.65*t)
			}, func(_, _, _ float64) rgbaCol { return rgbaCol{46, 28, 32, 0.95} })
		}

		blossoms := [11][3]float64{
			{bx + dir*18.0, by - 36.0, 1.35},
			{bx + dir*26.0, by - 25.0, 1.25},
			{bx + dir*34.0, by - 27.0, 1.20},
			{bx + dir*28.0, by - 35.0, 1.30},
			{bx + dir*38.0, by - 38.0, 1.15},
			{bx + dir*2.0, by - 32.0, 1.20},
			{bx - dir*4.0, by - 36.0, 1.10},
			{bx + dir*17.0, by - 39.0, 1.25},
			{bx + dir*27.0, by - 43.0, 1.15},
			{bx + dir*11.0, by - 29.0, 1.05},
			{bx + dir*31.0, by - 32.0, 1.10},
		}
		for bi, bp := range blossoms {
			drawPlumBlossom(bp[0], bp[1], bp[2], bi)
			bgVC.fillRotatedEllipse(bp[0]+dir*2.8, bp[1]+1.6, 0.9, 0.65, 0.4, rgbaCol{168, 28, 52, 0.90})
		}
	}
	drawPlumTree(sL+6*d, lh-2.0*d, 1.0)
	drawPlumTree(sR-6*d, lh-2.0*d, -1.0)

	// 2. Continuous Bluestone Plaza (5-7 logical px thick, irregular bricks, moonlight rim, tapered rounded ends).
	for px := 0; px < pw; px++ {
		lx := (float64(px) + 0.5) / s
		if lx < sL-2*d || lx > sR+2*d {
			continue
		}
		fade := art.Smoothstep(sL-2*d, sL+14*d, lx) * art.Smoothstep(sR+2*d, sR-14*d, lx)
		for py := max(0, int(math.Floor((plazaY-0.5*d)*s))); py < ph; py++ {
			ly := (float64(py) + 0.5) / s
			if ly < plazaY {
				continue
			}
			cov := art.Smoothstep(plazaY-0.25*d, plazaY+0.25*d, ly) * art.Smoothstep(lh, lh-1.4*d, ly)
			// Stone brick seams with subtle irregularity
			row := int(math.Floor((ly - plazaY) / (2.2 * d)))
			brickOff := 0.0
			if row%2 == 1 {
				brickOff = 3.1 * d
			}
			seamX := math.Mod(lx+brickOff+math.Sin(float64(row)*1.7)*0.8*d, 6.2*d)
			r, g, b := 52.0, 60.0, 77.0 // #343C4D
			if seamX < 0.55*d || math.Mod(ly-plazaY, 2.2*d) < 0.40*d {
				r, g, b = 36, 42, 56
			}
			if ly < plazaY+0.9*d {
				r, g, b = 96, 108, 134 // moonlight top highlight
			}
			art.SetBlendPixel(foreground, px, py, r, g, b, 0.92*cov*fade)
		}
	}

	// Scattered red firecracker paper confetti resting on the plaza.
	for i := 0; i < 18; i++ {
		u := 0.10 + 0.80*art.Noise(int64(i), 0x4411)
		cx := sL + sSpan*u
		cy := plazaY + (0.9+2.2*art.Noise(int64(i), 0x4412))*d
		fillRect(foreground, cx-0.9*d, cy-0.35*d, cx+0.9*d, cy+0.35*d, 217, 54, 50, 0.85)
	}

	drawFlyingEaveRoof := func(cx, halfW, eaveY, peakH float64) {
		for py := max(0, int(math.Floor((eaveY-peakH-2.5*d)*s))); py <= min(ph-1, int(math.Ceil((eaveY+2.5*d)*s))); py++ {
			ly := (float64(py) + 0.5) / s
			for px := max(0, int(math.Floor((cx-halfW-3.2*d)*s))); px <= min(pw-1, int(math.Ceil((cx+halfW+3.2*d)*s))); px++ {
				lx := (float64(px) + 0.5) / s
				dx := math.Abs(lx - cx)
				if dx > halfW+2.4*d {
					continue
				}
				t := min(1.0, dx/(halfW+2.4*d))
				roofTop := eaveY - peakH*math.Pow(1-t, 1.45) - 2.0*d*math.Pow(t, 4.0)
				roofBot := eaveY + 0.9*d - 1.7*d*math.Pow(t, 4.5)
				if ly >= roofTop-0.3*d && ly <= roofBot+0.3*d {
					cov := art.Smoothstep(roofTop-0.3*d, roofTop+0.3*d, ly) * art.Smoothstep(roofBot+0.3*d, roofBot-0.3*d, ly)
					r, g, b := 32.0, 38.0, 56.0
					if math.Abs(math.Sin((lx-cx)/(1.1*d))) > 0.82 {
						r, g, b = 46, 56, 78
					}
					if ly < roofTop+1.1*d {
						r, g, b = 86, 100, 130
					} else if ly > roofBot-0.9*d {
						r, g, b = 146, 33, 41 // #922129
					}
					art.SetBlendPixel(foreground, px, py, r, g, b, 0.98*cov)
				} else if ly > roofBot && ly <= roofBot+1.6*d && dx <= halfW {
					sh := art.Smoothstep(roofBot+1.6*d, roofBot, ly) * 0.45
					art.SetBlendPixel(foreground, px, py, 12, 14, 24, sh)
				}
			}
		}
		fillCircle(foreground, cx, eaveY-peakH-0.4*d, 1.0*d, 243, 198, 106, 0.94)
	}

	drawLatticeWindow := func(x0, y0, x1, y1, intensity float64) {
		cx, cy := (x0+x1)*0.5, (y0+y1)*0.5
		ix0 := max(0, int(math.Floor((cx-5.5*d)*s)))
		ix1 := min(pw-1, int(math.Ceil((cx+5.5*d)*s)))
		iy0 := max(0, int(math.Floor((cy-5.0*d)*s)))
		iy1 := min(ph-1, int(math.Ceil((cy+5.0*d)*s)))
		for py := iy0; py <= iy1; py++ {
			ly := (float64(py) + 0.5) / s
			for px := ix0; px <= ix1; px++ {
				lx := (float64(px) + 0.5) / s
				dn := math.Hypot((lx-cx)/(5.5*d), (ly-cy)/(5.0*d))
				if dn < 1 {
					art.SetBlendPixel(foreground, px, py, 255, 227, 160, 0.30*intensity*math.Exp(-2.5*dn*dn))
				}
			}
		}
		fillRect(foreground, x0, y0, x1, y1, 243, 198, 106, 0.96*intensity)
		fillRect(foreground, x0+0.6*d, y0+0.6*d, x1-0.6*d, y1-0.6*d, 255, 227, 160, 0.96*intensity)
		fillRect(foreground, cx-0.3*d, y0, cx+0.3*d, y1, 56, 30, 28, 0.85)
		fillRect(foreground, x0, cy-0.3*d, x1, cy+0.3*d, 56, 30, 28, 0.85)
	}

	// 3. Left Ancient Town Wing (~25%): 3-tier Pagoda + Shops + background houses.
	if sSpan >= 280*d {
		// Background low-rise cottages & overlapping gable roofs
		fillRect(foreground, sL+12*d, plazaY-11*d, sL+sSpan*0.24, plazaY, 28, 32, 48, 0.95)
		fillRect(foreground, sL+12*d, plazaY-11.8*d, sL+sSpan*0.24, plazaY-10.6*d, 58, 68, 92, 0.92)
		fillRect(foreground, sL+4*d, plazaY-8*d, sL+14*d, plazaY, 32, 34, 50, 0.94)
		drawFlyingEaveRoof(sL+9*d, 7.0*d, plazaY-8*d, 3.6*d)

		pagodaX := sL + sSpan*0.075
		fillRect(foreground, pagodaX-7.5*d, plazaY-13*d, pagodaX+7.5*d, plazaY, 40, 34, 48, 0.98)
		fillRect(foreground, pagodaX-7.0*d, plazaY-13*d, pagodaX-5.6*d, plazaY, 146, 33, 41, 0.95)
		fillRect(foreground, pagodaX+5.6*d, plazaY-13*d, pagodaX+7.0*d, plazaY, 134, 30, 38, 0.95)
		drawLatticeWindow(pagodaX-2.8*d, plazaY-10*d, pagodaX+2.8*d, plazaY-4*d, 0.95)
		drawFlyingEaveRoof(pagodaX, 10.5*d, plazaY-13*d, 5.2*d)

		fillRect(foreground, pagodaX-5.8*d, plazaY-25*d, pagodaX+5.8*d, plazaY-15*d, 40, 34, 48, 0.98)
		drawLatticeWindow(pagodaX-2.2*d, plazaY-22.5*d, pagodaX+2.2*d, plazaY-17.5*d, 0.88)
		drawFlyingEaveRoof(pagodaX, 8.6*d, plazaY-25*d, 4.6*d)

		fillRect(foreground, pagodaX-4.2*d, plazaY-35*d, pagodaX+4.2*d, plazaY-27*d, 40, 34, 48, 0.98)
		drawLatticeWindow(pagodaX-1.6*d, plazaY-33*d, pagodaX+1.6*d, plazaY-29*d, 0.84)
		drawFlyingEaveRoof(pagodaX, 6.8*d, plazaY-35*d, 5.8*d)
		fillRect(foreground, pagodaX-0.5*d, plazaY-44.5*d, pagodaX+0.5*d, plazaY-40.5*d, 243, 198, 106, 0.96)
		fillCircle(foreground, pagodaX, plazaY-44.5*d, 1.1*d, 255, 227, 160, 0.98)

		shopX := sL + sSpan*0.185
		fillRect(foreground, shopX-14*d, plazaY-20*d, shopX+14*d, plazaY, 36, 36, 52, 0.98)
		fillRect(foreground, shopX+8*d, plazaY-20*d, shopX+14*d, plazaY, 24, 26, 40, 0.65)
		drawFlyingEaveRoof(shopX, 16.5*d, plazaY-20*d, 6.8*d)
		drawFlyingEaveRoof(shopX, 9.5*d, plazaY-26.2*d, 5.0*d)
		drawLatticeWindow(shopX-9*d, plazaY-16.5*d, shopX-3*d, plazaY-11.2*d, 0.96)
		drawLatticeWindow(shopX+3*d, plazaY-16.5*d, shopX+9*d, plazaY-11.2*d, 0.84)
		drawLatticeWindow(shopX-3*d, plazaY-8.5*d, shopX+3*d, plazaY-3.2*d, 0.92)

		out.chimneys[0] = ui.Point{X: float32(shopX - 5*d), Y: float32(plazaY - 29*d)}
		out.chimneyCount++

		out.leftStrStart = ui.Point{X: float32(pagodaX + 6*d), Y: float32(plazaY - 24*d)}
		out.leftStrEnd = ui.Point{X: float32(shopX - 11*d), Y: float32(plazaY - 19*d)}
		out.leftCracker = ui.Point{X: float32(shopX + 12.5*d), Y: float32(plazaY - 18.5*d)}

		out.eaveLanterns[0] = ui.Point{X: float32(pagodaX - 9.2*d), Y: float32(plazaY - 12.2*d)}
		out.eaveLanterns[1] = ui.Point{X: float32(shopX - 13.5*d), Y: float32(plazaY - 19.0*d)}
		out.lanternCount = 2

		out.glowAnchors[0] = ui.Point{X: float32(pagodaX), Y: float32(plazaY - 38*d)}
		out.glowAnchors[1] = ui.Point{X: float32(shopX), Y: float32(plazaY - 29*d)}
		out.glowCount = 2
	}

	// 4. Right Ancient Town Wing (~25%): Paifang + Teahouse + background houses.
	if sSpan >= 280*d {
		fillRect(foreground, sR-sSpan*0.24, plazaY-11*d, sR-12*d, plazaY, 28, 32, 48, 0.95)
		fillRect(foreground, sR-sSpan*0.24, plazaY-11.8*d, sR-12*d, plazaY-10.6*d, 58, 68, 92, 0.92)
		fillRect(foreground, sR-14*d, plazaY-8*d, sR-4*d, plazaY, 32, 34, 50, 0.94)
		drawFlyingEaveRoof(sR-9*d, 7.0*d, plazaY-8*d, 3.6*d)

		gateX := sR - sSpan*0.185
		for _, cx := range [4]float64{gateX - 10.5*d, gateX - 5.2*d, gateX + 5.2*d, gateX + 10.5*d} {
			fillRect(foreground, cx-0.7*d, plazaY-15*d, cx+0.7*d, plazaY, 146, 33, 41, 0.96)
			fillRect(foreground, cx-1.1*d, plazaY-2.0*d, cx+1.1*d, plazaY, 64, 70, 90, 0.96)
		}
		fillRect(foreground, gateX-11.2*d, plazaY-14.2*d, gateX+11.2*d, plazaY-12.0*d, 217, 54, 50, 0.97)
		fillRect(foreground, gateX-4.2*d, plazaY-14.0*d, gateX+4.2*d, plazaY-12.2*d, 243, 198, 106, 0.94)
		drawFlyingEaveRoof(gateX, 13.0*d, plazaY-15.2*d, 5.2*d)

		teaX := sR - sSpan*0.08
		fillRect(foreground, teaX-14*d, plazaY-19*d, teaX+13*d, plazaY, 36, 36, 52, 0.98)
		fillRect(foreground, teaX-14*d, plazaY-19*d, teaX-9*d, plazaY, 24, 26, 40, 0.60)
		fillRect(foreground, teaX-13.5*d, plazaY-10.2*d, teaX+12.5*d, plazaY-9.2*d, 101, 64, 51, 0.94)
		drawFlyingEaveRoof(teaX-0.5*d, 16.0*d, plazaY-19*d, 7.0*d)
		drawLatticeWindow(teaX-9.5*d, plazaY-16.0*d, teaX-3.5*d, plazaY-10.8*d, 0.94)
		drawLatticeWindow(teaX+3.0*d, plazaY-16.0*d, teaX+9.0*d, plazaY-10.8*d, 0.86)
		drawLatticeWindow(teaX-4.0*d, plazaY-7.5*d, teaX+3.5*d, plazaY-2.8*d, 0.90)

		out.chimneys[out.chimneyCount] = ui.Point{X: float32(teaX + 6*d), Y: float32(plazaY - 23.5*d)}
		out.chimneyCount++

		out.rightStrStart = ui.Point{X: float32(gateX + 8*d), Y: float32(plazaY - 14.5*d)}
		out.rightStrEnd = ui.Point{X: float32(teaX - 11*d), Y: float32(plazaY - 18.0*d)}
		out.rightCracker = ui.Point{X: float32(gateX - 11.5*d), Y: float32(plazaY - 13.8*d)}

		out.eaveLanterns[out.lanternCount] = ui.Point{X: float32(teaX + 12.5*d), Y: float32(plazaY - 18.0*d)}
		out.eaveLanterns[out.lanternCount+1] = ui.Point{X: float32(teaX - 13.0*d), Y: float32(plazaY - 18.0*d)}
		out.lanternCount += 2

		out.glowAnchors[out.glowCount] = ui.Point{X: float32(gateX), Y: float32(plazaY - 19*d)}
		out.glowAnchors[out.glowCount+1] = ui.Point{X: float32(teaX), Y: float32(plazaY - 25*d)}
		out.glowCount += 2
	}

	// 4b. Warm orange-amber ambient glow beneath eaves & catenary ropes for hanging lantern strings.
	fgVC := newVecCanvas(foreground, sd)
	for _, lp := range out.eaveLanterns[:out.lanternCount] {
		fgVC.fillRotatedEllipseShader(float64(lp.X)/d, float64(lp.Y)/d+3.5, 11.0, 8.0, 0, func(nx, ny float64) rgbaCol {
			r2 := nx*nx + ny*ny
			return rgbaCol{255, 142, 68, 0.16 * math.Exp(-2.4*r2)}
		})
	}
	drawCatenaryRope := func(p0, p1 ui.Point, sag float64) {
		if p0.X == 0 && p1.X == 0 {
			return
		}
		x0, y0 := float64(p0.X)/d, float64(p0.Y)/d
		x1, y1 := float64(p1.X)/d, float64(p1.Y)/d
		ctrl := vec2{(x0 + x1) * 0.5, (y0+y1)*0.5 + sag}
		pts := sampleQuadBezier(vec2{x0, y0}, ctrl, vec2{x1, y1}, 14)
		fgVC.strokeVariableCurve(pts, func(_ float64) float64 { return 0.42 }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{243, 198, 106, 0.65}
		})
	}
	drawCatenaryRope(out.leftStrStart, out.leftStrEnd, 7.0)
	drawCatenaryRope(out.rightStrStart, out.rightStrEnd, 6.0)

	// 5. Flanking drum anchors (left/right transition zones 8% each) & central 7 Plum Blossom Poles (34%).
	out.leftDrumPos = ui.Point{X: float32(sL + sSpan*0.295), Y: float32(plazaY)}
	out.rightDrumPos = ui.Point{X: float32(sR - sSpan*0.295), Y: float32(plazaY)}
	if out.glowCount+2 <= len(out.glowAnchors) {
		out.glowAnchors[out.glowCount] = out.leftDrumPos
		out.glowAnchors[out.glowCount+1] = out.rightDrumPos
		out.glowCount += 2
	}

	// Contact shadow along ground bases for buildings and drums.
	for _, bx := range []float64{float64(out.leftDrumPos.X), float64(out.rightDrumPos.X)} {
		fillRect(foreground, bx-10*d, plazaY-0.5*d, bx+10*d, plazaY+1.5*d, 10, 12, 18, 0.42)
	}

	poleHeights := [7]float64{7, 12, 17, 23, 17, 12, 7}
	poleSpan := sSpan * 0.30
	poleStart := sL + (sSpan-poleSpan)*0.5
	for i := 0; i < 7; i++ {
		px := float32(poleStart + poleSpan*(float64(i)/6.0))
		phLog := float32(poleHeights[i]) * key.density
		out.poles[i] = ui.Point{X: px, Y: float32(plazaY) - phLog}
		out.poleHeights[i] = phLog
		// Stone pedestal base resting on bluestone plaza
		fillRect(foreground, float64(px)-3.4*d, plazaY-2.2*d, float64(px)+3.4*d, plazaY+0.5*d, 72, 80, 102, 0.98)
		fillRect(foreground, float64(px)-4.2*d, plazaY-0.2*d, float64(px)+4.2*d, plazaY+1.2*d, 10, 12, 18, 0.38)
	}

	out.backdrop = art.FreezeImage(backdrop)
	out.foreground = art.FreezeImage(foreground)
	return out
}

// buildLunarPoleSprites pre-renders a wooden Plum Blossom Pole with a perspective oval cap,
// thick crimson lacquer collar, subtle antique-gold rim, longitudinal wood grain, and a flowing side ribbon.
func buildLunarPoleSprites(scale, density float32) lunarPoleSprites {
	if scale <= 0 || density <= 0 {
		return lunarPoleSprites{}
	}
	const lw, lh = 20.0, 26.0
	tw := float32(lw) * density
	th := float32(lh) * density
	pw := max(1, int(math.Ceil(float64(tw*scale))))
	ph := max(1, int(math.Ceil(float64(th*scale))))
	sd := float64(scale) * float64(density)

	img := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	c := newVecCanvas(img, sd)
	cx := lw * 0.5

	// 1. Wooden shaft with longitudinal grain & side shading.
	for py := 0; py < ph; py++ {
		ly := (float64(py) + 0.5) / sd
		if ly < 3.0 {
			continue
		}
		for px := 0; px < pw; px++ {
			lx := (float64(px) + 0.5) / sd
			dx := math.Abs(lx - cx)
			if dx <= 2.7 {
				cov := art.Smoothstep(2.7, 2.25, dx)
				grain := 0.85 + 0.15*math.Sin((lx-3.0)*3.2)
				sideShade := 1.0 - 0.24*(lx-cx)/2.7
				r, g, b := 101*grain*sideShade, 64*grain*sideShade, 51*grain*sideShade
				if ly >= 4.2 && ly <= 5.2 {
					r, g, b = 44, 46, 58 // dark iron collar
				} else if ly > 5.2 && ly <= 6.2 {
					r, g, b = 185, 42, 42 // crimson knot band around shaft
				}
				art.SetBlendPixel(c.img, px, py, r, g, b, 0.98*cov)
			}
		}
	}

	// 2. Flowing crimson silk ribbon fluttering out to the right side of the shaft.
	ribbonPts := sampleQuadBezier(vec2{cx + 2.1, 5.7}, vec2{cx + 6.4, 7.6}, vec2{cx + 7.8, 12.2}, 14)
	c.strokeVariableCurve(ribbonPts, func(u float64) float64 {
		return 1.35 - 0.55*u
	}, func(u, v, _ float64) rgbaCol {
		shade := 0.88 + 0.12*math.Cos(v*2.2)
		return rgbaCol{215 * shade, 52 * shade, 48 * shade, 0.95 * (1.0 - 0.15*u)}
	})

	// 3. Thick crimson lacquer cap + dark bevel underside + perspective oval top + antique-gold rim.
	const capRx = 7.4
	const capTopY = 2.0
	const capH = 3.4
	for py := 0; py < ph; py++ {
		ly := (float64(py) + 0.5) / sd
		if ly < capTopY-2.2 || ly > capTopY+capH+1.2 {
			continue
		}
		for px := 0; px < pw; px++ {
			lx := (float64(px) + 0.5) / sd
			dx := lx - cx
			// Cylindrical side of the thick crimson cap
			if ly >= capTopY && ly <= capTopY+capH {
				if math.Abs(dx) <= capRx {
					// Bottom edge curves gently like a perspective cylinder
					bottomEdge := capTopY + capH - 0.55*(1.0-(dx*dx)/(capRx*capRx))
					if ly <= bottomEdge+0.4 {
						cov := art.Smoothstep(capRx, capRx-0.5, math.Abs(dx)) * art.Smoothstep(bottomEdge+0.4, bottomEdge-0.2, ly)
						sideLit := 1.0 - 0.25*(dx/capRx)
						r, g, b := 168*sideLit, 36*sideLit, 40*sideLit
						// Dark bevel underside
						if ly > bottomEdge-0.75 {
							r, g, b = 88, 22, 26
						} else if ly < capTopY+0.95 {
							// Subtle antique-gold collar rim (#C9A45A)
							r, g, b = 201*sideLit, 164*sideLit, 90*sideLit
						}
						art.SetBlendPixel(c.img, px, py, r, g, b, 0.99*cov)
					}
				}
			}
			// Perspective oval top surface (rx=7.4, ry=2.0)
			elDist := math.Hypot(dx/capRx, (ly-capTopY)/2.0)
			if elDist <= 1.05 {
				cov := art.Smoothstep(1.05, 0.92, elDist)
				// Warm wood/lacquer top with soft antique-gold outer rim
				r, g, b := 124.0, 78.0, 62.0
				if elDist > 0.78 {
					r, g, b = 201, 164, 90 // antique-gold #C9A45A
				} else {
					highlight := 1.0 - 0.18*elDist
					r, g, b = r*highlight, g*highlight, b*highlight
				}
				art.SetBlendPixel(c.img, px, py, r, g, b, 0.99*cov)
			}
		}
	}

	uiImg := art.FreezeImage(c.img)
	return lunarPoleSprites{
		scale:   scale,
		density: density,
		img:     uiImg,
		pxW:     pw,
		pxH:     ph,
		width:   tw,
		height:  th,
	}
}

// Reveal the top of each pole down to its individual plaza contact.
func (e *lunarNewYearEffect) poleNode(frame decoration.Frame) *woxview.Node {
	root := &woxview.Node{Key: "poles", Type: woxview.NodeStack}
	plaza := frame.Size.Height - e.scenery.height + e.scenery.plazaY
	for i := 0; i < 7; i++ {
		h := e.scenery.poleHeights[i]
		bounds := ui.Rect{X: e.scenery.poles[i].X - e.poles.width*0.5, Y: plaza - h, Width: e.poles.width, Height: e.poles.height}
		clip := bounds
		clip.Height = h
		root.Children = append(root.Children, woxview.SampledSprite(woxview.SpriteProps{Source: woxview.MemoryImage(e.poles.img), Columns: 1, Rows: 1, Paused: true}, func(time.Duration) woxview.SpritePose { return woxview.SpritePose{Bounds: bounds, Clip: clip} }))
	}
	return root
}
