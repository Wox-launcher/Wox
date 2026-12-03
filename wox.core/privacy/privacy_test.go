package privacy

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"wox/supervisor"
	"wox/util"
)

const privacySupervisorTestDirEnv = "WOX_PRIVACY_SUPERVISOR_TEST_DIR"

func TestMain(m *testing.M) {
	if dir := os.Getenv(privacySupervisorTestDirEnv); dir != "" && supervisor.GetManager().IsChildArg(os.Args) {
		if err := os.Setenv(util.TestWoxDataDirEnv, dir); err != nil {
			os.Exit(2)
		}
		if err := PrepareAtStartupForSupervisedChild(); err != nil {
			os.Exit(3)
		}
		if _, err := os.Stat(filepath.Join(dir, "wox-user")); !os.IsNotExist(err) {
			os.Exit(4)
		}
		if _, err := os.Stat(filepath.Join(dir, "log", "wox.log")); !os.IsNotExist(err) {
			os.Exit(5)
		}
		if _, err := os.Stat(filepath.Join(dir, "log", "supervisor.log")); err != nil {
			os.Exit(6)
		}
		if _, err := os.Stat(filepath.Join(dir, "supervisor")); err != nil {
			os.Exit(7)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareAtStartupForSupervisedChildPreservesSupervisorRuntime(t *testing.T) {
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)

	writeTestFile(t, filepath.Join(root, profileFileName), `{}`)
	writeTestFile(t, filepath.Join(root, "wox-user", "wox.db"), "db")
	writeTestFile(t, filepath.Join(root, "cache", "item"), "cache")
	writeTestFile(t, filepath.Join(root, "wox.lock"), "12345")
	writeTestFile(t, filepath.Join(root, "log", "wox.log"), "wox log")
	writeTestFile(t, filepath.Join(root, "log", "crash.log"), "crash log")
	writeTestFile(t, filepath.Join(root, "log", "hosts", "python.log"), "host log")
	writeTestFile(t, filepath.Join(root, "supervisor", "control.sock-test"), "sock")
	writeTestFile(t, filepath.Join(root, "supervisor", "task.json"), "{}")
	writeTestFile(t, filepath.Join(root, "diagnostics", "state.json"), "{}")
	writeTestFile(t, filepath.Join(root, "diagnostics", "crashes", "reports", "r.zip"), "zip")

	supervisorLogPath := filepath.Join(root, "log", "supervisor.log")
	supervisorLogFile, err := os.OpenFile(supervisorLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if supervisorLogFile != nil {
			_ = supervisorLogFile.Close()
		}
	}()

	if err := PrepareAtStartupForSupervisedChild(); err != nil {
		t.Fatalf("PrepareAtStartupForSupervisedChild failed: %v", err)
	}

	preserved := []string{
		filepath.Join(root, profileFileName),
		supervisorLogPath,
		filepath.Join(root, "supervisor", "control.sock-test"),
		filepath.Join(root, "supervisor", "task.json"),
		filepath.Join(root, "diagnostics", "state.json"),
		filepath.Join(root, "diagnostics", "crashes", "reports", "r.zip"),
	}
	for _, p := range preserved {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s to be preserved: %v", p, err)
		}
	}

	removed := []string{
		filepath.Join(root, "wox-user"),
		filepath.Join(root, "cache"),
		filepath.Join(root, "wox.lock"),
		filepath.Join(root, "log", "wox.log"),
		filepath.Join(root, "log", "crash.log"),
		filepath.Join(root, "log", "hosts"),
	}
	for _, p := range removed {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be removed, stat err=%v", p, err)
		}
	}

	if err := supervisorLogFile.Close(); err != nil {
		t.Fatal(err)
	}
	supervisorLogFile = nil

	if err := PrepareAtStartup(); err != nil {
		t.Fatalf("PrepareAtStartup failed: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != profileFileName {
		t.Fatalf("expected only %s after full cleanup, got %v", profileFileName, entries)
	}
}

func TestPrepareAtStartupNoOpWhenPrivateModeDisabled(t *testing.T) {
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)

	files := []string{
		filepath.Join(root, "wox-user", "wox.db"),
		filepath.Join(root, "log", "supervisor.log"),
		filepath.Join(root, "log", "wox.log"),
	}
	for _, p := range files {
		writeTestFile(t, p, "keep")
	}

	if err := PrepareAtStartupForSupervisedChild(); err != nil {
		t.Fatalf("PrepareAtStartupForSupervisedChild failed: %v", err)
	}
	if err := PrepareAtStartup(); err != nil {
		t.Fatalf("PrepareAtStartup failed: %v", err)
	}

	for _, p := range files {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected %s to remain untouched when private mode disabled: %v", p, err)
		}
	}
}

func TestSupervisedChildStartupUnderRealSupervisor(t *testing.T) {
	var root string
	if runtime.GOOS == "windows" {
		root = t.TempDir()
	} else {
		var err error
		root, err = os.MkdirTemp("/tmp", "wox-privacy-sup-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = os.RemoveAll(root)
		})
	}

	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(privacySupervisorTestDirEnv, root)
	supervisor.SetDataDirectory(root)
	supervisor.SetControlAddress("")
	t.Cleanup(func() {
		supervisor.SetDataDirectory("")
		supervisor.SetControlAddress("")
	})

	writeTestFile(t, filepath.Join(root, profileFileName), `{}`)
	writeTestFile(t, filepath.Join(root, "wox-user", "wox.db"), "stale db")
	writeTestFile(t, filepath.Join(root, "log", "wox.log"), "stale log")

	if code := supervisor.GetManager().RunSupervisor(context.Background(), []string{os.Args[0], supervisor.ArgSupervisor}); code != 0 {
		t.Fatalf("RunSupervisor returned exit code %d, want 0", code)
	}

	if err := PrepareAtStartup(); err != nil {
		t.Fatalf("final PrepareAtStartup failed: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != profileFileName {
		t.Fatalf("expected only %s after final cleanup, got %v", profileFileName, entries)
	}
}
