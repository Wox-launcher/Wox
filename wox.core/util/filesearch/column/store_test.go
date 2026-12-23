package column

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Publish(fixture(t), "scan:9", "policy:1", s.Revision()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, dir
}

// A directory change can invalidate a projection long before the next search.
func TestDirectoryChangeDropsProjectedOverlay(t *testing.T) {
	s, _ := fixtureStore(t)
	s.SetQueryProjection(&recordingProjection{})
	if err := s.ReadQuery(func(View) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if s.projected.Query == nil {
		t.Fatal("expected a cached projection")
	}
	change := Change{Record: Record{ID: 10, ParentID: 5, Name: "renamed", Flags: Directory, Version: 10}}
	if err := s.Apply([]Change{change}, "scan:10"); err != nil {
		t.Fatal(err)
	}
	if s.query != nil || s.projected.Query != nil {
		t.Fatal("invalidated overlay still retained")
	}
	if err := s.ReadQuery(func(v View) error {
		if path, ok := v.Path(12); !ok || !strings.Contains(path, "renamed") {
			t.Fatalf("unexpected path after rebuild: %q", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// Idle release must include pending file updates in the next lazy rebuild.
func TestIdleReleaseRebuildsPendingQuery(t *testing.T) {
	s, _ := fixtureStore(t)
	s.SetQueryProjection(&recordingProjection{})
	if err := s.ReadQuery(func(View) error { return nil }); err != nil {
		t.Fatal(err)
	}
	change := Change{Record: Record{ID: 12, ParentID: 10, Name: "pending.txt", Version: 10}}
	if err := s.Apply([]Change{change}, "scan:10"); err != nil {
		t.Fatal(err)
	}
	if err := s.ReleaseIdleMemory(); err != nil {
		t.Fatal(err)
	}
	if s.query != nil || s.projected.Query != nil || s.queryPending != nil {
		t.Fatal("idle store retained derived query data")
	}
	if err := s.ReadQuery(func(v View) error {
		if len(v.Query.Names) != 1 || v.Query.Names[0].ID != 12 || v.Delta[12].Name != "pending.txt" {
			t.Fatal("pending change missing after idle rebuild")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestJournalRecovery pins cursor advancement to complete, durable batches.
func TestJournalRecovery(t *testing.T) {
	s, dir := fixtureStore(t)
	if err := s.Apply([]Change{{Record: Record{ID: 10, ParentID: 5, Name: "renamed", Flags: Directory, Version: 10}}}, "scan:10"); err != nil {
		t.Fatal(err)
	}
	logPath := s.log.Name()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	partial, err := encodeBatch([]Change{{Record: Record{ID: 12, ParentID: 10, Name: "should-not-appear", Version: 11}}}, "scan:11")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(partial[:len(partial)-3]); err != nil {
		t.Fatal(err)
	}
	file.Close()
	restored, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if err := restored.Read(func(v View) error {
		if v.Cursor != "scan:10" {
			t.Fatalf("cursor advanced past committed batch: %s", v.Cursor)
		}
		path, ok := v.Path(12)
		if !ok || path != filepath.Join(v.Base.Root, "renamed", "项目.txt") {
			t.Fatalf("restored path: %s, %v", path, ok)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := restored.Apply(nil, "scan:12"); err != nil {
		t.Fatal(err)
	}
	if err := restored.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if err := again.Read(func(v View) error {
		if v.Cursor != "scan:12" {
			t.Fatal("did not truncate incomplete tail before append")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestUnsyncedFramesAndGarbageTail verifies unsynced frames are visible at
// once and replayed after Close, and that a zeroed tail (unsynced pages lost
// in a crash) ends the committed log instead of failing to open the store.
func TestUnsyncedFramesAndGarbageTail(t *testing.T) {
	s, dir := fixtureStore(t)
	if err := s.ApplyUnsynced([]Change{{Record: Record{ID: 10, ParentID: 5, Name: "renamed", Flags: Directory, Version: 10}}}, "scan:10"); err != nil {
		t.Fatal(err)
	}
	if err := s.Read(func(v View) error {
		if v.Cursor != "scan:10" {
			t.Fatalf("unsynced frame not exposed: %s", v.Cursor)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	logPath := s.log.Name()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(make([]byte, 4096)); err != nil {
		t.Fatal(err)
	}
	file.Close()
	restored, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if err := restored.Read(func(v View) error {
		if v.Cursor != "scan:10" {
			t.Fatalf("restored cursor: %s", v.Cursor)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(logPath); err != nil || info.Size() >= 4096 {
		t.Fatalf("garbage tail was not truncated: %v %v", info, err)
	}
}

// TestCompactionPrunesDeletedSubtrees verifies rename/delete semantics survive publication.
func TestCompactionPrunesDeletedSubtrees(t *testing.T) {
	s, dir := fixtureStore(t)
	if err := s.Apply([]Change{{Record: Record{ID: 10, Version: 20}, Deleted: true}}, "scan:20"); err != nil {
		t.Fatal(err)
	}
	if err := s.Read(func(v View) error {
		if _, ok := v.Path(12); ok {
			t.Fatal("deleted directory left child visible")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Compact(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Read(func(v View) error {
		if v.Base.Len() != 3 || len(v.Delta) != 0 {
			t.Fatalf("compacted rows/delta: %d/%d", v.Base.Len(), len(v.Delta))
		}
		if _, ok := v.Path(13); !ok {
			t.Fatal("unrelated directory lost")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	restored, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if err := restored.Read(func(v View) error {
		if v.Cursor != "scan:20" || v.Policy != "policy:1" {
			t.Fatal("lost generation metadata")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestStalePublicationCannotDiscardDelta protects concurrent rebuild completion.
func TestStalePublicationCannotDiscardDelta(t *testing.T) {
	s, _ := fixtureStore(t)
	before := s.Revision()
	if err := s.Apply([]Change{{Record: Record{ID: 99, ParentID: 5, Name: "new.txt"}}}, "later"); err != nil {
		t.Fatal(err)
	}
	if err := s.Publish(fixture(t), "earlier", "policy:1", before); !errors.Is(err, ErrStaleBuild) {
		t.Fatalf("publication: %v", err)
	}
	if err := s.Read(func(v View) error {
		if _, ok := v.Path(99); !ok {
			t.Fatal("stale build discarded new file")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestInvalidDeltaIsNotJournaled checks validation happens before any durable write.
func TestInvalidDeltaIsNotJournaled(t *testing.T) {
	s, _ := fixtureStore(t)
	before, err := s.log.Stat()
	if err != nil {
		t.Fatal(err)
	}
	for _, changes := range [][]Change{
		{{Record: Record{ID: 10, ParentID: 11, Name: "one", Flags: Directory}}, {Record: Record{ID: 11, ParentID: 10, Name: "two", Flags: Directory}}},
		{{Record: Record{ID: 50, ParentID: 12, Name: "under-file"}}},
		{{Record: Record{ID: 50, ParentID: 5, Name: "../escape"}}},
	} {
		if err := s.Apply(changes, "invalid"); err == nil {
			t.Fatal("accepted malformed changes")
		}
	}
	after, err := s.log.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if before.Size() != after.Size() {
		t.Fatal("invalid batch reached journal")
	}
}

// FuzzJournalDecoder must reject hostile lengths without allocating an unbounded buffer.
func FuzzJournalDecoder(f *testing.F) {
	seed, err := encodeBatch([]Change{{Record: Record{ID: 2, ParentID: 1, Name: "文件.txt", Version: 20}}}, "cursor")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(seed)
	f.Add([]byte{255, 255, 255, 255, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, data []byte) {
		changes, cursor, _, err := readBatch(bytes.NewReader(data))
		if err != nil {
			return
		}
		encoded, err := encodeBatch(changes, cursor)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := readBatch(bytes.NewReader(encoded)); err != nil && err != io.EOF {
			t.Fatal(err)
		}
	})
}

// TestApplyOversizedChangesPublishesGeneration covers subtree diffs larger than
// one journal frame: they must commit atomically instead of failing each retry.
func TestApplyOversizedChangesPublishesGeneration(t *testing.T) {
	s, dir := fixtureStore(t)
	const fileCount = 30000
	changes := []Change{{Record: Record{ID: 11}, Deleted: true}}
	for i := range fileCount {
		changes = append(changes, Change{Record: Record{ID: uint64(1000 + i), ParentID: 10, Name: fmt.Sprintf("bulk-%05d.txt", i)}})
	}
	if _, err := encodeBatch(changes, "scan:big"); !errors.Is(err, errJournalBatchTooLarge) {
		t.Fatalf("fixture must exceed one journal frame: %v", err)
	}
	if err := s.Apply(changes, "scan:big"); err != nil {
		t.Fatal(err)
	}
	check := func(store *Store) {
		t.Helper()
		if err := store.Read(func(v View) error {
			if v.Cursor != "scan:big" {
				t.Fatalf("cursor = %q", v.Cursor)
			}
			if _, ok := v.Lookup(11); ok {
				t.Fatal("deleted directory survived")
			}
			// The child of the deleted directory is unreachable and is dropped.
			if _, ok := v.Lookup(13); ok {
				t.Fatal("descendant of deleted directory survived")
			}
			row, ok := v.Base.Row(10)
			if !ok || len(v.Base.Children(row)) != fileCount+1 {
				t.Fatalf("expected %d children under the kept directory", fileCount+1)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	check(s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	check(reopened)
}
