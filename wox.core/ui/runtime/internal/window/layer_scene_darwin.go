package window

/*
#include "native_darwin.h"
*/
import "C"

import (
	"runtime"
	"sync"
	"time"
	"unsafe"
)

// The render thread uploads a large immutable texture once. Small icons
// and sprite sheets keep their existing tightly packed representation.
type layerTexture struct {
	mu      sync.Mutex
	closed  bool
	image   *Image
	surface unsafe.Pointer
	cleanup runtime.Cleanup
}

// Share repeated references inside a scene. The original image may be used
// by other lists, so only this recording relinquishes its reference.
func (s *LayerScene) prepareTextures() {
	var textures map[*Image]*layerTexture
	for i := range s.items {
		item := &s.items[i]
		img := item.image
		if img == nil || item.atlas != nil || len(img.NativePixels()) < 64<<10 || img.Width < 64 || img.NativeFormat() != 0 {
			continue
		}
		if textures == nil {
			textures = make(map[*Image]*layerTexture)
		}
		t := textures[img]
		if t == nil {
			t = &layerTexture{image: img}
			textures[img] = t
		}
		item.texture, item.image = t, nil
	}
}

// Never retain Go pointers in Core Animation. If the native allocation fails,
// use the regular CGImage path for the remaining life of this scene.
// acquire returns a +1 retained IOSurface (released via the returned func) so
// an eager Close on the UI thread cannot free the surface mid-append.
func (t *layerTexture) acquire() (*Image, unsafe.Pointer, func()) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil, nil, nil
	}
	if t.surface == nil && t.image != nil {
		img := t.image
		t.surface = C.wox_layer_surface_create((*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(img.NativePixels()))), C.int(img.Width), C.int(img.Height))
		runtime.KeepAlive(img)
		if t.surface != nil {
			t.image = nil
			t.cleanup = runtime.AddCleanup(t, releaseLayerSurface, t.surface)
		}
	}
	if t.surface != nil {
		surface := t.surface
		C.wox_layer_surface_retain(surface)
		return nil, surface, func() { C.wox_layer_surface_release(surface) }
	}
	return t.image, nil, nil
}

// close releases the IOSurface immediately instead of waiting for GC.
func (t *layerTexture) close() {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	t.image = nil
	surface := t.surface
	t.surface = nil
	cleanup := t.cleanup
	t.cleanup = runtime.Cleanup{}
	t.mu.Unlock()
	cleanup.Stop()
	if surface != nil {
		C.wox_layer_surface_release(surface)
	}
}

func releaseLayerSurface(surface unsafe.Pointer) { C.wox_layer_surface_release(surface) }

// The worker owns one immutable batch per surface. A queued presentation retains its
// own reference so hiding or replacing the scene cannot free it mid-flight.
type darwinLayerCache [maxLayerScenes]darwinLayerSlot

type darwinLayerSlot struct {
	current layerPresentation
	batch   unsafe.Pointer
}

func (c *darwinLayerCache) clear() {
	for i := range c {
		c[i].clear()
	}
}

// Compare against the last encoded frame after queue coalescing.
func (c *darwinLayerCache) changed(layers []layerPresentation) bool {
	for i, p := range layers {
		if c[i].current != p {
			return true
		}
	}
	return len(layers) < len(c) && c[len(layers)].batch != nil
}

// Reuse unchanged surfaces independently when a sibling changes placement.
func (c *darwinLayerCache) encode(window *C.WoxDarwinWindow, layers []layerPresentation) {
	for i := range c {
		if i < len(layers) {
			c[i].encode(window, layers[i])
		} else {
			c[i].clear()
		}
	}
}

func (c *darwinLayerSlot) clear() {
	if c.batch != nil {
		C.wox_layers_release(c.batch)
		*c = darwinLayerSlot{}
	}
}

