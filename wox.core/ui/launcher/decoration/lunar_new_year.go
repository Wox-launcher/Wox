package decoration

import (
	"image"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	ui "wox/ui/runtime"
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

var lunarNewYear = Definition{
	ID:               "lunar_new_year",
	NameKey:          "i18n:ui_holiday_decoration_lunar_new_year",
	PeriodStartingIn: lunarNewYearPeriod,
	Audience:         AudienceLunarNewYear,
	Height:           lunarNewYearSkyHeight,
	New:              func() Effect { return newLunarNewYearEffect() },
}

func init() { register(&lunarNewYear) }

type lunarNewYearEffect struct {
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
	stars            []newYearSkyStar
	petals           []lunarPlumPetal
	salute           newYearSalute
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

func (l *lunarBurstLightList) add(x, y float32, kind lunarSpriteKind, strength float64) {
	if strength <= 0.01 || l.count >= len(l.items) {
		return
	}
	l.items[l.count] = lunarBurstLight{x: x, y: y, kind: kind, strength: strength}
	l.count++
}

// Seed the sky and petal trajectories independently of the raster caches.
func newLunarNewYearEffect() *lunarNewYearEffect {
	rng := rand.New(rand.NewPCG(2027, 8888))

	stars := make([]newYearSkyStar, 26)
	for i := range stars {
		fourPoint := i%4 == 0
		radius := 1.05 + 0.85*rng.Float64()
		alpha := 0.24 + 0.28*rng.Float64()
		if fourPoint {
			radius += 0.75
			alpha += 0.14
		}
		stars[i] = newYearSkyStar{
			xFrac:     0.03 + 0.94*rng.Float64(),
			yFrac:     0.06 + 0.42*rng.Float64(),
			phase:     rng.Float64(),
			speed:     0.22 + 0.34*rng.Float64(),
			radius:    radius,
			alpha:     alpha,
			fourPoint: fourPoint,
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

	effect := &lunarNewYearEffect{
		stars:    stars,
		petals:   petals,
		quietMix: 1.0,
	}
	effect.buildSpriteSheets()
	return effect
}

// Build both fixed-size atlases together at creation and after an idle trim.
func (e *lunarNewYearEffect) buildSpriteSheets() {
	e.sprites = buildLunarSpriteSheet()
	e.reflections = buildLunarReflectionSheet()
}

func buildLunarSpriteSheet() *ui.Image {
	sheet := image.NewNRGBA(image.Rect(0, 0, sparkAlphaLevels*sparkSpriteSize, int(lunarSpriteKindCount)*sparkSpriteSize))
	c := float64(sparkSpriteSize-1) / 2.0
	maxR := float64(sparkSpriteSize)/2.0 - 1.0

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

		for level := 0; level < sparkAlphaLevels; level++ {
			alphaScale := float64(level) / float64(sparkAlphaLevels-1)
			if alphaScale <= 0 {
				continue
			}
			ox := level * sparkSpriteSize
			oy := int(kind) * sparkSpriteSize
			for py := 0; py < sparkSpriteSize; py++ {
				for px := 0; px < sparkSpriteSize; px++ {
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
						intensity = math.Exp(-5.2*d*d) * smoothstep(1, 0.25, d)
					case lunarSmoke:
						intensity = math.Exp(-4.0*d*d) * smoothstep(1, 0.20, d)
					case lunarShadow:
						// Elliptical soft contact shadow for lion feet on pole caps
						sd := math.Hypot(dx/0.85, dy/0.35)
						if sd < 1 {
							intensity = math.Exp(-3.5*sd*sd) * smoothstep(1, 0.3, sd)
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
							intensity = smoothstep(1, 0.25, pd) * 0.94
							core := math.Exp(-4.5 * pd * pd)
							r += (255 - r) * core * 0.34
							g += (214 - g) * core * 0.34
							b += (224 - b) * core * 0.34
						}
					case lunarSparkStar:
						core := math.Exp(-14 * d * d)
						rayH := math.Exp(-math.Abs(dy)*16) * math.Exp(-math.Abs(dx)*2.5)
						rayV := math.Exp(-math.Abs(dx)*16) * math.Exp(-math.Abs(dy)*2.5)
						intensity = min(1, (core+0.82*(rayH+rayV))*smoothstep(1, 0.45, d))
						r, g, b = 255, 250, 232
					default:
						core := math.Exp(-12 * d * d)
						halo := math.Exp(-3.6*d*d) * 0.48
						intensity = min(1, (core+halo)*smoothstep(1, 0.3, d))
						r += (255 - r) * core * 0.72
						g += (255 - g) * core * 0.72
						b += (255 - b) * core * 0.72
					}
					setBlendPixel(sheet, ox+px, oy+py, r, g, b, intensity*alphaScale)
				}
			}
		}
	}
	return freezeImage(sheet)
}

func buildLunarReflectionSheet() *ui.Image {
	const rows = 6 // 0..2: downward edge (gold, warmWhite, crimson); 3..5: upward sky-bottom glow
	sheet := image.NewNRGBA(image.Rect(0, 0, reflectionAlphaLevels*reflectionSpriteW, rows*reflectionSpriteH))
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

		for level := 0; level < reflectionAlphaLevels; level++ {
			alphaScale := float64(level) / float64(reflectionAlphaLevels-1)
			if alphaScale <= 0 {
				continue
			}
			ox := level * reflectionSpriteW
			oy := kind * reflectionSpriteH
			for py := 0; py < reflectionSpriteH; py++ {
				v := (float64(py) + 0.5) / float64(reflectionSpriteH)
				if isUpward {
					v = 1 - v
				}
				yDecay := math.Exp(-3.1 * v)
				edgeCatch := math.Exp(-v * 16.0)
				for px := 0; px < reflectionSpriteW; px++ {
					u := ((float64(px)+0.5)/float64(reflectionSpriteW))*2.0 - 1.0
					xFalloff := math.Exp(-3.1*u*u) * smoothstep(1, 0.65, math.Abs(u))
					intensity := (0.48*yDecay + 0.52*edgeCatch) * xFalloff
					if intensity <= 0.004 {
						continue
					}
					r := br + (255-br)*edgeCatch*0.45
					g := bg + (255-bg)*edgeCatch*0.45
					b := bb + (255-bb)*edgeCatch*0.45
					setBlendPixel(sheet, ox+px, oy+py, r, g, b, min(1, intensity*alphaScale))
				}
			}
		}
	}
	return freezeImage(sheet)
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
	e.sprites, e.reflections = nil, nil
	e.sceneKey, e.scenery = lunarSceneKey{}, lunarScenery{}
	e.lanterns, e.drums = lunarLanternSprites{}, lunarDrumSprites{}
	e.firecrackers, e.poles = lunarFirecrackerSprites{}, lunarPoleSprites{}
	e.lion = lunarLionSprites{}
}

func (e *lunarNewYearEffect) ensureCaches(frame Frame) {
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

func (e *lunarNewYearEffect) Draw(list *ui.DisplayList, frame Frame) FrameResult {
	result := FrameResult{Animate: true}
	if frame.Density <= 0 || frame.Scale <= 0 || frame.Size.Width <= 0 || frame.Size.Height <= 0 {
		return result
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

	detail := lunarEdgeDetail{
		sheet:  e.reflections,
		height: maxReflectionHeight * frame.Density,
	}
	t := frame.Elapsed.Seconds()

	var burstLights lunarBurstLightList

	// 1. Sky layer: twinkling stars.
	e.drawSkyStars(list, frame, t, nil)

	// 2. Far layer: 3-layer Shan-Shui mountains, valley mist, distant trees/windows.
	if e.scenery.backdrop != nil && e.scenery.height > 0 {
		topY := frame.Size.Height - e.scenery.height
		list.DrawImage(e.scenery.backdrop, ui.Rect{X: 0, Y: topY, Width: frame.Size.Width, Height: e.scenery.height})
	}

	// Fireworks bloom in front of distant mountains and behind town roofs & lion.
	e.updateSalute(list, &detail, frame, &burstLights)
	e.drawFestivalFireworks(list, &detail, frame, t, &burstLights)

	// 3. Static temple fair foreground: ancient town clusters, pagoda, paifang, plum trees & bluestone plaza.
	if e.scenery.foreground != nil && e.scenery.height > 0 {
		topY := frame.Size.Height - e.scenery.height
		list.DrawImage(e.scenery.foreground, ui.Rect{X: 0, Y: topY, Width: frame.Size.Width, Height: e.scenery.height})
	}

	// 4. Festival props: chimney smoke, lantern strings + eave lanterns, burning firecracker strings, drums & poles.
	e.drawChimneySmoke(list, frame, t)
	e.drawLanternStringsAndEaves(list, frame, t)
	e.drawFirecrackerStrings(list, &detail, frame, t)
	e.drawFestivalDrums(list, frame, t)
	e.drawLunarPoles(list, frame, t)

	// 5. Hero protagonist: Southern Lion Dance + 3-part silk scroll.
	e.drawLunarLionDance(list, &detail, frame, t, burstLights.items[:burstLights.count])

	// 6. Foreground atmosphere: rotating drifting plum petals + rooftop/drum/plaza firework glow.
	e.drawDriftingPetals(list, frame, t)
	e.drawEnvironmentGlow(list, frame, burstLights.items[:burstLights.count])

	if detail.count > 0 {
		result.Edge = LauncherEdge{
			Size:   ui.Size{Width: frame.Size.Width, Height: detail.height},
			Detail: detail,
		}
	}
	return result
}

func (e *lunarNewYearEffect) drawSprite(list *ui.DisplayList, kind lunarSpriteKind, x, y, radius float32, alpha float64) {
	if e.sprites == nil || radius <= 0 || alpha <= 0.01 {
		return
	}
	a := min(1, max(0, alpha))
	level := float32(math.Round(a * (sparkAlphaLevels - 1)))
	list.DrawImageRegion(e.sprites,
		ui.Rect{X: level * sparkSpriteSize, Y: float32(kind) * sparkSpriteSize, Width: sparkSpriteSize, Height: sparkSpriteSize},
		ui.Rect{X: x - radius, Y: y - radius, Width: 2 * radius, Height: 2 * radius})
}

func (e *lunarNewYearEffect) drawSkyStars(list *ui.DisplayList, frame Frame, t float64, lights []lunarBurstLight) {
	width, height := frame.Size.Width, frame.Size.Height
	count := min(len(e.stars), max(10, int(width/(28*frame.Density))))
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
				alpha = min(1.0, alpha+boost*0.50)
				r *= float32(1.0 + 0.28*boost)
			}
		}

		kind := lunarSparkWarmWhite
		if st.fourPoint {
			kind = lunarSparkStar
		}
		e.drawSprite(list, kind, x, y, r, alpha)
	}
}

