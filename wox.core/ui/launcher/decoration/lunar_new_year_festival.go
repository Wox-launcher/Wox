package decoration

import (
	"image"
	"math"

	ui "wox/ui/runtime"
)

const (
	lunarLanternFrames     = 7
	lunarDrumVibrFrames    = 4 // 0=idle, 1=wind-up, 2=strike, 3=rebound
	lunarFirecrackerCount  = 10
	lunarFirecrackerFrames = 3 // sway angles (-6°, 0°, +6°)
)

type lunarLanternSprites struct {
	scale, density float32
	eaveAtlas      *ui.Image // 7 sway frames (16x22 logical px)
	strAtlas       *ui.Image // 7 sway frames (10x14 logical px)
	eaveTileW      int
	eaveTileH      int
	strTileW       int
	strTileH       int
	eaveW, eaveH   float32
	strW, strH     float32
}

type lunarDrumSprites struct {
	scale, density float32
	atlas          *ui.Image // 2 cols (0=left-facing, 1=right-facing) x 3 rows (vibration frames)
	tileW, tileH   int
	width, height  float32 // 24 x 22 logical px
}

type lunarFirecrackerSprites struct {
	scale, density float32
	atlas          *ui.Image // 3 sway frames of hanging firecracker string (10 firecrackers + Chinese knot)
	tileW, tileH   int
	width, height  float32 // 10 x 24 logical px
}

func buildLunarLanternSprites(scale, density float32) lunarLanternSprites {
	if scale <= 0 || density <= 0 {
		return lunarLanternSprites{}
	}
	renderSet := func(lw, lh, rx, ry float64) (*ui.Image, int, int, float32, float32) {
		tw := float32(lw) * density
		th := float32(lh) * density
		pw := max(1, int(math.Ceil(float64(tw*scale))))
		ph := max(1, int(math.Ceil(float64(th*scale))))
		sd := float64(scale) * float64(density)

		atlas := image.NewNRGBA(image.Rect(0, 0, lunarLanternFrames*pw, ph))
		for fi := 0; fi < lunarLanternFrames; fi++ {
			ang := (float64(fi)/float64(lunarLanternFrames-1)*2.0 - 1.0) * (12.0 * math.Pi / 180.0)
			cosA, sinA := math.Cos(ang), math.Sin(ang)
			xOff := fi * pw
			pivotX, pivotY := lw*0.5, 1.0

			for py := 0; py < ph; py++ {
				ly := (float64(py) + 0.5) / sd
				for px := 0; px < pw; px++ {
					lx := (float64(px) + 0.5) / sd
					dx := lx - pivotX
					dy := ly - pivotY
					ux := dx*cosA + dy*sinA
					uy := -dx*sinA + dy*cosA

					if uy >= -0.4 && uy <= 2.4 && math.Abs(ux) <= 0.45 {
						setBlendPixel(atlas, xOff+px, py, 243, 198, 106, 0.90)
					}
					cy := 2.4 + ry + 0.4
					bx := ux / rx
					by := (uy - cy) / ry
					bd := math.Hypot(bx, by)
					if bd < 1.95 {
						halo := math.Exp(-2.0*bd*bd) * 0.36
						setBlendPixel(atlas, xOff+px, py, 255, 96, 48, halo)
					}
					if bd < 1.0 {
						cov := smoothstep(1.0, 0.82, bd)
						core := math.Exp(-5.5 * bd * bd)
						r := 217 + (255-217)*core
						g := 46 + (222-46)*core
						b := 44 + (148-44)*core
						if math.Abs(math.Sin(ux*1.45)) > 0.93 {
							r *= 0.68
							g *= 0.60
						}
						setBlendPixel(atlas, xOff+px, py, r, g, b, 0.97*cov)
					}
					topCapY := cy - ry
					botCapY := cy + ry
					if (math.Abs(uy-topCapY) <= 0.65 || math.Abs(uy-botCapY) <= 0.65) && math.Abs(ux) <= rx*0.55 {
						setBlendPixel(atlas, xOff+px, py, 243, 198, 106, 0.98)
					}
					if uy >= botCapY+0.6 && uy <= lh-0.8 && math.Abs(ux) <= rx*0.28 {
						strand := math.Abs(math.Sin(ux * 3.8))
						if strand > 0.25 {
							fade := smoothstep(lh-0.5, botCapY+1.5, uy)
							setBlendPixel(atlas, xOff+px, py, 217, 54, 50, 0.90*fade*strand)
						}
					}
				}
			}
		}
		img, _ := ui.NewImage(atlas)
		return img, pw, ph, tw, th
	}

	eaveImg, epw, eph, etw, eth := renderSet(16.0, 22.0, 4.3, 4.5)
	strImg, spw, sph, stw, sth := renderSet(13.0, 18.0, 3.5, 3.7)
	return lunarLanternSprites{
		scale:     scale,
		density:   density,
		eaveAtlas: eaveImg,
		strAtlas:  strImg,
		eaveTileW: epw,
		eaveTileH: eph,
		strTileW:  spw,
		strTileH:  sph,
		eaveW:     etw,
		eaveH:     eth,
		strW:      stw,
		strH:      sth,
	}
}

