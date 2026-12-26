package timeline

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

// Verify that spans, page counters and GC history survive concurrent calls and
// that the final buffered records are visible immediately after Stop.
func TestRecordTimeline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace")
	if err := Start(path, time.Hour); err != nil {
		t.Fatal(err)
	}
	const pluginID = "private-test-id"
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			span := Begin(pluginID, Instance, 65536)
			span.Resize(131072)
			span.End()
		})
	}
	wg.Wait()
	CodeMapping(1, 1)
	Checkpoint()
	CodeMapping(1, -1)
	runtime.GC()
	runtime.GC()
	if err := Stop(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(pluginID)) {
		t.Fatal("raw plugin ID in trace")
	}
	var starts, resizes, ends, cycles int
	var last point
	scanner := json.NewDecoder(bytes.NewReader(data))
	for scanner.More() {
		var row struct {
			point
			Cycle int64 `json:"cycle"`
		}
		if err := scanner.Decode(&row); err != nil {
			t.Fatal(err)
		}
		if row.Cycle != 0 {
			cycles++
			continue
		}
		if row.US < last.US || row.Heap == 0 || row.Footprint == 0 || row.Retained < row.Heap {
			t.Fatalf("invalid point: %+v", row)
		}
		switch row.Kind {
		case "checkpoint":
			if row.Code != int64(os.Getpagesize()) {
				t.Fatalf("unexpected mapped bytes: %d", row.Code)
			}
		case "begin":
			starts++
		case "resize":
			resizes++
		case "end":
			ends++
		}
		last = row.point
	}
	if starts != 4 || ends != starts || resizes != starts || cycles < 2 || last.Kind != "stop" || last.Code != 0 {
		t.Fatalf("incomplete trace: %d starts, %d resizes, %d ends, %d GCs, last %+v", starts, resizes, ends, cycles, last)
	}
}

// A pre-existing output must never be replaced by a restarted launcher.
func TestRejectExistingTrace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Start(path, time.Second); err == nil {
		_ = Stop()
		t.Fatal("overwrote a trace")
	}
}