func (e *lunarNewYearEffect) drawDriftingPetals(list *ui.DisplayList, frame Frame, t float64) {
	width, height := frame.Size.Width, frame.Size.Height
	count := min(len(e.petals), max(6, int(width/(50*frame.Density))))
	corner := max(float32(0), frame.CornerRadius)
	margin := max(8*frame.Density, corner*0.4)
	spanH := float64(height)

	for _, pt := range e.petals[:count] {
		period := max(5.0, spanH/(pt.fallSpeed*float64(frame.Density)))
		p := math.Mod(pt.phase+t/period, 1.0)
		y := float32(p) * height
		x := float32(pt.xFrac)*width + float32(pt.swayAmp*math.Sin(2*math.Pi*(t*0.32+pt.phase))+p*10.0)*frame.Density
		if width > 2*margin {
			x = min(width-margin, max(margin, x))
		}
		fade := smoothstep(0, 0.14, p) * smoothstep(1, 0.78, p)
		alpha := pt.alpha * fade * e.quietMix
		rotIdx := int(math.Floor((t*pt.spinSpeed+pt.phase)*4.0)) & 3
		e.drawSprite(list, lunarPetal0+lunarSpriteKind(rotIdx), x, y, float32(pt.radius)*frame.Density, alpha)
	}
}

