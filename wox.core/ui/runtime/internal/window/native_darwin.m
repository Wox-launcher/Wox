//go:build darwin

#import "native_darwin.h"
#import "native_font_weight.h"
#import "moving_sprites_darwin.h"
#import "floating_material_darwin.h"
#import "native_darwin_platform.h"

#import <CoreImage/CoreImage.h>
#import <Carbon/Carbon.h>
#import <Cocoa/Cocoa.h>
#import <CoreText/CoreText.h>
#import <CoreVideo/CoreVideo.h>
#import <IOSurface/IOSurface.h>
#import <QuartzCore/CAAnimation.h>
#import <QuartzCore/CALayer.h>
#import <QuartzCore/CAMediaTimingFunction.h>
#import <QuartzCore/CATransaction.h>
#import <WebKit/WebKit.h>
#import <dispatch/dispatch.h>

#include <dlfcn.h>
#include <math.h>
#include <pthread.h>
#include <stdbool.h>
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <time.h>

extern int32_t woxGoDarwinStart(uintptr_t context);
extern void woxGoDarwinCloseRequested(uintptr_t context);
extern void woxGoDarwinMaximizeRequested(uintptr_t context);
extern void woxGoDarwinProtocolURL(uintptr_t context, const char *url);
extern void woxGoDarwinOpenFile(uintptr_t context, const char *path);
extern void woxGoDarwinWebViewMessage(uintptr_t context, const char *message);
extern void woxGoDarwinWebViewHideRequested(uintptr_t context);
extern void woxGoDarwinWebViewOpenInBrowser(uintptr_t context);
extern void woxGoDarwinWebViewTooltip(uintptr_t context, int32_t visible, const char *text, float x, float y, float width, float height);
extern void woxGoDarwinWebViewNavigationChanged(uintptr_t context, const char *url, int32_t can_go_back, int32_t can_go_forward);
extern void woxGoDarwinCall(uintptr_t context);
extern void woxGoDarwinDisplayChanged(uintptr_t context);
extern void woxGoDarwinBoundsChanged(uintptr_t context);
extern void woxGoDarwinOcclusionChanged(uintptr_t context, int32_t occluded);
extern void woxGoDarwinFrame(uintptr_t context, float width, float height, int32_t pixel_width, int32_t pixel_height, float scale);
extern void woxGoDarwinFrameSync(uintptr_t context, float width, float height, int32_t pixel_width, int32_t pixel_height, float scale, int32_t transactional);
extern void woxGoDarwinPresentationDiagnostic(uintptr_t context, uint64_t frame_id, uint8_t event, uint8_t renderer_kind, uint64_t sequence, uint64_t generation, uint64_t current_generation);
extern void woxGoDarwinWindowDiagnostic(const char *detail);
extern void woxGoDarwinBeforeFocus(uintptr_t context);
extern void woxGoDarwinFocus(uintptr_t context, uint64_t epoch, int32_t active);
extern void woxGoDarwinHideOnBlur(uintptr_t context, WoxDarwinWindow *window);
extern int32_t woxGoDarwinKey(uintptr_t context, const char *key, uint8_t modifiers, int32_t down, int32_t repeat, int32_t composing);
extern void woxGoDarwinWebViewEscapeDiagnostic(uintptr_t context, const char *detail);
extern void woxGoDarwinTextInput(uintptr_t context, uint8_t kind, const char *text);
extern void woxGoDarwinPointer(uintptr_t context, uint8_t kind, float x, float y, uint8_t button, float scroll_x, float scroll_y, double wheel_ticks, uint8_t phase, float magnification, uint8_t modifiers);
extern void woxGoDarwinFileDrop(uintptr_t context, const char *paths);
extern void woxGoDarwinFileDragEnded(uintptr_t context, int32_t status);
extern int32_t woxGoDarwinAccessibilityAction(uintptr_t context, uint64_t node_id, const char *action, const char *value);

enum {
  WOX_KEY_MODIFIER_SHIFT = 1 << 0,
  WOX_KEY_MODIFIER_CONTROL = 1 << 1,
  WOX_KEY_MODIFIER_ALT = 1 << 2,
  WOX_KEY_MODIFIER_META = 1 << 3,
  WOX_TEXT_INPUT_COMMIT = 0,
  WOX_TEXT_INPUT_COMPOSE = 1,
  WOX_POINTER_MOVE = 0,
  WOX_POINTER_ENTER = 1,
  WOX_POINTER_LEAVE = 2,
  WOX_POINTER_DOWN = 3,
  WOX_POINTER_UP = 4,
  WOX_POINTER_SCROLL = 5,
  WOX_POINTER_MAGNIFY = 6,
  WOX_SCROLL_UNSPECIFIED = 0,
  WOX_SCROLL_BEGAN = 1,
  WOX_SCROLL_DIRECT = 2,
  WOX_SCROLL_MOMENTUM = 3,
  WOX_ACCESSIBILITY_STATE_ENABLED = 1 << 0,
  WOX_ACCESSIBILITY_STATE_FOCUSABLE = 1 << 1,
  WOX_ACCESSIBILITY_STATE_FOCUSED = 1 << 2,
  WOX_ACCESSIBILITY_STATE_SELECTED = 1 << 3,
  WOX_ACCESSIBILITY_STATE_CHECKED = 1 << 4,
  WOX_ACCESSIBILITY_STATE_EXPANDED = 1 << 5,
  WOX_ACCESSIBILITY_STATE_READ_ONLY = 1 << 6,
  WOX_ACCESSIBILITY_STATE_PROTECTED = 1 << 7,
  WOX_ACCESSIBILITY_STATE_HIDDEN = 1 << 8,
  WOX_ACCESSIBILITY_ACTION_FOCUS = 1 << 0,
  WOX_ACCESSIBILITY_ACTION_ACTIVATE = 1 << 1,
  WOX_ACCESSIBILITY_ACTION_SET_VALUE = 1 << 2,
  WOX_ACCESSIBILITY_ACTION_TOGGLE = 1 << 3,
  WOX_ACCESSIBILITY_ACTION_INCREMENT = 1 << 4,
  WOX_ACCESSIBILITY_ACTION_DECREMENT = 1 << 5,
  WOX_ACCESSIBILITY_ACTION_SCROLL = 1 << 6,
  WOX_ACCESSIBILITY_ACTION_DISMISS = 1 << 7,
  WOX_RENDER_DIAGNOSTIC_WINDOW_UNAVAILABLE = 1,
  WOX_RENDER_DIAGNOSTIC_RENDERER_REPLACED = 2,
  WOX_RENDER_DIAGNOSTIC_GENERATION_MISMATCH = 3,
  WOX_RENDER_DIAGNOSTIC_STALE_SEQUENCE = 4,
  WOX_RENDER_DIAGNOSTIC_RECOVERED = 5,
  WOX_RENDERER_BACKGROUND = 0,
  WOX_RENDERER_OVERLAY = 1,
};

typedef struct WoxDarwinRenderer WoxDarwinRenderer;
@class WoxDarwinSurface;
@class WoxRenderView;
@class WoxWindowDelegate;
@class WoxWebViewToolbar;
@class WoxResultDragSource;

enum { wox_cached_image_slots = 64 };

typedef struct {
  uint64_t image_id;
  CGRect source_pixels; // CGRectZero identifies a full image, including fractional source draws.
  uint64_t byte_size;
  uint64_t last_used;
  CGImageRef image;
} WoxCachedCGImage;

// Only the shaped line is reusable. Position, clipping and DPI stay on the draw context.
enum { kShortLineSlots = 64 };
typedef struct {
  NSString *text;
  NSFont *font;
  uint32_t color;
  CTLineRef line;
} WoxShortLine;

struct WoxDarwinWindow {
  bool offscreen;
  bool has_custom_window_chrome;
  bool transparent;
  bool has_custom_corner_radius;
  CGFloat custom_corner_radius;
  NSWindow *window;
  WoxRenderView *view;
  WoxWindowDelegate *delegate;
  WoxDarwinRenderer *renderer;
  WoxDarwinRenderer *overlay_renderer;
  WoxDarwinRenderer *active_renderer;
  WoxDarwinBlurWorkspace blur_workspace;
  WoxShortLine short_lines[kShortLineSlots];
  NSMutableDictionary *web_view_cache;
  NSMutableDictionary *web_view_signatures;
  NSMutableDictionary *web_view_content_keys;
  WKWebView *active_web_view;
  WoxWebViewToolbar *web_view_toolbar;
  NSString *active_web_view_key;
  NSString *active_web_view_signature;
  NSString *active_web_view_content_key;
  bool active_web_view_transient;
  bool reserve_host_escape;
  NSString *action_hotkey_js;
  char action_hotkey_key[32];
  uint8_t action_hotkey_modifiers;
  uintptr_t context;
  uint64_t epoch;
  bool visible;
  bool active;
  NSRunningApplication *previous_active_app;
  bool restore_previous_app_on_hide;
  bool hide_on_blur;
  bool screenshot_window;
  bool application_window;
  bool desktop_window;
  bool occluded;
  bool topmost;
  bool nonactivating;
  bool focus_without_activation;
  uint64_t screenshot_focus_reclaim_until_ns;
  uint64_t screenshot_focus_epoch;
  pid_t screenshot_focus_front_pid;
  uint8_t screenshot_focus_reclaims;
  CGFloat title_bar_height;
  uint8_t title_bar_controls;
  bool native_dialog_active;
  bool input_enabled;
  uint8_t pointer_cursor;
  NSCursor *web_view_cursor;
  bool pointer_over_web_view;
  bool pointer_hover_active;
  NSEvent *dispatching_pointer_event;
  NSEvent *primary_mouse_down_event;
  bool closed;
  bool render_scheduled;
  bool animation_frame_pending;
  CVDisplayLinkRef display_link;
  CGDirectDisplayID display_link_display;
  bool suppress_resize_render;
  bool synchronous_frame;
  bool embedded_surface_overlay_active;
  bool forwarding_embedded_pointer;
  atomic_uint_fast64_t presentation_generation;
  NSRect input_cursor_rect;
  NSMutableDictionary *accessibility_elements;
  NSMutableDictionary *accessibility_child_ids;
  NSMutableArray *accessibility_roots;
  uint64_t accessibility_generation;
  WoxResultDragSource *result_drag_source;
  WoxCachedCGImage cached_images[wox_cached_image_slots];
  int32_t cached_image_count;
  int32_t cached_image_slots;
  uint64_t cached_image_bytes;
  uint64_t cached_image_use_serial;
  CGImageRef cached_large_image;
  uint64_t cached_large_image_id;
  uint64_t cached_large_image_bytes;
  uint64_t large_image_candidate_id;
  int32_t large_image_candidate_frames;
  bool cache_large_images;
  bool large_image_unused;
  WoxRendererResourceStats frame_resource_stats;
};

typedef struct {
  uint64_t sequence;
  int count;
  bool unchanged; // Distinguish a layer-only update from a full repaint.
  CGRect rects[WOX_DARWIN_MAX_REGIONS];
} WoxDarwinDamageRecord;

// Materials need readable pending pixels. These groups retain a bounded before image in physical target coordinates.
typedef struct WoxDarwinComposite {
  struct WoxDarwinComposite *parent;
  bool readable;
  CGRect bounds;
  CGAffineTransform transform;
  CGFloat opacity;
  size_t left, top, width, height;
  uint8_t *before;
} WoxDarwinComposite;

struct WoxDarwinRenderer {
  CALayer *layer;
  CALayer *content_layer;
  CALayer *back_sprites, *front_sprites;
  WoxSpriteBatch *pending_back, *pending_front;
  CALayer *scene_layer;
  NSMutableArray<WoxLayerBatch *> *pending_scene;
  CALayer *highlight_layer;
  NSData *pending_highlights;
  NSMutableArray *render_surfaces;
  WoxDarwinSurface *frame_surface;
  WoxDarwinSurface *front_surface;
  uint64_t surface_busy_since_ns;
  atomic_bool bitmap_pending;
  bool last_submission_bitmap;
  CGContextRef context;
  CGSize viewport_size;
  float scale;
  uint64_t frame_id;
  uint64_t frame_generation;
  uint64_t submission_sequence;
  uint64_t presented_sequence;
  uint64_t frame_sequence;
  WoxDarwinDamageRecord frame_damage;
  WoxDarwinDamageRecord damage_history[64];
  bool frame_open;
  bool clip_active;
  CGPathRef clip_path;
  CGAffineTransform paint_transform;
  bool transform_initialized;
  bool transform_active;
  WoxDarwinComposite *composite;
  bool damage_clip_active;
  bool diagnostic_recovery_pending;
};

static void end_darwin_composite(WoxDarwinRenderer *renderer, CGFloat top, CGFloat bottom);

static CGAffineTransform darwin_paint_transform(WoxDarwinRenderer *renderer) {
  return renderer->transform_initialized ? renderer->paint_transform : CGAffineTransformIdentity;
}

// Never concatenate a singular matrix into CoreGraphics; collapsed commands paint no pixels.
static bool darwin_transform_drawable(WoxDarwinRenderer *renderer) {
  CGAffineTransform t = darwin_paint_transform(renderer);
  return t.a * t.d - t.b * t.c != 0;
}

// The paint state stays at the top of the stack so clips/layers can change without inverting a matrix.
static void suspend_darwin_transform(WoxDarwinRenderer *renderer) {
  if (renderer->transform_active) {
    CGContextRestoreGState(renderer->context);
    renderer->transform_active = false;
  }
}

static void resume_darwin_transform(WoxDarwinRenderer *renderer) {
  CGAffineTransform transform = darwin_paint_transform(renderer);
  if (!CGAffineTransformIsIdentity(transform) && darwin_transform_drawable(renderer)) {
    CGContextSaveGState(renderer->context);
    CGContextConcatCTM(renderer->context, transform);
    renderer->transform_active = true;
  }
}

// Remove the portable clip beneath the paint state, preserving the requested command matrix.
static void clear_darwin_clip(WoxDarwinRenderer *renderer) {
  suspend_darwin_transform(renderer);
  if (renderer->clip_active) {
    CGContextRestoreGState(renderer->context);
    renderer->clip_active = false;
  }
  if (renderer->clip_path != NULL) {
    CGPathRelease(renderer->clip_path);
    renderer->clip_path = NULL;
  }
  resume_darwin_transform(renderer);
}

// Exact clips are in target logical space, independent of a later child's matrix.
static void set_darwin_clip_path(WoxDarwinRenderer *renderer, CGPathRef path) {
  clear_darwin_clip(renderer);
  suspend_darwin_transform(renderer);
  CGContextSaveGState(renderer->context);
  CGContextAddPath(renderer->context, path);
  CGContextClip(renderer->context);
  renderer->clip_path = CGPathRetain(path);
  renderer->clip_active = true;
  resume_darwin_transform(renderer);
}

// Encoding failure can leave composite groups open; unwind before releasing the frame context.
static void unwind_darwin_drawing_state(WoxDarwinRenderer *renderer) {
  clear_darwin_clip(renderer);
  suspend_darwin_transform(renderer);
  while (renderer->composite != NULL) end_darwin_composite(renderer, 0, 0);
}

static NSInteger wox_open_window_count = 0;
// Short-lived UI tasks keep AppKit running across gaps between native windows.
static BOOL wox_task_owned_loop;
static BOOL wox_application_did_finish_launching;
static NSInteger wox_unpinned_application_window_count = 0;
static _Atomic uint64_t wox_darwin_last_accessory_transition_ns = 0;
static _Atomic bool wox_darwin_pending_accessory_deactivation = false;
static WoxDarwinWindow *wox_darwin_pending_focus_panel = NULL;
static uint64_t wox_darwin_pending_focus_since_ns = 0;
static const uint64_t wox_darwin_accessory_deactivation_ttl_ns = 150ULL * 1000000ULL;
static const CGFloat wox_window_corner_radius = 14.0;
static CGFloat desktop_top(void);
static void update_darwin_activation_policy(void);
static void emit_focus(WoxDarwinWindow *window, bool active);

static uint64_t wox_darwin_main_turn_start_ns = 0;
static uint64_t wox_darwin_last_show_ns = 0;
static const char *wox_darwin_last_main_phase = "idle";
static uint64_t wox_darwin_last_phase_ns = 0;

static uint64_t wox_darwin_monotonic_ns(void) {
  return clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
}

static bool wox_darwin_accessory_deactivation_within_ttl(uint64_t transition_ns, uint64_t now_ns) {
  return transition_ns != 0 && now_ns >= transition_ns && (now_ns - transition_ns) < wox_darwin_accessory_deactivation_ttl_ns;
}

static bool wox_darwin_can_reclaim_accessory_focus(bool pending, uint64_t transition_ns, uint64_t now_ns, bool has_other_key_window, NSUInteger pressed_mouse_buttons) {
  return pending && !has_other_key_window && pressed_mouse_buttons == 0 &&
         wox_darwin_accessory_deactivation_within_ttl(transition_ns, now_ns);
}

// AppKit can resign twice during an activation handoff. A different foreground app
// indicates an actual switch, even when the activation request is still pending.
static bool wox_darwin_panel_activation_bounced(bool app_active, pid_t previous_pid, pid_t front_pid) {
  return !app_active && previous_pid > 0 && previous_pid == front_pid;
}

// Recheck the handoff both when the panel loses key focus and when the app resigns.
static bool can_reclaim_pending_panel(WoxDarwinWindow *panel) {
  if (panel == NULL || panel->closed || !panel->visible || panel->native_dialog_active || panel->result_drag_source != NULL ||
      ([NSEvent modifierFlags] & NSEventModifierFlagCommand) != 0) {
    return false;
  }
  bool pending = atomic_load(&wox_darwin_pending_accessory_deactivation);
  if (!pending) {
    pending = wox_darwin_panel_activation_bounced(
        NSApp.isActive, panel->previous_active_app.processIdentifier, NSWorkspace.sharedWorkspace.frontmostApplication.processIdentifier);
  }
  return wox_darwin_can_reclaim_accessory_focus(pending, wox_darwin_pending_focus_since_ns, wox_darwin_monotonic_ns(), NSApp.keyWindow != nil, [NSEvent pressedMouseButtons]);
}

static const uint64_t wox_darwin_screenshot_focus_reclaim_ttl_ns = 250ULL * 1000000ULL;
static const uint8_t wox_darwin_screenshot_focus_max_reclaims = 2;

static bool wox_darwin_can_reclaim_screenshot_focus(
    bool screenshot_window,
    bool nonactivating,
    bool visible,
    bool native_dialog_active,
    uint64_t reclaim_until_ns,
    uint64_t now_ns,
    uint8_t reclaims,
    bool has_other_key_window,
    NSUInteger pressed_mouse_buttons,
    pid_t expected_front_pid,
    pid_t current_front_pid) {
  if (!screenshot_window || nonactivating || !visible || native_dialog_active) {
    return false;
  }
  if (reclaim_until_ns == 0 || now_ns >= reclaim_until_ns || reclaims >= wox_darwin_screenshot_focus_max_reclaims) {
    return false;
  }
  if (has_other_key_window || pressed_mouse_buttons != 0) {
    return false;
  }
  if (expected_front_pid != 0 && current_front_pid != 0 && current_front_pid != expected_front_pid) {
    return false;
  }
  return true;
}

// Returns true only while a Regular -> Accessory deactivation notification is still
// expected within its short TTL. Expired state is cleared so a later user-initiated
// app switch can never be suppressed or reclaimed.
static bool wox_darwin_accessory_deactivation_pending_now(void) {
  if (!atomic_load(&wox_darwin_pending_accessory_deactivation)) {
    return false;
  }
  if (!wox_darwin_accessory_deactivation_within_ttl(atomic_load(&wox_darwin_last_accessory_transition_ns), wox_darwin_monotonic_ns())) {
    atomic_store(&wox_darwin_pending_accessory_deactivation, false);
    if ([NSThread isMainThread]) {
      wox_darwin_pending_focus_panel = NULL;
    }
    return false;
  }
  return true;
}

static void wox_darwin_note_main_phase(const char *phase) {
  if (![NSThread isMainThread]) {
    return;
  }
  wox_darwin_last_main_phase = phase != NULL ? phase : "unknown";
  wox_darwin_last_phase_ns = wox_darwin_monotonic_ns();
}

static void wox_darwin_log_main_stall(const char *kind, uint64_t cost_ms, uint64_t now_ns, NSString *extra) {
  static bool logging = false;
  if (logging) {
    return;
  }
  logging = true;
  uint64_t since_show_ms = wox_darwin_last_show_ns != 0 && now_ns >= wox_darwin_last_show_ns ? (now_ns - wox_darwin_last_show_ns) / 1000000ULL : 0;
  uint64_t phase_age_ms = wox_darwin_last_phase_ns != 0 && now_ns >= wox_darwin_last_phase_ns ? (now_ns - wox_darwin_last_phase_ns) / 1000000ULL : 0;
  NSMutableString *msg = [NSMutableString stringWithFormat:
      @"stage=main_stall kind=%s costMs=%llu sinceShowMs=%llu lastPhase=%s phaseAgeMs=%llu appActive=%d keyWindow=%d",
      kind != NULL ? kind : "unknown",
      (unsigned long long)cost_ms,
      (unsigned long long)since_show_ms,
      wox_darwin_last_main_phase != NULL ? wox_darwin_last_main_phase : "unknown",
      (unsigned long long)phase_age_ms,
      NSApp.isActive ? 1 : 0,
      NSApp.keyWindow != nil ? 1 : 0];
  if (extra != nil && extra.length > 0) {
    [msg appendFormat:@" %@", extra];
  }
  woxGoDarwinWindowDiagnostic(msg.UTF8String);
  logging = false;
}

static void wox_darwin_main_runloop_observer(CFRunLoopObserverRef observer, CFRunLoopActivity activity, void *info) {
  (void)observer;
  (void)info;
  uint64_t now_ns = wox_darwin_monotonic_ns();
  if (activity == kCFRunLoopAfterWaiting) {
    wox_darwin_main_turn_start_ns = now_ns;
    wox_darwin_last_main_phase = "after_waiting";
    wox_darwin_last_phase_ns = now_ns;
    return;
  }
  if (activity == kCFRunLoopBeforeTimers) {
    if (wox_darwin_main_turn_start_ns != 0 && now_ns >= wox_darwin_main_turn_start_ns) {
      uint64_t cost_ms = (now_ns - wox_darwin_main_turn_start_ns) / 1000000ULL;
      bool near_show = wox_darwin_last_show_ns != 0 && now_ns >= wox_darwin_last_show_ns && (now_ns - wox_darwin_last_show_ns) < 5000000000ULL;
      if (cost_ms >= 80 && (NSApp.isActive || near_show)) {
        wox_darwin_log_main_stall("runloop_wakeup", cost_ms, now_ns, nil);
      }
    }
    wox_darwin_main_turn_start_ns = now_ns;
    return;
  }
  if (activity == kCFRunLoopBeforeWaiting) {
    if (wox_darwin_main_turn_start_ns != 0 && now_ns >= wox_darwin_main_turn_start_ns) {
      uint64_t cost_ms = (now_ns - wox_darwin_main_turn_start_ns) / 1000000ULL;
      bool near_show = wox_darwin_last_show_ns != 0 && now_ns >= wox_darwin_last_show_ns && (now_ns - wox_darwin_last_show_ns) < 5000000000ULL;
      if (cost_ms >= 80 && (NSApp.isActive || near_show)) {
        wox_darwin_log_main_stall("runloop_sources", cost_ms, now_ns, nil);
      }
    }
    wox_darwin_main_turn_start_ns = 0;
  }
}

// is_current_darwin_application compares process identities rather than NSRunningApplication
// instance pointers, which differ between currentApplication and frontmostApplication.
static bool is_current_darwin_application(NSRunningApplication *app) {
  return app != nil && app.processIdentifier == NSRunningApplication.currentApplication.processIdentifier;
}

// save_previous_active_app_if_needed keeps the app-level focus target used by the legacy Flutter launcher.
static void save_previous_active_app_if_needed(WoxDarwinWindow *window) {
  if (window == NULL) {
    return;
  }

  NSRunningApplication *front_app = [[NSWorkspace sharedWorkspace] frontmostApplication];
  if (front_app == nil || is_current_darwin_application(front_app) || front_app.isTerminated) {
    return;
  }

  [window->previous_active_app release];
  window->previous_active_app = [front_app retain];
  window->restore_previous_app_on_hide = true;
}

// clear_previous_active_app releases a saved app when its restore lifetime ends.
static void clear_previous_active_app(WoxDarwinWindow *window) {
  if (window == NULL) {
    return;
  }
  [window->previous_active_app release];
  window->previous_active_app = nil;
  window->restore_previous_app_on_hide = false;
}

// restore_previous_active_app returns focus to the app that was frontmost before Wox was shown.
static void restore_previous_active_app(WoxDarwinWindow *window, BOOL was_wox_frontmost) {
  if (window == NULL) {
    return;
  }

  if (was_wox_frontmost && window->restore_previous_app_on_hide) {
    NSRunningApplication *previous_app = [window->previous_active_app retain];
    dispatch_async(dispatch_get_main_queue(), ^{
      // A new Wox window may become key in the same AppKit turn. Restoring
      // immediately would steal focus back and close that window on blur.
      if (NSApp.keyWindow == nil && previous_app != nil && !is_current_darwin_application(previous_app) && !previous_app.isTerminated) {
        if (@available(macOS 14.0, *)) {
          [NSApp yieldActivationToApplication:previous_app];
          [previous_app activateWithOptions:0];
        } else {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
          [previous_app activateWithOptions:NSApplicationActivateIgnoringOtherApps];
#pragma clang diagnostic pop
        }
      }
      [previous_app release];
    });
  }
  clear_previous_active_app(window);
}

// Resolve the compositor capture entry point dynamically because newer SDKs hide the declaration
// even though supported Wox targets still expose it at runtime.
static CGImageRef capture_display_image(CGDirectDisplayID display_id) {
  typedef CGImageRef (*WoxDesktopCaptureFunction)(CGRect, CGWindowListOption, CGWindowID, CGWindowImageOption);
  WoxDesktopCaptureFunction capture = (WoxDesktopCaptureFunction)dlsym(RTLD_DEFAULT, "CGWindowListCreateImage");
  return capture == NULL ? NULL : capture(CGDisplayBounds(display_id), kCGWindowListOptionOnScreenOnly, kCGNullWindowID, kCGWindowImageBestResolution);
}

// create_glass_effect_view returns a retained (+1) Liquid Glass view, or nil on
// systems older than macOS 26.
//
// The class is resolved by name and configured through KVC instead of the SDK
// symbols because the Intel release build still compiles against the macOS 15
// SDK, which does not ship NSGlassEffectView.h.
static NSView *create_glass_effect_view(NSRect frame, CGFloat corner_radius) {
  Class glass_class = NSClassFromString(@"NSGlassEffectView");
  if (glass_class == Nil) {
    return nil;
  }
  NSView *glass_view = [[glass_class alloc] initWithFrame:frame];
  glass_view.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
  [glass_view setValue:@(corner_radius) forKey:@"cornerRadius"];
  return glass_view;
}

// create_window_material_view wraps the renderer view in the process-default
// window material and returns it retained (+1) for the caller to release.
//
// Liquid Glass is preferred when the running system provides it and the Popover
// vibrancy remains the fallback on macOS 12-15. The theme's translucent
// AppBackgroundColor wash is painted by the Go UI on top of either material, so
// themes keep controlling how much of the desktop shows through.
static NSView *create_window_material_view(NSRect frame, NSView *content) {
  NSView *glass_view = create_glass_effect_view(frame, wox_window_corner_radius);
  if (glass_view != nil) {
    // contentView is the only slot AppKit guarantees to render inside the glass
    // with its legibility treatments; plain subviews have unspecified z-order.
    [glass_view setValue:content forKey:@"contentView"];
    return glass_view;
  }

  NSVisualEffectView *effect_view = [[NSVisualEffectView alloc] initWithFrame:frame];
  effect_view.material = NSVisualEffectMaterialPopover;
  effect_view.state = NSVisualEffectStateActive;
  effect_view.blendingMode = NSVisualEffectBlendingModeBehindWindow;
  effect_view.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
  effect_view.wantsLayer = YES;
  effect_view.layer.cornerRadius = wox_window_corner_radius;
  effect_view.layer.masksToBounds = YES;
  [effect_view addSubview:content];
  return effect_view;
}

// Keep the material mask and renderer clip concentric when the launcher changes height.
static void apply_render_view_clip(WoxDarwinWindow *window);
static void clear_render_view_clip(WoxDarwinWindow *window);
static void apply_window_chrome(WoxDarwinWindow *window);

static void update_window_corner_radius(WoxDarwinWindow *window) {
  if (window == NULL || window->window == nil) return;
  if (window->has_custom_window_chrome) {
    apply_render_view_clip(window);
    return;
  }
  if (!window->has_custom_corner_radius) return;
  NSView *material = window->window.contentView;
  CGFloat requested = window->has_custom_corner_radius ? window->custom_corner_radius : wox_window_corner_radius;
  CGFloat radius = fmax(0, fmin(requested, fmin(material.bounds.size.width, material.bounds.size.height)/2));
  if ([material respondsToSelector:NSSelectorFromString(@"setCornerRadius:")]) [material setValue:@(radius) forKey:@"cornerRadius"];
  material.wantsLayer = YES;
  material.layer.cornerRadius = radius;
  material.layer.masksToBounds = YES;
  [window->window invalidateShadow];
}

static bool window_uses_material_wrapper(WoxDarwinWindow *window) {
  return window != NULL && window->window != nil && window->view != nil && window->window.contentView != (NSView *)window->view;
}

static void apply_render_view_clip(WoxDarwinWindow *window) {
  if (window == NULL || window->view == nil || window->window == nil) return;
  NSView *view = (NSView *)window->view;
  view.wantsLayer = YES;
  CGFloat requested = window->has_custom_corner_radius ? window->custom_corner_radius : wox_window_corner_radius;
  CGFloat radius = fmax(0, fmin(requested, fmin(view.bounds.size.width, view.bounds.size.height) / 2));
  view.layer.cornerRadius = radius;
  view.layer.masksToBounds = YES;
  [window->window invalidateShadow];
}

static void clear_render_view_clip(WoxDarwinWindow *window) {
  if (window == NULL || window->view == nil) return;
  NSView *view = (NSView *)window->view;
  view.layer.cornerRadius = 0;
  view.layer.masksToBounds = NO;
}

// Authored app chrome paints the outline in Go UI, so Liquid Glass must not clip the window edge.
static void detach_window_material(WoxDarwinWindow *window) {
  if (window == NULL || window->screenshot_window || !window_uses_material_wrapper(window)) return;
  NSView *view = (NSView *)window->view;
  NSView *material = window->window.contentView;
  [view retain];
  if ([material respondsToSelector:NSSelectorFromString(@"setContentView:")]) {
    [material setValue:nil forKey:@"contentView"];
  }
  [view removeFromSuperview];
  view.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
  view.frame = material.bounds;
  window->window.contentView = view;
  [view release];
  apply_render_view_clip(window);
}

static void attach_window_material(WoxDarwinWindow *window) {
  if (window == NULL || window->screenshot_window || window->transparent || window_uses_material_wrapper(window)) return;
  clear_render_view_clip(window);
  NSView *view = (NSView *)window->view;
  [view retain];
  NSRect frame = view.bounds;
  window->window.contentView = nil;
  NSView *material = create_window_material_view(frame, view);
  window->window.contentView = material;
  [material release];
  [view release];
}

static void apply_window_chrome(WoxDarwinWindow *window) {
  if (window == NULL || window->screenshot_window || window->window == nil) return;
  if (window->has_custom_window_chrome) {
    detach_window_material(window);
    apply_render_view_clip(window);
  } else {
    attach_window_material(window);
  }
  [window->window makeFirstResponder:(NSView *)window->view];
  [window->window invalidateShadow];
}

@interface WoxNativeWindow : NSWindow
@end

@implementation WoxNativeWindow
- (BOOL)canBecomeKeyWindow {
  return YES;
}

- (BOOL)canBecomeMainWindow {
  return YES;
}
@end

// Position AppKit-owned buttons in content points, retaining their system size,
// title-bar hierarchy, hover tracking, accessibility, and OS-specific material.
static void update_title_bar_controls(WoxDarwinWindow *window) {
  if (window == NULL || window->closed || window->window == nil || window->screenshot_window) return;
  NSWindow *native = window->window;
  uint8_t controls = window->title_bar_controls;
  NSWindowButton types[] = {NSWindowCloseButton, NSWindowMiniaturizeButton, NSWindowZoomButton};
  for (int index = 0; index < 3; index++) {
    NSButton *button = [native standardWindowButton:types[index]];
    BOOL visible;
    if (index == 0) {
      visible = (controls & WOX_TITLE_BAR_CLOSE) != 0;
    } else if (index == 1) {
      visible = (controls & WOX_TITLE_BAR_MINIMIZE) != 0;
    } else {
      visible = (controls & (WOX_TITLE_BAR_MINIMIZE | WOX_TITLE_BAR_MAXIMIZE)) != 0;
    }
    button.hidden = !visible;
    if (!visible || button.superview == nil) continue;
    if (index == 2) {
      button.enabled = (controls & WOX_TITLE_BAR_MAXIMIZE) != 0;
      button.target = window->delegate;
      button.action = @selector(woxMaximize:);
    }
  }
  // Enabling or revealing a standard button can relayout its AppKit container.
  // Finish those changes for all three buttons before assigning any positions.
  [native.contentView.superview layoutSubtreeIfNeeded];
  for (int index = 0; index < 3; index++) {
    NSButton *button = [native standardWindowButton:types[index]];
    if (button.hidden || button.superview == nil) continue;
    NSView *content = native.contentView;
    // AppKit points are logical units; backingScaleFactor belongs only to rendering.
    CGFloat center_y = content.isFlipped ? window->title_bar_height / 2.0 : NSHeight(content.bounds) - window->title_bar_height / 2.0;
    int slot = index == 2 && (controls & WOX_TITLE_BAR_MINIMIZE) == 0 ? 1 : index;
    NSPoint center = [button.superview convertPoint:NSMakePoint(23.0 + 23.0 * slot, center_y) fromView:content];
    [button setFrameOrigin:NSMakePoint(center.x - NSWidth(button.frame) / 2.0, center.y - NSHeight(button.frame) / 2.0)];
  }
}

@interface WoxApplicationDelegate : NSObject <NSApplicationDelegate> {
  uintptr_t _context;
  int32_t _startup_status;
}
- (instancetype)initWithContext:(uintptr_t)context;
- (BOOL)startRuntime;
- (int32_t)startupStatus;
@end

@implementation WoxApplicationDelegate
- (instancetype)initWithContext:(uintptr_t)context {
  self = [super init];
  if (self != nil) {
    _context = context;
  }
  return self;
}

- (BOOL)startRuntime {
  _startup_status = woxGoDarwinStart(_context);
  return _startup_status == 0 && (wox_open_window_count > 0 || wox_task_owned_loop);
}

- (int32_t)startupStatus {
  return _startup_status;
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
  (void)notification;
  wox_application_did_finish_launching = YES;
  // AppKit delivers the initial openURLs event during launch. Go must see it
  // before it can hand off to an existing instance or start a supervised child.
  if (![self startRuntime]) {
    wox_darwin_stop_run_loop();
  }
}

- (void)applicationDidChangeScreenParameters:(NSNotification *)notification {
  (void)notification;
  if (_context != 0) {
    woxGoDarwinDisplayChanged(_context);
  }
}

- (void)application:(NSApplication *)application openURLs:(NSArray<NSURL *> *)urls {
  (void)application;
  for (NSURL *url in urls) {
    NSString *scheme = [url.scheme lowercaseString];
    if ([scheme isEqualToString:@"wox"]) {
      NSString *absolute_string = url.absoluteString;
      if (absolute_string.length > 0) {
        woxGoDarwinProtocolURL(_context, absolute_string.UTF8String);
      }
      continue;
    }
    if (url.isFileURL) {
      NSString *path = url.path;
      if (path.length > 0) {
        woxGoDarwinOpenFile(_context, path.UTF8String);
      }
    }
  }
}

