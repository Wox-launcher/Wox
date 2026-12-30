package idle

import (
	"errors"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	woxui "wox/ui/runtime"
)

// Any input resets the settle time. Busy callers cannot detach the first run.
func TestMonitorWaitsForQuiet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var monitor Monitor
		reached := errors.New("target read")
		target := func() (Target, error) { return Target{}, reached }
		done := make(chan error, 1)
		go func() {
			_, err := monitor.Measure(t.Context(), target)
			done <- err
		}()
		synctest.Wait()
		if _, err := monitor.Measure(t.Context(), target); err == nil || err == reached {
			t.Fatal("second caller acquired the monitor")
		}
		time.Sleep(time.Second)
		monitor.Activity()
		synctest.Wait()
		time.Sleep(1500 * time.Millisecond)
		synctest.Wait()
		if len(done) != 0 {
			t.Fatal("read target during settle time")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if len(done) != 1 || <-done != reached || monitor.active.Load() != nil {
			t.Fatal("monitor did not finish after the new settle period")
		}
	})
}

// An input event between polls invalidates even an otherwise quiet sample.
func TestObserveInterrupted(t *testing.T) {
	run := &recording{activity: make(chan struct{}, 1)}
	var monitor Monitor
	monitor.active.Store(run)
	monitor.Activity()
	monitor.Activity()
	if _, _, err := run.observe(t.Context(), counters{at: time.Now()}); err != errInterrupted {
		t.Fatalf("observe returned %v", err)
	}
}

func blinkCaretForTest() (pcs [8]uintptr) {
	runtime.Callers(1, pcs[:])
	return pcs
}

// Multiple stacks can lead to a single call site. Weight by submitted
// single-request frames and keep merged damage only in the window totals.
func TestSummarizeRepaints(t *testing.T) {
	s := summarize(woxui.RepaintTrace{
		Requests: 8, Frames: 6, HostFrames: 4, Submissions: 5, RequestedArea: 2, RasterArea: 1.5,
		OtherRequests: 2, Sources: []woxui.RepaintSource{
			{Callers: blinkCaretForTest(), Count: 3, Submissions: 3, RasterArea: .75},
			{Callers: blinkCaretForTest(), Count: 3, Submissions: 1, RasterArea: .05},
		},
	})
	if s.MeanHostPercent != 50 || s.MeanRasterPercent != 30 || len(s.Sources) != 2 {
		t.Fatalf("wrong summary %+v", s)
	}
	first := s.Sources[0]
	if first.Kind != Caret || !strings.HasPrefix(first.Site, "monitor_test.go:") || first.Count != 6 || first.SingleRequestFrames != 4 || first.MeanRasterPercent != 20 {
		t.Fatalf("wrong grouped site %+v", first)
	}
	if s.Sources[1] != (Source{Kind: Other, Count: 2}) {
		t.Fatal("overflow was lost")
	}
}
