package newyear

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/internal/art"
	"wox/ui/launcher/decoration/internal/fireworks"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

const (
	trainSceneHeight   = 52.0 // Taller scenery band so stone viaduct arches & snowy mountains have real depth.
	trainRailOffset    = 14.0 // Rail sits 14 logical px above window top edge for genuine tall stone arches.
	bridgeWaterHeight  = 3.2  // Translucent faint-blue lake water along the bottom of the viaduct arches.
	trainPineSize      = 26
	trainTrackMargin   = 6
	trainLogicalW      = 158.0
	trainLogicalH      = 24.0
	trainChimneyX      = 127.8 // Smokestack tip X in right-facing train logical coords (at base signCarLogicalW=21).
	trainChimneyY      = 4.2   // Smokestack tip Y in right-facing train logical coords.
	trainAnimFrames    = 4
	newYearGreetingKey = "i18n:ui_holiday_decoration_new_year_greeting"

	trainCyclePeriod = 18.0 // Seconds between passes.
	trainCrossDur    = 11.5 // Seconds to cross the window.
	trainCycleOffset = 1.0  // Starts entering shortly after opening.

	fishCyclePeriod = 14.5 // Occasional leap every ~14.5s from a rotating arch bay.
	fishCycleOffset = 6.0  // First leap appears around t = 8.5s; t = 14.5s stays quiet.
	fishJumpDur     = 0.82 // Parabolic leap arc duration.
	fishSplashDur   = 0.45 // Re-entry splash duration.
	fishSpriteSize  = 16.0 // Logical square tile size.
	fishPoseCount   = 3    // 0: rising (+34 deg), 1: apex (arched horizontal), 2: diving (-34 deg).
)

type newYearSceneKey struct {
	width, scale, density, radius float32
	darkTheme                     bool
}

type newYearScenery struct {
	mountains     *ui.Image
	foreground    *ui.Image
	trackPine     *ui.Image // Narrow strips use pines when there is no room for tunnels.
	tunnelShade   *ui.Image
	height        float32
	cabinChimneys [2]ui.Point // Logical coordinates relative to scenery strip top-left.
	cabinCount    int
	snowPeaks     []ui.Point // Mountain snow peak anchors in scenery logical coordinates.
	pineCrowns    []ui.Point // Pine cluster crown anchors in scenery logical coordinates.
	bridgeL       float64
	bridgeR       float64
	bayW          float64
	archCount     int
	validBridge   bool
}

type newYearTrainSprites struct {
	scale, density   float32
	year             int
	yearStr          string
	greeting         string
	atlas            *ui.Image // 2 columns (0=right, 1=left) x 4 rows (animation frames 0..3)
	tileW, tileH     int       // Physical pixel dimensions of one train frame tile
	width, height    float32
	yearCarLogicalW  float64
	greetCarLogicalX float64
	greetCarLogicalW float64
	totalLogicalW    float64
	chimneyLogicalX  float64
	yearTextStyle    ui.TextStyle
	yearTextW        float32
	yearTextH        float32
	greetTextStyle   ui.TextStyle
	greetTextW       float32
	greetTextH       float32
}

type newYearFishSprites struct {
	scale, density float32
	atlas          *ui.Image // 3 columns (poses) x 2 rows (row 0 = rightward, row 1 = leftward)
	tilePx         int       // Physical pixel size of each square tile
}

func celebrationYear(now time.Time) int {
	if now.IsZero() {
		now = time.Now()
	}
	if now.Month() >= time.July {
		return now.Year() + 1
	}
	return now.Year()
}

func trainTrackBounds(width, density, radius float32) (left, right float32, ok bool) {
	corner := max(float32(0), radius)
	left = corner + trainTrackMargin*density
	right = width - corner - trainTrackMargin*density
	return left, right, right-left >= 60*density
}

// Keep both signs and the steam inside the tunnel mouths or the fallback pines.
func trainVisibleBounds(left, right, density float32) (float32, float32) {
	inset := tunnelInset(right-left, density)
	if inset == 0 {
		inset = (right - left) * 0.1
	}
	return left + inset, right - inset
}

var (
	farMountainKnots = [][2]float64{
		{0.00, 12}, {0.07, 25}, {0.13, 35}, {0.19, 23}, {0.25, 31}, {0.32, 20},
		{0.40, 14}, {0.48, 19}, {0.55, 13}, {0.63, 18}, {0.70, 24}, {0.77, 34},
		{0.84, 24}, {0.91, 30}, {0.96, 19}, {1.00, 11},
	}
	midMountainKnots = [][2]float64{
		{0.00, 9}, {0.08, 19}, {0.16, 26}, {0.23, 17}, {0.30, 22}, {0.38, 13},
		{0.46, 10}, {0.54, 13}, {0.62, 11}, {0.71, 21}, {0.79, 27}, {0.86, 18},
		{0.93, 23}, {1.00, 9},
	}
	nearMountainKnots = [][2]float64{
		{0.00, 7}, {0.09, 15}, {0.18, 18}, {0.26, 12}, {0.35, 9},
		{0.50, 8}, {0.65, 9}, {0.74, 15}, {0.83, 18}, {0.92, 13}, {1.00, 7},
	}
)

func bridgeArchParams(tLeft, tSpan, railY, lh, d float64) (bridgeL, bridgeR float64, archCount int, bayW, archRx, archRy, archSpringY float64) {
	bridgeL = tLeft + 0.28*tSpan
	bridgeR = tLeft + 0.72*tSpan
	bridgeSpan := bridgeR - bridgeL
	archCount = max(4, min(6, int(math.Round(bridgeSpan/(54*d)))))
	bayW = bridgeSpan / float64(archCount)
	archRx = bayW * 0.40
	archCrownY := railY + 2.6*d
	archSpringY = lh - 4.0*d
	archRy = max(2.0*d, archSpringY-archCrownY)
	return
}

func bridgeArchMask(lx, ly, bridgeL, bayW, archRx, archRy, archSpringY, d float64) (solidAlpha, rimAlpha float64) {
	if archRx <= 1.5*d || archRy <= 1.0*d {
		return 1, 0
	}
	inBay := (lx - bridgeL) / bayW
	bayIdx := math.Floor(inBay)
	bayCenter := bridgeL + (bayIdx+0.5)*bayW
	dx := lx - bayCenter
	if math.Abs(dx) >= archRx+1.5*d || ly < archSpringY-archRy-1.5*d {
		return 1, 0
	}
	if ly <= archSpringY {
		eDist := math.Hypot(dx/archRx, (archSpringY-ly)/archRy)
		aa := 0.7 / min(archRx, archRy)
		solidAlpha = art.Smoothstep(1-aa, 1+aa, eDist)
		rimAlpha = art.Smoothstep(1.3*d/archRy, 0, math.Abs(eDist-1)) * solidAlpha
		return solidAlpha, rimAlpha
	}
	solidAlpha = art.Smoothstep(archRx-0.5, archRx+0.5, math.Abs(dx))
	rimAlpha = art.Smoothstep(1.3*d, 0, math.Abs(math.Abs(dx)-archRx)) * solidAlpha
	return solidAlpha, rimAlpha
}

