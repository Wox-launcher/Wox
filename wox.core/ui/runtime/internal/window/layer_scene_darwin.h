#pragma once

#include <stdint.h>

typedef struct {
  double at;
  float control_y1, control_y2;
  int32_t cubic;
  float x, y, radians, scale, opacity, progress;
} WoxLayerKey;

typedef struct {
  void *surface;
  int32_t parent;
  float x, y, width, height, radius, stroke;
  uint8_t red, green, blue, alpha;
  double offset;
  int32_t loop;
  int32_t columns, rows, tile;
  float fieldWidth, fieldHeight;
  double step;
} WoxLayerItem;

typedef struct {
  uint8_t op;
  float from[6], to[6];
} WoxLayerPathElement;

void *wox_layer_surface_create(const uint8_t *pixels, int width, int height);
void wox_layer_surface_retain(void *surface);
void wox_layer_surface_release(void *surface);
void *wox_layers_create(float x, float y, float width, float height, double age, float opacity, float radius, int32_t front, WoxLayerItem base);
void wox_layers_release(void *ptr);
void wox_layers_append(void *ptr, WoxLayerItem item, const WoxLayerKey *keys, int count, const uint8_t *pixels, int width, int height, const WoxLayerPathElement *path, int path_count, const int32_t *cells, int cell_count);

int32_t wox_layers_test_poses(void);
int32_t wox_layers_test_surface(void *surface);
int32_t wox_layers_test_display_scale(void);
int32_t wox_layers_test_cadence(void);
int32_t wox_layers_test_atlas(void);

#ifdef __OBJC__
#import <QuartzCore/QuartzCore.h>

@interface WoxLayerBatch : NSObject {
@public
  CGRect rect;
  CGFloat opacity, radius;
  BOOL front, sampled;
  WoxLayerItem base;
  CFTimeInterval start;
  NSMutableArray *items;
}
@end

CGImageRef wox_copy_layer_image(const uint8_t *pixels, int width, int height);
void wox_layers_append_pose(NSMutableArray<WoxLayerBatch *> *batches, CGImageRef image, CGRect rect, CGAffineTransform transform);
CALayer *wox_present_layers(CALayer *root, CALayer *old, NSArray<WoxLayerBatch *> *batches);
#endif
