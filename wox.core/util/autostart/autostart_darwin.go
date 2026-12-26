package autostart

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework ServiceManagement
#import <Foundation/Foundation.h>
#import <ServiceManagement/ServiceManagement.h>

static int woxLoginStatus(const char *legacyPath) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) {
			if (legacyPath) {
				NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:legacyPath]];
				return [SMAppService statusForLegacyURL:url];
			}
			return SMAppService.mainAppService.status;
		}
		return SMAppServiceStatusNotFound;
	}
}

static char *woxChangeLoginItem(int enable, int *denied) {
	@autoreleasepool {
		if (@available(macOS 13.0, *)) {
			SMAppService *app = SMAppService.mainAppService;
			NSError *error = nil;
			BOOL ok = enable ? [app registerAndReturnError:&error] : [app unregisterAndReturnError:&error];
			if (ok) return NULL;
			*denied = error.code == kSMErrorLaunchDeniedByUser;
			return strdup([NSString stringWithFormat:@"%@ (%ld)", error.domain, (long)error.code].UTF8String);
		}
		return strdup("ServiceManagement requires macOS 13");
	}
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"
)

// Only the executable inside an application bundle has a main login item.
// In particular a developer binary must not consume the installed app's migration.
func IsAppBundle() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	dir := filepath.Dir(exe)
	return filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" &&
		filepath.Ext(filepath.Dir(filepath.Dir(dir))) == ".app"
}

// LegacyStatus reads the user's approval for the old LaunchAgent before it is retired.
func LegacyStatus(path string) Status {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	return loginStatus(C.woxLoginStatus(p))
}

// Keep native enum values at the ServiceManagement boundary.
func loginStatus(status C.int) Status {
	switch status {
	case C.SMAppServiceStatusEnabled:
		return Enabled
	case C.SMAppServiceStatusNotRegistered:
		return Disabled
	case C.SMAppServiceStatusNotFound:
		return NotFound
	case C.SMAppServiceStatusRequiresApproval:
		return RequiresApproval
	default:
		return Unavailable
	}
}

// CurrentStatus never registers an item just to discover its state.
func CurrentStatus() Status {
	if !IsAppBundle() {
		return Unavailable
	}
	return loginStatus(C.woxLoginStatus(nil))
}

// A signed application may report NotFound until its first registration.
func inspect() (registration, error) {
	status := CurrentStatus()
	if status == Unavailable {
		return registration{}, errors.New("main app login item unavailable")
	}
	return registration{status: status, write: func(enable bool) (func() error, error) {
		if err := changeMainApp(enable); err != nil {
			return nil, err
		}
		return func() error { return changeMainApp(!enable) }, nil
	}}, nil
}

// Return only the native error domain and code. Details can contain user paths.
func changeMainApp(enable bool) error {
	var flag, denied C.int
	if enable {
		flag = 1
	}
	message := C.woxChangeLoginItem(flag, &denied)
	if message == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(message))
	if denied != 0 {
		return ErrRequiresApproval
	}
	return fmt.Errorf("change login item: %s", C.GoString(message))
}
