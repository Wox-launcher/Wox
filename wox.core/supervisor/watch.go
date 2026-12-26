package supervisor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

var windowsDumpPathPattern = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`\.m?dmp(?:-\d+)?$`)
})

func isWindowsMinidumpPath(path string) bool {
	return windowsDumpPathPattern().MatchString(strings.ToLower(path))
}

const (
	crashLoopWindow             = 30 * time.Second
	maxConsecutiveCrashRestarts = 2
	childStderrTailMaxBytes     = 4096
)

var (
	crashRestartDelay = 500 * time.Millisecond
	supervisorGOOS    = runtime.GOOS
)

// CrashReason identifies why a supervised child exit was recorded as a crash.
type CrashReason string

const CrashReasonShutdownTimeout CrashReason = "shutdown_timeout"

// childExitDisposition classifies why a supervised Wox child exited so
// recording, crash capture, and restart decisions share one source of truth.
type childExitDisposition int

const (
	childExitClean childExitDisposition = iota
	childExitTerminated
	childExitDisplayDisconnected
	childExitDisplayUnavailable
	childExitShutdownTimeout
	childExitCrash
)

func (d childExitDisposition) String() string {
	switch d {
	case childExitClean:
		return "clean"
	case childExitTerminated:
		return "terminated"
	case childExitDisplayDisconnected:
		return "display_disconnected"
	case childExitDisplayUnavailable:
		return "display_unavailable"
	case childExitShutdownTimeout:
		return "shutdown_timeout"
	default:
		return "crash"
	}
}

func (d childExitDisposition) isCleanExit() bool {
	return d == childExitClean || d == childExitTerminated || d == childExitDisplayDisconnected
}

func (d childExitDisposition) shouldCaptureCrash() bool {
	return d == childExitCrash || d == childExitShutdownTimeout
}

func (d childExitDisposition) crashReason() CrashReason {
	if d == childExitShutdownTimeout {
		return CrashReasonShutdownTimeout
	}
	return ""
}

// stderrTailBuffer retains only the last childStderrTailMaxBytes of child stderr
// so exit classification can inspect fatal GDK/X11 messages without unbounded memory growth.
type stderrTailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *stderrTailBuffer) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(p) >= childStderrTailMaxBytes {
		if cap(b.buf) < childStderrTailMaxBytes {
			b.buf = make([]byte, childStderrTailMaxBytes)
		} else {
			b.buf = b.buf[:childStderrTailMaxBytes]
		}
		copy(b.buf, p[len(p)-childStderrTailMaxBytes:])
		return len(p), nil
	}

	total := len(b.buf) + len(p)
	if total <= childStderrTailMaxBytes {
		b.buf = append(b.buf, p...)
		return len(p), nil
	}

	overflow := total - childStderrTailMaxBytes
	kept := len(b.buf) - overflow
	copy(b.buf[:kept], b.buf[overflow:])
	b.buf = b.buf[:kept]
	b.buf = append(b.buf, p...)
	return len(p), nil
}

func (b *stderrTailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}

var preserveRestartArgs = []string{ArgDebugMode}

// PreserveArgOnRestart keeps a launch flag across crash restarts without
// replaying deeplinks or opened files. Callers register Wox-specific flags.
func PreserveArgOnRestart(arg string) {
	if arg == "" {
		return
	}
	for _, existing := range preserveRestartArgs {
		if existing == arg {
			return
		}
	}
	preserveRestartArgs = append(preserveRestartArgs, arg)
}

// supervisedChildArgs preserves registered flags after a crash without replaying file opens or deeplinks.
func supervisedChildArgs(args []string, firstLaunch bool) []string {
	childArgs := []string{ArgChild}
	if firstLaunch {
		return append(childArgs, forwardedProcessArgs(args)...)
	}
	for _, arg := range preserveRestartArgs {
		if hasArg(args, arg) {
			childArgs = append(childArgs, arg)
		}
	}
	return childArgs
}

func classifyChildExit(waitErr error, stderrTail string, shutdownTimedOut bool) childExitDisposition {
	exitCode, signalName := ResolveProcessExit(waitErr)
	return classifyChildExitStatus(supervisorGOOS, exitCode, signalName, stderrTail, shutdownTimedOut)
}

func classifyChildExitStatus(goos string, exitCode int, signalName string, stderrTail string, shutdownTimedOut bool) childExitDisposition {
	if shutdownTimedOut {
		return childExitShutdownTimeout
	}
	if exitCode == 0 && signalName == "" {
		return childExitClean
	}
	if isTerminationSignalForOS(goos, signalName) {
		return childExitTerminated
	}
	if goos != "linux" || exitCode != 1 || signalName != "" {
		return childExitCrash
	}

	var sawDisplayUnavailable bool
	for _, rawLine := range strings.Split(stderrTail, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if isLinuxDisplayDisconnectedLine(line) {
			return childExitDisplayDisconnected
		}
		if strings.Contains(line, "woxui: GTK could not connect to a Linux display") {
			sawDisplayUnavailable = true
		}
	}
	if sawDisplayUnavailable {
		return childExitDisplayUnavailable
	}
	return childExitCrash
}

func isTerminationSignalForOS(goos string, signalName string) bool {
	if goos != "linux" && goos != "darwin" {
		return false
	}
	return signalName == "terminated" || signalName == "interrupt" || signalName == "hangup"
}

