#import "../native_darwin_platform.h"
#import <QuartzCore/CATransaction.h>

// Exercise the same panel classes and ordering as a passive accessory.
static NSPanel *panel(Class type, CGFloat y, CGFloat alpha) {
  NSPanel *p = [[type alloc] initWithContentRect:NSMakeRect(40, y, 80, 20)
                                     styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
                                       backing:NSBackingStoreBuffered defer:NO];
  p.hidesOnDeactivate = NO;
  p.animationBehavior = NSWindowAnimationBehaviorNone;
  p.alphaValue = alpha;
  return [p autorelease];
}

// Inspect the cleanup flush itself. Checking only after orderOut would miss
// a panel that stayed visible while the owner released its backing surfaces.
int main(void) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    NSPanel *owner = panel([NSPanel class], 40, 0.75);
    NSPanel *child = panel([WoxNonactivatingPanel class], 60, 0.5);
    NSPanel *other = panel([NSPanel class], 80, 1);
    for (int pass = 0; pass < 2; pass++) {
      [owner orderFrontRegardless];
      [child orderFrontRegardless];
      [other orderFrontRegardless];
      [owner addChildWindow:child ordered:NSWindowAbove];
      [owner addChildWindow:other ordered:NSWindowAbove];
      [CATransaction flush];
      if (!owner.visible || !child.visible || owner.alphaValue != 0.75 || child.alphaValue != 0.5) return 1;
      __block BOOL concealed = NO;
      wox_darwin_order_out_window(owner, ^{
        [CATransaction flush];
        concealed = owner.visible && child.visible && owner.alphaValue == 0 && child.alphaValue == 0 && other.alphaValue == 1;
      });
      if (!concealed) return 2;
      if (owner.visible || child.visible || owner.alphaValue != 0.75 || child.alphaValue != 0.5) return 3;
      [owner removeChildWindow:child];
      [owner removeChildWindow:other];
    }
    [owner orderFrontRegardless];
    [child orderFrontRegardless];
    wox_darwin_order_out_window(owner, ^{ [CATransaction flush]; });
    if (!child.visible || child.alphaValue != 0.5) return 4;
    [child orderOut:nil];
  }
  return 0;
}
