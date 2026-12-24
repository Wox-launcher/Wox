#import "file_preview_darwin.h"
#import <Quartz/Quartz.h>
#import <QuartzCore/QuartzCore.h>
#import <WebKit/WebKit.h>

// The parent and host both use top-left logical points. Quick Look owns the
// document's internal scroll position, zoom and backing scale.
@interface WoxFilePreviewHost : NSView
@property(nonatomic, assign) QLPreviewView *preview;
@property(nonatomic, assign) NSRect occlusion;
@property(nonatomic, assign) CFTimeInterval fitDeadline;
@end

@implementation WoxFilePreviewHost
- (BOOL)isFlipped {
  return YES;
}

- (NSView *)documentTarget {
  return [self.preview hitTest:NSMakePoint(NSMidX(self.bounds), NSMidY(self.bounds))];
}

// Some Quick Look providers expose a fixed-width page in a standard WebKit view.
// Fit portrait Letter (612 points) and A4 without affecting other providers.
- (void)fitDocument:(NSNotification *)notification {
  NSView *target = [self documentTarget];
  if ([target isKindOfClass:WKWebView.class]) {
    WKWebView *document = (WKWebView *)target;
    document.pageZoom = MAX(0.5, MIN(1, NSWidth(self.bounds) / 612.0));
  } else if (CACurrentMediaTime() < self.fitDeadline) {
    return;
  }
  [[NSNotificationCenter defaultCenter] removeObserver:self name:NSWindowDidUpdateNotification object:self.window];
}

- (NSView *)hitTest:(NSPoint)point {
  if (NSPointInRect(point, self.occlusion)) return nil;
  // Let AppKit track scrollbar drags without making document body clicks
  // move focus away from the launcher query.
  switch (NSApp.currentEvent.type) {
    case NSEventTypeLeftMouseDown: {
      CGFloat gutter = [NSScroller scrollerWidthForControlSize:NSControlSizeRegular scrollerStyle:NSScroller.preferredScrollerStyle];
      if (point.x >= NSMaxX(self.frame) - gutter || point.y >= NSMaxY(self.frame) - gutter) {
        // AppKit assigns first responder after hit testing, even for a scrollbar.
        // Only reclaim it if this document took it from the parent render view.
        if (self.window.firstResponder == self.superview && NSPointInRect(point, self.frame)) {
          dispatch_async(dispatch_get_main_queue(), ^{
            NSResponder *responder = self.window.firstResponder;
            if ([responder isKindOfClass:NSView.class] && [(NSView *)responder isDescendantOf:self]) {
              [self.window makeFirstResponder:self.superview];
            }
          });
        }
        return [super hitTest:point];
      }
      return nil;
    }
    case NSEventTypeRightMouseDown:
    case NSEventTypeOtherMouseDown:
      return nil;
    default:
      return [super hitTest:point];
  }
}
@end

// The render view owns the host. No raw view pointer survives a window close.
static WoxFilePreviewHost *file_preview_host(NSView *parent) {
  for (NSView *view in parent.subviews) {
    if ([view isKindOfClass:WoxFilePreviewHost.class]) return (WoxFilePreviewHost *)view;
  }
  return nil;
}

int32_t wox_file_preview_show(WoxDarwinWindow *window, const char *path, float x, float y, float width, float height, float radius) {
  @autoreleasepool {
    NSView *parent = wox_darwin_window_render_view(window);
    NSString *name = [NSString stringWithUTF8String:path];
    if (!parent || !name.isAbsolutePath) return 0;
    NSRect frame = NSMakeRect(x, y, width, height);
    WoxFilePreviewHost *host = file_preview_host(parent);
    if (!host) {
      host = [[[WoxFilePreviewHost alloc] initWithFrame:frame] autorelease];
      host.wantsLayer = YES;
      host.layer.masksToBounds = YES;
      host.layer.zPosition = 1;
      QLPreviewView *preview = [[[QLPreviewView alloc] initWithFrame:host.bounds style:QLPreviewViewStyleNormal] autorelease];
      if (!preview) return 0;
      preview.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
      preview.shouldCloseWithWindow = YES;
      [host addSubview:preview];
      host.preview = preview;
      [parent addSubview:host positioned:NSWindowAbove relativeTo:nil];
    } else {
      host.frame = frame;
    }
    host.layer.cornerRadius = MAX(0, MIN(radius, MIN(width, height) / 2));
    NSURL *url = [NSURL fileURLWithPath:name];
    // Reassigning the item when the window resizes would jump back to the top.
    if (![host.preview.previewItem.previewItemURL isEqual:url]) host.preview.previewItem = url;
    // The content view arrives asynchronously. Stop observing once fitted or
    // after a bounded wait for providers that draw their own document surface.
    NSNotificationCenter *notifications = NSNotificationCenter.defaultCenter;
    [notifications removeObserver:host name:NSWindowDidUpdateNotification object:host.window];
    host.fitDeadline = CACurrentMediaTime() + 5;
    [notifications addObserver:host selector:@selector(fitDocument:) name:NSWindowDidUpdateNotification object:host.window];
    return 1;
  }
}

void wox_file_preview_hide(WoxDarwinWindow *window) {
  @autoreleasepool {
    WoxFilePreviewHost *host = file_preview_host(wox_darwin_window_render_view(window));
    if (!host) return;
    [NSNotificationCenter.defaultCenter removeObserver:host name:NSWindowDidUpdateNotification object:host.window];
    [host.preview close];
    [host removeFromSuperview];
  }
}

// Clip the same rectangle excluded from hit testing so Wox overlays stay interactive.
void wox_file_preview_occlude(WoxDarwinWindow *window, float x, float y, float width, float height) {
  @autoreleasepool {
    WoxFilePreviewHost *host = file_preview_host(wox_darwin_window_render_view(window));
    if (!host) return;
    host.occlusion = NSIntersectionRect(host.frame, NSMakeRect(x, y, width, height));
    if (NSIsEmptyRect(host.occlusion)) {
      host.layer.mask = nil;
      return;
    }
    NSRect cutout = [host convertRect:host.occlusion fromView:host.superview];
    CGMutablePathRef path = CGPathCreateMutable();
    CGPathAddRect(path, NULL, host.bounds);
    CGPathAddRect(path, NULL, cutout);
    CAShapeLayer *mask = [CAShapeLayer layer];
    mask.frame = host.bounds;
    mask.fillRule = kCAFillRuleEvenOdd;
    mask.path = path;
    CGPathRelease(path);
    host.layer.mask = mask;
  }
}

// Send a standard AppKit page command to the document without making it first responder.
int32_t wox_file_preview_scroll_page(WoxDarwinWindow *window, int32_t forward) {
  @autoreleasepool {
    WoxFilePreviewHost *host = file_preview_host(wox_darwin_window_render_view(window));
    if (!host) return 0;
    NSView *target = [host documentTarget];
    return [target tryToPerform:forward ? @selector(scrollPageDown:) : @selector(scrollPageUp:) with:nil];
  }
}
