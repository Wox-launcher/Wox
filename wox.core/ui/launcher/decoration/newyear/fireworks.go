package newyear

import (
	"image"
	"math"
	"math/rand/v2"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/internal/art"
	"wox/ui/launcher/decoration/internal/fireworks"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

const newYearSkyHeight = 136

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

var Definition = decoration.Definition{
	ID:               "new_year",
	NameKey:          "i18n:ui_holiday_decoration_new_year",
	PeriodStartingIn: decoration.Annual(time.December, 30, time.January, 3),
	Height:           newYearSkyHeight,
	New:              func() decoration.Scene { return newNewYearEffect() },
}

type newYearEffect struct {
	fireworks.Scene
	lights burstLightList

	sprites          *ui.Image
	reflections      *ui.Image
	sceneKey         newYearSceneKey
	scenery          newYearScenery
	train            newYearTrainSprites
	greetingTemplate string
	fish             newYearFishSprites
	stars            []fireworks.Star
	snow             []newYearSnowflake
	channels         []fireworkChannel
	salute           fireworks.Salute
	quietMix         float64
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

type activeBurstLight struct {
	x, y     float32
	kind     newYearSpriteKind
	strength float64
}

type burstLightList struct {
	items [6]activeBurstLight
	count int
}

// The particle pass skips lights already sampled during Update.
func (l *burstLightList) add(x, y float32, kind newYearSpriteKind, strength float64) {
	if l == nil || strength <= 0.01 || l.count >= len(l.items) {
		return
	}
	l.items[l.count] = activeBurstLight{x: x, y: y, kind: kind, strength: strength}
	l.count++
}

// Seed the stars, snowfall, and staggered firework channels independently of the raster caches.
func newNewYearEffect() *newYearEffect {
	rng := rand.New(rand.NewPCG(2026, 1230))
	stars := make([]fireworks.Star, 28)
	for i := range stars {
		fourPoint := i%4 == 0
		radius := 1.1 + 0.9*rng.Float64()
		alpha := 0.28 + 0.30*rng.Float64()
		if fourPoint {
			radius = 2.6 + 1.5*rng.Float64()
			alpha = 0.42 + 0.34*rng.Float64()
		}
		stars[i] = fireworks.Star{
			XFrac:     0.04 + 0.92*rng.Float64(),
			YFrac:     0.08 + 0.46*rng.Float64(),
			Phase:     rng.Float64(),
			Speed:     0.7 + 0.9*rng.Float64(),
			Radius:    radius,
			Alpha:     alpha,
			FourPoint: fourPoint,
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
	return &newYearEffect{
		stars:    stars,
		snow:     snow,
		channels: channels,
		quietMix: 1.0,
	}
}

// Build both fixed-size atlases together on a cold cache miss.
func (e *newYearEffect) buildSpriteSheets() {
	e.sprites = buildNewYearSpriteSheet()
	e.reflections = buildNewYearReflectionSheet()
}

func buildNewYearSpriteSheet() *ui.Image {
	pixels := image.NewNRGBA(image.Rect(0, 0, fireworks.SparkAlphaLevels*fireworks.SparkSpriteSize, int(newYearSpriteKindCount)*fireworks.SparkSpriteSize))
	half := float64(fireworks.SparkSpriteSize) / 2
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

	for y := 0; y < fireworks.SparkSpriteSize; y++ {
		dy := float64(y) + 0.5 - half
		for x := 0; x < fireworks.SparkSpriteSize; x++ {
			dx := float64(x) + 0.5 - half
			rNorm := math.Hypot(dx, dy) / maxR
			if rNorm >= 1 {
				continue
			}
			r2 := rNorm * rNorm
			core := math.Exp(-14.0 * r2)
			halo := math.Exp(-3.4*r2) * art.Smoothstep(1, 0.35, rNorm)
			sparkCov := min(1, 0.72*halo+0.90*core)
			bloomCov := math.Exp(-3.2*r2) * art.Smoothstep(1, 0.12, rNorm) * 0.42
			steamCov := math.Exp(-2.8*r2) * art.Smoothstep(1, 0.20, rNorm)

			ax, ay := math.Abs(dx)/maxR, math.Abs(dy)/maxR
			rayH := math.Exp(-20*ay*ay) * art.Smoothstep(0.96, 0.04, ax)
			rayV := math.Exp(-20*ax*ax) * art.Smoothstep(0.96, 0.04, ay)
			starCenter := math.Exp(-10 * r2)
			starCov := min(1, 0.88*starCenter+0.74*max(rayH, rayV))

			hotMix := core * 0.78
			var sparkRGB [3][3]uint8
			for pIdx, p := range palettes {
				sparkRGB[pIdx][0] = art.ClampByte(p.col[0] + (255-p.col[0])*hotMix)
				sparkRGB[pIdx][1] = art.ClampByte(p.col[1] + (255-p.col[1])*hotMix)
				sparkRGB[pIdx][2] = art.ClampByte(p.col[2] + (255-p.col[2])*hotMix)
			}

			for level := 0; level < fireworks.SparkAlphaLevels; level++ {
				levelAlpha := float64(level) / (fireworks.SparkAlphaLevels - 1)
				baseX := (level*fireworks.SparkSpriteSize + x) * 4

				aSpark := art.ClampByte(255 * sparkCov * levelAlpha)
				for pIdx, p := range palettes {
					off := (int(p.kind)*fireworks.SparkSpriteSize+y)*stride + baseX
					pix[off], pix[off+1], pix[off+2], pix[off+3] = sparkRGB[pIdx][0], sparkRGB[pIdx][1], sparkRGB[pIdx][2], aSpark
				}

				aBloom := art.ClampByte(255 * bloomCov * levelAlpha)
				for _, bp := range bloomPalettes {
					off := (int(bp.kind)*fireworks.SparkSpriteSize+y)*stride + baseX
					pix[off], pix[off+1], pix[off+2], pix[off+3] = bp.col[0], bp.col[1], bp.col[2], aBloom
				}

				offStar := (int(sparkStar)*fireworks.SparkSpriteSize+y)*stride + baseX
				pix[offStar], pix[offStar+1], pix[offStar+2], pix[offStar+3] = 255, 243, 214, art.ClampByte(255*starCov*levelAlpha)

				offSteam := (int(sparkSteam)*fireworks.SparkSpriteSize+y)*stride + baseX
				pix[offSteam], pix[offSteam+1], pix[offSteam+2], pix[offSteam+3] = 238, 240, 246, art.ClampByte(255*steamCov*levelAlpha)
			}
		}
	}
	return art.FreezeImage(pixels)
}

// buildNewYearReflectionSheet pre-renders horizontal rim reflections:
// rows 0..2: downward firework/train glass-edge bloom (Gold / WarmWhite / Coral)
// rows 3..5: upward atmospheric glow at the bottom of the sky strip
func buildNewYearReflectionSheet() *ui.Image {
	const rows = 6
	pixels := image.NewNRGBA(image.Rect(0, 0, fireworks.ReflectionAlphaLevels*fireworks.ReflectionSpriteW, rows*fireworks.ReflectionSpriteH))
	palettes := [3][3]uint8{
		{255, 216, 128}, // sparkGold (#FFD880)
		{255, 243, 214}, // sparkWarmWhite (#FFF3D6)
		{255, 128, 102}, // sparkCoral (#FF8066)
	}
	halfW := float64(fireworks.ReflectionSpriteW) / 2
	stride := pixels.Stride
	pix := pixels.Pix

	for y := 0; y < fireworks.ReflectionSpriteH; y++ {
		vNorm := (float64(y) + 0.5) / float64(fireworks.ReflectionSpriteH)
		if vNorm >= 1 {
			continue
		}
		edgeFadeV := art.Smoothstep(1, 0.65, vNorm)
		downProfile := min(1, math.Exp(-vNorm/0.16)*0.96+math.Exp(-vNorm/0.48)*0.42) * edgeFadeV
		upProfile := min(1, math.Exp(-vNorm/0.20)*0.54+math.Exp(-vNorm/0.55)*0.24) * edgeFadeV

		for x := 0; x < fireworks.ReflectionSpriteW; x++ {
			xNorm := math.Abs(float64(x)+0.5-halfW) / halfW
			if xNorm >= 1 {
				continue
			}
			hGlow := math.Exp(-2.5*xNorm*xNorm) * art.Smoothstep(1, 0.70, xNorm)
			downBase := 255 * downProfile * hGlow
			upBase := 255 * upProfile * hGlow
			for level := 0; level < fireworks.ReflectionAlphaLevels; level++ {
				levelAlpha := float64(level) / (fireworks.ReflectionAlphaLevels - 1)
				baseX := (level*fireworks.ReflectionSpriteW + x) * 4
				aDown := art.ClampByte(downBase * levelAlpha)
				aUp := art.ClampByte(upBase * levelAlpha)
				for kind := 0; kind < 3; kind++ {
					col := palettes[kind]
					offDown := (kind*fireworks.ReflectionSpriteH+y)*stride + baseX
					pix[offDown], pix[offDown+1], pix[offDown+2], pix[offDown+3] = col[0], col[1], col[2], aDown

					skyY := (3+kind)*fireworks.ReflectionSpriteH + (fireworks.ReflectionSpriteH - 1 - y)
					offUp := skyY*stride + baseX
					pix[offUp], pix[offUp+1], pix[offUp+2], pix[offUp+3] = col[0], col[1], col[2], aUp
				}
			}
		}
	}
	return art.FreezeImage(pixels)
}

func (e *newYearEffect) updateQuietMix(frame decoration.Frame) {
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
	e.Scene.Release()
	e.sprites, e.reflections = nil, nil
	e.sceneKey, e.scenery = newYearSceneKey{}, newYearScenery{}
	e.train, e.fish = newYearTrainSprites{}, newYearFishSprites{}
}

// NeedsPrepare reports whether the New Year scenery or sprite atlases need warm-up.
func (e *newYearEffect) NeedsPrepare(req decoration.PrepareRequest) bool {
	if req.Width <= 0 || req.Scale <= 0 || req.Density <= 0 {
		return false
	}
	sKey := newYearSceneKey{
		width:     req.Width,
		scale:     req.Scale,
		density:   req.Density,
		radius:    req.CornerRadius,
		darkTheme: req.DarkTheme,
	}
	return e.sprites == nil || e.reflections == nil || e.sceneKey != sKey ||
		e.fish.atlas == nil || e.fish.scale != req.Scale || e.fish.density != req.Density
}

// Prepare rasterizes the static New Year scenery and fixed atlases off the UI thread.
// Train sprites still resolve text metrics on the UI thread when first drawn.
func (e *newYearEffect) Prepare(req decoration.PrepareRequest) func() {
	sKey := newYearSceneKey{
		width:     req.Width,
		scale:     req.Scale,
		density:   req.Density,
		radius:    req.CornerRadius,
		darkTheme: req.DarkTheme,
	}
	sprites := buildNewYearSpriteSheet()
	reflections := buildNewYearReflectionSheet()
	scenery := buildNewYearScenery(sKey)
	fish := buildNewYearFishSprites(req.Scale, req.Density)
	return func() {
		if e.sprites == nil {
			e.sprites = sprites
		}
		if e.reflections == nil {
			e.reflections = reflections
		}
		if e.sceneKey != sKey {
			e.scenery = scenery
			e.sceneKey = sKey
		}
		if e.fish.atlas == nil || e.fish.scale != req.Scale || e.fish.density != req.Density {
			e.fish = fish
		}
	}
}

// Update synchronizes the event clock, light envelope and launcher edge.
func (e *newYearEffect) Update(frame decoration.Frame) decoration.LauncherEdge {
	if frame.Density <= 0 || frame.Scale <= 0 || frame.Size.Width <= 0 || frame.Size.Height <= 0 {
		e.Scene.Release()
		return decoration.LauncherEdge{}
	}
	width := frame.Size.Width
	if e.sprites == nil {
		e.buildSpriteSheets()
	}
	if frame.ReducedMotion {
		e.quietMix = 1.0
	} else {
		e.updateQuietMix(frame)
	}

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

	e.Mount(fireworks.SceneKey{
		Size: frame.Size, Backdrop: e.scenery.mountains, Foreground: e.scenery.foreground,
		Atlas: e.sprites, Reflections: e.reflections, Actor: e.train.atlas, Still: frame.ReducedMotion,
	}, frame, e.root)
	e.lights = burstLightList{}
	if frame.ReducedMotion {
		return decoration.LauncherEdge{}
	}
	e.salute.Advance(frame)
	e.fireworksAt(nil, frame, frame.Elapsed.Seconds(), &e.lights)
	e.trainReflection(frame)
	if edge := e.Edge(); edge.Count > 0 {
		return decoration.LauncherEdge{Detail: edge}
	}
	return decoration.LauncherEdge{}
}

// Evaluate the same launch schedule for the edge and the particle clock.
// Only the particle pass expands each burst into individual trails.
func (e *newYearEffect) fireworksAt(emit *woxview.ParticleEmitter, frame decoration.Frame, t float64, burstLights *burstLightList) {
	width, height := frame.Size.Width, frame.Size.Height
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
		h0 := art.Noise(cycleIdx, ch.seed)
		h1 := art.Noise(cycleIdx, ch.seed^0x51a7)
		h2 := art.Noise(cycleIdx, ch.seed^0x9b3d)
		h3 := art.Noise(cycleIdx, ch.seed^0xc249)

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
			sparks.Rocket(emit, targetX, height, targetY, p, frame.Density, sparkGold, e.quietMix)
			fade := art.Smoothstep(0, 0.14, p) * art.Smoothstep(1, 0.76, p)
			e.recordReflection(emit, frame, targetX, 34*frame.Density, 0.16, sparkGold, 0.24*fade*e.quietMix, true)
		} else {
			burstAge := cyclePos - ch.ascentDur
			if burstAge < ch.burstDur {
				p := burstAge / ch.burstDur
				sparks.Burst(emit, targetX, targetY, p, frame.Density, mainSpread, 18, primary, secondary, ch.seed^uint64(cycleIdx), e.quietMix, fireworks.Ring)
				strength := 0.85 * art.Smoothstep(0, 0.08, p) * (1 - art.Smoothstep(0.30, 0.96, p)) * e.quietMix
				burstLights.add(targetX, targetY, primary, strength)
				e.recordReflection(emit, frame, targetX, 88*frame.Density, p, primary, strength, true)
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
					sparks.Burst(emit, compX, compY, cp, frame.Density, 16*frame.Density, 12, compPrimary, sparkWarmWhite, ch.seed^uint64(cycleIdx)^0x77, e.quietMix*0.88, fireworks.Ring)
					cStrength := 0.60 * art.Smoothstep(0, 0.08, cp) * (1 - art.Smoothstep(0.30, 0.96, cp)) * e.quietMix
					burstLights.add(compX, compY, compPrimary, cStrength)
					e.recordReflection(emit, frame, compX, 60*frame.Density, cp, compPrimary, cStrength, true)
				}
			}
		}
	}

	e.trainFireworksAt(emit, frame, t, burstLights)
	e.sampleSalute(emit, frame, burstLights)
}

// Vary the glint phase independently for each seeded star.
func (e *newYearEffect) drawSkyStars(emit *woxview.ParticleEmitter, frame decoration.Frame, t float64, lights []activeBurstLight) {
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
		x := float32(st.XFrac) * width
		if width > 2*margin {
			x = min(width-margin, max(margin, x))
		}
		y := float32(st.YFrac) * height
		r := float32(st.Radius) * frame.Density

		twinkle := 0.55 + 0.45*math.Sin(2*math.Pi*(t*st.Speed+st.Phase))
		if st.FourPoint {
			glint := math.Sin(math.Pi * (t*st.Speed*0.7 + st.Phase*3.1))
			if glint > 0 {
				twinkle = 0.30 + 0.70*glint*glint
			} else {
				twinkle = 0.30
			}
		}

		alpha := st.Alpha * twinkle * e.quietMix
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
		if st.FourPoint {
			kind = sparkStar
		}
		emit.Emit(int(kind), x, y, r, alpha)
	}
}

