package supervisor

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const parentWaitTimeout = 10 * time.Second
const parentWaitWithTask = 30 * time.Second

var (
	shutdownGraceTimeout       = 5 * time.Second
	shutdownStackCaptureWindow = 1 * time.Second
)

// logStartup records the supervisor process itself, separate from the Wox child log.
func (m *Manager) logStartup() {
	m.logf("------------------------------")
	m.logf("supervisor starting: %s", currentVersion())
	m.logf("golang version: %s", strings.TrimPrefix(runtime.Version(), "go"))
	m.logf("data location initialized")
	m.logf("diagnostic debug mode: enabled=%t", DebugModeEnabled())
	m.logf("startup pid: %d", os.Getpid())
}

// StartSupervisorDetached launches a supervisor. Explicit child arguments replace the current launch arguments.
func (m *Manager) StartSupervisorDetached(ctx context.Context, waitParent bool, childArgs ...string) error {
	if err := m.EnsureDirectories(); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{ArgSupervisor}
	if waitParent {
		args = append(args, ArgWaitParent, strconv.Itoa(os.Getpid()))
	}
	if len(childArgs) == 0 {
		childArgs = forwardedProcessArgs(os.Args)
	}
	args = append(args, childArgs...)
	cmd := exec.Command(executable, args...)
	address := newControlAddress()
	// The new supervisor and all its Wox children inherit their own endpoint;
	// an older supervisor may still be serving while this process shuts down.
	cmd.Env = supervisorLaunchEnv(os.Environ(), address)
	cmd.Dir = executableDirectory(executable)
	hideWindow(cmd)
	logFile, openErr := os.OpenFile(m.SupervisorLogPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if openErr == nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		return err
	}
	if logFile != nil {
		_ = logFile.Close()
	}
	SetControlAddress(address)
	m.AppendBreadcrumb(ctx, "supervisor_started", map[string]any{"pid": cmd.Process.Pid, "waitParent": waitParent})
	return nil
}

