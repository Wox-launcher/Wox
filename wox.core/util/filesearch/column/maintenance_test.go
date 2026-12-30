package column

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// BenchmarkCountVisibleEntries models a full status reconciliation after journal changes.
func BenchmarkCountVisibleEntries(b *testing.B) {
	const directories = 200000
	const rows = 1 + directories*10
	base := &Snapshot{
		IDs:           make([]uint64, rows),
		Parents:       make([]uint32, rows),
		Flags:         make([]byte, rows),
		IDRows:        make([]uint32, rows),
		NameIDs:       make([]uint32, rows),
		NameOffsets:   []uint32{0, 0},
		DirectoryRows: make([]uint32, directories+1),
		RowDirectory:  make([]uint32, rows),
	}
	for row := range rows {
		base.IDs[row] = uint64(row + 1)
		base.IDRows[row] = uint32(row)
		base.RowDirectory[row] = NoRow
		if row <= directories {
			base.DirectoryRows[row] = uint32(row)
			base.RowDirectory[row] = uint32(row)
			base.Flags[row] = Directory
		} else {
			base.Parents[row] = uint32((row-1)%directories + 1)
		}
	}
	base.Parents[0] = NoRow
	base.Flags[0] |= Structural
	view := View{Base: base, Delta: map[uint64]Change{2: {Record: Record{ID: 2}, Deleted: true}}}
	b.ReportAllocs()
	for b.Loop() {
		files, entries, err := countVisibleEntries(b.Context(), view)
		if err != nil || files != (directories-1)*9 || entries != (directories-1)*10 {
			b.Fatalf("counts = %d/%d: %v", files, entries, err)
		}
	}
}

// TestCountsSurviveReopenAndParentDeletion checks the revision-zero cache case
// and descendant visibility before and after compaction.
func TestCountsSurviveReopenAndParentDeletion(t *testing.T) {
	ctx := context.Background()
	store, dir := fixtureStore(t)
	assertCounts := func(files, entries int64) {
		t.Helper()
		for i := 0; i < 2; i++ {
			f, e, err := store.Counts(ctx)
			if err != nil || f != files || e != entries {
				t.Fatalf("counts=(%d,%d) want=(%d,%d): %v", f, e, files, entries, err)
			}
		}
	}
	assertCounts(2, 4)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	var err error
	store, err = OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	assertCounts(2, 4)
	if err := store.Apply([]Change{{Record: Record{ID: 10}, Deleted: true}}, "deleted"); err != nil {
		t.Fatal(err)
	}
	assertCounts(1, 2)
	if err := store.Compact(ctx); err != nil {
		t.Fatal(err)
	}
	assertCounts(1, 2)
}

// TestEstimatedCountsIncrementAndReconcile covers cheap changes and delayed subtree correction.
func TestEstimatedCountsIncrementAndReconcile(t *testing.T) {
	store, _ := fixtureStore(t)
	ctx := context.Background()
	check := func(wantFiles, wantEntries int64) {
		t.Helper()
		files, entries, err := store.EstimatedCounts(ctx)
		if err != nil || files != wantFiles || entries != wantEntries {
			t.Fatalf("estimated counts = %d/%d, want %d/%d: %v", files, entries, wantFiles, wantEntries, err)
		}
	}
	check(2, 4)
	if err := store.Apply([]Change{{Record: Record{ID: 99, ParentID: 10, Name: "new.txt"}}}, "add"); err != nil {
		t.Fatal(err)
	}
	check(3, 5)
	if err := store.Apply([]Change{{Record: Record{ID: 99}, Deleted: true}}, "delete"); err != nil {
		t.Fatal(err)
	}
	check(2, 4)
	if err := store.Apply([]Change{{Record: Record{ID: 10}, Deleted: true}}, "remove parent"); err != nil {
		t.Fatal(err)
	}
	check(2, 3) // The removed directory's descendant is corrected on reconciliation.
	store.estimateAt = time.Now().Add(-countReconcileInterval)
	check(1, 2)
	if store.estimateDirty {
		t.Fatal("reconciled estimate remained dirty")
	}
	if err := store.Apply([]Change{{Record: Record{ID: 10, ParentID: 5, Name: "restored", Flags: Directory}}}, "restore"); err != nil {
		t.Fatal(err)
	}
	check(1, 3)
	store.estimateAt = time.Now().Add(-countReconcileInterval)
	check(2, 4)
	if err := store.Apply([]Change{{Record: Record{ID: 12, ParentID: 999, Name: "orphan", Version: 10}}}, "move"); err != nil {
		t.Fatal(err)
	}
	check(1, 3)
	if err := store.Apply([]Change{{Record: Record{ID: 12, ParentID: 10, Name: "restored.txt", Version: 11}}}, "move back"); err != nil {
		t.Fatal(err)
	}
	check(2, 4)

	// Moving a base directory under a new, orphaned parent hides its children
	// until the journal attaches that parent to the root.
	if err := store.Apply([]Change{
		{Record: Record{ID: 20, ParentID: 999, Name: "new", Flags: Directory}},
		{Record: Record{ID: 11, ParentID: 20, Name: "two", Flags: Directory}},
	}, "orphan subtree"); err != nil {
		t.Fatal(err)
	}
	store.estimateAt = time.Now().Add(-countReconcileInterval)
	check(1, 2)
	if err := store.Apply([]Change{{Record: Record{ID: 20, ParentID: 5, Name: "new", Flags: Directory}}}, "reparent"); err != nil {
		t.Fatal(err)
	}
	store.estimateAt = time.Now().Add(-countReconcileInterval)
	check(2, 5)
}

