//go:build darwin || linux

package host

import (
	"os/exec"
	"syscall"
	"wox/util/processmemory"
)

// startHostGroup gives helpers the host's process group. Detached applications get their own.
func startHostGroup(cmd *exec.Cmd) (*processGroup, error) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := cmd.Process.Pid
	return &processGroup{waitForExit: func() bool { return waitGroupLeader(pid) }, stop: func() { _ = syscall.Kill(-pid, syscall.SIGKILL) }, members: func() ([]processmemory.DescendantProcess, error) { return processmemory.ProcessGroupMembers(pid) }}, nil
}
