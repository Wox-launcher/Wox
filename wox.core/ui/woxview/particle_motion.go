package woxview

import (
	"math"
	"time"

	"wox/common/animation"
	ui "wox/ui/runtime"
)

// DriftParticle follows a repeating vertical path. Phase is a fraction of
// one cycle, Sway and Radius are logical units, and Spin is turns per second.
type DriftParticle struct {
	X, Phase, Period, Sway, Spin, Radius, Opacity float64
}

// DriftField selects consecutive atlas variants and applies a common breeze.
// Periods are seconds, frequencies are Hz, and fade lengths are cycle fractions.
type DriftField struct {
	Particles                          []DriftParticle
	First, Frames                      int
	Height, Margin, Width              float32
	Frequency, Travel, FadeIn, FadeOut float64
}

// DriftingParticles animates a field independently of the host update rate.
// An optional gain supplies a live envelope without rebuilding the field.
func DriftingParticles(atlas ParticleAtlas, field DriftField, gain func() float64) *Node {
	return SampledParticles(atlas, func(at time.Duration, emit *ParticleEmitter) {
		opacity := 1.0
		if gain != nil {
			opacity = gain()
		}
		t := at.Seconds()
		for _, p := range field.Particles {
			if p.Period <= 0 {
				continue
			}
			progress := p.Phase + t/p.Period
			progress -= math.Floor(progress)
			x := float32(p.X + p.Sway*math.Sin(2*math.Pi*(t*field.Frequency+p.Phase)) + progress*field.Travel)
			if field.Width > 2*field.Margin {
				x = min(field.Width-field.Margin, max(field.Margin, x))
			}
			fade := 1.0
			if field.FadeIn > 0 {
				fade = min(fade, progress/field.FadeIn)
			}
			if field.FadeOut > 0 {
				fade = min(fade, (1-progress)/field.FadeOut)
			}
			fade = fade * fade * (3 - 2*fade)
			frames := max(1, field.Frames)
			variant := int(math.Floor((t*p.Spin+p.Phase)*float64(frames))) % frames
			if variant < 0 {
				variant += frames
			}
			emit.Emit(field.First+variant, x, float32(progress)*field.Height, float32(p.Radius), opacity*p.Opacity*fade)
		}
	})
}

// TrailPoint specifies the appearance of one sample, starting at the head.
type TrailPoint struct {
	Variant int
	Radius  float32
	Opacity float64
}

// ParticlePath applies a timeline curve to travel and an independent quadratic
// displacement to Y. All distances are in logical canvas units.
type ParticlePath struct {
	Origin, Travel ui.Point
	Gravity        float32
	Curve          animation.Curve
}

// Trail samples the same path at successively earlier fractions of its duration.
func (e *ParticleEmitter) Trail(path ParticlePath, progress, spacing float64, points []TrailPoint) {
	for i, p := range points {
		age := min(1, max(0, progress-float64(i)*spacing))
		u := path.Curve.Sample(float32(age))
		x := path.Origin.X + path.Travel.X*u
		y := path.Origin.Y + path.Travel.Y*u + path.Gravity*float32(age*age)
		e.Emit(p.Variant, x, y, p.Radius, p.Opacity)
	}
}
