// Package runloop pumps the main dispatch queue for AVFoundation tests without a GUI.
package runloop

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
*/
import "C"

func Pump() {
	C.CFRunLoopRunInMode(C.kCFRunLoopDefaultMode, 0.01, 1)
}
