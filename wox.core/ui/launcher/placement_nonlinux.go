//go:build !linux

package launcher

func (*App) prepareLauncherPlacement()        {}
func launcherDesktopOrigin() (int, int, bool) { return 0, 0, false }
