//go:build linux

#include "native_linux.h"
#include "native_font_weight.h"
#include "native_linux_desktop.h"
#include "popup_linux_wayland.h"

#include <gtk/gtk.h>
#include <gio/gio.h>
#include <epoxy/gl.h>
#include "moving_sprites_linux.h"
#include <pango/pangocairo.h>

#ifdef GDK_WINDOWING_WAYLAND
#include <gdk/gdkwayland.h>
#include "relative-pointer-unstable-v1-client-protocol.h"
#endif

#include "native_linux_background_effect.h"

#ifdef GDK_WINDOWING_X11
#include <gdk/gdkx.h>
#include <X11/Xatom.h>
#include <X11/Xlib.h>
#endif

#include <dlfcn.h>
#include <math.h>
#include <pthread.h>
#include <stdbool.h>
#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

extern int32_t woxGoLinuxStart(uintptr_t context);
extern void woxGoLinuxCall(uintptr_t context);
extern void woxGoLinuxDisplayChanged(uintptr_t context);
extern void woxGoLinuxWindowDisplayChanged(uintptr_t context);
extern void woxGoLinuxBoundsChanged(uintptr_t context);
extern void woxGoLinuxFrame(uintptr_t context, float width, float height, int32_t pixel_width, int32_t pixel_height, float scale, int32_t supports_sprites);
extern void woxGoLinuxRenderTrace(const char *message);
extern void woxGoLinuxInfo(const char *message);
extern int32_t woxGoLinuxWindowUsesLayerShell(int32_t wayland);
extern int32_t woxGoLinuxDesktopWindowUsesLayerShell(int32_t wayland);
extern void woxGoLinuxLayerShellLoadFailed(const char *reason);
extern char *woxGoLinuxWindowLayerNamespace(int32_t wayland);
extern void woxGoLinuxFocus(uintptr_t context, uint64_t epoch, int32_t active);
extern void woxGoLinuxDestroyed(uintptr_t context, uint64_t epoch, int32_t active);
extern int32_t woxGoLinuxCloseRequested(uintptr_t context);
extern int32_t woxGoLinuxKey(uintptr_t context, const char *key, uint8_t modifiers, int32_t down, int32_t repeat, int32_t composing);
extern void woxGoLinuxWebViewMessage(uintptr_t context, const char *message);
extern void woxGoLinuxWebViewEscapeDiagnostic(uintptr_t context, const char *detail);
extern void woxGoLinuxTextInput(uintptr_t context, uint8_t kind, const char *text);
extern void woxGoLinuxPointer(uintptr_t context, uint8_t kind, float x, float y, uint8_t button, float scroll_x, float scroll_y, double wheel_ticks, uint8_t smooth, uint8_t modifiers);
extern void woxGoLinuxObservePointer(uintptr_t context, float desktop_x, float desktop_y, int32_t inside);
extern void woxGoLinuxFileDrop(uintptr_t context, const char *paths);
extern int32_t woxGoLinuxAccessibilityAction(uintptr_t context, uint64_t node_id, const char *action, const char *value);
extern void woxGoLinuxAccessibilityFlush(uintptr_t context);
extern void woxGoLinuxAccessibilityDrop(uintptr_t context);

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
  WOX_WINDOW_ROLE_APPLICATION = 1,
  WOX_WINDOW_ROLE_SCREENSHOT = 2,
  WOX_WINDOW_ROLE_DESKTOP = 3,
};

enum {
  WOX_LINUX_IMAGE_CACHE_MAX = 32,
  WOX_LINUX_TEXT_CACHE_MAX = 1024,
  WOX_LINUX_TEXT_CACHE_MAX_CHARS = 256,
};

// wox_linux_resize_grip is the logical edge width used for frameless resize,
// matching windowsResizeGrip. Undecorated GTK windows have no SSD borders.
static const int wox_linux_resize_grip = 10;

// wox_linux_window_corner_radius matches DefaultWindowCornerRadius when custom
// chrome does not author a radius. Windows and macOS clip the native surface to
// that shape; Linux has to punch the same silhouette into the presented alpha.
static const float wox_linux_window_corner_radius = 14.0f;

static const uint64_t wox_linux_image_cache_max_bytes = 8ULL * 1024ULL * 1024ULL;
static const uint64_t wox_linux_image_cache_max_entry_bytes = 1ULL * 1024ULL * 1024ULL;
static const uint64_t wox_linux_large_image_max_bytes = 32ULL * 1024ULL * 1024ULL;
static const uint64_t wox_linux_text_cache_max_bytes = 16ULL * 1024ULL * 1024ULL;
static const uint64_t wox_linux_text_cache_max_entry_bytes = 1ULL * 1024ULL * 1024ULL;

typedef struct {
  uint64_t image_id;
  uint64_t byte_size;
  uint64_t last_used;
  uint64_t generation;
  GLuint texture;
} WoxLinuxImageCacheEntry;

typedef struct {
  uint64_t hash;
  uint64_t byte_size;
  uint64_t last_used;
  uint64_t generation;
  GLuint texture;
  float font_size;
  float scale;
  int pixel_width;
  int pixel_height;
  uint8_t font_weight;
  uint8_t italic;
  char text[WOX_LINUX_TEXT_CACHE_MAX_CHARS + 1];
  char family[64];
} WoxLinuxTextCacheEntry;

// Two region-sized snapshots allow fading the new content without erasing glass.
// Entries are reused by nesting depth and released with the other renderer caches.
typedef struct {
  GLuint before, after;
  int before_width, before_height, after_width, after_height;
  int left, bottom, width, height;
  float transform[6];
  float polygon[8];
} WoxLinuxEdgeFade;

typedef struct {
  float transform[6];
  bool transform_initialized;
  GArray *clip_points;
  GArray *clip_planes;
  GLuint clip_buffer, clip_texture;
  size_t clip_buffer_bytes;
  GLint clip_plane_count;
  GArray *edge_fades;
  unsigned edge_fade_depth;
  GLuint edge_fade_program;
  GLuint rect_program;
  GLuint texture_program;
  GLuint vertex_array;
  WoxGLSprites sprites;
  bool sprites_disabled;
  GLuint frame_texture;
  GLuint frame_framebuffer;
  GLuint polygon_mask_texture;
  int polygon_mask_width;
  int polygon_mask_height;
  GLint default_framebuffer;
  int frame_width;
  int frame_height;
  int damage_left;
  int damage_bottom;
  int damage_width;
  int damage_height;
  GLint rect_viewport;
  GLint rect_bounds;
  GLint rect_color;
  GLint rect_radius;
  GLint rect_stroke_width;
  GLint rect_aa_pad;
  GLint rect_polygon;
  GLint rect_polygon_count;
  GLint texture_viewport;
  GLint texture_bounds;
  GLint texture_color;
  GLint texture_rotation;
  GLint texture_radius;
  GLint texture_source;
  GLuint blur_program;
  GLuint blur_blit_program;
  GLuint blur_compose_program;
  GLuint blur_framebuffer;
  GLuint blur_source_texture;
  GLuint blur_ping_texture;
  GLuint blur_pong_texture;
  int blur_source_width;
  int blur_source_height;
  int blur_ping_width;
  int blur_ping_height;
  int blur_pong_width;
  int blur_pong_height;
  GLint blur_size;
  GLint blit_size;
  GLint compose_blur_size;
  GLint blur_direction;
  GLint blur_sigma;
  GLint compose_viewport;
  GLint compose_rect;
  GLint compose_radius;
  GLint compose_source;
  GLint compose_scale;
  GLint compose_brightness;
  GLint compose_saturation;
  bool software_gl;
  unsigned text_trace_count;
  bool blur_unavailable;
  bool ready;
  bool frame_open;
  bool damage_active;
  bool clip_active;
  float clip_x;
  float clip_y;
  float clip_width;
  float clip_height;
  float logical_width;
  float logical_height;
  float scale;
  uint64_t context_generation;
  uint64_t last_presented_generation;
  WoxLinuxImageCacheEntry images[WOX_LINUX_IMAGE_CACHE_MAX];
  int32_t image_count;
  uint64_t image_bytes;
  uint64_t image_use_serial;
  GLuint cached_large_image;
  uint64_t cached_large_image_id;
  uint64_t cached_large_image_bytes;
  uint64_t cached_large_image_generation;
  bool large_image_used;
  bool large_image_retired;
  WoxLinuxTextCacheEntry *texts;
  int32_t text_count;
  uint64_t text_bytes;
  uint64_t text_use_serial;
} WoxLinuxRenderer;

struct WoxLinuxWindow {
  GtkWidget *window;
  GtkWidget *content_box;
  WoxLinuxWindow *top_accessory;
  WoxLinuxWindow *accessory_parent;
  bool accessory_embedded;
  float accessory_requested_height;
  int accessory_inset;
  GtkWidget *overlay;
  GtkWidget *gl_area;
  GtkWidget *overlay_gl_area;
  GtkWidget *accessibility_layer;
  GHashTable *web_view_cache;
  GHashTable *web_view_signatures;
  GHashTable *web_view_content_keys;
  GtkWidget *active_web_view;
  char *active_web_view_key;
  char *active_web_view_signature;
  char *active_web_view_content_key;
  GtkWidget *web_view_host;
  GdkRectangle overlay_occlusion;
  GtkIMContext *im_context;
  GHashTable *pressed_keys;
  WoxLinuxRenderer renderer;
  WoxLinuxRenderer overlay_renderer;
  WoxLinuxRenderer *active_renderer;
  GtkWidget *active_gl_area;
  GdkEvent *dispatching_pointer_event;
  bool embedded_surface_overlay_active;
  bool single_overlay_surface;
  bool forwarding_embedded_pointer;
  uintptr_t context;
  uint64_t epoch;
  // trace_frame_id correlates GTK callbacks and native framebuffer stages with Go frame metrics.
  uint64_t trace_frame_id;
  float preferred_width;
  float preferred_height;
  float preferred_x;
  float preferred_y;
  float aspect_ratio;
  float min_width;
  float min_height;
  double pointer_root_x;
  double pointer_root_y;
  double pointer_client_x;
  double pointer_client_y;
  guint32 pointer_time;
  bool visible;
  bool active;
  bool animation_frame_pending;
  guint animation_tick_id;
  guint sprite_tick_id;
  gint64 next_sprite_tick;
  bool sprite_render_pending, host_render_pending;
  bool hide_on_blur;
  bool native_dialog_active;
  bool nonactivating;
  bool anchored_popup;
  bool per_pixel_alpha;
  bool transparent;
  bool pointer_passthrough;
  bool application_window;
  bool screenshot_window;
  bool desktop_window;
  bool custom_window_chrome;
  bool background_blur_disabled;
  float corner_radius;
  bool topmost;
  bool layer_shell_enabled;
  bool fullscreen_requested;
  bool layer_surface_presented;
  void *background_effect;
  void *background_effect_surface;
  // Layer-shell surfaces are not xdg_toplevels, so gtk_window_begin_move_drag is a
  // no-op. Interactive moves rewrite overlay margins from pointer deltas instead.
  bool layer_move_active;
  bool layer_move_grabbed;
  guint layer_move_tick_id;
  void *layer_move_relative_pointer;
  float layer_move_pending_dx;
  float layer_move_pending_dy;
  double layer_move_last_local_x;
  double layer_move_last_local_y;
  bool layer_move_skip_sample;
  bool input_enabled;
  bool input_composing;
  bool ime_escape_down;
  bool active_web_view_transient;
  bool pointer_over_web_view;
  uint8_t pointer_cursor;
  // resize_cursor_active keeps the edge cursor from being overwritten by Go hover.
  bool resize_cursor_active;
  int resize_edge;
  // updating_accessibility swallows leave/enter while the mirror is reconciled.
  // Structural replacements still destroy widgets under the pointer and would
  // otherwise flicker the host cursor between text and default.
  bool updating_accessibility;
  char *web_view_cursor_name;
  char *action_hotkey_js;
  char action_hotkey_key[32];
  uint8_t action_hotkey_modifiers;
  bool has_preferred_position;
  bool presenting;
  bool rendering;
  guint invalidate_idle;
  guint interactive_idle;
  // overlay_frame_pending asks the idle below to clear the overlay. Embedded
  // content is already in that FBO, so a later clear would wipe it.
  bool overlay_frame_pending;
  bool overlay_has_content;
  guint overlay_present_idle;
  guint resource_trim;
  guint accessibility_idle;
  // accessibility_nodes keeps one GTK widget per accessibility id so scroll and
  // typing update the mirror in place instead of destroying it.
  GHashTable *accessibility_nodes;
  uint64_t accessibility_generation;
  bool accessibility_structure_changed;
  bool accessibility_cursor_refresh;
  bool closed;
  GdkRectangle input_cursor_rect;
  GdkRectangle last_im_cursor_rect;
  bool has_last_im_cursor_rect;
  WoxRendererResourceStats frame_resource_stats;
  uint64_t large_image_candidate_id;
  int32_t large_image_candidate_frames;
  int64_t large_image_create_ns[16];
  int32_t large_image_create_count;
  bool cache_large_images;
};

static pthread_t wox_linux_main_thread;
static gint wox_linux_runtime_running = 0;
static gint wox_linux_loop_active = 0;
static gboolean wox_linux_task_owned;
static gint wox_linux_window_count = 0;
static GList *linux_windows;
static bool wox_linux_render_trace_enabled = false;

void wox_linux_set_render_trace(int32_t enabled) {
  wox_linux_render_trace_enabled = enabled != 0;
}

// trace_linux_render keeps native diagnostics in Wox's configured log instead of stderr.
static void trace_linux_render(const char *format, ...) {
  if (!wox_linux_render_trace_enabled) {
    return;
  }
  va_list arguments;
  va_start(arguments, format);
  char *message = g_strdup_vprintf(format, arguments);
  va_end(arguments);
  if (message != NULL) {
    woxGoLinuxRenderTrace(message);
    g_free(message);
  }
}

static const char *linux_renderer_name(WoxLinuxWindow *window, WoxLinuxRenderer *renderer) {
  return window != NULL && renderer == &window->overlay_renderer ? "overlay" : "main";
}

// Must match util.LinuxDesktopAppID / util.LinuxDesktopWMClass.
#define WOX_LINUX_DEFAULT_APP_ID "io.github.WoxLauncher.Wox"
#define WOX_LINUX_DEFAULT_WM_CLASS "wox"

static char wox_linux_app_id[256];
static char wox_linux_wm_class[64];
static char wox_linux_icon_path[512];

// wox_linux_set_app_identity records the desktop id used for Wayland app_id,
// X11 WM_CLASS, and the installed icon before gtk_init.
void wox_linux_set_app_identity(const char *app_id, const char *wm_class, const char *icon_path) {
  if (app_id != NULL && app_id[0] != '\0') {
    g_strlcpy(wox_linux_app_id, app_id, sizeof(wox_linux_app_id));
  }
  if (wm_class != NULL && wm_class[0] != '\0') {
    g_strlcpy(wox_linux_wm_class, wm_class, sizeof(wox_linux_wm_class));
  }
  if (icon_path != NULL && icon_path[0] != '\0') {
    g_strlcpy(wox_linux_icon_path, icon_path, sizeof(wox_linux_icon_path));
  }
}

static const char *linux_app_id(void) {
  return wox_linux_app_id[0] != '\0' ? wox_linux_app_id : WOX_LINUX_DEFAULT_APP_ID;
}

static const char *linux_wm_class(void) {
  return wox_linux_wm_class[0] != '\0' ? wox_linux_wm_class : WOX_LINUX_DEFAULT_WM_CLASS;
}

static void apply_linux_app_identity(void) {
  // Plasma matches Wayland app_id to the desktop file name. prgname is the GTK3
  // default app_id, so a debug/AppImage basename would otherwise become a letter icon.
  g_set_prgname(linux_app_id());
  g_set_application_name("Wox");
  gdk_set_program_class(linux_wm_class());
}

static void apply_linux_app_icon(void) {
  gtk_window_set_default_icon_name(linux_app_id());
  // A NULL GError makes GTK print "Error loading icon from file" on stderr.
  // Skip a missing file; normal launches write it before gtk_init.
  if (wox_linux_icon_path[0] == '\0' || !g_file_test(wox_linux_icon_path, G_FILE_TEST_IS_REGULAR)) {
    return;
  }
  GError *error = NULL;
  if (!gtk_window_set_default_icon_from_file(wox_linux_icon_path, &error)) {
    g_clear_error(&error);
  }
}

static void apply_wayland_app_id(WoxLinuxWindow *window) {
#ifdef GDK_WINDOWING_WAYLAND
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  if (gdk_window == NULL || !GDK_IS_WAYLAND_WINDOW(gdk_window)) {
    return;
  }
  const char *app_id = g_object_get_data(G_OBJECT(window->window), "wox-wayland-app-id");
  gdk_wayland_window_set_application_id(gdk_window, app_id != NULL ? app_id : linux_app_id());
#else
  (void)window;
#endif
}

typedef GtkWidget *(*WoxWebKitViewNew)(void);
typedef GtkWidget *(*WoxWebKitViewNewWithManager)(gpointer manager);
typedef gpointer (*WoxWebKitUserContentManagerNew)(void);
typedef gpointer (*WoxWebKitUserStyleSheetNew)(const gchar *source, int injected_frames, int level, const gchar *const *allow_list, const gchar *const *block_list);
typedef void (*WoxWebKitUserContentManagerAddStyleSheet)(gpointer manager, gpointer style_sheet);
typedef void (*WoxWebKitUserStyleSheetUnref)(gpointer style_sheet);
typedef gpointer (*WoxWebKitUserScriptNew)(const gchar *source, int injected_frames, int injection_time, const gchar *const *allow_list, const gchar *const *block_list);
typedef void (*WoxWebKitUserContentManagerAddScript)(gpointer manager, gpointer script);
typedef void (*WoxWebKitUserScriptUnref)(gpointer script);
typedef gboolean (*WoxWebKitRegisterScriptMessageHandler)(gpointer manager, const gchar *name);
typedef void (*WoxWebKitViewLoadURI)(gpointer web_view, const gchar *uri);
typedef void (*WoxWebKitViewLoadHTML)(gpointer web_view, const gchar *content, const gchar *base_uri);
typedef void (*WoxWebKitViewSetBackgroundColor)(gpointer web_view, const GdkRGBA *color);
typedef gpointer (*WoxWebKitViewGetSettings)(gpointer web_view);
typedef gpointer (*WoxWebKitViewGetUserContentManager)(gpointer web_view);
typedef void (*WoxWebKitSettingsSetUserAgent)(gpointer settings, const gchar *user_agent);
typedef gpointer (*WoxWebKitJavascriptResultGetJSValue)(gpointer javascript_result);
typedef gchar *(*WoxJSCValueToString)(gpointer value);
typedef void (*WoxWebKitViewRunJavaScript)(gpointer web_view, const gchar *script, gpointer cancellable, gpointer callback, gpointer user_data);

typedef struct {
  void *library;
  WoxWebKitViewNew view_new;
  WoxWebKitViewNewWithManager view_new_with_manager;
  WoxWebKitUserContentManagerNew manager_new;
  WoxWebKitUserStyleSheetNew style_sheet_new;
  WoxWebKitUserContentManagerAddStyleSheet manager_add_style_sheet;
  WoxWebKitUserStyleSheetUnref style_sheet_unref;
  WoxWebKitUserScriptNew script_new;
  WoxWebKitUserContentManagerAddScript manager_add_script;
  WoxWebKitUserScriptUnref script_unref;
  WoxWebKitRegisterScriptMessageHandler register_script_message_handler;
  WoxWebKitViewLoadURI load_uri;
  WoxWebKitViewLoadHTML load_html;
  WoxWebKitViewSetBackgroundColor set_background_color;
  WoxWebKitViewGetSettings get_settings;
  WoxWebKitViewGetUserContentManager get_user_content_manager;
  WoxWebKitSettingsSetUserAgent set_user_agent;
  WoxWebKitJavascriptResultGetJSValue javascript_result_get_js_value;
  WoxJSCValueToString jsc_value_to_string;
  WoxWebKitViewRunJavaScript run_javascript;
 gpointer (*run_javascript_finish)(gpointer, gpointer, GError **);
 void (*javascript_result_unref)(gpointer);
  bool initialized;
  bool available;
} WoxWebKitRuntime;

static WoxWebKitRuntime wox_webkit;

static void *load_webkit_symbol(const char *name) {
  return wox_webkit.library != NULL ? dlsym(wox_webkit.library, name) : NULL;
}

// ensure_webkit keeps WebKitGTK optional at build time while using the system engine when installed.
static bool ensure_webkit(void) {
  if (wox_webkit.initialized) {
    return wox_webkit.available;
  }
  wox_webkit.initialized = true;
  const char *libraries[] = {"libwebkit2gtk-4.1.so.0", "libwebkit2gtk-4.0.so.37", NULL};
  for (int index = 0; libraries[index] != NULL && wox_webkit.library == NULL; index++) {
    wox_webkit.library = dlopen(libraries[index], RTLD_NOW | RTLD_LOCAL);
  }
  if (wox_webkit.library == NULL) {
    return false;
  }
  wox_webkit.view_new = (WoxWebKitViewNew)load_webkit_symbol("webkit_web_view_new");
  wox_webkit.view_new_with_manager = (WoxWebKitViewNewWithManager)load_webkit_symbol("webkit_web_view_new_with_user_content_manager");
  wox_webkit.manager_new = (WoxWebKitUserContentManagerNew)load_webkit_symbol("webkit_user_content_manager_new");
  wox_webkit.style_sheet_new = (WoxWebKitUserStyleSheetNew)load_webkit_symbol("webkit_user_style_sheet_new");
  wox_webkit.manager_add_style_sheet = (WoxWebKitUserContentManagerAddStyleSheet)load_webkit_symbol("webkit_user_content_manager_add_style_sheet");
  wox_webkit.style_sheet_unref = (WoxWebKitUserStyleSheetUnref)load_webkit_symbol("webkit_user_style_sheet_unref");
  wox_webkit.script_new = (WoxWebKitUserScriptNew)load_webkit_symbol("webkit_user_script_new");
  wox_webkit.manager_add_script = (WoxWebKitUserContentManagerAddScript)load_webkit_symbol("webkit_user_content_manager_add_script");
  wox_webkit.script_unref = (WoxWebKitUserScriptUnref)load_webkit_symbol("webkit_user_script_unref");
  wox_webkit.register_script_message_handler = (WoxWebKitRegisterScriptMessageHandler)load_webkit_symbol("webkit_user_content_manager_register_script_message_handler");
  wox_webkit.load_uri = (WoxWebKitViewLoadURI)load_webkit_symbol("webkit_web_view_load_uri");
  wox_webkit.load_html = (WoxWebKitViewLoadHTML)load_webkit_symbol("webkit_web_view_load_html");
  wox_webkit.set_background_color = (WoxWebKitViewSetBackgroundColor)load_webkit_symbol("webkit_web_view_set_background_color");
  wox_webkit.get_settings = (WoxWebKitViewGetSettings)load_webkit_symbol("webkit_web_view_get_settings");
  wox_webkit.get_user_content_manager = (WoxWebKitViewGetUserContentManager)load_webkit_symbol("webkit_web_view_get_user_content_manager");
  wox_webkit.set_user_agent = (WoxWebKitSettingsSetUserAgent)load_webkit_symbol("webkit_settings_set_user_agent");
  wox_webkit.javascript_result_get_js_value = (WoxWebKitJavascriptResultGetJSValue)load_webkit_symbol("webkit_javascript_result_get_js_value");
  wox_webkit.jsc_value_to_string = (WoxJSCValueToString)load_webkit_symbol("jsc_value_to_string");
  wox_webkit.run_javascript = (WoxWebKitViewRunJavaScript)load_webkit_symbol("webkit_web_view_run_javascript");
  wox_webkit.run_javascript_finish = (gpointer (*)(gpointer, gpointer, GError **))load_webkit_symbol("webkit_web_view_run_javascript_finish");
  wox_webkit.javascript_result_unref = (void (*)(gpointer))load_webkit_symbol("webkit_javascript_result_unref");
  wox_webkit.available = wox_webkit.view_new != NULL && wox_webkit.load_uri != NULL && wox_webkit.load_html != NULL &&
                         wox_webkit.get_settings != NULL && wox_webkit.set_user_agent != NULL;
  if (!wox_webkit.available) {
    dlclose(wox_webkit.library);
    memset(&wox_webkit, 0, sizeof(wox_webkit));
    wox_webkit.initialized = true;
  }
  return wox_webkit.available;
}

// apply_linux_cursor_to_gdk_window walks entry/button inner surfaces that keep their own cursors.
static void apply_linux_cursor_to_gdk_window(GdkWindow *gdk_window, GdkCursor *cursor) {
  if (gdk_window == NULL) {
    return;
  }
  gdk_window_set_cursor(gdk_window, cursor);
  GList *children = gdk_window_get_children(gdk_window);
  for (GList *item = children; item != NULL; item = item->next) {
    apply_linux_cursor_to_gdk_window(GDK_WINDOW(item->data), cursor);
  }
  g_list_free(children);
}

// apply_linux_cursor_to_widget covers GTK accessibility mirrors, including GtkEntry's text window.
static void apply_linux_cursor_to_widget(GtkWidget *widget, GdkCursor *cursor) {
  if (widget == NULL) {
    return;
  }
  apply_linux_cursor_to_gdk_window(gtk_widget_get_window(widget), cursor);
  if (!GTK_IS_CONTAINER(widget)) {
    return;
  }
  GList *children = gtk_container_get_children(GTK_CONTAINER(widget));
  for (GList *item = children; item != NULL; item = item->next) {
    apply_linux_cursor_to_widget(GTK_WIDGET(item->data), cursor);
  }
  g_list_free(children);
}

// apply_linux_cursor_name mirrors one cursor across every GDK window that may own pointer input.
static int32_t apply_linux_cursor_name(WoxLinuxWindow *window, const char *cursor_name) {
  if (window == NULL || window->closed) {
    return -1;
  }
  GdkWindow *content_window = gtk_widget_get_window(window->gl_area);
  GdkWindow *overlay_window = window->overlay_gl_area != NULL ? gtk_widget_get_window(window->overlay_gl_area) : NULL;
  GdkWindow *top_level_window = gtk_widget_get_window(window->window);
  GdkDisplay *display = top_level_window != NULL ? gdk_window_get_display(top_level_window) : NULL;
  if (content_window == NULL || top_level_window == NULL || display == NULL) {
    return -1;
  }
  GdkCursor *native_cursor = NULL;
  if (g_strcmp0(cursor_name, "none") == 0) {
    native_cursor = gdk_cursor_new_for_display(display, GDK_BLANK_CURSOR);
  } else {
    native_cursor = gdk_cursor_new_from_name(display, cursor_name != NULL ? cursor_name : "default");
  }
  if (native_cursor == NULL && g_strcmp0(cursor_name, "zoom-in") == 0) {
    native_cursor = gdk_cursor_new_for_display(display, GDK_HAND2);
  }
  if (native_cursor == NULL) {
    native_cursor = gdk_cursor_new_for_display(display, g_strcmp0(cursor_name, "text") == 0 ? GDK_XTERM : GDK_LEFT_PTR);
  }
  if (native_cursor == NULL) {
    return -1;
  }
  // The transparent overlay owns real pointer input, so every possible GDK target mirrors the page cursor.
  gdk_window_set_cursor(content_window, native_cursor);
  if (overlay_window != NULL && overlay_window != content_window) {
    gdk_window_set_cursor(overlay_window, native_cursor);
  }
  if (top_level_window != content_window && top_level_window != overlay_window) {
    gdk_window_set_cursor(top_level_window, native_cursor);
  }
  // GtkEntry accessibility mirrors cover the query box, including the trailing
  // window-drag strip. Without this they keep the native I-beam and fight the host cursor.
  apply_linux_cursor_to_widget(window->accessibility_layer, native_cursor);
  g_object_unref(native_cursor);
  return 0;
}

// apply_linux_pointer_cursor lets the active page cursor override the Go-rendered host cursor.
static int32_t apply_linux_pointer_cursor(WoxLinuxWindow *window) {
  if (window != NULL && window->resize_cursor_active) {
    return 0;
  }
  static const char *const host_cursor_names[] = {
      "default",
      "text",
      "move",
      "crosshair",
      "ew-resize",
      "ns-resize",
      "nwse-resize",
      "nesw-resize",
      "pointer",
      "none",
      "grab",
      "zoom-in",
  };
  uint8_t host_cursor = window->pointer_cursor;
  const char *host_cursor_name = host_cursor < sizeof(host_cursor_names) / sizeof(host_cursor_names[0]) ? host_cursor_names[host_cursor] : "default";
  const char *cursor_name = window->pointer_over_web_view && window->web_view_cursor_name != NULL
                                ? window->web_view_cursor_name
                                : host_cursor_name;
  return apply_linux_cursor_name(window, cursor_name);
}

// web_view_cursor_script reports computed CSS cursors because the transparent overlay owns native hit testing.
static const char *web_view_cursor_script(void) {
  return "(()=>{if(window.__woxCursorBridgeInstalled__)return;window.__woxCursorBridgeInstalled__=true;let last='';"
         "const allowed=new Set(['auto','default','none','context-menu','help','pointer','progress','wait','cell','crosshair','text','vertical-text','alias','copy','move','no-drop','not-allowed','grab','grabbing','all-scroll','col-resize','row-resize','n-resize','e-resize','s-resize','w-resize','ne-resize','nw-resize','se-resize','sw-resize','ew-resize','ns-resize','nesw-resize','nwse-resize','zoom-in','zoom-out']);"
         "const publish=e=>{const n=e.target&&e.target.nodeType===1?e.target:document.documentElement;if(!n)return;const raw=getComputedStyle(n).cursor||'auto';const fallback=raw.split(',').pop().trim();const value=allowed.has(fallback)?fallback:'default';if(value===last)return;last=value;window.webkit.messageHandlers.woxWebViewCursor.postMessage(value)};"
         "document.addEventListener('mousemove',publish,true);document.addEventListener('mouseover',publish,true)})()";
}

// on_webview_cursor_message ignores cached views and applies cursor updates only from the active WebView.
static void on_webview_cursor_message(gpointer manager, gpointer javascript_result, gpointer data) {
  WoxLinuxWindow *window = data;
  if (window == NULL || window->closed || window->active_web_view == NULL || wox_webkit.get_user_content_manager == NULL ||
      wox_webkit.get_user_content_manager(window->active_web_view) != manager ||
      wox_webkit.javascript_result_get_js_value == NULL || wox_webkit.jsc_value_to_string == NULL) {
    return;
  }
  gpointer value = wox_webkit.javascript_result_get_js_value(javascript_result);
  gchar *cursor_name = value != NULL ? wox_webkit.jsc_value_to_string(value) : NULL;
  if (cursor_name == NULL) {
    return;
  }
  g_free(window->web_view_cursor_name);
  window->web_view_cursor_name = cursor_name;
  if (window->pointer_over_web_view) {
    apply_linux_pointer_cursor(window);
  }
}

static void on_webview_message(gpointer manager, gpointer result, gpointer data) {
  WoxLinuxWindow *window = data;
  if (window == NULL || window->closed || window->context == 0 || window->active_web_view == NULL ||
      wox_webkit.get_user_content_manager == NULL || wox_webkit.get_user_content_manager(window->active_web_view) != manager ||
      wox_webkit.javascript_result_get_js_value == NULL || wox_webkit.jsc_value_to_string == NULL) return;
  gpointer value = wox_webkit.javascript_result_get_js_value(result);
  gchar *message = value != NULL ? wox_webkit.jsc_value_to_string(value) : NULL;
  if (message != NULL) { woxGoLinuxWebViewMessage(window->context, message); g_free(message); }
}

static void on_webview_script_message(gpointer manager, gpointer javascript_result, gpointer data) {
  (void)manager;
  (void)javascript_result;
  WoxLinuxWindow *window = data;
  if (window != NULL && !window->closed && window->context != 0) {
    gtk_widget_grab_focus(window->gl_area);
    woxGoLinuxWebViewEscapeDiagnostic(window->context, gtk_widget_has_focus(window->gl_area) ? "native-focus-restored" : "native-focus-missing");
    int32_t handled = woxGoLinuxKey(window->context, "escape", 0, 1, 0, 0);
    woxGoLinuxWebViewEscapeDiagnostic(window->context, handled != 0 ? "host-dispatch handled=true" : "host-dispatch handled=false");
  }
}

static void on_webview_escape_dom_changed_message(gpointer manager, gpointer javascript_result, gpointer data) {
  (void)manager;
  (void)javascript_result;
  WoxLinuxWindow *window = data;
  if (window != NULL && !window->closed && window->context != 0) {
    woxGoLinuxWebViewEscapeDiagnostic(window->context, "page-dom-changed");
  }
}

static void on_webview_escape_focus_changed_message(gpointer manager, gpointer javascript_result, gpointer data) {
  (void)manager;
  (void)javascript_result;
  WoxLinuxWindow *window = data;
  if (window != NULL && !window->closed && window->context != 0) {
    woxGoLinuxWebViewEscapeDiagnostic(window->context, "page-focus-changed");
  }
}

static void on_webview_escape_forwarded_message(gpointer manager, gpointer javascript_result, gpointer data) {
  (void)manager;
  (void)javascript_result;
  WoxLinuxWindow *window = data;
  if (window != NULL && !window->closed && window->context != 0) {
    woxGoLinuxWebViewEscapeDiagnostic(window->context, "page-forwarded");
  }
}

static void on_webview_escape_prevented_no_change_forwarded_message(gpointer manager, gpointer javascript_result, gpointer data) {
  (void)manager;
  (void)javascript_result;
  WoxLinuxWindow *window = data;
  if (window != NULL && !window->closed && window->context != 0) {
    woxGoLinuxWebViewEscapeDiagnostic(window->context, "page-prevented-no-change-forwarded");
  }
}

static void on_webview_action_panel_message(gpointer manager, gpointer javascript_result, gpointer data) {
  WoxLinuxWindow *window = data;
  if (window == NULL || window->closed || window->context == 0 || window->active_web_view == NULL ||
      wox_webkit.get_user_content_manager == NULL || wox_webkit.get_user_content_manager(window->active_web_view) != manager ||
      wox_webkit.javascript_result_get_js_value == NULL || wox_webkit.jsc_value_to_string == NULL) {
    return;
  }
  gpointer value = wox_webkit.javascript_result_get_js_value(javascript_result);
  gchar *key = value != NULL ? wox_webkit.jsc_value_to_string(value) : NULL;
  if (key == NULL) {
    return;
  }
  if (strcmp(key, ",") == 0 || strcmp(key, "w") == 0) {
    woxGoLinuxKey(window->context, key, WOX_KEY_MODIFIER_CONTROL, 1, 0, 0);
  } else if (strcmp(key, "action-panel") == 0 && window->action_hotkey_key[0] != '\0') {
    gtk_widget_grab_focus(window->gl_area);
    woxGoLinuxKey(window->context, window->action_hotkey_key, window->action_hotkey_modifiers, 1, 0, 0);
  }
  g_free(key);
}

static const char *const wox_webview_radius_key = "wox-webview-corner-radius";
static const char *const wox_webview_css_key = "wox-webview-corner-css";

// rounded_rect_region builds a mask in the supplied coordinate space. GTK CSS
// alone does not clip native child windows or the top-level window silhouette.
static cairo_region_t *rounded_rect_region(int width, int height, float radius) {
  if (width <= 0 || height <= 0) {
    return cairo_region_create();
  }
  radius = fmaxf(0.0f, fminf(radius, fminf((float)width, (float)height) * 0.5f));
  if (radius <= 0.0f) {
    cairo_rectangle_int_t rect = {.x = 0, .y = 0, .width = width, .height = height};
    return cairo_region_create_rectangle(&rect);
  }
  cairo_surface_t *surface = cairo_image_surface_create(CAIRO_FORMAT_A8, width, height);
  cairo_t *cr = cairo_create(surface);
  cairo_new_sub_path(cr);
  cairo_arc(cr, width - radius, radius, radius, -G_PI_2, 0);
  cairo_arc(cr, width - radius, height - radius, radius, 0, G_PI_2);
  cairo_arc(cr, radius, height - radius, radius, G_PI_2, G_PI);
  cairo_arc(cr, radius, radius, radius, G_PI, 3 * G_PI_2);
  cairo_close_path(cr);
  cairo_set_source_rgba(cr, 1.0, 1.0, 1.0, 1.0);
  cairo_fill(cr);
  cairo_destroy(cr);
  cairo_region_t *region = gdk_cairo_region_create_from_surface(surface);
  cairo_surface_destroy(surface);
  return region;
}

static float stored_web_view_corner_radius(GtkWidget *web_view) {
  float *stored = g_object_get_data(G_OBJECT(web_view), wox_webview_radius_key);
  return stored != NULL ? *stored : 0.0f;
}

static void store_web_view_corner_radius(GtkWidget *web_view, float radius) {
  float *stored = g_new(float, 1);
  *stored = fmaxf(0.0f, radius);
  g_object_set_data_full(G_OBJECT(web_view), wox_webview_radius_key, stored, g_free);
}

static void apply_web_view_shape(WoxLinuxWindow *window, GtkWidget *web_view) {
  float radius = stored_web_view_corner_radius(web_view);
  GtkStyleContext *style = gtk_widget_get_style_context(web_view);
  GtkCssProvider *provider = g_object_get_data(G_OBJECT(web_view), wox_webview_css_key);
  if (provider == NULL) {
    provider = gtk_css_provider_new();
    gtk_style_context_add_class(style, "wox-webview-preview");
    gtk_style_context_add_provider(style, GTK_STYLE_PROVIDER(provider), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
    g_object_set_data_full(G_OBJECT(web_view), wox_webview_css_key, provider, g_object_unref);
  }
  char *css = g_strdup_printf(".wox-webview-preview { border-radius: %.2fpx; }", radius);
  gtk_css_provider_load_from_data(provider, css, -1, NULL);
  g_free(css);

  if (!gtk_widget_get_realized(web_view)) {
    return;
  }
  GdkWindow *gdk_window = gtk_widget_get_window(web_view);
  if (gdk_window == NULL) {
    return;
  }
  cairo_region_t *region = rounded_rect_region(gdk_window_get_width(gdk_window), gdk_window_get_height(gdk_window), radius);
  if (window->single_overlay_surface) {
    wox_linux_desktop_shape_webview_host(web_view, region, window->overlay_occlusion);
  } else {
    gtk_widget_shape_combine_region(web_view, region);
  }
  cairo_region_destroy(region);
}

static void on_web_view_realize(GtkWidget *web_view, gpointer data) {
  apply_web_view_shape(data, web_view);
}

static void on_web_view_size_allocate(GtkWidget *web_view, GtkAllocation *allocation, gpointer data) {
  (void)allocation;
  apply_web_view_shape(data, web_view);
}

static void inject_linux_webview_action_hotkey(WoxLinuxWindow *window) {
  if (window == NULL || window->closed || window->active_web_view == NULL || wox_webkit.run_javascript == NULL) {
    return;
  }
  const char *script = window->action_hotkey_js != NULL && window->action_hotkey_js[0] != '\0' ? window->action_hotkey_js : "window.__woxActionHotkey=null";
  wox_webkit.run_javascript(window->active_web_view, script, NULL, NULL, NULL);
}

static void on_web_view_load_changed(GtkWidget *web_view, int load_event, gpointer data) {
  (void)web_view;
  if (load_event != 2) {
    return;
  }
  inject_linux_webview_action_hotkey(data);
}

static const char *linux_webview_shortcut_script(void) {
  return "(()=>{if(window.__woxLauncherShortcutsInstalled__)return;window.__woxLauncherShortcutsInstalled__=true;"
         "const woxKey=e=>{if(e.key===' ')return'space';const k=e.key.length===1?e.key.toLowerCase():e.key.toLowerCase();"
         "if(/^[0-9]$/.test(k)&&e.code==='Numpad'+k)return'numpad'+k;"
         "if(k==='arrowup')return'arrow-up';if(k==='arrowdown')return'arrow-down';if(k==='arrowleft')return'arrow-left';"
         "if(k==='arrowright')return'arrow-right';if(k==='pageup')return'page-up';if(k==='pagedown')return'page-down';"
         "if(k==='esc')return'escape';return k};"
         "document.addEventListener('keydown',e=>{if(e.isComposing)return;const a=window.__woxActionHotkey;const k=woxKey(e);"
         "if(e.ctrlKey&&!e.metaKey&&!e.altKey&&!e.shiftKey&&(k===','||k==='w')){"
         "e.preventDefault();e.stopImmediatePropagation();if(!e.repeat)window.webkit.messageHandlers.woxWebViewActionPanel.postMessage(k);return}"
         "if(e.repeat)return;"
         "if(a&&a.key&&k===a.key&&!!e.ctrlKey===!!a.ctrl&&!!e.metaKey===!!a.meta&&!!e.altKey===!!a.alt&&!!e.shiftKey===!!a.shift){"
         "e.preventDefault();e.stopImmediatePropagation();window.webkit.messageHandlers.woxWebViewActionPanel.postMessage('action-panel');return}"
         "if(e.key!=='Escape')return;const f=document.activeElement;let m=false;const o=new MutationObserver(()=>{m=true});"
         "if(document.documentElement)o.observe(document.documentElement,{attributes:true,childList:true,characterData:true,subtree:true});"
         "setTimeout(()=>{o.disconnect();const r=(f&&f!==document.activeElement)?'FocusChanged':m?'DomChanged':e.defaultPrevented?'PreventedNoChangeForwarded':'Forwarded';"
         "window.webkit.messageHandlers['woxWebViewEscape'+r].postMessage(r);if(r==='Forwarded'||r==='PreventedNoChangeForwarded')"
         "window.webkit.messageHandlers.woxWebViewPreview.postMessage('escape')},0)},true)})()";
}

static GtkWidget *create_web_view(WoxLinuxWindow *window, const char *inject_css, const char *user_agent) {
  GtkWidget *web_view = NULL;
  bool supports_manager = wox_webkit.manager_new != NULL && wox_webkit.view_new_with_manager != NULL;
  if (supports_manager) {
    gpointer manager = wox_webkit.manager_new();
    if (manager != NULL) {
      bool supports_styles = inject_css != NULL && inject_css[0] != '\0' && wox_webkit.style_sheet_new != NULL && wox_webkit.manager_add_style_sheet != NULL && wox_webkit.style_sheet_unref != NULL;
      if (supports_styles) {
        gpointer style_sheet = wox_webkit.style_sheet_new(inject_css, 0, 0, NULL, NULL);
        if (style_sheet != NULL) {
          wox_webkit.manager_add_style_sheet(manager, style_sheet);
          wox_webkit.style_sheet_unref(style_sheet);
        }
      }
      bool supports_scripts = wox_webkit.script_new != NULL && wox_webkit.manager_add_script != NULL && wox_webkit.script_unref != NULL && wox_webkit.register_script_message_handler != NULL;
      if (supports_scripts && wox_webkit.register_script_message_handler(manager, "woxMessage")) {
        g_signal_connect(manager, "script-message-received::woxMessage", G_CALLBACK(on_webview_message), window);
      }
      bool cursor_handler_registered = supports_scripts && wox_webkit.get_user_content_manager != NULL && wox_webkit.javascript_result_get_js_value != NULL && wox_webkit.jsc_value_to_string != NULL &&
                                       wox_webkit.register_script_message_handler(manager, "woxWebViewCursor");
      bool handlers_registered = supports_scripts &&
                                 wox_webkit.register_script_message_handler(manager, "woxWebViewPreview") &&
                                 wox_webkit.register_script_message_handler(manager, "woxWebViewActionPanel") &&
                                 wox_webkit.register_script_message_handler(manager, "woxWebViewEscapeFocusChanged") &&
                                 wox_webkit.register_script_message_handler(manager, "woxWebViewEscapeDomChanged") &&
                                 wox_webkit.register_script_message_handler(manager, "woxWebViewEscapePreventedNoChangeForwarded") &&
                                 wox_webkit.register_script_message_handler(manager, "woxWebViewEscapeForwarded");
      if (handlers_registered) {
        // Global page routers may always prevent Escape, so only an observable page transition claims it.
        gpointer script = wox_webkit.script_new(linux_webview_shortcut_script(), 0, 0, NULL, NULL);
        if (script != NULL) {
          wox_webkit.manager_add_script(manager, script);
          wox_webkit.script_unref(script);
          g_signal_connect(manager, "script-message-received::woxWebViewPreview", G_CALLBACK(on_webview_script_message), window);
          g_signal_connect(manager, "script-message-received::woxWebViewActionPanel", G_CALLBACK(on_webview_action_panel_message), window);
          g_signal_connect(manager, "script-message-received::woxWebViewEscapeFocusChanged", G_CALLBACK(on_webview_escape_focus_changed_message), window);
          g_signal_connect(manager, "script-message-received::woxWebViewEscapeDomChanged", G_CALLBACK(on_webview_escape_dom_changed_message), window);
          g_signal_connect(manager, "script-message-received::woxWebViewEscapePreventedNoChangeForwarded", G_CALLBACK(on_webview_escape_prevented_no_change_forwarded_message), window);
          g_signal_connect(manager, "script-message-received::woxWebViewEscapeForwarded", G_CALLBACK(on_webview_escape_forwarded_message), window);
        }
      }
      if (cursor_handler_registered) {
        gpointer cursor_script = wox_webkit.script_new(web_view_cursor_script(), 0, 0, NULL, NULL);
        if (cursor_script != NULL) {
          wox_webkit.manager_add_script(manager, cursor_script);
          wox_webkit.script_unref(cursor_script);
          g_signal_connect(manager, "script-message-received::woxWebViewCursor", G_CALLBACK(on_webview_cursor_message), window);
        }
      }
      web_view = wox_webkit.view_new_with_manager(manager);
      g_object_unref(manager);
    }
  }
  if (web_view == NULL) {
    web_view = wox_webkit.view_new();
  }
  if (web_view != NULL) {
    // Let transparent HTML reveal the Wox surface beneath the WebView.
    if (wox_webkit.set_background_color != NULL) {
      const GdkRGBA transparent = {0, 0, 0, 0};
      wox_webkit.set_background_color(web_view, &transparent);
    }
    if (user_agent[0] != '\0') {
      gpointer settings = wox_webkit.get_settings(web_view);
      if (settings == NULL) {
        gtk_widget_destroy(web_view);
        return NULL;
      }
      wox_webkit.set_user_agent(settings, user_agent);
    }
    g_object_ref_sink(web_view);
    gtk_widget_set_no_show_all(web_view, TRUE);
    if (!window->single_overlay_surface) {
      gtk_widget_set_halign(web_view, GTK_ALIGN_START);
      gtk_widget_set_valign(web_view, GTK_ALIGN_START);
      g_signal_connect(web_view, "realize", G_CALLBACK(on_web_view_realize), window);
      g_signal_connect(web_view, "size-allocate", G_CALLBACK(on_web_view_size_allocate), window);
    }
    g_signal_connect(web_view, "load-changed", G_CALLBACK(on_web_view_load_changed), window);
  }
  return web_view;
}

static void clear_active_web_view(WoxLinuxWindow *window, bool remove_from_parent) {
  if (window->active_web_view != NULL) {
    if (remove_from_parent && gtk_widget_get_parent(window->active_web_view) != NULL) {
      gtk_container_remove(GTK_CONTAINER(gtk_widget_get_parent(window->active_web_view)), window->active_web_view);
      if (window->web_view_host != NULL) gtk_widget_hide(window->web_view_host);
    }
    if (window->active_web_view_transient) {
      g_object_unref(window->active_web_view);
    }
  }
  window->active_web_view = NULL;
  window->active_web_view_transient = false;
  g_clear_pointer(&window->active_web_view_key, g_free);
  g_clear_pointer(&window->active_web_view_signature, g_free);
  g_clear_pointer(&window->active_web_view_content_key, g_free);
  window->pointer_over_web_view = false;
  g_clear_pointer(&window->web_view_cursor_name, g_free);
  apply_linux_pointer_cursor(window);
}

#include "drawing_transform_linux.h"

static const char *const rect_vertex_source =
    "#version 330 core\n"
    "uniform vec2 u_viewport;\n"
    "uniform vec4 u_rect;\n"
    "uniform float u_aa_pad;\n"
    "uniform mat3 u_transform = mat3(1.0);\n"
    "out vec2 v_local;\n"
    "out vec2 v_target;\n"
    "void main() {\n"
    "  vec2 corners[4] = vec2[4](vec2(0.0, 0.0), vec2(1.0, 0.0), vec2(0.0, 1.0), vec2(1.0, 1.0));\n"
    "  vec2 corner = corners[gl_VertexID];\n"
    // The coverage ramp extends outside the shape. A quad that matches u_rect
    // discards it, so a 1px inset shadow pops as the launcher resizes.
    "  vec2 pad = vec2(max(u_aa_pad, 0.0));\n"
    "  vec2 point = u_rect.xy - pad + corner * (u_rect.zw + pad * 2.0);\n"
    "  v_local = point - u_rect.xy;\n"
    "  v_target = (u_transform * vec3(point, 1.0)).xy;\n"
    "  gl_Position = vec4(v_target.x / u_viewport.x * 2.0 - 1.0, 1.0 - v_target.y / u_viewport.y * 2.0, 0.0, 1.0);\n"
    "}\n";

static const char *const edge_fade_fragment_source =
    "#version 330 core\n"
    WOX_GL_CLIP_SOURCE
    "uniform sampler2D u_before, u_after;\n"
    "uniform vec2 u_origin, u_fades;\n"
    "uniform float u_opacity;\n"
    "uniform vec4 u_rect;\n"
    "in vec2 v_local;\n"
    "out vec4 frag_color;\n"
    "void main() {\n"
    "  if (!wox_inside_clip()) discard;\n"
    "  float alpha = 1.0;\n"
    "  if (u_fades.x > 0.0) alpha = min(alpha, v_local.y / u_fades.x);\n"
    "  if (u_fades.y > 0.0) alpha = min(alpha, (u_rect.w - v_local.y) / u_fades.y);\n"
    "  ivec2 pixel = ivec2(gl_FragCoord.xy - u_origin);\n"
    "  frag_color = mix(texelFetch(u_before, pixel, 0), texelFetch(u_after, pixel, 0), clamp(alpha, 0.0, 1.0) * u_opacity);\n"
    "}\n";

static const char *const rect_fragment_source =
    "#version 330 core\n"
    WOX_GL_CLIP_SOURCE
    "uniform vec4 u_rect;\n"
    "uniform vec4 u_color;\n"
    "uniform float u_radius;\n"
    "uniform float u_stroke_width;\n"
    "uniform vec2 u_polygon[16];\n"
    "uniform int u_polygon_count;\n"
    "in vec2 v_local;\n"
    "out vec4 fragment_color;\n"
    "float cross2(vec2 left, vec2 right) { return left.x * right.y - left.y * right.x; }\n"
    "void main() {\n"
    "  if (!wox_inside_clip()) discard;\n"
    "  if (u_polygon_count >= 3) {\n"
    "    float area = 0.0;\n"
    "    for (int index = 0; index < u_polygon_count; index++) {\n"
    "      area += cross2(u_polygon[index], u_polygon[(index + 1) % u_polygon_count]);\n"
    "    }\n"
    "    float orientation = area >= 0.0 ? 1.0 : -1.0;\n"
    "    vec2 point = u_rect.xy + v_local;\n"
    "    vec2 dpdx = dFdx(point);\n"
    "    vec2 dpdy = dFdy(point);\n"
    "    float distance_px = 1e20;\n"
    "    for (int index = 0; index < u_polygon_count; index++) {\n"
    "      vec2 start = u_polygon[index];\n"
    "      vec2 edge = u_polygon[(index + 1) % u_polygon_count] - start;\n"
    "      float edge_len = length(edge);\n"
    "      if (edge_len < 1e-5) continue;\n"
    "      vec2 normal = orientation * vec2(-edge.y, edge.x) / edge_len;\n"
    "      float pixel_step = max(length(vec2(dot(normal, dpdx), dot(normal, dpdy))), 0.0001);\n"
    "      distance_px = min(distance_px, dot(normal, point - start) / pixel_step);\n"
    "    }\n"
    "    fragment_color = u_color * smoothstep(-0.5, 0.5, distance_px);\n"
    "    return;\n"
    "  }\n"
    "  float radius = clamp(u_radius, 0.0, min(u_rect.z, u_rect.w) * 0.5);\n"
    "  vec2 half_size = u_rect.zw * 0.5;\n"
    "  vec2 edge = abs(v_local - half_size) - (half_size - radius);\n"
    "  float distance_value = length(max(edge, vec2(0.0))) + min(max(edge.x, edge.y), 0.0) - radius;\n"
    "  float antialias = max(fwidth(distance_value), 0.001);\n"
    "  float outer_coverage = 1.0 - smoothstep(-antialias * 0.5, antialias * 0.5, distance_value);\n"
    "  if (u_stroke_width <= 0.0) { fragment_color = u_color * outer_coverage; return; }\n"
    "  float inner_radius = max(radius - u_stroke_width, 0.0);\n"
    "  vec2 inner_half = max(half_size - u_stroke_width, vec2(0.0));\n"
    "  vec2 inner_edge = abs(v_local - half_size) - max(inner_half - inner_radius, vec2(0.0));\n"
    "  float inner_distance = length(max(inner_edge, vec2(0.0))) + min(max(inner_edge.x, inner_edge.y), 0.0) - inner_radius;\n"
    "  float inner_antialias = max(fwidth(inner_distance), 0.001);\n"
    "  float inner_coverage = 1.0 - smoothstep(-inner_antialias * 0.5, inner_antialias * 0.5, inner_distance);\n"
    "  float coverage = clamp(outer_coverage - inner_coverage, 0.0, 1.0);\n"
    "  fragment_color = u_color * coverage;\n"
    "}\n";

static const char *const texture_vertex_source =
    "#version 330 core\n"
    "uniform vec2 u_viewport;\n"
    "uniform vec4 u_rect;\n"
    "uniform float u_rotation;\n"
    "uniform mat3 u_transform = mat3(1.0);\n"
    "out vec2 v_uv;\n"
    "void main() {\n"
    "  vec2 corners[4] = vec2[4](vec2(0.0, 0.0), vec2(1.0, 0.0), vec2(0.0, 1.0), vec2(1.0, 1.0));\n"
    "  vec2 corner = corners[gl_VertexID];\n"
    "  vec2 local = (corner - vec2(0.5)) * u_rect.zw;\n"
    "  float cosine = cos(u_rotation);\n"
    "  float sine = sin(u_rotation);\n"
    "  vec2 point = u_rect.xy + u_rect.zw * 0.5 + mat2(cosine, sine, -sine, cosine) * local;\n"
    "  point = (u_transform * vec3(point, 1.0)).xy;\n"
    "  gl_Position = vec4(point.x / u_viewport.x * 2.0 - 1.0, 1.0 - point.y / u_viewport.y * 2.0, 0.0, 1.0);\n"
    "  v_uv = corner;\n"
    "}\n";

static const char *const texture_fragment_source =
    "#version 330 core\n"
    WOX_GL_CLIP_SOURCE
    "uniform sampler2D u_texture;\n"
    "uniform vec4 u_source;\n"
    "uniform vec4 u_color;\n"
    "uniform vec4 u_rect;\n"
    "uniform float u_radius;\n"
    "in vec2 v_uv;\n"
    "out vec4 fragment_color;\n"
    "void main() {\n"
    "  if (!wox_inside_clip()) discard;\n"
    "  float coverage = 1.0;\n"
    "  if (u_radius > 0.0) {\n"
    "    float radius = min(u_radius, min(u_rect.z, u_rect.w) * 0.5);\n"
    "    vec2 half_size = u_rect.zw * 0.5;\n"
    "    vec2 edge = abs(v_uv * u_rect.zw - half_size) - (half_size - radius);\n"
    "    float distance_value = length(max(edge, vec2(0.0))) + min(max(edge.x, edge.y), 0.0) - radius;\n"
    "    float antialias = max(fwidth(distance_value), 0.001);\n"
    "    coverage = 1.0 - smoothstep(-antialias * 0.5, antialias * 0.5, distance_value);\n"
    "  }\n"
    "  vec2 half_texel = min(0.5 / vec2(textureSize(u_texture, 0)), u_source.zw * 0.5);\n"
    "  vec2 uv = clamp(u_source.xy + v_uv * u_source.zw, u_source.xy + half_texel, u_source.xy + u_source.zw - half_texel);\n"
    "  fragment_color = texture(u_texture, uv) * u_color * coverage;\n"
    "}\n";

static const char *const blur_vertex_source =
    "#version 330 core\n"
    "out vec2 v_uv;\n"
    "void main() {\n"
    "  vec2 corners[4] = vec2[4](vec2(0.0, 0.0), vec2(1.0, 0.0), vec2(0.0, 1.0), vec2(1.0, 1.0));\n"
    "  vec2 corner = corners[gl_VertexID];\n"
    "  gl_Position = vec4(corner.x * 2.0 - 1.0, corner.y * 2.0 - 1.0, 0.0, 1.0);\n"
    "  v_uv = corner;\n"
    "}\n";

static const char *const blur_fragment_source =
    "#version 330 core\n"
    "uniform sampler2D u_texture;\n"
    "uniform ivec2 u_size;\n"
    "uniform vec2 u_direction;\n"
    "uniform float u_sigma;\n"
    "in vec2 v_uv;\n"
    "out vec4 fragment_color;\n"
    "void main() {\n"
    "  int radius = int(min(ceil(u_sigma * 3.0), 32.0));\n"
    "  float two_sigma_sq = 2.0 * u_sigma * u_sigma;\n"
    "  ivec2 pixel = ivec2(gl_FragCoord.xy);\n"
    "  if (two_sigma_sq < 0.0001) { fragment_color = texelFetch(u_texture, pixel, 0); return; }\n"
    "  vec4 color = vec4(0.0);\n"
    "  float weight_sum = 0.0;\n"
    "  for (int offset = -32; offset <= 32; offset++) {\n"
    "    if (offset < -radius || offset > radius) continue;\n"
    "    float weight = exp(-(float(offset) * float(offset)) / two_sigma_sq);\n"
    "    ivec2 sample_pixel = clamp(pixel + ivec2(u_direction) * offset, ivec2(0), u_size - 1);\n"
    "    color += texelFetch(u_texture, sample_pixel, 0) * weight;\n"
    "    weight_sum += weight;\n"
    "  }\n"
    "  fragment_color = color / max(weight_sum, 0.0001);\n"
    "}\n";

static const char *const blit_fragment_source =
    "#version 330 core\n"
    "uniform sampler2D u_texture;\n"
    "in vec2 v_uv;\n"
    "out vec4 fragment_color;\n"
    "uniform vec2 u_size;\n"
    "void main() { fragment_color = texture(u_texture, v_uv * u_size / vec2(textureSize(u_texture, 0))); }\n";

static const char *const compose_fragment_source =
    "#version 330 core\n"
    WOX_GL_CLIP_SOURCE
    "uniform sampler2D u_original;\n"
    "uniform sampler2D u_blurred;\n"
    "uniform vec2 u_blur_size;\n"
    "uniform float u_brightness;\n"
    "uniform float u_saturation;\n"
    "uniform vec4 u_rect;\n"
    "uniform float u_radius;\n"
    "uniform vec4 u_source;\n"
    "uniform float u_scale;\n"
    "in vec2 v_local;\n"
    "in vec2 v_target;\n"
    "out vec4 fragment_color;\n"
    "void main() {\n"
    "  if (!wox_inside_clip()) discard;\n"
    "  float radius = clamp(u_radius, 0.0, min(u_rect.z, u_rect.w) * 0.5);\n"
    "  vec2 half_size = u_rect.zw * 0.5;\n"
    "  vec2 edge = abs(v_local - half_size) - (half_size - radius);\n"
    "  float distance_value = length(max(edge, vec2(0.0))) + min(max(edge.x, edge.y), 0.0) - radius;\n"
    "  float antialias = max(fwidth(distance_value), 0.001);\n"
    "  float coverage = 1.0 - smoothstep(-antialias * 0.5, antialias * 0.5, distance_value);\n"
    "  vec2 pixel = v_target * u_scale;\n"
    "  vec2 uv = vec2((pixel.x - u_source.x) / u_source.z, 1.0 - (pixel.y - u_source.y) / u_source.w);\n"
    // Clamp to the active subrect, not the storage edge of a larger previous panel.
    "  vec2 sample_pixel = clamp(uv * u_blur_size, vec2(0.5), u_blur_size - 0.5);\n"
    "  vec4 blurred = texture(u_blurred, sample_pixel / vec2(textureSize(u_blurred, 0)));\n"
    "  float luma = dot(blurred.rgb, vec3(0.2126, 0.7152, 0.0722));\n"
    "  blurred.rgb = clamp(mix(vec3(luma), blurred.rgb, u_saturation) * u_brightness, vec3(0.0), vec3(blurred.a));\n"
    "  ivec2 original = clamp(ivec2(uv * u_source.zw), ivec2(0), ivec2(u_source.zw) - 1);\n"
    "  fragment_color = mix(texelFetch(u_original, original, 0), blurred, coverage);\n"
    "}\n";

typedef void (*WoxMainFunction)(void *data);

typedef struct {
  GMutex mutex;
  GCond condition;
  bool done;
  WoxMainFunction function;
  void *data;
} WoxMainCall;

static void linux_ui_call_completed(void);

static bool is_main_thread(void) {
  return g_atomic_int_get(&wox_linux_runtime_running) != 0 && pthread_equal(pthread_self(), wox_linux_main_thread);
}

static gboolean execute_main_call(gpointer data) {
  WoxMainCall *call = data;
  call->function(call->data);
  linux_ui_call_completed();
  g_mutex_lock(&call->mutex);
  call->done = true;
  g_cond_signal(&call->condition);
  g_mutex_unlock(&call->mutex);
  return G_SOURCE_REMOVE;
}

// The UI thread's last native stage. Go stacks stop at gtk_main, so a stall is
// identified by whichever of these names is still current while callers wait.
// stage is always a string literal; the snapshot only reads that text.
static GMutex wox_linux_ui_stage_mutex;
static const char *wox_linux_ui_stage = "startup";
static gint64 wox_linux_ui_stage_us;
static int32_t wox_linux_ui_waiters;
static gint64 wox_linux_ui_backlog_us;
static uint64_t wox_linux_ui_completed_calls;

// Track continuous backlog separately from the native stage: rendering can keep
// changing stages while idle-priority UI calls never get a turn.
static void linux_ui_wait_started(void) {
  g_mutex_lock(&wox_linux_ui_stage_mutex);
  if (wox_linux_ui_waiters++ == 0) {
    wox_linux_ui_backlog_us = g_get_monotonic_time();
  }
  g_mutex_unlock(&wox_linux_ui_stage_mutex);
}

static void linux_ui_wait_finished(void) {
  g_mutex_lock(&wox_linux_ui_stage_mutex);
  if (--wox_linux_ui_waiters == 0) {
    wox_linux_ui_backlog_us = 0;
  }
  g_mutex_unlock(&wox_linux_ui_stage_mutex);
}

static void linux_ui_call_completed(void) {
  g_mutex_lock(&wox_linux_ui_stage_mutex);
  wox_linux_ui_completed_calls++;
  g_mutex_unlock(&wox_linux_ui_stage_mutex);
}

void wox_linux_note_stage(const char *stage) {
  g_mutex_lock(&wox_linux_ui_stage_mutex);
  wox_linux_ui_stage = stage;
  wox_linux_ui_stage_us = g_get_monotonic_time();
  g_mutex_unlock(&wox_linux_ui_stage_mutex);
}

void wox_linux_ui_stage_snapshot(char *buffer, int32_t capacity, int64_t *age_us, int32_t *waiters, int64_t *backlog_age_us, uint64_t *completed_calls) {
  g_mutex_lock(&wox_linux_ui_stage_mutex);
  const char *stage = wox_linux_ui_stage != NULL ? wox_linux_ui_stage : "";
  gint64 stage_us = wox_linux_ui_stage_us;
  gint64 backlog_us = wox_linux_ui_backlog_us;
  if (waiters != NULL) {
    *waiters = wox_linux_ui_waiters;
  }
  if (completed_calls != NULL) {
    *completed_calls = wox_linux_ui_completed_calls;
  }
  g_mutex_unlock(&wox_linux_ui_stage_mutex);
  if (buffer != NULL && capacity > 0) {
    snprintf(buffer, (size_t)capacity, "%s", stage);
  }
  if (age_us != NULL) {
    gint64 now = g_get_monotonic_time();
    *age_us = stage_us > 0 && now > stage_us ? now - stage_us : 0;
  }
  if (backlog_age_us != NULL) {
    gint64 now = g_get_monotonic_time();
    *backlog_age_us = backlog_us > 0 && now > backlog_us ? now - backlog_us : 0;
  }
}

// run_on_main_sync keeps GTK and OpenGL ownership on the runtime thread.
static bool run_on_main_sync(WoxMainFunction function, void *data) {
  if (is_main_thread()) {
    function(data);
    return true;
  }
  if (g_atomic_int_get(&wox_linux_runtime_running) == 0 || g_atomic_int_get(&wox_linux_loop_active) == 0) {
    return false;
  }

  WoxMainCall call = {.done = false, .function = function, .data = data};
  g_mutex_init(&call.mutex);
  g_cond_init(&call.condition);
  GSource *source = g_idle_source_new();
  // UI calls must run ahead of GTK redraws, which can starve default-priority idle sources.
  g_source_set_priority(source, G_PRIORITY_DEFAULT);
  g_source_set_callback(source, execute_main_call, &call, NULL);
  linux_ui_wait_started();
  guint source_id = g_source_attach(source, g_main_context_default());
  g_source_unref(source);
  if (source_id == 0) {
    linux_ui_wait_finished();
    g_cond_clear(&call.condition);
    g_mutex_clear(&call.mutex);
    return false;
  }

  g_mutex_lock(&call.mutex);
  while (!call.done) {
    g_cond_wait(&call.condition, &call.mutex);
  }
  g_mutex_unlock(&call.mutex);
  linux_ui_wait_finished();
  g_cond_clear(&call.condition);
  g_mutex_clear(&call.mutex);
  return true;
}

static void execute_go_call(void *data) {
  wox_linux_note_stage("ui-call");
  woxGoLinuxCall((uintptr_t)data);
  wox_linux_note_stage("gtk-after-ui-call");
}

int32_t wox_linux_call(uintptr_t context) {
  if (context == 0 || !run_on_main_sync(execute_go_call, (void *)context)) {
    return -1;
  }
  return 0;
}

static gboolean execute_go_post(gpointer data) {
  execute_go_call(data);
  return G_SOURCE_REMOVE;
}

// Attaching a source keeps Post deferred even on the UI thread. Normal event
// priority lets it run during continuous GTK redraws instead of waiting for idle.
int32_t wox_linux_post(uintptr_t context) {
  if (context == 0 || g_atomic_int_get(&wox_linux_runtime_running) == 0) {
    return -1;
  }
  GSource *source = g_idle_source_new();
  g_source_set_priority(source, G_PRIORITY_DEFAULT);
  g_source_set_callback(source, execute_go_post, (void *)context, NULL);
  guint source_id = g_source_attach(source, g_main_context_default());
  g_source_unref(source);
  return source_id != 0 ? 0 : -1;
}

static void premultiplied_color(uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha, float color[4]) {
  float a = (float)alpha / 255.0f;
  color[0] = (float)red / 255.0f * a;
  color[1] = (float)green / 255.0f * a;
  color[2] = (float)blue / 255.0f * a;
  color[3] = a;
}

static GLuint compile_shader(GLenum type, const char *source) {
  GLuint shader = glCreateShader(type);
  glShaderSource(shader, 1, &source, NULL);
  glCompileShader(shader);
  GLint compiled = GL_FALSE;
  glGetShaderiv(shader, GL_COMPILE_STATUS, &compiled);
  if (compiled == GL_TRUE) {
    return shader;
  }
  char log[2048] = {0};
  glGetShaderInfoLog(shader, sizeof(log), NULL, log);
  g_warning("Wox Go UI: OpenGL shader compilation failed: %s", log);
  glDeleteShader(shader);
  return 0;
}

static GLuint create_program(const char *vertex_source, const char *fragment_source) {
  GLuint vertex = compile_shader(GL_VERTEX_SHADER, vertex_source);
  if (vertex == 0) {
    return 0;
  }
  GLuint fragment = compile_shader(GL_FRAGMENT_SHADER, fragment_source);
  if (fragment == 0) {
    glDeleteShader(vertex);
    return 0;
  }
  GLuint program = glCreateProgram();
  glAttachShader(program, vertex);
  glAttachShader(program, fragment);
  glLinkProgram(program);
  glDeleteShader(vertex);
  glDeleteShader(fragment);
  GLint linked = GL_FALSE;
  glGetProgramiv(program, GL_LINK_STATUS, &linked);
  if (linked == GL_TRUE) {
    return program;
  }
  char log[2048] = {0};
  glGetProgramInfoLog(program, sizeof(log), NULL, log);
  g_warning("Wox Go UI: OpenGL program linking failed: %s", log);
  glDeleteProgram(program);
  return 0;
}

static uint64_t fnv1a_bytes(uint64_t hash, const void *data, size_t length) {
  const uint8_t *bytes = data;
  for (size_t index = 0; index < length; index++) {
    hash ^= bytes[index];
    hash *= 1099511628211ULL;
  }
  return hash;
}

static uint64_t linux_text_cache_hash(const char *text, const char *family, float font_size, uint8_t font_weight, uint8_t italic, float scale, int pixel_width, int pixel_height) {
  uint64_t hash = 14695981039346656037ULL;
  hash = fnv1a_bytes(hash, text, strlen(text));
  hash = fnv1a_bytes(hash, family, strlen(family));
  hash = fnv1a_bytes(hash, &font_size, sizeof(font_size));
  hash = fnv1a_bytes(hash, &font_weight, sizeof(font_weight));
  hash = fnv1a_bytes(hash, &italic, sizeof(italic));
  hash = fnv1a_bytes(hash, &scale, sizeof(scale));
  hash = fnv1a_bytes(hash, &pixel_width, sizeof(pixel_width));
  hash = fnv1a_bytes(hash, &pixel_height, sizeof(pixel_height));
  return hash;
}

static void delete_gl_texture(GLuint *texture, bool delete_texture) {
  if (texture == NULL || *texture == 0) {
    return;
  }
  if (delete_texture) {
    glDeleteTextures(1, texture);
  }
  *texture = 0;
}

// clear_cached_large_image drops the adaptive 32MiB preview slot for one GL context.
static void clear_cached_large_image(WoxLinuxRenderer *renderer, bool delete_textures) {
  if (renderer == NULL) {
    return;
  }
  delete_gl_texture(&renderer->cached_large_image, delete_textures);
  renderer->cached_large_image_id = 0;
  renderer->cached_large_image_bytes = 0;
  renderer->cached_large_image_generation = 0;
  renderer->large_image_retired = false;
}

// reset_large_image_policy forgets the adaptive large-image candidate after hide.
static void reset_large_image_policy(WoxLinuxWindow *window) {
  if (window == NULL) {
    return;
  }
  window->large_image_candidate_id = 0;
  window->large_image_candidate_frames = 0;
  window->large_image_create_count = 0;
  window->cache_large_images = false;
}

// A full replay can retire an omitted preview. Partial damage cannot prove
// absence, but a hit in any frame cancels a pending eviction.
static void finish_large_image_frame(WoxLinuxRenderer *renderer) {
  if (renderer->large_image_used) {
    renderer->large_image_retired = false;
  } else if (!renderer->damage_active && renderer->cached_large_image != 0) {
    renderer->large_image_retired = true;
  }
}

// Detach the last blur target before deleting its textures. Shader programs
// stay warm until the GL context itself is destroyed.
static void release_blur_storage(WoxLinuxRenderer *renderer, bool delete_gl) {
  if (delete_gl && renderer->blur_framebuffer != 0) glDeleteFramebuffers(1, &renderer->blur_framebuffer);
  renderer->blur_framebuffer = 0;
  delete_gl_texture(&renderer->blur_source_texture, delete_gl);
  delete_gl_texture(&renderer->blur_ping_texture, delete_gl);
  delete_gl_texture(&renderer->blur_pong_texture, delete_gl);
  renderer->blur_source_width = renderer->blur_source_height = 0;
  renderer->blur_ping_width = renderer->blur_ping_height = 0;
  renderer->blur_pong_width = renderer->blur_pong_height = 0;
}

// The next frame must reconstruct all pixels, even if it requests partial damage.
static void release_frame_storage(WoxLinuxRenderer *renderer, bool delete_gl) {
  wox_release_sprites(&renderer->sprites, delete_gl);
  if (delete_gl && renderer->frame_framebuffer != 0) glDeleteFramebuffers(1, &renderer->frame_framebuffer);
  renderer->frame_framebuffer = 0;
  delete_gl_texture(&renderer->frame_texture, delete_gl);
  renderer->last_presented_generation = 0;
}

static void clear_linux_resource_caches(WoxLinuxRenderer *renderer, bool delete_textures) {
  if (renderer == NULL) {
    return;
  }
  release_blur_storage(renderer, delete_textures);
  delete_gl_texture(&renderer->clip_texture, delete_textures);
  delete_gl_texture(&renderer->polygon_mask_texture, delete_textures);
  renderer->polygon_mask_width = 0;
  renderer->polygon_mask_height = 0;
  if (delete_textures && renderer->clip_buffer != 0) glDeleteBuffers(1, &renderer->clip_buffer);
  renderer->clip_buffer = 0;
  renderer->clip_buffer_bytes = 0;
  if (renderer->clip_points != NULL) g_array_free(renderer->clip_points, TRUE);
  if (renderer->clip_planes != NULL) g_array_free(renderer->clip_planes, TRUE);
  renderer->clip_points = renderer->clip_planes = NULL;
  reset_linux_drawing_state(renderer);
  if (renderer->edge_fades != NULL) {
    for (unsigned i = 0; i < renderer->edge_fades->len; i++) {
      WoxLinuxEdgeFade *fade = &g_array_index(renderer->edge_fades, WoxLinuxEdgeFade, i);
      delete_gl_texture(&fade->before, delete_textures);
      delete_gl_texture(&fade->after, delete_textures);
    }
    g_array_free(renderer->edge_fades, TRUE);
    renderer->edge_fades = NULL;
  }
  if (delete_textures && renderer->edge_fade_program != 0) glDeleteProgram(renderer->edge_fade_program);
  renderer->edge_fade_program = 0;
  renderer->edge_fade_depth = 0;
  for (int32_t index = 0; index < renderer->image_count; index++) {
    delete_gl_texture(&renderer->images[index].texture, delete_textures);
  }
  memset(renderer->images, 0, sizeof(renderer->images));
  renderer->image_count = 0;
  renderer->image_bytes = 0;
  clear_cached_large_image(renderer, delete_textures);
  if (renderer->texts != NULL) {
    for (int32_t index = 0; index < renderer->text_count; index++) {
      delete_gl_texture(&renderer->texts[index].texture, delete_textures);
    }
    memset(renderer->texts, 0, sizeof(WoxLinuxTextCacheEntry) * (size_t)WOX_LINUX_TEXT_CACHE_MAX);
  }
  renderer->text_count = 0;
  renderer->text_bytes = 0;
  renderer->text_trace_count = 0;
}

static uint64_t linux_cache_resident_bytes(const WoxLinuxRenderer *renderer) {
  if (renderer == NULL) {
    return 0;
  }
  uint64_t bytes = renderer->image_bytes + renderer->text_bytes + renderer->cached_large_image_bytes + renderer->clip_buffer_bytes +
                   (uint64_t)renderer->polygon_mask_width * (uint64_t)renderer->polygon_mask_height;
  const WoxSpriteSegment *back = &renderer->sprites.back.segment, *front = &renderer->sprites.front.segment;
  bytes += ((uint64_t)back->width * back->height + (uint64_t)front->width * front->height) * 4;
  bytes += (uint64_t)(back->count + front->count) * sizeof(WoxAtlasSprite);
  bytes += ((uint64_t)renderer->blur_source_width * renderer->blur_source_height +
            (uint64_t)renderer->blur_ping_width * renderer->blur_ping_height +
            (uint64_t)renderer->blur_pong_width * renderer->blur_pong_height) * 4;
  if (renderer->edge_fades != NULL) {
    for (unsigned i = 0; i < renderer->edge_fades->len; i++) {
      const WoxLinuxEdgeFade *fade = &g_array_index(renderer->edge_fades, WoxLinuxEdgeFade, i);
      bytes += ((uint64_t)fade->before_width * fade->before_height + (uint64_t)fade->after_width * fade->after_height) * 4;
    }
  }
  return bytes;
}

static WoxLinuxImageCacheEntry *find_cached_gl_image(WoxLinuxRenderer *renderer, uint64_t image_id) {
  if (renderer == NULL || image_id == 0) {
    return NULL;
  }
  for (int32_t index = 0; index < renderer->image_count; index++) {
    if (renderer->images[index].image_id == image_id && renderer->images[index].generation == renderer->context_generation) {
      renderer->images[index].last_used = ++renderer->image_use_serial;
      return &renderer->images[index];
    }
  }
  return NULL;
}

static void evict_oldest_gl_image(WoxLinuxRenderer *renderer, bool delete_textures, int32_t *evictions) {
  if (renderer->image_count <= 0) {
    return;
  }
  int32_t oldest = 0;
  for (int32_t index = 1; index < renderer->image_count; index++) {
    if (renderer->images[index].last_used < renderer->images[oldest].last_used) {
      oldest = index;
    }
  }
  renderer->image_bytes -= renderer->images[oldest].byte_size;
  delete_gl_texture(&renderer->images[oldest].texture, delete_textures);
  renderer->images[oldest] = renderer->images[renderer->image_count - 1];
  renderer->image_count--;
  if (evictions != NULL) {
    (*evictions)++;
  }
}

static bool cache_gl_image(WoxLinuxRenderer *renderer, uint64_t image_id, uint64_t byte_size, GLuint texture, bool delete_textures, int32_t *evictions) {
  if (renderer == NULL || image_id == 0 || texture == 0 || byte_size == 0 || byte_size > wox_linux_image_cache_max_entry_bytes) {
    return false;
  }
  while (renderer->image_count > 0 &&
         (renderer->image_count >= WOX_LINUX_IMAGE_CACHE_MAX ||
          renderer->image_bytes + byte_size > wox_linux_image_cache_max_bytes)) {
    evict_oldest_gl_image(renderer, delete_textures, evictions);
  }
  if (renderer->image_count >= WOX_LINUX_IMAGE_CACHE_MAX || renderer->image_bytes + byte_size > wox_linux_image_cache_max_bytes) {
    return false;
  }
  renderer->images[renderer->image_count++] = (WoxLinuxImageCacheEntry){
      .image_id = image_id,
      .byte_size = byte_size,
      .last_used = ++renderer->image_use_serial,
      .generation = renderer->context_generation,
      .texture = texture,
  };
  renderer->image_bytes += byte_size;
  return true;
}

static int64_t linux_monotonic_nanos(void) {
  struct timespec now;
  if (clock_gettime(CLOCK_MONOTONIC, &now) != 0) {
    return 0;
  }
  return (int64_t)now.tv_sec * 1000000000LL + (int64_t)now.tv_nsec;
}

static int64_t linux_p95_nanos(const int64_t *samples, int32_t count) {
  if (samples == NULL || count <= 0) {
    return 0;
  }
  int64_t sorted[16];
  int32_t limit = count < 16 ? count : 16;
  memcpy(sorted, samples, sizeof(int64_t) * (size_t)limit);
  for (int32_t index = 1; index < limit; index++) {
    int64_t value = sorted[index];
    int32_t slot = index;
    while (slot > 0 && sorted[slot - 1] > value) {
      sorted[slot] = sorted[slot - 1];
      slot--;
    }
    sorted[slot] = value;
  }
  int32_t rank = (limit * 95 + 99) / 100 - 1;
  if (rank < 0) {
    rank = 0;
  }
  if (rank >= limit) {
    rank = limit - 1;
  }
  return sorted[rank];
}

// note_large_image_create enables one 32MiB preview slot after the same oversized image
// is recreated for three frames and image-create P95 stays above 2ms.
static void note_large_image_create(WoxLinuxWindow *window, uint64_t image_id, int64_t create_ns) {
  if (window == NULL) {
    return;
  }
  if (window->large_image_candidate_id == image_id) {
    window->large_image_candidate_frames++;
  } else {
    window->large_image_candidate_id = image_id;
    window->large_image_candidate_frames = 1;
    window->large_image_create_count = 0;
    // Admission is bound to the current candidate. Without this reset a different oversized image
    // would inherit the previous winner's verdict and evict the single slot on first sight, so two
    // alternating previews would keep replacing each other and never accumulate hits.
    window->cache_large_images = false;
  }
  if (window->large_image_create_count < 16) {
    window->large_image_create_ns[window->large_image_create_count++] = create_ns;
  }
  if (!window->cache_large_images && window->large_image_candidate_frames >= 3 &&
      linux_p95_nanos(window->large_image_create_ns, window->large_image_create_count) > 2000000LL) {
    window->cache_large_images = true;
  }
}

static WoxLinuxTextCacheEntry *find_cached_gl_text(WoxLinuxRenderer *renderer, uint64_t hash, const char *text, const char *family, float font_size, uint8_t font_weight, uint8_t italic, float scale, int pixel_width, int pixel_height) {
  if (renderer == NULL || renderer->texts == NULL) {
    return NULL;
  }
  for (int32_t index = 0; index < renderer->text_count; index++) {
    WoxLinuxTextCacheEntry *entry = &renderer->texts[index];
    if (entry->hash == hash && entry->generation == renderer->context_generation &&
        entry->font_size == font_size && entry->font_weight == font_weight && entry->italic == italic && entry->scale == scale &&
        entry->pixel_width == pixel_width && entry->pixel_height == pixel_height &&
        strcmp(entry->text, text) == 0 && strcmp(entry->family, family) == 0) {
      entry->last_used = ++renderer->text_use_serial;
      return entry;
    }
  }
  return NULL;
}

static void evict_oldest_gl_text(WoxLinuxRenderer *renderer, bool delete_textures, int32_t *evictions) {
  if (renderer->texts == NULL || renderer->text_count <= 0) {
    return;
  }
  int32_t oldest = 0;
  for (int32_t index = 1; index < renderer->text_count; index++) {
    if (renderer->texts[index].last_used < renderer->texts[oldest].last_used) {
      oldest = index;
    }
  }
  renderer->text_bytes -= renderer->texts[oldest].byte_size;
  delete_gl_texture(&renderer->texts[oldest].texture, delete_textures);
  renderer->texts[oldest] = renderer->texts[renderer->text_count - 1];
  renderer->text_count--;
  if (evictions != NULL) {
    (*evictions)++;
  }
}

static bool cache_gl_text(WoxLinuxRenderer *renderer, uint64_t hash, const char *text, const char *family, float font_size, uint8_t font_weight, uint8_t italic, float scale, int pixel_width, int pixel_height, uint64_t byte_size, GLuint texture, bool delete_textures, int32_t *evictions) {
  if (renderer == NULL || renderer->texts == NULL || texture == 0 || byte_size == 0 || byte_size > wox_linux_text_cache_max_entry_bytes) {
    return false;
  }
  if (strlen(text) > WOX_LINUX_TEXT_CACHE_MAX_CHARS || strlen(family) >= sizeof(renderer->texts[0].family)) {
    return false;
  }
  while (renderer->text_count > 0 &&
         (renderer->text_count >= WOX_LINUX_TEXT_CACHE_MAX ||
          renderer->text_bytes + byte_size > wox_linux_text_cache_max_bytes)) {
    evict_oldest_gl_text(renderer, delete_textures, evictions);
  }
  if (renderer->text_count >= WOX_LINUX_TEXT_CACHE_MAX || renderer->text_bytes + byte_size > wox_linux_text_cache_max_bytes) {
    return false;
  }
  WoxLinuxTextCacheEntry *entry = &renderer->texts[renderer->text_count++];
  memset(entry, 0, sizeof(*entry));
  entry->hash = hash;
  entry->byte_size = byte_size;
  entry->last_used = ++renderer->text_use_serial;
  entry->generation = renderer->context_generation;
  entry->texture = texture;
  entry->font_size = font_size;
  entry->scale = scale;
  entry->pixel_width = pixel_width;
  entry->pixel_height = pixel_height;
  entry->font_weight = font_weight;
  entry->italic = italic;
  memcpy(entry->text, text, strlen(text));
  memcpy(entry->family, family, strlen(family));
  renderer->text_bytes += byte_size;
  return true;
}

static void draw_bound_texture_region(WoxLinuxRenderer *renderer, float x, float y, float width, float height, float rotation_radians, float corner_radius, const float color[4], float sx, float sy, float sw, float sh) {
  glUseProgram(renderer->texture_program);
  apply_linux_drawing_state(renderer, renderer->texture_program, NULL, true);
  glUniform2f(renderer->texture_viewport, renderer->logical_width, renderer->logical_height);
  glUniform4f(renderer->texture_bounds, x, y, width, height);
  glUniform4fv(renderer->texture_color, 1, color);
  glUniform1f(renderer->texture_rotation, rotation_radians);
  glUniform1f(renderer->texture_radius, corner_radius);
  glUniform4f(renderer->texture_source, sx, sy, sw, sh);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  glBindTexture(GL_TEXTURE_2D, 0);
}

// Ordinary text textures sample their complete image.
static void draw_bound_texture(WoxLinuxRenderer *renderer, float x, float y, float width, float height, float rotation_radians, float corner_radius, const float color[4]) {
  draw_bound_texture_region(renderer, x, y, width, height, rotation_radians, corner_radius, color, 0, 0, 1, 1);
}

static GLuint upload_gl_texture(int width, int height, GLenum format, const void *pixels, int unpack_row_length) {
  GLuint texture = 0;
  glGenTextures(1, &texture);
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, texture);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
  glPixelStorei(GL_UNPACK_ALIGNMENT, 4);
  if (unpack_row_length > 0) {
    glPixelStorei(GL_UNPACK_ROW_LENGTH, unpack_row_length);
  }
  glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA8, width, height, 0, format, GL_UNSIGNED_BYTE, pixels);
  if (unpack_row_length > 0) {
    glPixelStorei(GL_UNPACK_ROW_LENGTH, 0);
  }
  return texture;
}

// linux_gl_area_can_make_current reports whether gtk_gl_area_make_current is
// safe. GTK dereferences a NULL GdkGLContext when the area is unrealized, which
// is the SIGSEGV seen when hiding a layer-shell launcher on Wayland.
static bool linux_gl_area_can_make_current(GtkWidget *gl_area) {
  return gl_area != NULL && GTK_IS_GL_AREA(gl_area) && gtk_widget_get_realized(gl_area) && gtk_gl_area_get_context(GTK_GL_AREA(gl_area)) != NULL;
}

// linux_gl_renderer_is_software skips the floating-material blur on CPU rasterizers
// the same way Windows skips it on WARP: a large Gaussian every caret blink is not
// worth the fill rate.
static bool linux_gl_renderer_is_software(const char *renderer) {
  if (renderer == NULL) {
    return false;
  }
  char lower[256];
  size_t length = 0;
  for (; renderer[length] != '\0' && length + 1 < sizeof(lower); length++) {
    char value = renderer[length];
    if (value >= 'A' && value <= 'Z') {
      value = (char)(value - 'A' + 'a');
    }
    lower[length] = value;
  }
  lower[length] = '\0';
  return strstr(lower, "llvmpipe") != NULL || strstr(lower, "softpipe") != NULL || strstr(lower, "swrast") != NULL ||
         strstr(lower, "swiftshader") != NULL || strstr(lower, "microsoft basic render") != NULL;
}

static bool initialize_renderer(WoxLinuxWindow *window, WoxLinuxRenderer *renderer, GtkWidget *gl_area) {
  gtk_gl_area_make_current(GTK_GL_AREA(gl_area));
  GError *error = gtk_gl_area_get_error(GTK_GL_AREA(gl_area));
  if (error != NULL) {
    trace_linux_render("event=renderer_init_failed surface=%s error=%s", linux_renderer_name(window, renderer), error->message);
    g_warning("Wox Go UI: failed to create OpenGL context: %s", error->message);
    return false;
  }
  const char *vendor = (const char *)glGetString(GL_VENDOR);
  const char *gl_renderer = (const char *)glGetString(GL_RENDERER);
  const char *version = (const char *)glGetString(GL_VERSION);
  const char *shading_language = (const char *)glGetString(GL_SHADING_LANGUAGE_VERSION);
  GdkDisplay *display = gtk_widget_get_display(gl_area);
  trace_linux_render(
      "event=renderer_init surface=%s context=%p displayType=%s hasAlpha=%d vendor=%s renderer=%s version=%s shadingLanguage=%s",
      linux_renderer_name(window, renderer),
      (void *)gtk_gl_area_get_context(GTK_GL_AREA(gl_area)),
      display != NULL ? G_OBJECT_TYPE_NAME(display) : "unknown",
      gtk_gl_area_get_has_alpha(GTK_GL_AREA(gl_area)),
      vendor != NULL ? vendor : "unknown",
      gl_renderer != NULL ? gl_renderer : "unknown",
      version != NULL ? version : "unknown",
      shading_language != NULL ? shading_language : "unknown");
  renderer->rect_program = create_program(rect_vertex_source, rect_fragment_source);
  renderer->texture_program = create_program(texture_vertex_source, texture_fragment_source);
  if (renderer->rect_program == 0 || renderer->texture_program == 0) {
    if (wox_linux_render_trace_enabled) {
      trace_linux_render("event=renderer_init_failed surface=%s reason=shader_program rectProgram=%u textureProgram=%u glError=%#x", linux_renderer_name(window, renderer), renderer->rect_program, renderer->texture_program, (unsigned int)glGetError());
    }
    if (renderer->texture_program != 0) {
      glDeleteProgram(renderer->texture_program);
    }
    if (renderer->rect_program != 0) {
      glDeleteProgram(renderer->rect_program);
    }
    memset(renderer, 0, sizeof(*renderer));
    return false;
  }

  glGenVertexArrays(1, &renderer->vertex_array);
  renderer->rect_viewport = glGetUniformLocation(renderer->rect_program, "u_viewport");
  renderer->rect_bounds = glGetUniformLocation(renderer->rect_program, "u_rect");
  renderer->rect_color = glGetUniformLocation(renderer->rect_program, "u_color");
  renderer->rect_radius = glGetUniformLocation(renderer->rect_program, "u_radius");
  renderer->rect_stroke_width = glGetUniformLocation(renderer->rect_program, "u_stroke_width");
  renderer->rect_aa_pad = glGetUniformLocation(renderer->rect_program, "u_aa_pad");
  renderer->rect_polygon = glGetUniformLocation(renderer->rect_program, "u_polygon[0]");
  renderer->rect_polygon_count = glGetUniformLocation(renderer->rect_program, "u_polygon_count");
  renderer->texture_viewport = glGetUniformLocation(renderer->texture_program, "u_viewport");
  renderer->texture_bounds = glGetUniformLocation(renderer->texture_program, "u_rect");
  renderer->texture_color = glGetUniformLocation(renderer->texture_program, "u_color");
  renderer->texture_rotation = glGetUniformLocation(renderer->texture_program, "u_rotation");
  renderer->texture_radius = glGetUniformLocation(renderer->texture_program, "u_radius");
  renderer->texture_source = glGetUniformLocation(renderer->texture_program, "u_source");
  glUseProgram(renderer->texture_program);
  glUniform1i(glGetUniformLocation(renderer->texture_program, "u_texture"), 0);
  glUseProgram(0);
  renderer->software_gl = linux_gl_renderer_is_software(gl_renderer);
  if (renderer->texts == NULL) {
    renderer->texts = calloc((size_t)WOX_LINUX_TEXT_CACHE_MAX, sizeof(WoxLinuxTextCacheEntry));
    if (renderer->texts == NULL) {
      glDeleteVertexArrays(1, &renderer->vertex_array);
      glDeleteProgram(renderer->texture_program);
      glDeleteProgram(renderer->rect_program);
      memset(renderer, 0, sizeof(*renderer));
      return false;
    }
  }
  renderer->context_generation++;
  renderer->ready = true;
  if (wox_linux_render_trace_enabled) {
    trace_linux_render("event=renderer_ready surface=%s generation=%llu rectProgram=%u textureProgram=%u vertexArray=%u glError=%#x", linux_renderer_name(window, renderer), (unsigned long long)renderer->context_generation, renderer->rect_program, renderer->texture_program, renderer->vertex_array, (unsigned int)glGetError());
  }
  return true;
}

// ensure_frame_storage creates the persistent texture that owns pixels across GtkGLArea swaps.
static bool ensure_frame_storage(WoxLinuxRenderer *renderer, int width, int height, bool *recreated) {
  *recreated = renderer->frame_width != width || renderer->frame_height != height || renderer->frame_texture == 0 || renderer->frame_framebuffer == 0;
  if (!*recreated) {
    return true;
  }
  if (renderer->frame_texture == 0) {
    glGenTextures(1, &renderer->frame_texture);
  }
  if (renderer->frame_framebuffer == 0) {
    glGenFramebuffers(1, &renderer->frame_framebuffer);
  }
  glBindTexture(GL_TEXTURE_2D, renderer->frame_texture);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_NEAREST);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_NEAREST);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
  glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA8, width, height, 0, GL_RGBA, GL_UNSIGNED_BYTE, NULL);
  glBindTexture(GL_TEXTURE_2D, 0);
  glBindFramebuffer(GL_FRAMEBUFFER, renderer->frame_framebuffer);
  glFramebufferTexture2D(GL_FRAMEBUFFER, GL_COLOR_ATTACHMENT0, GL_TEXTURE_2D, renderer->frame_texture, 0);
  if (glCheckFramebufferStatus(GL_FRAMEBUFFER) != GL_FRAMEBUFFER_COMPLETE) {
    return false;
  }
  renderer->frame_width = width;
  renderer->frame_height = height;
  return true;
}

// An unrealized area has no usable context; never delete its names in another area.
static bool make_renderer_current(GtkWidget *area) {
  if (!linux_gl_area_can_make_current(area)) return false;
  gtk_gl_area_make_current(GTK_GL_AREA(area));
  return gtk_gl_area_get_error(GTK_GL_AREA(area)) == NULL;
}

static void release_hidden_storage(WoxLinuxRenderer *renderer, GtkWidget *area) {
  if (!renderer->ready) return;
  bool current = make_renderer_current(area);
  clear_linux_resource_caches(renderer, current);
  release_frame_storage(renderer, current);
}

static bool has_idle_storage(WoxLinuxRenderer *renderer) {
  return renderer->blur_source_texture != 0 || renderer->large_image_retired;
}

// Run outside both GtkGLArea render signals. A transparent overlay can lose
// its retained FBO, but its widget still owns pointer and WebView routing.
static gboolean trim_linux_resources(gpointer data) {
  WoxLinuxWindow *window = data;
  if (window->rendering) return G_SOURCE_CONTINUE;
  window->resource_trim = 0;
  if (window->closed || !window->visible) return G_SOURCE_REMOVE;
  WoxLinuxRenderer *main = &window->renderer;
  WoxLinuxRenderer *overlay = &window->overlay_renderer;
  if (has_idle_storage(main) && make_renderer_current(window->gl_area)) {
    release_blur_storage(main, true);
    if (main->large_image_retired) clear_cached_large_image(main, true);
  }
  bool empty = !window->overlay_has_content && !window->overlay_frame_pending;
  if ((has_idle_storage(overlay) || (empty && overlay->frame_texture != 0)) && make_renderer_current(window->overlay_gl_area)) {
    release_blur_storage(overlay, true);
    if (empty || overlay->large_image_retired) clear_cached_large_image(overlay, true);
    if (empty) release_frame_storage(overlay, true);
  }
  return G_SOURCE_REMOVE;
}

// Defer reclamation across animation bursts and one-second widget updates.
static void schedule_linux_resource_trim(WoxLinuxWindow *window) {
  const guint delay_ms = 2000;
  if (window->resource_trim != 0) {
    GSource *source = g_main_context_find_source_by_id(NULL, window->resource_trim);
    if (source != NULL) g_source_set_ready_time(source, g_get_monotonic_time() + delay_ms * 1000);
  } else if (has_idle_storage(&window->renderer) || has_idle_storage(&window->overlay_renderer) ||
             (!window->embedded_surface_overlay_active && window->overlay_renderer.frame_texture != 0)) {
    window->resource_trim = g_timeout_add(delay_ms, trim_linux_resources, window);
  }
}

static void destroy_renderer(WoxLinuxRenderer *renderer, GtkWidget *gl_area) {
  if (!renderer->ready) {
    return;
  }
  bool deleted_gl = false;
  if (linux_gl_area_can_make_current(gl_area)) {
    gtk_gl_area_make_current(GTK_GL_AREA(gl_area));
    if (gtk_gl_area_get_error(GTK_GL_AREA(gl_area)) == NULL) {
      clear_linux_resource_caches(renderer, true);
      release_frame_storage(renderer, true);
      if (renderer->blur_program != 0) {
        glDeleteProgram(renderer->blur_program);
      }
      if (renderer->blur_blit_program != 0) {
        glDeleteProgram(renderer->blur_blit_program);
      }
      if (renderer->blur_compose_program != 0) {
        glDeleteProgram(renderer->blur_compose_program);
      }
      glDeleteVertexArrays(1, &renderer->vertex_array);
      glDeleteProgram(renderer->texture_program);
      glDeleteProgram(renderer->rect_program);
      deleted_gl = true;
    }
  }
  if (!deleted_gl) {
    clear_linux_resource_caches(renderer, false);
  }
  free(renderer->texts);
  memset(renderer, 0, sizeof(*renderer));
}

static void emit_focus(WoxLinuxWindow *window, bool active) {
  if (window == NULL || window->closed || window->active == active) {
    return;
  }
  window->active = active;
  uintptr_t context = window->context;
  if (context != 0) {
    woxGoLinuxFocus(context, window->epoch, active ? 1 : 0);
  }
}

// Read on the GTK thread: hidden windows may retain a focused accessibility snapshot.
int32_t wox_linux_window_is_focused(WoxLinuxWindow *window) {
  return window != NULL && !window->closed && window->visible && window->active;
}

static uint8_t portable_modifiers(GdkModifierType state) {
  uint8_t modifiers = 0;
  if ((state & GDK_SHIFT_MASK) != 0) {
    modifiers |= WOX_KEY_MODIFIER_SHIFT;
  }
  if ((state & GDK_CONTROL_MASK) != 0) {
    modifiers |= WOX_KEY_MODIFIER_CONTROL;
  }
  if ((state & GDK_MOD1_MASK) != 0) {
    modifiers |= WOX_KEY_MODIFIER_ALT;
  }
  if ((state & (GDK_SUPER_MASK | GDK_META_MASK)) != 0) {
    modifiers |= WOX_KEY_MODIFIER_META;
  }
  return modifiers;
}

// portable_key keeps GDK key symbols out of the shared Go input contract.
static const char *portable_key(guint keyval, char text[8]) {
  if (keyval >= GDK_KEY_KP_0 && keyval <= GDK_KEY_KP_9) {
    snprintf(text, 8, "numpad%u", keyval - GDK_KEY_KP_0);
    return text;
  }
  switch (keyval) {
  case GDK_KEY_BackSpace:
    return "backspace";
  case GDK_KEY_Tab:
  case GDK_KEY_ISO_Left_Tab:
    return "tab";
  case GDK_KEY_Return:
  case GDK_KEY_KP_Enter:
    return "enter";
  case GDK_KEY_Escape:
    return "escape";
  case GDK_KEY_space:
    return "space";
  case GDK_KEY_Page_Up:
  case GDK_KEY_KP_Page_Up:
    return "page-up";
  case GDK_KEY_Page_Down:
  case GDK_KEY_KP_Page_Down:
    return "page-down";
  case GDK_KEY_End:
  case GDK_KEY_KP_End:
    return "end";
  case GDK_KEY_Home:
  case GDK_KEY_KP_Home:
    return "home";
  case GDK_KEY_Left:
  case GDK_KEY_KP_Left:
    return "arrow-left";
  case GDK_KEY_Up:
  case GDK_KEY_KP_Up:
    return "arrow-up";
  case GDK_KEY_Right:
  case GDK_KEY_KP_Right:
    return "arrow-right";
  case GDK_KEY_Down:
  case GDK_KEY_KP_Down:
    return "arrow-down";
  case GDK_KEY_Delete:
  case GDK_KEY_KP_Delete:
    return "delete";
  case GDK_KEY_Insert:
  case GDK_KEY_KP_Insert:
    return "insert";
  case GDK_KEY_Alt_L:
  case GDK_KEY_Alt_R:
    return "alt";
  case GDK_KEY_Meta_L:
  case GDK_KEY_Meta_R:
  case GDK_KEY_Super_L:
  case GDK_KEY_Super_R:
    return "meta";
  default:
    break;
  }

  gunichar character = gdk_keyval_to_unicode(gdk_keyval_to_lower(keyval));
  if (character == 0 || !g_unichar_isprint(character)) {
    text[0] = '\0';
    return text;
  }
  int length = g_unichar_to_utf8(character, text);
  text[length] = '\0';
  return text;
}

static gboolean emit_key(WoxLinuxWindow *window, GdkEventKey *event, bool down) {
  if (window->closed || window->context == 0) {
    return FALSE;
  }
  gpointer pressed_key = GUINT_TO_POINTER(event->hardware_keycode + 1);
  bool repeat = down && g_hash_table_contains(window->pressed_keys, pressed_key);
  if (down) {
    g_hash_table_add(window->pressed_keys, pressed_key);
  } else {
    g_hash_table_remove(window->pressed_keys, pressed_key);
  }
  char key_text[8];
  return woxGoLinuxKey(window->context, portable_key(event->keyval, key_text), portable_modifiers(event->state), down ? 1 : 0, repeat ? 1 : 0, window->input_composing ? 1 : 0) != 0;
}

static void on_ime_commit(GtkIMContext *context, const gchar *text, gpointer data) {
  (void)context;
  WoxLinuxWindow *window = data;
  if (window->closed || !window->input_enabled || window->context == 0 || text == NULL || text[0] == '\0') {
    return;
  }
  window->input_composing = false;
  woxGoLinuxTextInput(window->context, WOX_TEXT_INPUT_COMMIT, text);
}

// on_ime_preedit_changed preserves preedit separately so widgets do not commit partial IME text.
static void on_ime_preedit_changed(GtkIMContext *context, gpointer data) {
  WoxLinuxWindow *window = data;
  if (window->closed || !window->input_enabled || window->context == 0) {
    return;
  }
  gchar *text = NULL;
  gtk_im_context_get_preedit_string(context, &text, NULL, NULL);
  const char *composition = text != NULL ? text : "";
  window->input_composing = composition[0] != '\0';
  woxGoLinuxTextInput(window->context, WOX_TEXT_INPUT_COMPOSE, composition);
  g_free(text);
}

static gboolean on_key_press(GtkWidget *widget, GdkEventKey *event, gpointer data) {
  (void)widget;
  WoxLinuxWindow *window = data;
  if (event->keyval == GDK_KEY_Escape && window->input_enabled) {
    if (window->ime_escape_down) {
      return TRUE;
    }
    bool composing = window->input_composing;
    bool consumed = gtk_im_context_filter_keypress(window->im_context, event);
    if (composing && !consumed) {
      gtk_im_context_reset(window->im_context);
      if (window->input_composing) {
        window->input_composing = false;
        woxGoLinuxTextInput(window->context, WOX_TEXT_INPUT_COMPOSE, "");
      }
    }
    window->ime_escape_down = composing || consumed;
    return window->ime_escape_down || emit_key(window, event, true);
  }
  if (emit_key(window, event, true)) {
    return TRUE;
  }
  return window->input_enabled && gtk_im_context_filter_keypress(window->im_context, event);
}

static gboolean on_key_release(GtkWidget *widget, GdkEventKey *event, gpointer data) {
  (void)widget;
  WoxLinuxWindow *window = data;
  if (event->keyval == GDK_KEY_Escape && window->ime_escape_down) {
    window->ime_escape_down = false;
    if (window->input_enabled) {
      gtk_im_context_filter_keypress(window->im_context, event);
    }
    return TRUE;
  }
  if (emit_key(window, event, false)) {
    return TRUE;
  }
  return window->input_enabled && gtk_im_context_filter_keypress(window->im_context, event);
}

static uint8_t portable_pointer_button(guint button) {
  switch (button) {
  case GDK_BUTTON_PRIMARY:
    return 1;
  case GDK_BUTTON_SECONDARY:
    return 2;
  case GDK_BUTTON_MIDDLE:
    return 3;
  default:
    return 0;
  }
}

static void update_layer_shell_move(WoxLinuxWindow *window);
static void end_layer_shell_move(WoxLinuxWindow *window);

// linux_resize_hit_test maps client coordinates onto a GdkWindowEdge, or -1 for the client area.
static int linux_resize_hit_test(double x, double y, int width, int height, int grip) {
  if (width <= 0 || height <= 0 || grip <= 0) {
    return -1;
  }
  bool left = x <= (double)grip;
  bool right = x >= (double)(width - grip);
  bool top = y <= (double)grip;
  bool bottom = y >= (double)(height - grip);
  if (top && left) {
    return GDK_WINDOW_EDGE_NORTH_WEST;
  }
  if (top && right) {
    return GDK_WINDOW_EDGE_NORTH_EAST;
  }
  if (bottom && left) {
    return GDK_WINDOW_EDGE_SOUTH_WEST;
  }
  if (bottom && right) {
    return GDK_WINDOW_EDGE_SOUTH_EAST;
  }
  if (left) {
    return GDK_WINDOW_EDGE_WEST;
  }
  if (right) {
    return GDK_WINDOW_EDGE_EAST;
  }
  if (top) {
    return GDK_WINDOW_EDGE_NORTH;
  }
  if (bottom) {
    return GDK_WINDOW_EDGE_SOUTH;
  }
  return -1;
}

static const char *linux_resize_cursor_name(int edge) {
  switch (edge) {
  case GDK_WINDOW_EDGE_NORTH_WEST:
    return "nw-resize";
  case GDK_WINDOW_EDGE_NORTH:
    return "ns-resize";
  case GDK_WINDOW_EDGE_NORTH_EAST:
    return "ne-resize";
  case GDK_WINDOW_EDGE_WEST:
  case GDK_WINDOW_EDGE_EAST:
    return "ew-resize";
  case GDK_WINDOW_EDGE_SOUTH_WEST:
    return "sw-resize";
  case GDK_WINDOW_EDGE_SOUTH:
    return "ns-resize";
  case GDK_WINDOW_EDGE_SOUTH_EAST:
    return "se-resize";
  default:
    return "default";
  }
}

static int linux_window_resize_edge(WoxLinuxWindow *window, double client_x, double client_y) {
  if (window == NULL || window->window == NULL || window->layer_shell_enabled || !gtk_window_get_resizable(GTK_WINDOW(window->window))) {
    return -1;
  }
  return linux_resize_hit_test(client_x, client_y, gtk_widget_get_allocated_width(window->overlay), gtk_widget_get_allocated_height(window->overlay), wox_linux_resize_grip);
}

static void apply_linux_resize_cursor(WoxLinuxWindow *window, int edge) {
  if (window == NULL) {
    return;
  }
  if (window->resize_cursor_active && window->resize_edge == edge) {
    return;
  }
  window->resize_edge = edge;
  window->resize_cursor_active = true;
  apply_linux_cursor_name(window, linux_resize_cursor_name(edge));
}

static void clear_linux_resize_cursor(WoxLinuxWindow *window) {
  if (window == NULL || !window->resize_cursor_active) {
    return;
  }
  window->resize_cursor_active = false;
  window->resize_edge = -1;
  apply_linux_pointer_cursor(window);
}

// pointer_client_position translates child-surface coordinates into the shared window client space.
static void pointer_client_position(WoxLinuxWindow *window, GdkWindow *event_window, double x, double y, double *client_x, double *client_y) {
  *client_x = x;
  *client_y = y - window->accessory_inset;
  GdkWindow *top_level_window = gtk_widget_get_window(window->window);
  if (event_window == NULL || top_level_window == NULL || event_window == top_level_window) {
    return;
  }
  gint event_origin_x = 0;
  gint event_origin_y = 0;
  gint top_level_origin_x = 0;
  gint top_level_origin_y = 0;
  gdk_window_get_origin(event_window, &event_origin_x, &event_origin_y);
  gdk_window_get_origin(top_level_window, &top_level_origin_x, &top_level_origin_y);
  *client_x = x + (double)(event_origin_x - top_level_origin_x);
  *client_y += (double)(event_origin_y - top_level_origin_y);
}

// A detached accessory may keep receiving motion and release after its press
// starts an owner drag. Keep movement in the owner's logical client space.
static WoxLinuxWindow *store_linux_pointer_event(WoxLinuxWindow *window, double x, double y, GdkWindow *event_window, double x_root, double y_root, guint32 time) {
  double client_x = x;
  double client_y = y;
  pointer_client_position(window, event_window, x, y, &client_x, &client_y);
  window->pointer_root_x = x_root;
  window->pointer_root_y = y_root;
  window->pointer_client_x = client_x;
  window->pointer_client_y = client_y;
  window->pointer_time = time;
  WoxLinuxWindow *owner = window->accessory_parent;
  if (owner != NULL && !window->accessory_embedded) {
    owner->pointer_client_x = client_x;
    owner->pointer_client_y = client_y - window->preferred_height;
    return owner;
  }
  return window;
}

// observe_linux_pointer publishes desktop coordinates so tooltip tracking can
// dismiss glance hints after the cursor leaves, including on Wayland.
static void observe_linux_pointer(WoxLinuxWindow *window, double client_x, double client_y, bool inside) {
  if (window->accessory_embedded) {
    window = window->accessory_parent;
    client_y -= window->accessory_inset;
  }
  float desktop_x = (float)client_x;
  float desktop_y = (float)client_y;
  if (window->layer_shell_enabled && window->has_preferred_position) {
    desktop_x += window->preferred_x;
    desktop_y += window->preferred_y;
  } else if (window->window != NULL) {
    int origin_x = 0;
    int origin_y = 0;
    gtk_window_get_position(GTK_WINDOW(window->window), &origin_x, &origin_y);
    desktop_x += (float)origin_x;
    desktop_y += (float)(origin_y + window->accessory_inset);
  }
  woxGoLinuxObservePointer(window->context, desktop_x, desktop_y, inside ? 1 : 0);
}

static void emit_pointer(WoxLinuxWindow *window, GdkEvent *event, uint8_t kind, double x, double y, uint8_t button, double scroll_x, double scroll_y, GdkModifierType state, GdkWindow *event_window) {
  if (!window->closed && window->context != 0) {
    double client_x = x;
    double client_y = y;
    pointer_client_position(window, event_window, x, y, &client_x, &client_y);
    observe_linux_pointer(window, client_x, client_y, kind != WOX_POINTER_LEAVE);
    window->dispatching_pointer_event = event;
    double wheel_ticks = 0;
    uint8_t smooth = 0;
    if (kind == WOX_POINTER_SCROLL && event != NULL) {
      GdkDevice *device = gdk_event_get_source_device(event);
      if (event->scroll.direction != GDK_SCROLL_SMOOTH || (device != NULL && gdk_device_get_source(device) == GDK_SOURCE_MOUSE)) {
        wheel_ticks = (fabs(scroll_x) > fabs(scroll_y) ? scroll_x : scroll_y) / 40.0;
      } else {
        smooth = 1;
      }
    }
    woxGoLinuxPointer(window->context, kind, (float)client_x, (float)client_y, button, (float)scroll_x, (float)scroll_y, wheel_ticks, smooth, portable_modifiers(state));
    window->dispatching_pointer_event = NULL;
  }
}

static gboolean on_pointer_motion(GtkWidget *widget, GdkEventMotion *event, gpointer data) {
  (void)widget;
  WoxLinuxWindow *window = data;
  if (window->forwarding_embedded_pointer) {
    return FALSE;
  }
  WoxLinuxWindow *move = store_linux_pointer_event(window, event->x, event->y, event->window, event->x_root, event->y_root, event->time);
  if (move->layer_move_active) {
    update_layer_shell_move(move);
    return TRUE;
  }
  int edge = linux_window_resize_edge(window, window->pointer_client_x, window->pointer_client_y);
  if (edge >= 0) {
    if (!window->resize_cursor_active) {
      emit_pointer(window, (GdkEvent *)event, WOX_POINTER_LEAVE, event->x, event->y, 0, 0.0, 0.0, event->state, event->window);
    }
    apply_linux_resize_cursor(window, edge);
    return TRUE;
  }
  if (window->resize_cursor_active) {
    clear_linux_resize_cursor(window);
    emit_pointer(window, (GdkEvent *)event, WOX_POINTER_ENTER, event->x, event->y, 0, 0.0, 0.0, event->state, event->window);
  }
  emit_pointer(window, (GdkEvent *)event, WOX_POINTER_MOVE, event->x, event->y, 0, 0.0, 0.0, event->state, event->window);
  return TRUE;
}

static gboolean on_pointer_crossing(GtkWidget *widget, GdkEventCrossing *event, gpointer data) {
  (void)widget;
  WoxLinuxWindow *window = data;
  if (window->forwarding_embedded_pointer || window->updating_accessibility || window->layer_move_active) {
    return TRUE;
  }
  // Inferior crossings mean the pointer is still inside this window, usually
  // because an accessibility mirror was created or destroyed under it.
  if (event->detail == GDK_NOTIFY_INFERIOR) {
    return TRUE;
  }
  uint8_t kind = event->type == GDK_ENTER_NOTIFY ? WOX_POINTER_ENTER : WOX_POINTER_LEAVE;
  if (kind == WOX_POINTER_LEAVE) {
    clear_linux_resize_cursor(window);
    emit_pointer(window, (GdkEvent *)event, kind, event->x, event->y, 0, 0.0, 0.0, event->state, event->window);
    return TRUE;
  }
  double client_x = event->x;
  double client_y = event->y;
  pointer_client_position(window, event->window, event->x, event->y, &client_x, &client_y);
  int edge = linux_window_resize_edge(window, client_x, client_y);
  if (edge >= 0) {
    apply_linux_resize_cursor(window, edge);
    return TRUE;
  }
  emit_pointer(window, (GdkEvent *)event, kind, event->x, event->y, 0, 0.0, 0.0, event->state, event->window);
  return TRUE;
}

static gboolean on_pointer_button(GtkWidget *widget, GdkEventButton *event, gpointer data) {
  (void)widget;
  WoxLinuxWindow *window = data;
  if (window->forwarding_embedded_pointer) {
    return FALSE;
  }
  WoxLinuxWindow *move = store_linux_pointer_event(window, event->x, event->y, event->window, event->x_root, event->y_root, event->time);
  if (move->layer_move_active) {
    if (event->type == GDK_BUTTON_RELEASE) {
      update_layer_shell_move(move);
      end_layer_shell_move(move);
      emit_pointer(window, (GdkEvent *)event, WOX_POINTER_UP, event->x, event->y, portable_pointer_button(event->button), 0.0, 0.0, event->state, event->window);
    }
    return TRUE;
  }
  // An embedded strip shares the owner's GDK window. Dispatch the press to
  // the strip before resize or focus handling, retaining the owner's root
  // coordinates and timestamp for gtk_window_begin_move_drag.
  if (window->accessory_inset > 0 && window->pointer_client_y < 0 && event->type != GDK_BUTTON_RELEASE) {
    WoxLinuxWindow *child = window->top_accessory;
    if (event->type == GDK_BUTTON_PRESS && child != NULL && !child->pointer_passthrough) {
      emit_pointer(child, (GdkEvent *)event, WOX_POINTER_DOWN, window->pointer_client_x, window->pointer_client_y + window->accessory_inset,
                   portable_pointer_button(event->button), 0.0, 0.0, event->state, NULL);
    }
    return TRUE;
  }
  if (event->type == GDK_BUTTON_PRESS && event->button == GDK_BUTTON_PRIMARY) {
    int edge = linux_window_resize_edge(window, window->pointer_client_x, window->pointer_client_y);
    if (edge >= 0) {
      gtk_window_begin_resize_drag(GTK_WINDOW(window->window), (GdkWindowEdge)edge, GDK_BUTTON_PRIMARY, (int)round(window->pointer_root_x), (int)round(window->pointer_root_y), event->time);
      return TRUE;
    }
  }
  if (event->type == GDK_BUTTON_PRESS) {
    gtk_widget_grab_focus(window->gl_area);
  }
  uint8_t kind = event->type == GDK_BUTTON_RELEASE ? WOX_POINTER_UP : WOX_POINTER_DOWN;
  emit_pointer(window, (GdkEvent *)event, kind, event->x, event->y, portable_pointer_button(event->button), 0.0, 0.0, event->state, event->window);
  return TRUE;
}

static gboolean on_pointer_scroll(GtkWidget *widget, GdkEventScroll *event, gpointer data) {
  (void)widget;
  WoxLinuxWindow *window = data;
  if (window->forwarding_embedded_pointer) {
    return FALSE;
  }
  double scroll_x = 0.0;
  double scroll_y = 0.0;
  double delta_x = 0.0;
  double delta_y = 0.0;
  if (gdk_event_get_scroll_deltas((GdkEvent *)event, &delta_x, &delta_y)) {
    scroll_x = delta_x * 40.0;
    scroll_y = -delta_y * 40.0;
  } else {
    switch (event->direction) {
    case GDK_SCROLL_UP:
      scroll_y = 40.0;
      break;
    case GDK_SCROLL_DOWN:
      scroll_y = -40.0;
      break;
    case GDK_SCROLL_LEFT:
      scroll_x = -40.0;
      break;
    case GDK_SCROLL_RIGHT:
      scroll_x = 40.0;
      break;
    default:
      break;
    }
  }
  emit_pointer(window, (GdkEvent *)event, WOX_POINTER_SCROLL, event->x, event->y, 0, scroll_x, scroll_y, event->state, event->window);
  return TRUE;
}

static void on_drag_data_received(GtkWidget *widget, GdkDragContext *context, gint x, gint y, GtkSelectionData *data, guint info, guint time, gpointer user_data) {
  (void)widget;
  (void)x;
  (void)y;
  (void)info;
  WoxLinuxWindow *window = user_data;
  gchar **uris = gtk_selection_data_get_uris(data);
  GString *paths = g_string_new(NULL);
  if (uris != NULL) {
    for (guint index = 0; uris[index] != NULL; index++) {
      gchar *path = g_filename_from_uri(uris[index], NULL, NULL);
      if (path == NULL || path[0] == '\0') {
        g_free(path);
        continue;
      }
      if (paths->len > 0) {
        g_string_append_c(paths, '\n');
      }
      g_string_append(paths, path);
      g_free(path);
    }
    g_strfreev(uris);
  }
  if (paths->len > 0 && window != NULL && window->context != 0) {
    woxGoLinuxFileDrop(window->context, paths->str);
  }
  g_string_free(paths, TRUE);
  gtk_drag_finish(context, TRUE, FALSE, time);
}

typedef enum {
  WOX_LAYER_BACKGROUND = 0,
  WOX_LAYER_BOTTOM = 1,
  WOX_LAYER_TOP = 2,
  WOX_LAYER_OVERLAY = 3,
} WoxLayer;

typedef enum {
  WOX_EDGE_LEFT = 0,
  WOX_EDGE_RIGHT = 1,
  WOX_EDGE_TOP = 2,
  WOX_EDGE_BOTTOM = 3,
} WoxEdge;

typedef enum {
  WOX_KEYBOARD_NONE = 0,
  WOX_KEYBOARD_EXCLUSIVE = 1,
  WOX_KEYBOARD_ON_DEMAND = 2,
} WoxKeyboardMode;

typedef gboolean (*WoxLayerIsSupported)(void);
typedef void (*WoxLayerInitForWindow)(GtkWindow *window);
typedef void (*WoxLayerSetLayer)(GtkWindow *window, WoxLayer layer);
typedef void (*WoxLayerSetKeyboardMode)(GtkWindow *window, WoxKeyboardMode mode);
typedef void (*WoxLayerSetAnchor)(GtkWindow *window, WoxEdge edge, gboolean anchored);
typedef void (*WoxLayerSetMonitor)(GtkWindow *window, GdkMonitor *monitor);
typedef void (*WoxLayerSetMargin)(GtkWindow *window, WoxEdge edge, int margin);
typedef void (*WoxLayerSetExclusiveZone)(GtkWindow *window, int exclusive_zone);
typedef void (*WoxLayerSetNamespace)(GtkWindow *window, const char *name_space);
typedef void (*WoxLayerTryForceCommit)(GtkWindow *window);

static WoxLayerIsSupported layer_is_supported;
static WoxLayerInitForWindow layer_init_for_window;
static WoxLayerSetLayer layer_set_layer;
static WoxLayerSetKeyboardMode layer_set_keyboard_mode;
static WoxLayerSetAnchor layer_set_anchor;
static WoxLayerSetMonitor layer_set_monitor;
static WoxLayerSetMargin layer_set_margin;
static WoxLayerSetExclusiveZone layer_set_exclusive_zone;
static WoxLayerSetNamespace layer_set_namespace;
static WoxLayerTryForceCommit layer_try_force_commit;

static bool resolve_layer_shell(void) {
  static bool checked;
  static bool available;
  static void *library;
  if (checked) {
    return available;
  }
  checked = true;
  library = dlopen("libgtk-layer-shell.so.0", RTLD_LAZY | RTLD_LOCAL);
  if (library == NULL) {
    woxGoLinuxLayerShellLoadFailed(dlerror());
    return false;
  }
#define RESOLVE_LAYER_SYMBOL(target, name) *(void **)(&target) = dlsym(library, name)
#define REQUIRE_LAYER_SYMBOL(target, name) \
  do { \
    RESOLVE_LAYER_SYMBOL(target, name); \
    if (target == NULL) { \
      woxGoLinuxLayerShellLoadFailed("missing required symbol " name); \
      dlclose(library); \
      return false; \
    } \
  } while (0)
  REQUIRE_LAYER_SYMBOL(layer_is_supported, "gtk_layer_is_supported");
  REQUIRE_LAYER_SYMBOL(layer_init_for_window, "gtk_layer_init_for_window");
  REQUIRE_LAYER_SYMBOL(layer_set_layer, "gtk_layer_set_layer");
  REQUIRE_LAYER_SYMBOL(layer_set_keyboard_mode, "gtk_layer_set_keyboard_mode");
  REQUIRE_LAYER_SYMBOL(layer_set_anchor, "gtk_layer_set_anchor");
  REQUIRE_LAYER_SYMBOL(layer_set_monitor, "gtk_layer_set_monitor");
  REQUIRE_LAYER_SYMBOL(layer_set_margin, "gtk_layer_set_margin");
#undef REQUIRE_LAYER_SYMBOL
  // Optional. Older layer-shell builds still place the window; without this
  // symbol a panel's exclusive zone keeps the screenshot mask below the bar.
  RESOLVE_LAYER_SYMBOL(layer_set_exclusive_zone, "gtk_layer_set_exclusive_zone");
  // Optional. Older layer-shell builds still place the window; Hyprland rules
  // need this name to match the surface.
  RESOLVE_LAYER_SYMBOL(layer_set_namespace, "gtk_layer_set_namespace");
  // Optional. 0.9+ commits a layer surface when GTK has no commit scheduled.
  // The GL present path below also commits directly; see commit_layer_shell_before_swap.
  RESOLVE_LAYER_SYMBOL(layer_try_force_commit, "gtk_layer_try_force_commit");
#undef RESOLVE_LAYER_SYMBOL
  available = true;
  return available;
}

static bool enable_layer_shell(GtkWindow *window, bool desktop) {
  bool wayland = false;
#ifdef GDK_WINDOWING_WAYLAND
  GdkDisplay *display = gtk_widget_get_display(GTK_WIDGET(window));
  wayland = display != NULL && GDK_IS_WAYLAND_DISPLAY(display);
#endif
  int32_t allowed = desktop ? woxGoLinuxDesktopWindowUsesLayerShell(wayland) : woxGoLinuxWindowUsesLayerShell(wayland);
  if (!allowed || !resolve_layer_shell() || !layer_is_supported()) {
    return false;
  }
  layer_init_for_window(window);
  // Desktop policy can supply a role namespace; otherwise compositor rules
  // continue to match Wox's app id.
  if (layer_set_namespace != NULL) {
    char *name_space = woxGoLinuxWindowLayerNamespace(wayland);
    layer_set_namespace(window, name_space != NULL ? name_space : linux_app_id());
    free(name_space);
  }
  // TOP sits above ordinary xdg_toplevels. OVERLAY is reserved for Topmost
  // HUDs so showing the launcher cannot cover a timer or tooltip.
  layer_set_layer(window, WOX_LAYER_TOP);
  layer_set_keyboard_mode(window, WOX_KEYBOARD_EXCLUSIVE);
  layer_set_anchor(window, WOX_EDGE_TOP, TRUE);
  layer_set_anchor(window, WOX_EDGE_LEFT, TRUE);
  layer_set_anchor(window, WOX_EDGE_BOTTOM, FALSE);
  layer_set_anchor(window, WOX_EDGE_RIGHT, FALSE);
  return true;
}

// layer_shell_stack_layer maps Topmost onto the layer-shell band above the launcher.
// Desktop surfaces stay on BOTTOM by default so normal windows cover them, and move
// to TOP when pinned above ordinary apps.
static WoxLayer layer_shell_stack_layer(bool topmost, bool screenshot, bool desktop) {
  if (desktop) {
    return topmost ? WOX_LAYER_TOP : WOX_LAYER_BOTTOM;
  }
  if (topmost || screenshot) {
    return WOX_LAYER_OVERLAY;
  }
  return WOX_LAYER_TOP;
}

// layer_shell_exclusive_zone lets a screenshot surface cover a panel. -1 places
// it on the full output; 0 keeps the launcher inside the area the panel reserved.
static int layer_shell_exclusive_zone(bool screenshot) {
  return screenshot ? -1 : 0;
}

static void apply_layer_shell_stack(WoxLinuxWindow *window) {
  if (window == NULL || !window->layer_shell_enabled || layer_set_layer == NULL || window->window == NULL) {
    return;
  }
  WoxLayer layer = (window->accessory_parent != NULL && !window->accessory_embedded)
                       ? WOX_LAYER_TOP
                       : layer_shell_stack_layer(window->topmost, window->screenshot_window, window->desktop_window);
  layer_set_layer(GTK_WINDOW(window->window), layer);
}

static void apply_layer_shell_exclusive_zone(WoxLinuxWindow *window) {
  if (window == NULL || !window->layer_shell_enabled || layer_set_exclusive_zone == NULL || window->window == NULL) {
    return;
  }
  layer_set_exclusive_zone(GTK_WINDOW(window->window), layer_shell_exclusive_zone(window->screenshot_window));
}

// raise_linux_topmost_windows puts HUD/screenshot surfaces back above a just-shown launcher.
static void raise_linux_topmost_windows(WoxLinuxWindow *except) {
  for (GList *node = linux_windows; node != NULL; node = node->next) {
    WoxLinuxWindow *window = node->data;
    if (window == except || window->accessory_parent != NULL || window->application_window || window->closed || !window->visible || (!window->topmost && !window->screenshot_window)) {
      continue;
    }
    if (window->layer_shell_enabled) {
      apply_layer_shell_stack(window);
      continue;
    }
    GdkWindow *gdk_window = gtk_widget_get_window(window->window);
    if (gdk_window != NULL) {
      gdk_window_raise(gdk_window);
    }
  }
}

static void apply_linux_window_size(WoxLinuxWindow *window, int width, int height);
static void apply_linux_pointer_passthrough(WoxLinuxWindow *window);
static void sync_detached_top_accessory(WoxLinuxWindow *owner);

// linux_top_accessory_uses_separate_surface keeps layer-shell top accessories on
// their own wl_surface and GdkFrameClock so continuous animation (e.g. snowfall)
// does not stall launcher input commits or re-trigger compositor blur on the body.
// Plain xdg_toplevels (GNOME Wayland) lack global placement and X11 drags one
// window at a time, so both retain embedded attachment.
static bool linux_top_accessory_uses_separate_surface(bool owner_layer_shell, bool child_layer_shell) {
  return owner_layer_shell && child_layer_shell;
}

// The launcher keeps reporting content coordinates. Only the native toplevel
// includes the accessory strip, so the compositor translates both together.
static void size_top_accessory(WoxLinuxWindow *owner, int inset) {
  if (owner->accessory_inset == inset) return;
  owner->accessory_inset = inset;
  if (owner->top_accessory != NULL) {
    GtkWidget *area = owner->top_accessory->gl_area;
    gtk_widget_set_visible(area, inset > 0);
    gtk_widget_set_size_request(area, -1, inset);
    gtk_widget_queue_resize(area);
  }
  owner->has_last_im_cursor_rect = false;
  if (owner->input_enabled) {
    GdkRectangle caret = owner->input_cursor_rect;
    caret.y += inset;
    gtk_im_context_set_cursor_location(owner->im_context, &caret);
    owner->last_im_cursor_rect = caret;
    owner->has_last_im_cursor_rect = true;
  }
  apply_linux_window_size(owner, (int)ceilf(owner->preferred_width), (int)ceilf(owner->preferred_height));
  apply_linux_pointer_passthrough(owner);
}

static void place_window(WoxLinuxWindow *window) {
  if (window->anchored_popup) {
    // gtk_window_move would discard the parent-relative GDK positioner.
    return;
  }
  GdkDisplay *display = gtk_widget_get_display(window->window);
  GdkMonitor *monitor = NULL;
  if (display != NULL && window->has_preferred_position) {
    monitor = gdk_display_get_monitor_at_point(display, (int)window->preferred_x, (int)window->preferred_y);
  }
  if (monitor == NULL && display != NULL) {
    monitor = gdk_display_get_primary_monitor(display);
  }
  GdkRectangle workarea = {0, 0, (int)window->preferred_width, (int)window->preferred_height};
  if (monitor != NULL) {
    gdk_monitor_get_workarea(monitor, &workarea);
  }
  int x = window->has_preferred_position ? (int)window->preferred_x : workarea.x + (workarea.width - (int)window->preferred_width) / 2;
  int y = window->has_preferred_position ? (int)window->preferred_y : workarea.y + (workarea.height - (int)window->preferred_height) / 3;
  if (window->top_accessory != NULL && window->top_accessory->visible && window->top_accessory->accessory_embedded) {
    int inset = (int)ceilf(window->top_accessory->preferred_height);
    // Plain xdg_toplevels have no global origin. Their compositor clips the
    // surface; using GTK's synthetic (0,0) would remove the strip entirely.
    if (window->layer_shell_enabled || wox_linux_desktop_window_id(window->window) != 0) {
      inset = MIN(inset, MAX(0, y - workarea.y));
    }
    size_top_accessory(window, inset);
  }
  y -= window->accessory_inset;
  if (window->layer_shell_enabled) {
    if (monitor != NULL) {
      layer_set_monitor(GTK_WINDOW(window->window), monitor);
    }
    layer_set_margin(GTK_WINDOW(window->window), WOX_EDGE_LEFT, x - workarea.x);
    layer_set_margin(GTK_WINDOW(window->window), WOX_EDGE_TOP, y - workarea.y);
  } else {
    gtk_window_move(GTK_WINDOW(window->window), x, y);
  }
  if (window->top_accessory != NULL && !window->top_accessory->accessory_embedded &&
      window->visible && window->window != NULL && gtk_widget_get_mapped(window->window)) {
    sync_detached_top_accessory(window);
  }
}

#ifdef GDK_WINDOWING_WAYLAND
static struct zwp_relative_pointer_manager_v1 *wox_relative_pointer_manager;

static void wox_relative_registry_global(void *data, struct wl_registry *registry, uint32_t name, const char *interface, uint32_t version) {
  (void)data;
  (void)version;
  if (strcmp(interface, zwp_relative_pointer_manager_v1_interface.name) == 0) {
    wox_relative_pointer_manager = wl_registry_bind(registry, name, &zwp_relative_pointer_manager_v1_interface, 1);
  }
}

static void wox_relative_registry_remove(void *data, struct wl_registry *registry, uint32_t name) {
  (void)data;
  (void)registry;
  (void)name;
}

static const struct wl_registry_listener wox_relative_registry_listener = {
    .global = wox_relative_registry_global,
    .global_remove = wox_relative_registry_remove,
};

static void ensure_relative_pointer_manager(GdkDisplay *display) {
  static bool checked;
  if (checked || display == NULL || !GDK_IS_WAYLAND_DISPLAY(display)) {
    return;
  }
  checked = true;
  struct wl_display *wl_display = gdk_wayland_display_get_wl_display(display);
  if (wl_display == NULL) {
    return;
  }
  struct wl_registry *registry = wl_display_get_registry(wl_display);
  if (registry == NULL) {
    return;
  }
  wl_registry_add_listener(registry, &wox_relative_registry_listener, NULL);
  wl_display_roundtrip(wl_display);
}

static void on_relative_pointer_motion(void *data, struct zwp_relative_pointer_v1 *pointer, uint32_t utime_hi, uint32_t utime_lo, wl_fixed_t dx, wl_fixed_t dy, wl_fixed_t dx_unaccel, wl_fixed_t dy_unaccel) {
  (void)pointer;
  (void)utime_hi;
  (void)utime_lo;
  (void)dx_unaccel;
  (void)dy_unaccel;
  WoxLinuxWindow *window = data;
  if (!window->layer_move_active) {
    return;
  }
  // Accelerated relative motion is the cursor's on-screen movement and does
  // not invert when the layer surface moves under a stationary pointer.
  window->layer_move_pending_dx += (float)wl_fixed_to_double(dx);
  window->layer_move_pending_dy += (float)wl_fixed_to_double(dy);
}

static const struct zwp_relative_pointer_v1_listener wox_relative_pointer_listener = {
    .relative_motion = on_relative_pointer_motion,
};

static void *start_relative_pointer(WoxLinuxWindow *window) {
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  GdkDisplay *display = gdk_window != NULL ? gdk_window_get_display(gdk_window) : gtk_widget_get_display(window->window);
  ensure_relative_pointer_manager(display);
  if (wox_relative_pointer_manager == NULL || display == NULL || !GDK_IS_WAYLAND_DISPLAY(display)) {
    return NULL;
  }
  GdkSeat *seat = gdk_display_get_default_seat(display);
  GdkDevice *pointer = seat != NULL ? gdk_seat_get_pointer(seat) : NULL;
  struct wl_pointer *wl_pointer = pointer != NULL ? gdk_wayland_device_get_wl_pointer(pointer) : NULL;
  if (wl_pointer == NULL) {
    return NULL;
  }
  struct zwp_relative_pointer_v1 *relative = zwp_relative_pointer_manager_v1_get_relative_pointer(wox_relative_pointer_manager, wl_pointer);
  if (relative == NULL) {
    return NULL;
  }
  zwp_relative_pointer_v1_add_listener(relative, &wox_relative_pointer_listener, window);
  return relative;
}

static void stop_relative_pointer(WoxLinuxWindow *window) {
  if (window->layer_move_relative_pointer == NULL) {
    return;
  }
  zwp_relative_pointer_v1_destroy(window->layer_move_relative_pointer);
  window->layer_move_relative_pointer = NULL;
}
#else
static void *start_relative_pointer(WoxLinuxWindow *window) {
  (void)window;
  return NULL;
}

static void stop_relative_pointer(WoxLinuxWindow *window) {
  (void)window;
}
#endif

static void flush_layer_shell_move(WoxLinuxWindow *window) {
  if (!window->layer_move_active) {
    return;
  }
  if (window->layer_move_pending_dx == 0 && window->layer_move_pending_dy == 0) {
    return;
  }
  window->preferred_x += window->layer_move_pending_dx;
  window->preferred_y += window->layer_move_pending_dy;
  window->layer_move_pending_dx = 0;
  window->layer_move_pending_dy = 0;
  window->has_preferred_position = true;
  woxGoLinuxBoundsChanged(window->context);
  place_window(window);
  if (window->layer_move_relative_pointer == NULL) {
    window->layer_move_skip_sample = true;
  }
}

static void update_layer_shell_move(WoxLinuxWindow *window) {
  if (!window->layer_move_active) {
    return;
  }
  if (window->layer_move_relative_pointer != NULL) {
    return;
  }
  float dx = (float)(window->pointer_client_x - window->layer_move_last_local_x);
  float dy = (float)(window->pointer_client_y - window->layer_move_last_local_y);
  window->layer_move_last_local_x = window->pointer_client_x;
  window->layer_move_last_local_y = window->pointer_client_y;
  if (window->layer_move_skip_sample) {
    window->layer_move_skip_sample = false;
    return;
  }
  window->layer_move_pending_dx += dx;
  window->layer_move_pending_dy += dy;
}

static gboolean layer_shell_move_tick(GtkWidget *widget, GdkFrameClock *clock, gpointer data) {
  (void)widget;
  (void)clock;
  WoxLinuxWindow *window = data;
  if (!window->layer_move_active) {
    window->layer_move_tick_id = 0;
    return G_SOURCE_REMOVE;
  }
  flush_layer_shell_move(window);
  return G_SOURCE_CONTINUE;
}

static void end_layer_shell_move(WoxLinuxWindow *window) {
  if (!window->layer_move_active) {
    return;
  }
  flush_layer_shell_move(window);
  stop_relative_pointer(window);
  if (window->layer_move_tick_id != 0 && window->gl_area != NULL) {
    gtk_widget_remove_tick_callback(window->gl_area, window->layer_move_tick_id);
    window->layer_move_tick_id = 0;
  }
  if (window->layer_move_grabbed) {
    GdkWindow *gdk_window = window->window != NULL ? gtk_widget_get_window(window->window) : NULL;
    GdkDisplay *display = gdk_window != NULL ? gdk_window_get_display(gdk_window) : NULL;
    GdkSeat *seat = display != NULL ? gdk_display_get_default_seat(display) : NULL;
    if (seat != NULL) {
      gdk_seat_ungrab(seat);
    }
    window->layer_move_grabbed = false;
  }
  window->layer_move_active = false;
}

static void start_layer_shell_move(WoxLinuxWindow *window) {
  if (window->layer_move_active) {
    return;
  }
  window->layer_move_last_local_x = window->pointer_client_x;
  window->layer_move_last_local_y = window->pointer_client_y;
  window->layer_move_pending_dx = 0;
  window->layer_move_pending_dy = 0;
  window->layer_move_skip_sample = false;
  window->has_preferred_position = true;
  window->layer_move_active = true;
  window->layer_move_grabbed = false;
  window->layer_move_relative_pointer = start_relative_pointer(window);
  if (window->layer_move_tick_id == 0 && window->gl_area != NULL) {
    window->layer_move_tick_id = gtk_widget_add_tick_callback(window->gl_area, layer_shell_move_tick, window, NULL);
  }
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  GdkDisplay *display = gdk_window != NULL ? gdk_window_get_display(gdk_window) : NULL;
  if (display == NULL) {
    return;
  }
  GdkCursor *cursor = gdk_cursor_new_from_name(display, "grabbing");
  if (cursor == NULL) {
    cursor = gdk_cursor_new_for_display(display, GDK_FLEUR);
  }
  GdkEvent *press = window->dispatching_pointer_event;
  if (press == NULL && window->top_accessory != NULL) {
    press = window->top_accessory->dispatching_pointer_event;
  }
  GdkGrabStatus status = gdk_seat_grab(
      gdk_display_get_default_seat(display),
      gdk_window,
      GDK_SEAT_CAPABILITY_POINTER,
      FALSE,
      cursor,
      press,
      NULL,
      NULL);
  if (cursor != NULL) {
    g_object_unref(cursor);
  }
  window->layer_move_grabbed = status == GDK_GRAB_SUCCESS;
}

// trace_linux_window_environment records the display capabilities that affect GtkGLArea presentation.
static void trace_linux_window_environment(WoxLinuxWindow *window) {
  if (!wox_linux_render_trace_enabled || window == NULL) {
    return;
  }
  GdkDisplay *display = gtk_widget_get_display(window->window);
  GdkScreen *screen = gtk_widget_get_screen(window->window);
  GdkVisual *rgba_visual = screen != NULL ? gdk_screen_get_rgba_visual(screen) : NULL;
  GdkVisual *window_visual = gtk_widget_get_visual(window->window);
  unsigned long xid = wox_linux_desktop_window_id(window->window);
  trace_linux_render(
      "event=window_environment displayType=%s xid=%#lx x11Compositor=%d rgbaVisualAvailable=%d usingRgbaVisual=%d perPixelAlpha=%d backgroundBlur=%d layerShell=%d applicationWindow=%d singleOverlaySurface=%d",
      display != NULL ? G_OBJECT_TYPE_NAME(display) : "unknown",
      xid,
      wox_linux_desktop_compositor_present(window->window),
      rgba_visual != NULL,
      rgba_visual != NULL && rgba_visual == window_visual,
      window->per_pixel_alpha,
      window->background_effect != NULL,
      window->layer_shell_enabled,
      window->application_window,
      window->single_overlay_surface);
}

// trace_linux_window_geometry compares requested, GTK, GDK, and GL-area sizes at one lifecycle point.
static void trace_linux_window_geometry(WoxLinuxWindow *window, const char *event) {
  if (!wox_linux_render_trace_enabled || window == NULL) {
    return;
  }
  int gtk_x = 0;
  int gtk_y = 0;
  int gtk_width = 0;
  int gtk_height = 0;
  gtk_window_get_position(GTK_WINDOW(window->window), &gtk_x, &gtk_y);
  gtk_window_get_size(GTK_WINDOW(window->window), &gtk_width, &gtk_height);
  GdkWindow *native = gtk_widget_get_window(window->window);
  int gdk_x = 0;
  int gdk_y = 0;
  int gdk_width = 0;
  int gdk_height = 0;
  if (native != NULL) {
    gdk_window_get_geometry(native, &gdk_x, &gdk_y, &gdk_width, &gdk_height);
  }
  int scale = gtk_widget_get_scale_factor(window->gl_area);
  unsigned long xid = wox_linux_desktop_window_id(window->window);
  trace_linux_render(
      "event=%s epoch=%llu preferred=%.0f,%.0f %.0fx%.0f gtk=%d,%d %dx%d gdk=%d,%d %dx%d glArea=%dx%d overlayArea=%dx%d scale=%d visible=%d mapped=%d viewable=%d xid=%#lx",
      event,
      (unsigned long long)window->epoch,
      window->preferred_x,
      window->preferred_y,
      window->preferred_width,
      window->preferred_height,
      gtk_x,
      gtk_y,
      gtk_width,
      gtk_height,
      gdk_x,
      gdk_y,
      gdk_width,
      gdk_height,
      gtk_widget_get_allocated_width(window->gl_area),
      gtk_widget_get_allocated_height(window->gl_area),
      window->overlay_gl_area != NULL ? gtk_widget_get_allocated_width(window->overlay_gl_area) : 0,
      window->overlay_gl_area != NULL ? gtk_widget_get_allocated_height(window->overlay_gl_area) : 0,
      scale,
      window->visible,
      gtk_widget_get_mapped(window->window),
      native != NULL && gdk_window_is_viewable(native),
      xid);
}

static void destroy_linux_background_effect(WoxLinuxWindow *window);

static void linux_background_effect_info(const char *message) {
  if (message != NULL) {
    woxGoLinuxInfo(message);
  }
}

// Keep the antialiased GL fringe outside the compositor's opaque region.
static void apply_linux_window_corner_shape(WoxLinuxWindow *window) {
  if (window == NULL || window->closed || window->window == NULL || !gtk_widget_get_realized(window->window)) {
    return;
  }
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  if (gdk_window == NULL) {
    return;
  }
  gdk_window_set_opaque_region(gdk_window, NULL);
  if (!wox_linux_desktop_supports_corner_shape(window->window)) {
    return;
  }
  float radius = window->custom_window_chrome ? window->corner_radius : 0.0f;
  if (window->accessory_inset > 0) {
    int width = gdk_window_get_width(gdk_window);
    cairo_region_t *shape = rounded_rect_region(width, gdk_window_get_height(gdk_window) - window->accessory_inset, radius);
    cairo_region_translate(shape, 0, window->accessory_inset);
    cairo_rectangle_int_t strip = {0, 0, width, window->accessory_inset};
    cairo_region_union_rectangle(shape, &strip);
    gtk_widget_shape_combine_region(window->window, shape);
    cairo_region_destroy(shape);
    return;
  }
  if (radius <= 0.0f) {
    if (!window->pointer_passthrough) {
      gtk_widget_shape_combine_region(window->window, NULL);
    }
    return;
  }
  // GDK shape dimensions and the authored radius are both surface-local logical units.
  cairo_region_t *region = rounded_rect_region(gdk_window_get_width(gdk_window), gdk_window_get_height(gdk_window), radius);
  if (!window->pointer_passthrough) {
    gtk_widget_shape_combine_region(window->window, region);
  }
  cairo_region_destroy(region);
}

// apply_linux_background_effect attaches ext-background-effect-v1 once to the
// current toplevel wl_surface. GtkGLArea is a no-window widget, so a second
// bind on the parent surface is a protocol error. GTK also recreates the
// Wayland surface across hide/show, so a stale effect object must be dropped.
static void apply_linux_background_effect(WoxLinuxWindow *window) {
  if (window == NULL || window->closed || window->window == NULL) {
    return;
  }
  apply_linux_window_corner_shape(window);
  if (window->screenshot_window || window->background_blur_disabled || !wox_linux_background_blur_available()) {
    destroy_linux_background_effect(window);
    return;
  }
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  if (gdk_window == NULL) {
    return;
  }
  gdk_window_set_opaque_region(gdk_window, NULL);
  void *surface = wox_linux_background_effect_surface(gdk_window);
  if (surface == NULL) {
    return;
  }
  if (window->background_effect != NULL && window->background_effect_surface != surface) {
    linux_background_effect_info("linux background effect: dropping stale protocol object after wl_surface recreate");
    destroy_linux_background_effect(window);
  }
  if (window->background_effect == NULL) {
    window->background_effect = wox_linux_background_effect_attach(gdk_window);
    window->background_effect_surface = window->background_effect != NULL ? surface : NULL;
    if (window->background_effect != NULL) {
      linux_background_effect_info("linux background effect: attached ext-background-effect-v1");
    }
  }
  if (window->background_effect == NULL) {
    return;
  }
  wox_linux_background_effect_update(window->background_effect, gdk_window_get_width(gdk_window), gdk_window_get_height(gdk_window) - window->accessory_inset, window->accessory_inset, window->corner_radius);
}

// destroy_linux_background_effect drops protocol objects before GTK destroys the wl_surface.
static void destroy_linux_background_effect(WoxLinuxWindow *window) {
  if (window == NULL) {
    return;
  }
  wox_linux_background_effect_destroy(window->background_effect);
  window->background_effect = NULL;
  window->background_effect_surface = NULL;
}

static gboolean on_window_configure(GtkWidget *widget, GdkEventConfigure *event, gpointer data) {
  WoxLinuxWindow *window = data;
  int x, y;
  if (window->top_accessory != NULL && window->top_accessory->visible && window->top_accessory->accessory_embedded &&
      wox_linux_desktop_accessory_needs_resize(widget, window->accessory_inset, (int)ceilf(window->top_accessory->preferred_height), &x, &y)) {
    window->preferred_x = x;
    window->preferred_y = y;
    window->has_preferred_position = true;
    place_window(window);
  }
  trace_linux_render("event=configure_event epoch=%llu eventBounds=%d,%d %dx%d", (unsigned long long)window->epoch, event->x, event->y, event->width, event->height);
  woxGoLinuxBoundsChanged(window->context);
  trace_linux_window_geometry(window, "configure_state");
  apply_linux_background_effect(window);
  return FALSE;
}

static gboolean on_window_map(GtkWidget *widget, GdkEvent *event, gpointer data) {
  (void)widget;
  (void)event;
  apply_linux_background_effect(data);
  trace_linux_window_geometry(data, "map");
  return FALSE;
}

static gboolean on_window_unmap(GtkWidget *widget, GdkEvent *event, gpointer data) {
  (void)widget;
  (void)event;
  WoxLinuxWindow *window = data;
  if (window != NULL) {
    window->layer_surface_presented = false;
  }
  destroy_linux_background_effect(window);
  trace_linux_window_geometry(window, "unmap");
  return FALSE;
}

// apply_utility_taskbar_hints keeps launcher/overlay windows out of the
// taskbar and pager. GTK skip_* hints are X11-only; Wayland relies on layer-shell.
static void apply_utility_taskbar_hints(WoxLinuxWindow *window) {
  if (window->application_window) {
    return;
  }
  gtk_window_set_skip_taskbar_hint(GTK_WINDOW(window->window), TRUE);
  gtk_window_set_skip_pager_hint(GTK_WINDOW(window->window), TRUE);
  wox_linux_desktop_skip_taskbar(window->window);
}

// apply_linux_window_size makes GTK's allocation match the target size before the
// next frame; gtk_window_resize alone is asynchronous.
static void apply_linux_window_size(WoxLinuxWindow *window, int width, int height) {
  if (width <= 0 || height <= 0) {
    return;
  }
  height += window->accessory_inset;
  trace_linux_render("event=resize_begin epoch=%llu requested=%dx%d", (unsigned long long)window->epoch, width, height);
  trace_linux_window_geometry(window, "resize_before");
  gtk_window_set_default_size(GTK_WINDOW(window->window), width, height);
  // Layer-shell and non-resizable X11 windows both need the size request; a resize
  // request alone can leave the widget allocation on its pre-map or previous-result size.
  if (window->layer_shell_enabled || !gtk_window_get_resizable(GTK_WINDOW(window->window))) {
    gtk_widget_set_size_request(window->window, width, height);
  }
  gtk_window_resize(GTK_WINDOW(window->window), width, height);
  gtk_widget_queue_resize(window->window);
  gtk_container_check_resize(GTK_CONTAINER(window->window));
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  if (gdk_window != NULL) {
    gdk_window_resize(gdk_window, width, height);
  }
  wox_linux_desktop_resize(window->window, width, height);
  apply_linux_window_corner_shape(window);
  trace_linux_window_geometry(window, "resize_after_request");
}

// GTK coalesces render requests. A real host invalidation must always win
// over an animation tick queued during the same display interval.
static void request_host_render(WoxLinuxWindow *window) {
  window->host_render_pending = true;
  gtk_gl_area_queue_render(GTK_GL_AREA(window->gl_area));
}

static void stop_sprite_ticks(WoxLinuxWindow *window) {
  if (window->sprite_tick_id) gtk_widget_remove_tick_callback(window->gl_area, window->sprite_tick_id);
  window->sprite_tick_id = 0;
  window->next_sprite_tick = 0;
  window->sprite_render_pending = false;
}

// Bound work on high-refresh monitors. Once the last supplied motion segment
// expires, only a new host sample may restart the frame clock.
static gboolean sprite_tick(GtkWidget *area, GdkFrameClock *clock, gpointer data) {
  WoxLinuxWindow *window = data;
  gint64 now = gdk_frame_clock_get_frame_time(clock);
  if (window->closed || !window->visible || g_get_monotonic_time() >= wox_sprite_deadline(&window->renderer.sprites)) {
    window->sprite_tick_id = 0;
    window->next_sprite_tick = 0;
    return G_SOURCE_REMOVE;
  }
  if (now + 500 >= window->next_sprite_tick) {
    const gint64 interval = G_USEC_PER_SEC / 60;
    window->next_sprite_tick = MAX(now, window->next_sprite_tick + interval);
    if (window->next_sprite_tick == now) window->next_sprite_tick += interval;
    window->sprite_render_pending = true;
    gtk_gl_area_queue_render(GTK_GL_AREA(area));
  }
  return G_SOURCE_CONTINUE;
}

// Hardware GL and a transparent retained frame are required for the two planes.
static bool supports_sprites(WoxLinuxWindow *window) {
  return window && !window->closed && window->per_pixel_alpha && window->renderer.ready &&
         !window->renderer.software_gl && !window->renderer.sprites_disabled;
}

// The owner GL area is current again before copying either of the host batches.
int32_t wox_linux_window_move_sprites(WoxLinuxWindow *window, int32_t front, WoxSpriteSegment segment, const uint8_t *pixels, const WoxAtlasSprite *items) {
  if (!supports_sprites(window)) return -1;
  WoxGLSprites *scene = &window->renderer.sprites;
  bool current = make_renderer_current(window->gl_area);
  if (current && !scene->program && segment.image_id) {
    scene->program = create_program(wox_sprite_vertex_source, wox_sprite_fragment_source);
  }
  if (!current || !wox_upload_sprites(scene, front != 0, segment, pixels, items, g_get_monotonic_time())) {
    stop_sprite_ticks(window);
    wox_release_sprites(scene, current);
    window->renderer.sprites_disabled = true;
    return -1;
  }
  if (wox_sprite_deadline(scene) == 0) {
    stop_sprite_ticks(window);
    wox_release_sprites(scene, true);
  } else if (window->visible && !window->sprite_tick_id) {
    window->sprite_tick_id = gtk_widget_add_tick_callback(window->gl_area, sprite_tick, window, NULL);
  }
  return 0;
}

static void queue_linux_window_render(WoxLinuxWindow *window);

// Both immediate presentation and interactive redraw drain GTK damage on the UI thread.
static void process_linux_window_updates(GdkWindow *native) {
  wox_linux_note_stage("process-updates");
  G_GNUC_BEGIN_IGNORE_DEPRECATIONS
  gdk_window_process_updates(native, TRUE);
  G_GNUC_END_IGNORE_DEPRECATIONS
  wox_linux_note_stage("process-updates-done");
}

// present_linux_window_now presents a full frame at the current allocation before
// SetBounds returns, matching Windows redrawWindowAfterResize.
static void present_linux_window_now(WoxLinuxWindow *window) {
  if (window->closed || !window->visible || window->context == 0 || window->presenting) {
    return;
  }
  if (window->rendering) {
    // SetBounds during GtkGLArea::render must not call gdk_window_process_updates.
    // That re-enters the render signal, and the nested glXMakeCurrent waits for
    // the outer frame that cannot return. queue_linux_window_render waits until
    // this signal returns; a direct queue_render is cleared before it can run.
    queue_linux_window_render(window);
    return;
  }
  trace_linux_window_geometry(window, "present_now_begin");
  window->presenting = true;
  if (window->top_accessory != NULL && window->top_accessory->visible && window->accessory_inset > 0) {
    int owner_width = gtk_widget_get_allocated_width(window->gl_area);
    int accessory_width = gtk_widget_get_allocated_width(window->top_accessory->gl_area);
    if (!window->layer_surface_presented || accessory_width != owner_width) {
      request_host_render(window->top_accessory);
    }
  }
  request_host_render(window);
  if (window->overlay_gl_area != NULL && window->overlay_frame_pending) {
    gtk_gl_area_queue_render(GTK_GL_AREA(window->overlay_gl_area));
  }
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  if (gdk_window != NULL) {
    gdk_window_invalidate_rect(gdk_window, NULL, TRUE);
    process_linux_window_updates(gdk_window);
  }
  window->presenting = false;
  trace_linux_window_geometry(window, "present_now_end");
}

static void stop_linux_animation_frames(WoxLinuxWindow *window);

// X11 moves the real toplevel during a WM drag. Preserve the content origin
// before adding or removing space above it, including when toggled mid-session.
static void remember_accessory_owner_position(WoxLinuxWindow *owner) {
  int x, y;
  if (!owner->visible || !wox_linux_desktop_get_position(owner->window, &x, &y)) return;
  owner->preferred_x = x;
  owner->preferred_y = y + owner->accessory_inset;
  owner->has_preferred_position = true;
}

// sync_detached_top_accessory positions and maps a separate layer-shell top
// accessory above its owner without touching the owner's wl_surface or blur region.
static void sync_detached_top_accessory(WoxLinuxWindow *owner) {
  if (owner == NULL || owner->closed || owner->window == NULL || !owner->layer_shell_enabled) {
    return;
  }
  WoxLinuxWindow *child = owner->top_accessory;
  if (child == NULL || child->closed || child->window == NULL || child->accessory_embedded || !child->layer_shell_enabled) {
    return;
  }
  if (!owner->visible || !child->visible) {
    if (gtk_widget_get_visible(child->window)) {
      gtk_widget_hide(child->window);
    }
    return;
  }
  GdkDisplay *display = gtk_widget_get_display(owner->window);
  GdkMonitor *monitor = NULL;
  if (display != NULL && owner->has_preferred_position) {
    monitor = gdk_display_get_monitor_at_point(display, (int)owner->preferred_x, (int)owner->preferred_y);
  }
  if (monitor == NULL && display != NULL) {
    monitor = gdk_display_get_primary_monitor(display);
  }
  GdkRectangle workarea = {0, 0, (int)owner->preferred_width, (int)owner->preferred_height};
  if (monitor != NULL) {
    gdk_monitor_get_workarea(monitor, &workarea);
  }
  int owner_x = owner->has_preferred_position ? (int)owner->preferred_x : workarea.x + (workarea.width - (int)owner->preferred_width) / 2;
  int owner_y = owner->has_preferred_position ? (int)owner->preferred_y : workarea.y + (workarea.height - (int)owner->preferred_height) / 3;
  int target_width = (int)ceilf(owner->preferred_width);
  int avail_height = MIN((int)ceilf(child->accessory_requested_height), MAX(0, owner_y - workarea.y));
  if (target_width <= 0 || avail_height <= 0) {
    if (gtk_widget_get_visible(child->window)) {
      gtk_widget_hide(child->window);
    }
    return;
  }
  int child_x = owner_x;
  int child_y = owner_y - avail_height;
  int prev_x = (int)child->preferred_x;
  int prev_y = (int)child->preferred_y;
  bool was_mapped = gtk_widget_get_visible(child->window) && gtk_widget_get_mapped(child->window);
  bool size_changed = !was_mapped ||
                      (int)ceilf(child->preferred_width) != target_width ||
                      (int)ceilf(child->preferred_height) != avail_height;
  child->preferred_x = (float)child_x;
  child->preferred_y = (float)child_y;
  child->preferred_width = (float)target_width;
  child->preferred_height = (float)avail_height;
  child->has_preferred_position = true;
  apply_layer_shell_stack(child);
  if (monitor != NULL) {
    layer_set_monitor(GTK_WINDOW(child->window), monitor);
  }
  layer_set_margin(GTK_WINDOW(child->window), WOX_EDGE_LEFT, child_x - workarea.x);
  layer_set_margin(GTK_WINDOW(child->window), WOX_EDGE_TOP, child_y - workarea.y);
  if (!was_mapped) {
    apply_linux_window_size(child, target_width, avail_height);
    request_host_render(child);
    gtk_widget_show_all(child->window);
    apply_linux_pointer_passthrough(child);
    apply_utility_taskbar_hints(child);
    apply_wayland_app_id(child);
    GdkWindow *mapped_window = gtk_widget_get_window(child->window);
    bool mapped_size_matches = mapped_window != NULL &&
                               gtk_widget_get_allocated_width(child->window) == target_width &&
                               gtk_widget_get_allocated_height(child->window) == avail_height &&
                               gdk_window_get_width(mapped_window) == target_width &&
                               gdk_window_get_height(mapped_window) == avail_height;
    if (!mapped_size_matches) {
      apply_linux_window_size(child, target_width, avail_height);
      if (monitor != NULL) {
        layer_set_monitor(GTK_WINDOW(child->window), monitor);
      }
      layer_set_margin(GTK_WINDOW(child->window), WOX_EDGE_LEFT, child_x - workarea.x);
      layer_set_margin(GTK_WINDOW(child->window), WOX_EDGE_TOP, child_y - workarea.y);
    }
    present_linux_window_now(child);
    return;
  }
  if (size_changed) {
    apply_linux_window_size(child, target_width, avail_height);
    apply_linux_pointer_passthrough(child);
    present_linux_window_now(child);
    return;
  }
  if (prev_x != child_x || prev_y != child_y) {
    if (layer_try_force_commit != NULL) {
      layer_try_force_commit(GTK_WINDOW(child->window));
    }
  }
}

// Only the GL area moves between containers for embedded accessories.
// Detached layer-shell accessories keep their own toplevel and wl_surface.
static void detach_top_accessory(WoxLinuxWindow *child) {
  WoxLinuxWindow *owner = child->accessory_parent;
  if (owner == NULL) return;
  bool closing = gtk_widget_in_destruction(owner->window);
  bool was_embedded = child->accessory_embedded;
  if (was_embedded && !closing) remember_accessory_owner_position(owner);
  child->accessory_parent = NULL;
  child->accessory_embedded = false;
  owner->top_accessory = NULL;
  if (!was_embedded) {
    if (!closing && child->window != NULL && gtk_widget_get_visible(child->window)) {
      gtk_widget_hide(child->window);
    }
    return;
  }
  GtkWidget *area = child->gl_area;
  g_object_ref(area);
  gtk_widget_hide(area);
  gtk_container_remove(GTK_CONTAINER(owner->content_box), area);
  gtk_container_add(GTK_CONTAINER(child->overlay), area);
  gtk_widget_set_size_request(area, -1, -1);
  gtk_widget_set_no_show_all(area, FALSE);
  gtk_widget_set_vexpand(area, TRUE);
  g_object_unref(area);
  if (!closing && owner->accessory_inset != 0) {
    size_top_accessory(owner, 0);
    place_window(owner);
    apply_linux_background_effect(owner);
  }
}

static void hide_native(WoxLinuxWindow *window, bool restore_previous) {
  if (window == NULL) {
    return;
  }
  end_layer_shell_move(window);
  if (window->closed || !window->visible) {
    return;
  }
  trace_linux_window_geometry(window, "hide_begin");
  bool should_restore = restore_previous && window->active && wox_linux_desktop_can_restore_focus(window->window);
  emit_focus(window, false);
  if (window->closed) {
    return;
  }
  window->visible = false;
  g_clear_handle_id(&window->interactive_idle, g_source_remove);
  window->layer_surface_presented = false;
  window->has_last_im_cursor_rect = false;
  if (window->overlay_has_content) {
    window->overlay_frame_pending = true;
  }
  stop_linux_animation_frames(window);
  stop_sprite_ticks(window);
  if (window->accessory_parent != NULL && window->accessory_embedded) {
    WoxLinuxWindow *owner = window->accessory_parent;
    remember_accessory_owner_position(owner);
    size_top_accessory(owner, 0);
    place_window(owner);
    apply_linux_background_effect(owner);
  }
  if (window->top_accessory != NULL && !window->top_accessory->accessory_embedded &&
      window->top_accessory->window != NULL && gtk_widget_get_visible(window->top_accessory->window)) {
    gtk_widget_hide(window->top_accessory->window);
  }
  g_clear_handle_id(&window->resource_trim, g_source_remove);
  release_hidden_storage(&window->renderer, window->gl_area);
  release_hidden_storage(&window->overlay_renderer, window->overlay_gl_area);
  reset_large_image_policy(window);
  destroy_linux_background_effect(window);
  if (window->window != NULL) {
    gtk_widget_hide(window->window);
  }
  if (should_restore) {
    wox_linux_desktop_restore_focus(window->window);
  }
  wox_linux_desktop_clear_focus(window->window);
  trace_linux_window_geometry(window, "hide_end");
}

static void on_gl_realize(GtkGLArea *area, gpointer data) {
  WoxLinuxWindow *window = data;
  WoxLinuxRenderer *renderer = GTK_WIDGET(area) == window->overlay_gl_area ? &window->overlay_renderer : &window->renderer;
  initialize_renderer(window, renderer, GTK_WIDGET(area));
}

static void on_gl_unrealize(GtkGLArea *area, gpointer data) {
  WoxLinuxWindow *window = data;
  WoxLinuxRenderer *renderer = GTK_WIDGET(area) == window->overlay_gl_area ? &window->overlay_renderer : &window->renderer;
  if (GTK_WIDGET(area) == window->overlay_gl_area) {
    window->overlay_has_content = false;
    window->overlay_frame_pending = false;
  }
  trace_linux_render("event=renderer_unrealize surface=%s generation=%llu", linux_renderer_name(window, renderer), (unsigned long long)renderer->context_generation);
  if (GTK_WIDGET(area) == window->gl_area) stop_sprite_ticks(window);
  destroy_renderer(renderer, GTK_WIDGET(area));
}

// linux_custom_chrome_corner_radius is the present clip for authored chrome.
// A negative requested radius keeps the default rounded shape, matching macOS.
static float linux_custom_chrome_corner_radius(bool custom, float requested) {
  if (!custom) {
    return 0.0f;
  }
  if (requested < 0.0f) {
    return wox_linux_window_corner_radius;
  }
  return requested;
}

// apply_linux_window_corner_mask punches the window silhouette after a rectangular
// blit. Widget Radius only paints a rounded fill; children can still write the
// corner cutouts. Windows clips the composition visual and HWND, macOS sets
// masksToBounds; Linux presents a rectangle, so those pixels stayed opaque.
static void apply_linux_window_corner_mask(WoxLinuxWindow *window, WoxLinuxRenderer *renderer) {
  if (window == NULL || renderer == NULL || !window->per_pixel_alpha || renderer->rect_program == 0 || renderer->vertex_array == 0) {
    return;
  }
  if (renderer->logical_width <= 0.0f || renderer->logical_height <= 0.0f || renderer->frame_width <= 0 || renderer->frame_height <= 0) {
    return;
  }
  float requested = window->corner_radius;
  if (renderer->sprites.back.atlas) {
    requested = renderer->sprites.back.segment.radius;
  } else if (renderer->sprites.front.atlas) {
    requested = renderer->sprites.front.segment.radius;
  }
  float radius = fminf(requested, fminf(renderer->logical_width, renderer->logical_height) * 0.5f);
  if (radius <= 0.0f) {
    return;
  }
  glViewport(0, 0, renderer->frame_width, renderer->frame_height);
  glDisable(GL_SCISSOR_TEST);
  glBindVertexArray(renderer->vertex_array);
  glEnable(GL_BLEND);
  glBlendEquation(GL_FUNC_ADD);
  glBlendFunc(GL_ZERO, GL_SRC_ALPHA);
  glUseProgram(renderer->rect_program);
  apply_linux_drawing_state(renderer, renderer->rect_program, linux_identity_transform, false);
  glUniform2f(renderer->rect_viewport, renderer->logical_width, renderer->logical_height);
  glUniform4f(renderer->rect_bounds, 0.0f, 0.0f, renderer->logical_width, renderer->logical_height);
  const float color[4] = {1.0f, 1.0f, 1.0f, 1.0f};
  glUniform4fv(renderer->rect_color, 1, color);
  glUniform1f(renderer->rect_radius, radius);
  glUniform1f(renderer->rect_stroke_width, 0.0f);
  glUniform1f(renderer->rect_aa_pad, 0.0f);
  glUniform1i(renderer->rect_polygon_count, 0);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
  glUseProgram(0);
  glBindVertexArray(0);
}

// The first host frame and retained animation frames must use identical ordering.
static void compose_linux_frame(WoxLinuxWindow *window, WoxLinuxRenderer *renderer, GLint target) {
  if (renderer->sprites.program) {
    glBindFramebuffer(GL_FRAMEBUFFER, target);
    wox_composite_sprites(&renderer->sprites, renderer->frame_texture, renderer->frame_width, renderer->frame_height, renderer->scale, g_get_monotonic_time());
  } else {
    glBlitFramebuffer(0, 0, renderer->frame_width, renderer->frame_height, 0, 0, renderer->frame_width, renderer->frame_height, GL_COLOR_BUFFER_BIT, GL_NEAREST);
    glBindFramebuffer(GL_FRAMEBUFFER, target);
  }
  apply_linux_window_corner_mask(window, renderer);
}

static void present_linux_renderer(WoxLinuxWindow *window, WoxLinuxRenderer *renderer) {
  if (renderer == NULL || renderer->frame_framebuffer == 0) {
    return;
  }
  GLint default_framebuffer = 0;
  glGetIntegerv(GL_DRAW_FRAMEBUFFER_BINDING, &default_framebuffer);
  glBindFramebuffer(GL_READ_FRAMEBUFFER, renderer->frame_framebuffer);
  glBindFramebuffer(GL_DRAW_FRAMEBUFFER, default_framebuffer);
  compose_linux_frame(window, renderer, default_framebuffer);
  glFlush();
  if (wox_linux_render_trace_enabled) {
    GLenum gl_error = glGetError();
    trace_linux_render("event=gtk_present frameId=%llu surface=%s size=%dx%d frameFramebuffer=%u defaultFramebuffer=%d glError=%#x", (unsigned long long)window->trace_frame_id, linux_renderer_name(window, renderer), renderer->frame_width, renderer->frame_height, renderer->frame_framebuffer, default_framebuffer, (unsigned int)gl_error);
  }
}

static bool should_commit_layer_shell_before_swap(bool layer_surface_presented, bool other_visible_layer) {
  return layer_surface_presented && other_visible_layer;
}

static bool has_other_visible_layer_window(WoxLinuxWindow *window) {
  for (GList *node = linux_windows; node != NULL; node = node->next) {
    WoxLinuxWindow *other = node->data;
    if (other == window || other->accessory_parent == window || window->accessory_parent == other || other->closed || !other->visible || !other->layer_shell_enabled) {
      continue;
    }
    return true;
  }
  return false;
}

// commit_layer_shell_before_swap commits the layer surface before GtkGLArea
// returns into eglSwapBuffers only when an already-presented surface may be
// occluded by another layer window. Unconditionally committing here flushes
// pending margin, blur, and size updates onto the previous buffer (or a
// buffer-less initial map) before eglSwapBuffers attaches the matching frame,
// causing 1-frame position/blur flashes on KWin and other Wayland compositors.
static void commit_layer_shell_before_swap(WoxLinuxWindow *window) {
  if (window != NULL && window->accessory_parent != NULL && window->accessory_embedded) window = window->accessory_parent;
  if (window == NULL || window->closed || !window->visible || !window->layer_shell_enabled || window->window == NULL) {
    return;
  }
  if (!should_commit_layer_shell_before_swap(window->layer_surface_presented, has_other_visible_layer_window(window))) {
    return;
  }
  wox_linux_note_stage("layer-commit");
  if (layer_try_force_commit != NULL) {
    layer_try_force_commit(GTK_WINDOW(window->window));
  }
#ifdef GDK_WINDOWING_WAYLAND
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  if (gdk_window != NULL && GDK_IS_WAYLAND_WINDOW(gdk_window)) {
    struct wl_surface *surface = gdk_wayland_window_get_wl_surface(gdk_window);
    if (surface != NULL) {
      wl_surface_commit(surface);
    }
    GdkDisplay *display = gdk_window_get_display(gdk_window);
    struct wl_display *wl_display = display != NULL && GDK_IS_WAYLAND_DISPLAY(display) ? gdk_wayland_display_get_wl_display(display) : NULL;
    if (wl_display != NULL) {
      wl_display_flush(wl_display);
    }
  }
#endif
  wox_linux_note_stage("layer-commit-done");
}

static gboolean on_gl_render(GtkGLArea *area, GdkGLContext *context, gpointer data) {
  wox_linux_note_stage("gl-render");
  WoxLinuxWindow *window = data;
  WoxLinuxRenderer *renderer = GTK_WIDGET(area) == window->overlay_gl_area ? &window->overlay_renderer : &window->renderer;
  trace_linux_render("event=gtk_render frameId=%llu surface=%s context=%p allocated=%dx%d scale=%d closed=%d visible=%d ready=%d", (unsigned long long)window->trace_frame_id, linux_renderer_name(window, renderer), (void *)context, gtk_widget_get_allocated_width(GTK_WIDGET(area)), gtk_widget_get_allocated_height(GTK_WIDGET(area)), gtk_widget_get_scale_factor(GTK_WIDGET(area)), window->closed, window->visible, renderer->ready);
  if (window->closed || !window->visible || window->context == 0 || !renderer->ready) {
    commit_layer_shell_before_swap(window);
    wox_linux_note_stage("gtk-after-gl-render");
    return TRUE;
  }
  if (GTK_WIDGET(area) == window->overlay_gl_area) {
    // The background frame only sets overlay_frame_pending. Clearing here keeps
    // gtk_gl_area_make_current off the background render stack.
    if (window->overlay_frame_pending || !window->overlay_has_content || renderer->frame_framebuffer == 0) {
      window->overlay_frame_pending = false;
      window->overlay_has_content = false;
      glDisable(GL_SCISSOR_TEST);
      glClearColor(0.0f, 0.0f, 0.0f, 0.0f);
      glClear(GL_COLOR_BUFFER_BIT);
    } else {
      wox_linux_note_stage("gl-present");
      present_linux_renderer(window, renderer);
      wox_linux_note_stage("gl-present-done");
    }
    commit_layer_shell_before_swap(window);
    wox_linux_note_stage("gtk-after-gl-render");
    return TRUE;
  }
  int width = gtk_widget_get_allocated_width(GTK_WIDGET(area));
  int height = gtk_widget_get_allocated_height(GTK_WIDGET(area));
  int scale = gtk_widget_get_scale_factor(GTK_WIDGET(area));
  if (scale <= 0) {
    scale = 1;
  }
  bool reuse = window->sprite_render_pending && !window->host_render_pending && renderer->sprites.program &&
               renderer->frame_framebuffer && renderer->frame_width == width * scale && renderer->frame_height == height * scale &&
               renderer->scale == scale && renderer->last_presented_generation == renderer->context_generation;
  window->host_render_pending = window->sprite_render_pending = false;
  if (reuse) {
    present_linux_renderer(window, renderer);
  } else if (width > 0 && height > 0) {
    g_clear_handle_id(&window->interactive_idle, g_source_remove);
    window->rendering = true;
    woxGoLinuxFrame(window->context, (float)width, (float)height, width * scale, height * scale, (float)scale, supports_sprites(window));
    window->rendering = false;
  }
  commit_layer_shell_before_swap(window);
  if (window->accessory_parent == NULL || !window->accessory_embedded) {
    window->layer_surface_presented = true;
  }
  wox_linux_note_stage("gtk-after-gl-render");
  return TRUE;
}

static void on_scale_changed(GObject *object, GParamSpec *specification, gpointer data) {
  (void)object;
  (void)specification;
  WoxLinuxWindow *window = data;
  if (!window->closed) {
    trace_linux_window_geometry(window, "scale_changed");
    apply_linux_background_effect(window);
    request_host_render(window);
    if (window->context != 0) {
      woxGoLinuxWindowDisplayChanged(window->context);
    }
  }
}

static gboolean on_focus_in(GtkWidget *widget, GdkEventFocus *event, gpointer data) {
  (void)widget;
  (void)event;
  WoxLinuxWindow *window = data;
  if (!window->closed && window->visible) {
    g_hash_table_remove_all(window->pressed_keys);
    if (window->input_enabled) {
      wox_linux_note_stage("im-focus-in");
      gtk_im_context_focus_in(window->im_context);
      window->has_last_im_cursor_rect = false;
      wox_linux_note_stage("im-focus-in-done");
    }
    emit_focus(window, true);
  }
  return FALSE;
}

// Both keyboard focus loss and deferred toplevel deactivation use the same blur policy.
static void finish_focus_loss(gpointer data) {
  WoxLinuxWindow *window = data;
  if (window->closed || window->native_dialog_active) {
    return;
  }
  wox_linux_desktop_clear_focus(window->window);
  emit_focus(window, false);
  if (!window->closed && window->hide_on_blur && window->visible) {
    hide_native(window, false);
  }
}

static gboolean on_focus_out(GtkWidget *widget, GdkEventFocus *event, gpointer data) {
  (void)event;
  WoxLinuxWindow *window = data;
  if (window->closed) {
    return FALSE;
  }
  g_hash_table_remove_all(window->pressed_keys);
  if (window->input_enabled) {
    wox_linux_note_stage("im-focus-out");
    gtk_im_context_focus_out(window->im_context);
    gtk_im_context_reset(window->im_context);
    wox_linux_note_stage("im-focus-out-done");
  }
  window->input_composing = false;
  window->ime_escape_down = false;
  window->has_last_im_cursor_rect = false;
  // IME and key state follow actual keyboard focus even during a compositor grab.
  if (!wox_linux_desktop_defer_move_blur(widget)) {
    finish_focus_loss(window);
  }
  return FALSE;
}

// User close requests honor the application policy; gtk_widget_destroy remains unconditional.
static gboolean on_window_delete(GtkWidget *widget, GdkEvent *event, gpointer data) {
  (void)widget;
  (void)event;
  WoxLinuxWindow *window = data;
  return window != NULL && !window->closed && window->context != 0 && woxGoLinuxCloseRequested(window->context) != 0;
}

static void on_window_destroy(GtkWidget *widget, gpointer data) {
  WoxLinuxWindow *window = data;
  if (window->top_accessory != NULL) detach_top_accessory(window->top_accessory);
  if (window->accessory_parent != NULL) detach_top_accessory(window);
  stop_linux_animation_frames(window);
  stop_sprite_ticks(window);
  destroy_linux_background_effect(window);
  end_layer_shell_move(window);
  wox_linux_desktop_clear_focus(widget);
  if (window->closed) {
    return;
  }
  uintptr_t context = window->context;
  uint64_t epoch = window->epoch;
  bool active = window->active;
  window->closed = true;
  window->visible = false;
  window->active = false;
  window->context = 0;
  linux_windows = g_list_remove(linux_windows, window);
  g_clear_handle_id(&window->interactive_idle, g_source_remove);
  if (window->invalidate_idle != 0) {
    g_source_remove(window->invalidate_idle);
    window->invalidate_idle = 0;
  }
  g_clear_handle_id(&window->resource_trim, g_source_remove);
  if (window->overlay_present_idle != 0) {
    g_source_remove(window->overlay_present_idle);
    window->overlay_present_idle = 0;
  }
  if (window->accessibility_idle != 0) {
    g_source_remove(window->accessibility_idle);
    window->accessibility_idle = 0;
  }
  if (context != 0) {
    woxGoLinuxAccessibilityDrop(context);
  }
  clear_active_web_view(window, false);
  g_clear_pointer(&window->action_hotkey_js, g_free);
  g_hash_table_destroy(window->web_view_cache);
  g_hash_table_destroy(window->web_view_signatures);
  g_hash_table_destroy(window->web_view_content_keys);
  window->web_view_cache = NULL;
  window->web_view_signatures = NULL;
  window->web_view_content_keys = NULL;
  gtk_im_context_set_client_window(window->im_context, NULL);
  g_object_unref(window->im_context);
  window->im_context = NULL;
  g_hash_table_destroy(window->pressed_keys);
  window->pressed_keys = NULL;
  if (window->accessibility_nodes != NULL) {
    g_hash_table_destroy(window->accessibility_nodes);
    window->accessibility_nodes = NULL;
  }
  if (context != 0) {
    if (g_atomic_int_get(&wox_linux_window_count) > 0) {
      g_atomic_int_add(&wox_linux_window_count, -1);
    }
    woxGoLinuxDestroyed(context, epoch, active ? 1 : 0);
    if (!wox_linux_task_owned && g_atomic_int_get(&wox_linux_window_count) == 0 && gtk_main_level() > 0) {
      gtk_main_quit();
    }
  }
  // ponytail: Keep this small closed handle alive so concurrent Go calls cannot observe freed memory; add reference counting if repeated window creation becomes measurable.
}

typedef struct {
  uintptr_t context;
  int32_t result;
} WoxLinuxStart;

// Start inside the event loop so background catalog loads can dispatch UI callbacks immediately.
// Starting before gtk_main rejected those callbacks and left onboarding stuck in its loading state.
static gboolean start_linux_runtime(gpointer data) {
  WoxLinuxStart *start = data;
  start->result = woxGoLinuxStart(start->context);
  if (start->result != 0 || (!wox_linux_task_owned && g_atomic_int_get(&wox_linux_window_count) == 0)) {
    gtk_main_quit();
  }
  return G_SOURCE_REMOVE;
}

// Mesa selects a software rasterizer when the first GL context is created.
int32_t wox_linux_enable_software_rendering(void) {
  return g_setenv("LIBGL_ALWAYS_SOFTWARE", "true", TRUE) &&
         g_setenv("GALLIUM_DRIVER", "llvmpipe", TRUE) &&
         g_setenv("__GLX_VENDOR_LIBRARY_NAME", "mesa", TRUE);
}

// Called on the GTK thread after the worker has released its last native resource.
int32_t wox_linux_finish_task(void) {
  if (!wox_linux_task_owned || gtk_main_level() == 0) return 0;
  gtk_main_quit();
  return 1;
}

static void on_linux_screen_changed(GdkScreen *screen, gpointer data) {
  (void)screen;
  if (data != NULL) {
    woxGoLinuxDisplayChanged((uintptr_t)data);
  }
}

int32_t wox_linux_run(uintptr_t context, int32_t task_owned) {
  if (context == 0 || g_atomic_int_get(&wox_linux_runtime_running) != 0) {
    return -1;
  }
  if (!wox_linux_desktop_init_threads()) {
    return -3;
  }
  apply_linux_app_identity();
  if (!gtk_init_check(NULL, NULL)) {
    return -2;
  }
  apply_linux_app_icon();
  wox_linux_background_effect_probe(gdk_display_get_default());
  wox_linux_main_thread = pthread_self();
  g_atomic_int_set(&wox_linux_runtime_running, 1);
  wox_linux_task_owned = task_owned != 0;
  GdkScreen *screen = gdk_screen_get_default();
  gulong monitors_changed_id = 0;
  gulong size_changed_id = 0;
  if (screen != NULL) {
    monitors_changed_id = g_signal_connect(screen, "monitors-changed", G_CALLBACK(on_linux_screen_changed), (gpointer)context);
    size_changed_id = g_signal_connect(screen, "size-changed", G_CALLBACK(on_linux_screen_changed), (gpointer)context);
  }
  WoxLinuxStart start = {.context = context, .result = -1};
  g_idle_add(start_linux_runtime, &start);
  g_atomic_int_set(&wox_linux_loop_active, 1);
  wox_linux_note_stage("gtk-main");
  gtk_main();
  wox_linux_note_stage("gtk-main-done");
  if (screen != NULL) {
    if (monitors_changed_id != 0) {
      g_signal_handler_disconnect(screen, monitors_changed_id);
    }
    if (size_changed_id != 0) {
      g_signal_handler_disconnect(screen, size_changed_id);
    }
  }
  wox_linux_task_owned = FALSE;
  g_atomic_int_set(&wox_linux_loop_active, 0);
  g_atomic_int_set(&wox_linux_runtime_running, 0);
  return start.result == 0 ? 0 : -1;
}

static void apply_linux_rgba_visual(GtkWidget *widget) {
  GdkScreen *screen = gtk_widget_get_screen(widget);
  if (screen == NULL) {
    return;
  }
  GdkVisual *visual = gdk_screen_get_rgba_visual(screen);
  if (visual != NULL) {
    gtk_widget_set_visual(widget, visual);
  }
}

static gboolean on_linux_transparent_draw(GtkWidget *widget, cairo_t *cr, gpointer data) {
  (void)widget;
  (void)data;
  cairo_set_operator(cr, CAIRO_OPERATOR_SOURCE);
  cairo_set_source_rgba(cr, 0.0, 0.0, 0.0, 0.0);
  cairo_paint(cr);
  return FALSE;
}

static void on_linux_transparent_screen_changed(GtkWidget *widget, GdkScreen *previous, gpointer data) {
  (void)previous;
  (void)data;
  apply_linux_rgba_visual(widget);
}

// Recording chrome and screenshot toolbars call Clear(Color{}) so the live
// desktop shows through. Utility windows (the launcher) also request an RGBA
// surface so custom chrome can punch rounded corners after realize; application
// windows stay opaque unless the compositor advertises ext-background-effect-v1.
static void enable_linux_per_pixel_alpha(WoxLinuxWindow *window) {
  GtkCssProvider *provider = gtk_css_provider_new();
  gtk_css_provider_load_from_data(provider, "window, overlay { background-color: rgba(0,0,0,0); background-image: none; }", -1, NULL);

  GtkWidget *widgets[] = {window->window, window->overlay};
  for (size_t index = 0; index < G_N_ELEMENTS(widgets); index++) {
    GtkWidget *widget = widgets[index];
    apply_linux_rgba_visual(widget);
    gtk_widget_set_app_paintable(widget, TRUE);
    gtk_style_context_add_provider(gtk_widget_get_style_context(widget), GTK_STYLE_PROVIDER(provider), GTK_STYLE_PROVIDER_PRIORITY_APPLICATION);
    g_signal_connect(widget, "screen-changed", G_CALLBACK(on_linux_transparent_screen_changed), window);
    g_signal_connect(widget, "draw", G_CALLBACK(on_linux_transparent_draw), window);
  }
  apply_linux_rgba_visual(window->gl_area);
  if (window->overlay_gl_area != NULL) {
    apply_linux_rgba_visual(window->overlay_gl_area);
  }
  g_object_unref(provider);
}

static void apply_pointer_passthrough_to_gdk_window(GdkWindow *native, bool enabled) {
  if (native == NULL) {
    return;
  }
  gdk_window_set_pass_through(native, enabled);
  // gdk_window_set_pass_through only affects in-process picking. Wayland and
  // X11 child GL surfaces still receive compositor input unless the input
  // region is empty, which is why the recording border ate toolbar clicks.
  if (enabled) {
    cairo_region_t *region = cairo_region_create();
    gdk_window_input_shape_combine_region(native, region, 0, 0);
    cairo_region_destroy(region);
    return;
  }
  gdk_window_input_shape_combine_region(native, NULL, 0, 0);
}

static void apply_linux_pointer_passthrough(WoxLinuxWindow *window) {
  if (window == NULL || window->closed || (window->accessory_parent != NULL && window->accessory_embedded)) {
    return;
  }
  apply_pointer_passthrough_to_gdk_window(gtk_widget_get_window(window->window), window->pointer_passthrough);
  apply_pointer_passthrough_to_gdk_window(gtk_widget_get_window(window->overlay), window->pointer_passthrough);
  apply_pointer_passthrough_to_gdk_window(gtk_widget_get_window(window->gl_area), window->pointer_passthrough);
  if (window->overlay_gl_area != NULL) {
    apply_pointer_passthrough_to_gdk_window(gtk_widget_get_window(window->overlay_gl_area), window->pointer_passthrough);
  }
  if (window->accessory_inset > 0 && window->top_accessory != NULL && window->top_accessory->pointer_passthrough && !window->pointer_passthrough) {
    GdkWindow *surface = gtk_widget_get_window(window->window);
    if (surface != NULL) {
      cairo_rectangle_int_t body = {0, window->accessory_inset, (int)ceilf(window->preferred_width), (int)ceilf(window->preferred_height)};
      cairo_region_t *input = cairo_region_create_rectangle(&body);
      gtk_widget_input_shape_combine_region(window->window, input);
      cairo_region_destroy(input);
    }
  } else if (!window->pointer_passthrough) {
    gtk_widget_input_shape_combine_region(window->window, NULL);
  }
}

static void on_linux_pointer_passthrough_realize(GtkWidget *widget, gpointer data) {
  (void)widget;
  apply_linux_pointer_passthrough(data);
}

// linux_window_uses_per_pixel_alpha is the create-time RGBA policy.
// GtkGLArea has_alpha cannot change after realize, and Open applies chrome
// afterward, so the launcher must request an alpha surface up front.
static bool linux_window_uses_per_pixel_alpha(bool application, bool nonactivating, bool screenshot, bool blur_available) {
  return nonactivating || screenshot || !application || blur_available;
}

// apply_window_geometry_hints keeps aspect and min-size constraints on the same GdkGeometry.
static void apply_window_geometry_hints(WoxLinuxWindow *window) {
  if (window == NULL || window->window == NULL) {
    return;
  }
  GdkGeometry geometry = {0};
  GdkWindowHints hints = 0;
  if (window->aspect_ratio > 0.0f) {
    geometry.min_aspect = window->aspect_ratio;
    geometry.max_aspect = window->aspect_ratio;
    hints |= GDK_HINT_ASPECT;
  }
  if (window->min_width > 0.0f || window->min_height > 0.0f) {
    geometry.min_width = (int)ceilf(window->min_width);
    geometry.min_height = (int)ceilf(window->min_height);
    hints |= GDK_HINT_MIN_SIZE;
  }
  if (hints != 0) {
    gtk_window_set_geometry_hints(GTK_WINDOW(window->window), NULL, &geometry, hints);
  }
}

static guint accessibility_id_hash(gconstpointer key) {
  uint64_t id = *(const uint64_t *)key;
  return (guint)(id ^ (id >> 32));
}

static gboolean accessibility_id_equal(gconstpointer a, gconstpointer b) {
  return *(const uint64_t *)a == *(const uint64_t *)b;
}

// A layer surface already positions independent overlays in desktop coordinates.
int32_t wox_linux_can_parent_popup(WoxLinuxWindow *window) {
#ifdef GDK_WINDOWING_WAYLAND
  return window != NULL && !window->closed && !window->layer_shell_enabled && !window->anchored_popup &&
         GDK_IS_WAYLAND_DISPLAY(gtk_widget_get_display(window->window));
#else
  return 0;
#endif
}

WoxLinuxWindow *wox_linux_window_create(const char *title, const char *app_id, float width, float height, int32_t hide_on_blur, int32_t window_role, int32_t nonactivating, int32_t resizable, int32_t transparent, float aspect_ratio, WoxLinuxPopup popup, uintptr_t context) {
  if (!is_main_thread() || width <= 0.0f || height <= 0.0f || context == 0) {
    return NULL;
  }
  if (popup.parent != NULL && !gtk_widget_get_mapped(popup.parent->window)) {
    return NULL;
  }
  WoxLinuxWindow *window = calloc(1, sizeof(WoxLinuxWindow));
  if (window == NULL) {
    return NULL;
  }
  window->preferred_width = width;
  window->preferred_height = height;
  window->hide_on_blur = hide_on_blur != 0;
  bool application_window = window_role == WOX_WINDOW_ROLE_APPLICATION;
  window->application_window = application_window;
  window->screenshot_window = window_role == WOX_WINDOW_ROLE_SCREENSHOT;
  window->desktop_window = window_role == WOX_WINDOW_ROLE_DESKTOP;
  window->nonactivating = nonactivating != 0 || window->desktop_window;
  window->transparent = transparent != 0;
  window->per_pixel_alpha = window->transparent || linux_window_uses_per_pixel_alpha(application_window, window->nonactivating, window->screenshot_window, wox_linux_background_blur_available() != 0);
  window->background_blur_disabled = window->transparent;
  window->im_context = gtk_im_multicontext_new();
  window->pressed_keys = g_hash_table_new(g_direct_hash, g_direct_equal);
  window->web_view_cache = g_hash_table_new_full(g_str_hash, g_str_equal, g_free, g_object_unref);
  window->web_view_signatures = g_hash_table_new_full(g_str_hash, g_str_equal, g_free, g_free);
  window->web_view_content_keys = g_hash_table_new_full(g_str_hash, g_str_equal, g_free, g_free);
  window->accessibility_nodes = g_hash_table_new_full(accessibility_id_hash, accessibility_id_equal, g_free, NULL);
  if (window->im_context == NULL || window->pressed_keys == NULL || window->web_view_cache == NULL || window->web_view_signatures == NULL || window->web_view_content_keys == NULL || window->accessibility_nodes == NULL) {
    if (window->im_context != NULL) {
      g_object_unref(window->im_context);
    }
    if (window->pressed_keys != NULL) {
      g_hash_table_destroy(window->pressed_keys);
    }
    if (window->web_view_cache != NULL) {
      g_hash_table_destroy(window->web_view_cache);
    }
    if (window->web_view_signatures != NULL) {
      g_hash_table_destroy(window->web_view_signatures);
    }
    if (window->web_view_content_keys != NULL) {
      g_hash_table_destroy(window->web_view_content_keys);
    }
    if (window->accessibility_nodes != NULL) {
      g_hash_table_destroy(window->accessibility_nodes);
    }
    free(window);
    return NULL;
  }
  window->anchored_popup = popup.parent != NULL;
  window->window = gtk_window_new(window->anchored_popup ? GTK_WINDOW_POPUP : GTK_WINDOW_TOPLEVEL);
  if (app_id != NULL) {
    g_object_set_data_full(G_OBJECT(window->window), "wox-wayland-app-id", g_strdup(app_id), g_free);
  }
  window->single_overlay_surface = wox_linux_desktop_uses_single_overlay_surface(window->window);
  window->overlay = gtk_overlay_new();
  window->gl_area = gtk_gl_area_new();
  window->overlay_gl_area = window->single_overlay_surface ? NULL : gtk_gl_area_new();
  window->accessibility_layer = gtk_fixed_new();
  gtk_window_set_title(GTK_WINDOW(window->window), title != NULL ? title : "Wox Go UI");
  gtk_window_set_default_size(GTK_WINDOW(window->window), (int)ceilf(width), (int)ceilf(height));
#ifdef GDK_WINDOWING_WAYLAND
  GdkDisplay *window_display = gtk_widget_get_display(window->window);
  if (!window->anchored_popup && window_display != NULL && GDK_IS_WAYLAND_DISPLAY(window_display)) {
    // Force CSD negotiation before disabling it so SSD-preferring compositors do not add a title bar.
    GtkWidget *empty_titlebar = gtk_fixed_new();
    gtk_widget_set_size_request(empty_titlebar, 0, 0);
    gtk_window_set_titlebar(GTK_WINDOW(window->window), empty_titlebar);
  }
#endif
  gtk_window_set_decorated(GTK_WINDOW(window->window), FALSE);
  // Frameless windows still need gtk_window_begin_resize_drag from the edge hit
  // test; gtk_window_set_resizable only tells the WM that interactive resize is allowed.
  gtk_window_set_resizable(GTK_WINDOW(window->window), resizable != 0);
  window->resize_edge = -1;
  window->aspect_ratio = aspect_ratio;
  apply_window_geometry_hints(window);
  // Application windows must stay visible to the desktop shell instead of using launcher-only utility hints.
  if (window->anchored_popup) {
    gtk_window_set_transient_for(GTK_WINDOW(window->window), GTK_WINDOW(popup.parent->window));
    gtk_window_set_type_hint(GTK_WINDOW(window->window), GDK_WINDOW_TYPE_HINT_TOOLTIP);
  } else if (application_window) {
    gtk_window_set_skip_taskbar_hint(GTK_WINDOW(window->window), FALSE);
    gtk_window_set_skip_pager_hint(GTK_WINDOW(window->window), FALSE);
    gtk_window_set_type_hint(GTK_WINDOW(window->window), GDK_WINDOW_TYPE_HINT_NORMAL);
    gtk_window_set_keep_above(GTK_WINDOW(window->window), FALSE);
  } else if (window->desktop_window) {
    gtk_window_set_skip_taskbar_hint(GTK_WINDOW(window->window), TRUE);
    gtk_window_set_skip_pager_hint(GTK_WINDOW(window->window), TRUE);
    gtk_window_set_type_hint(GTK_WINDOW(window->window), GDK_WINDOW_TYPE_HINT_UTILITY);
    gtk_window_set_keep_above(GTK_WINDOW(window->window), FALSE);
    gtk_window_set_keep_below(GTK_WINDOW(window->window), TRUE);
    gtk_window_stick(GTK_WINDOW(window->window));
  } else {
    gtk_window_set_skip_taskbar_hint(GTK_WINDOW(window->window), TRUE);
    gtk_window_set_skip_pager_hint(GTK_WINDOW(window->window), TRUE);
    gtk_window_set_type_hint(GTK_WINDOW(window->window), GDK_WINDOW_TYPE_HINT_UTILITY);
    gtk_window_set_keep_above(GTK_WINDOW(window->window), TRUE);
  }
  gtk_window_set_icon_name(GTK_WINDOW(window->window), linux_app_id());
  gtk_window_set_accept_focus(GTK_WINDOW(window->window), !window->nonactivating);
  gtk_window_set_focus_on_map(GTK_WINDOW(window->window), !window->nonactivating);
  gtk_window_set_position(GTK_WINDOW(window->window), window->anchored_popup ? GTK_WIN_POS_NONE : GTK_WIN_POS_CENTER);
  gtk_widget_set_app_paintable(window->window, TRUE);
  if (window->per_pixel_alpha) {
    enable_linux_per_pixel_alpha(window);
  }
  GtkTargetEntry file_drop_target = {(gchar *)"text/uri-list", 0, 0};
  gtk_drag_dest_set(window->window, GTK_DEST_DEFAULT_ALL, &file_drop_target, 1, GDK_ACTION_COPY);

  window->layer_shell_enabled = !window->anchored_popup && !application_window && enable_layer_shell(GTK_WINDOW(window->window), window->desktop_window);
  if (window->layer_shell_enabled) {
    apply_layer_shell_stack(window);
    apply_layer_shell_exclusive_zone(window);
    if (window->nonactivating) {
      // Exclusive keyboard on the fullscreen recording border steals Escape from
      // the screenshot toolbar. Nonactivating chrome must not own the seat.
      layer_set_keyboard_mode(GTK_WINDOW(window->window), WOX_KEYBOARD_NONE);
    }
  }

  gtk_gl_area_set_required_version(GTK_GL_AREA(window->gl_area), 3, 3);
  gtk_gl_area_set_use_es(GTK_GL_AREA(window->gl_area), FALSE);
  gtk_gl_area_set_has_alpha(GTK_GL_AREA(window->gl_area), window->per_pixel_alpha);
  gtk_gl_area_set_has_depth_buffer(GTK_GL_AREA(window->gl_area), FALSE);
  gtk_gl_area_set_has_stencil_buffer(GTK_GL_AREA(window->gl_area), FALSE);
  gtk_gl_area_set_auto_render(GTK_GL_AREA(window->gl_area), FALSE);
  gtk_widget_set_can_focus(window->gl_area, !window->nonactivating);
  gtk_widget_set_hexpand(window->gl_area, TRUE);
  gtk_widget_set_vexpand(window->gl_area, TRUE);
  if (window->overlay_gl_area != NULL) {
    gtk_gl_area_set_required_version(GTK_GL_AREA(window->overlay_gl_area), 3, 3);
    gtk_gl_area_set_use_es(GTK_GL_AREA(window->overlay_gl_area), FALSE);
    gtk_gl_area_set_has_alpha(GTK_GL_AREA(window->overlay_gl_area), TRUE);
    gtk_gl_area_set_has_depth_buffer(GTK_GL_AREA(window->overlay_gl_area), FALSE);
    gtk_gl_area_set_has_stencil_buffer(GTK_GL_AREA(window->overlay_gl_area), FALSE);
    gtk_gl_area_set_auto_render(GTK_GL_AREA(window->overlay_gl_area), FALSE);
    gtk_widget_set_can_focus(window->overlay_gl_area, FALSE);
    gtk_widget_set_hexpand(window->overlay_gl_area, TRUE);
    gtk_widget_set_vexpand(window->overlay_gl_area, TRUE);
  }
  // GTK bubbles child input to the top level, while Wayland may target the top-level surface
  // directly. Use one handler set there so a gesture cannot switch dispatch paths mid-stream.
  gtk_widget_add_events(window->window, GDK_POINTER_MOTION_MASK | GDK_BUTTON_PRESS_MASK | GDK_BUTTON_RELEASE_MASK | GDK_ENTER_NOTIFY_MASK | GDK_LEAVE_NOTIFY_MASK | GDK_SCROLL_MASK | GDK_SMOOTH_SCROLL_MASK);
  window->content_box = gtk_box_new(GTK_ORIENTATION_VERTICAL, 0);
  gtk_container_add(GTK_CONTAINER(window->window), window->content_box);
  gtk_box_pack_end(GTK_BOX(window->content_box), window->overlay, TRUE, TRUE, 0);
  gtk_widget_show(window->content_box);
  gtk_container_add(GTK_CONTAINER(window->overlay), window->gl_area);
  if (window->overlay_gl_area != NULL) {
    gtk_overlay_add_overlay(GTK_OVERLAY(window->overlay), window->overlay_gl_area);
    gtk_overlay_set_overlay_pass_through(GTK_OVERLAY(window->overlay), window->overlay_gl_area, FALSE);
  }
  gtk_overlay_add_overlay(GTK_OVERLAY(window->overlay), window->accessibility_layer);
  gtk_overlay_set_overlay_pass_through(GTK_OVERLAY(window->overlay), window->accessibility_layer, TRUE);
  gtk_widget_set_opacity(window->accessibility_layer, 0.0);
  gtk_widget_set_halign(window->accessibility_layer, GTK_ALIGN_FILL);
  gtk_widget_set_valign(window->accessibility_layer, GTK_ALIGN_FILL);
  gtk_widget_show(window->overlay);
  gtk_widget_show(window->gl_area);
  if (window->overlay_gl_area != NULL) {
    gtk_widget_show(window->overlay_gl_area);
  }
  gtk_widget_show(window->accessibility_layer);

  g_signal_connect(window->gl_area, "realize", G_CALLBACK(on_gl_realize), window);
  g_signal_connect(window->gl_area, "realize", G_CALLBACK(on_linux_pointer_passthrough_realize), window);
  g_signal_connect(window->gl_area, "unrealize", G_CALLBACK(on_gl_unrealize), window);
  g_signal_connect(window->gl_area, "render", G_CALLBACK(on_gl_render), window);
  g_signal_connect(window->gl_area, "notify::scale-factor", G_CALLBACK(on_scale_changed), window);
  if (window->overlay_gl_area != NULL) {
    g_signal_connect(window->overlay_gl_area, "realize", G_CALLBACK(on_gl_realize), window);
    g_signal_connect(window->overlay_gl_area, "realize", G_CALLBACK(on_linux_pointer_passthrough_realize), window);
    g_signal_connect(window->overlay_gl_area, "unrealize", G_CALLBACK(on_gl_unrealize), window);
    g_signal_connect(window->overlay_gl_area, "render", G_CALLBACK(on_gl_render), window);
  }
  g_signal_connect(window->window, "motion-notify-event", G_CALLBACK(on_pointer_motion), window);
  g_signal_connect(window->window, "enter-notify-event", G_CALLBACK(on_pointer_crossing), window);
  g_signal_connect(window->window, "leave-notify-event", G_CALLBACK(on_pointer_crossing), window);
  g_signal_connect(window->window, "button-press-event", G_CALLBACK(on_pointer_button), window);
  g_signal_connect(window->window, "button-release-event", G_CALLBACK(on_pointer_button), window);
  g_signal_connect(window->window, "scroll-event", G_CALLBACK(on_pointer_scroll), window);
  g_signal_connect(window->window, "drag-data-received", G_CALLBACK(on_drag_data_received), window);
  g_signal_connect(window->window, "focus-in-event", G_CALLBACK(on_focus_in), window);
  g_signal_connect(window->window, "focus-out-event", G_CALLBACK(on_focus_out), window);
  g_signal_connect(window->window, "configure-event", G_CALLBACK(on_window_configure), window);
  g_signal_connect(window->window, "map-event", G_CALLBACK(on_window_map), window);
  g_signal_connect(window->window, "unmap-event", G_CALLBACK(on_window_unmap), window);
  g_signal_connect(window->window, "key-press-event", G_CALLBACK(on_key_press), window);
  g_signal_connect(window->window, "key-release-event", G_CALLBACK(on_key_release), window);
  g_signal_connect(window->window, "realize", G_CALLBACK(on_linux_pointer_passthrough_realize), window);
  g_signal_connect(window->window, "destroy", G_CALLBACK(on_window_destroy), window);
  g_signal_connect(window->window, "delete-event", G_CALLBACK(on_window_delete), window);
  g_signal_connect(window->im_context, "commit", G_CALLBACK(on_ime_commit), window);
  g_signal_connect(window->im_context, "preedit-changed", G_CALLBACK(on_ime_preedit_changed), window);

  gtk_widget_realize(window->window);
  if (window->anchored_popup) {
    wox_linux_position_popup(window->window, popup, popup.parent->accessory_inset);
  }
  gtk_widget_realize(window->gl_area);
  if (window->overlay_gl_area != NULL) {
    gtk_widget_realize(window->overlay_gl_area);
  }
  apply_linux_background_effect(window);
  trace_linux_window_environment(window);
  trace_linux_window_geometry(window, "window_created");
  apply_wayland_app_id(window);
  gtk_im_context_set_client_window(window->im_context, gtk_widget_get_window(window->window));
  if (!window->renderer.ready || (!window->single_overlay_surface && !window->overlay_renderer.ready)) {
    gtk_widget_destroy(window->window);
    free(window);
    return NULL;
  }
  window->context = context;
  linux_windows = g_list_prepend(linux_windows, window);
  g_atomic_int_inc(&wox_linux_window_count);
  return window;
}

typedef struct {
  WoxLinuxWindow *window;
  uint64_t epoch;
  int32_t result;
} WoxWindowCall;

static void content_top_inset_main(void *data) {
  WoxWindowCall *call = data;
  call->result = call->window->accessory_inset;
}

int32_t wox_linux_window_content_top_inset(WoxLinuxWindow *window) {
  WoxWindowCall call = {.window = window};
  return run_on_main_sync(content_top_inset_main, &call) ? call.result : 0;
}

static void show_main(void *data) {
  WoxWindowCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  if (window->active) {
    // Starting a new focus epoch is not a real focus loss.
    window->active = false;
  }
  window->epoch++;
  call->epoch = window->epoch;
  window->visible = true;
  if (window->accessory_parent != NULL) {
    WoxLinuxWindow *owner = window->accessory_parent;
    if (window->accessory_embedded) {
      remember_accessory_owner_position(owner);
      place_window(owner);
      apply_linux_background_effect(owner);
      request_host_render(window);
      if (owner->visible) {
        present_linux_window_now(owner);
      }
    } else if (owner->visible && owner->window != NULL && gtk_widget_get_mapped(owner->window)) {
      sync_detached_top_accessory(owner);
    }
    return;
  }
  trace_linux_window_geometry(window, "show_begin");
  wox_linux_desktop_remember_focus(window->window);
  int target_width = (int)ceilf(window->preferred_width);
  int target_height = (int)ceilf(window->preferred_height);
  // Place before sizing so any attached top accessory updates accessory_inset
  // before the hidden toplevel is sized and mapped.
  place_window(window);
  apply_linux_window_size(window, target_width, target_height);
  if (window->top_accessory != NULL && window->top_accessory->visible && window->accessory_inset > 0) {
    request_host_render(window->top_accessory);
  }
  request_host_render(window);
  gtk_widget_show_all(window->window);
  apply_linux_background_effect(window);
  apply_linux_pointer_passthrough(window);
  apply_utility_taskbar_hints(window);
  apply_wayland_app_id(window);
  GdkWindow *mapped_window = gtk_widget_get_window(window->window);
  int total_height = target_height + window->accessory_inset;
  bool mapped_size_matches = mapped_window != NULL &&
                             gtk_widget_get_allocated_width(window->window) == target_width &&
                             gtk_widget_get_allocated_height(window->window) == total_height &&
                             gdk_window_get_width(mapped_window) == target_width &&
                             gdk_window_get_height(mapped_window) == total_height;
  // Avoid re-issuing zwlr_layer_surface_v1_set_size after map when the
  // compositor already granted the requested dimensions.
  if (!window->layer_shell_enabled || !mapped_size_matches) {
    apply_linux_window_size(window, target_width, target_height);
    place_window(window);
  }
  present_linux_window_now(window);
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  if (gdk_window != NULL) {
    gdk_window_raise(gdk_window);
    if (!window->nonactivating) {
      gdk_window_focus(gdk_window, GDK_CURRENT_TIME);
    }
  }
  if (!window->nonactivating) {
    wox_linux_desktop_activate(window->window);
    gtk_window_present(GTK_WINDOW(window->window));
    gtk_widget_grab_focus(window->gl_area);
  }
  apply_utility_taskbar_hints(window);
  if (window->top_accessory != NULL && !window->top_accessory->accessory_embedded) {
    sync_detached_top_accessory(window);
  }
  raise_linux_topmost_windows(window);
  trace_linux_window_geometry(window, "show_end");
}

uint64_t wox_linux_window_show(WoxLinuxWindow *window) {
  if (window == NULL) {
    return 0;
  }
  WoxWindowCall call = {.window = window};
  if (!run_on_main_sync(show_main, &call) || call.result != 0) {
    return 0;
  }
  return call.epoch;
}

static void hide_main(void *data) {
  WoxWindowCall *call = data;
  if (call->window->closed) {
    call->result = -1;
    return;
  }
  hide_native(call->window, true);
}

int32_t wox_linux_window_hide(WoxLinuxWindow *window) {
  if (window == NULL) {
    return -1;
  }
  WoxWindowCall call = {.window = window};
  return run_on_main_sync(hide_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  float x;
  float y;
  float width;
  float height;
  bool fullscreen;
  int32_t result;
} WoxBoundsCall;

// Called on GTK's owning thread. Layer-shell sessions keep the accessory on its
// own wl_surface so animations do not stall launcher commits; GNOME Wayland and
// X11 embed the GL area inside the owner toplevel.
int32_t wox_linux_window_set_top_accessory(WoxLinuxWindow *child, WoxLinuxWindow *owner, float height) {
  if (!is_main_thread() || child == NULL || child->closed) return -1;
  if (owner == NULL) {
    detach_top_accessory(child);
    return 0;
  }
  if (owner->closed || owner == child || !child->nonactivating || height <= 0 ||
      child->top_accessory != NULL || owner->accessory_parent != NULL ||
      (owner->top_accessory != NULL && owner->top_accessory != child) ||
      (child->accessory_parent != NULL && child->accessory_parent != owner)) return -1;
  child->accessory_requested_height = height;
  if (child->accessory_parent == NULL) {
    if (child->visible) return -1;
    owner->top_accessory = child;
    child->accessory_parent = owner;
    child->accessory_embedded = !linux_top_accessory_uses_separate_surface(owner->layer_shell_enabled, child->layer_shell_enabled);
    if (child->accessory_embedded) {
      child->preferred_height = height;
      GtkWidget *area = child->gl_area;
      g_object_ref(area);
      gtk_widget_hide(area);
      gtk_container_remove(GTK_CONTAINER(child->overlay), area);
      gtk_widget_set_no_show_all(area, TRUE);
      gtk_widget_set_vexpand(area, FALSE);
      gtk_box_pack_start(GTK_BOX(owner->content_box), area, FALSE, TRUE, 0);
      g_object_unref(area);
    } else {
      child->preferred_width = owner->preferred_width;
      child->preferred_height = height;
      apply_layer_shell_stack(child);
    }
  } else if (child->accessory_embedded) {
    child->preferred_height = height;
  }
  if (child->visible) {
    if (child->accessory_embedded) {
      remember_accessory_owner_position(owner);
      place_window(owner);
      apply_linux_background_effect(owner);
    } else if (owner->visible && owner->window != NULL && gtk_widget_get_mapped(owner->window)) {
      sync_detached_top_accessory(owner);
    }
  }
  return 0;
}

static void set_bounds_main(void *data) {
  WoxBoundsCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  trace_linux_render("event=set_bounds_begin epoch=%llu requested=%.0f,%.0f %.0fx%.0f", (unsigned long long)window->epoch, call->x, call->y, call->width, call->height);
  trace_linux_window_geometry(window, "set_bounds_before");
  // A layer-shell drag owns the live position. Go resizes still apply, but
  // writing the pre-drag origin would fight the pointer and flicker.
  if (!window->layer_move_active) {
    window->preferred_x = call->x;
    window->preferred_y = call->y;
  }
  window->preferred_width = call->width;
  window->preferred_height = call->height;
  window->has_preferred_position = true;
  int width = (int)ceilf(call->width);
  int height = (int)ceilf(call->height);
  if (call->fullscreen || window->fullscreen_requested) {
    GdkRectangle bounds = {(int)call->x, (int)call->y, width, height};
    bool requested = call->fullscreen && wox_linux_desktop_fullscreen(window->window, &bounds);
    if (window->fullscreen_requested && !requested) {
      gtk_window_unfullscreen(GTK_WINDOW(window->window));
    }
    window->fullscreen_requested = requested;
  }
  apply_linux_window_size(window, width, height);
  if (!window->layer_move_active) {
    place_window(window);
  }
  apply_linux_pointer_passthrough(window);
  if (window->visible && !window->layer_move_active) {
    present_linux_window_now(window);
  }
  woxGoLinuxBoundsChanged(window->context);
  trace_linux_window_geometry(window, "set_bounds_after");
}

int32_t wox_linux_window_set_bounds(WoxLinuxWindow *window, float x, float y, float width, float height, int32_t fullscreen) {
  if (window == NULL || width <= 0.0f || height <= 0.0f) {
    return -1;
  }
  WoxBoundsCall call = {.window = window, .x = x, .y = y, .width = width, .height = height, .fullscreen = fullscreen != 0};
  return run_on_main_sync(set_bounds_main, &call) ? call.result : -1;
}

static void get_bounds_main(void *data) {
  WoxBoundsCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  // Embedded accessories do not map their own toplevel. Read their actual
  // widget allocation in the same coordinate space as the owner's content.
  if (window->accessory_parent != NULL && window->accessory_embedded) {
    WoxLinuxWindow *owner = window->accessory_parent;
    WoxBoundsCall parent = {.window = owner};
    get_bounds_main(&parent);
    int dx = 0, dy = 0;
    gtk_widget_translate_coordinates(window->gl_area, owner->window, 0, 0, &dx, &dy);
    call->x = parent.x + dx;
    call->y = parent.y - owner->accessory_inset + dy;
    call->width = gtk_widget_get_allocated_width(window->gl_area);
    call->height = owner->accessory_inset > 0 ? gtk_widget_get_allocated_height(window->gl_area) : 0;
    return;
  }
  int x = 0;
  int y = 0;
  int width = 0;
  int height = 0;
  if (window->layer_shell_enabled && window->has_preferred_position) {
    // Wayland does not expose global top-level coordinates. Preserve the logical position
    // used for layer-shell margins so a resize does not move the launcher to the origin.
    x = (int)window->preferred_x;
    y = (int)window->preferred_y;
  } else {
    gtk_window_get_position(GTK_WINDOW(window->window), &x, &y);
    y += window->accessory_inset;
  }
  gtk_window_get_size(GTK_WINDOW(window->window), &width, &height);
  int content_height = height - window->accessory_inset;
  // Before GTK applies the resized window height after accessory_inset is set,
  // gtk_window_get_size can still report the pre-accessory height, yielding a negative delta.
  if (content_height <= 0 && window->preferred_height > 0.0f) {
    content_height = (int)ceilf(window->preferred_height);
  }
  if (content_height < 0) {
    content_height = 0;
  }
  call->x = (float)x;
  call->y = (float)y;
  call->width = (float)width;
  call->height = (float)content_height;
}

int32_t wox_linux_window_get_bounds(WoxLinuxWindow *window, float *x, float *y, float *width, float *height) {
  if (window == NULL || x == NULL || y == NULL || width == NULL || height == NULL) {
    return -1;
  }
  WoxBoundsCall call = {.window = window};
  if (!run_on_main_sync(get_bounds_main, &call) || call.result != 0) {
    return -1;
  }
  *x = call.x;
  *y = call.y;
  *width = call.width;
  *height = call.height;
  return 0;
}

typedef struct {
  WoxLinuxWindow *window;
  const char *path;
  int32_t result;
} WoxCaptureCall;

static void capture_png_main(void *data) {
  WoxCaptureCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed || !window->visible) {
    call->result = -1;
    return;
  }
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  int width = gtk_widget_get_allocated_width(window->window);
  int height = gtk_widget_get_allocated_height(window->window) - window->accessory_inset;
  if (gdk_window == NULL || width <= 0 || height <= 0) {
    call->result = -1;
    return;
  }
  GdkPixbuf *pixels = gdk_pixbuf_get_from_window(gdk_window, 0, window->accessory_inset, width, height);
  if (pixels == NULL) {
    call->result = -1;
    return;
  }
  GError *error = NULL;
  if (!gdk_pixbuf_save(pixels, call->path, "png", &error, NULL)) {
    if (error != NULL) {
      g_error_free(error);
    }
    call->result = -1;
  }
  g_object_unref(pixels);
}

int32_t wox_linux_window_capture_png(WoxLinuxWindow *window, const char *path) {
  if (window == NULL || path == NULL || path[0] == '\0') {
    return -1;
  }
  WoxCaptureCall call = {.window = window, .path = path};
  return run_on_main_sync(capture_png_main, &call) ? call.result : -1;
}

typedef struct {
  const char *path;
  float x;
  float y;
  float width;
  float height;
  int32_t result;
} WoxDesktopCaptureCall;

// capture_desktop_png_main captures the X11 root window; Wayland requires a portal-owned flow.
static void capture_desktop_png_main(void *data) {
  WoxDesktopCaptureCall *call = data;
#ifdef GDK_WINDOWING_X11
  GdkDisplay *display = gdk_display_get_default();
  if (display == NULL || !GDK_IS_X11_DISPLAY(display)) {
    call->result = -2;
    return;
  }
  Display *xdisplay = GDK_DISPLAY_XDISPLAY(display);
  Window xroot = DefaultRootWindow(xdisplay);
  XWindowAttributes attributes;
  if (!XGetWindowAttributes(xdisplay, xroot, &attributes) || attributes.width <= 0 || attributes.height <= 0) {
    call->result = -1;
    return;
  }
  GdkWindow *root = gdk_x11_window_lookup_for_display(display, xroot);
  bool owns_root = false;
  if (root == NULL) {
    root = gdk_x11_window_foreign_new_for_display(display, xroot);
    owns_root = root != NULL;
  }
  if (root == NULL) {
    call->result = -1;
    return;
  }
  int width = gdk_window_get_width(root);
  int height = gdk_window_get_height(root);
  if (width <= 0 || height <= 0) {
    if (owns_root) {
      g_object_unref(root);
    }
    call->result = -1;
    return;
  }
  GdkPixbuf *pixels = gdk_pixbuf_get_from_window(root, 0, 0, width, height);
  if (owns_root) {
    g_object_unref(root);
  }
  if (pixels == NULL) {
    call->result = -1;
    return;
  }
  GError *error = NULL;
  if (!gdk_pixbuf_save(pixels, call->path, "png", &error, NULL)) {
    if (error != NULL) {
      g_error_free(error);
    }
    call->result = -1;
  } else {
    call->x = 0.0f;
    call->y = 0.0f;
    call->width = (float)width;
    call->height = (float)height;
  }
  g_object_unref(pixels);
#else
  call->result = -2;
#endif
}

int32_t wox_linux_capture_desktop_png(const char *path, float *x, float *y, float *width, float *height) {
  if (path == NULL || path[0] == '\0' || x == NULL || y == NULL || width == NULL || height == NULL) {
    return -1;
  }
  WoxDesktopCaptureCall call = {.path = path};
  if (!run_on_main_sync(capture_desktop_png_main, &call) || call.result != 0) {
    return call.result != 0 ? call.result : -1;
  }
  *x = call.x;
  *y = call.y;
  *width = call.width;
  *height = call.height;
  return 0;
}

static void center_main(void *data) {
  WoxBoundsCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  GdkDisplay *display = gtk_widget_get_display(window->window);
  GdkMonitor *monitor = NULL;
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  if (display != NULL && gdk_window != NULL) {
    monitor = gdk_display_get_monitor_at_window(display, gdk_window);
  }
  if (monitor == NULL && display != NULL && window->has_preferred_position) {
    monitor = gdk_display_get_monitor_at_point(display, (int)window->preferred_x, (int)window->preferred_y);
  }
  if (monitor == NULL && display != NULL) {
    monitor = gdk_display_get_primary_monitor(display);
  }
  GdkRectangle workarea = {0, 0, (int)call->width, (int)call->height};
  if (monitor != NULL) {
    gdk_monitor_get_workarea(monitor, &workarea);
  }
  float width = fminf(call->width, (float)workarea.width);
  float height = fminf(call->height, (float)workarea.height);
  window->preferred_width = width;
  window->preferred_height = height;
  window->preferred_x = workarea.x + (workarea.width - width) * 0.5f;
  window->preferred_y = workarea.y + (workarea.height - height) * 0.5f;
  window->has_preferred_position = true;
  apply_linux_window_size(window, (int)ceilf(width), (int)ceilf(height));
  place_window(window);
  if (window->visible) {
    present_linux_window_now(window);
  }
}

int32_t wox_linux_window_center(WoxLinuxWindow *window, float width, float height) {
  if (window == NULL || width <= 0.0f || height <= 0.0f) {
    return -1;
  }
  WoxBoundsCall call = {.window = window, .width = width, .height = height};
  return run_on_main_sync(center_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  int32_t result;
} WoxDragCall;

static void start_dragging_main(void *data) {
  WoxDragCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  // Layer-shell launchers are not xdg_toplevels. GDK's begin_move_drag returns
  // immediately on those surfaces, which is why query/toolbar drags appear dead
  // while application windows such as Notes still move.
  if (window->layer_shell_enabled) {
    start_layer_shell_move(window);
    return;
  }
  if (window->active) {
    wox_linux_desktop_begin_move(window->window, finish_focus_loss, window);
  }
  gtk_window_begin_move_drag(GTK_WINDOW(window->window), GDK_BUTTON_PRIMARY, (int)round(window->pointer_root_x), (int)round(window->pointer_root_y), window->pointer_time);
}

int32_t wox_linux_window_start_dragging(WoxLinuxWindow *window) {
  if (window == NULL) {
    return -1;
  }
  WoxDragCall call = {.window = window};
  return run_on_main_sync(start_dragging_main, &call) ? call.result : -1;
}

static void minimize_main(void *data) {
  WoxDragCall *call = data;
  if (call->window->closed) {
    call->result = -1;
    return;
  }
  gtk_window_iconify(GTK_WINDOW(call->window->window));
}

int32_t wox_linux_window_minimize(WoxLinuxWindow *window) {
  if (window == NULL) {
    return -1;
  }
  WoxDragCall call = {.window = window};
  return run_on_main_sync(minimize_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  bool enabled;
  int32_t result;
} WoxBoolCall;

static void set_hide_on_blur_main(void *data) {
  WoxBoolCall *call = data;
  if (call->window->closed) {
    call->result = -1;
    return;
  }
  call->window->hide_on_blur = call->enabled;
}

int32_t wox_linux_window_set_hide_on_blur(WoxLinuxWindow *window, int32_t enabled) {
  if (window == NULL) {
    return -1;
  }
  WoxBoolCall call = {.window = window, .enabled = enabled != 0};
  return run_on_main_sync(set_hide_on_blur_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  bool enabled;
  bool background_blur;
  float radius;
  int32_t result;
} WoxChromeCall;

static void set_window_chrome_main(void *data) {
  WoxChromeCall *call = data;
  if (call->window->closed) {
    call->result = -1;
    return;
  }
  call->window->custom_window_chrome = call->enabled;
  call->window->background_blur_disabled = call->window->transparent || !call->background_blur;
  call->window->corner_radius = linux_custom_chrome_corner_radius(call->enabled, call->radius);
  apply_linux_background_effect(call->window);
  if (call->window->gl_area != NULL) {
    request_host_render(call->window);
  }
}

int32_t wox_linux_window_set_window_chrome(WoxLinuxWindow *window, int32_t custom, float radius, int32_t background_blur) {
  if (window == NULL) {
    return -1;
  }
  WoxChromeCall call = {.window = window, .enabled = custom != 0, .radius = radius, .background_blur = background_blur != 0};
  return run_on_main_sync(set_window_chrome_main, &call) ? call.result : -1;
}

static void set_topmost_main(void *data) {
  WoxBoolCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed || window->window == NULL) {
    call->result = -1;
    return;
  }
  window->topmost = call->enabled;
  if (window->layer_shell_enabled) {
    apply_layer_shell_stack(window);
    return;
  }
  if (window->desktop_window) {
    gtk_window_set_keep_below(GTK_WINDOW(window->window), !window->topmost);
    gtk_window_set_keep_above(GTK_WINDOW(window->window), window->topmost);
  } else {
    gtk_window_set_keep_above(GTK_WINDOW(window->window), window->topmost || !window->application_window);
  }
  if (!window->topmost) {
    if (window->desktop_window) {
      GdkWindow *gdk_window = gtk_widget_get_window(window->window);
      if (gdk_window != NULL) {
        gdk_window_lower(gdk_window);
      }
    }
    return;
  }
  GdkWindow *gdk_window = gtk_widget_get_window(window->window);
  if (gdk_window != NULL) {
    gdk_window_raise(gdk_window);
  }
}

int32_t wox_linux_window_set_topmost(WoxLinuxWindow *window, int32_t enabled) {
  if (window == NULL) {
    return -1;
  }
  WoxBoolCall call = {.window = window, .enabled = enabled != 0};
  return run_on_main_sync(set_topmost_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  float width;
  float height;
  int32_t result;
} WoxMinSizeCall;

static void set_min_size_main(void *data) {
  WoxMinSizeCall *call = data;
  if (call->window->closed || call->window->window == NULL) {
    call->result = -1;
    return;
  }
  call->window->min_width = call->width;
  call->window->min_height = call->height;
  apply_window_geometry_hints(call->window);
}

int32_t wox_linux_window_set_min_size(WoxLinuxWindow *window, float width, float height) {
  if (window == NULL) {
    return -1;
  }
  WoxMinSizeCall call = {.window = window, .width = width, .height = height};
  return run_on_main_sync(set_min_size_main, &call) ? call.result : -1;
}

// Window icons own their pixel copy independently of clipboard publication.
static void free_pixbuf_pixels(guchar *pixels, gpointer data) {
  (void)data;
  g_free(pixels);
}

typedef struct {
  WoxLinuxWindow *window;
  const uint8_t *pixels;
  int width;
  int height;
  int row_stride;
  int32_t result;
} WoxWindowIconCall;

static void set_icon_main(void *data) {
  WoxWindowIconCall *call = data;
  if (call->window->closed || call->window->window == NULL || call->pixels == NULL || call->width <= 0 || call->height <= 0 || call->row_stride < call->width * 4) {
    call->result = -1;
    return;
  }
  size_t byte_count = (size_t)call->row_stride * (size_t)call->height;
  guchar *copy = g_malloc(byte_count);
  if (copy == NULL) {
    call->result = -1;
    return;
  }
  memcpy(copy, call->pixels, byte_count);
  GdkPixbuf *pixbuf = gdk_pixbuf_new_from_data(
      copy,
      GDK_COLORSPACE_RGB,
      TRUE,
      8,
      call->width,
      call->height,
      call->row_stride,
      free_pixbuf_pixels,
      NULL);
  if (pixbuf == NULL) {
    g_free(copy);
    call->result = -1;
    return;
  }
  gtk_window_set_icon(GTK_WINDOW(call->window->window), pixbuf);
  g_object_unref(pixbuf);
}

int32_t wox_linux_window_set_icon(WoxLinuxWindow *window, const uint8_t *pixels, int32_t width, int32_t height, int32_t row_stride) {
  if (window == NULL) {
    return -1;
  }
  WoxWindowIconCall call = {.window = window, .pixels = pixels, .width = width, .height = height, .row_stride = row_stride};
  return run_on_main_sync(set_icon_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  bool directory;
  const char *filter;
  char *path;
  int32_t result;
} WoxFileDialogCall;

static void pick_file_main(void *data) {
  WoxFileDialogCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }

  GtkFileChooserAction action = call->directory ? GTK_FILE_CHOOSER_ACTION_SELECT_FOLDER : GTK_FILE_CHOOSER_ACTION_OPEN;
  GtkFileChooserNative *dialog = gtk_file_chooser_native_new(
      call->directory ? "Select Folder" : "Select File",
      GTK_WINDOW(window->window),
      action,
      "_Open",
      "_Cancel");
  if (dialog == NULL) {
    call->result = -1;
    return;
  }
  gtk_native_dialog_set_modal(GTK_NATIVE_DIALOG(dialog), TRUE);
  if (!call->directory && call->filter != NULL && call->filter[0] != '\0') {
    GtkFileFilter *filter = gtk_file_filter_new();
    gtk_file_filter_set_name(filter, call->filter);
    gchar **patterns = g_strsplit(call->filter, ";", -1);
    for (gchar **pattern = patterns; *pattern != NULL; pattern++) {
      if (**pattern != '\0') gtk_file_filter_add_pattern(filter, *pattern);
    }
    g_strfreev(patterns);
    gtk_file_chooser_add_filter(GTK_FILE_CHOOSER(dialog), filter);
  }

  // Keep the transient picker inside the Wox focus domain while GTK runs its nested dialog loop.
  window->native_dialog_active = true;
  gint response = gtk_native_dialog_run(GTK_NATIVE_DIALOG(dialog));
  window->native_dialog_active = false;
  if (response == GTK_RESPONSE_ACCEPT) {
    call->path = gtk_file_chooser_get_filename(GTK_FILE_CHOOSER(dialog));
    if (call->path == NULL) {
      call->result = -1;
    }
  } else {
    call->result = 1;
  }
  g_object_unref(dialog);

  if (!window->closed && window->visible) {
    gtk_window_present(GTK_WINDOW(window->window));
    gtk_widget_grab_focus(window->gl_area);
  }
}

int32_t wox_linux_window_pick_file(WoxLinuxWindow *window, int32_t directory, const char *filter, char **path) {
  if (window == NULL || path == NULL) {
    return -1;
  }
  WoxFileDialogCall call = {.window = window, .directory = directory != 0, .filter = filter};
  if (!run_on_main_sync(pick_file_main, &call)) {
    return -1;
  }
  *path = call.path;
  return call.result;
}

typedef struct {
  WoxLinuxWindow *window;
  const char *url;
  const char *html;
  const char *inject_css;
  const char *user_agent;
  const char *cache_key;
  float x;
  float y;
  float width;
  float height;
  float corner_radius;
  bool cache_disabled;
  int32_t result;
} WoxWebViewCall;

static void show_webview_main(void *data) {
  WoxWebViewCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  if (!ensure_webkit()) {
    call->result = -2;
    return;
  }
  bool use_cache = !call->cache_disabled && call->cache_key[0] != '\0';
  char *content_key = g_strconcat(call->html[0] != '\0' ? "html|" : "url|", call->html[0] != '\0' ? call->html : call->url, NULL);
  char *signature = g_strconcat(call->inject_css, "\nuser-agent|", call->user_agent, NULL);
  GtkWidget *web_view = NULL;
  bool should_load = true;
  if (use_cache) {
    const char *cached_signature = g_hash_table_lookup(window->web_view_signatures, call->cache_key);
    if (g_strcmp0(cached_signature, signature) == 0) {
      web_view = g_hash_table_lookup(window->web_view_cache, call->cache_key);
      should_load = g_strcmp0(g_hash_table_lookup(window->web_view_content_keys, call->cache_key), content_key) != 0;
    } else {
      GtkWidget *stale = g_hash_table_lookup(window->web_view_cache, call->cache_key);
      if (stale != NULL && stale == window->active_web_view) {
        clear_active_web_view(window, true);
      }
      g_hash_table_remove(window->web_view_cache, call->cache_key);
      g_hash_table_remove(window->web_view_signatures, call->cache_key);
      g_hash_table_remove(window->web_view_content_keys, call->cache_key);
    }
    if (web_view == NULL) {
      web_view = create_web_view(window, call->inject_css, call->user_agent);
      if (web_view == NULL) {
        g_free(content_key);
        g_free(signature);
        call->result = -1;
        return;
      }
      g_hash_table_replace(window->web_view_cache, g_strdup(call->cache_key), web_view);
      g_hash_table_replace(window->web_view_signatures, g_strdup(call->cache_key), g_strdup(signature));
    }
    g_hash_table_replace(window->web_view_content_keys, g_strdup(call->cache_key), g_strdup(content_key));
  } else if (window->active_web_view_transient && g_strcmp0(window->active_web_view_signature, signature) == 0 && g_strcmp0(window->active_web_view_content_key, content_key) == 0) {
    web_view = window->active_web_view;
    should_load = false;
  } else {
    web_view = create_web_view(window, call->inject_css, call->user_agent);
    if (web_view == NULL) {
      g_free(content_key);
      g_free(signature);
      call->result = -1;
      return;
    }
  }

  if (web_view != window->active_web_view) {
    clear_active_web_view(window, true);
    window->active_web_view = web_view;
    window->active_web_view_transient = !use_cache;
    window->active_web_view_key = g_strdup(call->cache_key);
    window->active_web_view_signature = g_strdup(signature);
    window->active_web_view_content_key = g_strdup(content_key);
  }
  // Keep one clipping window across page swaps. Cache ownership and focus
  // stay with the actual WebKit widget, which is detached when hidden.
  if (window->single_overlay_surface && window->web_view_host == NULL) {
    window->web_view_host = wox_linux_desktop_create_webview_host();
    g_signal_connect(window->web_view_host, "realize", G_CALLBACK(on_web_view_realize), window);
    g_signal_connect(window->web_view_host, "size-allocate", G_CALLBACK(on_web_view_size_allocate), window);
    gtk_overlay_add_overlay(GTK_OVERLAY(window->overlay), window->web_view_host);
  }
  GtkWidget *surface = window->web_view_host != NULL ? window->web_view_host : web_view;
  if (gtk_widget_get_parent(web_view) == NULL) {
    if (window->web_view_host != NULL) {
      gtk_container_add(GTK_CONTAINER(window->web_view_host), web_view);
    } else {
      gtk_overlay_add_overlay(GTK_OVERLAY(window->overlay), web_view);
      gtk_overlay_set_overlay_pass_through(GTK_OVERLAY(window->overlay), web_view, FALSE);
    }
  }
  if (window->overlay_gl_area != NULL) {
    gtk_overlay_reorder_overlay(GTK_OVERLAY(window->overlay), window->overlay_gl_area, -1);
  }
  gtk_widget_set_margin_start(surface, (int)floorf(call->x));
  gtk_widget_set_margin_top(surface, (int)floorf(call->y));
  gtk_widget_set_size_request(surface, (int)ceilf(call->width), (int)ceilf(call->height));
  store_web_view_corner_radius(surface, fmaxf(0.0f, fminf(call->corner_radius, fminf(call->width, call->height) * 0.5f)));
  apply_web_view_shape(window, surface);
  gtk_widget_show(web_view);
  if (window->web_view_host != NULL) gtk_widget_show(window->web_view_host);

  if (should_load) {
    if (call->html[0] != '\0') {
      wox_webkit.load_html(web_view, call->html, NULL);
    } else {
      wox_webkit.load_uri(web_view, call->url);
    }
  }
  inject_linux_webview_action_hotkey(window);
  g_free(content_key);
  g_free(signature);
}

int32_t wox_linux_window_show_webview(WoxLinuxWindow *window, const char *url, const char *html, const char *inject_css, const char *user_agent, int32_t cache_disabled, const char *cache_key, float x, float y, float width, float height, float corner_radius) {
  if (window == NULL || url == NULL || html == NULL || inject_css == NULL || user_agent == NULL || cache_key == NULL || width <= 0.0f || height <= 0.0f) {
    return -1;
  }
  WoxWebViewCall call = {
      .window = window,
      .url = url,
      .html = html,
      .inject_css = inject_css,
      .user_agent = user_agent,
      .cache_key = cache_key,
      .x = x,
      .y = y,
      .width = width,
      .height = height,
      .corner_radius = corner_radius,
      .cache_disabled = cache_disabled != 0,
  };
  return run_on_main_sync(show_webview_main, &call) ? call.result : -1;
}

static void hide_webview_main(void *data) {
  WoxWindowCall *call = data;
  if (call->window->closed) {
    call->result = -1;
    return;
  }
  clear_active_web_view(call->window, true);
}

int32_t wox_linux_window_hide_webview(WoxLinuxWindow *window) {
  if (window == NULL) {
    return -1;
  }
  WoxWindowCall call = {.window = window};
  return run_on_main_sync(hide_webview_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  float x;
  float y;
  float width;
  float height;
  int32_t result;
} WoxOverlayOcclusionCall;

// The launcher reports floating Wox panels in logical client coordinates. Keep
// the WebView child window clipped under them on single-surface backends.
static void set_overlay_occlusion_main(void *data) {
  WoxOverlayOcclusionCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  if (!window->single_overlay_surface) return;

  // Round the two edges independently so fractional placement never leaves
  // an uncovered strip along the bottom or right side of the panel.
  GdkRectangle cut = {0};
  if (call->width > 0 && call->height > 0) {
    cut.x = (int)floorf(call->x);
    cut.y = (int)floorf(call->y);
    cut.width = (int)ceilf(call->x + call->width) - cut.x;
    cut.height = (int)ceilf(call->y + call->height) - cut.y;
  }
  window->overlay_occlusion = cut;
  if (window->active_web_view != NULL && window->web_view_host != NULL) {
    apply_web_view_shape(window, window->web_view_host);
    gtk_widget_queue_draw(window->gl_area);
  }
}

int32_t wox_linux_window_set_overlay_occlusion(WoxLinuxWindow *window, float x, float y, float width, float height) {
  if (window == NULL) {
    return -1;
  }
  WoxOverlayOcclusionCall call = {.window = window, .x = x, .y = y, .width = width, .height = height};
  return run_on_main_sync(set_overlay_occlusion_main, &call) ? call.result : -1;
}

static void reset_webview_main(void *data) {
  WoxWindowCall *call = data;
  if (call->window->closed) {
    call->result = -1;
    return;
  }
  clear_active_web_view(call->window, true);
  g_hash_table_remove_all(call->window->web_view_cache);
  g_hash_table_remove_all(call->window->web_view_signatures);
  g_hash_table_remove_all(call->window->web_view_content_keys);
}

int32_t wox_linux_window_reset_webview(WoxLinuxWindow *window) {
  if (window == NULL) {
    return -1;
  }
  WoxWindowCall call = {.window = window};
  return run_on_main_sync(reset_webview_main, &call) ? call.result : -1;
}

// Release only an inactive cache entry; another page may now own the preview surface.
static void evict_webview_main(void *data) {
  WoxWebViewCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  GtkWidget *web_view = g_hash_table_lookup(window->web_view_cache, call->cache_key);
  if (web_view != NULL && web_view == window->active_web_view) {
    call->result = -1;
    return;
  }
  if (web_view != NULL) {
    gtk_widget_destroy(web_view);
  }
  g_hash_table_remove(window->web_view_cache, call->cache_key);
  g_hash_table_remove(window->web_view_signatures, call->cache_key);
  g_hash_table_remove(window->web_view_content_keys, call->cache_key);
}

int32_t wox_linux_window_evict_webview(WoxLinuxWindow *window, const char *cache_key) {
  if (window == NULL || cache_key == NULL) {
    return -1;
  }
  WoxWebViewCall call = {.window = window, .cache_key = cache_key};
  return run_on_main_sync(evict_webview_main, &call) ? call.result : -1;
}

static void focus_webview_main(void *data) {
  WoxWindowCall *call = data;
  if (call->window->closed || call->window->active_web_view == NULL) {
    call->result = -1;
    return;
  }
  gtk_widget_grab_focus(call->window->active_web_view);
  inject_linux_webview_action_hotkey(call->window);
}

int32_t wox_linux_window_focus_webview(WoxLinuxWindow *window) {
  if (window == NULL) {
    return -1;
  }
  WoxWindowCall call = {.window = window};
  return run_on_main_sync(focus_webview_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  const char *js;
  const char *key;
  uint8_t modifiers;
  int32_t result;
} WoxWebViewActionHotkeyCall;

static void set_webview_action_hotkey_main(void *data) {
  WoxWebViewActionHotkeyCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  g_free(window->action_hotkey_js);
  window->action_hotkey_js = g_strdup(call->js != NULL ? call->js : "");
  g_strlcpy(window->action_hotkey_key, call->key != NULL ? call->key : "", sizeof(window->action_hotkey_key));
  window->action_hotkey_modifiers = call->modifiers;
  inject_linux_webview_action_hotkey(window);
}

int32_t wox_linux_window_set_webview_action_hotkey(WoxLinuxWindow *window, const char *js, const char *key, uint8_t modifiers) {
  if (window == NULL) {
    return -1;
  }
  WoxWebViewActionHotkeyCall call = {.window = window, .js = js, .key = key, .modifiers = modifiers};
  return run_on_main_sync(set_webview_action_hotkey_main, &call) ? call.result : -1;
}

int32_t wox_linux_window_forward_embedded_surface_pointer(WoxLinuxWindow *window, uint8_t kind, float x, float y) {
  if (window == NULL || window->closed || window->active_web_view == NULL || window->dispatching_pointer_event == NULL) {
    return -1;
  }
  window->pointer_over_web_view = kind != WOX_POINTER_LEAVE;
  if (kind == WOX_POINTER_LEAVE) {
    GdkWindow *target = gtk_widget_get_window(window->active_web_view);
    if (target != NULL) {
      // The widget host can synthesize a leave from a motion event at the surface edge.
      GdkEvent *leave = gdk_event_new(GDK_LEAVE_NOTIFY);
      leave->crossing.window = g_object_ref(target);
      leave->crossing.send_event = TRUE;
      leave->crossing.time = gdk_event_get_time(window->dispatching_pointer_event);
      // Wayland may report the last in-bounds position on leave; WebKit uses
      // the coordinates for hit testing, so force them outside the view.
      leave->crossing.x = -1;
      leave->crossing.y = y;
      gdk_event_get_root_coords(window->dispatching_pointer_event, &leave->crossing.x_root, &leave->crossing.y_root);
      GdkModifierType state = 0;
      gdk_event_get_state(window->dispatching_pointer_event, &state);
      leave->crossing.state = state;
      leave->crossing.mode = GDK_CROSSING_NORMAL;
      leave->crossing.detail = GDK_NOTIFY_NONLINEAR;
      gdk_event_set_device(leave, gdk_event_get_device(window->dispatching_pointer_event));
      window->forwarding_embedded_pointer = true;
      gtk_widget_event(window->active_web_view, leave);
      window->forwarding_embedded_pointer = false;
      gdk_event_free(leave);
    }
    apply_linux_pointer_cursor(window);
    return 0;
  }
  GdkEvent *event = gdk_event_copy(window->dispatching_pointer_event);
  GdkWindow *target_window = gtk_widget_get_window(window->active_web_view);
  if (event == NULL || target_window == NULL) {
    if (event != NULL) {
      gdk_event_free(event);
    }
    return -1;
  }
  GdkWindow **event_window = NULL;
  switch (event->type) {
  case GDK_MOTION_NOTIFY:
    event->motion.x = x;
    event->motion.y = y;
    event_window = &event->motion.window;
    break;
  case GDK_BUTTON_PRESS:
  case GDK_BUTTON_RELEASE:
  case GDK_2BUTTON_PRESS:
  case GDK_3BUTTON_PRESS:
    // A delayed click can replay a press while the current native event is a release.
    if (kind == WOX_POINTER_DOWN && event->type == GDK_BUTTON_RELEASE) {
      event->type = GDK_BUTTON_PRESS;
      if (event->button.button == GDK_BUTTON_PRIMARY) {
        event->button.state &= ~GDK_BUTTON1_MASK;
      }
    }
    event->button.x = x;
    event->button.y = y;
    event_window = &event->button.window;
    if (event->type == GDK_BUTTON_PRESS) {
      gtk_widget_grab_focus(window->active_web_view);
    }
    break;
  case GDK_SCROLL:
    event->scroll.x = x;
    event->scroll.y = y;
    event_window = &event->scroll.window;
    break;
  case GDK_ENTER_NOTIFY:
  case GDK_LEAVE_NOTIFY:
    event->crossing.x = x;
    event->crossing.y = y;
    event_window = &event->crossing.window;
    break;
  default:
    gdk_event_free(event);
    return -1;
  }
  if (*event_window != NULL) {
    g_object_unref(*event_window);
  }
  *event_window = g_object_ref(target_window);
  window->forwarding_embedded_pointer = true;
  gtk_widget_event(window->active_web_view, event);
  window->forwarding_embedded_pointer = false;
  apply_linux_pointer_cursor(window);
  gdk_event_free(event);
  return 0;
}

void wox_linux_free_string(char *value) {
  g_free(value);
}

// The caller is on GTK's owning thread; the display is a generic native window capability.
uintptr_t wox_linux_window_display(WoxLinuxWindow *window) {
  if (window == NULL || window->closed) {
    return 0;
  }
  return (uintptr_t)gtk_widget_get_display(window->window);
}

// wox_linux_focused_wayland_display returns the GdkDisplay of a currently focused
// Wayland Wox window so in-window paste/copy can use wl_data_device directly
// without opening an extra RemoteDesktop portal session.
uintptr_t wox_linux_focused_wayland_display(void) {
#ifdef GDK_WINDOWING_WAYLAND
  for (GList *node = linux_windows; node != NULL; node = node->next) {
    WoxLinuxWindow *window = node->data;
    if (window == NULL || window->closed || !window->visible || window->window == NULL) {
      continue;
    }
    if (!window->active && !gtk_window_is_active(GTK_WINDOW(window->window))) {
      continue;
    }
    GdkDisplay *display = gtk_widget_get_display(window->window);
    if (display != NULL && GDK_IS_WAYLAND_DISPLAY(display)) {
      return (uintptr_t)display;
    }
  }
#endif
  return 0;
}

// A native owner handle supports generic desktop operations on GTK's owning thread.
uintptr_t wox_linux_window_handle(WoxLinuxWindow *window) {
  return window != NULL && !window->closed ? (uintptr_t)window->window : 0;
}

// Read the actual GL rasterizer after GTK realizes the primary surface.
int32_t wox_linux_window_software_rendering(WoxLinuxWindow *window) {
  if (window == NULL || window->closed || !window->renderer.ready) {
    return -1;
  }
  return window->renderer.software_gl;
}

static gboolean linux_invalidate_idle(gpointer data) {
  WoxLinuxWindow *window = data;
  window->invalidate_idle = 0;
  if (!window->closed && window->visible && window->gl_area != NULL) {
    request_host_render(window);
  }
  return G_SOURCE_REMOVE;
}

// queue_linux_window_render defers gtk_gl_area_queue_render when called from the
// current render. GtkGLArea with auto-render off clears needs_render after the
// signal, so an in-frame Invalidate would otherwise blit the same "3" forever.
static void queue_linux_window_render(WoxLinuxWindow *window) {
  if (window == NULL || window->closed || window->gl_area == NULL) {
    return;
  }
  if (window->presenting || window->rendering) {
    if (window->invalidate_idle == 0) {
      window->invalidate_idle = g_idle_add(linux_invalidate_idle, window);
    }
    return;
  }
  request_host_render(window);
}

// Compare the body in logical units, excluding any embedded top accessory.
static bool linux_render_size_matches(WoxLinuxWindow *window) {
  return gtk_widget_get_allocated_width(window->gl_area) == (int)ceilf(window->preferred_width) &&
         gtk_widget_get_allocated_height(window->gl_area) == (int)ceilf(window->preferred_height);
}

// GTK can defer the results of an edit until the next frame clock tick.
// Process queued damage after input and layout, without re-entering a render.
static gboolean linux_interactive_idle(gpointer data) {
  WoxLinuxWindow *window = data;
  window->interactive_idle = 0;
  if (window->closed || !window->visible || window->rendering || window->presenting ||
      window->gl_area == NULL || !gtk_widget_get_mapped(window->gl_area)) {
    return G_SOURCE_REMOVE;
  }
  // A configure event can arrive between SetBounds and this idle. Give GTK
  // one layout pass, then leave the queued redraw alone if sizing is pending.
  if (!linux_render_size_matches(window)) {
    gtk_container_check_resize(GTK_CONTAINER(window->window));
    if (window->closed || !window->visible || !linux_render_size_matches(window)) {
      return G_SOURCE_REMOVE;
    }
  }
  GdkWindow *native = gtk_widget_get_window(window->window);
  if (native != NULL) {
    process_linux_window_updates(native);
  }
  return G_SOURCE_REMOVE;
}

typedef struct {
  WoxLinuxWindow *window;
  bool interactive;
  int32_t result;
} WoxInvalidateCall;

static void invalidate_main(void *data) {
  WoxInvalidateCall *call = data;
  if (call->window->closed) {
    call->result = -1;
    return;
  }
  WoxLinuxWindow *window = call->window;
  queue_linux_window_render(window);
  if (call->interactive && window->visible && !window->presenting && !window->rendering && window->interactive_idle == 0) {
    // GTK resize sources run before this idle. A normal paint can still
    // satisfy the request first and cancel the idle in on_gl_render.
    window->interactive_idle = g_idle_add_full(GDK_PRIORITY_REDRAW - 1, linux_interactive_idle, window, NULL);
  }
}

int32_t wox_linux_window_invalidate(WoxLinuxWindow *window, uint8_t interactive) {
  if (window == NULL) {
    return -1;
  }
  WoxInvalidateCall call = {.window = window, .interactive = interactive != 0};
  return run_on_main_sync(invalidate_main, &call) ? call.result : -1;
}

static bool should_continue_linux_animation_tick(bool closed, bool visible, bool animation_frame_pending) {
  return !closed && visible && animation_frame_pending;
}

static gboolean linux_animation_tick(GtkWidget *widget, GdkFrameClock *clock, gpointer data) {
  (void)widget;
  (void)clock;
  WoxLinuxWindow *window = data;
  if (window == NULL || !should_continue_linux_animation_tick(window->closed, window->visible, window->animation_frame_pending)) {
    if (window != NULL) {
      window->animation_tick_id = 0;
    }
    return G_SOURCE_REMOVE;
  }
  window->animation_frame_pending = false;
  request_host_render(window);
  return G_SOURCE_CONTINUE;
}

static void stop_linux_animation_frames(WoxLinuxWindow *window) {
  if (window == NULL) {
    return;
  }
  window->animation_frame_pending = false;
  if (window->animation_tick_id != 0 && window->gl_area != NULL) {
    gtk_widget_remove_tick_callback(window->gl_area, window->animation_tick_id);
    window->animation_tick_id = 0;
  }
}

static void request_animation_frame_main(void *data) {
  WoxWindowCall *call = data;
  if (call->window->closed || !call->window->visible || call->window->gl_area == NULL) {
    call->result = -1;
    return;
  }
  call->window->animation_frame_pending = true;
  if (call->window->animation_tick_id == 0) {
    call->window->animation_tick_id = gtk_widget_add_tick_callback(call->window->gl_area, linux_animation_tick, call->window, NULL);
  }
}

static void stop_animation_frames_main(void *data) {
  WoxWindowCall *call = data;
  stop_linux_animation_frames(call->window);
}

int32_t wox_linux_window_request_animation_frame(WoxLinuxWindow *window) {
  if (window == NULL) {
    return -1;
  }
  WoxWindowCall call = {.window = window};
  return run_on_main_sync(request_animation_frame_main, &call) ? call.result : -1;
}

int32_t wox_linux_window_stop_animation_frames(WoxLinuxWindow *window) {
  if (window == NULL) {
    return -1;
  }
  WoxWindowCall call = {.window = window};
  return run_on_main_sync(stop_animation_frames_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  bool enabled;
  GdkRectangle cursor_rect;
  int32_t result;
} WoxTextInputCall;

// set_text_input_main keeps GtkIMContext focus and candidate geometry on the GTK thread.
static void set_text_input_main(void *data) {
  WoxTextInputCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  if (window->input_enabled && !call->enabled) {
    window->input_enabled = false;
    window->input_composing = false;
    window->has_last_im_cursor_rect = false;
    wox_linux_note_stage("im-focus-out");
    gtk_im_context_focus_out(window->im_context);
    gtk_im_context_reset(window->im_context);
    wox_linux_note_stage("im-focus-out-done");
  } else if (!window->input_enabled && call->enabled) {
    window->input_enabled = true;
    window->has_last_im_cursor_rect = false;
    if (window->active) {
      wox_linux_note_stage("im-focus-in");
      gtk_im_context_focus_in(window->im_context);
      wox_linux_note_stage("im-focus-in-done");
    }
  }
  window->input_cursor_rect = call->cursor_rect;
  if (!window->input_enabled) {
    return;
  }
  GdkRectangle caret = call->cursor_rect;
  caret.y += window->accessory_inset;
  if (!window->has_last_im_cursor_rect ||
      window->last_im_cursor_rect.x != caret.x ||
      window->last_im_cursor_rect.y != caret.y ||
      window->last_im_cursor_rect.width != caret.width ||
      window->last_im_cursor_rect.height != caret.height) {
    gtk_im_context_set_cursor_location(window->im_context, &caret);
    window->last_im_cursor_rect = caret;
    window->has_last_im_cursor_rect = true;
  }
}

int32_t wox_linux_window_set_text_input_state(WoxLinuxWindow *window, int32_t enabled, float x, float y, float width, float height) {
  if (window == NULL) {
    return -1;
  }
  WoxTextInputCall call = {
      .window = window,
      .enabled = enabled != 0,
      .cursor_rect = {
          .x = (int)floorf(x),
          .y = (int)floorf(y),
          .width = (int)ceilf(fmaxf(width, 1.0f)),
          .height = (int)ceilf(fmaxf(height, 1.0f)),
      },
  };
  return run_on_main_sync(set_text_input_main, &call) ? call.result : -1;
}

int32_t wox_linux_window_set_pointer_cursor(WoxLinuxWindow *window, uint8_t cursor) {
  if (window == NULL || window->closed) {
    return -1;
  }
  window->pointer_cursor = cursor;
  return apply_linux_pointer_cursor(window);
}

typedef struct {
  WoxLinuxWindow *window;
  const char *title;
  const char *default_name;
  const char *extension;
  char *path;
  int32_t result;
} WoxSaveFileDialogCall;

static void save_file_main(void *data) {
  WoxSaveFileDialogCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  const char *title = call->title != NULL && call->title[0] != '\0' ? call->title : "Save recording";
  GtkFileChooserNative *dialog = gtk_file_chooser_native_new(title, GTK_WINDOW(window->window), GTK_FILE_CHOOSER_ACTION_SAVE, "_Save", "_Cancel");
  if (dialog == NULL) {
    call->result = -1;
    return;
  }
  gtk_file_chooser_set_do_overwrite_confirmation(GTK_FILE_CHOOSER(dialog), TRUE);
  if (call->default_name != NULL && call->default_name[0] != '\0') {
    gtk_file_chooser_set_current_name(GTK_FILE_CHOOSER(dialog), call->default_name);
  }
  if (call->extension != NULL && call->extension[0] != '\0') {
    GtkFileFilter *filter = gtk_file_filter_new();
    gchar *filter_name = g_strdup_printf("%s file", call->extension);
    gchar *filter_pattern = g_strdup_printf("*.%s", call->extension);
    gtk_file_filter_set_name(filter, filter_name);
    gtk_file_filter_add_pattern(filter, filter_pattern);
    gtk_file_chooser_add_filter(GTK_FILE_CHOOSER(dialog), filter);
    g_free(filter_pattern);
    g_free(filter_name);
  }
  window->native_dialog_active = true;
  gint response = gtk_native_dialog_run(GTK_NATIVE_DIALOG(dialog));
  window->native_dialog_active = false;
  if (response == GTK_RESPONSE_ACCEPT) {
    call->path = gtk_file_chooser_get_filename(GTK_FILE_CHOOSER(dialog));
    if (call->path == NULL) {
      call->result = -1;
    }
  } else {
    call->result = 1;
  }
  g_object_unref(dialog);
}

int32_t wox_linux_window_save_file(WoxLinuxWindow *window, const char *title, const char *default_name, const char *extension, char **path) {
  if (window == NULL || path == NULL) {
    return -1;
  }
  WoxSaveFileDialogCall call = {.window = window, .title = title, .default_name = default_name, .extension = extension};
  if (!run_on_main_sync(save_file_main, &call)) {
    return -1;
  }
  *path = call.path;
  return call.result;
}

// set_keyboard_exclusive_main changes seat ownership without remapping the surface.
static void set_keyboard_exclusive_main(void *data) {
  WoxBoolCall *call = data;
  WoxLinuxWindow *window = call->window;
  if (window->closed) {
    call->result = -1;
    return;
  }
  if (!window->layer_shell_enabled || window->nonactivating) {
    return;
  }
  layer_set_keyboard_mode(GTK_WINDOW(window->window), call->enabled ? WOX_KEYBOARD_EXCLUSIVE : WOX_KEYBOARD_ON_DEMAND);
  gtk_widget_queue_draw(window->window);
  if (layer_try_force_commit != NULL) {
    layer_try_force_commit(GTK_WINDOW(window->window));
  }
}

int32_t wox_linux_window_set_keyboard_exclusive(WoxLinuxWindow *window, int32_t enabled) {
  if (window == NULL) {
    return -1;
  }
  WoxBoolCall call = {.window = window, .enabled = enabled != 0};
  return run_on_main_sync(set_keyboard_exclusive_main, &call) ? call.result : -1;
}

static void set_pointer_passthrough_main(void *data) {
  WoxBoolCall *call = data;
  if (call->window->closed) {
    call->result = -1;
    return;
  }
  call->window->pointer_passthrough = call->enabled;
  WoxLinuxWindow *surface = call->window->accessory_embedded ? call->window->accessory_parent : call->window;
  apply_linux_pointer_passthrough(surface);
  // GDK defers Wayland input-region updates until end_paint. A static overlay
  // otherwise keeps its previous hit region even after this call succeeds.
  gtk_widget_queue_draw(surface->window);
}

int32_t wox_linux_window_set_pointer_passthrough(WoxLinuxWindow *window, int32_t enabled) {
  if (window == NULL) {
    return -1;
  }
  WoxBoolCall call = {.window = window, .enabled = enabled != 0};
  return run_on_main_sync(set_pointer_passthrough_main, &call) ? call.result : -1;
}

typedef struct {
  WoxLinuxWindow *window;
  uint64_t node_id;
  uint32_t action_flags;
} WoxAccessibilityBinding;

static void on_accessibility_clicked(GtkWidget *widget, gpointer data) {
  (void)widget;
  WoxAccessibilityBinding *binding = data;
  const char *action = (binding->action_flags & WOX_ACCESSIBILITY_ACTION_ACTIVATE) != 0 ? "activate" : "toggle";
  woxGoLinuxAccessibilityAction(binding->window->context, binding->node_id, action, "");
}

static void on_accessibility_changed(GtkEditable *editable, gpointer data) {
  WoxAccessibilityBinding *binding = data;
  if ((binding->action_flags & WOX_ACCESSIBILITY_ACTION_SET_VALUE) != 0) {
    woxGoLinuxAccessibilityAction(binding->window->context, binding->node_id, "set_value", gtk_entry_get_text(GTK_ENTRY(editable)));
  }
}

static gboolean on_accessibility_focus(GtkWidget *widget, GdkEventFocus *event, gpointer data) {
  (void)widget;
  WoxAccessibilityBinding *binding = data;
  if (event->in && (binding->action_flags & WOX_ACCESSIBILITY_ACTION_FOCUS) != 0) {
    woxGoLinuxAccessibilityAction(binding->window->context, binding->node_id, "focus", "");
  }
  return FALSE;
}

static AtkRole accessibility_atk_role(const char *role) {
  if (g_strcmp0(role, "window") == 0) return ATK_ROLE_FRAME;
  if (g_strcmp0(role, "dialog") == 0) return ATK_ROLE_DIALOG;
  if (g_strcmp0(role, "text") == 0) return ATK_ROLE_STATIC;
  if (g_strcmp0(role, "heading") == 0) return ATK_ROLE_HEADING;
  if (g_strcmp0(role, "button") == 0) return ATK_ROLE_PUSH_BUTTON;
  if (g_strcmp0(role, "text_field") == 0) return ATK_ROLE_ENTRY;
  if (g_strcmp0(role, "checkbox") == 0) return ATK_ROLE_CHECK_BOX;
  if (g_strcmp0(role, "radio_button") == 0) return ATK_ROLE_RADIO_BUTTON;
  if (g_strcmp0(role, "list") == 0) return ATK_ROLE_LIST;
  if (g_strcmp0(role, "list_item") == 0) return ATK_ROLE_LIST_ITEM;
  if (g_strcmp0(role, "image") == 0) return ATK_ROLE_IMAGE;
  if (g_strcmp0(role, "progress_bar") == 0) return ATK_ROLE_PROGRESS_BAR;
  if (g_strcmp0(role, "slider") == 0) return ATK_ROLE_SLIDER;
  if (g_strcmp0(role, "link") == 0) return ATK_ROLE_LINK;
  if (g_strcmp0(role, "menu") == 0) return ATK_ROLE_MENU;
  if (g_strcmp0(role, "menu_item") == 0) return ATK_ROLE_MENU_ITEM;
  if (g_strcmp0(role, "web_view") == 0) return ATK_ROLE_DOCUMENT_WEB;
  return ATK_ROLE_PANEL;
}

static GtkWidget *accessibility_widget(const char *role, const char *value, uint32_t state_flags, uint32_t action_flags) {
  GtkWidget *widget = NULL;
  if (g_strcmp0(role, "text_field") == 0) {
    widget = gtk_entry_new();
    gtk_entry_set_text(GTK_ENTRY(widget), value != NULL ? value : "");
    gtk_entry_set_visibility(GTK_ENTRY(widget), (state_flags & WOX_ACCESSIBILITY_STATE_PROTECTED) == 0);
    gtk_editable_set_editable(GTK_EDITABLE(widget), (state_flags & WOX_ACCESSIBILITY_STATE_READ_ONLY) == 0);
  } else if (g_strcmp0(role, "checkbox") == 0) {
    widget = gtk_check_button_new();
    gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(widget), (state_flags & WOX_ACCESSIBILITY_STATE_CHECKED) != 0);
  } else if (g_strcmp0(role, "radio_button") == 0) {
    widget = gtk_radio_button_new(NULL);
    gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(widget), (state_flags & WOX_ACCESSIBILITY_STATE_CHECKED) != 0);
  } else if ((action_flags & (WOX_ACCESSIBILITY_ACTION_ACTIVATE | WOX_ACCESSIBILITY_ACTION_TOGGLE)) != 0) {
    widget = gtk_button_new();
  } else if (g_strcmp0(role, "progress_bar") == 0) {
    widget = gtk_progress_bar_new();
  } else {
    widget = gtk_event_box_new();
  }
  // GtkEntry is a default text/uri-list dest and inserts dropped files as
  // query text through accessibility set_value. Leave DND to the window dest
  // so a drop on the query box starts the same selection query as elsewhere.
  if (widget != NULL) {
    gtk_drag_dest_unset(widget);
  }
  return widget;
}

// linux_accessibility_status_enabled gates the GTK accessibility widget mirror on
// an active assistive technology client. Desktop sessions such as KDE and GNOME
// run at-spi-bus-launcher (owning org.a11y.Bus) even when accessibility is off;
// mirroring every result row then creates/destroys GTK widgets and queues window
// relayouts on every keystroke for no consumer.
static bool linux_accessibility_status_enabled(bool bus_owned, bool is_enabled, bool screen_reader_enabled, bool env_force_enabled, bool env_force_disabled) {
  if (env_force_disabled) {
    return false;
  }
  if (env_force_enabled) {
    return true;
  }
  return bus_owned && (is_enabled || screen_reader_enabled);
}

static gint linux_a11y_initialized = 0;
static gint linux_a11y_enabled = 0;
static bool linux_a11y_status_is_enabled = false;
static bool linux_a11y_status_screen_reader = false;
static GDBusConnection *linux_a11y_session_bus = NULL;

static void parse_linux_a11y_status_dict(GVariant *dict, bool *is_enabled, bool *screen_reader_enabled) {
  if (dict == NULL) {
    return;
  }
  GVariantIter iter;
  g_variant_iter_init(&iter, dict);
  const gchar *key = NULL;
  GVariant *value = NULL;
  while (g_variant_iter_next(&iter, "{&sv}", &key, &value)) {
    if (g_variant_is_of_type(value, G_VARIANT_TYPE_BOOLEAN)) {
      gboolean flag = g_variant_get_boolean(value);
      if (g_strcmp0(key, "IsEnabled") == 0) {
        *is_enabled = flag != FALSE;
      } else if (g_strcmp0(key, "ScreenReaderEnabled") == 0) {
        *screen_reader_enabled = flag != FALSE;
      }
    }
    g_variant_unref(value);
  }
}

static void on_linux_a11y_status_changed(GDBusConnection *connection, const gchar *sender_name, const gchar *object_path, const gchar *interface_name, const gchar *signal_name, GVariant *parameters, gpointer user_data) {
  (void)connection;
  (void)sender_name;
  (void)object_path;
  (void)interface_name;
  (void)signal_name;
  (void)user_data;
  if (parameters == NULL || !g_variant_is_of_type(parameters, G_VARIANT_TYPE("(sa{sv}as)"))) {
    return;
  }
  const gchar *changed_interface = NULL;
  GVariant *changed_props = NULL;
  g_variant_get(parameters, "(&s@a{sv}@as)", &changed_interface, &changed_props, NULL);
  if (g_strcmp0(changed_interface, "org.a11y.Status") == 0 && changed_props != NULL) {
    parse_linux_a11y_status_dict(changed_props, &linux_a11y_status_is_enabled, &linux_a11y_status_screen_reader);
    bool enabled = linux_accessibility_status_enabled(true, linux_a11y_status_is_enabled, linux_a11y_status_screen_reader, false, false);
    g_atomic_int_set(&linux_a11y_enabled, enabled ? 1 : 0);
  }
  if (changed_props != NULL) {
    g_variant_unref(changed_props);
  }
}

// linux_atk_bus_available is false on CI images without org.a11y.Bus and on
// desktops where org.a11y.Status reports neither assistive tech nor a screen reader.
static bool linux_atk_bus_available(void) {
  if (g_atomic_int_get(&linux_a11y_initialized) != 0) {
    return g_atomic_int_get(&linux_a11y_enabled) != 0;
  }
  bool env_disabled = g_strcmp0(g_getenv("NO_AT_BRIDGE"), "1") == 0;
  bool env_enabled = g_strcmp0(g_getenv("WOX_LINUX_ACCESSIBILITY"), "1") == 0 || g_strcmp0(g_getenv("ACCESSIBILITY_ENABLED"), "1") == 0;
  if (env_disabled || env_enabled) {
    bool result = linux_accessibility_status_enabled(true, false, false, env_enabled, env_disabled);
    g_atomic_int_set(&linux_a11y_enabled, result ? 1 : 0);
    g_atomic_int_set(&linux_a11y_initialized, 1);
    return result;
  }

  bool bus_owned = false;
  GError *error = NULL;
  // g_bus_get_sync has no timeout. A missing session bus leaves this stage current.
  wox_linux_note_stage("a11y-bus");
  GDBusConnection *bus = g_bus_get_sync(G_BUS_TYPE_SESSION, NULL, &error);
  wox_linux_note_stage("a11y-bus-done");
  if (bus == NULL) {
    g_clear_error(&error);
    g_atomic_int_set(&linux_a11y_enabled, 0);
    g_atomic_int_set(&linux_a11y_initialized, 1);
    return false;
  }
  GVariant *reply = g_dbus_connection_call_sync(bus, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus", "NameHasOwner", g_variant_new("(s)", "org.a11y.Bus"), G_VARIANT_TYPE("(b)"), G_DBUS_CALL_FLAGS_NO_AUTO_START, 500, NULL, &error);
  if (reply != NULL) {
    gboolean owned = FALSE;
    g_variant_get(reply, "(b)", &owned);
    g_variant_unref(reply);
    bus_owned = owned != FALSE;
  }
  g_clear_error(&error);

  bool is_enabled = false;
  bool screen_reader_enabled = false;
  if (bus_owned) {
    GVariant *props_reply = g_dbus_connection_call_sync(bus, "org.a11y.Bus", "/org/a11y/bus", "org.freedesktop.DBus.Properties", "GetAll", g_variant_new("(s)", "org.a11y.Status"), G_VARIANT_TYPE("(a{sv})"), G_DBUS_CALL_FLAGS_NO_AUTO_START, 500, NULL, &error);
    if (props_reply != NULL) {
      GVariant *props = NULL;
      g_variant_get(props_reply, "(@a{sv})", &props);
      parse_linux_a11y_status_dict(props, &is_enabled, &screen_reader_enabled);
      if (props != NULL) {
        g_variant_unref(props);
      }
      g_variant_unref(props_reply);
    }
    g_clear_error(&error);
    linux_a11y_status_is_enabled = is_enabled;
    linux_a11y_status_screen_reader = screen_reader_enabled;
    linux_a11y_session_bus = g_object_ref(bus);
    g_dbus_connection_signal_subscribe(linux_a11y_session_bus, "org.a11y.Bus", "org.freedesktop.DBus.Properties", "PropertiesChanged", "/org/a11y/bus", "org.a11y.Status", G_DBUS_SIGNAL_FLAGS_NONE, on_linux_a11y_status_changed, NULL, NULL);
  }
  g_object_unref(bus);

  bool result = linux_accessibility_status_enabled(bus_owned, is_enabled, screen_reader_enabled, false, false);
  g_atomic_int_set(&linux_a11y_enabled, result ? 1 : 0);
  g_atomic_int_set(&linux_a11y_initialized, 1);
  return result;
}

int32_t wox_linux_accessibility_enabled(void) {
  return linux_atk_bus_available() ? 1 : 0;
}

static gboolean linux_accessibility_idle(gpointer data) {
  WoxLinuxWindow *window = data;
  window->accessibility_idle = 0;
  if (!window->closed && window->context != 0) {
    wox_linux_note_stage("a11y-flush");
    woxGoLinuxAccessibilityFlush(window->context);
    wox_linux_note_stage("gtk-after-a11y");
  }
  return G_SOURCE_REMOVE;
}

int32_t wox_linux_accessibility_schedule(WoxLinuxWindow *window) {
  if (window == NULL || window->closed || window->context == 0) {
    return -1;
  }
  if (window->accessibility_idle == 0) {
    window->accessibility_idle = g_idle_add(linux_accessibility_idle, window);
  }
  return 0;
}

// The mirror remembers the fields that would otherwise force AT-SPI work on every
// scroll tick. Kind is a static string from accessibility_widget_kind.
typedef struct {
  uint64_t generation;
  uint32_t state_flags;
  int x;
  int y;
  int width;
  int height;
  const char *kind;
  char *role;
  char *automation_id;
  char *name;
  char *description;
} WoxAccessibilityMirror;

static const char accessibility_mirror_key[] = "wox-accessibility-mirror";

static void accessibility_mirror_free(gpointer data) {
  WoxAccessibilityMirror *mirror = data;
  g_free(mirror->role);
  g_free(mirror->automation_id);
  g_free(mirror->name);
  g_free(mirror->description);
  g_free(mirror);
}

// accessibility_widget_kind matches the widget constructor order. A kind change
// replaces the widget; a role change inside the same kind only updates ATK.
static const char *accessibility_widget_kind(const char *role, uint32_t action_flags) {
  if (g_strcmp0(role, "text_field") == 0) return "entry";
  if (g_strcmp0(role, "checkbox") == 0) return "check";
  if (g_strcmp0(role, "radio_button") == 0) return "radio";
  if ((action_flags & (WOX_ACCESSIBILITY_ACTION_ACTIVATE | WOX_ACCESSIBILITY_ACTION_TOGGLE)) != 0) return "button";
  if (g_strcmp0(role, "progress_bar") == 0) return "progress";
  return "box";
}

static bool accessibility_replace_string(char **slot, const char *value) {
  const char *next = value != NULL ? value : "";
  if (g_strcmp0(*slot, next) == 0) {
    return false;
  }
  g_free(*slot);
  *slot = g_strdup(next);
  return true;
}

static void accessibility_notify_state(AtkObject *accessible, uint32_t previous, uint32_t next, uint32_t bit, AtkStateType state) {
  bool was = (previous & bit) != 0;
  bool now = (next & bit) != 0;
  if (was != now) {
    atk_object_notify_state_change(accessible, state, now);
  }
}

// accessibility_configure_widget writes the fields that differ. Geometry and text
// stay on the existing widget so a settings scroll does not rebuild the mirror.
static void accessibility_configure_widget(WoxLinuxWindow *window, GtkWidget *widget, WoxAccessibilityMirror *mirror, bool initial, const char *automation_id, const char *role, const char *label, const char *description, const char *value, float x, float y, float width, float height, uint32_t state_flags, uint32_t action_flags) {
  WoxAccessibilityBinding *binding = g_object_get_data(G_OBJECT(widget), "wox-accessibility-binding");
  if (binding != NULL) {
    binding->action_flags = action_flags;
  }
  int ix = (int)floorf(x);
  int iy = (int)floorf(y);
  int iw = MAX(1, (int)ceilf(width));
  int ih = MAX(1, (int)ceilf(height));
  if (initial) {
    gtk_widget_set_size_request(widget, iw, ih);
    gtk_fixed_put(GTK_FIXED(window->accessibility_layer), widget, ix, iy);
  } else {
    if (mirror->width != iw || mirror->height != ih) {
      gtk_widget_set_size_request(widget, iw, ih);
    }
    if (mirror->x != ix || mirror->y != iy) {
      gtk_fixed_move(GTK_FIXED(window->accessibility_layer), widget, ix, iy);
    }
  }
  mirror->x = ix;
  mirror->y = iy;
  mirror->width = iw;
  mirror->height = ih;

  const char *widget_name = automation_id != NULL ? automation_id : "wox-accessibility-node";
  if (accessibility_replace_string(&mirror->automation_id, widget_name)) {
    gtk_widget_set_name(widget, mirror->automation_id);
  }
  uint32_t previous_state = initial ? 0 : mirror->state_flags;
  if (initial || ((previous_state ^ state_flags) & WOX_ACCESSIBILITY_STATE_FOCUSABLE) != 0) {
    gtk_widget_set_can_focus(widget, (state_flags & WOX_ACCESSIBILITY_STATE_FOCUSABLE) != 0);
  }
  if (initial || ((previous_state ^ state_flags) & WOX_ACCESSIBILITY_STATE_ENABLED) != 0) {
    gtk_widget_set_sensitive(widget, (state_flags & WOX_ACCESSIBILITY_STATE_ENABLED) != 0);
  }
  if (GTK_IS_ENTRY(widget)) {
    if (initial || ((previous_state ^ state_flags) & (WOX_ACCESSIBILITY_STATE_PROTECTED | WOX_ACCESSIBILITY_STATE_READ_ONLY)) != 0) {
      gtk_entry_set_visibility(GTK_ENTRY(widget), (state_flags & WOX_ACCESSIBILITY_STATE_PROTECTED) == 0);
      gtk_editable_set_editable(GTK_EDITABLE(widget), (state_flags & WOX_ACCESSIBILITY_STATE_READ_ONLY) == 0);
    }
    const char *next = value != NULL ? value : "";
    if (g_strcmp0(gtk_entry_get_text(GTK_ENTRY(widget)), next) != 0) {
      if (binding != NULL) {
        g_signal_handlers_block_by_func(widget, G_CALLBACK(on_accessibility_changed), binding);
      }
      gtk_entry_set_text(GTK_ENTRY(widget), next);
      if (binding != NULL) {
        g_signal_handlers_unblock_by_func(widget, G_CALLBACK(on_accessibility_changed), binding);
      }
    }
  }
  if (GTK_IS_TOGGLE_BUTTON(widget)) {
    gboolean active = (state_flags & WOX_ACCESSIBILITY_STATE_CHECKED) != 0;
    if (gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(widget)) != active) {
      if (binding != NULL) {
        g_signal_handlers_block_by_func(widget, G_CALLBACK(on_accessibility_clicked), binding);
      }
      gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(widget), active);
      if (binding != NULL) {
        g_signal_handlers_unblock_by_func(widget, G_CALLBACK(on_accessibility_clicked), binding);
      }
    }
  }

  // A settings scroll only moves widgets. Skip ATK unless a published property changed.
  bool role_changed = accessibility_replace_string(&mirror->role, role);
  const char *accessible_name = (label != NULL && label[0] != '\0') ? label : (value != NULL ? value : "");
  bool name_changed = accessibility_replace_string(&mirror->name, accessible_name);
  bool description_changed = accessibility_replace_string(&mirror->description, description);
  uint32_t watched_states = WOX_ACCESSIBILITY_STATE_FOCUSED | WOX_ACCESSIBILITY_STATE_SELECTED | WOX_ACCESSIBILITY_STATE_CHECKED | WOX_ACCESSIBILITY_STATE_EXPANDED;
  bool state_changed = ((previous_state ^ state_flags) & watched_states) != 0;
  if (role_changed || name_changed || description_changed || state_changed) {
    AtkObject *accessible = gtk_widget_get_accessible(widget);
    if (role_changed) {
      atk_object_set_role(accessible, accessibility_atk_role(role));
      window->accessibility_structure_changed = true;
    }
    if (name_changed) {
      atk_object_set_name(accessible, mirror->name);
    }
    if (description_changed) {
      atk_object_set_description(accessible, mirror->description);
    }
    accessibility_notify_state(accessible, previous_state, state_flags, WOX_ACCESSIBILITY_STATE_FOCUSED, ATK_STATE_FOCUSED);
    accessibility_notify_state(accessible, previous_state, state_flags, WOX_ACCESSIBILITY_STATE_SELECTED, ATK_STATE_SELECTED);
    accessibility_notify_state(accessible, previous_state, state_flags, WOX_ACCESSIBILITY_STATE_CHECKED, ATK_STATE_CHECKED);
    accessibility_notify_state(accessible, previous_state, state_flags, WOX_ACCESSIBILITY_STATE_EXPANDED, ATK_STATE_EXPANDED);
  }

  bool hidden = (state_flags & WOX_ACCESSIBILITY_STATE_HIDDEN) != 0;
  bool was_visible = gtk_widget_get_visible(widget);
  gtk_widget_set_no_show_all(widget, hidden);
  if (hidden) {
    if (was_visible) {
      gtk_widget_hide(widget);
      window->accessibility_structure_changed = true;
    }
  } else if (!was_visible) {
    gtk_widget_show(widget);
    window->accessibility_cursor_refresh = true;
    window->accessibility_structure_changed = true;
  }
  mirror->state_flags = state_flags;
  mirror->generation = window->accessibility_generation;
}

static void accessibility_bind_widget(WoxLinuxWindow *window, GtkWidget *widget, uint64_t id, uint32_t action_flags) {
  WoxAccessibilityBinding *binding = g_new0(WoxAccessibilityBinding, 1);
  binding->window = window;
  binding->node_id = id;
  binding->action_flags = action_flags;
  g_object_set_data_full(G_OBJECT(widget), "wox-accessibility-binding", binding, g_free);
  if (GTK_IS_ENTRY(widget)) {
    g_signal_connect(widget, "changed", G_CALLBACK(on_accessibility_changed), binding);
  }
  if (GTK_IS_BUTTON(widget)) {
    g_signal_connect(widget, "clicked", G_CALLBACK(on_accessibility_clicked), binding);
  }
  g_signal_connect(widget, "focus-in-event", G_CALLBACK(on_accessibility_focus), binding);
  // Native accessibility widgets mirror the GPU tree but must not consume visual pointer input.
  // Forward press/motion/scroll before GTK button defaults run. Leave/enter stay on the
  // top-level window so a structural replacement cannot report a window leave and let
  // GtkEntry's I-beam fight the query drag-area cursor.
  gtk_widget_add_events(widget, GDK_POINTER_MOTION_MASK | GDK_BUTTON_PRESS_MASK | GDK_BUTTON_RELEASE_MASK | GDK_SCROLL_MASK | GDK_SMOOTH_SCROLL_MASK);
  g_signal_connect(widget, "motion-notify-event", G_CALLBACK(on_pointer_motion), window);
  g_signal_connect(widget, "button-press-event", G_CALLBACK(on_pointer_button), window);
  g_signal_connect(widget, "button-release-event", G_CALLBACK(on_pointer_button), window);
  g_signal_connect(widget, "scroll-event", G_CALLBACK(on_pointer_scroll), window);
}

static gboolean accessibility_drop_stale_node(gpointer key, gpointer value, gpointer user_data) {
  (void)key;
  WoxLinuxWindow *window = user_data;
  GtkWidget *widget = value;
  WoxAccessibilityMirror *mirror = g_object_get_data(G_OBJECT(widget), accessibility_mirror_key);
  if (mirror != NULL && mirror->generation == window->accessibility_generation) {
    return FALSE;
  }
  window->accessibility_structure_changed = true;
  gtk_widget_destroy(widget);
  return TRUE;
}

int32_t wox_linux_accessibility_begin(WoxLinuxWindow *window, uint64_t generation) {
  (void)generation;
  if (window == NULL || window->closed || window->accessibility_layer == NULL || window->accessibility_nodes == NULL) {
    return -1;
  }
  window->updating_accessibility = true;
  window->accessibility_structure_changed = false;
  window->accessibility_cursor_refresh = false;
  window->accessibility_generation++;
  wox_linux_note_stage("a11y-rebuild");
  return 0;
}

int32_t wox_linux_accessibility_add_node(WoxLinuxWindow *window, uint64_t id, uint64_t parent_id, const uint64_t *children, int32_t child_count, const char *automation_id, const char *role, const char *label, const char *description, const char *value, float x, float y, float width, float height, uint32_t state_flags, uint32_t action_flags, int32_t live_region) {
  (void)parent_id;
  (void)children;
  (void)child_count;
  (void)live_region;
  if (window == NULL || window->closed || window->accessibility_layer == NULL || window->accessibility_nodes == NULL || id == 0) {
    return -1;
  }
  const char *kind = accessibility_widget_kind(role, action_flags);
  GtkWidget *widget = g_hash_table_lookup(window->accessibility_nodes, &id);
  WoxAccessibilityMirror *mirror = widget != NULL ? g_object_get_data(G_OBJECT(widget), accessibility_mirror_key) : NULL;
  if (widget != NULL && mirror != NULL && mirror->kind == kind) {
    accessibility_configure_widget(window, widget, mirror, false, automation_id, role, label, description, value, x, y, width, height, state_flags, action_flags);
    return 0;
  }
  if (widget != NULL) {
    g_hash_table_remove(window->accessibility_nodes, &id);
    gtk_widget_destroy(widget);
  }
  widget = accessibility_widget(role, value, state_flags, action_flags);
  if (widget == NULL) {
    return -1;
  }
  accessibility_bind_widget(window, widget, id, action_flags);
  mirror = g_new0(WoxAccessibilityMirror, 1);
  mirror->kind = kind;
  g_object_set_data_full(G_OBJECT(widget), accessibility_mirror_key, mirror, accessibility_mirror_free);
  accessibility_configure_widget(window, widget, mirror, true, automation_id, role, label, description, value, x, y, width, height, state_flags, action_flags);
  uint64_t *key = g_new(uint64_t, 1);
  *key = id;
  g_hash_table_insert(window->accessibility_nodes, key, widget);
  window->accessibility_structure_changed = true;
  return 0;
}

int32_t wox_linux_accessibility_end(WoxLinuxWindow *window, int32_t commit) {
  if (window == NULL) {
    return -1;
  }
  if (commit && window->accessibility_nodes != NULL) {
    g_hash_table_foreach_remove(window->accessibility_nodes, accessibility_drop_stale_node, window);
  }
  // New GtkEntry mirrors keep the I-beam until the host cursor is copied onto them.
  // Geometry-only updates leave the cursor where the previous show put it.
  if (window->accessibility_cursor_refresh) {
    apply_linux_pointer_cursor(window);
    window->accessibility_cursor_refresh = false;
  }
  window->updating_accessibility = false;
  wox_linux_note_stage("a11y-rebuild-done");
  if (window->closed || window->accessibility_layer == NULL) {
    return -1;
  }
  if (commit && window->accessibility_structure_changed) {
    g_signal_emit_by_name(gtk_widget_get_accessible(window->accessibility_layer), "visible-data-changed");
  }
  return 0;
}

typedef struct {
  WoxLinuxWindow *window;
  const char *text;
	const char *font_family;
  float font_size;
  uint8_t font_weight;
  uint8_t italic;
  float *width;
  float *height;
  float *baseline;
  float *carets;
  int32_t caret_count;
  int32_t result;
} WoxTextMeasureCall;

// configure_text_layout gives one string the same single-line geometry in every
// caller. Measuring and drawing a label through separate copies of these
// settings is what let the two disagree, so both paths and their tests share
// this one function.
//
// Hint metrics stay off because they snap each glyph advance to a whole device
// pixel: a string measured at the logical size and drawn at the device size
// rounds against different grids, and the drawn line then outruns the slot the
// layout reserved from the measurement. Unhinted advances scale linearly, which
// is what a resolution independent layout expects and what CoreText and
// DirectWrite already give the other two backends. Glyph rasterization hinting
// is untouched.
//
// The layout is never given a width: DrawText is one line and callers clip. A
// Pango width wraps on any measure/draw mismatch, which drops the tail of the
// line onto a second one that a single-line surface discards.
static void configure_text_layout(PangoLayout *layout, const char *font_family, float font_size, uint8_t font_weight, uint8_t italic) {
  cairo_font_options_t *font_options = cairo_font_options_create();
  cairo_font_options_set_hint_metrics(font_options, CAIRO_HINT_METRICS_OFF);
  pango_cairo_context_set_font_options(pango_layout_get_context(layout), font_options);
  cairo_font_options_destroy(font_options);

  PangoFontDescription *font = pango_font_description_new();
  pango_font_description_set_family(font, font_family[0] == '\0' ? "Sans" : font_family);
  pango_font_description_set_absolute_size(font, font_size * PANGO_SCALE);
  PangoWeight weight = PANGO_WEIGHT_NORMAL;
  if (font_weight == WOX_FONT_WEIGHT_MEDIUM) {
    weight = PANGO_WEIGHT_MEDIUM;
  } else if (font_weight == WOX_FONT_WEIGHT_SEMIBOLD) {
    weight = PANGO_WEIGHT_SEMIBOLD;
  }
  pango_font_description_set_weight(font, weight);
  pango_font_description_set_style(font, italic ? PANGO_STYLE_ITALIC : PANGO_STYLE_NORMAL);
  pango_layout_set_font_description(layout, font);
  pango_font_description_free(font);

  pango_layout_set_width(layout, -1);
  pango_layout_set_single_paragraph_mode(layout, TRUE);
}

// measure_pango_line returns one string's own Pango line box, before the stable-script expansion.
static void measure_pango_line(const char *text, const char *font_family, float font_size, uint8_t font_weight, uint8_t italic, float *width, float *height, float *baseline, float *carets, int32_t caret_count) {
  // Pango's default font map is thread-local. Retain one layout per thread
  // so measuring a new query can reuse the context's font fallback cache.
  static GPrivate layouts = G_PRIVATE_INIT(g_object_unref);
  PangoLayout *layout = g_private_get(&layouts);
  if (layout == NULL) {
    PangoContext *context = pango_font_map_create_context(pango_cairo_font_map_get_default());
    layout = pango_layout_new(context);
    g_object_unref(context);
    g_private_set(&layouts, layout);
  }
  configure_text_layout(layout, font_family, font_size, font_weight, italic);
  pango_layout_set_text(layout, text, -1);
  PangoRectangle logical;
  pango_layout_get_extents(layout, NULL, &logical);
  *width = (float)logical.width / PANGO_SCALE;
  *height = (float)logical.height / PANGO_SCALE;
  *baseline = (float)pango_layout_get_baseline(layout) / PANGO_SCALE;
  const char *cursor = text;
  for (int32_t i = 0; i < caret_count && *cursor; i++, cursor = g_utf8_next_char(cursor)) {
    PangoRectangle pos;
    pango_layout_index_to_pos(layout, (int)(cursor - text), &pos);
    carets[i] = (float)pos.x / PANGO_SCALE;
  }
  pango_layout_set_text(layout, "", 0);
}

// Ag中あ한 in UTF-8. Fontconfig falls Han, Kana, and Hangul back to different
// faces, and the line box has to cover every run or the baseline moves.
static const char kStableScriptSample[] = "Ag\xe4\xb8\xad\xe3\x81\x82\xed\x95\x9c";

enum { kStableLineBoxes = 24 };

typedef struct {
  char family[96];
  float size;
  uint8_t weight;
  uint8_t italic;
  float baseline;
  float height;
  bool occupied;
} WoxStableLineBox;

static WoxStableLineBox stable_line_boxes[kStableLineBoxes];
static int stable_line_box_cursor = 0;
static GMutex stable_line_box_mutex;

static const char *resolved_font_family(const char *font_family) {
  if (font_family == NULL || font_family[0] == '\0') {
    return "Sans";
  }
  return font_family;
}

// stable_script_line_box returns the line box of Ag中あ한 for this face.
static void stable_script_line_box(const char *font_family, float font_size, uint8_t font_weight, uint8_t italic, float *height, float *baseline) {
  const char *family = resolved_font_family(font_family);
  g_mutex_lock(&stable_line_box_mutex);
  for (int index = 0; index < kStableLineBoxes; index++) {
    if (stable_line_boxes[index].occupied && stable_line_boxes[index].size == font_size && stable_line_boxes[index].weight == font_weight && stable_line_boxes[index].italic == italic && strcmp(stable_line_boxes[index].family, family) == 0) {
      *height = stable_line_boxes[index].height;
      *baseline = stable_line_boxes[index].baseline;
      g_mutex_unlock(&stable_line_box_mutex);
      return;
    }
  }
  float width = 0.0f;
  measure_pango_line(kStableScriptSample, family, font_size, font_weight, italic, &width, height, baseline, NULL, 0);
  WoxStableLineBox *slot = &stable_line_boxes[stable_line_box_cursor % kStableLineBoxes];
  stable_line_box_cursor++;
  snprintf(slot->family, sizeof(slot->family), "%s", family);
  slot->size = font_size;
  slot->weight = font_weight;
  slot->italic = italic;
  slot->baseline = *baseline;
  slot->height = *height;
  slot->occupied = true;
  g_mutex_unlock(&stable_line_box_mutex);
}

// expand_line_box raises a measured line to the stable script box when that box is taller.
static void expand_line_box(float *height, float *baseline, float ref_height, float ref_baseline) {
  float descent = *height - *baseline;
  float ref_descent = ref_height - ref_baseline;
  if (*baseline < ref_baseline) {
    *baseline = ref_baseline;
  }
  if (descent < ref_descent) {
    descent = ref_descent;
  }
  *height = *baseline + descent;
}

// measure_text_layout returns logical Pango metrics without a surface. It is the
// measurement measure_text_main reports and the one the drawn-fit test checks
// against. Han, Kana, and Hangul share one baseline with Latin.
static void measure_text_layout(const char *text, const char *font_family, float font_size, uint8_t font_weight, uint8_t italic, float *width, float *height, float *baseline, float *carets, int32_t caret_count) {
  measure_pango_line(text, font_family, font_size, font_weight, italic, width, height, baseline, carets, caret_count);
  float ref_height = 0.0f;
  float ref_baseline = 0.0f;
  stable_script_line_box(font_family, font_size, font_weight, italic, &ref_height, &ref_baseline);
  expand_line_box(height, baseline, ref_height, ref_baseline);
}

// measure_text_main returns logical Pango metrics without allocating a render texture.
static void measure_text_main(void *data) {
  WoxTextMeasureCall *call = data;
  if (call->window->closed) {
    call->result = -1;
    return;
  }
  *call->width = 0.0f;
  *call->height = 0.0f;
  *call->baseline = 0.0f;
  if (call->text[0] == '\0') {
    return;
  }
  measure_text_layout(call->text, call->font_family, call->font_size, call->font_weight, call->italic, call->width, call->height, call->baseline, call->carets, call->caret_count);
}

// WoxLinuxTextRaster holds one line of text drawn into a device-pixel surface.
// The layout stays alive so the drawn-fit test can read the geometry that was
// actually rasterized.
typedef struct {
  cairo_surface_t *surface;
  cairo_t *cairo;
  PangoLayout *layout;
} WoxLinuxTextRaster;

// rasterize_text_line draws one line of text in white into a new
// pixel_width x pixel_height surface. wox_linux_window_draw_text and its test
// both go through here, so the test covers the real draw setup.
//
// The line is laid out in logical units and cairo rasterizes it at device
// resolution, the way the other two backends do. Laying out at the scaled font
// size instead left the drawn line disagreeing with the slot sized from
// measure_text: at a fractional or HiDPI scale it ran several pixels long,
// which wrapped the tail away while a Pango width was set and clips the last
// glyph without one.
static bool rasterize_text_line(WoxLinuxTextRaster *raster, const char *text, const char *font_family, float font_size, uint8_t font_weight, uint8_t italic, float scale, int pixel_width, int pixel_height) {
  raster->surface = cairo_image_surface_create(CAIRO_FORMAT_ARGB32, pixel_width, pixel_height);
  if (cairo_surface_status(raster->surface) != CAIRO_STATUS_SUCCESS) {
    cairo_surface_destroy(raster->surface);
    raster->surface = NULL;
    return false;
  }
  raster->cairo = cairo_create(raster->surface);
  cairo_set_source_rgba(raster->cairo, 1.0, 1.0, 1.0, 1.0);
  cairo_scale(raster->cairo, scale, scale);
  raster->layout = pango_cairo_create_layout(raster->cairo);
  configure_text_layout(raster->layout, font_family, font_size, font_weight, italic);
  pango_layout_set_text(raster->layout, text, -1);
  // Show the glyphs on the stable baseline. The layout's own baseline follows
  // whichever fallback face this string used, so a Han-only line would otherwise
  // sit higher or lower than the same line once Latin, Kana, or Hangul joins it.
  PangoRectangle logical;
  pango_layout_get_extents(raster->layout, NULL, &logical);
  float content_height = (float)logical.height / PANGO_SCALE;
  float content_baseline = (float)pango_layout_get_baseline(raster->layout) / PANGO_SCALE;
  float ref_height = 0.0f;
  float ref_baseline = 0.0f;
  stable_script_line_box(font_family, font_size, font_weight, italic, &ref_height, &ref_baseline);
  float baseline = content_baseline;
  float height = content_height;
  expand_line_box(&height, &baseline, ref_height, ref_baseline);
  // Snap the baseline in device pixels so horizontal stems do not land
  // between pixel rows when logical font metrics have a fractional ascent.
  float device_baseline = baseline * scale;
  float shift = baseline - content_baseline + (roundf(device_baseline) - device_baseline) / scale;
  if (fabsf(shift) > 0.0001f) {
    cairo_translate(raster->cairo, 0.0, shift);
  }
  pango_cairo_show_layout(raster->cairo, raster->layout);
  cairo_surface_flush(raster->surface);
  return true;
}

static void destroy_text_raster(WoxLinuxTextRaster *raster) {
  g_object_unref(raster->layout);
  cairo_destroy(raster->cairo);
  cairo_surface_destroy(raster->surface);
}

int32_t wox_linux_window_measure_text(WoxLinuxWindow *window, const char *text, const char *font_family, float font_size, uint8_t font_weight, uint8_t italic, float *width, float *height, float *baseline, float *carets, int32_t caret_count) {
  if (window == NULL || text == NULL || font_family == NULL || width == NULL || height == NULL || baseline == NULL || font_size <= 0.0f || font_weight >= WOX_FONT_WEIGHT_COUNT || italic > 1 || !g_utf8_validate(text, -1, NULL) || !g_utf8_validate(font_family, -1, NULL)) {
    return -1;
  }
  WoxTextMeasureCall call = {
      .window = window,
      .text = text,
			.font_family = font_family,
      .font_size = font_size,
      .font_weight = font_weight,
      .italic = italic,
      .width = width,
      .height = height,
      .baseline = baseline,
      .carets = carets,
      .caret_count = caret_count,
  };
  return run_on_main_sync(measure_text_main, &call) ? call.result : -1;
}

static void close_main(void *data) {
  WoxWindowCall *call = data;
  if (call->window != NULL && !call->window->closed && call->window->window != NULL) {
    gtk_widget_destroy(call->window->window);
  }
}

int32_t wox_linux_window_close(WoxLinuxWindow *window) {
  if (window == NULL) {
    return -1;
  }
  if (window->closed) {
    return 0;
  }
  WoxWindowCall call = {.window = window};
  return run_on_main_sync(close_main, &call) ? call.result : -1;
}

static int32_t begin_linux_renderer_frame(WoxLinuxWindow *window, WoxLinuxRenderer *renderer, GtkWidget *gl_area, bool force_opaque, float logical_width, float logical_height, float scale, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->closed || renderer == NULL || !linux_gl_area_can_make_current(gl_area) || !renderer->ready || renderer->frame_open || logical_width <= 0.0f || logical_height <= 0.0f || scale <= 0.0f) {
    if (window != NULL) {
      trace_linux_render("event=frame_begin_failed frameId=%llu surface=%s reason=invalid_state closed=%d ready=%d frameOpen=%d logical=%.1fx%.1f scale=%.2f", (unsigned long long)window->trace_frame_id, linux_renderer_name(window, renderer), window->closed, renderer != NULL && renderer->ready, renderer != NULL && renderer->frame_open, logical_width, logical_height, scale);
    }
    return -1;
  }
  wox_linux_note_stage("make-current");
  gtk_gl_area_make_current(GTK_GL_AREA(gl_area));
  wox_linux_note_stage("make-current-done");
  GError *context_error = gtk_gl_area_get_error(GTK_GL_AREA(gl_area));
  if (context_error != NULL) {
    trace_linux_render("event=frame_begin_failed frameId=%llu surface=%s reason=context error=%s", (unsigned long long)window->trace_frame_id, linux_renderer_name(window, renderer), context_error->message);
    return -1;
  }
  gtk_gl_area_attach_buffers(GTK_GL_AREA(gl_area));
  if (renderer->scale > 0.0f && fabsf(renderer->scale - scale) > 0.001f) {
    clear_linux_resource_caches(renderer, true);
    renderer->text_use_serial = 0;
  }
  renderer->logical_width = logical_width;
  renderer->logical_height = logical_height;
  renderer->scale = scale;
  int pixel_width = (int)ceilf(logical_width * scale);
  int pixel_height = (int)ceilf(logical_height * scale);
  glGetIntegerv(GL_DRAW_FRAMEBUFFER_BINDING, &renderer->default_framebuffer);
  bool recreated = false;
  if (!ensure_frame_storage(renderer, pixel_width, pixel_height, &recreated)) {
    if (wox_linux_render_trace_enabled) {
      GLenum framebuffer_status = glCheckFramebufferStatus(GL_FRAMEBUFFER);
      GLenum gl_error = glGetError();
      trace_linux_render("event=frame_begin_failed frameId=%llu surface=%s reason=framebuffer_incomplete size=%dx%d framebufferStatus=%#x glError=%#x", (unsigned long long)window->trace_frame_id, linux_renderer_name(window, renderer), pixel_width, pixel_height, (unsigned int)framebuffer_status, (unsigned int)gl_error);
    }
    glBindFramebuffer(GL_FRAMEBUFFER, renderer->default_framebuffer);
    return -1;
  }
  glBindFramebuffer(GL_FRAMEBUFFER, renderer->frame_framebuffer);
  float clear[4];
  premultiplied_color(red, green, blue, force_opaque ? 255 : alpha, clear);
  glViewport(0, 0, pixel_width, pixel_height);
  glDisable(GL_DEPTH_TEST);
  bool generation_changed = renderer->last_presented_generation == 0 || renderer->last_presented_generation != renderer->context_generation;
  renderer->damage_active = !recreated && !generation_changed && damage_width > 0.0f && damage_height > 0.0f;
  if (renderer->damage_active) {
    int left = (int)floorf(fmaxf(0.0f, damage_x) * scale);
    int right = (int)ceilf(fminf(logical_width, damage_x + damage_width) * scale);
    int top = (int)floorf(fmaxf(0.0f, damage_y) * scale);
    int bottom = (int)ceilf(fminf(logical_height, damage_y + damage_height) * scale);
    renderer->damage_left = left;
    renderer->damage_bottom = pixel_height - bottom;
    renderer->damage_width = (int)fmaxf(0.0f, (float)(right - left));
    renderer->damage_height = (int)fmaxf(0.0f, (float)(bottom - top));
    glEnable(GL_SCISSOR_TEST);
    glScissor(renderer->damage_left, renderer->damage_bottom, renderer->damage_width, renderer->damage_height);
  } else {
    glDisable(GL_SCISSOR_TEST);
  }
  glEnable(GL_BLEND);
  glBlendEquation(GL_FUNC_ADD);
  glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
  glClearColor(clear[0], clear[1], clear[2], clear[3]);
  glClear(GL_COLOR_BUFFER_BIT);
  glBindVertexArray(renderer->vertex_array);
  renderer->frame_open = true;
  renderer->large_image_used = false;
  renderer->clip_active = false;
  reset_linux_drawing_state(renderer);
  if (wox_linux_render_trace_enabled) {
    GLenum framebuffer_status = glCheckFramebufferStatus(GL_FRAMEBUFFER);
    GLenum gl_error = glGetError();
    trace_linux_render(
        "event=frame_begin frameId=%llu surface=%s logical=%.1fx%.1f pixel=%dx%d scale=%.2f damage=%.1f,%.1f %.1fx%.1f damageActive=%d scissor=%d,%d %dx%d recreated=%d generation=%llu lastPresentedGeneration=%llu frameTexture=%u frameFramebuffer=%u defaultFramebuffer=%d framebufferStatus=%#x glError=%#x",
        (unsigned long long)window->trace_frame_id,
        linux_renderer_name(window, renderer),
        logical_width,
        logical_height,
        pixel_width,
        pixel_height,
        scale,
        damage_x,
        damage_y,
        damage_width,
        damage_height,
        renderer->damage_active,
        renderer->damage_left,
        renderer->damage_bottom,
        renderer->damage_width,
        renderer->damage_height,
        recreated,
        (unsigned long long)renderer->context_generation,
        (unsigned long long)renderer->last_presented_generation,
        renderer->frame_texture,
        renderer->frame_framebuffer,
        renderer->default_framebuffer,
        (unsigned int)framebuffer_status,
        (unsigned int)gl_error);
  }
  return 0;
}

int32_t wox_linux_window_per_pixel_alpha(WoxLinuxWindow *window) {
  return window->per_pixel_alpha;
}

int32_t wox_linux_window_begin_frame(WoxLinuxWindow *window, uint64_t frame_id, float logical_width, float logical_height, float scale, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL) {
    return -1;
  }
  window->trace_frame_id = frame_id;
  window->embedded_surface_overlay_active = false;
  window->active_renderer = &window->renderer;
  window->active_gl_area = window->gl_area;
  memset(&window->frame_resource_stats, 0, sizeof(window->frame_resource_stats));
  // Screenshot and recording surfaces must keep the requested clear alpha. Forcing
  // opaque here turns Clear(Color{}) into a black desktop-covering backdrop.
  return begin_linux_renderer_frame(window, window->active_renderer, window->active_gl_area, !window->per_pixel_alpha, logical_width, logical_height, scale, damage_x, damage_y, damage_width, damage_height, red, green, blue, alpha);
}

// Pad shape quads by at least one device pixel in local coordinates so the
// symmetric edge AA ramp is not clipped by the tight bounding box.
static float linux_aa_pad(const WoxLinuxRenderer *renderer) {
  float base = renderer->scale > 0.0f ? 1.0f / renderer->scale : 1.0f;
  const float *m = linux_paint_transform(renderer);
  float sx = hypotf(m[0], m[1]);
  float sy = hypotf(m[2], m[3]);
  float min_axis = fminf(sx, sy);
  if (min_axis > 0.01f && min_axis < 1.0f) {
    return base / min_axis;
  }
  return base;
}

int32_t wox_linux_window_fill_rounded_rect(WoxLinuxWindow *window, float x, float y, float width, float height, float radius, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  if (width <= 0.0f || height <= 0.0f) {
    return 0;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  float color[4];
  premultiplied_color(red, green, blue, alpha, color);
  glUseProgram(renderer->rect_program);
  apply_linux_drawing_state(renderer, renderer->rect_program, NULL, true);
  glUniform2f(renderer->rect_viewport, renderer->logical_width, renderer->logical_height);
  glUniform4f(renderer->rect_bounds, x, y, width, height);
  glUniform4fv(renderer->rect_color, 1, color);
  glUniform1f(renderer->rect_radius, radius);
  glUniform1f(renderer->rect_stroke_width, 0.0f);
  glUniform1f(renderer->rect_aa_pad, linux_aa_pad(renderer));
  glUniform1i(renderer->rect_polygon_count, 0);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  return 0;
}

int32_t wox_linux_window_fill_convex_polygon(WoxLinuxWindow *window, const float *points, int32_t point_count, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  if (points == NULL || point_count < 3 || point_count > 16) {
    return -1;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  float min_x = points[0];
  float max_x = points[0];
  float min_y = points[1];
  float max_y = points[1];
  for (int32_t index = 1; index < point_count; index++) {
    float point_x = points[index * 2];
    float point_y = points[index * 2 + 1];
    min_x = fminf(min_x, point_x);
    max_x = fmaxf(max_x, point_x);
    min_y = fminf(min_y, point_y);
    max_y = fmaxf(max_y, point_y);
  }
  float color[4];
  premultiplied_color(red, green, blue, alpha, color);
  glUseProgram(renderer->rect_program);
  apply_linux_drawing_state(renderer, renderer->rect_program, NULL, true);
  glUniform2f(renderer->rect_viewport, renderer->logical_width, renderer->logical_height);
  glUniform4f(renderer->rect_bounds, min_x, min_y, max_x - min_x, max_y - min_y);
  glUniform4fv(renderer->rect_color, 1, color);
  glUniform1f(renderer->rect_radius, 0.0f);
  glUniform1f(renderer->rect_stroke_width, 0.0f);
  glUniform1f(renderer->rect_aa_pad, linux_aa_pad(renderer));
  glUniform2fv(renderer->rect_polygon, point_count, points);
  glUniform1i(renderer->rect_polygon_count, point_count);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  return 0;
}

// Rasterizes arbitrary (including non-convex) polygons into an A8 coverage mask
// in device pixels so multi-segment fills have analytic AA and zero interior seams.
int32_t wox_linux_window_fill_polygon(WoxLinuxWindow *window, const float *points, int32_t point_count, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  if (points == NULL || point_count < 3) {
    return -1;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  if (alpha == 0 || renderer->frame_width <= 0 || renderer->frame_height <= 0 || renderer->logical_width <= 0.0f || renderer->logical_height <= 0.0f) {
    return 0;
  }
  const float *m = linux_paint_transform(renderer);
  double min_tx = 0.0, max_tx = 0.0, min_ty = 0.0, max_ty = 0.0;
  for (int32_t index = 0; index < point_count; index++) {
    double px = points[index * 2];
    double py = points[index * 2 + 1];
    double tx = m[0] * px + m[2] * py + m[4];
    double ty = m[1] * px + m[3] * py + m[5];
    if (!isfinite(tx) || !isfinite(ty)) {
      return 0;
    }
    if (index == 0) {
      min_tx = max_tx = tx;
      min_ty = max_ty = ty;
    } else {
      min_tx = fmin(min_tx, tx);
      max_tx = fmax(max_tx, tx);
      min_ty = fmin(min_ty, ty);
      max_ty = fmax(max_ty, ty);
    }
  }
  if (max_tx <= min_tx || max_ty <= min_ty) {
    return 0;
  }
  double scale_x = (double)renderer->frame_width / (double)renderer->logical_width;
  double scale_y = (double)renderer->frame_height / (double)renderer->logical_height;
  int px0 = (int)floor(min_tx * scale_x) - 1;
  int py0 = (int)floor(min_ty * scale_y) - 1;
  int px1 = (int)ceil(max_tx * scale_x) + 1;
  int py1 = (int)ceil(max_ty * scale_y) + 1;
  if (px0 < 0) px0 = 0;
  if (py0 < 0) py0 = 0;
  if (px1 > renderer->frame_width) px1 = renderer->frame_width;
  if (py1 > renderer->frame_height) py1 = renderer->frame_height;
  int tex_w = px1 - px0;
  int tex_h = py1 - py0;
  if (tex_w <= 0 || tex_h <= 0) {
    return 0;
  }

  cairo_surface_t *surface = cairo_image_surface_create(CAIRO_FORMAT_A8, tex_w, tex_h);
  if (cairo_surface_status(surface) != CAIRO_STATUS_SUCCESS) {
    cairo_surface_destroy(surface);
    return -1;
  }
  cairo_t *cr = cairo_create(surface);
  cairo_set_antialias(cr, CAIRO_ANTIALIAS_GRAY);
  cairo_set_fill_rule(cr, CAIRO_FILL_RULE_WINDING);
  cairo_translate(cr, -(double)px0, -(double)py0);
  cairo_scale(cr, scale_x, scale_y);
  for (int32_t index = 0; index < point_count; index++) {
    double px = points[index * 2];
    double py = points[index * 2 + 1];
    double tx = m[0] * px + m[2] * py + m[4];
    double ty = m[1] * px + m[3] * py + m[5];
    if (index == 0) {
      cairo_move_to(cr, tx, ty);
    } else {
      cairo_line_to(cr, tx, ty);
    }
  }
  cairo_close_path(cr);
  cairo_set_source_rgba(cr, 1.0, 1.0, 1.0, 1.0);
  cairo_fill(cr);
  cairo_surface_flush(surface);

  const unsigned char *mask_data = cairo_image_surface_get_data(surface);
  int stride = cairo_image_surface_get_stride(surface);
  glActiveTexture(GL_TEXTURE0);
  if (renderer->polygon_mask_texture == 0) {
    glGenTextures(1, &renderer->polygon_mask_texture);
    if (renderer->polygon_mask_texture == 0) {
      cairo_destroy(cr);
      cairo_surface_destroy(surface);
      return -1;
    }
    glBindTexture(GL_TEXTURE_2D, renderer->polygon_mask_texture);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_NEAREST);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_NEAREST);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
    // Swizzle A8 coverage across all four channels so texture_program multiplies
    // premultiplied u_color uniformly by coverage.
    GLint swizzle[4] = {GL_RED, GL_RED, GL_RED, GL_RED};
    glTexParameteriv(GL_TEXTURE_2D, GL_TEXTURE_SWIZZLE_RGBA, swizzle);
  } else {
    glBindTexture(GL_TEXTURE_2D, renderer->polygon_mask_texture);
  }
  int64_t current_area = (int64_t)renderer->polygon_mask_width * renderer->polygon_mask_height;
  int64_t needed_area = (int64_t)tex_w * tex_h;
  bool shrink = current_area > needed_area * 4 && current_area > 65536;
  if (shrink || tex_w > renderer->polygon_mask_width || tex_h > renderer->polygon_mask_height) {
    int alloc_w = shrink ? tex_w : (tex_w > renderer->polygon_mask_width ? tex_w : renderer->polygon_mask_width);
    int alloc_h = shrink ? tex_h : (tex_h > renderer->polygon_mask_height ? tex_h : renderer->polygon_mask_height);
    glTexImage2D(GL_TEXTURE_2D, 0, GL_R8, alloc_w, alloc_h, 0, GL_RED, GL_UNSIGNED_BYTE, NULL);
    renderer->polygon_mask_width = alloc_w;
    renderer->polygon_mask_height = alloc_h;
  }
  glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
  glPixelStorei(GL_UNPACK_ROW_LENGTH, stride);
  glTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, tex_w, tex_h, GL_RED, GL_UNSIGNED_BYTE, mask_data);
  glPixelStorei(GL_UNPACK_ROW_LENGTH, 0);
  glPixelStorei(GL_UNPACK_ALIGNMENT, 4);
  cairo_destroy(cr);
  cairo_surface_destroy(surface);

  float color[4];
  premultiplied_color(red, green, blue, alpha, color);
  glUseProgram(renderer->texture_program);
  // Vertices are already transformed into target coordinates; keep active clip planes.
  apply_linux_drawing_state(renderer, renderer->texture_program, linux_identity_transform, true);
  glUniform2f(renderer->texture_viewport, renderer->logical_width, renderer->logical_height);
  glUniform4f(renderer->texture_bounds, (float)((double)px0 / scale_x), (float)((double)py0 / scale_y), (float)((double)tex_w / scale_x), (float)((double)tex_h / scale_y));
  glUniform4fv(renderer->texture_color, 1, color);
  glUniform1f(renderer->texture_rotation, 0.0f);
  glUniform1f(renderer->texture_radius, 0.0f);
  glUniform4f(renderer->texture_source, 0.0f, 0.0f, (float)tex_w / (float)renderer->polygon_mask_width, (float)tex_h / (float)renderer->polygon_mask_height);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  glBindTexture(GL_TEXTURE_2D, 0);
  return 0;
}

int32_t wox_linux_window_stroke_rounded_rect(WoxLinuxWindow *window, float x, float y, float width, float height, float radius, float stroke_width, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  if (width <= 0.0f || height <= 0.0f || stroke_width <= 0.0f) {
    return 0;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  float color[4];
  premultiplied_color(red, green, blue, alpha, color);
  glUseProgram(renderer->rect_program);
  apply_linux_drawing_state(renderer, renderer->rect_program, NULL, true);
  glUniform2f(renderer->rect_viewport, renderer->logical_width, renderer->logical_height);
  glUniform4f(renderer->rect_bounds, x, y, width, height);
  glUniform4fv(renderer->rect_color, 1, color);
  glUniform1f(renderer->rect_radius, radius);
  glUniform1f(renderer->rect_stroke_width, stroke_width);
  glUniform1f(renderer->rect_aa_pad, linux_aa_pad(renderer));
  glUniform1i(renderer->rect_polygon_count, 0);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  return 0;
}

static bool ensure_owned_texture(GLuint *texture, int *current_width, int *current_height, int width, int height, GLint filter) {
  if (texture == NULL || current_width == NULL || current_height == NULL || width <= 0 || height <= 0) {
    return false;
  }
  if (*texture != 0 && *current_width == width && *current_height == height) {
    glBindTexture(GL_TEXTURE_2D, *texture);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, filter);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, filter);
    return true;
  }
  if (*texture == 0) {
    glGenTextures(1, texture);
    if (*texture == 0) {
      return false;
    }
  }
  glBindTexture(GL_TEXTURE_2D, *texture);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, filter);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, filter);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
  glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA8, width, height, 0, GL_RGBA, GL_UNSIGNED_BYTE, NULL);
  *current_width = width;
  *current_height = height;
  return true;
}

// Capture the physical region before any scroll content is drawn. Nested fades each
// retain their own backdrop, while all drawing stays on the normal frame target.
int32_t wox_linux_window_begin_edge_fade(WoxLinuxWindow *window, float x, float y, float width, float height) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) return -1;
  WoxLinuxRenderer *renderer = window->active_renderer;
  if (renderer->edge_fade_program == 0) {
    renderer->edge_fade_program = create_program(rect_vertex_source, edge_fade_fragment_source);
    if (renderer->edge_fade_program == 0) return -1;
  }
  if (renderer->edge_fades == NULL) renderer->edge_fades = g_array_new(FALSE, TRUE, sizeof(WoxLinuxEdgeFade));
  if (renderer->edge_fade_depth == renderer->edge_fades->len) g_array_set_size(renderer->edge_fades, renderer->edge_fade_depth + 1);
  WoxLinuxEdgeFade *fade = &g_array_index(renderer->edge_fades, WoxLinuxEdgeFade, renderer->edge_fade_depth);
  float bounds[4];
  if (!linux_transformed_rect(renderer, x, y, width, height, fade->polygon, bounds)) return -1;
  memcpy(fade->transform, linux_paint_transform(renderer), sizeof(fade->transform));
  fade->left = (int)fmaxf(0, fminf(renderer->frame_width, floorf(bounds[0] * renderer->scale)));
  int top = (int)fmaxf(0, fminf(renderer->frame_height, floorf(bounds[1] * renderer->scale)));
  int right = (int)fmaxf(fade->left, fminf(renderer->frame_width, ceilf(bounds[2] * renderer->scale)));
  int bottom = (int)fmaxf(top, fminf(renderer->frame_height, ceilf(bounds[3] * renderer->scale)));
  fade->bottom = renderer->frame_height - bottom;
  fade->width = right - fade->left;
  fade->height = bottom - top;
  if (fade->width > 0 && fade->height > 0) {
    glActiveTexture(GL_TEXTURE0);
    if (!ensure_owned_texture(&fade->before, &fade->before_width, &fade->before_height, fade->width, fade->height, GL_NEAREST) ||
        !ensure_owned_texture(&fade->after, &fade->after_width, &fade->after_height, fade->width, fade->height, GL_NEAREST)) return -1;
    glBindTexture(GL_TEXTURE_2D, fade->before);
    glCopyTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, fade->left, fade->bottom, fade->width, fade->height);
    glBindTexture(GL_TEXTURE_2D, 0);
  }
  renderer->edge_fade_depth++;
  return wox_linux_window_clear_clip(window);
}

// Interpolate premultiplied composites: this is equivalent to masking an isolated
// content layer over its original backdrop, including when that backdrop has alpha.
static int32_t end_composite_layer(WoxLinuxWindow *window, float x, float y, float width, float height, float top, float bottom, float opacity) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) return -1;
  WoxLinuxRenderer *renderer = window->active_renderer;
  if (renderer->edge_fade_depth == 0) return -1;
  WoxLinuxEdgeFade *fade = &g_array_index(renderer->edge_fades, WoxLinuxEdgeFade, --renderer->edge_fade_depth);
  if (wox_linux_window_clear_clip(window) != 0) return -1;
  if (fade->width == 0 || fade->height == 0) return 0;
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, fade->after);
  glCopyTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, fade->left, fade->bottom, fade->width, fade->height);
  glBindTexture(GL_TEXTURE_2D, fade->before);
  glActiveTexture(GL_TEXTURE1);
  glBindTexture(GL_TEXTURE_2D, fade->after);
  GLuint program = renderer->edge_fade_program;
  glUseProgram(program);
  apply_linux_drawing_state(renderer, program, fade->transform, true);
  glUniform1i(glGetUniformLocation(program, "u_before"), 0);
  glUniform1i(glGetUniformLocation(program, "u_after"), 1);
  glUniform2f(glGetUniformLocation(program, "u_viewport"), renderer->logical_width, renderer->logical_height);
  glUniform4f(glGetUniformLocation(program, "u_rect"), x, y, width, height);
  glUniform2f(glGetUniformLocation(program, "u_origin"), fade->left, fade->bottom);
  glUniform2f(glGetUniformLocation(program, "u_fades"), top, bottom);
  glUniform1f(glGetUniformLocation(program, "u_opacity"), opacity);
  glBindVertexArray(renderer->vertex_array);
  // The shader already includes the backdrop; blending it again would change glass alpha.
  glDisable(GL_BLEND);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  glEnable(GL_BLEND);
  glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
  glBindTexture(GL_TEXTURE_2D, 0);
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, 0);
  return 0;
}

int32_t wox_linux_window_end_edge_fade(WoxLinuxWindow *window, float x, float y, float width, float height, float top, float bottom) {
  return end_composite_layer(window, x, y, width, height, top, bottom, 1);
}

int32_t wox_linux_window_end_opacity(WoxLinuxWindow *window, float x, float y, float width, float height, float opacity) {
  return end_composite_layer(window, x, y, width, height, 0, 0, opacity);
}

static bool ensure_blur_programs(WoxLinuxRenderer *renderer) {
  if (renderer == NULL || renderer->blur_unavailable) {
    return false;
  }
  if (renderer->blur_program != 0 && renderer->blur_blit_program != 0 && renderer->blur_compose_program != 0) {
    if (renderer->blur_framebuffer == 0) glGenFramebuffers(1, &renderer->blur_framebuffer);
    return renderer->blur_framebuffer != 0;
  }
  renderer->blur_program = create_program(blur_vertex_source, blur_fragment_source);
  renderer->blur_blit_program = create_program(blur_vertex_source, blit_fragment_source);
  renderer->blur_compose_program = create_program(rect_vertex_source, compose_fragment_source);
  if (renderer->blur_program == 0 || renderer->blur_blit_program == 0 || renderer->blur_compose_program == 0) {
    if (renderer->blur_program != 0) {
      glDeleteProgram(renderer->blur_program);
    }
    if (renderer->blur_blit_program != 0) {
      glDeleteProgram(renderer->blur_blit_program);
    }
    if (renderer->blur_compose_program != 0) {
      glDeleteProgram(renderer->blur_compose_program);
    }
    renderer->blur_program = 0;
    renderer->blur_blit_program = 0;
    renderer->blur_compose_program = 0;
    renderer->blur_unavailable = true;
    return false;
  }
  if (renderer->blur_framebuffer == 0) {
    glGenFramebuffers(1, &renderer->blur_framebuffer);
  }
  renderer->blur_size = glGetUniformLocation(renderer->blur_program, "u_size");
  renderer->blit_size = glGetUniformLocation(renderer->blur_blit_program, "u_size");
  renderer->compose_blur_size = glGetUniformLocation(renderer->blur_compose_program, "u_blur_size");
  renderer->blur_direction = glGetUniformLocation(renderer->blur_program, "u_direction");
  renderer->blur_sigma = glGetUniformLocation(renderer->blur_program, "u_sigma");
  renderer->compose_viewport = glGetUniformLocation(renderer->blur_compose_program, "u_viewport");
  renderer->compose_rect = glGetUniformLocation(renderer->blur_compose_program, "u_rect");
  renderer->compose_radius = glGetUniformLocation(renderer->blur_compose_program, "u_radius");
  renderer->compose_source = glGetUniformLocation(renderer->blur_compose_program, "u_source");
  renderer->compose_scale = glGetUniformLocation(renderer->blur_compose_program, "u_scale");
  renderer->compose_brightness = glGetUniformLocation(renderer->blur_compose_program, "u_brightness");
  renderer->compose_saturation = glGetUniformLocation(renderer->blur_compose_program, "u_saturation");
  glUseProgram(renderer->blur_program);
  glUniform1i(glGetUniformLocation(renderer->blur_program, "u_texture"), 0);
  glUseProgram(renderer->blur_blit_program);
  glUniform1i(glGetUniformLocation(renderer->blur_blit_program, "u_texture"), 0);
  glUseProgram(renderer->blur_compose_program);
  glUniform1i(glGetUniformLocation(renderer->blur_compose_program, "u_original"), 0);
  glUniform1i(glGetUniformLocation(renderer->blur_compose_program, "u_blurred"), 1);
  glUseProgram(0);
  return renderer->blur_framebuffer != 0;
}

static void restore_frame_target(WoxLinuxRenderer *renderer, const GLint viewport[4], const GLint scissor_box[4], GLboolean scissor_enabled) {
  glBindFramebuffer(GL_FRAMEBUFFER, renderer->frame_framebuffer);
  glViewport(viewport[0], viewport[1], viewport[2], viewport[3]);
  if (scissor_enabled) {
    glEnable(GL_SCISSOR_TEST);
    glScissor(scissor_box[0], scissor_box[1], scissor_box[2], scissor_box[3]);
  } else {
    glDisable(GL_SCISSOR_TEST);
  }
  glEnable(GL_BLEND);
  glBlendEquation(GL_FUNC_ADD);
  glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
  glActiveTexture(GL_TEXTURE1);
  glBindTexture(GL_TEXTURE_2D, 0);
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, 0);
}

// Grow physical storage independently from the active viewport. Shaders
// restrict sampling to the current panel, including after a larger panel.
static bool ensure_blur_texture(GLuint *texture, int *capacity_width, int *capacity_height, int width, int height) {
  return ensure_owned_texture(texture, capacity_width, capacity_height, MAX(width, *capacity_width), MAX(height, *capacity_height), GL_LINEAR);
}

static bool bind_texture_as_blur_target(WoxLinuxRenderer *renderer, GLuint texture, int width, int height) {
  glBindFramebuffer(GL_FRAMEBUFFER, renderer->blur_framebuffer);
  glFramebufferTexture2D(GL_FRAMEBUFFER, GL_COLOR_ATTACHMENT0, GL_TEXTURE_2D, texture, 0);
  if (glCheckFramebufferStatus(GL_FRAMEBUFFER) != GL_FRAMEBUFFER_COMPLETE) {
    return false;
  }
  glViewport(0, 0, width, height);
  glDisable(GL_SCISSOR_TEST);
  glDisable(GL_BLEND);
  return true;
}

// blur_floating_material_backdrop replaces the pixels inside the rounded surface with a
// blurred copy of what the frame has drawn there so far. The copy is downsampled, run
// through a separable Gaussian, then written back through a rounded mask so the corners
// of the bounding box keep their sharp pixels. Failure leaves the target as it was.
static bool blur_floating_material_backdrop(WoxLinuxRenderer *renderer, float x, float y, float width, float height, float radius, float blur_sigma, float blur_margin, float brightness, float saturation) {
  if (renderer == NULL || renderer->software_gl || renderer->frame_texture == 0 || (blur_sigma <= 0.0f && brightness == 1.0f && saturation == 1.0f)) {
    return false;
  }
  if (!ensure_blur_programs(renderer)) {
    return false;
  }
  const float scale = renderer->scale;
  const int frame_width = renderer->frame_width;
  const int frame_height = renderer->frame_height;
  float points[8], bounds[4];
  if (!linux_transformed_rect(renderer, x, y, width, height, points, bounds)) return false;
  // Clamp physical bounds before integer conversion, including far-offscreen maps.
  int left = (int)fmaxf(0, fminf(frame_width, floorf((bounds[0] - blur_margin) * scale)));
  int top = (int)fmaxf(0, fminf(frame_height, floorf((bounds[1] - blur_margin) * scale)));
  int right = (int)fmaxf(0, fminf(frame_width, ceilf((bounds[2] + blur_margin) * scale)));
  int bottom = (int)fmaxf(0, fminf(frame_height, ceilf((bounds[3] + blur_margin) * scale)));
  const int copy_width = right - left;
  const int copy_height = bottom - top;
  if (copy_width <= 0 || copy_height <= 0 || copy_width > 4096 || copy_height > 4096) {
    return false;
  }
  const int gl_bottom = frame_height - bottom;
  const float physical_sigma = blur_sigma * scale;
  int factor = 4;
  if (physical_sigma < 4.0f) {
    factor = 1;
  } else if (physical_sigma < 8.0f) {
    factor = 2;
  }
  // Keep the three-sigma kernel inside the shader tap budget at high DPI.
  factor = MAX(factor, (int)ceilf(physical_sigma / 10.0f));
  int down_width = copy_width / factor;
  int down_height = copy_height / factor;
  if (down_width < 1) {
    down_width = 1;
  }
  if (down_height < 1) {
    down_height = 1;
  }
  const float pass_sigma = physical_sigma / (float)factor;

  GLint viewport[4];
  GLint scissor_box[4];
  glGetIntegerv(GL_VIEWPORT, viewport);
  glGetIntegerv(GL_SCISSOR_BOX, scissor_box);
  const GLboolean scissor_enabled = glIsEnabled(GL_SCISSOR_TEST);

  if (!ensure_blur_texture(&renderer->blur_source_texture, &renderer->blur_source_width, &renderer->blur_source_height, copy_width, copy_height)) {
    return false;
  }
  glBindFramebuffer(GL_FRAMEBUFFER, renderer->frame_framebuffer);
  glBindTexture(GL_TEXTURE_2D, renderer->blur_source_texture);
  glCopyTexSubImage2D(GL_TEXTURE_2D, 0, 0, 0, left, gl_bottom, copy_width, copy_height);

  if (!ensure_blur_texture(&renderer->blur_ping_texture, &renderer->blur_ping_width, &renderer->blur_ping_height, down_width, down_height) ||
      !ensure_blur_texture(&renderer->blur_pong_texture, &renderer->blur_pong_width, &renderer->blur_pong_height, down_width, down_height)) {
    restore_frame_target(renderer, viewport, scissor_box, scissor_enabled);
    return false;
  }

  glBindVertexArray(renderer->vertex_array);
  if (!bind_texture_as_blur_target(renderer, renderer->blur_ping_texture, down_width, down_height)) {
    restore_frame_target(renderer, viewport, scissor_box, scissor_enabled);
    return false;
  }
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, renderer->blur_source_texture);
  glUseProgram(renderer->blur_blit_program);
  glUniform2f(renderer->blit_size, copy_width, copy_height);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);

  if (!bind_texture_as_blur_target(renderer, renderer->blur_pong_texture, down_width, down_height)) {
    restore_frame_target(renderer, viewport, scissor_box, scissor_enabled);
    return false;
  }
  glBindTexture(GL_TEXTURE_2D, renderer->blur_ping_texture);
  glUseProgram(renderer->blur_program);
  glUniform2i(renderer->blur_size, down_width, down_height);
  glUniform2f(renderer->blur_direction, 1.0f, 0.0f);
  glUniform1f(renderer->blur_sigma, pass_sigma);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);

  if (!bind_texture_as_blur_target(renderer, renderer->blur_ping_texture, down_width, down_height)) {
    restore_frame_target(renderer, viewport, scissor_box, scissor_enabled);
    return false;
  }
  glBindTexture(GL_TEXTURE_2D, renderer->blur_pong_texture);
  glUniform2f(renderer->blur_direction, 0.0f, 1.0f);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);

  restore_frame_target(renderer, viewport, scissor_box, scissor_enabled);
  glBlendFunc(GL_ONE, GL_ZERO);
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, renderer->blur_source_texture);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_NEAREST);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_NEAREST);
  glActiveTexture(GL_TEXTURE1);
  glBindTexture(GL_TEXTURE_2D, renderer->blur_ping_texture);
  glUseProgram(renderer->blur_compose_program);
  apply_linux_drawing_state(renderer, renderer->blur_compose_program, NULL, true);
  glUniform2f(renderer->compose_viewport, renderer->logical_width, renderer->logical_height);
  glUniform4f(renderer->compose_rect, x, y, width, height);
  glUniform1f(renderer->compose_radius, radius);
  glUniform2f(renderer->compose_blur_size, down_width, down_height);
  glUniform4f(renderer->compose_source, (float)left, (float)top, (float)copy_width, (float)copy_height);
  glUniform1f(renderer->compose_scale, scale);
  glUniform1f(renderer->compose_brightness, brightness);
  glUniform1f(renderer->compose_saturation, saturation);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  glActiveTexture(GL_TEXTURE1);
  glBindTexture(GL_TEXTURE_2D, 0);
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, 0);
  glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
  return true;
}

// wox_linux_window_floating_material realises DisplayList.FloatingMaterial on Linux: blur
// the main surface under the rounded rectangle in place, then paint the theme tint and
// hairline edge over it. The overlay surface holds nothing beneath the panel to sample
// (WebView pixels are a sibling compositor layer), so overlay tints drop transparency.
// Software GL would convolve on the CPU every repaint and keeps the authored alpha over
// the unblurred Go pixels already in the buffer.
int32_t wox_linux_window_floating_material(WoxLinuxWindow *window, float x, float y, float width, float height, float radius, float blur_sigma, float blur_margin, float brightness, float saturation, uint8_t tint_red, uint8_t tint_green, uint8_t tint_blue, uint8_t tint_alpha, uint8_t edge_red, uint8_t edge_green, uint8_t edge_blue, uint8_t edge_alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  if (width <= 0.0f || height <= 0.0f) {
    return 0;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  if (renderer == &window->renderer && !renderer->software_gl && (blur_sigma > 0.0f || brightness != 1.0f || saturation != 1.0f)) {
    blur_floating_material_backdrop(renderer, x, y, width, height, radius, blur_sigma, blur_margin, brightness, saturation);
  }
  if (window->embedded_surface_overlay_active && tint_alpha != 0) {
    tint_alpha = 255;
  }
  if (tint_alpha != 0) {
    int32_t result = wox_linux_window_fill_rounded_rect(window, x, y, width, height, radius, tint_red, tint_green, tint_blue, tint_alpha);
    if (result != 0) {
      return result;
    }
  }
  if (edge_alpha != 0) {
    return wox_linux_window_stroke_rounded_rect(window, x, y, width, height, radius, 1.0f, edge_red, edge_green, edge_blue, edge_alpha);
  }
  return 0;
}

// draw_text_texture preserves Cairo's device-pixel coverage instead of squeezing
// the rounded raster back into the fractional layout slot. Translation-only
// text also snaps in target pixels; filtering a raster at a fractional origin
// otherwise applies a second antialiasing pass. Keep other transforms continuous.
static void draw_text_texture(WoxLinuxRenderer *renderer, float x, float y, int pixel_width, int pixel_height, const float color[4]) {
  const float *m = linux_paint_transform(renderer);
  if (m[0] == 1.0f && m[1] == 0.0f && m[2] == 0.0f && m[3] == 1.0f) {
    x = roundf((x + m[4]) * renderer->scale) / renderer->scale - m[4];
    y = roundf((y + m[5]) * renderer->scale) / renderer->scale - m[5];
  }
  draw_bound_texture(renderer, x, y, pixel_width / renderer->scale, pixel_height / renderer->scale, 0.0f, 0.0f, color);
}

// trace_text_raster samples the resolved font and Cairo options for machines
// whose font configuration differs. Bound the samples and omit query contents.
static void trace_text_raster(WoxLinuxRenderer *renderer, WoxLinuxTextRaster *raster, const char *family, float font_size, float x, float y, float width, float height, int pixel_width, int pixel_height) {
  if (!wox_linux_render_trace_enabled || renderer->text_trace_count >= 8) {
    return;
  }
  renderer->text_trace_count++;
  PangoLayoutLine *line = pango_layout_get_line_readonly(raster->layout, 0);
  PangoGlyphItem *run = line != NULL && line->runs != NULL ? line->runs->data : NULL;
  PangoFont *font = run != NULL ? run->item->analysis.font : NULL;
  PangoFontDescription *description = font != NULL ? pango_font_describe(font) : NULL;
  char *resolved = description != NULL ? pango_font_description_to_string(description) : NULL;
  cairo_font_options_t *options = cairo_font_options_create();
  if (font != NULL && PANGO_IS_CAIRO_FONT(font)) {
    cairo_scaled_font_t *scaled = pango_cairo_font_get_scaled_font(PANGO_CAIRO_FONT(font));
    if (scaled != NULL) {
      cairo_scaled_font_get_font_options(scaled, options);
    }
  }
  // Fontconfig can supply LCD coverage while Cairo still reports DEFAULT.
  // Inspect the raster too so the trace distinguishes actual channel coverage.
  unsigned non_gray_pixels = 0;
  unsigned char *pixels = cairo_image_surface_get_data(raster->surface);
  int stride = cairo_image_surface_get_stride(raster->surface);
  for (int row = 0; row < pixel_height; row++) {
    const uint32_t *values = (const uint32_t *)(pixels + (size_t)row * stride);
    for (int column = 0; column < pixel_width; column++) {
      uint32_t value = values[column];
      if (((value >> 16) & 255) != ((value >> 8) & 255) || ((value >> 8) & 255) != (value & 255)) {
        non_gray_pixels++;
      }
    }
  }
  const float *m = linux_paint_transform(renderer);
  trace_linux_render(
      "event=text_raster family=%s firstFont=%s fontSize=%.3f scale=%.3f logical=%.3f,%.3f %.3fx%.3f raster=%dx%d transform=[%.3f %.3f %.3f %.3f %.3f %.3f] cairoAntialias=%d cairoSubpixelOrder=%d cairoHintStyle=%d cairoHintMetrics=%d nonGrayPixels=%u",
      family, resolved != NULL ? resolved : "unknown", font_size, renderer->scale, x, y, width, height, pixel_width, pixel_height,
      m[0], m[1], m[2], m[3], m[4], m[5], cairo_font_options_get_antialias(options), cairo_font_options_get_subpixel_order(options),
      cairo_font_options_get_hint_style(options), cairo_font_options_get_hint_metrics(options), non_gray_pixels);
  cairo_font_options_destroy(options);
  g_free(resolved);
  if (description != NULL) {
    pango_font_description_free(description);
  }
}

int32_t wox_linux_window_draw_text(WoxLinuxWindow *window, const char *text, const char *font_family, float x, float y, float width, float height, float font_size, uint8_t font_weight, uint8_t italic, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open || text == NULL || font_family == NULL || italic > 1) {
    return -1;
  }
  if (text[0] == '\0' || width <= 0.0f || height <= 0.0f || font_size <= 0.0f) {
    return 0;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  int pixel_width = (int)ceilf(width * renderer->scale);
  int pixel_height = (int)ceilf(height * renderer->scale);
  if (pixel_width <= 0 || pixel_height <= 0 || pixel_width > 16384 || pixel_height > 16384) {
    return -1;
  }
  const char *family = font_family[0] == '\0' ? "Sans" : font_family;
  size_t text_len = strlen(text);
  bool cacheable = text_len <= WOX_LINUX_TEXT_CACHE_MAX_CHARS;
  uint64_t hash = 0;
  WoxLinuxTextCacheEntry *cached = NULL;
  if (cacheable) {
    hash = linux_text_cache_hash(text, family, font_size, font_weight, italic, renderer->scale, pixel_width, pixel_height);
    cached = find_cached_gl_text(renderer, hash, text, family, font_size, font_weight, italic, renderer->scale, pixel_width, pixel_height);
  }
  float color[4];
  premultiplied_color(red, green, blue, alpha, color);
  if (cached != NULL) {
    glActiveTexture(GL_TEXTURE0);
    glBindTexture(GL_TEXTURE_2D, cached->texture);
    draw_text_texture(renderer, x, y, pixel_width, pixel_height, color);
    window->frame_resource_stats.cache_hits++;
    return 0;
  }

  WoxLinuxTextRaster raster;
  if (!rasterize_text_line(&raster, text, family, font_size, font_weight, italic, renderer->scale, pixel_width, pixel_height)) {
    return -1;
  }
  trace_text_raster(renderer, &raster, family, font_size, x, y, width, height, pixel_width, pixel_height);

  GLuint texture = upload_gl_texture(pixel_width, pixel_height, GL_BGRA, cairo_image_surface_get_data(raster.surface), 0);
  if (texture == 0) {
    destroy_text_raster(&raster);
    return -1;
  }
  window->frame_resource_stats.text_rasterizations++;
  bool cached_texture = false;
  if (cacheable) {
    uint64_t byte_size = (uint64_t)pixel_width * (uint64_t)pixel_height * 4ULL;
    cached_texture = cache_gl_text(renderer, hash, text, family, font_size, font_weight, italic, renderer->scale, pixel_width, pixel_height, byte_size, texture, true, &window->frame_resource_stats.cache_evictions);
  }
  draw_text_texture(renderer, x, y, pixel_width, pixel_height, color);
  if (!cached_texture) {
    glDeleteTextures(1, &texture);
  }

  destroy_text_raster(&raster);
  return 0;
}

int32_t wox_linux_window_draw_image(WoxLinuxWindow *window, uint64_t image_id, const uint8_t *pixels, int32_t image_width, int32_t image_height, int32_t row_stride, float x, float y, float width, float height, float rotation_radians, float corner_radius, float source_x, float source_y, float source_width, float source_height) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open || pixels == NULL || image_width <= 0 || image_height <= 0 || row_stride < image_width * 4 || width <= 0.0f || height <= 0.0f) {
    return -1;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  float color[4];
  premultiplied_color(255, 255, 255, 255, color);
  uint64_t image_bytes = (uint64_t)row_stride * (uint64_t)image_height;
  bool large_image = image_bytes > wox_linux_image_cache_max_entry_bytes;
  // Lookup is deliberately not gated on cache_large_images: that flag governs admission only, so a
  // slot already holding this image keeps serving hits while an alternating image churns candidacy.
  if (large_image && renderer->cached_large_image_id == image_id &&
      renderer->cached_large_image != 0 && renderer->cached_large_image_generation == renderer->context_generation) {
    glActiveTexture(GL_TEXTURE0);
    renderer->large_image_used = true;
    glBindTexture(GL_TEXTURE_2D, renderer->cached_large_image);
    draw_bound_texture_region(renderer, x, y, width, height, rotation_radians, corner_radius, color, source_x / image_width, source_y / image_height, source_width / image_width, source_height / image_height);
    window->frame_resource_stats.cache_hits++;
    return 0;
  }
  WoxLinuxImageCacheEntry *cached = !large_image && image_id != 0 ? find_cached_gl_image(renderer, image_id) : NULL;
  if (cached != NULL) {
    glActiveTexture(GL_TEXTURE0);
    glBindTexture(GL_TEXTURE_2D, cached->texture);
    draw_bound_texture_region(renderer, x, y, width, height, rotation_radians, corner_radius, color, source_x / image_width, source_y / image_height, source_width / image_width, source_height / image_height);
    window->frame_resource_stats.cache_hits++;
    return 0;
  }
  int64_t create_start = linux_monotonic_nanos();
  GLuint texture = upload_gl_texture(image_width, image_height, GL_RGBA, pixels, row_stride / 4);
  if (texture == 0) {
    return -1;
  }
  window->frame_resource_stats.image_creates++;
  window->frame_resource_stats.image_uploads++;
  bool cached_texture = false;
  if (large_image) {
    note_large_image_create(window, image_id, linux_monotonic_nanos() - create_start);
    if (window->cache_large_images && image_id != 0 && image_bytes <= wox_linux_large_image_max_bytes) {
      clear_cached_large_image(renderer, true);
      renderer->large_image_used = true;
      renderer->cached_large_image = texture;
      renderer->cached_large_image_id = image_id;
      renderer->cached_large_image_bytes = image_bytes;
      renderer->cached_large_image_generation = renderer->context_generation;
      cached_texture = true;
    }
  } else {
    cached_texture = image_id != 0 && cache_gl_image(renderer, image_id, image_bytes, texture, true, &window->frame_resource_stats.cache_evictions);
  }
  draw_bound_texture_region(renderer, x, y, width, height, rotation_radians, corner_radius, color, source_x / image_width, source_y / image_height, source_width / image_width, source_height / image_height);
  if (!cached_texture) {
    glDeleteTextures(1, &texture);
  }
  return 0;
}

// logical_pixel_bound maps a clip edge to a device pixel. Edges that already lie on a
// pixel stay there; floor/ceil of a value that is 1 ulp off an integer otherwise grows
// the scissor by a pixel and lets a border tile paint over the corner joint.
static int logical_pixel_bound(float logical, float scale, bool upper) {
  float pixel = logical * scale;
  float nearest = roundf(pixel);
  if (fabsf(pixel - nearest) <= 0.02f) {
    return (int)lrintf(nearest);
  }
  return upper ? (int)ceilf(pixel) : (int)floorf(pixel);
}

int32_t wox_linux_window_set_clip_rect(WoxLinuxWindow *window, float x, float y, float width, float height) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  float left = fmaxf(0.0f, fminf(renderer->logical_width, x));
  float top = fmaxf(0.0f, fminf(renderer->logical_height, y));
  float right = fmaxf(left, fminf(renderer->logical_width, x + fmaxf(0.0f, width)));
  float bottom = fmaxf(top, fminf(renderer->logical_height, y + fmaxf(0.0f, height)));
  int pixel_left = logical_pixel_bound(left, renderer->scale, false);
  int pixel_right = logical_pixel_bound(right, renderer->scale, true);
  int pixel_top = logical_pixel_bound(top, renderer->scale, false);
  int pixel_bottom = logical_pixel_bound(bottom, renderer->scale, true);
  int framebuffer_height = (int)ceilf(renderer->logical_height * renderer->scale);
  int scissor_left = pixel_left;
  int scissor_bottom = framebuffer_height - pixel_bottom;
  int scissor_right = pixel_right;
  int scissor_top = framebuffer_height - pixel_top;
  if (renderer->damage_active) {
    scissor_left = fmax(scissor_left, renderer->damage_left);
    scissor_bottom = fmax(scissor_bottom, renderer->damage_bottom);
    scissor_right = fmin(scissor_right, renderer->damage_left + renderer->damage_width);
    scissor_top = fmin(scissor_top, renderer->damage_bottom + renderer->damage_height);
  }
  glEnable(GL_SCISSOR_TEST);
  glScissor(scissor_left, scissor_bottom, (int)fmaxf(0.0f, (float)(scissor_right - scissor_left)), (int)fmaxf(0.0f, (float)(scissor_top - scissor_bottom)));
  renderer->clip_active = true;
  renderer->clip_x = left;
  renderer->clip_y = top;
  renderer->clip_width = right - left;
  renderer->clip_height = bottom - top;
  if (renderer->clip_points != NULL) g_array_set_size(renderer->clip_points, 0);
  return rebuild_linux_clip(renderer);
}

int32_t wox_linux_window_clear_clip(WoxLinuxWindow *window) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) {
    return -1;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  renderer->clip_active = false;
  if (renderer->damage_active) {
    glEnable(GL_SCISSOR_TEST);
    glScissor(renderer->damage_left, renderer->damage_bottom, renderer->damage_width, renderer->damage_height);
  } else {
    glDisable(GL_SCISSOR_TEST);
  }
  if (renderer->clip_points != NULL) g_array_set_size(renderer->clip_points, 0);
  return rebuild_linux_clip(renderer);
}

// Command transforms affect paint only; clips already describe target coordinates.
int32_t wox_linux_window_set_transform(WoxLinuxWindow *window, float a, float b, float c, float d, float tx, float ty) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open) return -1;
  WoxLinuxRenderer *renderer = window->active_renderer;
  float matrix[6] = {a, b, c, d, tx, ty};
  for (int i = 0; i < 6; i++) if (!isfinite(matrix[i]) || !isfinite(matrix[i] * renderer->scale)) return -1;
  memcpy(renderer->transform, matrix, sizeof(matrix));
  renderer->transform_initialized = true;
  return 0;
}

// Keep scissor as a coarse damage bound and use half-planes for the exact silhouette.
int32_t wox_linux_window_set_clip_polygon(WoxLinuxWindow *window, const float *points, int32_t count) {
  if (window == NULL || window->active_renderer == NULL || !window->active_renderer->frame_open || points == NULL || count < 3) return -1;
  float left = points[0], top = points[1], right = points[0], bottom = points[1];
  for (int32_t i = 0; i < count; i++) {
    float x = points[2*i], y = points[2*i+1];
    if (!isfinite(x) || !isfinite(y)) return -1;
    left = fminf(left, x); top = fminf(top, y);
    right = fmaxf(right, x); bottom = fmaxf(bottom, y);
  }
  int32_t result = wox_linux_window_set_clip_rect(window, left, top, right - left, bottom - top);
  if (result != 0) return result;
  WoxLinuxRenderer *renderer = window->active_renderer;
  if (renderer->clip_points == NULL) renderer->clip_points = g_array_new(FALSE, FALSE, sizeof(float));
  g_array_append_vals(renderer->clip_points, points, (unsigned)count * 2);
  return rebuild_linux_clip(renderer);
}

// wox_linux_window_trace_encode separates draw-command failures from the following framebuffer blit.
void wox_linux_window_trace_encode(WoxLinuxWindow *window) {
  if (!wox_linux_render_trace_enabled || window == NULL || window->active_renderer == NULL) {
    return;
  }
  WoxLinuxRenderer *renderer = window->active_renderer;
  GLenum framebuffer_status = glCheckFramebufferStatus(GL_FRAMEBUFFER);
  GLenum gl_error = glGetError();
  trace_linux_render("event=frame_encode frameId=%llu surface=%s framebuffer=%u framebufferStatus=%#x glError=%#x", (unsigned long long)window->trace_frame_id, linux_renderer_name(window, renderer), renderer->frame_framebuffer, (unsigned int)framebuffer_status, (unsigned int)gl_error);
}

static int32_t finish_linux_renderer_frame(WoxLinuxWindow *window, WoxLinuxRenderer *renderer) {
  if (renderer == NULL || !renderer->frame_open) {
    if (window != NULL) {
      trace_linux_render("event=frame_finish_failed frameId=%llu surface=%s reason=frame_not_open", (unsigned long long)window->trace_frame_id, linux_renderer_name(window, renderer));
    }
    return -1;
  }
  glBindVertexArray(0);
  glUseProgram(0);
  glDisable(GL_SCISSOR_TEST);
  glBindFramebuffer(GL_READ_FRAMEBUFFER, renderer->frame_framebuffer);
  GLenum read_status = GL_FRAMEBUFFER_COMPLETE;
  if (wox_linux_render_trace_enabled) {
    read_status = glCheckFramebufferStatus(GL_READ_FRAMEBUFFER);
  }
  glBindFramebuffer(GL_DRAW_FRAMEBUFFER, renderer->default_framebuffer);
  GLenum draw_status = GL_FRAMEBUFFER_COMPLETE;
  if (wox_linux_render_trace_enabled) {
    draw_status = glCheckFramebufferStatus(GL_DRAW_FRAMEBUFFER);
  }
  compose_linux_frame(window, renderer, renderer->default_framebuffer);
  glFlush();
  renderer->edge_fade_depth = 0;
  renderer->frame_open = false;
  finish_large_image_frame(renderer);
  renderer->last_presented_generation = renderer->context_generation;
  if (wox_linux_render_trace_enabled) {
    GLenum gl_error = glGetError();
    trace_linux_render("event=frame_finish frameId=%llu surface=%s size=%dx%d frameFramebuffer=%u defaultFramebuffer=%d readStatus=%#x drawStatus=%#x generation=%llu glError=%#x", (unsigned long long)window->trace_frame_id, linux_renderer_name(window, renderer), renderer->frame_width, renderer->frame_height, renderer->frame_framebuffer, renderer->default_framebuffer, (unsigned int)read_status, (unsigned int)draw_status, (unsigned long long)renderer->context_generation, (unsigned int)gl_error);
  }
  return 0;
}

int32_t wox_linux_window_begin_embedded_surface_overlay(WoxLinuxWindow *window) {
  if (window == NULL || window->active_renderer != &window->renderer || !window->renderer.frame_open) {
    return -1;
  }
  // X11 child GL windows cannot alpha-blend a transparent overlay above the
  // main surface and native WebView. Keep drawing the upper layer on the main
  // surface; the WebView shape cuts out Wox floating panels instead.
  if (window->single_overlay_surface) {
    return 0;
  }
  WoxLinuxRenderer *background = &window->renderer;
  bool restore_clip = background->clip_active;
  float clip_x = background->clip_x;
  float clip_y = background->clip_y;
  float clip_width = background->clip_width;
  float clip_height = background->clip_height;
  float transform[6];
  memcpy(transform, linux_paint_transform(background), sizeof(transform));
  GArray *clip = NULL;
  if (background->clip_points != NULL && background->clip_points->len > 0) {
    clip = g_array_sized_new(FALSE, FALSE, sizeof(float), background->clip_points->len);
    g_array_append_vals(clip, background->clip_points->data, background->clip_points->len);
  }
  int32_t result = finish_linux_renderer_frame(window, background);
  if (result != 0) {
    if (clip != NULL) g_array_free(clip, TRUE);
    return result;
  }
  window->active_renderer = &window->overlay_renderer;
  window->active_gl_area = window->overlay_gl_area;
  result = begin_linux_renderer_frame(window, window->active_renderer, window->active_gl_area, false, background->logical_width, background->logical_height, background->scale, 0.0f, 0.0f, 0.0f, 0.0f, 0, 0, 0, 0);
  if (result != 0) {
    if (clip != NULL) g_array_free(clip, TRUE);
    return result;
  }
  window->embedded_surface_overlay_active = true;
  window->overlay_has_content = true;
  result = wox_linux_window_set_transform(window, transform[0], transform[1], transform[2], transform[3], transform[4], transform[5]);
  if (result == 0 && clip != NULL) {
    result = wox_linux_window_set_clip_polygon(window, (float *)clip->data, clip->len / 2);
  } else if (result == 0 && restore_clip) {
    result = wox_linux_window_set_clip_rect(window, clip_x, clip_y, clip_width, clip_height);
  }
  if (clip != NULL) g_array_free(clip, TRUE);
  return result;
}

// linux_present_overlay_idle runs after GtkGLArea::render returns. queue_render
// or make_current on the overlay from inside the background render signal blocks
// in glXMakeCurrent: X waits for the outer frame, and that frame waits for X.
// The launcher smoke hit this while the window height was still catching up.
static gboolean linux_present_overlay_idle(gpointer data) {
  WoxLinuxWindow *window = data;
  window->overlay_present_idle = 0;
  if (window->closed || !window->visible || window->overlay_gl_area == NULL) {
    return G_SOURCE_REMOVE;
  }
  if (window->rendering) {
    window->overlay_present_idle = g_idle_add(linux_present_overlay_idle, window);
    return G_SOURCE_REMOVE;
  }
  gtk_gl_area_queue_render(GTK_GL_AREA(window->overlay_gl_area));
  return G_SOURCE_REMOVE;
}

// should_schedule_linux_overlay_present skips scheduling a second GTK composite
// pass on the overlay GtkGLArea when no embedded surface overlay was drawn and
// no stale overlay content needs to be cleared.
static bool should_schedule_linux_overlay_present(bool accessory_child, bool embedded_overlay_active, bool overlay_has_content) {
  return !accessory_child && (embedded_overlay_active || overlay_has_content);
}

// maybe_schedule_linux_overlay_present keeps the predicate and idle scheduling
// together so ordinary frames and accessory children cannot queue idle work.
static void maybe_schedule_linux_overlay_present(WoxLinuxWindow *window, bool embedded_overlay_active) {
  if (window == NULL || window->closed || window->overlay_gl_area == NULL) {
    return;
  }
  if (!should_schedule_linux_overlay_present(window->accessory_parent != NULL && window->accessory_embedded, embedded_overlay_active, window->overlay_has_content)) {
    return;
  }
  // Clear a retired overlay in its own render signal without allocating another FBO.
  window->overlay_frame_pending = !embedded_overlay_active;
  if (!window->rendering) {
    gtk_gl_area_queue_render(GTK_GL_AREA(window->overlay_gl_area));
  } else if (window->overlay_present_idle == 0) {
    window->overlay_present_idle = g_idle_add(linux_present_overlay_idle, window);
  }
}

int32_t wox_linux_window_end_frame(WoxLinuxWindow *window) {
  if (window == NULL || window->active_renderer == NULL) {
    return -1;
  }
  bool switched_to_overlay = window->active_renderer != &window->renderer;
  int32_t result = finish_linux_renderer_frame(window, window->active_renderer);
  if (result == 0) {
    schedule_linux_resource_trim(window);
    maybe_schedule_linux_overlay_present(window, window->embedded_surface_overlay_active);
  }
  window->embedded_surface_overlay_active = false;
  // GTK still composites the background drawable after this signal returns.
  if (switched_to_overlay && linux_gl_area_can_make_current(window->gl_area)) {
    wox_linux_note_stage("end-frame-make-current");
    gtk_gl_area_make_current(GTK_GL_AREA(window->gl_area));
    wox_linux_note_stage("end-frame-make-current-done");
  }
  window->active_renderer = NULL;
  window->active_gl_area = NULL;
  return result;
}

int32_t wox_linux_window_take_frame_resource_stats(WoxLinuxWindow *window, WoxRendererResourceStats *out) {
  if (window == NULL || out == NULL) {
    return -1;
  }
  *out = window->frame_resource_stats;
  out->resident_bytes = (int64_t)(linux_cache_resident_bytes(&window->renderer) + linux_cache_resident_bytes(&window->overlay_renderer));
  return 0;
}

// wox_linux_test_resource_cache_generation exercises LRU bookkeeping and context generations without GL.
int32_t wox_linux_test_resource_cache_generation(void) {
  WoxLinuxRenderer renderer;
  memset(&renderer, 0, sizeof(renderer));
  renderer.context_generation = 1;
  renderer.texts = calloc((size_t)WOX_LINUX_TEXT_CACHE_MAX, sizeof(WoxLinuxTextCacheEntry));
  if (renderer.texts == NULL) {
    return -1;
  }
  if (!cache_gl_image(&renderer, 11, 64, 1, false, NULL) || find_cached_gl_image(&renderer, 11) == NULL) {
    free(renderer.texts);
    return -1;
  }
  if (!cache_gl_text(&renderer, 7, "Hello", "Sans", 13.0f, 0, 0, 2.0f, 40, 16, 128, 2, false, NULL) ||
      find_cached_gl_text(&renderer, 7, "Hello", "Sans", 13.0f, 0, 0, 2.0f, 40, 16) == NULL) {
    free(renderer.texts);
    return -1;
  }
  renderer.context_generation++;
  if (find_cached_gl_image(&renderer, 11) != NULL || find_cached_gl_text(&renderer, 7, "Hello", "Sans", 13.0f, 0, 0, 2.0f, 40, 16) != NULL) {
    free(renderer.texts);
    return -1;
  }
  if (cache_gl_image(&renderer, 12, wox_linux_image_cache_max_entry_bytes + 1, 3, false, NULL)) {
    free(renderer.texts);
    return -1;
  }
  renderer.cached_large_image = 3;
  renderer.cached_large_image_id = 12;
  renderer.cached_large_image_bytes = 2ULL * 1024ULL * 1024ULL;
  renderer.cached_large_image_generation = 1;
  renderer.damage_active = true;
  finish_large_image_frame(&renderer);
  bool kept_partial = !renderer.large_image_retired;
  renderer.damage_active = false;
  finish_large_image_frame(&renderer);
  bool retired_full = renderer.large_image_retired;
  renderer.damage_active = true;
  renderer.large_image_used = true;
  finish_large_image_frame(&renderer);
  bool protected_again = !renderer.large_image_retired;
  clear_linux_resource_caches(&renderer, false);
  WoxLinuxWindow window;
  memset(&window, 0, sizeof(window));
  note_large_image_create(&window, 99, 3000000LL);
  note_large_image_create(&window, 99, 3000000LL);
  note_large_image_create(&window, 99, 3000000LL);
  bool large_slot_admitted = window.cache_large_images;
  // A different oversized image must re-earn the slot instead of inheriting the verdict above.
  note_large_image_create(&window, 100, 3000000LL);
  bool large_slot_requires_new_candidate = !window.cache_large_images;
  int32_t result = renderer.image_count == 0 && renderer.text_count == 0 && renderer.image_bytes == 0 &&
                           renderer.text_bytes == 0 && renderer.cached_large_image == 0 && renderer.cached_large_image_bytes == 0 &&
                           kept_partial && retired_full && protected_again && renderer.context_generation == 2 && large_slot_admitted && large_slot_requires_new_candidate
                       ? 0
                       : -1;
  free(renderer.texts);
  return result;
}

// wox_linux_test_drawn_text_fit reproduces one draw_text slot without GL. The
// layout sizes a label's slot from measure_text and scales it, so the same
// string drawn into that slot has to stay on one line and fill it exactly. The
// measurement and the raster come from the same helpers measure_text_main and
// wox_linux_window_draw_text use, so a change to either real path shows up here.
//
// The drawn width is read in device pixels through the raster's own transform,
// so a missing cairo_scale reads short and a layout at the scaled font size
// reads long, rather than both being hidden by the test rescaling the result.
//
// Returns the drawn width minus the slot width in device pixels, rounded up:
// zero fits exactly, above zero is a clipped glyph, and below zero is text drawn
// smaller than its slot. lines_out reports the drawn line count, where anything
// above one is a dropped tail. Returns INT32_MIN on bad input.
int32_t wox_linux_test_drawn_text_fit(const char *text, const char *font_family, float font_size, float scale, int32_t *lines_out, int32_t *unknown_glyphs_out) {
  if (text == NULL || font_family == NULL || text[0] == '\0' || font_size <= 0.0f || scale <= 0.0f || lines_out == NULL || unknown_glyphs_out == NULL) {
    return INT32_MIN;
  }
  const char *family = font_family[0] == '\0' ? "Sans" : font_family;
  *lines_out = 0;
  *unknown_glyphs_out = 0;

  float logical_width = 0.0f;
  float logical_height = 0.0f;
  float baseline = 0.0f;
  measure_text_layout(text, family, font_size, 0, 0, &logical_width, &logical_height, &baseline, NULL, 0);
  int pixel_width = (int)ceilf(logical_width * scale);
  int pixel_height = (int)ceilf(logical_height * scale);
  if (pixel_width <= 0 || pixel_height <= 0) {
    return INT32_MIN;
  }

  WoxLinuxTextRaster raster;
  if (!rasterize_text_line(&raster, text, family, font_size, 0, 0, scale, pixel_width, pixel_height)) {
    return INT32_MIN;
  }
  PangoRectangle drawn;
  pango_layout_get_extents(raster.layout, NULL, &drawn);
  *lines_out = (int32_t)pango_layout_get_line_count(raster.layout);
  *unknown_glyphs_out = (int32_t)pango_layout_get_unknown_glyphs_count(raster.layout);
  double device_width = (double)drawn.width / PANGO_SCALE;
  double device_height = 0.0;
  cairo_user_to_device_distance(raster.cairo, &device_width, &device_height);
  int32_t overflow = (int32_t)ceil(device_width) - pixel_width;
  destroy_text_raster(&raster);
  return overflow;
}

int32_t wox_linux_test_resize_hit(float x, float y, int32_t width, int32_t height, int32_t grip) {
  return (int32_t)linux_resize_hit_test((double)x, (double)y, (int)width, (int)height, (int)grip);
}

int32_t wox_linux_test_layer_shell_stack_layer(int32_t topmost, int32_t screenshot, int32_t desktop) {
  return (int32_t)layer_shell_stack_layer(topmost != 0, screenshot != 0, desktop != 0);
}

int32_t wox_linux_test_layer_shell_exclusive_zone(int32_t screenshot) {
  return (int32_t)layer_shell_exclusive_zone(screenshot != 0);
}

int32_t wox_linux_test_should_commit_layer_before_swap(int32_t presented, int32_t other_visible_layer) {
  return should_commit_layer_shell_before_swap(presented != 0, other_visible_layer != 0) ? 1 : 0;
}

int32_t wox_linux_test_should_schedule_overlay_present(int32_t accessory_child, int32_t embedded_overlay_active, int32_t overlay_has_content) {
  return should_schedule_linux_overlay_present(accessory_child != 0, embedded_overlay_active != 0, overlay_has_content != 0) ? 1 : 0;
}

// wox_linux_test_schedule_overlay_present exercises the production scheduling
// path without GL, reporting whether an idle was queued and the pending state.
int32_t wox_linux_test_schedule_overlay_present(int32_t single_surface, int32_t accessory_child, int32_t embedded_overlay_active, int32_t overlay_has_content, int32_t *pending_out) {
  WoxLinuxWindow window;
  memset(&window, 0, sizeof(window));
  window.rendering = true;
  window.single_overlay_surface = single_surface != 0;
  window.overlay_gl_area = window.single_overlay_surface ? NULL : (GtkWidget *)(uintptr_t)1;
  if (accessory_child != 0) {
    window.accessory_parent = &window;
    window.accessory_embedded = true;
  }
  window.overlay_has_content = overlay_has_content != 0;
  maybe_schedule_linux_overlay_present(&window, embedded_overlay_active != 0);
  int32_t scheduled = window.overlay_present_idle != 0 ? 1 : 0;
  if (window.overlay_present_idle != 0) {
    g_source_remove(window.overlay_present_idle);
  }
  if (pending_out != NULL) {
    *pending_out = window.overlay_frame_pending ? 1 : 0;
  }
  return scheduled;
}

int32_t wox_linux_test_accessibility_status_enabled(int32_t bus_owned, int32_t is_enabled, int32_t screen_reader_enabled, int32_t env_force_enabled, int32_t env_force_disabled) {
  return linux_accessibility_status_enabled(bus_owned != 0, is_enabled != 0, screen_reader_enabled != 0, env_force_enabled != 0, env_force_disabled != 0) ? 1 : 0;
}

int32_t wox_linux_test_top_accessory_uses_separate_surface(int32_t owner_layer_shell, int32_t child_layer_shell) {
  return linux_top_accessory_uses_separate_surface(owner_layer_shell != 0, child_layer_shell != 0) ? 1 : 0;
}

int32_t wox_linux_test_should_continue_animation_tick(int32_t closed, int32_t visible, int32_t animation_frame_pending) {
  return should_continue_linux_animation_tick(closed != 0, visible != 0, animation_frame_pending != 0) ? 1 : 0;
}

float wox_linux_test_custom_chrome_corner_radius(int32_t custom, float requested) {
  return linux_custom_chrome_corner_radius(custom != 0, requested);
}

int32_t wox_linux_test_window_uses_per_pixel_alpha(int32_t application, int32_t nonactivating, int32_t screenshot, int32_t blur_available) {
  return linux_window_uses_per_pixel_alpha(application != 0, nonactivating != 0, screenshot != 0, blur_available != 0) ? 1 : 0;
}

// Inspect GDK's actual clip state on an unmapped toplevel, including removal
// of an existing X11 mask when a theme switches back to square corners.
int32_t wox_linux_test_corner_shape(int32_t *x11, int32_t *rounded, int32_t *accessory, int32_t *square) {
  if (!gtk_init_check(NULL, NULL)) return 1;
  WoxLinuxWindow window = {0};
  window.window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
  gtk_window_set_decorated(GTK_WINDOW(window.window), FALSE);
  gtk_window_set_default_size(GTK_WINDOW(window.window), 160, 96);
  gtk_widget_realize(window.window);
  GdkWindow *surface = gtk_widget_get_window(window.window);
  if (surface == NULL) {
    gtk_widget_destroy(window.window);
    return -1;
  }
  *x11 = wox_linux_desktop_window_id(window.window) != 0;
  window.custom_window_chrome = true;
  window.per_pixel_alpha = true;
  window.corner_radius = 8;
  apply_linux_window_corner_shape(&window);
  *rounded = gdk_window_is_shaped(surface);
  window.accessory_inset = 12;
  apply_linux_window_corner_shape(&window);
  *accessory = gdk_window_is_shaped(surface);
  window.accessory_inset = 0;
  window.custom_window_chrome = false;
  apply_linux_window_corner_shape(&window);
  *square = gdk_window_is_shaped(surface);
  gtk_widget_destroy(window.window);
  return 0;
}

// Read the production GL mask offscreen; a missing display is reported as a skip.
static int32_t test_linux_composite(uint8_t *pixels, int32_t size, float scale, float top, float bottom, float opacity) {
  if (!gtk_init_check(NULL, NULL)) return 1;
  GtkWidget *host = gtk_window_new(GTK_WINDOW_TOPLEVEL);
  GtkWidget *area = gtk_gl_area_new();
  gtk_gl_area_set_required_version(GTK_GL_AREA(area), 3, 3);
  gtk_container_add(GTK_CONTAINER(host), area);
  gtk_widget_realize(host);
  gtk_widget_realize(area);
  gtk_gl_area_make_current(GTK_GL_AREA(area));
  if (gtk_gl_area_get_error(GTK_GL_AREA(area)) != NULL) {
    gtk_widget_destroy(host);
    return -1;
  }
  WoxLinuxRenderer renderer = {.scale = scale, .logical_width = 96, .logical_height = 96, .frame_open = true};
  WoxLinuxWindow window = {.active_renderer = &renderer};
  bool recreated = false;
  int32_t result = -1;
  glGenVertexArrays(1, &renderer.vertex_array);
  if (ensure_frame_storage(&renderer, size, size, &recreated)) {
    glViewport(0, 0, size, size);
    glDisable(GL_SCISSOR_TEST);
    glClearColor(0, 0, 0.5f, 0.5f);
    glClear(GL_COLOR_BUFFER_BIT);
    if (opacity >= 0) {
      result = wox_linux_window_begin_edge_fade(&window, 0, 8, 96, 80);
      if (result == 0) {
        wox_linux_window_set_clip_rect(&window, 0, 8, 64, 40);
        glClearColor(1, 0, 0, 1);
        glClear(GL_COLOR_BUFFER_BIT);
        wox_linux_window_set_clip_rect(&window, 32, 8, 64, 40);
        glClearColor(0, 1, 0, 1);
        glClear(GL_COLOR_BUFFER_BIT);
        result = wox_linux_window_begin_edge_fade(&window, 0, 60, 96, 20);
        if (result == 0) {
          wox_linux_window_set_clip_rect(&window, 0, 60, 96, 20);
          glClearColor(1, 1, 1, 1);
          glClear(GL_COLOR_BUFFER_BIT);
          result = wox_linux_window_end_opacity(&window, 0, 60, 96, 20, 0.5f);
        }
        int32_t outer_result = wox_linux_window_end_opacity(&window, 0, 8, 96, 80, opacity);
        if (result == 0) result = outer_result;
      }
    } else {
      result = wox_linux_window_begin_edge_fade(&window, 0, 8, 96, 80);
      if (result == 0) {
        wox_linux_window_set_clip_rect(&window, 0, 8, 96, 80);
        glClearColor(1, 1, 1, 1);
        glClear(GL_COLOR_BUFFER_BIT);
        result = wox_linux_window_end_edge_fade(&window, 0, 8, 96, 80, top, bottom);
      }
    }
    wox_linux_window_set_clip_rect(&window, 0, 90, 96, 6);
    glClearColor(1, 0, 0, 1);
    glClear(GL_COLOR_BUFFER_BIT);
    // GL readback starts at the bottom; expose the same top-down RGBA as other renderers.
    for (int row = 0; row < size; row++) glReadPixels(0, size - row - 1, size, 1, GL_RGBA, GL_UNSIGNED_BYTE, pixels + row * size * 4);
    if (glGetError() != GL_NO_ERROR) result = -1;
  }
  clear_linux_resource_caches(&renderer, true);
  glDeleteFramebuffers(1, &renderer.frame_framebuffer);
  glDeleteTextures(1, &renderer.frame_texture);
  glDeleteVertexArrays(1, &renderer.vertex_array);
  gtk_widget_destroy(host);
  gdk_gl_context_clear_current();
  return result;
}

// An unmapped GTK surface supplies a real GL context; retained pixels live in the production framebuffer.
int32_t wox_linux_test_create_target(int32_t width, int32_t height, WoxLinuxWindow **out) {
  if (out == NULL || width <= 0 || height <= 0) return -1;
  *out = NULL;
  if (!gtk_init_check(NULL, NULL)) return 1;
  WoxLinuxWindow *window = calloc(1, sizeof(*window));
  if (window == NULL) return -1;
  window->window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
  window->gl_area = gtk_gl_area_new();
  gtk_gl_area_set_required_version(GTK_GL_AREA(window->gl_area), 3, 3);
  gtk_gl_area_set_has_alpha(GTK_GL_AREA(window->gl_area), TRUE);
  gtk_widget_set_size_request(window->gl_area, width, height);
  gtk_container_add(GTK_CONTAINER(window->window), window->gl_area);
  gtk_widget_realize(window->window);
  gtk_widget_realize(window->gl_area);
  if (!initialize_renderer(window, &window->renderer, window->gl_area)) {
    gtk_widget_destroy(window->window);
    gdk_gl_context_clear_current();
    free(window);
    return -1;
  }
  // Exercise material shaders even on CI's llvmpipe; production keeps its CPU fallback policy.
  window->renderer.software_gl = false;
  window->per_pixel_alpha = true;
  window->renderer.frame_width = width;
  window->renderer.frame_height = height;
  *out = window;
  gdk_gl_context_clear_current();
  return 0;
}

// The fixture retains physical dimensions while changing the logical display scale.
int32_t wox_linux_test_begin_frame(WoxLinuxWindow *window, float scale, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha) {
  if (window == NULL || !isfinite(scale) || scale <= 0) return -1;
  int32_t result = wox_linux_window_begin_frame(window, 0, window->renderer.frame_width / scale, window->renderer.frame_height / scale, scale, damage_x, damage_y, damage_width, damage_height, red, green, blue, alpha);
  if (result != 0) gdk_gl_context_clear_current();
  return result;
}

// Read the retained target without presenting or mapping a native window.
int32_t wox_linux_test_end_frame(WoxLinuxWindow *window, uint8_t *pixels, size_t length) {
  if (window == NULL || pixels == NULL || !window->renderer.frame_open) return -1;
  WoxLinuxRenderer *renderer = &window->renderer;
  int width = renderer->frame_width, height = renderer->frame_height;
  if (length != (size_t)width * height * 4) return -1;
  glBindFramebuffer(GL_FRAMEBUFFER, renderer->frame_framebuffer);
  for (int row = 0; row < height; row++) glReadPixels(0, height - row - 1, width, 1, GL_RGBA, GL_UNSIGNED_BYTE, pixels + (size_t)row * width * 4);
  renderer->frame_open = false;
  finish_large_image_frame(renderer);
  renderer->last_presented_generation = renderer->context_generation;
  reset_linux_drawing_state(renderer);
  int32_t result = glGetError() == GL_NO_ERROR ? 0 : -1;
  gdk_gl_context_clear_current();
  return result;
}

// Sample the production shader at a controlled phase without mapping a GTK
// window. Keep the UI texture intact so the test can detect stale trails.
int32_t wox_linux_test_composite_sprites(WoxLinuxWindow *window, int64_t elapsed_us, uint8_t *pixels, size_t length) {
  WoxLinuxRenderer *r = &window->renderer;
  int w = r->frame_width, h = r->frame_height;
  if (!r->sprites.program || length != (size_t)w * h * 4 || !make_renderer_current(window->gl_area)) return -1;
  GLuint fbo = 0, output = 0;
  glGenFramebuffers(1, &fbo);
  glBindFramebuffer(GL_FRAMEBUFFER, fbo);
  glGenTextures(1, &output);
  glBindTexture(GL_TEXTURE_2D, output);
  glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA8, w, h, 0, GL_RGBA, GL_UNSIGNED_BYTE, NULL);
  glFramebufferTexture2D(GL_FRAMEBUFFER, GL_COLOR_ATTACHMENT0, GL_TEXTURE_2D, output, 0);
  WoxGLSprites scene = r->sprites;
  scene.back.start_us = scene.front.start_us = 0;
  wox_composite_sprites(&scene, r->frame_texture, w, h, r->scale, elapsed_us);
  apply_linux_window_corner_mask(window, r);
  for (int row = 0; row < h; row++) glReadPixels(0, h - row - 1, w, 1, GL_RGBA, GL_UNSIGNED_BYTE, pixels + (size_t)row * w * 4);
  glDeleteTextures(1, &output);
  glDeleteFramebuffers(1, &fbo);
  int32_t result = glGetError() == GL_NO_ERROR ? 0 : -1;
  gdk_gl_context_clear_current();
  return result;
}

// Exercise both resource lifetimes without mapping the test window.
void wox_linux_test_trim_target(WoxLinuxWindow *window, int32_t hide) {
  if (hide) {
    release_hidden_storage(&window->renderer, window->gl_area);
  } else {
    window->visible = true;
    trim_linux_resources(window);
    window->visible = false;
  }
  gdk_gl_context_clear_current();
}

int64_t wox_linux_test_frame_bytes(WoxLinuxWindow *window) {
  WoxLinuxRenderer *r = &window->renderer;
  return r->frame_texture == 0 ? 0 : (int64_t)r->frame_width * r->frame_height * 4;
}

// Release the fixture's GL objects before destroying its unmapped context owner.
void wox_linux_test_destroy_target(WoxLinuxWindow *window) {
  if (window == NULL) return;
  destroy_renderer(&window->renderer, window->gl_area);
  gtk_widget_destroy(window->window);
  gdk_gl_context_clear_current();
  free(window);
}

int32_t wox_linux_test_edge_fade(uint8_t *pixels, int32_t size, float scale, float top, float bottom) {
  return test_linux_composite(pixels, size, scale, top, bottom, -1);
}

int32_t wox_linux_test_opacity(uint8_t *pixels, int32_t size, float scale, float opacity) {
  return test_linux_composite(pixels, size, scale, 0, 0, opacity);
}

extern void woxGoWebViewScriptResult(uint64_t, char *, char *);

// Complete on the GTK thread without retaining the owning window.
static void wox_script_finished(GObject *source, GAsyncResult *result, gpointer user_data) {
  uint64_t callback = *(uint64_t *)user_data;
  g_free(user_data);
  GError *error = NULL;
  gpointer value = wox_webkit.run_javascript_finish(source, result, &error);
  gchar *text = value ? wox_webkit.jsc_value_to_string(wox_webkit.javascript_result_get_js_value(value)) : NULL;
  woxGoWebViewScriptResult(callback, text, error ? error->message : NULL);
  g_free(text);
  if (value) wox_webkit.javascript_result_unref(value);
  if (error) g_error_free(error);
}

int32_t wox_linux_webview_evaluate(WoxLinuxWindow *target, const char *script, uint64_t callback) {
  if (!target || !target->active_web_view) return 1;
  if (!wox_webkit.run_javascript || !wox_webkit.run_javascript_finish || !wox_webkit.javascript_result_unref || !wox_webkit.javascript_result_get_js_value || !wox_webkit.jsc_value_to_string) return -1;
  uint64_t *handle = g_new(uint64_t, 1);
  *handle = callback;
  wox_webkit.run_javascript(target->active_web_view, script, NULL, (gpointer)wox_script_finished, handle);
  return 0;
}

static void show_inactive_main(void *data) {
  WoxWindowCall *call = data;
  bool previous = call->window->nonactivating;
  call->window->nonactivating = true;
  gtk_window_set_focus_on_map(GTK_WINDOW(call->window->window), FALSE);
  show_main(data);
  call->window->nonactivating = previous;
  gtk_window_set_focus_on_map(GTK_WINDOW(call->window->window), !previous);
}
uint64_t wox_linux_window_show_inactive(WoxLinuxWindow *window) {
  if (window == NULL) return 0;
  WoxWindowCall call = {.window = window};
  if (!run_on_main_sync(show_inactive_main, &call) || call.result != 0) return 0;
  return call.epoch;
}
