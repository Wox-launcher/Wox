#import <Cocoa/Cocoa.h>
#import <Foundation/Foundation.h>
#import <ImageIO/ImageIO.h>
#import <errno.h>
#import <fcntl.h>
#import <limits.h>
#import <unistd.h>

static NSInteger lastChangeCount = 0;

long long GetClipboardChangeCount() {
    @autoreleasepool {
        return (long long)[[NSPasteboard generalPasteboard] changeCount];
    }
}

// GetAppDisplayName returns the localized display name of an app bundle without a trailing ".app".
char* GetAppDisplayName(const char *path) {
    if (path == NULL) {
        return NULL;
    }
    @autoreleasepool {
        @try {
            NSString *nsPath = [NSString stringWithUTF8String:path];
            if (nsPath == nil || [nsPath length] == 0) {
                return NULL;
            }
            NSString *name = [[NSFileManager defaultManager] displayNameAtPath:nsPath];
            if (name == nil || [name length] == 0) {
                return NULL;
            }
            if ([name hasSuffix:@".app"]) {
                name = [name substringToIndex:[name length] - 4];
            }
            const char *utf8 = [name UTF8String];
            return utf8 != NULL ? strdup(utf8) : NULL;
        }
        @catch (NSException *exception) {
            return NULL;
        }
    }
}

_Bool hasClipboardChanged() {
    @autoreleasepool {
        NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
        NSInteger currentChangeCount = [pasteboard changeCount];

        if (currentChangeCount != lastChangeCount) {
            lastChangeCount = currentChangeCount;
            return 1;
        }

        return 0;
    }
}

// IsClipboardSensitive reports whether the general pasteboard carries macOS
// concealed or transient markers without reading promised item payloads.
_Bool IsClipboardSensitive() {
    @autoreleasepool {
        @try {
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            NSArray<NSPasteboardType> *sensitiveTypes = @[
                @"org.nspasteboard.ConcealedType",
                @"org.nspasteboard.TransientType",
            ];
            if ([pasteboard availableTypeFromArray:sensitiveTypes] != nil) {
                return 1;
            }
            for (NSPasteboardItem *item in [pasteboard pasteboardItems]) {
                if ([item availableTypeFromArray:sensitiveTypes] != nil) {
                    return 1;
                }
            }
            return 0;
        }
        @catch (NSException *exception) {
            return 0;
        }
    }
}

// GetClipboardContentType returns 0=empty, 1=text, 2=image, 3=file
int GetClipboardContentType() {
    @autoreleasepool {
        NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];

        // Remote URLs such as Safari address-bar copies are also readable as NSURL.
        // Restrict this branch to file URLs so their accompanying text stays text.
        if ([pasteboard availableTypeFromArray:@[NSPasteboardTypeFileURL]] != nil) {
            return 3;
        }

        // Check for image types
        NSArray *imageTypes = [NSArray arrayWithObjects:NSPasteboardTypePNG, NSPasteboardTypeTIFF, nil];
        if ([pasteboard availableTypeFromArray:imageTypes] != nil) {
            return 2;
        }

        // Check for text
        if ([pasteboard availableTypeFromArray:[NSArray arrayWithObject:NSPasteboardTypeString]] != nil) {
            return 1;
        }

        return 0;
    }
}

char* GetClipboardText() {
    @autoreleasepool {
        @try {
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            NSString *string = [pasteboard stringForType:NSPasteboardTypeString];

            if (string != nil) {
                const char *utf8 = [string UTF8String];
                return utf8 != NULL ? strdup(utf8) : NULL;
            } else {
                return NULL;
            }
        }
        @catch (NSException *exception) {
            NSLog(@"Exception occurred in GetClipboardText: %@", [exception name]);
            return NULL;
        }
    }
}

char* GetAllClipboardFilePaths() {
    @autoreleasepool {
        NSMutableString *allPaths = nil;
        @try {
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            NSArray *classArray = [NSArray arrayWithObject:[NSURL class]];
            NSDictionary *options = @{NSPasteboardURLReadingFileURLsOnlyKey: @YES};

            if ([pasteboard availableTypeFromArray:@[NSPasteboardTypeFileURL]] == nil) {
                return NULL; // No file in clipboard
            }

            NSArray *urls = [pasteboard readObjectsForClasses:classArray options:options];
            if (urls == nil || [urls count] == 0) {
                return NULL;
            }

            allPaths = [[NSMutableString alloc] init];
            for (NSURL *url in urls) {
                [allPaths appendString:[url path]];
                [allPaths appendString:@"\n"];
            }

            const char *utf8 = [allPaths UTF8String];
            return utf8 != NULL ? strdup(utf8) : NULL;
        }
        @catch (NSException *exception) {
            NSLog(@"Exception occurred in GetAllClipboardFilePaths: %@", [exception name]);
            return NULL;
        }
        @finally {
            [allPaths release];
        }
    }
}

