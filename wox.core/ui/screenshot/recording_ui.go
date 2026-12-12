package screenshot

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"sync"
	"time"
	"wox/util/diagnostic"

	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/keyboard"
	"wox/util/overlay"
	"wox/util/overlay/textoverlay"

	"golang.org/x/image/vector"
)

const (
	recordingOverlayWindowID WindowID = "wox.screenshot.recording.overlay"
	recordingBorderWindowID  WindowID = "wox.screenshot.recording.border"

	recordingToolbarPad          = float32(16)
	recordingToolbarGap          = float32(8)
	recordingToolbarButton       = float32(40)
	recordingToolbarSlot         = float32(48)
	recordingToolbarTimeWidth    = float32(56)
	recordingToolbarWidth        = float32(380)
	recordingToolbarHeight       = float32(60)
	recordingToolbarSelectionGap = float32(16) // Same selection-to-toolbar gap as the screenshot toolbar.
	recordingBorderMargin        = float32(40)
	recordingKeycapLifetime      = 1500 * time.Millisecond
	// Fallback settle delay after hiding the countdown overlay when the platform has no explicit compositor flush.
	recordingOverlayHideSettle = 50 * time.Millisecond
	// Windows often key-ups V then immediately synthesizes Ctrl+V after Ctrl+Shift+V.
	recordingChordMergeWindow = 500 * time.Millisecond
)

var activeScreenshotRecordings = util.NewHashMap[*WindowManager, *recordingToolbarState]()

type recordingKeycap struct {
	label     string
	expiresAt time.Time
}

type recordingToolbarState struct {
	mu                  sync.Mutex
	window              *Window
	overlay             *Window
	overlayManaged      *ManagedWindow
	border              *Window
	borderManaged       *ManagedWindow
	editor              *screenshotEditorOverlayState
	options             ScreenshotOptions
	platform            screenshotEditorPlatform
	selection           Rect
	frameSize           Size
	session             *recordingSession
	fps                 int
	showPointer         bool
	showKeypress        bool
	keyboardUnavailable string
	keycaps             []recordingKeycap
	// heldModifiers and peakModifiers delay modifier-only keycaps until a chord
	// completes or every modifier is released, so Ctrl+C appears as one label.
	heldModifiers        keyboard.Modifier
	peakModifiers        keyboard.Modifier
	chordUsed            bool
	pressedKeys          map[keyboard.Key]string
	finishing            bool
	exporting            bool
	cancelled            bool
	lastError            string
	hoverTooltip         string
	hoverTooltipRect     Rect
	result               chan recordingUIResult
	timeRect             Rect
	primaryRect          Rect
	restartRect          Rect
	pointerRect          Rect
	keypressRect         Rect
	finishRect           Rect
	cancelRect           Rect
	collapsed            bool
	collapseWhileActive  bool
	expandedBounds       Rect
	collapsedBounds      Rect
	borderOrigin         Point
	borderInteractive    bool
	borderCursor         PointerCursor
	setBorderCursor      func(PointerCursor) error
	borderMonitorStop    chan struct{}
	durationTickerStop   chan struct{}
	scrollBorderClose    func()
	keyboardSubscription keyboard.RawKeySubscription
	previewPoster        *Image
	previewFrame         *Image
	previewPlaying       bool
	previewStop          context.CancelFunc
	previewWidth         int
	previewHeight        int
	exportFormat         recordingExportFormat
	formatRect           Rect
	formatMenu           *recordingFormatMenu
	runtimeDialog        *recordingRuntimeDialog
	exportCancel         context.CancelFunc
	exportFailed         bool
}

type recordingUIResult struct {
	result ScreenshotResult
	err    error
}

// runScreenshotRecording reuses the screenshot window as outside-selection chrome, matching scrolling capture:
// the selection interior has no covering HWND while recording, edge strips mark the region, and a
// selection-sized overlay appears only for countdown and in-place preview.
func runScreenshotRecording(options ScreenshotOptions, editor *screenshotEditorOverlayState, selection Rect, frameSize Size, platform screenshotEditorPlatform) (ScreenshotResult, error) {
	if !options.AllowVideoRecording {
		return ScreenshotResult{}, errors.New("video recording is not enabled for this capture request")
	}
	fps := options.RecordingDefaults.FPS
	if fps != 30 {
		fps = 60
	}
	selection, err := normalizeRecordingLogicalSelection(image.Rect(0, 0, editor.image.Width, editor.image.Height), selection, frameSize)
	if err != nil {
		return ScreenshotResult{}, err
	}
	state := &recordingToolbarState{
		editor: editor, options: options, platform: platform, selection: selection, frameSize: frameSize, fps: fps,
		showPointer: options.RecordingDefaults.ShowPointer, showKeypress: options.RecordingDefaults.ShowKeypress,
		result: make(chan recordingUIResult, 1), borderMonitorStop: make(chan struct{}), durationTickerStop: make(chan struct{}),
	}
	editor.mu.Lock()
	editor.activeTool = screenshotEditorToolSelect
	editor.hasSelectedMark = false
	editor.setSelectionLocked(selection)
	editor.hasSelection = true
	editor.annotations = nil
	editor.toolbarRect = Rect{}
	editor.toolbarGripRect = Rect{}
	editor.toolRects = [screenshotEditorToolCount]Rect{}
	editor.editBarRect = Rect{}
	editor.undoRect = Rect{}
	editor.scrollRect = Rect{}
	editor.cursorRect = Rect{}
	editor.pinRect = Rect{}
	editor.recordRect = Rect{}
	editor.cancelRect = Rect{}
	editor.saveRect = Rect{}
	editor.confirmRect = Rect{}
	if editor.chromeScale != nil {
		editor.uiScale = max(float32(1), editor.chromeScale(selection))
	}
	state.window = editor.window
	editor.mu.Unlock()
	defer func() {
		editor.mu.Lock()
		editor.recordingUI = nil
		editor.mu.Unlock()
		state.closeScrollBorder()
	}()

	manager := options.WindowManager
	if manager == nil {
		manager = NewWindowManager()
	}
	var overlayManaged, borderManaged *ManagedWindow
	var openErr error
	if err := Call(func() {
		if platform.prepareRecordingToolbar != nil {
			openErr = platform.prepareRecordingToolbar(state.window)
			if openErr != nil {
				return
			}
		}
		var created bool
		overlayManaged, created, openErr = manager.Open(recordingOverlayWindowID, WindowOptions{
			Title: "Wox Recording Overlay", Size: Size{Width: 100, Height: 100}, Role: WindowRoleScreenshot,
			Nonactivating: true, HideOnBlur: false, ExcludeFromCapture: true,
			OnFrame: state.drawOverlay, OnPointer: state.overlayPointer, OnClosed: state.closed,
		})
		if openErr != nil {
			return
		}
		if !created {
			openErr = errors.New("a recording overlay window is already active")
			return
		}
		borderManaged, created, openErr = manager.Open(recordingBorderWindowID, WindowOptions{
			Title: "Wox Recording Border", Size: Size{Width: 100, Height: 100}, Role: WindowRoleScreenshot,
			Nonactivating: true, HideOnBlur: false, OnFrame: state.drawBorder, OnPointer: state.borderPointer, OnClosed: state.closed,
		})
		if openErr != nil {
			return
		}
		if !created {
			openErr = errors.New("a recording border window is already active")
			return
		}
		state.overlayManaged = overlayManaged
		state.borderManaged = borderManaged
		state.overlay = overlayManaged.Window()
		state.border = borderManaged.Window()
		state.setBorderCursor = state.border.SetPointerCursor
		openErr = state.positionOverlay()
		if openErr == nil {
			openErr = state.positionBorder()
		}
		if openErr == nil {
			openErr = state.border.SetPointerPassthrough(true)
		}
		if openErr == nil {
			_, openErr = borderManaged.Show()
		}
		// Keep the fullscreen screenshot overlay until the recording border is on screen,
		// then shrink it to the toolbar. Switching drawToolbar first would clear the
		// overlay to transparent and flash the live desktop.
		if openErr == nil {
			editor.mu.Lock()
			editor.recordingUI = state
			editor.mu.Unlock()
			openErr = state.positionToolbar()
		}
	}); err != nil {
		openErr = err
	}
	if openErr != nil {
		if overlayManaged != nil {
			_ = overlayManaged.Close()
		}
		if borderManaged != nil {
			_ = borderManaged.Close()
		}
		return ScreenshotResult{}, openErr
	}
	defer overlayManaged.Close()
	defer borderManaged.Close()
	activeScreenshotRecordings.Store(manager, state)
	defer activeScreenshotRecordings.Delete(manager)
	defer func() { _ = Call(func() { state.closeFormatMenu(); state.closeRuntimeDialog() }) }()
	state.startBorderMonitor()
	defer state.stopBorderMonitor()
	state.startDurationTicker()
	defer state.stopDurationTicker()
	state.probeKeyboard()
	defer state.closeKeyboard()

	outcome := <-state.result
	return outcome.result, outcome.err
}

// startBorderMonitor keeps the transparent selection interior clickable while retaining edge drag handles.
func (state *recordingToolbarState) startBorderMonitor() {
	_ = Call(state.updateBorderPassthrough)
	go func() {
		ticker := time.NewTicker(16 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_ = Call(state.updateBorderPassthrough)
			case <-state.borderMonitorStop:
				return
			}
		}
	}()
}

func (state *recordingToolbarState) stopBorderMonitor() {
	select {
	case <-state.borderMonitorStop:
	default:
		close(state.borderMonitorStop)
	}
}

// startDurationTicker redraws countdown chrome and advances the recording timer.
func (state *recordingToolbarState) startDurationTicker() {
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		var lastToolbarSecond int64 = -1
		for {
			select {
			case <-ticker.C:
				status := state.recordingStatus()
				state.mu.Lock()
				overlay := state.overlay
				collapsed := state.collapsed
				window := state.window
				session := state.session
				state.mu.Unlock()
				if session != nil && session.showingCountdown() && overlay != nil {
					_ = overlay.Invalidate()
					continue
				}
				if status != recordingStateRecording || collapsed || window == nil || session == nil {
					continue
				}
				second := int64(session.EffectiveDuration() / time.Second)
				if second == lastToolbarSecond {
					continue
				}
				lastToolbarSecond = second
				_ = window.Invalidate()
			case <-state.durationTickerStop:
				return
			}
		}
	}()
}

func (state *recordingToolbarState) stopDurationTicker() {
	select {
	case <-state.durationTickerStop:
	default:
		close(state.durationTickerStop)
	}
}

