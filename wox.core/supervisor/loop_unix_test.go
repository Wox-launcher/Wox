//go:build darwin || linux

package supervisor

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func handleUnixTestChildMode(mode string) bool {
	directory := os.Getenv(supervisorTestDirEnv)
	recordAttempt := func() {
		attemptPath := filepath.Join(directory, "launch-attempts")
		attempts, err := os.ReadFile(attemptPath)
		if err != nil && !os.IsNotExist(err) {
			os.Exit(8)
		}
		attempts = append(attempts, 'x')
		if err := os.WriteFile(attemptPath, attempts, 0644); err != nil {
			os.Exit(9)
		}
	}
	writeReady := func() {
		if err := os.WriteFile(filepath.Join(directory, "ready"), []byte(strconv.Itoa(os.Getpid())), 0644); err != nil {
			os.Exit(10)
		}
	}

	switch mode {
	case "graceful-shutdown", "crash-on-shutdown":
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGTERM)
		recordAttempt()
		writeReady()
		<-signals
		if mode == "crash-on-shutdown" {
			os.Exit(2)
		}
		os.Exit(0)
	case "hang-on-shutdown":
		SetDataDirectory(directory)
		GetManager().StartStackCapture(context.Background())
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGTERM)
		recordAttempt()
		writeReady()
		select {}
	case "sleep-default-sigterm":
		recordAttempt()
		writeReady()
		time.Sleep(30 * time.Second)
	case "crash-then-wait":
		recordAttempt()
		_ = os.WriteFile(filepath.Join(directory, "crashed"), []byte("1"), 0644)
		os.Exit(7)
	case "direct-sigterm-crash", "direct-sigterm-hang":
		SetDataDirectory(directory)
		if mode == "direct-sigterm-hang" {
			GetManager().StartStackCapture(context.Background())
		}
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGTERM)
		recordAttempt()
		writeReady()
		<-signals
		_ = NotifyShutdown()
		if mode == "direct-sigterm-crash" {
			os.Exit(2)
		}
		time.Sleep(30 * time.Second)
	case "delayed-exit-on-shutdown":
		signals := make(chan os.Signal, 2)
		signal.Notify(signals, syscall.SIGTERM, syscall.SIGUSR1)
		recordAttempt()
		writeReady()
		for sig := range signals {
			if sig == syscall.SIGTERM {
				break
			}
		}
		time.Sleep(250 * time.Millisecond)
		os.Exit(0)
	case "display-disconnect-with-task":
		SetDataDirectory(directory)
		if err := Submit(context.Background(), Task{Type: shutdownTestTask, RunAfter: RunAfterExit}); err != nil {
			os.Exit(8)
		}
		recordAttempt()
		_, _ = os.Stderr.WriteString("Gdk-Message: 18:12:36.661: Error reading events from display: 断开的管道\n")
		os.Exit(1)
	default:
		return false
	}
	return true
}

