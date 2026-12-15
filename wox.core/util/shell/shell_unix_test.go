//go:build unix

package shell

import (
	"errors"
	"syscall"
	"testing"
	"time"
)

func TestRunDetachedReapsChildProcess(t *testing.T) {
	cmd, err := Run("/bin/sh", "-c", "exit 0")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if cmd == nil || cmd.Process == nil {
		t.Fatal("expected started process")
	}
	pid := cmd.Process.Pid
	reapCommand(cmd)

	// Unreaped zombies still respond to signal 0; once reaped, kill(pid, 0) fails with ESRCH.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("process %d was not reaped before deadline", pid)
}
