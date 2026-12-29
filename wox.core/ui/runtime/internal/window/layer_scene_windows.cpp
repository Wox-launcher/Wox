#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <d2d1.h>
#include <dcompanimation.h>
#include <algorithm>
#include "moving_sprites_windows.h"
#include "layer_scene_windows.h"

using Microsoft::WRL::ComPtr;

// Install only changing channels. DirectComposition evaluates a polynomial in
// seconds since the start of each segment, while the recorder uses unit time.
template <typename Setter>
static HRESULT animate(WoxLayerTree *tree, const WoxLayerKey *keys, int count, double offset, bool loop,
                       float WoxLayerKey::*field, Setter set) {
  bool constant = true;
  for (int i = 1; i < count; ++i) constant &= keys[i].*field == keys[0].*field;
  if (constant) return set(keys[0].*field);

  ComPtr<IDCompositionAnimation> curve;
  HRESULT hr = tree->device->CreateAnimation(&curve);
  LARGE_INTEGER start = tree->start;
  start.QuadPart -= static_cast<LONGLONG>(tree->frequency.QuadPart * offset);
  if (SUCCEEDED(hr)) hr = curve->SetAbsoluteBeginTime(start);
  for (int i = 1; SUCCEEDED(hr) && i < count; ++i) {
    const auto &a = keys[i - 1], &b = keys[i];
    const double dt = b.at - a.at;
    const double delta = b.*field - a.*field;
    // A stepped transition has a held key one nanosecond before the jump.
    // Keep the hold instead of submitting an ill-conditioned polynomial.
    const double slope = dt < 1e-8 ? 0 : delta / dt;
    const double linear = b.cubic ? 3 * b.y1 * slope : slope;
    const double quadratic = b.cubic ? 3 * (b.y2 - 2 * b.y1) * slope / dt : 0;
    const double cubic = b.cubic ? (1 + 3 * (b.y1 - b.y2)) * slope / (dt * dt) : 0;
    hr = curve->AddCubic(a.at, a.*field, static_cast<float>(linear), static_cast<float>(quadratic), static_cast<float>(cubic));
  }
  const auto &last = keys[count - 1];
  if (SUCCEEDED(hr)) hr = loop ? curve->AddRepeat(last.at, last.at) : curve->End(last.at, last.*field);
  if (SUCCEEDED(hr)) hr = set(curve.Get());
  return hr;
}

// Apply opacity after composing siblings, including overlapping translucent images.
static HRESULT opacity_group(IDCompositionDevice *device, IDCompositionVisual *visual, IDCompositionEffectGroup **effect) {
  HRESULT hr = device->CreateEffectGroup(effect);
  if (SUCCEEDED(hr)) hr = visual->SetEffect(*effect);
  return hr;
}

// Child geometry and pivots already share scene-local physical coordinates.
static HRESULT set_motion(WoxLayerTree *tree, IDCompositionVisual *visual, WoxLayerBox pivot,
                          const WoxLayerKey *keys, int count, double offset, bool loop) {
  bool scale = false, rotate = false, fade = false;
  for (int i = 0; i < count; ++i) {
    scale |= keys[i].scale != 1;
    rotate |= keys[i].degrees != 0;
    fade |= keys[i].opacity != 1;
  }
  HRESULT hr = S_OK;
  ComPtr<IDCompositionScaleTransform> zoom;
  ComPtr<IDCompositionRotateTransform> turn;
  if (scale) {
    hr = tree->device->CreateScaleTransform(&zoom);
    if (SUCCEEDED(hr)) hr = zoom->SetCenterX(pivot.x);
    if (SUCCEEDED(hr)) hr = zoom->SetCenterY(pivot.y);
    if (SUCCEEDED(hr)) hr = animate(tree, keys, count, offset, loop, &WoxLayerKey::scale, [&](auto v) {
      HRESULT result = zoom->SetScaleX(v);
      return FAILED(result) ? result : zoom->SetScaleY(v);
    });
  }
  if (SUCCEEDED(hr) && rotate) {
    hr = tree->device->CreateRotateTransform(&turn);
    if (SUCCEEDED(hr)) hr = turn->SetCenterX(pivot.x);
    if (SUCCEEDED(hr)) hr = turn->SetCenterY(pivot.y);
    if (SUCCEEDED(hr)) hr = animate(tree, keys, count, offset, loop, &WoxLayerKey::degrees, [&](auto v) { return turn->SetAngle(v); });
  }
  if (SUCCEEDED(hr) && scale && rotate) {
    IDCompositionTransform *parts[] = {zoom.Get(), turn.Get()};
    ComPtr<IDCompositionTransform> both;
    hr = tree->device->CreateTransformGroup(parts, 2, &both);
    if (SUCCEEDED(hr)) hr = visual->SetTransform(both.Get());
  } else if (SUCCEEDED(hr) && scale) {
    hr = visual->SetTransform(zoom.Get());
  } else if (SUCCEEDED(hr) && rotate) {
    hr = visual->SetTransform(turn.Get());
  }
  if (SUCCEEDED(hr)) hr = animate(tree, keys, count, offset, loop, &WoxLayerKey::x, [&](auto v) { return visual->SetOffsetX(v); });
  if (SUCCEEDED(hr)) hr = animate(tree, keys, count, offset, loop, &WoxLayerKey::y, [&](auto v) { return visual->SetOffsetY(v); });
  if (SUCCEEDED(hr) && fade) {
    ComPtr<IDCompositionEffectGroup> effect;
    hr = opacity_group(tree->device, visual, &effect);
    if (SUCCEEDED(hr)) hr = animate(tree, keys, count, offset, loop, &WoxLayerKey::opacity, [&](auto v) { return effect->SetOpacity(v); });
  }
  return hr;
}