// updateBorderPassthrough claims input only on the visible border or during an active selection edit.
func (state *recordingToolbarState) updateBorderPassthrough() {
	state.mu.Lock()
	border := state.border
	selection := state.selection
	session := state.session
	interactive := state.borderInteractive
	state.mu.Unlock()
	if border == nil {
		return
	}
	state.editor.mu.Lock()
	editing := state.editor.editMode != screenshotEditorEditNone || state.editor.dragging
	state.editor.mu.Unlock()
	status := recordingStateReady
	if session != nil {
		status = session.currentState()
	}
	ready := status == recordingStateReady
	if !ready {
		state.updateBorderCursor(nil)
		if interactive {
			if err := border.SetPointerPassthrough(true); err == nil {
				state.mu.Lock()
				state.borderInteractive = false
				state.mu.Unlock()
			}
		}
		return
	}
	var pointer *Point
	if state.platform.cursorPosition != nil {
		pointer = state.platform.cursorPosition()
	}
	shouldIntercept := editing || (pointer != nil && recordingSelectionEdgeContains(selection, *pointer, recordingSelectionInteractiveTolerance(state.toolbarChromeScale())))
	if interactive != shouldIntercept {
		// Changing native hit testing can reset the cursor, so claim the border before applying its cursor.
		if err := border.SetPointerPassthrough(!shouldIntercept); err != nil {
			return
		}
		state.mu.Lock()
		state.borderInteractive = shouldIntercept
		state.mu.Unlock()
	}
	// A pass-through window may receive no move event when the pointer first reaches its edge.
	if shouldIntercept {
		state.updateBorderCursor(pointer)
	} else if interactive {
		state.updateBorderCursor(nil)
	}
}

// updateBorderCursor uses screenshot-local coordinates and retains the active drag's cursor until release.
func (state *recordingToolbarState) updateBorderCursor(point *Point) {
	cursor := PointerCursorDefault
	if state.recordingStatus() == recordingStateReady && state.editor != nil {
		scale := state.toolbarChromeScale()
		state.editor.mu.Lock()
		switch state.editor.editMode {
		case screenshotEditorEditMoveSelection:
			cursor = PointerCursorMove
		case screenshotEditorEditResizeSelection:
			cursor = screenshotEditorCursorForHandle(state.editor.editHandle)
		default:
			if point != nil {
				selection := state.editor.selection
				if handle, found := screenshotEditorHandleAt(selection, *point, scale); found {
					cursor = screenshotEditorCursorForHandle(handle)
				} else if recordingSelectionEdgeContains(selection, *point, recordingSelectionInteractiveTolerance(scale)) {
					cursor = PointerCursorMove
				}
			}
		}
		state.editor.mu.Unlock()
	}
	state.mu.Lock()
	if state.borderCursor == cursor && cursor == PointerCursorDefault {
		state.mu.Unlock()
		return
	}
	state.borderCursor = cursor
	setCursor := state.setBorderCursor
	state.mu.Unlock()
	// A non-key panel's cursor can be reset on the next native mouse move even though
	// its logical target is unchanged. Reassert while hovering or dragging, but leave
	// other applications' cursors alone after the pointer exits our interactive band.
	if setCursor != nil {
		_ = setCursor(cursor)
	}
}

// recordingSelectionInteractiveTolerance matches screenshot handle hit-testing so DPI-scaled knobs stay clickable.
func recordingSelectionInteractiveTolerance(uiScale float32) float32 {
	return max(float32(14), 12*max(float32(1), uiScale))
}

// recordingSelectionEdgeContains gives both sides of the stroke the same logical hit tolerance.
// An inside-only band misses pointers whose hotspot sits just outside the visible border.
func recordingSelectionEdgeContains(selection Rect, point Point, tolerance float32) bool {
	if selection.Width <= 0 || selection.Height <= 0 || tolerance < 0 {
		return false
	}
	right, bottom := selection.X+selection.Width, selection.Y+selection.Height
	if recordingSelectionContainsPoint(selection, point) {
		return point.X-selection.X <= tolerance || right-point.X <= tolerance ||
			point.Y-selection.Y <= tolerance || bottom-point.Y <= tolerance
	}
	nearest := Point{X: min(max(point.X, selection.X), right), Y: min(max(point.Y, selection.Y), bottom)}
	return screenshotEditorPointsNear(nearest, point, tolerance)
}

// recordingSelectionContainsPoint includes the right and bottom strokes excluded by content hit-testing.
func recordingSelectionContainsPoint(selection Rect, point Point) bool {
	return selection.Width > 0 && selection.Height > 0 &&
		point.X >= selection.X && point.X <= selection.X+selection.Width &&
		point.Y >= selection.Y && point.Y <= selection.Y+selection.Height
}

// normalizeRecordingLogicalSelection maps the even H.264 crop back to the right and bottom UI edges.
func normalizeRecordingLogicalSelection(source image.Rectangle, selection Rect, frame Size) (Rect, error) {
	pixels, err := screenshotEditorPixelSelection(source, selection, frame)
	if err != nil {
		return Rect{}, err
	}
	pixels = normalizeRecordingPixelBounds(pixels)
	if pixels.Empty() {
		return Rect{}, errors.New("recording selection is too small")
	}
	right := float32(pixels.Max.X-source.Min.X) * frame.Width / float32(source.Dx())
	bottom := float32(pixels.Max.Y-source.Min.Y) * frame.Height / float32(source.Dy())
	selection.Width = max(float32(0), right-selection.X)
	selection.Height = max(float32(0), bottom-selection.Y)
	return selection, nil
}

// positionToolbar prefers the selection's display and keeps the controls out of monitor gaps.
func (state *recordingToolbarState) positionToolbar() error {
	if state.window == nil {
		return errors.New("recording toolbar window is unavailable")
	}
	scale := state.toolbarChromeScale()
	fallback := Rect{Width: state.frameSize.Width, Height: state.frameSize.Height}
	displays := state.platform.displayCandidates
	if workAreas := state.platform.recordingWorkAreas; len(workAreas) > 0 {
		// The capture can include shell chrome, but the controls need a clickable work area.
		displays = workAreas
		fallback = workAreas[0]
	}
	frame := screenshotEditorToolbarFrame(state.selection, fallback, displays)
	width := recordingToolbarWidth
	if state.recordingStatus() == recordingStateSave {
		width -= 48
	}
	expanded, collapsed, collapseWhileActive := recordingToolbarLayout(frame, state.selection, width*scale, recordingToolbarHeight*scale)
	if collapseWhileActive && collapsed.Width == 0 {
		for _, display := range displays {
			if display == frame {
				continue
			}
			displayScale := scale
			if state.editor.chromeScale != nil {
				displayScale = max(float32(1), state.editor.chromeScale(display))
			}
			bar, compact, collapse := recordingToolbarLayout(display, state.selection, width*displayScale, recordingToolbarHeight*displayScale)
			if !collapse || compact.Width > 0 {
				expanded, collapsed, collapseWhileActive = bar, compact, collapse
				break
			}
		}
	}
	if collapseWhileActive && collapsed.Width == 0 {
		collapsed = recordingToolbarInsideSelection(frame, state.selection, scale)
	}
	state.mu.Lock()
	state.expandedBounds = expanded
	state.collapsedBounds = collapsed
	state.collapseWhileActive = collapseWhileActive
	state.collapsed = false
	state.mu.Unlock()
	return state.setToolbarBounds(expanded)
}

// usesToolbarSurface is true when this window has already been resized to recording chrome.
func (state *recordingToolbarState) usesToolbarSurface(frame FrameInfo) bool {
	if state == nil {
		return false
	}
	state.mu.Lock()
	height := max(state.expandedBounds.Height, state.collapsedBounds.Height)
	state.mu.Unlock()
	if height == 0 {
		height = recordingToolbarHeight * state.toolbarChromeScale()
	}
	return frame.Size.Height > 0 && frame.Size.Height <= height+1
}

// toolbarChromeScale sizes recording controls with the same DPI used by screenshot chrome.
func (state *recordingToolbarState) toolbarChromeScale() float32 {
	if state.editor != nil && state.editor.chromeScale != nil {
		return max(float32(1), state.editor.chromeScale(state.selection))
	}
	return 1
}

// positionOverlay covers only the selected rectangle for countdown and preview.
func (state *recordingToolbarState) positionOverlay() error {
	if state.overlay == nil {
		return nil
	}
	if state.platform.setRecordingBounds == nil {
		return errors.New("recording selection bounds are unavailable")
	}
	return state.platform.setRecordingBounds(state.overlay, state.selection, state.frameSize, 0)
}

// positionBorder keeps one stable coordinate space for drawing and dragging the selection.
func (state *recordingToolbarState) positionBorder() error {
	state.mu.Lock()
	frameSize := state.frameSize
	border := state.border
	state.borderOrigin = Point{}
	state.mu.Unlock()
	if border == nil {
		return nil
	}
	if state.platform.setRecordingBounds == nil {
		return errors.New("recording selection bounds are unavailable")
	}
	return state.platform.setRecordingBounds(border, Rect{Width: frameSize.Width, Height: frameSize.Height}, frameSize, 0)
}

// scaledBorderMargin leaves room above the selection for the DPI-scaled size chip.
func (state *recordingToolbarState) scaledBorderMargin() float32 {
	return recordingBorderMargin * state.toolbarChromeScale()
}

// recordingToolbarLayout finds room for the full bar or compact controls outside the captured pixels.
func recordingToolbarLayout(globalFrame, globalSelection Rect, width, height float32) (Rect, Rect, bool) {
	if width <= 0 {
		width = recordingToolbarWidth
	}
	if height <= 0 {
		height = recordingToolbarHeight
	}
	scale := height / recordingToolbarHeight
	if scale <= 0 {
		scale = 1
	}
	frameRight, frameBottom := globalFrame.X+globalFrame.Width, globalFrame.Y+globalFrame.Height
	fits := func(rect Rect, inset float32) bool {
		return rect.X >= globalFrame.X+inset && rect.Y >= globalFrame.Y+inset &&
			rect.X+rect.Width <= frameRight-inset && rect.Y+rect.Height <= frameBottom-inset
	}
	placement := screenshotEditorToolbarPlacement(globalSelection, globalFrame, width, height, height, scale)
	if !screenshotEditorRectsOverlap(globalFrame, globalSelection) {
		placement = screenshotEditorToolbarPlacement(globalFrame, globalFrame, width, height, height, scale)
	}
	if fits(placement, 0) && !screenshotEditorRectsOverlap(placement, globalSelection) {
		return placement, Rect{}, false
	}
	gap := recordingToolbarSelectionGap * scale
	sideY := min(max(globalFrame.Y+8, globalSelection.Y), frameBottom-height-8)
	for _, candidate := range []Rect{
		{X: globalSelection.X - width - gap, Y: sideY, Width: width, Height: height},
		{X: globalSelection.X + globalSelection.Width + gap, Y: sideY, Width: width, Height: height},
	} {
		if fits(candidate, 8) && !screenshotEditorRectsOverlap(candidate, globalSelection) {
			return candidate, Rect{}, false
		}
	}
	// A narrow gutter can hold two buttons along the edge even when it cannot hold the toolbar.
	button := recordingToolbarButton * scale
	inset := 4 * scale
	left := min(max(globalSelection.X+globalSelection.Width-2*button, globalFrame.X+inset), frameRight-2*button-inset)
	top := min(max(globalSelection.Y+globalSelection.Height/2-button, globalFrame.Y+inset), frameBottom-2*button-inset)
	for _, candidate := range []Rect{
		{X: globalSelection.X + globalSelection.Width + inset, Y: top, Width: button, Height: 2 * button},
		{X: globalSelection.X - button - inset, Y: top, Width: button, Height: 2 * button},
		{X: left, Y: globalSelection.Y + globalSelection.Height + inset, Width: 2 * button, Height: button},
		{X: left, Y: globalSelection.Y - button - inset, Width: 2 * button, Height: button},
	} {
		if fits(candidate, inset) {
			return placement, candidate, true
		}
	}
	return placement, Rect{}, true
}

