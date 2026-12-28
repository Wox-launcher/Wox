//go:build cgo && (darwin || linux || windows)

#include "grain.h"
#include "context.h"

static GLuint compile_stage(GLenum stage, const char *source) {
  GLuint shader = glCreateShader(stage);
  glShaderSource(shader, 1, &source, NULL);
  glCompileShader(shader);
  GLint compiled = 0;
  glGetShaderiv(shader, GL_COMPILE_STATUS, &compiled);
  if (!compiled) {
    glDeleteShader(shader);
    return 0;
  }
  return shader;
}

// All objects share a private offscreen context, destroyed before the
// helper replies. Never upload or read back a full launcher-sized frame.
int wox_grain(int w, int h, float sx, float sy, WoxGrainLayer *layers, int count,
              const char *vertex, const char *fragment, uint8_t *out) {
  GrainContext ctx = {0};
  int ok = 0;
  if (!begin_context(&ctx)) goto done;
  GLuint vs = compile_stage(GL_VERTEX_SHADER, vertex);
  GLuint fs = compile_stage(GL_FRAGMENT_SHADER, fragment);
  if (!vs || !fs) goto done;
  GLuint program = glCreateProgram();
  glAttachShader(program, vs);
  glAttachShader(program, fs);
  glLinkProgram(program);
  GLint linked = 0;
  glGetProgramiv(program, GL_LINK_STATUS, &linked);
  if (!linked) goto done;
  glUseProgram(program);
  GLuint vao, texture, target;
  glGenVertexArrays(1, &vao);
  glBindVertexArray(vao);
  glGenTextures(1, &texture);
  glBindTexture(GL_TEXTURE_2D, texture);
  glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA8, w, h, 0, GL_RGBA, GL_UNSIGNED_BYTE, NULL);
  glGenFramebuffers(1, &target);
  glBindFramebuffer(GL_FRAMEBUFFER, target);
  glFramebufferTexture2D(GL_FRAMEBUFFER, GL_COLOR_ATTACHMENT0, GL_TEXTURE_2D, texture, 0);
  if (glCheckFramebufferStatus(GL_FRAMEBUFFER) != GL_FRAMEBUFFER_COMPLETE) goto done;
  glViewport(0, 0, w, h);
  glDisable(GL_DITHER);
  glEnable(GL_BLEND);
  glBlendFunc(GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
  glClearColor(0, 0, 0, 0);
  glClear(GL_COLOR_BUFFER_BIT);
  glUniform2f(glGetUniformLocation(program, "viewport"), (float)w, (float)h);
  glUniform2f(glGetUniformLocation(program, "density"), sx, sy);
  GLint seed = glGetUniformLocation(program, "seed");
  GLint ink = glGetUniformLocation(program, "ink");
  GLint shape = glGetUniformLocation(program, "shape");
  for (int i = 0; i < count; i++) {
    glUniform1ui(seed, layers[i].seed);
    glUniform4fv(ink, 1, layers[i].rgba);
    glUniform4fv(shape, 1, layers[i].shape);
    glDrawArraysInstanced(GL_TRIANGLE_STRIP, 0, 4, layers[i].count * 4);
  }
  glReadPixels(0, 0, w, h, GL_RGBA, GL_UNSIGNED_BYTE, out);
  ok = glGetError() == GL_NO_ERROR;
done:
  end_context(&ctx);
  return ok;
}
