package keyboard

import "wox/util"

// SupportsStandaloneHold reports whether the desktop has a consuming backend for the key.
func SupportsStandaloneHold(key Key) bool {
	if util.IsHyprlandSession() {
		return key == KeyDelete || key == KeyInsert || key >= KeyF1 && key <= KeyF12
	}
	return util.IsKDEWayland() && key == KeyDelete
}
