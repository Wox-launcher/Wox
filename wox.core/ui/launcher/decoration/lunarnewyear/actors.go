package lunarnewyear

import (
	"image"
	"math"

	"wox/ui/launcher/decoration/internal/art"
	ui "wox/ui/runtime"
)

const (
	lunarLionBodyFrames = 18 // 0=crouch, 1=launch, 2=tuckTrans, 3=apex, 4=reachTrans, 5=descend, 6=landing, 7=rebound, 8=stand, 9=peer, 10=halfRise, 11=rearUp, 12=rearToFront, 13=turn45, 14=frontStand, 15=frontHalfBow, 16=frontDeepBow, 17=frontRebound
	lunarLionBodyW      = 44.0
	lunarLionBodyH      = 42.0
	lunarLionHeadCols   = 9 // 0=R-side, 1=R-open, 2=R-3/4, 3=Front-R, 4=Front-L-blink, 5=Front-open, 6=L-3/4, 7=L-side, 8=L-open
	lunarLionHeadRows   = 3 // 0=level, 1=up, 2=down
	lunarLionHeadSize   = 26.0
	lunarScrollMidW     = 140.0
	lunarScrollRoller   = 9.0
	lunarScrollH        = 22.0
)

type lunarLionSprites struct {
	scale, density float32
	atlas          *ui.Image // Body atlas: 2 columns (0=right, 1=left) x 18 rows
	headAtlas      *ui.Image // Head atlas: 9 columns (yaw/expr) x 3 rows (pitch)
	scrollLeft     *ui.Image
	scrollMid      *ui.Image
	scrollRight    *ui.Image
	scrollMidPxW   int
	scrollPxH      int
	tileW, tileH   int
	headTilePx     int
	width, height  float32
	headSize       float32
	neckAnchors    [lunarLionBodyFrames]vec2
	footAnchors    [lunarLionBodyFrames]vec2
}

