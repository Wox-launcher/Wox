package component

import (
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// WoxImageZoomHint limits hover feedback to the drawn image in local logical units.
// The original gesture still owns clicks, including presses crossing the image edge.
func WoxImageZoomHint(id string, gesture widget.Gesture, image ui.Rect, theme ControlTheme, message string) widget.Gesture {
	if gesture.OnTap == nil || image.Width <= 0 || image.Height <= 0 {
		return gesture
	}
	// Use the image identity, since a preview can change while the pointer stays still.
	key := widget.Key(id + "/zoom")
	// Raw wheel and pinch events go to the deepest hit target. Restore the
	// parent's coordinates so zoom stays centered on the pointer.
	var forward func(ui.PointerEvent) bool
	if handle := gesture.OnPointer; handle != nil {
		forward = func(event ui.PointerEvent) bool {
			event.Position.X += image.X
			event.Position.Y += image.Y
			return handle(event)
		}
	}
	hint := hoverable(key, false, func(hovered bool, onHover func(bool, ui.Rect)) widget.Widget {
		layer := widget.Stack{Width: image.Width, Height: image.Height}
		size, inset := theme.Scaled(28), theme.Scaled(8)
		if hovered && min(image.Width, image.Height) >= size+2*inset {
			badge := widget.Container{
				Width: size, Height: size, Radius: theme.Scaled(7), Color: withAlpha(theme.Surface, 218),
				Child: widget.Align{Width: size, Height: size, Horizontal: 0.5, Vertical: 0.5, Child: FullscreenGlyph(theme.Scaled(16), theme.Text, false)},
			}
			layer.Children = []widget.StackChild{{AnchorRight: true, Right: inset, Top: inset, Child: widget.AnimatedFloat{
				Key: key + "/fade", Initial: new(float32), Target: 1, Duration: 120 * time.Millisecond, Curve: widget.AnimationEaseInOutCubic,
				Builder: func(alpha float32) widget.Widget { return widget.Opacity{Value: alpha, Child: badge} },
			}}}
		}
		return widget.Gesture{ID: string(key), Cursor: ui.PointerCursorZoomIn, DeferPressToParent: true, OnHoverAt: onHover, OnPointer: forward, Child: layer}
	})
	gesture.Child = widget.Stack{SizeToFirstChild: true, Children: []widget.StackChild{
		{Child: gesture.Child},
		{Left: image.X, Top: image.Y, Child: WoxTooltip(TooltipProps{
			Key: key + "/tooltip", Message: message, Theme: theme, Delay: 500 * time.Millisecond, DeferPressToParent: true, Child: hint,
		})},
	}}
	return gesture
}
