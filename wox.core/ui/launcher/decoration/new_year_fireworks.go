package decoration

import (
	"image"
	"math"
	"math/rand/v2"
	"time"

	ui "wox/ui/runtime"
)

const (
	newYearSkyHeight      = 136
	sparkSpriteSize       = 24
	sparkAlphaLevels      = 32
	newYearSaluteCooldown = 30 * time.Minute
	newYearSaluteDuration = 2100 * time.Millisecond

	maxReflectionHeight    = 20 // Logical units for downward glass-edge reflection on the launcher top edge.
	maxSkyReflectionHeight = 14 // Logical units for synchronized upward glow at the sky strip bottom.
	reflectionSpriteW      = 64
	reflectionSpriteH      = 16
	reflectionAlphaLevels  = 32
)

type newYearSpriteKind int

const (
	sparkGold newYearSpriteKind = iota
	sparkWarmWhite
	sparkCoral
	sparkStar
	sparkBloomGold
	sparkBloomWarm
	sparkBloomCoral
	sparkSteam
	newYearSpriteKindCount
)

var newYearFireworks = Definition{
	ID:               "new_year",
	NameKey:          "i18n:ui_holiday_decoration_new_year",
	PeriodStartingIn: annualPeriod{From: monthDay{time.December, 30}, Through: monthDay{time.January, 3}}.startingIn,
	Height:           newYearSkyHeight,
	New:              func() Effect { return newNewYearEffect() },
}

func init() { register(&newYearFireworks) }

type newYearEffect struct {
	sprites          *ui.Image
	reflections      *ui.Image
	sceneKey         newYearSceneKey
	scenery          newYearScenery
	train            newYearTrainSprites
	greetingTemplate string
	fish             newYearFishSprites
	stars            []newYearSkyStar
	snow             []newYearSnowflake
	channels         []fireworkChannel
	salute           newYearSalute
	quietMix         float64
}

type newYearSkyStar struct {
	xFrac, yFrac float64
	phase, speed float64
	radius       float64
	alpha        float64
	fourPoint    bool
}

type newYearSnowflake struct {
	xFrac, phase       float64
	fallSpeed, swayAmp float64
	radius, alpha      float64
}

type fireworkChannel struct {
	cyclePeriod, offset, ascentDur, burstDur float64
	minXFrac, maxXFrac                       float64
	seed                                     uint64
}

type newYearSalute struct {
	active, hasShown bool
	age, lastShown   time.Duration
}

type activeBurstLight struct {
	x, y     float32
	kind     newYearSpriteKind
	strength float64
}

type burstLightList struct {
	items [6]activeBurstLight
	count int
}

func (l *burstLightList) add(x, y float32, kind newYearSpriteKind, strength float64) {
	if strength <= 0.01 || l.count >= len(l.items) {
		return
	}
	l.items[l.count] = activeBurstLight{x: x, y: y, kind: kind, strength: strength}
	l.count++
}

// Seed the stars, snowfall, and staggered firework channels independently of the raster caches.
func newNewYearEffect() *newYearEffect {
	rng := rand.New(rand.NewPCG(2026, 1230))
	stars := make([]newYearSkyStar, 28)
	for i := range stars {
		fourPoint := i%4 == 0
		radius := 1.1 + 0.9*rng.Float64()
		alpha := 0.28 + 0.30*rng.Float64()
		if fourPoint {
			radius = 2.6 + 1.5*rng.Float64()
			alpha = 0.42 + 0.34*rng.Float64()
		}
		stars[i] = newYearSkyStar{
			xFrac:     0.04 + 0.92*rng.Float64(),
			yFrac:     0.08 + 0.46*rng.Float64(),
			phase:     rng.Float64(),
			speed:     0.7 + 0.9*rng.Float64(),
			radius:    radius,
			alpha:     alpha,
			fourPoint: fourPoint,
		}
	}
	snow := make([]newYearSnowflake, 18)
	for i := range snow {
		snow[i] = newYearSnowflake{
			xFrac:     0.04 + 0.92*rng.Float64(),
			phase:     rng.Float64(),
			fallSpeed: 9.0 + 7.0*rng.Float64(),
			swayAmp:   3.0 + 4.0*rng.Float64(),
			radius:    1.0 + 0.8*rng.Float64(),
			alpha:     0.28 + 0.24*rng.Float64(),
		}
	}
	channels := []fireworkChannel{
		{cyclePeriod: 9.2, offset: 1.0, ascentDur: 0.42, burstDur: 1.75, minXFrac: 0.14, maxXFrac: 0.42, seed: 0x1a7f},
		{cyclePeriod: 10.6, offset: 5.4, ascentDur: 0.42, burstDur: 1.75, minXFrac: 0.58, maxXFrac: 0.86, seed: 0x4c9b},
	}
	effect := &newYearEffect{
		stars:    stars,
		snow:     snow,
		channels: channels,
		quietMix: 1.0,
	}
	effect.buildSpriteSheets()
	return effect
}