func waitForTestChildReady(t *testing.T, directory string) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(filepath.Join(directory, "ready"))
		if err == nil {
			pid, convErr := strconv.Atoi(strings.TrimSpace(string(data)))
			if convErr == nil && pid > 0 {
				return pid
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for child ready file in %s", directory)
	return 0
}

func TestSupervisorGracefulShutdownOnSIGTERM(t *testing.T) {
	directory := setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "graceful-shutdown")
	t.Setenv(supervisorTestDirEnv, directory)

	go func() {
		waitForTestChildReady(t, directory)
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()

	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("graceful shutdown returned code %d, want 0", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	if incidents := m.ListCrashIncidents(); len(incidents) != 0 {
		t.Fatalf("recorded %d crash incidents, want 0", len(incidents))
	}
	if state := m.LoadState(); !state.LastCleanExit {
		t.Fatalf("LastCleanExit = false, want true")
	}
	if reports, _ := filepath.Glob(filepath.Join(m.CrashReportsDirectory(), "*.zip")); len(reports) != 0 {
		t.Fatalf("exported crash reports %v, want none", reports)
	}
}

func TestSupervisorCapturesCrashDuringShutdownWithoutRestart(t *testing.T) {
	directory := setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "crash-on-shutdown")
	t.Setenv(supervisorTestDirEnv, directory)

	go func() {
		waitForTestChildReady(t, directory)
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()

	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 1 {
		t.Fatalf("shutdown crash returned code %d, want 1", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	incidents := m.ListCrashIncidents()
	if len(incidents) != 1 {
		t.Fatalf("recorded %d crash incidents, want 1", len(incidents))
	}
	if incidents[0].ExitCode != 2 || incidents[0].Reason != "" {
		t.Fatalf("unexpected incident = %+v", incidents[0])
	}
	if state := m.LoadState(); state.LastCleanExit {
		t.Fatalf("LastCleanExit = true, want false")
	}
	if _, err := os.Stat(incidents[0].ReportPath); err != nil {
		t.Fatalf("missing crash report zip %q: %v", incidents[0].ReportPath, err)
	}
}

func TestSupervisorCapturesStacksAndKillsOnShutdownTimeout(t *testing.T) {
	directory := setupSupervisorTest(t)
	previousGrace := shutdownGraceTimeout
	previousWindow := shutdownStackCaptureWindow
	shutdownGraceTimeout = 200 * time.Millisecond
	shutdownStackCaptureWindow = 1500 * time.Millisecond
	t.Cleanup(func() {
		shutdownGraceTimeout = previousGrace
		shutdownStackCaptureWindow = previousWindow
	})

	t.Setenv(supervisorTestModeEnv, "hang-on-shutdown")
	t.Setenv(supervisorTestDirEnv, directory)

	go func() {
		waitForTestChildReady(t, directory)
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()

	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 1 {
		t.Fatalf("shutdown timeout returned code %d, want 1", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	if state := m.LoadState(); state.LastCleanExit {
		t.Fatalf("LastCleanExit = true, want false")
	}
	incidents := m.ListCrashIncidents()
	if len(incidents) != 1 {
		t.Fatalf("recorded %d crash incidents, want 1", len(incidents))
	}
	incident := incidents[0]
	if incident.Reason != CrashReasonShutdownTimeout {
		t.Fatalf("incident.Reason = %q, want %q", incident.Reason, CrashReasonShutdownTimeout)
	}
	if incident.DumpPath == "" {
		t.Fatalf("incident.DumpPath is empty")
	}
	dumpBytes, err := os.ReadFile(incident.DumpPath)
	if err != nil || !strings.Contains(string(dumpBytes), "goroutine ") {
		t.Fatalf("invalid pre-kill stack dump %q: err=%v", incident.DumpPath, err)
	}

	archive, err := zip.OpenReader(incident.ReportPath)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()

	var sawDump, sawBreadcrumb bool
	expectedZipDump := filepath.ToSlash(filepath.Join("diagnostics", "dumps", filepath.Base(incident.DumpPath)))
	for _, f := range archive.File {
		if filepath.ToSlash(f.Name) == expectedZipDump {
			sawDump = true
		}
		if f.Name == "diagnostics/breadcrumbs.jsonl" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(body), "shutdown_timeout") {
				sawBreadcrumb = true
			}
		}
	}
	if !sawDump || !sawBreadcrumb {
		t.Fatalf("zip missing dump=%t or shutdown_timeout breadcrumb=%t", sawDump, sawBreadcrumb)
	}
}

func TestSupervisorDoesNotTreatDirectChildSIGTERMAsCrash(t *testing.T) {
	directory := setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "sleep-default-sigterm")
	t.Setenv(supervisorTestDirEnv, directory)

	go func() {
		pid := waitForTestChildReady(t, directory)
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}()

	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("direct child SIGTERM returned code %d, want 0", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	if incidents := m.ListCrashIncidents(); len(incidents) != 0 {
		t.Fatalf("recorded %d crash incidents, want 0", len(incidents))
	}
	if state := m.LoadState(); !state.LastCleanExit {
		t.Fatalf("LastCleanExit = false, want true")
	}
	if reports, _ := filepath.Glob(filepath.Join(m.CrashReportsDirectory(), "*.zip")); len(reports) != 0 {
		t.Fatalf("exported crash reports %v, want none", reports)
	}
}

func TestSupervisorAbortsRestartDelayOnShutdownSignal(t *testing.T) {
	directory := setupSupervisorTest(t)
	previousDelay := crashRestartDelay
	crashRestartDelay = 2 * time.Second
	t.Cleanup(func() { crashRestartDelay = previousDelay })

	t.Setenv(supervisorTestModeEnv, "crash-then-wait")
	t.Setenv(supervisorTestDirEnv, directory)

	m := GetManager()
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(filepath.Join(directory, "crashed")); err == nil {
				if data, readErr := os.ReadFile(m.BreadcrumbPath()); readErr == nil && strings.Contains(string(data), "crash_restart_scheduled") {
					_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("aborted restart delay returned code %d, want 0", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	if incidents := m.ListCrashIncidents(); len(incidents) != 1 {
		t.Fatalf("recorded %d crash incidents, want 1", len(incidents))
	}
}

func TestSupervisorCapturesCrashOnDirectChildSIGTERMWithoutRestart(t *testing.T) {
	directory := setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "direct-sigterm-crash")
	t.Setenv(supervisorTestDirEnv, directory)

	go func() {
		pid := waitForTestChildReady(t, directory)
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}()

	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 1 {
		t.Fatalf("direct child SIGTERM crash returned code %d, want 1", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	incidents := m.ListCrashIncidents()
	if len(incidents) != 1 {
		t.Fatalf("recorded %d crash incidents, want 1", len(incidents))
	}
	if incidents[0].ExitCode != 2 || incidents[0].Reason != "" {
		t.Fatalf("unexpected incident = %+v", incidents[0])
	}
	if state := m.LoadState(); state.LastCleanExit {
		t.Fatalf("LastCleanExit = true, want false")
	}
}

func TestSupervisorCapturesStacksAndKillsOnDirectChildSIGTERMTimeout(t *testing.T) {
	directory := setupSupervisorTest(t)
	previousGrace := shutdownGraceTimeout
	previousWindow := shutdownStackCaptureWindow
	shutdownGraceTimeout = 200 * time.Millisecond
	shutdownStackCaptureWindow = 1500 * time.Millisecond
	t.Cleanup(func() {
		shutdownGraceTimeout = previousGrace
		shutdownStackCaptureWindow = previousWindow
	})

	t.Setenv(supervisorTestModeEnv, "direct-sigterm-hang")
	t.Setenv(supervisorTestDirEnv, directory)

	go func() {
		pid := waitForTestChildReady(t, directory)
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}()

	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 1 {
		t.Fatalf("direct child SIGTERM timeout returned code %d, want 1", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	incidents := m.ListCrashIncidents()
	if len(incidents) != 1 {
		t.Fatalf("recorded %d crash incidents, want 1", len(incidents))
	}
	if incidents[0].Reason != CrashReasonShutdownTimeout || incidents[0].DumpPath == "" {
		t.Fatalf("unexpected incident = %+v", incidents[0])
	}
	if dumpBytes, err := os.ReadFile(incidents[0].DumpPath); err != nil || !strings.Contains(string(dumpBytes), "goroutine ") {
		t.Fatalf("invalid pre-kill stack dump %q: err=%v", incidents[0].DumpPath, err)
	}
	if state := m.LoadState(); state.LastCleanExit {
		t.Fatalf("LastCleanExit = true, want false")
	}
}

func TestSupervisorRetainsPendingTaskOnLinuxDisplayDisconnect(t *testing.T) {
	directory := setupSupervisorTest(t)
	previousGOOS := supervisorGOOS
	supervisorGOOS = "linux"
	t.Cleanup(func() { supervisorGOOS = previousGOOS })

	t.Setenv(supervisorTestModeEnv, "display-disconnect-with-task")
	t.Setenv(supervisorTestDirEnv, directory)

	m := GetManager()
	taskRan := false
	Register(shutdownTestTask, func(context.Context, json.RawMessage) error {
		taskRan = true
		return nil
	})

	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("display disconnect with pending task returned code %d, want 0", code)
	}
	if taskRan {
		t.Fatal("pending task ran after Linux display disconnect")
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	if incidents := m.ListCrashIncidents(); len(incidents) != 0 {
		t.Fatalf("recorded %d crash incidents, want 0", len(incidents))
	}
	if state := m.LoadState(); !state.LastCleanExit {
		t.Fatalf("LastCleanExit = false, want true")
	}
	if _, err := os.Stat(m.taskJournalPath()); err != nil {
		t.Fatalf("expected pending task journal to remain on disk: %v", err)
	}
}

func TestSupervisorDoesNotLaunchChildIfShutdownArrivesDuringTask(t *testing.T) {
	directory := setupSupervisorTest(t)
	m := GetManager()
	taskStarted := filepath.Join(directory, "task-started")
	taskCompleted := false
	Register("test-shutdown-during-task", func(context.Context, json.RawMessage) error {
		if err := os.WriteFile(taskStarted, []byte("1"), 0644); err != nil {
			return err
		}
		time.Sleep(150 * time.Millisecond)
		taskCompleted = true
		return nil
	})
	if err := m.acceptTask(Task{Type: "test-shutdown-during-task", RunAfter: RunAfterExit}); err != nil {
		t.Fatal(err)
	}

	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(taskStarted); err == nil {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("shutdown during task returned code %d, want 0", code)
	}
	if !taskCompleted {
		t.Fatal("in-flight task did not finish")
	}
	if state := m.LoadState(); state.ChildPid != 0 {
		t.Fatalf("started child pid %d despite shutdown during task", state.ChildPid)
	}
}

func TestSupervisorAllowsCleanExitDuringStackCaptureWindow(t *testing.T) {
	directory := setupSupervisorTest(t)
	previousGrace := shutdownGraceTimeout
	previousWindow := shutdownStackCaptureWindow
	shutdownGraceTimeout = 100 * time.Millisecond
	shutdownStackCaptureWindow = 2 * time.Second
	t.Cleanup(func() {
		shutdownGraceTimeout = previousGrace
		shutdownStackCaptureWindow = previousWindow
	})

	t.Setenv(supervisorTestModeEnv, "delayed-exit-on-shutdown")
	t.Setenv(supervisorTestDirEnv, directory)

	go func() {
		waitForTestChildReady(t, directory)
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()

	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("delayed clean exit during stack capture returned code %d, want 0", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	if incidents := m.ListCrashIncidents(); len(incidents) != 0 {
		t.Fatalf("recorded %d crash incidents, want 0", len(incidents))
	}
	if state := m.LoadState(); !state.LastCleanExit {
		t.Fatalf("LastCleanExit = false, want true")
	}
	if data, err := os.ReadFile(m.BreadcrumbPath()); err == nil && strings.Contains(string(data), "shutdown_timeout") {
		t.Fatalf("unexpected shutdown_timeout breadcrumb when child exited before force kill")
	}
}
