package decoration

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"time"

	ui "wox/ui/runtime"
)

const (
	winterSnowHeight = 90
	maxSnowDepth     = 18 // Logical units at the default launcher density.
	snowDepthSteps   = 8  // Cached heights per backing pixel.
	snowFillTime     = 10 * time.Minute
	flakeSpriteSize  = 24 // Source pixels; the destination follows the launcher's density.
	flakeAlphaLevels = 64
)

type flakeSpriteKind int

const (
	flakeSpriteSoft flakeSpriteKind = iota
	flakeSpriteBokeh
	flakeSpriteKindCount
)

var christmasSnow = Definition{
	ID:               "winter_snow",
	NameKey:          "i18n:ui_holiday_decoration_winter_snow",
	PeriodStartingIn: annualPeriod{From: monthDay{time.December, 1}, Through: monthDay{time.December, 25}}.startingIn,
	Height:           winterSnowHeight,
	New:              func() Effect { return newSnowfall() },
}

func init() { register(&christmasSnow) }

type snowfall struct {
	flakes    []winterFlake
	sprites   *ui.Image
	bank      *ui.Image
	bankFrame *ui.Image
	bankDepth int
	icicles   *ui.Image
	tip       *iceTip
	fall      icicleFall
	bankKey   winterBankKey
}

type winterFlake struct {
	x, phase, period, drift, wind, radius, alpha float64
	sprite                                       flakeSpriteKind
}

type winterBankKey struct {
	width, scale, density, radius float32
}

// Reuse one sprite sheet across frames. Rasterizing translucent
// paths in the snow window alongside the launcher can corrupt rounded edges on macOS.
func buildSnowflakeSprites() *ui.Image {
	pixels := image.NewNRGBA(image.Rect(0, 0, flakeAlphaLevels*flakeSpriteSize, int(flakeSpriteKindCount)*flakeSpriteSize))
	half := float64(flakeSpriteSize) / 2
	maxRadius := half - 0.5
	for y := 0; y < flakeSpriteSize; y++ {
		for x := 0; x < flakeSpriteSize; x++ {
			rNorm := math.Hypot(float64(x)+0.5-half, float64(y)+0.5-half) / maxRadius
			if rNorm >= 1 {
				continue
			}
			// Soft feathered core for far/mid flakes, plus Gaussian bokeh for near foreground flakes.
			softCov := math.Pow(smoothstep(1, 0.16, rNorm), 1.35)
			bokehCov := math.Exp(-2.4*rNorm*rNorm) * smoothstep(1, 0.60, rNorm)
			for level := 0; level < flakeAlphaLevels; level++ {
				levelAlpha := float64(level) / (flakeAlphaLevels - 1)
				pixels.SetNRGBA(level*flakeSpriteSize+x, int(flakeSpriteSoft)*flakeSpriteSize+y,
					color.NRGBA{R: 246, G: 251, B: 255, A: clampByte(255 * softCov * levelAlpha)})
				pixels.SetNRGBA(level*flakeSpriteSize+x, int(flakeSpriteBokeh)*flakeSpriteSize+y,
					color.NRGBA{R: 248, G: 252, B: 255, A: clampByte(255 * bokehCov * levelAlpha)})
			}
		}
	}
	return freezeImage(pixels)
}

// Seed the same trajectories on every launcher.
func newSnowfall() *snowfall {
	s := &snowfall{sprites: buildSnowflakeSprites(), flakes: make([]winterFlake, 80)}
	rng := rand.New(rand.NewPCG(11, 79))
	// Interleave depth layers so any prefix slice keeps a balanced far/mid/near ratio.
	for i := range s.flakes {
		slot := i % 20
		switch {
		case slot < 9:
			s.flakes[i] = winterFlake{
				x: rng.Float64(), phase: rng.Float64(), period: 7.0 + 3.0*rng.Float64(),
				drift: 1.8 + 2.0*rng.Float64(), wind: 5 + 4*rng.Float64(),
				radius: 0.85 + 0.5*rng.Float64(), alpha: 0.30 + 0.18*rng.Float64(),
				sprite: flakeSpriteSoft,
			}
		case slot < 17:
			s.flakes[i] = winterFlake{
				x: rng.Float64(), phase: rng.Float64(), period: 4.4 + 2.2*rng.Float64(),
				drift: 3.2 + 3.0*rng.Float64(), wind: 9 + 5*rng.Float64(),
				radius: 1.45 + 0.8*rng.Float64(), alpha: 0.58 + 0.28*rng.Float64(),
				sprite: flakeSpriteSoft,
			}
		default:
			s.flakes[i] = winterFlake{
				x: rng.Float64(), phase: rng.Float64(), period: 3.0 + 1.3*rng.Float64(),
				drift: 4.5 + 4.0*rng.Float64(), wind: 13 + 6*rng.Float64(),
				radius: 2.5 + 1.3*rng.Float64(), alpha: 0.38 + 0.24*rng.Float64(),
				sprite: flakeSpriteBokeh,
			}
		}
	}
	return s
}