// RunSupervisor watches Wox until it exits cleanly, restarting it after a crash
// and running any task that was accepted for the gap between processes.
func (m *Manager) RunSupervisor(ctx context.Context, args []string) int {
	configureSupervisorRuntime()
	if err := m.EnsureDirectories(); err != nil {
		return 1
	}
	trimSupervisorLogIfOversized(m.SupervisorLogPath())
	logFile, err := os.OpenFile(m.SupervisorLogPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return 1
	}
	defer logFile.Close()
	m.logStartup()

	m.loadTaskJournal()
	listener, err := listenControl()
	if err != nil {
		m.logf("control listen: %T", err)
		return 1
	}
	// Close synchronously before main calls os.Exit, including removal of our Unix socket.
	defer listener.Close()
	signalCtx, stopSignals := watchShutdownSignals(ctx)
	defer stopSignals()
	shutdownCtx, triggerShutdown := context.WithCancel(signalCtx)
	defer triggerShutdown()
	var childNotifiedShutdown atomic.Bool

	controlCtx, stopControl := context.WithCancel(ctx)
	defer stopControl()
	go m.serveControlWithShutdown(controlCtx, listener, func() {
		childNotifiedShutdown.Store(true)
		triggerShutdown()
	})

	waitParentPid := parseWaitParentPid(args)
	if waitParentPid > 0 {
		timeout := parentWaitTimeout
		if m.hasPendingTask() {
			timeout = parentWaitWithTask
		}
		if err := m.waitForParentExit(shutdownCtx, waitParentPid, timeout); err != nil {
			if shutdownCtx.Err() != nil && ctx.Err() == nil {
				m.logf("supervisor received shutdown signal while waiting for parent exit")
				return 0
			}
			m.logf("parent exit not confirmed; leaving accepted task queued: %T", err)
			return 1
		}
	}

	executable, err := os.Executable()
	if err != nil {
		m.logf("failed to resolve executable: %T", err)
		return 1
	}

	consecutiveCrashes := 0
	for firstLaunch := true; ; firstLaunch = false {
		if shutdownCtx.Err() != nil {
			return 0
		}
		ranTask := m.runPendingTask(ctx)
		if shutdownCtx.Err() != nil {
			m.logf("supervisor received shutdown signal during task execution; supervisor will stop")
			return 0
		}
		childArgs := supervisedChildArgs(args, firstLaunch && !ranTask)
		baseline := m.captureCrashLogBaseline()
		cmd, stderrTail, startedAt, startErr := m.startSupervisedChild(ctx, logFile, executable, childArgs)
		if startErr != nil {
			return 1
		}
		releaseSupervisorMemory()

		stopWatch := m.watchUI(ctx, cmd.Process.Pid)
		waitErr, shutdownRequested, shutdownTimedOut, preKillDumpPath := m.waitForSupervisedChild(ctx, shutdownCtx, &childNotifiedShutdown, cmd)
		stopWatch()
		duration, disposition := m.recordChildExit(ctx, cmd.Process.Pid, waitErr, startedAt, stderrTail.String(), shutdownTimedOut, preKillDumpPath, baseline)
		switch disposition {
		case childExitTerminated:
			m.logf("child exited due to termination signal; supervisor will stop")
			return 0
		case childExitDisplayDisconnected:
			m.logf("Linux display connection closed; supervisor will stop")
			return 0
		case childExitDisplayUnavailable:
			m.logf("Linux display unavailable; supervisor will stop")
			return 1
		case childExitShutdownTimeout:
			m.logf("child shutdown timed out; supervisor will stop")
			return 1
		}
		if shutdownRequested {
			if disposition == childExitClean {
				return 0
			}
			m.logf("child crashed during shutdown; supervisor will stop")
			return 1
		}
		if m.hasPendingTask() {
			m.logf("child exited with a pending task")
			continue
		}
		if disposition == childExitClean {
			return 0
		}

		// Update the budget across iterations instead of shadowing it and
		// repeatedly replacing the first crash's evidence with new reports.
		var restart bool
		consecutiveCrashes, restart = nextCrashRestart(duration, consecutiveCrashes)
		if !restart {
			m.logf("crash restart limit reached; supervisor will stop")
			m.AppendBreadcrumb(ctx, "crash_restart_limit_reached", map[string]any{"consecutiveCrashes": consecutiveCrashes})
			return 1
		}
		m.logf("restarting Wox after crash: attempt=%d delayMs=%d", consecutiveCrashes, crashRestartDelay.Milliseconds())
		m.AppendBreadcrumb(ctx, "crash_restart_scheduled", map[string]any{"attempt": consecutiveCrashes, "delayMs": crashRestartDelay.Milliseconds()})
		timer := time.NewTimer(crashRestartDelay)
		select {
		case <-shutdownCtx.Done():
			timer.Stop()
			m.logf("supervisor received shutdown signal during restart delay; supervisor will stop")
			return 0
		case <-timer.C:
		}
	}
}

// waitForSupervisedChild forwards shutdown signals to the child and captures
// goroutine stacks before force-killing a stalled shutdown.
func (m *Manager) waitForSupervisedChild(ctx context.Context, shutdownCtx context.Context, childNotifiedShutdown *atomic.Bool, cmd *exec.Cmd) (error, bool, bool, string) {
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	select {
	case err := <-waitDone:
		return err, shutdownCtx.Err() != nil, false, ""
	case <-shutdownCtx.Done():
	}

	pid := cmd.Process.Pid
	if childNotifiedShutdown.Load() {
		m.logf("child reported shutdown; waiting for exit: pid=%d timeoutMs=%d", pid, shutdownGraceTimeout.Milliseconds())
	} else {
		m.logf("supervisor received shutdown signal; stopping child: pid=%d timeoutMs=%d", pid, shutdownGraceTimeout.Milliseconds())
		_ = signalChildTerminate(pid)
	}

	graceTimer := time.NewTimer(shutdownGraceTimeout)
	defer graceTimer.Stop()
	select {
	case err := <-waitDone:
		return err, true, false, ""
	case <-graceTimer.C:
	}

	m.logf("child shutdown exceeded grace period; capturing goroutine stacks before force kill: pid=%d timeoutMs=%d", pid, shutdownGraceTimeout.Milliseconds())
	dumpPath, exitedErr, exited := m.captureChildStacksBeforeKill(pid, waitDone)
	if exited {
		m.logf("child exited before force kill: pid=%d", pid)
		return exitedErr, true, false, dumpPath
	}

	m.AppendBreadcrumb(ctx, "shutdown_timeout", map[string]any{"pid": pid, "timeoutMs": shutdownGraceTimeout.Milliseconds()})
	m.logf("forcing child termination after shutdown timeout: pid=%d", pid)
	_ = signalChildKill(pid)
	err := <-waitDone
	return err, true, true, dumpPath
}