// buildNewYearScenery pre-renders the 3-layer snowy mountain range (behind fireworks)
// and the foreground railway world (clustered pines, mountain cabins, snowy embankments,
// classic 4-6 arch stone viaduct, track, and lanterns).
func buildNewYearScenery(key newYearSceneKey) newYearScenery {
	if key.width <= 0 || key.scale <= 0 || key.density <= 0 {
		return newYearScenery{}
	}
	logicalH := float32(trainSceneHeight) * key.density
	w := max(1, int(math.Ceil(float64(key.width*key.scale))))
	h := max(1, int(math.Ceil(float64(logicalH*key.scale))))

	trackLeft, trackRight, ok := trainTrackBounds(key.width, key.density, key.radius)
	if !ok {
		return newYearScenery{}
	}

	d := float64(key.density)
	s := float64(key.scale)
	lh := float64(logicalH)
	tLeft := float64(trackLeft)
	tRight := float64(trackRight)
	tSpan := tRight - tLeft
	railY := lh - trainRailOffset*d
	bridgeL, bridgeR, archCount, bayW, archRx, archRy, archSpringY := bridgeArchParams(tLeft, tSpan, railY, lh, d)

	out := newYearScenery{
		height:      logicalH,
		bridgeL:     bridgeL,
		bridgeR:     bridgeR,
		bayW:        bayW,
		archCount:   archCount,
		validBridge: bayW >= 24*d && archCount > 0,
	}

	// Let the banks run down to the flat part of the launcher rim. Fading
	// stacked mountain and track layers independently leaves a dark vertical edge.
	crest, _ := trainVisibleBounds(trackLeft, trackRight, key.density)
	bankRun := float64(crest - trackLeft)
	margin := trainTrackMargin * d
	bankRise := lh - (railY + 1.8*d)
	bankTop := func(x float64) float64 {
		inset := min(x-tLeft, tRight-x)
		return lh - bankRise*art.Smoothstep(-margin, bankRun, inset)
	}

	// Layer 1: 3-layer jagged alpine snow mountains spanning continuously across the window.
	farKnots := farMountainKnots
	midKnots := midMountainKnots
	nearKnots := nearMountainKnots

	farAlpha, midAlpha, nearAlpha := 0.80, 0.88, 0.94
	if !key.darkTheme {
		farAlpha, midAlpha, nearAlpha = 0.72, 0.82, 0.90
	}

	mtnImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	var prevFarH, prevMidH float64

	for px := 0; px < w; px++ {
		lx := (float64(px) + 0.5) / s
		if lx < tLeft || lx > tRight {
			continue
		}
		taper := art.Smoothstep(0, bankRun+margin, min(lx-tLeft, tRight-lx))
		u := (lx - tLeft) / tSpan

		farH := art.SampleRidgeHeight(u, farKnots, 3.2, 0x101) * d * taper
		midH := art.SampleRidgeHeight(u, midKnots, 2.5, 0x202) * d * taper
		nearH := art.SampleRidgeHeight(u, nearKnots, 1.8, 0x303) * d * taper

		farSlope := farH - prevFarH
		midSlope := midH - prevMidH
		prevFarH, prevMidH = farH, midH

		farTop := lh - farH
		midTop := lh - midH
		nearTop := lh - nearH

		// Localized snowline on taller peaks (wavy, not a uniform line).
		farSnowDepth := 0.0
		if farH > 19.5*d {
			farSnowDepth = (farH - 18.0*d) * (0.48 + 0.14*math.Sin(u*38.0))
		}
		midSnowDepth := 0.0
		if midH > 16.5*d {
			midSnowDepth = (midH - 15.2*d) * (0.42 + 0.14*math.Cos(u*44.0))
		}

		for py := 0; py < h; py++ {
			ly := (float64(py) + 0.5) / s
			var dst color.NRGBA

			if ly >= farTop-0.7 {
				cov := art.Smoothstep(farTop-0.6, farTop+0.6, ly)
				dst = art.BlendOver(dst, 42, 54, 78, cov*farAlpha)
				if farSnowDepth > 0 && ly <= farTop+farSnowDepth {
					snowFade := art.Smoothstep(farTop+farSnowDepth, farTop+farSnowDepth*0.25, ly)
					sr, sg, sb := 210.0, 224.0, 244.0
					if farSlope < 0 {
						sr, sg, sb = 136.0, 156.0, 186.0
					}
					dst = art.BlendOver(dst, sr, sg, sb, cov*snowFade*0.90)
				}
			}

			if ly >= midTop-0.7 {
				cov := art.Smoothstep(midTop-0.6, midTop+0.6, ly)
				dst = art.BlendOver(dst, 28, 39, 62, cov*midAlpha)
				if midSnowDepth > 0 && ly <= midTop+midSnowDepth {
					snowFade := art.Smoothstep(midTop+midSnowDepth, midTop+midSnowDepth*0.25, ly)
					sr, sg, sb := 200.0, 216.0, 238.0
					if midSlope < 0 {
						sr, sg, sb = 126.0, 146.0, 176.0
					}
					dst = art.BlendOver(dst, sr, sg, sb, cov*snowFade*0.85)
				}
			}

			if ly >= nearTop-0.7 {
				cov := art.Smoothstep(nearTop-0.6, nearTop+0.6, ly)
				dst = art.BlendOver(dst, 20, 29, 48, cov*nearAlpha)
			}

			// Carve open bridge arches out of the mountain layer so the desktop background
			// shines cleanly through every arch without being occluded by the foothills.
			if dst.A > 0 && lx >= bridgeL && lx <= bridgeR && ly >= railY+1.5*d {
				solidAlpha, _ := bridgeArchMask(lx, ly, bridgeL, bayW, archRx, archRy, archSpringY, d)
				if solidAlpha <= 0.005 {
					dst = color.NRGBA{}
				} else if solidAlpha < 1 {
					dst.A = art.ClampByte(float64(dst.A) * solidAlpha)
				}
			}

			if dst.A > 0 {
				mtnImg.SetNRGBA(px, py, dst)
			}
		}
	}

	// Anchor prominent mountain snow peaks for firework illumination.
	for _, pk := range [][2]float64{{0.13, 34}, {0.25, 30}, {0.48, 19}, {0.77, 33}, {0.91, 29}} {
		out.snowPeaks = append(out.snowPeaks, ui.Point{
			X: float32(tLeft + pk[0]*tSpan),
			Y: float32(lh - pk[1]*d),
		})
	}

	// Layer 2: Foreground clustered pines, mountain cabins, sloped snowy embankments,
	// classic 4-6 arch stone viaduct bridge, track, and lanterns.
	fgImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	// Four dense asymmetric pine clusters (back-to-front depth shades, snow pillows, tiny warm lights).
	type pineSpec struct {
		x      float64
		h, w   float64
		shade  int
		snow   bool
		lights bool
	}
	leftOuterW := max(1.0, (bridgeL-tLeft)*0.45)
	leftFlankW := max(1.0, (bridgeL-tLeft)*0.42)
	rightFlankW := max(1.0, (tRight-bridgeR)*0.42)
	rightOuterW := max(1.0, (tRight-bridgeR)*0.45)

	var pines []pineSpec
	addCluster := func(startX, spanW float64, count int, seed uint64, lightIdx int) {
		for i := 0; i < count; i++ {
			f := (float64(i) + 0.5) / float64(count)
			px := startX + f*spanW + (art.Noise(int64(i), seed)-0.5)*7*d
			ph := (11.0 + 13.5*art.Noise(int64(i), seed^0x11)) * d
			pw := 0.34 + 0.16*art.Noise(int64(i), seed^0x22)
			pines = append(pines, pineSpec{
				x:      px,
				h:      ph,
				w:      pw,
				shade:  i % 3,
				snow:   art.Noise(int64(i), seed^0x33) > 0.52,
				lights: i == lightIdx,
			})
		}
	}
	addCluster(tLeft, leftOuterW+10*d, 6, 0x4101, 2)
	addCluster(bridgeL-leftFlankW-4*d, leftFlankW, 4, 0x4202, -1)
	addCluster(bridgeR+4*d, rightFlankW, 5, 0x4303, 2)
	addCluster(tRight-10*d-rightOuterW, rightOuterW+10*d, 6, 0x4404, 3)

	for _, p := range pines {
		inset := min(p.x-tLeft, tRight-p.x)
		taper := art.Smoothstep(0, bankRun+margin, inset)
		height := p.h * (0.32 + 0.68*taper)
		drawPineTree(fgImg, p.x, bankTop(p.x)+(1-taper)*2*d, height, p.w, s, d, p.shade, p.snow, p.lights)
	}
	for _, cu := range []float64{0.08, 0.22, 0.78, 0.92} {
		out.pineCrowns = append(out.pineCrowns, ui.Point{
			X: float32(tLeft + cu*tSpan),
			Y: float32(railY - 12*d),
		})
	}

	// Two cozy snow-roofed mountain cabins with warm windows and chimneys.
	cab1X := tLeft + 0.14*tSpan
	cab2X := tLeft + 0.84*tSpan
	out.cabinChimneys[0] = drawMountainCabin(fgImg, cab1X, railY+1.5*d, 17.0*d, 8.5*d, 6.5*d, s, d)
	out.cabinChimneys[1] = drawMountainCabin(fgImg, cab2X, railY+1.5*d, 14.5*d, 7.5*d, 5.8*d, s, d)
	out.cabinCount = 2

	// Sloped snowy embankments outside [bridgeL, bridgeR].
	for px := 0; px < w; px++ {
		lx := (float64(px) + 0.5) / s
		if lx >= bridgeL && lx <= bridgeR {
			continue
		}
		topY := bankTop(lx)
		if topY >= lh {
			continue
		}
		edgeFade := art.Smoothstep(0, 2*d, lh-topY)
		for py := int(math.Floor((topY - 0.6*d) * s)); py < h; py++ {
			ly := (float64(py) + 0.5) / s
			cov := art.Smoothstep(topY-0.5, topY+0.5, ly)
			if cov <= 0.005 {
				continue
			}
			art.SetBlendPixel(fgImg, px, py, 24, 32, 48, cov*0.94*edgeFade)
			if ly <= topY+1.8*d {
				snowCov := art.Smoothstep(topY+1.8*d, topY+0.3*d, ly) * cov
				art.SetBlendPixel(fgImg, px, py, 194, 212, 234, snowCov*0.52*edgeFade)
			}
		}
	}

	// Classic 4-6 arch stone viaduct bridge across [bridgeL, bridgeR] with tall wide open arches
	// and a translucent faint-blue winter lake along the bottom of the arches.
	deckBottom := railY + 2.2*d
	bridgeTop := railY - 0.4*d
	waterTop := lh - bridgeWaterHeight*d

	minBX := max(0, int(math.Floor(bridgeL*s))-1)
	maxBX := min(w-1, int(math.Ceil(bridgeR*s))+1)
	minBY := max(0, int(math.Floor(bridgeTop*s))-1)
	for py := minBY; py < h; py++ {
		ly := (float64(py) + 0.5) / s
		for px := minBX; px <= maxBX; px++ {
			lx := (float64(px) + 0.5) / s
			if lx < bridgeL || lx > bridgeR {
				continue
			}
			cutoutAlpha, rimAlpha := bridgeArchMask(lx, ly, bridgeL, bayW, archRx, archRy, archSpringY, d)

			// Glassy translucent lake water inside the lower portion of open arches.
			if cutoutAlpha < 0.995 && ly >= waterTop-0.5*d {
				openFrac := 1 - cutoutAlpha
				waterCov := art.Smoothstep(waterTop-0.4*d, waterTop+0.4*d, ly)
				waterDepth := min(1, max(0, (ly-waterTop)/(bridgeWaterHeight*d)))
				edgeBankFade := art.Smoothstep(bridgeL, bridgeL+4*d, lx) * art.Smoothstep(bridgeR, bridgeR-4*d, lx)
				wr := 68.0 - 36.0*waterDepth
				wg := 136.0 - 58.0*waterDepth
				wb := 196.0 - 64.0*waterDepth
				wa := (0.56 + 0.18*waterDepth) * waterCov * openFrac * edgeBankFade
				art.SetBlendPixel(fgImg, px, py, wr, wg, wb, wa)

				// Broken icy-blue waterline shimmer + faint secondary ripple.
				shimmerMod := 0.55 + 0.45*math.Sin(lx*0.45/d)
				line1 := art.Smoothstep(0.42*d, 0, math.Abs(ly-(waterTop+0.35*d))) * shimmerMod
				line2 := art.Smoothstep(0.35*d, 0, math.Abs(ly-(waterTop+1.6*d))) * (0.45 + 0.45*math.Cos(lx*0.32/d))
				shimmerA := max(line1*0.48, line2*0.24) * openFrac * edgeBankFade
				if shimmerA > 0.01 {
					art.SetBlendPixel(fgImg, px, py, 176, 222, 250, shimmerA)
				}
			}

			if cutoutAlpha <= 0.005 {
				continue
			}

			if ly >= bridgeTop && ly <= deckBottom {
				cov := art.Smoothstep(bridgeTop-0.5, bridgeTop+0.4, ly)
				art.SetBlendPixel(fgImg, px, py, 38, 45, 64, cov*0.95)
				if ly <= railY+0.3*d {
					art.SetBlendPixel(fgImg, px, py, 132, 146, 174, cov*0.42)
				}
			} else if ly > deckBottom {
				art.SetBlendPixel(fgImg, px, py, 30, 36, 52, 0.96*cutoutAlpha)
				if rimAlpha > 0.01 {
					art.SetBlendPixel(fgImg, px, py, 102, 116, 144, 0.60*rimAlpha)
				}
				// Soft waterline collar where each stone pier meets the lake surface.
				if cutoutAlpha > 0.25 && math.Abs(ly-waterTop) <= 0.45*d {
					collar := art.Smoothstep(0.45*d, 0, math.Abs(ly-waterTop)) * cutoutAlpha
					art.SetBlendPixel(fgImg, px, py, 140, 186, 224, 0.34*collar)
				}
			}
		}
	}

	inset := tunnelInset(trackRight-trackLeft, key.density)
	fadeStart, fadeEnd := 0.0, 10*d
	if inset > 0 {
		drawTunnels(fgImg, tLeft, tRight, railY, float64(inset), s, d)
		out.tunnelShade = buildTunnelShade(float64(inset), s, d)
	} else {
		// Keep the short track on the bank crest behind the pine trunks.
		fadeStart, fadeEnd = bankRun*0.6, bankRun
		pinePx := int(math.Ceil(trainPineSize * d * s))
		pine := image.NewNRGBA(image.Rect(0, 0, pinePx, pinePx))
		drawPineTree(pine, trainPineSize*d/2, trainPineSize*d, 24*d, 0.4, float64(pinePx)/(trainPineSize*d), d, 2, false, false)
		out.trackPine = art.FreezeImage(pine)
	}

	// Lay the rails over the banks, fading into the same shadows as the train.
	railLeft, railRight := tLeft+float64(inset), tRight-float64(inset)
	minTX := max(0, int(math.Floor(railLeft*s))-1)
	maxTX := min(w-1, int(math.Ceil(railRight*s))+1)
	minTY := max(0, int(math.Floor((railY-0.8*d)*s)))
	maxTY := min(h-1, int(math.Ceil((railY+2.4*d)*s)))
	for py := minTY; py <= maxTY; py++ {
		ly := (float64(py) + 0.5) / s
		for px := minTX; px <= maxTX; px++ {
			lx := (float64(px) + 0.5) / s
			fade := art.Smoothstep(fadeStart, fadeEnd, min(lx-railLeft, railRight-lx))
			if fade <= 0.002 {
				continue
			}
			if ly >= railY+0.5*d && ly <= railY+1.8*d {
				art.SetBlendPixel(fgImg, px, py, 24, 30, 44, 0.90*fade)
				modX := math.Mod(lx-tLeft, 4.2*d)
				if modX < 1.5*d && ly >= railY+0.9*d {
					art.SetBlendPixel(fgImg, px, py, 64, 74, 96, 0.45*fade)
				}
			}
			railCov := art.Smoothstep(0.65*d, 0.1*d, math.Abs(ly-railY))
			if railCov > 0.01 {
				art.SetBlendPixel(fgImg, px, py, 162, 176, 202, 0.55*railCov*fade)
			}
		}
	}

	// Two miniature trackside signal lanterns flanking the viaduct bridge.
	for _, postX := range []float64{bridgeL - 5*d, bridgeR + 5*d} {
		drawTrackLantern(fgImg, postX, railY, s, d)
	}

	out.mountains = art.FreezeImage(mtnImg)
	out.foreground = art.FreezeImage(fgImg)
	return out
}

