package window

/*
#include "renderer_windows.h"
#include <windows.h>
*/
import "C"

import (
	"math"
	"time"
	"unsafe"
)

// Reuse the unchanged prefix, so adding a short effect does not upload the
// persistent scene again. A display transition rebuilds all physical geometry.
func (r *nativeRenderer) updateLayers(layers []layerPresentation, scale float32) C.int32_t {
	keep := 0
	if r.layerScale == scale {
		for keep < len(layers) && keep < len(r.layers) && layers[keep] == r.layers[keep] {
			keep++
		}
	}
	if keep == len(layers) && keep == len(r.layers) {
		return 0
	}
	tree := C.wox_renderer_layers(r.handle)
	if hr := C.wox_layers_trim(tree, C.int32_t(keep)); hr < 0 {
		return hr
	}
	for _, p := range layers[keep:] {
		if hr := installWindowsLayer(tree, p, scale); hr < 0 {
			return hr
		}
	}
	clear(r.layers)
	r.layers = append(r.layers[:0], layers...)
	r.layerScale = scale
	return 0
}

func windowsLayerBox(r Rect, radius, scale float32) C.WoxLayerBox {
	return C.WoxLayerBox{x: C.float(r.X * scale), y: C.float(r.Y * scale), width: C.float(r.Width * scale), height: C.float(r.Height * scale), radius: C.float(radius * scale)}
}

// All pixel pointers are consumed synchronously before returning to the UI loop.
func installWindowsLayer(tree *C.WoxLayerTree, p layerPresentation, scale float32) C.int32_t {
	c := p.fill
	fill := [4]C.uint8_t{C.uint8_t(uint16(c.R) * uint16(c.A) / 255), C.uint8_t(uint16(c.G) * uint16(c.A) / 255), C.uint8_t(uint16(c.B) * uint16(c.A) / 255), C.uint8_t(c.A)}
	hr := C.wox_layers_begin(tree, windowsLayerBox(p.rect, p.radius, scale), windowsLayerBox(p.base, p.baseRadius, scale), &fill[0], C.float(p.opacity), C.double(time.Since(p.start).Seconds()), C.int32_t(boolByte(p.front)))
	if hr < 0 {
		return hr
	}
	density := scale * p.scale
	remaining := maxSceneImageBytes
	var keys []C.WoxLayerKey
	for _, item := range p.scene.items {
		a := item.animation
		keys = keys[:0]
		for _, k := range a.Frames {
			keys = append(keys, C.WoxLayerKey{at: C.double(k.At.Seconds()), x: C.float(k.X * density), y: C.float(k.Y * density), degrees: C.float(k.Rotation * (180 / math.Pi)), scale: C.float(k.Scale), opacity: C.float(k.Opacity), cubic: C.int32_t(boolByte(k.Cubic)), y1: C.float(k.ControlY1), y2: C.float(k.ControlY2)})
		}
		var pixels []byte
		var width, height, columns, rows int
		if len(keys) == 0 {
			if item.tile || item.tileBounds != (Rect{}) || len(item.path) != 0 {
				return C.E_INVALIDARG
			}
			if img := item.image; img != nil {
				if img.NativeFormat() != 0 {
					return C.E_INVALIDARG
				}
				pixels, width, height = img.NativePixels(), img.Width, img.Height
				if atlas := item.atlas; atlas != nil {
					columns, rows = atlas.Columns, atlas.Rows
					a.Offset, a.Loop = atlas.Offset, atlas.Loop
					for i, cell := range atlas.Frames {
						keys = append(keys, C.WoxLayerKey{
							at: C.double(float64(i) * atlas.Step.Seconds()),
							x:  C.float(-(cell % columns) * (width / columns)),
							y:  C.float(-(cell / columns) * (height / rows)),
						})
					}
				}
			} else {
				// Shapes have no source texture. Rasterize once at the target density
				// and include the upload in the same per-scene bound as images.
				w, h := math.Ceil(float64(item.rect.Width*density)), math.Ceil(float64(item.rect.Height*density))
				if w <= 0 || h <= 0 || w*h > float64(remaining/4) {
					return C.E_INVALIDARG
				}
				width, height = int(w), int(h)
				surface, _ := NewSoftwareRenderer(width, height)
				rect := Rect{Width: float32(width), Height: float32(height)}
				if item.stroke > 0 {
					surface.strokeRoundedRect(rect, item.radius*density, item.stroke*density, item.color, rect, nil)
				} else {
					surface.fillRoundedRect(rect, item.radius*density, item.color, rect, nil)
				}
				pixels = surface.pixels.Pix
			}
			remaining -= len(pixels)
			if remaining < 0 {
				return C.E_INVALIDARG
			}
		}
		hr = C.wox_layers_append(tree, C.int32_t(item.parent), windowsLayerBox(item.rect, item.radius, density),
			unsafe.SliceData(keys), C.int32_t(len(keys)), C.double(a.Offset.Seconds()), C.int32_t(boolByte(a.Loop)),
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(pixels))), C.uint32_t(width), C.uint32_t(height), C.uint32_t(columns), C.uint32_t(rows))
		if hr < 0 {
			return hr
		}
	}
	return 0
}