// Build both fixed-size atlases together at creation and after an idle trim.
func (e *newYearEffect) buildSpriteSheets() {
	e.sprites = buildNewYearSpriteSheet()
	e.reflections = buildNewYearReflectionSheet()
}

func buildNewYearSpriteSheet() *ui.Image {
	pixels := image.NewNRGBA(image.Rect(0, 0, sparkAlphaLevels*sparkSpriteSize, int(newYearSpriteKindCount)*sparkSpriteSize))
	half := float64(sparkSpriteSize) / 2
	maxR := half - 0.5
	palettes := [3]struct {
		kind newYearSpriteKind
		col  [3]float64
	}{
		{sparkGold, [3]float64{255, 216, 128}},      // #FFD880 Champagne Gold
		{sparkWarmWhite, [3]float64{255, 243, 214}}, // #FFF3D6 Warm White
		{sparkCoral, [3]float64{255, 128, 102}},     // #FF8066 Coral Red
	}
	bloomPalettes := [3]struct {
		kind newYearSpriteKind
		col  [3]uint8
	}{
		{sparkBloomGold, [3]uint8{255, 216, 128}},
		{sparkBloomWarm, [3]uint8{255, 243, 214}},
		{sparkBloomCoral, [3]uint8{255, 128, 102}},
	}
	stride := pixels.Stride
	pix := pixels.Pix

	for y := 0; y < sparkSpriteSize; y++ {
		dy := float64(y) + 0.5 - half
		for x := 0; x < sparkSpriteSize; x++ {
			dx := float64(x) + 0.5 - half
			rNorm := math.Hypot(dx, dy) / maxR
			if rNorm >= 1 {
				continue
			}
			r2 := rNorm * rNorm
			core := math.Exp(-14.0 * r2)
			halo := math.Exp(-3.4*r2) * smoothstep(1, 0.35, rNorm)
			sparkCov := min(1, 0.72*halo+0.90*core)
			bloomCov := math.Exp(-3.2*r2) * smoothstep(1, 0.12, rNorm) * 0.42
			steamCov := math.Exp(-2.8*r2) * smoothstep(1, 0.20, rNorm)

			ax, ay := math.Abs(dx)/maxR, math.Abs(dy)/maxR
			rayH := math.Exp(-20*ay*ay) * smoothstep(0.96, 0.04, ax)
			rayV := math.Exp(-20*ax*ax) * smoothstep(0.96, 0.04, ay)
			starCenter := math.Exp(-10 * r2)
			starCov := min(1, 0.88*starCenter+0.74*max(rayH, rayV))

			hotMix := core * 0.78
			var sparkRGB [3][3]uint8
			for pIdx, p := range palettes {
				sparkRGB[pIdx][0] = clampByte(p.col[0] + (255-p.col[0])*hotMix)
				sparkRGB[pIdx][1] = clampByte(p.col[1] + (255-p.col[1])*hotMix)
				sparkRGB[pIdx][2] = clampByte(p.col[2] + (255-p.col[2])*hotMix)
			}

			for level := 0; level < sparkAlphaLevels; level++ {
				levelAlpha := float64(level) / (sparkAlphaLevels - 1)
				baseX := (level*sparkSpriteSize + x) * 4

				aSpark := clampByte(255 * sparkCov * levelAlpha)
				for pIdx, p := range palettes {
					off := (int(p.kind)*sparkSpriteSize+y)*stride + baseX
					pix[off], pix[off+1], pix[off+2], pix[off+3] = sparkRGB[pIdx][0], sparkRGB[pIdx][1], sparkRGB[pIdx][2], aSpark
				}

				aBloom := clampByte(255 * bloomCov * levelAlpha)
				for _, bp := range bloomPalettes {
					off := (int(bp.kind)*sparkSpriteSize+y)*stride + baseX
					pix[off], pix[off+1], pix[off+2], pix[off+3] = bp.col[0], bp.col[1], bp.col[2], aBloom
				}

				offStar := (int(sparkStar)*sparkSpriteSize+y)*stride + baseX
				pix[offStar], pix[offStar+1], pix[offStar+2], pix[offStar+3] = 255, 243, 214, clampByte(255*starCov*levelAlpha)

				offSteam := (int(sparkSteam)*sparkSpriteSize+y)*stride + baseX
				pix[offSteam], pix[offSteam+1], pix[offSteam+2], pix[offSteam+3] = 238, 240, 246, clampByte(255*steamCov*levelAlpha)
			}
		}
	}
	return freezeImage(pixels)
}

