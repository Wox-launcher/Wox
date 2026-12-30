package lunarnewyear

import (
	"image"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/internal/art"
	"wox/ui/launcher/decoration/internal/fireworks"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

const (
	lunarNewYearSkyHeight = 136
	lunarGreetingKey      = "i18n:ui_holiday_decoration_lunar_new_year_greeting"
	lunarCyclePeriod      = 20.0
)

type lunarSpriteKind int

const (
	lunarSparkGold lunarSpriteKind = iota
	lunarSparkCrimson
	lunarSparkWarmWhite
	lunarSparkStar
	lunarBloomGold
	lunarBloomCrimson
	lunarBloomWarm
	lunarSmoke
	lunarPetal0
	lunarPetal1
	lunarPetal2
	lunarPetal3
	lunarConfetti
	lunarShadow
	lunarSpriteKindCount
)

var Definition = decoration.Definition{
	ID:               "lunar_new_year",
	NameKey:          "i18n:ui_holiday_decoration_lunar_new_year",
	PeriodStartingIn: lunarNewYearPeriod,
	Audience:         decoration.AudienceLunarNewYear,
	Height:           lunarNewYearSkyHeight,
	New:              func() decoration.Scene { return newLunarNewYearEffect() },
}

type lunarNewYearEffect struct {
	fireworks.Scene
	lights lunarBurstLightList

	sprites          *ui.Image
	reflections      *ui.Image
	sceneKey         lunarSceneKey
	scenery          lunarScenery
	lanterns         lunarLanternSprites
	drums            lunarDrumSprites
	firecrackers     lunarFirecrackerSprites
	poles            lunarPoleSprites
	lion             lunarLionSprites
	greetingTemplate string
	greeting         string
	greetingDensity  float32
	greetingStyle    ui.TextStyle
	greetingW        float32
	greetingH        float32
	stars            []fireworks.Star
	petals           []lunarPlumPetal
	salute           fireworks.Salute
	quietMix         float64
}

type lunarPlumPetal struct {
	xFrac, phase       float64
	fallSpeed, swayAmp float64
	spinSpeed          float64
	radius, alpha      float64
}

type lunarBurstLight struct {
	x, y     float32
	kind     lunarSpriteKind
	strength float64
}

type lunarBurstLightList struct {
	items [6]lunarBurstLight
	count int
}

// The particle pass skips lights already sampled during Update.
func (l *lunarBurstLightList) add(x, y float32, kind lunarSpriteKind, strength float64) {
	if l == nil || strength <= 0.01 || l.count >= len(l.items) {
		return
	}
	l.items[l.count] = lunarBurstLight{x: x, y: y, kind: kind, strength: strength}
	l.count++
}

// Seed the sky and petal trajectories independently of the raster caches.
func newLunarNewYearEffect() *lunarNewYearEffect {
	rng := rand.New(rand.NewPCG(2027, 8888))

	stars := make([]fireworks.Star, 26)
	for i := range stars {
		fourPoint := i%4 == 0
		radius := 1.05 + 0.85*rng.Float64()
		alpha := 0.24 + 0.28*rng.Float64()
		if fourPoint {
			radius += 0.75
			alpha += 0.14
		}
		stars[i] = fireworks.Star{
			XFrac:     0.03 + 0.94*rng.Float64(),
			YFrac:     0.06 + 0.42*rng.Float64(),
			Phase:     rng.Float64(),
			Speed:     0.22 + 0.34*rng.Float64(),
			Radius:    radius,
			Alpha:     alpha,
			FourPoint: fourPoint,
		}
	}

	petals := make([]lunarPlumPetal, 16)
	for i := range petals {
		petals[i] = lunarPlumPetal{
			xFrac:     0.03 + 0.94*rng.Float64(),
			phase:     rng.Float64(),
			fallSpeed: 3.8 + 3.6*rng.Float64(),
			swayAmp:   4.2 + 5.2*rng.Float64(),
			spinSpeed: 0.45 + 0.55*rng.Float64(),
			radius:    1.55 + 0.80*rng.Float64(),
			alpha:     0.42 + 0.34*rng.Float64(),
		}
	}

	return &lunarNewYearEffect{
		stars:    stars,
		petals:   petals,
		quietMix: 1.0,
	}
}

// Build both fixed-size atlases together on a cold cache miss.
func (e *lunarNewYearEffect) buildSpriteSheets() {
	e.sprites = buildLunarSpriteSheet()
	e.reflections = buildLunarReflectionSheet()
}

func buildLunarSpriteSheet() *ui.Image {
	sheet := image.NewNRGBA(image.Rect(0, 0, fireworks.SparkAlphaLevels*fireworks.SparkSpriteSize, int(lunarSpriteKindCount)*fireworks.SparkSpriteSize))
	c := float64(fireworks.SparkSpriteSize-1) / 2.0
	maxR := float64(fireworks.SparkSpriteSize)/2.0 - 1.0

	for kind := lunarSpriteKind(0); kind < lunarSpriteKindCount; kind++ {
		var br, bg, bb float64
		switch kind {
		case lunarSparkGold, lunarBloomGold:
			br, bg, bb = 243, 198, 106 // #F3C66A
		case lunarSparkCrimson, lunarBloomCrimson, lunarConfetti:
			br, bg, bb = 217, 54, 50 // #D93632
		case lunarSparkWarmWhite, lunarBloomWarm, lunarSparkStar:
			br, bg, bb = 255, 227, 160 // #FFE3A0
		case lunarSmoke:
			br, bg, bb = 228, 232, 244
		case lunarPetal0, lunarPetal1, lunarPetal2, lunarPetal3:
			br, bg, bb = 237, 120, 144 // #ED7890
		case lunarShadow:
			br, bg, bb = 10, 12, 18
		}

		for level := 0; level < fireworks.SparkAlphaLevels; level++ {
			alphaScale := float64(level) / float64(fireworks.SparkAlphaLevels-1)
			if alphaScale <= 0 {
				continue
			}
			ox := level * fireworks.SparkSpriteSize
			oy := int(kind) * fireworks.SparkSpriteSize
			for py := 0; py < fireworks.SparkSpriteSize; py++ {
				for px := 0; px < fireworks.SparkSpriteSize; px++ {
					dx := (float64(px) - c) / maxR
					dy := (float64(py) - c) / maxR
					d := math.Hypot(dx, dy)
					if d >= 1 {
						continue
					}

					var intensity float64
					r, g, b := br, bg, bb
					switch kind {
					case lunarBloomGold, lunarBloomCrimson, lunarBloomWarm:
						intensity = math.Exp(-5.2*d*d) * art.Smoothstep(1, 0.25, d)
					case lunarSmoke:
						intensity = math.Exp(-4.0*d*d) * art.Smoothstep(1, 0.20, d)
					case lunarShadow:
						// Elliptical soft contact shadow for lion feet on pole caps
						sd := math.Hypot(dx/0.85, dy/0.35)
						if sd < 1 {
							intensity = math.Exp(-3.5*sd*sd) * art.Smoothstep(1, 0.3, sd)
						}
					case lunarConfetti:
						// Crisp rectangular firecracker paper scrap
						if math.Abs(dx) < 0.45 && math.Abs(dy) < 0.25 {
							intensity = 0.96
						}
					case lunarPetal0, lunarPetal1, lunarPetal2, lunarPetal3:
						ang := float64(kind-lunarPetal0) * (math.Pi / 4.0)
						cosA, sinA := math.Cos(ang), math.Sin(ang)
						u := dx*cosA + dy*sinA
						v := -dx*sinA + dy*cosA
						pd := math.Hypot(u/0.72, v/0.38)
						if pd < 1 {
							intensity = art.Smoothstep(1, 0.25, pd) * 0.94
							core := math.Exp(-4.5 * pd * pd)
							r += (255 - r) * core * 0.34
							g += (214 - g) * core * 0.34
							b += (224 - b) * core * 0.34
						}
					case lunarSparkStar:
						core := math.Exp(-14 * d * d)
						rayH := math.Exp(-math.Abs(dy)*16) * math.Exp(-math.Abs(dx)*2.5)
						rayV := math.Exp(-math.Abs(dx)*16) * math.Exp(-math.Abs(dy)*2.5)
						intensity = min(1, (core+0.82*(rayH+rayV))*art.Smoothstep(1, 0.45, d))
						r, g, b = 255, 250, 232
					default:
						core := math.Exp(-12 * d * d)
						halo := math.Exp(-3.6*d*d) * 0.48
						intensity = min(1, (core+halo)*art.Smoothstep(1, 0.3, d))
						r += (255 - r) * core * 0.72
						g += (255 - g) * core * 0.72
						b += (255 - b) * core * 0.72
					}
					art.SetBlendPixel(sheet, ox+px, oy+py, r, g, b, intensity*alphaScale)
				}
			}
		}
	}
	return art.FreezeImage(sheet)
}

func buildLunarReflectionSheet() *ui.Image {
	const rows = 6 // 0..2: downward edge (gold, warmWhite, crimson); 3..5: upward sky-bottom glow
	sheet := image.NewNRGBA(image.Rect(0, 0, fireworks.ReflectionAlphaLevels*fireworks.ReflectionSpriteW, rows*fireworks.ReflectionSpriteH))
	for kind := 0; kind < rows; kind++ {
		var br, bg, bb float64
		switch kind % 3 {
		case 0:
			br, bg, bb = 243, 198, 106 // gold
		case 1:
			br, bg, bb = 255, 227, 160 // warm white
		case 2:
			br, bg, bb = 217, 54, 50 // crimson red
		}
		isUpward := kind >= 3

		for level := 0; level < fireworks.ReflectionAlphaLevels; level++ {
			alphaScale := float64(level) / float64(fireworks.ReflectionAlphaLevels-1)
			if alphaScale <= 0 {
				continue
			}
			ox := level * fireworks.ReflectionSpriteW
			oy := kind * fireworks.ReflectionSpriteH
			for py := 0; py < fireworks.ReflectionSpriteH; py++ {
				v := (float64(py) + 0.5) / float64(fireworks.ReflectionSpriteH)
				if isUpward {
					v = 1 - v
				}
				yDecay := math.Exp(-3.1 * v)
				edgeCatch := math.Exp(-v * 16.0)
				for px := 0; px < fireworks.ReflectionSpriteW; px++ {
					u := ((float64(px)+0.5)/float64(fireworks.ReflectionSpriteW))*2.0 - 1.0
					xFalloff := math.Exp(-3.1*u*u) * art.Smoothstep(1, 0.65, math.Abs(u))
					intensity := (0.48*yDecay + 0.52*edgeCatch) * xFalloff
					if intensity <= 0.004 {
						continue
					}
					r := br + (255-br)*edgeCatch*0.45
					g := bg + (255-bg)*edgeCatch*0.45
					b := bb + (255-bb)*edgeCatch*0.45
					art.SetBlendPixel(sheet, ox+px, oy+py, r, g, b, min(1, intensity*alphaScale))
				}
			}
		}
	}
	return art.FreezeImage(sheet)
}

func formatLunarGreeting(tpl string) string {
	if tpl == "" || tpl == lunarGreetingKey || tpl == "ui_holiday_decoration_lunar_new_year_greeting" {
		return "Happy Lunar New Year"
	}
	cleaned := strings.TrimSpace(strings.ReplaceAll(tpl, "%s", ""))
	if cleaned == "" {
		return "Happy Lunar New Year"
	}
	return cleaned
}

// ReleaseImages drops the scene and atlases without rearming the opening salute.
func (e *lunarNewYearEffect) ReleaseImages() {
	e.Scene.Release()
	e.sprites, e.reflections = nil, nil
	e.sceneKey, e.scenery = lunarSceneKey{}, lunarScenery{}
	e.lanterns, e.drums = lunarLanternSprites{}, lunarDrumSprites{}
	e.firecrackers, e.poles = lunarFirecrackerSprites{}, lunarPoleSprites{}
	e.lion = lunarLionSprites{}
}

// NeedsPrepare reports whether the Lunar New Year scenery or sprite atlases need warm-up.
func (e *lunarNewYearEffect) NeedsPrepare(req decoration.PrepareRequest) bool {
	if req.Width <= 0 || req.Scale <= 0 || req.Density <= 0 {
		return false
	}
	sceneKey := lunarSceneKey{
		width:     req.Width,
		scale:     req.Scale,
		density:   req.Density,
		radius:    req.CornerRadius,
		darkTheme: req.DarkTheme,
	}
	return e.sprites == nil || e.reflections == nil || e.sceneKey != sceneKey ||
		e.lanterns.eaveAtlas == nil || e.lanterns.scale != req.Scale || e.lanterns.density != req.Density ||
		e.drums.atlas == nil || e.drums.scale != req.Scale || e.drums.density != req.Density ||
		e.firecrackers.atlas == nil || e.firecrackers.scale != req.Scale || e.firecrackers.density != req.Density ||
		e.poles.img == nil || e.poles.scale != req.Scale || e.poles.density != req.Density ||
		e.lion.atlas == nil || e.lion.scale != req.Scale || e.lion.density != req.Density
}

// Prepare rasterizes the Lunar New Year town, mountains, and character atlases off the UI thread.
func (e *lunarNewYearEffect) Prepare(req decoration.PrepareRequest) func() {
	sceneKey := lunarSceneKey{
		width:     req.Width,
		scale:     req.Scale,
		density:   req.Density,
		radius:    req.CornerRadius,
		darkTheme: req.DarkTheme,
	}
	sprites := buildLunarSpriteSheet()
	reflections := buildLunarReflectionSheet()
	scenery := buildLunarScenery(sceneKey)
	lanterns := buildLunarLanternSprites(req.Scale, req.Density)
	drums := buildLunarDrumSprites(req.Scale, req.Density)
	firecrackers := buildLunarFirecrackerSprites(req.Scale, req.Density)
	poles := buildLunarPoleSprites(req.Scale, req.Density)
	lion := buildLunarLionSprites(req.Scale, req.Density)
	return func() {
		if e.sprites == nil {
			e.sprites = sprites
		}
		if e.reflections == nil {
			e.reflections = reflections
		}
		if e.sceneKey != sceneKey {
			e.sceneKey = sceneKey
			e.scenery = scenery
		}
		if e.lanterns.eaveAtlas == nil || e.lanterns.scale != req.Scale || e.lanterns.density != req.Density {
			e.lanterns = lanterns
		}
		if e.drums.atlas == nil || e.drums.scale != req.Scale || e.drums.density != req.Density {
			e.drums = drums
		}
		if e.firecrackers.atlas == nil || e.firecrackers.scale != req.Scale || e.firecrackers.density != req.Density {
			e.firecrackers = firecrackers
		}
		if e.poles.img == nil || e.poles.scale != req.Scale || e.poles.density != req.Density {
			e.poles = poles
		}
		if e.lion.atlas == nil || e.lion.scale != req.Scale || e.lion.density != req.Density {
			e.lion = lion
		}
	}
}

func (e *lunarNewYearEffect) ensureCaches(frame decoration.Frame) {
	if e.sprites == nil {
		e.buildSpriteSheets()
	}
	sceneKey := lunarSceneKey{
		width:     frame.Size.Width,
		scale:     frame.Scale,
		density:   frame.Density,
		radius:    frame.CornerRadius,
		darkTheme: frame.DarkTheme,
	}
	if sceneKey != e.sceneKey {
		e.sceneKey = sceneKey
		e.scenery = buildLunarScenery(sceneKey)
	}
	if e.lanterns.eaveAtlas == nil || e.lanterns.scale != frame.Scale || e.lanterns.density != frame.Density {
		e.lanterns = buildLunarLanternSprites(frame.Scale, frame.Density)
	}
	if e.drums.atlas == nil || e.drums.scale != frame.Scale || e.drums.density != frame.Density {
		e.drums = buildLunarDrumSprites(frame.Scale, frame.Density)
	}
	if e.firecrackers.atlas == nil || e.firecrackers.scale != frame.Scale || e.firecrackers.density != frame.Density {
		e.firecrackers = buildLunarFirecrackerSprites(frame.Scale, frame.Density)
	}
	if e.poles.img == nil || e.poles.scale != frame.Scale || e.poles.density != frame.Density {
		e.poles = buildLunarPoleSprites(frame.Scale, frame.Density)
	}
	if e.lion.atlas == nil || e.lion.scale != frame.Scale || e.lion.density != frame.Density {
		e.lion = buildLunarLionSprites(frame.Scale, frame.Density)
	}

	tpl := ""
	if frame.Translate != nil {
		tpl = frame.Translate(lunarGreetingKey)
	}
	if e.greeting == "" || tpl != e.greetingTemplate || e.greetingDensity != frame.Density {
		e.greetingTemplate = tpl
		e.greetingDensity = frame.Density
		e.greeting = formatLunarGreeting(tpl)
		e.greetingStyle, e.greetingW, e.greetingH = measureLunarScrollText(e.greeting, 114, frame.Density, frame.MeasureText)
	}
}

func measureLunarScrollText(text string, maxLogicalW, density float32, measure func(string, ui.TextStyle) (ui.TextMetrics, error)) (style ui.TextStyle, textW, textH float32) {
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
		Size:   10.0 * density,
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
		style.Size = 8.8 * density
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

// Update synchronizes the event clock, light envelope and launcher edge.
func (e *lunarNewYearEffect) Update(frame decoration.Frame) decoration.LauncherEdge {
	if frame.Density <= 0 || frame.Scale <= 0 || frame.Size.Width <= 0 || frame.Size.Height <= 0 {
		e.Scene.Release()
		return decoration.LauncherEdge{}
	}
	targetQuiet := 1.0
	if frame.QueryActive {
		targetQuiet = 0.38
	}
	if frame.VisibleDelta <= 0 {
		e.quietMix = targetQuiet
	} else {
		rate := min(1, frame.VisibleDelta.Seconds()*6.0)
		e.quietMix += (targetQuiet - e.quietMix) * rate
	}

	e.ensureCaches(frame)

	e.Mount(fireworks.SceneKey{
		Size: frame.Size, Backdrop: e.scenery.backdrop, Foreground: e.scenery.foreground,
		Atlas: e.sprites, Reflections: e.reflections, Actor: e.lion.atlas, Greeting: e.greeting, Still: frame.ReducedMotion,
	}, frame, e.root)
	e.lights = lunarBurstLightList{}
	if frame.ReducedMotion {
		e.quietMix = 1
		return decoration.LauncherEdge{}
	}
	e.salute.Advance(frame)
	e.sampleSalute(nil, frame, &e.lights)
	e.festivalFireworksAt(nil, frame, frame.Elapsed.Seconds(), &e.lights)
	e.crackerReflections(frame)
	if edge := e.Edge(); edge.Count > 0 {
		return decoration.LauncherEdge{Size: ui.Size{Width: frame.Size.Width, Height: edge.Height}, Detail: edge}
	}
	return decoration.LauncherEdge{}
}

// Vary the glint phase independently for each seeded star.
func (e *lunarNewYearEffect) drawSkyStars(emit *woxview.ParticleEmitter, frame decoration.Frame, t float64, lights []lunarBurstLight) {
	width, height := frame.Size.Width, frame.Size.Height
	count := min(len(e.stars), max(10, int(width/(28*frame.Density))))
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
				alpha = min(1.0, alpha+boost*0.50)
				r *= float32(1.0 + 0.28*boost)
			}
		}

		kind := lunarSparkWarmWhite
		if st.FourPoint {
			kind = lunarSparkStar
		}
		emit.Emit(int(kind), x, y, r, alpha)
	}
}

