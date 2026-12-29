#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <d2d1.h>
#include <dcompanimation.h>
#include <algorithm>
#include <cmath>
#include "moving_sprites_windows.h"

// A surface can be shared by all visuals sampling the same atlas. BeginDraw
// may place it at a non-zero origin in a larger composition texture.
HRESULT wox_upload_surface(IDCompositionDevice *device, UINT width, UINT height, const uint8_t *rgba, IDCompositionSurface **out) {
  IDCompositionSurface *surface = nullptr;
  HRESULT hr = device->CreateSurface(width, height, DXGI_FORMAT_B8G8R8A8_UNORM, DXGI_ALPHA_MODE_PREMULTIPLIED, &surface);
  if (FAILED(hr)) return hr;
  IDXGISurface *target = nullptr;
  POINT origin = {};
  hr = surface->BeginDraw(nullptr, __uuidof(IDXGISurface), reinterpret_cast<void **>(&target), &origin);
  if (SUCCEEDED(hr)) {
    ID3D11Texture2D *texture = nullptr;
    hr = target->QueryInterface(__uuidof(ID3D11Texture2D), reinterpret_cast<void **>(&texture));
    if (SUCCEEDED(hr)) {
      ID3D11Device *d3d = nullptr;
      ID3D11DeviceContext *context = nullptr;
      texture->GetDevice(&d3d);
      d3d->GetImmediateContext(&context);
      std::vector<uint8_t> bgra(static_cast<size_t>(width) * height * 4);
      for (size_t i = 0; i < bgra.size(); i += 4) {
        bgra[i] = rgba[i + 2];
        bgra[i + 1] = rgba[i + 1];
        bgra[i + 2] = rgba[i];
        bgra[i + 3] = rgba[i + 3];
      }
      UINT x = static_cast<UINT>(origin.x), y = static_cast<UINT>(origin.y);
      D3D11_BOX region = {x, y, 0, x + width, y + height, 1};
      context->UpdateSubresource(texture, 0, &region, bgra.data(), width * 4, 0);
      context->Release();
      d3d->Release();
      texture->Release();
    }
    target->Release();
    HRESULT end = surface->EndDraw();
    if (SUCCEEDED(hr)) hr = end;
  }
  if (FAILED(hr)) surface->Release();
  else *out = surface;
  return hr;
}

// Anchor both axes to the sampled phase, including time spent encoding the UI.
static HRESULT animate_axis(IDCompositionDevice *device, IDCompositionVisual *group, bool horizontal,
                            float delta, double duration, LARGE_INTEGER origin) {
  if (delta == 0) return horizontal ? group->SetOffsetX(0.0f) : group->SetOffsetY(0.0f);
  IDCompositionAnimation *animation = nullptr;
  HRESULT hr = device->CreateAnimation(&animation);
  if (FAILED(hr)) return hr;
  hr = animation->SetAbsoluteBeginTime(origin);
  if (SUCCEEDED(hr)) hr = animation->AddCubic(0.0, 0.0f, static_cast<float>(delta / duration), 0.0f, 0.0f);
  if (SUCCEEDED(hr)) hr = animation->End(duration, delta);
  if (SUCCEEDED(hr)) hr = horizontal ? group->SetOffsetX(animation) : group->SetOffsetY(animation);
  animation->Release();
  return hr;
}

// Remove the subtree before releasing our references. This also handles an
// incomplete first frame, a device reset or a switch back to raster painting.
void WoxSpritePlane::clear(IDCompositionVisual *root) {
  if (clip != nullptr) {
    root->RemoveVisual(clip);
    clip->Release();
  }
  for (auto *item : items) item->Release();
  if (group != nullptr) group->Release();
  if (base != nullptr) base->Release();
  if (atlas != nullptr) atlas->Release();
  *this = WoxSpritePlane{};
}

