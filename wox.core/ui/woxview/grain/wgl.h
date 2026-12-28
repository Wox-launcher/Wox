#pragma once

#include <windows.h>
#include <GL/gl.h>
#include <GL/glext.h>

typedef struct { HWND window; HDC dc; HGLRC gl; } GrainContext;

// opengl32.dll exports only the legacy entry points. Resolve modern ones
// against this helper's private context, including the instanced draw.
#define GRAIN_GL_FUNCTIONS(X) \
  X(CreateShader) X(ShaderSource) X(CompileShader) X(GetShaderiv) X(DeleteShader) \
  X(CreateProgram) X(AttachShader) X(LinkProgram) X(GetProgramiv) X(UseProgram) \
  X(GenVertexArrays) X(BindVertexArray) X(GenFramebuffers) X(BindFramebuffer) \
  X(FramebufferTexture2D) X(CheckFramebufferStatus) X(GetUniformLocation) \
  X(Uniform1ui) X(Uniform2f) X(Uniform4fv) X(DrawArraysInstanced)

static PFNGLCREATESHADERPROC glCreateShader;
static PFNGLSHADERSOURCEPROC glShaderSource;
static PFNGLCOMPILESHADERPROC glCompileShader;
static PFNGLGETSHADERIVPROC glGetShaderiv;
static PFNGLDELETESHADERPROC glDeleteShader;
static PFNGLCREATEPROGRAMPROC glCreateProgram;
static PFNGLATTACHSHADERPROC glAttachShader;
static PFNGLLINKPROGRAMPROC glLinkProgram;
static PFNGLGETPROGRAMIVPROC glGetProgramiv;
static PFNGLUSEPROGRAMPROC glUseProgram;
static PFNGLGENVERTEXARRAYSPROC glGenVertexArrays;
static PFNGLBINDVERTEXARRAYPROC glBindVertexArray;
static PFNGLGENFRAMEBUFFERSPROC glGenFramebuffers;
static PFNGLBINDFRAMEBUFFERPROC glBindFramebuffer;
static PFNGLFRAMEBUFFERTEXTURE2DPROC glFramebufferTexture2D;
static PFNGLCHECKFRAMEBUFFERSTATUSPROC glCheckFramebufferStatus;
static PFNGLGETUNIFORMLOCATIONPROC glGetUniformLocation;
static PFNGLUNIFORM1UIPROC glUniform1ui;
static PFNGLUNIFORM2FPROC glUniform2f;
static PFNGLUNIFORM4FVPROC glUniform4fv;
static PFNGLDRAWARRAYSINSTANCEDPROC glDrawArraysInstanced;

static int begin_context(GrainContext *ctx) {
  ctx->window = CreateWindowExW(0, L"STATIC", L"", WS_POPUP, 0, 0, 1, 1, NULL, NULL, NULL, NULL);
  if (!ctx->window || !(ctx->dc = GetDC(ctx->window))) return 0;
  PIXELFORMATDESCRIPTOR format = {0};
  format.nSize = sizeof(format);
  format.nVersion = 1;
  format.dwFlags = PFD_DRAW_TO_WINDOW | PFD_SUPPORT_OPENGL;
  format.iPixelType = PFD_TYPE_RGBA;
  format.cColorBits = 32;
  int index = ChoosePixelFormat(ctx->dc, &format);
  if (!index || !SetPixelFormat(ctx->dc, index, &format)) return 0;
  ctx->gl = wglCreateContext(ctx->dc);
  if (!ctx->gl || !wglMakeCurrent(ctx->dc, ctx->gl)) return 0;
#define LOAD(name) do { \
    PROC ptr = wglGetProcAddress("gl" #name); \
    if ((uintptr_t)ptr <= 3 || (intptr_t)ptr == -1) return 0; \
    gl##name = (__typeof__(gl##name))ptr; \
  } while (0);
  GRAIN_GL_FUNCTIONS(LOAD)
#undef LOAD
  return 1;
}

static void end_context(GrainContext *ctx) {
  wglMakeCurrent(NULL, NULL);
  if (ctx->gl) wglDeleteContext(ctx->gl);
  if (ctx->dc) ReleaseDC(ctx->window, ctx->dc);
  if (ctx->window) DestroyWindow(ctx->window);
}
