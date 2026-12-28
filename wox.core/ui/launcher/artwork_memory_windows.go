package launcher

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var artworkMemoryStatus = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// MEMORYSTATUSEX reports physical load as a percentage.
func artworkMemoryPressure() bool {
	var status struct {
		Length, Load                                                                                         uint32
		TotalPhys, AvailPhys, TotalPageFile, AvailPageFile, TotalVirtual, AvailVirtual, AvailExtendedVirtual uint64
	}
	status.Length = uint32(unsafe.Sizeof(status))
	ok, _, _ := artworkMemoryStatus.Call(uintptr(unsafe.Pointer(&status)))
	return ok != 0 && status.Load >= 90
}
