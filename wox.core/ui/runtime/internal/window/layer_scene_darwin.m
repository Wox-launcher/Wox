//go:build darwin

#import <Cocoa/Cocoa.h>
#import <IOSurface/IOSurface.h>
#import "layer_scene_darwin.h"

@interface WoxLayerPart : NSObject {
@public
  WoxLayerItem item;
  NSData *keys, *path, *cells;
  CGImageRef image;
  CGAffineTransform transform;
}
@end
@implementation WoxLayerPart
- (void)dealloc {
  [keys release];
  [path release];
  [cells release];
  CGImageRelease(image);
  if (item.surface != NULL) CFRelease(item.surface);
  [super dealloc];
}
@end

@implementation WoxLayerBatch
- (void)dealloc {
  [items release];
  [super dealloc];
}
@end

// The render thread copies all input before returning to Go. Only an
// accepted presentation on the main thread installs Core Animation layers.
void *wox_layers_create(float x, float y, float width, float height, double age, float opacity, float radius, int32_t front, WoxLayerItem base) {
  WoxLayerBatch *batch = [[WoxLayerBatch alloc] init];
  batch->rect = CGRectMake(x, y, width, height);
  batch->opacity = opacity;
  batch->radius = radius;
  batch->front = front != 0;
  batch->base = base;
  batch->start = CACurrentMediaTime() - age;
  batch->items = [[NSMutableArray alloc] init];
  return batch;
}

void wox_layers_release(void *ptr) {
  [(WoxLayerBatch *)ptr release];
}

void wox_layers_append(void *ptr, WoxLayerItem item, const WoxLayerKey *keys, int count, const uint8_t *pixels, int width, int height, const WoxLayerPathElement *path, int path_count, const int32_t *cells, int cell_count) {
  WoxLayerPart *part = [[WoxLayerPart alloc] init];
  part->item = item;
  if (item.surface != NULL) CFRetain(item.surface);
  if (count > 0) part->keys = [[NSData alloc] initWithBytes:keys length:count * sizeof(*keys)];
  if (cell_count > 0) part->cells = [[NSData alloc] initWithBytes:cells length:cell_count * sizeof(*cells)];
  if (path_count > 0) part->path = [[NSData alloc] initWithBytes:path length:path_count * sizeof(*path)];
  if (pixels != NULL) part->image = wox_copy_layer_image(pixels, width, height);
  [((WoxLayerBatch *)ptr)->items addObject:part];
  [part release];
}

// A single repeating channel or a succession of overlapping fades can
// keep the entire desktop at its highest refresh rate. Prefer the host's
// 60 Hz target for long loops and fades, leaving room for ProMotion.
static BOOL prefers_steady_cadence(WoxLayerPart *part) {
  const WoxLayerKey *keys = part->keys.bytes;
  NSUInteger count = part->keys.length / sizeof(*keys);
  if (count < 2 || (part->item.loop && keys[count - 1].at < 1.0)) return NO;
  for (NSUInteger i = 1; i < count; ++i) {
    WoxLayerKey a = keys[i - 1], b = keys[i];
    // One-shot motion keeps the system default. Only a fade with no
    // changing geometry can share the ambient refresh preference.
    if (!part->item.loop && (a.x != b.x || a.y != b.y || a.radians != b.radians ||
                             a.scale != b.scale || a.progress != b.progress)) return NO;
    // Translations are logical points. More than one point per target
    // frame can benefit from additional intermediate positions.
    if (hypot(b.x - a.x, b.y - a.y) > 60 * (b.at - a.at)) return NO;
  }
  return YES;
}

// Preserve the zero-allocation linear case. Only curved scenes need
// one timing function per segment, shared by the group's channels.
static NSArray *segment_timings(const WoxLayerKey *keys, NSUInteger count) {
  NSMutableArray *values = nil;
  for (NSUInteger i = 1; i < count; ++i) {
    if (!keys[i].cubic) continue;
    values = [NSMutableArray arrayWithCapacity:count - 1];
    break;
  }
  if (!values) return nil;
  CAMediaTimingFunction *linear = [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionLinear];
  for (NSUInteger i = 1; i < count; ++i) {
    WoxLayerKey k = keys[i];
    [values addObject:k.cubic ? [CAMediaTimingFunction functionWithControlPoints:1.f/3 :k.control_y1 :2.f/3 :k.control_y2] : linear];
  }
  return values;
}

