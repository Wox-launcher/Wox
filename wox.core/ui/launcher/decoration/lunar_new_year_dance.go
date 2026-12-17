package decoration

import (
	"math"

	ui "wox/ui/runtime"
)

type lionHopResult struct {
	x, y         float32
	bodyPose     int
	headCol      int
	headRow      int
	headBobY     float32
	shadowScale  float32
	landed       bool
	landProgress float64
}

type lunarCycleVarietyConfig struct {
	doubleBlink bool
	tiltSign    int
	jumpScale   float32
	idleStyle   int
	fwStyleA    lunarFireworkStyle
	fwStyleB    lunarFireworkStyle
	fwStyleC    lunarFireworkStyle
}

// lunarCycleVariety returns deterministic per-cycle variations seeded by cycleIdx so consecutive
// 20s loops feel alive without causing per-frame jitter.
func lunarCycleVariety(cycleIdx int64) lunarCycleVarietyConfig {
	h0 := newYearHash(cycleIdx, 0x91e10da5)
	h1 := newYearHash(cycleIdx, 0x4b72e6f1)
	h2 := newYearHash(cycleIdx, 0xc3948ab7)
	h3 := newYearHash(cycleIdx, 0x7e21d903)
	h4 := newYearHash(cycleIdx, 0x55a8f12c)

	tilt := 1
	if h1 >= 0.5 {
		tilt = -1
	}
	styles := [3]lunarFireworkStyle{fwWillow, fwDoubleRing, fwStardust}
	sA := styles[int(h3*3)%3]
	sB := styles[(int(h3*3)+1+int(h4*2))%3]
	sC := styles[int(h4*3)%3]

	return lunarCycleVarietyConfig{
		doubleBlink: h0 > 0.45,
		tiltSign:    tilt,
		jumpScale:   float32(0.90 + 0.20*h2),
		idleStyle:   int(h1*3) % 3,
		fwStyleA:    sA,
		fwStyleB:    sB,
		fwStyleC:    sC,
	}
}

// evaluateLionHop computes a physically grounded jump from (fromX, fromY) to (toX, toY)
// with zero horizontal sliding during crouch (0..15%) and landing/rebound (80..100%),
// using smooth transition poses (launch -> tuckTrans -> apex -> reachTrans -> descend -> landing -> rebound -> stand).
func evaluateLionHop(u float64, fromX, fromY, toX, toY, arcH, density float32, dir int, glanceAtViewer bool) lionHopResult {
	u = min(1, max(0, u))
	sideCol, threeQuarterCol := 0, 2
	if dir < 0 {
		sideCol, threeQuarterCol = 7, 6
	}

	switch {
	case u < 0.15:
		return lionHopResult{
			x:           fromX,
			y:           fromY,
			bodyPose:    0, // crouch
			headCol:     sideCol,
			headRow:     2,
			shadowScale: 1.0,
		}
	case u < 0.80:
		fu := (u - 0.15) / 0.65
		hx := fu * fu * (3 - 2*fu)
		x := fromX + float32(hx)*(toX-fromX)
		baseY := fromY + float32(fu)*(toY-fromY)
		lift := float32(4.0*fu*(1.0-fu)) * arcH
		y := baseY - lift
		shadow := max(float32(0.22), 1.0-lift/(max(1, arcH)*1.2))

		var pose, hCol, hRow int
		apexCol := sideCol
		if glanceAtViewer {
			apexCol = threeQuarterCol
		}
		switch {
		case u < 0.26:
			pose, hCol, hRow = 1, sideCol, 1 // launch stretch
		case u < 0.36:
			pose, hCol, hRow = 2, sideCol, 1 // tuckTransition
		case u < 0.56:
			pose, hCol, hRow = 3, apexCol, 0 // apex tucked-legs glide
		case u < 0.67:
			pose, hCol, hRow = 4, sideCol, 2 // reachTransition
		default:
			pose, hCol, hRow = 5, sideCol, 2 // descend reach
		}
		return lionHopResult{
			x:           x,
			y:           y,
			bodyPose:    pose,
			headCol:     hCol,
			headRow:     hRow,
			shadowScale: shadow,
		}
	case u < 0.90:
		lp := (u - 0.80) / 0.10
		return lionHopResult{
			x:            toX,
			y:            toY,
			bodyPose:     6, // landing squash
			headCol:      sideCol,
			headRow:      2,
			headBobY:     float32(1.15*math.Sin(lp*math.Pi)) * density,
			shadowScale:  1.05,
			landed:       true,
			landProgress: lp,
		}
	case u < 0.96:
		return lionHopResult{
			x:           toX,
			y:           toY,
			bodyPose:    7, // rebound bounce
			headCol:     sideCol,
			headRow:     0,
			headBobY:    -0.45 * density,
			shadowScale: 1.0,
		}
	default:
		return lionHopResult{
			x:           toX,
			y:           toY,
			bodyPose:    8, // stand
			headCol:     sideCol,
			headRow:     0,
			shadowScale: 1.0,
		}
	}
}

