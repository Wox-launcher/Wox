#pragma once

#import <QuartzCore/QuartzCore.h>
#import "native_darwin.h"

// The render worker copies a batch. Only an accepted presentation may mutate layers.
@interface WoxSpriteBatch : NSObject {
@public
  CGImageRef atlas;
  CGColorRef fill;
  NSData *sprites;
  CGFloat radius, inset, opacity;
  CGPoint delta;
  CFTimeInterval start, duration;
}
@end

CALayer *wox_present_sprites(CALayer *root, CALayer *clip, WoxSpriteBatch *batch, CGFloat z);