// Local clips move with the scene. Only the base is outside its opacity group.
static HRESULT place(IDCompositionDevice *device, IDCompositionVisual *visual, WoxLayerBox box) {
  HRESULT hr = visual->SetOffsetX(box.x);
  if (SUCCEEDED(hr)) hr = visual->SetOffsetY(box.y);
  if (FAILED(hr)) return hr;
  if (box.radius == 0) return visual->SetClip(D2D1::RectF(0, 0, box.width, box.height));
  ComPtr<IDCompositionRectangleClip> clip;
  hr = device->CreateRectangleClip(&clip);
  if (SUCCEEDED(hr)) hr = wox_set_visual_clip(visual, clip.Get(), box.width, box.height, box.radius);
  return hr;
}

// The parent holds a reference to each attached child. Preserve insertion order.
static HRESULT add_child(IDCompositionDevice *device, IDCompositionVisual *parent, IDCompositionVisual **child) {
  HRESULT hr = device->CreateVisual(child);
  if (SUCCEEDED(hr)) hr = parent->AddVisual(*child, FALSE, nullptr);
  return hr;
}

// Discard a changed suffix, retaining the stable backdrop across transient events.
extern "C" int32_t wox_layers_trim(WoxLayerTree *tree, int32_t count) {
  tree->nodes.clear();
  HRESULT result = S_OK;
  while (tree->scenes.size() > static_cast<size_t>(count)) {
    auto &scene = tree->scenes.back();
    HRESULT hr = tree->root->RemoveVisual(scene.root.Get());
    if (FAILED(hr)) result = hr;
    tree->bytes -= scene.bytes;
    tree->scenes.pop_back();
  }
  return result;
}

// All items in a scene share one QPC origin, including time spent uploading.
extern "C" int32_t wox_layers_begin(WoxLayerTree *tree, WoxLayerBox box, WoxLayerBox base, const uint8_t *fill, float opacity, double age, int32_t front) {
  auto *device = tree->device;
  if (!device) return E_INVALIDARG;
  QueryPerformanceFrequency(&tree->frequency);
  QueryPerformanceCounter(&tree->start);
  tree->start.QuadPart -= static_cast<LONGLONG>(tree->frequency.QuadPart * age);
  WoxLayerTree::Scene scene;
  HRESULT hr = device->CreateVisual(&scene.root);
  if (SUCCEEDED(hr) && !front && fill && fill[3]) {
    ComPtr<IDCompositionVisual> frame, solid;
    ComPtr<IDCompositionSurface> texture;
    hr = add_child(device, scene.root.Get(), &frame);
    if (SUCCEEDED(hr)) hr = place(device, frame.Get(), base);
    if (SUCCEEDED(hr)) hr = add_child(device, frame.Get(), &solid);
    if (SUCCEEDED(hr)) hr = wox_upload_surface(device, 1, 1, fill, &texture);
    if (SUCCEEDED(hr)) hr = solid->SetContent(texture.Get());
    if (SUCCEEDED(hr)) hr = solid->SetBitmapInterpolationMode(DCOMPOSITION_BITMAP_INTERPOLATION_MODE_NEAREST_NEIGHBOR);
    if (SUCCEEDED(hr)) hr = solid->SetTransform(D2D1::Matrix3x2F::Scale(base.width, base.height));
    scene.bytes = 4;
  }
  tree->nodes.clear();
  tree->nodes.emplace_back();
  if (SUCCEEDED(hr)) hr = add_child(device, scene.root.Get(), &tree->nodes[0]);
  auto *group = tree->nodes[0].Get();
  if (SUCCEEDED(hr)) hr = place(device, group, box);
  if (SUCCEEDED(hr) && front) hr = scene.root->SetClip(D2D1::RectF(base.x, base.y, base.x + base.width, base.y + base.height));
  if (SUCCEEDED(hr) && opacity != 1) {
    ComPtr<IDCompositionEffectGroup> effect;
    hr = opacity_group(device, group, &effect);
    if (SUCCEEDED(hr)) hr = effect->SetOpacity(opacity);
  }
  if (SUCCEEDED(hr)) hr = tree->root->AddVisual(scene.root.Get(), front, tree->content);
  if (SUCCEEDED(hr)) {
    tree->bytes += scene.bytes;
    tree->scenes.push_back(std::move(scene));
  }
  return hr;
}

