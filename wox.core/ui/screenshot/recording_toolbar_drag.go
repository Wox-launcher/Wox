package screenshot

// The grab offset is in unscaled toolbar units so the same dot stays under the
// pointer when the native window moves to a monitor with a different DPI.
type recordingToolbarDrag struct {
	active    bool
	grab      Point
	preferred Rect
}

// A placement over the preview is valid while idle. Move it out of the crop
// before starting or resuming, then restore the user's position on pause.
func (state *recordingToolbarState) prepareDraggedToolbar() (bool, error) {
	state.mu.Lock()
	preferred, selection := state.toolbarDrag.preferred, state.selection
	state.mu.Unlock()
	if preferred.Width == 0 {
		return false, nil
	}
	return screenshotEditorRectsOverlap(preferred, selection), state.positionToolbar(true)
}

// Drag events belong to the moving native window, including the release over
// another button. A leave during pointer capture must not end the gesture.
func (state *recordingToolbarState) handleToolbarGrip(event PointerEvent) bool {
	state.mu.Lock()
	bar := state.expandedBounds
	over := !state.collapsed && state.runtimeDialog == nil && !state.cancelled && screenshotEditorRectContains(state.gripRect, event.Position)
	drag := &state.toolbarDrag
	start := event.Kind == PointerDown && event.Button == PointerButtonPrimary && over
	if start {
		scale := max(float32(1), bar.Height/recordingToolbarHeight)
		drag.grab = Point{X: event.Position.X / scale, Y: event.Position.Y / scale}
		drag.active = true
	}
	active, grab := drag.active, drag.grab
	if event.Kind == PointerUp {
		drag.active = false
	}
	moving := drag.active
	state.mu.Unlock()
	if start {
		state.closeFormatMenu()
		state.hideToolbarHint()
	}
	if state.window != nil && (active || event.Kind == PointerMove || event.Kind == PointerEnter || event.Kind == PointerLeave) {
		cursor := PointerCursorDefault
		if moving || (over && event.Kind != PointerLeave) {
			cursor = PointerCursorMove
		}
		_ = state.window.SetPointerCursor(cursor)
	}
	if !active || event.Kind != PointerMove {
		return active
	}
	// Prefer the desktop position: queued moves can still refer to the old
	// window origin. Compositors without pointer queries supply local deltas.
	pointer := Point{X: bar.X + event.Position.X, Y: bar.Y + event.Position.Y}
	if state.platform.cursorPosition != nil {
		if current := state.platform.cursorPosition(); current != nil {
			pointer = *current
		}
	}
	next := state.draggedToolbarBounds(pointer, grab, bar)
	if next == bar {
		return true
	}
	if err := setScreenshotScrollingWindowBounds(state.window, state.platform, next, state.frameSize); err != nil {
		return true
	}
	state.mu.Lock()
	state.expandedBounds = next
	state.toolbarDrag.preferred = next
	state.mu.Unlock()
	_ = state.window.Invalidate()
	if state.border != nil {
		_ = state.border.Invalidate()
	}
	return true
}

// Clamp against the destination work area, not the virtual desktop bounding
// box, which may include gaps between displays.
func (state *recordingToolbarState) draggedToolbarBounds(pointer, grab Point, previous Rect) Rect {
	displays := state.platform.recordingWorkAreas
	if len(displays) == 0 {
		displays = state.platform.displayCandidates
	}
	frame := screenshotEditorToolbarFrame(previous, Rect{Width: state.frameSize.Width, Height: state.frameSize.Height}, displays)
	for _, display := range displays {
		if screenshotEditorRectContains(display, pointer) {
			frame = display
			break
		}
	}
	scale := max(float32(1), previous.Height/recordingToolbarHeight)
	if state.editor != nil && state.editor.chromeScale != nil {
		scale = max(float32(1), state.editor.chromeScale(frame))
	}
	width, height := recordingToolbarWidth*scale, recordingToolbarHeight*scale
	if width+16*scale > frame.Width || height+16*scale > frame.Height {
		return previous
	}
	origin := clampScreenshotEditorToolbarOrigin(Point{X: pointer.X - frame.X - grab.X*scale, Y: pointer.Y - frame.Y - grab.Y*scale}, width, height, Size{Width: frame.Width, Height: frame.Height}, scale)
	next := Rect{X: frame.X + origin.X, Y: frame.Y + origin.Y, Width: width, Height: height}
	switch state.recordingStatus() {
	case recordingStatePreparing, recordingStateCountdown, recordingStateRecording:
		if screenshotEditorRectsOverlap(next, state.selection) {
			return previous
		}
	}
	return next
}