// Convert the seeded distribution to logical paths once per viewport.
func (e *newYearEffect) drift(frame decoration.Frame) *woxview.Node {
	width, height, d := frame.Size.Width, frame.Size.Height, float64(frame.Density)
	count := min(len(e.snow), max(6, int(width/(45*frame.Density))))
	field := woxview.DriftField{Width: width, Height: height, Margin: max(6*frame.Density, frame.CornerRadius*0.4),
		First: int(sparkWarmWhite), Frames: 1, Frequency: 0.35, Travel: 0 * d, FadeIn: 0.14, FadeOut: 0.22, Particles: make([]woxview.DriftParticle, count)}
	for i, p := range e.snow[:count] {
		field.Particles[i] = woxview.DriftParticle{X: p.xFrac * float64(width), Phase: p.phase,
			Period: max(4, float64(height)/(p.fallSpeed*d)), Sway: p.swayAmp * d, Radius: p.radius * d, Opacity: p.alpha}
	}
	return woxview.DriftingParticles(fireworks.Atlas(e.sprites), field, func() float64 { return e.quietMix })
}

// Keep the reflection rows independent of each scene's particle palette.
func (e *newYearEffect) recordReflection(emit *woxview.ParticleEmitter, frame decoration.Frame, cx, span float32, progress float64, kind newYearSpriteKind, strength float64, sky bool) {
	if emit != nil || strength <= 0.01 {
		return
	}
	row := 0
	switch kind {
	case sparkWarmWhite:
		row = 1
	case sparkCoral:
		row = 2
	}
	e.Reflect(frame, cx, span, progress, row, strength, sky)
}

