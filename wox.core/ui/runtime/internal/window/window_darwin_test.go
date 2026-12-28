//go:build darwin

package window

import (
	"runtime"
	"testing"
	"testing/synctest"
	"time"
	"weak"

	"wox/util"
)

// A transient miss must keep the built list intact without blocking a newer frame.
func TestDarwinSurfaceBusyRetriesSameFrameWithinBudget(t *testing.T) {
	// The first debug write lazily starts log rotation. Both its channel
	// and the maintenance goroutine must belong to the real clock.
	util.GetLogger().Debug(t.Context(), "starting renderer retry test")
	synctest.Test(t, func(t *testing.T) {
		w := &platformWindow{renderWake: make(chan struct{}, 1)}
		w.drawFrame(FrameInfo{})
		<-w.renderWake
		frame := w.pendingFrame
		frame.displayList.frameID = 7
		for _, delay := range []time.Duration{2 * time.Millisecond, 4 * time.Millisecond, 8 * time.Millisecond} {
			w.pendingFrame = nil
			start := time.Now()
			if !w.requeueBusyFrame(frame) {
				t.Fatal("dropped an unencoded frame before the retry budget expired")
			}
			<-w.renderWake
			if time.Since(start) != delay || w.pendingFrame != frame || frame.displayList.frameID != 7 {
				t.Fatalf("expected original frame after %v, got %+v after %v", delay, w.pendingFrame, time.Since(start))
			}
		}
		w.pendingFrame = nil
		if w.requeueBusyFrame(frame) || w.requeueBusyFrame(&darwinRenderFrame{}) || w.pendingFrame != nil {
			t.Fatal("exhausted and synchronous frames must use the ordinary damage fallback")
		}
	})
}

// An edit may arrive while native acquisition is still checking the surfaces.
func TestDarwinSurfaceBusyPreservesNewerEdit(t *testing.T) {
	metrics := newFrameMetricsRecorder()
	w := &platformWindow{options: WindowOptions{frameMetrics: metrics}}
	w.drawFrame(FrameInfo{})
	old := w.pendingFrame
	w.pendingFrame = nil
	old.displayList.SetNativeDamage(Rect{X: 10, Width: 10, Height: 20})
	w.drawFrame(FrameInfo{})
	newer := w.pendingFrame
	newer.displayList.SetNativeDamage(Rect{X: 20, Width: 10, Height: 20})
	if !w.requeueBusyFrame(old) || w.pendingFrame != newer {
		t.Fatal("busy frame replaced a newer edit")
	}
	if got := newer.displayList.NativeDamage(); got != (Rect{X: 10, Width: 20, Height: 20}) {
		t.Fatalf("lost damage from the busy frame: %+v", got)
	}
	if got := metrics.current(); got.CoalescedFrameCount != 1 || !got.Recent[0].Coalesced || got.BackpressuredFrameCount != 0 {
		t.Fatal("superseded frame should be counted once as coalesced")
	}
	if w.spareDisplayList != old.displayList || old.displayList.frameID != 0 {
		t.Fatal("superseded list was not recycled")
	}
}

// A retry timer cannot resurrect a frame replaced by a resize or retired on hide.
func TestDarwinSurfaceBusyRetiresQueuedRetry(t *testing.T) {
	util.GetLogger().Debug(t.Context(), "starting queued retry retirement test")
	synctest.Test(t, func(t *testing.T) {
		for _, hide := range []bool{true, false} {
			w := &platformWindow{renderWake: make(chan struct{}, 1)}
			frame := &darwinRenderFrame{displayList: &DisplayList{}, surfaceRetriesLeft: 1}
			if !w.requeueBusyFrame(frame) {
				t.Fatal("missing retry")
			}
			if hide {
				w.discardHiddenFrames()
			} else {
				w.drawFrameSync(FrameInfo{}, true)
				<-w.renderWake
			}
			time.Sleep(darwinSurfaceBusyRetryBaseDelay)
			if w.pendingFrame != nil || len(w.renderWake) != 0 {
				t.Fatalf("stale retry woke renderer after retirement, hide=%t", hide)
			}
		}
	})
}

// A hidden window has no native presentation to compare with its next frame.
func TestDarwinHideClearsPresentationHistory(t *testing.T) {
	w := &platformWindow{spritePlanes: SpriteBehindContent | SpriteAboveContent, animationFrame: &darwinRenderFrame{}}
	w.discardHiddenFrames()
	if w.spritePlanes != 0 || w.animationFrame != nil {
		t.Fatal("retained damage history for a retired surface")
	}
}

