#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>
#import <objc/runtime.h>
#import <assert.h>

@interface WoxMockRunningApp : NSObject
@property (nonatomic, assign) pid_t mockPid;
- (pid_t)processIdentifier;
@end

@implementation WoxMockRunningApp
- (pid_t)processIdentifier {
    return self.mockPid;
}
@end

static pid_t gFrontmostPid = 1234;
static NSMutableDictionary *gMockApp = nil;
static NSMutableArray<NSDictionary *> *gPostedKeyDowns = nil;
static void (^gOnKeyPost)(CGKeyCode keyCode, CGEventFlags flags, BOOL isDown) = nil;
static void (^gOnUsleep)(useconds_t usec) = nil;
static void (^gOnSetAttr)(NSMutableDictionary *node, NSString *attr, id value, AXError *errOut) = nil;

@interface NSWorkspace (WoxMockFrontmost)
- (NSRunningApplication *)wox_mockFrontmostApplication;
@end

@implementation NSWorkspace (WoxMockFrontmost)
- (NSRunningApplication *)wox_mockFrontmostApplication {
    if (gFrontmostPid <= 0) {
        return nil;
    }
    WoxMockRunningApp *app = [[[WoxMockRunningApp alloc] init] autorelease];
    app.mockPid = gFrontmostPid;
    return (NSRunningApplication *)app;
}
@end

static void installWorkspaceSwizzle(void) {
    Method orig = class_getInstanceMethod([NSWorkspace class], @selector(frontmostApplication));
    Method mock = class_getInstanceMethod([NSWorkspace class], @selector(wox_mockFrontmostApplication));
    method_exchangeImplementations(orig, mock);
}

static Boolean mockAXIsProcessTrusted(void) {
    return true;
}

static AXUIElementRef mockAXUIElementCreateApplication(pid_t pid) {
    if (pid <= 0 || !gMockApp) {
        return NULL;
    }
    return (AXUIElementRef)CFRetain((__bridge CFTypeRef)gMockApp);
}

static AXError mockAXUIElementSetMessagingTimeout(AXUIElementRef element, float timeoutInSeconds) {
    (void)element;
    (void)timeoutInSeconds;
    return kAXErrorSuccess;
}

static AXError mockAXUIElementCopyAttributeValue(AXUIElementRef element, CFStringRef attribute, CFTypeRef *value) {
    if (!element || !attribute || !value) {
        return kAXErrorInvalidUIElement;
    }
    NSDictionary *node = (__bridge NSDictionary *)element;
    if (node == gMockApp && CFEqual(attribute, kAXFrontmostAttribute)) {
        *value = CFRetain(gFrontmostPid == 1234 ? kCFBooleanTrue : kCFBooleanFalse);
        return kAXErrorSuccess;
    }
    if ([node[@"__dead__"] boolValue]) {
        *value = NULL;
        return kAXErrorInvalidUIElement;
    }
    id item = node[(__bridge NSString *)attribute];
    *value = item ? CFRetain((__bridge CFTypeRef)item) : NULL;
    return item ? kAXErrorSuccess : kAXErrorNoValue;
}

static AXError mockAXUIElementSetAttributeValue(AXUIElementRef element, CFStringRef attribute, CFTypeRef value) {
    if (!element || !attribute) {
        return kAXErrorInvalidUIElement;
    }
    NSMutableDictionary *node = (__bridge NSMutableDictionary *)element;
    if ([node[@"__dead__"] boolValue]) {
        return kAXErrorInvalidUIElement;
    }
    NSString *attrName = (__bridge NSString *)attribute;
    id objcVal = value ? (__bridge id)value : nil;
    if (gOnSetAttr) {
        AXError customErr = kAXErrorSuccess;
        gOnSetAttr(node, attrName, objcVal, &customErr);
        if (customErr != kAXErrorSuccess) {
            return customErr;
        }
    } else if ([node isKindOfClass:[NSMutableDictionary class]] && objcVal) {
        node[attrName] = objcVal;
    }
    NSMutableArray *writes = node[@"__writes__"];
    if (!writes) {
        writes = [NSMutableArray array];
        node[@"__writes__"] = writes;
    }
    [writes addObject:attrName];
    return kAXErrorSuccess;
}