// ReleaseImages preserves the fall and regrowth cycle across hidden intervals.
func (s *snowfall) ReleaseImages() {
	s.sprites, s.bank, s.icicles, s.tip = nil, nil, nil, nil
	s.bankFrame, s.bankDepth = nil, 0
}

// Draw advances deterministic trajectories from elapsed time. Resizing the
// available strip crops the sky from the top instead of speeding up the flakes.
func (s *snowfall) Draw(list *ui.DisplayList, frame Frame) FrameResult {
	if s.sprites == nil {
		s.sprites = buildSnowflakeSprites()
	}
	width, height := frame.Size.Width, frame.Size.Height
	t := frame.Elapsed.Seconds()
	growth := float32(min(1, t/snowFillTime.Seconds()))
	bankHeight := maxSnowDepth * frame.Density * growth
	count := min(len(s.flakes), max(1, int(width/(16*frame.Density))))
	for _, f := range s.flakes[:count] {
		progress := math.Mod(f.phase+t/f.period, 1)
		r := float32(f.radius) * frame.Density
		y := height - float32((1-progress)*winterSnowHeight)*frame.Density - r
		if y+r < 0 {
			continue
		}
		sway := f.drift*math.Sin(2*math.Pi*(t/5.5+f.phase)) + f.drift*0.35*math.Cos(2*math.Pi*(t/2.7+f.phase*1.7))
		rawX := float64(f.x)*float64(width) + (progress*f.wind+sway)*float64(frame.Density)
		x := float32(rawX)
		if width > 0 && (f.wind != 0 || f.drift != 0) {
			w := float64(width)
			x = float32(math.Mod(math.Mod(rawX, w)+w, w))
		}
		surfaceY := height - bankHeight*snowBankProfile(x, width, frame.CornerRadius, frame.Density)
		distToSnow := float64(surfaceY - (y + r*0.35))
		if distToSnow <= 0 {
			continue
		}
		fadeIn := smoothstep(0, 0.14, progress)
		fadeOut := smoothstep(0, 10*float64(frame.Density), distToSnow)
		edgeFade := 1.0
		if width > 16*frame.Density {
			edgeFade = smoothstep(0, 8*float64(frame.Density), float64(min(x, width-x)))
		}
		alpha := f.alpha * fadeIn * fadeOut * edgeFade
		level := float32(math.Round(alpha * (flakeAlphaLevels - 1)))
		list.DrawImageRegion(s.sprites,
			ui.Rect{X: level * flakeSpriteSize, Y: float32(f.sprite) * flakeSpriteSize, Width: flakeSpriteSize, Height: flakeSpriteSize},
			ui.Rect{X: x - r, Y: y - r, Width: 2 * r, Height: 2 * r})
	}
	key := winterBankKey{width: width, scale: frame.Scale, density: frame.Density, radius: frame.CornerRadius}
	if s.bank == nil || key != s.bankKey {
		s.bank = winterSnowBank(key)
		s.bankFrame, s.bankDepth = nil, 0
		s.icicles, s.tip = winterIcicles(key)
		s.bankKey = key
	}
	if s.bank != nil {
		// Quartz otherwise resamples a full-width strip on every flake frame,
		// even when the ridge has only grown a fraction of a backing pixel.
		depth := int(math.Round(float64(bankHeight * frame.Scale * snowDepthSteps)))
		if depth != s.bankDepth {
			s.bankFrame = scaledSnowBank(s.bank, depth)
			s.bankDepth = depth
		}
		if s.bankFrame != nil {
			h := float32(s.bankFrame.Height) / frame.Scale
			list.DrawImage(s.bankFrame, ui.Rect{Y: height - h, Width: width, Height: h})
		}
	}
	result := FrameResult{Animate: true}
	if s.icicles != nil {
		// The snow surface animates continuously. Repaint the launcher only when
		// the longest tip has grown by a visible fraction of a backing pixel.
		fullHeight := maxIcicleLength * frame.Density
		edgeHeight := fullHeight
		if growth < 1 {
			edgeHeight = float32(math.Floor(float64(fullHeight*growth*frame.Scale*4))) / (frame.Scale * 4)
		}
		if edgeHeight > 0 {
			result.Edge = LauncherEdge{Image: s.icicles, Size: ui.Size{Width: width, Height: edgeHeight}}
			result.Edge.Detail = s.icicleDetail(frame, edgeHeight/fullHeight)
		}
	}
	return result
}