// TestCountsIgnoreMetadataChanges keeps frequent file writes from triggering a full index recount.
func TestCountsIgnoreMetadataChanges(t *testing.T) {
	store, _ := fixtureStore(t)
	ctx := context.Background()
	if _, _, err := store.Counts(ctx); err != nil {
		t.Fatal(err)
	}
	initial := store.countRevision
	for _, batch := range [][]Change{
		nil,
		{{Record: Record{ID: 12, ParentID: 10, Name: "renamed.txt", Flags: SizeKnown | ModifiedKnown, Size: 100, Version: 10}}},
		{{Record: Record{ID: 10, ParentID: 5, Name: "renamed-dir", Flags: Directory, Version: 11}}},
		{{Record: Record{ID: 999}, Deleted: true}},
	} {
		if err := store.Apply(batch, "cursor"); err != nil {
			t.Fatal(err)
		}
		if store.countRevision != initial {
			t.Fatal("unchanged membership invalidated the count cache")
		}
		files, entries, err := store.Counts(ctx)
		if err != nil || files != 2 || entries != 4 {
			t.Fatalf("counts = %d/%d, err = %v", files, entries, err)
		}
	}
	if err := store.Apply([]Change{{Record: Record{ID: 10, Version: 12}, Deleted: true}}, "delete"); err != nil {
		t.Fatal(err)
	}
	files, entries, err := store.Counts(ctx)
	if err != nil || files != 1 || entries != 2 || store.countRevision == initial {
		t.Fatalf("counts after parent removal = %d/%d, err = %v", files, entries, err)
	}
	if err := store.Apply([]Change{{Record: Record{ID: 10, ParentID: 5, Name: "restored", Flags: Directory | Structural, Version: 13}}}, "restore"); err != nil {
		t.Fatal(err)
	}
	files, entries, err = store.Counts(ctx)
	if err != nil || files != 2 || entries != 3 {
		t.Fatalf("counts after structural parent restore = %d/%d, err = %v", files, entries, err)
	}
}