func drawPineTree(img *image.NRGBA, cx, baseY, height, widthRatio, scale, density float64, shade int, snow, lights bool) {
	tiers := 4
	if height > 17*density {
		tiers = 5
	}
	trunkH := height * 0.22
	trunkW := 1.1 * density
	maxHalf := height * widthRatio
	minX := max(0, int(math.Floor((cx-maxHalf-1)*scale)))
	maxX := min(img.Bounds().Dx()-1, int(math.Ceil((cx+maxHalf+1)*scale)))
	minY := max(0, int(math.Floor((baseY-height-1)*scale)))
	maxY := min(img.Bounds().Dy()-1, int(math.Ceil(baseY*scale)))

	baseColors := [3][3]float64{
		{22, 38, 56}, // #162638
		{28, 49, 69}, // #1C3145
		{17, 32, 48}, // #112030
	}
	col := baseColors[shade%3]

	for py := minY; py <= maxY; py++ {
		ly := (float64(py) + 0.5) / scale
		for px := minX; px <= maxX; px++ {
			lx := (float64(px) + 0.5) / scale
			dx := math.Abs(lx - cx)
			if ly >= baseY-trunkH && ly <= baseY && dx <= trunkW*0.5 {
				art.SetBlendPixel(img, px, py, 20, 24, 34, 0.94)
			}
			for t := 0; t < tiers; t++ {
				frac := float64(t) / float64(tiers)
				tierTop := baseY - height*(0.98-frac*0.58)
				tierBot := tierTop + height*(0.32+0.04*float64(t))
				if ly < tierTop-0.5 || ly > tierBot+0.5 {
					continue
				}
				u := min(1, max(0, (ly-tierTop)/(tierBot-tierTop)))
				halfW := maxHalf * (0.42 + 0.58*frac) * (0.18 + 0.82*u)
				cov := art.Smoothstep(halfW+0.5, halfW-0.5, dx)
				if cov > 0.01 {
					art.SetBlendPixel(img, px, py, col[0], col[1], col[2], cov*0.95)
					if snow && u < 0.30 && dx < halfW*0.86 {
						snowCov := (1 - u/0.30) * cov
						art.SetBlendPixel(img, px, py, 206, 222, 242, snowCov*0.74)
					}
				}
			}
		}
	}

	if lights {
		for li := 0; li < 3; li++ {
			lx := cx + float64(li-1)*maxHalf*0.32
			ly := baseY - height*(0.35+0.20*float64(li%2))
			ix0 := max(0, int(math.Floor((lx-2.6*density)*scale)))
			ix1 := min(img.Bounds().Dx()-1, int(math.Ceil((lx+2.6*density)*scale)))
			iy0 := max(0, int(math.Floor((ly-2.6*density)*scale)))
			iy1 := min(img.Bounds().Dy()-1, int(math.Ceil((ly+2.6*density)*scale)))
			for py := iy0; py <= iy1; py++ {
				pyL := (float64(py) + 0.5) / scale
				for px := ix0; px <= ix1; px++ {
					pxL := (float64(px) + 0.5) / scale
					dist := math.Hypot(pxL-lx, pyL-ly)
					if dist <= 2.6*density {
						g := math.Exp(-3.0 * math.Pow(dist/(2.6*density), 2))
						art.SetBlendPixel(img, px, py, 255, 224, 138, g*0.52)
					}
					if dist <= 0.85*density {
						art.SetBlendPixel(img, px, py, 255, 242, 196, art.Smoothstep(0.85*density, 0.2*density, dist)*0.95)
					}
				}
			}
		}
	}
}

func drawMountainCabin(img *image.NRGBA, cx, baseY, cabW, wallH, roofH, scale, density float64) ui.Point {
	halfW := cabW * 0.5
	roofOverhang := 1.6 * density
	roofTop := baseY - wallH - roofH
	wallTop := baseY - wallH
	chimX := cx + halfW*0.38
	chimTop := roofTop + roofH*0.18 - 2.4*density

	minX := max(0, int(math.Floor((cx-halfW-roofOverhang-2)*scale)))
	maxX := min(img.Bounds().Dx()-1, int(math.Ceil((cx+halfW+roofOverhang+2)*scale)))
	minY := max(0, int(math.Floor((chimTop-2)*scale)))
	maxY := min(img.Bounds().Dy()-1, int(math.Ceil((baseY+1)*scale)))

	for py := minY; py <= maxY; py++ {
		ly := (float64(py) + 0.5) / scale
		for px := minX; px <= maxX; px++ {
			lx := (float64(px) + 0.5) / scale
			dx := math.Abs(lx - cx)

			// Stone chimney
			if lx >= chimX-1.0*density && lx <= chimX+1.0*density && ly >= chimTop && ly <= wallTop {
				art.SetBlendPixel(img, px, py, 56, 60, 74, 0.96)
			}

			// Timber walls
			if dx <= halfW && ly >= wallTop && ly <= baseY {
				r, g, b := 62.0, 46.0, 43.0
				if math.Mod(ly, 1.8*density) < 0.45*density {
					r, g, b = 46.0, 34.0, 32.0
				}
				art.SetBlendPixel(img, px, py, r, g, b, 0.97)
			}

			// Steep pitched gable roof + thick winter snow cap
			if ly >= roofTop-1.2*density && ly <= wallTop+0.8*density {
				u := min(1, max(0, (ly-roofTop)/(wallTop-roofTop)))
				rHalf := (halfW + roofOverhang) * u
				cov := art.Smoothstep(rHalf+0.4, rHalf-0.4, dx)
				if cov > 0.01 {
					art.SetBlendPixel(img, px, py, 48, 36, 38, cov*0.97)
					// Thick snow blanket on roof
					if ly <= roofTop+(wallTop-roofTop)*0.72 || dx > rHalf-2.2*density {
						snowHalf := rHalf + 0.4*density
						if dx <= snowHalf && ly <= roofTop+(wallTop-roofTop)*u*0.95+1.4*density {
							slopeDist := math.Abs(dx - rHalf)
							if slopeDist < 2.2*density || ly < roofTop+2.0*density {
								art.SetBlendPixel(img, px, py, 220, 232, 248, cov*0.94)
							}
						}
					}
				}
			}
		}
	}

	// Two warm-yellow glowing cabin windows with soft outer halo.
	winY0 := wallTop + wallH*0.26
	winY1 := wallTop + wallH*0.66
	for _, wx := range []float64{cx - cabW*0.22, cx + cabW*0.22} {
		wx0, wx1 := wx-1.4*density, wx+1.4*density
		wy := (winY0 + winY1) * 0.5
		ix0 := max(0, int(math.Floor((wx-3.5*density)*scale)))
		ix1 := min(img.Bounds().Dx()-1, int(math.Ceil((wx+3.5*density)*scale)))
		iy0 := max(0, int(math.Floor((wy-3.5*density)*scale)))
		iy1 := min(img.Bounds().Dy()-1, int(math.Ceil((wy+3.5*density)*scale)))
		for py := iy0; py <= iy1; py++ {
			ly := (float64(py) + 0.5) / scale
			for px := ix0; px <= ix1; px++ {
				lx := (float64(px) + 0.5) / scale
				dist := math.Hypot(lx-wx, ly-wy)
				if dist <= 3.5*density {
					art.SetBlendPixel(img, px, py, 255, 210, 110, 0.36*math.Exp(-2.4*math.Pow(dist/(3.5*density), 2)))
				}
				if lx >= wx0 && lx <= wx1 && ly >= winY0 && ly <= winY1 {
					art.SetBlendPixel(img, px, py, 255, 190, 70, 0.98)
					if lx >= wx0+0.4*density && lx <= wx1-0.4*density && ly >= winY0+0.4*density && ly <= winY1-0.4*density {
						art.SetBlendPixel(img, px, py, 255, 242, 184, 0.98)
					}
				}
			}
		}
	}

	return ui.Point{X: float32(chimX), Y: float32(chimTop)}
}