// Convert the seeded distribution to logical paths once per viewport.
func (e *lunarNewYearEffect) drift(frame decoration.Frame) *woxview.Node {
	width, height, d := frame.Size.Width, frame.Size.Height, float64(frame.Density)
	count := min(len(e.petals), max(6, int(width/(50*frame.Density))))
	field := woxview.DriftField{Width: width, Height: height, Margin: max(8*frame.Density, frame.CornerRadius*0.4),
		First: int(lunarPetal0), Frames: 4, Frequency: 0.32, Travel: 10 * d, FadeIn: 0.14, FadeOut: 0.22, Particles: make([]woxview.DriftParticle, count)}
	for i, p := range e.petals[:count] {
		field.Particles[i] = woxview.DriftParticle{X: p.xFrac * float64(width), Phase: p.phase,
			Period: max(5, float64(height)/(p.fallSpeed*d)), Sway: p.swayAmp * d, Spin: p.spinSpeed, Radius: p.radius * d, Opacity: p.alpha}
	}
	return woxview.DriftingParticles(fireworks.Atlas(e.sprites), field, func() float64 { return e.quietMix })
}

// Offset the puff cycle for each chimney.
func (e *lunarNewYearEffect) drawChimneySmoke(emit *woxview.ParticleEmitter, frame decoration.Frame, t float64) {
	if e.scenery.height <= 0 || e.scenery.chimneyCount == 0 {
		return
	}
	topY := frame.Size.Height - e.scenery.height
	const smokePeriod = 4.6
	const puffCount = 4
	for ci := 0; ci < e.scenery.chimneyCount; ci++ {
		chim := e.scenery.chimneys[ci]
		baseX := chim.X
		baseY := topY + chim.Y
		for i := 0; i < puffCount; i++ {
			p := math.Mod(t/smokePeriod+float64(i)/float64(puffCount)+float64(ci)*0.41, 1.0)
			px := baseX + float32(p*8.0+math.Sin(p*4.0+float64(i))*1.8)*frame.Density
			py := baseY - float32(2.0+p*15.5)*frame.Density
			pr := float32(1.3+p*2.1) * frame.Density
			pa := art.Smoothstep(0, 0.16, p) * (1 - art.Smoothstep(0.35, 1.0, p)) * 0.24 * e.quietMix
			emit.Emit(int(lunarSmoke), px, py, pr, pa)
		}
	}
}