- (void)applicationWillBecomeActive:(NSNotification *)notification {
  (void)notification;
  wox_darwin_note_main_phase("app_will_become_active");
}

- (void)applicationDidBecomeActive:(NSNotification *)notification {
  (void)notification;
  wox_darwin_note_main_phase("app_did_become_active");
}

- (void)applicationDidResignActive:(NSNotification *)notification {
  (void)notification;
  wox_darwin_note_main_phase("app_did_resign_active");
  WoxDarwinWindow *panel = wox_darwin_pending_focus_panel;
  bool can_reclaim = can_reclaim_pending_panel(panel);
  atomic_store(&wox_darwin_pending_accessory_deactivation, false);
  wox_darwin_pending_focus_panel = NULL;
  if (can_reclaim) {
    // Restore just the panel's key focus, without activating the app again.
    [panel->window makeKeyAndOrderFront:nil];
    [panel->window makeFirstResponder:(NSResponder *)panel->view];
    emit_focus(panel, panel->window.isKeyWindow);
  } else if (panel != NULL && !panel->closed && !panel->window.isKeyWindow) {
    emit_focus(panel, false);
  }
}
@end

// A regular app's NSWindow can stay outside another app's fullscreen Space even at
// shielding level. Nonactivating panels keep screenshot surfaces in that Space without
// activating Settings; they can still accept keys unless the Wox option disables input.
@implementation WoxOverlayPanel
// Set the style during creation so AppKit initializes the panel's independent keyboard focus.
- (instancetype)initWithContentRect:(NSRect)content_rect styleMask:(NSWindowStyleMask)style backing:(NSBackingStoreType)backing defer:(BOOL)defer {
  self = [super initWithContentRect:content_rect styleMask:style | NSWindowStyleMaskNonactivatingPanel backing:backing defer:defer];
  if (self != nil) {
    self.hidesOnDeactivate = NO;
    self.becomesKeyOnlyIfNeeded = NO;
    int32_t status = wox_darwin_acquire_overlay_cursor();
    _owns_cursor_control = YES;
    if (status != 0) {
      woxGoDarwinWindowDiagnostic([NSString stringWithFormat:@"stage=cursor_acquire_failed status=%d", status].UTF8String);
    }
  }
  return self;
}

- (void)dealloc {
  if (_owns_cursor_control) {
    int32_t status = wox_darwin_release_overlay_cursor();
    if (status != 0) {
      woxGoDarwinWindowDiagnostic([NSString stringWithFormat:@"stage=cursor_restore_failed status=%d", status].UTF8String);
    }
  }
  [super dealloc];
}

- (BOOL)canBecomeKeyWindow {
  return !self.woxNonactivating;
}

- (BOOL)canBecomeMainWindow {
  return NO;
}
@end

// Sample AppKit and WindowServer together: a high-level visible window can still be absent
// from the active fullscreen Space after a management window changes the app activation policy.
void wox_darwin_log_window_state(const char *stage, const void *session, NSString *detail) {
  NSArray *onscreen = (NSArray *)CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly, kCGNullWindowID);
  NSRunningApplication *front_app = NSWorkspace.sharedWorkspace.frontmostApplication;
  NSMutableString *message = [NSMutableString stringWithFormat:
      @"stage=%s session=%p policy=%ld appActive=%d frontPID=%d keyWindow=%ld mainWindow=%ld %@",
      stage, session, (long)NSApp.activationPolicy, NSApp.isActive, front_app.processIdentifier,
      (long)NSApp.keyWindow.windowNumber, (long)NSApp.mainWindow.windowNumber, detail ?: @""];
  for (NSWindow *window in NSApp.windows) {
    if (!window.isVisible && ![window isKindOfClass:[WoxOverlayPanel class]]) {
      continue;
    }
    NSInteger onscreen_index = -1;
    for (NSUInteger index = 0; index < onscreen.count; index++) {
      NSDictionary *entry = onscreen[index];
      if ([entry[(id)kCGWindowNumber] integerValue] == window.windowNumber) {
        onscreen_index = (NSInteger)index;
        break;
      }
    }
    [message appendFormat:
        @" window={id=%ld class=%@ title=%@ level=%ld behavior=0x%lx visible=%d activeSpace=%d occlusionVisible=%d key=%d main=%d onscreenIndex=%ld framePoints=%@ scale=%.2f}",
        (long)window.windowNumber, NSStringFromClass(window.class), window.title,
        (long)window.level, (unsigned long)window.collectionBehavior, window.isVisible,
        window.isOnActiveSpace, (window.occlusionState & NSWindowOcclusionStateVisible) != 0,
        window.isKeyWindow, window.isMainWindow, (long)onscreen_index,
        NSStringFromRect(window.frame), window.backingScaleFactor];
  }
  [onscreen release];
  woxGoDarwinWindowDiagnostic(message.UTF8String);
}

@interface WoxDarwinSurface : NSObject {
@public
  IOSurfaceRef io_surface;
  NSUInteger width;
  NSUInteger height;
  atomic_uint presentation_references;
  uint64_t content_sequence;
}
- (instancetype)initWithWidth:(NSUInteger)width height:(NSUInteger)height;
@end

@implementation WoxDarwinSurface
// initWithWidth creates the shared CPU/Core Animation backing store for one window size.
- (instancetype)initWithWidth:(NSUInteger)surface_width height:(NSUInteger)surface_height {
  self = [super init];
  if (self == nil) {
    return nil;
  }
  width = surface_width;
  height = surface_height;
  atomic_init(&presentation_references, 0);

  const size_t bytes_per_element = 4;
  size_t bytes_per_row = IOSurfaceAlignProperty(kIOSurfaceBytesPerRow, width * bytes_per_element);
  size_t allocation_size = IOSurfaceAlignProperty(kIOSurfaceAllocSize, height * bytes_per_row);
  NSDictionary *properties = @{
    (id)kIOSurfaceWidth : @(width),
    (id)kIOSurfaceHeight : @(height),
    (id)kIOSurfacePixelFormat : @(kCVPixelFormatType_32BGRA),
    (id)kIOSurfaceBytesPerElement : @(bytes_per_element),
    (id)kIOSurfaceBytesPerRow : @(bytes_per_row),
    (id)kIOSurfaceAllocSize : @(allocation_size),
  };
  io_surface = IOSurfaceCreate((CFDictionaryRef)properties);
  if (io_surface == NULL) {
    [self release];
    return nil;
  }
  CGColorSpaceRef color_space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
  if (color_space != NULL) {
    CFPropertyListRef color_space_properties = CGColorSpaceCopyPropertyList(color_space);
    if (color_space_properties != NULL) {
      IOSurfaceSetValue(io_surface, kIOSurfaceColorSpace, color_space_properties);
      CFRelease(color_space_properties);
    }
    CGColorSpaceRelease(color_space);
  }
  return self;
}

- (void)dealloc {
  if (io_surface != NULL) {
    CFRelease(io_surface);
  }
  [super dealloc];
}
@end

@interface WoxRenderView : NSView <NSTextInputClient, NSDraggingDestination> {
@public
  WoxDarwinWindow *_owner;
  NSString *_marked_text;
  BOOL _ime_escape_down;
  NSRange _marked_selection;
  NSTrackingArea *_tracking_area;
  NSArray *_accessibility_children;
  NSEventModifierFlags _modifier_flags;
}
- (void)updateBackingScale;
- (void)renderFrame;
- (void)renderFrameSynchronously:(BOOL)transactional;
- (void)setWoxAccessibilityChildren:(NSArray *)children;
@end

@interface WoxResultDragSource : NSObject <NSDraggingSource> {
@public
  WoxDarwinWindow *_owner;
}
- (instancetype)initWithOwner:(WoxDarwinWindow *)owner;
@end

@implementation WoxResultDragSource
- (instancetype)initWithOwner:(WoxDarwinWindow *)owner {
  self = [super init];
  if (self != nil) {
    _owner = owner;
  }
  return self;
}

- (NSDragOperation)draggingSession:(NSDraggingSession *)session sourceOperationMaskForDraggingContext:(NSDraggingContext)context {
  (void)session;
  (void)context;
  return NSDragOperationCopy;
}

- (void)draggingSession:(NSDraggingSession *)session endedAtPoint:(NSPoint)screenPoint operation:(NSDragOperation)operation {
  (void)session;
  if (_owner == NULL || _owner->closed) {
    [self release];
    return;
  }
  NSRect source_frame = _owner->window.frame;
  int32_t status = NSPointInRect(screenPoint, source_frame) ? 2 : (operation & NSDragOperationCopy) != 0 ? 0 : 1;
  // Window owners decide whether a completed drag should hide their surface.
  // The launcher hides after exporting a result, while permission overlays must
  // remain visible until macOS confirms that the requested permission is granted.
  woxGoDarwinFileDragEnded(_owner->context, status);
  _owner->result_drag_source = NULL;
  [self release];
}
@end

@interface WoxAccessibilityElement : NSAccessibilityElement {
@public
  WoxDarwinWindow *_owner;
  uint64_t _node_id;
  uint32_t _action_flags;
  BOOL _configuring;
}
@end

@interface WoxWindowDelegate : NSObject <NSWindowDelegate> {
@public
  WoxDarwinWindow *_owner;
}
@end

static void stop_darwin_display_link(WoxDarwinWindow *window);
static void bind_darwin_display_link(WoxDarwinWindow *window);

// schedule_render coalesces ordinary state changes into one frame on the next main-queue turn.
static void schedule_render(WoxDarwinWindow *window) {
  if (window == NULL) {
    return;
  }
  dispatch_block_t request = ^{
    if (window->closed || !window->visible || window->view == nil || window->context == 0 || window->render_scheduled) {
      return;
    }
    window->render_scheduled = true;
    dispatch_async(dispatch_get_main_queue(), ^{
      if (!window->render_scheduled) {
        return;
      }
      window->render_scheduled = false;
      if (!window->closed && window->visible && window->view != nil && window->context != 0) {
        [window->view renderFrame];
      }
    });
  };
  if ([NSThread isMainThread]) {
    request();
  } else {
    dispatch_async(dispatch_get_main_queue(), request);
  }
}

// render_resize_frame presents the target-size surface in the current Core Animation transaction.
static void render_resize_frame(WoxDarwinWindow *window) {
  if (window == NULL || window->closed || !window->visible || window->view == nil || window->context == 0) {
    return;
  }
  window->render_scheduled = false;
  atomic_fetch_add_explicit(&window->presentation_generation, 1, memory_order_relaxed);
  [window->view renderFrameSynchronously:YES];
}

// run_on_main_sync serializes all AppKit access while allowing UI callbacks to reenter directly.
static void run_on_main_sync(dispatch_block_t block) {
  if ([NSThread isMainThread]) {
    block();
  } else {
    dispatch_sync(dispatch_get_main_queue(), block);
  }
}

// create_renderer owns a bounded IOSurface pool without creating a Metal command queue.
static WoxDarwinRenderer *create_renderer(CALayer *layer) {
  WoxDarwinRenderer *renderer = calloc(1, sizeof(WoxDarwinRenderer));
  if (renderer == NULL) {
    return NULL;
  }
  renderer->layer = layer;
  atomic_init(&renderer->bitmap_pending, false);
  renderer->render_surfaces = [[NSMutableArray alloc] init];
  renderer->content_layer = [[CALayer alloc] init];
  renderer->content_layer.opaque = NO;
  renderer->content_layer.needsDisplayOnBoundsChange = NO;
  // Wox supplies complete frames, including any animation. Synchronous screenshot
  // first frames have no outer resize transaction, so prevent Core Animation from
  // moving the content from the layer origin or crossfading it on its own.
  renderer->content_layer.actions = @{
    @"position": [NSNull null], @"bounds": [NSNull null],
    @"contents": [NSNull null], @"contentsScale": [NSNull null],
  };
  renderer->scale = 1.0f;
  [layer addSublayer:renderer->content_layer];
  return renderer;
}

// Keep diagnostics out of the IOSurface and its damage history. The root owns
// the outline layers and only an accepted presentation can move them.
static void present_repaint_highlights(WoxDarwinRenderer *renderer, const WoxDarwinRegions *regions) {
  CALayer *host = renderer->highlight_layer;
  if (regions == NULL || regions->unchanged) {
    [host removeFromSuperlayer];
    renderer->highlight_layer = nil;
    return;
  }
  if (host == nil) {
    host = renderer->highlight_layer = [CALayer layer];
    host.zPosition = 3;
    [renderer->layer addSublayer:host];
  }
  host.frame = renderer->layer.bounds;
  NSUInteger count = regions->count > 0 ? regions->count : 1;
  while (host.sublayers.count > count) [host.sublayers.lastObject removeFromSuperlayer];
  CGColorRef color = CGColorCreateGenericRGB(regions->highlight_red / 255.0, regions->highlight_green / 255.0,
                                            regions->highlight_blue / 255.0, regions->highlight_alpha / 255.0);
  for (NSUInteger i = 0; i < count; i++) {
    if (i == host.sublayers.count) [host addSublayer:[CALayer layer]];
    CALayer *outline = host.sublayers[i];
    CGRect rect = host.bounds;
    if (regions->count > 0) {
      WoxDarwinRegion r = regions->rects[i];
      rect = CGRectIntersection(host.bounds, CGRectMake(r.x, r.y, r.width, r.height));
      if (CGRectIsNull(rect)) rect = CGRectZero;
      if (![outline contentsAreFlipped]) rect.origin.y = host.bounds.size.height - CGRectGetMaxY(rect);
    }
    outline.frame = rect;
    outline.borderWidth = 2;
    outline.borderColor = color;
  }
  CGColorRelease(color);
}

// Remove the layer's presentation reference on the AppKit thread. The worker owns pool trimming.
static void unpresent_surface(WoxDarwinRenderer *renderer) {
  present_repaint_highlights(renderer, NULL);
  renderer->scene_layer = wox_present_layers(renderer->layer, renderer->scene_layer, nil);
  renderer->back_sprites = wox_present_sprites(renderer->layer, renderer->back_sprites, nil, -1);
  renderer->front_sprites = wox_present_sprites(renderer->layer, renderer->front_sprites, nil, 0.5);
  renderer->content_layer.contents = nil;
  if (renderer->front_surface != nil) {
    atomic_fetch_sub_explicit(&renderer->front_surface->presentation_references, 1, memory_order_relaxed);
    renderer->front_surface = nil;
  }
}

// Hide and close own both the presentation and the render pool.
static void clear_renderer_surfaces(WoxDarwinRenderer *renderer) {
  unpresent_surface(renderer);
  renderer->surface_busy_since_ns = 0;
  renderer->last_submission_bitmap = false;
  [renderer->render_surfaces removeAllObjects];
}

static const uint64_t wox_cached_image_max_bytes = 8ULL * 1024ULL * 1024ULL;
static const uint64_t wox_cached_image_max_entry_bytes = 1ULL * 1024ULL * 1024ULL;
static const uint64_t wox_cached_large_image_max_bytes = 32ULL * 1024ULL * 1024ULL;

static void release_owned_pixels(void *info, const void *data, size_t size) {
  (void)info;
  if (size > wox_cached_image_max_entry_bytes) {
    munmap((void *)data, size);
  } else {
    free((void *)data);
  }
}

static void release_cached_cgimage(WoxCachedCGImage *entry) {
  if (entry == NULL || entry->image == NULL) {
    return;
  }
  CGImageRelease(entry->image);
  entry->image = NULL;
  entry->image_id = 0;
  entry->byte_size = 0;
  entry->last_used = 0;
}

static void clear_cached_large_image(WoxDarwinWindow *window) {
  if (window->cached_large_image != NULL) {
    CGImageRelease(window->cached_large_image);
    window->cached_large_image = NULL;
  }
  window->cached_large_image_id = 0;
  window->cached_large_image_bytes = 0;
  window->large_image_unused = false;
}

// clear_cached_images drops every retained CGImage so hidden windows do not keep decoded pixels.
static void clear_cached_images(WoxDarwinWindow *window) {
  if (window == NULL) {
    return;
  }
  for (int32_t index = 0; index < window->cached_image_count; index++) {
    release_cached_cgimage(&window->cached_images[index]);
  }
  window->cached_image_count = 0;
  window->cached_image_slots = 0;
  window->cached_image_bytes = 0;
  clear_cached_large_image(window);
  window->large_image_candidate_id = 0;
  window->large_image_candidate_frames = 0;
  window->cache_large_images = false;
}

static CGImageRef find_cached_cgimage(WoxDarwinWindow *window, uint64_t image_id, CGRect source_pixels) {
  for (int32_t index = 0; index < window->cached_image_count; index++) {
    if (window->cached_images[index].image_id == image_id && CGRectEqualToRect(window->cached_images[index].source_pixels, source_pixels)) {
      window->cached_images[index].last_used = ++window->cached_image_use_serial;
      return window->cached_images[index].image;
    }
  }
  return NULL;
}

// A single atlas can cycle through more than 32 tiles every frame, evicting
// even frequently drawn images. Let two small tiles share the quota of one
// ordinary image without increasing the byte budget or full-image limit.
static int32_t cached_image_slot_cost(CGRect source_pixels, uint64_t byte_size) {
  return !CGRectIsEmpty(source_pixels) && byte_size <= 4096 ? 1 : 2;
}

static void evict_oldest_cached_cgimage(WoxDarwinWindow *window) {
  if (window->cached_image_count <= 0) {
    return;
  }
  int32_t oldest = 0;
  for (int32_t index = 1; index < window->cached_image_count; index++) {
    if (window->cached_images[index].last_used < window->cached_images[oldest].last_used) {
      oldest = index;
    }
  }
  window->cached_image_bytes -= window->cached_images[oldest].byte_size;
  window->cached_image_slots -= cached_image_slot_cost(window->cached_images[oldest].source_pixels, window->cached_images[oldest].byte_size);
  release_cached_cgimage(&window->cached_images[oldest]);
  window->cached_images[oldest] = window->cached_images[window->cached_image_count - 1];
  window->cached_image_count--;
  window->frame_resource_stats.cache_evictions++;
}

static bool cache_cgimage(WoxDarwinWindow *window, uint64_t image_id, CGRect source_pixels, uint64_t byte_size, CGImageRef image) {
  if (window == NULL || image_id == 0 || image == NULL || byte_size == 0 || byte_size > wox_cached_image_max_entry_bytes) {
    return false;
  }
  int32_t slots = cached_image_slot_cost(source_pixels, byte_size);
  while (window->cached_image_count > 0 &&
         (window->cached_image_slots + slots > wox_cached_image_slots ||
          window->cached_image_bytes + byte_size > wox_cached_image_max_bytes)) {
    evict_oldest_cached_cgimage(window);
  }
  if (window->cached_image_count >= wox_cached_image_slots ||
      window->cached_image_bytes + byte_size > wox_cached_image_max_bytes) {
    return false;
  }
  window->cached_images[window->cached_image_count++] = (WoxCachedCGImage){
      .image_id = image_id,
      .source_pixels = source_pixels,
      .byte_size = byte_size,
      .last_used = ++window->cached_image_use_serial,
      .image = image,
  };
  window->cached_image_bytes += byte_size;
  window->cached_image_slots += slots;
  return true;
}

// note_large_image_repeat enables one 32MiB preview slot after the same oversized image is
// redrawn for three consecutive frames.
//
// This deliberately has no timing gate, unlike the Linux path where the measured window wraps a
// real glTexImage2D upload. CGImageCreate only builds a lazy data provider, so a create-time
// measurement here costs microseconds regardless of image size and can never distinguish an
// expensive image from a cheap one; the pixel work happens later inside CGContextDrawImage.
// Gating on it would also be self-locking, because the only path that copies pixels up front is
// the one taken after caching is already enabled.
// Admission is bound to the current candidate. A different oversized image must re-earn the slot,
// otherwise it would inherit the previous winner's verdict and copy and evict on first sight, and
// two alternating previews would each pay a full pixel copy every frame.
static void note_large_image_repeat(WoxDarwinWindow *window, uint64_t image_id) {
  if (window->large_image_candidate_id != image_id) {
    window->large_image_candidate_id = image_id;
    window->large_image_candidate_frames = 1;
    window->cache_large_images = false;
    return;
  }
  window->large_image_candidate_frames++;
  if (window->large_image_candidate_frames >= 3) {
    window->cache_large_images = true;
  }
}

// The source may be a subregion of an atlas and IOSurface may pad its rows.
static void copy_bgra_pixels(uint8_t *dst, size_t stride, const uint8_t *src, size_t source_stride, size_t width, size_t height) {
  for (size_t row = 0; row < height; row++) {
    const uint8_t *in = src + row * source_stride;
    uint8_t *out = dst + row * stride;
    for (size_t x = 0; x < width * 4; x += 4) {
      out[x] = in[x + 2];
      out[x + 1] = in[x + 1];
      out[x + 2] = in[x];
      out[x + 3] = in[x + 3];
    }
  }
}

// Layer contents are immutable. One sRGB backing store can outlive queued
// presentations and be reused after the window or a sibling is resized.
void *wox_layer_surface_create(const uint8_t *pixels, int width, int height) {
  if (pixels == NULL || width <= 0 || height <= 0) return NULL;
  @autoreleasepool {
    WoxDarwinSurface *storage = [[WoxDarwinSurface alloc] initWithWidth:width height:height];
    if (storage == nil) return NULL;
    IOSurfaceRef surface = storage->io_surface;
    if (IOSurfaceLock(surface, 0, NULL) != kIOReturnSuccess) {
      [storage release];
      return NULL;
    }
    copy_bgra_pixels(IOSurfaceGetBaseAddress(surface), IOSurfaceGetBytesPerRow(surface), pixels, (size_t)width * 4, width, height);
    kern_return_t result = IOSurfaceUnlock(surface, 0, NULL);
    if (result == kIOReturnSuccess) CFRetain(surface);
    [storage release];
    return result == kIOReturnSuccess ? surface : NULL;
  }
}

void wox_layer_surface_retain(void *surface) {
  if (surface != NULL) CFRetain(surface);
}

void wox_layer_surface_release(void *surface) {
  if (surface != NULL) CFRelease(surface);
}

static CGImageRef create_cgimage_from_pixels(const uint8_t *pixels, int32_t image_width, int32_t image_height, int32_t row_stride, bool copy_pixels) {
  size_t image_stride = copy_pixels ? (size_t)image_width * 4 : (size_t)row_stride;
  size_t data_size = image_stride * (size_t)image_height;
  const uint8_t *source = pixels;
  CGDataProviderReleaseDataCallback release = NULL;
  if (copy_pixels) {
    // A freed preview can stay resident in malloc's large allocation cache after
    // the window disappears. Give only the oversized slot its own mapping.
    uint8_t *owned = data_size > wox_cached_image_max_entry_bytes
        ? mmap(NULL, data_size, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0)
        : malloc(data_size);
    if (owned == NULL || owned == MAP_FAILED) {
      return NULL;
    }
    // Match the BGRA IOSurface during the required ownership copy. Otherwise
    // Quartz converts the same premultiplied RGBA on every draw. A packed
    // atlas tile must never read through the end of its last source row.
    copy_bgra_pixels(owned, image_stride, pixels, row_stride, image_width, image_height);
    source = owned;
    release = release_owned_pixels;
  }
  CGDataProviderRef provider = CGDataProviderCreateWithData(NULL, source, data_size, release);
  if (provider == NULL) {
    if (copy_pixels) {
      release_owned_pixels(NULL, source, data_size);
    }
    return NULL;
  }
  CGColorSpaceRef color_space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
  if (color_space == NULL) {
    CGDataProviderRelease(provider);
    return NULL;
  }
  CGImageRef image = CGImageCreate(
      (size_t)image_width,
      (size_t)image_height,
      8,
      32,
      image_stride,
      color_space,
      copy_pixels ? (kCGImageAlphaPremultipliedFirst | kCGBitmapByteOrder32Little)
                  : (kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big),
      provider,
      NULL,
      false,
      kCGRenderingIntentDefault);
  CGColorSpaceRelease(color_space);
  CGDataProviderRelease(provider);
  return image;
}

static void draw_cached_cgimage(WoxDarwinRenderer *renderer, CGImageRef image, float x, float y, float width, float height, float rotation_radians, float corner_radius, float sx, float sy, float sw, float sh) {
  CGContextSaveGState(renderer->context);
  CGContextTranslateCTM(renderer->context, x + width * 0.5f, y + height * 0.5f);
  CGContextRotateCTM(renderer->context, rotation_radians);
  if (corner_radius > 0.0f) {
    float radius = fminf(corner_radius, fminf(width, height) * 0.5f);
    CGPathRef clip_path = CGPathCreateWithRoundedRect(CGRectMake(-width * 0.5f, -height * 0.5f, width, height), radius, radius, NULL);
    CGContextAddPath(renderer->context, clip_path);
    CGContextClip(renderer->context);
    CGPathRelease(clip_path);
  }
  CGContextScaleCTM(renderer->context, 1.0, -1.0);
  // Fractional source rectangles still sample the original image.
  CGContextClipToRect(renderer->context, CGRectMake(-width * 0.5f, -height * 0.5f, width, height));
  float scale_x = width / sw, scale_y = height / sh;
  CGContextDrawImage(renderer->context, CGRectMake(-width * 0.5f - sx * scale_x, -height * 0.5f - (CGImageGetHeight(image) - sy - sh) * scale_y, CGImageGetWidth(image) * scale_x, CGImageGetHeight(image) * scale_y), image);
  CGContextRestoreGState(renderer->context);
}

static void release_short_line(WoxShortLine *slot) {
  if (slot->line == NULL) return;
  [slot->text release];
  [slot->font release];
  CFRelease(slot->line);
  *slot = (WoxShortLine){0};
}

// Drop the text along with the window's other frame resources on hide.
static void clear_short_lines(WoxDarwinWindow *window) {
  for (size_t i = 0; i < kShortLineSlots; i++) {
    release_short_line(&window->short_lines[i]);
  }
}

// release_presented_surfaces drops WindowServer's mapping before the window leaves
// the screen. orderOut or close while an IOSurface is still layer.contents pins
// those display-sized buffers for the rest of the window's server lifetime, and
// CFRelease of our own objects does not release that mapping.
static void release_presented_surfaces(WoxDarwinWindow *window) {
  if (window == NULL) {
    return;
  }
  [CATransaction begin];
  [CATransaction setDisableActions:YES];
  if (window->renderer != NULL) {
    clear_renderer_surfaces(window->renderer);
  }
  if (window->overlay_renderer != NULL) {
    clear_renderer_surfaces(window->overlay_renderer);
  }
  wox_darwin_release_blur_workspace(&window->blur_workspace);
  clear_cached_images(window);
  clear_short_lines(window);
  [CATransaction commit];
  [CATransaction flush];
}

void wox_darwin_window_clear_cached_images(WoxDarwinWindow *window) {
  if (window != NULL && !window->closed) {
    clear_cached_images(window);
  }
}

// Hidden windows keep their AppKit state but release every IOSurface so the launcher has no
// display-sized backing allocation while idle. A later frame recreates the pool on demand.
void wox_darwin_window_hide_and_release_surfaces(WoxDarwinWindow *window) {
  window->visible = false;
  window->view->_ime_escape_down = NO;
  [window->primary_mouse_down_event release];
  window->primary_mouse_down_event = nil;
  atomic_fetch_add_explicit(&window->presentation_generation, 1, memory_order_relaxed);
  @autoreleasepool {
    wox_darwin_order_out_window(window->window, ^{
      release_presented_surfaces(window);
    });
  }
}

// acquire_render_surface returns a retained backing store no longer owned by Core Animation.
static WoxDarwinSurface *acquire_render_surface(WoxDarwinRenderer *renderer, NSUInteger width, NSUInteger height) {
  NSUInteger matching_count = 0;
  bool compositor_busy = false;
  for (NSUInteger i = 0; i < renderer->render_surfaces.count;) {
    WoxDarwinSurface *surface = renderer->render_surfaces[i];
    if (surface->width == width && surface->height == height) {
      matching_count++;
      if (atomic_load_explicit(&surface->presentation_references, memory_order_relaxed) == 0) {
        if (!IOSurfaceIsInUse(surface->io_surface)) {
          renderer->surface_busy_since_ns = 0;
          return [surface retain];
        }
        compositor_busy = true;
      }
    } else if (atomic_load_explicit(&surface->presentation_references, memory_order_relaxed) == 0 &&
               !IOSurfaceIsInUse(surface->io_surface)) {
      [renderer->render_surfaces removeObjectAtIndex:i];
      continue;
    }
    i++;
  }

  // Triple buffering absorbs compositor stalls while keeping the visible backing store bounded.
  if (matching_count >= 3) {
    renderer->diagnostic_recovery_pending = true;
    if (!compositor_busy) {
      renderer->surface_busy_since_ns = 0;
    } else if (renderer->surface_busy_since_ns == 0) {
      renderer->surface_busy_since_ns = wox_darwin_monotonic_ns();
    }
    return nil;
  }
  renderer->surface_busy_since_ns = 0;
  WoxDarwinSurface *surface = [[WoxDarwinSurface alloc] initWithWidth:width height:height];
  if (surface != nil) {
    [renderer->render_surfaces addObject:surface];
  }
  return surface;
}

// renderer_kind identifies which bounded IOSurface pool produced a diagnostic event.
static uint8_t renderer_kind(WoxDarwinWindow *window, WoxDarwinRenderer *renderer) {
  return window->overlay_renderer == renderer ? WOX_RENDERER_OVERLAY : WOX_RENDERER_BACKGROUND;
}

// report_presentation_diagnostic forwards only rejected or recovered asynchronous presentations to Go logging.
static void report_presentation_diagnostic(WoxDarwinWindow *window, WoxDarwinRenderer *renderer, uint64_t frame_id, uint8_t event, uint64_t sequence, uint64_t generation) {
  if (window == NULL || renderer == NULL || window->context == 0) {
    return;
  }
  woxGoDarwinPresentationDiagnostic(
      window->context,
      frame_id,
      event,
      renderer_kind(window, renderer),
      sequence,
      generation,
      atomic_load_explicit(&window->presentation_generation, memory_order_relaxed));
}

// Run on AppKit inside the accepted background transaction. A synchronous resize can
// overtake queued frames, so retire only overlays submitted before this background.
static void clear_overlay_through(WoxDarwinRenderer *overlay, uint64_t sequence) {
  if (sequence == 0 || sequence < overlay->presented_sequence) return;
  overlay->presented_sequence = sequence;
  if (overlay->front_surface != nil || overlay->content_layer.contents != nil) unpresent_surface(overlay);
}

// present_render_surface joins resize frames to the caller's transaction and owns ordinary frame transactions.
static void present_render_surface(WoxDarwinWindow *window, WoxDarwinRenderer *renderer, WoxDarwinSurface *surface, CGImageRef bitmap, uint64_t frame_id, uint64_t sequence, uint64_t generation, bool transactional, uint64_t clear_overlay, WoxSpriteBatch *back, WoxSpriteBatch *front, NSArray<WoxLayerBatch *> *scene, NSData *highlights) {
  wox_darwin_note_main_phase("present_surface");
  uint8_t rejected_event = 0;
  if (window->closed || !window->visible) {
    rejected_event = WOX_RENDER_DIAGNOSTIC_WINDOW_UNAVAILABLE;
  } else if (window->renderer != renderer && window->overlay_renderer != renderer) {
    rejected_event = WOX_RENDER_DIAGNOSTIC_RENDERER_REPLACED;
  } else if (atomic_load_explicit(&window->presentation_generation, memory_order_relaxed) != generation) {
    rejected_event = WOX_RENDER_DIAGNOSTIC_GENERATION_MISMATCH;
  } else if (sequence <= renderer->presented_sequence) {
    rejected_event = WOX_RENDER_DIAGNOSTIC_STALE_SEQUENCE;
  }
  if (rejected_event != 0) {
    if (surface != nil) atomic_fetch_sub_explicit(&surface->presentation_references, 1, memory_order_relaxed);
    // A queued surface retains itself, but its renderer may already have been destroyed.
    if (renderer != window->renderer && renderer != window->overlay_renderer) return;
    if (bitmap != NULL) atomic_store(&renderer->bitmap_pending, false);
    renderer->diagnostic_recovery_pending = true;
    report_presentation_diagnostic(window, renderer, frame_id, rejected_event, sequence, generation);
    return;
  }

  if (renderer->front_surface != nil) {
    atomic_fetch_sub_explicit(&renderer->front_surface->presentation_references, 1, memory_order_relaxed);
  }
  renderer->front_surface = surface;
  renderer->presented_sequence = sequence;
  if (!transactional) {
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
  }
  clear_overlay_through(window->overlay_renderer, clear_overlay);
  renderer->scene_layer = wox_present_layers(renderer->layer, renderer->scene_layer, scene);
  renderer->back_sprites = wox_present_sprites(renderer->layer, renderer->back_sprites, back, -1);
  renderer->front_sprites = wox_present_sprites(renderer->layer, renderer->front_sprites, front, 0.5);
  renderer->content_layer.frame = renderer->layer.bounds;
  renderer->content_layer.contentsScale = renderer->layer.contentsScale;
  renderer->content_layer.contents = bitmap != NULL ? (__bridge id)bitmap : (__bridge id)surface->io_surface;
  present_repaint_highlights(renderer, highlights.bytes);
  if (bitmap != NULL) atomic_store(&renderer->bitmap_pending, false);
  if (!transactional) {
    [CATransaction commit];
  }
  if (renderer->diagnostic_recovery_pending) {
    renderer->diagnostic_recovery_pending = false;
    report_presentation_diagnostic(window, renderer, frame_id, WOX_RENDER_DIAGNOSTIC_RECOVERED, sequence, generation);
  }
}

static void destroy_renderer(WoxDarwinRenderer *renderer) {
  if (renderer == NULL) {
    return;
  }
  if (renderer->frame_open) {
    unwind_darwin_drawing_state(renderer);
    if (renderer->damage_clip_active) {
      CGContextRestoreGState(renderer->context);
    }
    CGContextRelease(renderer->context);
    if (renderer->frame_surface != nil) IOSurfaceUnlock(renderer->frame_surface->io_surface, 0, NULL);
    [renderer->frame_surface release];
    renderer->frame_surface = nil;
  }
  clear_renderer_surfaces(renderer);
  [renderer->content_layer removeFromSuperlayer];
  [renderer->content_layer release];
  [renderer->render_surfaces release];
  free(renderer);
}

static void emit_focus(WoxDarwinWindow *window, bool active) {
  if (window == NULL || window->closed || window->active == active) {
    return;
  }
  window->active = active;
  uintptr_t context = window->context;
  if (context != 0) {
    woxGoDarwinFocus(context, window->epoch, active ? 1 : 0);
  }
}

static NSString *web_view_string(const char *value) {
  if (value == NULL || value[0] == '\0') {
    return @"";
  }
  return [NSString stringWithUTF8String:value] ?: @"";
}

static CGFloat desktop_top(void);

static NSString *web_view_css_script(NSString *css) {
  if (css.length == 0) {
    return nil;
  }
  NSData *json_data = [NSJSONSerialization dataWithJSONObject:@[ css ] options:0 error:nil];
  if (json_data == nil) {
    return nil;
  }
  NSString *json = [[[NSString alloc] initWithData:json_data encoding:NSUTF8StringEncoding] autorelease];
  return [NSString stringWithFormat:
                       @"(()=>{const c=%@[0];const apply=()=>{const root=document.head||document.documentElement;"
                        "if(!root)return false;let s=document.getElementById('wox-webview-preview-style');"
                        "if(!s){s=document.createElement('style');s.id='wox-webview-preview-style';root.appendChild(s)}"
                        "s.textContent=c;return true};if(!apply()){const observer=new MutationObserver(()=>{"
                        "if(apply())observer.disconnect()});observer.observe(document,{childList:true})}})()",
                       json];
}

