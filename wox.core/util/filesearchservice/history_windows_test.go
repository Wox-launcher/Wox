//go:build windows

package filesearchservice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"wox/util/filesearchservice/protocol"
)

// Exercise a persistent service reader with short-lived real pipe connections.
// Neither the fixture nor the client needs access to a physical NTFS volume.
func checkOfflineHistory(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dir := t.TempDir()
	start := protocol.Boundary{Volume: filepath.VolumeName(dir) + "\\", RootID: 5, JournalID: 42, NextUSN: 100}
	current := start
	floor := start.NextUSN
	readers := make(chan int64, 2)
	events := make(chan uint64)
	applied := make(chan struct{})
	source := historySource{
		current: func(context.Context, string) (protocol.Boundary, int64, error) { return current, floor, nil },
		subscribe: func(ctx context.Context, b protocol.Boundary, emit FactSink) error {
			readers <- b.NextUSN
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case parent := <-events:
					id := uint64(b.NextUSN / 10)
					data, err := protocol.AppendEntry(nil, protocol.Entry{ID: id, ParentID: parent, Name: fmt.Sprintf("fixture-%d", id), USN: b.NextUSN})
					if err != nil {
						return err
					}
					if err := emit(protocol.Records, data); err != nil {
						return err
					}
					b.NextUSN += 10
					if err := emitCheckpoint(b, emit); err != nil {
						return err
					}
					select {
					case applied <- struct{}{}:
					case <-ctx.Done():
						return ctx.Err()
					}
				}
			}
		},
	}
	send := func(parent uint64) error {
		select {
		case events <- parent:
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case <-applied:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	history := &factHistory{ctx: ctx, dir: dir, directoryID: 77, source: source}
	t.Cleanup(history.close)
	connected := make(chan struct{}, 1)
	disconnected := make(chan struct{}, 1)
	name, _ := runFactTestServer(t, func(ctx context.Context, kind protocol.Kind, b protocol.Boundary, emit FactSink) error {
		if kind == protocol.Subscribe {
			connected <- struct{}{}
			defer func() { disconnected <- struct{}{} }()
		}
		return history.serve(ctx, kind, b, emit)
	})
	client, disconnect := context.WithCancel(ctx)
	defer disconnect()
	clientDone := make(chan error, 1)
	go func() { clientDone <- streamFactsPipe(client, name, protocol.Subscribe, start, nil) }()
	select {
	case <-connected:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case got := <-readers:
		if got != 100 {
			t.Fatal(got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	disconnect()
	if err := <-clientDone; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	select {
	case <-disconnected:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	// Only the service is still alive. One of the events is its own log file.
	for _, parent := range []uint64{5, 77, 5} {
		if err := send(parent); err != nil {
			t.Fatal(err)
		}
	}
	// Restart the service after NTFS has dropped the client's original cursor.
	// Enrollment must bring back the collector before any client reconnects.
	history.close()
	current.NextUSN = 130
	floor = 125
	history.mu.Lock()
	history.drives[start.Volume[0]-'A'] = nil
	history.mu.Unlock()
	history.resume([]string{start.Volume})
	select {
	case got := <-readers:
		if got != 130 {
			t.Fatalf("resumed at %d", got)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	for _, offset := range []int64{100, 100, 110, 115} {
		from := start
		from.NextUSN = offset
		var ids []uint64
		var got protocol.Boundary
		err := streamFactsPipe(ctx, name, protocol.Replay, from, func(kind protocol.Kind, payload []byte) error {
			if kind == protocol.Records {
				return protocol.VisitEntries(payload, func(e protocol.Entry) error { ids = append(ids, e.ID); return nil })
			}
			var err error
			got, err = protocol.DecodeBoundary(payload)
			return err
		})
		want := "[10 12]"
		if offset > 100 {
			want = "[12]"
		}
		if err != nil || got.NextUSN != 130 || fmt.Sprint(ids) != want {
			t.Fatalf("replay from %d: ids=%v checkpoint=%+v err=%v", offset, ids, got, err)
		}
	}
	// A single subscription drains an archived interval and receives a live one.
	stale := start
	stale.JournalID++
	if err := streamFactsPipe(ctx, name, protocol.Replay, stale, nil); !errors.Is(err, ErrFactsReset) {
		t.Fatalf("wrong generation returned %v", err)
	}
	live, stop := context.WithCancel(ctx)
	defer stop()
	var checkpoints []int64
	err := streamFactsPipe(live, name, protocol.Subscribe, start, func(kind protocol.Kind, payload []byte) error {
		if kind != protocol.Checkpoint {
			return nil
		}
		next, err := protocol.DecodeBoundary(payload)
		if err != nil {
			return err
		}
		checkpoints = append(checkpoints, next.NextUSN)
		if len(checkpoints) == 1 {
			return send(5)
		} else {
			stop()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || fmt.Sprint(checkpoints) != "[130 140]" {
		t.Fatalf("handoff %v: %v", checkpoints, err)
	}
	select {
	case <-disconnected:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

// A torn final checkpoint must be replayed from NTFS. Never join two
// disjoint segments, even if their journal IDs still match.
func checkHistoryRecovery(t *testing.T) {
	prefix := filepath.Join(t.TempDir(), "X-")
	from := protocol.Boundary{Volume: "X:\\", RootID: 5, JournalID: 9, NextUSN: 100}
	s := &historyStore{prefix: prefix, tail: from}
	if err := s.append(110, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.append(120, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(s.segmentPath(100), historyHeaderSize+12); err != nil {
		t.Fatal(err)
	}
	current := from
	current.NextUSN = 160
	r := &historyStore{prefix: prefix}
	defer r.close()
	if err := r.restore(current); err != nil || r.tail.NextUSN != 110 {
		t.Fatalf("restore %+v: %v", r.tail, err)
	}
	if err := r.append(130, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.close(); err != nil {
		t.Fatal(err)
	}
	damaged, err := os.ReadFile(r.segmentPath(100))
	if err != nil {
		t.Fatal(err)
	}
	damaged[historyHeaderSize+4] ^= 1
	if err := os.WriteFile(r.segmentPath(100), damaged, 0600); err != nil {
		t.Fatal(err)
	}
	s = &historyStore{prefix: prefix, tail: from}
	s.tail.NextUSN = 130
	if err := s.append(150, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.close(); err != nil {
		t.Fatal(err)
	}
	recovered := &historyStore{prefix: prefix}
	defer recovered.close()
	if err := recovered.restore(current); err != nil {
		t.Fatal(err)
	}
	if _, _, err := recovered.read(from); !errors.Is(err, ErrFactsReset) {
		t.Fatal("replayed across a gap", err)
	}
	from.NextUSN = 130
	if _, end, err := recovered.read(from); err != nil || end != 150 {
		t.Fatalf("suffix=%v: %v", end, err)
	}
	if err := recovered.close(); err != nil {
		t.Fatal(err)
	}
	current.JournalID++
	replaced := &historyStore{prefix: prefix}
	defer replaced.close()
	if err := replaced.restore(current); err != nil || len(replaced.segments) != 0 {
		t.Fatal("reused old journal", err)
	}
}

// Force small segments to check bounded retention and generation-scoped ACKs.
func checkHistoryRetention(t *testing.T) {
	dir := t.TempDir()
	start := protocol.Boundary{Volume: "X:\\", RootID: 5, JournalID: 9, NextUSN: 100}
	s := &historyStore{prefix: filepath.Join(dir, "X-"), tail: start}
	defer s.close()
	for i := 0; i < historySegmentLimit+2; i++ {
		if err := s.append(s.tail.NextUSN+10, nil); err != nil {
			t.Fatal(err)
		}
		if err := s.close(); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.segments) != historySegmentLimit || s.segments[0].start != 120 {
		t.Fatalf("wrong retention floor: %v", s.segments)
	}
	v := &volumeHistory{store: s, done: make(chan struct{}), cancel: func() {}}
	close(v.done)
	h := &factHistory{dir: dir}
	h.drives['X'-'A'] = v
	name, _ := runFactTestServer(t, h.serve)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ack := start
	ack.NextUSN = 140
	ack.JournalID++
	if err := streamFactsPipe(ctx, name, protocol.Acknowledge, ack, nil); err != nil || s.segments[0].start != 120 {
		t.Fatal("stale ack", err)
	}
	ack.JournalID--
	if err := streamFactsPipe(ctx, name, protocol.Acknowledge, ack, nil); err != nil || s.segments[0].start != 140 {
		t.Fatal("ack not applied", err)
	}
	if err := streamFactsPipe(ctx, name, protocol.Forget, start, nil); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("retained excluded history", err)
	}
}
