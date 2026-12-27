//go:build darwin && cgo

#import <AppKit/AppKit.h>
#include <string.h>

// Keep absolute paths literal, including URL delimiters in filenames.
char *woxExtensionDefaultApplication(const char *target) {
    @autoreleasepool {
        NSString *value = [NSString stringWithUTF8String:target];
        NSURL *url = value.isAbsolutePath ? [NSURL fileURLWithPath:value] : [NSURL URLWithString:value];
        if (!url.scheme.length) return NULL;
        NSURL *application = [NSWorkspace.sharedWorkspace URLForApplicationToOpenURL:url];
        const char *path = application.path.UTF8String;
        return path ? strdup(path) : NULL;
    }
}
