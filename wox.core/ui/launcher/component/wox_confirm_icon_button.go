package component

import (
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// WoxConfirmIconButton requires two activations and cancels on pointer leave, blur, or Escape.
func WoxConfirmIconButton(props ConfirmIconButtonProps) woxwidget.Widget {
	key := woxwidget.Key(props.ID)
	if props.TargetID != "" {
		key += woxwidget.Key("/" + props.TargetID)
	}
	return woxwidget.Stateful{Key: key, Type: (*confirmIconButtonState)(nil), Widget: props, CreateState: func() woxwidget.State { return &confirmIconButtonState{} }}
}

type confirmIconButtonState struct {
	hovered bool
	confirm bool
}

// ConfirmIconButtonProps describes a compact destructive action with two-step confirmation.
type ConfirmIconButtonProps struct {
	// TargetID resets confirmation when a reusable button targets another item at the same automation ID.
	TargetID              string
	ID                    string
	Label                 string
	ConfirmLabel          string
	Icon                  *woxui.Image
	IdleIcon              woxwidget.Widget
	Width, Height, Radius float32
	Tooltip               bool
	Theme                 ControlTheme
	OnDelete              func()
	OnHoverAt             func(inside bool, bounds woxui.Rect)
}

func (s *confirmIconButtonState) InitState(_ woxwidget.StateContext, _ any) {}

func (s *confirmIconButtonState) DidUpdateWidget(_ woxwidget.StateContext, _, _ any) {}

// Build keeps confirmation local to the mounted control.
func (s *confirmIconButtonState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(ConfirmIconButtonProps)
	button := confirmIconButtonWithState(props, s.confirm, func(inside bool) {
		if inside != s.hovered || !inside && s.confirm {
			context.SetState(func() { s.setHovered(inside) })
		}
	}, func() {
		deleteConfirmed := false
		context.SetState(func() { deleteConfirmed = s.advanceConfirmation() })
		if deleteConfirmed && props.OnDelete != nil {
			props.OnDelete()
		}
	})
	if !props.Tooltip {
		return button
	}
	tip := props.Label
	if s.confirm && props.ConfirmLabel != "" {
		tip = props.ConfirmLabel
	}
	return WoxTooltip(TooltipProps{Key: woxwidget.Key(props.ID + "/hint"), Message: tip, Theme: props.Theme, Child: button})
}

func (s *confirmIconButtonState) setHovered(inside bool) {
	s.hovered = inside
	if !inside {
		s.confirm = false
	}
}

// advanceConfirmation requires two consecutive activations before deletion.
func (s *confirmIconButtonState) advanceConfirmation() bool {
	if !s.confirm {
		s.confirm = true
		return false
	}
	s.confirm = false
	return true
}

func (s *confirmIconButtonState) Dispose() {}

// confirmIconButtonWithState applies the shared idle and confirmation treatments.
func confirmIconButtonWithState(props ConfirmIconButtonProps, confirm bool, onHover func(bool), onDelete func()) woxwidget.Widget {
	hoverBackground := props.Theme.Text
	hoverBackground.A = uint8(float32(hoverBackground.A) * 0.1)
	label := props.Label
	background := woxui.Color{}
	width, height, radius := props.Width, props.Height, props.Radius
	if width <= 0 {
		width = SettingsCompactControlHeight
	}
	if height <= 0 {
		height = SettingsCompactControlHeight
	}
	if radius <= 0 {
		radius = 4
	}
	var icon woxwidget.Widget
	idleIcon := props.IdleIcon
	if props.Icon != nil {
		icon = woxwidget.Image{Source: props.Icon, Width: 16, Height: 16}
	} else if idleIcon != nil {
		icon = idleIcon
		idleIcon = nil
	}
	if confirm {
		idleIcon = nil
		if props.ConfirmLabel != "" {
			label = props.ConfirmLabel
		}
		background = props.Theme.Error
		if background.A == 0 {
			background = woxui.Color{R: 229, G: 72, B: 77, A: 255}
		}
		hoverBackground = background
		confirmFg := props.Theme.SelectionText
		if confirmFg.A == 0 {
			confirmFg = woxui.Color{R: 255, G: 255, B: 255, A: 255}
		}
		icon = CheckGlyph(14, confirmFg)
	}
	return WoxIconButton(IconButtonProps{
		ID: props.ID, Label: label, Icon: icon, IdleIcon: idleIcon, Width: width, Height: height, Radius: radius,
		Background: background, HoverBackground: hoverBackground, FocusRingColor: props.Theme.Focus, OnFocusChange: func(focused bool) {
			if !focused && onHover != nil {
				onHover(false)
			}
		}, OnKey: func(event woxui.KeyEvent) bool {
			// A held activation key must never count as a second decision.
			if event.Repeat && (event.Key == woxui.KeyEnter || event.Key == woxui.KeySpace) {
				return true
			}
			if event.Key == woxui.KeyEscape && confirm {
				if event.Down && onHover != nil {
					onHover(false)
				}
				return true
			}
			return false
		}, OnTap: onDelete, OnHoverAt: func(inside bool, bounds woxui.Rect) {
			if onHover != nil {
				onHover(inside)
			}
			if props.OnHoverAt != nil {
				props.OnHoverAt(inside, bounds)
			}
		},
	})
}