// scaledSnowBank averages premultiplied rows from the bottom up. Uncovered
// space in the top row stays transparent, including for subpixel snow depths.
func scaledSnowBank(bank *ui.Image, depth int) *ui.Image {
	if depth <= 0 {
		return nil
	}
	if depth >= bank.Height*snowDepthSteps {
		return bank
	}
	height := (depth + snowDepthSteps - 1) / snowDepthSteps
	dst := image.NewRGBA(image.Rect(0, 0, bank.Width, height))
	src := bank.NativePixels()
	// Measure both row intervals in the same integer units so their overlap
	// gives the exact coverage without rounding at source row boundaries.
	span := snowDepthSteps * bank.Height
	for row := 0; row < height; row++ {
		start, end := row*span, (row+1)*span
		first, last := start/depth, min(bank.Height, (end+depth-1)/depth)
		for x := 0; x < dst.Stride; x++ {
			sum := 0
			for y := first; y < last; y++ {
				weight := min(end, (y+1)*depth) - max(start, y*depth)
				sum += int(src[(bank.Height-1-y)*dst.Stride+x]) * weight
			}
			dst.Pix[(height-1-row)*dst.Stride+x] = byte((sum + span/2) / span)
		}
	}
	img, _ := ui.NewImageFromPackedRGBA(dst)
	return img
}

// snowValueNoise returns deterministic smooth 1D noise in [-1, 1] using cubic Hermite interpolation.
func snowValueNoise(x float64, seed uint64) float64 {
	i := math.Floor(x)
	f := x - i
	t := f * f * (3 - 2*f)
	hash := func(n int64) float64 {
		v := uint64(n)*0x9e3779b97f4a7c15 ^ seed
		v = (v ^ (v >> 30)) * 0xbf58476d1ce4e5b9
		v = (v ^ (v >> 27)) * 0x94d049bb133111eb
		v ^= v >> 31
		return float64(v>>11)/float64(uint64(1)<<53)*2 - 1
	}
	n := int64(i)
	return hash(n)*(1-t) + hash(n+1)*t
}

// snowBankFrontProfile shapes natural, aperiodic uneven snow piles with fine organic relief.
func snowBankFrontProfile(x, width, radius, density float32) float32 {
	edge := float64(min(x, width-x) - radius)
	if edge <= 0 || width <= 0 {
		return 0
	}
	taper := smoothstep(0, 16*float64(density), edge)
	u := float64(x / density)
	n := 0.20*snowValueNoise(u/88, 0x51a7) +
		0.16*snowValueNoise(u/34, 0x93c1) +
		0.10*snowValueNoise(u/14, 0x2f6d) +
		0.045*snowValueNoise(u/6.5, 0x7e43)
	ridge := min(0.90, max(0.20, 0.54+n))
	return float32(ridge * taper)
}

// snowBankBackProfile renders a softer, lower secondary noise layer that peeks out
// in cool ice-blue behind lower dips without flattening the uneven front contour.
func snowBankBackProfile(x, width, radius, density float32) float32 {
	edge := float64(min(x, width-x) - radius)
	if edge <= 0 || width <= 0 {
		return 0
	}
	taper := smoothstep(0, 18*float64(density), edge)
	u := float64(x / density)
	n := 0.15*snowValueNoise((u+19)/80, 0x4b19) +
		0.11*snowValueNoise((u+7)/30, 0x8d55) +
		0.05*snowValueNoise(u/13, 0x1c9b)
	ridge := min(0.78, max(0.16, 0.40+n))
	return float32(ridge * taper)
}