func (e *lunarNewYearEffect) drawChimneySmoke(list *ui.DisplayList, frame Frame, t float64) {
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
			pa := smoothstep(0, 0.16, p) * (1 - smoothstep(0.35, 1.0, p)) * 0.24 * e.quietMix
			e.drawSprite(list, lunarSmoke, px, py, pr, pa)
		}
	}
}

func (e *lunarNewYearEffect) drawEnvironmentGlow(list *ui.DisplayList, frame Frame, lights []lunarBurstLight) {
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
			e.drawSprite(list, bestKind, wx, wy, 22*frame.Density, min(0.58, bestBoost*0.48))
		}
	}
}

func (e *lunarNewYearEffect) recordReflection(list *ui.DisplayList, detail *lunarEdgeDetail, frame Frame, cx, baseHalfSpan float32, burstProgress float64, kind lunarSpriteKind, strength float64, includeSkyGlow bool) {
	if e.reflections == nil || strength <= 0.01 {
		return
	}
	rowKind := 0 // gold
	switch kind {
	case lunarSparkWarmWhite:
		rowKind = 1
	case lunarSparkCrimson:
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
	q := max(float32(2), 2*frame.Density)
	qLeft := max(corner, float32(math.Round(float64(left/q)))*q)
	qRight := min(frame.Size.Width-corner, float32(math.Round(float64(right/q)))*q)
	qSpan := qRight - qLeft
	if qSpan < 4*frame.Density {
		qLeft, qSpan = left, span
	}
	detail.reflections[detail.count] = lunarReflection{
		x:     qLeft,
		width: qSpan,
		kind:  uint8(rowKind),
		level: uint8(level),
	}
	detail.count++
}

func (e *lunarNewYearEffect) drawFireworkRocket(list *ui.DisplayList, x, startY, endY float32, progress float64, density float32, kind lunarSpriteKind, intensity float64) {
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
		r := (3.1 - float32(i)*0.30) * density
		a := (0.95 - float32(i)*0.11) * float32(fade)
		k := kind
		if i == 0 {
			k = lunarSparkWarmWhite
		}
		e.drawSprite(list, k, x, ty, r, float64(a))
	}
}

