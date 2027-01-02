#ifndef WOX_UI_GO_NATIVE_LINUX_H
#define WOX_UI_GO_NATIVE_LINUX_H

#include <stdint.h>
#include <stddef.h>

#include "native_renderer_stats.h"
#include "moving_sprites.h"

typedef struct WoxLinuxWindow WoxLinuxWindow;

typedef enum { WOX_POPUP_TOP, WOX_POPUP_BOTTOM, WOX_POPUP_LEFT, WOX_POPUP_RIGHT } WoxPopupSide;
typedef struct {
  WoxLinuxWindow *parent;
  float x, y, width, height, gap;
  WoxPopupSide side;
} WoxLinuxPopup;
int32_t wox_linux_can_parent_popup(WoxLinuxWindow *window);

int32_t wox_linux_webview_evaluate(WoxLinuxWindow *target, const char *script, uint64_t callback);
uintptr_t wox_linux_window_display(WoxLinuxWindow *window);
uintptr_t wox_linux_focused_wayland_display(void);
uintptr_t wox_linux_window_handle(WoxLinuxWindow *window);
int32_t wox_linux_window_software_rendering(WoxLinuxWindow *window);
int32_t wox_linux_window_move_sprites(WoxLinuxWindow *window, int32_t front, WoxSpriteSegment segment, const uint8_t *pixels, const WoxAtlasSprite *items);

int32_t wox_linux_enable_software_rendering(void);
int32_t wox_linux_run(uintptr_t context, int32_t task_owned);
int32_t wox_linux_finish_task(void);
int32_t wox_linux_call(uintptr_t context);
// Native adapters report diagnostic stages using strings with static lifetime.
void wox_linux_note_stage(const char *stage);