// Match rooftop and plaza highlights to the strongest nearby burst.
func (e *lunarNewYearEffect) drawEnvironmentGlow(emit *woxview.ParticleEmitter, frame decoration.Frame, lights []lunarBurstLight) {
	if len(lights) == 0 || e.scenery.height <= 0 || e.scenery.glowCount == 0 {
		return
	}
	topY := frame.Size.Height - e.scenery.height
	illumRadius := 175 * frame.Density
	illumRSq := float64(illumRadius * illumRadius)

	for i := 0; i < e.scenery.glowCount; i++ {
		pt := e.scenery.glowAnchors[i]
		wx := pt.X
		wy := topY + pt.Y
		bestBoost := 0.0
		bestKind := lunarBloomGold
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
					case lunarSparkCrimson:
						bestKind = lunarBloomCrimson
					case lunarSparkWarmWhite:
						bestKind = lunarBloomWarm
					default:
						bestKind = lunarBloomGold
					}
				}
			}
		}
		if bestBoost > 0.04 {
			emit.Emit(int(bestKind), wx, wy, 22*frame.Density, min(0.58, bestBoost*0.48))
		}
	}
}

// Keep the reflection rows independent of each scene's particle palette.
func (e *lunarNewYearEffect) recordReflection(emit *woxview.ParticleEmitter, frame decoration.Frame, cx, span float32, progress float64, kind lunarSpriteKind, strength float64, sky bool) {
	if emit != nil || strength <= 0.01 {
		return
	}
	row := 0
	switch kind {
	case lunarSparkWarmWhite:
		row = 1
	case lunarSparkCrimson:
		row = 2
	}
	e.Reflect(frame, cx, span, progress, row, strength, sky)
}

