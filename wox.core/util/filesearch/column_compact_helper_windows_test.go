//go:build windows

package filesearch

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"wox/plugin/system/file_search/indexpolicy"
	"wox/util/filesearch/column"
)

func TestColumnCompactHelperWithNativeVisibility(t *testing.T) {
	dir := t.TempDir()
	storeDir := filepath.Join(dir, "store")
	cacheDir := filepath.Join(dir, "cache")
	if err := os.MkdirAll(cacheDir, 0700); err != nil {
		t.Fatal(err)
	}

	store, err := column.OpenStore(storeDir, prepareColumnNames)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	p := indexpolicy.New()
	p.SetIgnorePatterns([]string{"ignored.txt"})
	store.SetQueryProjection(&nativeQueryVisibility{rules: p.FilenameMatcher(), cacheDir: cacheDir})

	b := column.NewBuilder(`C:\`, 5)
	for _, rec := range []column.Record{
		{ID: 10, ParentID: 5, Name: "Docs", Flags: column.Directory, Version: 1},
		{ID: 11, ParentID: 10, Name: "visible.txt", Version: 1},
		{ID: 12, ParentID: 10, Name: "ignored.txt", Version: 1},
	} {
		if err := b.Add(rec); err != nil {
			t.Fatal(err)
		}
	}
	base, err := b.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(base, "c:1", "ntfs-v3", store.Revision()); err != nil {
		t.Fatal(err)
	}
	if err := store.Apply([]column.Change{
		{Record: column.Record{ID: 13, ParentID: 10, Name: "after-compact.txt", Version: 2}},
	}, "c:2"); err != nil {
		t.Fatal(err)
	}

	if err := compactStore(context.Background(), store); err != nil {
		t.Fatalf("compactStore failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "visibility.cache")); err != nil {
		t.Fatalf("expected visibility.cache after AdoptCompaction: %v", err)
	}

	idx := newDirectoryIndex("")
	idx.shards[`C:\`] = &directoryShard{store: store}
	if res, err := idx.search(context.Background(), SearchQuery{Raw: "after-compact"}, 10); err != nil || len(res) != 1 {
		t.Fatalf("visible search = %+v, err=%v", res, err)
	}
	if res, err := idx.search(context.Background(), SearchQuery{Raw: "ignored.txt"}, 10); err != nil || len(res) != 0 {
		t.Fatalf("ignored search = %+v, err=%v", res, err)
	}
}