func isLinuxDisplayDisconnectedLine(line string) bool {
	if strings.Contains(line, "Gdk-Message:") &&
		(strings.Contains(line, "Error reading events from display:") ||
			strings.Contains(line, "Error flushing display:") ||
			strings.Contains(line, "Lost connection to Wayland compositor.")) {
		return true
	}
	if strings.Contains(line, "Fatal IO error") && strings.Contains(line, "on X server") {
		return true
	}
	if strings.Contains(line, "XIO:") && strings.Contains(line, "fatal IO error") && strings.Contains(line, "on X server") {
		return true
	}
	if strings.Contains(line, "X connection to ") && strings.Contains(line, " broken") {
		return true
	}
	return false
}

type crashLogBaseline struct {
	crashLogOffset      int64
	supervisorLogOffset int64
}

func (m *Manager) captureCrashLogBaseline() crashLogBaseline {
	return crashLogBaseline{
		crashLogOffset:      fileSizeOrZero(filepath.Join(m.LogDirectory(), "crash.log")),
		supervisorLogOffset: fileSizeOrZero(m.SupervisorLogPath()),
	}
}

func fileSizeOrZero(path string) int64 {
	if info, err := os.Stat(path); err == nil {
		return info.Size()
	}
	return 0
}

// recordChildExit preserves crash evidence even when an accepted task will replace user data next.
func (m *Manager) recordChildExit(ctx context.Context, pid int, waitErr error, startedAt time.Time, stderrTail string, shutdownTimedOut bool, preCapturedDumpPath string, baseline crashLogBaseline) (time.Duration, childExitDisposition) {
	duration := time.Since(startedAt)
	durationMs := duration.Milliseconds()
	exitCode, _ := ResolveProcessExit(waitErr)
	disposition := classifyChildExit(waitErr, stderrTail, shutdownTimedOut)
	m.logf("child exited: pid=%d durationMs=%d exitCode=%d", pid, durationMs, exitCode)
	m.RecordSupervisorExit(ctx, pid, waitErr, durationMs, disposition.isCleanExit())
	if disposition.shouldCaptureCrash() {
		m.captureCrash(ctx, pid, waitErr, startedAt, durationMs, disposition.crashReason(), preCapturedDumpPath, baseline)
	}
	return duration, disposition
}

// captureCrash persists diagnostics before any replacement Wox process starts.
func (m *Manager) captureCrash(ctx context.Context, pid int, waitErr error, startedAt time.Time, durationMs int64, reason CrashReason, preCapturedDumpPath string, baseline crashLogBaseline) {
	dumpPath := preCapturedDumpPath
	if dumpPath == "" {
		dumpPath = m.waitForCrashArtifacts(pid, waitErr, startedAt)
	}
	exportPath, exportErr := m.exportCrashWithArtifact(ctx, dumpPath)
	if exportErr != nil {
		m.logf("crash report export failed: %T", exportErr)
		return
	}
	exitCode, signalName := ResolveProcessExit(waitErr)
	detectedAt := time.Now().UnixMilli()
	trace := m.extractCrashTrace(baseline, dumpPath)
	incident := CrashIncident{
		ID:         fmt.Sprintf("%d-%d", detectedAt, pid),
		DetectedAt: detectedAt,
		PID:        pid,
		ExitCode:   exitCode,
		Signal:     signalName,
		DurationMs: durationMs,
		ReportPath: exportPath,
		DumpPath:   dumpPath,
		Reason:     reason,
		Version:    currentVersion(),
		DebugMode:  DebugModeEnabled(),
		Trace:      trace,
	}
	if saveErr := m.SaveCrashIncident(incident); saveErr != nil {
		m.logf("failed to persist crash incident: %T", saveErr)
	}
	if dumpPath != "" {
		m.logf("crash dump captured")
	}
	if reason != "" {
		m.logf("crash report exported: reason=%s", reason)
	} else {
		m.logf("crash report exported")
	}
}

// extractCrashTrace derives a sanitized stack trace from the current run's log delta or crash artifact.
func (m *Manager) extractCrashTrace(baseline crashLogBaseline, dumpPath string) *CrashTrace {
	crashLogPath := filepath.Join(m.LogDirectory(), "crash.log")
	if delta := readCrashLogDelta(crashLogPath, baseline.crashLogOffset, maxCrashDeltaBytes); len(delta) > 0 {
		if trace := ParseGoCrashTrace(delta, CrashTraceSourceGoCrashLog); trace != nil {
			return trace
		}
	}
	if delta := readSupervisorLogCrashDelta(m.SupervisorLogPath(), baseline.supervisorLogOffset, maxCrashDeltaBytes); len(delta) > 0 {
		if trace := ParseGoCrashTrace(delta, CrashTraceSourceGoStderr); trace != nil {
			return trace
		}
	}
	if dumpPath != "" {
		lower := strings.ToLower(dumpPath)
		if strings.HasSuffix(lower, ".ips") {
			if data, err := os.ReadFile(dumpPath); err == nil {
				if trace := ParseMacOSIPSTrace(data); trace != nil {
					return trace
				}
			}
		} else if isWindowsMinidumpPath(dumpPath) {
			if trace := ParseWindowsMinidumpTrace(dumpPath); trace != nil {
				return trace
			}
		}
	}
	return nil
}

// nextCrashRestart resets the crash budget after a stable run and bounds startup crash loops.
func nextCrashRestart(duration time.Duration, consecutiveCrashes int) (int, bool) {
	if duration >= crashLoopWindow {
		consecutiveCrashes = 0
	}
	consecutiveCrashes++
	return consecutiveCrashes, consecutiveCrashes <= maxConsecutiveCrashRestarts
}