var sparks = fireworks.Palette[newYearSpriteKind]{
	Gold: sparkGold, White: sparkWarmWhite, Accent: sparkCoral, Star: sparkStar,
	GoldBloom: sparkBloomGold, WhiteBloom: sparkBloomWarm, AccentBloom: sparkBloomCoral,
	RocketRadius: 3.2, RocketTaper: 0.32, Radius: 2.9, Taper: 0.36, InnerRadius: 2.2, Gravity: 14,
}

// Use visible time so hiding the launcher pauses the opening sequence.
func (e *newYearEffect) sampleSalute(
	emit *woxview.ParticleEmitter,
	frame decoration.Frame,
	burstLights *burstLightList,
) {
	if !e.salute.Active {
		return
	}
	width, height := frame.Size.Width, frame.Size.Height
	if width < 160*frame.Density {
		return
	}
	ageSec := e.salute.Age.Seconds()
	ritualDim := 0.55 + 0.45*e.quietMix
	leftX, leftY := width*0.34, height-96*frame.Density
	rightX, rightY := width*0.67, height-86*frame.Density

	// Phase 1 (0..0.48s): two golden light trails launch from the top edge.
	if ageSec < 0.38 {
		p := ageSec / 0.38
		sparks.Rocket(emit, leftX, height, leftY, p, frame.Density, sparkGold, ritualDim)
		e.recordReflection(emit, frame, leftX, 42*frame.Density, p*0.4, sparkGold, 0.34*ritualDim, true)
	}
	if ageSec >= 0.08 && ageSec < 0.48 {
		p := (ageSec - 0.08) / 0.40
		sparks.Rocket(emit, rightX, height, rightY, p, frame.Density, sparkGold, ritualDim)
		e.recordReflection(emit, frame, rightX, 40*frame.Density, p*0.4, sparkGold, 0.30*ritualDim, true)
	}

	// Phase 2 (0.38..1.88s): staggered left & right blooms illuminate stars and the top edge.
	if ageSec >= 0.38 && ageSec < 1.82 {
		p := (ageSec - 0.38) / 1.44
		sparks.Burst(emit, leftX, leftY, p, frame.Density, 30*frame.Density, 22, sparkGold, sparkWarmWhite, 0x2027a, ritualDim, fireworks.Ring)
		strength := 0.95 * art.Smoothstep(0, 0.08, p) * (1 - art.Smoothstep(0.30, 0.96, p)) * ritualDim
		burstLights.add(leftX, leftY, sparkGold, strength)
		e.recordReflection(emit, frame, leftX, 98*frame.Density, p, sparkGold, strength, true)
	}
	if ageSec >= 0.48 && ageSec < 1.88 {
		p := (ageSec - 0.48) / 1.40
		sparks.Burst(emit, rightX, rightY, p, frame.Density, 24*frame.Density, 18, sparkCoral, sparkGold, 0x2027b, ritualDim, fireworks.Ring)
		strength := 0.82 * art.Smoothstep(0, 0.08, p) * (1 - art.Smoothstep(0.30, 0.96, p)) * ritualDim
		burstLights.add(rightX, rightY, sparkCoral, strength)
		e.recordReflection(emit, frame, rightX, 84*frame.Density, p, sparkCoral, strength, true)
	}
}