var sparks = fireworks.Palette[lunarSpriteKind]{
	Gold: lunarSparkGold, White: lunarSparkWarmWhite, Accent: lunarSparkCrimson, Star: lunarSparkStar,
	GoldBloom: lunarBloomGold, WhiteBloom: lunarBloomWarm, AccentBloom: lunarBloomCrimson,
	RocketRadius: 3.1, RocketTaper: 0.30, Radius: 2.8, Taper: 0.34, InnerRadius: 2.1, Gravity: 15,
}

// clampLunarFireworkY keeps firework burst centers low enough that outermost rays preserve top-edge headroom.
func clampLunarFireworkY(targetY, spread, density float32) float32 {
	return max(targetY, spread*1.18+6*density)
}

// Use visible time so hiding the launcher pauses the opening sequence.
func (e *lunarNewYearEffect) sampleSalute(
	emit *woxview.ParticleEmitter,
	frame decoration.Frame,
	burstLights *lunarBurstLightList,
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
	leftSpread := 30 * frame.Density
	rightSpread := 25 * frame.Density
	leftX := width * 0.28
	leftY := clampLunarFireworkY(height-90*frame.Density, leftSpread, frame.Density)
	rightX := width * 0.72
	rightY := clampLunarFireworkY(height-84*frame.Density, rightSpread, frame.Density)

	if ageSec < 0.38 {
		p := ageSec / 0.38
		sparks.Rocket(emit, leftX, height, leftY, p, frame.Density, lunarSparkCrimson, ritualDim)
		e.recordReflection(emit, frame, leftX, 42*frame.Density, p*0.4, lunarSparkCrimson, 0.34*ritualDim, true)
	}
	if ageSec >= 0.28 && ageSec < 0.68 {
		p := (ageSec - 0.28) / 0.40
		sparks.Rocket(emit, rightX, height, rightY, p, frame.Density, lunarSparkGold, ritualDim)
		e.recordReflection(emit, frame, rightX, 40*frame.Density, p*0.4, lunarSparkGold, 0.30*ritualDim, true)
	}

	if ageSec >= 0.38 && ageSec < 1.82 {
		p := (ageSec - 0.38) / 1.44
		sparks.Burst(emit, leftX, leftY, p, frame.Density, leftSpread, 22, lunarSparkCrimson, lunarSparkGold, 0x8811a, ritualDim, fireworks.DoubleRing)
		strength := 0.92 * art.Smoothstep(0, 0.08, p) * (1 - art.Smoothstep(0.30, 0.96, p)) * ritualDim
		burstLights.add(leftX, leftY, lunarSparkCrimson, strength)
		e.recordReflection(emit, frame, leftX, 96*frame.Density, p, lunarSparkCrimson, strength, true)
	}
	if ageSec >= 0.68 && ageSec < 2.08 {
		p := (ageSec - 0.68) / 1.40
		sparks.Burst(emit, rightX, rightY, p, frame.Density, rightSpread, 18, lunarSparkGold, lunarSparkWarmWhite, 0x8811b, ritualDim, fireworks.DoubleRing)
		strength := 0.84 * art.Smoothstep(0, 0.08, p) * (1 - art.Smoothstep(0.30, 0.96, p)) * ritualDim
		burstLights.add(rightX, rightY, lunarSparkGold, strength)
		e.recordReflection(emit, frame, rightX, 86*frame.Density, p, lunarSparkGold, strength, true)
	}
}