func drawTrackLantern(img *image.NRGBA, postX, railY, scale, density float64) {
	lampY := railY - 5.2*density
	glowR := 4.5 * density
	minX := max(0, int(math.Floor((postX-glowR)*scale)))
	maxX := min(img.Bounds().Dx()-1, int(math.Ceil((postX+glowR)*scale)))
	minY := max(0, int(math.Floor((lampY-glowR)*scale)))
	maxY := min(img.Bounds().Dy()-1, int(math.Ceil((railY+1.5*density)*scale)))

	for py := minY; py <= maxY; py++ {
		ly := (float64(py) + 0.5) / scale
		for px := minX; px <= maxX; px++ {
			lx := (float64(px) + 0.5) / scale
			dx := lx - postX
			if ly >= lampY && ly <= railY+1.2*density && math.Abs(dx) <= 0.45*density {
				art.SetBlendPixel(img, px, py, 24, 30, 44, 0.92)
			}
			dist := math.Hypot(dx, ly-lampY)
			if dist <= glowR {
				glow := math.Exp(-3.2*math.Pow(dist/glowR, 2)) * art.Smoothstep(glowR, glowR*0.3, dist)
				art.SetBlendPixel(img, px, py, 255, 218, 128, glow*0.42)
			}
			if dist <= 1.1*density {
				core := art.Smoothstep(1.1*density, 0.2*density, dist)
				art.SetBlendPixel(img, px, py, 255, 236, 176, core*0.95)
			}
		}
	}
}

func formatNewYearGreeting(tpl string) string {
	if tpl == "" || tpl == newYearGreetingKey || tpl == "ui_holiday_decoration_new_year_greeting" {
		return "Happy New Year"
	}
	cleaned := strings.TrimSpace(strings.ReplaceAll(tpl, "%s", ""))
	if cleaned == "" {
		return "Happy New Year"
	}
	return cleaned
}

func measureMarqueeText(text string, maxLogicalW float32, density float32, measure func(string, ui.TextStyle) (ui.TextMetrics, error)) (style ui.TextStyle, textW, textH float32) {
	estimate := func(sz float32) (float32, float32) {
		var units float32
		for _, r := range text {
			if r > 0x7F {
				units += 0.95
			} else {
				units += 0.58
			}
		}
		return max(sz, units*sz), sz * 1.18
	}

	style = ui.TextStyle{
		Size:   8.5 * density,
		Weight: ui.FontWeightSemibold,
		Family: ui.FontFamilyUI,
	}
	if measure != nil {
		if m, err := measure(text, style); err == nil && m.Size.Width > 0 {
			textW, textH = m.Size.Width, m.Size.Height
		}
	}
	if textW <= 0 {
		textW, textH = estimate(style.Size)
	}

	if textW > maxLogicalW*density {
		style.Size = 7.5 * density
		textW = 0
		if measure != nil {
			if m, err := measure(text, style); err == nil && m.Size.Width > 0 {
				textW, textH = m.Size.Width, m.Size.Height
			}
		}
		if textW <= 0 {
			textW, textH = estimate(style.Size)
		}
	}
	return style, textW, textH
}

