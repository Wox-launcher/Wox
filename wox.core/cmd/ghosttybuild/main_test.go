package main

import (
	"path/filepath"
	"testing"
)

func TestTarExecutableForOS(t *testing.T) {
	wantDefault := filepath.Join(`C:\Windows`, "System32", "tar.exe")
	wantCustom := filepath.Join(`D:\Win`, "System32", "tar.exe")

	if got := tarExecutableForOS("windows", `D:\Win`, func(p string) bool { return p == wantCustom }); got != wantCustom {
		t.Fatalf("windows custom SystemRoot = %q, want %q", got, wantCustom)
	}
	if got := tarExecutableForOS("windows", "", func(p string) bool { return p == wantDefault }); got != wantDefault {
		t.Fatalf("windows empty SystemRoot = %q, want %q", got, wantDefault)
	}
	if got := tarExecutableForOS("windows", `C:\Windows`, func(string) bool { return false }); got != "tar" {
		t.Fatalf("windows missing System32 tar.exe = %q, want %q", got, "tar")
	}
	for _, goos := range []string{"darwin", "linux"} {
		if got := tarExecutableForOS(goos, `C:\Windows`, func(string) bool { return true }); got != "tar" {
			t.Fatalf("%s = %q, want %q", goos, got, "tar")
		}
	}
}
