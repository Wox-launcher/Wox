package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	supervisorTestModeEnv = "WOX_SUPERVISOR_TEST_MODE"
	supervisorTestDirEnv  = "WOX_SUPERVISOR_TEST_DIRECTORY"
	shutdownTestTask      = "test-shutdown-restore"
)

// TestMain lets the real supervisor launch this test binary as a Wox child.
func TestMain(m *testing.M) {
	mode := os.Getenv(supervisorTestModeEnv)
	if mode != "" && GetManager().IsChildArg(os.Args) {
		if mode == "crash-loop" {
			attemptPath := filepath.Join(os.Getenv(supervisorTestDirEnv), "launch-attempts")
			attempts, err := os.ReadFile(attemptPath)
			if err != nil && !os.IsNotExist(err) {
				os.Exit(8)
			}
			attempts = append(attempts, 'x')
			if err := os.WriteFile(attemptPath, attempts, 0644); err != nil {
				os.Exit(9)
			}
			// Exit cleanly after one extra launch so a broken restart budget
			// fails the test without leaving an unbounded supervisor behind.
			if len(attempts) <= maxConsecutiveCrashRestarts+1 {
				os.Exit(7)
			}
		}
		if mode == "crash-with-task" {
			directory := os.Getenv(supervisorTestDirEnv)
			SetDataDirectory(directory)
			if _, err := os.Stat(filepath.Join(directory, "task-submitted")); os.IsNotExist(err) {
				if err := Submit(context.Background(), Task{Type: shutdownTestTask, RunAfter: RunAfterExit}); err != nil {
					os.Exit(8)
				}
				if err := os.WriteFile(filepath.Join(directory, "task-submitted"), []byte("accepted"), 0644); err != nil {
					os.Exit(9)
				}
				os.Exit(7)
			}
			result, ok := TakeTaskResult()
			if !ok {
				os.Exit(10)
			}
			data, err := json.Marshal(result)
			if err != nil || os.WriteFile(filepath.Join(directory, "child-result.json"), data, 0644) != nil {
				os.Exit(11)
			}
		}
		if mode == "linux-display-disconnected" || mode == "linux-display-unavailable" || mode == "plain-exit-1" {
			attemptPath := filepath.Join(os.Getenv(supervisorTestDirEnv), "launch-attempts")
			attempts, err := os.ReadFile(attemptPath)
			if err != nil && !os.IsNotExist(err) {
				os.Exit(8)
			}
			attempts = append(attempts, 'x')
			if err := os.WriteFile(attemptPath, attempts, 0644); err != nil {
				os.Exit(9)
			}
			if len(attempts) > maxConsecutiveCrashRestarts+1 {
				if handleUnixTestChildMode(mode) {
					os.Exit(0)
				}
				os.Exit(0)
			}
			switch mode {
			case "linux-display-disconnected":
				_, _ = os.Stderr.WriteString("Gdk-Message: 18:12:36.661: Error reading events from display: 断开的管道\n")
			case "linux-display-unavailable":
				_, _ = os.Stderr.WriteString("woxui: GTK could not connect to a Linux display\n")
			default:
				_, _ = os.Stderr.WriteString("unexpected fatal error\n")
			}
			os.Exit(1)
		}
		if mode == "panic-once" || mode == "panic-system-once" || mode == "panic-multiline-once" {
			directory := os.Getenv(supervisorTestDirEnv)
			SetDataDirectory(directory)
			markerPath := filepath.Join(directory, "panicked-once")
			if _, err := os.Stat(markerPath); os.IsNotExist(err) {
				_ = os.WriteFile(markerPath, []byte("1"), 0644)
				m := GetManager()
				_ = m.EnsureDirectories()
				if crashFile, err := os.OpenFile(filepath.Join(m.LogDirectory(), "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600); err == nil {
					_ = debug.SetCrashOutput(crashFile, debug.CrashOptions{})
					_ = crashFile.Close()
				}
				switch mode {
				case "panic-system-once":
					debug.SetTraceback("system")
					panic("runtime error: customer token ABC123")
				case "panic-multiline-once":
					panic("bad\ngoroutine 9 [running]:\ncreated by /Users/alice/customer-token\nmain.go:123\n")
				default:
					panic("synthetic-private-panic-secret")
				}
			}
		}
		if handleUnixTestChildMode(mode) {
			os.Exit(0)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestSupervisorBoundsConsecutiveCrashes covers the process loop, where a
// shadowed counter previously bypassed the separately tested restart policy.
func TestSupervisorBoundsConsecutiveCrashes(t *testing.T) {
	directory := setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "crash-loop")
	t.Setenv(supervisorTestDirEnv, directory)
	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 1 {
		t.Fatalf("crash loop returned code %d, want restart limit failure", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != maxConsecutiveCrashRestarts+1 {
		t.Fatalf("child launches=%d error=%v, want %d", len(attempts), err, maxConsecutiveCrashRestarts+1)
	}
	if incidents := m.ListCrashIncidents(); len(incidents) != maxConsecutiveCrashRestarts+1 {
		t.Fatalf("retained %d crash incidents, want %d", len(incidents), maxConsecutiveCrashRestarts+1)
	}
}

func TestWaitForParentExitRejectsLiveParent(t *testing.T) {
	setupSupervisorTest(t)
	if err := GetManager().waitForParentExit(context.Background(), os.Getpid(), 0); err == nil {
		t.Fatal("live parent was treated as exited")
	}
}

func TestWaitForParentExitAcceptsExitedParent(t *testing.T) {
	setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "exit")
	cmd := exec.Command(os.Args[0], ArgChild)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if err := GetManager().waitForParentExit(context.Background(), cmd.Process.Pid, 0); err != nil {
		t.Fatalf("exited parent was rejected: %v", err)
	}
}

func TestSupervisorRetainsTaskWhenParentExitIsNotConfirmed(t *testing.T) {
	setupSupervisorTest(t)
	m := GetManager()
	ran := false
	Register("test-parent-wait", func(context.Context, json.RawMessage) error {
		ran = true
		return nil
	})
	if err := m.acceptTask(Task{Type: "test-parent-wait", RunAfter: RunAfterExit}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	args := []string{os.Args[0], ArgSupervisor, ArgWaitParent, strconv.Itoa(os.Getpid())}
	if code := m.RunSupervisor(ctx, args); code != 1 {
		t.Fatalf("unconfirmed parent exit returned code %d", code)
	}
	if ran || !m.hasPendingTask() {
		t.Fatalf("task ran=%t pending=%t", ran, m.hasPendingTask())
	}
	if _, err := os.Stat(m.taskJournalPath()); err != nil {
		t.Fatalf("accepted task journal was lost: %v", err)
	}
	if state := m.LoadState(); state.ChildPid != 0 {
		t.Fatalf("started a child while parent was running: %+v", state)
	}
}

func TestSupervisorCapturesShutdownCrashBeforeRunningTask(t *testing.T) {
	directory := setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "crash-with-task")
	t.Setenv(supervisorTestDirEnv, directory)
	m := GetManager()
	handlerSawCrash := false
	Register(shutdownTestTask, func(context.Context, json.RawMessage) error {
		incident, ok := m.LatestCrashIncident()
		if !ok || incident.ExitCode != 7 {
			return errors.New("shutdown crash was not captured before the task")
		}
		if _, err := os.Stat(incident.ReportPath); err != nil {
			return err
		}
		handlerSawCrash = true
		return os.WriteFile(filepath.Join(directory, "task-ran"), []byte("restored"), 0644)
	})
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("supervisor returned code %d", code)
	}
	if !handlerSawCrash {
		t.Fatal("task did not observe the shutdown crash report")
	}
	data, err := os.ReadFile(filepath.Join(directory, "child-result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var result TaskResult
	if err := json.Unmarshal(data, &result); err != nil || !result.OK || result.Type != shutdownTestTask {
		t.Fatalf("restarted child's task result = %+v, err=%v", result, err)
	}
	if _, ok := m.takeTaskResult(); ok {
		t.Fatal("restarted child did not consume the task result")
	}
	if _, err := os.Stat(m.taskJournalPath()); !os.IsNotExist(err) {
		t.Fatalf("completed task journal still exists: %v", err)
	}
}

func TestSupervisorStopsCleanlyOnLinuxDisplayDisconnect(t *testing.T) {
	directory := setupSupervisorTest(t)
	previousGOOS := supervisorGOOS
	supervisorGOOS = "linux"
	t.Cleanup(func() { supervisorGOOS = previousGOOS })

	t.Setenv(supervisorTestModeEnv, "linux-display-disconnected")
	t.Setenv(supervisorTestDirEnv, directory)
	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("display disconnect returned code %d, want 0", code)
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

func TestSupervisorStopsWithoutCrashOnLinuxDisplayUnavailable(t *testing.T) {
	directory := setupSupervisorTest(t)
	previousGOOS := supervisorGOOS
	supervisorGOOS = "linux"
	t.Cleanup(func() { supervisorGOOS = previousGOOS })

	t.Setenv(supervisorTestModeEnv, "linux-display-unavailable")
	t.Setenv(supervisorTestDirEnv, directory)
	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 1 {
		t.Fatalf("display unavailable returned code %d, want 1", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("child launches=%d error=%v, want 1", len(attempts), err)
	}
	if incidents := m.ListCrashIncidents(); len(incidents) != 0 {
		t.Fatalf("recorded %d crash incidents, want 0", len(incidents))
	}
	if state := m.LoadState(); state.LastCleanExit {
		t.Fatalf("LastCleanExit = true, want false")
	}
	if reports, _ := filepath.Glob(filepath.Join(m.CrashReportsDirectory(), "*.zip")); len(reports) != 0 {
		t.Fatalf("exported crash reports %v, want none", reports)
	}
}

func TestSupervisorStillTreatsPlainExitOneAsCrashOnLinux(t *testing.T) {
	directory := setupSupervisorTest(t)
	previousGOOS := supervisorGOOS
	supervisorGOOS = "linux"
	t.Cleanup(func() { supervisorGOOS = previousGOOS })

	t.Setenv(supervisorTestModeEnv, "plain-exit-1")
	t.Setenv(supervisorTestDirEnv, directory)
	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 1 {
		t.Fatalf("plain exit 1 returned code %d, want 1", code)
	}
	attempts, err := os.ReadFile(filepath.Join(directory, "launch-attempts"))
	if err != nil || len(attempts) != maxConsecutiveCrashRestarts+1 {
		t.Fatalf("child launches=%d error=%v, want %d", len(attempts), err, maxConsecutiveCrashRestarts+1)
	}
	if incidents := m.ListCrashIncidents(); len(incidents) != maxConsecutiveCrashRestarts+1 {
		t.Fatalf("retained %d crash incidents, want %d", len(incidents), maxConsecutiveCrashRestarts+1)
	}
}

func TestSupervisorCapturesSanitizedGoPanicTrace(t *testing.T) {
	directory := setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "panic-once")
	t.Setenv(supervisorTestDirEnv, directory)
	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("supervisor returned code %d, want 0 after restart", code)
	}
	incident, ok := m.LatestCrashIncident()
	if !ok {
		t.Fatal("expected recorded crash incident")
	}
	if incident.Trace == nil {
		t.Fatal("expected sanitized trace on crash incident")
	}
	if incident.Trace.Source != CrashTraceSourceGoCrashLog || incident.Trace.Kind != CrashTraceKindPanic {
		t.Fatalf("unexpected trace source/kind: %+v", incident.Trace)
	}
	if incident.Trace.Reason != "" || !incident.Trace.ReasonRedacted {
		t.Fatalf("unexpected trace reason=%q redacted=%t", incident.Trace.Reason, incident.Trace.ReasonRedacted)
	}
	if len(incident.Trace.Fingerprint) != 8 {
		t.Fatalf("expected 8-char fingerprint, got %q", incident.Trace.Fingerprint)
	}
	if len(incident.Trace.Goroutines) == 0 || len(incident.Trace.Goroutines[0].Frames) == 0 {
		t.Fatalf("expected captured stack frames, got %+v", incident.Trace)
	}
	preview := FormatCrashTracePreview(incident.Trace, 10, "REDACTED")
	if strings.Contains(preview, "synthetic-private-panic-secret") {
		t.Fatalf("panic secret leaked in trace preview:\n%s", preview)
	}
}

func TestSupervisorCapturesSanitizedSystemTracebackPanic(t *testing.T) {
	directory := setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "panic-system-once")
	t.Setenv(supervisorTestDirEnv, directory)
	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("supervisor returned code %d, want 0 after restart", code)
	}
	incident, ok := m.LatestCrashIncident()
	if !ok || incident.Trace == nil {
		t.Fatalf("expected crash incident with trace, got ok=%t incident=%+v", ok, incident)
	}
	if incident.Trace.Reason != "" || !incident.Trace.ReasonRedacted {
		t.Fatalf("forged runtime error leaked: reason=%q redacted=%t", incident.Trace.Reason, incident.Trace.ReasonRedacted)
	}
	if len(incident.Trace.Goroutines) == 0 || len(incident.Trace.Goroutines[0].Frames) == 0 {
		t.Fatalf("expected system traceback goroutines/frames, got %+v", incident.Trace)
	}
	if len(incident.Trace.Fingerprint) != 8 {
		t.Fatalf("expected 8-char fingerprint, got %q", incident.Trace.Fingerprint)
	}
	preview := FormatCrashTracePreview(incident.Trace, 10, "REDACTED")
	for _, forbidden := range []string{"customer", "ABC123"} {
		if strings.Contains(preview, forbidden) {
			t.Fatalf("forged panic leaked %q in preview:\n%s", forbidden, preview)
		}
	}
}

func TestSupervisorCapturesSanitizedMultilinePanic(t *testing.T) {
	directory := setupSupervisorTest(t)
	t.Setenv(supervisorTestModeEnv, "panic-multiline-once")
	t.Setenv(supervisorTestDirEnv, directory)
	m := GetManager()
	if code := m.RunSupervisor(context.Background(), []string{os.Args[0], ArgSupervisor}); code != 0 {
		t.Fatalf("supervisor returned code %d, want 0 after restart", code)
	}
	incident, ok := m.LatestCrashIncident()
	if !ok || incident.Trace == nil {
		t.Fatalf("expected crash incident with trace, got ok=%t incident=%+v", ok, incident)
	}
	if incident.Trace.Reason != "" || !incident.Trace.ReasonRedacted {
		t.Fatalf("expected redacted reason, got reason=%q redacted=%t", incident.Trace.Reason, incident.Trace.ReasonRedacted)
	}
	if len(incident.Trace.Goroutines) == 0 || incident.Trace.Goroutines[0].ID == 9 {
		t.Fatalf("forged goroutine 9 was captured: %+v", incident.Trace.Goroutines)
	}
	preview := FormatCrashTracePreview(incident.Trace, 10, "REDACTED")
	for _, forbidden := range []string{"alice", "customer-token", "main.go:123"} {
		if strings.Contains(preview, forbidden) {
			t.Fatalf("multiline panic leaked %q in preview:\n%s", forbidden, preview)
		}
	}
}