// recordingToolbarInsideSelection keeps both buttons on the active display for a spanning capture.
func recordingToolbarInsideSelection(frame, selection Rect, scale float32) Rect {
	right := min(frame.X+frame.Width, selection.X+selection.Width)
	bottom := min(frame.Y+frame.Height, selection.Y+selection.Height)
	width := right - max(frame.X, selection.X)
	height := bottom - max(frame.Y, selection.Y)
	button := min(recordingToolbarButton*scale, width/2, height)
	inset := min(8*scale, (width-2*button)/2, (height-button)/2)
	return Rect{X: right - 2*button - inset, Y: bottom - button - inset, Width: 2 * button, Height: button}
}

// recordingStatus is ready until a session exists, then follows that session.
func (state *recordingToolbarState) recordingStatus() recordingState {
	state.mu.Lock()
	session := state.session
	state.mu.Unlock()
	if session == nil {
		return recordingStateReady
	}
	return session.currentState()
}

// syncRecordingSurfaces reads the current session state on the UI thread so queued updates
// cannot hide a preview that was shown by a newer transition.
func (state *recordingToolbarState) syncRecordingSurfaces() {
	state.mu.Lock()
	exporting := state.exporting
	session := state.session
	state.mu.Unlock()
	if exporting {
		return
	}
	status := recordingStateReady
	if session != nil {
		status = session.currentState()
	}
	ready := status == recordingStateReady
	if ready || status == recordingStateError {
		_ = state.positionToolbar()
	}
	coverSelection := (session != nil && session.showingCountdown()) || status == recordingStateSave
	if ready {
		state.closeScrollBorder()
		_ = state.positionBorder()
		_ = state.setManagedVisible(state.borderManaged, true)
		_ = state.setManagedVisible(state.overlayManaged, false)
		return
	}
	// Linux keeps the existing selection stroke. Windows swaps in native
	// hollow strips so the capture surface does not include a covering window.
	if state.platform.retainRecordingBorder {
		_ = state.positionBorder()
		_ = state.setManagedVisible(state.borderManaged, true)
	} else {
		_ = state.setManagedVisible(state.borderManaged, false)
		state.ensureScrollBorder()
	}
	if !coverSelection {
		_ = state.setManagedVisible(state.overlayManaged, false)
		return
	}
	_ = state.positionOverlay()
	if state.overlay != nil {
		_ = state.overlay.SetPointerPassthrough(status != recordingStateSave)
	}
	overlayLifecycle := state.overlayManaged.Lifecycle()
	_ = state.setManagedVisible(state.overlayManaged, true)
	if status == recordingStateSave {
		if err := state.positionToolbar(); err != nil {
			return
		}
		// A newly shown full-screen preview can cover the restored save controls.
		if overlayLifecycle != WindowLifecycleVisible && overlayLifecycle != WindowLifecyclePresenting &&
			screenshotEditorRectsOverlap(state.expandedBounds, state.selection) {
			_, _ = state.window.Show()
		}
	}
	if state.overlay != nil {
		_ = state.overlay.Invalidate()
	}
}

// setManagedVisible skips redundant Show calls so countdown redraws do not steal focus.
func (state *recordingToolbarState) setManagedVisible(managed *ManagedWindow, visible bool) error {
	if managed == nil {
		return nil
	}
	lifecycle := managed.Lifecycle()
	if visible {
		if lifecycle == WindowLifecycleVisible || lifecycle == WindowLifecyclePresenting {
			return nil
		}
		_, err := managed.Show()
		return err
	}
	return managed.Hide()
}

func (state *recordingToolbarState) ensureScrollBorder() {
	state.mu.Lock()
	if state.scrollBorderClose != nil {
		state.mu.Unlock()
		return
	}
	selection := state.selection
	frameSize := state.frameSize
	platform := state.platform
	state.mu.Unlock()
	showBorder := platform.showRecordingBorder
	if showBorder == nil {
		showBorder = platform.showScrollBorder
	}
	if showBorder == nil {
		return
	}
	closeBorder, err := showBorder(selection, frameSize)
	if err != nil {
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("show recording border: %s", diagnostic.ErrorKind(err)))
		return
	}
	if closeBorder == nil {
		return
	}
	state.mu.Lock()
	if state.scrollBorderClose != nil {
		state.mu.Unlock()
		closeBorder()
		return
	}
	state.scrollBorderClose = closeBorder
	state.mu.Unlock()
}

func (state *recordingToolbarState) closeScrollBorder() {
	state.mu.Lock()
	closeBorder := state.scrollBorderClose
	state.scrollBorderClose = nil
	state.mu.Unlock()
	if closeBorder != nil {
		closeBorder()
	}
}

// overlayPointer toggles in-place preview when the selection-sized overlay is covering the take.
func (state *recordingToolbarState) overlayPointer(event PointerEvent) {
	if event.Kind != PointerDown || event.Button != PointerButtonPrimary {
		return
	}
	state.closeFormatMenu()
	if state.recordingStatus() == recordingStateSave {
		state.togglePreview()
	}
}

// probeKeyboard discovers privacy/access limitations without preventing video capture.
func (state *recordingToolbarState) probeKeyboard() {
	subscription, err := keyboard.AddRawKeyListener(state.rawKey)
	state.mu.Lock()
	defer state.mu.Unlock()
	if err != nil {
		state.keyboardUnavailable = err.Error()
		state.showKeypress = false
		return
	}
	state.keyboardSubscription = subscription
}

// closeKeyboard releases the privacy-sensitive global listener with the recording surfaces.
func (state *recordingToolbarState) closeKeyboard() {
	state.mu.Lock()
	subscription := state.keyboardSubscription
	state.keyboardSubscription = nil
	state.mu.Unlock()
	if subscription != nil {
		_ = subscription.Close()
	}
}

// rawKey feeds text annotations or appends an ephemeral, never-persisted keycap label.
func (state *recordingToolbarState) rawKey(event keyboard.RawKeyEvent) bool {
	if event.Type != keyboard.EventTypeKeyDown && event.Type != keyboard.EventTypeKeyUp {
		return false
	}
	state.mu.Lock()
	if !state.showKeypress {
		state.resetRecordingKeyChord()
		state.mu.Unlock()
		return false
	}
	changed := false
	switch {
	case event.Key.IsModifier() && event.Type == keyboard.EventTypeKeyDown:
		state.holdRecordingModifier(event.Key)
	case event.Key.IsModifier() && event.Type == keyboard.EventTypeKeyUp:
		if label := state.releaseRecordingModifier(event.Key); label != "" {
			state.pushRecordingKeycap(label)
			changed = true
		}
	case event.Type == keyboard.EventTypeKeyDown:
		changed = state.publishRecordingKey(event)
	case event.Type == keyboard.EventTypeKeyUp:
		state.releaseRecordingKey(event.Key)
	}
	overlay := state.overlay
	state.mu.Unlock()
	if overlay != nil && changed {
		_ = overlay.Invalidate()
	}
	return false
}

func (state *recordingToolbarState) resetRecordingKeyChord() {
	state.heldModifiers = 0
	state.peakModifiers = 0
	state.chordUsed = false
	state.pressedKeys = nil
}

func (state *recordingToolbarState) holdRecordingModifier(key keyboard.Key) {
	flag := recordingModifierFlag(key)
	state.heldModifiers |= flag
	state.peakModifiers |= flag
}

// releaseRecordingModifier commits a modifier-only label only after every modifier is up
// and no non-modifier key joined the chord. That keeps Ctrl+C from flashing as Ctrl then Ctrl+C.
func (state *recordingToolbarState) releaseRecordingModifier(key keyboard.Key) string {
	state.heldModifiers &^= recordingModifierFlag(key)
	if state.heldModifiers != 0 {
		return ""
	}
	label := ""
	if !state.chordUsed {
		label = recordingModifierLabel(state.peakModifiers)
	}
	state.peakModifiers = 0
	state.chordUsed = false
	state.pressedKeys = nil
	return label
}

// commitRecordingChord publishes the full chord as soon as a non-modifier key arrives.
func (state *recordingToolbarState) commitRecordingChord(event keyboard.RawKeyEvent) string {
	event.Modifiers |= state.heldModifiers
	label := recordingKeyLabel(event)
	if label != "" && state.heldModifiers != 0 {
		state.chordUsed = true
	}
	return label
}

// publishRecordingKey keeps one keycap for a physical key so Shift release/repeat
// cannot split Ctrl+Shift+V into Ctrl+Shift+V plus Ctrl+V.
func (state *recordingToolbarState) publishRecordingKey(event keyboard.RawKeyEvent) bool {
	label := state.commitRecordingChord(event)
	if label == "" {
		return false
	}
	if state.pressedKeys == nil {
		state.pressedKeys = map[keyboard.Key]string{}
	}
	if previous, held := state.pressedKeys[event.Key]; held {
		if recordingChordExtends(previous, label) {
			state.replaceKeycapLabel(previous, label)
			state.pressedKeys[event.Key] = label
			return true
		}
		if state.hasActiveKeycap(previous) {
			return false
		}
	}
	if published, changed, merged := state.mergeRelatedRecordingKeycap(label); merged {
		state.pressedKeys[event.Key] = published
		return changed
	}
	state.pressedKeys[event.Key] = label
	state.pushRecordingKeycap(label)
	return true
}

func (state *recordingToolbarState) releaseRecordingKey(key keyboard.Key) {
	if state.heldModifiers != 0 {
		return
	}
	delete(state.pressedKeys, key)
}

// mergeRelatedRecordingKeycap folds a weaker or richer echo of the last chord into
// the same keycap. Windows key-ups V before synthesizing Ctrl+V after Ctrl+Shift+V.
func (state *recordingToolbarState) mergeRelatedRecordingKeycap(label string) (string, bool, bool) {
	if len(state.keycaps) == 0 || !strings.Contains(label, "+") {
		return "", false, false
	}
	last := state.keycaps[len(state.keycaps)-1]
	now := time.Now()
	if !now.Before(last.expiresAt) {
		return "", false, false
	}
	if now.Sub(last.expiresAt.Add(-recordingKeycapLifetime)) > recordingChordMergeWindow {
		return "", false, false
	}
	if recordingChordExtends(last.label, label) {
		state.replaceKeycapLabel(last.label, label)
		return label, true, true
	}
	if last.label == label || recordingChordExtends(label, last.label) {
		return last.label, false, true
	}
	return "", false, false
}

