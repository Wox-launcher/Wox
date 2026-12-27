#include "file_dialog_detect_darwin.h"
#include <Cocoa/Cocoa.h>
#include <ScriptingBridge/ScriptingBridge.h>
#include <math.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

typedef struct {
    int x;
    int y;
    int width;
    int height;
} WoxWindowRectC;

typedef struct {
    char id[64];
    WoxWindowRectC bounds;
    WoxWindowRectC workArea;
    int isPrimary;
} WoxDisplayInfoC;

typedef struct {
    char id[64];
    int pid;
    char title[1024];
    WoxWindowRectC bounds;
    WoxDisplayInfoC display;
    int isMinimized;
} WoxManagedWindowC;

extern AXError _AXUIElementGetWindow(AXUIElementRef element, CGWindowID *identifier);

static char* copyPathFromAXValue(CFTypeRef value);
char* getFinderWindowPathByPid(int pid);
int isOpenSaveDialogByPid(int pid);
int isOpenSaveDialogSelectFolderByPid(int pid);

static CFStringRef const woxAXFullScreenAttribute = CFSTR("AXFullScreen");

static void activateRunningApplication(NSRunningApplication *application) {
    if (application == nil) {
        return;
    }

    if (@available(macOS 14.0, *)) {
        [application activateWithOptions:0];
        return;
    }

#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
    [application activateWithOptions:NSApplicationActivateIgnoringOtherApps];
#pragma clang diagnostic pop
}

static int copyApplicationIconPng(NSRunningApplication *application, unsigned char **iconData) {
    if (!application) {
        return 0;
    }

    NSImage *icon = [application icon];
    if (!icon) {
        return 0;
    }

    CGImageRef cgRef = [icon CGImageForProposedRect:NULL context:nil hints:nil];
    NSBitmapImageRep *newRep = [[NSBitmapImageRep alloc] initWithCGImage:cgRef];
    [newRep setSize:[icon size]];
    NSData *pngData = [newRep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
    if (!pngData) {
        return 0;
    }

    NSUInteger length = [pngData length];
    void *buffer = malloc(length);
    if (!buffer) {
        return 0;
    }
    memcpy(buffer, [pngData bytes], length);

    *iconData = buffer;
    return (int)length;
}

int getActiveWindowIcon(unsigned char **iconData) {
    @autoreleasepool {
        NSRunningApplication *activeApp = [[NSWorkspace sharedWorkspace] frontmostApplication];
        return copyApplicationIconPng(activeApp, iconData);
    }
}

int getWindowIconByPid(int pid, unsigned char **iconData) {
    @autoreleasepool {
        if (pid <= 0) {
            return 0;
        }

        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:(pid_t)pid];
        return copyApplicationIconPng(app, iconData);
    }
}

static char* copyApplicationName(NSRunningApplication *application) {
    if (!application) {
        return strdup("");
    }

    NSString *name = [application localizedName];
    if (!name || [name length] == 0) {
        return strdup("");
    }

    return strdup([name UTF8String]);
}

char* getActiveWindowName() {
    @autoreleasepool {
        NSRunningApplication *activeApp = [[NSWorkspace sharedWorkspace] frontmostApplication];
        return copyApplicationName(activeApp);
    }
}

char* getWindowNameByPid(int pid) {
    @autoreleasepool {
        if (pid <= 0) {
            return strdup("");
        }

        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:(pid_t)pid];
        return copyApplicationName(app);
    }
}

char* getProcessBundlePath(int pid) {
    @autoreleasepool {
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        NSString *path = app.bundleURL.path ?: app.executableURL.path;
        return path.length ? strdup(path.UTF8String) : NULL;
    }
}

char* getProcessBundleIdentifier(int pid) {
    @autoreleasepool {
        if (pid <= 0) {
            return strdup("");
        }

        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        if (!app) {
            return strdup("");
        }

        NSString *identifier = [app bundleIdentifier];
        if (identifier && [identifier length] > 0) {
            return strdup([identifier UTF8String]);
        }

        NSString *name = [app localizedName];
        if (name && [name length] > 0) {
            return strdup([name UTF8String]);
        }

        return strdup("");
    }
}

int isProcessIdentityRunning(const char *identity) {
    @autoreleasepool {
        if (!identity || identity[0] == '\0') {
            return 0;
        }

        NSString *target = [NSString stringWithUTF8String:identity];
        if (!target || [target length] == 0) {
            return 0;
        }

        for (NSRunningApplication *app in [[NSWorkspace sharedWorkspace] runningApplications]) {
            NSString *identifier = [app bundleIdentifier];
            if (identifier && [identifier caseInsensitiveCompare:target] == NSOrderedSame) {
                return 1;
            }

            NSString *name = [app localizedName];
            if (name && [name caseInsensitiveCompare:target] == NSOrderedSame) {
                return 1;
            }
        }

        return 0;
    }
}

int getActiveWindowPid() {
    @autoreleasepool {
        NSRunningApplication *activeApp = [[NSWorkspace sharedWorkspace] frontmostApplication];
        if (!activeApp) {
            return -1;
        }

        return [activeApp processIdentifier];
    }
}

static void copyCString(char *dest, size_t destSize, const char *value) {
    if (destSize == 0) {
        return;
    }
    if (!value) {
        dest[0] = '\0';
        return;
    }
    strncpy(dest, value, destSize - 1);
    dest[destSize - 1] = '\0';
}

static CGFloat desktopTopForScreens(NSArray<NSScreen *> *screens) {
    CGFloat desktopTop = 0;
    for (NSScreen *screen in screens) {
        desktopTop = MAX(desktopTop, NSMaxY([screen frame]));
    }
    return desktopTop;
}

// accessibilityToDesktopYOffset maps AX's primary-display top origin into
// Wox's virtual-desktop top origin when another display extends above it.
static CGFloat accessibilityToDesktopYOffset(NSArray<NSScreen *> *screens) {
    NSScreen *primary = [screens firstObject];
    if (!primary) {
        return 0;
    }
    return desktopTopForScreens(screens) - NSMaxY([primary frame]);
}

static WoxWindowRectC rectFromAppKitRect(NSRect rect, CGFloat desktopTop) {
    WoxWindowRectC result;
    result.x = (int)llround(rect.origin.x);
    result.y = (int)llround(desktopTop - NSMaxY(rect));
    result.width = (int)llround(rect.size.width);
    result.height = (int)llround(rect.size.height);
    return result;
}

static WoxWindowRectC rectFromCGPointAndCGSize(CGPoint point, CGSize size) {
    NSArray<NSScreen *> *screens = [NSScreen screens];
    WoxWindowRectC result;
    result.x = (int)llround(point.x);
    result.y = (int)llround(point.y + accessibilityToDesktopYOffset(screens));
    result.width = (int)llround(size.width);
    result.height = (int)llround(size.height);
    return result;
}

static BOOL pointInRect(CGPoint point, WoxWindowRectC rect) {
    return point.x >= rect.x && point.x < rect.x + rect.width && point.y >= rect.y && point.y < rect.y + rect.height;
}

static void fillDisplayInfoFromScreen(NSScreen *screen, BOOL isPrimary, CGFloat desktopTop, WoxDisplayInfoC *outDisplay) {
    NSNumber *screenNumber = [[screen deviceDescription] objectForKey:@"NSScreenNumber"];
    NSString *screenId = [screenNumber stringValue];
    copyCString(outDisplay->id, sizeof(outDisplay->id), [screenId UTF8String]);
    outDisplay->bounds = rectFromAppKitRect([screen frame], desktopTop);
    outDisplay->workArea = rectFromAppKitRect([screen visibleFrame], desktopTop);
    outDisplay->isPrimary = isPrimary ? 1 : 0;
}

static BOOL fillDisplayInfoForRect(WoxWindowRectC windowRect, WoxDisplayInfoC *outDisplay) {
    NSArray<NSScreen *> *screens = [NSScreen screens];
    if ([screens count] == 0) {
        return NO;
    }

    CGFloat desktopTop = desktopTopForScreens(screens);
    CGPoint center = CGPointMake(windowRect.x + windowRect.width / 2.0, windowRect.y + windowRect.height / 2.0);
    NSScreen *primary = [screens firstObject];

    NSScreen *fallback = [screens objectAtIndex:0];
    for (NSScreen *screen in screens) {
        WoxWindowRectC bounds = rectFromAppKitRect([screen frame], desktopTop);
        if (pointInRect(center, bounds)) {
            fillDisplayInfoFromScreen(screen, screen == primary, desktopTop, outDisplay);
            return YES;
        }
    }

    fillDisplayInfoFromScreen(fallback, fallback == primary, desktopTop, outDisplay);
    return YES;
}

static CGWindowID parseWindowId(const char *windowId) {
    if (!windowId || strlen(windowId) == 0) {
        return 0;
    }
    return (CGWindowID)strtoul(windowId, NULL, 10);
}

static BOOL getAXWindowId(AXUIElementRef window, CGWindowID *outWindowId) {
    if (!window || !outWindowId) {
        return NO;
    }
    return _AXUIElementGetWindow(window, outWindowId) == kAXErrorSuccess && *outWindowId != 0;
}

static AXUIElementRef copyMatchingSheetForWindowId(AXUIElementRef parentWindow, CGWindowID targetWindowId) {
    if (!parentWindow || targetWindowId == 0) {
        return NULL;
    }

    CFTypeRef sheetsValue = NULL;
    if (AXUIElementCopyAttributeValue(parentWindow, CFSTR("AXSheets"), &sheetsValue) != kAXErrorSuccess || !sheetsValue) {
        return NULL;
    }

    AXUIElementRef matchedSheet = NULL;
    if (CFGetTypeID(sheetsValue) == CFArrayGetTypeID()) {
        CFArrayRef sheets = (CFArrayRef)sheetsValue;
        CFIndex sheetCount = CFArrayGetCount(sheets);
        for (CFIndex i = 0; i < sheetCount; i++) {
            AXUIElementRef candidate = (AXUIElementRef)CFArrayGetValueAtIndex(sheets, i);
            if (!candidate || CFGetTypeID(candidate) != AXUIElementGetTypeID()) {
                continue;
            }
            CGWindowID candidateId = 0;
            if (getAXWindowId(candidate, &candidateId) && candidateId == targetWindowId) {
                matchedSheet = (AXUIElementRef)CFRetain(candidate);
                break;
            }
        }
    }
    CFRelease(sheetsValue);
    return matchedSheet;
}

static AXUIElementRef copyMatchingWindowOrSheetForId(AXUIElementRef candidate, CGWindowID targetWindowId) {
    if (!candidate || targetWindowId == 0) {
        return NULL;
    }

    CGWindowID candidateId = 0;
    if (getAXWindowId(candidate, &candidateId) && candidateId == targetWindowId) {
        return (AXUIElementRef)CFRetain(candidate);
    }
    return copyMatchingSheetForWindowId(candidate, targetWindowId);
}

