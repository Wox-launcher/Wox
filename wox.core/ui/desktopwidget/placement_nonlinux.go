//go:build !linux

package desktopwidget

import ui "wox/ui/runtime"

func (*desktopWindow) preparePlacement(ui.Rect) *compositorPlacement { return nil }