type lunarFireworkSlot struct {
	launchAt  float64
	frac      float64
	heightOff float32
	primary   lunarSpriteKind
	secondary lunarSpriteKind
	seed      uint64
	isClimax  bool
}

var lunarFestivalFireworkSlots = [3]lunarFireworkSlot{
	// Climax greeting fireworks (6.25..9s): staggered by 0.40s with top-edge headroom.
	{launchAt: 6.25, frac: 0.22, heightOff: 92, primary: lunarSparkCrimson, secondary: lunarSparkGold, seed: 0x9101, isClimax: true},
	{launchAt: 6.65, frac: 0.78, heightOff: 86, primary: lunarSparkWarmWhite, secondary: lunarSparkGold, seed: 0x9104, isClimax: true},
	// Ambient celebratory firework during second bow (16..18s).
	{launchAt: 16.2, frac: 0.75, heightOff: 86, primary: lunarSparkGold, secondary: lunarSparkCrimson, seed: 0x9202, isClimax: false},
}

// Schedule bursts around the scroll reveal and the final bow.
func (e *lunarNewYearEffect) festivalFireworksAt(
	emit *woxview.ParticleEmitter,
	frame decoration.Frame,
	t float64,
	burstLights *lunarBurstLightList,
) {
	width, height := frame.Size.Width, frame.Size.Height
	stageL, stageR, ok := lunarStageBounds(width, frame.Density, frame.CornerRadius)
	if !ok || width < 260*frame.Density {
		return
	}
	cycleIdx := int64(math.Floor(t / lunarCyclePeriod))
	cyclePos := math.Mod(t, lunarCyclePeriod)
	if cyclePos < 0 {
		cyclePos += lunarCyclePeriod
	}
	variety := lunarCycleVariety(cycleIdx)
	span := stageR - stageL

	const ascentDur = 0.40
	const burstDur = 1.65

	for si, sl := range lunarFestivalFireworkSlots {
		localT := cyclePos - sl.launchAt
		if localT < 0 || localT >= ascentDur+burstDur {
			continue
		}
		targetX := stageL + float32(sl.frac)*span
		spread := float32(22) * frame.Density
		rays := 16
		intensity := 0.80 * e.quietMix
		if sl.isClimax {
			spread = 33 * frame.Density
			rays = 24
			intensity = min(1.0, 1.12*e.quietMix)
		}
		targetY := clampLunarFireworkY(height-sl.heightOff*frame.Density, spread, frame.Density)
		style := variety.fwStyleA
		if si == 1 {
			style = variety.fwStyleB
		} else if si == 2 {
			style = variety.fwStyleC
		}

		if localT < ascentDur {
			p := localT / ascentDur
			sparks.Rocket(emit, targetX, height, targetY, p, frame.Density, sl.primary, intensity)
			fade := art.Smoothstep(0, 0.14, p) * art.Smoothstep(1, 0.76, p)
			e.recordReflection(emit, frame, targetX, 34*frame.Density, 0.16, sl.primary, 0.24*fade*intensity, true)
		} else {
			p := (localT - ascentDur) / burstDur
			sparks.Burst(emit, targetX, targetY, p, frame.Density, spread, rays, sl.primary, sl.secondary, sl.seed^uint64(cycleIdx), intensity, style)
			strength := 0.92 * art.Smoothstep(0, 0.08, p) * (1 - art.Smoothstep(0.30, 0.96, p)) * intensity
			burstLights.add(targetX, targetY, sl.primary, strength)
			e.recordReflection(emit, frame, targetX, 94*frame.Density, p, sl.primary, strength, true)
		}
	}
}

