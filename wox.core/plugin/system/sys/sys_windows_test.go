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
	if got := unsafe.Offsetof(systemPowerCapabilities{}.SystemS4); got != 6 {
		t.Fatalf("SystemS4 offset = %d, want 6", got)
	}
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

// TestSupportsHibernate distinguishes S4 support from a Fast Startup file.
func TestSupportsHibernate(t *testing.T) {
	for _, tc := range []struct {
		name string
		caps systemPowerCapabilities
		want bool
	}{
		{"full", systemPowerCapabilities{SystemS4: 1, HiberFilePresent: 1, HiberFileType: hiberFileTypeFull}, true},
		{"no S4", systemPowerCapabilities{HiberFilePresent: 1, HiberFileType: hiberFileTypeFull}, false},
		{"no file", systemPowerCapabilities{SystemS4: 1}, false},
		{"fast startup only", systemPowerCapabilities{SystemS4: 1, HiberFilePresent: 1, HiberFileType: hiberFileTypeReduced}, false},
		{"legacy", systemPowerCapabilities{SystemS4: 1, HiberFilePresent: 1}, true},
		{"unknown type", systemPowerCapabilities{SystemS4: 1, HiberFilePresent: 1, HiberFileType: 99}, false},
	} {
		if got := tc.caps.supportsHibernate(); got != tc.want {
			t.Errorf("%s: supportsHibernate = %v, want %v", tc.name, got, tc.want)
		}
	}
}
