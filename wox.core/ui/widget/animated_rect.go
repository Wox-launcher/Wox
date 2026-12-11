package widget

import (
	"time"

	ui "wox/ui/runtime"
)

// AnimatedRect uses the same frame clock for position and size, including when a
// moving target changes direction before the previous transition finishes.
type AnimatedRect struct {
	Key      Key
	Target   ui.Rect
	Duration time.Duration
	Curve    AnimationCurve
	Builder  func(ui.Rect) Widget
}

func (w AnimatedRect) layout(ctx context, available constraints) *node {
	if w.Builder == nil {
		return &node{}
	}
	b := w.Target
	if w.Key != "" && w.Duration > 0 {
		sample := func(axis Key, target float32) float32 {
			return sampleAnimatedFloat(ctx, w.Key+axis, target, w.Duration, w.Curve, nil)
		}
		b = ui.Rect{X: sample("/x", b.X), Y: sample("/y", b.Y), Width: sample("/width", b.Width), Height: sample("/height", b.Height)}
	}
	content := w.Builder(b)
	if content == nil {
		return &node{}
	}
	child := content.layout(ctx, available)
	if b != w.Target && ctx.damage != nil {
		ctx.damage.add(ui.Rect{}, child, true)
	}
	return child
}
