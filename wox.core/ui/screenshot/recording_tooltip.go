package screenshot

// Measure on the toolbar's display, even when the selection spans multiple displays.
// A live capture may include overlays, so try the other side and then the ends
// of the toolbar before suppressing a hint with no safe placement.
func recordingHintBounds(window *Window, display, bar, anchor, selection Rect, text string, scale float32, capturing bool) Rect {
	bar.X -= display.X
	bar.Y -= display.Y
	selection.X -= display.X
	selection.Y -= display.Y
	frame := Size{Width: display.Width, Height: display.Height}
	hint := recordingToolbarTooltipLocalRect(window, frame, bar, anchor, selection, Point{}, text, scale)
	if hint.Width <= 0 {
		return Rect{}
	}
	gap := 4 * scale
	above, below := hint, hint
	above.Y, below.Y = bar.Y-hint.Height-gap, bar.Y+bar.Height+gap
	left, right := hint, hint
	left.X, right.X = bar.X-hint.Width-gap, bar.X+bar.Width+gap
	left.Y = min(max(gap, bar.Y+anchor.Y+(anchor.Height-hint.Height)/2), frame.Height-hint.Height-gap)
	right.Y = left.Y
	for _, candidate := range []Rect{hint, above, below, left, right} {
		if candidate.X < 0 || candidate.Y < 0 || candidate.X+candidate.Width > frame.Width || candidate.Y+candidate.Height > frame.Height || screenshotEditorRectsOverlap(bar, candidate) {
			continue
		}
		if capturing && screenshotEditorRectsOverlap(selection, candidate) {
			continue
		}
		candidate.X += display.X
		candidate.Y += display.Y
		return candidate
	}
	return Rect{}
}

// The popup is owned by the UI thread. It stays independent of the border and
// preview windows, which are hidden or replaced during a take.
func (state *recordingToolbarState) updateToolbarHint(event PointerEvent) {
	state.mu.Lock()
	status := recordingStateReady
	if state.session != nil {
		status = state.session.currentState()
	}
	var anchor Rect
	var text string
	if event.Kind != PointerLeave && !state.finishing && !state.cancelled && state.runtimeDialog == nil && state.formatMenu == nil {
		anchor, text = state.tooltipAt(event.Position, status)
	}
	if anchor == state.hoverTooltipRect && text == state.hoverTooltip {
		state.mu.Unlock()
		return
	}
	state.hoverTooltipRect, state.hoverTooltip = anchor, text
	bar, selection := state.expandedBounds, state.selection
	scale := max(float32(1), bar.Height/recordingToolbarHeight)
	if state.collapsed {
		bar = state.collapsedBounds
	}
	state.mu.Unlock()
	_ = state.window.Invalidate()
	if state.window == nil || text == "" || state.options.WindowManager == nil {
		_ = state.hintWindow.Hide()
		return
	}
	displays := state.platform.recordingWorkAreas
	if len(displays) == 0 {
		displays = state.platform.displayCandidates
	}
	display := screenshotEditorToolbarFrame(bar, Rect{Width: state.frameSize.Width, Height: state.frameSize.Height}, displays)
	bounds := recordingHintBounds(state.window, display, bar, anchor, selection, text, scale, status == recordingStateRecording || status == recordingStateCountdown)
	if bounds.Width <= 0 {
		_ = state.hintWindow.Hide()
		return
	}
	if state.hintWindow == nil {
		popup, created, err := state.options.WindowManager.Open("wox.screenshot.recording.hint", WindowOptions{
			Title: "Wox Recording Tooltip", Role: WindowRoleScreenshot, Size: Size{Width: bounds.Width, Height: bounds.Height},
			Nonactivating: true, Topmost: true, ExcludeFromCapture: true, OnFrame: state.drawToolbarHint,
		})
		if err != nil || !created {
			return
		}
		if err = popup.Window().SetPointerPassthrough(true); err != nil {
			_ = popup.Close()
			return
		}
		_ = popup.Window().SetFontFamily(state.options.FontFamily)
		state.hintWindow = popup
	}
	window := state.hintWindow.Window()
	if err := setScreenshotScrollingWindowBounds(window, state.platform, bounds, state.frameSize); err != nil {
		_ = state.hintWindow.Hide()
		return
	}
	_ = window.Invalidate()
	if state.hintWindow.Lifecycle() != WindowLifecycleVisible {
		_, _ = state.hintWindow.ShowInactive()
	}
}

func (state *recordingToolbarState) hideToolbarHint() {
	state.updateToolbarHint(PointerEvent{Kind: PointerLeave})
}

// Reuse the editor's typography, padding and background in popup-local coordinates.
func (state *recordingToolbarState) drawToolbarHint(list *DisplayList, frame FrameInfo) {
	state.mu.Lock()
	text := state.hoverTooltip
	scale := max(float32(1), state.expandedBounds.Height/recordingToolbarHeight)
	state.mu.Unlock()
	list.Clear(Color{})
	drawScreenshotEditorToolTooltipAt(list, state.window, Rect{Width: frame.Size.Width, Height: frame.Size.Height}, text, scale)
}