static AXUIElementRef copyWindowForId(pid_t pid, CGWindowID targetWindowId) {
    if (pid <= 0) {
        return NULL;
    }

    AXUIElementRef app = AXUIElementCreateApplication(pid);
    if (!app) {
        return NULL;
    }

    AXUIElementRef matchedWindow = NULL;
    if (targetWindowId != 0) {
        // Focused file panels/sheets are often omitted from kAXWindowsAttribute on macOS.
        CFTypeRef focusedValue = NULL;
        if (AXUIElementCopyAttributeValue(app, kAXFocusedWindowAttribute, &focusedValue) == kAXErrorSuccess && focusedValue) {
            if (CFGetTypeID(focusedValue) == AXUIElementGetTypeID()) {
                matchedWindow = copyMatchingWindowOrSheetForId((AXUIElementRef)focusedValue, targetWindowId);
            }
            CFRelease(focusedValue);
        }
        if (matchedWindow) {
            CFRelease(app);
            return matchedWindow;
        }
    }

    CFTypeRef windowsValue = NULL;
    CFIndex windowCount = 0;
    if (AXUIElementCopyAttributeValue(app, kAXWindowsAttribute, &windowsValue) == kAXErrorSuccess && windowsValue && CFGetTypeID(windowsValue) == CFArrayGetTypeID()) {
        CFArrayRef windows = (CFArrayRef)windowsValue;
        windowCount = CFArrayGetCount(windows);
        if (targetWindowId != 0) {
            for (CFIndex i = 0; i < windowCount; i++) {
                AXUIElementRef candidate = (AXUIElementRef)CFArrayGetValueAtIndex(windows, i);
                if (!candidate || CFGetTypeID(candidate) != AXUIElementGetTypeID()) {
                    continue;
                }
                CGWindowID candidateId = 0;
                if (getAXWindowId(candidate, &candidateId) && candidateId == targetWindowId) {
                    matchedWindow = (AXUIElementRef)CFRetain(candidate);
                    break;
                }
            }
            if (!matchedWindow) {
                for (CFIndex i = 0; i < windowCount; i++) {
                    AXUIElementRef candidate = (AXUIElementRef)CFArrayGetValueAtIndex(windows, i);
                    if (!candidate || CFGetTypeID(candidate) != AXUIElementGetTypeID()) {
                        continue;
                    }
                    matchedWindow = copyMatchingSheetForWindowId(candidate, targetWindowId);
                    if (matchedWindow) {
                        break;
                    }
                }
            }
        }
    }

    if (!matchedWindow && targetWindowId != 0) {
        CFTypeRef mainValue = NULL;
        if (AXUIElementCopyAttributeValue(app, kAXMainWindowAttribute, &mainValue) == kAXErrorSuccess && mainValue) {
            if (CFGetTypeID(mainValue) == AXUIElementGetTypeID()) {
                matchedWindow = copyMatchingWindowOrSheetForId((AXUIElementRef)mainValue, targetWindowId);
            }
            CFRelease(mainValue);
        }
    }

    if (!matchedWindow && targetWindowId == 0) {
        CFTypeRef focusedValue = NULL;
        if (AXUIElementCopyAttributeValue(app, kAXFocusedWindowAttribute, &focusedValue) == kAXErrorSuccess && focusedValue) {
            matchedWindow = (AXUIElementRef)focusedValue;
        } else if (windowsValue && windowCount > 0) {
            AXUIElementRef firstWindow = (AXUIElementRef)CFArrayGetValueAtIndex((CFArrayRef)windowsValue, 0);
            matchedWindow = (AXUIElementRef)CFRetain(firstWindow);
        }
    }
    if (windowsValue) {
        CFRelease(windowsValue);
    }

    CFRelease(app);
    return matchedWindow;
}

static BOOL getAXWindowRect(AXUIElementRef window, WoxWindowRectC *outRect) {
    if (!window || !outRect) {
        return NO;
    }

    CFTypeRef positionValue = NULL;
    CFTypeRef sizeValue = NULL;
    CGPoint position = CGPointZero;
    CGSize size = CGSizeZero;

    if (AXUIElementCopyAttributeValue(window, kAXPositionAttribute, &positionValue) != kAXErrorSuccess || !positionValue) {
        return NO;
    }
    if (AXUIElementCopyAttributeValue(window, kAXSizeAttribute, &sizeValue) != kAXErrorSuccess || !sizeValue) {
        CFRelease(positionValue);
        return NO;
    }

    BOOL ok = AXValueGetValue((AXValueRef)positionValue, kAXValueCGPointType, &position) && AXValueGetValue((AXValueRef)sizeValue, kAXValueCGSizeType, &size);
    CFRelease(positionValue);
    CFRelease(sizeValue);

    if (!ok) {
        return NO;
    }

    *outRect = rectFromCGPointAndCGSize(position, size);
    return YES;
}

static void copyAXWindowTitle(AXUIElementRef window, char *dest, size_t destSize) {
    if (!dest || destSize == 0) {
        return;
    }
    dest[0] = '\0';

    if (!window) {
        return;
    }

    CFTypeRef titleValue = NULL;
    if (AXUIElementCopyAttributeValue(window, kAXTitleAttribute, &titleValue) != kAXErrorSuccess || !titleValue) {
        return;
    }

    if (CFGetTypeID(titleValue) == CFStringGetTypeID()) {
        CFStringGetCString((CFStringRef)titleValue, dest, destSize, kCFStringEncodingUTF8);
        dest[destSize - 1] = '\0';
    }
    CFRelease(titleValue);
}

static BOOL readAXWindowMinimized(AXUIElementRef window) {
    if (!window) {
        return NO;
    }

    CFTypeRef minimizedValue = NULL;
    if (AXUIElementCopyAttributeValue(window, kAXMinimizedAttribute, &minimizedValue) != kAXErrorSuccess || !minimizedValue) {
        return NO;
    }

    BOOL minimized = NO;
    if (CFGetTypeID(minimizedValue) == CFBooleanGetTypeID()) {
        minimized = CFBooleanGetValue((CFBooleanRef)minimizedValue);
    }
    CFRelease(minimizedValue);
    return minimized;
}

static int fillManagedWindowFromAXWindow(pid_t pid, AXUIElementRef window, WoxManagedWindowC *outWindow) {
    if (pid <= 0 || !window || !outWindow) {
        return -1;
    }

    CGWindowID windowId = 0;
    if (!getAXWindowId(window, &windowId)) {
        return 0;
    }

    WoxWindowRectC rect;
    if (!getAXWindowRect(window, &rect) || rect.width <= 0 || rect.height <= 0) {
        return 0;
    }

    memset(outWindow, 0, sizeof(WoxManagedWindowC));
    NSString *windowIdString = [NSString stringWithFormat:@"%u", windowId];
    copyCString(outWindow->id, sizeof(outWindow->id), [windowIdString UTF8String]);
    copyAXWindowTitle(window, outWindow->title, sizeof(outWindow->title));
    outWindow->pid = (int)pid;
    outWindow->bounds = rect;
    outWindow->isMinimized = readAXWindowMinimized(window) ? 1 : 0;
    if (!fillDisplayInfoForRect(rect, &outWindow->display)) {
        return -3;
    }
    return 1;
}

static int appendManagedWindowFromAXWindow(pid_t pid, AXUIElementRef window, WoxManagedWindowC **windows, int *count, int *capacity, NSMutableSet<NSNumber *> *seenWindowIds) {
    CGWindowID windowId = 0;
    if (!getAXWindowId(window, &windowId)) {
        return 1;
    }

    NSNumber *windowIdNumber = [NSNumber numberWithUnsignedInt:windowId];
    if ([seenWindowIds containsObject:windowIdNumber]) {
        return 1;
    }

    if (*count >= *capacity) {
        int newCapacity = *capacity == 0 ? 16 : *capacity * 2;
        WoxManagedWindowC *newWindows = (WoxManagedWindowC *)realloc(*windows, sizeof(WoxManagedWindowC) * (size_t)newCapacity);
        if (!newWindows) {
            return -1;
        }
        *windows = newWindows;
        *capacity = newCapacity;
    }

    int result = fillManagedWindowFromAXWindow(pid, window, &(*windows)[*count]);
    if (result == 1) {
        [seenWindowIds addObject:windowIdNumber];
        (*count)++;
    }
    return 1;
}

static BOOL windowRectApproximatelyMatchesTarget(WoxWindowRectC rect, int x, int y, int width, int height) {
    const int tolerance = 2;
    return abs(rect.x - x) <= tolerance &&
           abs(rect.y - y) <= tolerance &&
           abs(rect.width - width) <= tolerance &&
           abs(rect.height - height) <= tolerance;
}

static BOOL setAXWindowPosition(AXUIElementRef window, CGPoint position) {
    AXValueRef positionValue = AXValueCreate(kAXValueCGPointType, &position);
    if (!positionValue) {
        return NO;
    }

    AXError err = AXUIElementSetAttributeValue(window, kAXPositionAttribute, positionValue);
    CFRelease(positionValue);
    return err == kAXErrorSuccess;
}

static BOOL setAXWindowSize(AXUIElementRef window, CGSize size) {
    AXValueRef sizeValue = AXValueCreate(kAXValueCGSizeType, &size);
    if (!sizeValue) {
        return NO;
    }

    AXError err = AXUIElementSetAttributeValue(window, kAXSizeAttribute, sizeValue);
    CFRelease(sizeValue);
    return err == kAXErrorSuccess;
}

static BOOL axWindowMatchesTargetFrame(AXUIElementRef window, int x, int y, int width, int height) {
    WoxWindowRectC rect;
    return getAXWindowRect(window, &rect) && windowRectApproximatelyMatchesTarget(rect, x, y, width, height);
}

// Some apps, notably Finder, adjust AXPosition while applying AXSize. Keep the
// position write last on each attempt so a successful resize does not leave the
// window anchored at an intermediate location.
static BOOL applyAXWindowFrame(AXUIElementRef window, int x, int y, int width, int height) {
    const int maxAttempts = 8;
    const useconds_t settleInterval = 50000;
    NSArray<NSScreen *> *screens = [NSScreen screens];
    CGPoint position = CGPointMake(x, y - accessibilityToDesktopYOffset(screens));
    CGSize size = CGSizeMake(MAX(1, width), MAX(1, height));

    if (axWindowMatchesTargetFrame(window, x, y, width, height)) {
        return YES;
    }

    for (int attempt = 0; attempt < maxAttempts; attempt++) {
        if (!setAXWindowSize(window, size)) {
            return NO;
        }

        if (!setAXWindowPosition(window, position)) {
            return NO;
        }

        if (axWindowMatchesTargetFrame(window, x, y, width, height)) {
            return YES;
        }
        if (attempt + 1 < maxAttempts) {
            usleep(settleInterval);
            if (axWindowMatchesTargetFrame(window, x, y, width, height)) {
                return YES;
            }
        }
    }

    return YES;
}

// readAXWindowFullScreenState reads the undocumented-but-standard Accessibility fullscreen flag.
static BOOL readAXWindowFullScreenState(AXUIElementRef window, BOOL *outFullScreen) {
    if (!window || !outFullScreen) {
        return NO;
    }

    CFTypeRef fullScreenValue = NULL;
    if (AXUIElementCopyAttributeValue(window, woxAXFullScreenAttribute, &fullScreenValue) != kAXErrorSuccess || !fullScreenValue) {
        return NO;
    }

    BOOL ok = NO;
    if (CFGetTypeID(fullScreenValue) == CFBooleanGetTypeID()) {
        *outFullScreen = CFBooleanGetValue((CFBooleanRef)fullScreenValue);
        ok = YES;
    }
    CFRelease(fullScreenValue);
    return ok;
}

// waitForAXWindowFullScreenState gives macOS time to leave the fullscreen Space before resizing.
static BOOL waitForAXWindowFullScreenState(AXUIElementRef window, BOOL expectedFullScreen) {
    const int maxAttempts = 20;
    const useconds_t interval = 50000;

    for (int attempt = 0; attempt < maxAttempts; attempt++) {
        BOOL isFullScreen = NO;
        if (readAXWindowFullScreenState(window, &isFullScreen) && isFullScreen == expectedFullScreen) {
            return YES;
        }
        usleep(interval);
    }
    return NO;
}

// exitAXWindowFullScreenIfNeeded restores fullscreen windows so AX position/size changes can apply.
static BOOL exitAXWindowFullScreenIfNeeded(AXUIElementRef window, BOOL *outExitedFullScreen) {
    if (outExitedFullScreen) {
        *outExitedFullScreen = NO;
    }

    BOOL isFullScreen = NO;
    if (!readAXWindowFullScreenState(window, &isFullScreen) || !isFullScreen) {
        return YES;
    }
    if (outExitedFullScreen) {
        *outExitedFullScreen = YES;
    }

    if (AXUIElementSetAttributeValue(window, woxAXFullScreenAttribute, kCFBooleanFalse) == kAXErrorSuccess && waitForAXWindowFullScreenState(window, NO)) {
        return YES;
    }

    if (readAXWindowFullScreenState(window, &isFullScreen) && !isFullScreen) {
        return YES;
    }

    CFTypeRef fullScreenButtonValue = NULL;
    AXError buttonErr = AXUIElementCopyAttributeValue(window, kAXFullScreenButtonAttribute, &fullScreenButtonValue);
    if (buttonErr != kAXErrorSuccess || !fullScreenButtonValue) {
        if (fullScreenButtonValue) {
            CFRelease(fullScreenButtonValue);
        }
        return NO;
    }

    AXError pressErr = AXUIElementPerformAction((AXUIElementRef)fullScreenButtonValue, kAXPressAction);
    CFRelease(fullScreenButtonValue);
    return pressErr == kAXErrorSuccess && waitForAXWindowFullScreenState(window, NO);
}