// buildNewYearTrainSprites pre-renders all 4 animated wheel/rod frames x 2 travel
// directions into a single GPU texture atlas (col 0 = right, col 1 = left; rows 0..3 = frames).
// Two rear festive marquee cars display the year and localized New Year greeting separately.
func buildNewYearTrainSprites(scale, density float32, year int, greeting string, measure func(string, ui.TextStyle) (ui.TextMetrics, error)) newYearTrainSprites {
	if scale <= 0 || density <= 0 {
		return newYearTrainSprites{}
	}
	yearStr := strconv.Itoa(year)
	yearStyle, yearTextW, yearTextH := measureMarqueeText(yearStr, 30, density, measure)
	greetStyle, greetTextW, greetTextH := measureMarqueeText(greeting, 72, density, measure)

	yearCarLogicalW := min(36.0, max(26.0, float64(yearTextW/density)+8.0))
	greetCarLogicalX := 1.0 + yearCarLogicalW + 2.3
	greetCarLogicalW := min(80.0, max(32.0, float64(greetTextW/density)+10.0))
	bodyShift := (greetCarLogicalX + greetCarLogicalW + 2.3) - 24.0
	totalLogicalW := trainLogicalW + bodyShift
	chimneyLogicalX := trainChimneyX + bodyShift

	tw := float32(totalLogicalW) * density
	th := float32(trainLogicalH) * density
	pw := max(1, int(math.Ceil(float64(tw*scale))))
	ph := max(1, int(math.Ceil(float64(th*scale))))
	sd := float64(scale) * float64(density)

	fillRect := func(dst *image.NRGBA, x0, y0, x1, y1, r, g, b, a float64) {
		ix0 := max(0, int(math.Floor(x0*sd))-1)
		ix1 := min(pw-1, int(math.Ceil(x1*sd))+1)
		iy0 := max(0, int(math.Floor(y0*sd))-1)
		iy1 := min(ph-1, int(math.Ceil(y1*sd))+1)
		for py := iy0; py <= iy1; py++ {
			ly := (float64(py) + 0.5) / sd
			cy := art.Smoothstep(y0-0.25, y0+0.25, ly) * art.Smoothstep(y1+0.25, y1-0.25, ly)
			if cy <= 0.005 {
				continue
			}
			for px := ix0; px <= ix1; px++ {
				lx := (float64(px) + 0.5) / sd
				cx := art.Smoothstep(x0-0.25, x0+0.25, lx) * art.Smoothstep(x1+0.25, x1-0.25, lx)
				if cx > 0.005 {
					art.SetBlendPixel(dst, px, py, r, g, b, a*cx*cy)
				}
			}
		}
	}

	fillCircle := func(dst *image.NRGBA, cx, cy, rad, r, g, b, a float64) {
		ix0 := max(0, int(math.Floor((cx-rad)*sd))-1)
		ix1 := min(pw-1, int(math.Ceil((cx+rad)*sd))+1)
		iy0 := max(0, int(math.Floor((cy-rad)*sd))-1)
		iy1 := min(ph-1, int(math.Ceil((cy+rad)*sd))+1)
		for py := iy0; py <= iy1; py++ {
			ly := (float64(py) + 0.5) / sd
			for px := ix0; px <= ix1; px++ {
				lx := (float64(px) + 0.5) / sd
				dist := math.Hypot(lx-cx, ly-cy)
				cov := art.Smoothstep(rad+0.3, rad-0.3, dist)
				if cov > 0.005 {
					art.SetBlendPixel(dst, px, py, r, g, b, a*cov)
				}
			}
		}
	}

	// 1. Rasterize static right-facing train chassis + wheel casings once.
	baseRight := image.NewNRGBA(image.Rect(0, 0, pw, ph))

	// Prominent warm-golden conical headlight beam projecting forward to totalLogicalW.
	beamStartX := 131.4 + bodyShift
	beamSpan := max(1.0, totalLogicalW-beamStartX)
	for py := 0; py < ph; py++ {
		ly := (float64(py) + 0.5) / sd
		for px := max(0, int(math.Floor((beamStartX-0.4)*sd))); px < pw; px++ {
			lx := (float64(px) + 0.5) / sd
			if lx < beamStartX || lx > totalLogicalW {
				continue
			}
			u := (lx - beamStartX) / beamSpan
			centerY := 10.6 + 3.2*u
			halfH := 1.1 + 7.2*u
			vDist := math.Abs(ly-centerY) / halfH
			if vDist < 1 {
				beam := (1 - u*0.85) * math.Exp(-2.0*vDist*vDist) * art.Smoothstep(1, 0.35, vDist)
				art.SetBlendPixel(baseRight, px, py, 255, 232, 162, 0.52*beam)
			}
		}
	}

	// Rear festive marquee cars: Year Car [1.0, 1.0 + yearCarLogicalW] and Greeting Car [greetCarLogicalX, greetCarLogicalX + greetCarLogicalW].
	signWheels := make([]float64, 0, 5)
	drawMarqueeCar := func(x0, carW float64, hasTailLamp bool) {
		x1 := x0 + carW
		fillRect(baseRight, x0, 6.2, x1, 17.6, 24, 28, 42, 0.97)
		fillRect(baseRight, x0+1.8, 7.6, x1-1.8, 16.2, 66, 48, 32, 0.42) // soft warm inner marquee backdrop
		fillRect(baseRight, x0+0.5, 5.5, x1-0.5, 6.5, 220, 232, 248, 0.90)
		fillRect(baseRight, x0+0.4, 6.7, x1-0.4, 7.3, 232, 193, 112, 0.88)
		fillRect(baseRight, x0+0.4, 16.6, x1-0.4, 17.2, 232, 193, 112, 0.88)
		fillRect(baseRight, x0+0.4, 17.5, x1-0.4, 18.8, 20, 24, 36, 0.96)
		// Tiny warm marquee lights along top & bottom trim
		for bx := x0 + 2.5; bx <= x1-2.5; bx += 6.0 {
			fillCircle(baseRight, bx, 7.0, 0.45, 255, 238, 176, 0.92)
			fillCircle(baseRight, bx, 16.9, 0.45, 255, 238, 176, 0.92)
		}
		if hasTailLamp {
			fillCircle(baseRight, x0+0.6, 14.0, 3.6, 255, 96, 84, 0.30)
			fillCircle(baseRight, x0+0.6, 14.0, 1.0, 255, 96, 84, 0.98)
		}
		signWheels = append(signWheels, x0+4.2, x1-4.2)
		if carW > 56 {
			signWheels = append(signWheels, x0+carW*0.5)
		}
	}
	drawMarqueeCar(1.0, yearCarLogicalW, true)
	drawMarqueeCar(greetCarLogicalX, greetCarLogicalW, false)
	for _, wx := range signWheels {
		fillCircle(baseRight, wx, 19.6, 1.4, 26, 30, 42, 0.98)
	}

	// Two vintage passenger carriages [24+bodyShift, 52+bodyShift] and [54.5+bodyShift, 82.5+bodyShift].
	windowIntensity := [2][4]float64{
		{0.98, 0.82, 0.94, 0.86},
		{0.84, 0.99, 0.80, 0.93},
	}
	for ci, baseX0 := range [2]float64{24.0, 54.5} {
		x0 := baseX0 + bodyShift
		x1 := x0 + 28.0
		fillRect(baseRight, x0+1.0, 6.2, x1-1.0, 8.0, 34, 40, 56, 0.97)
		fillRect(baseRight, x0+1.5, 5.4, x1-1.5, 6.5, 220, 232, 248, 0.92)
		fillRect(baseRight, x0, 8.0, x1, 14.0, 44, 36, 56, 0.98)
		fillRect(baseRight, x0, 14.0, x1, 18.2, 108, 40, 52, 0.98)
		fillRect(baseRight, x0, 13.7, x1, 14.5, 236, 196, 116, 0.92)
		fillRect(baseRight, x0+0.6, 18.2, x1-0.6, 19.3, 22, 26, 38, 0.97)

		for wi := 0; wi < 4; wi++ {
			wx0 := x0 + 2.4 + float64(wi)*6.2
			wx1 := wx0 + 4.2
			wy0, wy1 := 9.2, 13.2
			wInt := windowIntensity[ci][wi]
			cx, cy := (wx0+wx1)/2, (wy0+wy1)/2
			ix0 := max(0, int(math.Floor((cx-4.2)*sd)))
			ix1 := min(pw-1, int(math.Ceil((cx+4.2)*sd)))
			iy0 := max(0, int(math.Floor((cy-4.0)*sd)))
			iy1 := min(ph-1, int(math.Ceil((cy+4.0)*sd)))
			for py := iy0; py <= iy1; py++ {
				ly := (float64(py) + 0.5) / sd
				for px := ix0; px <= ix1; px++ {
					lx := (float64(px) + 0.5) / sd
					dNorm := math.Hypot((lx-cx)/4.2, (ly-cy)/3.8)
					if dNorm < 1 {
						art.SetBlendPixel(baseRight, px, py, 255, 216, 128, 0.30*wInt*math.Exp(-2.8*dNorm*dNorm))
					}
				}
			}
			fillRect(baseRight, wx0, wy0, wx1, wy1, 255, 194, 78, 0.98*wInt)
			fillRect(baseRight, wx0+0.6, wy0+0.6, wx1-0.6, wy1-0.6, 255, 244, 196, 0.98*wInt)
		}

		for _, wx := range [4]float64{x0 + 4.4, x0 + 9.0, x1 - 9.0, x1 - 4.4} {
			fillCircle(baseRight, wx, 19.6, 1.45, 26, 30, 42, 0.98)
		}
	}

	// Couplers
	for _, cx := range [5]float64{
		1.0 + yearCarLogicalW - 0.2,
		greetCarLogicalX + greetCarLogicalW - 0.2,
		52.0 + bodyShift,
		82.5 + bodyShift,
		100.0 + bodyShift,
	} {
		fillRect(baseRight, cx, 16.0, cx+2.5, 17.0, 24, 28, 38, 0.95)
	}

	// Coal tender [85+bodyShift, 100+bodyShift]
	fillRect(baseRight, 85+bodyShift, 10.8, 100+bodyShift, 18.2, 34, 40, 56, 0.98)
	fillRect(baseRight, 85+bodyShift, 14.0, 100+bodyShift, 17.2, 98, 38, 50, 0.96)
	fillRect(baseRight, 85+bodyShift, 13.6, 100+bodyShift, 14.3, 236, 196, 116, 0.88)
	fillRect(baseRight, 85.5+bodyShift, 18.2, 99.5+bodyShift, 19.3, 22, 26, 38, 0.97)
	fillCircle(baseRight, 92.5+bodyShift, 11.0, 4.8, 18, 20, 28, 0.96)
	fillCircle(baseRight, 92.5+bodyShift, 9.6, 2.5, 212, 226, 244, 0.72)
	for _, wx := range [2]float64{89.0 + bodyShift, 96.2 + bodyShift} {
		fillCircle(baseRight, wx, 19.6, 1.45, 26, 30, 42, 0.98)
	}

	// Vintage steam locomotive [102+bodyShift, 134+bodyShift]
	fillRect(baseRight, 101.0+bodyShift, 5.8, 114.2+bodyShift, 7.2, 34, 40, 56, 0.98)
	fillRect(baseRight, 101.4+bodyShift, 5.0, 113.8+bodyShift, 6.0, 220, 232, 248, 0.92)
	fillRect(baseRight, 102.0+bodyShift, 7.2, 113.0+bodyShift, 18.2, 42, 46, 62, 0.98)
	fillRect(baseRight, 102.0+bodyShift, 14.0, 113.0+bodyShift, 17.8, 108, 40, 52, 0.97)
	fillRect(baseRight, 102.0+bodyShift, 13.6, 113.0+bodyShift, 14.4, 236, 196, 116, 0.92)
	fillRect(baseRight, 105.0+bodyShift, 8.6, 110.5+bodyShift, 13.0, 255, 208, 108, 0.96)
	fillRect(baseRight, 105.8+bodyShift, 9.3, 109.7+bodyShift, 12.3, 255, 242, 194, 0.96)

	fillRect(baseRight, 113.0+bodyShift, 9.6, 131.0+bodyShift, 16.6, 36, 44, 58, 0.98)
	fillRect(baseRight, 113.0+bodyShift, 9.8, 130.8+bodyShift, 11.1, 96, 112, 140, 0.58)
	fillRect(baseRight, 116.6+bodyShift, 9.6, 117.5+bodyShift, 16.6, 236, 196, 116, 0.92)
	fillRect(baseRight, 124.6+bodyShift, 9.6, 125.5+bodyShift, 16.6, 236, 196, 116, 0.92)
	fillRect(baseRight, 102.5+bodyShift, 16.6, 131.2+bodyShift, 18.4, 24, 28, 40, 0.98)

	fillCircle(baseRight, 118.5+bodyShift, 9.4, 2.2, 224, 180, 98, 0.96)
	fillCircle(baseRight, 123.5+bodyShift, 9.6, 1.5, 224, 180, 98, 0.96)

	for py := max(0, int(math.Floor(4.3*sd))); py <= min(ph-1, int(math.Ceil(9.8*sd))); py++ {
		ly := (float64(py) + 0.5) / sd
		if ly < 4.5 || ly > 9.6 {
			continue
		}
		u := (9.6 - ly) / 5.1
		halfW := 1.1 + 0.75*u*u
		for px := max(0, int(math.Floor((chimneyLogicalX-2.3)*sd))); px <= min(pw-1, int(math.Ceil((chimneyLogicalX+2.3)*sd))); px++ {
			lx := (float64(px) + 0.5) / sd
			cov := art.Smoothstep(halfW+0.3, halfW-0.3, math.Abs(lx-chimneyLogicalX))
			if cov > 0.01 {
				if ly < 5.2 {
					art.SetBlendPixel(baseRight, px, py, 236, 196, 116, cov*0.92)
				} else {
					art.SetBlendPixel(baseRight, px, py, 32, 38, 52, cov*0.98)
				}
			}
		}
	}

	for py := max(0, int(math.Floor(16.0*sd))); py <= min(ph-1, int(math.Ceil(20.8*sd))); py++ {
		ly := (float64(py) + 0.5) / sd
		if ly < 16.2 || ly > 20.6 {
			continue
		}
		u := (ly - 16.2) / 4.4
		fillRect(baseRight, 130.5+bodyShift, ly-0.3, 132.0+bodyShift+3.5*u, ly+0.3, 46, 54, 72, 0.95)
	}

	fillCircle(baseRight, 131.4+bodyShift, 10.6, 1.4, 255, 248, 220, 0.99)
	for _, wx := range [2]float64{115.5 + bodyShift, 122.5 + bodyShift} {
		fillCircle(baseRight, wx, 19.6, 2.4, 26, 30, 42, 0.99)
		fillCircle(baseRight, wx, 19.6, 1.4, 98, 40, 52, 0.92)
	}
	fillCircle(baseRight, 128.5+bodyShift, 20.5, 1.4, 26, 30, 42, 0.99)

	// 2. Mirror static chassis once into baseLeft around totalLogicalW.
	baseLeft := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	for py := 0; py < ph; py++ {
		rRow := baseRight.Pix[py*baseRight.Stride:]
		lRow := baseLeft.Pix[py*baseLeft.Stride:]
		for px := 0; px < pw; px++ {
			ro := px * 4
			lo := (pw - 1 - px) * 4
			lRow[lo], lRow[lo+1], lRow[lo+2], lRow[lo+3] = rRow[ro], rRow[ro+1], rRow[ro+2], rRow[ro+3]
		}
	}

	// 3. Assemble single 2x4 GPU atlas and draw only rotating wheel glints + connecting rod per frame.
	atlas := image.NewNRGBA(image.Rect(0, 0, 2*pw, trainAnimFrames*ph))
	staticWheels := [10]float64{
		28.4 + bodyShift, 33.0 + bodyShift, 43.0 + bodyShift, 47.6 + bodyShift,
		58.9 + bodyShift, 63.5 + bodyShift, 73.5 + bodyShift, 78.1 + bodyShift,
		89.0 + bodyShift, 96.2 + bodyShift,
	}
	for frameIdx := 0; frameIdx < trainAnimFrames; frameIdx++ {
		theta := float64(frameIdx) * math.Pi / 2.0
		hubDX := 0.45 * math.Cos(theta)
		hubDY := 0.45 * math.Sin(theta)
		rodDX := 0.85 * math.Cos(theta)
		rodDY := 0.85 * math.Sin(theta)

		yOff := frameIdx * ph
		rTile := atlas.SubImage(image.Rect(0, yOff, pw, yOff+ph)).(*image.NRGBA)
		lTile := atlas.SubImage(image.Rect(pw, yOff, 2*pw, yOff+ph)).(*image.NRGBA)
		rView := &image.NRGBA{Pix: rTile.Pix[rTile.PixOffset(0, yOff):], Stride: rTile.Stride, Rect: image.Rect(0, 0, pw, ph)}
		lView := &image.NRGBA{Pix: lTile.Pix[lTile.PixOffset(pw, yOff):], Stride: lTile.Stride, Rect: image.Rect(0, 0, pw, ph)}

		rowBytes := pw * 4
		for py := 0; py < ph; py++ {
			copy(rView.Pix[py*rView.Stride:py*rView.Stride+rowBytes], baseRight.Pix[py*baseRight.Stride:py*baseRight.Stride+rowBytes])
			copy(lView.Pix[py*lView.Stride:py*lView.Stride+rowBytes], baseLeft.Pix[py*baseLeft.Stride:py*baseLeft.Stride+rowBytes])
		}

		for _, wx := range signWheels {
			fillCircle(rView, wx+hubDX, 19.6+hubDY, 0.55, 155, 168, 190, 0.85)
			fillCircle(lView, totalLogicalW-wx-hubDX, 19.6+hubDY, 0.55, 155, 168, 190, 0.85)
		}
		for _, wx := range staticWheels {
			fillCircle(rView, wx+hubDX, 19.6+hubDY, 0.55, 155, 168, 190, 0.85)
			fillCircle(lView, totalLogicalW-wx-hubDX, 19.6+hubDY, 0.55, 155, 168, 190, 0.85)
		}
		for _, wx := range [2]float64{115.5 + bodyShift, 122.5 + bodyShift} {
			fillCircle(rView, wx+rodDX, 19.6+rodDY, 0.65, 236, 196, 116, 0.96)
			fillCircle(lView, totalLogicalW-wx-rodDX, 19.6+rodDY, 0.65, 236, 196, 116, 0.96)
		}
		fillRect(rView, 115.2+bodyShift+rodDX, 19.2+rodDY, 122.8+bodyShift+rodDX, 20.0+rodDY, 236, 196, 116, 0.94)
		fillRect(lView, totalLogicalW-(122.8+bodyShift+rodDX), 19.2+rodDY, totalLogicalW-(115.2+bodyShift+rodDX), 20.0+rodDY, 236, 196, 116, 0.94)

		fillCircle(rView, 128.5+bodyShift+hubDX, 20.5+hubDY, 0.5, 160, 172, 194, 0.85)
		fillCircle(lView, totalLogicalW-(128.5+bodyShift)-hubDX, 20.5+hubDY, 0.5, 160, 172, 194, 0.85)
	}

	atlasImg := art.FreezeImage(atlas)
	return newYearTrainSprites{
		scale:            scale,
		density:          density,
		year:             year,
		yearStr:          yearStr,
		greeting:         greeting,
		atlas:            atlasImg,
		tileW:            pw,
		tileH:            ph,
		width:            tw,
		height:           th,
		yearCarLogicalW:  yearCarLogicalW,
		greetCarLogicalX: greetCarLogicalX,
		greetCarLogicalW: greetCarLogicalW,
		totalLogicalW:    totalLogicalW,
		chimneyLogicalX:  chimneyLogicalX,
		yearTextStyle:    yearStyle,
		yearTextW:        yearTextW,
		yearTextH:        yearTextH,
		greetTextStyle:   greetStyle,
		greetTextW:       greetTextW,
		greetTextH:       greetTextH,
	}
}

