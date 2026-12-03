package paste

import (
	"context"
	"wox/util"
	"wox/util/keyboard"
)

// simulatePasteAfterFocus chooses the input backend before confirming focus.
func simulatePasteAfterFocus(ctx context.Context, pid int, focus func() error) error {
	if util.IsKDEWayland() {
		return pasteToKDEWindow(ctx, pid, focus)
	}
	if !util.IsLinuxWaylandSession() {
		return keyboard.SimulateX11PasteAfterFocus(focus)
	}
	return keyboard.SimulateWaylandPasteAfterFocus(focus)
}
