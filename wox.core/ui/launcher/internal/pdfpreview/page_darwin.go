package pdfpreview

/*
#cgo LDFLAGS: -framework CoreFoundation -framework CoreGraphics
#include <CoreGraphics/CoreGraphics.h>
#include <stdlib.h>
#include <math.h>
#include <string.h>

// Use the rotated crop box so a scanned landscape page is fitted like Preview.
static unsigned char *renderPage(const char *path, int index, int edge, int *width, int *height, int *count) {
    CFURLRef url = CFURLCreateFromFileSystemRepresentation(NULL, (const UInt8 *)path, strlen(path), false);
    if (!url) return NULL;
    CGPDFDocumentRef doc = CGPDFDocumentCreateWithURL(url);
    CFRelease(url);
    if (!doc) return NULL;
    unsigned char *data = NULL;
    *count = (int)CGPDFDocumentGetNumberOfPages(doc);
    CGPDFPageRef page = index <= *count ? CGPDFDocumentGetPage(doc, index) : NULL;
    if (page) {
        CGRect crop = CGRectIntersection(CGPDFPageGetBoxRect(page, kCGPDFCropBox),
                                         CGPDFPageGetBoxRect(page, kCGPDFMediaBox));
        double w = crop.size.width, h = crop.size.height;
        if (CGPDFPageGetRotationAngle(page) % 180 != 0) { double tmp = w; w = h; h = tmp; }
        if (isfinite(w) && isfinite(h) && w > 0 && h > 0) {
            *width = fmax(1, round(w / fmax(w, h) * edge));
            *height = fmax(1, round(h / fmax(w, h) * edge));
            CGColorSpaceRef rgb = CGColorSpaceCreateDeviceRGB();
            data = malloc(*width * *height * 4);
            CGContextRef ctx = data ? CGBitmapContextCreate(data, *width, *height, 8, *width * 4,
                rgb, kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big) : NULL;
            CGColorSpaceRelease(rgb);
            if (ctx) {
                CGRect bounds = CGRectMake(0, 0, *width, *height);
                CGContextSetRGBFillColor(ctx, 1, 1, 1, 1);
                CGContextFillRect(ctx, bounds);
                // Core Graphics only scales down when fitting a page. Resolve crop and
                // rotation in PDF points, then map those points to the full pixel buffer.
                CGContextScaleCTM(ctx, *width / w, *height / h);
                CGRect pageBounds = CGRectMake(0, 0, w, h);
                CGContextConcatCTM(ctx, CGPDFPageGetDrawingTransform(page, kCGPDFCropBox, pageBounds, 0, true));
                CGContextDrawPDFPage(ctx, page);
                CGContextRelease(ctx);
            } else {
                free(data);
                data = NULL;
            }
        }
    }
    CGPDFDocumentRelease(doc);
    return data;
}
*/
import "C"

import (
	"context"
	"image"
	"unsafe"
)

// The native context is released before handing the immutable image to Go.
func render(ctx context.Context, path string, page int) (*image.RGBA, int, error) {
	name := C.CString(path)
	defer C.free(unsafe.Pointer(name))
	var w, h, count C.int
	pixels := C.renderPage(name, C.int(page), MaxEdge, &w, &h, &count)
	if pixels == nil {
		return nil, 0, errPage
	}
	defer C.free(unsafe.Pointer(pixels))
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	return &image.RGBA{Pix: C.GoBytes(unsafe.Pointer(pixels), w*h*4), Stride: int(w) * 4, Rect: image.Rect(0, 0, int(w), int(h))}, int(count), nil
}
