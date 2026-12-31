package shell

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestManagerArguments(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "A folder")
	name := "报告 & {wox:parent}.txt"
	path := filepath.Join(parent, name)
	for _, tc := range []struct {
		template string
		want     []string
	}{
		{"", []string{path}},
		{`/select="{wox:path}"`, []string{"/select=" + path}},
		{`--folder {wox:parent} --select '{wox:name}' ""`, []string{"--folder", parent, "--select", name, ""}},
	} {
		got, err := managerArguments(tc.template, path)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%q = %q, %v, want %q", tc.template, got, err, tc.want)
		}
	}
	if _, err := managerArguments(`"invalid`, path); err == nil {
		t.Fatal("unclosed quote accepted")
	}
}

// Avoid invoking the real desktop handler while exercising dispatch and the failure notification.
func TestFileManagerFallback(t *testing.T) {
	old := managerHooks.Load()
	t.Cleanup(func() { managerHooks.Store(old) })
	dir := t.TempDir()
	file := filepath.Join(dir, "example.txt")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	config := FileManager{Path: filepath.Join(dir, "missing")}
	failures := 0
	SetFileManagerProvider(func() FileManager { return config }, func(error) { failures++ })
	if tryFileManager(dir, OpenDirectory) || failures != 0 {
		t.Fatal("system default must bypass the custom manager")
	}
	config.Custom = true
	if tryFileManager(file, OpenDirectory) || failures != 0 {
		t.Fatal("ordinary files must retain their associations")
	}
	if tryFileManager(file, RevealItem) || tryFileManager(dir, OpenDirectory) || tryFileManager(dir, RevealItem) || failures != 3 {
		t.Fatalf("expected three fallbacks, got %d", failures)
	}
}
