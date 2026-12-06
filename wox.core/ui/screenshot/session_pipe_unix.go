//go:build !windows

package screenshot

import (
	"os"
	"os/exec"
)

func inheritCaptureEvents(cmd *exec.Cmd, writer *os.File) (uintptr, error) {
	cmd.ExtraFiles = []*os.File{writer}
	return 3, nil
}
