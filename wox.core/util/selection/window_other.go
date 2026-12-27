//go:build !darwin

package selection

import (
	"context"
	"os"
	"wox/util/window"
)

// GetSelectedForWindow only delegates when the captured window still owns focus.
func GetSelectedForWindow(ctx context.Context, pid int, id string, kind SelectionType) (Selection, error) {
	if pid <= 0 || pid == os.Getpid() || id == "" || window.GetActiveWindowPid() != pid || window.GetActiveWindowId() != id {
		return Selection{}, ErrSelectionUnsupported
	}
	selected, err := getSelectedFromOS(ctx)
	if err != nil {
		return Selection{}, err
	}
	if selected.Type != kind || window.GetActiveWindowId() != id || window.GetActiveWindowPid() != pid {
		return Selection{}, noSelection
	}
	return selected, nil
}