// copyWindowAfterFullScreenExit handles macOS recreating the AX window with a new CGWindowID.
static AXUIElementRef copyWindowAfterFullScreenExit(pid_t pid, CGWindowID targetWindowId) {
    const int maxAttempts = 30;
    const useconds_t interval = 50000;

    for (int attempt = 0; attempt < maxAttempts; attempt++) {
        AXUIElementRef window = copyWindowForId(pid, targetWindowId);
        if (window) {
            return window;
        }
        usleep(interval);
    }

    if (targetWindowId == 0) {
        return NULL;
    }

    for (int attempt = 0; attempt < maxAttempts; attempt++) {
        AXUIElementRef window = copyWindowForId(pid, 0);
        if (window) {
            return window;
        }
        usleep(interval);
    }
    return NULL;
}

static CGWindowID getFocusedWindowID(pid_t expectedPID) {
    // kAXFocusedWindowAttribute is supported on application AXUIElements rather than the system-wide element.
    AXUIElementRef app = NULL;
    if (expectedPID > 0) {
        app = AXUIElementCreateApplication(expectedPID);
    } else {
        AXUIElementRef systemWide = AXUIElementCreateSystemWide();
        if (!systemWide) {
            return 0;
        }
        AXError appStatus = AXUIElementCopyAttributeValue(systemWide, kAXFocusedApplicationAttribute, (CFTypeRef *)&app);
        CFRelease(systemWide);
        if (appStatus != kAXErrorSuccess) {
            if (app) {
                CFRelease(app);
            }
            return 0;
        }
    }
    if (!app) {
        return 0;
    }

    AXUIElementSetMessagingTimeout(app, 0.15f);
    AXUIElementRef focusedWindow = NULL;
    AXError status = AXUIElementCopyAttributeValue(app, kAXFocusedWindowAttribute, (CFTypeRef *)&focusedWindow);
    CFRelease(app);
    if (status != kAXErrorSuccess || !focusedWindow) {
        return 0;
    }

    CGWindowID id = 0;
    pid_t owner = 0;
    if (expectedPID <= 0 || (AXUIElementGetPid(focusedWindow, &owner) == kAXErrorSuccess && owner == expectedPID)) {
        getAXWindowId(focusedWindow, &id);
    }
    CFRelease(focusedWindow);
    return id;
}

char *getActiveWindowIdForManagement() {
    @autoreleasepool {
        CGWindowID windowId = getFocusedWindowID(0);
        if (!windowId) {
            return strdup("");
        }

        NSString *windowIdString = [NSString stringWithFormat:@"%u", windowId];
        return strdup([windowIdString UTF8String]);
    }
}

int getActiveWindowIdentity(unsigned int *windowID, char **name) {
    @autoreleasepool {
        NSRunningApplication *activeApp = NSWorkspace.sharedWorkspace.frontmostApplication;
        if (!activeApp) {
            return -1;
        }
        pid_t pid = activeApp.processIdentifier;
        // An app switch between the two APIs must never pair one app's PID with another's window.
        *windowID = AXIsProcessTrusted() ? getFocusedWindowID(pid) : 0;
        *name = copyApplicationName(activeApp);
        return pid;
    }
}

int getManagedWindowForManagement(const char *windowId, int pid, WoxManagedWindowC *outWindow) {
    @autoreleasepool {
        if (!AXIsProcessTrusted()) {
            return -2;
        }
        if (!outWindow) {
            return -1;
        }

        CGWindowID targetWindowId = parseWindowId(windowId);
        AXUIElementRef window = copyWindowForId((pid_t)pid, targetWindowId);
        if (!window) {
            return 0;
        }

        WoxWindowRectC rect;
        if (!getAXWindowRect(window, &rect)) {
            CFRelease(window);
            return -1;
        }

        CGWindowID actualWindowId = targetWindowId;
        if (actualWindowId == 0) {
            getAXWindowId(window, &actualWindowId);
        }

        memset(outWindow, 0, sizeof(WoxManagedWindowC));
        NSString *windowIdString = [NSString stringWithFormat:@"%u", actualWindowId];
        copyCString(outWindow->id, sizeof(outWindow->id), [windowIdString UTF8String]);
        copyAXWindowTitle(window, outWindow->title, sizeof(outWindow->title));
        outWindow->pid = pid;
        outWindow->bounds = rect;
        outWindow->isMinimized = 0;
        if (!fillDisplayInfoForRect(rect, &outWindow->display)) {
            CFRelease(window);
            return -3;
        }

        CFRelease(window);
        return 1;
    }
}

// appendManagedWindowsForPid reads one application's AX window list once and appends every movable window.
static int appendManagedWindowsForPid(pid_t pid, WoxManagedWindowC **windows, int *count, int *capacity, NSMutableSet<NSNumber *> *seenWindowIds, AXError *outAXError, int *outAXWindowCount) {
    if (outAXError) {
        *outAXError = kAXErrorSuccess;
    }
    if (outAXWindowCount) {
        *outAXWindowCount = 0;
    }

    AXUIElementRef app = AXUIElementCreateApplication(pid);
    if (!app) {
        if (outAXError) {
            *outAXError = kAXErrorFailure;
        }
        return 1;
    }

    CFTypeRef windowsValue = NULL;
    AXError windowsErr = AXUIElementCopyAttributeValue(app, kAXWindowsAttribute, &windowsValue);
    if (outAXError) {
        *outAXError = windowsErr;
    }
    CFRelease(app);
    if (windowsErr != kAXErrorSuccess || !windowsValue || CFGetTypeID(windowsValue) != CFArrayGetTypeID()) {
        if (windowsValue) {
            CFRelease(windowsValue);
        }
        return 1;
    }

    CFArrayRef appWindows = (CFArrayRef)windowsValue;
    if (outAXWindowCount) {
        *outAXWindowCount = (int)CFArrayGetCount(appWindows);
    }
    for (CFIndex i = 0; i < CFArrayGetCount(appWindows); i++) {
        AXUIElementRef window = (AXUIElementRef)CFArrayGetValueAtIndex(appWindows, i);
        int appendResult = appendManagedWindowFromAXWindow(pid, window, windows, count, capacity, seenWindowIds);
        if (appendResult < 0) {
            CFRelease(windowsValue);
            return appendResult;
        }
    }
    CFRelease(windowsValue);
    return 1;
}

int listManagedWindowsForManagement(WoxManagedWindowC **outWindows, int *outCount) {
    @autoreleasepool {
        if (!AXIsProcessTrusted()) {
            return -2;
        }
        if (!outWindows || !outCount) {
            return -1;
        }

        *outWindows = NULL;
        *outCount = 0;

        WoxManagedWindowC *windows = NULL;
        int count = 0;
        int capacity = 0;
        NSMutableSet<NSNumber *> *seenWindowIds = [NSMutableSet set];
        NSMutableOrderedSet<NSNumber *> *ownerPids = [NSMutableOrderedSet orderedSet];

        // Use optionAll instead of optionOnScreenOnly so windows on other macOS Spaces
        // or dragged offscreen are still discoverable. Skip the CGWindowLayer filter too:
        // some apps (e.g. Ghostty) place their main window on a non-zero layer, and the
        // Accessibility kAXWindowsAttribute + zero-size guard below already rejects helper
        // windows that previously relied on the layer check.
        CFArrayRef allWindows = CGWindowListCopyWindowInfo(kCGWindowListOptionAll | kCGWindowListExcludeDesktopElements, kCGNullWindowID);
        if (allWindows) {
            NSArray *windowInfos = (__bridge NSArray *)allWindows;
            for (NSDictionary *windowInfo in windowInfos) {
                NSNumber *ownerPid = [windowInfo objectForKey:(__bridge NSString *)kCGWindowOwnerPID];
                if (!ownerPid || [ownerPid intValue] <= 0) {
                    continue;
                }
                [ownerPids addObject:ownerPid];
            }

            for (NSNumber *ownerPid in ownerPids) {
                int appendResult = appendManagedWindowsForPid((pid_t)[ownerPid intValue], &windows, &count, &capacity, seenWindowIds, NULL, NULL);
                if (appendResult < 0) {
                    CFRelease(allWindows);
                    free(windows);
                    return appendResult;
                }
            }
            CFRelease(allWindows);
        }

        *outWindows = windows;
        *outCount = count;
        return 1;
    }
}

int listManagedWindowsForIdentityForManagement(const char *identity, WoxManagedWindowC **outWindows, int *outCount, char *outDiagnostics, int diagnosticsSize) {
    @autoreleasepool {
        copyCString(outDiagnostics, diagnosticsSize > 0 ? (size_t)diagnosticsSize : 0, "");
        if (!AXIsProcessTrusted()) {
            return -2;
        }
        if (!identity || identity[0] == '\0' || !outWindows || !outCount) {
            return -1;
        }

        *outWindows = NULL;
        *outCount = 0;
        NSString *target = [NSString stringWithUTF8String:identity];
        if (!target || [target length] == 0) {
            return -1;
        }

        WoxManagedWindowC *windows = NULL;
        int count = 0;
        int capacity = 0;
        NSMutableSet<NSNumber *> *seenWindowIds = [NSMutableSet set];
        NSMutableArray<NSString *> *diagnostics = [NSMutableArray array];
        for (NSRunningApplication *app in [[NSWorkspace sharedWorkspace] runningApplications]) {
            NSString *identifier = [app bundleIdentifier];
            NSString *name = [app localizedName];
            BOOL matchesIdentity = identifier && [identifier caseInsensitiveCompare:target] == NSOrderedSame;
            BOOL matchesName = name && [name caseInsensitiveCompare:target] == NSOrderedSame;
            if (!matchesIdentity && !matchesName) {
                continue;
            }

            int countBefore = count;
            AXError axError = kAXErrorSuccess;
            int axWindowCount = 0;
            int appendResult = appendManagedWindowsForPid([app processIdentifier], &windows, &count, &capacity, seenWindowIds, &axError, &axWindowCount);
            [diagnostics addObject:[NSString stringWithFormat:@"pid=%d axError=%d axWindows=%d managed=%d",
                                                              [app processIdentifier],
                                                              axError,
                                                              axWindowCount,
                                                              count - countBefore]];
            if (appendResult < 0) {
                free(windows);
                return appendResult;
            }
        }

        if ([diagnostics count] == 0) {
            [diagnostics addObject:@"matches=0"];
        }
        copyCString(outDiagnostics, diagnosticsSize > 0 ? (size_t)diagnosticsSize : 0, [[diagnostics componentsJoinedByString:@";"] UTF8String]);

        *outWindows = windows;
        *outCount = count;
        return 1;
    }
}

void freeManagedWindowsForManagement(WoxManagedWindowC *windows) {
    if (windows) {
        free(windows);
    }
}

int listDisplaysForManagement(WoxDisplayInfoC **outDisplays, int *outCount) {
    @autoreleasepool {
        if (!outDisplays || !outCount) {
            return -1;
        }

        NSArray<NSScreen *> *screens = [NSScreen screens];
        NSUInteger count = [screens count];
        if (count == 0) {
            return -3;
        }

        WoxDisplayInfoC *displays = (WoxDisplayInfoC *)calloc(count, sizeof(WoxDisplayInfoC));
        if (!displays) {
            return -1;
        }

        CGFloat desktopTop = desktopTopForScreens(screens);
        NSScreen *primary = [screens firstObject];
        for (NSUInteger i = 0; i < count; i++) {
            NSScreen *screen = [screens objectAtIndex:i];
            fillDisplayInfoFromScreen(screen, screen == primary, desktopTop, &displays[i]);
        }

        *outDisplays = displays;
        *outCount = (int)count;
        return 1;
    }
}

