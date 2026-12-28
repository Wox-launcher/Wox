//go:build cgo && (darwin || linux || windows)

package grain

/*
#cgo darwin LDFLAGS: -framework OpenGL
#cgo linux pkg-config: epoxy
#cgo windows LDFLAGS: -lopengl32 -lgdi32 -luser32
#include <stdlib.h>
#include "grain.h"
*/
import "C"

import (
	"embed"
	"unsafe"

	"wox/internal/assetfs"
)

//go:embed vertex.glsl fragment.glsl
var rawShaderFS embed.FS

var shaderFS = assetfs.New(rawShaderFS)

// The readback uses the same row order as the CPU rasterizer. The GL
// origin represents logical top-left here, without a screen transform.
func render(t Tile) []byte {
	vs := C.CString(string(shaderFS.MustReadFile("vertex.glsl")))
	defer C.free(unsafe.Pointer(vs))
	fs := C.CString(string(shaderFS.MustReadFile("fragment.glsl")))
	defer C.free(unsafe.Pointer(fs))
	layers := make([]C.WoxGrainLayer, len(t.Layers))
	for i, l := range t.Layers {
		a := &layers[i]
		a.count = C.int(l.Count)
		a.seed = C.uint32_t(l.Seed)
		a.shape = [4]C.float{C.float(l.Width), C.float(l.Length), C.float(l.Angle), C.float(l.Spread)}
		for j, c := range l.RGBA {
			a.rgba[j] = C.float(c) / 255
		}
	}
	dst := make([]byte, 4*t.Width*t.Height)
	if C.wox_grain(C.int(t.Width), C.int(t.Height), C.float(t.Width)/C.float(t.LogicalWidth), C.float(t.Height)/C.float(t.LogicalHeight), &layers[0], C.int(len(layers)), vs, fs, (*C.uint8_t)(&dst[0])) == 0 {
		return nil
	}
	return dst
}
