package audio

/*
#include <stdint.h>
#include <stdlib.h>
int wox_media_seek(void *handle, double seconds);
uint8_t *wox_media_frame(void *handle, int *width, int *height);
*/
import "C"

import (
	"errors"
	"image"
	"math"
	"unsafe"
)

// LocalPlayback extends an ordinary media session without requiring existing
// stream backends or plugin audio clients to support seeking or video.
type LocalPlayback interface {
	MediaHandle
	Seek(seconds float64) error
	VideoFrame() *image.RGBA
}

// The strict bound also keeps nanosecond conversions within int64.
func seek(handle unsafe.Pointer, seconds float64) error {
	if handle == nil || math.IsNaN(seconds) || seconds < 0 || seconds > 9e9 || C.wox_media_seek(handle, C.double(seconds)) == 0 {
		return errors.New("media seek failed")
	}
	return nil
}

// Frame reads are non-blocking. No frame means the last image is still current.
func videoFrame(handle unsafe.Pointer) *image.RGBA {
	if handle == nil {
		return nil
	}
	var w, h C.int
	data := C.wox_media_frame(handle, &w, &h)
	if data == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(data))
	return &image.RGBA{Pix: C.GoBytes(unsafe.Pointer(data), w*h*4), Stride: int(w) * 4, Rect: image.Rect(0, 0, int(w), int(h))}
}

func nativeFlag(value bool) C.int {
	if value {
		return 1
	}
	return 0
}
