#ifndef WOX_NATIVE_DARWIN_PLATFORM_H
#define WOX_NATIVE_DARWIN_PLATFORM_H

#import <Cocoa/Cocoa.h>
#import <dispatch/dispatch.h>

@interface WoxNonactivatingPanel : NSPanel
@end

// Nonactivating fullscreen overlays share AppKit focus and cursor ownership with runtime-managed windows.
@interface WoxOverlayPanel : NSPanel {
  BOOL _owns_cursor_control;
}
@property(nonatomic, assign) BOOL woxNonactivating;
@end

// Call these AppKit primitives on the main thread, using dispatch_sync when entering from a worker.
void wox_darwin_dispatch_sync(dispatch_block_t block);
CGFloat wox_darwin_desktop_top(void);
// Conceal the whole window while it is still ordered in for surface cleanup.
// A reusable window can restore the returned alpha once it is ordered out.
CGFloat wox_darwin_conceal_window(NSWindow *window);
// Hide the owner and its passive panels together before releasing the owner's surfaces.
void wox_darwin_order_out_window(NSWindow *window, dispatch_block_t release_surfaces);
// Returns a retained image; the feature owning the capture must release it.
CGImageRef wox_darwin_copy_display_image(CGDirectDisplayID display_id);
void wox_darwin_log_window_state(const char *stage, const void *owner, NSString *detail);

#endif
