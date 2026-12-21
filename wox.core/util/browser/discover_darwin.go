//go:build darwin

package browser

/*
#cgo LDFLAGS: -framework Cocoa -framework CoreServices -framework UniformTypeIdentifiers
#include <stdlib.h>
#include "browser_discover_darwin.h"
*/
import "C"

import (
	"encoding/json"
	"strings"
	"unsafe"
	"wox/util"
)

// discoverPlatformBrowsers queries Launch Services via NSWorkspace to discover
// all installed macOS browsers, including Nightly and third-party forks.
func discoverPlatformBrowsers() []browserLaunchTarget {
	raw := C.wox_browser_discover_darwin_json()
	var entries []macDiscoveredApp
	if raw != nil {
		data := []byte(C.GoString(raw))
		C.free(unsafe.Pointer(raw))
		_ = json.Unmarshal(data, &entries)
	}
	return buildMacDiscoveredBrowsers(entries, util.IsDirExists, getMacBrowserAppCandidates)
}

// detectDefaultBrowserTarget resolves the macOS default https application
// bundle so ext+/web+ and private launches work for non-canonical browsers.
func detectDefaultBrowserTarget() (browserLaunchTarget, bool) {
	raw := C.wox_browser_default_app_darwin_json()
	if raw != nil {
		data := []byte(C.GoString(raw))
		C.free(unsafe.Pointer(raw))
		var app macDiscoveredApp
		if json.Unmarshal(data, &app) == nil && strings.TrimSpace(app.Path) != "" && util.IsDirExists(app.Path) {
			id := macIdentityToBrowserID(strings.ToLower(strings.TrimSpace(app.BundleID)))
			if id == "" {
				if strings.TrimSpace(app.BundleID) != "" {
					id = "mac:" + strings.ToLower(strings.TrimSpace(app.BundleID))
				} else {
					id = "mac:" + strings.ToLower(strings.TrimSpace(app.Name))
				}
			}
			privateFamily := inferPrivateFamily(app.BundleID, app.Name, app.Path)
			if opt, ok := canonicalBrowserOption(id); ok {
				privateFamily = opt.ID
			}
			return browserLaunchTarget{
				ID:            id,
				Label:         strings.TrimSpace(app.Name),
				Executable:    app.Path,
				PrivateFamily: privateFamily,
			}, true
		}
	}
	if canonicalID := DefaultBrowserID(); canonicalID != "" {
		return resolveBrowserLaunchTarget(canonicalID)
	}
	return browserLaunchTarget{}, false
}