// A still scene holds the lanterns at rest and the lion presenting the scroll.
func (e *lunarNewYearEffect) root(frame decoration.Frame) *woxview.Node {
	frame.Translate, frame.MeasureText = nil, nil
	root := &woxview.Node{Type: woxview.NodeStack, Children: []*woxview.Node{
		fireworks.Field(e.sprites, func(at time.Duration, field *woxview.ParticleEmitter) {
			e.drawSkyStars(field, frame, at.Seconds(), nil)
		}),
		fireworks.Scenery(e.scenery.backdrop, frame.Size, e.scenery.height),
	}}
	if !frame.ReducedMotion {
		root.Children = append(root.Children, fireworks.Field(e.sprites, func(at time.Duration, field *woxview.ParticleEmitter) {
			e.sampleSalute(field, frame, nil)
			e.festivalFireworksAt(field, frame, at.Seconds(), nil)
		}), e.Sky(e.reflections, frame.Size.Height))
	}
	root.Children = append(root.Children, fireworks.Scenery(e.scenery.foreground, frame.Size, e.scenery.height))
	if !frame.ReducedMotion {
		root.Children = append(root.Children, fireworks.Field(e.sprites, func(at time.Duration, field *woxview.ParticleEmitter) { e.drawChimneySmoke(field, frame, at.Seconds()) }))
	}
	root.Children = append(root.Children, e.lanternNode(frame))
	if !frame.ReducedMotion {
		root.Children = append(root.Children, e.crackerNode(frame))
	}
	root.Children = append(root.Children, e.drumNode(frame), e.poleNode(frame), e.lionNode(frame))
	if !frame.ReducedMotion {
		root.Children = append(root.Children, e.drift(frame), fireworks.Field(e.sprites, func(at time.Duration, field *woxview.ParticleEmitter) {
			e.drawEnvironmentGlow(field, frame, e.lights.items[:e.lights.count])
		}))
	}
	return root
}