// Only scene geometry and immutable atlas references are captured at mount.
func (e *newYearEffect) root(frame decoration.Frame) *woxview.Node {
	frame.Translate, frame.MeasureText = nil, nil
	mountains := fireworks.Scenery(e.scenery.mountains, frame.Size, e.scenery.height)
	village := fireworks.Scenery(e.scenery.foreground, frame.Size, e.scenery.height)
	stars := fireworks.Field(e.sprites, func(at time.Duration, field *woxview.ParticleEmitter) {
		if frame.ReducedMotion {
			e.drawSkyStars(field, frame, 5.5, nil)
			return
		}
		lights := e.lights.items[:e.lights.count]
		e.drawSkyStars(field, frame, at.Seconds(), lights)
		e.drawEnvironmentFireworkGlow(field, frame, lights, e.scenery.snowPeaks, 1, 0.55)
	})
	train := e.trainNode(frame)
	if frame.ReducedMotion {
		return &woxview.Node{Type: woxview.NodeStack, Children: []*woxview.Node{mountains, stars, village, train}}
	}
	return &woxview.Node{Type: woxview.NodeStack, Children: []*woxview.Node{
		mountains,
		fireworks.Field(e.sprites, func(at time.Duration, field *woxview.ParticleEmitter) {
			e.fireworksAt(field, frame, at.Seconds(), nil)
		}),
		e.Sky(e.reflections, frame.Size.Height),
		stars, village,
		fireworks.Field(e.sprites, func(at time.Duration, field *woxview.ParticleEmitter) {
			e.drawEnvironmentFireworkGlow(field, frame, e.lights.items[:e.lights.count], e.scenery.pineCrowns, 0.9, 0.45)
			e.drawCabinSmoke(field, frame, at.Seconds())
		}),
		train,
		fireworks.Field(e.sprites, func(at time.Duration, field *woxview.ParticleEmitter) {
			e.drawBridgeLakeShimmer(field, frame, at.Seconds(), e.lights.items[:e.lights.count])
		}),
		e.fishNode(frame),
		e.drift(frame),
	}}
}