func trainState(t float64, width, density, cornerRadius, trainW, chimneyOffsetX float32) (
	active, goingRight bool,
	cycleIdx int64,
	cyclePos float64,
	x, chimneyX, trackLeft, trackRight float32,
) {
	var ok bool
	trackLeft, trackRight, ok = trainTrackBounds(width, density, cornerRadius)
	if !ok {
		return false, false, 0, 0, 0, 0, 0, 0
	}
	trackLeft, trackRight = trainVisibleBounds(trackLeft, trackRight, density)
	cycleIdx = int64(math.Floor((t + trainCycleOffset) / trainCyclePeriod))
	cyclePos = math.Mod(t+trainCycleOffset, trainCyclePeriod)
	if cyclePos < 0 {
		cyclePos += trainCyclePeriod
	}
	goingRight = cycleIdx%2 == 0
	if cyclePos >= trainCrossDur {
		return false, goingRight, cycleIdx, cyclePos, 0, 0, trackLeft, trackRight
	}
	u := cyclePos / trainCrossDur
	// Clear the entire trailing car before the clock enters its quiet interval.
	startX := trackLeft - trainW
	endX := trackRight
	if goingRight {
		x = startX + float32(u)*(endX-startX)
		chimneyX = x + chimneyOffsetX
	} else {
		x = endX - float32(u)*(endX-startX)
		chimneyX = x + (trainW - chimneyOffsetX)
	}
	return true, goingRight, cycleIdx, cyclePos, x, chimneyX, trackLeft, trackRight
}

type trainFireworkSlot struct {
	launchAt  float64
	fracRight float64
	fracLeft  float64
	heightOff float32
	primary   newYearSpriteKind
	secondary newYearSpriteKind
	seed      uint64
}

var trainFireworkSlots = [2]trainFireworkSlot{
	{launchAt: 2.6, fracRight: 0.36, fracLeft: 0.64, heightOff: 94, primary: sparkGold, secondary: sparkWarmWhite, seed: 0x7101},
	{launchAt: 6.2, fracRight: 0.66, fracLeft: 0.34, heightOff: 86, primary: sparkCoral, secondary: sparkGold, seed: 0x7202},
}

// Tie the two launches to the locomotive crossing the bridge.
func (e *newYearEffect) trainFireworksAt(
	emit *woxview.ParticleEmitter,
	frame decoration.Frame,
	t float64,
	burstLights *burstLightList,
) {
	width, height := frame.Size.Width, frame.Size.Height
	trackLeft, trackRight, ok := trainTrackBounds(width, frame.Density, frame.CornerRadius)
	if !ok || width < 300*frame.Density {
		return
	}
	cycleIdx := int64(math.Floor((t + trainCycleOffset) / trainCyclePeriod))
	cyclePos := math.Mod(t+trainCycleOffset, trainCyclePeriod)
	if cyclePos < 0 {
		cyclePos += trainCyclePeriod
	}
	goingRight := cycleIdx%2 == 0
	trackSpan := trackRight - trackLeft

	const ascentDur = 0.42
	const burstDur = 1.75

	for _, sl := range trainFireworkSlots {
		localT := cyclePos - sl.launchAt
		if localT < 0 || localT >= ascentDur+burstDur {
			continue
		}
		frac := sl.fracRight
		if !goingRight {
			frac = sl.fracLeft
		}
		targetX := trackLeft + float32(frac)*trackSpan
		targetY := height - sl.heightOff*frame.Density

		if localT < ascentDur {
			p := localT / ascentDur
			sparks.Rocket(emit, targetX, height, targetY, p, frame.Density, sparkGold, e.quietMix)
			fade := art.Smoothstep(0, 0.14, p) * art.Smoothstep(1, 0.76, p)
			e.recordReflection(emit, frame, targetX, 36*frame.Density, 0.16, sparkGold, 0.26*fade*e.quietMix, true)
		} else {
			burstAge := localT - ascentDur
			p := burstAge / burstDur
			sparks.Burst(emit, targetX, targetY, p, frame.Density, 27*frame.Density, 20, sl.primary, sl.secondary, sl.seed^uint64(cycleIdx), e.quietMix, fireworks.Ring)
			strength := 0.90 * art.Smoothstep(0, 0.08, p) * (1 - art.Smoothstep(0.30, 0.96, p)) * e.quietMix
			burstLights.add(targetX, targetY, sl.primary, strength)
			e.recordReflection(emit, frame, targetX, 92*frame.Density, p, sl.primary, strength, true)
		}
	}
}

// Illuminate scenery anchors with the strongest nearby burst.
func (e *newYearEffect) drawEnvironmentFireworkGlow(emit *woxview.ParticleEmitter, frame decoration.Frame, lights []activeBurstLight, points []ui.Point, radiusScale, strengthScale float64) {
	if len(lights) == 0 || len(points) == 0 || e.scenery.height <= 0 {
		return
	}
	topY := frame.Size.Height - e.scenery.height
	illumRadius := float32(175*radiusScale) * frame.Density
	illumRSq := float64(illumRadius * illumRadius)

	for _, pt := range points {
		wx := pt.X
		wy := topY + pt.Y
		bestBoost := 0.0
		bestKind := sparkBloomGold
		for _, b := range lights {
			dx := float64(wx - b.x)
			dy := float64(wy - b.y)
			dSq := dx*dx + dy*dy
			if dSq < illumRSq {
				dist := math.Sqrt(dSq)
				boost := math.Pow(1-dist/float64(illumRadius), 1.6) * b.strength
				if boost > bestBoost {
					bestBoost = boost
					switch b.kind {
					case sparkWarmWhite:
						bestKind = sparkBloomWarm
					case sparkCoral:
						bestKind = sparkBloomCoral
					default:
						bestKind = sparkBloomGold
					}
				}
			}
		}
		if bestBoost > 0.04 {
			emit.Emit(int(bestKind), wx, wy, 24*frame.Density, min(0.70, bestBoost*strengthScale))
		}
	}
}

// Offset the puff cycle for each cabin.
func (e *newYearEffect) drawCabinSmoke(emit *woxview.ParticleEmitter, frame decoration.Frame, t float64) {
	if e.scenery.height <= 0 || e.scenery.cabinCount == 0 {
		return
	}
	topY := frame.Size.Height - e.scenery.height
	const smokePeriod = 4.2
	const puffCount = 4
	for ci := 0; ci < e.scenery.cabinCount; ci++ {
		chim := e.scenery.cabinChimneys[ci]
		baseX := chim.X
		baseY := topY + chim.Y
		for i := 0; i < puffCount; i++ {
			p := math.Mod(t/smokePeriod+float64(i)/float64(puffCount)+float64(ci)*0.37, 1.0)
			px := baseX + float32(p*7.5+math.Sin(p*4.0+float64(i))*1.8)*frame.Density
			py := baseY - float32(2.0+p*16.0)*frame.Density
			pr := float32(1.3+p*2.2) * frame.Density
			pa := art.Smoothstep(0, 0.16, p) * (1 - art.Smoothstep(0.35, 1.0, p)) * 0.30 * e.quietMix
			emit.Emit(int(sparkSteam), px, py, pr, pa)
		}
	}
}

