package ime

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework Carbon -framework CoreServices
#include <stdlib.h>

int switchToLatinInputMethod(const char *preferredID, char **fromIDOut, char **toIDOut, int *switchedOut);
char *copyCurrentInputMethodID(void);
*/
import "C"
import (
	"context"
	"errors"
	"fmt"
	"time"
	"unsafe"
	"wox/util"
	"wox/util/mainthread"
)

const preferredDarwinLatinInputSourceID = "com.apple.keylayout.ABC"

// SwitchInputMethodABC switches the current macOS input source to ABC (or the active ASCII-capable layout).
func SwitchInputMethodABC() error {
	var switchErr error
	var fromID string
	var toID string
	var switched bool
	started := time.Now()

	mainthread.Call(func() {
		// mainthread.Call is synchronous on Darwin, so return values must be stored
		// in outer variables instead of being sent through channels from inside the callback.
		defer util.GoRecover(context.Background(), "switch input method panic", func(err error) {
			switchErr = err
		})

		preferred := C.CString(preferredDarwinLatinInputSourceID)
		defer C.free(unsafe.Pointer(preferred))

		var cFrom *C.char
		var cTo *C.char
		var cSwitched C.int
		ok := C.switchToLatinInputMethod(preferred, &cFrom, &cTo, &cSwitched)
		if cFrom != nil {
			fromID = C.GoString(cFrom)
			C.free(unsafe.Pointer(cFrom))
		}
		if cTo != nil {
			toID = C.GoString(cTo)
			C.free(unsafe.Pointer(cTo))
		}
		switched = cSwitched != 0
		if ok == 0 {
			switchErr = errors.New("failed to switch input method to Latin layout")
		}
	})

	costMs := time.Since(started).Milliseconds()
	if switchErr == nil && (switched || costMs >= 20) {
		util.GetLogger().Debug(context.Background(), fmt.Sprintf("darwin_ime switched=%t from=%q to=%q costMs=%d", switched, fromID, toID, costMs))
	}
	return switchErr
}

func currentInputMethodID() string {
	var id string
	mainthread.Call(func() {
		cID := C.copyCurrentInputMethodID()
		if cID != nil {
			id = C.GoString(cID)
			C.free(unsafe.Pointer(cID))
		}
	})
	return id
}