func (e *lunarNewYearEffect) drawLanternStringsAndEaves(list *ui.DisplayList, frame Frame, t float64) {
	if e.lanterns.eaveAtlas == nil || e.lanterns.strAtlas == nil || e.scenery.height <= 0 {
		return
	}
	topY := frame.Size.Height - e.scenery.height

	// Eave palace lanterns
	for i := 0; i < e.scenery.lanternCount; i++ {
		pt := e.scenery.eaveLanterns[i]
		sway := 0.5 + 0.5*math.Sin(t*2.05+float64(i)*1.27)
		fi := min(lunarLanternFrames-1, max(0, int(math.Round(sway*float64(lunarLanternFrames-1)))))
		srcX := float32(fi * e.lanterns.eaveTileW)
		list.DrawImageRegion(e.lanterns.eaveAtlas,
			ui.Rect{X: srcX, Y: 0, Width: float32(e.lanterns.eaveTileW), Height: float32(e.lanterns.eaveTileH)},
			ui.Rect{X: pt.X - e.lanterns.eaveW*0.5, Y: topY + pt.Y - 1.2*frame.Density, Width: e.lanterns.eaveW, Height: e.lanterns.eaveH})
	}

	// Asymmetric hanging lantern strings between buildings (5 on left, 4 on right) with end clearance.
	drawString := func(p0, p1 ui.Point, count int, sag float32, phaseOff float64) {
		if p0.X == 0 && p1.X == 0 || count <= 0 {
			return
		}
		ropeSpan := math.Abs(float64(p1.X - p0.X))
		margin := 7.5 * float64(frame.Density)
		padFrac := min(0.24, margin/max(1.0, ropeSpan))
		for i := 0; i < count; i++ {
			tFrac := 0.5
			if count > 1 {
				tFrac = float64(i) / float64(count-1)
			}
			u := padFrac + (1.0-2.0*padFrac)*tFrac
			lx := p0.X + float32(u)*(p1.X-p0.X)
			ly := p0.Y + float32(u)*(p1.Y-p0.Y) + float32(4.0*u*(1.0-u))*sag*frame.Density
			sway := 0.5 + 0.5*math.Sin(t*2.35+float64(i)*0.85+phaseOff)
			fi := min(lunarLanternFrames-1, max(0, int(math.Round(sway*float64(lunarLanternFrames-1)))))
			srcX := float32(fi * e.lanterns.strTileW)
			list.DrawImageRegion(e.lanterns.strAtlas,
				ui.Rect{X: srcX, Y: 0, Width: float32(e.lanterns.strTileW), Height: float32(e.lanterns.strTileH)},
				ui.Rect{X: lx - e.lanterns.strW*0.5, Y: topY + ly - 1.0*frame.Density, Width: e.lanterns.strW, Height: e.lanterns.strH})
		}
	}
	drawString(e.scenery.leftStrStart, e.scenery.leftStrEnd, 5, 7.0, 0.0)
	drawString(e.scenery.rightStrStart, e.scenery.rightStrEnd, 4, 6.0, 1.7)
}

