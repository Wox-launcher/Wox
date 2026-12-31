package screenshot

import (
	"errors"
	"testing"
	"time"
)

func TestRecordingToolbarGripMovesOnlyTheToolbar(t *testing.T) {
	frame := FrameInfo{Size: Size{Width: recordingToolbarWidth, Height: recordingToolbarHeight}}
	initial := Rect{X: 500, Y: 460, Width: frame.Size.Width, Height: frame.Size.Height}
	selection := Rect{X: 100, Y: 100, Width: 800, Height: 300}
	state := &recordingToolbarState{expandedBounds: initial, frameSize: Size{Width: 1200, Height: 800}, selection: selection,
		session: &recordingSession{state: recordingStateSave, config: recordingSessionConfig{Now: time.Now}},
	}
	var applied Rect
	state.platform.setScrollBounds = func(_ *Window, bounds Rect, _ Size) error { applied = bounds; return nil }
	state.drawToolbar(&DisplayList{}, frame)
	grab := Point{X: 14, Y: 24}
	state.formatMenu = &recordingFormatMenu{owner: state}
	state.hoverTooltip = "Format (F)"
	state.toolbarPointer(PointerEvent{Kind: PointerDown, Button: PointerButtonPrimary, Position: grab})
	if !state.toolbarDrag.active || state.formatMenu != nil || state.hoverTooltip != "" {
		t.Fatal("grabbing the toolbar should dismiss the popup and hint")
	}
	state.toolbarPointer(PointerEvent{Kind: PointerLeave})
	state.toolbarPointer(PointerEvent{Kind: PointerMove, Position: Point{X: grab.X - 100, Y: grab.Y - 180}})
	state.toolbarPointer(PointerEvent{Kind: PointerUp, Button: PointerButtonPrimary, Position: Point{X: state.cancelRect.X + 10, Y: 24}})
	state.toolbarPointer(PointerEvent{Kind: PointerMove, Position: Point{X: 200, Y: 20}})
	want := initial
	want.X -= 100
	want.Y -= 180
	if state.toolbarDrag.active || state.cancelled || state.selection != selection || applied != want || state.expandedBounds != want || state.toolbarDrag.preferred != want {
		t.Fatalf("after drag: %+v, applied %+v, selection %+v", state.toolbarDrag, applied, state.selection)
	}
	menu := recordingFormatMenuBounds(Rect{Width: 1200, Height: 800}, state.expandedBounds, state.formatRect, 1, 184)
	if menu.X+menu.Width/2 != want.X+state.formatRect.X+state.formatRect.Width/2 {
		t.Fatalf("format menu did not follow: %+v", menu)
	}
	if live, _, collapse := state.recordingToolbarBounds(want, true); collapse || screenshotEditorRectsOverlap(live, selection) {
		t.Fatalf("unsafe capture placement: %+v", live)
	}
	if restored, _, _ := state.recordingToolbarBounds(want, false); restored != want {
		t.Fatalf("preview did not restore the user's placement: %+v", restored)
	}
}

func TestRecordingGripTracksDesktopAcrossDPIs(t *testing.T) {
	left := Rect{X: -1800, Y: -200, Width: 1700, Height: 1200}
	right := Rect{Width: 1400, Height: 900}
	initial := Rect{X: 200, Y: 100, Width: recordingToolbarWidth, Height: recordingToolbarHeight}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		pointer := Point{X: -1400, Y: 100}
		state := &recordingToolbarState{
			expandedBounds: initial,
			editor: &screenshotEditorOverlayState{chromeScale: func(r Rect) float32 {
				if r.X < 0 {
					return scale
				}
				return 1
			}},
			platform: screenshotEditorPlatform{
				recordingWorkAreas: []Rect{left, right},
				cursorPosition:     func() *Point { return &pointer },
				setScrollBounds:    func(*Window, Rect, Size) error { return nil },
			},
		}
		state.drawToolbar(&DisplayList{}, FrameInfo{Size: Size{Width: initial.Width, Height: initial.Height}})
		state.toolbarPointer(PointerEvent{Kind: PointerDown, Button: PointerButtonPrimary, Position: Point{X: 14, Y: 24}})
		move := PointerEvent{Kind: PointerMove, Position: Point{X: 105, Y: 12}}
		state.toolbarPointer(move)
		state.toolbarPointer(move)
		want := Rect{X: pointer.X - 14*scale, Y: pointer.Y - 24*scale, Width: recordingToolbarWidth * scale, Height: recordingToolbarHeight * scale}
		if state.expandedBounds != want {
			t.Fatalf("scale %v: got %+v want %+v", scale, state.expandedBounds, want)
		}
		pointer = Point{X: -50, Y: -300}
		state.toolbarPointer(move)
		bar := state.expandedBounds
		if bar.Y != left.Y+8*scale || bar.X+bar.Width != left.X+left.Width-8*scale {
			t.Fatalf("bar in display gap: %+v", bar)
		}
		pointer = Point{X: 214, Y: 124}
		state.toolbarPointer(move)
		if state.expandedBounds != initial {
			t.Fatalf("failed to return to original display: %+v", state.expandedBounds)
		}
	}
}

func TestRecordingGripRespectsActiveCropAndCompactButtons(t *testing.T) {
	state := &recordingToolbarState{frameSize: Size{Width: 1100, Height: 800}, selection: Rect{X: 100, Y: 100, Width: 800, Height: 350},
		expandedBounds: Rect{X: 200, Y: 500, Width: recordingToolbarWidth, Height: recordingToolbarHeight}, session: &recordingSession{state: recordingStateRecording, config: recordingSessionConfig{Now: time.Now}}}
	original := state.expandedBounds
	state.platform.setScrollBounds = func(*Window, Rect, Size) error { return nil }
	state.drawToolbar(&DisplayList{}, FrameInfo{Size: Size{Width: original.Width, Height: original.Height}})
	state.toolbarPointer(PointerEvent{Kind: PointerDown, Button: PointerButtonPrimary, Position: Point{X: 14, Y: 24}})
	state.toolbarPointer(PointerEvent{Kind: PointerMove, Position: Point{X: 34, Y: -150}})
	if state.expandedBounds != original {
		t.Fatal("toolbar entered the live crop")
	}
	state.toolbarPointer(PointerEvent{Kind: PointerMove, Position: Point{X: 34, Y: 24}})
	if state.expandedBounds.X != original.X+20 {
		t.Fatal("safe drag was blocked")
	}
	state.platform.setScrollBounds = func(*Window, Rect, Size) error { return errors.New("move failed") }
	state.toolbarPointer(PointerEvent{Kind: PointerMove, Position: Point{X: 84, Y: 24}})
	if state.expandedBounds.X != original.X+20 {
		t.Fatal("failed move changed the menu anchor")
	}
	state.toolbarPointer(PointerEvent{Kind: PointerUp, Button: PointerButtonPrimary})
	state.collapsed = true
	state.drawToolbar(&DisplayList{}, FrameInfo{Size: Size{Width: 88, Height: 48}})
	if state.gripRect.Width != 0 || state.handleToolbarGrip(PointerEvent{Kind: PointerDown, Button: PointerButtonPrimary, Position: Point{X: 14, Y: 24}}) {
		t.Fatal("compact pause button intercepted by grip")
	}
}