// buildNewYearReflectionSheet pre-renders horizontal rim reflections:
// rows 0..2: downward firework/train glass-edge bloom (Gold / WarmWhite / Coral)
// rows 3..5: upward atmospheric glow at the bottom of the sky strip
func buildNewYearReflectionSheet() *ui.Image {
	const rows = 6
	pixels := image.NewNRGBA(image.Rect(0, 0, reflectionAlphaLevels*reflectionSpriteW, rows*reflectionSpriteH))
	palettes := [3][3]uint8{
		{255, 216, 128}, // sparkGold (#FFD880)
		{255, 243, 214}, // sparkWarmWhite (#FFF3D6)
		{255, 128, 102}, // sparkCoral (#FF8066)
	}
	halfW := float64(reflectionSpriteW) / 2
	stride := pixels.Stride
	pix := pixels.Pix

	for y := 0; y < reflectionSpriteH; y++ {
		vNorm := (float64(y) + 0.5) / float64(reflectionSpriteH)
		if vNorm >= 1 {
			continue
		}
		edgeFadeV := smoothstep(1, 0.65, vNorm)
		downProfile := min(1, math.Exp(-vNorm/0.16)*0.96+math.Exp(-vNorm/0.48)*0.42) * edgeFadeV
		upProfile := min(1, math.Exp(-vNorm/0.20)*0.54+math.Exp(-vNorm/0.55)*0.24) * edgeFadeV

		for x := 0; x < reflectionSpriteW; x++ {
			xNorm := math.Abs(float64(x)+0.5-halfW) / halfW
			if xNorm >= 1 {
				continue
			}
			hGlow := math.Exp(-2.5*xNorm*xNorm) * smoothstep(1, 0.70, xNorm)
			downBase := 255 * downProfile * hGlow
			upBase := 255 * upProfile * hGlow
			for level := 0; level < reflectionAlphaLevels; level++ {
				levelAlpha := float64(level) / (reflectionAlphaLevels - 1)
				baseX := (level*reflectionSpriteW + x) * 4
				aDown := clampByte(downBase * levelAlpha)
				aUp := clampByte(upBase * levelAlpha)
				for kind := 0; kind < 3; kind++ {
					col := palettes[kind]
					offDown := (kind*reflectionSpriteH+y)*stride + baseX
					pix[offDown], pix[offDown+1], pix[offDown+2], pix[offDown+3] = col[0], col[1], col[2], aDown

					skyY := (3+kind)*reflectionSpriteH + (reflectionSpriteH - 1 - y)
					offUp := skyY*stride + baseX
					pix[offUp], pix[offUp+1], pix[offUp+2], pix[offUp+3] = col[0], col[1], col[2], aUp
				}
			}
		}
	}
	return freezeImage(pixels)
}

func (e *newYearEffect) updateQuietMix(frame Frame) {
	target := 1.0
	dur := 0.50
	if frame.QueryActive {
		target = 0.30
		dur = 0.35
	}
	if e.quietMix == 0 {
		e.quietMix = target
		return
	}
	dt := min(frame.VisibleDelta.Seconds(), 0.08)
	if dt <= 0 {
		return
	}
	step := dt / dur
	if e.quietMix > target {
		e.quietMix = max(target, e.quietMix-step)
	} else if e.quietMix < target {
		e.quietMix = min(target, e.quietMix+step)
	}
}

// ReleaseImages drops the scene and atlases without rearming the opening salute.
func (e *newYearEffect) ReleaseImages() {
	e.sprites, e.reflections = nil, nil
	e.sceneKey, e.scenery = newYearSceneKey{}, newYearScenery{}
	e.train, e.fish = newYearTrainSprites{}, newYearFishSprites{}
}

