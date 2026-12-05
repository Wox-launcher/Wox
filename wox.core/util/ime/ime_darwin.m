#import <Cocoa/Cocoa.h>
#include <Carbon/Carbon.h>
#include <CoreServices/CoreServices.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static char *copyCFStringUTF8(CFStringRef value) {
    if (value == NULL) {
        return NULL;
    }
    CFIndex length = CFStringGetLength(value);
    CFIndex maxSize = CFStringGetMaximumSizeForEncoding(length, kCFStringEncodingUTF8) + 1;
    if (maxSize <= 0) {
        return NULL;
    }
    char *buffer = (char *)malloc((size_t)maxSize);
    if (buffer == NULL) {
        return NULL;
    }
    if (!CFStringGetCString(value, buffer, maxSize, kCFStringEncodingUTF8)) {
        free(buffer);
        return NULL;
    }
    return buffer;
}

static char *copyInputSourceID(TISInputSourceRef source) {
    if (source == NULL) {
        return NULL;
    }
    CFStringRef sourceID = (CFStringRef)TISGetInputSourceProperty(source, kTISPropertyInputSourceID);
    return copyCFStringUTF8(sourceID);
}

static TISInputSourceRef copyInputSourceByID(CFStringRef targetID) {
    if (targetID == NULL) {
        return NULL;
    }
    const void *keys[1] = {kTISPropertyInputSourceID};
    const void *values[1] = {targetID};
    CFDictionaryRef filter = CFDictionaryCreate(
        kCFAllocatorDefault,
        keys,
        values,
        1,
        &kCFTypeDictionaryKeyCallBacks,
        &kCFTypeDictionaryValueCallBacks
    );
    if (filter == NULL) {
        return NULL;
    }
    CFArrayRef sources = TISCreateInputSourceList(filter, false);
    CFRelease(filter);
    if (sources == NULL) {
        return NULL;
    }
    TISInputSourceRef matched = NULL;
    if (CFArrayGetCount(sources) > 0) {
        TISInputSourceRef candidate = (TISInputSourceRef)CFArrayGetValueAtIndex(sources, 0);
        if (candidate != NULL) {
            matched = (TISInputSourceRef)CFRetain(candidate);
        }
    }
    CFRelease(sources);
    return matched;
}

// switchToLatinInputMethod switches from a non-Latin or IMK input source to ABC
// (falling back to the active ASCII-capable layout) while releasing all CF refs.
int switchToLatinInputMethod(const char *preferredID, char **fromIDOut, char **toIDOut, int *switchedOut) {
    if (fromIDOut != NULL) {
        *fromIDOut = NULL;
    }
    if (toIDOut != NULL) {
        *toIDOut = NULL;
    }
    if (switchedOut != NULL) {
        *switchedOut = 0;
    }

    int ok = 0;
    TISInputSourceRef current = NULL;
    TISInputSourceRef target = NULL;
    CFStringRef preferredCFID = NULL;

    @try {
        current = TISCopyCurrentKeyboardInputSource();
        if (current == NULL) {
            return 0;
        }
        if (fromIDOut != NULL) {
            *fromIDOut = copyInputSourceID(current);
        }

        CFTypeRef type = TISGetInputSourceProperty(current, kTISPropertyInputSourceType);
        CFTypeRef ascii = TISGetInputSourceProperty(current, kTISPropertyInputSourceIsASCIICapable);
        // Require kTISTypeKeyboardLayout so CJK IMK modes (e.g. SCIM/Rime) that
        // report ASCII capability are still switched to a pure Latin layout.
        if (type != NULL && CFEqual(type, kTISTypeKeyboardLayout) && ascii == kCFBooleanTrue) {
            if (toIDOut != NULL) {
                *toIDOut = copyInputSourceID(current);
            }
            ok = 1;
            return ok;
        }

        if (preferredID != NULL && preferredID[0] != '\0') {
            preferredCFID = CFStringCreateWithCString(kCFAllocatorDefault, preferredID, kCFStringEncodingUTF8);
            if (preferredCFID != NULL) {
                target = copyInputSourceByID(preferredCFID);
            }
        }
        if (target == NULL) {
            target = TISCopyCurrentASCIICapableKeyboardInputSource();
        }
        if (target == NULL) {
            return 0;
        }

        OSStatus status = TISSelectInputSource(target);
        if (status != noErr) {
            return 0;
        }
        if (toIDOut != NULL) {
            *toIDOut = copyInputSourceID(target);
        }
        if (switchedOut != NULL) {
            *switchedOut = 1;
        }
        ok = 1;
    } @catch (NSException *exception) {
        NSLog(@"Exception occurred in switchToLatinInputMethod: %@", [exception name]);
        ok = 0;
    } @finally {
        if (preferredCFID != NULL) {
            CFRelease(preferredCFID);
        }
        if (target != NULL) {
            CFRelease(target);
        }
        if (current != NULL) {
            CFRelease(current);
        }
    }
    return ok;
}

// copyCurrentInputMethodID returns the active input source ID for diagnostics/tests.
char *copyCurrentInputMethodID(void) {
    char *result = NULL;
    @try {
        TISInputSourceRef current = TISCopyCurrentKeyboardInputSource();
        if (current != NULL) {
            result = copyInputSourceID(current);
            CFRelease(current);
        }
    } @catch (NSException *exception) {
        NSLog(@"Exception occurred in copyCurrentInputMethodID: %@", [exception name]);
    }
    return result;
}