// Convert scene units to logical window points once. The images are already
// rasterized in physical pixels and must never be scaled a second time.
func (c *darwinLayerSlot) encode(window *C.WoxDarwinWindow, p layerPresentation) {
	if c.current != p {
		c.clear()
		if p.scene == nil {
			return
		}
		r, s := p.rect, p.scale
		c.current = p
		c.batch = C.wox_layers_create(C.float(r.X), C.float(r.Y), C.float(r.Width), C.float(r.Height), C.double(time.Since(p.start).Seconds()), C.float(p.opacity), C.float(p.radius), C.int32_t(boolByte(p.front)), C.WoxLayerItem{
			x: C.float(p.base.X), y: C.float(p.base.Y), width: C.float(p.base.Width), height: C.float(p.base.Height), radius: C.float(p.baseRadius), red: C.uint8_t(p.fill.R), green: C.uint8_t(p.fill.G), blue: C.uint8_t(p.fill.B), alpha: C.uint8_t(p.fill.A)})
		for _, item := range p.scene.items {
			box, color, a := item.rect, item.color, item.animation
			part := C.WoxLayerItem{tile: C.int32_t(boolByte(item.tile)), parent: C.int32_t(item.parent), x: C.float(box.X * s), y: C.float(box.Y * s), width: C.float(box.Width * s), height: C.float(box.Height * s),
				radius: C.float(item.radius * s), stroke: C.float(item.stroke * s), red: C.uint8_t(color.R), green: C.uint8_t(color.G), blue: C.uint8_t(color.B), alpha: C.uint8_t(color.A), offset: C.double(a.Offset.Seconds()), loop: C.int32_t(boolByte(a.Loop))}
			if clip := item.tileBounds; clip != (Rect{}) {
				part.tile = 1
				part.x, part.y = C.float(clip.X*s), C.float(clip.Y*s)
				part.fieldWidth, part.fieldHeight = C.float(clip.Width*s), C.float(clip.Height*s)
			}
			keys := make([]C.WoxLayerKey, len(a.Frames))
			for i, k := range a.Frames {
				keys[i] = C.WoxLayerKey{control_y1: C.float(k.ControlY1), control_y2: C.float(k.ControlY2), at: C.double(k.At.Seconds()), x: C.float(k.X * s), y: C.float(k.Y * s), radians: C.float(k.Rotation), scale: C.float(k.Scale), opacity: C.float(k.Opacity), progress: C.float(k.Progress)}
				if k.Cubic {
					keys[i].cubic = 1
				}
			}
			var pixels *C.uint8_t
			var width, height C.int
			var releaseSurface func()
			img := item.image
			if t := item.texture; t != nil {
				img, part.surface, releaseSurface = t.acquire()
			}
			if img != nil {
				pixels = (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(img.NativePixels())))
				width, height = C.int(img.Width), C.int(img.Height)
			}
			path := make([]C.WoxLayerPathElement, len(item.path))
			for i, elem := range item.path {
				path[i].op = C.uint8_t(elem.Op)
				for j := range elem.From {
					path[i].from[j] = C.float(elem.From[j])
					path[i].to[j] = C.float(elem.To[j])
				}
			}
			var cells []C.int32_t
			if atlas := item.atlas; atlas != nil {
				part.columns, part.rows = C.int32_t(atlas.Columns), C.int32_t(atlas.Rows)
				part.step, part.offset, part.loop = C.double(atlas.Step.Seconds()), C.double(atlas.Offset.Seconds()), C.int32_t(boolByte(atlas.Loop))
				cells = make([]C.int32_t, len(atlas.Frames))
				for i, cell := range atlas.Frames {
					cells[i] = C.int32_t(cell)
				}
			}
			C.wox_layers_append(c.batch, part, unsafe.SliceData(keys), C.int(len(keys)), pixels, width, height, unsafe.SliceData(path), C.int(len(path)), unsafe.SliceData(cells), C.int(len(cells)))
			if releaseSurface != nil {
				releaseSurface()
			}
			runtime.KeepAlive(img)
		}
	}
	if c.batch != nil {
		C.wox_darwin_window_set_layers(window, c.batch)
	}
}