type lunarFireworkStyle uint8

const (
	fwWillow lunarFireworkStyle = iota
	fwDoubleRing
	fwStardust
)

func (e *lunarNewYearEffect) drawFireworkBurst(list *ui.DisplayList, cx, cy float32, progress float64, density, maxSpread float32, rays int, primary, secondary lunarSpriteKind, seed uint64, intensity float64) {
	e.drawFireworkBurstStyled(list, cx, cy, progress, density, maxSpread, rays, primary, secondary, seed, intensity, fwDoubleRing)
}

func (e *lunarNewYearEffect) drawFireworkBurstStyled(list *ui.DisplayList, cx, cy float32, progress float64, density, maxSpread float32, rays int, primary, secondary lunarSpriteKind, seed uint64, intensity float64, style lunarFireworkStyle) {
	u := 1 - progress
	expand := 1 - u*u*u
	droop := float32(progress*progress) * 15 * density
	alpha := smoothstep(0, 0.05, progress) * (1 - smoothstep(0.42, 1, progress)) * intensity

	bloomKind := lunarBloomGold
	switch primary {
	case lunarSparkCrimson:
		bloomKind = lunarBloomCrimson
	case lunarSparkWarmWhite:
		bloomKind = lunarBloomWarm
	}
	bloomAlpha := smoothstep(0, 0.12, progress) * (1 - smoothstep(0.32, 0.92, progress)) * 0.65 * intensity
	e.drawSprite(list, bloomKind, cx, cy, maxSpread*1.35*float32(0.55+0.45*expand), bloomAlpha)

	if progress < 0.24 {
		flash := (1 - progress/0.24) * intensity
		e.drawSprite(list, lunarSparkStar, cx, cy, (12+8*float32(progress))*density, 0.92*flash)
	}

	droopScale := float32(15)
	if style == fwWillow {
		droopScale = 29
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
		kDroop[k] = float32(pk*pk) * droopScale * density
		kRadius[k] = (2.8 - float32(k)*0.34) * rBaseScale
		kAlphaScale[k] = 1 - 0.15*float64(k)
	}

	invRays := 2 * math.Pi / float64(rays)
	for i := 0; i < rays; i++ {
		angle := float64(i)*invRays + (newYearHash(int64(i), seed)-0.5)*0.20
		speed := 0.78 + 0.34*newYearHash(int64(i), seed^0x33aa)
		cosA, sinA := math.Cos(angle), math.Sin(angle)
		spreadSpeed := float64(maxSpread) * speed

		twinkle := 1.0
		if style == fwStardust && progress > 0.35 {
			twinkle = 0.30 + 0.70*math.Abs(math.Sin(progress*32+float64(i)*2.3))
		} else if progress > 0.55 {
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
			if style == fwWillow {
				if k < 2 {
					kind = lunarSparkWarmWhite
				} else {
					kind = lunarSparkGold
				}
			} else if k == 0 && progress < 0.45 {
				kind = lunarSparkWarmWhite
			} else if (style == fwStardust && k <= 1 && i%2 == 0 && progress > 0.32) || (k == 0 && i%4 == 0 && progress < 0.72) {
				kind = lunarSparkStar
			}
			e.drawSprite(list, kind, px, py, kRadius[k], rayAlpha*kAlphaScale[k])
		}

		if (style == fwWillow || progress > 0.32) && i%3 == 0 {
			emberStart := 0.32
			if style == fwWillow {
				emberStart = 0.16
			}
			emberP := max(0, (progress-emberStart)/(1-emberStart))
			ex := cx + float32(cosA*spreadSpeed*0.92)
			ey := cy + float32(sinA*spreadSpeed*0.92) + droop + float32(emberP*emberP)*droopScale*0.65*density
			if ey >= -4*density {
				e.drawSprite(list, secondary, ex, ey, 1.55*density, alpha*(1-emberP)*0.72)
			}
		}

		if i%2 == 0 {
			innerExp := expand
			if style == fwDoubleRing {
				ip := max(0, (progress-0.14)/0.86)
				iku := 1 - ip
				innerExp = 1 - iku*iku*iku
			}
			innerDist := spreadSpeed * 0.48 * innerExp
			ix := cx + float32(cosA*innerDist)
			iy := cy + float32(sinA*innerDist) + droop*0.60
			if iy >= -6*density {
				e.drawSprite(list, secondary, ix, iy, 2.1*density, alpha*0.85)
			}
		}
	}
}

