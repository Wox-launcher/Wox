package newyear

import (
	"image"
	"math"
	"time"

	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/internal/art"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

const (
	tunnelDepth  = 24.0
	tunnelRadius = 6.5
	tunnelHeight = 22.0
)

// Compress the hills horizontally on narrow launchers to leave the cabins clear.
func tunnelInset(span, density float32) float32 {
	if span < 200*density {
		return 0
	}
	return min(tunnelDepth*density, span*0.06)
}

// Draw the two banks in mirrored local coordinates, with x increasing toward the bridge
// and y measured upward from the rail. Only the shadow needs to sit above the train.
func drawTunnels(img *image.NRGBA, left, right, railY, inset, scale, density float64) {
	dx := inset / tunnelDepth
	// The slope ends where the straight launcher rim meets the rounded corner.
	// Only the outer slope stretches, keeping the arch aligned with the train.
	const hillWidth, peak = 48.0, 0.55
	ridge := [][2]float64{{0, 1}, {0.13, 13}, {0.28, 29}, {0.43, 40}, {peak, 45}, {0.73, 40}, {0.85, 32}, {1, 11}}
	margin := trainTrackMargin * density
	for side, edge := range []float64{left, right} {
		dir := 1.0 - 2*float64(side)
		outer := edge - dir*margin
		end := edge + dir*hillWidth*dx
		for px := int(math.Floor(min(outer, end) * scale)); px < int(math.Ceil(max(outer, end)*scale)); px++ {
			distance := ((float64(px)+0.5)/scale - outer) * dir
			x := (distance - margin) / dx
			u := x / hillWidth
			if u < peak {
				u = peak * distance / (margin + peak*hillWidth*dx)
			}
			top := art.SampleRidgeHeight(u, ridge, 2.1, 0x6101+uint64(side)) - trainRailOffset
			innerSlope := art.Smoothstep(tunnelDepth, hillWidth, x)
			snow := 2.5 + 1.3*math.Sin(0.53*x) + 0.6*math.Cos(1.4*x)
			archX := x - tunnelDepth - tunnelRadius
			for py := 0; py < img.Bounds().Dy(); py++ {
				y := (railY - (float64(py)+0.5)/scale) / density
				depth := top - y
				if depth < -1 {
					continue
				}
				// Blend into the existing embankment only on the bridge side.
				bank := art.Smoothstep(-0.5, 0.5, depth) * (1 - innerSlope*art.Smoothstep(-1, -5, y))
				base := art.Smoothstep(2, -trainRailOffset, y)
				art.SetBlendPixel(img, px, py, 32-8*base, 46-14*base, 68-20*base, bank)
				ice := art.Smoothstep(snow+1, 0, depth) * art.Smoothstep(-trainRailOffset, 15, top)
				art.SetBlendPixel(img, px, py, 206, 224, 246, ice*bank)

				// Join the straight piers to the semicircle at its spring line.
				archY := max(0, y-(tunnelHeight-tunnelRadius))
				r := math.Hypot(archX, archY)
				if r > tunnelRadius+4 || y < -1.5 {
					continue
				}
				rim := art.Smoothstep(tunnelRadius+3.7, tunnelRadius+2.7, r)
				art.SetBlendPixel(img, px, py, 65, 80, 104, rim)
				joint := math.Mod(y+1.5, 4.0)
				if archY > 0 {
					joint = math.Mod(math.Atan2(archY, archX)*9/math.Pi, 1) * 4
				}
				if joint < 0.6 {
					art.SetBlendPixel(img, px, py, 19, 27, 44, 0.55*rim)
				}
				lip := art.Smoothstep(1.2, 0, math.Abs(r-tunnelRadius-0.6))
				art.SetBlendPixel(img, px, py, 156, 177, 205, 0.7*lip)
				bore := art.Smoothstep(tunnelRadius+0.4, tunnelRadius-0.4, r)
				art.SetBlendPixel(img, px, py, 7, 12, 23, bore)
			}
		}
		drawPineTree(img, edge+dir*14*dx, railY+1.3*density, 18*density, 0.34*dx/density, scale, density, 2, true, false)
		drawPineTree(img, edge+dir*8*dx, railY+2*density, 12*density, 0.36*dx/density, scale, density, 0, false, false)
		drawTrackLantern(img, edge+dir*(tunnelDepth-1.8)*dx, railY, scale, density)
	}
}

// Fade the last few units of each carriage into darkness before the portal clips it.
func buildTunnelShade(inset, scale, density float64) *ui.Image {
	w := int(math.Ceil(2 * tunnelRadius * inset / tunnelDepth * scale))
	h := int(math.Ceil(tunnelHeight * density * scale))
	img := image.NewNRGBA(image.Rect(0, 0, 2*w, h))
	for x := 0; x < w; x++ {
		shade := art.Smoothstep(1, 0, float64(x)/float64(w))
		for y := 0; y < h; y++ {
			alpha := shade * art.Smoothstep(0, 0.16, float64(y)/float64(h))
			art.SetBlendPixel(img, x, y, 7, 12, 23, alpha)
			art.SetBlendPixel(img, 2*w-1-x, y, 7, 12, 23, alpha)
		}
	}
	return art.FreezeImage(img)
}

// Place both shadow tiles above the marquee labels, even in the still scene.
func addTunnelShade(train *woxview.Node, shade *ui.Image, frame decoration.Frame) {
	left, right, _ := trainTrackBounds(frame.Size.Width, frame.Density, frame.CornerRadius)
	inset := tunnelInset(right-left, frame.Density)
	w, h := 2*tunnelRadius*inset/tunnelDepth, tunnelHeight*frame.Density
	for side, x := range []float32{left + inset, right - inset - w} {
		bounds := ui.Rect{X: x, Y: frame.Size.Height - trainRailOffset*frame.Density - h, Width: w, Height: h}
		sprite := woxview.SampledSprite(woxview.SpriteProps{Source: woxview.MemoryImage(shade), Columns: 2, Rows: 1, Paused: true}, func(time.Duration) woxview.SpritePose {
			return woxview.SpritePose{Frame: side, Bounds: bounds}
		})
		train.Children = append(train.Children, sprite)
	}
}