func (m *Manager) captureChildStacksBeforeKill(pid int, waitDone <-chan error) (string, error, bool) {
	existing := m.listPidStackDumps(pid)
	if !m.requestChildStackSnapshot(pid) {
		return "", nil, false
	}

	deadline := time.NewTimer(shutdownStackCaptureWindow)
	defer deadline.Stop()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case err := <-waitDone:
			return "", err, true
		case <-deadline.C:
			return "", nil, false
		case <-ticker.C:
			for path := range m.listPidStackDumps(pid) {
				if _, seen := existing[path]; !seen {
					m.logf("captured pre-kill goroutine stacks: pid=%d", pid)
					return path, nil, false
				}
			}
		}
	}
}

func (m *Manager) startSupervisedChild(ctx context.Context, logFile io.Writer, executable string, childArgs []string) (*exec.Cmd, *stderrTailBuffer, time.Time, error) {
	stderrTail := &stderrTailBuffer{}
	cmd := exec.Command(executable, childArgs...)
	cmd.Env = os.Environ()
	cmd.Dir = executableDirectory(executable)
	cmd.Stdout = io.MultiWriter(logFile)
	cmd.Stderr = io.MultiWriter(logFile, stderrTail)
	hideWindow(cmd)
	startedAt := time.Now()
	m.logf("starting child: argumentCount=%d", len(childArgs))
	if err := cmd.Start(); err != nil {
		m.logf("failed to start child: %T", err)
		return nil, stderrTail, startedAt, err
	}
	m.AppendBreadcrumb(ctx, "supervisor_child_started", map[string]any{"pid": cmd.Process.Pid})
	return cmd, stderrTail, startedAt, nil
}

// waitForParentExit confirms that the launching Wox released its files before any task or child starts.
func (m *Manager) waitForParentExit(ctx context.Context, parentPid int, timeout time.Duration) error {
	waitStartedAt := time.Now()
	m.logf("waiting for the Wox process that launched the supervisor to exit before starting the supervised instance: pid=%d", parentPid)
	deadline := time.Now().Add(timeout)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if m.hasPendingTask() && timeout < parentWaitWithTask {
			deadline = waitStartedAt.Add(parentWaitWithTask)
			timeout = parentWaitWithTask
		}
		if !IsProcessRunning(parentPid) {
			m.logf("launching Wox has exited, starting the supervised instance: pid=%d durationMs=%d", parentPid, time.Since(waitStartedAt).Milliseconds())
			return nil
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return fmt.Errorf("launching Wox is still running after %s: pid=%d", timeout, parentPid)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(200*time.Millisecond, remaining)):
		}
	}
}

func parseWaitParentPid(args []string) int {
	for i, arg := range args {
		if arg == ArgWaitParent && i+1 < len(args) {
			pid, _ := strconv.Atoi(args[i+1])
			return pid
		}
	}
	return 0
}

func forwardedProcessArgs(args []string) []string {
	forwarded := make([]string, 0, len(args))
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case ArgSupervisor, ArgChild:
			continue
		case ArgWaitParent:
			i++
			continue
		default:
			forwarded = append(forwarded, args[i])
		}
	}
	return forwarded
}

const supervisorLogMaxBytes = 5 * 1024 * 1024

func trimSupervisorLogIfOversized(path string) {
	if info, err := os.Stat(path); err == nil && info.Size() > supervisorLogMaxBytes {
		_ = os.Truncate(path, 0)
	}
}

func executableDirectory(executable string) string {
	if executable == "" {
		return ""
	}
	if info, err := os.Stat(executable); err == nil && !info.IsDir() {
		return filepath.Dir(executable)
	}
	return ""
}
