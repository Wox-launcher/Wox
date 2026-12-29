package woxview

import (
	"math"

	component "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// transform wraps all node paint, including focus chrome, around its border-box
// pivot. Margin remains layout space and does not shift the rotation pivot.
func (s Style) transform(theme component.ControlTheme, child widget.Widget) widget.Widget {
	matrix := s.boxTransform(theme)
	if matrix == ui.IdentityTransform() {
		return child
	}
	origin := s.origin()
	return widget.Transform{Matrix: matrix, OriginX: origin.X, OriginY: origin.Y, Child: child}
}

// An omitted axis stays centered. Zero explicitly selects the near edge.
func (s Style) origin() ui.Point {
	p := ui.Point{X: .5, Y: .5}
	if s.TransformOriginX != nil {
		p.X = *s.TransformOriginX
	}
	if s.TransformOriginY != nil {
		p.Y = *s.TransformOriginY
	}
	return p
}

func (s Style) pivotOffset(theme component.ControlTheme) ui.Point {
	m, p := s.Margin.resolve(theme), s.origin()
	return ui.Point{X: m.Left - p.X*(m.Left+m.Right), Y: m.Top - p.Y*(m.Top+m.Bottom)}
}

// Shift the layout-box pivot to the border box for asymmetric margins.
func (s Style) boxTransform(theme component.ControlTheme) ui.AffineTransform {
	matrix := s.transformMatrix(theme)
	if matrix == ui.IdentityTransform() {
		return matrix
	}
	offset := s.pivotOffset(theme)
	x, y := offset.X, offset.Y
	return ui.TranslationTransform(-x, -y).Then(matrix).Then(ui.TranslationTransform(x, y))
}

// transformMatrix shares local pose composition with inline fragment painting.
func (s Style) transformMatrix(theme component.ControlTheme) ui.AffineTransform {
	scale := unit(s.Scale)
	x, y := scale*unit(s.ScaleX), scale*unit(s.ScaleY)
	if s.FlipX {
		x = -x
	}
	if s.FlipY {
		y = -y
	}
	return ui.ScaleTransform(x, y).Then(ui.RotationTransform(s.Rotate * math.Pi / 180)).Then(ui.TranslationTransform(s.TranslateX.resolve(theme), s.TranslateY.resolve(theme)))
}

func unit(v *float32) float32 {
	if v != nil {
		return *v
	}
	return 1
}

// Percentages reference the logical view canvas, independently of the node's layout box.
func (s Style) inCanvas(props BuildProps) Style {
	if s.TranslateXPercent != 0 {
		s.TranslateX = Offset{Value: s.TranslateX.resolve(props.Theme) + s.TranslateXPercent*max(0, props.Width)/100}
	}
	if s.TranslateYPercent != 0 {
		s.TranslateY = Offset{Value: s.TranslateY.resolve(props.Theme) + s.TranslateYPercent*max(0, props.Height)/100}
	}
	return s
}