// Keep constant channels on the model. Animating rotation and scale
// separately preserves turns that matrix interpolation would shorten.
static void add_channel(CALayer *layer, NSString *path, NSArray *values, NSArray *times, NSArray *timings,
                        CFTimeInterval start, CFTimeInterval duration, BOOL loop, BOOL steady) {
  [layer setValue:values.lastObject forKeyPath:path];
  for (id value in values) {
    if ([value isEqual:values.lastObject]) continue;
    CAKeyframeAnimation *animation = [CAKeyframeAnimation animationWithKeyPath:path];
    animation.keyTimes = times;
    animation.timingFunctions = timings;
    animation.values = values;
    animation.calculationMode = kCAAnimationLinear;
    animation.duration = duration;
    animation.beginTime = [layer convertTime:start fromLayer:nil];
    if (loop) animation.repeatCount = HUGE_VALF;
    if (@available(macOS 12.0, *)) {
      if (steady) animation.preferredFrameRateRange = CAFrameRateRangeMake(60, 120, 60);
    }
    [layer addAnimation:animation forKey:path];
    return;
  }
}

// Groups share one logical coordinate system. Nesting therefore composes
// transforms around the measured pivots without shifting static siblings.
static void animate_group(CALayer *layer, WoxLayerPart *part, CGSize size, BOOL down, CFTimeInterval start) {
  const WoxLayerKey *keys = part->keys.bytes;
  NSUInteger count = part->keys.length / sizeof(*keys);
  double duration = keys[count - 1].at;
  WoxLayerItem item = part->item;
  CGFloat y = down ? item.y : size.height - item.y;
  layer.bounds = (CGRect){CGPointZero, size};
  layer.anchorPoint = CGPointMake(item.x / size.width, y / size.height);
  layer.allowsGroupOpacity = YES;
  NSMutableArray *times = [NSMutableArray array], *positions = [NSMutableArray array];
  NSMutableArray *angles = [NSMutableArray array], *scales = [NSMutableArray array], *alpha = [NSMutableArray array];
  for (NSUInteger i = 0; i < count; ++i) {
    WoxLayerKey k = keys[i];
    [times addObject:@(k.at / duration)];
    [positions addObject:[NSValue valueWithPoint:NSMakePoint(item.x + k.x, y + (down ? k.y : -k.y))]];
    [angles addObject:@(down ? k.radians : -k.radians)];
    [scales addObject:@(k.scale)];
    [alpha addObject:@(k.opacity)];
  }
  start -= item.offset;
  BOOL steady = prefers_steady_cadence(part);
  NSArray *timings = segment_timings(keys, count);
  add_channel(layer, @"position", positions, times, timings, start, duration, item.loop, steady);
  add_channel(layer, @"transform.rotation.z", angles, times, timings, start, duration, item.loop, steady);
  add_channel(layer, @"transform.scale", scales, times, timings, start, duration, item.loop, steady);
  add_channel(layer, @"opacity", alpha, times, timings, start, duration, item.loop, steady);
}

// Retain the packet identity with the installed tree. Foreground redraws
// need neither a second image upload nor a restart of any animation.
@interface WoxLayerRoot : CALayer {
@public
  WoxLayerBatch *source;
}
@end
@implementation WoxLayerRoot
- (void)dealloc {
  [source release];
  [super dealloc];
}
@end