func TestDarwinQueueFramePreservesReplacedNativeDamage(t *testing.T) {
	window := &platformWindow{}
	frameID := uint64(0)
	frame := func(damage Rect) *darwinRenderFrame {
		frameID++
		displayList := &DisplayList{frameID: frameID}
		displayList.SetNativeDamage(damage)
		return &darwinRenderFrame{displayList: displayList}
	}

	window.queueFrame(frame(Rect{X: 10, Y: 10, Width: 20, Height: 20}))
	partial := frame(Rect{X: 30, Y: 10, Width: 20, Height: 20})
	window.queueFrame(partial)
	if got, want := partial.displayList.NativeDamage(), (Rect{X: 10, Y: 10, Width: 40, Height: 20}); got != want {
		t.Fatalf("coalesced native damage = %+v, want %+v", got, want)
	}
	if partial.coalescedFrameCount != 1 || partial.firstCoalescedFrameID != 1 || partial.lastCoalescedFrameID != 1 {
		t.Fatalf("coalesced frame metadata = %+v, want one replaced frame 1", partial)
	}

	full := frame(Rect{})
	window.queueFrame(full)
	partialAfterFull := frame(Rect{X: 40, Y: 40, Width: 10, Height: 10})
	window.queueFrame(partialAfterFull)
	if got := partialAfterFull.displayList.NativeDamage(); got != (Rect{}) {
		t.Fatalf("native damage after replaced full frame = %+v, want full frame", got)
	}
	if partialAfterFull.coalescedFrameCount != 3 || partialAfterFull.firstCoalescedFrameID != 1 || partialAfterFull.lastCoalescedFrameID != 3 {
		t.Fatalf("accumulated coalesced frame metadata = %+v, want three replacements from 1 through 3", partialAfterFull)
	}
}

func TestDarwinRestoreFrameDamage(t *testing.T) {
	window := &platformWindow{}
	window.restoreFrameDamage(Rect{X: 10, Y: 10, Width: 20, Height: 20})
	window.restoreFrameDamage(Rect{X: 30, Y: 10, Width: 20, Height: 20})
	if got, want := window.consumePendingDamage(), (Rect{X: 10, Y: 10, Width: 40, Height: 20}); got != want {
		t.Fatalf("restored native damage = %+v, want %+v", got, want)
	}

	window.restoreFrameDamage(Rect{})
	window.restoreFrameDamage(Rect{X: 40, Y: 40, Width: 10, Height: 10})
	if !window.damagePending || !window.fullDamage {
		t.Fatalf("restored full native damage was not retained")
	}
	if got := window.consumePendingDamage(); got != (Rect{}) {
		t.Fatalf("restored full native damage = %+v, want full frame", got)
	}
}

func TestDarwinRenderDiagnosticNames(t *testing.T) {
	tests := map[uint8]string{
		darwinRenderDiagnosticWindowUnavailable:  "presentation_window_unavailable",
		darwinRenderDiagnosticRendererReplaced:   "presentation_renderer_replaced",
		darwinRenderDiagnosticGenerationMismatch: "presentation_generation_mismatch",
		darwinRenderDiagnosticStaleSequence:      "presentation_stale_sequence",
		darwinRenderDiagnosticRecovered:          "presentation_recovered",
		99:                                       "presentation_unknown",
	}
	for event, want := range tests {
		if got := darwinRenderDiagnosticName(event); got != want {
			t.Fatalf("diagnostic event %d = %q, want %q", event, got, want)
		}
	}
}

func TestDarwinFrameStatusNames(t *testing.T) {
	if got := darwinFrameStatusName(1); got != "native_skipped" {
		t.Fatalf("skipped status = %q", got)
	}
	if got := darwinFrameStatusName(2); got != "surface_busy" {
		t.Fatalf("surface busy status = %q", got)
	}
	if got := darwinFrameStatusName(-1); got != "native_error" {
		t.Fatalf("error status = %q", got)
	}
}

func TestDarwinRecoverableFrameStatusDoesNotLatchRenderError(t *testing.T) {
	window := &platformWindow{}
	window.recordRenderError("skip macOS frame", 1)
	window.recordRenderError("present macOS frame", 2)
	if window.renderErr != nil {
		t.Fatalf("recoverable frame status latched render error: %v", window.renderErr)
	}
}