// Both signs use the same wheel phase and track clipping as the carriage.
type trainPose struct {
	car                 woxview.SpritePose
	year, greeting      woxview.LabelPose
	center, span, railY float32
}

// Train motion remains continuous while the wheels advance in discrete cells.
func (e *newYearEffect) trainAt(frame decoration.Frame, t float64) (out trainPose) {
	if e.train.atlas == nil || e.train.tileW <= 0 || e.train.tileH <= 0 {
		return
	}
	width, height := frame.Size.Width, frame.Size.Height
	chimneyOffsetX := float32(e.train.chimneyLogicalX) * frame.Density
	active, goingRight, _, _, trainX, _, trackLeft, trackRight := trainState(t, width, frame.Density, frame.CornerRadius, e.train.width, chimneyOffsetX)
	if !active {
		return
	}

	startX := trackLeft - e.train.width
	frameIdx := int(math.Floor(math.Abs(float64(trainX-startX))/float64(4.5*frame.Density))) & (trainAnimFrames - 1)
	col := 0
	if !goingRight {
		col = 1
	}

	visLeft := max(trackLeft, trainX)
	visRight := min(trackRight, trainX+e.train.width)
	if visRight > visLeft {
		railY := height - float32(trainRailOffset)*frame.Density
		dstY := railY - (e.train.height - 2.0*frame.Density)

		out.center, out.span, out.railY = (visLeft+visRight)*0.5, visRight-visLeft, railY
		out.car = woxview.SpritePose{Frame: frameIdx*2 + col, Bounds: ui.Rect{X: trainX, Y: dstY, Width: e.train.width, Height: e.train.height}}
		if visLeft > trainX || visRight < trainX+e.train.width {
			out.car.Clip = ui.Rect{X: visLeft, Y: dstY, Width: out.span, Height: e.train.height}
		}
		// Clipped year and localized New Year greeting on the two rear marquee cars (upright in both directions).
		carText := func(textW, textH float32, carLeftLogical, carWLogical float64) woxview.LabelPose {
			var signLeft, signRight float32
			signW := float32(carWLogical) * frame.Density
			if goingRight {
				signLeft = trainX + float32(carLeftLogical)*frame.Density
				signRight = signLeft + signW
			} else {
				signRight = trainX + e.train.width - float32(carLeftLogical)*frame.Density
				signLeft = signRight - signW
			}
			clipL := max(trackLeft, signLeft+2.2*frame.Density)
			clipR := min(trackRight, signRight-2.2*frame.Density)
			if clipR > clipL {
				signTopY := dstY + 6.4*frame.Density
				signH := 11.0 * frame.Density
				clip := ui.Rect{X: clipL, Y: signTopY, Width: clipR - clipL, Height: signH}
				tx := (signLeft + signRight - textW) * 0.5
				ty := signTopY + (signH-textH)*0.5
				return woxview.LabelPose{Clip: clip, Bounds: ui.Rect{X: tx, Y: ty, Width: textW + 4*frame.Density, Height: textH + 2*frame.Density},
					Color: ui.Color{R: 255, G: 236, B: 168, A: art.ClampByte(255 * (0.55 + 0.45*e.quietMix))}}
			}
			return woxview.LabelPose{}
		}
		out.year = carText(e.train.yearTextW, e.train.yearTextH, 1.0, e.train.yearCarLogicalW)
		out.greeting = carText(e.train.greetTextW, e.train.greetTextH, e.train.greetCarLogicalX, e.train.greetCarLogicalW)
	}

	return out
}

// The launcher only needs the train's visible span, independent of the sky clock.
func (e *newYearEffect) trainReflection(frame decoration.Frame) {
	p := e.trainAt(frame, frame.Elapsed.Seconds())
	halfSpan := min(56*frame.Density, p.span*0.55)
	edgeFade := float64(min(1, p.span/(36*frame.Density)))
	e.recordReflection(nil, frame, p.center, halfSpan, 0.25, sparkGold, 0.26*edgeFade*e.quietMix, false)
}

// Sample linked parts once per clock tick, regardless of the node traversal order.
func (e *newYearEffect) trainNode(frame decoration.Frame) *woxview.Node {
	var last time.Duration
	var valid bool
	var currentMix float64
	var current trainPose
	pose := func(at time.Duration) *trainPose {
		if frame.ReducedMotion {
			at = 5500 * time.Millisecond
		}
		if !valid || last != at || currentMix != e.quietMix {
			current = e.trainAt(frame, at.Seconds())
			last, valid, currentMix = at, true, e.quietMix
		}
		return &current
	}
	node := &woxview.Node{Type: woxview.NodeStack, Key: "train", Children: []*woxview.Node{
		fireworks.Field(e.sprites, func(at time.Duration, field *woxview.ParticleEmitter) {
			p := pose(at)
			field.Emit(int(sparkBloomGold), p.center, p.railY+1.5*frame.Density, min(42*frame.Density, p.span*0.45), 0.30*e.quietMix)
		}),
		woxview.SampledSprite(woxview.SpriteProps{Source: woxview.MemoryImage(e.train.atlas), Columns: 2, Rows: trainAnimFrames}, func(at time.Duration) woxview.SpritePose { return pose(at).car }),
		fireworks.Field(e.sprites, func(at time.Duration, emit *woxview.ParticleEmitter) {
			p := pose(at)
			if p.span == 0 {
				return
			}
			lights := e.lights.items[:e.lights.count]
			railY, visCenter, dstY := p.railY, p.center, p.car.Bounds.Y
			// Firework rim glow grazing the train roof when a burst blooms nearby.
			if len(lights) > 0 {
				illumRadius := 165 * frame.Density
				illumRSq := float64(illumRadius * illumRadius)
				roofY := railY - 12*frame.Density
				for _, b := range lights {
					dx := float64(visCenter - b.x)
					dy := float64(roofY - b.y)
					dSq := dx*dx + dy*dy
					if dSq < illumRSq {
						dist := math.Sqrt(dSq)
						boost := math.Pow(1-dist/float64(illumRadius), 1.5) * b.strength
						bloomKind := sparkBloomGold
						if b.kind == sparkCoral {
							bloomKind = sparkBloomCoral
						} else if b.kind == sparkWarmWhite {
							bloomKind = sparkBloomWarm
						}
						emit.Emit(int(bloomKind), visCenter, dstY+5*frame.Density, 28*frame.Density, min(0.50, boost*0.45))
					}
				}
			}

		}),
		woxview.SampledLabel(e.train.yearStr, e.train.yearTextStyle, func(at time.Duration) woxview.LabelPose { return pose(at).year }),
		woxview.SampledLabel(e.train.greeting, e.train.greetTextStyle, func(at time.Duration) woxview.LabelPose { return pose(at).greeting }),
		fireworks.Field(e.sprites, func(at time.Duration, emit *woxview.ParticleEmitter) {
			if frame.ReducedMotion {
				at = 5500 * time.Millisecond
			}
			e.steam(emit, frame, at.Seconds())
		}),
	}}
	if e.scenery.tunnelShade != nil {
		addTunnelShade(node, e.scenery.tunnelShade, frame)
	} else if e.scenery.trackPine != nil {
		left, right, _ := trainTrackBounds(frame.Size.Width, frame.Density, frame.CornerRadius)
		left, right = trainVisibleBounds(left, right, frame.Density)
		size := trainPineSize * frame.Density
		base := frame.Size.Height - (trainRailOffset-3)*frame.Density
		props := woxview.SpriteProps{Source: woxview.MemoryImage(e.scenery.trackPine), Columns: 1, Rows: 1, Paused: true}
		for _, x := range []float32{left, right} {
			bounds := ui.Rect{X: x - size/2, Y: base - size, Width: size, Height: size}
			node.Children = append(node.Children, woxview.SampledSprite(props, func(time.Duration) woxview.SpritePose {
				return woxview.SpritePose{Bounds: bounds}
			}))
		}
	}
	return node
}

// Emit steam at the chimney's position at the puff's birth.
func (e *newYearEffect) steam(emit *woxview.ParticleEmitter, frame decoration.Frame, t float64) {
	height := frame.Size.Height
	chimneyOffsetX := float32(e.train.chimneyLogicalX) * frame.Density
	active, goingRight, _, cyclePos, _, chimneyX, trackLeft, trackRight := trainState(t, frame.Size.Width, frame.Density, frame.CornerRadius, e.train.width, chimneyOffsetX)
	if !active {
		return
	}
	// Rising, expanding steam puffs emitted directly from the smokestack tip.
	const puffPeriod = 2.1
	const puffCount = 8
	speed := (trackRight - trackLeft + e.train.width) / trainCrossDur
	railTopY := height - float32(trainRailOffset)*frame.Density
	chimneyBaseY := railTopY - (e.train.height - 2.0*frame.Density - float32(trainChimneyY)*frame.Density)
	dir := float64(1)
	if !goingRight {
		dir = -1
	}

	for i := 0; i < puffCount; i++ {
		phase := float64(i) / float64(puffCount)
		p := math.Mod(cyclePos/puffPeriod+phase, 1.0)
		puffAge := p * puffPeriod
		if puffAge > cyclePos {
			continue
		}
		spawnChimneyX := chimneyX - float32(dir*puffAge)*speed
		if spawnChimneyX < trackLeft || spawnChimneyX > trackRight {
			continue
		}
		px := spawnChimneyX - float32(dir*(2+21*p))*frame.Density + float32(math.Sin(p*4.5+float64(i))*1.8)*frame.Density
		py := chimneyBaseY - float32(1.5+19*p)*frame.Density
		if py < -8*frame.Density {
			continue
		}
		pr := float32(1.8+4.4*p) * frame.Density
		pa := art.Smoothstep(0, 0.08, p) * (1 - art.Smoothstep(0.28, 1.0, p)) * 0.78 * e.quietMix
		emit.Emit(int(sparkSteam), px, py, pr, pa)
	}
}