// clampLunarFireworkY keeps firework burst centers low enough that outermost rays preserve top-edge headroom.
func clampLunarFireworkY(targetY, spread, density float32) float32 {
	return max(targetY, spread*1.18+6*density)
}

func (e *lunarNewYearEffect) updateSalute(
	list *ui.DisplayList,
	detail *lunarEdgeDetail,
	frame Frame,
	burstLights *lunarBurstLightList,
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
	leftSpread := 30 * frame.Density
	rightSpread := 25 * frame.Density
	leftX := width * 0.28
	leftY := clampLunarFireworkY(height-90*frame.Density, leftSpread, frame.Density)
	rightX := width * 0.72
	rightY := clampLunarFireworkY(height-84*frame.Density, rightSpread, frame.Density)

	if ageSec < 0.38 {
		p := ageSec / 0.38
		e.drawFireworkRocket(list, leftX, height, leftY, p, frame.Density, lunarSparkCrimson, ritualDim)
		e.recordReflection(list, detail, frame, leftX, 42*frame.Density, p*0.4, lunarSparkCrimson, 0.34*ritualDim, true)
	}
	if ageSec >= 0.28 && ageSec < 0.68 {
		p := (ageSec - 0.28) / 0.40
		e.drawFireworkRocket(list, rightX, height, rightY, p, frame.Density, lunarSparkGold, ritualDim)
		e.recordReflection(list, detail, frame, rightX, 40*frame.Density, p*0.4, lunarSparkGold, 0.30*ritualDim, true)
	}

	if ageSec >= 0.38 && ageSec < 1.82 {
		p := (ageSec - 0.38) / 1.44
		e.drawFireworkBurst(list, leftX, leftY, p, frame.Density, leftSpread, 22, lunarSparkCrimson, lunarSparkGold, 0x8811a, ritualDim)
		strength := 0.92 * smoothstep(0, 0.08, p) * (1 - smoothstep(0.30, 0.96, p)) * ritualDim
		burstLights.add(leftX, leftY, lunarSparkCrimson, strength)
		e.recordReflection(list, detail, frame, leftX, 96*frame.Density, p, lunarSparkCrimson, strength, true)
	}
	if ageSec >= 0.68 && ageSec < 2.08 {
		p := (ageSec - 0.68) / 1.40
		e.drawFireworkBurst(list, rightX, rightY, p, frame.Density, rightSpread, 18, lunarSparkGold, lunarSparkWarmWhite, 0x8811b, ritualDim)
		strength := 0.84 * smoothstep(0, 0.08, p) * (1 - smoothstep(0.30, 0.96, p)) * ritualDim
		burstLights.add(rightX, rightY, lunarSparkGold, strength)
		e.recordReflection(list, detail, frame, rightX, 86*frame.Density, p, lunarSparkGold, strength, true)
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

func (e *lunarNewYearEffect) drawFestivalFireworks(
	list *ui.DisplayList,
	detail *lunarEdgeDetail,
	frame Frame,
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
			e.drawFireworkRocket(list, targetX, height, targetY, p, frame.Density, sl.primary, intensity)
			fade := smoothstep(0, 0.14, p) * smoothstep(1, 0.76, p)
			e.recordReflection(list, detail, frame, targetX, 34*frame.Density, 0.16, sl.primary, 0.24*fade*intensity, true)
		} else {
			p := (localT - ascentDur) / burstDur
			e.drawFireworkBurstStyled(list, targetX, targetY, p, frame.Density, spread, rays, sl.primary, sl.secondary, sl.seed^uint64(cycleIdx), intensity, style)
			strength := 0.92 * smoothstep(0, 0.08, p) * (1 - smoothstep(0.30, 0.96, p)) * intensity
			burstLights.add(targetX, targetY, sl.primary, strength)
			e.recordReflection(list, detail, frame, targetX, 94*frame.Density, p, sl.primary, strength, true)
		}
	}
}

type lunarReflection struct {
	x, width float32
	kind     uint8 // 0=gold, 1=warmWhite, 2=crimson
	level    uint8
}

// lunarEdgeDetail is a comparable value type holding firework, firecracker, and lion
// glass-edge reflections along the launcher's top edge.
type lunarEdgeDetail struct {
	sheet       *ui.Image
	reflections [16]lunarReflection
	count       uint8
	height      float32
}

func (d lunarEdgeDetail) Bounds() ui.Rect {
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

func (d lunarEdgeDetail) Draw(list *ui.DisplayList) {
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