// Scaling normalized coordinates here keeps the same local box and Y
// orientation for a fixed outline and every pose of an interpolated one.
static CGPathRef create_layer_path(WoxLayerPart *part, BOOL down, CGFloat progress) {
  const WoxLayerPathElement *elements = part->path.bytes;
  WoxLayerItem item = part->item;
  CGMutablePathRef path = CGPathCreateMutable();
  for (NSUInteger j = 0; j < part->path.length / sizeof(*elements); ++j) {
    const WoxLayerPathElement *e = elements + j;
    CGFloat v[6];
    for (int k = 0; k < 6; ++k) {
      CGFloat t = e->from[k] + progress * (e->to[k] - e->from[k]);
      v[k] = k % 2 == 0 ? item.width * t : item.height * (down ? t : 1 - t);
    }
    switch (e->op) {
      case 'M': CGPathMoveToPoint(path, NULL, v[0], v[1]); break;
      case 'L': CGPathAddLineToPoint(path, NULL, v[0], v[1]); break;
      case 'Q': CGPathAddQuadCurveToPoint(path, NULL, v[0], v[1], v[2], v[3]); break;
      case 'C': CGPathAddCurveToPoint(path, NULL, v[0], v[1], v[2], v[3], v[4], v[5]); break;
      case 'Z': CGPathCloseSubpath(path); break;
    }
  }
  return path;
}

// A static outline keeps only its model path, even under a moving parent.
static void install_path(CAShapeLayer *shape, WoxLayerPart *part, BOOL down, CFTimeInterval start) {
  shape.masksToBounds = YES;
  const WoxLayerKey *keys = part->keys.bytes;
  NSUInteger count = part->keys.length / sizeof(*keys);
  if (count == 0) {
    CGPathRef path = create_layer_path(part, down, 0);
    shape.path = path;
    CGPathRelease(path);
    return;
  }
  WoxLayerItem item = part->item;
  double duration = keys[count - 1].at;
  NSMutableArray *paths = [NSMutableArray array], *times = [NSMutableArray array];
  for (NSUInteger i = 0; i < count; ++i) {
    CGPathRef path = create_layer_path(part, down, keys[i].progress);
    [paths addObject:(__bridge id)path];
    CGPathRelease(path);
    [times addObject:@(keys[i].at / duration)];
  }
  add_channel(shape, @"path", paths, times, segment_timings(keys, count), start - item.offset, duration, item.loop, prefers_steady_cadence(part));
}

static CGColorRef layer_color(WoxLayerItem item) {
  return CGColorCreateSRGB(item.red / 255.0, item.green / 255.0, item.blue / 255.0, item.alpha / 255.0);
}

// A discrete channel holds each frame for a full step. Linear interpolation
// would scroll across unrelated cells between poses.
static void install_atlas(CALayer *layer, WoxLayerPart *part, CFTimeInterval start) {
  WoxLayerItem item = part->item;
  const int32_t *cells = part->cells.bytes;
  NSUInteger count = part->cells.length / sizeof(*cells);
  NSMutableArray *values = [NSMutableArray arrayWithCapacity:count];
  CGFloat w = 1.0 / item.columns, h = 1.0 / item.rows;
  for (NSUInteger i = 0; i < count; ++i) {
    CGRect rect = CGRectMake((cells[i] % item.columns) * w, (cells[i] / item.columns) * h, w, h);
    [values addObject:[NSValue valueWithRect:rect]];
  }
  layer.contentsRect = [values.lastObject rectValue];
  CAKeyframeAnimation *animation = [CAKeyframeAnimation animationWithKeyPath:@"contentsRect"];
  animation.values = values;
  animation.calculationMode = kCAAnimationDiscrete;
  animation.duration = item.step * count;
  animation.beginTime = [layer convertTime:start - item.offset fromLayer:nil];
  if (item.loop) animation.repeatCount = HUGE_VALF;
  [layer addAnimation:animation forKey:@"contentsRect"];
}

