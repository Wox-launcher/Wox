package window

import (
	"cmp"
	"runtime"
	"slices"
)

// RepaintTrace covers an explicit interval, independent of the recent frame
// ring. Only frames begun during the interval contribute to its counters.
type RepaintTrace struct {
	Frames, Layouts, Submissions, FullRedraws, UnrequestedFrames int
	RequestedArea, RasterArea, MaxRasterArea                     float64
	HostFrames, Requests, OtherRequests                          int
	Sources                                                      []RepaintSource
	after                                                        uint64
	pending, pendingSource                                       int
}

// A short stack identifies the requester behind shared invalidation helpers.
// Resolve symbols only after detaching the trace from the render thread.
type RepaintSource struct {
	Callers            [8]uintptr `json:"-"`
	Count, Submissions int
	RasterArea         float64
}

// BeginRepaintTrace returns a single-use stop function, or nil if occupied.
// The metrics lock already serializes UI work with render submissions.
func (w *Window) BeginRepaintTrace() func() RepaintTrace {
	if w == nil || w.metrics == nil {
		return nil
	}
	r := w.metrics
	r.mu.Lock()
	defer r.mu.Unlock()
	trace := &RepaintTrace{after: r.nextFrameID, Sources: make([]RepaintSource, 0, 32)}
	if !r.trace.CompareAndSwap(nil, trace) {
		return nil
	}
	return func() RepaintTrace {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.trace.CompareAndSwap(trace, nil)
		return *trace
	}
}

// Capture requests at the public window boundary, before platform coalescing.
func (r *frameMetricsRecorder) traceRequest() {
	if r == nil {
		return
	}
	t := r.trace.Load()
	if t == nil {
		return
	}
	var source RepaintSource
	runtime.Callers(3, source.Callers[:])
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.trace.Load() != t {
		return
	}
	t.Requests++
	t.pending++
	t.pendingSource = 0
	for i := range t.Sources {
		if t.Sources[i].Callers == source.Callers {
			t.pendingSource = i + 1
			t.Sources[i].Count++
			return
		}
	}
	if len(t.Sources) == cap(t.Sources) {
		t.OtherRequests++
		return
	}
	source.Count = 1
	t.Sources = append(t.Sources, source)
	t.pendingSource = len(t.Sources)
}

// Raster clips are renderer-resolved logical coordinates. An empty list means
// a full repaint, while a compositor-only submission touches no raster pixels.
func (r *frameMetricsRecorder) traceRaster(id uint64, regions []Rect, unchanged bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, sample := r.trace.Load(), r.samples[id]
	if t == nil || id <= t.after || sample == nil {
		return
	}
	t.Submissions++
	area := 0.0
	if !unchanged {
		area = repaintFraction(sample.LogicalSize, regions)
	}
	if sample.traceSource != 0 {
		source := &t.Sources[sample.traceSource-1]
		source.Submissions++
		source.RasterArea += area
	}
	t.RasterArea += area
	t.MaxRasterArea = max(t.MaxRasterArea, area)
	if area >= 1 {
		t.FullRedraws++
	}
}

// Pixel alignment can make disjoint clips overlap. Sweep horizontal strips
// in logical space so the shared pixels count once and gaps remain unpainted.
// The input is scratch storage owned by the caller.
func repaintFraction(size Size, regions []Rect) float64 {
	if size.Width <= 0 || size.Height <= 0 {
		return 0
	}
	if len(regions) == 0 {
		return 1
	}
	bounds := Rect{Width: size.Width, Height: size.Height}
	for i, region := range regions {
		regions[i] = intersectRects(bounds, region)
	}
	if len(regions) > 1 {
		slices.SortFunc(regions, func(a, b Rect) int { return cmp.Compare(a.X, b.X) })
	}
	var area float64
	for y := float32(0); y < size.Height; {
		next, end, width := size.Height, float32(0), float32(0)
		for _, r := range regions {
			if r.Y > y {
				next = min(next, r.Y)
			} else if bottom := r.Y + r.Height; bottom > y {
				next = min(next, bottom)
				width += max(0, r.X+r.Width-max(r.X, end))
				end = max(end, r.X+r.Width)
			}
		}
		area += float64(next-y) * float64(width)
		y = next
	}
	return min(1, area/(float64(size.Width)*float64(size.Height)))
}
