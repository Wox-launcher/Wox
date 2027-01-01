//go:build linux

package desktopwidget

import (
	"math"
	"strings"

	"github.com/google/uuid"
	ui "wox/ui/runtime"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/gnomeshell"
)

// Widgets can share the same title. Use a fresh Wayland identity for each
// toplevel so simultaneous maps cannot consume another card's placement.
func (w *desktopWindow) preparePlacement(initial ui.Rect) *compositorPlacement {
	if !util.IsLinuxWaylandSession() {
		return nil
	}
	present := gnomeshell.Present()
	if !present && !util.IsGnomeDesktopSession() {
		return nil
	}
	p := &compositorPlacement{bounds: initial}
	if !present {
		return p
	}
	id := util.LinuxDesktopAppID + ".Widget.w" + strings.ReplaceAll(uuid.NewString(), "-", "")
	place := func(r ui.Rect) error {
		return gnomeshell.PlaceWidget(id, int32(math.Round(float64(r.X))), int32(math.Round(float64(r.Y))))
	}
	// Older extensions only position the launcher. Keep the ordinary app ID
	// and native drag behavior when the new method is unavailable.
	if err := place(initial); err != nil {
		util.GetLogger().Debug(util.NewTraceContext(), "GNOME widget placement unavailable: "+diagnostic.ErrorKind(err))
		return p
	}
	p.appID = id
	p.move = func(r ui.Rect) {
		if err := place(r); err != nil {
			util.GetLogger().Warn(util.NewTraceContext(), "GNOME widget placement failed: "+diagnostic.ErrorKind(err))
		}
	}
	p.beforeDrag = func() { _ = gnomeshell.EnsureWidgetConnection() }
	p.stop = gnomeshell.WatchWidgetMoves(id, func(x, y int32) {
		_ = ui.Post(func() { w.movedByCompositor(x, y) })
	})
	return p
}
