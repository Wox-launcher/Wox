package component

import (
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// ConfirmationDialogProps supplies both choices and the copy explaining their consequences.
type ConfirmationDialogProps struct {
	ID, Title, Message, CancelLabel, ConfirmLabel string
	// Optional hints for shortcuts handled by the dialog owner.
	CancelHotkey, ConfirmHotkey string
	Destructive                 bool
	OnCancel, OnConfirm         func()
	Theme                       ControlTheme
}

// WoxConfirmationDialog keeps the actions accessible while longer or translated copy scrolls.
func WoxConfirmationDialog(p ConfirmationDialogProps) widget.Widget {
	return widget.TextLayoutBuilder{Build: func(available ui.Size, measure widget.TextMeasurer) widget.Widget {
		s := p.Theme.Scaled
		padding, gap, actionHeight := s(20), s(16), s(32)
		width := min(s(408), max(1, available.Width-s(24)))
		inner := max(1, width-2*padding)
		title := widget.TextBlock{Value: p.Title, Width: inner, LineHeight: s(24), Style: ui.TextStyle{Size: s(18), Weight: ui.FontWeightSemibold}, Color: p.Theme.Text}
		content := []widget.Widget{title}
		if p.Message != "" {
			content = append(content, widget.TextBlock{Value: p.Message, Width: inner, LineHeight: s(20), Style: ui.TextStyle{Size: s(SettingsPageDescriptionFontSize)}, Color: p.Theme.TextSecondary})
		}
		var body widget.Widget = widget.Flex{Axis: widget.Vertical, Gap: s(6), Children: content}
		button := func(id, label string, variant ButtonVariant, action func()) ButtonProps {
			return ButtonProps{ID: p.ID + "/" + id, Label: label, Variant: variant, FontSize: ButtonFontSize, Height: actionHeight, Radius: s(6),
				Padding: widget.Insets{Left: s(14), Right: s(14)}, Theme: p.Theme, OnTap: action}
		}
		cancel := button("cancel", p.CancelLabel, ButtonSecondary, p.OnCancel)
		confirm := button("confirm", p.ConfirmLabel, ButtonPrimary, p.OnConfirm)
		cancel.Hotkey, confirm.Hotkey = p.CancelHotkey, p.ConfirmHotkey
		if p.Destructive {
			// Use the status color for ink on a tinted surface so it follows light and dark themes.
			confirm.Theme.Accent, confirm.Theme.AccentText = withAlpha(p.Theme.Error, 40), p.Theme.Error
		}
		actionsAxis := widget.Horizontal
		// Stack before a translated label or its platform shortcut crowds the other button.
		cancelWidth := widget.MeasureStateless(measure, WoxButton(cancel), inner).Width
		confirmWidth := widget.MeasureStateless(measure, WoxButton(confirm), inner).Width
		if cancelWidth+confirmWidth+s(8) > inner {
			actionsAxis = widget.Vertical
			cancel.Width, confirm.Width = inner, inner
			actionHeight = 2*actionHeight + s(8)
		}
		bodyHeight := widget.MeasureStateless(measure, body, inner).Height
		maxBodyHeight := max(1, available.Height-s(24)-2*padding-gap-actionHeight)
		if bodyHeight > maxBodyHeight {
			body = WoxScrollView(ScrollViewProps{Key: widget.Key(p.ID + "/body"), Width: inner, Height: maxBodyHeight, ContentHeight: bodyHeight, Theme: p.Theme, Content: body})
			bodyHeight = maxBodyHeight
		}
		actions := widget.Flex{Axis: actionsAxis, Gap: s(8), Children: []widget.Widget{WoxButton(cancel), WoxButton(confirm)}}
		return WoxDialog(DialogProps{ID: p.ID, Label: p.Title, Width: width, Height: 2*padding + bodyHeight + gap + actionHeight,
			OverlayWidth: available.Width, OverlayHeight: available.Height, BackdropColor: ui.Color{A: 100}, Solid: true, Radius: s(14),
			Padding: widget.UniformInsets(padding), Theme: p.Theme, InitialFocus: widget.Key(cancel.ID), OnEscape: p.OnCancel, OnBackdrop: p.OnCancel,
			Child: widget.Flex{Axis: widget.Vertical, Gap: gap, Children: []widget.Widget{body, widget.Align{Width: inner, Height: actionHeight, Horizontal: 1, Child: actions}}},
		})
	}}
}