// buildLunarDrumSprites pre-renders a 2x4 Chinese Lion-Dance Drum + Drummer atlas (42x28 logical px):
// each drum has a vermilion barrel, upper/lower gold rim bands, two rows of gold studs, perspective
// drumhead with warm strike flash, crossed X-frame wood stand, red sashes, and a ~18% enlarged festive
// drummer wearing a Tang jacket, red headband with tie tails, and thicker drumsticks (idle/wind-up/strike/rebound).
func buildLunarDrumSprites(scale, density float32) lunarDrumSprites {
	if scale <= 0 || density <= 0 {
		return lunarDrumSprites{}
	}
	const lw, lh = 42.0, 28.0
	const drumX = 27.5
	const groundY = 27.0
	tw := float32(lw) * density
	th := float32(lh) * density
	pw := max(1, int(math.Ceil(float64(tw*scale))))
	ph := max(1, int(math.Ceil(float64(th*scale))))
	sd := float64(scale) * float64(density)

	atlas := image.NewNRGBA(image.Rect(0, 0, 2*pw, lunarDrumVibrFrames*ph))
	for fi := 0; fi < lunarDrumVibrFrames; fi++ {
		rightTile := image.NewNRGBA(image.Rect(0, 0, pw, ph))
		vc := newVecCanvas(rightTile, sd)

		var dy, headSquash, leanX float64
		var stickATip, stickBTip vec2
		switch fi {
		case 0: // Idle / poised above drumhead
			stickATip = vec2{drumX - 5.2, 5.4}
			stickBTip = vec2{drumX - 3.0, 4.4}
		case 1: // Wind-up: raise drumsticks high before strike
			dy, headSquash, leanX = -0.5, -0.25, -0.9
			stickATip = vec2{drumX - 8.2, 1.4}
			stickBTip = vec2{drumX - 5.4, 2.2}
		case 2: // Strike impact!
			dy, headSquash, leanX = 1.25, 0.55, 1.15
			stickATip = vec2{drumX - 1.2, 9.2}
			stickBTip = vec2{drumX + 1.6, 9.6}
		case 3: // Rebound bounce after strike
			dy, headSquash, leanX = -0.85, -0.38, -0.5
			stickATip = vec2{drumX - 6.8, 3.0}
			stickBTip = vec2{drumX - 4.2, 3.8}
		}

		// 1. Crossed dark wood X-frame stand
		vc.strokeVariableCurve([]vec2{{drumX - 7.0, groundY}, {drumX + 5.5, 16.2}}, func(_ float64) float64 { return 1.25 }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{68, 42, 34, 0.98}
		})
		vc.strokeVariableCurve([]vec2{{drumX + 7.0, groundY}, {drumX - 5.5, 16.2}}, func(_ float64) float64 { return 1.25 }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{58, 36, 28, 0.98}
		})

		// 2. Swaying crimson silk sashes on both sides of drum
		sashL := sampleQuadBezier(vec2{drumX - 7.5, 16.0 + dy}, vec2{drumX - 9.8, 20.0 + dy}, vec2{drumX - 8.6, 25.0 + dy}, 8)
		vc.strokeVariableCurve(sashL, func(t float64) float64 { return 1.35 * (1 - 0.35*t) }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{217, 54, 50, 0.95}
		})
		sashR := sampleQuadBezier(vec2{drumX + 7.5, 16.0 + dy}, vec2{drumX + 9.8, 20.0 + dy}, vec2{drumX + 8.6, 25.0 + dy}, 8)
		vc.strokeVariableCurve(sashR, func(t float64) float64 { return 1.35 * (1 - 0.35*t) }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{217, 54, 50, 0.95}
		})

		// 3. Vermilion barrel drum body, upper & lower gold rims, two rows of gold studs, cream drumhead
		vc.fillRotatedEllipseShader(drumX, 14.6+dy, 8.2, 6.6-headSquash*0.4, 0, func(_, ny float64) rgbaCol {
			shade := 0.85 + 0.15*(1-ny*ny)
			return rgbaCol{206 * shade, 42 * shade, 40 * shade, 0.99}
		})
		vc.fillRotatedEllipse(drumX, 10.4+dy, 7.4, 2.4+headSquash*0.3, 0, rgbaCol{243, 198, 106, 0.98})
		vc.fillRotatedEllipse(drumX, 18.8+dy, 6.6, 1.8, 0, rgbaCol{243, 198, 106, 0.94})
		vc.fillRotatedEllipseShader(drumX, 9.9+dy, 6.6, 2.0+headSquash*0.3, 0, func(nx, ny float64) rgbaCol {
			grad := 0.92 + 0.08*(1-nx*nx-ny*ny)
			if fi == 2 || fi == 3 {
				return rgbaCol{255, 248 * grad, 196 * grad, 0.99}
			}
			return rgbaCol{255 * grad, 244 * grad, 222 * grad, 0.99}
		})
		for _, sx := range [5]float64{drumX - 6.4, drumX - 3.5, drumX, drumX + 3.5, drumX + 6.4} {
			vc.fillRotatedEllipse(sx, 12.8+dy, 0.65, 0.65, 0, rgbaCol{243, 198, 106, 0.98})
			vc.fillRotatedEllipse(sx, 16.8+dy, 0.60, 0.60, 0, rgbaCol{243, 198, 106, 0.95})
		}

		// 4. Enlarged Festive Drummer standing at outer left (x ~ 10.5) facing right toward drum.
		dx := 10.5 + leanX
		// Brighter indigo-blue trousers with front highlight, cream shin bindings, golden cuff trim & grounded shoes
		vc.fillPolygon([]vec2{{dx - 2.9, 18.8}, {dx - 0.2, 18.8}, {dx - 0.5, groundY - 3.6}, {dx - 3.1, groundY - 3.6}}, rgbaCol{78, 108, 162, 0.99})
		vc.fillPolygon([]vec2{{dx + 0.2, 18.8}, {dx + 2.9, 18.8}, {dx + 3.1, groundY - 3.6}, {dx + 0.5, groundY - 3.6}}, rgbaCol{78, 108, 162, 0.99})
		vc.fillPolygon([]vec2{{dx - 1.4, 19.0}, {dx - 0.5, 19.0}, {dx - 0.6, groundY - 3.6}, {dx - 1.5, groundY - 3.6}}, rgbaCol{102, 134, 190, 0.92})
		vc.fillPolygon([]vec2{{dx + 1.4, 19.0}, {dx + 2.3, 19.0}, {dx + 2.4, groundY - 3.6}, {dx + 1.5, groundY - 3.6}}, rgbaCol{102, 134, 190, 0.92})
		// Golden cuff trim + cream-white shin bindings above shoes
		vc.fillPolygon([]vec2{{dx - 3.1, groundY - 3.8}, {dx - 0.4, groundY - 3.8}, {dx - 0.4, groundY - 3.2}, {dx - 3.1, groundY - 3.2}}, rgbaCol{243, 198, 106, 0.98})
		vc.fillPolygon([]vec2{{dx + 0.4, groundY - 3.8}, {dx + 3.1, groundY - 3.8}, {dx + 3.1, groundY - 3.2}, {dx + 0.4, groundY - 3.2}}, rgbaCol{243, 198, 106, 0.98})
		vc.fillPolygon([]vec2{{dx - 3.0, groundY - 3.2}, {dx - 0.5, groundY - 3.2}, {dx - 0.6, groundY - 1.5}, {dx - 3.0, groundY - 1.5}}, rgbaCol{240, 226, 196, 0.99})
		vc.fillPolygon([]vec2{{dx + 0.5, groundY - 3.2}, {dx + 3.0, groundY - 3.2}, {dx + 3.0, groundY - 1.5}, {dx + 0.6, groundY - 1.5}}, rgbaCol{240, 226, 196, 0.99})
		// Dark cloth shoes with warm-slate sole grounded at groundY
		vc.fillPolygon([]vec2{{dx - 3.3, groundY - 1.6}, {dx + 0.2, groundY - 1.6}, {dx + 0.4, groundY - 0.5}, {dx - 3.3, groundY - 0.5}}, rgbaCol{24, 26, 36, 0.99})
		vc.fillPolygon([]vec2{{dx + 0.2, groundY - 1.6}, {dx + 3.8, groundY - 1.6}, {dx + 4.0, groundY - 0.5}, {dx + 0.2, groundY - 0.5}}, rgbaCol{24, 26, 36, 0.99})
		vc.fillPolygon([]vec2{{dx - 3.3, groundY - 0.5}, {dx + 0.4, groundY - 0.5}, {dx + 0.4, groundY}, {dx - 3.3, groundY}}, rgbaCol{62, 66, 82, 0.99})
		vc.fillPolygon([]vec2{{dx + 0.2, groundY - 0.5}, {dx + 4.0, groundY - 0.5}, {dx + 4.0, groundY}, {dx + 0.2, groundY}}, rgbaCol{62, 66, 82, 0.99})

		// Vermilion Tang jacket with golden collar & front frogs
		vc.fillPolygon([]vec2{{dx - 3.8, 11.0}, {dx + 3.6, 11.0}, {dx + 4.0, 19.2}, {dx - 4.0, 19.2}}, rgbaCol{217, 54, 50, 0.99})
		vc.fillPolygon([]vec2{{dx - 2.1, 10.8}, {dx + 2.6, 10.8}, {dx + 1.9, 12.6}, {dx - 1.7, 12.6}}, rgbaCol{243, 198, 106, 0.96})
		vc.fillRotatedEllipse(dx+1.9, 14.8, 0.8, 0.45, 0, rgbaCol{243, 198, 106, 0.95})
		vc.fillRotatedEllipse(dx+1.9, 17.0, 0.8, 0.45, 0, rgbaCol{243, 198, 106, 0.95})

		// Peachy face, cheerful eye, dark hair & bright crimson headband with fluttering tie tails
		vc.fillRotatedEllipse(dx+0.2, 7.6, 3.2, 3.2, 0, rgbaCol{246, 213, 176, 0.99})
		vc.fillRotatedEllipse(dx+1.8, 7.4, 0.58, 0.62, 0, rgbaCol{28, 26, 36, 0.98})
		// Dark hair crown + crimson headband
		vc.fillRotatedEllipse(dx-0.1, 5.2, 3.1, 1.5, 0, rgbaCol{28, 28, 38, 0.99})
		vc.fillPolygon([]vec2{{dx - 3.2, 6.2}, {dx + 3.4, 6.2}, {dx + 3.2, 4.9}, {dx - 3.0, 4.9}}, rgbaCol{217, 42, 42, 0.99})
		vc.fillRotatedEllipse(dx-3.2, 5.6, 0.85, 0.75, 0, rgbaCol{243, 198, 106, 0.98})
		tailA := sampleQuadBezier(vec2{dx - 3.3, 5.6}, vec2{dx - 5.4, 6.4}, vec2{dx - 6.6, 8.6 - leanX*0.5}, 6)
		vc.strokeVariableCurve(tailA, func(u float64) float64 { return 0.78 * (1 - 0.3*u) }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{217, 42, 42, 0.96}
		})
		tailB := sampleQuadBezier(vec2{dx - 3.2, 5.9}, vec2{dx - 4.9, 7.2}, vec2{dx - 5.6, 9.8 - leanX*0.4}, 6)
		vc.strokeVariableCurve(tailB, func(u float64) float64 { return 0.68 * (1 - 0.3*u) }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{192, 34, 38, 0.94}
		})

		// Two lively arms swinging thicker pale-wood drumsticks with crimson-gold tips
		handA := vec2{dx + 4.4, 12.8 - leanX*0.8}
		handB := vec2{dx + 5.1, 14.2 - leanX*0.6}
		vc.strokeVariableCurve([]vec2{{dx + 2.0, 12.2}, handA}, func(_ float64) float64 { return 1.25 }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{206, 44, 42, 0.99}
		})
		vc.strokeVariableCurve([]vec2{{dx + 2.2, 13.6}, handB}, func(_ float64) float64 { return 1.25 }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{192, 38, 38, 0.99}
		})
		vc.strokeVariableCurve([]vec2{handA, stickATip}, func(_ float64) float64 { return 0.68 }, func(u, _, _ float64) rgbaCol {
			if u > 0.72 {
				return rgbaCol{243, 198, 106, 0.99}
			}
			return rgbaCol{244, 224, 186, 0.98}
		})
		vc.strokeVariableCurve([]vec2{handB, stickBTip}, func(_ float64) float64 { return 0.68 }, func(u, _, _ float64) rgbaCol {
			if u > 0.72 {
				return rgbaCol{217, 54, 50, 0.99}
			}
			return rgbaCol{244, 224, 186, 0.98}
		})

		yOff := fi * ph
		for py := 0; py < ph; py++ {
			srcRow := rightTile.Pix[py*rightTile.Stride:]
			dstY := yOff + py
			rRow := atlas.Pix[dstY*atlas.Stride:]
			lRow := atlas.Pix[dstY*atlas.Stride+pw*4:]
			copy(rRow[:pw*4], srcRow[:pw*4])
			for px := 0; px < pw; px++ {
				so := px * 4
				do := (pw - 1 - px) * 4
				lRow[do], lRow[do+1], lRow[do+2], lRow[do+3] = srcRow[so], srcRow[so+1], srcRow[so+2], srcRow[so+3]
			}
		}
	}

	img, _ := ui.NewImage(atlas)
	return lunarDrumSprites{
		scale:   scale,
		density: density,
		atlas:   img,
		tileW:   pw,
		tileH:   ph,
		width:   tw,
		height:  th,
	}
}

