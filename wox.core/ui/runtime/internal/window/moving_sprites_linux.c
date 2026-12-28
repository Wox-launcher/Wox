//go:build linux

#include "moving_sprites_linux.h"
#include <stddef.h>
#include <math.h>

// The retained UI texture uses the GL framebuffer origin. Atlas rows and all
// logical destinations start at the top left. One instance represents a quad.
const char *const wox_sprite_vertex_source =
    "#version 330 core\n"
    "layout(location=0) in vec4 source;\n"
    "layout(location=1) in vec4 destination;\n"
    "uniform vec2 viewport, offset;\n"
    "uniform sampler2D surface;\n"
    "uniform bool content;\n"
    "out vec2 uv;\n"
    "flat out vec4 limits;\n"
    "void main() {\n"
    "  vec2 p = vec2(gl_VertexID & 1, gl_VertexID >> 1);\n"
    "  if (content) {\n"
    "    gl_Position = vec4(p * 2.0 - 1.0, 0.0, 1.0);\n"
    "    uv = p;\n"
    "    limits = vec4(0, 0, 1, 1);\n"
    "  } else {\n"
    "    vec2 pos = (destination.xy + p * destination.zw + offset) / viewport;\n"
    "    gl_Position = vec4(pos.x * 2.0 - 1.0, 1.0 - pos.y * 2.0, 0.0, 1.0);\n"
    "    vec2 size = vec2(textureSize(surface, 0));\n"
    "    uv = (source.xy + p * source.zw) / size;\n"
    // Clamp to texel centers so bilinear sampling cannot bleed across atlas cells.
    "    vec2 margin = min(vec2(0.5), source.zw * 0.5);\n"
    "    limits = vec4(source.xy + margin, source.xy + source.zw - margin) / size.xyxy;\n"
    "  }\n"
    "}\n";

const char *const wox_sprite_fragment_source =
    "#version 330 core\n"
    "uniform sampler2D surface;\n"
    "uniform vec4 front_clip;\n"
    "in vec2 uv;\n"
    "flat in vec4 limits;\n"
    "out vec4 color;\n"
    "void main() {\n"
    "  color = texture(surface, clamp(uv, limits.xy, limits.zw));\n"
    "  if (front_clip.z > 0.0) {\n"
    "    vec2 half_size = front_clip.xy;\n"
    "    float radius = front_clip.w;\n"
    "    vec2 q = abs(gl_FragCoord.xy - half_size) - half_size + front_clip.z + radius;\n"
    "    float dist = length(max(q, vec2(0.0))) + min(max(q.x, q.y), 0.0) - radius;\n"
    "    color *= clamp(0.5 - dist, 0.0, 1.0);\n"
    "  }\n"
    "}\n";

static void release_plane(WoxGLSpritePlane *plane) {
  if (plane->atlas) glDeleteTextures(1, &plane->atlas);
  if (plane->buffer) glDeleteBuffers(1, &plane->buffer);
  if (plane->vao) glDeleteVertexArrays(1, &plane->vao);
  *plane = (WoxGLSpritePlane){0};
}

// Abandon stale names when the GL area was unrealized without a current context.
void wox_release_sprites(WoxGLSprites *scene, bool current) {
  if (current && scene->program) {
    release_plane(&scene->back);
    release_plane(&scene->front);
    glDeleteProgram(scene->program);
  }
  *scene = (WoxGLSprites){0};
}