// Keep the fill separate from the decoration's opacity and local clip.
static void install_scene(WoxLayerRoot *surface, WoxLayerBatch *batch, CGFloat scale) {
  surface->source = [batch retain];
  surface.masksToBounds = batch->front;
  surface.contentsScale = scale;
  BOOL down = [surface contentsAreFlipped];
  WoxLayerItem base = batch->base;
  CGRect rect = batch->rect;
  if (base.width > 0) {
    CGColorRef color = layer_color(base);
    surface.backgroundColor = color;
    CGColorRelease(color);
    surface.cornerRadius = base.radius;
    rect.origin.x -= base.x;
    rect.origin.y -= base.y;
  } else {
    rect.origin = CGPointZero;
  }
  if (!down) rect.origin.y = surface.bounds.size.height - CGRectGetMaxY(rect);
  CALayer *scene = [CALayer layer];
  scene.frame = rect;
  scene.masksToBounds = YES;
  scene.cornerRadius = batch->radius;
  scene.allowsGroupOpacity = YES;
  scene.opacity = batch->opacity;
  [surface addSublayer:scene];

  NSMutableArray<CALayer *> *parents = [NSMutableArray arrayWithObject:scene];
  for (WoxLayerPart *part in batch->items) {
    WoxLayerItem item = part->item;
    CALayer *layer = part->path ? [CAShapeLayer layer] : [CALayer layer];
    // Two nested replicators share a single texture across the entire
    // surface. Keep the first row at the logical top on flipped hosts.
    if (item.tile) {
      CAReplicatorLayer *rows = [CAReplicatorLayer layer];
      CAReplicatorLayer *columns = [CAReplicatorLayer layer];
      // A local field moves with its parent. Crop the last replica instead
      // of stretching it or letting it paint into the next drawing.
      CGRect field = scene.bounds;
      if (item.fieldWidth > 0) {
        field = CGRectMake(item.x, down ? item.y : rect.size.height - item.y - item.fieldHeight, item.fieldWidth, item.fieldHeight);
        rows.masksToBounds = YES;
      }
      rows.frame = field;
      columns.frame = rows.bounds;
      columns.instanceCount = (NSInteger)ceil(field.size.width / item.width);
      rows.instanceCount = (NSInteger)ceil(field.size.height / item.height);
      columns.instanceTransform = CATransform3DMakeTranslation(item.width, 0, 0);
      rows.instanceTransform = CATransform3DMakeTranslation(0, down ? item.height : -item.height, 0);
      [parents[item.parent] addSublayer:rows];
      [rows addSublayer:columns];
      [columns addSublayer:layer];
      layer.frame = CGRectMake(0, down ? 0 : field.size.height - item.height, item.width, item.height);
    } else {
      [parents[item.parent] addSublayer:layer];
    }
    [parents addObject:layer];
    if (part->keys != nil && part->path == nil) {
      animate_group(layer, part, rect.size, down, batch->start);
      continue;
    }
    if (!item.tile) layer.frame = CGRectMake(item.x, down ? item.y : rect.size.height - item.y - item.height, item.width, item.height);
    if (item.surface != NULL) {
      layer.contents = (__bridge id)item.surface;
    } else if (part->image != NULL) {
      layer.contents = (__bridge id)part->image;
      if (part->cells != nil) install_atlas(layer, part, batch->start);
    } else {
      CGColorRef color = layer_color(item);
      if (part->path != nil) {
        CAShapeLayer *shape = (CAShapeLayer *)layer;
        shape.contentsScale = scale;
        shape.fillColor = color;
        install_path(shape, part, down, batch->start);
      } else {
        if (item.stroke > 0) {
          layer.borderColor = color;
          layer.borderWidth = item.stroke;
        } else {
          layer.backgroundColor = color;
        }
        layer.cornerRadius = MIN(item.radius, MIN(item.width, item.height) / 2);
      }
      CGColorRelease(color);
    }
  }
}

// A branching timeline supplies a fresh transform every frame. Keep its
// immutable pictures in paint order below the changing raster content.
void wox_layers_append_pose(NSMutableArray<WoxLayerBatch *> *batches, CGImageRef image, CGRect rect, CGAffineTransform transform) {
  WoxLayerBatch *batch = batches.lastObject;
  if (batch == nil) {
    batch = [[[WoxLayerBatch alloc] init] autorelease];
    batch->sampled = YES;
    batch->items = [[NSMutableArray alloc] init];
    [batches addObject:batch];
  }
  WoxLayerPart *part = [[WoxLayerPart alloc] init];
  part->image = CGImageRetain(image);
  part->item.width = rect.size.width;
  part->item.height = rect.size.height;
  part->transform = CGAffineTransformTranslate(transform, CGRectGetMidX(rect), CGRectGetMidY(rect));
  [batch->items addObject:part];
  [part release];
}

