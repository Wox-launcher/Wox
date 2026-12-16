//go:build linux

package trash

import (
	"fmt"
	"os/exec"
	"strings"
)

func MoveToTrash(path string) error {
	if path == "" {
		return fmt.Errorf("trash path is empty")
	}

	if gioPath, err := exec.LookPath("gio"); err == nil {
		if err := runTrashCommand(gioPath, "trash", path); err != nil {
			return err
		}
		return nil
	}

	if trashPath, err := exec.LookPath("trash-put"); err == nil {
		if err := runTrashCommand(trashPath, path); err != nil {
			return err
		}
		return nil
	}

	return fmt.Errorf("%w: no trash command available (gio or trash-put)", ErrTrashUnsupported)
}

func runTrashCommand(cmd string, args ...string) error {
	output, err := exec.Command(cmd, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(output))
		lower := strings.ToLower(msg)
		if strings.Contains(lower, "unable to find or create trash directory") ||
			strings.Contains(lower, "trashing on") ||
			strings.Contains(lower, "operation not supported") ||
			strings.Contains(lower, "not supported") {
			return fmt.Errorf("%w: %v (%s)", ErrTrashUnsupported, err, msg)
		}
		return fmt.Errorf("trash failed: %w (%s)", err, msg)
	}
	return nil
}
