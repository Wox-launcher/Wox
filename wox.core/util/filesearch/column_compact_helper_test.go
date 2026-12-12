package filesearch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"wox/util/filesearch/column"
)

func TestColumnCompactHelperSubprocess(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	storeDir := filepath.Join(dir, "store")

	store, err := column.OpenStore(storeDir, prepareColumnNames)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	builder := column.NewBuilder(root, 1)
	for _, rec := range []column.Record{
		{ID: 10, ParentID: 1, Name: "Docs", Flags: column.Directory, Version: 1},
		{ID: 11, ParentID: 10, Name: "old.txt", Version: 1},
		{ID: 12, ParentID: 10, Name: "测试文档.txt", Version: 1},
	} {
		if err := builder.Add(rec); err != nil {
			t.Fatal(err)
		}
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(base, "cursor:1", "policy:1", store.Revision()); err != nil {
		t.Fatal(err)
	}
	var oldGen string
	if err := store.Read(func(v column.View) error {
		oldGen = v.Generation
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := store.Apply([]column.Change{
		{Record: column.Record{ID: 11}, Deleted: true},
		{Record: column.Record{ID: 13, ParentID: 10, Name: "项目报告.md", Version: 2}},
	}, "cursor:2"); err != nil {
		t.Fatal(err)
	}

	if err := compactStore(context.Background(), store); err != nil {
		t.Fatalf("compactStore failed: %v", err)
	}

	var newGen string
	if err := store.Read(func(v column.View) error {
		newGen = v.Generation
		if v.Cursor != "cursor:2" {
			t.Fatalf("cursor=%q, want cursor:2", v.Cursor)
		}
		if _, ok := v.Lookup(11); ok {
			t.Fatal("deleted record survived subprocess compaction")
		}
		if _, ok := v.Lookup(13); !ok {
			t.Fatal("new record missing after subprocess compaction")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if newGen == "" || newGen == oldGen {
		t.Fatalf("generation did not advance: old=%q new=%q", oldGen, newGen)
	}
	if _, err := os.Stat(filepath.Join(storeDir, oldGen+".columns")); !os.IsNotExist(err) {
		t.Fatalf("old columns not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(storeDir, oldGen+".log")); !os.IsNotExist(err) {
		t.Fatalf("old log not removed: %v", err)
	}

	// Verify pinyin/name preparation works on the adopted subprocess snapshot.
	idx := newDirectoryIndex("")
	idx.shards["root"] = &directoryShard{store: store}
	results, err := idx.search(context.Background(), SearchQuery{Raw: "xmbg"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || filepath.Base(results[0].Path) != "项目报告.md" {
		t.Fatalf("pinyin search after subprocess compaction = %+v", results)
	}

	// Cancelled context must abort without leaving staged .columns files behind.
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := compactStore(cancelCtx, store); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled compactStore err=%v, want context.Canceled", err)
	}
	matches, err := filepath.Glob(filepath.Join(storeDir, "*.columns"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || filepath.Base(matches[0]) != newGen+".columns" {
		t.Fatalf("unexpected columns files after cancelled compaction: %v", matches)
	}
}