// Reuse the layers and their contents while the pivot moves. The display
// list uses top-left logical coordinates even when the host is y-up.
static void present_poses(WoxLayerRoot *surface, WoxLayerBatch *batch) {
  BOOL down = [surface contentsAreFlipped];
  while (surface.sublayers.count > batch->items.count) [surface.sublayers.lastObject removeFromSuperlayer];
  NSUInteger index = 0;
  for (WoxLayerPart *part in batch->items) {
    if (index == surface.sublayers.count) [surface addSublayer:[CALayer layer]];
    CALayer *layer = surface.sublayers[index++];
    CGAffineTransform t = part->transform;
    layer.bounds = CGRectMake(0, 0, part->item.width, part->item.height);
    layer.position = CGPointMake(t.tx, down ? t.ty : surface.bounds.size.height - t.ty);
    layer.affineTransform = CGAffineTransformMake(t.a, down ? t.b : -t.b, down ? t.c : -t.c, t.d, 0, 0);
    if (layer.contents != (__bridge id)part->image) layer.contents = (__bridge id)part->image;
  }
}

// Replacing a resized sibling must not restart other surfaces. Geometry
// is relative to the accepted window size, which can change independently.
CALayer *wox_present_layers(CALayer *root, CALayer *host, NSArray<WoxLayerBatch *> *batches) {
  if (batches.count == 0) {
    [host removeFromSuperlayer];
    return nil;
  }
  if (host == nil) {
    host = [CALayer layer];
    [root addSublayer:host];
  }
  host.zPosition = batches.firstObject->front ? 0.5 : -1;
  host.frame = root.bounds;
  while (host.sublayers.count > batches.count) [host.sublayers.lastObject removeFromSuperlayer];
  for (NSUInteger i = 0; i < batches.count; ++i) {
    WoxLayerBatch *batch = batches[i];
    WoxLayerRoot *surface = i < host.sublayers.count ? (WoxLayerRoot *)host.sublayers[i] : nil;
    // The same logical packet can move to a display with a different backing scale.
    BOOL replace = surface == nil || surface->source != (batch->sampled ? nil : batch) || surface.contentsScale != root.contentsScale;
    if (replace) {
      [surface removeFromSuperlayer];
      surface = [WoxLayerRoot layer];
      [host insertSublayer:surface atIndex:(unsigned)i];
    }
    if (batch->sampled) {
      surface.frame = host.bounds;
      surface.contentsScale = root.contentsScale;
      surface.masksToBounds = YES;
      present_poses(surface, batch);
      continue;
    }
    WoxLayerItem base = batch->base;
    CGRect rect = base.width > 0 ? CGRectMake(base.x, base.y, base.width, base.height) : batch->rect;
    if (![surface contentsAreFlipped]) rect.origin.y = host.bounds.size.height - CGRectGetMaxY(rect);
    surface.frame = rect;
    if (replace) install_scene(surface, batch, root.contentsScale);
  }
  return host;
}

// Exercise ownership across an asynchronous presentation and verify row
// padding, orientation, premultiplied color and alpha on the installed layer.
int32_t wox_layers_test_surface(void *ptr) {
  @autoreleasepool {
    if (!ptr) return 1;
    WoxLayerBatch *batch = [(WoxLayerBatch *)wox_layers_create(0, 0, 65, 64, 0, 1, 0, 0, (WoxLayerItem){0}) autorelease];
    WoxLayerItem item = {.surface = ptr, .width = 65, .height = 64};
    wox_layers_append(batch, item, NULL, 0, NULL, 0, 0, NULL, 0, NULL, 0);
    CALayer *root = [CALayer layer];
    root.bounds = CGRectMake(0, 0, 65, 64);
    root.contentsScale = 2;
    CALayer *host = wox_present_layers(root, nil, @[batch]);
    CALayer *leaf = host.sublayers.firstObject.sublayers.firstObject.sublayers.firstObject;
    IOSurfaceRef surface = (__bridge IOSurfaceRef)leaf.contents;
    if (surface != ptr || IOSurfaceGetWidth(surface) != 130 || IOSurfaceGetHeight(surface) != 128) return 2;
    if (IOSurfaceLock(surface, kIOSurfaceLockReadOnly, NULL) != kIOReturnSuccess) return 3;
    const uint8_t *first = IOSurfaceGetBaseAddress(surface);
    const uint8_t *last = first + IOSurfaceGetBytesPerRow(surface) * 127 + 129 * 4;
    BOOL valid = first[0] == 3 && first[1] == 2 && first[2] == 1 && first[3] == 4 &&
                 last[0] == 13 && last[1] == 12 && last[2] == 11 && last[3] == 255;
    IOSurfaceUnlock(surface, kIOSurfaceLockReadOnly, NULL);
    return valid ? 0 : 4;
  }
}