unsigned char *GetClipboardImage(size_t *length) {
    @autoreleasepool {
        NSImage *image = nil;
        @try {
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            image = [[NSImage alloc] initWithPasteboard:pasteboard];
            if (image == nil) {
                return NULL;
            }

            NSData *tiffData = [image TIFFRepresentation];
            if (tiffData == nil) {
                return NULL;
            }
            NSBitmapImageRep *imageRep = [NSBitmapImageRep imageRepWithData:tiffData];
            if (imageRep == nil) {
                return NULL;
            }
            NSDictionary *imageProps = [NSDictionary dictionaryWithObject:[NSNumber numberWithFloat:1.0] forKey:NSImageCompressionFactor];
            NSData *pngData = [imageRep representationUsingType:NSBitmapImageFileTypePNG properties:imageProps];
            if (pngData == nil || [pngData length] == 0 || [pngData bytes] == NULL) {
                return NULL;
            }

            *length = [pngData length];
            unsigned char *bytes = (unsigned char *)malloc(*length);
            if (bytes == NULL) {
                return NULL;
            }
            memcpy(bytes, [pngData bytes], *length);

            return bytes;
        }
        @catch (NSException *exception) {
            NSLog(@"Exception occurred in GetClipboardImage: %@", [exception name]);
            return NULL;
        }
        @finally {
            [image release];
        }
    }
}

unsigned char *GetClipboardImageSnapshot(size_t *length, int *tiff) {
    if (tiff != NULL) {
        *tiff = 0;
    }
    @autoreleasepool {
        @try {
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            // Preserve encoded bytes; Go validates dimensions before decoding off the UI thread.
            NSData *imageData = [pasteboard dataForType:NSPasteboardTypePNG];
            if (imageData == nil) {
                imageData = [pasteboard dataForType:NSPasteboardTypeTIFF];
                *tiff = imageData != nil;
            }
            if (imageData == nil) {
                imageData = [pasteboard dataForType:@"public.jpeg"];
            }
            if (imageData == nil) {
                imageData = [pasteboard dataForType:@"com.compuserve.gif"];
            }
            if (imageData == nil || [imageData length] == 0 || [imageData bytes] == NULL) {
                return NULL;
            }
            *length = [imageData length];
            unsigned char *bytes = (unsigned char *)malloc(*length);
            if (bytes == NULL) {
                return NULL;
            }
            memcpy(bytes, [imageData bytes], *length);

            return bytes;
        }
        @catch (NSException *exception) {
            return NULL;
        }
    }
}

// CaptureClipboardImageSnapshot either spills large pasteboard payloads straight to stagePath
// or returns small payloads in memory, avoiding a Go heap copy for desktop-sized images.
int CaptureClipboardImageSnapshot(const char *stagePath, size_t spillThreshold, unsigned char **outData, size_t *outLength, int *outTIFF, int *outStaged, int *outWidth, int *outHeight) {
    if (outData != NULL) *outData = NULL;
    if (outLength != NULL) *outLength = 0;
    if (outTIFF != NULL) *outTIFF = 0;
    if (outStaged != NULL) *outStaged = 0;
    if (outWidth != NULL) *outWidth = 0;
    if (outHeight != NULL) *outHeight = 0;
    @autoreleasepool {
        @try {
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            NSData *imageData = [pasteboard dataForType:NSPasteboardTypePNG];
            int isTIFF = 0;
            if (imageData == nil) {
                imageData = [pasteboard dataForType:NSPasteboardTypeTIFF];
                isTIFF = imageData != nil;
            }
            if (imageData == nil) {
                imageData = [pasteboard dataForType:@"public.jpeg"];
            }
            if (imageData == nil) {
                imageData = [pasteboard dataForType:@"com.compuserve.gif"];
            }
            if (imageData == nil || [imageData length] == 0 || [imageData bytes] == NULL) {
                return 0;
            }
            if (isTIFF) {
                CGImageSourceRef source = CGImageSourceCreateWithData((CFDataRef)imageData, NULL);
                if (!source) return 0;
                NSDictionary *properties = (NSDictionary *)CGImageSourceCopyPropertiesAtIndex(source, 0, NULL);
                NSInteger w = [properties[(NSString *)kCGImagePropertyPixelWidth] integerValue];
                NSInteger h = [properties[(NSString *)kCGImagePropertyPixelHeight] integerValue];
                [properties release];
                CFRelease(source);
                if (w <= 0 || w > INT_MAX || h <= 0 || h > INT_MAX) return 0;
                if (outTIFF != NULL) *outTIFF = 1;
                if (outWidth != NULL) *outWidth = (int)w;
                if (outHeight != NULL) *outHeight = (int)h;
            }

            size_t len = [imageData length];
            if (stagePath != NULL && len >= spillThreshold) {
                int fd = open(stagePath, O_WRONLY | O_CREAT | O_TRUNC, 0600);
                if (fd >= 0) {
                    const unsigned char *ptr = (const unsigned char *)[imageData bytes];
                    size_t remaining = len;
                    BOOL writeOK = YES;
                    while (remaining > 0) {
                        ssize_t written = write(fd, ptr, remaining);
                        if (written < 0) {
                            if (errno == EINTR) continue;
                            writeOK = NO;
                            break;
                        }
                        ptr += written;
                        remaining -= (size_t)written;
                    }
                    if (close(fd) != 0) {
                        writeOK = NO;
                    }
                    if (writeOK) {
                        if (outLength != NULL) *outLength = len;
                        if (outStaged != NULL) *outStaged = 1;
                        return 1;
                    }
                    unlink(stagePath);
                }
            }

            unsigned char *bytes = (unsigned char *)malloc(len);
            if (bytes == NULL) {
                return 0;
            }
            memcpy(bytes, [imageData bytes], len);
            if (outData != NULL) *outData = bytes;
            else free(bytes);
            if (outLength != NULL) *outLength = len;
            return 1;
        }
        @catch (NSException *exception) {
            return 0;
        }
    }
}

