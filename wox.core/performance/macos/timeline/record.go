// Package timeline runs only in the two disposable benchmark builds.
package timeline

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"time"

	"wox/util/processmemory"
)

type eventKind string

const (
	recordStart eventKind = "start"
	recordStop  eventKind = "stop"
	tick        eventKind = "tick"
	checkpoint  eventKind = "checkpoint"
	begin       eventKind = "begin"
	resize      eventKind = "resize"
	end         eventKind = "end"
)

type Operation string

const (
	Init        Operation = "init"
	Query       Operation = "query"
	Scheduled   Operation = "scheduled"
	Refresh     Operation = "refresh"
	Widgets     Operation = "widgets"
	HTTP        Operation = "http"
	ReadBody    Operation = "read_body"
	EncodeBatch Operation = "encode_batch"
	CopyBatch   Operation = "copy_batch"
	Load        Operation = "load"
	Compile     Operation = "compile"
	Instance    Operation = "instance"
	Reclaim     Operation = "reclaim"
)

// A span ID distinguishes concurrent calls and successive guest generations.
// Only fixed operation names and pseudonymous plugin IDs reach the trace.
type Span struct {
	ID     uint64    `json:"id,omitempty"`
	Op     Operation `json:"op,omitempty"`
	Plugin string    `json:"plugin,omitempty"`
}

type point struct {
	Span
	Kind      eventKind `json:"kind"`
	US        int64     `json:"us"`
	Bytes     uint64    `json:"bytes,omitempty"`
	Footprint uint64    `json:"footprint"`
	Heap      uint64    `json:"heap"`
	Live      uint64    `json:"live"`
	Free      uint64    `json:"free"`
	Released  uint64    `json:"released"`
	Retained  uint64    `json:"retained"`
	Alloc     uint64    `json:"alloc"`
	GC        uint64    `json:"gc"`
	Forced    uint64    `json:"forced"`
	Code      int64     `json:"code"`
}

type collection struct {
	Cycle   int64 `json:"cycle"`
	US      int64 `json:"us"`
	PauseNS int64 `json:"pause_ns"`
}

// Stream points to a bounded buffer. Retaining them on the measured heap
// would manufacture a rising baseline during long hidden runs.
type recorder struct {
	start   time.Time
	file    *os.File
	buf     *bufio.Writer
	enc     *json.Encoder
	err     error
	stop    chan struct{}
	samples []metrics.Sample
	gc      debug.GCStats
	row     point
}

var (
	mu        sync.Mutex
	active    *recorder
	next      atomic.Uint64
	codeBytes atomic.Int64
)

// CodeMapping counts complete OS pages for successful wazero map/unmap calls.
// A mapping can outlive the guest until the executable finalizer runs.
func CodeMapping(size int, direction int64) {
	page := os.Getpagesize()
	codeBytes.Add(direction * int64((size+page-1)/page*page))
}

// Start is called by the launcher after the supervisor has branched off.
func Start(path string, interval time.Duration) error {
	mu.Lock()
	defer mu.Unlock()
	if active != nil || interval <= 0 {
		return errors.New("invalid timeline start")
	}
	file, err := os.OpenFile(path, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	buf := bufio.NewWriterSize(file, 64<<10)
	r := &recorder{
		file: file,
		buf:  buf,
		enc:  json.NewEncoder(buf),
		stop: make(chan struct{}),
		samples: []metrics.Sample{
			{Name: "/memory/classes/heap/objects:bytes"},
			{Name: "/gc/heap/live:bytes"},
			{Name: "/memory/classes/heap/free:bytes"},
			{Name: "/memory/classes/heap/released:bytes"},
			{Name: "/memory/classes/total:bytes"},
			{Name: "/gc/heap/allocs:bytes"},
			{Name: "/gc/cycles/total:gc-cycles"},
			{Name: "/gc/cycles/forced:gc-cycles"},
		},
	}
	debug.ReadGCStats(&r.gc)
	r.start = time.Now()
	active = r
	r.record(point{Kind: recordStart})
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-r.stop:
				return
			case <-ticker.C:
				mu.Lock()
				if active == r {
					r.record(point{Kind: tick})
				}
				mu.Unlock()
			}
		}
	}()
	return nil
}

// Stop flushes before the driver reads the private file, including on sampling errors.
func Stop() error {
	mu.Lock()
	defer mu.Unlock()
	r := active
	if r == nil {
		return errors.New("timeline inactive")
	}
	active = nil
	close(r.stop)
	r.record(point{Kind: recordStop})
	return errors.Join(r.err, r.buf.Flush(), r.file.Close())
}

// record serializes event boundaries and ticks on one monotonic clock.
// ReadGCStats supplies completion times even for multiple cycles between ticks.
func (r *recorder) record(p point) int64 {
	if r.err != nil {
		return 0
	}
	now := time.Now()
	p.US = now.Sub(r.start).Microseconds()
	p.Footprint, r.err = processmemory.GetProcessMemoryBytes(os.Getpid())
	if r.err != nil {
		return 0
	}
	p.Code = codeBytes.Load()
	m := r.samples
	metrics.Read(m)
	p.Heap, p.Live, p.Free = m[0].Value.Uint64(), m[1].Value.Uint64(), m[2].Value.Uint64()
	p.Released = m[3].Value.Uint64()
	p.Retained = m[4].Value.Uint64() - p.Released
	p.Alloc, p.GC, p.Forced = m[5].Value.Uint64(), m[6].Value.Uint64(), m[7].Value.Uint64()
	if int64(p.GC) > r.gc.NumGC {
		prev := r.gc.NumGC
		debug.ReadGCStats(&r.gc)
		n := int(r.gc.NumGC - prev)
		if n > len(r.gc.Pause) {
			r.err = errors.New("timeline lost GC history")
			return 0
		}
		for i := n - 1; i >= 0; i-- {
			end := p.US + r.gc.PauseEnd[i].Sub(now).Microseconds()
			if r.err = r.enc.Encode(collection{r.gc.NumGC - int64(i), end, r.gc.Pause[i].Nanoseconds()}); r.err != nil {
				return 0
			}
		}
	}
	r.row = p
	r.err = r.enc.Encode(&r.row)
	return p.US
}

// mark also anchors the external sampler's workload windows in the trace.
func mark(p point) int64 {
	mu.Lock()
	defer mu.Unlock()
	if active == nil {
		return 0
	}
	return active.record(p)
}

func Checkpoint() int64 { return mark(point{Kind: checkpoint}) }

// Begin records the initial logical size or declared length when available.
func Begin(plugin string, op Operation, size uint64) Span {
	s := Span{ID: next.Add(1), Op: op}
	if plugin != "" {
		hash := sha256.Sum256([]byte(plugin))
		s.Plugin = hex.EncodeToString(hash[:6])
	}
	mark(point{Kind: begin, Span: s, Bytes: size})
	return s
}

func (s Span) Resize(size uint64) {
	if s.ID != 0 {
		mark(point{Kind: resize, Span: s, Bytes: size})
	}
}

func (s Span) End() {
	s.EndWithBytes(0)
}

// EndWithBytes records the amount handed to the consumer after a streamed read.
func (s Span) EndWithBytes(size uint64) {
	if s.ID != 0 {
		mark(point{Kind: end, Span: s, Bytes: size})
	}
}
