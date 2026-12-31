package permission

// #cgo CFLAGS: -x objective-c
// #cgo LDFLAGS: -framework Cocoa -framework AVFoundation
// #import <AVFoundation/AVFoundation.h>
// #import <Cocoa/Cocoa.h>
// #import <Dispatch/Dispatch.h>
// #import <Foundation/Foundation.h>
// #include <stdlib.h>
//
// static NSOperatingSystemVersion permissionOperatingSystemVersion(void) {
//     return [[NSProcessInfo processInfo] operatingSystemVersion];
// }
//
// bool hasAccessibilityPermission() {
//     @autoreleasepool {
//         NSDictionary *options = @{(__bridge NSString *)kAXTrustedCheckOptionPrompt: @NO};
//         return AXIsProcessTrustedWithOptions((__bridge CFDictionaryRef)options);
//     }
// }
//
// void openPrivacySecurityPreferences() {
//     @autoreleasepool {
//         NSURL *url = [NSURL URLWithString:@"x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension"];
//         [[NSWorkspace sharedWorkspace] openURL:url];
//     }
// }
//
// static AVAuthorizationStatus microphoneAuthorizationStatus() {
//     return [AVCaptureDevice authorizationStatusForMediaType:AVMediaTypeAudio];
// }
//
// bool woxConfirmOSPermissionReason(const char *title, const char *reason, const char *nextStep,
//                                   const char *continueLabel, const char *cancelLabel,
//                                   const void *pluginIconPNG, size_t pluginIconSize);
//
// static bool requestMicrophoneAccess() {
//     dispatch_semaphore_t semaphore = dispatch_semaphore_create(0);
//     __block BOOL granted = NO;
//     [AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio completionHandler:^(BOOL allowed) {
//         granted = allowed;
//         dispatch_semaphore_signal(semaphore);
//     }];
//     dispatch_semaphore_wait(semaphore, DISPATCH_TIME_FOREVER);
//     return granted == YES;
// }
import "C"

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"
	"wox/common"
	"wox/internal/selfexec"
	"wox/util/appearance"
	"wox/util/mainthread"

	"github.com/disintegration/imaging"
)

const macOSPermissionProbeCacheDuration = 500 * time.Millisecond
const ProbeHelperTask selfexec.Task = "permission-probe"

var macOSPermissionProbeCache struct {
	sync.Mutex
	status    MacOSPermissionStatus
	expiresAt time.Time
}

func init() {
	probeMacOSPermissionStatusPlatform = probeMacOSPermissionStatusInFreshProcess
	macOSPermissionOperatingSystemVersion = func() (major, minor int) {
		version := C.permissionOperatingSystemVersion()
		return int(version.majorVersion), int(version.minorVersion)
	}
}

func HasAccessibilityPermission(ctx context.Context) bool {
	return bool(C.hasAccessibilityPermission())
}

// probeMacOSPermissionStatusInFreshProcess avoids the process-local denial cache kept by macOS permission APIs.
func probeMacOSPermissionStatusInFreshProcess(ctx context.Context) (MacOSPermissionStatus, error) {
	macOSPermissionProbeCache.Lock()
	defer macOSPermissionProbeCache.Unlock()

	if time.Now().Before(macOSPermissionProbeCache.expiresAt) {
		return macOSPermissionProbeCache.status, nil
	}

	probeContext, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var status MacOSPermissionStatus
	if err := selfexec.CallJSON(probeContext, ProbeHelperTask, struct{}{}, &status); err != nil {
		return MacOSPermissionStatus{}, err
	}
	macOSPermissionProbeCache.status = status
	macOSPermissionProbeCache.expiresAt = time.Now().Add(macOSPermissionProbeCacheDuration)
	return status, nil
}

// RunProbeHelper reads the permission state before AppKit can cache an earlier denial.
func RunProbeHelper(in io.Reader, out io.Writer) int {
	return selfexec.ServeJSON(in, out, func(struct{}) MacOSPermissionStatus {
		return GetMacOSPermissionStatusDirect(context.Background())
	})
}

// GetFullDiskAccessPermissionState probes protected files without prompting for access.
// Newer macOS releases may not create a user-level TCC.db, so probe several silent FDA-only paths.
func GetFullDiskAccessPermissionState(ctx context.Context) MacOSPermissionState {
	homeDirectory, _ := os.UserHomeDir()
	return probeFullDiskAccessPaths(fullDiskAccessProbePaths(homeDirectory), func(path string) error {
		file, err := os.Open(path)
		if err == nil {
			_ = file.Close()
		}
		return err
	})
}