func (e *lunarNewYearEffect) drawFestivalDrums(list *ui.DisplayList, frame Frame, t float64) {
	if e.drums.atlas == nil || e.scenery.height <= 0 {
		return
	}
	cyclePos := math.Mod(t, lunarCyclePeriod)
	if cyclePos < 0 {
		cyclePos += lunarCyclePeriod
	}
	leftVib, rightVib := drumVibrationAt(cyclePos)
	topY := frame.Size.Height - e.scenery.height

	drawOne := func(pos ui.Point, col int, vib int, xOffset float32) {
		if pos.X == 0 {
			return
		}
		list.DrawImageRegion(e.drums.atlas,
			ui.Rect{X: float32(col * e.drums.tileW), Y: float32(vib * e.drums.tileH), Width: float32(e.drums.tileW), Height: float32(e.drums.tileH)},
			ui.Rect{X: pos.X - e.drums.width*0.5 + xOffset, Y: topY + pos.Y - e.drums.height + 1.0*frame.Density, Width: e.drums.width, Height: e.drums.height})
	}
	// Offset so each drum stays centered on its plaza anchor while the enlarged drummer stands on the outer flank.
	drawOne(e.scenery.leftDrumPos, 0, leftVib, -6.2*frame.Density)
	drawOne(e.scenery.rightDrumPos, 1, rightVib, 6.2*frame.Density)
}

