//go:build darwin

#import "moving_sprites_darwin.h"

@implementation WoxSpriteBatch
- (void)dealloc {
  CGImageRelease(atlas);
  CGColorRelease(fill);
  [sprites release];
  [super dealloc];
}
@end

// Remember the batch actually presented, since a submitted frame may be
// superseded before it reaches the main thread.
@interface WoxSpriteClip : CALayer {
@public
  WoxSpriteBatch *stationary;
  BOOL flipped;
}
@end

@implementation WoxSpriteClip
- (void)dealloc {
  [stationary release];
  [super dealloc];
}
@end

// The root owns the clip, the clip owns a single translated container and its
// children share the same small atlas. No per-display-tick host work is needed.
CALayer *wox_present_sprites(CALayer *root, CALayer *clip, WoxSpriteBatch *batch, CGFloat z) {
  if (batch == nil) {
    [clip removeFromSuperlayer];
    return nil;
  }
  if (clip == nil) {
    clip = [WoxSpriteClip layer];
    clip.masksToBounds = YES;
    clip.zPosition = z;
    [root addSublayer:clip];
    CALayer *group = [CALayer layer];
    group.anchorPoint = CGPointZero;
    group.allowsGroupOpacity = YES;
    [clip addSublayer:group];
  }
  // Matching bounds and frame origins keep sprite positions window-relative.
  CGRect viewport = CGRectInset(root.bounds, batch->inset, batch->inset);
  WoxSpriteClip *state = (WoxSpriteClip *)clip;
  CALayer *group = clip.sublayers.firstObject;
  BOOL down = [group contentsAreFlipped];
  if (batch->duration == 0 && state->stationary == batch && state->flipped == down &&
      CGRectEqualToRect(group.bounds, root.bounds) && CGRectEqualToRect(clip.bounds, viewport)) return clip;
  [state->stationary release];
  state->stationary = batch->duration == 0 ? [batch retain] : nil;
  state->flipped = down;
  clip.bounds = viewport;
  clip.frame = viewport;
  clip.cornerRadius = MAX(0, batch->radius - batch->inset);
  clip.backgroundColor = batch->fill;
  group.bounds = root.bounds;
  group.opacity = batch->opacity;
  NSArray<CALayer *> *layers = [[group.sublayers copy] autorelease];
  NSUInteger count = batch->sprites.length / sizeof(WoxAtlasSprite);
  const WoxAtlasSprite *items = batch->sprites.bytes;
  CGFloat width = CGImageGetWidth(batch->atlas), height = CGImageGetHeight(batch->atlas);
  // AppKit's backing layer can flip its child geometry. Atlas coordinates
  // always start at the top left, independently of that window transform.
  for (NSUInteger i = 0; i < count; i++) {
    CALayer *item = i < layers.count ? layers[i] : [CALayer layer];
    if (i >= layers.count) [group addSublayer:item];
    WoxAtlasSprite r = items[i];
    item.contents = (__bridge id)batch->atlas;
    item.contentsRect = CGRectMake(r.sx/width, r.sy/height, r.sw/width, r.sh/height);
    item.frame = CGRectMake(r.x, down ? r.y : group.bounds.size.height - r.y - r.h, r.w, r.h);
  }
  for (NSUInteger i = count; i < layers.count; i++) [layers[i] removeFromSuperlayer];

  CGPoint end = batch->delta;
  if (!down) end.y = -end.y;
  group.position = end;
  if (batch->duration == 0) {
    // A fade can finish before the previous translation segment ends.
    [group removeAnimationForKey:@"translation"];
    return clip;
  }
  CABasicAnimation *slide = [CABasicAnimation animationWithKeyPath:@"position"];
  slide.fromValue = [NSValue valueWithPoint:NSZeroPoint];
  slide.toValue = [NSValue valueWithPoint:end];
  slide.timingFunction = [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionLinear];
  slide.beginTime = [group convertTime:batch->start fromLayer:nil];
  slide.duration = batch->duration;
  [group addAnimation:slide forKey:@"translation"];
  return clip;
}

// Pause a still-moving batch with overlapping sprites, then resume on the
// same layer. The tint below the sprites must never join the fade.
int32_t wox_darwin_test_stationary_sprites(void) {
  @autoreleasepool {
    CALayer *root = [CALayer layer];
    root.bounds = CGRectMake(0, 0, 240, 120);
    WoxSpriteBatch *batch = [[[WoxSpriteBatch alloc] init] autorelease];
    uint8_t pixels[64] = {0};
    batch->atlas = wox_copy_layer_image(pixels, 4, 4);
    batch->fill = CGColorCreateSRGB(0, 0, 1, 1);
    WoxAtlasSprite items[] = {{0, 0, 4, 4, 12, 16, 2, 2}, {0, 0, 4, 4, 13, 16, 2, 2}};
    batch->sprites = [[NSData alloc] initWithBytes:items length:sizeof(items)];
    batch->opacity = 1;
    batch->delta = CGPointMake(10, 5);
    batch->duration = 1;
    batch->start = CACurrentMediaTime();
    CALayer *clip = wox_present_sprites(root, nil, batch, -1);
    CALayer *group = clip.sublayers.firstObject;
    if (![group animationForKey:@"translation"]) return 1;
    batch->duration = 0;
    batch->delta = CGPointZero;
    batch->opacity = 0.25;
    wox_present_sprites(root, clip, batch, -1);
    if ([group animationForKey:@"translation"] || !CGPointEqualToPoint(group.position, CGPointZero)) return 2;
    if (!group.allowsGroupOpacity || group.opacity != 0.25 || clip.opacity != 1 || !CGColorEqualToColor(clip.backgroundColor, batch->fill)) return 3;
    if (group.sublayers.count != 2 || group.sublayers.firstObject.opacity != 1) return 4;
    CALayer *first = group.sublayers.firstObject;
    first.position = CGPointZero;
    wox_present_sprites(root, clip, batch, -1);
    if (!CGPointEqualToPoint(first.position, CGPointZero)) return 7;
    root.bounds = CGRectMake(0, 0, 260, 160);
    wox_present_sprites(root, clip, batch, -1);
    if (CGPointEqualToPoint(first.position, CGPointZero) || !CGRectEqualToRect(root.bounds, group.bounds)) return 8;
    batch->duration = 1;
    batch->delta = CGPointMake(10, 5);
    batch->opacity = 0.625;
    wox_present_sprites(root, clip, batch, -1);
    if (group.opacity != 0.625 || ![group animationForKey:@"translation"]) return 5;
    wox_present_sprites(root, clip, nil, -1);
    return root.sublayers.count == 0 ? 0 : 6;
  }
}
