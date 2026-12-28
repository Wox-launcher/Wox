#ifndef WOX_MOVING_SPRITES_H
#define WOX_MOVING_SPRITES_H

#include <stdint.h>

typedef struct {
  float sx, sy, sw, sh, x, y, w, h;
} WoxAtlasSprite;

// Source rectangles use atlas pixels. Destinations, radius and displacement
// are logical. Time is in seconds relative to the host sample.
typedef struct {
  uint64_t image_id;
  int32_t width, height, count;
  float radius, inset, dx, dy;
  double age, duration;
  uint8_t red, green, blue, alpha;
} WoxSpriteSegment;

#endif
