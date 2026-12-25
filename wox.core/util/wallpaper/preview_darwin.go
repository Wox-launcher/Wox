package wallpaper

/*
#cgo LDFLAGS: -framework ImageIO -framework CoreGraphics
#include <stdlib.h>
#include <string.h>
#include <CoreGraphics/CoreGraphics.h>
#include <ImageIO/ImageIO.h>

static bool drawWallpaperThumbnail(const char *path, void *pixels, int width, int height) {
    CFURLRef url = CFURLCreateFromFileSystemRepresentation(NULL, (const UInt8 *)path, strlen(path), false);
    if (!url) return false;
    CGImageSourceRef source = CGImageSourceCreateWithURL(url, NULL);
    CFRelease(url);
    if (!source) return false;

    CFNumberRef limit = CFNumberCreate(NULL, kCFNumberIntType, &width);
    const void *keys[] = {kCGImageSourceCreateThumbnailFromImageAlways, kCGImageSourceThumbnailMaxPixelSize};
    const void *values[] = {kCFBooleanTrue, limit};
    CFDictionaryRef options = CFDictionaryCreate(NULL, keys, values, 2, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    CGImageRef thumbnail = CGImageSourceCreateThumbnailAtIndex(source, 0, options);
    CFRelease(options);
    CFRelease(limit);
    CFRelease(source);
    if (!thumbnail) return false;

    CGColorSpaceRef color = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    CGContextRef context = CGBitmapContextCreate(pixels, width, height, 8, width * 4, color,
        kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
    CGColorSpaceRelease(color);
    if (context) {
        CGContextDrawImage(context, CGRectMake(0, 0, width, height), thumbnail);
        CGContextRelease(context);
    }
    CGImageRelease(thumbnail);
    return context != NULL;
}
*/
import "C"

import (
	"image"
	"os"
	"unsafe"
)

// DecodePreview lets ImageIO subsample large landscape wallpapers during decode. A full
// progressive JPEG plus its intermediate planes can otherwise outlive the preview by hundreds of MB.
func DecodePreview(file *os.File, maxWidth int) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(file)
	if _, seekErr := file.Seek(0, 0); seekErr != nil {
		return nil, seekErr
	}
	if err == nil && maxWidth > 0 && cfg.Width > maxWidth && cfg.Width >= cfg.Height {
		height := max(1, (cfg.Height*maxWidth+cfg.Width/2)/cfg.Width)
		img := image.NewRGBA(image.Rect(0, 0, maxWidth, height))
		path := C.CString(file.Name())
		defer C.free(unsafe.Pointer(path))
		if C.drawWallpaperThumbnail(path, unsafe.Pointer(&img.Pix[0]), C.int(maxWidth), C.int(height)) {
			return img, nil
		}
	}
	source, _, err := image.Decode(file)
	return source, err
}
