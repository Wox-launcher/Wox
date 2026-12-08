package column

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type recordingProjection struct {
	preparedGen string
	calls       int
}

func (p *recordingProjection) PreparePublication(b *Snapshot, generation string) {
	p.preparedGen = generation
	p.calls++
}

func (p *recordingProjection) Project(v View, _ []uint64, _ bool) View {
	return v
}

func TestNewBuilderWithCapacityMatchesNewBuilder(t *testing.T) {
	root := t.TempDir()
	records := make([]Record, 0, 140)
	records = append(records,
		Record{ID: 10, ParentID: 1, Name: "Docs", Flags: Directory, Version: 1},
		Record{ID: 11, ParentID: 1, Name: "Apps", Flags: Directory, Version: 2},
	)
	for i := 0; i < 138; i++ {
		parent := uint64(10)
		if i%2 == 1 {
			parent = 11
		}
		records = append(records, Record{
			ID:       uint64(100 + i),
			ParentID: parent,
			Name:     fmt.Sprintf("Item_%02d.txt", i%25),
			Flags:    SizeKnown | ModifiedKnown,
			Size:     int64(i * 10),
			Modified: int64(1000 + i),
			Version:  uint64(10 + i),
		})
	}

	b1 := NewBuilder(root, 1)
	b2 := NewBuilderWithCapacity(root, 1, len(records)+1, 32)
	if cap(b2.base.IDs) < len(records)+1 {
		t.Fatalf("cap(IDs)=%d, want >= %d", cap(b2.base.IDs), len(records)+1)
	}
	if len(b2.rows) < rowTableSize(len(records)+1) {
		t.Fatalf("len(rows)=%d, want >= %d", len(b2.rows), rowTableSize(len(records)+1))
	}

	for _, rec := range records {
		if err := b1.Add(rec); err != nil {
			t.Fatal(err)
		}
		if err := b2.Add(rec); err != nil {
			t.Fatal(err)
		}
	}
	if cap(b2.base.Versions) < len(records)+1 || cap(b2.base.Sizes) < len(records)+1 {
		t.Fatalf("metadata/version caps = %d/%d, want >= %d", cap(b2.base.Sizes), cap(b2.base.Versions), len(records)+1)
	}

	s1, err := b1.Finish()
	if err != nil {
		t.Fatal(err)
	}
	s2, err := b2.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if s1.Len() != s2.Len() || s1.Names() != s2.Names() {
		t.Fatalf("len/names mismatch: %d/%d vs %d/%d", s1.Len(), s1.Names(), s2.Len(), s2.Names())
	}
	for row := 0; row < s1.Len(); row++ {
		if s1.Record(uint32(row)) != s2.Record(uint32(row)) {
			t.Fatalf("row %d mismatch: %+v vs %+v", row, s1.Record(uint32(row)), s2.Record(uint32(row)))
		}
		p1, ok1 := s1.Path(uint32(row))
		p2, ok2 := s2.Path(uint32(row))
		if ok1 != ok2 || p1 != p2 {
			t.Fatalf("path %d mismatch: %q (%v) vs %q (%v)", row, p1, ok1, p2, ok2)
		}
	}
	if !slices.Equal(s1.DirectoryBytes, s2.DirectoryBytes) || !slices.Equal(s1.DirectoryKeys, s2.DirectoryKeys) {
		t.Fatal("directory columns differ between NewBuilder and NewBuilderWithCapacity")
	}
}

