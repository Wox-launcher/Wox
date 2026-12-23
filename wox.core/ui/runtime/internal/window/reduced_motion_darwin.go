//go:build darwin

package window

/*
#cgo CFLAGS: -fblocks -Wno-deprecated-declarations
#cgo LDFLAGS: -framework Cocoa
#include "native_darwin.h"
*/
import "C"

// PrefersReducedMotion reports macOS Reduce Motion accessibility preference.
func PrefersReducedMotion() bool {
	return C.wox_darwin_prefers_reduced_motion() != 0
}
