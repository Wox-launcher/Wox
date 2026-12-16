//go:build windows

package decoration

import (
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetDynamicTimeZoneInformation = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetDynamicTimeZoneInformation")

type dynamicTimeZoneInformation struct {
	windows.Timezoneinformation
	TimeZoneKeyName             [128]uint16
	DynamicDaylightTimeDisabled uint8
}

// LocalTimezone returns the Windows timezone key name (e.g. "China Standard Time")
// or an explicit TZ override when set.
func LocalTimezone() string {
	if tz := normalizeTZEnv(os.Getenv("TZ")); tz != "" {
		return tz
	}
	var dtzi dynamicTimeZoneInformation
	ret, _, _ := procGetDynamicTimeZoneInformation.Call(uintptr(unsafe.Pointer(&dtzi)))
	if ret != ^uintptr(0)&0xffffffff {
		if name := windows.UTF16ToString(dtzi.TimeZoneKeyName[:]); name != "" {
			return name
		}
	}
	if name := time.Local.String(); name != "" && name != "Local" {
		return name
	}
	return ""
}
