package component

import (
	"testing"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestConfirmIconButtonGeometryAndCancellation(t *testing.T) {
	props := ConfirmIconButtonProps{ID: "delete", Label: "Delete", ConfirmLabel: "Confirm delete", IdleIcon: woxwidget.Text{Value: "idle"}, Theme: ControlTheme{Error: woxui.Color{R: 200, A: 255}}}
	cancelled := false
	button := confirmIconButtonWithState(props, true, func(inside bool) { cancelled = !inside }, nil).(woxwidget.Stateful).Widget.(IconButtonProps)
	if button.IdleIcon != nil || button.Width != SettingsCompactControlHeight || button.Height != SettingsCompactControlHeight || button.Label != props.ConfirmLabel || button.Background != props.Theme.Error {
		t.Fatalf("confirmation = %+v", button)
	}
	button.OnFocusChange(false)
	if !cancelled {
		t.Fatal("blur did not cancel confirmation")
	}
	cancelled = false
	if !button.OnKey(woxui.KeyEvent{Key: woxui.KeyEscape, Down: true}) || !cancelled {
		t.Fatal("Escape did not cancel confirmation")
	}
}

func TestFormTableDeleteRequiresTwoActivations(t *testing.T) {
	state := &confirmIconButtonState{}
	if state.advanceConfirmation() {
		t.Fatal("first delete activation must only enter confirmation")
	}
	if !state.confirm {
		t.Fatal("first delete activation did not retain confirmation state")
	}
	if !state.advanceConfirmation() {
		t.Fatal("second delete activation must confirm deletion")
	}
	if state.confirm {
		t.Fatal("confirmed deletion must clear confirmation state")
	}
}

func TestFormTableDeleteConfirmationClearsOnMouseLeave(t *testing.T) {
	state := &confirmIconButtonState{hovered: true, confirm: true}
	state.setHovered(false)
	if state.hovered || state.confirm {
		t.Fatalf("delete state after mouse leave = hovered %v confirm %v, want both cleared", state.hovered, state.confirm)
	}
}

func TestConfirmIconButtonCustomSizeFallbackColorsAndTooltip(t *testing.T) {
	props := ConfirmIconButtonProps{
		ID:           "file.delete",
		Label:        "Delete file",
		ConfirmLabel: "Click again to delete",
		IdleIcon:     FormatGlyph("image-delete", 16, woxui.Color{R: 160, G: 160, B: 160, A: 255}),
		Width:        28,
		Height:       28,
		Radius:       6,
		Tooltip:      true,
	}
	idleButton := confirmIconButtonWithState(props, false, nil, nil).(woxwidget.Stateful).Widget.(IconButtonProps)
	if idleButton.Icon == nil {
		t.Fatal("expected non-nil Icon when only IdleIcon is provided so hover keeps the icon visible")
	}
	button := confirmIconButtonWithState(props, true, nil, nil).(woxwidget.Stateful).Widget.(IconButtonProps)
	if button.Width != 28 || button.Height != 28 || button.Radius != 6 {
		t.Fatalf("custom size/radius = (%v, %v, %v), want (28, 28, 6)", button.Width, button.Height, button.Radius)
	}
	if button.Background.A == 0 {
		t.Fatal("expected non-zero fallback error background color when Theme.Error is unset")
	}

	state := &confirmIconButtonState{}
	idleTooltip := state.Build(woxwidget.StateContext{}, props).(woxwidget.Stateful).Widget.(TooltipProps)
	if idleTooltip.Message != props.Label {
		t.Fatalf("idle tooltip = %q, want %q", idleTooltip.Message, props.Label)
	}
	state.confirm = true
	confirmTooltip := state.Build(woxwidget.StateContext{}, props).(woxwidget.Stateful).Widget.(TooltipProps)
	if confirmTooltip.Message != props.ConfirmLabel {
		t.Fatalf("confirm tooltip = %q, want %q", confirmTooltip.Message, props.ConfirmLabel)
	}
}
