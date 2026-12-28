//go:build darwin

#import "native_darwin_platform.h"
#import <QuartzCore/CATransaction.h>

@implementation WoxNonactivatingPanel
- (BOOL)canBecomeKeyWindow {
  return NO;
}

- (BOOL)canBecomeMainWindow {
  return NO;
}
@end

CGFloat wox_darwin_conceal_window(NSWindow *window) {
  CGFloat alpha = window.alphaValue;
  window.alphaValue = 0.0;
  return alpha;
}

// Surface cleanup flushes while the owner is still ordered in. Its attached
// panels have independent alpha values, so that flush must conceal them too.
// Each panel still retires its own renderer under its own lock.
void wox_darwin_order_out_window(NSWindow *window, dispatch_block_t release_surfaces) {
  NSArray<NSWindow *> *children = window.childWindows;
  NSMapTable<NSWindow *, NSNumber *> *saved = nil;
  if (children.count > 0) {
    saved = [NSMapTable strongToStrongObjectsMapTable];
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    for (NSWindow *child in children) {
      if ([child isKindOfClass:[WoxNonactivatingPanel class]]) {
        [saved setObject:@(wox_darwin_conceal_window(child)) forKey:child];
      }
    }
  }
  CGFloat alpha = wox_darwin_conceal_window(window);
  if (children.count > 0) [CATransaction commit];

  release_surfaces();
  [window orderOut:nil];
  window.alphaValue = alpha;
  for (NSWindow *child in saved) {
    child.alphaValue = [saved objectForKey:child].doubleValue;
  }
}
