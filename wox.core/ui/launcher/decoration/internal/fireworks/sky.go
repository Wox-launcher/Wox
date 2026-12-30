// Package fireworks holds the shared atlas geometry and timing of celebration scenes.
package fireworks

import (
	"time"

	"wox/ui/launcher/decoration"
)

const (
	SparkSpriteSize  = 24
	SparkAlphaLevels = 32
	SaluteCooldown   = 30 * time.Minute
	saluteDuration   = 2100 * time.Millisecond

	MaxReflectionHeight    = 20 // Logical units for downward glass-edge reflection on the launcher top edge.
	MaxSkyReflectionHeight = 14 // Logical units for synchronized upward glow at the sky strip bottom.
	ReflectionSpriteW      = 64
	ReflectionSpriteH      = 16
	ReflectionAlphaLevels  = 32
)

type Star struct {
	XFrac, YFrac float64
	Phase, Speed float64
	Radius       float64
	Alpha        float64
	FourPoint    bool
}

// Salute keeps one scene's opening burst and cooldown across hide/show cycles.
type Salute struct {
	Active, HasShown bool
	Age, LastShown   time.Duration
}

// Advance counts visible frames during a salute and wall time between salutes.
func (s *Salute) Advance(frame decoration.Frame) bool {
	if frame.JustOpened && !s.Active && (!s.HasShown || frame.Elapsed-s.LastShown >= SaluteCooldown) {
		s.Active, s.Age = true, 0
	}
	if !s.Active {
		return false
	}
	s.Age += min(frame.VisibleDelta, 80*time.Millisecond)
	if s.Age >= saluteDuration {
		s.Active, s.HasShown, s.LastShown = false, true, frame.Elapsed
		return false
	}

	return true
}