static AXError mockAXUIElementPerformAction(AXUIElementRef element, CFStringRef action) {
    (void)element;
    (void)action;
    return kAXErrorSuccess;
}

static AXError mockAXUIElementGetWindow(AXUIElementRef element, CGWindowID *identifier) {
    (void)element;
    (void)identifier;
    return kAXErrorNoValue;
}

static CGEventSourceRef mockCGEventSourceCreate(CGEventSourceStateID stateID) {
    (void)stateID;
    return NULL;
}

static CGEventRef mockCGEventCreateKeyboardEvent(CGEventSourceRef source, CGKeyCode virtualKey, bool keyDown) {
    (void)source;
    NSMutableDictionary *ev = [[NSMutableDictionary alloc] initWithDictionary:@{
        @"keyCode": @(virtualKey),
        @"isDown": @(keyDown),
        @"flags": @(0ULL),
    }];
    return (CGEventRef)ev;
}

static void mockCGEventSetFlags(CGEventRef event, CGEventFlags flags) {
    if (!event) {
        return;
    }
    NSMutableDictionary *ev = (__bridge NSMutableDictionary *)event;
    ev[@"flags"] = @(flags);
}

static void mockCGEventPost(CGEventTapLocation tap, CGEventRef event) {
    (void)tap;
    if (!event) {
        return;
    }
    NSDictionary *ev = (__bridge NSDictionary *)event;
    CGKeyCode keyCode = (CGKeyCode)[ev[@"keyCode"] unsignedShortValue];
    CGEventFlags flags = (CGEventFlags)[ev[@"flags"] unsignedLongLongValue];
    BOOL isDown = [ev[@"isDown"] boolValue];
    if (isDown) {
        [gPostedKeyDowns addObject:@{@"keyCode": @(keyCode), @"flags": @(flags)}];
    }
    if (gOnKeyPost) {
        gOnKeyPost(keyCode, flags, isDown);
    }
}

static int mockUsleep(useconds_t usec) {
    if (gOnUsleep) {
        gOnUsleep(usec);
    }
    return 0;
}

#define AXIsProcessTrusted mockAXIsProcessTrusted
#define AXUIElementCreateApplication mockAXUIElementCreateApplication
#define AXUIElementSetMessagingTimeout mockAXUIElementSetMessagingTimeout
#define AXUIElementCopyAttributeValue mockAXUIElementCopyAttributeValue
#define AXUIElementSetAttributeValue mockAXUIElementSetAttributeValue
#define AXUIElementPerformAction mockAXUIElementPerformAction
#define AXUIElementGetTypeID CFDictionaryGetTypeID
#define _AXUIElementGetWindow mockAXUIElementGetWindow
#define CGEventSourceCreate mockCGEventSourceCreate
#define CGEventCreateKeyboardEvent mockCGEventCreateKeyboardEvent
#define CGEventSetFlags mockCGEventSetFlags
#define CGEventPost mockCGEventPost
#define usleep mockUsleep
#import "../window_darwin.m"

static void resetFixtureState(void) {
    gFrontmostPid = 1234;
    [gPostedKeyDowns removeAllObjects];
    gOnKeyPost = nil;
    gOnUsleep = nil;
    gOnSetAttr = nil;
    gMockApp = nil;
}

static BOOL hasPostedKey(CGKeyCode keyCode, CGEventFlags flags) {
    for (NSDictionary *ev in gPostedKeyDowns) {
        if ([ev[@"keyCode"] unsignedShortValue] == keyCode &&
            [ev[@"flags"] unsignedLongLongValue] == flags) {
            return YES;
        }
    }
    return NO;
}

static int countPostedKey(CGKeyCode keyCode) {
    int count = 0;
    for (NSDictionary *ev in gPostedKeyDowns) {
        if ([ev[@"keyCode"] unsignedShortValue] == keyCode) {
            count++;
        }
    }
    return count;
}

