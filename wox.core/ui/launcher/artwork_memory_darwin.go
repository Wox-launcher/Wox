package launcher

import "golang.org/x/sys/unix"

// A failed probe leaves the normal per-theme limits in force.
func artworkMemoryPressure() bool {
	level, err := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
	return err == nil && level > 1
}
