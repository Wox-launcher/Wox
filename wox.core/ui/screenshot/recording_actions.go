package screenshot

import "strings"

const (
	recordingKeyRestart  Key = "r"
	recordingKeyPointer  Key = "c"
	recordingKeyKeypress Key = "k"
	recordingKeySave     Key = "s"
	recordingKeyFormat   Key = "f"
)

// Each button has one local shortcut. The same binding drives hover, clicks and
// keyboard activation, including slots that change meaning after a take.
type recordingButton struct {
	rect    Rect
	key     Key
	label   string
	enabled bool
}

// Called with state.mu held. Locked capture options still identify themselves.
func (state *recordingToolbarState) toolbarButtons(status recordingState) []recordingButton {
	controls := recordingControlsFor(status, state.finishing)
	labels := state.options.RecordingTooltips
	primary := labels.Start
	switch status {
	case recordingStateRecording:
		primary = labels.Pause
	case recordingStatePaused:
		primary = labels.Resume
	case recordingStateSave:
		primary = labels.Play
		if state.previewPlaying {
			primary = labels.Pause
		}
	}
	play := recordingButton{state.primaryRect, KeySpace, primary, controls.primary}
	stop := recordingButton{state.finishRect, KeyEnter, labels.Finish, controls.finish}
	if state.collapsed {
		if state.collapsedBounds.Width > 0 && state.collapsedBounds.Height > 0 {
			play.rect, stop.rect = recordingCompactToolbarButtons(Size{Width: state.collapsedBounds.Width, Height: state.collapsedBounds.Height})
		}
		play.enabled = controls.primary && status == recordingStateRecording
		return []recordingButton{play, stop}
	}
	restart := recordingButton{state.restartRect, recordingKeyRestart, labels.Restart, controls.restart}
	cancel := recordingButton{state.cancelRect, KeyEscape, labels.Cancel, controls.cancel}
	if status == recordingStateSave {
		format := recordingButton{state.formatRect, recordingKeyFormat, labels.Format, controls.finish}
		save := recordingButton{state.finishRect, recordingKeySave, labels.Save, controls.finish}
		return []recordingButton{play, restart, format, save, cancel}
	}
	pointer := recordingButton{state.pointerRect, recordingKeyPointer, labels.ShowPointer, controls.options}
	keys := recordingButton{state.keypressRect, recordingKeyKeypress, labels.ShowKeypress, controls.options}
	if state.keyboardUnavailable != "" {
		keys.enabled, keys.label = false, state.keyboardUnavailable
	}
	return []recordingButton{play, restart, pointer, keys, stop, cancel}
}

// Only advertise shortcuts that are usable in the current phase.
func (button recordingButton) tooltip() string {
	if !button.enabled || button.label == "" {
		return button.label
	}
	shortcut := strings.ToUpper(string(button.key))
	switch button.key {
	case KeySpace:
		shortcut = "Space"
	case KeyEscape:
		shortcut = "Esc"
	case KeyEnter:
		shortcut = "Enter"
	}
	return screenshotEditorTooltipWithShortcut(button.label, "", shortcut)
}

// Only the focused toolbar receives these bindings. The passive global keyboard
// listener must never turn typing in a recorded application into toolbar actions.
func (state *recordingToolbarState) toolbarKey(event KeyEvent) bool {
	state.mu.Lock()
	dialog, menu := state.runtimeDialog, state.formatMenu
	state.mu.Unlock()
	if dialog != nil && dialog.host != nil {
		return dialog.host.Key(event)
	}
	if menu != nil {
		return menu.key(event)
	}
	if !event.Down || event.Repeat || event.Composing || event.Key == "" {
		return false
	}
	if event.Key == recordingKeySave && event.Modifiers != 0 {
		if !event.Modifiers.HasPrimary() || (event.Modifiers != KeyModifierControl && event.Modifiers != KeyModifierMeta) {
			return false
		}
	} else if event.Modifiers != 0 {
		return false
	}
	// Escape also cancels an export or dismisses the compact toolbar.
	if event.Key == KeyEscape {
		state.hideToolbarHint()
		state.cancel()
		return true
	}
	return state.activateToolbarButton(event.Key, Point{})
}

// Resolve the current action again on activation, since the countdown or preview
// can advance between a hover event and the corresponding press.
func (state *recordingToolbarState) activateToolbarButton(key Key, point Point) bool {
	state.mu.Lock()
	if state.finishing || state.cancelled || state.runtimeDialog != nil {
		state.mu.Unlock()
		return false
	}
	status := recordingStateReady
	if state.session != nil {
		status = state.session.currentState()
	}
	var action Key
	for _, button := range state.toolbarButtons(status) {
		if button.enabled && (button.key == key || (key == "" && screenshotEditorRectContains(button.rect, point))) {
			action = button.key
			break
		}
	}
	switch action {
	case recordingKeyPointer:
		state.showPointer = !state.showPointer
	case recordingKeyKeypress:
		state.showKeypress = !state.showKeypress
		if !state.showKeypress {
			state.resetRecordingKeyChord()
		}
	}
	state.mu.Unlock()
	if action == "" {
		return false
	}
	state.hideToolbarHint()
	switch action {
	case KeySpace:
		state.primaryAction(status)
	case recordingKeyRestart:
		state.restart()
	case recordingKeyFormat:
		state.openFormatMenu()
	case recordingKeySave, KeyEnter:
		state.finish()
	case KeyEscape:
		state.cancel()
	case recordingKeyPointer, recordingKeyKeypress:
		_ = state.window.Invalidate()
	}
	return true
}

// tooltipAt uses the live button labels, including locked options without shortcuts.
func (state *recordingToolbarState) tooltipAt(point Point, current recordingState) (Rect, string) {
	for _, button := range state.toolbarButtons(current) {
		if screenshotEditorRectContains(button.rect, point) && (button.enabled || button.key == recordingKeyPointer || button.key == recordingKeyKeypress) {
			return button.rect, button.tooltip()
		}
	}
	return Rect{}, ""
}