static NSMutableDictionary *makeGoToSheet(NSString *initialPath) {
    NSMutableDictionary *goToField = [@{
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXTextFieldRole,
        (__bridge NSString *)kAXIdentifierAttribute: @"PathTextField",
        (__bridge NSString *)kAXValueAttribute: initialPath,
    } mutableCopy];
    NSMutableDictionary *sheet = [@{
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXSheetRole,
        (__bridge NSString *)kAXIdentifierAttribute: @"GoToWindow",
        (__bridge NSString *)kAXChildrenAttribute: @[goToField],
        @"__field__": goToField,
    } mutableCopy];
    goToField[(__bridge NSString *)kAXParentAttribute] = sheet;
    return sheet;
}

// Scenario 1: Delayed Go-to-Folder AXSheet appearing after 3 polls with stale previous path.
static void testDelayedSheetReplacesStalePath(void) {
    resetFixtureState();
    NSMutableDictionary *openPanel = [@{
        (__bridge NSString *)kAXIdentifierAttribute: @"open-panel",
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXWindowRole,
        (__bridge NSString *)kAXSubroleAttribute: @"AXDialog",
        (__bridge NSString *)kAXChildrenAttribute: @[],
    } mutableCopy];
    NSMutableDictionary *sheet = makeGoToSheet(@"/Users/old/path");
    NSMutableDictionary *goToField = sheet[@"__field__"];

    gMockApp = [@{
        (__bridge NSString *)kAXFocusedWindowAttribute: openPanel,
    } mutableCopy];

    __block int pollCount = 0;
    __block BOOL sheetOpened = NO;
    gOnKeyPost = ^(CGKeyCode keyCode, CGEventFlags flags, BOOL isDown) {
        if (!isDown) return;
        if (keyCode == woxKeyCodeAnsiG && flags == (kCGEventFlagMaskCommand | kCGEventFlagMaskShift)) {
            sheetOpened = YES;
        } else if (keyCode == woxKeyCodeReturn && flags == 0) {
            goToField[@"__dead__"] = @YES;
            [openPanel removeObjectForKey:@"AXSheets"];
            gMockApp[(__bridge NSString *)kAXFocusedWindowAttribute] = openPanel;
        }
    };
    gOnUsleep = ^(useconds_t usec) {
        (void)usec;
        if (sheetOpened) {
            pollCount++;
            if (pollCount == 3) {
                openPanel[@"AXSheets"] = @[sheet];
                gMockApp[(__bridge NSString *)kAXFocusedWindowAttribute] = sheet;
                gMockApp[(__bridge NSString *)kAXFocusedUIElementAttribute] = goToField;
            }
        }
    };

    assert(navigateFileDialogByPid(1234, "/Users/new/target") == 1);
    assert([goToField[(__bridge NSString *)kAXValueAttribute] isEqualToString:@"/Users/new/target"]);
    assert(hasPostedKey(woxKeyCodeAnsiG, kCGEventFlagMaskCommand | kCGEventFlagMaskShift));
    assert(countPostedKey(woxKeyCodeReturn) == 1);
}