func (state *recordingToolbarState) hasActiveKeycap(label string) bool {
	now := time.Now()
	for _, keycap := range state.keycaps {
		if keycap.label == label && now.Before(keycap.expiresAt) {
			return true
		}
	}
	return false
}

// replaceKeycapLabel updates the newest matching hint in place so a completing chord stays one cap.
func (state *recordingToolbarState) replaceKeycapLabel(previous, next string) {
	for index := len(state.keycaps) - 1; index >= 0; index-- {
		if state.keycaps[index].label == previous {
			state.keycaps[index] = recordingKeycap{label: next, expiresAt: time.Now().Add(recordingKeycapLifetime)}
			return
		}
	}
	state.pushRecordingKeycap(next)
}

func (state *recordingToolbarState) pushRecordingKeycap(label string) {
	if label == "" {
		return
	}
	state.pruneRecordingKeycaps(time.Now())
	state.keycaps = append(state.keycaps, recordingKeycap{label: label, expiresAt: time.Now().Add(recordingKeycapLifetime)})
	if len(state.keycaps) > 6 {
		state.keycaps = append([]recordingKeycap(nil), state.keycaps[len(state.keycaps)-6:]...)
	}
}

func (state *recordingToolbarState) pruneRecordingKeycaps(now time.Time) {
	state.keycaps = visibleRecordingKeycaps(state.keycaps, now)
}

// visibleRecordingKeycaps drops expired hints so layout recenters on what is still drawn.
func visibleRecordingKeycaps(keycaps []recordingKeycap, now time.Time) []recordingKeycap {
	visible := make([]recordingKeycap, 0, len(keycaps))
	for _, keycap := range keycaps {
		if now.Before(keycap.expiresAt) {
			visible = append(visible, keycap)
		}
	}
	return visible
}

