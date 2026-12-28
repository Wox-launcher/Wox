#pragma once
#include <epoxy/gl.h>
#include <stdbool.h>
#include "moving_sprites.h"

typedef struct {
  GLuint vao, buffer, atlas;
  WoxSpriteSegment segment;
  int64_t start_us;
} WoxGLSpritePlane;

typedef struct {
  GLuint program;
  GLint viewport, offset, content, front_clip;
  WoxGLSpritePlane back, front;
} WoxGLSprites;

extern const char *const wox_sprite_vertex_source;
extern const char *const wox_sprite_fragment_source;
bool wox_upload_sprites(WoxGLSprites *scene, bool front, WoxSpriteSegment segment, const uint8_t *pixels,
                        const WoxAtlasSprite *items, int64_t now_us);
void wox_release_sprites(WoxGLSprites *scene, bool current);
int64_t wox_sprite_deadline(const WoxGLSprites *scene);
void wox_composite_sprites(const WoxGLSprites *scene, GLuint content, int width, int height, float scale, int64_t now_us);
