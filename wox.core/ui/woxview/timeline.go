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
	return (*animation.Timeline)(t).Validate(kind == NodeMorphPath || kind == NodePathDeform)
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

// Both shape types expose the same timeline channel. Keep the track and
// progress on the node so sampled copies can update their own progress.
func animatedPath(node *Node) (*Styled, *morphTrack, *float32) {
	switch p := node.Props.(type) {
	case *MorphPathProps:
		return &p.Styled, &p.morphTrack, &p.Progress
	case *PathDeformProps:
		return &p.Styled, &p.spine, &p.Progress
	}
	return nil, nil, nil
}

func shapeProgress(node *Node) *float32 {
	_, _, progress := animatedPath(node)
	return progress
}

// sample interpolates a path without modifying the immutable document.
func (t *Timeline) sample(node *Node, base Style, elapsed int, path *motionCurve) *Node {
	geometry := shapeProgress(node)
	var shape float32
	if geometry != nil {
		shape = *geometry
	}
	style, shape := t.interpolateInto(base, shape, elapsed, nil, path)
	result := nodeWithStyle(node, style)
	if geometry != nil {
		*shapeProgress(result) = shape
	}
	return result
}

// Style uses pointers to distinguish omitted factors from explicit zero.
// Paint-only callers can keep the interpolated values on their own stack.
type timelineFactors struct {
	scale, scaleX, scaleY, opacity float32
}

func (t *Timeline) interpolate(base Style, shape float32, elapsed int) (Style, float32) {
	return t.interpolateInto(base, shape, elapsed, nil, t.resolvePath(0, 0))
}

// The returned style borrows out only for channels that need interpolation.
func (t *Timeline) interpolateInto(base Style, shape float32, elapsed int, out *timelineFactors, path *motionCurve) (Style, float32) {
	previous, shape, distance := t.channels(base, shape, elapsed, out)
	if path != nil {
		path.apply(&previous, distance)
	}
	return previous, shape
}

// Keep authored rotation separate from the tangent until the compositor
// has unwrapped its angle. The host can apply the tangent directly.
func (t *Timeline) channels(base Style, shape float32, elapsed int, out *timelineFactors) (Style, float32, float32) {
	if first := t.Keyframes[0].Progress; first != nil {
		shape = *first
	}
	var distance float32
	if first := t.Keyframes[0].PathProgress; first != nil {
		distance = *first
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
			factor := func(a, b, dst *float32) *float32 {
				if a == b {
					return a
				}
				v := mix(unit(a), unit(b))
				// Preserve signed base scales, including a mirror authored on Style.
				if progress > 1 && unit(a) >= 0 && unit(b) >= 0 {
					v = max(0, v)
				}
				*dst = v
				return dst
			}
			// A translation or path-only keyframe inherits all four factors.
			if z.Scale != nil || z.ScaleX != nil || z.ScaleY != nil || z.Opacity != nil || unit(previous.Opacity) > 1 {
				if out == nil {
					out = new(timelineFactors)
				}
				previous.Scale = factor(previous.Scale, next.Scale, &out.scale)
				previous.ScaleX = factor(previous.ScaleX, next.ScaleX, &out.scaleX)
				previous.ScaleY = factor(previous.ScaleY, next.ScaleY, &out.scaleY)
				previous.Opacity = factor(previous.Opacity, next.Opacity, &out.opacity)
				if unit(previous.Opacity) > 1 {
					out.opacity = 1
					previous.Opacity = &out.opacity
				}
			}
			if z.PathProgress != nil {
				distance = min(1, max(0, mix(distance, *z.PathProgress)))
			}
			if z.Progress != nil {
				shape = min(1, max(0, mix(shape, *z.Progress)))
			}
			break
		}
		if z.Progress != nil {
			shape = *z.Progress
		}
		if z.PathProgress != nil {
			distance = *z.PathProgress
		}
		previous = next
	}
	return previous, shape, distance
}

