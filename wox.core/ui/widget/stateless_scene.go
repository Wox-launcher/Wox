package widget

import ui "wox/ui/runtime"

// StatelessScene retains one passive layout while its paint transforms and
// group opacity change. The owner rebuilds it when layout inputs change.
// Like PaintStateless it has no focus, hit testing or retained widget State.
type StatelessScene struct {
	root    *node
	updates []func()
}

// Layout measures a fresh scene in logical units. Descendant animations are
// registered during layout, after their actual pivots are known.
func (s *StatelessScene) Layout(root Widget, size ui.Size) {
	s.updates = nil
	s.root = root.layout(context{}, constraints{width: size.Width, height: size.Height})
}

// Paint resolves every pose before drawing. A parent opacity layer needs
// its children's current transformed overflow when computing its bounds.
func (s *StatelessScene) Paint(list *ui.DisplayList, origin ui.Point) {
	for _, update := range s.updates {
		update()
	}
	s.root.drawAt(list, origin, 0, 0, false, false, false, nil)
}

// Animate applies a sampled transform around a normalized pivot and a group
// alpha. Only use it inside the scene passed to Layout.
func (s *StatelessScene) Animate(child Widget, origin ui.Point, sample func() (ui.AffineTransform, float32)) Widget {
	return sceneAnimation{s, child, origin, sample}
}

type sceneAnimation struct {
	scene  *StatelessScene
	child  Widget
	origin ui.Point
	sample func() (ui.AffineTransform, float32)
}

// Match Transform and Opacity without allocating a new layout on each tick.
func (a sceneAnimation) layout(ctx context, available constraints) *node {
	child := available.constrainNode(a.child.layout(ctx, available))
	result := &node{bounds: ui.Rect{Width: child.bounds.Width, Height: child.bounds.Height}, children: []*node{child}}
	x, y := child.bounds.Width*a.origin.X, child.bounds.Height*a.origin.Y
	var transform ui.AffineTransform
	var alpha float32
	result.opacity = &alpha
	a.scene.updates = append(a.scene.updates, func() {
		matrix, opacity := a.sample()
		alpha = min(float32(1), max(float32(0), opacity))
		result.transform = nil
		if matrix != ui.IdentityTransform() {
			transform = ui.TranslationTransform(-x, -y).Then(matrix).Then(ui.TranslationTransform(x, y))
			if transform.Finite() && transform != ui.IdentityTransform() {
				result.transform = &transform
			}
		}
	})
	return result
}
