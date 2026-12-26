//go:build !windows && !darwin

package automationdriver

import (
	"os/exec"
	"slices"
	"syscall"
	"time"
)

// Let the supervisor reap the launcher before the next package starts with
// the same instance socket. Killing the group only waits for the group leader.
func terminateProcess(command *exec.Cmd) error {
	if command != nil && command.Process != nil && slices.Contains(command.Args, "--supervisor") {
		if err := command.Process.Signal(syscall.SIGTERM); err == nil {
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				if command.Process.Signal(syscall.Signal(0)) != nil {
					break
				}
				time.Sleep(25 * time.Millisecond)
			}
		}
	}
	return killProcessGroup(command)
}