@interface WoxWebViewToolbarBackground : NSVisualEffectView {
@public
  WoxDarwinWindow *_owner;
}
@end

@implementation WoxWebViewToolbarBackground
- (BOOL)acceptsFirstMouse:(NSEvent *)event {
  (void)event;
  return YES;
}

- (void)mouseDown:(NSEvent *)event {
  if (_owner != NULL && !_owner->closed) {
    [_owner->window performWindowDragWithEvent:event];
  }
}

- (void)resetCursorRects {
  [super resetCursorRects];
  [self addCursorRect:self.bounds cursor:[NSCursor arrowCursor]];
}
@end

@interface WoxWebViewToolbar : NSView {
@public
  WoxDarwinWindow *_owner;
  WKWebView *_web_view;
  WoxWebViewToolbarBackground *_background;
  NSButton *_back_button;
  NSButton *_refresh_button;
  NSButton *_forward_button;
  NSButton *_open_button;
  NSButton *_hide_button;
  NSTrackingArea *_tracking_area;
  NSMutableArray *_button_tracking_areas;
  NSButton *_tooltip_button;
  NSTimer *_hide_timer;
  float _shadow_opacity;
}
- (instancetype)initWithOwner:(WoxDarwinWindow *)owner;
- (void)setWebView:(WKWebView *)web_view;
- (void)setLabelsBack:(NSString *)back
              refresh:(NSString *)refresh
              forward:(NSString *)forward
        openInBrowser:(NSString *)open_in_browser
              hideWox:(NSString *)hide_wox;
- (void)positionOverWebViewFrame:(NSRect)frame;
- (void)showTemporarily;
@end

static void *wox_web_view_toolbar_back_context = &wox_web_view_toolbar_back_context;
static void *wox_web_view_toolbar_forward_context = &wox_web_view_toolbar_forward_context;

@implementation WoxWebViewToolbar
- (instancetype)initWithOwner:(WoxDarwinWindow *)owner {
  self = [super initWithFrame:NSMakeRect(0.0, 0.0, 288.0, 72.0)];
  if (self == nil) {
    return nil;
  }
  _owner = owner;
  self.wantsLayer = YES;
  self.layer.shadowColor = NSColor.blackColor.CGColor;
  self.layer.shadowRadius = 20.0;
  self.layer.shadowOffset = CGSizeMake(0.0, -8.0);
  CGPathRef shadow_path = CGPathCreateWithRoundedRect(CGRectMake(18.0, 18.0, 252.0, 36.0), 18.0, 18.0, NULL);
  self.layer.shadowPath = shadow_path;
  CGPathRelease(shadow_path);

  _background = [[WoxWebViewToolbarBackground alloc] initWithFrame:NSMakeRect(18.0, 18.0, 252.0, 36.0)];
  _background->_owner = owner;
  _background.material = NSVisualEffectMaterialLight;
  _background.appearance = [NSAppearance appearanceNamed:NSAppearanceNameAqua];
  _background.state = NSVisualEffectStateActive;
  _background.blendingMode = NSVisualEffectBlendingModeWithinWindow;
  _background.wantsLayer = YES;
  _background.layer.cornerRadius = 18.0;
  _background.layer.borderWidth = 1.0;
  _background.layer.masksToBounds = YES;
  [self addSubview:_background];

  _back_button = [[self toolbarButtonWithSymbol:@"arrow.left" action:@selector(goBack:)] retain];
  _refresh_button = [[self toolbarButtonWithSymbol:@"arrow.clockwise" action:@selector(refresh:)] retain];
  _forward_button = [[self toolbarButtonWithSymbol:@"arrow.right" action:@selector(goForward:)] retain];
  _open_button = [[self toolbarButtonWithSymbol:@"arrow.up.forward.app" action:@selector(openInBrowser:)] retain];
  _hide_button = [[self toolbarButtonWithSymbol:@"eye.slash" action:@selector(hideWox:)] retain];
  _button_tracking_areas = [[NSMutableArray alloc] init];
  NSArray *buttons = @[ _back_button, _refresh_button, _forward_button, _open_button, _hide_button ];
  for (NSUInteger index = 0; index < buttons.count; index++) {
    NSButton *button = buttons[index];
    button.frame = NSMakeRect(46.0 + index * 32.0, 2.0, 32.0, 32.0);
    [_background addSubview:button];
  }
  [self updateStyle];
  return self;
}

- (BOOL)isFlipped {
  return YES;
}

- (BOOL)acceptsFirstMouse:(NSEvent *)event {
  (void)event;
  return YES;
}

- (void)dealloc {
  [self cancelHideTimer];
  [self hideTooltip];
  [self setWebView:nil];
  [self clearButtonTrackingAreas];
  [_button_tracking_areas release];
  [_tracking_area release];
  [_back_button release];
  [_refresh_button release];
  [_forward_button release];
  [_open_button release];
  [_hide_button release];
  [_background release];
  [super dealloc];
}

- (void)updateTrackingAreas {
  [super updateTrackingAreas];
  if (_tracking_area != nil) {
    [self removeTrackingArea:_tracking_area];
    [_tracking_area release];
  }
  _tracking_area = [[NSTrackingArea alloc]
      initWithRect:NSZeroRect
           options:NSTrackingMouseEnteredAndExited | NSTrackingActiveAlways | NSTrackingInVisibleRect
             owner:self
          userInfo:nil];
  [self addTrackingArea:_tracking_area];
  [self clearButtonTrackingAreas];
  for (NSButton *button in @[ _back_button, _refresh_button, _forward_button, _open_button, _hide_button ]) {
    NSTrackingArea *tracking_area = [[NSTrackingArea alloc]
        initWithRect:NSZeroRect
             options:NSTrackingMouseEnteredAndExited | NSTrackingActiveAlways | NSTrackingInVisibleRect
               owner:self
            userInfo:@{ @"button" : button }];
    [button addTrackingArea:tracking_area];
    [_button_tracking_areas addObject:tracking_area];
    [tracking_area release];
  }
}

- (void)mouseEntered:(NSEvent *)event {
  [self showToolbarKeepingVisible:YES];
  NSButton *button = event.trackingArea.userInfo[@"button"];
  if (button != nil) {
    [self setButtonHighlighted:button highlighted:YES];
    [self showTooltipForButton:button];
  }
}

- (void)mouseExited:(NSEvent *)event {
  NSButton *button = event.trackingArea.userInfo[@"button"];
  if (button != nil) {
    [self setButtonHighlighted:button highlighted:NO];
    [self hideTooltip];
    return;
  }
  [self hideTooltip];
  [self scheduleHide];
}

// toolbarButtonWithSymbol creates one fixed Flutter-sized native toolbar action.
- (NSButton *)toolbarButtonWithSymbol:(NSString *)symbol action:(SEL)action {
  NSButton *button = [NSButton buttonWithImage:[NSImage imageWithSystemSymbolName:symbol accessibilityDescription:nil] target:self action:action];
  button.bordered = NO;
  button.imagePosition = NSImageOnly;
  button.imageScaling = NSImageScaleProportionallyDown;
  button.focusRingType = NSFocusRingTypeNone;
  button.wantsLayer = YES;
  return button;
}

// setButtonHighlighted paints a rounded hover backdrop on one toolbar button,
// matching the toolbar's light/dark appearance.
- (void)setButtonHighlighted:(NSButton *)button highlighted:(BOOL)highlighted {
  if (!button.enabled) {
    return;
  }
  button.layer.cornerRadius = 7.0;
  NSString *appearance = [self.effectiveAppearance bestMatchFromAppearancesWithNames:@[ NSAppearanceNameDarkAqua, NSAppearanceNameAqua ]];
  BOOL dark = [appearance isEqualToString:NSAppearanceNameDarkAqua];
  if (highlighted) {
    button.layer.backgroundColor = [NSColor colorWithWhite:0.0 alpha:dark ? 0.18 : 0.08].CGColor;
  } else {
    button.layer.backgroundColor = nil;
  }
}

- (void)setWebView:(WKWebView *)web_view {
  if (_web_view == web_view) {
    [self updateNavigationButtons];
    return;
  }
  if (_web_view != nil) {
    [_web_view removeObserver:self forKeyPath:@"canGoBack" context:wox_web_view_toolbar_back_context];
    [_web_view removeObserver:self forKeyPath:@"canGoForward" context:wox_web_view_toolbar_forward_context];
  }
  _web_view = web_view;
  if (_web_view != nil) {
    [_web_view addObserver:self forKeyPath:@"canGoBack" options:NSKeyValueObservingOptionInitial context:wox_web_view_toolbar_back_context];
    [_web_view addObserver:self forKeyPath:@"canGoForward" options:NSKeyValueObservingOptionInitial context:wox_web_view_toolbar_forward_context];
  } else {
    [self hideTooltip];
    [self updateNavigationButtons];
  }
}

- (void)observeValueForKeyPath:(NSString *)key_path
                      ofObject:(id)object
                        change:(NSDictionary<NSKeyValueChangeKey, id> *)change
                       context:(void *)context {
  (void)key_path;
  (void)object;
  (void)change;
  if (context == wox_web_view_toolbar_back_context || context == wox_web_view_toolbar_forward_context) {
    [self updateNavigationButtons];
    return;
  }
  [super observeValueForKeyPath:key_path ofObject:object change:change context:context];
}

- (void)setLabelsBack:(NSString *)back
              refresh:(NSString *)refresh
              forward:(NSString *)forward
        openInBrowser:(NSString *)open_in_browser
              hideWox:(NSString *)hide_wox {
  [self setLabel:back fallback:@"Go Back" forButton:_back_button];
  [self setLabel:refresh fallback:@"Refresh" forButton:_refresh_button];
  [self setLabel:forward fallback:@"Go Forward" forButton:_forward_button];
  [self setLabel:open_in_browser fallback:@"Open in Browser" forButton:_open_button];
  [self setLabel:hide_wox fallback:@"Hide Wox" forButton:_hide_button];
}

- (void)positionOverWebViewFrame:(NSRect)frame {
  self.frame = NSMakeRect(NSMidX(frame) - 144.0, NSMaxY(frame) - 114.0, 288.0, 72.0);
}

- (void)showTemporarily {
  [self showToolbarKeepingVisible:NO];
}

- (void)goBack:(id)sender {
  (void)sender;
  if (_web_view.canGoBack) {
    [_web_view goBack];
  }
}

- (void)refresh:(id)sender {
  (void)sender;
  [_web_view reload];
}

- (void)goForward:(id)sender {
  (void)sender;
  if (_web_view.canGoForward) {
    [_web_view goForward];
  }
}

- (void)openInBrowser:(id)sender {
  (void)sender;
  if (_owner != NULL && !_owner->closed && _owner->context != 0) {
    woxGoDarwinWebViewOpenInBrowser(_owner->context);
  }
}

- (void)hideWox:(id)sender {
  (void)sender;
  if (_owner != NULL && !_owner->closed && _owner->context != 0) {
    woxGoDarwinWebViewHideRequested(_owner->context);
  }
}

- (void)setLabel:(NSString *)label fallback:(NSString *)fallback forButton:(NSButton *)button {
  NSString *resolved = label.length > 0 ? label : fallback;
  button.accessibilityLabel = resolved;
  button.accessibilityHelp = resolved;
}

- (void)clearButtonTrackingAreas {
  for (NSTrackingArea *tracking_area in _button_tracking_areas) {
    NSButton *button = tracking_area.userInfo[@"button"];
    [button removeTrackingArea:tracking_area];
  }
  [_button_tracking_areas removeAllObjects];
}

- (void)showTooltipForButton:(NSButton *)button {
  NSString *text = button.accessibilityHelp;
  if (button == nil || text.length == 0 || _tooltip_button == button || _owner == NULL || _owner->closed || _owner->context == 0 || button.window == nil) {
    return;
  }
  [self hideTooltip];
  _tooltip_button = button;
  NSRect window_rect = [button convertRect:button.bounds toView:nil];
  NSRect screen_rect = [button.window convertRectToScreen:window_rect];
  woxGoDarwinWebViewTooltip(
      _owner->context,
      1,
      text.UTF8String,
      (float)NSMinX(screen_rect),
      (float)(desktop_top() - NSMaxY(screen_rect)),
      (float)NSWidth(screen_rect),
      (float)NSHeight(screen_rect));
}

- (void)hideTooltip {
  if (_tooltip_button == nil) {
    return;
  }
  _tooltip_button = nil;
  if (_owner != NULL && !_owner->closed && _owner->context != 0) {
    woxGoDarwinWebViewTooltip(_owner->context, 0, "", 0.0f, 0.0f, 0.0f, 0.0f);
  }
}

- (void)updateNavigationButtons {
  _back_button.enabled = _web_view != nil && _web_view.canGoBack;
  _forward_button.enabled = _web_view != nil && _web_view.canGoForward;
}

- (void)updateStyle {
  NSString *appearance = [self.effectiveAppearance bestMatchFromAppearancesWithNames:@[ NSAppearanceNameDarkAqua, NSAppearanceNameAqua ]];
  BOOL dark = [appearance isEqualToString:NSAppearanceNameDarkAqua];
  NSColor *icon_color = [NSColor colorWithWhite:0.0 alpha:dark ? 0.82 : 0.72];
  for (NSButton *button in @[ _back_button, _refresh_button, _forward_button, _open_button, _hide_button ]) {
    button.contentTintColor = icon_color;
  }
  _background.layer.backgroundColor = [NSColor colorWithWhite:1.0 alpha:dark ? 0.58 : 0.72].CGColor;
  _background.layer.borderColor = [NSColor colorWithWhite:1.0 alpha:dark ? 0.28 : 0.46].CGColor;
  _shadow_opacity = dark ? 0.22f : 0.12f;
  self.layer.shadowOpacity = _background.alphaValue > 0.0 ? _shadow_opacity : 0.0f;
}

- (void)viewDidChangeEffectiveAppearance {
  [super viewDidChangeEffectiveAppearance];
  [self updateStyle];
}

- (void)showToolbarKeepingVisible:(BOOL)keep_visible {
  [self cancelHideTimer];
  self.hidden = NO;
  self.layer.shadowOpacity = _shadow_opacity;
  [NSAnimationContext runAnimationGroup:^(NSAnimationContext *context) {
    context.duration = 0.18;
    context.timingFunction = [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionEaseOut];
    _background.animator.alphaValue = 1.0;
  }
      completionHandler:nil];
  if (!keep_visible) {
    [self scheduleHide];
  }
}

- (void)scheduleHide {
  [self cancelHideTimer];
  _hide_timer = [[NSTimer scheduledTimerWithTimeInterval:1.2 target:self selector:@selector(hideTimerFired:) userInfo:nil repeats:NO] retain];
}

- (void)cancelHideTimer {
  if (_hide_timer == nil) {
    return;
  }
  [_hide_timer invalidate];
  [_hide_timer release];
  _hide_timer = nil;
}

- (void)hideTimerFired:(NSTimer *)timer {
  if (timer != _hide_timer) {
    return;
  }
  [self cancelHideTimer];
  self.layer.shadowOpacity = 0.0f;
  [NSAnimationContext runAnimationGroup:^(NSAnimationContext *context) {
    context.duration = 0.18;
    context.timingFunction = [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionEaseOut];
    _background.animator.alphaValue = 0.0;
  }
      completionHandler:nil];
}
@end

static void notify_darwin_webview_navigation(WoxDarwinWindow *window, WKWebView *web_view);

static void inject_darwin_webview_host_state(WoxDarwinWindow *window, WKWebView *webView) {
  if (window == NULL || webView == nil) {
    return;
  }
  [webView evaluateJavaScript:window->reserve_host_escape ? @"window.__woxReserveHostEscape=true" : @"window.__woxReserveHostEscape=false" completionHandler:nil];
  NSString *action = window->action_hotkey_js;
  [webView evaluateJavaScript:(action.length > 0 ? action : @"window.__woxActionHotkey=null") completionHandler:nil];
}

// darwin_web_view_cursor maps the page's normalized CSS cursor to the closest AppKit cursor.
static NSCursor *darwin_web_view_cursor(NSString *value) {
  if ([value isEqualToString:@"text"]) return [NSCursor IBeamCursor];
  if ([value isEqualToString:@"vertical-text"]) return [NSCursor IBeamCursorForVerticalLayout];
  if ([value isEqualToString:@"pointer"]) return [NSCursor pointingHandCursor];
  if ([value isEqualToString:@"crosshair"] || [value isEqualToString:@"cell"]) return [NSCursor crosshairCursor];
  if ([value isEqualToString:@"alias"] || [value isEqualToString:@"context-menu"] || [value isEqualToString:@"help"]) return [NSCursor contextualMenuCursor];
  if ([value isEqualToString:@"copy"]) return [NSCursor dragCopyCursor];
  if ([value isEqualToString:@"grab"] || [value isEqualToString:@"move"] || [value isEqualToString:@"all-scroll"]) return [NSCursor openHandCursor];
  if ([value isEqualToString:@"grabbing"]) return [NSCursor closedHandCursor];
  if ([value isEqualToString:@"not-allowed"] || [value isEqualToString:@"no-drop"]) return [NSCursor operationNotAllowedCursor];
  if ([value isEqualToString:@"col-resize"] || [value isEqualToString:@"e-resize"] || [value isEqualToString:@"w-resize"] || [value isEqualToString:@"ew-resize"]) return [NSCursor resizeLeftRightCursor];
  if ([value isEqualToString:@"row-resize"] || [value isEqualToString:@"n-resize"] || [value isEqualToString:@"s-resize"] || [value isEqualToString:@"ns-resize"]) return [NSCursor resizeUpDownCursor];
  if ([value isEqualToString:@"zoom-in"]) return [NSCursor zoomInCursor];
  if ([value isEqualToString:@"zoom-out"]) return [NSCursor zoomOutCursor];
  if ([value isEqualToString:@"none"]) {
    static NSCursor *hidden_cursor = nil;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
      NSImage *image = [[[NSImage alloc] initWithSize:NSMakeSize(1.0, 1.0)] autorelease];
      hidden_cursor = [[NSCursor alloc] initWithImage:image hotSpot:NSZeroPoint];
    });
    return hidden_cursor;
  }
  return [NSCursor arrowCursor];
}

// darwin_diagonal_resize_fallback supplies directional arrows on macOS versions before 15.
static NSCursor *darwin_diagonal_resize_fallback(BOOL northwest_southeast) {
  static NSCursor *cursors[2] = {nil, nil};
  static dispatch_once_t once;
  dispatch_once(&once, ^{
    for (NSUInteger index = 0; index < 2; index++) {
      // Image size and hotspot are AppKit points; the drawing handler rasterizes at the active display scale.
      NSImage *image = [NSImage imageWithSize:NSMakeSize(24, 24)
                                      flipped:NO
                               drawingHandler:^BOOL(NSRect rect) {
                                 [NSGraphicsContext saveGraphicsState];
                                 NSAffineTransform *transform = [NSAffineTransform transform];
                                 [transform translateXBy:12 yBy:12];
                                 [transform rotateByDegrees:index == 0 ? -45 : 45];
                                 [transform concat];
                                 NSBezierPath *arrow = [NSBezierPath bezierPath];
                                 [arrow moveToPoint:NSMakePoint(-9, 0)];
                                 [arrow lineToPoint:NSMakePoint(-3, 6)];
                                 [arrow lineToPoint:NSMakePoint(-3, 2)];
                                 [arrow lineToPoint:NSMakePoint(3, 2)];
                                 [arrow lineToPoint:NSMakePoint(3, 6)];
                                 [arrow lineToPoint:NSMakePoint(9, 0)];
                                 [arrow lineToPoint:NSMakePoint(3, -6)];
                                 [arrow lineToPoint:NSMakePoint(3, -2)];
                                 [arrow lineToPoint:NSMakePoint(-3, -2)];
                                 [arrow lineToPoint:NSMakePoint(-3, -6)];
                                 [arrow closePath];
                                 [arrow setLineWidth:2];
                                 [arrow setLineJoinStyle:NSLineJoinStyleRound];
                                 [[NSColor whiteColor] setStroke];
                                 [arrow stroke];
                                 [[NSColor blackColor] setFill];
                                 [arrow fill];
                                 [NSGraphicsContext restoreGraphicsState];
                                 return YES;
                               }];
      cursors[index] = [[NSCursor alloc] initWithImage:image hotSpot:NSMakePoint(12, 12)];
    }
  });
  return cursors[northwest_southeast ? 0 : 1];
}

// darwin_diagonal_resize_cursor preserves both resize axes instead of falling back to a crosshair.
static NSCursor *darwin_diagonal_resize_cursor(BOOL northwest_southeast) {
#if __MAC_OS_X_VERSION_MAX_ALLOWED >= 150000
  if (@available(macOS 15.0, *)) {
    NSCursorFrameResizePosition position = northwest_southeast ? NSCursorFrameResizePositionTopLeft : NSCursorFrameResizePositionTopRight;
    return [NSCursor frameResizeCursorFromPosition:position inDirections:NSCursorFrameResizeDirectionsAll];
  }
#endif
  return darwin_diagonal_resize_fallback(northwest_southeast);
}

// darwin_host_pointer_cursor maps portable pointer targets to native AppKit cursors.
static NSCursor *darwin_host_pointer_cursor(uint8_t cursor) {
  switch (cursor) {
    case 1: return [NSCursor IBeamCursor];
    case 2: return [NSCursor openHandCursor];
    case 3: return [NSCursor crosshairCursor];
    case 4: return [NSCursor resizeLeftRightCursor];
    case 5: return [NSCursor resizeUpDownCursor];
    case 6: return darwin_diagonal_resize_cursor(YES);
    case 7: return darwin_diagonal_resize_cursor(NO);
    case 8: return [NSCursor pointingHandCursor];
    case 9: return darwin_web_view_cursor(@"none");
    case 10: return [NSCursor openHandCursor];
    case 11: return [NSCursor zoomInCursor];
    default: return [NSCursor arrowCursor];
  }
}

// resolved_darwin_pointer_cursor lets the active page cursor override the Go-rendered host cursor.
static NSCursor *resolved_darwin_pointer_cursor(WoxDarwinWindow *window) {
  return window != NULL && window->pointer_over_web_view && window->web_view_cursor != nil
             ? window->web_view_cursor
             : darwin_host_pointer_cursor(window != NULL ? window->pointer_cursor : 0);
}

// darwin_window_is_topmost_at_pointer reports whether this window is the frontmost window under
// the current global pointer. NSTrackingActiveAlways delivers mouseMoved to occluded windows, so
// without this check a background window would overwrite the foreground window's cursor and hover.
static BOOL darwin_window_is_topmost_at_pointer(WoxDarwinWindow *window) {
  if (window == NULL || window->closed || window->window == nil || !window->window.isVisible) {
    return NO;
  }
  NSInteger top_window_number = [NSWindow windowNumberAtPoint:[NSEvent mouseLocation] belowWindowWithWindowNumber:0];
  return top_window_number == window->window.windowNumber;
}

// apply_darwin_pointer_cursor refreshes cursor rectangles before setting the immediate pointer image.
static void apply_darwin_pointer_cursor(WoxDarwinWindow *window) {
  if (window == NULL || window->closed) {
    return;
  }
  [window->window invalidateCursorRectsForView:window->view];
  if (darwin_window_is_topmost_at_pointer(window) || window->primary_mouse_down_event != nil) {
    [resolved_darwin_pointer_cursor(window) set];
  }
}

// web_view_cursor_script reports computed CSS cursors because WoxRenderView owns native hit testing above WKWebView.
static NSString *web_view_cursor_script(void) {
  return @"(()=>{if(window.__woxCursorBridgeInstalled__)return;window.__woxCursorBridgeInstalled__=true;let last='';"
          "const allowed=new Set(['auto','default','none','context-menu','help','pointer','progress','wait','cell','crosshair','text','vertical-text','alias','copy','move','no-drop','not-allowed','grab','grabbing','all-scroll','col-resize','row-resize','n-resize','e-resize','s-resize','w-resize','ne-resize','nw-resize','se-resize','sw-resize','ew-resize','ns-resize','nesw-resize','nwse-resize','zoom-in','zoom-out']);"
          "const publish=e=>{const n=e.target&&e.target.nodeType===1?e.target:document.documentElement;if(!n)return;const raw=getComputedStyle(n).cursor||'auto';const fallback=raw.split(',').pop().trim();const value=allowed.has(fallback)?fallback:'default';if(value===last)return;last=value;window.webkit.messageHandlers.woxWebViewCursor.postMessage(value)};"
          "document.addEventListener('mousemove',publish,true);document.addEventListener('mouseover',publish,true)})()";
}

@interface WoxWebViewMessageHandler : NSObject <WKScriptMessageHandler, WKNavigationDelegate, WKUIDelegate> {
@public
  WoxDarwinWindow *_owner;
}
@end

@implementation WoxWebViewMessageHandler
- (void)userContentController:(WKUserContentController *)userContentController didReceiveScriptMessage:(WKScriptMessage *)message {
  (void)userContentController;
  WoxDarwinWindow *owner = _owner;
  if (owner == NULL || owner->closed || owner->context == 0) {
    return;
  }
  if ([message.name isEqualToString:@"woxMessage"] && message.frameInfo.isMainFrame && message.webView == owner->active_web_view && [message.body isKindOfClass:[NSString class]]) {
    woxGoDarwinWebViewMessage(owner->context, [message.body UTF8String]);
  } else if ([message.name isEqualToString:@"woxWebViewEscapeDiagnostic"]) {
    NSString *detail = [message.body isKindOfClass:[NSString class]] ? message.body : @"page-unknown";
    woxGoDarwinWebViewEscapeDiagnostic(owner->context, detail.UTF8String);
  } else if ([message.name isEqualToString:@"woxWebViewPreview"]) {
    BOOL focused = [owner->window makeFirstResponder:owner->view];
    woxGoDarwinWebViewEscapeDiagnostic(owner->context, focused ? "native-focus-restored" : "native-focus-missing");
    int32_t handled = woxGoDarwinKey(owner->context, "escape", 0, 1, 0, 0);
    woxGoDarwinWebViewEscapeDiagnostic(owner->context, handled != 0 ? "host-dispatch handled=true" : "host-dispatch handled=false");
  } else if ([message.name isEqualToString:@"woxWebViewActionPanel"]) {
    NSString *key = [message.body isKindOfClass:[NSString class]] ? message.body : nil;
    if (key == nil || [key isEqualToString:@"action-panel"]) {
      if (owner->action_hotkey_key[0] == '\0') {
        return;
      }
      [owner->window makeFirstResponder:owner->view];
      woxGoDarwinKey(owner->context, owner->action_hotkey_key, owner->action_hotkey_modifiers, 1, 0, 0);
      return;
    }
    // Preview navigation shortcuts must leave keyboard scrolling on the page.
    woxGoDarwinKey(owner->context, key.UTF8String, WOX_KEY_MODIFIER_META, 1, 0, 0);
  } else if ([message.name isEqualToString:@"woxWebViewCursor"] && message.webView == owner->active_web_view && [message.body isKindOfClass:[NSString class]]) {
    NSCursor *cursor = darwin_web_view_cursor(message.body);
    if (cursor != owner->web_view_cursor) {
      [cursor retain];
      [owner->web_view_cursor release];
      owner->web_view_cursor = cursor;
    }
    if (owner->pointer_over_web_view) {
      apply_darwin_pointer_cursor(owner);
    }
  }
}

- (WKWebView *)webView:(WKWebView *)webView
    createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration
               forNavigationAction:(WKNavigationAction *)navigationAction
                    windowFeatures:(WKWindowFeatures *)windowFeatures {
  (void)configuration;
  (void)windowFeatures;
  if (navigationAction.targetFrame == nil && navigationAction.request.URL != nil) {
    [webView loadRequest:navigationAction.request];
  }
  return nil;
}

- (void)webView:(WKWebView *)webView
    decidePolicyForNavigationAction:(WKNavigationAction *)navigationAction
                    decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
  (void)webView;
  NSString *scheme = navigationAction.request.URL.scheme.lowercaseString;
  // Mobile sites use Safari-only schemes to escape embedded browsers; keep preview navigation in Wox.
  if ([scheme isEqualToString:@"x-safari-http"] || [scheme isEqualToString:@"x-safari-https"]) {
    decisionHandler(WKNavigationActionPolicyCancel);
    return;
  }
  decisionHandler(WKNavigationActionPolicyAllow);
}

- (void)webView:(WKWebView *)webView didCommitNavigation:(WKNavigation *)navigation {
  (void)navigation;
  // Each navigation creates a new JavaScript global, including the initial load
  // that may commit after FocusWebView has already run.
  if (_owner != NULL && !_owner->closed && webView == _owner->active_web_view) {
    inject_darwin_webview_host_state(_owner, webView);
  }
  notify_darwin_webview_navigation(_owner, webView);
}

- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
  (void)navigation;
  notify_darwin_webview_navigation(_owner, webView);
}
@end

static NSString *web_view_shortcut_script(void) {
  // Global page routers may always prevent Escape, so only an observable page transition claims it.
  // Programmatic page focus reserves Escape for the launcher chrome instead of the document.
  // Action Hotkey comes from window.__woxActionHotkey; r/o/[ /] stay preview navigation.
  return @"(()=>{if(window.__woxLauncherShortcutsInstalled__)return;window.__woxLauncherShortcutsInstalled__=true;"
          "const woxKey=e=>{if(e.key===' ')return'space';const k=e.key.length===1?e.key.toLowerCase():e.key.toLowerCase();"
          "if(/^[0-9]$/.test(k)&&e.code==='Numpad'+k)return'numpad'+k;"
          "if(k==='arrowup')return'arrow-up';if(k==='arrowdown')return'arrow-down';if(k==='arrowleft')return'arrow-left';"
          "if(k==='arrowright')return'arrow-right';if(k==='pageup')return'page-up';if(k==='pagedown')return'page-down';"
          "if(k==='esc')return'escape';return k};"
          "document.addEventListener('keydown',e=>{if(e.isComposing)return;const k=woxKey(e);const a=window.__woxActionHotkey;"
          "if(e.metaKey&&!e.ctrlKey&&!e.altKey&&!e.shiftKey&&(k===','||k==='w')){"
          "e.preventDefault();e.stopImmediatePropagation();if(!e.repeat)window.webkit.messageHandlers.woxWebViewActionPanel.postMessage(k);return}"
          "if(e.repeat)return;"
          "if(a&&a.key&&k===a.key&&!!e.ctrlKey===!!a.ctrl&&!!e.metaKey===!!a.meta&&!!e.altKey===!!a.alt&&!!e.shiftKey===!!a.shift){"
          "e.preventDefault();e.stopImmediatePropagation();window.webkit.messageHandlers.woxWebViewActionPanel.postMessage('action-panel');return}"
          "if(e.metaKey&&!e.ctrlKey&&!e.altKey&&!e.shiftKey&&(k==='r'||k==='o'||k==='['||k===']')){"
          "e.preventDefault();e.stopImmediatePropagation();window.webkit.messageHandlers.woxWebViewActionPanel.postMessage(k);return}"
          "if(e.key!=='Escape')return;if(window.__woxReserveHostEscape){e.preventDefault();e.stopImmediatePropagation();window.webkit.messageHandlers.woxWebViewPreview.postMessage('escape');return}"
          "const f=document.activeElement;const d=n=>!n?'none':(n.tagName||'node').toLowerCase()+(n.type?'[type='+n.type+']':'');let m=false;"
          "const o=new MutationObserver(()=>{m=true});if(document.documentElement)o.observe(document.documentElement,{attributes:true,childList:true,characterData:true,subtree:true});setTimeout(()=>{o.disconnect();"
          "const a=document.activeElement;const r=(f&&f!==a)?'page-focus-changed':m?'page-dom-changed':e.defaultPrevented?'page-prevented-no-change-forwarded':'page-forwarded';"
          "window.webkit.messageHandlers.woxWebViewEscapeDiagnostic.postMessage(r+' before='+d(f)+' after='+d(a));if(r==='page-forwarded'||r==='page-prevented-no-change-forwarded')window.webkit.messageHandlers.woxWebViewPreview.postMessage('escape')},0)},true)})()";
}

static WKWebView *create_web_view(WoxDarwinWindow *window, NSString *inject_css, NSString *user_agent) {
  WKWebViewConfiguration *configuration = [[[WKWebViewConfiguration alloc] init] autorelease];
  configuration.websiteDataStore = [WKWebsiteDataStore defaultDataStore];
  WoxWebViewMessageHandler *message_handler = [[WoxWebViewMessageHandler alloc] init];
  message_handler->_owner = window;
  [configuration.userContentController addScriptMessageHandler:message_handler name:@"woxWebViewEscapeDiagnostic"];
  [configuration.userContentController addScriptMessageHandler:message_handler name:@"woxWebViewPreview"];
  [configuration.userContentController addScriptMessageHandler:message_handler name:@"woxWebViewActionPanel"];
  [configuration.userContentController addScriptMessageHandler:message_handler name:@"woxWebViewCursor"];
  [configuration.userContentController addScriptMessageHandler:message_handler name:@"woxMessage"];
  WKUserScript *shortcut_script = [[[WKUserScript alloc] initWithSource:web_view_shortcut_script() injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES] autorelease];
  [configuration.userContentController addUserScript:shortcut_script];
  WKUserScript *cursor_script = [[[WKUserScript alloc] initWithSource:web_view_cursor_script() injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:NO] autorelease];
  [configuration.userContentController addUserScript:cursor_script];
  NSString *script = web_view_css_script(inject_css);
  if (script != nil) {
    // The CSS script waits for the root node, so document-start injection avoids a visible unstyled frame.
    WKUserScript *user_script = [[[WKUserScript alloc] initWithSource:script injectionTime:WKUserScriptInjectionTimeAtDocumentStart forMainFrameOnly:YES] autorelease];
    [configuration.userContentController addUserScript:user_script];
  }
  WKWebView *web_view = [[WKWebView alloc] initWithFrame:NSZeroRect configuration:configuration];
  web_view.navigationDelegate = message_handler;
  web_view.UIDelegate = message_handler;
  [message_handler release];
  web_view.autoresizingMask = NSViewNotSizable;
  web_view.wantsLayer = YES;
  web_view.layer.masksToBounds = YES;
  // WKWebView otherwise paints an opaque backing even for transparent HTML.
  // WebKit exposes this setting as a private KVC property on macOS.
  if ([web_view respondsToSelector:NSSelectorFromString(@"_setDrawsBackground:")]) {
    [web_view setValue:@NO forKey:@"drawsBackground"];
  }
  if (user_agent.length > 0) {
    web_view.customUserAgent = user_agent;
  }
  if (@available(macOS 13.3, *)) {
    web_view.inspectable = YES;
  }
  return web_view;
}

static void clear_active_web_view(WoxDarwinWindow *window, bool discard_transient) {
  if (window->web_view_toolbar != nil) {
    [window->web_view_toolbar setWebView:nil];
    [window->web_view_toolbar removeFromSuperview];
  }
  if (window->active_web_view != nil) {
    // Cached documents must not retain the previous focus owner's Escape policy.
    [window->active_web_view evaluateJavaScript:@"window.__woxReserveHostEscape=false" completionHandler:nil];
    [window->active_web_view removeFromSuperview];
    if (window->active_web_view_transient && discard_transient) {
      [window->active_web_view stopLoading];
      [window->active_web_view release];
    }
  }
  window->active_web_view = nil;
  window->active_web_view_transient = false;
  [window->active_web_view_key release];
  [window->active_web_view_signature release];
  [window->active_web_view_content_key release];
  window->active_web_view_key = nil;
  window->active_web_view_signature = nil;
  window->active_web_view_content_key = nil;
  window->pointer_over_web_view = false;
  window->reserve_host_escape = false;
  [window->web_view_cursor release];
  window->web_view_cursor = nil;
  apply_darwin_pointer_cursor(window);
}

