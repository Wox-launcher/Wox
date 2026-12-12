#pragma once
#include <stdint.h>
#include <stdlib.h>

// Video decoders own their native buffers. Copy only the displayed frame into
// tightly packed, opaque RGBA, capping memory even for 4K/8K source files.
static uint8_t *wox_copy_frame(const uint8_t *data, int w, int h, int stride, int bgra, int *width, int *height) {
    if (!data || w <= 0 || h <= 0 || w > 32768 || h > 32768 || abs(stride) < w * 4) return NULL;
    int edge = w > h ? w : h;
    int tw = edge > 1024 ? w * 1024 / edge : w;
    int th = edge > 1024 ? h * 1024 / edge : h;
    if (tw < 1 || th < 1) return NULL;
    uint8_t *out = malloc(tw * th * 4);
    if (!out) return NULL;
    *width = tw;
    *height = th;
    for (int y = 0; y < th; y++) {
        const uint8_t *line = data + (int64_t)(y * h / th) * stride;
        uint8_t *dst = out + y * tw * 4;
        for (int x = 0; x < tw; x++, dst += 4) {
            const uint8_t *pixel = line + (x * w / tw) * 4;
            dst[0] = pixel[bgra ? 2 : 0];
            dst[1] = pixel[1];
            dst[2] = pixel[bgra ? 0 : 2];
            dst[3] = 255;
        }
    }
    return out;
}