// Exercise accepted poses across resizing, layer removal and a switch
// to a keyframed scene. No window or running animation is required.
int32_t wox_layers_test_poses(void) {
  @autoreleasepool {
    CALayer *root = [CALayer layer];
    root.bounds = CGRectMake(0, 0, 160, 80);
    root.contentsScale = 2;
    uint8_t pixels[16] = {255, 0, 0, 255};
    CGImageRef image = wox_copy_layer_image(pixels, 2, 2);
    CGRect box = CGRectMake(2, 4, 12, 8);
    NSMutableArray *first = [NSMutableArray array], *next = [NSMutableArray array];
    wox_layers_append_pose(first, image, box, CGAffineTransformIdentity);
    wox_layers_append_pose(first, image, box, CGAffineTransformMakeTranslation(4, 5));
    wox_layers_append_pose(next, image, box, CGAffineTransformMake(0, 1, -1, 0, 32, 3));
    CGImageRelease(image);
    CALayer *host = wox_present_layers(root, nil, first);
    CALayer *surface = host.sublayers.firstObject, *leaf = surface.sublayers.firstObject;
    if (host.zPosition >= 0 || !surface.masksToBounds || surface.sublayers.count != 2 || leaf.contents == nil) return 1;
    root.bounds = CGRectMake(0, 0, 240, 90);
    host = wox_present_layers(root, host, next);
    if (surface != host.sublayers.firstObject || surface.sublayers.count != 1 || surface.sublayers.firstObject != leaf) return 2;
    BOOL down = [surface contentsAreFlipped];
    if (!CGPointEqualToPoint(leaf.position, CGPointMake(24, down ? 11 : 79)) ||
        !CGAffineTransformEqualToTransform(leaf.affineTransform, CGAffineTransformMake(0, down ? 1 : -1, down ? -1 : 1, 0, 0, 0))) return 3;
    root.contentsScale = 1.5;
    host = wox_present_layers(root, host, next);
    if (host.sublayers.firstObject.contentsScale != 1.5 || !CGSizeEqualToSize(host.sublayers.firstObject.sublayers.firstObject.bounds.size, box.size)) return 4;
    WoxLayerBatch *scene = [(WoxLayerBatch *)wox_layers_create(0, 0, 240, 90, 0, 1, 0, 0, (WoxLayerItem){0}) autorelease];
    host = wox_present_layers(root, host, @[scene]);
    if (((WoxLayerRoot *)host.sublayers.firstObject)->source != scene) return 5;
    host = wox_present_layers(root, host, first);
    if (host.sublayers.firstObject.sublayers.count != 2) return 6;
    return wox_present_layers(root, host, nil) == nil && root.sublayers.count == 0 ? 0 : 7;
  }
}

