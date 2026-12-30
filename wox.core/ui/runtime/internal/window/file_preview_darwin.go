//go:build darwin

package window

/*
#cgo LDFLAGS: -framework Quartz -framework UniformTypeIdentifiers
#include <stdlib.h>
#include "file_preview_darwin.h"
*/
import "C"

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"howett.net/plist"
)

var quickLookRegistry struct {
	sync.Mutex
	identifiers string
	expires     time.Time
}

// Refresh on demand so installing a preview extension does not require restarting
// Wox. Only the background inspection workers wait for a registry refresh.
func quickLookExtensionTypes() string {
	quickLookRegistry.Lock()
	defer quickLookRegistry.Unlock()
	if time.Now().Before(quickLookRegistry.expires) {
		return quickLookRegistry.identifiers
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "/usr/bin/pluginkit", "-m", "-v", "-p", "com.apple.quicklook.preview").Output()
	if err != nil {
		quickLookRegistry.expires = time.Now().Add(30 * time.Second)
		return quickLookRegistry.identifiers
	}
	quickLookRegistry.identifiers = quickLookTypesFromRegistry(string(output))
	quickLookRegistry.expires = time.Now().Add(5 * time.Minute)
	return quickLookRegistry.identifiers
}

// PluginKit's verbose listing ends each row with the bundle path. Ignore
// disabled and superseded registrations, and never load the extension executable.
func quickLookTypesFromRegistry(listing string) string {
	var types []string
	for line := range strings.SplitSeq(listing, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.IndexByte("-=!?", line[0]) >= 0 {
			continue
		}
		i := strings.LastIndexByte(line, '\t')
		if i < 0 || !strings.HasSuffix(line, ".appex") {
			continue
		}
		bundle := line[i+1:]
		if !filepath.IsAbs(bundle) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist"))
		if err != nil {
			continue
		}
		var info struct {
			NSExtension struct {
				NSExtensionAttributes struct {
					QLSupportedContentTypes []string
				}
			}
		}
		if _, err := plist.Unmarshal(data, &info); err == nil {
			types = append(types, info.NSExtension.NSExtensionAttributes.QLSupportedContentTypes...)
		}
	}
	return strings.Join(types, "\n")
}

// NativeFilePreviewHandler checks type conformance without opening a Quick Look view.
func NativeFilePreviewHandler(path string) string {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	support := C.wox_file_preview_available(name, nil)
	if support == C.WoxQuickLookCheckExtensions {
		identifiers := quickLookExtensionTypes()
		if identifiers == "" {
			return ""
		}
		types := C.CString(identifiers)
		defer C.free(unsafe.Pointer(types))
		support = C.wox_file_preview_available(name, types)
	}
	if support == C.WoxQuickLookSupported {
		return "quicklook"
	}
	return ""
}

// AppKit consumes logical client points, including on Retina displays.
func applyFilePreviewOcclusion(native *C.WoxDarwinWindow, bounds Rect) {
	C.wox_file_preview_occlude(native, C.float(bounds.X), C.float(bounds.Y), C.float(bounds.Width), C.float(bounds.Height))
}

// An overlay may open before the delayed Quick Look surface is attached.
func (w *platformWindow) setNativeFilePreviewOcclusion(bounds Rect) error {
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil {
			return err
		}
		w.nativeFilePreviewOcclusion = bounds
		applyFilePreviewOcclusion(native, bounds)
		return nil
	})
}

// Show and hide are ordered by selection generation, independently of deferred layout updates.
func (w *platformWindow) showNativeFilePreview(path string, bounds Rect, cornerRadius float32, generation uint64, options NativeFilePreviewOptions) error {
	if !filepath.IsAbs(path) {
		return errors.New("Quick Look requires a local file path")
	}
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil || generation < w.nativeFilePreviewGeneration {
			return err
		}
		w.nativeFilePreviewGeneration = generation
		name := C.CString(path)
		defer C.free(unsafe.Pointer(name))
		var interactive C.int32_t
		if options.Interactive {
			interactive = 1
		}
		if C.wox_file_preview_show(native, name, interactive, C.float(bounds.X), C.float(bounds.Y), C.float(bounds.Width), C.float(bounds.Height), C.float(cornerRadius)) == 0 {
			return errors.New("unable to create Quick Look preview")
		}
		applyFilePreviewOcclusion(native, w.nativeFilePreviewOcclusion)
		return nil
	})
}

// Closing the view releases the previous document even if the launcher stays open.
func (w *platformWindow) hideNativeFilePreview(generation uint64) error {
	return w.runLockedOnMain(func() error {
		native, err := w.openNative()
		if err != nil || generation < w.nativeFilePreviewGeneration {
			return err
		}
		w.nativeFilePreviewGeneration = generation
		C.wox_file_preview_hide(native)
		return nil
	})
}

// ScrollNativeFilePreview moves the active document one viewport without changing keyboard focus.
func (w *Window) ScrollNativeFilePreview(generation uint64, forward bool) bool {
	if w == nil || w.native == nil {
		return false
	}
	var handled bool
	err := w.native.runLockedOnMain(func() error {
		native, err := w.native.openNative()
		if err != nil || generation != w.native.nativeFilePreviewGeneration {
			return err
		}
		handled = C.wox_file_preview_scroll_page(native, C.int32_t(boolByte(forward))) != 0
		return nil
	})
	return err == nil && handled
}