// ImageIO reads the TIFF directory without instantiating a desktop-sized bitmap.
int GetClipboardSnapshotDimensions(const unsigned char *data, size_t length, int *width, int *height) {
    @autoreleasepool {
        NSData *bytes = [NSData dataWithBytesNoCopy:(void *)data length:length freeWhenDone:NO];
        CGImageSourceRef source = CGImageSourceCreateWithData((CFDataRef)bytes, NULL);
        if (!source) return 0;
        NSDictionary *properties = (NSDictionary *)CGImageSourceCopyPropertiesAtIndex(source, 0, NULL);
        NSInteger w = [properties[(NSString *)kCGImagePropertyPixelWidth] integerValue];
        NSInteger h = [properties[(NSString *)kCGImagePropertyPixelHeight] integerValue];
        [properties release];
        CFRelease(source);
        if (w <= 0 || w > INT_MAX || h <= 0 || h > INT_MAX) return 0;
        *width = (int)w;
        *height = (int)h;
        return 1;
    }
}

// Use AppKit's existing TIFF-to-PNG conversion on the immutable clipboard snapshot.
unsigned char *DecodeClipboardSnapshot(const unsigned char *data, size_t length, size_t *outputLength) {
    @autoreleasepool {
        NSData *bytes = [NSData dataWithBytesNoCopy:(void *)data length:length freeWhenDone:NO];
        @try {
            NSBitmapImageRep *rep = [NSBitmapImageRep imageRepWithData:bytes];
            NSData *png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
            if (!png.length) return NULL;
            unsigned char *out = malloc(png.length);
            if (out) {
                memcpy(out, png.bytes, png.length);
                *outputLength = png.length;
            }
            return out;
        } @catch (NSException *exception) {
            return NULL;
        }
    }
}

_Bool WriteClipboardText(const char *text, _Bool concealed, _Bool transient) {
    @autoreleasepool {
        NSPasteboardItem *item = [[NSPasteboardItem alloc] init];
        NSString *string = [NSString stringWithUTF8String:text];
        BOOL ready = string && [item setString:string forType:NSPasteboardTypeString];
        if (concealed) ready = ready && [item setData:[NSData data] forType:@"org.nspasteboard.ConcealedType"];
        if (transient) ready = ready && [item setData:[NSData data] forType:@"org.nspasteboard.TransientType"];
        if (ready) {
            NSPasteboard *board = [NSPasteboard generalPasteboard];
            [board clearContents];
            ready = [board writeObjects:@[item]];
        }
#if !__has_feature(objc_arc)
        [item release];
#endif
        return ready;
    }
}

void WriteClipboardFiles(const char **filePaths, int count) {
    @autoreleasepool {
        NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
        [pasteboard clearContents];

        NSMutableArray *urls = [NSMutableArray arrayWithCapacity:count];
        for (int i = 0; i < count; i++) {
            if (filePaths[i] == NULL) {
                continue;
            }

            NSString *path = [NSString stringWithUTF8String:filePaths[i]];
            if (path == nil || [path length] == 0) {
                continue;
            }

            NSURL *url = [NSURL fileURLWithPath:path];
            if (url != nil) {
                [urls addObject:url];
            }
        }

        if ([urls count] > 0) {
            [pasteboard writeObjects:urls];
        }
    }
}

void WriteClipboardAnimatedGIF(const char *filePath, const unsigned char *gifData, int gifLen) {
    if (filePath == NULL) {
        return;
    }

    @autoreleasepool {
        NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
        [pasteboard clearContents];

        NSString *path = [NSString stringWithUTF8String:filePath];
        if (path != nil && [path length] > 0) {
            NSURL *url = [NSURL fileURLWithPath:path];
            if (url != nil) {
                [pasteboard writeObjects:@[url]];
            }
        }

        if (gifData != NULL && gifLen > 0) {
            NSData *data = [NSData dataWithBytes:gifData length:gifLen];
            [pasteboard setData:data forType:@"com.compuserve.gif"];
        }
    }
}

void WriteClipboardImage(const char *imageData, int length) {
    @autoreleasepool {
        NSImage *image = nil;
        @try {
            NSData *data = [NSData dataWithBytes:imageData length:length];
            image = [[NSImage alloc] initWithData:data];
            if (image == nil) {
                return;
            }
            NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
            [pasteboard clearContents];
            [pasteboard writeObjects:@[image]];
        }
        @finally {
            [image release];
        }
    }
}