func TestPrepareDirectoryColumnsPathsAndKeys(t *testing.T) {
	baseRoot := t.TempDir()
	roots := []string{
		baseRoot,
		baseRoot + string(filepath.Separator),
	}
	for _, root := range roots {
		b := NewBuilder(root, 1)
		for _, rec := range []Record{
			{ID: 2, ParentID: 1, Name: "UpperDir", Flags: Directory},
			{ID: 3, ParentID: 2, Name: "Sub Folder", Flags: Directory},
			{ID: 4, ParentID: 3, Name: "Café", Flags: Directory},
			{ID: 5, ParentID: 4, Name: "中文目录", Flags: Directory},
			{ID: 6, ParentID: 2, Name: " Spaced ", Flags: Directory},
			{ID: 7, ParentID: 9999, Name: "orphan", Flags: Directory},
			{ID: 8, ParentID: 7, Name: "orphan-child", Flags: Directory},
			{ID: 9, ParentID: 5, Name: "note.txt"},
		} {
			if err := b.Add(rec); err != nil {
				t.Fatal(err)
			}
		}
		s, err := b.Finish()
		if err != nil {
			t.Fatal(err)
		}
		for row, flags := range s.Flags {
			if flags&Directory == 0 {
				continue
			}
			id := s.RowDirectory[row]
			if id == NoRow {
				t.Fatalf("missing directory ordinal for row %d", row)
			}
			wantPath, _ := s.Path(uint32(row))
			gotPath := s.DirectoryPath(id)
			if gotPath != wantPath {
				t.Fatalf("root=%q row=%d DirectoryPath=%q, want %q", root, row, gotPath, wantPath)
			}
			wantKey := strings.Trim(strings.ReplaceAll(strings.ToLower(filepath.ToSlash(strings.TrimSpace(wantPath))), `\`, "/"), "/")
			gotKey := s.DirectoryKey(id)
			if gotKey != wantKey {
				t.Fatalf("root=%q row=%d DirectoryKey=%q, want %q", root, row, gotKey, wantKey)
			}
		}
	}
}

func TestStagedOutOfProcessCompactionLifecycle(t *testing.T) {
	dir := t.TempDir()
	prepared := false
	preparer := func(s *Snapshot) error {
		prepared = true
		for i := range s.NameFlags {
			s.NameFlags[i] |= NameMaskComplete
		}
		return nil
	}
	store, err := OpenStore(dir, preparer)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	projection := &recordingProjection{}
	store.SetQueryProjection(projection)

	b := NewBuilder(`C:\`, 5)
	for _, rec := range []Record{
		{ID: 10, ParentID: 5, Name: "keep", Flags: Directory, Version: 1},
		{ID: 11, ParentID: 10, Name: "old.txt", Version: 1},
		{ID: 20, ParentID: 5, Name: "drop", Flags: Directory, Version: 1},
		{ID: 21, ParentID: 20, Name: "nested.txt", Version: 1},
	} {
		if err := b.Add(rec); err != nil {
			t.Fatal(err)
		}
	}
	initBase, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(initBase, "c:1", "policy:1", store.Revision()); err != nil {
		t.Fatal(err)
	}
	oldGen := store.manifest.Generation
	projection.calls = 0

	// Stage unsynced journal mutations so PrepareCompaction must flush them first.
	if err := store.ApplyUnsynced([]Change{
		{Record: Record{ID: 11, ParentID: 10, Name: "renamed.txt", Version: 2}},
		{Record: Record{ID: 12, ParentID: 10, Name: "added.txt", Version: 3}},
		{Record: Record{ID: 20, Version: 4}, Deleted: true},
	}, "c:2"); err != nil {
		t.Fatal(err)
	}

	plan, err := store.PrepareCompaction()
	if err != nil {
		t.Fatal(err)
	}
	if store.unsynced {
		t.Fatal("PrepareCompaction left journal unsynced")
	}
	header, err := CompactFiles(context.Background(), plan, preparer)
	if err != nil {
		t.Fatal(err)
	}
	if !prepared {
		t.Fatal("CompactFiles did not invoke prepareSnapshot")
	}
	if err := store.AdoptCompaction(plan, header); err != nil {
		t.Fatal(err)
	}
	if projection.calls != 1 || projection.preparedGen != plan.NextGeneration {
		t.Fatalf("projection calls=%d gen=%q, want 1 / %q", projection.calls, projection.preparedGen, plan.NextGeneration)
	}

	if _, err := os.Stat(filepath.Join(dir, oldGen+".columns")); !os.IsNotExist(err) {
		t.Fatalf("old columns still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, oldGen+".log")); !os.IsNotExist(err) {
		t.Fatalf("old log still exists: %v", err)
	}
	if err := store.Read(func(v View) error {
		if v.Generation != plan.NextGeneration || v.Cursor != "c:2" {
			t.Fatalf("unexpected generation=%q cursor=%q", v.Generation, v.Cursor)
		}
		if rec, ok := v.Lookup(11); !ok || rec.Name != "renamed.txt" {
			t.Fatalf("renamed record mismatch: %+v (%v)", rec, ok)
		}
		if _, ok := v.Lookup(12); !ok {
			t.Fatal("added record missing")
		}
		if _, ok := v.Lookup(21); ok {
			t.Fatal("unreachable descendant survived compaction")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Concurrent mutation between CompactFiles and AdoptCompaction must return ErrStaleBuild
	// and remove the staged snapshot file.
	stalePlan, err := store.PrepareCompaction()
	if err != nil {
		t.Fatal(err)
	}
	staleHeader, err := CompactFiles(context.Background(), stalePlan, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Apply([]Change{{Record: Record{ID: 13, ParentID: 10, Name: "race.txt", Version: 5}}}, "c:3"); err != nil {
		t.Fatal(err)
	}
	if err := store.AdoptCompaction(stalePlan, staleHeader); !errors.Is(err, ErrStaleBuild) {
		t.Fatalf("AdoptCompaction err=%v, want ErrStaleBuild", err)
	}
	if _, err := os.Stat(filepath.Join(dir, stalePlan.NextGeneration+".columns")); !os.IsNotExist(err) {
		t.Fatalf("stale staged file was not cleaned up: %v", err)
	}

	// Invalid or truncated plans must fail cleanly.
	badPlan := stalePlan
	badPlan.NextGeneration = "not-hex"
	if _, err := CompactFiles(context.Background(), badPlan, nil); err == nil {
		t.Fatal("expected error for invalid generation hex")
	}
	badPlan = stalePlan
	badPlan.LogBytes = -1
	if _, err := CompactFiles(context.Background(), badPlan, nil); err == nil {
		t.Fatal("expected error for negative LogBytes")
	}
	curPlan, err := store.PrepareCompaction()
	if err != nil {
		t.Fatal(err)
	}
	curPlan.LogBytes += 16
	if _, err := CompactFiles(context.Background(), curPlan, nil); err == nil {
		t.Fatal("expected error for truncated log beyond EOF")
	}
}
