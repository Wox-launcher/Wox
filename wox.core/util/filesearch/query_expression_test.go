package filesearch

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"wox/util/filesearch/column"
)

// A real snapshot exercises both the posted names and their live child edges.
func expressionFixture(t testing.TB, outside int) (column.View, string) {
	t.Helper()
	root := t.TempDir()
	builder := column.NewBuilder(root, 1)
	add := func(r column.Record) {
		t.Helper()
		if err := builder.Add(r); err != nil {
			t.Fatal(err)
		}
	}
	add(column.Record{ID: 2, ParentID: 1, Name: "Work Files", Flags: column.Directory})
	add(column.Record{ID: 3, ParentID: 2, Name: "sub", Flags: column.Directory})
	add(column.Record{ID: 4, ParentID: 1, Name: "Work Files Backup", Flags: column.Directory})
	add(column.Record{ID: 5, ParentID: 2, Name: "report1.PDF", Flags: column.SizeKnown | column.ModifiedKnown, Size: 2 << 20, Modified: time.Now().UnixMilli()})
	add(column.Record{ID: 6, ParentID: 3, Name: "report2.pdf"})
	add(column.Record{ID: 7, ParentID: 4, Name: "report2.pdf"})
	add(column.Record{ID: 8, ParentID: 3, Name: "draft.go"})
	for i := range outside {
		id := uint64(10 + i*2)
		add(column.Record{ID: id, ParentID: 4, Name: fmt.Sprintf("dir%d", i), Flags: column.Directory})
		add(column.Record{ID: id + 1, ParentID: id, Name: "report2.pdf"})
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return column.View{Base: base}, filepath.Join(root, "Work Files")
}

// TestSearchExpressionScope checks hard boundaries, filters without terms,
// and a hotkey whose trailing space was stripped by the settings editor.
func TestSearchExpressionScope(t *testing.T) {
	v, scope := expressionFixture(t, 150)
	prefix := `in:"` + scope + `"`
	for _, tc := range []struct {
		raw  string
		want []string
	}{
		{prefix, []string{"sub", "report1.PDF", "report2.pdf", "draft.go"}},
		{prefix + "report", []string{"report1.PDF", "report2.pdf"}},
		{`parent:"` + scope + `" report`, []string{"report1.PDF"}},
		{prefix + " ext:go,pdf !draft", []string{"report1.PDF", "report2.pdf"}},
		{prefix + " size:1mb..3mb dm:today", []string{"report1.PDF"}},
		{prefix + " size:<1mb", nil},
		{prefix + " report?.pdf !sub/", []string{"report1.PDF"}},
		{prefix + " file: !*.pdf", []string{"draft.go"}},
		{prefix + " folder:", []string{"sub"}},
		{prefix + " folder: file:", nil},
		{prefix + " regex:^report[12] ext:pdf | ^draft.go$", []string{"draft.go", "report1.PDF", "report2.pdf"}},
		{prefix + " ^report1 | .pdf$", []string{"report1.PDF", "report2.pdf"}},
		{prefix + " report1 *.pdf", []string{"report1.PDF"}},
		{prefix + " *.pdf", []string{"report1.PDF", "report2.pdf"}},
		{prefix + ` "report2"`, []string{"report2.pdf"}},
	} {
		q, err := ParseSearchQuery(tc.raw, false, AnyEntry)
		if err != nil {
			t.Fatal(tc.raw, err)
		}
		hits, err := searchColumnView(t.Context(), v, q, 100)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, hit := range hits {
			if !pathWithinScope(scope, hit.Path) {
				t.Fatalf("outside scope: %s", hit.Path)
			}
			got = append(got, hit.Name)
		}
		slices.Sort(got)
		slices.Sort(tc.want)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s got %q want %q", tc.raw, got, tc.want)
		}
	}
	q, _ := ParseSearchQuery(prefix+" report2", false, AnyEntry)
	hits, err := searchColumnView(t.Context(), v, q, 1)
	if err != nil || len(hits) != 1 || hits[0].Path != filepath.Join(scope, "sub", "report2.pdf") {
		t.Fatalf("limit: %+v %v", hits, err)
	}
	if toggle, ok := q.ToggleScope(); !ok || toggle != `parent:"`+scope+`" report2` {
		t.Fatal(toggle)
	}
}

