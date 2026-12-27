//go:build darwin && cgo

package extension

/*
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
char *woxExtensionDefaultApplication(const char *target);
*/
import "C"

import (
	"fmt"
	"strings"
	"unsafe"
)

const supportsDefaultApplication = true

// defaultApplication resolves an association without opening the document or URL.
func defaultApplication(target string) (Application, error) {
	if target == "" || strings.ContainsRune(target, 0) {
		return Application{}, fmt.Errorf("invalid application target")
	}
	input := C.CString(target)
	defer C.free(unsafe.Pointer(input))
	path := C.woxExtensionDefaultApplication(input)
	if path == nil {
		return Application{}, fmt.Errorf("no default application for this target")
	}
	defer C.free(unsafe.Pointer(path))
	return applicationAt(C.GoString(path)), nil
}
