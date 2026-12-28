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

// The root owns the clip, the clip owns a single translated container and its
// children share the same small atlas. No per-display-tick host work is needed.
CALayer *wox_present_sprites(CALayer *root, CALayer *clip, WoxSpriteBatch *batch, CGFloat z) {
  if (batch == nil) {
    [clip removeFromSuperlayer];
    return nil;
  }
  if (clip == nil) {
    clip = [CALayer layer];
    clip.masksToBounds = YES;
    clip.zPosition = z;
    [root addSublayer:clip];
    CALayer *group = [CALayer layer];
    group.anchorPoint = CGPointZero;
    [clip addSublayer:group];
  }
  // Matching bounds and frame origins keep sprite positions window-relative.
  CGRect viewport = CGRectInset(root.bounds, batch->inset, batch->inset);
  clip.bounds = viewport;
  clip.frame = viewport;
  clip.cornerRadius = MAX(0, batch->radius - batch->inset);
  clip.backgroundColor = batch->fill;
  CALayer *group = clip.sublayers.firstObject;
  group.bounds = root.bounds;
  NSArray<CALayer *> *layers = [[group.sublayers copy] autorelease];
  NSUInteger count = batch->sprites.length / sizeof(WoxAtlasSprite);
  const WoxAtlasSprite *items = batch->sprites.bytes;
  CGFloat width = CGImageGetWidth(batch->atlas), height = CGImageGetHeight(batch->atlas);
  // AppKit's backing layer can flip its child geometry. Atlas coordinates
  // always start at the top left, independently of that window transform.
  BOOL down = [group contentsAreFlipped];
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
  CABasicAnimation *slide = [CABasicAnimation animationWithKeyPath:@"position"];
  slide.fromValue = [NSValue valueWithPoint:NSZeroPoint];
  slide.toValue = [NSValue valueWithPoint:end];
  slide.timingFunction = [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionLinear];
  slide.beginTime = [group convertTime:batch->start fromLayer:nil];
  slide.duration = batch->duration;
  [group addAnimation:slide forKey:@"translation"];
  return clip;
}