// Hold each source cell until the next authored change. Repeated cells in
// a slowly morphing outline need only one segment per distinct pose.
static HRESULT atlas_axis(WoxLayerTree *tree, IDCompositionVisual *visual, const WoxLayerKey *keys, int count,
                          double offset, bool loop, bool horizontal) {
  ComPtr<IDCompositionAnimation> curve;
  HRESULT hr = tree->device->CreateAnimation(&curve);
  LARGE_INTEGER start = tree->start;
  start.QuadPart -= static_cast<LONGLONG>(tree->frequency.QuadPart * offset);
  if (SUCCEEDED(hr)) hr = curve->SetAbsoluteBeginTime(start);
  float previous = 0;
  for (int i = 0; i < count && SUCCEEDED(hr); ++i) {
    float value = horizontal ? keys[i].x : keys[i].y;
    if (i == 0 || value != previous) hr = curve->AddCubic(keys[i].at, value, 0, 0, 0);
    previous = value;
  }
  double duration = keys[1].at * count;
  if (SUCCEEDED(hr)) hr = loop ? curve->AddRepeat(duration, duration) : curve->End(duration, previous);
  if (SUCCEEDED(hr)) hr = horizontal ? visual->SetOffsetX(curve.Get()) : visual->SetOffsetY(curve.Get());
  return hr;
}

// The recorder numbers parents from one. Index zero is the clipped scene root.
extern "C" int32_t wox_layers_append(WoxLayerTree *tree, int32_t parent, WoxLayerBox box, const WoxLayerKey *keys, int32_t count, double offset, int32_t loop,
                                     const uint8_t *pixels, uint32_t width, uint32_t height, uint32_t columns, uint32_t rows) {
  if (parent < 0 || static_cast<size_t>(parent) >= tree->nodes.size() || tree->scenes.empty()) return E_INVALIDARG;
  ComPtr<IDCompositionVisual> child;
  HRESULT hr = add_child(tree->device, tree->nodes[parent].Get(), &child);
  if (SUCCEEDED(hr) && count > 0 && !columns) {
    hr = set_motion(tree, child.Get(), box, keys, count, offset, loop);
  } else if (SUCCEEDED(hr)) {
    if (!pixels || !width || !height) return E_INVALIDARG;
    ComPtr<IDCompositionSurface> surface;
    hr = wox_upload_surface(tree->device, width, height, pixels, &surface);
    if (SUCCEEDED(hr) && columns) {
      if (!rows || count < 2) return E_INVALIDARG;
      ComPtr<IDCompositionVisual> strip;
      hr = add_child(tree->device, child.Get(), &strip);
      if (SUCCEEDED(hr)) hr = strip->SetContent(surface.Get());
      if (SUCCEEDED(hr)) hr = child->SetClip(D2D1::RectF(0, 0, width / columns, height / rows));
      if (SUCCEEDED(hr) && columns > 1) hr = atlas_axis(tree, strip.Get(), keys, count, offset, loop, true);
      if (SUCCEEDED(hr) && rows > 1) hr = atlas_axis(tree, strip.Get(), keys, count, offset, loop, false);
    } else if (SUCCEEDED(hr)) {
      hr = child->SetContent(surface.Get());
    }
    if (SUCCEEDED(hr)) hr = child->SetTransform(D2D1::Matrix3x2F(box.width * std::max(1u, columns) / width, 0, 0, box.height * std::max(1u, rows) / height, box.x, box.y));
    if (SUCCEEDED(hr)) {
      const uint64_t bytes = static_cast<uint64_t>(width) * height * 4;
      tree->scenes.back().bytes += bytes;
      tree->bytes += bytes;
    }
  }
  tree->nodes.push_back(std::move(child));
  return hr;
}