// Draw renders the Winter Midnight Express railway scene, layered champagne-gold
// fireworks behind the foreground pines/cabins/viaduct, upper-sky twinkling stars,
// chimney smoke, steam puffs, gentle snow, leaping lake fish, and top-edge reflections.
func (e *newYearEffect) Draw(list *ui.DisplayList, frame Frame) FrameResult {
	width, height := frame.Size.Width, frame.Size.Height
	t := frame.Elapsed.Seconds()

	if e.sprites == nil {
		e.buildSpriteSheets()
	}
	e.updateQuietMix(frame)

	sKey := newYearSceneKey{
		width:     width,
		scale:     frame.Scale,
		density:   frame.Density,
		radius:    frame.CornerRadius,
		darkTheme: frame.DarkTheme,
	}
	if sKey != e.sceneKey {
		e.scenery = buildNewYearScenery(sKey)
		e.sceneKey = sKey
	}
	year := celebrationYear(frame.Now)
	tpl := ""
	if frame.Translate != nil {
		tpl = frame.Translate(newYearGreetingKey)
	}
	if e.train.atlas == nil || e.train.scale != frame.Scale || e.train.density != frame.Density || e.train.year != year || tpl != e.greetingTemplate {
		e.greetingTemplate = tpl
		e.train = buildNewYearTrainSprites(frame.Scale, frame.Density, year, formatNewYearGreeting(tpl), frame.MeasureText)
	}
	if e.fish.atlas == nil || e.fish.scale != frame.Scale || e.fish.density != frame.Density {
		e.fish = buildNewYearFishSprites(frame.Scale, frame.Density)
	}

	detail := newYearEdgeDetail{
		sheet:  e.reflections,
		height: maxReflectionHeight * frame.Density,
	}

	var burstLights burstLightList

	// 1. 3-layer snowy alpine mountains behind fireworks.
	if e.scenery.mountains != nil && e.scenery.height > 0 {
		list.DrawImage(e.scenery.mountains, ui.Rect{X: 0, Y: height - e.scenery.height, Width: width, Height: e.scenery.height})
	}

	// 2. Staggered ambient fireworks (1 channel on narrow launchers), train-triggered bursts, and opening ritual.
	channelLimit := len(e.channels)
	if width < 420*frame.Density {
		channelLimit = 1
	}
	for _, ch := range e.channels[:channelLimit] {
		cyclePos := math.Mod(t+ch.offset, ch.cyclePeriod)
		cycleIdx := int64(math.Floor((t + ch.offset) / ch.cyclePeriod))
		if cyclePos >= ch.ascentDur+ch.burstDur {
			continue
		}
		h0 := newYearHash(cycleIdx, ch.seed)
		h1 := newYearHash(cycleIdx, ch.seed^0x51a7)
		h2 := newYearHash(cycleIdx, ch.seed^0x9b3d)
		h3 := newYearHash(cycleIdx, ch.seed^0xc249)

		margin := max(max(float32(0), frame.CornerRadius)+34*frame.Density, 44*frame.Density)
		usableW := max(1, width-2*margin)
		targetX := margin + float32(ch.minXFrac+(ch.maxXFrac-ch.minXFrac)*h0)*usableW
		targetY := height - float32(78+26*h1)*frame.Density
		mainSpread := float32(24+8*h3) * frame.Density

		primary := sparkGold
		secondary := sparkWarmWhite
		if h2 >= 0.75 {
			primary = sparkCoral
			secondary = sparkGold
		}

		if cyclePos < ch.ascentDur {
			p := cyclePos / ch.ascentDur
			drawFireworkRocket(e, list, targetX, height, targetY, p, frame.Density, sparkGold, e.quietMix)
			fade := smoothstep(0, 0.14, p) * smoothstep(1, 0.76, p)
			e.recordReflection(list, &detail, frame, targetX, 34*frame.Density, 0.16, sparkGold, 0.24*fade*e.quietMix, true)
		} else {
			burstAge := cyclePos - ch.ascentDur
			if burstAge < ch.burstDur {
				p := burstAge / ch.burstDur
				drawFireworkBurst(e, list, targetX, targetY, p, frame.Density, mainSpread, 18, primary, secondary, ch.seed^uint64(cycleIdx), e.quietMix)
				strength := 0.85 * smoothstep(0, 0.08, p) * (1 - smoothstep(0.30, 0.96, p)) * e.quietMix
				burstLights.add(targetX, targetY, primary, strength)
				e.recordReflection(list, &detail, frame, targetX, 88*frame.Density, p, primary, strength, true)
			}

			if h3 < 0.40 && burstAge >= 0.30 {
				compAge := burstAge - 0.30
				compDur := ch.burstDur - 0.30
				cxOffset := float32(22+12*h1) * frame.Density
				if h0 > 0.5 {
					cxOffset = -cxOffset
				}
				compX := min(width-margin, max(margin, targetX+cxOffset))
				compY := targetY + float32(10-16*h2)*frame.Density
				compPrimary := sparkCoral
				if primary == sparkCoral {
					compPrimary = sparkGold
				}
				if compAge < compDur {
					cp := compAge / compDur
					drawFireworkBurst(e, list, compX, compY, cp, frame.Density, 16*frame.Density, 12, compPrimary, sparkWarmWhite, ch.seed^uint64(cycleIdx)^0x77, e.quietMix*0.88)
					cStrength := 0.60 * smoothstep(0, 0.08, cp) * (1 - smoothstep(0.30, 0.96, cp)) * e.quietMix
					burstLights.add(compX, compY, compPrimary, cStrength)
					e.recordReflection(list, &detail, frame, compX, 60*frame.Density, cp, compPrimary, cStrength, true)
				}
			}
		}
	}

	e.drawTrainFireworks(list, &detail, frame, t, &burstLights)
	e.updateSalute(list, &detail, frame, &burstLights)

	lights := burstLights.items[:burstLights.count]

	// 3. Subtle upper-sky twinkling stars & 4-point sparkles, brightened by nearby bursts.
	e.drawSkyStars(list, frame, t, lights)

	// 4. Mountain snow peaks briefly illuminated by nearby fireworks.
	e.drawEnvironmentFireworkGlow(list, frame, lights, e.scenery.snowPeaks, 1.0, 0.55)

	// 5. Foreground clustered pines, snow-roofed cabins, 4-6 arch stone viaduct, and embankments.
	if e.scenery.foreground != nil && e.scenery.height > 0 {
		list.DrawImage(e.scenery.foreground, ui.Rect{X: 0, Y: height - e.scenery.height, Width: width, Height: e.scenery.height})
	}

	// 6. Pine cluster crowns lit by nearby fireworks + gentle cabin chimney smoke.
	e.drawEnvironmentFireworkGlow(list, frame, lights, e.scenery.pineCrowns, 0.9, 0.45)
	e.drawCabinSmoke(list, frame, t)

	// 7. Animated vintage train gliding along the track + rising smokestack steam puffs.
	e.drawTrainAndSteam(list, &detail, frame, t, lights)
	e.drawBridgeLakeShimmer(list, frame, t, lights)
	e.drawLeapingLakeFish(list, frame, t)

	// 8. Sparse, delicate winter snowfall.
	e.drawGentleSnow(list, frame, t)

	result := FrameResult{Animate: true}
	if detail.count > 0 && width > 0 && frame.Density > 0 {
		result.Edge = LauncherEdge{Detail: detail}
	}
	return result
}

