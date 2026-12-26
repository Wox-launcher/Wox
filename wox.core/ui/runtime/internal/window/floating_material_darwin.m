//go:build darwin

#import "floating_material_darwin.h"
#import <Accelerate/Accelerate.h>
#include <math.h>
#include <string.h>
#include <sys/mman.h>

void wox_darwin_release_blur_workspace(WoxDarwinBlurWorkspace *workspace) {
  if (workspace->data != NULL) {
    munmap(workspace->data, workspace->capacity);
    *workspace = (WoxDarwinBlurWorkspace){0};
  }
}

// vImage otherwise allocates a large temporary block for each pass. Keep the
// samples and shared temporary storage outside malloc's reusable size classes.
static bool reserve_blur_workspace(WoxDarwinBlurWorkspace *workspace, size_t required) {
  if (required <= workspace->capacity) return true;
  wox_darwin_release_blur_workspace(workspace);
  void *data = mmap(NULL, required, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0);
  if (data == MAP_FAILED) return false;
  workspace->data = data;
  workspace->capacity = required;
  return true;
}

// Blur only the physical sample region, leaving all output clipping to CoreGraphics.
// A half-logical-resolution sample and three box passes approximate the shared
// Gaussian without a GPU device or persistent window-sized scratch buffers.
bool wox_darwin_blur_material(WoxDarwinBlurWorkspace *workspace, CGContextRef context, float scale, CGAffineTransform transform, CGRect bounds, float radius, float sigma, float margin, float brightness, float saturation, uint8_t red, uint8_t green, uint8_t blue) {
  if (context == NULL || scale <= 0 || (sigma <= 0 && brightness == 1 && saturation == 1) || CGRectIsEmpty(bounds)) {
    return false;
  }
  size_t width = CGBitmapContextGetWidth(context);
  size_t height = CGBitmapContextGetHeight(context);
  size_t stride = CGBitmapContextGetBytesPerRow(context);
  uint8_t *pixels = CGBitmapContextGetData(context);
  if (pixels == NULL || CGRectIsEmpty(CGRectIntersection(bounds, CGContextGetClipBoundingBox(context)))) {
    return false;
  }
  CGRect target_bounds = CGRectApplyAffineTransform(bounds, transform);
  size_t left = fmin(width, fmax(0, floor((CGRectGetMinX(target_bounds) - margin) * scale)));
  size_t top = fmin(height, fmax(0, floor((CGRectGetMinY(target_bounds) - margin) * scale)));
  size_t right = fmin(width, fmax(0, ceil((CGRectGetMaxX(target_bounds) + margin) * scale)));
  size_t bottom = fmin(height, fmax(0, ceil((CGRectGetMaxY(target_bounds) + margin) * scale)));
  if (right <= left || bottom <= top) {
    return false;
  }
  size_t region_width = right - left;
  size_t region_height = bottom - top;
  // Blur removes detail at this scale anyway; avoid CPU convolution and tone mapping
  // at Retina resolution for every frame of a scrolling result list.
  float sample_factor = sigma < 2 ? 1 : scale * 2;
  size_t sample_width = fmax(1, ceil(region_width / sample_factor));
  size_t sample_height = fmax(1, ceil(region_height / sample_factor));
  if (sample_width > SIZE_MAX / 4 / sample_height) return false;
  size_t sample_stride = sample_width * 4;
  size_t size = sample_stride * sample_height;
  vImage_Buffer backdrop = {pixels + top * stride + left * 4, region_height, region_width, stride};
  vImage_Buffer input = {NULL, sample_height, sample_width, sample_stride};
  vImage_Buffer output = input;
  // Three box kernels of width 2*sigma have total variance approximately sigma².
  uint32_t kernel_width = (uint32_t)fmax(1, floor(2 * sigma * scale * sample_width / region_width)) | 1;
  uint32_t kernel_height = (uint32_t)fmax(1, floor(2 * sigma * scale * sample_height / region_height)) | 1;
  // Tone-only materials need a full-resolution sample but no convolution buffer.
  bool convolve = kernel_width > 1 || kernel_height > 1;
  vImage_Flags flags = kvImageEdgeExtend;
  // For small samples such as the toolbar, scheduling tiles for each pass
  // costs more than the blur and can require megabytes of per-tile scratch.
  // Use the same flags when sizing the workspace and running the passes.
  if (size <= 128 * 1024) flags |= kvImageDoNotTile;
  bool resample = sample_width != region_width || sample_height != region_height;
  vImage_Error scale_bytes = resample ? vImageScale_ARGB8888(&backdrop, &input, NULL, kvImageGetTempBufferSize) : 0;
  vImage_Error box_bytes = convolve ? vImageBoxConvolve_ARGB8888(&input, &output, NULL, 0, 0, kernel_height, kernel_width, NULL, flags | kvImageGetTempBufferSize) : 0;
  if (scale_bytes < 0 || box_bytes < 0 || size > SIZE_MAX - 63) return false;

  // The two sample buffers swap roles. Scaling and convolution run in sequence,
  // so only the larger temporary area is needed, aligned independently of stride.
  size_t span = (size + 63) & ~(size_t)63;
  size_t temporary = scale_bytes > box_bytes ? scale_bytes : box_bytes;
  size_t buffers = convolve ? 2 : 1;
  if (span > (SIZE_MAX - temporary) / buffers || !reserve_blur_workspace(workspace, buffers * span + temporary)) return false;
  input.data = workspace->data;
  if (convolve) output.data = (uint8_t *)workspace->data + span;
  void *temp = temporary ? (uint8_t *)workspace->data + buffers * span : NULL;
  CGContextFlush(context);
  vImage_Error status = kvImageNoError;
  if (resample) {
    status = vImageScale_ARGB8888(&backdrop, &input, temp, kvImageNoFlags);
  } else {
    // Even an identity scale asks vImage for an image-sized temporary buffer.
    for (size_t row = 0; row < sample_height; row++) {
      memcpy((uint8_t *)input.data + row * sample_stride, (uint8_t *)backdrop.data + row * stride, sample_stride);
    }
  }
  for (int pass = 0; convolve && pass < 3 && status == kvImageNoError; pass++) {
    status = vImageBoxConvolve_ARGB8888(&input, &output, temp, 0, 0, kernel_height, kernel_width, NULL, flags);
    vImage_Buffer swap = input;
    input = output;
    output = swap;
  }
  if (status != kvImageNoError) {
    return false;
  }
  // Match the Windows backdrop contrast/chroma compression in premultiplied BGRA.
  // The bias scales with sampled alpha, so transparent content stays transparent.
  const float tint[] = {blue, green, red};
  const float tint_luma = 0.2126f * red + 0.7152f * green + 0.0722f * blue;
  uint8_t *blurred = input.data;
  for (size_t offset = 0; offset < size; offset += 4) {
    float alpha = blurred[offset + 3] / 255.0f;
    float luma = 0.2126f * blurred[offset + 2] + 0.7152f * blurred[offset + 1] + 0.0722f * blurred[offset];
    for (int channel = 0; channel < 3; channel++) {
      float value = 0.125f * (blurred[offset + channel] + luma) + (tint[channel] - 0.125f * (tint[channel] + tint_luma)) * alpha;
      blurred[offset + channel] = (uint8_t)fminf(blurred[offset + 3], fmaxf(0, roundf(value)));
    }
    // Keep the original alpha: these controls alter the sampled light, not an overlay tint.
    if (brightness != 1.0f || saturation != 1.0f) {
      luma = 0.2126f * blurred[offset + 2] + 0.7152f * blurred[offset + 1] + 0.0722f * blurred[offset];
      for (int channel = 0; channel < 3; channel++) {
        float value = brightness * (luma + saturation * (blurred[offset + channel] - luma));
        blurred[offset + channel] = (uint8_t)fminf(blurred[offset + 3], fmaxf(0, roundf(value)));
      }
    }
  }
  CGColorSpaceRef color_space = CGBitmapContextGetColorSpace(context);
  CGContextRef sample = CGBitmapContextCreate(blurred, sample_width, sample_height, 8, sample_stride, color_space, kCGImageAlphaPremultipliedFirst | kCGBitmapByteOrder32Little);
  CGImageRef image = sample != NULL ? CGBitmapContextCreateImage(sample) : NULL;
  bool painted = image != NULL;
  if (painted) {
    CGFloat corner = fmin(fmax(0, radius), fmin(bounds.size.width, bounds.size.height) / 2);
    CGPathRef path = CGPathCreateWithRoundedRect(bounds, corner, corner, NULL);
    CGContextSaveGState(context);
    CGContextAddPath(context, path);
    CGContextClip(context);
    // The silhouette is now fixed in device space; the sampled image uses target axes, not the surface's local matrix.
    CGContextConcatCTM(context, CGAffineTransformInvert(transform));
    // Replace sampled alpha rather than compositing a second copy of the backdrop.
    CGContextSetBlendMode(context, kCGBlendModeCopy);
    CGContextSetInterpolationQuality(context, kCGInterpolationLow);
    CGRect target = CGRectMake(left / scale, top / scale, region_width / scale, region_height / scale);
    CGContextTranslateCTM(context, target.origin.x, CGRectGetMaxY(target));
    CGContextScaleCTM(context, 1, -1);
    CGContextDrawImage(context, CGRectMake(0, 0, target.size.width, target.size.height), image);
    CGContextRestoreGState(context);
    CGPathRelease(path);
    CGImageRelease(image);
  }
  if (sample != NULL) {
    CGContextRelease(sample);
  }
  return painted;
}