// desktop_top returns the AppKit Y coordinate used to map Wox's top-left virtual desktop space.
static CGFloat desktop_top(void) {
  CGFloat top = 0.0;
  for (NSScreen *screen in [NSScreen screens]) {
    top = MAX(top, NSMaxY(screen.frame));
  }
  return top;
}

static uint8_t portable_modifiers(NSEventModifierFlags flags) {
  uint8_t modifiers = 0;
  if ((flags & NSEventModifierFlagShift) != 0) {
    modifiers |= WOX_KEY_MODIFIER_SHIFT;
  }
  if ((flags & NSEventModifierFlagControl) != 0) {
    modifiers |= WOX_KEY_MODIFIER_CONTROL;
  }
  if ((flags & NSEventModifierFlagOption) != 0) {
    modifiers |= WOX_KEY_MODIFIER_ALT;
  }
  if ((flags & NSEventModifierFlagCommand) != 0) {
    modifiers |= WOX_KEY_MODIFIER_META;
  }
  return modifiers;
}

// portable_key keeps AppKit function-key values out of the shared Go input contract.
static const char *portable_key(NSEvent *event) {
  if (event.keyCode == 114) {
    return "insert";
  }
  NSString *characters = [[event charactersIgnoringModifiers] lowercaseString];
  if (characters.length == 0) {
    return "";
  }
  unichar character = [characters characterAtIndex:0];
  if ((event.modifierFlags & NSEventModifierFlagNumericPad) != 0 && character >= '0' && character <= '9') {
    return [[@"numpad" stringByAppendingString:characters] UTF8String];
  }
  switch (character) {
  case NSInsertFunctionKey:
  case NSHelpFunctionKey:
    return "insert";
  case NSBackspaceCharacter:
  case NSDeleteCharacter:
    return "backspace";
  case NSTabCharacter:
  case NSBackTabCharacter:
    return "tab";
  case NSCarriageReturnCharacter:
  case NSEnterCharacter:
    return "enter";
  case 0x1B:
    return "escape";
  case 0x20:
    return "space";
  case NSPageUpFunctionKey:
    return "page-up";
  case NSPageDownFunctionKey:
    return "page-down";
  case NSEndFunctionKey:
    return "end";
  case NSHomeFunctionKey:
    return "home";
  case NSLeftArrowFunctionKey:
    return "arrow-left";
  case NSUpArrowFunctionKey:
    return "arrow-up";
  case NSRightArrowFunctionKey:
    return "arrow-right";
  case NSDownArrowFunctionKey:
    return "arrow-down";
  case NSDeleteFunctionKey:
    return "delete";
  default:
    return characters.UTF8String;
  }
}

static NSString *plain_text(id value) {
  if ([value isKindOfClass:[NSAttributedString class]]) {
    return [(NSAttributedString *)value string];
  }
  if ([value isKindOfClass:[NSString class]]) {
    return (NSString *)value;
  }
  return [value description];
}

static BOOL accessibility_action(WoxAccessibilityElement *element, const char *action, NSString *value) {
  if (element == nil || element->_owner == NULL || element->_owner->closed || element->_owner->context == 0) {
    return NO;
  }
  const char *utf8 = value != nil ? value.UTF8String : "";
  return woxGoDarwinAccessibilityAction(element->_owner->context, element->_node_id, action, utf8) != 0;
}

@implementation WoxAccessibilityElement
- (BOOL)accessibilityPerformPress {
  if ((_action_flags & WOX_ACCESSIBILITY_ACTION_ACTIVATE) != 0) {
    return accessibility_action(self, "activate", nil);
  }
  if ((_action_flags & WOX_ACCESSIBILITY_ACTION_TOGGLE) != 0) {
    return accessibility_action(self, "toggle", nil);
  }
  return NO;
}

- (BOOL)accessibilityPerformIncrement {
  return (_action_flags & WOX_ACCESSIBILITY_ACTION_INCREMENT) != 0 && accessibility_action(self, "increment", nil);
}

- (BOOL)accessibilityPerformDecrement {
  return (_action_flags & WOX_ACCESSIBILITY_ACTION_DECREMENT) != 0 && accessibility_action(self, "decrement", nil);
}

- (void)setAccessibilityFocused:(BOOL)focused {
  if (!_configuring && focused && (_action_flags & WOX_ACCESSIBILITY_ACTION_FOCUS) != 0) {
    accessibility_action(self, "focus", nil);
  }
  [super setAccessibilityFocused:focused];
}

- (void)setAccessibilityValue:(id)value {
  if (!_configuring && (_action_flags & WOX_ACCESSIBILITY_ACTION_SET_VALUE) != 0) {
    accessibility_action(self, "set_value", plain_text(value));
    return;
  }
  [super setAccessibilityValue:value];
}
@end

static uint8_t portable_pointer_button(NSEvent *event) {
  switch (event.buttonNumber) {
  case 0:
    return 1;
  case 1:
    return 2;
  case 2:
    return 3;
  default:
    return 0;
  }
}

// NSGlassEffectView attaches an explicit 0.6s CATransition (with key nil) to its
// contentView backing layer when effectiveAppearance changes. Wox renders complete
// frames itself and switches themes immediately, so drop transitions on this layer.
@interface WoxRenderBackingLayer : CALayer
@end

@implementation WoxRenderBackingLayer
- (void)addAnimation:(CAAnimation *)animation forKey:(NSString *)key {
  if ([animation isKindOfClass:[CATransition class]]) {
    return;
  }
  [super addAnimation:animation forKey:key];
}
@end

@implementation WoxRenderView
- (NSView *)hitTest:(NSPoint)point {
  if (_owner != NULL && !_owner->closed && !_owner->forwarding_embedded_pointer && _owner->active_web_view != nil && !_owner->active_web_view.hidden && NSPointInRect(point, _owner->active_web_view.frame)) {
    return self;
  }
  return [super hitTest:point];
}

- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)sender {
  NSArray *urls = [sender.draggingPasteboard readObjectsForClasses:@[[NSURL class]] options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}];
  return urls.count > 0 ? NSDragOperationCopy : NSDragOperationNone;
}

- (BOOL)performDragOperation:(id<NSDraggingInfo>)sender {
  NSArray *urls = [sender.draggingPasteboard readObjectsForClasses:@[[NSURL class]] options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}];
  NSMutableString *paths = [NSMutableString string];
  for (NSURL *url in urls) {
    if (!url.isFileURL || url.path.length == 0) {
      continue;
    }
    if (paths.length > 0) {
      [paths appendString:@"\n"];
    }
    [paths appendString:url.path];
  }
  if (paths.length == 0 || _owner == NULL || _owner->context == 0) {
    return NO;
  }
  woxGoDarwinFileDrop(_owner->context, paths.UTF8String);
  return YES;
}

- (void)resetCursorRects {
  [super resetCursorRects];
  [self addCursorRect:self.bounds cursor:resolved_darwin_pointer_cursor(_owner)];
}

- (CALayer *)makeBackingLayer {
  CALayer *layer = [WoxRenderBackingLayer layer];
  layer.opaque = NO;
  layer.needsDisplayOnBoundsChange = NO;
  return layer;
}

- (BOOL)wantsUpdateLayer {
  return YES;
}

- (BOOL)isFlipped {
  return YES;
}

- (BOOL)acceptsFirstResponder {
  return YES;
}

- (BOOL)acceptsFirstMouse:(NSEvent *)event {
  (void)event;
  return YES;
}

// The transparent render view owns Go hit testing, including controls inside
// the hidden title bar. Native window dragging must not consume their presses.
- (BOOL)mouseDownCanMoveWindow {
  return NO;
}

- (void)dealloc {
  [_marked_text release];
  [_tracking_area release];
  [_accessibility_children release];
  [super dealloc];
}

- (BOOL)isAccessibilityElement {
  return NO;
}

- (NSArray *)accessibilityChildren {
  return _accessibility_children ?: @[];
}

- (void)setWoxAccessibilityChildren:(NSArray *)children {
  if (_accessibility_children == children) {
    return;
  }
  [_accessibility_children release];
  _accessibility_children = [children copy];
}

- (void)updateTrackingAreas {
  [super updateTrackingAreas];
  if (_tracking_area != nil) {
    [self removeTrackingArea:_tracking_area];
    [_tracking_area release];
  }
  _tracking_area = [[NSTrackingArea alloc]
      initWithRect:NSZeroRect
           options:NSTrackingMouseEnteredAndExited | NSTrackingMouseMoved | NSTrackingActiveAlways | NSTrackingInVisibleRect
             owner:self
          userInfo:nil];
  [self addTrackingArea:_tracking_area];
}

- (void)emitPointer:(NSEvent *)event kind:(uint8_t)kind button:(uint8_t)button scrollX:(float)scroll_x scrollY:(float)scroll_y {
  WoxDarwinWindow *owner = _owner;
  if (owner == NULL || owner->closed || owner->context == 0 || owner->forwarding_embedded_pointer) {
    return;
  }
  NSPoint position = [self convertPoint:event.locationInWindow fromView:nil];
  // Tracking callbacks can carry a synthesized event distinct from currentEvent.
  NSEvent *previous = owner->dispatching_pointer_event;
  owner->dispatching_pointer_event = event;
  double wheel_ticks = 0;
  uint8_t phase = WOX_SCROLL_UNSPECIFIED;
  if (kind == WOX_POINTER_SCROLL) {
    if (event.momentumPhase != NSEventPhaseNone) phase = WOX_SCROLL_MOMENTUM;
    else if (event.phase & NSEventPhaseBegan) phase = WOX_SCROLL_BEGAN;
    else if (event.phase != NSEventPhaseNone || event.hasPreciseScrollingDeltas) phase = WOX_SCROLL_DIRECT;
    else {
      double lines = fabs(event.scrollingDeltaX) > fabs(event.scrollingDeltaY) ? event.scrollingDeltaX : event.scrollingDeltaY;
      // AppKit scales lines by mouse speed and system settings, even for a single notch.
      if (lines != 0) wheel_ticks = copysign(1.0, lines);
    }
  }
  // Magnification is a dimensionless delta and is only valid on magnify events.
  float magnification = kind == WOX_POINTER_MAGNIFY ? (float)event.magnification : 0;
  woxGoDarwinPointer(owner->context, kind, (float)position.x, (float)position.y, button, scroll_x, scroll_y, wheel_ticks, phase, magnification, portable_modifiers(event.modifierFlags));
  owner->dispatching_pointer_event = previous;
}

- (void)mouseEntered:(NSEvent *)event {
  if (!darwin_window_is_topmost_at_pointer(_owner)) {
    if (_owner != NULL && _owner->pointer_hover_active) {
      _owner->pointer_hover_active = false;
      [self emitPointer:event kind:WOX_POINTER_LEAVE button:0 scrollX:0.0f scrollY:0.0f];
    }
    return;
  }
  if (_owner != NULL) {
    _owner->pointer_hover_active = true;
  }
  [self emitPointer:event kind:WOX_POINTER_ENTER button:0 scrollX:0.0f scrollY:0.0f];
}

- (void)mouseExited:(NSEvent *)event {
  if (_owner != NULL) {
    _owner->pointer_hover_active = false;
  }
  [self emitPointer:event kind:WOX_POINTER_LEAVE button:0 scrollX:0.0f scrollY:0.0f];
}

- (void)mouseMoved:(NSEvent *)event {
  if (!darwin_window_is_topmost_at_pointer(_owner)) {
    if (_owner != NULL && _owner->pointer_hover_active) {
      _owner->pointer_hover_active = false;
      [self emitPointer:event kind:WOX_POINTER_LEAVE button:0 scrollX:0.0f scrollY:0.0f];
    }
    return;
  }
  if (_owner != NULL) {
    _owner->pointer_hover_active = true;
  }
  [self emitPointer:event kind:WOX_POINTER_MOVE button:0 scrollX:0.0f scrollY:0.0f];
}

- (void)mouseDragged:(NSEvent *)event {
  [self emitPointer:event kind:WOX_POINTER_MOVE button:0 scrollX:0.0f scrollY:0.0f];
}

- (void)rightMouseDragged:(NSEvent *)event {
  [self emitPointer:event kind:WOX_POINTER_MOVE button:0 scrollX:0.0f scrollY:0.0f];
}

- (void)otherMouseDragged:(NSEvent *)event {
  [self emitPointer:event kind:WOX_POINTER_MOVE button:0 scrollX:0.0f scrollY:0.0f];
}

- (void)mouseDown:(NSEvent *)event {
  if (_owner != NULL && !_owner->forwarding_embedded_pointer && event.type == NSEventTypeLeftMouseDown) {
    [_owner->primary_mouse_down_event release];
    _owner->primary_mouse_down_event = [event retain];
  }
  [self.window makeFirstResponder:self];
  [self emitPointer:event kind:WOX_POINTER_DOWN button:portable_pointer_button(event) scrollX:0.0f scrollY:0.0f];
}

- (void)mouseUp:(NSEvent *)event {
  WoxDarwinWindow *owner = _owner;
  [self emitPointer:event kind:WOX_POINTER_UP button:portable_pointer_button(event) scrollX:0.0f scrollY:0.0f];
  if (owner != NULL && !owner->forwarding_embedded_pointer && event.type == NSEventTypeLeftMouseUp) {
    [owner->primary_mouse_down_event release];
    owner->primary_mouse_down_event = nil;
  }
}

- (void)rightMouseDown:(NSEvent *)event {
  [self mouseDown:event];
}

- (void)rightMouseUp:(NSEvent *)event {
  [self mouseUp:event];
}

- (void)otherMouseDown:(NSEvent *)event {
  [self mouseDown:event];
}

- (void)otherMouseUp:(NSEvent *)event {
  [self mouseUp:event];
}

- (void)scrollWheel:(NSEvent *)event {
  CGFloat unit = event.hasPreciseScrollingDeltas ? 1.0 : 40.0;
  [self emitPointer:event kind:WOX_POINTER_SCROLL button:0 scrollX:(float)(event.scrollingDeltaX * unit) scrollY:(float)(event.scrollingDeltaY * unit)];
}

- (void)magnifyWithEvent:(NSEvent *)event {
  if (event.magnification != 0 && isfinite(event.magnification)) {
    [self emitPointer:event kind:WOX_POINTER_MAGNIFY button:0 scrollX:0 scrollY:0];
  }
}

- (void)keyDown:(NSEvent *)event {
  WoxDarwinWindow *owner = _owner;
  if (owner == NULL || owner->closed || owner->context == 0) {
    [super keyDown:event];
    return;
  }
  const char *key = portable_key(event);
  if (strcmp(key, "escape") == 0 && owner->input_enabled && (self.hasMarkedText || (event.isARepeat && _ime_escape_down))) {
    _ime_escape_down = YES;
    if (self.hasMarkedText) {
      [self interpretKeyEvents:@[ event ]];
    }
    return;
  }
  int32_t handled = woxGoDarwinKey(owner->context, key, portable_modifiers(event.modifierFlags), 1, event.isARepeat ? 1 : 0, self.hasMarkedText ? 1 : 0);
  if (handled != 0) {
    return;
  }
  if (owner->input_enabled) {
    uint64_t interpret_start_ns = wox_darwin_monotonic_ns();
    wox_darwin_note_main_phase("interpret_key_events");
    [self interpretKeyEvents:@[ event ]];
    uint64_t interpret_end_ns = wox_darwin_monotonic_ns();
    uint64_t interpret_ms = (interpret_end_ns - interpret_start_ns) / 1000000ULL;
    if (interpret_ms >= 50) {
      wox_darwin_log_main_stall("interpret_key_events", interpret_ms, interpret_end_ns, [NSString stringWithFormat:@"hasMarkedText=%d", self.hasMarkedText ? 1 : 0]);
    }
  } else {
    [super keyDown:event];
  }
}

- (void)keyUp:(NSEvent *)event {
  WoxDarwinWindow *owner = _owner;
  if (owner != NULL && !owner->closed && owner->context != 0) {
    const char *key = portable_key(event);
    if (strcmp(key, "escape") == 0 && _ime_escape_down) {
      _ime_escape_down = NO;
      return;
    }
    int32_t handled = woxGoDarwinKey(owner->context, key, portable_modifiers(event.modifierFlags), 0, 0, self.hasMarkedText ? 1 : 0);
    if (handled != 0) {
      return;
    }
  }
  [super keyUp:event];
}

// flagsChanged is the AppKit path for Command/Option; those keys do not emit keyDown/keyUp.
- (void)flagsChanged:(NSEvent *)event {
  WoxDarwinWindow *owner = _owner;
  if (owner == NULL || owner->closed || owner->context == 0) {
    [super flagsChanged:event];
    return;
  }
  NSEventModifierFlags previous = _modifier_flags;
  NSEventModifierFlags current = event.modifierFlags;
  _modifier_flags = current;
  uint8_t modifiers = portable_modifiers(current);
  int32_t composing = _marked_text.length > 0 ? 1 : 0;
  if (((current ^ previous) & NSEventModifierFlagCommand) != 0) {
    int32_t down = (current & NSEventModifierFlagCommand) != 0 ? 1 : 0;
    if (woxGoDarwinKey(owner->context, "meta", modifiers, down, 0, composing) != 0) {
      return;
    }
  }
  if (((current ^ previous) & NSEventModifierFlagOption) != 0) {
    int32_t down = (current & NSEventModifierFlagOption) != 0 ? 1 : 0;
    if (woxGoDarwinKey(owner->context, "alt", modifiers, down, 0, composing) != 0) {
      return;
    }
  }
  [super flagsChanged:event];
}

// NSTextInputClient keeps marked text separate from committed UTF-8 text.
- (void)insertText:(id)value replacementRange:(NSRange)replacement_range {
  (void)replacement_range;
  WoxDarwinWindow *owner = _owner;
  NSString *text = plain_text(value);
  [_marked_text release];
  _marked_text = nil;
  _marked_selection = NSMakeRange(NSNotFound, 0);
  if (owner != NULL && !owner->closed && owner->input_enabled && owner->context != 0 && text.length > 0) {
    woxGoDarwinTextInput(owner->context, WOX_TEXT_INPUT_COMMIT, text.UTF8String);
  }
}

- (void)setMarkedText:(id)value selectedRange:(NSRange)selected_range replacementRange:(NSRange)replacement_range {
  (void)replacement_range;
  NSString *text = plain_text(value);
  [_marked_text release];
  _marked_text = [text copy];
  _marked_selection = selected_range;
  WoxDarwinWindow *owner = _owner;
  if (owner != NULL && !owner->closed && owner->input_enabled && owner->context != 0) {
    woxGoDarwinTextInput(owner->context, WOX_TEXT_INPUT_COMPOSE, text.UTF8String);
  }
}

- (void)unmarkText {
  bool had_marked_text = _marked_text.length > 0;
  [_marked_text release];
  _marked_text = nil;
  _marked_selection = NSMakeRange(NSNotFound, 0);
  WoxDarwinWindow *owner = _owner;
  if (had_marked_text && owner != NULL && !owner->closed && owner->input_enabled && owner->context != 0) {
    woxGoDarwinTextInput(owner->context, WOX_TEXT_INPUT_COMPOSE, "");
  }
}

- (BOOL)hasMarkedText {
  return _marked_text.length > 0;
}

- (NSRange)markedRange {
  return _marked_text.length > 0 ? NSMakeRange(0, _marked_text.length) : NSMakeRange(NSNotFound, 0);
}

- (NSRange)selectedRange {
  return _marked_selection;
}

- (NSArray<NSAttributedStringKey> *)validAttributesForMarkedText {
  return @[];
}

- (NSAttributedString *)attributedSubstringForProposedRange:(NSRange)range actualRange:(NSRangePointer)actual_range {
  (void)range;
  if (actual_range != NULL) {
    *actual_range = NSMakeRange(NSNotFound, 0);
  }
  return nil;
}

- (NSRect)firstRectForCharacterRange:(NSRange)range actualRange:(NSRangePointer)actual_range {
  (void)range;
  if (actual_range != NULL) {
    *actual_range = NSMakeRange(NSNotFound, 0);
  }
  WoxDarwinWindow *owner = _owner;
  if (owner == NULL || owner->closed || self.window == nil) {
    return NSZeroRect;
  }
  NSRect window_rect = [self convertRect:owner->input_cursor_rect toView:nil];
  return [self.window convertRectToScreen:window_rect];
}

// Report overlay levels so IME candidate windows can appear above the screenshot panel.
- (NSInteger)windowLevel {
  return self.window != nil ? self.window.level : NSNormalWindowLevel;
}

- (NSUInteger)characterIndexForPoint:(NSPoint)point {
  (void)point;
  return 0;
}

- (void)doCommandBySelector:(SEL)selector {
  if (selector == @selector(cancelOperation:) && self.hasMarkedText) {
    [self unmarkText];
  }
}

- (void)updateBackingScale {
  if (_owner == NULL || _owner->closed || self.window == nil) {
    return;
  }
  self.layer.contentsScale = self.window.backingScaleFactor;
}

- (void)viewDidMoveToWindow {
  [super viewDidMoveToWindow];
  [self updateBackingScale];
}

- (void)viewDidChangeBackingProperties {
  [super viewDidChangeBackingProperties];
  [self updateBackingScale];
  if (_owner != NULL && !_owner->closed) {
    atomic_fetch_add_explicit(&_owner->presentation_generation, 1, memory_order_relaxed);
  }
  schedule_render(_owner);
}

- (void)setFrameSize:(NSSize)newSize {
  NSSize old_size = self.frame.size;
  [super setFrameSize:newSize];
  update_window_corner_radius(_owner);
  [self updateBackingScale];
  if (_owner != NULL && !_owner->suppress_resize_render) {
    if (!NSEqualSizes(old_size, newSize)) {
      atomic_fetch_add_explicit(&_owner->presentation_generation, 1, memory_order_relaxed);
    }
    schedule_render(_owner);
  }
}

- (void)updateLayer {
  schedule_render(_owner);
}

- (void)renderFrameWithSynchronousMode:(BOOL)synchronous transactional:(BOOL)transactional {
  WoxDarwinWindow *owner = _owner;
  if (owner == NULL || owner->closed || !owner->visible || owner->context == 0) {
    return;
  }
  owner->render_scheduled = false;
  [self updateBackingScale];
  NSSize size = self.bounds.size;
  CGFloat scale = self.window.backingScaleFactor;
  int32_t pixel_width = (int32_t)ceil(size.width * scale);
  int32_t pixel_height = (int32_t)ceil(size.height * scale);
  if (size.width > 0.0 && size.height > 0.0 && pixel_width > 0 && pixel_height > 0) {
    if (synchronous) {
      woxGoDarwinFrameSync(owner->context, (float)size.width, (float)size.height, pixel_width, pixel_height, (float)scale, transactional ? 1 : 0);
    } else {
      woxGoDarwinFrame(owner->context, (float)size.width, (float)size.height, pixel_width, pixel_height, (float)scale);
    }
  }
}

- (void)renderFrame {
  [self renderFrameWithSynchronousMode:NO transactional:NO];
}

- (void)renderFrameSynchronously:(BOOL)transactional {
  [self renderFrameWithSynchronousMode:YES transactional:transactional];
}
@end

@implementation WoxWindowDelegate
// Keep the native green button on the host's existing maximize/restore path.
- (void)woxMaximize:(id)sender {
  (void)sender;
  if (_owner != NULL && !_owner->closed) {
    woxGoDarwinMaximizeRequested(_owner->context);
  }
}

- (void)windowDidMove:(NSNotification *)notification {
  if (_owner != NULL && !_owner->closed) woxGoDarwinBoundsChanged(_owner->context);
}

- (void)windowDidChangeOcclusionState:(NSNotification *)notification {
  (void)notification;
  if (_owner == NULL || _owner->closed || _owner->window == nil || _owner->context == 0) {
    return;
  }
  bool occluded = _owner->visible && (_owner->window.occlusionState & NSWindowOcclusionStateVisible) == 0;
  if (_owner->occluded == occluded) {
    return;
  }
  _owner->occluded = occluded;
  woxGoDarwinOcclusionChanged(_owner->context, occluded ? 1 : 0);
}

// Finish AppKit's title-bar layout before positioning captions in the same resize
// transaction. Render callbacks can run before that layout and cause visible jumps.
- (void)windowDidResize:(NSNotification *)notification {
  (void)notification;
  if (_owner == NULL || _owner->closed) return;
  [_owner->window.contentView.superview layoutSubtreeIfNeeded];
  update_title_bar_controls(_owner);
  woxGoDarwinBoundsChanged(_owner->context);
}

- (BOOL)windowShouldClose:(NSWindow *)sender {
  (void)sender;
  WoxDarwinWindow *owner = _owner;
  if (owner == NULL || owner->closed || owner->context == 0) {
    return YES;
  }
  // Native traffic-light closes still flow through Go so the named-window lifecycle and host cleanup run first.
  woxGoDarwinCloseRequested(owner->context);
  return NO;
}

- (void)windowDidBecomeKey:(NSNotification *)notification {
  (void)notification;
  wox_darwin_note_main_phase("window_did_become_key");
  if (_owner != NULL && !_owner->closed && _owner->visible) {
    emit_focus(_owner, true);
  }
}

- (void)windowDidChangeScreen:(NSNotification *)notification {
  (void)notification;
  if (_owner != NULL && !_owner->closed) {
    bind_darwin_display_link(_owner);
    woxGoDarwinBoundsChanged(_owner->context);
  }
}

- (void)windowDidResignKey:(NSNotification *)notification {
  (void)notification;
  WoxDarwinWindow *owner = _owner;
  if (owner == NULL || owner->closed) {
    return;
  }
  // The key window may not receive modifier releases after focus moves elsewhere.
  owner->view->_modifier_flags = 0;
  owner->view->_ime_escape_down = NO;
  if (owner->native_dialog_active || owner->result_drag_source != NULL) {
    return;
  }
  if (owner == wox_darwin_pending_focus_panel) {
    if (can_reclaim_pending_panel(owner)) {
      return;
    }
    wox_darwin_pending_focus_panel = NULL;
  }
  if (owner->screenshot_window && !owner->nonactivating) {
    wox_darwin_log_window_state("editor_resigned_key", owner, [NSString stringWithFormat:@"reclaims=%u", (unsigned)owner->screenshot_focus_reclaims]);
    NSRunningApplication *front_app = NSWorkspace.sharedWorkspace.frontmostApplication;
    pid_t current_front_pid = front_app != nil ? front_app.processIdentifier : 0;
    if (wox_darwin_can_reclaim_screenshot_focus(
            owner->screenshot_window,
            owner->nonactivating,
            owner->visible,
            owner->native_dialog_active,
            owner->screenshot_focus_reclaim_until_ns,
            wox_darwin_monotonic_ns(),
            owner->screenshot_focus_reclaims,
            NSApp.keyWindow != nil,
            [NSEvent pressedMouseButtons],
            owner->screenshot_focus_front_pid,
            current_front_pid)) {
      owner->screenshot_focus_reclaims++;
      uint64_t expected_epoch = owner->epoch;
      // Retain the view across the async hop because wox_darwin_window_close clears view->_owner
      // on the main thread before freeing WoxDarwinWindow.
      WoxRenderView *retained_view = [owner->view retain];
      dispatch_async(dispatch_get_main_queue(), ^{
        WoxDarwinWindow *window = retained_view->_owner;
        if (window != NULL && !window->closed && window->visible && window->epoch == expected_epoch &&
            !window->window.isKeyWindow && !window->native_dialog_active &&
            NSApp.keyWindow == nil && [NSEvent pressedMouseButtons] == 0) {
          NSRunningApplication *now_front_app = NSWorkspace.sharedWorkspace.frontmostApplication;
          pid_t now_front_pid = now_front_app != nil ? now_front_app.processIdentifier : 0;
          bool same_front = window->screenshot_focus_front_pid == 0 || now_front_pid == 0 || now_front_pid == window->screenshot_focus_front_pid;
          if (same_front) {
            [window->window orderFrontRegardless];
            [window->window makeKeyAndOrderFront:nil];
            [window->window makeFirstResponder:window->view];
            if (!window->closed && window->window.isKeyWindow) {
              emit_focus(window, true);
            }
            wox_darwin_log_window_state("editor_focus_reclaimed", window, [NSString stringWithFormat:@"firstResponderView=%d reclaims=%u", window->window.firstResponder == window->view ? 1 : 0, (unsigned)window->screenshot_focus_reclaims]);
          }
        }
        [retained_view release];
      });
    }
  }
  emit_focus(owner, false);
  if (!owner->closed && owner->hide_on_blur && owner->visible && owner->context != 0) {
    woxGoDarwinHideOnBlur(owner->context, owner);
  }
}
@end

static void stop_darwin_application(void) {
  [NSApp stop:nil];
  NSEvent *wake_event = [NSEvent otherEventWithType:NSApplicationDefined
                                           location:NSZeroPoint
                                      modifierFlags:0
                                          timestamp:0
                                       windowNumber:0
                                            context:nil
                                            subtype:0
                                              data1:0
                                              data2:0];
  [NSApp postEvent:wake_event atStart:NO];
}

void wox_darwin_stop_run_loop(void) {
  dispatch_async(dispatch_get_main_queue(), ^{ stop_darwin_application(); });
}

int32_t wox_darwin_run(uintptr_t context, int32_t task_owned) {
  if (![NSThread isMainThread]) {
    return -2;
  }
  @autoreleasepool {
    // Suppress macOS's floating input-source cursor capsule (TUINSWindow / CursorUIViewService)
    // for Wox so rapid typing after an automatic IME switch does not hit AppKit's 500ms
    // deferral timeout while dismissing the indicator window.
    [[NSUserDefaults standardUserDefaults] registerDefaults:@{@"TSMLanguageIndicatorEnabled": @NO}];
    wox_task_owned_loop = task_owned != 0;
    NSApplication *application = [NSApplication sharedApplication];
    [application setActivationPolicy:NSApplicationActivationPolicyAccessory];
    WoxApplicationDelegate *application_delegate = [[WoxApplicationDelegate alloc] initWithContext:context];
    [application setDelegate:application_delegate];
    // AppKit only posts its launch notification once, even if a later task restarts the loop.
    if (!wox_application_did_finish_launching || [application_delegate startRuntime]) {
      CFRunLoopObserverRef main_observer = CFRunLoopObserverCreate(
          kCFAllocatorDefault,
          kCFRunLoopAfterWaiting | kCFRunLoopBeforeTimers | kCFRunLoopBeforeWaiting,
          true,
          0,
          wox_darwin_main_runloop_observer,
          NULL);
      if (main_observer != NULL) {
        CFRunLoopAddObserver(CFRunLoopGetMain(), main_observer, kCFRunLoopCommonModes);
      }
      [application run];
      if (main_observer != NULL) {
        CFRunLoopRemoveObserver(CFRunLoopGetMain(), main_observer, kCFRunLoopCommonModes);
        CFRelease(main_observer);
      }
    }
    wox_task_owned_loop = NO;
    [application setDelegate:nil];
    int32_t startup_status = [application_delegate startupStatus];
    [application_delegate release];
    return startup_status;
  }
}

WoxDarwinWindow *wox_darwin_window_create(const char *title, float width, float height, int32_t hide_on_blur, int32_t window_role, int32_t nonactivating, int32_t focus_without_activation, int32_t resizable, int32_t transparent, float aspect_ratio, uintptr_t context) {
  if (![NSThread isMainThread] || width <= 0.0f || height <= 0.0f || context == 0) {
    return NULL;
  }

  @autoreleasepool {
    NSRect frame = NSMakeRect(0.0, 0.0, width, height);
    bool is_application_window = window_role == 1;
    bool is_screenshot_window = window_role == 2;
    bool is_desktop_window = window_role == 3;
    bool is_nonactivating = nonactivating != 0 || is_desktop_window;
    bool is_overlay_style = is_screenshot_window || (is_nonactivating && !is_desktop_window);
    bool is_focus_panel = focus_without_activation != 0 && !is_application_window && !is_overlay_style && !is_desktop_window;
    // Transparent borderless windows make AppKit derive shadows from the
    // asynchronously presented IOSurface, which produces rectangular flashes
    // and streaks. A hidden full-size title bar keeps nonactivating overlays
    // visually frameless while letting AppKit own the stable shadow outline.
    NSWindowStyleMask style_mask = NSWindowStyleMaskTitled | NSWindowStyleMaskFullSizeContentView;
    if (is_screenshot_window) {
      style_mask = NSWindowStyleMaskBorderless;
    }
    if (is_application_window) {
      style_mask |= NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable;
    }
    if (resizable != 0 && !is_desktop_window) {
      style_mask |= NSWindowStyleMaskResizable;
    }
    Class window_class = [WoxNativeWindow class];
    if (is_screenshot_window) {
      window_class = [WoxOverlayPanel class];
    } else if (is_nonactivating || is_focus_panel) {
      // Only a panel created with this style can receive a click without
      // activating Wox and taking focus away from another app's file dialog.
      window_class = is_nonactivating ? [WoxNonactivatingPanel class] : [NSPanel class];
      style_mask |= NSWindowStyleMaskNonactivatingPanel;
    }
    NSWindow *native_window = [[window_class alloc]
        initWithContentRect:frame
                  styleMask:style_mask
                    backing:NSBackingStoreBuffered
                      defer:NO];
    native_window.releasedWhenClosed = NO;
    if (is_screenshot_window) {
      ((WoxOverlayPanel *)native_window).woxNonactivating = is_nonactivating;
    } else if (is_nonactivating || is_focus_panel) {
      ((NSPanel *)native_window).hidesOnDeactivate = NO;
      // AppKit infers a zoom animation for panels shown by the launcher hotkey.
      native_window.animationBehavior = NSWindowAnimationBehaviorNone;
    }
    native_window.opaque = NO;
    native_window.backgroundColor = [NSColor clearColor];
    // Transparent surfaces draw their own shadows; the native shadow follows window bounds.
    native_window.hasShadow = !is_screenshot_window && !transparent;
    if (aspect_ratio > 0.0f) {
      native_window.contentAspectRatio = NSMakeSize(aspect_ratio, 1.0);
    }
    native_window.acceptsMouseMovedEvents = YES;
    if (!is_screenshot_window) {
      native_window.titlebarAppearsTransparent = YES;
      native_window.titleVisibility = NSWindowTitleHidden;
      [[native_window standardWindowButton:NSWindowCloseButton] setHidden:YES];
      [[native_window standardWindowButton:NSWindowMiniaturizeButton] setHidden:YES];
      [[native_window standardWindowButton:NSWindowZoomButton] setHidden:YES];
    }
    // Management windows keep their titled style. Cross-space collection is the
    // default so Settings stays reachable after a Space switch; SetTopmost(false)
    // later opts Notes out of that floating band so pin can actually unstick.
    if (is_desktop_window) {
      native_window.level = CGWindowLevelForKey(kCGDesktopIconWindowLevelKey) + 1;
      native_window.collectionBehavior =
          NSWindowCollectionBehaviorCanJoinAllSpaces |
          NSWindowCollectionBehaviorStationary |
          NSWindowCollectionBehaviorIgnoresCycle;
      native_window.animationBehavior = NSWindowAnimationBehaviorNone;
    } else if (is_application_window) {
      native_window.level = NSNormalWindowLevel;
      native_window.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
    } else if (is_overlay_style) {
      NSWindowCollectionBehavior behavior =
          NSWindowCollectionBehaviorCanJoinAllSpaces |
          NSWindowCollectionBehaviorFullScreenAuxiliary |
          NSWindowCollectionBehaviorStationary |
          NSWindowCollectionBehaviorIgnoresCycle;
      if (@available(macOS 13.0, *)) {
        behavior |= NSWindowCollectionBehaviorCanJoinAllApplications;
      }
      native_window.level = MAX(NSScreenSaverWindowLevel, CGShieldingWindowLevel());
      native_window.collectionBehavior = behavior;
      native_window.animationBehavior = NSWindowAnimationBehaviorNone;
    } else {
      native_window.level = NSFloatingWindowLevel;
      native_window.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
    }
    if (title != NULL) {
      NSString *window_title = [NSString stringWithUTF8String:title];
      if (window_title != nil) {
        native_window.title = window_title;
      }
    }

    WoxDarwinWindow *window = calloc(1, sizeof(WoxDarwinWindow));
    window->nonactivating = is_nonactivating;
    atomic_init(&window->presentation_generation, 0);
    WoxRenderView *view = [[WoxRenderView alloc] initWithFrame:frame];
    view->_owner = window;
    view->_marked_selection = NSMakeRange(NSNotFound, 0);
    view.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    view.wantsLayer = YES;
    CALayer *layer = view.layer;

    WoxDarwinRenderer *renderer = create_renderer(layer);
    if (renderer == NULL) {
      view->_owner = NULL;
      [view release];
      [native_window release];
      free(window);
      return NULL;
    }
    WoxDarwinRenderer *overlay_renderer = create_renderer(layer);
    if (overlay_renderer == NULL) {
      destroy_renderer(renderer);
      view->_owner = NULL;
      [view release];
      [native_window release];
      free(window);
      return NULL;
    }
    renderer->content_layer.zPosition = 0.0;
    overlay_renderer->content_layer.zPosition = 2.0;

    WoxWindowDelegate *delegate = [[WoxWindowDelegate alloc] init];
    delegate->_owner = window;
    window->window = native_window;
    window->view = view;
    window->delegate = delegate;
    window->renderer = renderer;
    window->overlay_renderer = overlay_renderer;
    window->web_view_cache = [[NSMutableDictionary alloc] init];
    window->web_view_signatures = [[NSMutableDictionary alloc] init];
    window->web_view_content_keys = [[NSMutableDictionary alloc] init];
    window->context = context;
    window->hide_on_blur = hide_on_blur != 0;
    window->screenshot_window = is_screenshot_window;
    window->desktop_window = is_desktop_window;
    window->transparent = transparent != 0;
    window->application_window = is_application_window;
    window->focus_without_activation = is_focus_panel;
    if (is_screenshot_window || transparent) {
      // A visual-effect container would turn transparent pixels into a blur.
      native_window.contentView = view;
    } else {
      // Ordinary windows use the process default material in every focus state.
      NSView *material_view = create_window_material_view(frame, view);
      native_window.contentView = material_view;
      [material_view release];
    }
    native_window.delegate = delegate;
    [view registerForDraggedTypes:@[NSPasteboardTypeFileURL]];
    [native_window center];
    [view updateBackingScale];
    wox_open_window_count++;
    if (is_application_window) {
      wox_unpinned_application_window_count++;
      update_darwin_activation_policy();
    }
    return window;
  }
}