// buildLunarFirecrackerSprites pre-renders 3 sway frames of a staggered hanging firecracker string
// (10 crimson/gold firecrackers + top red Chinese knot).
func buildLunarFirecrackerSprites(scale, density float32) lunarFirecrackerSprites {
	if scale <= 0 || density <= 0 {
		return lunarFirecrackerSprites{}
	}
	const lw, lh = 10.0, 24.0
	tw := float32(lw) * density
	th := float32(lh) * density
	pw := max(1, int(math.Ceil(float64(tw*scale))))
	ph := max(1, int(math.Ceil(float64(th*scale))))
	sd := float64(scale) * float64(density)

	atlas := image.NewNRGBA(image.Rect(0, 0, lunarFirecrackerFrames*pw, ph))
	for fi := 0; fi < lunarFirecrackerFrames; fi++ {
		ang := (float64(fi) - 1.0) * (6.0 * math.Pi / 180.0)
		cosA, sinA := math.Cos(ang), math.Sin(ang)
		xOff := fi * pw
		vc := newVecTileCanvas(atlas, xOff, 0, pw, ph, sd)
		rot := func(lx, ly float64) vec2 {
			dx, dy := lx-lw*0.5, ly-1.5
			return vec2{lw*0.5 + dx*cosA - dy*sinA, 1.5 + dx*sinA + dy*cosA}
		}

		// Red Chinese knot at top
		knot := rot(lw*0.5, 2.2)
		vc.fillRotatedEllipse(knot.x, knot.y, 1.6, 1.4, ang, rgbaCol{217, 54, 50, 0.98})
		vc.fillRotatedEllipse(knot.x, knot.y, 0.7, 0.7, ang, rgbaCol{243, 198, 106, 0.95})

		// Central red cord
		vc.strokeVariableCurve([]vec2{rot(lw*0.5, 2.2), rot(lw*0.5, lh-2.0)}, func(_ float64) float64 { return 0.45 }, func(_, _, _ float64) rgbaCol {
			return rgbaCol{243, 198, 106, 0.90}
		})

		// 10 staggered red firecrackers with golden caps
		for ci := 0; ci < lunarFirecrackerCount; ci++ {
			fy := 4.8 + float64(ci)*1.75
			side := -1.0
			if ci%2 == 1 {
				side = 1.0
			}
			c0 := rot(lw*0.5+side*0.6, fy)
			c1 := rot(lw*0.5+side*2.6, fy+0.7)
			vc.strokeVariableCurve([]vec2{c0, c1}, func(u float64) float64 { return 0.72 }, func(u, _, _ float64) rgbaCol {
				if u > 0.78 || u < 0.20 {
					return rgbaCol{243, 198, 106, 0.98}
				}
				return rgbaCol{217, 54, 50, 0.98}
			})
		}
	}

	img, _ := ui.NewImage(atlas)
	return lunarFirecrackerSprites{
		scale:   scale,
		density: density,
		atlas:   img,
		tileW:   pw,
		tileH:   ph,
		width:   tw,
		height:  th,
	}
}

