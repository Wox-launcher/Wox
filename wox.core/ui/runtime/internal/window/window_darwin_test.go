//go:build darwin

package window

import (
	"testing"
	"time"
)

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
