package component

import (
	"fmt"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// DropdownProps describes one accessible outlined dropdown trigger.
type DropdownProps struct {
	ID            string
	Label         string
	Value         string
	Trailing      string
	Leading       *woxui.Image
	Width         float32
	Height        float32
	Outline       woxui.Color
	Foreground    woxui.Color
	Secondary     woxui.Color
	Theme         ControlTheme
	Paint         *ControlPaint
	Focused       bool
	OnKey         func(woxui.KeyEvent) bool
	OnFocusChange func(bool)
	OnTap         func()
	OnTapBounds   func(woxui.Rect)
}

// WoxDropdown builds a focusable dropdown trigger with shared visuals and accessibility semantics.
func WoxDropdown(props DropdownProps) woxwidget.Widget {
	if props.Height <= 0 {
		props.Height = SettingsControlHeight
	}
	disabled := props.OnTap == nil && props.OnTapBounds == nil
	key := woxwidget.Key(props.ID)
	trigger := hoverable(key, disabled, func(hovered bool, onHoverAt func(bool, woxui.Rect)) woxwidget.Widget {
		return woxDropdownTrigger(props, hovered, onHoverAt)
	})
	actions := []woxui.AccessibilityAction(nil)
	if !disabled {
		actions = []woxui.AccessibilityAction{woxui.AccessibilityActionActivate}
	}
	label := props.Label
	if label == "" {
		label = props.Value
	}
	semantics := woxwidget.Semantics{
		Key: key, AutomationID: props.ID, Role: woxui.AccessibilityRoleButton, Label: label, Value: props.Value,
		Actions: actions, Disabled: disabled, Child: woxwidget.Focusable{
			Key: key, Autofocus: props.Focused, Disabled: disabled, FocusRingColor: props.Theme.Focus, FocusRingRadius: 4,
			OnKey: props.OnKey, OnFocusChange: props.OnFocusChange, Child: trigger,
		},
	}
	if props.OnTap != nil && props.OnTapBounds == nil {
		semantics.OnAction = func(action woxui.AccessibilityAction, _ string) error {
			if action != woxui.AccessibilityActionActivate {
				return fmt.Errorf("unsupported dropdown action %q", action)
			}
			props.OnTap()
			return nil
		}
	}
	return semantics
}

func woxDropdownTrigger(props DropdownProps, hovered bool, onHoverAt func(bool, woxui.Rect)) woxwidget.Widget {
	const horizontalPadding = float32(8)
	const indicatorWidth = float32(24)
	if props.Paint != nil && props.Paint.Foreground != nil {
		props.Foreground = *props.Paint.Foreground
	}
	children := make([]woxwidget.Widget, 0, 6)
	if props.Leading != nil {
		children = append(children,
			woxwidget.Align{Width: 18, Height: props.Height, Vertical: 0.5, Child: woxwidget.Image{Source: props.Leading, Width: 18, Height: 18}},
			woxwidget.Container{Width: 8, Height: props.Height},
		)
	}
	// Keep the trailer on its measured text width. A reserved 80-unit column
	// clipped labels such as "Stable channel" next to a short version like v2.4.4.
	children = append(children, woxwidget.Expanded{Child: woxwidget.Align{Height: props.Height, Vertical: 0.5, Child: woxwidget.TextBlock{
		Value: props.Value, Height: props.Theme.Scaled(18), LineHeight: props.Theme.Scaled(18), MaxLines: 1, Style: woxui.TextStyle{Size: props.Theme.Scaled(SettingsControlFontSize)}, Color: props.Foreground,
	}}})
	if props.Trailing != "" {
		secondary := props.Secondary
		if secondary.A == 0 {
			secondary = props.Foreground
		}
		children = append(children,
			woxwidget.Container{Width: 10, Height: props.Height},
			woxwidget.Text{Value: props.Trailing, Style: woxui.TextStyle{Size: props.Theme.Scaled(SettingsSecondaryFontSize)}, Color: secondary},
		)
	}
	children = append(children, WoxDropdownIndicator(indicatorWidth, props.Height, props.Foreground))
	background := woxui.Color{}
	outline := props.Outline
	if props.Theme.FilledDropdowns {
		background = props.Theme.InputBackground
		if outline.A == 0 {
			outline = props.Theme.Border
		}
	}
	if outline.A == 0 {
		// Keep the outline on the value text token so ResultSubtitle cannot restyle Settings chrome.
		outline = withAlpha(props.Foreground, 80)
	}
	if hovered {
		background = controlHoverColor(background, props.Foreground)
	}
	radius, borderWidth := float32(4), float32(1)
	if paint := props.Paint; paint != nil {
		if paint.Background != nil {
			background = *paint.Background
		}
		if paint.BorderColor != nil {
			outline = *paint.BorderColor
		}
		if paint.BorderWidth != nil {
			borderWidth = *paint.BorderWidth
		}
		if paint.Radius != nil {
			radius = *paint.Radius
		}
	}
	return woxwidget.Gesture{ID: props.ID, OnTap: props.OnTap, OnTapBounds: props.OnTapBounds, OnHoverAt: onHoverAt, Child: props.Paint.paintContainer(props.ID, woxwidget.Container{
		Width: props.Width, Height: props.Height, Radius: radius, Color: background, BorderColor: outline, BorderWidth: borderWidth,
		Padding: woxwidget.Insets{Left: horizontalPadding, Right: horizontalPadding},
		Child:   woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: children},
	})}
}

// WoxDropdownIndicator builds the shared dropdown arrow without its trigger surface.
func WoxDropdownIndicator(width, height float32, color woxui.Color) woxwidget.Widget {
	return woxwidget.Painter{Width: width, Height: height, Paint: func(displayList *woxui.DisplayList, bounds woxui.Rect) {
		triangleWidth := min(float32(10), bounds.Width)
		triangleHeight := min(float32(6), bounds.Height)
		left := bounds.X + (bounds.Width-triangleWidth)/2
		top := bounds.Y + (bounds.Height-triangleHeight)/2
		displayList.FillConvexPolygon([]woxui.Point{
			{X: left, Y: top},
			{X: left + triangleWidth, Y: top},
			{X: left + triangleWidth/2, Y: top + triangleHeight},
		}, color)
	}}
}