// evaluateTurnaround computes a unified 5-step turnaround (with head leading the body through
// side -> 45deg -> front -> 45deg -> opposite side) so neither left nor right pole ever snaps.
func evaluateTurnaround(u float64, rightToLeft bool) (bodyPose int, bodyFlipLeft bool, headCol, headRow int) {
	u = min(1, max(0, u))
	if rightToLeft {
		switch {
		case u < 0.20:
			return 8, false, 2, 0 // body R, head R-3/4
		case u < 0.40:
			return 13, false, 3, 0 // body R-45, head front
		case u < 0.60:
			return 14, false, 6, 0 // body front, head L-3/4
		case u < 0.80:
			return 13, true, 7, 0 // body L-45, head L
		default:
			return 8, true, 7, 0 // body L, head L
		}
	}
	switch {
	case u < 0.20:
		return 8, true, 6, 0 // body L, head L-3/4
	case u < 0.40:
		return 13, true, 3, 0 // body L-45, head front
	case u < 0.60:
		return 14, false, 2, 0 // body front, head R-3/4
	case u < 0.80:
		return 13, false, 0, 0 // body R-45, head R
	default:
		return 8, false, 0, 0 // body R, head R
	}
}

// drumVibrationAt returns deterministic (left, right) 4-state drummer/drum frames:
// 0=idle, 1=wind-up (-0.12s..0s before hit), 2=strike (0..0.11s), 3=rebound (0.11..0.24s).
func drumVibrationAt(cyclePos float64) (leftVib, rightVib int) {
	pulse := func(trigger float64) int {
		age := cyclePos - trigger
		if age >= -0.12 && age < 0 {
			return 1 // wind-up before strike
		}
		if age >= 0 && age < 0.11 {
			return 2 // strike impact
		}
		if age >= 0.11 && age < 0.24 {
			return 3 // rebound
		}
		return 0
	}
	for _, ts := range [3]float64{1.72, 2.62, 3.52} {
		if v := pulse(ts); v != 0 {
			leftVib = v
		}
	}
	// Tallest pole arrival (3.72), rear-up, rhythmic two-bow greeting, & scroll climax drumming
	for _, ts := range [9]float64{3.72, 4.10, 4.98, 5.62, 6.00, 6.45, 7.10, 7.75, 8.40} {
		if v := pulse(ts); v != 0 {
			leftVib, rightVib = v, v
		}
	}
	for _, ts := range [5]float64{9.55, 10.20, 10.85, 15.50, 16.40} {
		if v := pulse(ts); v != 0 {
			rightVib = v
		}
	}
	if v := pulse(15.50); v != 0 {
		leftVib = v
	}
	return leftVib, rightVib
}

