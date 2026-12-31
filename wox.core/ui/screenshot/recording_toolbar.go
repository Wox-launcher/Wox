package screenshot

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxwidget "wox/ui/widget"
)

const (
	recordingToolbarButton    = float32(40)
	recordingToolbarHeight    = float32(screenshotToolbarHeight)
	recordingToolbarTimeWidth = float32(76)
	recordingToolbarWidth     = screenshotToolbarGripWidth + recordingToolbarTimeWidth + 3*screenshotToolbarGroupGap + 6*recordingToolbarButton
	recordingCompactWidth     = 2*recordingToolbarButton + 8
)

var (
	recordingInk      = Color{R: 245, G: 245, B: 247, A: 255}
	recordingDisabled = Color{R: 103, G: 103, B: 109, A: 255}
	recordingBlue     = Color{R: 98, G: 176, B: 255, A: 255}
	recordingSelected = Color{R: 30, G: 57, B: 87, A: 255}
	recordingRed      = Color{R: 255, G: 94, B: 97, A: 255}
)

// Keep the three pairs of controls stationary when the two capture options become a format picker.
func recordingToolbarControlLayout(scale float32) (panel, timeRect, primary, restart, pointer, keypress, finish, cancel Rect) {
	if scale <= 0 {
		scale = 1
	}
	panel = Rect{Width: recordingToolbarWidth * scale, Height: recordingToolbarHeight * scale}
	timeRect = Rect{X: screenshotToolbarGripWidth * scale, Width: recordingToolbarTimeWidth * scale, Height: panel.Height}
	button := func(index int) Rect {
		x := screenshotToolbarGripWidth + recordingToolbarTimeWidth + screenshotToolbarGroupGap/2 + float32(index)*recordingToolbarButton + float32(index/2)*screenshotToolbarGroupGap
		return Rect{X: x * scale, Y: (recordingToolbarHeight - recordingToolbarButton) * scale / 2, Width: recordingToolbarButton * scale, Height: recordingToolbarButton * scale}
	}
	return panel, timeRect, button(0), button(1), button(2), button(3), button(4), button(5)
}

// Split at the center so there is no dead zone between the two edge controls.
func recordingCompactToolbarButtons(size Size) (pause, stop Rect) {
	if size.Width > size.Height {
		width := size.Width / 2
		return Rect{Width: width, Height: size.Height}, Rect{X: width, Width: width, Height: size.Height}
	}
	height := size.Height / 2
	return Rect{Width: size.Width, Height: height}, Rect{Y: height, Width: size.Width, Height: height}
}

// The same availability rules drive clicks, hover feedback and disabled ink.
type recordingControls struct {
	primary, restart, options, finish, cancel bool
}

// Preparation and countdown both precede capture, but only countdown can be restarted.
func recordingControlsFor(status recordingState, finishing bool) recordingControls {
	if finishing || status == recordingStateFinalizing || status == recordingStateClosed {
		return recordingControls{}
	}
	active := status == recordingStateRecording || status == recordingStatePaused || status == recordingStateSave
	take := active || status == recordingStateCountdown || status == recordingStateError
	return recordingControls{primary: active || status == recordingStateReady, restart: take, options: status == recordingStateReady, finish: take, cancel: true}
}