// Resolve token offsets before mixing them with numeric keyframes.
func (s Style) timelineBase(theme component.ControlTheme) Style {
	s.TranslateX = Offset{Value: s.TranslateX.resolve(theme)}
	s.TranslateY = Offset{Value: s.TranslateY.resolve(theme)}
	return s
}

// A sampled outline is a leaf. Interpolate its paint inputs directly
// without copying the builder and cloning all props for every pose.
func (b *builder) sampleMorph(p *MorphPathProps, a NodeAnimation) widget.Widget {
	style, value := p.Style, p.Progress
	if t := p.Timeline; t != nil {
		style, value = t.interpolateInto(style.timelineBase(b.theme()), value, int(b.sampling.timeline(t)/time.Millisecond), nil, t.resolvePath(b.props.Width, b.props.Height))
	}
	if a.Timeline != nil {
		style = a.apply(style, b.props)
	}
	content := b.filledPath(style, p.Keyframes[0].Path, p.digest, p, min(1, max(0, value)))
	return b.decoratePaint(style, content)
}

// timelineStyle shares one host clock with sprite clips, transitions and presence.
func (b *builder) timelineStyle(node *Node, style Style, t *Timeline, id string, build func(*Node, Style) widget.Widget) widget.Widget {
	if t == nil {
		return build(node, style)
	}
	style = style.timelineBase(b.theme())
	path := t.resolvePath(b.props.Width, b.props.Height)
	return widget.TimelineAnimation{Key: widget.Key(fmt.Sprintf("%p/%s/timeline", b.view, id)), PlaybackID: t.PlaybackID, Duration: time.Duration(t.Duration) * time.Millisecond, Elapsed: time.Duration(t.Elapsed) * time.Millisecond, Loop: t.Loop, Paused: t.Paused,
		Builder: func(elapsed time.Duration) widget.Widget {
			current := t.sample(node, style, int(elapsed/time.Millisecond), path)
			return build(current, styleOf(current))
		},
	}
}

// Relative translations and rotations add, opacity and scales multiply,
// and two reflections on the same axis cancel each other.
func (a NodeAnimation) apply(s Style, props BuildProps) Style {
	return a.applyInto(s, props.Theme, nil, a.Timeline.resolvePath(props.Width, props.Height))
}

// The transient pose and the base style can both supply the same factor.
func (a NodeAnimation) applyInto(s Style, theme component.ControlTheme, out *timelineFactors, path *motionCurve) Style {
	var factors timelineFactors
	delta, _ := a.Timeline.interpolateInto(Style{}, 0, a.Elapsed, &factors, path)
	s.TranslateX = Offset{Value: s.TranslateX.resolve(theme) + delta.TranslateX.Value}
	s.TranslateY = Offset{Value: s.TranslateY.resolve(theme) + delta.TranslateY.Value}
	s.TranslateXPercent += delta.TranslateXPercent
	s.TranslateYPercent += delta.TranslateYPercent
	s.Rotate += delta.Rotate
	s.FlipX = s.FlipX != delta.FlipX
	s.FlipY = s.FlipY != delta.FlipY
	if delta.Scale == nil && delta.ScaleX == nil && delta.ScaleY == nil && delta.Opacity == nil {
		return s
	}
	if out == nil {
		out = new(timelineFactors)
	}
	multiply := func(base, factor, dst *float32) *float32 {
		if factor == nil {
			return base
		}
		*dst = unit(base) * (*factor)
		return dst
	}
	s.Scale = multiply(s.Scale, delta.Scale, &out.scale)
	s.ScaleX = multiply(s.ScaleX, delta.ScaleX, &out.scaleX)
	s.ScaleY = multiply(s.ScaleY, delta.ScaleY, &out.scaleY)
	s.Opacity = multiply(s.Opacity, delta.Opacity, &out.opacity)
	return s
}
