package christmas

import (
	"context"
	"image"
	"image/color"
	"math"
	"time"

	"wox/common/animation"
	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/internal/art"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
	"wox/util"
)

const (
	winterSnowHeight = 90
	maxSnowDepth     = 18 // Logical units at the default launcher density.
	snowDepthSteps   = 8  // Cached heights per backing pixel.
	snowFillTime     = 10 * time.Minute
)

var Definition = decoration.Definition{
	ID:               "winter_snow",
	NameKey:          "i18n:ui_holiday_decoration_winter_snow",
	PeriodStartingIn: decoration.Annual(time.December, 1, time.December, 25),
	Height:           winterSnowHeight,
	New:              func() decoration.Scene { return newSnowfall() },
}

type snowfall struct {
	artwork   *decoration.Artwork
	sky       skyKey
	edge      decoration.LauncherEdge
	bank      *ui.Image
	bankFrame *ui.Image
	bankDepth int
	icicles   *ui.Image
	tip       *iceTip
	fall      icicleFall
	bankKey   winterBankKey
}

// Only geometry, the quantized ridge and accessibility settings affect the tree.
// WoxView samples particle positions and horizontal motion between changes.
type skyKey struct {
	size           ui.Size
	scale, density float32
	ridge          *ui.Image
	reduced        bool
}

type winterBankKey struct {
	width, scale, density, radius float32
}

func newSnowfall() *snowfall { return &snowfall{} }

// Compile binds both documents once. A screen or pose change replaces only
// the affected document, keeping the theme's playback and clocks mounted.
func (s *snowfall) Compile() (*decoration.Artwork, error) {
	if s.artwork == nil {
		a, err := decoration.Compile(&woxview.Node{Type: woxview.NodeStack}, &woxview.Node{Type: woxview.NodeStack})
		if err != nil {
			return nil, err
		}
		s.artwork = a
	}
	return s.artwork, nil
}

// ReleaseImages preserves the fall and regrowth cycle across hidden intervals.
func (s *snowfall) ReleaseImages() {
	if s.artwork != nil {
		// Release the node references too. The same documents can be remounted.
		s.artwork.Outer.Replace(&woxview.Node{Type: woxview.NodeStack})
		s.artwork.Foreground.Replace(&woxview.Node{Type: woxview.NodeStack})
	}
	s.sky, s.edge = skyKey{}, decoration.LauncherEdge{}
	s.bank, s.icicles, s.tip = nil, nil, nil
	s.bankFrame, s.bankDepth = nil, 0
}

// NeedsPrepare also covers the icicles cut from the same viewport geometry.
func (s *snowfall) NeedsPrepare(req decoration.PrepareRequest) bool {
	if req.Width <= 0 || req.Scale <= 0 || req.Density <= 0 {
		return false
	}
	key := winterBankKey{width: req.Width, scale: req.Scale, density: req.Density, radius: req.CornerRadius}
	return s.bank == nil || s.bankKey != key
}

// Prepare rasterizes the snowbank and icicles off the UI thread.
func (s *snowfall) Prepare(req decoration.PrepareRequest) func() {
	key := winterBankKey{width: req.Width, scale: req.Scale, density: req.Density, radius: req.CornerRadius}
	bank := winterSnowBank(key)
	icicles, tip := winterIcicles(key)
	return func() {
		if s.bank == nil || s.bankKey != key {
			s.bank = bank
			s.bankFrame, s.bankDepth = nil, 0
			s.icicles, s.tip = icicles, tip
			s.bankKey = key
		}
	}
}

// The three fields have independent particle seeds, fall speeds and wind cycles.
// Their densities are per 10,000 logical square units. A clipped strip therefore
// shows fewer flakes without compressing their trajectories.
func (k skyKey) node() *woxview.Node {
	root := &woxview.Node{Type: woxview.NodeStack}
	scale := float64(k.density)
	for _, layer := range [...]struct {
		name                   string
		seed                   int64
		limit                  int
		count, diameter, speed float64
		wind                   float32
		cycle                  int
		color                  woxview.ColorValue
	}{
		{"far", 11, 36, 3.1, 1.6, 10.5, 2.4, 5500, "#edf5ff59"},
		{"middle", 79, 32, 2.8, 2.9, 17, 4, 4300, "#eff6ffac"},
		{"near", 103, 12, 1, 4.5, 25, 6, 3600, "#f0f7ff6d"},
	} {
		density := layer.count / (scale * scale)
		thickness := layer.diameter * scale
		wind := layer.wind * k.density
		wave := &woxview.Timeline{Duration: layer.cycle, Loop: true, Paused: k.reduced, Keyframes: []woxview.TimelineKeyframe{
			{At: 0, TranslateX: new(-wind)},
			{At: layer.cycle / 2, TranslateX: &wind, Curve: animation.EaseInOut},
			{At: layer.cycle, TranslateX: new(-wind), Curve: animation.EaseInOut},
		}}
		field := &woxview.ParticlesProps{
			Shape: woxview.ParticlePoint, Seed: layer.seed, MaxCount: &layer.limit, Density: &density, Thickness: &thickness,
			Variation: .32, Color: woxview.Color{Value: layer.color}, Paused: k.reduced,
			Velocity: woxview.ParticleVelocity{X: layer.speed * .11 * scale, Y: layer.speed * scale},
		}
		field.Timeline = wave
		root.Children = append(root.Children, &woxview.Node{Key: layer.name, Type: woxview.NodeParticles, Props: field})
	}
	if k.ridge != nil {
		root.Children = append(root.Children, k.ridgeNode())
	}
	return root
}