// Inspect the installed copies without requiring a particular display or
// waiting for a real refresh. Include a fast segment and a fade in place.
int32_t wox_layers_test_cadence(void) {
  @autoreleasepool {
    if (@available(macOS 12.0, *)) {
      const struct {
        double duration, midpoint;
        float shift;
        BOOL loop, steady;
      } cases[] = {
        {4, 2, 5, YES, YES},
        {4, 2, 5, NO, NO},
        {0.5, 0.25, 5, YES, NO},
        {4, 0.1, 5, YES, NO},
        {0.175, 0.0875, 0, NO, YES},
      };
      for (int i = 0; i < sizeof(cases) / sizeof(*cases); ++i) {
        WoxLayerPart *part = [[[WoxLayerPart alloc] init] autorelease];
        part->item.loop = cases[i].loop;
        WoxLayerKey keys[] = {
          {.scale = 1, .opacity = 1},
          {.at = cases[i].midpoint, .x = cases[i].shift, .y = cases[i].shift, .scale = 1, .opacity = 0.5},
          {.at = cases[i].duration, .scale = 1, .opacity = 1},
        };
        if (i == 0) {
          keys[1].cubic = 1;
          keys[1].control_y2 = 1;
        }
        part->keys = [[NSData alloc] initWithBytes:keys length:sizeof(keys)];
        CALayer *layer = [CALayer layer];
        animate_group(layer, part, CGSizeMake(120, 80), YES, CACurrentMediaTime());
        CAFrameRateRange expected = cases[i].steady ? CAFrameRateRangeMake(60, 120, 60) : CAFrameRateRangeDefault;
        for (NSString *key in @[@"position", @"opacity"]) {
          if (cases[i].shift == 0 && [key isEqual:@"position"]) continue;
          CAKeyframeAnimation *animation = (CAKeyframeAnimation *)[layer animationForKey:key];
          if (i == 0) {
            if (animation.timingFunctions.count != 2) return 101;
            float control[2];
            [animation.timingFunctions.firstObject getControlPointAtIndex:2 values:control];
            if (fabs(control[0] - 2.f/3) > .0001 || control[1] != 1) return 102;
          }
          if (animation.duration != cases[i].duration || animation.values.count != 3 ||
              (animation.repeatCount > 0) != part->item.loop ||
              !CAFrameRateRangeIsEqualToRange(animation.preferredFrameRateRange, expected)) return i + 1;
        }
        if (layer.animationKeys.count != (cases[i].shift == 0 ? 1 : 2)) return -(i + 1);
      }
    }
    return 0;
  }
}

// Exercise atlas playback on a clipped foreground plane, including a
// transition back to a background scene on the same host.
int32_t wox_layers_test_atlas(void) {
  @autoreleasepool {
    CALayer *root = [CALayer layer];
    root.bounds = CGRectMake(0, 0, 300, 100);
    WoxLayerItem clip = {.x = 100, .y = 61, .width = 100, .height = 38};
    WoxLayerBatch *batch = [(WoxLayerBatch *)wox_layers_create(100, 60, 100, 40, 0, 1, 0, 1, clip) autorelease];
    WoxLayerItem item = {.width = 32, .height = 16, .columns = 2, .rows = 2, .step = 0.25, .loop = 1};
    int32_t cells[] = {2, 0, 3};
    uint8_t pixels[64] = {0};
    wox_layers_append(batch, item, NULL, 0, pixels, 4, 4, NULL, 0, cells, 3);
    CALayer *host = wox_present_layers(root, nil, @[batch]);
    CALayer *surface = host.sublayers.firstObject;
    if (host.zPosition <= 0 || !surface.masksToBounds || surface.bounds.size.height != 38) return 1;
    CALayer *sprite = surface.sublayers.firstObject.sublayers.firstObject;
    CAKeyframeAnimation *anim = (CAKeyframeAnimation *)[sprite animationForKey:@"contentsRect"];
    if (![anim.calculationMode isEqual:kCAAnimationDiscrete] || anim.duration != 0.75 || anim.repeatCount <= 0 || anim.values.count != 3) return 2;
    if (!CGRectEqualToRect([anim.values.firstObject rectValue], CGRectMake(0, 0.5, 0.5, 0.5)) ||
        !CGRectEqualToRect(sprite.contentsRect, CGRectMake(0.5, 0.5, 0.5, 0.5))) return 3;
    WoxLayerBatch *back = [(WoxLayerBatch *)wox_layers_create(0, 0, 300, 100, 0, 1, 0, 0, (WoxLayerItem){0}) autorelease];
    WoxLayerItem tile = {.width = 32, .height = 16, .tile = 1};
    wox_layers_append(back, tile, NULL, 0, pixels, 4, 4, NULL, 0, NULL, 0);
    host = wox_present_layers(root, host, @[back]);
    if (host.zPosition >= 0 || host.sublayers.firstObject.masksToBounds) return 4;
    CALayer *scene = host.sublayers.firstObject.sublayers.firstObject;
    CAReplicatorLayer *rows = (CAReplicatorLayer *)scene.sublayers.firstObject;
    CAReplicatorLayer *columns = (CAReplicatorLayer *)rows.sublayers.firstObject;
    if (![rows isKindOfClass:[CAReplicatorLayer class]] || ![columns isKindOfClass:[CAReplicatorLayer class]]) return 5;
    if (!scene.masksToBounds || rows.instanceCount != 7 || columns.instanceCount != 10) return 6;
    if (fabs(rows.instanceTransform.m42) != 16 || columns.instanceTransform.m41 != 32) return 7;
    if (columns.sublayers.count != 1 || columns.sublayers.firstObject.contents == nil) return 8;

    // The group owns the clip, including the partial bottom and right repeats.
    WoxLayerBatch *band = [(WoxLayerBatch *)wox_layers_create(0, 0, 300, 100, 0, 1, 0, 0, (WoxLayerItem){0}) autorelease];
    WoxLayerKey keys[] = {{.scale = 1, .opacity = 1}, {.at = 1, .x = -32, .scale = 1, .opacity = 1}};
    wox_layers_append(band, (WoxLayerItem){.loop = 1}, keys, 2, NULL, 0, 0, NULL, 0, NULL, 0);
    WoxLayerItem field = {.parent = 1, .x = 4, .y = 12, .width = 32, .height = 16, .tile = 1, .fieldWidth = 73, .fieldHeight = 25};
    wox_layers_append(band, field, NULL, 0, pixels, 4, 4, NULL, 0, NULL, 0);
    // A short second scene must leave the original animation running.
    host = wox_present_layers(root, host, @[back, band]);
    if (host.sublayers.count != 2 || host.sublayers.firstObject.sublayers.firstObject != scene) return 12;
    surface = host.sublayers.lastObject;
    CALayer *group = surface.sublayers.firstObject.sublayers.firstObject;
    rows = (CAReplicatorLayer *)group.sublayers.firstObject;
    columns = (CAReplicatorLayer *)rows.sublayers.firstObject;
    if (!rows.masksToBounds || rows.instanceCount != 2 || columns.instanceCount != 3) return 9;
    if (!CGRectEqualToRect(rows.frame, CGRectMake(4, [surface contentsAreFlipped] ? 12 : 63, 73, 25))) return 10;
    if (!CGRectEqualToRect(columns.sublayers.firstObject.frame, CGRectMake(0, [surface contentsAreFlipped] ? 0 : 9, 32, 16))) return 11;
    host = wox_present_layers(root, host, @[back]);
    return host.sublayers.count == 1 && host.sublayers.firstObject.sublayers.firstObject == scene ? 0 : 13;
  }
}