// drawToolbar publishes the same scaled slots used by the pointer handler before painting.
func (state *recordingToolbarState) drawToolbar(list *DisplayList, frame FrameInfo) {
	scale := frame.Size.Height / recordingToolbarHeight
	if scale <= 0 {
		scale = 1
	}
	panel, clock, primary, restart, pointer, keyboard, finish, cancel := recordingToolbarControlLayout(scale)
	panel.Width = frame.Size.Width
	state.mu.Lock()
	session := state.session
	status := recordingStateReady
	if session != nil {
		status = session.currentState()
	}
	collapsed, finishing := state.collapsed, state.finishing
	// The file is finalized before the first preview frame is decoded.
	if status == recordingStateSave && finishing && state.exportCancel == nil && state.previewPoster == nil {
		status = recordingStateFinalizing
	}
	playing, started := state.previewPlaying, state.previewStarted
	showPointer, showKeys, keysAvailable := state.showPointer, state.showKeypress, state.keyboardUnavailable == ""
	format, open := state.exportFormat, state.formatMenu != nil
	hovered := state.hoverTooltipRect
	grip := screenshotEditorToolbarGripRect(panel, scale)
	optionsX := pointer.X
	picker := Rect{}
	if status == recordingStateSave {
		picker = pointer
		picker.Width += keyboard.Width
		pointer, keyboard = Rect{}, Rect{}
	}
	if collapsed {
		grip = Rect{}
		panel.Height = frame.Size.Height
		scale = max(float32(1), min(panel.Height, panel.Width)/recordingToolbarHeight)
		if state.expandedBounds.Height > 0 {
			scale = state.expandedBounds.Height / recordingToolbarHeight
		}
		primary, finish = recordingCompactToolbarButtons(frame.Size)
	}
	state.gripRect = grip
	state.primaryRect, state.restartRect = primary, restart
	state.pointerRect, state.keypressRect, state.formatRect = pointer, keyboard, picker
	state.finishRect, state.cancelRect = finish, cancel
	state.mu.Unlock()

	list.Clear(Color{})
	drawScreenshotToolbarSurface(list, panel, scale)
	controls := recordingControlsFor(status, finishing)
	button := func(rect Rect, name string, ink Color, enabled bool) {
		if !enabled {
			ink = recordingDisabled
		}
		hover := enabled && hovered == rect
		if collapsed {
			// Keep compact glyphs on the same pitch while extending hit targets to the edges.
			if panel.Width > panel.Height {
				if rect.X == 0 {
					rect.X += rect.Width - recordingToolbarButton*scale
				}
				rect.Width = recordingToolbarButton * scale
			} else {
				if rect.Y == 0 {
					rect.Y += rect.Height - recordingToolbarButton*scale
				}
				rect.Height = recordingToolbarButton * scale
			}
		}
		drawScreenshotToolbarButton(list, rect, scale, false, hover)
		drawScreenshotEditorToolbarIcon(list, name, rect, ink, scale)
	}
	if collapsed {
		button(primary, icons.ScreenshotPause, recordingInk, controls.primary && status == recordingStateRecording)
		button(finish, icons.ScreenshotStop, recordingRed, controls.finish)
		return
	}
	drawScreenshotToolbarGrip(list, grip, scale)
	for _, x := range []float32{primary.X, optionsX, finish.X} {
		drawScreenshotToolbarDivider(list, x-screenshotToolbarGroupGap*scale/2, panel.Height/2, scale)
	}
	var duration, remaining time.Duration
	if session != nil {
		duration = session.EffectiveDuration()
		remaining = session.CountdownRemaining()
	}
	if playing {
		if started.IsZero() {
			duration = 0
		} else {
			duration = min(duration, time.Since(started))
		}
	}
	state.drawRecordingClock(list, clock, status, duration, remaining, scale)
	switch status {
	case recordingStatePreparing, recordingStateFinalizing:
		slot := screenshotEditorToolbarIconRect(primary, 20, scale)
		img := woxcomponent.IconImage(icons.ControlLoading, slot.Width, recordingBlue)
		if img != nil {
			list.DrawRotatedImage(img, slot, float32(time.Now().UnixMilli()%1000)*2*math.Pi/1000)
		}
	case recordingStateCountdown:
		ring := screenshotEditorToolbarIconRect(primary, 22, scale)
		progress := int(remaining * 100 / max(session.config.Countdown, remaining, time.Nanosecond))
		woxwidget.PaintStateless(state.window, woxcomponent.WoxProgressIndicator(ring.Width, progress, false, recordingBlue), list, ring)
		drawRecordingLabel(list, state.window, primary, strconv.Itoa(int((remaining+time.Second-1)/time.Second)), 11*scale, recordingInk)
	case recordingStateError:
		drawScreenshotEditorToolbarIcon(list, icons.ScreenshotError, primary, recordingRed, scale)
	case recordingStateRecording:
		button(primary, icons.ScreenshotPause, recordingInk, controls.primary)
	case recordingStatePaused:
		button(primary, icons.ScreenshotPlay, recordingBlue, controls.primary)
	case recordingStateSave:
		if playing {
			button(primary, icons.ScreenshotPause, recordingInk, controls.primary)
		} else {
			button(primary, icons.ScreenshotPlay, recordingInk, controls.primary)
		}
	default:
		button(primary, icons.ScreenshotRecord, recordingRed, controls.primary)
	}
	button(restart, icons.ScreenshotRestart, recordingInk, controls.restart)
	if status == recordingStateSave {
		drawRecordingFormatTrigger(list, state.window, picker, format, !controls.finish, open, hovered == picker, scale)
		button(finish, icons.ControlDownload, Color{R: 73, G: 227, B: 137, A: 255}, controls.finish)
	} else {
		toggle := func(rect Rect, name string, on, available bool) {
			if !on {
				button(rect, name, recordingInk, available)
				return
			}
			background, ink := recordingSelected, recordingBlue
			if !available {
				background, ink = Color{R: 32, G: 45, B: 60, A: 255}, Color{R: 102, G: 134, B: 169, A: 255}
			}
			list.FillRoundedRect(screenshotEditorToolbarIconRect(rect, 36, scale), 8*scale, background)
			drawScreenshotEditorToolbarIcon(list, name, rect, ink, scale)
		}
		toggle(pointer, icons.ScreenshotCursorToggle, showPointer, controls.options)
		toggle(keyboard, icons.ScreenshotKeyboard, showKeys, controls.options && keysAvailable)
		color := recordingRed
		if status == recordingStateCountdown {
			color = recordingInk
		}
		button(finish, icons.ScreenshotStop, color, controls.finish)
	}
	button(cancel, icons.ControlClose, Color{R: 209, G: 209, B: 214, A: 255}, controls.cancel)
}

