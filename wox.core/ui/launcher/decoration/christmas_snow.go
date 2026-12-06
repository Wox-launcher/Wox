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
	maxSnowDepth     = 12 // Logical units at the default launcher density.
	snowFillTime     = 10 * time.Minute
	flakeSpriteSize  = 16 // Source pixels; the destination follows the launcher's density.
	flakeAlphaLevels = 64
)

var christmasSnow = Definition{
	NameKey:          "i18n:ui_holiday_decoration_winter_snow",
	PeriodStartingIn: annualPeriod{From: monthDay{time.December, 1}, Through: monthDay{time.December, 25}}.startingIn,
	Height:           winterSnowHeight,
	New:              func() Effect { return newSnowfall() },
}

func init() { register(&christmasSnow) }

type snowfall struct {
	flakes  []winterFlake
	sprites *ui.Image
	bank    *ui.Image
	icicles *ui.Image
	bankKey winterBankKey
}

type winterFlake struct {
	x, phase, period, drift, radius, alpha float64
}

type winterBankKey struct {
	width, scale, density, radius float32
}

// Reuse one sprite sheet for the lifetime of the effect. Rasterizing translucent
// paths in the snow window alongside the launcher can corrupt rounded edges on macOS.
func newSnowfall() *snowfall {
	pixels := image.NewNRGBA(image.Rect(0, 0, flakeAlphaLevels*flakeSpriteSize, flakeSpriteSize))
	for y := 0; y < flakeSpriteSize; y++ {
		for x := 0; x < flakeSpriteSize; x++ {
			distance := math.Hypot(float64(x)+0.5-flakeSpriteSize/2, float64(y)+0.5-flakeSpriteSize/2)
			coverage := min(1, max(0, flakeSpriteSize/2+0.5-distance))
			for level := 0; level < flakeAlphaLevels; level++ {
				alpha := math.Round(255 * coverage * float64(level) / (flakeAlphaLevels - 1))
				pixels.SetNRGBA(level*flakeSpriteSize+x, y, color.NRGBA{R: 242, G: 248, B: 255, A: uint8(alpha)})
			}
		}
	}
	sprites, _ := ui.NewImage(pixels)
	s := &snowfall{sprites: sprites, flakes: make([]winterFlake, 64)}
	rng := rand.New(rand.NewPCG(11, 79))
	for i := range s.flakes {
		s.flakes[i] = winterFlake{
			x: rng.Float64(), phase: rng.Float64(), period: 3 + 3*rng.Float64(),
			drift: 2 + 4*rng.Float64(), radius: 0.55 + 0.9*rng.Float64(), alpha: 0.42 + 0.54*rng.Float64(),
		}
	}
	return s
}

// Draw advances deterministic trajectories from elapsed time. Resizing the
// available strip crops the sky from the top instead of speeding up the flakes.
func (s *snowfall) Draw(list *ui.DisplayList, frame Frame) FrameResult {
	width, height := frame.Size.Width, frame.Size.Height
	t := frame.Elapsed.Seconds()
	growth := float32(min(1, t/snowFillTime.Seconds()))
	bankHeight := maxSnowDepth * frame.Density * growth
	count := min(len(s.flakes), max(1, int(width/(24*frame.Density))))
	for _, f := range s.flakes[:count] {
		progress := math.Mod(f.phase+t/f.period, 1)
		r := float32(f.radius) * frame.Density
		y := height - float32((1-progress)*winterSnowHeight)*frame.Density - r
		if y+r < 0 {
			continue
		}
		x := float32(f.x)*width + float32(f.drift*math.Sin(2*math.Pi*(t/6+f.phase)))*frame.Density
		if y+r >= height-bankHeight*snowBankProfile(x, width, frame.CornerRadius, frame.Density) {
			continue
		}
		alpha := f.alpha * min(1, progress*5)
		level := float32(math.Round(alpha * (flakeAlphaLevels - 1)))
		list.DrawImageRegion(s.sprites, ui.Rect{X: level * flakeSpriteSize, Width: flakeSpriteSize, Height: flakeSpriteSize},
			ui.Rect{X: x - r, Y: y - r, Width: 2 * r, Height: 2 * r})
	}
	key := winterBankKey{width: width, scale: frame.Scale, density: frame.Density, radius: frame.CornerRadius}
	if s.bank == nil || key != s.bankKey {
		s.bank = winterSnowBank(key)
		s.icicles = winterIcicles(key)
		s.bankKey = key
	}
	if s.bank != nil {
		// Scale one full-depth silhouette upwards from the window edge. Growth
		// changes the draw rectangle without uploading another texture per frame.
		list.DrawImage(s.bank, ui.Rect{X: 0, Y: height - bankHeight, Width: width, Height: bankHeight})
	}
	result := FrameResult{Animate: true}
	if s.icicles != nil {
		// The snow surface animates continuously. Repaint the launcher only when
		// the longest tip has grown by a visible fraction of a backing pixel.
		fullHeight := maxIcicleLength * frame.Density
		height := fullHeight
		if growth < 1 {
			height = float32(math.Floor(float64(fullHeight*growth*frame.Scale*4))) / (frame.Scale * 4)
		}
		if height > 0 {
			result.Edge = LauncherEdge{Image: s.icicles, Size: ui.Size{Width: width, Height: height}}
		}
	}
	return result
}

// The same normalized contour shapes the ridge and determines where falling flakes land.
func snowBankProfile(x, width, radius, density float32) float32 {
	edge := min(x, width-x) - radius
	if edge <= 0 {
		return 0
	}
	u := float64(x / density)
	ridge := 0.72 + 0.14*math.Sin(u/19) + 0.09*math.Sin(u/6.8+1.3) + 0.05*math.Sin(u/3.5)
	return float32(ridge) * min(1, edge/(10*density))
}

// Rasterize the full bank at backing scale, including subpixel edge coverage.
func winterSnowBank(key winterBankKey) *ui.Image {
	if key.width <= 0 || key.scale <= 0 || key.density <= 0 {
		return nil
	}
	w, h := int(math.Ceil(float64(key.width*key.scale))), int(math.Ceil(float64(maxSnowDepth*key.density*key.scale)))
	pixels := image.NewNRGBA(image.Rect(0, 0, w, h))
	for px := 0; px < w; px++ {
		x := (float32(px) + 0.5) / key.scale
		depth := float64(snowBankProfile(x, key.width, key.radius, key.density)) * float64(h)
		for row := 0; row < h; row++ {
			coverage := min(1, max(0, depth-float64(h-1-row)))
			pixels.SetNRGBA(px, row, color.NRGBA{R: 231, G: 240, B: 250, A: uint8(coverage * 244)})
		}
	}
	bank, _ := ui.NewImage(pixels)
	return bank
}
