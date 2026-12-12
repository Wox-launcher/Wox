package component

import (
	"fmt"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// IconButtonProps describes a compact icon-only button with retained hover state.
type IconButtonProps struct {
	ID    string
	Label string
	Icon  woxwidget.Widget
	Paint *ControlPaint
	// IdleIcon is a quieter glyph replaced by Icon on hover, focus, or selection.
	IdleIcon woxwidget.Widget
	// HoverIcon replaces Icon on pointer hover or press when the hover fill needs a contrasting glyph.
	HoverIcon          woxwidget.Widget
	Width              float32
	Height             float32
	Radius             float32
	Background         woxui.Color
	HoverBackground    woxui.Color
	PressedBackground  woxui.Color
	Selected           bool
	SelectedBackground woxui.Color
	FocusRingColor     woxui.Color
	Disabled           bool
	Cursor             woxui.PointerCursor
	OnFocusChange      func(bool)
	OnKey              func(woxui.KeyEvent) bool
	OnTap              func()
	OnHoverAt          func(bool, woxui.Rect)
}

type iconButtonState struct {
	hovered bool
	pressed bool
	focused bool
}

// WoxIconButton builds an icon-only button with centered content and hover feedback.
func WoxIconButton(props IconButtonProps) woxwidget.Widget {
	return woxwidget.Stateful{
		Key: woxwidget.Key(props.ID), Type: (*iconButtonState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &iconButtonState{} },
	}
}

func (s *iconButtonState) InitState(_ woxwidget.StateContext, _ any) {}

func (s *iconButtonState) DidUpdateWidget(_ woxwidget.StateContext, _, next any) {
	if next.(IconButtonProps).Disabled {
		s.pressed = false
	}
}

func (s *iconButtonState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(IconButtonProps)
	background := props.Background
	if props.Selected {
		background = props.SelectedBackground
		if background.A == 0 {
			background = props.HoverBackground
		}
	} else if !props.Disabled {
		if s.pressed && props.PressedBackground.A != 0 {
			background = props.PressedBackground
		} else if s.hovered || s.pressed {
			background = props.HoverBackground
		}
	}
	icon := props.Icon
	if !props.Disabled {
		if props.HoverIcon != nil && !props.Selected && (s.hovered || s.pressed) {
			icon = props.HoverIcon
		} else if props.IdleIcon != nil && !s.hovered && !s.pressed && !s.focused && !props.Selected {
			icon = props.IdleIcon
		}
	}
	onTap := props.OnTap
	actions := []woxui.AccessibilityAction{woxui.AccessibilityActionActivate}
	cursor := props.Cursor
	var onPressChange func(bool)
	if props.Disabled {
		onTap = nil
		actions = nil
		cursor = woxui.PointerCursorDefault
	} else {
		if cursor == woxui.PointerCursorDefault && onTap != nil {
			cursor = woxui.PointerCursorHand
		}
		onPressChange = func(pressed bool) {
			if pressed != s.pressed {
				context.SetState(func() { s.pressed = pressed })
			}
		}
	}
	key := woxwidget.Key(props.ID)
	content := woxwidget.Gesture{ID: props.ID, Cursor: cursor, OnTap: onTap, OnPressChange: onPressChange, OnHoverAt: func(inside bool, bounds woxui.Rect) {
		if inside != s.hovered {
			context.SetState(func() { s.hovered = inside })
		}
		if props.OnHoverAt != nil {
			props.OnHoverAt(inside, bounds)
		}
	}, Child: props.Paint.paintContainer(props.ID, woxwidget.Container{
		Width: props.Width, Height: props.Height, Radius: props.Radius, Color: background,
		Child: woxwidget.Align{Width: props.Width, Height: props.Height, Horizontal: 0.5, Vertical: 0.5, Child: icon},
	})}
	semantics := woxwidget.Semantics{
		Key: key, AutomationID: props.ID, Role: woxui.AccessibilityRoleButton, Label: props.Label, Actions: actions, Disabled: props.Disabled, Selected: props.Selected,
		Child: woxwidget.Focusable{Key: key, Disabled: props.Disabled, FocusRingColor: props.FocusRingColor, FocusRingRadius: props.Radius, OnFocusChange: func(focused bool) {
			if focused != s.focused {
				context.SetState(func() { s.focused = focused })
			}
			if props.OnFocusChange != nil {
				props.OnFocusChange(focused)
			}
		}, OnKey: func(event woxui.KeyEvent) bool {
			if props.OnKey != nil && props.OnKey(event) {
				return true
			}
			if event.Key != woxui.KeyEnter && event.Key != woxui.KeySpace {
				return false
			}
			if event.Down && onTap != nil {
				onTap()
			}
			return true
		}, Child: content},
	}
	if onTap != nil {
		semantics.OnAction = func(action woxui.AccessibilityAction, _ string) error {
			if action != woxui.AccessibilityActionActivate {
				return fmt.Errorf("unsupported icon button action %q", action)
			}
			onTap()
			return nil
		}
	}
	return semantics
}

func (s *iconButtonState) Dispose() {}