void freeDisplaysForManagement(WoxDisplayInfoC *displays) {
    if (displays) {
        free(displays);
    }
}

int moveResizeWindowForManagement(const char *windowId, int pid, int x, int y, int width, int height) {
    @autoreleasepool {
        if (!AXIsProcessTrusted()) {
            return -2;
        }

        CGWindowID targetWindowId = parseWindowId(windowId);
        AXUIElementRef window = copyWindowForId((pid_t)pid, targetWindowId);
        if (!window) {
            return 0;
        }

        BOOL exitedFullScreen = NO;
        if (!exitAXWindowFullScreenIfNeeded(window, &exitedFullScreen)) {
            CFRelease(window);
            return -1;
        }

        if (exitedFullScreen) {
            CFRelease(window);
            window = copyWindowAfterFullScreenExit((pid_t)pid, targetWindowId);
            if (!window) {
                return 0;
            }
        }

        NSRunningApplication *application = [NSRunningApplication runningApplicationWithProcessIdentifier:(pid_t)pid];
        activateRunningApplication(application);
        AXUIElementSetAttributeValue(window, kAXMinimizedAttribute, kCFBooleanFalse);

        BOOL frameApplied = applyAXWindowFrame(window, x, y, width, height);
        CFRelease(window);

        if (!frameApplied) {
            return -1;
        }
        return 1;
    }
}

// maximizeWindowForManagement uses the native zoom button so macOS tracks the window as zoomed.
int maximizeWindowForManagement(const char *windowId, int pid) {
    @autoreleasepool {
        if (!AXIsProcessTrusted()) {
            return -2;
        }

        AXUIElementRef window = copyWindowForId((pid_t)pid, parseWindowId(windowId));
        if (!window) {
            return 0;
        }

        NSRunningApplication *application = [NSRunningApplication runningApplicationWithProcessIdentifier:(pid_t)pid];
        activateRunningApplication(application);
        AXUIElementSetAttributeValue(window, kAXMinimizedAttribute, kCFBooleanFalse);

        CFTypeRef zoomButtonValue = NULL;
        AXError zoomButtonErr = AXUIElementCopyAttributeValue(window, kAXZoomButtonAttribute, &zoomButtonValue);
        if (zoomButtonErr != kAXErrorSuccess || !zoomButtonValue) {
            if (zoomButtonValue) {
                CFRelease(zoomButtonValue);
            }
            CFRelease(window);
            return -4;
        }

        AXError pressErr = AXUIElementPerformAction((AXUIElementRef)zoomButtonValue, kAXPressAction);
        CFRelease(zoomButtonValue);
        CFRelease(window);

        if (pressErr != kAXErrorSuccess) {
            return -4;
        }
        return 1;
    }
}

int minimizeWindowForManagement(const char *windowId, int pid) {
    @autoreleasepool {
        if (!AXIsProcessTrusted()) {
            return -2;
        }

        AXUIElementRef window = copyWindowForId((pid_t)pid, parseWindowId(windowId));
        if (!window) {
            return 0;
        }

        AXError err = AXUIElementSetAttributeValue(window, kAXMinimizedAttribute, kCFBooleanTrue);
        CFRelease(window);
        return err == kAXErrorSuccess ? 1 : -1;
    }
}

static BOOL elementHasSubrole(AXUIElementRef element, CFStringRef subrole) {
    CFTypeRef subroleValue = NULL;
    BOOL matched = NO;
    if (AXUIElementCopyAttributeValue(element, kAXSubroleAttribute, &subroleValue) == kAXErrorSuccess && subroleValue) {
        if (CFGetTypeID(subroleValue) == CFStringGetTypeID() && CFStringCompare(subroleValue, subrole, 0) == kCFCompareEqualTo) {
            matched = YES;
        }
        CFRelease(subroleValue);
    }
    return matched;
}

static BOOL elementHasRole(AXUIElementRef element, CFStringRef role) {
    CFTypeRef roleValue = NULL;
    BOOL matched = NO;
    if (AXUIElementCopyAttributeValue(element, kAXRoleAttribute, &roleValue) == kAXErrorSuccess && roleValue) {
        if (CFGetTypeID(roleValue) == CFStringGetTypeID() && CFStringCompare(roleValue, role, 0) == kCFCompareEqualTo) {
            matched = YES;
        }
        CFRelease(roleValue);
    }
    return matched;
}

static BOOL isOpenSaveDialogWindowElement(AXUIElementRef windowElement) {
    if (!windowElement) {
        return NO;
    }

    if (elementHasRole(windowElement, CFSTR("AXSheet"))) {
        return YES;
    }
    if (elementHasSubrole(windowElement, CFSTR("AXDialog")) ||
        elementHasSubrole(windowElement, CFSTR("AXSystemDialog")) ||
        elementHasSubrole(windowElement, CFSTR("AXSheet"))) {
        return YES;
    }

    return NO;
}

// Read a string attribute without transferring ownership to the caller.
static NSString* getAXStringAttribute(AXUIElementRef element, CFStringRef attr) {
    if (!element || !attr) {
        return nil;
    }

    CFTypeRef value = NULL;
    if (AXUIElementCopyAttributeValue(element, attr, &value) != kAXErrorSuccess || !value) {
        if (value) {
            CFRelease(value);
        }
        return nil;
    }

    NSString *result = nil;
    if (CFGetTypeID(value) == CFStringGetTypeID()) {
        // Return an autoreleased Foundation copy because this file is built without ARC.
        result = [NSString stringWithString:(__bridge NSString *)value];
    }
    CFRelease(value);
    return result;
}

// Copy an AX array attribute, rejecting non-CFArray values so CFArrayGetCount cannot trap.
static CFArrayRef copyAXArrayAttribute(AXUIElementRef element, CFStringRef attr) {
    if (!element || !attr) {
        return NULL;
    }

    CFTypeRef value = NULL;
    if (AXUIElementCopyAttributeValue(element, attr, &value) != kAXErrorSuccess || !value) {
        if (value) {
            CFRelease(value);
        }
        return NULL;
    }

    if (CFGetTypeID(value) != CFArrayGetTypeID()) {
        CFRelease(value);
        return NULL;
    }
    return (CFArrayRef)value;
}

BOOL woxIsAppKitFilePanel(AXUIElementRef window) {
    NSString *identifier = getAXStringAttribute(window, kAXIdentifierAttribute);
    return [identifier isEqualToString:@"open-panel"] || [identifier isEqualToString:@"save-panel"];
}

static BOOL isFileListRole(NSString *role) {
    return [role isEqualToString:@"AXOutline"] || [role isEqualToString:@"AXBrowser"] || [role isEqualToString:@"AXTable"];
}

// Inspect panel controls once. Asking AX for list children can materialize
// thousands of file or process rows, none of which describe the panel itself.
static BOOL visitFileDialogControls(AXUIElementRef element, int depth, BOOL (^visit)(AXUIElementRef, NSString *)) {
    if (!element || depth > 8) {
        return NO;
    }

    NSString *role = getAXStringAttribute(element, kAXRoleAttribute);
    if (visit(element, role)) {
        return YES;
    }
    if (depth == 8 || isFileListRole(role) || [role isEqualToString:@"AXList"] ||
        [role isEqualToString:@"AXGrid"] || [role isEqualToString:@"AXRow"] || [role isEqualToString:@"AXCell"]) {
        return NO;
    }

    CFArrayRef children = copyAXArrayAttribute(element, kAXChildrenAttribute);
    if (!children) {
        return NO;
    }
    BOOL found = NO;
    for (CFIndex i = 0; i < CFArrayGetCount(children); i++) {
        AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(children, i);
        if (child && CFGetTypeID(child) == AXUIElementGetTypeID() && visitFileDialogControls(child, depth + 1, visit)) {
            found = YES;
            break;
        }
    }
    CFRelease(children);
    return found;
}

BOOL woxHasFilePickerControls(AXUIElementRef window, BOOL allowSearchField) {
    __block BOOL hasFileList = NO;
    __block BOOL hasInput = NO;
    return visitFileDialogControls(window, 0, ^BOOL(AXUIElementRef element, NSString *role) {
        if (isFileListRole(role)) {
            hasFileList = YES;
        } else if ([role isEqualToString:@"AXComboBox"]) {
            hasInput = YES;
        } else if (!hasInput && [role isEqualToString:@"AXTextField"]) {
            hasInput = allowSearchField || ![getAXStringAttribute(element, kAXSubroleAttribute) isEqualToString:@"AXSearchField"];
        }
        return hasFileList && hasInput;
    });
}

static BOOL isLikelyOpenSaveDialogWindowElement(AXUIElementRef windowElement) {
    if (!windowElement) {
        return NO;
    }
    return woxIsAppKitFilePanel(windowElement) || isOpenSaveDialogWindowElement(windowElement) ||
           woxHasFilePickerControls(windowElement, NO);
}

static AXUIElementRef copyFocusedWindowElement(AXUIElementRef appElement) {
    if (!appElement) {
        return NULL;
    }

    CFTypeRef focusedWindowValue = NULL;
    AXError err = AXUIElementCopyAttributeValue(appElement, kAXFocusedWindowAttribute, &focusedWindowValue);
    if (err != kAXErrorSuccess || !focusedWindowValue || CFGetTypeID(focusedWindowValue) != AXUIElementGetTypeID()) {
        if (focusedWindowValue) {
            CFRelease(focusedWindowValue);
        }
        return NULL;
    }

    return (AXUIElementRef)focusedWindowValue;
}

static AXUIElementRef copyDialogSheetFromWindow(AXUIElementRef parentWindow) {
    if (!parentWindow) {
        return NULL;
    }

    CFArrayRef sheets = copyAXArrayAttribute(parentWindow, CFSTR("AXSheets"));
    if (!sheets) {
        return NULL;
    }

    AXUIElementRef matchedSheet = NULL;
    CFIndex count = CFArrayGetCount(sheets);
    for (CFIndex i = 0; i < count; i++) {
        AXUIElementRef sheet = (AXUIElementRef)CFArrayGetValueAtIndex(sheets, i);
        if (!sheet || CFGetTypeID(sheet) != AXUIElementGetTypeID()) {
            continue;
        }

        if (isLikelyOpenSaveDialogWindowElement(sheet)) {
            matchedSheet = (AXUIElementRef)CFRetain(sheet);
            break;
        }
    }

    CFRelease(sheets);
    return matchedSheet;
}

static AXUIElementRef copyDialogWindowFromAppWindows(AXUIElementRef appElement) {
    if (!appElement) {
        return NULL;
    }

    CFArrayRef windows = copyAXArrayAttribute(appElement, kAXWindowsAttribute);
    if (!windows) {
        return NULL;
    }

    AXUIElementRef matchedWindow = NULL;
    CFIndex count = CFArrayGetCount(windows);
    for (CFIndex i = 0; i < count; i++) {
        AXUIElementRef window = (AXUIElementRef)CFArrayGetValueAtIndex(windows, i);
        if (!window || CFGetTypeID(window) != AXUIElementGetTypeID()) {
            continue;
        }

        if (isLikelyOpenSaveDialogWindowElement(window)) {
            matchedWindow = (AXUIElementRef)CFRetain(window);
            break;
        }

        AXUIElementRef sheet = copyDialogSheetFromWindow(window);
        if (sheet) {
            matchedWindow = sheet;
            break;
        }
    }

    CFRelease(windows);
    return matchedWindow;
}

static AXUIElementRef copyOpenSaveDialogWindowForActiveApp(AXUIElementRef appElement) {
    AXUIElementRef focusedWindow = copyFocusedWindowElement(appElement);
    if (!focusedWindow) {
        return copyDialogWindowFromAppWindows(appElement);
    }

    if (isLikelyOpenSaveDialogWindowElement(focusedWindow)) {
        return focusedWindow;
    }

    AXUIElementRef dialogWindow = copyDialogSheetFromWindow(focusedWindow);
    CFRelease(focusedWindow);
    if (dialogWindow) {
        return dialogWindow;
    }

    return copyDialogWindowFromAppWindows(appElement);
}

