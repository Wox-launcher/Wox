//go:build (windows || linux) && cgo

package window

/*
#include "moving_sprites.h"
*/
import "C"

import (
	"time"
	"unsafe"
)

// Both encoders consume the image and placements synchronously. A zero
// segment detaches a previously active plane, including its cached atlas.
func nativeSpriteBatch(group *movingSprites) (C.WoxSpriteSegment, *C.uint8_t, *C.WoxAtlasSprite) {
	if group == nil {
		return C.WoxSpriteSegment{}, nil, nil
	}
	items := make([]C.WoxAtlasSprite, len(group.sprites))
	for i, sprite := range group.sprites {
		s, r := sprite.Source, sprite.Destination
		items[i] = C.WoxAtlasSprite{sx: C.float(s.X), sy: C.float(s.Y), sw: C.float(s.Width), sh: C.float(s.Height),
			x: C.float(r.X), y: C.float(r.Y), w: C.float(r.Width), h: C.float(r.Height)}
	}
	image, fill := group.atlas, group.fill
	segment := C.WoxSpriteSegment{
		image_id: C.uint64_t(image.ID()), width: C.int32_t(image.Width), height: C.int32_t(image.Height), count: C.int32_t(len(items)),
		radius: C.float(group.Radius), inset: C.float(group.Inset), dx: C.float(group.Delta.X), dy: C.float(group.Delta.Y),
		age: C.double(time.Since(group.SampledAt).Seconds()), duration: C.double(group.Duration.Seconds()),
		red: C.uint8_t(fill.R), green: C.uint8_t(fill.G), blue: C.uint8_t(fill.B), alpha: C.uint8_t(fill.A),
	}
	return segment, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(image.NativePixels()))), unsafe.SliceData(items)
}