// The same normalized contour shapes the ridge and determines where falling flakes land.
func snowBankProfile(x, width, radius, density float32) float32 {
	return max(snowBankFrontProfile(x, width, radius, density), snowBankBackProfile(x, width, radius, density))
}

// Rasterize the dual-layer sculpted snowbank at backing scale with volumetric shading.
func winterSnowBank(key winterBankKey) *ui.Image {
	if key.width <= 0 || key.scale <= 0 || key.density <= 0 {
		return nil
	}
	w, h := int(math.Ceil(float64(key.width*key.scale))), int(math.Ceil(float64(maxSnowDepth*key.density*key.scale)))
	pixels := image.NewNRGBA(image.Rect(0, 0, w, h))
	pxScale := float64(key.scale * key.density)
	for px := 0; px < w; px++ {
		x := (float32(px) + 0.5) / key.scale
		xPrev := max(float32(0), x-1.5*key.density)
		xNext := min(key.width, x+1.5*key.density)
		frontDepth := float64(snowBankFrontProfile(x, key.width, key.radius, key.density)) * float64(h)
		backDepth := float64(snowBankBackProfile(x, key.width, key.radius, key.density)) * float64(h)
		slope := float64(snowBankFrontProfile(xNext, key.width, key.radius, key.density)-snowBankFrontProfile(xPrev, key.width, key.radius, key.density)) * 2.2
		lightBias := min(0.24, max(-0.22, -slope))

		for row := 0; row < h; row++ {
			hFromBase := float64(h - 1 - row)
			var dst color.NRGBA

			if backCov := min(1, max(0, backDepth-hFromBase)); backCov > 0 {
				tBack := min(1, max(0, (backDepth-hFromBase)/max(1, backDepth)))
				dst = color.NRGBA{
					R: clampByte(208 - 34*tBack),
					G: clampByte(225 - 27*tBack),
					B: clampByte(243 - 19*tBack),
					A: clampByte(255 * backCov * 0.93),
				}
			}

			if frontDist := frontDepth - hFromBase; frontDist > 0 {
				frontCov := min(1, frontDist)
				t := min(1, max(0, frontDist/max(1, frontDepth)))
				rim := math.Exp(-frontDist / max(1, 1.8*pxScale))
				// Deterministic powdery grain keeps large snow mounds from looking like flat plastic.
				hash := math.Sin(float64(px)*12.9898+float64(row)*78.233) * 43758.5453
				grain := (hash - math.Floor(hash) - 0.5) * 5.0

				fr := 250 - 76*math.Pow(t, 1.25) + 9*rim + 18*lightBias + grain
				fg := 253 - 52*math.Pow(t, 1.25) + 6*rim + 12*lightBias + grain
				fb := 255 - 26*math.Pow(t, 1.25) + 2*rim + 5*lightBias + grain

				// Subtle cool-slate rim keeps the snow contour crisp over light wallpapers.
				if edgeSpan := 1.1 * pxScale; frontDist < edgeSpan {
					edgeMix := (1 - frontDist/edgeSpan) * 0.12
					fr = fr*(1-edgeMix) + 128*edgeMix
					fg = fg*(1-edgeMix) + 158*edgeMix
					fb = fb*(1-edgeMix) + 190*edgeMix
				}

				dst = blendNRGBA(dst, fr, fg, fb, frontCov*0.97)
			}

			if dst.A > 0 {
				pixels.SetNRGBA(px, row, dst)
			}
		}
	}
	return freezeImage(pixels)
}

func smoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := min(1, max(0, (x-edge0)/(edge1-edge0)))
	return t * t * (3 - 2*t)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func blendNRGBA(dst color.NRGBA, r, g, b, a float64) color.NRGBA {
	sa := min(1, max(0, a))
	if sa <= 0 {
		return dst
	}
	da := float64(dst.A) / 255
	outA := sa + da*(1-sa)
	if outA <= 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		R: clampByte((r*sa + float64(dst.R)*da*(1-sa)) / outA),
		G: clampByte((g*sa + float64(dst.G)*da*(1-sa)) / outA),
		B: clampByte((b*sa + float64(dst.B)*da*(1-sa)) / outA),
		A: clampByte(outA * 255),
	}
}