// Live changes must apply to the scope lookup and to its descendants.
func TestSearchExpressionOverlay(t *testing.T) {
	v, scope := expressionFixture(t, 0)
	v.Delta = map[uint64]column.Change{
		3: {Record: column.Record{ID: 3, ParentID: 4, Name: "moved", Flags: column.Directory}},
		5: {Record: column.Record{ID: 5}, Deleted: true},
		9: {Record: column.Record{ID: 9, ParentID: 2, Name: "new.pdf"}},
	}
	q, _ := ParseSearchQuery(`in:"`+scope+`"`, false, AnyEntry)
	hits, err := searchColumnView(t.Context(), v, q, 5)
	if err != nil || len(hits) != 1 || hits[0].Name != "new.pdf" {
		t.Fatalf("live rows: %+v %v", hits, err)
	}
	old, _ := ParseSearchQuery(`in:"`+filepath.Join(scope, "sub")+`"`, false, AnyEntry)
	if _, err := searchColumnView(t.Context(), v, old, 5); !errors.Is(err, ErrScopeNotIndexed) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := searchColumnView(ctx, v, q, 5); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Syntax is opt-in and malformed filters never broaden the search.
func TestSearchExpressionSyntax(t *testing.T) {
	for _, raw := range []string{`in:`, `in:"/unfinished`, "parent:relative", "size:bad", "dm:2026-02-30", "ext:", "regex:[", "a |", "| a", "in:~ parent:~"} {
		if _, err := ParseSearchQuery(raw, false, AnyEntry); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, raw := range []string{"ordinary terms", `"ext:go"`, `"!word"`, `C:\My Files\`, "unknown:name", "*.pdf"} {
		if q, err := ParseSearchQuery(raw, false, AnyEntry); err != nil || q.HasFilters() || q.Raw != raw {
			t.Errorf("changed %q", raw)
		}
	}
}

// Higher-ranked sibling and nested hits cannot consume a direct search's limit.
func TestSearchExpressionContent(t *testing.T) {
	db := newTestContentSearchDB(t)
	defer db.Close()
	scope := filepath.Join(t.TempDir(), "work_%")
	wanted := filepath.Join(scope, "target.txt")
	for _, path := range []string{filepath.Join(scope+"x", "other.txt"), filepath.Join(scope, "sub", "other.txt"), filepath.Join(scope, "other.md"), wanted} {
		if _, err := db.IndexContent(t.Context(), path, 10, 100, "txt", "needle"); err != nil {
			t.Fatal(err)
		}
	}
	q, err := ParseSearchQuery(`parent:"`+scope+`" ext:txt size:>50 needle`, false, AnyEntry)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := db.searchContentQuery(t.Context(), q, 1)
	if err != nil || len(hits) != 1 || hits[0].Path != wanted {
		t.Fatalf("%+v %v", hits, err)
	}
}

// Compare global postings and small subtrees with many duplicate names.
func BenchmarkSearchExpression(b *testing.B) {
	v, scope := expressionFixture(b, 10000)
	v = v.PrepareQueryView()
	for _, tc := range []struct{ name, raw string }{
		{"plain", "report2"}, {"subtree", `in:"` + scope + `" report2`}, {"extension", "ext:pdf report2"}, {"whole", `in:"` + v.Base.Root + `" report2`},
	} {
		raw := tc.raw
		q, err := ParseSearchQuery(raw, false, AnyEntry)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := searchColumnView(b.Context(), v, q, 100); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Filter eligibility must be checked again when expanding a retained name
// into individual paths. Only the longer path has qualifying metadata.
func TestSearchExpressionPostings(t *testing.T) {
	v, _ := expressionFixture(t, 0)
	for _, tc := range []struct {
		raw   string
		kind  EntryKind
		count int
	}{
		{"ext:pdf", AnyEntry, 3},
		{"report ext:pdf", AnyEntry, 3},
		{"dm:today", AnyEntry, 1},
		{"size:>=2mb", AnyEntry, 1},
		{"file:", AnyEntry, 4},
		{"folder:", AnyEntry, 3},
		{"report", FoldersOnly, 0},
		{"report", FilesOnly, 3},
		{"^report", AnyEntry, 3},
		{"!report file:", AnyEntry, 1},
		{"report?.pdf", AnyEntry, 3},
	} {
		q, err := ParseSearchQuery(tc.raw, false, tc.kind)
		if err != nil {
			t.Fatal(err)
		}
		hits, err := searchColumnView(t.Context(), v, q, 10)
		if err != nil || len(hits) != tc.count {
			t.Errorf("%q: got %+v err=%v want %d", tc.raw, hits, err, tc.count)
		}
	}
	builder := column.NewBuilder(t.TempDir(), 1)
	for _, r := range []column.Record{
		{ID: 2, ParentID: 1, Name: "nested", Flags: column.Directory},
		{ID: 3, ParentID: 1, Name: "report.pdf", Flags: column.SizeKnown, Size: 1},
		{ID: 4, ParentID: 2, Name: "report.pdf", Flags: column.SizeKnown, Size: 1024},
	} {
		if err := builder.Add(r); err != nil {
			t.Fatal(err)
		}
	}
	base, err := builder.Finish()
	if err != nil {
		t.Fatal(err)
	}
	q, _ := ParseSearchQuery("report size:>10", false, AnyEntry)
	hits, err := searchColumnView(t.Context(), column.View{Base: base}, q, 1)
	if err != nil || len(hits) != 1 || hits[0].Size != 1024 {
		t.Fatalf("same-name metadata: %+v %v", hits, err)
	}
}

// Simulate overlapping roots plus an unrelated shard. The same path should
// survive once, and one missing scope must not cancel a successful shard.
func TestSearchExpressionShards(t *testing.T) {
	ctx := t.Context()
	index := newDirectoryIndex(t.TempDir())
	defer index.close()
	root := t.TempDir()
	scope := filepath.Join(root, "work")
	target := filepath.Join(scope, "项目报告.txt")
	for _, shard := range []RootRecord{{ID: "outer", Path: root}, {ID: "inner", Path: scope}, {ID: "other", Path: root + "-other"}} {
		if err := index.attach(shard); err != nil {
			t.Fatal(err)
		}
		path := target
		if shard.ID == "other" {
			path = filepath.Join(shard.Path, "项目报告.txt")
		}
		err := index.replaceRoot(ctx, shard, func(yield func(SubtreeSnapshotBatch) error) error {
			return yield(SubtreeSnapshotBatch{RootID: shard.ID, ScopePath: shard.Path, Entries: []EntryRecord{{RootID: shard.ID, Path: path, Size: 100, Mtime: 1000}}})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	q, err := ParseSearchQuery(`in:"`+scope+`" xm`, false, AnyEntry)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := index.search(ctx, q, 10)
	if err != nil || len(hits) != 1 || hits[0].Path != target {
		t.Fatalf("%+v %v", hits, err)
	}
	missing, _ := ParseSearchQuery(`in:"`+scope+`-missing"`, false, AnyEntry)
	if _, err = index.search(ctx, missing, 10); !errors.Is(err, ErrScopeNotIndexed) {
		t.Fatal(err)
	}
}
