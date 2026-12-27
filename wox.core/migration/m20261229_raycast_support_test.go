package migration

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestRaycastSupportMigration keeps edits, unknown paths and rollback copies intact.
func TestRaycastSupportMigration(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	for _, name := range []string{"cache-.json", "cache-6e73.json", "cache-custom.json", "nested/notes.txt"} {
		path := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func() {
		if err := copyRaycastSupport(context.Background(), src, dst); err != nil {
			t.Fatal(err)
		}
	}
	run()
	path := filepath.Join(dst, "nested/notes.txt")
	if data, err := os.ReadFile(path); err != nil || string(data) != "before" {
		t.Fatal("file missing")
	}
	if err := os.WriteFile(path, []byte("after"), 0600); err != nil {
		t.Fatal(err)
	}
	run()
	for name, want := range map[string]string{path: "after", filepath.Join(src, "nested/notes.txt"): "before", filepath.Join(dst, "cache-custom.json"): "before"} {
		if data, err := os.ReadFile(name); err != nil || string(data) != want {
			t.Fatal("file overwritten", name)
		}
	}
	for _, file := range []string{"cache-.json", "cache-6e73.json"} {
		if _, err := os.Stat(filepath.Join(dst, file)); !os.IsNotExist(err) {
			t.Fatal("cache copied")
		}
	}
}
