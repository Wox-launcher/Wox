//go:build !windows

package selfexec

import "os/exec"

func configureCommand(*exec.Cmd) {}