func (e *newYearEffect) drawSkyStars(list *ui.DisplayList, frame Frame, t float64, lights []activeBurstLight) {
	width, height := frame.Size.Width, frame.Size.Height
	if width <= 0 || height <= 0 || frame.Density <= 0 {
		return
	}
	count := min(len(e.stars), max(10, int(width/(26*frame.Density))))
	corner := max(float32(0), frame.CornerRadius)
	margin := max(8*frame.Density, corner*0.4)
	illumRadius := 110 * frame.Density
	illumRSq := float64(illumRadius * illumRadius)

	for _, st := range e.stars[:count] {
		x := float32(st.xFrac) * width
		if width > 2*margin {
			x = min(width-margin, max(margin, x))
		}
		y := float32(st.yFrac) * height
		r := float32(st.radius) * frame.Density

		twinkle := 0.55 + 0.45*math.Sin(2*math.Pi*(t*st.speed+st.phase))
		if st.fourPoint {
			glint := math.Sin(math.Pi * (t*st.speed*0.7 + st.phase*3.1))
			if glint > 0 {
				twinkle = 0.30 + 0.70*glint*glint
			} else {
				twinkle = 0.30
			}
		}

		alpha := st.alpha * twinkle * e.quietMix
		if len(lights) > 0 {
			boost := 0.0
			for _, b := range lights {
				dx := float64(x - b.x)
				dy := float64(y - b.y)
				dSq := dx*dx + dy*dy
				if dSq < illumRSq {
					dist := math.Sqrt(dSq)
					boost += math.Pow(1-dist/float64(illumRadius), 1.6) * b.strength
				}
			}
			if boost > 0 {
				boost = min(1.0, boost)
				alpha = min(1.0, alpha+boost*0.55)
				r *= float32(1.0 + 0.30*boost)
			}
		}

		kind := sparkWarmWhite
		if st.fourPoint {
			kind = sparkStar
		}
		e.drawSprite(list, kind, x, y, r, alpha)
	}
}