// Caption visibility can change when the launcher enters or leaves a full preview.
int32_t wox_darwin_window_set_title_bar_controls(WoxDarwinWindow *window, float height, uint8_t controls) {
  if (window == NULL || (controls != 0 && (!isfinite(height) || height <= 0.0f))) return -1;
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || window->screenshot_window) {
      result = -1;
      return;
    }
    NSWindow *native = window->window;
    if (window->title_bar_controls == controls && window->title_bar_height == height) return;
    NSWindowStyleMask mask = native.styleMask;
    if ((controls & WOX_TITLE_BAR_CLOSE) != 0) mask |= NSWindowStyleMaskClosable;
    if ((controls & WOX_TITLE_BAR_MINIMIZE) != 0) mask |= NSWindowStyleMaskMiniaturizable;
    if (native.styleMask != mask) native.styleMask = mask;
    window->title_bar_height = height;
    window->title_bar_controls = controls;
    update_title_bar_controls(window);
  });
  return result;
}

// Borrow the flipped client view only for the duration of a main-thread surface update.
void *wox_darwin_window_render_view(WoxDarwinWindow *window) {
  return window && !window->closed ? window->view : nil;
}

// Nonactivating panels can own keyboard focus while another app remains frontmost.
// Ordinary windows still need app activation to reject stale retained key-window state.
int32_t wox_darwin_window_is_focused(WoxDarwinWindow *window) {
  return window != NULL && !window->closed && window->window.isVisible &&
         !window->window.isMiniaturized && (NSApp.isActive || window->screenshot_window || window->focus_without_activation) && window->window.isKeyWindow;
}

static void focus_darwin_window(WoxDarwinWindow *window, bool activate_app) {
  // A nonactivating panel can take key focus during Secure Input or while AppKit
  // is still deactivating the last regular window. Once the notification arrives,
  // activate normally: otherwise the next foreground app can displace the panel.
  bool pending = window->focus_without_activation && wox_darwin_accessory_deactivation_pending_now();
  bool activate = activate_app && !pending && !(window->focus_without_activation && IsSecureEventInputEnabled());
  // A separate process closing its last regular window can also bounce focus.
  // In that case there is no local policy transition to start the guard.
  bool activating_panel = window->focus_without_activation && activate && !NSApp.isActive;
  uint64_t transition_ns = atomic_load(&wox_darwin_last_accessory_transition_ns);
  uint64_t now_ns = wox_darwin_monotonic_ns();
  bool confirming = activating_panel && wox_darwin_accessory_deactivation_within_ttl(transition_ns, now_ns);
  if (pending || activating_panel) {
    wox_darwin_pending_focus_since_ns = (pending || confirming) ? transition_ns : now_ns;
    wox_darwin_pending_focus_panel = window;
  } else if (wox_darwin_pending_focus_panel == window) {
    wox_darwin_pending_focus_panel = NULL;
  }
  // A nonactivating panel can become key synchronously. Activating the app
  // first leaves a gap where workspace observers still see the previous app
  // and AppKit has to bind the input context during a later window update.
  bool activate_after_focus = activating_panel && !confirming;
  if (activate && !activate_after_focus) {
    [NSApp activateIgnoringOtherApps:YES];
  }
  if (activate_app && !window->closed && window->context != 0 && !IsSecureEventInputEnabled()) {
    wox_darwin_note_main_phase("before_focus");
    woxGoDarwinBeforeFocus(window->context);
    wox_darwin_note_main_phase("after_before_focus");
  }
  [window->window makeKeyAndOrderFront:nil];
  [window->window makeFirstResponder:window->view];
  if (activate_after_focus && !window->closed && window->visible) {
    [NSApp activateIgnoringOtherApps:YES];
  }
}

// arm_screenshot_focus_handoff opens a short, bounded window to recover non-activating key focus
// if WindowServer bounces focus back to the previous app while the selector panel closes.
static void arm_screenshot_focus_handoff(WoxDarwinWindow *window) {
  if (window == NULL || window->closed || !window->screenshot_window || window->nonactivating) {
    return;
  }
  NSRunningApplication *front_app = NSWorkspace.sharedWorkspace.frontmostApplication;
  window->screenshot_focus_reclaim_until_ns = wox_darwin_monotonic_ns() + wox_darwin_screenshot_focus_reclaim_ttl_ns;
  window->screenshot_focus_epoch = window->epoch;
  window->screenshot_focus_front_pid = front_app != nil ? front_app.processIdentifier : 0;
  window->screenshot_focus_reclaims = 0;
  uint64_t expected_epoch = window->epoch;
  WoxRenderView *retained_view = [window->view retain];
  dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 150 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
    WoxDarwinWindow *owner = retained_view->_owner;
    if (owner != NULL && !owner->closed && owner->visible && owner->epoch == expected_epoch) {
      if (!owner->window.isKeyWindow) {
        NSRunningApplication *now_front_app = NSWorkspace.sharedWorkspace.frontmostApplication;
        pid_t now_front_pid = now_front_app != nil ? now_front_app.processIdentifier : 0;
        if (wox_darwin_can_reclaim_screenshot_focus(
                owner->screenshot_window,
                owner->nonactivating,
                owner->visible,
                owner->native_dialog_active,
                owner->screenshot_focus_reclaim_until_ns,
                wox_darwin_monotonic_ns(),
                owner->screenshot_focus_reclaims,
                NSApp.keyWindow != nil,
                [NSEvent pressedMouseButtons],
                owner->screenshot_focus_front_pid,
                now_front_pid)) {
          owner->screenshot_focus_reclaims++;
          [owner->window orderFrontRegardless];
          focus_darwin_window(owner, false);
          if (!owner->closed && owner->window.isKeyWindow) {
            emit_focus(owner, true);
          }
        }
      }
      wox_darwin_log_window_state("editor_settled", owner, [NSString stringWithFormat:@"firstResponderView=%d reclaims=%u", owner->window.firstResponder == owner->view ? 1 : 0, (unsigned)owner->screenshot_focus_reclaims]);
    }
    [retained_view release];
  });
}

uint64_t wox_darwin_window_show(WoxDarwinWindow *window) {
  if (window == NULL) {
    return 0;
  }
  __block uint64_t epoch = 0;
  run_on_main_sync(^{
    wox_darwin_last_show_ns = wox_darwin_monotonic_ns();
    wox_darwin_note_main_phase("show_start");
    if (window->closed) {
      return;
    }
    if (window->active) {
      // Starting a new focus epoch is not a real focus loss.
      window->active = false;
    }
    bool prepare_before_ordering = !window->visible && !window->application_window &&
                                   (!window->nonactivating || window->screenshot_window);
    if (!window->nonactivating && !window->screenshot_window) {
      save_previous_active_app_if_needed(window);
    }
    window->epoch++;
    atomic_fetch_add_explicit(&window->presentation_generation, 1, memory_order_relaxed);
    epoch = window->epoch;
    window->visible = true;
    [window->view updateBackingScale];
    if (window->window.isMiniaturized) {
      [window->window deminiaturize:nil];
    }
    if (prepare_before_ordering) {
      // Commit the new IOSurface in the same transaction that orders the panel front.
      [CATransaction begin];
      [CATransaction setDisableActions:YES];
      [window->view renderFrameSynchronously:YES];
    }
    if (window->nonactivating) {
      [window->window orderFrontRegardless];
    } else {
      if (window->screenshot_window) {
        [window->window orderFrontRegardless];
      }
      focus_darwin_window(window, !window->screenshot_window);
    }
    // Ordering a fixed-size window front can restore AppKit's disabled zoom-button frame.
    // Reapply the shared centerline after that first native layout, even without a resize.
    update_title_bar_controls(window);
    if (!window->closed && window->window.isKeyWindow) {
      emit_focus(window, true);
    }
    if (!window->closed && window->screenshot_window && !prepare_before_ordering) {
      // Screenshot handoff keeps native selection overlays visible until this first complete frame
      // is ready, avoiding a transparent gap between the native selector and portable editor.
      [window->view renderFrameSynchronously:YES];
    } else if (!window->closed && !prepare_before_ordering) {
      // Rendering is explicit; AppKit does not reliably deliver updateLayer for the first frame.
      [window->view renderFrame];
    }
    if (prepare_before_ordering) {
      [CATransaction commit];
      if (window->screenshot_window) {
        [CATransaction flush];
      }
    }
    if (!window->closed && window->screenshot_window && !window->nonactivating) {
      arm_screenshot_focus_handoff(window);
      wox_darwin_log_window_state("editor_shown", window, [NSString stringWithFormat:@"firstResponderView=%d", window->window.firstResponder == window->view ? 1 : 0]);
    }
    wox_darwin_note_main_phase("show_end");
  });
  return epoch;
}

int32_t wox_darwin_window_hide(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    if (wox_darwin_pending_focus_panel == window) {
      wox_darwin_pending_focus_panel = NULL;
    }
    window->screenshot_focus_reclaim_until_ns = 0;
    // AppKit may report a key panel as active even while another app is frontmost.
    BOOL was_wox_frontmost = (!window->focus_without_activation && NSApp.isActive) ||
                             is_current_darwin_application(NSWorkspace.sharedWorkspace.frontmostApplication);
    emit_focus(window, false);
    if (!window->closed) {
      stop_darwin_display_link(window);
      wox_darwin_window_hide_and_release_surfaces(window);
      restore_previous_active_app(window, was_wox_frontmost);
    }
  });
  return result;
}

int32_t wox_darwin_window_set_bounds(WoxDarwinWindow *window, float x, float y, float width, float height) {
  if (window == NULL || width <= 0.0f || height <= 0.0f) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    NSRect prev_frame = window->window.frame;
    CGFloat prev_scale = window->window.backingScaleFactor;
    NSRect frame = NSMakeRect(x, desktop_top() - y - height, width, height);
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    window->suppress_resize_render = true;
    [window->window setFrame:frame display:NO];
    window->suppress_resize_render = false;
    bool same_size = fabs(NSWidth(prev_frame) - width) < 0.01 && fabs(NSHeight(prev_frame) - height) < 0.01;
    bool same_scale = fabs(window->window.backingScaleFactor - prev_scale) < 0.001;
    if (!same_size || !same_scale) {
      render_resize_frame(window);
    }
    [CATransaction commit];
  });
  return result;
}

// WindowServer moves a child in the parent's drag transaction, even when the
// AppKit tracking loop has not dispatched the next Go UI callback yet.
int32_t wox_darwin_window_set_move_parent(WoxDarwinWindow *child, WoxDarwinWindow *parent) {
  if (child == NULL || child->closed || (parent != NULL && parent->closed)) return -1;
  NSWindow *target = parent != NULL ? parent->window : nil;
  for (NSWindow *ancestor = target; ancestor != nil; ancestor = ancestor.parentWindow) {
    if (ancestor == child->window) return -1;
  }
  NSWindow *previous = child->window.parentWindow;
  if (previous != target) {
    [previous removeChildWindow:child->window];
    [target addChildWindow:child->window ordered:NSWindowAbove];
  }
  return 0;
}

int32_t wox_darwin_window_get_bounds(WoxDarwinWindow *window, float *x, float *y, float *width, float *height) {
  if (window == NULL || x == NULL || y == NULL || width == NULL || height == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    NSRect frame = window->window.frame;
    *x = (float)NSMinX(frame);
    *y = (float)(desktop_top() - NSMaxY(frame));
    *width = (float)NSWidth(frame);
    *height = (float)NSHeight(frame);
  });
  return result;
}

int32_t wox_darwin_cursor_position(float *x, float *y) {
  if (x == NULL || y == NULL) {
    return -1;
  }
  run_on_main_sync(^{
    NSPoint loc = [NSEvent mouseLocation];
    *x = (float)loc.x;
    *y = (float)(desktop_top() - loc.y);
  });
  return 0;
}

int32_t wox_darwin_window_capture_png(WoxDarwinWindow *window, const char *path) {
  if (window == NULL || path == NULL || path[0] == '\0') {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || !window->visible) {
      result = -1;
      return;
    }
    // Captures need the freshly rendered surface, while normal UI frames remain asynchronous.
    window->synchronous_frame = true;
    [window->view renderFrameSynchronously:NO];
    window->synchronous_frame = false;
    [CATransaction flush];
    typedef CGImageRef (*WoxWindowCaptureFunction)(CGRect, CGWindowListOption, CGWindowID, CGWindowImageOption);
    WoxWindowCaptureFunction capture = (WoxWindowCaptureFunction)dlsym(RTLD_DEFAULT, "CGWindowListCreateImage");
    if (capture == NULL) {
      result = -1;
      return;
    }
    CGWindowID window_id = (CGWindowID)window->window.windowNumber;
    CGImageRef image = capture(CGRectNull, kCGWindowListOptionIncludingWindow, window_id, kCGWindowImageBoundsIgnoreFraming | kCGWindowImageBestResolution);
    if (image == NULL) {
      result = -1;
      return;
    }
    NSBitmapImageRep *representation = [[NSBitmapImageRep alloc] initWithCGImage:image];
    CGImageRelease(image);
    NSData *png = [representation representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
    NSString *file_path = [NSString stringWithUTF8String:path];
    if (png == nil || file_path == nil || ![png writeToFile:file_path atomically:YES]) {
      result = -1;
    }
    [representation release];
  });
  return result;
}

static int32_t write_cgimage_png(CGImageRef image, const char *path) {
  if (image == NULL || path == NULL || path[0] == '\0') {
    return -1;
  }
  @autoreleasepool {
    NSBitmapImageRep *representation = [[NSBitmapImageRep alloc] initWithCGImage:image];
    NSData *png = [representation representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
    NSString *file_path = [NSString stringWithUTF8String:path];
    int32_t result = png != nil && file_path != nil && [png writeToFile:file_path atomically:YES] ? 0 : -1;
    [representation release];
    return result;
  }
}

int32_t wox_darwin_capture_display_png(uint32_t display_id, const char *path) {
  if (display_id == 0 || path == NULL || path[0] == '\0') {
    return -1;
  }
  CGImageRef image = capture_display_image((CGDirectDisplayID)display_id);
  if (image == NULL) {
    return -1;
  }
  int32_t result = write_cgimage_png(image, path);
  CGImageRelease(image);
  return result;
}

int32_t wox_darwin_window_center(WoxDarwinWindow *window, float width, float height) {
  if (window == NULL || width <= 0.0f || height <= 0.0f) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    NSScreen *screen = window->window.screen ?: [NSScreen mainScreen];
    if (screen == nil) {
      result = -1;
      return;
    }
    NSRect work_area = screen.visibleFrame;
    float clamped_width = fmin(width, NSWidth(work_area));
    float clamped_height = fmin(height, NSHeight(work_area));
    NSRect frame = NSMakeRect(NSMidX(work_area) - clamped_width * 0.5, NSMidY(work_area) - clamped_height * 0.5, clamped_width, clamped_height);
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    window->suppress_resize_render = true;
    [window->window setFrame:frame display:NO];
    window->suppress_resize_render = false;
    render_resize_frame(window);
    [CATransaction commit];
  });
  return result;
}

int32_t wox_darwin_window_start_dragging(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    NSEvent *event = window->primary_mouse_down_event;
    if (event == nil && NSApp.currentEvent.type == NSEventTypeLeftMouseDown) {
      event = NSApp.currentEvent;
    }
    if (window->closed || event == nil) {
      result = -1;
      return;
    }
    // AppKit requires the original press, even when drag arbitration happens on a later move.
    [window->window performWindowDragWithEvent:event];
    [window->primary_mouse_down_event release];
    window->primary_mouse_down_event = nil;
  });
  return result;
}

int32_t wox_darwin_window_start_file_drag(WoxDarwinWindow *window, const char *paths) {
  if (window == NULL || paths == NULL || window->closed || window->result_drag_source != NULL) {
    return -1;
  }
  __block int32_t result = -1;
  run_on_main_sync(^{
    if (window->closed || window->result_drag_source != NULL) {
      return;
    }
    NSEvent *event = window->window.currentEvent != nil ? window->window.currentEvent : NSApp.currentEvent;
    NSString *payload = [NSString stringWithUTF8String:paths];
    if (event == nil || payload == nil) {
      return;
    }
    NSArray *raw_paths = [payload componentsSeparatedByString:@"\n"];
    NSMutableArray *items = [NSMutableArray arrayWithCapacity:raw_paths.count];
    for (NSString *raw_path in raw_paths) {
      NSString *path = [raw_path stringByTrimmingCharactersInSet:[NSCharacterSet whitespaceAndNewlineCharacterSet]];
      if (path.length == 0 || ![[NSFileManager defaultManager] fileExistsAtPath:path]) {
        continue;
      }
      NSURL *url = [NSURL fileURLWithPath:path];
      NSDraggingItem *item = [[NSDraggingItem alloc] initWithPasteboardWriter:url];
      NSImage *icon = [[NSWorkspace sharedWorkspace] iconForFile:path];
      icon = [icon copy];
      icon.size = NSMakeSize(40.0, 40.0);
      CGFloat offset = (CGFloat)items.count * 4.0;
      NSPoint point = [window->view convertPoint:event.locationInWindow fromView:nil];
      [item setDraggingFrame:NSMakeRect(point.x - 20.0 + offset, point.y - 20.0 - offset, 40.0, 40.0) contents:icon];
      [icon release];
      [items addObject:item];
      [item release];
    }
    if (items.count == 0) {
      return;
    }
    WoxResultDragSource *source = [[WoxResultDragSource alloc] initWithOwner:window];
    window->result_drag_source = source;
    NSDraggingSession *session = [window->view beginDraggingSessionWithItems:items event:event source:source];
    if (session == nil) {
      window->result_drag_source = NULL;
      [source release];
      return;
    }
    session.draggingFormation = NSDraggingFormationPile;
    session.animatesToStartingPositionsOnCancelOrFail = YES;
    result = 3;
  });
  return result;
}

int32_t wox_darwin_window_minimize(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    [window->window miniaturize:nil];
  });
  return result;
}

int32_t wox_darwin_window_set_hide_on_blur(WoxDarwinWindow *window, int32_t enabled) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    window->hide_on_blur = enabled != 0;
  });
  return result;
}

// update_darwin_activation_policy keeps unpinned Notes in the regular app layer
// so they stack behind other apps. Pinned-only Notes stay accessory; Regular
// windows are bound to one Space and ignore CanJoinAllSpaces.
static void update_darwin_activation_policy(void) {
  NSApplicationActivationPolicy desired = wox_unpinned_application_window_count > 0
                                              ? NSApplicationActivationPolicyRegular
                                              : NSApplicationActivationPolicyAccessory;
  NSApplicationActivationPolicy current = [NSApp activationPolicy];
  if (current != desired) {
    [NSApp setActivationPolicy:desired];
    if (current == NSApplicationActivationPolicyRegular && desired == NSApplicationActivationPolicyAccessory) {
      atomic_store(&wox_darwin_last_accessory_transition_ns, wox_darwin_monotonic_ns());
      atomic_store(&wox_darwin_pending_accessory_deactivation, NSApp.isActive ? true : false);
    } else if (desired == NSApplicationActivationPolicyRegular) {
      atomic_store(&wox_darwin_last_accessory_transition_ns, 0);
      atomic_store(&wox_darwin_pending_accessory_deactivation, false);
      wox_darwin_pending_focus_panel = NULL;
    }
  }
}

// darwin_pinned_collection_behavior keeps a pinned note on every Space, including
// fullscreen and Stage Manager sessions.
static NSWindowCollectionBehavior darwin_pinned_collection_behavior(void) {
  NSWindowCollectionBehavior behavior =
      NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary;
  if (@available(macOS 13.0, *)) {
    behavior |= NSWindowCollectionBehaviorCanJoinAllApplications;
  }
  return behavior;
}

// apply_darwin_window_topmost toggles always-on-top and the Space assignment.
// A visible window keeps its previous Space until it is ordered out and shown again.
static void apply_darwin_window_topmost(WoxDarwinWindow *window, bool topmost) {
  if (window == NULL || window->window == nil || window->screenshot_window) {
    return;
  }
  if (window->desktop_window) {
    window->topmost = topmost;
    if (topmost) {
      window->window.level = NSFloatingWindowLevel - 1;
      window->window.collectionBehavior =
          NSWindowCollectionBehaviorCanJoinAllSpaces |
          NSWindowCollectionBehaviorFullScreenAuxiliary |
          NSWindowCollectionBehaviorStationary |
          NSWindowCollectionBehaviorIgnoresCycle;
    } else {
      window->window.level = CGWindowLevelForKey(kCGDesktopIconWindowLevelKey) + 1;
      window->window.collectionBehavior =
          NSWindowCollectionBehaviorCanJoinAllSpaces |
          NSWindowCollectionBehaviorStationary |
          NSWindowCollectionBehaviorIgnoresCycle;
    }
    return;
  }
  if (window->nonactivating) {
    return;
  }
  bool was_topmost = window->topmost;
  if (window->application_window && was_topmost != topmost) {
    if (topmost) {
      if (wox_unpinned_application_window_count > 0) {
        wox_unpinned_application_window_count--;
      }
    } else {
      wox_unpinned_application_window_count++;
    }
    window->topmost = topmost;
    update_darwin_activation_policy();
  } else {
    window->topmost = topmost;
  }

  if (topmost) {
    // A pinned document floats above ordinary apps while the query panel and HUDs retain priority.
    window->window.level = window->application_window ? NSFloatingWindowLevel - 1 : NSModalPanelWindowLevel;
    window->window.collectionBehavior = darwin_pinned_collection_behavior();
  } else {
    window->window.level = NSNormalWindowLevel;
    if (window->application_window) {
      window->window.collectionBehavior = NSWindowCollectionBehaviorManaged;
    }
  }

  if (!window->application_window || was_topmost == topmost || !window->window.isVisible) {
    return;
  }
  // Collection-behavior changes are ignored until the window leaves and re-enters the screen.
  BOOL was_key = window->window.isKeyWindow;
  NSWindowAnimationBehavior previous_animation = window->window.animationBehavior;
  window->window.animationBehavior = NSWindowAnimationBehaviorNone;
  [window->window orderOut:nil];
  if (was_key) {
    [window->window makeKeyAndOrderFront:nil];
  } else {
    [window->window orderFront:nil];
  }
  window->window.animationBehavior = previous_animation;
}

// wox_darwin_window_set_topmost raises activating utility windows above the
// launcher's NSFloatingWindowLevel so preview overlays cannot open behind Wox.
int32_t wox_darwin_window_set_topmost(WoxDarwinWindow *window, int32_t topmost) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || window->window == nil) {
      result = -1;
      return;
    }
    apply_darwin_window_topmost(window, topmost != 0);
  });
  return result;
}

int32_t wox_darwin_window_set_min_size(WoxDarwinWindow *window, float width, float height) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || window->window == nil) {
      result = -1;
      return;
    }
    CGFloat min_width = width > 0.0f ? (CGFloat)width : 0.0;
    CGFloat min_height = height > 0.0f ? (CGFloat)height : 0.0;
    window->window.contentMinSize = NSMakeSize(min_width, min_height);
  });
  return result;
}

// Apply at the compositing boundary so native child views retain their input
// handling. Only remove our own filter when the window changes appearance.
void wox_darwin_window_monochrome(WoxDarwinWindow *window, int32_t enabled) {
  if (window == NULL) return;
  run_on_main_sync(^{
    if (window->closed || window->window.contentView == nil) return;
    NSView *root = window->window.contentView;
    if (enabled && !root.wantsLayer) root.wantsLayer = YES;
    NSView *render = (NSView *)window->view;
    for (NSView *view in (root == render ? @[root] : @[render, root])) {
      NSMutableArray *filters = [NSMutableArray array];
      BOOL installed = NO;
      for (CIFilter *filter in view.contentFilters) {
        if ([filter.name isEqualToString:@"WoxMonochrome"]) installed = YES;
        else [filters addObject:filter];
      }
      BOOL needed = enabled != 0 && view == root;
      if (installed == needed) continue;
      if (needed) {
        CIFilter *mono = [CIFilter filterWithName:@"CIColorControls"];
        [mono setDefaults];
        [mono setValue:@0 forKey:kCIInputSaturationKey];
        mono.name = @"WoxMonochrome";
        if (mono != nil) [filters addObject:mono];
      }
      view.contentFilters = filters;
    }
  });
}

// wox_darwin_window_set_appearance keeps AppKit materials aligned with the active Wox theme.
int32_t wox_darwin_window_set_appearance(WoxDarwinWindow *window, int32_t is_dark) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    NSAppearance *appearance = [NSAppearance appearanceNamed:is_dark != 0 ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
    window->window.appearance = appearance;
    NSApp.appearance = appearance;
  });
  return result;
}

int32_t wox_darwin_window_pick_file(WoxDarwinWindow *window, int32_t directory, const char *filter, char **path) {
  if (window == NULL || path == NULL) {
    return -1;
  }
  *path = NULL;
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }

    NSOpenPanel *panel = [NSOpenPanel openPanel];
    panel.canChooseDirectories = directory != 0;
    panel.canChooseFiles = directory == 0;
    panel.allowsMultipleSelection = NO;
    panel.resolvesAliases = YES;
    if (directory == 0 && filter != NULL && filter[0] != '\0') {
      NSMutableArray<NSString *> *extensions = [NSMutableArray array];
      for (NSString *pattern in [[NSString stringWithUTF8String:filter] componentsSeparatedByString:@";"]) {
        if ([pattern hasPrefix:@"*."] && pattern.length > 2) {
          [extensions addObject:[pattern substringFromIndex:2]];
        }
      }
      if (extensions.count > 0) {
        panel.allowedFileTypes = extensions;
      }
    }

    // Keep the native picker inside the Wox focus domain so hide-on-blur does not close its owner.
    window->native_dialog_active = true;
    NSInteger response = [panel runModal];
    window->native_dialog_active = false;

    if (response == NSModalResponseOK) {
      const char *selected_path = panel.URL.path.fileSystemRepresentation;
      if (selected_path == NULL) {
        result = -1;
      } else {
        *path = strdup(selected_path);
        if (*path == NULL) {
          result = -1;
        }
      }
    } else {
      result = 1;
    }

    if (!window->closed && window->visible) {
      focus_darwin_window(window, true);
    }
  });
  return result;
}

int32_t wox_darwin_window_save_file(WoxDarwinWindow *window, const char *title, const char *default_name, const char *extension, char **path) {
  if (window == NULL || path == NULL) {
    return -1;
  }
  *path = NULL;
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    NSSavePanel *panel = [NSSavePanel savePanel];
    if (title != NULL && title[0] != '\0') {
      panel.title = [NSString stringWithUTF8String:title];
    }
    if (default_name != NULL && default_name[0] != '\0') {
      panel.nameFieldStringValue = [NSString stringWithUTF8String:default_name];
    }
    if (extension != NULL && extension[0] != '\0') {
      panel.allowedFileTypes = @[[NSString stringWithUTF8String:extension]];
      panel.allowsOtherFileTypes = NO;
    }
    window->native_dialog_active = true;
    // Screenshot panels take keyboard focus without activating their process. The
    // standalone save panel needs that activation for Finder sidebar mouse events.
    if (window->screenshot_window && !is_current_darwin_application(NSWorkspace.sharedWorkspace.frontmostApplication)) {
      [NSApp activateIgnoringOtherApps:YES];
    }
    NSInteger response = [panel runModal];
    window->native_dialog_active = false;
    if (response == NSModalResponseOK) {
      const char *selected_path = panel.URL.path.fileSystemRepresentation;
      if (selected_path == NULL) {
        result = -1;
      } else {
        *path = strdup(selected_path);
        if (*path == NULL) {
          result = -1;
        }
      }
    } else {
      result = 1;
    }
  });
  return result;
}

int32_t wox_darwin_window_set_pointer_passthrough(WoxDarwinWindow *window, int32_t enabled) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    window->window.ignoresMouseEvents = enabled != 0;
  });
  return result;
}

static void notify_darwin_webview_navigation(WoxDarwinWindow *window, WKWebView *web_view);

int32_t wox_darwin_window_show_webview(WoxDarwinWindow *window, const char *url, const char *html, const char *inject_css, const char *user_agent, int32_t cache_disabled, const char *cache_key, float x, float y, float width, float height, float corner_radius) {
  if (window == NULL || url == NULL || html == NULL || inject_css == NULL || user_agent == NULL || cache_key == NULL || width <= 0.0f || height <= 0.0f) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    NSString *url_value = web_view_string(url);
    NSString *html_value = web_view_string(html);
    NSString *css_value = web_view_string(inject_css);
    NSString *user_agent_value = web_view_string(user_agent);
    NSString *key_value = web_view_string(cache_key);
    bool use_cache = cache_disabled == 0 && key_value.length > 0;
    NSString *signature = [NSString stringWithFormat:@"%@\nuser-agent|%@", css_value, user_agent_value];
    NSString *content_key = html_value.length > 0 ? [@"html|" stringByAppendingString:html_value] : [@"url|" stringByAppendingString:url_value];

    WKWebView *web_view = nil;
    bool should_load = true;
    if (use_cache) {
      NSString *cached_signature = [window->web_view_signatures objectForKey:key_value];
      if ([cached_signature isEqualToString:signature]) {
        web_view = [window->web_view_cache objectForKey:key_value];
        should_load = ![[window->web_view_content_keys objectForKey:key_value] isEqualToString:content_key];
      } else {
        WKWebView *stale = [window->web_view_cache objectForKey:key_value];
        if (stale != nil && stale == window->active_web_view) {
          // The cache owns this object; detach active state before releasing that ownership.
          clear_active_web_view(window, true);
        }
        [stale stopLoading];
        [stale removeFromSuperview];
        [window->web_view_cache removeObjectForKey:key_value];
        [window->web_view_signatures removeObjectForKey:key_value];
        [window->web_view_content_keys removeObjectForKey:key_value];
      }
      if (web_view == nil) {
        web_view = create_web_view(window, css_value, user_agent_value);
        [window->web_view_cache setObject:web_view forKey:key_value];
        [window->web_view_signatures setObject:signature forKey:key_value];
        [web_view release];
      }
      [window->web_view_content_keys setObject:content_key forKey:key_value];
    } else if (window->active_web_view_transient && [window->active_web_view_signature isEqualToString:signature] && [window->active_web_view_content_key isEqualToString:content_key]) {
      web_view = window->active_web_view;
      should_load = false;
    } else {
      web_view = create_web_view(window, css_value, user_agent_value);
    }

    bool same_active = web_view == window->active_web_view;
    if (!same_active) {
      clear_active_web_view(window, true);
      window->active_web_view = web_view;
      window->active_web_view_transient = !use_cache;
      window->active_web_view_key = [key_value copy];
      window->active_web_view_signature = [signature copy];
      window->active_web_view_content_key = [content_key copy];
      [window->view addSubview:web_view positioned:NSWindowAbove relativeTo:nil];
    } else if (web_view.superview == nil) {
      [window->view addSubview:web_view positioned:NSWindowAbove relativeTo:nil];
    }
    web_view.frame = NSMakeRect(x, y, width, height);
    web_view.wantsLayer = YES;
    // Use the preview-shell radius from Go, not the window chrome radius. The
    // native surface sits inside the 1px preview border and must stay concentric.
    web_view.layer.cornerRadius = fmaxf(0.0f, fminf(corner_radius, fminf(width, height) * 0.5f));
    web_view.layer.masksToBounds = YES;
    web_view.layer.zPosition = 1.0;
    web_view.hidden = NO;
    // Floating overlay toolbar is replaced by the Go UI WebView title bar.
    if (window->web_view_toolbar != nil) {
      [window->web_view_toolbar setWebView:nil];
      [window->web_view_toolbar removeFromSuperview];
    }
    notify_darwin_webview_navigation(window, web_view);

    if (!should_load) {
      return;
    }
    if (html_value.length > 0) {
      [web_view loadHTMLString:html_value baseURL:nil];
      return;
    }
    NSURL *target = [NSURL URLWithString:url_value];
    if (target == nil) {
      result = -1;
      return;
    }
    [web_view loadRequest:[NSURLRequest requestWithURL:target]];
  });
  return result;
}


static void notify_darwin_webview_navigation(WoxDarwinWindow *window, WKWebView *web_view) {
  if (window == NULL || window->closed || window->context == 0 || web_view == nil) {
    return;
  }
  NSString *url = web_view.URL.absoluteString ?: @"";
  woxGoDarwinWebViewNavigationChanged(window->context, url.UTF8String, web_view.canGoBack ? 1 : 0, web_view.canGoForward ? 1 : 0);
}

int32_t wox_darwin_window_webview_go_back(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || window->active_web_view == nil) {
      result = -1;
      return;
    }
    if (window->active_web_view.canGoBack) {
      [window->active_web_view goBack];
    }
  });
  return result;
}

int32_t wox_darwin_window_webview_go_forward(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || window->active_web_view == nil) {
      result = -1;
      return;
    }
    if (window->active_web_view.canGoForward) {
      [window->active_web_view goForward];
    }
  });
  return result;
}

int32_t wox_darwin_window_webview_reload(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || window->active_web_view == nil) {
      result = -1;
      return;
    }
    [window->active_web_view reload];
  });
  return result;
}