static char* normalizeToDirectoryPathCString(char *pathCString) {
    if (!pathCString || pathCString[0] == '\0') {
        if (pathCString) {
            free(pathCString);
        }
        return NULL;
    }

    NSString *path = [NSString stringWithUTF8String:pathCString];
    if (!path || [path length] == 0) {
        free(pathCString);
        return NULL;
    }

    NSFileManager *fileManager = [NSFileManager defaultManager];
    BOOL isDir = NO;
    if ([fileManager fileExistsAtPath:path isDirectory:&isDir]) {
        if (isDir) {
            return pathCString;
        }

        NSString *parent = [path stringByDeletingLastPathComponent];
        if (parent && [parent length] > 0) {
            BOOL parentIsDir = NO;
            if ([fileManager fileExistsAtPath:parent isDirectory:&parentIsDir] && parentIsDir) {
                free(pathCString);
                return strdup([parent UTF8String]);
            }
        }
    }

    free(pathCString);
    return NULL;
}

static char* normalizeToParentDirectoryPathCString(char *pathCString) {
    if (!pathCString || pathCString[0] == '\0') {
        if (pathCString) {
            free(pathCString);
        }
        return NULL;
    }

    NSString *path = [NSString stringWithUTF8String:pathCString];
    if (!path || [path length] == 0) {
        free(pathCString);
        return NULL;
    }

    NSString *parent = [path stringByDeletingLastPathComponent];
    if (!parent || [parent length] == 0) {
        free(pathCString);
        return NULL;
    }

    NSFileManager *fileManager = [NSFileManager defaultManager];
    BOOL isDir = NO;
    if ([fileManager fileExistsAtPath:parent isDirectory:&isDir] && isDir) {
        free(pathCString);
        return strdup([parent UTF8String]);
    }

    free(pathCString);
    return NULL;
}

static char* copyNormalizedPathFromAXAttribute(AXUIElementRef element, CFStringRef attr) {
    if (!element || !attr) {
        return NULL;
    }

    CFTypeRef value = NULL;
    AXError err = AXUIElementCopyAttributeValue(element, attr, &value);
    if (err != kAXErrorSuccess || !value) {
        if (value) {
            CFRelease(value);
        }
        return NULL;
    }

    char *result = normalizeToDirectoryPathCString(copyPathFromAXValue(value));
    CFRelease(value);
    return result;
}

static char* copyParentDirectoryFromAXAttribute(AXUIElementRef element, CFStringRef attr) {
    if (!element || !attr) {
        return NULL;
    }

    CFTypeRef value = NULL;
    AXError err = AXUIElementCopyAttributeValue(element, attr, &value);
    if (err != kAXErrorSuccess || !value) {
        if (value) {
            CFRelease(value);
        }
        return NULL;
    }

    char *result = normalizeToParentDirectoryPathCString(copyPathFromAXValue(value));
    CFRelease(value);
    return result;
}

static char* findDirectoryPathInElementTree(AXUIElementRef element, int depth) {
    if (!element || depth > 10) {
        return NULL;
    }

    CFStringRef attrsToCheck[] = {
        kAXDocumentAttribute,
        kAXValueAttribute,
        CFSTR("AXURL"),
        CFSTR("AXFilename"),
        kAXTitleAttribute
    };
    const size_t attrsCount = sizeof(attrsToCheck) / sizeof(attrsToCheck[0]);
    for (size_t i = 0; i < attrsCount; i++) {
        CFStringRef attr = attrsToCheck[i];
        char *result = NULL;
        if (attr == kAXDocumentAttribute) {
            result = copyNormalizedPathFromAXAttribute(element, attr);
        } else {
            // Non-document values in open/save trees are usually selected item paths.
            // Use their parent directory as the actual current directory.
            result = copyParentDirectoryFromAXAttribute(element, attr);
        }
        if (result) {
            return result;
        }
    }

    CFArrayRef children = copyAXArrayAttribute(element, kAXChildrenAttribute);
    if (!children) {
        return NULL;
    }

    char *foundPath = NULL;
    CFIndex count = CFArrayGetCount(children);
    for (CFIndex i = 0; i < count; i++) {
        AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(children, i);
        if (!child || CFGetTypeID(child) != AXUIElementGetTypeID()) {
            continue;
        }

        foundPath = findDirectoryPathInElementTree(child, depth + 1);
        if (foundPath) {
            break;
        }
    }

    CFRelease(children);
    return foundPath;
}

static char* copyDirectoryPathFromDialogContext(AXUIElementRef dialogWindow, AXUIElementRef appElement) {
    if (dialogWindow) {
        char *result = copyNormalizedPathFromAXAttribute(dialogWindow, kAXDocumentAttribute);
        if (result) {
            return result;
        }

        result = findDirectoryPathInElementTree(dialogWindow, 0);
        if (result) {
            return result;
        }
    }

    if (appElement) {
        CFTypeRef focusedElementValue = NULL;
        if (AXUIElementCopyAttributeValue(appElement, kAXFocusedUIElementAttribute, &focusedElementValue) == kAXErrorSuccess &&
            focusedElementValue &&
            CFGetTypeID(focusedElementValue) == AXUIElementGetTypeID()) {
            AXUIElementRef focusedElement = (AXUIElementRef)focusedElementValue;

            char *result = copyParentDirectoryFromAXAttribute(focusedElement, kAXValueAttribute);
            if (result) {
                CFRelease(focusedElementValue);
                return result;
            }

            result = findDirectoryPathInElementTree(focusedElement, 0);
            CFRelease(focusedElementValue);
            if (result) {
                return result;
            }
        } else if (focusedElementValue) {
            CFRelease(focusedElementValue);
        }
    }

    return NULL;
}


int isOpenSaveDialog() {
    @autoreleasepool {
        NSRunningApplication *activeApp = [[NSWorkspace sharedWorkspace] frontmostApplication];
        if (!activeApp) {
            return 0;
        }

        pid_t pid = [activeApp processIdentifier];
        return isOpenSaveDialogByPid((int)pid);
    }
}

int isOpenSaveDialogByPid(int pid) {
    @autoreleasepool {
        if (!AXIsProcessTrusted() || pid <= 0) {
            return 0;
        }

        AXUIElementRef appElement = AXUIElementCreateApplication(pid);
        if (!appElement) {
            return 0;
        }

        AXUIElementRef dialogWindow = copyOpenSaveDialogWindowForActiveApp(appElement);
        BOOL isDialog = dialogWindow != NULL;
        if (dialogWindow) {
            CFRelease(dialogWindow);
        }
        CFRelease(appElement);
        return isDialog ? 1 : 0;
    }
}

// axStringLooksLikeSelectFolder matches localized Choose Folder chrome.
// Prefer multi-word / localized folder-pick phrases so ordinary Open/Save titles
// that merely mention "folder" are not treated as folder-only.
static BOOL axStringLooksLikeSelectFolder(NSString *text) {
    if (!text || [text length] == 0) {
        return NO;
    }

    NSString *lower = [text lowercaseString];
    NSArray<NSString *> *hints = @[
        @"choose folder",
        @"select folder",
        @"pick folder",
        @"browse for folder",
        @"选择文件夹",
        @"选取文件夹",
        @"选择目录",
        @"フォルダを選択"
    ];
    for (NSString *hint in hints) {
        if ([lower containsString:[hint lowercaseString]]) {
            return YES;
        }
    }
    return NO;
}

// Only explicit folder-picker chrome should hide files in Quick Jump.
static int isOpenSaveDialogSelectFolderWindow(AXUIElementRef dialogWindow) {
    __block BOOL hasFileList = NO;
    __block BOOL folderTitle = axStringLooksLikeSelectFolder(getAXStringAttribute(dialogWindow, kAXTitleAttribute));
    return visitFileDialogControls(dialogWindow, 0, ^BOOL(AXUIElementRef element, NSString *role) {
        if (isFileListRole(role)) {
            hasFileList = YES;
        } else if (!folderTitle && ([role isEqualToString:@"AXButton"] || [role isEqualToString:@"AXDefaultButton"])) {
            folderTitle = axStringLooksLikeSelectFolder(getAXStringAttribute(element, kAXTitleAttribute));
        }
        return hasFileList && folderTitle;
    });
}

int isOpenSaveDialogSelectFolder() {
    @autoreleasepool {
        NSRunningApplication *activeApp = [[NSWorkspace sharedWorkspace] frontmostApplication];
        if (!activeApp) {
            return 0;
        }
        return isOpenSaveDialogSelectFolderByPid((int)[activeApp processIdentifier]);
    }
}

int isOpenSaveDialogSelectFolderByPid(int pid) {
    @autoreleasepool {
        if (!AXIsProcessTrusted() || pid <= 0) {
            return 0;
        }

        AXUIElementRef appElement = AXUIElementCreateApplication(pid);
        if (!appElement) {
            return 0;
        }

        AXUIElementRef dialogWindow = copyOpenSaveDialogWindowForActiveApp(appElement);
        int result = 0;
        if (dialogWindow) {
            result = isOpenSaveDialogSelectFolderWindow(dialogWindow);
            CFRelease(dialogWindow);
        }
        CFRelease(appElement);
        return result;
    }
}


static BOOL axValueMatchesTargetFileName(CFTypeRef value, NSString *targetName) {
    if (!value || !targetName || [targetName length] == 0) {
        return NO;
    }

    NSString *candidate = nil;
    if (CFGetTypeID(value) == CFURLGetTypeID()) {
        candidate = [(__bridge NSURL *)value path];
    } else if (CFGetTypeID(value) == CFStringGetTypeID()) {
        NSString *raw = (__bridge NSString *)value;
        if ([raw hasPrefix:@"file://"]) {
            NSURL *url = [NSURL URLWithString:raw];
            if (url) {
                candidate = [url path];
            }
        }
        if (!candidate) {
            candidate = raw;
        }
    }

    if (!candidate || [candidate length] == 0) {
        return NO;
    }

    NSString *trimmed = [candidate stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceAndNewlineCharacterSet]];
    if ([trimmed length] == 0) {
        return NO;
    }

    if ([trimmed compare:targetName options:NSCaseInsensitiveSearch] == NSOrderedSame) {
        return YES;
    }

    NSString *basename = [trimmed lastPathComponent];
    if (basename && [basename length] > 0 &&
        [basename compare:targetName options:NSCaseInsensitiveSearch] == NSOrderedSame) {
        return YES;
    }

    return NO;
}

static BOOL elementOrDescendantMatchesFileName(AXUIElementRef element, NSString *targetName, int depth) {
    if (!element || !targetName || depth > 8) {
        return NO;
    }

    CFStringRef attrs[] = {
        kAXTitleAttribute,
        kAXValueAttribute,
        CFSTR("AXFilename"),
        kAXDescriptionAttribute
    };
    const size_t attrsCount = sizeof(attrs) / sizeof(attrs[0]);
    for (size_t i = 0; i < attrsCount; i++) {
        CFTypeRef value = NULL;
        AXError err = AXUIElementCopyAttributeValue(element, attrs[i], &value);
        if (err == kAXErrorSuccess && value) {
            BOOL matched = axValueMatchesTargetFileName(value, targetName);
            CFRelease(value);
            if (matched) {
                return YES;
            }
        } else if (value) {
            CFRelease(value);
        }
    }

    CFArrayRef children = copyAXArrayAttribute(element, kAXChildrenAttribute);
    if (!children) {
        return NO;
    }

    BOOL matched = NO;
    CFIndex count = CFArrayGetCount(children);
    for (CFIndex i = 0; i < count; i++) {
        AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(children, i);
        if (!child || CFGetTypeID(child) != AXUIElementGetTypeID()) {
            continue;
        }
        if (elementOrDescendantMatchesFileName(child, targetName, depth + 1)) {
            matched = YES;
            break;
        }
    }

    CFRelease(children);
    return matched;
}