// wox_linux_ui_stage_snapshot copies the UI thread's current native stage.
// age_us measures the current stage; backlog_age_us measures continuous pending
// synchronous calls even while stages change. completed_calls counts dispatched
// synchronous calls so diagnostics can distinguish backlog from no progress.
void wox_linux_ui_stage_snapshot(char *buffer, int32_t capacity, int64_t *age_us, int32_t *waiters, int64_t *backlog_age_us, uint64_t *completed_calls);
int32_t wox_linux_post(uintptr_t context);
// wox_linux_set_app_identity records the desktop id, X11 class, and icon path before gtk_init.
void wox_linux_set_app_identity(const char *app_id, const char *wm_class, const char *icon_path);
void wox_linux_set_render_trace(int32_t enabled);
WoxLinuxWindow *wox_linux_window_create(const char *title, const char *app_id, float width, float height, int32_t hide_on_blur, int32_t window_role, int32_t nonactivating, int32_t resizable, int32_t transparent, float aspect_ratio, WoxLinuxPopup popup, uintptr_t context);
uint64_t wox_linux_window_show(WoxLinuxWindow *window);
int32_t wox_linux_window_hide(WoxLinuxWindow *window);
int32_t wox_linux_window_set_bounds(WoxLinuxWindow *window, float x, float y, float width, float height, int32_t fullscreen);
int32_t wox_linux_window_set_top_accessory(WoxLinuxWindow *child, WoxLinuxWindow *owner, float height);
int32_t wox_linux_window_get_bounds(WoxLinuxWindow *window, float *x, float *y, float *width, float *height);
int32_t wox_linux_window_content_top_inset(WoxLinuxWindow *window);
int32_t wox_linux_window_capture_png(WoxLinuxWindow *window, const char *path);
int32_t wox_linux_capture_desktop_png(const char *path, float *x, float *y, float *width, float *height);
int32_t wox_linux_window_center(WoxLinuxWindow *window, float width, float height);
int32_t wox_linux_window_start_dragging(WoxLinuxWindow *window);
int32_t wox_linux_window_minimize(WoxLinuxWindow *window);
int32_t wox_linux_window_set_hide_on_blur(WoxLinuxWindow *window, int32_t enabled);
int32_t wox_linux_window_set_window_chrome(WoxLinuxWindow *window, int32_t custom, float radius, int32_t background_blur);
int32_t wox_linux_window_set_topmost(WoxLinuxWindow *window, int32_t enabled);
int32_t wox_linux_window_set_min_size(WoxLinuxWindow *window, float width, float height);
int32_t wox_linux_window_set_icon(WoxLinuxWindow *window, const uint8_t *pixels, int32_t width, int32_t height, int32_t row_stride);
int32_t wox_linux_window_pick_file(WoxLinuxWindow *window, int32_t directory, const char *filter, char **path);
int32_t wox_linux_window_save_file(WoxLinuxWindow *window, const char *title, const char *default_name, const char *extension, char **path);
int32_t wox_linux_window_set_keyboard_exclusive(WoxLinuxWindow *window, int32_t enabled);
int32_t wox_linux_window_set_pointer_passthrough(WoxLinuxWindow *window, int32_t enabled);
int32_t wox_linux_window_show_webview(WoxLinuxWindow *window, const char *url, const char *html, const char *inject_css, const char *user_agent, int32_t cache_disabled, const char *cache_key, float x, float y, float width, float height, float corner_radius);
int32_t wox_linux_window_hide_webview(WoxLinuxWindow *window);
int32_t wox_linux_window_set_overlay_occlusion(WoxLinuxWindow *window, float x, float y, float width, float height);
int32_t wox_linux_window_reset_webview(WoxLinuxWindow *window);
int32_t wox_linux_window_evict_webview(WoxLinuxWindow *window, const char *cache_key);
int32_t wox_linux_window_forward_embedded_surface_pointer(WoxLinuxWindow *window, uint8_t kind, float x, float y);
int32_t wox_linux_window_focus_webview(WoxLinuxWindow *window);
int32_t wox_linux_window_is_focused(WoxLinuxWindow *window);
int32_t wox_linux_window_set_webview_action_hotkey(WoxLinuxWindow *window, const char *js, const char *key, uint8_t modifiers);
void wox_linux_free_string(char *value);
int32_t wox_linux_window_invalidate(WoxLinuxWindow *window, uint8_t interactive);
int32_t wox_linux_window_request_animation_frame(WoxLinuxWindow *window);
int32_t wox_linux_window_stop_animation_frames(WoxLinuxWindow *window);
int32_t wox_linux_window_set_text_input_state(WoxLinuxWindow *window, int32_t enabled, float x, float y, float width, float height);
int32_t wox_linux_window_set_pointer_cursor(WoxLinuxWindow *window, uint8_t cursor);
int32_t wox_linux_accessibility_enabled(void);
int32_t wox_linux_accessibility_schedule(WoxLinuxWindow *window);
int32_t wox_linux_accessibility_begin(WoxLinuxWindow *window, uint64_t generation);
int32_t wox_linux_accessibility_add_node(WoxLinuxWindow *window, uint64_t id, uint64_t parent_id, const uint64_t *children, int32_t child_count, const char *automation_id, const char *role, const char *label, const char *description, const char *value, float x, float y, float width, float height, uint32_t state_flags, uint32_t action_flags, int32_t live_region);
// wox_linux_accessibility_end finishes one mirror update. commit is 0 when node
// publication stopped early: widgets already written stay, and the next successful
// update drops anything that generation did not visit.
int32_t wox_linux_accessibility_end(WoxLinuxWindow *window, int32_t commit);
int32_t wox_linux_window_measure_text(WoxLinuxWindow *window, const char *text, const char *font_family, float font_size, uint8_t font_weight, uint8_t italic, float *width, float *height, float *baseline, float *carets, int32_t caret_count);
int32_t wox_linux_window_close(WoxLinuxWindow *window);

