#ifndef WOX_UI_GO_RENDERER_WINDOWS_H
#define WOX_UI_GO_RENDERER_WINDOWS_H

#include <stdint.h>
#include "native_renderer_stats.h"
#include "moving_sprites.h"
#include "layer_scene_windows.h"

#ifdef __cplusplus
extern "C" {
#endif

typedef struct WoxRenderer WoxRenderer;
WoxLayerTree *wox_renderer_layers(WoxRenderer *renderer);
int32_t wox_renderer_move_sprites(WoxRenderer *renderer, int32_t front, float scale, WoxSpriteSegment segment, const uint8_t *pixels, const WoxAtlasSprite *items);
int32_t wox_renderer_commit_sprites(WoxRenderer *renderer);
void wox_renderer_clear_sprites(WoxRenderer *renderer);
int32_t wox_renderer_test_create_offscreen(uint32_t width, uint32_t height, WoxRenderer **renderer);
int32_t wox_renderer_test_overlay_presents(WoxRenderer *renderer);
int32_t wox_renderer_test_read_pixels(WoxRenderer *renderer, uint8_t *pixels, uint32_t length);
int32_t wox_renderer_test_floating_material(uint8_t *pixels, int32_t size, float scale);
int32_t wox_renderer_test_opacity(uint8_t *pixels, int32_t size, float scale, float opacity);
int32_t wox_renderer_test_edge_fade(uint8_t *pixels, int32_t size, float scale, float top, float bottom);
int32_t wox_renderer_set_corner_radius(WoxRenderer *renderer, float physical_radius);

// WoxRendererGpuMemory carries what the graphics driver attributes to this process, already split
// by where the memory physically lives. System memory the driver holds on our behalf shows up in
// the process private working set; dedicated video memory does not. A unified memory adapter has
// no dedicated video memory at all, so its whole footprint counts against the process.
typedef struct WoxRendererGpuMemory {
  int64_t system_bytes;
  int64_t system_budget_bytes;
  int64_t dedicated_bytes;
  int64_t dedicated_budget_bytes;
  int32_t unified_memory;
} WoxRendererGpuMemory;

int32_t wox_renderer_process_gpu_memory(WoxRendererGpuMemory *memory);
int32_t wox_renderer_create(uintptr_t window_handle, uint32_t width, uint32_t height, int32_t enable_embedded_surface_overlay, int32_t force_warp, uint8_t waitable, WoxRenderer **renderer);
uintptr_t wox_renderer_frame_latency_handle(WoxRenderer *renderer);
int32_t wox_renderer_get_diagnostics(WoxRenderer *renderer, char *buffer, uint32_t buffer_size);
int32_t wox_renderer_uses_software_rendering(WoxRenderer *renderer);
int64_t wox_renderer_resident_bytes(WoxRenderer *renderer);
void wox_renderer_resource_stats(WoxRenderer *renderer, WoxRendererResourceStats *stats);
int32_t wox_renderer_resize(WoxRenderer *renderer, uint32_t width, uint32_t height);
int32_t wox_renderer_set_font_family(WoxRenderer *renderer, const char *font_family);
int32_t wox_renderer_clear_image_cache(WoxRenderer *renderer);
int32_t wox_renderer_trim(WoxRenderer *renderer);
int32_t wox_renderer_has_idle_resources(WoxRenderer *renderer);
int32_t wox_renderer_release_idle_resources(WoxRenderer *renderer);
int32_t wox_renderer_begin_frame(WoxRenderer *renderer, float scale, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_renderer_begin_region(WoxRenderer *renderer, float damage_x, float damage_y, float damage_width, float damage_height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
void wox_renderer_invalidate_caret(WoxRenderer *renderer);
void wox_renderer_capture_caret(WoxRenderer *renderer, float x, float y, float width, float height);
int32_t wox_renderer_repaint_caret(WoxRenderer *renderer, float scale, float x, float y, float width, float height, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_renderer_clear_rect(WoxRenderer *renderer, float x, float y, float width, float height);
int32_t wox_renderer_fill_rounded_rect(WoxRenderer *renderer, float x, float y, float width, float height, float radius, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_renderer_fill_convex_polygon(WoxRenderer *renderer, const float *points, int32_t point_count, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_renderer_fill_polygon(WoxRenderer *renderer, const float *points, int32_t point_count, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_renderer_stroke_rounded_rect(WoxRenderer *renderer, float x, float y, float width, float height, float radius, float stroke_width, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_renderer_draw_text(WoxRenderer *renderer, const char *text, float x, float y, float width, float height, float font_size, uint8_t font_weight, uint8_t font_family, uint8_t italic, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
// The utf8 variant takes an explicit byte length so Go strings need no NUL-terminated copy.
int32_t wox_renderer_draw_text_utf8(WoxRenderer *renderer, const char *text, int32_t text_len, float x, float y, float width, float height, float font_size, uint8_t font_weight, uint8_t font_family, uint8_t italic, float cell_width, uint8_t red, uint8_t green, uint8_t blue, uint8_t alpha);
int32_t wox_renderer_draw_image(WoxRenderer *renderer, uint64_t image_id, const uint8_t *pixels, uint32_t image_width, uint32_t image_height, uint32_t row_stride, uint8_t pixel_format, uint8_t supersampled, uint8_t transient, float x, float y, float width, float height, float rotation_radians, float corner_radius, float source_x, float source_y, float source_width, float source_height);
int32_t wox_renderer_floating_material(WoxRenderer *renderer, float x, float y, float width, float height, float radius, float blur_sigma, float blur_margin, float brightness, float saturation, uint8_t tint_red, uint8_t tint_green, uint8_t tint_blue, uint8_t tint_alpha, uint8_t edge_red, uint8_t edge_green, uint8_t edge_blue, uint8_t edge_alpha);
int32_t wox_renderer_begin_embedded_surface_overlay(WoxRenderer *renderer);
int32_t wox_renderer_create_webview_visual(WoxRenderer *renderer, void **visual, void **root_visual_target);
int32_t wox_renderer_set_webview_visual_bounds(WoxRenderer *renderer, void *visual, float x, float y, float width, float height, float corner_radius);
int32_t wox_renderer_remove_webview_visual(WoxRenderer *renderer, void *visual);
int32_t wox_renderer_set_clip_rect(WoxRenderer *renderer, float x, float y, float width, float height);
int32_t wox_renderer_set_clip_polygon(WoxRenderer *renderer, const float *points, int32_t point_count);
int32_t wox_renderer_set_transform(WoxRenderer *renderer, float a, float b, float c, float d, float tx, float ty);
int32_t wox_renderer_begin_edge_fade(WoxRenderer *renderer, float x, float y, float width, float height, float top, float bottom, int32_t backdrop);
int32_t wox_renderer_end_edge_fade(WoxRenderer *renderer);
int32_t wox_renderer_begin_opacity(WoxRenderer *renderer, float x, float y, float width, float height, float opacity, int32_t backdrop);
int32_t wox_renderer_clear_clip(WoxRenderer *renderer);
int32_t wox_renderer_measure_text(WoxRenderer *renderer, const char *text, float font_size, uint8_t font_weight, uint8_t font_family, uint8_t italic, float *width, float *height, float *baseline);
int32_t wox_renderer_measure_text_utf8(WoxRenderer *renderer, const char *text, int32_t text_len, float font_size, uint8_t font_weight, uint8_t font_family, uint8_t italic, float *width, float *height, float *baseline, float *carets, int32_t caret_count);
// Measures with the default Segoe UI plus YaHei UI fallback, without a window.
int32_t wox_renderer_measure_default_text_for_test(const char *text, float font_size, uint8_t font_weight, float *width, float *height, float *baseline);
int32_t wox_renderer_end_frame(WoxRenderer *renderer, uint8_t allow_defer, uint8_t discard);
int32_t wox_renderer_simulate_device_removed(WoxRenderer *renderer);
void wox_renderer_destroy(WoxRenderer *renderer);

#ifdef __cplusplus
}
#endif

#endif