static BOOL selectMatchingRowInListElement(AXUIElementRef listElement, NSString *targetName) {
    if (!listElement || !targetName || [targetName length] == 0) {
        return NO;
    }

    CFArrayRef rows = copyAXArrayAttribute(listElement, CFSTR("AXRows"));
    if (!rows) {
        rows = copyAXArrayAttribute(listElement, kAXChildrenAttribute);
        if (!rows) {
            return NO;
        }
    }

    BOOL selected = NO;
    CFIndex count = CFArrayGetCount(rows);
    for (CFIndex i = 0; i < count; i++) {
        AXUIElementRef row = (AXUIElementRef)CFArrayGetValueAtIndex(rows, i);
        if (!row || CFGetTypeID(row) != AXUIElementGetTypeID()) {
            continue;
        }
        if (!elementOrDescendantMatchesFileName(row, targetName, 0)) {
            continue;
        }

        if (AXUIElementSetAttributeValue(row, kAXSelectedAttribute, kCFBooleanTrue) == kAXErrorSuccess) {
            selected = YES;
        }

        CFTypeRef selectedRow = (CFTypeRef)row;
        CFArrayRef selectedRows = CFArrayCreate(kCFAllocatorDefault, &selectedRow, 1, &kCFTypeArrayCallBacks);
        if (selectedRows) {
            if (AXUIElementSetAttributeValue(listElement, CFSTR("AXSelectedRows"), selectedRows) == kAXErrorSuccess) {
                selected = YES;
            }
            CFRelease(selectedRows);
        }

        AXUIElementSetAttributeValue(row, kAXFocusedAttribute, kCFBooleanTrue);
        break;
    }

    CFRelease(rows);
    return selected;
}

static BOOL selectItemInDialogTreeByName(AXUIElementRef element, NSString *targetName, int depth) {
    if (!element || !targetName || depth > 10) {
        return NO;
    }

    if (elementHasRole(element, CFSTR("AXOutline")) ||
        elementHasRole(element, CFSTR("AXTable")) ||
        elementHasRole(element, CFSTR("AXBrowser"))) {
        if (selectMatchingRowInListElement(element, targetName)) {
            return YES;
        }
    }

    CFArrayRef children = copyAXArrayAttribute(element, kAXChildrenAttribute);
    if (!children) {
        return NO;
    }

    BOOL selected = NO;
    CFIndex count = CFArrayGetCount(children);
    for (CFIndex i = 0; i < count; i++) {
        AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(children, i);
        if (!child || CFGetTypeID(child) != AXUIElementGetTypeID()) {
            continue;
        }
        if (selectItemInDialogTreeByName(child, targetName, depth + 1)) {
            selected = YES;
            break;
        }
    }

    CFRelease(children);
    return selected;
}

int selectInActiveFileDialog(const char* path) {
    @autoreleasepool {
        if (path == NULL) {
            return 0;
        }
        if (!AXIsProcessTrusted()) {
            return 0;
        }

        AXUIElementRef appElement = NULL;
        AXUIElementRef dialogWindow = NULL;
        BOOL selected = NO;

        @try {
            NSString *pathStr = [NSString stringWithUTF8String:path];
            if (!pathStr || [pathStr length] == 0) {
                return 0;
            }

            NSString *targetName = [pathStr lastPathComponent];
            if (!targetName || [targetName length] == 0) {
                return 0;
            }

            NSRunningApplication *activeApp = [[NSWorkspace sharedWorkspace] frontmostApplication];
            if (!activeApp) {
                return 0;
            }

            appElement = AXUIElementCreateApplication([activeApp processIdentifier]);
            if (!appElement) {
                return 0;
            }

            dialogWindow = copyOpenSaveDialogWindowForActiveApp(appElement);
            if (!dialogWindow) {
                return 0;
            }

            AXUIElementPerformAction(dialogWindow, kAXRaiseAction);
            activateRunningApplication(activeApp);
            usleep(80 * 1000);

            selected = selectItemInDialogTreeByName(dialogWindow, targetName, 0);
        } @catch (NSException *exception) {
            selected = NO;
        } @finally {
            if (dialogWindow) {
                CFRelease(dialogWindow);
            }
            if (appElement) {
                CFRelease(appElement);
            }
        }

        return selected ? 1 : 0;
    }
}

static const CGKeyCode woxKeyCodeAnsiG = 5;
static const CGKeyCode woxKeyCodeReturn = 36;
static const CGKeyCode woxKeyCodeEscape = 53;

static BOOL isPidFrontmost(pid_t pid) {
    if (pid <= 0) {
        return NO;
    }
    if (AXIsProcessTrusted()) {
        AXUIElementRef appElement = AXUIElementCreateApplication(pid);
        if (appElement) {
            AXUIElementSetMessagingTimeout(appElement, 1.0f);
            CFTypeRef frontmostValue = NULL;
            AXError err = AXUIElementCopyAttributeValue(appElement, kAXFrontmostAttribute, &frontmostValue);
            CFRelease(appElement);
            if (err == kAXErrorSuccess && frontmostValue) {
                if (CFGetTypeID(frontmostValue) == CFBooleanGetTypeID()) {
                    BOOL isFrontmost = CFBooleanGetValue((CFBooleanRef)frontmostValue);
                    CFRelease(frontmostValue);
                    return isFrontmost;
                }
                CFRelease(frontmostValue);
            } else if (frontmostValue) {
                CFRelease(frontmostValue);
            }
        }
    }
    NSRunningApplication *frontmost = [[NSWorkspace sharedWorkspace] frontmostApplication];
    return frontmost != nil && [frontmost processIdentifier] == pid;
}

int isProcessFrontmost(int pid) {
    @autoreleasepool {
        return isPidFrontmost((pid_t)pid) ? 1 : 0;
    }
}

static BOOL postKeyboardEvent(CGKeyCode keyCode, CGEventFlags flags) {
    // Use a private event source so physically held modifiers cannot bleed into synthetic events.
    CGEventSourceRef source = CGEventSourceCreate(kCGEventSourceStatePrivate);
    CGEventRef keyDown = CGEventCreateKeyboardEvent(source, keyCode, true);
    CGEventRef keyUp = CGEventCreateKeyboardEvent(source, keyCode, false);
    if (!keyDown || !keyUp) {
        if (keyDown) {
            CFRelease(keyDown);
        }
        if (keyUp) {
            CFRelease(keyUp);
        }
        if (source) {
            CFRelease(source);
        }
        return NO;
    }

    CGEventSetFlags(keyDown, flags);
    CGEventSetFlags(keyUp, flags);
    CGEventPost(kCGHIDEventTap, keyDown);
    CGEventPost(kCGHIDEventTap, keyUp);
    CFRelease(keyDown);
    CFRelease(keyUp);
    if (source) {
        CFRelease(source);
    }
    return YES;
}

static AXUIElementRef copyFocusedUIElement(AXUIElementRef appElement) {
    if (!appElement) {
        return NULL;
    }
    CFTypeRef focusedValue = NULL;
    if (AXUIElementCopyAttributeValue(appElement, kAXFocusedUIElementAttribute, &focusedValue) != kAXErrorSuccess || !focusedValue) {
        if (focusedValue) {
            CFRelease(focusedValue);
        }
        return NULL;
    }
    if (CFGetTypeID(focusedValue) != AXUIElementGetTypeID()) {
        CFRelease(focusedValue);
        return NULL;
    }
    return (AXUIElementRef)focusedValue;
}

static BOOL isGoToFolderEditableTextElement(AXUIElementRef element) {
    if (!element) {
        return NO;
    }
    NSString *role = getAXStringAttribute(element, kAXRoleAttribute);
    if (![role isEqualToString:(__bridge NSString *)kAXTextFieldRole] &&
        ![role isEqualToString:(__bridge NSString *)kAXComboBoxRole]) {
        return NO;
    }

    NSString *subrole = getAXStringAttribute(element, kAXSubroleAttribute);
    if ([subrole isEqualToString:@"AXSearchField"] ||
        [subrole isEqualToString:@"AXSecureTextField"]) {
        return NO;
    }

    NSString *identifier = getAXStringAttribute(element, kAXIdentifierAttribute);
    if ([identifier isEqualToString:@"saveAsNameTextField"] ||
        [identifier isEqualToString:@"NameField"] ||
        [identifier isEqualToString:@"TagField"]) {
        return NO;
    }
    return YES;
}

static AXUIElementRef copyEnclosingWindowOrSheet(AXUIElementRef element) {
    if (!element) {
        return NULL;
    }

    AXUIElementRef current = (AXUIElementRef)CFRetain(element);
    for (int hop = 0; hop < 16 && current != NULL; hop++) {
        if (hop > 0) {
            NSString *role = getAXStringAttribute(current, kAXRoleAttribute);
            if ([role isEqualToString:(__bridge NSString *)kAXSheetRole] ||
                [role isEqualToString:(__bridge NSString *)kAXWindowRole]) {
                return current;
            }
        }

        CFTypeRef parentValue = NULL;
        AXError err = AXUIElementCopyAttributeValue(current, kAXParentAttribute, &parentValue);
        CFRelease(current);
        current = NULL;
        if (err != kAXErrorSuccess || !parentValue) {
            if (parentValue) {
                CFRelease(parentValue);
            }
            break;
        }
        if (CFGetTypeID(parentValue) != AXUIElementGetTypeID()) {
            CFRelease(parentValue);
            break;
        }
        current = (AXUIElementRef)parentValue;
    }
    if (current) {
        CFRelease(current);
    }

    CFTypeRef windowValue = NULL;
    if (AXUIElementCopyAttributeValue(element, kAXWindowAttribute, &windowValue) == kAXErrorSuccess && windowValue) {
        if (CFGetTypeID(windowValue) == AXUIElementGetTypeID()) {
            return (AXUIElementRef)windowValue;
        }
        CFRelease(windowValue);
    }
    return NULL;
}

static AXUIElementRef findGoToTextFieldRecursive(AXUIElementRef element, int depth) {
    if (!element || depth > 8) {
        return NULL;
    }

    if (isGoToFolderEditableTextElement(element)) {
        return (AXUIElementRef)CFRetain(element);
    }

    NSString *role = getAXStringAttribute(element, kAXRoleAttribute);
    if (depth == 8 || isFileListRole(role) || [role isEqualToString:@"AXList"] ||
        [role isEqualToString:@"AXGrid"] || [role isEqualToString:@"AXRow"] || [role isEqualToString:@"AXCell"]) {
        return NULL;
    }

    CFArrayRef children = copyAXArrayAttribute(element, kAXChildrenAttribute);
    if (!children) {
        return NULL;
    }

    AXUIElementRef found = NULL;
    CFIndex count = CFArrayGetCount(children);
    for (CFIndex i = 0; i < count; i++) {
        AXUIElementRef child = (AXUIElementRef)CFArrayGetValueAtIndex(children, i);
        if (!child || CFGetTypeID(child) != AXUIElementGetTypeID()) {
            continue;
        }
        found = findGoToTextFieldRecursive(child, depth + 1);
        if (found) {
            break;
        }
    }

    CFRelease(children);
    return found;
}

static AXUIElementRef copyGoToTextFieldFromSheets(AXUIElementRef parentWindow, AXUIElementRef dialogWindow) {
    if (!parentWindow) {
        return NULL;
    }

    CFTypeRef sheetsValue = NULL;
    if (AXUIElementCopyAttributeValue(parentWindow, CFSTR("AXSheets"), &sheetsValue) != kAXErrorSuccess || !sheetsValue) {
        if (sheetsValue) {
            CFRelease(sheetsValue);
        }
        return NULL;
    }

    AXUIElementRef matchedField = NULL;
    if (CFGetTypeID(sheetsValue) == CFArrayGetTypeID()) {
        CFArrayRef sheets = (CFArrayRef)sheetsValue;
        CFIndex count = CFArrayGetCount(sheets);
        for (CFIndex i = 0; i < count; i++) {
            AXUIElementRef sheet = (AXUIElementRef)CFArrayGetValueAtIndex(sheets, i);
            if (!sheet || CFGetTypeID(sheet) != AXUIElementGetTypeID()) {
                continue;
            }
            if ((dialogWindow != NULL && CFEqual(sheet, dialogWindow)) || woxIsAppKitFilePanel(sheet)) {
                continue;
            }
            matchedField = findGoToTextFieldRecursive(sheet, 0);
            if (matchedField) {
                break;
            }
        }
    }

    CFRelease(sheetsValue);
    return matchedField;
}

