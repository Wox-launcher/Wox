package screenshot

import (
	"testing"
	"time"

	"wox/util/keyboard"
)

func TestRecordingToolbarHintBindings(t *testing.T) {
	state := &recordingToolbarState{options: ScreenshotOptions{RecordingTooltips: RecordingTooltips{
		Start: "Start", Pause: "Pause", Resume: "Resume", Restart: "Restart", ShowPointer: "Cursor", ShowKeypress: "Keys",
		Finish: "Stop", Cancel: "Cancel", Play: "Play", Save: "Save", Format: "Format",
	}}}
	for _, tc := range []struct {
		status  recordingState
		playing bool
		want    []string
	}{
		{recordingStateReady, false, []string{"Start (Space)", "", "Cursor (C)", "Keys (K)", "", "Cancel (Esc)"}},
		{recordingStateRecording, false, []string{"Pause (Space)", "Restart (R)", "Cursor", "Keys", "Stop (Enter)", "Cancel (Esc)"}},
		{recordingStatePaused, false, []string{"Resume (Space)", "Restart (R)", "Cursor", "Keys", "Stop (Enter)", "Cancel (Esc)"}},
		{recordingStateSave, false, []string{"Play (Space)", "Restart (R)", "Format (F)", "Save (S)", "Cancel (Esc)"}},
		{recordingStateSave, true, []string{"Pause (Space)", "Restart (R)", "Format (F)", "Save (S)", "Cancel (Esc)"}},
	} {
		state.session = &recordingSession{state: tc.status, config: recordingSessionConfig{Now: time.Now}}
		state.previewPlaying = tc.playing
		state.drawToolbar(&DisplayList{}, FrameInfo{Size: Size{Width: recordingToolbarWidth, Height: recordingToolbarHeight}})
		buttons := state.toolbarButtons(tc.status)
		if len(buttons) != len(tc.want) {
			t.Fatalf("status %v: %d buttons", tc.status, len(buttons))
		}
		for i, b := range buttons {
			_, text := state.tooltipAt(Point{X: b.rect.X + 5, Y: b.rect.Y + 5}, tc.status)
			if text != tc.want[i] {
				t.Errorf("status %v, button %d: got %q want %q", tc.status, i, text, tc.want[i])
			}
		}
	}
}

func TestRecordingToolbarShortcutsStayLocal(t *testing.T) {
	state := &recordingToolbarState{}
	host := &screenshotEditorWindowHost{state: &screenshotEditorOverlayState{recordingUI: state}}
	if !host.key(KeyEvent{Key: "c", Down: true}) || !state.showPointer || !host.key(KeyEvent{Key: "k", Down: true}) || !state.showKeypress {
		t.Fatal("focused toolbar shortcuts did not toggle the recording options")
	}
	for _, event := range []KeyEvent{{Key: "c"}, {Key: "c", Down: true, Repeat: true}, {Key: "c", Down: true, Composing: true}, {Key: "c", Down: true, Modifiers: KeyModifierControl}, {Key: "k", Down: true, Modifiers: KeyModifierShift}, {Key: "r", Down: true}, {Key: KeyEnter, Down: true}} {
		if host.key(event) {
			t.Errorf("handled unavailable action or modified event: %+v", event)
		}
	}
	state.rawKey(keyboard.RawKeyEvent{Type: keyboard.EventTypeKeyDown, Key: keyboard.KeyC, Character: "c"})
	if !state.showPointer || !state.showKeypress || len(state.keycaps) != 1 {
		t.Fatal("passive input should only add a keycap")
	}
	state.keyboardUnavailable = "Access denied"
	if host.key(KeyEvent{Key: "k", Down: true}) {
		t.Fatal("unavailable keyboard toggled")
	}
	state.session = &recordingSession{state: recordingStateRecording, config: recordingSessionConfig{Now: time.Now}}
	if host.key(KeyEvent{Key: "c", Down: true}) || host.key(KeyEvent{Key: "k", Down: true}) {
		t.Fatal("capture options should be locked")
	}
	for _, status := range []recordingState{recordingStatePaused, recordingStateRecording} {
		if !host.key(KeyEvent{Key: KeySpace, Down: true}) || state.recordingStatus() != status {
			t.Fatalf("space did not transition to %v", status)
		}
	}
	state.formatMenu = &recordingFormatMenu{owner: state}
	if !host.key(KeyEvent{Key: KeyEscape, Down: true}) || state.formatMenu != nil || state.cancelled {
		t.Fatal("Escape should dismiss only the active menu")
	}
}

func TestRecordingEnterStopsCompactTake(t *testing.T) {
	state, encoder := newRecordingToolbarStopTestState()
	if !state.toolbarKey(KeyEvent{Key: KeyEnter, Down: true}) {
		t.Fatal("Enter did not stop recording")
	}
	verifyRecordingToolbarStopped(t, state, encoder)
}

func TestRecordingToolbarHintAvoidsCapture(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		display := Rect{X: -1200 * scale, Y: -50 * scale, Width: 1200 * scale, Height: 800 * scale}
		bar := Rect{X: -600 * scale, Y: 500 * scale, Width: recordingToolbarWidth * scale, Height: recordingToolbarHeight * scale}
		anchor := Rect{X: 110 * scale, Y: 4 * scale, Width: 40 * scale, Height: 40 * scale}
		selection := Rect{X: display.X, Y: display.Y, Width: display.Width, Height: 534 * scale}
		hint := recordingHintBounds(nil, display, bar, anchor, selection, "Pause (Space)", scale, true)
		if hint.Width <= 0 || hint.Y < bar.Y+bar.Height || screenshotEditorRectsOverlap(hint, selection) || hint.X+hint.Width/2 != bar.X+anchor.X+anchor.Width/2 {
			t.Fatalf("unsafe hint placement at %g: %+v", scale, hint)
		}
		if got := recordingHintBounds(nil, display, bar, anchor, display, "Pause (Space)", scale, true); got.Width > 0 {
			t.Fatalf("hint overlaps fullscreen recording: %+v", got)
		}
		if got := recordingHintBounds(nil, display, bar, anchor, selection, "Play (Space)", scale, false); got.Width <= 0 || got.Y >= bar.Y {
			t.Fatalf("expected screenshot placement for playback: %+v", got)
		}
	}
}

func TestRecordingHintNeverReplacesClock(t *testing.T) {
	state := &recordingToolbarState{session: &recordingSession{state: recordingStateRecording, config: recordingSessionConfig{Now: time.Now}}}
	frame := FrameInfo{Size: Size{Width: recordingToolbarWidth, Height: recordingToolbarHeight}}
	normal, hover := &DisplayList{}, &DisplayList{}
	state.drawToolbar(normal, frame)
	state.hoverTooltip = "Pause (Space)"
	state.drawToolbar(hover, frame)
	if err := normal.Compare(hover); err != nil {
		t.Fatalf("tooltip changed the clock: %v", err)
	}
}