int32_t wox_darwin_window_webview_open_dev_tools(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    WKWebView *web_view = window->active_web_view;
    if (window->closed || web_view == nil) {
      result = -1;
      return;
    }
    if (@available(macOS 13.3, *)) {
      web_view.inspectable = YES;
    }
    // isInspectable only exposes Safari's Develop menu; Wox's action must open the inspector directly.
    [web_view.configuration.preferences setValue:@YES forKey:@"developerExtrasEnabled"];
    id inspector = [web_view valueForKey:@"_inspector"];
    SEL show_selector = NSSelectorFromString(@"show");
    if (inspector != nil && [inspector respondsToSelector:show_selector]) {
      [inspector performSelector:show_selector];
      SEL detach_selector = NSSelectorFromString(@"detach");
      if ([inspector respondsToSelector:detach_selector]) {
        [inspector performSelector:detach_selector];
      }
      return;
    }
    SEL fallback_selector = NSSelectorFromString(@"_showWebInspector");
    if ([web_view respondsToSelector:fallback_selector]) {
      [web_view performSelector:fallback_selector];
      return;
    }
    result = -1;
  });
  return result;
}

int32_t wox_darwin_window_webview_navigation_state(WoxDarwinWindow *window, char **url, int32_t *can_go_back, int32_t *can_go_forward) {
  if (window == NULL || url == NULL || can_go_back == NULL || can_go_forward == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    *url = NULL;
    *can_go_back = 0;
    *can_go_forward = 0;
    if (window->closed || window->active_web_view == nil) {
      result = -1;
      return;
    }
    NSString *value = window->active_web_view.URL.absoluteString ?: @"";
    *url = strdup(value.UTF8String);
    *can_go_back = window->active_web_view.canGoBack ? 1 : 0;
    *can_go_forward = window->active_web_view.canGoForward ? 1 : 0;
  });
  return result;
}

int32_t wox_darwin_window_hide_webview(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    clear_active_web_view(window, true);
  });
  return result;
}

int32_t wox_darwin_window_reset_webview(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    clear_active_web_view(window, true);
    for (WKWebView *web_view in [window->web_view_cache allValues]) {
      [web_view stopLoading];
      [web_view removeFromSuperview];
    }
    [window->web_view_cache removeAllObjects];
    [window->web_view_signatures removeAllObjects];
    [window->web_view_content_keys removeAllObjects];
  });
  return result;
}

// Release only an inactive cache entry; another page may now own the preview surface.
int32_t wox_darwin_window_evict_webview(WoxDarwinWindow *window, const char *cache_key) {
  if (window == NULL || cache_key == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    NSString *key = web_view_string(cache_key);
    WKWebView *web_view = [window->web_view_cache objectForKey:key];
    if (web_view != nil && web_view == window->active_web_view) {
      result = -1;
      return;
    }
    [web_view stopLoading];
    [web_view removeFromSuperview];
    [window->web_view_cache removeObjectForKey:key];
    [window->web_view_signatures removeObjectForKey:key];
    [window->web_view_content_keys removeObjectForKey:key];
  });
  return result;
}

int32_t wox_darwin_window_focus_webview(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || window->active_web_view == nil) {
      result = -1;
      return;
    }
    window->reserve_host_escape = true;
    inject_darwin_webview_host_state(window, window->active_web_view);
    [window->window makeFirstResponder:window->active_web_view];
  });
  return result;
}

int32_t wox_darwin_window_set_webview_action_hotkey(WoxDarwinWindow *window, const char *js, const char *key, uint8_t modifiers) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    [window->action_hotkey_js release];
    window->action_hotkey_js = js != NULL ? [[NSString alloc] initWithUTF8String:js] : nil;
    if (key != NULL) {
      strncpy(window->action_hotkey_key, key, sizeof(window->action_hotkey_key) - 1);
      window->action_hotkey_key[sizeof(window->action_hotkey_key) - 1] = '\0';
    } else {
      window->action_hotkey_key[0] = '\0';
    }
    window->action_hotkey_modifiers = modifiers;
    if (window->active_web_view != nil) {
      inject_darwin_webview_host_state(window, window->active_web_view);
    }
  });
  return result;
}

// WebKit suppresses buttonless motion in non-key windows. A native dragged
// motion reaches its normal DOM hit testing without activating the window.
// No press is sent: DOM buttons still reflects the real pressed-button mask,
// and WebCore's drag/selection state remains untouched. Route directly to the
// responder so its tracking observer cannot discard a host-generated leave.
static void forward_web_view_hover(WKWebView *web_view, NSEvent *event, bool leave) {
  NSPoint location = leave ? [web_view convertPoint:NSMakePoint(-1, -1) toView:nil] : event.locationInWindow;
  NSEvent *motion = [NSEvent mouseEventWithType:NSEventTypeLeftMouseDragged
                                    location:location
                               modifierFlags:event.modifierFlags
                                   timestamp:event.timestamp
                                windowNumber:web_view.window.windowNumber
                                     context:nil
                                 eventNumber:0
                                  clickCount:0
                                    pressure:0];
  [web_view mouseDragged:motion];
}

int32_t wox_darwin_window_forward_embedded_surface_pointer(WoxDarwinWindow *window, uint8_t kind) {
  if (window == NULL || window->closed || window->active_web_view == nil || window->forwarding_embedded_pointer) {
    return -1;
  }
  if (kind == WOX_POINTER_LEAVE) {
    bool was_over_web_view = window->pointer_over_web_view;
    window->pointer_over_web_view = false;
    NSEvent *current = window->dispatching_pointer_event;
    if (was_over_web_view && current != nil) {
      window->forwarding_embedded_pointer = true;
      forward_web_view_hover(window->active_web_view, current, true);
      window->forwarding_embedded_pointer = false;
    }
    apply_darwin_pointer_cursor(window);
    return 0;
  }
  window->pointer_over_web_view = true;
  NSEvent *event = window->dispatching_pointer_event;
  // A draggable HTML surface defers the press until the matching release.
  // Replay the retained press instead of treating the current release as a press.
  if (kind == WOX_POINTER_DOWN && event.type == NSEventTypeLeftMouseUp) {
    event = window->primary_mouse_down_event;
  }
  if (event == nil) {
    return -1;
  }
  NSView *superview = window->active_web_view.superview;
  if (superview == nil) {
    return -1;
  }
  NSPoint point_in_superview = [superview convertPoint:event.locationInWindow fromView:nil];
  NSView *target = [window->active_web_view hitTest:point_in_superview];
  if (target == nil) {
    return -1;
  }
  // WebKit can bubble an unhandled event back to WoxRenderView. Suppress that callback while
  // delivering the current event so it cannot synchronously reenter this forwarding path.
  window->forwarding_embedded_pointer = true;
  int32_t result = 0;
  switch (event.type) {
  case NSEventTypeLeftMouseDown:
    [window->window makeFirstResponder:window->active_web_view];
    [target mouseDown:event];
    break;
  case NSEventTypeRightMouseDown:
    [window->window makeFirstResponder:window->active_web_view];
    [target rightMouseDown:event];
    break;
  case NSEventTypeOtherMouseDown:
    [window->window makeFirstResponder:window->active_web_view];
    [target otherMouseDown:event];
    break;
  case NSEventTypeLeftMouseUp:
    [target mouseUp:event];
    break;
  case NSEventTypeRightMouseUp:
    [target rightMouseUp:event];
    break;
  case NSEventTypeOtherMouseUp:
    [target otherMouseUp:event];
    break;
  case NSEventTypeScrollWheel:
    [target scrollWheel:event];
    break;
  case NSEventTypeMouseMoved:
  case NSEventTypeMouseEntered:
  case NSEventTypeMouseExited:
    forward_web_view_hover(window->active_web_view, event, false);
    break;
  case NSEventTypeLeftMouseDragged:
    [target mouseDragged:event];
    break;
  case NSEventTypeRightMouseDragged:
    [target rightMouseDragged:event];
    break;
  case NSEventTypeOtherMouseDragged:
    [target otherMouseDragged:event];
    break;
  default:
    result = -1;
    break;
  }
  window->forwarding_embedded_pointer = false;
  apply_darwin_pointer_cursor(window);
  return result;
}

int32_t wox_darwin_window_invalidate(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    schedule_render(window);
  });
  return result;
}

static CVReturn darwin_display_link_tick(CVDisplayLinkRef display_link, const CVTimeStamp *now, const CVTimeStamp *output, CVOptionFlags flags, CVOptionFlags *flags_out, void *context) {
  (void)display_link;
  (void)now;
  (void)output;
  (void)flags;
  (void)flags_out;
  WoxDarwinWindow *window = context;
  dispatch_async(dispatch_get_main_queue(), ^{
    if (window == NULL || window->closed || !window->visible || !window->animation_frame_pending) {
      return;
    }
    window->animation_frame_pending = false;
    schedule_render(window);
  });
  return kCVReturnSuccess;
}

// darwin_window_display_id reads the NSScreenNumber for the window's current display.
static CGDirectDisplayID darwin_window_display_id(WoxDarwinWindow *window) {
  if (window == NULL || window->window == nil) {
    return kCGNullDirectDisplay;
  }
  NSScreen *screen = window->window.screen ?: [NSScreen mainScreen];
  NSNumber *screen_number = [screen.deviceDescription objectForKey:@"NSScreenNumber"];
  if (screen_number == nil) {
    return kCGNullDirectDisplay;
  }
  return (CGDirectDisplayID)screen_number.unsignedIntValue;
}

// bind_darwin_display_link pins CVDisplayLink to the window's current display so mixed-refresh layouts stay in sync.
static void bind_darwin_display_link(WoxDarwinWindow *window) {
  if (window == NULL || window->display_link == NULL) {
    return;
  }
  CGDirectDisplayID display_id = darwin_window_display_id(window);
  if (display_id == kCGNullDirectDisplay || display_id == window->display_link_display) {
    return;
  }
  if (CVDisplayLinkSetCurrentCGDisplay(window->display_link, display_id) == kCVReturnSuccess) {
    window->display_link_display = display_id;
  }
}

static void stop_darwin_display_link(WoxDarwinWindow *window) {
  if (window == NULL || window->display_link == NULL) {
    return;
  }
  CVDisplayLinkStop(window->display_link);
  CVDisplayLinkRelease(window->display_link);
  window->display_link = NULL;
  window->display_link_display = kCGNullDirectDisplay;
  window->animation_frame_pending = false;
}

int32_t wox_darwin_window_request_animation_frame(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || !window->visible) {
      result = -1;
      return;
    }
    window->animation_frame_pending = true;
    if (window->display_link != NULL) {
      bind_darwin_display_link(window);
      return;
    }
    if (CVDisplayLinkCreateWithActiveCGDisplays(&window->display_link) != kCVReturnSuccess) {
      window->display_link = NULL;
      result = -1;
      return;
    }
    window->display_link_display = kCGNullDirectDisplay;
    bind_darwin_display_link(window);
    CVDisplayLinkSetOutputCallback(window->display_link, darwin_display_link_tick, window);
    if (CVDisplayLinkStart(window->display_link) != kCVReturnSuccess) {
      stop_darwin_display_link(window);
      result = -1;
    }
  });
  return result;
}

int32_t wox_darwin_window_stop_animation_frames(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  run_on_main_sync(^{
    stop_darwin_display_link(window);
  });
  return 0;
}

// wox_darwin_window_set_text_input_state updates AppKit's candidate position on its owning thread.
int32_t wox_darwin_window_set_text_input_state(WoxDarwinWindow *window, int32_t enabled, float x, float y, float width, float height) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    wox_darwin_note_main_phase("set_text_input_state");
    if (window->closed) {
      result = -1;
      return;
    }
    bool next_enabled = enabled != 0;
    NSRect next_rect = NSMakeRect(x, y, fmaxf(width, 1.0f), fmaxf(height, 1.0f));
    bool enabled_changed = window->input_enabled != next_enabled;
    bool rect_changed = !NSEqualRects(window->input_cursor_rect, next_rect);
    window->input_enabled = next_enabled;
    window->input_cursor_rect = next_rect;

    BOOL has_marked_text = [window->view hasMarkedText];
    if (!window->input_enabled) {
      if (enabled_changed || has_marked_text) {
        [window->view unmarkText];
      }
    } else if (window->window.isKeyWindow && window->window.firstResponder != window->view) {
      [window->window makeFirstResponder:window->view];
    }
    // The pre-show draw can toggle input before the window becomes key. Store
    // the caret above, but only refresh AppKit for active input or composition.
    bool active_input_changed = enabled_changed && window->visible && window->window.isKeyWindow;
    if (active_input_changed || (has_marked_text && (enabled_changed || rect_changed))) {
      [[window->view inputContext] invalidateCharacterCoordinates];
    }
  });
  return result;
}

int32_t wox_darwin_window_set_pointer_cursor(WoxDarwinWindow *window, uint8_t cursor) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    if (window->pointer_cursor != cursor) {
      window->pointer_cursor = cursor;
      apply_darwin_pointer_cursor(window);
    } else if (darwin_window_is_topmost_at_pointer(window) || window->primary_mouse_down_event != nil) {
      // Restore a cursor overridden by native mouse handling without rebuilding unchanged cursor rectangles.
      [resolved_darwin_pointer_cursor(window) set];
    }
  });
  return result;
}

static NSString *accessibility_role(const char *role) {
  NSString *value = role != NULL ? [NSString stringWithUTF8String:role] : @"";
  if ([value isEqualToString:@"window"] || [value isEqualToString:@"dialog"]) return NSAccessibilityGroupRole;
  if ([value isEqualToString:@"text"] || [value isEqualToString:@"heading"]) return NSAccessibilityStaticTextRole;
  if ([value isEqualToString:@"button"]) return NSAccessibilityButtonRole;
  if ([value isEqualToString:@"text_field"]) return NSAccessibilityTextFieldRole;
  if ([value isEqualToString:@"checkbox"]) return NSAccessibilityCheckBoxRole;
  if ([value isEqualToString:@"radio_button"]) return NSAccessibilityRadioButtonRole;
  if ([value isEqualToString:@"list"]) return NSAccessibilityListRole;
  if ([value isEqualToString:@"list_item"]) return NSAccessibilityRowRole;
  if ([value isEqualToString:@"image"]) return NSAccessibilityImageRole;
  if ([value isEqualToString:@"progress_bar"]) return NSAccessibilityProgressIndicatorRole;
  if ([value isEqualToString:@"slider"]) return NSAccessibilitySliderRole;
  if ([value isEqualToString:@"link"]) return NSAccessibilityLinkRole;
  if ([value isEqualToString:@"menu"]) return NSAccessibilityMenuRole;
  if ([value isEqualToString:@"menu_item"]) return NSAccessibilityMenuItemRole;
  return NSAccessibilityGroupRole;
}

int32_t wox_darwin_accessibility_begin(WoxDarwinWindow *window, uint64_t generation) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    [window->accessibility_elements release];
    [window->accessibility_child_ids release];
    [window->accessibility_roots release];
    window->accessibility_elements = [[NSMutableDictionary alloc] init];
    window->accessibility_child_ids = [[NSMutableDictionary alloc] init];
    window->accessibility_roots = [[NSMutableArray alloc] init];
    window->accessibility_generation = generation;
  });
  return result;
}

int32_t wox_darwin_accessibility_add_node(WoxDarwinWindow *window, uint64_t id, uint64_t parent_id, const uint64_t *children, int32_t child_count, const char *automation_id, const char *role, const char *label, const char *description, const char *value, float x, float y, float width, float height, uint32_t state_flags, uint32_t action_flags, int32_t live_region) {
  if (window == NULL || id == 0 || child_count < 0) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || window->accessibility_elements == nil) {
      result = -1;
      return;
    }
    NSString *native_label = label != NULL ? [NSString stringWithUTF8String:label] : @"";
    NSRect local = NSMakeRect(x, y, fmaxf(width, 0.0f), fmaxf(height, 0.0f));
    NSRect window_rect = [window->view convertRect:local toView:nil];
    NSRect screen_rect = [window->window convertRectToScreen:window_rect];
    WoxAccessibilityElement *element = [[WoxAccessibilityElement alloc] init];
    element->_owner = window;
    element->_node_id = id;
    element->_action_flags = action_flags;
    element->_configuring = YES;
    NSString *identifier = automation_id != NULL ? [NSString stringWithUTF8String:automation_id] : @"";
    NSString *help = description != NULL ? [NSString stringWithUTF8String:description] : @"";
    NSString *native_value = value != NULL ? [NSString stringWithUTF8String:value] : @"";
    [element setAccessibilityRole:accessibility_role(role)];
    [element setAccessibilityFrame:screen_rect];
    [element setAccessibilityLabel:native_label];
    [element setAccessibilityParent:window->view];
    [element setAccessibilityIdentifier:identifier];
    [element setAccessibilityHelp:help];
    [element setAccessibilityEnabled:(state_flags & WOX_ACCESSIBILITY_STATE_ENABLED) != 0];
    [element setAccessibilityFocused:(state_flags & WOX_ACCESSIBILITY_STATE_FOCUSED) != 0];
    [element setAccessibilitySelected:(state_flags & WOX_ACCESSIBILITY_STATE_SELECTED) != 0];
    [element setAccessibilityExpanded:(state_flags & WOX_ACCESSIBILITY_STATE_EXPANDED) != 0];
    if ([accessibility_role(role) isEqualToString:NSAccessibilityCheckBoxRole] || [accessibility_role(role) isEqualToString:NSAccessibilityRadioButtonRole]) {
      [element setAccessibilityValue:@((state_flags & WOX_ACCESSIBILITY_STATE_CHECKED) != 0)];
    } else {
      [element setAccessibilityValue:(state_flags & WOX_ACCESSIBILITY_STATE_PROTECTED) != 0 ? @"" : native_value];
    }
    [element setAccessibilityHidden:(state_flags & WOX_ACCESSIBILITY_STATE_HIDDEN) != 0];
    element->_configuring = NO;
    NSNumber *node_key = @(id);
    [window->accessibility_elements setObject:element forKey:node_key];
    [element release];

    NSMutableArray *child_ids = [NSMutableArray arrayWithCapacity:(NSUInteger)child_count];
    for (int32_t index = 0; index < child_count; index++) {
      [child_ids addObject:@(children[index])];
    }
    [window->accessibility_child_ids setObject:child_ids forKey:node_key];
    if (parent_id == 0) {
      [window->accessibility_roots addObject:node_key];
    }
    (void)live_region;
  });
  return result;
}

int32_t wox_darwin_accessibility_end(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed || window->accessibility_elements == nil) {
      result = -1;
      return;
    }
    for (NSNumber *node_key in window->accessibility_elements) {
      WoxAccessibilityElement *element = [window->accessibility_elements objectForKey:node_key];
      NSArray *child_ids = [window->accessibility_child_ids objectForKey:node_key] ?: @[];
      NSMutableArray *children = [NSMutableArray arrayWithCapacity:child_ids.count];
      for (NSNumber *child_id in child_ids) {
        WoxAccessibilityElement *child = [window->accessibility_elements objectForKey:child_id];
        if (child != nil) {
          [child setAccessibilityParent:element];
          [children addObject:child];
        }
      }
      [element setAccessibilityChildren:children];
    }
    NSMutableArray *roots = [NSMutableArray arrayWithCapacity:window->accessibility_roots.count];
    for (NSNumber *root_id in window->accessibility_roots) {
      WoxAccessibilityElement *root = [window->accessibility_elements objectForKey:root_id];
      if (root != nil) {
        [root setAccessibilityParent:window->view];
        [roots addObject:root];
      }
    }
    [window->view setWoxAccessibilityChildren:roots];
    NSAccessibilityPostNotification(window->view, NSAccessibilityLayoutChangedNotification);
  });
  return result;
}

static NSFont *wox_font(const char *font_family, CGFloat size, uint8_t font_weight, uint8_t italic) {
  NSFontWeight weight = NSFontWeightRegular;
  if (font_weight == WOX_FONT_WEIGHT_MEDIUM) {
    weight = NSFontWeightMedium;
  } else if (font_weight == WOX_FONT_WEIGHT_SEMIBOLD) {
    weight = NSFontWeightSemibold;
  }
  NSFont *font = nil;
  if (font_family != NULL && font_family[0] != '\0') {
    NSString *family = [NSString stringWithUTF8String:font_family];
    if (family != nil) {
      NSFontDescriptor *descriptor = [NSFontDescriptor fontDescriptorWithFontAttributes:@{
        NSFontFamilyAttribute: family,
        NSFontTraitsAttribute: @{NSFontWeightTrait: @(weight)},
      }];
      font = [NSFont fontWithDescriptor:descriptor size:size];
    }
  }
  if (font == nil) {
    font = [NSFont systemFontOfSize:size weight:weight];
  }
  if (italic == 1) {
    NSFont *converted = [[NSFontManager sharedFontManager] convertFont:font toHaveTrait:NSItalicFontMask];
    if (converted != nil) {
      font = converted;
    }
  }
  return font;
}

// Ag中あ한. CoreText falls Han, Kana, and Hangul back to different faces, and the
// line box has to cover every one of them or the baseline moves as scripts change.
static const unichar kDarwinStableScriptSample[] = {'A', 'g', 0x4E2D, 0x3042, 0xD55C};
static const NSUInteger kDarwinStableScriptSampleLength = 5;

enum { kDarwinStableLineBoxes = 24 };

typedef struct {
  char family[96];
  float size;
  uint8_t weight;
  uint8_t italic;
  float ascent;
  float descent;
  float leading;
  bool occupied;
} DarwinStableLineBox;

static DarwinStableLineBox darwin_stable_line_boxes[kDarwinStableLineBoxes];
static int darwin_stable_line_box_cursor = 0;
static pthread_mutex_t darwin_stable_line_box_mutex = PTHREAD_MUTEX_INITIALIZER;

static bool darwin_line_box_matches(const DarwinStableLineBox *slot, const char *family, float size, uint8_t weight, uint8_t italic) {
  if (!slot->occupied || slot->size != size || slot->weight != weight || slot->italic != italic) {
    return false;
  }
  return strcmp(slot->family, family == NULL ? "" : family) == 0;
}

// darwin_expand_line_metrics raises a line to the box of Ag中あ한 in this font.
// Typographic bounds follow the fallback face, so a Han, Kana, or Hangul run
// otherwise moves the baseline relative to Latin.
static void darwin_expand_line_metrics(NSFont *font, const char *font_family, float font_size, uint8_t font_weight, uint8_t italic, CGFloat *ascent, CGFloat *descent, CGFloat *leading) {
  if (font == nil || ascent == NULL || descent == NULL || leading == NULL) {
    return;
  }
  pthread_mutex_lock(&darwin_stable_line_box_mutex);
  CGFloat ref_ascent = 0;
  CGFloat ref_descent = 0;
  CGFloat ref_leading = 0;
  bool found = false;
  for (int index = 0; index < kDarwinStableLineBoxes; index++) {
    if (darwin_line_box_matches(&darwin_stable_line_boxes[index], font_family, font_size, font_weight, italic)) {
      ref_ascent = darwin_stable_line_boxes[index].ascent;
      ref_descent = darwin_stable_line_boxes[index].descent;
      ref_leading = darwin_stable_line_boxes[index].leading;
      found = true;
      break;
    }
  }
  if (!found) {
    NSString *sample = [NSString stringWithCharacters:kDarwinStableScriptSample length:kDarwinStableScriptSampleLength];
    NSAttributedString *attributed = [[NSAttributedString alloc] initWithString:sample attributes:@{(id)kCTFontAttributeName : font}];
    CTLineRef line = CTLineCreateWithAttributedString((CFAttributedStringRef)attributed);
    if (line != NULL) {
      CTLineGetTypographicBounds(line, &ref_ascent, &ref_descent, &ref_leading);
      CFRelease(line);
      DarwinStableLineBox *slot = &darwin_stable_line_boxes[darwin_stable_line_box_cursor % kDarwinStableLineBoxes];
      darwin_stable_line_box_cursor++;
      const char *family = font_family == NULL ? "" : font_family;
      snprintf(slot->family, sizeof(slot->family), "%s", family);
      slot->size = font_size;
      slot->weight = font_weight;
      slot->italic = italic;
      slot->ascent = (float)ref_ascent;
      slot->descent = (float)ref_descent;
      slot->leading = (float)ref_leading;
      slot->occupied = true;
    }
    [attributed release];
  }
  pthread_mutex_unlock(&darwin_stable_line_box_mutex);
  if (*ascent < ref_ascent) {
    *ascent = ref_ascent;
  }
  if (*descent < ref_descent) {
    *descent = ref_descent;
  }
  if (*leading < ref_leading) {
    *leading = ref_leading;
  }
}

// wox_darwin_window_measure_text returns logical CoreText metrics for the configured UI font.
int32_t wox_darwin_window_measure_text(WoxDarwinWindow *window, const char *text, const char *font_family, float font_size, uint8_t font_weight, uint8_t italic, float *width, float *height, float *baseline, float *carets, int32_t caret_count) {
  if (window == NULL || text == NULL || width == NULL || height == NULL || baseline == NULL || font_size <= 0.0f || font_weight >= WOX_FONT_WEIGHT_COUNT || italic > 1) {
    return -1;
  }
  __block int32_t result = 0;
  dispatch_block_t measure = ^{
    *width = 0.0f;
    *height = 0.0f;
    *baseline = 0.0f;
    if (window->closed || text[0] == '\0') {
      result = window->closed ? -1 : 0;
      return;
    }
    NSString *string = [[NSString alloc] initWithUTF8String:text];
    if (string == nil) {
      result = -1;
      return;
    }
    NSFont *font = wox_font(font_family, font_size, font_weight, italic);
    NSAttributedString *attributed = [[NSAttributedString alloc] initWithString:string attributes:@{(id)kCTFontAttributeName : font}];
    CTLineRef line = CTLineCreateWithAttributedString((CFAttributedStringRef)attributed);
    CGFloat ascent = 0.0;
    CGFloat descent = 0.0;
    CGFloat leading = 0.0;
    double measured_width = CTLineGetTypographicBounds(line, &ascent, &descent, &leading);
    darwin_expand_line_metrics(font, font_family, font_size, font_weight, italic, &ascent, &descent, &leading);
    *width = (float)measured_width;
    *height = (float)(ascent + descent + leading);
    *baseline = (float)ascent;
    // Core Text indexes UTF-16 while callers address Unicode scalars.
    NSUInteger index = 0;
    for (int32_t i = 0; i < caret_count && index < string.length; i++) {
      carets[i] = (float)CTLineGetOffsetForStringIndex(line, index, NULL);
      index += CFStringIsSurrogateHighCharacter([string characterAtIndex:index]) ? 2 : 1;
    }
    CFRelease(line);
    [attributed release];
    [string release];
  };
  // A private bitmap has no AppKit window and owns its Core Text state.
  if (window->offscreen) measure();
  else run_on_main_sync(measure);
  return result;
}

int32_t wox_darwin_window_close(WoxDarwinWindow *window) {
  if (window == NULL) {
    return -1;
  }
  run_on_main_sync(^{
    if (window->closed) {
      return;
    }
    uintptr_t context = window->context;
    uint64_t epoch = window->epoch;
    bool was_active = window->active;
    window->closed = true;
    window->visible = false;
    window->active = false;
    // Focus callbacks and WebView teardown can change visible content before close.
    wox_darwin_conceal_window(window->window);
    stop_darwin_display_link(window);
    if (wox_darwin_pending_focus_panel == window) {
      wox_darwin_pending_focus_panel = NULL;
    }
    window->screenshot_focus_reclaim_until_ns = 0;
    window->context = 0;
    clear_previous_active_app(window);
    if (was_active && context != 0) {
      woxGoDarwinFocus(context, epoch, 0);
    }

    window->view->_owner = NULL;
    window->delegate->_owner = NULL;
    clear_active_web_view(window, true);
    [window->primary_mouse_down_event release];
    window->primary_mouse_down_event = nil;
    [window->web_view_toolbar release];
    window->web_view_toolbar = nil;
    [window->web_view_cache removeAllObjects];
    [window->web_view_signatures removeAllObjects];
    [window->web_view_content_keys removeAllObjects];
    [window->web_view_cache release];
    [window->web_view_signatures release];
    [window->web_view_content_keys release];
    [window->action_hotkey_js release];
    window->action_hotkey_js = nil;
    [window->accessibility_elements release];
    [window->accessibility_child_ids release];
    [window->accessibility_roots release];
    window->web_view_cache = nil;
    window->web_view_signatures = nil;
    window->web_view_content_keys = nil;
    window->accessibility_elements = nil;
    window->accessibility_child_ids = nil;
    window->accessibility_roots = nil;
    [window->view setWoxAccessibilityChildren:@[]];
    window->window.delegate = nil;
    // Screenshot and other fullscreen surfaces must be unmapped before close.
    // Close orders the window out; doing that while the IOSurfaces are still
    // attached leaves their pages in the process footprint after destroy.
    release_presented_surfaces(window);
    [window->window close];
    destroy_renderer(window->renderer);
    destroy_renderer(window->overlay_renderer);
    window->renderer = NULL;
    window->overlay_renderer = NULL;
    // The AppKit run loop is wrapped by one process-lifetime autorelease pool. Closed
    // management windows must release their owned objects here or every reopen keeps a
    // complete NSWindow hierarchy alive until the application exits.
    [window->delegate release];
    [window->view release];
    [window->window release];
    window->delegate = nil;
    window->view = nil;
    window->window = nil;

    if (wox_open_window_count > 0) {
      wox_open_window_count--;
    }
    if (window->application_window) {
      if (!window->topmost && wox_unpinned_application_window_count > 0) {
        wox_unpinned_application_window_count--;
      }
      update_darwin_activation_policy();
    }
    if (wox_open_window_count == 0 && !wox_task_owned_loop) {
      stop_darwin_application();
    }
    // ponytail: retain the small closed handle as a tombstone; add reference-counted destruction only if windows are created repeatedly.
  });
  return 0;
}

int32_t wox_darwin_should_wait_accessory_deactivation(void) {
  return ![NSThread isMainThread] && wox_darwin_accessory_deactivation_pending_now() ? 1 : 0;
}

void *wox_darwin_autorelease_pool_push(void) {
  return [[NSAutoreleasePool alloc] init];
}

void wox_darwin_autorelease_pool_pop(void *pool) {
  [(NSAutoreleasePool *)pool drain];
}

// A rotating surface can lag several submissions. Combine only touching
// footprints so independently moving elements don't repaint the gap between them.
static void add_darwin_damage(WoxDarwinDamageRecord *damage, CGRect rect) {
  for (int i = 0; i < damage->count;) {
    if (!CGRectIntersectsRect(damage->rects[i], rect)) {
      i++;
      continue;
    }
    rect = CGRectUnion(rect, damage->rects[i]);
    damage->rects[i] = damage->rects[--damage->count];
    i = 0;
  }
  if (damage->count == WOX_DARWIN_MAX_REGIONS) {
    for (int i = 0; i < damage->count; i++) rect = CGRectUnion(rect, damage->rects[i]);
    damage->count = 0;
  }
  damage->rects[damage->count++] = rect;
}

// Record just the current submission. Repairs of an older surface must
// never feed its accumulated damage back into the history.
static void clear_darwin_frame(WoxDarwinRenderer *renderer, CGContextRef context, uint64_t frame_sequence, uint64_t content_sequence,
                               float logical_width, float logical_height, float damage_x, float damage_y, float damage_width, float damage_height,
                               uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha, WoxDarwinRegions *regions) {
  WoxDarwinDamageRecord requested = {.sequence = frame_sequence};
  // A caller may supply an empty output buffer solely to observe the normal
  // single-rectangle path. Do not change how it repairs an older surface.
  bool separate_regions = regions != NULL && (regions->unchanged || regions->count > 0);
  if (regions != NULL && regions->unchanged) {
    requested.unchanged = true;
  } else if (regions != NULL && regions->count > 0 && regions->count <= WOX_DARWIN_MAX_REGIONS) {
    for (int i = 0; i < regions->count; i++) {
      WoxDarwinRegion r = regions->rects[i];
      requested.rects[requested.count++] = CGRectMake(r.x, r.y, r.width, r.height);
    }
  } else if (damage_width > 0 && damage_height > 0) {
    requested.rects[requested.count++] = CGRectMake(damage_x, damage_y, damage_width, damage_height);
  }
  WoxDarwinDamageRecord effective = requested;
  if (content_sequence == 0 || content_sequence >= frame_sequence || frame_sequence - content_sequence > 64) {
    effective.count = 0;
    effective.unchanged = false;
  } else if (effective.count > 0 || effective.unchanged) {
    for (uint64_t sequence = content_sequence + 1; sequence < frame_sequence; sequence++) {
      const WoxDarwinDamageRecord *record = &renderer->damage_history[sequence % 64];
      if (record->sequence != sequence || (record->count == 0 && !record->unchanged)) {
        effective.count = 0;
        effective.unchanged = false;
        break;
      }
      for (int i = 0; i < record->count; i++) {
        if (separate_regions) add_darwin_damage(&effective, record->rects[i]);
        else effective.rects[0] = CGRectUnion(effective.rects[0], record->rects[i]);
      }
    }
  }
  effective.unchanged = effective.unchanged && effective.count == 0;
  bool effective_full = effective.count == 0 && !effective.unchanged;
  // Align in physical pixels before clipping. Also report the actual repair
  // area to the encoder, including damage missed by this particular surface.
  if (regions != NULL) {
    regions->count = effective.count;
    regions->unchanged = effective.unchanged;
  }
  renderer->frame_damage = requested;
  renderer->damage_clip_active = false;
  renderer->pending_highlights = nil;
  if (effective.unchanged) return;
  for (int i = 0; i < effective.count; i++) {
    CGRect device = CGRectIntegral(CGContextConvertRectToDeviceSpace(context, effective.rects[i]));
    CGRect r = CGContextConvertRectToUserSpace(context, device);
    effective.rects[i] = r;
    if (regions != NULL) regions->rects[i] = (WoxDarwinRegion){r.origin.x, r.origin.y, r.size.width, r.size.height};
  }
  // The Go buffer expires at return. Carry a snapshot of these pixel-aligned
  // logical clips with this submission through the main-thread queue.
  if (regions != NULL && regions->highlight_alpha != 0) {
    renderer->pending_highlights = [NSData dataWithBytes:regions length:sizeof(*regions)];
  }

  // On M3, the first Metal render pass reserves about 200 MB of driver memory; drawing the same IOSurface on the CPU avoids that fixed visible-state cost.
  CGContextSetBlendMode(context, kCGBlendModeCopy);
  CGContextSetRGBFillColor(context, red / 255.0, green / 255.0, blue / 255.0, alpha / 255.0);
  if (effective_full) {
    CGContextFillRect(context, CGRectMake(0.0, 0.0, logical_width, logical_height));
  } else {
    CGContextSaveGState(context);
    if (effective.count == 1) {
      CGContextClipToRect(context, effective.rects[0]);
      CGContextFillRect(context, effective.rects[0]);
    } else {
      CGContextClipToRects(context, effective.rects, effective.count);
      CGContextFillRects(context, effective.rects, effective.count);
    }
  }
  CGContextSetBlendMode(context, kCGBlendModeNormal);
  CGContextSetShouldAntialias(context, true);
  CGContextSetInterpolationQuality(context, kCGInterpolationHigh);

  renderer->damage_clip_active = !effective_full;
}

