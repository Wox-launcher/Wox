#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>
#import <assert.h>

static NSDictionary *gMockApp = nil;

Boolean mockAXIsProcessTrusted(void) {
    return true;
}

AXUIElementRef mockAXUIElementCreateApplication(pid_t pid) {
    if (pid <= 0 || !gMockApp) {
        return NULL;
    }
    return (AXUIElementRef)CFRetain((__bridge CFTypeRef)gMockApp);
}

AXError mockAXUIElementSetMessagingTimeout(AXUIElementRef element, float timeoutInSeconds) {
    (void)element;
    (void)timeoutInSeconds;
    return kAXErrorSuccess;
}

AXError mockAXUIElementCopyAttributeValue(AXUIElementRef element, CFStringRef attribute, CFTypeRef *value) {
    if (!element || !attribute || !value) {
        return kAXErrorInvalidUIElement;
    }
    NSDictionary *node = (__bridge NSDictionary *)element;
    id item = node[(__bridge NSString *)attribute];
    *value = item ? CFRetain((__bridge CFTypeRef)item) : NULL;
    return item ? kAXErrorSuccess : kAXErrorNoValue;
}

AXError mockAXUIElementSetAttributeValue(AXUIElementRef element, CFStringRef attribute, CFTypeRef value) {
    (void)value;
    if (!element || !attribute) {
        return kAXErrorInvalidUIElement;
    }
    NSMutableDictionary *node = (__bridge NSMutableDictionary *)element;
    if ([node isKindOfClass:[NSMutableDictionary class]]) {
        NSMutableArray *writes = node[@"__writes__"];
        if (!writes) {
            writes = [NSMutableArray array];
            node[@"__writes__"] = writes;
        }
        [writes addObject:(__bridge NSString *)attribute];
    }
    return kAXErrorSuccess;
}

AXError mockAXUIElementPerformAction(AXUIElementRef element, CFStringRef action) {
    if (!element || !action) {
        return kAXErrorInvalidUIElement;
    }
    NSMutableDictionary *node = (__bridge NSMutableDictionary *)element;
    NSNumber *result = node[@"__raiseResult__"];
    if (result && [(__bridge NSString *)action isEqualToString:(__bridge NSString *)kAXRaiseAction]) {
        return (AXError)[result intValue];
    }
    if ([node isKindOfClass:[NSMutableDictionary class]]) {
        NSMutableArray *actions = node[@"__actions__"];
        if (!actions) {
            actions = [NSMutableArray array];
            node[@"__actions__"] = actions;
        }
        [actions addObject:(__bridge NSString *)action];
    }
    return kAXErrorSuccess;
}

AXError mockAXUIElementGetWindow(AXUIElementRef element, CGWindowID *identifier) {
    if (!element || !identifier) {
        return kAXErrorInvalidUIElement;
    }
    NSDictionary *node = (__bridge NSDictionary *)element;
    NSNumber *windowId = node[@"__windowId__"];
    if (!windowId) {
        return kAXErrorNoValue;
    }
    *identifier = (CGWindowID)[windowId unsignedIntValue];
    return kAXErrorSuccess;
}

#define AXIsProcessTrusted mockAXIsProcessTrusted
#define AXUIElementCreateApplication mockAXUIElementCreateApplication
#define AXUIElementSetMessagingTimeout mockAXUIElementSetMessagingTimeout
#define AXUIElementCopyAttributeValue mockAXUIElementCopyAttributeValue
#define AXUIElementSetAttributeValue mockAXUIElementSetAttributeValue
#define AXUIElementPerformAction mockAXUIElementPerformAction
#define AXUIElementGetTypeID CFDictionaryGetTypeID
#define _AXUIElementGetWindow mockAXUIElementGetWindow
#import "../window_darwin.m"

static NSMutableDictionary *makeWindowNode(CGWindowID windowId, NSString *title) {
    return [@{
        @"__windowId__": @(windowId),
        (__bridge NSString *)kAXTitleAttribute: title,
    } mutableCopy];
}

int main(void) {
    @autoreleasepool {
        NSMutableDictionary *topWindow = makeWindowNode(101, @"Top");
        NSMutableDictionary *focusedPanel = makeWindowNode(202, @"Open Panel");
        NSMutableDictionary *sheetChild = makeWindowNode(303, @"Save Sheet");
        NSMutableDictionary *parentWindow = makeWindowNode(404, @"Browser");
        NSMutableDictionary *mainWindow = makeWindowNode(505, @"Main");
        NSMutableDictionary *mainSheet = makeWindowNode(606, @"Main Sheet");

        sheetChild[(__bridge NSString *)kAXParentAttribute] = parentWindow;
        sheetChild[@"__raiseResult__"] = @(kAXErrorActionUnsupported);
        parentWindow[@"AXSheets"] = @[sheetChild];
        mainWindow[@"AXSheets"] = @[mainSheet];

        gMockApp = @{
            (__bridge NSString *)kAXWindowsAttribute: @[topWindow, parentWindow],
            (__bridge NSString *)kAXFocusedWindowAttribute: focusedPanel,
            (__bridge NSString *)kAXMainWindowAttribute: mainWindow,
        };

        // 1. Top-level window found in kAXWindowsAttribute.
        AXUIElementRef foundTop = copyWindowForId(1234, 101);
        assert(foundTop == (__bridge AXUIElementRef)topWindow);
        CFRelease(foundTop);

        // 2. Focused modal panel found even when absent from kAXWindowsAttribute.
        AXUIElementRef foundFocused = copyWindowForId(1234, 202);
        assert(foundFocused == (__bridge AXUIElementRef)focusedPanel);
        CFRelease(foundFocused);

        // 3. Attached AXSheet found under a window's AXSheets when focusedWindow points elsewhere.
        AXUIElementRef foundSheet = copyWindowForId(1234, 303);
        assert(foundSheet == (__bridge AXUIElementRef)sheetChild);
        CFRelease(foundSheet);

        // 4. kAXMainWindowAttribute and its AXSheets fallback works.
        AXUIElementRef foundMain = copyWindowForId(1234, 505);
        assert(foundMain == (__bridge AXUIElementRef)mainWindow);
        CFRelease(foundMain);
        AXUIElementRef foundMainSheet = copyWindowForId(1234, 606);
        assert(foundMainSheet == (__bridge AXUIElementRef)mainSheet);
        CFRelease(foundMainSheet);

        // 5. Missing non-zero ID must return NULL instead of falling back to another window.
        assert(copyWindowForId(1234, 999) == NULL);

        // 6. Zero ID keeps existing focused window fallback.
        AXUIElementRef foundZero = copyWindowForId(1234, 0);
        assert(foundZero == (__bridge AXUIElementRef)focusedPanel);
        CFRelease(foundZero);

        // 7. activateWindowForManagement succeeds for an AXSheet whose direct kAXRaiseAction
        // returns kAXErrorActionUnsupported, and raises its parent window.
        assert(activateWindowForManagement("303", 1234) == 1);
        assert([parentWindow[@"__actions__"] containsObject:(__bridge NSString *)kAXRaiseAction]);

        // 8. Missing ID returns 0.
        assert(activateWindowForManagement("999", 1234) == 0);
    }
    return 0;
}
