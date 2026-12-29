package widget

import ui "wox/ui/runtime"

// PaintScope changes paint only, retaining the child's layout and hit targets.
type PaintScope struct {
	Filter ui.PaintFilter
	Role   string
	Child  Widget
}

func (w PaintScope) layout(ctx context, available constraints) *node {
	n := &node{paintScope: &w}
	if w.Child != nil {
		child := available.constrainNode(w.Child.layout(ctx, available))
		n.bounds.Width, n.bounds.Height = child.bounds.Width, child.bounds.Height
		n.children = []*node{child}
	}
	return available.constrainNode(n)
}