// drawBridgeLakeShimmer adds subtle water glints inside the open bridge arches that
// respond gently to nearby fireworks and the passing lit train overhead.
func (e *newYearEffect) drawBridgeLakeShimmer(emit *woxview.ParticleEmitter, frame decoration.Frame, t float64, lights []activeBurstLight) {
	if !e.scenery.validBridge {
		return
	}
	width, height := frame.Size.Width, frame.Size.Height
	bridgeL, archCount, bayW := e.scenery.bridgeL, e.scenery.archCount, e.scenery.bayW

	trainActive, _, _, _, trainX, _, _, _ := trainState(t, width, frame.Density, frame.CornerRadius, e.train.width, float32(e.train.chimneyLogicalX)*frame.Density)
	trainCenter := trainX + e.train.width*0.5
	y := height - 1.5*frame.Density
	trainRange := float64(70 * frame.Density)
	fwRange := float64(160 * frame.Density)
	fwRangeSq := fwRange * fwRange

	for i := 0; i < 6; i++ {
		bayIdx := i % archCount
		offset := (art.Noise(int64(i), 0x621) - 0.5) * bayW * 0.55
		x := float32(bridgeL + (float64(bayIdx)+0.5)*bayW + offset)
		glint := 0.5 + 0.5*math.Sin(2*math.Pi*(t*0.55+float64(i)*0.27))
		alpha := (0.18 + 0.20*glint) * e.quietMix
		kind := sparkWarmWhite

		if trainActive {
			td := math.Abs(float64(x - trainCenter))
			if td < trainRange {
				boost := (1 - td/trainRange) * 0.24 * e.quietMix
				alpha = min(0.62, alpha+boost)
				kind = sparkGold
			}
		}
		for _, b := range lights {
			dx := float64(x - b.x)
			dy := float64(y - b.y)
			dSq := dx*dx + dy*dy
			if dSq < fwRangeSq {
				bd := math.Sqrt(dSq)
				boost := math.Pow(1-bd/fwRange, 1.5) * b.strength * 0.34
				if boost > 0.05 {
					alpha = min(0.62, alpha+boost)
					if b.kind == sparkCoral {
						kind = sparkCoral
					} else if kind != sparkCoral {
						kind = sparkGold
					}
				}
			}
		}
		r := float32(1.2+0.6*glint) * frame.Density
		emit.Emit(int(kind), x, y, r, alpha)
	}
}

// buildNewYearFishSprites pre-renders a 3-pose (rising, apex, diving) miniature
// silver-blue leaping fish atlas in row 0 (rightward) and mirrored row 1 (leftward).
func buildNewYearFishSprites(scale, density float32) newYearFishSprites {
	if scale <= 0 || density <= 0 {
		return newYearFishSprites{}
	}
	tilePx := max(12, int(math.Ceil(float64(fishSpriteSize*density*scale))))
	pixels := image.NewNRGBA(image.Rect(0, 0, fishPoseCount*tilePx, 2*tilePx))
	sd := float64(tilePx) / fishSpriteSize
	half := float64(tilePx) / 2.0
	angles := [fishPoseCount]float64{-0.58, 0.0, 0.58}

	for pose, ang := range angles {
		cosA, sinA := math.Cos(ang), math.Sin(ang)
		xOff := pose * tilePx
		for py := 0; py < tilePx; py++ {
			dy := (float64(py) + 0.5 - half) / sd
			for px := 0; px < tilePx; px++ {
				dx := (float64(px) + 0.5 - half) / sd
				// Rotate into fish local coordinates (lx forward, ly down).
				lx := dx*cosA + dy*sinA
				ly := -dx*sinA + dy*cosA
				if pose == 1 {
					// Subtle upward spine arch at the apex of the leap.
					ly += 0.25 * (lx * lx / 9.0)
				}

				var col color.NRGBA
				// Sleek tapered body: lx ∈ [-2.3, 2.7], half-height ~1.15.
				if lx >= -2.4 && lx <= 2.8 {
					t := (lx + 2.3) / 5.0
					halfH := 1.15 * math.Sin(math.Pi*min(1, max(0, t)))
					if halfH > 0.12 {
						dist := math.Abs(ly) / halfH
						if dist <= 1.25 {
							cov := art.Smoothstep(1.25, 0.72, dist)
							// Moonlit silver-blue back + bright silvery belly glint.
							belly := art.Smoothstep(-0.3, 0.7, ly/halfH)
							r := 118.0 + 88.0*belly
							g := 176.0 + 58.0*belly
							b := 224.0 + 28.0*belly
							col = art.BlendOver(col, r, g, b, cov*0.96)
						}
					}
				}

				// Tiny forked tail fin: lx ∈ [-3.9, -2.0].
				if lx >= -3.9 && lx <= -1.9 {
					tailU := (-1.9 - lx) / 2.0
					tailHalf := 0.35 + 0.95*tailU
					notch := 0.35 * tailU
					ay := math.Abs(ly)
					if ay <= tailHalf && ay >= notch {
						cov := art.Smoothstep(tailHalf+0.25, tailHalf-0.2, ay) * art.Smoothstep(notch-0.15, notch+0.2, ay)
						col = art.BlendOver(col, 138, 192, 232, cov*0.85)
					}
				}

				// Tiny dark eye dot near the nose.
				eyeDist := math.Hypot(lx-1.85, ly+0.15)
				if eyeDist <= 0.42 {
					col = art.BlendOver(col, 24, 34, 52, art.Smoothstep(0.42, 0.15, eyeDist)*0.92)
				}

				if col.A > 0 {
					pixels.SetNRGBA(xOff+px, py, col)
					pixels.SetNRGBA(xOff+(tilePx-1-px), tilePx+py, col)
				}
			}
		}
	}

	atlas := art.FreezeImage(pixels)
	return newYearFishSprites{
		scale:   scale,
		density: density,
		atlas:   atlas,
		tilePx:  tilePx,
	}
}

// Splash particles and the fish sample the same jump parabola.
func (e *newYearEffect) fishNode(frame decoration.Frame) *woxview.Node {
	return &woxview.Node{Type: woxview.NodeStack, Key: "fish", Children: []*woxview.Node{
		fireworks.Field(e.sprites, func(at time.Duration, emit *woxview.ParticleEmitter) { e.fishAt(emit, frame, at.Seconds()) }),
		woxview.SampledSprite(woxview.SpriteProps{Source: woxview.MemoryImage(e.fish.atlas), Columns: 3, Rows: 2}, func(at time.Duration) woxview.SpritePose { return e.fishAt(nil, frame, at.Seconds()) }),
	}}
}

// Alternate the crossing direction and bridge arch on successive leaps.
func (e *newYearEffect) fishAt(emit *woxview.ParticleEmitter, frame decoration.Frame, t float64) (fish woxview.SpritePose) {
	if e.fish.atlas == nil || frame.Density <= 0 || !e.scenery.validBridge {
		return
	}
	d := float64(frame.Density)
	bridgeL, archCount, bayW := e.scenery.bridgeL, e.scenery.archCount, e.scenery.bayW

	cycleIdx := int64(math.Floor((t + fishCycleOffset) / fishCyclePeriod))
	cyclePos := math.Mod(t+fishCycleOffset, fishCyclePeriod)
	if cyclePos < 0 {
		cyclePos += fishCyclePeriod
	}
	if cyclePos >= fishJumpDur+fishSplashDur {
		return
	}

	bayIdx := int(((cycleIdx*3+1)%int64(archCount) + int64(archCount)) % int64(archCount))
	bayCenter := bridgeL + (float64(bayIdx)+0.5)*bayW

	dir := 1.0
	row := 0
	if cycleIdx%2 != 0 {
		dir = -1.0
		row = 1
	}

	span := min(11.5*d, bayW*0.42)
	startX := bayCenter - dir*span*0.5
	endX := bayCenter + dir*span*0.5
	waterY := float64(frame.Size.Height) - bridgeWaterHeight*d
	jumpH := min(5.4*d, (trainRailOffset-bridgeWaterHeight-3.8)*d)
	if jumpH <= 1.5*d {
		return
	}

	// Exit splash when the fish breaks through the lake surface.
	if emit != nil && cyclePos < 0.42 {
		sp := cyclePos / 0.42
		for i, m := range [...]struct{ spread, rise float64 }{{-3.2, 2.6}, {0.4, 3.6}, {3.4, 2.4}} {
			sx := float32(startX + m.spread*sp*d)
			sy := float32(waterY - 4*m.rise*sp*(1-sp)*d)
			kind := sparkWarmWhite
			if i == 1 {
				kind = sparkSteam
			}
			emit.Emit(int(kind), sx, sy, float32(0.9+0.15*float64(i))*frame.Density, (1-sp)*0.62*e.quietMix)
		}
	}

	// Leaping fish along a smooth parabolic arc inside the open arch.
	if cyclePos < fishJumpDur {
		u := cyclePos / fishJumpDur
		fx := float32(startX + (endX-startX)*u)
		fy := float32(waterY - 4*jumpH*u*(1-u))
		if fy <= float32(waterY)+1.2*frame.Density {
			pose := 0
			if u > 0.66 {
				pose = 2
			} else if u >= 0.34 {
				pose = 1
			}
			drawSize := float32(fishSpriteSize) * frame.Density
			fish = woxview.SpritePose{Frame: pose + 3*row, Bounds: ui.Rect{X: fx - drawSize*0.5, Y: fy - drawSize*0.5, Width: drawSize, Height: drawSize}}
		}
		return
	}
	if emit == nil {
		return
	}
	// Re-entry water splash when the fish dives back into the lake.
	sp := (cyclePos - fishJumpDur) / fishSplashDur
	for i, m := range [...]struct{ spread, rise float64 }{{-5.5, 3.0}, {-2.2, 4.6}, {2.2, 4.8}, {5.5, 3.2}} {
		sx := float32(endX + m.spread*sp*d)
		sy := float32(waterY - 4*m.rise*sp*(1-sp)*d)
		r := float32(1.0+0.1*float64(i%3)) * frame.Density
		emit.Emit(int(sparkWarmWhite), sx, sy, r, (1-sp)*0.72*e.quietMix)
	}
	emit.Emit(int(sparkSteam), float32(endX), float32(waterY), float32(1.5+1.8*sp)*frame.Density, (1-sp)*0.42*e.quietMix)
	return
}
