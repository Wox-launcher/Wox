package component

import (
	"strings"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// HotkeyRecorderProps describes the display state of a tappable hotkey recorder.
type HotkeyRecorderProps struct {
	// Subtle uses theme keycaps and only outlines the recorder during interaction.
	Subtle        bool
	ID            string
	Labels        []string
	Placeholder   string
	Focused       bool
	Disabled      bool
	Error         bool
	Hold          bool
	HoldPrefix    string
	Window        *woxui.Window
	Theme         ControlTheme
	Paint         *ControlPaint
	OnFocusChange func(bool)
	OnKey         func(woxui.KeyEvent) bool
}

// WoxHotkeyRecorder matches Flutter's outlined recorder with platform-labelled keycaps.
func WoxHotkeyRecorder(props HotkeyRecorderProps) (woxwidget.Widget, float32) {
	if props.Disabled {
		props.Theme.Text, props.Theme.ControlText = props.Theme.TextSecondary, props.Theme.TextSecondary
	}
	props.Theme.Text = props.Paint.foreground(props.Theme.Text)
	props.Theme.ControlText = props.Paint.foreground(props.Theme.ControlText)
	border := withAlpha(props.Theme.Text, 140)
	if props.Subtle && !props.Focused {
		border = woxui.Color{}
	}
	if props.Error {
		border = props.Theme.Error
	}

	// Key legends stay on the 11px tail base. Settings body text is 13px, and using
	// that size made normal-density capsules larger than the authored recorder.
	keycapFont := props.Theme.Scaled(TailFontSize)
	labelSize := props.Theme.Scaled(SettingsControlFontSize)
	keycapHeight := props.Theme.Scaled(22)
	padX := props.Theme.Scaled(8)
	padY := props.Theme.Scaled(4)
	contentWidth := props.Theme.Scaled(80)
	var content woxwidget.Widget = woxwidget.Align{Width: contentWidth, Height: keycapHeight, Vertical: 0.5, Child: woxwidget.Text{
		Value: props.Placeholder, Style: woxui.TextStyle{Size: labelSize}, Color: props.Theme.Text,
	}}
	if props.Hold && len(props.Labels) > 0 {
		label := strings.TrimSpace(props.HoldPrefix + " " + strings.Join(props.Labels, " + "))
		contentWidth = float32(len([]rune(label)))*props.Theme.Scaled(8) + props.Theme.Scaled(2)
		if props.Window != nil {
			if metrics, err := props.Window.MeasureText(label, woxui.TextStyle{Size: labelSize, Weight: woxui.FontWeightSemibold}); err == nil {
				contentWidth = metrics.Size.Width
			}
		}
		content = woxwidget.Align{Width: contentWidth, Height: keycapHeight, Vertical: 0.5, Child: woxwidget.Text{
			Value: label, Style: woxui.TextStyle{Size: labelSize, Weight: woxui.FontWeightSemibold}, Color: props.Theme.ControlText,
		}}
	} else if len(props.Labels) > 0 {
		keycaps := HotkeyProps{
			// Flutter's recorder uses the app's default Material canvas rather than the launcher theme,
			// so key legends stay light and keyboard-like on both light and dark Wox surfaces.
			Labels: props.Labels, Foreground: props.Paint.foreground(woxui.Color{R: 33, G: 33, B: 33, A: 255}), Background: woxui.Color{R: 250, G: 250, B: 250, A: 255},
			Border: woxui.Color{R: 0, G: 0, B: 0, A: 31}, Compact: true, FontSize: keycapFont, DensityScale: props.Theme.DensityScale, Window: props.Window,
		}
		if props.Subtle {
			keycaps.Foreground = props.Theme.Text
			keycaps.Background = props.Theme.Hover
			keycaps.Border = props.Theme.Border
		}
		content, contentWidth = WoxHotkey(keycaps)
	}

	width := contentWidth + padX + padX
	contentBox := props.Paint.applyContainer(woxwidget.Container{
		Width: width, Height: keycapHeight + padY + padY, Padding: woxwidget.Insets{Left: padX, Top: padY, Right: padX, Bottom: padY},
		BorderColor: border, BorderWidth: 1, Radius: props.Theme.Scaled(4), Child: content,
	})
	key := woxwidget.Key(props.ID)
	return woxwidget.Stateful{
		Key: key, Type: (*hotkeyRecorderFocusState)(nil), Widget: hotkeyRecorderFocusWidget{Props: props, Child: contentBox},
		CreateState: func() woxwidget.State { return &hotkeyRecorderFocusState{} },
	}, width
}

type hotkeyRecorderFocusWidget struct {
	Props HotkeyRecorderProps
	Child woxwidget.Widget
}

type hotkeyRecorderFocusState struct {
	focusNode  *woxwidget.FocusNode
	attachment *woxwidget.FocusAttachment
	key        woxwidget.Key
	hovered    bool
}

func (s *hotkeyRecorderFocusState) InitState(context woxwidget.StateContext, widget any) {
	s.focusNode = woxwidget.NewFocusNode()
	s.updateBinding(context, widget.(hotkeyRecorderFocusWidget).Props.ID)
	if props := widget.(hotkeyRecorderFocusWidget).Props; props.Focused && !props.Disabled {
		context.PostFrame(func() { s.focusNode.RequestFocus() })
	}
}

func (s *hotkeyRecorderFocusState) DidUpdateWidget(context woxwidget.StateContext, oldWidget, newWidget any) {
	oldProps := oldWidget.(hotkeyRecorderFocusWidget).Props
	props := newWidget.(hotkeyRecorderFocusWidget).Props
	s.updateBinding(context, props.ID)
	if props.Disabled {
		s.hovered = false
		context.PostFrame(func() { s.focusNode.Unfocus() })
		return
	}
	if oldProps.Focused == props.Focused {
		return
	}
	if props.Focused {
		context.PostFrame(func() { s.focusNode.RequestFocus() })
	} else {
		context.PostFrame(func() { s.focusNode.Unfocus() })
	}
}

func (s *hotkeyRecorderFocusState) Build(context woxwidget.StateContext, widget any) woxwidget.Widget {
	config := widget.(hotkeyRecorderFocusWidget)
	s.updateBinding(context, config.Props.ID)
	contentBox := config.Child.(woxwidget.Container)
	if s.hovered && !config.Props.Disabled {
		contentBox.Color = controlHoverColor(contentBox.Color, config.Props.Theme.Text)
		if !config.Props.Error {
			contentBox.BorderColor = withAlpha(config.Props.Theme.Text, 200)
		}
	}
	contentBox = config.Props.Paint.applyContainer(contentBox)
	var onTap func()
	if !config.Props.Disabled {
		onTap = func() { s.focusNode.RequestFocus() }
	}
	return woxwidget.Focusable{
		Key: s.key, Disabled: config.Props.Disabled, Autofocus: config.Props.Focused && !config.Props.Disabled, UnfocusOnPointerOutside: true, FocusRingColor: config.Props.Theme.Focus, FocusRingRadius: config.Props.Theme.Scaled(4),
		// Ask the parent first. If it handles the event, do not record or unfocus.
		OnKey: func(event woxui.KeyEvent) bool {
			if config.Props.Disabled {
				return false
			}
			if config.Props.OnKey != nil && config.Props.OnKey(event) {
				return true
			}
			if event.Down && !event.Composing && event.Modifiers == 0 && (event.Key == woxui.KeyEscape || event.Key == woxui.KeyEnter) {
				s.focusNode.Unfocus()
				return true
			}
			return false
		},
		OnFocusChange: func(focused bool) {
			s.focusNode.UpdateFocus(focused)
			if config.Props.OnFocusChange != nil {
				config.Props.OnFocusChange(focused)
			}
			context.Invalidate()
		},
		Child: woxwidget.Gesture{ID: config.Props.ID, OnTap: onTap, OnHoverAt: func(inside bool, _ woxui.Rect) {
			if !config.Props.Disabled && inside != s.hovered {
				context.SetState(func() { s.hovered = inside })
			}
		}, Child: config.Props.Paint.paintContainer(config.Props.ID, contentBox)},
	}
}

func (s *hotkeyRecorderFocusState) Dispose() {
	if s.attachment != nil {
		s.attachment.Detach()
		s.attachment = nil
	}
}

// updateBinding keeps the recorder's stable FocusNode attached when its retained widget identity changes.
func (s *hotkeyRecorderFocusState) updateBinding(context woxwidget.StateContext, id string) {
	key := woxwidget.Key(id)
	if s.attachment != nil && s.key == key {
		return
	}
	if s.attachment != nil {
		s.attachment.Detach()
	}
	s.key = key
	s.attachment = context.BindFocusNode(s.focusNode, key)
}
