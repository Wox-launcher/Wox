#pragma once
#include <stdint.h>

typedef struct WoxLayerTree WoxLayerTree;

typedef struct {
  float x, y, width, height, radius;
} WoxLayerBox;

typedef struct {
  double at;
  float x, y, scale, degrees, opacity, y1, y2;
  int32_t cubic;
} WoxLayerKey;

#ifdef __cplusplus
extern "C" {
#endif
int32_t wox_layers_trim(WoxLayerTree *tree, int32_t count);
int32_t wox_layers_begin(WoxLayerTree *tree, WoxLayerBox bounds, WoxLayerBox base, const uint8_t *fill, float opacity, double age, int32_t front);
int32_t wox_layers_append(WoxLayerTree *tree, int32_t parent, WoxLayerBox box, const WoxLayerKey *keys, int32_t count, double offset, int32_t loop,
                          const uint8_t *pixels, uint32_t width, uint32_t height, uint32_t columns, uint32_t rows);
#ifdef __cplusplus
}

#include <dcomp.h>
#include <wrl/client.h>
#include <vector>

// Each root owns its entire subtree. Node references are needed only during construction.
struct WoxLayerTree {
  struct Scene {
    Microsoft::WRL::ComPtr<IDCompositionVisual> root;
    uint64_t bytes = 0;
  };
  IDCompositionDevice *device = nullptr;
  IDCompositionVisual *root = nullptr, *content = nullptr;
  std::vector<Scene> scenes;
  std::vector<Microsoft::WRL::ComPtr<IDCompositionVisual>> nodes;
  LARGE_INTEGER start = {}, frequency = {};
  uint64_t bytes = 0;
};
#endif