func TestDarwinSurfaceBusyRetryCoalescesAndBacksOffWhileDamageIsPending(t *testing.T) {
	fired := make(chan struct{}, 8)
	window := &platformWindow{
		surfaceBusyRetryFn: func() {
			fired <- struct{}{}
		},
	}

	damage := Rect{X: 2, Y: 3, Width: 10, Height: 12}
	window.restoreFrameDamage(damage)
	window.scheduleSurfaceBusyRetry()
	window.scheduleSurfaceBusyRetry()
	if window.surfaceBusyRetryCount != 1 {
		t.Fatalf("coalesced retry count = %d, want 1", window.surfaceBusyRetryCount)
	}

	select {
	case <-fired:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("first surface_busy retry did not fire")
	}

	for attempt := 2; attempt <= darwinSurfaceBusyFastRetryCount; attempt++ {
		window.scheduleSurfaceBusyRetry()
		select {
		case <-fired:
		case <-time.After(500 * time.Millisecond):
			t.Fatalf("surface_busy retry attempt %d did not fire", attempt)
		}
	}

	slowStart := time.Now()
	window.scheduleSurfaceBusyRetry()
	select {
	case <-fired:
		if elapsed := time.Since(slowStart); elapsed < darwinSurfaceBusySlowRetryDelay {
			t.Fatalf("retry under sustained backpressure fired after %v", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending damage lost its retry after the fast attempts")
	}
	window.scheduleSurfaceBusyRetry()
	if got := window.consumePendingDamage(); got != damage {
		t.Fatalf("retained damage = %+v, want %+v", got, damage)
	}
	window.scheduleSurfaceBusyRetry()
	window.mu.Lock()
	timer, count := window.surfaceBusyRetryTimer, window.surfaceBusyRetryCount
	window.mu.Unlock()
	if timer != nil || count != darwinSurfaceBusyFastRetryCount {
		t.Fatalf("after consuming damage: timer=%v count=%d", timer, count)
	}

	window.mu.Lock()
	window.cancelSurfaceBusyRetryLocked(true)
	window.mu.Unlock()
	if window.surfaceBusyRetryCount != 0 {
		t.Fatalf("retry count after reset = %d, want 0", window.surfaceBusyRetryCount)
	}

	window.restoreFrameDamage(damage)
	window.scheduleSurfaceBusyRetry()
	window.mu.Lock()
	window.stopRenderWorkerLocked()
	stoppedTimer := window.surfaceBusyRetryTimer
	stoppedCount := window.surfaceBusyRetryCount
	window.mu.Unlock()
	if stoppedTimer != nil || stoppedCount != 0 {
		t.Fatalf("stopRenderWorkerLocked did not clear retry state: timer=%v count=%d", stoppedTimer, stoppedCount)
	}
	select {
	case <-fired:
		t.Fatal("cancelled surface_busy retry should not fire after stopRenderWorkerLocked")
	case <-time.After(60 * time.Millisecond):
	}
}

func TestDarwinPresentationRecoveryTriggersSingleInvalidateAfterSurfaceBusy(t *testing.T) {
	fired := make(chan struct{}, 4)
	window := &platformWindow{
		surfaceBusyRetryFn: func() {
			fired <- struct{}{}
		},
	}

	window.restoreFrameDamage(Rect{})
	for attempt := 0; attempt < darwinSurfaceBusyFastRetryCount; attempt++ {
		window.scheduleSurfaceBusyRetry()
		select {
		case <-fired:
		case <-time.After(500 * time.Millisecond):
			t.Fatalf("surface_busy retry attempt %d did not fire", attempt+1)
		}
	}

	window.mu.Lock()
	countBeforeRecovery := window.surfaceBusyRetryCount
	window.mu.Unlock()
	if countBeforeRecovery != darwinSurfaceBusyFastRetryCount {
		t.Fatalf("retry count before recovery = %d, want %d", countBeforeRecovery, darwinSurfaceBusyFastRetryCount)
	}

	window.scheduleSurfaceBusyRetry()
	window.onPresentationRecovered()
	select {
	case <-fired:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("presentation recovery did not trigger invalidation after surface_busy")
	}

	window.mu.Lock()
	countAfterRecovery, timerAfterRecovery := window.surfaceBusyRetryCount, window.surfaceBusyRetryTimer
	window.mu.Unlock()
	if countAfterRecovery != 0 || timerAfterRecovery != nil {
		t.Fatalf("pending retry after recovery: count=%d timer=%v", countAfterRecovery, timerAfterRecovery)
	}

	window.onPresentationRecovered()
	select {
	case <-fired:
		t.Fatal("repeated presentation recovery triggered duplicate invalidation")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestDarwinRenderBackingLayerDropsTransitions(t *testing.T) {
	if result := testDarwinRenderLayerDropsTransitions(); result != 0 {
		t.Fatalf("render backing layer failed transition guard, status=%d", result)
	}
}

func TestDarwinAccessoryDeactivationGuardExpiresAndYieldsToUserSwitch(t *testing.T) {
	if result := testDarwinAccessoryDeactivationGuard(); result != 0 {
		t.Fatalf("accessory deactivation guard failed check %d", result)
	}
}

func TestDarwinScreenshotFocusReclaimGuard(t *testing.T) {
	if result := testDarwinScreenshotFocusReclaimGuard(); result != 0 {
		t.Fatalf("screenshot focus reclaim guard failed check %d", result)
	}
}

// A worker waiting on the renderer must leave the old edit available to
// the synchronous resize, or it can submit the short frame after the tall one.
func TestDarwinResizeSupersedesEditWaitingForRenderer(t *testing.T) {
	metrics := newFrameMetricsRecorder()
	w := &platformWindow{options: WindowOptions{frameMetrics: metrics}}
	w.renderMu.Lock()
	w.startRenderWorker()
	defer func() {
		w.mu.Lock()
		w.stopRenderWorkerLocked()
		w.mu.Unlock()
		w.renderMu.Unlock()
		<-w.renderDone
	}()

	w.drawFrame(FrameInfo{Size: Size{Width: 800, Height: 75}, Scale: 2})
	deadline := time.Now().Add(time.Second)
	for len(w.renderWake) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("render worker did not receive the edit")
		}
		time.Sleep(time.Millisecond)
	}

	// Coalescing runs before native encoding, so no AppKit window is needed.
	w.drawFrameSync(FrameInfo{Size: Size{Width: 800, Height: 561}, Scale: 2}, true)
	if got := metrics.current(); len(got.Recent) != 2 || !got.Recent[0].Coalesced {
		t.Fatalf("resize did not supersede the pending edit: coalesced=%d", got.CoalescedFrameCount)
	}
}

func TestDarwinDisplayListReuseAfterEncoding(t *testing.T) {
	w := &platformWindow{}
	first := w.acquireDisplayList()
	first.frameID = 7
	first.SetNativeDamage(Rect{Width: 15, Height: 30})
	first.appendRecordedCommand(displayCommand{kind: displayCommandDrawText, text: "old frame", image: &Image{}, points: []Point{{X: 1}}})
	slot := &first.commands[0]
	inFlight := w.acquireDisplayList()
	if inFlight == first || first.frameID != 7 || slot.text != "old frame" {
		t.Fatal("an in-flight frame was reused")
	}
	w.recycleDisplayList(first)
	if slot.text != "" || slot.image != nil || slot.points != nil {
		t.Fatal("spare list retained command references")
	}
	next := w.acquireDisplayList()
	if next != first || next.frameID != 0 || next.textDraws != 0 || len(next.commands) != 0 || next.NativeDamage() != (Rect{}) {
		t.Fatal("completed list was not reset for the next frame")
	}
	next.appendRecordedCommand(displayCommand{kind: displayCommandDrawText, text: "new frame"})
	if &next.commands[0] != slot {
		t.Fatal("command storage was reallocated")
	}
}

func TestDarwinDisplayListRetentionLimit(t *testing.T) {
	w := &platformWindow{}
	list := w.acquireDisplayList()
	list.commands = make([]displayCommand, maxRetainedDisplayListCommands+1)
	w.recycleDisplayList(list)
	list = w.acquireDisplayList()
	if cap(list.commands) != 0 {
		t.Fatal("oversized command storage survived recycling")
	}
	w.renderStop = make(chan struct{})
	w.stopRenderWorkerLocked()
	w.recycleDisplayList(list)
	if w.spareDisplayList != nil {
		t.Fatal("a late frame refilled the stopped renderer")
	}
}

func TestDarwinHiddenFramesDiscarded(t *testing.T) {
	w := &platformWindow{animationFrame: &darwinRenderFrame{displayList: &DisplayList{frameID: 8}}}
	late := w.acquireDisplayList()
	w.recycleDisplayList(w.acquireDisplayList())
	w.queueFrame(&darwinRenderFrame{displayList: &DisplayList{frameID: 9}})
	w.discardHiddenFrames()
	w.recycleDisplayList(late)
	if w.pendingFrame != nil || w.spareDisplayList != nil || w.acceptDisplayList || w.animationFrame != nil {
		t.Fatal("hidden renderer retained frame storage")
	}
	next := w.acquireDisplayList()
	w.recycleDisplayList(next)
	if w.spareDisplayList != next {
		t.Fatal("renderer did not resume recycling on redraw")
	}
}

func TestDarwinMarkClosedRemovesWindowAndClearsCallbacks(t *testing.T) {
	run := &darwinRunState{accepting: true}
	retained := new([1024]byte)
	weakRetained := weak.Make(retained)
	w := &platformWindow{
		run: run,
		options: WindowOptions{
			OnPointer: func(PointerEvent) {
				_ = retained[0]
			},
		},
	}
	run.windows = []*platformWindow{w}
	retained = nil

	w.markClosed()
	if len(run.windows) != 0 {
		t.Fatalf("closed window still registered in run.windows: %d", len(run.windows))
	}
	if w.options.OnPointer != nil {
		t.Fatal("closed window retained OnPointer callback")
	}
	runtime.GC()
	runtime.GC()
	if weakRetained.Value() != nil {
		t.Fatal("object captured by closed window callback was not collected")
	}
}