func (e *newYearEffect) drawGentleSnow(list *ui.DisplayList, frame Frame, t float64) {
	width, height := frame.Size.Width, frame.Size.Height
	if width <= 0 || height <= 0 || frame.Density <= 0 {
		return
	}
	count := min(len(e.snow), max(6, int(width/(45*frame.Density))))
	corner := max(float32(0), frame.CornerRadius)
	margin := max(6*frame.Density, corner*0.4)
	spanH := float64(height)

	for _, fl := range e.snow[:count] {
		period := max(4.0, spanH/(fl.fallSpeed*float64(frame.Density)))
		p := math.Mod(fl.phase+t/period, 1.0)
		y := float32(p) * height
		x := float32(fl.xFrac)*width + float32(fl.swayAmp*math.Sin(2*math.Pi*(t*0.35+fl.phase)))*frame.Density
		if width > 2*margin {
			x = min(width-margin, max(margin, x))
		}
		fade := smoothstep(0, 0.14, p) * smoothstep(1, 0.78, p)
		alpha := fl.alpha * fade * e.quietMix
		e.drawSprite(list, sparkWarmWhite, x, y, float32(fl.radius)*frame.Density, alpha)
	}
}

func (e *newYearEffect) recordReflection(list *ui.DisplayList, detail *newYearEdgeDetail, frame Frame, cx, baseHalfSpan float32, burstProgress float64, kind newYearSpriteKind, strength float64, includeSkyGlow bool) {
	if e.reflections == nil || strength <= 0.01 {
		return
	}
	rowKind := 0 // sparkGold
	switch kind {
	case sparkWarmWhite:
		rowKind = 1
	case sparkCoral:
		rowKind = 2
	}
	level := int(math.Round(min(1, max(0, strength)) * (reflectionAlphaLevels - 1)))
	if level <= 0 {
		return
	}
	spreadFactor := float32(0.42 + 0.88*(1-math.Pow(1-min(1, max(0, burstProgress)*1.35), 2.4)))
	halfSpan := baseHalfSpan * spreadFactor
	corner := max(float32(0), frame.CornerRadius)
	left := max(corner, cx-halfSpan)
	right := min(frame.Size.Width-corner, cx+halfSpan)
	span := right - left
	if span < 4*frame.Density {
		return
	}
	skyLevel := int(math.Round(min(1, max(0, strength*0.44)) * (reflectionAlphaLevels - 1)))
	if includeSkyGlow && skyLevel > 0 {
		skyH := maxSkyReflectionHeight * frame.Density
		list.DrawImageRegion(e.reflections,
			ui.Rect{X: float32(skyLevel) * reflectionSpriteW, Y: float32(3+rowKind) * reflectionSpriteH, Width: reflectionSpriteW, Height: reflectionSpriteH},
			ui.Rect{X: left, Y: frame.Size.Height - skyH, Width: span, Height: skyH})
	}
	if int(detail.count) >= len(detail.reflections) {
		return
	}
	// Quantize horizontal edge bounds to reduce sub-pixel LauncherEdge diffs and main-launcher repaints.
	q := max(float32(2), 2*frame.Density)
	qLeft := max(corner, float32(math.Round(float64(left/q)))*q)
	qRight := min(frame.Size.Width-corner, float32(math.Round(float64(right/q)))*q)
	qSpan := qRight - qLeft
	if qSpan < 4*frame.Density {
		qLeft, qSpan = left, span
	}
	detail.reflections[detail.count] = newYearReflection{
		x:     qLeft,
		width: qSpan,
		kind:  uint8(rowKind),
		level: uint8(level),
	}
	detail.count++
}

func (e *newYearEffect) drawSprite(list *ui.DisplayList, kind newYearSpriteKind, x, y, radius float32, alpha float64) {
	if e.sprites == nil || radius <= 0 || alpha <= 0.01 {
		return
	}
	a := min(1, max(0, alpha))
	level := float32(math.Round(a * (sparkAlphaLevels - 1)))
	list.DrawImageRegion(e.sprites,
		ui.Rect{X: level * sparkSpriteSize, Y: float32(kind) * sparkSpriteSize, Width: sparkSpriteSize, Height: sparkSpriteSize},
		ui.Rect{X: x - radius, Y: y - radius, Width: 2 * radius, Height: 2 * radius})
}

