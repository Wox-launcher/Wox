package main

import (
	"context"
	"wox/internal/localipc"

	"os"
	"path/filepath"
	"testing"
	"wox/util"
)

func writeMainTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareStartupSessionSkipsCleanupWhenInstanceRunning(t *testing.T) {
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	listener, err := localipc.Listen(root, "instance")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	received := make(chan []string, 1)
	go serveLaunches(listener, func(links []string) { received <- links })
	writeMainTestFile(t, filepath.Join(root, "privacy.json"), `{}`)
	dbPath := filepath.Join(root, "wox-user", "wox.db")
	writeMainTestFile(t, dbPath, "active-db")

	primary, err := prepareStartupSession(context.Background(), false)
	if err != nil {
		t.Fatalf("prepareStartupSession failed: %v", err)
	}
	if primary != nil {
		primary.Close()
		t.Fatal("duplicate listener")
	}
	if err := forwardLaunch([]string{"wox://toggle"}); err != nil {
		t.Fatal(err)
	}
	if links := <-received; len(links) != 1 || links[0] != "wox://toggle" {
		t.Fatal(links)
	}
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected active session file %s to remain untouched: %v", dbPath, err)
	}
}

func TestPrepareStartupSessionSupervisedVsUnsupervised(t *testing.T) {
	t.Run("supervised child preserves supervisor runtime", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv(util.TestWoxDataDirEnv, root)

		writeMainTestFile(t, filepath.Join(root, "privacy.json"), `{}`)
		writeMainTestFile(t, filepath.Join(root, "wox-user", "wox.db"), "stale")
		writeMainTestFile(t, filepath.Join(root, "log", "supervisor.log"), "sup")
		writeMainTestFile(t, filepath.Join(root, "log", "wox.log"), "wox")
		writeMainTestFile(t, filepath.Join(root, "supervisor", "task.json"), "{}")
		writeMainTestFile(t, filepath.Join(root, "diagnostics", "state.json"), "{}")

		primary, err := prepareStartupSession(context.Background(), true)
		if err != nil {
			t.Fatalf("prepareStartupSession(supervisedChild=true) failed: %v", err)
		}
		if primary == nil {
			t.Fatal("expected primary")
		}
		defer primary.Close()
		if _, err := os.Stat(filepath.Join(root, "wox-user")); !os.IsNotExist(err) {
			t.Fatalf("expected wox-user to be removed, err=%v", err)
		}
		if _, err := os.Stat(filepath.Join(root, "log", "wox.log")); !os.IsNotExist(err) {
			t.Fatalf("expected log/wox.log to be removed, err=%v", err)
		}
		for _, p := range []string{
			filepath.Join(root, "privacy.json"),
			filepath.Join(root, "log", "supervisor.log"),
			filepath.Join(root, "supervisor", "task.json"),
			filepath.Join(root, "diagnostics", "state.json"),
		} {
			if _, err := os.Stat(p); err != nil {
				t.Fatalf("expected %s to be preserved: %v", p, err)
			}
		}
	})

	t.Run("unsupervised startup removes all except privacy profile", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv(util.TestWoxDataDirEnv, root)

		writeMainTestFile(t, filepath.Join(root, "privacy.json"), `{}`)
		writeMainTestFile(t, filepath.Join(root, "wox-user", "wox.db"), "stale")
		writeMainTestFile(t, filepath.Join(root, "log", "supervisor.log"), "sup")
		writeMainTestFile(t, filepath.Join(root, "supervisor", "task.json"), "{}")
		writeMainTestFile(t, filepath.Join(root, "diagnostics", "state.json"), "{}")

		primary, err := prepareStartupSession(context.Background(), false)
		if err != nil {
			t.Fatalf("prepareStartupSession(supervisedChild=false) failed: %v", err)
		}
		if primary == nil {
			t.Fatal("expected primary")
		}
		defer primary.Close()
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "privacy.json" {
			t.Fatalf("expected only privacy.json, got %v", entries)
		}
	})
}
