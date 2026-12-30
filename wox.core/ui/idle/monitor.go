// Package idle measures a quiet launcher without scheduling diagnostic frames.
package idle

import (
	"context"
	"errors"
	"os"
	"runtime/metrics"
	"sync/atomic"
	"time"

	woxui "wox/ui/runtime"
	"wox/util/processmemory"
)

const (
	settle   = 2 * time.Second
	duration = 5 * time.Second
	interval = 250 * time.Millisecond
)

// Target is read on the UI thread at the edges of a measurement only.
type Target struct {
	Main, Accessory *woxui.Window
	Visible         bool
}

// Report contains no query text, result data, file paths or input events.
type Report struct {
	Started        time.Time `json:"started"`
	Seconds        float64   `json:"seconds"`
	Visible        bool      `json:"visible"`
	CPUPercent     float64   `json:"cpuPercent"`
	StartBytes     uint64    `json:"startBytes"`
	EndBytes       uint64    `json:"endBytes"`
	PeakBytes      uint64    `json:"peakBytes"`
	AllocatedBytes uint64    `json:"allocatedBytes"`
	Collections    uint64    `json:"collections"`
	Main           Surface   `json:"main"`
	Accessory      *Surface  `json:"accessory,omitempty"`
}

type Monitor struct {
	active atomic.Pointer[recording]
}

type recording struct{ activity chan struct{} }

var errInterrupted = errors.New("sample interrupted by launcher input")

// Activity invalidates the entire sample, even if input starts and ends
// between two memory polls. Repaint requests themselves never reset it.
func (m *Monitor) Activity() {
	if run := m.active.Load(); run != nil {
		select {
		case run.activity <- struct{}{}:
		default:
		}
	}
}

// Measure waits for uninterrupted quiet with a bounded lifetime. Changing
// windows or interacting while sampling discards that attempt.
func (m *Monitor) Measure(ctx context.Context, target func() (Target, error)) (Report, error) {
	run := &recording{activity: make(chan struct{}, 1)}
	if !m.active.CompareAndSwap(nil, run) {
		return Report{}, errors.New("idle monitor is busy")
	}
	defer m.active.Store(nil)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return Report{}, ctx.Err()
		case <-run.activity:
			continue
		case <-time.After(settle):
		}
		start, err := target()
		if err != nil {
			return Report{}, err
		}
		report, err := run.sample(ctx, start)
		if err == errInterrupted {
			continue
		}
		if err != nil {
			return Report{}, err
		}
		end, err := target()
		if err != nil {
			return Report{}, err
		}
		if start == end {
			return report, nil
		}
	}
}

type counters struct {
	at                time.Time
	cpu               time.Duration
	memory, alloc, gc uint64
}

// Read cumulative counters without forcing a collection or walking the heap.
func readCounters() (counters, error) {
	memory, err := processmemory.GetProcessMemoryBytes(os.Getpid())
	if err != nil {
		return counters{}, err
	}
	samples := []metrics.Sample{{Name: "/gc/heap/allocs:bytes"}, {Name: "/gc/cycles/total:gc-cycles"}}
	metrics.Read(samples)
	cpu, err := processmemory.ProcessCPUTime(os.Getpid())
	if err != nil {
		return counters{}, err
	}
	return counters{time.Now(), cpu, memory, samples[0].Value.Uint64(), samples[1].Value.Uint64()}, nil
}

// Sampling runs on a worker. Stop both traces before resolving call sites
// so symbol lookup and formatting do not count towards idle process CPU.
func (run *recording) sample(ctx context.Context, target Target) (Report, error) {
	stop := target.Main.BeginRepaintTrace()
	if stop == nil {
		return Report{}, errors.New("launcher trace unavailable")
	}
	var accessory func() woxui.RepaintTrace
	if target.Accessory != nil {
		accessory = target.Accessory.BeginRepaintTrace()
		if accessory == nil {
			stop()
			return Report{}, errors.New("accessory trace unavailable")
		}
	}
	start, err := readCounters()
	var end counters
	peak := start.memory
	if err == nil {
		end, peak, err = run.observe(ctx, start)
	}
	mainTrace := stop()
	var accessoryTrace woxui.RepaintTrace
	if accessory != nil {
		accessoryTrace = accessory()
	}
	if err != nil {
		return Report{}, err
	}
	elapsed := end.at.Sub(start.at)
	report := Report{Started: start.at, Seconds: elapsed.Seconds(), Visible: target.Visible,
		CPUPercent: 100 * float64(end.cpu-start.cpu) / float64(elapsed),
		StartBytes: start.memory, EndBytes: end.memory, PeakBytes: max(peak, end.memory),
		AllocatedBytes: end.alloc - start.alloc, Collections: end.gc - start.gc, Main: summarize(mainTrace)}
	if accessory != nil {
		s := summarize(accessoryTrace)
		report.Accessory = &s
	}
	return report, nil
}

// Only process memory is polled. CPU, Go allocation and collection counts
// use endpoint deltas divided by the actual elapsed time.
func (run *recording) observe(ctx context.Context, start counters) (counters, uint64, error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	peak := start.memory
	for {
		select {
		case <-ctx.Done():
			return counters{}, 0, ctx.Err()
		case <-run.activity:
			return counters{}, 0, errInterrupted
		case <-ticker.C:
			if time.Since(start.at) >= duration {
				end, err := readCounters()
				select {
				case <-run.activity:
					return counters{}, 0, errInterrupted
				default:
					return end, peak, err
				}
			}
			memory, err := processmemory.GetProcessMemoryBytes(os.Getpid())
			if err != nil {
				return counters{}, 0, err
			}
			peak = max(peak, memory)
		}
	}
}