// Scenario 2: save-panel with pre-focused saveAsNameTextField and AXSearchField.
static void testSavePanelDoesNotMutateFilenameOrSearchField(void) {
    resetFixtureState();
    NSMutableDictionary *saveNameField = [@{
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXTextFieldRole,
        (__bridge NSString *)kAXIdentifierAttribute: @"saveAsNameTextField",
        (__bridge NSString *)kAXValueAttribute: @"report.pdf",
    } mutableCopy];
    NSMutableDictionary *searchField = [@{
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXTextFieldRole,
        (__bridge NSString *)kAXSubroleAttribute: @"AXSearchField",
        (__bridge NSString *)kAXValueAttribute: @"query",
    } mutableCopy];
    NSMutableDictionary *savePanel = [@{
        (__bridge NSString *)kAXIdentifierAttribute: @"save-panel",
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXWindowRole,
        (__bridge NSString *)kAXSubroleAttribute: @"AXDialog",
        (__bridge NSString *)kAXChildrenAttribute: @[searchField, saveNameField],
    } mutableCopy];
    saveNameField[(__bridge NSString *)kAXParentAttribute] = savePanel;
    searchField[(__bridge NSString *)kAXParentAttribute] = savePanel;

    NSMutableDictionary *sheet = makeGoToSheet(@"/Users/old/path");
    NSMutableDictionary *goToField = sheet[@"__field__"];

    gMockApp = [@{
        (__bridge NSString *)kAXFocusedWindowAttribute: savePanel,
        (__bridge NSString *)kAXFocusedUIElementAttribute: saveNameField,
    } mutableCopy];

    __block int pollCount = 0;
    __block BOOL sheetOpened = NO;
    gOnKeyPost = ^(CGKeyCode keyCode, CGEventFlags flags, BOOL isDown) {
        if (!isDown) return;
        if (keyCode == woxKeyCodeAnsiG) {
            sheetOpened = YES;
        } else if (keyCode == woxKeyCodeReturn) {
            goToField[@"__dead__"] = @YES;
            [savePanel removeObjectForKey:@"AXSheets"];
        }
    };
    gOnUsleep = ^(useconds_t usec) {
        (void)usec;
        if (sheetOpened && ++pollCount == 2) {
            savePanel[@"AXSheets"] = @[sheet];
            gMockApp[(__bridge NSString *)kAXFocusedUIElementAttribute] = goToField;
        }
    };

    assert(navigateFileDialogByPid(1234, "/Users/new/target") == 1);
    assert([saveNameField[(__bridge NSString *)kAXValueAttribute] isEqualToString:@"report.pdf"]);
    assert([searchField[(__bridge NSString *)kAXValueAttribute] isEqualToString:@"query"]);
    assert(saveNameField[@"__writes__"] == nil);
    assert(searchField[@"__writes__"] == nil);
    assert([goToField[(__bridge NSString *)kAXValueAttribute] isEqualToString:@"/Users/new/target"]);
}

// Scenario 3: Late AppKit overwrite during the 40ms settle window.
static void testLateAppKitOverwriteTriggersRewriteBeforeReturn(void) {
    resetFixtureState();
    NSMutableDictionary *sheet = makeGoToSheet(@"/Users/old/path");
    NSMutableDictionary *goToField = sheet[@"__field__"];
    NSMutableDictionary *openPanel = [@{
        (__bridge NSString *)kAXIdentifierAttribute: @"open-panel",
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXWindowRole,
        (__bridge NSString *)kAXSubroleAttribute: @"AXDialog",
        @"AXSheets": @[sheet],
    } mutableCopy];

    gMockApp = [@{
        (__bridge NSString *)kAXFocusedWindowAttribute: openPanel,
        (__bridge NSString *)kAXFocusedUIElementAttribute: goToField,
    } mutableCopy];

    __block int valueWriteCount = 0;
    gOnSetAttr = ^(NSMutableDictionary *node, NSString *attr, id value, AXError *errOut) {
        *errOut = kAXErrorSuccess;
        if (node == goToField && [attr isEqualToString:(__bridge NSString *)kAXValueAttribute]) {
            valueWriteCount++;
        }
        if (value) {
            node[attr] = value;
        }
    };
    gOnUsleep = ^(useconds_t usec) {
        // Simulate AppKit resetting the field back to its remembered path during the first 40ms settle wait.
        if (usec == 40 * 1000 && valueWriteCount == 1) {
            goToField[(__bridge NSString *)kAXValueAttribute] = @"/Users/old/path";
        }
    };
    gOnKeyPost = ^(CGKeyCode keyCode, CGEventFlags flags, BOOL isDown) {
        (void)flags;
        if (isDown && keyCode == woxKeyCodeReturn) {
            assert([goToField[(__bridge NSString *)kAXValueAttribute] isEqualToString:@"/Users/new/target"]);
            goToField[@"__dead__"] = @YES;
            [openPanel removeObjectForKey:@"AXSheets"];
        }
    };

    assert(navigateFileDialogByPid(1234, "/Users/new/target") == 1);
    assert(valueWriteCount == 2);
    assert(countPostedKey(woxKeyCodeReturn) == 1);
}

