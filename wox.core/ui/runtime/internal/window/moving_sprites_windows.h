#pragma once

#include "moving_sprites.h"
#include <d3d11.h>
#include <dcomp.h>
#include <vector>

HRESULT wox_upload_surface(IDCompositionDevice *device, UINT width, UINT height, const uint8_t *rgba, IDCompositionSurface **out);
HRESULT wox_set_visual_clip(IDCompositionVisual *visual, IDCompositionRectangleClip *clip, float width, float height, float radius, float inset = 0);

// A fixed clip contains a stationary fill and a translating group. Every
// child samples a region of the same immutable DirectComposition surface.
struct WoxSpritePlane {
  IDCompositionVisual *clip = nullptr;
  IDCompositionVisual *base = nullptr;
  IDCompositionVisual *group = nullptr;
  IDCompositionSurface *atlas = nullptr;
  std::vector<IDCompositionVisual *> items;
  uint64_t image_id = 0;
  uint32_t color = 0;
  UINT width = 0, height = 0;
  float radius = 0, inset = 0;
  uint64_t bytes = 0;

  HRESULT update(IDCompositionDevice *device, IDCompositionVisual *root, IDCompositionVisual *content,
                 bool front, UINT w, UINT h, float scale, const WoxSpriteSegment &segment,
                 const uint8_t *pixels, const WoxAtlasSprite *sprites);
  void clear(IDCompositionVisual *root);
};
