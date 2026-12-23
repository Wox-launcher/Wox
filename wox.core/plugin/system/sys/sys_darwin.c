#include "sys_darwin.h"

#include <ApplicationServices/ApplicationServices.h>
#include <CoreFoundation/CoreFoundation.h>
#include <CoreGraphics/CoreGraphics.h>
#include <dlfcn.h>
#include <stdbool.h>
#include <unistd.h>

typedef uint32_t woxCGSConnectionID;
typedef uint64_t woxCGSSpaceID;

typedef int (*woxCoreDockSendNotificationFn)(CFStringRef notification, void *unknown);
typedef woxCGSConnectionID (*woxCGSMainConnectionIDFn)(void);
typedef woxCGSSpaceID (*woxCGSGetActiveSpaceFn)(woxCGSConnectionID conn);
typedef CFArrayRef (*woxCGSCopyManagedDisplaySpacesFn)(woxCGSConnectionID conn);
typedef bool (*woxCGSIsSymbolicHotKeyEnabledFn)(int32_t hotkey);
typedef int32_t (*woxCGSGetSymbolicHotKeyValueFn)(int32_t hotkey, uint16_t *key_equiv, uint16_t *virtual_key, uint32_t *modifiers);

// Resolve private system framework symbols once at runtime; do not dlclose system frameworks.
static void *woxResolveSymbol(const char *framework_path, const char *symbol_name) {
	void *sym = dlsym(RTLD_DEFAULT, symbol_name);
	if (sym == NULL && framework_path != NULL) {
		void *handle = dlopen(framework_path, RTLD_LAZY | RTLD_LOCAL);
		if (handle != NULL) {
			sym = dlsym(handle, symbol_name);
		}
	}
	return sym;
}

static woxCoreDockSendNotificationFn woxResolveCoreDockSendNotification(void) {
	return (woxCoreDockSendNotificationFn)woxResolveSymbol(
		"/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices",
		"CoreDockSendNotification");
}

static woxCGSMainConnectionIDFn woxResolveCGSMainConnectionID(void) {
	return (woxCGSMainConnectionIDFn)woxResolveSymbol(
		"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
		"CGSMainConnectionID");
}

static woxCGSGetActiveSpaceFn woxResolveCGSGetActiveSpace(void) {
	return (woxCGSGetActiveSpaceFn)woxResolveSymbol(
		"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
		"CGSGetActiveSpace");
}

static woxCGSCopyManagedDisplaySpacesFn woxResolveCGSCopyManagedDisplaySpaces(void) {
	return (woxCGSCopyManagedDisplaySpacesFn)woxResolveSymbol(
		"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
		"CGSCopyManagedDisplaySpaces");
}

static woxCGSIsSymbolicHotKeyEnabledFn woxResolveCGSIsSymbolicHotKeyEnabled(void) {
	return (woxCGSIsSymbolicHotKeyEnabledFn)woxResolveSymbol(
		"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
		"CGSIsSymbolicHotKeyEnabled");
}

static woxCGSGetSymbolicHotKeyValueFn woxResolveCGSGetSymbolicHotKeyValue(void) {
	return (woxCGSGetSymbolicHotKeyValueFn)woxResolveSymbol(
		"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
		"CGSGetSymbolicHotKeyValue");
}

static bool woxDictGetUInt64(CFDictionaryRef dict, CFStringRef key, uint64_t *out_value) {
	if (dict == NULL || out_value == NULL) {
		return false;
	}
	CFTypeRef val = CFDictionaryGetValue(dict, key);
	if (val == NULL || CFGetTypeID(val) != CFNumberGetTypeID()) {
		return false;
	}
	int64_t num = 0;
	if (!CFNumberGetValue((CFNumberRef)val, kCFNumberSInt64Type, &num)) {
		return false;
	}
	*out_value = (uint64_t)num;
	return true;
}

static bool woxDictGetInt32(CFDictionaryRef dict, CFStringRef key, int32_t *out_value) {
	if (dict == NULL || out_value == NULL) {
		return false;
	}
	CFTypeRef val = CFDictionaryGetValue(dict, key);
	if (val == NULL || CFGetTypeID(val) != CFNumberGetTypeID()) {
		return false;
	}
	int32_t num = 0;
	if (!CFNumberGetValue((CFNumberRef)val, kCFNumberSInt32Type, &num)) {
		return false;
	}
	*out_value = num;
	return true;
}

int wox_sys_has_core_dock_send_notification(void) {
	return woxResolveCoreDockSendNotification() != NULL ? 1 : 0;
}

int wox_sys_show_desktop(void) {
	woxCoreDockSendNotificationFn sendNotification = woxResolveCoreDockSendNotification();
	if (sendNotification == NULL) {
		return -1;
	}
	return sendNotification(CFSTR("com.apple.showdesktop.awake"), NULL);
}

uint64_t wox_sys_get_active_space(void) {
	woxCGSMainConnectionIDFn mainConn = woxResolveCGSMainConnectionID();
	woxCGSGetActiveSpaceFn getActive = woxResolveCGSGetActiveSpace();
	if (mainConn == NULL || getActive == NULL) {
		return 0;
	}
	return (uint64_t)getActive(mainConn());
}