func (e *lunarNewYearEffect) drawFirecrackerStrings(list *ui.DisplayList, detail *lunarEdgeDetail, frame Frame, t float64) {
	if e.firecrackers.atlas == nil || e.scenery.height <= 0 {
		return
	}
	cyclePos := math.Mod(t, lunarCyclePeriod)
	if cyclePos < 0 {
		cyclePos += lunarCyclePeriod
	}
	topY := frame.Size.Height - e.scenery.height

	drawString := func(anchor ui.Point, burnStart float64, phaseOff float64) {
		if anchor.X == 0 {
			return
		}
		// Burn from bottom to top over 2.0s during scroll climax, then restore smoothly before next cycle.
		const burnDur = 2.0
		visFrac := 1.0
		burnAge := cyclePos - burnStart
		if burnAge >= 0 && burnAge < burnDur {
			visFrac = max(0.14, 1.0-0.86*(burnAge/burnDur))
			// Brief warm spark, flash, and falling red confetti at the burning fuse tip
			tipY := topY + anchor.Y + float32(visFrac)*e.firecrackers.height
			e.drawSprite(list, lunarSparkWarmWhite, anchor.X, tipY, 4.2*frame.Density, 0.78*e.quietMix)
			e.drawSprite(list, lunarSparkGold, anchor.X+float32(math.Sin(t*28)*3.0)*frame.Density, tipY+2*frame.Density, 2.2*frame.Density, 0.72*e.quietMix)
			// 6 distinct falling red paper confetti scraps fluttering downward toward the plaza
			for ci := 0; ci < 6; ci++ {
				cp := math.Mod(burnAge*1.4+float64(ci)*0.16, 1.0)
				cx := anchor.X + float32(math.Sin(cp*7.0+float64(ci)*1.7)*6.0)*frame.Density
				cy := tipY + float32(cp*cp*18.0)*frame.Density
				e.drawSprite(list, lunarConfetti, cx, cy, 2.2*frame.Density, (1-cp)*0.88*e.quietMix)
			}
			e.recordReflection(list, detail, frame, anchor.X, 26*frame.Density, 0.25, lunarSparkCrimson, 0.28*e.quietMix, false)
		} else if burnAge >= burnDur && cyclePos < 17.5 {
			visFrac = 0.14
		} else if cyclePos >= 17.5 && cyclePos < 19.1 {
			// Smoothly glide the fresh firecracker string back down from the eaves before the next cycle.
			visFrac = 0.14 + 0.86*smoothstep(17.5, 19.1, cyclePos)
		}

		sway := 1.0 + math.Sin(t*2.6+phaseOff)
		fi := min(lunarFirecrackerFrames-1, max(0, int(math.Round(sway))))
		visH := e.firecrackers.height * float32(visFrac)
		srcH := float32(min(float64(e.firecrackers.tileH), max(1, visFrac*float64(e.firecrackers.tileH))))
		for srcH > float32(e.firecrackers.tileH) {
			srcH = math.Nextafter32(srcH, 0)
		}
		list.DrawImageRegion(e.firecrackers.atlas,
			ui.Rect{X: float32(fi * e.firecrackers.tileW), Y: 0, Width: float32(e.firecrackers.tileW), Height: srcH},
			ui.Rect{X: anchor.X - e.firecrackers.width*0.5, Y: topY + anchor.Y, Width: e.firecrackers.width, Height: visH})
	}

	// Left string burns at 6.25s, right string staggered by +0.4s at 6.65s.
	drawString(e.scenery.leftCracker, 6.25, 0.0)
	drawString(e.scenery.rightCracker, 6.65, 1.3)
}