// Scenario 4: Write failure / readback mismatch never posts Return and sends Escape.
static void testReadbackMismatchNeverPostsReturnAndCleansUpWithEscape(void) {
    resetFixtureState();
    NSMutableDictionary *sheet = makeGoToSheet(@"/Users/old/path");
    NSMutableDictionary *goToField = sheet[@"__field__"];
    NSMutableDictionary *openPanel = [@{
        (__bridge NSString *)kAXIdentifierAttribute: @"open-panel",
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXWindowRole,
        (__bridge NSString *)kAXSubroleAttribute: @"AXDialog",
        (__bridge NSString *)kAXChildrenAttribute: @[],
    } mutableCopy];

    gMockApp = [@{
        (__bridge NSString *)kAXFocusedWindowAttribute: openPanel,
    } mutableCopy];

    gOnKeyPost = ^(CGKeyCode keyCode, CGEventFlags flags, BOOL isDown) {
        (void)flags;
        if (isDown && keyCode == woxKeyCodeAnsiG) {
            openPanel[@"AXSheets"] = @[sheet];
            gMockApp[(__bridge NSString *)kAXFocusedUIElementAttribute] = goToField;
        }
    };
    gOnSetAttr = ^(NSMutableDictionary *node, NSString *attr, id value, AXError *errOut) {
        (void)value;
        if (node == goToField && [attr isEqualToString:(__bridge NSString *)kAXValueAttribute]) {
            *errOut = kAXErrorCannotComplete;
            return;
        }
        *errOut = kAXErrorSuccess;
    };

    assert(navigateFileDialogByPid(1234, "/Users/new/target") == 0);
    assert(countPostedKey(woxKeyCodeReturn) == 0);
    assert(countPostedKey(woxKeyCodeEscape) == 1);
}

// Scenario 5: Go-to-Folder sheet never appears (timeout) -> never posts Return, returns 0.
static void testSheetTimeoutNeverPostsReturn(void) {
    resetFixtureState();
    NSMutableDictionary *openPanel = [@{
        (__bridge NSString *)kAXIdentifierAttribute: @"open-panel",
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXWindowRole,
        (__bridge NSString *)kAXSubroleAttribute: @"AXDialog",
        (__bridge NSString *)kAXChildrenAttribute: @[],
    } mutableCopy];

    gMockApp = [@{
        (__bridge NSString *)kAXFocusedWindowAttribute: openPanel,
    } mutableCopy];

    assert(navigateFileDialogByPid(1234, "/Users/new/target") == 0);
    assert(countPostedKey(woxKeyCodeAnsiG) == 1);
    assert(countPostedKey(woxKeyCodeReturn) == 0);
}

// Scenario 6: Autocomplete swallows 1st Return and dismisses on 2nd Return.
static void testAutocompleteSwallowsFirstReturnAndRetriesOnce(void) {
    resetFixtureState();
    NSMutableDictionary *sheet = makeGoToSheet(@"/Users/old/path");
    NSMutableDictionary *goToField = sheet[@"__field__"];
    NSMutableDictionary *openPanel = [@{
        (__bridge NSString *)kAXIdentifierAttribute: @"open-panel",
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXWindowRole,
        (__bridge NSString *)kAXSubroleAttribute: @"AXDialog",
        @"AXSheets": @[sheet],
    } mutableCopy];

    gMockApp = [@{
        (__bridge NSString *)kAXFocusedWindowAttribute: openPanel,
        (__bridge NSString *)kAXFocusedUIElementAttribute: goToField,
    } mutableCopy];

    __block int returnCount = 0;
    gOnKeyPost = ^(CGKeyCode keyCode, CGEventFlags flags, BOOL isDown) {
        (void)flags;
        if (isDown && keyCode == woxKeyCodeReturn) {
            returnCount++;
            if (returnCount == 2) {
                goToField[@"__dead__"] = @YES;
                [openPanel removeObjectForKey:@"AXSheets"];
            }
        }
    };

    assert(navigateFileDialogByPid(1234, "/Users/new/target") == 1);
    assert(countPostedKey(woxKeyCodeReturn) == 2);
}

