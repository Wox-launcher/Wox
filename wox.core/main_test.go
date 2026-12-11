package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func TestGetExistingInstancePortDoesNotCreateDataDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nonexistent-wox-dir")
	t.Setenv(util.TestWoxDataDirEnv, root)

	if port := getExistingInstancePort(context.Background()); port != 0 {
		t.Fatalf("expected 0 when data directory does not exist, got %d", port)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("expected %s not to be created, stat err=%v", root, err)
	}
}

func TestPrepareStartupSessionSkipsCleanupWhenInstanceRunning(t *testing.T) {
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			_, _ = w.Write([]byte("pong"))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	parsedURL, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	writeMainTestFile(t, filepath.Join(root, "wox.lock"), parsedURL.Port())
	writeMainTestFile(t, filepath.Join(root, "privacy.json"), `{}`)
	dbPath := filepath.Join(root, "wox-user", "wox.db")
	writeMainTestFile(t, dbPath, "active-db")

	port, err := prepareStartupSession(context.Background(), false)
	if err != nil {
		t.Fatalf("prepareStartupSession failed: %v", err)
	}
	if port <= 0 {
		t.Fatalf("expected running port > 0, got %d", port)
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

		port, err := prepareStartupSession(context.Background(), true)
		if err != nil {
			t.Fatalf("prepareStartupSession(supervisedChild=true) failed: %v", err)
		}
		if port != 0 {
			t.Fatalf("expected port 0, got %d", port)
		}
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

		port, err := prepareStartupSession(context.Background(), false)
		if err != nil {
			t.Fatalf("prepareStartupSession(supervisedChild=false) failed: %v", err)
		}
		if port != 0 {
			t.Fatalf("expected port 0, got %d", port)
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "privacy.json" {
			t.Fatalf("expected only privacy.json, got %v", entries)
		}
	})
}

func TestGenerateControlToken(t *testing.T) {
	first, err := generateControlToken()
	if err != nil {
		t.Fatalf("generateControlToken: %v", err)
	}
	second, err := generateControlToken()
	if err != nil {
		t.Fatalf("generateControlToken second: %v", err)
	}
	if len(first) != 64 || len(second) != 64 {
		t.Fatalf("expected 64-char hex tokens, got %d and %d", len(first), len(second))
	}
	if first == second {
		t.Fatal("expected distinct tokens")
	}
}

func TestInstallLocalPluginPackageRejectsInvalidPath(t *testing.T) {
	dir := t.TempDir()
	txtFile := filepath.Join(dir, "not-a-plugin.txt")
	writeMainTestFile(t, txtFile, "hello")
	themeFile := filepath.Join(dir, "theme.wox-theme")
	writeMainTestFile(t, themeFile, "{}")

	for _, candidate := range []string{
		"",
		txtFile,
		themeFile,
		filepath.Join(dir, "missing.wox"),
		dir,
	} {
		if _, err := installLocalPluginPackage(context.Background(), candidate); err == nil {
			t.Fatalf("expected error for candidate %q, got nil", candidate)
		}
	}
}