static AXUIElementRef copyExistingGoToFolderTextField(AXUIElementRef appElement, AXUIElementRef dialogWindow) {
    if (!appElement) {
        return NULL;
    }

    AXUIElementRef focusedWindow = copyFocusedWindowElement(appElement);
    if (focusedWindow) {
        BOOL isDistinctWindow = (dialogWindow == NULL || !CFEqual(focusedWindow, dialogWindow));
        if (isDistinctWindow && !woxIsAppKitFilePanel(focusedWindow) && !woxHasFilePickerControls(focusedWindow, YES)) {
            AXUIElementRef found = findGoToTextFieldRecursive(focusedWindow, 0);
            if (found) {
                CFRelease(focusedWindow);
                return found;
            }
        }
    }

    AXUIElementRef fromDialogSheets = copyGoToTextFieldFromSheets(dialogWindow, dialogWindow);
    if (fromDialogSheets) {
        if (focusedWindow) {
            CFRelease(focusedWindow);
        }
        return fromDialogSheets;
    }

    if (focusedWindow && (dialogWindow == NULL || !CFEqual(focusedWindow, dialogWindow))) {
        AXUIElementRef fromFocusedSheets = copyGoToTextFieldFromSheets(focusedWindow, dialogWindow);
        if (fromFocusedSheets) {
            CFRelease(focusedWindow);
            return fromFocusedSheets;
        }
    }

    if (focusedWindow) {
        CFRelease(focusedWindow);
    }
    return NULL;
}

static AXUIElementRef copyGoToFolderTextFieldAfterShortcut(AXUIElementRef appElement, AXUIElementRef dialogWindow, AXUIElementRef beforeFocused) {
    AXUIElementRef focused = copyFocusedUIElement(appElement);
    if (focused) {
        if (isGoToFolderEditableTextElement(focused)) {
            AXUIElementRef container = copyEnclosingWindowOrSheet(focused);
            BOOL separateContainer = (container != NULL && (dialogWindow == NULL || !CFEqual(container, dialogWindow)) && !woxIsAppKitFilePanel(container));
            BOOL focusChanged = (beforeFocused != NULL && !CFEqual(focused, beforeFocused));
            if (container) {
                CFRelease(container);
            }
            BOOL isGoToPathField = [getAXStringAttribute(focused, kAXIdentifierAttribute) isEqualToString:@"PathTextField"];
            if (separateContainer || focusChanged || isGoToPathField) {
                return focused;
            }
        }
        CFRelease(focused);
    }

    return copyExistingGoToFolderTextField(appElement, dialogWindow);
}

static NSString* normalizeGoToPathForComparison(NSString *raw) {
    if (!raw) {
        return @"";
    }
    NSString *trimmed = [raw stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceAndNewlineCharacterSet]];
    while ([trimmed length] > 1 && [trimmed hasSuffix:@"/"]) {
        trimmed = [trimmed substringToIndex:[trimmed length] - 1];
    }
    return trimmed;
}

static BOOL axElementValueMatchesPath(AXUIElementRef textField, NSString *expectedNormalized) {
    NSString *current = getAXStringAttribute(textField, kAXValueAttribute);
    if (!current) {
        return NO;
    }
    return [normalizeGoToPathForComparison(current) isEqualToString:expectedNormalized];
}

static BOOL writeAndVerifyGoToPath(pid_t pid, AXUIElementRef textField, NSString *targetPath, NSString *expectedNormalized) {
    for (int attempt = 0; attempt < 5; attempt++) {
        if (!isPidFrontmost(pid)) {
            return NO;
        }

        AXUIElementSetAttributeValue(textField, kAXFocusedAttribute, kCFBooleanTrue);
        AXError setErr = AXUIElementSetAttributeValue(textField, kAXValueAttribute, (__bridge CFTypeRef)targetPath);

        CFRange caretRange = CFRangeMake((CFIndex)[targetPath length], 0);
        AXValueRef rangeValue = AXValueCreate(kAXValueCFRangeType, &caretRange);
        if (rangeValue) {
            AXUIElementSetAttributeValue(textField, kAXSelectedTextRangeAttribute, rangeValue);
            CFRelease(rangeValue);
        }

        if (setErr == kAXErrorSuccess && axElementValueMatchesPath(textField, expectedNormalized)) {
            // Let AppKit finish initializing Go-to-Folder autocomplete so it does not overwrite our value.
            usleep(40 * 1000);
            if (!isPidFrontmost(pid)) {
                return NO;
            }
            if (axElementValueMatchesPath(textField, expectedNormalized)) {
                return YES;
            }
        } else {
            usleep(20 * 1000);
        }
    }
    return NO;
}

static BOOL isGoToTextFieldStillActive(AXUIElementRef appElement, AXUIElementRef dialogWindow, AXUIElementRef textField) {
    if (getAXStringAttribute(textField, kAXRoleAttribute) == nil) {
        return NO;
    }

    AXUIElementRef focused = copyFocusedUIElement(appElement);
    if (focused) {
        BOOL sameFocused = CFEqual(focused, textField);
        CFRelease(focused);
        return sameFocused;
    }

    AXUIElementRef existing = copyExistingGoToFolderTextField(appElement, dialogWindow);
    if (existing) {
        CFRelease(existing);
        return YES;
    }
    return NO;
}

int navigateFileDialogByPid(int targetPid, const char *path) {
    @autoreleasepool {
        if (path == NULL || !AXIsProcessTrusted()) {
            return 0;
        }

        NSString *pathStr = [NSString stringWithUTF8String:path];
        if (!pathStr || [pathStr length] == 0) {
            return 0;
        }

        pid_t pid = (pid_t)targetPid;
        if (pid <= 0) {
            NSRunningApplication *activeApp = [[NSWorkspace sharedWorkspace] frontmostApplication];
            pid = activeApp ? [activeApp processIdentifier] : 0;
        }
        if (!isPidFrontmost(pid)) {
            return 0;
        }

        AXUIElementRef appElement = AXUIElementCreateApplication(pid);
        if (!appElement) {
            return 0;
        }
        AXUIElementSetMessagingTimeout(appElement, 1.0f);

        AXUIElementRef beforeDialogWindow = copyOpenSaveDialogWindowForActiveApp(appElement);
        AXUIElementRef beforeFocused = copyFocusedUIElement(appElement);
        AXUIElementRef textField = copyExistingGoToFolderTextField(appElement, beforeDialogWindow);
        BOOL openedSheet = NO;

        if (!textField) {
            if (!postKeyboardEvent(woxKeyCodeAnsiG, kCGEventFlagMaskCommand | kCGEventFlagMaskShift)) {
                if (beforeFocused) CFRelease(beforeFocused);
                if (beforeDialogWindow) CFRelease(beforeDialogWindow);
                CFRelease(appElement);
                return 0;
            }
            openedSheet = YES;

            for (int poll = 0; poll < 60; poll++) {
                usleep(10 * 1000);
                if ((poll % 5) == 0 && !isPidFrontmost(pid)) {
                    if (beforeFocused) CFRelease(beforeFocused);
                    if (beforeDialogWindow) CFRelease(beforeDialogWindow);
                    CFRelease(appElement);
                    return 0;
                }
                textField = copyGoToFolderTextFieldAfterShortcut(appElement, beforeDialogWindow, beforeFocused);
                if (textField) {
                    break;
                }
            }
        }

        if (beforeFocused) {
            CFRelease(beforeFocused);
        }
        if (!textField) {
            if (beforeDialogWindow) CFRelease(beforeDialogWindow);
            CFRelease(appElement);
            return 0;
        }

        NSString *expectedNormalized = normalizeGoToPathForComparison(pathStr);
        if (!writeAndVerifyGoToPath(pid, textField, pathStr, expectedNormalized)) {
            if (openedSheet && isPidFrontmost(pid)) {
                postKeyboardEvent(woxKeyCodeEscape, 0);
            }
            CFRelease(textField);
            if (beforeDialogWindow) CFRelease(beforeDialogWindow);
            CFRelease(appElement);
            return 0;
        }

        int result = 0;
        for (int submitAttempt = 0; submitAttempt < 2; submitAttempt++) {
            if (!isPidFrontmost(pid) || !axElementValueMatchesPath(textField, expectedNormalized)) {
                break;
            }
            if (!postKeyboardEvent(woxKeyCodeReturn, 0)) {
                break;
            }
            for (int poll = 0; poll < 12; poll++) {
                usleep(15 * 1000);
                if (!isGoToTextFieldStillActive(appElement, beforeDialogWindow, textField)) {
                    result = 1;
                    break;
                }
            }
            if (result == 1) {
                break;
            }
        }

        if (result == 0 && isPidFrontmost(pid)) {
            postKeyboardEvent(woxKeyCodeEscape, 0);
        }

        CFRelease(textField);
        if (beforeDialogWindow) {
            CFRelease(beforeDialogWindow);
        }
        CFRelease(appElement);
        return result;
    }
}

int navigateActiveFileDialog(const char* path) {
    return navigateFileDialogByPid(0, path);
}

char* getActiveFileDialogPath() {
    @autoreleasepool {
        if (!AXIsProcessTrusted()) {
            return strdup("");
        }

        NSRunningApplication *activeApp = [[NSWorkspace sharedWorkspace] frontmostApplication];
        if (!activeApp) {
            return strdup("");
        }
        if ([[activeApp bundleIdentifier] isEqualToString:@"com.apple.finder"]) {
            return strdup("");
        }

        AXUIElementRef appElement = AXUIElementCreateApplication([activeApp processIdentifier]);
        if (!appElement) {
            return strdup("");
        }

        AXUIElementRef dialogWindow = copyOpenSaveDialogWindowForActiveApp(appElement);
        if (!dialogWindow) {
            CFRelease(appElement);
            return strdup("");
        }

        char *resolvedPath = copyDirectoryPathFromDialogContext(dialogWindow, appElement);
        if (resolvedPath) {
            CFRelease(dialogWindow);
            CFRelease(appElement);
            return resolvedPath;
        }

        CFRelease(dialogWindow);
        CFRelease(appElement);
        return strdup("");
    }
}

char* getFileDialogPathByPid(int pid) {
    @autoreleasepool {
        if (pid <= 0) {
            return strdup("");
        }
        if (!AXIsProcessTrusted()) {
            return strdup("");
        }
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:(pid_t)pid];
        if (!app) {
            return strdup("");
        }
        if ([[app bundleIdentifier] isEqualToString:@"com.apple.finder"]) {
            return strdup("");
        }

        AXUIElementRef appElement = AXUIElementCreateApplication((pid_t)pid);
        if (!appElement) {
            return strdup("");
        }

        AXUIElementRef dialogWindow = copyOpenSaveDialogWindowForActiveApp(appElement);
        if (!dialogWindow) {
            CFRelease(appElement);
            return strdup("");
        }

        char *resolvedPath = copyDirectoryPathFromDialogContext(dialogWindow, appElement);
        if (resolvedPath) {
            CFRelease(dialogWindow);
            CFRelease(appElement);
            return resolvedPath;
        }

        CFRelease(dialogWindow);
        CFRelease(appElement);
        return strdup("");
    }
}

int activateWindowForManagement(const char *windowId, int pid) {
    @autoreleasepool {
        CGWindowID id = parseWindowId(windowId);
        if (id == 0 || pid <= 0 || !AXIsProcessTrusted()) {
            return 0;
        }
        AXUIElementRef window = copyWindowForId((pid_t)pid, id);
        if (!window) {
            return 0;
        }
        AXUIElementRef app = AXUIElementCreateApplication(pid);
        AXUIElementSetMessagingTimeout(app, 0.15f);
        AXError frontmostErr = AXUIElementSetAttributeValue(app, kAXFrontmostAttribute, kCFBooleanTrue);
        AXUIElementSetAttributeValue(window, kAXMainAttribute, kCFBooleanTrue);
        AXUIElementSetAttributeValue(app, kAXFocusedWindowAttribute, window);
        AXError raised = AXUIElementPerformAction(window, kAXRaiseAction);
        if (raised != kAXErrorSuccess) {
            // Modal sheets/panels often reject direct kAXRaiseAction; try raising their parent window.
            CFTypeRef parentValue = NULL;
            if (AXUIElementCopyAttributeValue(window, kAXParentAttribute, &parentValue) == kAXErrorSuccess && parentValue) {
                if (CFGetTypeID(parentValue) == AXUIElementGetTypeID()) {
                    if (AXUIElementPerformAction((AXUIElementRef)parentValue, kAXRaiseAction) == kAXErrorSuccess) {
                        raised = kAXErrorSuccess;
                    }
                }
                CFRelease(parentValue);
            }
        }
        CFRelease(app);
        CFRelease(window);
        return (raised == kAXErrorSuccess || (raised == kAXErrorActionUnsupported && frontmostErr == kAXErrorSuccess)) ? 1 : 0;
    }
}

