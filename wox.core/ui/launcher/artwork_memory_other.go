//go:build !darwin && !windows && !linux

package launcher

func artworkMemoryPressure() bool { return false }
