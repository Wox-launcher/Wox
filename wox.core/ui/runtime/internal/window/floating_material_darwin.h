#ifndef WOX_FLOATING_MATERIAL_DARWIN_H
#define WOX_FLOATING_MATERIAL_DARWIN_H

#include <CoreGraphics/CoreGraphics.h>
#include <stdbool.h>
#include <stdint.h>

// One window serializes its material draws, including stacked panels.
typedef struct {
  void *data;
  size_t capacity;
} WoxDarwinBlurWorkspace;

void wox_darwin_release_blur_workspace(WoxDarwinBlurWorkspace *workspace);
bool wox_darwin_blur_material(WoxDarwinBlurWorkspace *workspace, CGContextRef context, float scale, CGAffineTransform transform, CGRect bounds, float radius, float sigma, float margin, float brightness, float saturation, uint8_t red, uint8_t green, uint8_t blue);

#endif