static int32_t begin_darwin_renderer_frame(WoxDarwinWindow *window, WoxDarwinRenderer *renderer, uint64_t frame_id, float logical_width, float logical_height, float scale, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha, WoxDarwinRegions *regions) {
  if (window == NULL || window->closed || renderer == NULL || logical_width <= 0.0f || logical_height <= 0.0f || scale <= 0.0f) {
    return -1;
  }
  // A queued frame can reach the renderer after AppKit hides on blur without crossing Go's hide
  // path. Skip it so it cannot recreate the IOSurface pool behind an invisible window.
  if (!window->visible) {
    return WOX_DARWIN_FRAME_SKIPPED;
  }
  if (renderer->frame_open) {
    return -1;
  }

  NSUInteger pixel_width = (NSUInteger)ceilf(logical_width * scale);
  NSUInteger pixel_height = (NSUInteger)ceilf(logical_height * scale);
  if (pixel_width == 0 || pixel_height == 0 || pixel_width > 16384 || pixel_height > 16384) {
    return -1;
  }
  WoxDarwinSurface *surface = acquire_render_surface(renderer, pixel_width, pixel_height);
  if (surface == nil) {
    // WindowServer can keep every previous buffer in use until the layer changes.
    // After the initial retries, submit one independent bitmap without writing
    // to those buffers or growing the pool. Keep backpressure on queued frames.
    const uint64_t bitmap_delay_ns = 32ULL * 1000000ULL;
    if (renderer->surface_busy_since_ns == 0 ||
        wox_darwin_monotonic_ns() - renderer->surface_busy_since_ns < bitmap_delay_ns ||
        atomic_load(&renderer->bitmap_pending)) {
      return WOX_DARWIN_FRAME_SURFACE_BUSY;
    }
    renderer->surface_busy_since_ns = 0;
  } else if (IOSurfaceLock(surface->io_surface, 0, NULL) != kIOReturnSuccess) {
    [surface release];
    return -1;
  }

  CGColorSpaceRef color_space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
  if (color_space == NULL) {
    if (surface != nil) IOSurfaceUnlock(surface->io_surface, 0, NULL);
    [surface release];
    return -1;
  }
  CGContextRef context = CGBitmapContextCreate(
      surface != nil ? IOSurfaceGetBaseAddress(surface->io_surface) : NULL,
      pixel_width,
      pixel_height,
      8,
      surface != nil ? IOSurfaceGetBytesPerRow(surface->io_surface) : pixel_width * 4,
      color_space,
      kCGImageAlphaPremultipliedFirst | kCGBitmapByteOrder32Little);
  CGColorSpaceRelease(color_space);
  if (context == NULL) {
    if (surface != nil) IOSurfaceUnlock(surface->io_surface, 0, NULL);
    [surface release];
    return -1;
  }

  CGContextTranslateCTM(context, 0.0, pixel_height);
  CGContextScaleCTM(context, scale, -scale);
  uint64_t frame_sequence = renderer->submission_sequence + 1;
  clear_darwin_frame(renderer, context, frame_sequence, surface != nil ? surface->content_sequence : 0,
                     logical_width, logical_height, damage_x, damage_y, damage_width, damage_height, red, green, blue, alpha, regions);
  renderer->frame_surface = surface;
  renderer->context = context;
  renderer->viewport_size = CGSizeMake(logical_width, logical_height);
  renderer->scale = scale;
  renderer->frame_id = frame_id;
  renderer->frame_generation = atomic_load_explicit(&window->presentation_generation, memory_order_relaxed);
  renderer->frame_sequence = frame_sequence;
  renderer->pending_back = renderer->pending_front = nil;
  renderer->pending_scene = nil;
  renderer->frame_open = true;
  renderer->clip_active = false;
  renderer->transform_initialized = false;
  renderer->transform_active = false;
  renderer->composite = NULL;
  return 0;
}

int32_t wox_darwin_window_begin_frame(WoxDarwinWindow *window, uint64_t frame_id, float logical_width, float logical_height, float scale, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha, WoxDarwinRegions *regions) {
  if (window == NULL || window->renderer == NULL || window->overlay_renderer == NULL) {
    return -1;
  }
  window->embedded_surface_overlay_active = false;
  window->active_renderer = window->renderer;
  memset(&window->frame_resource_stats, 0, sizeof(window->frame_resource_stats));
  int32_t result = begin_darwin_renderer_frame(window, window->renderer, frame_id, logical_width, logical_height, scale, damage_x, damage_y, damage_width, damage_height, red, green, blue, alpha, regions);
  // A partial repaint can omit the preview even when it is still on screen.
  if (result == 0 && window->renderer->frame_damage.count == 0 && !window->renderer->frame_damage.unchanged && window->cached_large_image != NULL) {
    window->large_image_unused = true;
  }
  return result;
}

// Only matching surfaces can serve as spares. A stale surface can outlive a resize
// even when the pool is already below its normal count limit.
static int32_t trim_renderer_surfaces(WoxDarwinRenderer *renderer, int32_t target) {
  if (renderer == NULL || renderer->render_surfaces.count == 0) return 0;
  if (renderer->frame_open) return target + 1;
  NSUInteger width = (NSUInteger)ceilf(renderer->viewport_size.width * renderer->scale);
  NSUInteger height = (NSUInteger)ceilf(renderer->viewport_size.height * renderer->scale);
  NSUInteger matching = 0;
  for (WoxDarwinSurface *surface in renderer->render_surfaces) {
    if (surface->width == width && surface->height == height) matching++;
  }
  bool retry = false;
  for (NSUInteger i = renderer->render_surfaces.count; i > 0; i--) {
    WoxDarwinSurface *surface = renderer->render_surfaces[i - 1];
    bool current = surface->width == width && surface->height == height;
    if (current && matching <= (NSUInteger)target) continue;
    if (atomic_load_explicit(&surface->presentation_references, memory_order_relaxed) != 0 ||
        IOSurfaceIsInUse(surface->io_surface)) {
      if (!current) retry = true;
      continue;
    }
    [renderer->render_surfaces removeObjectAtIndex:i - 1];
    if (current) matching--;
  }
  return retry ? target + 1 : (int32_t)matching;
}

// Report pressure in either pool to the render worker's bounded idle retry timer.
int32_t wox_darwin_window_trim_render_surfaces(WoxDarwinWindow *window, int32_t max_surfaces) {
  if (window == NULL || window->closed || window->renderer == NULL || max_surfaces < 1) return -1;
  wox_darwin_release_blur_workspace(&window->blur_workspace);
  if (window->large_image_unused) clear_cached_large_image(window);
  int32_t background = trim_renderer_surfaces(window->renderer, max_surfaces);
  int32_t overlay_target = window->embedded_surface_overlay_active ? max_surfaces : 0;
  int32_t overlay = trim_renderer_surfaces(window->overlay_renderer, overlay_target);
  return overlay > overlay_target ? max_surfaces + 1 : MAX(background, overlay);
}

// Quartz rasterizes a rounded path across its bounding box, even for a thin border.
// Keep the original curves at the edges and avoid holding the renderer for the
// entire interior while the next frame is waiting to resize the window.
static void draw_darwin_rounded_path(WoxDarwinRenderer *renderer, CGPathRef path, CGRect bounds, CGFloat radius, CGFloat stroke, uint8_t alpha) {
  CGContextRef context = renderer->context;
  CGPathDrawingMode mode = stroke > 0 ? kCGPathStroke : kCGPathFill;
  CGFloat band = ceil(radius + stroke) + 1;
  CGFloat width = bounds.size.width, height = bounds.size.height;
  // Extra clips only pay off for large shapes with a substantial straight section.
  // Preserve Quartz's original antialiasing for masks, transforms and fractional
  // pixels. Splitting these can change coverage at the seams or at a clip edge.
  CGFloat scale = renderer->scale;
  CGRect pixels = CGRectMake(bounds.origin.x * scale, bounds.origin.y * scale, width * scale, height * scale);
  if (width < 256 || height < 128 || fmin(width, height) < 4 * band || (stroke == 0 && alpha != 255) ||
      renderer->clip_active || renderer->damage_clip_active || renderer->transform_active || renderer->composite != NULL ||
      trunc(scale) != scale || trunc(stroke * scale) != stroke * scale || !CGRectEqualToRect(pixels, CGRectIntegral(pixels))) {
    CGContextAddPath(context, path);
    CGContextDrawPath(context, mode);
    return;
  }

  CGRect middle = CGRectInset(bounds, 0, band);
  CGRect edges[] = {
      CGRectMake(bounds.origin.x, bounds.origin.y, width, band),
      CGRectMake(bounds.origin.x, CGRectGetMaxY(middle), width, band),
      CGRectMake(bounds.origin.x, middle.origin.y, band, middle.size.height),
      CGRectMake(CGRectGetMaxX(bounds) - band, middle.origin.y, band, middle.size.height),
  };
  if (mode == kCGPathFill) {
    CGContextFillRect(context, middle);
  }
  // A combined clip still makes Quartz rasterize the full bounding box.
  int edge_count = mode == kCGPathFill ? 2 : 4;
  for (int i = 0; i < edge_count; i++) {
    CGContextSaveGState(context);
    CGContextClipToRect(context, edges[i]);
    CGContextAddPath(context, path);
    CGContextDrawPath(context, mode);
    CGContextRestoreGState(context);
  }
}

// An opaque native underlay replaces earlier paint at this exact point
// in the raster stream. The active damage and ancestor clips still apply.
int32_t wox_darwin_window_clear_rect(WoxDarwinWindow *window, float x, float y, float width, float height) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) return -1;
  CGContextClearRect(window->active_renderer->context, CGRectMake(x, y, width, height));
  return 0;
}

int32_t wox_darwin_window_fill_rounded_rect(WoxDarwinWindow *window, float x, float y, float width, float height, float radius, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  if (width <= 0.0f || height <= 0.0f) {
    return 0;
  }

  WoxDarwinRenderer *renderer = window->active_renderer;
  if (!darwin_transform_drawable(renderer)) return 0;
  CGFloat clamped_radius = fmaxf(0.0f, fminf(radius, fminf(width, height) / 2.0f));
  CGRect bounds = CGRectMake(x, y, width, height);
  CGPathRef path = CGPathCreateWithRoundedRect(bounds, clamped_radius, clamped_radius, NULL);
  CGContextSetRGBFillColor(renderer->context, red / 255.0, green / 255.0, blue / 255.0, alpha / 255.0);
  draw_darwin_rounded_path(renderer, path, bounds, clamped_radius, 0, alpha);
  CGPathRelease(path);
  return 0;
}

int32_t wox_darwin_window_fill_polygon(WoxDarwinWindow *window, const float *points, int32_t point_count, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  if (points == NULL || point_count < 3) {
    return -1;
  }

  WoxDarwinRenderer *renderer = window->active_renderer;
  if (!darwin_transform_drawable(renderer)) return 0;
  CGContextBeginPath(renderer->context);
  CGContextMoveToPoint(renderer->context, points[0], points[1]);
  for (int32_t index = 1; index < point_count; index++) {
    CGContextAddLineToPoint(renderer->context, points[index * 2], points[index * 2 + 1]);
  }
  CGContextClosePath(renderer->context);
  CGContextSetRGBFillColor(renderer->context, red / 255.0, green / 255.0, blue / 255.0, alpha / 255.0);
  CGContextFillPath(renderer->context);
  return 0;
}

int32_t wox_darwin_window_fill_convex_polygon(WoxDarwinWindow *window, const float *points, int32_t point_count, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (point_count > 16) {
    return -1;
  }
  return wox_darwin_window_fill_polygon(window, points, point_count, red, green, blue, alpha);
}

int32_t wox_darwin_call(uintptr_t context) {
  if (context == 0 || [NSApplication sharedApplication] == nil) {
    return -1;
  }
  if ([NSThread isMainThread]) {
    wox_darwin_note_main_phase("main_call");
    woxGoDarwinCall(context);
    return 0;
  }
  dispatch_sync(dispatch_get_main_queue(), ^{
    wox_darwin_note_main_phase("main_call");
    woxGoDarwinCall(context);
  });
  return 0;
}

// Always enqueue, including script messages already running on the AppKit main thread.
int32_t wox_darwin_post(uintptr_t context) {
  if (context == 0 || [NSApplication sharedApplication] == nil) {
    return -1;
  }
  dispatch_async(dispatch_get_main_queue(), ^{
    wox_darwin_note_main_phase("post_callback");
    woxGoDarwinCall(context);
  });
  return 0;
}

int32_t wox_darwin_window_stroke_rounded_rect(WoxDarwinWindow *window, float x, float y, float width, float height, float radius, float stroke_width, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  if (width <= 0.0f || height <= 0.0f || stroke_width <= 0.0f) {
    return 0;
  }

  WoxDarwinRenderer *renderer = window->active_renderer;
  if (!darwin_transform_drawable(renderer)) return 0;
  CGFloat inset = stroke_width / 2.0f;
  if (width <= stroke_width || height <= stroke_width) {
    return 0;
  }
  CGRect bounds = CGRectMake(x, y, width, height);
  CGRect stroke_rect = CGRectInset(bounds, inset, inset);
  CGFloat stroke_radius = fmaxf(0.0f, fminf(radius - inset, fminf(stroke_rect.size.width, stroke_rect.size.height) / 2.0f));
  CGPathRef path = CGPathCreateWithRoundedRect(stroke_rect, stroke_radius, stroke_radius, NULL);
  CGContextSetRGBStrokeColor(renderer->context, red / 255.0, green / 255.0, blue / 255.0, alpha / 255.0);
  CGContextSetLineWidth(renderer->context, stroke_width);
  draw_darwin_rounded_path(renderer, path, bounds, stroke_radius, stroke_width, alpha);
  CGPathRelease(path);
  return 0;
}

// Paint in display-list order so floating surfaces share normal clipping and stacking.
int32_t wox_darwin_window_floating_material(WoxDarwinWindow *window, float x, float y, float width, float height, float radius, float blur_sigma, float blur_margin, float brightness, float saturation, uint8_t tint_red, uint8_t tint_green, uint8_t tint_blue, uint8_t tint_alpha, uint8_t edge_red, uint8_t edge_green, uint8_t edge_blue, uint8_t edge_alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  WoxDarwinRenderer *renderer = window->active_renderer;
  if (!darwin_transform_drawable(renderer)) return 0;
  if (width <= 0.0f || height <= 0.0f) {
    return 0;
  }
  if (!window->embedded_surface_overlay_active && (blur_sigma > 0.0f || brightness != 1.0f || saturation != 1.0f)) {
    // A failed blur leaves the backdrop intact; the authored tint still paints.
    wox_darwin_blur_material(&window->blur_workspace, renderer->context, renderer->scale, darwin_paint_transform(renderer), CGRectMake(x, y, width, height), radius, blur_sigma, blur_margin, brightness, saturation, tint_red, tint_green, tint_blue);
  }
  if (window->embedded_surface_overlay_active && tint_alpha != 0) {
    tint_alpha = 255;
  }
  if (tint_alpha != 0) {
    wox_darwin_window_fill_rounded_rect(window, x, y, width, height, radius, tint_red, tint_green, tint_blue, tint_alpha);
  }
  if (edge_alpha != 0) {
    return wox_darwin_window_stroke_rounded_rect(window, x, y, width, height, radius, 1.0f, edge_red, edge_green, edge_blue, edge_alpha);
  }
  return 0;
}

// Use a bounded, per-window cache for labels repeated across query snapshots.
// Always resolve the font first so a fallback or font change gets a fresh layout.
static CTLineRef create_draw_line(WoxDarwinWindow *window, NSString *string, NSFont *font, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  uint32_t rgba = ((uint32_t)red << 24) | ((uint32_t)green << 16) | ((uint32_t)blue << 8) | alpha;
  WoxShortLine *slot = NULL;
  if (string.length <= 128) {
    slot = &window->short_lines[string.hash % kShortLineSlots];
    if (slot->line != NULL && slot->color == rgba && [slot->font isEqual:font] && [slot->text isEqualToString:string]) {
      return (CTLineRef)CFRetain(slot->line);
    }
  }
  NSColor *color = [NSColor colorWithSRGBRed:red / 255.0 green:green / 255.0 blue:blue / 255.0 alpha:alpha / 255.0];
  NSDictionary *attributes = [NSDictionary dictionaryWithObjectsAndKeys:
      font, (id)kCTFontAttributeName,
      (id)color.CGColor, (id)kCTForegroundColorAttributeName,
      nil];
  NSAttributedString *attributed = [[NSAttributedString alloc] initWithString:string attributes:attributes];
  CTLineRef line = CTLineCreateWithAttributedString((CFAttributedStringRef)attributed);
  [attributed release];
  if (slot != NULL && line != NULL) {
    release_short_line(slot);
    *slot = (WoxShortLine){[string retain], [font retain], rgba, (CTLineRef)CFRetain(line)};
  }
  return line;
}

int32_t wox_darwin_window_draw_text(WoxDarwinWindow *window, const char *text, const char *font_family, float x, float y, float width, float height, float font_size, uint8_t font_weight, uint8_t italic, uint8_t center_ink, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open || text == NULL) {
    return -1;
  }
  WoxDarwinRenderer *renderer = window->active_renderer;
  if (!darwin_transform_drawable(renderer)) return 0;
  if (text[0] == '\0' || width <= 0.0f || height <= 0.0f || font_size <= 0.0f || !isfinite(width) || !isfinite(height) || !isfinite(font_size)) {
    return 0;
  }

  NSString *string = [[NSString alloc] initWithUTF8String:text];
  if (string == nil) {
    return -1;
  }
  NSFont *font = wox_font(font_family, font_size, font_weight, italic);
  CTLineRef line = create_draw_line(window, string, font, red, green, blue, alpha);
  [string release];
  if (line == NULL) return -1;
  CGFloat ascent = 0.0;
  CGFloat descent = 0.0;
  CGFloat leading = 0.0;
  CTLineGetTypographicBounds(line, &ascent, &descent, &leading);
  darwin_expand_line_metrics(font, font_family, font_size, font_weight, italic, &ascent, &descent, &leading);
  CGContextSaveGState(renderer->context);
  CGContextClipToRect(renderer->context, CGRectMake(x, y, width, height));
  CGContextSetTextMatrix(renderer->context, CGAffineTransformMakeScale(1.0, -1.0));
  CGPoint origin = CGPointMake(x, y + ascent);
  if (center_ink) {
    CGRect ink = CTLineGetBoundsWithOptions(line, kCTLineBoundsUseGlyphPathBounds);
    if (!CGRectIsEmpty(ink)) {
      // Core Text reports glyph paths above the baseline in a y-up coordinate space.
      origin.x = x + width / 2 - CGRectGetMidX(ink);
      origin.y = y + height / 2 + CGRectGetMidY(ink);
    }
  }
  CGContextSetTextPosition(renderer->context, origin.x, origin.y);
  CTLineDraw(line, renderer->context);
  CGContextRestoreGState(renderer->context);

  CFRelease(line);
  window->frame_resource_stats.text_rasterizations++;
  return 0;
}

// The frame autorelease pool keeps the pending batch alive until the
// presentation block retains it. Never keep pointers into Go memory.
CGImageRef wox_copy_layer_image(const uint8_t *pixels, int width, int height) {
  return create_cgimage_from_pixels(pixels, width, height, width * 4, true);
}

void wox_darwin_window_set_layers(WoxDarwinWindow *window, void *batch) {
  WoxDarwinRenderer *renderer = window->renderer;
  if (renderer->pending_scene == nil) renderer->pending_scene = [NSMutableArray array];
  [renderer->pending_scene addObject:(WoxLayerBatch *)batch];
}

// Each submission must describe both planes even if an earlier presentation was dropped.
void wox_darwin_window_set_sprites(WoxDarwinWindow *window, int32_t front, void *batch) {
  if (front) window->renderer->pending_front = (WoxSpriteBatch *)batch;
  else window->renderer->pending_back = (WoxSpriteBatch *)batch;
}

void wox_darwin_release_sprites(void *batch) {
  [(WoxSpriteBatch *)batch release];
}

// Only stationary batches escape the frame's autorelease pool for reuse.
void *wox_darwin_window_move_sprites(WoxDarwinWindow *window, int32_t front, uint64_t image_id, const uint8_t *pixels, int32_t width, int32_t height, const WoxAtlasSprite *items, int32_t count, float radius, float inset, float dx, float dy, double age, double duration, float opacity, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  CGImageRef image = find_cached_cgimage(window, image_id, CGRectZero);
  if (image != NULL) {
    CGImageRetain(image);
    window->frame_resource_stats.cache_hits++;
  } else {
    image = create_cgimage_from_pixels(pixels, width, height, width * 4, true);
    if (image == NULL) return NULL;
    uint64_t bytes = (uint64_t)width * height * 4;
    if (cache_cgimage(window, image_id, CGRectZero, bytes, image)) CGImageRetain(image);
    window->frame_resource_stats.image_creates++;
    window->frame_resource_stats.image_uploads++;
  }
  WoxSpriteBatch *batch = [[[WoxSpriteBatch alloc] init] autorelease];
  batch->atlas = image;
  batch->fill = CGColorCreateSRGB(red / 255.0, green / 255.0, blue / 255.0, alpha / 255.0);
  batch->sprites = [[NSData alloc] initWithBytes:items length:count * sizeof(*items)];
  batch->radius = radius;
  batch->inset = inset;
  batch->opacity = opacity;
  batch->delta = CGPointMake(dx, dy);
  batch->start = CACurrentMediaTime() - age;
  batch->duration = duration;
  wox_darwin_window_set_sprites(window, front, batch);
  return duration == 0 ? [batch retain] : NULL;
}

int32_t wox_darwin_window_draw_image(WoxDarwinWindow *window, uint64_t image_id, uint8_t transient, uint8_t as_layer, const uint8_t *pixels, int32_t image_width, int32_t image_height, int32_t row_stride, float x, float y, float width, float height, float rotation_radians, float corner_radius, float source_x, float source_y, float source_width, float source_height) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open || image_id == 0 || pixels == NULL || image_width <= 0 || image_height <= 0 || row_stride < image_width * 4 || width <= 0.0f || height <= 0.0f) {
    return -1;
  }
  WoxDarwinRenderer *renderer = window->active_renderer;
  if (!darwin_transform_drawable(renderer)) return 0;
  uint64_t image_bytes = (uint64_t)image_width * image_height * 4;
  CGRect source_pixels = CGRectZero;
  // A destination clip does not stop Quartz from resampling the entire atlas.
  // Pack only small, pixel-aligned regions where the saved work outweighs
  // sharing one cache entry. Keep the full native resolution and filter.
  CGRect region = CGRectMake(source_x, source_y, source_width, source_height);
  double region_bytes = region.size.width * region.size.height * 4;
  if (region_bytes <= image_bytes / 4 && region_bytes <= wox_cached_image_max_entry_bytes &&
      !CGRectIsEmpty(region) && CGRectContainsRect(CGRectMake(0, 0, image_width, image_height), region) &&
      CGRectEqualToRect(region, CGRectIntegral(region))) {
    source_pixels = region;
    pixels += (size_t)source_y * row_stride + (size_t)source_x * 4;
    image_width = (int32_t)source_width;
    image_height = (int32_t)source_height;
    image_bytes = (uint64_t)region_bytes;
    source_x = source_y = 0;
  }
  bool large_image = image_bytes > wox_cached_image_max_entry_bytes;
  CGImageRef image = NULL;
  bool release_image = true;
  // Lookup is deliberately not gated on cache_large_images: that flag governs admission only, so a
  // slot already holding this image keeps serving hits while an alternating image churns candidacy.
  if (!transient && large_image && window->cached_large_image_id == image_id && window->cached_large_image != NULL) {
    image = window->cached_large_image;
    window->large_image_unused = false;
    release_image = false;
    window->frame_resource_stats.cache_hits++;
  } else if (!transient && !large_image && (image = find_cached_cgimage(window, image_id, source_pixels)) != NULL) {
    release_image = false;
    window->frame_resource_stats.cache_hits++;
  } else {
    // A short-lived frame must not interrupt a recurring preview's admission streak.
    if (!transient && large_image) {
      note_large_image_repeat(window, image_id);
    }
    bool cache_regular = !transient && !large_image;
    bool cache_large = !transient && large_image && window->cache_large_images && image_bytes <= wox_cached_large_image_max_bytes;
    // Regular images need the same BGRA conversion and packed atlas bounds
    // even for one draw. Only synchronous raster draws may borrow Go pixels.
    image = create_cgimage_from_pixels(pixels, image_width, image_height, row_stride, as_layer || !large_image || cache_large);
    if (image == NULL) {
      return -1;
    }
    window->frame_resource_stats.image_creates++;
    if (cache_large) {
      clear_cached_large_image(window);
      window->cached_large_image = image;
      window->cached_large_image_id = image_id;
      window->cached_large_image_bytes = image_bytes;
      release_image = false;
    } else if (cache_regular && cache_cgimage(window, image_id, source_pixels, image_bytes, image)) {
      release_image = false;
    }
  }
  if (as_layer) {
    // Keep this pose with its raster submission, including when AppKit drops
    // a stale presentation. The batch takes its own reference before eviction.
    if (renderer->pending_scene == nil) renderer->pending_scene = [NSMutableArray array];
    wox_layers_append_pose(renderer->pending_scene, image, CGRectMake(x, y, width, height), darwin_paint_transform(renderer));
  } else {
    draw_cached_cgimage(renderer, image, x, y, width, height, rotation_radians, corner_radius, source_x, source_y, source_width, source_height);
  }
  if (release_image) {
    CGImageRelease(image);
  }
  return 0;
}

// Keep the display scale and native y-axis conversion in the base state; only local geometry is transformed.
int32_t wox_darwin_window_set_transform(WoxDarwinWindow *window, float a, float b, float c, float d, float tx, float ty) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) return -1;
  if (!isfinite(a) || !isfinite(b) || !isfinite(c) || !isfinite(d) || !isfinite(tx) || !isfinite(ty)) return -1;
  WoxDarwinRenderer *renderer = window->active_renderer;
  suspend_darwin_transform(renderer);
  renderer->paint_transform = CGAffineTransformMake(a, b, c, d, tx, ty);
  renderer->transform_initialized = true;
  resume_darwin_transform(renderer);
  return 0;
}

// Paths retain rotated clip silhouettes rather than their axis-aligned envelopes.
int32_t wox_darwin_window_set_clip_polygon(WoxDarwinWindow *window, const float *points, int32_t point_count) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open || points == NULL || point_count < 3) return -1;
  for (int32_t i = 0; i < point_count; i++) {
    if (!isfinite(points[i * 2]) || !isfinite(points[i * 2 + 1])) return -1;
  }
  CGMutablePathRef path = CGPathCreateMutable();
  if (path == NULL) return -1;
  CGPathMoveToPoint(path, NULL, points[0], points[1]);
  for (int32_t i = 1; i < point_count; i++) CGPathAddLineToPoint(path, NULL, points[i * 2], points[i * 2 + 1]);
  CGPathCloseSubpath(path);
  set_darwin_clip_path(window->active_renderer, path);
  CGPathRelease(path);
  return 0;
}

int32_t wox_darwin_window_set_clip_rect(WoxDarwinWindow *window, float x, float y, float width, float height) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  WoxDarwinRenderer *renderer = window->active_renderer;
  float max_width = renderer->viewport_size.width;
  float max_height = renderer->viewport_size.height;
  float left = fmaxf(0.0f, fminf(max_width, x));
  float top = fmaxf(0.0f, fminf(max_height, y));
  float right = fmaxf(left, fminf(max_width, x + fmaxf(0.0f, width)));
  float bottom = fmaxf(top, fminf(max_height, y + fmaxf(0.0f, height)));
  left = floorf(left * renderer->scale) / renderer->scale;
  top = floorf(top * renderer->scale) / renderer->scale;
  right = ceilf(right * renderer->scale) / renderer->scale;
  bottom = ceilf(bottom * renderer->scale) / renderer->scale;
  CGPathRef path = CGPathCreateWithRect(CGRectMake(left, top, right - left, bottom - top), NULL);
  if (path == NULL) return -1;
  set_darwin_clip_path(renderer, path);
  CGPathRelease(path);
  return 0;
}

int32_t wox_darwin_window_clear_clip(WoxDarwinWindow *window) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  WoxDarwinRenderer *renderer = window->active_renderer;
  clear_darwin_clip(renderer);
  return 0;
}

static int32_t finish_darwin_renderer_frame(WoxDarwinWindow *window, WoxDarwinRenderer *renderer, int32_t transactional, uint64_t clear_overlay) {
  if (window == NULL || renderer == NULL || !renderer->frame_open) {
    return -1;
  }
  unwind_darwin_drawing_state(renderer);
  if (renderer->damage_clip_active) {
    CGContextRestoreGState(renderer->context);
    renderer->damage_clip_active = false;
  }
  CGContextFlush(renderer->context);
  WoxDarwinSurface *surface = renderer->frame_surface;
  CGImageRef bitmap = surface == nil ? CGBitmapContextCreateImage(renderer->context) : NULL;
  CGContextRelease(renderer->context);
  renderer->context = NULL;
  if (surface != nil) IOSurfaceUnlock(surface->io_surface, 0, NULL);
  renderer->frame_surface = nil;
  renderer->frame_open = false;
  if (surface == nil && bitmap == NULL) return WOX_DARWIN_FRAME_SURFACE_BUSY;

  uint64_t sequence = renderer->frame_sequence;
  uint64_t frame_id = renderer->frame_id;
  renderer->submission_sequence = sequence;
  renderer->last_submission_bitmap = bitmap != NULL;
  renderer->damage_history[sequence % 64] = renderer->frame_damage;
  uint64_t generation = renderer->frame_generation;
  if (surface != nil) {
    surface->content_sequence = sequence;
    atomic_fetch_add_explicit(&surface->presentation_references, 1, memory_order_relaxed);
  } else {
    atomic_store(&renderer->bitmap_pending, true);
  }
  // The copied block retains the Objective-C surface. Transfer the CGImage's
  // create reference to the same block, including rejected presentations.
  bool synchronous = [NSThread isMainThread];
  NSArray<WoxLayerBatch *> *scene = renderer->pending_scene;
  NSData *highlights = renderer->pending_highlights;
  renderer->pending_highlights = nil;
  WoxSpriteBatch *back = renderer->pending_back, *front = renderer->pending_front;
  renderer->pending_back = renderer->pending_front = nil;
  renderer->pending_scene = nil;
  dispatch_block_t present = ^{
    present_render_surface(window, renderer, surface, bitmap, frame_id, sequence, generation, synchronous && transactional != 0, clear_overlay, back, front, scene, highlights);
    if (bitmap != NULL) CGImageRelease(bitmap);
  };
  if (synchronous) {
    present();
  } else {
    dispatch_async(dispatch_get_main_queue(), present);
  }
  [surface release];
  return 0;
}

int32_t wox_darwin_window_begin_embedded_surface_overlay(WoxDarwinWindow *window) {
  if (window == NULL || window->active_renderer != window->renderer || !window->renderer->frame_open) {
    return -1;
  }
  WoxDarwinRenderer *background = window->renderer;
  CGPathRef clip_path = background->clip_path != NULL ? CGPathRetain(background->clip_path) : NULL;
  CGAffineTransform transform = darwin_paint_transform(background);
  CGSize viewport = background->viewport_size;
  float scale = background->scale;
  int32_t result = finish_darwin_renderer_frame(window, background, 0, 0);
  if (result != 0) {
    if (clip_path != NULL) CGPathRelease(clip_path);
    return result;
  }
  result = begin_darwin_renderer_frame(window, window->overlay_renderer, background->frame_id, viewport.width, viewport.height, scale, 0.0f, 0.0f, 0.0f, 0.0f, 0, 0, 0, 0, NULL);
  if (result != 0) {
    if (clip_path != NULL) CGPathRelease(clip_path);
    return result;
  }
  window->active_renderer = window->overlay_renderer;
  window->embedded_surface_overlay_active = true;
  if (clip_path != NULL) {
    set_darwin_clip_path(window->active_renderer, clip_path);
    CGPathRelease(clip_path);
  }
  return wox_darwin_window_set_transform(window, transform.a, transform.b, transform.c, transform.d, transform.tx, transform.ty);
}

// An empty overlay needs no transparent replacement frame or full-size allocation.
static uint64_t overlay_clear_sequence(WoxDarwinWindow *window) {
  WoxDarwinRenderer *overlay = window->overlay_renderer;
  // A bitmap can outlive all IOSurfaces in a trimmed overlay pool.
  if (window->embedded_surface_overlay_active || (!overlay->last_submission_bitmap && overlay->render_surfaces.count == 0)) return 0;
  return overlay->submission_sequence;
}

int32_t wox_darwin_window_end_frame(WoxDarwinWindow *window, int32_t transactional) {
  if (window == NULL || window->active_renderer == NULL) {
    return -1;
  }
  int32_t result = finish_darwin_renderer_frame(window, window->active_renderer, transactional, overlay_clear_sequence(window));
  window->active_renderer = NULL;
  return result;
}

int32_t wox_darwin_window_take_frame_resource_stats(WoxDarwinWindow *window, WoxRendererResourceStats *out) {
  if (window == NULL || out == NULL) {
    return -1;
  }
  *out = window->frame_resource_stats;
  out->resident_bytes = (int64_t)(window->cached_image_bytes + window->cached_large_image_bytes);
  return 0;
}

// Bitmap fixtures use the production encoder without an NSWindow, IOSurface or presentation queue.
int32_t wox_darwin_test_create_target(int32_t width, int32_t height, WoxDarwinWindow **out) {
  if (out == NULL || width <= 0 || height <= 0) return -1;
  *out = NULL;
  WoxDarwinWindow *window = calloc(1, sizeof(*window));
  WoxDarwinRenderer *renderer = calloc(1, sizeof(*renderer));
  if (window == NULL || renderer == NULL) {
    free(window);
    free(renderer);
    return -1;
  }
  CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
  renderer->context = CGBitmapContextCreate(NULL, width, height, 8, (size_t)width * 4, space, kCGImageAlphaPremultipliedFirst | kCGBitmapByteOrder32Little);
  CGColorSpaceRelease(space);
  if (renderer->context == NULL) {
    free(window);
    free(renderer);
    return -1;
  }
  window->offscreen = true;
  window->active_renderer = renderer;
  *out = window;
  return 0;
}

// Reuse one physical target while rebuilding its logical frame state for display-scale changes.
int32_t wox_darwin_test_begin_frame(WoxDarwinWindow *window, float scale, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha, WoxDarwinRegions *regions, const WoxDarwinRegions *missed) {
  if (window == NULL || window->active_renderer == NULL || !isfinite(scale) || scale <= 0) return -1;
  WoxDarwinRenderer *renderer = window->active_renderer;
  if (renderer->frame_open) return -1;
  CGContextRef context = renderer->context;
  size_t width = CGBitmapContextGetWidth(context), height = CGBitmapContextGetHeight(context);
  CGContextSaveGState(context);
  CGContextTranslateCTM(context, 0, height);
  CGContextScaleCTM(context, scale, -scale);
  renderer->scale = scale;
  renderer->viewport_size = CGSizeMake(width / scale, height / scale);
  renderer->transform_initialized = false;
  renderer->transform_active = false;
  renderer->frame_open = true;
  // A retained test bitmap starts with the previous submission. Supplying
  // a missed frame simulates a surface returning one frame later.
  uint64_t sequence = 2;
  if (missed != NULL) {
    WoxDarwinDamageRecord *prior = &renderer->damage_history[2];
    prior->sequence = 2;
    prior->count = missed->count;
    prior->unchanged = missed->unchanged;
    for (int i = 0; i < missed->count; i++) {
      WoxDarwinRegion r = missed->rects[i];
      prior->rects[i] = CGRectMake(r.x, r.y, r.width, r.height);
    }
    sequence++;
  }
  clear_darwin_frame(renderer, context, sequence, 1, width / scale, height / scale, damage_x, damage_y, damage_width, damage_height,
                     red, green, blue, alpha, regions);
  return 0;
}