int activateWindowByPid(int pid) {
    @autoreleasepool {
        if (pid <= 0) {
            return 0;
        }

        if (!AXIsProcessTrusted()) {
            return 0;
        }

        AXUIElementRef appElement = AXUIElementCreateApplication(pid);
        if (!appElement) {
            return 0;
        }

        NSRunningApplication *runningApp = [NSRunningApplication runningApplicationWithProcessIdentifier:(pid_t)pid];
        activateRunningApplication(runningApp);

        AXError setFrontmostErr = AXUIElementSetAttributeValue(
            appElement,
            kAXFrontmostAttribute,
            kCFBooleanTrue
        );

        CFTypeRef windowsValue = NULL;
        AXError windowsErr = AXUIElementCopyAttributeValue(
            appElement,
            kAXWindowsAttribute,
            &windowsValue
        );
        CFArrayRef windows = (windowsErr == kAXErrorSuccess && windowsValue && CFGetTypeID(windowsValue) == CFArrayGetTypeID())
            ? (CFArrayRef)windowsValue
            : NULL;

        BOOL raised = NO;
        if (windows && CFArrayGetCount(windows) > 0) {
            AXUIElementRef window = (AXUIElementRef)CFArrayGetValueAtIndex(windows, 0);
            if (window && CFGetTypeID(window) == AXUIElementGetTypeID()) {
                AXUIElementSetAttributeValue(window, kAXMainAttribute, kCFBooleanTrue);
                AXUIElementSetAttributeValue(appElement, kAXFocusedWindowAttribute, window);
                AXUIElementPerformAction(window, kAXRaiseAction);
                raised = YES;
            }
        } else {
            AXUIElementRef dialogWindow = copyOpenSaveDialogWindowForActiveApp(appElement);
            if (dialogWindow) {
                AXUIElementSetAttributeValue(dialogWindow, kAXMainAttribute, kCFBooleanTrue);
                AXUIElementSetAttributeValue(appElement, kAXFocusedWindowAttribute, dialogWindow);
                AXUIElementPerformAction(dialogWindow, kAXRaiseAction);
                CFRelease(dialogWindow);
                raised = YES;
            }
        }

        CFIndex windowCount = 0;
        if (windows) {
            windowCount = CFArrayGetCount(windows);
        }
        if (windowsValue) {
            CFRelease(windowsValue);
        }
        CFRelease(appElement);

        if (setFrontmostErr != kAXErrorSuccess) {
            return 0;
        }
        if (raised) {
            return 1;
        }
        return (windowsErr == kAXErrorSuccess && windowCount == 0) ? 1 : 0;
    }
}

int isFinder(int pid) {
    @autoreleasepool {
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        if (app && [[app bundleIdentifier] isEqualToString:@"com.apple.finder"]) {
            return 1;
        }
        return 0;
    }
}

static NSString* getFinderWindowPathValue(id window) {
    id target = nil;
    @try {
        target = [window valueForKey:@"target"];
    } @catch (NSException *exception) {
        target = nil;
    }

    if (!target) {
        return nil;
    }

    id urlValue = nil;
    @try {
        urlValue = [target valueForKey:@"URL"];
    } @catch (NSException *exception) {
        urlValue = nil;
    }

    NSString *path = nil;
    if ([urlValue isKindOfClass:[NSURL class]]) {
        path = [(NSURL *)urlValue path];
    } else if ([urlValue isKindOfClass:[NSString class]]) {
        NSString *stringValue = (NSString *)urlValue;
        if ([stringValue hasPrefix:@"file://"]) {
            NSURL *url = [NSURL URLWithString:stringValue];
            path = [url path];
        } else {
            path = stringValue;
        }
    }

    if (!path || [path length] == 0) {
        return nil;
    }
    return path;
}

static NSString* getFinderWindowNameValue(id window) {
    id nameValue = nil;
    @try {
        nameValue = [window valueForKey:@"name"];
    } @catch (NSException *exception) {
        nameValue = nil;
    }
    if (![nameValue isKindOfClass:[NSString class]]) {
        return nil;
    }
    NSString *name = (NSString *)nameValue;
    if ([name length] == 0) {
        return nil;
    }
    return name;
}

static BOOL finderPathEquals(NSString *left, NSString *right) {
    if (!left || !right) {
        return NO;
    }
    return [[left stringByStandardizingPath] caseInsensitiveCompare:[right stringByStandardizingPath]] == NSOrderedSame;
}

static BOOL finderWindowListContainsPath(NSArray *windowList, NSString *path) {
    if (!windowList || !path || [path length] == 0) {
        return NO;
    }

    for (id window in windowList) {
        NSString *windowPath = getFinderWindowPathValue(window);
        if (!windowPath) {
            continue;
        }
        if (finderPathEquals(windowPath, path)) {
            return YES;
        }
    }

    return NO;
}

char* getActiveFinderWindowPath() {
    @autoreleasepool {
        NSRunningApplication *activeApp = [[NSWorkspace sharedWorkspace] frontmostApplication];
        if (!activeApp || ![[activeApp bundleIdentifier] isEqualToString:@"com.apple.finder"]) {
            return strdup("");
        }
        return getFinderWindowPathByPid((int)[activeApp processIdentifier]);
    }
}

static char* copyPathFromAXValue(CFTypeRef value) {
    if (!value) {
        return strdup("");
    }

    if (CFGetTypeID(value) == CFURLGetTypeID()) {
        CFURLRef url = (CFURLRef)value;
        CFStringRef path = CFURLCopyFileSystemPath(url, kCFURLPOSIXPathStyle);
        if (path) {
            NSString *pathStr = (__bridge NSString *)path;
            char *result = strdup([pathStr UTF8String]);
            CFRelease(path);
            return result;
        }
    }

    if (CFGetTypeID(value) == CFStringGetTypeID()) {
        NSString *stringValue = (__bridge NSString *)value;
        if ([stringValue hasPrefix:@"file://"]) {
            NSURL *url = [NSURL URLWithString:stringValue];
            if (url) {
                NSString *path = [url path];
                if (path && [path length] > 0) {
                    return strdup([path UTF8String]);
                }
            }
        }
        if ([stringValue length] > 0) {
            return strdup([stringValue UTF8String]);
        }
    }

    return strdup("");
}

char* getFinderWindowPathByPid(int pid) {
    @autoreleasepool {
        if (pid <= 0) {
            return strdup("");
        }
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        if (!app || ![[app bundleIdentifier] isEqualToString:@"com.apple.finder"]) {
            return strdup("");
        }
        id finder = [SBApplication applicationWithBundleIdentifier:@"com.apple.finder"];
        if (!finder) {
            return strdup("");
        }

        id windows = [finder valueForKey:@"windows"];
        if (![windows isKindOfClass:[NSArray class]]) {
            return strdup("");
        }

        NSArray *windowList = (NSArray *)windows;
        NSString *focusedTitle = nil;
        NSString *focusedDocumentPath = nil;
        if (AXIsProcessTrusted()) {
            AXUIElementRef appElement = AXUIElementCreateApplication(pid);
            if (appElement) {
                AXUIElementRef window = NULL;
                AXError windowErr = AXUIElementCopyAttributeValue(appElement, kAXFocusedWindowAttribute, (CFTypeRef *)&window);
                if (windowErr == kAXErrorSuccess && window) {
                    CFTypeRef documentValue = NULL;
                    if (AXUIElementCopyAttributeValue(window, kAXDocumentAttribute, &documentValue) == kAXErrorSuccess && documentValue) {
                        char *rawPath = copyPathFromAXValue(documentValue);
                        if (rawPath && rawPath[0] != '\0') {
                            focusedDocumentPath = [[NSString stringWithUTF8String:rawPath] copy];
                        }
                        if (rawPath) {
                            free(rawPath);
                        }
                        CFRelease(documentValue);
                    }

                    CFTypeRef titleValue = NULL;
                    if (AXUIElementCopyAttributeValue(window, kAXTitleAttribute, &titleValue) == kAXErrorSuccess && titleValue) {
                        if (CFGetTypeID(titleValue) == CFStringGetTypeID()) {
                            focusedTitle = [(__bridge NSString *)titleValue copy];
                        }
                        CFRelease(titleValue);
                    }
                    CFRelease(window);
                }
                CFRelease(appElement);
            }
        }

        if (focusedDocumentPath && [focusedDocumentPath length] > 0) {
            if (finderWindowListContainsPath(windowList, focusedDocumentPath)) {
                return strdup([focusedDocumentPath UTF8String]);
            }

            NSString *parent = [focusedDocumentPath stringByDeletingLastPathComponent];
            if (parent && [parent length] > 0 && finderWindowListContainsPath(windowList, parent)) {
                return strdup([parent UTF8String]);
            }
        }

        if (focusedTitle) {
            for (id window in windowList) {
                NSString *name = getFinderWindowNameValue(window);
                if (!name) {
                    continue;
                }
                if (![name isEqualToString:focusedTitle]) {
                    continue;
                }
                NSString *path = getFinderWindowPathValue(window);
                if (path) {
                    return strdup([path UTF8String]);
                }
            }
        }

        return strdup("");
    }
}

int selectInFinder(const char* path) {
    @autoreleasepool {
        if (path == NULL) {
            return 0;
        }
        NSString *pathStr = [NSString stringWithUTF8String:path];
        if (!pathStr || [pathStr length] == 0) {
            return 0;
        }

        // Check if the file/folder exists
        BOOL isDir = NO;
        if (![[NSFileManager defaultManager] fileExistsAtPath:pathStr isDirectory:&isDir]) {
            return 0;
        }

        // Use AppleScript to reveal the item in the frontmost Finder window
        // 'reveal' navigates to the parent folder and selects the item
        NSString *escapedPath = [pathStr stringByReplacingOccurrencesOfString:@"\"" withString:@"\\\""];
        NSString *script = [NSString stringWithFormat:
            @"tell application \"Finder\"\n"
            @"  activate\n"
            @"  reveal POSIX file \"%@\"\n"
            @"end tell", escapedPath];
        
        NSAppleScript *appleScript = [[NSAppleScript alloc] initWithSource:script];
        NSDictionary *errorInfo = nil;
        [appleScript executeAndReturnError:&errorInfo];
        
        if (errorInfo) {
            return 0;
        }
        
        return 1;
    }
}

int navigateInFinder(const char* path) {
    @autoreleasepool {
        if (path == NULL) {
            return 0;
        }

        NSString *pathStr = [NSString stringWithUTF8String:path];
        if (!pathStr || [pathStr length] == 0) {
            return 0;
        }

        BOOL isDir = NO;
        if (![[NSFileManager defaultManager] fileExistsAtPath:pathStr isDirectory:&isDir] || !isDir) {
            return 0;
        }

        NSString *escapedPath = [pathStr stringByReplacingOccurrencesOfString:@"\"" withString:@"\\\""];
        NSString *script = [NSString stringWithFormat:
            @"tell application \"Finder\"\n"
            @"  activate\n"
            @"  if (count of Finder windows) > 0 then\n"
            @"    set target of front Finder window to (POSIX file \"%@\" as alias)\n"
            @"  else\n"
            @"    open POSIX file \"%@\"\n"
            @"  end if\n"
            @"end tell", escapedPath, escapedPath];

        NSAppleScript *appleScript = [[NSAppleScript alloc] initWithSource:script];
        NSDictionary *errorInfo = nil;
        [appleScript executeAndReturnError:&errorInfo];
        if (errorInfo) {
            return 0;
        }

        return 1;
    }
}
