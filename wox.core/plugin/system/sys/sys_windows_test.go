//go:build windows

package sys

import (
	"testing"
	"unsafe"
)

// TestSystemPowerCapabilitiesOffsets guards the field offsets the hibernate
// gate reads. GetPwrCapabilities writes the native structure with no size
// parameter, so the mirror must place HiberFilePresent and HiberFileType at
// their winnt.h offsets and stay at least the native 76-byte size.
func TestSystemPowerCapabilitiesOffsets(t *testing.T) {
	if got := unsafe.Offsetof(systemPowerCapabilities{}.HiberFilePresent); got != 8 {
		t.Fatalf("HiberFilePresent offset = %d, want 8", got)
	}
	if got := unsafe.Offsetof(systemPowerCapabilities{}.HiberFileType); got != 22 {
		t.Fatalf("HiberFileType offset = %d, want 22", got)
	}
	if got := unsafe.Sizeof(systemPowerCapabilities{}); got < 76 {
		t.Fatalf("systemPowerCapabilities size = %d, want at least native 76", got)
	}
}
