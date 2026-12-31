//go:build unix

package launcher

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wox/util/shell"
)

// Capture argv in a synthetic application, without using a desktop app or any personal settings.
func TestDefaultAppsTestButtons(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	exe := filepath.Join(dir, "Example Files")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$0.args\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	m := shell.FileManager{Path: exe, OpenArgs: "--open {wox:path}", RevealArgs: `--select="{wox:path}" {wox:parent} {wox:name}`}
	for _, op := range []shell.FileManagerAction{shell.OpenDirectory, shell.RevealItem} {
		if err := testManagerLaunch(ctx, m, op); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(3 * time.Second)
		var args []string
		for time.Now().Before(deadline) {
			data, _ := os.ReadFile(exe + ".args")
			if strings.HasSuffix(string(data), "\n") {
				args = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if op == shell.OpenDirectory {
			if len(args) != 2 || args[0] != "--open" || filepath.Base(args[1]) != "Example Folder" {
				t.Fatalf("open: %q", args)
			}
		} else if len(args) != 3 || args[0] != "--select="+filepath.Join(args[1], args[2]) || args[2] != "Example File.txt" {
			t.Fatalf("reveal: %q", args)
		}
		if err := os.Remove(exe + ".args"); err != nil {
			t.Fatal(err)
		}
	}
}
