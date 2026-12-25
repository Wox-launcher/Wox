package component

import (
	"context"
	"fmt"
	"time"

	"wox/i18n"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

const copyFeedbackDuration = 1200 * time.Millisecond

// CopyButtonProps describes a clipboard action. Label adds an inline value
// and keeps the copy glyph hidden until hover or keyboard focus.
type CopyButtonProps struct {
	ID    string
	Text  string
	Label string
	Size  float32
	Theme ControlTheme
}

type copyButtonState struct {
	copied     bool
	generation uint64
	reset      *time.Timer
}

// WoxCopyButton retains feedback independently for each copy target.
func WoxCopyButton(props CopyButtonProps) woxwidget.Widget {
	return woxwidget.Stateful{
		Key: woxwidget.Key(props.ID + "-feedback"), Type: (*copyButtonState)(nil), Widget: props,
		CreateState: func() woxwidget.State { return &copyButtonState{} },
	}
}

func (s *copyButtonState) InitState(_ woxwidget.StateContext, _ any) {}

func (s *copyButtonState) DidUpdateWidget(_ woxwidget.StateContext, oldWidget, newWidget any) {
	if oldWidget.(CopyButtonProps).Text != newWidget.(CopyButtonProps).Text {
		s.clearFeedback()
	}
}

func (s *copyButtonState) Build(stateContext woxwidget.StateContext, widget any) woxwidget.Widget {
	props := widget.(CopyButtonProps)
	color := withAlpha(props.Theme.BodyText, 180)
	iconSize := min(props.Size, props.Theme.Scaled(14))
	if props.Label != "" {
		color = props.Theme.TextSecondary
	}
	icon := CopyGlyph(iconSize, color)
	label := "selection_copy_to_clipboard"
	if s.copied {
		icon = CheckGlyph(iconSize, color)
		label = "toolbar_copied"
	}
	button := IconButtonProps{
		ID: props.ID, Label: i18n.GetI18nManager().TranslateWox(context.Background(), label),
		Icon: icon, Width: props.Size, Height: props.Size, Radius: props.Theme.Scaled(5),
		HoverBackground: withAlpha(props.Theme.BodyText, 30), FocusRingColor: props.Theme.Focus,
		OnTap: func() {
			clipboard := currentClipboard()
			if clipboard == nil {
				stateContext.SetState(s.clearFeedback)
				return
			}
			if err := clipboard.WriteText(props.Text); err != nil {
				util.GetLogger().Warn(context.Background(), fmt.Sprintf("copy to clipboard: %v", err))
				stateContext.SetState(s.clearFeedback)
				return
			}
			s.clearFeedback()
			stateContext.SetState(func() { s.copied = true })
			generation := s.generation
			s.reset = time.AfterFunc(copyFeedbackDuration, func() {
				_ = woxui.Call(func() {
					// A stopped timer may already be queued; only the latest copy can clear feedback.
					if stateContext.Mounted() && s.generation == generation {
						stateContext.SetState(s.clearFeedback)
					}
				})
			})
		},
	}
	if props.Label == "" {
		return WoxIconButton(button)
	}
	button.Label = props.Label + ", " + button.Label
	text := woxwidget.TextBlock{Value: props.Label, Style: woxui.TextStyle{Size: props.Theme.Scaled(SettingsControlFontSize)}, Color: color, MaxLines: 1, ShrinkWrap: true}
	gap := props.Theme.Scaled(6)
	// Reserve the glyph slot so revealing it never reflows the adjacent text.
	content := func(glyph woxwidget.Widget) woxwidget.Widget {
		return woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: gap, Children: []woxwidget.Widget{woxwidget.Flexible{Child: text}, glyph}}
	}
	button.Icon = content(icon)
	if !s.copied {
		button.IdleIcon = content(woxwidget.Container{Width: iconSize, Height: iconSize})
	}
	return woxwidget.TextLayoutBuilder{Build: func(size woxui.Size, measure woxwidget.TextMeasurer) woxwidget.Widget {
		p := button
		p.Width = min(size.Width, woxwidget.MeasureStateless(measure, text, size.Width).Width+gap+iconSize)
		return WoxIconButton(p)
	}}
}

func (s *copyButtonState) clearFeedback() {
	s.generation++
	s.copied = false
	if s.reset != nil {
		s.reset.Stop()
		s.reset = nil
	}
}

func (s *copyButtonState) Dispose() { s.clearFeedback() }