// Center status text with native font metrics, including CJK fallback fonts.
func drawRecordingLabel(list *DisplayList, window woxwidget.HostServices, rect Rect, label string, size float32, color Color) {
	woxwidget.PaintStateless(window, woxwidget.TextBlock{
		Value: label, Width: rect.Width, Height: rect.Height, LineHeight: rect.Height,
		MaxLines: 1, Centered: true, AlignmentY: 0.5, Style: TextStyle{Size: size, Weight: FontWeightSemibold}, Color: color,
	}, list, rect)
}

// Keep the clock's digit positions stable as the timer advances.
func (state *recordingToolbarState) drawRecordingClock(list *DisplayList, clock Rect, status recordingState, duration, remaining time.Duration, scale float32) {
	labels := state.options.RecordingTooltips
	ink := recordingInk
	var label string
	switch status {
	case recordingStatePreparing:
		label = labels.Preparing
	case recordingStateFinalizing:
		label = labels.Processing
	case recordingStateError:
		label, ink = labels.Failed, recordingRed
	case recordingStateCountdown:
		duration = (remaining + time.Second - 1) / time.Second * time.Second
		ink = recordingBlue
	case recordingStateRecording, recordingStatePaused:
		marker := Rect{X: clock.X + 9.5*scale, Y: clock.Height/2 - 3.5*scale, Width: 7 * scale, Height: 7 * scale}
		if status == recordingStateRecording {
			list.FillRoundedRect(marker, marker.Width/2, recordingRed)
		} else {
			drawScreenshotEditorToolbarIconSized(list, icons.ScreenshotPause, marker, Color{R: 255, G: 196, B: 104, A: 255}, scale, 12)
		}
		clock.X += 14 * scale
		clock.Width -= 14 * scale
	}
	if label != "" {
		size := 13 * scale
		if width := screenshotEditorMeasuredTextWidth(state.window, label, TextStyle{Size: size, Weight: FontWeightSemibold}); width > clock.Width-8*scale {
			size *= (clock.Width - 8*scale) / width
		}
		drawRecordingLabel(list, state.window, clock, label, size, ink)
		return
	}
	text := formatRecordingDuration(duration)
	cell := min(9*scale, (clock.Width-6*scale)/float32(len(text)))
	clock.X += (clock.Width - cell*float32(len(text)-1) - 5*scale) / 2
	for _, digit := range text {
		advance := cell
		if digit == ':' {
			advance = 5 * scale
		}
		slot := Rect{X: clock.X + advance/2 - 7*scale, Width: 14 * scale, Height: clock.Height}
		drawRecordingLabel(list, state.window, slot, string(digit), 14*scale, ink)
		clock.X += advance
	}
}

func formatRecordingDuration(duration time.Duration) string {
	seconds := int(duration / time.Second)
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}