func (e *lunarNewYearEffect) drawLunarLionDance(list *ui.DisplayList, detail *lunarEdgeDetail, frame Frame, t float64, _ []lunarBurstLight) {
	if e.lion.atlas == nil || e.lion.headAtlas == nil || e.scenery.height <= 0 || e.scenery.stageR <= e.scenery.stageL {
		return
	}
	cycleIdx := int64(math.Floor(t / lunarCyclePeriod))
	cyclePos := math.Mod(t, lunarCyclePeriod)
	if cyclePos < 0 {
		cyclePos += lunarCyclePeriod
	}
	variety := lunarCycleVariety(cycleIdx)
	topY := frame.Size.Height - e.scenery.height

	var px [7]float32
	var py [7]float32
	for i := 0; i < 7; i++ {
		px[i] = e.scenery.poles[i].X
		py[i] = topY + e.scenery.poles[i].Y
	}

	var lionX, lionY float32
	var poleContactY float32
	var bodyPose, headCol, headRow int
	var bodyFlipLeft bool
	var headBobY float32
	var shadowScale float32 = 1.0
	var scrollOpen float64
	var scrollCenterX, scrollAnchorY float32

	applyHop := func(u float64, fromIdx, toIdx int, arcH float32, dir int, glanceAtViewer bool) {
		res := evaluateLionHop(u, px[fromIdx], py[fromIdx], px[toIdx], py[toIdx], arcH*variety.jumpScale, frame.Density, dir, glanceAtViewer)
		lionX, lionY = res.x, res.y
		bodyPose, headCol, headRow = res.bodyPose, res.headCol, res.headRow
		headBobY = res.headBobY
		shadowScale = res.shadowScale
		bodyFlipLeft = dir < 0
		poleContactY = py[toIdx]
		if u < 0.45 {
			poleContactY = py[fromIdx]
		}
		if res.landed {
			p := res.landProgress
			e.drawSprite(list, lunarSparkWarmWhite, px[toIdx], py[toIdx], 4.2*frame.Density, (1-p)*0.58*e.quietMix)
			for di := -1; di <= 1; di += 2 {
				e.drawSprite(list, lunarSparkGold, px[toIdx]+float32(di)*float32(2.8+4.2*p)*frame.Density, py[toIdx]-float32(1.8*p)*frame.Density, 1.5*frame.Density, (1-p)*0.72*e.quietMix)
			}
		}
	}

	switch {
	case cyclePos < 1.0:
		// 0..1s: Awaken on pole 0, blink (single or double), idle look/peer
		lionX, lionY, poleContactY = px[0], py[0], py[0]
		bodyFlipLeft = false
		switch {
		case cyclePos < 0.22:
			bodyPose, headCol, headRow = 8, 0, 0
		case cyclePos < 0.36:
			bodyPose, headCol, headRow = 8, 4, 0 // blink
		case variety.doubleBlink && cyclePos < 0.50:
			bodyPose, headCol, headRow = 8, 0, 0
		case variety.doubleBlink && cyclePos < 0.62:
			bodyPose, headCol, headRow = 8, 4, 0 // second blink
		case cyclePos < 0.78 && variety.idleStyle == 1:
			bodyPose, headCol, headRow = 8, 2, 0 // curious glance
		default:
			bodyPose, headCol, headRow = 9, 0, 2 // peer forward (探桩)
		}
	case cyclePos < 3.7:
		// 1..3.7s: Three consecutive hops ascending to tallest pole 3 (only summit hop glances at viewer)
		segF := ((cyclePos - 1.0) / 2.7) * 3.0
		seg := min(2, int(segF))
		u := segF - float64(seg)
		applyHop(u, seg, seg+1, 12.5*frame.Density, 1, seg == 2)
	case cyclePos < 4.0:
		// 3.7..4.0s: Settle & compress on tallest pole 3 with short rebound
		lionX, lionY, poleContactY = px[3], py[3], py[3]
		bodyFlipLeft = false
		if cyclePos < 3.86 {
			bodyPose, headCol, headRow = 6, 0, 2
		} else {
			bodyPose, headCol, headRow = 7, 0, 0
		}
	case cyclePos < 4.68:
		// 4.0..4.68s: Smooth rise (halfRise -> sculpted rearUp -> rearToFront)
		lionX, lionY, poleContactY = px[3], py[3], py[3]
		bodyFlipLeft = false
		switch {
		case cyclePos < 4.12:
			bodyPose, headCol, headRow = 10, 2, 1 // halfRise
		case cyclePos < 4.32:
			bodyPose, headCol, headRow = 11, 2, 1 // rearUp looking right-3/4
		case cyclePos < 4.52:
			bodyPose, headCol, headRow = 11, 6, 1 // rearUp looking left-3/4
		default:
			bodyPose, headCol, headRow = 12, 3, 0 // rearToFront lowering toward viewer
		}
	case cyclePos < 4.93:
		// 4.68..4.93s: Face user & blink
		lionX, lionY, poleContactY = px[3], py[3], py[3]
		bodyPose, bodyFlipLeft, headCol, headRow = 14, false, 4, 0
	case cyclePos < 5.93:
		// 4.93..5.93s: Rhythmic two-bow greeting choreography (0.20s slow dip, 0.15s hold, 0.18s rise, 0.12s pause, 0.15s brisk bow, 0.20s rebound)
		lionX, lionY, poleContactY = px[3], py[3], py[3]
		bodyFlipLeft = false
		local := cyclePos - 4.93
		switch {
		case local < 0.10:
			bodyPose, headCol, headRow = 15, 3, 2 // first slow halfBow
		case local < 0.35:
			bodyPose, headCol, headRow = 16, 3, 2 // hold deep bow with clasped paws
		case local < 0.44:
			bodyPose, headCol, headRow = 15, 3, 0 // rising
		case local < 0.65:
			bodyPose, headCol, headRow = 14, 3, 0 // brief pause facing user
		case local < 0.80:
			bodyPose, headCol, headRow = 16, 3, 2 // second brisk deep bow!
			for di := -1; di <= 1; di += 2 {
				e.drawSprite(list, lunarSparkGold, lionX+float32(di)*10*frame.Density, lionY-14*frame.Density, 1.5*frame.Density, 0.65*e.quietMix)
			}
		default:
			bodyPose, headCol, headRow = 17, 3, 1 // perky upright rebound
			headBobY = -0.6 * frame.Density
		}
	case cyclePos < 6.23:
		// 5.93..6.23s: Tilt head & wide-open mouth roar!
		lionX, lionY, poleContactY = px[3], py[3], py[3]
		bodyPose, bodyFlipLeft, headCol, headRow = 14, false, 5, 1
	case cyclePos < 9.05:
		// 6.23..9.05s: 3-part Silk Scroll unfurls (0.48s), holds steady (2.02s), rolls up (0.32s)
		lionX, lionY, poleContactY = px[3], py[3], py[3]
		bodyPose, bodyFlipLeft = 14, false
		local := cyclePos - 6.23
		scrollCenterX = lionX
		scrollAnchorY = py[3] - e.lion.height - 10.0*frame.Density
		if local < 0.48 {
			scrollOpen = smoothstep(0.0, 0.48, local)
			headCol, headRow = 5, 1
		} else if local < 2.50 {
			scrollOpen = 1.0
			beat := int(math.Floor((local - 0.48) * 3.2))
			switch beat % 4 {
			case 0:
				headCol, headRow = 3, 0
			case 1:
				headCol, headRow = 4, 0
			case 2:
				headCol, headRow = 5, 1
			case 3:
				headCol, headRow = 4, 0
			}
			headBobY = float32(math.Sin((local-0.48)*7.5)) * 0.7 * frame.Density
		} else {
			scrollOpen = smoothstep(2.82, 2.50, local)
			headCol, headRow = 2, 0
		}
	case cyclePos < 11.0:
		// 9.05..11.0s: Three hops descending to right pole 6 (3->4, 4->5, 5->6)
		segF := ((cyclePos - 9.05) / 1.95) * 3.0
		seg := min(2, int(segF))
		u := segF - float64(seg)
		applyHop(u, 3+seg, 4+seg, 11.0*frame.Density, 1, false)
	case cyclePos < 13.0:
		// 11.0..13.0s: Unified 5-step turnaround hop on pole 6 + fur shake (抖毛)
		lionX, lionY, poleContactY = px[6], py[6], py[6]
		if cyclePos < 12.55 {
			u := (cyclePos - 11.0) / 1.55
			if u >= 0.25 && u < 0.55 {
				hopU := (u - 0.25) / 0.30
				lionY -= float32(4*hopU*(1-hopU)) * 5.0 * frame.Density
			}
			bodyPose, bodyFlipLeft, headCol, headRow = evaluateTurnaround(u, true)
		} else {
			u := (cyclePos - 12.55) / 0.45
			bodyPose, bodyFlipLeft = 8, true
			if int(math.Floor(u*10))%2 == 0 {
				headCol, headRow = 6, 0
			} else {
				headCol, headRow = 7, 0
			}
			headBobY = float32(math.Sin(u*20.0)) * 0.6 * frame.Density
		}
	case cyclePos < 15.8:
		// 13.0..15.8s: Return to center with dramatic big leap (6->5, peer, big leap 5->3 with viewer glance)
		local := cyclePos - 13.0
		if local < 0.9 {
			applyHop(local/0.9, 6, 5, 11.5*frame.Density, -1, false)
		} else if local < 1.35 {
			lionX, lionY, poleContactY = px[5], py[5], py[5]
			bodyPose, bodyFlipLeft, headCol, headRow = 9, true, 7, 1
		} else {
			applyHop((local-1.35)/1.45, 5, 3, 20.0*frame.Density, -1, true)
		}
	case cyclePos < 17.6:
		// 15.8..17.6s: Head tilt (variety.tiltSign), blink, second bow (作揖)
		lionX, lionY, poleContactY = px[3], py[3], py[3]
		bodyFlipLeft = false
		local := cyclePos - 15.8
		tiltCol := 2
		if variety.tiltSign < 0 {
			tiltCol = 6
		}
		switch {
		case local < 0.42:
			bodyPose, headCol, headRow = 14, tiltCol, 0
		case local < 0.78:
			bodyPose, headCol, headRow = 14, 4, 0
		case local < 1.00:
			bodyPose, headCol, headRow = 15, 3, 2
		case local < 1.45:
			bodyPose, headCol, headRow = 16, 3, 2
		default:
			bodyPose, headCol, headRow = 17, 3, 1
		}
	case cyclePos < 19.0:
		// 17.6..19.0s: Hop back to pole 0 (3->1->0)
		local := cyclePos - 17.6
		if local < 0.72 {
			applyHop(local/0.72, 3, 1, 14.0*frame.Density, -1, false)
		} else {
			applyHop((local-0.72)/0.68, 1, 0, 11.0*frame.Density, -1, false)
		}
	case cyclePos < 19.6:
		// 19.0..19.6s: Smooth 0.6s 5-step turnaround back to right (passing through front pose 14!)
		lionX, lionY, poleContactY = px[0], py[0], py[0]
		u := (cyclePos - 19.0) / 0.6
		if u >= 0.25 && u < 0.60 {
			hopU := (u - 0.25) / 0.35
			lionY -= float32(4*hopU*(1-hopU)) * 4.0 * frame.Density
		}
		bodyPose, bodyFlipLeft, headCol, headRow = evaluateTurnaround(u, false)
	default:
		// 19.6..20.0s: Calm rest matching t=0.0s seamlessly
		lionX, lionY, poleContactY = px[0], py[0], py[0]
		bodyPose, bodyFlipLeft, headCol, headRow = 8, false, 0, 0
	}

	// Soft contact shadow on pole cap (weakens when airborne).
	if shadowScale > 0.15 {
		e.drawSprite(list, lunarShadow, lionX, poleContactY+0.6*frame.Density, 6.4*shadowScale*frame.Density, 0.45*float64(shadowScale))
	}

	// Exact foot-anchor placement so feet lock cleanly onto the 15-logical-px pole cap!
	footA := e.lion.footAnchors[bodyPose]
	footAX := float32(footA.x)
	if bodyFlipLeft {
		footAX = float32(lunarLionBodyW) - footAX
	}
	dstX := lionX - footAX*frame.Density
	dstY := lionY - float32(footA.y)*frame.Density

	col := 0
	if bodyFlipLeft {
		col = 1
	}
	list.DrawImageRegion(e.lion.atlas,
		ui.Rect{X: float32(col * e.lion.tileW), Y: float32(bodyPose * e.lion.tileH), Width: float32(e.lion.tileW), Height: float32(e.lion.tileH)},
		ui.Rect{X: dstX, Y: dstY, Width: e.lion.width, Height: e.lion.height})

	// Decoupled multi-angle Lion Head anchored at exact neck joint.
	neckA := e.lion.neckAnchors[bodyPose]
	neckAX := float32(neckA.x)
	if bodyFlipLeft {
		neckAX = float32(lunarLionBodyW) - neckAX
	}
	headCX := dstX + neckAX*frame.Density
	headCY := dstY + float32(neckA.y)*frame.Density + headBobY
	htp := float32(e.lion.headTilePx)
	hSz := e.lion.headSize
	list.DrawImageRegion(e.lion.headAtlas,
		ui.Rect{X: float32(headCol) * htp, Y: float32(headRow) * htp, Width: htp, Height: htp},
		ui.Rect{X: headCX - hSz*0.5, Y: headCY - hSz*0.5, Width: hSz, Height: hSz})

	// 3-part fixed-roller crimson-gold silk scroll (stable Y, never bobs with head).
	if scrollOpen > 0.04 && e.lion.scrollMid != nil && e.greeting != "" {
		rollerW := float32(lunarScrollRoller) * frame.Density
		fullMidW := min(float32(lunarScrollMidW)*frame.Density, max(56*frame.Density, e.greetingW+22*frame.Density))
		curMidW := fullMidW * float32(scrollOpen)
		scrollH := float32(lunarScrollH) * frame.Density
		sy := max(2*frame.Density, scrollAnchorY)
		midLeft := scrollCenterX - curMidW*0.5

		if curMidW > 1 {
			srcW := float32(min(float64(e.lion.scrollMidPxW), max(1, float64(curMidW/(float32(lunarScrollMidW)*frame.Density))*float64(e.lion.scrollMidPxW))))
			for srcW > float32(e.lion.scrollMidPxW) {
				srcW = math.Nextafter32(srcW, 0)
			}
			list.DrawImageRegion(e.lion.scrollMid,
				ui.Rect{X: 0, Y: 0, Width: srcW, Height: float32(e.lion.scrollPxH)},
				ui.Rect{X: midLeft, Y: sy, Width: curMidW, Height: scrollH})
		}
		list.DrawImage(e.lion.scrollLeft, ui.Rect{X: midLeft - rollerW*0.8, Y: sy, Width: rollerW, Height: scrollH})
		list.DrawImage(e.lion.scrollRight, ui.Rect{X: midLeft + curMidW - rollerW*0.2, Y: sy, Width: rollerW, Height: scrollH})

		if scrollOpen > 0.45 {
			clipL := midLeft + 3*frame.Density
			clipR := midLeft + curMidW - 3*frame.Density
			if clipR > clipL {
				list.PushClipRect(ui.Rect{X: clipL, Y: sy, Width: clipR - clipL, Height: scrollH})
				tx := scrollCenterX - e.greetingW*0.5
				ty := sy + (scrollH-e.greetingH)*0.5
				textAlpha := clampByte(255 * smoothstep(0.45, 0.85, scrollOpen) * (0.62 + 0.38*e.quietMix))
				list.DrawText(e.greeting,
					ui.Rect{X: tx, Y: ty, Width: e.greetingW + 4*frame.Density, Height: e.greetingH + 2*frame.Density},
					e.greetingStyle,
					ui.Color{R: 255, G: 238, B: 172, A: textAlpha})
				list.PopClipRect()
			}
		}
	}
}
