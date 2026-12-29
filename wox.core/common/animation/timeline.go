// Package animation defines the shared timeline wire format for views and theme triggers.
package animation

import (
	"fmt"
	"math"
	"slices"
)

// Curve describes interpolation into a destination keyframe.
type Curve string

const (
	Linear      Curve = "linear"
	EaseIn      Curve = "easeIn"
	EaseOut     Curve = "easeOut"
	EaseInOut   Curve = "easeInOut"
	EaseOutBack Curve = "easeOutBack"
	Step        Curve = "step"
)

func Curves() []Curve { return []Curve{"", Linear, EaseIn, EaseOut, EaseInOut, EaseOutBack, Step} }

// Cubic controls use x=1/3 and x=2/3 so the parameter is elapsed time.
// Native playback uses these exact ordinates without baking extra samples.
func (c Curve) Controls() (float32, float32, bool) {
	switch c {
	case EaseIn:
		return 0, 0, true
	case EaseOut:
		return 1, 1, true
	case EaseInOut:
		return 0, 1, true
	case EaseOutBack:
		return 1 + 1.70158/3, 1, true
	}
	return 0, 0, false
}

// Sample keeps the exact endpoint even for overshooting curves.
func (c Curve) Sample(t float32) float32 {
	if t <= 0 || t >= 1 {
		return t
	}
	if c == Step {
		return 0
	}
	a, b, ok := c.Controls()
	if !ok {
		return t
	}
	u := 1 - t
	return t * (3*u*(u*a+t*b) + t*t)
}

// MotionPoint combines a logical offset with a percentage of the view canvas.
type MotionPoint struct {
	X        float32 `json:"x,omitempty"`
	Y        float32 `json:"y,omitempty"`
	XPercent float32 `json:"xPercent,omitempty"`
	YPercent float32 `json:"yPercent,omitempty"`
}

// MotionPath interpolates waypoints in order. Paced progress measures
// distance along the resolved curve instead of counting segments.
type MotionPath struct {
	Points       []MotionPoint `json:"points"`
	Closed       bool          `json:"closed,omitempty"`
	Paced        bool          `json:"paced,omitempty"`
	OrientToPath bool          `json:"orientToPath,omitempty"`
}

// Keyframe contains paint-only channels; omitted channels hold their previous value.
type Keyframe struct {
	Curve             Curve    `json:"curve,omitempty"`
	At                int      `json:"at"`
	TranslateXPercent *float32 `json:"translateXPercent,omitempty"`
	TranslateYPercent *float32 `json:"translateYPercent,omitempty"`
	ScaleX            *float32 `json:"scaleX,omitempty"`
	ScaleY            *float32 `json:"scaleY,omitempty"`
	FlipX             *bool    `json:"flipX,omitempty"`
	FlipY             *bool    `json:"flipY,omitempty"`
	Progress          *float32 `json:"progress,omitempty"`
	PathProgress      *float32 `json:"pathProgress,omitempty"`
	TranslateX        *float32 `json:"translateX,omitempty"`
	TranslateY        *float32 `json:"translateY,omitempty"`
	Scale             *float32 `json:"scale,omitempty"`
	Rotate            *float32 `json:"rotate,omitempty"`
	Opacity           *float32 `json:"opacity,omitempty"`
}

// Timeline plays native keyframes in milliseconds, independently of producer updates.
type Timeline struct {
	PlaybackID string      `json:"playbackId,omitempty"`
	Duration   int         `json:"duration"`
	Elapsed    int         `json:"elapsed,omitempty"`
	Loop       bool        `json:"loop,omitempty"`
	Paused     bool        `json:"paused,omitempty"`
	MotionPath *MotionPath `json:"motionPath,omitempty"`
	Keyframes  []Keyframe  `json:"keyframes"`
}

// Validate limits work and rejects ambiguous keyframe times or nonfinite paint values.
func (t *Timeline) Validate(morph bool) error {
	if t == nil {
		return nil
	}

	if t.Duration < 1 || t.Duration > 600000 || t.Elapsed < 0 || t.Elapsed > 86400000 || len(t.PlaybackID) > 256 {
		return fmt.Errorf("invalid timeline duration, elapsed or playbackId")
	}
	if len(t.Keyframes) < 2 || len(t.Keyframes) > 256 || t.Keyframes[0].At != 0 || t.Keyframes[len(t.Keyframes)-1].At != t.Duration {
		return fmt.Errorf("timeline needs 2..256 keyframes from 0 to duration")
	}
	if path := t.MotionPath; path != nil {
		if len(path.Points) < 2 || len(path.Points) > 64 || path.Closed && len(path.Points) < 3 {
			return fmt.Errorf("motionPath needs 2..64 points, at least 3 when closed")
		}
		for _, p := range path.Points {
			for _, v := range []float32{p.X, p.Y, p.XPercent, p.YPercent} {
				if math.IsNaN(float64(v)) || v < -16384 || v > 16384 {
					return fmt.Errorf("invalid motionPath coordinate")
				}
			}
		}
	}
	hasPathProgress := false
	for i, k := range t.Keyframes {
		if !slices.Contains(Curves(), k.Curve) {
			return fmt.Errorf("invalid timeline keyframe %d curve %q", i, k.Curve)
		}
		if i > 0 && k.At <= t.Keyframes[i-1].At {
			return fmt.Errorf("timeline keyframes must be strictly ordered")
		}
		for _, v := range []*float32{k.TranslateX, k.TranslateY, k.TranslateXPercent, k.TranslateYPercent, k.ScaleX, k.ScaleY, k.Scale, k.Rotate, k.Opacity, k.Progress, k.PathProgress} {
			if v != nil && (math.IsNaN(float64(*v)) || math.IsInf(float64(*v), 0) || *v < -16384 || *v > 16384) {
				return fmt.Errorf("invalid timeline channel")
			}
		}
		if k.PathProgress != nil {
			if t.MotionPath == nil || *k.PathProgress < 0 || *k.PathProgress > 1 {
				return fmt.Errorf("pathProgress requires motionPath and a value between 0 and 1")
			}
			hasPathProgress = true
		}
		if k.Progress != nil && (!morph || *k.Progress < 0 || *k.Progress > 1) {
			return fmt.Errorf("timeline progress requires morph-path or path-deform and a value between 0 and 1")
		}
		for _, scale := range []*float32{k.Scale, k.ScaleX, k.ScaleY} {
			if scale != nil && (*scale < 0 || *scale > 100) {
				return fmt.Errorf("invalid timeline scale")
			}
		}
		if k.Opacity != nil && (*k.Opacity < 0 || *k.Opacity > 1) {
			return fmt.Errorf("invalid timeline opacity")
		}
	}
	if t.MotionPath != nil && !hasPathProgress {
		return fmt.Errorf("motionPath requires a pathProgress keyframe")
	}
	return nil
}