// Only host samples upload instance data. Screen refreshes update one uniform
// per plane and never rebuild the launcher's text or widget tree.
bool wox_upload_sprites(WoxGLSprites *scene, bool front, WoxSpriteSegment s, const uint8_t *pixels,
                        const WoxAtlasSprite *items, int64_t now_us) {
  WoxGLSpritePlane *plane = front ? &scene->front : &scene->back;
  if (!s.image_id) {
    release_plane(plane);
    return true;
  }
  if (!scene->program) return false;
  if (!plane->vao) {
    scene->viewport = glGetUniformLocation(scene->program, "viewport");
    scene->offset = glGetUniformLocation(scene->program, "offset");
    scene->content = glGetUniformLocation(scene->program, "content");
    scene->front_clip = glGetUniformLocation(scene->program, "front_clip");
    glGenVertexArrays(1, &plane->vao);
    glGenBuffers(1, &plane->buffer);
    glGenTextures(1, &plane->atlas);
    if (!plane->vao || !plane->buffer || !plane->atlas) return false;
    glBindVertexArray(plane->vao);
    glBindBuffer(GL_ARRAY_BUFFER, plane->buffer);
    glEnableVertexAttribArray(0);
    glEnableVertexAttribArray(1);
    glVertexAttribPointer(0, 4, GL_FLOAT, GL_FALSE, sizeof(*items), NULL);
    glVertexAttribPointer(1, 4, GL_FLOAT, GL_FALSE, sizeof(*items), (const void *)offsetof(WoxAtlasSprite, x));
    glVertexAttribDivisor(0, 1);
    glVertexAttribDivisor(1, 1);
    glBindVertexArray(0);
  }
  glBindBuffer(GL_ARRAY_BUFFER, plane->buffer);
  // The full-screen draw also binds this VAO when the viewport has no particles.
  glBufferData(GL_ARRAY_BUFFER, (size_t)(s.count ? s.count : 1) * sizeof(*items), s.count ? items : NULL, GL_STREAM_DRAW);
  glBindBuffer(GL_ARRAY_BUFFER, 0);
  if (plane->segment.image_id != s.image_id) {
    glActiveTexture(GL_TEXTURE0);
    glBindTexture(GL_TEXTURE_2D, plane->atlas);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
    glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
    glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA8, s.width, s.height, 0, GL_RGBA, GL_UNSIGNED_BYTE, pixels);
    glBindTexture(GL_TEXTURE_2D, 0);
  }
  plane->segment = s;
  plane->start_us = now_us - (int64_t)(s.age * 1000000.0);
  return glGetError() == GL_NO_ERROR;
}

int64_t wox_sprite_deadline(const WoxGLSprites *scene) {
  int64_t back = scene->back.start_us + (int64_t)(scene->back.segment.duration * 1000000.0);
  int64_t front = scene->front.start_us + (int64_t)(scene->front.segment.duration * 1000000.0);
  return back > front ? back : front;
}

// Use an absolute phase so dropped refreshes never slow or restart the field.
static void draw_plane(const WoxGLSprites *scene, const WoxGLSpritePlane *plane, int64_t now_us) {
  const WoxSpriteSegment *s = &plane->segment;
  if (!s->count) return;
  float progress = (float)fmin(1.0, fmax(0.0, (now_us - plane->start_us) / (s->duration * 1000000.0)));
  glBindVertexArray(plane->vao);
  glBindTexture(GL_TEXTURE_2D, plane->atlas);
  glUniform1i(scene->content, GL_FALSE);
  glUniform2f(scene->offset, s->dx * progress, s->dy * progress);
  glDrawArraysInstanced(GL_TRIANGLE_STRIP, 0, 4, s->count);
}

// Always target the GTK drawable. Blending into the retained UI framebuffer
// would leave every previous position behind on the next partial repaint.
void wox_composite_sprites(const WoxGLSprites *scene, GLuint content, int width, int height, float scale, int64_t now_us) {
  const WoxSpriteSegment *fill = &scene->back.segment;
  float a = fill->alpha / 255.0f;
  glViewport(0, 0, width, height);
  glDisable(GL_SCISSOR_TEST);
  glDisable(GL_DEPTH_TEST);
  glClearColor(fill->red * a / 255.0f, fill->green * a / 255.0f, fill->blue * a / 255.0f, a);
  glClear(GL_COLOR_BUFFER_BIT);
  glEnable(GL_BLEND);
  glBlendEquation(GL_FUNC_ADD);
  glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
  glActiveTexture(GL_TEXTURE0);
  glUseProgram(scene->program);
  glUniform2f(scene->viewport, width / scale, height / scale);
  glUniform4f(scene->front_clip, 0, 0, 0, 0);
  draw_plane(scene, &scene->back, now_us);
  glBindVertexArray(scene->back.vao ? scene->back.vao : scene->front.vao);
  glBindTexture(GL_TEXTURE_2D, content);
  glUniform1i(scene->content, GL_TRUE);
  glDrawArrays(GL_TRIANGLE_STRIP, 0, 4);
  const WoxSpriteSegment *front = &scene->front.segment;
  if (front->inset > 0) {
    glUniform4f(scene->front_clip, width * 0.5f, height * 0.5f, front->inset * scale, fmaxf(0, front->radius - front->inset) * scale);
  }
  draw_plane(scene, &scene->front, now_us);
  glBindTexture(GL_TEXTURE_2D, 0);
  glBindVertexArray(0);
  glUseProgram(0);
}
