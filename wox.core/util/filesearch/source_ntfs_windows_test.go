//go:build windows

package filesearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"wox/util/filesearch/column"
	"wox/util/filesearchservice"
	"wox/util/filesearchservice/protocol"
)

// emitFactTestBoundary keeps the replay tests focused on observable generations.
func emitFactTestBoundary(emit filesearchservice.FactSink, kind protocol.Kind, cursor int64) error {
	data, err := protocol.EncodeBoundary(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: cursor})
	if err != nil {
		return err
	}
	return emit(kind, data)
}

func TestNTFSBuildCatchesUpWithoutOverwritingNewerMFTRecords(t *testing.T) {
	store, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := ntfsSource{root: `C:\`, store: store, stream: func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
		var entries []protocol.Entry
		if kind == protocol.Enumerate {
			if err := emitFactTestBoundary(emit, protocol.Begin, 100); err != nil {
				return err
			}
			entries = []protocol.Entry{
				{ID: 10, ParentID: 5, Name: "new.txt", USN: 120},
				{ID: 11, ParentID: 5, Name: "removed.txt", USN: 90},
			}
		} else {
			if boundary.NextUSN != 100 {
				t.Fatalf("replay starts at %d", boundary.NextUSN)
			}
			entries = []protocol.Entry{
				{ID: 10, ParentID: 5, Name: "old.txt", USN: 105, Flags: protocol.Deleted},
				{ID: 10, ParentID: 5, Name: "intermediate.txt", USN: 106},
				{ID: 11, ParentID: 5, Name: "removed.txt", USN: 110, Flags: protocol.Deleted},
				{ID: 12, ParentID: 5, Name: "created.txt", USN: 125},
			}
		}
		var batch []byte
		for _, entry := range entries {
			var err error
			batch, err = protocol.AppendEntry(batch, entry)
			if err != nil {
				return err
			}
		}
		if err := emit(protocol.Records, batch); err != nil {
			return err
		}
		if kind == protocol.Enumerate {
			return emitFactTestBoundary(emit, protocol.End, 130)
		}
		return emitFactTestBoundary(emit, protocol.Checkpoint, 135)
	}}
	if err := source.build(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := store.Read(func(view column.View) error {
		if record, ok := view.Lookup(10); !ok || record.Name != "new.txt" {
			t.Errorf("newest MFT record lost: %+v", record)
		}
		if _, ok := view.Lookup(11); ok {
			t.Error("deleted record survived catch-up")
		}
		if _, ok := view.Lookup(12); !ok {
			t.Error("created record missing")
		}
		var cursor protocol.Boundary
		if err := json.Unmarshal([]byte(view.Cursor), &cursor); err != nil {
			return err
		}
		if cursor.NextUSN != 135 {
			t.Errorf("cursor=%d", cursor.NextUSN)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	revision := store.Revision()
	source.stream = func(context.Context, protocol.Kind, protocol.Boundary, filesearchservice.FactSink) error {
		return filesearchservice.ErrFactsReset
	}
	if err := source.build(context.Background()); !errors.Is(err, filesearchservice.ErrFactsReset) {
		t.Fatal(err)
	}
	if store.Revision() != revision {
		t.Fatal("failed rebuild replaced the searchable generation")
	}
}

func TestNTFSInterruptedReplayKeepsOldCursor(t *testing.T) {
	dir := t.TempDir()
	store, err := column.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	builder := column.NewBuilder(`C:\`, 5)
	if err := builder.Add(column.Record{ID: 10, ParentID: 5, Name: "old.txt", Version: 90}); err != nil {
		t.Fatal(err)
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := json.Marshal(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: 100})
	if err := store.Publish(base, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}
	interrupted := errors.New("connection lost")
	changed := 0
	source := ntfsSource{root: `C:\`, store: store, changed: func() { changed++ }, stream: func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
		batch, _ := protocol.AppendEntry(nil, protocol.Entry{ID: 10, ParentID: 5, Name: "new.txt", USN: 110})
		if err := emit(protocol.Records, batch); err != nil {
			return err
		}
		return interrupted
	}}
	if err := source.replay(context.Background(), false); !errors.Is(err, interrupted) {
		t.Fatal(err)
	}
	if changed != 1 {
		t.Fatalf("published frame from interrupted read emitted %d changes, want 1", changed)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = column.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Read(func(view column.View) error {
		if view.Cursor != string(cursor) {
			t.Error("cursor advanced without a checkpoint")
		}
		if record, ok := view.Lookup(10); !ok || record.Name != "new.txt" {
			t.Error("durable batch was lost")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestNTFSNoopReplayDoesNotWriteJournal prevents an idle index from responding
// to its own journal writes with another write and an endless stream of USNs.
func TestNTFSNoopReplayDoesNotWriteJournal(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := column.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	builder := column.NewBuilder(`C:\`, 5)
	if err := builder.Add(column.Record{ID: 10, ParentID: 5, Name: "index.log", Version: 90}); err != nil {
		t.Fatal(err)
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := json.Marshal(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: 100})
	if err := store.Publish(base, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}
	changed := 0
	source := ntfsSource{root: `C:\`, store: store, historyEnabled: true, changed: func() { changed++ }}
	for iteration := 0; iteration < 3; iteration++ {
		before := store.Revision()
		source.stream = func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
			if want := int64(100 + iteration*10); boundary.NextUSN != want {
				t.Fatalf("cursor=%d, want %d", boundary.NextUSN, want)
			}
			batch, _ := protocol.AppendEntry(nil, protocol.Entry{ID: 10, ParentID: 5, Name: "index.log", USN: boundary.NextUSN + 1})
			if err := emit(protocol.Records, batch); err != nil {
				return err
			}
			return emitFactTestBoundary(emit, protocol.Checkpoint, boundary.NextUSN+10)
		}
		if err := source.replay(ctx, false); err != nil {
			t.Fatal(err)
		}
		if store.Revision() != before {
			t.Fatal("metadata-only replay wrote the index")
		}
		if changed != 0 {
			t.Fatal("unchanged records emitted a status update")
		}
	}
	var acknowledged int64
	source.stream = func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
		if kind == protocol.Acknowledge {
			return store.Read(func(view column.View) error {
				var persisted protocol.Boundary
				if err := json.Unmarshal([]byte(view.Cursor), &persisted); err != nil {
					return err
				}
				if persisted != boundary {
					t.Fatalf("acknowledged before commit: %+v vs %+v", boundary, persisted)
				}
				acknowledged = boundary.NextUSN
				return nil
			})
		}
		if boundary.NextUSN != 130 {
			t.Fatalf("volatile cursor=%d", boundary.NextUSN)
		}
		// Repeated IDs in one frame must be compared with their pending state;
		// returning to the original name is a real change after the rename.
		var batch []byte
		for _, entry := range []protocol.Entry{{ID: 10, ParentID: 5, Name: "renamed.log", USN: 131}, {ID: 10, ParentID: 5, Name: "index.log", USN: 132}, {ID: 11, ParentID: 5, Name: "created.txt", USN: 133}} {
			batch, _ = protocol.AppendEntry(batch, entry)
		}
		if err := emit(protocol.Records, batch); err != nil {
			return err
		}
		return emitFactTestBoundary(emit, protocol.Checkpoint, 140)
	}
	if err := source.replay(ctx, false); err != nil {
		t.Fatal(err)
	}
	if acknowledged != 140 {
		t.Fatalf("acknowledged cursor=%d, want 140", acknowledged)
	}
	if changed != 1 {
		t.Fatalf("record batch emitted %d changes, want 1", changed)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = column.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Read(func(view column.View) error {
		var boundary protocol.Boundary
		if err := json.Unmarshal([]byte(view.Cursor), &boundary); err != nil {
			return err
		}
		if boundary.NextUSN != 140 {
			t.Fatalf("persisted cursor=%d", boundary.NextUSN)
		}
		if record, ok := view.Lookup(10); !ok || record.Name != "index.log" {
			t.Fatalf("rename sequence lost: %+v", record)
		}
		if _, ok := view.Lookup(11); !ok {
			t.Fatal("real change was not persisted")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestNTFSMetadataOnlyFactsStillNotifyContent separates filename no-op filtering
// from content changes; rewriting bytes does not necessarily rename a file.
func TestNTFSMetadataOnlyFactsStillNotifyContent(t *testing.T) {
	store, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	builder := column.NewBuilder(`C:\`, 5)
	if err := builder.Add(column.Record{ID: 10, ParentID: 5, Name: "body.txt", Version: 90}); err != nil {
		t.Fatal(err)
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := json.Marshal(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: 100})
	if err := store.Publish(base, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}
	var received []ContentHookNotification
	source := ntfsSource{root: `C:\`, store: store, notify: func(_ context.Context, notifications []ContentHookNotification) {
		received = append(received, notifications...)
	}, stream: func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
		batch, _ := protocol.AppendEntry(nil, protocol.Entry{ID: 10, ParentID: 5, Name: "body.txt", USN: 101})
		if err := emit(protocol.Records, batch); err != nil {
			return err
		}
		return emitFactTestBoundary(emit, protocol.Checkpoint, 110)
	}}
	revision := store.Revision()
	if err := source.replay(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if store.Revision() != revision {
		t.Fatal("metadata event wrote filename journal")
	}
	if len(received) != 1 || received[0].Kind != ContentHookKindUpsert || received[0].Path != `C:\body.txt` {
		t.Fatalf("content notifications=%+v", received)
	}
}

// TestNTFSDirectoryRenameAndDeleteNotifyBothScopes verifies that content can
// remove old descendant paths and discover the same IDs at their new paths.
func TestNTFSDirectoryRenameAndDeleteNotifyBothScopes(t *testing.T) {
	store, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	builder := column.NewBuilder(`C:\`, 5)
	for _, record := range []column.Record{{ID: 10, ParentID: 5, Name: "old", Flags: column.Directory, Version: 90}, {ID: 11, ParentID: 10, Name: "body.txt", Version: 90}} {
		if err := builder.Add(record); err != nil {
			t.Fatal(err)
		}
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := json.Marshal(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: 100})
	if err := store.Publish(base, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}
	var received []ContentHookNotification
	source := ntfsSource{root: `C:\`, store: store, notify: func(_ context.Context, notifications []ContentHookNotification) {
		received = append(received, notifications...)
	}}
	for _, deleted := range []bool{false, true} {
		source.stream = func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
			flags := protocol.Directory
			if deleted {
				flags |= protocol.Deleted
			}
			batch, _ := protocol.AppendEntry(nil, protocol.Entry{ID: 10, ParentID: 5, Name: "new", Flags: flags, USN: boundary.NextUSN + 1})
			if err := emit(protocol.Records, batch); err != nil {
				return err
			}
			return emitFactTestBoundary(emit, protocol.Checkpoint, boundary.NextUSN+10)
		}
		received = nil
		if err := source.replay(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		want := []string{`C:\old`, `C:\new`}
		if deleted {
			want = []string{`C:\new`}
		}
		if len(received) != len(want) {
			t.Fatalf("notifications=%+v", received)
		}
		for i, scope := range want {
			if received[i].Kind != ContentHookKindScopeReplaced || received[i].ScopePath != scope {
				t.Fatalf("notifications=%+v", received)
			}
		}
	}
}

func TestNTFSPersistentSubscribeCommitsEachCheckpoint(t *testing.T) {
	store, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	builder := column.NewBuilder(`C:\`, 5)
	if err := builder.Add(column.Record{ID: 10, ParentID: 5, Name: "initial.txt", Version: 90}); err != nil {
		t.Fatal(err)
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := json.Marshal(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: 100})
	if err := store.Publish(base, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}

	var changed, checkpoints int
	var cursors []int64
	longSuffix := "-" + strings.Repeat("x", 900)
	emitLongBatch := func(emit filesearchservice.FactSink, startID uint64, startUSN int64, count int) error {
		var batch []byte
		for i := range count {
			var err error
			batch, err = protocol.AppendEntry(batch, protocol.Entry{
				ID:       startID + uint64(i),
				ParentID: 5,
				Name:     fmt.Sprintf("f-%d%s.txt", i, longSuffix),
				USN:      startUSN + int64(i),
			})
			if err != nil {
				return err
			}
			if len(batch) >= protocol.TargetBatchSize {
				if err := emit(protocol.Records, batch); err != nil {
					return err
				}
				batch = batch[:0]
			}
		}
		if len(batch) != 0 {
			return emit(protocol.Records, batch)
		}
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	source := ntfsSource{
		root:    `C:\`,
		store:   store,
		changed: func() { changed++ },
		onCheckpoint: func() {
			checkpoints++
			_ = store.Read(func(view column.View) error {
				var b protocol.Boundary
				if err := json.Unmarshal([]byte(view.Cursor), &b); err != nil {
					return err
				}
				cursors = append(cursors, b.NextUSN)
				return nil
			})
			if checkpoints == 3 {
				cancel()
			}
		},
		stream: func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
			if kind != protocol.Subscribe {
				return fmt.Errorf("unexpected stream kind %v", kind)
			}
			// Cycle 1 (>2.2 MiB): real records -> durable cursor 110.
			if err := emitLongBatch(emit, 100, 101, 2400); err != nil {
				return err
			}
			if err := emitFactTestBoundary(emit, protocol.Checkpoint, 110); err != nil {
				return err
			}
			// Cycle 2: no-op metadata event on initial.txt -> durable cursor stays 110.
			noop, _ := protocol.AppendEntry(nil, protocol.Entry{ID: 10, ParentID: 5, Name: "initial.txt", USN: 111})
			if err := emit(protocol.Records, noop); err != nil {
				return err
			}
			if err := emitFactTestBoundary(emit, protocol.Checkpoint, 120); err != nil {
				return err
			}
			// Cycle 3 (>2.2 MiB, cumulative >4.4 MiB across stream): per-checkpoint byte counter must reset -> cursor 130.
			if err := emitLongBatch(emit, 3000, 121, 2400); err != nil {
				return err
			}
			if err := emitFactTestBoundary(emit, protocol.Checkpoint, 130); err != nil {
				return err
			}
			<-ctx.Done()
			return ctx.Err()
		},
	}

	if err := source.replay(ctx, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("replay=%v, want context.Canceled", err)
	}
	if changed != 2 || checkpoints != 3 {
		t.Fatalf("changed=%d checkpoints=%d, want 2/3", changed, checkpoints)
	}
	if len(cursors) != 3 || cursors[0] != 110 || cursors[1] != 110 || cursors[2] != 130 {
		t.Fatalf("durable cursors=%v, want [110 110 130]", cursors)
	}
	if source.readCursor.NextUSN != 130 {
		t.Fatalf("volatile readCursor=%d, want 130", source.readCursor.NextUSN)
	}
}

func TestNTFSDeferredCompactionWaitsForCooldownAndQuietWindow(t *testing.T) {
	store, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	builder := column.NewBuilder(`C:\`, 5)
	if err := builder.Add(column.Record{ID: 10, ParentID: 5, Name: "seed.txt", Version: 1}); err != nil {
		t.Fatal(err)
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := json.Marshal(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: 100})
	if err := store.Publish(base, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}

	// Pre-fill 10,000 changes so NeedsCompaction() is true without exceeding
	// NeedsUrgentCompaction().
	preload := make([]column.Change, 10000)
	for i := range preload {
		preload[i] = column.Change{Record: column.Record{ID: uint64(1000 + i), ParentID: 5, Name: fmt.Sprintf("pre-%d.txt", i), Version: 2}}
	}
	if err := store.Apply(preload, string(cursor)); err != nil {
		t.Fatal(err)
	}
	if !store.NeedsCompaction() || store.NeedsUrgentCompaction() {
		t.Fatalf("unexpected compaction state: needs=%t urgent=%t", store.NeedsCompaction(), store.NeedsUrgentCompaction())
	}

	var mu sync.Mutex
	now := time.Unix(1_700_000_000, 0)
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	source := ntfsSource{
		root:                  `C:\`,
		store:                 store,
		compactionMinInterval: 60 * time.Millisecond,
		compactionQuietWindow: 25 * time.Millisecond,
		now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		},
	}
	source.markCompacted()

	// Within cooldown, compaction must defer even when NeedsCompaction() is true.
	if source.shouldCompactNow() {
		t.Fatal("compaction triggered inside cooldown")
	}

	var checkpoints atomic.Int32
	burstSent := make(chan struct{})
	source.stream = func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
		if kind != protocol.Subscribe {
			return fmt.Errorf("unexpected kind %v", kind)
		}
		batch, _ := protocol.AppendEntry(nil, protocol.Entry{ID: 500000, ParentID: 5, Name: "burst.txt", USN: 101})
		if err := emit(protocol.Records, batch); err != nil {
			return err
		}
		if err := emitFactTestBoundary(emit, protocol.Checkpoint, 110); err != nil {
			return err
		}
		checkpoints.Add(1)
		// Advance fake clock past cooldown and quiet window so the live timer can
		// trigger cleanly without sleeping for minutes.
		advance(80 * time.Millisecond)
		close(burstSent)
		<-ctx.Done()
		return ctx.Err()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- source.replay(ctx, true)
	}()

	<-burstSent
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("replay failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("replay did not wake up for deferred compaction")
	}
	if checkpoints.Load() != 1 {
		t.Fatalf("checkpoints=%d, want 1", checkpoints.Load())
	}
	if !source.shouldCompactNow() {
		t.Fatal("expected shouldCompactNow() == true after cooldown and quiet window elapsed")
	}

	// Verify urgent compaction bypasses cooldown and quiet window immediately.
	// Apply in 10k chunks so each batch fits inside a single journal frame
	// instead of triggering Store.Apply's single-batch auto-publication path.
	source.store.Close()
	store2, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	base2, err := column.NewBuilder(`C:\`, 5).Finish()
	if err != nil {
		t.Fatal(err)
	}
	if err := store2.Publish(base2, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}
	for offset := 0; offset < 50000; offset += 10000 {
		chunk := make([]column.Change, 10000)
		for i := range chunk {
			chunk[i] = column.Change{Record: column.Record{ID: uint64(100 + offset + i), ParentID: 5, Name: "u.txt"}}
		}
		if err := store2.Apply(chunk, string(cursor)); err != nil {
			t.Fatal(err)
		}
	}
	urgentSource := ntfsSource{
		root:                  `C:\`,
		store:                 store2,
		compactionMinInterval: time.Hour,
		compactionQuietWindow: time.Hour,
		lastCompacted:         time.Now(),
		lastWriteAt:           time.Now(),
	}
	if !urgentSource.shouldCompactNow() {
		t.Fatal("urgent compaction ceiling did not bypass cooldown/quiet window")
	}
}

func TestNTFSStartupCompactionDelay(t *testing.T) {
	store, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	builder := column.NewBuilder(`C:\`, 5)
	if err := builder.Add(column.Record{ID: 10, ParentID: 5, Name: "seed.txt", Version: 1}); err != nil {
		t.Fatal(err)
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := json.Marshal(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: 100})
	if err := store.Publish(base, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}

	preload := make([]column.Change, 10000)
	for i := range preload {
		preload[i] = column.Change{Record: column.Record{ID: uint64(1000 + i), ParentID: 5, Name: fmt.Sprintf("pre-%d.txt", i), Version: 2}}
	}
	if err := store.Apply(preload, string(cursor)); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	now := time.Unix(1_700_000_000, 0)
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	source := ntfsSource{
		root:                   `C:\`,
		store:                  store,
		startedAt:              now,
		compactionMinInterval:  10 * time.Millisecond,
		compactionQuietWindow:  10 * time.Millisecond,
		compactionStartupDelay: 60 * time.Millisecond,
		now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		},
	}

	if source.shouldCompactNow() {
		t.Fatal("compaction triggered immediately after startup")
	}

	ready := make(chan struct{})
	source.stream = func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
		if err := emitFactTestBoundary(emit, protocol.Checkpoint, 100); err != nil {
			return err
		}
		advance(80 * time.Millisecond)
		close(ready)
		<-ctx.Done()
		return ctx.Err()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- source.replay(ctx, true)
	}()

	<-ready
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("replay failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("replay did not wake up after startup delay elapsed")
	}
	if !source.shouldCompactNow() {
		t.Fatal("expected shouldCompactNow() == true after startup delay elapsed")
	}

	// Verify urgent compaction bypasses startup delay as well.
	store2, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	base2, err := column.NewBuilder(`C:\`, 5).Finish()
	if err != nil {
		t.Fatal(err)
	}
	if err := store2.Publish(base2, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}
	for offset := 0; offset < 50000; offset += 10000 {
		chunk := make([]column.Change, 10000)
		for i := range chunk {
			chunk[i] = column.Change{Record: column.Record{ID: uint64(100 + offset + i), ParentID: 5, Name: "u.txt"}}
		}
		if err := store2.Apply(chunk, string(cursor)); err != nil {
			t.Fatal(err)
		}
	}
	urgentSource := ntfsSource{
		root:                   `C:\`,
		store:                  store2,
		startedAt:              time.Now(),
		compactionStartupDelay: time.Hour,
	}
	if !urgentSource.shouldCompactNow() {
		t.Fatal("urgent compaction ceiling did not bypass startup delay")
	}
}

func TestNTFSScopedNotificationFiltering(t *testing.T) {
	store, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	builder := column.NewBuilder(`C:\`, 5)
	for _, rec := range []column.Record{
		{ID: 10, ParentID: 5, Name: "Apps", Flags: column.Directory, Version: 10},
		{ID: 11, ParentID: 10, Name: "old.lnk", Version: 10},
		{ID: 20, ParentID: 5, Name: "Other", Flags: column.Directory, Version: 10},
		{ID: 21, ParentID: 20, Name: "noise.html", Version: 10},
		{ID: 30, ParentID: 5, Name: "Parent", Flags: column.Directory, Version: 10},
		{ID: 31, ParentID: 30, Name: "Target", Flags: column.Directory, Version: 10},
		{ID: 32, ParentID: 31, Name: "target.txt", Version: 10},
	} {
		if err := builder.Add(rec); err != nil {
			t.Fatal(err)
		}
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := json.Marshal(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: 100})
	if err := store.Publish(base, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}

	var received []ContentHookNotification
	emitBatch := func(entries []protocol.Entry, nextUSN int64) factStream {
		return func(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit filesearchservice.FactSink) error {
			var batch []byte
			for _, e := range entries {
				batch, _ = protocol.AppendEntry(batch, e)
			}
			if err := emit(protocol.Records, batch); err != nil {
				return err
			}
			return emitFactTestBoundary(emit, protocol.Checkpoint, nextUSN)
		}
	}

	// 1. Empty scope skips notify completely while still applying index changes.
	source := ntfsSource{
		root:               `C:\`,
		store:              store,
		notificationScopes: func() ([]string, bool) { return nil, false },
		notify: func(_ context.Context, n []ContentHookNotification) {
			received = append(received, n...)
		},
		stream: emitBatch([]protocol.Entry{
			{ID: 22, ParentID: 20, Name: "ignored.html", USN: 101},
		}, 105),
	}
	if err := source.replay(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if len(received) != 0 {
		t.Fatalf("empty scopes delivered notifications: %+v", received)
	}

	// 2. Narrow scopes ignore unrelated files/dirs and emit watched file/dir
	// mutations inside scope.
	source.notificationScopes = func() ([]string, bool) {
		return []string{`C:\Apps`, `C:\Parent\Target`}, false
	}
	source.stream = emitBatch([]protocol.Entry{
		{ID: 21, ParentID: 20, Name: "noise.html", Flags: protocol.Deleted, USN: 106},
		{ID: 23, ParentID: 20, Name: "Sub", Flags: protocol.Directory, USN: 107},
		{ID: 11, ParentID: 10, Name: "old.lnk", Flags: protocol.Deleted, USN: 108},
		{ID: 12, ParentID: 10, Name: "new.lnk", USN: 109},
		{ID: 13, ParentID: 10, Name: "NewDir", Flags: protocol.Directory, USN: 110},
	}, 115)
	if err := source.replay(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	wantBatch1 := map[ContentHookNotification]bool{
		{Kind: ContentHookKindDelete, Path: `C:\Apps\old.lnk`}:            true,
		{Kind: ContentHookKindUpsert, Path: `C:\Apps\new.lnk`}:            true,
		{Kind: ContentHookKindScopeReplaced, ScopePath: `C:\Apps\NewDir`}: true,
	}
	if len(received) != len(wantBatch1) {
		t.Fatalf("batch 1 received %d notifications (%+v), want %d (%+v)", len(received), received, len(wantBatch1), wantBatch1)
	}
	for _, n := range received {
		if !wantBatch1[n] {
			t.Fatalf("unexpected batch 1 notification %+v in %+v", n, received)
		}
	}

	// 3. Renaming or deleting an ancestor or root scope directory emits ScopeReplaced.
	received = nil
	source.stream = emitBatch([]protocol.Entry{
		{ID: 30, ParentID: 5, Name: "ParentRenamed", Flags: protocol.Directory, USN: 116},
		{ID: 10, ParentID: 5, Name: "Apps", Flags: protocol.Directory | protocol.Deleted, USN: 117},
	}, 120)
	if err := source.replay(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	wantBatch2 := map[ContentHookNotification]bool{
		{Kind: ContentHookKindScopeReplaced, ScopePath: `C:\Parent`}: true,
		{Kind: ContentHookKindScopeReplaced, ScopePath: `C:\Apps`}:   true,
	}
	if len(received) != len(wantBatch2) {
		t.Fatalf("batch 2 received %d notifications (%+v), want %d (%+v)", len(received), received, len(wantBatch2), wantBatch2)
	}
	for _, n := range received {
		if !wantBatch2[n] {
			t.Fatalf("unexpected batch 2 notification %+v in %+v", n, received)
		}
	}
}

func TestNTFSCompactionMaxDeferBreaksQuietWindowStarvation(t *testing.T) {
	store, err := column.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	builder := column.NewBuilder(`C:\`, 5)
	if err := builder.Add(column.Record{ID: 10, ParentID: 5, Name: "seed.txt", Version: 1}); err != nil {
		t.Fatal(err)
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	cursor, _ := json.Marshal(protocol.Boundary{Volume: `C:\`, RootID: 5, JournalID: 10, NextUSN: 100})
	if err := store.Publish(base, string(cursor), "ntfs-v3", 0); err != nil {
		t.Fatal(err)
	}
	preload := make([]column.Change, 10000)
	for i := range preload {
		preload[i] = column.Change{Record: column.Record{ID: uint64(1000 + i), ParentID: 5, Name: fmt.Sprintf("pre-%d.txt", i), Version: 2}}
	}
	if err := store.Apply(preload, string(cursor)); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	now := time.Unix(1_700_000_000, 0)
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	source := ntfsSource{
		root:                   `C:\`,
		store:                  store,
		startedAt:              now,
		compactionMinInterval:  20 * time.Millisecond,
		compactionQuietWindow:  50 * time.Millisecond,
		compactionMaxDefer:     100 * time.Millisecond,
		compactionStartupDelay: 20 * time.Millisecond,
		now: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			return now
		},
	}

	// Simulate continuous writes every 20ms (always inside the 50ms quiet window).
	for step := 0; step < 5; step++ {
		source.markWritten()
		if source.shouldCompactNow() {
			t.Fatalf("compaction fired early at step %d before maxDefer elapsed", step)
		}
		advance(20 * time.Millisecond)
	}
	// At t=100ms, deferOrigin=t=20ms + maxDefer=100ms = t=120ms; still one step away.
	source.markWritten()
	if source.shouldCompactNow() {
		t.Fatal("compaction fired before deferOrigin+maxDefer")
	}
	advance(20 * time.Millisecond)
	source.markWritten()
	if !source.shouldCompactNow() {
		t.Fatal("continuous writes starved compaction past compactionMaxDefer")
	}
}
