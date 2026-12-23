//go:build windows

package window

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const spiGetClientAreaAnimation = 0x1042

var procSystemParametersInfoWReducedMotion = windows.NewLazySystemDLL("user32.dll").NewProc("SystemParametersInfoW")

// PrefersReducedMotion reports whether Windows client-area animations are disabled.
func PrefersReducedMotion() bool {
	var enabled int32
	ret, _, _ := procSystemParametersInfoWReducedMotion.Call(
		spiGetClientAreaAnimation,
		0,
		uintptr(unsafe.Pointer(&enabled)),
		0,
	)
	if ret == 0 {
		return false
	}
	return enabled == 0
}
