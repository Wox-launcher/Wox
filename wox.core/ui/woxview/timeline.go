package woxview

import (
	"fmt"
	"time"

	"wox/common/animation"
	"wox/ui/launcher/component"
	"wox/ui/widget"
)

// Share the wire model with theme triggers without importing the UI into common.
type TimelineKeyframe = animation.Keyframe
type Timeline animation.Timeline

func (t *Timeline) validate(kind NodeType) error {
	if t != nil && kind == NodeSpan {
		return fmt.Errorf("timeline is not supported on span")
	}
	return (*animation.Timeline)(t).Validate(kind == NodeMorphPath)
}

// applyFrame overlays only authored channels, preserving unrelated styles and layout.
func applyFrame(k TimelineKeyframe, s Style) Style {
	if k.TranslateX != nil {
		s.TranslateX = Offset{Value: *k.TranslateX}
	}
	if k.TranslateY != nil {
		s.TranslateY = Offset{Value: *k.TranslateY}
	}
	if k.ScaleX != nil {
		s.ScaleX = k.ScaleX
	}
	if k.ScaleY != nil {
		s.ScaleY = k.ScaleY
	}
	if k.FlipX != nil {
		s.FlipX = *k.FlipX
	}
	if k.FlipY != nil {
		s.FlipY = *k.FlipY
	}
	if k.TranslateXPercent != nil {
		s.TranslateXPercent = *k.TranslateXPercent
	}
	if k.TranslateYPercent != nil {
		s.TranslateYPercent = *k.TranslateYPercent
	}
	if k.Scale != nil {
		s.Scale = k.Scale
	}
	if k.Rotate != nil {
		s.Rotate = *k.Rotate
	}
	if k.Opacity != nil {
		s.Opacity = k.Opacity
	}
	return s
}

// sample interpolates a path without modifying the immutable document.
func (t *Timeline) sample(node *Node, base Style, elapsed int) *Node {
	morph, isMorph := node.Props.(*MorphPathProps)
	var shape float32
	if isMorph {
		shape = morph.Progress
	}
	style, shape := t.interpolate(base, shape, elapsed)
	result := nodeWithStyle(node, style)
	if isMorph {
		result.Props.(*MorphPathProps).Progress = shape
	}
	return result
}

// Paint-only scenes can consume the interpolated channels without cloning
// node props, children or path geometry on each frame.
func (t *Timeline) interpolate(base Style, shape float32, elapsed int) (Style, float32) {
	if first := t.Keyframes[0].Progress; first != nil {
		shape = *first
	}
	previous := applyFrame(t.Keyframes[0], base)
	for i := 1; i < len(t.Keyframes); i++ {
		a, z := t.Keyframes[i-1], t.Keyframes[i]
		next := applyFrame(z, previous)
		if elapsed <= z.At {
			progress := min(float32(1), max(float32(0), float32(elapsed-a.At)/float32(z.At-a.At)))
			progress = z.Curve.Sample(progress)
			mix := func(a, z float32) float32 { return a + (z-a)*progress }
			previous.TranslateX = Offset{Value: mix(previous.TranslateX.Value, next.TranslateX.Value)}
			previous.TranslateY = Offset{Value: mix(previous.TranslateY.Value, next.TranslateY.Value)}
			previous.Rotate = mix(previous.Rotate, next.Rotate)
			previous.TranslateXPercent = mix(previous.TranslateXPercent, next.TranslateXPercent)
			previous.TranslateYPercent = mix(previous.TranslateYPercent, next.TranslateYPercent)
			// Mirroring is a step at the authored time, including the final frame.
			if elapsed == z.At {
				previous.FlipX, previous.FlipY = next.FlipX, next.FlipY
			}
			factor := func(a, b *float32) *float32 {
				if a == b {
					return a
				}
				v := mix(unit(a), unit(b))
				// Preserve signed base scales, including a mirror authored on Style.
				if progress > 1 && unit(a) >= 0 && unit(b) >= 0 {
					v = max(0, v)
				}
				return &v
			}
			previous.Scale = factor(previous.Scale, next.Scale)
			previous.ScaleX = factor(previous.ScaleX, next.ScaleX)
			previous.ScaleY = factor(previous.ScaleY, next.ScaleY)
			previous.Opacity = factor(previous.Opacity, next.Opacity)
			if previous.Opacity != nil && *previous.Opacity > 1 {
				one := float32(1)
				previous.Opacity = &one
			}
			if z.Progress != nil {
				shape = min(1, max(0, mix(shape, *z.Progress)))
			}
			break
		}
		if z.Progress != nil {
			shape = *z.Progress
		}
		previous = next
	}
	return previous, shape
}

// timelineStyle shares one host clock with sprite clips, transitions and presence.
func (b *builder) timelineStyle(node *Node, style Style, t *Timeline, id string, build func(*Node, Style) widget.Widget) widget.Widget {
	if t == nil {
		return build(node, style)
	}
	style.TranslateX = Offset{Value: style.TranslateX.resolve(b.theme())}
	style.TranslateY = Offset{Value: style.TranslateY.resolve(b.theme())}
	return widget.TimelineAnimation{Key: widget.Key(fmt.Sprintf("%p/%s/timeline", b.view, id)), PlaybackID: t.PlaybackID, Duration: time.Duration(t.Duration) * time.Millisecond, Elapsed: time.Duration(t.Elapsed) * time.Millisecond, Loop: t.Loop, Paused: t.Paused,
		Builder: func(elapsed time.Duration) widget.Widget {
			current := t.sample(node, style, int(elapsed/time.Millisecond))
			return build(current, styleOf(current))
		},
	}
}

// Relative translations and rotations add, opacity and scales multiply,
// and two reflections on the same axis cancel each other.
func (a NodeAnimation) apply(s Style, theme component.ControlTheme) Style {
	delta, _ := a.Timeline.interpolate(Style{}, 0, a.Elapsed)
	s.TranslateX = Offset{Value: s.TranslateX.resolve(theme) + delta.TranslateX.Value}
	s.TranslateY = Offset{Value: s.TranslateY.resolve(theme) + delta.TranslateY.Value}
	s.TranslateXPercent += delta.TranslateXPercent
	s.TranslateYPercent += delta.TranslateYPercent
	s.Rotate += delta.Rotate
	s.FlipX = s.FlipX != delta.FlipX
	s.FlipY = s.FlipY != delta.FlipY
	multiply := func(base, factor *float32) *float32 {
		if factor == nil {
			return base
		}
		result := unit(base) * (*factor)
		return &result
	}
	s.Scale = multiply(s.Scale, delta.Scale)
	s.ScaleX = multiply(s.ScaleX, delta.ScaleX)
	s.ScaleY = multiply(s.ScaleY, delta.ScaleY)
	s.Opacity = multiply(s.Opacity, delta.Opacity)
	return s
}