int32_t wox_linux_window_per_pixel_alpha(WoxLinuxWindow *window);
int32_t wox_linux_window_begin_frame(WoxLinuxWindow *window, uint64_t frame_id, float logical_width, float logical_height, float scale, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_linux_window_begin_embedded_surface_overlay(WoxLinuxWindow *window);
int32_t wox_linux_window_fill_rounded_rect(WoxLinuxWindow *window, float x, float y, float width, float height, float radius, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_linux_test_opacity(uint8_t *pixels, int32_t size, float scale, float opacity);
int32_t wox_linux_test_edge_fade(uint8_t *pixels, int32_t size, float scale, float top, float bottom);
int32_t wox_linux_window_begin_edge_fade(WoxLinuxWindow *window, float x, float y, float width, float height);
int32_t wox_linux_window_end_opacity(WoxLinuxWindow *window, float x, float y, float width, float height, float opacity);
int32_t wox_linux_window_end_edge_fade(WoxLinuxWindow *window, float x, float y, float width, float height, float top, float bottom);
int32_t wox_linux_window_floating_material(WoxLinuxWindow *window, float x, float y, float width, float height, float radius, float blur_sigma, float blur_margin, float brightness, float saturation, uint8_t tint_red, uint8_t tint_green, uint8_t tint_blue, uint8_t tint_alpha, uint8_t edge_red, uint8_t edge_green, uint8_t edge_blue, uint8_t edge_alpha);
int32_t wox_linux_window_fill_convex_polygon(WoxLinuxWindow *window, const float *points, int32_t point_count, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_linux_window_fill_polygon(WoxLinuxWindow *window, const float *points, int32_t point_count, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_linux_window_stroke_rounded_rect(WoxLinuxWindow *window, float x, float y, float width, float height, float radius, float stroke_width, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_linux_window_draw_text(WoxLinuxWindow *window, const char *text, const char *font_family, float x, float y, float width, float height, float font_size, uint8_t font_weight, uint8_t italic, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_linux_window_draw_image(WoxLinuxWindow *window, uint64_t image_id, const uint8_t *pixels, int32_t image_width, int32_t image_height, int32_t row_stride, float x, float y, float width, float height, float rotation_radians, float corner_radius, float source_x, float source_y, float source_width, float source_height);
int32_t wox_linux_window_set_clip_rect(WoxLinuxWindow *window, float x, float y, float width, float height);
int32_t wox_linux_window_set_clip_polygon(WoxLinuxWindow *window, const float *points, int32_t count);
int32_t wox_linux_window_set_transform(WoxLinuxWindow *window, float a, float b, float c, float d, float tx, float ty);
int32_t wox_linux_test_create_target(int32_t width, int32_t height, WoxLinuxWindow **out);
int32_t wox_linux_test_begin_frame(WoxLinuxWindow *window, float scale, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_linux_test_composite_sprites(WoxLinuxWindow *window, int64_t elapsed_us, uint8_t *pixels, size_t length);
int32_t wox_linux_test_end_frame(WoxLinuxWindow *window, uint8_t *pixels, size_t length);
void wox_linux_test_destroy_target(WoxLinuxWindow *window);
void wox_linux_test_trim_target(WoxLinuxWindow *window, int32_t hide);
int64_t wox_linux_test_frame_bytes(WoxLinuxWindow *window);
int32_t wox_linux_window_clear_clip(WoxLinuxWindow *window);
void wox_linux_window_trace_encode(WoxLinuxWindow *window);
int32_t wox_linux_window_end_frame(WoxLinuxWindow *window);
int32_t wox_linux_window_take_frame_resource_stats(WoxLinuxWindow *window, WoxRendererResourceStats *out);
int32_t wox_linux_background_blur_available(void);
int32_t wox_linux_test_resource_cache_generation(void);
int32_t wox_linux_test_drawn_text_fit(const char *text, const char *font_family, float font_size, float scale, int32_t *lines_out, int32_t *unknown_glyphs_out);
int32_t wox_linux_test_resize_hit(float x, float y, int32_t width, int32_t height, int32_t grip);
int32_t wox_linux_test_layer_shell_stack_layer(int32_t topmost, int32_t screenshot, int32_t desktop);
int32_t wox_linux_test_layer_shell_exclusive_zone(int32_t screenshot);
int32_t wox_linux_test_should_commit_layer_before_swap(int32_t presented, int32_t other_visible_layer);
int32_t wox_linux_test_should_schedule_overlay_present(int32_t accessory_child, int32_t embedded_overlay_active, int32_t overlay_has_content);
int32_t wox_linux_test_schedule_overlay_present(int32_t single_surface, int32_t accessory_child, int32_t embedded_overlay_active, int32_t overlay_has_content, int32_t *pending_out);
int32_t wox_linux_test_accessibility_status_enabled(int32_t bus_owned, int32_t is_enabled, int32_t screen_reader_enabled, int32_t env_force_enabled, int32_t env_force_disabled);
int32_t wox_linux_test_top_accessory_uses_separate_surface(int32_t owner_layer_shell, int32_t child_layer_shell);
int32_t wox_linux_test_should_continue_animation_tick(int32_t closed, int32_t visible, int32_t animation_frame_pending);
int32_t wox_linux_test_window_requests_background_blur(int32_t screenshot, int32_t blur_available);
float wox_linux_test_custom_chrome_corner_radius(int32_t custom, float requested);
int32_t wox_linux_test_window_uses_per_pixel_alpha(int32_t application, int32_t nonactivating, int32_t screenshot, int32_t blur_available);
int32_t wox_linux_test_corner_shape(int32_t *x11, int32_t *rounded, int32_t *accessory, int32_t *square);

uint64_t wox_linux_window_show_inactive(WoxLinuxWindow *window);

#endif