func drawFireworkRocket(e *newYearEffect, list *ui.DisplayList, x, startY, endY float32, progress float64, density float32, kind newYearSpriteKind, intensity float64) {
	ease := 1 - math.Pow(1-progress, 2.2)
	headY := startY + (endY-startY)*float32(ease)
	if headY < -8*density {
		return
	}
	fade := smoothstep(0, 0.12, progress) * smoothstep(1, 0.85, progress) * intensity
	for i := 0; i < 8; i++ {
		tp := max(0, progress-float64(i)*0.032)
		tEase := 1 - math.Pow(1-tp, 2.2)
		ty := startY + (endY-startY)*float32(tEase)
		r := (3.2 - float32(i)*0.32) * density
		a := (0.95 - float32(i)*0.11) * float32(fade)
		k := kind
		if i == 0 {
			k = sparkWarmWhite
		}
		e.drawSprite(list, k, x, ty, r, float64(a))
	}
}

func drawFireworkBurst(e *newYearEffect, list *ui.DisplayList, cx, cy float32, progress float64, density, maxSpread float32, rays int, primary, secondary newYearSpriteKind, seed uint64, intensity float64) {
	u := 1 - progress
	expand := 1 - u*u*u
	droop := float32(progress*progress) * 14 * density
	alpha := smoothstep(0, 0.05, progress) * (1 - smoothstep(0.42, 1, progress)) * intensity

	bloomKind := sparkBloomGold
	switch primary {
	case sparkWarmWhite:
		bloomKind = sparkBloomWarm
	case sparkCoral:
		bloomKind = sparkBloomCoral
	}
	bloomAlpha := smoothstep(0, 0.12, progress) * (1 - smoothstep(0.32, 0.92, progress)) * 0.65 * intensity
	e.drawSprite(list, bloomKind, cx, cy, maxSpread*1.35*float32(0.55+0.45*expand), bloomAlpha)

	if progress < 0.24 {
		flash := (1 - progress/0.24) * intensity
		e.drawSprite(list, sparkStar, cx, cy, (12+8*float32(progress))*density, 0.92*flash)
	}

	var kExpand [6]float64
	var kDroop [6]float32
	var kRadius [6]float32
	var kAlphaScale [6]float64
	rBaseScale := density * float32(1-0.25*progress)
	for k := 0; k < 6; k++ {
		pk := max(0, progress-float64(k)*0.032)
		ku := 1 - pk
		kExpand[k] = 1 - ku*ku*ku
		kDroop[k] = float32(pk*pk) * 14 * density
		kRadius[k] = (2.9 - float32(k)*0.36) * rBaseScale
		kAlphaScale[k] = 1 - 0.15*float64(k)
	}

	invRays := 2 * math.Pi / float64(rays)
	for i := 0; i < rays; i++ {
		angle := float64(i)*invRays + (newYearHash(int64(i), seed)-0.5)*0.20
		speed := 0.78 + 0.34*newYearHash(int64(i), seed^0x33aa)
		cosA, sinA := math.Cos(angle), math.Sin(angle)
		spreadSpeed := float64(maxSpread) * speed

		twinkle := 1.0
		if progress > 0.55 {
			twinkle = 0.50 + 0.50*math.Sin(progress*26+float64(i)*1.9)
		}
		rayAlpha := alpha * twinkle

		for k := 0; k < 6; k++ {
			dist := spreadSpeed * kExpand[k]
			px := cx + float32(cosA*dist)
			py := cy + float32(sinA*dist) + kDroop[k]
			if py < -6*density {
				continue
			}
			kind := primary
			if k == 0 && progress < 0.45 {
				kind = sparkWarmWhite
			} else if k == 0 && i%4 == 0 && progress < 0.72 {
				kind = sparkStar
			}
			e.drawSprite(list, kind, px, py, kRadius[k], rayAlpha*kAlphaScale[k])
		}

		if i%2 == 0 {
			innerDist := spreadSpeed * 0.48 * expand
			ix := cx + float32(cosA*innerDist)
			iy := cy + float32(sinA*innerDist) + droop*0.60
			if iy >= -6*density {
				e.drawSprite(list, secondary, ix, iy, 2.2*density, alpha*0.85)
			}
		}
	}
}

