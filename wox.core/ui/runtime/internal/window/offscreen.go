package window

import (
	"fmt"
	"image"
	"runtime"
)

// RenderOffscreen paints in logical coordinates on a private native bitmap.
// The measurement handle is valid only inside paint. No window is presented.
func RenderOffscreen(width, height int, scale float32, paint func(*Window, *DisplayList)) (*image.RGBA, error) {
	if width < 1 || height < 1 || width > 8192 || height > 8192 || width*height > 12<<20 || !(scale > 0 && scale <= 4) {
		return nil, fmt.Errorf("invalid offscreen dimensions or scale")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	list := &DisplayList{RasterScale: scale}
	list.Clear(Color{})
	pixels, err := renderBitmap(width, height, scale, list, func(measure func(string, TextStyle, []float32) (TextMetrics, error)) {
		w := &Window{measureTextFn: measure}
		defer w.lifecycle.Store(uint32(windowLifecycleClosed))
		paint(w, list)
	})
	if err != nil {
		return nil, err
	}
	return &image.RGBA{Pix: pixels, Stride: width * 4, Rect: image.Rect(0, 0, width, height)}, nil
}

type bitmapLayout func(func(string, TextStyle, []float32) (TextMetrics, error))