// TestCompactionThreshold tests actual bounded mutations rather than depending
// on timing or forcing large process-memory allocations.
func TestCompactionThreshold(t *testing.T) {
	store, _ := fixtureStore(t)
	if store.NeedsCompaction() {
		t.Fatal("fresh generation needs compaction")
	}
	changes := make([]Change, 10000)
	for i := range changes {
		changes[i] = Change{Record: Record{ID: uint64(100 + i), ParentID: 5, Name: fmt.Sprintf("entry-%d", i)}}
	}
	if err := store.Apply(changes[:9999], "below"); err != nil {
		t.Fatal(err)
	}
	if store.NeedsCompaction() {
		t.Fatal("compaction before threshold")
	}
	if err := store.Apply(changes[9999:], "threshold"); err != nil {
		t.Fatal(err)
	}
	if !store.NeedsCompaction() {
		t.Fatal("missed compaction threshold")
	}
	if err := store.Compact(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.NeedsCompaction() {
		t.Fatal("compaction did not clear overlay")
	}
}

func TestUrgentCompactionCeiling(t *testing.T) {
	store, _ := fixtureStore(t)
	if store.NeedsUrgentCompaction() {
		t.Fatal("fresh store triggered urgent compaction")
	}

	// Simulate an active delta overlay exceeding the urgent ceiling without
	// writing 200k journal records so the test stays fast and focused.
	store.mu.Lock()
	for i := range urgentCompactionDeltaThreshold {
		store.delta[uint64(1000+i)] = Change{Record: Record{ID: uint64(1000 + i), ParentID: 5, Name: "e"}}
	}
	store.mu.Unlock()
	if !store.NeedsUrgentCompaction() {
		t.Fatal("delta ceiling did not trigger urgent compaction")
	}

	if err := store.Compact(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.NeedsUrgentCompaction() {
		t.Fatal("compaction did not clear urgent compaction state")
	}

	// Verify the journal size ceiling triggers urgent compaction as well.
	store.mu.Lock()
	logFile := store.log
	store.mu.Unlock()
	if err := logFile.Truncate(urgentCompactionLogBytes); err != nil {
		t.Fatal(err)
	}
	if !store.NeedsUrgentCompaction() {
		t.Fatal("log size ceiling did not trigger urgent compaction")
	}
}

// TestVisibleCountsMatchAncestry covers late parents, unreachable subtrees,
// structural ancestors and overlay changes without relying on timing.
func TestVisibleCountsMatchAncestry(t *testing.T) {
	builder := NewBuilder(t.TempDir(), 5)
	for _, record := range []Record{
		{ID: 20, ParentID: 10, Name: "child.txt"},
		{ID: 10, ParentID: 5, Name: "dir", Flags: Directory},
		{ID: 30, ParentID: 10, Name: "structural", Flags: Directory | Structural},
		{ID: 31, ParentID: 30, Name: "deep.txt"},
		{ID: 40, ParentID: 999, Name: "orphan", Flags: Directory},
		{ID: 41, ParentID: 40, Name: "hidden.txt"},
	} {
		if err := builder.Add(record); err != nil {
			t.Fatal(err)
		}
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	view := View{Base: base, Delta: map[uint64]Change{}}
	assertCounts := func() {
		t.Helper()
		var wantFiles, wantEntries int64
		count := func(record Record) {
			if record.Flags&Structural == 0 && view.Reachable(record.ID) {
				wantEntries++
				if record.Flags&Directory == 0 {
					wantFiles++
				}
			}
		}
		for row := range base.Len() {
			if _, changed := view.Delta[base.IDs[row]]; !changed {
				count(base.Record(uint32(row)))
			}
		}
		for _, change := range view.Delta {
			if !change.Deleted {
				count(change.Record)
			}
		}
		files, entries, err := countVisibleEntries(context.Background(), view)
		if err != nil || files != wantFiles || entries != wantEntries {
			t.Fatalf("counts=(%d,%d), want=(%d,%d), err=%v", files, entries, wantFiles, wantEntries, err)
		}
	}
	assertCounts()
	view.Delta[10] = Change{Record: Record{ID: 10}, Deleted: true}
	assertCounts()
	view.Delta[10] = Change{Record: Record{ID: 10, ParentID: 5, Name: "restored", Flags: Directory}}
	view.Delta[50] = Change{Record: Record{ID: 50, ParentID: 30, Name: "new.txt"}}
	assertCounts()
	view.Delta[10] = Change{Record: Record{ID: 10, ParentID: 40, Name: "moved", Flags: Directory}}
	assertCounts()
	view.Delta[40] = Change{Record: Record{ID: 40, ParentID: 5, Name: "connected", Flags: Directory}}
	assertCounts()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := countVisibleEntries(ctx, view); err != context.Canceled {
		t.Fatalf("cancelled count: %v", err)
	}
}
