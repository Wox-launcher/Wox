package component

import (
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// DialogProps describes one modal Wox surface.
type DialogProps struct {
	ID    string
	Label string
	Width float32
	// Zero height centers the panel using its measured content height.
	Height        float32
	OverlayWidth  float32
	OverlayHeight float32
	BackdropID    string
	BackdropColor woxui.Color
	BackdropAlpha uint8
	// Solid paints an opaque panel instead of floating material so the blur
	// kernel does not spill outside the dialog.
	Solid        bool
	Radius       float32
	Padding      woxwidget.Insets
	BorderColor  woxui.Color
	BorderWidth  float32
	InitialFocus woxwidget.Key
	OnEscape     func()
	// OnBackdrop runs when the dimmed area outside the panel is clicked.
	OnBackdrop func()
	Child      woxwidget.Widget
	Theme      ControlTheme
}

// WoxDialog builds shared modal chrome, focus trapping, and dialog semantics.
func WoxDialog(props DialogProps) woxwidget.Widget {
	return woxwidget.Stateful{
		Key: woxwidget.Key(props.ID), Type: (*dialogState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &dialogState{} },
	}
}

type dialogState struct {
	initialFocusRequested bool
}

// InitState defers an optional initial focus request until dialog descendants are laid out.
func (s *dialogState) InitState(_ woxwidget.StateContext, _ any) {}

// DidUpdateWidget allows a changed initial focus target to be requested once.
func (s *dialogState) DidUpdateWidget(_ woxwidget.StateContext, oldWidget, newWidget any) {
	oldProps := oldWidget.(DialogProps)
	props := newWidget.(DialogProps)
	if oldProps.InitialFocus != props.InitialFocus {
		s.initialFocusRequested = false
	}
}

// Build keeps modal focus initialization inside the retained dialog lifecycle.
func (s *dialogState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(DialogProps)
	if props.InitialFocus != "" && !s.initialFocusRequested {
		s.initialFocusRequested = true
		context.PostFrame(func() {
			if context.Mounted() {
				context.RequestFocus(props.InitialFocus)
			}
		})
	}
	return buildWoxDialog(props)
}

// Dispose leaves focus restoration to the Host-owned modal scope stack.
func (s *dialogState) Dispose() {}

// buildWoxDialog renders stateless modal chrome beneath the retained lifecycle boundary.
func buildWoxDialog(props DialogProps) woxwidget.Widget {
	radius := props.Radius
	if radius <= 0 {
		radius = 12
	}
	// Dialogs are floating surfaces: the theme's Surface is their material tint
	// and, unless the caller styles the border, the theme hairline is their edge.
	borderColor, borderWidth := props.BorderColor, props.BorderWidth
	if borderColor.A == 0 || borderWidth <= 0 {
		borderColor, borderWidth = props.Theme.Border, 1
	}
	fill := props.Theme.Surface
	if props.Solid {
		if fill.A == 0 {
			fill = props.Theme.Background
		}
		fill.A = 255
	}
	key := woxwidget.Key(props.ID)
	dialog := woxwidget.FocusScope{Key: key, Modal: true, OnKey: func(event woxui.KeyEvent) bool {
		if !event.Down || event.Composing || event.Modifiers != 0 || event.Key != woxui.KeyEscape || props.OnEscape == nil {
			return false
		}
		props.OnEscape()
		return true
	}, Child: woxwidget.Semantics{
		Key: key, AutomationID: props.ID, Role: woxui.AccessibilityRoleDialog, Label: props.Label,
		Child: woxwidget.Container{
			Width: props.Width, Height: props.Height, Radius: radius, Floating: !props.Solid, Color: fill, Padding: props.Padding,
			BorderColor: borderColor, BorderWidth: borderWidth, Child: props.Child,
		},
	}}
	if props.OverlayWidth <= 0 || props.OverlayHeight <= 0 {
		return dialog
	}
	backdropID := props.BackdropID
	if backdropID == "" {
		backdropID = props.ID + "-backdrop"
	}
	backdrop := props.BackdropColor
	if backdrop == (woxui.Color{}) {
		backdrop = props.Theme.Background
		backdrop.A = props.BackdropAlpha
	} else if props.BackdropAlpha > 0 {
		backdrop.A = props.BackdropAlpha
	}
	if backdrop.A == 0 {
		backdrop.A = 210
	}
	panel := woxwidget.StackChild{Child: dialog}
	if props.Height <= 0 {
		panel.Child = woxwidget.Align{Width: props.OverlayWidth, Height: props.OverlayHeight, Horizontal: 0.5, Vertical: 0.5, Child: dialog}
	} else {
		panel.Left = max(float32(0), (props.OverlayWidth-props.Width)/2)
		panel.Top = max(float32(0), (props.OverlayHeight-props.Height)/2)
	}
	overlay := woxwidget.Stack{Width: props.OverlayWidth, Height: props.OverlayHeight, Children: []woxwidget.StackChild{
		{Child: woxwidget.Gesture{ID: backdropID, OnTap: props.OnBackdrop, OnScroll: func(woxui.Point) {}, Child: woxwidget.Container{Width: props.OverlayWidth, Height: props.OverlayHeight, Color: backdrop}}},
		panel,
	}}
	// An unkeyed stack inherits the Stateful key, making bounds lookups by
	// dialog ID ambiguous between the panel and the full-window overlay.
	return woxwidget.Keyed{Key: key + "-overlay", Child: overlay}
}