// buildLunarLionSprites pre-renders a 2x18 Southern Lion body atlas (44x42 logical px) with
// anatomical leg/torso deformation, transition poses, sculpted S-curved rear-up, clasped-paw bows,
// and exact footAnchors per pose, plus a 9x3 multi-angle head atlas (26x26) and 3-part silk scroll.
func buildLunarLionSprites(scale, density float32) lunarLionSprites {
	if scale <= 0 || density <= 0 {
		return lunarLionSprites{}
	}
	tw := float32(lunarLionBodyW) * density
	th := float32(lunarLionBodyH) * density
	pw := max(1, int(math.Ceil(float64(tw*scale))))
	ph := max(1, int(math.Ceil(float64(th*scale))))
	sd := float64(scale) * float64(density)

	// 1. Body Atlas (2 cols x 18 rows)
	bodyAtlas := image.NewNRGBA(image.Rect(0, 0, 2*pw, lunarLionBodyFrames*ph))
	var neckAnchors [lunarLionBodyFrames]vec2
	var footAnchors [lunarLionBodyFrames]vec2

	const groundY = 38.5

	drawLegQuad := func(vc *vecCanvas, hipX, hipY, kneeX, kneeY, footX, footY float64) {
		leg := []vec2{
			{hipX - 2.4, hipY},
			{hipX + 2.4, hipY},
			{kneeX + 2.5, kneeY},
			{footX + 2.2, footY - 2.0},
			{footX - 2.2, footY - 2.0},
			{kneeX - 2.5, kneeY},
		}
		vc.fillPolygonShader(leg, func(x, _ float64, _ float64) rgbaCol {
			shade := 0.86 + 0.14*math.Sin((x-10)*0.9)
			return rgbaCol{180 * shade, 32 * shade, 38 * shade, 0.99}
		})
		// Golden shoe tip flush at footY
		vc.fillPolygon([]vec2{
			{footX - 2.5, footY - 2.4},
			{footX + 3.0, footY - 2.4},
			{footX + 3.4, footY},
			{footX - 2.4, footY},
		}, rgbaCol{243, 198, 106, 0.98})
	}

	for fi := 0; fi < lunarLionBodyFrames; fi++ {
		rightTile := image.NewNRGBA(image.Rect(0, 0, pw, ph))
		vc := newVecCanvas(rightTile, sd)

		switch fi {
		case 14: // Front-facing stand
			hx, hy := 22.0, 21.0
			neckAnchors[fi] = vec2{x: hx, y: hy}
			footAnchors[fi] = vec2{x: 22.0, y: groundY}
			drawLegQuad(vc, 17.5, 28.0, 17.2, 33.0, 17.6, groundY)
			drawLegQuad(vc, 26.5, 28.0, 26.8, 33.0, 26.4, groundY)
			cape := []vec2{{13.0, 21.0}, {31.0, 21.0}, {32.5, 30.2}, {22.0, 31.6}, {11.5, 30.2}}
			vc.fillPolygonShader(cape, func(x, y, _ float64) rgbaCol {
				if math.Sin(x*0.7+y*0.5) > 0.52 {
					return rgbaCol{243, 198, 106, 0.96}
				}
				return rgbaCol{217, 54, 50, 0.98}
			})
			vc.fillRotatedEllipse(22.0, 22.0, 7.2, 4.6, 0, rgbaCol{255, 244, 222, 0.96})

		case 15: // Front-facing half bow (torso dipping, front paws rising toward clasp)
			hx, hy := 22.0, 23.8
			neckAnchors[fi] = vec2{x: hx, y: hy}
			footAnchors[fi] = vec2{x: 22.0, y: groundY}
			drawLegQuad(vc, 17.3, 29.0, 16.6, 33.6, 17.6, groundY)
			drawLegQuad(vc, 26.7, 29.0, 27.4, 33.6, 26.4, groundY)
			cape := []vec2{{12.5, 21.5}, {22.0, 20.4}, {31.5, 21.5}, {32.8, 30.8}, {22.0, 32.4}, {11.2, 30.8}}
			vc.fillPolygonShader(cape, func(x, y, _ float64) rgbaCol {
				if math.Sin(x*0.7+y*0.5) > 0.52 {
					return rgbaCol{243, 198, 106, 0.96}
				}
				return rgbaCol{217, 54, 50, 0.98}
			})
			// Paws coming together in front
			vc.fillRotatedEllipse(18.5, 27.2, 2.0, 1.5, 0.3, rgbaCol{243, 198, 106, 0.98})
			vc.fillRotatedEllipse(25.5, 27.2, 2.0, 1.5, -0.3, rgbaCol{243, 198, 106, 0.98})
			vc.fillRotatedEllipse(22.0, 24.4, 7.3, 4.5, 0, rgbaCol{255, 244, 222, 0.97})

		case 16: // Front-facing earnest deep bow (clasped paws at chest, upper torso dipped 5.6 px)
			hx, hy := 22.0, 26.6
			neckAnchors[fi] = vec2{x: hx, y: hy}
			footAnchors[fi] = vec2{x: 22.0, y: groundY}
			drawLegQuad(vc, 17.2, 30.0, 16.0, 34.2, 17.6, groundY)
			drawLegQuad(vc, 26.8, 30.0, 28.0, 34.2, 26.4, groundY)
			cape := []vec2{{12.0, 22.0}, {22.0, 19.8}, {32.0, 22.0}, {33.0, 31.5}, {22.0, 33.2}, {11.0, 31.5}}
			vc.fillPolygonShader(cape, func(x, y, _ float64) rgbaCol {
				if math.Sin(x*0.7+y*0.5) > 0.52 {
					return rgbaCol{243, 198, 106, 0.96}
				}
				return rgbaCol{217, 54, 50, 0.98}
			})
			vc.fillRotatedEllipse(22.0, 27.2, 7.4, 4.4, 0, rgbaCol{255, 244, 222, 0.97})
			// Clasped greeting paws (作揖) centered in front of chest
			vc.fillRotatedEllipse(20.6, 30.2, 2.2, 1.6, 0.25, rgbaCol{243, 198, 106, 0.99})
			vc.fillRotatedEllipse(23.4, 30.2, 2.2, 1.6, -0.25, rgbaCol{243, 198, 106, 0.99})
			vc.fillRotatedEllipse(22.0, 30.1, 1.4, 1.2, 0, rgbaCol{255, 244, 222, 0.98})

		case 17: // Front-facing rebound (perky upright lift after bow)
			hx, hy := 22.0, 19.6
			neckAnchors[fi] = vec2{x: hx, y: hy}
			footAnchors[fi] = vec2{x: 22.0, y: groundY}
			drawLegQuad(vc, 17.6, 27.5, 17.4, 32.8, 17.6, groundY)
			drawLegQuad(vc, 26.4, 27.5, 26.6, 32.8, 26.4, groundY)
			cape := []vec2{{13.2, 20.0}, {30.8, 20.0}, {32.2, 29.8}, {22.0, 31.2}, {11.8, 29.8}}
			vc.fillPolygonShader(cape, func(x, y, _ float64) rgbaCol {
				if math.Sin(x*0.7+y*0.5) > 0.52 {
					return rgbaCol{243, 198, 106, 0.96}
				}
				return rgbaCol{217, 54, 50, 0.98}
			})
			vc.fillRotatedEllipse(22.0, 20.6, 7.2, 4.6, 0, rgbaCol{255, 244, 222, 0.97})

		case 11: // Sculpted wide backward-leaning S-curved rear-up (~10% lower, wide upper torso, two wavy gold bands, clear front paws)
			hx, hy := 23.4, 13.0
			neckAnchors[fi] = vec2{x: hx, y: hy}
			footAnchors[fi] = vec2{x: 20.5, y: groundY}
			// Rear legs planted firmly on pole
			drawLegQuad(vc, 18.0, 29.0, 17.6, 33.5, 18.0, groundY)
			drawLegQuad(vc, 23.0, 29.0, 23.2, 33.5, 23.0, groundY)
			// Drooping rear tail behind lower back
			tailCurve := sampleQuadBezier(vec2{13.5, 26.5}, vec2{10.5, 30.0}, vec2{11.6, 34.0}, 8)
			vc.strokeVariableCurve(tailCurve, func(u float64) float64 { return 1.8 - 0.6*u }, func(_, _, _ float64) rgbaCol {
				return rgbaCol{217, 54, 50, 0.97}
			})
			vc.fillRotatedEllipse(11.6, 34.4, 2.0, 1.7, 0.2, rgbaCol{255, 244, 222, 0.96})
			// Backward-leaning S-curved wider crimson-gold cape
			capeL := sampleCubicBezier(vec2{15.4, 13.2}, vec2{12.2, 18.8}, vec2{11.8, 25.8}, vec2{13.6, 31.4}, 10)
			capeR := sampleCubicBezier(vec2{27.8, 31.4}, vec2{30.0, 24.4}, vec2{29.4, 17.6}, vec2{27.2, 13.2}, 10)
			capePoly := make([]vec2, 0, 22)
			capePoly = append(capePoly, capeL...)
			capePoly = append(capePoly, capeR...)
			vc.fillPolygonShader(capePoly, func(x, y, edgeDist float64) rgbaCol {
				// Cream-white side fur trim along left/right cape silhouette
				if edgeDist < 1.85 {
					return rgbaCol{255, 244, 222, 0.96}
				}
				// Two horizontal wavy golden brocade bands across torso
				if math.Abs(y-(19.4+1.1*math.Sin(x*0.65))) < 1.15 || math.Abs(y-(25.2+1.1*math.Sin(x*0.65+1.1))) < 1.15 {
					return rgbaCol{243, 198, 106, 0.97}
				}
				return rgbaCol{217, 54, 50, 0.99}
			})
			// Compact cream chest ruff around neck so raised front paws stand out clearly below/forward
			vc.fillRotatedEllipse(23.6, 14.4, 5.4, 4.2, -0.15, rgbaCol{255, 244, 222, 0.97})
			// Dark-red cuff sleeves + distinct golden paws with subtle outline contrast
			vc.strokeVariableCurve([]vec2{{25.2, 19.6}, {28.0, 20.5}}, func(_ float64) float64 { return 2.1 }, func(_, _, _ float64) rgbaCol {
				return rgbaCol{168, 32, 36, 0.99}
			})
			vc.strokeVariableCurve([]vec2{{26.8, 18.4}, {30.8, 19.2}}, func(_ float64) float64 { return 2.0 }, func(_, _, _ float64) rgbaCol {
				return rgbaCol{154, 28, 32, 0.99}
			})
			vc.fillRotatedEllipse(28.2, 20.6, 2.5, 1.9, -0.30, rgbaCol{132, 84, 34, 0.95})
			vc.fillRotatedEllipse(28.2, 20.6, 2.1, 1.5, -0.30, rgbaCol{243, 198, 106, 0.99})
			vc.fillRotatedEllipse(31.0, 19.2, 2.4, 1.8, -0.45, rgbaCol{132, 84, 34, 0.95})
			vc.fillRotatedEllipse(31.0, 19.2, 2.0, 1.4, -0.45, rgbaCol{243, 198, 106, 0.99})

		case 12: // Transition from rear-up down toward front-stand (halfway lowered + turning ~45 deg)
			hx, hy := 23.5, 16.5
			neckAnchors[fi] = vec2{x: hx, y: hy}
			footAnchors[fi] = vec2{x: 21.2, y: groundY}
			drawLegQuad(vc, 18.0, 28.0, 17.6, 33.2, 18.0, groundY)
			drawLegQuad(vc, 24.4, 28.0, 24.6, 33.2, 24.4, groundY)
			cape := []vec2{{13.5, 17.2}, {28.5, 16.8}, {30.5, 29.8}, {21.2, 31.2}, {12.5, 29.8}}
			vc.fillPolygonShader(cape, func(x, y, _ float64) rgbaCol {
				if math.Sin(x*0.72+y*0.52) > 0.52 {
					return rgbaCol{243, 198, 106, 0.96}
				}
				return rgbaCol{217, 54, 50, 0.98}
			})
			vc.fillRotatedEllipse(23.2, 18.0, 6.2, 4.6, 0, rgbaCol{255, 244, 222, 0.97})

		default:
			var backHip, backKnee, backFoot vec2
			var frontHip, frontKnee, frontFoot vec2
			var hx, hy, capeRearX, capeRearY, archBoost float64
			var foreshorten, tailLiftY float64

			switch fi {
			case 0: // crouch (shortened bent legs, arched back, low belly)
				hx, hy = 27.5, 24.8
				backHip, backKnee, backFoot = vec2{16.8, 29.5}, vec2{15.2, 34.0}, vec2{17.8, groundY}
				frontHip, frontKnee, frontFoot = vec2{24.2, 29.5}, vec2{26.4, 34.0}, vec2{24.6, groundY}
				capeRearX, capeRearY, archBoost = 9.0, 26.5, -2.5
				footAnchors[fi] = vec2{x: 21.2, y: groundY}
			case 1: // launch (rear leg straight down/back, front leg lifted high, tail trailing low)
				hx, hy = 28.5, 19.0
				backHip, backKnee, backFoot = vec2{16.5, 26.5}, vec2{15.5, 32.5}, vec2{14.8, groundY}
				frontHip, frontKnee, frontFoot = vec2{25.0, 25.0}, vec2{29.0, 27.5}, vec2{28.2, 31.8}
				capeRearX, capeRearY, archBoost, tailLiftY = 7.5, 23.0, -2.0, 2.0
				footAnchors[fi] = vec2{x: 21.5, y: groundY}
			case 2: // tuckTransition (knees drawing up, cape starting to billow)
				hx, hy = 28.8, 19.3
				backHip, backKnee, backFoot = vec2{16.2, 25.8}, vec2{14.6, 30.2}, vec2{15.2, 34.8}
				frontHip, frontKnee, frontFoot = vec2{24.9, 25.1}, vec2{28.2, 27.8}, vec2{27.2, 31.4}
				capeRearX, capeRearY, archBoost, tailLiftY = 7.0, 22.5, -2.5, 0.8
				footAnchors[fi] = vec2{x: 21.5, y: 34.8}
			case 3: // apex (BOTH legs tucked tightly up under belly, billowing cape)
				hx, hy = 29.0, 19.6
				backHip, backKnee, backFoot = vec2{16.0, 25.2}, vec2{13.8, 28.2}, vec2{15.5, 31.2}
				frontHip, frontKnee, frontFoot = vec2{24.8, 25.2}, vec2{27.6, 28.0}, vec2{26.2, 31.0}
				capeRearX, capeRearY, archBoost, tailLiftY = 6.5, 21.2, -3.4, -1.5
				footAnchors[fi] = vec2{x: 21.5, y: 31.2}
			case 4: // reachTransition (front leg extending forward/down, rear leg unfolding)
				hx, hy = 28.8, 20.6
				backHip, backKnee, backFoot = vec2{16.0, 25.6}, vec2{14.0, 29.2}, vec2{14.8, 32.8}
				frontHip, frontKnee, frontFoot = vec2{24.9, 26.2}, vec2{26.9, 30.6}, vec2{25.8, 35.0}
				capeRearX, capeRearY, archBoost, tailLiftY = 7.0, 22.2, -2.2, -2.2
				footAnchors[fi] = vec2{x: 23.6, y: 35.0}
			case 5: // descend (front leg reaching down to pole, rear leg trailing higher)
				hx, hy = 28.6, 21.6
				backHip, backKnee, backFoot = vec2{16.0, 26.0}, vec2{14.2, 30.2}, vec2{14.0, 34.2}
				frontHip, frontKnee, frontFoot = vec2{25.0, 27.2}, vec2{26.2, 33.0}, vec2{25.4, groundY}
				capeRearX, capeRearY, archBoost, tailLiftY = 7.5, 23.2, -1.5, -2.6
				footAnchors[fi] = vec2{x: 25.4, y: groundY}
			case 6: // landing squash (knees splayed/bent, compressed low, tail kicking up)
				hx, hy = 27.4, 25.2
				backHip, backKnee, backFoot = vec2{17.0, 30.0}, vec2{15.5, 34.4}, vec2{18.0, groundY}
				frontHip, frontKnee, frontFoot = vec2{24.4, 30.0}, vec2{26.6, 34.4}, vec2{24.8, groundY}
				capeRearX, capeRearY, archBoost, tailLiftY = 8.8, 27.2, -1.8, -3.2
				footAnchors[fi] = vec2{x: 21.4, y: groundY}
			case 7: // rebound (short upward bounce between landing squash and stand)
				hx, hy = 27.4, 22.8
				backHip, backKnee, backFoot = vec2{17.6, 28.4}, vec2{17.0, 33.4}, vec2{18.0, groundY}
				frontHip, frontKnee, frontFoot = vec2{24.6, 28.4}, vec2{25.4, 33.4}, vec2{24.8, groundY}
				capeRearX, capeRearY, archBoost, tailLiftY = 8.9, 25.4, -2.0, -1.4
				footAnchors[fi] = vec2{x: 21.4, y: groundY}
			case 8: // stand (compact balanced stance, center feet spacing 6.8)
				hx, hy = 27.4, 21.2
				backHip, backKnee, backFoot = vec2{18.0, 27.6}, vec2{17.8, 33.0}, vec2{18.1, groundY}
				frontHip, frontKnee, frontFoot = vec2{24.8, 27.6}, vec2{25.0, 33.0}, vec2{24.9, groundY}
				capeRearX, capeRearY, archBoost = 9.0, 24.5, -2.0
				footAnchors[fi] = vec2{x: 21.5, y: groundY}
			case 9: // peer forward (feet locked, upper torso leaning forward & down)
				hx, hy = 30.8, 23.8
				backHip, backKnee, backFoot = vec2{17.6, 28.0}, vec2{17.5, 33.2}, vec2{18.1, groundY}
				frontHip, frontKnee, frontFoot = vec2{24.8, 28.0}, vec2{25.2, 33.2}, vec2{24.9, groundY}
				capeRearX, capeRearY, archBoost = 9.2, 24.0, -2.6
				footAnchors[fi] = vec2{x: 21.5, y: groundY}
			case 10: // halfRise (halfway rising up from crouch/stand into rearUp)
				hx, hy = 26.2, 16.0
				backHip, backKnee, backFoot = vec2{18.0, 28.2}, vec2{17.8, 33.2}, vec2{18.0, groundY}
				frontHip, frontKnee, frontFoot = vec2{23.8, 27.6}, vec2{24.2, 33.2}, vec2{23.8, groundY}
				capeRearX, capeRearY, archBoost = 11.2, 23.2, -2.2
				footAnchors[fi] = vec2{x: 20.9, y: groundY}
			case 13: // 45-degree turnaround body
				foreshorten = 0.40
				hx, hy = 25.0, 21.2
				backHip, backKnee, backFoot = vec2{18.2, 27.8}, vec2{18.0, 33.0}, vec2{18.4, groundY}
				frontHip, frontKnee, frontFoot = vec2{24.2, 27.8}, vec2{24.4, 33.0}, vec2{24.4, groundY}
				capeRearX, capeRearY, archBoost = 12.2, 24.2, -1.8
				footAnchors[fi] = vec2{x: 21.4, y: groundY}
			}

			neckAnchors[fi] = vec2{x: hx, y: hy}
			drawLegQuad(vc, backHip.x, backHip.y, backKnee.x, backKnee.y, backFoot.x, backFoot.y)
			drawLegQuad(vc, frontHip.x, frontHip.y, frontKnee.x, frontKnee.y, frontFoot.x, frontFoot.y)

			scaleX := 1.0 - foreshorten
			capeBackTop := vec2{hx - 3.6*scaleX, hy - 2.2}
			capeRear := vec2{capeRearX, capeRearY}
			midY := (capeBackTop.y+capeRear.y)*0.5 + archBoost
			capePts := make([]vec2, 0, 24)
			capePts = append(capePts, sampleQuadBezier(capeBackTop, vec2{(capeBackTop.x + capeRear.x) * 0.5, midY}, capeRear, 10)...)
			capePts = append(capePts,
				vec2{capeRearX - 0.6, capeRearY + 3.8},
				vec2{capeRearX + 4.5*scaleX, capeRearY + 5.6},
				vec2{capeRearX + 9.5*scaleX, capeRearY + 4.8},
				vec2{hx - 1.5*scaleX, hy + 4.8},
			)
			vc.fillPolygonShader(capePts, func(x, y, edgeDist float64) rgbaCol {
				if y < midY+2.5 && edgeDist < 2.1 {
					return rgbaCol{255, 244, 222, 0.96}
				}
				wave := math.Sin((x-5.0)*0.75 + math.Sin(y*0.65)*1.4)
				if wave > 0.56 {
					return rgbaCol{243, 198, 106, 0.96}
				}
				return rgbaCol{217, 54, 50, 0.98}
			})
			capeHem := sampleQuadBezier(vec2{capeRearX - 0.4, capeRearY + 4.0}, vec2{(capeRearX + hx) * 0.5, capeRearY + 5.8}, vec2{hx - 1.6*scaleX, hy + 4.8}, 10)
			vc.strokeVariableCurve(capeHem, func(_ float64) float64 { return 1.0 }, func(_, _, _ float64) rgbaCol {
				return rgbaCol{255, 244, 222, 0.96}
			})
			vc.fillRotatedEllipse(capeRearX-1.0, capeRearY-0.6+tailLiftY, 2.1, 1.8, -0.3+tailLiftY*0.1, rgbaCol{255, 244, 222, 0.96})
			vc.fillRotatedEllipse(hx-1.2*scaleX, hy+1.2, 5.2, 5.6, -0.1, rgbaCol{255, 244, 222, 0.97})
		}

		yOff := fi * ph
		for py := 0; py < ph; py++ {
			srcRow := rightTile.Pix[py*rightTile.Stride:]
			dstY := yOff + py
			rRow := bodyAtlas.Pix[dstY*bodyAtlas.Stride:]
			lRow := bodyAtlas.Pix[dstY*bodyAtlas.Stride+pw*4:]
			copy(rRow[:pw*4], srcRow[:pw*4])
			for px := 0; px < pw; px++ {
				so := px * 4
				do := (pw - 1 - px) * 4
				lRow[do], lRow[do+1], lRow[do+2], lRow[do+3] = srcRow[so], srcRow[so+1], srcRow[so+2], srcRow[so+3]
			}
		}
	}

	// 2. Multi-Angle / Multi-Pitch Head Atlas (9 cols x 3 rows, 26x26 logical px)
	headSz := float32(lunarLionHeadSize) * density
	hTilePx := max(1, int(math.Ceil(float64(headSz*scale))))
	headAtlas := image.NewNRGBA(image.Rect(0, 0, lunarLionHeadCols*hTilePx, lunarLionHeadRows*hTilePx))

	drawThreeLayerEye := func(hvc *vecCanvas, cx, cy, rx, ry, ang float64) {
		hvc.fillRotatedEllipse(cx, cy, rx*1.22, ry*1.22, ang, rgbaCol{243, 198, 106, 0.98})
		hvc.fillRotatedEllipse(cx, cy, rx, ry, ang, rgbaCol{255, 252, 242, 0.99})
		hvc.fillRotatedEllipse(cx+0.3, cy, rx*0.54, ry*0.56, ang, rgbaCol{22, 24, 36, 0.99})
		hvc.fillRotatedEllipse(cx+0.7, cy-0.5, rx*0.20, ry*0.20, ang, rgbaCol{255, 255, 255, 0.99})
	}

	drawHeadTile := func(col, row int, pitchAng, rollAng float64, mode int, blink, mouthOpen bool) {
		tile := image.NewNRGBA(image.Rect(0, 0, hTilePx, hTilePx))
		hvc := newVecCanvas(tile, sd)
		cx, cy := lunarLionHeadSize*0.5, lunarLionHeadSize*0.5
		ang := pitchAng + rollAng
		cosA, sinA := math.Cos(ang), math.Sin(ang)
		rp := func(lx, ly float64) vec2 {
			return vec2{x: cx + lx*cosA - ly*sinA, y: cy + lx*sinA + ly*cosA}
		}
		rotPoly := func(pts []vec2) []vec2 {
			out := make([]vec2, len(pts))
			for i, p := range pts {
				out[i] = rp(p.x, p.y)
			}
			return out
		}

		switch mode {
		case 0: // Side profile facing right
			ear := rp(-3.8, -5.2)
			hvc.fillRotatedEllipse(ear.x, ear.y, 2.2, 2.6, ang-0.3, rgbaCol{255, 244, 222, 0.96})
			hvc.fillRotatedEllipse(ear.x, ear.y, 1.3, 1.5, ang-0.3, rgbaCol{217, 54, 50, 0.98})
			hvc.fillRotatedEllipse(rp(-2.6, 1.6).x, rp(-2.6, 1.6).y, 5.8, 6.8, ang-0.15, rgbaCol{255, 244, 222, 0.97})
			skull := rotPoly([]vec2{
				{-5.2, -3.6}, {-1.6, -7.6}, {4.0, -7.2}, {7.8, -3.8},
				{9.4, 0.8}, {7.8, 4.6}, {2.0, 6.0}, {-4.0, 4.8},
			})
			hvc.fillPolygonShader(skull, func(_, y, _ float64) rgbaCol {
				hi := art.Smoothstep(cy+4, cy-6, y) * 0.18
				return rgbaCol{217 + 20*hi, 48 + 16*hi, 46 + 12*hi, 0.99}
			})
			horn := sampleQuadBezier(rp(-0.6, -6.2), rp(0.2, -8.8), rp(-1.2, -9.2), 6)
			hvc.strokeVariableCurve(horn, func(t float64) float64 { return 1.45 * (1 - 0.65*t) }, func(_, _, _ float64) rgbaCol {
				return rgbaCol{243, 198, 106, 0.99}
			})
			mir := rp(3.6, -4.8)
			hvc.fillRotatedEllipse(mir.x, mir.y, 1.9, 1.4, ang-0.2, rgbaCol{255, 227, 160, 0.97})
			brow := sampleQuadBezier(rp(-0.4, -3.8), rp(3.4, -5.6), rp(6.8, -2.8), 10)
			hvc.strokeVariableCurve(brow, func(_ float64) float64 { return 1.1 }, func(_, _, _ float64) rgbaCol {
				return rgbaCol{255, 244, 222, 0.98}
			})
			eye := rp(3.8, -1.4)
			drawThreeLayerEye(hvc, eye.x, eye.y, 2.5, 2.2, ang-0.1)
			snout := rp(7.6, 0.4)
			hvc.fillRotatedEllipse(snout.x, snout.y, 2.1, 1.5, ang+0.15, rgbaCol{243, 198, 106, 0.98})
			if mouthOpen {
				hvc.fillPolygon(rotPoly([]vec2{{2.0, 2.2}, {9.0, 2.0}, {8.0, 5.8}, {2.4, 5.2}}), rgbaCol{96, 16, 22, 0.98})
				beard := rp(5.2, 6.4)
				hvc.fillRotatedEllipse(beard.x, beard.y, 4.0, 1.7, ang+0.05, rgbaCol{255, 244, 222, 0.98})
			} else {
				beard := rp(5.4, 4.4)
				hvc.fillRotatedEllipse(beard.x, beard.y, 4.0, 1.9, ang+0.05, rgbaCol{255, 244, 222, 0.98})
			}
			hvc.fillPolygon(rotPoly([]vec2{{4.0, 6.8}, {5.8, 6.8}, {5.2, 9.6}, {4.2, 9.6}}), rgbaCol{243, 198, 106, 0.96})

		case 1: // 3/4 view facing front-right
			earL := rp(-6.4, -4.6)
			earR := rp(5.8, -4.4)
			hvc.fillRotatedEllipse(earL.x, earL.y, 2.5, 2.9, ang-0.3, rgbaCol{255, 244, 222, 0.97})
			hvc.fillRotatedEllipse(earR.x, earR.y, 2.2, 2.6, ang+0.3, rgbaCol{255, 244, 222, 0.97})
			hvc.fillRotatedEllipse(earL.x, earL.y, 1.4, 1.7, ang-0.3, rgbaCol{217, 54, 50, 0.98})
			hvc.fillRotatedEllipse(earR.x, earR.y, 1.2, 1.5, ang+0.3, rgbaCol{217, 54, 50, 0.98})
			hvc.fillRotatedEllipse(rp(-1.2, 2.2).x, rp(-1.2, 2.2).y, 7.4, 6.2, ang, rgbaCol{255, 244, 222, 0.97})
			skull := rotPoly([]vec2{
				{-6.8, -3.2}, {-3.4, -7.4}, {2.8, -7.6}, {7.2, -3.8},
				{8.2, 1.0}, {6.2, 5.0}, {-1.0, 5.8}, {-6.6, 3.4},
			})
			hvc.fillPolygonShader(skull, func(_, y, _ float64) rgbaCol {
				hi := art.Smoothstep(cy+4, cy-6, y) * 0.18
				return rgbaCol{217 + 20*hi, 48 + 16*hi, 46 + 12*hi, 0.99}
			})
			horn := sampleQuadBezier(rp(0.6, -6.2), rp(1.0, -8.8), rp(-0.2, -9.2), 6)
			hvc.strokeVariableCurve(horn, func(t float64) float64 { return 1.45 * (1 - 0.6*t) }, func(_, _, _ float64) rgbaCol {
				return rgbaCol{243, 198, 106, 0.99}
			})
			mir := rp(2.4, -4.6)
			hvc.fillRotatedEllipse(mir.x, mir.y, 1.8, 1.3, ang, rgbaCol{255, 227, 160, 0.97})
			for _, ex := range []struct{ x, rx float64 }{{-0.8, 2.25}, {4.8, 1.75}} {
				ec := rp(ex.x, -1.2)
				drawThreeLayerEye(hvc, ec.x, ec.y, ex.rx, 2.1, ang)
			}
			b1 := sampleQuadBezier(rp(-3.6, -3.4), rp(-1.0, -5.2), rp(1.4, -3.2), 8)
			b2 := sampleQuadBezier(rp(2.8, -3.2), rp(4.8, -5.0), rp(6.8, -2.8), 8)
			hvc.strokeVariableCurve(b1, func(_ float64) float64 { return 1.0 }, func(_, _, _ float64) rgbaCol { return rgbaCol{255, 244, 222, 0.98} })
			hvc.strokeVariableCurve(b2, func(_ float64) float64 { return 0.95 }, func(_, _, _ float64) rgbaCol { return rgbaCol{255, 244, 222, 0.98} })
			sn := rp(2.6, 0.8)
			hvc.fillRotatedEllipse(sn.x, sn.y, 2.2, 1.4, ang, rgbaCol{243, 198, 106, 0.98})
			beard := rp(1.8, 4.4)
			hvc.fillRotatedEllipse(beard.x, beard.y, 4.6, 1.9, ang, rgbaCol{255, 244, 222, 0.98})
			hvc.fillPolygon(rotPoly([]vec2{{1.0, 6.4}, {2.8, 6.4}, {2.4, 9.4}, {1.2, 9.4}}), rgbaCol{243, 198, 106, 0.96})

		case 2: // Full-front adorable Foshan lion face looking directly at user
			pitchOff := 0.0
			if row == 1 {
				pitchOff = -1.1
			} else if row == 2 {
				pitchOff = 1.1
			}
			for _, dir := range []float64{-1, 1} {
				ec := rp(dir*7.0, -4.2+pitchOff*0.5)
				hvc.fillRotatedEllipse(ec.x, ec.y, 2.5, 2.8, ang+dir*0.3, rgbaCol{255, 244, 222, 0.97})
				hvc.fillRotatedEllipse(ec.x, ec.y, 1.5, 1.7, ang+dir*0.3, rgbaCol{217, 54, 50, 0.98})
			}
			hvc.fillRotatedEllipse(rp(0, 2.2+pitchOff*0.4).x, rp(0, 2.2+pitchOff*0.4).y, 8.0, 6.0, ang, rgbaCol{255, 244, 222, 0.97})
			skull := rotPoly([]vec2{
				{-7.4, -2.5 + pitchOff*0.5}, {-4.4, -7.4 + pitchOff}, {0, -8.4 + pitchOff}, {4.4, -7.4 + pitchOff},
				{7.4, -2.5 + pitchOff*0.5}, {7.6, 2.6 + pitchOff*0.5}, {4.0, 5.6 + pitchOff*0.5}, {-4.0, 5.6 + pitchOff*0.5}, {-7.6, 2.6 + pitchOff*0.5},
			})
			hvc.fillPolygonShader(skull, func(_, y, _ float64) rgbaCol {
				hi := art.Smoothstep(cy+4, cy-6, y) * 0.18
				return rgbaCol{217 + 20*hi, 48 + 16*hi, 46 + 12*hi, 0.99}
			})
			horn := sampleQuadBezier(rp(0, -6.4+pitchOff), rp(0, -8.8+pitchOff), rp(0.3, -9.4+pitchOff), 6)
			hvc.strokeVariableCurve(horn, func(t float64) float64 { return 1.45 * (1 - 0.65*t) }, func(_, _, _ float64) rgbaCol {
				return rgbaCol{243, 198, 106, 0.99}
			})
			mir := rp(0, -4.6+pitchOff)
			hvc.fillRotatedEllipse(mir.x, mir.y, 1.9, 1.4, ang, rgbaCol{255, 227, 160, 0.97})

			for _, dir := range []float64{-1, 1} {
				brow := sampleQuadBezier(rp(dir*0.8, -3.2+pitchOff), rp(dir*3.6, -5.4+pitchOff), rp(dir*6.4, -2.8+pitchOff), 8)
				hvc.strokeVariableCurve(brow, func(_ float64) float64 { return 1.0 }, func(_, _, _ float64) rgbaCol {
					return rgbaCol{255, 244, 222, 0.98}
				})
				if blink {
					bPts := sampleQuadBezier(rp(dir*1.4, -0.8+pitchOff), rp(dir*3.4, -2.4+pitchOff), rp(dir*5.2, -0.8+pitchOff), 8)
					hvc.strokeVariableCurve(bPts, func(_ float64) float64 { return 0.70 }, func(_, _, _ float64) rgbaCol {
						return rgbaCol{255, 227, 160, 0.99}
					})
				} else {
					ec := rp(dir*3.4, -1.1+pitchOff)
					drawThreeLayerEye(hvc, ec.x, ec.y, 2.15, 2.05, ang)
				}
			}

			sn := rp(0, 1.0+pitchOff)
			hvc.fillRotatedEllipse(sn.x, sn.y, 2.4, 1.45, ang, rgbaCol{243, 198, 106, 0.98})
			if mouthOpen {
				hvc.fillPolygon(rotPoly([]vec2{{-4.8, 2.4 + pitchOff}, {4.8, 2.4 + pitchOff}, {4.0, 6.0 + pitchOff}, {-4.0, 6.0 + pitchOff}}), rgbaCol{96, 16, 22, 0.98})
				beard := rp(0, 6.8+pitchOff*0.5)
				hvc.fillRotatedEllipse(beard.x, beard.y, 5.2, 1.7, ang, rgbaCol{255, 244, 222, 0.98})
			} else {
				beard := rp(0, 4.6+pitchOff*0.6)
				hvc.fillRotatedEllipse(beard.x, beard.y, 5.4, 2.0, ang, rgbaCol{255, 244, 222, 0.98})
			}
			hvc.fillPolygon(rotPoly([]vec2{{-1.0, 6.6}, {1.0, 6.6}, {0.7, 9.8}, {-0.7, 9.8}}), rgbaCol{243, 198, 106, 0.96})
		}

		xOff := col * hTilePx
		yOff := row * hTilePx
		for py := 0; py < hTilePx; py++ {
			srcRow := tile.Pix[py*tile.Stride:]
			dstRow := headAtlas.Pix[(yOff+py)*headAtlas.Stride+xOff*4:]
			copy(dstRow[:hTilePx*4], srcRow[:hTilePx*4])
		}
	}

	mirrorHeadCol := func(srcCol, dstCol int) {
		for row := 0; row < lunarLionHeadRows; row++ {
			yOff := row * hTilePx
			for py := 0; py < hTilePx; py++ {
				srcRow := headAtlas.Pix[(yOff+py)*headAtlas.Stride+srcCol*hTilePx*4:]
				dstRow := headAtlas.Pix[(yOff+py)*headAtlas.Stride+dstCol*hTilePx*4:]
				for px := 0; px < hTilePx; px++ {
					so := px * 4
					do := (hTilePx - 1 - px) * 4
					dstRow[do], dstRow[do+1], dstRow[do+2], dstRow[do+3] = srcRow[so], srcRow[so+1], srcRow[so+2], srcRow[so+3]
				}
			}
		}
	}

	pitches := [lunarLionHeadRows]float64{0.0, -0.28, 0.28}
	for row, pitchAng := range pitches {
		drawHeadTile(0, row, pitchAng, 0.0, 0, false, false)
		drawHeadTile(1, row, pitchAng, 0.0, 0, false, true)
		drawHeadTile(2, row, pitchAng, 0.0, 1, false, false)
		drawHeadTile(3, row, 0.0, 0.17, 2, false, false)
		drawHeadTile(4, row, 0.0, -0.17, 2, true, false)
		drawHeadTile(5, row, 0.0, 0.0, 2, false, true)
	}
	mirrorHeadCol(2, 6)
	mirrorHeadCol(0, 7)
	mirrorHeadCol(1, 8)

	// 3. 3-part fixed-roller crimson-gold silk scroll.
	sPxH := max(1, int(math.Ceil(lunarScrollH*sd)))
	rPxW := max(1, int(math.Ceil(lunarScrollRoller*sd)))
	mPxW := max(1, int(math.Ceil(lunarScrollMidW*sd)))

	buildRoller := func(isRight bool) *ui.Image {
		img := image.NewNRGBA(image.Rect(0, 0, rPxW, sPxH))
		for py := 0; py < sPxH; py++ {
			ly := (float64(py) + 0.5) / sd
			if ly < 0.8 || ly > lunarScrollH-0.8 {
				continue
			}
			for px := 0; px < rPxW; px++ {
				lx := (float64(px) + 0.5) / sd
				u := lx / lunarScrollRoller
				if isRight {
					u = 1 - u
				}
				cyl := 0.55 + 0.45*math.Sin(u*math.Pi)
				if ly <= 2.4 || ly >= lunarScrollH-2.4 {
					art.SetBlendPixel(img, px, py, 243*cyl, 198*cyl, 106*cyl, 0.98)
				} else if u >= 0.25 && u <= 0.85 {
					art.SetBlendPixel(img, px, py, 168*cyl, 92*cyl, 38*cyl, 0.98)
				}
				if ly >= lunarScrollH-2.4 && ly <= lunarScrollH-0.8 && u >= 0.4 && u <= 0.7 {
					art.SetBlendPixel(img, px, py, 217, 54, 50, 0.94)
				}
			}
		}
		out := art.FreezeImage(img)
		return out
	}

	midImg := image.NewNRGBA(image.Rect(0, 0, mPxW, sPxH))
	for py := 0; py < sPxH; py++ {
		ly := (float64(py) + 0.5) / sd
		if ly < 2.2 || ly > lunarScrollH-2.2 {
			continue
		}
		v := (ly - 2.2) / (lunarScrollH - 4.4)
		sheen := 0.86 + 0.14*math.Sin(v*math.Pi)
		for px := 0; px < mPxW; px++ {
			lx := (float64(px) + 0.5) / sd
			if ly <= 3.3 || ly >= lunarScrollH-3.3 {
				art.SetBlendPixel(midImg, px, py, 243, 198, 106, 0.95)
				continue
			}
			if math.Abs(ly-4.4) <= 0.35 || math.Abs(ly-(lunarScrollH-4.4)) <= 0.35 {
				art.SetBlendPixel(midImg, px, py, 236, 184, 92, 0.72)
				continue
			}
			cloud := math.Sin(lx*0.28)*math.Cos(ly*0.42) + 0.5*math.Sin(lx*0.14+ly*0.22)
			r, g, b := 174*sheen, 28*sheen, 34*sheen
			if cloud > 0.78 {
				r += 16
				g += 8
				b += 4
			}
			art.SetBlendPixel(midImg, px, py, r, g, b, 0.96)
		}
	}

	atlasImg := art.FreezeImage(bodyAtlas)
	headImg := art.FreezeImage(headAtlas)
	midUIImg := art.FreezeImage(midImg)
	return lunarLionSprites{
		scale:        scale,
		density:      density,
		atlas:        atlasImg,
		headAtlas:    headImg,
		scrollLeft:   buildRoller(false),
		scrollMid:    midUIImg,
		scrollRight:  buildRoller(true),
		scrollMidPxW: mPxW,
		scrollPxH:    sPxH,
		tileW:        pw,
		tileH:        ph,
		headTilePx:   hTilePx,
		width:        tw,
		height:       th,
		headSize:     headSz,
		neckAnchors:  neckAnchors,
		footAnchors:  footAnchors,
	}
}