// Unwind failed encodes too, then return premultiplied RGBA in top-down physical rows.
int32_t wox_darwin_test_end_frame(WoxDarwinWindow *window, uint8_t *pixels, size_t length) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) return -1;
  WoxDarwinRenderer *renderer = window->active_renderer;
  unwind_darwin_drawing_state(renderer);
  if (renderer->damage_clip_active) CGContextRestoreGState(renderer->context);
  renderer->damage_clip_active = false;
  CGContextRestoreGState(renderer->context);
  CGContextFlush(renderer->context);
  renderer->frame_open = false;
  size_t width = CGBitmapContextGetWidth(renderer->context), height = CGBitmapContextGetHeight(renderer->context);
  size_t stride = CGBitmapContextGetBytesPerRow(renderer->context);
  const uint8_t *source = CGBitmapContextGetData(renderer->context);
  if (pixels == NULL || length != width * height * 4) return -1;
  for (size_t y = 0; y < height; y++) {
    for (size_t x = 0; x < width; x++) {
      const uint8_t *src = source + y * stride + x * 4;
      uint8_t *dst = pixels + (y * width + x) * 4;
      dst[0] = src[2]; dst[1] = src[1]; dst[2] = src[0]; dst[3] = src[3];
    }
  }
  return 0;
}

// Fixture teardown owns only a bitmap renderer and its image caches, never application windows.
void wox_darwin_test_destroy_target(WoxDarwinWindow *window) {
  if (window == NULL) return;
  WoxDarwinRenderer *renderer = window->active_renderer;
  if (renderer != NULL) {
    if (renderer->frame_open) unwind_darwin_drawing_state(renderer);
    CGContextRelease(renderer->context);
    free(renderer);
  }
  wox_darwin_release_blur_workspace(&window->blur_workspace);
  clear_cached_images(window);
  clear_short_lines(window);
  free(window);
}

// Simulate a returning surface. The highlight must include the missed repair,
// but neither the repair nor the color may become next frame's requested damage.
int32_t wox_darwin_test_repaint_highlights(void) {
  @autoreleasepool {
    WoxDarwinWindow *window = NULL;
    if (wox_darwin_test_create_target(64, 48, &window) != 0) return -1;
    WoxDarwinRenderer *renderer = window->active_renderer;
    renderer->layer = [CALayer layer];
    renderer->layer.bounds = CGRectMake(0, 0, 32, 24);
    WoxDarwinRegions missed = {.count = 1, .rects = {{22, 3, 8, 4}}};
    WoxDarwinRegions current = {.count = 1, .highlight_red = 255, .highlight_alpha = 255, .rects = {{2.25, 12.25, 6.5, 3.5}}};
    uint8_t pixels[64 * 48 * 4];
    int32_t result = 0;
    if (wox_darwin_test_begin_frame(window, 2, 0, 0, 0, 0, 0, 0, 0, 255, &current, &missed) != 0 ||
        wox_darwin_test_end_frame(window, pixels, sizeof(pixels)) != 0) {
      result = -2;
    } else {
      current.count = 0;
      present_repaint_highlights(renderer, renderer->pending_highlights.bytes);
      NSArray<CALayer *> *outlines = renderer->highlight_layer.sublayers;
      CALayer *first = outlines.firstObject;
      BOOL down = [first contentsAreFlipped];
      if (renderer->frame_damage.count != 1 || outlines.count != 2 ||
          !CGRectEqualToRect(first.frame, CGRectMake(2, down ? 12 : 8, 7, 4)) ||
          !CGRectEqualToRect(outlines.lastObject.frame, CGRectMake(22, down ? 3 : 17, 8, 4))) result = -3;
      present_repaint_highlights(renderer, &current);
      if (renderer->highlight_layer.sublayers.count != 1 || !CGRectEqualToRect(first.frame, renderer->layer.bounds)) result = -4;
      present_repaint_highlights(renderer, NULL);
      if (renderer->highlight_layer != nil || renderer->layer.sublayers.count != 0) result = -5;
    }
    wox_darwin_test_destroy_target(window);
    return result;
  }
}

// wox_darwin_test_large_image_admission proves the single large-image slot is bound to one
// candidate, so an alternating oversized image cannot inherit an earlier image's admission.
int32_t wox_darwin_test_large_image_admission(void) {
  WoxDarwinWindow window;
  memset(&window, 0, sizeof(window));
  note_large_image_repeat(&window, 99);
  note_large_image_repeat(&window, 99);
  if (window.cache_large_images) {
    return -1;
  }
  note_large_image_repeat(&window, 99);
  if (!window.cache_large_images) {
    return -1;
  }
  note_large_image_repeat(&window, 100);
  if (window.cache_large_images || window.large_image_candidate_frames != 1) {
    return -1;
  }
  return 0;
}

// Repaint a cached preview, then omit it from a partial and a full frame.
int32_t wox_darwin_test_preview_retirement(void) {
  @autoreleasepool {
    const int width = 1024, height = 257, stride = width * 4;
    uint8_t *pixels = calloc(height, stride);
    if (pixels == NULL) return -1;
    WoxDarwinRenderer overlay = {};
    WoxDarwinWindow window = {.overlay_renderer = &overlay, .visible = true};
    window.cached_large_image = create_cgimage_from_pixels(pixels, width, height, stride, true);
    window.cached_large_image_id = 7;
    window.cached_large_image_bytes = height * stride;
    int32_t result = 0;
    for (int frame = 0; frame < 3 && result == 0; frame++) {
      window.renderer = create_renderer(nil);
      float damage = frame == 1 ? 4 : 0;
      if (window.cached_large_image == NULL ||
          wox_darwin_window_begin_frame(&window, frame + 1, 32, 32, 2, 0, 0, damage, damage, 0, 0, 0, 255, NULL) != 0) {
        result = -2;
      } else if (frame == 0 && wox_darwin_window_draw_image(&window, 7, 0, 0, pixels, width, height, stride, 0, 0, 32, 16, 0, 0, 0, 0, width, height) != 0) {
        result = -3;
      }
      // No AppKit presentation queue in this fixture.
      destroy_renderer(window.renderer);
      window.renderer = &overlay;
      wox_darwin_window_trim_render_surfaces(&window, 2);
      if ((window.cached_large_image != NULL) != (frame != 2)) result = -4 - frame;
    }
    clear_cached_images(&window);
    free(pixels);
    return result;
  }
}

// wox_darwin_test_cached_image_owns_pixels proves a cached CGImage keeps a native pixel copy.
int32_t wox_darwin_test_cached_image_owns_pixels(void) {
  uint8_t pixels[16] = {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16};
  CGImageRef image = create_cgimage_from_pixels(pixels, 2, 2, 8, true);
  if (image == NULL) {
    return -1;
  }
  memset(pixels, 0xFF, sizeof(pixels));
  CGDataProviderRef provider = CGImageGetDataProvider(image);
  CFDataRef data = CGDataProviderCopyData(provider);
  if (data == NULL) {
    CGImageRelease(image);
    return -1;
  }
  const uint8_t *cached = CFDataGetBytePtr(data);
  int32_t result = cached != NULL && cached[0] == 3 && cached[1] == 2 && cached[2] == 1 && cached[3] == 4 ? 0 : -1;
  CFRelease(data);
  CGImageRelease(image);
  return result;
}

int32_t wox_darwin_window_set_window_chrome(WoxDarwinWindow *window, int32_t custom, float radius) {
  if (window == NULL) return -1;
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) { result = -1; return; }
    bool enable = custom != 0;
    if (!enable && !window->has_custom_window_chrome) return;
    window->has_custom_window_chrome = enable;
    window->has_custom_corner_radius = enable && radius >= 0;
    window->custom_corner_radius = radius >= 0 ? radius : wox_window_corner_radius;
    apply_window_chrome(window);
  });
  return result;
}

// Copy the selected physical pixels directly into the recording buffer, avoiding PNG encoding and disk I/O per frame.
int32_t wox_darwin_capture_display_bgra(uint32_t display_id, int32_t x, int32_t y, int32_t width, int32_t height, void *pixels) {
  if (pixels == NULL || x < 0 || y < 0 || width <= 0 || height <= 0) {
    return -1;
  }
  @autoreleasepool {
    CGImageRef image = capture_display_image((CGDirectDisplayID)display_id);
    if (image == NULL) {
      return -1;
    }
    if ((size_t)x + width > CGImageGetWidth(image) || (size_t)y + height > CGImageGetHeight(image)) {
      CGImageRelease(image);
      return -1;
    }
    CGImageRef crop = CGImageCreateWithImageInRect(image, CGRectMake(x, y, width, height));
    CGImageRelease(image);
    if (crop == NULL) {
      return -1;
    }
    // Normalize display profiles before encoding; little-endian skip-first stores B, G, R, X.
    CGColorSpaceRef colorSpace = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    CGContextRef context = CGBitmapContextCreate(pixels, width, height, 8, (size_t)width * 4, colorSpace,
                                                kCGBitmapByteOrder32Little | kCGImageAlphaNoneSkipFirst);
    CGColorSpaceRelease(colorSpace);
    if (context == NULL) {
      CGImageRelease(crop);
      return -1;
    }
    CGContextDrawImage(context, CGRectMake(0, 0, width, height), crop);
    CGContextRelease(context);
    CGImageRelease(crop);
    return 0;
  }
}

// Exercise the overlay lifecycle without scheduling a presentation on the AppKit thread.
int32_t wox_darwin_test_overlay_clear(void) {
  @autoreleasepool {
    WoxDarwinRenderer *overlay = create_renderer(nil);
    if (overlay == NULL) return -1;
    WoxDarwinWindow window = {.overlay_renderer = overlay};
    int32_t result = 0;
    if (overlay_clear_sequence(&window)) result = -2;
    WoxDarwinSurface *surface = acquire_render_surface(overlay, 128, 96);
    overlay->submission_sequence = 5;
    if (surface == nil || overlay_clear_sequence(&window) != 5) {
      [surface release];
      destroy_renderer(overlay);
      return -3;
    }
    window.embedded_surface_overlay_active = true;
    if (overlay_clear_sequence(&window)) result = -4;
    window.embedded_surface_overlay_active = false;
    overlay->front_surface = surface;
    overlay->presented_sequence = 5;
    atomic_store(&surface->presentation_references, 1);
    clear_overlay_through(overlay, 4);
    if (overlay->front_surface != surface || trim_renderer_surfaces(overlay, 0) == 0) result = -5;
    clear_overlay_through(overlay, 6);
    if (overlay->front_surface != nil || overlay->presented_sequence != 6 ||
        atomic_load(&surface->presentation_references) != 0) result = -6;
    if (trim_renderer_surfaces(overlay, 0) != 0 || overlay_clear_sequence(&window)) result = -7;
    [surface release];
    destroy_renderer(overlay);
    return result;
  }
}

// Exercise both idle targets with a displayed surface and a queued presentation.
int32_t wox_darwin_test_idle_surface_trim(void) {
  @autoreleasepool {
    WoxDarwinRenderer *renderer = create_renderer(nil);
    if (renderer == NULL) return -1;
    WoxDarwinWindow window = {.renderer = renderer, .visible = true};
    renderer->viewport_size = CGSizeMake(64, 64);
    WoxDarwinSurface *front = acquire_render_surface(renderer, 64, 64);
    if (front == nil) {
      destroy_renderer(renderer);
      return -2;
    }
    renderer->front_surface = front;
    atomic_store(&front->presentation_references, 1);
    [front release];
    WoxDarwinSurface *spare = acquire_render_surface(renderer, 64, 64);
    int32_t result = 0;
    if (spare == nil || wox_darwin_window_trim_render_surfaces(&window, 2) != 2) {
      result = -3;
    } else {
      atomic_store(&spare->presentation_references, 1);
      if (wox_darwin_window_trim_render_surfaces(&window, 1) != 2) result = -4;
      atomic_store(&spare->presentation_references, 0);
      if (wox_darwin_window_trim_render_surfaces(&window, 1) != 1 || renderer->render_surfaces.firstObject != front) result = -5;
      // A resize can leave just the front and an old-size buffer. The old size is not a spare.
      WoxDarwinSurface *old = acquire_render_surface(renderer, 128, 128);
      if (old == nil) {
        result = -7;
      } else {
        atomic_store(&old->presentation_references, 1);
        if (wox_darwin_window_trim_render_surfaces(&window, 2) <= 2 || renderer->render_surfaces.count != 2) result = -8;
        atomic_store(&old->presentation_references, 0);
        if (wox_darwin_window_trim_render_surfaces(&window, 2) != 1 || renderer->render_surfaces.firstObject != front) result = -9;
        [old release];
      }
      // A partial update after idle must initialize the entire newly allocated buffer.
      if (begin_darwin_renderer_frame(&window, renderer, 1, 64, 64, 1, 2, 2, 8, 8, 0, 0, 0, 255, NULL) != 0 ||
          renderer->frame_surface == front || renderer->damage_clip_active) result = -6;
    }
    [spare release];
    destroy_renderer(renderer);
    return result;
  }
}

// wox_darwin_test_fractional_damage repaints an unchanged scene on an actual retained IOSurface.
int32_t wox_darwin_test_fractional_damage(float scale, float x, float y) {
  @autoreleasepool {
    WoxDarwinRenderer *renderer = create_renderer(nil);
    if (renderer == NULL) return -1;
    NSUInteger size = (NSUInteger)ceilf(64 * scale);
    WoxDarwinSurface *surface = acquire_render_surface(renderer, size, size);
    if (surface == nil || IOSurfaceLock(surface->io_surface, 0, NULL) != kIOReturnSuccess) {
      [surface release];
      destroy_renderer(renderer);
      return -2;
    }
    uint8_t *pixels = IOSurfaceGetBaseAddress(surface->io_surface);
    size_t stride = IOSurfaceGetBytesPerRow(surface->io_surface);
    const uint8_t background[] = {0, 128, 255, 255};
    for (NSUInteger y = 0; y < size; y++) {
      for (NSUInteger x = 0; x < size; x++) {
        memcpy(pixels + y * stride + x * 4, background, 4);
      }
    }
    IOSurfaceUnlock(surface->io_surface, 0, NULL);
    surface->content_sequence = 1;
    renderer->submission_sequence = 1;
    [surface release];

    WoxDarwinWindow window = {.renderer = renderer, .active_renderer = renderer, .visible = true};
    atomic_init(&window.presentation_generation, 0);
    int32_t result = begin_darwin_renderer_frame(&window, renderer, 2, 64, 64, scale, x, y, 21.4f, 18.6f, 0, 0, 0, 255, NULL);
    if (result != 0 || !renderer->damage_clip_active) {
      destroy_renderer(renderer);
      return -3;
    }
    wox_darwin_window_fill_rounded_rect(&window, 0, 0, 64, 64, 0, 255, 128, 0, 255);
    CGContextFlush(renderer->context);
    int32_t changed_pixels = 0;
    for (NSUInteger y = 0; y < size; y++) {
      for (NSUInteger x = 0; x < size; x++) {
        if (memcmp(pixels + y * stride + x * 4, background, 4) != 0) changed_pixels++;
      }
    }
    destroy_renderer(renderer);
    return changed_pixels;
  }
}

// Render the production material and clip path into a bitmap without creating an AppKit window.
int32_t wox_darwin_test_render_material(uint8_t *pixels, int32_t size, float scale, uint8_t background_alpha, int32_t mode) {
  CGColorSpaceRef color_space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
  CGContextRef context = CGBitmapContextCreate(pixels, size, size, 8, size * 4, color_space, kCGImageAlphaPremultipliedFirst | kCGBitmapByteOrder32Little);
  CGColorSpaceRelease(color_space);
  if (context == NULL) {
    return -1;
  }
  CGContextTranslateCTM(context, 0, size);
  CGContextScaleCTM(context, scale, -scale);
  WoxDarwinRenderer renderer = {.context = context, .scale = scale, .viewport_size = CGSizeMake(96, 96), .frame_open = true};
  WoxDarwinWindow window = {.renderer = &renderer, .active_renderer = &renderer, .embedded_surface_overlay_active = mode == 3};
  int32_t result = 0;
  wox_darwin_window_fill_rounded_rect(&window, 0, 0, 96, 96, 0, 20, 40, 80, background_alpha);
  CGContextSetBlendMode(context, kCGBlendModeCopy);
  wox_darwin_window_fill_rounded_rect(&window, 0, 0, 96, 48, 0, 80, 40, 20, background_alpha);
  wox_darwin_window_fill_rounded_rect(&window, 44, 0, 8, 96, 0, 255, 255, 255, background_alpha);
  CGContextSetBlendMode(context, kCGBlendModeNormal);
  if (mode == 4) {
    // The tone-only path copies a subrectangle from a wider source stride.
    wox_darwin_window_floating_material(&window, 16, 20, 64, 56, 0, 0, 0, 0.9f, 0.8f, 60, 80, 100, 0, 0, 0, 0, 0);
    size_t sample_bytes = (size_t)(64 * scale) * (size_t)(56 * scale) * 4;
    if (window.blur_workspace.capacity != sample_bytes) result = -2;
  } else if (mode != 0) {
    wox_darwin_window_set_clip_rect(&window, 0, 26, 80, 54);
    wox_darwin_window_floating_material(&window, -8, 16, 88, 64, 10, 12, 36, 1, 1, 60, 80, 100, 64, 0, 0, 0, 0);
    if (mode == 2) {
      void *first = window.blur_workspace.data;
      wox_darwin_window_floating_material(&window, 24, 36, 40, 32, 6, 12, 36, 1, 1, 100, 80, 60, 64, 0, 0, 0, 0);
      if (first == NULL || first != window.blur_workspace.data) result = -3;
    }
    wox_darwin_window_clear_clip(&window);
  }
  CGContextFlush(context);
  renderer.frame_open = false;
  wox_darwin_window_trim_render_surfaces(&window, 1);
  if (window.blur_workspace.data != NULL || window.blur_workspace.capacity != 0) {
    wox_darwin_release_blur_workspace(&window.blur_workspace);
    result = -4;
  }
  CGContextRelease(context);
  return result;
}

// Keep composite scopes in target space so independently transformed children do not inherit their parent's matrix.
static int32_t begin_darwin_composite(WoxDarwinWindow *window, float x, float y, float width, float height, float opacity, bool backdrop) {
  if (wox_darwin_window_clear_clip(window) != 0) return -1;
  WoxDarwinRenderer *renderer = window->active_renderer;
  CGAffineTransform transform = darwin_paint_transform(renderer);
  CGRect bounds = CGRectMake(x, y, width, height);
  CGPathRef path = CGPathCreateWithRect(bounds, &transform);
  if (path == NULL) return -1;
  WoxDarwinComposite *group = calloc(1, sizeof(*group));
  if (group == NULL || (backdrop && renderer->composite != NULL && !renderer->composite->readable)) {
    free(group);
    CGPathRelease(path);
    return -1;
  }
  group->readable = backdrop;
  group->bounds = bounds;
  group->transform = transform;
  group->opacity = opacity;
  if (backdrop) {
    // Capture only the transformed physical envelope; the native clip still controls every child draw.
    CGRect target = CGRectApplyAffineTransform(bounds, transform);
    size_t target_width = CGBitmapContextGetWidth(renderer->context), target_height = CGBitmapContextGetHeight(renderer->context);
    group->left = fmin(target_width, fmax(0, floor(CGRectGetMinX(target) * renderer->scale)));
    group->top = fmin(target_height, fmax(0, floor(CGRectGetMinY(target) * renderer->scale)));
    size_t right = fmin(target_width, fmax(group->left, ceil(CGRectGetMaxX(target) * renderer->scale)));
    size_t bottom = fmin(target_height, fmax(group->top, ceil(CGRectGetMaxY(target) * renderer->scale)));
    group->width = right - group->left;
    group->height = bottom - group->top;
    if (group->width > 0 && group->height > 0) {
      group->before = malloc(group->width * group->height * 4);
      if (group->before == NULL) {
        free(group);
        CGPathRelease(path);
        return -1;
      }
      CGContextFlush(renderer->context);
      const uint8_t *pixels = CGBitmapContextGetData(renderer->context);
      size_t stride = CGBitmapContextGetBytesPerRow(renderer->context);
      for (size_t row = 0; row < group->height; row++) {
        memcpy(group->before + row * group->width * 4, pixels + (group->top + row) * stride + group->left * 4, group->width * 4);
      }
    }
  }
  suspend_darwin_transform(renderer);
  CGContextRef context = renderer->context;
  CGContextSaveGState(context);
  CGContextAddPath(context, path);
  CGContextClip(context);
  CGPathRelease(path);
  if (!backdrop) {
    CGContextSetAlpha(context, opacity);
    CGContextBeginTransparencyLayerWithRect(context, CGRectApplyAffineTransform(bounds, transform), NULL);
  }
  group->parent = renderer->composite;
  renderer->composite = group;
  resume_darwin_transform(renderer);
  return 0;
}

// Isolate only the scroll content; destination-in must never erase window material.
int32_t wox_darwin_window_begin_edge_fade(WoxDarwinWindow *window, float x, float y, float width, float height, int32_t backdrop) {
  return begin_darwin_composite(window, x, y, width, height, 1, backdrop != 0);
}

// CoreGraphics applies the saved alpha to the completed group, not each child.
int32_t wox_darwin_window_begin_opacity(WoxDarwinWindow *window, float x, float y, float width, float height, float opacity, int32_t backdrop) {
  return begin_darwin_composite(window, x, y, width, height, opacity, backdrop != 0);
}

// The readable path interpolates premultiplied before/after pixels so material alpha is never added twice.
// Its children have already respected the native clip; unchanged pixels outside that clip stay byte-identical.
static void end_darwin_composite(WoxDarwinRenderer *renderer, CGFloat top, CGFloat bottom) {
  WoxDarwinComposite *group = renderer->composite;
  CGContextRef context = renderer->context;
  if (group->readable) {
    CGContextFlush(context);
    uint8_t *pixels = CGBitmapContextGetData(context);
    size_t stride = CGBitmapContextGetBytesPerRow(context);
    bool drawable = group->transform.a * group->transform.d - group->transform.b * group->transform.c != 0;
    CGAffineTransform inverse = drawable ? CGAffineTransformInvert(group->transform) : CGAffineTransformIdentity;
    for (size_t row = 0; row < group->height; row++) {
      for (size_t column = 0; column < group->width; column++) {
        CGFloat alpha = drawable ? group->opacity : 0;
        if (top > 0 || bottom > 0) {
          CGPoint local = CGPointApplyAffineTransform(CGPointMake((group->left + column + 0.5) / renderer->scale, (group->top + row + 0.5) / renderer->scale), inverse);
          CGFloat fade = 1;
          if (top > 0) fade = fmin(fade, (local.y - CGRectGetMinY(group->bounds)) / top);
          if (bottom > 0) fade = fmin(fade, (CGRectGetMaxY(group->bounds) - local.y) / bottom);
          alpha *= fmax(0, fmin(1, fade));
        }
        uint8_t *after = pixels + (group->top + row) * stride + (group->left + column) * 4;
        const uint8_t *before = group->before + (row * group->width + column) * 4;
        for (int channel = 0; channel < 4; channel++) after[channel] = before[channel] + lround((after[channel] - before[channel]) * alpha);
      }
    }
  } else {
    if ((top > 0 || bottom > 0) && group->bounds.size.height > 0 && group->transform.a * group->transform.d - group->transform.b * group->transform.c != 0) {
      CGFloat locations[] = {0, top / group->bounds.size.height, 1 - bottom / group->bounds.size.height, 1};
      CGFloat colors[] = {1, top > 0 ? 0 : 1, 1, 1, 1, 1, 1, bottom > 0 ? 0 : 1};
      CGColorSpaceRef space = CGColorSpaceCreateDeviceGray();
      CGGradientRef gradient = CGGradientCreateWithColorComponents(space, colors, locations, 4);
      CGContextSaveGState(context);
      CGContextConcatCTM(context, group->transform);
      CGContextSetBlendMode(context, kCGBlendModeDestinationIn);
      CGContextDrawLinearGradient(context, gradient, CGPointMake(CGRectGetMinX(group->bounds), CGRectGetMinY(group->bounds)), CGPointMake(CGRectGetMinX(group->bounds), CGRectGetMaxY(group->bounds)), 0);
      CGContextRestoreGState(context);
      CGGradientRelease(gradient);
      CGColorSpaceRelease(space);
    }
    CGContextEndTransparencyLayer(context);
  }
  CGContextRestoreGState(context);
  renderer->composite = group->parent;
  free(group->before);
  free(group);
}

// Composite with the saved group alpha, then restore the enclosing drawing state.
int32_t wox_darwin_window_end_opacity(WoxDarwinWindow *window) {
  if (wox_darwin_window_clear_clip(window) != 0) return -1;
  WoxDarwinRenderer *renderer = window->active_renderer;
  if (renderer->composite == NULL) return -1;
  suspend_darwin_transform(renderer);
  end_darwin_composite(renderer, 0, 0);
  resume_darwin_transform(renderer);
  return 0;
}

// Apply a logical-coordinate alpha ramp so backing scale and glass tint stay independent.
int32_t wox_darwin_window_end_edge_fade(WoxDarwinWindow *window, float x, float y, float width, float height, float top, float bottom) {
  if (wox_darwin_window_clear_clip(window) != 0) return -1;
  WoxDarwinRenderer *renderer = window->active_renderer;
  if (renderer->composite == NULL || height <= 0) return -1;
  suspend_darwin_transform(renderer);
  end_darwin_composite(renderer, top, bottom);
  resume_darwin_transform(renderer);
  return 0;
}

// Exercise the production mask over translucent pixels without opening a window.
static int32_t test_darwin_composite(uint8_t *pixels, int32_t size, float scale, float top, float bottom, float opacity) {
  CGColorSpaceRef space = CGColorSpaceCreateDeviceRGB();
  CGContextRef context = CGBitmapContextCreate(pixels, size, size, 8, size * 4, space, kCGImageAlphaPremultipliedLast | kCGBitmapByteOrder32Big);
  CGColorSpaceRelease(space);
  if (context == NULL) return -1;
  CGContextTranslateCTM(context, 0, size);
  CGContextScaleCTM(context, scale, -scale);
  WoxDarwinRenderer renderer = {.context = context, .scale = scale, .viewport_size = CGSizeMake(96, 96), .frame_open = true};
  WoxDarwinWindow window = {.active_renderer = &renderer};
  wox_darwin_window_fill_rounded_rect(&window, 0, 0, 96, 96, 0, 0, 0, 255, 128);
  if (opacity >= 0) {
    wox_darwin_window_begin_opacity(&window, 0, 8, 96, 80, opacity, 0);
    wox_darwin_window_fill_rounded_rect(&window, 0, 8, 64, 40, 0, 255, 0, 0, 255);
    wox_darwin_window_fill_rounded_rect(&window, 32, 8, 64, 40, 0, 0, 255, 0, 255);
    wox_darwin_window_begin_opacity(&window, 0, 60, 96, 20, 0.5f, 0);
    wox_darwin_window_fill_rounded_rect(&window, 0, 60, 96, 20, 0, 255, 255, 255, 255);
    wox_darwin_window_end_opacity(&window);
    wox_darwin_window_end_opacity(&window);
  } else {
    wox_darwin_window_begin_edge_fade(&window, 0, 8, 96, 80, 0);
    wox_darwin_window_set_clip_rect(&window, 0, 8, 96, 80);
    wox_darwin_window_fill_rounded_rect(&window, 0, 8, 96, 80, 0, 255, 255, 255, 255);
    wox_darwin_window_end_edge_fade(&window, 0, 8, 96, 80, top, bottom);
  }
  wox_darwin_window_fill_rounded_rect(&window, 0, 90, 96, 6, 0, 255, 0, 0, 255);
  CGContextFlush(context);
  CGContextRelease(context);
  return 0;
}

int32_t wox_darwin_test_edge_fade(uint8_t *pixels, int32_t size, float scale, float top, float bottom) {
  return test_darwin_composite(pixels, size, scale, top, bottom, -1);
}

int32_t wox_darwin_test_opacity(uint8_t *pixels, int32_t size, float scale, float opacity) {
  return test_darwin_composite(pixels, size, scale, 0, 0, opacity);
}

int32_t wox_darwin_test_render_layer_drops_transitions(void) {
  @autoreleasepool {
    WoxRenderBackingLayer *layer = [WoxRenderBackingLayer layer];
    [layer addAnimation:[CATransition animation] forKey:nil];
    if ([layer animationKeys].count != 0) {
      return 1;
    }
    [layer addAnimation:[CATransition animation] forKey:kCATransition];
    if ([layer animationKeys].count != 0) {
      return 2;
    }
    [layer addAnimation:[CABasicAnimation animationWithKeyPath:@"opacity"] forKey:@"opacity"];
    if ([layer animationForKey:@"opacity"] == nil) {
      return 3;
    }
    [layer removeAllAnimations];
    return 0;
  }
}

int32_t wox_darwin_test_accessory_deactivation_guard(void) {
  uint64_t base_ns = 1000000000ULL;
  if (!wox_darwin_can_reclaim_accessory_focus(true, base_ns, base_ns + 10ULL * 1000000ULL, false, 0)) {
    return 1;
  }
  if (wox_darwin_can_reclaim_accessory_focus(true, base_ns, base_ns + wox_darwin_accessory_deactivation_ttl_ns, false, 0)) {
    return 2;
  }
  if (wox_darwin_can_reclaim_accessory_focus(true, base_ns, base_ns + 500ULL * 1000000ULL, false, 0)) {
    return 3;
  }
  if (wox_darwin_can_reclaim_accessory_focus(true, base_ns, base_ns + 10ULL * 1000000ULL, false, 1)) {
    return 4;
  }
  if (wox_darwin_can_reclaim_accessory_focus(true, base_ns, base_ns + 10ULL * 1000000ULL, true, 0)) {
    return 5;
  }
  if (!wox_darwin_panel_activation_bounced(false, 123, 123) ||
      wox_darwin_panel_activation_bounced(false, 123, 456) ||
      wox_darwin_panel_activation_bounced(false, 0, 0) ||
      wox_darwin_panel_activation_bounced(true, 123, 123)) {
    return 7;
  }

  uint64_t saved_transition_ns = atomic_load(&wox_darwin_last_accessory_transition_ns);
  bool saved_pending = atomic_load(&wox_darwin_pending_accessory_deactivation);
  WoxDarwinWindow *saved_panel = wox_darwin_pending_focus_panel;

  uint64_t now_ns = wox_darwin_monotonic_ns();
  uint64_t expired_ns = now_ns > (wox_darwin_accessory_deactivation_ttl_ns + 50ULL * 1000000ULL)
                            ? now_ns - (wox_darwin_accessory_deactivation_ttl_ns + 50ULL * 1000000ULL)
                            : 1;
  atomic_store(&wox_darwin_last_accessory_transition_ns, expired_ns);
  atomic_store(&wox_darwin_pending_accessory_deactivation, true);
  if (wox_darwin_accessory_deactivation_pending_now() || atomic_load(&wox_darwin_pending_accessory_deactivation)) {
    atomic_store(&wox_darwin_last_accessory_transition_ns, saved_transition_ns);
    atomic_store(&wox_darwin_pending_accessory_deactivation, saved_pending);
    wox_darwin_pending_focus_panel = saved_panel;
    return 6;
  }

  atomic_store(&wox_darwin_last_accessory_transition_ns, saved_transition_ns);
  atomic_store(&wox_darwin_pending_accessory_deactivation, saved_pending);
  wox_darwin_pending_focus_panel = saved_panel;
  return 0;
}

int32_t wox_darwin_test_screenshot_focus_reclaim_guard(void) {
  uint64_t base_ns = 1000000000ULL;
  uint64_t until_ns = base_ns + wox_darwin_screenshot_focus_reclaim_ttl_ns;
  if (!wox_darwin_can_reclaim_screenshot_focus(true, false, true, false, until_ns, base_ns + 10ULL * 1000000ULL, 0, false, 0, 123, 123)) {
    return 1;
  }
  if (wox_darwin_can_reclaim_screenshot_focus(true, false, true, false, until_ns, until_ns, 0, false, 0, 123, 123)) {
    return 2;
  }
  if (wox_darwin_can_reclaim_screenshot_focus(true, false, true, false, until_ns, base_ns + 10ULL * 1000000ULL, wox_darwin_screenshot_focus_max_reclaims, false, 0, 123, 123)) {
    return 3;
  }
  if (wox_darwin_can_reclaim_screenshot_focus(true, false, true, false, until_ns, base_ns + 10ULL * 1000000ULL, 0, true, 0, 123, 123)) {
    return 4;
  }
  if (wox_darwin_can_reclaim_screenshot_focus(true, false, true, false, until_ns, base_ns + 10ULL * 1000000ULL, 0, false, 1, 123, 123)) {
    return 5;
  }
  if (wox_darwin_can_reclaim_screenshot_focus(true, false, true, false, until_ns, base_ns + 10ULL * 1000000ULL, 0, false, 0, 123, 456)) {
    return 6;
  }
  if (wox_darwin_can_reclaim_screenshot_focus(true, true, true, false, until_ns, base_ns + 10ULL * 1000000ULL, 0, false, 0, 123, 123)) {
    return 7;
  }
  if (wox_darwin_can_reclaim_screenshot_focus(true, false, true, true, until_ns, base_ns + 10ULL * 1000000ULL, 0, false, 0, 123, 123)) {
    return 8;
  }
  if (wox_darwin_can_reclaim_screenshot_focus(true, false, false, false, until_ns, base_ns + 10ULL * 1000000ULL, 0, false, 0, 123, 123)) {
    return 9;
  }
  if (wox_darwin_can_reclaim_screenshot_focus(false, false, true, false, until_ns, base_ns + 10ULL * 1000000ULL, 0, false, 0, 123, 123)) {
    return 10;
  }
  return 0;
}

void wox_darwin_dispatch_sync(dispatch_block_t block) {
  run_on_main_sync(block);
}

CGFloat wox_darwin_desktop_top(void) {
  return desktop_top();
}

CGImageRef wox_darwin_copy_display_image(CGDirectDisplayID display_id) {
  return capture_display_image(display_id);
}

extern void woxGoWebViewScriptResult(uint64_t, char *, char *);

// The completion block owns no window pointer and remains safe after teardown.
int32_t wox_darwin_webview_evaluate(WoxDarwinWindow *target, const char *script, uint64_t callback) {
  if (target == NULL || target->closed || target->active_web_view == nil) return 1;
  NSString *source = [NSString stringWithUTF8String:script];
  [target->active_web_view evaluateJavaScript:source completionHandler:^(id value, NSError *error) {
    NSString *text = [value isKindOfClass:[NSString class]] ? value : @"";
    woxGoWebViewScriptResult(callback, (char *)[text UTF8String], error ? (char *)[[error localizedDescription] UTF8String] : NULL);
  }];
  return 0;
}

// Suppress activation for this presentation without changing subsequent click focus.
uint64_t wox_darwin_window_show_inactive(WoxDarwinWindow *window) {
  if (window == NULL) return 0;
  __block uint64_t epoch = 0;
  run_on_main_sync(^{
    bool previous = window->nonactivating;
    window->nonactivating = true;
    epoch = wox_darwin_window_show(window);
    window->nonactivating = previous;
  });
  return epoch;
}

// Assert keyboard focus on an already-visible window without re-rendering its frame.
int32_t wox_darwin_window_focus(WoxDarwinWindow *window) {
  if (window == NULL) return -1;
  __block int32_t result = 0;
  run_on_main_sync(^{
    if (window->closed) {
      result = -1;
      return;
    }
    if (!window->visible || window->nonactivating) {
      return;
    }
    if (window->screenshot_window) {
      [window->window orderFrontRegardless];
    }
    focus_darwin_window(window, !window->screenshot_window);
    if (!window->closed && window->window.isKeyWindow) {
      emit_focus(window, true);
    }
    if (!window->closed && window->screenshot_window) {
      arm_screenshot_focus_handoff(window);
      wox_darwin_log_window_state("editor_shown", window, [NSString stringWithFormat:@"firstResponderView=%d", window->window.firstResponder == window->view ? 1 : 0]);
    }
  });
  return result;
}

int32_t wox_darwin_prefers_reduced_motion(void) {
  return [[NSWorkspace sharedWorkspace] accessibilityDisplayShouldReduceMotion] ? 1 : 0;
}