// Reuse the visual tree across host refreshes. Only the parent has animations,
// so DirectComposition can advance the entire field between WARP presents.
HRESULT WoxSpritePlane::update(IDCompositionDevice *device, IDCompositionVisual *root, IDCompositionVisual *content,
                               bool front, UINT w, UINT h, float scale, const WoxSpriteSegment &s,
                               const uint8_t *pixels, const WoxAtlasSprite *sprites) {
  if (s.image_id == 0) {
    clear(root);
    return S_OK;
  }
  LARGE_INTEGER now, frequency;
  QueryPerformanceFrequency(&frequency);
  QueryPerformanceCounter(&now);
  now.QuadPart -= static_cast<LONGLONG>(frequency.QuadPart * s.age);
  HRESULT hr = S_OK;
  if (clip == nullptr) {
    hr = device->CreateVisual(&clip);
    if (SUCCEEDED(hr)) hr = device->CreateVisual(&group);
    if (!front && SUCCEEDED(hr)) hr = device->CreateVisual(&base);
    if (base && SUCCEEDED(hr)) hr = clip->AddVisual(base, FALSE, nullptr);
    if (SUCCEEDED(hr)) hr = clip->AddVisual(group, TRUE, base);
    if (SUCCEEDED(hr)) hr = root->AddVisual(clip, front, content);
    if (FAILED(hr)) return hr;
  }
  if (width != w || height != h || radius != s.radius * scale || inset != s.inset * scale) {
    width = w;
    height = h;
    radius = s.radius * scale;
    inset = s.inset * scale;
    IDCompositionRectangleClip *mask = nullptr;
    hr = device->CreateRectangleClip(&mask);
    if (FAILED(hr)) return hr;
    hr = wox_set_visual_clip(clip, mask, width, height, radius, inset);
    mask->Release();
    if (SUCCEEDED(hr) && base) {
      hr = base->SetBitmapInterpolationMode(DCOMPOSITION_BITMAP_INTERPOLATION_MODE_NEAREST_NEIGHBOR);
      if (SUCCEEDED(hr)) hr = base->SetTransform(D2D1::Matrix3x2F::Scale(static_cast<float>(w), static_cast<float>(h)));
    }
    if (FAILED(hr)) return hr;
  }
  const uint32_t rgba = RGB(s.red, s.green, s.blue) | (static_cast<uint32_t>(s.alpha) << 24);
  if (base && rgba != color) {
    const uint8_t fill[] = {static_cast<uint8_t>(s.red * s.alpha / 255), static_cast<uint8_t>(s.green * s.alpha / 255),
                            static_cast<uint8_t>(s.blue * s.alpha / 255), s.alpha};
    IDCompositionSurface *solid = nullptr;
    hr = wox_upload_surface(device, 1, 1, fill, &solid);
    if (FAILED(hr)) return hr;
    hr = base->SetContent(solid);
    solid->Release();
    if (FAILED(hr)) return hr;
    color = rgba;
  }
  const bool changed = s.image_id != image_id;
  if (changed) {
    IDCompositionSurface *next = nullptr;
    hr = wox_upload_surface(device, s.width, s.height, pixels, &next);
    if (FAILED(hr)) return hr;
    if (atlas) atlas->Release();
    atlas = next;
    image_id = s.image_id;
    bytes = static_cast<uint64_t>(s.width) * s.height * 4;
  }
  while (items.size() > static_cast<size_t>(s.count)) {
    hr = group->RemoveVisual(items.back());
    if (FAILED(hr)) return hr;
    items.back()->Release();
    items.pop_back();
  }
  for (int32_t i = 0; i < s.count; ++i) {
    bool added = items.size() == static_cast<size_t>(i);
    if (added) {
      IDCompositionVisual *item = nullptr;
      hr = device->CreateVisual(&item);
      if (FAILED(hr)) return hr;
      items.push_back(item);
      // FALSE with a null sibling appends above every earlier atlas item.
      hr = group->AddVisual(item, FALSE, nullptr);
    }
    auto *item = items[i];
    if (SUCCEEDED(hr) && (added || changed)) hr = item->SetContent(atlas);
    const auto &p = sprites[i];
    // A visual clip is in source pixels and follows the visual's transform.
    if (SUCCEEDED(hr)) hr = item->SetClip(D2D1::RectF(p.sx, p.sy, p.sx + p.sw, p.sy + p.sh));
    float sx = scale * p.w / p.sw, sy = scale * p.h / p.sh;
    if (SUCCEEDED(hr)) hr = item->SetTransform(D2D1::Matrix3x2F(sx, 0, 0, sy, p.x * scale - p.sx * sx, p.y * scale - p.sy * sy));
    if (FAILED(hr)) return hr;
  }
  hr = animate_axis(device, group, true, s.dx * scale, s.duration, now);
  if (SUCCEEDED(hr)) hr = animate_axis(device, group, false, s.dy * scale, s.duration, now);
  return hr;
}
