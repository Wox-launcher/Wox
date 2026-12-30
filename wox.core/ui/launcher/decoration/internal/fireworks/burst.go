package fireworks

import (
	"math"

	"wox/common/animation"
	"wox/ui/launcher/decoration/internal/art"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

type Style uint8

const (
	Ring Style = iota
	Willow
	DoubleRing
	Stardust
)

// Palette maps a celebration's own atlas rows and logical radii to the
// shared ascent, bloom and trail choreography.
type Palette[K ~int] struct {
	Gold, White, Accent, Star                                      K
	GoldBloom, WhiteBloom, AccentBloom                             K
	RocketRadius, RocketTaper, Radius, Taper, InnerRadius, Gravity float32
}

// Rocket tapers the ascent from a hot tip to a fading trail.
func (p Palette[K]) Rocket(emit *woxview.ParticleEmitter, x, startY, endY float32, progress float64, density float32, kind K, intensity float64) {
	if emit == nil {
		return
	}
	ease := 1 - math.Pow(1-progress, 2.2)
	headY := startY + (endY-startY)*float32(ease)
	if headY < -8*density {
		return
	}
	fade := art.Smoothstep(0, 0.12, progress) * art.Smoothstep(1, 0.85, progress) * intensity
	for i := 0; i < 8; i++ {
		tp := max(0, progress-float64(i)*0.032)
		tEase := 1 - math.Pow(1-tp, 2.2)
		ty := startY + (endY-startY)*float32(tEase)
		r := (p.RocketRadius - float32(i)*p.RocketTaper) * density
		a := (0.95 - float32(i)*0.11) * float32(fade)
		k := kind
		if i == 0 {
			k = p.White
		}
		emit.Emit(int(k), x, ty, r, float64(a))
	}
}

// Burst selects the palette and light envelope. WoxView samples the motion
// curve and gravity for each point in the trail.
func (p Palette[K]) Burst(emit *woxview.ParticleEmitter, cx, cy float32, progress float64, density, maxSpread float32, rays int, primary, secondary K, seed uint64, intensity float64, style Style) {
	if emit == nil {
		return
	}
	u := 1 - progress
	expand := 1 - u*u*u
	droop := float32(progress*progress) * p.Gravity * density
	alpha := art.Smoothstep(0, 0.05, progress) * (1 - art.Smoothstep(0.42, 1, progress)) * intensity

	bloomKind := p.GoldBloom
	switch primary {
	case p.Accent:
		bloomKind = p.AccentBloom
	case p.White:
		bloomKind = p.WhiteBloom
	}
	bloomAlpha := art.Smoothstep(0, 0.12, progress) * (1 - art.Smoothstep(0.32, 0.92, progress)) * 0.65 * intensity
	emit.Emit(int(bloomKind), cx, cy, maxSpread*1.35*float32(0.55+0.45*expand), bloomAlpha)

	if progress < 0.24 {
		flash := (1 - progress/0.24) * intensity
		emit.Emit(int(p.Star), cx, cy, (12+8*float32(progress))*density, 0.92*flash)
	}

	droopScale := p.Gravity
	if style == Willow {
		droopScale = 29
	}
	var trail [6]woxview.TrailPoint
	for k := range trail {
		trail[k].Radius = (p.Radius - float32(k)*p.Taper) * density * float32(1-0.25*progress)
	}

	invRays := 2 * math.Pi / float64(rays)
	for i := 0; i < rays; i++ {
		angle := float64(i)*invRays + (art.Noise(int64(i), seed)-0.5)*0.20
		speed := 0.78 + 0.34*art.Noise(int64(i), seed^0x33aa)
		cosA, sinA := math.Cos(angle), math.Sin(angle)
		spreadSpeed := float64(maxSpread) * speed

		twinkle := 1.0
		if style == Stardust && progress > 0.35 {
			twinkle = 0.30 + 0.70*math.Abs(math.Sin(progress*32+float64(i)*2.3))
		} else if progress > 0.55 {
			twinkle = 0.50 + 0.50*math.Sin(progress*26+float64(i)*1.9)
		}
		rayAlpha := alpha * twinkle

		for k := range trail {
			kind := primary
			if style == Willow {
				if k < 2 {
					kind = p.White
				} else {
					kind = p.Gold
				}
			} else if k == 0 && progress < 0.45 {
				kind = p.White
			} else if (style == Stardust && k <= 1 && i%2 == 0 && progress > 0.32) || (k == 0 && i%4 == 0 && progress < 0.72) {
				kind = p.Star
			}
			trail[k].Variant = int(kind)
			trail[k].Opacity = rayAlpha * (1 - 0.15*float64(k))
		}
		emit.Trail(woxview.ParticlePath{
			Origin:  ui.Point{X: cx, Y: cy},
			Travel:  ui.Point{X: float32(cosA * spreadSpeed), Y: float32(sinA * spreadSpeed)},
			Gravity: droopScale * density, Curve: animation.EaseOut,
		}, progress, 0.032, trail[:])

		if style != Ring && (style == Willow || progress > 0.32) && i%3 == 0 {
			emberStart := 0.32
			if style == Willow {
				emberStart = 0.16
			}
			emberP := max(0, (progress-emberStart)/(1-emberStart))
			ex := cx + float32(cosA*spreadSpeed*0.92)
			ey := cy + float32(sinA*spreadSpeed*0.92) + droop + float32(emberP*emberP)*droopScale*0.65*density
			if ey >= -4*density {
				emit.Emit(int(secondary), ex, ey, 1.55*density, alpha*(1-emberP)*0.72)
			}
		}

		if i%2 == 0 {
			innerExp := expand
			if style == DoubleRing {
				ip := max(0, (progress-0.14)/0.86)
				iku := 1 - ip
				innerExp = 1 - iku*iku*iku
			}
			innerDist := spreadSpeed * 0.48 * innerExp
			ix := cx + float32(cosA*innerDist)
			iy := cy + float32(sinA*innerDist) + droop*0.60
			if iy >= -6*density {
				emit.Emit(int(secondary), ix, iy, p.InnerRadius*density, alpha*0.85)
			}
		}
	}
}