// recordingChordExtends reports whether next is a richer chord of the same key, e.g. Ctrl+V → Ctrl+Shift+V.
func recordingChordExtends(previous, next string) bool {
	if previous == "" || next == "" || previous == next {
		return false
	}
	prevParts := strings.Split(previous, "+")
	nextParts := strings.Split(next, "+")
	if len(nextParts) <= len(prevParts) || prevParts[len(prevParts)-1] != nextParts[len(nextParts)-1] {
		return false
	}
	for _, part := range prevParts {
		found := false
		for _, nextPart := range nextParts {
			if part == nextPart {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func recordingModifierFlag(key keyboard.Key) keyboard.Modifier {
	switch key {
	case keyboard.KeyCtrl, keyboard.KeyLeftCtrl, keyboard.KeyRightCtrl:
		return keyboard.ModifierCtrl
	case keyboard.KeyAlt, keyboard.KeyLeftAlt, keyboard.KeyRightAlt:
		return keyboard.ModifierAlt
	case keyboard.KeyShift, keyboard.KeyLeftShift, keyboard.KeyRightShift:
		return keyboard.ModifierShift
	case keyboard.KeySuper, keyboard.KeyLeftSuper, keyboard.KeyRightSuper:
		return keyboard.ModifierSuper
	default:
		return 0
	}
}

// recordingModifierLabel joins held modifiers in the same Ctrl/Alt/Shift/Meta order as chords.
func recordingModifierLabel(modifiers keyboard.Modifier) string {
	parts := make([]string, 0, 4)
	if modifiers&keyboard.ModifierCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if modifiers&keyboard.ModifierAlt != 0 {
		parts = append(parts, "Alt")
	}
	if modifiers&keyboard.ModifierShift != 0 {
		parts = append(parts, "Shift")
	}
	if modifiers&keyboard.ModifierSuper != 0 {
		parts = append(parts, "Meta")
	}
	return strings.Join(parts, "+")
}

// recordingKeyLabel formats one printable or functional chord for the keycap overlay.
func recordingKeyLabel(event keyboard.RawKeyEvent) string {
	if event.Key.IsModifier() {
		return recordingModifierLabel(recordingModifierFlag(event.Key))
	}
	character := event.Character
	if character == "" {
		character = event.Key.Character()
	}
	if character == "" {
		character = recordingFunctionalKeyName(event.Key)
	}
	character = strings.TrimSpace(character)
	if character == "" {
		return ""
	}
	if len([]rune(character)) == 1 {
		character = strings.ToUpper(character)
	}
	if prefix := recordingModifierLabel(event.Modifiers); prefix != "" {
		return prefix + "+" + character
	}
	return character
}

// recordingFunctionalKeyName supplies readable labels for non-printing keys.
func recordingFunctionalKeyName(key keyboard.Key) string {
	switch key {
	case keyboard.KeySpace:
		return "Space"
	case keyboard.KeyReturn:
		return "Enter"
	case keyboard.KeyEscape:
		return "Esc"
	case keyboard.KeyTab:
		return "Tab"
	case keyboard.KeyDelete:
		return "Backspace"
	case keyboard.KeyLeft:
		return "Left"
	case keyboard.KeyRight:
		return "Right"
	case keyboard.KeyUp:
		return "Up"
	case keyboard.KeyDown:
		return "Down"
	case keyboard.KeyCapsLock:
		return "Caps Lock"
	default:
		return ""
	}
}

// drawOverlay renders only capture chrome, live annotations, countdown, and key hints over the desktop.
func (state *recordingToolbarState) drawOverlay(displayList *DisplayList, frame FrameInfo) {
	uiScale := max(float32(1), state.toolbarChromeScale())
	if state.editor != nil {
		state.editor.mu.Lock()
		state.editor.uiScale = uiScale
		state.editor.mu.Unlock()
	}
	state.mu.Lock()
	now := time.Now()
	state.pruneRecordingKeycaps(now)
	visibleKeycaps := append([]recordingKeycap(nil), state.keycaps...)
	session := state.session
	lastError := state.lastError
	exportFailed := state.exportFailed
	state.mu.Unlock()

	displayList.Clear(Color{})
	local := Rect{Width: frame.Size.Width, Height: frame.Size.Height}
	if session != nil && session.currentState() == recordingStateSave {
		state.drawPreview(displayList, local, uiScale)
		if exportFailed && lastError != "" {
			woxwidget.PaintStateless(state.overlay, woxwidget.Align{
				Width: local.Width, Height: local.Height, Horizontal: 0.5, Vertical: 1,
				Child: woxwidget.Container{
					Width: min(local.Width, 420*uiScale), Padding: woxwidget.Insets{Left: 12 * uiScale, Right: 12 * uiScale, Top: 8 * uiScale, Bottom: 8 * uiScale},
					Color: Color{R: 100, G: 30, B: 30, A: 240}, Radius: 8 * uiScale,
					Child: woxwidget.TextBlock{Value: state.options.RecordingTooltips.ExportFailed, MaxLines: 2, Centered: true,
						Style: TextStyle{Size: 13 * uiScale}, Color: Color{R: 255, G: 255, B: 255, A: 255}},
				},
			}, displayList, local)
		}
	}
	if state.platform.retainRecordingBorder {
		displayList.StrokeRoundedRect(local, 0, 2*uiScale, Color{R: 47, G: 128, B: 237, A: 255})
	}
	if session != nil && session.showingCountdown() {
		drawRecordingCountdown(displayList, state.overlay, local, session.CountdownRemaining(), uiScale)
		if len(visibleKeycaps) > 0 {
			state.drawKeycaps(displayList, local, visibleKeycaps, now, uiScale)
		}
		if state.overlay != nil {
			_ = state.overlay.Invalidate()
		}
	}
}

// drawPreview covers the selection with the recorded poster or live decode, plus a play affordance.
func (state *recordingToolbarState) drawPreview(displayList *DisplayList, selection Rect, uiScale float32) {
	state.mu.Lock()
	frame := state.previewFrame
	playing := state.previewPlaying
	state.mu.Unlock()
	if frame != nil {
		displayList.DrawImage(frame, selection)
	} else {
		displayList.FillRect(selection, Color{R: 0, G: 0, B: 0, A: 180})
	}
	if playing {
		return
	}
	displayList.FillRect(selection, Color{R: 0, G: 0, B: 0, A: 88})
	scale := max(float32(1), uiScale)
	button := min(selection.Width, selection.Height) * 0.22
	button = min(max(button, 56*scale), 120*scale)
	playRect := Rect{
		X: selection.X + (selection.Width-button)/2, Y: selection.Y + (selection.Height-button)/2,
		Width: button, Height: button,
	}
	displayList.FillRoundedRect(playRect, button/2, Color{R: 0, G: 0, B: 0, A: 168})
	displayList.StrokeRoundedRect(playRect, button/2, max(float32(2), 2*scale), Color{R: 255, G: 255, B: 255, A: 230})
	drawScreenshotEditorToolbarIconSized(displayList, "control.play-arrow", playRect, Color{R: 255, G: 255, B: 255, A: 255}, 1, button*0.42)
}

// drawBorder keeps passive blue chrome outside the exact encoded pixel rectangle.
func (state *recordingToolbarState) drawBorder(displayList *DisplayList, frame FrameInfo) {
	uiScale := max(float32(1), state.toolbarChromeScale())
	var source *Image
	var labelWindow *Window
	ratioLocked := false
	if state.editor != nil {
		state.editor.mu.Lock()
		state.editor.uiScale = uiScale
		source = state.editor.image
		labelWindow = state.editor.window
		ratioLocked = state.editor.selectionAspectRatio > 0
		state.editor.mu.Unlock()
	}
	state.mu.Lock()
	session := state.session
	selection := state.selection
	origin := state.borderOrigin
	toolbarBounds := state.expandedBounds
	hoverTooltip := state.hoverTooltip
	hoverTooltipRect := state.hoverTooltipRect
	collapsed := state.collapsed
	frameSize := state.frameSize
	state.mu.Unlock()
	displayList.Clear(Color{})
	localSelection := recordingBorderLocalSelection(selection, origin)
	blue := Color{R: 47, G: 128, B: 237, A: 255}
	status := recordingStateReady
	if session != nil {
		status = session.currentState()
	}
	coverSelection := (session != nil && session.showingCountdown()) || status == recordingStateSave
	if !coverSelection {
		border := localSelection
		if status != recordingStateReady && state.platform.retainRecordingBorder && source != nil {
			border = recordingCaptureBorder(selection, origin, frameSize, source.Width, source.Height, 2*uiScale)
		}
		displayList.StrokeRoundedRect(border, 0, 2*uiScale, blue)
	}
	if status == recordingStateReady {
		drawScreenshotEditorHandles(displayList, localSelection, blue, uiScale)
	}
	label := fmt.Sprintf("%d x %d", sessionPixelWidth(session, source, selection, frameSize), sessionPixelHeight(session, source, selection, frameSize))
	localToolbar := Rect{}
	if toolbarBounds.Width > 0 {
		localToolbar = Rect{X: toolbarBounds.X - origin.X, Y: toolbarBounds.Y - origin.Y, Width: toolbarBounds.Width, Height: toolbarBounds.Height}
	}
	// The size chip can fall inside the selection near a display edge or toolbar.
	if !state.platform.retainRecordingBorder || (status != recordingStateRecording && status != recordingStatePaused) {
		drawScreenshotEditorSizeLabel(displayList, labelWindow, label, localSelection, localToolbar, frame.Size, uiScale, ratioLocked)
	}
	// After recording starts the toolbar draws this hint. Drawing it again here
	// stacked a second tooltip when Linux kept the border window visible.
	if !collapsed && status == recordingStateReady {
		drawScreenshotEditorToolTooltipAt(displayList, state.border, recordingToolbarTooltipLocalRect(state.border, frameSize, toolbarBounds, hoverTooltipRect, selection, origin, hoverTooltip, uiScale), hoverTooltip, uiScale)
	}
}

// recordingCaptureBorder places the inset stroke outside the rounded capture pixels,
// with a pixel of clearance for compositor sampling and antialiasing.
func recordingCaptureBorder(selection Rect, origin Point, frameSize Size, pixelWidth, pixelHeight int, stroke float32) Rect {
	pixels, err := screenshotEditorPixelSelection(image.Rect(0, 0, pixelWidth, pixelHeight), selection, frameSize)
	if err != nil {
		return recordingBorderLocalSelection(selection, origin)
	}
	pixels = normalizeRecordingPixelBounds(pixels)
	scaleX, scaleY := frameSize.Width/float32(pixelWidth), frameSize.Height/float32(pixelHeight)
	left := float32(pixels.Min.X)*scaleX - scaleX - stroke - origin.X
	top := float32(pixels.Min.Y)*scaleY - scaleY - stroke - origin.Y
	right := float32(pixels.Max.X)*scaleX + scaleX + stroke - origin.X
	bottom := float32(pixels.Max.Y)*scaleY + scaleY + stroke - origin.Y
	return Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
}

// recordingBorderLocalSelection maps the desktop selection into the current border window.
func recordingBorderLocalSelection(selection Rect, origin Point) Rect {
	return Rect{X: selection.X - origin.X, Y: selection.Y - origin.Y, Width: selection.Width, Height: selection.Height}
}

// recordingToolbarTooltipLocalRect places the toolbar hint in the screenshot 16px gap, using border-local coordinates.
func recordingToolbarTooltipLocalRect(window woxwidget.HostServices, frame Size, toolbarBounds, anchor, selection Rect, origin Point, text string, scale float32) Rect {
	globalAnchor := Rect{X: toolbarBounds.X + anchor.X, Y: toolbarBounds.Y + anchor.Y, Width: anchor.Width, Height: anchor.Height}
	global := screenshotEditorToolTooltipRect(window, frame, globalAnchor, selection, text, scale)
	if global.Width <= 0 {
		return Rect{}
	}
	return Rect{X: global.X - origin.X, Y: global.Y - origin.Y, Width: global.Width, Height: global.Height}
}

func sessionPixelWidth(session *recordingSession, source *Image, selection Rect, frame Size) int {
	if session != nil {
		return session.config.PixelBounds.Dx()
	}
	return int(selection.Width * float32(source.Width) / frame.Width)
}

func sessionPixelHeight(session *recordingSession, source *Image, selection Rect, frame Size) int {
	if session != nil {
		return session.config.PixelBounds.Dy()
	}
	return int(selection.Height * float32(source.Height) / frame.Height)
}

// drawKeycaps centers at most six fading key labels along the selection bottom edge.
func (state *recordingToolbarState) drawKeycaps(displayList *DisplayList, selection Rect, keycaps []recordingKeycap, now time.Time, scale float32) {
	widths := make([]float32, len(keycaps))
	total := float32(0)
	for index, keycap := range keycaps {
		widths[index] = max(40*scale, screenshotEditorEstimatedTextWidth(keycap.label, 14*scale)+20*scale)
		total += widths[index]
	}
	total += float32(len(keycaps)-1) * 6 * scale
	left := selection.X + (selection.Width-total)/2
	top := selection.Y + selection.Height - 52*scale
	for index, keycap := range keycaps {
		alpha := uint8(230)
		remaining := keycap.expiresAt.Sub(now)
		if remaining < 350*time.Millisecond {
			alpha = uint8(max(int64(0), remaining.Milliseconds()) * 230 / 350)
		}
		rect := Rect{X: left, Y: top, Width: widths[index], Height: 36 * scale}
		displayList.FillRoundedRect(rect, 8*scale, Color{R: 24, G: 24, B: 24, A: alpha})
		textWidth := min(rect.Width-8*scale, screenshotEditorEstimatedTextWidth(keycap.label, 14*scale))
		displayList.DrawText(keycap.label, Rect{X: rect.X + (rect.Width-textWidth)/2, Y: rect.Y + 8*scale, Width: textWidth, Height: 20 * scale}, TextStyle{Size: 14 * scale, Weight: FontWeightSemibold}, Color{R: 255, G: 255, B: 255, A: alpha})
		left += rect.Width + 6*scale
	}
}

// renderRecordingKeycaps composites ephemeral key hints in capture pixels. scale is the active
// display's physical-to-logical ratio; scaleX and scaleY only map the capture into the target image.
func renderRecordingKeycaps(target *image.RGBA, selection Rect, frame Size, keycaps []recordingKeycap, now time.Time, scale float32) error {
	keycaps = visibleRecordingKeycaps(keycaps, now)
	if target == nil || len(keycaps) == 0 {
		return nil
	}
	clip, err := screenshotEditorPixelSelection(target.Bounds(), selection, frame)
	if err != nil {
		return err
	}
	widths := make([]float32, len(keycaps))
	total := float32(0)
	for index, keycap := range keycaps {
		widths[index] = max(40*scale, screenshotEditorEstimatedTextWidth(keycap.label, 14*scale)+20*scale)
		total += widths[index]
	}
	total += float32(len(keycaps)-1) * 6 * scale
	left := selection.X + (selection.Width-total)/2
	top := selection.Y + selection.Height - 52*scale
	scaleX := float32(target.Bounds().Dx()) / frame.Width
	scaleY := float32(target.Bounds().Dy()) / frame.Height
	overlay := image.NewRGBA(target.Bounds())
	for index, keycap := range keycaps {
		alpha := uint8(230)
		remaining := keycap.expiresAt.Sub(now)
		if remaining < 350*time.Millisecond {
			alpha = uint8(max(int64(0), remaining.Milliseconds()) * 230 / 350)
		}
		capRect := Rect{X: left, Y: top, Width: widths[index], Height: 36 * scale}
		rect := screenshotEditorScaleRect(capRect, scaleX, scaleY)
		centerY := (rect.Min.Y + rect.Max.Y) / 2
		background := uint8(uint16(24) * uint16(alpha) / 255)
		drawRecordingKeycapBackground(overlay, clip, capRect, scaleX, scaleY, color.RGBA{R: background, G: background, B: background, A: alpha})
		// Single letters such as T/E/S sit in a circular cap; left-padded text reads as off-center.
		drawScreenshotEditorPixelCenteredTextWithFont(overlay, clip, keycap.label, image.Pt((rect.Min.X+rect.Max.X)/2, centerY), 14*scale*scaleY, color.RGBA{R: alpha, G: alpha, B: alpha, A: alpha}, recordingKeycapExportFont())
		left += widths[index] + 6*scale
	}
	draw.Draw(target, clip, overlay, clip.Min, draw.Over)
	return nil
}

// drawRecordingKeycapBackground rasterizes one capsule with fractional pixel
// coverage. Stamping integer-radius discs produces hard stair-step edges in video.
func drawRecordingKeycapBackground(target *image.RGBA, clip image.Rectangle, rect Rect, scaleX, scaleY float32, ink color.RGBA) {
	bounds := image.Rect(
		int(math.Floor(float64(rect.X*scaleX))), int(math.Floor(float64(rect.Y*scaleY))),
		int(math.Ceil(float64((rect.X+rect.Width)*scaleX))), int(math.Ceil(float64((rect.Y+rect.Height)*scaleY))),
	).Intersect(clip).Intersect(target.Bounds())
	if bounds.Empty() {
		return
	}
	raster := vector.NewRasterizer(bounds.Dx(), bounds.Dy())
	screenshotEditorRectRasterPath(raster, rect, min(rect.Width, rect.Height)/2, scaleX, scaleY, bounds.Min, false)
	raster.Draw(target, bounds, image.NewUniform(ink), image.Point{})
}

// recordingToolbarControlLayout places the timer before the recording button slots.
func recordingToolbarControlLayout(scale float32) (panel, timeRect, primary, restart, pointer, keypress, finish, cancel Rect) {
	if scale <= 0 {
		scale = 1
	}
	panel = Rect{Y: 0, Width: recordingToolbarWidth * scale, Height: recordingToolbarHeight * scale}
	controlTop := 10 * scale
	slotLeft := recordingToolbarPad * scale
	timeRect = Rect{X: slotLeft, Y: controlTop, Width: recordingToolbarTimeWidth * scale, Height: recordingToolbarButton * scale}
	slotLeft += (recordingToolbarTimeWidth + recordingToolbarGap) * scale
	button := func() Rect {
		rect := Rect{X: slotLeft + 4*scale, Y: controlTop, Width: recordingToolbarButton * scale, Height: recordingToolbarButton * scale}
		slotLeft += recordingToolbarSlot * scale
		return rect
	}
	primary = button()
	restart = button()
	pointer = button()
	keypress = button()
	finish = button()
	cancel = button()
	return panel, timeRect, primary, restart, pointer, keypress, finish, cancel
}

// drawToolbar renders controls from a locked snapshot so callbacks never retain mutable state.
func (state *recordingToolbarState) drawToolbar(displayList *DisplayList, frame FrameInfo) {
	state.mu.Lock()
	collapsed := state.collapsed
	session := state.session
	showPointer := state.showPointer
	showKeypress := state.showKeypress
	keyboardAvailable := state.keyboardUnavailable == ""
	finishing := state.finishing
	previewPlaying := state.previewPlaying
	exportFormat := state.exportFormat
	formatOpen := state.formatMenu != nil
	hoverTooltip := state.hoverTooltip
	hoverTooltipRect := state.hoverTooltipRect
	state.mu.Unlock()
	recordingStatus := recordingStateReady
	duration := time.Duration(0)
	if session != nil {
		recordingStatus = session.currentState()
		duration = session.EffectiveDuration()
	}
	scale := float32(1)
	if frame.Size.Height > 0 {
		scale = frame.Size.Height / recordingToolbarHeight
	}

	displayList.Clear(Color{})
	if collapsed {
		panel := Rect{Width: frame.Size.Width, Height: frame.Size.Height}
		pause, stop := recordingCompactToolbarButtons(frame.Size)
		scale := pause.Width / recordingToolbarButton
		displayList.FillRoundedRect(panel, 12*scale, Color{R: 30, G: 26, B: 24, A: 248})
		pauseColor := Color{R: 255, G: 255, B: 255, A: 255}
		stopColor := Color{R: 255, G: 107, B: 107, A: 255}
		if finishing || recordingStatus != recordingStateRecording {
			pauseColor.A = 100
		}
		if finishing {
			stopColor.A = 100
		}
		drawRecordingToolbarIcon(displayList, "control.pause", pause, pauseColor, scale)
		drawRecordingToolbarIcon(displayList, "control.stop", stop, stopColor, scale)
		return
	}
	panel, timeRect, primaryRect, restartRect, pointerRect, keypressRect, finishRect, cancelRect := recordingToolbarControlLayout(scale)
	if recordingStatus == recordingStateSave {
		finishRect, cancelRect = keypressRect, finishRect
	}
	panel.Width = frame.Size.Width
	state.timeRect = timeRect
	state.primaryRect = primaryRect
	state.restartRect = restartRect
	state.pointerRect = pointerRect
	state.keypressRect = keypressRect
	state.finishRect = finishRect
	state.cancelRect = cancelRect
	white := Color{R: 255, G: 255, B: 255, A: 255}
	displayList.FillRoundedRect(panel, 18*scale, Color{R: 30, G: 26, B: 24, A: 248})
	displayList.DrawText(formatRecordingDuration(duration), Rect{X: timeRect.X, Y: timeRect.Y + 10*scale, Width: timeRect.Width, Height: 20 * scale}, TextStyle{Size: 14 * scale, Weight: FontWeightSemibold}, white)
	primaryIcon := "control.record"
	primaryColor := Color{R: 255, G: 75, B: 75, A: 255}
	if recordingStatus == recordingStateRecording {
		primaryIcon = "control.pause"
		primaryColor = white
	} else if recordingStatus == recordingStatePaused {
		primaryIcon = "control.play-circle"
		primaryColor = white
	} else if recordingStatus == recordingStateSave {
		primaryIcon = "control.play-circle"
		primaryColor = white
		if previewPlaying {
			primaryIcon = "control.pause"
		}
	}
	drawRecordingToolbarIcon(displayList, primaryIcon, primaryRect, primaryColor, scale)
	drawRecordingToolbarIcon(displayList, "control.refresh", restartRect, white, scale)
	state.formatRect = Rect{}
	if recordingStatus == recordingStateSave {
		state.formatRect = pointerRect
		drawRecordingFormatTrigger(displayList, state.window, state.formatRect, exportFormat, finishing, formatOpen || hoverTooltipRect == state.formatRect, scale)
	} else {
		state.drawToggle(displayList, pointerRect, "screenshot.cursor", showPointer, true, scale)
		state.drawToggle(displayList, keypressRect, "control.keyboard", showKeypress, keyboardAvailable, scale)
	}
	finishIcon := "control.stop"
	if recordingStatus == recordingStateSave {
		finishIcon = "control.download"
	}
	finishColor := Color{R: 255, G: 107, B: 107, A: 255}
	if finishing {
		finishColor.A = 100
	}
	drawRecordingToolbarIcon(displayList, finishIcon, finishRect, finishColor, scale)
	drawRecordingToolbarIcon(displayList, "control.close", cancelRect, Color{R: 255, G: 107, B: 107, A: 255}, scale)
	if recordingStatus != recordingStateReady {
		drawScreenshotEditorToolTooltip(displayList, state.window, frame.Size, hoverTooltipRect, Rect{}, hoverTooltip, scale)
	}
}

// recordingCompactToolbarButtons splits the edge-aligned surface into pause and stop targets.
func recordingCompactToolbarButtons(size Size) (pause, stop Rect) {
	if size.Width > size.Height {
		width := size.Width / 2
		return Rect{Width: width, Height: size.Height}, Rect{X: width, Width: width, Height: size.Height}
	}
	height := size.Height / 2
	return Rect{Width: size.Width, Height: height}, Rect{Y: height, Width: size.Width, Height: height}
}

func (state *recordingToolbarState) drawToggle(displayList *DisplayList, rect Rect, icon string, enabled, available bool, scale float32) {
	if scale <= 0 {
		scale = 1
	}
	color := Color{R: 255, G: 255, B: 255, A: 255}
	if !available {
		color.A = 80
	} else if enabled {
		displayList.FillRoundedRect(rect, 10*scale, Color{R: 255, G: 255, B: 255, A: 40})
	}
	drawRecordingToolbarIcon(displayList, icon, rect, color, scale)
}

// drawRecordingToolbarIcon balances visible glyphs despite different padding in the shared SVGs.
func drawRecordingToolbarIcon(displayList *DisplayList, icon string, rect Rect, color Color, scale float32) {
	// Target roughly 18 logical units of artwork; the solid stop stays slightly smaller for equal visual weight.
	size := float32(24)
	switch icon {
	case "control.pause":
		icon = "action.pause"
		size = 26
	case "control.stop":
		size = 32
	case "control.close":
		size = 28
	case "control.refresh", "control.play-circle", "control.keyboard":
		size = 22
	case "screenshot.cursor":
		size = 20
	}
	drawScreenshotEditorToolbarIconSized(displayList, icon, rect, color, scale, size)
}

func formatRecordingDuration(duration time.Duration) string {
	seconds := int(duration / time.Second)
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

// toolbarPointer applies state-aware controls and locks capture options after preparation begins.
func (state *recordingToolbarState) toolbarPointer(event PointerEvent) {
	if event.Kind == PointerMove || event.Kind == PointerLeave {
		state.mu.Lock()
		if state.collapsed {
			state.mu.Unlock()
			return
		}
		current := recordingStateReady
		if state.session != nil {
			current = state.session.currentState()
		}
		if event.Kind == PointerLeave {
			state.hoverTooltip = ""
			state.hoverTooltipRect = Rect{}
		} else {
			state.hoverTooltipRect, state.hoverTooltip = state.tooltipAt(event.Position, current)
		}
		window := state.window
		border := state.border
		state.mu.Unlock()
		if window != nil {
			_ = window.Invalidate()
		}
		if border != nil {
			_ = border.Invalidate()
		}
		return
	}
	if event.Kind != PointerDown || event.Button != PointerButtonPrimary {
		return
	}
	state.mu.Lock()
	menuOpen := state.formatMenu != nil
	formatHit := screenshotEditorRectContains(state.formatRect, event.Position)
	state.mu.Unlock()
	state.closeFormatMenu()
	if menuOpen && formatHit {
		return
	}
	state.mu.Lock()
	if state.finishing || state.cancelled || state.runtimeDialog != nil {
		state.mu.Unlock()
		return
	}
	session := state.session
	if state.collapsed {
		bounds := state.collapsedBounds
		state.mu.Unlock()
		pause, stop := recordingCompactToolbarButtons(Size{Width: bounds.Width, Height: bounds.Height})
		if screenshotEditorRectContains(stop, event.Position) {
			state.finish()
		} else if screenshotEditorRectContains(pause, event.Position) && session != nil && session.Pause() == nil {
			state.setToolbarCollapsed(false)
		}
		return
	}
	current := recordingStateReady
	if session != nil {
		current = session.currentState()
	}
	locked := current != recordingStateReady
	switch {
	case formatHit && current == recordingStateSave:
		state.mu.Unlock()
		state.openFormatMenu()
		return
	case screenshotEditorRectContains(state.pointerRect, event.Position) && !locked:
		state.showPointer = !state.showPointer
	case screenshotEditorRectContains(state.keypressRect, event.Position) && !locked:
		if state.keyboardUnavailable == "" {
			state.showKeypress = !state.showKeypress
			if !state.showKeypress {
				state.resetRecordingKeyChord()
			}
		}
	case screenshotEditorRectContains(state.primaryRect, event.Position):
		state.mu.Unlock()
		state.primaryAction(current)
		return
	case screenshotEditorRectContains(state.restartRect, event.Position) && session != nil:
		state.mu.Unlock()
		state.restart()
		return
	case screenshotEditorRectContains(state.finishRect, event.Position) && session != nil:
		state.mu.Unlock()
		state.finish()
		return
	case screenshotEditorRectContains(state.cancelRect, event.Position):
		state.mu.Unlock()
		state.cancel()
		return
	}
	window := state.window
	state.mu.Unlock()
	if window != nil {
		_ = window.Invalidate()
	}
}

// tooltipAt resolves the localized hint for the visible control under the pointer.
func (state *recordingToolbarState) tooltipAt(point Point, current recordingState) (Rect, string) {
	switch {
	case current == recordingStateSave && screenshotEditorRectContains(state.formatRect, point):
		return state.formatRect, state.options.RecordingTooltips.Format
	case screenshotEditorRectContains(state.primaryRect, point):
		switch current {
		case recordingStateRecording:
			return state.primaryRect, state.options.RecordingTooltips.Pause
		case recordingStatePaused:
			return state.primaryRect, state.options.RecordingTooltips.Resume
		case recordingStateSave:
			if state.previewPlaying {
				return state.primaryRect, state.options.RecordingTooltips.Pause
			}
			return state.primaryRect, state.options.RecordingTooltips.Play
		default:
			return state.primaryRect, state.options.RecordingTooltips.Start
		}
	case screenshotEditorRectContains(state.restartRect, point):
		return state.restartRect, state.options.RecordingTooltips.Restart
	case screenshotEditorRectContains(state.pointerRect, point):
		return state.pointerRect, state.options.RecordingTooltips.ShowPointer
	case screenshotEditorRectContains(state.keypressRect, point):
		if state.keyboardUnavailable != "" {
			return state.keypressRect, state.keyboardUnavailable
		}
		return state.keypressRect, state.options.RecordingTooltips.ShowKeypress
	case screenshotEditorRectContains(state.finishRect, point):
		if current == recordingStateSave {
			return state.finishRect, state.options.RecordingTooltips.Save
		}
		return state.finishRect, state.options.RecordingTooltips.Finish
	case screenshotEditorRectContains(state.cancelRect, point):
		return state.cancelRect, state.options.RecordingTooltips.Cancel
	}
	return Rect{}, ""
}

// primaryAction dispatches start, pause, and resume through the recording state machine.
func (state *recordingToolbarState) primaryAction(current recordingState) {
	switch current {
	case recordingStateReady:
		state.start()
	case recordingStateRecording:
		state.mu.Lock()
		session := state.session
		state.mu.Unlock()
		_ = session.Pause()
	case recordingStatePaused:
		state.mu.Lock()
		session := state.session
		collapse := state.collapseWhileActive
		fps := state.fps
		state.mu.Unlock()
		if collapse {
			state.setToolbarCollapsed(true)
			go func() {
				time.Sleep(time.Second / time.Duration(fps))
				_ = session.Resume()
			}()
		} else {
			_ = session.Resume()
		}
	case recordingStateSave:
		state.togglePreview()
	}
	_ = state.window.Invalidate()
}

// newSession binds desktop capture, live annotation composition, and H.264 encoding for one take.
func (state *recordingToolbarState) newSession() (*recordingSession, error) {
	state.mu.Lock()
	fps, showPointer, showKeypress, selection := state.fps, state.showPointer, state.showKeypress, state.selection
	state.mu.Unlock()
	pixelSelection, err := screenshotEditorPixelSelection(image.Rect(0, 0, state.editor.image.Width, state.editor.image.Height), selection, state.frameSize)
	if err != nil {
		return nil, err
	}
	pixelSelection = normalizeRecordingPixelBounds(pixelSelection)
	if pixelSelection.Empty() {
		return nil, errors.New("recording selection is too small")
	}
	captureFrame := func() (image.Image, error) {
		if state.platform.captureDesktopRect != nil {
			return state.platform.captureDesktopRect(pixelSelection)
		}
		capture, captureErr := state.platform.captureDesktop()
		if captureErr != nil {
			return nil, captureErr
		}
		defer capture.close()
		return cropRecordingFrame(capture.source, pixelSelection)
	}
	releaseCapture := func() {}
	var captureInto func(*image.RGBA) error
	if state.platform.openRecordingCapture != nil {
		captureFn, releaseFn, captureErr := state.platform.openRecordingCapture(pixelSelection)
		if captureErr != nil {
			return nil, captureErr
		}
		captureInto = captureFn
		releaseCapture = releaseFn
	}
	return newRecordingSession(recordingSessionConfig{
		FPS: fps, ShowPointer: showPointer, ShowKeypress: showKeypress, PixelBounds: image.Rect(0, 0, pixelSelection.Dx(), pixelSelection.Dy()),
		Capture: captureFrame, CaptureInto: captureInto,
		Compose: func(source image.Image) (*image.RGBA, error) {
			frame, composeErr := cropRecordingFrame(source, pixelSelection)
			if composeErr != nil {
				return nil, composeErr
			}
			if state.platform.recordingFrameIsRGBA {
				swapRecordingFrameRedBlue(frame)
			}
			state.editor.mu.Lock()
			uiScale := max(float32(1), state.editor.uiScale)
			chromeScale := state.editor.chromeScale
			state.editor.mu.Unlock()
			if chromeScale != nil {
				uiScale = max(uiScale, chromeScale(selection))
			}
			// macOS window coordinates are points, while exported frames contain Retina pixels.
			pixelScaleX := float32(state.editor.image.Width) / state.frameSize.Width
			pixelScaleY := float32(state.editor.image.Height) / state.frameSize.Height
			uiScale *= pixelScaleY
			state.mu.Lock()
			state.pruneRecordingKeycaps(time.Now())
			keycaps := append([]recordingKeycap(nil), state.keycaps...)
			state.mu.Unlock()
			var pointer *Point
			if showPointer && state.platform.cursorPosition != nil {
				pointer = state.platform.cursorPosition()
				if pointer != nil {
					pointer = &Point{X: pointer.X * pixelScaleX, Y: pointer.Y * pixelScaleY}
				}
			}
			if overlayErr := applyRecordingOverlays(frame, pixelSelection, pointer, keycaps, showPointer, showKeypress, time.Now(), uiScale); overlayErr != nil {
				return nil, overlayErr
			}
			return frame, nil
		},
		Encoder: &ffmpegRecordingEncoder{}, Release: releaseCapture, Diagnostics: true,
		BeforeCapture: func(ctx context.Context) error {
			// Hide the countdown overlay and wait for the compositor to present the
			// clean desktop before captureLoop samples frame 0.
			if state.overlayManaged != nil {
				_ = Call(state.syncRecordingSurfaces)
			}
			if state.platform.waitRecordingOverlayHidden != nil {
				return state.platform.waitRecordingOverlayHidden(ctx)
			}
			if state.overlayManaged == nil {
				return ctx.Err()
			}
			return sleepRecordingContext(ctx, recordingOverlayHideSettle)
		},
		OnChanged: func() {
			_ = Call(func() {
				state.syncRecordingSurfaces()
				if state.window != nil {
					_ = state.window.Invalidate()
				}
				if state.overlay != nil {
					_ = state.overlay.Invalidate()
				}
				if state.border != nil {
					_ = state.border.Invalidate()
				}
			})
		},
	})
}

// start locks the selected region and begins the countdown.
func (state *recordingToolbarState) start() {
	if _, err := recordingFFmpegPath(); err != nil {
		state.openRuntimeDialog()
		return
	}
	session, err := state.newSession()
	if err == nil {
		state.mu.Lock()
		state.session = session
		state.lastError = ""
		state.mu.Unlock()
		err = session.Start(context.Background())
		if err == nil {
			state.syncRecordingSurfaces()
			state.mu.Lock()
			collapse := state.collapseWhileActive
			state.mu.Unlock()
			if collapse {
				state.setToolbarCollapsed(true)
			}
		}
	}
	if err != nil {
		state.mu.Lock()
		state.lastError = err.Error()
		state.mu.Unlock()
	}
	_ = state.window.Invalidate()
}

// setToolbarCollapsed switches to the compact controls while a take is active.
func (state *recordingToolbarState) setToolbarCollapsed(collapsed bool) {
	state.mu.Lock()
	if state.collapsed == collapsed || (collapsed && !state.collapseWhileActive) {
		state.mu.Unlock()
		return
	}
	state.collapsed = collapsed
	state.hoverTooltip = ""
	state.hoverTooltipRect = Rect{}
	bounds := state.expandedBounds
	if collapsed {
		bounds = state.collapsedBounds
	}
	state.mu.Unlock()
	if err := state.setToolbarBounds(bounds); err != nil {
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("update recording toolbar bounds: %s", diagnostic.ErrorKind(err)))
	}
}

func (state *recordingToolbarState) setToolbarBounds(bounds Rect) error {
	if err := setScreenshotScrollingWindowBounds(state.window, state.platform, bounds, state.frameSize); err != nil {
		return err
	}
	return state.window.Invalidate()
}

// restart discards the current MP4 and starts a fresh countdown with the same selection.
func (state *recordingToolbarState) restart() {
	state.resetRecording(true)
}

// resetRecording waits for capture off the UI thread, then resets controls or starts another take.
func (state *recordingToolbarState) resetRecording(restart bool) {
	state.mu.Lock()
	if state.finishing || state.cancelled {
		state.mu.Unlock()
		return
	}
	state.finishing = true
	previous := state.session
	state.mu.Unlock()
	state.stopPreview()
	go func() {
		if previous != nil {
			_ = previous.Cancel()
		}
		if err := Call(func() {
			state.mu.Lock()
			if state.cancelled {
				state.mu.Unlock()
				return
			}
			state.session = nil
			state.keycaps = nil
			state.resetRecordingKeyChord()
			state.lastError = ""
			state.previewPoster = nil
			state.previewFrame = nil
			state.finishing = false
			state.mu.Unlock()
			_ = state.positionToolbar()
			if restart {
				state.start()
			} else {
				state.syncRecordingSurfaces()
				if state.window != nil {
					_ = state.window.Invalidate()
				}
			}
		}); err != nil {
			state.setFinishError(err)
		}
	}()
}

// finish stops an in-progress take, or opens Save As only after the user asks to download.
func (state *recordingToolbarState) finish() {
	state.mu.Lock()
	if state.finishing || state.cancelled {
		state.mu.Unlock()
		return
	}
	session := state.session
	state.mu.Unlock()
	if session == nil {
		return
	}
	switch session.currentState() {
	case recordingStateSave:
		state.saveRecording()
	case recordingStateCountdown, recordingStatePreparing:
		state.resetRecording(false)
	default:
		state.stopRecording()
	}
}

// stopFromCaptureCommand lets the screenshot shortcut finish an active take.
func (state *recordingToolbarState) stopFromCaptureCommand() bool {
	switch state.recordingStatus() {
	case recordingStateCountdown, recordingStateRecording, recordingStatePaused, recordingStateError:
		state.finish()
		return true
	case recordingStateFinalizing, recordingStateSave, recordingStateClosed:
		return true
	default:
		return false
	}
}

// stopRecording finalizes the MP4 and keeps the overlay open for in-place preview.
func (state *recordingToolbarState) stopRecording() {
	state.mu.Lock()
	if state.finishing || state.cancelled {
		state.mu.Unlock()
		return
	}
	state.finishing = true
	session := state.session
	selection := state.selection
	state.mu.Unlock()
	go func() {
		path, err := session.Finish()
		if err != nil {
			state.setFinishError(err)
			return
		}
		width, height := recordingPreviewPixelSize(selection.Width, selection.Height)
		poster, posterErr := extractRecordingPreviewFrame(path, width, height)
		var preview *Image
		if posterErr == nil {
			preview, posterErr = NewImage(poster)
		}
		state.mu.Lock()
		if state.cancelled {
			state.mu.Unlock()
			return
		}
		state.finishing = false
		state.previewWidth = width
		state.previewHeight = height
		if posterErr == nil {
			state.previewPoster = preview
			state.previewFrame = preview
			state.lastError = ""
		} else {
			state.lastError = posterErr.Error()
		}
		overlay := state.overlay
		border := state.border
		window := state.window
		state.mu.Unlock()
		if overlay != nil {
			_ = overlay.Invalidate()
		}
		if border != nil {
			_ = border.Invalidate()
		}
		if window != nil {
			_ = window.Invalidate()
		}
		_ = Call(state.syncRecordingSurfaces)
	}()
}

// The destination picker and export share one hidden interval. A queued preview update
// must not raise the toolbar or recreate the native border over the modal dialog.
func (state *recordingToolbarState) chooseRecordingExportPath(format recordingExportFormat, saveFile func(SaveFileOptions) (string, error)) (string, error) {
	state.mu.Lock()
	state.exporting = true
	state.mu.Unlock()
	state.closeScrollBorder()
	if err := state.setManagedVisible(state.overlayManaged, false); err != nil {
		return "", err
	}
	if err := state.setManagedVisible(state.borderManaged, false); err != nil {
		return "", err
	}
	if state.window != nil {
		if err := state.window.Hide(); err != nil {
			return "", err
		}
	}
	defaultName := time.Now().Format("20060102_150405") + "_wox_recording." + format.extension()
	path, err := saveFile(SaveFileOptions{Title: state.options.RecordingTooltips.Save, DefaultFileName: defaultName, Extension: format.extension()})
	if path == "" && err == nil {
		state.restorePreviewSurfacesAfterDialog()
	}
	return path, err
}

func (state *recordingToolbarState) restorePreviewSurfacesAfterDialog() {
	state.mu.Lock()
	wasExporting := state.exporting
	state.exporting = false
	state.mu.Unlock()
	if wasExporting && state.window != nil {
		_, _ = state.window.Show()
	}
	state.syncRecordingSurfaces()
	if state.window != nil {
		_ = state.window.Invalidate()
	}
	if state.overlay != nil {
		_ = state.overlay.Invalidate()
	}
	if state.border != nil {
		_ = state.border.Invalidate()
	}
}

// saveRecording asks for a destination only when the download control is used.
func (state *recordingToolbarState) saveRecording() {
	state.mu.Lock()
	if state.finishing || state.cancelled {
		state.mu.Unlock()
		return
	}
	state.finishing = true
	session := state.session
	exportFormat := state.exportFormat
	state.lastError = ""
	ctx, cancel := context.WithCancel(context.Background())
	state.exportCancel = cancel
	state.mu.Unlock()
	go func() {
		defer cancel()
		state.stopPreview()
		var target string
		var saveErr error
		callErr := Call(func() {
			target, saveErr = state.chooseRecordingExportPath(exportFormat, state.window.SaveFile)
		})
		if callErr != nil {
			state.setFinishError(callErr)
			return
		}
		if saveErr != nil {
			state.setFinishError(saveErr)
			return
		}
		if target == "" {
			state.mu.Lock()
			state.exportCancel = nil
			state.finishing = false
			window := state.window
			state.mu.Unlock()
			if window != nil {
				_ = window.Invalidate()
			}
			return
		}
		target = recordingExportPath(target, exportFormat)
		notificationID := fmt.Sprintf("wox-recording-export-%p", state)
		showProgress := func(percent int) {
			message := state.options.RecordingTooltips.Exporting
			if percent >= 0 {
				message = fmt.Sprintf(state.options.RecordingTooltips.ExportProgress, percent)
			}
			_ = Call(func() {
				textoverlay.Show(textoverlay.Options{
					Window:  overlay.WindowOptions{ID: notificationID, Anchor: overlay.AnchorBottomCenter, OffsetY: -80, Movable: true},
					Message: message, Loading: true,
				})
			})
		}
		showProgress(-1)
		err := session.Save(ctx, target, exportFormat, showProgress)
		overlay.Close(notificationID)
		if err != nil {
			state.setFinishError(err)
			return
		}
		kind := "video"
		if exportFormat != recordingExportMP4 {
			kind = "image"
		}
		state.complete(recordingUIResult{result: ScreenshotResult{
			ArtifactKind: kind, ArtifactPath: target, LogicalSelection: state.platform.logicalSelection(state.selection, state.frameSize),
		}})
	}()
}

// setFinishError re-enables Finish so the same finalized temporary file can be retried.
func (state *recordingToolbarState) setFinishError(err error) {
	state.mu.Lock()
	if state.cancelled {
		state.mu.Unlock()
		return
	}
	state.exportFailed = state.exportCancel != nil
	state.exportCancel = nil
	state.finishing = false
	state.lastError = err.Error()
	state.mu.Unlock()
	util.GetLogger().Warn(context.Background(), fmt.Sprintf("recording operation failed: %s", diagnostic.ErrorKind(err)))
	_ = Call(state.restorePreviewSurfacesAfterDialog)
}

// togglePreview starts or stops in-overlay playback of the finalized recording.
func (state *recordingToolbarState) togglePreview() {
	state.mu.Lock()
	playing := state.previewPlaying
	state.mu.Unlock()
	if playing {
		state.stopPreview()
		return
	}
	state.startPreview()
}

// stopPreview returns the overlay to the poster frame and tears down the decoder.
func (state *recordingToolbarState) stopPreview() {
	state.mu.Lock()
	cancel := state.previewStop
	state.previewStop = nil
	state.previewPlaying = false
	state.previewFrame = state.previewPoster
	overlay := state.overlay
	window := state.window
	state.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if overlay != nil {
		_ = overlay.Invalidate()
	}
	if window != nil {
		_ = window.Invalidate()
	}
}

// startPreview decodes the finalized MP4 into the selection overlay until the user pauses or it ends.
func (state *recordingToolbarState) startPreview() {
	state.mu.Lock()
	if state.previewPlaying {
		state.mu.Unlock()
		return
	}
	session := state.session
	width, height := state.previewWidth, state.previewHeight
	state.mu.Unlock()
	if session == nil || session.currentState() != recordingStateSave {
		return
	}
	path := session.TempPath()
	if path == "" || width < 2 || height < 2 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	state.mu.Lock()
	state.previewStop = cancel
	state.previewPlaying = true
	state.mu.Unlock()
	go func() {
		err := pumpRecordingPreview(ctx, path, width, height, func(frame *image.RGBA) error {
			preview, imageErr := NewImage(frame)
			if imageErr != nil {
				return imageErr
			}
			state.mu.Lock()
			if !state.previewPlaying {
				state.mu.Unlock()
				return context.Canceled
			}
			state.previewFrame = preview
			overlay := state.overlay
			state.mu.Unlock()
			if overlay != nil {
				_ = overlay.Invalidate()
			}
			return nil
		})
		state.mu.Lock()
		state.previewPlaying = false
		state.previewStop = nil
		state.previewFrame = state.previewPoster
		if err != nil && !errors.Is(err, context.Canceled) {
			state.lastError = err.Error()
		}
		overlay := state.overlay
		window := state.window
		state.mu.Unlock()
		if overlay != nil {
			_ = overlay.Invalidate()
		}
		if window != nil {
			_ = window.Invalidate()
		}
	}()
}

// cancel keeps the UI queue free while capture finishes any pending native UI calls.
func (state *recordingToolbarState) cancel() {
	state.mu.Lock()
	if state.cancelled {
		state.mu.Unlock()
		return
	}
	state.cancelled = true
	state.finishing = true
	if state.exportCancel != nil {
		state.exportCancel()
	}
	session := state.session
	state.mu.Unlock()
	state.stopPreview()
	go func() {
		// On macOS, cursor sampling waits on the main queue. Waiting here from a
		// pointer callback deadlocked that queue against the capture worker.
		if session != nil {
			_ = session.Cancel()
		}
		state.complete(recordingUIResult{result: ScreenshotResult{Cancelled: true}})
	}()
}

func (state *recordingToolbarState) complete(result recordingUIResult) {
	select {
	case state.result <- result:
	default:
	}
}

func (state *recordingToolbarState) closed() {
	state.cancel()
}

// borderPointer moves and resizes the ready selection without the screenshot "draw a new region" path.
func (state *recordingToolbarState) borderPointer(event PointerEvent) {
	state.mu.Lock()
	modal := state.runtimeDialog != nil
	state.mu.Unlock()
	if modal {
		return
	}
	if event.Kind == PointerDown {
		state.closeFormatMenu()
	}
	state.mu.Lock()
	session := state.session
	if session != nil && session.currentState() == recordingStateSave {
		selection := state.selection
		origin := state.borderOrigin
		state.mu.Unlock()
		point := Point{X: event.Position.X + origin.X, Y: event.Position.Y + origin.Y}
		if event.Kind == PointerDown && event.Button == PointerButtonPrimary && screenshotEditorRectContains(selection, point) {
			state.togglePreview()
		}
		return
	}
	if session != nil && session.currentState() != recordingStateReady {
		state.mu.Unlock()
		return
	}
	origin := state.borderOrigin
	state.mu.Unlock()
	if state.editor == nil {
		return
	}
	point := Point{X: event.Position.X + origin.X, Y: event.Position.Y + origin.Y}
	if event.Kind == PointerLeave {
		state.updateBorderCursor(nil)
		return
	}
	defer state.updateBorderCursor(&point)
	switch event.Kind {
	case PointerDown:
		if event.Button != PointerButtonPrimary {
			return
		}
		scale := state.toolbarChromeScale()
		state.editor.mu.Lock()
		state.editor.uiScale = scale
		if !recordingSelectionEdgeContains(state.editor.selection, point, recordingSelectionInteractiveTolerance(scale)) {
			state.editor.mu.Unlock()
			return
		}
		started := state.editor.beginSelectionEditLocked(point)
		if !started {
			// The editor only moves points inside the selection; recording also accepts the stroke's outer hit band.
			state.editor.editMode = screenshotEditorEditMoveSelection
			state.editor.editOriginalRect = state.editor.selection
			state.editor.pointerCursor = PointerCursorMove
		}
		state.editor.mu.Unlock()
		state.syncSelectionFromEditor()
		state.hideToolbarForSelectionEdit()
	case PointerMove:
		state.editor.mu.Lock()
		editing := state.editor.editMode != screenshotEditorEditNone
		if editing {
			state.editor.updateSelectEditLocked(point, event.Modifiers)
		}
		state.editor.mu.Unlock()
		if editing {
			state.syncSelectionFromEditor()
		}
	case PointerUp:
		state.finishRecordingSelectionEdit()
	}
}

// syncSelectionFromEditor copies the live screenshot rect onto the recording chrome.
func (state *recordingToolbarState) syncSelectionFromEditor() {
	state.editor.mu.Lock()
	selection := state.editor.selection
	state.editor.mu.Unlock()
	state.mu.Lock()
	state.selection = selection
	state.mu.Unlock()
	if state.border != nil {
		_ = state.border.Invalidate()
	}
}

// finishRecordingSelectionEdit snaps the even H.264 crop and restores idle chrome.
func (state *recordingToolbarState) finishRecordingSelectionEdit() {
	state.editor.mu.Lock()
	state.editor.editMode = screenshotEditorEditNone
	selection := state.editor.selection
	source := state.editor.image
	state.editor.mu.Unlock()
	if source != nil {
		if normalized, err := normalizeRecordingLogicalSelection(image.Rect(0, 0, source.Width, source.Height), selection, state.frameSize); err == nil {
			selection = normalized
			state.editor.mu.Lock()
			state.editor.setSelectionLocked(normalized)
			state.editor.mu.Unlock()
		}
	}
	state.mu.Lock()
	state.selection = selection
	state.mu.Unlock()
	if state.border != nil {
		_ = state.border.Invalidate()
	}
	state.showToolbarAfterSelectionEdit()
	_ = state.positionOverlay()
}

// hideToolbarForSelectionEdit parks the bar off-screen. Hide() would restore the screenshot
// window's previous foreground and drop mouse capture mid-drag.
func (state *recordingToolbarState) hideToolbarForSelectionEdit() {
	if state.window == nil {
		return
	}
	_ = setScreenshotScrollingWindowBounds(state.window, state.platform, Rect{X: -10000, Y: -10000, Width: 1, Height: 1}, state.frameSize)
}

// showToolbarAfterSelectionEdit restores the bar using the shared screenshot placement.
func (state *recordingToolbarState) showToolbarAfterSelectionEdit() {
	if state.window == nil {
		return
	}
	_ = state.positionToolbar()
}
