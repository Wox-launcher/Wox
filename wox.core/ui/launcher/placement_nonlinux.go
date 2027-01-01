//go:build !linux

package launcher

func (*App) prepareLauncherPlacement()               {}
func (*App) launcherDesktopOrigin() (int, int, bool) { return 0, 0, false }