// Anchor the ridge at the bottom even when only a strip fits above the launcher.
func (k skyKey) ridgeNode() *woxview.Node {
	return imageNode("ridge", k.ridge, woxview.Style{
		Width:  woxview.Size{Value: k.size.Width},
		Height: woxview.Size{Value: float32(k.ridge.Height) / k.scale},
		Bottom: &woxview.Size{},
	})
}

// Memory images use the same fit, anchoring and transforms as packaged theme images.
func imageNode(key string, image *ui.Image, style woxview.Style) *woxview.Node {
	return &woxview.Node{Key: key, Type: woxview.NodeImage, Props: &woxview.ImageProps{
		Source: woxview.MemoryImage(image), Fit: woxview.ImageFitFill, Styled: woxview.Styled{Style: style},
	}}
}

// Update owns accumulation and visible-only events. The theme clock drives the sky.
func (s *snowfall) Update(frame decoration.Frame) decoration.LauncherEdge {
	width := frame.Size.Width
	if width <= 0 || frame.Size.Height <= 0 || frame.Scale <= 0 || frame.Density <= 0 {
		return decoration.LauncherEdge{}
	}
	growth := float32(min(1, max(0, frame.Elapsed.Seconds()/snowFillTime.Seconds())))
	if frame.ReducedMotion {
		growth = 1
	}
	bankHeight := maxSnowDepth * frame.Density * growth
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
	}
	if s.artwork != nil {
		key := skyKey{frame.Size, frame.Scale, frame.Density, s.bankFrame, frame.ReducedMotion}
		if s.sky != key {
			if err := s.artwork.Outer.Replace(key.node()); err != nil {
				util.GetLogger().Warn(context.Background(), "compile winter sky: "+err.Error())
			} else {
				s.sky = key
			}
		}
	}
	var result decoration.LauncherEdge
	if s.icicles != nil {
		// The snow surface animates continuously. Repaint the launcher only when
		// the longest tip has grown by a visible fraction of a backing pixel.
		fullHeight := maxIcicleLength * frame.Density
		edgeHeight := fullHeight
		if growth < 1 {
			edgeHeight = float32(math.Floor(float64(fullHeight*growth*frame.Scale*4))) / (frame.Scale * 4)
		}
		if edgeHeight > 0 {
			result = decoration.LauncherEdge{Image: s.icicles, Size: ui.Size{Width: width, Height: edgeHeight}}
			if frame.ReducedMotion {
				if s.tip != nil {
					result.Detail = s.tip
				}
			} else {
				result.Detail = s.icicleDetail(frame, edgeHeight/fullHeight)
			}
		}
	}
	if s.artwork != nil && s.edge != result {
		if err := s.updateForeground(result); err != nil {
			util.GetLogger().Warn(context.Background(), "compile winter foreground: "+err.Error())
		} else {
			s.edge = result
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
	return art.FreezeTransientImage(dst)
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
	taper := art.Smoothstep(0, 16*float64(density), edge)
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
	taper := art.Smoothstep(0, 18*float64(density), edge)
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
					R: art.ClampByte(208 - 34*tBack),
					G: art.ClampByte(225 - 27*tBack),
					B: art.ClampByte(243 - 19*tBack),
					A: art.ClampByte(255 * backCov * 0.93),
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
	return art.FreezeImage(pixels)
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
		R: art.ClampByte((r*sa + float64(dst.R)*da*(1-sa)) / outA),
		G: art.ClampByte((g*sa + float64(dst.G)*da*(1-sa)) / outA),
		B: art.ClampByte((b*sa + float64(dst.B)*da*(1-sa)) / outA),
		A: art.ClampByte(outA * 255),
	}
}
