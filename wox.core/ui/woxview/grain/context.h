#pragma once
#include <stddef.h>

#if defined(__APPLE__)
#define GL_SILENCE_DEPRECATION
#include <OpenGL/OpenGL.h>
#include <OpenGL/gl3.h>
typedef struct { CGLContextObj gl; } GrainContext;

// Use an offscreen accelerated context without creating an NSApplication.
static int begin_context(GrainContext *ctx) {
  CGLPixelFormatAttribute attrs[] = {kCGLPFAOpenGLProfile, (CGLPixelFormatAttribute)kCGLOGLPVersion_3_2_Core,
                                      kCGLPFAAccelerated, kCGLPFAAllowOfflineRenderers, 0};
  CGLPixelFormatObj format = NULL;
  GLint count;
  if (CGLChoosePixelFormat(attrs, &format, &count) != kCGLNoError || !format) return 0;
  CGLError result = CGLCreateContext(format, NULL, &ctx->gl);
  CGLReleasePixelFormat(format);
  return result == kCGLNoError && CGLSetCurrentContext(ctx->gl) == kCGLNoError;
}
static void end_context(GrainContext *ctx) {
  CGLSetCurrentContext(NULL);
  if (ctx->gl) CGLReleaseContext(ctx->gl);
}
#elif defined(__linux__)
#include <epoxy/egl.h>
#include <epoxy/gl.h>
typedef struct { EGLDisplay display; EGLContext gl; EGLSurface surface; } GrainContext;

// EGL avoids depending on a particular desktop or GTK window backend.
static int begin_context(GrainContext *ctx) {
  EGLint attrs[] = {EGL_SURFACE_TYPE, EGL_PBUFFER_BIT, EGL_RENDERABLE_TYPE, EGL_OPENGL_BIT, EGL_NONE};
  EGLint dims[] = {EGL_WIDTH, 1, EGL_HEIGHT, 1, EGL_NONE};
  EGLint count;
  EGLConfig config;
  ctx->display = eglGetDisplay(EGL_DEFAULT_DISPLAY);
  if (!ctx->display || !eglInitialize(ctx->display, NULL, NULL) || !eglBindAPI(EGL_OPENGL_API) ||
      !eglChooseConfig(ctx->display, attrs, &config, 1, &count) || !count) return 0;
  ctx->surface = eglCreatePbufferSurface(ctx->display, config, dims);
  ctx->gl = eglCreateContext(ctx->display, config, EGL_NO_CONTEXT, NULL);
  return ctx->surface && ctx->gl && eglMakeCurrent(ctx->display, ctx->surface, ctx->surface, ctx->gl)
         && epoxy_gl_version() >= 32;
}
static void end_context(GrainContext *ctx) {
  if (!ctx->display) return;
  eglMakeCurrent(ctx->display, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
  if (ctx->gl) eglDestroyContext(ctx->display, ctx->gl);
  if (ctx->surface) eglDestroySurface(ctx->display, ctx->surface);
  eglTerminate(ctx->display);
}
#else
#include "wgl.h"
#endif
