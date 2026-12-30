package window

import (
	"math"
	"testing"
)

// Interval totals must survive eviction from the recent metrics ring.
func TestRepaintTraceInterval(t *testing.T) {
	r := newFrameMetricsRecorder()
	w := &Window{metrics: r}
	size := Size{Width: 100, Height: 100}
	old := r.beginFrame(size)
	stop := w.BeginRepaintTrace()
	if stop == nil || w.BeginRepaintTrace() != nil {
		t.Fatal("expected exactly one active trace")
	}
	r.recordCounts(old, 1, 2, 3, Rect{})
	r.recordWork(old, FrameWorkMetrics{LayoutVisits: 2})
	r.traceRaster(old, nil, false)
	const frames = 300
	for range frames {
		r.traceRequest()
		id := r.beginFrame(size)
		r.recordCounts(id, 1, 2, 3, Rect{Width: 50, Height: 100})
		r.recordWork(id, FrameWorkMetrics{LayoutVisits: 2})
		r.traceRaster(id, []Rect{{Width: 10, Height: 50}}, false)
	}
	r.traceRequest()
	r.traceRequest()
	r.traceRaster(r.beginFrame(size), nil, false)
	r.traceRaster(r.beginFrame(size), nil, true)
	got := stop()
	if got.Requests != frames+2 || got.Frames != frames+2 || got.UnrequestedFrames != 1 || got.HostFrames != frames || got.Layouts != frames {
		t.Fatalf("unexpected frame counts %+v", got)
	}
	if got.Submissions != frames+2 || got.FullRedraws != 1 || got.MaxRasterArea != 1 || got.RequestedArea != 150 || math.Abs(got.RasterArea-16) > 1e-6 {
		t.Fatalf("unexpected window area %+v", got)
	}
	var attributed int
	var area float64
	for _, source := range got.Sources {
		attributed += source.Submissions
		area += source.RasterArea
	}
	if attributed != frames || math.Abs(area-15) > 1e-6 {
		t.Fatalf("expected only single-request submissions, got %d and area %f", attributed, area)
	}
	r.traceRequest()
	next := w.BeginRepaintTrace()
	if fresh := next(); fresh.Requests != 0 || fresh.Frames != 0 || r.trace.Load() != nil {
		t.Fatalf("leaked counters between traces %+v", fresh)
	}
}

// Count overlap once and preserve the gap between two moving objects.
func TestRepaintFractionClips(t *testing.T) {
	size := Size{Width: 100, Height: 50}
	clips := []Rect{
		{X: 90, Y: 40, Width: 20, Height: 20},
		{X: -10, Y: -10, Width: 30, Height: 30},
		{X: 10, Y: 10, Width: 20, Height: 20},
		{X: 110, Width: 10, Height: 50},
	}
	if got := repaintFraction(size, clips); got != 0.16 {
		t.Fatalf("area fraction = %v, want 800 / 5000", got)
	}
}