func fullDiskAccessProbePaths(homeDirectory string) []string {
	paths := make([]string, 0, 5)
	if homeDirectory != "" {
		paths = append(paths, filepath.Join(homeDirectory, "Library", "Application Support", "com.apple.TCC", "TCC.db"))
	}
	paths = append(paths,
		"/Library/Application Support/com.apple.TCC/TCC.db",
		"/Library/Preferences/com.apple.TimeMachine.plist",
	)
	if homeDirectory != "" {
		paths = append(paths,
			filepath.Join(homeDirectory, "Library", "Safari", "Bookmarks.plist"),
			filepath.Join(homeDirectory, "Library", "Messages", "chat.db"),
		)
	}
	return paths
}

func probeFullDiskAccessPaths(paths []string, openFile func(string) error) MacOSPermissionState {
	sawPermissionDenied := false
	for _, path := range paths {
		err := openFile(path)
		if err == nil {
			return MacOSPermissionGranted
		}
		if errors.Is(err, os.ErrPermission) {
			sawPermissionDenied = true
		}
	}
	if sawPermissionDenied {
		return MacOSPermissionNotGranted
	}
	return MacOSPermissionUnknown
}

func OpenPrivacySecuritySettings(ctx context.Context) {
	mainthread.Call(func() {
		C.openPrivacySecurityPreferences()
	})
}

func microphonePermissionStatus() OSPermissionStatus {
	switch C.microphoneAuthorizationStatus() {
	case C.AVAuthorizationStatusAuthorized:
		return OSPermissionGranted
	case C.AVAuthorizationStatusNotDetermined:
		return OSPermissionNotDetermined
	case C.AVAuthorizationStatusDenied:
		return OSPermissionDenied
	case C.AVAuthorizationStatusRestricted:
		return OSPermissionRestricted
	default:
		return OSPermissionUnsupported
	}
}

var microphoneRequestMu sync.Mutex

// Serialize prompts from plugins and recheck the status after any earlier prompt.
func requestMicrophonePermission(prompt *OSPermissionPrompt) OSPermissionStatus {
	microphoneRequestMu.Lock()
	defer microphoneRequestMu.Unlock()
	status := microphonePermissionStatus()
	if status != OSPermissionNotDetermined {
		return status
	}
	if prompt != nil && !confirmOSPermissionReason(prompt) {
		return microphonePermissionStatus()
	}
	if C.requestMicrophoneAccess() {
		return OSPermissionGranted
	}
	if microphonePermissionStatus() == OSPermissionRestricted {
		return OSPermissionRestricted
	}
	return OSPermissionDenied
}

// Only resolve local artwork when a prompt is needed. Never wait for a download before asking for consent.
func permissionPluginIconPNG(icon common.WoxImage, dark bool) []byte {
	if icon.IsEmpty() {
		return nil
	}
	const pixels = 64 // Enough for a 32-point image on a Retina display.
	img, err := icon.ToImageWithOptions(context.Background(), common.WoxImageRenderOptions{
		LocalOnly: true, Dark: dark, PixelWidth: pixels, PixelHeight: pixels,
	})
	if err != nil {
		return nil
	}
	if img.Bounds().Dx() > pixels || img.Bounds().Dy() > pixels {
		img = imaging.Fit(img, pixels, pixels, imaging.Lanczos)
	}
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return nil
	}
	return buf.Bytes()
}

// Present the reason on the AppKit thread before asking AVFoundation for access.
func confirmOSPermissionReason(prompt *OSPermissionPrompt) bool {
	title, reason := C.CString(prompt.Title), C.CString(prompt.Reason)
	nextStep := C.CString(prompt.NextStep)
	continueLabel, cancelLabel := C.CString(prompt.ContinueLabel), C.CString(prompt.CancelLabel)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(reason))
	defer C.free(unsafe.Pointer(nextStep))
	defer C.free(unsafe.Pointer(continueLabel))
	defer C.free(unsafe.Pointer(cancelLabel))

	pluginIcon := permissionPluginIconPNG(prompt.PluginIcon, appearance.IsDark())
	var confirmed bool
	mainthread.Call(func() {
		confirmed = bool(C.woxConfirmOSPermissionReason(title, reason, nextStep, continueLabel, cancelLabel,
			unsafe.Pointer(unsafe.SliceData(pluginIcon)), C.size_t(len(pluginIcon))))
	})
	return confirmed
}