int wox_sys_list_active_display_spaces(wox_sys_space_info *out_spaces, int max_spaces, uint64_t *out_active_space_id) {
	if (out_spaces == NULL || max_spaces <= 0 || out_active_space_id == NULL) {
		return -1;
	}
	woxCGSMainConnectionIDFn mainConn = woxResolveCGSMainConnectionID();
	woxCGSGetActiveSpaceFn getActive = woxResolveCGSGetActiveSpace();
	woxCGSCopyManagedDisplaySpacesFn copySpaces = woxResolveCGSCopyManagedDisplaySpaces();
	if (mainConn == NULL || getActive == NULL || copySpaces == NULL) {
		return -1;
	}

	woxCGSConnectionID conn = mainConn();
	uint64_t active_id = (uint64_t)getActive(conn);
	CFArrayRef displays = copySpaces(conn);
	if (displays == NULL) {
		return -1;
	}

	CFIndex display_count = CFArrayGetCount(displays);
	CFDictionaryRef matched_display = NULL;
	uint64_t matched_current_id = 0;

	for (CFIndex i = 0; i < display_count; i++) {
		CFTypeRef item = CFArrayGetValueAtIndex(displays, i);
		if (item == NULL || CFGetTypeID(item) != CFDictionaryGetTypeID()) {
			continue;
		}
		CFDictionaryRef display_dict = (CFDictionaryRef)item;
		CFTypeRef current_val = CFDictionaryGetValue(display_dict, CFSTR("Current Space"));
		uint64_t current_id = 0;
		if (current_val != NULL && CFGetTypeID(current_val) == CFDictionaryGetTypeID()) {
			woxDictGetUInt64((CFDictionaryRef)current_val, CFSTR("ManagedSpaceID"), &current_id);
		}
		if (matched_display == NULL) {
			matched_display = display_dict;
			matched_current_id = current_id;
		}
		if (active_id != 0 && current_id == active_id) {
			matched_display = display_dict;
			matched_current_id = current_id;
			break;
		}
	}

	if (matched_display == NULL) {
		CFRelease(displays);
		return -1;
	}

	*out_active_space_id = matched_current_id != 0 ? matched_current_id : active_id;
	CFTypeRef spaces_val = CFDictionaryGetValue(matched_display, CFSTR("Spaces"));
	if (spaces_val == NULL || CFGetTypeID(spaces_val) != CFArrayGetTypeID()) {
		CFRelease(displays);
		return 0;
	}

	CFArrayRef spaces = (CFArrayRef)spaces_val;
	CFIndex count = CFArrayGetCount(spaces);
	int written = 0;
	for (CFIndex i = 0; i < count && written < max_spaces; i++) {
		CFTypeRef entry = CFArrayGetValueAtIndex(spaces, i);
		if (entry == NULL || CFGetTypeID(entry) != CFDictionaryGetTypeID()) {
			continue;
		}
		CFDictionaryRef space_dict = (CFDictionaryRef)entry;
		uint64_t space_id = 0;
		int32_t space_type = -1;
		woxDictGetUInt64(space_dict, CFSTR("ManagedSpaceID"), &space_id);
		woxDictGetInt32(space_dict, CFSTR("type"), &space_type);
		out_spaces[written].id = space_id;
		out_spaces[written].type = space_type;
		written++;
	}

	CFRelease(displays);
	return written;
}

int wox_sys_post_symbolic_hotkey(int32_t hotkey_id) {
	woxCGSIsSymbolicHotKeyEnabledFn isEnabled = woxResolveCGSIsSymbolicHotKeyEnabled();
	woxCGSGetSymbolicHotKeyValueFn getValue = woxResolveCGSGetSymbolicHotKeyValue();
	if (isEnabled == NULL || getValue == NULL) {
		return -1;
	}
	if (!isEnabled(hotkey_id)) {
		return 1;
	}

	uint16_t key_equiv = 0;
	uint16_t virtual_key = 0;
	uint32_t modifiers = 0;
	if (getValue(hotkey_id, &key_equiv, &virtual_key, &modifiers) != 0) {
		return -1;
	}

	CGEventSourceRef source = CGEventSourceCreate(kCGEventSourceStateHIDSystemState);
	if (source == NULL) {
		return -1;
	}
	CGEventRef down = CGEventCreateKeyboardEvent(source, (CGKeyCode)virtual_key, true);
	CGEventRef up = CGEventCreateKeyboardEvent(source, (CGKeyCode)virtual_key, false);
	if (down == NULL || up == NULL) {
		if (down != NULL) {
			CFRelease(down);
		}
		if (up != NULL) {
			CFRelease(up);
		}
		CFRelease(source);
		return -1;
	}

	CGEventSetFlags(down, (CGEventFlags)modifiers);
	CGEventSetFlags(up, (CGEventFlags)modifiers);
	CGEventPost(kCGHIDEventTap, down);
	usleep(15000);
	CGEventPost(kCGHIDEventTap, up);

	CFRelease(down);
	CFRelease(up);
	CFRelease(source);
	return 0;
}

int wox_sys_is_show_desktop_overlay_active(void) {
	CFArrayRef windows = CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly, kCGNullWindowID);
	if (windows == NULL) {
		return 0;
	}

	int found = 0;
	CFIndex count = CFArrayGetCount(windows);
	for (CFIndex i = 0; i < count; i++) {
		CFTypeRef item = CFArrayGetValueAtIndex(windows, i);
		if (item == NULL || CFGetTypeID(item) != CFDictionaryGetTypeID()) {
			continue;
		}
		CFDictionaryRef win = (CFDictionaryRef)item;
		CFTypeRef owner = CFDictionaryGetValue(win, kCGWindowOwnerName);
		CFTypeRef name = CFDictionaryGetValue(win, kCGWindowName);
		if (owner == NULL || name == NULL ||
		    CFGetTypeID(owner) != CFStringGetTypeID() ||
		    CFGetTypeID(name) != CFStringGetTypeID()) {
			continue;
		}
		if (CFStringCompare((CFStringRef)owner, CFSTR("WindowManager"), 0) == kCFCompareEqualTo &&
		    CFStringCompare((CFStringRef)name, CFSTR("ShowDesktopOverlay"), 0) == kCFCompareEqualTo) {
			found = 1;
			break;
		}
	}

	CFRelease(windows);
	return found;
}
