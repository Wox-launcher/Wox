package widget

import ui "wox/ui/runtime"

// KeyframeLayer records a paint-only group in a LayerRecorder pass.
// The pivot comes from the same constrained layout as StatelessScene.
type KeyframeLayer struct {
	Recorder            *ui.LayerRecorder
	Animation           ui.LayerAnimation
	Origin, PivotOffset ui.Point
	Child               Widget
}

// The child's commands and nested groups are all in scene coordinates.
func (w KeyframeLayer) layout(ctx context, available constraints) *node {
	child := available.constrainNode(w.Child.layout(ctx, available))
	return &node{
		bounds: ui.Rect{Width: child.bounds.Width, Height: child.bounds.Height},
		paint: func(list *ui.DisplayList, bounds ui.Rect) {
			pivot := ui.Point{X: bounds.X + child.bounds.Width*w.Origin.X + w.PivotOffset.X, Y: bounds.Y + child.bounds.Height*w.Origin.Y + w.PivotOffset.Y}
			w.Recorder.Group(list, pivot, w.Animation, func() {
				child.drawAt(list, ui.Point{X: bounds.X, Y: bounds.Y}, 0, 0, false, false, false, nil)
			})
		},
	}
}