func (e *newYearEffect) updateSalute(
	list *ui.DisplayList,
	detail *newYearEdgeDetail,
	frame Frame,
	burstLights *burstLightList,
) {
	s := &e.salute
	if frame.JustOpened && !s.active && (!s.hasShown || frame.Elapsed-s.lastShown >= newYearSaluteCooldown) {
		s.active, s.age = true, 0
	}
	if !s.active {
		return
	}
	s.age += min(frame.VisibleDelta, 80*time.Millisecond)
	if s.age >= newYearSaluteDuration {
		s.active, s.hasShown, s.lastShown = false, true, frame.Elapsed
		return
	}

	width, height := frame.Size.Width, frame.Size.Height
	if width < 160*frame.Density {
		return
	}
	ageSec := s.age.Seconds()
	ritualDim := 0.55 + 0.45*e.quietMix
	leftX, leftY := width*0.34, height-96*frame.Density
	rightX, rightY := width*0.67, height-86*frame.Density

	// Phase 1 (0..0.48s): two golden light trails launch from the top edge.
	if ageSec < 0.38 {
		p := ageSec / 0.38
		drawFireworkRocket(e, list, leftX, height, leftY, p, frame.Density, sparkGold, ritualDim)
		e.recordReflection(list, detail, frame, leftX, 42*frame.Density, p*0.4, sparkGold, 0.34*ritualDim, true)
	}
	if ageSec >= 0.08 && ageSec < 0.48 {
		p := (ageSec - 0.08) / 0.40
		drawFireworkRocket(e, list, rightX, height, rightY, p, frame.Density, sparkGold, ritualDim)
		e.recordReflection(list, detail, frame, rightX, 40*frame.Density, p*0.4, sparkGold, 0.30*ritualDim, true)
	}

	// Phase 2 (0.38..1.88s): staggered left & right blooms illuminate stars and the top edge.
	if ageSec >= 0.38 && ageSec < 1.82 {
		p := (ageSec - 0.38) / 1.44
		drawFireworkBurst(e, list, leftX, leftY, p, frame.Density, 30*frame.Density, 22, sparkGold, sparkWarmWhite, 0x2027a, ritualDim)
		strength := 0.95 * smoothstep(0, 0.08, p) * (1 - smoothstep(0.30, 0.96, p)) * ritualDim
		burstLights.add(leftX, leftY, sparkGold, strength)
		e.recordReflection(list, detail, frame, leftX, 98*frame.Density, p, sparkGold, strength, true)
	}
	if ageSec >= 0.48 && ageSec < 1.88 {
		p := (ageSec - 0.48) / 1.40
		drawFireworkBurst(e, list, rightX, rightY, p, frame.Density, 24*frame.Density, 18, sparkCoral, sparkGold, 0x2027b, ritualDim)
		strength := 0.82 * smoothstep(0, 0.08, p) * (1 - smoothstep(0.30, 0.96, p)) * ritualDim
		burstLights.add(rightX, rightY, sparkCoral, strength)
		e.recordReflection(list, detail, frame, rightX, 84*frame.Density, p, sparkCoral, strength, true)
	}
}

type newYearReflection struct {
	x, width float32
	kind     uint8 // 0=gold, 1=warmWhite, 2=coral
	level    uint8
}

// newYearEdgeDetail is a comparable value type holding firework and train
// glass-edge reflections along the launcher's top edge.
type newYearEdgeDetail struct {
	sheet       *ui.Image
	reflections [16]newYearReflection
	count       uint8
	height      float32
}

func (d newYearEdgeDetail) Bounds() ui.Rect {
	var bounds ui.Rect
	hasBounds := false
	for i := 0; i < int(d.count); i++ {
		r := d.reflections[i]
		rect := ui.Rect{X: r.x, Y: 0, Width: r.width, Height: d.height}
		if !hasBounds {
			bounds, hasBounds = rect, true
			continue
		}
		right := max(bounds.X+bounds.Width, rect.X+rect.Width)
		bottom := max(bounds.Y+bounds.Height, rect.Y+rect.Height)
		bounds.X = min(bounds.X, rect.X)
		bounds.Y = min(bounds.Y, rect.Y)
		bounds.Width = right - bounds.X
		bounds.Height = bottom - bounds.Y
	}
	return bounds
}

func (d newYearEdgeDetail) Draw(list *ui.DisplayList) {
	if d.sheet == nil {
		return
	}
	for i := 0; i < int(d.count); i++ {
		r := d.reflections[i]
		list.DrawImageRegion(d.sheet,
			ui.Rect{X: float32(r.level) * reflectionSpriteW, Y: float32(r.kind) * reflectionSpriteH, Width: reflectionSpriteW, Height: reflectionSpriteH},
			ui.Rect{X: r.x, Y: 0, Width: r.width, Height: d.height})
	}
}

func newYearHash(n int64, seed uint64) float64 {
	v := uint64(n)*0x9e3779b97f4a7c15 ^ seed
	v = (v ^ (v >> 30)) * 0xbf58476d1ce4e5b9
	v = (v ^ (v >> 27)) * 0x94d049bb133111eb
	v ^= v >> 31
	return float64(v>>11) / float64(uint64(1)<<53)
}