// Exercise the actual installed shape, independent of display hardware.
int32_t wox_layers_test_display_scale(void) {
  @autoreleasepool {
    CALayer *root = [CALayer layer], *host = nil;
    root.bounds = CGRectMake(0, 0, 160, 80);
    WoxLayerBatch *batch = [(WoxLayerBatch *)wox_layers_create(-10, 0, 120, 60, 0, 1, 0, 0, (WoxLayerItem){0}) autorelease];
    WoxLayerItem item = {.width = 40, .height = 16, .alpha = 255};
    WoxLayerPathElement path[] = {{.op = 'M'}, {.op = 'L', .from = {1, 0}}, {.op = 'L', .from = {0, 1}}, {.op = 'Z'}};
    wox_layers_append(batch, item, NULL, 0, NULL, 0, 0, path, 4, NULL, 0);
    CGFloat scales[] = {1, 2, 1.5, 1};
    for (NSUInteger i = 0; i < sizeof(scales) / sizeof(*scales); ++i) {
      root.contentsScale = scales[i];
      host = wox_present_layers(root, host, @[batch]);
      CALayer *surface = host.sublayers.firstObject;
      CALayer *shape = surface.sublayers.firstObject.sublayers.firstObject;
      if (![shape isKindOfClass:[CAShapeLayer class]] || shape.contentsScale != scales[i] ||
          !CGSizeEqualToSize(shape.bounds.size, CGSizeMake(40, 16))) return (int32_t)i + 1;
      host = wox_present_layers(root, host, @[batch]);
      if (host.sublayers.firstObject != surface) return -(int32_t)(i + 1);
    }
    return 0;
  }
}