// Scenario 7a: In-window AXPopover where focused element changes inside open-panel.
// Scenario 7b: Focus-loss mid-flight abort via live AXFocusedApplication PID.
static void testInWindowPopoverAndFocusLossAbort(void) {
    resetFixtureState();
    NSMutableDictionary *fileOutline = [@{
        (__bridge NSString *)kAXRoleAttribute: @"AXOutline",
    } mutableCopy];
    NSMutableDictionary *popoverField = [@{
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXTextFieldRole,
        (__bridge NSString *)kAXValueAttribute: @"/Users/old/path",
    } mutableCopy];
    NSMutableDictionary *openPanel = [@{
        (__bridge NSString *)kAXIdentifierAttribute: @"open-panel",
        (__bridge NSString *)kAXRoleAttribute: (__bridge NSString *)kAXWindowRole,
        (__bridge NSString *)kAXSubroleAttribute: @"AXDialog",
        (__bridge NSString *)kAXChildrenAttribute: @[fileOutline],
    } mutableCopy];
    fileOutline[(__bridge NSString *)kAXParentAttribute] = openPanel;
    popoverField[(__bridge NSString *)kAXParentAttribute] = openPanel;

    gMockApp = [@{
        (__bridge NSString *)kAXFocusedWindowAttribute: openPanel,
        (__bridge NSString *)kAXFocusedUIElementAttribute: fileOutline,
    } mutableCopy];

    gOnKeyPost = ^(CGKeyCode keyCode, CGEventFlags flags, BOOL isDown) {
        (void)flags;
        if (!isDown) return;
        if (keyCode == woxKeyCodeAnsiG) {
            gMockApp[(__bridge NSString *)kAXFocusedUIElementAttribute] = popoverField;
        } else if (keyCode == woxKeyCodeReturn) {
            popoverField[@"__dead__"] = @YES;
            gMockApp[(__bridge NSString *)kAXFocusedUIElementAttribute] = fileOutline;
        }
    };

    assert(navigateFileDialogByPid(1234, "/Users/new/target") == 1);
    assert([popoverField[(__bridge NSString *)kAXValueAttribute] isEqualToString:@"/Users/new/target"]);
    assert(countPostedKey(woxKeyCodeReturn) == 1);

    // 7b: focus-loss mid-flight abort
    resetFixtureState();
    gMockApp = [@{
        (__bridge NSString *)kAXFocusedWindowAttribute: openPanel,
        (__bridge NSString *)kAXFocusedUIElementAttribute: fileOutline,
    } mutableCopy];
    gOnUsleep = ^(useconds_t usec) {
        (void)usec;
        gFrontmostPid = 9999; // User or another app stole focus mid-poll.
    };

    assert(navigateFileDialogByPid(1234, "/Users/new/target") == 0);
    assert(countPostedKey(woxKeyCodeReturn) == 0);
}

int main(void) {
    @autoreleasepool {
        installWorkspaceSwizzle();
        gPostedKeyDowns = [[NSMutableArray alloc] init];

        testDelayedSheetReplacesStalePath();
        testSavePanelDoesNotMutateFilenameOrSearchField();
        testLateAppKitOverwriteTriggersRewriteBeforeReturn();
        testReadbackMismatchNeverPostsReturnAndCleansUpWithEscape();
        testSheetTimeoutNeverPostsReturn();
        testAutocompleteSwallowsFirstReturnAndRetriesOnce();
        testInWindowPopoverAndFocusLossAbort();
    }
    return 0;
}
